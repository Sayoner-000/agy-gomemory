package flow

import "testing"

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

	// Un éxito reinicia el contador y limpia la alerta.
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
