// Package usage reads the Claude Code quota snapshot that `agentdeck statusline`
// writes on every message, so the deck can show how much of each window is
// spent without talking to any API itself.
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

// EnvFile overrides where the snapshot is read from.
const EnvFile = "AGENTDECK_USAGE_FILE"

// defaultRelPath is where `agentdeck statusline` keeps the snapshot, under home.
const defaultRelPath = ".cache/agentdeck/claude-usage.json"

// Window is one quota: how much of it is used and when it renews.
type Window struct {
	Key     string
	Label   string
	Used    float64
	ResetAt time.Time
}

// Snapshot is every quota as of the moment the statusline wrote it.
type Snapshot struct {
	RecordedAt time.Time
	Windows    []Window
}

type fileWindow struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Used    *float64 `json:"usado"`
	ResetAt string   `json:"reset_em"`
}

type fileSnapshot struct {
	RecordedAt string       `json:"gravado_em"`
	Windows    []fileWindow `json:"janelas"`
}

// Path is the snapshot location: the env override, else the deck cache file.
// Empty when neither is available, which turns the block off.
func Path() string {
	if p := strings.TrimSpace(os.Getenv(EnvFile)); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, defaultRelPath)
}

// Load reads the snapshot. A missing file is not an error: the statusline may simply
// not be installed, and the deck then shows no usage at all (ok is false).
func Load(path string) (Snapshot, bool, error) {
	if path == "" {
		return Snapshot{}, false, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("lendo usage: %w", err)
	}
	snap, err := Parse(raw)
	if err != nil {
		return Snapshot{}, false, err
	}
	return snap, true, nil
}

// Parse validates the statusline's JSON. Windows without a usage number are
// dropped rather than shown as zero, since zero would read as "all free".
func Parse(raw []byte) (Snapshot, error) {
	var file fileSnapshot
	if err := json.Unmarshal(raw, &file); err != nil {
		return Snapshot{}, fmt.Errorf("usage invalido: %w", err)
	}
	recorded, err := parseTime(file.RecordedAt)
	if err != nil {
		return Snapshot{}, fmt.Errorf("usage invalido: gravado_em: %w", err)
	}

	windows := make([]Window, 0, len(file.Windows))
	for _, w := range file.Windows {
		if w.Used == nil {
			continue
		}
		reset, err := parseTime(w.ResetAt)
		if err != nil {
			return Snapshot{}, fmt.Errorf("usage invalido: reset_em de %q: %w", w.Key, err)
		}
		windows = append(windows, Window{
			Key:     w.Key,
			Label:   w.Label,
			Used:    clampPercent(*w.Used),
			ResetAt: reset,
		})
	}
	return Snapshot{RecordedAt: recorded, Windows: windows}, nil
}

func parseTime(s string) (time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

// UsedAt is how much of the window is spent at now. A window whose reset has
// passed was renewed on the server even if the snapshot does not know yet.
func (w Window) UsedAt(now time.Time) (used float64, renewed bool) {
	if !w.ResetAt.IsZero() && !now.Before(w.ResetAt) {
		return 0, true
	}
	return w.Used, false
}

// Span is the window's length, known from its key: the 5h session and the
// weekly quotas. Zero when the key says nothing about it.
func (w Window) Span() time.Duration {
	switch {
	case w.Key == "session":
		return 5 * time.Hour
	case strings.HasPrefix(w.Key, "weekly"):
		return 7 * 24 * time.Hour
	default:
		return 0
	}
}

// Elapsed is how much of the window has gone by, 0 to 1; -1 when the window's
// length or reset is unknown.
func (w Window) Elapsed(now time.Time) float64 {
	span := w.Span()
	if span <= 0 || w.ResetAt.IsZero() {
		return -1
	}
	start := w.ResetAt.Add(-span)
	frac := float64(now.Sub(start)) / float64(span)
	switch {
	case frac < 0:
		return 0
	case frac > 1:
		return 1
	default:
		return frac
	}
}

func clampPercent(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > 100:
		return 100
	default:
		return v
	}
}
