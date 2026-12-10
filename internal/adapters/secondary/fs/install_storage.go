package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
)

// InstallStorage implementa ports.InstallStoragePort sobre el sistema de archivos local.
type InstallStorage struct {
	env ports.EnvPort
}

// NewInstallStorage construye InstallStorage.
func NewInstallStorage(env ports.EnvPort) *InstallStorage {
	return &InstallStorage{env: env}
}

func (s *InstallStorage) ReadJSONObject(ctx context.Context, file string) (map[string]any, []byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil, nil
		}
		return nil, nil, fmt.Errorf("leer %s: %w", file, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return map[string]any{}, raw, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, raw, fmt.Errorf("%s no es JSON válido (%w); repáralo antes de continuar. No se ha modificado", file, err)
	}
	if obj == nil {
		return nil, raw, fmt.Errorf("%s debe ser un objeto JSON", file)
	}
	return obj, raw, nil
}

func (s *InstallStorage) WriteJSONAtomic(ctx context.Context, file string, data any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar %s: %w", file, err)
	}
	raw = append(raw, '\n')
	return WriteFileAtomic(file, raw, 0o644)
}

func (s *InstallStorage) ReadState(ctx context.Context, file string) *install.State {
	if ctx.Err() != nil {
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var st install.State
	if json.Unmarshal(raw, &st) != nil {
		return nil
	}
	return &st
}

func (s *InstallStorage) FileExists(_ context.Context, path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *InstallStorage) MkdirAll(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func (s *InstallStorage) WriteBackup(ctx context.Context, path string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return WriteFileAtomic(path, raw, 0o644)
}

func (s *InstallStorage) RestoreBackup(ctx context.Context, backupPath, targetPath string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := os.Stat(backupPath); err != nil {
		if os.IsNotExist(err) {
			_ = os.Remove(targetPath)
			return false, nil
		}
		return false, fmt.Errorf("comprobar backup: %w", err)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		return false, fmt.Errorf("leer backup: %w", err)
	}
	if err := WriteFileAtomic(targetPath, raw, 0o644); err != nil {
		return false, fmt.Errorf("restaurar settings: %w", err)
	}
	return true, nil
}

func (s *InstallStorage) CopyBinaryAtomic(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("crear directorio destino: %w", err)
	}
	srcAbs, _ := filepath.Abs(src)
	dstAbs, _ := filepath.Abs(dst)
	if srcAbs == dstAbs {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("abrir binario origen %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()

	out, err := os.CreateTemp(filepath.Dir(dst), ".agy-gomemory-bin-*.tmp")
	if err != nil {
		return fmt.Errorf("crear binario temporal: %w", err)
	}
	tmp := out.Name()
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("copiar binario: %w", err)
	}
	if err := out.Chmod(0o755); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("ajustar permisos binario: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cerrar binario temporal: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("instalar binario en %s: %w", dst, err)
	}
	return nil
}

func (s *InstallStorage) ExecutablePath() (string, error) {
	return os.Executable()
}

func (s *InstallStorage) LookPath(bin string) (string, error) {
	return exec.LookPath(bin)
}

func (s *InstallStorage) InstallBinLink(ctx context.Context, binPath, linkPath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if linkPath == "" {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		if err := s.CopyBinaryAtomic(ctx, binPath, linkPath); err != nil {
			return "", err
		}
		return linkPath, nil
	}
	if fi, err := os.Lstat(linkPath); err == nil && fi.Mode()&os.ModeSymlink == 0 {
		return "", nil
	}
	tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", linkPath, os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(binPath, tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, linkPath); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return linkPath, nil
}

func (s *InstallStorage) RemoveBinLink(_ context.Context, linkPath, binPath string) bool {
	if linkPath == "" {
		return false
	}
	fi, err := os.Lstat(linkPath)
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(linkPath); err == nil && target == binPath {
			return os.Remove(linkPath) == nil
		}
	}
	return false
}

func (s *InstallStorage) ResolveAgyBinary() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	isExecFile := func(p string) bool {
		if p == "" {
			return false
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			return false
		}
		return info.Mode()&0o111 != 0
	}
	if explicit := strings.TrimSpace(s.env.Getenv("AGY_BIN")); isExecFile(explicit) {
		return explicit
	}
	if home := strings.TrimSpace(s.env.Getenv("HOME")); home != "" {
		cand := filepath.Join(home, ".local", "bin", "agy")
		if isExecFile(cand) {
			return cand
		}
	}
	for _, dir := range filepath.SplitList(s.env.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, "agy")
		if isExecFile(cand) {
			return cand
		}
	}
	return ""
}

