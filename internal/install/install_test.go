package install

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
)

func TestInstallAndUninstallPreservesUserKeysAndMCPs(t *testing.T) {
	tmp := t.TempDir()
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(agyHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgHome, 0o755); err != nil {
		t.Fatal(err)
	}
	// settings.json inicial con stack_with_default y clave propia del usuario.
	if err := os.WriteFile(filepath.Join(agyHome, "settings.json"), []byte(`{
  "model": "Gemini 4",
  "statusLine": {"type": "command", "command": "old", "stack_with_default": true}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// mcp_config.json inicial con context7 del usuario.
	if err := os.WriteFile(filepath.Join(cfgHome, "mcp_config.json"), []byte(`{
  "mcpServers": {
    "context7": {"serverUrl": "https://mcp.context7.com/mcp"}
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		switch k {
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	}

	opts := DefaultOptions(config.Default())
	opts.SourceBinary = fakeBin
	var out bytes.Buffer
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("Install falló: %v", err)
	}

	// Verificar que stack_with_default se preservó y gomemory+codegraph se añadieron junto a context7.
	rawSet, _ := os.ReadFile(filepath.Join(agyHome, "settings.json"))
	var setObj map[string]any
	_ = json.Unmarshal(rawSet, &setObj)
	sl := setObj["statusLine"].(map[string]any)
	if sl["stack_with_default"] != true {
		t.Fatalf("stack_with_default no fue preservado: %v", sl)
	}

	rawMCP, _ := os.ReadFile(filepath.Join(cfgHome, "mcp_config.json"))
	var mcpObj map[string]any
	_ = json.Unmarshal(rawMCP, &mcpObj)
	servers := mcpObj["mcpServers"].(map[string]any)
	for _, k := range []string{"context7", "gomemory", "codegraph"} {
		if _, ok := servers[k]; !ok {
			t.Fatalf("falta servidor %s en mcp_config.json: %v", k, servers)
		}
	}

	// Uninstall debe quitar gomemory y codegraph (añadidos por agy-gomemory), pero conservar context7.
	out.Reset()
	if err := Uninstall(context.Background(), UninstallOptions{}, env, &out); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	rawMCP2, _ := os.ReadFile(filepath.Join(cfgHome, "mcp_config.json"))
	var mcpObj2 map[string]any
	_ = json.Unmarshal(rawMCP2, &mcpObj2)
	servers2 := mcpObj2["mcpServers"].(map[string]any)
	if _, ok := servers2["context7"]; !ok {
		t.Fatal("Uninstall borró context7 del usuario")
	}
	if _, ok := servers2["gomemory"]; ok {
		t.Fatal("Uninstall no retiró gomemory")
	}
	if _, ok := servers2["codegraph"]; ok {
		t.Fatal("Uninstall no retiró codegraph")
	}
}

func TestInstallAndUninstallShellHideEmailBlock(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bashrc := filepath.Join(homeDir, ".bashrc")
	initialRC := "# user config\nexport FOO=bar\n"
	if err := os.WriteFile(bashrc, []byte(initialRC), 0o644); err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		switch k {
		case "HOME":
			return homeDir
		case "SHELL":
			return "/bin/bash"
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	}

	opts := DefaultOptions(config.Default())
	opts.SourceBinary = fakeBin
	var out bytes.Buffer
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("Install falló: %v", err)
	}

	// Reinstalar debe ser idempotente (no duplicar el bloque).
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("segundo Install falló: %v", err)
	}
	rawRC, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	rcStr := string(rawRC)
	if !bytes.Contains(rawRC, []byte("export FOO=bar")) {
		t.Fatalf("Install alteró contenido previo de .bashrc: %q", rcStr)
	}
	if bytes.Count(rawRC, []byte(ShellBlockStart)) != 1 {
		t.Fatalf("bloque duplicado o ausente en .bashrc: %q", rcStr)
	}

	// Uninstall debe restaurar .bashrc exactamente al contenido original del usuario.
	if err := Uninstall(context.Background(), UninstallOptions{}, env, &out); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	rawRC2, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawRC2) != initialRC {
		t.Fatalf("Uninstall no dejó .bashrc limpio:\ngot:  %q\nwant: %q", string(rawRC2), initialRC)
	}
}

