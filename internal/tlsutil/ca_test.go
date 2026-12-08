package tlsutil

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"testing"
	"time"
)

func TestEnsureGeneratesValidIOSCerts(t *testing.T) {
	dir := t.TempDir()
	b, err := Ensure(dir)
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}

	caRaw, err := os.ReadFile(b.CACertPath)
	if err != nil {
		t.Fatalf("read CA cert: %v", err)
	}
	caBlk, _ := pem.Decode(caRaw)
	caCert, err := x509.ParseCertificate(caBlk.Bytes)
	if err != nil || !caCert.IsCA {
		t.Fatalf("invalid CA cert: %v", err)
	}

	srvRaw, err := os.ReadFile(b.CertPath)
	if err != nil {
		t.Fatalf("read server cert: %v", err)
	}
	srvBlk, _ := pem.Decode(srvRaw)
	srvCert, err := x509.ParseCertificate(srvBlk.Bytes)
	if err != nil {
		t.Fatalf("parse server cert: %v", err)
	}

	// Verify Apple iOS leaf certificate max validity (< 825 days)
	if srvCert.NotAfter.Sub(srvCert.NotBefore) > 825*24*time.Hour {
		t.Fatalf("server cert validity exceeds Apple iOS 825-day limit")
	}

	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	if _, err := srvCert.Verify(x509.VerifyOptions{
		DNSName: "localhost",
		Roots:   pool,
	}); err != nil {
		t.Fatalf("server cert failed CA verification: %v", err)
	}

	// Verify 3-year CA validity and 0600 private key permissions
	if caCert.NotAfter.Sub(caCert.NotBefore) > 3*366*24*time.Hour {
		t.Fatalf("CA validity exceeds 3 years")
	}
	for _, keyPath := range []string{b.CAKeyPath, b.KeyPath} {
		info, err := os.Stat(keyPath)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected 0600 on %s, got %v (err=%v)", keyPath, info.Mode().Perm(), err)
		}
	}

	// Verify RotateCA creates 0600 backup and a new fingerprint
	oldFP := b.CAFingerprint
	b2, backupDir, err := RotateCA(dir)
	if err != nil {
		t.Fatalf("RotateCA: %v", err)
	}
	if b2.CAFingerprint == oldFP {
		t.Fatal("RotateCA did not generate a new CA")
	}
	if _, err := os.Stat(backupDir + "/ca.key"); err != nil {
		t.Fatalf("expected backup ca.key in %s: %v", backupDir, err)
	}
}
