package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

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

// currentBar marks where you actually are; cursorGlyph only points at what the
// keys will act on. Keeping them different shapes stops the deck from claiming
// you are sitting in whatever row you last scrolled to.
const (
	currentBar  = "▌"
	cursorGlyph = "›"
)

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
	cursor   lipgloss.Style
	pointed  lipgloss.Style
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
		cursor:   lipgloss.NewStyle().Foreground(p.Text).Bold(true),
		pointed:  lipgloss.NewStyle().Foreground(p.Text).Bold(true),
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

// listWidth is how many columns the agent column keeps once there is a preview
// beside it, and previewMinWidth is the point where a preview earns its place.
const (
	listWidth       = 30
	previewMinWidth = 64
)

// View renders the deck: the agent column, plus a preview of the pane under
// the cursor whenever there is room for one.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	column := m.column(m.contentWidth())
	if !m.previewing() {
		return column
	}
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		lipgloss.NewStyle().Width(listWidth).Render(column),
		m.styles.rule.Render(" │ "),
		strings.Join(m.previewPanel(m.width-listWidth-3), "\n"),
	)
}

// column is the agent list itself, the whole deck when there is no preview.
func (m Model) column(width int) string {
	var b strings.Builder
	b.WriteString(m.header(width))
	b.WriteString("\n")
	b.WriteString(m.styles.rule.Render(strings.Repeat("─", width)))
	b.WriteString("\n\n")
	if m.showKeys {
		b.WriteString(m.keySheet(width))
	} else {
		b.WriteString(m.list(width))
	}
	b.WriteString("\n")
	b.WriteString(m.footer(width))
	return m.withUsage(b.String(), width)
}

// withUsage pins the usage block to the bottom of the column, padding the gap
// between the footer and it so it stays put as the list grows and shrinks.
func (m Model) withUsage(top string, width int) string {
	var block []string
	if m.queueReserve() > 0 {
		block = m.queueBlock(width)
	}
	if m.usageReserve() > 0 {
		if len(block) > 0 {
			block = append(block, "")
		}
		block = append(block, m.usageBlock(width, time.Now())...)
	}
	if len(block) == 0 {
		return top
	}
	blank := m.height - (strings.Count(top, "\n") + 1) - len(block)
	if blank < 1 {
		blank = 1
	}
	return top + strings.Repeat("\n", blank+1) + strings.Join(block, "\n")
}

// previewing reports whether the deck is wide enough to show a pane beside the
// list rather than only the list.
func (m Model) previewing() bool {
	return m.width >= previewMinWidth
}

// previewPanel is the captured pane under the cursor, titled with what it is.
func (m Model) previewPanel(width int) []string {
	if width < 8 {
		return nil
	}
	agent := m.selected()
	if agent == nil {
		return []string{m.styles.empty.Render(truncate("nada pra ver", width))}
	}
	head := []string{
		m.styles.header.Render(truncate(rowLabel(*agent), width)),
		m.styles.rule.Render(strings.Repeat("─", width)),
		"",
	}

	body := fitPreview(m.preview, width, m.previewHeight())
	if len(body) == 0 {
		return append(head, m.styles.empty.Render(truncate("sem preview desse pane", width)))
	}
	// The captured lines carry their own colours: styling them again would
	// paint the pane grey and throw away what it actually looked like.
	return append(head, body...)
}

// previewHeight leaves room for the preview's own title and rule.
func (m Model) previewHeight() int {
	if m.height <= 4 {
		return 1
	}
	return m.height - 3
}

// fitPreview trims a captured pane to the space available: trailing blank
// lines go first, since a mostly idle pane is mostly blank, then the oldest
// lines, then anything past the right edge.
func fitPreview(lines []string, width, height int) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	start := end - height
	if start < 0 {
		start = 0
	}
	fitted := make([]string, 0, end-start)
	for _, line := range lines[start:end] {
		fitted = append(fitted, fitLine(line, width))
	}
	return fitted
}

// fitLine cuts one captured line to width, counting what the eye sees rather
// than the escape sequences carrying the pane's colours, and closes any colour
// left open so it cannot bleed into the rest of the deck.
func fitLine(line string, width int) string {
	line = strings.TrimRight(line, " ")
	if ansi.StringWidth(line) > width {
		line = ansi.Truncate(line, width, "")
	}
	if strings.Contains(line, "\x1b[") {
		return line + "\x1b[0m"
	}
	return line
}

func (m Model) contentWidth() int {
	if m.width <= 0 || m.previewing() {
		return listWidth
	}
	return m.width
}

// header is deliberately quiet: lowercase, muted, with the count on the right.
// The deck lists every window, agent or not, so it is titled and counted as
// terminals rather than as agents.
func (m Model) header(width int) string {
	title := m.styles.header.Render("terminais")
	count := m.styles.count.Render(fmt.Sprintf("%d", len(m.agents)))
	gap := width - lipgloss.Width(title) - lipgloss.Width(count)
	if gap < 1 {
		gap = 1
	}
	return title + strings.Repeat(" ", gap) + count
}

// rowLines is how many lines one agent costs: its two lines plus the blank one
// that separates it from the next.
const rowLines = 3

// listChrome is every line of the column that is not the list: the header, its
// rule and a blank above the list; a blank, the footer rule and three lines of
// hints below it.
const listChrome = 8

