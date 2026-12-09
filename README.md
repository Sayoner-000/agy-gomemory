# agy-gomemory

Barra de estado para **Antigravity CLI (`agy`)** con el estilo de pi-gomemory
(paleta `gomemory`, `⟦mem⟧`, barra de contexto, tokens, coste, cuota, unidad
HCD activa, modelo y rama), con instalación en un comando y rollback.

```
⟦mem⟧ [██░░░░░░░░░░] 18% (188.7k/1.05M) │ ↑184.2k ↓12.4k · caché 94% │ ~$0.123      Gemini 4 Neon (Medium) (main*)
─────────────────────────────────────────────────────────────────────┬──────────────────────────────────────────────
◆ HCD-098 · fix · implement  ━━━━──────  2/5 · 40 %                  │  ▶ Gemini      5h  ██████░░ 80.4% · 4h 25m
● Repetir las pruebas  npm test  2.3s                                │                sem ████████ 95.2% · 6d 23h
  ├─ ✓ Corregir el ancho del panel  lib/statusline.js  650ms         │  · Claude/GPT  5h  ████████  100% · libre
  ├─ ✗ Ejecutar las pruebas  npm test  4.1s                          │                sem ████████  100% · libre
  ├─ ✓ grep_search  "renderPanel"  820ms                             ├──────────────────────────────────────────────
  └─ 5 pasos · 14.2s · 1 fallo · 1 anterior                          │  mcp   ● gomemory (33) · ● codegraph (1)
↳ 1 subagente (research) · 1 en cola                                 │  modo  plan · sandbox · 2 art.
```

Línea principal arriba y debajo un cuadro inferior en dos columnas limpias:
**actividad a la izquierda** (unidad HCD, flujo del turno, alerta de aprobación,
subagentes y cola) y **telemetría a la derecha** (cuota por grupo con aviso de
ritmo, servidores MCP conectados y modo/sandbox/artefactos). En terminales
estrechos o con `--layout stack` se apila automáticamente.
El lenguaje visual es común con pi-gomemory: ver [DESIGN.md](DESIGN.md).

Sin dependencias: solo Node ≥ 18. No usa ni lee credenciales de agy; agy
ejecuta el script y le pasa por stdin el JSON de su barra de estado.

## Instalación en un comando (desde GitHub)

### Opción 1 · Script instalador (`curl`, sin clonar ni usar `npm`)

```bash
# Instalar (reinicia agy después)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash

# Pasar opciones al instalador (por ejemplo --style, --stack o --scheme)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --style surface
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --style powerline
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --style clean
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --stack
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --scheme "tokyo night" --steps 5

# Previsualizar, comprobar o desinstalar (desde cualquier carpeta)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- preview --style powerline
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- status
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- uninstall
```

### Opción 2 · Con `npx` directo desde GitHub

```bash
# Ver cómo queda, sin instalar nada
npx -y github:Sayoner-000/agy-gomemory preview

# Instalar (reinicia agy después; aplica el tema "tokyo night" por defecto)
npx -y github:Sayoner-000/agy-gomemory install
npx -y github:Sayoner-000/agy-gomemory install --stack                 # debajo de la barra de agy
npx -y github:Sayoner-000/agy-gomemory install --scheme "dark"         # otro esquema de color de agy
npx -y github:Sayoner-000/agy-gomemory install --no-scheme             # no cambia tu colorScheme
npx -y github:Sayoner-000/agy-gomemory install --layout stack          # apilado en vez de 2 columnas
npx -y github:Sayoner-000/agy-gomemory install --style surface         # chips con fondo sin Nerd Font (defecto)
npx -y github:Sayoner-000/agy-gomemory install --style powerline       # cápsulas redondeadas (requiere Nerd Font)
npx -y github:Sayoner-000/agy-gomemory install --style clean           # minimalista sin fondos de color
npx -y github:Sayoner-000/agy-gomemory install --steps 5               # pasos recientes visibles (0–8)
npx -y github:Sayoner-000/agy-gomemory install --no-flow               # sin flujo (retira el hook)
npx -y github:Sayoner-000/agy-gomemory install --no-panel              # sin panel de cuota
npx -y github:Sayoner-000/agy-gomemory install --no-mcp                # sin servidores MCP conectados
npx -y github:Sayoner-000/agy-gomemory install --dry-run               # solo enseña los cambios

# Comprobar
npx -y github:Sayoner-000/agy-gomemory status

# Rollback
npx -y github:Sayoner-000/agy-gomemory uninstall          # deshace solo lo que tocó
npx -y github:Sayoner-000/agy-gomemory uninstall --full   # restaura settings.json íntegro
```

