package state

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func writeFixture(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
}

func TestLoadSkipsUnreadableAndStaleRecords(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENTDECK_DIR", dir)

	now := time.Now().Unix()
	old := time.Now().Add(-2 * StaleAfter).Unix()

	writeFixture(t, dir, "a.json", `{"session_id":"a","label":"first","status":"done","started_at":1,"updated_at":`+itoa(now)+`}`)
	writeFixture(t, dir, "b.json", `{"session_id":"b","label":"second","status":"running","started_at":2,"updated_at":`+itoa(now)+`}`)
	writeFixture(t, dir, "stale.json", `{"session_id":"c","label":"gone","started_at":0,"updated_at":`+itoa(old)+`}`)
	writeFixture(t, dir, "broken.json", `{not json`)
	writeFixture(t, dir, "nosession.json", `{"label":"orphan","updated_at":`+itoa(now)+`}`)
	writeFixture(t, dir, "notes.txt", `ignored`)

	agents, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(agents) != 2 {
		t.Fatalf("want 2 agents, got %d: %+v", len(agents), agents)
	}
	if agents[0].Label != "first" || agents[1].Label != "second" {
		t.Fatalf("agents not ordered by started_at: %+v", agents)
	}
}

func TestLoadMissingDirIsEmptyNotError(t *testing.T) {
	t.Setenv("AGENTDECK_DIR", filepath.Join(t.TempDir(), "does-not-exist"))
	agents, err := Load()
	if err != nil {
		t.Fatalf("want no error for missing dir, got %v", err)
	}
	if len(agents) != 0 {
		t.Fatalf("want no agents, got %d", len(agents))
	}
}

func TestDirPrefersOverrideThenXDG(t *testing.T) {
	t.Setenv("AGENTDECK_DIR", "/custom/place")
	if got := Dir(); got != "/custom/place" {
		t.Fatalf("AGENTDECK_DIR ignored: %s", got)
	}

	t.Setenv("AGENTDECK_DIR", "")
	t.Setenv("XDG_DATA_HOME", "/xdg")
	want := filepath.Join("/xdg", "agentdeck", "agents")
	if got := Dir(); got != want {
		t.Fatalf("want %s, got %s", want, got)
	}
}

func TestStaleAndSince(t *testing.T) {
	now := time.Now()
	fresh := Agent{UpdatedAt: now.Add(-30 * time.Second).Unix()}
	if fresh.Stale(now) {
		t.Fatal("30s old record must not be stale")
	}
	if got := fresh.Since(now); got < 29*time.Second || got > 31*time.Second {
		t.Fatalf("Since off: %v", got)
	}
	old := Agent{UpdatedAt: now.Add(-StaleAfter - time.Minute).Unix()}
	if !old.Stale(now) {
		t.Fatal("record past StaleAfter must be stale")
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}

func TestRemoveDeletesTheRecord(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENTDECK_DIR", dir)

	now := itoa(time.Now().Unix())
	writeFixture(t, dir, "a.json", `{"session_id":"a","label":"first","status":"idle","started_at":1,"updated_at":`+now+`}`)
	writeFixture(t, dir, "b.json", `{"session_id":"b","label":"second","status":"idle","started_at":2,"updated_at":`+now+`}`)

	if err := Remove("a"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	agents, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(agents) != 1 || agents[0].SessionID != "b" {
		t.Fatalf("want only b left, got %+v", agents)
	}
}

func TestRemoveIsQuietWhenTheRecordIsAlreadyGone(t *testing.T) {
	t.Setenv("AGENTDECK_DIR", t.TempDir())
	if err := Remove("never-existed"); err != nil {
		t.Fatalf("want no error for a missing record, got %v", err)
	}
}

func TestRemoveRejectsIDsThatEscapeTheDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENTDECK_DIR", dir)

	outside := filepath.Join(dir, "..", "victim.json")
	if err := os.WriteFile(outside, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("fixture: %v", err)
	}

	if err := Remove("../victim"); err == nil {
		t.Fatal("want an error for an id with a path separator")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("Remove deleted a file outside the dir: %v", err)
	}
}

func TestKindDefaultsToClaudeCode(t *testing.T) {
	// Records written before the deck knew about Codex carry no agent field.
	old := Agent{SessionID: "s1"}
	if old.AgentKind() != KindClaude {
		t.Errorf("a record without an agent = %q, want %q", old.AgentKind(), KindClaude)
	}
	if old.KindName() != "claude" {
		t.Errorf("KindName() = %q, want claude", old.KindName())
	}

	codex := Agent{SessionID: "s2", Kind: KindCodex}
	if codex.KindName() != "codex" {
		t.Errorf("KindName() = %q, want codex", codex.KindName())
	}

	// An agent the deck has never heard of still names itself.
	unknown := Agent{SessionID: "s3", Kind: Kind("gemini")}
	if unknown.KindName() != "gemini" {
		t.Errorf("KindName() = %q, want gemini", unknown.KindName())
	}
}

func TestLoadReadsTheAgentField(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENTDECK_DIR", dir)
	now := time.Now().Unix()
	writeFixture(t, dir, "s1.json", `{"session_id":"s1","agent":"codex","label":"deck","status":"running","started_at":1,"updated_at":`+itoa(now)+`}`)

	agents, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(agents) != 1 || agents[0].AgentKind() != KindCodex {
		t.Fatalf("Load lost the agent kind: %+v", agents)
	}
}
