package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DevKayoS/agentdeck/internal/state"
)

// spinnerFrames drives the "agent is working" indicator.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

var (
	colorDone    = lipgloss.Color("#42be65")
	colorWaiting = lipgloss.Color("#ffe97b")
	colorRunning = lipgloss.Color("#78a9ff")
	colorIdle    = lipgloss.Color("#6f6f6f")
	colorDim     = lipgloss.Color("#525252")
	colorText    = lipgloss.Color("#f2f4f8")
	colorAccent  = lipgloss.Color("#be95ff")

	titleStyle    = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	countStyle    = lipgloss.NewStyle().Foreground(colorDim)
	labelStyle    = lipgloss.NewStyle().Foreground(colorText)
	subStyle      = lipgloss.NewStyle().Foreground(colorDim)
	selectedLabel = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	helpStyle     = lipgloss.NewStyle().Foreground(colorDim)
	flashStyle    = lipgloss.NewStyle().Foreground(colorWaiting)
	emptyStyle    = lipgloss.NewStyle().Foreground(colorDim).Italic(true)
)

// View renders the whole sidebar.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	width := m.contentWidth()
	var b strings.Builder

	b.WriteString(m.header(width))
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

func (m Model) header(width int) string {
	title := titleStyle.Render("AGENTES")
	count := countStyle.Render(fmt.Sprintf("%d", len(m.agents)))
	gap := width - lipgloss.Width(title) - lipgloss.Width(count)
	if gap < 1 {
		gap = 1
	}
	return title + strings.Repeat(" ", gap) + count
}

func (m Model) list(width int) string {
	if len(m.agents) == 0 {
		return emptyStyle.Render(truncate("nenhum agente ativo", width)) + "\n"
	}
	now := time.Now()
	var b strings.Builder
	for i, agent := range m.agents {
		b.WriteString(m.row(agent, i == m.cursor, width, now))
		b.WriteString("\n")
	}
	return b.String()
}

// row renders one agent as a two-line block: marker + label, then context.
func (m Model) row(agent state.Agent, selected bool, width int, now time.Time) string {
	marker := lipgloss.NewStyle().Foreground(statusColor(agent.Status)).
		Render(m.marker(agent.Status))

	bar := "  "
	nameStyle := labelStyle
	if selected {
		bar = lipgloss.NewStyle().Foreground(colorAccent).Render("▎ ")
		nameStyle = selectedLabel
	}

	head := bar + marker + " " + nameStyle.Render(truncate(agent.Label, width-5))
	sub := subStyle.Render(truncate("    "+m.subtitle(agent, now), width))
	return head + "\n" + sub
}

func (m Model) marker(status state.Status) string {
	switch status {
	case state.StatusRunning:
		return spinnerFrames[m.frame%len(spinnerFrames)]
	case state.StatusDone:
		return "●"
	case state.StatusWaiting:
		return "●"
	default:
		return "○"
	}
}

// subtitle is the second line of a row: what the agent is doing and for how long.
func (m Model) subtitle(agent state.Agent, now time.Time) string {
	age := humanizeAge(agent.Since(now))
	switch agent.Status {
	case state.StatusDone:
		return "terminou · " + age
	case state.StatusWaiting:
		if agent.Message != "" {
			return truncate(agent.Message, 24)
		}
		return "esperando voce · " + age
	case state.StatusRunning:
		if agent.Tool != "" {
			return agent.Tool + " · " + age
		}
		return "rodando · " + age
	default:
		return dirLabel(agent) + " · " + age
	}
}

func dirLabel(agent state.Agent) string {
	if agent.Branch != "" {
		return agent.Branch
	}
	return agent.Dir
}

func (m Model) footer(width int) string {
	if m.confirmX {
		return flashStyle.Render(truncate("matar agente? y/n", width))
	}
	if m.flash != "" {
		return flashStyle.Render(truncate(m.flash, width))
	}
	lines := []string{"j/k mover · ⏎ focar", "n novo · x matar · q sair"}
	for i, line := range lines {
		lines[i] = helpStyle.Render(truncate(line, width))
	}
	return strings.Join(lines, "\n")
}

func statusColor(status state.Status) lipgloss.Color {
	switch status {
	case state.StatusDone:
		return colorDone
	case state.StatusWaiting:
		return colorWaiting
	case state.StatusRunning:
		return colorRunning
	default:
		return colorIdle
	}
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
