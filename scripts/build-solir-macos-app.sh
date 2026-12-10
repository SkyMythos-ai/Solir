#!/usr/bin/env bash
set -euo pipefail

# Builds Solir.app as a genuine macOS 26/27 Liquid Glass .app bundle (LC_BUILD_VERSION sdk=27.2)
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "[solir-macos] Building @solir/canvas production WebView bundle..."
pnpm --filter @solir/canvas build:embed

echo "[solir-macos] Building solird Go daemon..."
mkdir -p bin
go build -o bin/solird ./cmd/solird

echo "[solir-macos] Building Solir SwiftUI shell linked against macOS 27.2 SDK..."
(cd apps/macos && swift build)

APP_DIR="$ROOT_DIR/dist/Solir.app"
rm -rf "$APP_DIR"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

cp "$ROOT_DIR/apps/macos/.build/debug/Solir" "$APP_DIR/Contents/MacOS/Solir"
cp "$ROOT_DIR/bin/solird" "$APP_DIR/Contents/Resources/solird"
rm -rf "$APP_DIR/Contents/Resources/canvas-dist"
cp -R "$ROOT_DIR/apps/canvas/dist" "$APP_DIR/Contents/Resources/canvas-dist"

CUA_DRIVER_SRC="${CUA_DRIVER_BIN:-$(command -v cua-driver 2>/dev/null || echo "$HOME/.local/bin/cua-driver")}"
if [[ -x "$CUA_DRIVER_SRC" ]]; then
  echo "[solir-macos] Bundling embedded cua-driver from $CUA_DRIVER_SRC..."
  cp "$CUA_DRIVER_SRC" "$APP_DIR/Contents/Resources/cua-driver"
  chmod +x "$APP_DIR/Contents/Resources/cua-driver"
  codesign --force --sign - "$APP_DIR/Contents/Resources/cua-driver" >/dev/null 2>&1 || true
elif [[ "${SOLIR_REQUIRE_CUA_DRIVER:-0}" == "1" ]]; then
  echo "[solir-macos] ERROR: cua-driver binary not found (set CUA_DRIVER_BIN)" >&2
  exit 1
else
  echo "[solir-macos] WARNING: cua-driver not found; Computer Use will fall back to runtime PATH discovery"
fi

ACTOOL_BIN="$(xcrun --find actool 2>/dev/null || echo /Applications/Xcode.app/Contents/Developer/usr/bin/actool)"
if [[ -d "$ROOT_DIR/apps/macos/Resources/Assets.xcassets" && -x "$ACTOOL_BIN" ]]; then
  echo "[solir-macos] Compiling dual-appearance Assets.xcassets -> Assets.car..."
  "$ACTOOL_BIN" "$ROOT_DIR/apps/macos/Resources/Assets.xcassets" \
    --compile "$APP_DIR/Contents/Resources" \
    --platform macosx \
    --minimum-deployment-target 26.0 \
    --app-icon AppIcon \
    --output-partial-info-plist "$APP_DIR/Contents/Resources/.actool-partial.plist" >/dev/null
  rm -f "$APP_DIR/Contents/Resources/.actool-partial.plist"
fi
if [[ ! -f "$ROOT_DIR/apps/macos/Resources/AppIcon.icns" ]]; then
  echo "[solir-macos] ERROR: Missing apps/macos/Resources/AppIcon.icns" >&2
  exit 1
fi
cp "$ROOT_DIR/apps/macos/Resources/AppIcon.icns" "$APP_DIR/Contents/Resources/AppIcon.icns"
cp "$ROOT_DIR/apps/macos/Resources/AppIcon-Light.png" "$APP_DIR/Contents/Resources/AppIcon-Light.png"
cp "$ROOT_DIR/apps/macos/Resources/AppIcon-Dark.png" "$APP_DIR/Contents/Resources/AppIcon-Dark.png"

cat > "$APP_DIR/Contents/Info.plist" << 'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleDisplayName</key>
  <string>Solir</string>
  <key>CFBundleExecutable</key>
  <string>Solir</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIconName</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>ai.solir.macos</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Solir</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>1.0.0</string>
  <key>CFBundleVersion</key>
  <string>1</string>
  <key>LSMinimumSystemVersion</key>
  <string>26.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSPrincipalClass</key>
  <string>NSApplication</string>
  <key>UIDesignRequiresCompatibility</key>
  <false/>
</dict>
</plist>
EOF

codesign --force --deep --sign - "$APP_DIR" >/dev/null 2>&1 || true

echo "[solir-macos] Verifying LC_BUILD_VERSION (must show sdk >= 26.0):"
otool -l "$APP_DIR/Contents/MacOS/Solir" | grep -A5 LC_BUILD_VERSION
echo "[solir-macos] Built $APP_DIR"
