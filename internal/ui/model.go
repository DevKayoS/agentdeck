// Package ui renders the agentdeck sidebar.
package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/gitbranch"
	"github.com/DevKayoS/agentdeck/internal/queue"
	"github.com/DevKayoS/agentdeck/internal/sshhost"
	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/theme"
	"github.com/DevKayoS/agentdeck/internal/tmux"
)

// sshCommand is the pane command that means "this window is somewhere else".
const sshCommand = "ssh"

const (
	// The deck polls faster while something is happening and backs off when
	// every agent is settled, so a wall of idle sidebars stays close to free.
	activePollInterval = 350 * time.Millisecond
	idlePollInterval   = 1500 * time.Millisecond
	spinnerInterval    = 110 * time.Millisecond
	flashDuration      = 2 * time.Second
)

type pollMsg struct {
	agents  []state.Agent
	windows map[string]string
	// titles names each window the rows are grouped under, by window id.
	titles map[string]string
	usage  usageState
	queued []queue.Item
}
type spinMsg struct{}
type previewMsg struct {
	pane  string
	lines []string
}
type flashMsg struct{ text string }
type clearFlashMsg struct{}

// Model is the sidebar state.
type Model struct {
	agents   []state.Agent
	cursor   int
	frame    int
	width    int
	height   int
	flash    string
	confirmX bool
	// confirmC asks before emptying the selected agent's queue.
	confirmC bool
	hasTmux  bool
	selfPane string
	// current is the agent sharing a tmux window with the sidebar, or -1.
	current int
	// cursorPinned records that the user moved the cursor themselves, so the
	// deck stops dragging it back to the current agent on every poll.
	cursorPinned bool
	popup        bool
	newCmd       string
	// windows maps every pane to its tmux window and titles names those
	// windows, which is what the list is grouped by.
	windows map[string]string
	titles  map[string]string
	// preview holds the captured screen of the pane under the cursor, shown
	// only when the deck is wide enough to have somewhere to put it.
	preview     []string
	previewPane string
	// zoomed records that the deck took the window over to show a preview, so
	// it knows to hand it back on the way out.
	zoomed bool
	// showKeys swaps the agent list for the tmux shortcuts, until ? or q.
	showKeys bool
	quitting bool
	spinning bool
	styles   styles
	palette  theme.Palette
	// usage is the statusline's quota snapshot, shown pinned to the bottom of the deck.
	usage usageState
	// queued is every prompt waiting in the queue, oldest first.
	queued []queue.Item
}

// New builds a sidebar model. It reads the environment once so the render loop
// stays free of side effects.
func New() Model {
	palette := theme.Load()
	return Model{
		current:  -1,
		styles:   newStyles(palette),
		palette:  palette,
		hasTmux:  tmux.Available(),
		selfPane: tmux.CurrentPane(),
		popup:    tmux.InPopup(),
		newCmd:   strings.TrimSpace(os.Getenv("AGENTDECK_NEW_CMD")),
	}
}

// Init starts polling. The spinner only starts once an agent is actually
// working, so an idle deck costs nothing between polls.
func (m Model) Init() tea.Cmd {
	return tea.Batch(poll(activePollInterval, m.hasTmux), tea.EnterAltScreen)
}

func poll(interval time.Duration, withTmux bool) tea.Cmd {
	return tea.Tick(interval, func(time.Time) tea.Msg {
		agents, err := state.Load()
		if err != nil {
			agents = nil
		}
		var panes []tmux.Pane
		if withTmux {
			panes = tmux.Panes()
		}
		agents = live(agents, panes)
		if showTerminals() {
			agents = merge(agents, panes)
		} else {
			// Rows are grouped by window, so they have to arrive in window
			// order even when no terminal is merged in between them.
			agents = append([]state.Agent(nil), agents...)
			sortRows(agents, tmux.PaneWindows(panes), panes)
		}
		queued := queue.List()
		kickQueue(queued)
		return pollMsg{
			agents:  agents,
			windows: tmux.PaneWindows(panes),
			titles:  windowTitles(panes),
			usage:   loadUsage(),
			queued:  queued,
		}
	})
}

