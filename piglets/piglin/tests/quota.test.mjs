// Quota e2e: the Quota overlay and the live context figures, from live-file fixtures.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, dialogText, until, goCaches, stop, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, live, prepare) {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (prepare) prepare(join(dir, 'work'));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.PIGLIN_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

import { afterEach, describe, it } from 'node:test';

const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};
const soon = Math.floor(Date.now() / 1000);
const fixture = {
  updatedAt: 1,
  quota: {
    provider: 'openai-codex', plan: 'Plus', updatedAt: soon - 300,
    windows: [
      { id: 'primary', label: '5h', used: 23, resetsAt: soon + 4 * 3600 + 17 * 60, seconds: 18000 },
      { id: 'secondary', label: 'Weekly', used: 91, resetsAt: soon + 3 * 86400, seconds: 604800 },
    ],
    credits: { has: true, balance: '12.5' },
    models: [{ model: 'gpt-6-astra', status: 'available' }],
    history: [{ label: 'tokens', points: [{ value: 1 }, { value: 4 }, { value: 9 }] }],
    cache: { read: 1500, write: 300 },
    analytics: [{ label: 'Local messages', value: '20 to 30' }],
  },
};

// openQuota waits for the composer and the live file, then opens the overlay with /quota.
const openQuota = async () => {
  await until('the editor', () => screen().includes('│  Ready'), 60_000);
  await sleep(1500); // the live file is read every 500 ms
  type('/quota');
  await sleep(300);
  enter();
};

describe('quota (live file fixture)', () => {
  afterEach(stop);

  it('opens from /quota and shows every section with data; esc closes', async () => {
    start(140, 50, fixture);
    await openQuota();
    await until('the overlay', () => screen().includes('Credits and spend'));
    const shown = screen();
    for (const want of ['Quota', 'OpenAI Codex', 'Plus', 'Plan usage', '5h', '23%', 'Weekly', '91%',
      '12.5', 'Models', 'gpt-6-astra', 'History', 'tokens', 'Analytics', 'read 1.5k', 'Local messages', '20 to 30',
      'Read 5m ago', '↑/↓ choose • enter details • c copy • esc close']) {
      assert.ok(shown.includes(want), `${want} missing\n${shown}`);
    }
    assert.match(shown, /resets in 4h 1[67]m/);
    key('Escape');
    await until('the overlay closes', () => !screen().includes('Credits and spend'));
  });

  it('opens from ctrl+p, drills into a window with enter and goes back with esc', async () => {
    start(140, 50, fixture);
    await until('the editor', () => screen().includes('│  Ready'), 60_000);
    await sleep(1500); // the live file is read every 500 ms
    key('C-p');
    await until('the commands', () => screen().includes('Switch model'));
    type('quota');
    await until('the filter', () => screen().includes('Quota') && !screen().includes('Switch model'));
    enter();
    await until('the overlay', () => screen().includes('Credits and spend'));
    key('Down');
    enter();
    await until('the detail page', () => screen().includes('Resets at') && screen().includes('esc back'));
    key('Escape');
    await until('the list again', () => screen().includes('Credits and spend') && !screen().includes('Resets at'));
    key('Escape');
    await until('closed', () => !screen().includes('Credits and spend'));
  });

  it('keeps sections visible when space is pressed', async () => {
    start(140, 50, fixture);
    await openQuota();
    await until('the overlay', () => screen().includes('gpt-6-astra'));
    type(' ');
    await sleep(200);
    assert.ok(screen().includes('gpt-6-astra'), screen());
    assert.ok(!screen().includes('space fold'), screen());
  });

  it('hides a section the settings turn off', async () => {
    start(140, 50, fixture, (work) => {
      const agent = join(work, '..', 'agent');
      mkdirSync(join(agent, 'piglin'), { recursive: true });
      writeFileSync(join(agent, 'piglin', 'settings.json'), '{"quotaModels":false}');
    });
    await openQuota();
    await until('the overlay', () => screen().includes('Credits and spend'));
    assert.ok(!screen().includes('gpt-6-astra'), screen());
    assert.ok(screen().includes('History'), screen());
  });

  it('does not show another provider\'s quota block without data', async () => {
    start(140, 50, { updatedAt: 1 });
    await until('the editor', () => screen().includes('│  Ready'), 60_000);
    assert.ok(!screen().includes('Plan usage'), screen());
    key('C-p');
    await until('the commands', () => screen().includes('Switch model'));
    type('quota');
    enter();
    await until('the empty overlay', () => screen().includes('No quota data yet'));
    const sentence = "Turn on a provider's fetch in the Quota settings, or install an extension that publishes it.";
    assert.ok(dialogText().includes(sentence), `wrapped sentence missing\n${screen()}`);
    assert.ok(!screen().includes('plugin'), screen());
  });

  it('marks a predicted figure with ~ and drops the mark once the provider counted', async () => {
    const live = (streaming) => writeFileSync(join(dir, 'live.json'),
      JSON.stringify({ updatedAt: Date.now(), streaming }));
    start(140, 50, { updatedAt: 1, streaming: { out: 500, guess: true } });
    const foot = () => rows().findLast((row) => row.trimStart().startsWith('╰─ mode ')) ?? '';
    await until('the predicted figures', () => foot().includes('~500/128k'), 60_000);
    live({ out: 500 });
    await until('the corrected figures', () => foot().includes(' 500/128k') && !foot().includes('~'));
  });
});
