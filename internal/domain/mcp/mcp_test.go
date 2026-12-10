package mcp

import "testing"

func TestManagedServersParseAndSort(t *testing.T) {
	m := ManagedServers()
	if _, ok := m["gomemory"]; !ok {
		t.Fatal("falta gomemory")
	}
	if _, ok := m["codegraph"]; !ok {
		t.Fatal("falta codegraph")
	}

	raw := []any{
		"context7",
		map[string]any{"name": "gomemory", "connected": true, "tools": float64(33)},
		map[string]any{"name": "offline", "status": "disconnected", "tools": []any{"a"}},
		map[string]any{"name": ""},
	}
	got := ParseStdinServers(raw)
	if len(got) != 3 {
		t.Fatalf("esperados 3, got %+v", got)
	}
	SortServers(got)
	if got[0].Name != "context7" || got[1].Name != "gomemory" || got[2].Name != "offline" {
		t.Fatalf("orden inesperado: %+v", got)
	}
}
