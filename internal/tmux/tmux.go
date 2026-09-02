// Package tmux wraps the handful of tmux commands agentdeck needs to move
// focus between agent panes.
package tmux

import (
	"errors"
	"os"
	"os/exec"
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

// PaneWindows maps every pane in the server to the window holding it, so the
// deck can tell which agent shares a window with the sidebar. A tmux that is
// not running yields an empty map rather than an error: the deck still renders,
// it just cannot point at a current agent.
func PaneWindows() map[string]string {
	out, err := exec.Command("tmux", "list-panes", "-a", "-F", "#{pane_id} #{window_id}").Output()
	if err != nil {
		return nil
	}
	windows := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			windows[fields[0]] = fields[1]
		}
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
