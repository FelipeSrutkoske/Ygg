package selfupdate

import (
	"archive/zip"
	"debug/buildinfo"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
)

// Serve a real, tiny main package from a private file proxy. The test never
// publishes anything or installs into the user's GOBIN or module cache.
func testProxy(t *testing.T, version string) string {
	t.Helper()
	root := t.TempDir()
	escaped, err := module.EscapePath(modulePath)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, escaped, "@v")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	mod := "module " + modulePath + "\n\ngo 1.23\n"
	for file, text := range map[string]string{
		"list":            version + "\n",
		version + ".info": "{\"Version\":\"" + version + "\",\"Time\":\"2025-01-01T00:00:00Z\"}",
		version + ".mod":  mod,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, version+".zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	prefix := modulePath + "@" + version
	for file, text := range map[string]string{
		"/go.mod": mod,
		strings.TrimPrefix(commandPath, modulePath) + "/main.go": "package main\nfunc main() {}\n",
	} {
		w, err := z.Create(prefix + file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: filepath.ToSlash(root)}).String())
	t.Setenv("GONOPROXY", "none")
	t.Setenv("GOSUMDB", "off")
	cache := t.TempDir()
	t.Setenv("GOMODCACHE", cache)
	// Downloaded module directories are read-only. Allow TempDir to remove
	// just this test's private cache after the go command finishes.
	t.Cleanup(func() {
		if err := filepath.WalkDir(cache, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				return os.Chmod(path, 0700)
			}
			return err
		}); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("GOBIN", t.TempDir())
	t.Setenv("GOWORK", filepath.Join(root, "unrelated.work"))
	return path
}

func TestUpdate(t *testing.T) {
	const latest = "v0.10.0"
	for _, tc := range []struct {
		name, current, message string
		check, broken, replace bool
	}{
		{"check", "v0.9.0", "Atualização disponível", true, false, false},
		{"current", latest, "já está na versão", false, false, false},
		{"newer local", "v0.11.0", "local é mais recente", false, false, false},
		{"failed build", "v0.9.0", "Instalando", false, true, false},
		{"install", "v0.9.0", "Atualização concluída!", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archive := testProxy(t, latest)
			if !tc.replace {
				// A check must not even fetch the archive.
				if err := os.Remove(archive); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()
			dst := filepath.Join(dir, "my-command")
			if err := os.WriteFile(dst, []byte("old"), 0755); err != nil {
				t.Fatal(err)
			}
			var out, stderr strings.Builder
			err := update(t.Context(), &out, &stderr, tc.current, dst, tc.check)
			if (err != nil) != tc.broken || !strings.Contains(out.String(), tc.message) {
				t.Fatalf("update: %v\n%s\n%s", err, out.String(), stderr.String())
			}
			if tc.replace {
				info, err := buildinfo.ReadFile(dst)
				if err != nil || info.Path != commandPath || info.Main.Version != latest {
					t.Fatalf("unexpected installed executable: %v %v", info, err)
				}
			} else if b, err := os.ReadFile(dst); err != nil || string(b) != "old" {
				t.Fatalf("changed original: %v", err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatalf("left staging files: %v %v", entries, err)
			}
		})
	}
}

func TestMaintenanceArgs(t *testing.T) {
	for _, args := range [][]string{{}, {"--", "update"}, {"./update"}} {
		if handled, _ := Handle(args, &strings.Builder{}, &strings.Builder{}); handled {
			t.Fatalf("unexpected maintenance command: %q", args)
		}
	}
	for _, args := range [][]string{{"--version"}, {"-v"}, {"update", "--help"}, {"upgrade", "-h"}} {
		var out strings.Builder
		if handled, code := Handle(args, &out, &strings.Builder{}); !handled || code != 0 || !strings.Contains(out.String(), "ygg") {
			t.Fatalf("args %q: %v %v %q", args, handled, code, out.String())
		}
	}
	if handled, code := Handle([]string{"update", "--invalid"}, &strings.Builder{}, &strings.Builder{}); !handled || code == 0 {
		t.Fatal("unexpected argument accepted")
	}
}
