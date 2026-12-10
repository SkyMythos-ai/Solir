// Shared DOM helpers used strictly inside native WebView hosts (macOS WKWebView / Tauri / Mobile).
// Contains zero browser networking, zero WebSocket links, and zero fake privileged stubs.
import type { HostUIModule, StorageModule, ThemePreference } from "@solir/native-spec";

const COLOR_SCHEME_CONTENT: Record<ThemePreference, string> = {
  system: "light dark",
  light: "light",
  dark: "dark",
};

export interface WebViewDomHelpers {
  readonly storage: StorageModule;
  readonly hostUI: Pick<HostUIModule, "setColorScheme" | "copyToClipboard">;
}

export function createWebViewDomHelpers(): WebViewDomHelpers {
  return {
    storage: {
      getString(key) {
        try {
          return window.localStorage.getItem(key);
        } catch {
          return null;
        }
      },
      setString(key, value) {
        try {
          window.localStorage.setItem(key, value);
        } catch {
          // Ignore restricted storage in sandboxed WebView origins
        }
      },
      remove(key) {
        try {
          window.localStorage.removeItem(key);
        } catch {
          // Ignore
        }
      },
    },
    hostUI: {
      setColorScheme(pref: ThemePreference) {
        const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
        if (meta) {
          meta.content = COLOR_SCHEME_CONTENT[pref];
        }
        if (pref === "light" || pref === "dark") {
          document.documentElement.dataset.theme = pref;
          return;
        }
        delete document.documentElement.dataset.theme;
      },
      async copyToClipboard(text: string) {
        if (navigator.clipboard?.writeText) {
          await navigator.clipboard.writeText(text).catch(() => null);
        }
      },
    },
  };
}
