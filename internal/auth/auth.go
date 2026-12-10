package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Principal identifies an authenticated caller (local daemon owner or paired device).
type Principal struct {
	Kind     string `json:"kind"` // "local" | "device"
	DeviceID string `json:"deviceId,omitempty"`
	Name     string `json:"name"`
	Platform string `json:"platform,omitempty"`
}

// PairedDevice persists metadata and hashed bearer credentials for a paired mobile/remote device.
type PairedDevice struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Platform     string    `json:"platform"`
	TokenHash    string    `json:"tokenHash"`
	PQCPubKeyHex string    `json:"pqcPubKeyHex,omitempty"`
	PairedAt     time.Time `json:"pairedAt"`
}

// PairingChallenge is a short-lived one-time pairing handshake code (Research Blueprint §4.4).
type PairingChallenge struct {
	ChallengeID string    `json:"challengeId"`
	Code        string    `json:"code"`
	Label       string    `json:"label"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type persistedAuthState struct {
	LocalToken string                  `json:"localToken"`
	Devices    map[string]PairedDevice `json:"devices"`
}

// Manager handles local Bearer tokens, device pairing, and strict Origin validation.
type Manager struct {
	mu         sync.RWMutex
	path       string
	state      persistedAuthState
	challenges map[string]PairingChallenge
}

// Open loads or initializes `<home>/meta/auth.json` with 0600 permissions.
func Open(homeDir string) (*Manager, error) {
	metaDir := filepath.Join(homeDir, "meta")
	if err := os.MkdirAll(metaDir, 0o700); err != nil {
		return nil, fmt.Errorf("create auth meta dir: %w", err)
	}
	authPath := filepath.Join(metaDir, "auth.json")
	m := &Manager{
		path:       authPath,
		challenges: make(map[string]PairingChallenge),
	}
	if err := m.loadOrInit(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) loadOrInit() error {
	if raw, err := os.ReadFile(m.path); err == nil {
		var st persistedAuthState
		if json.Unmarshal(raw, &st) == nil && st.LocalToken != "" {
			if st.Devices == nil {
				st.Devices = make(map[string]PairedDevice)
			}
			m.state = st
			return nil
		}
	}
	tok, err := randomHex(32)
	if err != nil {
		return err
	}
	m.state = persistedAuthState{
		LocalToken: "slr_" + tok,
		Devices:    make(map[string]PairedDevice),
	}
	return m.saveLocked()
}

func (m *Manager) saveLocked() error {
	raw, err := json.MarshalIndent(m.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

// LocalToken returns the daemon's local owner Bearer token.
func (m *Manager) LocalToken() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state.LocalToken
}

// ListDevices returns all paired devices (without raw tokens).
func (m *Manager) ListDevices() []PairedDevice {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PairedDevice, 0, len(m.state.Devices))
	for _, dev := range m.state.Devices {
		out = append(out, dev)
	}
	return out
}

// ValidateBearer validates a Bearer token in constant time against local owner and paired devices.
func (m *Manager) ValidateBearer(token string) (Principal, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Principal{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	if constantTimeEquals(token, m.state.LocalToken) {
		return Principal{Kind: "local", Name: "Local Owner"}, true
	}
	hash := sha256Hex(token)
	for _, dev := range m.state.Devices {
		if constantTimeEquals(hash, dev.TokenHash) {
			return Principal{
				Kind:     "device",
				DeviceID: dev.ID,
				Name:     dev.Name,
				Platform: dev.Platform,
			}, true
		}
	}
	return Principal{}, false
}

// StartPairing creates a short-lived one-time pairing challenge.
func (m *Manager) StartPairing(label string, ttl time.Duration) (PairingChallenge, error) {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	cid, err := randomHex(12)
	if err != nil {
		return PairingChallenge{}, err
	}
	code, err := randomSixDigits()
	if err != nil {
		return PairingChallenge{}, err
	}
	if strings.TrimSpace(label) == "" {
		label = "Solir Device"
	}
	ch := PairingChallenge{
		ChallengeID: "pair-" + cid,
		Code:        code,
		Label:       label,
		ExpiresAt:   time.Now().UTC().Add(ttl),
	}
	m.mu.Lock()
	m.challenges[ch.ChallengeID] = ch
	m.mu.Unlock()
	return ch, nil
}

// CompletePairing consumes a pairing challenge and issues a scoped device Bearer token.
func (m *Manager) CompletePairing(challengeID, code, deviceName, platform, pqcPubKeyHex string) (PairedDevice, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ch, ok := m.challenges[challengeID]
	if !ok {
		return PairedDevice{}, "", errors.New("pairing challenge not found")
	}
	if time.Now().UTC().After(ch.ExpiresAt) {
		delete(m.challenges, challengeID)
		return PairedDevice{}, "", errors.New("pairing challenge expired")
	}
	if !constantTimeEquals(strings.TrimSpace(code), ch.Code) {
		return PairedDevice{}, "", errors.New("invalid pairing code")
	}
	delete(m.challenges, challengeID)

	rawToken, err := randomHex(32)
	if err != nil {
		return PairedDevice{}, "", err
	}
	devID, err := randomHex(8)
	if err != nil {
		return PairedDevice{}, "", err
	}
	bearer := "slr_dev_" + rawToken
	dev := PairedDevice{
		ID:           "dev-" + devID,
		Name:         fallbackString(deviceName, ch.Label),
		Platform:     fallbackString(platform, "unknown"),
		TokenHash:    sha256Hex(bearer),
		PQCPubKeyHex: strings.TrimSpace(pqcPubKeyHex),
		PairedAt:     time.Now().UTC(),
	}
	m.state.Devices[dev.ID] = dev
	if err := m.saveLocked(); err != nil {
		return PairedDevice{}, "", err
	}
	return dev, bearer, nil
}

// RevokeDevice removes a paired device credential.
func (m *Manager) RevokeDevice(deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.state.Devices, deviceID)
	return m.saveLocked()
}

// ExtractBearer parses an Authorization: Bearer <token> header or ?token= query param (SSE/WS).
func ExtractBearer(r *http.Request) string {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(hdr), "bearer ") {
		return strings.TrimSpace(hdr[7:])
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

// IsAllowedOrigin strictly permits Tauri 2, loopback ports, or SOLIR_ALLOWED_ORIGINS.
func IsAllowedOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return false
	}
	if origin == "tauri://localhost" || origin == "http://tauri.localhost" || origin == "https://tauri.localhost" {
		return true
	}
	if isLoopbackOrigin(origin) {
		return true
	}
	extra := strings.TrimSpace(os.Getenv("SOLIR_ALLOWED_ORIGINS"))
	if extra == "" {
		return false
	}
	for candidate := range strings.SplitSeq(extra, ",") {
		if strings.TrimSpace(candidate) == origin {
			return true
		}
	}
	return false
}

func isLoopbackOrigin(origin string) bool {
	for _, prefix := range []string{"http://127.0.0.1:", "http://localhost:", "https://127.0.0.1:", "https://localhost:"} {
		if rest, ok := strings.CutPrefix(origin, prefix); ok && isNumericPort(rest) {
			return true
		}
	}
	return origin == "http://127.0.0.1" || origin == "http://localhost"
}

func isNumericPort(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func constantTimeEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func randomSixDigits() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	num := (uint32(buf[0])<<24 | uint32(buf[1])<<16 | uint32(buf[2])<<8 | uint32(buf[3])) % 1000000
	return fmt.Sprintf("%06d", num), nil
}

func fallbackString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}