func (s *InstallStorage) IsShimFile(path string) bool {
	if path == "" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	return strings.Contains(string(buf[:n]), install.ShimMarker)
}

func (s *InstallStorage) InstallAgyShim(ctx context.Context, agyPath, binPath string) (*install.ShimState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	realPath := filepath.Join(filepath.Dir(agyPath), install.ShimRealName)
	if s.IsShimFile(agyPath) {
		if _, err := os.Stat(realPath); err != nil {
			return nil, fmt.Errorf("shim existente sin binario real %s: %w", realPath, err)
		}
		if err := WriteFileAtomic(agyPath, []byte(install.ShimScript(binPath, realPath)), 0o755); err != nil {
			return nil, err
		}
		return &install.ShimState{Path: agyPath, RealPath: realPath}, nil
	}
	if err := os.Rename(agyPath, realPath); err != nil {
		return nil, err
	}
	if err := WriteFileAtomic(agyPath, []byte(install.ShimScript(binPath, realPath)), 0o755); err != nil {
		_ = os.Rename(realPath, agyPath)
		return nil, err
	}
	return &install.ShimState{Path: agyPath, RealPath: realPath}, nil
}

func (s *InstallStorage) RestoreAgyShim(ctx context.Context, ss *install.ShimState) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if ss == nil || ss.Path == "" || ss.RealPath == "" {
		return false, nil
	}
	if _, err := os.Stat(ss.RealPath); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if s.IsShimFile(ss.Path) {
		if err := os.Rename(ss.RealPath, ss.Path); err != nil {
			return false, err
		}
		return true, nil
	}
	_ = os.Remove(ss.RealPath)
	return false, nil
}

func (s *InstallStorage) UpsertShellBlock(ctx context.Context, rcPath, binPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	var content string
	if info, err := os.Stat(rcPath); err == nil {
		perm = info.Mode().Perm()
		raw, err := os.ReadFile(rcPath)
		if err != nil {
			return fmt.Errorf("leer %s: %w", rcPath, err)
		}
		content = string(raw)
	}
	cleaned, _ := install.StripShellBlock(content)
	var b strings.Builder
	b.WriteString(cleaned)
	if cleaned != "" && !strings.HasSuffix(cleaned, "\n") {
		b.WriteByte('\n')
	}
	if cleaned != "" && !strings.HasSuffix(cleaned, "\n\n") {
		b.WriteByte('\n')
	}
	b.WriteString(install.ShellWrapperBlock(binPath))
	b.WriteByte('\n')
	return WriteFileAtomic(rcPath, []byte(b.String()), perm)
}

func (s *InstallStorage) RemoveShellBlock(ctx context.Context, rcPath string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if rcPath == "" {
		return false, nil
	}
	info, err := os.Stat(rcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	raw, err := os.ReadFile(rcPath)
	if err != nil {
		return false, err
	}
	cleaned, changed := install.StripShellBlock(string(raw))
	if !changed {
		return false, nil
	}
	return true, WriteFileAtomic(rcPath, []byte(cleaned), info.Mode().Perm())
}

func (s *InstallStorage) ShellBlockPresent(_ context.Context, rcPath string) bool {
	if rcPath == "" {
		return false
	}
	raw, err := os.ReadFile(rcPath)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), install.ShellBlockStart) && strings.Contains(string(raw), install.ShellBlockEnd)
}

func (s *InstallStorage) RemoveAll(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(path)
}
