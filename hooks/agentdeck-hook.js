#!/usr/bin/env node
/**
 * agentdeck hook — records the state of a Claude Code session so the sidebar
 * and the tmux status bar can show it, and raises a desktop notification when
 * an agent finishes or needs the user.
 *
 * Wire it into ~/.claude/settings.json with the event name as the argument:
 *   node .../agentdeck-hook.js SessionStart
 *
 * The hook never fails the tool call it is attached to: every path exits 0.
 */
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync, spawn } = require('child_process');

const STATUS_BY_EVENT = {
  SessionStart: 'idle',
  UserPromptSubmit: 'running',
  PreToolUse: 'running',
  PostToolUse: 'running',
  Notification: 'waiting',
  Stop: 'done',
};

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
 * The conversation title Claude Code generated for this session, read from its
 * transcript. Scans the tail first and only falls back to the whole file while
 * the transcript is small enough for that to stay cheap.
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

/** A short human label: the conversation title when there is one, else the folder. */
function buildLabel(dir, title) {
  const name = (title || '').trim() || path.basename(dir || '') || 'agente';
  return name.length > LABEL_MAX ? name.slice(0, LABEL_MAX) : name;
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
  const event = process.argv[2] || '';
  const payload = readStdin();
  const sessionID = payload.session_id;
  if (!sessionID) return;

  const file = path.join(stateDir(), `${sessionID}.json`);

  if (event === 'SessionEnd') {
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
  const now = Math.floor(Date.now() / 1000);

  const record = {
    session_id: sessionID,
    label: buildLabel(dir, title),
    dir,
    branch,
    title,
    status: STATUS_BY_EVENT[event] || previous.status || 'idle',
    tool: event === 'PreToolUse' ? payload.tool_name || '' : '',
    message: event === 'Notification' ? payload.message || '' : '',
    tmux: {
      pane: process.env.TMUX_PANE || previous.tmux?.pane || '',
    },
    started_at: previous.started_at || now,
    updated_at: now,
  };

  writeRecord(file, record);

  if (event === 'Stop') notify('Claude Code', `${record.label} terminou`);
  if (event === 'Notification') {
    notify('Claude Code', record.message || `${record.label} esta esperando voce`);
  }
}

try {
  main();
} catch {
  /* the deck is cosmetic: never break the session over it */
}
process.exit(0);
