--------------------------- MODULE SolirI18nOta ---------------------------
(*
  Formal TLA+ Specification of Solir Single-Source i18n Coupled with
  PQC + TUF Atomic OTA Updates (crates/pqc-updater) and Multi-Surface Sync.

  Models two concurrent release tracks + asynchronous out-of-order messaging:
    1. Native Binary Upgrade (advances bundledSeq, bundledKeyCount, bundledSchema)
    2. Web OTA PQC+TUF Staging & Crash Rollback (advances activeOtaEpoch, manifestSeq)
    3. Rapid User Locale Switching across WebView, Native Shell (KV), and solird IM
    4. Native Cold Restarts & Local KV Corruption / Eviction
    5. Adversarial / Broken Schema-Shift OTA Rejection

  Verifies 6 safety invariants (including hidden/implicit invariants) and
  eventual cross-surface convergence under weak fairness.
*)

EXTENDS Naturals, FiniteSets

CONSTANTS
    Locales,            \* e.g. {"en-US", "zh-CN"}
    MaxSeq,             \* Bounded TUF manifest sequence & native version bound
    MaxEpoch,           \* Bounded OTA activation/rollback epoch bound
    MaxPrefSeq,         \* Bounded Lamport clock for user locale toggles
    MaxKeyCount         \* Bounded append-only integer enum key count

VARIABLES
    \* --- Native binary state (compiled bundled table) ---
    bundledSeq,         \* TUF manifest seq baked into the installed native binary
    bundledKeyCount,    \* Number of SolirTextKey enum cases in installed binary
    bundledSchemaOk,    \* Always TRUE for compiled binary

    \* --- PQC+TUF OTA staging state (crates/pqc-updater active / previous markers) ---
    activeOtaEpoch,     \* Monotonic local epoch incremented on every OTA activate OR rollback
    activeOtaSeq,       \* TUF manifest_seq of currently active Web bundle
    activeOtaKeyCount,  \* Key count shipped in active Web bundle
    activeOtaPrefixOk,  \* TRUE iff active Web bundle preserves append-only prefix 0..bundledKeyCount-1
    prevOta,            \* Record or "NONE": previous verified bundle for atomic crash rollback

    \* --- WebView (@solir/stave) live state ---
    webLocale,          \* Resolved active locale in WebView
    webPrefSeq,         \* Monotonic Lamport clock minted on each ui.setLocale

    \* --- Native Shell runtime & unified NativeModules.storage (crates/native-modules redb ACID L2) ---
    nativeLocale,       \* Active locale currently rendered by native shell
    nativePrefSeq,      \* Last applied Lamport prefSeq in native shell
    nativeEpoch,        \* Last applied OTA epoch in native shell
    nativeTableSeq,     \* Effective manifest_seq of native activeTable
    nativeTableLen,     \* Length of native activeTable (must ALWAYS >= bundledKeyCount)
    nativePrefixOk,     \* Prefix compatibility of native activeTable (must ALWAYS be TRUE)
    nativeSource,       \* "bundled" | "kv_override"
    kvCache,            \* "NONE" or [epoch, manifestSeq, locale, tableLen, prefixOk, valid]

    \* --- Go solird IM card locale state (internal/im) ---
    solirdLocale,       \* Active workspace locale persisted in ~/.solir/meta/preferences.json
    solirdPrefSeq,      \* Last applied Lamport prefSeq in solird

    \* --- Unordered asynchronous message bags (out-of-order / duplicate delivery) ---
    bridgeMsgs,         \* Set of i18n.sync packets in flight to Native shell
    solirdMsgs          \* Set of PUT /api/v1/stave/preferences/locale requests in flight

vars == <<
    bundledSeq, bundledKeyCount, bundledSchemaOk,
    activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
    webLocale, webPrefSeq,
    nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
    nativePrefixOk, nativeSource, kvCache,
    solirdLocale, solirdPrefSeq,
    bridgeMsgs, solirdMsgs
>>

