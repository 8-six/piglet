import { after, before, describe, it } from 'node:test';
// Editor e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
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



const promptRows = () => rows().filter((row) => row.includes('::: ') && row.replace(/[:\s]/g, '') !== '');
const padRows = () => rows().filter((row) => row.trim() === ':::');
const editorTop = () => rows().findIndex((row) => row.includes(' > '));

describe('editor', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('shows a Crush placeholder while empty', () => {
    assert.match(screen(), /Ready!|Ready\.\.\.|Ready\?|Ready for instructions/);
    assert.ok(editorTop() >= 0, `no ' > ' prompt\n${screen()}`);
  });

  it('fills its default height with ::: rows below the prompt', () => {
    const top = editorTop();
    assert.equal(rows()[top + 1].trim(), ':::', screen());
    assert.equal(rows()[top + 2].trim(), ':::', screen());
    assert.equal(padRows().length, 2, screen());
  });

  it('lists ctrl+j newline in the help bar and no refresh icon anywhere', () => {
    assert.match(screen(), /ctrl\+j newline/);
    assert.ok(!screen().includes('\u21bb'), `found a refresh icon\n${screen()}`);
  });

  it('ctrl+j adds a ::: row and the editor grows', async () => {
    assert.equal(promptRows().length, 0);
    const helpBefore = rowOf('ctrl+j newline');
    const topBefore = editorTop();
    type('one');
    key('C-j');
    type('two');
    await until('a ::: row', () => promptRows().some((row) => row.includes('two')));
    for (const word of ['three', 'four', 'five']) {
      key('C-j');
      type(word);
    }
    await until('four ::: rows', () => promptRows().length >= 4);
    assert.ok(editorTop() < topBefore, `editor did not grow\n${screen()}`);
    assert.equal(rowOf('ctrl+j newline'), helpBefore, 'help bar moved');
  });

  it('shift+enter also inserts a newline', async () => {
    key('C-u');
    await sleep(200);
    tmux('send-keys', '-t', session, '-l', '\x1b[13;2u');
    type('x');
    await sleep(500);
    assert.ok(rows().some((row) => row.includes('::: x')), screen());
  });

  it('inserts a newline for the kitty forms of shift+enter and ctrl+j', async () => {
    for (const sequence of ['\x1b[13;2:1u', '\x1b[106;5u']) {
      key('C-u');
      await sleep(200);
      tmux('send-keys', '-t', session, '-l', sequence);
      type('y');
      await sleep(500);
      assert.ok(rows().some((row) => row.includes('::: y')), `${JSON.stringify(sequence)}\n${screen()}`);
    }
  });
});
