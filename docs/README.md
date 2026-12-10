# Documentación técnica de `agy-gomemory`

`agy-gomemory` es un binario único en Go 1.27 para Antigravity CLI (`agy`). Reúne la barra de estado, la telemetría local del turno, el diagnóstico de servidores MCP, la ocultación del correo en el encabezado mediante PTY en macOS y Linux, una ventana opcional que muestra las preguntas de `ask_question` encima de `agy`, y cuatro Nerd Fonts embebidas.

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

Cuando la unidad HCD activa está en etapa `clarify`, la línea HCD muestra el indicador `⚠ aclarar` antes de que existan tareas en el checklist.

## Principios de diseño

- Dependencias mínimas: biblioteca estándar de Go más `golang.org/x/term` y `golang.org/x/sys`. No requiere Node.js ni gestores externos en ejecución.
- Arquitectura hexagonal en 4 capas: el dominio es lógica pura sin imports de `os`, `os/exec`, `net/http`, `syscall`, adaptadores ni infraestructura. Los límites entre capas se comprueban automáticamente en CI con `go/parser` (`tests/architecture/architecture_test.go`).
- Sin acceso a credenciales: `statusline` y `hook` leen solo el JSON que `agy` envía por `stdin`. El wrapper PTY `run` no inspecciona ni altera tokens ni el binario de `agy`.
- Escritura atómica y rollback exacto: cada archivo de configuración, caché o fuente se escribe mediante `os.CreateTemp` y `rename`. `install` guarda `settings.backup.json` y `state.json` para que `uninstall` revierta solo lo que instaló, respetando cambios posteriores del usuario salvo `--force` o `--full`.
- Degradación segura (`fail-open`): si falta `mem`, `codegraph`, TTY o soporte PTY en Windows, `agy-gomemory` no bloquea ni aprueba acciones por su cuenta.
- Contraste y accesibilidad: las 9 paletas integradas mantienen contraste ≥ 4.5:1 en texto legible, respetan `NO_COLOR=1` y usan glifos distintos por estado (ver [../DESIGN.md](../DESIGN.md)).

## Arquitectura del repositorio

```text
agy-gomemory/
├── cmd/agy-gomemory/
│   └── main.go                     # Entrypoint mínimo que invoca infrastructure.NewApp
├── internal/
│   ├── domain/                     # Lógica pura sin dependencias de I/O ni sistema operativo
│   │   ├── config/                 # Esquema de config.json, defaults, normalización y validación
│   │   ├── flow/                   # Seguimiento del turno, loop breaker, reglas PreInvocation y lectura de ask_question
│   │   ├── fonts/                  # Catálogo y tipos de las 4 Nerd Fonts
│   │   ├── install/                # Reglas de instalación, backup, hooks, shim y rollback
│   │   ├── mcp/                    # Cruce de servidores MCP configurados y carpetas huérfanas
│   │   ├── privacy/                # StreamFilter ANSI-safe, atajos de teclado y peticiones de la ventana
│   │   ├── render/                 # Barra principal, panel de cuota, MCPs, flujo y estado HCD
│   │   ├── theme/                  # 9 paletas WCAG, 4 estilos visuales y overrides (#RRGGBB)
│   │   └── update/                 # Semver, validación estricta owner/repo y verificación SHA-256
│   ├── application/
│   │   ├── ports/                  # Interfaces segregadas con context.Context
│   │   └── *.go                    # 11 casos de uso inyectados por constructor
│   ├── adapters/
│   │   ├── primary/
│   │   │   ├── cli/                # Parser de argumentos, validación estricta de flags y dispatch
│   │   │   └── tui/                # Asistente interactivo TTY y ventana flotante de preguntas
│   │   └── secondary/
│   │       ├── fonts/              # 4 Nerd Fonts embebidas (.ttf.gz) e instalador offline
│   │       ├── fs/                 # Escritura atómica (CreateTemp), repositorios y caché local
│   │       ├── github/             # Cliente HTTPS para GitHub Releases y SHA256SUMS.txt
│   │       ├── pty/                # Wrapper PTY en macOS/Linux (/dev/ptmx), señal SIGUSR1 y repintado
│   │       └── sys/                # Entorno, reloj, rutas, ejecución de comandos y descubrimiento MCP
│   └── infrastructure/
│       ├── composition.go          # Composition root único (NewApp)
│       └── argv0*.go               # Re-ejecuta `run` con argv[0]=agy (Linux y macOS)
├── tests/
│   ├── architecture/               # Pruebas de límites hexagonales con go/parser
│   └── fakes/                      # Dobles de prueba para ports de aplicación
├── .github/workflows/
│   ├── ci.yml                      # gofmt, go vet, golangci-lint, arch-test, cobertura >= 80 %, govulncheck
│   └── release.yml                 # Compilación multiplataforma y publicación en GitHub Releases
├── hcd/                            # Unidades HCD documentadas con su evidencia
├── docs/README.md                  # Referencia técnica
├── DESIGN.md                       # Lenguaje visual y tokens de color
├── CHANGELOG.md                    # Historial de cambios por versión
├── Makefile                        # build, test, arch-test, cover, check, vet, vuln, release-local
└── install.sh                      # Instalador en un comando con verificación SHA256SUMS.txt
```

