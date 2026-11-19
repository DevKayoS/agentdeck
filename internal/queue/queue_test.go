package queue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DevKayoS/agentdeck/internal/state"
)

func setup(t *testing.T) (sent *[]string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AGENTDECK_DIR", filepath.Join(root, "agents"))
	t.Setenv("AGENTDECK_QUEUE_DIR", filepath.Join(root, "queue"))
	var got []string
	old := Sender
	Sender = func(pane, text string) error {
		got = append(got, pane+":"+text)
		return nil
	}
	t.Cleanup(func() { Sender = old })
	return &got
}

func writeAgent(t *testing.T, pane string, status state.Status, updated time.Time) {
	t.Helper()
	dir := state.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(state.Agent{
		SessionID: "s" + pane[1:],
		Label:     "agente",
		Status:    status,
		Tmux:      state.Tmux{Pane: pane},
		StartedAt: updated.Unix(),
		UpdatedAt: updated.Unix(),
	})
	if err := os.WriteFile(filepath.Join(dir, "s"+pane[1:]+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListKeepsArrivalOrder(t *testing.T) {
	setup(t)
	for _, text := range []string{"um", "dois", "tres"} {
		if _, err := Add("%1", "a", text); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Add("%2", "b", "outro"); err != nil {
		t.Fatal(err)
	}
	items := ForPane("%1")
	if len(items) != 3 || items[0].Text != "um" || items[2].Text != "tres" {
		t.Fatalf("ForPane = %+v", items)
	}
	if len(List()) != 4 {
		t.Fatalf("List has %d items", len(List()))
	}
}

func TestAddRejectsEmptyText(t *testing.T) {
	setup(t)
	if _, err := Add("%1", "a", "   "); err == nil {
		t.Error("empty item was queued")
	}
}

func TestKickSendsOneItemPerTurn(t *testing.T) {
	sent := setup(t)
	writeAgent(t, "%1", state.StatusDone, time.Now().Add(-10*time.Second))
	Add("%1", "a", "primeiro")
	Add("%1", "a", "segundo")

	if ok, err := Kick("%1"); !ok || err != nil {
		t.Fatalf("first kick = %v, %v", ok, err)
	}
	// The agent has not reported anything since: the prompt is still going in.
	if ok, _ := Kick("%1"); ok {
		t.Fatal("second kick sent before the agent took the first prompt")
	}
	if len(*sent) != 1 || (*sent)[0] != "%1:primeiro" {
		t.Fatalf("sent = %v", *sent)
	}
	if left := ForPane("%1"); len(left) != 1 || left[0].Text != "segundo" {
		t.Fatalf("left = %+v", left)
	}

	// The agent ran and finished again: the next one goes.
	writeAgent(t, "%1", state.StatusDone, time.Now().Add(5*time.Second))
	old := Settle
	Settle = -time.Hour
	defer func() { Settle = old }()
	if ok, _ := Kick("%1"); !ok {
		t.Fatal("kick after the next Stop sent nothing")
	}
	if len(ForPane("%1")) != 0 {
		t.Fatal("queue not drained")
	}
}

func TestKickLeavesBusyAgentsAlone(t *testing.T) {
	sent := setup(t)
	for _, status := range []state.Status{state.StatusRunning, state.StatusWaiting} {
		writeAgent(t, "%1", status, time.Now().Add(-10*time.Second))
		Add("%1", "a", "x")
		if ok, _ := Kick("%1"); ok {
			t.Errorf("sent to a %s agent", status)
		}
	}
	if len(*sent) != 0 {
		t.Fatalf("sent = %v", *sent)
	}
}

func TestKickWaitsForTheAgentToSettle(t *testing.T) {
	setup(t)
	writeAgent(t, "%1", state.StatusDone, time.Now())
	Add("%1", "a", "x")
	if ok, _ := Kick("%1"); ok {
		t.Error("sent the moment the agent stopped")
	}
}

func TestKickWithoutAgentKeepsTheItem(t *testing.T) {
	setup(t)
	Add("%9", "a", "x")
	if ok, _ := Kick("%9"); ok {
		t.Error("sent to a pane with no agent")
	}
	if len(ForPane("%9")) != 1 {
		t.Error("item lost")
	}
}

func TestClear(t *testing.T) {
	setup(t)
	Add("%1", "a", "x")
	Add("%1", "a", "y")
	Add("%2", "b", "z")
	if n := Clear("%1"); n != 2 {
		t.Errorf("cleared %d", n)
	}
	if len(List()) != 1 {
		t.Error("cleared another pane's items")
	}
}
