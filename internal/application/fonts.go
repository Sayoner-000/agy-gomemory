package application

import (
	"context"
	"fmt"
	"io"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
)

// FontsUseCase instala las Nerd Fonts embebidas en el directorio de fuentes del usuario.
type FontsUseCase struct {
	fonts ports.FontsPort
}

// NewFontsUseCase construye FontsUseCase.
func NewFontsUseCase(fonts ports.FontsPort) *FontsUseCase {
	return &FontsUseCase{fonts: fonts}
}

// Execute instala las fuentes embebidas e imprime el resumen en out.
func (u *FontsUseCase) Execute(ctx context.Context, out io.Writer) error {
	res, err := u.fonts.InstallBundled(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Nerd Fonts embebidas → %s\n", res.Dir)
	for _, f := range res.Installed {
		fmt.Fprintf(out, "  ✓ instalada    %s\n", f)
	}
	for _, f := range res.AlreadyPresent {
		fmt.Fprintf(out, "  · ya presente  %s\n", f)
	}
	if res.CacheRefreshed {
		fmt.Fprintln(out, "  ✓ caché de fuentes actualizada (fc-cache)")
	}
	fmt.Fprintln(out, "\nActiva FiraCode Nerd Font, JetBrainsMono Nerd Font o MesloLGS Nerd Font en tu terminal para disfrutar de --style powerline.")
	return nil
}
