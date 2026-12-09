// Lectura y escritura seguras de ~/.gemini/antigravity-cli/settings.json,
// con registro de lo aplicado para poder deshacerlo.
'use strict';

const fs = require('fs');
const path = require('path');
const os = require('os');

function agyHome(env = process.env) {
  return env.AGY_HOME || path.join(env.HOME || os.homedir(), '.gemini', 'antigravity-cli');
}

/** Directorio de configuración común de agy, donde vive hooks.json. */
function agyConfigHome(env = process.env) {
  return env.AGY_CONFIG_HOME || path.join(env.HOME || os.homedir(), '.gemini', 'config');
}

function paths(env = process.env) {
  const home = agyHome(env);
  const installDir = path.join(home, 'agy-gomemory');
  return {
    home,
    settings: path.join(home, 'settings.json'),
    hooks: path.join(agyConfigHome(env), 'hooks.json'),
    installDir,
    script: path.join(installDir, 'statusline.js'),
    flowScript: path.join(installDir, 'flow.js'),
    config: path.join(installDir, 'config.json'),
    state: path.join(installDir, 'state.json'),
    backup: path.join(installDir, 'settings.backup.json'),
  };
}

/** Lee settings.json. Si no existe devuelve {}; si no se puede parsear, falla sin tocar nada. */
function readSettings(file) {
  let raw;
  try {
    raw = fs.readFileSync(file, 'utf8');
  } catch (e) {
    if (e.code === 'ENOENT') return { data: {}, raw: null };
    throw e;
  }
  try {
    const data = raw.trim() ? JSON.parse(raw) : {};
    if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error('no es un objeto JSON');
    return { data, raw };
  } catch (e) {
    throw new Error(`${file} no es JSON válido (${e.message}); repáralo antes de continuar. No se ha modificado.`);
  }
}

/** Escritura atómica: archivo temporal en el mismo directorio y rename. */
function writeJsonAtomic(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.agy-gomemory-${process.pid}.tmp`;
  fs.writeFileSync(tmp, JSON.stringify(data, null, 2) + '\n');
  fs.renameSync(tmp, file);
}

const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

module.exports = { agyHome, agyConfigHome, paths, readSettings, writeJsonAtomic, same };
