import { useId, type ComponentType } from "react";
import { Cpu, Terminal } from "lucide-react";
import { SolirLogoMark } from "./SolirLogoMark";
import {
  ANTIGRAVITY_CORE_PATH,
  ANTIGRAVITY_DELTA_PATH,
  CLAUDE_PATH,
  DEEPSEEK_PATH,
  GEMINI_PATH,
  GROK_PATH,
  OPENAI_PATH,
  QWEN_PATH,
} from "./settings/modelBrandPaths";

export const FALLBACK_CLI_NAMES: Readonly<Record<string, string>> = {
  claude: "Claude Code",
  codex: "Codex CLI",
  agy: "Antigravity CLI",
  gemini: "Gemini CLI",
  qwen: "Qwen Code",
  pi: "Pi Runtime",
  dsh: "DeepSeek Harness",
  opencode: "OpenCode",
  grok: "Grok Build",
  auto: "Auto Router",
};

export function resolveCliDisplayName(id: string, name?: string): string {
  const key = id.trim().toLowerCase();
  const trimmedName = (name ?? "").trim();
  if (trimmedName && trimmedName.toLowerCase() !== key) return trimmedName;
  const fallback = FALLBACK_CLI_NAMES[key];
  if (fallback) return fallback;
  if (trimmedName) return trimmedName;
  return id;
}

type CliIconProps = { readonly className: string };

function ClaudeCliIcon({ className }: CliIconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <path d={CLAUDE_PATH} fill="#D97757" />
    </svg>
  );
}

function CodexCliIcon({ className }: CliIconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} fill="currentColor" aria-hidden="true">
      <path d={OPENAI_PATH} fillRule="evenodd" />
    </svg>
  );
}

function AntigravityCliIcon({ className }: CliIconProps) {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <defs>
        <linearGradient id={uid} gradientUnits="userSpaceOnUse" x1="4" y1="3" x2="20" y2="21">
          <stop offset="0%" stopColor="#4285F4" />
          <stop offset="52%" stopColor="#6D5DF6" />
          <stop offset="100%" stopColor="#22D3EE" />
        </linearGradient>
      </defs>
      <path d={ANTIGRAVITY_DELTA_PATH} fill={`url(#${uid})`} />
      <path d={ANTIGRAVITY_CORE_PATH} fill="#FFFFFF" fillOpacity="0.92" />
    </svg>
  );
}

function GeminiCliIcon({ className }: CliIconProps) {
  const uid = useId();
  const g0 = `${uid}-g0`;
  const g1 = `${uid}-g1`;
  const g2 = `${uid}-g2`;
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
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

function QwenCliIcon({ className }: CliIconProps) {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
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

function PiCliIcon({ className }: CliIconProps) {
  const uid = useId();
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <defs>
        <linearGradient id={uid} x1="2" y1="2" x2="22" y2="22" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#2563EB" />
          <stop offset="100%" stopColor="#3B82F6" />
        </linearGradient>
      </defs>
      <rect x="2" y="2" width="20" height="20" rx="5.5" fill={`url(#${uid})`} />
      <path
        d="M6.5 8.2 L17.5 8.2 M9.6 8.2 L8.8 16.5 M14.5 8.2 Q14.4 15.2 16.3 16.5"
        stroke="#FFFFFF"
        strokeWidth="2.1"
        strokeLinecap="round"
        strokeLinejoin="round"
        fill="none"
      />
    </svg>
  );
}

function DeepSeekCliIcon({ className }: CliIconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <path d={DEEPSEEK_PATH} fill="#4D6BFE" />
    </svg>
  );
}

function GrokCliIcon({ className }: CliIconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} fill="currentColor" aria-hidden="true">
      <path d={GROK_PATH} fillRule="evenodd" />
    </svg>
  );
}

function OpenCodeCliIcon({ className }: CliIconProps) {
  return <Terminal className={className} aria-hidden="true" />;
}

function AutoRouterCliIcon({ className }: CliIconProps) {
  return <SolirLogoMark className={className} />;
}

function GenericCliIcon({ className }: CliIconProps) {
  return <Cpu className={className} aria-hidden="true" />;
}

const CLI_ICON_MAP: Readonly<Record<string, ComponentType<CliIconProps>>> = {
  claude: ClaudeCliIcon,
  codex: CodexCliIcon,
  agy: AntigravityCliIcon,
  antigravity: AntigravityCliIcon,
  gemini: GeminiCliIcon,
  qwen: QwenCliIcon,
  pi: PiCliIcon,
  dsh: DeepSeekCliIcon,
  deepseek: DeepSeekCliIcon,
  grok: GrokCliIcon,
  opencode: OpenCodeCliIcon,
  auto: AutoRouterCliIcon,
};

export function CliBrandIcon({
  cliId,
  className = "size-3.5 shrink-0",
}: {
  readonly cliId: string;
  readonly className?: string;
}) {
  const normalized = cliId.trim().toLowerCase();
  const Icon = CLI_ICON_MAP[normalized] ?? GenericCliIcon;
  return (
    <span className="inline-flex shrink-0 items-center justify-center" data-cli-icon={normalized}>
      <Icon className={className} />
    </span>
  );
}
