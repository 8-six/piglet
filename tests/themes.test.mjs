// Themes e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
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

function start(width, height, { theme, crush } = {}) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme }));
  if (crush) {
    mkdirSync(join(dir, 'agent', 'pig-crush'));
    writeFileSync(join(dir, 'agent', 'pig-crush', 'settings.json'), JSON.stringify(crush));
  }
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




const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const topRow = () => colored().find((row) => row.includes('╭'));

// Catppuccin Mocha's base0E (#cba6f7) is the primary of the generated theme `base24-catppuccin-mocha`.
const mochaPrimary = [0xcb, 0xa6, 0xf7].join(';');

async function openThemePicker() {
  await until('the editor', () => screen().includes(' > '), 60_000);
  await sleep(1000);
  type('/settings');
  await sleep(200);
  enter();
  await until('the settings dialog', () => screen().includes('Type to filter'));
  type('Theme');
  await sleep(800);
  key('Down');
  await sleep(300);
  enter();
  await until('the theme list', () => screen().includes('Select a theme'));
}

describe('base24 themes', () => {
  afterEach(stop);

  it('paints a Base24 theme from settings.json', async () => {
    start(140, 40, { theme: 'base24-catppuccin-mocha' });
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'));
    const top = topRow();
    assert.ok(top.includes(`38;2;${mochaPrimary}m`), `border is not the scheme's primary ${mochaPrimary}\n${JSON.stringify(top)}`);
  });

  it('shows each theme by its scheme name, author and colour swatch', async () => {
    start(140, 40, { theme: 'base24-catppuccin-mocha' });
    await openThemePicker();
    const row = rows().find((line) => line.includes('Catppuccin Mocha'));
    assert.ok(row, `no row named Catppuccin Mocha\n${screen()}`);
    assert.ok(row.includes('catppuccin'), `no author on the row\n${row}`);
    assert.ok(row.includes('■■■■■■■■'), `no swatch on the row\n${row}`);
    assert.ok(row.includes('✓'), `the current theme is not checked\n${row}`);
    assert.ok(!screen().includes('base24-catppuccin'), `a theme id leaks into the list\n${screen()}`);
    const painted = colored().find((line) => line.includes('Catppuccin Latte'));
    assert.ok(painted && painted.includes('38;2;'), 'the swatch blocks are not coloured');
  });

  it('keeps automatic, dark and light before the Base24 themes', async () => {
    start(140, 40, { theme: 'dark' });
    await openThemePicker();
    const list = rows();
    const at = (pattern) => list.findIndex((line) => pattern.test(line));
    const [automatic, dark, light, first] = [at(/\bautomatic\b/), at(/\bdark\b.*✓/), at(/│ light\b/), at(/■■■■■■■■/)];
    assert.ok(automatic >= 0 && automatic < dark && dark < light && light < first, `order is not automatic, dark, light, Base24\n${screen()}`);
  });

  it('hides the swatch when themeSwatches is off', async () => {
    start(140, 40, { theme: 'base24-catppuccin-mocha', crush: { themeSwatches: false } });
    await openThemePicker();
    const row = rows().find((line) => line.includes('Catppuccin Mocha'));
    assert.ok(row && row.includes('catppuccin'), `no author on the row\n${screen()}`);
    assert.ok(!screen().includes('■'), `swatch shows with themeSwatches off\n${screen()}`);
  });
});
