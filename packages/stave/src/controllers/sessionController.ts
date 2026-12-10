import {
  BootstrapRequestSchema,
  BootstrapResponseSchema,
  ClefOp,
  CreateProjectRequestSchema,
  CreateSessionRequestSchema,
  DeleteSessionRequestSchema,
  ForkSessionRequestSchema,
  ProjectSchema,
  SessionSchema,
  StopSessionRequestSchema,
  SyncTopic,
  TurnEventSchema,
} from "@solir/protocol";
import {
  parseBootstrapState,
  resolveActiveSessionId,
  type ParsedBootstrapState,
} from "../clef/bootstrapMapper";
import { mapProject, mapSession } from "../clef/mappers";
import type { ParsedIntentRegistry } from "../intents";
import type { StaveState } from "../state/store";
import { deleteProject, setProjectArchived, setSessionArchived } from "./archiveHelpers";
import { resolveCliSelection, type CliSelectionPatch } from "./cliSelection";
import {
  addProjectDraftDir,
  pickProjectDirectory,
  removeProjectDraftDir,
  selectProject,
  setProjectDraft,
} from "./projectHelpers";
import { runWithErrorToast, type ControllerContext } from "./types";

type SessionHandlers = Pick<
  ParsedIntentRegistry,
  | "session.bootstrap"
  | "session.select"
  | "session.create"
  | "session.delete"
  | "session.setArchived"
  | "session.stop"
  | "session.fork"
  | "project.setDraft"
  | "project.addDraftDir"
  | "project.removeDraftDir"
  | "project.pickDirectory"
  | "project.select"
  | "project.create"
  | "project.setArchived"
  | "project.delete"
>;

function resolveBootstrapCliPatch(
  parsed: ParsedBootstrapState,
  current: StaveState
): Partial<CliSelectionPatch> {
  const activeProject = parsed.projects.find((p) => p.id === current.activeProjectId);
  if (activeProject?.coordinatorCli) {
    return resolveCliSelection(parsed.clis, activeProject.coordinatorCli) ?? {};
  }
  if (parsed.clis.length === 0) return {};
  const hasCurrent = parsed.clis.some((c) => c.id === current.selectedCli);
  let targetCli = parsed.clis[0]?.id;
  if (hasCurrent) {
    targetCli = current.selectedCli;
  }
  return resolveCliSelection(parsed.clis, targetCli) ?? {};
}

async function runBootstrap(ctx: ControllerContext): Promise<void> {
  await runWithErrorToast(ctx, "Failed to connect to local daemon", async () => {
    const boot = await ctx.clef.call({
      op: ClefOp.SESSION_BOOTSTRAP,
      reqSchema: BootstrapRequestSchema,
      reqInit: {},
      resSchema: BootstrapResponseSchema,
    });
    const parsed = parseBootstrapState(boot);
    const current = ctx.store.getState();
    const cliPatch = resolveBootstrapCliPatch(parsed, current);
    ctx.store.setState({
      connected: true,
      runtimeMode: "live",
      ...parsed,
      ...cliPatch,
      activeSessionId: resolveActiveSessionId(parsed.sessions, current.activeSessionId),
    });
    const hostCua = ctx.native.desktop.computerUse;
    if (hostCua) {
      let hostStatus = await hostCua.status();
      if (parsed.sandbox?.computerUse.enabled) {
        hostStatus = await hostCua.setEnabled(true);
      }
      ctx.store.setState({ computerUseHost: hostStatus });
    }
    await ctx.clef.sendSyncHello(
      [
        {
          $typeName: "solir.clef.v1.SyncCursor",
          topic: SyncTopic.SESSIONS,
          epoch: boot.daemonEpoch,
          lastSeq: 0n,
        },
      ],
      "stave"
    );
  });
}

function resolveCreateProjectDirs(
  fallbackDir: string,
  extraDirs: readonly string[] | undefined
): string[] {
  if (extraDirs && extraDirs.length > 0) return [...extraDirs];
  return [fallbackDir];
}

async function runCreateProject(
  ctx: ControllerContext,
  intent: Parameters<SessionHandlers["project.create"]>[0]
): Promise<void> {
  await runWithErrorToast(ctx, "Failed to create workspace", async () => {
    const dirs = resolveCreateProjectDirs(intent.dir, intent.dirs);
    const created = mapProject(
      await ctx.clef.call({
        op: ClefOp.PROJECT_CREATE,
        reqSchema: CreateProjectRequestSchema,
        reqInit: {
          name: intent.name,
          dir: dirs[0] ?? intent.dir,
          dirs,
          coordinatorTool: intent.coordinatorCli,
        },
        resSchema: ProjectSchema,
      })
    );
    const prev = ctx.store.getState();
    const cliPatch = resolveCliSelection(prev.clis, created.coordinatorCli);
    ctx.store.setState({
      projects: [created, ...prev.projects.filter((p) => p.id !== created.id)],
      activeProjectId: created.id,
      ...cliPatch,
      newProjectDialogOpen: false,
      newProjectName: "",
      newProjectDir: "",
      newProjectDirs: [],
    });
    ctx.showToast(`Added workspace "${created.name}"`);
  });
}

