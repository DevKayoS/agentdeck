# agentdeck

A keyboard-driven sidebar for the coding agents running in your tmux session —
Claude Code and Codex. Every agent shows a coloured marker, so a glance tells
you which one finished, which one is waiting on you, and which one is still
working.

```
┌─ TERMINAIS ──┬──────────────────────────────────┐
│ ● IS-2943    │ ⏺ Claude Code                    │
│   terminou   │                                  │
│ ⠹ IS-2944    │ > analisando o handler...        │
│   Bash · 4s  │                                  │
│ ● api        │                                  │
│   esperando  │                                  │
│ ○ torre      │                                  │
│              │                                  │
│ j/k mover ⏎  │                                  │
└──────────────┴──────────────────────────────────┘
```

Each agent is named after its conversation title, falling back to the first
thing you asked it for, and then to the folder it runs in. Rows from an agent
other than Claude Code say which agent they belong to, so a Codex row reads
`codex · Bash · 4s`. The agent sharing a tmux window with the sidebar is tagged
`aqui`, and the deck opens with the cursor already on it.

Windows running no agent are listed too, in tmux window order, with the window
number you would type to reach them — the deck lists everywhere you can land,
not only the agents. A window is named after whatever it is running, so a
window with `torre` in it says `torre`. When that program runs inside a git
repository the row leads with the branch, so an nvim on `IS-2942` reads
`IS-2942 - nvim` and two checkouts side by side stay apart. Set
`AGENTDECK_TERMINALS=0` to list agents alone.

At the bottom of the deck sits your Claude Code quota: one line per window
(5h session, 7d) with a bar, the share spent and when it renews. `┃` in the bar
is where usage would be if the quota were spent evenly; a bar past it runs out
early. Below the quotas, `hoje` is what Claude Code spent today in tokens
(cache reads included), with what the model wrote and the fresh input under it.

Both come from `agentdeck statusline`, which you set as Claude Code's
`statusLine`. On every message it records the `rate_limits` Claude Code hands
it (`~/.cache/agentdeck/claude-usage.json`) and, at most every 30s, sums
today's transcripts under `~/.claude/projects` (`~/.cache/agentdeck/tokens-hoje.json`),
so the deck never calls the API. Without those files the block is not there.
`rate_limits` only exists on Pro/Max subscriptions, after the first response.

```json
"statusLine": { "type": "command", "command": "agentdeck statusline" }
```

Rows are grouped by tmux window, each group headed by the window number and
name as the status bar shows them (`1 · torre`), so four agents split across
one window read as one workspace. A window still named after its shell is
headed by its folder instead, the session leads when more than one is running,
and the window the deck sits in has its heading lit.

`▌` is where you are and `›` is what the keys will act on: scrolling the cursor
never claims you moved.

Moving the cursor previews whatever it lands on, beside the list — the pane's
real screen, captured from tmux with its own colours intact, so you read a
window without leaving the one you are in. A 30 column sidebar has no room for that, so it zooms over the
window while you look around and hands it straight back on `Enter`, which is
what actually takes you there, on `q`, or the moment you move to another pane. `AGENTDECK_ZOOM=0` keeps the sidebar
in its lane, preview and all.

| Marker | Meaning |
| --- | --- |
| `●` green | the agent finished its turn |
| `●` yellow | the agent is waiting for you |
| `⠹` spinner (blue) | the agent is working |
| `○` grey | registered, idle |
| `▫` faint | a tmux window with no agent — your own terminals |

A desktop notification fires on the same two events that matter — finished and
waiting — on WSL (Windows toast), macOS, and Linux.

## How it works

Agent hooks write one small JSON record per session into a state directory. The
sidebar polls that directory; nothing talks to an agent directly, so a broken
deck can never break a session.

```
agent hook  ->  ~/.local/share/agentdeck/agents/<session>.json  ->  sidebar
                                                                ->  tmux status bar
```

