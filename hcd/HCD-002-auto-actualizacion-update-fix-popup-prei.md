# Auto-actualización (update), fix popup PreInvocation y shim PTY automático

ID: HCD-002
Tipo: feature
Carril: fast
Motivo: Causas raíz verificadas en vivo y alcance acotado sin decisiones interdependientes

## Intención
Añadir agy-gomemory update y enlace en PATH (~/.local/bin/agy-gomemory), corregir el popup dinámico PreInvocation para usar ephemeralMessage, y activar el enmascaramiento de correo automático mediante shim en ~/.local/bin/agy sin requerir source ~/.zshrc.


## Alcance
Incluido: Fix del hook `PreInvocation` (`ephemeralMessage`, `invocationNum == 0`, `workspacePaths`), shim POSIX automático en `~/.local/bin/agy` (`.agy-real` + rollback exacto + guardia anti-recursión y passthrough no-TTY), enlace global `~/.local/bin/agy-gomemory`, paquete `internal/update` + subcomando `agy-gomemory update` (`--check`, `--force`, `--version`, `--repo`), y actualización de `install.sh`, `doctor`, `status` y documentación.
Excluido: Modificar el binario oficial de Antigravity CLI o activar auto-actualizaciones silenciosas en segundo plano.

## ¿Qué pasa si no lo hacemos?
El popup interactivo de `/plan` y `/socratica` sigue sin dispararse en `agy` por formato de payload incompatible (`systemMessage` vs `ephemeralMessage`), el correo continúa visible en la cabecera para usuarios que no recargan manualmente `~/.zshrc`, y cada actualización exige copiar y ejecutar `curl ... | bash`.

## Alternativa más barata
Documentar que el usuario ejecute `source ~/.zshrc` y `curl ... | bash` en cada versión, pero falla para usuarios no avanzados y deja roto el popup dinámico en `PreInvocation`.


## Aclaraciones
<!-- - [ ] Q1. pregunta abierta   ·   - [x] Q1. pregunta → respuesta -->


## Checklist
- [x] 1. Corregir `InjectStep` a `ephemeralMessage`, filtrar `invocationNum == 0` y leer `workspacePaths` en `internal/flow` → `go test -race ./internal/flow -run 'TestPreInvocation|TestDetectDynamic'`
- [x] 2. Añadir `BinLink` en `internal/config` y guardia `AGY_GOMEMORY_WRAPPED` / passthrough no-TTY en `internal/privacy` → `go test -race ./internal/config ./internal/privacy`
- [x] 3. Instalar/restaurar shim automático `# agy-gomemory-shim` y symlink `BinLink` en `internal/install` → `go test -race ./internal/install -run 'TestInstall|TestUninstall|TestShim'`
- [x] 4. Implementar `internal/update` con descarga GitHub Releases, verificación SHA-256 y reemplazo atómico → `go test -race ./internal/update/...`
- [x] 5. Conectar subcomando `update`, diagnósticos en `doctor`, `install.sh` y documentación (`README.md`, `docs/README.md`, `CHANGELOG.md`) → `bash -n install.sh && go build ./cmd/agy-gomemory`
- [x] 6. Ejecutar regresión completa y verificación estática → `go vet ./... && go test -race ./...`

## Evidencia
<!-- La escribe `mem hcd verify`. Lo escrito a mano aquí no cuenta. -->
- 2026-12-09 20:09 -05:00 · tarea 1 · verde · caducada · `go test -race ./internal/flow -run 'TestPreInvocation|TestDetectDynamic'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	1.164s
- 2026-12-09 20:09 -05:00 · tarea 2 · verde · caducada · `go test -race ./internal/config ./internal/privacy` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
- 2026-12-09 20:09 -05:00 · tarea 3 · verde · caducada · `go test -race ./internal/install -run 'TestInstall|TestUninstall|TestShim'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	2.791s
- 2026-12-09 20:10 -05:00 · tarea 4 · verde · caducada · `go test -race ./internal/update/...` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/update	(cached)
- 2026-12-09 20:10 -05:00 · tarea 5 · verde · caducada · `bash -n install.sh && go build -o /tmp/agy-gomemory-verify ./cmd/agy-gomemory && rm -f /tmp/agy-gomemory-verify` (salida 0)
- 2026-12-09 20:10 -05:00 · tarea 6 · verde · caducada · `go vet ./... && go test -race ./...` (salida 0)
      ?   	github.com/Sayoner-000/agy-gomemory/cmd/agy-gomemory	[no test files]
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/fonts	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/mcp	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/theme	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/update	(cached)
      ?   	github.com/Sayoner-000/agy-gomemory/internal/wizard	[no test files]
- 2026-12-09 20:12 -05:00 · tarea 1 · verde · vigente · `go test -race ./internal/flow -run 'TestPreInvocation|TestDetectDynamic'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	1.122s
- 2026-12-09 20:12 -05:00 · tarea 2 · verde · vigente · `go test -race ./internal/config ./internal/privacy` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
- 2026-12-09 20:12 -05:00 · tarea 3 · verde · vigente · `go test -race ./internal/install -run 'TestInstall|TestUninstall|TestShim'` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
- 2026-12-09 20:12 -05:00 · tarea 4 · verde · vigente · `go test -race ./internal/update/...` (salida 0)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/update	(cached)
- 2026-12-09 20:12 -05:00 · tarea 5 · verde · vigente · `bash -n install.sh && go build -o /tmp/agy-gomemory-verify ./cmd/agy-gomemory && rm -f /tmp/agy-gomemory-verify` (salida 0)
- 2026-12-09 20:12 -05:00 · tarea 6 · verde · vigente · `go vet ./... && go test -race ./...` (salida 0)
      ?   	github.com/Sayoner-000/agy-gomemory/cmd/agy-gomemory	[no test files]
      ok  	github.com/Sayoner-000/agy-gomemory/internal/config	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/flow	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/fonts	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/install	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/mcp	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/privacy	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/render	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/theme	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/tui	(cached)
      ok  	github.com/Sayoner-000/agy-gomemory/internal/update	(cached)
      ?   	github.com/Sayoner-000/agy-gomemory/internal/wizard	[no test files]

## Siguiente
Cerrada con aprobación sobre la revisión f0da0716c26f.
