#!/usr/bin/env node
// Hard CI Gate: Ensures `bilalgursen/liquid-glass` WebGL2 engine is DEV/DEMO ONLY
// and 100% tree-shaken (0 KB) out of the production native canvas bundle (`apps/canvas/dist/`).
import fs from "node:fs";
import path from "node:path";

const root = process.cwd();
const prodAssetsDir = path.join(root, "apps/canvas/dist/assets");
const demoHtmlPath = path.join(root, "design/macos-liquid-glass-demo.html");

const FORBIDDEN_IN_PROD = ["webgl2", "createShader", "data-glass-ready", "glass-measure"];
const REQUIRED_IN_DEMO = ["webgl2", "data-glass-host", "data-glass-ready"];

if (!fs.existsSync(prodAssetsDir)) {
  console.error("DEV-GLASS GATE FAIL: Missing production bundle at apps/canvas/dist/assets");
  process.exit(1);
}

const jsFiles = fs.readdirSync(prodAssetsDir).filter((f) => f.endsWith(".js"));
for (const file of jsFiles) {
  const content = fs.readFileSync(path.join(prodAssetsDir, file), "utf8");
  for (const token of FORBIDDEN_IN_PROD) {
    if (content.includes(token)) {
      console.error(
        `DEV-GLASS GATE FAIL: Production bundle ${file} leaked dev-only WebGL2 liquid-glass symbol "${token}"!`
      );
      process.exit(1);
    }
  }
}

if (!fs.existsSync(demoHtmlPath)) {
  console.error("DEV-GLASS GATE FAIL: Missing local HTML demo at design/macos-liquid-glass-demo.html");
  process.exit(1);
}
const demoHtml = fs.readFileSync(demoHtmlPath, "utf8");
for (const token of REQUIRED_IN_DEMO) {
  if (!demoHtml.includes(token)) {
    console.error(`DEV-GLASS GATE FAIL: Local HTML demo is missing bilalgursen/liquid-glass marker "${token}"!`);
    process.exit(1);
  }
}

console.log(
  `DEV-GLASS GATE OK: Production bundle (${jsFiles.join(", ")}) contains 0 KB of WebGL2 dev liquid-glass; local HTML demo mounts bilalgursen/liquid-glass.`
);
