package ui

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/lipgloss"

	"github.com/DevKayoS/agentdeck/internal/queue"
)

// queueShown is how many queued items the deck lists before summarising the
// rest as a count: the list of agents is what the column is for.
const queueShown = 4

// kicking keeps one deck from starting a second round of kicks while the
// first is still pasting.
var kicking atomic.Bool

// kickQueue lets the queue hand out whatever is ready. The hook does this when
// an agent stops; the deck doing it too covers an agent whose hook never ran,
// and a deck hidden away never blocks it. Every kicker takes the same lock,
// so any number of decks doing this sends each prompt once.
func kickQueue(items []queue.Item) {
	if len(items) == 0 || !kicking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer kicking.Store(false)
		queue.KickAll()
	}()
}

// queuedFor counts the items waiting for a pane.
func (m Model) queuedFor(pane string) int {
	if pane == "" {
		return 0
	}
	n := 0
	for _, item := range m.queued {
		if item.Pane == pane {
			n++
		}
	}
	return n
}

// labelFor names the agent an item is waiting for: its current name when it
// is still on the deck, the name it had when the item was queued otherwise.
func (m Model) labelFor(item queue.Item) string {
	for _, agent := range m.agents {
		if agent.Tmux.Pane == item.Pane && agent.Status != "terminal" {
			return agent.Label
		}
	}
	if item.Label != "" {
		return item.Label + " (fechado)"
	}
	return item.Pane
}

// queueBlock is the "fila" section: a heading with the count, then each item
// on one line with the agent it is for under it.
func (m Model) queueBlock(width int) []string {
	if len(m.queued) == 0 {
		return nil
	}
	count := m.styles.count.Render(fmt.Sprintf("%d", len(m.queued)))
	title := m.styles.header.Render("fila")
	fill := max(width-lipgloss.Width(title)-lipgloss.Width(count)-2, 1)
	lines := []string{title + " " + m.styles.rule.Render(strings.Repeat("─", fill)) + " " + count}

	shown := m.queued
	if len(shown) > queueShown {
		shown = shown[:queueShown]
	}
	for i, item := range shown {
		lines = append(lines,
			m.styles.label.Render(truncate(fmt.Sprintf("%d %s", i+1, oneLine(item.Text)), width)),
			m.styles.sub.Render(truncate("  → "+m.labelFor(item), width)),
		)
	}
	if rest := len(m.queued) - len(shown); rest > 0 {
		lines = append(lines, m.styles.help.Render(truncate(fmt.Sprintf("  +%d na fila", rest), width)))
	}
	return lines
}

// queueReserve is what the section costs the list, or nothing when the deck
// is too short to spare it.
func (m Model) queueReserve() int {
	lines := len(m.queueBlock(listWidth))
	if lines == 0 || m.height < listChrome+m.usageReserve()+lines+1+rowLines {
		return 0
	}
	return lines + 1
}
