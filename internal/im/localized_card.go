package im

import (
	"strings"

	"github.com/SkyMythos-ai/skybot/packages/i18n"
)

// LocalizedApprovalCard represents a localized Enterprise IM approval card rendered
// directly from the single-source packages/i18n/locales/*/im.json catalog.
type LocalizedApprovalCard struct {
	Channel       string         `json:"channel"`
	Locale        string         `json:"locale"`
	Title         string         `json:"title"`
	ActionLine    string         `json:"actionLine"`
	ImpactLine    string         `json:"impactLine"`
	TaskLine      string         `json:"taskLine"`
	ApproveLabel  string         `json:"approveLabel"`
	RejectLabel   string         `json:"rejectLabel"`
	NativePayload map[string]any `json:"nativePayload"`
}

// ResolveCardLocale implements the 3-tier locale precedence:
// 1. Optional per-channel override (IMAdapterConfig.Locale)
// 2. Workspace active locale synced from @solir/stave
// 3. Canonical en-US fallback
func ResolveCardLocale(channelOverride, workspaceLocale string) string {
	if trimmed := strings.TrimSpace(channelOverride); trimmed != "" {
		return i18n.NormalizeLocale(trimmed)
	}
	if trimmed := strings.TrimSpace(workspaceLocale); trimmed != "" {
		return i18n.NormalizeLocale(trimmed)
	}
	return i18n.LocaleEnUS
}

// BuildLocalizedApprovalCard builds a localized Feishu, DingTalk, WeCom, or Slack
// interactive approval card using zero-copy embedded packages/i18n/locales/*/im.json.
func BuildLocalizedApprovalCard(
	channel string,
	locale string,
	taskID string,
	action string,
	impactScope string,
) LocalizedApprovalCard {
	ch := strings.ToLower(strings.TrimSpace(channel))
	cat := i18n.ForLocale(locale)
	card := LocalizedApprovalCard{
		Channel:      ch,
		Locale:       cat.Locale(),
		Title:        cat.T("card.approvalTitle", nil),
		ActionLine:   cat.T("card.actionField", map[string]string{"action": action}),
		ImpactLine:   cat.T("card.impactField", map[string]string{"scope": impactScope}),
		TaskLine:     cat.T("card.taskField", map[string]string{"taskId": taskID}),
		ApproveLabel: cat.T("card.approveBtn", nil),
		RejectLabel:  cat.T("card.rejectBtn", nil),
	}
	card.NativePayload = buildChannelNativeCardPayload(ch, taskID, card)
	return card
}

// FormatDecisionNotice formats a localized callback confirmation notice for IM threads.
func FormatDecisionNotice(locale, decision, actor, channel, comment string) string {
	cat := i18n.ForLocale(locale)
	if decision == "approved" {
		return cat.T("card.approvedNotice", map[string]string{
			"actor":   actor,
			"channel": channel,
		})
	}
	return cat.T("card.rejectedNotice", map[string]string{
		"actor":   actor,
		"channel": channel,
		"comment": comment,
	})
}

func buildChannelNativeCardPayload(ch, taskID string, card LocalizedApprovalCard) map[string]any {
	summary := card.TaskLine + "\n" + card.ActionLine + "\n" + card.ImpactLine
	switch ch {
	case "feishu":
		return map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"header": map[string]any{"title": map[string]any{"tag": "plain_text", "content": card.Title}},
				"elements": []any{
					map[string]any{"tag": "markdown", "content": summary},
					map[string]any{
						"tag": "action",
						"actions": []any{
							map[string]any{"tag": "button", "type": "primary", "text": map[string]any{"tag": "plain_text", "content": card.ApproveLabel}, "value": map[string]string{"taskId": taskID, "decision": "approved"}},
							map[string]any{"tag": "button", "type": "danger", "text": map[string]any{"tag": "plain_text", "content": card.RejectLabel}, "value": map[string]string{"taskId": taskID, "decision": "rejected"}},
						},
					},
				},
			},
		}
	case "dingtalk":
		return map[string]any{
			"msgtype": "actionCard",
			"actionCard": map[string]any{
				"title": card.Title,
				"text":  summary,
				"btns": []any{
					map[string]string{"title": card.ApproveLabel, "actionURL": "solir://approve/" + taskID},
					map[string]string{"title": card.RejectLabel, "actionURL": "solir://reject/" + taskID},
				},
			},
		}
	case "wecom":
		return map[string]any{
			"msgtype": "template_card",
			"template_card": map[string]any{
				"card_type":      "button_interaction",
				"main_title":     map[string]string{"title": card.Title, "desc": card.TaskLine},
				"sub_title_text": summary,
				"button_list": []any{
					map[string]any{"text": card.ApproveLabel, "style": 1, "key": "approve:" + taskID},
					map[string]any{"text": card.RejectLabel, "style": 3, "key": "reject:" + taskID},
				},
			},
		}
	default:
		return map[string]any{
			"blocks": []any{
				map[string]any{"type": "header", "text": map[string]string{"type": "plain_text", "text": card.Title}},
				map[string]any{"type": "section", "text": map[string]string{"type": "mrkdwn", "text": summary}},
				map[string]any{
					"type": "actions",
					"elements": []any{
						map[string]any{"type": "button", "style": "primary", "text": map[string]string{"type": "plain_text", "text": card.ApproveLabel}, "value": taskID + ":approved"},
						map[string]any{"type": "button", "style": "danger", "text": map[string]string{"type": "plain_text", "text": card.RejectLabel}, "value": taskID + ":rejected"},
					},
				},
			},
		}
	}
}
