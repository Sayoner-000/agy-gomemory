//go:build !linux && !darwin

package privacy

import (
	"context"
	"fmt"
	"os"

	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

// Options configura la ejecución de agy dentro de un PTY con redacción de correos y ConfirmBox.
type Options struct {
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
	Stdin         *os.File
	Stdout        *os.File
	Stderr        *os.File
}

// Run devuelve error en sistemas aún no soportados por el wrapper PTY.
func Run(_ context.Context, _ Options) (int, error) {
	return 1, fmt.Errorf("el wrapper PTY (agy-gomemory run) actualmente solo está soportado en Linux y macOS")
}
