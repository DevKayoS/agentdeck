// Package state reads and writes the on-disk records that describe every
// coding agent session agentdeck knows about.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Status is the lifecycle phase of an agent, as reported by its hooks.
type Status string

const (
	StatusIdle    Status = "idle"    // registered, no prompt yet
	StatusRunning Status = "running" // actively working on a turn
	StatusWaiting Status = "waiting" // asking the user for something
	StatusDone    Status = "done"    // finished its turn

	// StatusTerminal is not an agent state: it marks a tmux window the
	// deck lists so plain terminals stay reachable alongside the agents.
	StatusTerminal Status = "terminal"
)

// Kind is which coding agent a record describes. Records written before the
// deck knew about more than one agent carry no kind, so the zero value reads
// as Claude Code.
type Kind string

const (
	KindClaude Kind = "claude"
	KindCodex  Kind = "codex"
)

// kindNames are the labels the deck shows for each agent it knows.
var kindNames = map[Kind]string{
	KindClaude: "claude",
	KindCodex:  "codex",
}

// StaleAfter is how long a record may go without an update before agentdeck
// treats the agent as gone. Hooks refresh records on every tool call, so a
// live agent updates far more often than this.
const StaleAfter = 12 * time.Hour

// Tmux locates an agent inside a running tmux server.
type Tmux struct {
	Pane    string `json:"pane,omitempty"`
	Window  string `json:"window,omitempty"`
	Session string `json:"session,omitempty"`
	// Index is the window number you would type after the tmux prefix.
	Index int `json:"index,omitempty"`
}

// Agent is one coding agent session.
type Agent struct {
	SessionID string `json:"session_id"`
	// Kind is the agent that wrote the record: empty means Claude Code.
	Kind  Kind   `json:"agent,omitempty"`
	Label string `json:"label"`
	// Title is the conversation title the agent generated, when it has one.
	Title     string `json:"title,omitempty"`
	Dir       string `json:"dir"`
	Branch    string `json:"branch,omitempty"`
	Status    Status `json:"status"`
	Tool      string `json:"tool,omitempty"`
	Message   string `json:"message,omitempty"`
	Tmux      Tmux   `json:"tmux,omitempty"`
	StartedAt int64  `json:"started_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// AgentKind is the record's kind with the Claude Code default applied.
func (a Agent) AgentKind() Kind {
	if a.Kind == "" {
		return KindClaude
	}
	return a.Kind
}

// KindName is the short name the deck shows for the agent behind a record.
func (a Agent) KindName() string {
	kind := a.AgentKind()
	if name, ok := kindNames[kind]; ok {
		return name
	}
	return string(kind)
}

// Stale reports whether the record is too old to still describe a live agent.
func (a Agent) Stale(now time.Time) bool {
	return now.Sub(time.Unix(a.UpdatedAt, 0)) > StaleAfter
}

// Since is how long the agent has held its current status.
func (a Agent) Since(now time.Time) time.Duration {
	return now.Sub(time.Unix(a.UpdatedAt, 0))
}

// Dir returns the directory holding agent records. AGENTDECK_DIR overrides it,
// otherwise it follows XDG_DATA_HOME with the usual ~/.local/share fallback.
func Dir() string {
	if custom := strings.TrimSpace(os.Getenv("AGENTDECK_DIR")); custom != "" {
		return custom
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "agentdeck", "agents")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "agentdeck", "agents")
	}
	return filepath.Join(home, ".local", "share", "agentdeck", "agents")
}

// Load reads every agent record, newest activity first. Unreadable or
// malformed files are skipped rather than failing the whole listing, so one
// half-written record never blanks the sidebar.
func Load() ([]Agent, error) {
	dir := Dir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	now := time.Now()
	agents := make([]Agent, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		agent, err := read(filepath.Join(dir, entry.Name()))
		if err != nil || agent.Stale(now) {
			continue
		}
		agents = append(agents, agent)
	}

	sort.SliceStable(agents, func(i, j int) bool {
		return agents[i].StartedAt < agents[j].StartedAt
	})
	return agents, nil
}

func read(path string) (Agent, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Agent{}, err
	}
	var agent Agent
	if err := json.Unmarshal(raw, &agent); err != nil {
		return Agent{}, err
	}
	if agent.SessionID == "" {
		return Agent{}, errors.New("record has no session_id")
	}
	return agent, nil
}

// Remove deletes the record for a session. It is how the deck forgets an agent
// whose pane is gone: Claude Code drops its record on SessionEnd, but a pane
// killed outright never gets to run that hook, so the record would otherwise
// linger until StaleAfter. A record that is already gone is a success.
func Remove(sessionID string) error {
	name := strings.TrimSpace(sessionID)
	if name == "" {
		return errors.New("no session id to remove")
	}
	if name != filepath.Base(name) || strings.ContainsRune(name, os.PathSeparator) {
		return errors.New("session id is not a plain file name: " + sessionID)
	}
	err := os.Remove(filepath.Join(Dir(), name+".json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
