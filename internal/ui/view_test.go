package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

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
	for _, want := range []string{"terminais", "IS-2943", "lampzap", cursorGlyph, "mover"} {
		if !strings.Contains(out, want) {
			t.Errorf("View() missing %q:\n%s", want, out)
		}
	}
}

func TestTerminalRowLeadsWithItsBranch(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{{
		SessionID: "tmux:%6", Label: "nvim", Branch: "IS-2942", Dir: "/srv/lamp",
		Status: state.StatusTerminal, Tool: "nvim", Tmux: state.Tmux{Index: 6},
	}}

	out := m.View()
	if !strings.Contains(out, "IS-2942 - nvim") {
		t.Errorf("want the row named IS-2942 - nvim:\n%s", out)
	}
	if !strings.Contains(out, "6 · /srv/lamp") || strings.Contains(out, "nvim · ") {
		t.Errorf("want the sub line to stay the window and path:\n%s", out)
	}
}

func TestAgentRowIsNotRenamedByItsBranch(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{{SessionID: "a", Label: "IS-2943", Branch: "main", Status: state.StatusDone}}

	if out := m.View(); strings.Contains(out, "main - IS-2943") {
		t.Errorf("an agent keeps its own name:\n%s", out)
	}
}

func TestHeaderCountsTerminalsAlongsideAgents(t *testing.T) {
	m := New()
	m.agents = []state.Agent{
		{SessionID: "a", Label: "IS-2943", Status: state.StatusDone},
		{Label: "torre", Status: state.StatusTerminal},
		{Label: "fish", Status: state.StatusTerminal},
	}
	got := m.header(30)
	if !strings.Contains(got, "terminais") || !strings.HasSuffix(strings.TrimSpace(got), "3") {
		t.Errorf("header() = %q, want the terminais title and a count of 3", got)
	}
}

func TestViewWithoutAgentsShowsEmptyState(t *testing.T) {
	m := New()
	m.width = 30
	if out := m.View(); !strings.Contains(out, "nenhum terminal aberto") {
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

func TestCursorAndCurrentAreToldApart(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{
		{SessionID: "a", Label: "primeiro", Status: state.StatusIdle},
		{SessionID: "b", Label: "segundo", Status: state.StatusIdle},
	}
	m.current, m.cursor = 0, 1

	lines := strings.Split(m.View(), "\n")
	var currentLine, cursorLine string
	for _, line := range lines {
		if strings.Contains(line, "primeiro") {
			currentLine = line
		}
		if strings.Contains(line, "segundo") {
			cursorLine = line
		}
	}

	if !strings.HasPrefix(strings.TrimLeft(currentLine, " "), currentBar) {
		t.Errorf("current row = %q, want it to lead with %q", currentLine, currentBar)
	}
	if strings.Contains(currentLine, cursorGlyph) {
		t.Errorf("current row = %q, want no cursor glyph on it", currentLine)
	}
	if !strings.Contains(cursorLine, cursorGlyph) {
		t.Errorf("cursor row = %q, want the cursor glyph %q", cursorLine, cursorGlyph)
	}
	if strings.Contains(cursorLine, currentBar) {
		t.Errorf("cursor row = %q, want no current bar on it", cursorLine)
	}
}

func TestTheSameRowCanBeBothCursorAndCurrent(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = []state.Agent{{SessionID: "a", Label: "unico", Status: state.StatusIdle}}
	m.current, m.cursor = 0, 0

	line := m.View()
	if !strings.Contains(line, currentBar) || !strings.Contains(line, cursorGlyph) {
		t.Errorf("want both marks on the only row:\n%s", line)
	}
}

func TestFitPreviewKeepsTheLastLinesThatFit(t *testing.T) {
	lines := []string{"um", "dois", "tres", "", "  "}

	got := fitPreview(lines, 10, 2)

	if len(got) != 2 || got[0] != "dois" || got[1] != "tres" {
		t.Errorf("fitPreview = %q, want the last two lines with the blank tail dropped", got)
	}
}

func TestFitPreviewKeepsBlankLinesInsideTheOutput(t *testing.T) {
	got := fitPreview([]string{"cabecalho", "", "corpo"}, 10, 5)

	if len(got) != 3 || got[1] != "" {
		t.Errorf("fitPreview = %q, want the pane's own spacing untouched", got)
	}
}

func TestFitPreviewTruncatesWideLines(t *testing.T) {
	got := fitPreview([]string{strings.Repeat("x", 40)}, 10, 5)
	if len(got) != 1 || len([]rune(got[0])) != 10 {
		t.Errorf("fitPreview = %q, want one line of 10 cells", got)
	}
}

func TestWideDeckShowsThePreviewBesideTheList(t *testing.T) {
	m := New()
	m.width, m.height = 90, 12
	m.agents = []state.Agent{{SessionID: "a", Label: "torre", Status: state.StatusIdle, Dir: "/tmp"}}
	m.preview = []string{"deploys pendentes: 3"}

	out := m.View()
	if !strings.Contains(out, "deploys pendentes: 3") {
		t.Errorf("want the preview beside the list:\n%s", out)
	}
	if !strings.Contains(out, "torre") {
		t.Errorf("want the list to survive the split:\n%s", out)
	}
}

func TestNarrowDeckStaysAListOnly(t *testing.T) {
	m := New()
	m.width, m.height = 30, 12
	m.agents = []state.Agent{{SessionID: "a", Label: "torre", Status: state.StatusIdle, Dir: "/tmp"}}
	m.preview = []string{"nao deveria aparecer"}

	if out := m.View(); strings.Contains(out, "nao deveria aparecer") {
		t.Errorf("a 30 column sidebar has no room for a preview:\n%s", out)
	}
}

func manyAgents(n int) []state.Agent {
	agents := make([]state.Agent, 0, n)
	for i := 0; i < n; i++ {
		agents = append(agents, state.Agent{
			SessionID: fmt.Sprintf("s%d", i),
			Label:     fmt.Sprintf("agente-%d", i),
			Status:    state.StatusIdle,
			UpdatedAt: time.Now().Unix(),
		})
	}
	return agents
}

func TestLongListScrollsToKeepTheCursorVisible(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = manyAgents(20)
	m.cursor = 19

	out := m.View()
	if !strings.Contains(out, "agente-19") {
		t.Errorf("the cursor row must be on screen:\n%s", out)
	}
	if strings.Contains(out, "agente-0\n") {
		t.Errorf("the top of the list must scroll away:\n%s", out)
	}
	if lines := strings.Count(out, "\n") + 1; lines > m.height {
		t.Errorf("rendered %d lines into a %d line pane", lines, m.height)
	}
}

func TestShortListIsNotScrolled(t *testing.T) {
	m := New()
	m.width, m.height = 30, 20
	m.agents = manyAgents(2)

	out := m.View()
	for _, want := range []string{"agente-0", "agente-1"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q on screen:\n%s", want, out)
		}
	}
}

func TestPreviewKeepsTheTerminalsOwnColours(t *testing.T) {
	m := New()
	m.width, m.height = 90, 12
	m.agents = []state.Agent{{SessionID: "a", Label: "torre", Status: state.StatusIdle, Dir: "/tmp"}}
	m.preview = []string{"\x1b[32mverde\x1b[0m e \x1b[31mvermelho\x1b[0m"}

	out := m.View()
	for _, want := range []string{"\x1b[32m", "\x1b[31m", "verde", "vermelho"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q kept in the preview:\n%q", want, out)
		}
	}
}

