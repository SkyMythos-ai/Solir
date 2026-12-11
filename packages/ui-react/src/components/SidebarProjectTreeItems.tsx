import { Archive, GitBranch, MessageSquare, Trash2 } from "lucide-react";
import type { SessionSummary } from "@solir/protocol";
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

function shortThreadLabel(sess: SessionSummary): string {
  if (sess.branch) {
    return sess.branch.replace(/^solir\//, "");
  }
  return sess.cli;
}

export function SidebarProjectMainChatRow({
  sess,
  isActive,
}: {
  sess: SessionSummary;
  isActive: boolean;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const isRunning = useSlice((s) => Boolean(s.streamingBySession[sess.id]));

  return (
    <button
      type="button"
      onClick={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
      className={cn(
        "flex h-7 w-full cursor-pointer items-center justify-between gap-2 rounded-md px-2 text-left text-[12px] transition-colors",
        isActive
          ? "bg-accent font-medium text-foreground"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
      )}
    >
      <span className="flex min-w-0 items-center gap-1.5">
        <MessageSquare className="size-3 shrink-0 text-primary/70" />
        <span className="truncate">{t("sidebar.mainChat")}</span>
        {isRunning ? (
          <span className="size-1.5 shrink-0 animate-pulse rounded-full bg-emerald-500" />
        ) : null}
      </span>
      <span className="shrink-0 font-mono text-[10px] text-muted-foreground">{sess.cli}</span>
    </button>
  );
}

function SidebarThreadContextMenu({
  sess,
  isWorktree,
}: {
  sess: SessionSummary;
  isWorktree: boolean;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  return (
    <ContextMenuContent>
      <ContextMenuItem
        onSelect={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
      >
        {t("sidebar.openChat")}
      </ContextMenuItem>
      {isWorktree ? (
        <ContextMenuItem
          onSelect={() =>
            void dispatch({ kind: "session.merge", sessionId: sess.id, cleanupWorktree: false })
          }
        >
          <GitBranch className="size-3.5" />
          {t("sidebar.mergeThread")}
        </ContextMenuItem>
      ) : null}
      <ContextMenuItem
        onSelect={() =>
          void dispatch({ kind: "session.setArchived", sessionId: sess.id, archived: true })
        }
      >
        <Archive className="size-3.5" />
        {t("sidebar.archiveChat")}
      </ContextMenuItem>
      <ContextMenuSeparator />
      <ContextMenuItem
        className="text-destructive focus:text-destructive"
        onSelect={() => void dispatch({ kind: "session.delete", sessionId: sess.id })}
      >
        <Trash2 className="size-3.5" />
        {t("sidebar.deleteChat")}
      </ContextMenuItem>
    </ContextMenuContent>
  );
}

export function SidebarProjectThreadRow({
  sess,
  isActive,
}: {
  sess: SessionSummary;
  isActive: boolean;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const isRunning = useSlice((s) => Boolean(s.streamingBySession[sess.id]));
  const isWorktree = sess.worktreeMode === "worktree";

  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          className={cn(
            "group relative flex h-7 w-full items-center rounded-md transition-colors",
            isActive
              ? "bg-accent font-medium text-foreground"
              : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
          )}
        >
          <button
            type="button"
            onClick={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
            className="flex h-full min-w-0 flex-1 cursor-pointer items-center justify-between gap-1.5 px-2 text-left text-[12px]"
          >
            <span className="flex min-w-0 items-center gap-1.5">
              {isWorktree ? (
                <GitBranch className="size-3 shrink-0 text-primary/80" />
              ) : (
                <MessageSquare className="size-3 shrink-0 text-muted-foreground" />
              )}
              <span className="truncate text-foreground">{sess.title}</span>
              {isRunning ? (
                <span className="size-1.5 shrink-0 animate-pulse rounded-full bg-emerald-500" />
              ) : null}
            </span>
            <span className="max-w-20 shrink-0 truncate font-mono text-[10px] text-muted-foreground transition-opacity group-hover:opacity-0">
              {shortThreadLabel(sess)}
            </span>
          </button>
          <button
            type="button"
            aria-label={t("sidebar.archiveChat")}
            title={t("sidebar.archiveChat")}
            onClick={() =>
              void dispatch({
                kind: "session.setArchived",
                sessionId: sess.id,
                archived: true,
              })
            }
            className="pointer-events-none absolute top-1/2 right-1 inline-flex size-5 -translate-y-1/2 cursor-pointer items-center justify-center rounded text-muted-foreground opacity-0 transition-opacity group-hover:pointer-events-auto group-hover:opacity-100 hover:bg-background/80 hover:text-foreground"
          >
            <Archive className="size-2.5" />
          </button>
        </div>
      </ContextMenuTrigger>
      <SidebarThreadContextMenu sess={sess} isWorktree={isWorktree} />
    </ContextMenu>
  );
}
