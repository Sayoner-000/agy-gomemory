package theme

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Style define el acabado visual de los chips y barras en la terminal.
type Style string

const (
	StyleSurface   Style = "surface"
	StyleCapsule   Style = "capsule"
	StylePowerline Style = "powerline"
	StyleClean     Style = "clean"
)

// ValidStyle indica si el nombre corresponde a un estilo soportado.
func ValidStyle(s string) bool {
	switch Style(strings.ToLower(strings.TrimSpace(s))) {
	case StyleSurface, StyleCapsule, StylePowerline, StyleClean:
		return true
	default:
		return false
	}
}

// StyleInfo describe un estilo para el wizard y la ayuda.
type StyleInfo struct {
	Name        Style
	Label       string
	Description string
}

// Styles devuelve los estilos disponibles en orden recomendado.
func Styles() []StyleInfo {
	return []StyleInfo{
		{Name: StyleSurface, Label: "surface", Description: "chips 24-bit sin Nerd Font (defecto)"},
		{Name: StyleCapsule, Label: "capsule", Description: "cápsulas finas con acento estilo Claude"},
		{Name: StylePowerline, Label: "powerline", Description: "chips redondeados \uE0B6 \uE0B4 (requiere Nerd Font activa en tu terminal)"},
		{Name: StyleClean, Label: "clean", Description: "texto coloreado sin fondos (minimal / NO_COLOR)"},
	}
}

// Palette define los 16 roles de color del sistema visual (DESIGN.md).
type Palette struct {
	Abismo  string `json:"abismo"`
	Panel   string `json:"panel"`
	PanelHi string `json:"panel_hi"`
	LilaBg  string `json:"lila_bg"`
	WarnBg  string `json:"warn_bg"`
	ErrBg   string `json:"err_bg"`
	Lila    string `json:"lila"`
	Accent  string `json:"accent"`
	Cian    string `json:"cian"`
	Azur    string `json:"azur"`
	Violeta string `json:"violeta"`
	Text    string `json:"text"`
	Muted   string `json:"muted"`
	Dim     string `json:"dim"`
	Warning string `json:"warning"`
	Error   string `json:"error"`
}

// Color devuelve el hex asociado a un rol por nombre.
func (p Palette) Color(role string) string {
	switch role {
	case "abismo":
		return p.Abismo
	case "panel":
		return p.Panel
	case "panelHi", "panel_hi":
		return p.PanelHi
	case "lilaBg", "lila_bg":
		return p.LilaBg
	case "warnBg", "warn_bg":
		return p.WarnBg
	case "errBg", "err_bg":
		return p.ErrBg
	case "lila":
		return p.Lila
	case "accent":
		return p.Accent
	case "cian":
		return p.Cian
	case "azur":
		return p.Azur
	case "violeta":
		return p.Violeta
	case "text":
		return p.Text
	case "muted":
		return p.Muted
	case "dim":
		return p.Dim
	case "warning":
		return p.Warning
	case "error":
		return p.Error
	default:
		return p.Text
	}
}

// PresetInfo describe una paleta curada.
type PresetInfo struct {
	Name        string
	Label       string
	Description string
	Palette     Palette
}

