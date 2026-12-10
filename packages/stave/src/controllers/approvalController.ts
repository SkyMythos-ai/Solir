import type { ApprovalGrantScope } from "@solir/native-spec";
import { mintServerApprovedStamp } from "../state/store";
import type { ParsedIntentRegistry } from "../intents";
import { showErrorToast, type ControllerContext } from "./types";

type ApprovalHandlers = Pick<ParsedIntentRegistry, "approval.openModal" | "approval.resolve">;

const APPROVAL_RESULT_TOAST: Record<"approved" | "rejected", string> = {
  approved: "Action authorized and verified",
  rejected: "Action rejected and logged",
};

const GRANT_SCOPE_TO_STATUS: Readonly<Record<ApprovalGrantScope, "approved" | "rejected">> = {
  once: "approved",
  project: "approved",
  deny: "rejected",
};

function updateApprovalRecord(
  ctx: ControllerContext,
  approvalId: string,
  patch: Partial<ReturnType<ControllerContext["store"]["getState"]>["approvalsById"][string]>,
  clearModal = false
): void {
  const latest = ctx.store.getState();
  const current = latest.approvalsById[approvalId];
  if (!current) return;
  const nextApprovals = {
    ...latest.approvalsById,
    [approvalId]: { ...current, ...patch },
  };
  if (clearModal) {
    ctx.store.setState({ activeApprovalModalId: null, approvalsById: nextApprovals });
    return;
  }
  ctx.store.setState({ approvalsById: nextApprovals });
}

export function createApprovalHandlers(ctx: ControllerContext): ApprovalHandlers {
  return {
    "approval.openModal": (intent) => {
      ctx.store.setState({ activeApprovalModalId: intent.approvalId });
    },

    "approval.resolve": async (intent) => {
      const target = ctx.store.getState().approvalsById[intent.approvalId];
      if (!target || target.status !== "pending") return;

      // INV-09: NEVER optimistically mark approved; only mark submitting until native trust + solird verify.
      updateApprovalRecord(ctx, intent.approvalId, { submitting: true });

      try {
        const decision = await ctx.native.trust.authorize({
          approvalId: intent.approvalId,
          challengeHash: target.taskId,
          nonce: intent.idempotencyKey,
          riskLevel: target.riskLevel,
          textKeyIndex: 0,
          textArgs: [target.action],
          targetResource: target.action,
          impactScope: target.impactScope,
          allowRememberForProject: false,
          expiresAtUnix: Math.floor(Date.now() / 1000) + 180,
        });
        const stamp = mintServerApprovedStamp(decision.signatureHex);
        const nextStatus = GRANT_SCOPE_TO_STATUS[decision.grantScope];
        updateApprovalRecord(
          ctx,
          intent.approvalId,
          {
            status: nextStatus,
            grantScope: decision.grantScope,
            submitting: false,
            serverSignature: stamp,
          },
          true
        );
        ctx.showToast(APPROVAL_RESULT_TOAST[nextStatus]);
      } catch (err) {
        updateApprovalRecord(ctx, intent.approvalId, { submitting: false });
        showErrorToast(ctx, err, "Approval confirmation failed");
      }
    },
  };
}
