package theme

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// EnableTrueColor pins lipgloss to 24-bit colour when the terminal supports it.
//
// tmux does not forward COLORTERM by default, so a palette rendered inside a
// pane silently degrades to the nearest 256-colour approximation — which
// collapses several of the warm tones onto the same grey. Setting the profile
// explicitly keeps the sidebar looking the same inside and outside tmux.
func EnableTrueColor() {
	if !truecolorAvailable() {
		return
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
}

func truecolorAvailable() bool {
	if os.Getenv("AGENTDECK_TRUECOLOR") == "1" {
		return true
	}
	if os.Getenv("AGENTDECK_TRUECOLOR") == "0" {
		return false
	}
	colorterm := strings.ToLower(os.Getenv("COLORTERM"))
	if colorterm == "truecolor" || colorterm == "24bit" {
		return true
	}
	// Inside tmux the pane's own TERM is the only remaining hint.
	term := os.Getenv("TERM")
	return strings.Contains(term, "256color") && os.Getenv("TMUX") != ""
}
