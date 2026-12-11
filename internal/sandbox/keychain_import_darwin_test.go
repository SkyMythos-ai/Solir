//go:build darwin

package sandbox

import (
	"context"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseSecurityPasswordHexAndAccount(t *testing.T) {
	multiOut := "class: \"genp\"\n    \"acct\"<blob>=\"antigravity\"\npassword: 0x7B22746F6B223A2231220A7D  \"{\"tok\":\"1\"\\012}\""
	gotMultiHex, ok := parseSecurityPasswordHex(multiOut)
	if !ok {
		t.Fatalf("expected multiline hex password to parse")
	}
	rawMulti, err := hex.DecodeString(gotMultiHex)
	if err != nil || string(rawMulti) != "{\"tok\":\"1\"\n}" {
		t.Fatalf("unexpected decoded multiline secret: %q (err=%v)", string(rawMulti), err)
	}
	if acct := parseKeychainAccount(multiOut); acct != "antigravity" {
		t.Fatalf("expected account antigravity, got %q", acct)
	}

	singleOut := "    \"acct\"<blob>=\"chuntao.liao\"\npassword: \"{\"token\":\"ok\"}\""
	gotSingleHex, ok := parseSecurityPasswordHex(singleOut)
	if !ok {
		t.Fatalf("expected single-line password to parse")
	}
	rawSingle, err := hex.DecodeString(gotSingleHex)
	if err != nil || string(rawSingle) != `{"token":"ok"}` {
		t.Fatalf("unexpected decoded single-line secret: %q (err=%v)", string(rawSingle), err)
	}
	if acct := parseKeychainAccount(singleOut); acct != "chuntao.liao" {
		t.Fatalf("expected account chuntao.liao, got %q", acct)
	}
}

func TestImportHostAuthCopiesOnlyAgyKeychainItem(t *testing.T) {
	if _, err := os.Stat("/usr/bin/security"); err != nil {
		t.Skip("/usr/bin/security unavailable")
	}

	fakeUserHome := t.TempDir()
	hostKCDir := filepath.Join(fakeUserHome, "Library", "Keychains")
	if err := os.MkdirAll(hostKCDir, 0o700); err != nil {
		t.Fatal(err)
	}
	hostKC := filepath.Join(hostKCDir, "login.keychain-db")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	hostEnv := withReplacedEnv(os.Environ(), "HOME", fakeUserHome)

	for _, args := range [][]string{
		{"create-keychain", "-p", "solir-test", hostKC},
		{"set-keychain-settings", hostKC},
		{"list-keychains", "-d", "user", "-s", hostKC},
		{"default-keychain", "-d", "user", "-s", hostKC},
	} {
		cmd := exec.CommandContext(ctx, "/usr/bin/security", args...)
		cmd.Env = hostEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup host keychain %v: %v (%s)", args, err, string(out))
		}
	}

	agyPayload := "{\"access_token\":\"agy-ok\"\n,\"refresh_token\":\"ref-1\"}"
	agyHex := hex.EncodeToString([]byte(agyPayload))
	decoyHex := hex.EncodeToString([]byte("SUPER-SECRET-BANK"))
	addScript := "add-generic-password -U -A -s \"gemini\" -a \"antigravity\" -X \"" + agyHex + "\" \"" + hostKC + "\"\n" +
		"add-generic-password -U -A -s \"bank-app\" -a \"user\" -X \"" + decoyHex + "\" \"" + hostKC + "\"\n"
	addCmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
	addCmd.Env = hostEnv
	addCmd.Stdin = strings.NewReader(addScript)
	if out, err := addCmd.CombinedOutput(); err != nil {
		t.Fatalf("populate host keychain: %v (%s)", err, string(out))
	}

	layout, err := NewLayout(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copied, err := layout.ImportHostAuth(fakeUserHome, "default", "agy")
	if err != nil {
		t.Fatalf("ImportHostAuth(agy): %v", err)
	}
	if !slices.Contains(copied, "keychain:gemini/antigravity") {
		t.Fatalf("expected keychain:gemini/antigravity in copied list, got %v", copied)
	}

	profileHome := layout.ProfileHome("default")
	dstKC := filepath.Join(profileHome, "Library", "Keychains", "login.keychain-db")
	_, gotHex, found, err := readKeychainItemHex(ctx, profileHome, dstKC, "gemini", "antigravity")
	if err != nil || !found {
		t.Fatalf("expected imported agy item in sandbox keychain, found=%v err=%v", found, err)
	}
	gotBytes, err := hex.DecodeString(gotHex)
	if err != nil || string(gotBytes) != agyPayload {
		t.Fatalf("imported agy payload mismatch: got %q, want %q (err=%v)", string(gotBytes), agyPayload, err)
	}

	_, _, decoyFound, decoyErr := readKeychainItemHex(ctx, profileHome, dstKC, "bank-app", "user")
	if decoyErr != nil || decoyFound {
		t.Fatalf("expected unrelated host keychain item bank-app NOT to be copied, found=%v err=%v", decoyFound, decoyErr)
	}
}
