# Solir Desktop Shell (Tauri 2 — Windows, Linux & Cross-Platform)

- **macOS Primary Shell**: See [apps/macos/](../macos/) for the native SwiftUI macOS 26/27 Liquid Glass app (`dist/Solir.app`, built via `make run-macos-native`) using the Stave `SolirNativeComponentRegistry` over a 100% full-bleed `WKWebView`.
- **Windows (WebView2 + Mica) & Linux (GTK / WebKitGTK)**: Hosted by this Tauri 2 shell (`apps/desktop/src-tauri/`), embedding the production `@solir/canvas` (`apps/canvas/dist/`) bundle, managing the local `solird` sidecar lifecycle, and linking directly to `crates/native-modules` (`redb` + `iroh` 1.x + `X25519 + ML-KEM-1024`) and `crates/pqc-updater` (`TUF + Ed25519 + ML-DSA-87`).
- **Native Capabilities**: Window Vibrancy/Mica (`set_window_vibrancy`), native system tray, global shortcut (`CmdOrCtrl+Shift+S`), OS Keychain (`keyring`), Raw Binary IPC (`cache_get_raw` / `cache_put_raw`), `solir://` custom URI scheme, and `tauri-specta` TypeScript bindings.

## Run Locally

```bash
make run-tauri
```
