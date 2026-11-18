package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StatusInput is the part of the JSON Claude Code pipes into the statusline
// command that the deck cares about.
type StatusInput struct {
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	ContextWindow struct {
		UsedPercentage *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits struct {
		FiveHour *rateWindow `json:"five_hour"`
		SevenDay *rateWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

type rateWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *int64   `json:"resets_at"`
}

// ParseStatusInput reads what Claude Code sent the statusline.
func ParseStatusInput(raw []byte) (StatusInput, error) {
	var in StatusInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return StatusInput{}, fmt.Errorf("statusline: json invalido: %w", err)
	}
	return in, nil
}

// SnapshotJSON turns the rate limits into the snapshot file the deck reads.
// ok is false when Claude Code sent no limits (API key, or before the first
// response), so the last good snapshot is kept instead of being blanked.
func (in StatusInput) SnapshotJSON(now time.Time) ([]byte, bool, error) {
	var windows []fileWindow
	add := func(key, label string, w *rateWindow) {
		if w == nil || w.UsedPercentage == nil {
			return
		}
		fw := fileWindow{Key: key, Label: label, Used: w.UsedPercentage}
		if w.ResetsAt != nil && *w.ResetsAt > 0 {
			fw.ResetAt = time.Unix(*w.ResetsAt, 0).Local().Format(time.RFC3339)
		}
		windows = append(windows, fw)
	}
	add("session", "5h sessao", in.RateLimits.FiveHour)
	add("weekly_all", "7d todos", in.RateLimits.SevenDay)
	if len(windows) == 0 {
		return nil, false, nil
	}
	raw, err := json.Marshal(fileSnapshot{RecordedAt: now.Format(time.RFC3339Nano), Windows: windows})
	return raw, err == nil, err
}

// Line is what the statusline itself prints in Claude Code.
func (in StatusInput) Line() string {
	parts := []string{}
	if in.Model.DisplayName != "" {
		parts = append(parts, in.Model.DisplayName)
	}
	if p := in.ContextWindow.UsedPercentage; p != nil {
		parts = append(parts, fmt.Sprintf("ctx %.0f%%", *p))
	}
	if w := in.RateLimits.FiveHour; w != nil && w.UsedPercentage != nil {
		parts = append(parts, fmt.Sprintf("5h %.0f%%", *w.UsedPercentage))
	}
	if w := in.RateLimits.SevenDay; w != nil && w.UsedPercentage != nil {
		parts = append(parts, fmt.Sprintf("7d %.0f%%", *w.UsedPercentage))
	}
	return strings.Join(parts, " · ")
}

// transcriptLine is the slice of a Claude Code transcript entry that carries
// what one API response cost.
type transcriptLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	RequestID string `json:"requestId"`
	Message   struct {
		ID    string `json:"id"`
		Usage *struct {
			Input      int64 `json:"input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			Output     int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type tokensFile struct {
	Day        string `json:"dia"`
	Messages   int64  `json:"mensagens"`
	Input      int64  `json:"entrada"`
	Output     int64  `json:"saida"`
	CacheRead  int64  `json:"cache_leitura"`
	CacheWrite int64  `json:"cache_escrita"`
	Total      int64  `json:"total"`
}

// ProjectsDir is where Claude Code keeps its transcripts.
func ProjectsDir() string {
	if d := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); d != "" {
		return filepath.Join(d, "projects")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// CountTokensToday sums every API response logged today, in local time,
// across all transcripts (subagents included). Streaming writes one line per
// content block with the same usage, so responses are counted once by id.
func CountTokensToday(dir string, now time.Time) ([]byte, error) {
	day := now.Format(time.DateOnly)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	seen := map[string]bool{}
	out := tokensFile{Day: day}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		if info, err := d.Info(); err != nil || info.ModTime().Before(start) {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
		for sc.Scan() {
			b := sc.Bytes()
			if !bytes.Contains(b, []byte(`"usage"`)) || !bytes.Contains(b, []byte(`"assistant"`)) {
				continue
			}
			var l transcriptLine
			if json.Unmarshal(b, &l) != nil || l.Type != "assistant" || l.Message.Usage == nil {
				continue
			}
			ts, err := time.Parse(time.RFC3339Nano, l.Timestamp)
			if err != nil || ts.In(now.Location()).Format(time.DateOnly) != day {
				continue
			}
			key := l.Message.ID + "|" + l.RequestID
			if key != "|" {
				if seen[key] {
					continue
				}
				seen[key] = true
			}
			u := l.Message.Usage
			out.Messages++
			out.Input += u.Input
			out.Output += u.Output
			out.CacheRead += u.CacheRead
			out.CacheWrite += u.CacheWrite
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Total = out.Input + out.Output + out.CacheRead + out.CacheWrite
	return json.Marshal(out)
}

// WriteAtomic replaces path in one step, so the deck never reads half a file.
func WriteAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
