import { describe, expect, it } from "vitest";
import {
  parseApprovalDecision,
  parseBooleanField,
  parseCachedHostI18nMeta,
  parseComputerUseHostStatus,
  parseMacOSBridgePacket,
  parseOptionalStringField,
  parseRegisteredComponentIds,
} from "./bridgeParsers";

describe("Canvas Bootstrap L0 Host Bridge Parsers", () => {
  it("rejects malformed macOS bridge packets and decodes valid link/native envelopes", () => {
    expect(parseMacOSBridgePacket(null)).toBeNull();
    expect(parseMacOSBridgePacket("raw")).toBeNull();
    expect(parseMacOSBridgePacket({ channel: "unknown" })).toBeNull();
    expect(parseMacOSBridgePacket({ channel: "link", frameBase64: 123 })).toBeNull();
    expect(parseMacOSBridgePacket({ channel: "native", id: "" })).toBeNull();

    expect(parseMacOSBridgePacket({ channel: "link", frameBase64: "AQID" })).toEqual({
      channel: "link",
      frameBase64: "AQID",
    });
    expect(parseMacOSBridgePacket({ channel: "native", id: "mac-1", error: "denied" })).toEqual({
      channel: "native",
      id: "mac-1",
      error: "denied",
    });
    expect(
      parseMacOSBridgePacket({ channel: "native", id: "mac-2", result: { exists: true } })
    ).toEqual({
      channel: "native",
      id: "mac-2",
      error: null,
      result: { exists: true },
    });
  });

  it("enforces fail-closed ApprovalDecision parsing at L0 trust bridge boundary", () => {
    expect(() => parseApprovalDecision(null)).toThrow(/L0 bridge error/);
    expect(() =>
      parseApprovalDecision({
        grantScope: "forever",
        publicKeyHex: "aa",
        signatureHex: "bb",
        actor: "mac",
      })
    ).toThrow(/malformed ApprovalDecision/);
    expect(() =>
      parseApprovalDecision({
        grantScope: "once",
        publicKeyHex: "aa",
        signatureHex: 42,
        actor: "mac",
      })
    ).toThrow(/malformed ApprovalDecision/);
    expect(() =>
      parseApprovalDecision({
        grantScope: "once",
        publicKeyHex: "aa",
        signatureHex: "bb",
        actor: "mac",
        comment: 99,
      })
    ).toThrow(/invalid ApprovalDecision comment/);

    expect(
      parseApprovalDecision({
        grantScope: "project",
        publicKeyHex: "aa",
        signatureHex: "bb",
        actor: "TouchID",
        comment: "approved",
      })
    ).toEqual({
      grantScope: "project",
      publicKeyHex: "aa",
      signatureHex: "bb",
      actor: "TouchID",
      comment: "approved",
    });
  });

  it("parses primitive host fields, component IDs, and i18n host metadata safely", () => {
    expect(parseOptionalStringField(null, "path")).toBeNull();
    expect(parseOptionalStringField({ path: "" }, "path")).toBeNull();
    expect(parseOptionalStringField({ path: "/tmp/ws" }, "path")).toBe("/tmp/ws");

    expect(parseBooleanField(null, "exists")).toBe(false);
    expect(parseBooleanField({ exists: "true" }, "exists")).toBe(false);
    expect(parseBooleanField({ exists: true }, "exists")).toBe(true);

    const ids = parseRegisteredComponentIds(["solir.sidebar", "bogus.widget", 42]);
    expect(Array.from(ids)).toEqual(["solir.sidebar"]);

    expect(parseCachedHostI18nMeta(null)).toBeNull();
    expect(parseCachedHostI18nMeta({ locale: "en-US" })).toBeNull();
    expect(
      parseCachedHostI18nMeta({ locale: "zh-CN", revision: "rev-1", otaEpoch: Number.NaN })
    ).toEqual({
      locale: "zh-CN",
      revision: "rev-1",
      otaEpoch: 1,
      bundledSeq: 1,
    });

    expect(parseComputerUseHostStatus(null)).toEqual({
      available: false,
      running: false,
      accessibilityGranted: false,
      screenRecordingGranted: false,
      requiresPermissions: false,
      attribution: "unavailable",
      binaryPath: "",
      permissionMode: "standard",
    });

    expect(
      parseComputerUseHostStatus({
        available: true,
        running: true,
        accessibilityGranted: true,
        screenRecordingGranted: false,
        requiresPermissions: true,
        attribution: "host",
        binaryPath: "/Applications/Solir.app/Contents/Resources/cua-driver",
        error: "Screen Recording missing",
      })
    ).toEqual({
      available: true,
      running: true,
      accessibilityGranted: true,
      screenRecordingGranted: false,
      requiresPermissions: true,
      attribution: "host",
      binaryPath: "/Applications/Solir.app/Contents/Resources/cua-driver",
      permissionMode: "standard",
      error: "Screen Recording missing",
    });
  });
});
