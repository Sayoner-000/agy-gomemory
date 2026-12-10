package render

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

var (
	ansiRe   = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	ansiPart = regexp.MustCompile(`(\x1b\[[0-9;]*m)`)
)

// Painter renderiza texto, chips y cajas ANSI 24-bit usando una Palette y un Style.
type Painter struct {
	Palette theme.Palette
	Style   theme.Style
	Enabled bool
}

// NewPainter crea un pintor con paleta y estilo.
func NewPainter(pal theme.Palette, style theme.Style, enabled bool) Painter {
	if !theme.ValidStyle(string(style)) {
		style = theme.StyleSurface
	}
	return Painter{Palette: pal, Style: style, Enabled: enabled}
}

func (p Painter) fgCode(role string) string {
	r, g, b := theme.HexToRGB(p.Palette.Color(role))
	return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
}

func (p Painter) bgCode(role string) string {
	r, g, b := theme.HexToRGB(p.Palette.Color(role))
	return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
}

// Paint colorea texto con un rol y negrita opcional.
func (p Painter) Paint(role, text string, bold bool) string {
	if !p.Enabled || text == "" {
		return text
	}
	if bold {
		return fmt.Sprintf("\x1b[1;%sm%s\x1b[0m", p.fgCode(role), text)
	}
	return fmt.Sprintf("\x1b[%sm%s\x1b[0m", p.fgCode(role), text)
}

// Chip renderiza una píldora de texto según el estilo activo.
func (p Painter) Chip(bgRole, fgRole, text string, bold bool) string {
	if text == "" {
		return ""
	}
	if !p.Enabled || p.Style == theme.StyleClean {
		return p.Paint(fgRole, text, bold)
	}
	if p.Style == theme.StyleCapsule {
		border := p.Paint("dim", "‹", false)
		borderEnd := p.Paint("dim", "›", false)
		if bgRole == "accent" {
			return fmt.Sprintf("\x1b[%s;%sm %s \x1b[0m", "1;"+p.fgCode(fgRole), p.bgCode(bgRole), text)
		}
		return border + p.Paint(fgRole, text, bold) + borderEnd
	}
	boldPrefix := ""
	if bold {
		boldPrefix = "1;"
	}
	body := fmt.Sprintf("\x1b[%s%s;%sm", boldPrefix, p.fgCode(fgRole), p.bgCode(bgRole))
	if p.Style == theme.StylePowerline {
		capSeq := fmt.Sprintf("\x1b[%sm", p.fgCode(bgRole))
		return fmt.Sprintf("%s\uE0B6%s%s\x1b[0m%s\uE0B4\x1b[0m", capSeq, body, text, capSeq)
	}
	return fmt.Sprintf("%s %s \x1b[0m", body, text)
}

// Box renderiza un chip compuesto con contenido que ya contiene códigos ANSI internos.
func (p Painter) Box(bgRole, content string) string {
	if content == "" {
		return ""
	}
	if !p.Enabled || p.Style == theme.StyleClean {
		return content
	}
	if p.Style == theme.StyleCapsule {
		return p.Paint("dim", "‹", false) + content + p.Paint("dim", "›", false)
	}
	bgSeq := fmt.Sprintf("\x1b[%sm", p.bgCode(bgRole))
	inner := strings.ReplaceAll(content, "\x1b[0m", "\x1b[0m"+bgSeq)
	if p.Style == theme.StylePowerline {
		capSeq := fmt.Sprintf("\x1b[%sm", p.fgCode(bgRole))
		return fmt.Sprintf("%s\uE0B6%s%s\x1b[0m%s\uE0B4\x1b[0m", capSeq, bgSeq, inner, capSeq)
	}
	return fmt.Sprintf("%s %s \x1b[0m", bgSeq, inner)
}

// RenderBar dibuja una barra continua fina (━/─ en color, █/░ en clean) con marcador de ritmo ┃ opcional.
func (p Painter) RenderBar(pct float64, barLen int, role string, paceFrac *float64) string {
	if barLen <= 0 {
		return ""
	}
	filled := int(math.Round((pct / 100.0) * float64(barLen)))
	if filled < 0 {
		filled = 0
	}
	if filled > barLen {
		filled = barLen
	}
	if !p.Enabled || p.Style == theme.StyleClean {
		return p.Paint(role, strings.Repeat("█", filled)+strings.Repeat("░", barLen-filled), false)
	}
	paceIdx := -1
	if paceFrac != nil && *paceFrac > 0 && *paceFrac < 1 && barLen >= 6 {
		paceIdx = int(math.Round(*paceFrac * float64(barLen)))
		if paceIdx < 0 {
			paceIdx = 0
		}
		if paceIdx >= barLen {
			paceIdx = barLen - 1
		}
	}
	var b strings.Builder
	for i := 0; i < barLen; i++ {
		switch {
		case i == paceIdx:
			r := "text"
			if filled < paceIdx {
				r = "warning"
			}
			b.WriteString(p.Paint(r, "┃", false))
		case i < filled:
			b.WriteString(p.Paint(role, "━", false))
		default:
			b.WriteString(p.Paint("dim", "─", false))
		}
	}
	return b.String()
}

// StripANSI quita secuencias ANSI de color.
func StripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

// VisibleWidth cuenta columnas visibles aproximadas en runas (sin códigos ANSI).
func VisibleWidth(s string) int {
	return utf8.RuneCountInString(StripANSI(s))
}

// Truncate recorta una cadena preservando secuencias ANSI y añadiendo "…" si excede width.
func Truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if VisibleWidth(s) <= width {
		return s
	}
	var out strings.Builder
	w := 0
	idxs := ansiPart.FindAllStringIndex(s, -1)
	pos := 0
	writeText := func(seg string) bool {
		for _, r := range seg {
			if w >= width-1 {
				out.WriteString("…\x1b[0m")
				return true
			}
			out.WriteRune(r)
			w++
		}
		return false
	}
	for _, idx := range idxs {
		if idx[0] > pos {
			if writeText(s[pos:idx[0]]) {
				return out.String()
			}
		}
		out.WriteString(s[idx[0]:idx[1]])
		pos = idx[1]
	}
	if pos < len(s) {
		writeText(s[pos:])
	}
	return out.String()
}

// PadRight recorta a width y rellena con espacios a la derecha.
func PadRight(s string, width int) string {
	t := Truncate(s, width)
	pad := width - VisibleWidth(t)
	if pad > 0 {
		return t + strings.Repeat(" ", pad)
	}
	return t
}
