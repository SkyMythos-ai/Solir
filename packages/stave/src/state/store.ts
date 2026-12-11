// @solir/stave Store — Per-ObjectGraph zustand/vanilla store (INV-02, INV-05, INV-07, INV-08, INV-09)
import { createStore } from "zustand/vanilla";
import type { Capabilities } from "@solir/native-spec";
import type { ServerApprovedStamp, StaveState, StaveStoreApi } from "./types";

export {
  applyCausalEnvelope,
  assertInv08StateSafety,
  MAX_STATE_PAYLOAD_BYTES,
} from "./causalEnvelope";
export type {
  AuthoritativeApprovalRecord,
  PrimaryTab,
  ServerApprovedStamp,
  SettingsSection,
  StaveState,
  StaveStoreApi,
  WorkbenchTab,
} from "./types";

export function mintServerApprovedStamp(signature: string): ServerApprovedStamp {
  if (!signature || signature.trim().length < 6) {
    throw new Error("INV-09 violation: server signature required to confirm approval");
  }
  return signature as ServerApprovedStamp;
}

export function createInitialState(capabilities: Capabilities): StaveState {
  return {
    connected: false,
    runtimeMode: "demo",
    activeTab: "chat",
    activeSessionId: "sess-solir-welcome",
    activeProjectId: null,
    selectedCli: "claude",
    selectedModel: "claude-sonnet-4-6",
    selectedEffort: "high",
    composerAttachments: [],
    composerMountedSkills: [],
    composerMountedMcps: [],
    themePreference: "system",
    localePreference: "system",
    resolvedLocale: "en-US",
    localePrefSeq: 0,
    searchQuery: "",
    sidebarOpenDesktop: true,
    mobileDrawerOpen: false,
    workbenchOpen: true,
    workbenchTab: "diff",
    sideChatOpen: false,
    spotlightOpen: false,
    newProjectDialogOpen: false,
    newProjectName: "",
    newProjectDir: "",
    newProjectDirs: [],
    settingsDialogOpen: false,
    settingsSection: "maas",
    activeApprovalModalId: null,
    toastMessage: null,
    isStreaming: false,
    streamingBySession: {},
    permissionMode: "standard",
    sandbox: null,
    computerUseHost: null,
    computerUseBusy: false,
    tools: [],
    miseDetected: false,
    toolInstallLogs: {},
    configuredSecrets: {},
    capabilities,
    projects: [],
    sessions: [],
    employees: [],
    diffs: [],
    files: [],
    clis: [],
    maas: { providers: [], cliRouting: {} },
    maasBusyAction: null,
    skills: [],
    mcpServers: [],
    p2p: {
      product: "Solir",
      architecture: "Stave x Clef",
      transport: "unix-socket / iroh-pqc",
      mode: "local-first",
      byoRelayUrl: "",
      pqcHandshake: "X25519+ML-KEM-1024",
      pqcUpdater: "TUF+Ed25519+ML-DSA-87",
    },
    blockIdsBySession: {},
    blocksById: {},
    lastSeqBySession: {},
    processedIdempotencyKeys: {},
    cliLockedBySession: {},
    approvalsById: {},
    usageBySession: {},
    threadsBySession: {},
    sideChatBlocks: [],
  };
}

export function createStaveStore(capabilities: Capabilities): StaveStoreApi {
  return createStore<StaveState>(() => createInitialState(capabilities));
}
