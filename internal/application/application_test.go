package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fontadapter "github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fs"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	"github.com/Sayoner-000/agy-gomemory/internal/application"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
	"github.com/Sayoner-000/agy-gomemory/tests/fakes"
)

func TestStatuslineAndHookUseCases(t *testing.T) {
	ctx := context.Background()
	env := &fakes.Env{Vars: map[string]string{"NO_COLOR": "1"}, Cwd: "/repo"}
	clock := fakes.Clock{}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/cfg.json"}, FlowD: "/tmp/flow"}
	cfgRepo := &fakes.ConfigRepo{}
	turns := &fakes.TurnRepo{}
	cache := &fakes.ExtrasCache{}
	hcd := &fakes.HCDQuery{
		Status: &render.HCDInfo{ID: "HCD-010", Kind: "feature", Stage: "implement", Done: 1, Total: 3},
	}
	vcs := &fakes.VCS{Branch: "main", Dirty: true}
	mcps := &fakes.MCPDiscovery{Servers: []mcp.Server{{Name: "gomemory", Status: "connected", Tools: 10}}}

	// 1. Hook PreInvocation con /plan emite ephemeralMessage.
	hookUC := application.NewHookUseCase(env, clock, paths, cfgRepo, turns, hcd, cache)
	var hookOut bytes.Buffer
	hookUC.Execute(ctx, strings.NewReader(`{"hookEventName":"PreInvocation","conversationId":"c1","cwd":"/repo","invocationNum":0,"lastUserInput":"/plan revisar arquitectura"}`), &hookOut)
	if !strings.Contains(hookOut.String(), `"ephemeralMessage"`) || !strings.Contains(hookOut.String(), "ask_question") {
		t.Fatalf("PreInvocation /plan no emitió popup: %q", hookOut.String())
	}

	// 2. Hook PostToolUse con `mem hcd` invalida caché de extras.
	hookOut.Reset()
	hookUC.Execute(ctx, strings.NewReader(`{"hookEventName":"PostToolUse","conversationId":"c1","cwd":"/repo","toolCall":{"id":"1","name":"run_command","args":{"CommandLine":"mem hcd verify 1"}}}`), &hookOut)
	if len(cache.Invalidated) != 1 || cache.Invalidated[0] != "/repo" {
		t.Fatalf("esperaba invalidación de caché para /repo, got %v", cache.Invalidated)
	}

	// 3. Hook Stop hace Prune.
	hookUC.Execute(ctx, strings.NewReader(`{"hookEventName":"Stop","conversationId":"c1","cwd":"/repo"}`), &hookOut)
	if !turns.Pruned {
		t.Fatal("Stop debía invocar Prune")
	}

	// 4. Statusline renderiza con extras y turno.
	slUC := application.NewStatuslineUseCase(env, clock, paths, cfgRepo, turns, cache, vcs, hcd, mcps)
	var slOut bytes.Buffer
	slUC.Execute(ctx, strings.NewReader(`{"conversation_id":"c1","cwd":"/repo","terminal_width":120}`), &slOut)
	if !strings.Contains(slOut.String(), "HCD-010") || !strings.Contains(slOut.String(), "gomemory") {
		t.Fatalf("statusline incompleto: %q", slOut.String())
	}
}

func TestDoctorUseCaseWithStaleCleanup(t *testing.T) {
	ctx := context.Background()
	env := &fakes.Env{Vars: map[string]string{"AGY_GOMEMORY_WRAPPED": "1"}}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/c", Binary: "/tmp/b", State: "/tmp/s"}}
	cfgRepo := &fakes.ConfigRepo{}
	storage := fs.NewInstallStorage(env)
	mcps := &fakes.MCPDiscovery{
		Report: mcp.DiagnosticReport{
			MemPath:       "/usr/local/bin/mem",
			CodegraphPath: "/usr/local/bin/codegraph",
			Configured:    map[string]bool{"gomemory": true, "codegraph": true},
			Connected:     map[string]int{"gomemory": 30, "codegraph": 1},
			StaleDirs:     []string{"/tmp/stale-dir"},
		},
	}
	fnt := &fakes.Fonts{Detected: []string{"FiraCodeNerdFont-Regular.ttf"}}

	docUC := application.NewDoctorUseCase(env, paths, cfgRepo, storage, mcps, fnt)
	var out bytes.Buffer
	if err := docUC.Execute(ctx, true, &out); err != nil {
		t.Fatalf("Doctor falló: %v", err)
	}
	if len(mcps.Removed) != 1 || mcps.Removed[0] != "/tmp/stale-dir" {
		t.Fatalf("clean-stale no eliminó huérfano: %v", mcps.Removed)
	}
	if !strings.Contains(out.String(), "wrapper PTY activo") || !strings.Contains(out.String(), "contraste WCAG") {
		t.Fatalf("salida doctor incompleta: %q", out.String())
	}
}

