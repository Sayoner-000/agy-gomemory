package cli_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/primary/cli"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fs"
	"github.com/Sayoner-000/agy-gomemory/internal/application"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/tests/fakes"
)

func newTestCLI(cfgRepo *fakes.ConfigRepo, pty *fakes.PTYRunner) (*cli.App, *bytes.Buffer, *bytes.Buffer) {
	env := &fakes.Env{Vars: map[string]string{"NO_COLOR": "1"}}
	clock := fakes.Clock{}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/config.json", Binary: "/tmp/bin"}, FlowD: "/tmp/flow", TmpD: "/tmp"}
	turns := &fakes.TurnRepo{}
	cache := &fakes.ExtrasCache{}
	hcd := &fakes.HCDQuery{}
	vcs := &fakes.VCS{Branch: "main"}
	mcps := &fakes.MCPDiscovery{Report: mcp.DiagnosticReport{Configured: map[string]bool{}, Connected: map[string]int{}}}
	fnt := &fakes.Fonts{Dir: "/tmp/fonts", InstallR: fonts.InstallResult{Dir: "/tmp/fonts", Installed: []string{"FiraCode.ttf"}}}
	term := fakes.Terminal{Cols: 100, OK: true}
	wiz := &fakes.Wizard{}
	storage := fs.NewInstallStorage(env)
	installUC := application.NewInstallUseCase(env, clock, paths, cfgRepo, storage, fnt, wiz)
	uninstallUC := application.NewUninstallUseCase(paths, storage, fnt)
	statusUC := application.NewStatusUseCase(paths, cfgRepo, storage, fnt)
	doctorUC := application.NewDoctorUseCase(env, paths, cfgRepo, storage, mcps, fnt)

	var out, errOut bytes.Buffer
	app := cli.NewApp(cli.UseCases{
		Statusline: application.NewStatuslineUseCase(env, clock, paths, cfgRepo, turns, cache, vcs, hcd, mcps),
		Hook:       application.NewHookUseCase(env, clock, paths, cfgRepo, turns, hcd, cache),
		Install:    installUC,
		Uninstall:  uninstallUC,
		Status:     statusUC,
		Doctor:     doctorUC,
		Fonts:      application.NewFontsUseCase(fnt),
		Config:     application.NewConfigUseCase(paths, cfgRepo, wiz, installUC),
		Preview:    application.NewPreviewUseCase(env, clock, paths, cfgRepo, term),
		RunWrapped: application.NewRunWrappedUseCase(env, paths, cfgRepo, pty),
	}, strings.NewReader("{}"), &out, &errOut)
	return app, &out, &errOut
}

func TestCLIApplyFlagsStrictValidationB7(t *testing.T) {
	cfg := config.Default()
	pa := cli.ParseArgs([]string{"config", "--palette", "tokyo", "--style=powerline", "--preset", "studio", "--layout", "stack", "--bar-mode", "both", "--steps", "5", "--set-color", "accent=#112233", "--confirm-box", "--confirm-hotkey", "ctrl+g"})
	if err := cli.ApplyFlagsToConfig(&cfg, pa); err != nil {
		t.Fatalf("flags válidos rechazados: %v", err)
	}
	if cfg.Palette != "tokyo" || cfg.FlowSteps != 5 || !cfg.ConfirmBox || cfg.ConfirmHotkey != "ctrl+g" {
		t.Fatalf("cfg inesperado: %+v", cfg)
	}

	// B7: flags inválidos deben devolver error en lugar de ignorarse silenciosamente.
	badArgs := [][]string{
		{"config", "--layout", "invalido"},
		{"config", "--bar-mode", "invalido"},
		{"config", "--steps", "abc"},
		{"config", "--steps", "99"},
		{"config", "--preset", "invalido"},
		{"config", "--palette", "invalido"},
		{"config", "--style", "invalido"},
		{"config", "--set-color", "accent=nothex"},
	}
	for _, args := range badArgs {
		c := config.Default()
		if err := cli.ApplyFlagsToConfig(&c, cli.ParseArgs(args)); err == nil {
			t.Errorf("esperaba error para %v", args)
		}
	}
}

