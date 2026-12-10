package privacy

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	altScreenEnter    = "\x1b[?1049h"
	altScreenExit     = "\x1b[?1049l"
	kittyKbdPushBasic = "\x1b[>0u"
	kittyKbdPop       = "\x1b[<u"
	defaultHotkey     = byte(0x0f) // Ctrl+O
)

// Action identifica la decisión elegida en el cuadro de confirmación estilo OpenCode.
type Action string

const (
	ActionApply     Action = "apply"
	ActionSkip      Action = "skip"
	ActionCancel    Action = "cancel"
	ActionSocratica Action = "socratica"
	ActionHCD       Action = "hcd"
	ActionDismiss   Action = "dismiss"
)

// PayloadFor devuelve la secuencia exacta a inyectar en el PTY de agy para cada acción.
func PayloadFor(a Action) []byte {
	switch a {
	case ActionApply:
		return []byte("\r")
	case ActionSkip:
		return []byte("\x1b")
	case ActionCancel:
		return []byte("\x03")
	case ActionSocratica:
		return []byte("/socratica ")
	case ActionHCD:
		return []byte("/hcd\r")
	default:
		return nil
	}
}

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

type hotkeyMatch int

const (
	hotkeyNoMatch hotkeyMatch = iota
	hotkeyPress
	hotkeyRelease
)

// matchCSIHotkey comprueba si una secuencia CSI (sin el prefijo "\x1b[") corresponde
// al atajo Ctrl+<letra> en protocolo Kitty (CSI u) o xterm modifyOtherKeys.
func matchCSIHotkey(body []byte, final byte, hotkey byte) hotkeyMatch {
	if hotkey < 1 || hotkey > 26 {
		return hotkeyNoMatch
	}
	lower := int('a' + (hotkey - 1))
	upper := int('A' + (hotkey - 1))
	params := strings.Split(string(body), ";")

	switch final {
	case 'u':
		// Kitty keyboard protocol: <key>[:<shifted>[:<base>]];<mod>[:<event>]u
		if len(params) < 2 {
			return hotkeyNoMatch
		}
		keyStr := strings.SplitN(params[0], ":", 2)[0]
		keyCode, err := strconv.Atoi(keyStr)
		if err != nil || (keyCode != lower && keyCode != upper) {
			return hotkeyNoMatch
		}
		modParts := strings.SplitN(params[1], ":", 2)
		mod, err := strconv.Atoi(modParts[0])
		if err != nil || !isCtrlOnlyMod(mod) {
			return hotkeyNoMatch
		}
		if len(modParts) == 2 && modParts[1] == "3" {
			return hotkeyRelease
		}
		return hotkeyPress
	case '~':
		// xterm modifyOtherKeys: 27;<mod>;<codepoint>~
		if len(params) != 3 || params[0] != "27" {
			return hotkeyNoMatch
		}
		mod, err1 := strconv.Atoi(params[1])
		keyCode, err2 := strconv.Atoi(params[2])
		if err1 != nil || err2 != nil {
			return hotkeyNoMatch
		}
		if (keyCode == lower || keyCode == upper) && isCtrlOnlyMod(mod) {
			return hotkeyPress
		}
	}
	return hotkeyNoMatch
}

func isCtrlOnlyMod(mod int) bool {
	if mod < 1 {
		return false
	}
	bits := mod - 1
	// Ctrl = bit 2 (4); excluir Alt (2) y Super (8).
	return (bits&4) != 0 && (bits&(2|8)) == 0
}

// ProxyInputWithOverlay reenvía in -> ptyIn. Si enabled es true y detecta hotkey
// (en modo legacy, Kitty CSI u o xterm modifyOtherKeys), abre el overlay en pantalla
// alterna temporal e inyecta el payload de la acción elegida.
func ProxyInputWithOverlay(
	in io.Reader,
	ptyIn io.Writer,
	termOut *PauseableWriter,
	hotkey byte,
	enabled bool,
	openOverlay func(in io.Reader, out io.Writer) (Action, error),
) {
	if !enabled || openOverlay == nil {
		_, _ = io.Copy(ptyIn, in)
		return
	}
	ProxyInputDynamic(StdinChannel(in), nil, ptyIn, termOut, hotkey, AltScreen(),
		func(r io.Reader, w io.Writer, _ *OverlayRequest) (Action, error) { return openOverlay(r, w) })
}

