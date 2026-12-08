package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSavePermissionsRedactionAndBackup(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")

	store, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat config.toml: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected config.toml 0600, got %v", info.Mode().Perm())
	}

	// Set a secret and save
	cfg := store.Get()
	cfg.Discord.Enabled = true
	cfg.Discord.ClientID = "12345"
	cfg.Discord.ClientSecret = "super-secret-discord"
	cfg.Pages = []Page{{
		ID:      "custom",
		Title:   "CUSTOM",
		Columns: 2,
		Buttons: []Button{{ID: "b1", Label: "B1", Kind: "audio", Command: "toggle-sink"}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Redacted must never expose client_secret
	red := store.GetRedacted()
	if red.Discord.ClientSecret != "" {
		t.Fatal("Redacted() leaked ClientSecret")
	}
	if !red.Discord.ClientSecretSet {
		t.Fatal("Redacted() should set ClientSecretSet=true")
	}

	// Saving again without ClientSecret preserves existing secret on disk
	red.Theme.OLEDBlack = true
	if err := store.Save(red); err != nil {
		t.Fatalf("Save redacted: %v", err)
	}
	if store.Get().Discord.ClientSecret != "super-secret-discord" {
		t.Fatal("Save overwrote existing ClientSecret with empty string")
	}

	// Backup exists and restores cleanly
	if !store.HasBackup() {
		t.Fatal("expected config backup to exist")
	}
	if err := store.RestoreBackup(); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if store.Get().Theme.OLEDBlack {
		t.Fatal("expected RestoreBackup to revert OLEDBlack to false")
	}

	// Reload respects custom pages
	if len(store.Get().Pages) != 1 || store.Get().Pages[0].ID != "custom" {
		t.Fatalf("expected custom page to persist, got %+v", store.Get().Pages)
	}
}

func TestEnsureSecurePermissions(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[server]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixed := EnsureSecurePermissions(dir)
	if len(fixed) == 0 {
		t.Fatal("expected EnsureSecurePermissions to tighten 0644 config.toml")
	}
	info, _ := os.Stat(cfgPath)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 after fix, got %v", info.Mode().Perm())
	}
}
