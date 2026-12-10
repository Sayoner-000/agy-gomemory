package privacy

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ActionInsert escribe en la entrada de agy el payload propio de la opción elegida.
const ActionInsert Action = "insert"

// ActionWrite lleva al campo de respuesta libre del prompt nativo de agy.
const ActionWrite Action = "write"

// MaxOverlayChoices es el máximo de opciones por ventana (teclas rápidas 1-6).
const MaxOverlayChoices = 6

// AnswerAction identifica la opción n (1-based) de una pregunta de ask_question.
func AnswerAction(n int) Action {
	return Action("answer" + strconv.Itoa(n))
}

func isAnswerAction(a Action) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(string(a), "answer"))
	return strings.HasPrefix(string(a), "answer") && err == nil && n >= 1 && n <= MaxOverlayChoices
}

// ContinuesChain indica si tras esta acción deben abrirse las preguntas siguientes.
func (a Action) ContinuesChain() bool {
	return isAnswerAction(a)
}

// Límites defensivos de una petición de overlay recibida por IPC.
const (
	MaxOverlayRequestBytes  = 16 * 1024
	maxOverlayTitleRunes    = 80
	maxOverlayStepRunes     = 12
	maxOverlayQuestionRunes = 400
	maxOverlayDetailRunes   = 200
	maxOverlayDetails       = 10
	maxOverlayLabelRunes    = 160
	maxOverlayPayloadBytes  = 256
	maxOverlayFollowups     = 2
	arrowDown               = "\x1b[B"
)

// OverlayChoice es una opción del ConfirmBox abierto dinámicamente por un hook.
type OverlayChoice struct {
	Label   string `json:"label"`
	Action  Action `json:"action"`
	Payload string `json:"payload,omitempty"`
}

// OverlayRequest describe el ConfirmBox que un hook pide abrir en el wrapper PTY.
type OverlayRequest struct {
	Title    string          `json:"title"`
	Step     string          `json:"step,omitempty"`
	Question string          `json:"question,omitempty"`
	Details  []string        `json:"details,omitempty"`
	Choices  []OverlayChoice `json:"choices,omitempty"`
	// Followups son las preguntas siguientes; se abren solo si la elección continúa la cadena.
	Followups []OverlayRequest `json:"followups,omitempty"`
}

// ErrInvalidOverlayRequest indica una petición de overlay malformada o insegura.
var ErrInvalidOverlayRequest = errors.New("petición de overlay inválida")

func knownAction(a Action) bool {
	switch a {
	case ActionApply, ActionSkip, ActionCancel, ActionSocratica, ActionHCD, ActionDismiss, ActionInsert, ActionWrite:
		return true
	}
	return isAnswerAction(a)
}

