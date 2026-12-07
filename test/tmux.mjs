// Shared e2e helpers: drive one pig-crush pane in tmux and read it back. Each test file starts its own pane and hands
// its session name and work directory to use() before the first helper call.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';

export const binary = process.env.PIG_CRUSH_BINARY;
if (!binary) throw new Error('PIG_CRUSH_BINARY must name the built pig-crush binary (just test-e2e sets it)');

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

// primary is the dark theme's primary colour as an SGR truecolor argument.
export const primary = [0xa7, 0x98, 0xd7].join(';');

// The crush extension's live files under the pane's agent directory.
export const liveDir = () => join(dir, 'agent', 'pig-crush', 'live');
export const liveFiles = () => (existsSync(liveDir()) ? readdirSync(liveDir()).filter((name) => name.endsWith('.json')) : []);
export const liveState = () => JSON.parse(readFileSync(join(liveDir(), liveFiles()[0]), 'utf8'));

export async function until(what, ready, ms = 20_000) {
  const deadline = Date.now() + ms;
  while (!ready()) {
    assert.ok(Date.now() < deadline, `timed out waiting for ${what}\n--- screen ---\n${screen()}`);
    await sleep(50);
  }
}

// goCaches keeps Go's caches of the host, so an extension built in the pane does not rebuild the world.
export function goCaches() {
  const [GOCACHE, GOMODCACHE] = execFileSync('go', ['env', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }).trim().split('\n');
  return { GOCACHE, GOMODCACHE };
}

// stopSession kills the pane and keeps its files, for a restart in the same directory.
export function stopSession() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
}

// stop kills the pane and removes its files.
export function stop() {
  stopSession();
  rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}
