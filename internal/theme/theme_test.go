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
	}

	p, err := Resolve("claude", map[string]string{"accent": "#22e3f7"})
	if err != nil {
		t.Fatalf("Resolve falló: %v", err)
	}
	if p.Accent != "#22e3f7" {
		t.Fatalf("override custom no aplicado: %s", p.Accent)
	}

	if _, err := Resolve("gomemory", map[string]string{"accent": "rojo"}); err == nil {
		t.Fatal("esperaba error con hex inválido")
	}
	if _, err := Resolve("desconocida", nil); err == nil {
		t.Fatal("esperaba error con paleta desconocida")
	}
}
