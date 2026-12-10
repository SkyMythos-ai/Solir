import { describe, expect, it, vi } from "vitest";
import { render, cleanup } from "@testing-library/react";
import type { NativeComponentId, NativeComponentRegistry } from "@solir/native-spec";
import { NativeComponentSlot, NativeRegistryProvider } from "../primitives/NativeComponentRegistry";

function makeRegistry(ids: NativeComponentId[]): {
  registry: NativeComponentRegistry;
  mountInline: ReturnType<typeof vi.fn>;
  unmountInline: ReturnType<typeof vi.fn>;
} {
  const set = new Set<NativeComponentId>(ids);
  const mountInline = vi.fn();
  const unmountInline = vi.fn();
  return {
    mountInline,
    unmountInline,
    registry: {
      registeredIds: set,
      has: (id) => set.has(id),
      mountInline,
      updateInline: vi.fn(),
      unmountInline,
      syncHostProjection: vi.fn(),
    },
  };
}

describe("Stave NativeComponentSlot & Registry", () => {
  it("delegates region slots to native shell when registered, and renders fallback otherwise", () => {
    const { registry } = makeRegistry(["solir.sidebar", "solir.toolbar"]);

    const { queryByText } = render(
      <NativeRegistryProvider registry={registry}>
        <NativeComponentSlot
          id="solir.sidebar"
          mode="region"
          fallback={<div>Web Sidebar Fallback</div>}
        />
        <NativeComponentSlot
          id="solir.inspector"
          mode="region"
          fallback={<div>Web Inspector Fallback</div>}
        />
      </NativeRegistryProvider>
    );

    expect(queryByText("Web Sidebar Fallback")).toBeNull();
    expect(queryByText("Web Inspector Fallback")).not.toBeNull();
    cleanup();
  });

  it("mounts and unmounts inline same-layer native slots via React 19 ref cleanup", () => {
    const { registry, mountInline, unmountInline } = makeRegistry(["solir.composer"]);

    const { unmount } = render(
      <NativeRegistryProvider registry={registry}>
        <NativeComponentSlot
          id="solir.composer"
          mode="inline"
          props={{ placeholder: "Ask Solir" }}
          fallback={<div>Web Composer Fallback</div>}
        />
      </NativeRegistryProvider>
    );

    expect(mountInline).toHaveBeenCalledTimes(1);
    expect(mountInline.mock.calls[0]?.[1]).toBe("solir.composer");
    unmount();
    expect(unmountInline).toHaveBeenCalledTimes(1);
  });
});
