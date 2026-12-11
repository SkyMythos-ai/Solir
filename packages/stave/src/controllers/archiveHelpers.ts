import {
  ClefOp,
  DeleteProjectRequestSchema,
  ProjectSchema,
  SessionSchema,
  SetProjectArchivedRequestSchema,
  SetSessionArchivedRequestSchema,
} from "@solir/protocol";
import { mapProject, mapSession } from "../clef/mappers";
import type { ParsedIntentByKind } from "../intents";
import { runWithErrorToast, type ControllerContext } from "./types";

function pickNextUnarchivedSessionId(
  sessions: readonly { readonly id: string; readonly archived?: boolean }[]
): string {
  const next = sessions.find((s) => !s.archived);
  if (next) return next.id;
  return "";
}

function replaceOrPrepend<T extends { readonly id: string }>(
  items: readonly T[],
  updated: T
): readonly T[] {
  let found = false;
  const mapped = items.map((item) => {
    if (item.id === updated.id) {
      found = true;
      return updated;
    }
    return item;
  });
  if (found) return mapped;
  return [updated, ...mapped];
}

export async function setSessionArchived(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"session.setArchived">
): Promise<void> {
  await runWithErrorToast(ctx, "Failed to update session archive state", async () => {
    const updated = mapSession(
      await ctx.clef.call({
        op: ClefOp.SESSION_SET_ARCHIVED,
        reqSchema: SetSessionArchivedRequestSchema,
        reqInit: { sessionId: intent.sessionId, archived: intent.archived },
        resSchema: SessionSchema,
      })
    );
    const prev = ctx.store.getState();
    const sessions = replaceOrPrepend(prev.sessions, updated);
    let nextActive = prev.activeSessionId;
    if (intent.archived && prev.activeSessionId === intent.sessionId) {
      nextActive = pickNextUnarchivedSessionId(sessions);
    }
    ctx.store.setState({ sessions, activeSessionId: nextActive });
  });
}

export async function setProjectArchived(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.setArchived">
): Promise<void> {
  await runWithErrorToast(ctx, "Failed to update project archive state", async () => {
    const updated = mapProject(
      await ctx.clef.call({
        op: ClefOp.PROJECT_SET_ARCHIVED,
        reqSchema: SetProjectArchivedRequestSchema,
        reqInit: { projectId: intent.projectId, archived: intent.archived },
        resSchema: ProjectSchema,
      })
    );
    const prev = ctx.store.getState();
    const projects = replaceOrPrepend(prev.projects, updated);
    let nextProjectId = prev.activeProjectId;
    if (intent.archived && prev.activeProjectId === intent.projectId) {
      nextProjectId = null;
    }
    ctx.store.setState({ projects, activeProjectId: nextProjectId });
  });
}

function keepProjectItems<T>(projectId: string | null, items: readonly T[]): readonly T[] {
  if (projectId) return items;
  return [];
}

export async function deleteProject(
  ctx: ControllerContext,
  intent: ParsedIntentByKind<"project.delete">
): Promise<void> {
  await runWithErrorToast(ctx, "Failed to remove project", async () => {
    await ctx.clef.call({
      op: ClefOp.PROJECT_DELETE,
      reqSchema: DeleteProjectRequestSchema,
      reqInit: { projectId: intent.projectId },
      resSchema: ProjectSchema,
    });
    const prev = ctx.store.getState();
    const remaining = prev.projects.filter((p) => p.id !== intent.projectId);
    const remainingSessions = prev.sessions.filter((s) => s.projectId !== intent.projectId);
    let nextProjectId = prev.activeProjectId;
    let nextSessionId = prev.activeSessionId;
    if (prev.activeProjectId === intent.projectId) {
      nextProjectId = null;
    }
    if (!remainingSessions.some((s) => s.id === nextSessionId)) {
      nextSessionId = pickNextUnarchivedSessionId(remainingSessions);
      const nextSess = remainingSessions.find((s) => s.id === nextSessionId);
      nextProjectId = nextSess?.projectId ?? nextProjectId;
    }
    ctx.store.setState({
      projects: remaining,
      sessions: remainingSessions,
      activeProjectId: nextProjectId,
      activeSessionId: nextSessionId,
      diffs: keepProjectItems(nextProjectId, prev.diffs),
      files: keepProjectItems(nextProjectId, prev.files),
    });
  });
}
