//go:build linux || darwin

package infrastructure

import (
	"os"
	"syscall"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
)

// EnsureAgentArgv0 re-ejecuta el binario con argv[0]=agy cuando hace falta.
// Best-effort: si falla, se sigue con el proceso actual.
func EnsureAgentArgv0() {
	if os.Getenv(argv0GuardEnv) == "1" {
		// Ya re-ejecutado: no heredar la guarda a agy ni a un agy anidado.
		_ = os.Unsetenv(argv0GuardEnv)
		return
	}
	if !needsAgentArgv0(os.Args, os.Getenv) {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if os.Setenv(argv0GuardEnv, "1") != nil {
		return
	}
	argv := append([]string{install.AgentArgv0}, os.Args[1:]...)
	_ = syscall.Exec(exe, argv, os.Environ())
	_ = os.Unsetenv(argv0GuardEnv)
}