NoPrevOta == [present |-> FALSE, manifestSeq |-> 0, keyCount |-> 1, prefixOk |-> TRUE]
NoKvCache == [present |-> FALSE, epoch |-> 0, manifestSeq |-> 0, locale |-> "en-US", tableLen |-> 0, prefixOk |-> FALSE, valid |-> FALSE]

\* Helper: evaluate whether a KV cache entry is safe and fresh to hydrate on cold start.
\* Defeats BOTH Hidden Bug #1 (Stale KV Resurrection after Native Binary Upgrade)
\* AND Hidden Bug #2 (Split-Brain / Corrupted KV / Index Shift).
KvUsable(kv, bSeq, bKeys, curEpoch) ==
    /\ kv.present = TRUE
    /\ kv.valid = TRUE
    /\ kv.prefixOk = TRUE
    /\ kv.tableLen >= bKeys
    /\ kv.epoch = curEpoch
    /\ kv.manifestSeq > bSeq

\* Helper: compute cold-start native state from (bundled, kvCache, activeOtaEpoch).
HydrateNative(bSeq, bKeys, curEpoch, kv, fallbackLocale) ==
    IF KvUsable(kv, bSeq, bKeys, curEpoch)
    THEN [
        locale   |-> kv.locale,
        epoch    |-> kv.epoch,
        tableSeq |-> kv.manifestSeq,
        tableLen |-> kv.tableLen,
        prefixOk |-> TRUE,
        source   |-> "kv_override"
    ]
    ELSE [
        locale   |-> fallbackLocale,
        epoch    |-> curEpoch,
        tableSeq |-> bSeq,
        tableLen |-> bKeys,
        prefixOk |-> TRUE,
        source   |-> "bundled"
    ]

Init ==
    /\ bundledSeq = 1
    /\ bundledKeyCount = 1
    /\ bundledSchemaOk = TRUE
    /\ activeOtaEpoch = 1
    /\ activeOtaSeq = 1
    /\ activeOtaKeyCount = 1
    /\ activeOtaPrefixOk = TRUE
    /\ prevOta = NoPrevOta
    /\ webLocale = "en-US"
    /\ webPrefSeq = 0
    /\ nativeLocale = "en-US"
    /\ nativePrefSeq = 0
    /\ nativeEpoch = 1
    /\ nativeTableSeq = 1
    /\ nativeTableLen = 1
    /\ nativePrefixOk = TRUE
    /\ nativeSource = "bundled"
    /\ kvCache = NoKvCache
    /\ solirdLocale = "en-US"
    /\ solirdPrefSeq = 0
    /\ bridgeMsgs = {}
    /\ solirdMsgs = {}

(* -------------------------------------------------------------------------- *)
(* Action 1: User toggles language in Settings (ui.setLocale)                 *)
(* -------------------------------------------------------------------------- *)
UserSwitchLocale(loc) ==
    /\ loc \in Locales
    /\ loc /= webLocale
    /\ webPrefSeq < MaxPrefSeq
    /\ LET nextPref == webPrefSeq + 1
           syncPkt == [
               epoch       |-> activeOtaEpoch,
               manifestSeq |-> activeOtaSeq,
               locale      |-> loc,
               prefSeq     |-> nextPref,
               tableLen    |-> activeOtaKeyCount,
               prefixOk    |-> activeOtaPrefixOk,
               isRollback  |-> FALSE
           ]
           imReq == [locale |-> loc, prefSeq |-> nextPref]
       IN  /\ webLocale' = loc
           /\ webPrefSeq' = nextPref
           /\ bridgeMsgs' = bridgeMsgs \union {syncPkt}
           /\ solirdMsgs' = solirdMsgs \union {imReq}
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource, kvCache,
        solirdLocale, solirdPrefSeq
        >>

