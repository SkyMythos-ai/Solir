import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Archive, ChevronDown, ChevronRight, FolderGit2, Plus, Trash2 } from "lucide-react";
import type { SessionSummary, WorkspaceProject } from "@solir/protocol";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { cn } from "../lib/utils";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "./ui/context-menu";
import { SidebarProjectMainChatRow, SidebarProjectThreadRow } from "./SidebarProjectTreeItems";

function partitionProjectSessions(
  proj: WorkspaceProject,
  sessions: readonly SessionSummary[]
): { mainSession: SessionSummary | undefined; threads: readonly SessionSummary[] } {
  const projSessions = sessions.filter((s) => !s.archived && s.projectId === proj.id);
  let mainSession: SessionSummary | undefined;
  if (proj.mainSessionId) {
    mainSession = projSessions.find((s) => s.id === proj.mainSessionId);
  }
  if (!mainSession) {
    mainSession = projSessions.find((s) => !s.parentSessionId && s.worktreeMode !== "worktree");
  }
  const threads = projSessions.filter((s) => s.id !== mainSession?.id);
  return { mainSession, threads };
}

function ProjectHeaderHoverActions({
  projectId,
  onCreateThread,
}: {
  projectId: string;
  onCreateThread: () => void;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  return (
    <div className="pointer-events-none absolute top-1/2 right-1 flex -translate-y-1/2 items-center gap-0.5 opacity-0 transition-opacity group-hover:pointer-events-auto group-hover:opacity-100">
      <button
        type="button"
        aria-label={t("sidebar.newThread")}
        title={t("sidebar.newThread")}
        onClick={onCreateThread}
        className="inline-flex size-5.5 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-background/80 hover:text-foreground"
      >
        <Plus className="size-3" />
      </button>
      <button
        type="button"
        aria-label={t("sidebar.archiveProject")}
        title={t("sidebar.archiveProject")}
        onClick={() => void dispatch({ kind: "project.setArchived", projectId, archived: true })}
        className="inline-flex size-5.5 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-background/80 hover:text-foreground"
      >
        <Archive className="size-3" />
      </button>
    </div>
  );
}

function SidebarProjectHeaderRow({
  proj,
  isActive,
  expanded,
  onToggleExpand,
  onSelectProject,
  onCreateThread,
}: {
  proj: WorkspaceProject;
  isActive: boolean;
  expanded: boolean;
  onToggleExpand: () => void;
  onSelectProject: () => void;
  onCreateThread: () => void;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const dirCount = proj.dirs?.length ?? 1;

  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          className={cn(
            "group relative flex h-8 w-full items-center rounded-lg transition-colors",
            isActive
              ? "bg-accent/70 font-medium text-foreground"
              : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
          )}
        >
          <button
            type="button"
            aria-label={proj.name}
            onClick={onToggleExpand}
            className="inline-flex size-5 shrink-0 cursor-pointer items-center justify-center pl-1 text-muted-foreground hover:text-foreground"
          >
            {expanded ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
          </button>
          <button
            type="button"
            onClick={onSelectProject}
            className="flex h-full min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 pr-2.5 pl-1 text-left text-[12.5px]"
          >
            <span className="flex min-w-0 items-center gap-1.5">
              <FolderGit2 className="size-3.5 shrink-0 text-primary/80" />
              <span className="truncate text-foreground">{proj.name}</span>
            </span>
            <span className="flex shrink-0 items-center gap-1.5 font-mono text-[10px] transition-opacity group-hover:opacity-0">
              {dirCount > 1 ? (
                <span>
                  {dirCount} {t("empty.dirsUnit")}
                </span>
              ) : null}
              <span>{proj.branch}</span>
            </span>
          </button>
          <ProjectHeaderHoverActions projectId={proj.id} onCreateThread={onCreateThread} />
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem onSelect={onSelectProject}>{t("sidebar.openProject")}</ContextMenuItem>
        <ContextMenuItem onSelect={onCreateThread}>
          <Plus className="size-3.5" />
          {t("sidebar.newThread")}
        </ContextMenuItem>
        <ContextMenuItem
          onSelect={() =>
            void dispatch({ kind: "project.setArchived", projectId: proj.id, archived: true })
          }
        >
          <Archive className="size-3.5" />
          {t("sidebar.archiveProject")}
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem
          className="text-destructive focus:text-destructive"
          onSelect={() => void dispatch({ kind: "project.delete", projectId: proj.id })}
        >
          <Trash2 className="size-3.5" />
          {t("sidebar.deleteProject")}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  );
}

function SidebarProjectRow({
  proj,
  isActive,
  sessions,
  activeSessionId,
}: {
  proj: WorkspaceProject;
  isActive: boolean;
  sessions: readonly SessionSummary[];
  activeSessionId: string;
}) {
  const dispatch = useDispatch();
  const { mainSession, threads } = partitionProjectSessions(proj, sessions);
  const [expanded, setExpanded] = useState(
    () => isActive || threads.length > 0 || Boolean(mainSession)
  );

  const createThread = () => {
    setExpanded(true);
    void dispatch({
      kind: "session.create",
      projectId: proj.id,
      parentSessionId: mainSession?.id,
      useWorktree: proj.isGitRepo,
      title: `Thread #${threads.length + 1}`,
    });
  };

  const selectProject = () => {
    setExpanded(true);
    void dispatch({ kind: "project.select", projectId: proj.id });
  };

  return (
    <div>
      <SidebarProjectHeaderRow
        proj={proj}
        isActive={isActive}
        expanded={expanded}
        onToggleExpand={() => setExpanded((prev) => !prev)}
        onSelectProject={selectProject}
        onCreateThread={createThread}
      />
      {expanded && (mainSession || threads.length > 0) ? (
        <div className="mt-0.5 ml-3 space-y-0.5 border-l border-border/60 pl-2">
          {mainSession ? (
            <SidebarProjectMainChatRow
              sess={mainSession}
              isActive={mainSession.id === activeSessionId}
            />
          ) : null}
          {threads.map((th) => (
            <SidebarProjectThreadRow key={th.id} sess={th} isActive={th.id === activeSessionId} />
          ))}
        </div>
      ) : null}
    </div>
  );
}

export function SidebarProjectsSection({ query }: { query: string }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const projects = useSlice((s) => s.projects);
  const sessions = useSlice((s) => s.sessions);
  const activeProjectId = useSlice((s) => s.activeProjectId);
  const activeSessionId = useSlice((s) => s.activeSessionId);
  const filtered = projects.filter(
    (p) =>
      !p.archived &&
      (!query || p.name.toLowerCase().includes(query) || p.dir.toLowerCase().includes(query))
  );

  return (
    <section aria-label={t("sidebar.workspaces")}>
      <div className="mb-1 flex items-center justify-between px-2">
        <span className="text-[11px] font-medium tracking-wider text-muted-foreground uppercase">
          {t("sidebar.workspaces")}
        </span>
        <button
          type="button"
          aria-label={tNat("native:sidebar.addProjectAria")}
          onClick={() => void dispatch({ kind: "ui.setNewProjectDialog", open: true })}
          className="cursor-pointer rounded p-0.5 text-muted-foreground hover:bg-secondary hover:text-foreground"
        >
          <Plus className="size-3" />
        </button>
      </div>
      <div className="space-y-1">
        {filtered.map((proj) => (
          <SidebarProjectRow
            key={proj.id}
            proj={proj}
            isActive={proj.id === activeProjectId}
            sessions={sessions}
            activeSessionId={activeSessionId}
          />
        ))}
      </div>
    </section>
  );
}
