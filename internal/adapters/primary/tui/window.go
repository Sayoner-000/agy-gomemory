package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

// OverlayView es el contenido de la ventana flotante estilo pi-gomemory.
type OverlayView struct {
	Title    string
	Step     string
	Question string
	Details  []string
	Choices  []Choice
}

// ViewFromRequest convierte una petición dinámica en vista; con req nil usa las
// acciones rápidas por defecto (atajo Ctrl+O).
func ViewFromRequest(req *privacy.OverlayRequest) OverlayView {
	if req == nil {
		return OverlayView{
			Title: "agy-gomemory",
			Details: []string{
				"Acciones rápidas para Antigravity CLI",
				"Elige una acción para inyectarla en la sesión activa",
			},
			Choices: DefaultChoices(),
		}
	}
	return OverlayView{
		Title:    req.Title,
		Step:     req.Step,
		Question: req.Question,
		Details:  req.Details,
		Choices:  ChoicesFromOverlay(req.Choices),
	}
}

// OverlayWidthFor replica el ancho de pi-gomemory: 84 % del terminal, entre 32 y 86.
func OverlayWidthFor(termWidth int) int {
	if termWidth <= 0 {
		return 76
	}
	w := termWidth * 84 / 100
	if w > 86 {
		w = 86
	}
	if w < 32 {
		w = 32
	}
	if w > termWidth {
		w = termWidth
	}
	return w
}

