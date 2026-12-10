package install

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/fonts"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
)

const (
	HookKey         = "agy-gomemory-flow"
	DefaultScheme   = "tokyo night"
	ShellBlockStart = "# >>> agy-gomemory hide-email >>>"
	ShellBlockEnd   = "# <<< agy-gomemory hide-email <<<"
	ShimMarker      = "# agy-gomemory-shim"
	ShimRealName    = ".agy-real"
)

// Options controla la instalación de agy-gomemory.
type Options struct {
	Config        config.Config
	Scheme        string
	NoScheme      bool
	StackSet      bool
	Stack         bool
	SetupMCPs     []string // nombres a asegurar en mcp_config.json (ej. gomemory, codegraph)
	ApplySettings bool
	ApplyHooks    bool
	ApplyMCPs     bool
	ApplyShell    bool
	ApplyFonts    bool
	DryRun        bool
	SourceBinary  string
}

// DefaultOptions devuelve opciones estándar con todo habilitado.
func DefaultOptions(cfg config.Config) Options {
	return Options{
		Config:        cfg,
		SetupMCPs:     []string{"gomemory", "codegraph"},
		ApplySettings: true,
		ApplyHooks:    true,
		ApplyMCPs:     true,
		ApplyShell:    true,
		ApplyFonts:    true,
	}
}

// UninstallOptions controla la desinstalación.
type UninstallOptions struct {
	Full  bool
	Force bool
}

// PrevValue registra si una clave existía antes de instalar y su valor.
type PrevValue struct {
	Present bool `json:"present"`
	Value   any  `json:"value,omitempty"`
}

// HooksState registra el cambio aplicado en hooks.json.
type HooksState struct {
	Path     string    `json:"path"`
	Applied  any       `json:"applied"`
	Previous PrevValue `json:"previous"`
}

// MCPState registra los servidores añadidos por agy-gomemory en mcp_config.json.
type MCPState struct {
	Path  string   `json:"path"`
	Added []string `json:"added"`
}

// ShellState registra el bloque de función agy() gestionado en los perfiles de shell.
type ShellState struct {
	Path       string   `json:"path"`
	ExtraPaths []string `json:"extra_paths,omitempty"`
}

// ShimState registra el envoltorio transparente instalado sobre el binario agy.
type ShimState struct {
	Path     string `json:"path"`
	RealPath string `json:"real_path"`
}

// FontsState registra las fuentes Nerd Font instaladas por agy-gomemory.
type FontsState struct {
	Dir       string   `json:"dir"`
	Installed []string `json:"installed,omitempty"`
}

// State se persiste en state.json para permitir status y rollback exacto.
type State struct {
	Version      string               `json:"version"`
	InstalledAt  string               `json:"installedAt"`
	UpdatedAt    string               `json:"updatedAt"`
	SettingsPath string               `json:"settingsPath"`
	Applied      map[string]any       `json:"applied"`
	Previous     map[string]PrevValue `json:"previous"`
	Hooks        *HooksState          `json:"hooks,omitempty"`
	MCP          *MCPState            `json:"mcp,omitempty"`
	Shell        *ShellState          `json:"shell,omitempty"`
	Shim         *ShimState           `json:"shim,omitempty"`
	LinkPath     string               `json:"link_path,omitempty"`
	Fonts        *FontsState          `json:"fonts,omitempty"`
}

func quoteArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")
	return `"` + r.Replace(s) + `"`
}

func readJSONObject(file string) (map[string]any, []byte, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil, nil
		}
		return nil, nil, fmt.Errorf("leer %s: %w", file, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return map[string]any{}, raw, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, raw, fmt.Errorf("%s no es JSON válido (%w); repáralo antes de continuar. No se ha modificado", file, err)
	}
	if obj == nil {
		return nil, raw, fmt.Errorf("%s debe ser un objeto JSON", file)
	}
	return obj, raw, nil
}

func writeJSONAtomic(file string, data any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("crear directorio %s: %w", filepath.Dir(file), err)
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar %s: %w", file, err)
	}
	raw = append(raw, '\n')
	tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("escribir temporal %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renombrar %s: %w", file, err)
	}
	return nil
}

func sameJSON(a, b any) bool {
	aj, err1 := json.Marshal(a)
	bj, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return reflect.DeepEqual(a, b)
	}
	return string(aj) == string(bj)
}

// ReadState lee state.json si existe (nil si no está instalado).
func ReadState(file string) *State {
	return readState(file)
}