function nextSessionLocks(
  locks: Readonly<Record<string, true>>,
  sessionId: string,
  shouldLock: boolean
): Readonly<Record<string, true>> {
  if (!shouldLock) return locks;
  return { ...locks, [sessionId]: true };
}

async function runCreateSession(
  ctx: ControllerContext,
  intent: Parameters<SessionHandlers["session.create"]>[0]
): Promise<void> {
  await runWithErrorToast(ctx, "Failed to create session", async () => {
    const prev = ctx.store.getState();
    const projectId = intent.projectId ?? prev.activeProjectId ?? "";
    const targetProject = prev.projects.find((p) => p.id === projectId);
    const projectPatch = resolveCliSelection(prev.clis, targetProject?.coordinatorCli);
    const toolId = intent.cli ?? projectPatch?.selectedCli ?? prev.selectedCli;
    const created = mapSession(
      await ctx.clef.call({
        op: ClefOp.SESSION_CREATE,
        reqSchema: CreateSessionRequestSchema,
        reqInit: {
          title: intent.title,
          projectId,
          toolId,
        },
        resSchema: SessionSchema,
      })
    );
    const createdPatch = resolveCliSelection(prev.clis, created.cli);
    const nextLocks = nextSessionLocks(prev.cliLockedBySession, created.id, Boolean(intent.cli));
    ctx.store.setState({
      sessions: [created, ...prev.sessions.filter((s) => s.id !== created.id)],
      activeSessionId: created.id,
      ...createdPatch,
      cliLockedBySession: nextLocks,
      activeTab: "chat",
      mobileDrawerOpen: false,
      blockIdsBySession: { ...prev.blockIdsBySession, [created.id]: [] },
    });
    ctx.showToast(`Created session "${created.title}"`);
  });
}

export function createSessionHandlers(ctx: ControllerContext): SessionHandlers {
  return {
    "session.bootstrap": () => runBootstrap(ctx),
    "session.select": (intent) => {
      const prev = ctx.store.getState();
      const targetSession = prev.sessions.find((s) => s.id === intent.sessionId);
      const cliPatch = resolveCliSelection(prev.clis, targetSession?.cli);
      const nextProjectId = targetSession?.projectId ?? prev.activeProjectId;
      ctx.store.setState({
        activeSessionId: intent.sessionId,
        activeProjectId: nextProjectId,
        ...cliPatch,
        activeTab: "chat",
        mobileDrawerOpen: false,
      });
    },
    "session.create": (intent) => runCreateSession(ctx, intent),
    "session.delete": (intent) =>
      runWithErrorToast(ctx, "Failed to remove session", async () => {
        await ctx.clef.call({
          op: ClefOp.SESSION_DELETE,
          reqSchema: DeleteSessionRequestSchema,
          reqInit: { sessionId: intent.sessionId },
          resSchema: SessionSchema,
        });
        const prev = ctx.store.getState();
        const remaining = prev.sessions.filter((s) => s.id !== intent.sessionId);
        let nextActive = prev.activeSessionId;
        if (prev.activeSessionId === intent.sessionId) {
          nextActive = remaining.find((s) => !s.archived)?.id ?? "";
        }
        ctx.store.setState({ sessions: remaining, activeSessionId: nextActive });
        ctx.showToast("Session removed");
      }),
    "session.setArchived": (intent) => setSessionArchived(ctx, intent),
    "session.stop": (intent) =>
      runWithErrorToast(ctx, "Failed to stop session", async () => {
        await ctx.clef.call({
          op: ClefOp.SESSION_STOP,
          reqSchema: StopSessionRequestSchema,
          reqInit: { sessionId: intent.sessionId },
          resSchema: TurnEventSchema,
        });
        ctx.store.setState({ isStreaming: false });
      }),
    "session.fork": (intent) =>
      runWithErrorToast(ctx, "Failed to fork session", async () => {
        const forked = mapSession(
          await ctx.clef.call({
            op: ClefOp.SESSION_FORK,
            reqSchema: ForkSessionRequestSchema,
            reqInit: { sessionId: intent.sessionId, newWorktree: intent.newWorktree },
            resSchema: SessionSchema,
          })
        );
        const prev = ctx.store.getState();
        ctx.store.setState({ sessions: [forked, ...prev.sessions], activeSessionId: forked.id });
      }),
    "project.setDraft": (intent) => setProjectDraft(ctx, intent),
    "project.addDraftDir": (intent) => addProjectDraftDir(ctx, intent),
    "project.removeDraftDir": (intent) => removeProjectDraftDir(ctx, intent),
    "project.pickDirectory": () => pickProjectDirectory(ctx),
    "project.select": (intent) => selectProject(ctx, intent),
    "project.create": (intent) => runCreateProject(ctx, intent),
    "project.setArchived": (intent) => setProjectArchived(ctx, intent),
    "project.delete": (intent) => deleteProject(ctx, intent),
  };
}
