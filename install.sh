#!/usr/bin/env bash
# agentdeck installer: builds the binary, installs the helper scripts, and
# prints the two snippets you still have to paste (tmux and Claude Code).
set -euo pipefail

repo_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
bin_dir=${AGENTDECK_BIN_DIR:-$HOME/.local/bin}
conf_dir=${AGENTDECK_CONF_DIR:-$HOME/.config/agentdeck}

command -v go >/dev/null 2>&1 || { echo "precisa do Go instalado" >&2; exit 1; }

echo "==> compilando"
(cd "$repo_dir" && go build -o "$repo_dir/agentdeck" .)

echo "==> instalando em $bin_dir"
mkdir -p "$bin_dir" "$conf_dir"
install -m 0755 "$repo_dir/agentdeck" "$bin_dir/agentdeck"
install -m 0755 "$repo_dir/scripts/agentdeck-window" "$bin_dir/agentdeck-window"
install -m 0755 "$repo_dir/scripts/agentdeck-sidebar" "$bin_dir/agentdeck-sidebar"
install -m 0644 "$repo_dir/tmux/agentdeck.tmux.conf" "$conf_dir/agentdeck.tmux.conf"
install -m 0755 "$repo_dir/hooks/agentdeck-hook.js" "$conf_dir/agentdeck-hook.js"

case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *) echo "!! $bin_dir nao esta no PATH — adicione antes de usar" ;;
esac

hook="$conf_dir/agentdeck-hook.js"

cat <<TXT

==> falta ligar em dois lugares

1) ~/.tmux.conf
   source-file $conf_dir/agentdeck.tmux.conf

2) ~/.claude/settings.json — um hook por evento:
   SessionStart, UserPromptSubmit, PreToolUse, Notification, Stop, SessionEnd
   comando: node "$hook" <NomeDoEvento>

   Para gerar o JSON pronto:
   $bin_dir/agentdeck --help
   ou copie hooks/settings-snippet.json deste repositorio.

TXT