// wrapPlain parte texto plano en líneas de como mucho width columnas visibles.
func wrapPlain(text string, width int) []string {
	if width < 4 {
		width = 4
	}
	var lines []string
	cur, curW := "", 0
	flush := func() {
		lines = append(lines, cur)
		cur, curW = "", 0
	}
	for _, word := range strings.Fields(text) {
		ww := render.VisibleWidth(word)
		// Palabra más larga que la línea: corte duro por runas (texto plano, una
		// columna por runa, igual que VisibleWidth).
		for ww > width {
			if cur != "" {
				flush()
			}
			runes := []rune(word)
			lines = append(lines, string(runes[:width]))
			word = string(runes[width:])
			ww = render.VisibleWidth(word)
		}
		switch {
		case cur == "":
			cur, curW = word, ww
		case curW+1+ww <= width:
			cur += " " + word
			curW += 1 + ww
		default:
			flush()
			cur, curW = word, ww
		}
	}
	if cur != "" || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

// RenderOverlayWindow dibuja la ventana con el formato de pi-gomemory: cabecera
// "◆ título … paso", pregunta en negrita, opciones numeradas en vertical con ▸ en
// la seleccionada, separador y línea de ayuda. Ninguna línea excede boxW columnas.
func RenderOverlayWindow(v OverlayView, selected, boxW int, p render.Painter) []string {
	if boxW < 28 {
		boxW = 28
	}
	innerW := boxW - 4
	border := func(s string) string { return p.Paint("dim", s, false) }
	row := func(content string) string {
		c := render.Truncate(content, innerW)
		return border("│") + " " + render.PadRight(c, innerW) + " " + border("│")
	}
	wrapped := func(out []string, text, role string, bold bool, prefix, cont string) []string {
		avail := innerW - render.VisibleWidth(prefix)
		for i, l := range wrapPlain(text, avail) {
			pre := cont
			if i == 0 {
				pre = prefix
			}
			out = append(out, row(pre+p.Paint(role, l, bold)))
		}
		return out
	}

	// Cabecera: ╭─ ◆ Título ───── 1/2 ─╮
	left := " " + p.Paint("accent", "◆", false) + " " + p.Paint("text", v.Title, true) + " "
	right := ""
	if v.Step != "" {
		right = " " + p.Paint("muted", v.Step, false) + " "
	}
	totalInner := innerW + 2
	fill := totalInner - render.VisibleWidth(left) - render.VisibleWidth(right) - 2
	if fill < 1 {
		left = render.Truncate(left, totalInner-3)
		right = ""
		fill = totalInner - render.VisibleWidth(left) - 1
		if fill < 0 {
			fill = 0
		}
	}
	top := border("╭─") + left + border(strings.Repeat("─", fill))
	if right != "" {
		top += right + border("─╮")
	} else {
		top += border("╮")
	}

	lines := []string{top}
	for _, d := range v.Details {
		lines = wrapped(lines, d, "muted", false, "", "")
	}
	if len(v.Details) > 0 || v.Question != "" {
		lines = append(lines, row(""))
	}
	if v.Question != "" {
		lines = wrapped(lines, v.Question, "text", true, "", "")
		lines = append(lines, row(""))
	}
	for i, c := range v.Choices {
		active := i == selected
		marker, numRole, labelRole := "  ", "dim", "text"
		if active {
			marker, numRole, labelRole = p.Paint("accent", "▸ ", false), "accent", "accent"
		}
		prefix := marker + p.Paint(numRole, strconv.Itoa(i+1)+". ", false)
		lines = wrapped(lines, c.Label, labelRole, active, prefix, "     ")
	}
	lines = append(lines, border("├"+strings.Repeat("─", innerW+2)+"┤"))
	help := fmt.Sprintf("↑↓ elegir · 1-%d rápido · Enter confirmar · Esc cerrar", len(v.Choices))
	lines = append(lines, row(p.Paint("dim", help, false)))
	lines = append(lines, border("╰"+strings.Repeat("─", innerW+2)+"╯"))
	return lines
}

// centerPlacement devuelve fila y columna (1-based) para centrar la ventana.
func centerPlacement(rows, boxW, termW, termH int) (top, left int) {
	top = (termH-rows)/2 + 1
	if top < 1 {
		top = 1
	}
	left = (termW-boxW)/2 + 1
	if left < 1 {
		left = 1
	}
	return top, left
}

// RunOverlayInline dibuja la ventana centrada encima de la interfaz actual (sin
// pantalla alterna ni limpiar la pantalla; DECSC/DECRC para el cursor). Al cerrar
// borra las filas que ocupó; el llamador debe pedir a la aplicación de debajo
// que repinte.
func RunOverlayInline(in io.Reader, out io.Writer, v OverlayView, termW, termH int, p render.Painter) (privacy.Action, error) {
	if len(v.Choices) == 0 {
		v.Choices = DefaultChoices()
	}
	boxW := OverlayWidthFor(termW)
	drawnTop, drawnRows := 0, 0
	defer func() {
		if drawnRows == 0 {
			return
		}
		var b strings.Builder
		b.WriteString("\x1b7")
		for r := 0; r < drawnRows; r++ {
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K", drawnTop+r)
		}
		b.WriteString("\x1b8")
		_, _ = io.WriteString(out, b.String())
	}()

	idx := 0
	for {
		lines := RenderOverlayWindow(v, idx, boxW, p)
		top, left := centerPlacement(len(lines), boxW, termW, termH)
		var b strings.Builder
		b.WriteString("\x1b7")
		for i, l := range lines {
			fmt.Fprintf(&b, "\x1b[%d;%dH%s", top+i, left, l)
		}
		b.WriteString("\x1b8")
		_, _ = io.WriteString(out, b.String())
		if drawnRows == 0 || top < drawnTop {
			drawnTop = top
		}
		if len(lines) > drawnRows {
			drawnRows = len(lines)
		}

		key, err := readKeyFrom(in)
		if err != nil {
			return privacy.ActionCancel, err
		}
		switch key {
		case "left", "up":
			idx = (idx - 1 + len(v.Choices)) % len(v.Choices)
		case "right", "down", "tab":
			idx = (idx + 1) % len(v.Choices)
		case "1", "2", "3", "4", "5", "6":
			if n := int(key[0] - '1'); n >= 0 && n < len(v.Choices) {
				return v.Choices[n].Action, nil
			}
		case "enter":
			return v.Choices[idx].Action, nil
		case "esc", "ctrl+c":
			return privacy.ActionDismiss, nil
		}
	}
}
