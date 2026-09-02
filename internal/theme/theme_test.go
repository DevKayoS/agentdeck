package theme

import "testing"

func TestLoadDefaultsToClaude(t *testing.T) {
	t.Setenv("AGENTDECK_THEME", "")
	if got := Load().Name; got != "claude" {
		t.Errorf("default theme = %q, want claude", got)
	}
}

func TestLoadIsCaseInsensitiveAndAliased(t *testing.T) {
	t.Setenv("AGENTDECK_THEME", "  DRAGON ")
	if got := Load().Name; got != "kanagawa" {
		t.Errorf("dragon alias = %q, want kanagawa", got)
	}
}

func TestLoadFallsBackOnUnknownName(t *testing.T) {
	t.Setenv("AGENTDECK_THEME", "nao-existe")
	if got := Load().Name; got != "claude" {
		t.Errorf("unknown theme = %q, want claude", got)
	}
}

func TestEveryNamedPaletteResolves(t *testing.T) {
	for _, name := range Names() {
		t.Setenv("AGENTDECK_THEME", name)
		if Load().Accent == "" {
			t.Errorf("palette %q has no accent colour", name)
		}
	}
}
