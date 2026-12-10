package privacy

import (
	"bytes"
	"context"
	"os"
	"runtime"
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

func TestRedactBytesPreservesBoxWidth(t *testing.T) {
	r := NewRedactor(nil, "")
	in := "│  Antigravity CLI   usuario.secreto@empresa.com   │"
	got := string(r.RedactBytes([]byte(in)))

	if strings.Contains(got, "usuario.secreto@empresa.com") || strings.Contains(got, "@") {
		t.Fatalf("correo no redactado: %q", got)
	}
	if len([]rune(got)) != len([]rune(in)) {
		t.Fatalf("ancho alterado: got=%d want=%d (%q)", len([]rune(got)), len([]rune(in)), got)
	}
	if !strings.HasPrefix(got, "│  Antigravity CLI   ") || !strings.HasSuffix(got, "   │") {
		t.Fatalf("bordes alterados: %q", got)
	}
}

func TestRedactBytesCustomMaskPreservesWidth(t *testing.T) {
	r := NewRedactor(nil, "[oculto]")
	in := "│  a@b.co  │  admin@empresa.com  │"
	got := string(r.RedactBytes([]byte(in)))

	if strings.Contains(got, "@") {
		t.Fatalf("correo expuesto: %q", got)
	}
	if len([]rune(got)) != len([]rune(in)) {
		t.Fatalf("ancho alterado: got=%d want=%d (%q)", len([]rune(got)), len([]rune(in)), got)
	}
	if !strings.Contains(got, "[oculto]         ") {
		t.Fatalf("se esperaba relleno de espacios tras [oculto]: %q", got)
	}
	// Correo más corto que la máscara (6 chars): se trunca a 6 runas "[ocult"
	if !strings.Contains(got, "│  [ocult  │") {
		t.Fatalf("se esperaba truncado exacto para correo corto: %q", got)
	}
}

func TestRedactBytesExplicitEmailOnly(t *testing.T) {
	r := NewRedactor([]string{"Admin@Empresa.COM"}, "***")
	in := "cuenta=admin@empresa.com soporte=help@other.org"
	got := string(r.RedactBytes([]byte(in)))

	if strings.Contains(strings.ToLower(got), "admin@empresa.com") {
		t.Fatalf("correo explícito no redactado: %q", got)
	}
	if !strings.Contains(got, "help@other.org") {
		t.Fatalf("no debía redactar otros correos en modo explícito: %q", got)
	}
	if len(got) != len(in) {
		t.Fatalf("longitud alterada: got=%d want=%d", len(got), len(in))
	}
}

func TestRedactBytesPreservesANSI(t *testing.T) {
	r := NewRedactor(nil, "")
	in := "\x1b[38;2;140;150;160muser@corp.io\x1b[0m"
	got := string(r.RedactBytes([]byte(in)))
	want := "\x1b[38;2;140;150;160m            \x1b[0m"
	if got != want {
		t.Fatalf("ANSI alterado:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestStreamFilterSplitAcrossChunks(t *testing.T) {
	dst := &syncBuffer{}
	f := NewStreamFilter(dst, NewRedactor(nil, "[priv]"))
	f.flushDelay = 25 * time.Millisecond

	chunks := []string{
		"│ Antigravity  jua",
		"n.perez@empr",
		"esa.com  │\n",
	}
	for _, c := range chunks {
		if _, err := f.Write([]byte(c)); err != nil {
			t.Fatalf("Write error: %v", err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close error: %v", err)
	}

	got := dst.String()
	if strings.Contains(got, "@") || strings.Contains(got, "juan.perez") {
		t.Fatalf("correo filtrado en chunks partidos: %q", got)
	}
	if !strings.Contains(got, "[priv]") {
		t.Fatalf("falta máscara en salida: %q", got)
	}
	wantLen := len([]rune("│ Antigravity  juan.perez@empresa.com  │\n"))
	if len([]rune(got)) != wantLen {
		t.Fatalf("ancho alterado en stream: got=%d want=%d (%q)", len([]rune(got)), wantLen, got)
	}
}

func TestStreamFilterAutoFlushesTyping(t *testing.T) {
	dst := &syncBuffer{}
	f := NewStreamFilter(dst, NewRedactor(nil, ""))
	f.flushDelay = 15 * time.Millisecond

	if _, err := f.Write([]byte("hola")); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := dst.String(); got != "hola" {
		t.Fatalf("no se vació el texto interactivo tras flushDelay: got=%q", got)
	}
	_ = f.Close()
}

func TestRunPTYRedactsEmail(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("solo Linux y macOS")
	}
	tmpOut, err := os.CreateTemp(t.TempDir(), "pty-out-*")
	if err != nil {
		t.Fatal(err)
	}
	defer tmpOut.Close()

	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()

	code, err := Run(context.Background(), Options{
		Command: "/bin/sh",
		Args:    []string{"-c", `printf "│ Antigravity CLI  secreto@empresa.com  │\n"`},
		Mask:    "",
		Stdin:   devNull,
		Stdout:  tmpOut,
	})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code=%d want 0", code)
	}

	raw, err := os.ReadFile(tmpOut.Name())
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if strings.Contains(out, "secreto@empresa.com") || strings.Contains(out, "@") {
		t.Fatalf("el correo apareció en la salida PTY: %q", out)
	}
	if !strings.Contains(out, "Antigravity CLI") {
		t.Fatalf("se perdió el resto del encabezado: %q", out)
	}
}
