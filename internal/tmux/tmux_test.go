package tmux

import "testing"

func TestParsePaneRejectsShortLines(t *testing.T) {
	if _, ok := parsePane("%1\t@1\t0\t1\tname\t1\tfish\t\t/home/kayo"); ok {
		t.Error("a line missing a field must not parse")
	}
	pane, ok := parsePane("%1\t@1\t0\t3\tkayo\t1\tfish\t\t/home/kayo/my dir\t4817")
	if !ok {
		t.Fatal("a complete line must parse")
	}
	if pane.Index != 3 || !pane.Active || pane.Path != "/home/kayo/my dir" {
		t.Errorf("parsed %+v, want index 3, active, and the spaced path intact", pane)
	}
	if pane.PID != 4817 {
		t.Errorf("parsed pid %d, want 4817", pane.PID)
	}
}

func TestWindowIsSpentOnceOnlySidebarsRemain(t *testing.T) {
	panes := []Pane{
		{ID: "%1", Window: "@1", Command: "fish", Start: "agentdeck"},
		{ID: "%2", Window: "@1", Command: "claude"},
		{ID: "%3", Window: "@2", Command: "fish"},
	}

	if !windowIsSpent(panes, "@1", "%2") {
		t.Error("killing the only agent leaves a lone sidebar, which is nothing")
	}
	if windowIsSpent(panes, "@2", "%9") {
		t.Error("a window with a live shell is still worth keeping")
	}
	if windowIsSpent(panes, "@1", "%1") {
		t.Error("killing the sidebar itself must leave the window alone")
	}
}

func TestASidebarIsFoundEvenBehindTheLoginShell(t *testing.T) {
	// tmux runs "agentdeck" through the user's shell, so the pane reports the
	// shell as its current command and only the start command gives it away.
	behind := Pane{Command: "fish", Start: "agentdeck"}
	direct := Pane{Command: "agentdeck", Start: "agentdeck"}
	plain := Pane{Command: "fish"}

	if !behind.IsSidebar() || !direct.IsSidebar() {
		t.Error("both shapes of a deck pane must count as a sidebar")
	}
	if plain.IsSidebar() {
		t.Error("a plain shell is not a sidebar")
	}
}

func TestPopupSessionsAreRecognisedByName(t *testing.T) {
	for _, name := range []string{"hatch-agentdeck-1a2b3c", "scratch-torre-9f8e7d"} {
		if !IsPopupSession(name) {
			t.Errorf("%q is a popup session", name)
		}
	}
	for _, name := range []string{"0", "main", "hatchery", ""} {
		if IsPopupSession(name) {
			t.Errorf("%q is an ordinary session", name)
		}
	}
	if !(Pane{Session: "scratch-x-1"}).InPopupSession() {
		t.Error("a pane in a scratch session lives in a popup")
	}
}
