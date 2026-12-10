#!/usr/bin/env bash
# Instalador en un comando para agy-gomemory (binario único en Go).
# Uso:
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- --yes --palette claude --style capsule
#   curl -fsSL https://raw.githubusercontent.com/Sayoner-000/agy-gomemory/main/install.sh | bash -s -- uninstall
set -euo pipefail

REPO="${AGY_GOMEMORY_REPO:-Sayoner-000/agy-gomemory}"
VERSION="${AGY_GOMEMORY_VERSION:-latest}"

die() {
  printf 'agy-gomemory: %s\n' "$1" >&2
  exit 1
}

detect_os() {
  case "$(uname -s)" in
    Linux*)  echo "linux" ;;
    Darwin*) echo "darwin" ;;
    MINGW*|MSYS*|CYGWIN*) echo "windows" ;;
    *) die "sistema operativo no soportado: $(uname -s)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *) die "arquitectura no soportada: $(uname -m)" ;;
  esac
}

verify_sha256() {
  local file="$1" sums="$2" name="$3"
  local expected actual
  expected="$(grep " ${name}$" "$sums" | awk '{print $1}' || true)"
  [ -n "$expected" ] || die "no se encontró checksum para ${name} en SHA256SUMS.txt"
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    die "se necesita sha256sum o shasum para verificar integridad"
  fi
  [ "$actual" = "$expected" ] || die "checksum inválido para ${name}"
}

main() {
  local os arch ext asset tmp_dir bin_path
  os="$(detect_os)"
  arch="$(detect_arch)"
  ext=""
  [ "$os" = "windows" ] && ext=".exe"
  asset="agy-gomemory-${os}-${arch}${ext}"
  tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/agy-gomemory.XXXXXX")"
  trap 'rm -rf "${tmp_dir}"' EXIT
  bin_path="${tmp_dir}/agy-gomemory${ext}"

  if [ -n "${AGY_GOMEMORY_BIN:-}" ] && [ -f "${AGY_GOMEMORY_BIN}" ]; then
    cp "${AGY_GOMEMORY_BIN}" "${bin_path}"
  elif [ -f "./go.mod" ] && [ -d "./cmd/agy-gomemory" ] && command -v go >/dev/null 2>&1; then
    go build -trimpath -ldflags="-s -w" -o "${bin_path}" ./cmd/agy-gomemory
  else
    local base_url
    if [ "$VERSION" = "latest" ]; then
      base_url="https://github.com/${REPO}/releases/latest/download"
    else
      base_url="https://github.com/${REPO}/releases/download/${VERSION}"
    fi
    command -v curl >/dev/null 2>&1 || die "se necesita curl para descargar el binario"
    curl -fsSL --proto '=https' --tlsv1.2 "${base_url}/${asset}" -o "${bin_path}"
    curl -fsSL --proto '=https' --tlsv1.2 "${base_url}/SHA256SUMS.txt" -o "${tmp_dir}/SHA256SUMS.txt"
    verify_sha256 "${bin_path}" "${tmp_dir}/SHA256SUMS.txt" "${asset}"
  fi
  chmod +x "${bin_path}"

  local cmd="install"
  case "${1:-}" in
    install|uninstall|rollback|update|status|doctor|fonts|config|preview|version|help|-h|--help)
      cmd="$1"
      shift
      ;;
  esac

  # Si se ejecuta vía `curl ... | bash` en una terminal interactiva, reconectar stdin a /dev/tty
  # para que el wizard estilo skills.sh funcione normalmente.
  if [ ! -t 0 ] && [ -r /dev/tty ]; then
    "${bin_path}" "${cmd}" "$@" </dev/tty
  else
    "${bin_path}" "${cmd}" "$@"
  fi
}

main "$@"
