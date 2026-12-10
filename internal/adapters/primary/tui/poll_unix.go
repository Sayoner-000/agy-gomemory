//go:build linux || darwin

package tui

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func hasPendingByte(r io.Reader, timeoutMs int) bool {
	if pc, ok := r.(pendingChecker); ok {
		return pc.HasPending(timeoutMs)
	}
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