// OverlayScreen define cómo se presenta el overlay respecto a la interfaz de agy.
type OverlayScreen struct {
	// Enter y Exit se escriben al abrir y al cerrar el cuadro (p. ej. pantalla alterna).
	Enter, Exit string
	// AfterClose se invoca tras volcar la salida retenida (p. ej. forzar un repintado).
	AfterClose func()
	// ChainDelay es la espera entre responder una pregunta y abrir la siguiente,
	// para que agy muestre su prompt nativo de la pregunta siguiente.
	ChainDelay time.Duration
}

// AltScreen presenta el cuadro en pantalla alterna, separado de la interfaz de agy.
func AltScreen() OverlayScreen {
	return OverlayScreen{Enter: altScreenEnter, Exit: altScreenExit}
}

// InlineScreen dibuja el cuadro sobre la interfaz de agy; afterClose debe hacer que
// agy repinte lo que el cuadro tapó.
func InlineScreen(afterClose func()) OverlayScreen {
	return OverlayScreen{AfterClose: afterClose, ChainDelay: defaultChainDelay}
}

const defaultChainDelay = 400 * time.Millisecond

// OverlayOpener abre el ConfirmBox; req es nil cuando lo abre el atajo de teclado.
type OverlayOpener func(in io.Reader, out io.Writer, req *OverlayRequest) (Action, error)

// ProxyInputDynamic reenvía stdinCh -> ptyIn y abre el overlay tanto por atajo como
// por cada petición recibida en triggers (disparador dinámico desde hooks).
// Mientras el overlay está abierto, este lee las teclas del mismo stdinCh mediante
// ChanReader, así que nunca hay dos lectores compitiendo por el terminal.
// Termina cuando stdinCh se cierra.
func ProxyInputDynamic(
	stdinCh <-chan []byte,
	triggers <-chan OverlayRequest,
	ptyIn io.Writer,
	termOut *PauseableWriter,
	hotkey byte,
	screen OverlayScreen,
	openOverlay OverlayOpener,
) {
	openOne := func(req *OverlayRequest) (Action, bool) {
		keys := NewChanReader(stdinCh)
		termOut.Pause()
		_, _ = io.WriteString(termOut.Raw(), screen.Enter+kittyKbdPushBasic)
		action, ovErr := openOverlay(keys, termOut.Raw(), req)
		_, _ = io.WriteString(termOut.Raw(), kittyKbdPop+screen.Exit)
		_ = termOut.Resume()
		if screen.AfterClose != nil {
			screen.AfterClose()
		}
		if ovErr != nil {
			return action, false
		}
		if payload := req.PayloadFor(action); len(payload) > 0 {
			_, _ = ptyIn.Write(payload)
		}
		return action, true
	}
	triggerOverlay := func(req *OverlayRequest) {
		action, ok := openOne(req)
		if req == nil {
			return
		}
		for i := range req.Followups {
			if !ok || !action.ContinuesChain() {
				return
			}
			if screen.ChainDelay > 0 {
				time.Sleep(screen.ChainDelay)
			}
			action, ok = openOne(&req.Followups[i])
		}
	}

	for {
		var chunk []byte
		select {
		case c, ok := <-stdinCh:
			if !ok {
				return
			}
			chunk = c
		case req := <-triggers:
			r := req
			triggerOverlay(&r)
			continue
		}
		{
			i := 0
			for i < len(chunk) {
				b := chunk[i]
				if b == hotkey {
					triggerOverlay(nil)
					i++
					continue
				}
				if b == 0x1b && i+1 < len(chunk) && chunk[i+1] == '[' {
					end := i + 2
					for end < len(chunk) && (chunk[end] < 0x40 || chunk[end] > 0x7e) {
						end++
					}
					if end < len(chunk) {
						match := matchCSIHotkey(chunk[i+2:end], chunk[end], hotkey)
						switch match {
						case hotkeyPress:
							triggerOverlay(nil)
							i = end + 1
							continue
						case hotkeyRelease:
							i = end + 1
							continue
						default:
							_, _ = ptyIn.Write(chunk[i : end+1])
							i = end + 1
							continue
						}
					}
				}
				_, _ = ptyIn.Write(chunk[i : i+1])
				i++
			}
		}
	}
}
