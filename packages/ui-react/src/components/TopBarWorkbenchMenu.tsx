import { useState } from "react";
import { useTranslation } from "react-i18next";
import { LayoutGrid, PanelRight } from "lucide-react";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { SessionOverviewCard } from "./SessionOverviewCard";
import { cn } from "../lib/utils";

export function TopBarWorkbenchMenu() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const workbenchOpen = useSlice((s) => s.workbenchOpen);
  const sideChatOpen = useSlice((s) => s.sideChatOpen);
  const hasPendingApproval = useSlice((s) =>
    Object.values(s.approvalsById).some((a) => a.status === "pending")
  );
  const [open, setOpen] = useState(false);

  const toggleSplitPane = () => {
    if (sideChatOpen) {
      void dispatch({ kind: "ui.toggleSideChat" });
      return;
    }
    void dispatch({ kind: "ui.toggleWorkbench" });
  };

  return (
    <div className="relative flex items-center gap-0.5">
      <button
        type="button"
        aria-label={t("sessionOverview.title")}
        aria-expanded={open}
        aria-haspopup="menu"
        title={t("sessionOverview.title")}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          "relative inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-full text-xs font-medium transition-colors",
          open
            ? "bg-card text-foreground shadow-xs"
            : "text-muted-foreground hover:bg-secondary/80 hover:text-foreground"
        )}
      >
        <LayoutGrid className="size-3.5" />
        {hasPendingApproval ? (
          <span className="absolute right-1.5 top-1.5 size-1.5 rounded-full bg-[var(--warn)]" />
        ) : null}
      </button>

      <button
        type="button"
        aria-label={tNat("native:toolbar.workbenchAria")}
        title={t("nav.workbench")}
        onClick={toggleSplitPane}
        className={cn(
          "inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-full text-xs font-medium transition-colors",
          workbenchOpen || sideChatOpen
            ? "bg-card text-foreground shadow-xs"
            : "text-muted-foreground hover:bg-secondary/80 hover:text-foreground"
        )}
      >
        <PanelRight className="size-3.5" />
      </button>

      {open ? (
        <div className="absolute right-0 top-full z-50 mt-2">
          <SessionOverviewCard />
        </div>
      ) : null}
    </div>
  );
}
