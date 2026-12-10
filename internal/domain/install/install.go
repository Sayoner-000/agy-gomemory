package install

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
)

const (
	HookKey         = "agy-gomemory-flow"
	DefaultScheme   = "tokyo night"
	ShellBlockStart = "# >>> agy-gomemory hide-email >>>"
	ShellBlockEnd   = "# <<< agy-gomemory hide-email <<<"
	ShimMarker      = "# agy-gomemory-shim"
	ShimRealName    = ".agy-real"
	// AgentArgv0 es el nombre de proceso (argv[0]) con el que deben verse el
	// wrapper y el agy real: multiplexores como herdr reconocen al agente por
	// ese nombre, y ".agy-real" o "agy-gomemory" no los reconoce.
	AgentArgv0 = "agy"
)

// Options controla la instalación de agy-gomemory.
type Options struct {
	Config        config.Config
	Scheme        string
	NoScheme      bool
	StackSet      bool
	Stack         bool
	SetupMCPs     []string // nombres a asegurar en mcp_config.json (ej. gomemory, codegraph)
	ApplySettings bool
	ApplyHooks    bool
	ApplyMCPs     bool
	ApplyShell    bool
	ApplyFonts    bool
	DryRun        bool
	SourceBinary  string
}

// DefaultOptions devuelve opciones estándar con todo habilitado.
func DefaultOptions(cfg config.Config) Options {
	return Options{
		Config:        cfg,
		SetupMCPs:     []string{"gomemory", "codegraph"},
		ApplySettings: true,
		ApplyHooks:    true,
		ApplyMCPs:     true,
		ApplyShell:    true,
		ApplyFonts:    true,
	}
}

// UninstallOptions controla la desinstalación.
type UninstallOptions struct {
	Full  bool
	Force bool
}

// PrevValue registra si una clave existía antes de instalar y su valor.
type PrevValue struct {
	Present bool `json:"present"`
	Value   any  `json:"value,omitempty"`
}

// HooksState registra el cambio aplicado en hooks.json.
type HooksState struct {
	Path     string    `json:"path"`
	Applied  any       `json:"applied"`
	Previous PrevValue `json:"previous"`
}

// MCPState registra los servidores añadidos por agy-gomemory en mcp_config.json.
type MCPState struct {
	Path  string   `json:"path"`
	Added []string `json:"added"`
}

// ShellState registra el bloque de función agy() gestionado en los perfiles de shell.
type ShellState struct {
	Path       string   `json:"path"`
	ExtraPaths []string `json:"extra_paths,omitempty"`
}

// ShimState registra el envoltorio transparente instalado sobre el binario agy.
type ShimState struct {
	Path     string `json:"path"`
	RealPath string `json:"real_path"`
}

// FontsState registra las fuentes Nerd Font instaladas por agy-gomemory.
type FontsState struct {
	Dir       string   `json:"dir"`
	Installed []string `json:"installed,omitempty"`
}

// State se persiste en state.json para permitir status y rollback exacto.
type State struct {
	Version      string               `json:"version"`
	InstalledAt  string               `json:"installedAt"`
	UpdatedAt    string               `json:"updatedAt"`
	SettingsPath string               `json:"settingsPath"`
	Applied      map[string]any       `json:"applied"`
	Previous     map[string]PrevValue `json:"previous"`
	Hooks        *HooksState          `json:"hooks,omitempty"`
	MCP          *MCPState            `json:"mcp,omitempty"`
	Shell        *ShellState          `json:"shell,omitempty"`
	Shim         *ShimState           `json:"shim,omitempty"`
	LinkPath     string               `json:"link_path,omitempty"`
	Fonts        *FontsState          `json:"fonts,omitempty"`
}

// QuoteArg escapa una ruta o argumento para shell POSIX entre comillas dobles.
func QuoteArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")
	return `"` + r.Replace(s) + `"`
}

// SameJSON compara dos valores por su representación JSON canónica.
func SameJSON(a, b any) bool {
	aj, err1 := json.Marshal(a)
	bj, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return reflect.DeepEqual(a, b)
	}
	return string(aj) == string(bj)
}

// HookGroup construye la configuración del grupo agy-gomemory-flow para hooks.json.
func HookGroup(binPath string) map[string]any {
	cmd := []any{
		map[string]any{
			"type":    "command",
			"command": QuoteArg(binPath) + " hook",
			"timeout": 5,
		},
	}
	return map[string]any{
		"enabled":       true,
		"PreInvocation": cmd,
		"PreToolUse":    []any{map[string]any{"hooks": cmd}},
		"PostToolUse":   []any{map[string]any{"hooks": cmd}},
		"Stop":          cmd,
	}
}

// ShellWrapperBlock devuelve el bloque gestionado para .zshrc / .bashrc.
func ShellWrapperBlock(binPath string) string {
	return ShellBlockStart + "\n" +
		"agy() {\n" +
		"  " + QuoteArg(binPath) + " run \"$@\"\n" +
		"}\n" +
		ShellBlockEnd
}

// StripShellBlock retira el bloque gestionado por agy-gomemory de un archivo de perfil de shell.
func StripShellBlock(content string) (string, bool) {
	startIdx := strings.Index(content, ShellBlockStart)
	if startIdx < 0 {
		return content, false
	}
	endIdx := strings.Index(content[startIdx:], ShellBlockEnd)
	if endIdx < 0 {
		return content, false
	}
	endPos := startIdx + endIdx + len(ShellBlockEnd)
	if endPos < len(content) && content[endPos] == '\n' {
		endPos++
	}
	before := content[:startIdx]
	after := content[endPos:]
	if strings.HasSuffix(before, "\n\n") && (after == "" || strings.HasPrefix(after, "\n")) {
		before = strings.TrimSuffix(before, "\n")
	}
	return before + after, true
}

// ShimScript genera el script POSIX transparente para ~/.local/bin/agy.
// El wrapper fija su propio argv[0] (ver AgentArgv0); en el respaldo sin
// wrapper se usa `exec -a` solo si el shell lo soporta (bash/zsh, no dash).
func ShimScript(binPath, realPath string) string {
	return "#!/bin/sh\n" +
		ShimMarker + "\n" +
		"if [ -x " + QuoteArg(binPath) + " ]; then\n" +
		"  exec " + QuoteArg(binPath) + " run --bin " + QuoteArg(realPath) + " \"$@\"\n" +
		"fi\n" +
		"if (exec -a " + AgentArgv0 + " true) 2>/dev/null; then\n" +
		"  exec -a " + AgentArgv0 + " " + QuoteArg(realPath) + " \"$@\"\n" +
		"fi\n" +
		"exec " + QuoteArg(realPath) + " \"$@\"\n"
}
