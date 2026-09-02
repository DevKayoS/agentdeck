# agentdeck

A keyboard-driven sidebar for the Claude Code agents running in your tmux
session. Every agent shows a coloured marker, so a glance tells you which one
finished, which one is waiting on you, and which one is still working.

```
┌─ AGENTES ────┬──────────────────────────────────┐
│ ● IS-2943    │ ⏺ Claude Code                    │
│   terminou   │                                  │
│ ⠹ IS-2944    │ > analisando o handler...        │
│   Bash · 4s  │                                  │
│ ● lampzap    │                                  │
│   esperando  │                                  │
│ ○ torre      │                                  │
│              │                                  │
│ j/k mover ⏎  │                                  │
└──────────────┴──────────────────────────────────┘
```

| Marker | Meaning |
| --- | --- |
| `●` green | the agent finished its turn |
| `●` yellow | the agent is waiting for you |
| `⠹` spinner (blue) | the agent is working |
| `○` grey | registered, idle |

A desktop notification fires on the same two events that matter — finished and
waiting — on WSL (Windows toast), macOS, and Linux.

## How it works

Claude Code hooks write one small JSON record per session into a state
directory. The sidebar polls that directory; nothing talks to Claude Code
directly, so a broken deck can never break a session.

```
Claude Code hook  ->  ~/.local/share/agentdeck/agents/<session>.json  ->  sidebar
                                                                      ->  tmux status bar
```

Each record carries the session's `$TMUX_PANE`, which is what lets the sidebar
jump focus to the right pane.

## Install

Requires Go 1.24+, Node 18+, and tmux 3.2+.

```sh
git clone https://github.com/DevKayoS/agentdeck.git
cd agentdeck
./install.sh
```

That builds `agentdeck`, installs `agentdeck` and `agentdeck-window` into
`~/.local/bin`, and copies the tmux config and hook into `~/.config/agentdeck`.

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

## Keys

Inside the sidebar:

| Key | Action |
| --- | --- |
| `j` / `k` | move |
| `Enter` | focus that agent's pane |
| `x` | kill the agent's pane (asks first) |
| `n` | run `$AGENTDECK_NEW_CMD` |
| `r` | refresh now |
| `q` | quit |

In tmux, with no prefix:

| Key | Action |
| --- | --- |
| `Alt+j` / `Alt+k` | previous / next agent |
| `Alt+1` … `Alt+9` | jump to agent N |
| `Alt+a` | floating agent picker |
| `Alt+n` | new agent window (`[sidebar｜claude]`) |
| `Alt+b` | add a sidebar to the current window |
| `Alt+h` / `Alt+l` | move between sidebar and agent |

## Commands

```sh
agentdeck               # the sidebar
agentdeck tmux-status   # one line for the tmux status bar
agentdeck list          # current state as JSON
```

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `AGENTDECK_DIR` | XDG data dir | where records live |
| `AGENTDECK_NEW_CMD` | — | command bound to `n` |
| `AGENTDECK_AGENT_CMD` | `claude` | what `agentdeck-window` launches |
| `AGENTDECK_SIDEBAR_WIDTH` | `30` | sidebar columns |
| `AGENTDECK_NOTIFY` | `1` | set to `0` to silence notifications |
| `AGENTDECK_POPUP` | — | `1` makes the deck exit after focusing |

## Tests

```sh
go test ./...       # sidebar and state
node --test         # hook
```

## License

MIT
