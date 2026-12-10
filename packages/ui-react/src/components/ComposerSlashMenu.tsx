import { Check, Puzzle, Slash, Sparkles, X } from "lucide-react";
import type { MCPServerInfo, SkillInfo } from "@solir/protocol";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { cn } from "../lib/utils";

export type SlashItem =
  | { readonly kind: "skill"; readonly item: SkillInfo }
  | { readonly kind: "mcp"; readonly item: MCPServerInfo };

export function extractTrailingSlashQuery(draft: string): string | null {
  const match = /(?:^|\s)\/([^\s]*)$/.exec(draft);
  if (!match) return null;
  return match[1] ?? "";
}

export function stripTrailingSlashToken(draft: string): string {
  return draft.replace(/(^|\s)\/[^\s]*$/, "$1");
}

export function filterSlashItems(
  query: string,
  skills: readonly SkillInfo[],
  mcps: readonly MCPServerInfo[]
): SlashItem[] {
  const q = query.trim().toLowerCase();
  const skillHits: SlashItem[] = skills
    .filter((s) => s.enabled)
    .filter((s) => !q || s.name.toLowerCase().includes(q) || s.desc.toLowerCase().includes(q))
    .map((item) => ({ kind: "skill", item }));
  const mcpHits: SlashItem[] = mcps
    .filter((m) => m.enabled)
    .filter(
      (m) =>
        !q ||
        m.name.toLowerCase().includes(q) ||
        (m.source ?? "").toLowerCase().includes(q) ||
        (m.command ?? "").toLowerCase().includes(q)
    )
    .map((item) => ({ kind: "mcp", item }));
  return [...skillHits, ...mcpHits];
}

