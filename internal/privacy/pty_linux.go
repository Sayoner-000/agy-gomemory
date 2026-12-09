//go:build linux

package privacy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/render"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
	"github.com/Sayoner-000/agy-gomemory/internal/tui"
)

// Options configura la ejecución de agy dentro de un PTY con redacción de correos y ConfirmBox.
type Options struct {
	Command       string
	Args          []string
	Emails        []string
	Mask          string
	NoRedact      bool
	ConfirmBox    bool
	ConfirmHotkey string
	Palette       theme.Palette
	Style         theme.Style
	Color         bool
	Stdin         *os.File
	Stdout        *os.File
	Stderr        *os.File
}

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

func inheritWinsize(src, dst *os.File) {
	ws, err := unix.IoctlGetWinsize(int(src.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return
	}
	_ = unix.IoctlSetWinsize(int(dst.Fd()), unix.TIOCSWINSZ, ws)
}

// Run ejecuta el binario indicado (por defecto "agy") dentro de un PTY y oculta
// las direcciones de correo en la salida sin modificar el binario ni el protocolo TUI.
func Run(ctx context.Context, opts Options) (int, error) {
	cmdName := opts.Command
	if cmdName == "" {
		cmdName = "agy"
	}
	binPath, err := exec.LookPath(cmdName)
	if err != nil {
		return 1, fmt.Errorf("no se encontró %q en PATH: %w", cmdName, err)
	}

	stdin := opts.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}

	ptmx, pts, err := openPTY()
	if err != nil {
		return 1, err
	}
	defer ptmx.Close()

	stdinIsTTY := term.IsTerminal(int(stdin.Fd()))
	if stdinIsTTY {
		inheritWinsize(stdin, ptmx)
		oldState, rawErr := term.MakeRaw(int(stdin.Fd()))
		if rawErr == nil {
			defer func() { _ = term.Restore(int(stdin.Fd()), oldState) }()
		}
	}

	cmd := exec.CommandContext(ctx, binPath, opts.Args...)
	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
	}

	if err := cmd.Start(); err != nil {
		_ = pts.Close()
		return 1, fmt.Errorf("iniciar %s: %w", cmdName, err)
	}
	// Cerrar el extremo slave en el proceso padre para recibir EOF/EIO al salir el hijo.
	_ = pts.Close()

	// Propagar cambios de tamaño de terminal (SIGWINCH).
	if stdinIsTTY {
		winchCh := make(chan os.Signal, 1)
		done := make(chan struct{})
		signal.Notify(winchCh, syscall.SIGWINCH)
		defer func() {
			signal.Stop(winchCh)
			close(done)
		}()
		go func() {
			for {
				select {
				case <-winchCh:
					inheritWinsize(stdin, ptmx)
				case <-done:
					return
				}
			}
		}()
	}

	pauseOut := NewPauseableWriter(stdout)
	// Reenviar entrada del usuario hacia el PTY; si ConfirmBox está activo en TTY,
	// interceptar el atajo configurado para abrir el cuadro estilo OpenCode.
	go func() {
		enableOverlay := opts.ConfirmBox && stdinIsTTY
		hotkey := ParseHotkey(opts.ConfirmHotkey)
		ProxyInputWithOverlay(stdin, ptmx, pauseOut, hotkey, enableOverlay, func(in io.Reader, out io.Writer) (tui.Action, error) {
			w := 80
			if tw, _, err := term.GetSize(int(stdout.Fd())); err == nil && tw >= 30 {
				w = tw
			}
			pal := opts.Palette
			if pal.Accent == "" {
				pal, _ = theme.Resolve("gomemory", nil)
			}
			style := opts.Style
			if style == "" {
				style = theme.StyleSurface
			}
			p := render.NewPainter(pal, style, opts.Color)
			details := []string{
				"Acción rápida sobre la sesión activa de agy CLI",
				"Socrática → /socratica · HCD → /hcd · Esc → cerrar sin cambios",
			}
			return tui.RunConfirmBox(in, out, "agy CLI", details, tui.DefaultChoices(), w, p)
		})
	}()

	var dst io.Writer = pauseOut
	var filter *StreamFilter
	if !opts.NoRedact {
		filter = NewStreamFilter(pauseOut, NewRedactor(opts.Emails, opts.Mask))
		dst = filter
	}
	buf := make([]byte, 4096)
	for {
		n, readErr := ptmx.Read(buf)
		if n > 0 {
			_, _ = dst.Write(buf[:n])
		}
		if readErr != nil {
			// En Linux, al cerrarse el slave del PTY el master devuelve EIO.
			if errors.Is(readErr, io.EOF) || errors.Is(readErr, syscall.EIO) {
				break
			}
			break
		}
	}
	if filter != nil {
		_ = filter.Close()
	}

	waitErr := cmd.Wait()
	if waitErr == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, waitErr
}