func readState(file string) *State {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var st State
	if json.Unmarshal(raw, &st) != nil {
		return nil
	}
	return &st
}

func copyBinaryAtomic(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("crear directorio destino: %w", err)
	}
	srcAbs, _ := filepath.Abs(src)
	dstAbs, _ := filepath.Abs(dst)
	if srcAbs == dstAbs {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("abrir binario origen %s: %w", src, err)
	}
	defer in.Close()

	tmp := fmt.Sprintf("%s.%d.tmp", dst, os.Getpid())
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("crear binario temporal %s: %w", tmp, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("copiar binario: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cerrar binario temporal: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("instalar binario en %s: %w", dst, err)
	}
	return nil
}

func hookGroup(binPath string) map[string]any {
	cmd := []any{
		map[string]any{
			"type":    "command",
			"command": quoteArg(binPath) + " hook",
			"timeout": 5,
		},
	}
	return map[string]any{
		"enabled":       true,
		"PreInvocation": cmd,
		"PreToolUse":    []any{map[string]any{"hooks": cmd}},
		"PostToolUse":   []any{map[string]any{"hooks": cmd}},
		"Stop":          cmd,
	}
}

// ResolveShellRC determina el archivo de inicio de shell (.bashrc o .zshrc) del usuario.
// Devuelve "" si HOME no está definido (p. ej. en pruebas aisladas).
func ResolveShellRC(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if rc := strings.TrimSpace(getenv("AGY_GOMEMORY_SHELL_RC")); rc != "" {
		return rc
	}
	home := strings.TrimSpace(getenv("HOME"))
	if home == "" {
		return ""
	}
	if filepath.Base(strings.TrimSpace(getenv("SHELL"))) == "zsh" {
		return filepath.Join(home, ".zshrc")
	}
	return filepath.Join(home, ".bashrc")
}

func shellWrapperBlock(binPath string) string {
	return ShellBlockStart + "\n" +
		"agy() {\n" +
		"  " + quoteArg(binPath) + " run \"$@\"\n" +
		"}\n" +
		ShellBlockEnd
}

func stripShellBlock(content string) (string, bool) {
	startIdx := strings.Index(content, ShellBlockStart)
	if startIdx < 0 {
		return content, false
	}
	endIdx := strings.Index(content[startIdx:], ShellBlockEnd)
	if endIdx < 0 {
		return content, false
	}
	endPos := startIdx + endIdx + len(ShellBlockEnd)
	if endPos < len(content) && content[endPos] == '\n' {
		endPos++
	}
	before := content[:startIdx]
	after := content[endPos:]
	// Retirar una línea en blanco separadora añadida antes del bloque.
	if strings.HasSuffix(before, "\n\n") && (after == "" || strings.HasPrefix(after, "\n")) {
		before = strings.TrimSuffix(before, "\n")
	}
	return before + after, true
}

func writeTextAtomic(file, content string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("crear directorio %s: %w", filepath.Dir(file), err)
	}
	tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, []byte(content), perm); err != nil {
		return fmt.Errorf("escribir temporal %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renombrar %s: %w", file, err)
	}
	return nil
}

func upsertShellBlock(rcPath, binPath string) error {
	perm := os.FileMode(0o644)
	var content string
	if info, err := os.Stat(rcPath); err == nil {
		perm = info.Mode().Perm()
		raw, err := os.ReadFile(rcPath)
		if err != nil {
			return fmt.Errorf("leer %s: %w", rcPath, err)
		}
		content = string(raw)
	}
	cleaned, _ := stripShellBlock(content)
	var b strings.Builder
	b.WriteString(cleaned)
	if cleaned != "" && !strings.HasSuffix(cleaned, "\n") {
		b.WriteByte('\n')
	}
	if cleaned != "" && !strings.HasSuffix(cleaned, "\n\n") {
		b.WriteByte('\n')
	}
	b.WriteString(shellWrapperBlock(binPath))
	b.WriteByte('\n')
	return writeTextAtomic(rcPath, b.String(), perm)
}

func removeShellBlock(rcPath string) (bool, error) {
	if rcPath == "" {
		return false, nil
	}
	info, err := os.Stat(rcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	raw, err := os.ReadFile(rcPath)
	if err != nil {
		return false, err
	}
	cleaned, changed := stripShellBlock(string(raw))
	if !changed {
		return false, nil
	}
	return true, writeTextAtomic(rcPath, cleaned, info.Mode().Perm())
}

func shellBlockPresent(rcPath string) bool {
	if rcPath == "" {
		return false
	}
	raw, err := os.ReadFile(rcPath)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), ShellBlockStart) && strings.Contains(string(raw), ShellBlockEnd)
}

