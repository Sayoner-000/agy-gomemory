//go:build !linux && !darwin

package infrastructure

// EnsureAgentArgv0 no aplica fuera de Unix (no hay `run` con PTY).
func EnsureAgentArgv0() {}
