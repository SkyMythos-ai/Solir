# Solir Architecture Blueprint (`@solir/stave`)

## 1. Executive Summary

Solir is designed as a single-core, five-client local-first AI agent workbench that combines:
- A zero-SQLite, zero-CGO **Go control plane (`solird` / `slr`)** with causal event streaming, async approval pause/resume, Bearer/PQC device pairing, and signed IM webhooks.
- A shared **Rust native primitives workspace (`crates/`)** providing pure-Rust `redb` L2 storage, `iroh` 1.x decentralized P2P networking, NIST FIPS 203 (`ML-KEM-1024`) + `X25519` hybrid E2EE, NIST FIPS 204 (`ML-DSA-87`) + `Ed25519` TUF update verification, zero-loss PTY handover, and zero-TCC filesystem watching.
- A framework-agnostic **TypeScript client kernel (`@solir/stave`)** driving a thin **React 19 + React Compiler** shared canvas.
- A **Stave `NativeComponentRegistry` & Bidirectional Bridge** enabling thin native shells on macOS (SwiftUI Liquid Glass `sdk 27.2`), iOS (SwiftUI + `WKWebView`), Android (Jetpack Compose + `WebView`), and Windows/Linux (Tauri 2) to natively take over shell regions or mount inline same-layer components without duplicating any business logic.

---

## 2. System Topology

```text
┌────────────────────────────────────────────────────────────────────────────┐
│ 4 Native Client Shells (macOS Tier 1 Focus; Zero Standalone Browser Web)  │
│  • macOS (`apps/macos`): SwiftUI Floating Liquid Glass + 100% WKWebView   │
│  • Win/Linux (`apps/desktop`): Tauri 2 + Vibrancy/Mica + Raw Binary IPC   │
│  • iOS (`apps/ios`): SwiftUI + WKWebView + FaceID + Keychain + UniFFI     │
│  • Android (`apps/android`): Compose + WebView + Biometrics + Keystore    │
└───────────────────────────────────┬────────────────────────────────────────┘
                                    │ Stave NativeComponentRegistry & Bidirectional Bridge
┌───────────────────────────────────▼────────────────────────────────────────┐
│ Shared Client Core (`packages/stave` + `packages/ui-react`)               │
│  • Pure TS `IntentDispatcher` + modular controllers + `ObjectGraph` DI    │
│  • Per-instance `zustand/vanilla` store + block-level `useBlock(id)`      │
│  • `@hey-api/openapi-ts` REST SDK + `[u8 kind][u32 len][payload]` frames  │
└───────────────────────────────────┬────────────────────────────────────────┘
                                    │ Loopback HTTP/Binary Stream or Iroh P2P (PQC E2EE)
┌───────────────────────────────────▼────────────────────────────────────────┐
│ Go Control Plane (`solird` / `slr`)                                        │
│  • `internal/auth`       — Local Bearer token, 6-digit PQC pairing, CORS  │
│  • `internal/sessionlog` — Sharded JSONL + `bbolt` index + Zstd archive   │
│  • `internal/bus`        — Causal `{epoch, seq}` bus + binary wire frames │
│  • `internal/supervisor` — Async Run state machine + real approval resume │
│  • `internal/isolation`  — Ephemeral per-run agent config (`INV-12`)      │
│  • `internal/runtime`    — `agent-compat.json` monotonic capability cache │
│  • `internal/im`         — Signed Feishu/DingTalk/WeCom/Slack webhooks    │
│  • `internal/mcp`        — Git-tracked `.solir/tasks.json` task board     │
└────────────────────────────────────────────────────────────────────────────┘
```

---

## 3. Stave Native Component Registry, Bidirectional Bridge & Full-Bleed Canvas

Instead of maintaining multiple disconnected UI codebases or fighting platform chrome inside a web DOM, Solir splits shell chrome from canvas content through `packages/native-spec/src/component-registry.ts`:

1. **Host Registration**: At startup, each native shell injects `window.solirRegisteredComponents` listing the component IDs it owns natively (e.g., macOS registers `["solir.sidebar", "solir.toolbar", "solir.inspector", "solir.security-modal"]`, while Windows/Linux Tauri registers `[]` to use the full React 19 fallback inside its WebView).
2. **Full-Bleed 100% Canvas + Dynamic Safe Areas**: On macOS (`apps/macos`), the shared `WKWebView` fills 100% of the window edge-to-edge behind the floating macOS 27 Liquid Glass sidebar, top capsule bar, and right workbench. As native panes open, collapse, or resize, SwiftUI updates `--solir-safe-top`, `--solir-safe-left`, and `--solir-safe-right` CSS custom properties so `<main>` reflows smoothly while fixed modals (`⌘K` Spotlight, Settings) center cleanly across the full 100% viewport.
3. **Single Source of Truth**: Native controls never carry duplicated business logic. Every click dispatches a typed `AppIntent` via `window.solirDispatchIntent(...)` into `@solir/stave`, and `@solir/stave` pushes deduplicated `HostShellProjection` snapshots back to native SwiftUI/Compose state.

---

## 4. Zero-SQLite Storage & Causal Sync

```text
~/.solir/
├── meta/auth.json                      # 0600 local owner token & paired device hashes
├── sessions/<session-id>/
│   ├── summary.json                    # Lightweight sidebar summary (instant load)
│   ├── events.0001.jsonl               # Sharded append-only causal event log
│   ├── snapshot.json                   # Periodic checkpoint for fast tail-delta hydration
│   └── attachments/<sha256>            # Content-addressed >64 KiB offloaded blobs (`solir://`)
├── archive/<session-id>/
│   └── events.0001.jsonl.zst           # Cold sessions (>7 days) compressed with pure-Go Zstd
├── index/sessions.bbolt                # Derived pure-Go bbolt KV + inverted search index (rebuildable)
└── runs/<run-id>/ephemeral/            # Per-run isolated config destroyed on exit (`INV-12`)
```

---

## 5. Post-Quantum Security & Decentralized Networking

- **Zero-Cloud P2P (`INV-13`)**: Local LAN mDNS and `iroh` 1.x QUIC P2P work out of the box with `RelayMode::Disabled`, or optional self-hosted `deploy/byo-relay/` (`RelayMode::Custom`). No official Solir cloud account or relay is ever required.
- **Hybrid PQC E2EE**: Peer-to-peer payloads use `X25519` + NIST FIPS 203 `ML-KEM-1024` + `HKDF-SHA256` + `AES-256-GCM` in `crates/native-modules`.
- **Hybrid PQC Updates (`INV-11`)**: Desktop installers and mobile Web OTA bundles require BOTH classical `Ed25519` AND post-quantum NIST FIPS 204 `ML-DSA-87` signatures alongside TUF anti-rollback, manifest sequence monotonicity, timestamp freeze protection, SHA-512 snapshot binding, and exact-byte-length enforcement in `crates/pqc-updater`.
