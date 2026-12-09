'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const cp = require('child_process');
const { render, renderPanel, renderHcd, composeLines, visibleWidth, extractCost, pickQuota, fmtReset } = require('../lib/statusline');
const { applyEvent, describe, renderFlow } = require('../lib/flow');
const FLOW_SCRIPT = path.join(__dirname, '..', 'lib', 'flow.js');

const BIN = path.join(__dirname, '..', 'bin', 'agy-gomemory.js');
const SCRIPT = path.join(__dirname, '..', 'lib', 'statusline.js');

// Forma real capturada de agy 1.5.27 (sin datos personales).
const SAMPLE = {
  cwd: '/tmp',
  model: { id: 'Gemini 4 Neon (Medium)', display_name: 'Gemini 4 Neon (Medium)', effort: 'medium' },
  workspace: { current_dir: '/tmp', project_dir: '/tmp' },
  context_window: {
    total_input_tokens: 0, total_output_tokens: 0, context_window_size: 1048576,
    used_percentage: 0, remaining_percentage: 100, current_usage: null,
  },
  quota: { '3p-5h': { remaining_fraction: 1 }, 'gemini-5h': { remaining_fraction: 0.8335 } },
  terminal_width: 80,
};

test('render: barra con logo, contexto, modelo, rama y HCD', () => {
  const line = render(SAMPLE, { branch: 'main', hcd: { id: 'HCD-098', stage: 'implement' } }, { color: false, width: 140 });
  assert.match(line, /^⟦mem⟧ \[░{12}\] 0%/);
  assert.match(line, /5h 83%/);
  assert.match(line, /HCD-098 implement/);
  assert.match(line, /Gemini 4 Neon \(Medium\) \(main\)$/);
  assert.ok(visibleWidth(line) <= 139);
});

test('render: nunca supera el ancho, aunque sea estrecho', () => {
  for (const width of [20, 40, 60, 80, 100]) {
    const line = render(SAMPLE, { branch: 'feature/rama-muy-larga', hcd: { id: 'HCD-098', stage: 'implement' } }, { width });
    assert.ok(visibleWidth(line) <= width - 1, `ancho ${width}: ${visibleWidth(line)}`);
  }
});

test('render: tolera JSON vacío', () => {
  assert.match(render({}, {}, { color: false, width: 80 }), /^⟦mem⟧/);
});

test('panel: una línea por grupo, activo marcado y reinicio', () => {
  const data = {
    ...SAMPLE,
    quota: {
      ...SAMPLE.quota,
      '3p-weekly': { remaining_fraction: 1 },
      'gemini-weekly': { remaining_fraction: 0.9517, reset_in_seconds: 602_700 },
      'gemini-5h': { remaining_fraction: 0.8041, reset_in_seconds: 15_900 },
    },
  };
  const lines = renderPanel(data, { color: false, width: 120 });
  assert.equal(lines.length, 2);
  assert.match(lines[0], /^▶ Gemini +5h █+░+ 80\.4% · 4h 25m +│ +sem █+░+ 95\.2% · 6d 23h *$/);
  assert.match(lines[1], /^· Claude\/GPT +5h █+ +100% · libre/);
  assert.equal(lines[0].indexOf('│'), lines[1].indexOf('│'), 'columnas alineadas');
  for (const width of [30, 50, 70]) {
    for (const l of renderPanel(data, { width })) assert.ok(visibleWidth(l) <= width - 1, `${width}: ${l}`);
  }
  assert.deepEqual(renderPanel({}, {}), []);
  // Con panel, la línea principal no repite la cuota.
  assert.doesNotMatch(render(data, {}, { color: false, width: 140, panel: true }), /5h/);
});

test('fmtReset', () => {
  assert.equal(fmtReset(15_900), '4h 25m');
  assert.equal(fmtReset(602_700), '6d 23h');
  assert.equal(fmtReset(30), '1m');
  assert.equal(fmtReset(undefined), '');
});

