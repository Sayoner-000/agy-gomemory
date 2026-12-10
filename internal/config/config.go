package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

const Version = "2.1.0"

// Preset controla la densidad inicial de widgets.
type Preset string

const (
	PresetCockpit Preset = "cockpit"
	PresetFocus   Preset = "focus"
	PresetStudio  Preset = "studio"
)

// Layout controla la disposición del cuadro inferior.
type Layout string

const (
	LayoutColumns Layout = "columns"
	LayoutStack   Layout = "stack"
)

// BarMode define qué muestra la barra principal.
type BarMode string

const (
	BarContext BarMode = "context"
	BarQuota   BarMode = "quota"
	BarBoth    BarMode = "both"
)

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

// ApplyEnv aplica variables AGY_GOMEMORY_* por encima del config cargado.
func (c *Config) ApplyEnv(getenv func(string) string) {
	if getenv == nil {
		getenv = os.Getenv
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

// Load lee config.json y aplica defaults para campos ausentes.
func Load(path string) (Config, error) {
	cfg := Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("leer config %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Default(), fmt.Errorf("parsear config %s: %w", path, err)
	}
	cfg.Normalize()
	return cfg, nil
}

// SaveAtomic escribe config.json de forma atómica (tmp + rename).
func SaveAtomic(path string, cfg Config) error {
	cfg.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("crear directorio config: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar config: %w", err)
	}
	data = append(data, '\n')
	tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("escribir config temporal: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renombrar config: %w", err)
	}
	return nil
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

// ResolvePaths calcula las rutas a partir de variables de entorno.
func ResolvePaths(getenv func(string) string) Paths {
	if getenv == nil {
		getenv = os.Getenv
	}
	home := getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	agyHome := getenv("AGY_HOME")
	if agyHome == "" {
		agyHome = filepath.Join(home, ".gemini", "antigravity-cli")
	}
	agyConfig := getenv("AGY_CONFIG_HOME")
	if agyConfig == "" {
		agyConfig = filepath.Join(home, ".gemini", "config")
	}
	installDir := filepath.Join(agyHome, "agy-gomemory")
	binName := "agy-gomemory"
	if filepath.Separator == '\\' {
		binName = "agy-gomemory.exe"
	}
	binDir := strings.TrimSpace(getenv("AGY_GOMEMORY_BIN_DIR"))
	if binDir == "" && strings.TrimSpace(getenv("HOME")) != "" {
		binDir = filepath.Join(getenv("HOME"), ".local", "bin")
	}
	binLink := ""
	if binDir != "" {
		binLink = filepath.Join(binDir, binName)
	}
	return Paths{
		AgyHome:       agyHome,
		AgyConfigHome: agyConfig,
		Settings:      filepath.Join(agyHome, "settings.json"),
		Hooks:         filepath.Join(agyConfig, "hooks.json"),
		MCPConfig:     filepath.Join(agyConfig, "mcp_config.json"),
		InstallDir:    installDir,
		Binary:        filepath.Join(installDir, binName),
		BinLink:       binLink,
		Config:        filepath.Join(installDir, "config.json"),
		State:         filepath.Join(installDir, "state.json"),
		Backup:        filepath.Join(installDir, "settings.backup.json"),
	}
}
