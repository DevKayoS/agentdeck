package usage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPathFallsBackToTorre(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvFile, "")
	t.Setenv(EnvTokensFile, "")

	if got := ReadPath(); got != filepath.Join(home, defaultRelPath) {
		t.Fatalf("no files: ReadPath() = %q", got)
	}

	legacy := filepath.Join(home, legacyDir)
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude-usage.json", "tokens-hoje.json"} {
		if err := os.WriteFile(filepath.Join(legacy, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := ReadPath(); got != filepath.Join(legacy, "claude-usage.json") {
		t.Errorf("torre only: ReadPath() = %q", got)
	}
	if got := ReadTokensPath(); got != filepath.Join(legacy, "tokens-hoje.json") {
		t.Errorf("torre only: ReadTokensPath() = %q", got)
	}

	own := filepath.Join(home, defaultRelPath)
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadPath(); got != own {
		t.Errorf("both: ReadPath() = %q, want own file", got)
	}

	t.Setenv(EnvFile, "/tmp/override.json")
	if got := ReadPath(); got != "/tmp/override.json" {
		t.Errorf("override: ReadPath() = %q", got)
	}
}
