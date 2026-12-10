package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/install"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/render"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
	"github.com/Sayoner-000/agy-gomemory/internal/update"
	"github.com/Sayoner-000/agy-gomemory/internal/wizard"
)

const helpText = `agy-gomemory %s · barra de estado, hooks y MCPs para Antigravity CLI (binario único en Go)

Uso: agy-gomemory <comando> [opciones]

Comandos
  install      Instala agy-gomemory (en terminal abre la guía interactiva estilo skills.sh)
                 -y, --yes               sin wizard interactivo (aplica defaults o flags)
                 --palette <nombre>      gomemory (defecto), claude, tokyo, nord, catppuccin,
                                         rosepine, dracula, obsidian, emerald
                 --style <estilo>        surface (defecto), capsule, powerline, clean
                 --preset <preset>       cockpit (defecto), focus, studio
                 --layout <modo>         columns (defecto), stack
                 --bar-mode <modo>       context (defecto), quota, both
                 --scheme <nombre>       colorScheme de agy (defecto "tokyo night")
                 --no-scheme             no modifica colorScheme
                 --stack | --no-stack    mostrar también la barra por defecto de agy
                 --no-panel | --panel    panel de cuota por grupo
                 --no-mcp   | --mcp      servidores MCP conectados
                 --no-mcp-setup          no modifica mcp_config.json
                 --no-flow  | --flow     árbol de pasos del turno en hooks.json
                 --steps <n>             pasos recientes visibles (0..8)
                 --hide-email | --no-hide-email  oculta el correo del encabezado de agy CLI (defecto: activo)
                 --hide-email-mask <txt> reemplazo para el correo (defecto: espacios)
                 --hide-emails <lista>   oculta solo estos correos (separados por comas)
                 --auto-hcd-clarify | --no-auto-hcd-clarify popup dinámico (ask_question) al invocar /socratica, /plan o HCD clarify
                 --fonts | --no-fonts    instala las 4 Nerd Fonts embebidas (FiraCode, JetBrainsMono, MesloLGS, Symbols)
                 --dry-run               muestra qué cambiaría sin escribir
  uninstall    Deshace solo lo instalado por agy-gomemory
                 --full                  restaura settings.json íntegro desde la copia
                 --force                 restaura aunque se hayan editado las claves
  update       Descarga e instala la última versión desde GitHub Releases (SHA-256 verificado)
                 --check                 solo comprueba si hay una versión más reciente
                 --force                 reinstala aunque coincida la versión actual
                 --version <vX.Y.Z>      instala una versión específica
                 --repo <owner/repo>     repositorio alternativo de GitHub
  status       Muestra el estado de instalación y perfil activo
  doctor       Verifica mem, codegraph, mcp_config.json, contraste WCAG, Nerd Fonts y huérfanos
                 --clean-stale           elimina directorios MCP huérfanos detectados
  fonts        Instala las 4 Nerd Fonts embebidas en el directorio de fuentes del usuario
  config       Personaliza paleta, estilo, preset o colores custom (#RRGGBB)
                 --show                  imprime config.json actual
                 --set-color <rol=#hex>  sobrescribe un token de color (repetible)
                 --reset-custom          limpia custom_theme
  preview      Dibuja la barra con datos de ejemplo
                 [--palette P] [--style S] [--preset R] [--layout L] [--width N] [--all-palettes]
  run          Ejecuta agy en un PTY ocultando el correo electrónico en el encabezado
                 --mask <texto>          reemplazo manteniendo el ancho (defecto: espacios)
                 --email <correo>        oculta solo este correo (repetible o separado por comas)
                 --bin <ruta>            binario de agy a ejecutar (defecto: agy)
                 [--] [args de agy...]   el resto de flags y argumentos se pasa directo a agy
  statusline   Lee JSON de agy por stdin e imprime la barra (invocado por agy)
  hook         Procesa un evento de hook de agy por stdin (invocado por agy)
  version      Muestra la versión del binario
  help         Esta ayuda
`

type parsedArgs struct {
	pos       []string
	flags     map[string]string
	bools     map[string]bool
	setColors []string
}

