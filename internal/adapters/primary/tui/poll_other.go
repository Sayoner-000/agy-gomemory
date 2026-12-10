//go:build !linux && !darwin

package tui

import "io"

func hasPendingByte(r io.Reader, timeoutMs int) bool {
	if pc, ok := r.(pendingChecker); ok {
		return pc.HasPending(timeoutMs)
	}
	return true
}