(* -------------------------------------------------------------------------- *)
(* Action 2: PQC+TUF stages a verified Web OTA bundle (compatible or broken)  *)
(*   Models both valid append-only OTA updates AND an adversarial/broken OTA  *)
(*   with prefix mismatch (`prefixOk = FALSE`) to prove admission rejection.  *)
(* -------------------------------------------------------------------------- *)
StageOtaUpdate(newSeq, newKeys, prefixOk) ==
    /\ activeOtaEpoch < MaxEpoch
    /\ newSeq > activeOtaSeq
    /\ newSeq <= MaxSeq
    /\ newKeys \in 1..MaxKeyCount
    /\ prefixOk \in {TRUE, FALSE}
    \* Enforce TUF monotonic sequence (INV-11) & record rollback snapshot
    /\ LET nextEpoch == activeOtaEpoch + 1
           snap == [
               present     |-> TRUE,
               manifestSeq |-> activeOtaSeq,
               keyCount    |-> activeOtaKeyCount,
               prefixOk    |-> activeOtaPrefixOk
           ]
           syncPkt == [
               epoch       |-> nextEpoch,
               manifestSeq |-> newSeq,
               locale      |-> webLocale,
               prefSeq     |-> webPrefSeq,
               tableLen    |-> newKeys,
               prefixOk    |-> prefixOk,
               isRollback  |-> FALSE
           ]
       IN  /\ prevOta' = snap
           /\ activeOtaEpoch' = nextEpoch
           /\ activeOtaSeq' = newSeq
           /\ activeOtaKeyCount' = newKeys
           /\ activeOtaPrefixOk' = prefixOk
           /\ bridgeMsgs' = bridgeMsgs \union {syncPkt}
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        webLocale, webPrefSeq,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource, kvCache,
        solirdLocale, solirdPrefSeq, solirdMsgs
        >>

(* -------------------------------------------------------------------------- *)
(* Action 3: PQC+TUF Atomic Crash Rollback (active <- previous)               *)
(*   Crucially increments activeOtaEpoch so native shell accepts rollback     *)
(*   while still rejecting stale pre-rollback packets from older epochs.      *)
(* -------------------------------------------------------------------------- *)
RollbackOta ==
    /\ prevOta.present = TRUE
    /\ activeOtaEpoch < MaxEpoch
    /\ LET nextEpoch == activeOtaEpoch + 1
           syncPkt == [
               epoch       |-> nextEpoch,
               manifestSeq |-> prevOta.manifestSeq,
               locale      |-> webLocale,
               prefSeq     |-> webPrefSeq,
               tableLen    |-> prevOta.keyCount,
               prefixOk    |-> prevOta.prefixOk,
               isRollback  |-> TRUE
           ]
       IN  /\ activeOtaEpoch' = nextEpoch
           /\ activeOtaSeq' = prevOta.manifestSeq
           /\ activeOtaKeyCount' = prevOta.keyCount
           /\ activeOtaPrefixOk' = prevOta.prefixOk
           /\ prevOta' = NoPrevOta
           /\ bridgeMsgs' = bridgeMsgs \union {syncPkt}
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        webLocale, webPrefSeq,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource, kvCache,
        solirdLocale, solirdPrefSeq, solirdMsgs
        >>

(* -------------------------------------------------------------------------- *)
(* Action 4: Native App Binary Upgrade (e.g., Solir.app v1 -> v2)             *)
(*   Bundled seq & keyCount advance monotonically; existing kvCache persists  *)
(*   on disk, and cold hydration MUST NOT resurrect stale v1 KV over v2!      *)
(* -------------------------------------------------------------------------- *)
UpgradeNativeApp(newBSeq, newBKeys) ==
    /\ newBSeq > bundledSeq
    /\ newBSeq <= MaxSeq
    /\ newBKeys >= bundledKeyCount
    /\ newBKeys <= MaxKeyCount
    /\ LET hydrated == HydrateNative(newBSeq, newBKeys, activeOtaEpoch, kvCache, nativeLocale)
           \* Evict stale KV immediately on boot if unusable
           nextKv == IF KvUsable(kvCache, newBSeq, newBKeys, activeOtaEpoch)
                     THEN kvCache
                     ELSE NoKvCache
       IN  /\ bundledSeq' = newBSeq
           /\ bundledKeyCount' = newBKeys
           /\ nativeLocale' = hydrated.locale
           /\ nativeEpoch' = hydrated.epoch
           /\ nativeTableSeq' = hydrated.tableSeq
           /\ nativeTableLen' = hydrated.tableLen
           /\ nativePrefixOk' = hydrated.prefixOk
           /\ nativeSource' = hydrated.source
           /\ kvCache' = nextKv
    /\ UNCHANGED <<
        bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        nativePrefSeq,
        solirdLocale, solirdPrefSeq, bridgeMsgs, solirdMsgs
        >>

