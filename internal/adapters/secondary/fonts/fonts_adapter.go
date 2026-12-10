package fonts

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fs"
	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	domfonts "github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
)

//go:embed assets/*.ttf.gz
var embeddedFonts embed.FS

// Adapter implementa ports.FontsPort gestionando las 4 Nerd Fonts embebidas.
type Adapter struct {
	env  ports.EnvPort
	goos string
}

// NewAdapter construye Adapter.
func NewAdapter(env ports.EnvPort) *Adapter {
	return &Adapter{
		env:  env,
		goos: runtime.GOOS,
	}
}

// UserFontDirFor devuelve el directorio de fuentes del usuario para un GOOS dado.
func UserFontDirFor(goos string, getenv func(string) string) string {
	useOS := getenv == nil
	if useOS {
		getenv = os.Getenv
	}
	if override := strings.TrimSpace(getenv("AGY_GOMEMORY_FONT_DIR")); override != "" {
		return override
	}
	home := strings.TrimSpace(getenv("HOME"))
	if home == "" && useOS {
		home, _ = os.UserHomeDir()
	}
	switch goos {
	case "darwin":
		if home == "" {
			return ""
		}
		return filepath.Join(home, "Library", "Fonts")
	case "linux":
		if xdg := strings.TrimSpace(getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Join(xdg, "fonts")
		}
		if home == "" {
			return ""
		}
		return filepath.Join(home, ".local", "share", "fonts")
	case "windows":
		if localAppData := strings.TrimSpace(getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Join(localAppData, "Microsoft", "Windows", "Fonts")
		}
		if home != "" {
			return filepath.Join(home, "AppData", "Local", "Microsoft", "Windows", "Fonts")
		}
		return ""
	default:
		if home == "" {
			return ""
		}
		return filepath.Join(home, ".local", "share", "fonts")
	}
}

func (a *Adapter) UserFontDir() string {
	return UserFontDirFor(a.goos, a.env.Getenv)
}

// ReadTTF descomprime y devuelve los bytes TTF de una fuente embebida.
func ReadTTF(asset string) ([]byte, error) {
	compressed, err := embeddedFonts.ReadFile(asset)
	if err != nil {
		return nil, fmt.Errorf("leer asset embebido %s: %w", asset, err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("abrir gzip %s: %w", asset, err)
	}
	defer func() { _ = zr.Close() }()
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("descomprimir %s: %w", asset, err)
	}
	return data, nil
}

func (a *Adapter) InstallBundled(ctx context.Context) (domfonts.InstallResult, error) {
	if err := ctx.Err(); err != nil {
		return domfonts.InstallResult{}, err
	}
	dir := a.UserFontDir()
	if dir == "" {
		return domfonts.InstallResult{}, fmt.Errorf("no se pudo determinar el directorio de fuentes del usuario")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return domfonts.InstallResult{Dir: dir}, fmt.Errorf("crear directorio de fuentes %s: %w", dir, err)
	}

	res := domfonts.InstallResult{Dir: dir}
	for _, f := range domfonts.Bundled() {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		dst := filepath.Join(dir, f.FileName)
		if info, err := os.Stat(dst); err == nil && info.Size() > 0 {
			res.AlreadyPresent = append(res.AlreadyPresent, f.FileName)
			continue
		}
		ttf, err := ReadTTF(f.Asset)
		if err != nil {
			return res, err
		}
		if err := fs.WriteFileAtomic(dst, ttf, 0o644); err != nil {
			return res, fmt.Errorf("instalar fuente %s: %w", dst, err)
		}
		res.Installed = append(res.Installed, f.FileName)
	}

	if len(res.Installed) > 0 && a.goos == "linux" {
		res.CacheRefreshed = refreshLinuxFontCache(ctx, dir)
	}
	return res, nil
}

func (a *Adapter) Uninstall(ctx context.Context, dir string, files []string) []string {
	if ctx.Err() != nil || strings.TrimSpace(dir) == "" || len(files) == 0 {
		return nil
	}
	var removed []string
	for _, name := range files {
		clean := filepath.Base(strings.TrimSpace(name))
		if clean == "" || clean == "." || clean == ".." {
			continue
		}
		target := filepath.Join(dir, clean)
		if err := os.Remove(target); err == nil {
			removed = append(removed, clean)
		}
	}
	if len(removed) > 0 && a.goos == "linux" {
		_ = refreshLinuxFontCache(ctx, dir)
	}
	return removed
}

func refreshLinuxFontCache(ctx context.Context, dir string) bool {
	if _, err := exec.LookPath("fc-cache"); err != nil {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(tctx, "fc-cache", "-f", dir).Run() == nil
}

func (a *Adapter) DetectInstalled() []string {
	seenDirs := map[string]bool{}
	var dirs []string
	addDir := func(d string) {
		if d == "" || seenDirs[d] {
			return
		}
		seenDirs[d] = true
		dirs = append(dirs, d)
	}

	addDir(a.UserFontDir())
	switch a.goos {
	case "darwin":
		addDir("/Library/Fonts")
	case "linux":
		if home := strings.TrimSpace(a.env.Getenv("HOME")); home != "" {
			addDir(filepath.Join(home, ".fonts"))
		}
		addDir("/usr/local/share/fonts")
		addDir("/usr/share/fonts")
	}

	seenFonts := map[string]bool{}
	var found []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.Contains(strings.ToLower(name), "nerd") && !seenFonts[name] {
				seenFonts[name] = true
				found = append(found, name)
			}
		}
	}
	return found
}
