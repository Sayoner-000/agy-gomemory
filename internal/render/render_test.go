package render

import (
	"strings"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

func TestComposeLinesAllStylesAndWidth(t *testing.T) {
	now := time.Unix(1700000000, 0)
	data, extras, turn := SampleData(120, now)
	turn.LoopWarning = "run_command (3×)"

	for _, st := range theme.Styles() {
		cfg := config.Default()
		cfg.Style = st.Name
		pal, _ := theme.Resolve("claude", nil)
		lines := ComposeLines(data, extras, turn, Options{
			Config:  cfg,
			Palette: pal,
			Color:   true,
			Width:   120,
			Now:     now,
		})
		if len(lines) < 3 {
			t.Fatalf("estilo %s produjo muy pocas líneas: %d", st.Name, len(lines))
		}
		joined := StripANSI(strings.Join(lines, "\n"))
		if !strings.Contains(joined, "↻ bucle: run_command (3×)") {
			t.Errorf("estilo %s no mostró alerta loopBreaker", st.Name)
		}
		if !strings.Contains(joined, "gomemory") || !strings.Contains(joined, "codegraph") {
			t.Errorf("estilo %s no mostró MCPs", st.Name)
		}
		for _, l := range lines {
			if VisibleWidth(l) > 116 {
				t.Errorf("estilo %s excede ancho 116 (%d): %s", st.Name, VisibleWidth(l), StripANSI(l))
			}
		}
	}
}

func TestRenderMCPAlwaysShowsOverflowCount(t *testing.T) {
	mcps := []mcp.Server{
		{Name: "codebase-memory", Status: "connected", Tools: 15},
		{Name: "codebase-memory-mcp", Status: "connected", Tools: 15},
		{Name: "codegraph", Status: "connected", Tools: 1},
		{Name: "context7", Status: "connected", Tools: 2},
		{Name: "gomemory", Status: "connected", Tools: 33},
	}
	pal, _ := theme.Resolve("gomemory", nil)
	lines := RenderMCP(mcps, Options{Config: config.Default(), Palette: pal, Color: false}, 36, 2, 5)
	if len(lines) == 0 || len(lines) > 2 {
		t.Fatalf("líneas inesperadas: %v", lines)
	}
	last := lines[len(lines)-1]
	if !strings.Contains(last, "+") {
		t.Fatalf("debió incluir indicador +N al truncar servidores: %q", last)
	}
	for _, l := range lines {
		if VisibleWidth(l) > 36 {
			t.Fatalf("línea excede 36: %q", l)
		}
	}
}

func TestRenderHCDClarifyBadge(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	opts := Options{Config: config.Default(), Palette: pal, Color: true, Width: 100}
	hcd := &HCDInfo{ID: "HCD-001", Kind: "feature", Stage: "clarify", Done: 0, Total: 0}

	lines := RenderHCD(hcd, opts, 80)
	if len(lines) != 1 {
		t.Fatalf("se esperaba 1 línea HCD para stage=clarify (incluso con Total=0), got %v", lines)
	}
	plain := StripANSI(lines[0])
	if !strings.Contains(plain, "HCD-001") || !strings.Contains(plain, "aclarar") {
		t.Fatalf("badge informativo de aclaración ausente: %q", plain)
	}
	if VisibleWidth(lines[0]) > 80 {
		t.Fatalf("línea excede 80 cols: %d", VisibleWidth(lines[0]))
	}
}

func TestSyncHCDWithPlanStepsUpdatesProgressBar(t *testing.T) {
	hcd := &HCDInfo{ID: "HCD-002", Kind: "feature", Stage: "implement", Done: 0, Total: 6}
	turn := &flow.Turn{PlanDone: 3, PlanTotal: 6}
	synced := syncHCDWithPlanSteps(hcd, turn)
	if synced.Done != 3 || synced.Total != 6 {
		t.Fatalf("synced=%d/%d want 3/6", synced.Done, synced.Total)
	}
	if hcd.Done != 0 {
		t.Fatal("syncHCDWithPlanSteps no debe mutar el struct original")
	}

	// Si HCD ya está en close con 6/6 verificadas, no debe retroceder.
	closed := &HCDInfo{ID: "HCD-002", Kind: "feature", Stage: "close", Done: 6, Total: 6}
	syncedClosed := syncHCDWithPlanSteps(closed, &flow.Turn{PlanDone: 2, PlanTotal: 6})
	if syncedClosed.Done != 6 {
		t.Fatalf("no debe retroceder HCD verificado: got %d want 6", syncedClosed.Done)
	}
}
