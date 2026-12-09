# Documentación de `agy-gomemory`

## ¿Qué hace este proyecto?

`agy-gomemory` es una barra de estado y panel de seguimiento en terminal para **Antigravity CLI (`agy`)**, diseñada con el mismo lenguaje visual que `pi-gomemory`.

Su objetivo es mostrar de un vistazo, mientras trabajas en `agy`, la información operativa más relevante sin salir de la terminal:

1. **Línea principal**: insignia `⟦mem⟧`, uso de la ventana de contexto con barra de progreso, tokens consumidos (y acierto de caché), coste de la sesión, modelo activo y rama de Git actual (`*` si hay cambios).
2. **Unidad HCD activa** *(opcional, vía `mem hcd show --json`)*: identificador de la unidad de cambio en curso, tipo, fase y barra de progreso de tareas completadas.
3. **Flujo del turno y actividad viva**: paso que se está ejecutando en ese instante arriba, historial de pasos recientes debajo en formato de árbol (`├─` / `└─`), alerta de aprobación (`⚠`), subagentes activos (`↳`), tareas y mensajes en cola.
4. **Panel de cuota, MCPs y sesión**: consumo de ventanas de 5 horas y semanales por grupo (con marcador de ritmo `┃` y aviso `↓`), servidores MCP conectados (`● nombre N`) y metadatos de sesión (`modo`: `plan`/`accept-edits`/`auto`, `sandbox`, `vim`, artefactos).

```text
 ⟦mem⟧  ━━────────── 18% (188.7k/1.05M) │ ↑184.2k ↓12.4k · caché 94% │ ~$0.123       Gemini 4 Neon (Medium) (main*) 
─────────────────────────────────────────────────────────────────────┬──────────────────────────────────────────────
 ◆ HCD-098  fix · implement  ━━━━──────  2/5 · 40 %                  │  ▶ Gemini      5h  ━━━━━━─┃ 80.4% · 4h 25m
● Repetir las pruebas  npm test  2.3s                                │                sem ━━━━━━━┃ 95.2% · 6d 23h
  ├─ ✓ Corregir el ancho del panel  lib/statusline.js  650ms         │  · Claude/GPT  5h  ━━━━━━━━  100% · libre
  ├─ ✗ Ejecutar las pruebas  npm test  4.1s                          │                sem ━━━━━━━━  100% · libre
  ├─ ✓ grep_search  "renderPanel"  820ms                             ├──────────────────────────────────────────────
  └─ 5 pasos · 14.2s · 1 fallo · 1 anterior                          │  mcp    ● gomemory 33   ● codegraph 1 
↳ 1 subagente (research) · 1 en cola                                 │  modo   plan   sandbox  2 art.
```

## Principios de diseño

- **Cero dependencias externas**: funciona únicamente con **Node.js ≥ 18**.
- **Sin acceso a credenciales**: no lee tokens ni secretos de `agy`; recibe los datos directamente por `stdin` en formato JSON cuando `agy` invoca el script de barra de estado.
- **Instalación autónoma e idempotente**: al instalar, copia los scripts necesarios a `~/.gemini/antigravity-cli/agy-gomemory/`, de modo que no depende del repositorio local ni de la caché de `npx`.
- **Rollback seguro**: guarda una copia de seguridad de `settings.json` y registra los valores exactos de las claves modificadas para deshacer solo lo que tocó (respetando cambios posteriores del usuario salvo `--force` o `--full`).
- **Adaptativo y accesible**: recorta bloques de menor prioridad si el terminal es estrecho, respeta `NO_COLOR=1` y usa glifos diferenciados por estado además del color (ver [../DESIGN.md](../DESIGN.md)).

## Arquitectura del proyecto

```text
agy-gomemory/
├── install.sh            # Instalador en un comando desde GitHub (curl | bash)
├── bin/
│   └── agy-gomemory.js   # CLI: install, uninstall, status, preview y help
├── lib/
│   ├── settings.js       # Rutas de configuración, lectura segura y escritura atómica de JSON
│   ├── statusline.js     # Renderizado de la barra, panel HCD, flujo, cuota y caché (10 s)
│   └── flow.js           # Receptor silencioso de hooks de agy para reconstruir el flujo del turno
├── test/
│   └── agy-gomemory.test.js  # Suite de pruebas con node:test
├── docs/
│   └── README.md         # Esta documentación
├── DESIGN.md             # Especificación del lenguaje visual, paleta y contrastes
└── README.md             # Guía rápida en la raíz del repositorio
```

### Cómo funciona por dentro