func TestCLICommandsAndCorruptConfigFailFastB8(t *testing.T) {
	cfgRepo := &fakes.ConfigRepo{}
	ptyFake := &fakes.PTYRunner{ExitCode: 0}
	app, out, errOut := newTestCLI(cfgRepo, ptyFake)
	ctx := context.Background()

	if code := app.Run(ctx, []string{"version"}); code != 0 || !strings.Contains(out.String(), config.Version) {
		t.Fatalf("version falló: code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := app.Run(ctx, []string{"help"}); code != 0 || !strings.Contains(out.String(), "Comandos") {
		t.Fatalf("help falló: code=%d", code)
	}
	if code := app.Run(ctx, []string{"comando-desconocido"}); code != 2 {
		t.Fatalf("comando desconocido code=%d want 2", code)
	}

	out.Reset()
	if code := app.Run(ctx, []string{"config", "--show"}); code != 0 || !strings.Contains(out.String(), `"palette"`) {
		t.Fatalf("config --show falló: code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := app.Run(ctx, []string{"config", "--palette", "nord"}); code != 0 || !cfgRepo.Saved || cfgRepo.Cfg.Palette != "nord" {
		t.Fatalf("config --palette falló: code=%d saved=%v", code, cfgRepo.Saved)
	}
	out.Reset()
	if code := app.Run(ctx, []string{"preview", "--width", "100", "--no-flow"}); code != 0 || out.Len() == 0 {
		t.Fatalf("preview falló: code=%d err=%q", code, errOut.String())
	}
	if code := app.Run(ctx, []string{"preview", "--width", "abc"}); code != 1 {
		t.Fatalf("preview --width inválido debía devolver 1, got %d", code)
	}
	out.Reset()
	if code := app.Run(ctx, []string{"fonts"}); code != 0 || !strings.Contains(out.String(), "FiraCode.ttf") {
		t.Fatalf("fonts falló: code=%d out=%q", code, out.String())
	}
	if code := app.Run(ctx, []string{"run", "--mask", "[x]", "--email", "a@b.com", "--bin", "/bin/agy", "--", "--help"}); code != 0 || ptyFake.LastOpts.Command != "/bin/agy" || ptyFake.LastOpts.Mask != "[x]" {
		t.Fatalf("run falló: code=%d opts=%+v", code, ptyFake.LastOpts)
	}
	if code := app.Run(ctx, []string{"statusline"}); code != 0 {
		t.Fatalf("statusline falló: code=%d", code)
	}
	if code := app.Run(ctx, []string{"hook"}); code != 0 {
		t.Fatalf("hook falló: code=%d", code)
	}
	if code := app.Run(ctx, []string{"install", "-y", "--dry-run", "--no-mcp-setup", "--no-fonts", "--stack"}); code != 0 {
		t.Fatalf("install --dry-run falló: code=%d err=%q", code, errOut.String())
	}
	if code := app.Run(ctx, []string{"status"}); code != 0 {
		t.Fatalf("status falló: code=%d", code)
	}
	if code := app.Run(ctx, []string{"doctor"}); code != 0 {
		t.Fatalf("doctor falló: code=%d", code)
	}
	if code := app.Run(ctx, []string{"uninstall"}); code != 0 {
		t.Fatalf("uninstall falló: code=%d", code)
	}

	// B8: config corrupta debe fallar rápido en comandos interactivos (preview, config, run).
	cfgRepo.LoadErr = errors.New("JSON inválido")
	if code := app.Run(ctx, []string{"preview"}); code != 1 {
		t.Fatalf("preview con config corrupta debía devolver 1, got %d", code)
	}
	if code := app.Run(ctx, []string{"run"}); code != 1 {
		t.Fatalf("run con config corrupta debía devolver 1, got %d", code)
	}
}
