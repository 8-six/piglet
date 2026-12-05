import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Overlay e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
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
// The row painted with a background inside a dialog is the picked one.
const pickedRow = () => styled().findIndex((row) => /│\x1b\[38;2;[0-9;]+m\x1b\[48;2;/.test(row));
const settingsFile = () => join(dir, 'agent', 'pig-crush', 'settings.json');

async function open(width = 140, height = 40) {
  start(width, height);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
}

// The kitty forms the session's flags 7 make a terminal send for each key.
const script = [
  ['down', '\x1b[1;1:1B'], ['up', '\x1b[1;1:1A'], ['pgdn', '\x1b[6;1:1~'],
  ['home', '\x1b[1;1:1H'], ['end', '\x1b[1;1:1F'],
];

const overlays = [
  ['settings', async () => { type('/settings'); await sleep(400); enter(); }, 'Settings', true],
  ['model selector', async () => csi('\x0c'), 'Select model', false],
  ['pig-crush picker', async () => csi('\x1b[44;5u'), 'pig-crush settings', true],
];

describe('one key script in every overlay', () => {
  afterEach(stop);

  for (const [name, openOverlay, title, moves] of overlays) {
    it(`${name} answers arrows in kitty forms and closes on esc`, async () => {
      await open();
      await openOverlay();
      await until(`the ${name}`, () => screen().includes(title));

      const before = pickedRow();
      assert.ok(before >= 0, screen());
      csi(script[0][1]);
      if (moves) await until('down moves the pick', () => pickedRow() !== before, 5_000);
      csi(script[1][1]);
      await until('up moves it back', () => pickedRow() === before, 5_000);
      for (const [, sequence] of script.slice(2)) csi(sequence);
      await sleep(300);
      assert.ok(screen().includes('╭'), `still open\n${screen()}`);
      csi('\x1b[27;1:1u');
      await until('esc closes', () => !screen().includes('╭'), 5_000);
    });
  }
});

describe('settings dialog', () => {
  beforeEach(async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
  });
  afterEach(stop);

  it('shows tabs and switches them with tab', async () => {
    await until('tab labels', () => ['General', 'pig-crush'].every((label) => screen().includes(label)));
    csi('\x1b[1;1:1Z'.replace('1;1:1Z', 'Z'));
    await until('the last tab', () => screen().includes('Git refresh seconds'), 5_000);
  });

  it('cycles a bool, shows default and writes the file', async () => {
    csi('\x1b[Z');
    await until('pig-crush rows', has('Git status marks'));
    assert.ok(rows().some((row) => row.includes('Git status marks') && row.includes('default')), screen());
    for (let i = 0; i < 3; i += 1) csi('\x1b[1;1:1B');
    await sleep(200);
    csi('\x1b[1;1:1C');
    await until('the value flips', () => rows().some((row) => row.includes('Git status marks') && row.includes('false')));
    assert.ok(!rows().some((row) => row.includes('Git status marks') && row.includes('default')), screen());
    assert.match(readFileSync(settingsFile(), 'utf8'), /"gitMarks": false/);
    csi('\x7f');
    await until('reset', () => rows().some((row) => row.includes('Git status marks') && row.includes('default')));
  });

  it('types a number and rejects a bad one', async () => {
    csi('\x1b[Z');
    await until('pig-crush rows', has('Tool card lines'));
    type('25');
    await until('the input', () => rows().some((row) => row.includes('Tool card lines') && row.includes('25')));
    enter();
    await until('the value', () => rows().some((row) => row.includes('Tool card lines') && row.includes('25 lines')));
    assert.match(readFileSync(settingsFile(), 'utf8'), /"toolLines": 25/);
    enter();
    type('999');
    enter();
    await until('the error', has('must be a number'));
    key('Escape');
  });
});

describe('composer selection', () => {
  beforeEach(async () => open());
  afterEach(stop);

  const text = () => (rows().find((row) => /^\s*[>:]{1,3}\s/.test(row) && row.includes('hello')) ?? '');

  it('replaces a shift-selected word when typing', async () => {
    type('hello world');
    await sleep(300);
    csi('\x1b[1;6D'); // ctrl+shift+left
    await sleep(200);
    type('X');
    await until('replaced', () => screen().includes('hello X') && !screen().includes('world'), 5_000);
    assert.ok(text() !== undefined);
  });

  it('shift+home then backspace deletes the line', async () => {
    type('hello world');
    await sleep(300);
    csi('\x1b[1;2H');
    await sleep(200);
    csi('\x7f');
    await until('deleted', () => !screen().includes('hello world'), 5_000);
  });
});

describe('mouse wheel over an overlay', () => {
  afterEach(stop);

  it('moves the pick with the pointer outside the dialog, with modifier bits set', async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    const before = pickedRow();
    csi('\x1b[<65;2;2M'); // wheel down at the top-left corner, over the chat
    await until('the wheel moves the pick', () => pickedRow() !== before, 5_000);
    const moved = pickedRow();
    csi('\x1b[<69;60;20M'); // wheel down with shift held
    await until('shift wheel moves it too', () => pickedRow() !== moved, 5_000);
    csi('\x1b[<64;60;20M');
    csi('\x1b[<64;60;20M');
    await until('wheel up moves back', () => pickedRow() < moved, 5_000);
  });
});
