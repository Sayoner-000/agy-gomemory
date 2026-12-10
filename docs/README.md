# Documentación técnica de `agy-gomemory`

`agy-gomemory` es un binario único en Go 1.27 para Antigravity CLI (`agy`). Reúne la barra de estado, la telemetría local del turno, el diagnóstico de servidores MCP, la ocultación del correo en el encabezado mediante PTY en macOS y Linux, el popup dinámico de aclaración para `/socratica`, `/plan` y HCD, y cuatro Nerd Fonts embebidas.

## Vista general en terminal

```text
 mem  ━━────────── 18% (188.7k/1.05M) │ ↑184.2k ↓12.4k · caché 94% │ ~$0.123       Gemini 4 Neon (Medium) (main*)
─────────────────────────────────────────────────────────────────────┬──────────────────────────────────────────────
 ◆ HCD-098  fix · implement  ━━━━──────  2/5 · 40 %                  │  ▶ Gemini      5h  ━━━━━━─┃ 80.4% · 4h 25m
● Repetir las pruebas  go test -race ./...  2.3s                     │                sem ━━━━━━━┃ 95.2% · 6d 23h
  ├─ ✓ Ajustar renderizado  internal/render.go  650ms                │  · Claude/GPT  5h  ━━━━━━━━  100% · libre
  ├─ ✗ Ejecutar pruebas  go test -race ./...  4.1s                   │                sem ━━━━━━━━  100% · libre
  ├─ ✓ Explorar grafo  codegraph · codegraph_explore  820ms          ├──────────────────────────────────────────────
  └─ 5 pasos · 14.2s · 1 fallo                                       │  mcp    ● gomemory 33   ● codegraph 1
↳ 1 subagente (research) · 1 en cola                                 │  modo   plan   sandbox  2 art.
```

Cuando la unidad HCD activa está en etapa `clarify`, la línea HCD muestra el indicador `⚠ aclarar` incluso antes de que existan tareas en el checklist.

## Principios de diseño

- Dependencias mínimas: biblioteca estándar de Go más `golang.org/x/term` y `golang.org/x/sys`. No requiere Node.js ni gestores externos en ejecución.
- Sin acceso a credenciales: `statusline` y `hook` leen solo el JSON que `agy` pasa por `stdin`. El wrapper PTY `run` no inspecciona ni altera tokens ni el binario de `agy`.
- Escritura atómica y rollback exacto: cada escritura de JSON o perfil de shell usa archivo temporal y `rename`. `install` guarda `settings.backup.json` y `state.json` para que `uninstall` revierta solo lo que instaló, respetando cambios posteriores del usuario salvo `--force` o `--full`.
- Degradación segura (`fail-open`): si falta `mem`, `codegraph`, TTY o soporte PTY en Windows, `agy-gomemory` nunca bloquea ni aprueba acciones por su cuenta.
- Contraste y accesibilidad: las 9 paletas integradas mantienen contraste ≥ 4.5:1 en texto legible, respetan `NO_COLOR=1` y usan glifos distintos por estado (ver [../DESIGN.md](../DESIGN.md)).

## Arquitectura del repositorio

```text
agy-gomemory/
├── cmd/agy-gomemory/
│   └── main.go               # CLI: install, update, run, fonts, config, preview, status, doctor, statusline, hook, uninstall
├── internal/
│   ├── config/               # Config en config.json, defaults, normalización y variables AGY_GOMEMORY_*
│   ├── flow/                 # Seguimiento del turno, loopBreaker y popup dinámico PreInvocation (/socratica, /plan, HCD)
│   ├── fonts/                # 4 Nerd Fonts embebidas (FiraCode, JetBrainsMono, MesloLGS, Symbols) e instalador offline
│   ├── install/              # Instalación atómica, backup, state.json, hooks.json, mcp_config.json, shim agy y symlink PATH
│   ├── mcp/                  # Descubrimiento de MCPs configurados y detección de directorios huérfanos
│   ├── privacy/              # Wrapper PTY en macOS y Linux (/dev/ptmx) y StreamFilter ANSI-safe
│   ├── render/               # Barra principal, panel de cuota, MCPs, flujo y badge HCD
│   ├── theme/                # 9 paletas WCAG, 4 estilos visuales y overrides custom (#RRGGBB)
│   ├── tui/                  # ConfirmBox reutilizable estilo OpenCode con lectura no bloqueante de Esc
│   ├── update/               # Auto-actualización desde GitHub Releases con verificación SHA256SUMS.txt
│   └── wizard/               # Asistente interactivo TTY con vista previa en vivo y confirmaciones por archivo
├── hcd/                      # Unidades HCD documentadas con su evidencia
├── docs/README.md            # Referencia técnica
├── DESIGN.md                 # Lenguaje visual y tokens de color
├── CHANGELOG.md              # Historial de cambios por versión
├── Makefile                  # build, test, vet, fmt, preview y release-local multiplataforma
└── install.sh                # Instalador en un comando con verificación SHA256SUMS.txt
```

