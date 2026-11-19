'use strict';
/** Run with: node --test hooks/ */
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');

const HOOK = path.join(__dirname, 'agentdeck-hook.js');

function runHook(event, payload, extraEnv = {}) {
  const dir = extraEnv.AGENTDECK_DIR;
  execFileSync('node', [HOOK, event], {
    input: JSON.stringify(payload),
    env: { ...process.env, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0', ...extraEnv },
    encoding: 'utf8',
  });
  return dir;
}

function freshDir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'agentdeck-test-'));
}

function record(dir, sessionID) {
  const file = path.join(dir, `${sessionID}.json`);
  if (!fs.existsSync(file)) return null;
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

test('SessionStart registers an idle agent with its pane', () => {
  const dir = freshDir();
  runHook('SessionStart', { session_id: 's1', cwd: '/tmp' }, { AGENTDECK_DIR: dir, TMUX_PANE: '%7' });

  const saved = record(dir, 's1');
  assert.equal(saved.status, 'idle');
  assert.equal(saved.tmux.pane, '%7');
  assert.equal(saved.dir, '/tmp');
  assert.ok(saved.started_at > 0);
});

test('events move the agent through its statuses', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  runHook('SessionStart', { session_id: 's2', cwd: '/tmp' }, env);

  runHook('PreToolUse', { session_id: 's2', cwd: '/tmp', tool_name: 'Bash' }, env);
  assert.equal(record(dir, 's2').status, 'running');
  assert.equal(record(dir, 's2').tool, 'Bash');

  runHook('Notification', { session_id: 's2', cwd: '/tmp', message: 'preciso de voce' }, env);
  assert.equal(record(dir, 's2').status, 'waiting');
  assert.equal(record(dir, 's2').message, 'preciso de voce');

  runHook('Stop', { session_id: 's2', cwd: '/tmp' }, env);
  assert.equal(record(dir, 's2').status, 'done');
  assert.equal(record(dir, 's2').tool, '', 'the tool must clear once the turn ends');
});

test('started_at survives later events', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  runHook('SessionStart', { session_id: 's3', cwd: '/tmp' }, env);
  const first = record(dir, 's3').started_at;

  runHook('Stop', { session_id: 's3', cwd: '/tmp' }, env);
  assert.equal(record(dir, 's3').started_at, first);
});

test('SessionEnd removes the record', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  runHook('SessionStart', { session_id: 's4', cwd: '/tmp' }, env);
  runHook('SessionEnd', { session_id: 's4' }, env);
  assert.equal(record(dir, 's4'), null);
});

test('a payload without a session id writes nothing', () => {
  const dir = freshDir();
  runHook('SessionStart', { cwd: '/tmp' }, { AGENTDECK_DIR: dir });
  assert.deepEqual(fs.readdirSync(dir), []);
});

test('malformed stdin exits cleanly', () => {
  const dir = freshDir();
  execFileSync('node', [HOOK, 'Stop'], {
    input: 'not json at all',
    env: { ...process.env, AGENTDECK_DIR: dir, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0' },
    encoding: 'utf8',
  });
  assert.deepEqual(fs.readdirSync(dir), []);
});

test('the label falls back to the folder on main', () => {
  const dir = freshDir();
  runHook('SessionStart', { session_id: 's5', cwd: os.homedir() }, { AGENTDECK_DIR: dir });
  assert.equal(record(dir, 's5').label, path.basename(os.homedir()));
});

/** Writes a transcript whose last ai-title entry is `title`. */
function transcript(dir, title, padding = 0) {
  const file = path.join(dir, 'transcript.jsonl');
  const lines = [JSON.stringify({ type: 'user', message: { role: 'user', content: 'oi' } })];
  if (title) lines.push(JSON.stringify({ type: 'ai-title', aiTitle: title, sessionId: 's' }));
  for (let i = 0; i < padding; i += 1) {
    lines.push(JSON.stringify({ type: 'assistant', filler: 'x'.repeat(1024) }));
  }
  fs.writeFileSync(file, lines.join('\n') + '\n');
  return file;
}

test('the label uses the conversation title when the transcript has one', () => {
  const dir = freshDir();
  const file = transcript(dir, 'Deploy SSH connection error');
  runHook('SessionStart', { session_id: 't1', cwd: os.homedir(), transcript_path: file }, { AGENTDECK_DIR: dir });
  assert.equal(record(dir, 't1').label, 'Deploy SSH connection error');
});

test('a later title replaces the folder label', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  runHook('SessionStart', { session_id: 't2', cwd: os.homedir() }, env);
  assert.equal(record(dir, 't2').label, path.basename(os.homedir()));

  const file = transcript(dir, 'Titulo que chegou depois');
  runHook('UserPromptSubmit', { session_id: 't2', cwd: os.homedir(), transcript_path: file }, env);
  assert.equal(record(dir, 't2').label, 'Titulo que chegou depois');
});

