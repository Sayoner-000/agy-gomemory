# Lenguaje visual de terminal · gomemory

Sistema común para las superficies de terminal de gomemory: las extensiones de
Pi (`pi-gomemory/extensions/*.ts`) y la barra de Antigravity CLI (este paquete).
Se extrae de lo que ya usa pi-gomemory (tema `gomemory`, panel `/tasks`, pie
`gomemory-status`) y lo corrige donde no alcanza el contraste.

Modo: **Operate**. La persona está trabajando y mira de reojo; cada línea debe
poder leerse en menos de un segundo, sin aprender nada nuevo.

## Color: roles, no colores

Fondo de referencia: `abismo #061328` (panel `#0c1f3d`). Contraste medido en ambos.

| Rol | Hex | abismo / panel | Uso |
|---|---|---|---|
| `accent` (brillo) | `#22e3f7` | 11.8 / 10.5 | Marca `⟦mem⟧`, lo que está en curso, barras sanas |
| `cian` | `#06c1ee` | 8.7 / 7.7 | Datos secundarios con valor (cuota en la línea principal) |
| `text` | `#e5f4ff` | 16.5 / 14.6 | Nombre del grupo activo, texto que se lee |
| `muted` | `#91a9c5` | 7.7 / 6.8 | **Todo texto informativo secundario**: modelo, rama, contadores, pasos hechos |
| `lila` | `#9d8cf0` | 6.6 / 5.8 | Identidad HCD (unidad y paso). Tinte de `violeta` apto para texto |
| `warning` | `#f4c66b` | 11.6 / 10.3 | Coste, cuota < 50 %, contexto ≥ 50 %, caducado |
| `error` | `#ff777f` | 7.2 / 6.4 | Fallo, cuota < 20 %, contexto ≥ 80 % |
| `dim` | `#53647e` | 3.1 / 2.7 | **Solo decoración**: separadores `│ ·`, ramas `├─ └─`, celdas vacías `░ ─` |
| `violeta` | `#6b56d4` | 3.5 / 3.1 | **Solo glifos** (`◆`), nunca texto |

Reglas:
- Texto que la persona necesita leer: ≥ 4.5:1. `dim` y `violeta` no cumplen; no
  llevan palabras ni números.
- El color nunca es el único portador del estado: cada estado tiene glifo propio.
- Umbrales iguales en todas partes: restante < 20 % error, < 50 % warning;
  usado ≥ 80 % error, ≥ 50 % warning.

## Glifos de estado

Un glifo por estado, idénticos en Pi y agy (Pi los fijó en HCD-057/060/068):

| Estado | Glifo | Rol |
|---|---|---|
| En curso | `●` (Pi alterna `●/○`; agy no anima, solo refresca) | `accent` |
| Hecho | `✓` (paso) · `●` (tarea verificada) | `muted` en pasos, `accent` en tareas |
| Fallo | `✗` | `error` |
| Pendiente | `○` | `muted` |
| Caducado | `↻` | `warning` |
| Grupo activo | `▶` | `accent` |
| Grupo inactivo | `·` | `dim` |
| Unidad HCD | `◆` | `violeta` |

## Estructura

- **Separadores:** `│` entre bloques de una línea; `·` entre datos de un mismo
  bloque. Ambos en `dim`, con un espacio a cada lado.
- **Árbol:** `├─` para hijos, `└─` para el pie que resume y cierra el grupo.
  Sangría de dos espacios bajo la cabecera.
- **Barras:** `█░` para medidas continuas (contexto, cuota); `━─` para progreso
  discreto (tareas hechas / total). Dos espacios entre barra y números.
- **Números:** compactos (`188.7k`, `1.05M`), porcentajes alineados a la derecha
  en columnas (`  100%`, ` 80.4%`), duraciones `340ms`, `1.2s`, `4h 25m`, `6d 23h`.
- **Recorte:** se quitan bloques de menos a más importante antes de cortar; si
  hay que cortar, `…` al final. Nada se sale del ancho.

## Voz

Español, en minúscula, sustantivos y verbos de la herramienta: `5 pasos`,
`en curso`, `libre`, `sem`. Sin «click to…», «calls» ni «lines output»: una
superficie, un idioma. El nombre de la herramienta (`read_file`) se conserva tal
cual porque es lo que verá en los registros.

## Orden vertical (agy)

1. Línea principal: `⟦mem⟧` · contexto · tokens · coste ………… HCD · modelo (rama)
2. Unidad HCD (si hay): `◆ HCD-098 · fix · implement  ━━━━──────  2/5 · 40 %`
3. Flujo del turno: paso en curso arriba, recientes debajo con `├─`, pie `└─`
4. Cuota por grupo de modelos (`▶` el del modelo activo)

Lo que cambia más (el flujo) queda junto a la línea principal; lo que cambia
poco (cuota) queda al fondo.
