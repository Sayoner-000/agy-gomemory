package render

import (
	"encoding/json"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// InputData representa el JSON que agy pasa por stdin a statusline.
type InputData struct {
	Cwd                     string                  `json:"cwd"`
	ConversationID          string                  `json:"conversation_id"`
	ConversationIDCamel     string                  `json:"conversationId"`
	SessionID               string                  `json:"session_id"`
	TerminalWidth           *int                    `json:"terminal_width"`
	Exceeds200kTokens       bool                    `json:"exceeds_200k_tokens"`
	EstimatedCostUSD        *float64                `json:"estimated_cost_usd"`
	Cost                    json.RawMessage         `json:"cost"`
	Model                   *ModelInfo              `json:"model"`
	ContextWindow           *ContextWindow          `json:"context_window"`
	Quota                   map[string]*QuotaBucket `json:"quota"`
	VCS                     *VCSInfo                `json:"vcs"`
	Workspace               *WorkspaceInfo          `json:"workspace"`
	CycleMode               string                  `json:"cycle_mode"`
	Sandbox                 *SandboxInfo            `json:"sandbox"`
	Vim                     *VimInfo                `json:"vim"`
	ArtifactCount           *int                    `json:"artifact_count"`
	ToolConfirmationPending bool                    `json:"tool_confirmation_pending"`
	AgentState              string                  `json:"agent_state"`
	Subagents               []SubagentInfo          `json:"subagents"`
	TaskCount               *int                    `json:"task_count"`
	PendingInputCount       *int                    `json:"pending_input_count"`
	MCPServersSnake         []any                   `json:"mcp_servers"`
	MCPServersCamel         []any                   `json:"mcpServers"`
	MCPShort                []any                   `json:"mcp"`
}

// ModelInfo describe el modelo activo.
type ModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Effort      string `json:"effort"`
}

// ContextWindow contiene uso de tokens y ventana de contexto.
type ContextWindow struct {
	ContextWindowSize *float64      `json:"context_window_size"`
	TotalInputTokens  *float64      `json:"total_input_tokens"`
	TotalOutputTokens *float64      `json:"total_output_tokens"`
	UsedPercentage    *float64      `json:"used_percentage"`
	CurrentUsage      *CurrentUsage `json:"current_usage"`
}

// CurrentUsage contiene contadores de la última petición.
type CurrentUsage struct {
	InputTokens              *float64 `json:"input_tokens"`
	CacheReadInputTokens     *float64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens *float64 `json:"cache_creation_input_tokens"`
}

// QuotaBucket representa un cubo de cuota (5h o semanal).
type QuotaBucket struct {
	RemainingFraction *float64 `json:"remaining_fraction"`
	ResetInSeconds    *float64 `json:"reset_in_seconds"`
	ResetTime         string   `json:"reset_time"`
	Disabled          bool     `json:"disabled"`
}

// VCSInfo describe estado git provisto por agy.
type VCSInfo struct {
	Type          string `json:"type"`
	Branch        string `json:"branch"`
	CurrentBranch string `json:"current_branch"`
	Dirty         *bool  `json:"dirty"`
}

// WorkspaceInfo describe el directorio actual del workspace.
type WorkspaceInfo struct {
	CurrentDir string `json:"current_dir"`
}

// SandboxInfo describe si hay sandbox activo.
type SandboxInfo struct {
	Enabled      bool  `json:"enabled"`
	AllowNetwork *bool `json:"allow_network"`
}

// VimInfo describe modo vim.
type VimInfo struct {
	Mode string `json:"mode"`
}

// SubagentInfo describe un subagente en curso.
type SubagentInfo struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

// HCDInfo resume la unidad HCD activa obtenida desde mem.
type HCDInfo struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Extras reúne datos calculados externamente (git, HCD y MCPs).
type Extras struct {
	Branch string       `json:"branch"`
	Dirty  bool         `json:"dirty"`
	HCD    *HCDInfo     `json:"hcd,omitempty"`
	MCPs   []mcp.Server `json:"mcps"`
}

