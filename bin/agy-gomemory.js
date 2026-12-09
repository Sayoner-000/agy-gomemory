#!/usr/bin/env node
// agy-gomemory · instala, comprueba y deshace la configuración estilo
// pi-gomemory en Antigravity CLI (agy).
'use strict';

const fs = require('fs');
const path = require('path');
const os = require('os');
const cp = require('child_process');
const { paths, readSettings, writeJsonAtomic, same } = require('../lib/settings');
const { composeLines } = require('../lib/statusline');

const PKG = require('../package.json');
const LIB = path.join(__dirname, '..', 'lib');
const HOOK_KEY = 'agy-gomemory-flow';
const DEFAULT_SCHEME = 'tokyo night';

const HELP = `agy-gomemory ${PKG.version} · barra de estado estilo pi-gomemory para agy

Uso: agy-gomemory <comando> [opciones]

Comandos
  install     Aplica la configuración (guarda copia para deshacerla)
                --scheme <nombre>      esquema de color de agy (por defecto "${DEFAULT_SCHEME}")
                --no-scheme            no cambia colorScheme
                --layout <modo>        organización inferior: columns (defecto) o stack
                --style <estilo>       acabado visual: surface (defecto, sin Nerd Font), powerline (Nerd Font) o clean
                --stack                muestra también la barra por defecto de agy
                --no-panel | --panel   panel de cuota por grupo de modelos
                --no-mcp   | --mcp     servidores MCP conectados en el cuadro inferior
                --no-flow  | --flow    lista de pasos del turno (hook en hooks.json)
                --steps <n>            pasos recientes visibles (por defecto 3)
                --dry-run              enseña qué cambiaría sin escribir
  uninstall   Deshace solo lo que instaló agy-gomemory
                --full                 restaura settings.json completo de la copia
                --force                restaura aunque hayas cambiado esas claves
  status      Muestra si está instalado y si sigue aplicado
  preview     Dibuja la barra con datos de ejemplo  [--width N] [--layout columns|stack] [--style surface|powerline|clean]
  help        Esta ayuda

Variables: AGY_HOME (por defecto ~/.gemini/antigravity-cli),
           AGY_CONFIG_HOME (por defecto ~/.gemini/config, donde está hooks.json),
           AGY_GOMEMORY_NO_MEM=1 (no consulta la unidad HCD),
           AGY_GOMEMORY_LAYOUT=columns|stack, AGY_GOMEMORY_STYLE=surface|powerline|clean,
           AGY_GOMEMORY_PANEL=0|1, AGY_GOMEMORY_MCP=0|1, AGY_GOMEMORY_FLOW=0, NO_COLOR.
`;

function parseArgs(argv) {
  const opts = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--scheme' || a === '--width' || a === '--steps' || a === '--layout' || a === '--style') opts[a.slice(2)] = argv[++i];
    else if (a.startsWith('--')) opts[a.slice(2)] = true;
    else opts._.push(a);
  }
  return opts;
}

/** Ruta estable de un ejecutable en el PATH (evita rutas versionadas de Cellar/nvm). */
function which(bin) {
  const win = process.platform === 'win32';
  try {
    const r = cp.spawnSync(win ? 'cmd' : 'sh', win ? ['/c', `where ${bin}`] : ['-c', `command -v ${bin}`],
      { encoding: 'utf8', timeout: 3000 });
    const first = (r.stdout || '').split(/\r?\n/)[0].trim();
    return r.status === 0 && first ? first : '';
  } catch {
    return '';
  }
}

const quote = (s) => `"${String(s).replace(/(["\\$`])/g, '\\$1')}"`;
const show = (v) => (v === undefined ? '(sin definir)' : JSON.stringify(v));
const readJson = (file) => {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
};

/** Grupo propio en hooks.json: solo registra eventos, no imprime ni decide permisos. */
function hookGroup(nodePath, flowScript) {
  const cmd = [{ type: 'command', command: `${quote(nodePath)} ${quote(flowScript)} hook`, timeout: 5 }];
  return {
    enabled: true,
    PreInvocation: cmd,
    PreToolUse: [{ hooks: cmd }],
    PostToolUse: [{ hooks: cmd }],
    Stop: cmd,
  };
}