## Cómo funciona cada componente

### 1. Barra de estado (`statusline`)

`agy` invoca el comando registrado en `~/.gemini/antigravity-cli/settings.json` enviando el estado de la sesión por `stdin`. `internal/application/statusline.go` consulta los adaptadores necesarios con `context.Context` y `internal/domain/render` compone las líneas ajustadas al ancho del terminal. La rama de Git y el estado HCD (`mem hcd show --json`) se cachean brevemente por directorio para evitar latencia en cada refresco.

### 2. Hooks del turno y popup dinámico (`hook`)

`install` registra el grupo independiente `agy-gomemory-flow` en `~/.gemini/config/hooks.json` para `PreInvocation`, `PreToolUse`, `PostToolUse` y `Stop`.

- En `PreToolUse`, `PostToolUse` y `Stop`, actualiza el archivo temporal del turno (con truncado seguro por runas UTF-8) y detecta bucles de error (`loop_breaker`).
- En `PreToolUse` de `ask_question`, lee las preguntas (`args.questions` llega como texto JSON con `question` y `options`) y pide al wrapper `run` que las muestre en su ventana. Si `agy` no corre dentro de `run` con `confirm_box` activo, no hace nada.
- En `PreInvocation`, si `auto_hcd_clarify` está activo:
  - Detecta invocaciones a `/socratica`, `/socratic-q`, `/plan` o `/grill-me` en `lastUserInput` (en la primera invocación del turno, `invocationNum == 0`) y emite `{"injectSteps":[{"ephemeralMessage":"..."}]}` para que el modelo pregunte con `ask_question` (hasta 3 preguntas) antes de modificar archivos.
  - Si no hubo comando de aclaración, consulta `mem hcd show --json` (usando `cwd` o `workspacePaths[0]`) y emite `injectSteps` con `ephemeralMessage` una sola vez por `definition_revision` cuando `stage == "clarify"` o `next_action.skill == "hcd-clarify"`.
  - Como usa los hooks oficiales de `agy`, funciona en macOS, Linux y Windows.

### 3. Wrapper PTY (`run`), shim automático y ventana de preguntas

En macOS (`darwin`) y Linux (`linux`), `agy-gomemory run` ejecuta `agy` dentro de un pseudoterminal (`/dev/ptmx`) propagando modo raw, redimensionado (`SIGWINCH`) y código de salida, con guardia anti-recursión (`AGY_GOMEMORY_WRAPPED=1`) y cierre ordenado de la goroutine de lectura al finalizar el proceso hijo.

