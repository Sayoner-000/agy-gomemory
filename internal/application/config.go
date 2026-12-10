package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// ConfigInput define los parámetros para el subcomando config.
type ConfigInput struct {
	Show         bool
	HasMutations bool
	Mutate       func(*config.Config) error
}

// ConfigUseCase muestra o actualiza config.json (o abre el wizard si no hay flags).
type ConfigUseCase struct {
	paths     ports.PathResolverPort
	cfgRepo   ports.ConfigRepository
	wizard    ports.WizardPort
	installer *InstallUseCase
}

// NewConfigUseCase construye ConfigUseCase.
func NewConfigUseCase(
	paths ports.PathResolverPort,
	cfgRepo ports.ConfigRepository,
	wizard ports.WizardPort,
	installer *InstallUseCase,
) *ConfigUseCase {
	return &ConfigUseCase{
		paths:     paths,
		cfgRepo:   cfgRepo,
		wizard:    wizard,
		installer: installer,
	}
}

// Execute ejecuta el subcomando config.
func (u *ConfigUseCase) Execute(ctx context.Context, in ConfigInput, stdin io.Reader, out io.Writer) error {
	p := u.paths.Resolve()
	cfg, err := u.cfgRepo.Load(ctx, p.Config)
	if err != nil {
		return err
	}
	if in.Show {
		raw, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return fmt.Errorf("serializar config: %w", err)
		}
		fmt.Fprintln(out, string(raw))
		return nil
	}
	if !in.HasMutations && u.wizard != nil && u.wizard.IsInteractive(stdin, out) {
		opts, err := u.wizard.Run(ctx, cfg, stdin, out)
		if err != nil {
			if errors.Is(err, ports.ErrWizardCancelled) {
				fmt.Fprintln(out, "Sin cambios.")
				return nil
			}
			return err
		}
		return u.installer.Execute(ctx, opts, out)
	}
	if in.Mutate != nil {
		if err := in.Mutate(&cfg); err != nil {
			return err
		}
	}
	if _, err := theme.Resolve(cfg.Palette, cfg.CustomTheme); err != nil {
		return err
	}
	if err := u.cfgRepo.Save(ctx, p.Config, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "✓ Configuración guardada en %s (paleta=%s, estilo=%s, preset=%s, layout=%s)\n",
		p.Config, cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)
	return nil
}