/** Deshace el grupo de hooks si sigue como lo dejamos (o con force). */
function restoreHooks(hooksState, force, log) {
  if (!hooksState) return;
  let data;
  try {
    data = readSettings(hooksState.path).data;
  } catch (e) {
    log(`· hooks.json: ${e.message}`);
    return;
  }
  if (!same(data[HOOK_KEY], hooksState.applied) && !force) {
    if (data[HOOK_KEY] !== undefined) log(`· ${HOOK_KEY}: lo cambiaste después de instalar; se deja como está (--force).`);
    return;
  }
  if (hooksState.previous?.present) data[HOOK_KEY] = hooksState.previous.value;
  else delete data[HOOK_KEY];
  writeJsonAtomic(hooksState.path, data);
  log(`✓ hooks.json: grupo ${HOOK_KEY} retirado`);
}

function install(opts) {
  const p = paths();
  const { data, raw } = readSettings(p.settings);
  const state = readJson(p.state);
  const prevConfig = readJson(p.config) || {};

  const panel = opts['no-panel'] ? false : opts.panel ? true : prevConfig.panel !== false;
  const mcp = opts['no-mcp'] ? false : opts.mcp ? true : prevConfig.mcp !== false;
  const flow = opts['no-flow'] ? false : opts.flow ? true : prevConfig.flow !== false;
  const steps = opts.steps !== undefined ? Math.max(0, Math.min(8, parseInt(opts.steps, 10) || 0)) : prevConfig.flowSteps ?? 3;
  const layout = opts.layout === 'stack' ? 'stack' : opts.layout === 'columns' ? 'columns' : prevConfig.layout || 'columns';
  const validStyles = new Set(['surface', 'powerline', 'clean']);
  const style = validStyles.has(opts.style) ? opts.style : prevConfig.style || 'surface';

  const nodePath = which('node') || process.execPath;
  const statusLine = { type: 'command', command: `${quote(nodePath)} ${quote(p.script)}` };
  if (opts.stack) statusLine.stack_with_default = true;

  const applied = { statusLine };
  if (!opts['no-scheme']) {
    if (typeof opts.scheme === 'string' && opts.scheme.trim()) applied.colorScheme = opts.scheme.trim();
    else if (state?.applied?.colorScheme !== undefined && same(data.colorScheme, state.applied.colorScheme)) {
      applied.colorScheme = state.applied.colorScheme; // reinstalación: conserva el esquema ya aplicado
    } else {
      applied.colorScheme = DEFAULT_SCHEME;
    }
  }

  // «previous» guarda el valor original de cada clave antes de la PRIMERA instalación.
  const previous = { ...(state?.previous || {}) };
  for (const key of Object.keys(applied)) {
    if (previous[key]) continue;
    previous[key] = key in data ? { present: true, value: data[key] } : { present: false };
  }

  // hooks.json: se lee antes de escribir nada para no dejar media instalación.
  let hooksData = null;
  if (flow) hooksData = readSettings(p.hooks).data;
  const group = hookGroup(nodePath, p.flowScript);

  console.log(`settings: ${p.settings}`);
  for (const [k, v] of Object.entries(applied)) console.log(`  ${k}: ${show(data[k])}  →  ${show(v)}`);
  console.log(`hooks:    ${p.hooks}\n  ${HOOK_KEY}: ${flow ? 'registrar (PreInvocation, PreToolUse, PostToolUse, Stop)' : 'no'}`);
  console.log(`panel de cuota: ${panel ? 'sí' : 'no'} · mcp: ${mcp ? 'sí' : 'no'} · flujo: ${flow ? `sí, ${steps} pasos recientes` : 'no'} · layout: ${layout} · estilo: ${style}`);
  if (opts['dry-run']) {
    console.log('\n--dry-run: no se ha escrito nada.');
    return;
  }

  fs.mkdirSync(p.installDir, { recursive: true });
  if (!state && raw !== null) fs.writeFileSync(p.backup, raw); // copia íntegra, solo la primera vez
  for (const f of ['statusline.js', 'flow.js']) fs.copyFileSync(path.join(LIB, f), path.join(p.installDir, f));
  writeJsonAtomic(p.config, {
    version: PKG.version,
    nodePath,
    memPath: which('mem'),
    gitPath: which('git'),
    panel,
    mcp,
    flow,
    flowSteps: steps,
    layout,
    style,
  });

  let hooksState = state?.hooks || null;
  if (flow) {
    const prev = hooksState?.previous ||
      (HOOK_KEY in hooksData ? { present: true, value: hooksData[HOOK_KEY] } : { present: false });
    hooksData[HOOK_KEY] = group;
    writeJsonAtomic(p.hooks, hooksData);
    hooksState = { path: p.hooks, applied: group, previous: prev };
  } else if (hooksState) {
    restoreHooks(hooksState, false, console.log);
    hooksState = null;
  }

  writeJsonAtomic(p.settings, { ...data, ...applied });
  writeJsonAtomic(p.state, {
    version: PKG.version,
    installedAt: state?.installedAt || new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    settingsPath: p.settings,
    applied,
    previous,
    hooks: hooksState,
  });

  console.log(`\n✓ Instalado en ${p.installDir}`);
  if (!which('mem')) console.log('  · mem no está en el PATH: la barra no mostrará la unidad HCD.');
  console.log('  Reinicia agy para verlo. Para deshacerlo: agy-gomemory uninstall');
}

