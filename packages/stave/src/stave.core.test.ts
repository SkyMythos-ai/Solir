import { describe, expect, it } from "vitest";
import {
  ApprovalReplySchema,
  ApprovalRequestSchema,
  BootstrapResponseSchema,
  ClefOp,
  create,
  CreateSessionRequestSchema,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  encodeProtoFrame,
  FRAME_KIND,
  fromBinary,
  GrantScope,
  PbApprovalStatus,
  RiskLevel,
  RpcRequestSchema,
  RpcResponseSchema,
  SandboxSettingsSchema,
  SendPromptRequestSchema,
  SendPromptResponseSchema,
  SessionSchema,
  StatusCode,
  toArrayBuffer,
  toBinary,
} from "@solir/protocol";
import { createSolirI18n } from "@solir/i18n";
import {
  classifyViewportWidth,
  parseThemePreference,
  type ApprovalDecision,
  type Capabilities,
  type ComputerUseHostStatus,
  type LinkModule,
  type NativeModules,
  type TrustModule,
} from "@solir/native-spec";
import {
  CLEF_ERROR_DOMAIN,
  ClefRpcError,
  createCodesTranslator,
  createObjectGraph,
  formatErrorForToast,
  HandleLRUCache,
  isClefRpcError,
  isRetryableClefStatus,
  MAX_STATE_PAYLOAD_BYTES,
  parseExternalAppIntent,
} from "./index";

