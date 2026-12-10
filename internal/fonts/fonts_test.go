package fonts

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBundledFontsValidTTF(t *testing.T) {
	list := Bundled()
	if len(list) != 4 {
		t.Fatalf("se esperaban 4 fuentes embebidas, got %d", len(list))
	}
	for _, f := range list {
		data, err := ReadTTF(f.Asset)
		if err != nil {
			t.Fatalf("ReadTTF(%s) falló: %v", f.Asset, err)
		}
		if len(data) < 1024 {
			t.Fatalf("fuente %s demasiado pequeña (%d bytes)", f.FileName, len(data))
		}
		// Cabecera TrueType (\x00\x01\x00\x00) u OpenType (OTTO / true).
		hdr := data[:4]
		validHdr := bytes.Equal(hdr, []byte{0x00, 0x01, 0x00, 0x00}) ||
			bytes.Equal(hdr, []byte("OTTO")) ||
			bytes.Equal(hdr, []byte("true"))
		if !validHdr {
			t.Fatalf("cabecera TTF/OTF inválida en %s: %x", f.FileName, hdr)
		}
	}
}

func TestInstallBundledIdempotentAndUninstall(t *testing.T) {
	dir := t.TempDir()
	// Pre-crear una fuente existente para verificar que no se sobrescribe ni se borra en uninstall.
	preExisting := filepath.Join(dir, "FiraCodeNerdFont-Regular.ttf")
	if err := os.WriteFile(preExisting, []byte("custom-user-font"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		if k == "AGY_GOMEMORY_FONT_DIR" {
			return dir
		}
		return ""
	}

	res1, err := InstallBundled(context.Background(), env)
	if err != nil {
		t.Fatalf("InstallBundled 1 falló: %v", err)
	}
	if len(res1.Installed) != 3 {
		t.Fatalf("se esperaban 3 fuentes nuevas, got %v", res1.Installed)
	}
	if len(res1.AlreadyPresent) != 1 || res1.AlreadyPresent[0] != "FiraCodeNerdFont-Regular.ttf" {
		t.Fatalf("se esperaba FiraCode ya presente, got %v", res1.AlreadyPresent)
	}

	// Segunda ejecución debe ser 100% idempotente.
	res2, err := InstallBundled(context.Background(), env)
	if err != nil {
		t.Fatalf("InstallBundled 2 falló: %v", err)
	}
	if len(res2.Installed) != 0 || len(res2.AlreadyPresent) != 4 {
		t.Fatalf("segunda instalación no fue idempotente: %+v", res2)
	}

	// DetectInstalled debe encontrar las 4.
	found := DetectInstalled(env)
	if len(found) < 4 {
		t.Fatalf("DetectInstalled encontró menos de 4 fuentes: %v", found)
	}

	// Uninstall solo debe borrar las 3 que instaló agy-gomemory y preservar la preexistente.
	removed := Uninstall(context.Background(), res1.Dir, res1.Installed)
	if len(removed) != 3 {
		t.Fatalf("Uninstall retiró %d fuentes, want 3", len(removed))
	}
	raw, err := os.ReadFile(preExisting)
	if err != nil || string(raw) != "custom-user-font" {
		t.Fatalf("Uninstall alteró fuente preexistente del usuario: %q err=%v", string(raw), err)
	}
}