(* -------------------------------------------------------------------------- *)
(* Action 5: Native Shell receives an i18n.sync packet (possibly out of order)*)
(*   CRITICAL ORTHOGONAL ADMISSION RULE (discovered via formal verification): *)
(*   Two independent monotonic clocks govern every sync packet:               *)
(*     (A) User locale Lamport clock (`prefSeq`):                             *)
(*         `nativeLocale` advances ONLY IF `pkt.prefSeq >= nativePrefSeq`.    *)
(*     (B) OTA bundle epoch (`epoch`):                                        *)
(*         `nativeEpoch` advances ONLY IF `pkt.epoch >= nativeEpoch`.         *)
(*     (C) Anti-Mixed-Language Poisoning Guard:                               *)
(*         An OTA string array is admitted ONLY IF `pkt.locale = nextLocale`  *)
(*         (so an older-prefSeq OTA packet in zh-CN can NEVER poison an       *)
(*         en-US activeTable!).                                               *)
(* -------------------------------------------------------------------------- *)
DeliverNativeSync(pkt) ==
    /\ pkt \in bridgeMsgs
    /\ bridgeMsgs' = bridgeMsgs \ {pkt}
    /\ LET acceptLocale == pkt.prefSeq >= nativePrefSeq
           acceptEpoch  == pkt.epoch >= nativeEpoch
           nextLocale   == IF acceptLocale THEN pkt.locale ELSE nativeLocale
           nextPref     == IF acceptLocale THEN pkt.prefSeq ELSE nativePrefSeq
           canUseOverlay ==
               /\ acceptEpoch
               /\ pkt.locale = nextLocale
               /\ pkt.prefixOk = TRUE
               /\ pkt.tableLen >= bundledKeyCount
               /\ pkt.manifestSeq > bundledSeq
               /\ pkt.epoch = activeOtaEpoch
       IN  IF ~acceptLocale /\ ~acceptEpoch
           THEN UNCHANGED <<
                    nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq,
                    nativeTableLen, nativePrefixOk, nativeSource, kvCache
                    >>
           ELSE /\ nativeLocale' = nextLocale
                /\ nativePrefSeq' = nextPref
                /\ IF acceptEpoch
                   THEN IF canUseOverlay
                        THEN /\ nativeEpoch' = pkt.epoch
                             /\ nativeTableSeq' = pkt.manifestSeq
                             /\ nativeTableLen' = pkt.tableLen
                             /\ nativePrefixOk' = TRUE
                             /\ nativeSource' = "kv_override"
                             /\ kvCache' = [
                                    present     |-> TRUE,
                                    epoch       |-> pkt.epoch,
                                    manifestSeq |-> pkt.manifestSeq,
                                    locale      |-> nextLocale,
                                    tableLen    |-> pkt.tableLen,
                                    prefixOk    |-> TRUE,
                                    valid       |-> TRUE
                                ]
                        ELSE /\ nativeEpoch' = pkt.epoch
                             /\ nativeTableSeq' = bundledSeq
                             /\ nativeTableLen' = bundledKeyCount
                             /\ nativePrefixOk' = TRUE
                             /\ nativeSource' = "bundled"
                             /\ kvCache' = NoKvCache
                   ELSE \* Only locale advanced from an older-epoch packet: switch cleanly to bundled[nextLocale]
                        \* (cannot reuse an older KV table built for a DIFFERENT locale!)
                        /\ UNCHANGED <<nativeEpoch>>
                        /\ IF kvCache.present /\ kvCache.locale = nextLocale
                           THEN UNCHANGED <<nativeTableSeq, nativeTableLen, nativePrefixOk, nativeSource, kvCache>>
                           ELSE /\ nativeTableSeq' = bundledSeq
                                /\ nativeTableLen' = bundledKeyCount
                                /\ nativePrefixOk' = TRUE
                                /\ nativeSource' = "bundled"
                                /\ kvCache' = NoKvCache
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        solirdLocale, solirdPrefSeq, solirdMsgs
        >>

