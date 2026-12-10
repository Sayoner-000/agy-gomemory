package application

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// PreviewInput controla el renderizado de ejemplo.
type PreviewInput struct {
	Mutate      func(*config.Config) error
	Width       int
	NoFlow      bool
	AllPalettes bool
}

// PreviewUseCase dibuja la barra con datos de muestra.
type PreviewUseCase struct {
	env     ports.EnvPort
	clock   ports.ClockPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	term    ports.TerminalPort
}

// NewPreviewUseCase construye PreviewUseCase.
func NewPreviewUseCase(
	env ports.EnvPort,
	clock ports.ClockPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	term ports.TerminalPort,
) *PreviewUseCase {
	return &PreviewUseCase{
		env:     env,
		clock:   clock,
		paths:   paths,
		cfgRepo: cfgRepo,
		term:    term,
	}
}

// Execute renderiza la vista previa en out.
func (u *PreviewUseCase) Execute(ctx context.Context, in PreviewInput, out io.Writer) error {
	p := u.paths.Resolve()
	cfg, err := u.cfgRepo.Load(ctx, p.Config)
	if err != nil {
		return err
	}
	if in.Mutate != nil {
		if err := in.Mutate(&cfg); err != nil {
			return err
		}
	}

	width := 120
	if tw, ok := u.term.Width(out); ok && tw > 40 {
		width = tw
	}
	if in.Width >= 30 {
		width = in.Width
	}

	now := u.clock.Now()
	data, extras, turn := render.SampleData(width, now)
	if in.NoFlow {
		turn = nil
	}
	color := u.env.Getenv("NO_COLOR") == ""

	if in.AllPalettes {
		for _, pr := range theme.Presets() {
			c := cfg
			c.Palette = pr.Name
			fmt.Fprintf(out, "\n── %s (%s) ──\n", pr.Name, pr.Description)
			lines := render.ComposeLines(data, extras, turn, render.Options{
				Config:  c,
				Palette: pr.Palette,
				Color:   color,
				Width:   width,
				Now:     now,
			})
			fmt.Fprintln(out, strings.Join(lines, "\n"))
		}
		return nil
	}

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		return err
	}
	lines := render.ComposeLines(data, extras, turn, render.Options{
		Config:  cfg,
		Palette: pal,
		Color:   color,
		Width:   width,
		Now:     now,
	})
	fmt.Fprintln(out, strings.Join(lines, "\n"))
	return nil
}
