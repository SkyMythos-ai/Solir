import { Globe } from "lucide-react";
import type { MaasConnectorType, MaasGatewayKind } from "@solir/protocol";
import { useI18n, type MessageKey } from "../../i18n";
import { cn } from "../../lib/utils";
import { SkyMythosWingIcon } from "./ModelBrandIcon";

export interface ConnectorPresetSpec {
  readonly id: MaasConnectorType;
  readonly labelKey: MessageKey;
  readonly descKey: MessageKey;
  readonly defaultName: string;
  readonly defaultUrl: string;
  readonly urlPlaceholder: string;
  readonly gatewayKind: MaasGatewayKind;
}

export const CONNECTOR_PRESETS: readonly ConnectorPresetSpec[] = [
  {
    id: "apigo",
    labelKey: "maas.presetApigo",
    descKey: "maas.presetApigoDesc",
    defaultName: "ApiGo",
    defaultUrl: "https://api.apigo.ai",
    urlPlaceholder: "https://api.apigo.ai",
    gatewayKind: "apigo",
  },
  {
    id: "skymythos",
    labelKey: "maas.presetSkymythos",
    descKey: "maas.presetSkymythosDesc",
    defaultName: "SkyMythos MaaS",
    defaultUrl: "",
    urlPlaceholder: "https://maas.your-company.com",
    gatewayKind: "auto",
  },
  {
    id: "generic",
    labelKey: "maas.presetGeneric",
    descKey: "maas.presetGenericDesc",
    defaultName: "Custom MaaS",
    defaultUrl: "",
    urlPlaceholder: "https://your-gateway.example.com/v1",
    gatewayKind: "generic",
  },
];

function resolveConnectorType(
  type: MaasConnectorType | undefined,
  rootUrl?: string,
  detectedKind?: string
): MaasConnectorType {
  if (type) return type;
  if (rootUrl?.includes("apigo") || detectedKind === "apigo") return "apigo";
  return "generic";
}

export function ConnectorBadgeIcon(props: {
  readonly type: MaasConnectorType | undefined;
  readonly rootUrl?: string;
  readonly detectedKind?: string;
}) {
  const effectiveType = resolveConnectorType(props.type, props.rootUrl, props.detectedKind);
  if (effectiveType === "skymythos") {
    return <SkyMythosWingIcon className="size-3.5 shrink-0 text-primary" />;
  }
  if (effectiveType === "apigo") {
    return (
      <span className="flex size-3.5 shrink-0 items-center justify-center rounded-full bg-indigo-500/20 text-[9px] font-bold text-indigo-400">
        A
      </span>
    );
  }
  return <Globe className="size-3.5 shrink-0 text-muted-foreground" />;
}

export function ConnectorPresetPicker(props: {
  readonly activeId: MaasConnectorType;
  readonly onPick: (preset: ConnectorPresetSpec) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="space-y-1.5">
      <div className="text-[11px] font-medium text-muted-foreground">{t("maas.presetsLabel")}</div>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
        {CONNECTOR_PRESETS.map((preset) => {
          const active = props.activeId === preset.id;
          return (
            <button
              key={preset.id}
              type="button"
              onClick={() => props.onPick(preset)}
              className={cn(
                "flex cursor-pointer items-start gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors",
                active
                  ? "border-primary/60 bg-primary/10 text-foreground"
                  : "border-border bg-secondary/35 text-muted-foreground hover:border-border-strong hover:text-foreground"
              )}
            >
              <span className="mt-0.5">
                <ConnectorBadgeIcon type={preset.id} />
              </span>
              <span className="min-w-0">
                <span className="block truncate text-xs font-medium text-foreground">
                  {t(preset.labelKey)}
                </span>
                <span className="block truncate text-[10.5px] text-muted-foreground">
                  {t(preset.descKey)}
                </span>
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
