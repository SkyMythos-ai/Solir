import {
  ClefOp,
  DeleteMaasProviderRequestSchema,
  MaasStateSchema,
  SetMaasCliRoutingRequestSchema,
  SetMaasProviderEnabledRequestSchema,
  SyncMaasProviderRequestSchema,
  UpdateMaasAssignmentsRequestSchema,
  UpsertMaasProviderRequestSchema,
  type DescMessage,
  type MessageInitShape,
  type PbMaasState,
} from "@solir/protocol";
import { mapMaasState } from "../clef/catalogMappers";
import type { ParsedIntentRegistry } from "../intents";
import { showErrorToast, type ControllerContext } from "./types";

type MaasHandlers = Pick<
  ParsedIntentRegistry,
  | "maas.upsertProvider"
  | "maas.syncProvider"
  | "maas.updateAssignments"
  | "maas.setProviderEnabled"
  | "maas.deleteProvider"
  | "maas.setCliRouting"
>;

function applyUpdatedMaasState(ctx: ControllerContext, pb: PbMaasState): void {
  const maas = mapMaasState(pb);
  ctx.store.setState((s) => {
    const nextClis = s.clis.map((cli) => {
      const route = maas.cliRouting[cli.id];
      if (!route || route.mode !== "maas") {
        return { ...cli, mode: "native", providerId: undefined, providerName: undefined };
      }
      const prov = maas.providers.find((p) => p.id === route.providerId && p.enabled);
      if (!prov) {
        return { ...cli, mode: "native", providerId: undefined, providerName: undefined };
      }
      const assigned = prov.cliAssignments[cli.id] ?? cli.models;
      return {
        ...cli,
        mode: "maas",
        providerId: prov.id,
        providerName: prov.name,
        models: assigned,
        defaultModel: route.defaultModel || assigned[0] || cli.defaultModel,
      };
    });
    return { maas, clis: nextClis };
  });
}

async function runMaasRpc<Req extends DescMessage>(
  ctx: ControllerContext,
  call: {
    readonly busyKey: string;
    readonly failLabel: string;
    readonly op: ClefOp;
    readonly reqSchema: Req;
    readonly reqInit: MessageInitShape<Req>;
  }
): Promise<void> {
  ctx.store.setState({ maasBusyAction: call.busyKey });
  try {
    const nextState = await ctx.clef.call({
      op: call.op,
      reqSchema: call.reqSchema,
      reqInit: call.reqInit,
      resSchema: MaasStateSchema,
    });
    applyUpdatedMaasState(ctx, nextState);
  } catch (err) {
    showErrorToast(ctx, err, call.failLabel);
  } finally {
    ctx.store.setState({ maasBusyAction: null });
  }
}

function toPbAssignments(src: Readonly<Record<string, readonly string[]>>) {
  const out: Record<string, { levels: string[] }> = {};
  for (const [k, v] of Object.entries(src)) {
    out[k] = { levels: [...v] };
  }
  return out;
}

export function createMaasHandlers(ctx: ControllerContext): MaasHandlers {
  return {
    "maas.upsertProvider": (intent) =>
      runMaasRpc(ctx, {
        busyKey: "upsert",
        failLabel: "Failed to save MaaS provider",
        op: ClefOp.MAAS_UPSERT_PROVIDER,
        reqSchema: UpsertMaasProviderRequestSchema,
        reqInit: {
          id: intent.id ?? "",
          name: intent.name,
          baseUrl: intent.baseUrl,
          apiKey: intent.apiKey ?? "",
          connectorType: intent.connectorType ?? "generic",
          gatewayKind: intent.gatewayKind ?? "auto",
          enabled: intent.enabled ?? true,
          autoSync: intent.autoSync ?? true,
        },
      }),
    "maas.syncProvider": (intent) =>
      runMaasRpc(ctx, {
        busyKey: `sync:${intent.providerId}`,
        failLabel: "Failed to sync MaaS models",
        op: ClefOp.MAAS_SYNC_PROVIDER,
        reqSchema: SyncMaasProviderRequestSchema,
        reqInit: {
          providerId: intent.providerId,
          resetAssignments: intent.resetAssignments ?? false,
        },
      }),
    "maas.updateAssignments": (intent) =>
      runMaasRpc(ctx, {
        busyKey: `assign:${intent.providerId}`,
        failLabel: "Failed to update MaaS assignments",
        op: ClefOp.MAAS_UPDATE_ASSIGNMENTS,
        reqSchema: UpdateMaasAssignmentsRequestSchema,
        reqInit: {
          providerId: intent.providerId,
          cliAssignments: toPbAssignments(intent.cliAssignments),
          modelProtocols: { ...intent.modelProtocols },
        },
      }),
    "maas.setProviderEnabled": (intent) =>
      runMaasRpc(ctx, {
        busyKey: `toggle:${intent.providerId}`,
        failLabel: "Failed to toggle MaaS provider",
        op: ClefOp.MAAS_SET_PROVIDER_ENABLED,
        reqSchema: SetMaasProviderEnabledRequestSchema,
        reqInit: { providerId: intent.providerId, enabled: intent.enabled },
      }),
    "maas.deleteProvider": (intent) =>
      runMaasRpc(ctx, {
        busyKey: `delete:${intent.providerId}`,
        failLabel: "Failed to delete MaaS provider",
        op: ClefOp.MAAS_DELETE_PROVIDER,
        reqSchema: DeleteMaasProviderRequestSchema,
        reqInit: { providerId: intent.providerId },
      }),
    "maas.setCliRouting": (intent) =>
      runMaasRpc(ctx, {
        busyKey: `route:${intent.cli}`,
        failLabel: "Failed to update CLI routing",
        op: ClefOp.MAAS_SET_CLI_ROUTING,
        reqSchema: SetMaasCliRoutingRequestSchema,
        reqInit: {
          cli: intent.cli,
          mode: intent.mode,
          providerId: intent.providerId ?? "",
          defaultModel: intent.defaultModel ?? "",
        },
      }),
  };
}
