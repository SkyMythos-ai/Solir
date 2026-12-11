import { useState } from "react";
import { ChevronRight, FileDiff, FileText, Puzzle } from "lucide-react";
import { deriveSessionOverview } from "@solir/stave";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import {
  FlatOverviewRow,
  OverviewHeaderOverflow,
  ThreadsFooterSection,
} from "./SessionOverviewSections";

export function SessionOverviewCard() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const state = useSlice((s) => s);
  const [threadsExpanded, setThreadsExpanded] = useState(true);
  const overview = deriveSessionOverview(state);
  const added = state.diffs.reduce((acc, d) => acc + d.added, 0);
  const deleted = state.diffs.reduce((acc, d) => acc + d.deleted, 0);
  const pendingApprovals = Object.values(state.approvalsById).filter(
    (a) => a.status === "pending"
  ).length;
  const openTab = (tab: "diff" | "files" | "tasks") =>
    void dispatch({ kind: "ui.setWorkbenchTab", tab });

  return (
    <div className="w-69 overflow-hidden rounded-2xl border border-border/80 bg-card/98 shadow-lg backdrop-blur-md">
      <div className="flex items-center justify-between px-3.5 pb-1.5 pt-2.5">
        <span className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-muted-foreground">
          {t("sessionOverview.title")}
          {state.isStreaming ? <span className="size-1.5 rounded-full bg-[var(--ok)]" /> : null}
        </span>
        <OverviewHeaderOverflow
          pendingApprovals={pendingApprovals}
          onSideChat={() => {
            if (!state.sideChatOpen) void dispatch({ kind: "ui.toggleSideChat" });
          }}
          onApprovals={() => openTab("tasks")}
          onPlugins={() => void dispatch({ kind: "nav.setTab", tab: "market" })}
        />
      </div>

      <div className="space-y-0.5 px-1.5 pb-2">
        <FlatOverviewRow
          icon={<FileDiff className="size-4" />}
          label={t("workbench.review")}
          active={state.workbenchOpen && !state.sideChatOpen && state.workbenchTab === "diff"}
          inline={
            state.diffs.length > 0 ? (
              <span className="inline-flex items-center gap-1.5 text-[13px] font-normal tabular-nums">
                <span className="text-[var(--ok)]">+{added}</span>
                <span className="text-destructive">-{deleted}</span>
              </span>
            ) : null
          }
          onClick={() => openTab("diff")}
        />
        <FlatOverviewRow
          icon={<FileText className="size-4" />}
          label={t("workbench.files")}
          active={state.workbenchOpen && !state.sideChatOpen && state.workbenchTab === "files"}
          onClick={() => openTab("files")}
        />
        <FlatOverviewRow
          icon={<Puzzle className="size-4" />}
          label={t("sessionOverview.mcp")}
          inline={
            overview.mcpUsage.length > 0 ? (
              <span className="rounded-full bg-secondary px-1.5 py-0.5 font-mono text-[11px] font-medium text-muted-foreground tabular-nums">
                {overview.mcpUsage.length}
              </span>
            ) : null
          }
          trailing={<ChevronRight className="size-3.5 text-muted-foreground/60" />}
          onClick={() => openTab("tasks")}
        />
      </div>

      <ThreadsFooterSection
        threads={overview.threads}
        expanded={threadsExpanded}
        pendingApprovals={pendingApprovals}
        onToggleExpand={() => {
          if (overview.threads.length > 0) setThreadsExpanded((prev) => !prev);
        }}
        onOpenApprovals={() => openTab("tasks")}
        onOpenThread={(th) => {
          void dispatch({ kind: "session.select", sessionId: th.id });
          openTab(tabForThread(th.diffFileCount));
        }}
      />
    </div>
  );
}

function tabForThread(diffFileCount: number): "diff" | "tasks" {
  if (diffFileCount > 0) return "diff";
  return "tasks";
}
