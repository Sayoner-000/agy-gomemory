package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/install"
)

const helpText = `agy-gomemory %s · barra de estado, hooks y MCPs para Antigravity CLI (binario único en Go)

Uso: agy-gomemory <comando> [opciones]

Comandos
  install      Instala agy-gomemory (en terminal abre la guía interactiva estilo skills.sh)
                 -y, --yes               sin wizard interactivo (aplica defaults o flags)
                 --palette <nombre>      gomemory (defecto), claude, tokyo, nord, catppuccin,
                                         rosepine, dracula, obsidian, emerald
                 --style <estilo>        surface (defecto), capsule, powerline, clean
                 --preset <preset>       cockpit (defecto), focus, studio
                 --layout <modo>         columns (defecto), stack
                 --bar-mode <modo>       context (defecto), quota, both
                 --scheme <nombre>       colorScheme de agy (defecto "tokyo night")
                 --no-scheme             no modifica colorScheme
                 --stack | --no-stack    mostrar también la barra por defecto de agy
                 --no-panel | --panel    panel de cuota por grupo
                 --no-mcp   | --mcp      servidores MCP conectados
                 --no-mcp-setup          no modifica mcp_config.json
                 --no-flow  | --flow     árbol de pasos del turno en hooks.json
                 --steps <n>             pasos recientes visibles (0..8)
                 --hide-email | --no-hide-email  oculta el correo del encabezado de agy CLI (defecto: activo)
                 --hide-email-mask <txt> reemplazo para el correo (defecto: espacios)
                 --hide-emails <lista>   oculta solo estos correos (separados por comas)
                 --confirm-box | --no-confirm-box ventana sobre agy en agy-gomemory run: preguntas de ask_question y atajo
                 --confirm-hotkey <key>  atajo para abrir la ventana a mano (defecto: ctrl+o)
                 --auto-hcd-clarify | --no-auto-hcd-clarify popup dinámico (ask_question) al invocar /socratica, /plan o HCD clarify
                 --fonts | --no-fonts    instala las 4 Nerd Fonts embebidas (FiraCode, JetBrainsMono, MesloLGS, Symbols)
                 --dry-run               muestra qué cambiaría sin escribir
  uninstall    Deshace solo lo instalado por agy-gomemory
                 --full                  restaura settings.json íntegro desde la copia
                 --force                 restaura aunque se hayan editado las claves
  update       Descarga e instala la última versión desde GitHub Releases (SHA-256 verificado)
                 --check                 solo comprueba si hay una versión más reciente
                 --force                 reinstala aunque coincida la versión actual
                 --version <vX.Y.Z>      instala una versión específica
                 --repo <owner/repo>     repositorio alternativo de GitHub
  status       Muestra el estado de instalación y perfil activo
  doctor       Verifica mem, codegraph, mcp_config.json, contraste WCAG, Nerd Fonts y huérfanos
                 --clean-stale           elimina directorios MCP huérfanos detectados
  fonts        Instala las 4 Nerd Fonts embebidas en el directorio de fuentes del usuario
  config       Personaliza paleta, estilo, preset o colores custom (#RRGGBB)
                 --show                  imprime config.json actual
                 --set-color <rol=#hex>  sobrescribe un token de color (repetible)
                 --reset-custom          limpia custom_theme
  preview      Dibuja la barra con datos de ejemplo
                 [--palette P] [--style S] [--preset R] [--layout L] [--width N] [--all-palettes]
  run          Ejecuta agy en un PTY ocultando el correo electrónico en el encabezado
                 --mask <texto>          reemplazo manteniendo el ancho (defecto: espacios)
                 --email <correo>        oculta solo este correo (repetible o separado por comas)
                 --bin <ruta>            binario de agy a ejecutar (defecto: agy)
                 [--] [args de agy...]   el resto de flags y argumentos se pasa directo a agy
  statusline   Lee JSON de agy por stdin e imprime la barra (invocado por agy)
  hook         Procesa un evento de hook de agy por stdin (invocado por agy)
  version      Muestra la versión del binario
  help         Esta ayuda
`

// UseCases agrupa los casos de uso inyectados al adaptador primario CLI.
type UseCases struct {
	Statusline *application.StatuslineUseCase
	Hook       *application.HookUseCase
	Install    *application.InstallUseCase
	Uninstall  *application.UninstallUseCase
	Status     *application.StatusUseCase
	Doctor     *application.DoctorUseCase
	Fonts      *application.FontsUseCase
	Config     *application.ConfigUseCase
	Preview    *application.PreviewUseCase
	Update     *application.UpdateUseCase
	RunWrapped *application.RunWrappedUseCase
}

