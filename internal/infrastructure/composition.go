package infrastructure

import (
	"io"

	"github.com/Sayoner-000/agy-gomemory/internal/adapters/primary/cli"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/primary/tui"
	fontadapter "github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/fs"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/github"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/pty"
	"github.com/Sayoner-000/agy-gomemory/internal/adapters/secondary/sys"
	"github.com/Sayoner-000/agy-gomemory/internal/application"
	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/privacy"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

// NewApp construye el grafo completo de dependencias en el composition root único (§4).
func NewApp(in io.Reader, out, errOut io.Writer) *cli.App {
	env := sys.NewOSEnv(nil)
	clock := sys.NewSystemClock()
	paths := sys.NewOSPathResolver(env)
	term := sys.NewOSTerminal()

	cfgRepo := fs.NewConfigRepo()
	turnRepo := fs.NewTurnRepo(paths)
	extrasCache := fs.NewExtrasCache(paths)
	installStorage := fs.NewInstallStorage(env)

	gitAdapter := sys.NewGitExecAdapter()
	hcdAdapter := sys.NewHCDExecAdapter()
	mcpAdapter := sys.NewMCPAdapter(paths)
	cmdRunner := sys.NewOSCommandRunner()
	fontsAdapter := fontadapter.NewAdapter(env)
	releaseClient := github.NewReleaseClient(nil)

	// Ventana flotante centrada encima de la interfaz de agy (estilo pi-gomemory).
	overlayFn := func(r io.Reader, w io.Writer, opts ports.PTYRunOptions, width, height int, req *privacy.OverlayRequest) (privacy.Action, error) {
		p := render.NewPainter(opts.Palette, opts.Style, opts.Color)
		return tui.RunOverlayInline(r, w, tui.ViewFromRequest(req), width, height, p)
	}
	ptyRunner := pty.NewRunner(env, overlayFn)
	wizardAdapter := tui.NewWizardAdapter(env, clock, paths, mcpAdapter)

	installUC := application.NewInstallUseCase(env, clock, paths, cfgRepo, installStorage, fontsAdapter, wizardAdapter)
	uninstallUC := application.NewUninstallUseCase(paths, installStorage, fontsAdapter)
	statusUC := application.NewStatusUseCase(paths, cfgRepo, installStorage, fontsAdapter)
	doctorUC := application.NewDoctorUseCase(env, paths, cfgRepo, installStorage, mcpAdapter, fontsAdapter)
	fontsUC := application.NewFontsUseCase(fontsAdapter)
	configUC := application.NewConfigUseCase(paths, cfgRepo, wizardAdapter, installUC)
	previewUC := application.NewPreviewUseCase(env, clock, paths, cfgRepo, term)
	updateUC := application.NewUpdateUseCase(env, paths, releaseClient, cmdRunner)
	runUC := application.NewRunWrappedUseCase(env, paths, cfgRepo, ptyRunner)
	statuslineUC := application.NewStatuslineUseCase(env, clock, paths, cfgRepo, turnRepo, extrasCache, gitAdapter, hcdAdapter, mcpAdapter)
	hookUC := application.NewHookUseCase(env, clock, paths, cfgRepo, turnRepo, hcdAdapter, extrasCache).
		WithOverlayNotifier(pty.NewOverlayNotifier(env))

	return cli.NewApp(cli.UseCases{
		Statusline: statuslineUC,
		Hook:       hookUC,
		Install:    installUC,
		Uninstall:  uninstallUC,
		Status:     statusUC,
		Doctor:     doctorUC,
		Fonts:      fontsUC,
		Config:     configUC,
		Preview:    previewUC,
		Update:     updateUC,
		RunWrapped: runUC,
	}, in, out, errOut)
}