func parseArgs(args []string) parsedArgs {
	pa := parsedArgs{
		flags: map[string]string{},
		bools: map[string]bool{},
	}
	valueFlags := map[string]bool{
		"--palette":  true,
		"--style":    true,
		"--preset":   true,
		"--layout":   true,
		"--bar-mode": true,
		"--scheme":   true,
		"--steps":           true,
		"--width":           true,
		"--brand":           true,
		"--hide-email-mask": true,
		"--hide-emails":     true,
		"--confirm-hotkey":  true,
		"--version":         true,
		"--repo":            true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-y" {
			pa.bools["yes"] = true
			continue
		}
		if a == "--set-color" && i+1 < len(args) {
			pa.setColors = append(pa.setColors, args[i+1])
			i++
			continue
		}
		if valueFlags[a] && i+1 < len(args) {
			pa.flags[strings.TrimPrefix(a, "--")] = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--") {
			if eq := strings.IndexByte(a, '='); eq > 0 {
				k := strings.TrimPrefix(a[:eq], "--")
				v := a[eq+1:]
				if k == "set-color" {
					pa.setColors = append(pa.setColors, v)
				} else {
					pa.flags[k] = v
				}
			} else {
				pa.bools[strings.TrimPrefix(a, "--")] = true
			}
			continue
		}
		pa.pos = append(pa.pos, a)
	}
	return pa
}

func applyFlagsToConfig(cfg *config.Config, pa parsedArgs) error {
	if v, ok := pa.flags["preset"]; ok {
		cfg.ApplyPreset(config.Preset(strings.ToLower(v)))
	}
	if v, ok := pa.flags["palette"]; ok {
		if !theme.ValidPalette(v) {
			return fmt.Errorf("paleta desconocida %q", v)
		}
		cfg.Palette = strings.ToLower(v)
	}
	if v, ok := pa.flags["style"]; ok {
		if !theme.ValidStyle(v) {
			return fmt.Errorf("estilo desconocido %q (usa surface, capsule, powerline o clean)", v)
		}
		cfg.Style = theme.Style(strings.ToLower(v))
	}
	if v, ok := pa.flags["layout"]; ok {
		if v == string(config.LayoutStack) || v == string(config.LayoutColumns) {
			cfg.Layout = config.Layout(v)
		}
	}
	if v, ok := pa.flags["bar-mode"]; ok {
		if v == string(config.BarContext) || v == string(config.BarQuota) || v == string(config.BarBoth) {
			cfg.BarMode = config.BarMode(v)
		}
	}
	if v, ok := pa.flags["brand"]; ok && strings.TrimSpace(v) != "" {
		cfg.Brand = strings.TrimSpace(v)
	}
	if v, ok := pa.flags["steps"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FlowSteps = n
		}
	}
	if pa.bools["no-panel"] {
		cfg.Panel = false
	} else if pa.bools["panel"] {
		cfg.Panel = true
	}
	if pa.bools["no-mcp"] {
		cfg.MCP = false
	} else if pa.bools["mcp"] {
		cfg.MCP = true
	}
	if pa.bools["no-flow"] {
		cfg.Flow = false
	} else if pa.bools["flow"] {
		cfg.Flow = true
	}
	if pa.bools["stack"] {
		cfg.StackWithDefault = true
	} else if pa.bools["no-stack"] {
		cfg.StackWithDefault = false
	}
	if pa.bools["hide-email"] {
		cfg.HideEmail = true
	} else if pa.bools["no-hide-email"] {
		cfg.HideEmail = false
	}
	if v, ok := pa.flags["hide-email-mask"]; ok {
		cfg.HideEmailMask = v
	}
	if v, ok := pa.flags["hide-emails"]; ok {
		var list []string
		for _, e := range strings.Split(v, ",") {
			if e = strings.TrimSpace(e); e != "" {
				list = append(list, e)
			}
		}
		cfg.HideEmails = list
	}
	if pa.bools["confirm-box"] {
		cfg.ConfirmBox = true
	} else if pa.bools["no-confirm-box"] {
		cfg.ConfirmBox = false
	}
	if v, ok := pa.flags["confirm-hotkey"]; ok && strings.TrimSpace(v) != "" {
		cfg.ConfirmHotkey = strings.TrimSpace(v)
	}
	if pa.bools["auto-hcd-clarify"] {
		cfg.AutoHCDClarify = true
	} else if pa.bools["no-auto-hcd-clarify"] {
		cfg.AutoHCDClarify = false
	}
	if pa.bools["reset-custom"] {
		cfg.CustomTheme = nil
	}
	for _, pair := range pa.setColors {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || !theme.IsValidHex(v) {
			return fmt.Errorf("formato inválido en --set-color %q (usa rol=#RRGGBB)", pair)
		}
		if cfg.CustomTheme == nil {
			cfg.CustomTheme = map[string]string{}
		}
		cfg.CustomTheme[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	cfg.Normalize()
	return nil
}

func runStatusline(ctx context.Context) {
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	cfg.ApplyEnv(os.Getenv)
	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		pal, _ = theme.Resolve("gomemory", nil)
	}

	raw, _ := io.ReadAll(os.Stdin)
	var data render.InputData
	if len(strings.TrimSpace(string(raw))) > 0 {
		_ = json.Unmarshal(raw, &data)
	}

	cwd := data.Cwd
	if cwd == "" && data.Workspace != nil {
		cwd = data.Workspace.CurrentDir
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	convID := data.ConversationID
	if convID == "" {
		convID = data.ConversationIDCamel
	}
	if convID == "" {
		convID = data.SessionID
	}

	extras := render.GetExtras(ctx, cwd, data, cfg, os.Getenv)
	var turn *flow.Turn
	if cfg.Flow {
		turn = flow.Load(ctx, convID, cwd, time.Now().UnixMilli(), os.Getenv)
	}

	lines := render.ComposeLines(data, extras, turn, render.Options{
		Config:  cfg,
		Palette: pal,
		Color:   os.Getenv("NO_COLOR") == "",
		Now:     time.Now(),
	})
	fmt.Println(strings.Join(lines, "\n"))
}

func runHook(ctx context.Context) {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return
	}
	var ev flow.Event
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	id := ev.RootConversationID
	if id == "" {
		id = ev.ConversationID
	}
	if flow.SafeID(id) == "" {
		return
	}
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	now := time.Now()
	file := flow.FilePath(id, os.Getenv)
	prev := flow.ReadTurn(ctx, file)
	next := flow.ApplyEvent(prev, ev, now.UnixMilli(), cfg.LoopBreakerThreshold)

	var hookOut *flow.HookOutput
	if ev.HookEventName == "PreInvocation" && next != nil && cfg.AutoHCDClarify {
		var newKey string
		hookOut, newKey = flow.BuildPreInvocationDynamicPopup(ev.LastUserInput, ev.InvocationNum, next.LastClarifyKey)
		if hookOut == nil {
			cwd := ev.Cwd
			if cwd == "" && len(ev.WorkspacePaths) > 0 {
				cwd = ev.WorkspacePaths[0]
			}
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			st := flow.QueryHCDClarify(ctx, cwd, cfg.MemPath)
			hookOut, newKey = flow.BuildPreInvocationClarify(st, next.LastClarifyKey)
		}
		if newKey != next.LastClarifyKey {
			next.LastClarifyKey = newKey
		}
	}

	if next != nil {
		_ = flow.WriteTurnAtomic(ctx, file, next)
	}
	if ev.HookEventName == "PostToolUse" && ev.ToolCall != nil && ev.ToolCall.Name == "run_command" {
		if cmdLine, ok := ev.ToolCall.Args["CommandLine"].(string); ok && strings.Contains(cmdLine, "mem hcd") {
			cwd := ev.Cwd
			if cwd == "" && len(ev.WorkspacePaths) > 0 {
				cwd = ev.WorkspacePaths[0]
			}
			render.InvalidateExtrasCache(cwd)
		}
	}
	if ev.HookEventName == "Stop" {
		flow.Prune(ctx, flow.Dir(os.Getenv), now)
	}
	if hookOut != nil {
		if encoded, err := json.Marshal(hookOut); err == nil {
			fmt.Println(string(encoded))
		}
	}
}

