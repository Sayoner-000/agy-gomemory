package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestUpdateRunScenarios(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho agy-gomemory-2.2.0\n")
	validSum := sha256Hex(newBin)
	badMode := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Sayoner-000/agy-gomemory/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v2.2.0"}`))
		case "/Sayoner-000/agy-gomemory/releases/download/v2.2.0/SHA256SUMS.txt":
			sum := validSum
			if badMode {
				sum = "0000000000000000000000000000000000000000000000000000000000000000"
			}
			_, _ = fmt.Fprintf(w, "%s  agy-gomemory-darwin-arm64\n", sum)
		case "/Sayoner-000/agy-gomemory/releases/download/v2.2.0/agy-gomemory-darwin-arm64":
			_, _ = w.Write(newBin)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	baseOpts := func(binPath string) Options {
		return Options{
			CurrentVersion:  "2.1.0",
			BinaryPath:      binPath,
			APIBaseURL:      srv.URL,
			DownloadBaseURL: srv.URL,
			HTTPClient:      srv.Client(),
			GOOS:            "darwin",
			GOARCH:          "arm64",
		}
	}

	// 1. --check detecta actualización sin tocar el disco.
	binPath := filepath.Join(t.TempDir(), "agy-gomemory")
	if err := os.WriteFile(binPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	opts := baseOpts(binPath)
	opts.CheckOnly = true
	res, err := Run(context.Background(), opts, &out)
	if err != nil {
		t.Fatalf("--check falló: %v", err)
	}
	if !res.Available || res.Updated {
		t.Fatalf("--check resultado inesperado: %+v", res)
	}
	got, _ := os.ReadFile(binPath)
	if string(got) != "old-binary" {
		t.Fatalf("--check modificó el binario en disco")
	}

	// 2. Checksum inválido debe fallar y dejar intacto el binario anterior.
	badMode = true
	out.Reset()
	if _, err := Run(context.Background(), baseOpts(binPath), &out); err == nil {
		t.Fatal("se esperaba error por checksum SHA-256 inválido")
	}
	got, _ = os.ReadFile(binPath)
	if string(got) != "old-binary" {
		t.Fatalf("checksum inválido corrompió el binario anterior: %q", string(got))
	}
	badMode = false

	// 3. Actualización válida reemplaza el binario atómicamente.
	out.Reset()
	res, err = Run(context.Background(), baseOpts(binPath), &out)
	if err != nil {
		t.Fatalf("Run actualización válida falló: %v", err)
	}
	if !res.Updated || res.TargetVersion != "2.2.0" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	got, _ = os.ReadFile(binPath)
	if !bytes.Equal(got, newBin) {
		t.Fatalf("binario actualizado no coincide: %q", string(got))
	}

	// 4. Misma versión sin --force no descarga ni reinstala.
	out.Reset()
	optsSame := baseOpts(binPath)
	optsSame.CurrentVersion = "2.2.0"
	res, err = Run(context.Background(), optsSame, &out)
	if err != nil {
		t.Fatalf("misma versión falló: %v", err)
	}
	if res.Updated || res.Available {
		t.Fatalf("no debía actualizar en misma versión: %+v", res)
	}

	// 5. Misma versión con --force sí reinstala.
	out.Reset()
	optsSame.Force = true
	res, err = Run(context.Background(), optsSame, &out)
	if err != nil {
		t.Fatalf("--force falló: %v", err)
	}
	if !res.Updated {
		t.Fatalf("--force debía actualizar: %+v", res)
	}
}