var presets = []PresetInfo{
	{
		Name:        "gomemory",
		Label:       "gomemory",
		Description: "abismo + brillo cian + lila (identidad por defecto)",
		Palette: Palette{
			Abismo: "#061328", Panel: "#0c1f3d", PanelHi: "#132b52",
			LilaBg: "#231d47", WarnBg: "#332712", ErrBg: "#38161d",
			Lila: "#9d8cf0", Accent: "#22e3f7", Cian: "#06c1ee", Azur: "#2c8ff0",
			Violeta: "#6b56d4", Text: "#e5f4ff", Muted: "#91a9c5", Dim: "#53647e",
			Warning: "#f4c66b", Error: "#ff777f",
		},
	},
	{
		Name:        "claude",
		Label:       "claude",
		Description: "carbón cálido + terracota + ámbar (inspirado en agy-claude-style)",
		Palette: Palette{
			Abismo: "#1a1715", Panel: "#292421", PanelHi: "#362f2b",
			LilaBg: "#31243b", WarnBg: "#3a2b17", ErrBg: "#3d1c1e",
			Lila: "#c49bff", Accent: "#e07a5f", Cian: "#e6a96b", Azur: "#d97757",
			Violeta: "#9f7aea", Text: "#f5efe6", Muted: "#b8ada3", Dim: "#6e645c",
			Warning: "#f2c16b", Error: "#ff7b7b",
		},
	},
	{
		Name:        "tokyo",
		Label:       "tokyo",
		Description: "noche índigo + azul eléctrico + lavanda",
		Palette: Palette{
			Abismo: "#1a1b26", Panel: "#24283b", PanelHi: "#2f3549",
			LilaBg: "#2c2544", WarnBg: "#362c1c", ErrBg: "#3b1e28",
			Lila: "#bb9af7", Accent: "#7aa2f7", Cian: "#7dcfff", Azur: "#2ac3de",
			Violeta: "#9d7cd8", Text: "#c0caf5", Muted: "#9aa5ce", Dim: "#565f89",
			Warning: "#e0af68", Error: "#f7768e",
		},
	},
	{
		Name:        "nord",
		Label:       "nord",
		Description: "ártico + escarcha polar + aurora",
		Palette: Palette{
			Abismo: "#242933", Panel: "#2e3440", PanelHi: "#3b4252",
			LilaBg: "#362d3f", WarnBg: "#3d3321", ErrBg: "#3d2226",
			Lila: "#c5a3c7", Accent: "#88c0d0", Cian: "#8fbcbb", Azur: "#81a1c1",
			Violeta: "#b48ead", Text: "#eceff4", Muted: "#c0cad9", Dim: "#616e88",
			Warning: "#ebcb8b", Error: "#df7a84",
		},
	},
	{
		Name:        "catppuccin",
		Label:       "catppuccin",
		Description: "mocha suave + cielo + malva pastel",
		Palette: Palette{
			Abismo: "#1e1e2e", Panel: "#313244", PanelHi: "#45475a",
			LilaBg: "#322745", WarnBg: "#3b3221", ErrBg: "#3f202a",
			Lila: "#cba6f7", Accent: "#89dceb", Cian: "#89b4fa", Azur: "#74c7ec",
			Violeta: "#b4befe", Text: "#cdd6f4", Muted: "#a6adc8", Dim: "#6c7086",
			Warning: "#f9e2af", Error: "#f38ba8",
		},
	},
	{
		Name:        "rosepine",
		Label:       "rosepine",
		Description: "pino oscuro + rosa + espuma + iris",
		Palette: Palette{
			Abismo: "#191724", Panel: "#26233a", PanelHi: "#322e4a",
			LilaBg: "#31284a", WarnBg: "#3b2f21", ErrBg: "#3e1d2a",
			Lila: "#c4a7e7", Accent: "#ebbcba", Cian: "#9ccfd8", Azur: "#31748f",
			Violeta: "#907aa9", Text: "#e0def4", Muted: "#a8a3c2", Dim: "#6e6a86",
			Warning: "#f6c177", Error: "#eb6f92",
		},
	},
	{
		Name:        "dracula",
		Label:       "dracula",
		Description: "pizarra + cian neón + púrpura clásico",
		Palette: Palette{
			Abismo: "#1f202a", Panel: "#282a36", PanelHi: "#373a4c",
			LilaBg: "#32284a", WarnBg: "#3b361f", ErrBg: "#401c22",
			Lila: "#bd93f9", Accent: "#8be9fd", Cian: "#50fa7b", Azur: "#6272a4",
			Violeta: "#9b72cf", Text: "#f8f8f2", Muted: "#b0bad9", Dim: "#6272a4",
			Warning: "#f1fa8c", Error: "#ff6e6e",
		},
	},
	{
		Name:        "obsidian",
		Label:       "obsidian",
		Description: "grafito neutro + azul cristal + violeta",
		Palette: Palette{
			Abismo: "#0f1117", Panel: "#1b1f2a", PanelHi: "#262c3b",
			LilaBg: "#272140", WarnBg: "#362b14", ErrBg: "#3b1720",
			Lila: "#a78bfa", Accent: "#38bdf8", Cian: "#22d3ee", Azur: "#60a5fa",
			Violeta: "#8b5cf6", Text: "#f1f5f9", Muted: "#94a3b8", Dim: "#525e73",
			Warning: "#fbbf24", Error: "#fb7185",
		},
	},
	{
		Name:        "emerald",
		Label:       "emerald",
		Description: "bosque profundo + esmeralda + menta",
		Palette: Palette{
			Abismo: "#071a15", Panel: "#0e2c24", PanelHi: "#163d33",
			LilaBg: "#1f2542", WarnBg: "#362b14", ErrBg: "#3b1820",
			Lila: "#a78bfa", Accent: "#34d399", Cian: "#2dd4bf", Azur: "#10b981",
			Violeta: "#7c6ae6", Text: "#ecfdf5", Muted: "#94c9b8", Dim: "#477063",
			Warning: "#fbbf24", Error: "#fb7185",
		},
	},
}

