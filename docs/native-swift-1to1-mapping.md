# Five-Client Native Parity & Stave Component Registry Guide

Solir achieves native OS feel with 90–95% shared UI code by separating **device primitives (`NativeModules`)** from **pluggable native UI regions (`NativeComponentRegistry`)**.

---

## 1. Single-Source `NativeModules` (14 Device Primitives)

Defined in `packages/native-spec/src/index.ts` and verified across all 5 platforms by `scripts/check-native-spec.mjs`:

| Module | Methods | Desktop (Tauri 2) | macOS / iOS (Swift) | Android (Kotlin) | Web |
| --- | --- | --- | --- | --- | --- |
| `cache` | `get`, `put`, `evict` | Raw Binary IPC + `redb` | `WKURLSchemeHandler` + UniFFI `redb` | `WebMessageCompat.TYPE_ARRAY_BUFFER` + UniFFI | In-memory LRU |
| `storage` | `getString`, `setString`, `remove` | Rust `redb` L2 KV | UniFFI `redb` | UniFFI `redb` | `localStorage` |
| `file` | `pickDirectory`, `openInHost` | Tauri host commands | AppKit / UIDocumentPicker | Storage Access Framework | No-op / File API |
| `secureStorage` | `hasKey`, `setSecret`, `deleteSecret` | OS Keychain (`keyring`) | Security Keychain | `AndroidKeyStore` AES-GCM | Session memory |
| `hostUI` | `setColorScheme`, `copyToClipboard`, `notify` | `window.set_theme` + tray | `NSApp.appearance` + Haptics | Compose theme + Haptics | `<meta color-scheme>` |

---

## 2. Stave `NativeComponentRegistry` & Bidirectional Bridge

Defined in `packages/native-spec/src/component-registry.ts` and consumed via `<NativeComponentSlot />` in `packages/ui-react/src/primitives/NativeComponentRegistry.tsx`:

| Component ID | Slot Mode | macOS (`apps/macos`) | iOS (`apps/ios`) | Android (`apps/android`) | Win/Linux (`apps/desktop`) & Web |
| --- | --- | --- | --- | --- | --- |
| `solir.sidebar` | `region` | Floating macOS 27 Liquid Glass pane | Native Navigation drawer | Compose navigation | React 19 `SidebarContent` |
| `solir.toolbar` | `region` | Floating `GlassEffectContainer` capsules | Native `.toolbar` | Compose TopBar | React 19 `TopGlassBar` |
| `solir.inspector` | `region` | Floating Liquid Glass workbench pane | Native `.sheet` | Compose BottomSheet | React 19 `WorkbenchPanel` |
| `solir.security-modal` | `region` | Native opaque Layer 2 `.sheet` | FaceID-gated `.sheet` | Biometric `ModalBottomSheet` | Isolated Radix `AlertDialog` |
| `solir.composer` | `inline` | Optional same-layer native mount | Optional same-layer mount | Optional same-layer mount | React 19 `ComposerDock` |
| `solir.terminal` | `inline` | Optional same-layer native PTY view | Optional same-layer mount | Optional same-layer mount | React 19 terminal view |

### Bidirectional Flow
1. Native shells register their owned IDs via `window.solirRegisteredComponents`.
2. On macOS (`apps/macos`), the shared `WKWebView` fills 100% of the window while SwiftUI pushes dynamic safe-area insets (`--solir-safe-top`, `--solir-safe-left`, `--solir-safe-right`) as native floating panes open or collapse.
3. Native controls dispatch typed `AppIntent` payloads via `window.solirDispatchIntent(...)`, and `@solir/stave` pushes deduplicated `HostShellProjection` snapshots back through `solirComponentBridge`.

---

## 3. Generating Mobile UniFFI Bindings

```bash
./scripts/generate-uniffi-bindings.sh
```

This compiles `crates/native-modules` and `crates/pqc-updater` as dynamic libraries and emits Swift (`apps/ios/Sources/SolirIOS/GeneratedUniFFI`) and Kotlin (`apps/android/app/src/main/java/ai/solir/app/uniffi`) bindings when `uniffi-bindgen` is installed.
