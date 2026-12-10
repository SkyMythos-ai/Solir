package auth

import (
	"testing"
	"time"
)

func TestBearerPairingAndOriginValidation(t *testing.T) {
	home := t.TempDir()
	mgr, err := Open(home)
	if err != nil {
		t.Fatalf("Open auth: %v", err)
	}
	localTok := mgr.LocalToken()
	if localTok == "" {
		t.Fatal("expected local token")
	}
	p, ok := mgr.ValidateBearer(localTok)
	if !ok || p.Kind != "local" {
		t.Fatalf("expected valid local principal, got ok=%v p=%+v", ok, p)
	}
	if _, ok := mgr.ValidateBearer("wrong-token"); ok {
		t.Fatal("expected wrong token to fail")
	}

	ch, err := mgr.StartPairing("iPhone 17 Pro", time.Minute)
	if err != nil {
		t.Fatalf("StartPairing: %v", err)
	}
	if len(ch.Code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", ch.Code)
	}
	if _, _, err := mgr.CompletePairing(ch.ChallengeID, "000000", "iPhone", "ios", ""); err == nil {
		t.Fatal("expected bad pairing code to fail")
	}

	dev, devToken, err := mgr.CompletePairing(ch.ChallengeID, ch.Code, "iPhone 17 Pro", "ios", "deadbeef")
	if err != nil {
		t.Fatalf("CompletePairing: %v", err)
	}
	dp, ok := mgr.ValidateBearer(devToken)
	if !ok || dp.DeviceID != dev.ID || dp.Platform != "ios" {
		t.Fatalf("expected valid paired device principal, got ok=%v dp=%+v", ok, dp)
	}

	// One-time challenge cannot be reused
	if _, _, err := mgr.CompletePairing(ch.ChallengeID, ch.Code, "Replay", "ios", ""); err == nil {
		t.Fatal("expected pairing challenge replay to fail")
	}

	// Persistence across reopen
	reopened, err := Open(home)
	if err != nil {
		t.Fatalf("reopen auth: %v", err)
	}
	if _, ok := reopened.ValidateBearer(devToken); !ok {
		t.Fatal("expected paired device token to survive reopen")
	}

	// Origin validation
	if !IsAllowedOrigin("tauri://localhost") || !IsAllowedOrigin("http://127.0.0.1:18799") {
		t.Fatal("expected tauri and loopback origins allowed")
	}
	if IsAllowedOrigin("http://127.0.0.1.evil.com") || IsAllowedOrigin("https://evil.example") {
		t.Fatal("expected hostile origins rejected")
	}
}
