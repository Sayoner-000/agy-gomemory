package infrastructure

import (
	"path/filepath"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
)

// argv0GuardEnv evita bucles si la re-ejecución no consigue fijar argv[0].
const argv0GuardEnv = "AGY_GOMEMORY_ARGV0"

// needsAgentArgv0 indica si `agy-gomemory run` debe re-ejecutarse con
// argv[0]=agy. El wrapper es el proceso en primer plano del terminal; los
// multiplexores (herdr) identifican al agente por ese nombre, así que con
// argv[0]="agy-gomemory" el panel no muestra a agy como agente.
func needsAgentArgv0(args []string, getenv func(string) string) bool {
	if len(args) < 2 || args[1] != "run" {
		return false
	}
	if getenv(argv0GuardEnv) == "1" {
		return false
	}
	base := strings.TrimSuffix(filepath.Base(args[0]), ".exe")
	return base != install.AgentArgv0
}
