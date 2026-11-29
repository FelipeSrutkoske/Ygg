package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad_PermissionsAndEnvOverride(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)
	t.Setenv("AI_API_KEY", "")
	t.Setenv("YGG_AI_MODEL", "")
	t.Setenv("YGG_THEME", "")

	want := Config{
		AIAPIKey: "api-secret-1234567890",
		AIModel:  "meta/llama-3.1-8b-instruct",
		Theme:    "catppuccin",
	}
	if err := Save(want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	cfgPath := filepath.Join(tmpDir, appDirName, configFileName)
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected file perm 0600, got %o", perm)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.AIAPIKey != want.AIAPIKey || got.Theme != want.Theme {
		t.Fatalf("expected key %q theme %q, got key %q theme %q", want.AIAPIKey, want.Theme, got.AIAPIKey, got.Theme)
	}

	t.Setenv("AI_API_KEY", "api-env-override")
	t.Setenv("YGG_THEME", "dracula")
	gotEnv, err := Load()
	if err != nil {
		t.Fatalf("Load with env failed: %v", err)
	}
	if gotEnv.AIAPIKey != "api-env-override" || gotEnv.Theme != "dracula" {
		t.Fatalf("expected env overrides, got key=%q theme=%q", gotEnv.AIAPIKey, gotEnv.Theme)
	}
}

func TestLoad_DefaultTheme(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("YGG_THEME", "")
	got, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.Theme != DefaultTheme {
		t.Fatalf("expected default theme %q, got %q", DefaultTheme, got.Theme)
	}
}

func TestMaskKey(t *testing.T) {
	if got := MaskKey(""); got != "(não configurada)" {
		t.Fatalf("unexpected mask for empty: %q", got)
	}
	if got := MaskKey("short"); got != "****" {
		t.Fatalf("unexpected mask for short: %q", got)
	}
	if got := MaskKey("nvapi-1234567890abcd"); got != "nvapi-...abcd" {
		t.Fatalf("unexpected mask: %q", got)
	}
}
