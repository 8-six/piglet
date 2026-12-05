// Dialogs e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, afterEach, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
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




// The dark theme's accent: dark.json colors.accent = violet = okhsl(295 50% 67%), as "r;g;b" for capture-pane -e.
const primary = [0xa7, 0x98, 0xd7].join(';');
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');

// The dialog's border row, the one holding the top-left corner.
const topRow = () => colored().find((row) => row.includes('╭'));

describe('dialogs', () => {
  afterEach(stop);

  it('draws the model selector in a rounded frame in the theme primary', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const top = topRow();
    assert.ok(top.includes(`38;2;${primary}m`), `border is not the theme primary ${primary}\n${JSON.stringify(top)}`);
    assert.ok(!/38;2;(0;0;255|0;95;255)/.test(top), 'border is a fixed blue');
    for (const corner of ['╮', '╰', '╯', '│']) assert.ok(screen().includes(corner), `${corner} missing\n${screen()}`);
  });

  it('has a title with the diagonal fill and a help line below the list', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const title = rows().find((row) => row.includes('╱╱╱') && row.includes('│'));
    assert.ok(title && /\w .*╱╱╱╱/.test(title.replace(/[│]/g, '')), `no title with ╱ fill\n${screen()}`);
    const help = rows().findIndex((row) => row.includes('enter select') && row.includes('esc cancel'));
    const bottom = rows().findIndex((row) => row.includes('╰'));
    assert.ok(help > 0 && help === bottom - 1, `help line not just above the bottom border\n${screen()}`);
  });

  it('paints the selected row primary with the page background as text', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const selected = colored().filter((row) => row.includes(`48;2;${primary}m`));
    assert.equal(selected.length, 1, `want one selected row\n${colored().join('\n')}`);
    assert.ok(/38;2;\d+;\d+;\d+m/.test(selected[0].slice(selected[0].indexOf(`48;2;${primary}m`))), 'no onPrimary text colour');
  });

  it('stays usable through PiG: keys reach the selector and esc closes it', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    type('faux');
    await until('the typed filter in the input row', () => rows().some((row) => row.includes('│') && row.includes('> faux')), 10_000);
    key('Escape');
    await until('the dialog to close', () => !screen().includes('╭'), 10_000);
    assert.ok(screen().includes(' > '), screen());
  });

  it('keeps the dialog inside a small terminal', async () => {
    start(60, 16);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const lines = rows();
    assert.ok(lines.every((row) => row.length <= 60), screen());
    assert.ok(lines.some((row) => row.includes('╰')), `bottom border cut off\n${screen()}`);
  });
});

after(stop);
