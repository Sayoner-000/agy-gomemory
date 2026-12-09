package privacy

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// emailPattern coincide con direcciones de correo estándar en texto plano.
var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)

// ansiPattern coincide con secuencias de escape ANSI (CSI, OSC y escapes cortos)
// para no consumir nunca sus parámetros (p. ej. "160m" antes de un correo).
var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)

// Redactor oculta o enmascara correos preservando el ancho visual en columnas
// para no descuadrar los bordes del TUI de Antigravity CLI.
type Redactor struct {
	Emails []string
	Mask   string
}

// NewRedactor crea un redactor normalizando la lista de correos explícitos.
func NewRedactor(emails []string, mask string) *Redactor {
	var clean []string
	for _, e := range emails {
		e = strings.TrimSpace(e)
		if e != "" {
			clean = append(clean, e)
		}
	}
	return &Redactor{
		Emails: clean,
		Mask:   mask,
	}
}

// replacementFor construye un reemplazo con el mismo ancho visible (en runas)
// que el correo original para mantener alineados los bordes del TUI.
func (r *Redactor) replacementFor(matchLen int) []byte {
	if matchLen <= 0 {
		return nil
	}
	if r.Mask == "" {
		return bytes.Repeat([]byte(" "), matchLen)
	}
	runes := []rune(r.Mask)
	if len(runes) >= matchLen {
		return []byte(string(runes[:matchLen]))
	}
	pad := matchLen - len(runes)
	out := make([]byte, 0, len(r.Mask)+pad)
	out = append(out, r.Mask...)
	for i := 0; i < pad; i++ {
		out = append(out, ' ')
	}
	return out
}

// RedactBytes reemplaza las coincidencias en b preservando intactas las secuencias ANSI.
func (r *Redactor) RedactBytes(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	locs := ansiPattern.FindAllIndex(b, -1)
	if len(locs) == 0 {
		return r.redactPlain(b)
	}
	var out bytes.Buffer
	out.Grow(len(b))
	last := 0
	for _, loc := range locs {
		if loc[0] > last {
			out.Write(r.redactPlain(b[last:loc[0]]))
		}
		out.Write(b[loc[0]:loc[1]])
		last = loc[1]
	}
	if last < len(b) {
		out.Write(r.redactPlain(b[last:]))
	}
	return out.Bytes()
}

func (r *Redactor) redactPlain(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	if len(r.Emails) == 0 {
		return emailPattern.ReplaceAllFunc(b, func(m []byte) []byte {
			return r.replacementFor(utf8.RuneCount(m))
		})
	}
	// Modo correos explícitos (insensible a mayúsculas/minúsculas).
	out := make([]byte, len(b))
	copy(out, b)
	for _, target := range r.Emails {
		tLen := utf8.RuneCountInString(target)
		rep := r.replacementFor(tLen)
		out = replaceCaseInsensitive(out, []byte(target), rep)
	}
	return out
}

func replaceCaseInsensitive(src, target, repl []byte) []byte {
	if len(target) == 0 || len(src) < len(target) {
		return src
	}
	lowSrc := bytes.ToLower(src)
	lowTarget := bytes.ToLower(target)
	var buf bytes.Buffer
	buf.Grow(len(src))
	i := 0
	for {
		idx := bytes.Index(lowSrc[i:], lowTarget)
		if idx < 0 {
			buf.Write(src[i:])
			break
		}
		buf.Write(src[i : i+idx])
		buf.Write(repl)
		i += idx + len(target)
	}
	return buf.Bytes()
}

// isEmailByte indica si el byte puede formar parte de un correo electrónico.
func isEmailByte(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '.' || c == '_' || c == '%' || c == '+' || c == '-' || c == '@'
}

const (
	maxTailHold   = 128
	defaultFlushD = 8 * time.Millisecond
)

// StreamFilter redacta un flujo PTY manejando correos divididos entre dos Read().
// Retiene brevemente un sufijo parcial si termina en caracteres válidos de correo
// y lo vacía automáticamente tras FlushDelay para no añadir latencia perceptible.
type StreamFilter struct {
	mu         sync.Mutex
	dst        io.Writer
	redactor   *Redactor
	pending    []byte
	flushDelay time.Duration
	timer      *time.Timer
	closed     bool
}

// NewStreamFilter crea un filtro de salida seguro para concurrencia.
func NewStreamFilter(dst io.Writer, r *Redactor) *StreamFilter {
	return &StreamFilter{
		dst:        dst,
		redactor:   r,
		flushDelay: defaultFlushD,
	}
}

// Write procesa p, emite de inmediato la parte segura y retiene un posible correo partido.
func (f *StreamFilter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}

	data := make([]byte, 0, len(f.pending)+len(p))
	data = append(data, f.pending...)
	data = append(data, p...)
	f.pending = nil

	// Calcular sufijo potencialmente incompleto (correo o secuencia ANSI partida).
	tailStart := len(data)
	// Si hay un ESC sin cerrar cerca del final, retener desde ese ESC.
	escIdx := bytes.LastIndexByte(data, 0x1b)
	if escIdx >= 0 && len(data)-escIdx < maxTailHold && !ansiPattern.Match(data[escIdx:]) {
		tailStart = escIdx
	} else {
		for tailStart > 0 && isEmailByte(data[tailStart-1]) && len(data)-tailStart < maxTailHold {
			tailStart--
		}
		// Si justo antes del sufijo hay una secuencia ANSI incompleta no aplica,
		// pero si termina dentro de una secuencia ANSI completa (p. ej. "...160m"),
		// no retener bytes de la secuencia ANSI.
		if tailStart < len(data) {
			if locs := ansiPattern.FindAllIndex(data, -1); len(locs) > 0 {
				lastEnd := locs[len(locs)-1][1]
				if tailStart < lastEnd {
					tailStart = lastEnd
				}
			}
		}
	}

	// Si el sufijo es toda la longitud máxima o vacío, emitir todo.
	var toEmit []byte
	if tailStart < len(data) && len(data)-tailStart < maxTailHold {
		toEmit = data[:tailStart]
		f.pending = append([]byte(nil), data[tailStart:]...)
		if !f.closed && f.flushDelay > 0 {
			f.timer = time.AfterFunc(f.flushDelay, func() {
				_ = f.Flush()
			})
		}
	} else {
		toEmit = data
	}

	if len(toEmit) > 0 {
		redacted := f.redactor.RedactBytes(toEmit)
		if _, err := f.dst.Write(redacted); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush vacía cualquier sufijo pendiente aplicando la redacción antes de escribirlo.
func (f *StreamFilter) Flush() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	if len(f.pending) == 0 {
		return nil
	}
	redacted := f.redactor.RedactBytes(f.pending)
	f.pending = nil
	_, err := f.dst.Write(redacted)
	return err
}

// Close detiene el temporizador y vacía el buffer pendiente.
func (f *StreamFilter) Close() error {
	f.mu.Lock()
	f.closed = true
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	pending := f.pending
	f.pending = nil
	f.mu.Unlock()

	if len(pending) == 0 {
		return nil
	}
	_, err := f.dst.Write(f.redactor.RedactBytes(pending))
	return err
}
