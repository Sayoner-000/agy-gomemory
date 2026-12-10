//go:build darwin

package pty

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func openPTY() (master *os.File, slave *os.File, err error) {
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("abrir /dev/ptmx: %w", err)
	}
	cleanup := func(e error) (*os.File, *os.File, error) {
		_ = ptmx.Close()
		return nil, nil, e
	}

	//nolint:staticcheck // darwin PTY ioctls require direct syscall without cgo
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, ptmx.Fd(), unix.TIOCPTYGRANT, 0); errno != 0 {
		return cleanup(fmt.Errorf("conceder permisos pts (TIOCPTYGRANT): %w", errno))
	}
	//nolint:staticcheck // darwin PTY ioctls require direct syscall without cgo
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, ptmx.Fd(), unix.TIOCPTYUNLK, 0); errno != 0 {
		return cleanup(fmt.Errorf("desbloquear pts (TIOCPTYUNLK): %w", errno))
	}

	var nameBuf [128]byte
	//nolint:staticcheck // darwin PTY ioctls require direct syscall without cgo
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, ptmx.Fd(), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&nameBuf[0]))); errno != 0 {
		return cleanup(fmt.Errorf("obtener nombre pts (TIOCPTYGNAME): %w", errno))
	}
	n := bytes.IndexByte(nameBuf[:], 0)
	if n <= 0 {
		return cleanup(fmt.Errorf("obtener nombre pts (TIOCPTYGNAME): respuesta vacía"))
	}
	ptsName := string(nameBuf[:n])

	pts, err := os.OpenFile(ptsName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return cleanup(fmt.Errorf("abrir %s: %w", ptsName, err))
	}
	return ptmx, pts, nil
}
