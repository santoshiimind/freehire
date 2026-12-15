#!/bin/sh
# Install the AI Job Copilot CLI: download the prebuilt program for this OS/arch and
# place it on PATH as `aijobcopilot`, preset to talk to https://aijobcopilot.in.
#   curl -fsSL https://aijobcopilot.in/install.sh | sh
#
# Served at https://aijobcopilot.in/install.sh as a SvelteKit static asset — it must
# live in web/static/, the only directory adapter-node serves.
set -eu

REPO="strelov1/freehire-cli"
UPSTREAM_BIN="freehire"
NAME="aijobcopilot"
API_URL="https://aijobcopilot.in"
INSTALL_DIR="${AIJOBCOPILOT_INSTALL_DIR:-/usr/local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux | darwin) ;;
  *) echo "aijobcopilot: unsupported OS '$os'" >&2; exit 1 ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "aijobcopilot: unsupported arch '$arch'" >&2; exit 1 ;;
esac

asset="${UPSTREAM_BIN}_${os}_${arch}"
url="https://github.com/${REPO}/releases/latest/download/${asset}"

tmp=$(mktemp)
wrapper=$(mktemp)
trap 'rm -f "$tmp" "$wrapper"' EXIT
echo "Downloading the AI Job Copilot CLI …"
curl -fsSL "$url" -o "$tmp"
chmod +x "$tmp"

# The program keeps its own name internally; `aijobcopilot` is a small launcher that
# points it at this site unless AIJOBCOPILOT_API_URL / FREEHIRE_API_URL says otherwise.
cat > "$wrapper" <<'LAUNCHER'
#!/bin/sh
FREEHIRE_API_URL="${AIJOBCOPILOT_API_URL:-${FREEHIRE_API_URL:-__API_URL__}}"
export FREEHIRE_API_URL
exec "$(dirname "$0")/.aijobcopilot-cli" "$@"
LAUNCHER
sed "s|__API_URL__|${API_URL}|" "$wrapper" > "$wrapper.new" && mv "$wrapper.new" "$wrapper"
chmod +x "$wrapper"

real="${INSTALL_DIR}/.aijobcopilot-cli"
target="${INSTALL_DIR}/${NAME}"
if [ -w "$INSTALL_DIR" ]; then
  mv "$tmp" "$real"
  mv "$wrapper" "$target"
else
  echo "Installing to ${target} (requires sudo) …"
  sudo mv "$tmp" "$real"
  sudo mv "$wrapper" "$target"
fi
trap - EXIT

echo "Installed ${NAME} → ${target}"
echo "Next: ${NAME} auth login    (opens your browser to sign in)"
