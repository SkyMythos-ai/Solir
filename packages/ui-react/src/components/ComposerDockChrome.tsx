import { ArrowUp, Sparkles, Square } from "lucide-react";
import { useI18n } from "../i18n";
import { useDispatch } from "../primitives/StaveContext";
import { AttachmentUploadButton, ComposerEngineControls } from "./ComposerControls";
import { cn } from "../lib/utils";

function ComposerActionButton({
  isStreaming,
  canSend,
}: {
  isStreaming: boolean;
  canSend: boolean;
}) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  if (isStreaming) {
    return (
      <button
        type="button"
        onClick={() => void dispatch({ kind: "chat.stop" })}
        aria-label={t("composer.stop")}
        className="inline-flex size-8 cursor-pointer items-center justify-center rounded-full bg-destructive text-white shadow-sm transition-all hover:brightness-95 active:scale-95"
      >
        <Square className="size-3.5 fill-current" />
      </button>
    );
  }
  return (
    <button
      type="submit"
      disabled={!canSend}
      aria-label={t("composer.send")}
      className={cn(
        "inline-flex size-8 items-center justify-center rounded-full transition-all cursor-pointer",
        canSend
          ? "bg-primary text-primary-foreground shadow-sm hover:brightness-95 active:scale-95"
          : "cursor-not-allowed bg-secondary text-muted-foreground"
      )}
    >
      <ArrowUp className="size-4" />
    </button>
  );
}

export function ComposerToolbar({
  canSend,
  isStreaming,
}: {
  canSend: boolean;
  isStreaming: boolean;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <AttachmentUploadButton />
        <ComposerEngineControls />
      </div>
      <div className="flex items-center gap-2">
        <span className="hidden items-center gap-1 text-[11px] text-muted-foreground sm:inline-flex">
          <Sparkles className="size-3 text-primary" />
          <span>Solir</span>
        </span>
        <ComposerActionButton isStreaming={isStreaming} canSend={canSend} />
      </div>
    </div>
  );
}
