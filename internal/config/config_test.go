package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreDefaultsAndUpdate(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	cfg := store.Get()
	if cfg.Timer.FocusTime != 25 || cfg.Timer.ShortBreakTime != 5 || cfg.Timer.LongBreakTime != 15 {
		t.Fatalf("unexpected default timer settings: %+v", cfg.Timer)
	}

	err = store.Update(func(c *Config) {
		c.Timer.FocusTime = 45
		c.Cloud.ServerURL = "  https://example.com/  "
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got := reloaded.Get()
	if got.Timer.FocusTime != 45 {
		t.Fatalf("expected persisted focus time 45, got %d", got.Timer.FocusTime)
	}
	if got.Cloud.ServerURL != "https://example.com/" {
		t.Fatalf("expected trimmed server URL, got %q", got.Cloud.ServerURL)
	}
}

func TestStoreCorruptConfigBackup(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte("{invalid json"), 0o600); err != nil {
		t.Fatalf("seed corrupt config: %v", err)
	}

	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore should recover from corrupt json, got: %v", err)
	}
	if store.Get().Timer.FocusTime != 25 {
		t.Fatalf("expected default focus time after recovery, got %d", store.Get().Timer.FocusTime)
	}
	if _, err := os.Stat(cfgPath + ".bak"); err != nil {
		t.Fatalf("expected backup file to exist: %v", err)
	}
}
