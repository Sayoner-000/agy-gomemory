package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// StatuslineUseCase renderiza la barra de estado a partir del JSON de agy por stdin.
type StatuslineUseCase struct {
	env     ports.EnvPort
	clock   ports.ClockPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	turns   ports.TurnRepository
	cache   ports.ExtrasCachePort
	vcs     ports.VCSPort
	hcd     ports.HCDQueryPort
	mcps    ports.MCPDiscoveryPort
}

// NewStatuslineUseCase construye StatuslineUseCase con sus dependencias inyectadas.
func NewStatuslineUseCase(
	env ports.EnvPort,
	clock ports.ClockPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	turns ports.TurnRepository,
	cache ports.ExtrasCachePort,
	vcs ports.VCSPort,
	hcd ports.HCDQueryPort,
	mcps ports.MCPDiscoveryPort,
) *StatuslineUseCase {
	return &StatuslineUseCase{
		env:     env,
		clock:   clock,
		paths:   paths,
		cfgRepo: cfgRepo,
		turns:   turns,
		cache:   cache,
		vcs:     vcs,
		hcd:     hcd,
		mcps:    mcps,
	}
}

// Execute lee el payload JSON de agy y escribe las líneas renderizadas (modo fail-open).
func (u *StatuslineUseCase) Execute(ctx context.Context, in io.Reader, out io.Writer) {
	p := u.paths.Resolve()
	cfg, _ := u.cfgRepo.Load(ctx, p.Config)
	cfg.ApplyEnv(u.env.Getenv)

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		pal, _ = theme.Resolve("gomemory", nil)
	}

	raw, _ := io.ReadAll(in)
	var data render.InputData
	if len(strings.TrimSpace(string(raw))) > 0 {
		_ = json.Unmarshal(raw, &data)
	}

	cwd := data.Cwd
	if cwd == "" && data.Workspace != nil {
		cwd = data.Workspace.CurrentDir
	}
	if cwd == "" {
		cwd, _ = u.env.Getwd()
	}

	convID := data.ConversationID
	if convID == "" {
		convID = data.ConversationIDCamel
	}
	if convID == "" {
		convID = data.SessionID
	}

	now := u.clock.Now()
	extras := u.getExtras(ctx, cwd, data, cfg, now.UnixMilli())

	var turn *flow.Turn
	if cfg.Flow {
		turn = u.turns.LoadRecent(ctx, convID, cwd, now.UnixMilli())
	}

	lines := render.ComposeLines(data, extras, turn, render.Options{
		Config:  cfg,
		Palette: pal,
		Color:   u.env.Getenv("NO_COLOR") == "",
		Now:     now,
	})
	fmt.Fprintln(out, strings.Join(lines, "\n"))
}

func (u *StatuslineUseCase) getExtras(ctx context.Context, cwd string, data render.InputData, cfg config.Config, nowMs int64) render.Extras {
	if cached, ok := u.cache.Get(ctx, cwd, nowMs); ok {
		return cached
	}

	var branch string
	if data.VCS != nil {
		if data.VCS.Branch != "" {
			branch = data.VCS.Branch
		} else {
			branch = data.VCS.CurrentBranch
		}
	}
	dirty := false
	hasDirtyFromInput := data.VCS != nil && data.VCS.Dirty != nil
	if hasDirtyFromInput {
		dirty = *data.VCS.Dirty
	}

	if cwd != "" && (branch == "" || !hasDirtyFromInput) {
		gitBin := cfg.GitPath
		if gitBin == "" {
			gitBin = "git"
		}
		b, d := u.vcs.BranchAndDirty(ctx, cwd, gitBin)
		if branch == "" {
			branch = b
		}
		if !hasDirtyFromInput && branch != "" {
			dirty = d
		}
	}
	if branch == "HEAD" {
		branch = ""
	}

	var hcdInfo *render.HCDInfo
	if cfg.ShowHCD && cwd != "" {
		memBin := cfg.MemPath
		if memBin == "" {
			memBin = "mem"
		}
		hcdInfo = u.hcd.QueryStatus(ctx, cwd, memBin)
	}

	var mcps []mcp.Server
	if cfg.MCP {
		mcps = u.mcps.Discover(ctx, cwd, data.RawMCPs())
	}

	extras := render.Extras{
		Branch: branch,
		Dirty:  dirty,
		HCD:    hcdInfo,
		MCPs:   mcps,
	}
	_ = u.cache.Put(ctx, cwd, nowMs, extras)
	return extras
}