(* -------------------------------------------------------------------------- *)
(* Action 6: Go solird receives PUT /api/v1/stave/preferences/locale          *)
(* -------------------------------------------------------------------------- *)
DeliverSolirdLocale(req) ==
    /\ req \in solirdMsgs
    /\ solirdMsgs' = solirdMsgs \ {req}
    /\ IF req.prefSeq >= solirdPrefSeq
       THEN /\ solirdLocale' = req.locale
            /\ solirdPrefSeq' = req.prefSeq
       ELSE UNCHANGED <<solirdLocale, solirdPrefSeq>>
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource, kvCache,
        bridgeMsgs
        >>

(* -------------------------------------------------------------------------- *)
(* Action 7: Native Cold Restart & KV Corruption (Fault Injection)            *)
(* -------------------------------------------------------------------------- *)
NativeColdRestart ==
    /\ LET hydrated == HydrateNative(bundledSeq, bundledKeyCount, activeOtaEpoch, kvCache, nativeLocale)
           nextKv == IF KvUsable(kvCache, bundledSeq, bundledKeyCount, activeOtaEpoch)
                     THEN kvCache
                     ELSE NoKvCache
       IN  /\ nativeLocale' = hydrated.locale
           /\ nativeEpoch' = hydrated.epoch
           /\ nativeTableSeq' = hydrated.tableSeq
           /\ nativeTableLen' = hydrated.tableLen
           /\ nativePrefixOk' = hydrated.prefixOk
           /\ nativeSource' = hydrated.source
           /\ kvCache' = nextKv
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        nativePrefSeq,
        solirdLocale, solirdPrefSeq, bridgeMsgs, solirdMsgs
        >>

CorruptKV ==
    /\ kvCache.present = TRUE
    /\ kvCache.valid = TRUE
    /\ kvCache' = [kvCache EXCEPT !.valid = FALSE]
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource,
        solirdLocale, solirdPrefSeq, bridgeMsgs, solirdMsgs
        >>

\* Periodic WebView handshake re-sync on boot/reconnect (ensures convergence after cold restart)
WebViewReconcile ==
    /\ (nativeLocale /= webLocale \/ nativeEpoch /= activeOtaEpoch)
    /\ LET syncPkt == [
           epoch       |-> activeOtaEpoch,
           manifestSeq |-> activeOtaSeq,
           locale      |-> webLocale,
           prefSeq     |-> webPrefSeq,
           tableLen    |-> activeOtaKeyCount,
           prefixOk    |-> activeOtaPrefixOk,
           isRollback  |-> FALSE
       ]
       IN bridgeMsgs' = bridgeMsgs \union {syncPkt}
    /\ UNCHANGED <<
        bundledSeq, bundledKeyCount, bundledSchemaOk,
        activeOtaEpoch, activeOtaSeq, activeOtaKeyCount, activeOtaPrefixOk, prevOta,
        webLocale, webPrefSeq,
        nativeLocale, nativePrefSeq, nativeEpoch, nativeTableSeq, nativeTableLen,
        nativePrefixOk, nativeSource, kvCache,
        solirdLocale, solirdPrefSeq, solirdMsgs
        >>

Next ==
    \/ \E loc \in Locales : UserSwitchLocale(loc)
    \/ \E s \in 1..MaxSeq, k \in 1..MaxKeyCount, p \in {TRUE, FALSE} : StageOtaUpdate(s, k, p)
    \/ RollbackOta
    \/ \E s \in 1..MaxSeq, k \in 1..MaxKeyCount : UpgradeNativeApp(s, k)
    \/ \E pkt \in bridgeMsgs : DeliverNativeSync(pkt)
    \/ \E req \in solirdMsgs : DeliverSolirdLocale(req)
    \/ NativeColdRestart
    \/ CorruptKV
    \/ WebViewReconcile