func spin() tea.Cmd {
	return tea.Tick(spinnerInterval, func(time.Time) tea.Msg { return spinMsg{} })
}

func clearFlash() tea.Cmd {
	return tea.Tick(flashDuration, func(time.Time) tea.Msg { return clearFlashMsg{} })
}

// Update handles ticks and key presses.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		// Growing is usually the zoom landing, and the preview only becomes
		// possible once it has: capture now rather than waiting for a poll.
		return m, m.capture()
	case spinMsg:
		// Stop the ticker as soon as nothing is running; poll restarts it.
		if !m.anyRunning() {
			m.spinning = false
			return m, nil
		}
		m.frame++
		return m, spin()
	case pollMsg:
		m.agents = msg.agents
		m.windows, m.titles = msg.windows, msg.titles
		m.usage = msg.usage
		m.queued = msg.queued
		m.current = currentIndex(m.agents, msg.windows, m.selfPane)
		if !m.cursorPinned && m.current >= 0 {
			m.cursor = m.current
		}
		m.cursor = clamp(m.cursor, 0, len(m.agents)-1)
		if !m.spinning && m.anyRunning() {
			m.spinning = true
			return m, tea.Batch(poll(m.pollInterval(), m.hasTmux), spin(), m.capture())
		}
		return m, tea.Batch(poll(m.pollInterval(), m.hasTmux), m.capture())
	case tea.BlurMsg:
		// Leaving the deck while it covers the window would strand you looking
		// at a preview of somewhere you are no longer going.
		return m.unzoom(), nil
	case previewMsg:
		m.previewPane, m.preview = msg.pane, msg.lines
		return m, nil
	case flashMsg:
		m.flash = msg.text
		return m, clearFlash()
	case clearFlashMsg:
		m.flash = ""
		return m, nil
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m Model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.confirmX {
		return m.onConfirmKey(msg)
	}
	if m.confirmC {
		return m.onConfirmClear(msg)
	}
	if m.showKeys {
		switch msg.String() {
		case "?", "q", "esc":
			m.showKeys = false
			return m, nil
		}
	}
	switch msg.String() {
	case "?":
		m.showKeys = !m.showKeys
		return m, nil
	case "q", "ctrl+c", "esc":
		m = m.unzoom()
		m.quitting = true
		return m, tea.Quit
	case "j", "down", "ctrl+n":
		m.cursor, m.cursorPinned = clamp(m.cursor+1, 0, len(m.agents)-1), true
		return m.browse()
	case "k", "up", "ctrl+p":
		m.cursor, m.cursorPinned = clamp(m.cursor-1, 0, len(m.agents)-1), true
		return m.browse()
	case "g", "home":
		m.cursor, m.cursorPinned = 0, true
		return m.browse()
	case "G", "end":
		m.cursor, m.cursorPinned = clamp(len(m.agents)-1, 0, len(m.agents)-1), true
		return m.browse()
	case "enter", "l", "right", " ":
		return m.focusSelected()
	case "x", "d":
		if m.selected() != nil {
			m.confirmX = true
		}
	case "c":
		if agent := m.selected(); agent != nil && m.queuedFor(agent.Tmux.Pane) > 0 {
			m.confirmC = true
		}
	case "n":
		return m.spawnNew()
	case "r":
		return m, poll(activePollInterval, m.hasTmux)
	}
	return m, nil
}

func (m Model) onConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.confirmX = false
	if msg.String() != "y" && msg.String() != "Y" {
		return m, nil
	}
	agent := m.selected()
	if agent == nil {
		return m, nil
	}
	// A record outlives its pane, so forgetting it is the part that must
	// happen either way: a pane that is already gone still leaves a row the
	// user has no other way to clear.
	killErr := tmux.KillPane(agent.Tmux.Pane)
	forgetErr := m.forget(*agent)
	if killErr != nil && forgetErr != nil {
		return m, func() tea.Msg { return flashMsg{text: "nao deu pra matar: " + killErr.Error()} }
	}
	return m, func() tea.Msg { return flashMsg{text: "matei " + agent.Label} }
}

