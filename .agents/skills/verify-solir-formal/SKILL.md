---
name: verify-solir-formal
description: >-
  Formal verification and anti-drift maintenance skill for Solir's TLA+ specifications
  (ClefSync.tla, SolirI18nOta.tla) and Lean 4 proofs (SolirI18nProofs.lean). Use whenever
  modifying Clef RPC ordering, Ed25519 approval signing, 3-tier trust policy, sandbox
  protected paths, or cross-surface i18n OTA/clock synchronization so specs never drift
  into proving code that no longer exists.
---

# Verify Solir Formal (Model-to-Code Grounding & Anti-Drift)

Unit tests check the cases a human remembered to write; TLA+ and Lean 4 exhaustively check
every reachable state in the model. The single biggest failure mode of formal verification is
**spec drift**: changing production Go/TS/Rust state machines while leaving old `.tla`/`.lean`
files green against behavior that no longer exists.

## 1. When to Activate

Activate this skill BEFORE finishing any change touching:
* **Clef Control Plane & Trust**: `internal/clef/{gateway,trust_policy,middleware}.go`, `internal/auth/signing.go`, `packages/stave/src/clef/{client,syncController}.ts`, `proto/solir/clef/v1/{wire,approvals,ops}.proto`
* **Sandbox Boundary**: `internal/sandbox/{policy,driver_darwin,driver_linux,proxy}.go`
* **Cross-Surface i18n OTA & Orthogonal Clocks**: `packages/i18n/`, `apps/desktop/src-tauri/src/i18n_store.rs`, `apps/macos/Sources/SolirMacOS/SolirI18nStore.swift`, `scripts/generate-i18n.mjs`

## 2. Anti-Drift Audit (Before Running Checkers)

Read [references/code-to-spec-map.md](./references/code-to-spec-map.md) and answer three questions for every modified symbol:
1. **Did a state transition or guard condition change?** (e.g., new `ClefOp` trust tier, new approval status, new protected path category, new i18n clock field)
2. **Does the corresponding `.tla` action or `.lean` definition still faithfully model the production code?**
   * If NO: update the `.tla` / `.lean` model and its invariants FIRST so the model reflects reality, not history.
3. **Should a new security invariant be encoded?** (e.g., `TrustTierEnforcement` whenever transport privilege boundaries expand).

## 3. Run Formal Checkers

Execute the unified Make target:

```bash
make check-formal
```

What this runs:
1. **TLC on `formal/clef/ClefSync.tla`** (`ClefSync.cfg`):
   * Invariants: `TypeOK`, `CausalMonotonicity`, `NoUnsignedApproval`, `ProtectedPathsBlocked`
   * Liveness property: `EventualSync`
2. **TLC on `formal/i18n/SolirI18nOta.tla`** (`SolirI18nOta.cfg`):
   * Invariants: `TypeOK`, `Inv_NoIndexShiftOrOOB`, `Inv_NoStaleKvResurrection`, `Inv_EpochAndSourceCoherence`, `Inv_SecuritySurfaceAlwaysDefined`, `Inv_LamportPrefBounds`
   * Liveness property: `Liveness_CrossSurfaceConvergence`
3. **Lean 4 kernel check on `formal/i18n/SolirI18nProofs.lean`**:
   * Machine-checked proofs of all 8 theorems (`append_only_preserves_key_indices`, `bundledTable_len`, `lookup_never_empty`, `hydrateColdStart_valid`, `native_upgrade_evicts_stale_kv`, `applySync_preserves_valid`, `older_pref_never_regresses_locale`, `stale_epoch_cannot_override_epoch_or_install_overlay`).

## 4. Reporting Evidence

Record the exact distinct-state counts and zero-error lines from TLC + Lean exit code in your summary or `.solir-verify-evidence/<run-id>/formal.log`. Never report "formal passed" if `lean` was skipped without explicitly noting it.