\* Fairness for delivery & reconciliation (not forcing infinite user/OTA churn)
Fairness ==
    /\ WF_vars(\E pkt \in bridgeMsgs : DeliverNativeSync(pkt))
    /\ WF_vars(\E req \in solirdMsgs : DeliverSolirdLocale(req))
    /\ WF_vars(WebViewReconcile)

Spec == Init /\ [][Next]_vars /\ Fairness

\* TEMPORAL LIVENESS PROPERTY:
\* Under weak fairness of bridge/HTTP delivery & WebView reconciliation,
\* all three surfaces (WebView, Native shell, solird IM) eventually converge
\* to the exact same locale and OTA epoch — zero permanent split-brain!
Liveness_CrossSurfaceConvergence ==
    <> (
        /\ nativeLocale = webLocale
        /\ solirdLocale = webLocale
        /\ nativeEpoch = activeOtaEpoch
    )

(* ========================================================================== *)
(* SAFETY INVARIANTS (INCLUDING HIDDEN / IMPLICIT INVARIANTS)                 *)
(* ========================================================================== *)

TypeOK ==
    /\ bundledSeq \in 1..MaxSeq
    /\ bundledKeyCount \in 1..MaxKeyCount
    /\ activeOtaEpoch \in 1..MaxEpoch
    /\ activeOtaSeq \in 1..MaxSeq
    /\ activeOtaKeyCount \in 1..MaxKeyCount
    /\ webLocale \in Locales
    /\ nativeLocale \in Locales
    /\ solirdLocale \in Locales
    /\ nativeSource \in {"bundled", "kv_override"}

\* HIDDEN INVARIANT 1: Zero Index Shift & Zero Out-of-Bounds Lookup
\* Native activeTable ALWAYS covers every compiled SolirTextKey (0..bundledKeyCount-1)
\* with verified append-only prefix identity.
Inv_NoIndexShiftOrOOB ==
    /\ nativeTableLen >= bundledKeyCount
    /\ nativePrefixOk = TRUE

\* HIDDEN INVARIANT 2: Zero Stale KV Resurrection After Native App Upgrade
\* Native shell NEVER renders a manifest_seq strictly older than its own compiled binary!
Inv_NoStaleKvResurrection ==
    nativeTableSeq >= bundledSeq

\* HIDDEN INVARIANT 3: Monotonic Epoch & Rollback Replay Protection
\* Native shell epoch NEVER exceeds activeOtaEpoch, and if a KV override is active,
\* its tableSeq matches a strictly newer verified OTA manifest (never stale v1 KV).
Inv_EpochAndSourceCoherence ==
    /\ nativeEpoch <= activeOtaEpoch
    /\ (nativeSource = "kv_override" => nativeTableSeq > bundledSeq)

\* HIDDEN INVARIANT 4: INV-09 Security Surface Guarantee
\* Every valid key index has a guaranteed non-empty, schema-consistent entry even
\* during cold restart, OTA rollback, or KV corruption.
Inv_SecuritySurfaceAlwaysDefined ==
    /\ nativeLocale \in Locales
    /\ nativeTableLen >= bundledKeyCount
    /\ nativePrefixOk = TRUE

\* HIDDEN INVARIANT 5: Orthogonal Lamport Monotonicity, Zero Locale Regression,
\* & Zero Mixed-Language Table Poisoning
Inv_LamportPrefBounds ==
    /\ nativePrefSeq <= webPrefSeq
    /\ solirdPrefSeq <= webPrefSeq
    /\ (nativePrefSeq = webPrefSeq => nativeLocale = webLocale)
    /\ (solirdPrefSeq = webPrefSeq => solirdLocale = webLocale)
    /\ (nativeSource = "kv_override" => (kvCache.present /\ kvCache.locale = nativeLocale))

\* Combined Safety Property
Safety ==
    /\ TypeOK
    /\ Inv_NoIndexShiftOrOOB
    /\ Inv_NoStaleKvResurrection
    /\ Inv_EpochAndSourceCoherence
    /\ Inv_SecuritySurfaceAlwaysDefined
    /\ Inv_LamportPrefBounds

=============================================================================
