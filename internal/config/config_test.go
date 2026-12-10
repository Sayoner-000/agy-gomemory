package config

import (
	"path/filepath"
	"testing"
)

func TestConfirmBoxConfigDefaultsPersistAndEnv(t *testing.T) {
	cfg := Default()
	if cfg.ConfirmBox {
		t.Fatal("ConfirmBox (atajo Ctrl+O) debe estar desactivado por defecto")
	}
	if cfg.ConfirmHotkey != "" {
		t.Fatalf("ConfirmHotkey defecto=%q want vacío", cfg.ConfirmHotkey)
	}
	if !cfg.AutoHCDClarify {
		t.Fatal("AutoHCDClarify (popup dinámico /socratica, /plan y HCD) debe estar activo por defecto")
	}

	path := filepath.Join(t.TempDir(), "config.json")
	cfg.ConfirmHotkey = "CTRL+G"
	cfg.AutoHCDClarify = false
	if err := SaveAtomic(path, cfg); err != nil {
		t.Fatalf("SaveAtomic error: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if loaded.ConfirmHotkey != "ctrl+g" {
		t.Fatalf("ConfirmHotkey normalizado=%q want ctrl+g", loaded.ConfirmHotkey)
	}
	if loaded.AutoHCDClarify {
		t.Fatal("AutoHCDClarify debía persistir como false")
	}

	loaded.ApplyEnv(func(k string) string {
		switch k {
		case "AGY_GOMEMORY_CONFIRM_BOX":
			return "0"
		case "AGY_GOMEMORY_CONFIRM_HOTKEY":
			return "ctrl+k"
		case "AGY_GOMEMORY_AUTO_HCD_CLARIFY":
			return "1"
		default:
			return ""
		}
	})
	if loaded.ConfirmBox {
		t.Fatal("ApplyEnv no desactivó ConfirmBox")
	}
	if loaded.ConfirmHotkey != "ctrl+k" {
		t.Fatalf("ApplyEnv ConfirmHotkey=%q want ctrl+k", loaded.ConfirmHotkey)
	}
	if !loaded.AutoHCDClarify {
		t.Fatal("ApplyEnv no activó AutoHCDClarify")
	}
}

func TestResolvePathsBinLink(t *testing.T) {
	home := t.TempDir()
	p := ResolvePaths(func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	})
	want := filepath.Join(home, ".local", "bin", filepath.Base(p.Binary))
	if p.BinLink != want {
		t.Fatalf("BinLink=%q want %q", p.BinLink, want)
	}

	customDir := filepath.Join(home, "custom-bin")
	p2 := ResolvePaths(func(k string) string {
		if k == "HOME" {
			return home
		}
		if k == "AGY_GOMEMORY_BIN_DIR" {
			return customDir
		}
		return ""
	})
	want2 := filepath.Join(customDir, filepath.Base(p2.Binary))
	if p2.BinLink != want2 {
		t.Fatalf("BinLink custom=%q want %q", p2.BinLink, want2)
	}
}