func TestInstallAndUninstallShellConfirmBox(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bashrc := filepath.Join(homeDir, ".bashrc")
	initialRC := "# keep me\n"
	if err := os.WriteFile(bashrc, []byte(initialRC), 0o644); err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		switch k {
		case "HOME":
			return homeDir
		case "SHELL":
			return "/bin/bash"
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	}

	// Incluso con hide_email=false, confirm_box=true debe instalar el wrapper de shell.
	cfg := config.Default()
	cfg.HideEmail = false
	cfg.ConfirmBox = true
	cfg.ConfirmHotkey = "ctrl+g"
	cfg.AutoHCDClarify = true

	opts := DefaultOptions(cfg)
	opts.SourceBinary = fakeBin
	var out bytes.Buffer
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("Install falló: %v", err)
	}

	rawRC, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rawRC, []byte(ShellBlockStart)) {
		t.Fatalf("wrapper de shell no instalado con confirm_box=true y hide_email=false: %q", string(rawRC))
	}

	if err := Uninstall(context.Background(), UninstallOptions{}, env, &out); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	rawRC2, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawRC2) != initialRC {
		t.Fatalf("Uninstall no restauró .bashrc:\ngot:  %q\nwant: %q", string(rawRC2), initialRC)
	}
}

func TestShimAndBinLinkInstallIdempotentAndUninstall(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	localBin := filepath.Join(homeDir, ".local", "bin")
	agyHome := filepath.Join(tmp, "agy")
	cfgHome := filepath.Join(tmp, "cfg")
	fakeBin := filepath.Join(tmp, "fake-bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeAgy := filepath.Join(localBin, "agy")
	origAgyContent := "#!/bin/sh\necho real-agy-v1\n"
	if err := os.WriteFile(fakeAgy, []byte(origAgyContent), 0o755); err != nil {
		t.Fatal(err)
	}
	// Simular bloque viejo en .zshrc que debe limpiarse al activar el shim.
	zshrc := filepath.Join(homeDir, ".zshrc")
	legacyRC := "# user\n\n" + ShellBlockStart + "\nagy() {\n  old\n}\n" + ShellBlockEnd + "\n"
	if err := os.WriteFile(zshrc, []byte(legacyRC), 0o644); err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		switch k {
		case "HOME":
			return homeDir
		case "SHELL":
			return "/bin/zsh"
		case "AGY_HOME":
			return agyHome
		case "AGY_CONFIG_HOME":
			return cfgHome
		default:
			return ""
		}
	}

	opts := DefaultOptions(config.Default())
	opts.SourceBinary = fakeBin
	opts.ApplyFonts = false
	var out bytes.Buffer
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("Install falló: %v", err)
	}

	// 1. Verificar shim instalado y binario real movido a .agy-real.
	if !IsShimFile(fakeAgy) {
		t.Fatalf("se esperaba shim en %s", fakeAgy)
	}
	realAgy := filepath.Join(localBin, ShimRealName)
	gotReal, err := os.ReadFile(realAgy)
	if err != nil || string(gotReal) != origAgyContent {
		t.Fatalf("real agy inesperado: %q err=%v", string(gotReal), err)
	}

	// 2. Verificar que el bloque viejo de .zshrc fue retirado.
	gotZshrc, _ := os.ReadFile(zshrc)
	if bytes.Contains(gotZshrc, []byte(ShellBlockStart)) {
		t.Fatalf("bloque legacy de .zshrc debía limpiarse al instalar shim: %q", string(gotZshrc))
	}

	// 3. Verificar enlace simbólico global ~/.local/bin/agy-gomemory.
	binLink := filepath.Join(localBin, "agy-gomemory")
	target, err := os.Readlink(binLink)
	if err != nil {
		t.Fatalf("symlink global no creado en %s: %v", binLink, err)
	}
	wantTarget := config.ResolvePaths(env).Binary
	if target != wantTarget {
		t.Fatalf("symlink apunta a %q want %q", target, wantTarget)
	}

	// 4. Reinstalar debe ser idempotente y NO sobrescribir .agy-real con el shim.
	if err := Install(context.Background(), opts, env, &out); err != nil {
		t.Fatalf("segundo Install falló: %v", err)
	}
	gotReal2, _ := os.ReadFile(realAgy)
	if string(gotReal2) != origAgyContent {
		t.Fatalf("reinstalación corrompió .agy-real: %q", string(gotReal2))
	}

	// 5. Uninstall debe restaurar .agy-real -> agy y retirar el symlink global.
	if err := Uninstall(context.Background(), UninstallOptions{}, env, &out); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	gotRestored, err := os.ReadFile(fakeAgy)
	if err != nil || string(gotRestored) != origAgyContent {
		t.Fatalf("Uninstall no restauró agy original: %q err=%v", string(gotRestored), err)
	}
	if _, err := os.Stat(realAgy); !os.IsNotExist(err) {
		t.Fatalf(".agy-real debía desaparecer tras Uninstall")
	}
	if _, err := os.Lstat(binLink); !os.IsNotExist(err) {
		t.Fatalf("symlink %s debía desaparecer tras Uninstall", binLink)
	}
}
