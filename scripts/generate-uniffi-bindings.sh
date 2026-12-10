#!/usr/bin/env bash
set -euo pipefail

# Generates Mozilla UniFFI Swift (iOS) & Kotlin (Android) bindings from
# `crates/native-modules` and `crates/pqc-updater` (Research Blueprint §5.2 & §5.3).
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "[solir-uniffi] Building native-modules and pqc-updater cdylibs..."
cargo build -p native-modules -p pqc-updater

EXT="dylib"
if [[ "$(uname -s)" == "Linux" ]]; then
  EXT="so"
fi

SWIFT_OUT="$ROOT_DIR/apps/ios/Sources/SolirIOS/GeneratedUniFFI"
KOTLIN_OUT="$ROOT_DIR/apps/android/app/src/main/java/ai/solir/app/uniffi"
mkdir -p "$SWIFT_OUT" "$KOTLIN_OUT"

if command -v uniffi-bindgen >/dev/null 2>&1; then
  for crate in native_modules pqc_updater; do
    LIB="$ROOT_DIR/target/debug/lib${crate}.${EXT}"
    echo "[solir-uniffi] Generating Swift & Kotlin bindings for $crate..."
    uniffi-bindgen generate --library "$LIB" --language swift --out-dir "$SWIFT_OUT"
    uniffi-bindgen generate --library "$LIB" --language kotlin --out-dir "$KOTLIN_OUT"
  done
  echo "[solir-uniffi] Bindings generated under $SWIFT_OUT and $KOTLIN_OUT"
else
  echo "[solir-uniffi] Built cdylibs successfully. Install uniffi-bindgen CLI to emit Swift/Kotlin files:"
  echo "  cargo install uniffi_bindgen"
fi
