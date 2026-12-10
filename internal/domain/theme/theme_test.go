package theme

import "testing"

func TestPresetsContrastAndResolve(t *testing.T) {
	all := Presets()
	if len(all) != 9 {
		t.Fatalf("esperadas 9 paletas, obtenidas %d", len(all))
	}
	for _, pr := range all {
		warns := CheckContrast(pr.Palette)
		if len(warns) > 0 {
			t.Errorf("paleta %s tiene avisos WCAG: %v", pr.Name, warns)
		}
		if !ValidPalette(pr.Name) {
			t.Errorf("ValidPalette(%s) = false", pr.Name)
		}
	}
	if !ValidPalette("") || !ValidPalette("custom") || ValidPalette("inexistente") {
		t.Fatal("ValidPalette devolvió resultado inesperado")
	}

	styles := Styles()
	if len(styles) != 4 {
		t.Fatalf("esperados 4 estilos, got %d", len(styles))
	}
	for _, st := range styles {
		if !ValidStyle(string(st.Name)) {
			t.Errorf("ValidStyle(%s) = false", st.Name)
		}
	}
	if ValidStyle("invalid") {
		t.Fatal("ValidStyle(invalid) debe ser false")
	}

	allCustom := map[string]string{
		"abismo":   "#010203",
		"panel":    "#111213",
		"panel_hi": "#212223",
		"lila_bg":  "#313233",
		"warn_bg":  "#414243",
		"err_bg":   "#515253",
		"lila":     "#616263",
		"accent":   "#22e3f7",
		"cian":     "#717273",
		"azur":     "#818283",
		"violeta":  "#919293",
		"text":     "#a1a2a3",
		"muted":    "#b1b2b3",
		"dim":      "#c1c2c3",
		"warning":  "#d1d2d3",
		"error":    "#e1e2e3",
		"ignored":  "",
	}
	p, err := Resolve("claude", allCustom)
	if err != nil {
		t.Fatalf("Resolve falló: %v", err)
	}
	if p.Color("accent") != "#22e3f7" || p.Color("panel_hi") != "#212223" || p.Color("unknown") != p.Text {
		t.Fatalf("Color() inesperado: %+v", p)
	}
	for _, role := range []string{"abismo", "panel", "panelHi", "lilaBg", "warnBg", "errBg", "lila", "accent", "cian", "azur", "violeta", "text", "muted", "dim", "warning", "error"} {
		if p.Color(role) == "" {
			t.Errorf("Color(%s) vacío", role)
		}
	}

	if _, err := Resolve("gomemory", map[string]string{"accent": "rojo"}); err == nil {
		t.Fatal("esperaba error con hex inválido")
	}
	if _, err := Resolve("desconocida", nil); err == nil {
		t.Fatal("esperaba error con paleta desconocida")
	}

	// HexToRGB fallback en entradas inválidas y CheckContrast con bajo contraste.
	r, g, b := HexToRGB("bad")
	if r != 229 || g != 244 || b != 255 {
		t.Fatalf("fallback RGB inesperado: %d,%d,%d", r, g, b)
	}
	r2, g2, b2 := HexToRGB("#zzzzzz")
	if r2 != 229 || g2 != 244 || b2 != 255 {
		t.Fatalf("fallback RGB hex inválido inesperado: %d,%d,%d", r2, g2, b2)
	}
	badPal := Palette{Abismo: "#111111", Accent: "#121212", Cian: "#121212", Text: "#121212", Muted: "#121212", Lila: "#121212", Warning: "#121212", Error: "#121212"}
	if warns := CheckContrast(badPal); len(warns) != 7 {
		t.Fatalf("esperados 7 avisos WCAG, got %d", len(warns))
	}
}
