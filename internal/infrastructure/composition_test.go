package infrastructure_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/infrastructure"
)

func TestNewAppWiresGraphAndRunsVersionAndHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	app := infrastructure.NewApp(strings.NewReader(""), &out, &errOut)

	if code := app.Run(context.Background(), []string{"version"}); code != 0 {
		t.Fatalf("version exit code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), config.Version) {
		t.Fatalf("version output=%q", out.String())
	}

	out.Reset()
	if code := app.Run(context.Background(), []string{"help"}); code != 0 {
		t.Fatalf("help exit code=%d", code)
	}
	if !strings.Contains(out.String(), "agy-gomemory") {
		t.Fatalf("help output=%q", out.String())
	}
}
