package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/theme"
)

// spinnerFrames drives the "agent is working" indicator.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// currentTag marks the agent sharing a tmux window with the sidebar, so the
// deck answers "which one am I in?" without the user having to guess.
const currentTag = "aqui"

// terminalMarker stands for a tmux window with no agent in it.
const terminalMarker = "▫"

// shells run in most windows, so naming one says nothing the path does not.
var shells = map[string]bool{"bash": true, "fish": true, "sh": true, "zsh": true}

// styles are derived once per palette so rendering stays allocation-light.
type styles struct {
	header   lipgloss.Style
	count    lipgloss.Style
	rule     lipgloss.Style
	label    lipgloss.Style
	selected lipgloss.Style
	sub      lipgloss.Style
	tag      lipgloss.Style
	bar      lipgloss.Style
	key      lipgloss.Style
	help     lipgloss.Style
	flash    lipgloss.Style
	empty    lipgloss.Style
	marker   map[state.Status]lipgloss.Style
}

func newStyles(p theme.Palette) styles {
	return styles{
		header:   lipgloss.NewStyle().Foreground(p.Muted),
		count:    lipgloss.NewStyle().Foreground(p.Faint),
		rule:     lipgloss.NewStyle().Foreground(p.Faint),
		label:    lipgloss.NewStyle().Foreground(p.Text),
		selected: lipgloss.NewStyle().Foreground(p.Accent).Bold(true),
		sub:      lipgloss.NewStyle().Foreground(p.Muted),
		tag:      lipgloss.NewStyle().Foreground(p.Accent),
		bar:      lipgloss.NewStyle().Foreground(p.Accent),
		key:      lipgloss.NewStyle().Foreground(p.Muted).Bold(true),
		help:     lipgloss.NewStyle().Foreground(p.Faint),
		flash:    lipgloss.NewStyle().Foreground(p.Waiting),
		empty:    lipgloss.NewStyle().Foreground(p.Faint),
		marker: map[state.Status]lipgloss.Style{
			state.StatusTerminal: lipgloss.NewStyle().Foreground(p.Faint),
			state.StatusDone:     lipgloss.NewStyle().Foreground(p.Done),
			state.StatusWaiting:  lipgloss.NewStyle().Foreground(p.Waiting),
			state.StatusRunning:  lipgloss.NewStyle().Foreground(p.Running),
			state.StatusIdle:     lipgloss.NewStyle().Foreground(p.Idle),
		},
	}
}

// View renders the whole sidebar.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	width := m.contentWidth()
	var b strings.Builder

	b.WriteString(m.header(width))
	b.WriteString("\n")
	b.WriteString(m.styles.rule.Render(strings.Repeat("─", width)))
	b.WriteString("\n\n")
	b.WriteString(m.list(width))
	b.WriteString("\n")
	b.WriteString(m.footer(width))
	return b.String()
}

func (m Model) contentWidth() int {
	if m.width <= 0 {
		return 30
	}
	return m.width
}

// header is deliberately quiet: lowercase, muted, with the count on the right.
func (m Model) header(width int) string {
	title := m.styles.header.Render("agentes")
	count := m.styles.count.Render(fmt.Sprintf("%d", m.agentCount()))
	gap := width - lipgloss.Width(title) - lipgloss.Width(count)
	if gap < 1 {
		gap = 1
	}
	return title + strings.Repeat(" ", gap) + count
}

func (m Model) list(width int) string {
	if len(m.agents) == 0 {
		return m.styles.empty.Render(truncate("nenhum agente ativo", width)) + "\n"
	}
	now := time.Now()
	rows := make([]string, 0, len(m.agents))
	for i, agent := range m.agents {
		rows = append(rows, m.row(agent, i == m.cursor, i == m.current, width, now))
	}
	// A blank line between agents keeps the column readable at a glance.
	return strings.Join(rows, "\n\n") + "\n"
}

// row renders one agent as two lines: marker plus label, then its context. The
// agent in this tmux window carries a tag on the second line.
func (m Model) row(agent state.Agent, selected, current bool, width int, now time.Time) string {
	marker := m.markerStyle(agent.Status).Render(m.marker(agent.Status))

	bar, nameStyle := "  ", m.styles.label
	if selected {
		bar, nameStyle = m.styles.bar.Render("▌ "), m.styles.selected
	}

	head := bar + marker + " " + nameStyle.Render(truncate(agent.Label, width-5))
	return head + "\n" + m.subLine(agent, current, width, now)
}

