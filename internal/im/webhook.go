package im

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// WebhookResult normalizes inbound IM webhook requests: challenge handshakes,
// interactive approval card callbacks, or regular chat messages.
type WebhookResult struct {
	Channel      string          `json:"channel"`
	Challenge    string          `json:"challenge,omitempty"`
	IsCallback   bool            `json:"isCallback"`
	TaskID       string          `json:"taskId,omitempty"`
	RunID        string          `json:"runId,omitempty"`
	Decision     string          `json:"decision,omitempty"` // "approved" | "rejected"
	Actor        string          `json:"actor,omitempty"`
	Comment      string          `json:"comment,omitempty"`
	InboundText  string          `json:"inboundText,omitempty"`
	RawChallenge json.RawMessage `json:"-"`
}

// VerifyWebhookSignature verifies platform-native HMAC-SHA256 / SHA-256 signatures when secret is configured.
func VerifyWebhookSignature(channel, secret string, headers http.Header, body []byte) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "slack":
		return verifySlackSignature(secret, headers.Get("X-Slack-Request-Timestamp"), headers.Get("X-Slack-Signature"), body)
	case "feishu":
		return verifyFeishuSignature(secret, headers.Get("X-Lark-Request-Timestamp"), headers.Get("X-Lark-Request-Nonce"), headers.Get("X-Lark-Signature"), body)
	case "dingtalk":
		return verifyDingTalkSignature(secret, headers.Get("timestamp"), headers.Get("sign"))
	case "wecom":
		return verifyGenericHMAC(secret, headers.Get("X-WeCom-Signature"), body)
	default:
		return verifyGenericHMAC(secret, headers.Get("X-Solir-Signature"), body)
	}
}

type webhookAction struct {
	Value map[string]string `json:"value"`
}

type webhookOperator struct {
	OpenID string `json:"open_id"`
	Name   string `json:"name"`
}

type webhookEnvelope struct {
	Type      string           `json:"type"`
	Challenge string           `json:"challenge"`
	Action    *webhookAction   `json:"action"`
	Operator  *webhookOperator `json:"operator"`
	TaskID    string           `json:"taskId"`
	RunID     string           `json:"runId"`
	Decision  string           `json:"decision"`
	Actor     string           `json:"actor"`
	Comment   string           `json:"comment"`
	Text      string           `json:"text"`
}

// ParseWebhookEvent decodes URL challenge handshakes, approval card callbacks, or inbound messages.
func ParseWebhookEvent(channel string, body []byte) (WebhookResult, error) {
	ch := strings.ToLower(strings.TrimSpace(channel))
	var envelope webhookEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return WebhookResult{}, err
	}
	if envelope.Type == "url_verification" && envelope.Challenge != "" {
		return WebhookResult{Channel: ch, Challenge: envelope.Challenge}, nil
	}
	if res, ok := parseApprovalCallback(ch, envelope); ok {
		return res, nil
	}
	return WebhookResult{
		Channel:     ch,
		InboundText: stripMention(envelope.Text),
		Actor:       fallbackStr(envelope.Actor, "IM Member"),
	}, nil
}

func parseApprovalCallback(channel string, env webhookEnvelope) (WebhookResult, bool) {
	taskID, runID, decision, actor, comment := env.TaskID, env.RunID, env.Decision, env.Actor, env.Comment
	if env.Action != nil && len(env.Action.Value) > 0 {
		taskID = fallbackStr(env.Action.Value["taskId"], taskID)
		runID = fallbackStr(env.Action.Value["runId"], runID)
		decision = fallbackStr(env.Action.Value["decision"], decision)
		comment = fallbackStr(env.Action.Value["comment"], comment)
	}
	if env.Operator != nil {
		actor = fallbackStr(env.Operator.Name, fallbackStr(env.Operator.OpenID, actor))
	}
	normDecision := normalizeDecision(decision)
	if normDecision == "" || (taskID == "" && runID == "") {
		return WebhookResult{}, false
	}
	return WebhookResult{
		Channel:    channel,
		IsCallback: true,
		TaskID:     taskID,
		RunID:      runID,
		Decision:   normDecision,
		Actor:      fallbackStr(actor, fmt.Sprintf("%s Reviewer", channel)),
		Comment:    comment,
	}, true
}

func normalizeDecision(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "approve", "approved", "allow":
		return "approved"
	case "reject", "rejected", "deny":
		return "rejected"
	default:
		return ""
	}
}

func verifySlackSignature(secret, ts, sig string, body []byte) bool {
	if ts == "" || !strings.HasPrefix(sig, "v0=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(body)
	expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func verifyFeishuSignature(secret, ts, nonce, sig string, body []byte) bool {
	if sig == "" {
		return false
	}
	expected := ComputeFeishuSignature(secret, ts, nonce, body)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func verifyDingTalkSignature(secret, ts, sig string) bool {
	if ts == "" || sig == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "\n" + secret))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func verifyGenericHMAC(secret, sig string, body []byte) bool {
	if sig == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

// ComputeFeishuSignature helper for webhook verification tests and outbound signing.
func ComputeFeishuSignature(secret, ts, nonce string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(ts))
	h.Write([]byte(nonce))
	h.Write([]byte(secret))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// ErrInvalidWebhookSignature indicates failed cryptographic webhook verification.
var ErrInvalidWebhookSignature = errors.New("invalid IM webhook signature")
