package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	socraticaCmdRe = regexp.MustCompile(`(?i)(?:^|\s)/socratic(?:a|-q)(?:$|\s|[,.:;?!])`)
	planCmdRe      = regexp.MustCompile(`(?i)(?:^|\s)/(?:plan|grill-me)(?:$|\s|[,.:;?!])`)
)

// DetectDynamicClarifyTrigger identifica si el prompt del usuario invoca
// /socratica (o /socratic-q) o /plan (o /grill-me) para disparar el popup dinámico.
func DetectDynamicClarifyTrigger(userInput string) string {
	s := strings.TrimSpace(userInput)
	if s == "" {
		return ""
	}
	if socraticaCmdRe.MatchString(s) {
		return "socratica"
	}
	if planCmdRe.MatchString(s) {
		return "plan"
	}
	return ""
}

// BuildPreInvocationDynamicPopup construye un HookOutput dinámico cuando el usuario
// invoca /socratica o /plan para abrir el selector interactivo ask_question.
// Solo se emite en la primera invocación del turno (invocationNum == 0 o nil)
// para evitar re-inyectar el aviso en cada sub-llamada de herramientas.
func BuildPreInvocationDynamicPopup(userInput string, invocationNum *int, lastNotifiedKey string) (*HookOutput, string) {
	if invocationNum != nil && *invocationNum != 0 {
		return nil, lastNotifiedKey
	}
	trigger := DetectDynamicClarifyTrigger(userInput)
	if trigger == "" {
		return nil, lastNotifiedKey
	}
	key := fmt.Sprintf("dynamic:%s:%s", trigger, strings.TrimSpace(userInput))
	if key == lastNotifiedKey {
		return nil, lastNotifiedKey
	}
	var msg string
	switch trigger {
	case "socratica":
		msg = "[agy-gomemory Socrática] Se invocó /socratica. Abre de inmediato el popup interactivo nativo usando la herramienta ask_question para formular y aclarar las preguntas con el usuario (máximo 3 preguntas concretas, opción recomendada primero y respuesta libre disponible) antes de modificar archivos o ejecutar cambios."
	case "plan":
		msg = "[agy-gomemory Plan] Se invocó /plan. Antes de cerrar el plan o modificar archivos, abre el popup interactivo nativo usando la herramienta ask_question para formular y aclarar ambigüedades, alcance o decisiones de diseño (máximo 3 preguntas concretas con la opción recomendada primero)."
	}
	return &HookOutput{
		InjectSteps: []InjectStep{{EphemeralMessage: msg}},
	}, key
}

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

// InjectStep sigue el contrato real de PreInvocation en agy CLI.
// En PreInvocation, agy procesa `ephemeralMessage` (e ignora `systemMessage` como cadena).
type InjectStep struct {
	EphemeralMessage string `json:"ephemeralMessage"`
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
		InjectSteps: []InjectStep{{EphemeralMessage: msg}},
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
