import { useTranslation } from "react-i18next";
import { Archive, FolderGit2, Plus, Trash2 } from "lucide-react";
import type { WorkspaceProject } from "@solir/protocol";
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

function SidebarProjectRow({ proj, isActive }: { proj: WorkspaceProject; isActive: boolean }) {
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
              ? "bg-accent font-medium text-foreground"
              : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
          )}
        >
          <button
            type="button"
            onClick={() => void dispatch({ kind: "project.select", projectId: proj.id })}
            className="flex h-full min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 px-2.5 text-left text-[12.5px]"
          >
            <span className="flex min-w-0 items-center gap-2">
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
          <button
            type="button"
            aria-label={t("sidebar.archiveProject")}
            title={t("sidebar.archiveProject")}
            onClick={() =>
              void dispatch({ kind: "project.setArchived", projectId: proj.id, archived: true })
            }
            className="pointer-events-none absolute top-1/2 right-1.5 inline-flex size-6 -translate-y-1/2 cursor-pointer items-center justify-center rounded text-muted-foreground opacity-0 transition-opacity group-hover:pointer-events-auto group-hover:opacity-100 hover:bg-background/80 hover:text-foreground"
          >
            <Archive className="size-3" />
          </button>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem
          onSelect={() => void dispatch({ kind: "project.select", projectId: proj.id })}
        >
          {t("sidebar.openProject")}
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

export function SidebarProjectsSection({ query }: { query: string }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const projects = useSlice((s) => s.projects);
  const activeProjectId = useSlice((s) => s.activeProjectId);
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
          <SidebarProjectRow key={proj.id} proj={proj} isActive={proj.id === activeProjectId} />
        ))}
      </div>
    </section>
  );
}
