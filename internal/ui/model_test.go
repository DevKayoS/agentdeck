package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/tmux"
)

func modelWithAgents(n int) Model {
	m := New()
	m.width, m.height = 30, 20
	for i := 0; i < n; i++ {
		m.agents = append(m.agents, state.Agent{
			SessionID: string(rune('a' + i)),
			Label:     "agente",
			Status:    state.StatusIdle,
			UpdatedAt: time.Now().Unix(),
		})
	}
	return m
}

func press(m Model, key string) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return updated.(Model)
}

func TestCursorStaysInBounds(t *testing.T) {
	m := modelWithAgents(2)

	m = press(m, "k")
	if m.cursor != 0 {
		t.Errorf("cursor went above the first row: %d", m.cursor)
	}

	m = press(press(press(m, "j"), "j"), "j")
	if m.cursor != 1 {
		t.Errorf("cursor went past the last row: %d", m.cursor)
	}
}

func TestPollShrinksCursorWhenAgentsDisappear(t *testing.T) {
	m := modelWithAgents(3)
	m.cursor = 2

	updated, _ := m.Update(pollMsg{agents: nil})
	if got := updated.(Model).cursor; got != 0 {
		t.Errorf("cursor = %d after all agents left, want 0", got)
	}
}

func TestKillAsksForConfirmation(t *testing.T) {
	m := press(modelWithAgents(1), "x")
	if !m.confirmX {
		t.Fatal("x must arm a confirmation instead of killing straight away")
	}

	m = press(m, "n")
	if m.confirmX {
		t.Error("any key other than y must cancel the confirmation")
	}
}

func TestKillIsNotArmedWithoutAgents(t *testing.T) {
	if press(modelWithAgents(0), "x").confirmX {
		t.Error("x with no agents must not arm a confirmation")
	}
}

func TestQuitOnQ(t *testing.T) {
	m := modelWithAgents(1)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if !updated.(Model).quitting {
		t.Error("q must set quitting")
	}
	if cmd == nil {
		t.Error("q must return the quit command")
	}
}

func TestNewAgentNeedsConfiguredCommand(t *testing.T) {
	m := modelWithAgents(1)
	m.newCmd = ""
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if cmd == nil {
		t.Fatal("n must report something when no command is configured")
	}
	msg, ok := cmd().(flashMsg)
	if !ok || msg.text == "" {
		t.Fatalf("want a flash message, got %#v", cmd())
	}
}

func TestFlashClears(t *testing.T) {
	m := modelWithAgents(1)
	withFlash, _ := m.Update(flashMsg{text: "oi"})
	if withFlash.(Model).flash != "oi" {
		t.Fatal("flash not stored")
	}
	cleared, _ := withFlash.(Model).Update(clearFlashMsg{})
	if cleared.(Model).flash != "" {
		t.Error("flash must clear on the timer")
	}
}

func TestSpinnerOnlyTicksWhileAnAgentRuns(t *testing.T) {
	m := modelWithAgents(1)
	if m.spinning {
		t.Fatal("a fresh deck must not be spinning")
	}

	running := []state.Agent{{SessionID: "a", Label: "x", Status: state.StatusRunning, UpdatedAt: time.Now().Unix()}}
	withRunner, _ := m.Update(pollMsg{agents: running})
	if !withRunner.(Model).spinning {
		t.Error("a running agent must start the spinner")
	}

	idle := []state.Agent{{SessionID: "a", Label: "x", Status: state.StatusDone, UpdatedAt: time.Now().Unix()}}
	settled, _ := withRunner.(Model).Update(pollMsg{agents: idle})
	stopped, cmd := settled.(Model).Update(spinMsg{})
	if stopped.(Model).spinning {
		t.Error("the spinner must stop once no agent is running")
	}
	if cmd != nil {
		t.Error("a stopped spinner must not schedule another tick")
	}
}

func TestPollBacksOffWhenNothingRuns(t *testing.T) {
	m := modelWithAgents(1)
	if got := m.pollInterval(); got != idlePollInterval {
		t.Errorf("idle deck polls every %v, want %v", got, idlePollInterval)
	}

	m.agents[0].Status = state.StatusRunning
	if got := m.pollInterval(); got != activePollInterval {
		t.Errorf("busy deck polls every %v, want %v", got, activePollInterval)
	}
}

