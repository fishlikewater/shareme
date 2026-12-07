#!/usr/bin/env bash
set -euo pipefail

# Unified build script for shareme -- builds the desktop app and packages for release.
#
# Two modes:
#   - All-targets mode (default): builds desktop for --platforms and packages them.
#     Use for local release prep.
#   - Single-platform CI mode (--platform): builds desktop + package for one platform only.
#     Use in GitHub Actions matrix jobs.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

SKIP_PACKAGE=false
DESKTOP_PLATFORMS=""
CI_PLATFORM=""

case "$(uname -s)" in
    Darwin) DEFAULT_PLATFORM="darwin/universal" ;;
    Linux)  DEFAULT_PLATFORM="linux/amd64" ;;
    *)      DEFAULT_PLATFORM="linux/amd64" ;;
esac

usage() {
    echo "Usage: $0 [options]"
    echo ""
    echo "CI mode (single platform):"
    echo "  --platform <p>     Build desktop + package for one platform"
    echo "                     Values: linux/amd64, linux/arm64,"
    echo "                             darwin/amd64, darwin/arm64, darwin/universal"
    echo "                     (Windows 发布由 scripts/build.ps1 构建安装包)"
    echo ""
    echo "All-targets mode (default):"
    echo "  --no-package       Skip packaging"
    echo "  --platforms <list> Comma-separated platforms (default: $DEFAULT_PLATFORM)"
    echo "  --help             Show this help"
    echo ""
    echo "Examples:"
    echo "  $0                                    # Local: build and package"
    echo "  $0 --platform linux/amd64             # CI: single platform"
    echo "  $0 --platform darwin/universal --no-package"
    exit 0
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --platform)    CI_PLATFORM="$2"; shift ;;
        --no-package)  SKIP_PACKAGE=true ;;
        --platforms)   DESKTOP_PLATFORMS="$2"; shift ;;
        --help)        usage ;;
        *)             echo "Unknown option: $1"; usage ;;
    esac
    shift
done

# --- All-targets mode ---
DESKTOP_PLATFORMS="${DESKTOP_PLATFORMS:-$DEFAULT_PLATFORM}"

build_desktop() {
    local platform="$1"
    echo ""
    echo "=== Building desktop for $platform ==="
    bash "$SCRIPT_DIR/build-desktop.sh" "$platform"
}

resolve_version() {
    local v
    v="$(git -C "$PROJECT_DIR" describe --tags --abbrev=0 2>/dev/null || true)"
    v="${v#v}"
    if [ -z "$v" ]; then
        v="0.0.0"
    fi
    echo "$v"
}

package_linux_deb() {
    local platform="$1" name="$2"
    local arch="${platform##*/}"
    local version stage deb
    version="$(resolve_version)"
    stage="$PROJECT_DIR/dist/package/$name-deb"
    deb="$PROJECT_DIR/dist/release/$name.deb"

    if [ ! -e "$PROJECT_DIR/dist/bin/shareme" ]; then
        echo "Error: desktop artifact not found: dist/bin/shareme" >&2
        exit 1
    fi

    rm -rf "$stage"
    mkdir -p "$stage/DEBIAN" "$stage/usr/bin" \
        "$stage/usr/share/applications" "$stage/usr/share/icons/hicolor/512x512/apps"
    cp "$PROJECT_DIR/dist/bin/shareme" "$stage/usr/bin/shareme"
    chmod 755 "$stage/usr/bin/shareme"
    cp "$SCRIPT_DIR/linux/shareme.desktop" "$stage/usr/share/applications/shareme.desktop"
    cp "$SCRIPT_DIR/linux/shareme.png" "$stage/usr/share/icons/hicolor/512x512/apps/shareme.png"

    cat > "$stage/DEBIAN/control" <<EOF
Package: shareme
Version: $version
Architecture: $arch
Maintainer: shareme
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Section: net
Priority: optional
Description: shareme 局域网消息与文件传输
 局域网内点对点消息与文件传输的桌面应用。
EOF

    echo "Packaging $deb ..."
    dpkg-deb --build --root-owner-group "$stage" "$deb"
    echo "Package created: $deb"
}

