//go:build linux || darwin

package privacy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

const shimMarker = "# agy-gomemory-shim"

func isShimFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	return bytes.Contains(buf[:n], []byte(shimMarker))
}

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
	// Guardia anti-recursión: si binPath apunta a nuestro propio shim, resolver .agy-real.
	if isShimFile(binPath) {
		realPath := filepath.Join(filepath.Dir(binPath), ".agy-real")
		if _, statErr := os.Stat(realPath); statErr == nil {
			binPath = realPath
		}
	}

	stdin := opts.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	// Si ya estamos dentro de un proceso envuelto por agy-gomemory, evitar doble PTY.
	if os.Getenv("AGY_GOMEMORY_WRAPPED") == "1" {
		cmd := exec.CommandContext(ctx, binPath, opts.Args...)
		cmd.Stdin = stdin
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				return exitErr.ExitCode(), nil
			}
			return 1, err
		}
		return 0, nil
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
	cmd.Env = append(os.Environ(), "AGY_GOMEMORY_WRAPPED=1")
	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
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

	// Reenviar toda la entrada del usuario de forma transparente hacia el PTY
	// (sin interceptar atajos de teclado como Ctrl+O; el popup de aclaración es
	// dinámico vía hooks PreInvocation al invocar /socratica, /plan o HCD clarify).
	go func() {
		_, _ = io.Copy(ptmx, stdin)
	}()

	var dst io.Writer = stdout
	var filter *StreamFilter
	if !opts.NoRedact {
		filter = NewStreamFilter(stdout, NewRedactor(opts.Emails, opts.Mask))
		dst = filter
	}
	buf := make([]byte, 4096)
	for {
		n, readErr := ptmx.Read(buf)
		if n > 0 {
			_, _ = dst.Write(buf[:n])
		}
		if readErr != nil {
			// En Linux el master devuelve EIO al cerrarse el slave; en macOS devuelve EOF o EIO.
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
