package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
)

// InstallUseCase aplica la configuración de agy-gomemory de forma atómica e idempotente.
type InstallUseCase struct {
	env     ports.EnvPort
	clock   ports.ClockPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	storage ports.InstallStoragePort
	fonts   ports.FontsPort
	wizard  ports.WizardPort
}

// NewInstallUseCase construye InstallUseCase.
func NewInstallUseCase(
	env ports.EnvPort,
	clock ports.ClockPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	storage ports.InstallStoragePort,
	fonts ports.FontsPort,
	wizard ports.WizardPort,
) *InstallUseCase {
	return &InstallUseCase{
		env:     env,
		clock:   clock,
		paths:   paths,
		cfgRepo: cfgRepo,
		storage: storage,
		fonts:   fonts,
		wizard:  wizard,
	}
}

// ExecuteInteractive carga la configuración, ejecuta el wizard si corresponde y aplica Install.
func (u *InstallUseCase) ExecuteInteractive(
	ctx context.Context,
	yes bool,
	dryRun bool,
	mutate func(*config.Config) error,
	buildOpts func(config.Config) install.Options,
	stdin io.Reader,
	out io.Writer,
) error {
	p := u.paths.Resolve()
	cfg, err := u.cfgRepo.Load(ctx, p.Config)
	if err != nil {
		return err
	}
	if mutate != nil {
		if err := mutate(&cfg); err != nil {
			return err
		}
	}

	var opts install.Options
	useWizard := u.wizard != nil && u.wizard.IsInteractive(stdin, out) && !yes && !dryRun
	if useWizard {
		opts, err = u.wizard.Run(ctx, cfg, stdin, out)
		if err != nil {
			if errors.Is(err, ports.ErrWizardCancelled) {
				fmt.Fprintln(out, "Instalación cancelada. No se ha modificado ningún archivo.")
				return nil
			}
			return err
		}
	} else if buildOpts != nil {
		opts = buildOpts(cfg)
	} else {
		opts = install.DefaultOptions(cfg)
		opts.DryRun = dryRun
	}
	return u.Execute(ctx, opts, out)
}

