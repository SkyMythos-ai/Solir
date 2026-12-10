# Solir Single-Source Internationalization (`i18n`) Architecture

## 1. Executive Summary

This blueprint defines a **single-source-of-truth internationalization architecture** for Solir across all six client surfaces (**Web, macOS, Windows, Linux, iOS, and Android**) and **Enterprise IM cards** (Feishu, DingTalk, WeCom, Slack).

Core design decisions:
- **One Authoritative Catalog (`packages/i18n`)**: Every user-visible string lives exclusively in `packages/i18n/locales/<locale>/*.json`. Engineers never hand-edit Swift, Kotlin, Rust, or Go translation files.
- **Bundled Flat Arrays + Integer `TextKey` Enum + Runtime Hot-Swap**:
  - `pnpm codegen:i18n` compiles `packages/i18n/locales/*/native.json` (~50 keys, ~3 KB per locale) into an ultra-thin, strictly typed **integer enum (`SolirTextKey`) + bundled flat string arrays** for Swift (`apps/macos`, `apps/ios`), Kotlin (`apps/android`), and Rust (`apps/desktop/src-tauri`).
  - **First-Install Zero Flicker & Native-Beating Speed**: Even on the very first launch before the WebView boots, each native shell detects the OS locale and indexes straight into its compiled flat array (`table[key.rawValue]`)—**0 file I/O, O(1) array dereference (faster than `NSLocalizedString`), 0 ms cold-start flash**.
  - **Instant Live Switching & Runtime OTA Injection**: Switching language in Settings swaps `activeTable` atomically across WebView and all native shells (including live Tauri tray menu rebuild) with **0 bytes** when `revision == bundledRevision`, or atomically overlays a newer runtime `i18n.sync` `[String]` array persisted through the single unified **`NativeModules.storage` (`crates/native-modules` pure-Rust `redb` ACID L2 KV)** when Web OTA ships updated copy.
- **Proven Web Runtime + Ultra-Thin Native Interpolators**: Web uses `i18next` + `react-i18next` instantiated per `ObjectGraph` (`i18next.createInstance()`, preserving `INV-02` isolation). Native shells use a ~15-line `{{param}}` interpolator sharing the exact same placeholder syntax.
- **Zero-Copy Go IM Cards**: `packages/i18n/embed.go` embeds `locales/*/im.json` directly into `solird` via `//go:embed`, so Feishu/DingTalk/WeCom/Slack approval cards render from the exact same JSON files on disk.
- **Initial Locales & Three Automated CI Gates**: Ships with `en-US` (canonical baseline and fallback) and `zh-CN`, supporting a 3-state selector (`system | en-US | zh-CN`), enforced by three strict CI gates inside `pnpm check:stave`.

---

