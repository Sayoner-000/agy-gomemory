package flow

import (
	"strings"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// Formato real capturado del transcript de agy (questions llega como texto JSON).
const realAskQuestionArgs = `[{"options":["(Recomendada) Probar el cuadro","Probar la barra","Crear código"],"question":"¿Qué quieres que haga?"},{"options":["(Recomendada) Solo observar","Ejecutar los tests","Ambas"],"question":"¿Cómo debe ser la verificación?"}]`

func TestParseAskQuestionsStringAndArray(t *testing.T) {
	qs := ParseAskQuestions(map[string]any{"questions": realAskQuestionArgs})
	if len(qs) != 2 || qs[1].Question != "¿Cómo debe ser la verificación?" || len(qs[1].Options) != 3 {
		t.Fatalf("qs=%+v", qs)
	}
	arr := []any{map[string]any{"question": "q", "options": []any{"a", "b"}}}
	if got := ParseAskQuestions(map[string]any{"questions": arr}); len(got) != 1 || got[0].Options[1] != "b" {
		t.Fatalf("arreglo=%+v", got)
	}
	if ParseAskQuestions(map[string]any{"questions": "no-json"}) != nil || ParseAskQuestions(nil) != nil {
		t.Fatal("entradas inválidas deben devolver nil")
	}
}

func TestBuildAskQuestionOverlayChainsAndPayloads(t *testing.T) {
	req := BuildAskQuestionOverlay(ParseAskQuestions(map[string]any{"questions": realAskQuestionArgs}))
	if req == nil {
		t.Fatal("nil")
	}
	clean, err := req.Sanitize()
	if err != nil {
		t.Fatalf("debe pasar Sanitize: %v", err)
	}
	if clean.Step != "1/2" || len(clean.Followups) != 1 || clean.Followups[0].Step != "2/2" {
		t.Fatalf("pasos=%q followups=%d", clean.Step, len(clean.Followups))
	}
	q2 := clean.Followups[0]
	if q2.Question != "¿Cómo debe ser la verificación?" || len(q2.Choices) != 4 {
		t.Fatalf("q2=%+v", q2)
	}
	if got := string(q2.PayloadFor(privacy.AnswerAction(1))); got != "\r" {
		t.Fatalf("opción 1=%q", got)
	}
	if got := string(q2.PayloadFor(privacy.AnswerAction(3))); got != "\x1b[B\x1b[B\r" {
		t.Fatalf("opción 3=%q", got)
	}
	if got := string(q2.PayloadFor(privacy.ActionWrite)); got != strings.Repeat("\x1b[B", 3)+"\r" {
		t.Fatalf("write-in=%q", got)
	}
	if !privacy.AnswerAction(2).ContinuesChain() || privacy.ActionWrite.ContinuesChain() || privacy.ActionDismiss.ContinuesChain() {
		t.Fatal("solo las respuestas continúan la cadena")
	}

	tooMany := []AskQuestion{{Question: "q", Options: []string{"1", "2", "3", "4", "5", "6"}}}
	if BuildAskQuestionOverlay(tooMany) != nil || BuildAskQuestionOverlay(nil) != nil {
		t.Fatal("sin preguntas o con demasiadas opciones debe devolver nil")
	}
}
