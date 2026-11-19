#!/usr/bin/env node
/**
 * agentdeck hook — records the state of a coding agent session so the sidebar
 * and the tmux status bar can show it, and raises a desktop notification when
 * an agent finishes or needs the user.
 *
 * Wire it into ~/.claude/settings.json with the event name as the argument:
 *   node .../agentdeck-hook.js SessionStart
 *
 * Codex speaks the same hook protocol, so its ~/.codex/hooks.json runs the
 * same script and names the agent in a second argument:
 *   node .../agentdeck-hook.js SessionStart codex
 *
 * The hook never fails the tool call it is attached to: every path exits 0.
 */
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync, spawn } = require('child_process');

/**
 * Both agents fire the same lifecycle. Events are matched on their letters
 * alone, so a name that arrives dashed or lowercased still lands on its status.
 */
const STATUS_BY_EVENT = {
  sessionstart: 'idle',
  userpromptsubmit: 'running',
  pretooluse: 'running',
  posttooluse: 'running',
  notification: 'waiting',
  // Codex has no Notification event: it asks for the user through a
  // permission request, which is the same "your turn" moment.
  permissionrequest: 'waiting',
  stop: 'done',
};

/** The agents the deck knows, and how a notification names them. */
const AGENTS = {
  claude: 'Claude Code',
  codex: 'Codex',
};

const DEFAULT_AGENT = 'claude';

/** Reduces an event name to its letters, so casing and dashes stop mattering. */
function eventKey(event) {
  return String(event).toLowerCase().replace(/[^a-z]/g, '');
}

function stateDir() {
  if (process.env.AGENTDECK_DIR) return process.env.AGENTDECK_DIR;
  const xdg = process.env.XDG_DATA_HOME;
  const base = xdg ? xdg : path.join(os.homedir(), '.local', 'share');
  return path.join(base, 'agentdeck', 'agents');
}

function readStdin() {
  try {
    return JSON.parse(fs.readFileSync(0, 'utf8') || '{}');
  } catch {
    return {};
  }
}

function readRecord(file) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
}

/** Branch name for a directory, or empty when it is not a git worktree. */
function gitBranch(dir) {
  try {
    return execFileSync('git', ['-C', dir, 'rev-parse', '--abbrev-ref', 'HEAD'], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      timeout: 1500,
    }).trim();
  } catch {
    return '';
  }
}

/**
 * How much of the tail of a transcript to scan for the conversation title, and
 * how large a transcript may get before a full scan stops being worth it. The
 * title line is appended whenever Claude Code renames the conversation, so the
 * tail wins on any session that has been titled recently.
 */
const TITLE_TAIL_BYTES = 256 * 1024;
const TITLE_FULL_SCAN_MAX = 4 * 1024 * 1024;
const LABEL_MAX = 48;

/** Reads the last `bytes` of a file, or the whole file when it is smaller. */
function readTail(file, bytes) {
  const fd = fs.openSync(file, 'r');
  try {
    const size = fs.fstatSync(fd).size;
    const start = Math.max(0, size - bytes);
    const buffer = Buffer.alloc(size - start);
    fs.readSync(fd, buffer, 0, buffer.length, start);
    return { text: buffer.toString('utf8'), size };
  } finally {
    fs.closeSync(fd);
  }
}

/** The last aiTitle recorded in a chunk of transcript, or empty. */
function lastTitle(text) {
  const matches = text.match(/"aiTitle":\s*"(?:[^"\\]|\\.)*"/g);
  if (!matches) return '';
  try {
    return String(JSON.parse(`{${matches[matches.length - 1]}}`).aiTitle || '').trim();
  } catch {
    return '';
  }
}

/**
 * The conversation title the agent generated for this session, read from its
 * transcript. Scans the tail first and only falls back to the whole file while
 * the transcript is small enough for that to stay cheap. Codex titles nothing,
 * so its records have none and fall back to the opening prompt.
 */
function transcriptTitle(transcriptPath) {
  if (!transcriptPath) return '';
  try {
    const tail = readTail(transcriptPath, TITLE_TAIL_BYTES);
    const found = lastTitle(tail.text);
    if (found) return found;
    if (tail.size <= TITLE_TAIL_BYTES || tail.size > TITLE_FULL_SCAN_MAX) return '';
    return lastTitle(fs.readFileSync(transcriptPath, 'utf8'));
  } catch {
    return '';
  }
}

/**
 * A short human label: the conversation title when the agent generated one,
 * else the first thing the user asked for, else the folder. Codex never titles
 * a conversation, so the prompt is what keeps its rows apart in the deck.
 */
function buildLabel(dir, title, prompt) {
  const name =
    (title || '').trim() || firstLine(prompt) || path.basename(dir || '') || 'agente';
  return name.length > LABEL_MAX ? name.slice(0, LABEL_MAX) : name;
}

/** The first non-empty line of a prompt, collapsed to single spaces. */
function firstLine(prompt) {
  const text = String(prompt || '').trim();
  if (!text) return '';
  return text.split('\n')[0].replace(/\s+/g, ' ').trim();
}

/**
 * Writes the record atomically so the sidebar never reads a half-written file.
 */
function writeRecord(file, record) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(tmp, JSON.stringify(record, null, 2));
  fs.renameSync(tmp, file);
}

