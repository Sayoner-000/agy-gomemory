//go:build linux || darwin

package pty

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

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// OverlayFunc abre el cuadro ConfirmBox en pantalla alterna cuando el usuario pulsa el atajo.
type OverlayFunc func(in io.Reader, out io.Writer, opts ports.PTYRunOptions, width int) (privacy.Action, error)

// Runner implementa ports.PTYRunnerPort sobre PTY nativo en Linux y macOS.
type Runner struct {
	env         ports.EnvPort
	openOverlay OverlayFunc
}

// NewRunner construye Runner con EnvPort inyectado y callback opcional de ConfirmBox.
func NewRunner(env ports.EnvPort, openOverlay OverlayFunc) *Runner {
	return &Runner{
		env:         env,
		openOverlay: openOverlay,
	}
}

func isShimFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	return bytes.Contains(buf[:n], []byte(install.ShimMarker))
}

func inheritWinsize(src, dst *os.File) {
	ws, err := unix.IoctlGetWinsize(int(src.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return
	}
	_ = unix.IoctlSetWinsize(int(dst.Fd()), unix.TIOCSWINSZ, ws)
}

func terminalWidth(out io.Writer) int {
	if f, ok := out.(*os.File); ok {
		if tw, _, err := term.GetSize(int(f.Fd())); err == nil && tw > 20 {
			return tw
		}
	}
	return 80
}

// Run ejecuta el binario indicado (por defecto "agy") dentro de un PTY, oculta correos
// y, cuando ConfirmBox está habilitado en TTY, activa el atajo de confirmación estilo OpenCode.
func (r *Runner) Run(ctx context.Context, opts ports.PTYRunOptions) (int, error) {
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
		realPath := filepath.Join(filepath.Dir(binPath), install.ShimRealName)
		if _, statErr := os.Stat(realPath); statErr == nil {
			binPath = realPath
		}
	}

	var stdin io.Reader = opts.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	var stdout io.Writer = opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	var stderr io.Writer = opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	// Si ya estamos dentro de un proceso envuelto por agy-gomemory, evitar doble PTY.
	if r.env != nil && r.env.Getenv("AGY_GOMEMORY_WRAPPED") == "1" {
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

	stdinFile, stdinIsFile := stdin.(*os.File)
	stdinIsTTY := stdinIsFile && term.IsTerminal(int(stdinFile.Fd()))
	if stdinIsTTY {
		inheritWinsize(stdinFile, ptmx)
		oldState, rawErr := term.MakeRaw(int(stdinFile.Fd()))
		if rawErr == nil {
			defer func() { _ = term.Restore(int(stdinFile.Fd()), oldState) }()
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
	_ = pts.Close()

	done := make(chan struct{})
	defer close(done)

	if stdinIsTTY {
		winchCh := make(chan os.Signal, 1)
		signal.Notify(winchCh, syscall.SIGWINCH)
		defer signal.Stop(winchCh)
		go func() {
			for {
				select {
				case <-winchCh:
					inheritWinsize(stdinFile, ptmx)
				case <-done:
					return
				}
			}
		}()
	}

	pauseableOut := privacy.NewPauseableWriter(stdout)
	var dst io.Writer = pauseableOut
	var filter *privacy.StreamFilter
	if !opts.NoRedact {
		filter = privacy.NewStreamFilter(pauseableOut, privacy.NewRedactor(opts.Emails, opts.Mask))
		dst = filter
	}

	overlayEnabled := opts.ConfirmBox && stdinIsTTY && r.openOverlay != nil
	hotkey := privacy.ParseHotkey(opts.ConfirmHotkey)
	go func() {
		if overlayEnabled {
			privacy.ProxyInputWithOverlay(stdin, ptmx, pauseableOut, hotkey, true, func(in io.Reader, out io.Writer) (privacy.Action, error) {
				return r.openOverlay(in, out, opts, terminalWidth(stdout))
			})
			return
		}
		_, _ = io.Copy(ptmx, stdin)
	}()

	buf := make([]byte, 4096)
	for {
		n, readErr := ptmx.Read(buf)
		if n > 0 {
			_, _ = dst.Write(buf[:n])
		}
		if readErr != nil {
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
