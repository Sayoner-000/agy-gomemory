package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	MaxSteps      = 50
	IdleVisible   = 15 * time.Minute
	PruneAfter    = 24 * time.Hour
	DefaultLoopTh = 3
)

// Step representa una llamada a herramienta dentro de un turno.
type Step struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Summary    string `json:"summary,omitempty"`
	Detail     string `json:"detail,omitempty"`
	Sub        bool   `json:"sub,omitempty"`
	Status     string `json:"status"` // "running" | "done" | "error" | "stopped"
	StartedAt  int64  `json:"startedAt"`
	DurationMs *int64 `json:"durationMs,omitempty"`
}

// Turn almacena el estado del turno actual o reciente.
type Turn struct {
	ID                string `json:"id"`
	Cwd               string `json:"cwd"`
	TurnStartedAt     int64  `json:"turnStartedAt"`
	UpdatedAt         int64  `json:"updatedAt"`
	FinishedAt        *int64 `json:"finishedAt"`
	State             string `json:"state"` // "thinking" | "tool" | "idle"
	Prompt            string `json:"prompt,omitempty"`
	Steps             []Step `json:"steps"`
	ConsecutiveErrors int    `json:"consecutiveErrors,omitempty"`
	LastErrorTool     string `json:"lastErrorTool,omitempty"`
	LoopWarning       string `json:"loopWarning,omitempty"`
	LastClarifyKey    string `json:"lastClarifyKey,omitempty"`
	PlanDone          int    `json:"planDone,omitempty"`
	PlanTotal         int    `json:"planTotal,omitempty"`
}

// Event es el payload JSON que agy envía por stdin a los hooks.
type Event struct {
	HookEventName      string         `json:"hookEventName"`
	ConversationID     string         `json:"conversationId"`
	RootConversationID string         `json:"rootConversationId"`
	Cwd                string         `json:"cwd"`
	WorkspacePaths     []string       `json:"workspacePaths"`
	InvocationNum      *int           `json:"invocationNum"`
	LastUserInput      string         `json:"lastUserInput"`
	Error              any            `json:"error"`
	ToolCall           *ToolCallEvent `json:"toolCall"`
}

// ToolCallEvent describe la herramienta invocada.
type ToolCallEvent struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

var unsafeIDRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// SafeID sanitiza el identificador de conversación para nombre de archivo.
func SafeID(id string) string {
	s := unsafeIDRe.ReplaceAllString(id, "")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// Dir devuelve el directorio temporal de estado de flujos.
func Dir(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if d := strings.TrimSpace(getenv("AGY_GOMEMORY_FLOW_DIR")); d != "" {
		return d
	}
	return filepath.Join(os.TempDir(), "agy-gomemory", "flow")
}

// FilePath devuelve la ruta del archivo JSON de estado de una conversación.
func FilePath(id string, getenv func(string) string) string {
	return filepath.Join(Dir(getenv), SafeID(id)+".json")
}

func shortPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	parts := strings.Split(p, "/")
	var clean []string
	for _, part := range parts {
		if part != "" {
			clean = append(clean, part)
		}
	}
	if len(clean) <= 2 {
		return strings.Join(clean, "/")
	}
	return strings.Join(clean[len(clean)-2:], "/")
}

func strArg(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return ""
}

// Describe extrae resumen y detalle legible de un ToolCallEvent.
func Describe(tc *ToolCallEvent) (summary, detail string) {
	if tc == nil || tc.Args == nil {
		return "", ""
	}
	a := tc.Args
	summary = strArg(a, "toolSummary")
	server := strArg(a, "ServerName", "serverName")
	tool := strArg(a, "ToolName", "toolName")
	cmd := strArg(a, "CommandLine")
	target := strArg(a, "TargetFile", "AbsolutePath", "FilePath", "Path", "DirectoryPath", "SearchPath", "SearchDirectory")
	query := strArg(a, "Query", "Pattern")
	rawURL := strArg(a, "Url")

	switch {
	case server != "" || tool != "":
		var parts []string
		if server != "" {
			parts = append(parts, server)
		}
		if tool != "" {
			parts = append(parts, tool)
		}
		detail = strings.Join(parts, " · ")
	case cmd != "":
		detail = strings.Join(strings.Fields(cmd), " ")
	case target != "":
		detail = shortPath(target)
	case query != "":
		detail = `"` + query + `"`
	case rawURL != "":
		if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
			detail = u.Host
		} else {
			detail = rawURL
		}
	}
	return summary, detail
}

