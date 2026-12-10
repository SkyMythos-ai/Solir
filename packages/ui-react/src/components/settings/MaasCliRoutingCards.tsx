import { Loader2 } from "lucide-react";
import type { CLIRoutingConfig, CLIRuntimeInfo, MaasProviderSummary } from "@solir/protocol";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Badge } from "../ui/badge";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "../ui/select";

const CLI_DESCRIPTIONS: ReadonlyArray<{
  readonly id: string;
  readonly label: string;
  readonly protocolHint: string;
}> = [
  { id: "codex", label: "OpenAI Codex CLI", protocolHint: "responses" },
  { id: "claude", label: "Claude Code CLI", protocolHint: "messages" },
  { id: "pi", label: "Pi Agent Runtime", protocolHint: "all protocols" },
  { id: "dsh", label: "DeepSeek Harness (dsh)", protocolHint: "DeepSeek" },
];

const FIRST_ASSIGNED = "__first__";

function resolveActiveProvider(
  cfg: CLIRoutingConfig | undefined,
  providers: readonly MaasProviderSummary[]
): MaasProviderSummary | undefined {
  if (cfg?.mode !== "maas" || !cfg.providerId) return undefined;
  return providers.find((p) => p.id === cfg.providerId && p.enabled);
}

function normalizeAssignedModelChoice(next: string): string {
  if (next === FIRST_ASSIGNED) return "";
  return next;
}

function DefaultModelSelect(props: {
  readonly cliId: string;
  readonly cliLabel: string;
  readonly providerId: string;
  readonly assignedModels: readonly string[];
  readonly defaultModel: string;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { cliId, cliLabel, providerId, assignedModels, defaultModel } = props;
  if (assignedModels.length === 0) return null;

  return (
    <Select
      value={defaultModel || FIRST_ASSIGNED}
      onValueChange={(next) => {
        void dispatch({
          kind: "maas.setCliRouting",
          cli: cliId,
          mode: "maas",
          providerId,
          defaultModel: normalizeAssignedModelChoice(next),
        });
      }}
    >
      <SelectTrigger aria-label={`${cliLabel} default model`} className="h-8 text-xs">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={FIRST_ASSIGNED}>
          {t("maas.defaultModelLabel")}: {assignedModels[0]}
        </SelectItem>
        {assignedModels.map((m) => (
          <SelectItem key={m} value={m}>
            {m}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function resolveInstallLabel(installed: boolean, t: ReturnType<typeof useI18n>["t"]): string {
  if (installed) return t("maas.installed");
  return t("maas.notInstalled");
}

function resolveModeLabel(
  activeProv: MaasProviderSummary | undefined,
  t: ReturnType<typeof useI18n>["t"]
): string {
  if (activeProv) return `${t("maas.modeMaasPrefix")} · ${activeProv.name}`;
  return t("maas.modeNative");
}

function resolveRouteSelection(next: string): { mode: "maas" | "native"; providerId?: string } {
  if (next.startsWith("maas:")) {
    return { mode: "maas", providerId: next.slice(5) };
  }
  return { mode: "native", providerId: undefined };
}

function resolveModeValue(activeProv: MaasProviderSummary | undefined): string {
  if (activeProv) return `maas:${activeProv.id}`;
  return "native";
}

function CliRoutingCardHeader(props: {
  readonly meta: (typeof CLI_DESCRIPTIONS)[number];
  readonly installed: boolean;
  readonly activeProv: MaasProviderSummary | undefined;
  readonly assignedCount: number;
  readonly switching: boolean;
}) {
  const { t } = useI18n();
  const { meta, installed, activeProv, assignedCount, switching } = props;
  const installText = resolveInstallLabel(installed, t);
  const modeLabel = resolveModeLabel(activeProv, t);

  return (
    <div className="flex items-start justify-between gap-2">
      <div className="min-w-0">
        <div className="flex items-center gap-1.5">
          <span className="truncate text-xs font-semibold text-foreground">{meta.label}</span>
          <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
            {meta.protocolHint}
          </Badge>
          {switching ? <Loader2 className="size-3 animate-spin text-primary" /> : null}
        </div>
        <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-muted-foreground">
          <span>{installText}</span>
          {activeProv ? (
            <span>
              · {assignedCount} {t("maas.assignedCount")}
            </span>
          ) : null}
        </div>
      </div>
      <Badge variant={activeProv ? "default" : "secondary"}>{modeLabel}</Badge>
    </div>
  );
}

function CliRoutingCard(props: {
  readonly meta: (typeof CLI_DESCRIPTIONS)[number];
  readonly cliInfo: CLIRuntimeInfo | undefined;
  readonly cfg: CLIRoutingConfig | undefined;
  readonly providers: readonly MaasProviderSummary[];
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const busyAction = useSlice((s) => s.maasBusyAction);
  const { meta, cliInfo, cfg, providers } = props;
  const activeProv = resolveActiveProvider(cfg, providers);
  const assignedModels = activeProv?.cliAssignments[meta.id] ?? [];
  const modeVal = resolveModeValue(activeProv);
  const switching = busyAction === `routing:${meta.id}`;

  return (
    <div className="space-y-2.5 rounded-xl border border-border bg-card p-3.5">
      <CliRoutingCardHeader
        meta={meta}
        installed={Boolean(cliInfo?.found)}
        activeProv={activeProv}
        assignedCount={assignedModels.length}
        switching={switching}
      />

      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <Select
          value={modeVal}
          disabled={busyAction !== null}
          onValueChange={(next) => {
            const parsed = resolveRouteSelection(next);
            void dispatch({
              kind: "maas.setCliRouting",
              cli: meta.id,
              mode: parsed.mode,
              providerId: parsed.providerId,
            });
          }}
        >
          <SelectTrigger aria-label={`${meta.label} routing mode`} className="h-8 text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="native">{t("maas.modeNative")}</SelectItem>
            {providers
              .filter((p) => p.enabled)
              .map((p) => (
                <SelectItem key={p.id} value={`maas:${p.id}`}>
                  {t("maas.modeMaasPrefix")} · {p.name}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>

        {activeProv ? (
          <DefaultModelSelect
            cliId={meta.id}
            cliLabel={meta.label}
            providerId={activeProv.id}
            assignedModels={assignedModels}
            defaultModel={cfg?.defaultModel ?? ""}
          />
        ) : null}
      </div>
    </div>
  );
}

export function MaasCliRoutingCards() {
  const { t } = useI18n();
  const maas = useSlice((s) => s.maas);
  const clis = useSlice((s) => s.clis);

  return (
    <section className="space-y-2.5">
      <div className="text-xs font-semibold text-foreground">{t("maas.routingTitle")}</div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {CLI_DESCRIPTIONS.map((meta) => (
          <CliRoutingCard
            key={meta.id}
            meta={meta}
            cliInfo={clis.find((c) => c.id === meta.id)}
            cfg={maas.cliRouting[meta.id]}
            providers={maas.providers}
          />
        ))}
      </div>
    </section>
  );
}
