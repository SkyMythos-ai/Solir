// Parallel Side Chat Drawer — isolated scratchpad that never pollutes primary thread context
import { useState, type FormEvent, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUp, MessagesSquare, X } from "lucide-react";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Button } from "../ui/button";
import { ScrollArea, Separator, Textarea } from "../ui/primitives";

function SideChatComposerForm() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const selectedCli = useSlice((s) => s.selectedCli);
  const [draft, setDraft] = useState("");

  const send = () => {
    const trimmed = draft.trim();
    if (!trimmed) return;
    setDraft("");
    void dispatch({
      kind: "sidechat.send",
      prompt: trimmed,
      idempotencyKey: `side-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    });
  };

  const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    send();
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (e.nativeEvent.isComposing || e.keyCode === 229) return;
      send();
    }
  };

  return (
    <div className="px-3 pt-2 pb-3 sm:pb-4">
      <div className="rounded-[22px] border border-border/75 bg-card/65 p-1.5 shadow-sm">
        <div className="flex h-6 items-center gap-1.5 px-2.5 text-[11px] text-muted-foreground">
          <MessagesSquare className="size-3 text-primary" />
          <span className="font-medium text-foreground">{t("sidechat.title")}</span>
          <span>·</span>
          <span className="font-mono">{selectedCli}</span>
        </div>
        <form
          onSubmit={handleSubmit}
          className="mt-1 space-y-2 rounded-[17px] border border-border/75 bg-card/55 p-2 sm:p-2.5"
        >
          <label htmlFor="solir-sidechat-input" className="sr-only">
            {t("sidechat.inputLabel")}
          </label>
          <Textarea
            id="solir-sidechat-input"
            rows={2}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder={t("sidechat.placeholder")}
            className="max-h-32 min-h-[44px] px-1.5 py-0.5 text-[13px]"
          />
          <div className="flex items-center justify-end">
            <Button
              type="submit"
              size="icon"
              aria-label={t("composer.send")}
              className="size-8 rounded-full"
            >
              <ArrowUp className="size-4" />
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}

export function SideChatPanel({ onClose }: { onClose: () => void }) {
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const blocks = useSlice((s) => s.sideChatBlocks);

  return (
    <div
      aria-label={tNat("native:toolbar.sideChatAria")}
      className="flex h-full w-full min-w-0 flex-col overflow-hidden"
    >
      <div className="flex items-center justify-between px-3.5 py-2.5">
        <div className="flex items-center gap-2">
          <MessagesSquare className="size-4 text-primary" />
          <span className="font-sans text-sm font-semibold">{t("sidechat.title")}</span>
        </div>
        <Button variant="ghost" size="icon-sm" aria-label={t("sidechat.title")} onClick={onClose}>
          <X className="size-3.5" />
        </Button>
      </div>
      <Separator />
      <ScrollArea className="flex-1 p-3">
        <div className="space-y-3">
          {blocks.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border p-3 text-xs leading-relaxed text-muted-foreground">
              {t("sidechat.empty")}
            </p>
          ) : (
            blocks.map((b) => (
              <div
                key={b.id}
                className={
                  b.role === "user"
                    ? "ml-6 rounded-xl border border-border bg-secondary px-3 py-2 text-xs text-foreground"
                    : "mr-4 rounded-xl border border-border bg-card px-3 py-2 text-xs leading-relaxed text-foreground"
                }
              >
                {b.content}
              </div>
            ))
          )}
        </div>
      </ScrollArea>
      <SideChatComposerForm />
    </div>
  );
}
