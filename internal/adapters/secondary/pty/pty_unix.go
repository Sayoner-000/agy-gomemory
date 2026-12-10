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
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// OverlayFunc abre el cuadro ConfirmBox en pantalla alterna, por atajo (req nil)
// o por petición dinámica de un hook (req con título, detalles y opciones).
type OverlayFunc func(in io.Reader, out io.Writer, opts ports.PTYRunOptions, width, height int, req *privacy.OverlayRequest) (privacy.Action, error)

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
	defer func() { _ = f.Close() }()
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

func terminalSize(out io.Writer) (width, height int) {
	width, height = 80, 24
	if f, ok := out.(*os.File); ok {
		if tw, th, err := term.GetSize(int(f.Fd())); err == nil {
			if tw > 20 {
				width = tw
			}
			if th > 4 {
				height = th
			}
		}
	}
	return width, height
}

// forceRepaint cambia el tamaño del PTY una fila y lo restaura: el kernel envía
// SIGWINCH a agy, que repinta su interfaz completa y cubre lo que tapó el cuadro.
func forceRepaint(src, ptmx *os.File) {
	ws, err := unix.IoctlGetWinsize(int(src.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return
	}
	tmp := *ws
	if tmp.Row > 2 {
		tmp.Row--
	} else if tmp.Col > 2 {
		tmp.Col--
	}
	_ = unix.IoctlSetWinsize(int(ptmx.Fd()), unix.TIOCSWINSZ, &tmp)
	time.Sleep(repaintNudgeDelay)
	_ = unix.IoctlSetWinsize(int(ptmx.Fd()), unix.TIOCSWINSZ, ws)
}

const repaintNudgeDelay = 50 * time.Millisecond

// forwardOverlaySignals convierte cada SIGUSR1 en una petición validada en triggers.
// Si ya hay una pendiente (cuadro abierto o a punto de abrirse), descarta la nueva.
func forwardOverlaySignals(sig <-chan os.Signal, file string, triggers chan<- privacy.OverlayRequest, done <-chan struct{}) {
	for {
		select {
		case <-sig:
			req, err := readOverlayRequest(file)
			if err != nil {
				continue
			}
			select {
			case triggers <- req:
			default:
			}
		case <-done:
			return
		}
	}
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
	if r.env != nil && r.env.Getenv("AGY_GOMEMORY_WRAPPED") == "1" {
		cmd := exec.CommandContext(ctx, binPath, opts.Args...)
		cmd.Args[0] = install.AgentArgv0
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
	defer func() { _ = ptmx.Close() }()

	stdinFile, stdinIsFile := stdin.(*os.File)
	stdinIsTTY := stdinIsFile && term.IsTerminal(int(stdinFile.Fd()))
	if stdinIsTTY {
		inheritWinsize(stdinFile, ptmx)
		oldState, rawErr := term.MakeRaw(int(stdinFile.Fd()))
		if rawErr == nil {
			defer func() { _ = term.Restore(int(stdinFile.Fd()), oldState) }()
		}
	}

	// ConfirmBox dinámico: directorio privado (0700) para la petición y SIGUSR1 registrado
	// antes de arrancar agy, para que una señal temprana no termine el wrapper.
	overlayEnabled := opts.ConfirmBox && stdinIsTTY && r.openOverlay != nil
	var overlayFile string
	var usr1Ch chan os.Signal
	if overlayEnabled {
		if dir, dirErr := os.MkdirTemp("", overlayDirPattern+"*"); dirErr == nil {
			defer func() { _ = os.RemoveAll(dir) }()
			overlayFile = filepath.Join(dir, overlayRequestName)
			usr1Ch = make(chan os.Signal, 1)
			signal.Notify(usr1Ch, syscall.SIGUSR1)
			defer signal.Stop(usr1Ch)
		}
	}

	cmd := exec.CommandContext(ctx, binPath, opts.Args...)
	cmd.Args[0] = install.AgentArgv0 // herdr y similares reconocen a agy por argv[0]
	cmd.Env = childEnv(os.Environ(), os.Getpid(), overlayFile)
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

	var triggers chan privacy.OverlayRequest
	if usr1Ch != nil {
		triggers = make(chan privacy.OverlayRequest, 1)
		go forwardOverlaySignals(usr1Ch, overlayFile, triggers, done)
	}

	hotkey := privacy.ParseHotkey(opts.ConfirmHotkey)
	go func() {
		if overlayEnabled {
			// El cuadro se dibuja encima de la interfaz de agy (no en pantalla alterna).
			screen := privacy.InlineScreen(func() { forceRepaint(stdinFile, ptmx) })
			privacy.ProxyInputDynamic(privacy.StdinChannel(stdin), triggers, ptmx, pauseableOut, hotkey, screen,
				func(in io.Reader, out io.Writer, req *privacy.OverlayRequest) (privacy.Action, error) {
					w, h := terminalSize(stdout)
					return r.openOverlay(in, out, opts, w, h, req)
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