// ApplyEvent actualiza el estado del turno con un evento de hook y detecta bucles de error.
func ApplyEvent(turn *Turn, ev Event, nowMs int64, loopThreshold int) *Turn {
	if loopThreshold <= 0 {
		loopThreshold = DefaultLoopTh
	}
	root := ev.RootConversationID
	if root == "" {
		root = ev.ConversationID
	}
	isRoot := ev.RootConversationID == "" || ev.ConversationID == ev.RootConversationID

	startsTurn := ev.HookEventName == "PreInvocation" && isRoot && ev.InvocationNum != nil && *ev.InvocationNum == 0
	if turn == nil || startsTurn || (turn.FinishedAt != nil && ev.HookEventName != "Stop") {
		if ev.HookEventName == "Stop" || ev.HookEventName == "PostToolUse" {
			return turn
		}
		prompt := ev.LastUserInput
		if len(prompt) > 200 {
			prompt = prompt[:200]
		}
		prevClarify := ""
		if turn != nil {
			prevClarify = turn.LastClarifyKey
		}
		turn = &Turn{
			ID:             root,
			Cwd:            ev.Cwd,
			TurnStartedAt:  nowMs,
			UpdatedAt:      nowMs,
			State:          "thinking",
			Prompt:         prompt,
			Steps:          []Step{},
			LastClarifyKey: prevClarify,
		}
	}

	switch ev.HookEventName {
	case "PreInvocation":
		turn.State = "thinking"

	case "PreToolUse":
		tc := ev.ToolCall
		if tc == nil {
			tc = &ToolCallEvent{}
		}
		id := tc.ID
		if id == "" {
			id = fmt.Sprintf("paso-%d", len(turn.Steps)+1)
		}
		name := tc.Name
		if name == "" {
			name = "herramienta"
		}
		summary, detail := Describe(tc)
		if name == "update_steps" {
			if done, total, ok := parseUpdateSteps(tc.Args); ok {
				turn.PlanDone = done
				turn.PlanTotal = total
			}
		}
		turn.Steps = append(turn.Steps, Step{
			ID:        id,
			Name:      name,
			Summary:   summary,
			Detail:    detail,
			Sub:       !isRoot,
			Status:    "running",
			StartedAt: nowMs,
		})
		if len(turn.Steps) > MaxSteps {
			turn.Steps = turn.Steps[len(turn.Steps)-MaxSteps:]
		}
		turn.State = "tool"

	case "PostToolUse":
		var id string
		if ev.ToolCall != nil {
			id = ev.ToolCall.ID
		}
		var matched *Step
		for i := len(turn.Steps) - 1; i >= 0; i-- {
			if turn.Steps[i].Status == "running" && (id == "" || turn.Steps[i].ID == id) {
				matched = &turn.Steps[i]
				break
			}
		}
		if matched != nil {
			hasErr := isTruthyError(ev.Error)
			if hasErr {
				matched.Status = "error"
				if turn.LastErrorTool == matched.Name {
					turn.ConsecutiveErrors++
				} else {
					turn.LastErrorTool = matched.Name
					turn.ConsecutiveErrors = 1
				}
				if turn.ConsecutiveErrors >= loopThreshold {
					turn.LoopWarning = fmt.Sprintf("%s (%d×)", matched.Name, turn.ConsecutiveErrors)
				}
			} else {
				matched.Status = "done"
				turn.ConsecutiveErrors = 0
				turn.LastErrorTool = ""
				turn.LoopWarning = ""
			}
			dur := nowMs - matched.StartedAt
			if dur < 0 {
				dur = 0
			}
			matched.DurationMs = &dur
		}
		anyRunning := false
		for _, s := range turn.Steps {
			if s.Status == "running" {
				anyRunning = true
				break
			}
		}
		if anyRunning {
			turn.State = "tool"
		} else {
			turn.State = "thinking"
		}

	case "Stop":
		if isRoot {
			for i := range turn.Steps {
				if turn.Steps[i].Status == "running" {
					turn.Steps[i].Status = "stopped"
					dur := nowMs - turn.Steps[i].StartedAt
					if dur < 0 {
						dur = 0
					}
					turn.Steps[i].DurationMs = &dur
				}
			}
			turn.State = "idle"
			fin := nowMs
			turn.FinishedAt = &fin
		}
	}

	turn.UpdatedAt = nowMs
	return turn
}

func parseUpdateSteps(args map[string]any) (done, total int, ok bool) {
	if args == nil {
		return 0, 0, false
	}
	raw, exists := args["steps"]
	if !exists || raw == nil {
		return 0, 0, false
	}
	list, isSlice := raw.([]any)
	if !isSlice || len(list) == 0 {
		return 0, 0, false
	}
	for _, item := range list {
		m, isMap := item.(map[string]any)
		if !isMap {
			continue
		}
		total++
		if st, _ := m["status"].(string); strings.EqualFold(strings.TrimSpace(st), "done") {
			done++
		}
	}
	return done, total, total > 0
}

func isTruthyError(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.TrimSpace(x) != ""
	default:
		return true
	}
}

// ReadTurn lee un archivo de turno si existe.
func ReadTurn(_ context.Context, file string) *Turn {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var t Turn
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil
	}
	return &t
}

// WriteTurnAtomic guarda el turno con escritura atómica.
func WriteTurnAtomic(_ context.Context, file string, turn *Turn) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("crear directorio flow: %w", err)
	}
	data, err := json.Marshal(turn)
	if err != nil {
		return fmt.Errorf("serializar turno: %w", err)
	}
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("escribir turno temporal: %w", err)
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renombrar turno: %w", err)
	}
	return nil
}

// Prune elimina archivos de turnos con más de PruneAfter de antigüedad.
func Prune(_ context.Context, dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if info, err := e.Info(); err == nil {
			if now.Sub(info.ModTime()) > PruneAfter {
				_ = os.Remove(p)
			}
		}
	}
}

// Load carga el turno por conversationId o el más reciente del cwd.
func Load(ctx context.Context, conversationID, cwd string, nowMs int64, getenv func(string) string) *Turn {
	if sid := SafeID(conversationID); sid != "" {
		return ReadTurn(ctx, FilePath(sid, getenv))
	}
	dir := Dir(getenv)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var best *Turn
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		t := ReadTurn(ctx, filepath.Join(dir, e.Name()))
		if t == nil {
			continue
		}
		if cwd != "" && t.Cwd != "" && t.Cwd != cwd {
			continue
		}
		if best == nil || t.UpdatedAt > best.UpdatedAt {
			best = t
		}
	}
	if best != nil && nowMs-best.UpdatedAt < IdleVisible.Milliseconds() {
		return best
	}
	return nil
}
