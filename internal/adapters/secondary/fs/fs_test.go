package fs_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fs"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

func TestConfigRepoLoadSaveAndCorruptJSON(t *testing.T) {
	ctx := context.Background()
	repo := fs.NewConfigRepo()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// Ausente devuelve Default sin error.
	cfg, err := repo.Load(ctx, path)
	if err != nil || cfg.Palette != "gomemory" {
		t.Fatalf("Load ausente inesperado: cfg=%+v err=%v", cfg, err)
	}

	cfg.ConfirmHotkey = "CTRL+G"
	cfg.AutoHCDClarify = false
	if err := repo.Save(ctx, path, cfg); err != nil {
		t.Fatalf("Save error: %v", err)
	}
	loaded, err := repo.Load(ctx, path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if loaded.ConfirmHotkey != "ctrl+g" || loaded.AutoHCDClarify {
		t.Fatalf("loaded inesperado: %+v", loaded)
	}

	// JSON corrupto devuelve error explícito.
	if err := os.WriteFile(path, []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Load(ctx, path); err == nil {
		t.Fatal("esperaba error al leer JSON corrupto")
	}

	// Contexto cancelado falla rápido (B5).
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := repo.Load(cctx, path); err == nil {
		t.Fatal("esperaba error con contexto cancelado")
	}
}

func TestTurnRepoAndExtrasCacheAtomicConcurrencyB3B4(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	env := sys.NewOSEnv(func(k string) string {
		if k == "AGY_GOMEMORY_FLOW_DIR" {
			return filepath.Join(tmp, "flow")
		}
		return ""
	})
	paths := sys.NewOSPathResolver(env)
	turnRepo := fs.NewTurnRepo(paths)

	turnFile := paths.FlowFilePath("conv-atomic")
	now := time.Now()
	turn := &flow.Turn{ID: "conv-atomic", Cwd: "/repo", UpdatedAt: now.UnixMilli(), State: "thinking"}
	if err := turnRepo.Write(ctx, turnFile, turn); err != nil {
		t.Fatalf("Write turn: %v", err)
	}
	got := turnRepo.LoadRecent(ctx, "conv-atomic", "/repo", now.UnixMilli())
	if got == nil || got.ID != "conv-atomic" {
		t.Fatalf("LoadRecent por id: %+v", got)
	}
	gotByCwd := turnRepo.LoadRecent(ctx, "", "/repo", now.UnixMilli())
	if gotByCwd == nil || gotByCwd.ID != "conv-atomic" {
		t.Fatalf("LoadRecent por cwd: %+v", gotByCwd)
	}
	// Prune con fecha futura elimina el archivo.
	turnRepo.Prune(ctx, paths.FlowDir(), now.Add(48*time.Hour))
	if turnRepo.Read(ctx, turnFile) != nil {
		t.Fatal("Prune debía eliminar turno antiguo")
	}

	// Escrituras concurrentes en ExtrasCache deben ser atómicas (sin corrupción JSON).
	cache := fs.NewExtrasCache(paths)
	cwd := filepath.Join(tmp, "proj-concurrent")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = cache.Put(ctx, cwd, now.UnixMilli(), render.Extras{Branch: "main", Dirty: true})
		}()
	}
	wg.Wait()
	ext, ok := cache.Get(ctx, cwd, now.UnixMilli()+500)
	if !ok || ext.Branch != "main" || !ext.Dirty {
		t.Fatalf("ExtrasCache.Get falló: ok=%v ext=%+v", ok, ext)
	}
	cache.Invalidate(ctx, cwd)
	if _, ok := cache.Get(ctx, cwd, now.UnixMilli()+500); ok {
		t.Fatal("ExtrasCache.Invalidate no borró la caché")
	}
}

