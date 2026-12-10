package flow

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
)

// AskQuestionTool es el nombre de la herramienta nativa de preguntas de agy.
const AskQuestionTool = "ask_question"

// AskQuestion es una pregunta de ask_question tal como la emite agy.
type AskQuestion struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

// ParseAskQuestions extrae las preguntas de los args de ask_question. agy envía
// "questions" como texto JSON; también se acepta un arreglo ya decodificado.
func ParseAskQuestions(args map[string]any) []AskQuestion {
	raw, ok := args["questions"]
	if !ok {
		return nil
	}
	var data []byte
	switch v := raw.(type) {
	case string:
		data = []byte(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		data = b
	}
	var qs []AskQuestion
	if json.Unmarshal(data, &qs) != nil {
		return nil
	}
	return qs
}

// BuildAskQuestionOverlay arma una ventana por pregunta, encadenadas como followups.
// Cada opción n teclea en el prompt nativo de agy n-1 flechas abajo y Enter;
// "Escribir respuesta…" lleva a su opción Write-in (la que agy añade al final).
// Devuelve nil si no hay preguntas o alguna no cabe en las teclas rápidas.
func BuildAskQuestionOverlay(qs []AskQuestion) *privacy.OverlayRequest {
	if len(qs) == 0 {
		return nil
	}
	reqs := make([]privacy.OverlayRequest, 0, len(qs))
	for i, q := range qs {
		n := len(q.Options)
		if strings.TrimSpace(q.Question) == "" || n == 0 || n+1 > privacy.MaxOverlayChoices {
			return nil
		}
		choices := make([]privacy.OverlayChoice, 0, n+1)
		for j, opt := range q.Options {
			choices = append(choices, privacy.OverlayChoice{
				Label:   opt,
				Action:  privacy.AnswerAction(j + 1),
				Payload: privacy.AnswerPayload(j + 1),
			})
		}
		choices = append(choices, privacy.OverlayChoice{
			Label:   "Escribir respuesta…",
			Action:  privacy.ActionWrite,
			Payload: privacy.AnswerPayload(n + 1),
		})
		reqs = append(reqs, privacy.OverlayRequest{
			Title:    "Pregunta",
			Step:     fmt.Sprintf("%d/%d", i+1, len(qs)),
			Question: q.Question,
			Choices:  choices,
		})
	}
	first := reqs[0]
	first.Followups = reqs[1:]
	return &first
}
