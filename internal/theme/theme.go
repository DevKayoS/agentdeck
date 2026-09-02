// Package theme holds the colour palettes agentdeck can render with.
//
// Palettes are warm and low-contrast on purpose: the sidebar sits next to a
// Claude Code pane all day, so it has to recede until a status changes.
package theme

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette is every colour the sidebar needs.
type Palette struct {
	Name string

	Accent  lipgloss.Color // selection, key hints
	Text    lipgloss.Color // agent labels
	Muted   lipgloss.Color // secondary lines, help
	Faint   lipgloss.Color // rules and separators
	Done    lipgloss.Color // agent finished
	Waiting lipgloss.Color // agent needs the user
	Running lipgloss.Color // agent working
	Idle    lipgloss.Color // registered, doing nothing
}

// claude mirrors the Claude desktop app: warm off-white text, a single coral
// accent, and everything else pushed back into the background.
var claude = Palette{
	Name:    "claude",
	Accent:  "#d97757",
	Text:    "#e8e4dc",
	Muted:   "#8a857a",
	Faint:   "#3a3734",
	Done:    "#94b88a",
	Waiting: "#d9a441",
	Running: "#c8917a",
	Idle:    "#5c5851",
}

// kanagawa follows kanagawa-dragon, so the sidebar matches a LazyVim setup
// running the same colourscheme.
var kanagawa = Palette{
	Name:    "kanagawa",
	Accent:  "#c4746e",
	Text:    "#c5c9c5",
	Muted:   "#8a8980",
	Faint:   "#393836",
	Done:    "#8a9a7b",
	Waiting: "#c4b28a",
	Running: "#8ba4b0",
	Idle:    "#625e5a",
}

// oxocarbon is the brighter IBM-derived palette, kept for terminals themed
// around it.
var oxocarbon = Palette{
	Name:    "oxocarbon",
	Accent:  "#be95ff",
	Text:    "#f2f4f8",
	Muted:   "#6f6f6f",
	Faint:   "#393939",
	Done:    "#42be65",
	Waiting: "#ffe97b",
	Running: "#78a9ff",
	Idle:    "#525252",
}

var palettes = map[string]Palette{
	"claude":    claude,
	"kanagawa":  kanagawa,
	"dragon":    kanagawa,
	"oxocarbon": oxocarbon,
}

// Names lists the selectable palettes.
func Names() []string {
	return []string{"claude", "kanagawa", "oxocarbon"}
}

// Load returns the palette named by AGENTDECK_THEME, falling back to claude.
func Load() Palette {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("AGENTDECK_THEME")))
	if palette, ok := palettes[name]; ok {
		return palette
	}
	return claude
}