## Cómo funciona cada componente

### 1. Barra de estado (`statusline`)

`agy` invoca el comando registrado en `~/.gemini/antigravity-cli/settings.json` enviando el estado de la sesión por `stdin`. `internal/render` compone las líneas ajustadas al ancho del terminal y las imprime en `stdout`. La rama de Git y el estado HCD (`mem hcd show --json`) se cachean brevemente por directorio para evitar latencia en cada refresco.

### 2. Hooks del turno y popup dinámico (`hook`)

`install` registra el grupo independiente `agy-gomemory-flow` en `~/.gemini/config/hooks.json` para `PreInvocation`, `PreToolUse`, `PostToolUse` y `Stop`.

- En `PreToolUse`, `PostToolUse` y `Stop`, actualiza el archivo temporal del turno y detecta bucles de error (`loop_breaker`).
- En `PreInvocation`, si `auto_hcd_clarify` está activo:
  - Detecta invocaciones a `/socratica`, `/socratic-q`, `/plan` o `/grill-me` en `lastUserInput` (en la primera invocación del turno `invocationNum == 0`) y emite `{"injectSteps":[{"ephemeralMessage":"..."}]}` para abrir el selector nativo `ask_question` con hasta 3 preguntas de aclaración antes de modificar archivos.
  - Si no hubo comando de aclaración, consulta `mem hcd show --json` (usando `cwd` o `workspacePaths[0]`) y emite `injectSteps` con `ephemeralMessage` una sola vez por `definition_revision` cuando `stage == "clarify"` o `next_action.skill == "hcd-clarify"`.
  - Al ejecutarse sobre hooks oficiales de `agy`, funciona en macOS, Linux y Windows.

### 3. Wrapper PTY (`run`) y shim automático: privacidad del encabezado

En macOS (`darwin`) y Linux (`linux`), `agy-gomemory run` ejecuta `agy` dentro de un pseudoterminal (`/dev/ptmx`) propagando modo raw, redimensionado (`SIGWINCH`), toda la entrada de teclado sin interceptar atajos y el código de salida, con guardia anti-recursión (`AGY_GOMEMORY_WRAPPED=1`).

`StreamFilter` filtra direcciones de correo en la salida preservando el ancho exacto en columnas (con espacios o con `hide_email_mask`) sin alterar secuencias ANSI CSI/OSC ni romper correos partidos entre lecturas.

Durante `install`, si el binario `agy` reside en un directorio escribible por el usuario (por defecto `~/.local/bin/agy`), `agy-gomemory` lo renombra atómicamente a `.agy-real` e instala un shim POSIX (`# agy-gomemory-shim`) con fallback directo a `.agy-real` si `agy-gomemory` se borra. Esto activa el enmascaramiento de inmediato sin recargar `~/.zshrc` ni abrir otra terminal; `uninstall` restaura `.agy-real` → `agy`. Solo se recurre al bloque de shell RC como respaldo si el directorio de `agy` no es escribible.

### 4. Nerd Fonts embebidas (`fonts`)

El binario incluye `FiraCodeNerdFont-Regular.ttf`, `JetBrainsMonoNerdFont-Regular.ttf`, `MesloLGSNerdFont-Regular.ttf` y `SymbolsNerdFont-Regular.ttf` comprimidas con `gzip` mediante `//go:embed`. `install` (o `agy-gomemory fonts`) las extrae de forma idempotente en `~/Library/Fonts` (macOS), `~/.local/share/fonts` con refresco `fc-cache -f` (Linux) o `%LOCALAPPDATA%\Microsoft\Windows\Fonts` (Windows). No sobrescribe fuentes previas del usuario y `uninstall` solo elimina los archivos que instaló `agy-gomemory`.

## Referencia de opciones (`install` y `config`)

