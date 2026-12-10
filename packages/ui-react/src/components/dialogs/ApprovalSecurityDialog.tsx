// Layer 2 SecuritySurface Approval Modal — backed by @radix-ui/react-alert-dialog (INV-09)
import { ShieldAlert } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { StaveState } from "@solir/stave";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";

function selectActiveApproval(s: StaveState) {
  if (!s.activeApprovalModalId) return undefined;
  return s.approvalsById[s.activeApprovalModalId];
}

export function ApprovalSecurityDialog() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const activeApprovalId = useSlice((s) => s.activeApprovalModalId);
  const approval = useSlice(selectActiveApproval);

  const open = Boolean(activeApprovalId && approval);

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) void dispatch({ kind: "approval.openModal", approvalId: null });
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-destructive">
              <ShieldAlert className="size-5" />
              <AlertDialogTitle>{t("approval.title")}</AlertDialogTitle>
            </div>
            <Badge variant="destructive">{t("approval.badge")}</Badge>
          </div>
          <AlertDialogDescription>{t("approval.desc")}</AlertDialogDescription>
        </AlertDialogHeader>

        {approval ? (
          <div className="space-y-2 rounded-xl border border-border bg-secondary/70 p-3 text-xs">
            <div className="font-semibold text-foreground">{approval.title}</div>
            <div className="rounded-lg border border-border bg-card px-2.5 py-2 font-mono text-[11.5px] text-foreground">
              {approval.action}
            </div>
            <div className="flex flex-wrap justify-between gap-2 text-muted-foreground">
              <span>
                {t("approval.impact")}: {approval.impactScope}
              </span>
              <span>
                {t("approval.channel")}: {approval.channel}
              </span>
            </div>
          </div>
        ) : null}

        <AlertDialogFooter>
          <Button
            variant="outline"
            disabled={approval?.submitting}
            onClick={() => void dispatch({ kind: "approval.openModal", approvalId: null })}
          >
            {tNat("native:approval.deferButton")}
          </Button>
          {approval ? (
            <>
              <Button
                variant="destructive"
                disabled={approval.submitting}
                onClick={() =>
                  void dispatch({
                    kind: "approval.resolve",
                    approvalId: approval.id,
                    decision: "rejected",
                    actor: "local-owner",
                    comment: "Rejected in SecuritySurface",
                    idempotencyKey: `rej-${approval.id}-${Date.now()}`,
                  })
                }
              >
                {t("approval.reject")}
              </Button>
              <Button
                disabled={approval.submitting}
                onClick={() =>
                  void dispatch({
                    kind: "approval.resolve",
                    approvalId: approval.id,
                    decision: "approved",
                    actor: "local-owner",
                    idempotencyKey: `app-${approval.id}-${Date.now()}`,
                  })
                }
              >
                {approval.submitting
                  ? tNat("native:approval.awaitingSignature")
                  : t("approval.approve")}
              </Button>
            </>
          ) : null}
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
