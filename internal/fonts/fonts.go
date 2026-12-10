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
)

//go:embed assets/*.ttf.gz
var embeddedFonts embed.FS

// FontInfo describe una fuente Nerd Font embebida en el binario.
type FontInfo struct {
	Family   string
	FileName string
	Asset    string
}

// InstallResult resume el resultado de instalar las Nerd Fonts embebidas.
type InstallResult struct {
	Dir            string
	Installed      []string
	AlreadyPresent []string
	CacheRefreshed bool
}

// Bundled devuelve el catálogo de Nerd Fonts embebidas en el binario instalador.
func Bundled() []FontInfo {
	return []FontInfo{
		{Family: "FiraCode Nerd Font", FileName: "FiraCodeNerdFont-Regular.ttf", Asset: "assets/FiraCodeNerdFont-Regular.ttf.gz"},
		{Family: "JetBrainsMono Nerd Font", FileName: "JetBrainsMonoNerdFont-Regular.ttf", Asset: "assets/JetBrainsMonoNerdFont-Regular.ttf.gz"},
		{Family: "MesloLGS Nerd Font", FileName: "MesloLGSNerdFont-Regular.ttf", Asset: "assets/MesloLGSNerdFont-Regular.ttf.gz"},
		{Family: "Symbols Nerd Font", FileName: "SymbolsNerdFont-Regular.ttf", Asset: "assets/SymbolsNerdFont-Regular.ttf.gz"},
	}
}

// UserFontDir devuelve el directorio de fuentes del usuario según el sistema operativo.
func UserFontDir(goos string, getenv func(string) string) string {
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
	defer zr.Close()
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("descomprimir %s: %w", asset, err)
	}
	return data, nil
}

// InstallBundled descomprime e instala las 4 Nerd Fonts embebidas en el directorio de fuentes del usuario.
// Es idempotente: no sobrescribe archivos ya presentes y solo registra los recién instalados.
func InstallBundled(ctx context.Context, getenv func(string) string) (InstallResult, error) {
	dir := UserFontDir(runtime.GOOS, getenv)
	if dir == "" {
		return InstallResult{}, fmt.Errorf("no se pudo determinar el directorio de fuentes del usuario")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{Dir: dir}, fmt.Errorf("crear directorio de fuentes %s: %w", dir, err)
	}

	res := InstallResult{Dir: dir}
	for _, f := range Bundled() {
		dst := filepath.Join(dir, f.FileName)
		if info, err := os.Stat(dst); err == nil && info.Size() > 0 {
			res.AlreadyPresent = append(res.AlreadyPresent, f.FileName)
			continue
		}
		ttf, err := ReadTTF(f.Asset)
		if err != nil {
			return res, err
		}
		tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", dst, os.Getpid())
		if err := os.WriteFile(tmp, ttf, 0o644); err != nil {
			return res, fmt.Errorf("escribir fuente temporal %s: %w", tmp, err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return res, fmt.Errorf("instalar fuente %s: %w", dst, err)
		}
		res.Installed = append(res.Installed, f.FileName)
	}

	if len(res.Installed) > 0 && runtime.GOOS == "linux" {
		res.CacheRefreshed = refreshLinuxFontCache(ctx, dir)
	}
	return res, nil
}

// Uninstall elimina únicamente los archivos de fuente instalados previamente por agy-gomemory.
func Uninstall(ctx context.Context, dir string, files []string) []string {
	if strings.TrimSpace(dir) == "" || len(files) == 0 {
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
	if len(removed) > 0 && runtime.GOOS == "linux" {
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

// DetectInstalled lista las fuentes Nerd Font detectadas en el sistema (usuario y globales).
func DetectInstalled(getenv func(string) string) []string {
	if getenv == nil {
		getenv = os.Getenv
	}
	seenDirs := map[string]bool{}
	var dirs []string
	addDir := func(d string) {
		if d == "" || seenDirs[d] {
			return
		}
		seenDirs[d] = true
		dirs = append(dirs, d)
	}

	addDir(UserFontDir(runtime.GOOS, getenv))
	switch runtime.GOOS {
	case "darwin":
		addDir("/Library/Fonts")
	case "linux":
		if home := strings.TrimSpace(getenv("HOME")); home != "" {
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