Each record carries the session's `$TMUX_PANE`, which is what lets the sidebar
jump focus to the right pane — and, by comparing tmux windows, mark the agent
you are currently sitting in. The record also carries the conversation title,
read from the session transcript the hook is handed.

The same hook script serves every agent: it takes the event as its first
argument and the agent as its second, and the record says which agent wrote it.
Claude Code and Codex speak the same hook protocol, so supporting a second
agent is a second wiring of one script, not a second code path. Where they
differ, the hook translates: Claude Code asks for you through `Notification`,
Codex through `PermissionRequest`, and both land on the same waiting marker.

## Install

Requires Go 1.24+, Node 18+, and tmux 3.2+.

```sh
git clone https://github.com/DevKayoS/agentdeck.git
cd agentdeck
./install.sh
```

That builds `agentdeck`, installs `agentdeck`, `agentdeck-window`,
`agentdeck-sidebar` and `agentdeck-hatch` into `~/.local/bin`, and copies the tmux config and hook into `~/.config/agentdeck`.

Then wire up the two ends.

**tmux** — in `~/.tmux.conf`:

```tmux
source-file ~/.config/agentdeck/agentdeck.tmux.conf
```

**Claude Code** — in `~/.claude/settings.json`, add one hook per event
(`SessionStart`, `UserPromptSubmit`, `PreToolUse`, `Notification`, `Stop`,
`SessionEnd`), each running:

```
node "$HOME/.config/agentdeck/agentdeck-hook.js" <EventName>
```

`hooks/settings-snippet.json` has the block ready to merge — replace
`AGENTDECK_HOOK_PATH` with the installed path.

**Codex** (optional) — in `~/.codex/hooks.json`, one hook per event
(`SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`,
`PermissionRequest`, `Stop`, `SessionEnd`), each running:

```
node "$HOME/.config/agentdeck/agentdeck-hook.js" <EventName> codex
```

`hooks/codex-hooks.json` is that whole file, ready to copy — again replacing
`AGENTDECK_HOOK_PATH`. Codex reviews hooks before it will run them: the first
session after you write the file asks, and you have to pick **Trust all and
continue**. Until you do, Codex loads the file and runs nothing. It asks again
whenever the file changes.

Codex fires no `Stop` when you interrupt a turn, so an interrupted agent keeps
its last marker until you prompt it again.

## Keys

Inside the sidebar:

| Key | Action |
| --- | --- |
| `j` / `k` | move |
| `?` | list the tmux shortcuts below, in place of the agents |
| `Enter` | focus that agent's pane |
| `x` | kill that pane, and its window when only the deck would be left |
| `c` | empty the queue of the agent under the cursor (asks first) |
| `n` | run `$AGENTDECK_NEW_CMD` |
| `r` | refresh now |
| `q` | quit |

In tmux, with no prefix:

| Key | Action |
| --- | --- |
| `Alt+j` / `Alt+k` | previous / next agent |
| `Alt+1` … `Alt+9` | jump to agent N |
| `Alt+a` | floating agent picker |
| `Alt+n` | new plain terminal window in this directory (no sidebar) |
| `Alt+b` | add a sidebar to the current window |
| `Alt+s` | hide or bring back the sidebar in every window at once |
| `Alt+h` / `Alt+l` | sidebar / agent |
| `Alt+o` | toggle back to the last pane |
| `Alt+c` | the orchestrator: one Claude Code for the whole server that opens agents for you — again to close |
| `Alt+C` | Claude Code in a popup for this directory — again to close |
| `Alt+q` | queue a prompt for the agent in this window |
| `Alt+e` | one shell in a popup for the whole server, the same from any window — again to close |
| `Alt+E` | scratch shell in a popup for this directory — again to close |
| `Alt+v` / `Alt+g` | split side by side / stacked, in this directory |
| `Alt+x` | close the current pane (asks first) |
| drag + `Ctrl+c` | copy the mouse selection to the system clipboard (also inside the popups) |