function isWSL() {
  if (process.env.WSL_DISTRO_NAME) return true;
  try {
    return /microsoft/i.test(fs.readFileSync('/proc/version', 'utf8'));
  } catch {
    return false;
  }
}

/** Windows toast, driven from WSL through an encoded PowerShell command. */
function notifyWindows(title, body) {
  const aumid = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe';
  const script = `
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType=WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType=WindowsRuntime] | Out-Null
$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$x = $t.GetElementsByTagName("text")
$x.Item(0).AppendChild($t.CreateTextNode(${psLiteral(title)})) | Out-Null
$x.Item(1).AppendChild($t.CreateTextNode(${psLiteral(body)})) | Out-Null
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier(${psLiteral(aumid)}).Show([Windows.UI.Notifications.ToastNotification]::new($t))
`;
  const encoded = Buffer.from(script, 'utf16le').toString('base64');
  detach('powershell.exe', ['-NoProfile', '-NonInteractive', '-EncodedCommand', encoded]);
}

/** Quotes a value as a PowerShell single-quoted string. */
function psLiteral(value) {
  return `'${String(value).replace(/'/g, "''")}'`;
}

function notify(title, body) {
  if (process.env.AGENTDECK_NOTIFY === '0') return;
  if (isWSL()) return notifyWindows(title, body);
  if (process.platform === 'darwin') {
    const script = `display notification ${JSON.stringify(body)} with title ${JSON.stringify(title)}`;
    return detach('osascript', ['-e', script]);
  }
  detach('notify-send', ['-a', 'agentdeck', title, body]);
}

/** Fires a command without blocking or inheriting the hook's lifetime. */
function detach(command, args) {
  try {
    const child = spawn(command, args, { detached: true, stdio: 'ignore' });
    child.unref();
  } catch {
    /* a missing notifier must never break the session */
  }
}

function main() {
  const event = eventKey(process.argv[2] || '');
  const agent = AGENTS[process.argv[3]] ? process.argv[3] : DEFAULT_AGENT;
  const payload = readStdin();
  const sessionID = payload.session_id;
  if (!sessionID) return;

  const file = path.join(stateDir(), `${sessionID}.json`);

  if (event === 'sessionend') {
    try {
      fs.unlinkSync(file);
    } catch {
      /* already gone */
    }
    return;
  }

  const previous = readRecord(file) || {};
  const dir = payload.cwd || previous.dir || process.cwd();
  const dirChanged = dir !== previous.dir;
  const branch = dirChanged || !previous.branch ? gitBranch(dir) : previous.branch;
  // A titled conversation keeps its title; only an untitled one keeps looking,
  // so a long session costs one transcript read instead of one per tool call.
  const kept = dirChanged ? '' : previous.title || '';
  const title = kept || transcriptTitle(payload.transcript_path);
  // The opening prompt is remembered once, as the label for agents that never
  // title their conversations. A title, when one arrives, still wins.
  const prompt = dirChanged ? '' : previous.prompt || '';
  const firstPrompt =
    prompt || (event === 'userpromptsubmit' ? firstLine(payload.prompt).slice(0, LABEL_MAX) : '');
  const now = Math.floor(Date.now() / 1000);

  const record = {
    session_id: sessionID,
    agent,
    label: buildLabel(dir, title, firstPrompt),
    dir,
    branch,
    title,
    prompt: firstPrompt,
    status: STATUS_BY_EVENT[event] || previous.status || 'idle',
    tool: event === 'pretooluse' ? payload.tool_name || '' : '',
    message: waitingMessage(event, payload),
    tmux: {
      pane: process.env.TMUX_PANE || previous.tmux?.pane || '',
    },
    started_at: previous.started_at || now,
    updated_at: now,
  };

  writeRecord(file, record);

  // A finished (or fresh) agent may have work lined up: let the queue hand it
  // the next prompt once its input box is back.
  if ((event === 'stop' || event === 'sessionstart') && record.tmux.pane) {
    kickQueue(record.tmux.pane);
  }

  const name = AGENTS[agent];
  if (event === 'stop') notify(name, `${record.label} terminou`);
  if (event === 'notification' || event === 'permissionrequest') {
    notify(name, record.message || `${record.label} esta esperando voce`);
  }
}

/** Asks agentdeck to send the pane's next queued prompt, without waiting. */
function kickQueue(pane) {
  if (process.env.AGENTDECK_QUEUE === '0') return;
  detach(process.env.AGENTDECK_BIN || 'agentdeck', ['queue', 'kick', '--wait', pane]);
}

/**
 * What to show while the agent waits: Claude Code sends the reason as a
 * message, Codex sends the tool it wants permission for.
 */
function waitingMessage(event, payload) {
  if (event === 'notification') return payload.message || '';
  if (event === 'permissionrequest') {
    // Codex explains what it wants to do in the tool input; the tool name is
    // the fallback when it does not.
    const reason = firstLine(payload.tool_input && payload.tool_input.description);
    if (reason) return reason;
    const tool = payload.tool_name || '';
    return tool ? `permissao para ${tool}` : '';
  }
  return '';
}

try {
  main();
} catch {
  /* the deck is cosmetic: never break the session over it */
}
process.exit(0);
