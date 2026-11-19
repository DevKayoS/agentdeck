// Package queue holds work lined up for an agent: prompts written ahead of
// time and handed to the agent one at a time, each only once it has finished
// the one before. That keeps a single agent busy without a dozen running side
// by side.
//
// Every item is its own file, named so that a directory listing is already in
// arrival order. Handing one to an agent happens under a per-pane lock, so the
// hook and every open deck can all try at once and only one prompt goes out.
package queue

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/DevKayoS/agentdeck/internal/state"
)

// Item is one prompt waiting for an agent.
type Item struct {
	ID string `json:"id"`
	// Pane is the tmux pane of the agent the item is for. Panes outlive
	// sessions (a /clear starts a new one in the same pane), so the queue
	// follows the pane rather than the session.
	Pane string `json:"pane"`
	// Label is the agent's name when the item was queued, for display.
	Label     string `json:"label,omitempty"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"created_at"`
}

// Settle is how long an agent has to sit finished before the next prompt goes
// in: long enough for its input box to come back after the Stop hook.
var Settle = 1500 * time.Millisecond

// Dir is where queued items live. AGENTDECK_QUEUE_DIR overrides it; otherwise
// it sits next to the agent records.
func Dir() string {
	if custom := strings.TrimSpace(os.Getenv("AGENTDECK_QUEUE_DIR")); custom != "" {
		return custom
	}
	return filepath.Join(filepath.Dir(state.Dir()), "queue")
}

// Add puts a prompt at the back of the pane's queue.
func Add(pane, label, text string) (Item, error) {
	pane, text = strings.TrimSpace(pane), strings.TrimSpace(text)
	if pane == "" {
		return Item{}, errors.New("sem pane pra fila")
	}
	if text == "" {
		return Item{}, errors.New("item vazio")
	}
	now := time.Now()
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	item := Item{
		ID:        fmt.Sprintf("%019d-%s", now.UnixNano(), hex.EncodeToString(suffix)),
		Pane:      pane,
		Label:     label,
		Text:      text,
		CreatedAt: now.Unix(),
	}
	raw, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return Item{}, err
	}
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Item{}, err
	}
	path := filepath.Join(dir, item.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return Item{}, err
	}
	return item, os.Rename(tmp, path)
}

// List is every queued item, oldest first. Unreadable files are skipped.
func List() []Item {
	dir := Dir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var item Item
		if json.Unmarshal(raw, &item) != nil || item.ID == "" || item.Pane == "" {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

// ForPane is the pane's queue, oldest first.
func ForPane(pane string) []Item {
	var kept []Item
	for _, item := range List() {
		if item.Pane == pane {
			kept = append(kept, item)
		}
	}
	return kept
}

// Remove drops one item. An item already gone is a success.
func Remove(id string) error {
	if id == "" || id != filepath.Base(id) {
		return errors.New("id invalido: " + id)
	}
	err := os.Remove(filepath.Join(Dir(), id+".json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Clear drops the pane's whole queue and says how many items went.
func Clear(pane string) int {
	n := 0
	for _, item := range ForPane(pane) {
		if Remove(item.ID) == nil {
			n++
		}
	}
	return n
}

// Ready reports whether an agent can take the next prompt: it finished (or
// never started) a turn, has sat that way for a moment, and has reported
// something since the last prompt the queue gave it — otherwise that prompt
// is still on its way in and a second one would pile on top.
func Ready(agent state.Agent, lastSent int64, now time.Time) bool {
	if agent.Status != state.StatusDone && agent.Status != state.StatusIdle {
		return false
	}
	if now.Sub(time.Unix(agent.UpdatedAt, 0)) < Settle {
		return false
	}
	return agent.UpdatedAt > lastSent
}

// Sender types a prompt into a pane. It is a variable so tests can stand in
// for tmux.
var Sender = sendToPane

// Kick hands the pane's next item to its agent when the agent is ready for
// it, and reports whether it did. Safe to call from anywhere at any time.
func Kick(pane string) (bool, error) {
	pane = strings.TrimSpace(pane)
	if pane == "" || len(ForPane(pane)) == 0 {
		return false, nil
	}
	unlock, err := lock(pane)
	if err != nil {
		return false, err
	}
	defer unlock()

	// Read again under the lock: another kicker may have just sent it.
	items := ForPane(pane)
	if len(items) == 0 {
		return false, nil
	}
	agent, ok := AgentIn(pane)
	if !ok || !Ready(agent, lastSent(pane), time.Now()) {
		return false, nil
	}
	item := items[0]
	if err := Sender(pane, item.Text); err != nil {
		return false, err
	}
	markSent(pane, time.Now())
	return true, Remove(item.ID)
}

// KickAll gives every pane with a queue the chance to take its next item.
func KickAll() {
	seen := map[string]bool{}
	for _, item := range List() {
		if seen[item.Pane] {
			continue
		}
		seen[item.Pane] = true
		_, _ = Kick(item.Pane)
	}
}

// AgentIn finds the agent record for a pane.
func AgentIn(pane string) (state.Agent, bool) {
	agents, _ := state.Load()
	var found state.Agent
	ok := false
	for _, agent := range agents {
		// A /clear leaves the old record behind for a moment: the newest one
		// in the pane is the agent actually there.
		if agent.Tmux.Pane == pane && (!ok || agent.UpdatedAt > found.UpdatedAt) {
			found, ok = agent, true
		}
	}
	return found, ok
}

// paneKey turns a tmux pane id (%12) into something safe for a file name.
func paneKey(pane string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, pane)
}

func metaDir() string { return filepath.Join(Dir(), ".meta") }

func lastSent(pane string) int64 {
	raw, err := os.ReadFile(filepath.Join(metaDir(), paneKey(pane)+".sent"))
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return n
}

func markSent(pane string, at time.Time) {
	_ = os.MkdirAll(metaDir(), 0o755)
	_ = os.WriteFile(filepath.Join(metaDir(), paneKey(pane)+".sent"), []byte(strconv.FormatInt(at.Unix(), 10)), 0o644)
}

// lock takes the pane's lock, blocking until the holder lets go. The kernel
// drops it if the holder dies, so a crash never wedges the queue.
func lock(pane string) (func(), error) {
	if err := os.MkdirAll(metaDir(), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(metaDir(), paneKey(pane)+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// sendToPane pastes the prompt into the pane as one bracketed paste, so a
// multi-line prompt arrives whole instead of submitting at its first newline,
// then presses Enter.
func sendToPane(pane, text string) error {
	buffer := "agentdeck-queue-" + paneKey(pane)
	load := exec.Command("tmux", "load-buffer", "-b", buffer, "-")
	load.Stdin = strings.NewReader(text)
	if err := load.Run(); err != nil {
		return fmt.Errorf("load-buffer: %w", err)
	}
	if err := exec.Command("tmux", "paste-buffer", "-p", "-d", "-b", buffer, "-t", pane).Run(); err != nil {
		return fmt.Errorf("paste-buffer: %w", err)
	}
	// The agent's input box needs a beat to take the paste in before Enter.
	time.Sleep(400 * time.Millisecond)
	return exec.Command("tmux", "send-keys", "-t", pane, "Enter").Run()
}
