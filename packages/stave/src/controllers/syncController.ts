import {
  ApprovalRecordSchema,
  BootstrapResponseSchema,
  fromBinary,
  ItemDeltaSchema,
  ListToolsResponseSchema,
  LocaleSettingsSchema,
  ProjectSchema,
  SandboxSettingsSchema,
  SessionSchema,
  StreamBlockSchema,
  SyncDeltaOp,
  ToolLogDeltaSchema,
  TurnEventSchema,
  type SyncDelta,
  type SyncSnapshot,
} from "@solir/protocol";
import {
  assertInv08StateSafety,
  type AuthoritativeApprovalRecord,
  type StaveState,
  type StaveStoreApi,
} from "../state/store";
import { parseBootstrapState, resolveActiveSessionId } from "../clef/bootstrapMapper";
import {
  mapApprovalRecord,
  mapProject,
  mapSandboxSettings,
  mapSession,
  mapStreamBlock,
  mapToolEntry,
} from "../clef/mappers";

type DeltaReducer = (state: StaveState, delta: SyncDelta) => Partial<StaveState>;

function appendUniqueBlockId(ids: readonly string[], id: string): readonly string[] {
  if (ids.includes(id)) return ids;
  return [...ids, id];
}

function applyItemStarted(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const block = mapStreamBlock(fromBinary(StreamBlockSchema, delta.payload));
  assertInv08StateSafety(block);
  const existing = state.blockIdsBySession[block.sessionId] ?? [];
  const nextIds = appendUniqueBlockId(existing, block.id);
  return {
    isStreaming: true,
    blocksById: { ...state.blocksById, [block.id]: block },
    blockIdsBySession: { ...state.blockIdsBySession, [block.sessionId]: nextIds },
  };
}

function applyItemDelta(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const item = fromBinary(ItemDeltaSchema, delta.payload);
  const prev = state.blocksById[item.blockId];
  if (!prev) return {};
  const updated = { ...prev, content: prev.content + item.delta, streaming: true };
  assertInv08StateSafety(updated);
  return { blocksById: { ...state.blocksById, [item.blockId]: updated } };
}

function applyItemCompleted(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const block = mapStreamBlock(fromBinary(StreamBlockSchema, delta.payload));
  assertInv08StateSafety(block);
  return {
    blocksById: { ...state.blocksById, [block.id]: { ...block, streaming: false } },
  };
}

function applyApprovalUpdated(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const mapped = mapApprovalRecord(fromBinary(ApprovalRecordSchema, delta.payload));
  const record: AuthoritativeApprovalRecord = { ...mapped, submitting: false };
  return { approvalsById: { ...state.approvalsById, [record.id]: record } };
}

function applySessionUpdated(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const sess = mapSession(fromBinary(SessionSchema, delta.payload));
  const filtered = state.sessions.filter((s) => s.id !== sess.id);
  return { sessions: [sess, ...filtered] };
}

function applyProjectUpdated(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const proj = mapProject(fromBinary(ProjectSchema, delta.payload));
  const filtered = state.projects.filter((p) => p.id !== proj.id);
  return { projects: [proj, ...filtered] };
}

function applyToolLog(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const log = fromBinary(ToolLogDeltaSchema, delta.payload);
  if (!log.line) return {};
  const prev = state.toolInstallLogs[log.toolId] ?? [];
  const next = [...prev.slice(-199), log.line];
  return { toolInstallLogs: { ...state.toolInstallLogs, [log.toolId]: next } };
}

const DELTA_REDUCERS: Readonly<Record<number, DeltaReducer>> = {
  [SyncDeltaOp.TURN_STARTED]: () => ({ isStreaming: true }),
  [SyncDeltaOp.ITEM_STARTED]: applyItemStarted,
  [SyncDeltaOp.ITEM_DELTA]: applyItemDelta,
  [SyncDeltaOp.ITEM_COMPLETED]: applyItemCompleted,
  [SyncDeltaOp.TURN_COMPLETED]: (_s, d) => {
    const ev = fromBinary(TurnEventSchema, d.payload);
    return { isStreaming: false, toastMessage: ev.error || null };
  },
  [SyncDeltaOp.APPROVAL_UPDATED]: applyApprovalUpdated,
  [SyncDeltaOp.SESSION_UPDATED]: applySessionUpdated,
  [SyncDeltaOp.PROJECT_UPDATED]: applyProjectUpdated,
  [SyncDeltaOp.SANDBOX_UPDATED]: (_s, d) => ({
    sandbox: mapSandboxSettings(fromBinary(SandboxSettingsSchema, d.payload)),
  }),
  [SyncDeltaOp.TOOL_UPDATED]: (_s, d) => {
    const res = fromBinary(ListToolsResponseSchema, d.payload);
    return { tools: res.tools.map(mapToolEntry), miseDetected: res.miseDetected };
  },
  [SyncDeltaOp.TOOL_LOG]: applyToolLog,
  [SyncDeltaOp.LOCALE_UPDATED]: (s, d) => {
    const pref = fromBinary(LocaleSettingsSchema, d.payload);
    if (Number(pref.prefSeq) < s.localePrefSeq) return {};
    return { localePrefSeq: Number(pref.prefSeq) };
  },
};

export function applySyncDeltaToStore(store: StaveStoreApi, delta: SyncDelta): void {
  const seq = Number(delta.seq);
  const sid = delta.sessionId;
  store.setState((state) => {
    if (sid && seq > 0 && seq <= (state.lastSeqBySession[sid] ?? 0)) {
      return state;
    }
    const reducer = DELTA_REDUCERS[delta.op];
    if (!reducer) return state;
    const patch = reducer(state, delta);
    let nextSeqs = state.lastSeqBySession;
    if (sid) {
      nextSeqs = {
        ...state.lastSeqBySession,
        [sid]: Math.max(state.lastSeqBySession[sid] ?? 0, seq),
      };
    }
    return { ...state, ...patch, lastSeqBySession: nextSeqs };
  });
}

export function applyBootstrapSnapshotToStore(store: StaveStoreApi, snapshot: SyncSnapshot): void {
  const boot = fromBinary(BootstrapResponseSchema, snapshot.payload);
  const parsed = parseBootstrapState(boot);
  store.setState((state) => ({
    connected: true,
    runtimeMode: "live",
    ...parsed,
    sandbox: parsed.sandbox ?? state.sandbox,
    activeSessionId: resolveActiveSessionId(parsed.sessions, state.activeSessionId),
  }));
}
