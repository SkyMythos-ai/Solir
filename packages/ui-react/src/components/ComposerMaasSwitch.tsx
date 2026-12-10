import { KeyRound } from "lucide-react";
import type { CLIRuntimeInfo } from "@solir/protocol";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./ui/select";

const CONFIGURE_VALUE = "__configure_maas__";

function resolveCurrentRoutingValue(
  activeEnabled: boolean,
  providerId: string | undefined
): string {
  if (activeEnabled && providerId) return `maas:${providerId}`;
  return "native";
}

function buildRoutingIntent(cli: string, next: string) {
  if (next.startsWith("maas:")) {
    return {
      kind: "maas.setCliRouting" as const,
      cli,
      mode: "maas" as const,
      providerId: next.slice(5),
    };
  }
  return {
    kind: "maas.setCliRouting" as const,
    cli,
    mode: "native" as const,
    providerId: undefined,
  };
}

export function ComposerMaasSwitch({
  activeCli,
}: {
  readonly activeCli: CLIRuntimeInfo | undefined;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const maas = useSlice((s) => s.maas);
  if (!activeCli?.supportsMaas) return null;

  const enabledProviders = maas.providers.filter((p) => p.enabled);
  if (enabledProviders.length === 0) {
    return (
      <button
        type="button"
        onClick={() => void dispatch({ kind: "nav.setSettingsSection", section: "maas" })}
        className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg border border-border bg-card/80 px-2 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
      >
        <KeyRound className="size-3 text-primary" />
        <span>{t("maas.modeMaasPrefix")}</span>
      </button>
    );
  }

  const routing = maas.cliRouting[activeCli.id];
  const activeEnabled =
    routing?.mode === "maas" && enabledProviders.some((p) => p.id === routing.providerId);
  const currentValue = resolveCurrentRoutingValue(activeEnabled, routing?.providerId);

  return (
    <Select
      value={currentValue}
      onValueChange={(next) => {
        if (next === CONFIGURE_VALUE) {
          void dispatch({ kind: "nav.setSettingsSection", section: "maas" });
          return;
        }
        void dispatch(buildRoutingIntent(activeCli.id, next));
      }}
    >
      <SelectTrigger
        aria-label={t("composer.switchMaasAria")}
        className="h-7 max-w-[155px] gap-1.5"
      >
        <KeyRound className="size-3 shrink-0 text-primary" />
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="native">{t("maas.modeNative")}</SelectItem>
        {enabledProviders.map((p) => (
          <SelectItem key={p.id} value={`maas:${p.id}`}>
            {t("maas.modeMaasPrefix")} · {p.name}
          </SelectItem>
        ))}
        <SelectItem value={CONFIGURE_VALUE}>{t("maas.configureAction")}</SelectItem>
      </SelectContent>
    </Select>
  );
}
