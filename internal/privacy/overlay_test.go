package privacy

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/tui"
)

func TestConfirmOverlayHotkeyInjectsActionAndRestoresAltScreen(t *testing.T) {
	if got := ParseHotkey("ctrl+o"); got != 0x0f {
		t.Fatalf("ParseHotkey(ctrl+o)=0x%x want 0x0f", got)
	}
	if got := ParseHotkey(""); got != 0x0f {
		t.Fatalf("ParseHotkey('')=0x%x want 0x0f", got)
	}

	var ptyIn bytes.Buffer
	var rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)

	// Simula: escribe "hola", pulsa Ctrl+O (0x0f), elige Socrática, y luego escribe "mundo".
	in := bytes.NewBuffer([]byte("hola\x0fmundo"))
	called := 0
	ProxyInputWithOverlay(in, &ptyIn, pw, 0x0f, true, func(_ io.Reader, out io.Writer) (tui.Action, error) {
		called++
		// Escritura que llega desde el PTY mientras el overlay está abierto debe quedar en buffer.
		_, _ = pw.Write([]byte("[buffered-pty]"))
		_, _ = io.WriteString(out, "[confirm-box]")
		return tui.ActionSocratica, nil
	})

	if called != 1 {
		t.Fatalf("overlay llamado %d veces, want 1", called)
	}
	if got := ptyIn.String(); got != "hola/socratica mundo" {
		t.Fatalf("ptyIn=%q want %q", got, "hola/socratica mundo")
	}
	outStr := rawOut.String()
	// Debe entrar y salir de pantalla alterna antes de volcar [buffered-pty].
	enterIdx := strings.Index(outStr, "\x1b[?1049h")
	exitIdx := strings.Index(outStr, "\x1b[?1049l")
	bufIdx := strings.Index(outStr, "[buffered-pty]")
	if enterIdx < 0 || exitIdx < enterIdx || bufIdx < exitIdx {
		t.Fatalf("orden de alt-screen/buffer inválido: %q", outStr)
	}
}

func TestConfirmOverlayDisabledPassesHotkeyVerbatim(t *testing.T) {
	var ptyIn bytes.Buffer
	var rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)

	in := bytes.NewBuffer([]byte("a\x0fb"))
	called := false
	ProxyInputWithOverlay(in, &ptyIn, pw, 0x0f, false, func(_ io.Reader, _ io.Writer) (tui.Action, error) {
		called = true
		return tui.ActionApply, nil
	})
	if called {
		t.Fatal("overlay no debía abrirse cuando enabled=false")
	}
	if ptyIn.String() != "a\x0fb" {
		t.Fatalf("ptyIn=%q want %q", ptyIn.String(), "a\x0fb")
	}
}

func TestConfirmOverlayDismissInjectsNothing(t *testing.T) {
	var ptyIn bytes.Buffer
	var rawOut bytes.Buffer
	pw := NewPauseableWriter(&rawOut)

	in := bytes.NewBuffer([]byte("x\x0fy"))
	ProxyInputWithOverlay(in, &ptyIn, pw, 0x0f, true, func(_ io.Reader, _ io.Writer) (tui.Action, error) {
		return tui.ActionDismiss, nil
	})
	if ptyIn.String() != "xy" {
		t.Fatalf("Dismiss (Esc) no debía inyectar bytes: got %q", ptyIn.String())
	}
}
