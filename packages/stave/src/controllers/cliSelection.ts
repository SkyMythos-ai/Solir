import type { CLIRuntimeInfo } from "@solir/protocol";
import type { StaveState } from "../state/types";

export interface CliSelectionPatch {
  readonly selectedCli: string;
  readonly selectedModel: string;
  readonly selectedEffort: string;
}

function resolveAutoCliId(clis: readonly CLIRuntimeInfo[]): string {
  const ready = clis.find((c) => c.found && c.enabled);
  if (ready) return ready.id;
  const enabled = clis.find((c) => c.enabled);
  if (enabled) return enabled.id;
  return clis[0]?.id ?? "claude";
}

export function resolveCliSelection(
  clis: readonly CLIRuntimeInfo[],
  targetCli: string | undefined
): CliSelectionPatch | null {
  const normalized = (targetCli ?? "").trim().toLowerCase();
  if (!normalized) return null;
  let nextCli = normalized;
  if (normalized === "auto") {
    nextCli = resolveAutoCliId(clis);
  }
  const cliEntry = clis.find((c) => c.id === nextCli);
  return {
    selectedCli: nextCli,
    selectedModel: cliEntry?.defaultModel ?? "",
    selectedEffort: cliEntry?.defaultEffort ?? "",
  };
}

export function resolveModelEffortLevels(
  cliEntry: CLIRuntimeInfo | undefined,
  model: string
): readonly string[] {
  if (!cliEntry) return [];
  const activeModel = model || cliEntry.defaultModel;
  if (Object.hasOwn(cliEntry.modelEffortLevels, activeModel)) {
    return cliEntry.modelEffortLevels[activeModel] ?? [];
  }
  return cliEntry.effortLevels;
}

export function resolveEffortForModel(
  cliEntry: CLIRuntimeInfo | undefined,
  model: string,
  currentEffort: string
): string {
  const allowed = resolveModelEffortLevels(cliEntry, model);
  if (allowed.length === 0) return "";
  if (currentEffort && allowed.includes(currentEffort)) return currentEffort;
  return "";
}

type SessionCliLockSlice = Pick<
  StaveState,
  | "activeProjectId"
  | "projects"
  | "activeSessionId"
  | "sessions"
  | "blockIdsBySession"
  | "cliLockedBySession"
>;

function isProjectCliLocked(
  activeProjectId: string | null,
  projects: SessionCliLockSlice["projects"]
): boolean {
  if (!activeProjectId) return false;
  const project = projects.find((p) => p.id === activeProjectId);
  const coord = (project?.coordinatorCli ?? "").trim().toLowerCase();
  if (!coord) return false;
  return coord !== "auto";
}

export function isSessionCliLocked(state: SessionCliLockSlice): boolean {
  if (isProjectCliLocked(state.activeProjectId, state.projects)) return true;
  const sid = state.activeSessionId;
  if (!sid) return false;
  if (state.cliLockedBySession[sid]) return true;
  const blocks = state.blockIdsBySession[sid];
  if (blocks && blocks.length > 0) return true;
  const session = state.sessions.find((s) => s.id === sid);
  return Boolean(session && session.eventCount > 0);
}
