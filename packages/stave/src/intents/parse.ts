// L0 Boundary Intent Parser — parses, trims, defaults, and brands untrusted AppIntent inputs ONCE
// at the dispatcher boundary so L2/L3 controllers never repeat .trim(), empty checks, or fallbacks.
import {
  parseNonBlank,
  parseNonEmptyTrimmed,
  parseOptionalNonEmptyTrimmed,
  type NonBlankString,
  type NonEmptyTrimmedString,
} from "./parsePrimitives";
import type { AppIntent, IntentByKind } from "./types";

export {
  parseNonBlank,
  parseNonEmptyTrimmed,
  parseOptionalNonEmptyTrimmed,
  parsePrimaryTab,
  parseSettingsSection,
  parseWorkbenchTab,
  type NonBlankString,
  type NonEmptyTrimmedString,
} from "./parsePrimitives";

const DEFAULT_SESSION_TITLE = "New Solir Session" as NonEmptyTrimmedString;
const DEFAULT_SANDBOX_PROFILE = "default" as NonEmptyTrimmedString;

type ParsedIntentOverrides = {
  readonly "session.create": {
    readonly kind: "session.create";
    readonly title: NonEmptyTrimmedString;
    readonly cli?: NonEmptyTrimmedString;
    readonly projectId?: NonEmptyTrimmedString;
  };
  readonly "session.fork": {
    readonly kind: "session.fork";
    readonly sessionId: NonEmptyTrimmedString;
    readonly newWorktree: boolean;
  };
  readonly "session.setArchived": {
    readonly kind: "session.setArchived";
    readonly sessionId: NonEmptyTrimmedString;
    readonly archived: boolean;
  };
  readonly "chat.send": {
    readonly kind: "chat.send";
    readonly sessionId: NonEmptyTrimmedString;
    readonly prompt: NonEmptyTrimmedString;
    readonly cli: NonEmptyTrimmedString;
    readonly model?: NonEmptyTrimmedString;
    readonly effort?: NonEmptyTrimmedString;
    readonly attachments?: readonly string[];
    readonly mountedSkills?: readonly string[];
    readonly mountedMcps?: readonly string[];
    readonly idempotencyKey: NonEmptyTrimmedString;
  };
  readonly "sidechat.send": {
    readonly kind: "sidechat.send";
    readonly prompt: NonEmptyTrimmedString;
    readonly idempotencyKey: NonEmptyTrimmedString;
  };
  readonly "project.create": {
    readonly kind: "project.create";
    readonly name: NonEmptyTrimmedString;
    readonly dir: NonEmptyTrimmedString;
    readonly dirs?: readonly string[];
    readonly coordinatorCli: NonEmptyTrimmedString;
  };
  readonly "project.setArchived": {
    readonly kind: "project.setArchived";
    readonly projectId: NonEmptyTrimmedString;
    readonly archived: boolean;
  };
  readonly "project.delete": {
    readonly kind: "project.delete";
    readonly projectId: NonEmptyTrimmedString;
  };
  readonly "sandbox.importAuth": {
    readonly kind: "sandbox.importAuth";
    readonly toolId: NonEmptyTrimmedString;
    readonly profileId: NonEmptyTrimmedString;
  };
  readonly "tools.scan": {
    readonly kind: "tools.scan";
    readonly includeAuthCheck: boolean;
  };
  readonly "secrets.set": {
    readonly kind: "secrets.set";
    readonly key: NonEmptyTrimmedString;
    readonly value: NonBlankString;
  };
  readonly "secrets.delete": {
    readonly kind: "secrets.delete";
    readonly key: NonEmptyTrimmedString;
  };
};

export type ParsedIntentByKind<K extends AppIntent["kind"]> = K extends keyof ParsedIntentOverrides
  ? ParsedIntentOverrides[K]
  : IntentByKind<K>;

export type ParsedAppIntent = {
  [K in AppIntent["kind"]]: ParsedIntentByKind<K>;
}[AppIntent["kind"]];

export type ParsedIntentRegistry = {
  readonly [K in AppIntent["kind"]]: (intent: ParsedIntentByKind<K>) => Promise<void> | void;
};

export type ParsedIntentResult =
  | { readonly ok: true; readonly intent: ParsedAppIntent }
  | { readonly ok: false; readonly toast?: string };

function parseSessionCreate(intent: IntentByKind<"session.create">): ParsedIntentResult {
  const title = parseOptionalNonEmptyTrimmed(intent.title) ?? DEFAULT_SESSION_TITLE;
  return {
    ok: true,
    intent: {
      kind: "session.create",
      title,
      cli: parseOptionalNonEmptyTrimmed(intent.cli),
      projectId: parseOptionalNonEmptyTrimmed(intent.projectId),
    },
  };
}

function parseSessionFork(intent: IntentByKind<"session.fork">): ParsedIntentResult {
  const sessionId = parseNonEmptyTrimmed(intent.sessionId);
  if (!sessionId) return { ok: false };
  return {
    ok: true,
    intent: {
      kind: "session.fork",
      sessionId,
      newWorktree: intent.newWorktree ?? false,
    },
  };
}

