#!/usr/bin/env node
// INV-10 + Native 4-Client Anti-Hollowing Gate:
// 1. Parses NATIVE_BASE_METHODS (16, required on all native desktop & mobile hosts) and
//    NATIVE_DESKTOP_ONLY_METHODS (2, file.* desktop-only) from packages/native-spec/src/index.ts.
// 2. Desktop real dispatch check:
//    - macOS Swift: declares all 18 in SolirNativeSpecBridge.swift AND implements real `case "<method>":`
//      dispatch branches in SolirDetailWebCanvas.swift.
//    - Windows/Linux Tauri Rust: declares all 18 in bridge.rs AND implements real `"<method>" =>`
//      match arms in lib.rs.
// 3. Mobile truthful 16-method parity:
//    - iOS Swift & Android Kotlin declare all 16 mobile methods and MUST NOT declare desktop-only `file.*` stubs.
// 4. macOS single-channel `solirBridge` assertion:
//    - Exactly 1 `userContentController.add(..., name: ...)` handler ("solirBridge") in SolirDetailWebCanvas.swift,
//      zero legacy `solirLink`, `solirTrust`, or `solirComponentBridge` references in macOS Sources.
// 5. 100% `@solir/stave` primitive consumption check:
//    - Every one of the 18 NativeModules methods is genuinely invoked by non-test source files in packages/stave/src/.
// 6. 1:1 UI Component Parity Registry check (React <-> macOS SwiftUI).
import fs from "node:fs";
import path from "node:path";

const root = process.cwd();
const tsSpecPath = path.join(root, "packages/native-spec/src/index.ts");
const tsParityPath = path.join(root, "packages/native-spec/src/component-parity.ts");

function extractConstStringArray(src, constName) {
  const re = new RegExp(`${constName}\\s*=\\s*\\[([\\s\\S]*?)\\]\\s*as const`);
  const match = src.match(re);
  if (!match) {
    console.error(`INV-10 FAIL: Missing ${constName} in packages/native-spec/src/index.ts`);
    process.exit(1);
  }
  return Array.from(match[1].matchAll(/"([^"]+)"/g), (m) => m[1]);
}

function collectFilesRecursive(dir, predicate, out = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      collectFilesRecursive(full, predicate, out);
    } else if (predicate(entry.name, full)) {
      out.push(full);
    }
  }
  return out;
}

const tsSpec = fs.readFileSync(tsSpecPath, "utf8");
const baseMethods = extractConstStringArray(tsSpec, "NATIVE_BASE_METHODS");
const desktopOnlyMethods = extractConstStringArray(tsSpec, "NATIVE_DESKTOP_ONLY_METHODS");

const desktopMethods = [...baseMethods, ...desktopOnlyMethods];
const mobileMethods = [...baseMethods];

if (baseMethods.length !== 16 || desktopOnlyMethods.length !== 2 || desktopMethods.length !== 18) {
  console.error(
    `INV-10 FAIL: Unexpected native method counts (base=${baseMethods.length}, desktopOnly=${desktopOnlyMethods.length}, total=${desktopMethods.length})`
  );
  process.exit(1);
}

// 1. Desktop declaration & real dispatch branch checks
const DESKTOP_CHECKS = [
  {
    name: "macOS (Swift)",
    declRel: "apps/macos/Sources/SolirMacOS/SolirNativeSpecBridge.swift",
    dispatchRel: "apps/macos/Sources/SolirMacOS/SolirDetailWebCanvas.swift",
    branchPattern: (m) => new RegExp(`case\\s+"${m.replace(".", "\\.")}"\\s*:`),
  },
  {
    name: "Windows/Linux (Rust Tauri)",
    declRel: "apps/desktop/src-tauri/src/bridge.rs",
    dispatchRel: "apps/desktop/src-tauri/src/lib.rs",
    branchPattern: (m) => new RegExp(`"${m.replace(".", "\\.")}"\\s*=>`),
  },
];

for (const check of DESKTOP_CHECKS) {
  const declPath = path.join(root, check.declRel);
  const dispatchPath = path.join(root, check.dispatchRel);
  if (!fs.existsSync(declPath) || !fs.existsSync(dispatchPath)) {
    console.error(`INV-10 FAIL: Missing ${check.name} files (${check.declRel} / ${check.dispatchRel})`);
    process.exit(1);
  }
  const declSrc = fs.readFileSync(declPath, "utf8");
  const missingDecl = desktopMethods.filter((m) => !declSrc.includes(`"${m}"`));
  if (missingDecl.length > 0) {
    console.error(`INV-10 FAIL: ${check.name} bridge declaration missing: ${missingDecl.join(", ")}`);
    process.exit(1);
  }
  const dispatchSrc = fs.readFileSync(dispatchPath, "utf8");
  const missingDispatch = desktopMethods.filter((m) => !check.branchPattern(m).test(dispatchSrc));
  if (missingDispatch.length > 0) {
    console.error(
      `INV-10 ANTI-HOLLOWING FAIL: ${check.name} (${check.dispatchRel}) missing real dispatch branches for: ${missingDispatch.join(", ")}`
    );
    process.exit(1);
  }
}

// 2. Mobile truthful 16-method parity (zero desktop-only file.* stubs)
const MOBILE_CHECKS = [
  { name: "iOS (Swift)", rel: "apps/ios/Sources/SolirIOS/SolirIOSClient.swift" },
  { name: "Android (Kotlin)", rel: "apps/android/app/src/main/java/ai/solir/app/NativeSpecBridge.kt" },
];

