package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DevKayoS/agentdeck/internal/state"
)

func TestTruncate(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"IS-2943", 30, "IS-2943"},
		{"IS-2943-branch-comprida", 10, "IS-2943-b…"},
		{"abc", 1, "…"},
		{"abc", 0, ""},
		{"acentuação", 30, "acentuação"},
	}
	for _, tc := range cases {
		if got := truncate(tc.in, tc.width); got != tc.want {
			t.Errorf("truncate(%q,%d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
	}
}

func TestHumanizeAge(t *testing.T) {
	cases := map[time.Duration]string{
		4 * time.Second:  "4s",
		90 * time.Second: "1m",
		3 * time.Hour:    "3h",
	}
	for d, want := range cases {
		if got := humanizeAge(d); got != want {
			t.Errorf("humanizeAge(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestMarkerSpinsOnlyWhileRunning(t *testing.T) {
	m := New()
	if got := m.marker(state.StatusDone); got != "●" {
		t.Errorf("done marker = %q", got)
	}
	if got := m.marker(state.StatusIdle); got != "○" {
		t.Errorf("idle marker = %q", got)
	}

	first := m.marker(state.StatusRunning)
	m.frame++
	if second := m.marker(state.StatusRunning); second == first {
		t.Error("running marker must advance between frames")
	}
}

func TestSubtitleReflectsStatus(t *testing.T) {
	m := New()
	now := time.Now()
	at := now.Add(-5 * time.Second).Unix()

	running := state.Agent{Status: state.StatusRunning, Tool: "Bash", UpdatedAt: at}
	if got := m.subtitle(running, now); !strings.Contains(got, "Bash") {
		t.Errorf("running subtitle lost the tool: %q", got)
	}

	waiting := state.Agent{Status: state.StatusWaiting, UpdatedAt: at}
	if got := m.subtitle(waiting, now); !strings.Contains(got, "esperando") {
		t.Errorf("waiting subtitle = %q", got)
	}

	done := state.Agent{Status: state.StatusDone, UpdatedAt: at}
	if got := m.subtitle(done, now); !strings.Contains(got, "terminou") {
		t.Errorf("done subtitle = %q", got)
	}
}

func TestViewListsAgentsAndMarksCursor(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "a", Label: "IS-2943", Status: state.StatusDone, UpdatedAt: time.Now().Unix()},
		{SessionID: "b", Label: "lampzap", Status: state.StatusRunning, Tool: "Edit", UpdatedAt: time.Now().Unix()},
	}
	m.cursor = 1

	out := m.View()
	for _, want := range []string{"agentes", "IS-2943", "lampzap", "▌", "mover"} {
		if !strings.Contains(out, want) {
			t.Errorf("View() missing %q:\n%s", want, out)
		}
	}
}

func TestViewWithoutAgentsShowsEmptyState(t *testing.T) {
	m := New()
	m.width = 30
	if out := m.View(); !strings.Contains(out, "nenhum agente ativo") {
		t.Errorf("empty View() = %q", out)
	}
}

func TestShortenPathUsesTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory in this environment")
	}
	if got := shortenPath(home); got != "~" {
		t.Errorf("shortenPath(home) = %q, want ~", got)
	}
	if got := shortenPath(filepath.Join(home, "work", "repo")); got != "~/work/repo" {
		t.Errorf("shortenPath = %q, want ~/work/repo", got)
	}
	if got := shortenPath("/etc/hosts"); got != "/etc/hosts" {
		t.Errorf("path outside home must not change: %q", got)
	}
}

func TestSubtitleShortensHomePaths(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory in this environment")
	}
	m := New()
	agent := state.Agent{Status: state.StatusIdle, Dir: home, UpdatedAt: time.Now().Unix()}
	if got := m.subtitle(agent, time.Now()); !strings.HasPrefix(got, "~ ·") {
		t.Errorf("idle subtitle = %q, want it to start with ~", got)
	}
}

func TestCurrentAgentIsTaggedInTheRow(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "a", Label: "deploy", Status: state.StatusIdle, Dir: "/tmp/deploy", UpdatedAt: time.Now().Unix()},
		{SessionID: "b", Label: "sidebar", Status: state.StatusIdle, Dir: "/tmp/sidebar", UpdatedAt: time.Now().Unix()},
	}
	m.current = 1

	out := m.View()
	if strings.Count(out, currentTag) != 1 {
		t.Errorf("want exactly one %q tag, got:\n%s", currentTag, out)
	}
	lines := strings.Split(out, "\n")
	var tagged int
	for i, line := range lines {
		if strings.Contains(line, currentTag) {
			tagged = i
		}
	}
	if !strings.Contains(lines[tagged-1], "sidebar") {
		t.Errorf("the tag landed on the wrong agent:\n%s", out)
	}
}

func TestTerminalRowShowsItsPathAndNoAge(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{{
		SessionID: "tmux:%4",
		Label:     "agentdeck",
		Dir:       filepath.Join(os.Getenv("HOME"), "agentdeck"),
		Status:    state.StatusTerminal,
		Tool:      "fish",
		UpdatedAt: time.Now().Add(-3 * time.Hour).Unix(),
	}}

	out := m.View()
	if !strings.Contains(out, "~/agentdeck") {
		t.Errorf("want the terminal path in:\n%s", out)
	}
	if strings.Contains(out, "3h") {
		t.Errorf("a terminal has no turn to age:\n%s", out)
	}
	if !strings.Contains(out, terminalMarker) {
		t.Errorf("want the terminal marker %q in:\n%s", terminalMarker, out)
	}
}

func TestTerminalRunningSomethingShowsTheCommand(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "tmux:%5", Label: "torre", Dir: "/tmp", Status: state.StatusTerminal, Tool: "nvim"},
		{SessionID: "tmux:%6", Label: "shell", Dir: "/tmp", Status: state.StatusTerminal, Tool: "fish"},
	}

	out := m.View()
	if !strings.Contains(out, "nvim · ") {
		t.Errorf("want the running command in:\n%s", out)
	}
	if strings.Contains(out, "fish · ") {
		t.Errorf("a bare shell is noise, not context:\n%s", out)
	}
}

func TestHeaderCountsAgentsNotTerminals(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "a", Label: "um", Status: state.StatusIdle},
		{SessionID: "tmux:%1", Label: "dois", Status: state.StatusTerminal},
	}

	if got := m.header(30); !strings.HasSuffix(strings.TrimRight(got, " "), "1") {
		t.Errorf("header = %q, want it to count only the agent", got)
	}
}

func TestConfirmNamesWhatIsBeingClosed(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "a", Label: "agente", Status: state.StatusIdle},
		{SessionID: "tmux:%1", Label: "shell", Status: state.StatusTerminal},
	}
	m.confirmX = true

	if got := m.footer(30); !strings.Contains(got, "matar agente?") {
		t.Errorf("footer = %q, want the agent wording", got)
	}
	m.cursor = 1
	if got := m.footer(30); !strings.Contains(got, "fechar esse pane?") {
		t.Errorf("footer = %q, want the terminal wording", got)
	}
}