// Presets devuelve una copia de todas las paletas curadas.
func Presets() []PresetInfo {
	out := make([]PresetInfo, len(presets))
	copy(out, presets)
	return out
}

// ValidPalette indica si el nombre existe como paleta integrada (o "custom").
func ValidPalette(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || n == "custom" {
		return true
	}
	for _, p := range presets {
		if p.Name == n {
			return true
		}
	}
	return false
}

var hexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// IsValidHex valida formato estricto #RRGGBB.
func IsValidHex(s string) bool {
	return hexRe.MatchString(strings.TrimSpace(s))
}

// Resolve devuelve la paleta base (gomemory por defecto) aplicando overrides custom.
func Resolve(name string, custom map[string]string) (Palette, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	base := presets[0].Palette
	if n != "" && n != "custom" {
		found := false
		for _, p := range presets {
			if p.Name == n {
				base = p.Palette
				found = true
				break
			}
		}
		if !found {
			return base, fmt.Errorf("paleta desconocida %q", name)
		}
	}
	for k, v := range custom {
		val := strings.TrimSpace(v)
		if val == "" {
			continue
		}
		if !IsValidHex(val) {
			return base, fmt.Errorf("color inválido para %q: %q (usa #RRGGBB)", k, v)
		}
		switch strings.ToLower(k) {
		case "abismo":
			base.Abismo = val
		case "panel":
			base.Panel = val
		case "panelhi", "panel_hi":
			base.PanelHi = val
		case "lilabg", "lila_bg":
			base.LilaBg = val
		case "warnbg", "warn_bg":
			base.WarnBg = val
		case "errbg", "err_bg":
			base.ErrBg = val
		case "lila":
			base.Lila = val
		case "accent":
			base.Accent = val
		case "cian":
			base.Cian = val
		case "azur":
			base.Azur = val
		case "violeta":
			base.Violeta = val
		case "text":
			base.Text = val
		case "muted":
			base.Muted = val
		case "dim":
			base.Dim = val
		case "warning":
			base.Warning = val
		case "error":
			base.Error = val
		}
	}
	return base, nil
}

// HexToRGB convierte "#RRGGBB" a sus 3 componentes RGB.
func HexToRGB(hex string) (uint8, uint8, uint8) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return 229, 244, 255
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 229, 244, 255
	}
	return uint8((n >> 16) & 255), uint8((n >> 8) & 255), uint8(n & 255)
}

func relLuminance(hex string) float64 {
	r, g, b := HexToRGB(hex)
	lin := func(c uint8) float64 {
		v := float64(c) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// ContrastRatio calcula la relación de contraste WCAG 2.1 entre dos colores hex.
func ContrastRatio(fgHex, bgHex string) float64 {
	l1 := relLuminance(fgHex)
	l2 := relLuminance(bgHex)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// CheckContrast comprueba que todos los roles de texto legible alcancen >= 4.5:1 sobre abismo.
func CheckContrast(p Palette) []string {
	roles := []struct {
		name string
		hex  string
	}{
		{"accent", p.Accent},
		{"cian", p.Cian},
		{"text", p.Text},
		{"muted", p.Muted},
		{"lila", p.Lila},
		{"warning", p.Warning},
		{"error", p.Error},
	}
	var warns []string
	for _, r := range roles {
		ratio := ContrastRatio(r.hex, p.Abismo)
		if ratio < 4.5 {
			warns = append(warns, fmt.Sprintf("%s (%s) sobre abismo (%s): %.2f:1 (< 4.5:1)", r.name, r.hex, p.Abismo, ratio))
		}
	}
	return warns
}
