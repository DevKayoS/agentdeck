// Package sshhost answers what host a tmux pane is logged into, so a window
// running ssh can be listed as "prod-services" rather than as "ssh".
package sshhost

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// maxDepth bounds the walk down the process tree. An ssh sits a step or two
// under the pane's shell; anything deeper is a different program's business.
const maxDepth = 4

// valueFlags are the ssh short options that consume the token after them (or
// the rest of their own token). Everything else is a plain switch, so the
// first argument that is not one of these is the destination.
const valueFlags = "BbcDEeFIiJLlmOopQRSWw"

// For returns the host the pane's ssh is connected to, or "" when the pane is
// not running ssh at all. It reads /proc, so it yields nothing on systems
// without one rather than failing.
func For(pid int) string {
	if pid <= 0 {
		return ""
	}
	return search(pid, 0)
}

// search walks the process tree under pid looking for an ssh. tmux reports the
// pane's command the same way, so by the time a pane says "ssh" there is one
// down here to find.
func search(pid, depth int) string {
	if depth > maxDepth {
		return ""
	}
	if host := fromArgs(args(pid)); host != "" {
		return host
	}
	for _, child := range children(pid) {
		if host := search(child, depth+1); host != "" {
			return host
		}
	}
	return ""
}

// fromArgs pulls the destination out of an ssh command line. It returns "" for
// any other program, and for an ssh that never names a host.
func fromArgs(argv []string) string {
	if len(argv) == 0 || filepath.Base(argv[0]) != "ssh" {
		return ""
	}
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			if i+1 < len(argv) {
				return host(argv[i+1])
			}
			return ""
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return host(arg)
		}
		// A short flag that takes a value swallows either the rest of its own
		// token ("-p2222") or the next one ("-p 2222").
		if rest, takes := valueTail(arg); takes && rest == "" {
			i++
		}
	}
	return ""
}

// valueTail reports whether a bundled flag group ends in an option that needs
// a value, and returns whatever of that value is already attached.
func valueTail(arg string) (string, bool) {
	for i, flag := range arg[1:] {
		if !strings.ContainsRune(valueFlags, flag) {
			continue
		}
		return arg[1+i+len(string(flag)):], true
	}
	return "", false
}

// host trims a destination down to the name worth showing: no user, no scheme,
// no port, and no brackets around an IPv6 literal.
func host(dest string) string {
	dest = strings.TrimPrefix(dest, "ssh://")
	if at := strings.LastIndex(dest, "@"); at >= 0 {
		dest = dest[at+1:]
	}
	if strings.HasPrefix(dest, "[") {
		if end := strings.Index(dest, "]"); end > 0 {
			return dest[1:end]
		}
	}
	// A colon here is a port. An unbracketed IPv6 literal has several, and
	// cutting it would be wrong, so leave those whole.
	if colon := strings.Index(dest, ":"); colon >= 0 && strings.Count(dest, ":") == 1 {
		dest = dest[:colon]
	}
	return dest
}

// args reads a process command line. A process that exits mid-read simply has
// no arguments as far as the deck is concerned.
func args(pid int) []string {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	return strings.FieldsFunc(string(raw), func(r rune) bool { return r == 0 })
}

// children lists the direct children of a process.
func children(pid int) []int {
	dir := filepath.Join("/proc", strconv.Itoa(pid), "task")
	tasks, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var kids []int
	for _, task := range tasks {
		raw, err := os.ReadFile(filepath.Join(dir, task.Name(), "children"))
		if err != nil {
			continue
		}
		for _, field := range strings.Fields(string(raw)) {
			if kid, err := strconv.Atoi(field); err == nil {
				kids = append(kids, kid)
			}
		}
	}
	return kids
}
