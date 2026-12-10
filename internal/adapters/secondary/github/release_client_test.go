package github_test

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

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/github"
	"github.com/Sayoner-000/agy-gomemory/internal/application"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/update"
	"github.com/Sayoner-000/agy-gomemory/tests/fakes"
)

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestUpdateRunScenariosWithGitHubAdapter(t *testing.T) {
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

	client := github.NewReleaseClient(srv.Client())
	uc := application.NewUpdateUseCase(&fakes.Env{}, &fakes.PathResolver{}, client, &fakes.CommandRunner{})

	baseOpts := func(binPath string) update.Options {
		return update.Options{
			CurrentVersion:  "2.1.0",
			BinaryPath:      binPath,
			APIBaseURL:      srv.URL,
			DownloadBaseURL: srv.URL,
			GOOS:            "darwin",
			GOARCH:          "arm64",
		}
	}

	binPath := filepath.Join(t.TempDir(), "agy-gomemory")
	if err := os.WriteFile(binPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. --check
	var out bytes.Buffer
	opts := baseOpts(binPath)
	opts.CheckOnly = true
	res, err := uc.Run(context.Background(), opts, &out)
	if err != nil || !res.Available || res.Updated {
		t.Fatalf("--check inesperado: res=%+v err=%v", res, err)
	}

	// 2. Checksum inválido deja binario anterior intacto.
	badMode = true
	if _, err := uc.Run(context.Background(), baseOpts(binPath), &out); err == nil {
		t.Fatal("se esperaba error por checksum SHA-256 inválido")
	}
	got, _ := os.ReadFile(binPath)
	if string(got) != "old-binary" {
		t.Fatalf("binario corrompido: %q", string(got))
	}
	badMode = false

	// 3. Actualización válida.
	res, err = uc.Run(context.Background(), baseOpts(binPath), &out)
	if err != nil || !res.Updated || res.TargetVersion != "2.2.0" {
		t.Fatalf("actualización falló: res=%+v err=%v", res, err)
	}
	got, _ = os.ReadFile(binPath)
	if !bytes.Equal(got, newBin) {
		t.Fatalf("binario actualizado no coincide")
	}

	// 4. Misma versión sin --force.
	optsSame := baseOpts(binPath)
	optsSame.CurrentVersion = "2.2.0"
	res, err = uc.Run(context.Background(), optsSame, &out)
	if err != nil || res.Updated || res.Available {
		t.Fatalf("misma versión inesperado: res=%+v err=%v", res, err)
	}

	// 5. Misma versión con --force.
	optsSame.Force = true
	res, err = uc.Run(context.Background(), optsSame, &out)
	if err != nil || !res.Updated {
		t.Fatalf("--force falló: res=%+v err=%v", res, err)
	}

	// 6. Repo inválido bloqueado antes de HTTP (B6).
	badRepo := baseOpts(binPath)
	badRepo.Repo = "../../etc/passwd"
	if _, err := uc.Run(context.Background(), badRepo, &out); err == nil {
		t.Fatal("repo inválido debía ser rechazado")
	}
}
