# Changelog

Todos los cambios notables de este proyecto se documentan en este archivo.

El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y las versiones siguen [Semantic Versioning](https://semver.org/).

## [v2.1.0] - 2026-12-09

Soporte nativo de PTY en macOS para ocultar el correo automáticamente en consola, popup de aclaración dinámico al invocar `/socratica` y `/plan` sin interceptar `Ctrl+O`, 4 Nerd Fonts embebidas en el binario instalador y marca simplificada `mem`.

### Added
- **Soporte PTY nativo en macOS (`darwin`)** (`internal/privacy/pty_darwin.go`, `internal/privacy/pty_unix.go`): abre `/dev/ptmx` mediante `TIOCPTYGRANT`, `TIOCPTYUNLK` y `TIOCPTYGNAME` sin CGO, habilitando el enmascaramiento automático de correo en cabecera tanto en macOS como en Linux.
- **Popup dinámico en `PreInvocation` para `/socratica` y `/plan`** (`internal/flow/hcd_clarify.go`): al detectar `/socratica`, `/socratic-q`, `/plan` o `/grill-me` (además de HCD `stage == "clarify"`), emite `injectSteps` guiando al agente a abrir el selector nativo `ask_question` con hasta 3 preguntas de aclaración. Funciona en macOS, Linux y Windows.
- **4 Nerd Fonts embebidas en el binario** (`internal/fonts`, `//go:embed`): `FiraCodeNerdFont`, `JetBrainsMonoNerdFont`, `MesloLGSNerdFont` y `SymbolsNerdFont` comprimidas con `gzip`, instaladas automáticamente y offline en `install` (`--fonts` / `--no-fonts`) o bajo demanda con `agy-gomemory fonts`, con rollback limpio en `uninstall` y diagnóstico en `doctor`.

### Changed
- **Sin interceptación de `Ctrl+O`**: `agy-gomemory run` reenvía toda la entrada de teclado de forma transparente a `agy` y `ConfirmBox` queda desactivado por defecto en `config.json`.
- **Wrapper de shell multi-perfil**: `install` actualiza el perfil principal (`~/.zshrc` o `~/.bashrc`) y también el secundario si existe en `HOME`; `uninstall` limpia todos los perfiles gestionados.
- **Marca de barra simplificada**: el chip inicial pasa de `⟦mem⟧` a `mem` por defecto (con migración automática en `config.Normalize()`).

### Fixed
- **Bloqueo de tecla `Esc` en `ConfirmBox`** (`internal/tui/confirm.go`, `internal/tui/poll_unix.go`): `readKeyFrom` usa `unix.Poll` de 30 ms para distinguir `Esc` solo de secuencias ANSI de flechas sin bloquear en TTY raw.
- Compatibilidad de `go.mod` ajustada a `go 1.27.4` para compilación directa con Homebrew en macOS.

## [v2.0.0] - 2026-12-09

Reescritura completa a un binario único en Go 1.27 sin dependencias de Node.js, con instalador interactivo, privacidad de terminal mediante PTY y cuadro de confirmación integrado con HCD y Socrática.

### Added
- **Binario único en Go 1.27** (`cmd/agy-gomemory`, `internal/*`) con compilación multiplataforma (`linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`) y verificación `SHA256SUMS.txt` en `install.sh` y GitHub Actions.
- **Asistente interactivo TTY** (`internal/wizard`): detección de `agy`, `mem` y `codegraph`, vista previa en vivo de la barra y confirmaciones individuales antes de modificar `settings.json`, `hooks.json`, `mcp_config.json` y el perfil de shell.
- **9 paletas curadas WCAG ≥ 4.5:1 y 4 estilos visuales** (`internal/theme`): `gomemory`, `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`, overrides `--set-color rol=#RRGGBB` y estilos `surface`, `capsule`, `powerline`, `clean`.
- **Wrapper PTY de privacidad (`agy-gomemory run`)** (`internal/privacy`): oculta direcciones de correo electrónico en el encabezado de `agy` CLI preservando el ancho exacto en columnas y dejando intactas las secuencias ANSI (CSI/OSC) y el redimensionado `SIGWINCH`.
- **Cuadro de confirmación rápido estilo OpenCode** (`internal/tui`, `HCD-001`): atajo PTY configurable (`Ctrl+O` por defecto) que abre en pantalla alterna temporal 5 acciones compactas (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`) con ajuste automático para terminales de ≤ 80 columnas.
- **Integración automática con aclaraciones HCD**: el hook `PreInvocation` emite `injectSteps` una sola vez por `definition_revision` cuando `mem hcd show --json` reporta `stage == "clarify"`, y `statusLine` muestra el indicador informativo `⚠ aclarar`.
- **Diagnóstico `agy-gomemory doctor`**: comprueba `mem`, `codegraph`, `mcp_config.json`, contraste WCAG y limpieza de directorios MCP huérfanos (`--clean-stale`).
- **Loop breaker fail-open** en `internal/flow`: alerta visual cuando una misma herramienta falla 3 veces seguidas.

### Changed
- `install` y `uninstall` gestionan de forma atómica e idempotente el bloque de shell `agy() → agy-gomemory run "$@"` en `~/.bashrc` o `~/.zshrc` cuando `hide_email` o `confirm_box` están activos.
- `config.json` centraliza preferencias visuales, de privacidad (`hide_email`, `hide_email_mask`, `hide_emails`) y de confirmación (`confirm_box`, `confirm_hotkey`, `auto_hcd_clarify`).
- Documentación principal (`README.md`, `docs/README.md`, `DESIGN.md`) actualizada a la arquitectura en Go 1.27.

### Fixed
- `discoverMcps` ahora cruza los directorios de esquemas contra `mcp_config.json` y descarta carpetas MCP huérfanas que Antigravity CLI deja tras desinstalar un servidor.
- `StreamFilter` segmenta secuencias ANSI antes de redactar correos para evitar consumir parámetros SGR adyacentes (como códigos truecolor `160m`).

### Removed
- Implementación anterior en Node.js (`bin/agy-gomemory.js`, `lib/*.js`, `package.json`, `test/agy-gomemory.test.js`), reemplazada por el binario único en Go.
