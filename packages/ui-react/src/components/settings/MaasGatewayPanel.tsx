import { useState } from "react";
import { Pencil, RefreshCw, RotateCcw, Trash2 } from "lucide-react";
import type { MaasProviderSummary } from "@solir/protocol";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";
import { Switch } from "../ui/primitives";
import { ConnectorBadgeIcon } from "./MaasConnectorPresets";
import { MaasGatewayForm } from "./MaasGatewayForm";

function ProviderCardActions(props: {
  readonly providerId: string;
  readonly enabled: boolean;
  readonly onEdit: () => void;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const busyAction = useSlice((s) => s.maasBusyAction);
  const { providerId, enabled, onEdit } = props;

  const isSyncing = busyAction === `sync:${providerId}`;
  const isResetting = busyAction === `reset:${providerId}`;
  const isBusy = busyAction !== null;

  return (
    <div className="flex shrink-0 flex-wrap items-center gap-1.5">
      <label className="mr-1 flex cursor-pointer items-center gap-1.5 text-[11px] text-muted-foreground">
        <Switch
          aria-label={t("maas.enableLabel")}
          checked={enabled}
          disabled={isBusy}
          onCheckedChange={(checked) =>
            void dispatch({
              kind: "maas.setProviderEnabled",
              providerId,
              enabled: checked,
            })
          }
        />
        <span className={enabled ? "font-medium text-foreground" : undefined}>
          {enabled ? t("maas.enabledBadge") : t("maas.disabledBadge")}
        </span>
      </label>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7 px-2 text-[11px]"
        disabled={isBusy}
        onClick={() => void dispatch({ kind: "maas.syncProvider", providerId })}
      >
        <RefreshCw className={isSyncing ? "mr-1 size-3 animate-spin" : "mr-1 size-3"} />
        {isSyncing ? t("maas.loadingSync") : t("maas.syncBtn")}
      </Button>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7 px-2 text-[11px]"
        disabled={isBusy}
        onClick={() =>
          void dispatch({ kind: "maas.syncProvider", providerId, resetAssignments: true })
        }
      >
        <RotateCcw className={isResetting ? "mr-1 size-3 animate-spin" : "mr-1 size-3"} />
        {t("maas.resetAutoBtn")}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 px-2 text-[11px]"
        aria-label={t("maas.editBtn")}
        disabled={isBusy}
        onClick={onEdit}
      >
        <Pencil className="size-3" />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 px-2 text-destructive hover:text-destructive"
        aria-label={t("maas.deleteBtn")}
        disabled={isBusy}
        onClick={() => void dispatch({ kind: "maas.deleteProvider", providerId })}
      >
        <Trash2 className="size-3.5" />
      </Button>
    </div>
  );
}

function ProviderCard(props: {
  readonly provider: MaasProviderSummary;
  readonly selected: boolean;
  readonly onSelect: () => void;
  readonly onEdit: () => void;
}) {
  const { t } = useI18n();
  const { provider, selected, onSelect, onEdit } = props;

  return (
    <div
      className={
        selected
          ? "flex flex-wrap items-center justify-between gap-2 rounded-xl border border-primary/50 bg-primary/5 px-3.5 py-2.5"
          : "flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-card px-3.5 py-2.5"
      }
    >
      <button type="button" onClick={onSelect} className="min-w-0 flex-1 cursor-pointer text-left">
        <div className="flex flex-wrap items-center gap-1.5">
          <ConnectorBadgeIcon
            type={provider.connectorType}
            rootUrl={provider.rootUrl}
            detectedKind={provider.detectedKind}
          />
          <span className="truncate text-xs font-semibold text-foreground">{provider.name}</span>
          <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
            {(provider.detectedKind ?? provider.gatewayKind).toUpperCase()}
          </Badge>
          <span className="text-[11px] text-muted-foreground">
            {provider.models.length} {t("maas.modelsCount")}
          </span>
        </div>
        <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
          {provider.rootUrl} {provider.maskedApiKey ? `· ${provider.maskedApiKey}` : ""}
        </div>
        {provider.lastSyncError ? (
          <div className="mt-0.5 truncate text-[11px] text-destructive">
            {provider.lastSyncError}
          </div>
        ) : null}
      </button>

      <ProviderCardActions providerId={provider.id} enabled={provider.enabled} onEdit={onEdit} />
    </div>
  );
}

export function MaasGatewayPanel(props: {
  readonly providers: readonly MaasProviderSummary[];
  readonly selectedId: string;
  readonly onSelectId: (id: string) => void;
}) {
  const { t } = useI18n();
  const [editing, setEditing] = useState<MaasProviderSummary | null>(null);
  const { providers, selectedId, onSelectId } = props;

  return (
    <section className="space-y-3">
      <MaasGatewayForm
        key={editing?.id ?? "new"}
        editing={editing}
        onCancelEdit={() => setEditing(null)}
      />

      {providers.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border bg-card/60 p-4 text-center text-xs text-muted-foreground">
          {t("maas.emptyProviders")}
        </p>
      ) : (
        <div className="space-y-2">
          {providers.map((p) => (
            <ProviderCard
              key={p.id}
              provider={p}
              selected={selectedId === p.id}
              onSelect={() => onSelectId(p.id)}
              onEdit={() => setEditing(p)}
            />
          ))}
        </div>
      )}
    </section>
  );
}
