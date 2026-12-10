//go:build linux || darwin

package pty

import (
	"context"
	"fmt"
	"strconv"
	"syscall"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// OverlayNotifier implementa ports.OverlayNotifierPort: escribe la petición en el
// archivo de la sesión y envía SIGUSR1 al wrapper PTY que la exportó.
type OverlayNotifier struct {
	env ports.EnvPort
}

var _ ports.OverlayNotifierPort = (*OverlayNotifier)(nil)

// NewOverlayNotifier construye el notificador sobre el EnvPort inyectado.
func NewOverlayNotifier(env ports.EnvPort) *OverlayNotifier {
	return &OverlayNotifier{env: env}
}

// Notify no hace nada si el proceso no corre bajo un wrapper con ConfirmBox activo.
func (n *OverlayNotifier) Notify(_ context.Context, req privacy.OverlayRequest) error {
	if n.env == nil || n.env.Getenv(EnvWrapped) != "1" {
		return nil
	}
	pidStr, file := n.env.Getenv(EnvPTYPID), n.env.Getenv(EnvOverlayFile)
	if pidStr == "" || file == "" {
		return nil
	}
	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 1 {
		return fmt.Errorf("PID de wrapper inválido: %q", pidStr)
	}
	clean, err := req.Sanitize()
	if err != nil {
		return err
	}
	if err := writeOverlayRequest(file, clean); err != nil {
		return err
	}
	return syscall.Kill(pid, syscall.SIGUSR1)
}
