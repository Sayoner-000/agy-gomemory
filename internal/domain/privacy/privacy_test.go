package privacy

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func TestRedactBytesPreservesBoxWidthCustomMaskExplicitAndANSI(t *testing.T) {
	r := NewRedactor(nil, "")
	in := "│  Antigravity CLI   usuario.secreto@empresa.com   │"
	got := string(r.RedactBytes([]byte(in)))
	if strings.Contains(got, "@") || len([]rune(got)) != len([]rune(in)) {
		t.Fatalf("redacción inválida: %q", got)
	}

	rMask := NewRedactor(nil, "[oculto]")
	in2 := "│  a@b.co  │  admin@empresa.com  │"
	got2 := string(rMask.RedactBytes([]byte(in2)))
	if strings.Contains(got2, "@") || len([]rune(got2)) != len([]rune(in2)) || !strings.Contains(got2, "│  [ocult  │") {
		t.Fatalf("máscara custom inválida: %q", got2)
	}

	rExp := NewRedactor([]string{"Admin@Empresa.COM"}, "***")
	in3 := "cuenta=admin@empresa.com soporte=help@other.org"
	got3 := string(rExp.RedactBytes([]byte(in3)))
	if strings.Contains(strings.ToLower(got3), "admin@empresa.com") || !strings.Contains(got3, "help@other.org") {
		t.Fatalf("modo explícito inválido: %q", got3)
	}

	inANSI := "\x1b[38;2;140;150;160muser@corp.io\x1b[0m"
	wantANSI := "\x1b[38;2;140;150;160m            \x1b[0m"
	if gotANSI := string(r.RedactBytes([]byte(inANSI))); gotANSI != wantANSI {
		t.Fatalf("ANSI alterado: got=%q want=%q", gotANSI, wantANSI)
	}
}

func TestStreamFilterSplitAcrossChunksAndAutoFlush(t *testing.T) {
	dst := &syncBuffer{}
	f := NewStreamFilter(dst, NewRedactor(nil, "[priv]"))
	f.flushDelay = 25 * time.Millisecond

	for _, c := range []string{"│ Antigravity  jua", "n.perez@empr", "esa.com  │\n"} {
		if _, err := f.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got := dst.String()
	if strings.Contains(got, "@") || !strings.Contains(got, "[priv]") {
		t.Fatalf("correo filtrado en chunks partidos: %q", got)
	}

	dst2 := &syncBuffer{}
	f2 := NewStreamFilter(dst2, NewRedactor(nil, ""))
	f2.flushDelay = 15 * time.Millisecond
	_, _ = f2.Write([]byte("hola"))
	time.Sleep(50 * time.Millisecond)
	if dst2.String() != "hola" {
		t.Fatalf("no se vació texto tras flushDelay: got=%q", dst2.String())
	}
	_ = f2.Close()
}

func TestConfirmOverlayHotkeyPayloadsAndAltScreen(t *testing.T) {
	if ParseHotkey("ctrl+o") != 0x0f || ParseHotkey("") != 0x0f || ParseHotkey("ctrl+g") != 0x07 {
		t.Fatal("ParseHotkey inesperado")
	}
	cases := map[Action]string{
		ActionApply:     "\r",
		ActionSkip:      "\x1b",
		ActionCancel:    "\x03",
		ActionSocratica: "/socratica ",
		ActionHCD:       "/hcd\r",
		ActionDismiss:   "",
	}
	for a, want := range cases {
		if got := string(PayloadFor(a)); got != want {
			t.Fatalf("PayloadFor(%q)=%q want %q", a, got, want)
		}
	}

	var ptyIn, rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)
	in := bytes.NewBuffer([]byte("hola\x0fmundo"))
	ProxyInputWithOverlay(in, &ptyIn, pw, 0x0f, true, func(_ io.Reader, out io.Writer) (Action, error) {
		_, _ = pw.Write([]byte("[buffered-pty]"))
		_, _ = io.WriteString(out, "[confirm-box]")
		return ActionSocratica, nil
	})
	if ptyIn.String() != "hola/socratica mundo" {
		t.Fatalf("ptyIn=%q", ptyIn.String())
	}
	outStr := rawOut.String()
	enterIdx := strings.Index(outStr, "\x1b[?1049h")
	exitIdx := strings.Index(outStr, "\x1b[?1049l")
	bufIdx := strings.Index(outStr, "[buffered-pty]")
	if enterIdx < 0 || exitIdx < enterIdx || bufIdx < exitIdx {
		t.Fatalf("orden alt-screen/buffer inválido: %q", outStr)
	}

	// Disabled passthrough & Dismiss.
	ptyIn.Reset()
	ProxyInputWithOverlay(bytes.NewBuffer([]byte("a\x0fb")), &ptyIn, pw, 0x0f, false, func(_ io.Reader, _ io.Writer) (Action, error) {
		t.Fatal("overlay no debía abrirse")
		return ActionApply, nil
	})
	if ptyIn.String() != "a\x0fb" {
		t.Fatalf("disabled passthrough=%q", ptyIn.String())
	}
	ptyIn.Reset()
	ProxyInputWithOverlay(bytes.NewBuffer([]byte("x\x0fy")), &ptyIn, pw, 0x0f, true, func(_ io.Reader, _ io.Writer) (Action, error) {
		return ActionDismiss, nil
	})
	if ptyIn.String() != "xy" {
		t.Fatalf("dismiss=%q", ptyIn.String())
	}
}

func TestConfirmOverlayKittyCSIuAndModifyOtherKeys(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantPTY   string
		wantOpens int
	}{
		{
			name:      "kitty_csi_u_ctrl_o",
			input:     "hi\x1b[111;5u!",
			wantPTY:   "hi/hcd\r!",
			wantOpens: 1,
		},
		{
			name:      "kitty_csi_u_press_and_release_discarded",
			input:     "a\x1b[111;5:1u\x1b[111;5:3ub",
			wantPTY:   "a/hcd\rb",
			wantOpens: 1,
		},
		{
			name:      "kitty_csi_u_alternate_key",
			input:     "\x1b[111:79;5u",
			wantPTY:   "/hcd\r",
			wantOpens: 1,
		},
		{
			name:      "xterm_modify_other_keys",
			input:     "x\x1b[27;5;111~y",
			wantPTY:   "x/hcd\ry",
			wantOpens: 1,
		},
		{
			name:      "passthrough_other_csi_and_ctrl_alt_o",
			input:     "\x1b[C\x1b[111;7u\x1b",
			wantPTY:   "\x1b[C\x1b[111;7u\x1b",
			wantOpens: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ptyIn, rawOut bytes.Buffer
			pw := NewPauseableWriter(&rawOut)
			opens := 0
			ProxyInputWithOverlay(bytes.NewBufferString(tc.input), &ptyIn, pw, 0x0f, true, func(_ io.Reader, _ io.Writer) (Action, error) {
				opens++
				return ActionHCD, nil
			})
			if opens != tc.wantOpens {
				t.Fatalf("opens=%d want %d", opens, tc.wantOpens)
			}
			if ptyIn.String() != tc.wantPTY {
				t.Fatalf("ptyIn=%q want %q", ptyIn.String(), tc.wantPTY)
			}
			if tc.wantOpens > 0 {
				outStr := rawOut.String()
				if !strings.Contains(outStr, "\x1b[?1049h\x1b[>0u") || !strings.Contains(outStr, "\x1b[<u\x1b[?1049l") {
					t.Fatalf("secuencia alt-screen/kitty push-pop ausente: %q", outStr)
				}
			}
		})
	}
}
