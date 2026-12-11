import type { CLIRuntimeInfo, ToolEntrySummary } from "@solir/protocol";

export function syncClisFromTools(
  clis: readonly CLIRuntimeInfo[],
  tools: readonly ToolEntrySummary[]
): readonly CLIRuntimeInfo[] {
  if (clis.length === 0 || tools.length === 0) return clis;
  const byId = new Map(tools.map((t) => [t.id, t]));
  return clis.map((cli) => {
    const tool = byId.get(cli.id);
    if (!tool) return cli;
    return {
      ...cli,
      found: tool.installed,
      path: tool.binaryPath,
      ver: tool.version,
    };
  });
}