The window manager sees `Alt` before the terminal does, so any of these it
binds never reach tmux. Free them there first: in GlazeWM that means dropping
`alt+j/k/l/o` and `alt+1..9` from `keybindings`, and on i3, sway or Hyprland
moving their `$mod` off `Alt` (or unbinding the same keys).

### Queue

`Alt+q` opens a small popup to line a prompt up for the agent in the window
you are in (from the sidebar, the agent beside it). `Enter` queues it,
`Ctrl+j` breaks the line, `Esc` gives up. Nothing new is started: the same
agent gets the prompts one at a time, each pasted into its input and sent as
soon as it finishes the turn before — so ten things to do cost one agent, not
ten. An agent already sitting idle gets it right away.

The deck lists what is waiting under `fila`, above the usage block, with the
agent each prompt is for, and the agent's own row counts its queue (`+2 ·`).
`c` on that row empties it.

The `Stop` hook is what hands out the next prompt (`agentdeck queue kick`),
and every open deck checks too, in case a hook never ran; a lock per pane
keeps any prompt from going out twice. Items live one file each in
`~/.local/share/agentdeck/queue/` and follow the tmux pane, so they survive a
`/clear`. `AGENTDECK_QUEUE=0` in the hook's environment turns the hand-out off.

### Orchestrator

`Alt+c` opens the orchestrator: a single Claude Code in a popup, the same
conversation from any window (session `hatch-orquestrador`, in
`$AGENTDECK_ORQ_DIR`, default `$HOME`). Hand it a request the way it reached
you; it reads `agentdeck list` to see what is already running, decides whether
the work can start now, and opens an agent for it with `agentdeck-spawn`, in a
split next to the agents of the window you called it from (a window of its own
from the third agent on). When another agent is already writing to the same
repository it either tells the new one to use a worktree or queues it with
`agentdeck-spawn -a <pane>`, which waits in the tmux server until that agent
ends its turn.

Its instructions are `orq/orquestrador.md`, installed to
`~/.config/agentdeck/orquestrador.md` and passed with
`--append-system-prompt-file`; edit the installed copy to change its behaviour,
then close it (`/exit`) and press `Alt+c` again. Every launch and queue is
logged in `$AGENTDECK_DIR/orq/ledger.jsonl`, task text in `orq/tasks/`.

```sh
agentdeck-spawn -d ~/repo -n "IS-123 fix" -- "the task"   # prints the new pane
agentdeck-spawn -d ~/repo -n "next" -a %3 -f brief.md      # starts after %3 finishes
```

### Popups