func (m Model) list(width int) string {
	if len(m.agents) == 0 {
		return m.styles.empty.Render(truncate("nenhum terminal aberto", width)) + "\n"
	}
	now := time.Now()
	first, last := m.window()
	var b strings.Builder
	for i := first; i < last; i++ {
		if i > first {
			// A blank line between agents keeps the column readable at a glance.
			b.WriteString("\n\n")
		}
		if m.startsGroup(i, first) {
			b.WriteString(m.groupHeader(i, width))
			b.WriteString("\n")
		}
		b.WriteString(m.row(m.agents[i], i == m.cursor, i == m.current, width, now))
	}
	return b.String() + "\n"
}

// groupHeader names the window the rows below it live in, ruled out to the
// edge so the groups read as sections. The window the deck sits in is lit up,
// the same way its row carries the "aqui" tag.
func (m Model) groupHeader(i, width int) string {
	title := truncate(m.groupTitle(i), width-2)
	style := m.styles.header
	if m.inOwnWindow(i) {
		style = m.styles.tag
	}
	fill := width - lipgloss.Width(title) - 1
	if fill < 0 {
		fill = 0
	}
	return style.Render(title) + " " + m.styles.rule.Render(strings.Repeat("─", fill))
}

// window is the slice of agents that fits on screen, scrolled so the cursor is
// always inside it. A deck with more windows than rows is the normal case once
// plain terminals are listed, so the list has to move rather than overflow.
// The slice grows out from the cursor one row at a time, below then above, so
// the cursor ends up near the middle of whatever fits.
func (m Model) window() (first, last int) {
	n, budget := len(m.agents), m.listBudget()
	if m.linesFor(0, n) <= budget {
		return 0, n
	}
	first, last = clamp(m.cursor, 0, n-1), clamp(m.cursor, 0, n-1)+1
	for {
		grew := false
		if last < n && m.linesFor(first, last+1) <= budget {
			last, grew = last+1, true
		}
		if first > 0 && m.linesFor(first-1, last) <= budget {
			first, grew = first-1, true
		}
		if !grew {
			return first, last
		}
	}
}

// linesFor is how many lines rows [first, last) take on screen: every row and
// the blank after it, less the last blank, plus a line per group heading.
func (m Model) linesFor(first, last int) int {
	if last <= first {
		return 0
	}
	lines := (last-first)*rowLines - 1
	for i := first; i < last; i++ {
		if m.startsGroup(i, first) {
			lines++
		}
	}
	return lines
}

// listBudget is how many lines the list can use between header and footer.
func (m Model) listBudget() int {
	return m.height - listChrome - m.usageReserve() - m.queueReserve()
}

// row renders one agent as two lines: marker plus label, then its context. The
// agent in this tmux window carries a tag on the second line.
func (m Model) row(agent state.Agent, selected, current bool, width int, now time.Time) string {
	marker := m.markerStyle(agent.Status).Render(m.marker(agent.Status))

	bar, nameStyle := m.rowPrefix(selected, current), m.styles.label
	switch {
	case current:
		nameStyle = m.styles.selected
	case selected:
		nameStyle = m.styles.pointed
	}

	head := bar + marker + " " + nameStyle.Render(truncate(rowLabel(agent), width-5))
	return head + "\n" + m.subLine(agent, current, width, now)
}

// rowLabel names a row. A window running a program leads with the branch it
// is on, so two nvims in two checkouts read as the branches they belong to.
// An agent's own name already says what it is working on, so it stays as is.
func rowLabel(agent state.Agent) string {
	if agent.Status == state.StatusTerminal && agent.Branch != "" {
		return agent.Branch + " - " + agent.Label
	}
	return agent.Label
}

// rowPrefix is the two cells before the status marker: presence on the left,
// the cursor on the right, either of them possibly absent.
func (m Model) rowPrefix(selected, current bool) string {
	presence := " "
	if current {
		presence = m.styles.bar.Render(currentBar)
	}
	pointer := " "
	if selected {
		pointer = m.styles.cursor.Render(cursorGlyph)
	}
	return presence + pointer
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

// subtitle is the second line of a row: what the agent is doing and for how
// long, behind the name of the agent when it is not the Claude Code the deck
// was built around. A single-agent deck therefore reads exactly as before.
func (m Model) subtitle(agent state.Agent, now time.Time) string {
	if n := m.queuedFor(agent.Tmux.Pane); n > 0 && agent.Status != state.StatusTerminal {
		return fmt.Sprintf("+%d · ", n) + m.baseSubtitle(agent, now)
	}
	return m.baseSubtitle(agent, now)
}

func (m Model) baseSubtitle(agent state.Agent, now time.Time) string {
	if agent.Status != state.StatusTerminal && agent.AgentKind() != state.KindClaude {
		return agent.KindName() + " · " + m.agentContext(agent, now)
	}
	return m.agentContext(agent, now)
}

// agentContext is what the agent is doing and for how long.
func (m Model) agentContext(agent state.Agent, now time.Time) string {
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
	// The label already names the program when there is one, so repeating it
	// here would spend a third of the column saying "torre · torre".
	if agent.Tool != "" && !shells[agent.Tool] && agent.Tool != agent.Label {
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
	if m.confirmC {
		return rule + "\n" + m.styles.flash.Render(truncate("limpar a fila desse agente? y/n", width))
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
	pairs := [][2]string{{"j/k", "mover"}, {"⏎", "focar"}, {"n", "novo"}, {"x", "matar"}, {"?", "atalhos"}, {"q", "sair"}}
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