// IsShimFile indica si path es un shim gestionado por agy-gomemory.
func IsShimFile(path string) bool {
	if path == "" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	return strings.Contains(string(buf[:n]), ShimMarker)
}

func resolveAgyBinary(getenv func(string) string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	isExecFile := func(p string) bool {
		if p == "" {
			return false
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			return false
		}
		return info.Mode()&0o111 != 0
	}
	if explicit := strings.TrimSpace(getenv("AGY_BIN")); isExecFile(explicit) {
		return explicit
	}
	if home := strings.TrimSpace(getenv("HOME")); home != "" {
		cand := filepath.Join(home, ".local", "bin", "agy")
		if isExecFile(cand) {
			return cand
		}
	}
	for _, dir := range filepath.SplitList(getenv("PATH")) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, "agy")
		if isExecFile(cand) {
			return cand
		}
	}
	return ""
}

func shimScript(binPath, realPath string) string {
	return "#!/bin/sh\n" +
		ShimMarker + "\n" +
		"if [ -x " + quoteArg(binPath) + " ]; then\n" +
		"  exec " + quoteArg(binPath) + " run --bin " + quoteArg(realPath) + " \"$@\"\n" +
		"fi\n" +
		"exec " + quoteArg(realPath) + " \"$@\"\n"
}

func installAgyShim(agyPath, binPath string) (*ShimState, error) {
	realPath := filepath.Join(filepath.Dir(agyPath), ShimRealName)
	if IsShimFile(agyPath) {
		if _, err := os.Stat(realPath); err != nil {
			return nil, fmt.Errorf("shim existente sin binario real %s: %w", realPath, err)
		}
		if err := writeTextAtomic(agyPath, shimScript(binPath, realPath), 0o755); err != nil {
			return nil, err
		}
		return &ShimState{Path: agyPath, RealPath: realPath}, nil
	}
	if err := os.Rename(agyPath, realPath); err != nil {
		return nil, err
	}
	if err := writeTextAtomic(agyPath, shimScript(binPath, realPath), 0o755); err != nil {
		_ = os.Rename(realPath, agyPath)
		return nil, err
	}
	return &ShimState{Path: agyPath, RealPath: realPath}, nil
}

func restoreAgyShim(ss *ShimState) (bool, error) {
	if ss == nil || ss.Path == "" || ss.RealPath == "" {
		return false, nil
	}
	if _, err := os.Stat(ss.RealPath); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if IsShimFile(ss.Path) {
		if err := os.Rename(ss.RealPath, ss.Path); err != nil {
			return false, err
		}
		return true, nil
	}
	// Si agy fue sobrescrito por su propio actualizador, limpiar el .agy-real residual.
	_ = os.Remove(ss.RealPath)
	return false, nil
}

func installBinLink(binPath, linkPath string) (string, error) {
	if linkPath == "" {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		if err := copyBinaryAtomic(binPath, linkPath); err != nil {
			return "", err
		}
		return linkPath, nil
	}
	if fi, err := os.Lstat(linkPath); err == nil && fi.Mode()&os.ModeSymlink == 0 {
		// No sobrescribir un binario regular distinto gestionado por el usuario.
		return "", nil
	}
	tmp := fmt.Sprintf("%s.agy-gomemory-%d.tmp", linkPath, os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(binPath, tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, linkPath); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return linkPath, nil
}

func removeBinLink(linkPath, binPath string) bool {
	if linkPath == "" {
		return false
	}
	fi, err := os.Lstat(linkPath)
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(linkPath); err == nil && target == binPath {
			return os.Remove(linkPath) == nil
		}
	}
	return false
}

