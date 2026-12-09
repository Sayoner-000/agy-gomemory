# Cuadro de confirmación estilo OpenCode y popover HCD/Socrática en agy CLI

ID: HCD-001
Tipo: feature
Carril: full
Motivo: Decisiones interdependientes de arquitectura TUI/PTY vs hooks nativos de agy y disparadores de HCD/Socrática

## Intención
Reducir fricción cuando el usuario deba confirmar una acción o aclarar una solicitud ambigua en `agy` CLI, integrando un cuadro de confirmación estilo OpenCode (extraído de `ConfirmBox` en `internal/wizard/wizard.go` hacia un paquete TUI reutilizable y documentado en `DESIGN.md`) y un flujo interactivo que aplique HCD (`mem hcd`) y Socrática (`socratica_flow` / `/socratica`) de `gomemory` antes de ejecutar cambios.

Normas aplicables: Constitución Técnica v2.2.0 (§1.2 Go 1.27.x biblioteca estándar primero y `context.Context`, §3 separación de capas, §10 pruebas verificables, §20 sin secretos ni dependencias sin justificación, §21 simplicidad primero e idempotencia) y Playbook HCD (`HCD-FLOW-01`, `HCD-FLOW-02`, `HCD-DEF-01`, `HCD-TRACE-01`, `HCD-CLEAN-01..04`).

