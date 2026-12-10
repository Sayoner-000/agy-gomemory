//go:build linux || darwin

package pty

import (
	"bytes"
	"testing"

	"golang.org/x/sys/unix"
)

func TestTerminalSizeAndForceRepaintRestoresWinsize(t *testing.T) {
	ptmx, pts, err := openPTY()
	if err != nil {
		t.Fatalf("openPTY: %v", err)
	}
	defer func() { _ = ptmx.Close(); _ = pts.Close() }()

	want := &unix.Winsize{Row: 30, Col: 100}
	if err := unix.IoctlSetWinsize(int(pts.Fd()), unix.TIOCSWINSZ, want); err != nil {
		t.Fatalf("set winsize: %v", err)
	}
	if w, h := terminalSize(pts); w != 100 || h != 30 {
		t.Fatalf("terminalSize=%dx%d", w, h)
	}
	if w, h := terminalSize(&bytes.Buffer{}); w != 80 || h != 24 {
		t.Fatalf("sin TTY debe usar 80x24, got %dx%d", w, h)
	}

	// inheritWinsize copia el tamaño; forceRepaint lo cambia y lo restaura.
	inheritWinsize(pts, ptmx)
	forceRepaint(pts, ptmx)
	got, err := unix.IoctlGetWinsize(int(ptmx.Fd()), unix.TIOCGWINSZ)
	if err != nil || got.Row != 30 || got.Col != 100 {
		t.Fatalf("winsize tras repintado=%+v err=%v", got, err)
	}
}
