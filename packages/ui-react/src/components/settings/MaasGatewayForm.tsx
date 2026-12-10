import { useState, type FormEvent } from "react";
import { Loader2 } from "lucide-react";
import type { MaasConnectorType, MaasGatewayKind, MaasProviderSummary } from "@solir/protocol";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Button } from "../ui/button";
import {
  CONNECTOR_PRESETS,
  ConnectorPresetPicker,
  type ConnectorPresetSpec,
} from "./MaasConnectorPresets";
import { GatewayCredentialsFields } from "./MaasGatewayFields";

function resolveInitialPreset(editing: MaasProviderSummary | null): ConnectorPresetSpec {
  const targetId = editing?.connectorType ?? "apigo";
  return CONNECTOR_PRESETS.find((p) => p.id === targetId) ?? CONNECTOR_PRESETS[0]!;
}

function GatewayFormHeader(props: {
  readonly isEditing: boolean;
  readonly onCancelEdit: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="flex items-center justify-between">
      <span className="text-xs font-semibold text-foreground">
        {props.isEditing ? t("maas.editTitle") : t("maas.addTitle")}
      </span>
      {props.isEditing ? (
        <Button type="button" variant="ghost" size="sm" onClick={props.onCancelEdit}>
          {t("maas.cancelEditBtn")}
        </Button>
      ) : null}
    </div>
  );
}

function resolveIdleLabel(isEditing: boolean, t: ReturnType<typeof useI18n>["t"]): string {
  if (isEditing) return t("maas.updateAndSync");
  return t("maas.saveAndSync");
}

function GatewayFormSubmit(props: {
  readonly isEditing: boolean;
  readonly isSaving: boolean;
  readonly disabled: boolean;
}) {
  const { t } = useI18n();
  const idleLabel = resolveIdleLabel(props.isEditing, t);
  return (
    <div className="flex justify-end">
      <Button type="submit" size="sm" disabled={props.disabled}>
        {props.isSaving ? <Loader2 className="size-3.5 animate-spin" /> : null}
        <span>{props.isSaving ? t("maas.loadingSave") : idleLabel}</span>
      </Button>
    </div>
  );
}

function buildFormDefaults(editing: MaasProviderSummary | null) {
  const preset = resolveInitialPreset(editing);
  return {
    connectorType: preset.id,
    name: editing?.name ?? preset.defaultName,
    baseUrl: editing?.baseUrl ?? preset.defaultUrl,
    gatewayKind: editing?.gatewayKind ?? preset.gatewayKind,
    urlHint: preset.urlPlaceholder,
  };
}

export function MaasGatewayForm(props: {
  readonly editing: MaasProviderSummary | null;
  readonly onCancelEdit: () => void;
}) {
  const dispatch = useDispatch();
  const busyAction = useSlice((s) => s.maasBusyAction);
  const { editing, onCancelEdit } = props;
  const defaults = buildFormDefaults(editing);

  const [connectorType, setConnectorType] = useState<MaasConnectorType>(defaults.connectorType);
  const [name, setName] = useState(defaults.name);
  const [baseUrl, setBaseUrl] = useState(defaults.baseUrl);
  const [apiKey, setApiKey] = useState("");
  const [gatewayKind, setGatewayKind] = useState<MaasGatewayKind>(defaults.gatewayKind);
  const [urlHint, setUrlHint] = useState(defaults.urlHint);

  const isEditing = Boolean(editing);
  const isBusy = busyAction !== null;
  const showKind = connectorType === "generic" || (isEditing && !editing?.connectorType);
  const showUrl = connectorType !== "apigo";

  const handlePickPreset = (preset: ConnectorPresetSpec) => {
    setConnectorType(preset.id);
    setName(preset.defaultName);
    setBaseUrl(preset.defaultUrl);
    setGatewayKind(preset.gatewayKind);
    setUrlHint(preset.urlPlaceholder);
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    const trimmedUrl = baseUrl.trim();
    if (!trimmedUrl || isBusy) return;
    const preset = CONNECTOR_PRESETS.find((p) => p.id === connectorType) ?? CONNECTOR_PRESETS[0]!;
    void dispatch({
      kind: "maas.upsertProvider",
      id: editing?.id,
      name: name.trim() || preset.defaultName,
      baseUrl: trimmedUrl,
      apiKey: apiKey.trim() || undefined,
      connectorType,
      gatewayKind,
      autoSync: true,
    });
    if (editing) {
      onCancelEdit();
    } else {
      setApiKey("");
      setName(preset.defaultName);
    }
  };

  return (
    <form
      onSubmit={handleSubmit}
      className="space-y-3.5 rounded-xl border border-border bg-card p-4"
    >
      <GatewayFormHeader isEditing={isEditing} onCancelEdit={onCancelEdit} />
      {isEditing ? null : (
        <ConnectorPresetPicker activeId={connectorType} onPick={handlePickPreset} />
      )}
      <GatewayCredentialsFields
        showUrl={showUrl}
        showKind={showKind}
        name={name}
        onNameChange={setName}
        gatewayKind={gatewayKind}
        onKindChange={setGatewayKind}
        baseUrl={baseUrl}
        urlHint={urlHint}
        onUrlChange={setBaseUrl}
        apiKey={apiKey}
        isEditing={isEditing}
        onKeyChange={setApiKey}
      />
      <GatewayFormSubmit
        isEditing={isEditing}
        isSaving={busyAction === "upsert"}
        disabled={!baseUrl.trim() || isBusy}
      />
    </form>
  );
}
