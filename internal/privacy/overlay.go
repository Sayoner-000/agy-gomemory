package privacy

import (
	"bytes"
	"io"
	"strings"
	"sync"

	"github.com/Sayoner-000/agy-gomemory/internal/tui"
)

const (
	altScreenEnter = "\x1b[?1049h"
	altScreenExit  = "\x1b[?1049l"
	defaultHotkey  = byte(0x0f) // Ctrl+O
)

// ParseHotkey traduce especificaciones como "ctrl+o" o "ctrl+g" al byte de control.
// Si está vacío o no es válido, devuelve Ctrl+O (0x0f).
func ParseHotkey(spec string) byte {
	s := strings.ToLower(strings.TrimSpace(spec))
	if strings.HasPrefix(s, "ctrl+") && len(s) == 6 {
		c := s[5]
		if c >= 'a' && c <= 'z' {
			return byte(c - 'a' + 1)
		}
	}
	return defaultHotkey
}

// PauseableWriter permite pausar temporalmente la salida del PTY hacia el terminal
// mientras el cuadro ConfirmBox ocupa la pantalla alterna, sin perder ningún byte.
type PauseableWriter struct {
	mu     sync.Mutex
	dst    io.Writer
	paused bool
	buf    bytes.Buffer
}

// NewPauseableWriter envuelve dst con soporte de pausa y reanudación thread-safe.
func NewPauseableWriter(dst io.Writer) *PauseableWriter {
	return &PauseableWriter{dst: dst}
}

func (w *PauseableWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.paused {
		return w.buf.Write(p)
	}
	return w.dst.Write(p)
}

// Pause retiene escrituras entrantes en memoria hasta Resume.
func (w *PauseableWriter) Pause() {
	w.mu.Lock()
	w.paused = true
	w.mu.Unlock()
}

// Resume desactiva la pausa y vuelca los bytes acumulados en orden.
func (w *PauseableWriter) Resume() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.paused = false
	if w.buf.Len() == 0 {
		return nil
	}
	_, err := w.dst.Write(w.buf.Bytes())
	w.buf.Reset()
	return err
}

// Raw devuelve el writer subyacente para dibujar directamente en pantalla alterna.
func (w *PauseableWriter) Raw() io.Writer {
	return w.dst
}

// ProxyInputWithOverlay reenvía in -> ptyIn. Si enabled es true y detecta hotkey,
// abre el overlay en pantalla alterna temporal e inyecta el payload de la acción elegida.
func ProxyInputWithOverlay(
	in io.Reader,
	ptyIn io.Writer,
	termOut *PauseableWriter,
	hotkey byte,
	enabled bool,
	openOverlay func(in io.Reader, out io.Writer) (tui.Action, error),
) {
	if !enabled || openOverlay == nil {
		_, _ = io.Copy(ptyIn, in)
		return
	}
	buf := make([]byte, 1)
	for {
		n, err := in.Read(buf)
		if n > 0 {
			b := buf[0]
			if b == hotkey {
				termOut.Pause()
				_, _ = io.WriteString(termOut.Raw(), altScreenEnter)
				action, ovErr := openOverlay(in, termOut.Raw())
				_, _ = io.WriteString(termOut.Raw(), altScreenExit)
				_ = termOut.Resume()
				if ovErr == nil {
					if payload := tui.PayloadFor(action); len(payload) > 0 {
						_, _ = ptyIn.Write(payload)
					}
				}
			} else {
				_, _ = ptyIn.Write(buf[:1])
			}
		}
		if err != nil {
			return
		}
	}
}
