package ui

import (
	"fmt"
	"path/filepath"

	"github.com/DevKayoS/agentdeck/internal/tmux"
)

// noWindowTitle heads the agents that were started outside tmux, which have no
// window to be grouped under.
const noWindowTitle = "sem janela"

// windowTitles names every tmux window the deck can group rows under, keyed by
// window id. A window is named the way the status bar numbers it, so a group
// reads "1 · torre" and you know what to type to get there. A window whose
// name is only the shell it started with says nothing, so it is named after
// the folder its active pane sits in instead. When more than one session is
// running the session leads, since window numbers repeat across sessions.
func windowTitles(panes []tmux.Pane) map[string]string {
	sessions := make(map[string]bool)
	active := make(map[string]tmux.Pane)
	for _, pane := range panes {
		if pane.InPopupSession() {
			continue
		}
		sessions[pane.Session] = true
		if current, ok := active[pane.Window]; !ok || (pane.Active && !current.Active) {
			active[pane.Window] = pane
		}
	}

	titles := make(map[string]string, len(active))
	for window, pane := range active {
		titles[window] = windowTitle(pane, len(sessions) > 1)
	}
	return titles
}

func windowTitle(pane tmux.Pane, withSession bool) string {
	name := pane.Name
	if name == "" || shells[name] || name == tmux.SidebarCommand {
		name = filepath.Base(pane.Path)
	}
	if withSession {
		return fmt.Sprintf("%s:%d · %s", pane.Session, pane.Index, name)
	}
	return fmt.Sprintf("%d · %s", pane.Index, name)
}

// group is the window a row belongs to, or "" for an agent with no pane.
func (m Model) group(i int) string {
	return m.windows[m.agents[i].Tmux.Pane]
}

// grouped reports whether the deck has windows to group by at all. Outside
// tmux there are none, and the list stays the flat list it always was.
func (m Model) grouped() bool {
	return len(m.titles) > 0
}

// startsGroup reports whether row i opens a group on screen: the first row
// shown always does, so a scrolled list still says which window it is in.
func (m Model) startsGroup(i, first int) bool {
	if !m.grouped() {
		return false
	}
	return i == first || m.group(i) != m.group(i-1)
}

// groupTitle is the heading for the window row i lives in.
func (m Model) groupTitle(i int) string {
	if title, ok := m.titles[m.group(i)]; ok {
		return title
	}
	return noWindowTitle
}

// inOwnWindow reports whether row i lives in the window the deck itself is in.
func (m Model) inOwnWindow(i int) bool {
	own, ok := m.windows[m.selfPane]
	return ok && own != "" && m.group(i) == own
}