`StreamFilter` filtra direcciones de correo en la salida preservando el ancho exacto en columnas (con espacios o con `hide_email_mask`) sin alterar secuencias ANSI CSI/OSC ni romper correos partidos entre lecturas.

Por defecto (`confirm_box: false`) toda la entrada de teclado pasa directa a `agy`. Con `confirm_box` activo (asistente, `agy-gomemory config --confirm-box` o `AGY_GOMEMORY_CONFIRM_BOX=1` para una sola sesión), `run` abre una ventana flotante en dos casos: cuando el modelo llama a `ask_question` y cuando pulsas el atajo (`ctrl+o` por defecto, también en terminales con el protocolo de teclado Kitty o `modifyOtherKeys`).

Así llega la petición desde el hook hasta la ventana:

1. Al arrancar, `run` crea un directorio privado (`0700`) para la sesión, escucha `SIGUSR1` y exporta a `agy` las variables `AGY_GOMEMORY_PTY_PID` y `AGY_GOMEMORY_OVERLAY_FILE`. Los hooks las heredan.
2. El hook escribe la petición en ese archivo (temporal `0600` y `rename`) y envía `SIGUSR1` al PID de `run`. No espera la respuesta.
3. `run` lee y borra el archivo, rechaza peticiones de más de 16 KB, quita los caracteres de control de los textos y solo acepta como teclas a inyectar `Esc` o texto imprimible con flechas abajo y `Enter`.

La ventana se dibuja centrada encima de la interfaz de `agy`, sin pantalla alterna, con el formato de pi-gomemory: cabecera con título y paso (`1/2`), la pregunta, las opciones numeradas y una línea de ayuda. Mientras está abierta, la salida de `agy` se retiene y el teclado va a la ventana; ambos leen del mismo canal de entrada, así que no hay dos lectores compitiendo por el terminal. Teclas: `↑↓`, `Tab`, `j`/`k`, `1`..`6`, `Enter` y `Esc`.

Al elegir la opción n de una pregunta, `run` teclea en el prompt nativo de `agy` n-1 flechas abajo y `Enter`, espera 400 ms y abre la pregunta siguiente. "Escribir respuesta…" lleva a la opción Write-in de `agy` y `Esc` cierra la ventana sin teclear nada. Al cerrar, `run` borra las filas que ocupó la ventana y cambia el tamaño del PTY una fila y lo restaura; `agy` recibe `SIGWINCH` y repinta su interfaz.

Durante `install`, si el binario `agy` está en un directorio en el que el usuario puede escribir (por defecto `~/.local/bin/agy`), `agy-gomemory` lo renombra a `.agy-real` con un `rename` atómico e instala en su lugar un shim POSIX (`# agy-gomemory-shim`). Si `agy-gomemory` desaparece, el shim ejecuta `.agy-real` directamente. El correo se oculta desde la siguiente ejecución de `agy`, sin recargar `~/.zshrc` ni abrir otra terminal, y `uninstall` devuelve `.agy-real` a su nombre `agy`. El bloque en el perfil de shell solo se usa cuando el directorio de `agy` no admite escritura.

#### Nombre del proceso y multiplexores (herdr)

Multiplexores como herdr identifican al agente por el `argv[0]` del proceso en primer plano del panel. Por eso `run` se re-ejecuta con `execve` y `argv[0]=agy` en cuanto arranca (en Linux y macOS; la variable `AGY_GOMEMORY_ARGV0` evita un bucle y se borra después), y lanza el binario real también con `argv[0]=agy`. En la rama del shim sin `agy-gomemory`, `exec -a agy` se usa solo si el shell lo admite (bash y zsh sí, dash no).

### 4. Nerd Fonts embebidas (`fonts`)

