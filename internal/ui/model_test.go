package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/state"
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
