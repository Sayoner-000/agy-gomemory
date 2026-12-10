package tui_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

func TestOverlayInlineCenteredPiStyle(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	req := &privacy.OverlayRequest{
		Title: "Pregunta", Step: "2/2", Question: "¿Cómo debe ser la verificación?",
		Choices: []privacy.OverlayChoice{
			{Label: "(Recomendada) Solo observar y reportar: sin modificar archivos", Action: privacy.AnswerAction(1)},
			{Label: "Ejecutar los tests automáticos existentes del repo", Action: privacy.AnswerAction(2)},
			{Label: "Escribir respuesta…", Action: privacy.ActionWrite},
		},
	}
	v := tui.ViewFromRequest(req)

	// Flecha abajo + Enter -> opción 2; tecla 3 -> write-in.
	var out bytes.Buffer
	got, err := tui.RunOverlayInline(bytes.NewBufferString("\x1b[B\r"), &out, v, 100, 40, p)
	if err != nil || got != privacy.AnswerAction(2) {
		t.Fatalf("got=%q err=%v", got, err)
	}
	if got3, _ := tui.RunOverlayInline(bytes.NewBufferString("3"), &bytes.Buffer{}, v, 100, 40, p); got3 != privacy.ActionWrite {
		t.Fatalf("tecla 3=%q", got3)
	}

	s := out.String()
	if strings.Contains(s, "\x1b[2J") || strings.Contains(s, "\x1b[?1049") {
		t.Fatalf("no debe limpiar la pantalla ni usar pantalla alterna: %q", s)
	}
	boxW := tui.OverlayWidthFor(100)
	lines := tui.RenderOverlayWindow(v, 0, boxW, p)
	top := (40-len(lines))/2 + 1
	left := (100-boxW)/2 + 1
	if !strings.Contains(s, fmt.Sprintf("\x1b[%d;%dH", top, left)) {
		t.Fatalf("debe centrarse en fila %d col %d: %q", top, left, s)
	}
	if !strings.Contains(s, fmt.Sprintf("\x1b[%d;1H\x1b[2K", top)) {
		t.Fatalf("al cerrar debe borrar las filas ocupadas")
	}
	for _, l := range lines {
		if w := render.VisibleWidth(l); w != boxW {
			t.Fatalf("línea de ancho %d != %d: %q", w, boxW, l)
		}
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"◆ Pregunta", "2/2", "¿Cómo debe ser la verificación?", "▸ 1. (Recomendada)", "3. Escribir respuesta…", "↑↓ elegir · 1-3 rápido"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("falta %q en:\n%s", want, joined)
		}
	}

	// Terminal estrecho: ninguna línea se sale del ancho y las opciones largas se parten.
	narrow := tui.RenderOverlayWindow(v, 0, tui.OverlayWidthFor(40), p)
	for _, l := range narrow {
		if render.VisibleWidth(l) > 40 {
			t.Fatalf("se sale del ancho: %q", l)
		}
	}
}

func TestOverlayWindowEdgeCases(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)

	for tw, want := range map[int]int{0: 76, 20: 20, 30: 30, 100: 84, 200: 86} {
		if got := tui.OverlayWidthFor(tw); got != want {
			t.Fatalf("OverlayWidthFor(%d)=%d want %d", tw, got, want)
		}
	}

	// Ctrl+O (sin petición) usa las acciones rápidas por defecto.
	v := tui.ViewFromRequest(nil)
	if v.Title != "agy-gomemory" || len(v.Choices) != len(tui.DefaultChoices()) {
		t.Fatalf("vista por defecto=%+v", v)
	}

	// Palabra más larga que la línea, título largo y terminal diminuto: nada se sale.
	long := tui.OverlayView{
		Title:    strings.Repeat("Título ", 20),
		Step:     "1/3",
		Question: strings.Repeat("x", 120) + " fin",
		Choices:  []tui.Choice{{Label: "a"}},
	}
	for _, l := range tui.RenderOverlayWindow(long, 0, 28, p) {
		if render.VisibleWidth(l) != 28 {
			t.Fatalf("ancho %d != 28: %q", render.VisibleWidth(l), l)
		}
	}
	var out bytes.Buffer
	if got, _ := tui.RunOverlayInline(bytes.NewBufferString("\x1b"), &out, long, 10, 3, p); got != privacy.ActionDismiss {
		t.Fatalf("Esc=%q", got)
	}
	if !strings.Contains(out.String(), "\x1b[1;1H") {
		t.Fatalf("en terminal diminuto debe anclarse en 1;1: %q", out.String())
	}
	// Sin opciones usa las por defecto; Enter elige la primera.
	if got, _ := tui.RunOverlayInline(bytes.NewBufferString("\r"), &bytes.Buffer{}, tui.OverlayView{Title: "x"}, 80, 24, p); got != privacy.ActionApply {
		t.Fatalf("sin opciones=%q", got)
	}
}

