package im

import (
	"net/http"
	"testing"
)

func TestWebhookSignatureChallengeAndApprovalCallback(t *testing.T) {
	body := []byte(`{"type":"url_verification","challenge":"solir-challenge-99"}`)
	secret := "feishu-webhook-secret"
	ts := "1733700000"
	nonce := "abc123"
	sig := ComputeFeishuSignature(secret, ts, nonce, body)

	headers := http.Header{}
	headers.Set("X-Lark-Request-Timestamp", ts)
	headers.Set("X-Lark-Request-Nonce", nonce)
	headers.Set("X-Lark-Signature", sig)

	if !VerifyWebhookSignature("feishu", secret, headers, body) {
		t.Fatal("expected valid feishu signature to verify")
	}
	headers.Set("X-Lark-Signature", "tampered")
	if VerifyWebhookSignature("feishu", secret, headers, body) {
		t.Fatal("expected tampered feishu signature to fail")
	}

	res, err := ParseWebhookEvent("feishu", body)
	if err != nil || res.Challenge != "solir-challenge-99" {
		t.Fatalf("expected challenge parsed, got err=%v res=%+v", err, res)
	}

	cbBody := []byte(`{"operator":{"name":"Alice"},"action":{"value":{"taskId":"task-42","runId":"run-9","decision":"approve","comment":"ship it"}}}`)
	cb, err := ParseWebhookEvent("feishu", cbBody)
	if err != nil || !cb.IsCallback || cb.Decision != "approved" || cb.TaskID != "task-42" || cb.RunID != "run-9" || cb.Actor != "Alice" {
		t.Fatalf("unexpected callback parse: err=%v cb=%+v", err, cb)
	}
}