// App es el adaptador primario CLI.
type App struct {
	uc     UseCases
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

// NewApp construye el adaptador primario CLI con sus casos de uso y flujos de E/S.
func NewApp(uc UseCases, in io.Reader, out, errOut io.Writer) *App {
	return &App{
		uc:     uc,
		in:     in,
		out:    out,
		errOut: errOut,
	}
}

// Run despacha el subcomando CLI y devuelve el código de salida del proceso.
func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) > 0 && args[0] == "run" {
		return a.runWrapped(ctx, args[1:])
	}

	pa := ParseArgs(args)
	cmd := "help"
	if len(pa.Pos) > 0 {
		cmd = pa.Pos[0]
	} else if pa.Bools["version"] {
		cmd = "version"
	}

	var err error
	switch cmd {
	case "statusline":
		a.uc.Statusline.Execute(ctx, a.in, a.out)
		return 0
	case "hook":
		a.uc.Hook.Execute(ctx, a.in, a.out)
		return 0
	case "install":
		err = a.uc.Install.ExecuteInteractive(
			ctx,
			pa.Bools["yes"],
			pa.Bools["dry-run"],
			func(cfg *config.Config) error { return ApplyFlagsToConfig(cfg, pa) },
			func(cfg config.Config) install.Options {
				opts := install.DefaultOptions(cfg)
				opts.Scheme = pa.Flags["scheme"]
				opts.NoScheme = pa.Bools["no-scheme"]
				opts.DryRun = pa.Bools["dry-run"]
				if pa.Bools["stack"] || pa.Bools["no-stack"] {
					opts.StackSet = true
					opts.Stack = pa.Bools["stack"]
				}
				if pa.Bools["no-mcp-setup"] {
					opts.ApplyMCPs = false
					opts.SetupMCPs = nil
				}
				if pa.Bools["no-fonts"] {
					opts.ApplyFonts = false
				} else if pa.Bools["fonts"] {
					opts.ApplyFonts = true
				}
				return opts
			},
			a.in,
			a.out,
		)
	case "uninstall", "rollback":
		err = a.uc.Uninstall.Execute(ctx, install.UninstallOptions{
			Full:  pa.Bools["full"],
			Force: pa.Bools["force"],
		}, a.out)
	case "update":
		err = a.uc.Update.Execute(ctx, application.UpdateInput{
			Repo:          pa.Flags["repo"],
			TargetVersion: pa.Flags["version"],
			CheckOnly:     pa.Bools["check"],
			Force:         pa.Bools["force"],
			IncludeFonts:  pa.Bools["fonts"],
		}, a.out, a.errOut)
	case "status":
		a.uc.Status.Execute(ctx, a.out)
	case "doctor":
		err = a.uc.Doctor.Execute(ctx, pa.Bools["clean-stale"], a.out)
	case "fonts":
		err = a.uc.Fonts.Execute(ctx, a.out)
	case "config":
		hasMutations := len(pa.Flags) > 0 || len(pa.Bools) > 0 || len(pa.SetColors) > 0
		err = a.uc.Config.Execute(ctx, application.ConfigInput{
			Show:         pa.Bools["show"],
			HasMutations: hasMutations,
			Mutate:       func(cfg *config.Config) error { return ApplyFlagsToConfig(cfg, pa) },
		}, a.in, a.out)
	case "preview":
		width := 0
		if w, ok := pa.Flags["width"]; ok {
			n, convErr := strconv.Atoi(strings.TrimSpace(w))
			if convErr != nil || n < 30 {
				err = fmt.Errorf("valor inválido en --width %q (usa un entero >= 30)", w)
				break
			}
			width = n
		}
		err = a.uc.Preview.Execute(ctx, application.PreviewInput{
			Mutate:      func(cfg *config.Config) error { return ApplyFlagsToConfig(cfg, pa) },
			Width:       width,
			NoFlow:      pa.Bools["no-flow"],
			AllPalettes: pa.Bools["all-palettes"],
		}, a.out)
	case "version":
		fmt.Fprintf(a.out, "agy-gomemory %s\n", config.Version)
	case "help", "-h", "--help":
		fmt.Fprintf(a.out, helpText, config.Version)
	default:
		fmt.Fprintf(a.errOut, "Comando desconocido: %s\n\n", cmd)
		fmt.Fprintf(a.errOut, helpText, config.Version)
		return 2
	}
	if err != nil {
		fmt.Fprintf(a.errOut, "✗ %v\n", err)
		return 1
	}
	return 0
}

func (a *App) runWrapped(ctx context.Context, args []string) int {
	in := application.RunWrappedInput{
		Stdin:  a.in,
		Stdout: a.out,
		Stderr: a.errOut,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			in.Passthrough = append(in.Passthrough, args[i+1:]...)
			break
		}
		if arg == "--mask" && i+1 < len(args) {
			in.Mask = args[i+1]
			in.MaskSet = true
			i++
			continue
		}
		if strings.HasPrefix(arg, "--mask=") {
			in.Mask = strings.TrimPrefix(arg, "--mask=")
			in.MaskSet = true
			continue
		}
		if arg == "--email" && i+1 < len(args) {
			for _, e := range strings.Split(args[i+1], ",") {
				if e = strings.TrimSpace(e); e != "" {
					in.Emails = append(in.Emails, e)
				}
			}
			i++
			continue
		}
		if strings.HasPrefix(arg, "--email=") {
			for _, e := range strings.Split(strings.TrimPrefix(arg, "--email="), ",") {
				if e = strings.TrimSpace(e); e != "" {
					in.Emails = append(in.Emails, e)
				}
			}
			continue
		}
		if arg == "--bin" && i+1 < len(args) {
			in.Command = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(arg, "--bin=") {
			in.Command = strings.TrimPrefix(arg, "--bin=")
			continue
		}
		in.Passthrough = append(in.Passthrough, arg)
	}
	code, err := a.uc.RunWrapped.Execute(ctx, in)
	if err != nil {
		fmt.Fprintf(a.errOut, "✗ %v\n", err)
	}
	return code
}
