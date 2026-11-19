// Command agentdeck shows the Claude Code agents running in your tmux session
// as a keyboard-driven sidebar, and feeds the same state to the tmux status bar.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DevKayoS/agentdeck/internal/queue"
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
	case "queue", "fila":
		return runQueue(os.Args[2:])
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
  agentdeck queue new <pane>          popup pra enfileirar (Alt+q)
  agentdeck queue add <pane> <texto>  enfileira sem popup
  agentdeck queue list                fila atual em JSON
  agentdeck queue kick [--wait] [pane]  manda o proximo item se o agente estiver livre
  agentdeck queue clear <pane>        esvazia a fila do pane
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

// runQueue is everything around the per-agent queue of prompts.
func runQueue(args []string) error {
	action := "list"
	if len(args) > 0 {
		action, args = args[0], args[1:]
	}
	switch action {
	case "new":
		pane := tmuxPaneArg(args)
		target, err := ui.ResolveTarget(pane)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			time.Sleep(1500 * time.Millisecond)
			return nil
		}
		theme.EnableTrueColor()
		final, err := tea.NewProgram(ui.NewCompose(target), tea.WithAltScreen()).Run()
		if err != nil {
			return err
		}
		text := final.(ui.Compose).Submitted
		if text == "" {
			return nil
		}
		if _, err := queue.Add(target.Tmux.Pane, target.Label, text); err != nil {
			return err
		}
		spawnKick(target.Tmux.Pane)
		return nil
	case "add":
		if len(args) < 2 {
			return fmt.Errorf("uso: agentdeck queue add <pane> <texto>")
		}
		target, err := ui.ResolveTarget(args[0])
		if err != nil {
			return err
		}
		item, err := queue.Add(target.Tmux.Pane, target.Label, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		fmt.Println(item.ID)
		spawnKick(target.Tmux.Pane)
		return nil
	case "list":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		items := queue.List()
		if items == nil {
			items = []queue.Item{}
		}
		return encoder.Encode(items)
	case "kick":
		wait := false
		var rest []string
		for _, arg := range args {
			if arg == "--wait" {
				wait = true
			} else {
				rest = append(rest, arg)
			}
		}
		if wait {
			// Called from the Stop hook: the agent has to settle first.
			time.Sleep(queue.Settle + 300*time.Millisecond)
		}
		if len(rest) == 0 {
			queue.KickAll()
			return nil
		}
		_, err := queue.Kick(rest[0])
		return err
	case "clear":
		pane := tmuxPaneArg(args)
		fmt.Println(queue.Clear(pane))
		return nil
	default:
		return fmt.Errorf("acao de fila desconhecida: %s", action)
	}
}

// tmuxPaneArg is the pane named on the command line, or the one we run in.
func tmuxPaneArg(args []string) string {
	// A format tmux left unexpanded is no pane at all.
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" && !strings.Contains(args[0], "#{") {
		return strings.TrimSpace(args[0])
	}
	return strings.TrimSpace(os.Getenv("TMUX_PANE"))
}

// spawnKick tries to hand the new item over right away, in a process of its
// own so the popup can close without waiting for the paste.
func spawnKick(pane string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "queue", "kick", pane)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}
