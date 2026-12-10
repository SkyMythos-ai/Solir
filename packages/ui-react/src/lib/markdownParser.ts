export type TableAlign = "left" | "center" | "right";

export interface MarkdownListItem {
  readonly text: string;
  readonly checked?: boolean;
}

export type MarkdownBlock =
  | { readonly type: "code"; readonly lang: string; readonly code: string }
  | {
      readonly type: "table";
      readonly headers: readonly string[];
      readonly alignments: readonly TableAlign[];
      readonly rows: ReadonlyArray<readonly string[]>;
    }
  | { readonly type: "heading"; readonly level: number; readonly text: string }
  | {
      readonly type: "list";
      readonly ordered: boolean;
      readonly items: readonly MarkdownListItem[];
    }
  | { readonly type: "quote"; readonly lines: readonly string[] }
  | { readonly type: "hr" }
  | { readonly type: "paragraph"; readonly text: string };

const HEADING_RE = /^(#{1,6})\s+(.+)$/;
const HR_RE = /^(-{3,}|\*{3,}|_{3,})$/;
const ORDERED_RE = /^\s*\d+\.\s+(.*)$/;
const UNORDERED_RE = /^\s*[-*+]\s+(.*)$/;
const TASK_RE = /^\[([ xX])\]\s+(.*)$/;
const QUOTE_RE = /^\s*>\s?(.*)$/;
const FENCE_OPEN_RE = /^```([a-zA-Z0-9_-]*)\s*$/;
const ALIGN_CELL_RE = /^:?-{3,}:?$/;

function stripOuterPipes(rawLine: string): string {
  let trimmed = rawLine.trim();
  if (trimmed.startsWith("|")) trimmed = trimmed.slice(1);
  if (trimmed.endsWith("|") && !trimmed.endsWith("\\|")) trimmed = trimmed.slice(0, -1);
  return trimmed;
}

function splitTableRow(rawLine: string): string[] {
  const trimmed = stripOuterPipes(rawLine);
  const cells: string[] = [];
  let current = "";
  let inCode = false;
  for (let i = 0; i < trimmed.length; i += 1) {
    const ch = trimmed[i] ?? "";
    if (ch === "\\" && trimmed[i + 1] === "|") {
      current += "|";
      i += 1;
      continue;
    }
    if (ch === "`") {
      inCode = !inCode;
      current += ch;
      continue;
    }
    if (ch === "|" && !inCode) {
      cells.push(current.trim());
      current = "";
      continue;
    }
    current += ch;
  }
  cells.push(current.trim());
  return cells;
}

function resolveAlignment(cell: string): TableAlign {
  const left = cell.startsWith(":");
  const right = cell.endsWith(":");
  if (left && right) return "center";
  if (right) return "right";
  return "left";
}

function parseTableAlignments(line: string | undefined): TableAlign[] | null {
  if (!line || !line.includes("-")) return null;
  const cells = splitTableRow(line);
  if (cells.length === 0 || !cells.every((c) => ALIGN_CELL_RE.test(c))) return null;
  return cells.map(resolveAlignment);
}

function isTableStart(lines: readonly string[], idx: number): boolean {
  const header = lines[idx];
  const sep = lines[idx + 1];
  if (!header || !header.includes("|")) return false;
  return parseTableAlignments(sep) !== null;
}

function padRowCells(cells: readonly string[], width: number): string[] {
  const out = cells.slice(0, width);
  while (out.length < width) out.push("");
  return out;
}

function consumeTable(
  lines: readonly string[],
  start: number
): { block: MarkdownBlock; next: number } {
  const headers = splitTableRow(lines[start] ?? "");
  const rawAligns = parseTableAlignments(lines[start + 1]) ?? [];
  const colCount = Math.max(headers.length, rawAligns.length);
  const alignments: TableAlign[] = Array.from(
    { length: colCount },
    (_, i) => rawAligns[i] ?? "left"
  );
  const rows: string[][] = [];
  let i = start + 2;
  while (i < lines.length) {
    const line = lines[i] ?? "";
    const trimmed = line.trim();
    if (!trimmed || !line.includes("|") || FENCE_OPEN_RE.test(trimmed)) break;
    rows.push(padRowCells(splitTableRow(line), colCount));
    i += 1;
  }
  return {
    block: { type: "table", headers: padRowCells(headers, colCount), alignments, rows },
    next: i,
  };
}

