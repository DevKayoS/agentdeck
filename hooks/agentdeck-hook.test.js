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
    env: { ...process.env, AGENTDECK_NOTIFY: '0', ...extraEnv },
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
    env: { ...process.env, AGENTDECK_DIR: dir, AGENTDECK_NOTIFY: '0' },
    encoding: 'utf8',
  });
  assert.deepEqual(fs.readdirSync(dir), []);
});

test('the label falls back to the folder on main', () => {
  const dir = freshDir();
  runHook('SessionStart', { session_id: 's5', cwd: os.homedir() }, { AGENTDECK_DIR: dir });
  assert.equal(record(dir, 's5').label, path.basename(os.homedir()));
});