func TestPollMarksTheAgentSharingOurWindow(t *testing.T) {
	m := modelWithAgents(3)
	m.selfPane = "%1"
	m.agents[0].Tmux.Pane = "%9"
	m.agents[1].Tmux.Pane = "%2"
	m.agents[2].Tmux.Pane = ""

	updated, _ := m.Update(pollMsg{
		agents:  m.agents,
		windows: map[string]string{"%1": "@4", "%2": "@4", "%9": "@7"},
	})
	got := updated.(Model)

	if got.current != 1 {
		t.Errorf("current = %d, want the agent in window @4 (1)", got.current)
	}
	if got.cursor != 1 {
		t.Errorf("cursor = %d, want it to open on the current agent", got.cursor)
	}
}

func TestCursorStopsFollowingTheCurrentAgentOnceMoved(t *testing.T) {
	m := modelWithAgents(2)
	m.selfPane = "%1"
	m.agents[1].Tmux.Pane = "%2"
	windows := map[string]string{"%1": "@4", "%2": "@4"}

	updated, _ := m.Update(pollMsg{agents: m.agents, windows: windows})
	m = press(updated.(Model), "k")
	if m.cursor != 0 {
		t.Fatalf("cursor = %d after k, want 0", m.cursor)
	}

	updated, _ = m.Update(pollMsg{agents: m.agents, windows: windows})
	if got := updated.(Model).cursor; got != 0 {
		t.Errorf("cursor = %d, want the manual move to stick", got)
	}
}

func TestCurrentIsUnsetWithoutATmuxWindow(t *testing.T) {
	m := modelWithAgents(2)
	m.selfPane = ""

	updated, _ := m.Update(pollMsg{agents: m.agents, windows: nil})
	if got := updated.(Model).current; got != -1 {
		t.Errorf("current = %d, want -1", got)
	}
}

func panes() []tmux.Pane {
	return []tmux.Pane{
		{ID: "%1", Window: "@1", Session: "0", Index: 1, Name: "fish", Active: true, Command: "fish", Path: "/home/kayo"},
		{ID: "%2", Window: "@2", Session: "0", Index: 2, Name: "torre", Active: true, Command: "claude", Path: "/home/kayo/torre"},
		{ID: "%3", Window: "@2", Session: "0", Index: 2, Name: "torre", Command: "agentdeck", Path: "/home/kayo/torre"},
		{ID: "%4", Window: "@3", Session: "0", Index: 3, Name: "kayo", Active: true, Command: "fish", Path: "/home/kayo/agentdeck"},
	}
}

func TestTerminalsFillTheWindowsWithoutAgents(t *testing.T) {
	agents := []state.Agent{{SessionID: "a", Label: "torre", Tmux: state.Tmux{Pane: "%2"}}}

	got := merge(agents, panes())

	if len(got) != 3 {
		t.Fatalf("got %d rows, want the agent plus two terminals: %v", len(got), got)
	}
	if got[0].Label != "kayo" || got[0].Status != state.StatusTerminal {
		t.Errorf("row 0 = %+v, want the window 1 terminal named after its folder", got[0])
	}
	if got[1].Label != "torre" || got[1].Status == state.StatusTerminal {
		t.Errorf("row 1 = %+v, want the agent in window 2", got[1])
	}
	if got[2].Label != "kayo" || got[2].Tmux.Pane != "%4" {
		t.Errorf("row 2 = %+v, want the window 3 terminal", got[2])
	}
}

func TestTerminalsSkipSidebarOnlyWindows(t *testing.T) {
	only := []tmux.Pane{{ID: "%9", Window: "@9", Session: "0", Index: 9, Name: "kayo", Active: true, Command: "agentdeck", Path: "/home/kayo"}}
	if got := merge(nil, only); len(got) != 0 {
		t.Errorf("got %v, want no row for a window holding only the sidebar", got)
	}
}

func TestAgentsWithoutAPaneKeepTheirPlace(t *testing.T) {
	agents := []state.Agent{{SessionID: "a", Label: "solto", StartedAt: 5}}

	got := merge(agents, panes())

	if len(got) != 4 || got[3].Label != "solto" {
		t.Errorf("got %v, want the pane-less agent last", got)
	}
}

