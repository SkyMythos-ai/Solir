import { useState } from "react";
import { ShieldCheck } from "lucide-react";
import type { ThemePreference } from "@solir/native-spec";
import type { LocalePreference } from "@solir/i18n";
import { useI18n, type MessageKey } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Button } from "../ui/button";
import { Switch } from "../ui/primitives";
import { ComputerUseSettingsCard } from "./ComputerUseSettingsCard";
import { HostCliDiscoveryCard } from "./HostCliDiscoveryCard";

const THEME_BUTTONS: ReadonlyArray<{ readonly id: ThemePreference; readonly key: MessageKey }> = [
  { id: "system", key: "theme.system" },
  { id: "light", key: "theme.light" },
  { id: "dark", key: "theme.dark" },
];

const LOCALE_BUTTONS: ReadonlyArray<{ readonly id: LocalePreference; readonly key: MessageKey }> = [
  { id: "system", key: "theme.followSystem" },
  { id: "en-US", key: "settings.langEn" },
  { id: "zh-CN", key: "settings.langZh" },
];

export function AppearanceSettingsSection() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const themePreference = useSlice((s) => s.themePreference);
  const localePreference = useSlice((s) => s.localePreference);

  return (
    <div className="space-y-4">
      <h2 className="font-sans text-base font-semibold text-foreground">
        {t("settings.tabAppearance")}
      </h2>
      <div className="space-y-4 rounded-xl border border-border bg-card p-4">
        <div className="space-y-1.5">
          <div className="text-xs font-medium text-foreground">{t("settings.languageLabel")}</div>
          <div className="grid grid-cols-3 gap-2">
            {LOCALE_BUTTONS.map((item) => (
              <Button
                key={item.id}
                type="button"
                variant={localePreference === item.id ? "default" : "outline"}
                size="sm"
                onClick={() => void dispatch({ kind: "ui.setLocale", preference: item.id })}
              >
                {t(item.key)}
              </Button>
            ))}
          </div>
        </div>

        <div className="space-y-1.5">
          <div className="text-xs font-medium text-foreground">{t("settings.themeLabel")}</div>
          <div className="grid grid-cols-3 gap-2">
            {THEME_BUTTONS.map((item) => (
              <Button
                key={item.id}
                type="button"
                variant={themePreference === item.id ? "default" : "outline"}
                size="sm"
                onClick={() => void dispatch({ kind: "ui.setTheme", preference: item.id })}
              >
                {t(item.key)}
              </Button>
            ))}
          </div>
        </div>

        <p className="rounded-lg border border-border bg-secondary/50 p-2.5 text-xs text-muted-foreground">
          {t("settings.glassInfo")}
        </p>
      </div>
    </div>
  );
}

export function IsolationSettingsSection() {
  const { t } = useI18n();
  const [strictIsolation, setStrictIsolation] = useState(true);

  return (
    <div className="space-y-4">
      <h2 className="font-sans text-base font-semibold text-foreground">
        {t("settings.tabIsolation")}
      </h2>
      <div className="space-y-3 rounded-xl border border-border bg-card p-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="text-xs font-semibold text-foreground">
              {t("settings.isolationTitle")}
            </div>
            <p className="mt-0.5 text-xs text-muted-foreground">{t("settings.isolationDesc")}</p>
          </div>
          <Switch checked={strictIsolation} onCheckedChange={setStrictIsolation} />
        </div>
        <div className="flex items-center gap-2 text-xs text-[var(--ok)]">
          <ShieldCheck className="size-4" />
          <span>{t("settings.isolationVerified")}</span>
        </div>
        <p className="rounded-lg border border-border bg-secondary/50 p-2.5 text-xs text-muted-foreground">
          {t("maas.isolationHomesNote")}
        </p>
      </div>
      <HostCliDiscoveryCard />
      <ComputerUseSettingsCard />
    </div>
  );
}

export function P2PSettingsSection() {
  const { t } = useI18n();
  const p2p = useSlice((s) => s.p2p);

  return (
    <div className="space-y-4">
      <h2 className="font-sans text-base font-semibold text-foreground">{t("settings.tabP2P")}</h2>
      <div className="space-y-2 rounded-xl border border-border bg-card p-4 text-xs">
        <div className="flex justify-between">
          <span className="text-muted-foreground">{t("p2p.transport")}</span>
          <span className="font-mono">{p2p.transport}</span>
        </div>
        <div className="flex justify-between">
          <span className="text-muted-foreground">{t("p2p.handshake")}</span>
          <span className="font-mono">{p2p.pqcHandshake}</span>
        </div>
        <div className="flex justify-between">
          <span className="text-muted-foreground">{t("settings.selfHostedRelay")}</span>
          <span className="font-mono">{p2p.byoRelayUrl || t("settings.directLan")}</span>
        </div>
      </div>
    </div>
  );
}