func TestFitPreviewMeasuresColouredLinesByWhatIsVisible(t *testing.T) {
	line := "\x1b[32m" + strings.Repeat("x", 20) + "\x1b[0m"

	got := fitPreview([]string{line}, 10, 5)

	if len(got) != 1 {
		t.Fatalf("fitPreview = %q, want one line", got)
	}
	if visible := ansi.StringWidth(got[0]); visible != 10 {
		t.Errorf("visible width = %d, want 10 (escapes must not count)", visible)
	}
	if !strings.Contains(got[0], "\x1b[32m") {
		t.Errorf("the colour must survive the cut: %q", got[0])
	}
}

func TestSubtitleNamesOnlyTheNonClaudeAgents(t *testing.T) {
	m := New()
	now := time.Now()
	at := now.Add(-5 * time.Second).Unix()

	claude := state.Agent{Status: state.StatusRunning, Tool: "Bash", UpdatedAt: at}
	if got := m.subtitle(claude, now); strings.Contains(got, "claude") {
		t.Errorf("a Claude Code row must not be labelled: %q", got)
	}

	codex := state.Agent{Kind: state.KindCodex, Status: state.StatusRunning, Tool: "shell", UpdatedAt: at}
	got := m.subtitle(codex, now)
	if !strings.HasPrefix(got, "codex · ") {
		t.Errorf("codex subtitle = %q, want it to name the agent first", got)
	}
	if !strings.Contains(got, "shell") {
		t.Errorf("codex subtitle lost the tool: %q", got)
	}
}

func TestTerminalRowIsNeverLabelledWithAnAgent(t *testing.T) {
	m := New()
	now := time.Now()
	terminal := state.Agent{Status: state.StatusTerminal, Dir: "/tmp", UpdatedAt: now.Unix()}
	if got := m.subtitle(terminal, now); strings.Contains(got, "claude") {
		t.Errorf("terminal subtitle = %q, want no agent name", got)
	}
}
