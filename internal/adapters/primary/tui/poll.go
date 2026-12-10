package tui

// pendingChecker lo implementan lectores no basados en descriptor (p. ej.
// privacy.ChanReader) para indicar si llegan más bytes antes de timeoutMs.
type pendingChecker interface {
	HasPending(timeoutMs int) bool
}
