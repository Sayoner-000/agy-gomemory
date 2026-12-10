package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/theme"
)

// ParsedArgs almacena los argumentos posicionales y flags normalizados de la CLI.
type ParsedArgs struct {
	Pos       []string
	Flags     map[string]string
	Bools     map[string]bool
	SetColors []string
}

// ParseArgs interpreta los argumentos CLI de agy-gomemory.
func ParseArgs(args []string) ParsedArgs {
	pa := ParsedArgs{
		Flags: map[string]string{},
		Bools: map[string]bool{},
	}
	valueFlags := map[string]bool{
		"--palette":         true,
		"--style":           true,
		"--preset":          true,
		"--layout":          true,
		"--bar-mode":        true,
		"--scheme":          true,
		"--steps":           true,
		"--width":           true,
		"--brand":           true,
		"--hide-email-mask": true,
		"--hide-emails":     true,
		"--confirm-hotkey":  true,
		"--version":         true,
		"--repo":            true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-y" {
			pa.Bools["yes"] = true
			continue
		}
		if a == "--set-color" && i+1 < len(args) {
			pa.SetColors = append(pa.SetColors, args[i+1])
			i++
			continue
		}
		if valueFlags[a] && i+1 < len(args) {
			pa.Flags[strings.TrimPrefix(a, "--")] = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--") {
			if eq := strings.IndexByte(a, '='); eq > 0 {
				k := strings.TrimPrefix(a[:eq], "--")
				v := a[eq+1:]
				if k == "set-color" {
					pa.SetColors = append(pa.SetColors, v)
				} else {
					pa.Flags[k] = v
				}
			} else {
				pa.Bools[strings.TrimPrefix(a, "--")] = true
			}
			continue
		}
		pa.Pos = append(pa.Pos, a)
	}
	return pa
}

// ApplyFlagsToConfig aplica flags validándolos estrictamente en el borde CLI.
func ApplyFlagsToConfig(cfg *config.Config, pa ParsedArgs) error {
	if v, ok := pa.Flags["preset"]; ok {
		if !config.ValidPreset(v) {
			return fmt.Errorf("preset desconocido %q (usa cockpit, focus o studio)", v)
		}
		cfg.ApplyPreset(config.Preset(strings.ToLower(strings.TrimSpace(v))))
	}
	if v, ok := pa.Flags["palette"]; ok {
		if !theme.ValidPalette(v) {
			return fmt.Errorf("paleta desconocida %q", v)
		}
		cfg.Palette = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := pa.Flags["style"]; ok {
		if !theme.ValidStyle(v) {
			return fmt.Errorf("estilo desconocido %q (usa surface, capsule, powerline o clean)", v)
		}
		cfg.Style = theme.Style(strings.ToLower(strings.TrimSpace(v)))
	}
	if v, ok := pa.Flags["layout"]; ok {
		if !config.ValidLayout(v) {
			return fmt.Errorf("layout desconocido %q (usa columns o stack)", v)
		}
		cfg.Layout = config.Layout(strings.ToLower(strings.TrimSpace(v)))
	}
	if v, ok := pa.Flags["bar-mode"]; ok {
		if !config.ValidBarMode(v) {
			return fmt.Errorf("bar-mode desconocido %q (usa context, quota o both)", v)
		}
		cfg.BarMode = config.BarMode(strings.ToLower(strings.TrimSpace(v)))
	}
	if v, ok := pa.Flags["brand"]; ok && strings.TrimSpace(v) != "" {
		cfg.Brand = strings.TrimSpace(v)
	}
	if v, ok := pa.Flags["steps"]; ok {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 0 || n > 8 {
			return fmt.Errorf("valor inválido en --steps %q (usa un entero entre 0 y 8)", v)
		}
		cfg.FlowSteps = n
	}
	if pa.Bools["no-panel"] {
		cfg.Panel = false
	} else if pa.Bools["panel"] {
		cfg.Panel = true
	}
	if pa.Bools["no-mcp"] {
		cfg.MCP = false
	} else if pa.Bools["mcp"] {
		cfg.MCP = true
	}
	if pa.Bools["no-flow"] {
		cfg.Flow = false
	} else if pa.Bools["flow"] {
		cfg.Flow = true
	}
	if pa.Bools["stack"] {
		cfg.StackWithDefault = true
	} else if pa.Bools["no-stack"] {
		cfg.StackWithDefault = false
	}
	if pa.Bools["hide-email"] {
		cfg.HideEmail = true
	} else if pa.Bools["no-hide-email"] {
		cfg.HideEmail = false
	}
	if v, ok := pa.Flags["hide-email-mask"]; ok {
		cfg.HideEmailMask = v
	}
	if v, ok := pa.Flags["hide-emails"]; ok {
		var list []string
		for _, e := range strings.Split(v, ",") {
			if e = strings.TrimSpace(e); e != "" {
				list = append(list, e)
			}
		}
		cfg.HideEmails = list
	}
	if pa.Bools["confirm-box"] {
		cfg.ConfirmBox = true
	} else if pa.Bools["no-confirm-box"] {
		cfg.ConfirmBox = false
	}
	if v, ok := pa.Flags["confirm-hotkey"]; ok && strings.TrimSpace(v) != "" {
		cfg.ConfirmHotkey = strings.TrimSpace(v)
	}
	if pa.Bools["auto-hcd-clarify"] {
		cfg.AutoHCDClarify = true
	} else if pa.Bools["no-auto-hcd-clarify"] {
		cfg.AutoHCDClarify = false
	}
	if pa.Bools["reset-custom"] {
		cfg.CustomTheme = nil
	}
	for _, pair := range pa.SetColors {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || !theme.IsValidHex(v) {
			return fmt.Errorf("formato inválido en --set-color %q (usa rol=#RRGGBB)", pair)
		}
		if cfg.CustomTheme == nil {
			cfg.CustomTheme = map[string]string{}
		}
		cfg.CustomTheme[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	cfg.Normalize()
	return nil
}
