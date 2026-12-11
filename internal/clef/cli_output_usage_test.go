package clef

import "testing"

func TestParseCLIOutputAndUsage(t *testing.T) {
	claudeRaw := `{
		"type": "result",
		"result": "Done inspecting auth.",
		"usage": {"input_tokens": 1200, "cache_read_input_tokens": 3000, "cache_creation_input_tokens": 500, "output_tokens": 450},
		"modelUsage": {"claude-sonnet-4-6": {"contextWindow": 200000}}
	}`
	cl := parseCLIOutputAndUsage("claude", "claude-sonnet-4-6", claudeRaw)
	if cl.Text != "Done inspecting auth." || cl.Usage == nil {
		t.Fatalf("unexpected claude parse: %+v", cl)
	}
	if cl.Usage.TotalTokens != 5150 || cl.Usage.ContextWindow != 200000 || cl.Usage.CachedTokens != 3500 {
		t.Fatalf("unexpected claude usage: %+v", cl.Usage)
	}

	codexRaw := "{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"Patch ready.\"}}\n" +
		"{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":14000,\"cached_input_tokens\":8000,\"output_tokens\":600}}\n"
	cx := parseCLIOutputAndUsage("codex", "gpt-5.3-codex", codexRaw)
	if cx.Text != "Patch ready." || cx.Usage == nil {
		t.Fatalf("unexpected codex parse: %+v", cx)
	}
	if cx.Usage.TotalTokens != 14600 || cx.Usage.ContextWindow != 400000 || cx.Usage.CachedTokens != 8000 {
		t.Fatalf("unexpected codex usage: %+v", cx.Usage)
	}

	geminiRaw := `{
		"response": "Analyzed 3 files.",
		"stats": {"models": {"gemini-2.5-pro": {"tokens": {"prompt": 21000, "cached": 12000, "candidates": 900, "total": 21900}}}}
	}`
	gm := parseCLIOutputAndUsage("gemini", "gemini-2.5-pro", geminiRaw)
	if gm.Text != "Analyzed 3 files." || gm.Usage == nil {
		t.Fatalf("unexpected gemini parse: %+v", gm)
	}
	if gm.Usage.TotalTokens != 21900 || gm.Usage.ContextWindow != 1048576 {
		t.Fatalf("unexpected gemini usage: %+v", gm.Usage)
	}

	plain := parseCLIOutputAndUsage("opencode", "claude-sonnet-4-6", "Plain response text")
	if plain.Text != "Plain response text" || plain.Usage != nil {
		t.Fatalf("expected plain text fallback, got %+v", plain)
	}
}