function parseSessionSetArchived(intent: IntentByKind<"session.setArchived">): ParsedIntentResult {
  const sessionId = parseNonEmptyTrimmed(intent.sessionId);
  if (!sessionId) return { ok: false };
  return {
    ok: true,
    intent: {
      kind: "session.setArchived",
      sessionId,
      archived: Boolean(intent.archived),
    },
  };
}

function parseChatSend(intent: IntentByKind<"chat.send">): ParsedIntentResult {
  const sessionId = parseNonEmptyTrimmed(intent.sessionId);
  const prompt = parseNonEmptyTrimmed(intent.prompt);
  const cli = parseNonEmptyTrimmed(intent.cli);
  const idempotencyKey = parseNonEmptyTrimmed(intent.idempotencyKey);
  if (!sessionId || !prompt || !cli || !idempotencyKey) return { ok: false };
  return {
    ok: true,
    intent: {
      kind: "chat.send",
      sessionId,
      prompt,
      cli,
      model: parseOptionalNonEmptyTrimmed(intent.model),
      effort: parseOptionalNonEmptyTrimmed(intent.effort),
      attachments: intent.attachments,
      mountedSkills: intent.mountedSkills,
      mountedMcps: intent.mountedMcps,
      idempotencyKey,
    },
  };
}

function parseSideChatSend(intent: IntentByKind<"sidechat.send">): ParsedIntentResult {
  const prompt = parseNonEmptyTrimmed(intent.prompt);
  const idempotencyKey = parseNonEmptyTrimmed(intent.idempotencyKey);
  if (!prompt || !idempotencyKey) return { ok: false };
  return {
    ok: true,
    intent: { kind: "sidechat.send", prompt, idempotencyKey },
  };
}

function parseProjectCreate(intent: IntentByKind<"project.create">): ParsedIntentResult {
  const name = parseNonEmptyTrimmed(intent.name);
  const dir = parseNonEmptyTrimmed(intent.dir);
  const coordinatorCli = parseNonEmptyTrimmed(intent.coordinatorCli);
  if (!name || !dir || !coordinatorCli) return { ok: false };
  return {
    ok: true,
    intent: { kind: "project.create", name, dir, dirs: intent.dirs, coordinatorCli },
  };
}

function parseProjectSetArchived(intent: IntentByKind<"project.setArchived">): ParsedIntentResult {
  const projectId = parseNonEmptyTrimmed(intent.projectId);
  if (!projectId) return { ok: false };
  return {
    ok: true,
    intent: {
      kind: "project.setArchived",
      projectId,
      archived: Boolean(intent.archived),
    },
  };
}

function parseProjectDelete(intent: IntentByKind<"project.delete">): ParsedIntentResult {
  const projectId = parseNonEmptyTrimmed(intent.projectId);
  if (!projectId) return { ok: false };
  return {
    ok: true,
    intent: { kind: "project.delete", projectId },
  };
}

function parseSandboxImportAuth(intent: IntentByKind<"sandbox.importAuth">): ParsedIntentResult {
  const toolId = parseNonEmptyTrimmed(intent.toolId);
  if (!toolId) return { ok: false };
  const profileId = parseOptionalNonEmptyTrimmed(intent.profileId) ?? DEFAULT_SANDBOX_PROFILE;
  return {
    ok: true,
    intent: { kind: "sandbox.importAuth", toolId, profileId },
  };
}

function parseToolsScan(intent: IntentByKind<"tools.scan">): ParsedIntentResult {
  return {
    ok: true,
    intent: {
      kind: "tools.scan",
      includeAuthCheck: intent.includeAuthCheck ?? false,
    },
  };
}

function parseSecretsSet(intent: IntentByKind<"secrets.set">): ParsedIntentResult {
  const key = parseNonEmptyTrimmed(intent.key);
  const value = parseNonBlank(intent.value);
  if (!key || !value) {
    return { ok: false, toast: "Secret key and value are required" };
  }
  return { ok: true, intent: { kind: "secrets.set", key, value } };
}

function parseSecretsDelete(intent: IntentByKind<"secrets.delete">): ParsedIntentResult {
  const key = parseNonEmptyTrimmed(intent.key);
  if (!key) return { ok: false };
  return { ok: true, intent: { kind: "secrets.delete", key } };
}

const INTENT_PARSERS: Readonly<
  Partial<{
    [K in AppIntent["kind"]]: (intent: IntentByKind<K>) => ParsedIntentResult;
  }>
> = {
  "session.create": parseSessionCreate,
  "session.fork": parseSessionFork,
  "session.setArchived": parseSessionSetArchived,
  "chat.send": parseChatSend,
  "sidechat.send": parseSideChatSend,
  "project.create": parseProjectCreate,
  "project.setArchived": parseProjectSetArchived,
  "project.delete": parseProjectDelete,
  "sandbox.importAuth": parseSandboxImportAuth,
  "tools.scan": parseToolsScan,
  "secrets.set": parseSecretsSet,
  "secrets.delete": parseSecretsDelete,
};

export function parseIntentAtBoundary(intent: AppIntent): ParsedIntentResult {
  const parser = INTENT_PARSERS[intent.kind] as ((i: AppIntent) => ParsedIntentResult) | undefined;
  if (parser) {
    return parser(intent);
  }
  return { ok: true, intent: intent as ParsedAppIntent };
}