function uninstall(opts) {
  const p = paths();
  const state = readJson(p.state);
  if (!state) {
    console.log('agy-gomemory no está instalado (no hay estado que deshacer).');
    return;
  }

  if (opts.full) {
    if (fs.existsSync(p.backup)) {
      const tmp = `${p.settings}.agy-gomemory-restore.tmp`;
      fs.copyFileSync(p.backup, tmp);
      fs.renameSync(tmp, p.settings);
      console.log(`✓ settings.json restaurado íntegro desde ${p.backup}`);
    } else {
      fs.rmSync(p.settings, { force: true });
      console.log('✓ settings.json no existía antes de instalar: eliminado.');
    }
  } else {
    const { data } = readSettings(p.settings);
    let changed = false;
    for (const [key, value] of Object.entries(state.applied || {})) {
      if (!same(data[key], value) && !opts.force) {
        console.log(`· ${key}: lo cambiaste después de instalar; se deja como está (usa --force para restaurarlo).`);
        continue;
      }
      const prev = state.previous?.[key];
      if (prev?.present) data[key] = prev.value;
      else delete data[key];
      changed = true;
      console.log(`✓ ${key} restaurado a ${show(prev?.present ? prev.value : undefined)}`);
    }
    if (changed) writeJsonAtomic(p.settings, data);
  }
  restoreHooks(state.hooks, opts.force, console.log);

  fs.rmSync(p.installDir, { recursive: true, force: true });
  fs.rmSync(path.join(os.tmpdir(), 'agy-gomemory'), { recursive: true, force: true });
  console.log(`✓ Eliminado ${p.installDir}. Reinicia agy.`);
}

function status() {
  const p = paths();
  const state = readJson(p.state);
  console.log(`settings: ${p.settings}`);
  if (!state) {
    console.log('estado:   no instalado');
    return;
  }
  let data = {};
  try {
    data = readSettings(p.settings).data;
  } catch (e) {
    console.log(`aviso:    ${e.message}`);
  }
  const cfg = readJson(p.config) || {};
  console.log(`estado:   instalado (v${state.version}, ${state.installedAt})`);
  console.log(`script:   ${p.script} ${fs.existsSync(p.script) ? '✓' : '✗ falta (reinstala)'}`);
  for (const [k, v] of Object.entries(state.applied || {})) {
    console.log(`${k}: ${same(data[k], v) ? '✓ aplicado' : `✗ cambiado (${show(data[k])})`}`);
  }
  if (state.hooks) {
    const hooks = readJson(state.hooks.path) || {};
    console.log(`flujo:    ${same(hooks[HOOK_KEY], state.hooks.applied) ? '✓' : '✗'} hook ${HOOK_KEY} · ${cfg.flowSteps ?? 3} pasos`);
  } else {
    console.log('flujo:    desactivado');
  }
  console.log(`panel:    ${cfg.panel === false ? 'desactivado' : '✓ cuota por grupo'} · mcp: ${cfg.mcp === false ? 'desactivado' : '✓ conectados'} · layout: ${cfg.layout || 'columns'} · estilo: ${cfg.style || 'surface'}`);
}

