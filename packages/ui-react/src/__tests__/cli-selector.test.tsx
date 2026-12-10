import { describe, expect, it } from "vitest";
import { act, cleanup, render } from "@testing-library/react";
import type { CLIRuntimeInfo } from "@solir/protocol";
import type { Capabilities, NativeModules } from "@solir/native-spec";
import { createObjectGraph } from "@solir/stave";
import { StaveProvider } from "../primitives/StaveContext";
import { CliBrandIcon, resolveCliDisplayName } from "../components/CliBrandIcon";
import { ComposerEngineControls } from "../components/ComposerControls";
import { NewProjectDialog, resolveProjectCliOptions } from "../components/dialogs/NewProjectDialog";

function makeTestGraph() {
  const native: NativeModules = {
    cache: {
      async get() {
        return null;
      },
      async put() {},
      async evict() {},
    },
    storage: { getString: () => null, setString() {}, remove() {} },
    hostUI: { setColorScheme() {}, async copyToClipboard() {}, notify() {} },
    link: {
      async send() {},
      onFrame: () => () => {},
    },
    secureStorage: {
      async hasKey() {
        return false;
      },
      async setSecret() {},
      async deleteSecret() {},
    },
    trust: {
      async publicKey() {
        return "00".repeat(32);
      },
      async authorize() {
        return {
          grantScope: "once",
          publicKeyHex: "00".repeat(32),
          signatureHex: "sig-ok-123",
          actor: "test",
        };
      },
    },
    desktop: {},
  };
  const capabilities: Capabilities = {
    supportsNativeLiquidGlass: false,
    supportsLocalPty: false,
    supportsFilePicker: false,
    supportsP2PDirect: false,
    supportsSystemKeychain: false,
    prefersReducedTransparency: false,
    prefersReducedMotion: false,
    viewportClass: "wide",
  };
  return createObjectGraph({ native, capabilities });
}

function makeCli(id: string, name: string, enabled = true): CLIRuntimeInfo {
  return {
    id,
    name,
    cmd: id,
    path: "",
    ver: "",
    auth: "",
    roleHint: "",
    defaultModel: "",
    models: [],
    defaultEffort: "",
    effortLevels: [],
    modelEffortLevels: {},
    mode: "native",
    supportsMaas: false,
    enabled,
    ping: "",
    found: true,
  };
}

describe("CliBrandIcon and CLI selector options", () => {
  it("renders a brand SVG icon for every supported CLI and unknown fallback", () => {
    const ids = [
      "claude",
      "codex",
      "agy",
      "gemini",
      "qwen",
      "pi",
      "dsh",
      "grok",
      "opencode",
      "auto",
      "custom-unknown",
    ];
    const { container } = render(
      <div>
        {ids.map((id) => (
          <CliBrandIcon key={id} cliId={id} />
        ))}
      </div>
    );
    for (const id of ids) {
      const iconWrap = container.querySelector(`[data-cli-icon="${id}"]`);
      expect(iconWrap).not.toBeNull();
      expect(iconWrap?.querySelector("svg")).not.toBeNull();
    }
    cleanup();
  });

  it("includes Antigravity CLI in NewProjectDialog fallback options when clis is empty", () => {
    const options = resolveProjectCliOptions([]);
    expect(options.map((o) => o.id)).toEqual([
      "claude",
      "codex",
      "agy",
      "gemini",
      "qwen",
      "pi",
      "auto",
    ]);
    expect(options.find((o) => o.id === "agy")?.name).toBe("Antigravity CLI");
    expect(options.find((o) => o.id === "auto")?.name).toBe("Auto Router");
  });

  it("maps enabled bootstrap clis with resolved names and appends auto once", () => {
    const clis: CLIRuntimeInfo[] = [
      makeCli("claude", "Claude Code", true),
      makeCli("codex", "OpenAI Codex", true),
      makeCli("agy", "Antigravity CLI", true),
      makeCli("dsh", "dsh", true),
      makeCli("grok", "Grok Build", false),
    ];
    const options = resolveProjectCliOptions(clis);
    expect(options).toEqual([
      { id: "claude", name: "Claude Code" },
      { id: "codex", name: "OpenAI Codex" },
      { id: "agy", name: "Antigravity CLI" },
      { id: "dsh", name: "DeepSeek Harness" },
      { id: "auto", name: "Auto Router" },
    ]);
    expect(resolveCliDisplayName("agy", "agy")).toBe("Antigravity CLI");
  });

  it("renders brand logo inside NewProjectDialog and ComposerEngineControls (unlocked select -> locked badge)", async () => {
    const graph = makeTestGraph();
    await act(async () => {
      await graph.dispatcher.dispatch({ kind: "ui.setNewProjectDialog", open: true });
    });

    const { container } = render(
      <StaveProvider graph={graph}>
        <NewProjectDialog />
        <ComposerEngineControls />
      </StaveProvider>
    );

    const dialogTrigger = document.body.querySelector(
      '[role="dialog"] [data-slot="select-trigger"]'
    );
    expect(dialogTrigger).not.toBeNull();
    expect(dialogTrigger?.querySelector('[data-cli-icon="claude"] svg')).not.toBeNull();

    // Unlocked initially: renders dropdown trigger with default claude icon
    const composerTrigger = container.querySelector('[data-slot="select-trigger"]');
    expect(composerTrigger).not.toBeNull();
    expect(composerTrigger?.querySelector('[data-cli-icon="claude"] svg')).not.toBeNull();

    // Selecting agy locks the session CLI and replaces the dropdown with a read-only locked badge
    await act(async () => {
      await graph.dispatcher.dispatch({ kind: "nav.setCli", cli: "agy" });
    });
    expect(container.querySelector('[data-slot="select-trigger"]')).toBeNull();
    const lockedBadge = container.querySelector('[data-cli-locked="true"]');
    expect(lockedBadge).not.toBeNull();
    expect(lockedBadge?.querySelector('[data-cli-icon="agy"] svg')).not.toBeNull();
    expect(lockedBadge?.textContent).toContain("Antigravity CLI");

    cleanup();
  });
});
