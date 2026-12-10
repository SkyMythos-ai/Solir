import type { NativeModules } from "@solir/native-spec";
import type { WebViewDomHelpers } from "./webviewDomHelpers";

export function createDevNativeModules(_dom: WebViewDomHelpers): NativeModules | null {
  return null;
}
