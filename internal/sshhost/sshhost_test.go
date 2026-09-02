package sshhost

import (
	"os"
	"testing"
)

func TestFromArgsPicksTheDestination(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"bare host", []string{"ssh", "prod-services"}, "prod-services"},
		{"user stripped", []string{"ssh", "kayo@prod-services"}, "prod-services"},
		{"flag with a separate value", []string{"ssh", "-p", "2222", "prod-services"}, "prod-services"},
		{"flag with an attached value", []string{"ssh", "-p2222", "prod-services"}, "prod-services"},
		{"identity file", []string{"ssh", "-i", "/home/kayo/.ssh/id_ed25519", "prod-services"}, "prod-services"},
		{"option pair", []string{"ssh", "-o", "StrictHostKeyChecking=no", "prod-services"}, "prod-services"},
		{"bundled valueless flags", []string{"ssh", "-tt", "prod-services"}, "prod-services"},
		{"bundled flags ending in one with a value", []string{"ssh", "-vp", "2222", "prod-services"}, "prod-services"},
		{"remote command ignored", []string{"ssh", "prod-services", "tail", "-f", "/var/log/app.log"}, "prod-services"},
		{"url form", []string{"ssh", "ssh://kayo@prod-services:2222"}, "prod-services"},
		{"ipv6 literal", []string{"ssh", "kayo@[fe80::1]"}, "fe80::1"},
		{"jump host is not the destination", []string{"ssh", "-J", "bastion", "prod-services"}, "prod-services"},
		{"no destination at all", []string{"ssh", "-V"}, ""},
		{"not ssh", []string{"fish"}, ""},
		{"empty", nil, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := fromArgs(c.args); got != c.want {
				t.Errorf("fromArgs(%q) = %q, want %q", c.args, got, c.want)
			}
		})
	}
}

func TestFromArgsAcceptsAnSSHUnderAPath(t *testing.T) {
	if got := fromArgs([]string{"/usr/bin/ssh", "prod-services"}); got != "prod-services" {
		t.Errorf("got %q, want prod-services", got)
	}
}

func TestForReadsTheRunningProcess(t *testing.T) {
	if _, err := os.Stat("/proc/self/cmdline"); err != nil {
		t.Skip("no /proc on this machine")
	}
	// The test binary is not ssh, so its own tree must yield no host rather
	// than a guess.
	if got := For(os.Getpid()); got != "" {
		t.Errorf("want no host for a non-ssh process, got %q", got)
	}
}

func TestForIsSafeOnAPidThatIsGone(t *testing.T) {
	if got := For(0); got != "" {
		t.Errorf("want no host for pid 0, got %q", got)
	}
	if got := For(-1); got != "" {
		t.Errorf("want no host for a negative pid, got %q", got)
	}
}
