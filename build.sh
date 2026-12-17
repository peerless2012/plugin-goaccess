#!/usr/bin/env bash
# Builds the plugin packages, one per platform.
#
#   build/stage/<goos>-<goarch>/  staging directory of each package
#   build/cache/go/               Go build cache (unless GOCACHE is already set)
#   out/                          <id>-<version>-<goos>-<goarch>.tar.gz and its .sha256
#
# Each package holds the executable of one platform and a plugin.json whose
# server.executables names only that platform, as a per-platform package must.
# plugin.json in the repository lists every platform; jq narrows it per package.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

# Paths relative to ROOT_DIR, so native Windows tools (go, nginx-ui) get the
# same path under MSYS/Git Bash as on Linux.
BUILD_DIR="build"
STAGE_ROOT="$BUILD_DIR/stage"
WEBAPP_STAGE="$BUILD_DIR/webapp"
OUT_DIR="out"
export GOCACHE="${GOCACHE:-$ROOT_DIR/$BUILD_DIR/cache/go}"

BIN_NAME="goaccess-plugin"

# The platforms Nginx UI is released for. linux/arm is built for ARMv5, which
# ARMv6 and ARMv7 run too; MIPS keeps the hard float default, as Nginx UI does.
ALL_PLATFORMS=(
  linux/amd64 linux/arm64 linux/386 linux/arm linux/riscv64 linux/loong64
  linux/mips linux/mipsle linux/mips64 linux/mips64le
  darwin/amd64 darwin/arm64
  windows/amd64 windows/arm64 windows/386
)

DO_PACK=1
DO_CONFORMANCE=0
NO_SIGN=0
HOST_ONLY=0
PREBUILT=""
PLATFORMS=()
SIGN_KEY="${PLUGIN_SIGNING_KEY_FILE:-$HOME/.nginx-ui-keys/signing.key}"
NGINX_UI_BIN="${NGINX_UI_BIN:-}"

usage() {
  cat <<'EOF'
Usage: ./build.sh [options]

Options:
  --platform <os/arch>  Build only this platform (repeatable), e.g. linux/amd64
  --host-only           Build only the platform of this machine
  --prebuilt <dir>      Package the executables in <dir> instead of compiling,
                        named goaccess-plugin-<goos>-<goarch>[.exe]
  --key <path>          Path to minisign signing.key (default: ~/.nginx-ui-keys/signing.key if present)
  --no-sign             Pack without signing even if signing.key exists
  --no-pack             Only stage into build/stage, skip lint and packaging
  --conformance         Run `nginx-ui plugin conformance --transport both` on the host platform's package
  --nginx-ui <path>     Path to nginx-ui CLI binary (default: auto-detect from PATH)
  -h, --help            Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) PLATFORMS+=("${2:?--platform requires <os/arch>}"); shift 2 ;;
    --host-only) HOST_ONLY=1; shift ;;
    --prebuilt)
      [[ -d "${2:-}" ]] || { echo "Error: --prebuilt requires an existing directory" >&2; exit 1; }
      PREBUILT="$(cd "$2" && pwd)"; shift 2 ;;
    --key) SIGN_KEY="${2:?--key requires a file path}"; shift 2 ;;
    --no-sign) NO_SIGN=1; shift ;;
    --no-pack) DO_PACK=0; shift ;;
    --conformance) DO_CONFORMANCE=1; shift ;;
    --nginx-ui) NGINX_UI_BIN="${2:?--nginx-ui requires a binary path}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if ! command -v jq >/dev/null 2>&1; then
  echo "Error: jq is required (apt install jq, brew install jq, pacman -S jq or winget install jqlang.jq)." >&2
  exit 1
fi

HOST_PLATFORM="$(go env GOHOSTOS)/$(go env GOHOSTARCH)"
if [[ "$HOST_ONLY" -eq 1 ]]; then
  PLATFORMS=("$HOST_PLATFORM")
