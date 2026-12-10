# Lenguaje visual de terminal · gomemory

Sistema común para las superficies de terminal de gomemory: las extensiones de Pi (`pi-gomemory/extensions/*.ts`) y la barra de Antigravity CLI (este paquete). Parte de lo que usa `pi-gomemory` (tema `gomemory`, panel `/tasks`, pie `gomemory-status`) y corrige contraste donde no llega al umbral.

El modo visual es Operate: la persona está trabajando y mira de reojo, así que cada línea tiene que leerse en menos de un segundo sin aprender convenciones nuevas.

## Color por roles

Fondo de referencia: `abismo #061328` (panel `#0c1f3d`). Contraste medido en ambos.

| Rol | Hex | abismo / panel | Uso |
|---|---|---|---|
| `accent` (brillo) | `#22e3f7` | 11.8 / 10.5 | Marca `mem`, lo que está en curso, barras sanas |
| `cian` | `#06c1ee` | 8.7 / 7.7 | Datos secundarios con valor (cuota en la línea principal) |
| `text` | `#e5f4ff` | 16.5 / 14.6 | Nombre del grupo activo, texto que se lee |
| `muted` | `#91a9c5` | 7.7 / 6.8 | Todo texto informativo secundario: modelo, rama, contadores, pasos hechos |
| `lila` | `#9d8cf0` | 6.6 / 5.8 | Identidad HCD (unidad y paso). Tinte de `violeta` apto para texto |
| `warning` | `#f4c66b` | 11.6 / 10.3 | Coste, cuota < 50 %, contexto ≥ 50 %, caducado |
| `error` | `#ff777f` | 7.2 / 6.4 | Fallo, cuota < 20 %, contexto ≥ 80 % |
| `dim` | `#53647e` | 3.1 / 2.7 | Solo decoración: separadores `│ ·`, líneas finas `─ ┬ ├`, ramas `├─ └─`, celdas vacías `░ ─` |
| `violeta` | `#6b56d4` | 3.5 / 3.1 | Solo glifos (`◆`), nunca texto |
| `panel` (fondo) | `#0c1f3d` | n/a | Superficie de chips informativos (modelo, MCP conectados, `sandbox`, `auto`) |
| `lilaBg` (fondo) | `#231d47` | n/a | Superficie de chips HCD y modo `plan` (contraste 5.7:1 con `lila`) |
| `warnBg` (fondo) | `#332712` | n/a | Superficie de alerta `⚠ esperando aprobación` y `accept-edits` (9.6:1 con `warning`) |
| `errBg` (fondo) | `#38161d` | n/a | Superficie de `✗ error del agente` (6.2:1 con `error`) |

Reglas:

- Texto que la persona necesita leer: ≥ 4.5:1. `dim` y `violeta` no cumplen, así que no llevan palabras ni números.
- El color nunca es el único portador del estado; cada estado tiene glifo propio.
- Umbrales iguales en todas partes: restante < 20 % error, < 50 % warning; usado ≥ 80 % error, ≥ 50 % warning.

## Glifos de estado

Un glifo por estado, idénticos en Pi y `agy` (Pi los fijó en HCD-057/060/068):

| Estado | Glifo | Rol |
|---|---|---|
| En curso | `●` (Pi alterna `●/○`; `agy` no anima, solo refresca) | `accent` |
| Hecho | `✓` (paso) · `●` (tarea verificada) | `muted` en pasos, `accent` en tareas |
| Fallo | `✗` | `error` |
| Pendiente | `○` | `muted` |
| Caducado | `↻` | `warning` |
| Grupo activo | `▶` | `accent` |
| Grupo inactivo | `·` | `dim` |
| Unidad HCD | `◆` | `violeta` |

## Estructura

