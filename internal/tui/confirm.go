package tui

import (
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/render"
)

// Action identifica la decisión elegida en el cuadro de confirmación estilo OpenCode.
type Action string

const (
	ActionApply     Action = "apply"
	ActionSkip      Action = "skip"
	ActionCancel    Action = "cancel"
	ActionSocratica Action = "socratica"
	ActionHCD       Action = "hcd"
	ActionDismiss   Action = "dismiss"
)

// Choice define una acción seleccionable dentro de ConfirmBox.
type Choice struct {
	Action Action
	Label  string
	BgRole string
	FgRole string
}

// DefaultChoices devuelve las 5 acciones compactas acordadas en HCD-001.
func DefaultChoices() []Choice {
	return []Choice{
		{Action: ActionApply, Label: "Aplicar", BgRole: "accent", FgRole: "abismo"},
		{Action: ActionSkip, Label: "Saltar", BgRole: "warnBg", FgRole: "warning"},
		{Action: ActionCancel, Label: "Cancelar", BgRole: "errBg", FgRole: "error"},
		{Action: ActionSocratica, Label: "Socrática", BgRole: "lilaBg", FgRole: "lila"},
		{Action: ActionHCD, Label: "HCD", BgRole: "lilaBg", FgRole: "lila"},
	}
}

// PayloadFor devuelve la secuencia exacta a inyectar en el PTY de agy para cada acción.
func PayloadFor(a Action) []byte {
	switch a {
	case ActionApply:
		return []byte("\r")
	case ActionSkip:
		return []byte("\x1b")
	case ActionCancel:
		return []byte("\x03")
	case ActionSocratica:
		return []byte("/socratica ")
	case ActionHCD:
		return []byte("/hcd\r")
	default:
		return nil
	}
}

func renderChoiceChip(c Choice, active bool, p render.Painter) string {
	if active {
		bg, fg := c.BgRole, c.FgRole
		if bg == "" {
			bg = "accent"
		}
		if fg == "" {
			fg = "abismo"
		}
		return p.Chip(bg, fg, "● "+c.Label, true)
	}
	return p.Chip("panel", "muted", "○ "+c.Label, false)
}

func wrapButtons(chips []string, innerW int) []string {
	if len(chips) == 0 {
		return nil
	}
	var rows []string
	cur := ""
	curW := 0
	for _, ch := range chips {
		cw := render.VisibleWidth(ch)
		if cur == "" {
			cur = ch
			curW = cw
			continue
		}
		if curW+1+cw <= innerW {
			cur += " " + ch
			curW += 1 + cw
		} else {
			rows = append(rows, cur)
			cur = ch
			curW = cw
		}
	}
	if cur != "" {
		rows = append(rows, cur)
	}
	return rows
}

// RenderConfirmBox renderiza el cuadro de confirmación estilo OpenCode garantizando
// que ninguna línea exceda width columnas (DESIGN.md: "Nada se sale del ancho").
func RenderConfirmBox(title string, details []string, choices []Choice, selected int, width int, p render.Painter) []string {
	if width < 24 {
		width = 24
	}
	boxW := width
	if boxW > 78 {
		boxW = 78
	}
	innerW := boxW - 4
	if innerW < 10 {
		innerW = 10
	}

	headTitle := " Confirmar · " + title + " "
	maxTitleW := boxW - 5
	if render.VisibleWidth(headTitle) > maxTitleW {
		headTitle = render.Truncate(headTitle, maxTitleW)
	}
	rem := boxW - render.VisibleWidth(headTitle) - 3
	if rem < 1 {
		rem = 1
	}
	top := p.Paint("accent", "╭─", false) + p.Paint("text", headTitle, true) + p.Paint("dim", strings.Repeat("─", rem)+"╮", false)
	bot := p.Paint("dim", "╰"+strings.Repeat("─", boxW-2)+"╯", false)
	vbar := p.Paint("dim", "│", false)

	chips := make([]string, len(choices))
	for i, c := range choices {
		chips[i] = renderChoiceChip(c, i == selected, p)
	}
	btnRows := wrapButtons(chips, innerW)
	hint := p.Paint("muted", "←/→ mover · Enter elegir · Esc cancelar", false)

	var lines []string
	lines = append(lines, top)
	for _, d := range details {
		txt := render.Truncate(p.Paint("muted", d, false), innerW)
		lines = append(lines, fmt.Sprintf("%s %s %s", vbar, render.PadRight(txt, innerW), vbar))
	}
	lines = append(lines, fmt.Sprintf("%s %s %s", vbar, strings.Repeat(" ", innerW), vbar))
	for _, row := range btnRows {
		r := render.Truncate(row, innerW)
		lines = append(lines, fmt.Sprintf("%s %s %s", vbar, render.PadRight(r, innerW), vbar))
	}
	lines = append(lines, fmt.Sprintf("%s %s %s", vbar, render.PadRight(render.Truncate(hint, innerW), innerW), vbar))
	lines = append(lines, bot)
	return lines
}

func readKeyFrom(r io.Reader) (string, error) {
	var b [1]byte
	if _, err := r.Read(b[:]); err != nil {
		return "", err
	}
	switch b[0] {
	case '\r', '\n':
		return "enter", nil
	case 3:
		return "ctrl+c", nil
	case '\t':
		return "tab", nil
	case 'h':
		return "left", nil
	case 'l':
		return "right", nil
	case '1', '2', '3', '4', '5':
		return string(b[0]), nil
	case 0x1b:
		if !hasPendingByte(r, 30) {
			return "esc", nil
		}
		var seq [2]byte
		n, _ := r.Read(seq[:1])
		if n == 0 {
			return "esc", nil
		}
		if seq[0] == '[' || seq[0] == 'O' {
			if !hasPendingByte(r, 30) {
				return "esc", nil
			}
			n2, _ := r.Read(seq[1:2])
			if n2 == 1 {
				switch seq[1] {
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
		}
		return "esc", nil
	}
	return "", nil
}

// RunConfirmBox ejecuta el bucle interactivo del cuadro de confirmación sobre in/out.
func RunConfirmBox(in io.Reader, out io.Writer, title string, details []string, choices []Choice, width int, p render.Painter) (Action, error) {
	if len(choices) == 0 {
		choices = DefaultChoices()
	}
	idx := 0
	for {
		// Limpiar y dibujar desde arriba izquierda (asume pantalla alterna o buffer limpio).
		_, _ = io.WriteString(out, "\x1b[H\x1b[2J")
		lines := RenderConfirmBox(title, details, choices, idx, width, p)
		for _, l := range lines {
			_, _ = io.WriteString(out, l+"\r\n")
		}
		key, err := readKeyFrom(in)
		if err != nil {
			return ActionCancel, err
		}
		switch key {
		case "left", "up":
			idx = (idx - 1 + len(choices)) % len(choices)
		case "right", "down", "tab":
			idx = (idx + 1) % len(choices)
		case "1", "2", "3", "4", "5":
			n := int(key[0] - '1')
			if n >= 0 && n < len(choices) {
				return choices[n].Action, nil
			}
		case "enter":
			return choices[idx].Action, nil
		case "esc", "ctrl+c":
			return ActionDismiss, nil
		}
	}
}
