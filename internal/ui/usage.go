package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/usage"
)

// The usage block is the same reading as torre's USAGE panel, squeezed into
// the bottom of the deck: one line per quota with a bar, the share spent and
// how long until it renews.
const (
	usageTitle      = "usage"
	usageLabelMin   = 5
	usageLabelMax   = 9
	usagePctWidth   = 4
	usageResetWidth = 7
	usageBarMin     = 4
	usageBarMax     = 24
	// usageFresh is how old a snapshot can be and still count as live: past
	// this, no Claude Code session has spoken to the API in a while.
	usageFresh = 5 * time.Minute
)

var weekdays = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// usageState is what the last poll found in torre's snapshot file.
type usageState struct {
	snap usage.Snapshot
	ok   bool
	err  string
}

func loadUsage() usageState {
	snap, ok, err := usage.Load(usage.Path())
	if err != nil {
		return usageState{err: err.Error()}
	}
	return usageState{snap: snap, ok: ok && len(snap.Windows) > 0}
}

// usageLines is how many lines the block takes, 0 when there is nothing to
// show. A blank line above it is reserved separately by usageReserve.
func (u usageState) usageLines() int {
	switch {
	case u.err != "":
		return 2
	case u.ok:
		return 1 + len(u.snap.Windows)
	default:
		return 0
	}
}

// usageReserve is what the block costs the list: its lines plus the blank
// above, or nothing when the deck is too short to spare them.
func (m Model) usageReserve() int {
	lines := m.usage.usageLines()
	if lines == 0 || m.height < listChrome+lines+1+rowLines {
		return 0
	}
	return lines + 1
}

func (m Model) usageBlock(width int, now time.Time) []string {
	u := m.usage
	if u.err != "" {
		return []string{
			m.usageHeader(width, ""),
			m.styles.flash.Render(truncate(" ⚠ "+u.err, width)),
		}
	}
	lines := []string{m.usageHeader(width, m.usageFreshness(now))}
	labelWidth := usageLabelWidth(u.snap.Windows)
	for _, w := range u.snap.Windows {
		lines = append(lines, m.usageWindowLine(w, now, width, labelWidth))
	}
	return lines
}

// usageHeader is ruled out to the edge like a group heading, with the age of
// the snapshot on the right.
func (m Model) usageHeader(width int, right string) string {
	title := m.styles.header.Render(usageTitle)
	fill := width - lipgloss.Width(title) - lipgloss.Width(right) - 2
	if fill < 1 {
		return title
	}
	return title + " " + m.styles.rule.Render(strings.Repeat("─", fill)) + " " + right
}

// usageFreshness shows a live dot while the statusline is still writing, and
// only the age once it has gone quiet.
func (m Model) usageFreshness(now time.Time) string {
	recorded := m.usage.snap.RecordedAt
	if recorded.IsZero() {
		return ""
	}
	age := now.Sub(recorded)
	if age < 0 {
		age = 0
	}
	if age < usageFresh {
		return m.styles.marker[state.StatusDone].Render("●") + m.styles.count.Render(" "+humanizeAge(age))
	}
	return m.styles.count.Render(humanizeAge(age))
}

func usageLabelWidth(windows []usage.Window) int {
	widest := usageLabelMin
	for _, w := range windows {
		widest = max(widest, lipgloss.Width(windowLabel(w)))
	}
	return min(widest, usageLabelMax)
}

func windowLabel(w usage.Window) string {
	switch {
	case w.Label != "":
		return w.Label
	case w.Key != "":
		return w.Key
	default:
		return "quota"
	}
}

// usageWindowLine: label, bar with the pace marker, share spent, renewal.
func (m Model) usageWindowLine(w usage.Window, now time.Time, width, labelWidth int) string {
	used, renewed := w.UsedAt(now)
	label := m.styles.label.Render(padRight(truncate(windowLabel(w), labelWidth), labelWidth))
	pct := lipgloss.NewStyle().Foreground(m.usageColor(used)).Bold(true).Render(fmt.Sprintf("%3.0f%%", used))
	reset := resetText(w, now, renewed)

	fixed := 1 + labelWidth + 1 + 1 + usagePctWidth
	bar := width - fixed - 1 - usageResetWidth
	if bar < usageBarMin {
		bar, reset = width-fixed, ""
	}
	bar = min(bar, usageBarMax)

	parts := []string{label}
	if bar >= usageBarMin {
		parts = append(parts, m.usageBar(used, w.Elapsed(now), bar))
	}
	parts = append(parts, pct)
	if reset != "" {
		parts = append(parts, m.styles.sub.Render(padLeft(reset, usageResetWidth)))
	}
	return " " + strings.Join(parts, " ")
}

// usageBar fills from the left with what is spent. ┃ marks where usage would
// be if the quota were spent evenly until it renews: a bar past it means the
// quota runs out before the window does.
func (m Model) usageBar(used, elapsed float64, width int) string {
	filled := int(math.Round(used * float64(width) / 100))
	mark := -1
	if elapsed >= 0 {
		mark = min(width-1, int(elapsed*float64(width)))
	}
	full := lipgloss.NewStyle().Foreground(m.usageColor(used))

	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i == mark:
			b.WriteString(m.styles.label.Render("┃"))
		case i < filled:
			b.WriteString(full.Render("━"))
		default:
			b.WriteString(m.styles.rule.Render("━"))
		}
	}
	return b.String()
}

// usageColor warms up as the quota runs out.
func (m Model) usageColor(used float64) lipgloss.TerminalColor {
	switch {
	case used >= 80:
		return m.palette.Accent
	case used >= 50:
		return m.palette.Waiting
	default:
		return m.palette.Done
	}
}

// resetText counts down within the day and names the weekday past that:
// "2h13m" reads faster than a clock, "qui 14h" faster than "3d04h".
func resetText(w usage.Window, now time.Time, renewed bool) string {
	switch {
	case renewed:
		return "renovou"
	case w.ResetAt.IsZero():
		return ""
	}
	left := w.ResetAt.Sub(now)
	if left < 24*time.Hour {
		return shortDuration(left)
	}
	local := w.ResetAt.Local()
	return weekdays[local.Weekday()] + " " + local.Format("15h")
}

func shortDuration(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

func padRight(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

func padLeft(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return strings.Repeat(" ", gap) + s
	}
	return s
}
