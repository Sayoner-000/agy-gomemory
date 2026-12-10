package wizard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/install"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/render"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

// ErrCancelled se devuelve cuando la persona cancela con Esc o Ctrl+C.
var ErrCancelled = errors.New("instalación cancelada por la persona")

// Decision representa la respuesta en una ventana de confirmación estilo OpenCode.
type Decision int

const (
	DecisionApply Decision = iota
	DecisionSkip
	DecisionCancel
)

// Result contiene el resultado completo del wizard interactivo.
type Result struct {
	Options install.Options
}

// IsInteractive devuelve true si stdin y stdout son terminales reales.
func IsInteractive(in *os.File, out *os.File) bool {
	return term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}

// Option representa una opción en un selector.
type Option struct {
	Value       string
	Label       string
	Description string
	Swatches    []string // colores hex opcionales para mostrar ■■■
}

type ttyUI struct {
	in    *os.File
	out   io.Writer
	width int
	pal   theme.Palette
	color bool
}

func newTTYUI(in *os.File, out *os.File) *ttyUI {
	w := 100
	if tw, _, err := term.GetSize(int(out.Fd())); err == nil && tw > 40 {
		w = tw
	}
	pal, _ := theme.Resolve("gomemory", nil)
	return &ttyUI{
		in:    in,
		out:   out,
		width: w,
		pal:   pal,
		color: os.Getenv("NO_COLOR") == "",
	}
}

func (u *ttyUI) p() render.Painter {
	return render.NewPainter(u.pal, theme.StyleSurface, u.color)
}

func (u *ttyUI) readKey() (string, error) {
	oldState, err := term.MakeRaw(int(u.in.Fd()))
	if err != nil {
		return "", err
	}
	defer term.Restore(int(u.in.Fd()), oldState)

	buf := make([]byte, 8)
	n, err := u.in.Read(buf)
	if err != nil || n == 0 {
		return "", err
	}
	b := buf[:n]
	switch {
	case b[0] == 3: // Ctrl+C
		return "ctrl+c", nil
	case b[0] == 13 || b[0] == 10:
		return "enter", nil
	case b[0] == ' ':
		return "space", nil
	case b[0] == 9:
		return "tab", nil
	case b[0] == 27:
		if n == 1 {
			return "esc", nil
		}
		if n >= 3 && b[1] == '[' {
			switch b[2] {
			case 'A':
				return "up", nil
			case 'B':
				return "down", nil
			case 'C':
				return "right", nil
			case 'D':
				return "left", nil
			}
		}
		return "esc", nil
	case b[0] == 'k' || b[0] == 'K':
		return "up", nil
	case b[0] == 'j' || b[0] == 'J':
		return "down", nil
	case b[0] == 'h' || b[0] == 'H':
		return "left", nil
	case b[0] == 'l' || b[0] == 'L':
		return "right", nil
	case b[0] == 'q' || b[0] == 'Q':
		return "esc", nil
	}
	return string(b[0]), nil
}

func (u *ttyUI) clearLines(n int) {
	if n <= 0 {
		return
	}
	fmt.Fprintf(u.out, "\x1b[%dA\x1b[J", n)
}

