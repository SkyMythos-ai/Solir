--------------------------- MODULE ClefSync ---------------------------
EXTENDS Naturals, FiniteSets

CONSTANTS
  MaxEpoch,
  MaxSeq,
  MaxNonces,
  WorkspacePaths,
  ProtectedPaths

AllPaths == WorkspacePaths \cup ProtectedPaths

VARIABLES
  epoch,
  serverSeq,
  clientEpoch,
  clientSeq,
  discoveryGranted,
  hostScanned,
  pathGrants,
  runState,
  nonceIssued,
  nonceConsumed,
  deviceSigned,
  daemonStamped

vars == <<
  epoch, serverSeq, clientEpoch, clientSeq,
  discoveryGranted, hostScanned, pathGrants,
  runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped
>>

TypeOK ==
  /\ epoch \in 1..MaxEpoch
  /\ serverSeq \in 0..MaxSeq
  /\ clientEpoch \in 1..MaxEpoch
  /\ clientSeq \in 0..MaxSeq
  /\ discoveryGranted \in BOOLEAN
  /\ hostScanned \in BOOLEAN
  /\ pathGrants \subseteq AllPaths
  /\ runState \in {"idle", "waiting_approval", "resumed", "rejected"}
  /\ nonceIssued \in 0..MaxNonces
  /\ nonceConsumed \in 0..MaxNonces
  /\ deviceSigned \in BOOLEAN
  /\ daemonStamped \in BOOLEAN

Init ==
  /\ epoch = 1
  /\ serverSeq = 0
  /\ clientEpoch = 1
  /\ clientSeq = 0
  /\ discoveryGranted = FALSE
  /\ hostScanned = FALSE
  /\ pathGrants = {}
  /\ runState = "idle"
  /\ nonceIssued = 0
  /\ nonceConsumed = 0
  /\ deviceSigned = FALSE
  /\ daemonStamped = FALSE

\* Daemon publishes a monotonic causal SyncDelta event.
ServerPublish ==
  /\ serverSeq < MaxSeq
  /\ serverSeq' = serverSeq + 1
  /\ UNCHANGED <<epoch, clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* Daemon restarts, bumping epoch and resetting ring sequence.
DaemonRestart ==
  /\ epoch < MaxEpoch
  /\ epoch' = epoch + 1
  /\ serverSeq' = 0
  /\ UNCHANGED <<clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* Client catches up in-epoch via SyncDelta replay (strictly monotonic).
ClientSyncDelta ==
  /\ clientEpoch = epoch
  /\ clientSeq < serverSeq
  /\ clientSeq' = clientSeq + 1
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, discoveryGranted, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* Client recovers from daemon epoch jump via SyncSnapshot hydration.
ClientSyncSnapshot ==
  /\ clientEpoch /= epoch
  /\ clientEpoch' = epoch
  /\ clientSeq' = serverSeq
  /\ UNCHANGED <<epoch, serverSeq, discoveryGranted, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* User explicitly opts in to host tool discovery.
GrantDiscovery ==
  /\ discoveryGranted = FALSE
  /\ discoveryGranted' = TRUE
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* Host PATH scan is guarded by explicit DiscoveryAccess consent.
RunHostScan ==
  /\ discoveryGranted = TRUE
  /\ hostScanned = FALSE
  /\ hostScanned' = TRUE
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, pathGrants, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* Sandbox grants a path only if it is outside ProtectedPaths.
GrantExternalPath(p) ==
  /\ p \in AllPaths
  /\ p \notin ProtectedPaths
  /\ pathGrants' = pathGrants \cup {p}
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, hostScanned, runState, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

\* High-risk action suspends run and issues a fresh single-use nonce.
RequestApproval ==
  /\ runState = "idle"
  /\ nonceIssued < MaxNonces
  /\ runState' = "waiting_approval"
  /\ nonceIssued' = nonceIssued + 1
  /\ deviceSigned' = FALSE
  /\ daemonStamped' = FALSE
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, nonceConsumed>>

\* Native TrustModule signs the active challenge with device Ed25519 key.
DeviceSignApproval ==
  /\ runState = "waiting_approval"
  /\ deviceSigned = FALSE
  /\ deviceSigned' = TRUE
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, runState, nonceIssued, nonceConsumed, daemonStamped>>

\* Clef gateway verifies signature & single-use nonce before stamping and resuming (INV-09).
VerifyAndResume ==
  /\ runState = "waiting_approval"
  /\ deviceSigned = TRUE
  /\ nonceConsumed < nonceIssued
  /\ nonceConsumed' = nonceIssued
  /\ daemonStamped' = TRUE
  /\ runState' = "resumed"
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, nonceIssued, deviceSigned>>

\* Spoofed or replayed approval attempt (without fresh device signature) is rejected.
RejectInvalidApproval ==
  /\ runState = "waiting_approval"
  /\ deviceSigned = FALSE
  /\ runState' = "rejected"
  /\ UNCHANGED <<epoch, serverSeq, clientEpoch, clientSeq, discoveryGranted, hostScanned, pathGrants, nonceIssued, nonceConsumed, deviceSigned, daemonStamped>>

Next ==
  \/ ServerPublish
  \/ DaemonRestart
  \/ ClientSyncDelta
  \/ ClientSyncSnapshot
  \/ GrantDiscovery
  \/ RunHostScan
  \/ \E p \in AllPaths : GrantExternalPath(p)
  \/ RequestApproval
  \/ DeviceSignApproval
  \/ VerifyAndResume
  \/ RejectInvalidApproval

Spec ==
  Init /\ [][Next]_vars /\ WF_vars(ClientSyncDelta) /\ WF_vars(ClientSyncSnapshot)

\* Safety Invariants
CausalMonotonicity ==
  (clientEpoch = epoch) => (clientSeq <= serverSeq)

NoUnsignedApproval ==
  (runState = "resumed" \/ daemonStamped) =>
    (deviceSigned /\ nonceConsumed = nonceIssued /\ nonceConsumed > 0)

ProtectedPathsBlocked ==
  /\ (pathGrants \cap ProtectedPaths) = {}
  /\ (hostScanned => discoveryGranted)

\* Temporal Liveness
EventualSync ==
  (clientEpoch /= epoch \/ clientSeq < serverSeq) ~> (clientEpoch = epoch /\ clientSeq = serverSeq)
=========================================================================
