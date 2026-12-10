package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

// Choice define una acción seleccionable dentro de ConfirmBox.
type Choice struct {
	Action privacy.Action
	Label  string
	BgRole string
	FgRole string
}

// DefaultChoices devuelve las 5 acciones compactas acordadas en HCD-001.
func DefaultChoices() []Choice {
	return []Choice{
		{Action: privacy.ActionApply, Label: "Aplicar", BgRole: "accent", FgRole: "abismo"},
		{Action: privacy.ActionSkip, Label: "Saltar", BgRole: "warnBg", FgRole: "warning"},
		{Action: privacy.ActionCancel, Label: "Cancelar", BgRole: "errBg", FgRole: "error"},
		{Action: privacy.ActionSocratica, Label: "Socrática", BgRole: "lilaBg", FgRole: "lila"},
		{Action: privacy.ActionHCD, Label: "HCD", BgRole: "lilaBg", FgRole: "lila"},
	}
}

// ChoicesFromOverlay traduce las opciones de una petición dinámica a chips del cuadro,
// con colores por tipo de acción. Sin opciones devuelve DefaultChoices.
func ChoicesFromOverlay(in []privacy.OverlayChoice) []Choice {
	if len(in) == 0 {
		return DefaultChoices()
	}
	out := make([]Choice, 0, len(in))
	for _, c := range in {
		ch := Choice{Action: c.Action, Label: c.Label, BgRole: "accent", FgRole: "abismo"}
		switch c.Action {
		case privacy.ActionSkip:
			ch.BgRole, ch.FgRole = "warnBg", "warning"
		case privacy.ActionCancel:
			ch.BgRole, ch.FgRole = "errBg", "error"
		case privacy.ActionInsert, privacy.ActionSocratica, privacy.ActionHCD:
			ch.BgRole, ch.FgRole = "lilaBg", "lila"
		}
		out = append(out, ch)
	}
	return out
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
	case 'j':
		return "down", nil
	case 'k':
		return "up", nil
	case '1', '2', '3', '4', '5', '6':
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
		if seq[0] == '[' {
			var body []byte
			var final byte
			for len(body) < 32 {
				if !hasPendingByte(r, 30) {
					return "esc", nil
				}
				var ch [1]byte
				n2, _ := r.Read(ch[:])
				if n2 == 0 {
					return "esc", nil
				}
				if ch[0] >= 0x40 && ch[0] <= 0x7e {
					final = ch[0]
					break
				}
				body = append(body, ch[0])
			}
			return decodeCSIKey(body, final), nil
		}
		if seq[0] == 'O' {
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

func decodeCSIKey(body []byte, final byte) string {
	switch final {
	case 'A':
		return "up"
	case 'B':
		return "down"
	case 'C':
		return "right"
	case 'D':
		return "left"
	case 'u':
		params := strings.Split(string(body), ";")
		if len(params) == 0 {
			return ""
		}
		keyStr := strings.SplitN(params[0], ":", 2)[0]
		code, err := strconv.Atoi(keyStr)
		if err != nil {
			return ""
		}
		mod := 1
		if len(params) >= 2 {
			modParts := strings.SplitN(params[1], ":", 2)
			if len(modParts) == 2 && modParts[1] == "3" {
				// Ignorar eventos key-release del protocolo Kitty.
				return ""
			}
			if m, mErr := strconv.Atoi(modParts[0]); mErr == nil && m >= 1 {
				mod = m
			}
		}
		ctrl := ((mod - 1) & 4) != 0
		switch {
		case code == 13:
			return "enter"
		case code == 27:
			return "esc"
		case code == 9:
			return "tab"
		case ctrl && (code == 'c' || code == 'C'):
			return "ctrl+c"
		case !ctrl && (code == 'h' || code == 'H'):
			return "left"
		case !ctrl && (code == 'l' || code == 'L'):
			return "right"
		case !ctrl && (code == 'j' || code == 'J'):
			return "down"
		case !ctrl && (code == 'k' || code == 'K'):
			return "up"
		case !ctrl && code >= '1' && code <= '6':
			return string(rune(code))
		}
		return ""
	}
	return "esc"
}

// RunConfirmBox ejecuta el bucle interactivo del cuadro de confirmación sobre in/out,
// limpiando la pantalla en cada fotograma (pensado para pantalla alterna).
func RunConfirmBox(in io.Reader, out io.Writer, title string, details []string, choices []Choice, width int, p render.Painter) (privacy.Action, error) {
	return runConfirmLoop(in, title, details, choices, width, p, func(lines []string) {
		_, _ = io.WriteString(out, "\x1b[H\x1b[2J")
		for _, l := range lines {
			_, _ = io.WriteString(out, l+"\r\n")
		}
	})
}

func runConfirmLoop(in io.Reader, title string, details []string, choices []Choice, width int, p render.Painter, draw func(lines []string)) (privacy.Action, error) {
	if len(choices) == 0 {
		choices = DefaultChoices()
	}
	idx := 0
	for {
		draw(RenderConfirmBox(title, details, choices, idx, width, p))
		key, err := readKeyFrom(in)
		if err != nil {
			return privacy.ActionCancel, err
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
			return privacy.ActionDismiss, nil
		}
	}
}
