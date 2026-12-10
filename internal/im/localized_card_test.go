package im

import (
	"strings"
	"testing"
)

func TestBuildLocalizedApprovalCardAllChannels(t *testing.T) {
	for _, ch := range []string{"feishu", "dingtalk", "wecom", "slack"} {
		enCard := BuildLocalizedApprovalCard(ch, "en-US", "task-1", "git push origin main", "Production")
		if enCard.Locale != "en-US" || enCard.ApproveLabel != "Approve & Resume" {
			t.Fatalf("%s en-US card mismatch: %+v", ch, enCard)
		}
		if len(enCard.NativePayload) == 0 {
			t.Fatalf("%s nativePayload empty", ch)
		}
		zhCard := BuildLocalizedApprovalCard(ch, "zh-CN", "task-1", "git push origin main", "生产环境")
		if zhCard.Locale != "zh-CN" || !strings.Contains(zhCard.Title, "高风险") || zhCard.ApproveLabel != "批准并恢复执行" {
			t.Fatalf("%s zh-CN card mismatch: %+v", ch, zhCard)
		}
	}
}

func TestResolveCardLocaleAndDecisionNotice(t *testing.T) {
	if got := ResolveCardLocale("zh-CN", "en-US"); got != "zh-CN" {
		t.Fatalf("channel override should win, got %q", got)
	}
	if got := ResolveCardLocale("", "zh-Hans"); got != "zh-CN" {
		t.Fatalf("workspace locale should win when channel empty, got %q", got)
	}
	if got := ResolveCardLocale("", ""); got != "en-US" {
		t.Fatalf("expected en-US fallback, got %q", got)
	}
	notice := FormatDecisionNotice("zh-CN", "approved", "Alice", "feishu", "")
	if !strings.Contains(notice, "Alice") || !strings.Contains(notice, "feishu") || !strings.Contains(notice, "批准") {
		t.Fatalf("unexpected zh-CN notice: %q", notice)
	}
}
