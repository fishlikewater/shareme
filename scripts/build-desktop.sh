#!/usr/bin/env bash
set -euo pipefail

# Build shareme desktop app with the go.mod-locked mygo CLI for one platform.
# Platforms: windows/amd64, windows/arm64, linux/amd64, linux/arm64,
#            darwin/amd64, darwin/arm64, darwin/universal.
# The compiled app lands in dist/bin; mygo's own packaging (installer/dmg/
# archive) is skipped so the existing scripts keep naming compatibility.
# macOS builds assemble a shareme.app bundle (Info.plist + ICNS + ad-hoc
# signature) around the binary mygo compiled.

PLATFORM="${1:-linux/amd64}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
BACKEND_DIR="$PROJECT_DIR/backend"
DIST_DIR="$PROJECT_DIR/dist"
MYGO_OUT="$DIST_DIR/mygo"

echo "=== Building shareme desktop for $PLATFORM ==="

resolve_version() {
    local v
    v="$(git -C "$PROJECT_DIR" describe --tags --abbrev=0 2>/dev/null || true)"
    if [ -z "$v" ]; then
        # 浅克隆的 CI checkout 可能没有本地 tag；tag 触发的构建可用 ref 名兜底。
        v="${GITHUB_REF_NAME:-}"
    fi
    v="${v#v}"
    if ! [[ "$v" =~ ^[0-9]+(\.[0-9]+)*$ ]]; then
        v="dev"
    fi
    echo "$v"
}

APP_VERSION="$(resolve_version)"
PLATFORM_DIR="${PLATFORM//\//-}"

build_macos_icns() {
    local out="$1"
    local src="$SCRIPT_DIR/darwin/app-icon-mac.png"
    local work
    work="$(mktemp -d)"
    local iconset="$work/Shareme.iconset"
    mkdir -p "$iconset"
    local size
    for size in 16 32 128 256 512; do
        sips -z "$size" "$size" "$src" --out "$iconset/icon_${size}x${size}.png" >/dev/null
        sips -z "$((size * 2))" "$((size * 2))" "$src" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
    done
    iconutil -c icns "$iconset" -o "$out"
    rm -rf "$work"
}

assemble_macos_app() {
    local binary="$1"
    local app="$DIST_DIR/bin/shareme.app"
    local plist_version="$APP_VERSION"
    if [ "$plist_version" = "dev" ]; then
        plist_version="0.0.0"
    fi
    rm -rf "$app"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    cp "$binary" "$app/Contents/MacOS/shareme"
    chmod +x "$app/Contents/MacOS/shareme"
    sed "s/__VERSION__/$plist_version/g" "$SCRIPT_DIR/darwin/Info.plist" \
        > "$app/Contents/Info.plist"
    build_macos_icns "$app/Contents/Resources/Shareme.icns"
    codesign --force --deep --sign - "$app"
    echo "=== Build complete: dist/bin/shareme.app ==="
}

mkdir -p "$DIST_DIR/bin"

build_mygo() {
    (
        cd "$BACKEND_DIR"
        MYGO_LDFLAGS="-X shareme/backend/internal/buildinfo.Version=${APP_VERSION}" \
        GOTOOLCHAIN=auto \
            go tool mygo build -platform "$PLATFORM" -skip-installer -skip-dmg -skip-notarize \
            -version "$APP_VERSION" -o "$MYGO_OUT" ./cmd/shareme
    )
}

case "$PLATFORM" in
    windows/amd64|windows/arm64)
        build_mygo
        cp "$MYGO_OUT/$PLATFORM_DIR/shareme.exe" "$DIST_DIR/bin/shareme.exe"
        echo "=== Build complete: dist/bin/shareme.exe ==="
        ;;
    linux/amd64|linux/arm64)
        build_mygo
        cp "$MYGO_OUT/$PLATFORM_DIR/shareme" "$DIST_DIR/bin/shareme"
        chmod +x "$DIST_DIR/bin/shareme"
        echo "=== Build complete: dist/bin/shareme ==="
        ;;
    darwin/amd64|darwin/arm64)
        build_mygo
        assemble_macos_app "$MYGO_OUT/$PLATFORM_DIR/shareme.app/Contents/MacOS/shareme"
        ;;
    darwin/universal)
        build_mygo
        assemble_macos_app "$MYGO_OUT/$PLATFORM_DIR/shareme.app/Contents/MacOS/shareme"
        ;;
    *)
        echo "Unsupported platform: $PLATFORM" >&2
        exit 1
        ;;
esac
