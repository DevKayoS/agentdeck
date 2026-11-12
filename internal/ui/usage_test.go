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
	m.usage = usageState{
		ok: true,
		snap: usage.Snapshot{
			RecordedAt: now.Add(-30 * time.Second),
			Windows: []usage.Window{
				{Key: "session", Label: "5h sessao", Used: 24, ResetAt: now.Add(2*time.Hour + 13*time.Minute)},
				{Key: "weekly_all", Label: "7d todos", Used: 44, ResetAt: now.Add(4 * 24 * time.Hour)},
			},
		},
		tokensOK: true,
		tokens:   usage.Tokens{Total: 158318043, Output: 368487, Fresh: 4118189},
	}
	return m
}

func viewLines(m Model) []string {
	return strings.Split(ansi.Strip(m.View()), "\n")
}

func TestUsageBlockIsPinnedToTheBottom(t *testing.T) {
	m := usageModel(time.Now(), 40)
	lines := viewLines(m)
	if len(lines) != 40 {
		t.Fatalf("view has %d lines, want the full height 40", len(lines))
	}
	block := lines[40-len(m.usageBlock(30, time.Now())):]
	want := []string{"usage", "", "5h sessao", "━", "", "7d todos", "━", "", "hoje", "saída"}
	if len(block) != len(want) {
		t.Fatalf("block = %q", block)
	}
	for i, frag := range want {
		if frag == "" && strings.TrimSpace(block[i]) != "" {
			t.Errorf("line %d should be blank, got %q", i, block[i])
		}
		if frag != "" && !strings.Contains(block[i], frag) {
			t.Errorf("line %d = %q, want it to contain %q", i, block[i], frag)
		}
	}
}

func TestUsageWindowLineShowsShareAndReset(t *testing.T) {
	now := time.Now()
	m := usageModel(now, 40)
	line := ansi.Strip(m.usageWindowLine(m.usage.snap.Windows[0], now, 30))
	if !strings.Contains(line, "24%") || !strings.Contains(line, "↻ 2h1") {
		t.Errorf("window line = %q", line)
	}
	if lipgloss.Width(line) != 30 {
		t.Errorf("reset must reach the right edge, width = %d", lipgloss.Width(line))
	}
}

func TestTokensLinesShowTodaysCount(t *testing.T) {
	m := usageModel(time.Now(), 40)
	total := ansi.Strip(m.tokensLine(30))
	if !strings.Contains(total, "hoje") || !strings.Contains(total, "158M tokens") {
		t.Errorf("tokens line = %q", total)
	}
	detail := ansi.Strip(m.tokensDetail(30))
	if !strings.Contains(detail, "368k saída") || !strings.Contains(detail, "4,1M novos") {
		t.Errorf("tokens detail = %q", detail)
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

func TestTokensAloneStillShowTheBlock(t *testing.T) {
	m := usageModel(time.Now(), 40)
	m.usage.ok = false
	out := ansi.Strip(m.View())
	if !strings.Contains(out, "158M tokens") || strings.Contains(out, "5h sessao") {
		t.Errorf("tokens-only view:\n%s", out)
	}
}

func TestUsageHiddenWhenThereIsNothing(t *testing.T) {
	m := usageModel(time.Now(), 40)
	m.usage = usageState{}
	if strings.Contains(ansi.Strip(m.View()), "usage") {
		t.Error("no data must mean no usage block")
	}
}

func TestUsageHiddenWhenTheDeckIsTooShort(t *testing.T) {
	m := usageModel(time.Now(), 12)
	if m.usageReserve() != 0 {
		t.Errorf("reserve = %d on a 12-line deck", m.usageReserve())
	}
}

func TestUsageReservesRoomFromTheList(t *testing.T) {
	m := usageModel(time.Now(), 40)
	without := m
	without.usage = usageState{}
	want := without.listBudget() - len(m.usageBlock(30, time.Now())) - 1
	if got := m.listBudget(); got != want {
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
	line := ansi.Strip(m.usageWindowLine(w, now, 30))
	if !strings.Contains(line, "0%") || !strings.Contains(line, "renovou") {
		t.Errorf("renewed line = %q", line)
	}
}
