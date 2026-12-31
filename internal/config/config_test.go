package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsAndLegacyShadowCWD(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	// Legacy v1 config using shadow_cwd without protocol_prompt_path or bot_username.
	raw := `{
		"device_column": "PC",
		"shadow_cwd": "custom-work",
		"state_dir": "state",
		"human_username": "alice@example.com"
	}`
	if err := os.WriteFile(cfgPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	wantWork := filepath.Join(dir, "custom-work")
	if cfg.WorkCWD != wantWork {
		t.Fatalf("expected WorkCWD=%q, got %q", wantWork, cfg.WorkCWD)
	}
	if cfg.ProtocolPromptPath != "" {
		t.Fatalf("expected optional ProtocolPromptPath empty, got %q", cfg.ProtocolPromptPath)
	}
	if cfg.DualAccountMode() {
		t.Fatalf("expected DualAccountMode=false when bot_username empty")
	}
	if cfg.CanAssignBot() {
		t.Fatalf("expected CanAssignBot=false")
	}
	if !cfg.CanAssignHuman() {
		t.Fatalf("expected CanAssignHuman=true for legacy human_username")
	}
}

func TestDefaultWorkCWDAndSingleVsDualAccount(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	raw := `{
		"device_column": "RPi",
		"state_dir": "st",
		"bot_username": "bot@example.com",
		"human_username": "human@example.com"
	}`
	if err := os.WriteFile(cfgPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	wantWork := filepath.Join(dir, "st", "work")
	if cfg.WorkCWD != wantWork {
		t.Fatalf("expected default WorkCWD=%q, got %q", wantWork, cfg.WorkCWD)
	}
	if !cfg.DualAccountMode() || !cfg.CanAssignBot() || !cfg.CanAssignHuman() {
		t.Fatalf("expected dual account flags all true")
	}

	// Same username degrades gracefully to single-account mode.
	cfg.BotUsername = "human@example.com"
	if cfg.DualAccountMode() || cfg.CanAssignBot() || cfg.CanAssignHuman() {
		t.Fatalf("expected single-account degradation when bot == human")
	}
}
