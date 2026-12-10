//go:build !linux && !darwin

package pty

import (
	"context"
	"fmt"
	"io"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// OverlayFunc abre el cuadro ConfirmBox en pantalla alterna.
// req es nil cuando lo abre el atajo de teclado.
type OverlayFunc func(in io.Reader, out io.Writer, opts ports.PTYRunOptions, width, height int, req *privacy.OverlayRequest) (privacy.Action, error)

// Runner devuelve error en plataformas sin soporte PTY nativo.
type Runner struct{}

// NewRunner construye Runner.
func NewRunner(_ ports.EnvPort, _ OverlayFunc) *Runner {
	return &Runner{}
}

// Run devuelve error en sistemas aún no soportados por el wrapper PTY.
func (*Runner) Run(_ context.Context, _ ports.PTYRunOptions) (int, error) {
	return 1, fmt.Errorf("el wrapper PTY (agy-gomemory run) actualmente solo está soportado en Linux y macOS")
}