- Separadores: `│` entre bloques de una línea; `·` entre datos de un mismo bloque. Ambos en `dim`, con un espacio a cada lado.
- Árbol: `├─` para hijos, `└─` para el pie que resume y cierra el grupo. Sangría de dos espacios bajo la cabecera.
- Estilos visuales:
  - `surface` (por defecto): chips con fondo ANSI 24-bit y barras finas `━─` con marcador de ritmo `┃`. Funciona en cualquier terminal moderna sin instalar Nerd Font.
  - `capsule`: chips con bordes suaves y separación compacta entre bloques.
  - `powerline`: mismos colores y chips con remates redondeados Nerd Font (` `).
  - `clean`: solo texto coloreado sin fondos (equivalente al fallback de `NO_COLOR`).
- Barras: `━─` con marcador de ritmo `┃` en color (`█░` en `clean`/`NO_COLOR`); `━─` para progreso discreto (tareas hechas / total). Dos espacios entre barra y números.
- Números: compactos (`188.7k`, `1.05M`), porcentajes alineados a la derecha en columnas (`  100%`, ` 80.4%`), duraciones `340ms`, `1.2s`, `4h 25m`, `6d 23h`.
- Recorte: se quitan bloques de menos a más importante antes de cortar; si hay que cortar, se agrega `…` al final para que nada exceda el ancho.

## Voz

Español, en minúscula, sustantivos y verbos de la herramienta: `5 pasos`, `en curso`, `libre`, `sem`. Sin "click to...", "calls" ni "lines output". El nombre de la herramienta (`read_file`) se conserva tal cual porque coincide con lo que aparece en los registros.

## Orden vertical (`agy`)

1. Línea principal: `mem` · contexto · tokens (y acierto de caché) · coste ... HCD · modelo (rama*)
2. Línea fina de separación (`─`, con `┬` alineada a la columna en `columns`)
3. Cuadro inferior:
   - En terminales anchos (`columns`): izquierda con unidad HCD, flujo del turno y actividad viva del agente (alerta de aprobación `⚠`, subagentes `↳`, tareas y cola); derecha con cuota por grupo (`▶` el del modelo activo, `↓` si consume por encima del ritmo) y, tras `├────`, servidores MCP conectados (`● nombre (tools)` · `○` desconectado) y metadatos de sesión (`modo`: `plan`/`accept-edits`/`auto`, `sandbox`, `vim`, artefactos).
   - En terminales estrechos o `stack`: actividad arriba, línea fina `─`, cuota, MCPs y modo abajo.

Lo que cambia con más frecuencia (el flujo y la actividad del agente) queda a la izquierda junto a la línea principal; la telemetría estable (cuota, MCPs y modo) se agrupa a la derecha o al fondo.

## Ventana de preguntas (`internal/adapters/primary/tui/window.go`)

Misma disposición que las ventanas de pi-gomemory, para que la persona no tenga que aprender otra:

```text
╭─ ◆ Pregunta ────────────────────────────────────────── 2/2 ─╮
│                                                             │
│ ¿Cómo debe ser la verificación?                             │
│                                                             │
│ ▸ 1. (Recomendada) Solo observar y reportar                 │
│   2. Ejecutar los tests automáticos existentes del repo     │
│   3. Escribir respuesta…                                    │
├─────────────────────────────────────────────────────────────┤
│ ↑↓ elegir · 1-3 rápido · Enter confirmar · Esc cerrar       │
╰─────────────────────────────────────────────────────────────╯
```

- Posición: centrada en ambos ejes, encima de la interfaz de `agy`. No usa pantalla alterna; al cerrar borra sus filas y `agy` repinta.
- Ancho: 84 % del terminal, entre 32 y 86 columnas. Los textos largos se parten en varias líneas y ninguna línea pasa del ancho de la caja.
- Color: bordes y separadores en `dim`, `◆` y la opción seleccionada (`▸`, número y texto en negrita) en `accent`, pregunta en `text` negrita, paso (`2/2`) y detalles en `muted`, números sin seleccionar en `dim`.
- Teclas: `↑↓`, `Tab`, `j`/`k` para moverse, `1`..`6` para elegir directamente, `Enter` para confirmar y `Esc` o `Ctrl+C` para cerrar sin teclear nada en `agy`.
- El atajo manual (`Ctrl+O`) usa la misma ventana con las acciones rápidas de HCD-001: `Aplicar`, `Saltar`, `Cancelar`, `Socrática` y `HCD`.
