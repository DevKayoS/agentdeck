package gitbranch

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestForReadsTheBranchFromAnySubfolder(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/IS-2942\n")
	deep := filepath.Join(repo, "src", "app")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{repo, deep} {
		if got := For(dir); got != "IS-2942" {
			t.Errorf("For(%q) = %q, want IS-2942", dir, got)
		}
	}
}

func TestForKeepsSlashesInBranchNames(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/feat/sidebar\n")
	if got := For(repo); got != "feat/sidebar" {
		t.Errorf("For() = %q, want feat/sidebar", got)
	}
}

func TestForFollowsAWorktreeToItsOwnHead(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "main", ".git", "worktrees", "wt", "HEAD"), "ref: refs/heads/IS-2966\n")
	write(t, filepath.Join(root, "wt", ".git"), "gitdir: ../main/.git/worktrees/wt\n")

	if got := For(filepath.Join(root, "wt")); got != "IS-2966" {
		t.Errorf("For(worktree) = %q, want IS-2966", got)
	}
}

func TestForShortensADetachedHead(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, ".git", "HEAD"), "b2a47b5c0ffee0000000000000000000000000000\n")
	if got := For(repo); got != "b2a47b5" {
		t.Errorf("For(detached) = %q, want b2a47b5", got)
	}
}

func TestForIsEmptyOutsideARepository(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		if got := For(dir); got != "" {
			t.Errorf("For(%q) = %q, want nothing", dir, got)
		}
	}
}

func TestForIsEmptyWhenHeadIsUnreadable(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := For(repo); got != "" {
		t.Errorf("For() = %q, want nothing for a .git without HEAD", got)
	}
}