// onConfirmClear empties the selected agent's queue once the user says so.
func (m Model) onConfirmClear(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.confirmC = false
	agent := m.selected()
	if agent == nil || (msg.String() != "y" && msg.String() != "Y") {
		return m, nil
	}
	n := queue.Clear(agent.Tmux.Pane)
	kept := m.queued[:0:0]
	for _, item := range m.queued {
		if item.Pane != agent.Tmux.Pane {
			kept = append(kept, item)
		}
	}
	m.queued = kept
	return m, func() tea.Msg { return flashMsg{text: fmt.Sprintf("fila limpa (%d)", n)} }
}

// forget drops the on-disk record for an agent. Rows that only stand for a
// tmux window have no record to drop, so they report success once the pane is
// gone.
func (m Model) forget(agent state.Agent) error {
	if agent.Status == state.StatusTerminal {
		return nil
	}
	return state.Remove(agent.SessionID)
}

func (m Model) focusSelected() (tea.Model, tea.Cmd) {
	m = m.unzoom()
	agent := m.selected()
	if agent == nil {
		return m, nil
	}
	if !m.hasTmux || agent.Tmux.Pane == "" {
		return m, func() tea.Msg { return flashMsg{text: "sem pane tmux pra " + agent.Label} }
	}
	if err := tmux.Focus(agent.Tmux.Pane); err != nil {
		return m, func() tea.Msg { return flashMsg{text: "foco falhou: " + err.Error()} }
	}
	if m.popup {
		m.quitting = true
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) spawnNew() (tea.Model, tea.Cmd) {
	if m.newCmd == "" {
		return m, func() tea.Msg {
			return flashMsg{text: "defina AGENTDECK_NEW_CMD"}
		}
	}
	cmd := exec.Command("sh", "-c", m.newCmd)
	if err := cmd.Start(); err != nil {
		return m, func() tea.Msg { return flashMsg{text: "falhou: " + err.Error()} }
	}
	go func() { _ = cmd.Wait() }()
	return m, func() tea.Msg { return flashMsg{text: "abrindo terminal novo"} }
}

// pollInterval backs off once nothing is moving on screen.
func (m Model) pollInterval() time.Duration {
	if m.anyRunning() {
		return activePollInterval
	}
	return idlePollInterval
}

// anyRunning reports whether at least one agent needs an animated marker.
func (m Model) anyRunning() bool {
	for _, agent := range m.agents {
		if agent.Status == state.StatusRunning {
			return true
		}
	}
	return false
}

func (m Model) selected() *state.Agent {
	if m.cursor < 0 || m.cursor >= len(m.agents) {
		return nil
	}
	return &m.agents[m.cursor]
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// currentIndex finds the agent whose pane shares a tmux window with selfPane,
// which is the agent the user is actually looking at. It returns -1 when the
// deck is outside tmux, or when no agent lives in this window.
func currentIndex(agents []state.Agent, windows map[string]string, selfPane string) int {
	if selfPane == "" || len(windows) == 0 {
		return -1
	}
	window, ok := windows[selfPane]
	if !ok || window == "" {
		return -1
	}
	for i, agent := range agents {
		if agent.Tmux.Pane == "" || agent.Tmux.Pane == selfPane {
			continue
		}
		if windows[agent.Tmux.Pane] == window {
			return i
		}
	}
	return -1
}

// live drops agents whose tmux pane no longer exists. Claude Code deletes a
// record on SessionEnd, but a pane killed outright never runs that hook, so
// without this a dead agent sits in the sidebar until StaleAfter. The record
// goes with it, since the pane is never coming back.
//
// An empty pane list means tmux told us nothing — it is not running, or the
// deck is not polling it — and that must never be read as "every pane died".
func live(agents []state.Agent, panes []tmux.Pane) []state.Agent {
	if len(panes) == 0 {
		return agents
	}
	alive := make(map[string]bool, len(panes))
	for _, pane := range panes {
		alive[pane.ID] = true
	}

	kept := make([]state.Agent, 0, len(agents))
	for _, agent := range agents {
		// A record written outside tmux has no pane to outlive.
		if agent.Tmux.Pane == "" || alive[agent.Tmux.Pane] {
			kept = append(kept, agent)
			continue
		}
		_ = state.Remove(agent.SessionID)
	}
	return kept
}

// showTerminals reports whether plain tmux windows belong in the list.
func showTerminals() bool {
	return os.Getenv("AGENTDECK_TERMINALS") != "0"
}

// merge lays the agents out in tmux window order and fills in the panes that
// hold no agent record, so the deck lists every place you can land in, not
// only the ones running Claude Code. Every pane running a program gets a row
// of its own, so a window split four ways between agents lists all four even
// when one of them never wrote a record. An idle shell only stands in for a
// window that would otherwise have no row at all. Agents with no pane keep the
// tail of the list, since there is no window to sort them by.
func merge(agents []state.Agent, panes []tmux.Pane) []state.Agent {
	windows := tmux.PaneWindows(panes)
	covered := make(map[string]bool, len(agents))
	listed := make(map[string]bool, len(agents))
	for _, agent := range agents {
		covered[agent.Tmux.Pane] = true
		if window := windows[agent.Tmux.Pane]; window != "" {
			listed[window] = true
		}
	}

	rows := append([]state.Agent(nil), agents...)
	for _, pane := range listable(panes) {
		if covered[pane.ID] || !working(pane) {
			continue
		}
		listed[pane.Window] = true
		rows = append(rows, terminal(pane))
	}
	for _, pane := range terminalPanes(panes) {
		if listed[pane.Window] {
			continue
		}
		listed[pane.Window] = true
		rows = append(rows, terminal(pane))
	}

	sortRows(rows, windows, panes)
	return rows
}

// listable is every pane the deck could send you to: not the deck itself, and
// not a popup session floating over a window.
func listable(panes []tmux.Pane) []tmux.Pane {
	kept := make([]tmux.Pane, 0, len(panes))
	for _, pane := range panes {
		if !pane.IsSidebar() && !pane.InPopupSession() {
			kept = append(kept, pane)
		}
	}
	return kept
}

// terminalPanes picks one pane per window to stand for it. A pane running a
// real program beats an idle shell, since that program is what the window is
// for; among equals the active pane wins. A window running nothing but the
// sidebar has nowhere useful to jump to, so it yields none, and neither does a
// popup session: it floats over a window rather than being one.
func terminalPanes(panes []tmux.Pane) []tmux.Pane {
	chosen := make(map[string]tmux.Pane)
	for _, pane := range listable(panes) {
		if current, ok := chosen[pane.Window]; ok && !betterPane(pane, current) {
			continue
		}
		chosen[pane.Window] = pane
	}

	picked := make([]tmux.Pane, 0, len(chosen))
	for _, pane := range chosen {
		picked = append(picked, pane)
	}
	return picked
}

// betterPane reports whether candidate describes its window more usefully than
// current does.
func betterPane(candidate, current tmux.Pane) bool {
	if working(candidate) != working(current) {
		return working(candidate)
	}
	return candidate.Active && !current.Active
}

// working reports whether a pane is running something other than a shell
// prompt.
func working(pane tmux.Pane) bool {
	return pane.Command != "" && !shells[pane.Command]
}

// terminalLabel picks the name for a window with no agent in it. An ssh is
// worth naming by where it went rather than by the command that took it there,
// since "ssh" is the same word in every window and the host is the thing the
// user is actually looking for. Otherwise the label falls through the most
// specific name available: the program running there, then a window name the
// user actually chose, then the folder.
func terminalLabel(pane tmux.Pane, host string) string {
	if !working(pane) {
		if pane.Name != "" && pane.Name != pane.Command && pane.Name != filepath.Base(pane.Path) {
			return pane.Name
		}
		return filepath.Base(pane.Path)
	}
	if pane.Command == sshCommand && host != "" {
		return host
	}
	return pane.Command
}

// terminalBranch is the git branch a window's program is working on. Only a
// running program gets one: an idle shell is already named after its folder,
// and an ssh is working on another machine's files rather than the local path.
func terminalBranch(pane tmux.Pane) string {
	if !working(pane) || pane.Command == sshCommand {
		return ""
	}
	return gitbranch.For(pane.Path)
}

// terminal describes a window with no agent in it, so the deck lists every
// place you can land in and not only the ones running Claude Code.
func terminal(pane tmux.Pane) state.Agent {
	return state.Agent{
		SessionID: "tmux:" + pane.ID,
		Label:     terminalLabel(pane, sshhost.For(pane.PID)),
		Dir:       pane.Path,
		Branch:    terminalBranch(pane),
		Status:    state.StatusTerminal,
		Tool:      pane.Command,
		Tmux:      state.Tmux{Pane: pane.ID, Window: pane.Window, Session: pane.Session, Index: pane.Index},
		UpdatedAt: time.Now().Unix(),
	}
}

// sortRows orders the list the way tmux orders its windows, and each window's
// rows the way tmux orders its panes, so the sidebar reads like the window bar
// it sits next to.
func sortRows(rows []state.Agent, windows map[string]string, panes []tmux.Pane) {
	place := make(map[string]tmux.Pane, len(panes))
	order := make(map[string]int, len(panes))
	for i, pane := range panes {
		place[pane.Window] = pane
		order[pane.ID] = i
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left, leftOK := place[windows[rows[i].Tmux.Pane]]
		right, rightOK := place[windows[rows[j].Tmux.Pane]]
		switch {
		case leftOK != rightOK:
			return leftOK
		case !leftOK:
			return rows[i].StartedAt < rows[j].StartedAt
		case left.Session != right.Session:
			return left.Session < right.Session
		case left.Index != right.Index:
			return left.Index < right.Index
		default:
			// Inside a window, rows follow tmux's own pane order.
			return order[rows[i].Tmux.Pane] < order[rows[j].Tmux.Pane]
		}
	})
}

// capture fetches the screen of the pane under the cursor, so moving the
// cursor shows you what is in that window without moving you into it. It is a
// no-op when nothing would be shown: a narrow deck, no tmux, or the deck's own
// pane, which would only ever preview itself.
func (m Model) capture() tea.Cmd {
	agent := m.selected()
	if !m.hasTmux || !m.previewing() || agent == nil {
		return nil
	}
	pane, lines := agent.Tmux.Pane, m.height
	if pane == "" || pane == m.selfPane {
		return func() tea.Msg { return previewMsg{pane: pane} }
	}
	return func() tea.Msg {
		return previewMsg{pane: pane, lines: tmux.Capture(pane, lines)}
	}
}

// browse moves through the list with the preview following the cursor. A
// sidebar is too narrow to show a pane beside the list, so it takes the window
// over while you look around and gives it back the moment you land somewhere.
func (m Model) browse() (tea.Model, tea.Cmd) {
	if m.shouldZoom() {
		if err := tmux.SetZoom(m.selfPane, true); err == nil {
			m.zoomed = true
		}
	}
	return m, m.capture()
}

// shouldZoom reports whether the deck has to take the window over to have
// anywhere to draw a preview.
func (m Model) shouldZoom() bool {
	if os.Getenv("AGENTDECK_ZOOM") == "0" {
		return false
	}
	return m.hasTmux && m.selfPane != "" && !m.popup && !m.previewing()
}

// unzoom hands the window back, if the deck had taken it.
func (m Model) unzoom() Model {
	if !m.zoomed {
		return m
	}
	if err := tmux.SetZoom(m.selfPane, false); err != nil {
		return m
	}
	m.zoomed = false
	return m
}