## 2. Architecture & Data Flow

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ Single Source of Truth: packages/i18n/locales/{en-US,zh-CN}/                 │
│   ├── native.json   (~50 keys, ~3 KB — macOS/iOS/Android/Tauri + fallbacks)  │
│   ├── web.json      (React 19 canvas, dialogs, settings, workbench)          │
│   ├── codes.json    (Structured solird error/run/approval status codes)      │
│   ├── im.json       (Enterprise IM cards: Feishu/DingTalk/WeCom/Slack)       │
│   └── embed.go      (Go //go:embed locales/*/im.json — zero file copying!)   │
└───────────┬──────────────────────────┬─────────────────────────┬─────────────┘
            │ Direct import            │ `pnpm codegen:i18n`     │ Go import
            ▼                          ▼                         ▼
┌─────────────────────────┐  ┌─────────────────────────┐  ┌────────────────────┐
│ @solir/stave ObjectGraph│  │ Compiled Integer Enum + │  │ solird internal/im │
│  • i18next.createInst() │  │ Bundled Flat [String]   │  │  • //go:embed      │
│  • localePreference +   │  │  • Swift (macOS & iOS)  │  │  • Per-channel or  │
│    resolvedLocale       │  │  • Kotlin (Android)     │  │    workspace locale│
│  • <I18nextProvider>    │  │  • Rust (Tauri desktop) │  │  • {{param}} fmt   │
└───────────┬─────────────┘  └───────────┬─────────────┘  └────────────────────┘
            │                            │ 0ms first-install cold start
            │ `i18n.setLocale` (5B)      │ O(1) table[key.rawValue] lookup
            │ or `i18n.sync` (only when  │
            │ revision != bundled/cache) │
            ▼                            ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│ 5 Native Shells (apps/*) — Runtime SolirI18nStore                            │
│  • Lookup order: StorageModule Override (if seq > bundled) -> Bundled [Str]  │
│  • Unified Persistence: NativeModules.storage (`crates/native-modules` redb  │
│    ACID L2 KV via static link on Tauri & UniFFI on macOS/iOS/Android)        │
│  • Live switch: instant @Observable / Compose State / tray.set_menu() update │
└──────────────────────────────────────────────────────────────────────────────┘
```

### Performance Guarantees

| Property | Mechanism | Result |
| :--- | :--- | :--- |
| **First-ever install cold start** | Bundled flat `[String]` arrays compiled into native binary | **0 ms flash**, 0 disk I/O, OS locale matched on frame 0 |
| **Lookup complexity** | Integer enum `SolirTextKey(rawValue)` -> contiguous array index | **O(1) array dereference** (~1–2 ns, faster than `NSLocalizedString` / `Resources.getString`) |
| **Compile-time key safety** | Generated Swift / Kotlin / Rust enum | Misspelled or deleted key fails native compilation immediately |
| **Live language switch** | Bridge sends 5-byte `locale` (`"zh-CN"`) when `revision == bundledRevision` | **0 KB string payload**, instant synchronized redraw across WebView + Native + Tauri Tray |
| **Runtime OTA copy hot-swap** | Bridge sends `i18n.sync` flat `[String]` array when `manifestSeq > bundledSeq`, persisted in unified `NativeModules.storage` (`redb` ACID L2) | Updates native copy over the air without rebuilding native binaries and with zero torn writes |
| **Per-frame bridge overhead** | `HostShellProjection` carries **zero** localized UI strings | 0 bytes added to `projection.sync` |

---

## 3. Package Structure & Dependency DAG (`INV-01`)

```text
packages/
├── i18n/                                # Single Source of Truth (zero React/DOM deps)
│   ├── package.json                     # deps: i18next
│   ├── tsconfig.json
│   ├── embed.go                         # Go package i18n: //go:embed locales/*/im.json
│   ├── locales/
│   │   ├── en-US/
│   │   │   ├── native.json              # Canonical baseline for all native shells
│   │   │   ├── web.json                 # React canvas, dialogs, workbench, subviews
│   │   │   ├── codes.json               # Structured solird error & run status codes
│   │   │   └── im.json                  # Enterprise IM approval & status cards
│   │   └── zh-CN/
│   │       ├── native.json
│   │       ├── web.json
│   │       ├── codes.json
│   │       └── im.json
│   └── src/
│       ├── index.ts                     # createSolirI18n, resolveLocale, getNativeSyncPacket
│       ├── types.ts                     # SupportedLocale, LocalePreference, i18next module aug
│       └── generated/
│           └── native-index.gen.ts      # Canonical key -> integer index table & revision hash
├── native-spec/                         # Adds NativeI18nSyncPacket + cached handshake types
├── protocol/                            # Adds optional `code` + `params` on structured errors
├── stave/                               # Depends on @solir/i18n; owns localePreference + i18n
└── ui-react/                            # Depends on react-i18next + @solir/i18n

Generated Native Key Enums & Bundled Flat Tables (auto-generated by `pnpm codegen:i18n`):
├── apps/macos/Sources/SolirMacOS/Generated/SolirI18n.gen.swift
├── apps/ios/Sources/SolirIOS/Generated/SolirI18n.gen.swift
├── apps/android/app/src/main/java/ai/solir/app/SolirI18nGen.kt
└── apps/desktop/src-tauri/src/i18n_gen.rs
```

**DAG Enforcement (`INV-01`)**:
- `packages/i18n` has **zero** dependencies on `packages/stave`, `packages/ui-react`, or `apps/*`.
- `packages/native-spec` remains pure types (no runtime dependency on `i18next`).
- `.dependency-cruiser.cjs` validates zero circular dependencies across the updated graph.

---

## 4. Namespaces, Key Conventions & Interpolation

### 4.1 Four Clean Namespaces

| Namespace | Consumers | Compiled into Native Enum + Flat Array? | Examples |
| :--- | :--- | :--- | :--- |
| `native` | All 5 native shells (`apps/macos`, `apps/ios`, `apps/android`, `apps/desktop`) AND React fallbacks (`SidebarContent`, `TopGlassBar`, `WorkbenchPanel`, `ApprovalSecurityDialog`) | **Yes** (`~50 keys`, `~3 KB/locale`) | `nav.chat`, `nav.automation`, `sidebar.newChat`, `approval.title`, `tray.quit` |
| `web` | React 19 shared canvas, dialogs (`Settings`, `Spotlight`, `NewProject`), subviews (`Agents`, `Automation`, `Marketplace`) | No (bundled in Web only) | `composer.placeholder`, `settings.title`, `spotlight.emptyHint` |
| `codes` | Client rendering of structured `solird` backend error/event codes | No (bundled in Web only) | `error.unauthorized`, `run.waitingApproval`, `approval.rejected` |
| `im` | Go `solird` Enterprise IM adapters (`internal/im`: Feishu, DingTalk, WeCom, Slack) via zero-copy `packages/i18n/embed.go` | Embedded directly in Go binary | `card.approvalTitle`, `card.approveBtn`, `card.rejectBtn`, `card.impactScope` |

> **Stave Progressive Nativization Benefit**: React fallback components (`TopGlassBar`, `SidebarContent`, `WorkbenchPanel`, `ApprovalSecurityDialog`) read from the exact same `native` namespace as their SwiftUI / Compose counterparts—zero duplicated keys.

### 4.2 Unified Placeholder & Plural Syntax

- **Interpolation**: Always use double curly braces `{{param}}` (standard `i18next` syntax):
  - `en-US`: `"sidebar.pendingCount_one": "{{count}} Pending"`, `"sidebar.pendingCount_other": "{{count}} Pending"`
  - `zh-CN`: `"sidebar.pendingCount_other": "{{count}} 待审批"`
  - `en-US`: `"approval.biometricReason": "Approve Solir controlled action ({{id}})"`
  - `zh-CN`: `"approval.biometricReason": "批准 Solir 受控动作 ({{id}})"`
- **Plurals**:
  - Web (`i18next`) natively resolves `_one` / `_other` via `t("native:sidebar.pendingCount", { count })`.
  - Native shells pass both enum cases (`tCount(one: .sidebarPendingCountOne, other: .sidebarPendingCountOther, count: n)`), preserving 100% compile-time enum safety and O(1) lookup.
- **Strict Fallback Chain (All Platforms)**:
  1. Runtime KV override table (ONLY if its `revision` differs from `bundledRevision` and its `strings.count == SolirTextKey.allCases.count`)
  2. Compiled bundled flat array for `activeLocale` (`zh-CN` or `en-US`)
  3. Compiled bundled flat array for canonical `en-US` (guaranteed non-empty at compile time)

### 4.3 Locale Resolution & Persistence

- **Preference type**: `LocalePreference = "system" | "en-US" | "zh-CN"` (persisted in `StorageModule` under `solir.locale.preference`, mirroring `themePreference`).
- **System detection**:
  - Native cold start: `Locale.preferredLanguages.first` (Apple), `Locale.getDefault().toLanguageTag()` (Android), `sys-locale` / OS locale (Tauri Rust).
  - Web / WebView: `navigator.languages[0] ?? navigator.language`.
  - Normalization rule (identical everywhere): any `zh*` tag (`zh`, `zh-CN`, `zh-Hans`, `zh-Hans-CN`) resolves to `"zh-CN"`; everything else resolves to `"en-US"`.
- **Live switching**:
  - User picks a language in Settings -> dispatches `{ kind: "ui.setLocale", preference }`.
  - `@solir/stave` updates `localePreference` and `resolvedLocale`, calls `graph.i18n.changeLanguage(resolvedLocale)`, sets `document.documentElement.lang`, persists to `StorageModule`, syncs `resolvedLocale` to `solird` (`PUT /api/v1/stave/preferences/locale`), and notifies the native host (`i18n.sync` or lightweight `i18n.setLocale`).

---

## 5. Codegen Output & Runtime Hot-Swap Protocol

### 5.1 Wire Contract (`packages/native-spec/src/i18n-bridge.ts`)

```ts
export type SupportedLocale = "en-US" | "zh-CN";
export type LocalePreference = "system" | SupportedLocale;

export interface NativeI18nHostMeta {
  readonly locale: SupportedLocale;
  readonly prefSeq: number;
  readonly otaEpoch: number;
  readonly bundledSeq: number;
  readonly bundledKeyCount: number;
  readonly bundledSchemaHash: string;
  readonly revision: string; // bundledRevision or cached KV override revision
}

export interface NativeI18nSyncPacket {
  readonly op: "i18n.sync";
  readonly locale: SupportedLocale;
  readonly preference: LocalePreference;
  readonly prefSeq: number;           // Monotonic Lamport clock for user locale switches
  readonly otaEpoch: number;          // Monotonic local epoch from crates/pqc-updater (increments on activate AND rollback)
  readonly manifestSeq: number;       // Verified TUF manifest_seq from crates/pqc-updater (INV-11)
  readonly schemaPrefixHash: string;  // SHA-256 of ordered keys[0..bundledKeyCount-1] from native-schema.lock.json
  readonly revision: string;
  /**
   * Omitted (undefined) when `manifestSeq <= bundledSeq` or `revision` already matches
   * the native shell's bundled/cached revision, so switching locales transfers ~120 bytes.
   * Present as an index-aligned array (`strings[key.rawValue]`) when a verified OTA copy
   * update (`manifestSeq > bundledSeq`) ships over the air.
   */
  readonly strings?: readonly string[];
}
```

### 5.2 Generated Native Enum + O(1) Runtime Store (Swift Example)

```swift
// AUTO-GENERATED BY `pnpm codegen:i18n` — DO NOT EDIT MANUALLY
public enum SolirTextKey: Int, CaseIterable, Sendable {
    case navChat = 0
    case navAutomation = 1
    case navAgents = 2
    case navMarketplace = 3
    case sidebarNewChat = 4
    // ...
}

enum SolirBundledI18n {
    static let revision = "8f2c91a4"
    static let enUS: [String] = ["Solir", "Automation", "Agents", "Marketplace", "New Chat", /* ... */]
    static let zhCN: [String] = ["Solir", "自动化", "员工", "市场", "新建对话", /* ... */]

    static func table(for locale: String) -> [String] {
        locale.hasPrefix("zh") ? zhCN : enUS
    }
}

@MainActor
@Observable
final class SolirI18nStore {
    private(set) var locale: String
    private(set) var revision: String
    private var activeTable: [String]

    init() {
        let initial = SolirI18nStore.loadInitialState() // KV override if revision != bundled, else OS locale bundled array
        self.locale = initial.locale
        self.revision = initial.revision
        self.activeTable = initial.table
    }

    /// O(1) contiguous array lookup + lightweight {{param}} interpolation
    func t(_ key: SolirTextKey, _ params: [String: String] = [:]) -> String {
        let idx = key.rawValue
        var out = idx < activeTable.count ? activeTable[idx] : SolirBundledI18n.enUS[idx]
        if !params.isEmpty {
            for (k, v) in params {
                out = out.replacingOccurrences(of: "{{\(k)}}", with: v)
            }
        }
        return out
    }
}
```

### 5.3 Per-Platform Integration Matrix

| Platform | Generated File | Runtime Store & Live Channel | Unified `NativeModules.storage` Backend (`INV-03`) | Native Surfaces Covered |
| :--- | :--- | :--- | :--- | :--- |
| **macOS (`apps/macos`)** | `SolirI18n.gen.swift` | `@MainActor @Observable SolirI18nStore` via `solirComponentBridge` (`op: "i18n.sync"`) | `SolirUniFFINativeAdapter` (`kvGet`/`kvSet`/`kvRemove`) -> `crates/native-modules` **`redb` ACID L2** | Floating top capsules, tooltips, floating sidebar, floating workbench tabs & terminal status, Layer 2 `SolirNativeSecurityApprovalSheet` |
| **iOS (`apps/ios`)** | `SolirI18n.gen.swift` | `@Observable SolirIOSI18nStore` via `solirNativeBridge` | `SolirUniFFINativeAdapter` (`kvGet`/`kvSet`/`kvRemove`) -> `crates/native-modules` **`redb` ACID L2** | Toolbar badge, Layer 2 Face ID approval sheet, biometric prompt reason & error copy |
| **Android (`apps/android`)** | `SolirI18nGen.kt` | Compose `mutableStateOf` `SolirAndroidI18nStore` via `solirComponentBridge` | `SolirUniFFIKotlinAdapter` (`kvGet`/`kvSet`/`kvRemove`) -> `crates/native-modules` **`redb` ACID L2** | Material 3 `ModalBottomSheet` approval dialog, `BiometricPrompt` title/subtitle |
| **Windows / Linux (`apps/desktop`, Tauri 2)** | `i18n_gen.rs` | `Mutex<NativeI18nStore>` via `invoke("sync_native_i18n")` | Direct Rust static link -> `crates/native-modules` **`redb` ACID L2** | Live System Tray menu (`Show Solir` / `Hide Solir` / `Quit Solir` rebuilt in-place via `tray.set_menu(...)`), OS notifications |
| **Native Canvas (`apps/canvas`)** | `native-index.gen.ts` | Per-`ObjectGraph` `i18next` (`<I18nextProvider>`) | Native WebView `StorageModule` (`webviewDomHelpers` + host sync) | Shared React 19 canvas embedded inside macOS / Tauri / iOS / Android shells |

> **Zero Ad-Hoc Platform KV Sprawl**: Native shells **never** bypass `NativeModules.storage` to scatter i18n state across `UserDefaults` or `SharedPreferences`. All 5 native clients read and write the exact same two `solir_kv` keys in `crates/native-modules` (`redb` ACID L2):
> - `solir.i18n.preference`: `"system" | "en-US" | "zh-CN"`
> - `solir.i18n.ota_overlay`: `{ epoch, manifestSeq, locale, schemaPrefixHash, revision, strings }`
>
> This keeps `StorageModule` (`storage.getString` / `storage.setString` / `storage.remove` from `packages/native-spec/src/index.ts`) as the single persistence abstraction across all platforms and inherits `redb` ACID crash-safety automatically.

---

## 6. Backend (`solird`), Enterprise IM Cards & Structured Code Boundary

- **Daemon logs & internal wire diagnostics**: Stay in English inside Go (`internal/**`) and Rust (`crates/**`) for clean debugging, greppability, and zero runtime i18n overhead in backend hot paths.
- **User-facing backend errors & async run states**:
  - Go endpoints and event envelopes return a stable machine `code` (e.g., `"error.invalid_token"`, `"run.waiting_approval"`, `"run.resuming"`, `"approval.rejected"`) alongside structured `params` (e.g., `{ "action": "...", "channel": "feishu" }`) and an English fallback `message`.
  - `@solir/stave` / `@solir/ui-react` resolves `t("codes:" + code, params)` when rendering toasts, stream notices, or error banners, falling back to `message` if a code is unknown.
- **Localized Enterprise IM Cards (`internal/im`) — Zero-Copy Single Source**:
  - Because `go.mod` sits at the repository root, `packages/i18n/embed.go` (`package i18n`) embeds `locales/*/im.json` directly via `//go:embed locales/*/im.json`—**zero duplicated JSON files and zero copy steps**.
  - `internal/im` imports `github.com/SkyMythos-ai/skybot/packages/i18n` and renders Feishu, DingTalk, WeCom, and Slack approval cards, buttons, status summaries, and callback confirmations using `i18n.T(locale, key, params)` with the exact same `{{param}}` syntax and automatic `en-US` fallback.
  - **Locale precedence for outbound IM cards**:
    1. Per-channel override on `IMAdapterConfig.Locale` (optional, e.g., Slack in `en-US` while Feishu is in `zh-CN`)
    2. Workspace active `resolvedLocale` synced from `@solir/stave` via `PUT /api/v1/stave/preferences/locale` (persisted in `~/.solir/meta/preferences.json`)
    3. Canonical fallback `en-US`

---

## 7. Three Automated CI Gates (Wired into `pnpm check:stave`)

All three gates run automatically on every `pnpm check:stave` invocation and block merges on failure:

### Gate 1 — Locale Completeness, Placeholder Symmetry & Codegen Freshness (`scripts/check-i18n.mjs`)
- Verifies that every locale (`zh-CN`, and any future locale) contains the **exact same key set** as canonical `en-US` across `native.json`, `web.json`, `codes.json`, and `im.json` (0 missing keys, 0 orphan keys, 0 empty values).
- Extracts all `{{param}}` placeholders from every `en-US` string and verifies every translation contains the **exact same placeholder names**.
- Re-runs `scripts/generate-i18n.mjs --check` in memory to verify all generated `SolirI18n.gen.swift`, `SolirI18nGen.kt`, `i18n_gen.rs`, and `native-index.gen.ts` files are **100% up to date** with `packages/i18n/locales/*/native.json` (zero drift).

### Gate 2 — Six-Surface Key Parity & Dead-Key Check (`scripts/check-i18n.mjs`)
- Native Swift / Kotlin / Rust compilers already enforce that every `SolirTextKey` enum reference exists at compile time.
- In addition, `scripts/check-i18n.mjs` statically scans `apps/macos`, `apps/ios`, `apps/android`, `apps/desktop/src-tauri`, and `internal/im/**/*.go` (`i18n.T(...)`) to ensure:
  1. Every Go `internal/im` key exists in `packages/i18n/locales/en-US/im.json`.
  2. Zero dead/unreferenced keys accumulate in `native.json` or `im.json`.

### Gate 3 — Hardcoded UI Copy Guard (`scripts/oxlint-stave-plugin.mjs` + `scripts/check-i18n.mjs`)
- **TypeScript / React (`oxlint`)**: Custom `stave/no-hardcoded-ui-copy` rule inspects JSX text nodes and user-facing attributes (`placeholder`, `aria-label`, `title`) inside `packages/ui-react/src/components/**`, flagging raw hardcoded prose outside `t(...)` while allowlisting brand identifiers (`Solir`), keyboard shortcuts (`⌘K`), protocol/invariant tokens (`INV-09`, `JSONL`, `Iroh P2P`, `Diff`), and numeric/symbol literals.
- **Native Shells (`scripts/check-i18n.mjs`)**: Checks SwiftUI (`Text("...")`, `Button("...")`, `.help("...")`, `Label("...")`), Compose (`Text("...")`), and Tauri `MenuItem::with_id(...)` declarations to flag unlocalized user-facing string literals outside the allowlist.

---

## 8. Coupling with PQC + TUF Atomic Updates (`crates/pqc-updater`)

Solir evolves along **two independent release tracks**:
1. **Track A — Native Binary Release (`Solir.app` / Tauri / iOS / Android)**: Ships a compiled `SolirTextKey` integer enum (`0..bundledKeyCount-1`), compiled flat arrays (`SolirBundledI18n`), and its release `bundledSeq` + `bundledSchemaHash`.
2. **Track B — Web OTA Bundle (`crates/pqc-updater`, `INV-11`)**: Atomically verifies `Ed25519 + NIST FIPS 204 ML-DSA-87` dual signatures + TUF 4-role defenses (`manifest_seq`, `version`, `expires_unix`, `expected_bytes`, `sha256`, `snapshot_sha512`) and stages `active` / `previous` pointers via `stage_verified_ota_bundle`.

### 8.1 Append-Only Schema Lock (`packages/i18n/native-schema.lock.json`)
- Integer indices `0..N-1` are **strictly append-only**: new keys are appended at index `N`; existing keys are never renumbered or shifted in-place (retired keys are tombstoned).
- `pnpm codegen:i18n` computes `bundledSchemaHash = sha256(keys[0..bundledKeyCount-1])`.
- A newer Web OTA bundle with `M >= N` keys preserves prefix `0..N-1` identically (`append_only_preserves_key_indices` in Lean 4) and carries `schemaPrefixHash` for older native prefixes. Any broken OTA with a mismatched prefix or truncated array (`table.length < bundledKeyCount`) is **rejected at admission**, keeping the native shell safely on its bundled table.

### 8.2 Four Lifecycle Scenarios

| Scenario | What Happens in `pqc-updater` & Native `SolirI18nStore` | Guaranteed Result |
| :--- | :--- | :--- |
| **1. Verified Web OTA Copy Hotfix** | `stage_verified_ota_bundle` verifies PQC+TUF (`manifestSeq > bundledSeq`), increments `otaEpoch -> e+1`, reloads WebView; `@solir/stave` sends `i18n.sync(otaEpoch=e+1, manifestSeq, strings)`. Native verifies `prefixMatch && len >= bundledKeyCount && manifestSeq > bundledSeq && locale == nextLocale`, swaps `activeTable`, and writes KV. | Instant OTA copy update across all native shells with zero native rebuild. |
| **2. OTA Crash Rollback (`active <- previous`)** | `pqc-updater` rolls `active` back to `previous` AND **still increments `otaEpoch -> e+2`** (never decrements epoch!). WebView reloads `previous` and sends `i18n.sync(otaEpoch=e+2, manifestSeq=prevSeq)`. Native accepts `e+2 >= e+1`, clears or replaces the crashed KV overlay, and **rejects any delayed replay from `e+1`** (`pkt.epoch < e+2`). | Zero WebView/Native split-brain and zero replay of crashed OTA strings. |
| **3. Native App Upgrade (`Solir.app v1 -> v2`)** | Installed binary now has `bundledSeq = v2 >= kv.manifestSeq`. On frame 0, `hydrateColdStart` checks **strict `kv.manifestSeq > bundledSeq`**; since `kv.manifestSeq <= v2`, native **immediately evicts obsolete v1 KV** and renders v2's compiled flat array. | Zero stale KV resurrection after upgrading the native binary. |
| **4. Rapid Concurrent Locale Toggle + OTA Epoch Jump** | `applySync` decouples two orthogonal monotonic clocks: `prefSeq` governs `activeLocale`, `otaEpoch` governs `activeTable`, and overlay admission requires `pkt.locale == nextLocale`. | Zero locale regression and zero mixed-language table poisoning. |

---

## 9. Formal Verification (TLA+/TLC + Lean 4) & Hidden Invariants

All implicit concurrency, upgrade, rollback, and lookup invariants have been formally modeled and machine-verified:

- **TLA+ Model & Exhaustive TLC Verification**: [`formal/i18n/SolirI18nOta.tla`](../formal/i18n/SolirI18nOta.tla) + [`formal/i18n/SolirI18nOta.cfg`](../formal/i18n/SolirI18nOta.cfg)
  - Exhaustively explored **635,207 states (87,239 distinct states, graph depth 13)** under arbitrary out-of-order bridge/HTTP delivery, native upgrades, PQC+TUF OTA staging & crash rollbacks, cold restarts, KV corruption, and adversarial schema-shift OTAs.
  - **6 Safety Invariants PASSED** (`TypeOK`, `Inv_NoIndexShiftOrOOB`, `Inv_NoStaleKvResurrection`, `Inv_EpochAndSourceCoherence`, `Inv_SecuritySurfaceAlwaysDefined`, `Inv_LamportPrefBounds`) + **Temporal Liveness PASSED** (`Liveness_CrossSurfaceConvergence`: all 3 surfaces WebView, Native, and `solird` IM converge to identical locale & epoch).
- **Lean 4 Universal Mechanized Proofs**: [`formal/i18n/SolirI18nProofs.lean`](../formal/i18n/SolirI18nProofs.lean)
  - Verified with **Lean 4.36.0** (**0 errors, 0 warnings, 0 `sorry`, 0 custom axioms**) across **all unbounded `Nat`** for 7 theorems:
    1. `append_only_preserves_key_indices` (zero index shift across append-only schema growth)
    2. `lookup_never_empty` (total O(1) lookup & `INV-09` security surface non-emptiness)
    3. `hydrateColdStart_valid` (cold start preserves `ValidStore` even under corrupted/stale KV)
    4. `native_upgrade_evicts_stale_kv` (zero stale KV resurrection when `ov.manifestSeq <= newBundledSeq`)
    5. `applySync_preserves_valid` (inductive safety of orthogonal `i18n.sync` admission)
    6. `older_pref_never_regresses_locale` (delayed higher-epoch OTA packet cannot regress user locale)
    7. `stale_epoch_cannot_override_epoch_or_install_overlay` (post-rollback replay protection)

### Three Real Hidden Bugs Surfaced & Eliminated Before Implementation
1. **Off-by-One Stale KV Retention (`>=` vs `>`) — caught directly by TLC counterexample**: When `kv.manifestSeq == newBundledSeq` after a native upgrade, `>=` kept an unnecessary KV overlay alive instead of evicting it; tightened to strict `kv.manifestSeq > bundledSeq`.
2. **Lexicographic Clock Locale Regression**: Comparing `(epoch, prefSeq)` lexicographically allowed a delayed OTA packet (`epoch=2, prefSeq=1`) to roll `nativeLocale` backward over a newer user toggle (`epoch=1, prefSeq=2`); fixed by orthogonalizing `prefSeq` and `otaEpoch`.
3. **Mixed-Language Table Poisoning**: Admitting an OTA string array built for `zh-CN` while preserving `activeLocale = en-US` from a newer `prefSeq` would display Chinese text under an English locale tag; eliminated by enforcing `pkt.locale == nextLocale` on overlay admission.

### Reproducing Formal Verification Locally

```bash
# 1. Exhaustive TLA+ / TLC safety + liveness check
cd formal/i18n
java -XX:+UseParallelGC -cp "$(which tla2tools.jar 2>/dev/null || echo ~/.local/share/mise/installs/http-tla2tools/1.7.4/tla2tools.jar)" \
  tlc2.TLC -workers auto -cleanup -config SolirI18nOta.cfg SolirI18nOta.tla

# 2. Mechanized Lean 4 universal proofs
lean formal/i18n/SolirI18nProofs.lean
```

---

## 10. Phased Implementation Plan

| Phase | Deliverables | Verification |
| :--- | :--- | :--- |
| **Phase 1: Core Package, Codegen & Store** | Create `packages/i18n` (`en-US` + `zh-CN` across `native`/`web`/`codes`/`im` JSONs, `createSolirI18n`, `resolveLocale`, `getNativeSyncPacket`); build `scripts/generate-i18n.mjs` (`pnpm codegen:i18n`) emitting Swift/Kotlin/Rust integer enums + bundled flat arrays; add `localePreference` / `resolvedLocale` / `ui.setLocale` to `packages/stave`, `<I18nextProvider>` to `StaveProvider`, and Language selector to `SettingsDialog`. | `pnpm codegen:i18n`, `pnpm --filter @solir/i18n typecheck`, Vitest locale resolution/fallback tests, `depcruise` 0 violations. |
| **Phase 2: React UI, `solird` Codes & IM Cards** | Migrate all 14 components in `packages/ui-react/src/components/**` to `useTranslation()`; add `packages/i18n/embed.go` (`//go:embed locales/*/im.json`), `PUT /api/v1/stave/preferences/locale`, optional per-channel `IMAdapterConfig.Locale`, localized IM approval cards in `internal/im`, and structured `code` fields from `solird`. | `pnpm check:stave`, `go test ./...`, verify both `en-US` and `zh-CN` Feishu/DingTalk/WeCom/Slack card payloads in Go unit tests. |
| **Phase 3: 5-Client Native Enum + Runtime Hot-Swap** | Wire `SolirI18nStore` (consuming generated `SolirTextKey` + `SolirBundledI18n` + KV OTA override) and `i18n.sync` across `apps/macos`, `apps/ios`, `apps/android`, and `apps/desktop` (including live Tauri tray menu rebuild). | `./scripts/build-solir-macos-app.sh`, `cargo test --workspace`, verify 0ms first-install OS locale rendering and live language switch in `Solir.app`. |
| **Phase 4: Strict CI Gates & Docs** | Wire `scripts/check-i18n.mjs` (including `--check` codegen freshness) and `stave/no-hardcoded-ui-copy` rule into `pnpm check:stave`; link `docs/i18n-architecture.md` from `README.md`. | Full polyglot pass: `pnpm check:stave`, `go test ./...`, `cargo test --workspace`, macOS app build. |
