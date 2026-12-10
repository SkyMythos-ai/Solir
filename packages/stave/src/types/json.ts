// INV-04: Compile-time & runtime JSON-serializable constraint for all AppIntent payloads.
export type JsonPrimitive = string | number | boolean | null;
export type JsonArray = readonly JsonValue[];
export type JsonObject = { readonly [key: string]: JsonValue | undefined };
export type JsonValue = JsonPrimitive | JsonObject | JsonArray;

function assertPrimitiveSafe(node: unknown, path: string, label: string): boolean {
  if (node === null || node === undefined) return true;
  const t = typeof node;
  if (t === "string" || t === "boolean") return true;
  if (t === "number") {
    if (!Number.isFinite(node)) {
      throw new Error(`INV-04 violation (${label}): non-finite number at ${path}`);
    }
    return true;
  }
  if (t === "function" || t === "symbol" || t === "bigint") {
    throw new Error(`INV-04 violation (${label}): non-serializable ${t} at ${path}`);
  }
  return false;
}

function assertNotBinary(node: object, path: string, label: string): void {
  if (
    typeof ArrayBuffer !== "undefined" &&
    (node instanceof ArrayBuffer || ArrayBuffer.isView(node))
  ) {
    throw new Error(`INV-08 violation (${label}): binary buffer forbidden at ${path}`);
  }
  if (typeof Blob !== "undefined" && node instanceof Blob) {
    throw new Error(`INV-08 violation (${label}): Blob forbidden at ${path}`);
  }
}

export function assertJsonSerializable(value: unknown, label = "AppIntent"): void {
  const seen = new WeakSet<object>();

  const walk = (node: unknown, path: string): void => {
    if (assertPrimitiveSafe(node, path, label)) return;
    if (typeof node !== "object" || node === null) return;

    assertNotBinary(node, path, label);
    if (seen.has(node)) {
      throw new Error(`INV-04 violation (${label}): circular reference at ${path}`);
    }
    seen.add(node);

    if (Array.isArray(node)) {
      node.forEach((item, idx) => walk(item, `${path}[${idx}]`));
      return;
    }
    for (const [k, v] of Object.entries(node)) {
      walk(v, `${path}.${k}`);
    }
  };

  walk(value, "$");
}
