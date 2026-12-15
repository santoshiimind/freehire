#!/bin/sh
# Install the AI Job Copilot CLI: download the prebuilt program for this OS/arch from the
# latest GitHub release and place it on PATH as `aijobcopilot`.
#   curl -fsSL https://aijobcopilot.in/install.sh | sh
#
# Served at https://aijobcopilot.in/install.sh as a SvelteKit static asset — it must
# live in web/static/, the only directory adapter-node serves.
set -eu

REPO="santoshiimind/aijobcopilot-cli"
BIN="aijobcopilot"
INSTALL_DIR="${AIJOBCOPILOT_INSTALL_DIR:-/usr/local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux | darwin) ;;
  *) echo "aijobcopilot: unsupported OS '$os' (use 'go install github.com/$REPO/cmd/$BIN@latest')" >&2; exit 1 ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "aijobcopilot: unsupported arch '$arch' (use 'go install github.com/$REPO/cmd/$BIN@latest')" >&2; exit 1 ;;
esac

asset="${BIN}_${os}_${arch}"
url="https://github.com/${REPO}/releases/latest/download/${asset}"

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
echo "Downloading ${asset} …"
curl -fsSL "$url" -o "$tmp"
chmod +x "$tmp"

target="${INSTALL_DIR}/${BIN}"
if [ -w "$INSTALL_DIR" ]; then
  mv "$tmp" "$target"
else
  echo "Installing to ${target} (requires sudo) …"
  sudo mv "$tmp" "$target"
fi
trap - EXIT

echo "Installed ${BIN} → ${target}"
echo "Next: ${BIN} auth login    (opens your browser to sign in)"