// Install aplica la configuración en settings.json, hooks.json y mcp_config.json de forma atómica.
func Install(_ context.Context, opts Options, getenv func(string) string, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	p := config.ResolvePaths(getenv)
	settingsData, settingsRaw, err := readJSONObject(p.Settings)
	if err != nil {
		return err
	}
	state := readState(p.State)

	cfg := opts.Config
	cfg.Version = config.Version
	cfg.Normalize()
	if memBin, err := exec.LookPath("mem"); err == nil {
		cfg.MemPath = memBin
	}
	if cgBin, err := exec.LookPath("codegraph"); err == nil {
		cfg.CodegraphPath = cgBin
	}
	if gitBin, err := exec.LookPath("git"); err == nil {
		cfg.GitPath = gitBin
	}

	// Preservar stack_with_default si ya existía en settings.json y no se forzó flag.
	stackWithDefault := cfg.StackWithDefault
	if opts.StackSet {
		stackWithDefault = opts.Stack
		cfg.StackWithDefault = stackWithDefault
	} else if existingSL, ok := settingsData["statusLine"].(map[string]any); ok {
		if b, ok := existingSL["stack_with_default"].(bool); ok && b {
			stackWithDefault = true
			cfg.StackWithDefault = true
		}
	}

	statusLine := map[string]any{
		"type":    "command",
		"command": quoteArg(p.Binary) + " statusline",
	}
	if stackWithDefault {
		statusLine["stack_with_default"] = true
	}

	applied := map[string]any{}
	if opts.ApplySettings {
		applied["statusLine"] = statusLine
		if !opts.NoScheme {
			if strings.TrimSpace(opts.Scheme) != "" {
				applied["colorScheme"] = strings.TrimSpace(opts.Scheme)
			} else if state != nil && state.Applied != nil && state.Applied["colorScheme"] != nil && sameJSON(settingsData["colorScheme"], state.Applied["colorScheme"]) {
				applied["colorScheme"] = state.Applied["colorScheme"]
			} else if _, exists := settingsData["colorScheme"]; !exists {
				applied["colorScheme"] = DefaultScheme
			}
		}
	}

	previous := map[string]PrevValue{}
	if state != nil && state.Previous != nil {
		for k, v := range state.Previous {
			previous[k] = v
		}
	}
	for k := range applied {
		if _, ok := previous[k]; ok {
			continue
		}
		v, exists := settingsData[k]
		previous[k] = PrevValue{Present: exists, Value: v}
	}

	var hooksData map[string]any
	if opts.ApplyHooks && cfg.Flow {
		hooksData, _, err = readJSONObject(p.Hooks)
		if err != nil {
			return err
		}
	}

	var mcpData map[string]any
	var mcpToAdd []string
	if opts.ApplyMCPs && len(opts.SetupMCPs) > 0 {
		mcpData, _, err = readJSONObject(p.MCPConfig)
		if err != nil {
			return err
		}
		servers, ok := mcpData["mcpServers"].(map[string]any)
		if !ok || servers == nil {
			servers = map[string]any{}
			mcpData["mcpServers"] = servers
		}
		managed := mcp.ManagedServers()
		for _, name := range opts.SetupMCPs {
			if _, ok := managed[name]; !ok {
				continue
			}
			if _, exists := servers[name]; !exists {
				mcpToAdd = append(mcpToAdd, name)
			}
		}
	}

	shellRC := ResolveShellRC(getenv)
	needShell := cfg.HideEmail || cfg.ConfirmBox
	fmt.Fprintf(out, "settings: %s\n", p.Settings)
	for k, v := range applied {
		vj, _ := json.Marshal(v)
		fmt.Fprintf(out, "  %s → %s\n", k, string(vj))
	}
	fmt.Fprintf(out, "hooks:    %s (%v)\n", p.Hooks, opts.ApplyHooks && cfg.Flow)
	fmt.Fprintf(out, "mcps:     %s (añadir: %v)\n", p.MCPConfig, mcpToAdd)
	if shellRC != "" {
		fmt.Fprintf(out, "shell:    %s (wrapper PTY=%v · hide_email=%v · confirm_box=%v)\n", shellRC, opts.ApplyShell && needShell, cfg.HideEmail, cfg.ConfirmBox)
	}
	if opts.ApplyFonts {
		if fontDir := fonts.UserFontDir(runtime.GOOS, getenv); fontDir != "" {
			fmt.Fprintf(out, "fuentes:  %s (Nerd Fonts embebidas: FiraCode, JetBrainsMono, MesloLGS, Symbols)\n", fontDir)
		}
	}
	fmt.Fprintf(out, "perfil:   paleta=%s · estilo=%s · preset=%s · layout=%s\n", cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)

	if opts.DryRun {
		fmt.Fprintln(out, "\n--dry-run: no se ha escrito nada.")
		return nil
	}

	if err := os.MkdirAll(p.InstallDir, 0o755); err != nil {
		return fmt.Errorf("crear directorio de instalación: %w", err)
	}
	if state == nil && settingsRaw != nil {
		if err := os.WriteFile(p.Backup, settingsRaw, 0o644); err != nil {
			return fmt.Errorf("guardar backup de settings: %w", err)
		}
	}

	srcBin := opts.SourceBinary
	if srcBin == "" {
		srcBin, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolver binario actual: %w", err)
		}
	}
	if err := copyBinaryAtomic(srcBin, p.Binary); err != nil {
		return err
	}
	linkPath := ""
	if state != nil {
		linkPath = state.LinkPath
	}
	if createdLink, linkErr := installBinLink(p.Binary, p.BinLink); linkErr == nil && createdLink != "" {
		linkPath = createdLink
	}
	if err := config.SaveAtomic(p.Config, cfg); err != nil {
		return err
	}

	var hooksState *HooksState
	if state != nil {
		hooksState = state.Hooks
	}
	if opts.ApplyHooks {
		if cfg.Flow {
			group := hookGroup(p.Binary)
			prev := PrevValue{}
			if hooksState != nil {
				prev = hooksState.Previous
			} else {
				v, exists := hooksData[HookKey]
				prev = PrevValue{Present: exists, Value: v}
			}
			hooksData[HookKey] = group
			if err := writeJSONAtomic(p.Hooks, hooksData); err != nil {
				return err
			}
			hooksState = &HooksState{Path: p.Hooks, Applied: group, Previous: prev}
		} else if hooksState != nil {
			restoreHooks(hooksState, false, out)
			hooksState = nil
		}
	}

	var mcpState *MCPState
	if state != nil {
		mcpState = state.MCP
	}
	if opts.ApplyMCPs && len(mcpToAdd) > 0 {
		servers := mcpData["mcpServers"].(map[string]any)
		managed := mcp.ManagedServers()
		for _, name := range mcpToAdd {
			def := managed[name]
			servers[name] = map[string]any{
				"command": def.Command,
				"args":    def.Args,
			}
		}
		if err := writeJSONAtomic(p.MCPConfig, mcpData); err != nil {
			return err
		}
		addedSet := map[string]bool{}
		if mcpState != nil {
			for _, s := range mcpState.Added {
				addedSet[s] = true
			}
		}
		for _, s := range mcpToAdd {
			addedSet[s] = true
		}
		var allAdded []string
		for s := range addedSet {
			allAdded = append(allAdded, s)
		}
		mcpState = &MCPState{Path: p.MCPConfig, Added: allAdded}
	}

	if opts.ApplySettings && len(applied) > 0 {
		for k, v := range applied {
			settingsData[k] = v
		}
		if err := writeJSONAtomic(p.Settings, settingsData); err != nil {
			return err
		}
	}

	var shellState *ShellState
	var shimState *ShimState
	if state != nil {
		shellState = state.Shell
		shimState = state.Shim
	}
	cleanLegacyShellBlocks := func() {
		var rcs []string
		seen := map[string]bool{}
		addRC := func(rc string) {
			if rc != "" && !seen[rc] {
				seen[rc] = true
				rcs = append(rcs, rc)
			}
		}
		if shellState != nil {
			addRC(shellState.Path)
			for _, extra := range shellState.ExtraPaths {
				addRC(extra)
			}
		}
		addRC(shellRC)
		if strings.TrimSpace(getenv("AGY_GOMEMORY_SHELL_RC")) == "" {
			if home := strings.TrimSpace(getenv("HOME")); home != "" {
				addRC(filepath.Join(home, ".zshrc"))
				addRC(filepath.Join(home, ".bashrc"))
			}
		}
		for _, rc := range rcs {
			_, _ = removeShellBlock(rc)
		}
		shellState = nil
	}
	if opts.ApplyShell {
		if needShell {
			shimInstalled := false
			if agyBin := resolveAgyBinary(getenv); agyBin != "" {
				if ss, err := installAgyShim(agyBin, p.Binary); err == nil && ss != nil {
					shimState = ss
					shimInstalled = true
					cleanLegacyShellBlocks()
				}
			}
			if !shimInstalled && shellRC != "" {
				if err := upsertShellBlock(shellRC, p.Binary); err != nil {
					return err
				}
				var extraRCs []string
				if strings.TrimSpace(getenv("AGY_GOMEMORY_SHELL_RC")) == "" {
					if home := strings.TrimSpace(getenv("HOME")); home != "" {
						for _, cand := range []string{filepath.Join(home, ".zshrc"), filepath.Join(home, ".bashrc")} {
							if cand == shellRC {
								continue
							}
							if _, err := os.Stat(cand); err == nil {
								if err := upsertShellBlock(cand, p.Binary); err == nil {
									extraRCs = append(extraRCs, cand)
								}
							}
						}
					}
				}
				shellState = &ShellState{Path: shellRC, ExtraPaths: extraRCs}
			}
		} else {
			if restored, err := restoreAgyShim(shimState); err == nil && restored {
				fmt.Fprintf(out, "✓ %s: binario original agy restaurado\n", shimState.Path)
			}
			shimState = nil
			if shellState != nil {
				for _, rc := range append([]string{shellState.Path}, shellState.ExtraPaths...) {
					if removed, err := removeShellBlock(rc); err == nil && removed {
						fmt.Fprintf(out, "✓ %s: bloque agy-gomemory retirado\n", rc)
					}
				}
				shellState = nil
			}
		}
	}

	var fontsState *FontsState
	if state != nil {
		fontsState = state.Fonts
	}
	var fontRes fonts.InstallResult
	if opts.ApplyFonts {
		if fontDir := fonts.UserFontDir(runtime.GOOS, getenv); fontDir != "" {
			var fErr error
			fontRes, fErr = fonts.InstallBundled(context.Background(), getenv)
			if fErr != nil {
				fmt.Fprintf(out, "· fuentes: aviso al instalar Nerd Fonts (%v)\n", fErr)
			} else {
				seen := map[string]bool{}
				var all []string
				if fontsState != nil && fontsState.Dir == fontRes.Dir {
					for _, name := range fontsState.Installed {
						if !seen[name] {
							seen[name] = true
							all = append(all, name)
						}
					}
				}
				for _, name := range fontRes.Installed {
					if !seen[name] {
						seen[name] = true
						all = append(all, name)
					}
				}
				fontsState = &FontsState{Dir: fontRes.Dir, Installed: all}
			}
		}
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	installedAt := nowISO
	if state != nil && state.InstalledAt != "" {
		installedAt = state.InstalledAt
	}
	mergedApplied := map[string]any{}
	if state != nil && state.Applied != nil {
		for k, v := range state.Applied {
			mergedApplied[k] = v
		}
	}
	for k, v := range applied {
		mergedApplied[k] = v
	}

	if err := writeJSONAtomic(p.State, State{
		Version:      config.Version,
		InstalledAt:  installedAt,
		UpdatedAt:    nowISO,
		SettingsPath: p.Settings,
		Applied:      mergedApplied,
		Previous:     previous,
		Hooks:        hooksState,
		MCP:          mcpState,
		Shell:        shellState,
		Shim:         shimState,
		LinkPath:     linkPath,
		Fonts:        fontsState,
	}); err != nil {
		return err
	}

	fmt.Fprintf(out, "\n✓ Instalado en %s\n", p.InstallDir)
	if linkPath != "" {
		fmt.Fprintf(out, "  · Comando global enlazado en %s (usa `agy-gomemory update` para actualizar).\n", linkPath)
	}
	if cfg.MemPath == "" {
		fmt.Fprintln(out, "  · mem no está en el PATH (instálalo para activar gomemory MCP y HCD).")
	}
	if cfg.CodegraphPath == "" {
		fmt.Fprintln(out, "  · codegraph no está en el PATH (instálalo para activar el grafo de código).")
	}
	if shimState != nil {
		fmt.Fprintf(out, "  · Enmascaramiento PTY automático activo en %s (hide_email=%v · popup_dinamico=%v; sin recargar shell).\n",
			shimState.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else if shellState != nil {
		fmt.Fprintf(out, "  · Wrapper PTY configurado en %s (hide_email=%v · popup_dinamico=%v [/socratica, /plan, HCD]; ejecuta `source %s` o abre otra terminal).\n",
			shellState.Path, cfg.HideEmail, cfg.AutoHCDClarify, shellState.Path)
	}
	if fontRes.Dir != "" {
		fmt.Fprintf(out, "  · Nerd Fonts en %s (%d instaladas, %d ya presentes: FiraCode, JetBrainsMono, MesloLGS, Symbols).\n",
			fontRes.Dir, len(fontRes.Installed), len(fontRes.AlreadyPresent))
	}
	fmt.Fprintln(out, "  Reinicia agy para verlo. Para deshacerlo: agy-gomemory uninstall")
	return nil
}

func restoreHooks(hs *HooksState, force bool, out io.Writer) {
	if hs == nil {
		return
	}
	data, _, err := readJSONObject(hs.Path)
	if err != nil {
		fmt.Fprintf(out, "· hooks.json: %v\n", err)
		return
	}
	if !sameJSON(data[HookKey], hs.Applied) && !force {
		if _, ok := data[HookKey]; ok {
			fmt.Fprintf(out, "· %s: lo cambiaste después de instalar; se deja como está (--force).\n", HookKey)
		}
		return
	}
	if hs.Previous.Present {
		data[HookKey] = hs.Previous.Value
	} else {
		delete(data, HookKey)
	}
	if err := writeJSONAtomic(hs.Path, data); err != nil {
		fmt.Fprintf(out, "· hooks.json: %v\n", err)
		return
	}
	fmt.Fprintf(out, "✓ hooks.json: grupo %s retirado\n", HookKey)
}

func restoreMCPs(ms *MCPState, out io.Writer) {
	if ms == nil || len(ms.Added) == 0 {
		return
	}
	data, _, err := readJSONObject(ms.Path)
	if err != nil {
		fmt.Fprintf(out, "· mcp_config.json: %v\n", err)
		return
	}
	servers, ok := data["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		return
	}
	removed := 0
	for _, name := range ms.Added {
		if _, exists := servers[name]; exists {
			delete(servers, name)
			removed++
		}
	}
	if removed > 0 {
		if err := writeJSONAtomic(ms.Path, data); err != nil {
			fmt.Fprintf(out, "· mcp_config.json: %v\n", err)
			return
		}
		fmt.Fprintf(out, "✓ mcp_config.json: retirados %d servidores añadidos por agy-gomemory\n", removed)
	}
}

// Uninstall revierte los cambios de agy-gomemory y borra el directorio de instalación.
func Uninstall(_ context.Context, opts UninstallOptions, getenv func(string) string, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	p := config.ResolvePaths(getenv)
	state := readState(p.State)
	if state == nil {
		fmt.Fprintln(out, "agy-gomemory no está instalado (no hay estado que deshacer).")
		return nil
	}

	if opts.Full {
		if _, err := os.Stat(p.Backup); err == nil {
			raw, err := os.ReadFile(p.Backup)
			if err != nil {
				return fmt.Errorf("leer backup: %w", err)
			}
			tmp := p.Settings + ".agy-gomemory-restore.tmp"
			if err := os.WriteFile(tmp, raw, 0o644); err != nil {
				return fmt.Errorf("escribir restore temporal: %w", err)
			}
			if err := os.Rename(tmp, p.Settings); err != nil {
				_ = os.Remove(tmp)
				return fmt.Errorf("restaurar settings: %w", err)
			}
			fmt.Fprintf(out, "✓ settings.json restaurado íntegro desde %s\n", p.Backup)
		} else {
			_ = os.Remove(p.Settings)
			fmt.Fprintln(out, "✓ settings.json no existía antes de instalar: eliminado.")
		}
	} else {
		data, _, err := readJSONObject(p.Settings)
		if err != nil {
			return err
		}
		changed := false
		for k, v := range state.Applied {
			if !sameJSON(data[k], v) && !opts.Force {
				fmt.Fprintf(out, "· %s: lo cambiaste después de instalar; se deja como está (usa --force).\n", k)
				continue
			}
			prev := state.Previous[k]
			if prev.Present {
				data[k] = prev.Value
			} else {
				delete(data, k)
			}
			changed = true
			fmt.Fprintf(out, "✓ %s restaurado\n", k)
		}
		if changed {
			if err := writeJSONAtomic(p.Settings, data); err != nil {
				return err
			}
		}
	}

	restoreHooks(state.Hooks, opts.Force, out)
	restoreMCPs(state.MCP, out)
	if state.Shim != nil {
		if restored, err := restoreAgyShim(state.Shim); err != nil {
			fmt.Fprintf(out, "· shim %s: %v\n", state.Shim.Path, err)
		} else if restored {
			fmt.Fprintf(out, "✓ %s: binario original agy restaurado\n", state.Shim.Path)
		}
	}
	if state.LinkPath != "" {
		if removeBinLink(state.LinkPath, p.Binary) {
			fmt.Fprintf(out, "✓ %s: enlace global retirado\n", state.LinkPath)
		}
	}
	if state.Shell != nil {
		for _, rc := range append([]string{state.Shell.Path}, state.Shell.ExtraPaths...) {
			if removed, err := removeShellBlock(rc); err != nil {
				fmt.Fprintf(out, "· %s: %v\n", rc, err)
			} else if removed {
				fmt.Fprintf(out, "✓ %s: bloque agy-gomemory hide-email retirado\n", rc)
			}
		}
	}
	if state.Fonts != nil && len(state.Fonts.Installed) > 0 {
		if removed := fonts.Uninstall(context.Background(), state.Fonts.Dir, state.Fonts.Installed); len(removed) > 0 {
			fmt.Fprintf(out, "✓ fuentes: retiradas %d Nerd Fonts instaladas por agy-gomemory\n", len(removed))
		}
	}

	_ = os.RemoveAll(p.InstallDir)
	_ = os.RemoveAll(filepath.Join(os.TempDir(), "agy-gomemory"))
	fmt.Fprintf(out, "✓ Eliminado %s. Reinicia agy.\n", p.InstallDir)
	return nil
}

// PrintStatus imprime el estado actual de instalación.
func PrintStatus(_ context.Context, getenv func(string) string, out io.Writer) {
	p := config.ResolvePaths(getenv)
	state := readState(p.State)
	fmt.Fprintf(out, "settings: %s\n", p.Settings)
	if state == nil {
		fmt.Fprintln(out, "estado:   no instalado")
		return
	}
	data, _, err := readJSONObject(p.Settings)
	if err != nil {
		fmt.Fprintf(out, "aviso:    %v\n", err)
	}
	cfg, _ := config.Load(p.Config)
	fmt.Fprintf(out, "estado:   instalado (v%s, %s)\n", state.Version, state.InstalledAt)
	binMark := "✓"
	if _, err := os.Stat(p.Binary); err != nil {
		binMark = "✗ falta (reinstala)"
	}
	fmt.Fprintf(out, "binario:  %s %s\n", p.Binary, binMark)
	if state.LinkPath != "" {
		linkMark := "✓"
		if _, err := os.Stat(state.LinkPath); err != nil {
			linkMark = "✗ falta"
		}
		fmt.Fprintf(out, "cli PATH: %s %s\n", state.LinkPath, linkMark)
	}
	for k, v := range state.Applied {
		if sameJSON(data[k], v) {
			fmt.Fprintf(out, "%s: ✓ aplicado\n", k)
		} else {
			fmt.Fprintf(out, "%s: ✗ cambiado\n", k)
		}
	}
	if state.Hooks != nil {
		hData, _, _ := readJSONObject(state.Hooks.Path)
		mark := "✗"
		if sameJSON(hData[HookKey], state.Hooks.Applied) {
			mark = "✓"
		}
		fmt.Fprintf(out, "flujo:    %s hook %s · %d pasos · loopBreaker=%v\n", mark, HookKey, cfg.FlowSteps, cfg.LoopBreaker)
	} else {
		fmt.Fprintln(out, "flujo:    desactivado")
	}
	if state.Shim != nil {
		mark := "✗"
		if IsShimFile(state.Shim.Path) {
			mark = "✓"
		}
		fmt.Fprintf(out, "pty:      %s shim automático (%s) · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			mark, state.Shim.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else if state.Shell != nil {
		mark := "✗"
		if shellBlockPresent(state.Shell.Path) {
			mark = "✓"
		}
		fmt.Fprintf(out, "pty:      %s wrapper (%s) · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			mark, state.Shell.Path, cfg.HideEmail, cfg.AutoHCDClarify)
	} else {
		fmt.Fprintf(out, "pty:      sin wrapper · hide_email=%v · popup_dinamico=%v (/socratica, /plan, HCD)\n",
			cfg.HideEmail, cfg.AutoHCDClarify)
	}
	fmt.Fprintf(out, "tema:     paleta=%s · estilo=%s · preset=%s · layout=%s\n", cfg.Palette, cfg.Style, cfg.Preset, cfg.Layout)
	if installedFonts := fonts.DetectInstalled(getenv); len(installedFonts) > 0 {
		fmt.Fprintf(out, "fuentes:  ✓ %d Nerd Fonts detectadas (FiraCode/JetBrainsMono/MesloLGS/Symbols)\n", len(installedFonts))
	} else {
		fmt.Fprintln(out, "fuentes:  ○ sin Nerd Fonts (ejecuta `agy-gomemory fonts` para instalar las 4 embebidas)")
	}
}
