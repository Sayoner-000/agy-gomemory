package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

const Version = "2.4.0"

// Preset controla la densidad inicial de widgets.
type Preset string

const (
	PresetCockpit Preset = "cockpit"
	PresetFocus   Preset = "focus"
	PresetStudio  Preset = "studio"
)

// ValidPreset indica si p es un preset soportado.
func ValidPreset(p string) bool {
	switch Preset(strings.ToLower(strings.TrimSpace(p))) {
	case PresetCockpit, PresetFocus, PresetStudio:
		return true
	default:
		return false
	}
}

// Layout controla la disposición del cuadro inferior.
type Layout string

const (
	LayoutColumns Layout = "columns"
	LayoutStack   Layout = "stack"
)

// ValidLayout indica si l es un layout soportado.
func ValidLayout(l string) bool {
	switch Layout(strings.ToLower(strings.TrimSpace(l))) {
	case LayoutColumns, LayoutStack:
		return true
	default:
		return false
	}
}

// BarMode define qué muestra la barra principal.
type BarMode string

const (
	BarContext BarMode = "context"
	BarQuota   BarMode = "quota"
	BarBoth    BarMode = "both"
)

// ValidBarMode indica si m es un modo de barra soportado.
func ValidBarMode(m string) bool {
	switch BarMode(strings.ToLower(strings.TrimSpace(m))) {
	case BarContext, BarQuota, BarBoth:
		return true
	default:
		return false
	}
}

// Config representa la configuración persistida de agy-gomemory.
type Config struct {
	Version              string            `json:"version"`
	Palette              string            `json:"palette"`
	CustomTheme          map[string]string `json:"custom_theme,omitempty"`
	Style                theme.Style       `json:"style"`
	Preset               Preset            `json:"preset"`
	Layout               Layout            `json:"layout"`
	Brand                string            `json:"brand"`
	BarMode              BarMode           `json:"bar_mode"`
	Panel                bool              `json:"panel"`
	MCP                  bool              `json:"mcp"`
	Flow                 bool              `json:"flow"`
	FlowSteps            int               `json:"flow_steps"`
	ShowCost             bool              `json:"show_cost"`
	ShowCache            bool              `json:"show_cache"`
	ShowHCD              bool              `json:"show_hcd"`
	ShowSessionMeta      bool              `json:"show_session_meta"`
	LoopBreaker          bool              `json:"loop_breaker"`
	LoopBreakerThreshold int               `json:"loop_breaker_threshold"`
	StackWithDefault     bool              `json:"stack_with_default"`
	HideEmail            bool              `json:"hide_email"`
	HideEmailMask        string            `json:"hide_email_mask,omitempty"`
	HideEmails           []string          `json:"hide_emails,omitempty"`
	ConfirmBox           bool              `json:"confirm_box"`
	ConfirmHotkey        string            `json:"confirm_hotkey,omitempty"`
	AutoHCDClarify       bool              `json:"auto_hcd_clarify"`
	MemPath              string            `json:"mem_path,omitempty"`
	CodegraphPath        string            `json:"codegraph_path,omitempty"`
	GitPath              string            `json:"git_path,omitempty"`
}

// Paths contiene las rutas estándar de agy y agy-gomemory.
type Paths struct {
	AgyHome       string
	AgyConfigHome string
	Settings      string
	Hooks         string
	MCPConfig     string
	InstallDir    string
	Binary        string
	BinLink       string
	Config        string
	State         string
	Backup        string
}

// Default devuelve la configuración estándar (identidad gomemory + preset cockpit).
func Default() Config {
	return Config{
		Version:              Version,
		Palette:              "gomemory",
		Style:                theme.StyleSurface,
		Preset:               PresetCockpit,
		Layout:               LayoutColumns,
		Brand:                "mem",
		BarMode:              BarContext,
		Panel:                true,
		MCP:                  true,
		Flow:                 true,
		FlowSteps:            3,
		ShowCost:             true,
		ShowCache:            true,
		ShowHCD:              true,
		ShowSessionMeta:      true,
		LoopBreaker:          true,
		LoopBreakerThreshold: 3,
		StackWithDefault:     false,
		HideEmail:            true,
		ConfirmBox:           false,
		ConfirmHotkey:        "",
		AutoHCDClarify:       true,
	}
}

// ApplyPreset ajusta los toggles según el preset elegido.
func (c *Config) ApplyPreset(p Preset) {
	c.Preset = p
	switch p {
	case PresetFocus:
		c.Panel = false
		c.MCP = true
		c.Flow = true
		c.FlowSteps = 2
		c.ShowCost = true
		c.ShowCache = false
		c.ShowHCD = true
		c.ShowSessionMeta = false
		c.LoopBreaker = true
	case PresetStudio:
		c.Panel = true
		c.MCP = true
		c.Flow = true
		c.FlowSteps = 5
		c.ShowCost = true
		c.ShowCache = true
		c.ShowHCD = true
		c.ShowSessionMeta = true
		c.LoopBreaker = true
	default:
		c.Preset = PresetCockpit
		c.Panel = true
		c.MCP = true
		c.Flow = true
		c.FlowSteps = 3
		c.ShowCost = true
		c.ShowCache = true
		c.ShowHCD = true
		c.ShowSessionMeta = true
		c.LoopBreaker = true
	}
}

