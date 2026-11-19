package ui

import (
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DevKayoS/agentdeck/internal/queue"
	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/theme"
	"github.com/DevKayoS/agentdeck/internal/tmux"
)

// ResolveTarget is the agent a prompt queued from `pane` is meant for: the
// agent in that pane, or — when the popup was opened from the sidebar or a
// shell beside an agent — the agent sharing its window.
func ResolveTarget(pane string) (state.Agent, error) {
	if pane == "" {
		return state.Agent{}, errors.New("sem pane: abra pelo Alt+q dentro do tmux")
	}
	if agent, ok := queue.AgentIn(pane); ok {
		return agent, nil
	}
	agents, _ := state.Load()
	windows := tmux.PaneWindows(tmux.Panes())
	window := windows[pane]
	if window != "" {
		var found state.Agent
		ok := false
		for _, agent := range agents {
			if windows[agent.Tmux.Pane] == window && (!ok || agent.UpdatedAt > found.UpdatedAt) {
				found, ok = agent, true
			}
		}
		if ok {
			return found, nil
		}
	}
	return state.Agent{}, errors.New("nenhum agente nessa janela pra receber a fila")
}

// Compose is the Alt+q popup: one text box whose contents go to the back of
// an agent's queue.
type Compose struct {
	target  state.Agent
	pending []queue.Item
	buf     []rune
	width   int
	height  int
	styles  styles
	// Submitted holds the text once the user confirmed it; empty on cancel.
	Submitted string
}

// NewCompose builds the popup for an agent.
func NewCompose(target state.Agent) Compose {
	return Compose{
		target:  target,
		pending: queue.ForPane(target.Tmux.Pane),
		styles:  newStyles(theme.Load()),
	}
}

func (c Compose) Init() tea.Cmd { return nil }

func (c Compose) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.width, c.height = msg.Width, msg.Height
	case tea.KeyMsg:
		// Typed text first: String() of a run of runes is the runes
		// themselves, so a prompt containing "ctrl+c" or "enter" would
		// otherwise read as that key.
		if (msg.Type == tea.KeyRunes && !msg.Alt) || msg.Type == tea.KeySpace {
			runes := msg.Runes
			if msg.Type == tea.KeySpace {
				runes = []rune{' '}
			}
			for _, r := range runes {
				if r == '\r' {
					r = '\n'
				}
				c.buf = append(c.buf, r)
			}
			return c, nil
		}
		switch msg.String() {
		case "esc", "ctrl+c":
			return c, tea.Quit
		case "enter":
			if text := strings.TrimSpace(string(c.buf)); text != "" {
				c.Submitted = text
				return c, tea.Quit
			}
		case "ctrl+j", "alt+enter":
			c.buf = append(c.buf, '\n')
		case "backspace", "ctrl+h":
			if len(c.buf) > 0 {
				c.buf = c.buf[:len(c.buf)-1]
			}
		case "ctrl+w", "alt+backspace":
			c.buf = deleteWord(c.buf)
		case "ctrl+u":
			c.buf = nil
		}
	}
	return c, nil
}

// deleteWord drops trailing spaces and then the word before them.
func deleteWord(buf []rune) []rune {
	end := len(buf)
	for end > 0 && (buf[end-1] == ' ' || buf[end-1] == '\n') {
		end--
	}
	for end > 0 && buf[end-1] != ' ' && buf[end-1] != '\n' {
		end--
	}
	return buf[:end]
}

func (c Compose) View() string {
	width := c.width
	if width <= 0 {
		width = 60
	}
	inner := max(width-2, 10)
	rule := c.styles.rule.Render(strings.Repeat("─", inner))
	var b strings.Builder

	title := c.styles.tag.Render("fila → " + truncate(c.target.Label, inner-12))
	count := c.styles.count.Render(fmt.Sprintf("%d na fila", len(c.pending)))
	gap := max(inner-lipgloss.Width(title)-lipgloss.Width(count), 1)
	b.WriteString(" " + title + strings.Repeat(" ", gap) + count + "\n")
	b.WriteString(" " + rule + "\n")

	shown := c.pending
	if len(shown) > 3 {
		shown = shown[len(shown)-3:]
	}
	for i, item := range shown {
		n := len(c.pending) - len(shown) + i + 1
		b.WriteString(" " + c.styles.sub.Render(truncate(fmt.Sprintf("%d. %s", n, oneLine(item.Text)), inner)) + "\n")
	}
	if len(shown) > 0 {
		b.WriteString(" " + rule + "\n")
	}

	text := string(c.buf) + c.styles.cursor.Render("▏")
	body := lipgloss.NewStyle().Width(inner).Render(text)
	for _, line := range strings.Split(body, "\n") {
		b.WriteString(" " + line + "\n")
	}

	// Push the hints to the bottom of the popup.
	used := strings.Count(b.String(), "\n")
	for i := used; i < c.height-2; i++ {
		b.WriteString("\n")
	}
	b.WriteString(" " + rule + "\n")
	hints := [][2]string{{"⏎", "enfileirar"}, {"^j", "nova linha"}, {"^u", "limpar"}, {"esc", "cancelar"}}
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, c.styles.key.Render(h[0])+c.styles.help.Render(" "+h[1]))
	}
	b.WriteString(" " + strings.Join(parts, c.styles.help.Render("  ")))
	return b.String()
}

// oneLine collapses a prompt to a single line for listing.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