func runInstall(ctx context.Context, pa parsedArgs) error {
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	if err := applyFlagsToConfig(&cfg, pa); err != nil {
		return err
	}

	useWizard := wizard.IsInteractive(os.Stdin, os.Stdout) && !pa.bools["yes"] && !pa.bools["dry-run"]
	var opts install.Options
	if useWizard {
		res, err := wizard.Run(ctx, cfg, os.Stdin, os.Stdout, os.Getenv)
		if err != nil {
			if errors.Is(err, wizard.ErrCancelled) {
				fmt.Fprintln(os.Stdout, "Instalación cancelada. No se ha modificado ningún archivo.")
				return nil
			}
			return err
		}
		opts = res.Options
	} else {
		opts = install.DefaultOptions(cfg)
		opts.Scheme = pa.flags["scheme"]
		opts.NoScheme = pa.bools["no-scheme"]
		opts.DryRun = pa.bools["dry-run"]
		if pa.bools["stack"] || pa.bools["no-stack"] {
			opts.StackSet = true
			opts.Stack = pa.bools["stack"]
		}
		if pa.bools["no-mcp-setup"] {
			opts.ApplyMCPs = false
			opts.SetupMCPs = nil
		}
		if pa.bools["no-fonts"] {
			opts.ApplyFonts = false
		} else if pa.bools["fonts"] {
			opts.ApplyFonts = true
		}
	}

	return install.Install(ctx, opts, os.Getenv, os.Stdout)
}