// subLine is the context line, with the "aqui" tag pushed to the right margin
// when this is the agent sharing our window.
func (m Model) subLine(agent state.Agent, current bool, width int, now time.Time) string {
	if !current {
		return m.styles.sub.Render(truncate("    "+m.subtitle(agent, now), width))
	}
	tag := m.styles.tag.Render(currentTag)
	body := truncate("    "+m.subtitle(agent, now), width-len(currentTag)-1)
	gap := width - lipgloss.Width(body) - len(currentTag)
	if gap < 1 {
		gap = 1
	}
	return m.styles.sub.Render(body) + strings.Repeat(" ", gap) + tag
}

func (m Model) markerStyle(status state.Status) lipgloss.Style {
	if style, ok := m.styles.marker[status]; ok {
		return style
	}
	return m.styles.marker[state.StatusIdle]
}

// agentCount is the number of real Claude Code sessions, so listing terminals
// never inflates the header.
func (m Model) agentCount() int {
	var n int
	for _, agent := range m.agents {
		if agent.Status != state.StatusTerminal {
			n++
		}
	}
	return n
}

func (m Model) marker(status state.Status) string {
	switch status {
	case state.StatusTerminal:
		return terminalMarker
	case state.StatusRunning:
		return spinnerFrames[m.frame%len(spinnerFrames)]
	case state.StatusDone, state.StatusWaiting:
		return "●"
	default:
		return "○"
	}
}

// subtitle is the second line of a row: what the agent is doing and for how long.
func (m Model) subtitle(agent state.Agent, now time.Time) string {
	age := humanizeAge(agent.Since(now))
	switch agent.Status {
	case state.StatusTerminal:
		return terminalContext(agent)
	case state.StatusDone:
		return "terminou · " + age
	case state.StatusWaiting:
		if agent.Message != "" {
			return agent.Message
		}
		return "esperando voce · " + age
	case state.StatusRunning:
		if agent.Tool != "" {
			return agent.Tool + " · " + age
		}
		return "rodando · " + age
	default:
		return contextLabel(agent) + " · " + age
	}
}

// terminalContext describes a plain window: its path, plus whatever is running
// there when that is more than a shell prompt.
func terminalContext(agent state.Agent) string {
	context := shortenPath(agent.Dir)
	if agent.Tool != "" && !shells[agent.Tool] {
		context = agent.Tool + " · " + context
	}
	if agent.Tmux.Index > 0 {
		// The window number is what you type to get there, so it leads.
		return fmt.Sprintf("%d · %s", agent.Tmux.Index, context)
	}
	return context
}

func contextLabel(agent state.Agent) string {
	if agent.Branch != "" {
		return agent.Branch
	}
	return shortenPath(agent.Dir)
}

// shortenPath rewrites the home prefix as ~ so long paths still fit.
func shortenPath(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || !strings.HasPrefix(dir, home) {
		return dir
	}
	rest := strings.TrimPrefix(dir, home)
	if rest == "" {
		return "~"
	}
	return filepath.ToSlash(filepath.Join("~", rest))
}

func (m Model) footer(width int) string {
	rule := m.styles.rule.Render(strings.Repeat("─", width))
	if m.confirmX {
		return rule + "\n" + m.styles.flash.Render(truncate(m.confirmPrompt(), width))
	}
	if m.flash != "" {
		return rule + "\n" + m.styles.flash.Render(truncate(m.flash, width))
	}
	return rule + "\n" + m.hints(width)
}

// confirmPrompt names what x is about to close, since a terminal row is the
// user's own shell rather than an agent.
func (m Model) confirmPrompt() string {
	if agent := m.selected(); agent != nil && agent.Status == state.StatusTerminal {
		return "fechar esse pane? y/n"
	}
	return "matar agente? y/n"
}

// hints renders the key legend with the keys themselves picked out.
func (m Model) hints(width int) string {
	pairs := [][2]string{{"j/k", "mover"}, {"⏎", "focar"}, {"n", "novo"}, {"x", "matar"}, {"q", "sair"}}
	rendered := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		rendered = append(rendered, m.styles.key.Render(pair[0])+m.styles.help.Render(" "+pair[1]))
	}

	var lines []string
	for i := 0; i < len(rendered); i += 2 {
		end := i + 2
		if end > len(rendered) {
			end = len(rendered)
		}
		lines = append(lines, strings.Join(rendered[i:end], m.styles.help.Render("  ")))
	}
	if width < 20 {
		return strings.Join(rendered, "\n")
	}
	return strings.Join(lines, "\n")
}

func humanizeAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
}

// truncate cuts a string to width display cells, adding an ellipsis when it
// had to cut. Width below 1 yields an empty string.
func truncate(s string, width int) string {
	if width < 1 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}
