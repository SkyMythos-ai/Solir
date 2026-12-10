// Radix Popover controls for TopGlassBar
import { Radio } from "lucide-react";
import { useI18n } from "../i18n";
import { useSlice } from "../primitives/StaveContext";
import { Badge } from "./ui/badge";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";
import { cn } from "../lib/utils";

export function P2PStatusPopover() {
  const runtimeMode = useSlice((s) => s.runtimeMode);
  const p2p = useSlice((s) => s.p2p);
  const { t } = useI18n();

  return (
    <Popover>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={t("p2p.title")}
          className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full px-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary/80 hover:text-foreground"
        >
          <span
            className={cn(
              "size-1.5 rounded-full",
              runtimeMode === "live" ? "bg-[var(--ok)]" : "bg-[var(--warn)]"
            )}
          />
          <span className="hidden font-mono text-[11px] xl:inline">
            {runtimeMode === "live" ? "solird" : t("p2p.offline")}
          </span>
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 space-y-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Radio className="size-4 text-primary" />
            <span className="font-sans text-sm font-semibold">{t("p2p.title")}</span>
          </div>
          <Badge variant={runtimeMode === "live" ? "ok" : "warn"}>
            {runtimeMode === "live" ? t("p2p.live") : t("p2p.disconnected")}
          </Badge>
        </div>
        <div className="space-y-1.5 rounded-lg border border-border bg-secondary/50 p-2.5 text-xs">
          <div className="flex justify-between">
            <span className="text-muted-foreground">{t("p2p.transport")}</span>
            <span className="font-mono">{p2p.transport}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">{t("p2p.handshake")}</span>
            <span className="font-mono">{p2p.pqcHandshake}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">{t("p2p.centralizedCloud")}</span>
            <span className="font-mono text-[var(--ok)]">
              {p2p.byoRelayUrl ? t("p2p.enabled") : t("p2p.none")}
            </span>
          </div>
        </div>
        <p className="text-[11px] leading-relaxed text-muted-foreground">{t("p2p.glassNote")}</p>
      </PopoverContent>
    </Popover>
  );
}
