// DEV/DEMO ONLY — 100% tree-shaken out of production `build:embed` via `@solir/dev-mock-link` alias.
import type { LinkModule } from "@solir/native-spec";
import {
  BootstrapResponseSchema,
  ClefOp,
  create,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  encodeProtoFrame,
  FRAME_KIND,
  fromBinary,
  ItemDeltaSchema,
  PbStreamBlockKind,
  PbStreamBlockRole,
  PermissionMode,
  RpcRequestSchema,
  RpcResponseSchema,
  SandboxDriverKind,
  SendPromptRequestSchema,
  SendPromptResponseSchema,
  StreamBlockSchema,
  SyncDeltaOp,
  SyncDeltaSchema,
  SyncTopic,
  toArrayBuffer,
  toBinary,
  TurnEventSchema,
} from "@solir/protocol";

export const SOLIR_DEV_MOCK_LINK_MARKER = true;
const MOCK_DAEMON_PUBLIC_KEY = "de".repeat(32);

function buildMockBootstrapBytes(): Uint8Array {
  return toBinary(
    BootstrapResponseSchema,
    create(BootstrapResponseSchema, {
      daemonEpoch: 1n,
      daemonPublicKeyHex: MOCK_DAEMON_PUBLIC_KEY,
      permissionMode: PermissionMode.STANDARD,
      sandbox: {
        rootPath: "~/Library/Application Support/Solir/sandbox",
        driver: SandboxDriverKind.OS_NATIVE,
        activeProfileId: "default",
        profiles: [{ id: "default", name: "Default", homePath: "~/.solir/sandbox/home" }],
      },
      sessions: [
        {
          id: "sess-solir-welcome",
          title: "Solir Clef Demo",
          toolId: "claude",
          epoch: 1n,
          lastSeq: 1n,
        },
      ],
    })
  );
}

function handleMockSend(
  reqId: string,
  payload: Uint8Array,
  nextSeq: () => bigint,
  emit: (bytes: Uint8Array) => void
): void {
  const sendReq = fromBinary(SendPromptRequestSchema, payload);
  const runId = `demo-run-${Date.now()}`;
  const blockId = `blk-a-${runId}`;
  const sendResp = toBinary(
    SendPromptResponseSchema,
    create(SendPromptResponseSchema, { runId, userEventSeq: nextSeq() })
  );
  emit(
    encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, { reqId, ok: true, payload: sendResp })
  );

  const pushDelta = (op: SyncDeltaOp, body: Uint8Array) => {
    emit(
      encodeProtoFrame(FRAME_KIND.SYNC_DELTA, SyncDeltaSchema, {
        topic: SyncTopic.SESSIONS,
        epoch: 1n,
        seq: nextSeq(),
        op,
        sessionId: sendReq.sessionId,
        payload: body,
        timestampUnixMs: BigInt(Date.now()),
      })
    );
  };
  pushDelta(
    SyncDeltaOp.ITEM_STARTED,
    toBinary(
      StreamBlockSchema,
      create(StreamBlockSchema, {
        id: blockId,
        sessionId: sendReq.sessionId,
        role: PbStreamBlockRole.ASSISTANT,
        kind: PbStreamBlockKind.TEXT,
        toolId: sendReq.toolId,
        streaming: true,
      })
    )
  );
  pushDelta(
    SyncDeltaOp.ITEM_DELTA,
    toBinary(
      ItemDeltaSchema,
      create(ItemDeltaSchema, {
        sessionId: sendReq.sessionId,
        blockId,
        delta: `Clef dev preview received: "${sendReq.prompt}"`,
      })
    )
  );
  pushDelta(
    SyncDeltaOp.TURN_COMPLETED,
    toBinary(TurnEventSchema, create(TurnEventSchema, { sessionId: sendReq.sessionId, runId }))
  );
}

export function createMockClefLink(): LinkModule | null {
  const listeners = new Set<(frame: ArrayBuffer) => void>();
  let seq = 1n;
  const nextSeq = () => {
    seq += 1n;
    return seq;
  };
  const emit = (bytes: Uint8Array) => {
    const ab = toArrayBuffer(bytes);
    for (const cb of listeners) cb(ab);
  };

  return {
    async send(frame: ArrayBuffer) {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        if (req.op === ClefOp.SESSION_BOOTSTRAP) {
          emit(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: buildMockBootstrapBytes(),
            })
          );
        } else if (req.op === ClefOp.SESSION_SEND) {
          handleMockSend(req.reqId, req.payload, nextSeq, emit);
        } else {
          emit(
            encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
              reqId: req.reqId,
              ok: true,
              payload: new Uint8Array(0),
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
}
