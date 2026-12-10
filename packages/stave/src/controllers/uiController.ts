import { LOCALE_STORAGE_KEY, resolveLocale } from "@solir/i18n";
import { ClefOp, LocaleSettingsSchema } from "@solir/protocol";
import type { ParsedIntentByKind, ParsedIntentRegistry } from "../intents";
import type { ControllerContext } from "./types";

function applySetLocale(ctx: ControllerContext, intent: ParsedIntentByKind<"ui.setLocale">): void {
  const resolved = resolveLocale(intent.preference);
  if (intent.preference === "system") {
    ctx.native.storage.remove(LOCALE_STORAGE_KEY);
  } else {
    ctx.native.storage.setString(LOCALE_STORAGE_KEY, intent.preference);
  }
  const nextPrefSeq = ctx.store.getState().localePrefSeq + 1;
  void ctx.i18n.changeLanguage(resolved);
  ctx.store.setState({
    localePreference: intent.preference,
    resolvedLocale: resolved,
    localePrefSeq: nextPrefSeq,
  });
  void ctx.clef
    .call({
      op: ClefOp.SETTINGS_SET_LOCALE,
      reqSchema: LocaleSettingsSchema,
      reqInit: { locale: resolved, prefSeq: BigInt(nextPrefSeq) },
      resSchema: LocaleSettingsSchema,
    })
    .catch(() => null);
}

type UIHandlers = Pick<
  ParsedIntentRegistry,
  | "nav.setTab"
  | "nav.setSettingsSection"
  | "nav.setSearch"
  | "nav.setCli"
  | "nav.setModel"
  | "nav.setEffort"
  | "ui.toggleSidebar"
  | "ui.setMobileDrawer"
  | "ui.toggleWorkbench"
  | "ui.setWorkbenchTab"
  | "ui.toggleSideChat"
  | "ui.setSpotlight"
  | "ui.setNewProjectDialog"
  | "ui.setSettingsDialog"
  | "ui.setTheme"
  | "ui.setLocale"
  | "ui.setViewportClass"
  | "ui.clearToast"
  | "ui.copyText"
  | "ui.notify"
  | "cache.evict"
>;

export function createUIHandlers(ctx: ControllerContext, clearToastTimer: () => void): UIHandlers {
  return {
    "nav.setTab": (intent) =>
      ctx.store.setState({
        activeTab: intent.tab,
        settingsDialogOpen: intent.tab === "settings",
        mobileDrawerOpen: false,
      }),
    "nav.setSettingsSection": (intent) =>
      ctx.store.setState({
        activeTab: "settings",
        settingsDialogOpen: true,
        settingsSection: intent.section,
      }),
    "nav.setSearch": (intent) => ctx.store.setState({ searchQuery: intent.query }),
    "nav.setCli": (intent) => {
      const cliEntry = ctx.store.getState().clis.find((c) => c.id === intent.cli);
      ctx.store.setState((s) => ({
        selectedCli: intent.cli,
        selectedModel: cliEntry?.defaultModel || s.selectedModel,
        selectedEffort: cliEntry?.defaultEffort || s.selectedEffort,
      }));
      ctx.showToast(`Coordinator switched to ${intent.cli}`);
    },
    "nav.setModel": (intent) => ctx.store.setState({ selectedModel: intent.model }),
    "nav.setEffort": (intent) => ctx.store.setState({ selectedEffort: intent.effort }),
    "ui.toggleSidebar": () =>
      ctx.store.setState((s) => ({ sidebarOpenDesktop: !s.sidebarOpenDesktop })),
    "ui.setMobileDrawer": (intent) => ctx.store.setState({ mobileDrawerOpen: intent.open }),
    "ui.toggleWorkbench": (intent) =>
      ctx.store.setState((s) => ({
        workbenchOpen: Boolean(intent.tab) || !s.workbenchOpen,
        workbenchTab: intent.tab ?? s.workbenchTab,
        sideChatOpen: false,
      })),
    "ui.setWorkbenchTab": (intent) =>
      ctx.store.setState({ workbenchTab: intent.tab, workbenchOpen: true, sideChatOpen: false }),
    "ui.toggleSideChat": () =>
      ctx.store.setState((s) => ({
        sideChatOpen: !s.sideChatOpen,
        workbenchOpen: s.sideChatOpen && s.workbenchOpen,
      })),
    "ui.setSpotlight": (intent) => ctx.store.setState({ spotlightOpen: intent.open }),
    "ui.setNewProjectDialog": (intent) => ctx.store.setState({ newProjectDialogOpen: intent.open }),
    "ui.setSettingsDialog": (intent) =>
      ctx.store.setState((s) => {
        if (intent.open) {
          return { settingsDialogOpen: true, activeTab: "settings" };
        }
        let nextTab = s.activeTab;
        if (s.activeTab === "settings") {
          nextTab = "chat";
        }
        return { settingsDialogOpen: false, activeTab: nextTab };
      }),
    "ui.setTheme": (intent) => {
      ctx.native.hostUI.setColorScheme(intent.preference);
      if (intent.preference === "system") {
        ctx.native.storage.remove("color-scheme");
      } else {
        ctx.native.storage.setString("color-scheme", intent.preference);
      }
      ctx.store.setState({ themePreference: intent.preference });
    },
    "ui.setLocale": (intent) => applySetLocale(ctx, intent),
    "ui.setViewportClass": (intent) =>
      ctx.store.setState((s) => {
        const shrinkingFromWide =
          s.capabilities.viewportClass === "wide" && intent.viewportClass !== "wide";
        return {
          workbenchOpen: !shrinkingFromWide && s.workbenchOpen,
          sideChatOpen: !shrinkingFromWide && s.sideChatOpen,
          capabilities: { ...s.capabilities, viewportClass: intent.viewportClass },
        };
      }),
    "ui.clearToast": () => {
      clearToastTimer();
      ctx.store.setState({ toastMessage: null });
    },
    "ui.copyText": async (intent) => {
      await ctx.native.hostUI.copyToClipboard(intent.text);
      if (intent.label) {
        ctx.showToast(`Copied ${intent.label}`);
        return;
      }
      ctx.showToast("Copied to clipboard");
    },
    "ui.notify": (intent) => {
      ctx.native.hostUI.notify(intent.title, intent.body);
    },
    "cache.evict": async (intent) => {
      await ctx.native.cache.evict(intent.handle);
    },
  };
}
