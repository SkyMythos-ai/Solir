// Custom Oxlint JS Plugin enforcing Stave INV-06 (no switch statements)
// and i18n Gate 3 (no raw hardcoded prose in product React JSX components).
const ALLOWED_JSX_LITERALS = new Set([
  "Solir",
  "⌘K",
  "Local",
  "Demo",
  "solird",
  "dir",
  "ms",
  "JSONL · Zero SQLite",
  "INV-09 SecuritySurface",
  "INV-12 Clean",
  "INV-13 Verified",
  "14.2k / 200k",
  "14,210 / 200,000",
  "~/.solir/runs/",
  "Claude Code",
  "Codex CLI",
  "Gemini CLI",
  "Auto Router",
  "solir-mcp (Builtin)",
  "MCP Server",
  "pqc-updater (TUF + ML-DSA-87)",
  "Security Core",
]);

function isHardcodedProse(raw) {
  const text = raw.replace(/\s+/g, " ").trim();
  if (!text) return false;
  if (ALLOWED_JSX_LITERALS.has(text)) return false;
  if (/^[\s0-9+\-.:/·()⌘⌃⌥⇧%#]+$/.test(text)) return false;
  // Require at least one alphabetic word (2+ letters) or CJK char
  return /[a-zA-Z]{2,}|[\u4e00-\u9fff]/.test(text);
}

const USER_FACING_ATTRS = new Set(["placeholder", "aria-label", "title"]);

function isDirectJsxExpression(node) {
  let cur = node.parent;
  while (cur) {
    if (cur.type === "JSXExpressionContainer") return true;
    if (
      cur.type === "BlockStatement" ||
      cur.type === "FunctionDeclaration" ||
      cur.type === "FunctionExpression" ||
      cur.type === "ArrowFunctionExpression" ||
      cur.type === "VariableDeclarator" ||
      cur.type === "ReturnStatement" ||
      cur.type === "ExpressionStatement" ||
      cur.type === "AssignmentExpression" ||
      cur.type === "Program"
    ) {
      return false;
    }
    cur = cur.parent;
  }
  return false;
}

export default {
  meta: {
    name: "stave",
  },
  rules: {
    "no-logic-ternary": {
      meta: {
        type: "problem",
        docs: {
          description:
            "Ban ternary ConditionalExpressions outside direct JSX render/prop expressions; use guard clauses, Record lookup tables, or helper functions.",
        },
        messages: {
          noLogicTernary:
            "Ternary expressions are banned outside direct JSX prop/render expressions. Use guard clauses (early return), an exhaustive Record lookup table, or a small helper function.",
        },
        schema: [],
      },
      create(context) {
        return {
          ConditionalExpression(node) {
            if (!isDirectJsxExpression(node)) {
              context.report({ node, messageId: "noLogicTernary" });
            }
          },
        };
      },
    },
    "no-switch": {
      meta: {
        type: "problem",
        docs: {
          description:
            "INV-06: Ban switch statements in product React code; use exhaustive Record<Union['kind'], Handler>.",
        },
        messages: {
          noSwitch:
            "INV-06: switch statements are banned in product React code. Use a compile-time exhaustive Record<Union['kind'], Handler> lookup table.",
        },
        schema: [],
      },
      create(context) {
        return {
          SwitchStatement(node) {
            context.report({ node, messageId: "noSwitch" });
          },
        };
      },
    },
    "no-hardcoded-ui-copy": {
      meta: {
        type: "problem",
        docs: {
          description:
            "i18n Gate 3: Ban raw hardcoded user-facing prose in product React JSX; use useTranslation() backed by packages/i18n.",
        },
        messages: {
          hardcodedCopy:
            'i18n Gate 3: Hardcoded UI text "{{text}}" is banned in product components. Add a key in packages/i18n and render via t(...).',
        },
        schema: [],
      },
      create(context) {
        return {
          JSXText(node) {
            if (isHardcodedProse(node.value)) {
              context.report({
                node,
                messageId: "hardcodedCopy",
                data: { text: node.value.replace(/\s+/g, " ").trim().slice(0, 48) },
              });
            }
          },
          JSXAttribute(node) {
            const name = node.name && node.name.name;
            if (!USER_FACING_ATTRS.has(name)) return;
            if (node.value && node.value.type === "Literal" && typeof node.value.value === "string") {
              if (isHardcodedProse(node.value.value)) {
                context.report({
                  node: node.value,
                  messageId: "hardcodedCopy",
                  data: { text: node.value.value.slice(0, 48) },
                });
              }
            }
          },
        };
      },
    },
  },
};
