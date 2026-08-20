#!/bin/sh
set -eu

repo="TONresistor/gocoon-agent"
version="${GOCOON_AGENT_VERSION:-}"
install_dir="${GOCOON_AGENT_INSTALL_DIR:-$HOME/.local/bin}"

for dependency in curl install tar; do
  if ! command -v "$dependency" >/dev/null 2>&1; then
    echo "error: $dependency is required" >&2
    exit 1
  fi
done

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  darwin|linux) ;;
  *) echo "error: unsupported operating system: $os" >&2; exit 1 ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) echo "error: unsupported architecture: $arch" >&2; exit 1 ;;
esac

if [ -z "$version" ]; then
  latest_url="$(curl --fail --location --silent --show-error --output /dev/null --write-out '%{url_effective}' "https://github.com/$repo/releases/latest")"
  latest_url="${latest_url%/}"
  version="${latest_url##*/}"
fi

case "$version" in
  v*) ;;
  *) echo "error: invalid release version: $version" >&2; exit 1 ;;
esac

target="$os-$arch"
archive="gocoon-agent-$version-$target.tar.gz"
release_base="${GOCOON_AGENT_RELEASE_BASE_URL:-https://github.com/$repo/releases/download/$version}"
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/gocoon-agent.XXXXXX")"
trap 'rm -rf -- "$work_dir"' EXIT HUP INT TERM

curl --fail --location --retry 3 --silent --show-error "$release_base/$archive" --output "$work_dir/$archive"
curl --fail --location --retry 3 --silent --show-error "$release_base/SHA256SUMS.txt" --output "$work_dir/SHA256SUMS.txt"

expected="$(awk -v file="$archive" '$2 == file || $2 == "*" file { print $1; exit }' "$work_dir/SHA256SUMS.txt")"
if [ -z "$expected" ]; then
  echo "error: checksum not found for $archive" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$work_dir/$archive" | awk '{print $1}')"
else
  actual="$(shasum -a 256 "$work_dir/$archive" | awk '{print $1}')"
fi

if [ "$actual" != "$expected" ]; then
  echo "error: checksum verification failed for $archive" >&2
  exit 1
fi

tar -xzf "$work_dir/$archive" -C "$work_dir"
source_binary="$work_dir/gocoon-agent-$version-$target/gocoon-agent"
if [ ! -f "$source_binary" ]; then
  echo "error: release archive does not contain gocoon-agent" >&2
  exit 1
fi

mkdir -p "$install_dir"
destination="$install_dir/gocoon-agent"
if [ -f "$destination" ]; then
  cp "$destination" "$destination.old"
fi
install -m 0755 "$source_binary" "$destination"

path_added=false
case ":${PATH:-}:" in
  *":$install_dir:"*) ;;
  *)
    case "${SHELL:-}" in
      */zsh) profile="$HOME/.zprofile" ;;
      */bash) profile="$HOME/.bashrc" ;;
      *) profile="$HOME/.profile" ;;
    esac
    path_line="export PATH=\"$install_dir:\$PATH\""
    if [ ! -f "$profile" ] || ! grep -Fqx "$path_line" "$profile"; then
      printf '\n%s\n' "$path_line" >> "$profile"
    fi
    path_added=true
    ;;
esac

"$destination" --version
echo "installed to $destination"
if [ "$path_added" = true ]; then
  echo "open a new terminal, then run: gocoon-agent"
else
  echo "run: gocoon-agent"
fi
