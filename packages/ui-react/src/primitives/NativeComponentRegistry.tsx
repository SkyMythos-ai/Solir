// Stave NativeComponentSlot & Registry Context (INV-06: zero useEffect, uses React 19 ref cleanup)
import { createContext, useContext, useId, type ReactNode } from "react";
import {
  createEmptyNativeComponentRegistry,
  type NativeComponentId,
  type NativeComponentRegistry,
  type NativeComponentSlotRect,
} from "@solir/native-spec";

const DEFAULT_REGISTRY = createEmptyNativeComponentRegistry();
const NativeRegistryContext = createContext<NativeComponentRegistry>(DEFAULT_REGISTRY);

export function NativeRegistryProvider({
  registry,
  children,
}: {
  registry?: NativeComponentRegistry;
  children: ReactNode;
}) {
  return (
    <NativeRegistryContext.Provider value={registry ?? DEFAULT_REGISTRY}>
      {children}
    </NativeRegistryContext.Provider>
  );
}

export function useNativeComponentRegistry(): NativeComponentRegistry {
  return useContext(NativeRegistryContext);
}

export function useNativeComponentRegistered(id: NativeComponentId): boolean {
  return useContext(NativeRegistryContext).has(id);
}

function readSlotRect(el: HTMLElement): NativeComponentSlotRect {
  const rect = el.getBoundingClientRect();
  return {
    x: Math.round(rect.left),
    y: Math.round(rect.top),
    width: Math.round(rect.width),
    height: Math.round(rect.height),
  };
}

export function NativeComponentSlot({
  id,
  mode = "region",
  props,
  className,
  fallback,
}: {
  id: NativeComponentId;
  mode?: "region" | "inline";
  props?: Record<string, unknown>;
  className?: string;
  fallback: ReactNode;
}) {
  const registry = useNativeComponentRegistry();
  const slotId = useId();

  if (!registry.has(id)) {
    return <>{fallback}</>;
  }

  // Region slot: native host shell (macOS NavigationSplitView / .toolbar / .inspector / .sheet)
  // mounts this region natively, so the embedded detail WebView renders zero duplicate chrome.
  if (mode === "region") {
    return null;
  }

  // Inline Same-Layer Slot (Stave bidirectional bridge): report layout rect & props via React 19 ref cleanup.
  return (
    <div
      data-solir-native-slot={id}
      className={className}
      ref={(el) => {
        if (!el) return undefined;
        registry.mountInline(slotId, id, readSlotRect(el), props);
        let observer: ResizeObserver | null = null;
        if (typeof ResizeObserver === "function") {
          observer = new ResizeObserver(() => {
            registry.updateInline(slotId, readSlotRect(el), props);
          });
          observer.observe(el);
        }
        return () => {
          observer?.disconnect();
          registry.unmountInline(slotId);
        };
      }}
    />
  );
}
