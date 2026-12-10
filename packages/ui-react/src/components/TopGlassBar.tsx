// Floating Warm Liquid Glass Top Bar (dev/demo: bilalgursen/liquid-glass WebGL2; prod/native: SwiftUI .glassEffect)
import type { ComponentType } from "react";
import { useTranslation } from "react-i18next";
import { Menu, Package, PanelLeft, Users, Workflow } from "lucide-react";
import type { PrimaryTab } from "@solir/stave";
import { useI18n, type MessageKey } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { LiquidGlassSurface } from "../primitives/LiquidGlassSurface";
import { SolirLogoMark } from "./SolirLogoMark";
import { Button } from "./ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";
import { P2PStatusPopover } from "./TopBarMenus";
import { TopBarWorkbenchMenu } from "./TopBarWorkbenchMenu";
import { cn } from "../lib/utils";

const MODULE_TABS: ReadonlyArray<{
  readonly id: PrimaryTab;
  readonly key: MessageKey;
  readonly icon: ComponentType<{ className?: string }>;
}> = [
  { id: "chat", key: "nav.solir", icon: SolirLogoMark },
  { id: "automation", key: "nav.automation", icon: Workflow },
  { id: "employees", key: "nav.agents", icon: Users },
  { id: "market", key: "nav.marketplace", icon: Package },
];

function ModuleSwitcherPill() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const activeTab = useSlice((s) => s.activeTab);
  const pendingApprovalCount = useSlice(
    (s) => Object.values(s.approvalsById).filter((a) => a.status === "pending").length
  );

  return (
    <LiquidGlassSurface
      cornerRadius={999}
      blur={3}
      tint={0.76}
      contentClassName="flex items-center gap-0.5 p-1"
    >
      {MODULE_TABS.map((item) => {
        const Icon = item.icon;
        const isActive = activeTab === item.id;
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => void dispatch({ kind: "nav.setTab", tab: item.id })}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1 rounded-full px-2 py-1 text-xs font-medium transition-colors sm:gap-1.5 sm:px-3",
              isActive
                ? "bg-card text-foreground shadow-xs"
                : "text-muted-foreground hover:text-foreground"
            )}
          >
            <Icon className="size-3.5 shrink-0" />
            <span className={cn(isActive ? "inline" : "hidden md:inline")}>{t(item.key)}</span>
            {item.id === "chat" && pendingApprovalCount > 0 ? (
              <span
                aria-label={`${pendingApprovalCount} ${t("sidebar.pendingCount")}`}
                className="size-1.5 rounded-full bg-primary"
              />
            ) : null}
          </button>
        );
      })}
    </LiquidGlassSurface>
  );
}

export function TopGlassBar() {
  const dispatch = useDispatch();
  const { t: tNat } = useTranslation(["web", "native"]);
  const activeTab = useSlice((s) => s.activeTab);
  const sidebarOpenDesktop = useSlice((s) => s.sidebarOpenDesktop);

  return (
    <header
      data-tauri-drag-region
      data-sidebar-open={sidebarOpenDesktop ? "true" : "false"}
      className="solir-macos-topbar-safe sticky top-0 z-30 flex h-12 select-none items-center justify-between gap-2 border-b border-border/60 bg-background/85 px-3 backdrop-blur-md sm:px-4"
    >
      <div className="flex min-w-0 shrink items-center gap-1.5 sm:gap-2">
        <Button
          variant="outline"
          size="icon"
          aria-label={tNat("native:toolbar.openDrawer")}
          className="solir-glass-surface shrink-0 rounded-full lg:hidden"
          onClick={() => void dispatch({ kind: "ui.setMobileDrawer", open: true })}
        >
          <Menu className="size-4" />
        </Button>

        {!sidebarOpenDesktop ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="icon"
                aria-label={tNat("native:toolbar.expandSidebar")}
                className="solir-glass-surface hidden rounded-full lg:inline-flex"
                onClick={() => void dispatch({ kind: "ui.toggleSidebar" })}
              >
                <PanelLeft className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{tNat("native:toolbar.expandSidebar")}</TooltipContent>
          </Tooltip>
        ) : null}

        <ModuleSwitcherPill />
      </div>

      <div data-tauri-drag-region className="h-full min-w-4 flex-1" />

      <div className="flex shrink-0 items-center gap-1">
        <LiquidGlassSurface
          cornerRadius={999}
          blur={3}
          tint={0.76}
          contentClassName="flex items-center gap-0.5 p-1 sm:gap-1"
        >
          <P2PStatusPopover />
          {activeTab === "chat" ? <TopBarWorkbenchMenu /> : null}
        </LiquidGlassSurface>
      </div>
    </header>
  );
}