test('the title is found even when the transcript grew past the tail window', () => {
  const dir = freshDir();
  const file = transcript(dir, 'Titulo la no comeco', 400);
  runHook('SessionStart', { session_id: 't3', cwd: os.homedir(), transcript_path: file }, { AGENTDECK_DIR: dir });
  assert.equal(record(dir, 't3').label, 'Titulo la no comeco');
});

test('a missing or titleless transcript keeps the folder label', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  runHook('SessionStart', { session_id: 't4', cwd: os.homedir(), transcript_path: path.join(dir, 'nope.jsonl') }, env);
  assert.equal(record(dir, 't4').label, path.basename(os.homedir()));

  const file = transcript(dir, '');
  runHook('SessionStart', { session_id: 't5', cwd: os.homedir(), transcript_path: file }, env);
  assert.equal(record(dir, 't5').label, path.basename(os.homedir()));
});

test('codex kebab-case events drive the same statuses', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  const run = (event, payload) =>
    execFileSync('node', [HOOK, event, 'codex'], {
      input: JSON.stringify(payload),
      env: { ...process.env, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0', ...env },
      encoding: 'utf8',
    });

  run('session-start', { session_id: 'c1', cwd: '/tmp' });
  assert.equal(record(dir, 'c1').status, 'idle');
  assert.equal(record(dir, 'c1').agent, 'codex');

  run('pre-tool-use', { session_id: 'c1', cwd: '/tmp', tool_name: 'shell' });
  assert.equal(record(dir, 'c1').status, 'running');
  assert.equal(record(dir, 'c1').tool, 'shell');

  run('permission-request', { session_id: 'c1', cwd: '/tmp', tool_name: 'apply_patch' });
  assert.equal(record(dir, 'c1').status, 'waiting');
  assert.match(record(dir, 'c1').message, /apply_patch/);

  run('stop', { session_id: 'c1', cwd: '/tmp' });
  assert.equal(record(dir, 'c1').status, 'done');

  run('session-end', { session_id: 'c1', cwd: '/tmp' });
  assert.equal(record(dir, 'c1'), null, 'session-end must drop the record');
});

test('an unknown agent argument falls back to Claude Code', () => {
  const dir = freshDir();
  execFileSync('node', [HOOK, 'SessionStart', 'nonesuch'], {
    input: JSON.stringify({ session_id: 'u1', cwd: '/tmp' }),
    env: { ...process.env, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0', AGENTDECK_DIR: dir },
    encoding: 'utf8',
  });
  assert.equal(record(dir, 'u1').agent, 'claude');
});

test('claude records still say which agent wrote them', () => {
  const dir = freshDir();
  runHook('SessionStart', { session_id: 'k1', cwd: '/tmp' }, { AGENTDECK_DIR: dir });
  assert.equal(record(dir, 'k1').agent, 'claude');
});

test('an agent without titles is labelled by its first prompt', () => {
  const dir = freshDir();
  const env = { AGENTDECK_DIR: dir };
  const run = (event, payload) =>
    execFileSync('node', [HOOK, event, 'codex'], {
      input: JSON.stringify(payload),
      env: { ...process.env, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0', ...env },
      encoding: 'utf8',
    });

  run('SessionStart', { session_id: 'p1', cwd: '/tmp/projeto' });
  assert.equal(record(dir, 'p1').label, 'projeto', 'no prompt yet: the folder names the row');

  run('UserPromptSubmit', { session_id: 'p1', cwd: '/tmp/projeto', prompt: 'arruma o CNAB\nsegunda linha' });
  assert.equal(record(dir, 'p1').label, 'arruma o CNAB');

  run('UserPromptSubmit', { session_id: 'p1', cwd: '/tmp/projeto', prompt: 'agora outra coisa' });
  assert.equal(record(dir, 'p1').label, 'arruma o CNAB', 'only the opening prompt names the row');
});

test('a permission request shows the reason codex gave', () => {
  const dir = freshDir();
  execFileSync('node', [HOOK, 'PermissionRequest', 'codex'], {
    input: JSON.stringify({
      session_id: 'r1',
      cwd: '/tmp',
      tool_name: 'Bash',
      tool_input: { command: 'touch /opt/x', description: 'Autoriza criar /opt/x?' },
    }),
    env: { ...process.env, AGENTDECK_NOTIFY: '0', AGENTDECK_QUEUE: '0', AGENTDECK_DIR: dir },
    encoding: 'utf8',
  });
  const saved = record(dir, 'r1');
  assert.equal(saved.status, 'waiting');
  assert.equal(saved.message, 'Autoriza criar /opt/x?');
});
