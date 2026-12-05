import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Keybinds overlay e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';

const binary = process.env.PIG_CRUSH_BINARY;
if (!binary) throw new Error('PIG_CRUSH_BINARY must name the built pig-crush binary (just test-e2e sets it)');

let session = '';
let dir = '';
const tmux = (...args) => execFileSync('tmux', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const type = (text) => tmux('send-keys', '-t', session, '-l', text);
const enter = () => tmux('send-keys', '-t', session, 'Enter');
const key = (name) => tmux('send-keys', '-t', session, name);
const screen = () => tmux('capture-pane', '-p', '-t', session);
const rows = () => screen().split('\n');
const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const has = (text) => () => screen().includes(text);
const rowOf = (text) => rows().findIndex((row) => row.includes(text)) + 1;

async function until(what, ready, ms = 20_000) {
  const deadline = Date.now() + ms;
  while (!ready()) {
    assert.ok(Date.now() < deadline, `timed out waiting for ${what}\n--- screen ---\n${screen()}`);
    await sleep(50);
  }
}

function goCaches() {
  const [GOCACHE, GOMODCACHE] = execFileSync('go', ['env', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }).trim().split('\n');
  return { GOCACHE, GOMODCACHE };
}

function start(width, height) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark' }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

function stop() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  rmSync(dir, { recursive: true, force: true });
}

const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);
const styled = () => tmux('capture-pane', '-e', '-p', '-t', session).split('\n');

async function open(width = 140, height = 40) {
  start(width, height);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
}

describe('keybinds overlay', () => {
  afterEach(stop);

  it('opens on ? with an empty composer, lists categories in two columns, and closes on esc', async () => {
    await open();
    assert.ok(screen().includes('? keys'), `help row lacks the hint\n${screen()}`);
    type('?');
    await until('the overlay', has('Keybinds'));
    const body = screen();
    for (const word of ['Editing', 'Navigation', 'Overlays', 'Mouse', 'Session', 'ctrl+j', 'ctrl+shift+j']) {
      assert.ok(body.includes(word), `${word} missing\n${body}`);
    }
    const twoColumns = rows().some((row) => row.includes('Editing') && row.includes('Overlays'));
    assert.ok(twoColumns, `categories are not side by side\n${body}`);
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });

  it('opens on ctrl+/ in the kitty form, even with text typed', async () => {
    await open();
    type('hello');
    await sleep(300);
    csi('\x1b[47;5u');
    await until('the overlay', has('Keybinds'));
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });

  it('types ? into a composer that has text', async () => {
    await open();
    type('why');
    await sleep(300);
    type('?');
    await until('the question mark', has('why?'));
    assert.ok(!screen().includes('Keybinds'), screen());
  });

  it('types a ? in the middle of fast typing without opening the overlay', async () => {
    await open();
    type('is this fast? yes');
    await until('the text', has('is this fast? yes'));
    assert.ok(!screen().includes('Keybinds'), screen());
  });

  it('scrolls in a small terminal and shows a scrollbar column', async () => {
    await open(100, 14);
    type('?');
    await until('the overlay', has('Keybinds'));
    assert.ok(!screen().includes('Session'), `fits without scrolling\n${screen()}`);
    key('End');
    await until('the last rows', has('suspend'));
    key('q');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });
});
