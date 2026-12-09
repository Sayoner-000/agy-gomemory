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
const PALETTE = {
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

function makePainter(enabled) {
  return function paint(role, text, bold) {
    if (!enabled || !text) return text;
    const [r, g, b] = hexToRgb(PALETTE[role] || PALETTE.text);
    return `\x1b[${bold ? '1;' : ''}38;2;${r};${g};${b}m${text}\x1b[0m`;
  };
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
    return num(c.total_cost_usd) ?? num(c.estimated_cost_usd) ?? num(c.total) ?? num(c.usd);
  }
  return num(data.estimated_cost_usd);
}

/** Grupo de cuota del modelo activo: «gemini» o «3p» (Claude y GPT). */
function activeFamily(data) {
  const id = String(data.model?.id || data.model?.display_name || '').toLowerCase();
  return id.includes('gemini') || id.includes('orchestrator') ? 'gemini' : '3p';
}

/** Cubo de cuota de 5 h que corresponde al modelo activo (gemini-* o 3p-*). */
function pickQuota(data) {
  const q = data.quota;
  if (!q || typeof q !== 'object') return undefined;
  const bucket = q[`${activeFamily(data)}-5h`];
  const frac = num(bucket?.remaining_fraction);
  return frac === undefined ? undefined : { label: '5h', pct: Math.round(frac * 100) };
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
  const paint = makePainter(opts.color !== false);
  const width = usableWidth(data, opts);
  const active = activeFamily(data);

  const groups = QUOTA_GROUPS.filter((g) => q[`${g.key}-5h`] || q[`${g.key}-weekly`]);
  const labelW = Math.max(...groups.map((g) => g.label.length), 0);

  const cell = (name, bucket, barLen, withReset) => {
    const frac = num(bucket?.remaining_fraction);
    if (frac === undefined) return paint('muted', `${name} —`);
    const pct = Math.min(100, Math.max(0, frac * 100));
    const filled = Math.round((pct / 100) * barLen);
    const role = pct < 20 ? 'error' : pct < 50 ? 'warning' : 'accent';
    const bar = barLen ? paint(role, `${'█'.repeat(filled)}${'░'.repeat(barLen - filled)}`) + ' ' : '';
    const reset = withReset ? fmtReset(resetSeconds(bucket)) : '';
    const resetText = withReset ? paint('muted', (reset ? ` · ${reset}` : pct >= 100 ? ' · libre' : '').padEnd(9)) : '';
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
      const line = `${marker} ${label}  ${cell('5h', q[`${g.key}-5h`], barLen, withReset)}  ${sep}  ${cell('sem', q[`${g.key}-weekly`], barLen, withReset)}`;
      const trimmed = line.replace(/\s+(\x1b\[0m)?$/, '$1');
      if (visibleWidth(trimmed) <= width) return trimmed;
    }
    return truncate(`${marker} ${label} ${cell('5h', q[`${g.key}-5h`], 0, false)}`, width);
  });
}

/**
 * Panel de cuota compacto para columna derecha (2 líneas alineadas por grupo: 5h y sem).
 */
