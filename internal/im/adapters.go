package im

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

func stripMention(text string) string {
	cleaned := strings.TrimSpace(text)
	for _, prefix := range []string{"@SkyBot", "@skybot", "@数字员工"} {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
	}
	return cleaned
}

func baseApprovalMeta(task domain.Task) (string, string) {
	if task.Approval == nil {
		return "确认并继续执行", "常规任务检查"
	}
	return task.Approval.Action, task.Approval.ImpactScope
}

// --- Feishu / Lark ---

type feishuPlugin struct{}

func (feishuPlugin) ID() string   { return "feishu" }
func (feishuPlugin) Name() string { return "飞书 / Lark" }

func (p feishuPlugin) BuildApprovalCard(task domain.Task) ApprovalCard {
	action, scope := baseApprovalMeta(task)
	return ApprovalCard{
		Channel:     p.ID(),
		Platform:    p.Name(),
		TaskID:      task.ID,
		Title:       fmt.Sprintf("飞书审批卡 · %s", task.Title),
		Summary:     fmt.Sprintf("执行员工：%s | 任务号：%s", task.EmployeeName, task.ID),
		Action:      action,
		ImpactScope: scope,
		Payload: map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"header": map[string]any{
					"template": "blue",
					"title":    map[string]string{"tag": "plain_text", "content": "SkyBot 高风险动作待确认"},
				},
				"elements": []map[string]any{
					{"tag": "markdown", "content": fmt.Sprintf("**任务：**%s\n**专员：**%s\n**待批动作：**%s\n**影响范围：**%s", task.Title, task.EmployeeName, action, scope)},
				},
			},
		},
	}
}

func (p feishuPlugin) ParseInbound(payload []byte) (InboundMessage, error) {
	var raw struct {
		Sender string `json:"sender"`
		Room   string `json:"room"`
		Text   string `json:"text"`
		Event  *struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"event"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return InboundMessage{}, err
	}
	text := raw.Text
	if text == "" && raw.Event != nil {
		text = raw.Event.Message.Content
	}
	return InboundMessage{
		Channel: p.ID(),
		Sender:  fallbackStr(raw.Sender, "飞书群成员"),
		Room:    fallbackStr(raw.Room, "研发交付协作群"),
		Text:    stripMention(text),
	}, nil
}

// --- DingTalk ---

type dingTalkPlugin struct{}

func (dingTalkPlugin) ID() string   { return "dingtalk" }
func (dingTalkPlugin) Name() string { return "钉钉 DingTalk" }

func (p dingTalkPlugin) BuildApprovalCard(task domain.Task) ApprovalCard {
	action, scope := baseApprovalMeta(task)
	return ApprovalCard{
		Channel:     p.ID(),
		Platform:    p.Name(),
		TaskID:      task.ID,
		Title:       fmt.Sprintf("钉钉 ActionCard · %s", task.Title),
		Summary:     fmt.Sprintf("执行员工：%s | 任务号：%s", task.EmployeeName, task.ID),
		Action:      action,
		ImpactScope: scope,
		Payload: map[string]any{
			"msgtype": "actionCard",
			"actionCard": map[string]any{
				"title": "SkyBot 审批确认",
				"text":  fmt.Sprintf("### %s\n- **专员**：%s\n- **动作**：%s\n- **范围**：%s", task.Title, task.EmployeeName, action, scope),
				"btns": []map[string]string{
					{"title": "批准执行", "actionURL": fmt.Sprintf("skybot://approve/%s", task.ID)},
					{"title": "暂缓驳回", "actionURL": fmt.Sprintf("skybot://reject/%s", task.ID)},
				},
			},
		},
	}
}