Si prefieres el comando suelto: `npm install -g github:Sayoner-000/agy-gomemory` y
después `agy-gomemory install`.

Tanto `install.sh` como `npx` pueden ejecutarse desde cualquier carpeta y olvidarse: `install` copia el script a
`~/.gemini/antigravity-cli/agy-gomemory/`, así que la barra no depende de la
caché de npm ni de este repositorio. Ver también [docs/README.md](docs/README.md).

## Estilos visuales (`--style`)

| Estilo | Aspecto | Requisito |
|---|---|---|
| `surface` *(defecto)* | Chips con fondo ANSI 24-bit y barras finas `━─` con marcador de ritmo `┃` | Ninguno (sin Nerd Font) |
| `powerline` | Mismos colores `gomemory` con cápsulas redondeadas ` ` | Nerd Font activa en tu terminal |
| `clean` | Solo texto coloreado, sin fondos | Ninguno |

Cómo cambiar de estilo desde cualquier directorio:

```bash
# Con curl (sin clonar ni usar npm)
curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --style powerline

# Con npx
npx -y github:Sayoner-000/agy-gomemory install --style powerline

# Si instalaste el comando global (`npm install -g github:Sayoner-000/agy-gomemory`)
agy-gomemory install --style powerline

# Temporalmente para una sesión, sin cambiar config.json
AGY_GOMEMORY_STYLE=powerline agy
```

Para previsualizar un estilo antes de aplicarlo:

```bash
npx -y github:Sayoner-000/agy-gomemory preview --style powerline
```

## Qué hace `install`

1. Lee `~/.gemini/antigravity-cli/settings.json`. Si no es JSON válido, se
   detiene sin tocarlo.
2. La primera vez guarda una copia íntegra en `agy-gomemory/settings.backup.json`
   y el valor original de cada clave que va a cambiar en `agy-gomemory/state.json`.
3. Copia `statusline.js` y un `config.json` con las rutas de `node`, `mem` y `git`.
4. Fija `statusLine` y `colorScheme` (`"tokyo night"` por defecto, personalizable con
   `--scheme` u omitible con `--no-scheme`) con escritura atómica. El resto de claves no cambia.
5. Con flujo (por defecto) añade a `~/.gemini/config/hooks.json` un grupo
   propio, `agy-gomemory-flow`, para PreInvocation, PreToolUse, PostToolUse y
   Stop. Los demás grupos (como `gomemory-lifecycle`) no se tocan. El hook solo
   anota el evento en un JSON temporal y **no imprime nada**: no aprueba ni
   bloquea herramientas, así que tus permisos siguen igual.

Reinstalar es idempotente y conserva los valores originales de la primera vez.

## Qué hace `uninstall`

- Restaura cada clave a su valor original **solo si sigue como la dejó
  agy-gomemory**; si la cambiaste después, la respeta (salvo `--force`).
- `--full` vuelve a poner el `settings.json` de antes de instalar, byte a byte.
- Retira el grupo `agy-gomemory-flow` de `hooks.json` (con la misma regla: si
  lo cambiaste, se respeta salvo `--force`).
- Borra `~/.gemini/antigravity-cli/agy-gomemory/` y la caché temporal.

## Detalles

- La rama y la unidad HCD (`mem hcd show --json`) se cachean 10 s por
  directorio para no frenar el refresco. `AGY_GOMEMORY_NO_MEM=1` desactiva la
  consulta a `mem`.
- Si el terminal es estrecho, la barra va quitando detalles (tokens, coste,
  rama, modelo) antes de cortar.
- `NO_COLOR=1` quita los colores. `AGY_HOME` cambia el directorio de agy
  (útil para pruebas).
- La paleta solo se aplica a esta barra: agy no admite temas con colores
  propios, solo sus esquemas incluidos (`/theme`).

## Desarrollo

```bash
npm test   # node --test, sin dependencias
```
