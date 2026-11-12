package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sample = `{"gravado_em":"2026-11-12T11:13:41.832792491-03:00","janelas":[
{"key":"session","label":"5h sessao","usado":24,"reset_em":"2026-11-12T13:30:00-03:00"},
{"key":"weekly_all","label":"7d todos","usado":44,"reset_em":"2026-11-16T10:00:00-03:00"}]}`

func TestParseReadsTorreSnapshot(t *testing.T) {
	snap, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Windows) != 2 {
		t.Fatalf("windows = %d", len(snap.Windows))
	}
	w := snap.Windows[0]
	if w.Key != "session" || w.Label != "5h sessao" || w.Used != 24 {
		t.Errorf("first window = %+v", w)
	}
	if snap.RecordedAt.IsZero() || w.ResetAt.IsZero() {
		t.Error("times must be parsed")
	}
}

func TestParseDropsWindowsWithoutUsageAndClamps(t *testing.T) {
	raw := `{"gravado_em":"","janelas":[{"key":"a","label":"a"},{"key":"b","label":"b","usado":130}]}`
	snap, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Windows) != 1 || snap.Windows[0].Used != 100 {
		t.Errorf("windows = %+v", snap.Windows)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse([]byte("{")); err == nil {
		t.Error("broken JSON must fail")
	}
	if _, err := Parse([]byte(`{"gravado_em":"ontem"}`)); err == nil {
		t.Error("bad time must fail")
	}
}

func TestLoadMissingFileIsNotAnError(t *testing.T) {
	_, ok, err := Load(filepath.Join(t.TempDir(), "nada.json"))
	if ok || err != nil {
		t.Errorf("ok=%v err=%v", ok, err)
	}
	if _, ok, err := Load(""); ok || err != nil {
		t.Errorf("empty path: ok=%v err=%v", ok, err)
	}
}

func TestLoadReadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "u.json")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	snap, ok, err := Load(path)
	if !ok || err != nil || len(snap.Windows) != 2 {
		t.Errorf("ok=%v err=%v snap=%+v", ok, err, snap)
	}
}

func TestPathHonoursEnv(t *testing.T) {
	t.Setenv(EnvFile, "/tmp/x.json")
	if got := Path(); got != "/tmp/x.json" {
		t.Errorf("Path() = %q", got)
	}
}

func TestUsedAtResetsOnceTheWindowRenews(t *testing.T) {
	reset := time.Date(2026, 11, 12, 13, 30, 0, 0, time.UTC)
	w := Window{Key: "session", Used: 60, ResetAt: reset}
	if used, renewed := w.UsedAt(reset.Add(-time.Minute)); used != 60 || renewed {
		t.Errorf("before reset: %v %v", used, renewed)
	}
	if used, renewed := w.UsedAt(reset); used != 0 || !renewed {
		t.Errorf("at reset: %v %v", used, renewed)
	}
}

func TestElapsedKnowsSessionAndWeekly(t *testing.T) {
	reset := time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC)
	session := Window{Key: "session", ResetAt: reset}
	if got := session.Elapsed(reset.Add(-150 * time.Minute)); got != 0.5 {
		t.Errorf("session elapsed = %v", got)
	}
	weekly := Window{Key: "weekly_all", ResetAt: reset}
	if got := weekly.Elapsed(reset.Add(-7 * 24 * time.Hour)); got != 0 {
		t.Errorf("weekly elapsed = %v", got)
	}
	if got := (Window{Key: "outra", ResetAt: reset}).Elapsed(reset); got != -1 {
		t.Errorf("unknown span = %v", got)
	}
}
