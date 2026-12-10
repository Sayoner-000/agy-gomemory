//go:build linux

package privacy

import (
	"fmt"
	"os"
	"syscall"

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

	ptyNum, err := unix.IoctlGetInt(int(ptmx.Fd()), unix.TIOCGPTN)
	if err != nil {
		return cleanup(fmt.Errorf("obtener número pts (TIOCGPTN): %w", err))
	}
	if err := unix.IoctlSetPointerInt(int(ptmx.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		return cleanup(fmt.Errorf("desbloquear pts (TIOCSPTLCK): %w", err))
	}

	ptsName := fmt.Sprintf("/dev/pts/%d", ptyNum)
	pts, err := os.OpenFile(ptsName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return cleanup(fmt.Errorf("abrir %s: %w", ptsName, err))
	}
	return ptmx, pts, nil
}
