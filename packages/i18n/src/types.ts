// @solir/i18n — Single-Source Locale & Translation Types
import type enNative from "../locales/en-US/native.json";
import type enWeb from "../locales/en-US/web.json";
import type enCodes from "../locales/en-US/codes.json";
import type enIm from "../locales/en-US/im.json";

export const SUPPORTED_LOCALES = ["en-US", "zh-CN"] as const;
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number];
export type LocalePreference = "system" | SupportedLocale;

export type SolirResources = {
  readonly native: typeof enNative;
  readonly web: typeof enWeb;
  readonly codes: typeof enCodes;
  readonly im: typeof enIm;
};

declare module "i18next" {
  interface CustomTypeOptions {
    defaultNS: "web";
    resources: SolirResources;
  }
}
