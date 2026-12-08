package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidCredential = errors.New("invalid pairing token or recovery code")
	ErrTokenExpired      = errors.New("device token expired")
)

type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	TokenHash  string    `json:"token_hash"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	LastIP     string    `json:"last_ip,omitempty"`
}

type PublicDevice struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	LastIP     string    `json:"last_ip,omitempty"`
}

type diskState struct {
	RecoveryHash string   `json:"recovery_hash,omitempty"`
	Devices      []Device `json:"devices"`
}

type PairRequest struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	DeviceName  string    `json:"device_name"`
	RemoteIP    string    `json:"remote_ip"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	Status      string    `json:"status"` // pending, approved, denied
	issuedToken string
	issuedDev   PublicDevice
}

type Store struct {
	mu           sync.Mutex
	path         string
	cliTokenPath string
	devices      []Device
	recoveryHash string
	pairingToken string
	cliTokenHash string
	tokenTTLDays int
	lastSaveAt   time.Time
	pairReqs     map[string]*PairRequest
}

// NewStore loads or initializes the device auth store at dir/devices.json.
func NewStore(dir string, tokenTTLDays int) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create auth dir: %w", err)
	}
	if tokenTTLDays <= 0 {
		tokenTTLDays = 90
	}

	s := &Store{
		path:         filepath.Join(dir, "devices.json"),
		cliTokenPath: filepath.Join(dir, "cli.token"),
		tokenTTLDays: tokenTTLDays,
		pairReqs:     make(map[string]*PairRequest),
	}

	if err := s.load(); err != nil {
		return nil, err
	}
	if err := s.ensureCLIToken(); err != nil {
		return nil, err
	}
	if err := s.RotatePairingToken(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return s.saveLocked()
	}
	if err != nil {
		return fmt.Errorf("read devices.json: %w", err)
	}
	var st diskState
	if err := json.Unmarshal(raw, &st); err != nil {
		return fmt.Errorf("parse devices.json: %w", err)
	}
	s.devices = st.Devices
	s.recoveryHash = st.RecoveryHash
	return nil
}

func (s *Store) saveLocked() error {
	st := diskState{
		RecoveryHash: s.recoveryHash,
		Devices:      s.devices,
	}
	if st.Devices == nil {
		st.Devices = []Device{}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.lastSaveAt = time.Now()
	return nil
}

func (s *Store) ensureCLIToken() error {
	raw, err := os.ReadFile(s.cliTokenPath)
	if err == nil {
		tok := strings.TrimSpace(string(raw))
		if len(tok) >= 32 {
			s.cliTokenHash = hashString(tok)
			return nil
		}
	}
	tok, err := randomToken(32)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.cliTokenPath, []byte(tok+"\n"), 0o600); err != nil {
		return err
	}
	s.cliTokenHash = hashString(tok)
	return nil
}

// ReadCLIToken reads the local 0600 CLI token for desktop subcommands.
func ReadCLIToken(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "cli.token"))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (s *Store) RotatePairingToken() error {
	tok, err := randomToken(32)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.pairingToken = tok
	s.mu.Unlock()
	return nil
}

// PairingToken returns the current ephemeral in-memory pairing token.
// Callers must ONLY display this on the desktop TTY/stdout, never in API responses or logs.
func (s *Store) PairingToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pairingToken
}

func (s *Store) NeedsRecoverySetup() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recoveryHash == ""
}

// InitRecoveryCode generates a new Base32 recovery code with checksum, stores its SHA-256 hash,
// and returns the plain code once for terminal confirmation.
func (s *Store) InitRecoveryCode() (string, error) {
	raw := make([]byte, 10) // 80 bits -> 16 base32 chars
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	defer ZeroBytes(raw)

	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	sum := sha256.Sum256([]byte("OWD1:" + enc))
	chk := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:3])[:4]
	code := fmt.Sprintf("OWD1-%s-%s-%s-%s-%s", enc[0:4], enc[4:8], enc[8:12], enc[12:16], chk)

	s.mu.Lock()
	s.recoveryHash = hashString(normalizeCode(code))
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	return code, nil
}

