#!/bin/sh
set -eu

BASE="https://download.hiq.earth/cli/fixer"
VERSION="${1:-latest}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux|darwin) ;;
  *) echo "unsupported OS: $os (see https://github.com/HiQ-AI/fixer)" >&2; exit 1 ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "unsupported architecture: $arch" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
  base="$BASE/latest"
else
  base="$BASE/v${VERSION#v}"
fi

archive="fixer_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

expected=$(grep " $archive\$" "$tmp/checksums.txt" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | cut -d' ' -f1)
else
  actual=$(shasum -a 256 "$tmp/$archive" | cut -d' ' -f1)
fi
if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
  echo "checksum mismatch for $archive" >&2
  exit 1
fi

tar -xzf "$tmp/$archive" -C "$tmp" fixer

dest="${2:-/usr/local/bin}"
if [ -w "$dest" ]; then
  install -m 0755 "$tmp/fixer" "$dest/fixer"
  ln -sf fixer "$dest/cortex-fixer"
else
  sudo install -m 0755 "$tmp/fixer" "$dest/fixer"
  sudo ln -sf fixer "$dest/cortex-fixer"
fi
echo "installed $("$dest/fixer" --version) to $dest/fixer"
