package config

import (
	"path/filepath"
	"testing"
)

func TestConfirmBoxConfigDefaultsPersistAndEnv(t *testing.T) {
	cfg := Default()
	if !cfg.ConfirmBox {
		t.Fatal("ConfirmBox debe estar activo por defecto")
	}
	if cfg.ConfirmHotkey != "ctrl+o" {
		t.Fatalf("ConfirmHotkey defecto=%q want ctrl+o", cfg.ConfirmHotkey)
	}
	if !cfg.AutoHCDClarify {
		t.Fatal("AutoHCDClarify debe estar activo por defecto")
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
