import { useRef, type ChangeEvent } from "react";
import { Lock, Paperclip, Sparkles, X } from "lucide-react";
import { isSessionCliLocked } from "@solir/stave";
import type { CLIRuntimeInfo } from "@solir/protocol";
import { useI18n } from "../i18n";
import { useDispatch, useSlice } from "../primitives/StaveContext";
import { CliBrandIcon, resolveCliDisplayName } from "./CliBrandIcon";
import { ComposerMaasSwitch } from "./ComposerMaasSwitch";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./ui/select";

const DEFAULT_VALUE = "__default__";

function extractBase64Payload(result: string | ArrayBuffer | null): string {
  if (typeof result !== "string") return "";
  const idx = result.indexOf(",");
  if (idx < 0) return "";
  return result.slice(idx + 1);
}

function readFileAsBase64(file: File, onDone: (base64: string) => void): void {
  const reader = new FileReader();
  reader.addEventListener("load", () => {
    onDone(extractBase64Payload(reader.result));
  });
  reader.readAsDataURL(file);
}

export function AttachmentPills() {
  const dispatch = useDispatch();
  const attachments = useSlice((s) => s.composerAttachments);
  if (attachments.length === 0) return null;

  return (
    <div className="flex flex-wrap items-center gap-1.5 pb-1">
      {attachments.map((item) => (
        <span
          key={item}
          className="inline-flex items-center gap-1 rounded-full border border-border bg-secondary/75 px-2.5 py-0.5 font-mono text-[11px] text-foreground"
        >
          <Paperclip className="size-3 text-primary" />
          <span className="max-w-[200px] truncate">{item}</span>
          <button
            type="button"
            aria-label={`Remove ${item}`}
            onClick={() => void dispatch({ kind: "composer.removeAttachment", path: item })}
            className="cursor-pointer rounded-full p-0.5 text-muted-foreground hover:text-foreground"
          >
            <X className="size-2.5" />
          </button>
        </span>
      ))}
    </div>
  );
}

export function AttachmentUploadButton() {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const inputRef = useRef<HTMLInputElement | null>(null);

  const handleChange = (e: ChangeEvent<HTMLInputElement>) => {
    const list = e.target.files;
    if (!list) return;
    for (const file of Array.from(list)) {
      readFileAsBase64(file, (contentBase64) => {
        if (!contentBase64) return;
        void dispatch({
          kind: "composer.uploadAttachment",
          filename: file.name,
          contentBase64,
        });
      });
    }
    e.target.value = "";
  };

  return (
    <>
      <input
        ref={inputRef}
        type="file"
        multiple
        className="hidden"
        aria-label={t("composer.attachTooltip")}
        onChange={handleChange}
      />
      <button
        type="button"
        aria-label={t("composer.attachTooltip")}
        title={t("composer.attachTooltip")}
        onClick={() => inputRef.current?.click()}
        className="inline-flex size-7 cursor-pointer items-center justify-center rounded-lg border border-border bg-card/80 text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
      >
        <Paperclip className="size-3.5" />
      </button>
    </>
  );
}

function resolveActiveEfforts(
  activeCli: CLIRuntimeInfo | undefined,
  model: string
): readonly string[] {
  if (!activeCli) return [];
  const activeModel = model || activeCli.defaultModel;
  if (Object.hasOwn(activeCli.modelEffortLevels, activeModel)) {
    return activeCli.modelEffortLevels[activeModel] ?? [];
  }
  return activeCli.effortLevels;
}

function resolveCliOptions(
  clis: readonly CLIRuntimeInfo[],
  selectedCli: string
): ReadonlyArray<{ readonly id: string; readonly name: string }> {
  if (clis.length > 0) {
    return clis.map((c) => ({ id: c.id, name: resolveCliDisplayName(c.id, c.name) }));
  }
  return [{ id: selectedCli, name: resolveCliDisplayName(selectedCli) }];
}

function formatDefaultLabel(defaultWord: string, value: string | undefined): string {
  if (value) return `${defaultWord} (${value})`;
  return defaultWord;
}

