package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// HCDClarifyState modela los campos relevantes de `mem hcd show --json`.
type HCDClarifyState struct {
	OK                 bool   `json:"ok"`
	UnitID             string `json:"unit_id"`
	Stage              string `json:"stage"`
	DefinitionRevision string `json:"definition_revision"`
	NextAction         struct {
		Skill string `json:"skill"`
		Why   string `json:"why"`
	} `json:"next_action"`
}

// InjectStep sigue el contrato oficial de PreInvocation en agy CLI.
type InjectStep struct {
	SystemMessage string `json:"systemMessage"`
}

// HookOutput es la salida JSON por stdout para hooks PreInvocation de agy CLI.
type HookOutput struct {
	InjectSteps []InjectStep `json:"injectSteps,omitempty"`
}

// BuildPreInvocationClarify devuelve un HookOutput con injectSteps si existe una
// aclaración HCD abierta que aún no se notificó para esa revisión de definición.
func BuildPreInvocationClarify(state HCDClarifyState, lastNotifiedKey string) (*HookOutput, string) {
	if !state.OK || strings.TrimSpace(state.UnitID) == "" {
		return nil, lastNotifiedKey
	}
	needsClarify := strings.EqualFold(state.Stage, "clarify") ||
		strings.EqualFold(state.NextAction.Skill, "hcd-clarify")
	if !needsClarify {
		return nil, lastNotifiedKey
	}
	key := state.UnitID + ":" + state.DefinitionRevision
	if key == lastNotifiedKey {
		return nil, lastNotifiedKey
	}
	why := strings.TrimSpace(state.NextAction.Why)
	if why == "" {
		why = "aclaraciones abiertas en la definición"
	}
	msg := fmt.Sprintf(
		"[agy-gomemory HCD] La unidad %s está en etapa clarify (%s). Usa la herramienta ask_question para resolver las aclaraciones con el usuario (máximo 3 preguntas con opciones seleccionables, respuesta libre y omisión) antes de modificar archivos o ejecutar cambios.",
		state.UnitID, why,
	)
	return &HookOutput{
		InjectSteps: []InjectStep{{SystemMessage: msg}},
	}, key
}

// QueryHCDClarify consulta `mem hcd show --json` en cwd en modo fail-open.
func QueryHCDClarify(ctx context.Context, cwd, memBin string) HCDClarifyState {
	if strings.TrimSpace(memBin) == "" {
		memBin = "mem"
	}
	tctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(tctx, memBin, "hcd", "show", "--json", "--client", "antigravity")
	if strings.TrimSpace(cwd) != "" {
		cmd.Dir = cwd
	}
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return HCDClarifyState{}
	}
	var st HCDClarifyState
	if json.Unmarshal(out, &st) != nil {
		return HCDClarifyState{}
	}
	return st
}