package_macos() {
    local pkg_dir="$1" release_dir="$2" name="$3"
    local zip_path="$release_dir/$name.zip"
    local dmg_path="$release_dir/$name.dmg"
    local installer_path="$release_dir/$name.pkg"

    echo "Packaging $zip_path ..."
    rm -f "$zip_path"
    ditto -c -k --sequesterRsrc "$pkg_dir" "$zip_path"
    echo "Package created: $zip_path"

    echo "Packaging $dmg_path ..."
    rm -f "$dmg_path"
    hdiutil create -volname "shareme" -srcfolder "$pkg_dir" -ov -format UDZO "$dmg_path"
    echo "Package created: $dmg_path"

    echo "Packaging $installer_path ..."
    rm -f "$installer_path"
    # .pkg 安装器：双击引导安装到 /Applications。zip 仍是自动更新的安装资产，
    # pkg 只作为发布产物供首次安装使用。cp -R 带出的来源扩展属性一并清除，
    # 避免 provenance 等杂项 xattr 混入 Payload。
    xattr -cr "$pkg_dir" 2>/dev/null || true
    # 禁用 bundle 重定位：pkgbuild 默认允许安装器把 app 改装到 LaunchServices
    # 中已注册的同 bundle id 旧副本位置（用户先从 zip 手动运行过 app 时必然
    # 存在），导致 /Applications 下看不到应用。固定安装到 install-location。
    component_plist="$pkg_dir.component.plist"
    pkgbuild --analyze --root "$pkg_dir" "$component_plist" >/dev/null
    index=0
    while /usr/libexec/PlistBuddy -c "Print :$index" "$component_plist" >/dev/null 2>&1; do
        /usr/libexec/PlistBuddy \
            -c "Set :$index:BundleIsRelocatable false" "$component_plist" 2>/dev/null ||
            /usr/libexec/PlistBuddy -c "Add :$index:BundleIsRelocatable bool false" "$component_plist"
        index=$((index + 1))
    done
    pkgbuild --root "$pkg_dir" --component-plist "$component_plist" \
        --identifier "com.shareme.desktop" \
        --version "$(resolve_version)" \
        --install-location "/Applications" \
        "$installer_path" >/dev/null
    rm -f "$component_plist"
    # 打包后自检：PackageInfo 若残留非空 relocate 条目，安装器会把 app 重定向
    # 到 LaunchServices 里的旧副本位置（/Applications 看不到应用）。PackageInfo
    # 根标签非标准 plist，用结构化 grep 而非 PlistBuddy 检测。
    verify_dir="$(mktemp -d)"
    if pkgutil --expand "$installer_path" "$verify_dir/pkg" >/dev/null 2>&1 &&
        tr -d ' \t\n' < "$verify_dir/pkg/PackageInfo" | grep -q "<relocate><bundle"; then
        rm -rf "$verify_dir"
        echo "Error: pkg 仍包含 relocate 条目，安装会被重定向到旧位置" >&2
        exit 1
    fi
    rm -rf "$verify_dir"
    echo "Package created: $installer_path"
}

package_platform() {
    local platform="$1"

    local name ext desktop
    case "$platform" in
        linux/amd64)   name="shareme-linux-amd64";   ext=".tar.gz"; desktop="dist/bin/shareme" ;;
        linux/arm64)   name="shareme-linux-arm64";   ext=".tar.gz"; desktop="dist/bin/shareme" ;;
        darwin/amd64)  name="shareme-darwin-amd64";  ext=".zip";    desktop="dist/bin/shareme.app" ;;
        darwin/arm64)  name="shareme-darwin-arm64";  ext=".zip";    desktop="dist/bin/shareme.app" ;;
        darwin/universal) name="shareme-darwin-universal"; ext=".zip"; desktop="dist/bin/shareme.app" ;;
        *)
            echo "Error: unknown platform for packaging: $platform" >&2
            exit 1
            ;;
    esac

    local release_dir="$PROJECT_DIR/dist/release"
    local pkg_dir="$PROJECT_DIR/dist/package/$name"

    mkdir -p "$release_dir" "$pkg_dir"

    if [ -e "$PROJECT_DIR/$desktop" ]; then
        cp -R "$PROJECT_DIR/$desktop" "$pkg_dir/"
    else
        echo "Error: desktop artifact not found: $desktop" >&2
        exit 1
    fi

    local archive="$release_dir/$name$ext"

    case "$platform" in
        linux/*)
            echo "Packaging $archive ..."
            tar -czf "$archive" -C "$pkg_dir" .
            echo "Package created: $archive"
            package_linux_deb "$platform" "$name"
            ;;
        darwin/*)
            package_macos "$pkg_dir" "$release_dir" "$name"
            ;;
        *)
            echo "Packaging $archive ..."
            (cd "$pkg_dir" && zip -qr "$archive" .)
            echo "Package created: $archive"
            ;;
    esac
}

# --- CI mode ---
if [ -n "$CI_PLATFORM" ]; then
    case "$CI_PLATFORM" in
        windows/*)
            echo "Error: Windows 发布请使用 scripts/build.ps1（Inno Setup 安装包 shareme-setup-<version>.exe），build.sh 不处理 Windows 平台" >&2
            exit 1
            ;;
    esac
    echo ""
    echo "========== CI Build: $CI_PLATFORM =========="

    # Desktop
    echo ""
    echo "--- Desktop ---"
    bash "$SCRIPT_DIR/build-desktop.sh" "$CI_PLATFORM"

    # Package
    if ! $SKIP_PACKAGE; then
        echo ""
        echo "--- Package ---"
        package_platform "$CI_PLATFORM"
    fi

    echo ""
    echo "========== Done: dist/release/ =========="
    exit 0
fi

# --- Main (all-targets) ---

IFS=',' read -ra platforms <<< "$DESKTOP_PLATFORMS"

echo ""
echo "========== Building Desktop =========="
for p in "${platforms[@]}"; do
    p="${p#"${p%%[![:space:]]*}"}"
    p="${p%"${p##*[![:space:]]}"}"
    [ -n "$p" ] && build_desktop "$p"
done

if ! $SKIP_PACKAGE; then
    echo ""
    echo "========== Packaging =========="
    for p in "${platforms[@]}"; do
        p="${p#"${p%%[![:space:]]*}"}"
        p="${p%"${p##*[![:space:]]}"}"
        [ -n "$p" ] && package_platform "$p"
    done
    echo ""
    echo "========== Release assets in dist/release/ =========="
fi

