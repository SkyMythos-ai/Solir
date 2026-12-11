// Floating Concentric Sidebar + Radix ContextMenu on Session Rows
import { useTranslation } from "react-i18next";
import {
  Archive,
  PanelLeftClose,
  Plus,
  Search,
  Settings,
  ShieldAlert,
  Sparkles,
  Trash2,
} from "lucide-react";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { Button } from "./ui/button";
import { Input, ScrollArea, Separator } from "./ui/primitives";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "./ui/context-menu";
import { SidebarProjectsSection } from "./SidebarProjectsSection";
import { cn } from "../lib/utils";

function SidebarSessionSection({ query }: { query: string }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const sessions = useSlice((s) => s.sessions);
  const activeSessionId = useSlice((s) => s.activeSessionId);
  const filtered = sessions.filter(
    (s) =>
      !s.archived &&
      !s.projectId &&
      (!query || s.title.toLowerCase().includes(query) || s.cli.toLowerCase().includes(query))
  );

  return (
    <section aria-label={t("sidebar.quickChats")}>
      <div className="mb-1 flex items-center justify-between px-2">
        <span className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
          {t("sidebar.quickChats")}
        </span>
        <button
          type="button"
          aria-label={tNat("native:sidebar.newQuickChatAria")}
          onClick={() => void dispatch({ kind: "session.create", title: t("sidebar.newChat") })}
          className="cursor-pointer rounded p-0.5 text-muted-foreground hover:bg-secondary hover:text-foreground"
        >
          <Plus className="size-3" />
        </button>
      </div>
      <div className="space-y-0.5">
        {filtered.map((sess) => (
          <ContextMenu key={sess.id}>
            <ContextMenuTrigger asChild>
              <div
                className={cn(
                  "group relative flex h-8 w-full items-center rounded-lg transition-colors",
                  sess.id === activeSessionId
                    ? "bg-accent font-medium text-foreground"
                    : "text-muted-foreground hover:bg-secondary/75 hover:text-foreground"
                )}
              >
                <button
                  type="button"
                  onClick={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
                  className="flex h-full min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 px-2.5 text-left text-[13px]"
                >
                  <span className="min-w-0 truncate">{sess.title}</span>
                  <span className="shrink-0 font-mono text-[10px] text-muted-foreground transition-opacity group-hover:opacity-0">
                    {sess.cli}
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
                  className="pointer-events-none absolute top-1/2 right-1.5 inline-flex size-6 -translate-y-1/2 cursor-pointer items-center justify-center rounded text-muted-foreground opacity-0 transition-opacity group-hover:pointer-events-auto group-hover:opacity-100 hover:bg-background/80 hover:text-foreground"
                >
                  <Archive className="size-3" />
                </button>
              </div>
            </ContextMenuTrigger>
            <ContextMenuContent>
              <ContextMenuItem
                onSelect={() => void dispatch({ kind: "session.select", sessionId: sess.id })}
              >
                {t("sidebar.openChat")}
              </ContextMenuItem>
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
          </ContextMenu>
        ))}
      </div>
    </section>
  );
}

function SidebarFooter() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const activeTab = useSlice((s) => s.activeTab);
  const pendingApprovalCount = useSlice(
    (s) => Object.values(s.approvalsById).filter((a) => a.status === "pending").length
  );

  return (
    <div className="flex items-center justify-between gap-2 px-3 py-2.5">
      <Button
        variant={activeTab === "settings" ? "secondary" : "ghost"}
        size="sm"
        onClick={() => void dispatch({ kind: "nav.setTab", tab: "settings" })}
      >
        <Settings className="size-3.5" />
        <span>{t("sidebar.settings")}</span>
      </Button>
      {pendingApprovalCount > 0 ? (
        <button
          type="button"
          onClick={() => void dispatch({ kind: "ui.setWorkbenchTab", tab: "tasks" })}
          className="inline-flex cursor-pointer items-center gap-1.5 rounded-full bg-primary/12 px-2.5 py-1 text-[11px] font-medium text-primary hover:bg-primary/20"
        >
          <ShieldAlert className="size-3" />
          <span>
            {pendingApprovalCount} {t("sidebar.pendingCount")}
          </span>
        </button>
      ) : null}
    </div>
  );
}

export function SidebarContent({ inMobileSheet = false }: { inMobileSheet?: boolean }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const searchQuery = useSlice((s) => s.searchQuery);
  const normalizedQuery = searchQuery.trim().toLowerCase();

  return (
    <div className="flex h-full w-full min-w-0 flex-col overflow-hidden">
      {!inMobileSheet ? (
        <div
          data-tauri-drag-region
          className="solir-macos-sidebar-drag-strip hidden h-12 shrink-0 select-none items-center justify-end px-3"
        >
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("nav.collapseSidebar")}
            onClick={() => void dispatch({ kind: "ui.toggleSidebar" })}
          >
            <PanelLeftClose className="size-3.5" />
          </Button>
        </div>
      ) : null}

      <div
        data-tauri-drag-region
        className="flex select-none items-center justify-between px-3 pt-2.5 pb-2"
      >
        <div className="flex items-center gap-2">
          <div className="flex size-7 items-center justify-center rounded-lg bg-primary text-primary-foreground shadow-xs">
            <Sparkles className="size-3.5" />
          </div>
          <div className="flex items-center gap-1.5">
            <span className="font-sans text-[15px] font-semibold tracking-tight text-foreground">
              Solir
            </span>
          </div>
        </div>
        {!inMobileSheet ? (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("nav.collapseSidebar")}
            className="[html[data-solir-immersive='macos']_&]:hidden"
            onClick={() => void dispatch({ kind: "ui.toggleSidebar" })}
          >
            <PanelLeftClose className="size-3.5" />
          </Button>
        ) : null}
      </div>

      <div className="space-y-2 px-3 pb-2.5">
        <Button
          variant="outline"
          className="w-full justify-start gap-2 bg-card/85"
          onClick={() => void dispatch({ kind: "session.create", title: t("sidebar.newChat") })}
        >
          <Plus className="size-3.5 text-primary" />
          <span>{t("sidebar.newChat")}</span>
        </Button>
        <div className="relative">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <label
            htmlFor={inMobileSheet ? "solir-search-mobile" : "solir-search-desktop"}
            className="sr-only"
          >
            {t("sidebar.searchPlaceholder")}
          </label>
          <Input
            id={inMobileSheet ? "solir-search-mobile" : "solir-search-desktop"}
            aria-label={tNat("native:sidebar.searchAria")}
            value={searchQuery}
            onChange={(e) => void dispatch({ kind: "nav.setSearch", query: e.target.value })}
            placeholder={t("sidebar.searchPlaceholder")}
            className="pl-8 text-xs"
          />
        </div>
      </div>

      <Separator />

      <ScrollArea className="flex-1 px-2 py-2.5">
        <div className="space-y-4">
          <SidebarSessionSection query={normalizedQuery} />
          <SidebarProjectsSection query={normalizedQuery} />
        </div>
      </ScrollArea>

      <Separator />
      <SidebarFooter />
    </div>
  );
}
