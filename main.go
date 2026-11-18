// Command agentdeck shows the Claude Code agents running in your tmux session
// as a keyboard-driven sidebar, and feeds the same state to the tmux status bar.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/theme"
	"github.com/DevKayoS/agentdeck/internal/ui"
	"github.com/DevKayoS/agentdeck/internal/usage"
)

const version = "0.1.0"

func main() {
	command := "sidebar"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	if err := dispatch(command); err != nil {
		fmt.Fprintln(os.Stderr, "agentdeck:", err)
		os.Exit(1)
	}
}

func dispatch(command string) error {
	switch command {
	case "sidebar":
		return runSidebar()
	case "tmux-status":
		return runTmuxStatus()
	case "list":
		return runList()
	case "statusline":
		return runStatusline()
	case "version", "--version", "-v":
		fmt.Println("agentdeck", version)
		return nil
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("comando desconhecido: %s", command)
	}
}

func printUsage() {
	fmt.Println(`agentdeck — sidebar de agentes (Claude Code, Codex) para tmux

uso:
  agentdeck                painel interativo (padrao)
  agentdeck tmux-status    linha unica para a status bar do tmux
  agentdeck list           estado atual em JSON
  agentdeck statusline     statusLine do Claude Code: grava o usage pro deck
  agentdeck version

ambiente:
  AGENTDECK_DIR       onde ficam os registros (padrao: XDG data dir)
  AGENTDECK_NEW_CMD   comando disparado pela tecla n
  AGENTDECK_POPUP=1   fecha o painel depois de focar um agente
  AGENTDECK_THEME     claude (padrao), kanagawa, oxocarbon
  AGENTDECK_TRUECOLOR 1 forca 24-bit, 0 desliga`)
}

func runSidebar() error {
	theme.EnableTrueColor()
	// Focus reporting is what lets the deck give a zoomed window back when you
	// move away from it with a pane key instead of Enter.
	program := tea.NewProgram(ui.New(), tea.WithAltScreen(), tea.WithReportFocus())
	_, err := program.Run()
	return err
}

func runList() error {
	agents, err := state.Load()
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(agents)
}

// runTmuxStatus prints agents as coloured tmux status-bar segments. It never
// fails loudly: a broken status command would break the whole tmux bar.
func runTmuxStatus() error {
	agents, err := state.Load()
	if err != nil || len(agents) == 0 {
		fmt.Print("")
		return nil
	}
	palette := theme.Load()
	segments := make([]string, 0, len(agents))
	for _, agent := range agents {
		segments = append(segments, statusSegment(agent, palette))
	}
	fmt.Print(strings.Join(segments, " "))
	return nil
}

// statusSegment renders one agent for the tmux status bar, using the same
// palette as the sidebar so the two never disagree about what green means.
func statusSegment(agent state.Agent, palette theme.Palette) string {
	colour, marker := palette.Idle, "○"
	switch agent.Status {
	case state.StatusDone:
		colour, marker = palette.Done, "●"
	case state.StatusWaiting:
		colour, marker = palette.Waiting, "●"
	case state.StatusRunning:
		colour, marker = palette.Running, "◍"
	}
	return fmt.Sprintf("#[fg=%s]%s %s#[fg=default]", colour, marker, agent.Label)
}

// tokensRecount is how often the statusline re-reads today's transcripts:
// it runs on every message, and the count does not need to be any fresher.
const tokensRecount = 30 * time.Second

// runStatusline is Claude Code's statusLine command. It records the quota
// snapshot and today's token count where the deck reads them, then prints a
// short line for Claude Code itself. Like tmux-status it never fails loudly.
func runStatusline() error {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil
	}
	in, err := usage.ParseStatusInput(raw)
	if err != nil {
		return nil
	}
	now := time.Now()
	if path := usage.Path(); path != "" {
		if snap, ok, err := in.SnapshotJSON(now); ok && err == nil {
			_ = usage.WriteAtomic(path, snap)
		}
	}
	if path, dir := usage.TokensPath(), usage.ProjectsDir(); path != "" && dir != "" {
		info, err := os.Stat(path)
		stale := err != nil || now.Sub(info.ModTime()) >= tokensRecount ||
			info.ModTime().Format(time.DateOnly) != now.Format(time.DateOnly)
		if stale {
			if counted, err := usage.CountTokensToday(dir, now); err == nil {
				_ = usage.WriteAtomic(path, counted)
			}
		}
	}
	fmt.Print(in.Line())
	return nil
}
