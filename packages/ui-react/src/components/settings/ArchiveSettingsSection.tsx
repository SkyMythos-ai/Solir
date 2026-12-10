import { useState } from "react";
import { Archive, FolderGit2, MessageSquare, RotateCcw, Trash2 } from "lucide-react";
import type { SessionSummary, WorkspaceProject } from "@solir/protocol";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";

type ArchiveFilter = "all" | "projects" | "chats";

function ArchivedProjectRow({
  proj,
  onOpen,
  onRestore,
  onDelete,
}: {
  proj: WorkspaceProject;
  onOpen: () => void;
  onRestore: () => void;
  onDelete: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/80 bg-background/55 px-3.5 py-2.5">
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <FolderGit2 className="size-4 shrink-0 text-muted-foreground" />
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-medium text-foreground">{proj.name}</span>
            <Badge variant="default" className="font-mono text-[10px]">
              {proj.branch}
            </Badge>
          </div>
          <div className="truncate font-mono text-[11px] text-muted-foreground">{proj.dir}</div>
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <Button type="button" size="sm" variant="outline" onClick={onOpen}>
          {t("settings.archiveOpen")}
        </Button>
        <Button type="button" size="sm" variant="secondary" onClick={onRestore}>
          <RotateCcw className="mr-1 size-3" />
          {t("settings.archiveRestore")}
        </Button>
        <Button
          type="button"
          size="icon-sm"
          variant="ghost"
          aria-label={t("settings.archiveDelete")}
          onClick={onDelete}
          className="text-muted-foreground hover:text-destructive"
        >
          <Trash2 className="size-3.5" />
        </Button>
      </div>
    </div>
  );
}

function ArchivedSessionRow({
  sess,
  onOpen,
  onRestore,
  onDelete,
}: {
  sess: SessionSummary;
  onOpen: () => void;
  onRestore: () => void;
  onDelete: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/80 bg-background/55 px-3.5 py-2.5">
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <MessageSquare className="size-4 shrink-0 text-muted-foreground" />
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-medium text-foreground">{sess.title}</span>
            <Badge variant="default" className="font-mono text-[10px]">
              {sess.cli}
            </Badge>
          </div>
          <div className="font-mono text-[11px] text-muted-foreground">{sess.updatedAt}</div>
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <Button type="button" size="sm" variant="outline" onClick={onOpen}>
          {t("settings.archiveOpen")}
        </Button>
        <Button type="button" size="sm" variant="secondary" onClick={onRestore}>
          <RotateCcw className="mr-1 size-3" />
          {t("settings.archiveRestore")}
        </Button>
        <Button
          type="button"
          size="icon-sm"
          variant="ghost"
          aria-label={t("settings.archiveDelete")}
          onClick={onDelete}
          className="text-muted-foreground hover:text-destructive"
        >
          <Trash2 className="size-3.5" />
        </Button>
      </div>
    </div>
  );
}

function ArchiveFilterBar({
  filter,
  setFilter,
  projCount,
  sessCount,
}: {
  filter: ArchiveFilter;
  setFilter: (next: ArchiveFilter) => void;
  projCount: number;
  sessCount: number;
}) {
  const { t } = useI18n();
  const options: ReadonlyArray<{ id: ArchiveFilter; label: string }> = [
    { id: "all", label: `${t("settings.archiveAll")} (${projCount + sessCount})` },
    { id: "projects", label: `${t("settings.archiveProjects")} (${projCount})` },
    { id: "chats", label: `${t("settings.archiveChats")} (${sessCount})` },
  ];
  return (
    <div className="flex flex-wrap gap-1.5">
      {options.map((opt) => (
        <Button
          key={opt.id}
          type="button"
          size="sm"
          variant={filter === opt.id ? "default" : "outline"}
          onClick={() => setFilter(opt.id)}
        >
          {opt.label}
        </Button>
      ))}
    </div>
  );
}

export function ArchiveSettingsSection() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const projects = useSlice((s) => s.projects);
  const sessions = useSlice((s) => s.sessions);
  const [filter, setFilter] = useState<ArchiveFilter>("all");

  const archivedProjects = projects.filter((p) => p.archived);
  const archivedSessions = sessions.filter((s) => s.archived);

  return (
    <section className="space-y-4">
      <div className="space-y-1">
        <div className="flex items-center gap-2">
          <Archive className="size-4 text-primary" />
          <h2 className="font-sans text-base font-semibold text-foreground">
            {t("settings.archiveTitle")}
          </h2>
        </div>
        <p className="text-xs leading-relaxed text-muted-foreground">
          {t("settings.archiveSubtitle")}
        </p>
      </div>

      <ArchiveFilterBar
        filter={filter}
        setFilter={setFilter}
        projCount={archivedProjects.length}
        sessCount={archivedSessions.length}
      />

      {filter !== "chats" ? (
        <div className="space-y-2 rounded-2xl border border-border bg-card p-4">
          <div className="text-xs font-medium text-foreground">
            {t("settings.archiveProjects")} ({archivedProjects.length})
          </div>
          {archivedProjects.length === 0 ? (
            <p className="py-3 text-xs text-muted-foreground">
              {t("settings.archiveEmptyProjects")}
            </p>
          ) : (
            <div className="space-y-2">
              {archivedProjects.map((proj) => (
                <ArchivedProjectRow
                  key={proj.id}
                  proj={proj}
                  onOpen={() => void dispatch({ kind: "project.select", projectId: proj.id })}
                  onRestore={() =>
                    void dispatch({
                      kind: "project.setArchived",
                      projectId: proj.id,
                      archived: false,
                    })
                  }
                  onDelete={() => void dispatch({ kind: "project.delete", projectId: proj.id })}
                />
              ))}
            </div>
          )}
        </div>
      ) : null}

      {filter !== "projects" ? (
        <div className="space-y-2 rounded-2xl border border-border bg-card p-4">
          <div className="text-xs font-medium text-foreground">
            {t("settings.archiveChats")} ({archivedSessions.length})
          </div>
          {archivedSessions.length === 0 ? (
            <p className="py-3 text-xs text-muted-foreground">{t("settings.archiveEmptyChats")}</p>
          ) : (
            <div className="space-y-2">
              {archivedSessions.map((sess) => (
                <ArchivedSessionRow
                  key={sess.id}
                  sess={sess}
                  onOpen={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
                  onRestore={() =>
                    void dispatch({
                      kind: "session.setArchived",
                      sessionId: sess.id,
                      archived: false,
                    })
                  }
                  onDelete={() => void dispatch({ kind: "session.delete", sessionId: sess.id })}
                />
              ))}
            </div>
          )}
        </div>
      ) : null}
    </section>
  );
}
