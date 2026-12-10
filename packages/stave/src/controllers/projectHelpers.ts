import {
  ClefOp,
  ListFilesRequestSchema,
  ListFilesResponseSchema,
  ListThreadsRequestSchema,
  ListThreadsResponseSchema,
  ProjectDiffRequestSchema,
  ProjectDiffResponseSchema,
} from "@solir/protocol";
import { mapSessionThread } from "../clef/catalogMappers";
import type { ParsedIntentByKind } from "../intents";
import { resolveCliSelection } from "./cliSelection";
import { runWithErrorToast, type ControllerContext } from "./types";

function appendDraftDirList(existing: readonly string[], dir: string): readonly string[] {
  const clean = dir.trim();
  if (!clean || existing.includes(clean)) return existing;
  return [...existing, clean];
}

export function setProjectDraft(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.setDraft">
): void {
  ctx.store.setState((s) => ({
    newProjectName: intent.name ?? s.newProjectName,
    newProjectDir: intent.dir ?? s.newProjectDir,
  }));
}

export function addProjectDraftDir(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.addDraftDir">
): void {
  ctx.store.setState((s) => {
    const nextDirs = appendDraftDirList(s.newProjectDirs, intent.dir);
    return {
      newProjectDirs: nextDirs,
      newProjectDir: nextDirs[0] ?? s.newProjectDir,
    };
  });
}

export function removeProjectDraftDir(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.removeDraftDir">
): void {
  ctx.store.setState((s) => {
    const nextDirs = s.newProjectDirs.filter((d) => d !== intent.dir);
    return {
      newProjectDirs: nextDirs,
      newProjectDir: nextDirs[0] ?? "",
    };
  });
}

export async function pickProjectDirectory(ctx: ControllerContext): Promise<void> {
  const picked = await ctx.native.desktop.file?.pickDirectory();
  if (!picked) return;
  addProjectDraftDir(ctx, { kind: "project.addDraftDir", dir: picked });
}

function mapFileKind(isDir: boolean): "directory" | "file" {
  if (isDir) return "directory";
  return "file";
}

export async function selectProject(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.select">
): Promise<void> {
  const prev = ctx.store.getState();
  const targetProject = prev.projects.find((p) => p.id === intent.projectId);
  const cliPatch = resolveCliSelection(prev.clis, targetProject?.coordinatorCli);
  ctx.store.setState({
    activeProjectId: intent.projectId,
    ...cliPatch,
  });
  if (!intent.projectId) return;
  const projectId = intent.projectId;
  const sessionId = prev.activeSessionId;

  await runWithErrorToast(ctx, "Failed to load project workspace", async () => {
    const [diffRes, filesRes, threadsRes] = await Promise.all([
      ctx.clef.call({
        op: ClefOp.PROJECT_DIFF,
        reqSchema: ProjectDiffRequestSchema,
        reqInit: { projectId, sessionId },
        resSchema: ProjectDiffResponseSchema,
      }),
      ctx.clef.call({
        op: ClefOp.PROJECT_LIST_FILES,
        reqSchema: ListFilesRequestSchema,
        reqInit: { projectId, relPath: "" },
        resSchema: ListFilesResponseSchema,
      }),
      ctx.clef.call({
        op: ClefOp.PROJECT_LIST_THREADS,
        reqSchema: ListThreadsRequestSchema,
        reqInit: { projectId },
        resSchema: ListThreadsResponseSchema,
      }),
    ]);

    ctx.store.setState((s) => ({
      diffs: diffRes.files.map((f) => ({
        path: f.path,
        added: f.added,
        deleted: f.deleted,
        patch: f.patch,
      })),
      files: filesRes.files.map((f) => ({
        path: f.path,
        name: f.name,
        kind: mapFileKind(f.isDir),
        size: Number(f.size),
        language: f.language || undefined,
      })),
      threadsBySession: {
        ...s.threadsBySession,
        [sessionId]: threadsRes.threads.map(mapSessionThread),
      },
    }));
  });
}