func TestInstallUninstallAndStatusFullLifecycle(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	localBin := filepath.Join(homeDir, ".local", "bin")
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	for _, d := range []string{localBin, agyHome, cfgHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeAgy := filepath.Join(localBin, "agy")
	origAgyContent := "#!/bin/sh\necho real-agy-v1\n"
	if err := os.WriteFile(fakeAgy, []byte(origAgyContent), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agyHome, "settings.json"), []byte(`{
  "model": "Gemini 4",
  "statusLine": {"type": "command", "command": "old", "stack_with_default": true}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgHome, "mcp_config.json"), []byte(`{
  "mcpServers": {
    "context7": {"serverUrl": "https://mcp.context7.com/mcp"}
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case "HOME":
			return homeDir
		case "SHELL":
			return "/bin/zsh"
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	})
	paths := sys.NewOSPathResolver(env)
	cfgRepo := fs.NewConfigRepo()
	storage := fs.NewInstallStorage(env)
	fnt := fontadapter.NewAdapter(env)

	installUC := application.NewInstallUseCase(env, fakes.Clock{}, paths, cfgRepo, storage, fnt, nil)
	uninstallUC := application.NewUninstallUseCase(paths, storage, fnt)
	statusUC := application.NewStatusUseCase(paths, cfgRepo, storage, fnt)

	ctx := context.Background()
	opts := install.DefaultOptions(config.Default())
	opts.SourceBinary = fakeBin
	opts.ApplyFonts = false

	var out bytes.Buffer
	if err := installUC.Execute(ctx, opts, &out); err != nil {
		t.Fatalf("Install falló: %v", err)
	}
	// Reinstalación idempotente.
	if err := installUC.Execute(ctx, opts, &out); err != nil {
		t.Fatalf("segundo Install falló: %v", err)
	}
	if !storage.IsShimFile(fakeAgy) {
		t.Fatal("esperaba shim instalado en fakeAgy")
	}

	// Status reporta instalado.
	out.Reset()
	statusUC.Execute(ctx, &out)
	if !strings.Contains(out.String(), "estado:   instalado") || !strings.Contains(out.String(), "shim automático") {
		t.Fatalf("status inesperado: %q", out.String())
	}

	// Uninstall restaura agy, retira gomemory/codegraph y conserva context7.
	out.Reset()
	if err := uninstallUC.Execute(ctx, install.UninstallOptions{}, &out); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	gotAgy, _ := os.ReadFile(fakeAgy)
	if string(gotAgy) != origAgyContent {
		t.Fatalf("Uninstall no restauró agy original: %q", string(gotAgy))
	}
	rawMCP, _ := os.ReadFile(filepath.Join(cfgHome, "mcp_config.json"))
	var mcpObj map[string]any
	_ = json.Unmarshal(rawMCP, &mcpObj)
	servers := mcpObj["mcpServers"].(map[string]any)
	if _, ok := servers["context7"]; !ok {
		t.Fatal("Uninstall borró context7")
	}
	if _, ok := servers["gomemory"]; ok {
		t.Fatal("Uninstall no retiró gomemory")
	}

	// Status tras uninstall reporta no instalado.
	out.Reset()
	statusUC.Execute(ctx, &out)
	if !strings.Contains(out.String(), "no instalado") {
		t.Fatalf("status tras uninstall inesperado: %q", out.String())
	}

	// Dry-run no escribe estado.
	opts.DryRun = true
	out.Reset()
	if err := installUC.Execute(ctx, opts, &out); err != nil || !strings.Contains(out.String(), "--dry-run") {
		t.Fatalf("dry-run falló: err=%v out=%q", err, out.String())
	}
	if storage.ReadState(ctx, paths.Resolve().State) != nil {
		t.Fatal("dry-run no debía escribir state.json")
	}
}

func TestPreviewAllPalettes(t *testing.T) {
	env := &fakes.Env{Vars: map[string]string{"NO_COLOR": "1"}}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/c"}}
	uc := application.NewPreviewUseCase(env, fakes.Clock{}, paths, &fakes.ConfigRepo{}, fakes.Terminal{Cols: 100, OK: true})
	var out bytes.Buffer
	if err := uc.Execute(context.Background(), application.PreviewInput{AllPalettes: true}, &out); err != nil {
		t.Fatalf("Preview AllPalettes falló: %v", err)
	}
	if !strings.Contains(out.String(), "gomemory") || !strings.Contains(out.String(), "emerald") {
		t.Fatalf("Preview AllPalettes incompleto")
	}
}

func TestHookHCDClarifyFallback(t *testing.T) {
	env := &fakes.Env{Cwd: "/repo"}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/c"}, FlowD: "/tmp/flow"}
	turns := &fakes.TurnRepo{}
	st := flow.HCDClarifyState{OK: true, UnitID: "HCD-009", Stage: "clarify", DefinitionRevision: "rev1"}
	hcd := &fakes.HCDQuery{Clarify: st}
	uc := application.NewHookUseCase(env, fakes.Clock{}, paths, &fakes.ConfigRepo{}, turns, hcd, &fakes.ExtrasCache{})
	var out bytes.Buffer
	uc.Execute(context.Background(), strings.NewReader(`{"hookEventName":"PreInvocation","conversationId":"c2","cwd":"/repo","invocationNum":0,"lastUserInput":"hola"}`), &out)
	if !strings.Contains(out.String(), "HCD-009") {
		t.Fatalf("esperaba inyección HCD clarify: %q", out.String())
	}
}

func TestHookNotifiesDynamicOverlay(t *testing.T) {
	env := &fakes.Env{Cwd: "/repo"}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/c"}, FlowD: "/tmp/flow"}
	st := flow.HCDClarifyState{OK: true, UnitID: "HCD-009", Stage: "clarify", DefinitionRevision: "rev1"}

	questions := `[{\"options\":[\"A\",\"B\"],\"question\":\"¿Uno?\"},{\"options\":[\"C\"],\"question\":\"¿Dos?\"}]`
	cases := []struct {
		name, ev   string
		clarify    bool
		wantQ      string
		wantSteps  int
		wantStdout string
	}{
		{name: "ask_question", ev: `{"hookEventName":"PreToolUse","conversationId":"c4","cwd":"/repo","toolCall":{"name":"ask_question","args":{"questions":"` + questions + `"}}}`, wantQ: "¿Uno?", wantSteps: 2},
		{name: "otra_herramienta", ev: `{"hookEventName":"PreToolUse","conversationId":"c4","cwd":"/repo","toolCall":{"name":"run_command","args":{}}}`},
		// PreInvocation ya no abre cuadro: solo emite injectSteps para que el modelo use ask_question.
		{name: "plan", ev: `{"hookEventName":"PreInvocation","conversationId":"c3","cwd":"/repo","invocationNum":0,"lastUserInput":"/plan arma"}`, wantStdout: "injectSteps"},
		{name: "clarify", ev: `{"hookEventName":"PreInvocation","conversationId":"c5","cwd":"/repo","invocationNum":0,"lastUserInput":"hola"}`, clarify: true, wantStdout: "HCD-009"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hcd := &fakes.HCDQuery{}
			if tc.clarify {
				hcd.Clarify = st
			}
			notifier := &fakes.OverlayNotifier{}
			uc := application.NewHookUseCase(env, fakes.Clock{}, paths, &fakes.ConfigRepo{}, &fakes.TurnRepo{}, hcd, &fakes.ExtrasCache{}).
				WithOverlayNotifier(notifier)
			var out bytes.Buffer
			uc.Execute(context.Background(), strings.NewReader(tc.ev), &out)
			if !strings.Contains(out.String(), tc.wantStdout) {
				t.Fatalf("stdout=%q want %q", out.String(), tc.wantStdout)
			}
			if tc.wantQ == "" {
				if len(notifier.Requests) != 0 {
					t.Fatalf("no debía notificar: %+v", notifier.Requests)
				}
				return
			}
			if len(notifier.Requests) != 1 {
				t.Fatalf("requests=%+v", notifier.Requests)
			}
			r := notifier.Requests[0]
			if r.Question != tc.wantQ || 1+len(r.Followups) != tc.wantSteps {
				t.Fatalf("req=%+v", r)
			}
		})
	}
}

func TestInstallInteractiveShellBlockAndUninstallFull(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	for _, d := range []string{homeDir, agyHome, cfgHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bashrc := filepath.Join(homeDir, ".bashrc")
	if err := os.WriteFile(bashrc, []byte("# keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agyHome, "settings.json"), []byte(`{"model":"orig"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case "HOME":
			return homeDir
		case "SHELL":
			return "/bin/bash"
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	})
	paths := sys.NewOSPathResolver(env)
	cfgRepo := fs.NewConfigRepo()
	storage := fs.NewInstallStorage(env)
	fnt := &fakes.Fonts{Dir: filepath.Join(tmp, "fonts")}

	// Sin binario agy -> usa bloque shell cuando ConfirmBox=true y HideEmail=false.
	cfg := config.Default()
	cfg.HideEmail = false
	cfg.ConfirmBox = true
	opts := install.DefaultOptions(cfg)
	opts.SourceBinary = fakeBin
	opts.ApplyFonts = false

	wiz := &fakes.Wizard{Interactive: true, Opts: opts}
	installUC := application.NewInstallUseCase(env, fakes.Clock{}, paths, cfgRepo, storage, fnt, wiz)
	var out bytes.Buffer
	if err := installUC.ExecuteInteractive(ctx, false, false, nil, nil, strings.NewReader(""), &out); err != nil {
		t.Fatalf("ExecuteInteractive falló: %v", err)
	}
	rawRC, _ := os.ReadFile(bashrc)
	if !strings.Contains(string(rawRC), install.ShellBlockStart) {
		t.Fatalf("bloque shell no instalado: %q", string(rawRC))
	}

	// Uninstall --full restaura settings.json desde backup.
	uninstallUC := application.NewUninstallUseCase(paths, storage, fnt)
	out.Reset()
	if err := uninstallUC.Execute(ctx, install.UninstallOptions{Full: true}, &out); err != nil {
		t.Fatalf("Uninstall --full falló: %v", err)
	}
	restoredSet, _ := os.ReadFile(filepath.Join(agyHome, "settings.json"))
	if string(restoredSet) != `{"model":"orig"}` {
		t.Fatalf("settings.json no restaurado desde backup: %q", string(restoredSet))
	}

	// ConfigUseCase con wizard interactivo cancelado.
	wizCancel := &fakes.Wizard{Interactive: true, Err: os.ErrClosed}
	cfgUC := application.NewConfigUseCase(paths, cfgRepo, wizCancel, installUC)
	if err := cfgUC.Execute(ctx, application.ConfigInput{}, strings.NewReader(""), &out); err == nil {
		t.Fatal("esperaba propagación de error de wizard")
	}
}

func TestRunWrappedUseCaseEnvOverrides(t *testing.T) {
	env := &fakes.Env{Vars: map[string]string{
		"AGY_BIN":        "/usr/local/bin/agy",
		"AGY_HIDE_MASK":  "[hidden]",
		"AGY_HIDE_EMAIL": "a@b.com, c@d.com",
	}}
	paths := &fakes.PathResolver{Paths: config.Paths{Config: "/tmp/c"}}
	ptyFake := &fakes.PTYRunner{ExitCode: 0}
	uc := application.NewRunWrappedUseCase(env, paths, &fakes.ConfigRepo{}, ptyFake)
	code, err := uc.Execute(context.Background(), application.RunWrappedInput{Passthrough: []string{"--version"}})
	if err != nil || code != 0 {
		t.Fatalf("RunWrapped falló: code=%d err=%v", code, err)
	}
	if ptyFake.LastOpts.Mask != "[hidden]" || len(ptyFake.LastOpts.Emails) != 2 || ptyFake.LastOpts.NoRedact {
		t.Fatalf("opciones PTY inesperadas: %+v", ptyFake.LastOpts)
	}
}

type fakeReleaseClient struct {
	tag      string
	sums     string
	sha      string
	tmpPath  string
	replaced bool
}

func (f *fakeReleaseClient) ResolveLatestTag(_ context.Context, _, _, _ string) (string, error) {
	return f.tag, nil
}
func (f *fakeReleaseClient) FetchChecksums(_ context.Context, _, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(f.sums)), nil
}
func (f *fakeReleaseClient) DownloadToTemp(_ context.Context, _, _, _ string, _ int64) (string, string, error) {
	return f.tmpPath, f.sha, nil
}
func (f *fakeReleaseClient) ReplaceBinaryAtomic(_ context.Context, _, _, _ string) error {
	f.replaced = true
	return nil
}
func (f *fakeReleaseClient) RemoveFile(_ string) {}
func (f *fakeReleaseClient) GOOS() string        { return "darwin" }
func (f *fakeReleaseClient) GOARCH() string      { return "arm64" }

func TestUpdateUseCaseExecuteAndCheck(t *testing.T) {
	sum := strings.Repeat("a", 64)
	client := &fakeReleaseClient{
		tag:     "v9.0.0",
		sums:    sum + "  agy-gomemory-darwin-arm64\n",
		sha:     sum,
		tmpPath: "/tmp/new.tmp",
	}
	cmdRunner := &fakes.CommandRunner{}
	paths := &fakes.PathResolver{Paths: config.Paths{Binary: "/tmp/agy-gomemory"}}
	uc := application.NewUpdateUseCase(&fakes.Env{}, paths, client, cmdRunner)

	var out, errOut bytes.Buffer
	if err := uc.Execute(context.Background(), application.UpdateInput{CheckOnly: true}, &out, &errOut); err != nil {
		t.Fatalf("update --check falló: %v", err)
	}
	if client.replaced || cmdRunner.LastBin != "" {
		t.Fatal("--check no debía reemplazar ni ejecutar install")
	}

	out.Reset()
	if err := uc.Execute(context.Background(), application.UpdateInput{IncludeFonts: true}, &out, &errOut); err != nil {
		t.Fatalf("update Execute falló: %v", err)
	}
	if !client.replaced || cmdRunner.LastBin != "/tmp/agy-gomemory" {
		t.Fatalf("esperaba reemplazo y re-ejecución de install: replaced=%v bin=%q", client.replaced, cmdRunner.LastBin)
	}
}

func TestFontsUseCaseAndInstallWithFontsAndStatusShell(t *testing.T) {
	ctx := context.Background()
	fnt := &fakes.Fonts{
		Dir: "/tmp/fonts",
		InstallR: fonts.InstallResult{
			Dir:            "/tmp/fonts",
			Installed:      []string{"FiraCodeNerdFont-Regular.ttf"},
			AlreadyPresent: []string{"SymbolsNerdFont-Regular.ttf"},
			CacheRefreshed: true,
		},
		Detected: []string{"FiraCodeNerdFont-Regular.ttf"},
	}
	fUC := application.NewFontsUseCase(fnt)
	var out bytes.Buffer
	if err := fUC.Execute(ctx, &out); err != nil {
		t.Fatalf("FontsUseCase falló: %v", err)
	}
	if !strings.Contains(out.String(), "instalada") || !strings.Contains(out.String(), "ya presente") || !strings.Contains(out.String(), "fc-cache") {
		t.Fatalf("salida FontsUseCase incompleta: %q", out.String())
	}

	// Install con ApplyFonts=true + desactivar flow en reinstalación (cubre restoreHooks y fontsState).
	tmp := t.TempDir()
	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case "HOME":
			return filepath.Join(tmp, "home")
		case "AGY_HOME":
			return filepath.Join(tmp, "agy")
		case "AGY_CONFIG_HOME":
			return filepath.Join(tmp, "cfg")
		default:
			return ""
		}
	})
	_ = os.MkdirAll(filepath.Join(tmp, "home"), 0o755)
	fakeBin := filepath.Join(tmp, "fake-bin")
	_ = os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755)

	paths := sys.NewOSPathResolver(env)
	cfgRepo := fs.NewConfigRepo()
	storage := fs.NewInstallStorage(env)
	installUC := application.NewInstallUseCase(env, fakes.Clock{}, paths, cfgRepo, storage, fnt, nil)
	statusUC := application.NewStatusUseCase(paths, cfgRepo, storage, fnt)
	uninstallUC := application.NewUninstallUseCase(paths, storage, fnt)

	opts := install.DefaultOptions(config.Default())
	opts.SourceBinary = fakeBin
	opts.ApplyFonts = true
	if err := installUC.Execute(ctx, opts, &out); err != nil {
		t.Fatalf("Install con fonts falló: %v", err)
	}
	// Status con shell wrapper y fonts detectadas.
	out.Reset()
	statusUC.Execute(ctx, &out)
	if !strings.Contains(out.String(), "wrapper (") || !strings.Contains(out.String(), "Nerd Fonts detectadas") {
		t.Fatalf("status inesperado: %q", out.String())
	}
	// Reinstalar desactivando flow y hide_email (cubre ramas de limpieza).
	opts.Config.Flow = false
	opts.Config.HideEmail = false
	if err := installUC.Execute(ctx, opts, &out); err != nil {
		t.Fatalf("re-install desactivando flow/hide_email falló: %v", err)
	}
	if err := uninstallUC.Execute(ctx, install.UninstallOptions{Force: true}, &out); err != nil {
		t.Fatalf("uninstall force falló: %v", err)
	}
}
