#!/usr/bin/env node
// agy-gomemory · flujo del turno.
//
// Dos papeles en un archivo autónomo (el instalador lo copia junto a
// statusline.js):
//   · `node flow.js hook` — hook de agy (PreInvocation, PreToolUse,
//     PostToolUse, Stop). Lee el evento por stdin, actualiza el estado del
//     turno en un JSON temporal y NO imprime nada: no decide permisos.
//   · renderFlow() — lo dibuja como lista de pasos (DESIGN.md).
//
// El hook nunca falla ni bloquea: cualquier error se ignora y sale con 0.
'use strict';

const fs = require('fs');
const path = require('path');
const os = require('os');

const MAX_STEPS = 50;
const IDLE_VISIBLE_MS = 15 * 60_000; // tras terminar, el resumen se ve 15 min
const PRUNE_AFTER_MS = 24 * 3_600_000;

const flowDir = () => process.env.AGY_GOMEMORY_FLOW_DIR || path.join(os.tmpdir(), 'agy-gomemory', 'flow');
const safeId = (id) => String(id || '').replace(/[^A-Za-z0-9_-]/g, '').slice(0, 80);
const flowFile = (id) => path.join(flowDir(), `${safeId(id)}.json`);

function readJson(file) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
}

function writeJsonAtomic(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(tmp, JSON.stringify(data));
  fs.renameSync(tmp, file);
}

// ---------------------------------------------------------------------------
// Estado

function shortPath(p) {
  const parts = String(p).split(/[\\/]+/).filter(Boolean);
  return parts.slice(-2).join('/');
}

/** Qué hace el paso, en palabras de agy (toolSummary) y su objetivo concreto. */
function describe(toolCall = {}) {
  const a = toolCall.args && typeof toolCall.args === 'object' ? toolCall.args : {};
  const str = (v) => (typeof v === 'string' && v.trim() ? v.trim() : '');
  const target = str(a.TargetFile) || str(a.AbsolutePath) || str(a.FilePath) || str(a.Path) ||
    str(a.DirectoryPath) || str(a.SearchPath) || str(a.SearchDirectory);
  const server = str(a.ServerName) || str(a.serverName);
  const tool = str(a.ToolName) || str(a.toolName);
  let detail = '';
  if (server || tool) detail = [server, tool].filter(Boolean).join(' · ');
  else if (str(a.CommandLine)) detail = str(a.CommandLine).replace(/\s+/g, ' ');
  else if (target) detail = shortPath(target);
  else if (str(a.Query) || str(a.Pattern)) detail = `"${str(a.Query) || str(a.Pattern)}"`;
  else if (str(a.Url)) {
    try { detail = new URL(a.Url).host; } catch { detail = str(a.Url); }
  }
  return { summary: str(a.toolSummary), detail };
}

function newFlow(ev, now) {
  return {
    id: ev.rootConversationId || ev.conversationId,
    cwd: ev.cwd || '',
    turnStartedAt: now,
    updatedAt: now,
    finishedAt: null,
    state: 'thinking',
    prompt: typeof ev.lastUserInput === 'string' ? ev.lastUserInput.slice(0, 200) : '',
    steps: [],
  };
}

/** Aplica un evento de hook al estado del turno. Función pura salvo por `now`. */
function applyEvent(flow, ev, now = Date.now()) {
  const event = ev.hookEventName;
  const root = ev.rootConversationId || ev.conversationId;
  const isRoot = !ev.rootConversationId || ev.conversationId === ev.rootConversationId;

  // Un turno nuevo empieza con la primera invocación de la conversación raíz
  // (o con cualquier actividad tras un turno ya terminado).
  const startsTurn = event === 'PreInvocation' && isRoot && ev.invocationNum === 0;
  if (!flow || startsTurn || (flow.finishedAt && event !== 'Stop')) {
    if (event === 'Stop' || event === 'PostToolUse') return flow; // nada que abrir
    flow = newFlow({ ...ev, rootConversationId: root }, now);
  }

  if (event === 'PreInvocation') {
    flow.state = 'thinking';
  } else if (event === 'PreToolUse') {
    const call = ev.toolCall || {};
    flow.steps.push({
      id: call.id || `paso-${flow.steps.length + 1}`,
      name: call.name || 'herramienta',
      ...describe(call),
      sub: !isRoot,
      status: 'running',
      startedAt: now,
    });
    if (flow.steps.length > MAX_STEPS) flow.steps.splice(0, flow.steps.length - MAX_STEPS);
    flow.state = 'tool';
  } else if (event === 'PostToolUse') {
    const id = ev.toolCall?.id;
    const step = [...flow.steps].reverse().find((s) => s.status === 'running' && (!id || s.id === id));
    if (step) {
      step.status = ev.error ? 'error' : 'done';
      step.durationMs = Math.max(0, now - step.startedAt);
    }
    flow.state = flow.steps.some((s) => s.status === 'running') ? 'tool' : 'thinking';
  } else if (event === 'Stop' && isRoot) {
    for (const s of flow.steps) {
      if (s.status === 'running') { s.status = 'stopped'; s.durationMs = Math.max(0, now - s.startedAt); }
    }
    flow.state = 'idle';
    flow.finishedAt = now;
  }
  flow.updatedAt = now;
  return flow;
}

function prune(dir, now) {
  try {
    for (const f of fs.readdirSync(dir)) {
      const p = path.join(dir, f);
      if (now - fs.statSync(p).mtimeMs > PRUNE_AFTER_MS) fs.rmSync(p, { force: true });
    }
  } catch {
    // limpieza opcional
  }
}

