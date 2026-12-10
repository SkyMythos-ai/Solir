---
name: verify-solir
description: >-
  Live end-to-end verification runbook for Solir (zero-port solird UDS daemon,
  @solir/canvas WebView bundle, macOS Solir.app single-channel solirBridge, and dual-boundary sandbox). Use before
  shipping or claiming a Solir feature, bridge change, trust policy, or sandbox fix works:
  follows the pstack 6-section contract (Launch, Doctor, Drive, Evidence, Cleanup, Helpers)
  and preserves timestamped proof artifacts on disk.
---

# Verify Solir (Live Proof Skill)

Do not declare a Solir change done because unit tests compiled. Launch the real surfaces,
drive the affected user flows from [features/README.md](./features/README.md), capture
timestamped evidence under `.solir-verify-evidence/<run-id>/`, and clean up every process
and temporary socket without deleting the evidence directory.

## 1. Launch

Choose the surface(s) affected by the change:

* **Headless Native-Host Sidecar (`solird` Zero-Port UDS Mode — Primary)**:
  Build and launch via the live probe helper (spawns `bin/solird --socket <tmp.sock> --handshake-stdin`
  inside an isolated `SOLIR_HOME` and waits for the JSON `readyBanner` on `stdout`):
  ```bash
  go build -o bin/solird ./cmd/solird
  bash .agents/skills/verify-solir/scripts/prove-solird-live.sh
  ```
* **Native macOS Desktop App (`dist/Solir.app`, Zero TCP Ports — Tier 1 Primary Surface)**:
  ```bash
  ./scripts/build-solir-macos-app.sh
  open dist/Solir.app
  ```
* **Local UI Dev Preview (`vite dev` only, mock host — never shipped to prod)**:
  ```bash
  pnpm dev
  ```

## 2. Doctor

Run the deterministic pre-flight check before driving any feature:

```bash
bash .agents/skills/verify-solir/scripts/doctor.sh
```

Doctor verifies:
1. `solird --version` runs cleanly (builds `bin/solird` if missing).
2. `node scripts/check-native-spec.mjs` passes (18/18 desktop real dispatch, 16/16 truthful mobile, macOS single-channel `solirBridge`, 18/18 `@solir/stave` consumption).
3. `go run scripts/solir-go-guard.go` passes (0 `//nolint`, 0 `os/exec` escapes, 0 silent discards).
4. Production native canvas bundle (`apps/canvas/dist/assets`) passes `check-prod-no-dev-glass.mjs` (0 KB WebGL2) and `check-prod-no-mock.mjs` (0 bytes `MockLink` / dev host).
5. On macOS, `dist/Solir.app` (if built) links against SDK >= 26.0 via `otool -l`.

## 3. Drive

Consult [features/README.md](./features/README.md) and drive every feature touched by your change:

* **Live Daemon, Trust Matrix & Private `stdin` Secret Stream** — run:
  ```bash
  bash .agents/skills/verify-solir/scripts/prove-solird-live.sh
  ```
  This drives a real `bin/solird` binary end-to-end:
  1. Verifies `0600` Unix socket permissions and **zero control-plane / non-loopback TCP ports** on the UDS sidecar PID (at most 1 loopback-only ephemeral `127.0.0.1:<port>` for the embedded sandbox `NetworkProxy`).
  2. Sends Line 1 `stdinHandshake` with initial secrets, then streams a live NDJSON `secrets.sync` update over `stdin`.
  3. Runs the live Go 2-tier trust matrix, stdin secrets pipeline, and Darwin Seatbelt tests (`TestAuthorizeOpEnforcesTwoTierNativeMatrix`, `TestGatewayRejectsRemoteLocalHostOpsAndSyncsHostSecrets`, `TestSolirdUnixSocketHandshakeAndExitWithParent`, `TestDarwinSeatbeltEnforcesDualBoundaryIsolation`).
  4. Closes the parent `stdin` pipe and asserts `solird` terminates promptly (`ExitWithParent`) with zero orphan processes.
* **macOS Native Shell (`Solir.app`)** — drive via `cua-driver` when UI/SwiftUI chrome or `solirBridge` behavior changes; confirm `dist/Solir.app/Contents/MacOS/Solir` runs as `Solir` and `lsof -nP -iTCP -sTCP:LISTEN` shows **0 listening sockets** for `Solir` and 0 HTTP/WS/control-plane sockets for its child `solird`.

## 4. Evidence

Every verification run writes immutable proof files to:

```text
.solir-verify-evidence/<YYYYMMDD-HHMMSS>-<pid>/
├── doctor.log               # Full Doctor check output
├── ready-banner.json        # Real stdout readyBanner from bin/solird
├── uds-checks.log           # Socket mode (0600), zero-TCP lsof proof, stdin secrets.sync, ExitWithParent timing
├── trust-and-sandbox.log    # Real Seatbelt / trust-policy / handshake-stdin test output
└── summary.json             # Machine-readable PASS/FAIL ledger with timestamps
```

For UI runs, save screenshots into the same run directory (`web-*.png` / `macos-*.png`).
Never claim verification succeeded without citing the exact run directory and checking `summary.json` shows `"status": "PASS"`.

## 5. Cleanup

* `prove-solird-live.sh` uses a `trap cleanup EXIT` handler that closes the `stdin` FD, kills any stray child PID, and removes its temporary `SOLIR_HOME` and `.sock` file.
* For manual `solird` / `Solir.app` sessions, stop the daemon (`kill <pid>`) and confirm `pgrep -f "solir-verify-"` returns empty.
* **Iron Rule**: Cleanup MUST destroy temporary processes, sockets, and scratch homes, and **MUST NEVER delete `.solir-verify-evidence/<run-id>/`**.

## 6. Helpers & Maintenance Loop

* [scripts/doctor.sh](./scripts/doctor.sh) — Pre-flight environment, binary, and anti-hollowing check.
* [scripts/prove-solird-live.sh](./scripts/prove-solird-live.sh) — Automated Launch → Doctor → Drive → Evidence → Cleanup proof runner.
* [features/README.md](./features/README.md) — Feature map indexing all user-facing and security-boundary flows.

### Maintaining This Skill (Anti-Drift)

Whenever you change `cmd/solird` CLI flags, `proto/solir/clef/v1/` RPCs, `NativeModules` methods, or macOS `solirBridge` envelopes:
1. Update the affected file in `features/` immediately in the same PR.
2. Re-run `bash .agents/skills/verify-solir/scripts/prove-solird-live.sh` to prove the updated skill itself passes end-to-end before finishing.
