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
import { syncClisFromTools } from "./toolsSync";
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

export function updateSessionStreaming(
  state: Pick<StaveState, "streamingBySession" | "activeSessionId">,
  sessionId: string,
  running: boolean
): Pick<StaveState, "streamingBySession" | "isStreaming"> {
  const nextStreaming = { ...state.streamingBySession };
  if (sessionId) {
    if (running) {
      nextStreaming[sessionId] = true;
    } else {
      delete nextStreaming[sessionId];
    }
  }
  return {
    streamingBySession: nextStreaming,
    isStreaming: Boolean(nextStreaming[state.activeSessionId]),
  };
}

function resolveTurnSessionId(state: StaveState, delta: SyncDelta, eventSessionId: string): string {
  if (eventSessionId) return eventSessionId;
  if (delta.sessionId) return delta.sessionId;
  return state.activeSessionId;
}

function applyTurnStarted(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const ev = fromBinary(TurnEventSchema, delta.payload);
  const sid = resolveTurnSessionId(state, delta, ev.sessionId);
  return updateSessionStreaming(state, sid, true);
}

function applyItemStarted(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const block = mapStreamBlock(fromBinary(StreamBlockSchema, delta.payload));
  assertInv08StateSafety(block);
  const existing = state.blockIdsBySession[block.sessionId] ?? [];
  const nextIds = appendUniqueBlockId(existing, block.id);
  return {
    ...updateSessionStreaming(state, block.sessionId, true),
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
  const existing = state.blockIdsBySession[block.sessionId] ?? [];
  const nextIds = appendUniqueBlockId(existing, block.id);
  return {
    blocksById: { ...state.blocksById, [block.id]: { ...block, streaming: false } },
    blockIdsBySession: { ...state.blockIdsBySession, [block.sessionId]: nextIds },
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

function resolveTurnToast(state: StaveState, sid: string, errMsg: string): string | null {
  if (errMsg) return errMsg;
  if (sid === state.activeSessionId) return null;
  return state.toastMessage;
}

function applyTurnCompleted(state: StaveState, delta: SyncDelta): Partial<StaveState> {
  const ev = fromBinary(TurnEventSchema, delta.payload);
  const sid = resolveTurnSessionId(state, delta, ev.sessionId);
  const streamingPatch = updateSessionStreaming(state, sid, false);
  const toastMessage = resolveTurnToast(state, sid, ev.error);
  if (!ev.usage || Number(ev.usage.totalTokens) <= 0) {
    return { ...streamingPatch, toastMessage };
  }
  const inputTokens = Number(ev.usage.inputTokens);
  const cachedTokens = Number(ev.usage.cachedTokens);
  const outputTokens = Number(ev.usage.outputTokens);
  const usedTokens = Number(ev.usage.totalTokens);
  const contextWindow = Number(ev.usage.contextWindow);
  return {
    ...streamingPatch,
    toastMessage,
    usageBySession: {
      ...state.usageBySession,
      [sid]: {
        cli: ev.usage.cli || state.selectedCli,
        model: ev.usage.model || state.selectedModel,
        inputTokens,
        cachedTokens,
        outputTokens,
        usedTokens,
        contextWindow,
        source: "reported",
      },
    },
  };
}

const DELTA_REDUCERS: Readonly<Record<number, DeltaReducer>> = {
  [SyncDeltaOp.TURN_STARTED]: applyTurnStarted,
  [SyncDeltaOp.ITEM_STARTED]: applyItemStarted,
  [SyncDeltaOp.ITEM_DELTA]: applyItemDelta,
  [SyncDeltaOp.ITEM_COMPLETED]: applyItemCompleted,
  [SyncDeltaOp.TURN_COMPLETED]: applyTurnCompleted,
  [SyncDeltaOp.APPROVAL_UPDATED]: applyApprovalUpdated,
  [SyncDeltaOp.SESSION_UPDATED]: applySessionUpdated,
  [SyncDeltaOp.PROJECT_UPDATED]: applyProjectUpdated,
  [SyncDeltaOp.SANDBOX_UPDATED]: (_s, d) => ({
    sandbox: mapSandboxSettings(fromBinary(SandboxSettingsSchema, d.payload)),
  }),
  [SyncDeltaOp.TOOL_UPDATED]: (s, d) => {
    const res = fromBinary(ListToolsResponseSchema, d.payload);
    const tools = res.tools.map(mapToolEntry);
    return {
      tools,
      miseDetected: res.miseDetected,
      clis: syncClisFromTools(s.clis, tools),
    };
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