function runHook() {
  let ev;
  try {
    ev = JSON.parse(fs.readFileSync(0, 'utf8'));
  } catch {
    return;
  }
  const id = ev.rootConversationId || ev.conversationId;
  if (!id || !safeId(id)) return;
  const now = Date.now();
  const file = flowFile(id);
  const next = applyEvent(readJson(file), ev, now);
  if (next) writeJsonAtomic(file, next);
  if (ev.hookEventName === 'Stop') prune(flowDir(), now);
}

/** Turno de la conversación indicada o, sin id, el más reciente del directorio. */
function loadFlow(conversationId, cwd, now = Date.now()) {
  if (safeId(conversationId)) return readJson(flowFile(conversationId));
  let best = null;
  try {
    for (const f of fs.readdirSync(flowDir())) {
      if (!f.endsWith('.json')) continue;
      const flow = readJson(path.join(flowDir(), f));
      if (!flow || (cwd && flow.cwd && flow.cwd !== cwd)) continue;
      if (!best || flow.updatedAt > best.updatedAt) best = flow;
    }
  } catch {
    return null;
  }
  return best && now - best.updatedAt < IDLE_VISIBLE_MS ? best : null;
}

// ---------------------------------------------------------------------------
// Dibujo

function fmtDuration(ms) {
  const v = Math.max(0, Math.round(ms || 0));
  if (v < 1000) return `${v}ms`;
  if (v < 60_000) return `${(v / 1000).toFixed(1)}s`;
  const m = Math.floor(v / 60_000);
  return `${m}m ${Math.round((v % 60_000) / 1000)}s`;
}

const STEP_GLYPH = {
  running: ['●', 'accent'],
  done: ['✓', 'muted'],
  error: ['✗', 'error'],
  stopped: ['○', 'muted'],
};

/**
 * Lista de pasos: el paso en curso (o el resumen del turno) arriba y los
 * recientes debajo, del más nuevo al más viejo, cerrada con un pie.
 * @param {object|null} flow
 * @param {{paint: Function, width: number, truncate: Function, steps?: number, now?: number}} o
 */
function renderFlow(flow, o) {
  if (!flow || !Array.isArray(flow.steps)) return [];
  const { paint, width, truncate } = o;
  const now = o.now ?? Date.now();
  const maxRecent = Math.max(0, o.steps ?? 3);
  if (flow.finishedAt && now - flow.finishedAt > IDLE_VISIBLE_MS) return [];

  const sep = paint('dim', '·');
  const turnMs = (flow.finishedAt || now) - flow.turnStartedAt;
  const errors = flow.steps.filter((s) => s.status === 'error').length;
  const count = flow.steps.length;
  const stats = [
    `${count} ${count === 1 ? 'paso' : 'pasos'}`,
    fmtDuration(turnMs),
    ...(errors ? [paint('error', `${errors} ${errors === 1 ? 'fallo' : 'fallos'}`)] : []),
  ].map((s) => (s.includes('\x1b') ? s : paint('muted', s))).join(` ${sep} `);

  const label = (s, bold = false) => {
    const what = s.summary || s.name;
    const sub = s.sub ? paint('lila', '↳ ') : '';
    return `${sub}${paint('text', what, bold)}${s.detail ? `  ${paint('muted', s.detail)}` : ''}`;
  };

  const lines = [];
  const running = [...flow.steps].reverse().find((s) => s.status === 'running');
  if (flow.state === 'idle') {
    if (!count) return [];
    lines.push(`${paint('accent', '✓', true)} ${paint('text', 'turno terminado')} ${sep} ${stats}`);
  } else if (running) {
    lines.push(`${paint('accent', '●', true)} ${label(running, true)}  ${paint('muted', fmtDuration(now - running.startedAt))}`);
  } else {
    lines.push(`${paint('accent', '●', true)} ${paint('text', 'pensando')}${count ? ` ${sep} ${paint('muted', `tras ${count} ${count === 1 ? 'paso' : 'pasos'}`)}` : ''}`);
  }

  const recent = flow.steps.filter((s) => s !== running).slice(-maxRecent).reverse();
  for (const s of recent) {
    const [glyph, role] = STEP_GLYPH[s.status] || STEP_GLYPH.done;
    const dur = s.durationMs !== undefined ? `  ${paint('muted', fmtDuration(s.durationMs))}` : '';
    lines.push(`  ${paint('dim', '├─')} ${paint(role, glyph)} ${label(s)}${dur}`);
  }
  if (flow.state !== 'idle' && count) {
    const hidden = count - recent.length - (running ? 1 : 0);
    const more = hidden > 0 ? ` ${sep} ${paint('muted', `${hidden} ${hidden === 1 ? 'anterior' : 'anteriores'}`)}` : '';
    lines.push(`  ${paint('dim', '└─')} ${stats}${more}`);
  } else if (recent.length) {
    lines[lines.length - 1] = lines[lines.length - 1].replace('├─', '└─');
  }
  return lines.map((l) => truncate(l, width));
}

if (require.main === module && process.argv[2] === 'hook') {
  try {
    runHook();
  } catch {
    // el hook nunca bloquea a agy
  }
  process.exitCode = 0;
}

module.exports = { applyEvent, describe, renderFlow, loadFlow, fmtDuration, flowFile };
