import { describe, expect, it } from "vitest";
import {
  BootstrapResponseSchema,
  ClefOp,
  create,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  DeleteProjectRequestSchema,
  encodeProtoFrame,
  FRAME_KIND,
  fromBinary,
  ProjectSchema,
  RpcRequestSchema,
  RpcResponseSchema,
  SessionSchema,
  SetProjectArchivedRequestSchema,
  SetSessionArchivedRequestSchema,
  toArrayBuffer,
  toBinary,
} from "@solir/protocol";
import type { Capabilities, LinkModule, NativeModules } from "@solir/native-spec";
import { createObjectGraph, parseExternalAppIntent } from "./index";

function createArchiveTestEnv() {
  const listeners = new Set<(frame: ArrayBuffer) => void>();
  const storageMap = new Map<string, string>();
  const emit = (bytes: Uint8Array) => {
    const ab = toArrayBuffer(bytes);
    for (const cb of listeners) cb(ab);
  };

  const replyOk = (reqId: string, payload: Uint8Array) => {
    emit(encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, { reqId, ok: true, payload }));
  };

  const link: LinkModule = {
    async send(frame: ArrayBuffer) {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SESSION_BOOTSTRAP) {
          replyOk(
            req.reqId,
            toBinary(
              BootstrapResponseSchema,
              create(BootstrapResponseSchema, {
                daemonEpoch: 1n,
                sessions: [
                  { id: "s1", title: "First", toolId: "claude", archived: false },
                  { id: "s2", title: "Second", toolId: "codex", archived: false },
                ],
                projects: [
                  {
                    id: "p1",
                    name: "Alpha",
                    dir: "/tmp/alpha",
                    branch: "main",
                    coordinatorTool: "claude",
                    archived: false,
                  },
                ],
              })
            )
          );
        } else if (req.op === ClefOp.SESSION_SET_ARCHIVED) {
          const r = fromBinary(SetSessionArchivedRequestSchema, req.payload);
          replyOk(
            req.reqId,
            toBinary(
              SessionSchema,
              create(SessionSchema, {
                id: r.sessionId,
                title: "First",
                toolId: "claude",
                archived: r.archived,
              })
            )
          );
        } else if (req.op === ClefOp.PROJECT_SET_ARCHIVED) {
          const r = fromBinary(SetProjectArchivedRequestSchema, req.payload);
          replyOk(
            req.reqId,
            toBinary(
              ProjectSchema,
              create(ProjectSchema, {
                id: r.projectId,
                name: "Alpha",
                dir: "/tmp/alpha",
                branch: "main",
                archived: r.archived,
              })
            )
          );
        } else if (req.op === ClefOp.PROJECT_DELETE) {
          const r = fromBinary(DeleteProjectRequestSchema, req.payload);
          replyOk(req.reqId, toBinary(ProjectSchema, create(ProjectSchema, { id: r.projectId })));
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
    storage: {
      getString: (k) => storageMap.get(k) ?? null,
      setString: (k, v) => void storageMap.set(k, v),
      remove: (k) => void storageMap.delete(k),
    },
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
        return "11".repeat(32);
      },
      async authorize() {
        return {
          grantScope: "once",
          publicKeyHex: "11".repeat(32),
          signatureHex: "ab".repeat(64),
          actor: "test",
        };
      },
    },
    desktop: {
      file: {
        async pickDirectory() {
          return "/tmp/demo";
        },
        async openInHost() {},
      },
    },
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

describe("Session & Project Archive Lifecycle", () => {
  it("archives, restores, and deletes sessions and projects while updating activeSessionId", async () => {
    const graph = createObjectGraph(createArchiveTestEnv());
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    expect(graph.getState().activeSessionId).toBe("s1");

    await graph.dispatcher.dispatch(
      parseExternalAppIntent({ kind: "session.setArchived", sessionId: "s1", archived: true })
    );
    expect(graph.getState().sessions.find((s) => s.id === "s1")?.archived).toBe(true);
    expect(graph.getState().activeSessionId).toBe("s2");

    await graph.dispatcher.dispatch({
      kind: "session.setArchived",
      sessionId: "s1",
      archived: false,
    });
    expect(graph.getState().sessions.find((s) => s.id === "s1")?.archived).toBe(false);

    await graph.dispatcher.dispatch(
      parseExternalAppIntent({ kind: "project.setArchived", projectId: "p1", archived: true })
    );
    expect(graph.getState().projects.find((p) => p.id === "p1")?.archived).toBe(true);

    await graph.dispatcher.dispatch(
      parseExternalAppIntent({ kind: "project.delete", projectId: "p1" })
    );
    expect(graph.getState().projects).toHaveLength(0);
    graph.dispose();
  });
});