export function MountedCapabilityPills() {
  const dispatch = useDispatch();
  const mountedSkills = useSlice((s) => s.composerMountedSkills);
  const mountedMcps = useSlice((s) => s.composerMountedMcps);
  if (mountedSkills.length === 0 && mountedMcps.length === 0) return null;

  return (
    <div className="flex flex-wrap gap-1.5 pb-1">
      {mountedSkills.map((name) => (
        <span
          key={`sk-${name}`}
          className="inline-flex items-center gap-1 rounded-full border border-border bg-secondary/75 px-2.5 py-0.5 font-mono text-[11px] text-foreground"
        >
          <Sparkles className="size-3 text-primary" />
          <span>{name}</span>
          <button
            type="button"
            onClick={() => void dispatch({ kind: "composer.toggleSkill", name })}
            className="cursor-pointer text-muted-foreground hover:text-foreground"
            aria-label={`Remove ${name}`}
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
      {mountedMcps.map((name) => (
        <span
          key={`mcp-${name}`}
          className="inline-flex items-center gap-1 rounded-full border border-border bg-secondary/75 px-2.5 py-0.5 font-mono text-[11px] text-foreground"
        >
          <Puzzle className="size-3 text-primary" />
          <span>{name}</span>
          <button
            type="button"
            onClick={() => void dispatch({ kind: "composer.toggleMcp", name })}
            className="cursor-pointer text-muted-foreground hover:text-foreground"
            aria-label={`Remove ${name}`}
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
    </div>
  );
}

function describeSlashItem(entry: SlashItem): { sub: string; tag: string } {
  if (entry.kind === "skill") {
    return { sub: entry.item.desc, tag: entry.item.source };
  }
  return {
    sub: entry.item.url ?? entry.item.command ?? entry.item.sourceType,
    tag: entry.item.source ?? entry.item.sourceType,
  };
}

export function handleSlashNavKey(args: {
  key: string;
  items: readonly SlashItem[];
  selectedIndex: number;
  setSelectedIndex: (n: number) => void;
  onPick: (entry: SlashItem) => void;
  onDismiss: () => void;
}): boolean {
  const { key, items, selectedIndex, setSelectedIndex, onPick, onDismiss } = args;
  if (key === "Escape") {
    onDismiss();
    return true;
  }
  if (items.length === 0) return false;
  if (key === "ArrowDown") {
    setSelectedIndex((selectedIndex + 1) % items.length);
    return true;
  }
  if (key === "ArrowUp") {
    setSelectedIndex((selectedIndex - 1 + items.length) % items.length);
    return true;
  }
  if (key === "Enter" || key === "Tab") {
    const picked = items[Math.min(Math.max(selectedIndex, 0), items.length - 1)];
    if (picked) onPick(picked);
    return true;
  }
  return false;
}

function SlashKindIcon({ kind }: { kind: SlashItem["kind"] }) {
  if (kind === "skill") return <Sparkles className="size-3.5 shrink-0 text-primary" />;
  return <Puzzle className="size-3.5 shrink-0 text-primary" />;
}

function isSlashEntryMounted(
  entry: SlashItem,
  mountedSkills: readonly string[],
  mountedMcps: readonly string[]
): boolean {
  if (entry.kind === "skill") return mountedSkills.includes(entry.item.name);
  return mountedMcps.includes(entry.item.name);
}

function SlashItemRow({
  entry,
  selected,
  mounted,
  onSelect,
}: {
  entry: SlashItem;
  selected: boolean;
  mounted: boolean;
  onSelect: () => void;
}) {
  const { sub, tag } = describeSlashItem(entry);

  return (
    <button
      type="button"
      onClick={onSelect}
      className={cn(
        "flex w-full cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left transition-colors",
        selected ? "bg-accent text-foreground" : "hover:bg-secondary/80 text-foreground"
      )}
    >
      <SlashKindIcon kind={entry.kind} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-xs font-medium">{entry.item.name}</div>
        {sub ? <div className="truncate text-[11px] text-muted-foreground">{sub}</div> : null}
      </div>
      {tag ? (
        <span className="shrink-0 rounded-full bg-secondary px-2 py-0.5 font-mono text-[10px] text-muted-foreground">
          {tag}
        </span>
      ) : null}
      {mounted ? <Check className="size-3.5 shrink-0 text-[var(--ok)]" /> : null}
    </button>
  );
}

function SlashMenuList({
  items,
  selectedIndex,
  onSelect,
}: {
  items: readonly SlashItem[];
  selectedIndex: number;
  onSelect: (entry: SlashItem) => void;
}) {
  const { t } = useI18n();
  const mountedSkills = useSlice((s) => s.composerMountedSkills);
  const mountedMcps = useSlice((s) => s.composerMountedMcps);

  if (items.length === 0) {
    return (
      <div className="px-3 py-5 text-center text-xs text-muted-foreground">
        {t("composer.slashEmpty")}
      </div>
    );
  }

  return (
    <div className="max-h-60 space-y-0.5 overflow-y-auto p-1.5">
      {items.map((entry, idx) => {
        const mounted = isSlashEntryMounted(entry, mountedSkills, mountedMcps);
        return (
          <SlashItemRow
            key={`${entry.kind}-${entry.item.id}`}
            entry={entry}
            selected={idx === selectedIndex}
            mounted={mounted}
            onSelect={() => onSelect(entry)}
          />
        );
      })}
    </div>
  );
}

export function ComposerSlashMenu({
  query,
  items,
  selectedIndex,
  onSelect,
  onDismiss,
}: {
  query: string;
  items: readonly SlashItem[];
  selectedIndex: number;
  onSelect: (entry: SlashItem) => void;
  onDismiss: () => void;
}) {
  const { t } = useI18n();

  return (
    <div className="mb-2 w-full max-w-lg rounded-2xl border border-border bg-card/95 shadow-lg backdrop-blur-md">
      <div className="flex items-center justify-between border-b border-border/80 px-3 py-2 text-xs">
        <div className="flex items-center gap-2 font-semibold text-foreground">
          <Slash className="size-3.5 text-primary" />
          <span>{t("composer.slashTitle")}</span>
          {query ? (
            <span className="rounded-full bg-secondary px-2 py-0.5 font-mono text-[10.5px] font-normal text-muted-foreground">
              /{query}
            </span>
          ) : null}
        </div>
        <div className="flex items-center gap-2 text-[10.5px] text-muted-foreground">
          <span className="font-mono">{t("composer.slashHint")}</span>
          <button
            type="button"
            onClick={onDismiss}
            className="cursor-pointer hover:text-foreground"
          >
            <X className="size-3.5" />
          </button>
        </div>
      </div>
      <SlashMenuList items={items} selectedIndex={selectedIndex} onSelect={onSelect} />
    </div>
  );
}
