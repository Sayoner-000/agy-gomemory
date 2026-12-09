#!/usr/bin/env node
// agy-gomemory · barra de estado de Antigravity CLI (agy) con el estilo de pi-gomemory.
//
// agy ejecuta este script en cada refresco y le pasa por stdin un JSON con el
// modelo, la ventana de contexto, la cuota, el espacio de trabajo, etc. La
// primera línea de stdout es la barra. El script es autónomo (solo módulos de
// Node) porque el instalador lo copia fuera del paquete.
//
// Nunca falla: ante cualquier error imprime una barra mínima y sale con 0.
'use strict';

const fs = require('fs');
const path = require('path');
const os = require('os');
const cp = require('child_process');
const crypto = require('crypto');

let flowMod = null;
try {
  flowMod = require('./flow.js');
} catch {
  // instalación sin flujo
}

// Paleta del tema «gomemory» de pi (~/.pi/agent/themes/gomemory.json); roles y
// contraste en DESIGN.md. `dim` y `violeta` no llegan a 4.5:1: solo decoración.
// Superficies (`abismo`, `panel`, `*Bg`) se usan como fondo ANSI 24-bit en chips.
const PALETTE = {
  abismo: '#061328', // tinta oscura sobre acento / fondo base
  panel: '#0c1f3d', // superficie de chip informativo
  panelHi: '#132b52', // superficie elevada
  lilaBg: '#231d47', // superficie HCD / modo plan
  warnBg: '#332712', // superficie advertencia / aprobación
  errBg: '#38161d', // superficie error
  lila: '#9d8cf0', // tinte de violeta apto para texto (6.6:1)
  accent: '#22e3f7', // brillo
  cian: '#06c1ee',
  azur: '#2c8ff0',
  violeta: '#6b56d4',
  text: '#e5f4ff',
  muted: '#91a9c5',
  dim: '#53647e',
  warning: '#f4c66b',
  error: '#ff777f',
};

const CACHE_TTL_MS = 10_000;