// Normalize asegura valores válidos tras leer JSON parcial o antiguo.
func (c *Config) Normalize() {
	if c.Version == "" {
		c.Version = Version
	}
	if !theme.ValidPalette(c.Palette) || c.Palette == "" {
		c.Palette = "gomemory"
	}
	if !theme.ValidStyle(string(c.Style)) {
		c.Style = theme.StyleSurface
	}
	if c.Layout != LayoutColumns && c.Layout != LayoutStack {
		c.Layout = LayoutColumns
	}
	if c.Preset != PresetCockpit && c.Preset != PresetFocus && c.Preset != PresetStudio {
		c.Preset = PresetCockpit
	}
	if c.BarMode != BarContext && c.BarMode != BarQuota && c.BarMode != BarBoth {
		c.BarMode = BarContext
	}
	if strings.TrimSpace(c.Brand) == "" || strings.TrimSpace(c.Brand) == "⟦mem⟧" {
		c.Brand = "mem"
	}
	if c.FlowSteps < 0 {
		c.FlowSteps = 0
	}
	if c.FlowSteps > 8 {
		c.FlowSteps = 8
	}
	if c.LoopBreakerThreshold <= 0 {
		c.LoopBreakerThreshold = 3
	}
	if len(c.HideEmails) > 0 {
		var clean []string
		for _, e := range c.HideEmails {
			if e = strings.TrimSpace(e); e != "" {
				clean = append(clean, e)
			}
		}
		c.HideEmails = clean
	}
	c.ConfirmHotkey = strings.ToLower(strings.TrimSpace(c.ConfirmHotkey))
}

// Validate verifica explícitamente la validez de los campos de configuración.
func (c Config) Validate() error {
	if !theme.ValidPalette(c.Palette) {
		return fmt.Errorf("paleta desconocida %q", c.Palette)
	}
	if !theme.ValidStyle(string(c.Style)) {
		return fmt.Errorf("estilo desconocido %q", c.Style)
	}
	if !ValidLayout(string(c.Layout)) {
		return fmt.Errorf("layout desconocido %q (usa columns o stack)", c.Layout)
	}
	if !ValidPreset(string(c.Preset)) {
		return fmt.Errorf("preset desconocido %q (usa cockpit, focus o studio)", c.Preset)
	}
	if !ValidBarMode(string(c.BarMode)) {
		return fmt.Errorf("bar_mode desconocido %q (usa context, quota o both)", c.BarMode)
	}
	if c.FlowSteps < 0 || c.FlowSteps > 8 {
		return fmt.Errorf("flow_steps fuera de rango (%d): usa 0..8", c.FlowSteps)
	}
	if _, err := theme.Resolve(c.Palette, c.CustomTheme); err != nil {
		return err
	}
	return nil
}

// ApplyEnv aplica variables AGY_GOMEMORY_* por encima del config cargado.
func (c *Config) ApplyEnv(getenv func(string) string) {
	if getenv == nil {
		return
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_PALETTE")); v != "" && theme.ValidPalette(v) {
		c.Palette = strings.ToLower(v)
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_STYLE")); v != "" && theme.ValidStyle(v) {
		c.Style = theme.Style(strings.ToLower(v))
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_LAYOUT")); v == string(LayoutColumns) || v == string(LayoutStack) {
		c.Layout = Layout(v)
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_PRESET")); v == string(PresetFocus) || v == string(PresetCockpit) || v == string(PresetStudio) {
		c.ApplyPreset(Preset(v))
	}
	if v := getenv("AGY_GOMEMORY_PANEL"); v == "0" || v == "1" {
		c.Panel = v == "1"
	}
	if v := getenv("AGY_GOMEMORY_MCP"); v == "0" || v == "1" {
		c.MCP = v == "1"
	}
	if v := getenv("AGY_GOMEMORY_FLOW"); v == "0" || v == "1" {
		c.Flow = v == "1"
	}
	if v := getenv("AGY_GOMEMORY_STEPS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.FlowSteps = n
		}
	}
	if v := getenv("AGY_GOMEMORY_NO_MEM"); v == "1" {
		c.ShowHCD = false
	}
	if v := getenv("AGY_GOMEMORY_HIDE_EMAIL"); v == "0" || v == "1" {
		c.HideEmail = v == "1"
	}
	if v := getenv("AGY_GOMEMORY_HIDE_EMAIL_MASK"); v != "" {
		c.HideEmailMask = v
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_HIDE_EMAILS")); v != "" {
		var list []string
		for _, e := range strings.Split(v, ",") {
			if e = strings.TrimSpace(e); e != "" {
				list = append(list, e)
			}
		}
		c.HideEmails = list
	}
	if v := getenv("AGY_GOMEMORY_CONFIRM_BOX"); v == "0" || v == "1" {
		c.ConfirmBox = v == "1"
	}
	if v := strings.TrimSpace(getenv("AGY_GOMEMORY_CONFIRM_HOTKEY")); v != "" {
		c.ConfirmHotkey = v
	}
	if v := getenv("AGY_GOMEMORY_AUTO_HCD_CLARIFY"); v == "0" || v == "1" {
		c.AutoHCDClarify = v == "1"
	}
	c.Normalize()
}
