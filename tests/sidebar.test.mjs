// Sidebar e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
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

import { after, afterEach, describe, it } from 'node:test';

const fixture = {
  updatedAt: 1,
  usage: { provider: 'anthropic', plan: 'Team', updatedAt: 1, limits: [
    { id: '5h', label: '5h', group: 'session', utilization: 3, resetsAt: Math.floor(Date.now() / 1000) + 4 * 3600 },
    { id: '7d', label: '7d', group: 'week', utilization: 85, resetsAt: Math.floor(Date.now() / 1000) + 5 * 86400 },
  ] },
  lsps: [{ name: 'gopls', state: 'ready', errors: 2, warnings: 1 }],
  mcps: [{ name: 'filesystem', tools: 4 }],
  skills: ['commit', 'review'],
};

// The sidebar is the rightmost 31 cells of the terminal less the 1-cell margin.
const sidebarRows = (columns) => rows().map((row) => row.slice(columns - 32));

describe('sidebar', () => {
  afterEach(stop);

  it('draws the PIG logo, not CRUSH, and no tag', async () => {
    start(140, 40, fixture);
    await until('the sidebar model line', () => /◇ .*faux-1/.test(screen()), 60_000);
    const side = sidebarRows(140).join('\n');
    assert.ok(side.includes('█▀▀▀▄ ▀█▀ ▄▀▀▀▀'), side);
    assert.ok(!/CRUSH|Crush|Charm|PiG/.test(side), side);
    assert.ok(!side.includes('╱'), side);
  });

  it('lists the sections and never Modified Files', async () => {
    start(140, 50, fixture);
    await until('the skills section', () => screen().includes('Skills'), 60_000);
    const side = sidebarRows(140).join('\n');
    for (const want of ['Plan usage ─', '5h', '85%', 'LSPs ─', 'gopls', 'E2', 'MCPs ─', '4 tools', 'Skills ─', '▲ commit']) {
      assert.ok(side.includes(want), `${want} missing\n${side}`);
    }
    assert.ok(!screen().includes('Modified Files'), screen());
    assert.ok(side.indexOf('LSPs') > side.indexOf('◇'), side);
  });

  it('shows the git status after the branch and the directory fish-style', async () => {
    start(140, 40, undefined, (work) => {
      execFileSync('git', ['init', '-q', '-b', 'trunk', work]);
      writeFileSync(join(work, 'a.txt'), 'a');
      writeFileSync(join(work, 'b.txt'), 'b');
    });
    await until('the untracked marker', () => /trunk .*\?2/.test(screen()), 60_000);
    assert.ok(sidebarRows(140).some((row) => /trunk \?2/.test(row)), screen());
  });

  it('shows None for sections without data and works without a live file', async () => {
    start(140, 50);
    await until('the skills section', () => screen().includes('Skills'), 60_000);
    assert.ok(!screen().includes('Plan usage'), screen());
    assert.ok(screen().split('None').length >= 4, screen());
  });

  it('keeps the sidebar within 32 columns of the right edge', async () => {
    start(140, 40, fixture);
    await until('the sidebar model line', () => /◇ .*faux-1/.test(screen()), 60_000);
    const model = rows().find((row) => /◇ .*faux-1/.test(row.slice(100)));
    assert.ok(model.indexOf('◇', 100) >= 140 - 32, model);
    assert.ok(!rows().some((row) => row.slice(0, 100).includes('LSPs')), screen());
  });

  it('uses the one-line logo when the sidebar is shorter than 30 rows', async () => {
    start(140, 31, fixture);
    await until('the sidebar model line', () => /◇ .*faux-1/.test(screen()), 60_000);
    const side = sidebarRows(140).join('\n');
    assert.ok(side.includes('PIG') && !side.includes('╱'), side);
    assert.ok(!side.includes('█▀▀▀▄'), side);
  });

  it('follows the sidebar setting live and goes back when the file goes', async () => {
    start(140, 40, fixture);
    await until('the sidebar', () => screen().includes('LSPs'), 60_000);
    mkdirSync(join(dir, 'agent', 'pig-crush'), { recursive: true });
    const file = join(dir, 'agent', 'pig-crush', 'settings.json');
    writeFileSync(file, '{"sidebar":"never"}');
    await until('the compact header', () => !screen().includes('LSPs') && rows().slice(0, 3).some((row) => row.includes('PIG')));
    rmSync(file);
    await until('the sidebar back', () => screen().includes('LSPs'));
  });

  it('folds a section to its header on a click and unfolds it on a second click', async () => {
    start(140, 50, fixture);
    await until('the skills', () => screen().includes('\u25b2 commit'), 60_000);
    const header = rowOf('Skills \u2500');
    const column = rows()[header - 1].indexOf('Skills') + 1;
    const click = () => {
      type(`\x1b[<0;${column};${header}M`);
      type(`\x1b[<0;${column};${header}m`);
    };
    click();
    await until('folded', () => !screen().includes('\u25b2 commit') && screen().includes('Skills \u2500'));
    assert.ok(screen().includes('gopls'), 'other sections stay open');
    assert.ok(!/[\u25b6\u25bc\u25b8\u25be\u2192]/.test(rows()[header - 1]), 'no arrow on the header');
    await sleep(500);
    click();
    await until('unfolded', () => screen().includes('\u25b2 commit'));
  });

  it('hides the sidebar in compact mode and shows the details in the header', async () => {
    start(100, 28, fixture);
    await until('the compact header', () => rows().slice(0, 3).some((row) => row.includes('PIG')), 60_000);
    assert.ok(!screen().includes('LSPs'), screen());
    const header = rows().slice(0, 3).find((row) => row.includes('PIG'));
    assert.ok(header.includes('E2'), header);
    assert.ok(/\d+%/.test(header), header);
  });
});

after(stop);
