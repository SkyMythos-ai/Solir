# Feature: Single-Channel macOS `solirBridge` & Zero-Port App Bundle

## Expected Invariants
1. **Single `WKScriptMessageHandler`**: `SolirDetailWebCanvas.swift` registers **exactly 1** handler named `"solirBridge"`, multiplexing `"link"`, `"native"`, and `"component"` envelopes. Zero legacy references to `solirLink`, `solirTrust`, or `solirComponentBridge` exist in `apps/macos/Sources/`.
2. **Real 18/18 Native Implementations**: Every `NATIVE_SPEC_METHODS` case in `SolirDetailWebCanvas.swift` invokes real macOS APIs (`SolirKeychainVault` + `sidecar.syncSecrets`, `NSOpenPanel`, `NSWorkspace`, `LAContext` TouchID, `NSApp.appearance`, `NSPasteboard`, `UserDefaults`, `SolirMacOSBlobCache`).
3. **Zero Control-Plane TCP Ports**: `Solir.app` serves embedded `web-static` over custom `solir://app/*` `WKURLSchemeHandler` and speaks to `solird` strictly over a `0600` Unix socket (the only loopback TCP listener in `solird` is the ephemeral `127.0.0.1:0` sandbox egress `NetworkProxy`).

## How to Drive & Prove
1. Static single-channel & 18-branch proof:
   ```bash
   node scripts/check-native-spec.mjs
   ```
2. Build & inspect macOS `.app` bundle (verifies executable is named `Solir` and links against SDK >= 26.0):
   ```bash
   ./scripts/build-solir-macos-app.sh
   ```
3. Optional interactive native UI drive (when modifying SwiftUI chrome or `solirBridge`):
   - Launch `open dist/Solir.app`, drive via `cua-driver`, save screenshot into `.solir-verify-evidence/<run-id>/macos-app.png`, and confirm `lsof -nP -iTCP -sTCP:LISTEN` shows 0 TCP ports for `Solir` and 0 non-loopback / control-plane ports for its child `solird`.
