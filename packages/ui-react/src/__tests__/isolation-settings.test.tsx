import { describe, expect, it } from "vitest";
import { act, cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import type { Capabilities, LinkModule, NativeModules } from "@solir/native-spec";
import {
  BootstrapResponseSchema,
  ClefOp,
  FRAME_KIND,
  ImportAuthRequestSchema,
  ImportAuthResponseSchema,
  ListToolsResponseSchema,
  RpcRequestSchema,
  RpcResponseSchema,
  SandboxSettingsSchema,
  create,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  encodeProtoFrame,
  toArrayBuffer,
  toBinary,
} from "@solir/protocol";
import { createObjectGraph } from "@solir/stave";
import { StaveProvider } from "../primitives/StaveContext";
import { StreamBlockRow } from "../components/StreamBlockRow";
import { IsolationSettingsSection } from "../components/settings/SettingsGeneralSections";

function emitResponse(
  listeners: ReadonlySet<(buf: ArrayBuffer) => void>,
  reqId: string,
  payload: Uint8Array
): void {
  const ab = toArrayBuffer(
    encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, { reqId, ok: true, payload })
  );
  for (const cb of listeners) cb(ab);
}

function makeIsolationGraph() {
  const listeners = new Set<(buf: ArrayBuffer) => void>();
  const ops: number[] = [];

  const link: LinkModule = {
    async send(frame: ArrayBuffer) {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        ops.push(req.op);
        if (req.op === ClefOp.SESSION_BOOTSTRAP) {
          emitResponse(
            listeners,
            req.reqId,
            toBinary(
              BootstrapResponseSchema,
              create(BootstrapResponseSchema, {
                daemonEpoch: 1n,
                daemonPublicKeyHex: "aa",
                clis: [
                  { id: "claude", name: "Claude Code", enabled: true, found: false },
                  { id: "agy", name: "Antigravity CLI", enabled: true, found: false },
                ],
                sandbox: {
                  rootPath: "/tmp/sb",
                  activeProfileId: "default",
                  profiles: [
                    {
                      id: "default",
                      name: "Default",
                      homePath: "/tmp/sb/profiles/default/home",
                    },
                  ],
                  discovery: { allowPathScan: false, allowAuthCheck: false },
                },
              })
            )
          );
        } else if (req.op === ClefOp.SANDBOX_SET_DISCOVERY) {
          emitResponse(
            listeners,
            req.reqId,
            toBinary(
              SandboxSettingsSchema,
              create(SandboxSettingsSchema, {
                rootPath: "/tmp/sb",
                activeProfileId: "default",
                profiles: [
                  {
                    id: "default",
                    name: "Default",
                    homePath: "/tmp/sb/profiles/default/home",
                  },
                ],
                discovery: { allowPathScan: true, allowAuthCheck: true },
              })
            )
          );
        } else if (req.op === ClefOp.SANDBOX_IMPORT_AUTH) {
          const importReq = decodeProtoFrame(ImportAuthRequestSchema, f);
          emitResponse(
            listeners,
            req.reqId,
            toBinary(
              ImportAuthResponseSchema,
              create(ImportAuthResponseSchema, {
                imported: true,
                profileId: importReq.profileId || "default",
                toolId: importReq.toolId,
                copiedFiles: ["keychain:gemini/antigravity"],
              })
            )
          );
        } else if (req.op === ClefOp.TOOLS_LIST) {
          emitResponse(
            listeners,
            req.reqId,
            toBinary(
              ListToolsResponseSchema,
              create(ListToolsResponseSchema, {
                tools: [
                  {
                    id: "claude",
                    name: "Claude Code",
                    installed: true,
                    binaryPath: "/usr/local/bin/claude",
                    authenticated: true,
                    loginHint: "claude auth login",
                  },
                  {
                    id: "agy",
                    name: "Antigravity CLI",
                    installed: true,
                    binaryPath: "/Users/demo/.local/bin/agy",
                    authenticated: true,
                    loginHint: "agy login",
                  },
                ],
              })
            )
          );
        }
      }
    },
    onFrame(cb) {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
  };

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
    link,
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
          signatureHex: "sig-ok",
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

  return { graph: createObjectGraph({ native, capabilities }), ops };
}

