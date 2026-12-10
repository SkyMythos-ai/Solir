# Solir `Stave` × `Clef` Architecture Blueprint

## 1. Overview

Solir unifies its native clients (macOS Tier 1 flagship; Windows/Linux Tauri, iOS, and Android compiled skeletons) around two complementary layers, with **zero standalone browser Web surface** and **zero HTTP/WS control-plane ports**:

- **`Stave` (`@solir/stave`)**: The shared, framework-agnostic TypeScript client kernel that owns all UI state, intents (`INV-04`), atomic block projections (`INV-07`), and offline handle caches (`INV-08`).
- **`Clef` (`proto/solir/clef/v1/*.proto` + `internal/clef`)**: The single Protobuf wire protocol, local gateway, cryptographic trust boundary (`INV-09`), and OS-native sandbox control plane (`INV-12`).

All legacy split HTTP/SSE routes have been removed in favor of one full-duplex binary wire format (`[u8 kind][u32 big-endian len][payload]`).

---

## 2. Native Device Primitives (`@solir/native-spec`, 18 Zero-Business Methods)

Native shells implement zero domain RPCs (`INV-03`). All 4 native platforms expose the 16 mandatory `NativeBaseModules` (`cache`, `storage`, `hostUI`, `link`, `secureStorage`, `trust`), and desktop hosts add the 2 desktop-only `file` primitives (18 total), verified by `scripts/check-native-spec.mjs`:

| Module | Methods | Responsibility |
| :--- | :--- | :--- |
| `cache` | `get`, `put`, `evict` | `redb` ACID L2 offline blob cache (`INV-08`) |
| `storage` | `getString`, `setString`, `remove` | Local preferences & locale persistence |
| `file` | `pickDirectory`, `openInHost` | OS file pickers & host reveal |
| `secureStorage` | `hasKey`, `setSecret`, `deleteSecret` | OS Keychain / Credential Manager / Keystore |
| `hostUI` | `setColorScheme`, `copyToClipboard`, `notify` | Native theme, clipboard, OS notifications |
| `link` | `send`, `onFrame` | Opaque binary frame relay (0600 Unix socket / Named Pipe / Iroh PQC) |
| `trust` | `publicKey`, `authorize` | Hardware/Keychain `Ed25519` signing + Layer 2 sheet / TouchID / FaceID |

---

## 3. Clef Binary Wire Protocol

Every frame uses a 5-byte big-endian header `[u8 kind][u32 len][payload]` (max 16 MiB):

| Kind | Hex | Encoding | Purpose |
| :--- | :---: | :--- | :--- |
| `HEARTBEAT` | `0x05` | Empty | Liveness ping/pong |
| `RPC_REQ` | `0x10` | Protobuf `RpcRequest` | Bidirectional RPC (client→kernel ops & kernel→client `APPROVAL_REQUEST`) |
| `RPC_RES` | `0x11` | Protobuf `RpcResponse` | Correlated RPC reply |
| `SYNC_HELLO` | `0x20` | Protobuf `SyncHello` | Topic cursors `(epoch, last_seq)` + device public key |
| `SYNC_DELTA` | `0x21` | Protobuf `SyncDelta` | Monotonic causal state deltas (`TURN_*`, `ITEM_*`, `APPROVAL_UPDATED`, `SANDBOX_UPDATED`, `TOOL_LOG`) |
| `SYNC_SNAPSHOT` | `0x22` | Protobuf `SyncSnapshot` | Full topic hydration on epoch jump or ring overflow |
| `BLOB_CHUNK` | `0x30` | Raw `[u16 idLen][id][bytes]` | Zero-JSON offloaded blobs > 64 KiB (`solir://blob/<sha256>`) |
| `PTY_CHUNK` | `0x31` | Raw `[u16 idLen][id][bytes]` | Reserved zero-JSON terminal byte stream |

---

## 4. Zero-Port Desktop Transport & `ExitWithParent`

`solird` operates strictly with zero HTTP/WS listening ports (`--socket <path> --handshake-stdin`, defaulting to `<SOLIR_HOME>/run/solird.sock`):
1. The native shell writes a single JSON line (`{ bootSecret, devicePubKey, hostName }`) to `solird` stdin (never passed via CLI flags).
2. `solird` binds the socket, sets `0600` permissions, emits a single-line JSON ready banner on stdout, and monitors stdin for EOF.
3. If the desktop shell exits or crashes (`kill -9`), stdin hits EOF and `solird` immediately cleans up child agent process groups and removes its socket file.
4. For local React canvas UI iteration, `pnpm dev` launches Vite HMR against a tree-shaken dev-only mock host (`@solir/dev-host-modules`, 0 bytes in `apps/canvas/dist`).

---

## 5. Dual-Boundary OS Sandbox & Opt-In Tool Discovery

### Relocatable 3-Layer `<SandboxRoot>`
- Default OS location: `~/Library/Application Support/Solir/sandbox` (macOS), `%LOCALAPPDATA%\Solir\sandbox` (Windows), `${XDG_DATA_HOME:-~/.local/share}/solir/sandbox` (Linux). Relocatable anytime via `CLEF_OP_SANDBOX_MOVE_ROOT`.
- Internal layout:
  - `bin/` — Solir-managed CLI binaries
  - `profiles/<default|work>/home/` — Isolated virtual `HOME` & `XDG_*` (zero host dotfile pollution; supports standalone login or user-confirmed one-time auth copy-import)
  - `sessions/<id>/{config,tmp,artifacts}/` — Per-session ephemeral workspace destroyed on session deletion

### Scoped Host Access & Live Approval Capsules
- **OS-Native Drivers (`internal/sandbox`)**: macOS Seatbelt (`sandbox-exec`), Linux `bubblewrap`, Windows Restricted Token, behind a pluggable `SandboxDriver` interface (microVM slot reserved).
- **Path Grants**: R/W authorized workspace directories + explicit R/O reference folders + immutable `ProtectedPaths` (`~/.ssh`, `~/.aws`, `~/.kube`, `~/.gnupg`, `~/Desktop`, `~/Documents`, `~/Downloads`, `~/Library/Keychains`, `.env`, `*.pem`, host `~/.claude`/`~/.codex`).
- **Embedded `NetworkProxy`**: Blocks direct external sockets inside the sandbox; passes default LLM/registry domains silently; pauses unknown domains live on the single `CONNECT` goroutine and issues reverse `APPROVAL_REQUEST` (`ONCE` / `PROJECT` / `DENY`) without killing the agent.
- **Opt-In Discovery (`DiscoveryAccess`)**: Zero silent host scanning on startup. Host `PATH` / `mise` shims and CLI login checks run only after explicit user consent, paired with custom binary path overrides and a `mise`-inspired declarative `ToolRegistry`.

---

## 6. Formal Verification

`formal/clef/ClefSync.tla` verifies with TLC:
- `CausalMonotonicity`
- `NoUnsignedApproval` (`INV-09`)
- `ProtectedPathsBlocked` (`INV-12` + `DiscoveryAccess`)
- `EventualSync` (temporal liveness)
