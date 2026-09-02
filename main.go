// Command agentdeck shows the Claude Code agents running in your tmux session
// as a keyboard-driven sidebar, and feeds the same state to the tmux status bar.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/state"
	"github.com/DevKayoS/agentdeck/internal/ui"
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
	fmt.Println(`agentdeck — sidebar de agentes Claude Code para tmux

uso:
  agentdeck                painel interativo (padrao)
  agentdeck tmux-status    linha unica para a status bar do tmux
  agentdeck list           estado atual em JSON
  agentdeck version

ambiente:
  AGENTDECK_DIR       onde ficam os registros (padrao: XDG data dir)
  AGENTDECK_NEW_CMD   comando disparado pela tecla n
  AGENTDECK_POPUP=1   fecha o painel depois de focar um agente`)
}

func runSidebar() error {
	program := tea.NewProgram(ui.New(), tea.WithAltScreen())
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
	segments := make([]string, 0, len(agents))
	for _, agent := range agents {
		segments = append(segments, statusSegment(agent))
	}
	fmt.Print(strings.Join(segments, " "))
	return nil
}

func statusSegment(agent state.Agent) string {
	colour, marker := "colour245", "○"
	switch agent.Status {
	case state.StatusDone:
		colour, marker = "colour78", "●"
	case state.StatusWaiting:
		colour, marker = "colour221", "●"
	case state.StatusRunning:
		colour, marker = "colour111", "◍"
	}
	return fmt.Sprintf("#[fg=%s]%s %s#[default]", colour, marker, agent.Label)
}
