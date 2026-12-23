// Shared e2e helpers: drive one piglin pane in tmux and read it back. Each test file starts its own pane and hands
// its session name and work directory to use() before the first helper call.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { startMockProvider } from './mock_provider.mjs';

export const binary = process.env.PIGLIN_BINARY;
if (!binary) throw new Error('PIGLIN_BINARY must name the built piglin binary (just test-e2e sets it)');

let session = '';
let dir = '';

// use points the helpers at the pane of session, whose files live in dir.
export function use(name, directory) {
  session = name;
  dir = directory;
}

export const tmux = (...args) => execFileSync('tmux', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
export const type = (text) => tmux('send-keys', '-t', session, '-l', text);
export const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);
export const enter = () => tmux('send-keys', '-t', session, 'Enter');
export const key = (name) => tmux('send-keys', '-t', session, name);
export const screen = () => tmux('capture-pane', '-p', '-t', session);
export const rows = () => screen().split('\n');
export const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
export const has = (text) => () => screen().includes(text);
export const rowOf = (text) => rows().findIndex((row) => row.includes(text)) + 1;
export const composerBottom = (lines = rows()) => lines.findLastIndex((row) => row.trimStart().startsWith('╰─ mode '));
export const composerTop = (lines = rows()) => {
  const bottom = composerBottom(lines);
  return lines.slice(0, Math.max(0, bottom)).findLastIndex((row) => row.trimStart().startsWith('╭'));
};

// primary is the dark theme's primary colour as an SGR truecolor argument.
export const primary = [0xa7, 0x98, 0xd7].join(';');

// The piglin-core extension's live files under the pane's agent directory.
export const liveDir = () => join(dir, 'agent', 'piglin', 'live');
export const liveFiles = () => (existsSync(liveDir()) ? readdirSync(liveDir()).filter((name) => name.endsWith('.json')) : []);
export const liveState = () => JSON.parse(readFileSync(join(liveDir(), liveFiles()[0]), 'utf8'));

export async function until(what, ready, ms = 20_000) {
  const deadline = Date.now() + ms;
  while (!ready()) {
    if (Date.now() >= deadline) assert.fail(`timed out waiting for ${what}\n--- screen ---\n${screen()}`);
    await sleep(50);
  }
}

// selBg is the dark theme's band for what is focused or selected: 22% of the accent on the page.
export const selBg = '62;62;82';

// overlayOpen reports whether a frame other than the composer and its work pages has a title on its top border.
export function overlayOpen() {
  return rows().some((row) => /╭─ (?!To-dos |Subagents? |Background jobs? )[^~/\s]/.test(row));
}

// goCaches keeps Go's caches of the host, so an extension built in the pane does not rebuild the world.
export function goCaches() {
  const [GOCACHE, GOMODCACHE] = execFileSync('go', ['env', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }).trim().split('\n');
  return { GOCACHE, GOMODCACHE };
}

// stopSession kills the pane and keeps its files, for a restart in the same directory. It returns once the pane's
// process has exited: piglin still writes its live files while it shuts down, so removing the directory before
// that races with those writes and fails with ENOTEMPTY.
export function stopSession() {
  let pid = 0;
  try { pid = Number(tmux('display-message', '-p', '-t', session, '#{pane_pid}').trim()); } catch { /* no pane */ }
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  if (pid <= 0) return;
  waitForExit(pid, 10_000);
  // The pane's process leads its group. A child of a probe that timed out can outlive it and write to HOME.
  try { process.kill(-pid, 'SIGKILL'); } catch { return; }
  waitForExit(-pid, 2_000);
}

// waitForExit blocks until the process pid, or the group -pid, is gone or ms passed. Teardown hooks are synchronous,
// so it waits with Atomics.wait on a private buffer rather than with a timer.
function waitForExit(pid, ms) {
  const tick = new Int32Array(new SharedArrayBuffer(4));
  const deadline = Date.now() + ms;
  while (Date.now() < deadline) {
    try { process.kill(pid, 0); } catch { return; }
    Atomics.wait(tick, 0, 0, 25);
  }
}

// workDir is the working directory of the running pane.
export const workDir = () => join(dir, 'work');

// dialogText is the text between the vertical borders of the open dialog, rows joined by spaces with runs of spaces
// collapsed, so a sentence wrapped across rows reads as one string.
export const dialogText = () => rows()
  .filter((row) => row.includes('│'))
  .map((row) => row.slice(row.indexOf('│') + 1, row.lastIndexOf('│')))
  .join(' ')
  .replaceAll(/\s+/g, ' ')
  .trim();

// stop kills the pane and removes its files.
export function stop() {
  stopSession();
  rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}

// plainIcons picks the icon set without pictures, unless the settings file names a set. The tests then match the
// layout and the words; icons.test.mjs is about the sets.
export function plainIcons(agent) {
  const file = join(agent, 'piglin', 'settings.json');
  mkdirSync(dirname(file), { recursive: true });
  const settings = existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : {};
  writeFileSync(file, JSON.stringify({ icons: 'none', ...settings }));
}

// startMock launches piglin in a fresh temp HOME against an OpenAI-compatible mock provider (see
// ./mock_provider.mjs) configured in the agent's models.json. It returns the mock handle, whose close() the test
// calls after stop(). Settings, when given, are written to piglin's settings file; theme defaults to dark. claude is
// the shell script to run as Claude Code.
export async function startMock({
  width = 140, height = 40, settings, theme = 'dark', mock, provider = 'mock', model = 'mock-1', models = [model],
  claude,
} = {}) {
  const server = mock ?? (await startMockProvider());
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-mock-'));
  for (const sub of ['agent', 'agent/piglin', 'agent/pig-agents', 'home', 'work', 'pighome', 'bin']) mkdirSync(join(dir, sub));
  if (claude) writeFileSync(join(dir, 'bin', 'claude'), `#!/bin/sh\n${claude}\n`, { mode: 0o755 });
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme, defaultProjectTrust: 'always' }));
  writeFileSync(join(dir, 'agent', 'models.json'), JSON.stringify({ providers: {
    [provider]: {
      baseUrl: server.url, api: 'openai-completions', apiKey: 'mock',
      models: models.map((id) => ({
        id, name: id === model ? 'Mock Model' : `Mock Model ${id}`, reasoning: true, input: ['text'],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096,
      })),
    },
  } }));
  if (settings) writeFileSync(join(dir, 'agent', 'piglin', 'settings.json'), JSON.stringify(settings));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), TERM: 'xterm-256color', COLORTERM: 'truecolor',
    PATH: `${join(dir, 'bin')}:${dirname(process.execPath)}:${process.env.PATH}`, ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model ${provider}/${model}`);
  return { mock: server, provider, model };
}
