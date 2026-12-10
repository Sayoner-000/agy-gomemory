package flow

import (
	"encoding/json"
	"strings"
	"testing"
)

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
	// Verificar serialización JSON exacta del contrato real de agy (ephemeralMessage).
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"injectSteps"`) || !strings.Contains(string(raw), `"ephemeralMessage"`) {
		t.Fatalf("JSON inválido para contrato PreInvocation: %s", string(raw))
	}
	if strings.Contains(string(raw), `"systemMessage"`) {
		t.Fatalf("PreInvocation no debe usar systemMessage (agy lo ignora): %s", string(raw))
	}

	// Segunda llamada con la misma revisión debe deduplicarse (nil).
	out2, key2 := BuildPreInvocationClarify(st, key)
	if out2 != nil {
		t.Fatalf("se esperaba deduplicación en misma revisión, got %+v", out2)
	}
	if key2 != key {
		t.Fatalf("key cambió sin cambio de revisión: %q vs %q", key2, key)
	}

	// Nueva revisión debe volver a emitir.
	st.DefinitionRevision = "def987654321"
	out3, key3 := BuildPreInvocationClarify(st, key2)
	if out3 == nil || key3 == key2 {
		t.Fatalf("se esperaba nueva emisión tras cambio de revisión")
	}

	// En otra etapa (p. ej. implement) no debe emitir nada.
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
	if !strings.Contains(out.InjectSteps[0].EphemeralMessage, "ask_question") || !strings.Contains(out.InjectSteps[0].EphemeralMessage, "/socratica") {
		t.Fatalf("mensaje inesperado para /socratica: %q", out.InjectSteps[0].EphemeralMessage)
	}
	// Misma invocación no duplica.
	if dup, _ := BuildPreInvocationDynamicPopup("/socratica quiero rediseñar el login", &inv0, key); dup != nil {
		t.Fatalf("no debía duplicar en la misma invocación: %+v", dup)
	}
	// Invocaciones posteriores del mismo turno (invocationNum > 0) no deben re-emitir.
	inv1 := 1
	if later, _ := BuildPreInvocationDynamicPopup("/plan migrar base de datos", &inv1, ""); later != nil {
		t.Fatalf("no debía emitir cuando invocationNum=%d: %+v", inv1, later)
	}

	outPlan, keyPlan := BuildPreInvocationDynamicPopup("/plan migrar base de datos", &inv0, key)
	if outPlan == nil || len(outPlan.InjectSteps) != 1 {
		t.Fatalf("se esperaba 1 injectStep para /plan, got %+v", outPlan)
	}
	if !strings.Contains(outPlan.InjectSteps[0].EphemeralMessage, "ask_question") || !strings.Contains(outPlan.InjectSteps[0].EphemeralMessage, "/plan") {
		t.Fatalf("mensaje inesperado para /plan: %q", outPlan.InjectSteps[0].EphemeralMessage)
	}
	if keyPlan == key {
		t.Fatal("se esperaba clave distinta para /plan")
	}

	// Una ruta de archivo que contiene "socratica" o "plan" no debe disparar el popup.
	if none, _ := BuildPreInvocationDynamicPopup("revisa skills/socratica/SKILL.md y docs/plan/v1.md", &inv0, ""); none != nil {
		t.Fatalf("una ruta de archivo no debe disparar el popup dinámico: %+v", none)
	}
}
