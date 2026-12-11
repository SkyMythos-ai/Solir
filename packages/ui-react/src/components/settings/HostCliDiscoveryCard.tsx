import { useState } from "react";
import { Check, Copy, Download, RefreshCw, Terminal, UserPlus } from "lucide-react";
import type { SandboxState, ToolEntrySummary } from "@solir/protocol";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { CliBrandIcon } from "../CliBrandIcon";
import { Button } from "../ui/button";
import { Switch } from "../ui/primitives";

const IMPORTABLE_AUTH_TOOLS: ReadonlySet<string> = new Set([
  "claude",
  "codex",
  "agy",
  "gemini",
  "qwen",
]);

function resolveActiveProfileHome(sandbox: SandboxState | null): {
  profileId: string;
  profileHome: string;
} {
  const profileId = sandbox?.activeProfileId || "default";
  const matched = sandbox?.profiles.find((p) => p.id === profileId);
  if (matched?.homePath) {
    return { profileId, profileHome: matched.homePath };
  }
  if (sandbox?.rootPath) {
    return {
      profileId,
      profileHome: `${sandbox.rootPath}/profiles/${profileId}/home`,
    };
  }
  return { profileId, profileHome: "" };
}

function buildIsolatedLoginCommand(profileHome: string, loginHint: string): string {
  if (!profileHome) {
    return loginHint;
  }
  return `HOME="${profileHome}" ${loginHint}`;
}

function SandboxOtherAccountBox({
  loginHint,
  profileHome,
}: {
  readonly loginHint: string;
  readonly profileHome: string;
}) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const cmd = buildIsolatedLoginCommand(profileHome, loginHint);

  const handleCopy = async () => {
    await navigator.clipboard?.writeText(cmd);
    setCopied(true);
  };

  return (
    <div className="mt-2 space-y-1.5 rounded-md border border-border/70 bg-background/70 p-2">
      <p className="text-[11px] text-muted-foreground">{t("settings.hostCliOtherAccountHint")}</p>
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap rounded border border-border/60 bg-secondary/50 px-2 py-1 font-mono text-[11px] text-foreground">
          {cmd}
        </code>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-7 shrink-0 px-2 text-[11px]"
          onClick={() => void handleCopy()}
        >
          {copied ? <Check className="mr-1 size-3" /> : <Copy className="mr-1 size-3" />}
          {copied ? t("settings.hostCliCopied") : t("settings.hostCliCopyCmd")}
        </Button>
      </div>
    </div>
  );
}

function ToolImportAction({
  toolId,
  profileId,
}: {
  readonly toolId: string;
  readonly profileId: string;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const [importing, setImporting] = useState(false);

  const handleImport = async () => {
    setImporting(true);
    try {
      await dispatch({ kind: "sandbox.importAuth", toolId, profileId });
    } finally {
      setImporting(false);
    }
  };

  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="h-6 px-2 text-[11px]"
      disabled={importing}
      onClick={() => void handleImport()}
    >
      <Download className="mr-1 size-3" />
      {importing ? t("settings.hostCliImporting") : t("settings.hostCliImportButton")}
    </Button>
  );
}

function ToolStatusRowActions({
  tool,
  profileId,
  onToggleOther,
}: {
  readonly tool: ToolEntrySummary;
  readonly profileId: string;
  readonly onToggleOther: () => void;
}) {
  const { t } = useI18n();
  const canImport = tool.installed && IMPORTABLE_AUTH_TOOLS.has(tool.id);
  const canLoginOther = tool.installed && Boolean(tool.loginHint);

  return (
    <div className="flex shrink-0 flex-wrap items-center gap-1.5">
      {tool.authenticated ? (
        <span className="rounded border border-[var(--ok)]/30 bg-[var(--ok)]/10 px-1.5 py-0.5 text-[10px] font-medium text-[var(--ok)]">
          {t("settings.hostCliAuthed")}
        </span>
      ) : null}
      <span
        className={
          tool.installed
            ? "rounded border border-[var(--ok)]/30 bg-[var(--ok)]/10 px-1.5 py-0.5 text-[10px] font-medium text-[var(--ok)]"
            : "rounded border border-border bg-secondary px-1.5 py-0.5 text-[10px] text-muted-foreground"
        }
      >
        {tool.installed ? t("settings.hostCliDetected") : t("settings.hostCliMissing")}
      </span>
      {canImport ? <ToolImportAction toolId={tool.id} profileId={profileId} /> : null}
      {canLoginOther ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-6 px-2 text-[11px]"
          onClick={onToggleOther}
        >
          <UserPlus className="mr-1 size-3" />
          {t("settings.hostCliOtherAccountButton")}
        </Button>
      ) : null}
    </div>
  );
}

function ToolStatusRow({
  tool,
  profileId,
  profileHome,
}: {
  readonly tool: ToolEntrySummary;
  readonly profileId: string;
  readonly profileHome: string;
}) {
  const [showOtherAccount, setShowOtherAccount] = useState(false);

  return (
    <div className="rounded-lg border border-border/70 bg-secondary/40 px-2.5 py-2 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <CliBrandIcon cliId={tool.id} className="size-3.5 shrink-0" />
          <span className="font-medium text-foreground">{tool.name}</span>
          {tool.binaryPath ? (
            <span
              className="hidden truncate font-mono text-[11px] text-muted-foreground sm:inline"
              title={tool.binaryPath}
            >
              {tool.binaryPath}
            </span>
          ) : null}
        </div>
        <ToolStatusRowActions
          tool={tool}
          profileId={profileId}
          onToggleOther={() => setShowOtherAccount((prev) => !prev)}
        />
      </div>
      {showOtherAccount && tool.loginHint ? (
        <SandboxOtherAccountBox loginHint={tool.loginHint} profileHome={profileHome} />
      ) : null}
    </div>
  );
}

export function HostCliDiscoveryCard() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const sandbox = useSlice((s) => s.sandbox);
  const allowPathScan = sandbox?.discovery.allowPathScan ?? false;
  const tools = useSlice((s) => s.tools);
  const { profileId, profileHome } = resolveActiveProfileHome(sandbox);

  return (
    <div className="space-y-3 rounded-xl border border-border bg-card p-4">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-0.5">
          <div className="flex items-center gap-2">
            <Terminal className="size-4 text-primary" />
            <span className="text-xs font-semibold text-foreground">
              {t("settings.hostCliTitle")}
            </span>
          </div>
          <p className="text-xs text-muted-foreground">{t("settings.hostCliDesc")}</p>
        </div>
        <Switch
          aria-label={t("settings.hostCliTitle")}
          checked={allowPathScan}
          onCheckedChange={(checked) =>
            void dispatch({
              kind: "sandbox.setDiscovery",
              allowPathScan: checked,
              allowAuthCheck: checked,
            })
          }
        />
      </div>

      {!allowPathScan ? (
        <p className="rounded-lg border border-border bg-secondary/50 p-2.5 text-xs text-muted-foreground">
          {t("settings.hostCliEnableHint")}
        </p>
      ) : (
        <div className="space-y-2">
          <div className="flex items-center justify-end">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void dispatch({ kind: "tools.scan", includeAuthCheck: true })}
            >
              <RefreshCw className="mr-1.5 size-3.5" />
              {t("settings.hostCliScanButton")}
            </Button>
          </div>
          {tools.length > 0 ? (
            <div className="space-y-1.5">
              {tools.map((tool) => (
                <ToolStatusRow
                  key={tool.id}
                  tool={tool}
                  profileId={profileId}
                  profileHome={profileHome}
                />
              ))}
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