function hexToRgb(hex) {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function makePainter(enabled, style = 'surface') {
  const fgCode = (role) => {
    const [r, g, b] = hexToRgb(PALETTE[role] || PALETTE.text);
    return `38;2;${r};${g};${b}`;
  };
  const bgCode = (role) => {
    const [r, g, b] = hexToRgb(PALETTE[role] || PALETTE.panel);
    return `48;2;${r};${g};${b}`;
  };

  function paint(role, text, bold) {
    if (!enabled || !text) return text;
    return `\x1b[${bold ? '1;' : ''}${fgCode(role)}m${text}\x1b[0m`;
  }

  /**
   * Chip con superficie de fondo 24-bit (sin Nerd Font en `surface`, con
   * remates redondeados   en `powerline`, o texto plano en `clean`/NO_COLOR).
   */
  paint.chip = function chip(bgRole, fgRole, text, bold = false) {
    if (!text) return '';
    if (!enabled || style === 'clean') return paint(fgRole, text, bold);
    const body = `\x1b[${bold ? '1;' : ''}${fgCode(fgRole)};${bgCode(bgRole)}m`;
    if (style === 'powerline') {
      const cap = `\x1b[${fgCode(bgRole)}m`;
      return `${cap}\uE0B6${body}${text}\x1b[0m${cap}\uE0B4\x1b[0m`;
    }
    return `${body} ${text} \x1b[0m`;
  };

  /**
   * Chip compuesto con contenido ya coloreado internamente (restaura el fondo
   * tras cada reset interno para que la superficie no se rompa).
   */
  paint.box = function box(bgRole, content) {
    if (!content) return '';
    if (!enabled || style === 'clean') return content;
    const bgSeq = `\x1b[${bgCode(bgRole)}m`;
    const inner = content.replace(/\x1b\[0m/g, `\x1b[0m${bgSeq}`);
    if (style === 'powerline') {
      const cap = `\x1b[${fgCode(bgRole)}m`;
      return `${cap}\uE0B6${bgSeq}${inner}\x1b[0m${cap}\uE0B4\x1b[0m`;
    }
    return `${bgSeq} ${inner} \x1b[0m`;
  };

  paint.enabled = enabled;
  paint.style = style;
  return paint;
}

/** Barra continua fina (━/─ en color, █/░ en plano) con marcador de ritmo ┃ opcional. */
function renderBar(paint, pct, barLen, role, paceFrac) {
  if (!barLen) return '';
  const filled = Math.min(barLen, Math.max(0, Math.round((pct / 100) * barLen)));
  if (!paint.enabled || paint.style === 'clean') {
    return paint(role, `${'█'.repeat(filled)}${'░'.repeat(barLen - filled)}`);
  }
  const paceIdx = paceFrac !== undefined && paceFrac > 0 && paceFrac < 1 && barLen >= 6
    ? Math.min(barLen - 1, Math.max(0, Math.round(paceFrac * barLen)))
    : -1;
  let out = '';
  for (let i = 0; i < barLen; i++) {
    if (i === paceIdx) {
      out += paint(filled < paceIdx ? 'warning' : 'text', '┃');
    } else if (i < filled) {
      out += paint(role, '━');
    } else {
      out += paint('dim', '─');
    }
  }
  return out;
}

const ANSI_RE = /\x1b\[[0-9;]*m/g;
const IS_ANSI = /^\x1b\[[0-9;]*m$/;
const visibleWidth = (s) => [...s.replace(ANSI_RE, '')].length;

function truncate(s, width) {
  if (visibleWidth(s) <= width) return s;
  let out = '';
  let w = 0;
  const parts = s.split(/(\x1b\[[0-9;]*m)/);
  for (const part of parts) {
    if (IS_ANSI.test(part)) { out += part; continue; }
    for (const ch of part) {
      if (w >= width - 1) return out + '…\x1b[0m';
      out += ch;
      w++;
    }
  }
  return out;
}

function padRight(s, width) {
  const t = truncate(s, width);
  const pad = Math.max(0, width - visibleWidth(t));
  return pad ? t + ' '.repeat(pad) : t;
}

function fmt(n) {
  if (!Number.isFinite(n) || n < 0) return '0';
  if (n < 1000) return `${Math.round(n)}`;
  if (n < 1_000_000) return `${(n / 1000).toFixed(1)}k`;
  return `${(n / 1_000_000).toFixed(2)}M`;
}

const num = (v) => (typeof v === 'number' && Number.isFinite(v) ? v : undefined);

/** Coste de la sesión: agy lo expone con formas distintas según la versión. */
function extractCost(data) {
  const c = data.cost;
  if (num(c) !== undefined) return c;
  if (c && typeof c === 'object') {
    return num(c.total_usd) ?? num(c.total_cost_usd) ?? num(c.estimated_cost_usd) ?? num(c.total) ?? num(c.usd);
  }
  return num(data.estimated_cost_usd);
}

/** Porcentaje de acierto de caché de prompt de la última petición (0–100). */
function extractCacheHit(data) {
  const u = data.context_window?.current_usage;
  if (!u || typeof u !== 'object') return undefined;
  const read = num(u.cache_read_input_tokens) || 0;
  if (read <= 0) return undefined;
  const input = num(u.input_tokens) || 0;
  const create = num(u.cache_creation_input_tokens) || 0;
  const total = read + input + create;
  return total > 0 ? Math.round((read / total) * 100) : undefined;
}

/** Grupo de cuota del modelo activo: «gemini» o «3p» (Claude y GPT). */
function activeFamily(data) {
  const id = String(data.model?.id || data.model?.display_name || '').toLowerCase();
  return id.includes('gemini') || id.includes('orchestrator') ? 'gemini' : '3p';
}

const isBucketActive = (b) => Boolean(b && typeof b === 'object' && b.disabled !== true);

/** Cubo de cuota de 5 h que corresponde al modelo activo (gemini-* o 3p-*). */
function pickQuota(data) {
  const q = data.quota;
  if (!q || typeof q !== 'object') return undefined;
  const bucket = q[`${activeFamily(data)}-5h`];
  if (!isBucketActive(bucket)) return undefined;
  const frac = num(bucket?.remaining_fraction);
  return frac === undefined ? undefined : { label: '5h', pct: Math.round(frac * 100) };
}

/** Verdadero cuando el consumo va >15 % por encima del ritmo sostenible de la ventana. */
function isBurningFast(bucket, windowSecs) {
  const frac = num(bucket?.remaining_fraction);
  const reset = resetSeconds(bucket);
  if (frac === undefined || reset === undefined || reset <= 0 || reset >= windowSecs || frac >= 1) return false;
  const expectedRemaining = reset / windowSecs;
  return frac < expectedRemaining - 0.15;
}

const QUOTA_GROUPS = [
  { key: 'gemini', label: 'Gemini' },
  { key: '3p', label: 'Claude/GPT' },
];

/** "4h 25m", "6d 23h", "12m" a partir de segundos. */
function fmtReset(seconds) {
  const s = num(seconds);
  if (s === undefined || s <= 0) return '';
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${Math.max(1, m)}m`;
}

function resetSeconds(bucket) {
  const s = num(bucket?.reset_in_seconds);
  if (s !== undefined) return s;
  const t = Date.parse(bucket?.reset_time || '');
  return Number.isFinite(t) ? (t - Date.now()) / 1000 : undefined;
}

/**
 * Panel de cuota por grupo de modelos, como `/usage` de agy: una línea por
 * grupo con lo que queda de la ventana de 5 h y de la semanal.
 */
// agy deja margen a los lados de la barra: se reservan columnas para no cortar.
const SIDE_MARGIN = 4;
const usableWidth = (data, opts) => Math.max(20, (opts.width ?? num(data.terminal_width) ?? 80) - SIDE_MARGIN);

function renderPanel(data, opts = {}) {
  const q = data.quota;
  if (!q || typeof q !== 'object') return [];
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const width = usableWidth(data, opts);
  const active = activeFamily(data);

  const groups = QUOTA_GROUPS.filter((g) => isBucketActive(q[`${g.key}-5h`]) || isBucketActive(q[`${g.key}-weekly`]));
  const labelW = Math.max(...groups.map((g) => g.label.length), 0);

  const cell = (name, bucket, barLen, withReset, windowSecs) => {
    if (!isBucketActive(bucket)) return paint('muted', `${name} —`);
    const frac = num(bucket?.remaining_fraction);
    if (frac === undefined) return paint('muted', `${name} —`);
    const pct = Math.min(100, Math.max(0, frac * 100));
    const fast = isBurningFast(bucket, windowSecs);
    const resetSec = resetSeconds(bucket);
    const paceFrac = resetSec !== undefined && resetSec > 0 && resetSec < windowSecs && pct < 100
      ? resetSec / windowSecs
      : undefined;
    const role = pct < 20 ? 'error' : pct < 50 ? 'warning' : 'accent';
    const bar = barLen ? renderBar(paint, pct, barLen, role, paceFrac) + ' ' : '';
    const reset = withReset ? fmtReset(resetSec) : '';
    const paceMark = withReset && fast ? paint('warning', ' ↓') : '';
    const resetText = withReset ? paint('muted', (reset ? ` · ${reset}` : pct >= 100 ? ' · libre' : '').padEnd(9)) + paceMark : '';
    const pctText = `${pct.toFixed(pct >= 100 ? 0 : 1)}%`.padStart(5);
    return `${paint('muted', name)} ${bar}${paint(role, pctText, true)}${resetText}`;
  };

  return groups.map((g) => {
    const isActive = g.key === active;
    const marker = isActive ? paint('accent', '▶', true) : paint('dim', '·');
    const label = isActive ? paint('text', g.label.padEnd(labelW), true) : paint('muted', g.label.padEnd(labelW));
    const sep = paint('dim', '│');
    // De más a menos detalle hasta que quepa.
    for (const [barLen, withReset] of [[16, true], [10, true], [10, false], [6, false], [0, false]]) {
      const line = `${marker} ${label}  ${cell('5h', q[`${g.key}-5h`], barLen, withReset, 18_000)}  ${sep}  ${cell('sem', q[`${g.key}-weekly`], barLen, withReset, 604_800)}`;
      const trimmed = line.replace(/\s+(\x1b\[0m)?$/, '$1');
      if (visibleWidth(trimmed) <= width) return trimmed;
    }
    return truncate(`${marker} ${label} ${cell('5h', q[`${g.key}-5h`], 0, false, 18_000)}`, width);
  });
}

/**
 * Panel de cuota compacto para columna derecha (2 líneas alineadas por grupo: 5h y sem).
 */
function renderPanelCompact(data, opts = {}) {
  const q = data.quota;
  if (!q || typeof q !== 'object') return [];
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const width = opts.width ?? 42;
  const active = activeFamily(data);

  const groups = QUOTA_GROUPS.filter((g) => isBucketActive(q[`${g.key}-5h`]) || isBucketActive(q[`${g.key}-weekly`]));
  if (!groups.length) return [];
  const labelW = Math.max(...groups.map((g) => g.label.length), 0);
  const indent = ' '.repeat(2 + labelW + 2);

  const cell = (name, bucket, barLen, withReset, windowSecs) => {
    const tag = name.padEnd(3);
    if (!isBucketActive(bucket)) return paint('muted', `${tag} —`);
    const frac = num(bucket?.remaining_fraction);
    if (frac === undefined) return paint('muted', `${tag} —`);
    const pct = Math.min(100, Math.max(0, frac * 100));
    const fast = isBurningFast(bucket, windowSecs);
    const resetSec = resetSeconds(bucket);
    const paceFrac = resetSec !== undefined && resetSec > 0 && resetSec < windowSecs && pct < 100
      ? resetSec / windowSecs
      : undefined;
    const role = pct < 20 ? 'error' : pct < 50 ? 'warning' : 'accent';
    const bar = barLen ? renderBar(paint, pct, barLen, role, paceFrac) + ' ' : '';
    const reset = withReset ? fmtReset(resetSec) : '';
    const paceMark = withReset && fast ? paint('warning', ' ↓') : '';
    const resetText = withReset ? paint('muted', reset ? ` · ${reset}` : pct >= 100 ? ' · libre' : '') + paceMark : '';
    const pctText = `${pct.toFixed(pct >= 100 ? 0 : 1)}%`.padStart(5);
    return `${paint('muted', tag)} ${bar}${paint(role, pctText, true)}${resetText}`;
  };

  const fitRow = (prefix, name, bucket, windowSecs) => {
    for (const [barLen, withReset] of [[8, true], [6, true], [8, false], [4, false], [0, false]]) {
      const line = `${prefix}${cell(name, bucket, barLen, withReset, windowSecs)}`;
      if (visibleWidth(line) <= width) return line;
    }
    return truncate(`${prefix}${cell(name, bucket, 0, false, windowSecs)}`, width);
  };

  const lines = [];
  for (const g of groups) {
    const isActive = g.key === active;
    const marker = isActive ? paint('accent', '▶', true) : paint('dim', '·');
    const label = isActive ? paint('text', g.label.padEnd(labelW), true) : paint('muted', g.label.padEnd(labelW));
    const head = `${marker} ${label}  `;
    const has5h = isBucketActive(q[`${g.key}-5h`]);
    const hasW = isBucketActive(q[`${g.key}-weekly`]);
    if (has5h) lines.push(fitRow(head, '5h', q[`${g.key}-5h`], 18_000));
    if (hasW) lines.push(fitRow(has5h ? indent : head, 'sem', q[`${g.key}-weekly`], 604_800));
  }
  return lines;
}

/**
 * Construye la barra. Función pura: no ejecuta nada.
 * @param {object} data  JSON que agy pasa por stdin.
 * @param {{branch?: string, hcd?: {id: string, stage?: string}}} extras
 * @param {{color?: boolean, width?: number}} opts
 */
function render(data, extras = {}, opts = {}) {
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const width = usableWidth(data, opts);

  const cw = data.context_window || {};
  const size = num(cw.context_window_size) || 0;
  const inTok = num(cw.total_input_tokens) || 0;
  const outTok = num(cw.total_output_tokens) || 0;
  let pct = num(cw.used_percentage);
  if (pct === undefined) pct = size ? (inTok / size) * 100 : 0;
  pct = Math.min(100, Math.max(0, pct));
  const used = size ? Math.round((size * pct) / 100) : inTok;

  const barLen = width > 100 ? 12 : 8;
  const filled = Math.min(barLen, Math.round((pct / 100) * barLen));
  const barRole = pct >= 80 ? 'error' : (pct >= 50 || data.exceeds_200k_tokens === true) ? 'warning' : 'accent';

  const logo = paint.enabled && paint.style !== 'clean'
    ? paint.chip('accent', 'abismo', '⟦mem⟧', true)
    : paint('accent', '⟦mem⟧', true);
  const bar = paint.enabled && paint.style !== 'clean'
    ? `${renderBar(paint, pct, barLen, barRole)} ${paint(barRole, `${Math.round(pct)}%`, true)}`
    : paint(barRole, `[${'█'.repeat(filled)}${'░'.repeat(barLen - filled)}] ${Math.round(pct)}%`, true);
  const ctxText = paint('muted', `(${fmt(used)}/${fmt(size)})`);
  const tokens = `${paint('muted', `↑${fmt(inTok)}`)} ${paint('muted', `↓${fmt(outTok)}`)}`;
  const cacheHit = extractCacheHit(data);
  const tokensWithCache = cacheHit !== undefined
    ? `${tokens} ${paint('dim', '·')} ${paint('muted', `caché ${cacheHit}%`)}`
    : tokens;
  const cost = extractCost(data);
  const estPrefix = data.cost?.estimated === true ? '~' : '';
  const costText = cost && cost > 0 ? paint('warning', `${estPrefix}$${cost.toFixed(3)}`) : paint('muted', '$0.000');

  const quota = opts.panel ? undefined : pickQuota(data); // con panel, la cuota va abajo
  const quotaText = quota
    ? paint(quota.pct < 20 ? 'error' : quota.pct < 50 ? 'warning' : 'cian', `${quota.label} ${quota.pct}%`)
    : '';

  const model = String(data.model?.display_name || data.model?.id || 'agy');
  const dirty = data.vcs?.dirty === true || extras.dirty === true;
  const branchStyled = extras.branch
    ? `${paint('muted', ` (${extras.branch}`)}${dirty ? paint('warning', '*') : ''}${paint('muted', ')')}`
    : '';
  const modelPill = paint.enabled && paint.style !== 'clean'
    ? paint.box('panel', paint('text', model) + branchStyled)
    : paint('muted', model) + branchStyled;
  const modelOnly = paint.enabled && paint.style !== 'clean'
    ? paint.chip('panel', 'text', model)
    : paint('muted', model);
  // Con línea HCD propia (hay tareas) la principal no la repite.
  const hcd = extras.hcd?.id && !opts.hcdLine
    ? (paint.enabled && paint.style !== 'clean'
      ? paint.chip('lilaBg', 'lila', `${extras.hcd.id}${extras.hcd.stage ? ` ${extras.hcd.stage}` : ''}`, true) + ' '
      : paint('lila', `${extras.hcd.id}${extras.hcd.stage ? ` ${extras.hcd.stage}` : ''}`, true) + '  ')
    : '';

  const sep = paint('dim', '│');
  // Variantes de mayor a menor detalle: se usa la primera que cabe.
  const lefts = [
    ...(cacheHit !== undefined ? [[logo, bar, ctxText, sep, tokensWithCache, sep, costText, quotaText ? `${sep} ${quotaText}` : '']] : []),
    [logo, bar, ctxText, sep, tokens, sep, costText, quotaText ? `${sep} ${quotaText}` : ''],
    [logo, bar, ctxText, sep, costText, quotaText ? `${sep} ${quotaText}` : ''],
    [logo, bar, sep, costText],
    [logo, bar],
  ].map((parts) => parts.filter(Boolean).join(' '));
  const rights = [
    hcd + modelPill,
    hcd + modelOnly,
    hcd.trim(),
    '',
  ];

  for (const right of rights) {
    for (const left of lefts) {
      const gap = width - visibleWidth(left) - visibleWidth(right);
      if (gap >= 1) return right ? left + ' '.repeat(gap) + right : left;
    }
  }
  return truncate(lefts[lefts.length - 1], width);
}

/**
 * Detecta servidores MCP conectados y configurados para Antigravity CLI.
 * Fuentes (por prioridad):
 *  1. `data.mcp_servers` / `data.mcp` si agy los incluye en el JSON de stdin.
 *  2. Directorios vivos en `<AGY_HOME>/mcp/<servidor>` (cada `.json` es una tool).
 *  3. Configuración en `<AGY_CONFIG_HOME>/mcp_config.json` y archivos de proyecto
 *     (`.gemini/mcp_config.json`, `.mcp.json`) para detectar configurados sin conexión.
 */
function discoverMcps(cwd, data = {}, env = process.env) {
  const fromStdin = data.mcp_servers || data.mcpServers || data.mcp;
  if (Array.isArray(fromStdin)) {
    return fromStdin
      .filter((m) => m && (typeof m === 'string' || m.name))
      .map((m) => (typeof m === 'string'
        ? { name: m, status: 'connected', tools: 0 }
        : {
          name: String(m.name),
          status: m.connected === false || m.status === 'disconnected' || m.status === 'error' ? 'disconnected' : 'connected',
          tools: num(m.tools) ?? (Array.isArray(m.tools) ? m.tools.length : 0),
        }));
  }

  const home = env.HOME || os.homedir();
  const agyHome = env.AGY_HOME || path.join(home, '.gemini', 'antigravity-cli');
  const agyConfigHome = env.AGY_CONFIG_HOME || path.join(home, '.gemini', 'config');

  const map = new Map();
  let hasConfig = false;

  // 1. Servidores configurados (global y proyecto).
  const cfgFiles = [
    path.join(agyConfigHome, 'mcp_config.json'),
    ...(cwd ? [path.join(cwd, '.gemini', 'mcp_config.json'), path.join(cwd, '.mcp.json')] : []),
  ];
  for (const file of cfgFiles) {
    try {
      const parsed = JSON.parse(fs.readFileSync(file, 'utf8'));
      const servers = parsed?.mcpServers && typeof parsed.mcpServers === 'object' ? parsed.mcpServers : null;
      if (!servers) continue;
      hasConfig = true;
      for (const [name, def] of Object.entries(servers)) {
        if (!name) continue;
        if (def?.disabled === true) {
          map.delete(name);
          continue;
        }
        if (!map.has(name)) map.set(name, { name, status: 'disconnected', tools: 0 });
      }
    } catch {
      // archivo ausente o inválido
    }
  }

  // 2. Servidores vivos en <AGY_HOME>/mcp/<nombre>/*.json.
  // Si existe configuración, solo marcamos como conectados los servidores aún
  // configurados y activos (agy no borra directorios huérfanos al quitar un MCP).
  const mcpDir = path.join(agyHome, 'mcp');
  try {
    for (const entry of fs.readdirSync(mcpDir, { withFileTypes: true })) {
      if (!entry.isDirectory() || entry.name.startsWith('.')) continue;
      if (hasConfig && !map.has(entry.name)) continue;
      let tools = 0;
      try {
        tools = fs.readdirSync(path.join(mcpDir, entry.name)).filter((f) => f.endsWith('.json')).length;
      } catch {
        // sin acceso al subdirectorio
      }
      map.set(entry.name, { name: entry.name, status: 'connected', tools });
    }
  } catch {
    // sin directorio mcp
  }

  return [...map.values()].sort((a, b) => {
    if (a.status !== b.status) return a.status === 'connected' ? -1 : 1;
    return a.name.localeCompare(b.name);
  });
}

/**
 * Renderiza los servidores MCP conectados/configurados:
 * «mcp  ● gomemory (33) · ● codegraph (1)»
 * Se adapta al ancho quitando contadores antes de saltar de línea o resumir con «+N».
 */
function renderMcp(mcps, opts = {}) {
  if (!Array.isArray(mcps) || !mcps.length) return [];
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const useChips = paint.enabled && paint.style !== 'clean';
  const width = opts.width ?? 76;
  const maxLines = Math.max(1, opts.maxLines ?? 2);
  const labelW = opts.labelWidth ?? 5;
  const prefix = `${paint('muted', 'mcp'.padEnd(labelW - 2))}  `;
  const indent = ' '.repeat(labelW);
  const prefixW = labelW;
  const sep = useChips ? ' ' : ` ${paint('dim', '·')} `;
  const sepW = useChips ? 1 : 3;

  const formatItem = (m, withCounts) => {
    if (m.status === 'connected') {
      const cnt = withCounts && m.tools > 0 ? ` ${paint('muted', useChips ? String(m.tools) : `(${m.tools})`)}` : '';
      const inner = `${paint('accent', '●')} ${paint('text', m.name)}${cnt}`;
      return useChips ? paint.box('panel', inner) : inner;
    }
    return `${paint('muted', '○')} ${paint('muted', m.name)}`;
  };

  const pack = (withCounts, limit) => {
    const items = mcps.map((m) => formatItem(m, withCounts));
    const lines = [];
    let cur = prefix;
    let curW = prefixW;
    let countInLine = 0;

    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      const itemW = visibleWidth(item);
      const need = (countInLine ? sepW : 0) + itemW;

      if (curW + need <= width) {
        cur += (countInLine ? sep : '') + item;
        curW += need;
        countInLine++;
        continue;
      }

      if (lines.length + 1 < limit) {
        if (countInLine) lines.push(cur);
        cur = indent + item;
        curW = prefixW + itemW;
        countInLine = 1;
        continue;
      }

      // Última línea permitida: añadir "+N" con los restantes.
      const remaining = items.length - i;
      const more = paint('muted', `+${remaining}`);
      const moreNeed = (countInLine ? sepW : 0) + visibleWidth(more);
      if (countInLine && curW + moreNeed <= width) {
        lines.push(cur + sep + more);
      } else if (countInLine) {
        lines.push(truncate(cur, width));
      } else {
        lines.push(truncate(cur + item, width));
      }
      return { lines, overflow: true };
    }

    if (countInLine) lines.push(cur);
    return { lines: lines.map((l) => truncate(l, width)), overflow: false };
  };

  // 1) Todo en una línea con contadores; 2) una línea sin contadores;
  // 3) varias líneas con contadores; 4) varias líneas sin contadores.
  const oneWith = pack(true, 1);
  if (!oneWith.overflow) return oneWith.lines;
  const oneNo = pack(false, 1);
  if (!oneNo.overflow) return oneNo.lines;
  if (maxLines > 1) {
    const multiWith = pack(true, maxLines);
    if (!multiWith.overflow) return multiWith.lines;
    return pack(false, maxLines).lines;
  }
  return oneNo.lines;
}

/**
 * Actividad viva del agente enviada por agy en stdin: confirmación pendiente,
 * error del agente, subagentes en curso, tareas en segundo plano y cola.
 */
function renderAgentMeta(data = {}, opts = {}) {
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const useChips = paint.enabled && paint.style !== 'clean';
  const width = opts.width ?? 76;
  const sep = ` ${paint('dim', '·')} `;
  const parts = [];

  if (data.tool_confirmation_pending === true) {
    parts.push(useChips
      ? paint.chip('warnBg', 'warning', '⚠ esperando aprobación', true)
      : paint('warning', '⚠ esperando aprobación', true));
  } else if (data.agent_state === 'error') {
    parts.push(useChips
      ? paint.chip('errBg', 'error', '✗ error del agente', true)
      : paint('error', '✗ error del agente', true));
  }

  const runningSubs = Array.isArray(data.subagents)
    ? data.subagents.filter((s) => s && s.status === 'running')
    : [];
  if (runningSubs.length > 0) {
    const names = runningSubs
      .slice(0, 2)
      .map((s) => s.role || s.name)
      .filter(Boolean)
      .join(', ');
    const n = runningSubs.length;
    const suffix = names ? ` ${paint('muted', `(${names}${n > 2 ? ', …' : ''})`)}` : '';
    parts.push(`${paint('lila', '↳')} ${paint('text', `${n} ${n === 1 ? 'subagente' : 'subagentes'}`)}${suffix}`);
  }

  const tasks = num(data.task_count) || 0;
  if (tasks > 0) {
    parts.push(paint('muted', `${tasks} ${tasks === 1 ? 'tarea' : 'tareas'}`));
  }

  const queued = num(data.pending_input_count) || 0;
  if (queued > 0) {
    parts.push(paint('warning', `${queued} en cola`));
  }

  if (!parts.length) return [];
  return [truncate(parts.join(sep), width)];
}

/**
 * Metadatos de sesión en la columna derecha (o pie en stack): modo de
 * aprobación (plan / accept-edits / auto), sandbox, modo Vim y artefactos.
 */
function renderSessionMeta(data = {}, opts = {}) {
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const useChips = paint.enabled && paint.style !== 'clean';
  const width = opts.width ?? 42;
  const labelW = opts.labelWidth ?? 6;
  const sep = useChips ? ' ' : ` ${paint('dim', '·')} `;
  const parts = [];

  const mode = typeof data.cycle_mode === 'string' ? data.cycle_mode.trim() : '';
  if (mode) {
    if (useChips && mode === 'plan') parts.push(paint.chip('lilaBg', 'lila', mode, true));
    else if (useChips && mode === 'accept-edits') parts.push(paint.chip('warnBg', 'warning', mode, true));
    else if (useChips) parts.push(paint.chip('panel', 'muted', mode));
    else {
      const modeRole = mode === 'plan' ? 'lila' : mode === 'accept-edits' ? 'warning' : 'muted';
      parts.push(paint(modeRole, mode, mode === 'plan'));
    }
  }

  if (data.sandbox && data.sandbox.enabled === true) {
    const noNet = data.sandbox.allow_network === false;
    if (useChips) parts.push(paint.chip(noNet ? 'warnBg' : 'panel', noNet ? 'warning' : 'cian', noNet ? 'sandbox sin red' : 'sandbox'));
    else parts.push(paint(noNet ? 'warning' : 'cian', noNet ? 'sandbox sin red' : 'sandbox'));
  }

  const vimMode = typeof data.vim?.mode === 'string' ? data.vim.mode.trim() : '';
  if (vimMode) {
    parts.push(useChips ? paint.chip('panel', 'muted', `vim ${vimMode}`) : paint('muted', `vim ${vimMode}`));
  }

  const artifacts = num(data.artifact_count) || 0;
  if (artifacts > 0) {
    parts.push(paint('muted', `${artifacts} art.`));
  }

  if (!parts.length) return [];
  const prefix = `${paint('muted', 'modo'.padEnd(labelW - 2))}  `;
  return [truncate(prefix + parts.join(sep), width)];
}

/**
 * Línea de la unidad HCD, como la cabecera de /tasks en Pi:
 * «◆ HCD-098 · fix · implement  ━━━━──────  2/5 · 40 %».
 */
function renderHcd(hcd, opts = {}) {
  if (!hcd?.id || !(hcd.total > 0)) return [];
  const paint = makePainter(opts.color !== false, opts.style || 'surface');
  const useChips = paint.enabled && paint.style !== 'clean';
  const width = opts.width ?? 76;
  const sep = paint('dim', '·');
  const ratio = Math.min(1, hcd.done / hcd.total);
  const cells = 10;
  const filled = Math.round(ratio * cells);
  const bar = paint('accent', '━'.repeat(filled)) + paint('dim', '─'.repeat(cells - filled));
  const nums = paint('muted', `${hcd.done}/${hcd.total} · ${Math.round(ratio * 100)} %`);
  if (useChips) {
    const badge = paint.box('lilaBg', `${paint('violeta', '◆')} ${paint('lila', hcd.id, true)}`);
    const rest = [hcd.kind, hcd.stage].filter(Boolean).map((s) => paint('lila', s)).join(` ${sep} `);
    const line = `${badge}${rest ? ` ${rest}` : ''}  ${bar}  ${nums}`;
    return [truncate(line, width)];
  }
  const head = [hcd.id, hcd.kind, hcd.stage].filter(Boolean).map((s, i) => paint('lila', s, i === 0)).join(` ${sep} `);
  const line = `${paint('violeta', '◆')} ${head}  ${bar}  ${nums}`;
  return [truncate(line, width)];
}

// ---------------------------------------------------------------------------
// Datos externos (rama y unidad HCD) con caché corta para no frenar a agy.

function loadConfig() {
  try {
    return JSON.parse(fs.readFileSync(path.join(__dirname, 'config.json'), 'utf8'));
  } catch {
    return {};
  }
}

function run(bin, args, cwd, timeout) {
  try {
    const r = cp.spawnSync(bin, args, { cwd, timeout, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
    return r.status === 0 ? r.stdout : r.stdout || '';
  } catch {
    return '';
  }
}

function computeExtras(cwd, data, cfg) {
  const gitBin = cfg.gitPath || 'git';
  let branch = data.vcs?.branch || data.vcs?.current_branch || '';
  if (!branch) branch = run(gitBin, ['rev-parse', '--abbrev-ref', 'HEAD'], cwd, 500).trim();
  if (branch === 'HEAD') branch = '';

  let dirty = typeof data.vcs?.dirty === 'boolean' ? data.vcs.dirty : false;
  if (branch && typeof data.vcs?.dirty !== 'boolean') {
    dirty = run(gitBin, ['status', '--porcelain', '--untracked-files=no'], cwd, 500).trim().length > 0;
  }

  let hcd;
  if (process.env.AGY_GOMEMORY_NO_MEM !== '1') {
    const out = run(cfg.memPath || 'mem', ['hcd', 'show', '--json'], cwd, 1500);
    try {
      const j = JSON.parse(out);
      if (j.ok && j.unit_id) {
        const tasks = Array.isArray(j.tasks) ? j.tasks : [];
        // Como en Pi (HCD-079): en implement una caducada cuenta como hecha.
        const done = tasks.filter((t) => t.status === 'verified' || (j.stage === 'implement' && t.status === 'stale')).length;
        hcd = { id: j.unit_id, kind: j.kind || '', stage: j.stage || '', done, total: tasks.length };
      }
    } catch {
      // mem ausente, sin proyecto o salida inesperada: se omite
    }
  }
  const mcps = process.env.AGY_GOMEMORY_MCP === '0' ? [] : discoverMcps(cwd, data);
  return { branch, dirty, hcd, mcps };
}

const CACHE_VERSION = 4;

function getExtras(cwd, data) {
  const dir = path.join(os.tmpdir(), 'agy-gomemory');
  const key = crypto.createHash('sha1').update(cwd).digest('hex').slice(0, 16);
  const file = path.join(dir, `${key}.json`);
  try {
    const cached = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (cached.v === CACHE_VERSION && Date.now() - cached.t < CACHE_TTL_MS) return cached.extras;
  } catch {
    // sin caché
  }
  const extras = computeExtras(cwd, data, loadConfig());
  try {
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(file, JSON.stringify({ v: CACHE_VERSION, t: Date.now(), extras }));
  } catch {
    // caché opcional
  }
  return extras;
}

const RIGHT_DIVIDER = Symbol('right-divider');

/**
 * Todas las líneas en el orden de DESIGN.md: principal arriba; debajo una línea
 * fina de separación y el cuadro inferior:
 * - en terminales anchos con layout "columns": HCD y flujo a la izquierda,
 *   cuota y MCPs conectados a la derecha (separados por ├────);
 * - en "stack" o terminales estrechos (o sin actividad izquierda): apilados.
 * @param {object} opts  { color, panel, mcp?, flowSteps, layout?, width?, now? }
 */
function composeLines(data, extras, flow, opts = {}) {
  const width = usableWidth(data, opts);
  const style = opts.style || 'surface';
  const paint = makePainter(opts.color !== false, style);
  const layout = opts.layout || 'columns';
  const showMcp = opts.mcp !== false;
  const mcps = showMcp && Array.isArray(extras?.mcps) ? extras.mcps : [];
  const hasSessionMeta = Boolean(
    data?.cycle_mode || data?.sandbox?.enabled || data?.vim?.mode || (num(data?.artifact_count) || 0) > 0,
  );
  const hasRightContent = Boolean(opts.panel || mcps.length || hasSessionMeta);
  const useColumns = layout !== 'stack' && hasRightContent && width >= 96;

  if (useColumns) {
    const rightW = Math.min(44, Math.max(32, Math.floor(width * 0.38)));
    const panelLines = opts.panel ? renderPanelCompact(data, { ...opts, width: rightW }) : [];
    const labelW = hasSessionMeta ? 6 : 5;
    const mcpLines = renderMcp(mcps, { ...opts, width: rightW, maxLines: 2, labelWidth: labelW });
    const sessionLines = renderSessionMeta(data, { ...opts, width: rightW, labelWidth: labelW });
    const rightFooter = [...mcpLines, ...sessionLines];
    const rightLines = [
      ...panelLines,
      ...(panelLines.length && rightFooter.length ? [RIGHT_DIVIDER] : []),
      ...rightFooter,
    ];
    if (rightLines.length > 0) {
      const sepW = 5; // "  │  "
      const leftW = width - rightW - sepW;
      const hcdLines = renderHcd(extras?.hcd, { ...opts, width: leftW });
      const o = { ...opts, hcdLine: hcdLines.length > 0 };
      const flowLines = flow && flowMod && opts.flowSteps !== -1
        ? flowMod.renderFlow(flow, { paint, width: leftW, truncate, steps: opts.flowSteps, now: opts.now })
        : [];
      const agentLines = renderAgentMeta(data, { ...opts, width: leftW });
      const leftBody = [...hcdLines, ...flowLines, ...agentLines];
      if (leftBody.length > 0) {
        const topRule = paint('dim', `${'─'.repeat(leftW + 2)}┬${'─'.repeat(2 + rightW)}`);
        const rightRule = `  ${paint('dim', `├${'─'.repeat(2 + rightW)}`)}`;
        const sep = `  ${paint('dim', '│')}  `;
        const sepEmpty = `  ${paint('dim', '│')}`;
        const rows = Math.max(leftBody.length, rightLines.length);
        const body = [];
        for (let i = 0; i < rows; i++) {
          const l = padRight(leftBody[i] || '', leftW);
          const r = rightLines[i];
          if (r === RIGHT_DIVIDER) body.push(l + rightRule);
          else if (r) body.push(l + sep + r);
          else body.push(l + sepEmpty);
        }
        return [render(data, extras, o), topRule, ...body];
      }
    }
  }

  const hcdLines = renderHcd(extras?.hcd, { ...opts, width });
  const o = { ...opts, hcdLine: hcdLines.length > 0 };
  const flowLines = flow && flowMod && opts.flowSteps !== -1
    ? flowMod.renderFlow(flow, { paint, width, truncate, steps: opts.flowSteps, now: opts.now })
    : [];
  const agentLines = renderAgentMeta(data, { ...opts, width });
  const leftBody = [...hcdLines, ...flowLines, ...agentLines];
  const panelLines = opts.panel ? renderPanel(data, o) : [];
  const labelW = hasSessionMeta ? 6 : 5;
  const mcpLines = renderMcp(mcps, { ...opts, width, maxLines: 2, labelWidth: labelW });
  const sessionLines = renderSessionMeta(data, { ...opts, width, labelWidth: labelW });
  const telemetry = [...panelLines, ...mcpLines, ...sessionLines];

  const rule = paint('dim', '─'.repeat(width));
  const out = [render(data, extras, o)];
  if (leftBody.length > 0 || telemetry.length > 0) out.push(rule);
  out.push(...leftBody);
  if (leftBody.length > 0 && telemetry.length > 0) out.push(rule);
  out.push(...telemetry);
  return out;
}

function main() {
  let raw = '';
  try {
    raw = fs.readFileSync(0, 'utf8');
  } catch {
    // stdin vacío
  }
  let data = {};
  try {
    data = raw.trim() ? JSON.parse(raw) : {};
  } catch {
    data = {};
  }
  try {
    const cwd = data.workspace?.current_dir || data.cwd || process.cwd();
    const extras = fs.existsSync(cwd) ? getExtras(cwd, data) : {};
    const cfg = loadConfig();
    const panel = process.env.AGY_GOMEMORY_PANEL ? process.env.AGY_GOMEMORY_PANEL !== '0' : cfg.panel !== false;
    const mcp = process.env.AGY_GOMEMORY_MCP ? process.env.AGY_GOMEMORY_MCP !== '0' : cfg.mcp !== false;
    const flowOn = cfg.flow !== false && process.env.AGY_GOMEMORY_FLOW !== '0';
    const flow = flowOn && flowMod ? flowMod.loadFlow(data.conversation_id, cwd) : null;
    const layout = process.env.AGY_GOMEMORY_LAYOUT || cfg.layout || 'columns';
    const style = process.env.AGY_GOMEMORY_STYLE || cfg.style || 'surface';
    const opts = { color: !process.env.NO_COLOR, panel, mcp, flowSteps: num(cfg.flowSteps) ?? 3, layout, style };
    const lines = composeLines(data, extras, flow, opts);
    process.stdout.write(lines.join('\n') + '\n');
  } catch {
    process.stdout.write('⟦mem⟧\n');
  }
}

if (require.main === module) main();

module.exports = {
  composeLines, renderHcd, renderMcp, renderAgentMeta, renderSessionMeta, discoverMcps,
  render, renderPanel, renderPanelCompact, extractCost, extractCacheHit, pickQuota,
  isBurningFast, fmt, fmtReset, visibleWidth,
};