func runUpdate(ctx context.Context, pa parsedArgs) error {
	p := config.ResolvePaths(os.Getenv)
	repo := strings.TrimSpace(pa.flags["repo"])
	if repo == "" {
		repo = strings.TrimSpace(os.Getenv("AGY_GOMEMORY_REPO"))
	}
	targetVersion := strings.TrimSpace(pa.flags["version"])
	if targetVersion == "" {
		targetVersion = strings.TrimSpace(os.Getenv("AGY_GOMEMORY_VERSION"))
	}

	res, err := update.Run(ctx, update.Options{
		Repo:           repo,
		TargetVersion:  targetVersion,
		CurrentVersion: config.Version,
		BinaryPath:     p.Binary,
		CheckOnly:      pa.bools["check"],
		Force:          pa.bools["force"],
	}, os.Stdout)
	if err != nil {
		return err
	}
	if !res.Updated {
		return nil
	}

	// Re-ejecutar el nuevo binario para sincronizar hooks, shim, enlace PATH y state.json preservando config.json.
	installArgs := []string{"install", "--yes", "--no-fonts"}
	if pa.bools["fonts"] {
		installArgs = []string{"install", "--yes", "--fonts"}
	}
	cmd := exec.CommandContext(ctx, p.Binary, installArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("el binario se actualizó a v%s, pero falló al re-aplicar la configuración: %w", res.TargetVersion, err)
	}
	return nil
}

func runDoctor(ctx context.Context, pa parsedArgs) error {
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	rep := mcp.Diagnose(ctx, os.Getenv)

	fmt.Fprintf(os.Stdout, "agy-gomemory doctor (v%s)\n\n", config.Version)
	check := func(ok bool, label, detail string) {
		m := "✓"
		if !ok {
			m = "✗"
		}
		fmt.Fprintf(os.Stdout, "  %s %-18s %s\n", m, label, detail)
	}
	_, binErr := os.Stat(p.Binary)
	check(binErr == nil, "binario instalado", p.Binary)
	cliInPath, _ := exec.LookPath("agy-gomemory")
	check(cliInPath != "", "agy-gomemory PATH", fallback(cliInPath, "no encontrado (ejecuta `agy-gomemory install --yes`)"))
	st := install.ReadState(p.State)
	if cfg.HideEmail {
		if st != nil && st.Shim != nil && install.IsShimFile(st.Shim.Path) {
			check(true, "ocultado correo", fmt.Sprintf("shim automático activo en %s (sin recargar shell)", st.Shim.Path))
		} else if os.Getenv("AGY_GOMEMORY_WRAPPED") == "1" {
			check(true, "ocultado correo", "wrapper PTY activo en esta sesión")
		} else {
			check(false, "ocultado correo", "sin shim automático activo (ejecuta `agy-gomemory install --yes`)")
		}
	}
	check(rep.MemPath != "", "mem en PATH", fallback(rep.MemPath, "no encontrado"))
	check(rep.CodegraphPath != "", "codegraph en PATH", fallback(rep.CodegraphPath, "no encontrado"))
	check(rep.Configured["gomemory"], "MCP gomemory", fmt.Sprintf("configurado=%v · tools=%d", rep.Configured["gomemory"], rep.Connected["gomemory"]))
	check(rep.Configured["codegraph"], "MCP codegraph", fmt.Sprintf("configurado=%v · tools=%d", rep.Configured["codegraph"], rep.Connected["codegraph"]))

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		check(false, "paleta", err.Error())
	} else {
		warns := theme.CheckContrast(pal)
		if len(warns) == 0 {
			check(true, "contraste WCAG", fmt.Sprintf("paleta %s ≥ 4.5:1", cfg.Palette))
		} else {
			check(false, "contraste WCAG", strings.Join(warns, "; "))
		}
	}

	if foundFonts := fonts.DetectInstalled(os.Getenv); len(foundFonts) > 0 {
		check(true, "Nerd Fonts", fmt.Sprintf("%d detectadas (ej. %s); actívala en tu terminal para style=powerline", len(foundFonts), foundFonts[0]))
	} else {
		check(false, "Nerd Fonts", "no detectadas (ejecuta `agy-gomemory fonts` para instalar las 4 embebidas o usa `--style surface`)")
	}

	if len(rep.StaleDirs) > 0 {
		check(false, "huérfanos mcp/", fmt.Sprintf("%d detectados (ignorados por statusline)", len(rep.StaleDirs)))
		for _, d := range rep.StaleDirs {
			fmt.Fprintf(os.Stdout, "      - %s\n", d)
		}
		if pa.bools["clean-stale"] {
			for _, d := range rep.StaleDirs {
				if err := os.RemoveAll(d); err != nil {
					fmt.Fprintf(os.Stdout, "      ✗ error borrando %s: %v\n", d, err)
				} else {
					fmt.Fprintf(os.Stdout, "      ✓ eliminado %s\n", d)
				}
			}
		} else {
			fmt.Fprintln(os.Stdout, "    Usa `agy-gomemory doctor --clean-stale` para eliminarlos.")
		}
	} else {
		check(true, "huérfanos mcp/", "ninguno")
	}
	return nil
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func runFonts(ctx context.Context) error {
	res, err := fonts.InstallBundled(ctx, os.Getenv)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Nerd Fonts embebidas → %s\n", res.Dir)
	for _, f := range res.Installed {
		fmt.Fprintf(os.Stdout, "  ✓ instalada    %s\n", f)
	}
	for _, f := range res.AlreadyPresent {
		fmt.Fprintf(os.Stdout, "  · ya presente  %s\n", f)
	}
	if res.CacheRefreshed {
		fmt.Fprintln(os.Stdout, "  ✓ caché de fuentes actualizada (fc-cache)")
	}
	fmt.Fprintln(os.Stdout, "\nActiva FiraCode Nerd Font, JetBrainsMono Nerd Font o MesloLGS Nerd Font en tu terminal para disfrutar de --style powerline.")
	return nil
}

