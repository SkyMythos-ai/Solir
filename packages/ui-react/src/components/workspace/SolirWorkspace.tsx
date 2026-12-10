// Root Responsive Solir + Stave Workspace Shell (1:1 structural parity with apps/macos SolirMacOSApp.swift)
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PrimaryTab } from "@solir/stave";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { NativeComponentSlot } from "../../primitives/NativeComponentRegistry";
import { TopGlassBar } from "../TopGlassBar";
import { SidebarContent } from "../SidebarContent";
import { WorkbenchPanel } from "../workbench/WorkbenchPanel";
import { SideChatPanel } from "../workbench/SideChatPanel";
import { ApprovalSecurityDialog } from "../dialogs/ApprovalSecurityDialog";
import { SpotlightCommandDialog } from "../dialogs/SpotlightCommandDialog";
import { NewProjectDialog } from "../dialogs/NewProjectDialog";
import { SettingsPage } from "../settings/SettingsPage";
import { TooltipProvider } from "../ui/tooltip";
import { Dialog, DialogContent, DialogTitle } from "../ui/dialog";
import {
  AutomationSubView,
  ChatMainCanvas,
  EmployeesSubView,
  MarketSubView,
} from "./WorkspaceSubViews";

const PRIMARY_VIEW_RENDERERS: Record<PrimaryTab, () => ReactNode> = {
  chat: () => <ChatMainCanvas />,
  employees: () => <EmployeesSubView />,
  automation: () => <AutomationSubView />,
  market: () => <MarketSubView />,
  settings: () => <SettingsPage />,
};

function togglePaneKind(sideChatOpen: boolean): "ui.toggleSideChat" | "ui.toggleWorkbench" {
  if (sideChatOpen) return "ui.toggleSideChat";
  return "ui.toggleWorkbench";
}

function renderRightPaneBody(sideChatOpen: boolean, closePane: () => void): ReactNode {
  if (sideChatOpen) return <SideChatPanel onClose={closePane} />;
  return <WorkbenchPanel onClose={closePane} />;
}

function RightWorkbenchRegion() {
  const dispatch = useDispatch();
  const activeTab = useSlice((s) => s.activeTab);
  const workbenchOpen = useSlice((s) => s.workbenchOpen);
  const sideChatOpen = useSlice((s) => s.sideChatOpen);
  const viewportClass = useSlice((s) => s.capabilities.viewportClass);

  const isOpen = activeTab === "chat" && (workbenchOpen || sideChatOpen);
  if (!isOpen) return null;

  const closePane = () => {
    void dispatch({ kind: togglePaneKind(sideChatOpen) });
  };

  const body = renderRightPaneBody(sideChatOpen, closePane);

  if (viewportClass === "wide") {
    return (
      <aside className="solir-rail-surface hidden h-full w-[380px] shrink-0 border-l border-border lg:block xl:w-[420px]">
        <div className="h-full overflow-hidden">{body}</div>
      </aside>
    );
  }

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) closePane();
      }}
    >
      <DialogContent
        showClose={false}
        className="left-auto right-0 top-0 h-dvh w-[min(100vw,28rem)] max-w-full translate-x-0 translate-y-0 overflow-hidden rounded-none p-0 sm:rounded-l-2xl"
      >
        <DialogTitle className="sr-only">{sideChatOpen ? "Side Chat" : "Workbench"}</DialogTitle>
        {body}
      </DialogContent>
    </Dialog>
  );
}

export function SolirWorkspace() {
  const dispatch = useDispatch();
  const { t } = useTranslation(["web", "native"]);
  const activeTab = useSlice((s) => s.activeTab);
  const sidebarOpenDesktop = useSlice((s) => s.sidebarOpenDesktop);
  const mobileDrawerOpen = useSlice((s) => s.mobileDrawerOpen);
  const toastMessage = useSlice((s) => s.toastMessage);

  return (
    <TooltipProvider delayDuration={250}>
      <div className="solir-canvas-solid solir-ambient-backdrop flex h-dvh w-full overflow-hidden text-foreground">
        <NativeComponentSlot
          id="solir.sidebar"
          mode="region"
          fallback={
            sidebarOpenDesktop ? (
              <aside className="solir-rail-surface hidden h-full w-[260px] shrink-0 border-r border-border lg:block">
                <div className="h-full overflow-hidden">
                  <SidebarContent />
                </div>
              </aside>
            ) : null
          }
        />

        <Dialog
          open={mobileDrawerOpen}
          onOpenChange={(open) => void dispatch({ kind: "ui.setMobileDrawer", open })}
        >
          <DialogContent
            showClose
            className="left-0 top-0 h-dvh w-[284px] max-w-[85vw] translate-x-0 translate-y-0 overflow-hidden rounded-none rounded-r-2xl p-0"
          >
            <DialogTitle className="sr-only">{t("native:sidebar.navTitle")}</DialogTitle>
            <SidebarContent inMobileSheet />
          </DialogContent>
        </Dialog>

        <main className="solir-main-safe-canvas relative flex min-w-0 flex-1 flex-col overflow-hidden">
          <NativeComponentSlot id="solir.toolbar" mode="region" fallback={<TopGlassBar />} />
          {PRIMARY_VIEW_RENDERERS[activeTab]()}
          {toastMessage ? (
            <output
              aria-live="polite"
              style={{ top: "calc(var(--solir-safe-top, 60px) + 10px)" }}
              className="pointer-events-none absolute left-1/2 z-40 -translate-x-1/2"
            >
              <div className="solir-glass-surface rounded-full px-3.5 py-1.5 text-xs font-medium text-foreground">
                {toastMessage}
              </div>
            </output>
          ) : null}
        </main>

        <NativeComponentSlot
          id="solir.inspector"
          mode="region"
          fallback={<RightWorkbenchRegion />}
        />
        <NativeComponentSlot
          id="solir.security-modal"
          mode="region"
          fallback={<ApprovalSecurityDialog />}
        />
        <SpotlightCommandDialog />
        <NewProjectDialog />
      </div>
    </TooltipProvider>
  );
}
