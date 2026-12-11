const GENERIC_IMAGE_NAMES = new Set(["image.png", "image.jpg", "image.jpeg", "image.webp"]);

const MIME_TO_EXT: Readonly<Record<string, string>> = {
  "image/png": "png",
  "image/jpeg": "jpg",
  "image/webp": "webp",
  "image/gif": "gif",
  "image/bmp": "bmp",
  "image/tiff": "tiff",
  "image/heic": "heic",
};

function extractBase64Payload(result: string | ArrayBuffer | null): string {
  if (typeof result !== "string") return "";
  const idx = result.indexOf(",");
  if (idx < 0) return "";
  return result.slice(idx + 1);
}

export function readFileAsBase64(file: File, onDone: (base64: string) => void): void {
  const reader = new FileReader();
  reader.addEventListener("load", () => {
    onDone(extractBase64Payload(reader.result));
  });
  reader.readAsDataURL(file);
}

export function extractClipboardFiles(data: DataTransfer | null): File[] {
  if (!data) return [];
  if (data.items) {
    const fromItems = Array.from(data.items)
      .filter((item) => item.kind === "file")
      .map((item) => item.getAsFile())
      .filter((file): file is File => file !== null);
    if (fromItems.length > 0) return fromItems;
  }
  if (data.files) return Array.from(data.files);
  return [];
}

export function resolvePastedFilename(file: File, index: number, nowMs: number): string {
  const trimmed = file.name.trim();
  if (trimmed && !GENERIC_IMAGE_NAMES.has(trimmed.toLowerCase())) {
    return trimmed;
  }
  const mime = file.type.trim().toLowerCase();
  const ext = MIME_TO_EXT[mime] ?? "png";
  return `pasted-image-${nowMs}-${index + 1}.${ext}`;
}
