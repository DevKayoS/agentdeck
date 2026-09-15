// Package gitbranch answers which branch a folder is checked out on, so a
// window running nvim can be told apart from the one next to it by the branch
// it is working on. It reads the repository's own files rather than running
// git, since the deck asks again for every window on every poll.
package gitbranch

import (
	"os"
	"path/filepath"
	"strings"
)

// shortSHA is how much of a detached HEAD is worth showing: enough to find the
// commit, short enough for a sidebar.
const shortSHA = 7

// For returns the branch checked out in the repository holding dir, a short
// commit id when HEAD is detached, or "" when dir is not inside a repository.
func For(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	gitDir := find(filepath.Clean(dir))
	if gitDir == "" {
		return ""
	}
	return fromHead(gitDir)
}

// find walks up from dir to the repository holding it and returns its git
// directory.
func find(dir string) string {
	for {
		dotGit := filepath.Join(dir, ".git")
		if info, err := os.Stat(dotGit); err == nil {
			if info.IsDir() {
				return dotGit
			}
			return linked(dir, dotGit)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// linked follows the .git file a worktree or submodule has in place of a
// folder, which names the git directory that holds its HEAD.
func linked(dir, file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "gitdir:") {
		return ""
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return target
}

// fromHead reads HEAD, which names a branch or, when detached, a commit.
func fromHead(gitDir string) string {
	raw, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(raw))
	if strings.HasPrefix(head, "ref:") {
		ref := strings.TrimSpace(strings.TrimPrefix(head, "ref:"))
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	if len(head) < shortSHA {
		return ""
	}
	return head[:shortSHA]
}