| Flag | Descripción |
|---|---|
| `-y, --yes` | Instala sin asistente interactivo aplicando defaults o flags. |
| `--palette <nombre>` | `gomemory`, `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`. |
| `--style <estilo>` | `surface` (defecto), `capsule`, `powerline`, `clean`. |
| `--preset <preset>` | `cockpit` (defecto), `focus`, `studio`. |
| `--layout <modo>` | `columns` (defecto en terminales anchos) o `stack`. |
| `--bar-mode <modo>` | `context` (defecto), `quota`, `both`. |
| `--brand <texto>` | Etiqueta inicial de la barra (defecto `mem`). |
| `--scheme <nombre>` / `--no-scheme` | Ajusta o deja intacto `colorScheme` en `settings.json`. |
| `--stack` / `--no-stack` | Mantiene o reemplaza la barra por defecto de `agy`. |
| `--panel` / `--no-panel` | Muestra u oculta el panel de cuota. |
| `--mcp` / `--no-mcp` | Muestra u oculta los servidores MCP conectados. |
| `--no-mcp-setup` | Evita modificar `mcp_config.json` durante `install`. |
| `--flow` / `--no-flow` | Activa o desactiva el seguimiento de pasos en `hooks.json`. |
| `--steps <0..8>` | Cantidad de pasos recientes visibles en el árbol del turno. |
| `--hide-email` / `--no-hide-email` | Activa o desactiva la ocultación de correo en el wrapper PTY. |
| `--hide-email-mask <texto>` | Texto de máscara para el correo (vacío = espacios). |
| `--hide-emails <lista>` | Lista separada por comas para redactar solo correos específicos. |
| `--auto-hcd-clarify` / `--no-auto-hcd-clarify` | Activa o desactiva el popup dinámico en `PreInvocation` (`/socratica`, `/plan` y HCD `clarify`). |
| `--fonts` / `--no-fonts` | Instala u omite las 4 Nerd Fonts embebidas durante `install`. |
| `--set-color <rol=#RRGGBB>` | Sobrescribe un token de color (repetible); `--reset-custom` limpia overrides. |
| `--dry-run` | Muestra los cambios planificados sin escribir archivos. |

## Variables de entorno

| Variable | Efecto |
|---|---|
| `AGY_HOME` | Directorio base de `agy` (defecto `~/.gemini/antigravity-cli`). |
| `AGY_CONFIG_HOME` | Directorio de `hooks.json` y `mcp_config.json` (defecto `~/.gemini/config`). |
| `AGY_BIN` | Ruta explícita al binario `agy` usada por `agy-gomemory run`. |
| `AGY_GOMEMORY_SHELL_RC` | Archivo de perfil de shell objetivo para el bloque gestionado. |
| `AGY_GOMEMORY_FONT_DIR` | Directorio destino para instalar o detectar Nerd Fonts. |
| `AGY_GOMEMORY_PALETTE` | Sobrescribe la paleta activa. |
| `AGY_GOMEMORY_STYLE` | Sobrescribe el estilo (`surface`, `capsule`, `powerline`, `clean`). |
| `AGY_GOMEMORY_LAYOUT` | Fuerza `columns` o `stack`. |
| `AGY_GOMEMORY_PRESET` | Fuerza `cockpit`, `focus` o `studio`. |
| `AGY_GOMEMORY_PANEL` / `_MCP` / `_FLOW` | `0` o `1` para ocultar o mostrar cada bloque. |
| `AGY_GOMEMORY_STEPS` | Número de pasos recientes visibles (`0..8`). |
| `AGY_GOMEMORY_NO_MEM=1` | Desactiva la consulta de HCD a `mem`. |
| `AGY_GOMEMORY_HIDE_EMAIL` | `0` o `1` para desactivar o activar la redacción de correo. |
| `AGY_GOMEMORY_HIDE_EMAIL_MASK` | Sobrescribe la máscara de correo. |
| `AGY_GOMEMORY_HIDE_EMAILS` | Lista separada por comas de correos a redactar. |
| `AGY_GOMEMORY_AUTO_HCD_CLARIFY` | `0` o `1` para el popup dinámico en `PreInvocation`. |
| `NO_COLOR=1` | Desactiva colores ANSI. |

## Pruebas y compilación

```bash
make vet            # Análisis estático (go vet ./...)
make test           # Suite completa con detector de carreras (go test -race -v ./...)
make build          # Binario local optimizado (-trimpath -ldflags="-s -w")
make release-local  # Binarios Linux/macOS/Windows + SHA256SUMS.txt en dist/
```
