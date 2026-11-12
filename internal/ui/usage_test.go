package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/usage"
)

func usageModel(now time.Time, height int) Model {
	m := New()
	m.width, m.height = 30, height
	m.agents = []state.Agent{{SessionID: "a", Label: "um", Status: state.StatusDone, UpdatedAt: now.Unix()}}
	m.usage = usageState{ok: true, snap: usage.Snapshot{
		RecordedAt: now.Add(-30 * time.Second),
		Windows: []usage.Window{
			{Key: "session", Label: "5h sessao", Used: 24, ResetAt: now.Add(2*time.Hour + 13*time.Minute)},
			{Key: "weekly_all", Label: "7d todos", Used: 44, ResetAt: now.Add(4 * 24 * time.Hour)},
		},
	}}
	return m
}

func TestUsageBlockIsPinnedToTheBottom(t *testing.T) {
	m := usageModel(time.Now(), 40)
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if len(lines) != 40 {
		t.Fatalf("view has %d lines, want the full height 40", len(lines))
	}
	if !strings.HasPrefix(lines[37], "usage") {
		t.Errorf("header line = %q", lines[37])
	}
	if !strings.Contains(lines[38], "5h sessao") || !strings.Contains(lines[38], "24%") || !strings.Contains(lines[38], "2h1") {
		t.Errorf("session line = %q", lines[38])
	}
	if !strings.Contains(lines[39], "7d todos") || !strings.Contains(lines[39], "44%") {
		t.Errorf("weekly line = %q", lines[39])
	}
}

func TestUsageLinesFitTheColumn(t *testing.T) {
	now := time.Now()
	m := usageModel(now, 40)
	for _, line := range m.usageBlock(30, now) {
		if w := lipgloss.Width(line); w > 30 {
			t.Errorf("line %q is %d wide", ansi.Strip(line), w)
		}
	}
}

func TestUsageHiddenWhenThereIsNoSnapshot(t *testing.T) {
	m := usageModel(time.Now(), 40)
	m.usage = usageState{}
	if strings.Contains(ansi.Strip(m.View()), "usage") {
		t.Error("no snapshot must mean no usage block")
	}
}

func TestUsageHiddenWhenTheDeckIsTooShort(t *testing.T) {
	m := usageModel(time.Now(), 10)
	if m.usageReserve() != 0 {
		t.Errorf("reserve = %d on a 10-line deck", m.usageReserve())
	}
}

func TestUsageReservesRoomFromTheList(t *testing.T) {
	m := usageModel(time.Now(), 40)
	without := m
	without.usage = usageState{}
	if got, want := m.listBudget(), without.listBudget()-4; got != want {
		t.Errorf("listBudget = %d, want %d", got, want)
	}
}

func TestUsageShowsReadErrors(t *testing.T) {
	m := usageModel(time.Now(), 40)
	m.usage = usageState{err: "usage invalido: x"}
	if !strings.Contains(ansi.Strip(m.View()), "usage invalido") {
		t.Error("read error must be visible")
	}
}

func TestResetText(t *testing.T) {
	now := time.Date(2026, 11, 12, 11, 0, 0, 0, time.Local)
	cases := []struct {
		reset   time.Time
		renewed bool
		want    string
	}{
		{now.Add(45 * time.Minute), false, "45m"},
		{now.Add(2*time.Hour + 5*time.Minute), false, "2h05m"},
		{time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local), false, "seg 10h"},
		{now, true, "renovou"},
	}
	for _, tc := range cases {
		if got := resetText(usage.Window{ResetAt: tc.reset}, now, tc.renewed); got != tc.want {
			t.Errorf("resetText(%v) = %q, want %q", tc.reset, got, tc.want)
		}
	}
}

func TestRenewedWindowReadsAsEmpty(t *testing.T) {
	now := time.Now()
	m := usageModel(now, 40)
	w := usage.Window{Key: "session", Label: "5h sessao", Used: 90, ResetAt: now.Add(-time.Minute)}
	line := ansi.Strip(m.usageWindowLine(w, now, 30, 9))
	if !strings.Contains(line, "0%") || !strings.Contains(line, "renovou") {
		t.Errorf("renewed line = %q", line)
	}
}