elif [[ ${#PLATFORMS[@]} -eq 0 ]]; then
  PLATFORMS=("${ALL_PLATFORMS[@]}")
fi

# Every platform built must be declared in plugin.json, with the path the
# package uses for it.
for platform in "${PLATFORMS[@]}"; do
  key="${platform/\//-}"
  want="dist/$key/$BIN_NAME"
  [[ "$platform" == windows/* ]] && want="$want.exe"
  have="$(jq -r --arg k "$key" '.server.executables[$k] // empty' plugin.json)"
  if [[ "$have" != "$want" ]]; then
    echo "Error: plugin.json server.executables[\"$key\"] is \"$have\", expected \"$want\"." >&2
    exit 1
  fi
done

PLUGIN_ID="$(jq -r '.id' plugin.json)"
PLUGIN_VERSION="$(jq -r '.version' plugin.json)"

SIGN=0
if [[ "$DO_PACK" -eq 1 && "$NO_SIGN" -eq 0 && -n "$SIGN_KEY" && -f "$SIGN_KEY" ]]; then
  SIGN=1
  if [[ ! -f plugin.signer || ! -f plugin.signer.minisig ]]; then
    echo "Error: signing needs plugin.signer and plugin.signer.minisig in the repository root." >&2
    echo "       Create them with: nginx-ui plugin key init --id <plugin id>" >&2
    exit 1
  fi
fi

rm -rf "$STAGE_ROOT" "$WEBAPP_STAGE"
mkdir -p "$STAGE_ROOT" "$GOCACHE"

echo "==> Running Go checks..."
go vet ./...
go test ./...

echo "==> Building Vue 3 browser bundle..."
export WEBAPP_OUT_DIR="$ROOT_DIR/$WEBAPP_STAGE"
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
DRIFT="$(jq -rn --slurpfile m plugin.json --slurpfile g "$WEBAPP_STAGE/manifest.webapp.json" \
  '$m[0].webapp.shared | to_entries[] | select($g[0].shared[.key] != .value)
   | "\(.key): plugin.json has \"\(.value)\", the build needs \"\($g[0].shared[.key])\""')"
if [[ -n "$DRIFT" ]]; then
  echo "Error: webapp.shared in plugin.json does not match the build:" >&2
  echo "$DRIFT" >&2
  exit 1
fi
# Not part of the package.
rm -f "$WEBAPP_STAGE/manifest.webapp.json"

echo "==> Staging ${#PLATFORMS[@]} platform(s)..."
for platform in "${PLATFORMS[@]}"; do
  goos="${platform%%/*}"
  goarch="${platform##*/}"
  key="$goos-$goarch"
  exe="$BIN_NAME"
  [[ "$goos" == windows ]] && exe="$exe.exe"
  stage="$STAGE_ROOT/$key"
  mkdir -p "$stage/dist/$key"

  if [[ -n "$PREBUILT" ]]; then
    src="$PREBUILT/$BIN_NAME-$key"
    [[ "$goos" == windows ]] && src="$src.exe"
    [[ -f "$src" ]] || { echo "Error: $src is missing" >&2; exit 1; }
    cp "$src" "$stage/dist/$key/$exe"
    chmod +x "$stage/dist/$key/$exe"
  else
    # -trimpath and an empty build id keep the binaries reproducible.
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" GOARM=5 \
      go build -trimpath -ldflags="-s -w -buildid=" -o "$stage/dist/$key/$exe" ./cmd/goaccess-plugin
  fi

  mkdir -p "$stage/webapp/dist"
  cp -R "$WEBAPP_STAGE/." "$stage/webapp/dist/"
  jq --arg k "$key" '.server.executables |= {($k): .[$k]}' plugin.json > "$stage/plugin.json"
  cp README.md LICENSE "$stage/"
  if [[ "$SIGN" -eq 1 ]]; then
    cp plugin.signer plugin.signer.minisig "$stage/"
  fi
  echo "    $key  $(du -h "$stage/dist/$key/$exe" | cut -f1)"
done
rm -rf "$WEBAPP_STAGE"

if [[ "$DO_PACK" -eq 0 ]]; then
  echo "==> Staged in $STAGE_ROOT"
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

mkdir -p "$OUT_DIR"
rm -f "$OUT_DIR/$PLUGIN_ID-$PLUGIN_VERSION"*.tar.gz "$OUT_DIR/$PLUGIN_ID-$PLUGIN_VERSION"*.tar.gz.sha256

[[ "$SIGN" -eq 1 ]] || echo "    (packing unsigned; pass --key <signing.key> to sign)"
PACKAGES=()
for platform in "${PLATFORMS[@]}"; do
  key="${platform/\//-}"
  stage="$STAGE_ROOT/$key"
  archive="$PLUGIN_ID-$PLUGIN_VERSION-$key.tar.gz"

  echo "==> $key: lint, pack"
  "$NGINX_UI_BIN" plugin lint "$stage"
  if [[ "$DO_CONFORMANCE" -eq 1 && "$platform" == "$HOST_PLATFORM" ]]; then
    echo "==> $key: conformance"
    "$NGINX_UI_BIN" plugin conformance "$stage" --transport both
  fi
  if [[ "$SIGN" -eq 1 ]]; then
    "$NGINX_UI_BIN" plugin pack "$stage" "$OUT_DIR/$archive" --key "$SIGN_KEY"
  else
    "$NGINX_UI_BIN" plugin pack "$stage" "$OUT_DIR/$archive"
  fi
  "$NGINX_UI_BIN" plugin lint "$OUT_DIR/$archive"

  (
    cd "$OUT_DIR"
    if command -v sha256sum >/dev/null 2>&1; then
      sha256sum "$archive" > "$archive.sha256"
    else
      shasum -a 256 "$archive" > "$archive.sha256"
    fi
  )
  PACKAGES+=("$OUT_DIR/$archive")
done

echo "==> Packages:"
ls -lh "${PACKAGES[@]}"
