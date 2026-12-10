package tui

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/render"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

func TestConfirmBoxFitsWidthAndWraps(t *testing.T) {
	pal, err := theme.Resolve("gomemory", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := render.NewPainter(pal, theme.StyleSurface, true)
	choices := DefaultChoices()
	if len(choices) != 5 {
		t.Fatalf("se esperaban 5 acciones compactas, got %d", len(choices))
	}

	// En 80 columnas debe caber sin desbordar y en 1 fila de acciones.
	lines80 := RenderConfirmBox("Acción rápida", []string{"Confirmar o lanzar HCD/Socrática"}, choices, 0, 80, p)
	if len(lines80) == 0 {
		t.Fatal("RenderConfirmBox devolvió vacío")
	}
	for i, l := range lines80 {
		if w := render.VisibleWidth(l); w > 80 {
			t.Fatalf("línea %d excede 80 cols (%d): %q", i, w, render.StripANSI(l))
		}
	}
	// Verificar que las 5 etiquetas aparecen en la misma línea en ancho 80.
	foundSingleRow := false
	for _, l := range lines80 {
		plain := render.StripANSI(l)
		if strings.Contains(plain, "Aplicar") &&
			strings.Contains(plain, "Saltar") &&
			strings.Contains(plain, "Cancelar") &&
			strings.Contains(plain, "Socrática") &&
			strings.Contains(plain, "HCD") {
			foundSingleRow = true
			break
		}
	}
	if !foundSingleRow {
		t.Fatalf("las 5 acciones no quedaron en 1 fila en 80 cols:\n%s", strings.Join(lines80, "\n"))
	}

	// En 54 columnas debe hacer wrap limpio sin exceder 54 cols.
	lines54 := RenderConfirmBox("Acción rápida", []string{"Confirmar o lanzar HCD/Socrática"}, choices, 3, 54, p)
	for i, l := range lines54 {
		if w := render.VisibleWidth(l); w > 54 {
			t.Fatalf("línea %d excede 54 cols (%d): %q", i, w, render.StripANSI(l))
		}
	}
}

func TestConfirmBoxNavigationAndPayloads(t *testing.T) {
	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	choices := DefaultChoices()

	// Mover 3 veces a la derecha (0 -> 3 = Socrática) y Enter.
	in := bytes.NewBufferString("\x1b[C\x1b[C\x1b[C\r")
	var out bytes.Buffer
	got, err := RunConfirmBox(in, &out, "Confirmar", nil, choices, 80, p)
	if err != nil {
		t.Fatalf("RunConfirmBox error: %v", err)
	}
	if got != ActionSocratica {
		t.Fatalf("acción=%q want %q", got, ActionSocratica)
	}
	if string(PayloadFor(got)) != "/socratica " {
		t.Fatalf("payload Socrática=%q", string(PayloadFor(got)))
	}

	// Esc devuelve ActionDismiss sin error (no inyecta nada).
	inEsc := bytes.NewBufferString("\x1b")
	gotEsc, err := RunConfirmBox(inEsc, &out, "Confirmar", nil, choices, 80, p)
	if err != nil {
		t.Fatalf("RunConfirmBox Esc error: %v", err)
	}
	if gotEsc != ActionDismiss {
		t.Fatalf("Esc devolvió %q want %q", gotEsc, ActionDismiss)
	}
	if PayloadFor(ActionDismiss) != nil {
		t.Fatalf("PayloadFor(ActionDismiss) debe ser nil")
	}

	// Verificar payloads exactos de todas las acciones.
	cases := map[Action]string{
		ActionApply:     "\r",
		ActionSkip:      "\x1b",
		ActionCancel:    "\x03",
		ActionSocratica: "/socratica ",
		ActionHCD:       "/hcd\r",
	}
	for a, want := range cases {
		if got := string(PayloadFor(a)); got != want {
			t.Fatalf("PayloadFor(%q)=%q want %q", a, got, want)
		}
	}
}

func TestConfirmBoxStandaloneEscDoesNotBlock(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()

	// Escribimos un único byte ESC sin cerrar el extremo de escritura (simula TTY raw).
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatalf("write esc: %v", err)
	}

	pal, _ := theme.Resolve("gomemory", nil)
	p := render.NewPainter(pal, theme.StyleSurface, false)
	var out bytes.Buffer

	done := make(chan Action, 1)
	go func() {
		act, _ := RunConfirmBox(r, &out, "Confirmar", nil, DefaultChoices(), 80, p)
		done <- act
	}()

	select {
	case act := <-done:
		if act != ActionDismiss {
			t.Fatalf("Esc en pipe devolvió %q want %q", act, ActionDismiss)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("RunConfirmBox se quedó bloqueado esperando segundo byte tras Esc")
	}
}
