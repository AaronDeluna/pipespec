#!/bin/sh
# Installs the pipespec binary from GitHub releases.
#
#   curl -fsSL https://raw.githubusercontent.com/AaronDeluna/pipespec/master/install.sh | sh
#
# Settings (env):
#   PIPESPEC_VERSION      release tag, e.g. v0.1.0 (default: latest)
#   PIPESPEC_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#   PIPESPEC_BASE_URL     where to download from, e.g. an internal mirror
#                         that has the same files as a GitHub release
set -eu

REPO="AaronDeluna/pipespec"
VERSION="${PIPESPEC_VERSION:-latest}"
INSTALL_DIR="${PIPESPEC_INSTALL_DIR:-$HOME/.local/bin}"

fail() { echo "pipespec install: $*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail "$(uname -s) is not supported by this script. Download the binary manually: https://github.com/$REPO/releases" ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "architecture $(uname -m) is not supported" ;;
esac

if [ -n "${PIPESPEC_BASE_URL:-}" ]; then
  base="$PIPESPEC_BASE_URL"
elif [ "$VERSION" = latest ]; then
  base="https://github.com/$REPO/releases/latest/download"
else
  base="https://github.com/$REPO/releases/download/$VERSION"
fi

file="pipespec-$os-$arch"

download() { # url dest
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -q "$1" -O "$2"
  else
    fail "curl or wget is required"
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $file ($VERSION)…"
download "$base/$file" "$tmp/$file" || fail "failed to download $base/$file"
download "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "failed to download SHA256SUMS"

expected="$(grep " $file\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)"
[ -n "$expected" ] || fail "$file is missing from SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$file" | cut -d' ' -f1)"
else
  actual="$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)"
fi
[ "$expected" = "$actual" ] || fail "checksum mismatch: the file is corrupted or tampered with"

mkdir -p "$INSTALL_DIR"
chmod +x "$tmp/$file"
mv "$tmp/$file" "$INSTALL_DIR/pipespec"
echo "✓ installed $INSTALL_DIR/pipespec"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) "$INSTALL_DIR/pipespec" --version ;;
  *)
    echo
    echo "$INSTALL_DIR is not on your PATH. Add it:"
    echo "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc && source ~/.zshrc"
    ;;
esac
