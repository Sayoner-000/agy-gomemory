package fonts

import "testing"

func TestBundledCatalog(t *testing.T) {
	all := Bundled()
	if len(all) != 4 {
		t.Fatalf("esperadas 4 fuentes, got %d", len(all))
	}
	for _, f := range all {
		if f.Family == "" || f.FileName == "" || f.Asset == "" {
			t.Fatalf("fuente incompleta: %+v", f)
		}
	}
}
