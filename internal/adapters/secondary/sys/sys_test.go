package sys_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
)

func TestResolvePathsBinLinkAndShellRC(t *testing.T) {
	home := t.TempDir()
	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case "HOME":
			return home
		case "SHELL":
			return "/bin/zsh"
		default:
			return ""
		}
	})
	paths := sys.NewOSPathResolver(env)
	p := paths.Resolve()
	want := filepath.Join(home, ".local", "bin", filepath.Base(p.Binary))
	if p.BinLink != want {
		t.Fatalf("BinLink=%q want %q", p.BinLink, want)
	}
	if rc := paths.ResolveShellRC(); rc != filepath.Join(home, ".zshrc") {
		t.Fatalf("ResolveShellRC=%q", rc)
	}

	customDir := filepath.Join(home, "custom-bin")
	env2 := sys.NewOSEnv(func(k string) string {
		switch k {
		case "HOME":
			return home
		case "AGY_GOMEMORY_BIN_DIR":
			return customDir
		case "AGY_GOMEMORY_SHELL_RC":
			return filepath.Join(home, ".customrc")
		default:
			return ""
		}
	})
	paths2 := sys.NewOSPathResolver(env2)
	if got := paths2.Resolve().BinLink; got != filepath.Join(customDir, filepath.Base(p.Binary)) {
		t.Fatalf("BinLink custom=%q", got)
	}
	if got := paths2.ResolveShellRC(); got != filepath.Join(home, ".customrc") {
		t.Fatalf("ResolveShellRC override=%q", got)
	}
}

func TestMCPAdapterDiscoverAndDiagnose(t *testing.T) {
	tmp := t.TempDir()
	cfgHome := filepath.Join(tmp, "config")
	env := sys.NewOSEnv(func(k string) string {
		switch k {
		case "AGY_HOME":
			return tmp
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	})
	paths := sys.NewOSPathResolver(env)
	adapter := sys.NewMCPAdapter(paths)

	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("mcp/gomemory/get_context.json", "{}")
	mustWrite("mcp/gomemory/save_memory.json", "{}")
	mustWrite("mcp/codegraph/codegraph_explore.json", "{}")
	mustWrite("mcp/codebase-memory/old.json", "{}")
	mustWrite("mcp/apagado/tool.json", "{}")
	mustWrite("config/mcp_config.json", `{
		"mcpServers": {
			"gomemory": {"command": "mem", "args": ["mcp"]},
			"codegraph": {"command": "codegraph", "args": ["serve", "--mcp"]},
			"offline": {"command": "x"},
			"apagado": {"command": "y", "disabled": true}
		}
	}`)

	got := adapter.Discover(context.Background(), tmp, nil)
	if len(got) != 3 {
		t.Fatalf("esperados 3 servidores, obtenidos %+v", got)
	}
	if got[0].Name != "codegraph" || got[0].Tools != 1 || got[1].Name != "gomemory" || got[1].Tools != 2 || got[2].Status != "disconnected" {
		t.Fatalf("servidores inesperados: %+v", got)
	}

	rep := adapter.Diagnose(context.Background())
	if len(rep.StaleDirs) != 2 {
		t.Fatalf("esperados 2 huérfanos, obtenidos %v", rep.StaleDirs)
	}
	if err := adapter.RemoveDir(context.Background(), rep.StaleDirs[0]); err != nil {
		t.Fatalf("RemoveDir error: %v", err)
	}
}

func TestCommandRunnerAndTerminal(t *testing.T) {
	runner := sys.NewOSCommandRunner()
	var out, errOut bytes.Buffer
	if err := runner.RunCommand(context.Background(), "/bin/sh", []string{"-c", "echo ok"}, &out, &errOut); err != nil {
		t.Fatalf("RunCommand error: %v", err)
	}
	if out.String() != "ok\n" {
		t.Fatalf("stdout=%q", out.String())
	}
	term := sys.NewOSTerminal()
	if _, ok := term.Width(&out); ok {
		t.Fatal("bytes.Buffer no debe reportar ancho de TTY")
	}
}

func TestGitAndHCDExecAdapters(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// Script simulando `mem hcd show --json`.
	fakeMem := filepath.Join(tmp, "mem")
	script := `#!/bin/sh
echo '{"ok":true,"unit_id":"HCD-042","kind":"feature","stage":"clarify","definition_revision":"r1","next_action":{"skill":"hcd-clarify","why":"Q1"},"tasks":[{"status":"verified"},{"status":"pending"}]}'
`
	if err := os.WriteFile(fakeMem, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	hcd := sys.NewHCDExecAdapter()
	st := hcd.QueryClarify(ctx, tmp, fakeMem)
	if !st.OK || st.UnitID != "HCD-042" || st.Stage != "clarify" {
		t.Fatalf("QueryClarify inesperado: %+v", st)
	}
	info := hcd.QueryStatus(ctx, tmp, fakeMem)
	if info == nil || info.ID != "HCD-042" || info.Done != 1 || info.Total != 2 {
		t.Fatalf("QueryStatus inesperado: %+v", info)
	}

	// Script simulando `git`.
	fakeGit := filepath.Join(tmp, "git")
	gitScript := `#!/bin/sh
if [ "$1" = "rev-parse" ]; then echo "main"; else echo " M file.go"; fi
`
	if err := os.WriteFile(fakeGit, []byte(gitScript), 0o755); err != nil {
		t.Fatal(err)
	}
	gitAd := sys.NewGitExecAdapter()
	br, dirty := gitAd.BranchAndDirty(ctx, tmp, fakeGit)
	if br != "main" || !dirty {
		t.Fatalf("BranchAndDirty=%q,%v want main,true", br, dirty)
	}
}