El binario incluye `FiraCodeNerdFont-Regular.ttf`, `JetBrainsMonoNerdFont-Regular.ttf`, `MesloLGSNerdFont-Regular.ttf` y `SymbolsNerdFont-Regular.ttf` comprimidas con `gzip` mediante `//go:embed`. `install` (o `agy-gomemory fonts`) las extrae de forma atómica e idempotente en `~/Library/Fonts` (macOS), `~/.local/share/fonts` con refresco `fc-cache -f` (Linux) o `%LOCALAPPDATA%\Microsoft\Windows\Fonts` (Windows). No sobrescribe fuentes previas del usuario y `uninstall` solo elimina los archivos que instaló `agy-gomemory`.

### 5. Auto-actualización (`update`)

`agy-gomemory update` valida estrictamente el formato `owner/repo` del parámetro `--repo` antes de consultar la API de GitHub Releases, descarga el binario de la plataforma actual y `SHA256SUMS.txt` sobre HTTPS con contexto cancelable, comprueba el digest SHA-256 y reemplaza el binario de forma atómica.

## Referencia de opciones (`install` y `config`)

Los flags se validan de forma estricta en la CLI: un valor desconocido devuelve error inmediato en lugar de ignorarse. Lo mismo ocurre si `config.json` contiene JSON malformado.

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
| `--confirm-box` / `--no-confirm-box` | Activa o desactiva la ventana de preguntas y el atajo en `run`. |
| `--confirm-hotkey <atajo>` | Atajo para abrir la ventana a mano (por ejemplo `ctrl+o`). |
| `--auto-hcd-clarify` / `--no-auto-hcd-clarify` | Activa o desactiva el aviso de `PreInvocation` que pide al modelo usar `ask_question` (`/socratica`, `/plan` y HCD `clarify`). |
| `--fonts` / `--no-fonts` | Instala u omite las 4 Nerd Fonts embebidas durante `install`. |
| `--set-color <rol=#RRGGBB>` | Sobrescribe un token de color (repetible); `--reset-custom` limpia overrides. |
| `--dry-run` | Muestra los cambios planificados sin escribir archivos. |

## Variables de entorno

| Variable | Efecto |
|---|---|
| `AGY_HOME` | Directorio base de `agy` (defecto `~/.gemini/antigravity-cli`). |
| `AGY_CONFIG_HOME` | Directorio de `hooks.json` y `mcp_config.json` (defecto `~/.gemini/config`). |
| `AGY_BIN` | Ruta explícita al binario `agy` usada por `agy-gomemory run`. |
| `AGY_GOMEMORY_BIN_DIR` | Directorio donde se crea el enlace simbólico global `agy-gomemory` (defecto `~/.local/bin`). |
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
| `AGY_GOMEMORY_AUTO_HCD_CLARIFY` | `0` o `1` para el aviso de `PreInvocation`. |
| `AGY_GOMEMORY_CONFIRM_BOX` | `0` o `1` para desactivar o activar la ventana de preguntas en `run`. |
| `AGY_GOMEMORY_CONFIRM_HOTKEY` | Sobrescribe el atajo de la ventana (por ejemplo `ctrl+g`). |
| `AGY_GOMEMORY_ARGV0` | Uso interno de `run` durante la re-ejecución con `argv[0]=agy`. Se borra antes de lanzar `agy`. |
| `AGY_GOMEMORY_PTY_PID` / `AGY_GOMEMORY_OVERLAY_FILE` | Las exporta `run` a `agy` y a sus hooks cuando la ventana está activa. No hace falta definirlas a mano. |
| `NO_COLOR=1` | Desactiva colores ANSI. |

## Pruebas y compilación

```bash
make check          # gofmt, go vet, pruebas de arquitectura y cobertura >= 80 %
make arch-test      # Límites hexagonales en tests/architecture/...
make cover          # Porcentaje global de cobertura
make vet            # Análisis estático (go vet ./...)
make test           # Suite completa con detector de carreras (go test -race -count=1 ./...)
make vuln           # Escaneo de vulnerabilidades con govulncheck
make build          # Binario local optimizado (-trimpath -ldflags="-s -w")
make release-local  # Binarios Linux/macOS/Windows + SHA256SUMS.txt en dist/
```
