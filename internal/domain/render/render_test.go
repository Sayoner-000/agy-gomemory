package render

import (
	"strings"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

func TestComposeLinesAllStylesLayoutsAndWidth(t *testing.T) {
	now := time.Unix(1700000000, 0)
	data, extras, turn := SampleData(120, now)
	turn.LoopWarning = "run_command (3×)"
	data.ToolConfirmationPending = true
	tc := 2
	data.TaskCount = &tc
	data.Vim = &VimInfo{Mode: "NORMAL"}

	for _, st := range theme.Styles() {
		for _, layout := range []config.Layout{config.LayoutColumns, config.LayoutStack} {
			cfg := config.Default()
			cfg.Style = st.Name
			cfg.Layout = layout
			pal, _ := theme.Resolve("claude", nil)
			lines := ComposeLines(data, extras, turn, Options{
				Config:  cfg,
				Palette: pal,
				Color:   true,
				Width:   120,
				Now:     now,
			})
			if len(lines) < 3 {
				t.Fatalf("estilo %s/%s produjo muy pocas líneas: %d", st.Name, layout, len(lines))
			}
			joined := StripANSI(strings.Join(lines, "\n"))
			if !strings.Contains(joined, "↻ bucle: run_command (3×)") {
				t.Errorf("estilo %s/%s no mostró alerta loopBreaker", st.Name, layout)
			}
			for _, l := range lines {
				if VisibleWidth(l) > 116 {
					t.Errorf("estilo %s/%s excede ancho 116 (%d): %s", st.Name, layout, VisibleWidth(l), StripANSI(l))
				}
			}
		}
	}

	// BarMode quota + BarBoth + sin color.
	pal, _ := theme.Resolve("gomemory", nil)
	cfgQuota := config.Default()
	cfgQuota.BarMode = config.BarQuota
	_ = ComposeLines(data, extras, turn, Options{Config: cfgQuota, Palette: pal, Color: false, Width: 80, Now: now})
	cfgBoth := config.Default()
	cfgBoth.BarMode = config.BarBoth
	cfgBoth.Panel = false
	_ = ComposeLines(data, extras, turn, Options{Config: cfgBoth, Palette: pal, Color: true, Width: 60, Now: now})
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

func TestRenderHCDClarifyBadgeAndSync(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	opts := Options{Config: config.Default(), Palette: pal, Color: true, Width: 100}
	hcd := &HCDInfo{ID: "HCD-001", Kind: "feature", Stage: "clarify", Done: 0, Total: 0}

	lines := RenderHCD(hcd, opts, 80)
	if len(lines) != 1 {
		t.Fatalf("se esperaba 1 línea HCD para stage=clarify, got %v", lines)
	}
	plain := StripANSI(lines[0])
	if !strings.Contains(plain, "HCD-001") || !strings.Contains(plain, "aclarar") {
		t.Fatalf("badge informativo de aclaración ausente: %q", plain)
	}

	hcd2 := &HCDInfo{ID: "HCD-002", Kind: "feature", Stage: "implement", Done: 0, Total: 6}
	synced := syncHCDWithPlanSteps(hcd2, &flow.Turn{PlanDone: 3, PlanTotal: 6})
	if synced.Done != 3 || hcd2.Done != 0 {
		t.Fatalf("syncHCDWithPlanSteps inesperado: synced=%+v orig=%+v", synced, hcd2)
	}
	closed := &HCDInfo{ID: "HCD-002", Kind: "feature", Stage: "close", Done: 6, Total: 6}
	if s := syncHCDWithPlanSteps(closed, &flow.Turn{PlanDone: 2, PlanTotal: 6}); s.Done != 6 {
		t.Fatalf("no debe retroceder HCD verificado: got %d", s.Done)
	}
}

func TestFmtResetAndBurningFast(t *testing.T) {
	if FmtReset(0) != "" || FmtReset(30) != "1m" || FmtReset(3700) != "1h 1m" || FmtReset(90000) != "1d 1h" {
		t.Fatalf("FmtReset inesperado")
	}
	rem := 0.2
	reset := 14400.0
	if !IsBurningFast(&QuotaBucket{RemainingFraction: &rem, ResetInSeconds: &reset}, 18000, time.Now()) {
		t.Fatal("esperaba IsBurningFast=true")
	}
}
