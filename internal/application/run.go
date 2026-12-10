package application

import (
	"context"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// RunWrappedInput agrupa los overrides de CLI para `agy-gomemory run`.
type RunWrappedInput struct {
	Command     string
	Mask        string
	MaskSet     bool
	Emails      []string
	Passthrough []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
}

// RunWrappedUseCase lanza agy dentro de un PTY con redacción de correo y ConfirmBox opcional.
type RunWrappedUseCase struct {
	env     ports.EnvPort
	paths   ports.PathResolverPort
	cfgRepo ports.ConfigRepository
	pty     ports.PTYRunnerPort
}

// NewRunWrappedUseCase construye RunWrappedUseCase.
func NewRunWrappedUseCase(
	env ports.EnvPort,
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	pty ports.PTYRunnerPort,
) *RunWrappedUseCase {
	return &RunWrappedUseCase{
		env:     env,
		paths:   paths,
		cfgRepo: cfgRepo,
		pty:     pty,
	}
}

// Execute prepara las opciones PTY y ejecuta el binario envuelto.
func (u *RunWrappedUseCase) Execute(ctx context.Context, in RunWrappedInput) (int, error) {
	p := u.paths.Resolve()
	cfg, err := u.cfgRepo.Load(ctx, p.Config)
	if err != nil {
		return 1, err
	}
	cfg.ApplyEnv(u.env.Getenv)

	pal, err := theme.Resolve(cfg.Palette, cfg.CustomTheme)
	if err != nil {
		pal, _ = theme.Resolve("gomemory", nil)
	}

	opts := ports.PTYRunOptions{
		Command:       u.env.Getenv("AGY_BIN"),
		Mask:          cfg.HideEmailMask,
		Emails:        append([]string(nil), cfg.HideEmails...),
		NoRedact:      !cfg.HideEmail,
		ConfirmBox:    cfg.ConfirmBox,
		ConfirmHotkey: cfg.ConfirmHotkey,
		Palette:       pal,
		Style:         cfg.Style,
		Color:         u.env.Getenv("NO_COLOR") == "",
		Stdin:         in.Stdin,
		Stdout:        in.Stdout,
		Stderr:        in.Stderr,
	}
	if envMask := u.env.Getenv("AGY_HIDE_MASK"); envMask != "" {
		opts.Mask = envMask
		opts.NoRedact = false
	}
	if envEmails := strings.TrimSpace(u.env.Getenv("AGY_HIDE_EMAIL")); envEmails != "" {
		opts.Emails = nil
		for _, e := range strings.Split(envEmails, ",") {
			if e = strings.TrimSpace(e); e != "" {
				opts.Emails = append(opts.Emails, e)
			}
		}
		opts.NoRedact = false
	}

	if in.Command != "" {
		opts.Command = in.Command
	}
	if in.MaskSet {
		opts.Mask = in.Mask
		opts.NoRedact = false
	}
	if len(in.Emails) > 0 {
		opts.Emails = in.Emails
		opts.NoRedact = false
	}
	opts.Args = in.Passthrough

	return u.pty.Run(ctx, opts)
}