func runConfig(ctx context.Context, pa parsedArgs) error {
	p := config.ResolvePaths(os.Getenv)
	cfg, err := config.Load(p.Config)
	if err != nil {
		return err
	}
	if pa.bools["show"] {
		raw, _ := json.MarshalIndent(cfg, "", "  ")
		fmt.Println(string(raw))
		return nil
	}
	hasMutations := len(pa.flags) > 0 || len(pa.bools) > 0 || len(pa.setColors) > 0
	if !hasMutations && wizard.IsInteractive(os.Stdin, os.Stdout) {
		res, err := wizard.Run(ctx, cfg, os.Stdin, os.Stdout, os.Getenv)
		if err != nil {
			if errors.Is(err, wizard.ErrCancelled) {
				fmt.Fprintln(os.Stdout, "Sin cambios.")
				return nil
			}
			return err
		}
		return install.Install(ctx, res.Options, os.Getenv, os.Stdout)
	}
	if err := applyFlagsToConfig(&cfg, pa); err != nil {
		return err
	}
	if _, err := theme.Resolve(cfg.Palette, cfg.CustomTheme); err != nil {
		return err
	}
	if err := config.SaveAtomic(p.Config, cfg); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "✓ Configuración guardada en %s (paleta=%s, estilo=%s, preset=%s, layout=%s)\n",
		p.Config, cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)
	return nil
}

func runPreview(pa parsedArgs) error {
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	if err := applyFlagsToConfig(&cfg, pa); err != nil {
		return err
	}
	width := 120
	if tw, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && tw > 40 {
		width = tw
	}
	if w, ok := pa.flags["width"]; ok {
		if n, err := strconv.Atoi(w); err == nil && n >= 30 {
			width = n
		}
	}
	now := time.Now()
	data, extras, turn := render.SampleData(width, now)
	if pa.bools["no-flow"] {
		turn = nil
	}
	color := os.Getenv("NO_COLOR") == ""

	if pa.bools["all-palettes"] {
		for _, pr := range theme.Presets() {
			c := cfg
			c.Palette = pr.Name
			fmt.Fprintf(os.Stdout, "\n── %s (%s) ──\n", pr.Name, pr.Description)
			lines := render.ComposeLines(data, extras, turn, render.Options{
				Config:  c,
				Palette: pr.Palette,
				Color:   color,
				Width:   width,
				Now:     now,
			})
			fmt.Println(strings.Join(lines, "\n"))
		}
		return nil
	}

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		return err
	}
	lines := render.ComposeLines(data, extras, turn, render.Options{
		Config:  cfg,
		Palette: pal,
		Color:   color,
		Width:   width,
		Now:     now,
	})
	fmt.Println(strings.Join(lines, "\n"))
	return nil
}

