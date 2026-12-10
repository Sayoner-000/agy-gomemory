package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// HookUseCase procesa eventos de hook de agy por stdin y emite injectSteps si aplica.
type HookUseCase struct {
	env     ports.EnvPort
	clock   ports.ClockPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	turns   ports.TurnRepository
	hcd     ports.HCDQueryPort
	cache   ports.ExtrasCachePort
	overlay ports.OverlayNotifierPort
}

// NewHookUseCase construye HookUseCase con sus dependencias inyectadas.
func NewHookUseCase(
	env ports.EnvPort,
	clock ports.ClockPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	turns ports.TurnRepository,
	hcd ports.HCDQueryPort,
	cache ports.ExtrasCachePort,
) *HookUseCase {
	return &HookUseCase{
		env:     env,
		clock:   clock,
		paths:   paths,
		cfgRepo: cfgRepo,
		turns:   turns,
		hcd:     hcd,
		cache:   cache,
	}
}

// WithOverlayNotifier activa el ConfirmBox dinámico: en /plan, /socratica y HCD clarify
// el hook pide al wrapper PTY que abra el cuadro (fire-and-forget).
func (u *HookUseCase) WithOverlayNotifier(n ports.OverlayNotifierPort) *HookUseCase {
	u.overlay = n
	return u
}

// Execute procesa un evento JSON de hook (modo fail-open para no bloquear a agy).
func (u *HookUseCase) Execute(ctx context.Context, in io.Reader, out io.Writer) {
	raw, err := io.ReadAll(in)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return
	}
	var ev flow.Event
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	id := ev.RootConversationID
	if id == "" {
		id = ev.ConversationID
	}
	if flow.SafeID(id) == "" {
		return
	}
	p := u.paths.Resolve()
	cfg, _ := u.cfgRepo.Load(ctx, p.Config)
	now := u.clock.Now()
	file := u.paths.FlowFilePath(id)
	prev := u.turns.Read(ctx, file)
	next := flow.ApplyEvent(prev, ev, now.UnixMilli(), cfg.LoopBreakerThreshold)

	var hookOut *flow.HookOutput
	var overlayReq *privacy.OverlayRequest
	if ev.HookEventName == "PreInvocation" && next != nil && cfg.AutoHCDClarify {
		var newKey string
		hookOut, newKey = flow.BuildPreInvocationDynamicPopup(ev.LastUserInput, ev.InvocationNum, next.LastClarifyKey)
		if hookOut == nil {
			cwd := resolveEventCwd(ev, u.env)
			st := u.hcd.QueryClarify(ctx, cwd, cfg.MemPath)
			hookOut, newKey = flow.BuildPreInvocationClarify(st, next.LastClarifyKey)
		}
		if newKey != next.LastClarifyKey {
			next.LastClarifyKey = newKey
		}
	}

	// Las preguntas reales del modelo (ask_question) se muestran en el ConfirmBox del
	// wrapper, que las responde tecleando en el prompt nativo de agy.
	if ev.HookEventName == "PreToolUse" && ev.ToolCall != nil && ev.ToolCall.Name == flow.AskQuestionTool {
		overlayReq = flow.BuildAskQuestionOverlay(flow.ParseAskQuestions(ev.ToolCall.Args))
	}

	if next != nil {
		_ = u.turns.Write(ctx, file, next)
	}
	if ev.HookEventName == "PostToolUse" && ev.ToolCall != nil && ev.ToolCall.Name == "run_command" {
		if cmdLine, ok := ev.ToolCall.Args["CommandLine"].(string); ok && strings.Contains(cmdLine, "mem hcd") {
			cwd := resolveEventCwd(ev, u.env)
			u.cache.Invalidate(ctx, cwd)
		}
	}
	if ev.HookEventName == "Stop" {
		u.turns.Prune(ctx, u.paths.FlowDir(), now)
	}
	if hookOut != nil {
		if encoded, err := json.Marshal(hookOut); err == nil {
			fmt.Fprintln(out, string(encoded))
		}
	}
	// Fail-open: si no hay wrapper o falla la señal, agy sigue con injectSteps.
	if overlayReq != nil && u.overlay != nil {
		_ = u.overlay.Notify(ctx, *overlayReq)
	}
}

func resolveEventCwd(ev flow.Event, env ports.EnvPort) string {
	if ev.Cwd != "" {
		return ev.Cwd
	}
	if len(ev.WorkspacePaths) > 0 && ev.WorkspacePaths[0] != "" {
		return ev.WorkspacePaths[0]
	}
	cwd, _ := env.Getwd()
	return cwd
}