// ValidateRecoveryFormat checks the OWD1 prefix and 4-char checksum.
func ValidateRecoveryFormat(code string) bool {
	norm := normalizeCode(code)
	if !strings.HasPrefix(norm, "OWD1") || len(norm) != 24 {
		return false
	}
	body := norm[4:20]
	gotChk := norm[20:24]
	sum := sha256.Sum256([]byte("OWD1:" + body))
	wantChk := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:3])[:4]
	return subtle.ConstantTimeCompare([]byte(gotChk), []byte(wantChk)) == 1
}

func normalizeCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func (s *Store) VerifyRecoveryCode(code string) bool {
	if !ValidateRecoveryFormat(code) {
		return false
	}
	s.mu.Lock()
	want := s.recoveryHash
	s.mu.Unlock()
	if want == "" {
		return false
	}
	got := hashString(normalizeCode(code))
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// Pair validates either the ephemeral pairing token or the recovery code,
// issues a new 256-bit per-device token, and stores only its SHA-256 hash.
func (s *Store) Pair(credential, deviceName, remoteIP string) (PublicDevice, string, error) {
	credential = strings.TrimSpace(credential)
	if credential == "" {
		return PublicDevice{}, "", ErrInvalidCredential
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	validPairing := s.pairingToken != "" && subtle.ConstantTimeCompare([]byte(credential), []byte(s.pairingToken)) == 1
	validRecovery := false
	if !validPairing && s.recoveryHash != "" && ValidateRecoveryFormat(credential) {
		got := hashString(normalizeCode(credential))
		validRecovery = subtle.ConstantTimeCompare([]byte(got), []byte(s.recoveryHash)) == 1
	}
	if !validPairing && !validRecovery {
		return PublicDevice{}, "", ErrInvalidCredential
	}

	plainToken, err := randomToken(32)
	if err != nil {
		return PublicDevice{}, "", err
	}
	idBytes := make([]byte, 4)
	_, _ = rand.Read(idBytes)

	name := strings.TrimSpace(deviceName)
	if name == "" {
		name = "iPhone"
	}
	if len(name) > 48 {
		name = name[:48]
	}

	now := time.Now().UTC()
	dev := Device{
		ID:         "dev_" + hex.EncodeToString(idBytes),
		Name:       name,
		TokenHash:  hashString(plainToken),
		CreatedAt:  now,
		LastUsedAt: now,
		LastIP:     remoteIP,
	}
	s.devices = append(s.devices, dev)
	if err := s.saveLocked(); err != nil {
		return PublicDevice{}, "", err
	}
	return toPublic(dev), plainToken, nil
}

// Authenticate validates a Bearer token. Returns (device, ok, reason).
func (s *Store) Authenticate(token, remoteIP string) (PublicDevice, bool, string) {
	token = strings.TrimSpace(token)
	if token == "" {
		return PublicDevice{}, false, "missing_token"
	}
	gotHash := hashString(token)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cliTokenHash != "" && subtle.ConstantTimeCompare([]byte(gotHash), []byte(s.cliTokenHash)) == 1 {
		return PublicDevice{ID: "cli", Name: "Desktop CLI"}, true, ""
	}

	for i := range s.devices {
		if subtle.ConstantTimeCompare([]byte(gotHash), []byte(s.devices[i].TokenHash)) == 1 {
			now := time.Now().UTC()
			if s.tokenTTLDays > 0 && now.Sub(s.devices[i].LastUsedAt) > time.Duration(s.tokenTTLDays)*24*time.Hour {
				return PublicDevice{}, false, "token_expired"
			}
			s.devices[i].LastUsedAt = now
			if remoteIP != "" {
				s.devices[i].LastIP = remoteIP
			}
			if time.Since(s.lastSaveAt) > time.Minute {
				_ = s.saveLocked()
			}
			return toPublic(s.devices[i]), true, ""
		}
	}
	return PublicDevice{}, false, "invalid_token"
}

func (s *Store) HasDevices() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.devices) > 0
}

func (s *Store) List() []PublicDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PublicDevice, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, toPublic(d))
	}
	return out
}

