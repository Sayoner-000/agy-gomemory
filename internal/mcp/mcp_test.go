package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverIgnoresOrphansAndDisabled(t *testing.T) {
	tmp := t.TempDir()
	cfgHome := filepath.Join(tmp, "config")
	env := func(k string) string {
		switch k {
		case "AGY_HOME":
			return tmp
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	}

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

	got := Discover(context.Background(), tmp, nil, env)
	if len(got) != 3 {
		t.Fatalf("esperados 3 servidores (codegraph, gomemory, offline), obtenidos %+v", got)
	}
	if got[0].Name != "codegraph" || got[0].Status != "connected" || got[0].Tools != 1 {
		t.Fatalf("servidor 0 inesperado: %+v", got[0])
	}
	if got[1].Name != "gomemory" || got[1].Status != "connected" || got[1].Tools != 2 {
		t.Fatalf("servidor 1 inesperado: %+v", got[1])
	}
	if got[2].Name != "offline" || got[2].Status != "disconnected" {
		t.Fatalf("servidor 2 inesperado: %+v", got[2])
	}

	rep := Diagnose(context.Background(), env)
	if len(rep.StaleDirs) != 2 {
		t.Fatalf("esperados 2 directorios huérfanos (apagado, codebase-memory), obtenidos %v", rep.StaleDirs)
	}
}