`Alt+Shift+c` floats a Claude Code over the window you are in, the way
[tmux-claude-hatch](https://github.com/craftzdog/tmux-claude-hatch) does: open
it, hand it the work, close it and go back to the code. There is one per
directory, kept in a tmux session named `hatch-<folder>-<hash>`, so closing the
popup only detaches — the agent keeps working, its row stays on the deck with
the usual marker, and `Alt+c` from the same directory brings it back. `Enter`
on that row, from the sidebar or the `Alt+a` picker, reopens the popup instead
of switching to the session.

`Alt+Shift+e` does the same with a plain shell (`scratch-<folder>-<hash>`), for the
build or test you want to watch while reading code. Popup sessions are never
listed as terminals and never get a sidebar of their own.

Every new window gets a deck: the installed tmux config sets an
`after-new-window` hook that calls `agentdeck-sidebar ensure`, which is a no-op
when the window already has one. `Alt+s` toggles it off and back on for the
whole server, not just the window you are in: hidden, it leaves every window and
new windows open without one; shown, it comes back in every window, `Alt+n`
ones included. The choice lives in the tmux option `@agentdeck-sidebar-hidden`.

Resize a sidebar — drag its border, or `resize-pane` from the keyboard — and
that width becomes the width of every sidebar: new windows open with it, and
existing ones are fitted to it as you switch to them. It lives in the tmux
option `@agentdeck-sidebar-width`, so it lasts until the server stops.

A deck keeps running the binary it started with, so after upgrading run
`agentdeck-sidebar reload` to restart every sidebar in the server. Windows
opened before the upgrade otherwise keep the old behaviour.

## Commands

```sh
agentdeck               # the sidebar
agentdeck tmux-status   # one line for the tmux status bar
agentdeck list          # current state as JSON
agentdeck queue list    # queued prompts as JSON
agentdeck queue add <pane> <text>   # queue without the popup
agentdeck queue clear <pane>
```

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `AGENTDECK_DIR` | XDG data dir | where records live |
| `AGENTDECK_NEW_CMD` | `tmux new-window -c "$PWD"` | command bound to `n`, set by the tmux config |
| `AGENTDECK_AGENT_CMD` | `claude` | what `agentdeck-window`, `agentdeck-spawn` and the popups launch |
| `AGENTDECK_ORQ_DIR` | `$HOME` | where the orchestrator runs |
| `AGENTDECK_TERM_DIR` | `$HOME` | where the global terminal (`Alt+e`) starts |
| `AGENTDECK_ORQ_PROMPT` | `~/.config/agentdeck/orquestrador.md` | orchestrator instructions |
| `AGENTDECK_SPAWN_SPLITS` | `3` | agents per window before `agentdeck-spawn` opens a new window |
| `AGENTDECK_POPUP_WIDTH` | `85%` | width of the `Alt+c` / `Alt+e` popups (`setenv -g` in tmux) |
| `AGENTDECK_POPUP_BORDER` | `#d97757` | border colour of the popups (`setenv -g` in tmux) |
| `AGENTDECK_POPUP_HEIGHT` | `85%` | height of the `Alt+c` / `Alt+e` popups (`setenv -g` in tmux) |
| `AGENTDECK_SIDEBAR_WIDTH` | `30` | sidebar columns until you resize one |
| `AGENTDECK_NOTIFY` | `1` | set to `0` to silence notifications |
| `AGENTDECK_TERMINALS` | `1` | set to `0` to hide windows with no agent |
| `AGENTDECK_ZOOM` | `1` | set to `0` to stop the deck zooming to preview |
| `AGENTDECK_POPUP` | — | `1` makes the deck exit after focusing |
| `AGENTDECK_THEME` | `claude` | `claude`, `kanagawa`, `oxocarbon` |
| `AGENTDECK_USAGE_FILE` | `~/.cache/agentdeck/claude-usage.json` | quota snapshot shown at the bottom |
| `AGENTDECK_TOKENS_FILE` | `~/.cache/agentdeck/tokens-hoje.json` | today's token count shown under the quotas |
| `AGENTDECK_QUEUE_DIR` | next to the records | where queued prompts live |
| `AGENTDECK_TRUECOLOR` | auto | `1` forces 24-bit colour, `0` disables it |

## Themes

| Theme | Looks like |
| --- | --- |
| `claude` (default) | the Claude desktop app — warm off-white on a coral accent |
| `kanagawa` | kanagawa-dragon, to match a LazyVim setup running it |
| `oxocarbon` | the brighter IBM-derived palette |

```sh
export AGENTDECK_THEME=kanagawa
```

The bundled tmux config themes the status bar to match, replacing the default
green bar. Override anything you like after the `source-file` line.

tmux does not forward `COLORTERM`, which would silently degrade the palette to
256 colours; the config sets it and the binary detects it.

## Cost

Measured with four sidebars open and no agent working: **6 MB RSS and ~1% of one
core each**. The deck polls every 350 ms while an agent is working and backs off
to 1.5 s once everything is settled; the spinner ticker stops entirely when no
agent is running.

## Tests

```sh
go test ./...                          # sidebar and state
node --test hooks/agentdeck-hook.test.js  # hook
```

## License

MIT
