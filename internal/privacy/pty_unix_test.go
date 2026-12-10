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

func TestRunPTYInjectsWrappedEnvAndRedactsAgySGRHeader(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer inR.Close()
	_ = inW.Close()

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer outR.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Simula el encabezado real de agy con SGR 24-bit y verifica AGY_GOMEMORY_WRAPPED=1.
	script := `printf '\033[38;2;140;140;150mdev.user@example.com (plan pro)\033[0m wrapped=%s\n' "$AGY_GOMEMORY_WRAPPED"`
	code, err := Run(ctx, Options{
		Command: "/bin/sh",
		Args:    []string{"-c", script},
		Mask:    "",
		Stdin:   inR,
		Stdout:  outW,
	})
	_ = outW.Close()
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	buf := make([]byte, 2048)
	n, _ := outR.Read(buf)
	got := string(buf[:n])
	if strings.Contains(got, "dev.user@example.com") {
		t.Fatalf("email leaked through SGR header: %q", got)
	}
	if !strings.Contains(got, "wrapped=1") {
		t.Fatalf("expected AGY_GOMEMORY_WRAPPED=1 in child env, got %q", got)
	}
}
