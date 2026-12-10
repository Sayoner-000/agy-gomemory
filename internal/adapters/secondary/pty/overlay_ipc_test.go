//go:build linux || darwin

package pty

import (
	"bytes"
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

func TestChildEnvExportsOverlayOnlyWhenEnabled(t *testing.T) {
	base := []string{"PATH=/bin", EnvPTYPID + "=999", EnvOverlayFile + "=/tmp/viejo", EnvWrapped + "=0"}

	off := strings.Join(childEnv(base, 1234, ""), "\n")
	if strings.Contains(off, EnvPTYPID) || strings.Contains(off, EnvOverlayFile) {
		t.Fatalf("sin overlay no debe exportar ni heredar PID/archivo: %q", off)
	}
	if !strings.Contains(off, EnvWrapped+"=1") || strings.Contains(off, EnvWrapped+"=0") {
		t.Fatalf("WRAPPED debe quedar en 1: %q", off)
	}

	on := strings.Join(childEnv(base, 1234, "/tmp/x/request.json"), "\n")
	if !strings.Contains(on, EnvPTYPID+"=1234") || !strings.Contains(on, EnvOverlayFile+"=/tmp/x/request.json") {
		t.Fatalf("con overlay debe exportar PID y archivo: %q", on)
	}
	if strings.Contains(on, "=999") || strings.Contains(on, "/tmp/viejo") {
		t.Fatalf("no debe heredar valores de un wrapper externo: %q", on)
	}
}

func newOverlayDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", overlayDirPattern+"*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, overlayRequestName)
}

func TestOverlayRequestFileRoundTrip(t *testing.T) {
	file := newOverlayDir(t)
	req := privacy.OverlayRequest{Title: "Plan", Choices: []privacy.OverlayChoice{{Label: "Insertar", Action: privacy.ActionInsert, Payload: "/socratica "}}}
	if err := writeOverlayRequest(file, req); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(file)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("permisos=%v err=%v", st.Mode().Perm(), err)
	}
	got, err := readOverlayRequest(file)
	if err != nil || got.Title != "Plan" || got.Choices[0].Payload != "/socratica " {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("el archivo debe consumirse al leerlo")
	}

	big := privacy.OverlayRequest{Title: "x", Details: []string{strings.Repeat("é", privacy.MaxOverlayRequestBytes)}}
	if err := writeOverlayRequest(file, big); err == nil {
		t.Fatal("debe rechazar peticiones mayores que el límite")
	}
	if _, err := readOverlayRequest(file + ".noexiste"); err == nil {
		t.Fatal("leer un archivo inexistente debe fallar")
	}
	if err := os.WriteFile(file, bytes.Repeat([]byte("a"), privacy.MaxOverlayRequestBytes+10), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOverlayRequest(file); err == nil {
		t.Fatal("debe rechazar archivos mayores que el límite")
	}
	if err := writeOverlayRequest("/tmp/otro/request.json", req); err == nil {
		t.Fatal("debe rechazar rutas fuera de un directorio de overlay")
	}
	if err := os.WriteFile(file, []byte(`{"title":"x","choices":[{"label":"a","action":"insert","payload":"\u001b[2J"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOverlayRequest(file); err == nil {
		t.Fatal("debe rechazar payloads con secuencias de escape")
	}
}

func TestOverlayNotifierSignalsWrapper(t *testing.T) {
	file := newOverlayDir(t)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGUSR1)
	defer signal.Stop(sigCh)

	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case EnvWrapped:
			return "1"
		case EnvPTYPID:
			return strconv.Itoa(os.Getpid())
		case EnvOverlayFile:
			return file
		}
		return ""
	})
	req := privacy.OverlayRequest{Title: "HCD clarify", Choices: []privacy.OverlayChoice{{Label: "Continuar", Action: privacy.ActionDismiss}}}

	// Sin wrapper (variables ausentes) es no-op y no envía señal.
	if err := NewOverlayNotifier(sys.NewOSEnv(func(string) string { return "" })).Notify(context.Background(), req); err != nil {
		t.Fatalf("no-op devolvió error: %v", err)
	}
	select {
	case <-sigCh:
		t.Fatal("no debía enviarse señal sin wrapper")
	case <-time.After(100 * time.Millisecond):
	}

	if err := NewOverlayNotifier(env).Notify(context.Background(), req); err != nil {
		t.Fatalf("Notify: %v", err)
	}

	triggers := make(chan privacy.OverlayRequest, 1)
	done := make(chan struct{})
	defer close(done)
	go forwardOverlaySignals(sigCh, file, triggers, done)
	select {
	case got := <-triggers:
		if got.Title != "HCD clarify" {
			t.Fatalf("title=%q", got.Title)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SIGUSR1 no produjo un trigger")
	}
}