test('extractCost y pickQuota', () => {
  assert.equal(extractCost({ cost: 0.5 }), 0.5);
  assert.equal(extractCost({ cost: { total_cost_usd: 0.2 } }), 0.2);
  assert.equal(extractCost({}), undefined);
  assert.deepEqual(pickQuota(SAMPLE), { label: '5h', pct: 83 });
  assert.equal(pickQuota({}), undefined);
});

test('script: lee stdin y sale con 0 incluso con JSON inválido', () => {
  const env = { ...process.env, AGY_GOMEMORY_NO_MEM: '1', NO_COLOR: '1' };
  const ok = cp.spawnSync(process.execPath, [SCRIPT], { input: JSON.stringify(SAMPLE), env, encoding: 'utf8' });
  assert.equal(ok.status, 0);
  assert.match(ok.stdout, /⟦mem⟧/);
  const bad = cp.spawnSync(process.execPath, [SCRIPT], { input: '{no json', env, encoding: 'utf8' });
  assert.equal(bad.status, 0);
  assert.match(bad.stdout, /⟦mem⟧/);
});

function sandbox(initial, hooksInitial) {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-gm-test-'));
  const configHome = path.join(home, 'config');
  const settings = path.join(home, 'settings.json');
  const hooks = path.join(configHome, 'hooks.json');
  if (initial !== undefined) fs.writeFileSync(settings, initial);
  if (hooksInitial !== undefined) {
    fs.mkdirSync(configHome, { recursive: true });
    fs.writeFileSync(hooks, hooksInitial);
  }
  // AGY_CONFIG_HOME aísla hooks.json: las pruebas nunca tocan el de la persona.
  const run = (...args) => cp.spawnSync(process.execPath, [BIN, ...args], {
    env: { ...process.env, AGY_HOME: home, AGY_CONFIG_HOME: configHome }, encoding: 'utf8',
  });
  const read = () => JSON.parse(fs.readFileSync(settings, 'utf8'));
  const readHooks = () => JSON.parse(fs.readFileSync(hooks, 'utf8'));
  return { home, settings, hooks, run, read, readHooks };
}

