// Quota e2e: the Quota overlay, the sidebar block and the live sidebar figures, from live-file fixtures.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, dialogText, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, live, prepare) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (prepare) prepare(join(dir, 'work'));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.TRUFFLE_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

import { afterEach, describe, it } from 'node:test';

const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
// The chip ends each window with the time to its reset (quotaChipResets, on by default).
const chip = /5h 23% ↻4h ● Weekly 91% ↻[23]d/;
const chipRow = () => rows().findIndex((line) => chip.test(line)) + 1;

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

describe('quota (live file fixture)', () => {
  afterEach(stop);

  it('shows the quota event in the help row', async () => {
    start(140, 50, fixture);
    await until('the quota chip', () => chip.test(screen()), 60_000);
    const row = chipRow();
    assert.ok(rows()[row - 1].includes('commands'), screen());
    assert.ok(!rows()[row - 1].includes('reset'), screen());
    assert.ok(!screen().includes('Plan usage'), screen());
    const before = colored()[row - 1];
    assert.match(before, /\x1b\[38;2;234;127;129mWeekly 91%/, 'the highest window uses the dark theme error colour');
    const column = rows()[row - 1].indexOf('Weekly 91%') + 1;
    type(`\x1b[<35;${column};${row}M`);
    await until('the quota hover colour', () => colored()[row - 1] !== before);
    assert.doesNotMatch(colored()[row - 1], /\x1b\[38;2;234;127;129mWeekly 91%/);
    type('\x1b[<35;2;2M');
    await until('the quota colour returns', () => colored()[row - 1] === before);
  });

  it('uses the warning and critical colours at their thresholds', async () => {
    for (const [used, colour] of [[69, null], [70, '205;154;34'], [90, '234;127;129']]) {
      const live = structuredClone(fixture);
      live.quota.windows[1].used = used;
      start(140, 50, live);
      const text = `Weekly ${used}%`;
      await until(`the ${used}% window`, () => screen().includes(`● ${text} ↻`), 60_000);
      const row = colored()[rowOf(text) - 1];
      if (colour) {
        assert.ok(row.includes(`38;2;${colour}m${text}`), row);
      } else {
        assert.doesNotMatch(row, /38;2;(?:205;154;34|234;127;129)mWeekly 69%/);
      }
      stop();
    }
  });

  it('opens on a click on the plan rows and shows every section with data; esc closes', async () => {
    start(140, 50, fixture);
    await until('the quota chip', () => screen().includes('5h 23%'), 60_000);
    click('5h 23%');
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
    await until('the quota chip', () => screen().includes('5h 23%'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('quota');
    await until('the filter', () => screen().includes('Quota') && !screen().includes('Switch Model'));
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
    await until('the quota chip', () => screen().includes('5h 23%'), 60_000);
    click('5h 23%');
    await until('the overlay', () => screen().includes('gpt-6-astra'));
    type(' ');
    await sleep(200);
    assert.ok(screen().includes('gpt-6-astra'), screen());
    assert.ok(!screen().includes('space fold'), screen());
  });

  it('hides a section the settings turn off', async () => {
    start(140, 50, fixture, (work) => {
      const agent = join(work, '..', 'agent');
      mkdirSync(join(agent, 'truffle'), { recursive: true });
      writeFileSync(join(agent, 'truffle', 'settings.json'), '{"quotaModels":false}');
    });
    await until('the quota chip', () => screen().includes('5h 23%'), 60_000);
    click('5h 23%');
    await until('the overlay', () => screen().includes('Credits and spend'));
    assert.ok(!screen().includes('gpt-6-astra'), screen());
    assert.ok(screen().includes('History'), screen());
  });

  it('opens from the help row in compact mode', async () => {
    start(100, 28, fixture);
    await until('the compact header', () => rows().slice(0, 3).some((row) => row.includes('TRUFFLE')), 60_000);
    await until('the chip', () => screen().includes('5h 23%'));
    click('5h 23%');
    await until('the overlay', () => screen().includes('Credits and spend'));
  });

  it('does not show another provider\'s quota block without data', async () => {
    start(140, 50, { updatedAt: 1 });
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    assert.ok(!screen().includes('Plan usage'), screen());
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('quota');
    enter();
    await until('the empty overlay', () => screen().includes('No quota data yet'));
    const sentence = "Turn on a provider's fetch in the Truffle settings, or install an extension that publishes it.";
    assert.ok(dialogText().includes(sentence), `wrapped sentence missing\n${screen()}`);
    assert.ok(!screen().includes('plugin'), screen());
  });

  it('marks a predicted figure with ~ and drops the mark once the provider counted', async () => {
    const live = (streaming) => writeFileSync(join(dir, 'live.json'),
      JSON.stringify({ updatedAt: Date.now(), streaming }));
    start(140, 50, { updatedAt: 1, streaming: { out: 500, speed: 42, guess: true } });
    await until('the predicted figures', () => screen().includes('~42 tok/s'), 60_000);
    live({ out: 500, speed: 42 });
    await until('the corrected figures', () => screen().includes('42 tok/s') && !screen().includes('~42'));
  });
});
