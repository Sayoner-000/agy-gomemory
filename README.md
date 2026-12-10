# agy-gomemory

[![Version](https://img.shields.io/badge/version-2.1.0-blue)](https://github.com/Sayoner-000/agy-gomemory/releases/tag/v2.1.0)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)

Binario único precompilado en Go para **Antigravity CLI (`agy`)** — sin dependencias de Node.js ni de Go en ejecución. Incluye barra de estado adaptativa, hooks de seguimiento del turno, ocultación automática de correo electrónico en PTY (macOS y Linux), popup dinámico de aclaración en `/socratica`, `/plan` y HCD, y 4 Nerd Fonts embebidas.

## Qué incluye

- **Barra de estado adaptativa** (`statusline`): uso de contexto, tokens, acierto de caché, coste estimado, cuota 5h/semanal con indicador de ritmo, rama de Git, servidores MCP conectados y estado de la unidad HCD activa (con aviso `⚠ aclarar` cuando hay preguntas abiertas).
- **Popup dinámico y flujo del turno** (`hook`): registra llamadas a herramientas en `hooks.json` (`PreInvocation`, `PreToolUse`, `PostToolUse`, `Stop`), alerta si una herramienta falla 3 veces seguidas y dispara el selector interactivo `ask_question` automáticamente al invocar `/socratica`, `/plan` o cuando hay aclaraciones HCD abiertas.
- **Privacidad automática en PTY** (`run`): ejecuta `agy` dentro de un pseudoterminal en **macOS y Linux** para ocultar el correo del encabezado sin alterar el alineado ANSI ni interceptar atajos de teclado.
- **4 Nerd Fonts embebidas** (`fonts`): incluye `FiraCodeNerdFont`, `JetBrainsMonoNerdFont`, `MesloLGSNerdFont` y `SymbolsNerdFont` dentro del binario instalador para usar el estilo `powerline` sin descargas extra.
- **Instalador interactivo y reversible** (`install` / `uninstall`): detecta `agy`, `mem` y `codegraph`, ofrece vista previa en vivo de 9 paletas (verificadas ≥ 4.5:1 WCAG) y 4 estilos visuales, y guarda copia de seguridad para revertir exactamente lo que modificó.

## Instalación (binario precompilado)

### Opción 1: instalador en un comando (recomendado)

Descarga el binario correspondiente a tu sistema operativo desde [GitHub Releases](https://github.com/Sayoner-000/agy-gomemory/releases/latest), valida su integridad con `SHA256SUMS.txt` y lanza el asistente interactivo:

```bash
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash
```

Para entornos no interactivos o CI:

```bash
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --yes --palette gomemory --style surface --preset cockpit
```

### Opción 2: descarga directa del binario

Descarga el binario de tu plataforma desde [Releases v2.1.0](https://github.com/Sayoner-000/agy-gomemory/releases/tag/v2.1.0):

| Plataforma | Archivo |
|---|---|
| Linux x86_64 | `agy-gomemory-linux-amd64` |
| Linux ARM64 | `agy-gomemory-linux-arm64` |
| macOS Intel | `agy-gomemory-darwin-amd64` |
| macOS Apple Silicon | `agy-gomemory-darwin-arm64` |
| Windows x86_64 | `agy-gomemory-windows-amd64.exe` |

```bash
chmod +x agy-gomemory-linux-amd64
./agy-gomemory-linux-amd64 install
```

El instalador copia el binario a `~/.gemini/antigravity-cli/agy-gomemory/agy-gomemory`, pide confirmación antes de escribir `settings.json`, `hooks.json`, `mcp_config.json` y el bloque gestionado en `~/.bashrc` o `~/.zshrc`. Tras instalar, recarga tu perfil (`source ~/.bashrc` o `source ~/.zshrc`) y reinicia `agy`.

## Personalización

- **Paletas integradas**: `gomemory` (defecto), `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`.
- **Estilos**: `surface` (chips 24-bit sin Nerd Font), `capsule`, `powerline` (Nerd Font ` `), `clean` (sin fondos / `NO_COLOR`).
- **Presets**: `cockpit` (equilibrado), `focus` (compacto), `studio` (detallado).

Una vez instalado, invoca el binario en `~/.gemini/antigravity-cli/agy-gomemory/agy-gomemory` (o `agy-gomemory` si lo enlazas en tu `PATH`):

```bash
BIN="$HOME/.gemini/antigravity-cli/agy-gomemory/agy-gomemory"

# Cambiar paleta, estilo o un color puntual
"$BIN" config --palette claude --style capsule --set-color accent=#22e3f7

# Ver todas las paletas en tu terminal
"$BIN" preview --all-palettes

# Ajustar privacidad y cuadro de confirmación
"$BIN" config --hide-email-mask "[privado]" --confirm-hotkey ctrl+g
```

## Comandos

| Comando | Descripción |
|---|---|
| `install` | Instala el binario, abre el asistente interactivo (o aplica flags con `-y`) y configura `settings.json`, `hooks.json`, `mcp_config.json` y el wrapper de shell. |
| `run` | Ejecuta `agy` dentro del wrapper PTY con ocultación de correo y atajo `Ctrl+O` para el cuadro de confirmación. Reenvía cualquier flag a `agy`. |
| `config` | Reabre el asistente o actualiza `config.json` mediante flags (`--show`, `--palette`, `--style`, `--preset`, `--set-color`, `--hide-email`, `--confirm-box`, `--auto-hcd-clarify`). |
| `preview` | Renderiza la barra con datos de ejemplo (`--palette`, `--style`, `--preset`, `--layout`, `--width`, `--all-palettes`). |
| `status` | Muestra el estado del binario, hooks, wrapper PTY y perfil activo. |
| `doctor` | Comprueba `mem`, `codegraph`, `mcp_config.json`, contraste WCAG y directorios MCP huérfanos (`--clean-stale`). |
| `uninstall` | Revierte lo modificado en `settings.json`, `hooks.json`, `mcp_config.json` y el perfil de shell (`--full`, `--force`). |

## Documentación

- [docs/README.md](docs/README.md): arquitectura interna en Go, flags completos, variables de entorno y pruebas.
- [DESIGN.md](DESIGN.md): tokens de color, contrastes WCAG, glifos de estado y reglas del cuadro de confirmación.
- [CHANGELOG.md](CHANGELOG.md): historial de versiones.

## Compilar desde el código fuente

Solo necesario para desarrollo (requiere Go 1.27+ o `GOTOOLCHAIN=auto`):

```bash
make vet
make test
make build
make release-local
```
