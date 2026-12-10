//go:build linux || darwin

package privacy

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOpenPTYAndRun(t *testing.T) {
	ptmx, pts, err := openPTY()
	if err != nil {
		t.Fatalf("openPTY failed: %v", err)
	}
	_ = pts.Close()
	_ = ptmx.Close()

	// Crear pipes para stdin/stdout del proceso envuelto.
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe stdin: %v", err)
	}
	defer inR.Close()
	_ = inW.Close()

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe stdout: %v", err)
	}
	defer outR.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	code, err := Run(ctx, Options{
		Command: "/bin/sh",
		Args:    []string{"-c", "printf 'usuario: alice@example.com\\n'"},
		Mask:    "[oculto]",
		Stdin:   inR,
		Stdout:  outW,
	})
	_ = outW.Close()
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}

	buf := make([]byte, 1024)
	n, _ := outR.Read(buf)
	got := string(buf[:n])
	if strings.Contains(got, "alice@example.com") {
		t.Fatalf("expected email to be redacted, got %q", got)
	}
	if !strings.Contains(got, "[oculto]") {
		t.Fatalf("expected mask in output, got %q", got)
	}
}
