package application

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// DoctorUseCase verifica la salud de la instalación, MCPs, WCAG, Nerd Fonts y huérfanos.
type DoctorUseCase struct {
	env     ports.EnvPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	storage ports.InstallStoragePort
	mcps    ports.MCPDiscoveryPort
	fonts   ports.FontsPort
}

// NewDoctorUseCase construye DoctorUseCase.
func NewDoctorUseCase(
	env ports.EnvPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	storage ports.InstallStoragePort,
	mcps ports.MCPDiscoveryPort,
	fonts ports.FontsPort,
) *DoctorUseCase {
	return &DoctorUseCase{
		env:     env,
		paths:   paths,
		cfgRepo: cfgRepo,
		storage: storage,
		mcps:    mcps,
		fonts:   fonts,
	}
}

// Execute ejecuta las comprobaciones de doctor e imprime el informe en out.
func (u *DoctorUseCase) Execute(ctx context.Context, cleanStale bool, out io.Writer) error {
	p := u.paths.Resolve()
	cfg, cfgErr := u.cfgRepo.Load(ctx, p.Config)
	rep := u.mcps.Diagnose(ctx)

	fmt.Fprintf(out, "agy-gomemory doctor (v%s)\n\n", config.Version)
	check := func(ok bool, label, detail string) {
		m := "✓"
		if !ok {
			m = "✗"
		}
		fmt.Fprintf(out, "  %s %-18s %s\n", m, label, detail)
	}
	if cfgErr != nil {
		check(false, "config.json", cfgErr.Error())
	}

	check(u.storage.FileExists(ctx, p.Binary), "binario instalado", p.Binary)
	cliInPath, _ := u.storage.LookPath("agy-gomemory")
	check(cliInPath != "", "agy-gomemory PATH", fallbackText(cliInPath, "no encontrado (ejecuta `agy-gomemory install --yes`)"))

	st := u.storage.ReadState(ctx, p.State)
	if cfg.HideEmail {
		if st != nil && st.Shim != nil && u.storage.IsShimFile(st.Shim.Path) {
			check(true, "ocultado correo", fmt.Sprintf("shim automático activo en %s (sin recargar shell)", st.Shim.Path))
		} else if u.env.Getenv("AGY_GOMEMORY_WRAPPED") == "1" {
			check(true, "ocultado correo", "wrapper PTY activo en esta sesión")
		} else {
			check(false, "ocultado correo", "sin shim automático activo (ejecuta `agy-gomemory install --yes`)")
		}
	}
	check(rep.MemPath != "", "mem en PATH", fallbackText(rep.MemPath, "no encontrado"))
	check(rep.CodegraphPath != "", "codegraph en PATH", fallbackText(rep.CodegraphPath, "no encontrado"))
	check(rep.Configured["gomemory"], "MCP gomemory", fmt.Sprintf("configurado=%v · tools=%d", rep.Configured["gomemory"], rep.Connected["gomemory"]))
	check(rep.Configured["codegraph"], "MCP codegraph", fmt.Sprintf("configurado=%v · tools=%d", rep.Configured["codegraph"], rep.Connected["codegraph"]))

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		check(false, "paleta", err.Error())
	} else {
		warns := theme.CheckContrast(pal)
		if len(warns) == 0 {
			check(true, "contraste WCAG", fmt.Sprintf("paleta %s ≥ 4.5:1", cfg.Palette))
		} else {
			check(false, "contraste WCAG", strings.Join(warns, "; "))
		}
	}

	if foundFonts := u.fonts.DetectInstalled(); len(foundFonts) > 0 {
		check(true, "Nerd Fonts", fmt.Sprintf("%d detectadas (ej. %s); actívala en tu terminal para style=powerline", len(foundFonts), foundFonts[0]))
	} else {
		check(false, "Nerd Fonts", "no detectadas (ejecuta `agy-gomemory fonts` para instalar las 4 embebidas o usa `--style surface`)")
	}

	if len(rep.StaleDirs) > 0 {
		check(false, "huérfanos mcp/", fmt.Sprintf("%d detectados (ignorados por statusline)", len(rep.StaleDirs)))
		for _, d := range rep.StaleDirs {
			fmt.Fprintf(out, "      - %s\n", d)
		}
		if cleanStale {
			for _, d := range rep.StaleDirs {
				if err := u.mcps.RemoveDir(ctx, d); err != nil {
					fmt.Fprintf(out, "      ✗ error borrando %s: %v\n", d, err)
				} else {
					fmt.Fprintf(out, "      ✓ eliminado %s\n", d)
				}
			}
		} else {
			fmt.Fprintln(out, "    Usa `agy-gomemory doctor --clean-stale` para eliminarlos.")
		}
	} else {
		check(true, "huérfanos mcp/", "ninguno")
	}
	return nil
}

func fallbackText(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
