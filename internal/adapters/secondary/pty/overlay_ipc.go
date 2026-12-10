package pty

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// Variables de entorno que el wrapper PTY exporta a agy (y, por herencia, a sus hooks)
// para que un hook pida abrir el ConfirmBox dinámico.
const (
	EnvWrapped     = "AGY_GOMEMORY_WRAPPED"
	EnvPTYPID      = "AGY_GOMEMORY_PTY_PID"
	EnvOverlayFile = "AGY_GOMEMORY_OVERLAY_FILE"

	overlayDirPattern  = "agy-gomemory-overlay-"
	overlayRequestName = "request.json"
)

// childEnv devuelve base sin variables de overlay heredadas (p. ej. de un wrapper
// externo ya muerto), con WRAPPED=1 y, si hay overlay, el PID y la ruta del archivo.
func childEnv(base []string, pid int, overlayFile string) []string {
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		if strings.HasPrefix(kv, EnvWrapped+"=") ||
			strings.HasPrefix(kv, EnvPTYPID+"=") ||
			strings.HasPrefix(kv, EnvOverlayFile+"=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, EnvWrapped+"=1")
	if pid > 1 && overlayFile != "" {
		out = append(out, EnvPTYPID+"="+strconv.Itoa(pid), EnvOverlayFile+"="+overlayFile)
	}
	return out
}

// validOverlayFile exige una ruta absoluta request.json dentro de un directorio
// creado por el wrapper (agy-gomemory-overlay-*), que además debe existir.
func validOverlayFile(path string) bool {
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	dir := filepath.Dir(path)
	if filepath.Base(path) != overlayRequestName || !strings.HasPrefix(filepath.Base(dir), overlayDirPattern) {
		return false
	}
	st, err := os.Lstat(dir)
	return err == nil && st.IsDir()
}

// writeOverlayRequest escribe req de forma atómica (temporal 0600 + rename).
func writeOverlayRequest(path string, req privacy.OverlayRequest) error {
	if !validOverlayFile(path) {
		return fmt.Errorf("ruta de overlay inválida: %q", path)
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if len(data) > privacy.MaxOverlayRequestBytes {
		return errors.New("petición de overlay demasiado grande")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".request-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// readOverlayRequest consume (lee y borra) la petición, con tope de tamaño y saneado.
func readOverlayRequest(path string) (privacy.OverlayRequest, error) {
	f, err := os.Open(path)
	if err != nil {
		return privacy.OverlayRequest{}, err
	}
	data, err := io.ReadAll(io.LimitReader(f, privacy.MaxOverlayRequestBytes+1))
	_ = f.Close()
	_ = os.Remove(path)
	if err != nil {
		return privacy.OverlayRequest{}, err
	}
	if len(data) > privacy.MaxOverlayRequestBytes {
		return privacy.OverlayRequest{}, errors.New("petición de overlay demasiado grande")
	}
	var req privacy.OverlayRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return privacy.OverlayRequest{}, err
	}
	return req.Sanitize()
}