func (p dingTalkPlugin) ParseInbound(payload []byte) (InboundMessage, error) {
	var raw struct {
		SenderNick string          `json:"senderNick"`
		Sender     string          `json:"sender"`
		Room       string          `json:"room"`
		Text       json.RawMessage `json:"text"`
		Message    string          `json:"message"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return InboundMessage{}, err
	}
	content := parseDingTalkText(raw.Text, raw.Message)
	return InboundMessage{
		Channel: p.ID(),
		Sender:  fallbackStr(raw.SenderNick, fallbackStr(raw.Sender, "钉钉群成员")),
		Room:    fallbackStr(raw.Room, "产研敏捷交付群"),
		Text:    stripMention(content),
	}, nil
}

func parseDingTalkText(raw json.RawMessage, fallback string) string {
	if len(raw) == 0 {
		return fallback
	}
	var asObj struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &asObj); err == nil && asObj.Content != "" {
		return asObj.Content
	}
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil && asStr != "" {
		return asStr
	}
	return fallback
}

// --- WeCom ---

type weComPlugin struct{}

func (weComPlugin) ID() string   { return "wecom" }
func (weComPlugin) Name() string { return "企业微信 WeCom" }

func (p weComPlugin) BuildApprovalCard(task domain.Task) ApprovalCard {
	action, scope := baseApprovalMeta(task)
	return ApprovalCard{
		Channel:     p.ID(),
		Platform:    p.Name(),
		TaskID:      task.ID,
		Title:       fmt.Sprintf("企微模板卡片 · %s", task.Title),
		Summary:     fmt.Sprintf("执行员工：%s | 任务号：%s", task.EmployeeName, task.ID),
		Action:      action,
		ImpactScope: scope,
		Payload: map[string]any{
			"msgtype": "template_card",
			"template_card": map[string]any{
				"card_type": "button_interaction",
				"main_title": map[string]string{
					"title": "SkyBot 待确认动作",
					"desc":  task.Title,
				},
				"horizontal_content_list": []map[string]string{
					{"keyname": "数字员工", "value": task.EmployeeName},
					{"keyname": "待批动作", "value": action},
					{"keyname": "影响范围", "value": scope},
				},
			},
		},
	}
}

func (p weComPlugin) ParseInbound(payload []byte) (InboundMessage, error) {
	var raw struct {
		FromUser string `json:"FromUserName"`
		Sender   string `json:"sender"`
		Room     string `json:"room"`
		Content  string `json:"Content"`
		Text     string `json:"text"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return InboundMessage{}, err
	}
	text := raw.Content
	if text == "" {
		text = raw.Text
	}
	return InboundMessage{
		Channel: p.ID(),
		Sender:  fallbackStr(raw.FromUser, fallbackStr(raw.Sender, "企微群成员")),
		Room:    fallbackStr(raw.Room, "线上运维值守群"),
		Text:    stripMention(text),
	}, nil
}

// --- Slack ---

type slackPlugin struct{}

func (slackPlugin) ID() string   { return "slack" }
func (slackPlugin) Name() string { return "Slack" }

func (p slackPlugin) BuildApprovalCard(task domain.Task) ApprovalCard {
	action, scope := baseApprovalMeta(task)
	return ApprovalCard{
		Channel:     p.ID(),
		Platform:    p.Name(),
		TaskID:      task.ID,
		Title:       fmt.Sprintf("Slack Block Kit · %s", task.Title),
		Summary:     fmt.Sprintf("Employee: %s | Task: %s", task.EmployeeName, task.ID),
		Action:      action,
		ImpactScope: scope,
		Payload: map[string]any{
			"blocks": []map[string]any{
				{
					"type": "section",
					"text": map[string]string{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*SkyBot Approval Required*\n*Task:* %s\n*Employee:* %s\n*Action:* %s\n*Scope:* %s", task.Title, task.EmployeeName, action, scope),
					},
				},
			},
		},
	}
}

func (p slackPlugin) ParseInbound(payload []byte) (InboundMessage, error) {
	var raw struct {
		UserName string `json:"user_name"`
		Sender   string `json:"sender"`
		Channel  string `json:"channel_name"`
		Text     string `json:"text"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return InboundMessage{}, err
	}
	return InboundMessage{
		Channel: p.ID(),
		Sender:  fallbackStr(raw.UserName, fallbackStr(raw.Sender, "slack-user")),
		Room:    fallbackStr(raw.Channel, "#engineering-skybot"),
		Text:    stripMention(raw.Text),
	}, nil
}

func fallbackStr(val, def string) string {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		return trimmed
	}
	return def
}
