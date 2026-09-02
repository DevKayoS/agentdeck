// Package tmux wraps the handful of tmux commands agentdeck needs to move
// focus between agent panes.
package tmux

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ErrNoServer is returned when tmux is not running or not on PATH.
var ErrNoServer = errors.New("tmux server not reachable")

// Available reports whether tmux commands can run at all.
func Available() bool {
	if _, err := exec.LookPath("tmux"); err != nil {
		return false
	}
	return run("list-sessions") == nil
}

// Focus moves the client to the given pane, switching session and window as
// needed. An empty pane id is a no-op rather than an error, so records written
// outside tmux stay harmless.
func Focus(pane string) error {
	pane = strings.TrimSpace(pane)
	if pane == "" {
		return nil
	}
	if err := run("switch-client", "-t", pane); err != nil {
		// switch-client fails when we are not attached to a client; inside a
		// popup select-window is still the right move.
		if err := run("select-window", "-t", pane); err != nil {
			return err
		}
	}
	if err := run("select-window", "-t", pane); err != nil {
		return err
	}
	return run("select-pane", "-t", pane)
}

// KillPane closes the pane running an agent.
func KillPane(pane string) error {
	pane = strings.TrimSpace(pane)
	if pane == "" {
		return errors.New("no pane recorded for this agent")
	}
	return run("kill-pane", "-t", pane)
}

// PaneAlive reports whether the pane still exists in the tmux server.
func PaneAlive(pane string) bool {
	pane = strings.TrimSpace(pane)
	if pane == "" {
		return false
	}
	return run("has-session", "-t", pane) == nil
}

// CurrentPane is the pane agentdeck itself is running in, if any.
func CurrentPane() string {
	return strings.TrimSpace(os.Getenv("TMUX_PANE"))
}

// Pane is one tmux pane and the window it lives in. It carries enough context
// for the deck to describe a window that holds no agent at all.
type Pane struct {
	ID      string
	Window  string
	Session string
	Index   int
	Name    string
	Active  bool
	Command string
	Path    string
}

// paneFormat is tab separated because a pane path may contain spaces.
const paneFormat = "#{pane_id}\t#{window_id}\t#{session_name}\t#{window_index}\t" +
	"#{window_name}\t#{pane_active}\t#{pane_current_command}\t#{pane_current_path}"

// Panes lists every pane in the server. A tmux that is not running yields no
// panes rather than an error: the deck still renders, it just cannot say which
// window anything is in.
func Panes() []Pane {
	out, err := exec.Command("tmux", "list-panes", "-a", "-F", paneFormat).Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	panes := make([]Pane, 0, len(lines))
	for _, line := range lines {
		if pane, ok := parsePane(line); ok {
			panes = append(panes, pane)
		}
	}
	return panes
}

func parsePane(line string) (Pane, bool) {
	fields := strings.Split(line, "\t")
	if len(fields) != 8 {
		return Pane{}, false
	}
	index, err := strconv.Atoi(fields[3])
	if err != nil {
		return Pane{}, false
	}
	return Pane{
		ID:      fields[0],
		Window:  fields[1],
		Session: fields[2],
		Index:   index,
		Name:    fields[4],
		Active:  fields[5] == "1",
		Command: fields[6],
		Path:    fields[7],
	}, true
}

// PaneWindows maps every pane to the window holding it, so the deck can tell
// which agent shares a window with the sidebar.
func PaneWindows(panes []Pane) map[string]string {
	windows := make(map[string]string, len(panes))
	for _, pane := range panes {
		windows[pane.ID] = pane.Window
	}
	return windows
}

// InPopup reports whether we are running inside `tmux display-popup`, where
// the deck should close itself after focusing an agent.
func InPopup() bool {
	return os.Getenv("AGENTDECK_POPUP") == "1"
}

func run(args ...string) error {
	cmd := exec.Command("tmux", args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
}