// Options controla el renderizado de la barra.
type Options struct {
	Config  config.Config
	Palette theme.Palette
	Color   bool
	Width   int
	Now     time.Time
}

// RawMCPs devuelve la lista cruda de MCPs enviada por agy en stdin, si existe.
func (d InputData) RawMCPs() []any {
	if len(d.MCPServersSnake) > 0 {
		return d.MCPServersSnake
	}
	if len(d.MCPServersCamel) > 0 {
		return d.MCPServersCamel
	}
	return d.MCPShort
}

// SampleData devuelve datos realistas para preview y el wizard interactivo.
func SampleData(width int, now time.Time) (InputData, Extras, *flow.Turn) {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	b := func(v bool) *bool { return &v }
	d1, d2, d3, d4 := int64(310), int64(820), int64(4100), int64(650)
	nowMs := now.UnixMilli()

	data := InputData{
		TerminalWidth: i(width),
		Model:         &ModelInfo{ID: "Gemini 4 Neon (Medium)", DisplayName: "Gemini 4 Neon (Medium)", Effort: "medium"},
		ContextWindow: &ContextWindow{
			TotalInputTokens:  f(184200),
			TotalOutputTokens: f(12400),
			ContextWindowSize: f(1048576),
			UsedPercentage:    f(18),
			CurrentUsage: &CurrentUsage{
				InputTokens:              f(6200),
				CacheReadInputTokens:     f(98400),
				CacheCreationInputTokens: f(0),
			},
		},
		Cost: json.RawMessage(`{"total_usd":0.1234,"estimated":true}`),
		Quota: map[string]*QuotaBucket{
			"3p-5h":         {RemainingFraction: f(1)},
			"3p-weekly":     {RemainingFraction: f(1)},
			"gemini-5h":     {RemainingFraction: f(0.8041), ResetInSeconds: f(15900)},
			"gemini-weekly": {RemainingFraction: f(0.9517), ResetInSeconds: f(602700)},
		},
		VCS:               &VCSInfo{Type: "git", Dirty: b(true)},
		CycleMode:         "plan",
		Sandbox:           &SandboxInfo{Enabled: true, AllowNetwork: b(true)},
		ArtifactCount:     i(2),
		Subagents:         []SubagentInfo{{Name: "research", Role: "research", Status: "running"}},
		PendingInputCount: i(1),
	}
	extras := Extras{
		Branch: "main",
		Dirty:  true,
		HCD:    &HCDInfo{ID: "HCD-098", Kind: "fix", Stage: "implement", Done: 2, Total: 5},
		MCPs: []mcp.Server{
			{Name: "codegraph", Status: "connected", Tools: 1},
			{Name: "context7", Status: "connected", Tools: 2},
			{Name: "gomemory", Status: "connected", Tools: 33},
		},
	}
	turn := &flow.Turn{
		ID:            "preview",
		TurnStartedAt: nowMs - 14200,
		UpdatedAt:     nowMs,
		State:         "tool",
		Steps: []flow.Step{
			{ID: "1", Name: "read_file", Summary: "Leer configuración", Detail: "internal/config.go", Status: "done", DurationMs: &d1},
			{ID: "2", Name: "codegraph_explore", Summary: "Explorar grafo", Detail: "codegraph · codegraph_explore", Status: "done", DurationMs: &d2},
			{ID: "3", Name: "run_command", Summary: "Ejecutar pruebas", Detail: "go test -race ./...", Status: "error", DurationMs: &d3},
			{ID: "4", Name: "edit_file", Summary: "Ajustar renderizado", Detail: "internal/render.go", Status: "done", DurationMs: &d4},
			{ID: "5", Name: "run_command", Summary: "Repetir pruebas", Detail: "go test -race ./...", Status: "running", StartedAt: nowMs - 2300},
		},
	}
	return data, extras, turn
}