function preview(opts) {
  const now = Date.now();
  const data = {
    model: { id: 'Gemini 4 Neon (Medium)', display_name: 'Gemini 4 Neon (Medium)', effort: 'medium' },
    context_window: {
      total_input_tokens: 184_200, total_output_tokens: 12_400,
      context_window_size: 1_048_576, used_percentage: 18,
      current_usage: { input_tokens: 6_200, cache_read_input_tokens: 98_400, cache_creation_input_tokens: 0 },
    },
    cost: { total_usd: 0.1234, estimated: true },
    quota: {
      '3p-5h': { remaining_fraction: 1 },
      '3p-weekly': { remaining_fraction: 1 },
      'gemini-5h': { remaining_fraction: 0.8041, reset_in_seconds: 15_900 },
      'gemini-weekly': { remaining_fraction: 0.9517, reset_in_seconds: 602_700 },
    },
    vcs: { type: 'git', dirty: true },
    cycle_mode: 'plan',
    sandbox: { enabled: true, allow_network: true },
    artifact_count: 2,
    subagents: [{ name: 'research', role: 'research', status: 'running' }],
    pending_input_count: 1,
    terminal_width: Number(opts.width) || process.stdout.columns || 120,
  };
  const extras = {
    branch: 'main',
    hcd: { id: 'HCD-098', kind: 'fix', stage: 'implement', done: 2, total: 5 },
    mcps: [
      { name: 'gomemory', status: 'connected', tools: 33 },
      { name: 'codegraph', status: 'connected', tools: 1 },
    ],
  };
  const flow = {
    turnStartedAt: now - 14_200,
    state: 'tool',
    steps: [
      { name: 'read_file', summary: 'Leer el paquete', detail: 'agy-gomemory/package.json', status: 'done', durationMs: 310 },
      { name: 'grep_search', summary: '', detail: '"renderPanel"', status: 'done', durationMs: 820 },
      { name: 'run_command', summary: 'Ejecutar las pruebas', detail: 'npm test', status: 'error', durationMs: 4100 },
      { name: 'replace_file_content', summary: 'Corregir el ancho del panel', detail: 'lib/statusline.js', status: 'done', durationMs: 650 },
      { name: 'run_command', summary: 'Repetir las pruebas', detail: 'npm test', status: 'running', startedAt: now - 2300 },
    ],
  };
  const o = {
    color: !process.env.NO_COLOR,
    panel: !opts['no-panel'],
    mcp: !opts['no-mcp'],
    flowSteps: 3,
    layout: opts.layout || 'columns',
    style: opts.style || 'surface',
    now,
  };
  for (const line of composeLines(data, extras, opts['no-flow'] ? null : flow, o)) console.log(line);
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const cmd = opts._[0] || 'help';
  try {
    switch (cmd) {
      case 'install': return install(opts);
      case 'uninstall': case 'rollback': return uninstall(opts);
      case 'status': return status();
      case 'preview': return preview(opts);
      case 'help': case '--help': case '-h': return void process.stdout.write(HELP);
      default:
        process.stderr.write(`Comando desconocido: ${cmd}\n\n${HELP}`);
        process.exitCode = 2;
    }
  } catch (e) {
    process.stderr.write(`✗ ${e.message}\n`);
    process.exitCode = 1;
  }
}

main();
