package tui_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/primary/tui"
	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
	"github.com/Sayoner-000/agy-gomemory/tests/fakes"
)

func TestConfirmBoxFitsWidthAndWraps(t *testing.T) {
	pal, err := theme.Resolve("gomemory", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := render.NewPainter(pal, theme.StyleSurface, true)
	choices := tui.DefaultChoices()
	if len(choices) != 5 {
		t.Fatalf("se esperaban 5 acciones compactas, got %d", len(choices))
	}

	lines80 := tui.RenderConfirmBox("Acción rápida", []string{"Confirmar o lanzar HCD/Socrática"}, choices, 0, 80, p)
	if len(lines80) == 0 {
		t.Fatal("RenderConfirmBox devolvió vacío")
	}
	foundSingleRow := false
	for i, l := range lines80 {
		if w := render.VisibleWidth(l); w > 80 {
			t.Fatalf("línea %d excede 80 cols (%d)", i, w)
		}
		plain := render.StripANSI(l)
		if strings.Contains(plain, "Aplicar") && strings.Contains(plain, "Saltar") &&
			strings.Contains(plain, "Cancelar") && strings.Contains(plain, "Socrática") && strings.Contains(plain, "HCD") {
			foundSingleRow = true
		}
	}
	if !foundSingleRow {
		t.Fatalf("las 5 acciones no quedaron en 1 fila en 80 cols")
	}

	lines54 := tui.RenderConfirmBox("Acción rápida", []string{"Confirmar o lanzar HCD/Socrática"}, choices, 3, 54, p)
	for i, l := range lines54 {
		if w := render.VisibleWidth(l); w > 54 {
			t.Fatalf("línea %d excede 54 cols (%d)", i, w)
		}
	}
}

func TestConfirmBoxNavigationAndStandaloneEsc(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	choices := tui.DefaultChoices()

	in := bytes.NewBufferString("\x1b[C\x1b[C\x1b[C\r")
	var out bytes.Buffer
	got, err := tui.RunConfirmBox(in, &out, "Confirmar", nil, choices, 80, p)
	if err != nil || got != privacy.ActionSocratica {
		t.Fatalf("acción=%q err=%v", got, err)
	}

	// Tecla numérica rápida "5" -> HCD.
	got5, err := tui.RunConfirmBox(bytes.NewBufferString("5"), &out, "Confirmar", nil, choices, 80, p)
	if err != nil || got5 != privacy.ActionHCD {
		t.Fatalf("tecla 5 devolvió %q err=%v", got5, err)
	}

	// Esc en pipe sin cerrar escritura no debe bloquear.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatal(err)
	}
	done := make(chan privacy.Action, 1)
	go func() {
		act, _ := tui.RunConfirmBox(r, &out, "Confirmar", nil, choices, 80, p)
		done <- act
	}()
	select {
	case act := <-done:
		if act != privacy.ActionDismiss {
			t.Fatalf("Esc devolvió %q want dismiss", act)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("RunConfirmBox se bloqueó tras Esc")
	}
}

func TestWizardRunCompleteAndCancel(t *testing.T) {
	env := &fakes.Env{Vars: map[string]string{}}
	paths := &fakes.PathResolver{
		Paths:   config.Paths{Settings: "/tmp/s.json", Hooks: "/tmp/h.json", MCPConfig: "/tmp/m.json"},
		ShellRC: "/tmp/.zshrc",
	}
	mcps := &fakes.MCPDiscovery{
		Report: mcp.DiagnosticReport{
			MemPath:       "/usr/local/bin/mem",
			CodegraphPath: "/usr/local/bin/codegraph",
			StaleDirs:     []string{"/tmp/stale"},
		},
	}
	wiz := tui.NewWizardAdapter(env, fakes.Clock{}, paths, mcps)
	if wiz.IsInteractive(bytes.NewBuffer(nil), &bytes.Buffer{}) {
		t.Fatal("buffers en memoria no son TTY interactivo")
	}

	// Recorrido completo:
	// 1. Paleta: down + enter (claude)
	// 2. Estilo: down + enter (capsule)
	// 3. Preset: enter (cockpit)
	// 4. Layout: down + enter (stack)
	// 5. Widgets MultiSelect: space (toggle panel) + enter
	// 6. MCPs MultiSelect: enter
	// 7. ConfirmBox settings: enter (Apply)
	// 8. ConfirmBox hooks: right + enter (Skip)
	// 9. ConfirmBox mcp: enter (Apply)
	// 10. ConfirmBox shell: enter (Apply)
	keys := "j\rj\r\rj\r \r\r\rl\r\r\r"
	var out bytes.Buffer
	opts, err := wiz.Run(context.Background(), config.Default(), strings.NewReader(keys), &out)
	if err != nil {
		t.Fatalf("Wizard Run falló: %v", err)
	}
	if opts.Config.Palette != "claude" || opts.Config.Style != theme.StyleCapsule || opts.Config.Layout != config.LayoutStack {
		t.Fatalf("config elegida inesperada: %+v", opts.Config)
	}
	if opts.Config.Panel {
		t.Fatal("widget panel debía quedar desmarcado tras space")
	}
	if !opts.ApplySettings || opts.ApplyHooks || !opts.ApplyMCPs || !opts.ApplyShell {
		t.Fatalf("confirmaciones inesperadas: %+v", opts)
	}

	// Cancelar con 'q' en el primer paso devuelve ErrWizardCancelled.
	_, err = wiz.Run(context.Background(), config.Default(), strings.NewReader("q"), &out)
	if !errors.Is(err, ports.ErrWizardCancelled) {
		t.Fatalf("esperaba ErrWizardCancelled, got %v", err)
	}
}

func TestConfirmBoxKittyCSIuKeys(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	choices := tui.DefaultChoices()
	var out bytes.Buffer

	// Flecha derecha CSI + Enter CSI u -> ActionSkip (índice 1).
	got, err := tui.RunConfirmBox(bytes.NewBufferString("\x1b[1;1C\x1b[13u"), &out, "Confirmar", nil, choices, 80, p)
	if err != nil || got != privacy.ActionSkip {
		t.Fatalf("CSI u right+enter=%q err=%v", got, err)
	}

	// Ignora key-release (:3), avanza con Tab CSI u y confirma con Enter CSI u.
	got2, err := tui.RunConfirmBox(bytes.NewBufferString("\x1b[13;1:3u\x1b[9u\x1b[13u"), &out, "Confirmar", nil, choices, 80, p)
	if err != nil || got2 != privacy.ActionSkip {
		t.Fatalf("CSI u release+tab+enter=%q err=%v", got2, err)
	}

	// Esc CSI u -> ActionDismiss.
	gotEsc, err := tui.RunConfirmBox(bytes.NewBufferString("\x1b[27u"), &out, "Confirmar", nil, choices, 80, p)
	if err != nil || gotEsc != privacy.ActionDismiss {
		t.Fatalf("CSI u esc=%q err=%v", gotEsc, err)
	}

	// Ctrl+C CSI u -> ActionDismiss.
	gotCtrlC, err := tui.RunConfirmBox(bytes.NewBufferString("\x1b[99;5u"), &out, "Confirmar", nil, choices, 80, p)
	if err != nil || gotCtrlC != privacy.ActionDismiss {
		t.Fatalf("CSI u ctrl+c=%q err=%v", gotCtrlC, err)
	}
}
