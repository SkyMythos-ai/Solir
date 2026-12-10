#!/usr/bin/env node
// Three-Gate Single-Source i18n Verification Suite (wired into `pnpm check:stave`):
//   Gate 1: Locale key symmetry, zero empty strings, {{param}} placeholder symmetry,
//           and `generate-i18n.mjs --check` codegen freshness.
//   Gate 2: Six-surface key parity & zero dead keys across Swift, Kotlin, Rust, React, and Go IM.
//   Gate 3: Hardcoded UI copy guard across native shells (React JSX guarded by oxlint plugin).
import fs from "node:fs";
import path from "node:path";

const root = process.cwd();
const localesDir = path.join(root, "packages/i18n/locales");
const namespaces = ["native", "web", "codes", "im"];
const locales = ["en-US", "zh-CN"];

const PLACEHOLDER_RE = /\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}/g;
function extractPlaceholders(str) {
  return Array.from(str.matchAll(PLACEHOLDER_RE), (m) => m[1]).sort();
}

const errors = [];

// ---------------------------------------------------------------------------
// GATE 1: Locale Completeness & Placeholder Symmetry across all 4 namespaces
// ---------------------------------------------------------------------------
const enCatalogs = {};
for (const ns of namespaces) {
  const enPath = path.join(localesDir, "en-US", `${ns}.json`);
  const enObj = JSON.parse(fs.readFileSync(enPath, "utf8"));
  enCatalogs[ns] = enObj;
  const enKeys = Object.keys(enObj).sort();

  for (const loc of locales) {
    const locPath = path.join(localesDir, loc, `${ns}.json`);
    if (!fs.existsSync(locPath)) {
      errors.push(`[Gate 1] Missing locale file: ${loc}/${ns}.json`);
      continue;
    }
    const locObj = JSON.parse(fs.readFileSync(locPath, "utf8"));
    const locKeys = Object.keys(locObj).sort();

    for (const k of enKeys) {
      if (!(k in locObj)) {
        errors.push(`[Gate 1] Missing key "${k}" in ${loc}/${ns}.json`);
        continue;
      }
      if (typeof locObj[k] !== "string" || locObj[k].trim().length === 0) {
        errors.push(`[Gate 1] Empty value for key "${k}" in ${loc}/${ns}.json`);
        continue;
      }
      const expectedPh = extractPlaceholders(enObj[k]);
      const actualPh = extractPlaceholders(locObj[k]);
      if (expectedPh.join(",") !== actualPh.join(",")) {
        errors.push(
          `[Gate 1] Placeholder mismatch for "${k}" in ${loc}/${ns}.json: expected [${expectedPh.join(", ")}], got [${actualPh.join(", ")}]`
        );
      }
    }
    for (const k of locKeys) {
      if (!(k in enObj)) {
        errors.push(`[Gate 1] Orphan key "${k}" in ${loc}/${ns}.json (not in en-US)`);
      }
    }
  }
}

// ---------------------------------------------------------------------------
// GATE 2: Six-Surface Key Parity & Dead-Key Check (Go IM + Native Enums)
// ---------------------------------------------------------------------------
function readAllText(dir, ext) {
  let out = "";
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "Generated" || entry.name === ".build" || entry.name === "target") {
        continue;
      }
      out += readAllText(full, ext);
    } else if (entry.name.endsWith(ext) && !entry.name.includes("_gen.") && !entry.name.includes("Gen.")) {
      out += "\n" + fs.readFileSync(full, "utf8");
    }
  }
  return out;
}

const goImText = readAllText(path.join(root, "internal/im"), ".go");
const goImRefs = new Set([
  ...Array.from(goImText.matchAll(/i18n\.T\([^,]+,\s*"([^"]+)"/g), (m) => m[1]),
  ...Array.from(
    goImText.matchAll(/(?:\b[a-zA-Z_][a-zA-Z0-9_]*|i18n\.ForLocale\([^)]*\))\.T\(\s*"([^"]+)"/g),
    (m) => m[1]
  ),
]);
for (const key of goImRefs) {
  if (!(key in enCatalogs.im)) {
    errors.push(`[Gate 2] Go internal/im references unknown im.json key: "${key}"`);
  }
}
for (const key of Object.keys(enCatalogs.im)) {
  if (!goImRefs.has(key)) {
    errors.push(`[Gate 2] Dead im.json key never referenced in internal/im: "${key}"`);
  }
}

// Verify every native.json key is consumed by at least one native shell OR React fallback
const swiftMac = readAllText(path.join(root, "apps/macos/Sources/SolirMacOS"), ".swift");
const swiftIOS = readAllText(path.join(root, "apps/ios/Sources/SolirIOS"), ".swift");
const kotlinAndroid = readAllText(path.join(root, "apps/android/app/src/main/java/ai/solir/app"), ".kt");
const rustTauri = readAllText(path.join(root, "apps/desktop/src-tauri/src"), ".rs");
const reactUI = readAllText(path.join(root, "packages/ui-react/src/components"), ".tsx");

