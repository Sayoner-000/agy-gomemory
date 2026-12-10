//go:build !linux && !darwin

package pty

import (
	"context"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// OverlayNotifier es un no-op en plataformas sin wrapper PTY ni SIGUSR1.
type OverlayNotifier struct{}

var _ ports.OverlayNotifierPort = (*OverlayNotifier)(nil)

// NewOverlayNotifier construye el notificador no-op.
func NewOverlayNotifier(_ ports.EnvPort) *OverlayNotifier {
	return &OverlayNotifier{}
}

// Notify no hace nada fuera de Linux y macOS.
func (*OverlayNotifier) Notify(_ context.Context, _ privacy.OverlayRequest) error {
	return nil
}