1. **Barra de estado (`lib/statusline.js`)**: `agy` ejecuta el comando configurado en `statusLine` dentro de `~/.gemini/antigravity-cli/settings.json` y le envía por `stdin` el estado actual de la sesión. El script compone las líneas ajustadas al ancho del terminal y las imprime en `stdout`.
2. **Caché ligera**: la rama de Git y la unidad HCD (`mem hcd show --json`) se cachean durante 10 segundos por directorio de trabajo para evitar latencia en cada refresco.
3. **Flujo del turno (`lib/flow.js`)**: `install` registra un grupo independiente llamado `agy-gomemory-flow` en `~/.gemini/config/hooks.json` para los eventos `PreInvocation`, `PreToolUse`, `PostToolUse` y `Stop`. El hook registra cada evento en un JSON temporal y **no imprime nada ni modifica permisos**; otros grupos de hooks existentes no se tocan.
4. **Escritura atómica y restauración (`lib/settings.js`)**: antes de modificar `settings.json`, valida que sea JSON correcto, crea `settings.backup.json` la primera vez y guarda el estado previo en `state.json`.

## Instalación y uso

### Desde GitHub en un comando (sin clonar)

Con `curl` (no requiere `git` ni `npm`):

```bash
# Instalar en Antigravity CLI (reinicia agy después)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash

# Previsualizar o pasar opciones (desde cualquier carpeta)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- preview --style powerline
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --style powerline
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --stack
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- uninstall
```

O con `npx`:

```bash
# Previsualizar cómo se ve sin modificar archivos
npx -y github:Sayoner-000/agy-gomemory preview

# Instalar en Antigravity CLI (reinicia agy después)
npx -y github:Sayoner-000/agy-gomemory install
```

### Comandos y opciones principales

| Comando | Descripción |
|---|---|
| `agy-gomemory preview [--width N]` | Dibuja la barra con datos de ejemplo sin instalar nada. |
| `agy-gomemory install` | Instala la barra de estado y el hook de flujo. |
| `agy-gomemory status` | Comprueba si está instalado y si la configuración sigue aplicada. |
| `agy-gomemory uninstall` | Revierte solo las claves y hooks que modificó `agy-gomemory`. |
| `agy-gomemory uninstall --full` | Restaura `settings.json` íntegro desde la copia de seguridad original. |
| `agy-gomemory uninstall --force` | Revierte incluso si el usuario modificó esas claves manualmente después. |

Opciones útiles de `install`:

- `--scheme "<nombre>"`: ajusta `colorScheme` en `settings.json` (por defecto `"tokyo night"`).
- `--no-scheme`: instala sin modificar `colorScheme`.
- `--layout <columns|stack>`: organiza la zona inferior en 2 columnas (defecto en terminales anchos) o apilada (`stack`).
- `--style <surface|powerline|clean>`: acabado visual — `surface` (defecto, chips 24-bit sin Nerd Font), `powerline` (cápsulas redondeadas ` `, requiere Nerd Font) o `clean` (sin fondos).
- `--stack`: mantiene la barra por defecto de `agy` junto con la de `agy-gomemory`.
- `--steps <0-8>`: cantidad de pasos recientes visibles en el flujo del turno (por defecto `3`).
- `--no-flow` / `--flow`: desactiva o activa el seguimiento del flujo del turno (y su hook).
- `--no-panel` / `--panel`: oculta o muestra el panel de cuota por grupo de modelos.
- `--no-mcp` / `--mcp`: oculta o muestra los servidores MCP conectados.
- `--dry-run`: muestra los cambios que haría sin escribir archivos.

## Variables de entorno

| Variable | Efecto |
|---|---|
| `AGY_HOME` | Cambia el directorio base de `agy` (por defecto `~/.gemini/antigravity-cli`). |
| `AGY_CONFIG_HOME` | Cambia el directorio de `hooks.json` (por defecto `~/.gemini/config`). |
| `AGY_GOMEMORY_NO_MEM=1` | Desactiva la consulta de la unidad HCD a `mem`. |
| `AGY_GOMEMORY_LAYOUT=columns\|stack` | Fuerza el diseño en 2 columnas o apilado. |
| `AGY_GOMEMORY_STYLE=surface\|powerline\|clean` | Fuerza el estilo visual sin modificar `config.json`. |
| `AGY_GOMEMORY_PANEL=0\|1` | Fuerza ocultar o mostrar el panel de cuota. |
| `AGY_GOMEMORY_MCP=0\|1` | Fuerza ocultar o mostrar los servidores MCP conectados. |
| `AGY_GOMEMORY_FLOW=0` | Desactiva la visualización del flujo del turno. |
| `NO_COLOR=1` | Desactiva los colores ANSI en la salida. |

## Pruebas

```bash
npm test
```

Ejecuta la suite nativa de Node (`node --test test/`) que cubre renderizado, límites de ancho, tolerancia a JSON vacío o inválido, instalación, rollback seguro y captura de eventos de flujo.