for (const mobile of MOBILE_CHECKS) {
  const full = path.join(root, mobile.rel);
  if (!fs.existsSync(full)) {
    console.error(`INV-10 FAIL: Missing ${mobile.name} bridge at ${mobile.rel}`);
    process.exit(1);
  }
  const src = fs.readFileSync(full, "utf8");
  const missing = mobileMethods.filter((m) => !src.includes(`"${m}"`));
  if (missing.length > 0) {
    console.error(`INV-10 FAIL: ${mobile.name} missing mobile methods: ${missing.join(", ")}`);
    process.exit(1);
  }
  const forbidden = desktopOnlyMethods.filter((m) => src.includes(`"${m}"`));
  if (forbidden.length > 0) {
    console.error(
      `INV-10 TIER FAIL: ${mobile.name} must not declare desktop-only methods: ${forbidden.join(", ")}`
    );
    process.exit(1);
  }
}

// 3. macOS single-channel WKScriptMessageHandler consolidation (`solirBridge` only)
const macCanvasPath = path.join(
  root,
  "apps/macos/Sources/SolirMacOS/SolirDetailWebCanvas.swift"
);
const macCanvasSrc = fs.readFileSync(macCanvasPath, "utf8");
const handlerMatches = Array.from(
  macCanvasSrc.matchAll(/userContentController\.add\([^,]+,\s*name:\s*"([^"]+)"\)/g),
  (m) => m[1]
);
if (handlerMatches.length !== 1 || handlerMatches[0] !== "solirBridge") {
  console.error(
    `INV-10 BRIDGE FAIL: macOS WKWebView must register exactly 1 WKScriptMessageHandler ("solirBridge"), found: [${handlerMatches.join(", ")}]`
  );
  process.exit(1);
}

const macSwiftFiles = collectFilesRecursive(
  path.join(root, "apps/macos/Sources"),
  (name) => name.endsWith(".swift")
);
const legacyHandlers = ["solirLink", "solirTrust", "solirComponentBridge"];
for (const swiftFile of macSwiftFiles) {
  const content = fs.readFileSync(swiftFile, "utf8");
  for (const legacy of legacyHandlers) {
    if (content.includes(legacy)) {
      console.error(
        `INV-10 BRIDGE FAIL: Legacy macOS handler "${legacy}" still referenced in ${path.relative(root, swiftFile)}`
      );
      process.exit(1);
    }
  }
}

// 4. 100% `@solir/stave` primitive consumption check (zero dead NativeModules methods)
const staveSrcFiles = collectFilesRecursive(
  path.join(root, "packages/stave/src"),
  (name) => name.endsWith(".ts") && !name.endsWith(".test.ts")
);
const staveCorpus = staveSrcFiles.map((f) => fs.readFileSync(f, "utf8")).join("\n");
const unconsumedMethods = [];
for (const method of desktopMethods) {
  const [mod, fn] = method.split(".");
  // Match either direct `.<mod>.<fn>(` or local binding `const x = ...<mod>` followed by `.<fn>(`
  const directRe = new RegExp(`\\.${mod}\\??\\.${fn}\\s*\\(`);
  const boundRe = new RegExp(`\\.${mod}\\b[\\s\\S]{0,400}?\\.${fn}\\s*\\(`);
  if (!directRe.test(staveCorpus) && !boundRe.test(staveCorpus)) {
    unconsumedMethods.push(method);
  }
}
if (unconsumedMethods.length > 0) {
  console.error(
    `INV-10 ALIGNMENT FAIL: NativeModules primitives not consumed in @solir/stave: ${unconsumedMethods.join(", ")}`
  );
  process.exit(1);
}

// 5. 1:1 UI Component Parity Registry check (React <-> macOS SwiftUI)
const tsParity = fs.readFileSync(tsParityPath, "utf8");
const swiftParityPath = path.join(
  root,
  "apps/macos/Sources/SolirMacOS/SolirNativeSpecBridge.swift"
);
const swiftParity = fs.readFileSync(swiftParityPath, "utf8");
const idMatches = Array.from(tsParity.matchAll(/id:\s*"([^"]+)"/g), (m) => m[1]);
const webFiles = Array.from(tsParity.matchAll(/webFile:\s*"([^"]+)"/g), (m) => m[1]);
const swiftFiles = Array.from(tsParity.matchAll(/swiftFile:\s*"([^"]+)"/g), (m) => m[1]);

const missingIds = idMatches.filter((id) => !swiftParity.includes(`"${id}"`));
if (missingIds.length > 0) {
  console.error(`PARITY FAIL: Swift NativeComponentParity missing IDs: ${missingIds.join(", ")}`);
  process.exit(1);
}

for (const rel of [...webFiles, ...swiftFiles]) {
  if (!fs.existsSync(path.join(root, rel))) {
    console.error(`PARITY FAIL: Referenced 1:1 component file does not exist: ${rel}`);
    process.exit(1);
  }
}

console.log(
  `INV-10 + ANTI-HOLLOWING PARITY OK: Verified 18/18 desktop real dispatch branches (macOS single-channel solirBridge + Tauri), 16/16 truthful mobile parity (iOS/Android), 18/18 @solir/stave consumption, and ${idMatches.length} 1:1 React<->Swift components.`
);
