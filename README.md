# agy-gomemory

[![Version](https://img.shields.io/badge/version-2.0.0-blue)](https://github.com/Sayoner-000/agy-gomemory/releases/tag/v2.0.0)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)

Barra de estado, hooks de seguimiento, privacidad de terminal y cuadro de confirmación interactivo para **Antigravity CLI (`agy`)**, compilados en un único binario de Go.

## Qué incluye

- **Barra de estado adaptativa** (`statusline`): uso de contexto, tokens, acierto de caché, coste estimado, cuota 5h/semanal con indicador de ritmo, rama de Git, servidores MCP conectados y estado de la unidad HCD activa (con aviso `⚠ aclarar` cuando hay preguntas abiertas).
- **Flujo del turno y loop breaker** (`hook`): registra llamadas a herramientas en `hooks.json` (`PreInvocation`, `PreToolUse`, `PostToolUse`, `Stop`), alerta si una herramienta falla 3 veces seguidas y notifica por `PreInvocation` cuando una unidad HCD tiene aclaraciones pendientes.
- **Privacidad y confirmación rápida en PTY** (`run`): ejecuta `agy` dentro de un pseudoterminal en Linux para ocultar el correo electrónico del encabezado sin alterar el alineado ANSI y abrir con `Ctrl+O` un cuadro de confirmación con cinco acciones (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`).
- **Instalador interactivo y reversible** (`install` / `uninstall`): detecta `agy`, `mem` y `codegraph`, ofrece vista previa en vivo de 9 paletas (verificadas ≥ 4.5:1 WCAG) y 4 estilos visuales, y guarda backup para revertir exactamente lo que modificó.

## Instalación rápida

Con `install.sh` (descarga el binario verificado con `SHA256SUMS.txt` desde GitHub Releases o compila localmente si estás dentro del repositorio):

```bash
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash
```

Desde el código fuente (requiere Go 1.27+ o `GOTOOLCHAIN=auto`):

```bash
make build
./agy-gomemory install
```

En una terminal interactiva, `install` abre el asistente paso a paso y pide confirmación antes de escribir `settings.json`, `hooks.json`, `mcp_config.json` y el bloque gestionado en `~/.bashrc` o `~/.zshrc`. Para entornos no interactivos o CI:

```bash
./agy-gomemory install --yes --palette gomemory --style surface --preset cockpit
```

Tras instalar, recarga tu perfil (`source ~/.bashrc` o `source ~/.zshrc`) y reinicia `agy`.

## Personalización

- **Paletas integradas**: `gomemory` (defecto), `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`.
- **Estilos**: `surface` (chips 24-bit sin Nerd Font), `capsule`, `powerline` (Nerd Font ` `), `clean` (sin fondos / `NO_COLOR`).
- **Presets**: `cockpit` (equilibrado), `focus` (compacto), `studio` (detallado).

```bash
# Cambiar paleta, estilo o un color puntual
./agy-gomemory config --palette claude --style capsule --set-color accent=#22e3f7

# Ver todas las paletas en tu terminal
./agy-gomemory preview --all-palettes

# Ajustar privacidad y cuadro de confirmación
./agy-gomemory config --hide-email-mask "[privado]" --confirm-hotkey ctrl+g
```

## Comandos

| Comando | Descripción |
|---|---|
| `agy-gomemory install` | Instala el binario, abre el asistente interactivo (o aplica flags con `-y`) y configura `settings.json`, `hooks.json`, `mcp_config.json` y el wrapper de shell. |
| `agy-gomemory run` | Ejecuta `agy` dentro del wrapper PTY con ocultación de correo y atajo `Ctrl+O` para el cuadro de confirmación. Reenvía cualquier flag a `agy`. |
| `agy-gomemory config` | Reabre el asistente o actualiza `config.json` mediante flags (`--show`, `--palette`, `--style`, `--preset`, `--set-color`, `--hide-email`, `--confirm-box`, `--auto-hcd-clarify`). |
| `agy-gomemory preview` | Renderiza la barra con datos de ejemplo (`--palette`, `--style`, `--preset`, `--layout`, `--width`, `--all-palettes`). |
| `agy-gomemory status` | Muestra el estado del binario, hooks, wrapper PTY y perfil activo. |
| `agy-gomemory doctor` | Comprueba `mem`, `codegraph`, `mcp_config.json`, contraste WCAG y directorios MCP huérfanos (`--clean-stale`). |
| `agy-gomemory uninstall` | Revierte lo modificado en `settings.json`, `hooks.json`, `mcp_config.json` y el perfil de shell (`--full`, `--force`). |

## Documentación

- [docs/README.md](docs/README.md): arquitectura interna en Go, flags completos, variables de entorno y pruebas.
- [DESIGN.md](DESIGN.md): tokens de color, contrastes WCAG, glifos de estado y reglas del cuadro de confirmación.
- [CHANGELOG.md](CHANGELOG.md): historial de versiones.

## Desarrollo

```bash
make vet
make test
make build
make release-local
```