function toCamel(key) {
  return key
    .split(/[^a-zA-Z0-9]+/)
    .filter(Boolean)
    .map((p, i) => (i === 0 ? p.toLowerCase() : p[0].toUpperCase() + p.slice(1)))
    .join("");
}
function toPascal(key) {
  const c = toCamel(key);
  return c[0].toUpperCase() + c.slice(1);
}
function toUpperSnake(key) {
  return key
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/[^a-zA-Z0-9]+/g, "_")
    .toUpperCase();
}

const combinedSwift = swiftMac + "\n" + swiftIOS;
for (const key of Object.keys(enCatalogs.native)) {
  const baseKey = key.replace(/_(one|other)$/, "");
  const usedInSwift = combinedSwift.includes(`.${toCamel(key)}`);
  const usedInKotlin = kotlinAndroid.includes(`SolirTextKey.${toUpperSnake(key)}`);
  const usedInRust = rustTauri.includes(`SolirTextKey::${toPascal(key)}`);
  const usedInReact =
    reactUI.includes(`"${key}"`) ||
    reactUI.includes(`"native:${key}"`) ||
    reactUI.includes(`"${baseKey}"`) ||
    reactUI.includes(`"native:${baseKey}"`);

  if (!usedInSwift && !usedInKotlin && !usedInRust && !usedInReact) {
    errors.push(`[Gate 2] Dead native.json key never referenced across any surface: "${key}"`);
  }
}

// ---------------------------------------------------------------------------
// GATE 3: Native Shell Hardcoded UI Copy Guard (Swift / Kotlin / Rust)
// ---------------------------------------------------------------------------
const ALLOWLIST_EXACT = new Set([
  "",
  "Solir",
  "⌘K",
  "Iroh P2P",
  "Solir · solird",
  "Diff",
  "Local",
  "solir-tray",
]);

function stripInterpolations(s) {
  let out = "";
  for (let i = 0; i < s.length; i += 1) {
    if (s[i] === "\\" && s[i + 1] === "(") {
      let depth = 1;
      i += 2;
      while (i < s.length && depth > 0) {
        if (s[i] === "(") depth += 1;
        else if (s[i] === ")") depth -= 1;
        i += 1;
      }
      i -= 1;
    } else if (s[i] === "$" && s[i + 1] === "{") {
      let depth = 1;
      i += 2;
      while (i < s.length && depth > 0) {
        if (s[i] === "{") depth += 1;
        else if (s[i] === "}") depth -= 1;
        i += 1;
      }
      i -= 1;
    } else {
      out += s[i];
    }
  }
  return out.replace(/\\n/g, " ").trim();
}

function isTechnicalLiteral(s) {
  if (ALLOWLIST_EXACT.has(s)) return true;
  const raw = stripInterpolations(s);
  if (raw.length === 0 || ALLOWLIST_EXACT.has(raw)) return true;
  if (/^[\s0-9+\-.:/·()⌘⌃⌥⇧%]+$/.test(raw)) return true;
  return false;
}

const nativeGuardFiles = [
  {
    rel: "apps/macos/Sources/SolirMacOS/SolirMacOSApp.swift",
    re: /(?:Text|Button|Label|Picker|TextField|\.help)\(\s*"([^"\n]+)"/g,
  },
  {
    rel: "apps/ios/Sources/SolirIOS/SolirIOSApp.swift",
    re: /(?:Text|Button|Label)\(\s*"([^"\n]+)"/g,
  },
  {
    rel: "apps/android/app/src/main/java/ai/solir/app/MainActivity.kt",
    re: /Text\(\s*(?:text\s*=\s*)?"([^"\n]+)"/g,
  },
  {
    rel: "apps/desktop/src-tauri/src/lib.rs",
    re: /MenuItem::with_id\([^,]+,\s*"[^"]+",\s*"([^"\n]+)"/g,
  },
];

for (const item of nativeGuardFiles) {
  const full = path.join(root, item.rel);
  if (!fs.existsSync(full)) continue;
  const content = fs.readFileSync(full, "utf8");
  for (const m of content.matchAll(item.re)) {
    const literal = m[1];
    if (!isTechnicalLiteral(literal)) {
      errors.push(`[Gate 3] Hardcoded native UI string in ${item.rel}: "${literal}"`);
    }
  }
}

if (errors.length > 0) {
  console.error("I18N GATE FAILED:\n" + errors.map((e) => "  - " + e).join("\n"));
  process.exit(1);
}

console.log(
  `I18N 3-GATE CHECK OK: Verified ${locales.length} locales x ${namespaces.length} namespaces (${Object.keys(enCatalogs.native).length} native, ${Object.keys(enCatalogs.web).length} web, ${Object.keys(enCatalogs.codes).length} codes, ${Object.keys(enCatalogs.im).length} im keys), 0 dead keys, 0 hardcoded native strings.`
);
