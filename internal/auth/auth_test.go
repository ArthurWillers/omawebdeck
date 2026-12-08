package auth

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPairingAuthAndRevocation(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir, 90)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Verify 0600 permissions on devices.json and cli.token
	for _, p := range []string{st.Path(), st.CLITokenPath()} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s has overly broad permissions: %v", p, info.Mode().Perm())
		}
	}

	// Invalid pairing token must fail
	if _, _, err := st.Pair("wrong-token", "iPhone", "192.168.1.50"); err == nil {
		t.Fatal("expected error for wrong pairing token")
	}

	// Valid pairing token succeeds
	dev, plain, err := st.Pair(st.PairingToken(), "iPhone 13", "192.168.1.50")
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if plain == "" || dev.ID == "" {
		t.Fatal("expected non-empty device ID and token")
	}

	// Token authenticates
	got, ok, reason := st.Authenticate(plain, "192.168.1.50")
	if !ok || got.ID != dev.ID {
		t.Fatalf("Authenticate failed: ok=%v reason=%s", ok, reason)
	}

	// Revoke device -> token must fail
	if !st.Revoke(dev.ID) {
		t.Fatal("Revoke returned false")
	}
	if _, ok, _ := st.Authenticate(plain, "192.168.1.50"); ok {
		t.Fatal("revoked token should not authenticate")
	}
}

func TestRecoveryCodeAndExpiration(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir, 1)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	code, err := st.InitRecoveryCode()
	if err != nil {
		t.Fatalf("InitRecoveryCode: %v", err)
	}
	if !ValidateRecoveryFormat(code) {
		t.Fatalf("invalid recovery format: %s", code)
	}
	if !st.VerifyRecoveryCode(code) {
		t.Fatal("VerifyRecoveryCode failed")
	}
	if st.VerifyRecoveryCode(code + "X") {
		t.Fatal("corrupted recovery code should fail")
	}

	// Pair using recovery code
	dev, plain, err := st.Pair(code, "Backup iPad", "192.168.1.60")
	if err != nil {
		t.Fatalf("Pair via recovery code: %v", err)
	}

	// Simulate expired LastUsedAt
	st.mu.Lock()
	st.devices[0].LastUsedAt = time.Now().UTC().Add(-48 * time.Hour)
	_ = st.saveLocked()
	st.mu.Unlock()

	_, ok, reason := st.Authenticate(plain, "192.168.1.60")
	if ok || reason != "token_expired" {
		t.Fatalf("expected token_expired, got ok=%v reason=%s (dev=%s)", ok, reason, dev.ID)
	}

	// Reload from disk preserves recovery hash and devices
	st2, err := NewStore(filepath.Dir(st.Path()), 90)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	if st2.NeedsRecoverySetup() {
		t.Fatal("expected recovery hash to persist on disk")
	}
}
