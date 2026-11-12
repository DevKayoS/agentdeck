package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/tmux"
)

func TestWindowTitlesNumberWindowsLikeTheStatusBar(t *testing.T) {
	titles := windowTitles(panes())

	want := map[string]string{"@1": "1 · kayo", "@2": "2 · torre", "@3": "3 · kayo"}
	for window, title := range want {
		if titles[window] != title {
			t.Errorf("titles[%s] = %q, want %q", window, titles[window], title)
		}
	}
}

func TestWindowTitlesNameShellWindowsAfterTheirFolder(t *testing.T) {
	titles := windowTitles([]tmux.Pane{
		{ID: "%1", Window: "@1", Session: "0", Index: 1, Name: "fish", Active: true, Command: "claude", Path: "/home/kayo/torre"},
	})
	if titles["@1"] != "1 · torre" {
		t.Errorf("title = %q, want the folder in place of the shell name", titles["@1"])
	}
}

func TestWindowTitlesLeadWithTheSessionWhenThereAreSeveral(t *testing.T) {
	titles := windowTitles([]tmux.Pane{
		{ID: "%1", Window: "@1", Session: "0", Index: 1, Name: "torre", Active: true},
		{ID: "%2", Window: "@2", Session: "work", Index: 1, Name: "api", Active: true},
	})
	if titles["@1"] != "0:1 · torre" || titles["@2"] != "work:1 · api" {
		t.Errorf("titles = %v, want session-qualified names", titles)
	}
}

func TestWindowTitlesSkipPopupSessions(t *testing.T) {
	titles := windowTitles([]tmux.Pane{
		{ID: "%1", Window: "@1", Session: "0", Index: 1, Name: "torre", Active: true},
		{ID: "%2", Window: "@2", Session: "hatch-torre-1", Index: 1, Name: "claude", Active: true},
	})
	if _, ok := titles["@2"]; ok {
		t.Errorf("titles = %v, want no group for a popup session", titles)
	}
	if titles["@1"] != "1 · torre" {
		t.Errorf("a popup session must not make the deck think there are two sessions: %v", titles)
	}
}

func groupedModel() Model {
	m := New()
	m.width, m.height = 30, 40
	now := time.Now().Unix()
	m.agents = []state.Agent{
		{SessionID: "a", Label: "agente-a", Status: state.StatusDone, UpdatedAt: now, Tmux: state.Tmux{Pane: "%1"}},
		{SessionID: "b", Label: "agente-b", Status: state.StatusDone, UpdatedAt: now, Tmux: state.Tmux{Pane: "%2"}},
		{SessionID: "c", Label: "agente-c", Status: state.StatusDone, UpdatedAt: now, Tmux: state.Tmux{Pane: "%3"}},
	}
	m.windows = map[string]string{"%1": "@1", "%2": "@1", "%3": "@2", "%9": "@2"}
	m.titles = map[string]string{"@1": "1 · lamp", "@2": "2 · torre"}
	return m
}

func TestViewGroupsRowsUnderTheirWindow(t *testing.T) {
	out := groupedModel().View()

	if strings.Count(out, "1 · lamp") != 1 || strings.Count(out, "2 · torre") != 1 {
		t.Fatalf("want one heading per window:\n%s", out)
	}
	order := []string{"1 · lamp", "agente-a", "agente-b", "2 · torre", "agente-c"}
	last := -1
	for _, want := range order {
		at := strings.Index(out, want)
		if at <= last {
			t.Fatalf("%q out of order:\n%s", want, out)
		}
		last = at
	}
}

func TestViewIsFlatWithoutTmuxWindows(t *testing.T) {
	m := groupedModel()
	m.titles = nil
	if out := m.View(); strings.Contains(out, "·  ") || strings.Contains(out, noWindowTitle) {
		t.Errorf("a deck outside tmux must not invent groups:\n%s", out)
	}
}

func TestAgentsWithoutAWindowAreGroupedApart(t *testing.T) {
	m := groupedModel()
	m.agents = append(m.agents, state.Agent{SessionID: "d", Label: "solto", UpdatedAt: time.Now().Unix()})
	if out := m.View(); !strings.Contains(out, noWindowTitle) {
		t.Errorf("want a heading for pane-less agents:\n%s", out)
	}
}

func TestOwnWindowIsTheOneTheDeckSitsIn(t *testing.T) {
	m := groupedModel()
	m.selfPane = "%9"
	if m.inOwnWindow(0) || !m.inOwnWindow(2) {
		t.Error("the deck's own window is @2, holding row 2 only")
	}
}

func TestGroupedListScrollsWithinTheHeight(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	now := time.Now().Unix()
	m.windows, m.titles = map[string]string{}, map[string]string{}
	for i := 0; i < 20; i++ {
		pane, window := fmt.Sprintf("%%%d", i), fmt.Sprintf("@%d", i/2)
		m.agents = append(m.agents, state.Agent{SessionID: pane, Label: fmt.Sprintf("agente-%d", i), UpdatedAt: now, Tmux: state.Tmux{Pane: pane}})
		m.windows[pane] = window
		m.titles[window] = fmt.Sprintf("%d · w", i/2)
	}

	for _, cursor := range []int{0, 7, 19} {
		m.cursor = cursor
		out := m.View()
		if !strings.Contains(out, fmt.Sprintf("agente-%d", cursor)) {
			t.Errorf("cursor %d must be on screen:\n%s", cursor, out)
		}
		if lines := strings.Count(out, "\n") + 1; lines > m.height {
			t.Errorf("cursor %d: rendered %d lines into a %d line pane:\n%s", cursor, lines, m.height, out)
		}
	}
}

func TestEveryPaneRunningSomethingGetsARow(t *testing.T) {
	split := []tmux.Pane{
		{ID: "%0", Window: "@0", Session: "0", Index: 1, Name: "fish", Command: "claude", Path: "/home/kayo/a"},
		{ID: "%32", Window: "@0", Session: "0", Index: 1, Name: "fish", Command: "claude", Path: "/home/kayo/b"},
		{ID: "%49", Window: "@0", Session: "0", Index: 1, Name: "fish", Command: "fish", Start: "agentdeck", Path: "/home/kayo"},
		{ID: "%6", Window: "@0", Session: "0", Index: 1, Name: "fish", Active: true, Command: "claude", Path: "/home/kayo/c"},
		{ID: "%7", Window: "@0", Session: "0", Index: 1, Name: "fish", Command: "fish", Path: "/home/kayo"},
	}
	agents := []state.Agent{{SessionID: "x", Label: "com registro", Tmux: state.Tmux{Pane: "%32"}}}

	got := merge(agents, split)

	ids := make([]string, 0, len(got))
	for _, row := range got {
		ids = append(ids, row.Tmux.Pane)
	}
	if strings.Join(ids, " ") != "%0 %32 %6" {
		t.Errorf("rows = %v, want every agent pane in pane order, no idle shell, no deck", ids)
	}
	if got[1].Label != "com registro" {
		t.Errorf("the pane with a record must keep it: %+v", got[1])
	}
}
