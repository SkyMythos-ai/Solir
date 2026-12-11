// @solir/stave ObjectGraph — Thin DI Composition Root (INV-02: Zero Module-Level Mutable Singletons)
import { SyncDeltaOp, type EventEnvelope, type StreamBlock, type SyncDelta } from "@solir/protocol";
import { parseThemePreference, type Capabilities, type NativeModules } from "@solir/native-spec";
import {
  createSolirI18n,
  LOCALE_STORAGE_KEY,
  parseLocalePreference,
  resolveLocale,
  type I18nInstance,
} from "@solir/i18n";
import { HandleLRUCache } from "../cache/lru";
import { ClefClient } from "../clef/client";
import { createApprovalHandlers } from "../controllers/approvalController";
import { createChatHandlers } from "../controllers/chatController";
import { createComposerHandlers } from "../controllers/composerController";
import { createMaasHandlers } from "../controllers/maasController";
import { refreshProjectWorkspace } from "../controllers/projectHelpers";
import { createSandboxHandlers } from "../controllers/sandboxController";
import { createSecretsHandlers } from "../controllers/secretsController";
import { createSessionHandlers } from "../controllers/sessionController";
import type { ControllerContext } from "../controllers/types";
import {
  applyBootstrapSnapshotToStore,
  applySyncDeltaToStore,
} from "../controllers/syncController";
import { createToolsHandlers } from "../controllers/toolsController";
import { createUIHandlers } from "../controllers/uiController";
import {
  createIntentDispatcher,
  type IntentDispatcher,
  type ParsedIntentRegistry,
} from "../intents";
import { StaveScheduler } from "../scheduler";
import {
  applyCausalEnvelope,
  assertInv08StateSafety,
  createStaveStore,
  type StaveState,
  type StaveStoreApi,
} from "../state/store";

export interface ObjectGraphDeps {
  readonly native: NativeModules;
  readonly capabilities: Capabilities;
  readonly seedBlocks?: Readonly<Record<string, readonly StreamBlock[]>>;
}

export interface StaveObjectGraph {
  readonly dispatcher: IntentDispatcher;
  readonly clef: ClefClient;
  readonly cache: HandleLRUCache;
  readonly scheduler: StaveScheduler;
  readonly i18n: I18nInstance;
  readonly getState: () => StaveState;
  readonly subscribe: StaveStoreApi["subscribe"];
  readonly applyEnvelope: (env: EventEnvelope) => void;
  readonly dispose: () => void;
}

function seedInitialBlocks(
  store: StaveStoreApi,
  seedBlocks?: Readonly<Record<string, readonly StreamBlock[]>>
): void {
  if (!seedBlocks) return;
  const blocksById: Record<string, StreamBlock> = {};
  const blockIdsBySession: Record<string, string[]> = {};
  for (const [sessionId, list] of Object.entries(seedBlocks)) {
    blockIdsBySession[sessionId] = list.map((b) => {
      assertInv08StateSafety(b);
      blocksById[b.id] = b;
      return b.id;
    });
  }
  store.setState({ blocksById, blockIdsBySession });
}

export function createObjectGraph(deps: ObjectGraphDeps): StaveObjectGraph {
  const store = createStaveStore(deps.capabilities);
  const cache = new HandleLRUCache();
  const scheduler = new StaveScheduler();
  let toastHandle: { cancel(): void } | null = null;

  const clearToastTimer = () => {
    toastHandle?.cancel();
    toastHandle = null;
  };
  const showToast = (message: string) => {
    clearToastTimer();
    store.setState({ toastMessage: message });
    toastHandle = scheduler.schedule(3200, () => store.setState({ toastMessage: null }));
  };

  let syncContext: ControllerContext | null = null;
  const handleSyncDelta = (delta: SyncDelta) => {
    applySyncDeltaToStore(store, delta);
    if (!syncContext || delta.op !== SyncDeltaOp.TURN_COMPLETED) return;
    const state = store.getState();
    if (!state.activeProjectId) return;
    const completedSess = state.sessions.find((s) => s.id === delta.sessionId);
    const sameProject = completedSess?.projectId === state.activeProjectId;
    if (sameProject || delta.sessionId === state.activeSessionId) {
      void refreshProjectWorkspace(syncContext, state.activeProjectId, state.activeSessionId);
    }
  };

  const clef = new ClefClient(deps.native, {
    onSyncDelta: handleSyncDelta,
    onSyncSnapshot: (snap) => applyBootstrapSnapshotToStore(store, snap),
  });

  seedInitialBlocks(store, deps.seedBlocks);
  const themePreference = parseThemePreference(deps.native.storage.getString("color-scheme"));
  const localePreference = parseLocalePreference(deps.native.storage.getString(LOCALE_STORAGE_KEY));
  const resolvedLocale = resolveLocale(localePreference);
  const i18n = createSolirI18n(resolvedLocale);
  store.setState({ themePreference, localePreference, resolvedLocale });

  const ctx: ControllerContext = { store, clef, native: deps.native, i18n, showToast };
  syncContext = ctx;
  const registry: ParsedIntentRegistry = {
    ...createSessionHandlers(ctx),
    ...createChatHandlers(ctx),
    ...createComposerHandlers(ctx),
    ...createMaasHandlers(ctx),
    ...createUIHandlers(ctx, clearToastTimer),
    ...createApprovalHandlers(ctx),
    ...createSandboxHandlers(ctx),
    ...createSecretsHandlers(ctx),
    ...createToolsHandlers(ctx),
  };

  return {
    dispatcher: createIntentDispatcher(registry, showToast),
    clef,
    cache,
    scheduler,
    i18n,
    getState: () => store.getState(),
    subscribe: store.subscribe,
    applyEnvelope: (env) => store.setState((s) => applyCausalEnvelope(s, env)),
    dispose: () => {
      clef.dispose();
      clearToastTimer();
      scheduler.disposeAll();
      cache.clear();
    },
  };
}
