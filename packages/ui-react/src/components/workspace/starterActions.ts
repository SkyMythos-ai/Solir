import type { ComponentType } from "react";
import { Bug, GitCompareArrows, Layers, ListChecks } from "lucide-react";
import type { MessageKey } from "../../i18n";

export interface StarterAction {
  readonly id: string;
  readonly icon: ComponentType<{ className?: string }>;
  readonly titleKey: MessageKey;
  readonly descKey: MessageKey;
  readonly buildPrompt: (isZh: boolean, projectName?: string) => string;
}

function pickPrompt(projectName: string | undefined, withProject: string, withoutProject: string) {
  if (projectName) return withProject;
  return withoutProject;
}

export const STARTER_ACTIONS: readonly StarterAction[] = [
  {
    id: "map-architecture",
    icon: Layers,
    titleKey: "starter.arch.title",
    descKey: "starter.arch.desc",
    buildPrompt: (isZh, projectName) => {
      if (isZh) {
        return pickPrompt(
          projectName,
          `梳理工作区 ${projectName} 的整体代码架构：列出主入口、核心模块与关键数据流向。`,
          "梳理当前代码库架构：定位主入口、核心模块以及关键抽象。"
        );
      }
      return pickPrompt(
        projectName,
        `Map the repository architecture of ${projectName}: identify main entry points, core modules, and data flow.`,
        "Map the architecture of the current codebase: identify entry points, core modules, and key abstractions."
      );
    },
  },
  {
    id: "review-diff",
    icon: GitCompareArrows,
    titleKey: "starter.diff.title",
    descKey: "starter.diff.desc",
    buildPrompt: (isZh, projectName) => {
      if (isZh) {
        return pickPrompt(
          projectName,
          `检查 ${projectName} 当前未提交的代码变更，总结改动内容并指出潜在回归风险。`,
          "审查当前 Git 未提交变更，总结主要改动并指出潜在风险。"
        );
      }
      return pickPrompt(
        projectName,
        `Inspect current uncommitted changes in ${projectName}, summarize what changed, and flag any correctness or regression risks.`,
        "Inspect current uncommitted git changes, summarize modifications, and highlight potential risks."
      );
    },
  },
  {
    id: "debug-issue",
    icon: Bug,
    titleKey: "starter.debug.title",
    descKey: "starter.debug.desc",
    buildPrompt: (isZh, projectName) => {
      if (isZh) {
        return pickPrompt(
          projectName,
          `协助排查 ${projectName} 的运行问题：结合近期日志与失败堆栈定位根因，并给出最小修复方案。`,
          "协助排查工程故障：梳理现象、定位根因并给出最小可验证修复方案。"
        );
      }
      return pickPrompt(
        projectName,
        `Help isolate and diagnose a bug in ${projectName}: inspect recent logs/failures, pinpoint root cause, and suggest a minimal verified fix.`,
        "Help diagnose an engineering bug: walk through symptoms, isolate the root cause, and propose a minimal fix."
      );
    },
  },
  {
    id: "plan-change",
    icon: ListChecks,
    titleKey: "starter.plan.title",
    descKey: "starter.plan.desc",
    buildPrompt: (isZh, projectName) => {
      if (isZh) {
        return pickPrompt(
          projectName,
          `为 ${projectName} 制定一份分步实施与测试验证计划，修改代码前先对齐方案。`,
          "在改代码前先制定清晰的步骤规划、涉及文件清单与验证方式。"
        );
      }
      return pickPrompt(
        projectName,
        `Draft a crisp step-by-step implementation and verification plan for ${projectName} before modifying files.`,
        "Outline a step-by-step implementation and test verification plan before editing code."
      );
    },
  },
];