// sanitizeText elimina controles C0/C1 (incluido ESC) y recorta a maxRunes.
func sanitizeText(s string, maxRunes int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r == utf8.RuneError || unicode.IsControl(r) {
			continue
		}
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// validPayload acepta solo "\x1b" exacto, o flechas abajo opcionales seguidas de
// texto imprimible con "\r" final opcional (navegar y elegir en el prompt de agy).
func validPayload(p string) bool {
	if p == "" || p == "\x1b" {
		return true
	}
	if len(p) > maxOverlayPayloadBytes || !utf8.ValidString(p) {
		return false
	}
	body := p
	for strings.HasPrefix(body, arrowDown) {
		body = body[len(arrowDown):]
	}
	body = strings.TrimSuffix(body, "\r")
	for _, r := range body {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// AnswerPayload devuelve las teclas que eligen la opción n (1-based) en el prompt
// nativo de agy: n-1 flechas abajo y Enter.
func AnswerPayload(n int) string {
	if n < 1 {
		n = 1
	}
	return strings.Repeat(arrowDown, n-1) + "\r"
}

// Sanitize devuelve una copia segura de la petición o ErrInvalidOverlayRequest.
func (r OverlayRequest) Sanitize() (OverlayRequest, error) {
	if len(r.Followups) > maxOverlayFollowups {
		return OverlayRequest{}, fmt.Errorf("%w: demasiadas preguntas", ErrInvalidOverlayRequest)
	}
	out, err := r.sanitizeOne()
	if err != nil {
		return OverlayRequest{}, err
	}
	for _, f := range r.Followups {
		if len(f.Followups) > 0 {
			return OverlayRequest{}, fmt.Errorf("%w: preguntas anidadas", ErrInvalidOverlayRequest)
		}
		sf, err := f.sanitizeOne()
		if err != nil {
			return OverlayRequest{}, err
		}
		out.Followups = append(out.Followups, sf)
	}
	return out, nil
}

func (r OverlayRequest) sanitizeOne() (OverlayRequest, error) {
	out := OverlayRequest{
		Title:    sanitizeText(r.Title, maxOverlayTitleRunes),
		Step:     sanitizeText(r.Step, maxOverlayStepRunes),
		Question: sanitizeText(r.Question, maxOverlayQuestionRunes),
	}
	if out.Title == "" {
		return OverlayRequest{}, fmt.Errorf("%w: título vacío", ErrInvalidOverlayRequest)
	}
	if len(r.Details) > maxOverlayDetails || len(r.Choices) > MaxOverlayChoices {
		return OverlayRequest{}, fmt.Errorf("%w: demasiados elementos", ErrInvalidOverlayRequest)
	}
	for _, d := range r.Details {
		if s := sanitizeText(d, maxOverlayDetailRunes); s != "" {
			out.Details = append(out.Details, s)
		}
	}
	for _, c := range r.Choices {
		label := sanitizeText(c.Label, maxOverlayLabelRunes)
		if label == "" || !knownAction(c.Action) || !validPayload(c.Payload) {
			return OverlayRequest{}, fmt.Errorf("%w: opción %q", ErrInvalidOverlayRequest, c.Label)
		}
		if c.Action == ActionInsert && c.Payload == "" {
			return OverlayRequest{}, fmt.Errorf("%w: insert sin payload", ErrInvalidOverlayRequest)
		}
		out.Choices = append(out.Choices, OverlayChoice{Label: label, Action: c.Action, Payload: c.Payload})
	}
	return out, nil
}

// PayloadFor devuelve el payload propio de la opción con esa acción, o el de PayloadFor(a).
func (r *OverlayRequest) PayloadFor(a Action) []byte {
	if r != nil {
		for _, c := range r.Choices {
			if c.Action == a && c.Payload != "" {
				return []byte(c.Payload)
			}
		}
	}
	return PayloadFor(a)
}

// ChanReader adapta un canal de trozos de stdin a io.Reader para que el ConfirmBox
// lea teclas sin competir con el proxy por el descriptor real.
type ChanReader struct {
	ch      <-chan []byte
	pending []byte
	eof     bool
}

// NewChanReader construye un ChanReader sobre ch.
func NewChanReader(ch <-chan []byte) *ChanReader {
	return &ChanReader{ch: ch}
}

func (r *ChanReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		b, ok := <-r.ch
		if !ok {
			r.eof = true
			return 0, io.EOF
		}
		r.pending = b
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

// HasPending informa si hay bytes disponibles antes de timeoutMs, sin bloquear más.
// Lo usa el lector de teclas para distinguir Esc aislado de una secuencia CSI.
func (r *ChanReader) HasPending(timeoutMs int) bool {
	if len(r.pending) > 0 {
		return true
	}
	if r.eof {
		return false
	}
	timer := time.NewTimer(time.Duration(timeoutMs) * time.Millisecond)
	defer timer.Stop()
	select {
	case b, ok := <-r.ch:
		if !ok {
			r.eof = true
			return false
		}
		r.pending = b
		return len(b) > 0
	case <-timer.C:
		return false
	}
}

// StdinChannel lee in en una goroutine y entrega copias de cada trozo; cierra al EOF/error.
func StdinChannel(in io.Reader) <-chan []byte {
	ch := make(chan []byte, 16)
	go func() {
		defer close(ch)
		buf := make([]byte, 256)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				ch <- chunk
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}
