# Documentación técnica de `agy-gomemory`

`agy-gomemory` es un binario único en Go 1.27 para **Antigravity CLI (`agy`)**. Combina barra de estado, telemetría local del turno, diagnóstico de servidores MCP, ocultación del correo en el encabezado mediante PTY y un cuadro de confirmación rápido conectado a HCD y Socrática de `gomemory`.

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

- **Dependencias mínimas**: biblioteca estándar de Go más `golang.org/x/term` y `golang.org/x/sys`. No requiere Node.js ni gestores externos en tiempo de ejecución.
- **Sin acceso a credenciales**: `statusline` y `hook` leen únicamente el JSON que `agy` pasa por `stdin`. El wrapper PTY `run` no inspecciona ni modifica tokens ni el binario de `agy`.
- **Escritura atómica y rollback exacto**: toda escritura de JSON o perfil de shell usa archivo temporal y `rename`. `install` guarda `settings.backup.json` y `state.json` para que `uninstall` revierta solo lo que instaló, respetando cambios posteriores del usuario salvo `--force` o `--full`.
- **Degradación segura (`fail-open`)**: si falta `mem`, `codegraph`, TTY o soporte PTY (en sistemas fuera de Linux), `agy-gomemory` nunca bloquea ni auto-aprueba acciones; delega al comportamiento nativo de `agy`.
- **Contraste y accesibilidad**: las 9 paletas integradas mantienen contraste ≥ 4.5:1 en texto legible, respetan `NO_COLOR=1` y usan glifos distintos por estado (ver [../DESIGN.md](../DESIGN.md)).

## Arquitectura del repositorio

```text
agy-gomemory/
├── cmd/agy-gomemory/
│   └── main.go               # Punto de entrada CLI: install, run, config, preview, status, doctor, statusline, hook, uninstall
├── internal/
│   ├── config/               # Config persistida en config.json, defaults, normalización y variables AGY_GOMEMORY_*
│   ├── flow/                 # Seguimiento del turno, loopBreaker y popup dinámico PreInvocation (/socratica, /plan, HCD)
│   ├── fonts/                # 4 Nerd Fonts embebidas (FiraCode, JetBrainsMono, MesloLGS, Symbols) e instalador multiplataforma
│   ├── install/              # Instalación atómica, backup, state.json, hooks.json, mcp_config.json y bloque de shell
│   ├── mcp/                  # Descubrimiento real de MCPs configurados y detección de directorios huérfanos
│   ├── privacy/              # Wrapper PTY en macOS y Linux (/dev/ptmx) y StreamFilter ANSI-safe
│   ├── render/               # Composición de barra principal, panel de cuota, MCPs, flujo y badge HCD
│   ├── theme/                # 9 paletas WCAG, 4 estilos visuales y overrides custom (#RRGGBB)
│   ├── tui/                  # ConfirmBox reutilizable estilo OpenCode (5 acciones compactas con wrap <= 80 cols)
│   └── wizard/               # Guía interactiva TTY con vista previa en vivo y confirmaciones por archivo
├── hcd/                      # Unidades HCD documentadas con su evidencia
├── docs/README.md            # Esta referencia
├── DESIGN.md                 # Lenguaje visual, tokens de color y reglas del cuadro de confirmación
├── CHANGELOG.md              # Historial de cambios por versión
├── Makefile                  # build, test, vet, fmt, preview y release-local multiplataforma
└── install.sh                # Instalador en un comando con verificación SHA256SUMS.txt
```

## Cómo funciona cada componente

### 1. Barra de estado (`statusline`)
`agy` invoca el comando registrado en `~/.gemini/antigravity-cli/settings.json` enviando el estado de la sesión por `stdin`. `internal/render` compone las líneas ajustadas al ancho del terminal y las imprime en `stdout`. La rama de Git y el estado HCD (`mem hcd show --json`) se cachean brevemente por directorio para evitar latencia en cada refresco.

### 2. Hooks del turno (`hook`)
`install` registra el grupo independiente `agy-gomemory-flow` en `~/.gemini/config/hooks.json` para `PreInvocation`, `PreToolUse`, `PostToolUse` y `Stop`.

