package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DevKayoS/agentdeck/internal/queue"
	"github.com/DevKayoS/agentdeck/internal/state"
)

func composeType(c Compose, msgs ...tea.KeyMsg) (Compose, bool) {
	quit := false
	for _, msg := range msgs {
		updated, cmd := c.Update(msg)
		c = updated.(Compose)
		if cmd != nil {
			if _, ok := cmd().(tea.QuitMsg); ok {
				quit = true
			}
		}
	}
	return c, quit
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestComposeTypedKeyNamesAreText(t *testing.T) {
	c := NewCompose(state.Agent{Label: "a"})
	c, quit := composeType(c, runes("ctrl+c"), runes("enter"), runes("esc"))
	if quit || string(c.buf) != "ctrl+centeresc" {
		t.Fatalf("quit=%v buf=%q", quit, string(c.buf))
	}
}

func TestComposeSubmitsWithNewlines(t *testing.T) {
	c := NewCompose(state.Agent{Label: "a"})
	c, quit := composeType(c,
		runes("um"), tea.KeyMsg{Type: tea.KeySpace}, runes("dois"),
		tea.KeyMsg{Type: tea.KeyCtrlJ}, runes("tres"),
		tea.KeyMsg{Type: tea.KeyEnter},
	)
	if !quit || c.Submitted != "um dois\ntres" {
		t.Fatalf("quit=%v submitted=%q", quit, c.Submitted)
	}
}

func TestComposeEscCancels(t *testing.T) {
	c := NewCompose(state.Agent{Label: "a"})
	c, quit := composeType(c, runes("x"), tea.KeyMsg{Type: tea.KeyEsc})
	if !quit || c.Submitted != "" {
		t.Fatalf("quit=%v submitted=%q", quit, c.Submitted)
	}
}

func TestComposeEmptyEnterDoesNothing(t *testing.T) {
	c := NewCompose(state.Agent{Label: "a"})
	if _, quit := composeType(c, tea.KeyMsg{Type: tea.KeyEnter}); quit {
		t.Fatal("empty prompt closed the popup")
	}
}

func TestDeckListsTheQueue(t *testing.T) {
	m := modelWithAgents(1)
	m.height = 40
	m.agents[0].Tmux.Pane = "%1"
	m.agents[0].Label = "meu agente"
	m.queued = []queue.Item{{ID: "1", Pane: "%1", Text: "faz a coisa"}, {ID: "2", Pane: "%1", Text: "outra"}}
	view := ansi.Strip(m.View())
	for _, want := range []string{"fila", "1 faz a coisa", "→ meu agente", "+2 ·"} {
		if !strings.Contains(view, want) {
			t.Errorf("deck missing %q:\n%s", want, view)
		}
	}
	if m.queueReserve() == 0 {
		t.Error("queue section reserved no room")
	}
}

func TestClearQueueAsksFirst(t *testing.T) {
	m := modelWithAgents(1)
	m.agents[0].Tmux.Pane = "%1"
	m.queued = []queue.Item{{ID: "1", Pane: "%1", Text: "x"}}
	m = press(m, "c")
	if !m.confirmC {
		t.Fatal("c did not ask")
	}
	m = press(m, "n")
	if m.confirmC || len(m.queued) != 1 {
		t.Fatal("n cleared the queue")
	}
}
