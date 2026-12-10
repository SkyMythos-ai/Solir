import { useTranslation } from "react-i18next";
import type { SOLIR_I18N_RESOURCES } from "@solir/i18n";

export type MessageKey = keyof (typeof SOLIR_I18N_RESOURCES)["en-US"]["web"];

export function useI18n() {
  const { t, i18n } = useTranslation("web");
  const isZh = i18n.language.toLowerCase().startsWith("zh");
  return {
    t: (key: MessageKey) => t(key),
    locale: i18n.language,
    isZh,
  };
}