## Alcance
Incluido: Arquitectura híbrida en Linux (`agy-gomemory run` sobre PTY + hooks oficiales de `agy` + `statusLine` estrictamente informativo; fuera de Linux degrada a modo hooks sin PTY): (1) Paquete `internal/tui` reutilizable (y ampliación de `DESIGN.md`) con cuadro de confirmación estilo OpenCode de 5 acciones compactas (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`) en 1 fila cuando el ancho ≥ 72 columnas y wrap adaptable en 2 filas si el terminal es más estrecho; (2) Protocolo PTY en `agy-gomemory run`: el atajo configurable (defecto `Ctrl+O`, byte `0x0f`) pausa temporalmente el reenvío de salida del PTY, abre el `ConfirmBox` en pantalla alterna temporal (`\x1b[?1049h` / `\x1b[?1049l`) y al confirmar restaura la pantalla e inyecta la acción al PTY (`Aplicar` → `\r`, `Saltar` → `\x1b`, `Cancelar` → `\x03`, `Socrática` → `/socratica `, `HCD` → `/hcd\r`); (3) Contrato oficial de hook `PreInvocation` en `agy-gomemory hook`: consulta `mem hcd show --json` y, solo cuando `stage == "clarify"` (o `next_action.skill == "hcd-clarify"`) y la revisión de definición no fue notificada aún, emite por `stdout` `{"injectSteps":[{"systemMessage":"..."}]}` guiando al agente a resolver la aclaración con el selector nativo `ask_question` (máximo 3 preguntas) sin ejecutar escrituras antes de aprobación; (4) `statusLine` en `internal/render` permanece estrictamente informativo mostrando un badge cuando `stage == "clarify"`; (5) Configuración empaquetada en `config.json` (`confirm_box`, `confirm_hotkey`, `auto_hcd_clarify`), wizard interactivo e `install`/`uninstall` desacoplando el wrapper de shell `agy() → agy-gomemory run "$@"` de `hide_email` para que se gestione cuando `hide_email || confirm_box` esté activo.
Excluido: Modificar o parchear el binario propietario de Antigravity CLI (`agy`), interceptar heurísticamente texto arbitrario del TUI de `agy` sin atajo explícito, reemplazar el motor `mem hcd` o `socratica_flow` de `gomemory`, soporte PTY nativo fuera de Linux (Windows/macOS quedan en modo hooks) y soporte para Antigravity App (escritorio) o Antigravity IDE.

## ¿Qué pasa si no lo hacemos?
El usuario debe escribir comandos largos (`/hcd`, `/socratica`, respuestas textuales de confirmación) manualmente cada vez que hay ambigüedad o una decisión crítica en `agy` CLI, aumentando la fricción operativa y el riesgo de que el agente suponga requisitos en lugar de aclararlos con HCD/Socrática.

## Alternativa más barata
Usar únicamente el hook `PreInvocation` de `agy` emitiendo `{"injectSteps":[{"systemMessage":"..."}]}` sin extraer `ConfirmBox` ni añadir el atajo PTY `Ctrl+O` en `agy-gomemory run`. Reduce el esfuerzo de desarrollo, pero no ofrece el cuadro interactivo estilo OpenCode ni el disparo rápido de `/socratica` y `/hcd` desde teclado.

## Historias

### US1. Cuadro de confirmación estilo OpenCode en agy CLI
Como usuario de `agy` CLI con `agy-gomemory run`, quiero abrir con un atajo de teclado (`Ctrl+O`) un cuadro interactivo estilo OpenCode con las 5 acciones rápidas (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`), para reducir fricción y evitar escribir comandos repetitivos o aprobaciones accidentales.
- C-01: Dado una sesión interactiva en `agy-gomemory run` con `confirm_box: true`, cuando el usuario pulsa el atajo configurado (defecto `Ctrl+O`), entonces se abre el cuadro estilo OpenCode en pantalla alterna temporal con las 5 acciones compactas (`Aplicar`, `Saltar`, `Cancelar`, `Socrática`, `HCD`) navegables con `←/→`/`Tab`, `Enter` y `Esc` (sin desbordar el ancho de 80 columnas), y al confirmar restaura la pantalla e inyecta exactamente la secuencia correspondiente al PTY (`\r`, `\x1b`, `\x03`, `/socratica `, `/hcd\r`).
- C-02: Dado un entorno sin TTY, una plataforma distinta de Linux o `confirm_box: false` en `config.json`, cuando se ejecuta `agy-gomemory run` o `agy-gomemory hook`, entonces no se intercepta el teclado ni se auto-aprueba ninguna acción: se delega sin intervención al comportamiento nativo de `agy` sin bloquear ni corromper la terminal.

### US2. Flujo de aclaración HCD y Socrática de gomemory
Como usuario que trabaja con unidades HCD con aclaraciones abiertas o desea refinar un prompt con Socrática, quiero que `agy-gomemory` detecte automáticamente aclaraciones HCD abiertas vía `PreInvocation` y permita disparar Socrática con el atajo `Ctrl+O` → `Socrática`, para aclarar la intención con ≤ 3 preguntas antes de ejecutar cambios.
- C-03: Dado una unidad HCD activa donde `mem hcd show --json` reporta `stage == "clarify"` (o `next_action.skill == "hcd-clarify"`), cuando `agy` invoca `agy-gomemory hook` en `PreInvocation` con `auto_hcd_clarify: true`, entonces el hook emite por `stdout` un JSON válido `{"injectSteps":[{"systemMessage":"..."}]}` una sola vez por `definition_revision` indicando resolver la aclaración vía `ask_question` con un máximo de 3 preguntas (opciones seleccionables, respuesta libre y omisión) y sin modificar archivos antes de la aprobación explícita; y en paralelo `statusLine` muestra de forma informativa el estado `clarify`.
- C-04: Dado que el usuario pulsa `Esc` en el cuadro `Ctrl+O` o cancela/omite el flujo de aclaración, cuando vuelve a la sesión, entonces no se inyecta ningún comando destructivo al PTY y tanto el prompt original como el estado de la unidad HCD permanecen intactos sin respuestas supuestas.

### US3. Integración empaquetada en la configuración de agy-gomemory
Como usuario que instala o configura `agy-gomemory`, quiero activar, desactivar y ajustar `confirm_box`, `confirm_hotkey` y `auto_hcd_clarify` desde `config.json`, el wizard e `install`/`uninstall`, para mantener una instalación reproducible, desacoplada de `hide_email` y completamente reversible.
- C-05: Dado `agy-gomemory install` con `confirm_box: true` (incluso con `hide_email: false`) y luego `agy-gomemory uninstall`, cuando se ejecuta `install`, entonces se persisten `confirm_box`, `confirm_hotkey` y `auto_hcd_clarify` en `config.json` y se instala el bloque gestionado del wrapper de shell en `.bashrc`/`.zshrc` junto a `hooks.json` y `settings.json`; y cuando se ejecuta `uninstall`, entonces se restauran `settings.json`, `hooks.json`, `mcp_config.json` y el bloque gestionado de `.bashrc`/`.zshrc` preservando el resto de claves del usuario y eliminando el directorio de instalación.

## Aclaraciones
- [x] Q1. ¿Qué superficie técnica usará el cuadro de confirmación estilo OpenCode y el popover HCD/Socrática? → C — Híbrida: ConfirmBox PTY en agy-gomemory run para confirmaciones rápidas + flujo interactivo HCD/Socrática vía hooks, ask_question y statusLine en agy
- [x] Q2. ¿Cuándo debe dispararse el popover/flujo de aclaración HCD/Socrática? → C — Configurable en config.json: automático si hay unidad HCD con aclaraciones abiertas, y manual/atajo para Socrática en prompts generales
- [x] Q3. ¿Qué acciones rápidas debe ofrecer el cuadro de confirmación estilo OpenCode además de Aplicar / Saltar / Cancelar? → B — Aplicar, Saltar, Cancelar + Aclarar con Socrática + Abrir/Retomar HCD (5 acciones compactas en 1 fila)

## Slices
### VS-01. Cuadro de confirmación estilo OpenCode reutilizable y atajo PTY (Ctrl+O)
Tareas: 1, 2
Criterios: C-01, C-02, C-04

### VS-02. Detección automática de aclaraciones HCD en PreInvocation y badge informativo en statusLine
Tareas: 3, 4
Criterios: C-03

### VS-03. Empaquetado en config.json, wizard, install y uninstall desacoplado de hide_email
Tareas: 5, 6, 7
Criterios: C-05

## Checklist
- [x] 1. Extraer ConfirmBox estilo OpenCode a internal/tui con 5 acciones compactas, wrap adaptable <= 80 cols y reglas en DESIGN.md → go test ./internal/tui -run '^TestConfirmBox'
- [x] 2. Integrar atajo PTY configurable (Ctrl+O) en internal/privacy con pantalla alterna temporal, inyección de las 5 acciones y degradación segura sin TTY o confirm_box=false → go test ./internal/privacy -run '^TestConfirmOverlay'
- [x] 3. Emitir injectSteps en PreInvocation desde internal/flow y cmd/agy-gomemory cuando mem hcd show --json reporta stage==clarify, deduplicado por definition_revision → go test ./internal/flow -run '^TestPreInvocationHCDClarify'
- [x] 4. Mostrar badge informativo de aclaración HCD abierta (clarify) en statusLine desde internal/render → go test ./internal/render -run '^TestRenderHCDClarifyBadge'
- [x] 5. Añadir confirm_box, confirm_hotkey y auto_hcd_clarify a internal/config, flags CLI y wizard interactivo → go test ./internal/config -run '^TestConfirmBoxConfig'
- [x] 6. Desacoplar el bloque de shell en internal/install para gestionarse cuando hide_email || confirm_box y revertirse limpiamente en uninstall → go test ./internal/install -run '^TestInstallAndUninstallShellConfirmBox'
- [x] 7. Ejecutar regresión completa, análisis estático y validar binario compilado → go vet ./... && go test -race ./...

## Evidencia
<!-- La escribe `mem hcd verify`. Lo escrito a mano aquí no cuenta. -->
- 2026-12-09 17:30 -05:00 · tarea 1 · rojo observado · caducada · `go test ./internal/tui -run '^TestConfirmBox'` (salida 1)
      # github.com/Sayoner-000/agy-gomemory/internal/tui [github.com/Sayoner-000/agy-gomemory/internal/tui.test]
      internal/tui/confirm_test.go:18:13: undefined: DefaultChoices
      internal/tui/confirm_test.go:24:13: undefined: RenderConfirmBox
      internal/tui/confirm_test.go:51:13: undefined: RenderConfirmBox
      internal/tui/confirm_test.go:62:13: undefined: DefaultChoices
      internal/tui/confirm_test.go:67:14: undefined: RunConfirmBox
      internal/tui/confirm_test.go:71:12: undefined: ActionSocratica
      internal/tui/confirm_test.go:72:39: undefined: ActionSocratica
      internal/tui/confirm_test.go:74:12: undefined: PayloadFor
      internal/tui/confirm_test.go:75:44: undefined: PayloadFor
      internal/tui/confirm_test.go:80:17: undefined: RunConfirmBox
      internal/tui/confirm_test.go:80:17: too many errors
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/tui [build failed]
      FAIL
- 2026-12-09 17:31 -05:00 · tarea 1 · verde · caducada · `go test ./internal/tui -run '^TestConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	0.002s
- 2026-12-09 17:31 -05:00 · tarea 2 · rojo observado · caducada · `go test ./internal/privacy -run '^TestConfirmOverlay'` (salida 1)
      # github.com/Sayoner-000/agy-gomemory/internal/privacy [github.com/Sayoner-000/agy-gomemory/internal/privacy.test]
      internal/privacy/overlay_test.go:13:12: undefined: ParseHotkey
      internal/privacy/overlay_test.go:16:12: undefined: ParseHotkey
      internal/privacy/overlay_test.go:22:8: undefined: NewPauseableWriter
      internal/privacy/overlay_test.go:27:2: undefined: ProxyInputWithOverlay
      internal/privacy/overlay_test.go:54:8: undefined: NewPauseableWriter
      internal/privacy/overlay_test.go:58:2: undefined: ProxyInputWithOverlay
      internal/privacy/overlay_test.go:73:8: undefined: NewPauseableWriter
      internal/privacy/overlay_test.go:76:2: undefined: ProxyInputWithOverlay
      internal/privacy/overlay_test.go:77:14: undefined: tui.ActionDismiss
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/privacy [build failed]
      FAIL
- 2026-12-09 17:31 -05:00 · tarea 2 · verde · caducada · `go test ./internal/privacy -run '^TestConfirmOverlay'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	0.003s
- 2026-12-09 17:32 -05:00 · tarea 3 · rojo observado · caducada · `go test ./internal/flow -run '^TestPreInvocationHCDClarify'` (salida 1)
      # github.com/Sayoner-000/agy-gomemory/internal/flow [github.com/Sayoner-000/agy-gomemory/internal/flow.test]
      internal/flow/hcd_clarify_test.go:10:8: undefined: HCDClarifyState
      internal/flow/hcd_clarify_test.go:19:14: undefined: BuildPreInvocationClarify
      internal/flow/hcd_clarify_test.go:37:16: undefined: BuildPreInvocationClarify
      internal/flow/hcd_clarify_test.go:47:16: undefined: BuildPreInvocationClarify
      internal/flow/hcd_clarify_test.go:55:16: undefined: BuildPreInvocationClarify
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/flow [build failed]
      FAIL
- 2026-12-09 17:32 -05:00 · tarea 3 · falló · caducada · `go test ./internal/flow -run '^TestPreInvocationHCDClarify'` (salida 1)
      # github.com/Sayoner-000/agy-gomemory/internal/flow [github.com/Sayoner-000/agy-gomemory/internal/flow.test]
      internal/flow/flow.go:183:6: undefined: prev
      internal/flow/flow.go:184:18: undefined: prev
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/flow [build failed]
      FAIL
- 2026-12-09 17:32 -05:00 · tarea 3 · verde · caducada · `go test ./internal/flow -run '^TestPreInvocationHCDClarify'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	0.004s
- 2026-12-09 17:33 -05:00 · tarea 4 · rojo observado · caducada · `go test ./internal/render -run '^TestRenderHCDClarifyBadge'` (salida 1)
      --- FAIL: TestRenderHCDClarifyBadge (0.00s)
          render_test.go:78: se esperaba 1 línea HCD para stage=clarify (incluso con Total=0), got []
      FAIL
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/render	0.003s
      FAIL
- 2026-12-09 17:33 -05:00 · tarea 4 · verde · caducada · `go test ./internal/render -run '^TestRenderHCDClarifyBadge'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	0.003s
- 2026-12-09 17:34 -05:00 · tarea 5 · rojo observado · caducada · `go test ./internal/config -run '^TestConfirmBoxConfig'` (salida 1)
      # github.com/Sayoner-000/agy-gomemory/internal/config [github.com/Sayoner-000/agy-gomemory/internal/config.test]
      internal/config/config_test.go:10:10: cfg.ConfirmBox undefined (type Config has no field or method ConfirmBox)
      internal/config/config_test.go:13:9: cfg.ConfirmHotkey undefined (type Config has no field or method ConfirmHotkey)
      internal/config/config_test.go:14:56: cfg.ConfirmHotkey undefined (type Config has no field or method ConfirmHotkey)
      internal/config/config_test.go:16:10: cfg.AutoHCDClarify undefined (type Config has no field or method AutoHCDClarify)
      internal/config/config_test.go:21:6: cfg.ConfirmHotkey undefined (type Config has no field or method ConfirmHotkey)
      internal/config/config_test.go:22:6: cfg.AutoHCDClarify undefined (type Config has no field or method AutoHCDClarify)
      internal/config/config_test.go:30:12: loaded.ConfirmHotkey undefined (type Config has no field or method ConfirmHotkey)
      internal/config/config_test.go:31:63: loaded.ConfirmHotkey undefined (type Config has no field or method ConfirmHotkey)
      internal/config/config_test.go:33:12: loaded.AutoHCDClarify undefined (type Config has no field or method AutoHCDClarify)
      internal/config/config_test.go:49:12: loaded.ConfirmBox undefined (type Config has no field or method ConfirmBox)
      internal/config/config_test.go:49:12: too many errors
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/config [build failed]
      FAIL
- 2026-12-09 17:34 -05:00 · tarea 5 · verde · caducada · `go test ./internal/config -run '^TestConfirmBoxConfig'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	0.003s
- 2026-12-09 17:34 -05:00 · tarea 6 · rojo observado · caducada · `go test ./internal/install -run '^TestInstallAndUninstallShellConfirmBox'` (salida 1)
      --- FAIL: TestInstallAndUninstallShellConfirmBox (0.00s)
          install_test.go:222: wrapper de shell no instalado con confirm_box=true y hide_email=false: "# keep me\n"
      FAIL
      FAIL	github.com/Sayoner-000/agy-gomemory/internal/install	0.005s
      FAIL
- 2026-12-09 17:34 -05:00 · tarea 6 · verde · caducada · `go test ./internal/install -run '^TestInstallAndUninstallShellConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	0.005s
- 2026-12-09 17:35 -05:00 · tarea 7 · verde · caducada · `go vet ./... && go test -race ./...` (salida 0)
      ?   	github.com/Sayoner-000/agy-gomemory/cmd/agy-gomemory	[no test files]
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	1.023s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	1.022s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	1.048s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/mcp	1.022s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	1.069s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	1.065s
      ok  	github.com/Sayoner-000/agy-gomemory/internal/theme	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	1.019s
      ?   	github.com/Sayoner-000/agy-gomemory/internal/wizard	[no test files]
- 2026-12-09 17:35 -05:00 · tarea 1 · verde · caducada · `go test ./internal/tui -run '^TestConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	0.002s
- 2026-12-09 17:35 -05:00 · tarea 2 · verde · caducada · `go test ./internal/privacy -run '^TestConfirmOverlay'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	0.002s
- 2026-12-09 17:35 -05:00 · tarea 3 · verde · caducada · `go test ./internal/flow -run '^TestPreInvocationHCDClarify'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	(cached)
- 2026-12-09 17:35 -05:00 · tarea 4 · verde · caducada · `go test ./internal/render -run '^TestRenderHCDClarifyBadge'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	0.004s
- 2026-12-09 17:35 -05:00 · tarea 5 · verde · caducada · `go test ./internal/config -run '^TestConfirmBoxConfig'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
- 2026-12-09 17:35 -05:00 · tarea 6 · verde · caducada · `go test ./internal/install -run '^TestInstallAndUninstallShellConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
- 2026-12-09 17:36 -05:00 · tarea 1 · verde · vigente · `go test ./internal/tui -run '^TestConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	(cached)
- 2026-12-09 17:36 -05:00 · tarea 2 · verde · vigente · `go test ./internal/privacy -run '^TestConfirmOverlay'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
- 2026-12-09 17:36 -05:00 · tarea 3 · verde · vigente · `go test ./internal/flow -run '^TestPreInvocationHCDClarify'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	(cached)
- 2026-12-09 17:36 -05:00 · tarea 4 · verde · vigente · `go test ./internal/render -run '^TestRenderHCDClarifyBadge'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	(cached)
- 2026-12-09 17:36 -05:00 · tarea 5 · verde · vigente · `go test ./internal/config -run '^TestConfirmBoxConfig'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
- 2026-12-09 17:36 -05:00 · tarea 6 · verde · vigente · `go test ./internal/install -run '^TestInstallAndUninstallShellConfirmBox'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
- 2026-12-09 17:36 -05:00 · tarea 7 · verde · vigente · `go vet ./... && go test -race ./...` (salida 0)
      ?   	github.com/Sayoner-000/agy-gomemory/cmd/agy-gomemory	[no test files]
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/mcp	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/theme	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	(cached)
      ?   	github.com/Sayoner-000/agy-gomemory/internal/wizard	[no test files]

## Siguiente
Cerrada con aprobación sobre la revisión f8f363b95031.
