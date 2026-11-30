package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FelipeSrutkoske/Ygg/internal/config"
)

func TestRunConfig_SetsAndUpdatesAPIKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AI_API_KEY", "")

	// 1. No key yet -> prompts and saves
	var out bytes.Buffer
	if err := runConfig(strings.NewReader("nvapi-first-key-9999\n"), &out); err != nil {
		t.Fatalf("runConfig failed: %v", err)
	}
	if !strings.Contains(out.String(), "Nenhuma chave de API") || !strings.Contains(out.String(), "Chave de API salva") {
		t.Fatalf("unexpected output: %s", out.String())
	}
	cfg, err := config.Load()
	if err != nil || cfg.AIAPIKey != "nvapi-first-key-9999" {
		t.Fatalf("expected saved key, got %q (err=%v)", cfg.AIAPIKey, err)
	}

	// 2. Existing key -> decline replacement
	out.Reset()
	if err := runConfig(strings.NewReader("n\n"), &out); err != nil {
		t.Fatalf("runConfig decline failed: %v", err)
	}
	if !strings.Contains(out.String(), "Nenhuma alteração realizada") {
		t.Fatalf("expected no-change message, got: %s", out.String())
	}

	// 3. Existing key -> accept replacement
	out.Reset()
	if err := runConfig(strings.NewReader("s\nnvapi-second-key-1111\n"), &out); err != nil {
		t.Fatalf("runConfig replace failed: %v", err)
	}
	cfg, err = config.Load()
	if err != nil || cfg.AIAPIKey != "nvapi-second-key-1111" {
		t.Fatalf("expected updated key, got %q (err=%v)", cfg.AIAPIKey, err)
	}
}

func TestSyncLowercaseBinary_ReplacesExistingAndPreservesExecPerm(t *testing.T) {
	binDir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	srcPath := filepath.Join(binDir, "Ygg"+ext)
	dstPath := filepath.Join(binDir, "ygg"+ext)

	if err := os.WriteFile(dstPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write old dst: %v", err)
	}
	if err := os.WriteFile(srcPath, []byte("new-binary"), 0o755); err != nil {
		t.Fatalf("write new src: %v", err)
	}

	gotPath, err := syncLowercaseBinary(binDir)
	if err != nil {
		t.Fatalf("syncLowercaseBinary failed: %v", err)
	}
	if gotPath != dstPath {
		t.Fatalf("gotPath = %q, want %q", gotPath, dstPath)
	}

	gotBytes, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(gotBytes) != "new-binary" {
		t.Fatalf("dst content = %q, want %q", string(gotBytes), "new-binary")
	}

	info, err := os.Stat(dstPath)
	if err != nil {
		t.Fatalf("stat dst: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Fatalf("expected executable permission on %s, got mode %o", dstPath, info.Mode())
	}
}

func TestUpdateEnv_SetsDirectProxy(t *testing.T) {
	env := updateEnv([]string{"PATH=/usr/bin", "GOPROXY=https://proxy.golang.org,direct"})
	found := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "GOPROXY=") {
			found = entry
		}
	}
	if found != "GOPROXY=direct" {
		t.Fatalf("expected GOPROXY=direct, got %q (env=%v)", found, env)
	}
}
