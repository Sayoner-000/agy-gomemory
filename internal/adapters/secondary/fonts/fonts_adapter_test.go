package fonts_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	domfonts "github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
)

func TestBundledFontsValidTTFAndUserFontDir(t *testing.T) {
	for _, f := range domfonts.Bundled() {
		data, err := fonts.ReadTTF(f.Asset)
		if err != nil {
			t.Fatalf("ReadTTF(%s) falló: %v", f.Asset, err)
		}
		if len(data) < 1024 {
			t.Fatalf("fuente %s demasiado pequeña (%d bytes)", f.FileName, len(data))
		}
		hdr := data[:4]
		validHdr := bytes.Equal(hdr, []byte{0x00, 0x01, 0x00, 0x00}) ||
			bytes.Equal(hdr, []byte("OTTO")) ||
			bytes.Equal(hdr, []byte("true"))
		if !validHdr {
			t.Fatalf("cabecera TTF/OTF inválida en %s: %x", f.FileName, hdr)
		}
	}

	if d := fonts.UserFontDirFor("darwin", func(k string) string {
		if k == "HOME" {
			return "/Users/u"
		}
		return ""
	}); d != filepath.Join("/Users/u", "Library", "Fonts") {
		t.Fatalf("darwin dir=%q", d)
	}
	if d := fonts.UserFontDirFor("linux", func(k string) string {
		if k == "XDG_DATA_HOME" {
			return "/xdg"
		}
		return ""
	}); d != filepath.Join("/xdg", "fonts") {
		t.Fatalf("linux xdg dir=%q", d)
	}
	if d := fonts.UserFontDirFor("windows", func(k string) string {
		if k == "LOCALAPPDATA" {
			return `C:\Users\u\AppData\Local`
		}
		return ""
	}); d == "" {
		t.Fatal("windows dir vacío")
	}
}

func TestInstallBundledIdempotentAndUninstall(t *testing.T) {
	dir := t.TempDir()
	preExisting := filepath.Join(dir, "FiraCodeNerdFont-Regular.ttf")
	if err := os.WriteFile(preExisting, []byte("custom-user-font"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := sys.NewOSEnv(func(k string) string {
		if k == "AGY_GOMEMORY_FONT_DIR" {
			return dir
		}
		return ""
	})
	adapter := fonts.NewAdapter(env)

	res1, err := adapter.InstallBundled(context.Background())
	if err != nil {
		t.Fatalf("InstallBundled 1 falló: %v", err)
	}
	if len(res1.Installed) != 3 || len(res1.AlreadyPresent) != 1 {
		t.Fatalf("resultado 1 inesperado: %+v", res1)
	}

	res2, err := adapter.InstallBundled(context.Background())
	if err != nil {
		t.Fatalf("InstallBundled 2 falló: %v", err)
	}
	if len(res2.Installed) != 0 || len(res2.AlreadyPresent) != 4 {
		t.Fatalf("segunda instalación no fue idempotente: %+v", res2)
	}

	if found := adapter.DetectInstalled(); len(found) < 4 {
		t.Fatalf("DetectInstalled encontró menos de 4 fuentes: %v", found)
	}

	removed := adapter.Uninstall(context.Background(), res1.Dir, res1.Installed)
	if len(removed) != 3 {
		t.Fatalf("Uninstall retiró %d fuentes, want 3", len(removed))
	}
	raw, err := os.ReadFile(preExisting)
	if err != nil || string(raw) != "custom-user-font" {
		t.Fatalf("Uninstall alteró fuente preexistente: %q err=%v", string(raw), err)
	}
}
