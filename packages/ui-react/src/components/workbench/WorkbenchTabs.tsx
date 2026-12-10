// Individual Workbench Tab Panels (Diff, Files, Approvals, P2P) — kept cohesive & low-complexity
import { useTranslation } from "react-i18next";
import { CheckCircle2, FileCode2, Folder, ShieldCheck } from "lucide-react";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Badge, type BadgeProps } from "../ui/badge";
import { Button } from "../ui/button";
import { ScrollArea } from "../ui/primitives";

const STATUS_VARIANTS: Record<string, BadgeProps["variant"]> = {
  approved: "ok",
  rejected: "destructive",
  pending: "warn",
};

function resolveApprovalBadgeVariant(status: string): BadgeProps["variant"] {
  return STATUS_VARIANTS[status] ?? "warn";
}

function resolveApprovalBadgeLabel(
  status: string,
  t: (k: "approval.approved" | "approval.rejected" | "sidebar.pendingCount") => string
): string {
  if (status === "approved") return t("approval.approved");
  if (status === "rejected") return t("approval.rejected");
  return t("sidebar.pendingCount");
}

export function WorkbenchDiffTab() {
  const diffs = useSlice((s) => s.diffs);
  return (
    <ScrollArea className="h-full pr-1">
      <div className="space-y-2.5 pb-4">
        {diffs.map((d) => (
          <div key={d.path} className="overflow-hidden rounded-xl border border-border bg-card">
            <div className="flex items-center justify-between gap-2 border-b border-border bg-secondary/50 px-3 py-1.5 text-xs">
              <span className="min-w-0 truncate font-mono text-foreground">{d.path}</span>
              <span className="shrink-0 font-mono text-[11px]">
                <span className="text-[var(--ok)]">+{d.added}</span>{" "}
                <span className="text-destructive">-{d.deleted}</span>
              </span>
            </div>
            <pre className="overflow-x-auto p-2.5 font-mono text-[11px] leading-relaxed text-muted-foreground">
              {d.patch}
            </pre>
          </div>
        ))}
      </div>
    </ScrollArea>
  );
}

export function WorkbenchFilesTab() {
  const files = useSlice((s) => s.files);
  return (
    <ScrollArea className="h-full pr-1">
      <div className="space-y-1 pb-4">
        {files.map((f) => (
          <div
            key={f.path}
            className="flex items-center justify-between gap-2 rounded-lg border border-transparent px-2.5 py-1.5 text-xs hover:border-border hover:bg-secondary/60"
          >
            <span className="inline-flex min-w-0 items-center gap-2">
              {f.kind === "directory" ? (
                <Folder className="size-3.5 shrink-0 text-primary" />
              ) : (
                <FileCode2 className="size-3.5 shrink-0 text-muted-foreground" />
              )}
              <span className="truncate font-mono text-foreground">{f.path}</span>
            </span>
            <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
              {f.kind === "file" ? `${(f.size / 1024).toFixed(1)} KB` : "dir"}
            </span>
          </div>
        ))}
      </div>
    </ScrollArea>
  );
}

export function WorkbenchApprovalsTab() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const approvalsById = useSlice((s) => s.approvalsById);
  const approvals = Object.values(approvalsById);

  return (
    <ScrollArea className="h-full pr-1">
      <div className="space-y-2.5 pb-4">
        {approvals.map((ap) => (
          <div key={ap.id} className="space-y-2 rounded-xl border border-border bg-card p-3">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="text-xs font-semibold text-foreground">{ap.title}</div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
                  {ap.action}
                </div>
              </div>
              <Badge variant={resolveApprovalBadgeVariant(ap.status)}>
                {resolveApprovalBadgeLabel(ap.status, t)}
              </Badge>
            </div>
            <p className="text-[11.5px] text-muted-foreground">
              {t("approval.impact")}: {ap.impactScope} · {t("approval.channel")}: {ap.channel}
            </p>
            {ap.status === "pending" ? (
              <Button
                size="sm"
                className="w-full"
                onClick={() => void dispatch({ kind: "approval.openModal", approvalId: ap.id })}
              >
                {tNat("native:approval.reviewButton")}
              </Button>
            ) : (
              <div className="flex items-center gap-1.5 text-[11px] text-[var(--ok)]">
                <CheckCircle2 className="size-3.5" />
                <span className="font-mono">
                  {ap.serverSignature ? `${ap.serverSignature.slice(0, 14)}` : ap.status}
                </span>
              </div>
            )}
          </div>
        ))}
      </div>
    </ScrollArea>
  );
}

export function WorkbenchP2PTab() {
  const p2p = useSlice((s) => s.p2p);
  const { t } = useI18n();
  return (
    <div className="space-y-3 rounded-xl border border-border bg-card p-3.5 text-xs">
      <div className="flex items-center justify-between">
        <span className="font-sans text-sm font-semibold">{t("workbench.p2pTitle")}</span>
        <Badge variant="ok">{t("workbench.p2pVerified")}</Badge>
      </div>
      <div className="space-y-1.5 text-muted-foreground">
        <div className="flex justify-between gap-2">
          <span>{t("workbench.discovery")}</span>
          <span className="font-mono text-foreground">{p2p.mode}</span>
        </div>
        <div className="flex justify-between gap-2">
          <span>{t("workbench.e2e")}</span>
          <span className="font-mono text-foreground">{p2p.pqcHandshake}</span>
        </div>
        <div className="flex justify-between gap-2">
          <span>{t("workbench.offlineUpdater")}</span>
          <span className="font-mono text-foreground">{p2p.pqcUpdater}</span>
        </div>
        <div className="flex justify-between gap-2">
          <span>{t("p2p.centralizedCloud")}</span>
          <span className="font-mono text-[var(--ok)]">{t("workbench.zeroDep")}</span>
        </div>
      </div>
      <div className="flex items-start gap-2 rounded-lg border border-border bg-secondary/60 p-2.5 text-[11px] leading-relaxed text-muted-foreground">
        <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-[var(--ok)]" />
        <span>{t("workbench.p2pNote")}</span>
      </div>
    </div>
  );
}
