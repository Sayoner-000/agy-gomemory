package privacy

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestOverlayRequestSanitize(t *testing.T) {
	req := OverlayRequest{
		Title:   "Plan\x1b[31m rojo\x07",
		Details: []string{"línea\r\n con\x9b control", "   "},
		Choices: []OverlayChoice{
			{Label: "Continuar", Action: ActionDismiss},
			{Label: "Insertar /socratica", Action: ActionInsert, Payload: "/socratica "},
			{Label: "Cancelar", Action: ActionSkip, Payload: "\x1b"},
		},
	}
	got, err := req.Sanitize()
	if err != nil {
		t.Fatalf("Sanitize: %v", err)
	}
	if got.Title != "Plan[31m rojo" {
		t.Fatalf("title=%q", got.Title)
	}
	if len(got.Details) != 1 || got.Details[0] != "línea con control" {
		t.Fatalf("details=%q", got.Details)
	}
	if len(got.Choices) != 3 {
		t.Fatalf("choices=%d", len(got.Choices))
	}

	bad := []OverlayRequest{
		{Title: ""},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: "rm -rf"}}},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: ActionInsert}}},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: ActionInsert, Payload: "\x1b[2J"}}},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: ActionInsert, Payload: "a\rb"}}},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: ActionInsert, Payload: strings.Repeat("a", 300)}}},
		{Title: "x", Details: make([]string, 11)},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: "answer7"}}},
		{Title: "x", Choices: []OverlayChoice{{Label: "a", Action: AnswerAction(1), Payload: "\x1b[A\r"}}},
		{Title: "x", Followups: []OverlayRequest{{Title: "a"}, {Title: "b"}, {Title: "c"}}},
		{Title: "x", Followups: []OverlayRequest{{Title: "a", Followups: []OverlayRequest{{Title: "b"}}}}},
		{Title: "x", Followups: []OverlayRequest{{Title: ""}}},
	}
	for i, b := range bad {
		if _, err := b.Sanitize(); !errors.Is(err, ErrInvalidOverlayRequest) {
			t.Fatalf("caso %d: esperaba ErrInvalidOverlayRequest, got %v", i, err)
		}
	}
	if _, err := (OverlayRequest{Title: "x", Choices: []OverlayChoice{{Label: "ok", Action: ActionInsert, Payload: "/hcd-clarify\r"}}}).Sanitize(); err != nil {
		t.Fatalf("payload con \\r final debía aceptarse: %v", err)
	}
}

func TestProxyInputDynamicChainsFollowupsOnlyOnAnswer(t *testing.T) {
	req := OverlayRequest{
		Title: "Pregunta", Step: "1/2",
		Choices: []OverlayChoice{{Label: "A", Action: AnswerAction(2), Payload: AnswerPayload(2)}},
		Followups: []OverlayRequest{{
			Title: "Pregunta", Step: "2/2",
			Choices: []OverlayChoice{{Label: "B", Action: AnswerAction(1), Payload: AnswerPayload(1)}},
		}},
	}
	for _, tc := range []struct {
		name    string
		first   Action
		wantPTY string
		steps   []string
	}{
		{"respuesta_encadena", AnswerAction(2), "\x1b[B\r\r", []string{"1/2", "2/2"}},
		{"esc_corta", ActionDismiss, "", []string{"1/2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdinCh := make(chan []byte)
			triggers := make(chan OverlayRequest)
			var ptyIn, rawOut bytes.Buffer
			pw := NewPauseableWriter(&rawOut)
			var steps []string
			done := make(chan struct{})
			go func() {
				defer close(done)
				ProxyInputDynamic(stdinCh, triggers, &ptyIn, pw, 0x0f, OverlayScreen{}, func(_ io.Reader, _ io.Writer, r *OverlayRequest) (Action, error) {
					steps = append(steps, r.Step)
					if r.Step == "1/2" {
						return tc.first, nil
					}
					return AnswerAction(1), nil
				})
			}()
			triggers <- req
			close(stdinCh)
			<-done
			if strings.Join(steps, ",") != strings.Join(tc.steps, ",") || ptyIn.String() != tc.wantPTY {
				t.Fatalf("steps=%v ptyIn=%q", steps, ptyIn.String())
			}
		})
	}
}

