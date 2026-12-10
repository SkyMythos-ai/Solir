# Solir Verification Feature Map

Use this map during **Drive** to verify every affected user-facing flow and security invariant against the real runtime.

| Feature | Surface(s) | Owner Files | Verification Runbook |
| :--- | :--- | :--- | :--- |
| **Capability Tiering & 2-Tier Native Trust Matrix** | Mobile, Desktop, `solird` | `packages/native-spec/src/index.ts`, `internal/clef/trust_policy.go`, `apps/canvas/src/bootstrap/tauriNativeModules.ts` | [capability-tiering.md](./capability-tiering.md) |
| **Single-Custodian OS Keychain & `stdin` Secret Stream** | macOS, Tauri, `solird`, `@solir/stave` | `apps/macos/Sources/SolirMacOS/SolirKeychainVault.swift`, `apps/desktop/src-tauri/src/bridge.rs`, `cmd/solird/main.go`, `packages/stave/src/controllers/secretsController.ts` | [keychain-stdin-sync.md](./keychain-stdin-sync.md) |
| **Single-Channel macOS `solirBridge` & Zero-Port Bundle** | macOS `Solir.app` (`WKWebView` + SwiftUI) | `apps/macos/Sources/SolirMacOS/SolirDetailWebCanvas.swift`, `apps/canvas/src/bootstrap/macosNativeModules.ts`, `scripts/check-native-spec.mjs` | [single-bridge-macos.md](./single-bridge-macos.md) |
| **Dual-Boundary Sandbox & Opt-In Discovery** | `solird` (`Seatbelt` / `bwrap` / Proxy) | `internal/sandbox/{policy,driver_darwin,proxy}.go`, `internal/tools/scanner.go` | [sandbox-boundary.md](./sandbox-boundary.md) |
