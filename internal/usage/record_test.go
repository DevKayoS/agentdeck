package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const statusSample = `{"model":{"display_name":"Opus"},"context_window":{"used_percentage":12},
"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1763400000},
"seven_day":{"used_percentage":41.2,"resets_at":1763800000}}}`

func TestSnapshotFromStatuslineRoundTrips(t *testing.T) {
	in, err := ParseStatusInput([]byte(statusSample))
	if err != nil {
		t.Fatal(err)
	}
	raw, ok, err := in.SnapshotJSON(time.Now())
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	snap, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Windows) != 2 || snap.Windows[0].Key != "session" || snap.Windows[0].Used != 23.5 {
		t.Fatalf("windows = %+v", snap.Windows)
	}
	if !snap.Windows[1].ResetAt.Equal(time.Unix(1763800000, 0)) {
		t.Errorf("reset = %v", snap.Windows[1].ResetAt)
	}
	if got := in.Line(); got != "Opus · ctx 12% · 5h 24% · 7d 41%" {
		t.Errorf("line = %q", got)
	}
}

func TestSnapshotSkippedWithoutRateLimits(t *testing.T) {
	in, _ := ParseStatusInput([]byte(`{"model":{"display_name":"Opus"}}`))
	if _, ok, _ := in.SnapshotJSON(time.Now()); ok {
		t.Error("no limits must not overwrite the snapshot")
	}
}

func TestCountTokensTodayDedupesAndSkipsOtherDays(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 17, 15, 0, 0, 0, time.Local)
	today := now.UTC().Format(time.RFC3339Nano)
	yesterday := now.AddDate(0, 0, -1).UTC().Format(time.RFC3339Nano)
	usage := `"usage":{"input_tokens":2,"cache_creation_input_tokens":10,"cache_read_input_tokens":100,"output_tokens":5}`
	lines := `{"type":"assistant","timestamp":"` + today + `","requestId":"r1","message":{"id":"m1",` + usage + `}}
{"type":"assistant","timestamp":"` + today + `","requestId":"r1","message":{"id":"m1",` + usage + `}}
{"type":"assistant","timestamp":"` + today + `","requestId":"r2","message":{"id":"m2",` + usage + `}}
{"type":"assistant","timestamp":"` + yesterday + `","requestId":"r0","message":{"id":"m0",` + usage + `}}
{"type":"user","timestamp":"` + today + `","message":{"content":"oi"}}
`
	sub := filepath.Join(dir, "proj", "sess", "subagents")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := CountTokensToday(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	tk, ok, err := ParseTokens(raw, now)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v raw=%s", ok, err, raw)
	}
	want := Tokens{Total: 2 * 117, Output: 10, Fresh: 24, Messages: 2}
	if tk != want {
		t.Errorf("tokens = %+v, want %+v", tk, want)
	}
}
