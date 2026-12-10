# Code-to-Formal-Spec Ownership Map

Keep this table synchronized whenever state machines move or split.

## 1. Clef Control Plane, Approvals & Sandbox (`formal/clef/ClefSync.tla`)

| Formal Invariant / Property | Production Code Owner(s) | What Drift Looks Like |
| :--- | :--- | :--- |
| `CausalMonotonicity` | `internal/clef/gateway.go`, `packages/stave/src/clef/syncController.ts`, `proto/solir/clef/v1/wire.proto` | Allowing out-of-order `epoch`/`seq` deltas to overwrite newer state or resetting seq without bumping `daemonEpoch`. |
| `NoUnsignedApproval` | `internal/auth/signing.go`, `internal/clef/gateway.go`, `packages/stave/src/controllers/approvalController.ts` | Optimistically marking an approval `approved` in Stave before Ed25519 signature + `ServerApprovedStamp`, or reusing a single-use nonce. |
| `ProtectedPathsBlocked` | `internal/sandbox/policy.go`, `internal/sandbox/driver_darwin.go` | Allowing a grant on `~/.ssh`, `~/.aws`, `~/.kube`, `.env` (directly or via symlink / control-char bypass). |
| `EventualSync` (Liveness) | `internal/clef/gateway.go`, `packages/stave/src/clef/client.ts` | Dropping reconnect `SYNC_HELLO` / `SYNC_SNAPSHOT` recovery after transport restart. |
| *(Watchlist for next extension)* `TrustTierEnforcement` | `internal/clef/trust_policy.go`, `internal/clef/gateway.go` | Adding a new `ClefOp` without classifying it in `opTrustTiers` or permitting a remote/unpaired peer to invoke `TrustLocalHostOnly`. Currently enforced statically + by Go tests (`TestEveryClefOpHasExplicitTrustTier`, `TestAuthorizeOpEnforcesTwoTierNativeMatrix`). |

## 2. Cross-Surface i18n OTA & Orthogonal Clocks (`formal/i18n/SolirI18nOta.tla`, `SolirI18nProofs.lean`)

| Formal Invariant / Lean Theorem | Production Code Owner(s) | What Drift Looks Like |
| :--- | :--- | :--- |
| `Inv_NoIndexShiftOrOOB` / `append_only_preserves_key_indices` / `bundledTable_len` / `lookup_never_empty` | `scripts/generate-i18n.mjs`, `packages/i18n/`, `apps/desktop/src-tauri/src/i18n_gen.rs` | Reordering or deleting existing `SolirTextKey` enum indices instead of appending, breaking wire compatibility with native tables. |
| `Inv_NoStaleKvResurrection` / `hydrateColdStart_valid` / `native_upgrade_evicts_stale_kv` | `apps/desktop/src-tauri/src/i18n_store.rs`, `apps/macos/Sources/SolirMacOS/SolirI18nStore.swift` | Re-hydrating an older persisted redb/UserDefaults i18n cache after a newer native app binary ships. |
| `Inv_EpochAndSourceCoherence` / `stale_epoch_cannot_override_epoch_or_install_overlay` | `apps/desktop/src-tauri/src/i18n_store.rs`, `apps/canvas/src/bootstrap/nativeComponentBridge.ts` | Applying an OTA string overlay with a lower `ota_epoch` or mismatched `schema_prefix_hash`. |
| `Inv_LamportPrefBounds` / `older_pref_never_regresses_locale` / `applySync_preserves_valid` | `apps/desktop/src-tauri/src/i18n_store.rs`, `packages/stave/src/controllers/uiController.ts` | Letting a delayed higher-epoch OTA packet with an older `pref_seq` regress the user's chosen locale. |
| `Inv_SecuritySurfaceAlwaysDefined` / `Liveness_CrossSurfaceConvergence` | `packages/i18n/`, `internal/im/` | Allowing security/approval prompt strings to resolve empty or diverge across Web / macOS / Tauri / IM surfaces. |
