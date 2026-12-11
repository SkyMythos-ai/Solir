import { describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import type { Capabilities, LinkModule, NativeModules } from "@solir/native-spec";
import {
  ClefOp,
  FRAME_KIND,
  RpcRequestSchema,
  RpcResponseSchema,
  UploadAttachmentResponseSchema,
  create,
  decodeBinaryFramesChunked,
  decodeProtoFrame,
  encodeProtoFrame,
  toArrayBuffer,
  toBinary,
} from "@solir/protocol";
import { createObjectGraph } from "@solir/stave";
import { StaveProvider } from "../primitives/StaveContext";
import { ComposerDock } from "../components/ComposerDock";
import { extractClipboardFiles, resolvePastedFilename } from "../components/composerPaste";

function emitUploadResponse(
  listeners: ReadonlySet<(buf: ArrayBuffer) => void>,
  reqId: string
): void {
  const payload = toBinary(
    UploadAttachmentResponseSchema,
    create(UploadAttachmentResponseSchema, { path: "/tmp/solir/uploads/pasted.png" })
  );
  const ab = toArrayBuffer(
    encodeProtoFrame(FRAME_KIND.RPC_RES, RpcResponseSchema, {
      reqId,
      ok: true,
      payload,
    })
  );
  for (const cb of listeners) cb(ab);
}

function makeUploadGraph() {
  const listeners = new Set<(buf: ArrayBuffer) => void>();
  const uploadedOps: number[] = [];

  const link: LinkModule = {
    async send(frame: ArrayBuffer) {
      const { frames } = decodeBinaryFramesChunked(new Uint8Array(frame));
      for (const f of frames) {
        if (f.kind !== FRAME_KIND.RPC_REQ) continue;
        const req = decodeProtoFrame(RpcRequestSchema, f);
        uploadedOps.push(req.op);
        if (req.op === ClefOp.SESSION_UPLOAD_ATTACHMENT) {
          emitUploadResponse(listeners, req.reqId);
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

  return { graph: createObjectGraph({ native, capabilities }), uploadedOps };
}

describe("Composer clipboard image paste", () => {
  it("resolves pasted clipboard filenames cleanly", () => {
    const genericPng = new File(["abc"], "image.png", { type: "image/png" });
    expect(resolvePastedFilename(genericPng, 0, 1700000)).toBe("pasted-image-1700000-1.png");

    const unnamedJpg = new File(["abc"], "", { type: "image/jpeg" });
    expect(resolvePastedFilename(unnamedJpg, 1, 1700000)).toBe("pasted-image-1700000-2.jpg");

    const namedFile = new File(["abc"], "architecture-diagram.png", { type: "image/png" });
    expect(resolvePastedFilename(namedFile, 0, 1700000)).toBe("architecture-diagram.png");
  });

  it("extracts clipboard files and uploads pasted image in ComposerDock", async () => {
    const pngFile = new File([new Uint8Array([137, 80, 78, 71])], "image.png", {
      type: "image/png",
    });
    const clipboardData = {
      items: [{ kind: "file", getAsFile: () => pngFile }],
      files: [pngFile],
    } as unknown as DataTransfer;

    expect(extractClipboardFiles(clipboardData)).toHaveLength(1);
    expect(extractClipboardFiles(null)).toEqual([]);

    const { graph, uploadedOps } = makeUploadGraph();
    const { container } = render(
      <StaveProvider graph={graph}>
        <ComposerDock />
      </StaveProvider>
    );
    const textarea = container.querySelector("textarea");
    expect(textarea).not.toBeNull();

    if (!textarea) return;
    // fireEvent.paste returns false when React's onPaste calls event.preventDefault()
    const imagePasteNotPrevented = fireEvent.paste(textarea, { clipboardData });
    expect(imagePasteNotPrevented).toBe(false);

    await waitFor(() => {
      expect(uploadedOps).toContain(ClefOp.SESSION_UPLOAD_ATTACHMENT);
      expect(graph.getState().composerAttachments).toEqual(["/tmp/solir/uploads/pasted.png"]);
    });

    // Plain text paste leaves default handling intact (returns true = not prevented)
    const textOnly = { items: [], files: [] } as unknown as DataTransfer;
    const textPasteNotPrevented = fireEvent.paste(textarea, { clipboardData: textOnly });
    expect(textPasteNotPrevented).toBe(true);

    cleanup();
    graph.dispose();
  });
});