func (u *ttyUI) printBanner(rep mcp.DiagnosticReport) {
	p := u.p()
	fmt.Fprintln(u.out)
	fmt.Fprintf(u.out, "  %s  %s %s\n",
		p.Chip("accent", "abismo", "mem", true),
		p.Paint("text", "agy-gomemory", true),
		p.Paint("muted", "v"+config.Version, false),
	)
	fmt.Fprintf(u.out, "  %s\n\n", p.Paint("muted", "Barra de estado, hooks y MCPs para Antigravity CLI", false))

	rail := p.Paint("dim", "│", false)
	fmt.Fprintf(u.out, "%s  %s\n", p.Paint("accent", "┌", false), p.Paint("text", "Entorno detectado", true))

	statusLine := func(ok bool, label, detail string) {
		mark := p.Paint("accent", "✓", true)
		if !ok {
			mark = p.Paint("warning", "○", true)
		}
		fmt.Fprintf(u.out, "%s  %s %-13s %s\n", rail, mark, p.Paint("text", label, false), p.Paint("muted", detail, false))
	}
	statusLine(rep.MemPath != "", "gomemory", firstNonEmpty(rep.MemPath, "no encontrado en PATH (se registrará igualmente)"))
	statusLine(rep.CodegraphPath != "", "codegraph", firstNonEmpty(rep.CodegraphPath, "no encontrado en PATH (se registrará igualmente)"))
	if len(rep.StaleDirs) > 0 {
		statusLine(false, "huérfanos", fmt.Sprintf("%d directorios viejos en mcp/ (serán ignorados)", len(rep.StaleDirs)))
	}
	fmt.Fprintln(u.out, rail)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func (u *ttyUI) renderSwatches(hexes []string) string {
	if !u.color || len(hexes) == 0 {
		return ""
	}
	var b strings.Builder
	for _, h := range hexes {
		r, g, bl := theme.HexToRGB(h)
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm■\x1b[0m", r, g, bl)
	}
	return b.String()
}

// Select muestra un selector interactivo estilo skills.sh con vista previa en vivo opcional.
func (u *ttyUI) Select(title string, options []Option, initial int, previewFn func(val string) []string) (string, error) {
	idx := initial
	if idx < 0 || idx >= len(options) {
		idx = 0
	}
	prevLines := 0

	for {
		u.clearLines(prevLines)
		p := u.p()
		rail := p.Paint("dim", "│", false)
		var lines []string
		lines = append(lines, fmt.Sprintf("%s  %s %s", p.Paint("accent", "◆", true), p.Paint("text", title, true), p.Paint("muted", "(↑/↓ mover · Enter confirmar · Esc cancelar)", false)))
		for i, opt := range options {
			bullet := p.Paint("dim", "○", false)
			lbl := p.Paint("muted", fmt.Sprintf("%-12s", opt.Label), false)
			if i == idx {
				bullet = p.Paint("accent", "●", true)
				lbl = p.Paint("text", fmt.Sprintf("%-12s", opt.Label), true)
			}
			sw := u.renderSwatches(opt.Swatches)
			if sw != "" {
				sw = sw + "  "
			}
			lines = append(lines, fmt.Sprintf("%s  %s %s %s%s", rail, bullet, lbl, sw, p.Paint("muted", opt.Description, false)))
		}
		if previewFn != nil {
			lines = append(lines, rail)
			lines = append(lines, fmt.Sprintf("%s  %s", rail, p.Paint("muted", "Vista previa en vivo:", false)))
			for _, pl := range previewFn(options[idx].Value) {
				lines = append(lines, fmt.Sprintf("%s  %s", rail, pl))
			}
		}
		for _, l := range lines {
			fmt.Fprintln(u.out, l)
		}
		prevLines = len(lines)

		key, err := u.readKey()
		if err != nil {
			return "", err
		}
		switch key {
		case "up":
			idx = (idx - 1 + len(options)) % len(options)
		case "down":
			idx = (idx + 1) % len(options)
		case "enter":
			u.clearLines(prevLines)
			fmt.Fprintf(u.out, "%s  %s %s %s\n",
				p.Paint("accent", "◇", false),
				p.Paint("text", title, false),
				p.Paint("dim", "·", false),
				p.Paint("accent", options[idx].Label, true),
			)
			fmt.Fprintln(u.out, rail)
			return options[idx].Value, nil
		case "esc", "ctrl+c":
			u.clearLines(prevLines)
			return "", ErrCancelled
		}
	}
}

// MultiSelect muestra checkboxes estilo skills.sh navegables con ↑/↓ y Espacio.
func (u *ttyUI) MultiSelect(title string, options []Option, selected map[string]bool) (map[string]bool, error) {
	idx := 0
	state := map[string]bool{}
	for k, v := range selected {
		state[k] = v
	}
	prevLines := 0

	for {
		u.clearLines(prevLines)
		p := u.p()
		rail := p.Paint("dim", "│", false)
		var lines []string
		lines = append(lines, fmt.Sprintf("%s  %s %s", p.Paint("accent", "◆", true), p.Paint("text", title, true), p.Paint("muted", "(↑/↓ mover · Espacio marcar · Enter confirmar)", false)))
		for i, opt := range options {
			box := p.Paint("dim", "◻", false)
			if state[opt.Value] {
				box = p.Paint("accent", "◼", true)
			}
			cursor := " "
			lbl := p.Paint("muted", fmt.Sprintf("%-16s", opt.Label), false)
			if i == idx {
				cursor = p.Paint("accent", "›", true)
				lbl = p.Paint("text", fmt.Sprintf("%-16s", opt.Label), true)
			}
			lines = append(lines, fmt.Sprintf("%s %s %s %s %s", rail, cursor, box, lbl, p.Paint("muted", opt.Description, false)))
		}
		for _, l := range lines {
			fmt.Fprintln(u.out, l)
		}
		prevLines = len(lines)

		key, err := u.readKey()
		if err != nil {
			return nil, err
		}
		switch key {
		case "up":
			idx = (idx - 1 + len(options)) % len(options)
		case "down":
			idx = (idx + 1) % len(options)
		case "space":
			v := options[idx].Value
			state[v] = !state[v]
		case "enter":
			u.clearLines(prevLines)
			var chosen []string
			for _, opt := range options {
				if state[opt.Value] {
					chosen = append(chosen, opt.Label)
				}
			}
			summary := "ninguno"
			if len(chosen) > 0 {
				summary = strings.Join(chosen, ", ")
			}
			fmt.Fprintf(u.out, "%s  %s %s %s\n",
				p.Paint("accent", "◇", false),
				p.Paint("text", title, false),
				p.Paint("dim", "·", false),
				p.Paint("accent", summary, true),
			)
			fmt.Fprintln(u.out, rail)
			return state, nil
		case "esc", "ctrl+c":
			u.clearLines(prevLines)
			return nil, ErrCancelled
		}
	}
}

// ConfirmBox renderiza una ventana de confirmación estilo OpenCode con botones navegables.
func (u *ttyUI) ConfirmBox(title string, details []string) (Decision, error) {
	choices := []struct {
		dec   Decision
		label string
	}{
		{DecisionApply, "Aplicar"},
		{DecisionSkip, "Saltar"},
		{DecisionCancel, "Cancelar"},
	}
	idx := 0
	prevLines := 0

	boxW := u.width - 8
	if boxW > 74 {
		boxW = 74
	}
	if boxW < 46 {
		boxW = 46
	}

	for {
		u.clearLines(prevLines)
		p := u.p()
		rail := p.Paint("dim", "│", false)

		headTitle := " Confirmar · " + title + " "
		rem := boxW - render.VisibleWidth(headTitle) - 3
		if rem < 2 {
			rem = 2
		}
		top := p.Paint("accent", "╭─", false) + p.Paint("text", headTitle, true) + p.Paint("dim", strings.Repeat("─", rem)+"╮", false)
		bot := p.Paint("dim", "╰"+strings.Repeat("─", boxW-2)+"╯", false)

		var btns []string
		for i, c := range choices {
			if i == idx {
				bg := "accent"
				fg := "abismo"
				if c.dec == DecisionCancel {
					bg, fg = "errBg", "error"
				} else if c.dec == DecisionSkip {
					bg, fg = "warnBg", "warning"
				}
				btns = append(btns, p.Chip(bg, fg, "● "+c.label, true))
			} else {
				btns = append(btns, p.Chip("panel", "muted", "○ "+c.label, false))
			}
		}
		btnRow := strings.Join(btns, "   ") + "  " + p.Paint("muted", "(←/→ · Enter)", false)

		var lines []string
		lines = append(lines, rail+"  "+top)
		for _, d := range details {
			inner := render.PadRight(p.Paint("muted", d, false), boxW-4)
			lines = append(lines, fmt.Sprintf("%s  %s %s %s", rail, p.Paint("dim", "│", false), inner, p.Paint("dim", "│", false)))
		}
		lines = append(lines, fmt.Sprintf("%s  %s %s %s", rail, p.Paint("dim", "│", false), strings.Repeat(" ", boxW-4), p.Paint("dim", "│", false)))
		lines = append(lines, fmt.Sprintf("%s  %s %s %s", rail, p.Paint("dim", "│", false), render.PadRight(btnRow, boxW-4), p.Paint("dim", "│", false)))
		lines = append(lines, rail+"  "+bot)

		for _, l := range lines {
			fmt.Fprintln(u.out, l)
		}
		prevLines = len(lines)

		key, err := u.readKey()
		if err != nil {
			return DecisionCancel, err
		}
		switch key {
		case "left", "up":
			idx = (idx - 1 + len(choices)) % len(choices)
		case "right", "down", "tab":
			idx = (idx + 1) % len(choices)
		case "enter":
			u.clearLines(prevLines)
			chosen := choices[idx]
			role := "accent"
			glyph := "✓"
			if chosen.dec == DecisionSkip {
				role, glyph = "warning", "○"
			} else if chosen.dec == DecisionCancel {
				role, glyph = "error", "✗"
			}
			fmt.Fprintf(u.out, "%s  %s %s %s\n",
				p.Paint(role, glyph, true),
				p.Paint("text", title, false),
				p.Paint("dim", "·", false),
				p.Paint(role, chosen.label, true),
			)
			fmt.Fprintln(u.out, rail)
			return chosen.dec, nil
		case "esc", "ctrl+c":
			u.clearLines(prevLines)
			return DecisionCancel, ErrCancelled
		}
	}
}

// Run ejecuta el wizard interactivo completo (estilo skills.sh + confirmaciones tipo OpenCode).
func Run(ctx context.Context, baseCfg config.Config, in *os.File, out *os.File, getenv func(string) string) (Result, error) {
	ui := newTTYUI(in, out)
	rep := mcp.Diagnose(ctx, getenv)
	ui.printBanner(rep)

	cfg := baseCfg
	cfg.Normalize()

	previewWidth := ui.width - 6
	if previewWidth > 112 {
		previewWidth = 112
	}
	if previewWidth < 60 {
		previewWidth = 60
	}
	sampleData, sampleExtras, sampleTurn := render.SampleData(previewWidth, time.Now())

	makePreview := func(c config.Config) []string {
		pal, err := theme.Resolve(c.Palette, c.CustomTheme)
		if err != nil {
			pal, _ = theme.Resolve("gomemory", nil)
		}
		return render.ComposeLines(sampleData, sampleExtras, sampleTurn, render.Options{
			Config:  c,
			Palette: pal,
			Color:   ui.color,
			Width:   previewWidth,
			Now:     time.Now(),
		})
	}

	// 1. Paleta
	var palOpts []Option
	palInit := 0
	for i, pr := range theme.Presets() {
		if pr.Name == cfg.Palette {
			palInit = i
		}
		palOpts = append(palOpts, Option{
			Value:       pr.Name,
			Label:       pr.Label,
			Description: pr.Description,
			Swatches:    []string{pr.Palette.Accent, pr.Palette.Lila, pr.Palette.Warning},
		})
	}
	chosenPal, err := ui.Select("Paleta de color", palOpts, palInit, func(val string) []string {
		tmp := cfg
		tmp.Palette = val
		return makePreview(tmp)
	})
	if err != nil {
		return Result{}, err
	}
	cfg.Palette = chosenPal
	if resolved, err := theme.Resolve(cfg.Palette, cfg.CustomTheme); err == nil {
		ui.pal = resolved
	}

	// 2. Estilo de superficie
	var styleOpts []Option
	styleInit := 0
	for i, st := range theme.Styles() {
		if st.Name == cfg.Style {
			styleInit = i
		}
		styleOpts = append(styleOpts, Option{
			Value:       string(st.Name),
			Label:       st.Label,
			Description: st.Description,
		})
	}
	chosenStyle, err := ui.Select("Estilo visual", styleOpts, styleInit, func(val string) []string {
		tmp := cfg
		tmp.Style = theme.Style(val)
		return makePreview(tmp)
	})
	if err != nil {
		return Result{}, err
	}
	cfg.Style = theme.Style(chosenStyle)

	// 3. Preset de densidad
	presetOpts := []Option{
		{Value: string(config.PresetCockpit), Label: "cockpit", Description: "equilibrado: barra, cuota, MCPs, flujo y HCD (defecto)"},
		{Value: string(config.PresetFocus), Label: "focus", Description: "compacto: mínimo ruido, sin panel de cuota ni modo"},
		{Value: string(config.PresetStudio), Label: "studio", Description: "completo: 5 pasos de flujo, caché, ritmo y metadatos"},
	}
	presetInit := 0
	for i, o := range presetOpts {
		if o.Value == string(cfg.Preset) {
			presetInit = i
		}
	}
	chosenPreset, err := ui.Select("Preset de densidad", presetOpts, presetInit, func(val string) []string {
		tmp := cfg
		tmp.ApplyPreset(config.Preset(val))
		return makePreview(tmp)
	})
	if err != nil {
		return Result{}, err
	}
	cfg.ApplyPreset(config.Preset(chosenPreset))

	// 4. Layout
	layoutOpts := []Option{
		{Value: string(config.LayoutColumns), Label: "columns", Description: "2 columnas en terminales anchos (flujo izq · cuota/MCP der)"},
		{Value: string(config.LayoutStack), Label: "stack", Description: "bloques apilados verticalmente"},
	}
	layoutInit := 0
	if cfg.Layout == config.LayoutStack {
		layoutInit = 1
	}
	chosenLayout, err := ui.Select("Disposición inferior", layoutOpts, layoutInit, nil)
	if err != nil {
		return Result{}, err
	}
	cfg.Layout = config.Layout(chosenLayout)

	// 5. Widgets modulares
	widgetOpts := []Option{
		{Value: "panel", Label: "panel cuota", Description: "cuota 5h/semanal con marcador de ritmo ┃"},
		{Value: "mcp", Label: "servidores mcp", Description: "chips de MCP conectados (codegraph, gomemory, …)"},
		{Value: "flow", Label: "flujo del turno", Description: "árbol de pasos recientes vía hooks.json"},
		{Value: "hcd", Label: "unidad hcd", Description: "progreso de tareas HCD vía mem"},
		{Value: "cache", Label: "acierto caché", Description: "porcentaje de caché de prompt"},
		{Value: "cost", Label: "coste sesión", Description: "coste estimado en USD"},
		{Value: "loop", Label: "loop breaker", Description: "alerta visual si una tool falla 3× seguidas"},
		{Value: "stack", Label: "stack_with_default", Description: "mantener también la barra nativa de agy"},
		{Value: "hide_email", Label: "ocultar correo", Description: "oculta el correo del encabezado de agy CLI vía wrapper PTY (macOS/Linux)"},
		{Value: "auto_hcd_clarify", Label: "popup dinámico", Description: "abre ask_question automáticamente al invocar /socratica, /plan o HCD clarify"},
		{Value: "fonts", Label: "Nerd Fonts", Description: "instala FiraCode, JetBrainsMono, MesloLGS y Symbols embebidas"},
	}
	widgetSel, err := ui.MultiSelect("Widgets activos", widgetOpts, map[string]bool{
		"panel":            cfg.Panel,
		"mcp":              cfg.MCP,
		"flow":             cfg.Flow,
		"hcd":              cfg.ShowHCD,
		"cache":            cfg.ShowCache,
		"cost":             cfg.ShowCost,
		"loop":             cfg.LoopBreaker,
		"stack":            cfg.StackWithDefault,
		"hide_email":       cfg.HideEmail,
		"auto_hcd_clarify": cfg.AutoHCDClarify,
		"fonts":            true,
	})
	if err != nil {
		return Result{}, err
	}
	cfg.Panel = widgetSel["panel"]
	cfg.MCP = widgetSel["mcp"]
	cfg.Flow = widgetSel["flow"]
	cfg.ShowHCD = widgetSel["hcd"]
	cfg.ShowCache = widgetSel["cache"]
	cfg.ShowCost = widgetSel["cost"]
	cfg.LoopBreaker = widgetSel["loop"]
	cfg.StackWithDefault = widgetSel["stack"]
	cfg.HideEmail = widgetSel["hide_email"]
	cfg.ConfirmBox = false
	cfg.AutoHCDClarify = widgetSel["auto_hcd_clarify"]

	// 6. MCPs a registrar en mcp_config.json
	mcpOpts := []Option{
		{Value: "gomemory", Label: "gomemory", Description: "mem mcp (memoria persistente y HCD)"},
		{Value: "codegraph", Label: "codegraph", Description: "codegraph serve --mcp (grafo de código)"},
	}
	mcpSel, err := ui.MultiSelect("Servidores MCP a asegurar en mcp_config.json", mcpOpts, map[string]bool{
		"gomemory":  true,
		"codegraph": true,
	})
	if err != nil {
		return Result{}, err
	}
	var setupMCPs []string
	for _, k := range []string{"gomemory", "codegraph"} {
		if mcpSel[k] {
			setupMCPs = append(setupMCPs, k)
		}
	}

	needShell := cfg.HideEmail || cfg.ConfirmBox
	opts := install.Options{
		Config:        cfg,
		StackSet:      true,
		Stack:         cfg.StackWithDefault,
		SetupMCPs:     setupMCPs,
		ApplySettings: true,
		ApplyHooks:    cfg.Flow,
		ApplyMCPs:     len(setupMCPs) > 0,
		ApplyShell:    needShell,
		ApplyFonts:    widgetSel["fonts"],
	}

	// 7. Ventanas de confirmación estilo OpenCode por cada archivo/decisión
	p := config.ResolvePaths(getenv)
	decSet, err := ui.ConfirmBox("settings.json", []string{
		"Archivo: " + p.Settings,
		fmt.Sprintf("statusLine → agy-gomemory statusline (stack_with_default=%v)", cfg.StackWithDefault),
		"Backup íntegro guardado para rollback seguro con uninstall",
	})
	if err != nil || decSet == DecisionCancel {
		return Result{}, ErrCancelled
	}
	opts.ApplySettings = decSet == DecisionApply

	if cfg.Flow {
		decHooks, err := ui.ConfirmBox("hooks.json", []string{
			"Archivo: " + p.Hooks,
			"Grupo: agy-gomemory-flow (PreInvocation, PreToolUse, PostToolUse, Stop)",
			"Solo telemetría local fail-open; no toca otros grupos de hooks",
		})
		if err != nil || decHooks == DecisionCancel {
			return Result{}, ErrCancelled
		}
		opts.ApplyHooks = decHooks == DecisionApply
	}

	if len(setupMCPs) > 0 {
		decMCP, err := ui.ConfirmBox("mcp_config.json", []string{
			"Archivo: " + p.MCPConfig,
			"Asegurar servidores: " + strings.Join(setupMCPs, ", "),
			"No sobrescribe servidores existentes (p. ej. context7)",
		})
		if err != nil || decMCP == DecisionCancel {
			return Result{}, ErrCancelled
		}
		opts.ApplyMCPs = decMCP == DecisionApply
	}

	if shellRC := install.ResolveShellRC(getenv); needShell && shellRC != "" {
		decShell, err := ui.ConfirmBox("Wrapper PTY de agy CLI", []string{
			"Archivo: " + shellRC,
			fmt.Sprintf("Funciones: hide_email=%v · confirm_box=%v (%s)", cfg.HideEmail, cfg.ConfirmBox, cfg.ConfirmHotkey),
			"Reversible con agy-gomemory uninstall; no toca el binario de agy",
		})
		if err != nil || decShell == DecisionCancel {
			return Result{}, ErrCancelled
		}
		opts.ApplyShell = decShell == DecisionApply
	}

	return Result{Options: opts}, nil
}