function consumeCodeFence(
  lines: readonly string[],
  start: number,
  lang: string
): { block: MarkdownBlock; next: number } {
  const body: string[] = [];
  let i = start + 1;
  while (i < lines.length) {
    const line = lines[i] ?? "";
    if (/^```\s*$/.test(line.trim())) {
      return { block: { type: "code", lang, code: body.join("\n") }, next: i + 1 };
    }
    body.push(line);
    i += 1;
  }
  return { block: { type: "code", lang, code: body.join("\n") }, next: i };
}

function parseListItem(text: string, ordered: boolean): MarkdownListItem {
  if (ordered) return { text };
  const taskMatch = TASK_RE.exec(text);
  if (!taskMatch) return { text };
  return { text: taskMatch[2] ?? "", checked: (taskMatch[1] ?? "").toLowerCase() === "x" };
}

function consumeList(
  lines: readonly string[],
  start: number,
  ordered: boolean
): { block: MarkdownBlock; next: number } {
  let pattern = UNORDERED_RE;
  if (ordered) pattern = ORDERED_RE;
  const items: MarkdownListItem[] = [];
  let i = start;
  while (i < lines.length) {
    const match = pattern.exec(lines[i] ?? "");
    if (!match) break;
    items.push(parseListItem(match[1] ?? "", ordered));
    i += 1;
  }
  return { block: { type: "list", ordered, items }, next: i };
}

function consumeQuote(
  lines: readonly string[],
  start: number
): { block: MarkdownBlock; next: number } {
  const quoted: string[] = [];
  let i = start;
  while (i < lines.length) {
    const match = QUOTE_RE.exec(lines[i] ?? "");
    if (!match) break;
    quoted.push(match[1] ?? "");
    i += 1;
  }
  return { block: { type: "quote", lines: quoted }, next: i };
}

function isBlockBoundary(lines: readonly string[], idx: number): boolean {
  const line = lines[idx] ?? "";
  const trimmed = line.trim();
  if (!trimmed) return true;
  if (FENCE_OPEN_RE.test(trimmed) || HEADING_RE.test(trimmed) || HR_RE.test(trimmed)) return true;
  if (QUOTE_RE.test(line) || ORDERED_RE.test(line) || UNORDERED_RE.test(line)) return true;
  return isTableStart(lines, idx);
}

function consumeParagraph(
  lines: readonly string[],
  start: number
): { block: MarkdownBlock; next: number } {
  const chunk: string[] = [lines[start] ?? ""];
  let i = start + 1;
  while (i < lines.length && !isBlockBoundary(lines, i)) {
    chunk.push(lines[i] ?? "");
    i += 1;
  }
  return { block: { type: "paragraph", text: chunk.join("\n") }, next: i };
}

function parseSimpleLineBlock(
  trimmed: string,
  idx: number
): { block: MarkdownBlock; next: number } | null {
  const heading = HEADING_RE.exec(trimmed);
  if (heading?.[1] && heading[2]) {
    return {
      block: { type: "heading", level: heading[1].length, text: heading[2] },
      next: idx + 1,
    };
  }
  if (HR_RE.test(trimmed)) return { block: { type: "hr" }, next: idx + 1 };
  return null;
}

function parseBlockAt(
  lines: readonly string[],
  idx: number
): { block: MarkdownBlock; next: number } {
  const line = lines[idx] ?? "";
  const trimmed = line.trim();
  const fence = FENCE_OPEN_RE.exec(trimmed);
  if (fence) return consumeCodeFence(lines, idx, fence[1] ?? "");
  if (isTableStart(lines, idx)) return consumeTable(lines, idx);

  const simple = parseSimpleLineBlock(trimmed, idx);
  if (simple) return simple;
  if (QUOTE_RE.test(line)) return consumeQuote(lines, idx);
  if (ORDERED_RE.test(line)) return consumeList(lines, idx, true);
  if (UNORDERED_RE.test(line)) return consumeList(lines, idx, false);
  return consumeParagraph(lines, idx);
}

export function parseMarkdownBlocks(raw: string): MarkdownBlock[] {
  const lines = raw.replace(/\r\n?/g, "\n").split("\n");
  const blocks: MarkdownBlock[] = [];
  let i = 0;
  while (i < lines.length) {
    if (!(lines[i] ?? "").trim()) {
      i += 1;
      continue;
    }
    const parsed = parseBlockAt(lines, i);
    blocks.push(parsed.block);
    i = parsed.next;
  }
  return blocks;
}
