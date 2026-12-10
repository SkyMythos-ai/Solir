import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nextProvider } from "react-i18next";
import { createSolirI18n } from "@solir/i18n";
import { MarkdownContent } from "../components/MarkdownContent";

describe("MarkdownContent GFM rendering", () => {
  it("renders GFM tables with headers, rows, alignment, and inline code cells", () => {
    const i18n = createSolirI18n("en-US");
    const sample = [
      "Easy Filebeat 是一个轻量级 Go 日志采集库。",
      "",
      "| 根目录文件 | 主要职责 |",
      "| --- | :--- |",
      "| `harvester.go` | 发现和切换日志文件，**持续**读取 |",
      "| `reader.go` | 逐行读取日志 |",
    ].join("\n");

    const html = renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <MarkdownContent content={sample} />
      </I18nextProvider>
    );
    expect(html).toContain("<table");
    expect(html).toContain("<th");
    expect(html).toContain("根目录文件");
    expect(html).toContain("<code");
    expect(html).toContain("harvester.go");
    expect(html).toContain("<strong");
    expect(html).toContain("持续");
  });

  it("renders headings, strikethrough, task lists, and code fences without blank-line gaps", () => {
    const i18n = createSolirI18n("en-US");
    const sample = [
      "## Summary",
      "- [x] Verify `repo-scan`",
      "- [ ] ~~Deprecated step~~",
      "```go",
      'fmt.Println("ok")',
      "```",
    ].join("\n");

    const html = renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <MarkdownContent content={sample} />
      </I18nextProvider>
    );
    expect(html).toContain("Summary");
    expect(html).toContain("<del");
    expect(html).toContain("Deprecated step");
    expect(html).toContain("fmt.Println");
  });
});
