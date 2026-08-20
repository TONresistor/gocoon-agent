#!/usr/bin/env bash
set -euo pipefail



GOCOON_VERSION="v0.2.1"
RELEASE_BASE="https://github.com/TONresistor/gocoon/releases/download/${GOCOON_VERSION}"
ASSETS_DIR="${ASSETS_DIR:-$(pwd)/internal/runner/assets}"

checksum_for() {
  case "$1" in
    darwin-amd64)  echo "ab1ce1b8be159e282b3977fc385cd1492b922f3b2de724dd781badc86a691ad4" ;;
    darwin-arm64)  echo "d099dc9aaa177d223e7d412561db17e5b74644744c9e00a2da6a6d3f73665f2d" ;;
    linux-amd64)   echo "a36507bdd8ac912c30add2a7f9fffff2cd56bed0e4b2cf24ed94560f53bee841" ;;
    linux-arm64)   echo "3dc42a01d215a00cf1b6aafc19fefa1202f8d1cb35692fb03dc91f68d897b5bb" ;;
    windows-amd64) echo "d2b01f9b24ea0b4f0bceacf5709b2a0ccfac47ead163e8c113f1f53804a1bf74" ;;
    windows-arm64) echo "9d3dd6ee53f2e91e3a521655b26fde8e4432130afc4c9b2a55f3e28f588fe9a6" ;;
    *) echo "unsupported target: $1" >&2; return 1 ;;
  esac
}

host_target() {
  local os arch
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"
  case "$arch" in
    x86_64) arch="amd64" ;;
    arm64|aarch64) arch="arm64" ;;
    *) echo "unsupported architecture: $arch" >&2; return 1 ;;
  esac
  case "$os" in
    darwin|linux) echo "${os}-${arch}" ;;
    mingw*|msys*|cygwin*) echo "windows-${arch}" ;;
    *) echo "unsupported operating system: $os" >&2; return 1 ;;
  esac
}

targets="${GOCOON_TARGETS:-$(host_target)}"
if [[ "$targets" == "all" ]]; then
  targets="darwin-amd64 darwin-arm64 linux-amd64 linux-arm64 windows-amd64 windows-arm64"
fi

work_dir="$(mktemp -d)"
trap 'rm -rf -- "$work_dir"' EXIT
stage_dir="${work_dir}/assets"
mkdir -p "$stage_dir"

for target in $targets; do
  archive="gocoon-${GOCOON_VERSION}-${target}.tar.gz"
  expected="$(checksum_for "$target")"
  curl --fail --location --retry 3 --silent --show-error \
    "${RELEASE_BASE}/${archive}" --output "${work_dir}/${archive}"
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "${work_dir}/${archive}" | awk '{print $1}')"
  else
    actual="$(shasum -a 256 "${work_dir}/${archive}" | awk '{print $1}')"
  fi
  if [[ "$actual" != "$expected" ]]; then
    echo "checksum mismatch for ${archive}: expected ${expected}, got ${actual}" >&2
    exit 1
  fi
  extract_dir="${work_dir}/${target}"
  mkdir -p "$extract_dir"
  tar -xzf "${work_dir}/${archive}" -C "$extract_dir"
  ext=""
  [[ "$target" == windows-* ]] && ext=".exe"
  install -m 0755 "${extract_dir}/gocoon${ext}" "${stage_dir}/gocoon-${target}${ext}"
  install -m 0755 "${extract_dir}/gocoon-runner${ext}" "${stage_dir}/gocoon-runner-${target}${ext}"
  echo "verified COCOON ${GOCOON_VERSION} for ${target}"
done




mkdir -p "$ASSETS_DIR"
find "$ASSETS_DIR" -maxdepth 1 -type f \
  \( -name 'gocoon-*' -o -name 'gocoon-runner-*' \) -delete
for generated in "$stage_dir"/*; do
  install -m 0755 "$generated" "$ASSETS_DIR/$(basename "$generated")"
done
