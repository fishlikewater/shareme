#!/usr/bin/env bash
set -euo pipefail

# Build shareme desktop app with Wails v3 for one platform.
# Platforms: windows/amd64, windows/arm64, linux/amd64, linux/arm64,
#            darwin/amd64, darwin/arm64, darwin/universal.
# macOS builds assemble a shareme.app bundle (Info.plist + ICNS + ad-hoc signature).

PLATFORM="${1:-linux/amd64}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
FRONTEND_DIR="$PROJECT_DIR/frontend"
BACKEND_DIR="$PROJECT_DIR/backend"
DIST_DIR="$PROJECT_DIR/dist"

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
VERSION_LDFLAG="-X shareme/backend/internal/buildinfo.Version=${APP_VERSION}"

build_macos_icns() {
    local out="$1"
    local src="$SCRIPT_DIR/windows/app-icon.png"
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

if [ ! -d "$FRONTEND_DIR/node_modules" ]; then
    npm --prefix "$FRONTEND_DIR" ci
fi
npm --prefix "$FRONTEND_DIR" run build
FRONTEND_INDEX="$BACKEND_DIR/cmd/shareme/frontend/dist/index.html"
if [ ! -f "$FRONTEND_INDEX" ]; then
    echo "Error: frontend build did not produce $FRONTEND_INDEX (check vite outDir)" >&2
    exit 1
fi

mkdir -p "$DIST_DIR/bin"

case "$PLATFORM" in
    windows/amd64)
        SYSO_TARGET="$BACKEND_DIR/cmd/shareme/rsrc_windows_amd64.syso"
        cp "$SCRIPT_DIR/windows/rsrc_windows_amd64.syso" "$SYSO_TARGET"
        cleanup() { rm -f "$SYSO_TARGET"; }
        trap cleanup EXIT

        (
            cd "$BACKEND_DIR"
            GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOTOOLCHAIN=auto \
                go build -tags "wails3 production" -trimpath -ldflags "-w -s -H windowsgui ${VERSION_LDFLAG}" \
                -o "$DIST_DIR/bin/shareme.exe" ./cmd/shareme
        )

        cleanup
        trap - EXIT
        echo "=== Build complete: dist/bin/shareme.exe ==="
        ;;
    windows/arm64)
        (
            cd "$BACKEND_DIR"
            GOOS=windows GOARCH=arm64 CGO_ENABLED=0 GOTOOLCHAIN=auto \
                go build -tags "wails3 production" -trimpath -ldflags "-w -s -H windowsgui ${VERSION_LDFLAG}" \
                -o "$DIST_DIR/bin/shareme.exe" ./cmd/shareme
        )
        echo "=== Build complete: dist/bin/shareme.exe ==="
        ;;
    linux/amd64|linux/arm64)
        arch="${PLATFORM##*/}"
        (
            cd "$BACKEND_DIR"
            GOOS=linux GOARCH="$arch" CGO_ENABLED=1 GOTOOLCHAIN=auto \
                go build -tags "wails3 production gtk3" -trimpath -ldflags "-w -s ${VERSION_LDFLAG}" \
                -o "$DIST_DIR/bin/shareme" ./cmd/shareme
        )
        echo "=== Build complete: dist/bin/shareme ==="
        ;;
    darwin/amd64|darwin/arm64)
        arch="${PLATFORM##*/}"
        mkdir -p "$DIST_DIR/bin"
        (
            cd "$BACKEND_DIR"
            GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 GOTOOLCHAIN=auto \
                go build -tags "wails3 production" -trimpath -ldflags "-w -s ${VERSION_LDFLAG}" \
                -o "$DIST_DIR/bin/shareme-darwin-${arch}" ./cmd/shareme
        )
        assemble_macos_app "$DIST_DIR/bin/shareme-darwin-${arch}"
        ;;
    darwin/universal)
        mkdir -p "$DIST_DIR/bin"
        for arch in amd64 arm64; do
            (
                cd "$BACKEND_DIR"
                GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 GOTOOLCHAIN=auto \
                    go build -tags "wails3 production" -trimpath -ldflags "-w -s ${VERSION_LDFLAG}" \
                    -o "$DIST_DIR/bin/shareme-darwin-${arch}" ./cmd/shareme
            )
        done
        lipo -create -output "$DIST_DIR/bin/shareme-darwin-universal" \
            "$DIST_DIR/bin/shareme-darwin-amd64" "$DIST_DIR/bin/shareme-darwin-arm64"
        assemble_macos_app "$DIST_DIR/bin/shareme-darwin-universal"
        ;;
    *)
        echo "Unsupported platform: $PLATFORM" >&2
        exit 1
        ;;
esac