func (s *Store) Revoke(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, d := range s.devices {
		if d.ID == id {
			s.devices = append(s.devices[:i], s.devices[i+1:]...)
			_ = s.saveLocked()
			return true
		}
	}
	return false
}

func (s *Store) RevokeAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.devices)
	s.devices = nil
	_ = s.saveLocked()
	return n
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) CLITokenPath() string {
	return s.cliTokenPath
}

func toPublic(d Device) PublicDevice {
	return PublicDevice{
		ID:         d.ID,
		Name:       d.Name,
		CreatedAt:  d.CreatedAt,
		LastUsedAt: d.LastUsedAt,
		LastIP:     d.LastIP,
	}
}

func randomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	defer ZeroBytes(b)
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ZeroBytes overwrites a sensitive byte slice in memory.
func ZeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// CreatePairRequest creates a short-lived (2 min) Bluetooth-style 6-digit pairing request.
func (s *Store) CreatePairRequest(deviceName, remoteIP string) (PairRequest, error) {
	id, err := randomToken(16)
	if err != nil {
		return PairRequest{}, err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return PairRequest{}, err
	}
	code := fmt.Sprintf("%06d", n.Int64())

	name := strings.TrimSpace(deviceName)
	if name == "" {
		name = "iPhone"
	}
	if len(name) > 48 {
		name = name[:48]
	}

	now := time.Now().UTC()
	req := &PairRequest{
		ID:         id,
		Code:       code,
		DeviceName: name,
		RemoteIP:   remoteIP,
		CreatedAt:  now,
		ExpiresAt:  now.Add(2 * time.Minute),
		Status:     "pending",
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairReqs == nil {
		s.pairReqs = make(map[string]*PairRequest)
	}
	for k, r := range s.pairReqs {
		if now.After(r.ExpiresAt) {
			delete(s.pairReqs, k)
		}
	}
	if len(s.pairReqs) >= 5 {
		return PairRequest{}, errors.New("too many pending pairing requests")
	}
	s.pairReqs[id] = req
	return *req, nil
}

func (s *Store) ListPendingRequests() []PairRequest {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []PairRequest
	for k, r := range s.pairReqs {
		if now.After(r.ExpiresAt) {
			delete(s.pairReqs, k)
			continue
		}
		if r.Status == "pending" {
			out = append(out, *r)
		}
	}
	return out
}

func (s *Store) ApprovePairRequest(id string) (PublicDevice, error) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.pairReqs[id]
	if !ok || now.After(r.ExpiresAt) || r.Status != "pending" {
		return PublicDevice{}, errors.New("pairing request not found or expired")
	}

	plainToken, err := randomToken(32)
	if err != nil {
		return PublicDevice{}, err
	}
	idBytes := make([]byte, 4)
	_, _ = rand.Read(idBytes)

	dev := Device{
		ID:         "dev_" + hex.EncodeToString(idBytes),
		Name:       r.DeviceName,
		TokenHash:  hashString(plainToken),
		CreatedAt:  now,
		LastUsedAt: now,
		LastIP:     r.RemoteIP,
	}
	s.devices = append(s.devices, dev)
	if err := s.saveLocked(); err != nil {
		return PublicDevice{}, err
	}
	pub := toPublic(dev)
	r.Status = "approved"
	r.issuedToken = plainToken
	r.issuedDev = pub
	return pub, nil
}

func (s *Store) DenyPairRequest(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.pairReqs[id]
	if !ok {
		return false
	}
	r.Status = "denied"
	return true
}

func (s *Store) ClaimPairRequest(id string) (string, PublicDevice, string) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.pairReqs[id]
	if !ok || now.After(r.ExpiresAt) {
		delete(s.pairReqs, id)
		return "expired", PublicDevice{}, ""
	}
	if r.Status == "approved" {
		tok := r.issuedToken
		dev := r.issuedDev
		delete(s.pairReqs, id)
		return "approved", dev, tok
	}
	if r.Status == "denied" {
		delete(s.pairReqs, id)
		return "denied", PublicDevice{}, ""
	}
	return "pending", PublicDevice{}, ""
}
