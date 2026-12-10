import { useId, type ReactElement } from "react";
import { Cpu } from "lucide-react";
import {
  CLAUDE_PATH,
  DEEPSEEK_PATH,
  detectModelBrand,
  DOUBAO_SEGMENTS,
  GEMINI_PATH,
  GROK_PATH,
  KIMI_PATHS,
  MINIMAX_PATH,
  OPENAI_PATH,
  QWEN_PATH,
  SKYMYTHOS_WING_PATH,
  ZAI_PATH,
  type ModelBrandId,
} from "./modelBrandPaths";

function GeminiIcon() {
  const uid = useId();
  const g0 = `${uid}-g0`;
  const g1 = `${uid}-g1`;
  const g2 = `${uid}-g2`;
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <path d={GEMINI_PATH} fill="#3186FF" />
      <path d={GEMINI_PATH} fill={`url(#${g0})`} />
      <path d={GEMINI_PATH} fill={`url(#${g1})`} />
      <path d={GEMINI_PATH} fill={`url(#${g2})`} />
      <defs>
        <linearGradient id={g0} gradientUnits="userSpaceOnUse" x1="7" x2="11" y1="15.5" y2="12">
          <stop stopColor="#08B962" />
          <stop offset="1" stopColor="#08B962" stopOpacity="0" />
        </linearGradient>
        <linearGradient id={g1} gradientUnits="userSpaceOnUse" x1="8" x2="11.5" y1="5.5" y2="11">
          <stop stopColor="#F94543" />
          <stop offset="1" stopColor="#F94543" stopOpacity="0" />
        </linearGradient>
        <linearGradient id={g2} gradientUnits="userSpaceOnUse" x1="3.5" x2="17.5" y1="13.5" y2="12">
          <stop stopColor="#FABC12" />
          <stop offset=".46" stopColor="#FABC12" stopOpacity="0" />
        </linearGradient>
      </defs>
    </svg>
  );
}

function QwenIcon() {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <defs>
        <linearGradient id={uid} x1="0%" x2="100%" y1="0%" y2="0%">
          <stop offset="0%" stopColor="#6336E7" />
          <stop offset="100%" stopColor="#6F69F7" />
        </linearGradient>
      </defs>
      <path d={QWEN_PATH} fill={`url(#${uid})`} />
    </svg>
  );
}

function MinimaxIcon() {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <defs>
        <linearGradient id={uid} x1="0%" x2="100%" y1="50%" y2="50%">
          <stop offset="0%" stopColor="#E2167E" />
          <stop offset="100%" stopColor="#FE603C" />
        </linearGradient>
      </defs>
      <path d={MINIMAX_PATH} fill={`url(#${uid})`} />
    </svg>
  );
}

function ApigoIcon() {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <defs>
        <linearGradient id={uid} x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stopColor="#6366F1" />
          <stop offset="100%" stopColor="#22D3EE" />
        </linearGradient>
      </defs>
      <circle cx="12" cy="12" r="9.5" fill={`url(#${uid})`} opacity="0.18" />
      <path
        d="M12 5.2L17.6 17h-2.5l-1.15-2.6h-3.9L8.9 17H6.4L12 5.2zm0 4.3l-1.2 2.7h2.4L12 9.5z"
        fill={`url(#${uid})`}
      />
    </svg>
  );
}

export function SkyMythosWingIcon({
  className = "size-4 text-primary",
}: {
  readonly className?: string;
}) {
  return (
    <svg viewBox="0 0 256 306" className={className} fill="currentColor" aria-hidden="true">
      <path d={SKYMYTHOS_WING_PATH} />
    </svg>
  );
}

const BRAND_RENDERERS: Record<ModelBrandId, () => ReactElement> = {
  claude: () => (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <path d={CLAUDE_PATH} fill="#D97757" />
    </svg>
  ),
  deepseek: () => (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <path d={DEEPSEEK_PATH} fill="#4D6BFE" />
    </svg>
  ),
  openai: () => (
    <svg
      viewBox="0 0 24 24"
      className="size-4 text-foreground"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d={OPENAI_PATH} fillRule="evenodd" />
    </svg>
  ),
  gemini: () => <GeminiIcon />,
  qwen: () => <QwenIcon />,
  grok: () => (
    <svg
      viewBox="0 0 24 24"
      className="size-4 text-foreground"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d={GROK_PATH} fillRule="evenodd" />
    </svg>
  ),
  kimi: () => (
    <svg
      viewBox="0 0 24 24"
      className="size-4 text-foreground"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d={KIMI_PATHS[0]} />
      <path d={KIMI_PATHS[1]} />
    </svg>
  ),
  minimax: () => <MinimaxIcon />,
  doubao: () => (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      {DOUBAO_SEGMENTS.map((seg, i) => (
        <path key={i} d={seg.d} fill={seg.fill} />
      ))}
    </svg>
  ),
  zai: () => (
    <svg
      viewBox="0 0 24 24"
      className="size-4 text-foreground"
      fill="currentColor"
      aria-hidden="true"
    >
      <path d={ZAI_PATH} />
    </svg>
  ),
  apigo: () => <ApigoIcon />,
  skymythos: () => <SkyMythosWingIcon className="size-4 text-primary" />,
  generic: () => <Cpu className="size-4 text-muted-foreground" />,
};

export function ModelBrandIcon(props: { readonly modelId: string; readonly ownedBy?: string }) {
  const brand = detectModelBrand(props.modelId, props.ownedBy);
  return (
    <span className="flex size-7 shrink-0 items-center justify-center rounded-lg border border-border bg-secondary/50">
      {BRAND_RENDERERS[brand]()}
    </span>
  );
}