func TestTerminalPrefersTheWindowsRealWork(t *testing.T) {
	panes := []tmux.Pane{
		{ID: "%1", Window: "@6", Session: "0", Index: 6, Name: "kayo", Active: true, Command: "fish", Path: "/home/kayo"},
		{ID: "%2", Window: "@6", Session: "0", Index: 6, Name: "kayo", Command: "torre", Path: "/home/kayo/torre"},
	}

	got := merge(nil, panes)

	if len(got) != 1 {
		t.Fatalf("got %d rows, want one per window: %v", len(got), got)
	}
	if got[0].Tmux.Pane != "%2" || got[0].Tool != "torre" {
		t.Errorf("row = %+v, want the pane running torre", got[0])
	}
	if got[0].Label != "torre" {
		t.Errorf("label = %q, want the program that is running", got[0].Label)
	}
}

func TestTerminalKeepsTheWindowNameWhenItIsNotADefault(t *testing.T) {
	panes := []tmux.Pane{
		{ID: "%1", Window: "@1", Session: "0", Index: 1, Name: "deploys", Active: true, Command: "fish", Path: "/home/kayo"},
	}

	if got := merge(nil, panes); got[0].Label != "deploys" {
		t.Errorf("label = %q, want the window name the user chose", got[0].Label)
	}
}

func TestBrowsingZoomsOnlyWhenThereIsNoRoomToPreview(t *testing.T) {
	narrow := New()
	narrow.hasTmux, narrow.selfPane, narrow.width = true, "%1", 30
	if !narrow.shouldZoom() {
		t.Error("a 30 column sidebar has to take the window over to preview")
	}

	wide := narrow
	wide.width = 120
	if wide.shouldZoom() {
		t.Error("a pane that already fits a preview must not zoom")
	}

	popup := narrow
	popup.popup = true
	if popup.shouldZoom() {
		t.Error("a popup is already floating over the window")
	}

	loose := narrow
	loose.hasTmux, loose.selfPane = false, ""
	if loose.shouldZoom() {
		t.Error("without a tmux pane there is nothing to zoom")
	}
}

func TestZoomIsDroppedOnTheWayOut(t *testing.T) {
	m := modelWithAgents(2)
	m.hasTmux, m.selfPane, m.width, m.zoomed = true, "%1", 30, true

	if got := press(m, "q"); got.zoomed {
		t.Error("quitting must hand the window back")
	}
	if got := press(m, "enter"); got.zoomed {
		t.Error("entering an agent must hand the window back")
	}
}

func TestDisablingZoomKeepsTheSidebarPut(t *testing.T) {
	t.Setenv("AGENTDECK_ZOOM", "0")
	m := New()
	m.hasTmux, m.selfPane, m.width = true, "%1", 30

	if m.shouldZoom() {
		t.Error("AGENTDECK_ZOOM=0 must keep the deck in its lane")
	}
}

func TestLosingFocusHandsTheWindowBack(t *testing.T) {
	m := modelWithAgents(2)
	m.hasTmux, m.selfPane, m.width, m.zoomed = true, "%1", 30, true

	updated, _ := m.Update(tea.BlurMsg{})
	if updated.(Model).zoomed {
		t.Error("clicking away from a zoomed deck must not leave the window covered")
	}
}

func TestLiveDropsAgentsWhosePaneIsGone(t *testing.T) {
	agents := []state.Agent{
		{SessionID: "alive", Tmux: state.Tmux{Pane: "%1"}},
		{SessionID: "dead", Tmux: state.Tmux{Pane: "%31"}},
		{SessionID: "no-pane"},
	}
	panes := []tmux.Pane{{ID: "%1", Window: "@1"}}

	got := live(agents, panes)
	if len(got) != 2 {
		t.Fatalf("want the dead pane dropped, got %+v", got)
	}
	if got[0].SessionID != "alive" || got[1].SessionID != "no-pane" {
		t.Fatalf("wrong rows survived: %+v", got)
	}
}

func TestLiveKeepsEverythingWhenTmuxSaysNothing(t *testing.T) {
	agents := []state.Agent{{SessionID: "a", Tmux: state.Tmux{Pane: "%1"}}}
	if got := live(agents, nil); len(got) != 1 {
		t.Fatalf("an unreachable tmux must not empty the deck, got %+v", got)
	}
}

func TestTerminalLabelNamesTheSSHHost(t *testing.T) {
	pane := tmux.Pane{ID: "%9", Command: "ssh", Name: "ssh", Path: "/home/kayo"}
	if got := terminalLabel(pane, "prod-services"); got != "prod-services" {
		t.Errorf("got %q, want the host prod-services", got)
	}
}