func runWrappedAgy(ctx context.Context, args []string) int {
	p := config.ResolvePaths(os.Getenv)
	cfg, _ := config.Load(p.Config)
	cfg.ApplyEnv(os.Getenv)

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		pal, _ = theme.Resolve("gomemory", nil)
	}
	opts := privacy.Options{
		Command:       os.Getenv("AGY_BIN"),
		Mask:          cfg.HideEmailMask,
		Emails:        append([]string(nil), cfg.HideEmails...),
		NoRedact:      !cfg.HideEmail,
		ConfirmBox:    cfg.ConfirmBox,
		ConfirmHotkey: cfg.ConfirmHotkey,
		Palette:       pal,
		Style:         cfg.Style,
		Color:         os.Getenv("NO_COLOR") == "",
	}
	if envMask := os.Getenv("AGY_HIDE_MASK"); envMask != "" {
		opts.Mask = envMask
		opts.NoRedact = false
	}
	if envEmails := strings.TrimSpace(os.Getenv("AGY_HIDE_EMAIL")); envEmails != "" {
		opts.Emails = nil
		for _, e := range strings.Split(envEmails, ",") {
			if e = strings.TrimSpace(e); e != "" {
				opts.Emails = append(opts.Emails, e)
			}
		}
		opts.NoRedact = false
	}

	var passthrough []string
	var flagEmails []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			passthrough = append(passthrough, args[i+1:]...)
			break
		}
		if a == "--mask" && i+1 < len(args) {
			opts.Mask = args[i+1]
			opts.NoRedact = false
			i++
			continue
		}
		if strings.HasPrefix(a, "--mask=") {
			opts.Mask = strings.TrimPrefix(a, "--mask=")
			opts.NoRedact = false
			continue
		}
		if a == "--email" && i+1 < len(args) {
			for _, e := range strings.Split(args[i+1], ",") {
				if e = strings.TrimSpace(e); e != "" {
					flagEmails = append(flagEmails, e)
				}
			}
			opts.NoRedact = false
			i++
			continue
		}
		if strings.HasPrefix(a, "--email=") {
			for _, e := range strings.Split(strings.TrimPrefix(a, "--email="), ",") {
				if e = strings.TrimSpace(e); e != "" {
					flagEmails = append(flagEmails, e)
				}
			}
			opts.NoRedact = false
			continue
		}
		if a == "--bin" && i+1 < len(args) {
			opts.Command = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--bin=") {
			opts.Command = strings.TrimPrefix(a, "--bin=")
			continue
		}
		passthrough = append(passthrough, a)
	}
	if len(flagEmails) > 0 {
		opts.Emails = flagEmails
	}
	opts.Args = passthrough

	code, err := privacy.Run(ctx, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ %v\n", err)
	}
	return code
}

func main() {
	ctx := context.Background()
	if len(os.Args) > 1 && os.Args[1] == "run" {
		os.Exit(runWrappedAgy(ctx, os.Args[2:]))
	}
	pa := parseArgs(os.Args[1:])
	cmd := "help"
	if len(pa.pos) > 0 {
		cmd = pa.pos[0]
	} else if pa.bools["version"] {
		cmd = "version"
	}

	var err error
	switch cmd {
	case "statusline":
		runStatusline(ctx)
		return
	case "hook":
		runHook(ctx)
		return
	case "install":
		err = runInstall(ctx, pa)
	case "uninstall", "rollback":
		err = install.Uninstall(ctx, install.UninstallOptions{
			Full:  pa.bools["full"],
			Force: pa.bools["force"],
		}, os.Getenv, os.Stdout)
	case "update":
		err = runUpdate(ctx, pa)
	case "status":
		install.PrintStatus(ctx, os.Getenv, os.Stdout)
	case "doctor":
		err = runDoctor(ctx, pa)
	case "fonts":
		err = runFonts(ctx)
	case "config":
		err = runConfig(ctx, pa)
	case "preview":
		err = runPreview(pa)
	case "version":
		fmt.Printf("agy-gomemory %s\n", config.Version)
	case "help", "-h", "--help":
		fmt.Printf(helpText, config.Version)
	default:
		fmt.Fprintf(os.Stderr, "Comando desconocido: %s\n\n", cmd)
		fmt.Fprintf(os.Stderr, helpText, config.Version)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ %v\n", err)
		os.Exit(1)
	}
}
