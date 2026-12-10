//go:build linux || darwin

package tui

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// hasPendingByte indica si r tiene otro byte listo en <= timeoutMs milisegundos.
// Para lectores en memoria (tests) devuelve true para no introducir latencia.
func hasPendingByte(r io.Reader, timeoutMs int) bool {
	f, ok := r.(*os.File)
	if !ok {
		return true
	}
	fds := []unix.PollFd{{
		Fd:     int32(f.Fd()),
		Events: unix.POLLIN,
	}}
	n, err := unix.Poll(fds, timeoutMs)
	if err != nil || n <= 0 {
		return false
	}
	return fds[0].Revents&(unix.POLLIN|unix.POLLHUP) != 0
}
