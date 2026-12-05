// Sidebar e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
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

function start(width, height, live, prepare) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  if (prepare) prepare(join(dir, 'work'));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.PIG_CRUSH_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

function stop() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  rmSync(dir, { recursive: true, force: true });
}


import { afterEach, describe, it } from 'node:test';

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

const fixture = {
  updatedAt: 1,
  context: {
    model: 'faux-1', window: 272000, used: 127100, buffer: 16384,
    categories: [
      { id: 'system', label: 'System Prompt', tokens: 12000, preview: [{ title: 'System prompt', tokens: 12000, excerpt: 'You are a coding agent.' }] },
      { id: 'instructions', label: 'Instruction files', tokens: 3000, preview: [{ title: '/work/AGENTS.md', tokens: 3000, excerpt: 'Rules of the repo' }] },
      { id: 'output', label: 'Tool output', tokens: 90000, children: [{ label: 'read', tokens: 60000 }, { label: 'bash', tokens: 30000 }],
        preview: [{ title: 'read', tokens: 60000, excerpt: 'package main\nfunc big() {}' }] },
      { id: 'user', label: 'User messages', tokens: 22100, preview: [{ title: 'User message', tokens: 22100, excerpt: 'please refactor everything' }] },
    ],
  },
};

describe('context overlay (live file fixture)', () => {
  afterEach(stop);

  it('opens on a click on CONTEXT with the grid, categories and a preview; w, z and esc work', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('127.1k/272k (47%)'));
    const shown = screen();
    for (const want of ['System Prompt', 'Instruction files', 'Tool output', 'read', 'bash', 'User messages',
      'Auto-compact buffer', 'Free space', 'Map', '█', '░', '▞', 'One cell is about', '› █ System Prompt',
      'Token counts are approximate', 'faux-1']) {
      assert.ok(shown.includes(want), `${want} missing\n${shown}`);
    }
    assert.match(shown, /System Prompt ·+\s+12k\s+4%/);
    assert.ok(shown.includes('↑/↓ choose • enter preview'), shown);

    key('Down');
    await until('the focus moves', () => screen().includes('› ▓ Instruction files'));
    key('Enter');
    await until('the preview', () => screen().includes('Largest items') && screen().includes('Rules of the repo'));
    assert.ok(screen().includes('/work/AGENTS.md'), screen());
    key('Escape');
    await until('the list again', () => screen().includes('Auto-compact buffer') && !screen().includes('Largest items'));

    assert.match(screen(), /System Prompt ·+\s+12k\s+4%/);
    type('w');
    await until('content percentages', () => /System Prompt ·+\s+12k\s+9%/.test(screen()));
    type('z');
    await until('zoom', () => !screen().includes('Token counts are approximate'));
    type('z');
    key('Escape');
    await until('the overlay closes', () => !screen().includes('Auto-compact buffer'));
  });

  it('shows a preview on a click on a category', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('User messages'));
    click('User messages ·');
    await until('the preview', () => screen().includes('please refactor everything'));
    key('BSpace');
    await until('the list', () => screen().includes('Free space'));
  });

  it('opens with ctrl+shift+c at 100x28, where the sidebar is not drawn', async () => {
    start(100, 28, fixture);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
    type('\x1b[99;6u');
    await until('the overlay', () => screen().includes('System Prompt') && screen().includes('127.1k/272k'));
    for (const row of rows()) assert.ok(row.length <= 100);
    key('Escape');
    await until('the overlay closes', () => !screen().includes('System Prompt'));
  });

  it('draws no grid when contextGrid is off', async () => {
    start(140, 50, fixture, (work) => {
      const agent = join(work, '..', 'agent');
      mkdirSync(join(agent, 'pig-crush'), { recursive: true });
      writeFileSync(join(agent, 'pig-crush', 'settings.json'), '{"contextGrid":"off"}');
    });
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('Free space'));
    assert.ok(!screen().includes('One cell is about'), screen());
  });
});

describe('context overlay (real extension data)', () => {
  afterEach(stop);

  it('lists System Prompt and Free space from the extension', async () => {
    start(140, 50);
    const live = () => join(dir, 'agent', 'pig-crush', 'live');
    await until('the live context', () => {
      if (!existsSync(live())) return false;
      const names = readdirSync(live()).filter((name) => name.endsWith('.json'));
      return names.length > 0 && JSON.parse(readFileSync(join(live(), names[0]), 'utf8')).context?.categories?.length > 0;
    }, 60_000);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('System Prompt'));
    assert.ok(screen().includes('Free space'), screen());
    await sleep(1000);
    assert.ok(screen().includes('Built-in tools'), screen());
    assert.ok(!screen().includes('crush-context-refresh'), 'the refresh command stays out of the chat');
  });
});