test('install + uninstall restaura exactamente las claves tocadas', () => {
  const original = { model: 'Gemini 4 Neon (Medium)', statusLine: { type: 'command', command: 'mio.sh' }, colorScheme: 'terminal' };
  const s = sandbox(JSON.stringify(original, null, 2));

  let r = s.run('install', '--scheme', 'tokyo night', '--stack');
  assert.equal(r.status, 0, r.stderr);
  const after = s.read();
  assert.equal(after.model, original.model);
  assert.equal(after.colorScheme, 'tokyo night');
  assert.equal(after.statusLine.stack_with_default, true);
  assert.match(after.statusLine.command, /agy-gomemory[\\/]statusline\.js"$/);
  assert.ok(fs.existsSync(path.join(s.home, 'agy-gomemory', 'statusline.js')));

  // Reinstalar no pisa el valor original guardado.
  assert.equal(s.run('install').status, 0);

  // Cambio ajeno posterior en otra clave: se conserva al deshacer.
  const edited = s.read();
  edited.model = 'Otro';
  fs.writeFileSync(s.settings, JSON.stringify(edited));

  r = s.run('uninstall');
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(s.read(), { ...original, model: 'Otro' });
  assert.ok(!fs.existsSync(path.join(s.home, 'agy-gomemory')));
});

test('uninstall respeta una clave cambiada por la persona salvo --force', () => {
  const s = sandbox('{"model":"x"}');
  s.run('install');
  const edited = s.read();
  edited.statusLine = { type: 'command', command: 'propio.sh' };
  fs.writeFileSync(s.settings, JSON.stringify(edited));
  s.run('uninstall');
  assert.equal(s.read().statusLine.command, 'propio.sh');
});

test('uninstall --full restaura el archivo íntegro', () => {
  const raw = '{\n  "model": "x",\n  "permissions": {"allow": []}\n}\n';
  const s = sandbox(raw);
  s.run('install');
  s.run('uninstall', '--full');
  assert.equal(fs.readFileSync(s.settings, 'utf8'), raw);
});

test('install no toca un settings.json inválido', () => {
  const s = sandbox('{roto');
  const r = s.run('install');
  assert.equal(r.status, 1);
  assert.equal(fs.readFileSync(s.settings, 'utf8'), '{roto');
});

test('install sin settings.json previo y uninstall lo deja sin claves propias', () => {
  const s = sandbox();
  assert.equal(s.run('install').status, 0);
  assert.ok(s.read().statusLine);
  s.run('uninstall');
  assert.deepEqual(s.read(), {});
});

// --- Flujo del turno -------------------------------------------------------

const EV = (hookEventName, extra = {}) => ({
  hookEventName, conversationId: 'c1', rootConversationId: 'c1', cwd: '/w', ...extra,
});
const plain = { paint: (_r, s) => s, width: 100, truncate: (s) => s };

test('flujo: eventos reales de agy construyen el turno', () => {
  let f = applyEvent(null, EV('PreInvocation', { invocationNum: 0, lastUserInput: 'hola' }), 1000);
  f = applyEvent(f, EV('PreToolUse', { toolCall: { id: 'a', name: 'read_file', args: { Path: '/x/y/package.json' } } }), 1100);
  f = applyEvent(f, EV('PostToolUse', { toolCall: { id: 'a', name: 'read_file' }, error: '' }), 1400);
  f = applyEvent(f, EV('PreToolUse', { toolCall: { id: 'b', name: 'run_command', args: { CommandLine: 'npm  test', toolSummary: 'Ejecutar pruebas' } } }), 1500);
  assert.equal(f.state, 'tool');
  let lines = renderFlow(f, { ...plain, now: 2700 });
  assert.equal(lines[0], '\u25cf Ejecutar pruebas  npm test  1.2s');
  assert.equal(lines[1], '  \u251c\u2500 \u2713 read_file  y/package.json  300ms');
  assert.equal(lines[2], '  \u2514\u2500 2 pasos \u00b7 1.7s');

  f = applyEvent(f, EV('PostToolUse', { toolCall: { id: 'b' }, error: 'exit 1' }), 3000);
  f = applyEvent(f, EV('Stop', { fullyIdle: true }), 3200);
  lines = renderFlow(f, { ...plain, now: 3300 });
  assert.equal(lines[0], '\u2713 turno terminado \u00b7 2 pasos \u00b7 2.2s \u00b7 1 fallo');
  assert.equal(lines[1], '  \u251c\u2500 \u2717 Ejecutar pruebas  npm test  1.5s');
  assert.equal(lines[2], '  \u2514\u2500 \u2713 read_file  y/package.json  300ms');

  // Una invocaci\u00f3n nueva abre turno; la de un subagente no lo reinicia.
  f = applyEvent(f, EV('PreInvocation', { invocationNum: 0 }), 5000);
  assert.equal(f.steps.length, 0);
  f = applyEvent(f, EV('PreToolUse', { conversationId: 'sub', toolCall: { id: 's', name: 'read_file', args: {} } }), 5100);
  f = applyEvent(f, EV('PreInvocation', { conversationId: 'sub', invocationNum: 0 }), 5200);
  assert.equal(f.steps.length, 1);
  assert.equal(f.steps[0].sub, true);
});

test('flujo: describe usa toolSummary y el objetivo', () => {
  assert.deepEqual(describe({ args: { Url: 'https://example.com/a', toolSummary: 'Leer web' } }), { summary: 'Leer web', detail: 'example.com' });
  assert.deepEqual(describe({ args: { Query: 'foo' } }), { summary: '', detail: '"foo"' });
  assert.deepEqual(describe({}), { summary: '', detail: '' });
  assert.deepEqual(describe({ args: { ServerName: 'gomemory', ToolName: 'get_context' } }), { summary: '', detail: 'gomemory · get_context' });
});

test('flujo: el hook no imprime nada, sale con 0 y guarda el turno', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-gm-flow-'));
  const env = { ...process.env, AGY_GOMEMORY_FLOW_DIR: dir };
  const send = (ev) => cp.spawnSync(process.execPath, [FLOW_SCRIPT, 'hook'], { input: JSON.stringify(ev), env, encoding: 'utf8' });
  let r = send(EV('PreInvocation', { invocationNum: 0 }));
  assert.equal(r.status, 0);
  assert.equal(r.stdout, '');
  r = send(EV('PreToolUse', { toolCall: { id: 'a', name: 'read_file', args: {} } }));
  assert.equal(r.stdout, '', 'PreToolUse sin salida: no decide permisos');
  assert.equal(JSON.parse(fs.readFileSync(path.join(dir, 'c1.json'), 'utf8')).steps.length, 1);
  r = cp.spawnSync(process.execPath, [FLOW_SCRIPT, 'hook'], { input: '{roto', env, encoding: 'utf8' });
  assert.equal(r.status, 0);
});

