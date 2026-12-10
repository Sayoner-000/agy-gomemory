# Changelog

Todos los cambios notables de este proyecto se documentan en este archivo.

El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y las versiones siguen [Semantic Versioning](https://semver.org/).

## [v2.4.2] - 2026-12-10

herdr muestra `agy` en su panel de agentes aunque se lance a través de `agy-gomemory`.

### Fixed
- herdr no listaba `agy` como agente. herdr lo reconoce por el `argv[0]` del proceso en primer plano del panel, y ese proceso era `agy-gomemory`; el `agy` real corría como `.agy-real` en el PTY interno. Ahora `run` se re-ejecuta con `argv[0]=agy` en Linux y macOS y lanza el binario real también con `argv[0]=agy`.
- El shim de `~/.local/bin/agy`, cuando `agy-gomemory` no está instalado, ejecuta `.agy-real` con `exec -a agy` si el shell lo admite. Para tener este cambio en un shim ya instalado hay que volver a ejecutar `agy-gomemory install`; `run` ya lo resuelve sin él.

## [v2.4.1] - 2026-12-09

Versión de mantenimiento del proceso de publicación. El código del binario es el de v2.4.0; solo cambia el número de versión.

### Changed
- Los workflows de GitHub Actions usan `actions/checkout@v7`, `actions/setup-go@v7` y `softprops/action-gh-release@v3`, que corren en Node 24. GitHub está retirando Node 20 y el CI ya avisaba.
- `release.yml` publica como prerelease los tags con sufijo (`v2.4.1-rc.1`, `v2.4.1-test.1`). GitHub no marca una prerelease como "Latest", así que `install.sh` y `agy-gomemory update` no las instalan.

## [v2.4.0] - 2026-12-09

Las preguntas que hace el modelo con `ask_question` aparecen en una ventana centrada encima de `agy`, con el formato de pi-gomemory, y la opción elegida se marca en el prompt de `agy`. `Ctrl+O` vuelve a funcionar en terminales con el protocolo de teclado Kitty.

### Added
- Ventana de preguntas en `agy-gomemory run`. Cuando el modelo llama a `ask_question`, el hook `PreToolUse` lee las preguntas y avisa a `run` con `SIGUSR1` y un archivo JSON en un directorio privado de la sesión. `run` abre una ventana por pregunta; al elegir la opción n teclea en el prompt de `agy` n-1 flechas abajo y `Enter`, y luego abre la pregunta siguiente. "Escribir respuesta…" lleva a la opción Write-in de `agy` y `Esc` cierra la ventana sin teclear nada.
- Variables `AGY_GOMEMORY_PTY_PID` y `AGY_GOMEMORY_OVERLAY_FILE`, que `run` exporta a `agy` y a sus hooks cuando `confirm_box` está activo.
- Teclas `j`/`k` para moverse y `6` para elegir en la ventana.

### Changed
- La ventana (y la que abre `Ctrl+O`) se dibuja centrada encima de la interfaz de `agy` en lugar de ocupar la pantalla alterna. Mide el 84 % del ancho del terminal, entre 32 y 86 columnas, y parte en varias líneas los textos largos. Al cerrarla, `run` cambia el tamaño del PTY una fila y lo restaura para que `agy` repinte.
- `PreInvocation` ya no abre ninguna ventana con `/plan`, `/socratica` o HCD `clarify`: solo pide al modelo que pregunte con `ask_question`, y esas preguntas son las que muestra la ventana.
- El teclado se lee en un solo sitio: una goroutine lee la entrada y tanto el reenvío a `agy` como la ventana consumen del mismo canal.
- La ayuda de `--confirm-box` y la documentación explican que en `run` la ventana se activa con `confirm_box` en `config.json` o con `AGY_GOMEMORY_CONFIRM_BOX=1`.

### Fixed
- `Ctrl+O` no abría el cuadro en Ghostty, Kitty y otras terminales que envían las teclas con el protocolo Kitty (`CSI u`) o con `modifyOtherKeys`. El atajo se reconoce en los tres formatos, se descartan los eventos de soltar tecla y la ventana entiende `Enter`, `Esc`, `Tab`, flechas y `Ctrl+C` en formato `CSI u`.
- Pulsar solo `Esc` ya no deja la ventana esperando más teclas cuando la entrada no es un descriptor de archivo.

### Security
- `run` valida cada petición antes de pintarla: tamaño máximo de 16 KB, sin caracteres de control en títulos, preguntas ni opciones, y solo acepta como teclas a inyectar `Esc` o texto imprimible con flechas abajo y `Enter` final. El archivo de la petición se escribe con permisos `0600` dentro de un directorio `0700` que se borra al salir.

## [v2.3.0] - 2026-12-09

Migración a arquitectura hexagonal de 4 capas, pipeline de CI con pruebas de límites arquitectónicos y cobertura mínima del 80 %, corrección de diez bugs internos (B1 a B10) y reconexión del cuadro de confirmación sobre PTY.

### Added
- Workflow de CI (`.github/workflows/ci.yml`) con `gofmt`, `go vet`, `golangci-lint`, pruebas de arquitectura, suite con `-race`, umbral de cobertura >= 80 % y escaneo `govulncheck`.
- Pruebas de límites hexagonales con `go/parser` en `tests/architecture/architecture_test.go` y dobles de prueba compartidos en `tests/fakes/fakes.go`.
- Nuevos targets en `Makefile`: `arch-test`, `cover`, `check` y `vuln`.

### Changed
- Código reorganizado en 4 capas hexagonales: `internal/domain/*` (lógica pura sin imports de I/O ni sistema operativo), `internal/application/` (ports con `context.Context` y 11 casos de uso), `internal/adapters/{primary,secondary}/*` e `internal/infrastructure/composition.go` como composition root único.
- `cmd/agy-gomemory/main.go` reducido al arranque mínimo sobre `infrastructure.NewApp`.
- Propagación de `context.Context` en todas las operaciones de I/O, ejecución de subprocesos y descargas HTTP.

### Fixed
- Reconexión del cuadro de confirmación (`ConfirmBox`) sobre PTY en `internal/adapters/secondary/pty/pty_unix.go` mediante `ProxyInputWithOverlay` y `PauseableWriter` cuando `confirm_box=true` y en el asistente interactivo (B10).
- Inyección de `EnvPort` en `pty.Runner` para comportamiento determinista con `AGY_GOMEMORY_WRAPPED=1` (B1) y cierre limpio de la goroutine de lectura PTY al finalizar el proceso (B9).
- Truncado seguro por runas UTF-8 en `flow.ApplyEvent` para evitar cortar secuencias multibyte (B2).
- Escritura atómica con `os.CreateTemp` en configuración, caché de extras, instalación y extracción de fuentes (B3, B4).
- Validación estricta del formato `owner/repo` en `update` para impedir rutas arbitrarias en descargas (B6).
- Validación estricta de flags en CLI y fallo inmediato ante `config.json` corrupto en lugar de ignorar valores inválidos (B7, B8).

## [v2.2.0] - 2026-12-09

Auto-actualización con `agy-gomemory update` y enlace en `PATH`, fix del popup dinámico `PreInvocation` (`ephemeralMessage`), shim PTY automático sin `source ~/.zshrc` y sincronización en vivo de la barra HCD con `update_steps`.

### Added
- Subcomando `agy-gomemory update` (`--check`, `--force`, `--version`, `--repo`) en `internal/update` con descarga HTTPS desde GitHub Releases, verificación estricta de `SHA256SUMS.txt`, reemplazo atómico del binario y re-aplicación automática de configuración preservando `config.json`.
- Enlace simbólico global automático en `~/.local/bin/agy-gomemory` (`AGY_GOMEMORY_BIN_DIR`) gestionado por `install` y retirado por `uninstall`.
- Shim POSIX `# agy-gomemory-shim` en `~/.local/bin/agy`. El binario real pasa a `.agy-real` en el mismo directorio, el shim lo ejecuta directamente si falta `agy-gomemory` y `uninstall` deja todo como estaba. El correo se oculta sin `source ~/.zshrc`.

### Fixed
- Hook `PreInvocation` (`internal/flow/hcd_clarify.go`): cambiado `InjectStep` de `systemMessage` a `ephemeralMessage` (contrato real que procesa `agy`), filtrado el popup dinámico de `/plan` y `/socratica` a `invocationNum == 0`, y añadido `workspacePaths` como respaldo de `cwd` en `flow.Event`.
- Sincronización en vivo de la barra de progreso HCD (`internal/flow/flow.go`, `internal/render/render.go`, `internal/render/extras.go`): refleja el avance de `update_steps` durante `implement`, reduce la caché de extras a 3 s y la invalida al instante tras comandos `mem hcd`.
- `install` actualiza `config.json` con `config.Version` vigente y `doctor` verifica `agy-gomemory` en `PATH` y el estado del shim de ocultado de correo.

## [v2.1.0] - 2026-12-09

Soporte nativo de PTY en macOS para ocultar el correo en el encabezado, popup dinámico de aclaración al invocar `/socratica` y `/plan` sin interceptar `Ctrl+O`, cuatro Nerd Fonts embebidas en el binario instalador y marca simplificada `mem`.

### Added
- Soporte PTY nativo en macOS (`darwin`) en `internal/privacy/pty_darwin.go` y `internal/privacy/pty_unix.go` usando `TIOCPTYGRANT`, `TIOCPTYUNLK` y `TIOCPTYGNAME` sin CGO. La ocultación de correo funciona en macOS y Linux.
- Popup dinámico en `PreInvocation` (`internal/flow/hcd_clarify.go`): al detectar `/socratica`, `/socratic-q`, `/plan` o `/grill-me` (además de HCD en etapa `clarify`), emite `injectSteps` para abrir el selector nativo `ask_question` con hasta 3 preguntas de aclaración. Funciona en macOS, Linux y Windows.
- Cuatro Nerd Fonts embebidas en `internal/fonts` (`FiraCodeNerdFont`, `JetBrainsMonoNerdFont`, `MesloLGSNerdFont` y `SymbolsNerdFont`) comprimidas con `gzip`, con instalación offline e idempotente en `install` (`--fonts` / `--no-fonts`) y en el subcomando `agy-gomemory fonts`. `uninstall` borra solo las fuentes que instaló y `doctor` comprueba su estado.

### Changed
- `agy-gomemory run` dejó de interceptar `Ctrl+O` y reenvía toda la entrada de teclado a `agy` sin cambios; `confirm_box` pasa a `false` por defecto en `config.json`.
- `install` actualiza el perfil de shell principal (`~/.zshrc` o `~/.bashrc`) y también el secundario si existe en `HOME`; `uninstall` limpia todos los perfiles gestionados.
- El chip de marca de la barra pasa de `⟦mem⟧` a `mem` por defecto, con migración automática en `config.Normalize()`.

### Fixed
- `readKeyFrom` en `internal/tui/confirm.go` usa `unix.Poll` de 30 ms (`internal/tui/poll_unix.go`) para distinguir `Esc` solo de secuencias ANSI de flechas sin quedar bloqueado en un TTY raw.
- Versión mínima de `go.mod` ajustada a `go 1.27.4` para compilar de forma directa con Go de Homebrew en macOS.

## [v2.0.0] - 2026-12-09

Reescritura en un binario único en Go 1.27 que no depende de Node.js, con instalador interactivo, privacidad de terminal mediante PTY y cuadro de confirmación integrado con HCD y Socrática.

### Added
- Binario único en Go 1.27 (`cmd/agy-gomemory`, `internal/*`) con compilación multiplataforma (`linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`) y verificación `SHA256SUMS.txt` en `install.sh` y GitHub Actions.
- Asistente interactivo TTY (`internal/wizard`) con detección de `agy`, `mem` y `codegraph`, vista previa en vivo de la barra y confirmaciones individuales antes de modificar `settings.json`, `hooks.json`, `mcp_config.json` y el perfil de shell.
- 9 paletas con contraste WCAG ≥ 4.5:1 y 4 estilos visuales (`internal/theme`): `gomemory`, `claude`, `tokyo`, `nord`, `catppuccin`, `rosepine`, `dracula`, `obsidian`, `emerald`, overrides `--set-color rol=#RRGGBB` y estilos `surface`, `capsule`, `powerline`, `clean`.
- Wrapper PTY de privacidad `agy-gomemory run` (`internal/privacy`), que oculta direcciones de correo electrónico en el encabezado de `agy` CLI preservando el ancho exacto en columnas y dejando intactas las secuencias ANSI (CSI/OSC) y el redimensionado `SIGWINCH`.
- Cuadro de confirmación rápido estilo OpenCode (`internal/tui`, `HCD-001`) con un atajo PTY configurable (`Ctrl+O` por defecto) que abre en pantalla alterna temporal 5 acciones compactas (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`) con ajuste automático para terminales de ≤ 80 columnas.
- Aclaraciones HCD automáticas: el hook `PreInvocation` emite `injectSteps` una sola vez por `definition_revision` cuando `mem hcd show --json` reporta `stage == "clarify"`, y `statusLine` muestra el indicador informativo `⚠ aclarar`.
- Diagnóstico `agy-gomemory doctor`, que comprueba `mem`, `codegraph`, `mcp_config.json`, contraste WCAG y limpieza de directorios MCP huérfanos (`--clean-stale`).
- Loop breaker fail-open en `internal/flow`, con una alerta visual cuando una misma herramienta falla 3 veces seguidas.

### Changed
- `install` y `uninstall` gestionan de forma atómica e idempotente el bloque de shell `agy() → agy-gomemory run "$@"` en `~/.bashrc` o `~/.zshrc` cuando `hide_email` o `confirm_box` están activos.
- `config.json` centraliza preferencias visuales, de privacidad (`hide_email`, `hide_email_mask`, `hide_emails`) y de confirmación (`confirm_box`, `confirm_hotkey`, `auto_hcd_clarify`).
- Documentación principal (`README.md`, `docs/README.md`, `DESIGN.md`) actualizada a la arquitectura en Go 1.27.

### Fixed
- `discoverMcps` ahora cruza los directorios de esquemas contra `mcp_config.json` y descarta carpetas MCP huérfanas que Antigravity CLI deja tras desinstalar un servidor.
- `StreamFilter` segmenta secuencias ANSI antes de redactar correos para evitar consumir parámetros SGR adyacentes (como códigos truecolor `160m`).

### Removed
- Implementación anterior en Node.js (`bin/agy-gomemory.js`, `lib/*.js`, `package.json`, `test/agy-gomemory.test.js`), reemplazada por el binario único en Go.
