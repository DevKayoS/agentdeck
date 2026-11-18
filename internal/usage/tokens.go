package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// EnvTokensFile overrides where today's token count is read from.
const EnvTokensFile = "AGENTDECK_TOKENS_FILE"

// defaultTokensRelPath is where `agentdeck statusline` keeps the day count.
const defaultTokensRelPath = ".cache/agentdeck/tokens-hoje.json"

// Tokens is what Claude Code has spent today, summed over every session.
type Tokens struct {
	Total    int64 // everything, cache reads included
	Output   int64 // what the model wrote
	Fresh    int64 // input that was not a cache hit: plain input + cache writes
	Messages int64
}

type fileTokens struct {
	Day        string `json:"dia"`
	Messages   int64  `json:"mensagens"`
	Input      int64  `json:"entrada"`
	Output     int64  `json:"saida"`
	CacheWrite int64  `json:"cache_escrita"`
	Total      *int64 `json:"total"`
}

// TokensPath is the count location: the env override, else the deck cache.
func TokensPath() string {
	if p := strings.TrimSpace(os.Getenv(EnvTokensFile)); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, defaultTokensRelPath)
}

// LoadTokens reads today's count. A missing file, or one left over from an
// earlier day, means nothing spent yet rather than an error (ok is false).
func LoadTokens(path string, now time.Time) (Tokens, bool, error) {
	if path == "" {
		return Tokens{}, false, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Tokens{}, false, nil
	}
	if err != nil {
		return Tokens{}, false, fmt.Errorf("lendo tokens: %w", err)
	}
	return ParseTokens(raw, now)
}

// ParseTokens validates the hook's JSON and keeps it only when it is today's.
func ParseTokens(raw []byte, now time.Time) (Tokens, bool, error) {
	var file fileTokens
	if err := json.Unmarshal(raw, &file); err != nil {
		return Tokens{}, false, fmt.Errorf("tokens invalido: %w", err)
	}
	if file.Total == nil || file.Day != now.Format(time.DateOnly) {
		return Tokens{}, false, nil
	}
	return Tokens{
		Total:    nonNegative(*file.Total),
		Output:   nonNegative(file.Output),
		Fresh:    nonNegative(file.Input) + nonNegative(file.CacheWrite),
		Messages: nonNegative(file.Messages),
	}, true, nil
}

func nonNegative(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

// Compact writes a count the way it is read at a glance:
// 158318043 -> "158M", 4117001 -> "4,1M", 532181 -> "532k".
func Compact(n int64) string {
	units := []struct {
		size float64
		unit string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "k"}}
	for _, u := range units {
		if float64(n) >= u.size {
			v := float64(n) / u.size
			if v >= 100 {
				return fmt.Sprintf("%.0f%s", v, u.unit)
			}
			return strings.Replace(fmt.Sprintf("%.1f", v), ".", ",", 1) + u.unit
		}
	}
	return fmt.Sprintf("%d", n)
}