// Execute aplica la instalación en settings.json, hooks.json, mcp_config.json, shim/shell y fuentes.
func (u *InstallUseCase) Execute(ctx context.Context, opts install.Options, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	p := u.paths.Resolve()
	settingsData, settingsRaw, err := u.storage.ReadJSONObject(ctx, p.Settings)
	if err != nil {
		return err
	}
	state := u.storage.ReadState(ctx, p.State)

	cfg := opts.Config
	cfg.Version = config.Version
	cfg.Normalize()
	if memBin, err := u.storage.LookPath("mem"); err == nil {
		cfg.MemPath = memBin
	}
	if cgBin, err := u.storage.LookPath("codegraph"); err == nil {
		cfg.CodegraphPath = cgBin
	}
	if gitBin, err := u.storage.LookPath("git"); err == nil {
		cfg.GitPath = gitBin
	}

	stackWithDefault := cfg.StackWithDefault
	if opts.StackSet {
		stackWithDefault = opts.Stack
		cfg.StackWithDefault = stackWithDefault
	} else if existingSL, ok := settingsData["statusLine"].(map[string]any); ok {
		if b, ok := existingSL["stack_with_default"].(bool); ok && b {
			stackWithDefault = true
			cfg.StackWithDefault = true
		}
	}

	statusLine := map[string]any{
		"type":    "command",
		"command": install.QuoteArg(p.Binary) + " statusline",
	}
	if stackWithDefault {
		statusLine["stack_with_default"] = true
	}

	applied := map[string]any{}
	if opts.ApplySettings {
		applied["statusLine"] = statusLine
		if !opts.NoScheme {
			if strings.TrimSpace(opts.Scheme) != "" {
				applied["colorScheme"] = strings.TrimSpace(opts.Scheme)
			} else if state != nil && state.Applied != nil && state.Applied["colorScheme"] != nil && install.SameJSON(settingsData["colorScheme"], state.Applied["colorScheme"]) {
				applied["colorScheme"] = state.Applied["colorScheme"]
			} else if _, exists := settingsData["colorScheme"]; !exists {
				applied["colorScheme"] = install.DefaultScheme
			}
		}
	}

	previous := map[string]install.PrevValue{}
	if state != nil && state.Previous != nil {
		for k, v := range state.Previous {
			previous[k] = v
		}
	}
	for k := range applied {
		if _, ok := previous[k]; ok {
			continue
		}
		v, exists := settingsData[k]
		previous[k] = install.PrevValue{Present: exists, Value: v}
	}

	var hooksData map[string]any
	if opts.ApplyHooks && cfg.Flow {
		hooksData, _, err = u.storage.ReadJSONObject(ctx, p.Hooks)
		if err != nil {
			return err
		}
	}

	var mcpData map[string]any
	var mcpToAdd []string
	if opts.ApplyMCPs && len(opts.SetupMCPs) > 0 {
		mcpData, _, err = u.storage.ReadJSONObject(ctx, p.MCPConfig)
		if err != nil {
			return err
		}
		servers, ok := mcpData["mcpServers"].(map[string]any)
		if !ok || servers == nil {
			servers = map[string]any{}
			mcpData["mcpServers"] = servers
		}
		managed := mcp.ManagedServers()
		for _, name := range opts.SetupMCPs {
			if _, ok := managed[name]; !ok {
				continue
			}
			if _, exists := servers[name]; !exists {
				mcpToAdd = append(mcpToAdd, name)
			}
		}
	}

	shellRC := u.paths.ResolveShellRC()
	needShell := cfg.HideEmail || cfg.ConfirmBox
	fmt.Fprintf(out, "settings: %s\n", p.Settings)
	for k, v := range applied {
		vj, _ := json.Marshal(v)
		fmt.Fprintf(out, "  %s → %s\n", k, string(vj))
	}
	fmt.Fprintf(out, "hooks:    %s (%v)\n", p.Hooks, opts.ApplyHooks && cfg.Flow)
	fmt.Fprintf(out, "mcps:     %s (añadir: %v)\n", p.MCPConfig, mcpToAdd)
	if shellRC != "" {
		fmt.Fprintf(out, "shell:    %s (wrapper PTY=%v · hide_email=%v · confirm_box=%v)\n", shellRC, opts.ApplyShell && needShell, cfg.HideEmail, cfg.ConfirmBox)
	}
	if opts.ApplyFonts {
		if fontDir := u.fonts.UserFontDir(); fontDir != "" {
			fmt.Fprintf(out, "fuentes:  %s (Nerd Fonts embebidas: FiraCode, JetBrainsMono, MesloLGS, Symbols)\n", fontDir)
		}
	}
	fmt.Fprintf(out, "perfil:   paleta=%s · estilo=%s · preset=%s · layout=%s\n", cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)

	if opts.DryRun {
		fmt.Fprintln(out, "\n--dry-run: no se ha escrito nada.")
		return nil
	}

	if err := u.storage.MkdirAll(ctx, p.InstallDir); err != nil {
		return fmt.Errorf("crear directorio de instalación: %w", err)
	}
	if state == nil && settingsRaw != nil {
		if err := u.storage.WriteBackup(ctx, p.Backup, settingsRaw); err != nil {
			return fmt.Errorf("guardar backup de settings: %w", err)
		}
	}

	srcBin := opts.SourceBinary
	if srcBin == "" {
		srcBin, err = u.storage.ExecutablePath()
		if err != nil {
			return fmt.Errorf("resolver binario actual: %w", err)
		}
	}
	if err := u.storage.CopyBinaryAtomic(ctx, srcBin, p.Binary); err != nil {
		return err
	}
	linkPath := ""
	if state != nil {
		linkPath = state.LinkPath
	}
	if createdLink, linkErr := u.storage.InstallBinLink(ctx, p.Binary, p.BinLink); linkErr == nil && createdLink != "" {
		linkPath = createdLink
	}
	if err := u.cfgRepo.Save(ctx, p.Config, cfg); err != nil {
		return err
	}

	var hooksState *install.HooksState
	if state != nil {
		hooksState = state.Hooks
	}
	if opts.ApplyHooks {
		if cfg.Flow {
			group := install.HookGroup(p.Binary)
			prev := install.PrevValue{}
			if hooksState != nil {
				prev = hooksState.Previous
			} else {
				v, exists := hooksData[install.HookKey]
				prev = install.PrevValue{Present: exists, Value: v}
			}
			hooksData[install.HookKey] = group
			if err := u.storage.WriteJSONAtomic(ctx, p.Hooks, hooksData); err != nil {
				return err
			}
			hooksState = &install.HooksState{Path: p.Hooks, Applied: group, Previous: prev}
		} else if hooksState != nil {
			restoreHooks(ctx, u.storage, hooksState, false, out)
			hooksState = nil
		}
	}

	var mcpState *install.MCPState
	if state != nil {
		mcpState = state.MCP
	}
	if opts.ApplyMCPs && len(mcpToAdd) > 0 {
		servers := mcpData["mcpServers"].(map[string]any)
		managed := mcp.ManagedServers()
		for _, name := range mcpToAdd {
			def := managed[name]
			servers[name] = map[string]any{
				"command": def.Command,
				"args":    def.Args,
			}
		}
		if err := u.storage.WriteJSONAtomic(ctx, p.MCPConfig, mcpData); err != nil {
			return err
		}
		addedSet := map[string]bool{}
		if mcpState != nil {
			for _, s := range mcpState.Added {
				addedSet[s] = true
			}
		}
		for _, s := range mcpToAdd {
			addedSet[s] = true
		}
		var allAdded []string
		for s := range addedSet {
			allAdded = append(allAdded, s)
		}
		mcpState = &install.MCPState{Path: p.MCPConfig, Added: allAdded}
	}

	if opts.ApplySettings && len(applied) > 0 {
		for k, v := range applied {
			settingsData[k] = v
		}
		if err := u.storage.WriteJSONAtomic(ctx, p.Settings, settingsData); err != nil {
			return err
		}
	}

	var shellState *install.ShellState
	var shimState *install.ShimState
	if state != nil {
		shellState = state.Shell
		shimState = state.Shim
	}
	cleanLegacyShellBlocks := func() {
		var rcs []string
		seen := map[string]bool{}
		addRC := func(rc string) {
			if rc != "" && !seen[rc] {
				seen[rc] = true
				rcs = append(rcs, rc)
			}
		}
		if shellState != nil {
			addRC(shellState.Path)
			for _, extra := range shellState.ExtraPaths {
				addRC(extra)
			}
		}
		addRC(shellRC)
		if strings.TrimSpace(u.env.Getenv("AGY_GOMEMORY_SHELL_RC")) == "" {
			if home := strings.TrimSpace(u.env.Getenv("HOME")); home != "" {
				addRC(filepath.Join(home, ".zshrc"))
				addRC(filepath.Join(home, ".bashrc"))
			}
		}
		for _, rc := range rcs {
			_, _ = u.storage.RemoveShellBlock(ctx, rc)
		}
		shellState = nil
	}

	if opts.ApplyShell {
		if needShell {
			shimInstalled := false
			if agyBin := u.storage.ResolveAgyBinary(); agyBin != "" {
				if ss, err := u.storage.InstallAgyShim(ctx, agyBin, p.Binary); err == nil && ss != nil {
					shimState = ss
					shimInstalled = true
					cleanLegacyShellBlocks()
				}
			}
			if !shimInstalled && shellRC != "" {
				if err := u.storage.UpsertShellBlock(ctx, shellRC, p.Binary); err != nil {
					return err
				}
				var extraRCs []string
				if strings.TrimSpace(u.env.Getenv("AGY_GOMEMORY_SHELL_RC")) == "" {
					if home := strings.TrimSpace(u.env.Getenv("HOME")); home != "" {
						for _, cand := range []string{filepath.Join(home, ".zshrc"), filepath.Join(home, ".bashrc")} {
							if cand == shellRC {
								continue
							}
							if u.storage.FileExists(ctx, cand) {
								if err := u.storage.UpsertShellBlock(ctx, cand, p.Binary); err == nil {
									extraRCs = append(extraRCs, cand)
								}
							}
						}
					}
				}
				shellState = &install.ShellState{Path: shellRC, ExtraPaths: extraRCs}
			}
		} else {
			if restored, err := u.storage.RestoreAgyShim(ctx, shimState); err == nil && restored {
				fmt.Fprintf(out, "✓ %s: binario original agy restaurado\n", shimState.Path)
			}
			shimState = nil
			if shellState != nil {
				for _, rc := range append([]string{shellState.Path}, shellState.ExtraPaths...) {
					if removed, err := u.storage.RemoveShellBlock(ctx, rc); err == nil && removed {
						fmt.Fprintf(out, "✓ %s: bloque agy-gomemory retirado\n", rc)
					}
				}
				shellState = nil
			}
		}
	}

	var fontsState *install.FontsState
	if state != nil {
		fontsState = state.Fonts
	}
	var fontRes fonts.InstallResult
	if opts.ApplyFonts {
		if fontDir := u.fonts.UserFontDir(); fontDir != "" {
			var fErr error
			fontRes, fErr = u.fonts.InstallBundled(ctx)
			if fErr != nil {
				fmt.Fprintf(out, "· fuentes: aviso al instalar Nerd Fonts (%v)\n", fErr)
			} else {
				seen := map[string]bool{}
				var all []string
				if fontsState != nil && fontsState.Dir == fontRes.Dir {
					for _, name := range fontsState.Installed {
						if !seen[name] {
							seen[name] = true
							all = append(all, name)
						}
					}
				}
				for _, name := range fontRes.Installed {
					if !seen[name] {
						seen[name] = true
						all = append(all, name)
					}
				}
				fontsState = &install.FontsState{Dir: fontRes.Dir, Installed: all}
			}
		}
	}

	nowISO := u.clock.Now().UTC().Format(time.RFC3339)
	installedAt := nowISO
	if state != nil && state.InstalledAt != "" {
		installedAt = state.InstalledAt
	}
	mergedApplied := map[string]any{}
	if state != nil && state.Applied != nil {
		for k, v := range state.Applied {
			mergedApplied[k] = v
		}
	}
	for k, v := range applied {
		mergedApplied[k] = v
	}

	if err := u.storage.WriteJSONAtomic(ctx, p.State, install.State{
		Version:      config.Version,
		InstalledAt:  installedAt,
		UpdatedAt:    nowISO,
		SettingsPath: p.Settings,
		Applied:      mergedApplied,
		Previous:     previous,
		Hooks:        hooksState,
		MCP:          mcpState,
		Shell:        shellState,
		Shim:         shimState,
		LinkPath:     linkPath,
		Fonts:        fontsState,
	}); err != nil {
		return err
	}

	fmt.Fprintf(out, "\n✓ Instalado en %s\n", p.InstallDir)
	if linkPath != "" {
		fmt.Fprintf(out, "  · Comando global enlazado en %s (usa `agy-gomemory update` para actualizar).\n", linkPath)
	}
	if cfg.MemPath == "" {
		fmt.Fprintln(out, "  · mem no está en el PATH (instálalo para activar gomemory MCP y HCD).")
	}
	if cfg.CodegraphPath == "" {
		fmt.Fprintln(out, "  · codegraph no está en el PATH (instálalo para activar el grafo de código).")
	}
	if shimState != nil {
		fmt.Fprintf(out, "  · Enmascaramiento PTY automático activo en %s (hide_email=%v · popup_dinamico=%v; sin recargar shell).\n",
			shimState.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else if shellState != nil {
		fmt.Fprintf(out, "  · Wrapper PTY configurado en %s (hide_email=%v · popup_dinamico=%v [/socratica, /plan, HCD]; ejecuta `source %s` o abre otra terminal).\n",
			shellState.Path, cfg.HideEmail, cfg.AutoHCDClarify, shellState.Path)
	}
	if fontRes.Dir != "" {
		fmt.Fprintf(out, "  · Nerd Fonts en %s (%d instaladas, %d ya presentes: FiraCode, JetBrainsMono, MesloLGS, Symbols).\n",
			fontRes.Dir, len(fontRes.Installed), len(fontRes.AlreadyPresent))
	}
	fmt.Fprintln(out, "  Reinicia agy para verlo. Para deshacerlo: agy-gomemory uninstall")
	return nil
}

// UninstallUseCase revierte los cambios de agy-gomemory y elimina su directorio.
type UninstallUseCase struct {
	paths   ports.PathResolverPort
	storage ports.InstallStoragePort
	fonts   ports.FontsPort
}

// NewUninstallUseCase construye UninstallUseCase.
func NewUninstallUseCase(paths ports.PathResolverPort, storage ports.InstallStoragePort, fonts ports.FontsPort) *UninstallUseCase {
	return &UninstallUseCase{paths: paths, storage: storage, fonts: fonts}
}

// Execute ejecuta la desinstalación respetando el contexto.
func (u *UninstallUseCase) Execute(ctx context.Context, opts install.UninstallOptions, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	p := u.paths.Resolve()
	state := u.storage.ReadState(ctx, p.State)
	if state == nil {
		fmt.Fprintln(out, "agy-gomemory no está instalado (no hay estado que deshacer).")
		return nil
	}

	if opts.Full {
		restored, err := u.storage.RestoreBackup(ctx, p.Backup, p.Settings)
		if err != nil {
			return err
		}
		if restored {
			fmt.Fprintf(out, "✓ settings.json restaurado íntegro desde %s\n", p.Backup)
		} else {
			fmt.Fprintln(out, "✓ settings.json no existía antes de instalar: eliminado.")
		}
	} else {
		data, _, err := u.storage.ReadJSONObject(ctx, p.Settings)
		if err != nil {
			return err
		}
		changed := false
		for k, v := range state.Applied {
			if !install.SameJSON(data[k], v) && !opts.Force {
				fmt.Fprintf(out, "· %s: lo cambiaste después de instalar; se deja como está (usa --force).\n", k)
				continue
			}
			prev := state.Previous[k]
			if prev.Present {
				data[k] = prev.Value
			} else {
				delete(data, k)
			}
			changed = true
			fmt.Fprintf(out, "✓ %s restaurado\n", k)
		}
		if changed {
			if err := u.storage.WriteJSONAtomic(ctx, p.Settings, data); err != nil {
				return err
			}
		}
	}

	restoreHooks(ctx, u.storage, state.Hooks, opts.Force, out)
	restoreMCPs(ctx, u.storage, state.MCP, out)

	if state.Shim != nil {
		if restored, err := u.storage.RestoreAgyShim(ctx, state.Shim); err != nil {
			fmt.Fprintf(out, "· shim %s: %v\n", state.Shim.Path, err)
		} else if restored {
			fmt.Fprintf(out, "✓ %s: binario original agy restaurado\n", state.Shim.Path)
		}
	}
	if state.LinkPath != "" {
		if u.storage.RemoveBinLink(ctx, state.LinkPath, p.Binary) {
			fmt.Fprintf(out, "✓ %s: enlace global retirado\n", state.LinkPath)
		}
	}
	if state.Shell != nil {
		for _, rc := range append([]string{state.Shell.Path}, state.Shell.ExtraPaths...) {
			if removed, err := u.storage.RemoveShellBlock(ctx, rc); err != nil {
				fmt.Fprintf(out, "· %s: %v\n", rc, err)
			} else if removed {
				fmt.Fprintf(out, "✓ %s: bloque agy-gomemory hide-email retirado\n", rc)
			}
		}
	}
	if state.Fonts != nil && len(state.Fonts.Installed) > 0 {
		if removed := u.fonts.Uninstall(ctx, state.Fonts.Dir, state.Fonts.Installed); len(removed) > 0 {
			fmt.Fprintf(out, "✓ fuentes: retiradas %d Nerd Fonts instaladas por agy-gomemory\n", len(removed))
		}
	}

	_ = u.storage.RemoveAll(ctx, p.InstallDir)
	_ = u.storage.RemoveAll(ctx, filepath.Join(u.paths.TempDir(), "agy-gomemory"))
	fmt.Fprintf(out, "✓ Eliminado %s. Reinicia agy.\n", p.InstallDir)
	return nil
}

// StatusUseCase imprime el estado actual de instalación.
type StatusUseCase struct {
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	storage ports.InstallStoragePort
	fonts   ports.FontsPort
}

// NewStatusUseCase construye StatusUseCase.
func NewStatusUseCase(
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	storage ports.InstallStoragePort,
	fonts ports.FontsPort,
) *StatusUseCase {
	return &StatusUseCase{
		paths:   paths,
		cfgRepo: cfgRepo,
		storage: storage,
		fonts:   fonts,
	}
}

// Execute imprime el resumen de estado en out.
func (u *StatusUseCase) Execute(ctx context.Context, out io.Writer) {
	p := u.paths.Resolve()
	state := u.storage.ReadState(ctx, p.State)
	fmt.Fprintf(out, "settings: %s\n", p.Settings)
	if state == nil {
		fmt.Fprintln(out, "estado:   no instalado")
		return
	}
	data, _, err := u.storage.ReadJSONObject(ctx, p.Settings)
	if err != nil {
		fmt.Fprintf(out, "aviso:    %v\n", err)
	}
	cfg, _ := u.cfgRepo.Load(ctx, p.Config)
	fmt.Fprintf(out, "estado:   instalado (v%s, %s)\n", state.Version, state.InstalledAt)
	binMark := "✓"
	if !u.storage.FileExists(ctx, p.Binary) {
		binMark = "✗ falta (reinstala)"
	}
	fmt.Fprintf(out, "binario:  %s %s\n", p.Binary, binMark)
	if state.LinkPath != "" {
		linkMark := "✓"
		if !u.storage.FileExists(ctx, state.LinkPath) {
			linkMark = "✗ falta"
		}
		fmt.Fprintf(out, "cli PATH: %s %s\n", state.LinkPath, linkMark)
	}
	for k, v := range state.Applied {
		if install.SameJSON(data[k], v) {
			fmt.Fprintf(out, "%s: ✓ aplicado\n", k)
		} else {
			fmt.Fprintf(out, "%s: ✗ cambiado\n", k)
		}
	}
	if state.Hooks != nil {
		hData, _, _ := u.storage.ReadJSONObject(ctx, state.Hooks.Path)
		mark := "✗"
		if install.SameJSON(hData[install.HookKey], state.Hooks.Applied) {
			mark = "✓"
		}
		fmt.Fprintf(out, "flujo:    %s hook %s · %d pasos · loopBreaker=%v\n", mark, install.HookKey, cfg.FlowSteps, cfg.LoopBreaker)
	} else {
		fmt.Fprintln(out, "flujo:    desactivado")
	}
	if state.Shim != nil {
		mark := "✗"
		if u.storage.IsShimFile(state.Shim.Path) {
			mark = "✓"
		}
		fmt.Fprintf(out, "pty:      %s shim automático (%s) · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			mark, state.Shim.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else if state.Shell != nil {
		mark := "✗"
		if u.storage.ShellBlockPresent(ctx, state.Shell.Path) {
			mark = "✓"
		}
		fmt.Fprintf(out, "pty:      %s wrapper (%s) · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			mark, state.Shell.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else {
		fmt.Fprintf(out, "pty:      sin wrapper · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			cfg.HideEmail, cfg.AutoHCDClarify)
	}
	fmt.Fprintf(out, "tema:     paleta=%s · estilo=%s · preset=%s · layout=%s\n", cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)
	if installedFonts := u.fonts.DetectInstalled(); len(installedFonts) > 0 {
		fmt.Fprintf(out, "fuentes:  ✓ %d Nerd Fonts detectadas (FiraCode/JetBrainsMono/MesloLGS/Symbols)\n", len(installedFonts))
	} else {
		fmt.Fprintln(out, "fuentes:  ○ sin Nerd Fonts (ejecuta `agy-gomemory fonts` para instalar las 4 embebidas)")
	}
}

func restoreHooks(ctx context.Context, storage ports.InstallStoragePort, hs *install.HooksState, force bool, out io.Writer) {
	if hs == nil {
		return
	}
	data, _, err := storage.ReadJSONObject(ctx, hs.Path)
	if err != nil {
		fmt.Fprintf(out, "· hooks.json: %v\n", err)
		return
	}
	if !install.SameJSON(data[install.HookKey], hs.Applied) && !force {
		if _, ok := data[install.HookKey]; ok {
			fmt.Fprintf(out, "· %s: lo cambiaste después de instalar; se deja como está (--force).\n", install.HookKey)
		}
		return
	}
	if hs.Previous.Present {
		data[install.HookKey] = hs.Previous.Value
	} else {
		delete(data, install.HookKey)
	}
	if err := storage.WriteJSONAtomic(ctx, hs.Path, data); err != nil {
		fmt.Fprintf(out, "· hooks.json: %v\n", err)
		return
	}
	fmt.Fprintf(out, "✓ hooks.json: grupo %s retirado\n", install.HookKey)
}

func restoreMCPs(ctx context.Context, storage ports.InstallStoragePort, ms *install.MCPState, out io.Writer) {
	if ms == nil || len(ms.Added) == 0 {
		return
	}
	data, _, err := storage.ReadJSONObject(ctx, ms.Path)
	if err != nil {
		fmt.Fprintf(out, "· mcp_config.json: %v\n", err)
		return
	}
	servers, ok := data["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		return
	}
	removed := 0
	for _, name := range ms.Added {
		if _, exists := servers[name]; exists {
			delete(servers, name)
			removed++
		}
	}
	if removed > 0 {
		if err := storage.WriteJSONAtomic(ctx, ms.Path, data); err != nil {
			fmt.Fprintf(out, "· mcp_config.json: %v\n", err)
			return
		}
		fmt.Fprintf(out, "✓ mcp_config.json: retirados %d servidores añadidos por agy-gomemory\n", removed)
	}
}