func TestOverlayRequestPayloadFor(t *testing.T) {
	var nilReq *OverlayRequest
	if string(nilReq.PayloadFor(ActionHCD)) != "/hcd\r" {
		t.Fatal("nil req debe usar PayloadFor por defecto")
	}
	req := &OverlayRequest{Choices: []OverlayChoice{{Label: "i", Action: ActionInsert, Payload: "/plan "}}}
	if string(req.PayloadFor(ActionInsert)) != "/plan " {
		t.Fatal("insert debe usar payload propio")
	}
	if string(req.PayloadFor(ActionSkip)) != "\x1b" {
		t.Fatal("skip sin payload propio debe usar el por defecto")
	}
	if req.PayloadFor(ActionDismiss) != nil {
		t.Fatal("dismiss no inyecta nada")
	}
}

func TestChanReaderHasPendingAndEOF(t *testing.T) {
	ch := make(chan []byte, 2)
	r := NewChanReader(ch)
	start := time.Now()
	if r.HasPending(20) {
		t.Fatal("sin datos no debía haber pendientes")
	}
	if time.Since(start) > time.Second {
		t.Fatal("HasPending no respetó el timeout")
	}
	ch <- []byte("ab")
	if !r.HasPending(20) {
		t.Fatal("esperaba datos pendientes")
	}
	var b [1]byte
	if n, _ := r.Read(b[:]); n != 1 || b[0] != 'a' {
		t.Fatalf("read=%q", b[:n])
	}
	close(ch)
	if n, _ := r.Read(b[:]); n != 1 || b[0] != 'b' {
		t.Fatalf("read2=%q", b[:n])
	}
	if _, err := r.Read(b[:]); err != io.EOF {
		t.Fatalf("esperaba EOF, got %v", err)
	}
}

func TestProxyInputDynamicInlineScreenNoAltScreenAndRepaints(t *testing.T) {
	stdinCh := make(chan []byte, 2)
	stdinCh <- []byte("a\x0fb")
	close(stdinCh)
	var ptyIn, rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)
	var order []string
	screen := InlineScreen(func() { order = append(order, "repaint:"+rawOut.String()) })
	ProxyInputDynamic(stdinCh, nil, &ptyIn, pw, 0x0f, screen, func(_ io.Reader, out io.Writer, _ *OverlayRequest) (Action, error) {
		_, _ = pw.Write([]byte("[agy]")) // salida de agy retenida mientras el cuadro está abierto
		_, _ = io.WriteString(out, "[box]")
		return ActionDismiss, nil
	})
	if strings.Contains(rawOut.String(), "\x1b[?1049") {
		t.Fatalf("modo en línea no debe usar pantalla alterna: %q", rawOut.String())
	}
	if len(order) != 1 || !strings.HasSuffix(order[0], "[agy]") {
		t.Fatalf("el repintado debe ocurrir una vez y tras volcar la salida retenida: %q", order)
	}
	if ptyIn.String() != "ab" {
		t.Fatalf("ptyIn=%q", ptyIn.String())
	}
}

func TestProxyInputDynamicTriggerOpensWithRequest(t *testing.T) {
	stdinCh := make(chan []byte)
	triggers := make(chan OverlayRequest) // sin buffer: el envío espera a que el proxy lo tome
	var ptyIn, rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)
	done := make(chan struct{})

	var gotReq *OverlayRequest
	var gotKey byte
	go func() {
		defer close(done)
		ProxyInputDynamic(stdinCh, triggers, &ptyIn, pw, 0x0f, AltScreen(), func(in io.Reader, out io.Writer, req *OverlayRequest) (Action, error) {
			gotReq = req
			var k [1]byte
			_, _ = in.Read(k[:]) // la tecla llega por el mismo canal de stdin
			gotKey = k[0]
			return ActionInsert, nil
		})
	}()

	stdinCh <- []byte("ab")
	triggers <- OverlayRequest{Title: "Plan", Choices: []OverlayChoice{{Label: "Insertar", Action: ActionInsert, Payload: "/socratica "}}}
	stdinCh <- []byte("\r")
	stdinCh <- []byte("c")
	close(stdinCh)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ProxyInputDynamic no terminó")
	}
	if gotReq == nil || gotReq.Title != "Plan" {
		t.Fatalf("req=%+v", gotReq)
	}
	if gotKey != '\r' {
		t.Fatalf("el overlay debía leer \\r del canal, got %q", gotKey)
	}
	if ptyIn.String() != "ab/socratica c" {
		t.Fatalf("ptyIn=%q", ptyIn.String())
	}
	if !strings.Contains(rawOut.String(), "\x1b[?1049h") || !strings.Contains(rawOut.String(), "\x1b[?1049l") {
		t.Fatalf("faltan secuencias de pantalla alterna: %q", rawOut.String())
	}
}
