package usage

import (
	"os"
	"path/filepath"
	"strings"
)

// legacyDir is where `torre statusline` writes the same files. Machines that
// still run torre as Claude Code's statusLine never get the deck cache, so the
// deck reads from here when its own file is not there.
const legacyDir = ".cache/torre"

// ReadPath is where the deck reads the quota snapshot from: Path, unless that
// is the default and missing while torre's copy exists.
func ReadPath() string {
	return withLegacy(Path(), EnvFile, filepath.Base(defaultRelPath))
}

// ReadTokensPath is ReadPath for today's token count.
func ReadTokensPath() string {
	return withLegacy(TokensPath(), EnvTokensFile, filepath.Base(defaultTokensRelPath))
}

func withLegacy(path, env, name string) string {
	if path == "" || strings.TrimSpace(os.Getenv(env)) != "" {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	legacy := filepath.Join(home, legacyDir, name)
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return path
}