function makeInMemoryClefEnv(trustAuthorize?: TrustModule["authorize"]) {
  const computerUseCalls: string[] = [];
  let hostCuaStatus: ComputerUseHostStatus = {
    available: true,
    running: false,
    accessibilityGranted: false,
    screenRecordingGranted: false,
    requiresPermissions: true,
    attribution: "host",
    binaryPath: "/Applications/Solir.app/Contents/Resources/cua-driver",
    permissionMode: "standard",
  };
  const syncHostCua = (next: Partial<ComputerUseHostStatus>) => {
    hostCuaStatus = { ...hostCuaStatus, ...next };
    return hostCuaStatus;
  };
  const storageMap = new Map<string, string>();
  const cacheMap = new Map<string, ArrayBuffer>();
  const listeners = new Set<(frame: ArrayBuffer) => void>();
  const sentFrames: Uint8Array[] = [];

  const emitToClient = (bytes: Uint8Array) => {
    const ab = toArrayBuffer(bytes);
    for (const cb of listeners) cb(ab);
  };

  const link: LinkModule = {
    async send(frame: ArrayBuffer) {
      const bytes = new Uint8Array(frame);
      sentFrames.push(bytes);
      const { frames } = decodeBinaryFramesChunked(bytes);
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SESSION_BOOTSTRAP) {
          const boot = toBinary(
            BootstrapResponseSchema,
            create(BootstrapResponseSchema, {
              daemonEpoch: 10n,
              daemonPublicKeyHex: "aabbcc",
              approvals: [
                {
                  approvalId: "ap-1",
                  runId: "t-1",
                  sessionId: "s-1",
                  title: "Dangerous command",
                  action: "rm -rf /tmp/demo",
                  impactScope: "local",
                  channel: "desktop",
                  status: PbApprovalStatus.PENDING,
                  createdAt: "2026-12-09T00:00:00Z",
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
        } else if (req.op === ClefOp.SESSION_SEND) {
          const resp = toBinary(
            SendPromptResponseSchema,
            create(SendPromptResponseSchema, { runId: "run-1", userEventSeq: 2n })
          );
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: resp,
            })
          );
        } else if (req.op === ClefOp.SESSION_CREATE) {
          const createReq = fromBinary(CreateSessionRequestSchema, req.payload);
          const sess = toBinary(
            SessionSchema,
            create(SessionSchema, {
              id: "sess-created",
              title: createReq.title,
              toolId: createReq.toolId,
            })
          );
          emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: sess,
            })
          );
        }
      }
    },
    onFrame(cb) {
      listeners.add(cb);
      return () => {
        listeners.delete(cb);
      };
    },
  };

  const native: NativeModules = {
    cache: {
      async get(h) {
        return cacheMap.get(h) ?? null;
      },
      async put(h, b) {
        cacheMap.set(h, b);
      },
      async evict(h) {
        cacheMap.delete(h);
      },
    },
    storage: {
      getString: (k) => storageMap.get(k) ?? null,
      setString: (k, v) => {
        storageMap.set(k, v);
      },
      remove: (k) => {
        storageMap.delete(k);
      },
    },
    hostUI: { setColorScheme() {}, async copyToClipboard() {}, notify() {} },
    link,
    secureStorage: {
      async hasKey(k) {
        return storageMap.has(`secret:${k}`);
      },
      async setSecret(k, v) {
        storageMap.set(`secret:${k}`, v);
      },
      async deleteSecret(k) {
        storageMap.delete(`secret:${k}`);
      },
    },
    trust: {
      async publicKey() {
        return "11".repeat(32);
      },
      authorize:
        trustAuthorize ??
        (async (): Promise<ApprovalDecision> => ({
          grantScope: "once",
          publicKeyHex: "11".repeat(32),
          signatureHex: "ab".repeat(64),
          actor: "macOS TouchID",
        })),
    },
    desktop: {
      file: {
        async pickDirectory() {
          return "/Users/demo/workspace";
        },
        async openInHost() {},
      },
      computerUse: {
        async status() {
          computerUseCalls.push("status");
          return hostCuaStatus;
        },
        async setEnabled(enabled: boolean) {
          computerUseCalls.push(`setEnabled:${enabled}`);
          return syncHostCua({ running: enabled });
        },
        async requestPermissions() {
          computerUseCalls.push("requestPermissions");
          return syncHostCua({ accessibilityGranted: true, screenRecordingGranted: true });
        },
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
  return { native, capabilities, emitToClient, sentFrames, computerUseCalls };
}

describe("Stave x Clef Core Invariants (INV-02, INV-04, INV-05, INV-08, INV-09, INV-10)", () => {
  it("INV-02: dual ObjectGraph instances share zero mutable singleton state", async () => {
    const g1 = createObjectGraph(makeInMemoryClefEnv());
    const g2 = createObjectGraph(makeInMemoryClefEnv());
    await g1.dispatcher.dispatch({ kind: "nav.setSearch", query: "alpha" });
    expect(g1.getState().searchQuery).toBe("alpha");
    expect(g2.getState().searchQuery).toBe("");
    g1.dispose();
    g2.dispose();
  });

  it("INV-04: AppIntent rejects non-serializable values at runtime", async () => {
    const graph = createObjectGraph(makeInMemoryClefEnv());
    await expect(
      graph.dispatcher.dispatch({
        kind: "nav.setSearch",
        query: "ok",
        badFn: (() => {}) as unknown as string,
      })
    ).rejects.toThrow(/INV-04/);
    graph.dispose();
  });

  it("INV-05: monotonic seq drops stale/out-of-order envelopes", () => {
    const graph = createObjectGraph(makeInMemoryClefEnv());
    graph.applyEnvelope({
      sessionId: "s1",
      epoch: 1,
      seq: 5,
      type: "block.delta",
      blockId: "b1",
      blockKind: "text",
      payload: { delta: "Hello" },
      createdAt: "2026-12-09T00:00:00Z",
    });
    graph.applyEnvelope({
      sessionId: "s1",
      epoch: 1,
      seq: 3,
      type: "block.delta",
      blockId: "b1",
      blockKind: "text",
      payload: { delta: " STALE" },
      createdAt: "2026-12-09T00:00:00Z",
    });
    expect(graph.getState().blocksById["b1"]?.content).toBe("Hello");
    graph.dispose();
  });

  it("INV-08: >64KB payload in state is rejected and HandleLRUCache evicts cleanly", () => {
    const graph = createObjectGraph(makeInMemoryClefEnv());
    const giant = "X".repeat(MAX_STATE_PAYLOAD_BYTES + 128);
    expect(() =>
      graph.applyEnvelope({
        sessionId: "s1",
        epoch: 1,
        seq: 1,
        type: "block.delta",
        blockId: "b-huge",
        blockKind: "text",
        payload: { content: giant },
        createdAt: "2026-12-09T00:00:00Z",
      })
    ).toThrow(/INV-08/);

    const lru = new HandleLRUCache(16);
    lru.put("h1", new ArrayBuffer(8));
    lru.put("h2", new ArrayBuffer(8));
    lru.put("h3", new ArrayBuffer(8));
    expect(lru.get("h1")).toBeNull();
    expect(lru.get("h3")).not.toBeNull();
    graph.dispose();
  });

  it("INV-09: Clef reverse APPROVAL_REQUEST invokes TrustModule and rejects forged/empty signatures", async () => {
    const env = makeInMemoryClefEnv();
    const graph = createObjectGraph(env);
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    expect(graph.getState().approvalsById["ap-1"]?.status).toBe("pending");

    // Trigger reverse kernel -> client APPROVAL_REQUEST frame
    const apPayload = toBinary(
      ApprovalRequestSchema,
      create(ApprovalRequestSchema, {
        approvalId: "ap-rev-1",
        challengeHash: "ch-1",
        nonce: "n-1",
        riskLevel: RiskLevel.CRITICAL,
        targetResource: "api.unknown.dev",
        impactScope: "Outbound HTTPS",
        allowRememberForProject: true,
        expiresAtUnix: BigInt(Math.floor(Date.now() / 1000) + 120),
      })
    );
    env.emitToClient(
      encodeProtoFrame(FRAME_KIND.RPC_REQ, RpcRequestSchema, {
        reqId: "kreq-9",
        op: ClefOp.APPROVAL_REQUEST,
        payload: apPayload,
      })
    );
    await new Promise((r) => setTimeout(r, 15));

    const lastSent = env.sentFrames[env.sentFrames.length - 1]!;
    const { frames } = decodeBinaryFramesChunked(lastSent);
    expect(frames[0]?.kind).toBe(FRAME_KIND.RPC_RES);
    const rpcRes = decodeProtoFrame(RpcResponseSchema, frames[0]!);
    expect(rpcRes.ok).toBe(true);
    const reply = fromBinary(ApprovalReplySchema, rpcRes.payload);
    expect(reply.grantScope).toBe(GrantScope.ONCE);
    expect(reply.signatureHex).toBe("ab".repeat(64));

    // Verify empty signature cannot unlock approval
    const badEnv = makeInMemoryClefEnv(async () => ({
      grantScope: "once",
      publicKeyHex: "",
      signatureHex: "",
      actor: "spoof",
    }));
    const badGraph = createObjectGraph(badEnv);
    await badGraph.dispatcher.dispatch({ kind: "session.bootstrap" });
    await badGraph.dispatcher.dispatch({
      kind: "approval.resolve",
      approvalId: "ap-1",
      decision: "approved",
      actor: "spoof",
      idempotencyKey: "k-spoof",
    });
    expect(badGraph.getState().approvalsById["ap-1"]?.status).toBe("pending");
    graph.dispose();
    badGraph.dispose();
  });

  it("INV-10: classifyViewportWidth matches Swift/Kotlin responsive breakpoints", () => {
    expect(classifyViewportWidth(390)).toBe("compact");
    expect(classifyViewportWidth(900)).toBe("medium");
    expect(classifyViewportWidth(1440)).toBe("wide");
  });

  it("Tiered Native Capabilities: Mobile desktop={} degrades file picker cleanly while keeping Keychain; Desktop stores zero plaintext in StaveState", async () => {
    const mobileEnv = makeInMemoryClefEnv();
    const mobileGraph = createObjectGraph({
      native: {
        cache: mobileEnv.native.cache,
        storage: mobileEnv.native.storage,
        hostUI: mobileEnv.native.hostUI,
        link: mobileEnv.native.link,
        secureStorage: mobileEnv.native.secureStorage,
        trust: mobileEnv.native.trust,
        desktop: {},
      },
      capabilities: mobileEnv.capabilities,
    });
    await mobileGraph.dispatcher.dispatch({
      kind: "secrets.set",
      key: "OPENAI_API_KEY",
      value: "sk-mobile-keychain-ok",
    });
    expect(mobileGraph.getState().configuredSecrets["OPENAI_API_KEY"]).toBe(true);
    expect(JSON.stringify(mobileGraph.getState())).not.toContain("sk-mobile-keychain-ok");
    await mobileGraph.dispatcher.dispatch({
      kind: "sandbox.pickAndGrantPath",
      access: "read_only",
      scope: "project",
    });
    expect(mobileGraph.getState().toastMessage).toContain("Desktop app");
    mobileGraph.dispose();

    const deskEnv = makeInMemoryClefEnv();
    const deskGraph = createObjectGraph(deskEnv);
    await deskGraph.dispatcher.dispatch({
      kind: "secrets.set",
      key: "ANTHROPIC_API_KEY",
      value: "sk-ant-never-in-state-999",
    });
    expect(deskGraph.getState().configuredSecrets["ANTHROPIC_API_KEY"]).toBe(true);
    expect(JSON.stringify(deskGraph.getState())).not.toContain("sk-ant-never-in-state-999");
    await deskGraph.dispatcher.dispatch({
      kind: "secrets.delete",
      key: "ANTHROPIC_API_KEY",
    });
    expect(deskGraph.getState().configuredSecrets["ANTHROPIC_API_KEY"]).toBe(false);
    deskGraph.dispose();
  });

  it("L0 Boundary Validation: trims/defaults once at dispatcher boundary and rejects blank inputs before L2 controllers", async () => {
    const env = makeInMemoryClefEnv();
    const graph = createObjectGraph(env);

    // Blank chat.send & sidechat.send rejected at L0 with zero frames or blocks
    await graph.dispatcher.dispatch({
      kind: "chat.send",
      sessionId: "s-1",
      prompt: "   \n\t  ",
      cli: "claude",
      idempotencyKey: "k-blank-chat",
    });
    await graph.dispatcher.dispatch({
      kind: "sidechat.send",
      prompt: "   ",
      idempotencyKey: "k-blank-side",
    });
    expect(env.sentFrames).toHaveLength(0);
    expect(Object.keys(graph.getState().blocksById)).toHaveLength(0);
    expect(graph.getState().sideChatBlocks).toHaveLength(0);

    // Padded chat.send normalized once at L0
    await graph.dispatcher.dispatch({
      kind: "chat.send",
      sessionId: "s-1",
      prompt: "  hello stave  ",
      cli: "claude",
      idempotencyKey: "k-valid-chat",
    });
    expect(graph.getState().blocksById["blk-user-k-valid-chat"]?.content).toBe("hello stave");
    const lastSent = env.sentFrames[env.sentFrames.length - 1]!;
    const rpcReq = decodeProtoFrame(
      RpcRequestSchema,
      decodeBinaryFramesChunked(lastSent).frames[0]!
    );
    expect(fromBinary(SendPromptRequestSchema, rpcReq.payload).prompt).toBe("hello stave");

    // Blank secrets.set shows toast and never writes; padded key trims once at L0
    await graph.dispatcher.dispatch({ kind: "secrets.set", key: "   ", value: "sk-123" });
    expect(graph.getState().toastMessage).toBe("Secret key and value are required");
    await graph.dispatcher.dispatch({ kind: "secrets.set", key: "OPENAI_API_KEY", value: "   " });
    expect(graph.getState().configuredSecrets["OPENAI_API_KEY"]).toBeUndefined();
    await graph.dispatcher.dispatch({
      kind: "secrets.set",
      key: "  OPENAI_API_KEY  ",
      value: "sk-valid",
    });
    expect(graph.getState().configuredSecrets["OPENAI_API_KEY"]).toBe(true);

    // Blank session.create title defaults once at L0
    await graph.dispatcher.dispatch({ kind: "session.create", title: "   " });
    expect(graph.getState().sessions[0]?.title).toBe("New Solir Session");

    // Blank project.create dropped at L0
    const frameCountBefore = env.sentFrames.length;
    await graph.dispatcher.dispatch({
      kind: "project.create",
      name: "  ",
      dir: "/tmp/x",
      coordinatorCli: "claude",
    });
    expect(env.sentFrames).toHaveLength(frameCountBefore);

    // Bootstrap approval keeps non-optional riskLevel and does not leak raw serverStampHex
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    const ap = graph.getState().approvalsById["ap-1"];
    expect(ap?.riskLevel).toBe("high");
    expect("serverStampHex" in (ap as unknown as Record<string, unknown>)).toBe(false);

    graph.dispose();
  });

  it("L0 External Intent & Theme Parsers: reject malformed untrusted bridge inputs", () => {
    expect(() => parseExternalAppIntent(null)).toThrow(/L0 intent parse error/);
    expect(() => parseExternalAppIntent([])).toThrow(/L0 intent parse error/);
    expect(() => parseExternalAppIntent({ kind: "unknown.op" })).toThrow(/unknown kind/);
    expect(() => parseExternalAppIntent({ kind: "nav.setTab", tab: "bogus" })).toThrow(
      /invalid field "tab"/
    );
    expect(() =>
      parseExternalAppIntent({ kind: "settings.setPermissionMode", mode: "root" })
    ).toThrow(/invalid field "mode"/);
    expect(() => parseExternalAppIntent({ kind: "ui.setSpotlight", open: "yes" })).toThrow(
      /invalid field "open"/
    );
    expect(() => parseExternalAppIntent({ kind: "secrets.check", keys: [123] })).toThrow(
      /invalid field "keys"/
    );

    expect(parseExternalAppIntent({ kind: "nav.setTab", tab: "employees" })).toEqual({
      kind: "nav.setTab",
      tab: "employees",
    });
    expect(parseThemePreference("dark")).toBe("dark");
    expect(parseThemePreference("invalid")).toBe("system");
    expect(parseThemePreference(null)).toBe("system");
  });

  it("Option C ClefRpcError: preserves all AIP-193 wire fields through ClefClient and classifies retryable codes", async () => {
    const env = makeInMemoryClefEnv();
    const origSend = env.native.link.send;
    env.native.link.send = async (frame: ArrayBuffer) => {
      const bytes = new Uint8Array(frame);
      const { frames } = decodeBinaryFramesChunked(bytes);
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SANDBOX_MOVE_ROOT) {
          env.emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: false,
              error: {
                code: StatusCode.PERMISSION_DENIED,
                reason: "ERR_NATIVE_HOST_REQUIRED",
                domain: CLEF_ERROR_DOMAIN,
                i18nKey: "err.native_host_required",
                detail: "sandbox mutation requires local native host",
                metadata: { op: "SANDBOX_MOVE_ROOT", surface: "remote" },
                retryAfterMs: 1500n,
              },
            })
          );
          return;
        }
      }
      await origSend(frame);
    };

    const graph = createObjectGraph(env);
    let caught: unknown;
    try {
      await graph.clef.call({
        op: ClefOp.SANDBOX_MOVE_ROOT,
        reqSchema: SendPromptRequestSchema,
        reqInit: { sessionId: "s-1", prompt: "x", toolId: "claude", idempotencyKey: "k" },
        resSchema: SandboxSettingsSchema,
      });
    } catch (err) {
      caught = err;
    }

    expect(isClefRpcError(caught)).toBe(true);
    if (!isClefRpcError(caught)) throw new Error("expected ClefRpcError");
    expect(caught.code).toBe(StatusCode.PERMISSION_DENIED);
    expect(caught.reason).toBe("ERR_NATIVE_HOST_REQUIRED");
    expect(caught.domain).toBe("clef.solir.ai");
    expect(caught.i18nKey).toBe("err.native_host_required");
    expect(caught.detail).toBe("sandbox mutation requires local native host");
    expect(caught.metadata).toEqual({ op: "SANDBOX_MOVE_ROOT", surface: "remote" });
    expect(caught.retryAfterMs).toBe(1500n);
    expect(caught.message).toBe("sandbox mutation requires local native host");

    expect(isRetryableClefStatus(StatusCode.UNAVAILABLE)).toBe(true);
    expect(isRetryableClefStatus(StatusCode.DEADLINE_EXCEEDED)).toBe(true);
    expect(isRetryableClefStatus(StatusCode.RESOURCE_EXHAUSTED)).toBe(true);
    expect(isRetryableClefStatus(StatusCode.ABORTED)).toBe(true);
    expect(isRetryableClefStatus(StatusCode.PERMISSION_DENIED)).toBe(false);
    expect(isRetryableClefStatus(StatusCode.UNAUTHENTICATED)).toBe(false);
    expect(isRetryableClefStatus(StatusCode.INVALID_ARGUMENT)).toBe(false);
    expect(isRetryableClefStatus(StatusCode.OK)).toBe(false);

    graph.dispose();
  });

  it("Option C Localization: resolves codes.json err.* keys in en-US and zh-CN with clean fallbacks", async () => {
    const enI18n = createSolirI18n("en-US");
    const zhI18n = createSolirI18n("zh-CN");
    const tEn = createCodesTranslator(enI18n);
    const tZh = createCodesTranslator(zhI18n);

    const hostErr = new ClefRpcError({
      code: StatusCode.PERMISSION_DENIED,
      reason: "ERR_NATIVE_HOST_REQUIRED",
      domain: CLEF_ERROR_DOMAIN,
      i18nKey: "err.native_host_required",
      detail: "raw technical detail",
    });
    expect(formatErrorForToast(hostErr, tEn, "fallback")).toBe(
      "This action can only be performed from the local native Solir app."
    );
    expect(formatErrorForToast(hostErr, tZh, "fallback")).toBe(
      "此操作仅支持在本地原生 Solir 应用中执行。"
    );

    const pairedErr = new ClefRpcError({
      code: StatusCode.UNAUTHENTICATED,
      reason: "ERR_PAIRED_DEVICE_REQUIRED",
      domain: CLEF_ERROR_DOMAIN,
      i18nKey: "err.paired_device_required",
      detail: "unpaired peer",
    });
    expect(formatErrorForToast(pairedErr, tEn, "fallback")).toBe(
      "A paired device with cryptographic verification is required for this action."
    );
    expect(formatErrorForToast(pairedErr, tZh, "fallback")).toBe(
      "此操作需要已完成配对并通过加密验证的设备。"
    );

    // Unknown key falls back cleanly to detail -> reason -> fallback
    const unknownKeyErr = new ClefRpcError({
      code: StatusCode.INTERNAL,
      reason: "CUSTOM_REASON",
      i18nKey: "err.nonexistent_future_code",
      detail: "custom detail text",
    });
    expect(formatErrorForToast(unknownKeyErr, tEn, "fallback")).toBe("custom detail text");

    const reasonOnlyErr = new ClefRpcError({
      code: StatusCode.INTERNAL,
      reason: "REASON_ONLY",
      i18nKey: "err.nonexistent_future_code",
    });
    expect(formatErrorForToast(reasonOnlyErr, tEn, "fallback")).toBe("REASON_ONLY");

    const emptyErr = new ClefRpcError({ code: StatusCode.UNKNOWN });
    expect(formatErrorForToast(emptyErr, tEn, "fallback msg")).toBe("fallback msg");

    // End-to-end controller dispatch: sidechat.send & sandbox.moveRoot surface localized toasts cleanly
    const env = makeInMemoryClefEnv();
    env.native.link.send = async (frame: ArrayBuffer) => {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        env.emitToClient(
          encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
            reqId: req.reqId,
            ok: false,
            error: {
              code: StatusCode.UNAUTHENTICATED,
              reason: "ERR_PAIRED_DEVICE_REQUIRED",
              domain: CLEF_ERROR_DOMAIN,
              i18nKey: "err.paired_device_required",
              detail: "device not paired",
            },
          })
        );
      }
    };
    const graph = createObjectGraph(env);
    await graph.dispatcher.dispatch({
      kind: "sidechat.send",
      prompt: "hello sidechat",
      idempotencyKey: "k-side-err",
    });
    expect(graph.getState().toastMessage).toBe(
      "A paired device with cryptographic verification is required for this action."
    );

    await graph.i18n.changeLanguage("zh-CN");
    await graph.dispatcher.dispatch({
      kind: "sandbox.moveRoot",
      newRootPath: "/tmp/new-sandbox",
    });
    expect(graph.getState().toastMessage).toBe("此操作需要已完成配对并通过加密验证的设备。");
    graph.dispose();
  });

  it("Option C Reverse APPROVAL_REQUEST decline emits structured PERMISSION_DENIED RpcError and Keychain failures do not falsely mark saved", async () => {
    const env = makeInMemoryClefEnv(async () => {
      throw new Error("TouchID canceled by owner");
    });
    env.native.secureStorage.setSecret = async () => {
      throw new Error("OS Keychain locked");
    };
    const graph = createObjectGraph(env);

    const apPayload = toBinary(
      ApprovalRequestSchema,
      create(ApprovalRequestSchema, {
        approvalId: "ap-decline-1",
        challengeHash: "ch-decline",
        nonce: "n-decline",
        riskLevel: RiskLevel.HIGH,
        targetResource: "rm -rf /tmp/x",
        impactScope: "local",
        allowRememberForProject: false,
        expiresAtUnix: BigInt(Math.floor(Date.now() / 1000) + 120),
      })
    );
    env.emitToClient(
      encodeProtoFrame(FRAME_KIND.RPC_REQ, RpcRequestSchema, {
        reqId: "kreq-decline",
        op: ClefOp.APPROVAL_REQUEST,
        payload: apPayload,
      })
    );
    await new Promise((r) => setTimeout(r, 15));

    const lastSent = env.sentFrames[env.sentFrames.length - 1]!;
    const { frames } = decodeBinaryFramesChunked(lastSent);
    expect(frames[0]?.kind).toBe(FRAME_KIND.RPC_RES);
    const rpcRes = decodeProtoFrame(RpcResponseSchema, frames[0]!);
    expect(rpcRes.reqId).toBe("kreq-decline");
    expect(rpcRes.ok).toBe(false);
    expect(rpcRes.error?.code).toBe(StatusCode.PERMISSION_DENIED);
    expect(rpcRes.error?.reason).toBe("TRUST_DECLINED");
    expect(rpcRes.error?.domain).toBe("clef.solir.ai");
    expect(rpcRes.error?.i18nKey).toBe("err.trust_declined");
    expect(rpcRes.error?.detail).toBe("TouchID canceled by owner");

    await graph.dispatcher.dispatch({
      kind: "secrets.set",
      key: "OPENAI_API_KEY",
      value: "sk-fail-keychain",
    });
    expect(graph.getState().configuredSecrets["OPENAI_API_KEY"]).toBeUndefined();
    expect(graph.getState().toastMessage).toBe("OS Keychain locked");

    graph.dispose();
  });

  it("Computer Use: toggles sandbox policy, syncs host daemon, and handles permission grants", async () => {
    const env = makeInMemoryClefEnv();
    const origSend = env.native.link.send.bind(env.native.link);
    let persistedEnabled = false;
    env.native.link.send = async (frame: ArrayBuffer) => {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SANDBOX_SET_COMPUTER_USE) {
          persistedEnabled = !persistedEnabled;
          const payload = buildComputerUseSandboxPayload(persistedEnabled);
          env.emitToClient(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload,
            })
          );
          return;
        }
      }
      await origSend(frame);
    };

    const graph = createObjectGraph(env);
    await graph.dispatcher.dispatch({ kind: "session.bootstrap" });
    expect(env.computerUseCalls).toEqual(["status"]);
    expect(graph.getState().computerUseHost?.running).toBe(false);

    await graph.dispatcher.dispatch({ kind: "sandbox.setComputerUse", enabled: true });
    expect(graph.getState().sandbox?.computerUse.enabled).toBe(true);
    expect(graph.getState().computerUseHost?.running).toBe(true);

    await graph.dispatcher.dispatch({ kind: "computerUse.requestPermissions" });
    expect(graph.getState().computerUseHost?.accessibilityGranted).toBe(true);
    expect(graph.getState().computerUseHost?.screenRecordingGranted).toBe(true);

    await graph.dispatcher.dispatch({ kind: "computerUse.refreshStatus" });
    expect(env.computerUseCalls).toEqual([
      "status",
      "setEnabled:true",
      "requestPermissions",
      "status",
    ]);

    const parsedIntent = parseExternalAppIntent({ kind: "sandbox.setComputerUse", enabled: false });
    expect(parsedIntent).toEqual({ kind: "sandbox.setComputerUse", enabled: false });
    graph.dispose();
  });
});

function buildComputerUseSandboxPayload(enabled: boolean): Uint8Array {
  let updatedAtUnix = 0n;
  if (enabled) {
    updatedAtUnix = 1700000000n;
  }
  return toBinary(
    SandboxSettingsSchema,
    create(SandboxSettingsSchema, {
      rootPath: "/tmp/sandbox",
      activeProfileId: "default",
      computerUse: {
        enabled,
        updatedAtUnix,
        permissionMode: "standard",
      },
    })
  );
}
