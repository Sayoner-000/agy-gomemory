package flow

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestApplyEventAndLoopBreaker(t *testing.T) {
	zero := 0
	var turn *Turn
	turn = ApplyEvent(turn, Event{
		HookEventName:  "PreInvocation",
		ConversationID: "conv-1",
		Cwd:            "/tmp/p",
		InvocationNum:  &zero,
	}, 1000, 3)

	for i := 1; i <= 3; i++ {
		id := "call-" + string(rune('0'+i))
		turn = ApplyEvent(turn, Event{
			HookEventName:  "PreToolUse",
			ConversationID: "conv-1",
			ToolCall:       &ToolCallEvent{ID: id, Name: "run_command", Args: map[string]any{"CommandLine": "go test"}},
		}, int64(1000+i*100), 3)
		turn = ApplyEvent(turn, Event{
			HookEventName:  "PostToolUse",
			ConversationID: "conv-1",
			ToolCall:       &ToolCallEvent{ID: id, Name: "run_command"},
			Error:          "exit status 1",
		}, int64(1050+i*100), 3)
	}

	if turn.ConsecutiveErrors != 3 || turn.LoopWarning == "" {
		t.Fatalf("esperaba alerta loopBreaker tras 3 errores, obtenido: %+v", turn)
	}

	turn = ApplyEvent(turn, Event{
		HookEventName:  "PreToolUse",
		ConversationID: "conv-1",
		ToolCall:       &ToolCallEvent{ID: "call-4", Name: "run_command"},
	}, 2000, 3)
	turn = ApplyEvent(turn, Event{
		HookEventName:  "PostToolUse",
		ConversationID: "conv-1",
		ToolCall:       &ToolCallEvent{ID: "call-4", Name: "run_command"},
	}, 2100, 3)

	if turn.ConsecutiveErrors != 0 || turn.LoopWarning != "" {
		t.Fatalf("un paso exitoso debe limpiar loopBreaker: %+v", turn)
	}

	// Stop marca pasos running como stopped e idle.
	turn = ApplyEvent(turn, Event{
		HookEventName:  "PreToolUse",
		ConversationID: "conv-1",
		ToolCall:       &ToolCallEvent{ID: "call-5", Name: "read_file", Args: map[string]any{"Path": "/a/b/c.go"}},
	}, 2200, 3)
	turn = ApplyEvent(turn, Event{
		HookEventName:  "Stop",
		ConversationID: "conv-1",
	}, 2500, 3)
	if turn.State != "idle" || turn.FinishedAt == nil || turn.Steps[len(turn.Steps)-1].Status != "stopped" {
		t.Fatalf("Stop inesperado: %+v", turn)
	}
}

func TestApplyEventUTF8PromptTruncationB2(t *testing.T) {
	// 250 caracteres multibyte UTF-8 ("áñ🚀"): truncar a 200 runas debe producir UTF-8 válido.
	longUTF8 := strings.Repeat("áñ🚀", 90) // 270 runas
	zero := 0
	turn := ApplyEvent(nil, Event{
		HookEventName:  "PreInvocation",
		ConversationID: "conv-utf8",
		InvocationNum:  &zero,
		LastUserInput:  longUTF8,
	}, 1000, 3)
	if !utf8.ValidString(turn.Prompt) {
		t.Fatalf("Prompt contiene UTF-8 inválido tras truncado: %q", turn.Prompt)
	}
	if utf8.RuneCountInString(turn.Prompt) != 200 {
		t.Fatalf("runas=%d want 200", utf8.RuneCountInString(turn.Prompt))
	}
}

func TestApplyEventTracksUpdateStepsProgress(t *testing.T) {
	turn := ApplyEvent(nil, Event{
		HookEventName:  "PreToolUse",
		ConversationID: "conv-steps",
		ToolCall: &ToolCallEvent{
			ID:   "call-steps-1",
			Name: "update_steps",
			Args: map[string]any{
				"steps": []any{
					map[string]any{"title": "Paso 1", "status": "done"},
					map[string]any{"title": "Paso 2", "status": "done"},
					map[string]any{"title": "Paso 3", "status": "in_progress"},
					map[string]any{"title": "Paso 4", "status": "pending"},
				},
			},
		},
	}, 1000, 3)

	if turn.PlanDone != 2 || turn.PlanTotal != 4 {
		t.Fatalf("PlanDone/PlanTotal=%d/%d want 2/4", turn.PlanDone, turn.PlanTotal)
	}
}

