package fakes

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

// Env simula ports.EnvPort en memoria.
type Env struct {
	Vars map[string]string
	Cwd  string
}

func (e *Env) Getenv(key string) string {
	if e == nil || e.Vars == nil {
		return ""
	}
	return e.Vars[key]
}

func (e *Env) Getwd() (string, error) {
	if e == nil || e.Cwd == "" {
		return "/workspace", nil
	}
	return e.Cwd, nil
}

// Clock simula ports.ClockPort con instante fijo.
type Clock struct {
	Current time.Time
}

func (c Clock) Now() time.Time {
	if c.Current.IsZero() {
		return time.Unix(1700000000, 0).UTC()
	}
	return c.Current
}

// PathResolver simula ports.PathResolverPort.
type PathResolver struct {
	Paths   config.Paths
	ShellRC string
	FlowD   string
	TmpD    string
}

func (p *PathResolver) Resolve() config.Paths  { return p.Paths }
func (p *PathResolver) ResolveShellRC() string { return p.ShellRC }
func (p *PathResolver) FlowDir() string        { return p.FlowD }
func (p *PathResolver) FlowFilePath(id string) string {
	return p.FlowD + "/" + flow.SafeID(id) + ".json"
}
func (p *PathResolver) TempDir() string { return p.TmpD }

// ConfigRepo simula ports.ConfigRepository en memoria.
type ConfigRepo struct {
	Cfg     config.Config
	LoadErr error
	SaveErr error
	Saved   bool
}

func (r *ConfigRepo) Load(_ context.Context, _ string) (config.Config, error) {
	if r.LoadErr != nil {
		return config.Default(), r.LoadErr
	}
	if r.Cfg.Version == "" {
		return config.Default(), nil
	}
	return r.Cfg, nil
}

func (r *ConfigRepo) Save(_ context.Context, _ string, cfg config.Config) error {
	if r.SaveErr != nil {
		return r.SaveErr
	}
	r.Cfg = cfg
	r.Saved = true
	return nil
}

// TurnRepo simula ports.TurnRepository en memoria.
type TurnRepo struct {
	Turns  map[string]*flow.Turn
	Pruned bool
}

func (r *TurnRepo) Read(_ context.Context, file string) *flow.Turn {
	if r.Turns == nil {
		return nil
	}
	return r.Turns[file]
}

func (r *TurnRepo) Write(_ context.Context, file string, turn *flow.Turn) error {
	if r.Turns == nil {
		r.Turns = map[string]*flow.Turn{}
	}
	r.Turns[file] = turn
	return nil
}

func (r *TurnRepo) LoadRecent(_ context.Context, convID, _ string, _ int64) *flow.Turn {
	for k, v := range r.Turns {
		if convID == "" || strings.Contains(k, flow.SafeID(convID)) {
			return v
		}
	}
	return nil
}

func (r *TurnRepo) Prune(_ context.Context, _ string, _ time.Time) {
	r.Pruned = true
}

// HCDQuery simula ports.HCDQueryPort.
type HCDQuery struct {
	Clarify flow.HCDClarifyState
	Status  *render.HCDInfo
}

func (h *HCDQuery) QueryClarify(_ context.Context, _, _ string) flow.HCDClarifyState {
	return h.Clarify
}
func (h *HCDQuery) QueryStatus(_ context.Context, _, _ string) *render.HCDInfo { return h.Status }

// VCS simula ports.VCSPort.
type VCS struct {
	Branch string
	Dirty  bool
}

func (v *VCS) BranchAndDirty(_ context.Context, _, _ string) (string, bool) { return v.Branch, v.Dirty }

// ExtrasCache simula ports.ExtrasCachePort.
type ExtrasCache struct {
	Data        map[string]render.Extras
	Invalidated []string
}

func (c *ExtrasCache) Get(_ context.Context, cwd string, _ int64) (render.Extras, bool) {
	if c.Data == nil {
		return render.Extras{}, false
	}
	v, ok := c.Data[cwd]
	return v, ok
}

func (c *ExtrasCache) Put(_ context.Context, cwd string, _ int64, extras render.Extras) error {
	if c.Data == nil {
		c.Data = map[string]render.Extras{}
	}
	c.Data[cwd] = extras
	return nil
}

func (c *ExtrasCache) Invalidate(_ context.Context, cwd string) {
	c.Invalidated = append(c.Invalidated, cwd)
	delete(c.Data, cwd)
}

// MCPDiscovery simula ports.MCPDiscoveryPort.
type MCPDiscovery struct {
	Servers []mcp.Server
	Report  mcp.DiagnosticReport
	Removed []string
}

func (m *MCPDiscovery) Discover(_ context.Context, _ string, stdinRaw []any) []mcp.Server {
	if parsed := mcp.ParseStdinServers(stdinRaw); len(parsed) > 0 {
		return parsed
	}
	return m.Servers
}

func (m *MCPDiscovery) Diagnose(_ context.Context) mcp.DiagnosticReport { return m.Report }
func (m *MCPDiscovery) RemoveDir(_ context.Context, path string) error {
	m.Removed = append(m.Removed, path)
	return nil
}

// Fonts simula ports.FontsPort.
type Fonts struct {
	Dir       string
	InstallR  fonts.InstallResult
	InstallEr error
	Detected  []string
	Removed   []string
}

func (f *Fonts) UserFontDir() string { return f.Dir }
func (f *Fonts) InstallBundled(_ context.Context) (fonts.InstallResult, error) {
	return f.InstallR, f.InstallEr
}
func (f *Fonts) Uninstall(_ context.Context, _ string, files []string) []string {
	f.Removed = append(f.Removed, files...)
	return files
}
func (f *Fonts) DetectInstalled() []string { return f.Detected }

// PTYRunner simula ports.PTYRunnerPort.
// OverlayNotifier registra las peticiones de ConfirmBox dinámico.
type OverlayNotifier struct {
	Requests []privacy.OverlayRequest
	Err      error
}

var _ ports.OverlayNotifierPort = (*OverlayNotifier)(nil)

func (n *OverlayNotifier) Notify(_ context.Context, req privacy.OverlayRequest) error {
	n.Requests = append(n.Requests, req)
	return n.Err
}

type PTYRunner struct {
	LastOpts ports.PTYRunOptions
	ExitCode int
	Err      error
}

func (p *PTYRunner) Run(_ context.Context, opts ports.PTYRunOptions) (int, error) {
	p.LastOpts = opts
	return p.ExitCode, p.Err
}

// Terminal simula ports.TerminalPort.
type Terminal struct {
	Cols int
	OK   bool
}

func (t Terminal) Width(_ io.Writer) (int, bool) { return t.Cols, t.OK }

// Wizard simula ports.WizardPort.
type Wizard struct {
	Interactive bool
	Opts        install.Options
	Err         error
}

func (w *Wizard) IsInteractive(_ io.Reader, _ io.Writer) bool { return w.Interactive }
func (w *Wizard) Run(_ context.Context, _ config.Config, _ io.Reader, _ io.Writer) (install.Options, error) {
	return w.Opts, w.Err
}

// CommandRunner simula ports.CommandRunnerPort.
type CommandRunner struct {
	LastBin  string
	LastArgs []string
	Err      error
}

func (c *CommandRunner) RunCommand(_ context.Context, bin string, args []string, _, _ io.Writer) error {
	c.LastBin = bin
	c.LastArgs = append([]string(nil), args...)
	return c.Err
}