function renderPanelCompact(data, opts = {}) {
  const q = data.quota;
  if (!q || typeof q !== 'object') return [];
  const paint = makePainter(opts.color !== false);
  const width = opts.width ?? 42;
  const active = activeFamily(data);

  const groups = QUOTA_GROUPS.filter((g) => q[`${g.key}-5h`] || q[`${g.key}-weekly`]);
  if (!groups.length) return [];
  const labelW = Math.max(...groups.map((g) => g.label.length), 0);
  const indent = ' '.repeat(2 + labelW + 2);

  const cell = (name, bucket, barLen, withReset) => {
    const tag = name.padEnd(3);
    const frac = num(bucket?.remaining_fraction);
    if (frac === undefined) return paint('muted', `${tag} —`);
    const pct = Math.min(100, Math.max(0, frac * 100));
    const filled = Math.round((pct / 100) * barLen);
    const role = pct < 20 ? 'error' : pct < 50 ? 'warning' : 'accent';
    const bar = barLen ? paint(role, `${'█'.repeat(filled)}${'░'.repeat(barLen - filled)}`) + ' ' : '';
    const reset = withReset ? fmtReset(resetSeconds(bucket)) : '';
    const resetText = withReset ? paint('muted', reset ? ` · ${reset}` : pct >= 100 ? ' · libre' : '') : '';
    const pctText = `${pct.toFixed(pct >= 100 ? 0 : 1)}%`.padStart(5);
    return `${paint('muted', tag)} ${bar}${paint(role, pctText, true)}${resetText}`;
  };

  const fitRow = (prefix, name, bucket) => {
    for (const [barLen, withReset] of [[8, true], [6, true], [8, false], [4, false], [0, false]]) {
      const line = `${prefix}${cell(name, bucket, barLen, withReset)}`;
      if (visibleWidth(line) <= width) return line;
    }
    return truncate(`${prefix}${cell(name, bucket, 0, false)}`, width);
  };

  const lines = [];
  for (const g of groups) {
    const isActive = g.key === active;
    const marker = isActive ? paint('accent', '▶', true) : paint('dim', '·');
    const label = isActive ? paint('text', g.label.padEnd(labelW), true) : paint('muted', g.label.padEnd(labelW));
    const head = `${marker} ${label}  `;
    if (q[`${g.key}-5h`]) lines.push(fitRow(head, '5h', q[`${g.key}-5h`]));
    if (q[`${g.key}-weekly`]) lines.push(fitRow(q[`${g.key}-5h`] ? indent : head, 'sem', q[`${g.key}-weekly`]));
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
  const paint = makePainter(opts.color !== false);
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
  const barRole = pct >= 80 ? 'error' : pct >= 50 ? 'warning' : 'accent';

  const logo = paint('accent', '⟦mem⟧', true);
  const bar = paint(barRole, `[${'█'.repeat(filled)}${'░'.repeat(barLen - filled)}] ${Math.round(pct)}%`, true);
  const ctxText = paint('muted', `(${fmt(used)}/${fmt(size)})`);
  const tokens = `${paint('muted', `↑${fmt(inTok)}`)} ${paint('muted', `↓${fmt(outTok)}`)}`;
  const cost = extractCost(data);
  const costText = cost && cost > 0 ? paint('warning', `$${cost.toFixed(3)}`) : paint('muted', '$0.000');

  const quota = opts.panel ? undefined : pickQuota(data); // con panel, la cuota va abajo
  const quotaText = quota
    ? paint(quota.pct < 20 ? 'error' : quota.pct < 50 ? 'warning' : 'cian', `${quota.label} ${quota.pct}%`)
    : '';

  const model = String(data.model?.display_name || data.model?.id || 'agy');
  const branch = extras.branch ? ` (${extras.branch})` : '';
  // Con línea HCD propia (hay tareas) la principal no la repite.
  const hcd = extras.hcd?.id && !opts.hcdLine
    ? paint('lila', `${extras.hcd.id}${extras.hcd.stage ? ` ${extras.hcd.stage}` : ''}`, true) + '  '
    : '';

  const sep = paint('dim', '│');
  // Variantes de mayor a menor detalle: se usa la primera que cabe.
  const lefts = [
    [logo, bar, ctxText, sep, tokens, sep, costText, quotaText ? `${sep} ${quotaText}` : ''],
    [logo, bar, ctxText, sep, costText, quotaText ? `${sep} ${quotaText}` : ''],
    [logo, bar, sep, costText],
    [logo, bar],
  ].map((parts) => parts.filter(Boolean).join(' '));
  const rights = [
    hcd + paint('muted', `${model}${branch}`),
    hcd + paint('muted', model),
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
 * Línea de la unidad HCD, como la cabecera de /tasks en Pi:
 * «◆ HCD-098 · fix · implement  ━━━━──────  2/5 · 40 %».
 */
function renderHcd(hcd, opts = {}) {
  if (!hcd?.id || !(hcd.total > 0)) return [];
  const paint = makePainter(opts.color !== false);
  const width = opts.width ?? 76;
  const sep = paint('dim', '·');
  const ratio = Math.min(1, hcd.done / hcd.total);
  const cells = 10;
  const filled = Math.round(ratio * cells);
  const bar = paint('accent', '━'.repeat(filled)) + paint('dim', '─'.repeat(cells - filled));
  const head = [hcd.id, hcd.kind, hcd.stage].filter(Boolean).map((s, i) => paint('lila', s, i === 0)).join(` ${sep} `);
  const nums = paint('muted', `${hcd.done}/${hcd.total} · ${Math.round(ratio * 100)} %`);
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
  let branch = data.vcs?.branch || data.vcs?.current_branch || '';
  if (!branch) branch = run(cfg.gitPath || 'git', ['rev-parse', '--abbrev-ref', 'HEAD'], cwd, 500).trim();
  if (branch === 'HEAD') branch = '';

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
  return { branch, hcd };
}

function getExtras(cwd, data) {
  const dir = path.join(os.tmpdir(), 'agy-gomemory');
  const key = crypto.createHash('sha1').update(cwd).digest('hex').slice(0, 16);
  const file = path.join(dir, `${key}.json`);
  try {
    const cached = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (Date.now() - cached.t < CACHE_TTL_MS) return cached.extras;
  } catch {
    // sin caché
  }
  const extras = computeExtras(cwd, data, loadConfig());
  try {
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(file, JSON.stringify({ t: Date.now(), extras }));
  } catch {
    // caché opcional
  }
  return extras;
}

/**
 * Todas las líneas en el orden de DESIGN.md: principal arriba; debajo HCD y
 * flujo a la izquierda y panel de cuota a la derecha (en terminales anchos
 * con layout "columns"), o apilados en "stack" / terminales estrechos.
 * @param {object} opts  { color, panel, flowSteps, layout?, width?, now? }
 */
function composeLines(data, extras, flow, opts = {}) {
  const width = usableWidth(data, opts);
  const paint = makePainter(opts.color !== false);
  const layout = opts.layout || 'columns';
  const useColumns = layout !== 'stack' && opts.panel && width >= 96;

  if (useColumns) {
    const rightW = Math.min(44, Math.max(32, Math.floor(width * 0.38)));
    const rightLines = renderPanelCompact(data, { ...opts, width: rightW });
    if (rightLines.length > 0) {
      const sepW = 5; // "  │  "
      const leftW = width - rightW - sepW;
      const hcdLines = renderHcd(extras.hcd, { ...opts, width: leftW });
      const o = { ...opts, hcdLine: hcdLines.length > 0 };
      const flowLines = flow && flowMod && opts.flowSteps !== -1
        ? flowMod.renderFlow(flow, { paint, width: leftW, truncate, steps: opts.flowSteps, now: opts.now })
        : [];
      const leftBody = [...hcdLines, ...flowLines];
      if (leftBody.length > 0) {
        const sep = `  ${paint('dim', '│')}  `;
        const sepEmpty = `  ${paint('dim', '│')}`;
        const rows = Math.max(leftBody.length, rightLines.length);
        const body = [];
        for (let i = 0; i < rows; i++) {
          const l = padRight(leftBody[i] || '', leftW);
          const r = rightLines[i] || '';
          body.push(r ? l + sep + r : l + sepEmpty);
        }
        return [render(data, extras, o), ...body];
      }
    }
  }

  const hcdLines = renderHcd(extras.hcd, { ...opts, width });
  const o = { ...opts, hcdLine: hcdLines.length > 0 };
  const flowLines = flow && flowMod && opts.flowSteps !== -1
    ? flowMod.renderFlow(flow, { paint, width, truncate, steps: opts.flowSteps, now: opts.now })
    : [];
  return [
    render(data, extras, o),
    ...hcdLines,
    ...flowLines,
    ...(opts.panel ? renderPanel(data, o) : []),
  ];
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
    const flowOn = cfg.flow !== false && process.env.AGY_GOMEMORY_FLOW !== '0';
    const flow = flowOn && flowMod ? flowMod.loadFlow(data.conversation_id, cwd) : null;
    const layout = process.env.AGY_GOMEMORY_LAYOUT || cfg.layout || 'columns';
    const opts = { color: !process.env.NO_COLOR, panel, flowSteps: num(cfg.flowSteps) ?? 3, layout };
    const lines = composeLines(data, extras, flow, opts);
    process.stdout.write(lines.join('\n') + '\n');
  } catch {
    process.stdout.write('⟦mem⟧\n');
  }
}

if (require.main === module) main();

module.exports = { composeLines, renderHcd, render, renderPanel, renderPanelCompact, extractCost, pickQuota, fmt, fmtReset, visibleWidth };
