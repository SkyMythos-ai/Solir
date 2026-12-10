import { describe, expect, it } from "vitest";
import type { Capabilities, LinkModule, NativeModules } from "@solir/native-spec";
import {
  BootstrapResponseSchema,
  ClefOp,
  FRAME_KIND,
  ListFilesResponseSchema,
  ListThreadsResponseSchema,
  ProjectDiffResponseSchema,
  ProjectSchema,
  RpcRequestSchema,
  RpcResponseSchema,
  SessionSchema,
  create,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  encodeProtoFrame,
  toArrayBuffer,
  toBinary,
} from "@solir/protocol";
import { createObjectGraph, isSessionCliLocked } from "./index";

function makeCliEnv() {
  const listeners = new Set<(buf: ArrayBuffer) => void>();
  const emitToClient = (bytes: Uint8Array) => {
    const ab = toArrayBuffer(bytes);
    for (const cb of listeners) cb(ab);
  };

  const link: LinkModule = {
    async send(frame: ArrayBuffer) {
      const bytes = new Uint8Array(frame);
      const { frames } = decodeBinaryFramesChunked(bytes);
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SESSION_BOOTSTRAP) {
          const boot = toBinary(
            BootstrapResponseSchema,
            create(BootstrapResponseSchema, {
              daemonEpoch: 1n,
              daemonPublicKeyHex: "aa",
              clis: [
                {
                  id: "claude",
                  name: "Claude Code",
                  defaultModel: "claude-sonnet-4-6",
                  models: ["claude-sonnet-4-6"],
                  defaultEffort: "high",
                  effortLevels: ["low", "medium", "high"],
                  enabled: true,
                  found: false,
                },
                {
                  id: "gemini",
                  name: "Gemini CLI",
                  defaultModel: "gemini-2.5-pro",
                  models: ["gemini-2.5-pro", "gemini-2.5-flash"],
                  defaultEffort: "high",
                  effortLevels: ["low", "medium", "high"],
                  enabled: true,
                  found: true,
                },
                {
                  id: "agy",
                  name: "Antigravity CLI",
                  defaultModel: "gemini-4-neon",
                  models: ["gemini-4-neon", "gemini-4-carbon", "gemini-pro-orchestrator-neon"],
                  defaultEffort: "high",
                  effortLevels: ["low", "medium", "high", "xhigh"],
                  modelEffortLevels: {
                    "gemini-4-neon": { levels: ["low", "medium", "high", "xhigh"] },
                    "gemini-4-carbon": { levels: ["low", "medium", "high"] },
                    "gemini-pro-orchestrator-neon": { levels: [] },
                  },
                  enabled: true,
                  found: true,
                },
                {
                  id: "qwen",
                  name: "Qwen Code",
                  defaultModel: "",
                  models: [],
                  defaultEffort: "",
                  effortLevels: [],
                  enabled: true,
                  found: false,
                },
              ],
            })
          );
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: boot,
            })
          );
        } else if (req.op === ClefOp.PROJECT_CREATE) {
          const payload = toBinary(
            ProjectSchema,
            create(ProjectSchema, {
              id: "proj-agy",
              name: "AgyWorkspace",
              dir: "/tmp/agy-ws",
              dirs: ["/tmp/agy-ws"],
              branch: "main",
              coordinatorTool: "agy",
              isGitRepo: true,
            })
          );
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload,
            })
          );
        } else if (req.op === ClefOp.SESSION_CREATE) {
          const payload = toBinary(
            SessionSchema,
            create(SessionSchema, {
              id: "sess-fresh-quick",
              title: "Quick Chat",
              toolId: "claude",
              updatedAt: "2026-12-11T00:00:00Z",
            })
          );
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload,
            })
          );
        } else if (req.op === ClefOp.PROJECT_DIFF) {
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: toBinary(ProjectDiffResponseSchema, create(ProjectDiffResponseSchema, {})),
            })
          );
        } else if (req.op === ClefOp.PROJECT_LIST_FILES) {
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: toBinary(ListFilesResponseSchema, create(ListFilesResponseSchema, {})),
            })
          );
        } else if (req.op === ClefOp.PROJECT_LIST_THREADS) {
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: toBinary(ListThreadsResponseSchema, create(ListThreadsResponseSchema, {})),
            })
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

  return { native, capabilities };
}

describe("Stave CLI selection, effort consistency, & session lock", () => {
  it("syncs selectedCli on project.create, locks the session CLI, and resets incompatible efforts on model switch", async () => {
    const graph = createObjectGraph(makeCliEnv());
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    expect(graph.getState().selectedCli).toBe("claude");
    expect(isSessionCliLocked(graph.getState())).toBe(false);

    await graph.dispatcher.dispatch({
      kind: "project.create",
      name: "AgyWorkspace",
      dir: "/tmp/agy-ws",
      coordinatorCli: "agy",
    });

    const lockedState = graph.getState();
    expect(lockedState.activeProjectId).toBe("proj-agy");
    expect(lockedState.selectedCli).toBe("agy");
    expect(lockedState.selectedModel).toBe("gemini-4-neon");
    expect(lockedState.selectedEffort).toBe("high");
    expect(isSessionCliLocked(lockedState)).toBe(true);

    // Attempting to switch CLI while locked must be blocked
    await graph.dispatcher.dispatch({ kind: "nav.setCli", cli: "claude" });
    expect(graph.getState().selectedCli).toBe("agy");

    // Choosing xhigh on gemini-4-neon works, then switching to gemini-4-carbon (no xhigh) clears effort
    await graph.dispatcher.dispatch({ kind: "nav.setEffort", effort: "xhigh" });
    expect(graph.getState().selectedEffort).toBe("xhigh");
    await graph.dispatcher.dispatch({ kind: "nav.setModel", model: "gemini-4-carbon" });
    expect(graph.getState().selectedEffort).toBe("");

    // Switching to gemini-pro-orchestrator-neon (empty effort list) clears effort too
    await graph.dispatcher.dispatch({ kind: "nav.setEffort", effort: "high" });
    await graph.dispatcher.dispatch({
      kind: "nav.setModel",
      model: "gemini-pro-orchestrator-neon",
    });
    expect(graph.getState().selectedEffort).toBe("");
    graph.dispose();
  });

  it("locks a quick-chat session once a CLI is picked and keeps a new blank session unlocked", async () => {
    const graph = createObjectGraph(makeCliEnv());
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });

    // Initial blank quick chat is unlocked; picking auto resolves to gemini and locks it
    expect(isSessionCliLocked(graph.getState())).toBe(false);
    await graph.dispatcher.dispatch({ kind: "nav.setCli", cli: "auto" });
    expect(graph.getState().selectedCli).toBe("gemini");
    expect(graph.getState().selectedModel).toBe("gemini-2.5-pro");
    expect(isSessionCliLocked(graph.getState())).toBe(true);

    // Subsequent CLI switch in the same session is ignored
    await graph.dispatcher.dispatch({ kind: "nav.setCli", cli: "agy" });
    expect(graph.getState().selectedCli).toBe("gemini");

    // Creating a new blank quick-chat session starts unlocked and allows picking qwen once
    await graph.dispatcher.dispatch({ kind: "session.create", title: "Quick Chat" });
    expect(isSessionCliLocked(graph.getState())).toBe(false);
    await graph.dispatcher.dispatch({ kind: "nav.setCli", cli: "qwen" });
    expect(graph.getState().selectedCli).toBe("qwen");
    expect(graph.getState().selectedModel).toBe("");
    expect(isSessionCliLocked(graph.getState())).toBe(true);
    graph.dispose();
  });
});
