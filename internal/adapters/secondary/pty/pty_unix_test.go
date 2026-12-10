//go:build linux || darwin

package pty

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
)

func TestOpenPTYAndRunDeterministicEvenWhenHostWrappedB1(t *testing.T) {
	// Simular que el proceso padre ya tiene AGY_GOMEMORY_WRAPPED=1 en el SO,
	// verificando que Runner respeta el EnvPort inyectado (fix B1).
	t.Setenv("AGY_GOMEMORY_WRAPPED", "1")
	cleanEnv := sys.NewOSEnv(func(string) string { return "" })
	runner := NewRunner(cleanEnv, nil)

	ptmx, pts, err := openPTY()
	if err != nil {
		t.Fatalf("openPTY failed: %v", err)
	}
	_ = pts.Close()
	_ = ptmx.Close()

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inR.Close() }()
	_ = inW.Close()

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	code, err := runner.Run(ctx, ports.PTYRunOptions{
		Command: "/bin/sh",
		Args:    []string{"-c", "printf 'usuario: alice@example.com\\n'"},
		Mask:    "[oculto]",
		Stdin:   inR,
		Stdout:  &out,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	got := out.String()
	if strings.Contains(got, "alice@example.com") {
		t.Fatalf("expected email to be redacted, got %q", got)
	}
	if !strings.Contains(got, "[oculto]") {
		t.Fatalf("expected mask in output, got %q", got)
	}
}

func TestRunPTYInjectsWrappedEnvAndRedactsSGRHeader(t *testing.T) {
	cleanEnv := sys.NewOSEnv(func(string) string { return "" })
	runner := NewRunner(cleanEnv, nil)

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inR.Close() }()
	_ = inW.Close()

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	script := `printf '\033[38;2;140;140;150mdev.user@example.com (plan pro)\033[0m wrapped=%s\n' "$AGY_GOMEMORY_WRAPPED"`
	code, err := runner.Run(ctx, ports.PTYRunOptions{
		Command: "/bin/sh",
		Args:    []string{"-c", script},
		Stdin:   inR,
		Stdout:  &out,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	got := out.String()
	if strings.Contains(got, "dev.user@example.com") {
		t.Fatalf("email leaked through SGR header: %q", got)
	}
	if !strings.Contains(got, "wrapped=1") {
		t.Fatalf("expected AGY_GOMEMORY_WRAPPED=1 in child env, got %q", got)
	}
}

func TestRunPassthroughWhenAlreadyWrapped(t *testing.T) {
	wrappedEnv := sys.NewOSEnv(func(k string) string {
		if k == "AGY_GOMEMORY_WRAPPED" {
			return "1"
		}
		return ""
	})
	runner := NewRunner(wrappedEnv, nil)

	var out bytes.Buffer
	code, err := runner.Run(context.Background(), ports.PTYRunOptions{
		Command: "/bin/sh",
		Args:    []string{"-c", "printf 'direct-ok'"},
		Stdin:   strings.NewReader(""),
		Stdout:  &out,
	})
	if err != nil || code != 0 || out.String() != "direct-ok" {
		t.Fatalf("passthrough falló: code=%d err=%v out=%q", code, err, out.String())
	}
}
