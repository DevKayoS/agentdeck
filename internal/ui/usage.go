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

// The usage block is what `agentdeck statusline` recorded, laid out down
// the bottom of the deck: each quota gets its own line (label, share spent,
// time to renew) with a full-width bar under it, and today's tokens close it.
const (
	usageTitle  = "usage"
	usageBarMax = 40
	// usageFresh is how old a snapshot can be and still count as live: past
	// this, no Claude Code session has spoken to the API in a while.
	usageFresh = 5 * time.Minute
)

var weekdays = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// usageState is what the last poll found in the statusline's files: the quota snapshot
// and today's token count. Either can be missing on its own.
type usageState struct {
	snap     usage.Snapshot
	ok       bool
	tokens   usage.Tokens
	tokensOK bool
	err      string
}

func loadUsage() usageState {
	var u usageState
	var errs []string

	snap, ok, err := usage.Load(usage.ReadPath())
	if err != nil {
		errs = append(errs, err.Error())
	}
	u.snap, u.ok = snap, ok && len(snap.Windows) > 0

	tokens, ok, err := usage.LoadTokens(usage.ReadTokensPath(), time.Now())
	if err != nil {
		errs = append(errs, err.Error())
	}
	u.tokens, u.tokensOK = tokens, ok

	u.err = strings.Join(errs, "; ")
	return u
}

// visible reports whether there is anything to put in the block at all.
func (u usageState) visible() bool {
	return u.ok || u.tokensOK || u.err != ""
}

// usageReserve is what the block costs the list: its lines plus the blank
// above, or nothing when the deck is too short to spare them.
func (m Model) usageReserve() int {
	if !m.usage.visible() {
		return 0
	}
	lines := len(m.usageBlock(listWidth, time.Now()))
	if m.height < listChrome+lines+1+rowLines {
		return 0
	}
	return lines + 1
}

// usageBlock is every line of the block. Its length depends only on what was
// loaded, never on width or time, so usageReserve can count it.
func (m Model) usageBlock(width int, now time.Time) []string {
	u := m.usage
	right := ""
	if u.ok {
		right = m.usageFreshness(now)
	}
	lines := []string{m.usageHeader(width, right)}

	if u.ok {
		for _, w := range u.snap.Windows {
			lines = append(lines, "", m.usageWindowLine(w, now, width), m.usageBarLine(w, now, width))
		}
	}
	if u.tokensOK {
		lines = append(lines, "", m.tokensLine(width), m.tokensDetail(width))
	}
	if u.err != "" {
		lines = append(lines, "", m.styles.flash.Render(truncate(" ⚠ "+u.err, width)))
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
	if right == "" {
		fill++
		return title + " " + m.styles.rule.Render(strings.Repeat("─", fill))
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

// usageWindowLine: the quota's name and share spent on the left, how long
// until it renews pushed to the right edge.
func (m Model) usageWindowLine(w usage.Window, now time.Time, width int) string {
	used, renewed := w.UsedAt(now)
	pct := lipgloss.NewStyle().Foreground(m.usageColor(used)).Bold(true).Render(fmt.Sprintf("%.0f%%", used))
	reset := resetText(w, now, renewed)
	if reset != "" && !renewed {
		reset = "↻ " + reset
	}
	return spread(" "+m.styles.label.Render(windowLabel(w))+"  "+pct, m.styles.sub.Render(reset), width)
}

// usageBarLine is the quota's bar on a line of its own, as wide as the deck.
func (m Model) usageBarLine(w usage.Window, now time.Time, width int) string {
	used, _ := w.UsedAt(now)
	bar := min(width-2, usageBarMax)
	if bar < 1 {
		return ""
	}
	return " " + m.usageBar(used, w.Elapsed(now), bar)
}

// tokensLine is today's total, cache reads included, which is what the day
// actually cost in tokens.
func (m Model) tokensLine(width int) string {
	total := m.styles.label.Bold(true).Render(usage.Compact(m.usage.tokens.Total)) + m.styles.sub.Render(" tokens")
	return spread(" "+m.styles.sub.Render("hoje"), total, width)
}

// tokensDetail splits out what the model wrote and what was new input, since
// the total is mostly cache reads.
func (m Model) tokensDetail(width int) string {
	t := m.usage.tokens
	text := usage.Compact(t.Output) + " saída · " + usage.Compact(t.Fresh) + " novos"
	return m.styles.count.Render(truncate(" "+text, width))
}

// spread puts left and right on one line with the gap between them, dropping
// the right side when both do not fit.
func spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if right == "" || gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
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