function unwrapDefaultValue(val: string): string {
  if (val === DEFAULT_VALUE) return "";
  return val;
}

function CliSelect() {
  const { t } = useI18n();
  const dispatch = useDispatch();
  const clis = useSlice((s) => s.clis);
  const selectedCli = useSlice((s) => s.selectedCli);
  const cliLocked = useSlice(isSessionCliLocked);
  const options = resolveCliOptions(clis, selectedCli);
  const activeOption = options.find((o) => o.id === selectedCli);
  const activeLabel = activeOption?.name ?? resolveCliDisplayName(selectedCli);

  if (cliLocked) {
    return (
      <span
        data-cli-locked="true"
        aria-label={t("composer.selectRuntimeAria")}
        className="inline-flex h-7 items-center gap-1.5 rounded-lg border border-border bg-card/65 px-2.5 text-xs font-medium text-foreground"
      >
        <CliBrandIcon cliId={selectedCli} className="size-3.5 shrink-0" />
        <span>{activeLabel}</span>
        <Lock className="size-3 text-muted-foreground" aria-hidden="true" />
      </span>
    );
  }

  return (
    <Select
      value={selectedCli}
      onValueChange={(value) => void dispatch({ kind: "nav.setCli", cli: value })}
    >
      <SelectTrigger aria-label={t("composer.selectRuntimeAria")} className="h-7 gap-1.5">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((opt) => (
          <SelectItem key={opt.id} value={opt.id}>
            <span className="inline-flex items-center gap-1.5">
              <CliBrandIcon cliId={opt.id} className="size-3.5 shrink-0" />
              <span>{opt.name}</span>
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function ModelSelect({ activeCli }: { activeCli: CLIRuntimeInfo | undefined }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const selectedModel = useSlice((s) => s.selectedModel);
  const models = activeCli?.models ?? [];
  if (models.length === 0) return null;

  const defaultLabel = formatDefaultLabel(t("composer.default"), activeCli?.defaultModel);
  return (
    <Select
      value={selectedModel || DEFAULT_VALUE}
      onValueChange={(val) =>
        void dispatch({ kind: "nav.setModel", model: unwrapDefaultValue(val) })
      }
    >
      <SelectTrigger
        aria-label={t("composer.selectModelAria")}
        className="h-7 max-w-[180px] gap-1.5"
      >
        <Sparkles className="size-3 shrink-0 text-primary" />
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={DEFAULT_VALUE}>{defaultLabel}</SelectItem>
        {models.map((m) => (
          <SelectItem key={m} value={m}>
            {m}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function EffortSelect({ activeCli }: { activeCli: CLIRuntimeInfo | undefined }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const selectedModel = useSlice((s) => s.selectedModel);
  const selectedEffort = useSlice((s) => s.selectedEffort);
  const efforts = resolveActiveEfforts(activeCli, selectedModel);
  if (efforts.length === 0) return null;

  let defaultEffort: string | undefined;
  if (activeCli?.defaultEffort && efforts.includes(activeCli.defaultEffort)) {
    defaultEffort = activeCli.defaultEffort;
  }
  const defaultLabel = formatDefaultLabel(t("composer.default"), defaultEffort);
  return (
    <Select
      value={selectedEffort || DEFAULT_VALUE}
      onValueChange={(val) =>
        void dispatch({ kind: "nav.setEffort", effort: unwrapDefaultValue(val) })
      }
    >
      <SelectTrigger aria-label={t("composer.selectEffortAria")} className="h-7 gap-1">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={DEFAULT_VALUE}>{defaultLabel}</SelectItem>
        {efforts.map((lvl) => (
          <SelectItem key={lvl} value={lvl}>
            {lvl}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function ComposerEngineControls() {
  const clis = useSlice((s) => s.clis);
  const selectedCli = useSlice((s) => s.selectedCli);
  const activeCli = clis.find((c) => c.id === selectedCli);

  return (
    <>
      <CliSelect />
      <ComposerMaasSwitch activeCli={activeCli} />
      <ModelSelect activeCli={activeCli} />
      <EffortSelect activeCli={activeCli} />
    </>
  );
}
