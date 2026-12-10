package config

import (
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

func TestDefaultsPresetsNormalizeValidateAndEnv(t *testing.T) {
	cfg := Default()
	if cfg.ConfirmBox {
		t.Fatal("ConfirmBox debe estar desactivado por defecto")
	}
	if cfg.ConfirmHotkey != "" {
		t.Fatalf("ConfirmHotkey defecto=%q want vacío", cfg.ConfirmHotkey)
	}
	if !cfg.AutoHCDClarify {
		t.Fatal("AutoHCDClarify debe estar activo por defecto")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() falló: %v", err)
	}

	cfg.ApplyPreset(PresetFocus)
	if cfg.Panel || cfg.FlowSteps != 2 || cfg.ShowCache {
		t.Fatalf("PresetFocus inesperado: %+v", cfg)
	}
	cfg.ApplyPreset(PresetStudio)
	if !cfg.Panel || cfg.FlowSteps != 5 || !cfg.ShowCache {
		t.Fatalf("PresetStudio inesperado: %+v", cfg)
	}
	cfg.ApplyPreset(Preset("other"))
	if cfg.Preset != PresetCockpit || cfg.FlowSteps != 3 {
		t.Fatalf("Preset default inesperado: %+v", cfg)
	}

	// Normalize corrige valores inválidos y marca legacy "⟦mem⟧".
	dirty := Config{
		Palette:              "unknown",
		Style:                theme.Style("bad"),
		Layout:               Layout("bad"),
		Preset:               Preset("bad"),
		BarMode:              BarMode("bad"),
		Brand:                "⟦mem⟧",
		FlowSteps:            99,
		LoopBreakerThreshold: 0,
		HideEmails:           []string{" a@b.com ", "", "c@d.com"},
		ConfirmHotkey:        " CTRL+G ",
	}
	dirty.Normalize()
	if dirty.Palette != "gomemory" || dirty.Style != theme.StyleSurface || dirty.Layout != LayoutColumns ||
		dirty.Preset != PresetCockpit || dirty.BarMode != BarContext || dirty.Brand != "mem" ||
		dirty.FlowSteps != 8 || dirty.LoopBreakerThreshold != 3 || len(dirty.HideEmails) != 2 ||
		dirty.ConfirmHotkey != "ctrl+g" {
		t.Fatalf("Normalize incompleto: %+v", dirty)
	}
	dirty.FlowSteps = -5
	dirty.Normalize()
	if dirty.FlowSteps != 0 {
		t.Fatalf("FlowSteps negativo no se acotó a 0: %d", dirty.FlowSteps)
	}

	// Validate detecta campos inválidos.
	invalidCases := []Config{
		{Palette: "nope", Style: theme.StyleSurface, Layout: LayoutColumns, Preset: PresetCockpit, BarMode: BarContext},
		{Palette: "gomemory", Style: theme.Style("nope"), Layout: LayoutColumns, Preset: PresetCockpit, BarMode: BarContext},
		{Palette: "gomemory", Style: theme.StyleSurface, Layout: Layout("nope"), Preset: PresetCockpit, BarMode: BarContext},
		{Palette: "gomemory", Style: theme.StyleSurface, Layout: LayoutColumns, Preset: Preset("nope"), BarMode: BarContext},
		{Palette: "gomemory", Style: theme.StyleSurface, Layout: LayoutColumns, Preset: PresetCockpit, BarMode: BarMode("nope")},
		{Palette: "gomemory", Style: theme.StyleSurface, Layout: LayoutColumns, Preset: PresetCockpit, BarMode: BarContext, FlowSteps: 10},
		{Palette: "gomemory", Style: theme.StyleSurface, Layout: LayoutColumns, Preset: PresetCockpit, BarMode: BarContext, CustomTheme: map[string]string{"accent": "bad"}},
	}
	for i, c := range invalidCases {
		if err := c.Validate(); err == nil {
			t.Errorf("caso inválido %d debía fallar Validate()", i)
		}
	}

	// ApplyEnv aplica todos los overrides soportados.
	cfg = Default()
	cfg.ApplyEnv(nil)
	cfg.ApplyEnv(func(k string) string {
		m := map[string]string{
			"AGY_GOMEMORY_PALETTE":          "tokyo",
			"AGY_GOMEMORY_STYLE":            "powerline",
			"AGY_GOMEMORY_LAYOUT":           "stack",
			"AGY_GOMEMORY_PRESET":           "focus",
			"AGY_GOMEMORY_PANEL":            "1",
			"AGY_GOMEMORY_MCP":              "0",
			"AGY_GOMEMORY_FLOW":             "0",
			"AGY_GOMEMORY_STEPS":            "4",
			"AGY_GOMEMORY_NO_MEM":           "1",
			"AGY_GOMEMORY_HIDE_EMAIL":       "0",
			"AGY_GOMEMORY_HIDE_EMAIL_MASK":  "[x]",
			"AGY_GOMEMORY_HIDE_EMAILS":      "a@b.com, c@d.com",
			"AGY_GOMEMORY_CONFIRM_BOX":      "1",
			"AGY_GOMEMORY_CONFIRM_HOTKEY":   "CTRL+K",
			"AGY_GOMEMORY_AUTO_HCD_CLARIFY": "0",
		}
		return m[k]
	})
	if cfg.Palette != "tokyo" || cfg.Style != theme.StylePowerline || cfg.Layout != LayoutStack ||
		cfg.Preset != PresetFocus || !cfg.Panel || cfg.MCP || cfg.Flow || cfg.FlowSteps != 4 ||
		cfg.ShowHCD || cfg.HideEmail || cfg.HideEmailMask != "[x]" || len(cfg.HideEmails) != 2 ||
		!cfg.ConfirmBox || cfg.ConfirmHotkey != "ctrl+k" || cfg.AutoHCDClarify {
		t.Fatalf("ApplyEnv inesperado: %+v", cfg)
	}
}
