package i18n

import (
	"strings"
	"testing"
)

func TestImCatalogZeroCopyEmbedAndFallback(t *testing.T) {
	en := T("en-US", "card.approvalTitle", nil)
	if en != "Solir High-Risk Approval Required" {
		t.Fatalf("unexpected en-US title: %q", en)
	}
	zh := T("zh-Hans-CN", "card.approvalTitle", nil)
	if !strings.Contains(zh, "高风险") {
		t.Fatalf("expected zh-CN title, got %q", zh)
	}
	interp := T("en-US", "card.approvedNotice", map[string]string{
		"actor":   "Alice",
		"channel": "feishu",
	})
	if !strings.Contains(interp, "Alice") || !strings.Contains(interp, "feishu") {
		t.Fatalf("interpolation failed: %q", interp)
	}
	fallback := T("fr-FR", "card.approveBtn", nil)
	if fallback != "Approve & Resume" {
		t.Fatalf("expected en-US fallback for unsupported locale, got %q", fallback)
	}
	cat := ForLocale("  zh-CN  ")
	if cat.Locale() != LocaleZhCN || !strings.Contains(cat.T("card.approvalTitle", nil), "高风险") {
		t.Fatalf("unexpected Catalog for zh-CN: locale=%q title=%q", cat.Locale(), cat.T("card.approvalTitle", nil))
	}
}