func TestInstallStorageFullOperations(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	env := sys.NewOSEnv(func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	})
	st := fs.NewInstallStorage(env)

	// ReadJSONObject / WriteJSONAtomic
	jsonFile := filepath.Join(tmp, "sub", "data.json")
	obj, _, err := st.ReadJSONObject(ctx, jsonFile)
	if err != nil || len(obj) != 0 {
		t.Fatalf("ReadJSONObject ausente: %v %v", obj, err)
	}
	if err := st.WriteJSONAtomic(ctx, jsonFile, map[string]any{"ok": true}); err != nil {
		t.Fatalf("WriteJSONAtomic: %v", err)
	}
	obj2, raw, err := st.ReadJSONObject(ctx, jsonFile)
	if err != nil || obj2["ok"] != true || len(raw) == 0 {
		t.Fatalf("ReadJSONObject escrito: %v %v", obj2, err)
	}
	if !st.FileExists(ctx, jsonFile) {
		t.Fatal("FileExists debía ser true")
	}

	// Backup y RestoreBackup
	backup := filepath.Join(tmp, "backup.json")
	target := filepath.Join(tmp, "target.json")
	if err := st.WriteBackup(ctx, backup, raw); err != nil {
		t.Fatalf("WriteBackup: %v", err)
	}
	restored, err := st.RestoreBackup(ctx, backup, target)
	if err != nil || !restored || !st.FileExists(ctx, target) {
		t.Fatalf("RestoreBackup: restored=%v err=%v", restored, err)
	}

	// CopyBinaryAtomic + InstallBinLink + RemoveBinLink
	srcBin := filepath.Join(tmp, "src-bin")
	dstBin := filepath.Join(tmp, "dst-bin")
	if err := os.WriteFile(srcBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := st.CopyBinaryAtomic(ctx, srcBin, dstBin); err != nil {
		t.Fatalf("CopyBinaryAtomic: %v", err)
	}
	linkPath := filepath.Join(localBin, "agy-gomemory")
	created, err := st.InstallBinLink(ctx, dstBin, linkPath)
	if err != nil || created != linkPath {
		t.Fatalf("InstallBinLink: created=%q err=%v", created, err)
	}
	if !st.RemoveBinLink(ctx, linkPath, dstBin) {
		t.Fatal("RemoveBinLink debía retornar true")
	}

	// ResolveAgyBinary + InstallAgyShim + RestoreAgyShim
	fakeAgy := filepath.Join(localBin, "agy")
	if err := os.WriteFile(fakeAgy, []byte("#!/bin/sh\necho real\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if resolved := st.ResolveAgyBinary(); resolved != fakeAgy {
		t.Fatalf("ResolveAgyBinary=%q want %q", resolved, fakeAgy)
	}
	shim, err := st.InstallAgyShim(ctx, fakeAgy, dstBin)
	if err != nil || !st.IsShimFile(fakeAgy) {
		t.Fatalf("InstallAgyShim: shim=%+v err=%v", shim, err)
	}
	if _, err := st.InstallAgyShim(ctx, fakeAgy, dstBin); err != nil {
		t.Fatalf("InstallAgyShim idempotente falló: %v", err)
	}
	restoredShim, err := st.RestoreAgyShim(ctx, shim)
	if err != nil || !restoredShim || st.IsShimFile(fakeAgy) {
		t.Fatalf("RestoreAgyShim: restored=%v err=%v", restoredShim, err)
	}

	// Shell block upsert/present/remove
	rc := filepath.Join(home, ".zshrc")
	if err := st.UpsertShellBlock(ctx, rc, dstBin); err != nil {
		t.Fatalf("UpsertShellBlock: %v", err)
	}
	if !st.ShellBlockPresent(ctx, rc) {
		t.Fatal("ShellBlockPresent debía ser true")
	}
	removed, err := st.RemoveShellBlock(ctx, rc)
	if err != nil || !removed || st.ShellBlockPresent(ctx, rc) {
		t.Fatalf("RemoveShellBlock: removed=%v err=%v", removed, err)
	}
	if err := st.RemoveAll(ctx, filepath.Join(tmp, "sub")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
}
