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

// SidebarCommand is what a pane running the deck itself reports to tmux.
const SidebarCommand = "agentdeck"

// popupPrefixes name the sessions agentdeck-hatch opens in a popup: a Claude
// Code per directory, or a scratch shell per directory. They float over a
// window instead of being one, so the deck never lists them as a place to land.
var popupPrefixes = []string{"hatch-", "scratch-"}

// HatchCommand opens a popup session over the current window.
const HatchCommand = "agentdeck-hatch"

// IsPopupSession reports whether a session is one agentdeck-hatch opened.
func IsPopupSession(name string) bool {
	for _, prefix := range popupPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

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
	// A popup session is not somewhere the client can switch to: it only
	// makes sense floating over the window you are in, so reopen the popup.
	if session := sessionOf(pane); IsPopupSession(session) {
		return openPopup(session)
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

func sessionOf(pane string) string {
	out, err := exec.Command("tmux", "display-message", "-p", "-t", pane, "#{session_name}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// openPopup hands the popup to agentdeck-hatch without waiting for it: the
// popup lives as long as the user keeps it open, and the deck must not freeze
// for that long.
func openPopup(session string) error {
	cmd := exec.Command(HatchCommand, "attach", session)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// SetZoom makes a pane fill its window, or hands the window back. tmux only
// offers a toggle, so the current flag decides whether one is needed.
func SetZoom(pane string, on bool) error {
	pane = strings.TrimSpace(pane)
	if pane == "" {
		return nil
	}
	out, err := exec.Command("tmux", "display-message", "-p", "-t", pane, "#{window_zoomed_flag}").Output()
	if err != nil {
		return err
	}
	if (strings.TrimSpace(string(out)) == "1") == on {
		return nil
	}
	return run("resize-pane", "-Z", "-t", pane)
}

// KillPane closes the pane running an agent, and takes the window with it when
// all that would be left is the sidebar: a window holding a lone deck is an
// empty window the user then has to close by hand.
func KillPane(pane string) error {
	pane = strings.TrimSpace(pane)
	if pane == "" {
		return errors.New("no pane recorded for this agent")
	}
	before := Panes()
	window := PaneWindows(before)[pane]
	if err := run("kill-pane", "-t", pane); err != nil {
		return err
	}
	if window != "" && windowIsSpent(before, window, pane) {
		return run("kill-window", "-t", window)
	}
	return nil
}

// windowIsSpent reports whether killing `killed` would leave the window with
// nothing but sidebars in it.
func windowIsSpent(panes []Pane, window, killed string) bool {
	var kept, sidebars int
	for _, pane := range panes {
		if pane.Window != window || pane.ID == killed {
			continue
		}
		kept++
		if pane.IsSidebar() {
			sidebars++
		}
	}
	return kept > 0 && kept == sidebars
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
	// Start is the command tmux was asked to run. It matters because tmux
	// launches that through the login shell, so a deck started as "agentdeck"
	// reports "fish" as its current command.
	Start string
	Path  string
	// PID is the process tmux started in the pane, which is the root of the
	// tree the deck searches when it wants to know what is actually running.
	PID int
}

// InPopupSession reports whether the pane floats in an agentdeck-hatch popup.
func (p Pane) InPopupSession() bool {
	return IsPopupSession(p.Session)
}

// IsSidebar reports whether a pane is running the deck itself.
func (p Pane) IsSidebar() bool {
	return p.Command == SidebarCommand || p.Start == SidebarCommand
}

// paneFormat is tab separated because a pane path may contain spaces.
const paneFormat = "#{pane_id}\t#{window_id}\t#{session_name}\t#{window_index}\t" +
	"#{window_name}\t#{pane_active}\t#{pane_current_command}\t#{pane_start_command}\t" +
	"#{pane_current_path}\t#{pane_pid}"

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
	if len(fields) != 10 {
		return Pane{}, false
	}
	index, err := strconv.Atoi(fields[3])
	if err != nil {
		return Pane{}, false
	}
	// A pane with no readable pid is still a pane worth listing.
	pid, _ := strconv.Atoi(fields[9])
	return Pane{
		ID:      fields[0],
		Window:  fields[1],
		Session: fields[2],
		Index:   index,
		Name:    fields[4],
		Active:  fields[5] == "1",
		Command: fields[6],
		Start:   fields[7],
		Path:    fields[8],
		PID:     pid,
	}, true
}

// Capture returns the last `lines` lines a pane has on screen, which is what
// lets the deck preview a window without switching to it. tmux keeps the
// content of panes you are not looking at, so this works for any window.
func Capture(pane string, lines int) []string {
	pane = strings.TrimSpace(pane)
	if pane == "" || lines <= 0 {
		return nil
	}
	// -e keeps the pane's own colours, which is the whole point of showing the
	// real screen rather than a description of it.
	out, err := exec.Command("tmux", "capture-pane", "-e", "-p", "-t", pane, "-S", "-"+strconv.Itoa(lines)).Output()
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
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
