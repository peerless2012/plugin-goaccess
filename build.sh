#!/usr/bin/env bash
# Builds the plugin package.
#
#   build/package/   staging directory, laid out like the package
#   build/cache/go/  Go build cache (unless GOCACHE is already set)
#   out/             <id>-<version>.tar.gz and its .sha256
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

BUILD_DIR="$ROOT_DIR/build"
STAGE="$BUILD_DIR/package"
OUT_DIR="$ROOT_DIR/out"
export GOCACHE="${GOCACHE:-$BUILD_DIR/cache/go}"

DO_PACK=1
DO_CONFORMANCE=0
NO_SIGN=0
SIGN_KEY="${PLUGIN_SIGNING_KEY_FILE:-$HOME/.nginx-ui-keys/signing.key}"
NGINX_UI_BIN="${NGINX_UI_BIN:-}"

usage() {
  cat <<'EOF'
Usage: ./build.sh [options]

Options:
  --key <path>       Path to minisign signing.key (default: ~/.nginx-ui-keys/signing.key if present)
  --no-sign          Pack without signing even if signing.key exists
  --no-pack          Only build into build/package, skip lint and packaging
  --conformance      Run `nginx-ui plugin conformance --transport both` before packing
  --nginx-ui <path>  Path to nginx-ui CLI binary (default: auto-detect from PATH)
  -h, --help         Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --key) SIGN_KEY="${2:?--key requires a file path}"; shift 2 ;;
    --no-sign) NO_SIGN=1; shift ;;
    --no-pack) DO_PACK=0; shift ;;
    --conformance) DO_CONFORMANCE=1; shift ;;
    --nginx-ui) NGINX_UI_BIN="${2:?--nginx-ui requires a binary path}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

SIGN=0
if [[ "$NO_SIGN" -eq 0 && -n "$SIGN_KEY" && -f "$SIGN_KEY" ]]; then
  SIGN=1
  if [[ ! -f plugin.signer || ! -f plugin.signer.minisig ]]; then
    echo "Error: signing needs plugin.signer and plugin.signer.minisig in the repository root." >&2
    echo "       Create them with: nginx-ui plugin key init --id <plugin id>" >&2
    exit 1
  fi
fi

rm -rf "$STAGE"
mkdir -p "$STAGE" "$GOCACHE"

echo "==> Running Go checks..."
go vet ./...
go test ./...

echo "==> Building Go server binaries (CGO_ENABLED=0)..."
for arch in amd64 arm64; do
  # -trimpath and an empty build id keep the binaries reproducible.
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w -buildid=" \
    -o "$STAGE/dist/linux-$arch/goaccess-plugin" ./cmd/goaccess-plugin
done

echo "==> Building Vue 3 browser bundle..."
export WEBAPP_OUT_DIR="$STAGE/webapp/dist"
if command -v pnpm >/dev/null 2>&1; then
  pnpm --dir webapp install --frozen-lockfile || pnpm --dir webapp install
  pnpm --dir webapp run typecheck
  pnpm --dir webapp run build
else
  npm --prefix webapp ci || npm --prefix webapp install
  npm --prefix webapp run typecheck
  npm --prefix webapp run build
fi
# The SDK writes the shared library ranges the bundle was really built
# against. plugin.json must declare the same range for every library it lists.
if command -v jq >/dev/null 2>&1; then
  DRIFT="$(jq -rn --slurpfile m plugin.json --slurpfile g "$WEBAPP_OUT_DIR/manifest.webapp.json" \
    '$m[0].webapp.shared | to_entries[] | select($g[0].shared[.key] != .value)
     | "\(.key): plugin.json has \"\(.value)\", the build needs \"\($g[0].shared[.key])\""')"
  if [[ -n "$DRIFT" ]]; then
    echo "Error: webapp.shared in plugin.json does not match the build:" >&2
    echo "$DRIFT" >&2
    exit 1
  fi
fi
# Not part of the package.
rm -f "$WEBAPP_OUT_DIR/manifest.webapp.json"

cp plugin.json README.md LICENSE THIRD_PARTY_LICENSES.md "$STAGE/"
[[ -f plugin.signer ]] && cp plugin.signer "$STAGE/"
[[ -f plugin.signer.minisig ]] && cp plugin.signer.minisig "$STAGE/"

echo "==> Build complete in build/package:"
ls -lh "$STAGE"/dist/*/* "$STAGE"/webapp/dist/*

if [[ "$DO_PACK" -eq 0 ]]; then
  exit 0
fi

if [[ -z "$NGINX_UI_BIN" ]]; then
  if command -v nginx-ui >/dev/null 2>&1; then
    NGINX_UI_BIN="$(command -v nginx-ui)"
  else
    echo "Error: nginx-ui CLI not found in PATH. Pass --nginx-ui <path> or --no-pack." >&2
    exit 1
  fi
fi

if command -v jq >/dev/null 2>&1; then
  PLUGIN_ID="$(jq -r '.id' plugin.json)"
  PLUGIN_VERSION="$(jq -r '.version' plugin.json)"
else
  PLUGIN_ID="$(python3 -c 'import json; print(json.load(open("plugin.json"))["id"])')"
  PLUGIN_VERSION="$(python3 -c 'import json; print(json.load(open("plugin.json"))["version"])')"
fi

ARCHIVE="${PLUGIN_ID}-${PLUGIN_VERSION}.tar.gz"
mkdir -p "$OUT_DIR"
rm -f "$OUT_DIR/$ARCHIVE" "$OUT_DIR/$ARCHIVE.sha256"

echo "==> Running nginx-ui plugin lint..."
"$NGINX_UI_BIN" plugin lint "$STAGE"

if [[ "$DO_CONFORMANCE" -eq 1 ]]; then
  echo "==> Running nginx-ui plugin conformance..."
  "$NGINX_UI_BIN" plugin conformance "$STAGE" --transport both
fi

echo "==> Packing out/${ARCHIVE}..."
if [[ "$SIGN" -eq 1 ]]; then
  "$NGINX_UI_BIN" plugin pack "$STAGE" "$OUT_DIR/$ARCHIVE" --key "$SIGN_KEY"
else
  echo "    (packing unsigned; pass --key <signing.key> to sign)"
  "$NGINX_UI_BIN" plugin pack "$STAGE" "$OUT_DIR/$ARCHIVE"
fi

echo "==> Linting the package..."
"$NGINX_UI_BIN" plugin lint "$OUT_DIR/$ARCHIVE"

(
  cd "$OUT_DIR"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$ARCHIVE" > "$ARCHIVE.sha256"
  else
    shasum -a 256 "$ARCHIVE" > "$ARCHIVE.sha256"
  fi
)

echo "==> Package ready:"
ls -lh "$OUT_DIR/$ARCHIVE" "$OUT_DIR/$ARCHIVE.sha256"
cat "$OUT_DIR/$ARCHIVE.sha256"
