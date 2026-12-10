//go:build !linux && !darwin

package tui

import "io"

func hasPendingByte(_ io.Reader, _ int) bool {
	return true
}