func TestChoicesFromOverlayRolesAndNewKeys(t *testing.T) {
	if got := tui.ChoicesFromOverlay(nil); len(got) != len(tui.DefaultChoices()) {
		t.Fatalf("vacío debe devolver las por defecto: %d", len(got))
	}
	got := tui.ChoicesFromOverlay([]privacy.OverlayChoice{
		{Label: "s", Action: privacy.ActionSkip},
		{Label: "c", Action: privacy.ActionCancel},
		{Label: "i", Action: privacy.ActionInsert},
		{Label: "a", Action: privacy.AnswerAction(1)},
	})
	roles := []string{got[0].BgRole, got[1].BgRole, got[2].BgRole, got[3].BgRole}
	if strings.Join(roles, ",") != "warnBg,errBg,lilaBg,accent" {
		t.Fatalf("roles=%v", roles)
	}

	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	six := make([]tui.Choice, 6)
	for i := range six {
		six[i] = tui.Choice{Label: "o", Action: privacy.AnswerAction(i + 1)}
	}
	v := tui.OverlayView{Title: "x", Choices: six}
	cases := map[string]privacy.Action{
		"6":              privacy.AnswerAction(6),
		"jj\r":           privacy.AnswerAction(3),
		"k\r":            privacy.AnswerAction(6),
		"\x1b[106u\r":    privacy.AnswerAction(2), // j en CSI u
		"\x1b[107u\r":    privacy.AnswerAction(6), // k en CSI u
		"\x1b[54u":       privacy.AnswerAction(6), // 6 en CSI u
		"\x1bOB\x1bOB\r": privacy.AnswerAction(3), // flechas SS3
		"\x1bOA\r":       privacy.AnswerAction(6),
		"\t\r":           privacy.AnswerAction(2),
		"\x03":           privacy.ActionDismiss,
	}
	for keys, want := range cases {
		if got, _ := tui.RunOverlayInline(bytes.NewBufferString(keys), &bytes.Buffer{}, v, 80, 24, p); got != want {
			t.Fatalf("teclas %q => %q want %q", keys, got, want)
		}
	}
	if _, err := tui.RunOverlayInline(bytes.NewBufferString(""), &bytes.Buffer{}, v, 80, 24, p); err == nil {
		t.Fatal("EOF debe devolver error")
	}
}

func TestConfirmBoxChanReaderEscAloneDoesNotBlock(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	var out bytes.Buffer

	ch := make(chan []byte, 1)
	ch <- []byte("\x1b") // Esc aislado: el canal sigue abierto y no llega nada más
	done := make(chan privacy.Action, 1)
	go func() {
		a, _ := tui.RunConfirmBox(privacy.NewChanReader(ch), &out, "Plan", nil, nil, 80, p)
		done <- a
	}()
	select {
	case a := <-done:
		if a != privacy.ActionDismiss {
			t.Fatalf("Esc=%q", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Esc aislado sobre ChanReader bloqueó el ConfirmBox")
	}

	// Flecha derecha partida en dos trozos + Enter -> segunda opción.
	ch2 := make(chan []byte, 3)
	ch2 <- []byte("\x1b[")
	ch2 <- []byte("C")
	ch2 <- []byte("\r")
	got, err := tui.RunConfirmBox(privacy.NewChanReader(ch2), &out, "Plan", nil, nil, 80, p)
	if err != nil || got != privacy.ActionSkip {
		t.Fatalf("flecha+enter=%q err=%v", got, err)
	}
}
