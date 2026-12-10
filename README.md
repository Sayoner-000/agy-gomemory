# agy-gomemory

[![Version](https://img.shields.io/badge/version-2.4.2-blue)](https://github.com/Sayoner-000/agy-gomemory/releases/tag/v2.4.2)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![CI](https://github.com/Sayoner-000/agy-gomemory/actions/workflows/ci.yml/badge.svg)](https://github.com/Sayoner-000/agy-gomemory/actions/workflows/ci.yml)
[![Release](https://github.com/Sayoner-000/agy-gomemory/actions/workflows/release.yml/badge.svg)](https://github.com/Sayoner-000/agy-gomemory/actions/workflows/release.yml)

Binario único en Go para Antigravity CLI (`agy`). No necesita Node.js ni Go para ejecutarse. Añade una barra de estado adaptativa, seguimiento de herramientas por hooks, ocultación del correo en el encabezado mediante PTY en macOS y Linux, una ventana opcional que muestra las preguntas de `ask_question` encima de `agy`, y cuatro Nerd Fonts embebidas.

## Qué incluye

- Barra de estado adaptativa (`statusline`) con uso de contexto, tokens, acierto de caché, coste estimado, cuota 5h y semanal con indicador de ritmo, rama de Git, servidores MCP conectados y estado de la unidad HCD activa (incluye aviso `⚠ aclarar` cuando hay preguntas abiertas).
- Hooks del turno (`hook`) en `hooks.json` (`PreInvocation`, `PreToolUse`, `PostToolUse`, `Stop`). Detectan bucles cuando la misma herramienta falla 3 veces seguidas y piden al modelo que pregunte con `ask_question` al usar `/socratica` o `/plan`, o cuando una unidad HCD está en `clarify`.
- Wrapper PTY de privacidad (`run`) en macOS y Linux que oculta las direcciones de correo del encabezado de `agy` sin desalinear los bordes ANSI. El proceso se presenta como `agy`, así que multiplexores como [herdr](https://github.com/herdrdev/herdr) lo reconocen como agente.
- Ventana de preguntas sobre `agy` (opcional, con `confirm_box`). Cuando el modelo llama a `ask_question`, `run` muestra cada pregunta en una ventana centrada encima de la interfaz y, al elegir una opción, la marca en el prompt de `agy`. `Ctrl+O` abre la misma ventana con acciones rápidas.
- Cuatro Nerd Fonts embebidas en el binario (`FiraCodeNerdFont`, `JetBrainsMonoNerdFont`, `MesloLGSNerdFont` y `SymbolsNerdFont`), instalables sin conexión durante `install` o con `agy-gomemory fonts`.
- Instalador interactivo y reversible (`install` / `uninstall`) que detecta `agy`, `mem` y `codegraph`, muestra vista previa en vivo de 9 paletas (contraste ≥ 4.5:1 WCAG) y 4 estilos visuales, y guarda copia de seguridad para deshacer solo lo que modificó.

## Instalación

### En un comando (recomendado)

Descarga el binario de tu plataforma desde [GitHub Releases](https://github.com/Sayoner-000/agy-gomemory/releases/latest), comprueba su firma en `SHA256SUMS.txt` y abre el asistente interactivo:

```bash
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash
```

Para instalar sin prompts en scripts o CI:

```bash
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --yes --palette gomemory --style surface --preset cockpit
```

### Descarga directa del binario

Descarga el archivo correspondiente desde [Releases v2.4.2](https://github.com/Sayoner-000/agy-gomemory/releases/tag/v2.4.2):

| Plataforma | Archivo |
|---|---|
| Linux x86_64 | `agy-gomemory-linux-amd64` |
| Linux ARM64 | `agy-gomemory-linux-arm64` |
| macOS Intel | `agy-gomemory-darwin-amd64` |
| macOS Apple Silicon | `agy-gomemory-darwin-arm64` |
| Windows x86_64 | `agy-gomemory-windows-amd64.exe` |

```bash
chmod +x agy-gomemory-darwin-arm64
./agy-gomemory-darwin-arm64 install
```

El instalador copia el binario a `~/.gemini/antigravity-cli/agy-gomemory/agy-gomemory`, crea el enlace global en `~/.local/bin/agy-gomemory`, instala las Nerd Fonts embebidas, sustituye `~/.local/bin/agy` por un shim que lanza `agy` a través de `run` (el correo se oculta desde la siguiente ejecución, sin `source ~/.zshrc`) y configura `settings.json`, `hooks.json` y `mcp_config.json`.

### Actualizar a la última versión

Una vez instalado, puedes actualizar directo desde el binario:

```bash
agy-gomemory update           # descarga, verifica SHA-256 y re-aplica configuración
agy-gomemory update --check   # solo comprueba si hay versión nueva
agy-gomemory update --force   # reinstala la versión actual
```

## Personalización

Incluye 9 paletas (`gomemory`, `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`), 4 estilos (`surface`, `capsule`, `powerline`, `clean`) y 3 presets de densidad (`cockpit`, `focus`, `studio`).

Con `agy-gomemory` en el `PATH` (`~/.local/bin/agy-gomemory`):

```bash
# Actualizar a la última release verificada con SHA-256
agy-gomemory update

# Cambiar paleta, estilo o un color puntual
agy-gomemory config --palette claude --style powerline --set-color accent=#22e3f7

# Ver todas las paletas en tu terminal
agy-gomemory preview --all-palettes

# Ajustar máscara de correo o marca inicial
agy-gomemory config --hide-email-mask "[privado]" --brand mem

# Activar la ventana de preguntas sobre agy y elegir el atajo manual
agy-gomemory config --confirm-box --confirm-hotkey ctrl+o

# Probarla en una sola sesión sin cambiar config.json
AGY_GOMEMORY_CONFIRM_BOX=1 agy

# Instalar o comprobar las 4 Nerd Fonts embebidas
agy-gomemory fonts
```

## Comandos

| Comando | Descripción |
|---|---|
| `install` | Instala el binario, enlace en `~/.local/bin/agy-gomemory`, shim automático de `agy`, Nerd Fonts embebidas y configuración de `settings.json`, `hooks.json` y `mcp_config.json`. |
| `update` | Descarga e instala la última release desde GitHub Releases verificando `SHA256SUMS.txt` (`--check`, `--force`, `--version`, `--repo`). |
| `run` | Ejecuta `agy` en un PTY (macOS y Linux), oculta los correos del encabezado y, con `confirm_box` activo, muestra la ventana de preguntas. Reenvía a `agy` cualquier otro flag. |
| `fonts` | Extrae e instala las 4 Nerd Fonts embebidas en el directorio de fuentes del usuario. |
| `config` | Reabre el asistente o actualiza `config.json` mediante flags con validación estricta (`--show`, `--palette`, `--style`, `--preset`, `--brand`, `--set-color`, `--hide-email`, `--confirm-box`, `--auto-hcd-clarify`). |
| `preview` | Renderiza la barra con datos de ejemplo (`--palette`, `--style`, `--preset`, `--layout`, `--width`, `--all-palettes`). |
| `status` | Muestra el estado del binario, enlace `PATH`, hooks, shim/wrapper PTY, fuentes y perfil activo. |
| `doctor` | Comprueba `agy-gomemory` en `PATH`, shim de ocultado de correo, `mem`, `codegraph`, `mcp_config.json`, contraste WCAG, Nerd Fonts y directorios MCP huérfanos (`--clean-stale`). |
| `uninstall` | Revierte lo modificado en `settings.json`, `hooks.json`, `mcp_config.json`, restaura el binario original `agy`, retira el enlace en `~/.local/bin/agy-gomemory` y limpia fuentes instaladas (`--full`, `--force`). |

## Documentación

- [docs/README.md](docs/README.md): arquitectura hexagonal en Go, referencia de flags, variables de entorno y pruebas.
- [DESIGN.md](DESIGN.md): tokens de color, contrastes WCAG y glifos de estado.
- [CHANGELOG.md](CHANGELOG.md): historial de versiones.

## Compilar desde el código fuente

Solo hace falta para desarrollo (requiere Go 1.27+ o `GOTOOLCHAIN=auto`):

```bash
make check          # gofmt, go vet, pruebas de arquitectura y cobertura >= 80 %
make arch-test      # verifica límites de capas hexagonales
make test           # suite completa con -race
make build          # binario local optimizado
make release-local  # binarios multiplataforma y SHA256SUMS.txt en dist/
```
