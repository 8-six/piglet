// Chat e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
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

import { after, before, describe, it } from 'node:test';

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

describe('chat', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('starts at the top: the first user message is on row 2 or 3', async () => {
    await submit('reply with exactly: hello-top');
    await until('the answer', () => rows().filter((row) => row.includes('hello-top')).length >= 2);
    const row = rowOf('hello-top');
    assert.ok(row >= 2 && row <= 3, `first message on row ${row}\n${screen()}`);
    assert.match(rows()[row - 1], /│ reply with exactly: hello-top/);
  });

  it('draws the turn footer after the answer', async () => {
    await until('the turn footer', () => /◇ faux-1.* in \d+s/.test(screen()));
    const line = rows().find((row) => /◇ faux-1.* in \d+s/.test(row));
    const from = line.search(/◇ faux-1/);
    assert.ok(!line.slice(from, from + 40).includes('─'), `the footer has no trailing rule\n${line}`);
  });

  it('collapses a finished bash call to one header with its outcome', async () => {
    await submit('Run: bash long output');
    await until('the header', () => /✓ Bash .*seq 1 30 · ok in/.test(screen()), 30_000);
    assert.ok(!screen().includes('lines hidden'), 'the body stays folded');
    assert.ok(!/^\s+30\s*$/m.test(screen()), 'line 30 must be hidden');
  });

  it('gives the list a scrollbar once it overflows and follows the bottom', async () => {
    for (let i = 0; i < 3; i += 1) {
      await submit(`reply with exactly: filler-${i}`);
      await until(`filler ${i}`, () => rows().filter((row) => row.includes(`filler-${i}`)).length >= 2);
    }
    await until('the scrollbar', has('┃'));
    assert.ok(has('filler-2')(), 'the newest message stays visible while following');
  });

  it('PageUp leaves follow mode and shows older rows; PageDown returns', async () => {
    key('PageUp');
    await until('the first message', has('hello-top'));
    key('PageDown');
    key('PageDown');
    await until('the bottom again', has('filler-2'));
  });

  // Kitty (flags 7) sends PageUp and PageDown as CSI sequences with modifiers and event types.
  for (const [name, up, down] of [
    ['modifier field', '\x1b[5;1~', '\x1b[6;1~'],
    ['event type', '\x1b[5;1:1~', '\x1b[6;1:1~'],
    ['CSI u keypad codes', '\x1b[57421u', '\x1b[57422;1:1u'],
  ]) {
    it(`PageUp and PageDown work as kitty sends them: ${name}`, async () => {
      type(up);
      await until('the first message', has('hello-top'));
      type('\x1b[5;1:3~'); // a release does nothing
      type(down);
      type(down);
      await until('the bottom again', () => has('filler-2')() && !has('hello-top')());
    });
  }

  it('ctrl+home and ctrl+end jump to the top and bottom while the editor is empty', async () => {
    type('\x1b[1;5H');
    await until('the first message', has('hello-top'));
    type('\x1b[1;5F');
    await until('the bottom again', () => has('filler-2')() && !has('hello-top')());
  });

  it('re-wraps on resize without leaving stale lines', async () => {
    resize(100, 28);
    await sleep(600);
    const narrow = rows();
    assert.ok(narrow.every((row) => row.length <= 100), 'no row wider than the terminal');
    resize(140, 40);
    await sleep(600);
    await submit('reply with exactly: after-resize');
    await until('the new answer', () => rows().filter((row) => row.includes('after-resize')).length >= 2);
    const screenText = screen();
    assert.equal(screenText.split('after-resize').length - 1, 2, screenText);
  });
});
