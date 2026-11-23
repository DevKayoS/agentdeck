package ui

import "strings"

// shortcuts are the tmux bindings the installed config sets up. They live in
// tmux, not in the deck, but the deck is where you look when you forget one.
var shortcuts = [][2]string{
	{"Alt+c", "orquestrador"},
	{"Alt+C", "claude flutuante (pasta)"},
	{"Alt+q", "enfileirar pro agente"},
	{"Alt+e", "terminal global"},
	{"Alt+E", "terminal flutuante (pasta)"},
	{"Alt+v", "split ao lado"},
	{"Alt+g", "split embaixo"},
	{"Alt+x", "fechar pane"},
	{"Alt+a", "picker"},
	{"Alt+n", "nova janela (terminal)"},
	{"Alt+j/k", "próxima/anterior"},
	{"Alt+1-9", "ir pra janela"},
	{"Alt+h/l", "sidebar/agente"},
	{"Alt+o", "último pane"},
	{"Alt+s", "sidebar em todas as janelas"},
}

// keySheet lists the shortcuts in place of the agents, one per line, with the
// key picked out the same way the footer hints are.
func (m Model) keySheet(width int) string {
	keyWidth := 0
	for _, pair := range shortcuts {
		keyWidth = max(keyWidth, len(pair[0]))
	}
	lines := make([]string, 0, len(shortcuts))
	for _, pair := range shortcuts {
		key := pair[0] + strings.Repeat(" ", keyWidth-len(pair[0]))
		desc := truncate(pair[1], max(width-keyWidth-1, 1))
		lines = append(lines, m.styles.key.Render(key)+" "+m.styles.help.Render(desc))
	}
	return strings.Join(lines, "\n")
}
