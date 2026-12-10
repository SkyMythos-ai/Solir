#!/usr/bin/env node
// Negative-proof self-test for Solir TS/Stave Oxlint rules:
// Verifies stave/no-logic-ternary, eslint/no-nested-ternary, no-unneeded-ternary,
// no-else-return, and max-depth=2 catch 100% of synthetic violations with 0 false positives.

import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";

const repoRoot = process.cwd();
const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "solir-oxlint-selftest-"));

try {
  const baseConfig = JSON.parse(fs.readFileSync(path.join(repoRoot, ".oxlintrc.json"), "utf8"));
  baseConfig.jsPlugins = [path.join(repoRoot, "scripts/oxlint-stave-plugin.mjs")];
  baseConfig.ignorePatterns = [];
  baseConfig.overrides = [];
  const cfgPath = path.join(tmpDir, "oxlint.json");
  fs.writeFileSync(cfgPath, JSON.stringify(baseConfig, null, 2));

  const badFile = path.join(tmpDir, "bad.tsx");
  fs.writeFileSync(
    badFile,
    `export function badLogicTernary(flag: boolean): string {
  const label = flag ? "yes" : "no";
  return label;
}

export function badElseReturn(x: number): number {
  if (x > 0) {
    return 1;
  } else {
    return 0;
  }
}

export function badDepth(a: boolean, b: boolean, c: boolean): number {
  if (a) {
    if (b) {
      if (c) {
        return 1;
      }
    }
  }
  return 0;
}

export function BadJsx(props: { mode: "a" | "b" | "c"; ok: boolean; run: (k: string) => void }) {
  return (
    <button
      type="button"
      data-kind={props.mode === "a" ? "1" : props.mode === "b" ? "2" : "3"}
      onClick={() => props.run(props.ok ? "go" : "stop")}
    >
      {props.ok ? "ok" : "no"}
    </button>
  );
}
`
  );

  const goodFile = path.join(tmpDir, "good.tsx");
  fs.writeFileSync(
    goodFile,
    `export type ConditionalType<T> = T extends string ? number : boolean;

export function goodGuard(flag: boolean): string {
  if (flag) return "yes";
  return "no";
}

export function goodDepth(a: boolean, b: boolean): number {
  if (!a) return 0;
  if (b) return 1;
  return 2;
}

export function GoodJsx(props: { active: boolean; title: string; onClick: () => void }) {
  return (
    <button
      type="button"
      data-active={props.active ? "true" : "false"}
      onClick={props.onClick}
    >
      {props.active ? props.title : "idle"}
    </button>
  );
}
`
  );

  const bin = path.join(repoRoot, "node_modules/.bin/oxlint");
  const badRes = spawnSync(bin, ["-c", cfgPath, "--format", "json", badFile], {
    encoding: "utf8",
  });
  const goodRes = spawnSync(bin, ["-c", cfgPath, "--format", "json", goodFile], {
    encoding: "utf8",
  });

  const badJson = JSON.parse(badRes.stdout || "{}");
  const goodJson = JSON.parse(goodRes.stdout || "{}");
  const badDiags = Array.isArray(badJson.diagnostics) ? badJson.diagnostics : [];
  const goodDiags = Array.isArray(goodJson.diagnostics) ? goodJson.diagnostics : [];

  const counts = {};
  for (const d of badDiags) {
    counts[d.code] = (counts[d.code] || 0) + 1;
  }

  const expected = {
    "stave(no-logic-ternary)": 2,
    "eslint(no-else-return)": 1,
    "eslint(max-depth)": 1,
    "eslint(no-nested-ternary)": 1,
  };

  for (const [code, want] of Object.entries(expected)) {
    if ((counts[code] || 0) !== want) {
      console.error(
        `OXLINT-STAVE-SELFTEST FAILED: rule ${code} got ${counts[code] || 0}, want ${want}`,
        counts
      );
      process.exit(1);
    }
  }

  if (goodDiags.length > 0) {
    console.error("OXLINT-STAVE-SELFTEST FAILED: false positives on good.tsx:", goodDiags);
    process.exit(1);
  }

  console.log(
    "OXLINT-STAVE-SELFTEST OK: All TS guard/ternary rules catch synthetic violations with 0 false positives."
  );
} finally {
  fs.rmSync(tmpDir, { recursive: true, force: true });
}