test('HCD: l\u00ednea con progreso y la principal no la repite', () => {
  const hcd = { id: 'HCD-098', kind: 'fix', stage: 'implement', done: 2, total: 5 };
  assert.deepEqual(renderHcd(hcd, { color: false, width: 100 }), ['\u25c6 HCD-098 \u00b7 fix \u00b7 implement  \u2501\u2501\u2501\u2501\u2500\u2500\u2500\u2500\u2500\u2500  2/5 \u00b7 40 %']);
  assert.deepEqual(renderHcd({ id: 'HCD-1', total: 0 }, {}), []);
  const lines = composeLines({ ...SAMPLE, terminal_width: 140 }, { hcd }, null, { color: false, panel: true });
  assert.doesNotMatch(lines[0], /HCD-098/);
  assert.match(lines[1], /^\u25c6 HCD-098/);
  assert.match(lines[1], /Gemini/);
  const stacked = composeLines({ ...SAMPLE, terminal_width: 140 }, { hcd }, null, { color: false, panel: true, layout: 'stack' });
  assert.match(stacked[2], /Gemini/);
});

test('install registra el hook sin tocar otros grupos; uninstall lo retira', () => {
  const others = { 'gomemory-lifecycle': { enabled: true, Stop: [{ type: 'command', command: 'mem hook agy Stop' }] } };
  const s = sandbox('{}', JSON.stringify(others));
  assert.equal(s.run('install', '--steps', '4').status, 0);
  const h = s.readHooks();
  assert.deepEqual(h['gomemory-lifecycle'], others['gomemory-lifecycle']);
  assert.match(h['agy-gomemory-flow'].PreToolUse[0].hooks[0].command, /flow\.js" hook$/);
  assert.ok(fs.existsSync(path.join(s.home, 'agy-gomemory', 'flow.js')));

  // --no-flow en una reinstalaci\u00f3n retira solo nuestro grupo.
  assert.equal(s.run('install', '--no-flow').status, 0);
  assert.deepEqual(s.readHooks(), others);
  assert.equal(s.run('install').status, 0, 'reactiva con la preferencia guardada: no');
  assert.deepEqual(s.readHooks(), others);
  assert.equal(s.run('install', '--flow').status, 0);
  assert.ok(s.readHooks()['agy-gomemory-flow']);

  assert.equal(s.run('uninstall').status, 0);
  assert.deepEqual(s.readHooks(), others);
});

test('install no escribe nada si hooks.json est\u00e1 roto', () => {
  const s = sandbox('{"model":"x"}', '{roto');
  const r = s.run('install');
  assert.equal(r.status, 1);
  assert.equal(fs.readFileSync(s.settings, 'utf8'), '{"model":"x"}');
  assert.ok(!fs.existsSync(path.join(s.home, 'agy-gomemory')));
});

test('install.sh instala y desinstala desde tarball en un comando', () => {
  const s = sandbox('{"model":"x"}', '{}');
  const root = path.join(__dirname, '..');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-tar-'));
  const stage = path.join(tmp, 'agy-gomemory-main');
  const tarball = path.join(tmp, 'agy-gomemory.tar.gz');
  try {
    fs.mkdirSync(stage, { recursive: true });
    for (const item of ['bin', 'lib', 'package.json']) {
      fs.cpSync(path.join(root, item), path.join(stage, item), { recursive: true });
    }
    const tar = cp.spawnSync('tar', ['-czf', tarball, '-C', tmp, 'agy-gomemory-main'], { encoding: 'utf8' });
    assert.equal(tar.status, 0, tar.stderr);

    const env = {
      ...process.env,
      AGY_HOME: s.home,
      AGY_CONFIG_HOME: path.dirname(s.hooks),
      AGY_GOMEMORY_TARBALL: tarball,
    };
    const inst = cp.spawnSync('bash', [path.join(root, 'install.sh')], { env, encoding: 'utf8' });
    assert.equal(inst.status, 0, inst.stderr);
    assert.ok(fs.existsSync(path.join(s.home, 'agy-gomemory', 'statusline.js')));
    assert.ok(s.read().statusLine);
    assert.ok(s.readHooks()['agy-gomemory-flow']);

    const prev = cp.spawnSync('bash', [path.join(root, 'install.sh'), 'preview', '--width', '80'], { env, encoding: 'utf8' });
    assert.equal(prev.status, 0, prev.stderr);
    assert.match(prev.stdout, /⟦mem⟧/);

    const uninst = cp.spawnSync('bash', [path.join(root, 'install.sh'), 'uninstall'], { env, encoding: 'utf8' });
    assert.equal(uninst.status, 0, uninst.stderr);
    assert.deepEqual(s.read(), { model: 'x' });
    assert.deepEqual(s.readHooks(), {});
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('install aplica colorScheme "tokyo night" por defecto y --no-scheme lo omite', () => {
  const s1 = sandbox('{"model":"x","colorScheme":"terminal"}', '{}');
  assert.equal(s1.run('install').status, 0);
  assert.equal(s1.read().colorScheme, 'tokyo night');
  assert.equal(s1.run('uninstall').status, 0);
  assert.equal(s1.read().colorScheme, 'terminal');

  const s2 = sandbox('{"model":"x","colorScheme":"light"}', '{}');
  assert.equal(s2.run('install', '--no-scheme').status, 0);
  assert.equal(s2.read().colorScheme, 'light');
});

test('composeLines: layout columns coloca la cuota a la derecha sin superar el ancho', () => {
  const extras = { branch: 'main', hcd: { id: 'HCD-098', kind: 'fix', stage: 'implement', done: 2, total: 5 } };
  const flow = {
    turnStartedAt: 1000,
    state: 'tool',
    steps: [{ name: 'run_command', summary: 'Pruebas', detail: 'npm test', status: 'running', startedAt: 2000 }],
  };
  const cols = composeLines(SAMPLE, extras, flow, { color: false, panel: true, flowSteps: 3, layout: 'columns', width: 120, now: 3000 });
  assert.ok(cols.slice(1).some((l) => l.includes('│') && l.includes('Gemini')));
  for (const line of cols) assert.ok(visibleWidth(line) <= 116, `ancho excedido: ${visibleWidth(line)}`);

  const stacked = composeLines(SAMPLE, extras, flow, { color: false, panel: true, flowSteps: 3, layout: 'stack', width: 120, now: 3000 });
  assert.ok(stacked.length > cols.length);
});