describe("IsolationSettingsSection host CLI discovery and user attachment bubbles", () => {
  it("toggles host CLI discovery and syncs detected CLIs into Stave state", async () => {
    const { graph, ops } = makeIsolationGraph();
    await act(async () => {
      await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    });

    const { container } = render(
      <StaveProvider graph={graph}>
        <IsolationSettingsSection />
      </StaveProvider>
    );

    const toggle = container.querySelector('button[aria-label="Local Agent CLI Discovery"]');
    expect(toggle).not.toBeNull();
    if (toggle) {
      fireEvent.click(toggle);
    }

    await waitFor(() => {
      expect(ops).toContain(ClefOp.SANDBOX_SET_DISCOVERY);
      expect(ops).toContain(ClefOp.TOOLS_LIST);
      expect(graph.getState().sandbox?.discovery.allowPathScan).toBe(true);
      expect(graph.getState().clis.find((c) => c.id === "claude")?.found).toBe(true);
      expect(graph.getState().clis.find((c) => c.id === "agy")?.path).toBe(
        "/Users/demo/.local/bin/agy"
      );
      expect(container.textContent).toContain("/usr/local/bin/claude");
      expect(container.textContent).toContain("/Users/demo/.local/bin/agy");
    });

    const importButtons = Array.from(container.querySelectorAll("button")).filter((btn) =>
      btn.textContent?.includes("Import local login")
    );
    expect(importButtons.length).toBeGreaterThanOrEqual(2);
    if (importButtons[1]) {
      fireEvent.click(importButtons[1]);
    }
    await waitFor(() => {
      expect(ops).toContain(ClefOp.SANDBOX_IMPORT_AUTH);
    });

    const otherButtons = Array.from(container.querySelectorAll("button")).filter((btn) =>
      btn.textContent?.includes("Use another account")
    );
    expect(otherButtons.length).toBeGreaterThanOrEqual(2);
    if (otherButtons[1]) {
      fireEvent.click(otherButtons[1]);
    }
    await waitFor(() => {
      expect(container.textContent).toContain('HOME="/tmp/sb/profiles/default/home" agy login');
    });

    cleanup();
    graph.dispose();
  });

  it("renders sent image attachment chips in user message bubbles", () => {
    const { graph } = makeIsolationGraph();
    const graphWithBlocks = createObjectGraph({
      native: {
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
              signatureHex: "sig-ok",
              actor: "test",
            };
          },
        },
        desktop: {},
      },
      capabilities: {
        supportsNativeLiquidGlass: false,
        supportsLocalPty: false,
        supportsFilePicker: false,
        supportsP2PDirect: false,
        supportsSystemKeychain: false,
        prefersReducedTransparency: false,
        prefersReducedMotion: false,
        viewportClass: "wide",
      },
      seedBlocks: {
        s1: [
          {
            id: "u-img-1",
            sessionId: "s1",
            role: "user",
            kind: "text",
            content: "What is in this screenshot?",
            meta: { attachments: ["/Users/demo/.skybot/uploads/s1/seedance25-sidebar.png"] },
            createdAt: "2026-12-11T00:00:00Z",
          },
        ],
      },
    });

    const { container } = render(
      <StaveProvider graph={graphWithBlocks}>
        <StreamBlockRow blockId="u-img-1" />
      </StaveProvider>
    );

    expect(container.textContent).toContain("seedance25-sidebar.png");
    expect(container.textContent).toContain("What is in this screenshot?");

    cleanup();
    graph.dispose();
    graphWithBlocks.dispose();
  });
});