func TestTerminalLabelFallsBackToSSHWhenTheHostIsUnknown(t *testing.T) {
	pane := tmux.Pane{ID: "%9", Command: "ssh", Name: "ssh", Path: "/home/kayo"}
	if got := terminalLabel(pane, ""); got != "ssh" {
		t.Errorf("got %q, want ssh", got)
	}
}

func TestTerminalLabelIgnoresAHostWhenNothingIsRunning(t *testing.T) {
	// A shell prompt is named by its folder; a stale host must not hijack it.
	pane := tmux.Pane{ID: "%9", Command: "fish", Name: "fish", Path: "/home/kayo/torre"}
	if got := terminalLabel(pane, "prod-services"); got != "torre" {
		t.Errorf("got %q, want torre", got)
	}
}

func gitRepo(t *testing.T, branch string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := []byte("ref: refs/heads/" + branch + "\n")
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), head, 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestTerminalCarriesTheBranchItsProgramIsOn(t *testing.T) {
	repo := gitRepo(t, "IS-2942")
	pane := tmux.Pane{ID: "%9", Window: "@6", Command: "nvim", Name: "nvim", Path: repo}
	if got := terminal(pane); got.Branch != "IS-2942" || got.Label != "nvim" {
		t.Errorf("terminal() = label %q branch %q, want nvim on IS-2942", got.Label, got.Branch)
	}
}

func TestTerminalLeavesTheBranchOffShellsAndSSH(t *testing.T) {
	repo := gitRepo(t, "IS-2942")
	for _, command := range []string{"fish", "ssh"} {
		pane := tmux.Pane{ID: "%9", Window: "@6", Command: command, Name: command, Path: repo}
		if got := terminal(pane); got.Branch != "" {
			t.Errorf("terminal(%s).Branch = %q, want none", command, got.Branch)
		}
	}
}

func TestTerminalLabelKeepsNamingOtherPrograms(t *testing.T) {
	pane := tmux.Pane{ID: "%9", Command: "torre", Name: "fish", Path: "/home/kayo/torre"}
	if got := terminalLabel(pane, ""); got != "torre" {
		t.Errorf("got %q, want torre", got)
	}
}

func TestTerminalsSkipPopupSessions(t *testing.T) {
	popups := []tmux.Pane{
		{ID: "%7", Window: "@7", Session: "scratch-kayo-1a2b3c", Index: 1, Name: "fish", Active: true, Command: "fish", Path: "/home/kayo"},
		{ID: "%8", Window: "@8", Session: "hatch-kayo-1a2b3c", Index: 1, Name: "claude", Active: true, Command: "claude", Path: "/home/kayo"},
	}
	if got := merge(nil, popups); len(got) != 0 {
		t.Errorf("got %v, want no terminal rows for windows that live in a popup", got)
	}
}

func TestAgentsInAPopupSessionStayListed(t *testing.T) {
	popup := []tmux.Pane{{ID: "%8", Window: "@8", Session: "hatch-kayo-1a2b3c", Index: 1, Name: "claude", Active: true, Command: "claude", Path: "/home/kayo"}}
	agents := []state.Agent{{SessionID: "a", Label: "flutuante", Tmux: state.Tmux{Pane: "%8"}}}

	got := merge(agents, popup)

	if len(got) != 1 || got[0].Label != "flutuante" {
		t.Errorf("got %v, want the popup agent listed like any other", got)
	}
}

func TestQuestionMarkTogglesTheKeySheet(t *testing.T) {
	m := press(modelWithAgents(1), "?")
	if !m.showKeys {
		t.Fatal("? must open the key sheet")
	}
	if got := m.View(); !strings.Contains(got, "Alt+c") || !strings.Contains(got, "Alt+\\") {
		t.Errorf("view = %q, want the tmux shortcuts listed", got)
	}
	if m = press(m, "?"); m.showKeys {
		t.Error("? again must close the key sheet")
	}
}

func TestQuitClosesTheKeySheetBeforeTheDeck(t *testing.T) {
	m := press(press(modelWithAgents(1), "?"), "q")
	if m.showKeys || m.quitting {
		t.Errorf("showKeys=%v quitting=%v, want the sheet closed and the deck still up", m.showKeys, m.quitting)
	}
}