func TestSafeIDAndDescribe(t *testing.T) {
	if got := SafeID("../a b/c_1-2"); got != "abc_1-2" {
		t.Fatalf("SafeID=%q", got)
	}
	if len(SafeID(strings.Repeat("a", 120))) != 80 {
		t.Fatal("SafeID debía truncar a 80 chars")
	}
	_, d1 := Describe(&ToolCallEvent{Args: map[string]any{"ServerName": "gomemory", "ToolName": "get_context"}})
	if d1 != "gomemory · get_context" {
		t.Fatalf("Describe MCP=%q", d1)
	}
	_, d2 := Describe(&ToolCallEvent{Args: map[string]any{"Query": "hexagonal"}})
	if d2 != `"hexagonal"` {
		t.Fatalf("Describe Query=%q", d2)
	}
	_, d3 := Describe(&ToolCallEvent{Args: map[string]any{"Url": "https://example.com/docs"}})
	if d3 != "example.com" {
		t.Fatalf("Describe URL=%q", d3)
	}
}

func TestPreInvocationHCDClarifyEmitsOncePerRevision(t *testing.T) {
	st := HCDClarifyState{
		OK:                 true,
		UnitID:             "HCD-001",
		Stage:              "clarify",
		DefinitionRevision: "abc123456789",
	}
	st.NextAction.Skill = "hcd-clarify"
	st.NextAction.Why = "aclaración abierta: Q1"

	out, key := BuildPreInvocationClarify(st, "")
	if out == nil || len(out.InjectSteps) != 1 {
		t.Fatalf("se esperaba 1 injectStep, got %+v", out)
	}
	msg := out.InjectSteps[0].EphemeralMessage
	if !strings.Contains(msg, "HCD-001") || !strings.Contains(msg, "ask_question") || !strings.Contains(msg, "3 preguntas") {
		t.Fatalf("mensaje de PreInvocation incompleto: %q", msg)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"injectSteps"`) || !strings.Contains(string(raw), `"ephemeralMessage"`) {
		t.Fatalf("JSON inválido para contrato PreInvocation: %s", string(raw))
	}
	if strings.Contains(string(raw), `"systemMessage"`) {
		t.Fatalf("PreInvocation no debe usar systemMessage: %s", string(raw))
	}

	if out2, key2 := BuildPreInvocationClarify(st, key); out2 != nil || key2 != key {
		t.Fatalf("se esperaba deduplicación en misma revisión")
	}

	st.DefinitionRevision = "def987654321"
	if out3, key3 := BuildPreInvocationClarify(st, key); out3 == nil || key3 == key {
		t.Fatalf("se esperaba nueva emisión tras cambio de revisión")
	}

	st.Stage = "implement"
	st.NextAction.Skill = "hcd-implement"
	if out4, _ := BuildPreInvocationClarify(st, ""); out4 != nil {
		t.Fatalf("no debía emitir fuera de stage=clarify: %+v", out4)
	}
}

func TestPreInvocationDynamicPopupSocraticaAndPlan(t *testing.T) {
	inv0 := 0
	out, key := BuildPreInvocationDynamicPopup("/socratica quiero rediseñar el login", &inv0, "")
	if out == nil || len(out.InjectSteps) != 1 {
		t.Fatalf("se esperaba 1 injectStep para /socratica, got %+v", out)
	}
	if dup, _ := BuildPreInvocationDynamicPopup("/socratica quiero rediseñar el login", &inv0, key); dup != nil {
		t.Fatalf("no debía duplicar en la misma invocación")
	}
	inv1 := 1
	if later, _ := BuildPreInvocationDynamicPopup("/plan migrar base de datos", &inv1, ""); later != nil {
		t.Fatalf("no debía emitir cuando invocationNum=%d", inv1)
	}
	outPlan, keyPlan := BuildPreInvocationDynamicPopup("/plan migrar base de datos", &inv0, key)
	if outPlan == nil || keyPlan == key {
		t.Fatalf("se esperaba 1 injectStep nuevo para /plan")
	}
	if none, _ := BuildPreInvocationDynamicPopup("revisa skills/socratica/SKILL.md y docs/plan/v1.md", &inv0, ""); none != nil {
		t.Fatalf("una ruta de archivo no debe disparar el popup dinámico")
	}
}
