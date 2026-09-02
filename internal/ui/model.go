// Package ui renders the agentdeck sidebar.
package ui

import (
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/theme"
	"github.com/DevKayoS/agentdeck/internal/tmux"
)

const (
	// The deck polls faster while something is happening and backs off when
	// every agent is settled, so a wall of idle sidebars stays close to free.
	activePollInterval = 350 * time.Millisecond
	idlePollInterval   = 1500 * time.Millisecond
	spinnerInterval    = 110 * time.Millisecond
	flashDuration      = 2 * time.Second
)

type pollMsg struct{ agents []state.Agent }
type spinMsg struct{}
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
	hasTmux  bool
	selfPane string
	popup    bool
	newCmd   string
	quitting bool
	spinning bool
	styles   styles
}

// New builds a sidebar model. It reads the environment once so the render loop
// stays free of side effects.
func New() Model {
	return Model{
		styles:   newStyles(theme.Load()),
		hasTmux:  tmux.Available(),
		selfPane: tmux.CurrentPane(),
		popup:    tmux.InPopup(),
		newCmd:   strings.TrimSpace(os.Getenv("AGENTDECK_NEW_CMD")),
	}
}

// Init starts polling. The spinner only starts once an agent is actually
// working, so an idle deck costs nothing between polls.
func (m Model) Init() tea.Cmd {
	return tea.Batch(poll(activePollInterval), tea.EnterAltScreen)
}

func poll(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(time.Time) tea.Msg {
		agents, err := state.Load()
		if err != nil {
			return pollMsg{agents: nil}
		}
		return pollMsg{agents: agents}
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
		return m, nil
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
		m.cursor = clamp(m.cursor, 0, len(m.agents)-1)
		if !m.spinning && m.anyRunning() {
			m.spinning = true
			return m, tea.Batch(poll(m.pollInterval()), spin())
		}
		return m, poll(m.pollInterval())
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
	switch msg.String() {
	case "q", "ctrl+c", "esc":
		m.quitting = true
		return m, tea.Quit
	case "j", "down", "ctrl+n":
		m.cursor = clamp(m.cursor+1, 0, len(m.agents)-1)
	case "k", "up", "ctrl+p":
		m.cursor = clamp(m.cursor-1, 0, len(m.agents)-1)
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = clamp(len(m.agents)-1, 0, len(m.agents)-1)
	case "enter", "l", "right", " ":
		return m.focusSelected()
	case "x", "d":
		if m.selected() != nil {
			m.confirmX = true
		}
	case "n":
		return m.spawnNew()
	case "r":
		return m, poll(activePollInterval)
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
	if err := tmux.KillPane(agent.Tmux.Pane); err != nil {
		return m, func() tea.Msg { return flashMsg{text: "nao deu pra matar: " + err.Error()} }
	}
	return m, func() tea.Msg { return flashMsg{text: "matei " + agent.Label} }
}

func (m Model) focusSelected() (tea.Model, tea.Cmd) {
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
	return m, func() tea.Msg { return flashMsg{text: "abrindo agente novo"} }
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
