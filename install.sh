#!/usr/bin/env bash
# Instalador en un comando para agy-gomemory desde GitHub.
# Uso:
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --stack
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- uninstall
set -euo pipefail

REPO="${AGY_GOMEMORY_REPO:-Sayoner-000/agy-gomemory}"
REF="${AGY_GOMEMORY_REF:-main}"
TARBALL_URL="https://github.com/${REPO}/archive/${REF}.tar.gz"

die() {
  printf 'agy-gomemory: %s\n' "$1" >&2
  exit 1
}

command -v node >/dev/null 2>&1 || die "se necesita Node.js >= 18 en el PATH."
command -v tar >/dev/null 2>&1 || die "se necesita tar para extraer el paquete."

NODE_MAJOR="$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0)"
if [ "${NODE_MAJOR}" -lt 18 ]; then
  die "se necesita Node.js >= 18 (encontrado: $(node -v 2>/dev/null || echo desconocido))."
fi

if command -v curl >/dev/null 2>&1; then
  FETCH_CMD=(curl -fsSL)
elif command -v wget >/dev/null 2>&1; then
  FETCH_CMD=(wget -qO-)
else
  die "se necesita curl o wget para descargar desde GitHub."
fi

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/agy-gomemory.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT

if [ -n "${AGY_GOMEMORY_TARBALL:-}" ]; then
  tar -xzf "${AGY_GOMEMORY_TARBALL}" -C "${TMP_DIR}" --strip-components=1
else
  "${FETCH_CMD[@]}" "${TARBALL_URL}" | tar -xz -C "${TMP_DIR}" --strip-components=1
fi

CLI="${TMP_DIR}/bin/agy-gomemory.js"
[ -f "${CLI}" ] || die "no se encontró bin/agy-gomemory.js en el paquete descargado."

case "${1:-}" in
  install|uninstall|status|preview|help|-h|--help)
    node "${CLI}" "$@"
    ;;
  *)
    node "${CLI}" install "$@"
    ;;
esac