- En `PreToolUse`, `PostToolUse` y `Stop`, actualiza el archivo temporal del turno y detecta bucles de error (`loop_breaker`).
- En `PreInvocation`, si `auto_hcd_clarify` está activo y `mem hcd show --json` reporta `stage == "clarify"` (o `next_action.skill == "hcd-clarify"`), emite por `stdout` `{"injectSteps":[{"systemMessage":"..."}]}` una sola vez por `definition_revision` para recordar al agente resolver la aclaración con `ask_question` (máximo 3 preguntas) antes de editar archivos.

### 3. Wrapper PTY (`run`): privacidad y cuadro de confirmación
En Linux, `agy-gomemory run` ejecuta `agy` dentro de un pseudoterminal (`/dev/ptmx`) propagando modo raw, redimensionado (`SIGWINCH`) y código de salida:

- **Ocultación de correo (`hide_email`)**: `StreamFilter` filtra direcciones de correo en la salida preservando exactamente el ancho en columnas (con espacios o con `hide_email_mask`) sin tocar secuencias ANSI CSI/OSC ni romper correos partidos entre lecturas.
- **Cuadro de confirmación (`confirm_box`)**: al pulsar el atajo configurado (`ctrl+o` por defecto), pausa temporalmente la salida en `PauseableWriter`, abre el `ConfirmBox` en pantalla alterna temporal con 5 acciones (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`) y, al elegir, restaura la pantalla e inyecta la secuencia correspondiente (`\r`, `\x1b`, `\x03`, `/socratica `, `/hcd\r`). Pulsar `Esc` cierra sin inyectar nada.

El bloque gestionado `# >>> agy-gomemory hide-email >>>` en `~/.bashrc` o `~/.zshrc` se instala automáticamente cuando `hide_email || confirm_box` está activo y se retira limpio con `uninstall`.

## Referencia de opciones (`install` y `config`)

| Flag | Descripción |
|---|---|
| `-y, --yes` | Instala sin asistente interactivo aplicando defaults o flags. |
| `--palette <nombre>` | `gomemory`, `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`. |
| `--style <estilo>` | `surface` (defecto), `capsule`, `powerline`, `clean`. |
| `--preset <preset>` | `cockpit` (defecto), `focus`, `studio`. |
| `--layout <modo>` | `columns` (defecto en terminales anchos) o `stack`. |
| `--bar-mode <modo>` | `context` (defecto), `quota`, `both`. |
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
| `--confirm-box` / `--no-confirm-box` | Activa o desactiva el cuadro de confirmación por atajo PTY. |
| `--confirm-hotkey <ctrl+x>` | Atajo para abrir `ConfirmBox` (defecto `ctrl+o`). |
| `--auto-hcd-clarify` / `--no-auto-hcd-clarify` | Activa o desactiva el aviso `PreInvocation` para aclaraciones HCD abiertas. |
| `--set-color <rol=#RRGGBB>` | Sobrescribe un token de color (repetible); `--reset-custom` limpia overrides. |
| `--dry-run` | Muestra los cambios planificados sin escribir archivos. |

## Variables de entorno

| Variable | Efecto |
|---|---|
| `AGY_HOME` | Directorio base de `agy` (defecto `~/.gemini/antigravity-cli`). |
| `AGY_CONFIG_HOME` | Directorio de `hooks.json` y `mcp_config.json` (defecto `~/.gemini/config`). |
| `AGY_BIN` | Ruta explícita al binario `agy` usada por `agy-gomemory run`. |
| `AGY_GOMEMORY_SHELL_RC` | Archivo de perfil de shell objetivo para el bloque gestionado. |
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
| `AGY_GOMEMORY_CONFIRM_BOX` | `0` o `1` para desactivar o activar el cuadro PTY. |
| `AGY_GOMEMORY_CONFIRM_HOTKEY` | Sobrescribe el atajo (`ctrl+o`, `ctrl+g`, etc.). |
| `AGY_GOMEMORY_AUTO_HCD_CLARIFY` | `0` o `1` para el aviso automático en `PreInvocation`. |
| `NO_COLOR=1` | Desactiva colores ANSI. |

## Pruebas y compilación

```bash
make vet            # Análisis estático (go vet ./...)
make test           # Suite completa con detector de carreras (go test -race -v ./...)
make build          # Binario local optimizado (-trimpath -ldflags="-s -w")
make release-local  # Binarios Linux/macOS/Windows + SHA256SUMS.txt en dist/
```
