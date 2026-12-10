package ports

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// ErrWizardCancelled indica que la persona canceló el wizard interactivo.
var ErrWizardCancelled = errors.New("instalación cancelada por la persona")

// EnvPort abstrae el acceso a variables de entorno y directorio actual.
type EnvPort interface {
	Getenv(key string) string
	Getwd() (string, error)
}

// ClockPort abstrae el reloj para pruebas deterministas.
type ClockPort interface {
	Now() time.Time
}

// PathResolverPort calcula las rutas estándar de agy y agy-gomemory.
type PathResolverPort interface {
	Resolve() config.Paths
	ResolveShellRC() string
	FlowDir() string
	FlowFilePath(conversationID string) string
	TempDir() string
}

// ConfigRepository persiste y carga config.json.
type ConfigRepository interface {
	Load(ctx context.Context, path string) (config.Config, error)
	Save(ctx context.Context, path string, cfg config.Config) error
}

// TurnRepository persiste y consulta el estado de turnos de hooks.
type TurnRepository interface {
	Read(ctx context.Context, file string) *flow.Turn
	Write(ctx context.Context, file string, turn *flow.Turn) error
	LoadRecent(ctx context.Context, conversationID, cwd string, nowMs int64) *flow.Turn
	Prune(ctx context.Context, dir string, now time.Time)
}

// HCDQueryPort consulta el estado de la unidad HCD activa vía mem.
type HCDQueryPort interface {
	QueryClarify(ctx context.Context, cwd, memBin string) flow.HCDClarifyState
	QueryStatus(ctx context.Context, cwd, memBin string) *render.HCDInfo
}

// VCSPort obtiene rama actual y estado sucio de git.
type VCSPort interface {
	BranchAndDirty(ctx context.Context, cwd, gitBin string) (branch string, dirty bool)
}

// ExtrasCachePort gestiona la caché corta en disco de render.Extras.
type ExtrasCachePort interface {
	Get(ctx context.Context, cwd string, nowMs int64) (render.Extras, bool)
	Put(ctx context.Context, cwd string, nowMs int64, extras render.Extras) error
	Invalidate(ctx context.Context, cwd string)
}

// MCPDiscoveryPort descubre y diagnostica servidores MCP configurados y conectados.
type MCPDiscoveryPort interface {
	Discover(ctx context.Context, cwd string, stdinRaw []any) []mcp.Server
	Diagnose(ctx context.Context) mcp.DiagnosticReport
	RemoveDir(ctx context.Context, path string) error
}

// FontsPort gestiona la instalación, desinstalación y detección de Nerd Fonts embebidas.
type FontsPort interface {
	UserFontDir() string
	InstallBundled(ctx context.Context) (fonts.InstallResult, error)
	Uninstall(ctx context.Context, dir string, files []string) []string
	DetectInstalled() []string
}

// InstallStoragePort encapsula las operaciones de sistema de archivos, shims y perfiles de shell
// requeridas por instalación, desinstalación y diagnóstico.
type InstallStoragePort interface {
	ReadJSONObject(ctx context.Context, file string) (map[string]any, []byte, error)
	WriteJSONAtomic(ctx context.Context, file string, data any) error
	ReadState(ctx context.Context, file string) *install.State
	FileExists(ctx context.Context, path string) bool
	MkdirAll(ctx context.Context, dir string) error
	WriteBackup(ctx context.Context, path string, raw []byte) error
	RestoreBackup(ctx context.Context, backupPath, targetPath string) (restored bool, err error)
	CopyBinaryAtomic(ctx context.Context, src, dst string) error
	ExecutablePath() (string, error)
	LookPath(bin string) (string, error)
	InstallBinLink(ctx context.Context, binPath, linkPath string) (string, error)
	RemoveBinLink(ctx context.Context, linkPath, binPath string) bool
	ResolveAgyBinary() string
	IsShimFile(path string) bool
	InstallAgyShim(ctx context.Context, agyPath, binPath string) (*install.ShimState, error)
	RestoreAgyShim(ctx context.Context, ss *install.ShimState) (bool, error)
	UpsertShellBlock(ctx context.Context, rcPath, binPath string) error
	RemoveShellBlock(ctx context.Context, rcPath string) (bool, error)
	ShellBlockPresent(ctx context.Context, rcPath string) bool
	RemoveAll(ctx context.Context, path string) error
}

// PTYRunOptions configura la ejecución de agy dentro de un PTY con redacción y ConfirmBox.
type PTYRunOptions struct {
	Command       string
	Args          []string
	Emails        []string
	Mask          string
	NoRedact      bool
	ConfirmBox    bool
	ConfirmHotkey string
	Palette       theme.Palette
	Style         theme.Style
	Color         bool
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
}

// OverlayNotifierPort pide al wrapper PTY padre que abra el ConfirmBox con req.
// Es fire-and-forget: no espera la elección. Sin wrapper con overlay activo, no hace nada.
type OverlayNotifierPort interface {
	Notify(ctx context.Context, req privacy.OverlayRequest) error
}

// PTYRunnerPort ejecuta un binario envuelto en un PTY.
type PTYRunnerPort interface {
	Run(ctx context.Context, opts PTYRunOptions) (int, error)
}

// ReleaseClientPort consulta releases de GitHub, descarga binarios y los reemplaza atómicamente.
type ReleaseClientPort interface {
	ResolveLatestTag(ctx context.Context, apiBase, repo, userAgent string) (string, error)
	FetchChecksums(ctx context.Context, url, userAgent string) (io.ReadCloser, error)
	DownloadToTemp(ctx context.Context, url, dstBinaryPath, userAgent string, maxBytes int64) (tmpPath string, sha256Hex string, err error)
	ReplaceBinaryAtomic(ctx context.Context, tmpPath, dstPath, goos string) error
	RemoveFile(path string)
	GOOS() string
	GOARCH() string
}

// CommandRunnerPort ejecuta un subcomando externo (p. ej. re-ejecutar el binario actualizado).
type CommandRunnerPort interface {
	RunCommand(ctx context.Context, bin string, args []string, stdout, stderr io.Writer) error
}

// TerminalPort obtiene el ancho de la terminal de salida.
type TerminalPort interface {
	Width(out io.Writer) (int, bool)
}

// WizardPort ejecuta la guía interactiva de instalación/configuración.
type WizardPort interface {
	IsInteractive(in io.Reader, out io.Writer) bool
	Run(ctx context.Context, baseCfg config.Config, in io.Reader, out io.Writer) (install.Options, error)
}
