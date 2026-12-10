package sys

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
)

// OSEnv lee variables de entorno y cwd desde el sistema operativo.
type OSEnv struct {
	getenv func(string) string
}

// NewOSEnv crea un OSEnv respaldado por os.Getenv (o una función inyectada).
func NewOSEnv(getenv func(string) string) *OSEnv {
	if getenv == nil {
		getenv = os.Getenv
	}
	return &OSEnv{getenv: getenv}
}

func (e *OSEnv) Getenv(key string) string {
	return e.getenv(key)
}

func (e *OSEnv) Getwd() (string, error) {
	return os.Getwd()
}

// SystemClock implementa ports.ClockPort usando time.Now.
type SystemClock struct{}

// NewSystemClock crea un reloj del sistema.
func NewSystemClock() *SystemClock {
	return &SystemClock{}
}

func (SystemClock) Now() time.Time {
	return time.Now()
}

// OSPathResolver implementa ports.PathResolverPort.
type OSPathResolver struct {
	env ports.EnvPort
}

// NewOSPathResolver construye OSPathResolver.
func NewOSPathResolver(env ports.EnvPort) *OSPathResolver {
	return &OSPathResolver{env: env}
}

func (r *OSPathResolver) Resolve() config.Paths {
	home := r.env.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	agyHome := r.env.Getenv("AGY_HOME")
	if agyHome == "" {
		agyHome = filepath.Join(home, ".gemini", "antigravity-cli")
	}
	agyConfig := r.env.Getenv("AGY_CONFIG_HOME")
	if agyConfig == "" {
		agyConfig = filepath.Join(home, ".gemini", "config")
	}
	installDir := filepath.Join(agyHome, "agy-gomemory")
	binName := "agy-gomemory"
	if filepath.Separator == '\\' {
		binName = "agy-gomemory.exe"
	}
	binDir := strings.TrimSpace(r.env.Getenv("AGY_GOMEMORY_BIN_DIR"))
	if binDir == "" && strings.TrimSpace(r.env.Getenv("HOME")) != "" {
		binDir = filepath.Join(r.env.Getenv("HOME"), ".local", "bin")
	}
	binLink := ""
	if binDir != "" {
		binLink = filepath.Join(binDir, binName)
	}
	return config.Paths{
		AgyHome:       agyHome,
		AgyConfigHome: agyConfig,
		Settings:      filepath.Join(agyHome, "settings.json"),
		Hooks:         filepath.Join(agyConfig, "hooks.json"),
		MCPConfig:     filepath.Join(agyConfig, "mcp_config.json"),
		InstallDir:    installDir,
		Binary:        filepath.Join(installDir, binName),
		BinLink:       binLink,
		Config:        filepath.Join(installDir, "config.json"),
		State:         filepath.Join(installDir, "state.json"),
		Backup:        filepath.Join(installDir, "settings.backup.json"),
	}
}

func (r *OSPathResolver) ResolveShellRC() string {
	if rc := strings.TrimSpace(r.env.Getenv("AGY_GOMEMORY_SHELL_RC")); rc != "" {
		return rc
	}
	home := strings.TrimSpace(r.env.Getenv("HOME"))
	if home == "" {
		return ""
	}
	if filepath.Base(strings.TrimSpace(r.env.Getenv("SHELL"))) == "zsh" {
		return filepath.Join(home, ".zshrc")
	}
	return filepath.Join(home, ".bashrc")
}

func (r *OSPathResolver) FlowDir() string {
	if d := strings.TrimSpace(r.env.Getenv("AGY_GOMEMORY_FLOW_DIR")); d != "" {
		return d
	}
	return filepath.Join(os.TempDir(), "agy-gomemory", "flow")
}

func (r *OSPathResolver) FlowFilePath(conversationID string) string {
	return filepath.Join(r.FlowDir(), flow.SafeID(conversationID)+".json")
}

func (r *OSPathResolver) TempDir() string {
	return os.TempDir()
}

// OSTerminal consulta el ancho de la terminal sobre *os.File.
type OSTerminal struct{}

// NewOSTerminal construye OSTerminal.
func NewOSTerminal() *OSTerminal {
	return &OSTerminal{}
}

func (OSTerminal) Width(out io.Writer) (int, bool) {
	f, ok := out.(*os.File)
	if !ok {
		return 0, false
	}
	tw, _, err := term.GetSize(int(f.Fd()))
	if err != nil || tw <= 0 {
		return 0, false
	}
	return tw, true
}
