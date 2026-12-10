# Stave Architectural Invariants & Automated Enforcement (`INV-01` – `INV-13`)

Every invariant below is machine-verified by `pnpm check:stave`, `go test ./...`, `go run scripts/go-complexity-check.go`, and `cargo test --workspace`.

| ID | Invariant | Enforcement Mechanism |
| --- | --- | --- |
| **INV-01** | **Unidirectional Acyclic DAG & Zero Side-Effects in UI**: `packages/ui-react` never calls `fetch`, `WebSocket`, `localStorage`, or Tauri/Electron APIs directly, and never imports from `apps/*`. `packages/stave` is framework-agnostic (zero React imports). | `.dependency-cruiser.cjs` + `.oxlintrc.json` (`no-restricted-globals`, `import/no-cycle`) |
| **INV-02** | **Zero Global Mutable Singletons**: Every client instance constructs an isolated `StaveObjectGraph` and `zustand/vanilla` store via `createObjectGraph(...)`. | `packages/stave/src/di/objectGraph.ts` + Vitest isolation tests |
| **INV-03** | **Thin Device-Primitive `NativeModules`**: Native bridges expose only the 18 device primitives in `packages/native-spec` (including opaque `link` and hardware `trust`, zero domain RPCs). | `scripts/check-native-spec.mjs` + Rust `SUPPORTED_NATIVE_METHODS` guard |
| **INV-04** | **Serializable Exhaustive Intents**: All UI and native-shell interactions converge on strongly typed, JSON-serializable `AppIntent` records dispatched via exhaustive `IntentRegistry` maps. | TypeScript strict mode + `packages/stave/src/intents/` |
| **INV-05** | **Monotonic Causal Event Ordering & Idempotency**: Every persisted event receives strictly monotonic `{epoch, seq}`; duplicate `idempotencyKey` submissions deduplicate without rewriting history. | `internal/sessionlog/log_test.go` + `internal/bus/bus_test.go` |
| **INV-06** | **Deterministic UI Rendering (Zero `useEffect`, Timers, or `switch`)**: Product React components forbid `useEffect`, `useLayoutEffect`, `setTimeout`, `setInterval`, `requestAnimationFrame`, and `switch`. Async timers live in `StaveScheduler`; side-effectful DOM mounts use React 19 ref cleanups. | `.oxlintrc.json` + custom `scripts/oxlint-stave-plugin.mjs` (`stave/no-switch`) |
| **INV-07** | **Atomic Block Subscriptions (0 Historical Re-Renders)**: Each `StreamBlockRow` subscribes solely to its own `blockId` via `useBlock(blockId)` (`useSyncExternalStore`). Appending streaming tokens triggers 0 re-renders on historical blocks. | `packages/ui-react/src/__tests__/stave.profiler.test.tsx` (`React.Profiler` assertion) |
| **INV-08** | **Zero-Copy Large Payload Offloading (`solir://`)**: Payloads larger than 64 KiB are offloaded to content-addressed `attachments/<sha256>` files and referenced via `solir://attachments/<sessionId>/<sha256>` handles; desktop uses Raw Binary IPC (`ArrayBuffer`). | `internal/sessionlog/log_test.go` + `apps/desktop/src-tauri/src/lib.rs` |
| **INV-09** | **Dual-Signed Non-Optimistic Approvals (`TrustModule`)**: Approvals never unlock optimistically on the client; confirmation requires a device Keychain `Ed25519` signature + single-use nonce counter-signed by `solird`'s `Ed25519` `ServerApprovedStamp` on an isolated Layer 2 / biometric surface. | `internal/auth/signing.go` + `internal/clef/gateway.go` + `formal/clef/ClefSync.tla` |
| **INV-10** | **4-Native-Host Parity & Graceful Degradation**: All 16 universal `NativeBaseModules` stay synchronized across macOS, Windows/Linux, iOS, and Android, with desktop-only `file.*` (2 methods) cleanly gated on desktop hosts; production `@solir/canvas` fails closed outside a native host. | `scripts/check-native-spec.mjs` |
| **INV-11** | **Post-Quantum TUF Update Verification**: Software updates and mobile Web OTA bundles require BOTH `Ed25519` and NIST FIPS 204 `ML-DSA-87` signatures plus TUF anti-rollback, freeze, mix-and-match, and exact-size checks. | `crates/pqc-updater` unit tests (`cargo test -p pqc-updater`) |
| **INV-12** | **OS-Native Dual-Boundary Sandbox & Opt-In Host Discovery**: Agent runtimes and dotfiles execute inside an OS-native sandbox (`internal/sandbox`) with isolated `HOME`, immutable `ProtectedPaths`, embedded `NetworkProxy`, and zero silent host scanning before explicit `DiscoveryAccess` consent. | `internal/sandbox/driver_darwin_test.go` + `internal/tools/registry_test.go` + `formal/clef/ClefSync.tla` |
| **INV-13** | **Zero-Centralization P2P & BYO-Relay**: Local LAN mDNS and `iroh` 1.x P2P operate without any official Solir cloud account or server; enterprises can optionally deploy `deploy/byo-relay/`. | `crates/native-modules` unit tests + `/api/v1/stave/p2p/status` |

---

## Complexity & Code Hygiene Thresholds

- **TypeScript (`oxlint --deny-warnings`)**: Cyclomatic complexity `<= 10`, nesting depth `<= 3`, parameters `<= 4`, lines per function `<= 95`, lines per file `<= 260`, zero `any`, zero circular imports.
- **Go (`scripts/go-complexity-check.go`)**: McCabe cyclomatic complexity `<= 12`, lines per function `<= 95` across all Solir control-plane packages.
- **Production Bundle (`scripts/check-prod-no-dev-glass.mjs`)**: Verifies 0 KB of dev-only WebGL2 liquid-glass code ships inside `apps/canvas/dist/`.
