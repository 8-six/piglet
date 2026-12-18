// Pruning e2e: the sidebar line, the Pruning section of the Context overlay, the ctrl+p entries and the Pruning page of
// /settings, from a live-file fixture.
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, makeLive) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  writeFileSync(join(dir, 'live.json'), JSON.stringify(makeLive(dir)));
  env.TRUFFLE_LIVE_FILE = join(dir, 'live.json');
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

const pruneFile = () => join(dir, 'prune.json');
const stored = () => JSON.parse(readFileSync(pruneFile(), 'utf8'));

const live = (at) => ({
  updatedAt: 1,
  prune: {
    enabled: true, requests: 12, profile: { name: 'anthropic', ttlSeconds: 300 },
    cache: { state: 'warm', lastResponseAt: Date.now() - 90_000 },
    applied: { results: { duplicate: 4 }, lastRequest: 2100, tokens: 18400, byKind: { duplicate: 12000, failed: 6400 } },
    pending: { results: 3, tokens: 900 },
    decision: { apply: false, warm: true, reason: 'waiting for the cache to cool' },
    cap: { enabled: true, active: true, maxTokens: 350000, used: 210000, percent: 60 },
    compress: { enabled: false, results: 0 },
    pruned: [
      { id: 'call-old', tool: 'read', target: 'src/old.go', kind: 'superseded', turn: 1, tokens: 4200 },
      { id: 'call-new', tool: 'bash', kind: 'duplicate', turn: 2, tokens: 300 },
    ],
  },
  settingsTabs: [{
    id: 'pig-prune', title: 'Pruning', order: 10, file: join(at, 'prune.json'), note: 'Saved to the file.',
    groups: [
      {
        title: 'Pruning',
        fields: [
          { key: 'enabled', label: 'Prune results', help: 'Replace stale tool output.', type: 'bool', default: true },
          { key: 'gate.minTokens', label: 'Minimum saving', help: 'Tokens a batch must save.', type: 'int', min: 1, max: 100, step: 5, default: 10 },
          { key: 'protect.tools', label: 'Protected tools', help: 'Never pruned.', type: 'list', default: [] },
        ],
      },
    ],
  }],
});

describe('pruning (live file fixture)', () => {
  afterEach(stop);

  it('shows a compact line in the sidebar context block', async () => {
    start(140, 50, live);
    await until('the prune line', () => screen().includes('Prune saved 2.1k'), 60_000);
    assert.ok(screen().includes('800 pending') || screen().includes('900 pending'), screen());
  });

  it('opens the context overlay on the Pruning section from ctrl+p', async () => {
    start(140, 50, live);
    await until('the prune line', () => screen().includes('Prune saved'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('pruning');
    await until('the filter', () => screen().includes('Pruning') && !screen().includes('Switch Model'));
    enter();
    await until('the section', () => screen().includes('18.4k tokens over 12 requests'));
    for (const want of ['Repeated calls', 'Failed calls', '3 results', 'waiting for the cache to cool', '210k/350k', '60%']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
    assert.match(screen(), /warm · 1m 3\ds old|warm · 1m \d\ds old|warm · 1m 5\ds old/);
    assert.ok(screen().includes('esc close'), 'the shared footer');
    key('Escape');
    await until('closed', () => !screen().includes('18.4k tokens over 12 requests'));
  });

  it('lists the pruned results newest first and restores one with enter', async () => {
    start(140, 50, live);
    await until('the prune line', () => screen().includes('Prune saved'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('pruned results');
    await until('the entry', () => screen().includes('Pruned Results') && !screen().includes('Switch Model'));
    enter();
    await until('the overlay', () => screen().includes('turn 1 read src/old.go'));
    assert.ok(rowOf('turn 2 bash') < rowOf('turn 1 read'), `newest first\n${screen()}`);
    for (const want of ['4.2k', 'superseded', 'enter restore', 'esc close']) assert.ok(screen().includes(want), `${want}\n${screen()}`);
    key('Down');
    enter();
    await until('the overlay closes', () => !screen().includes('turn 1 read src/old.go'));
    type('still typing');
    await until('the composer takes text', has('still typing'));
  });

  it('lists the silent prune actions and runs one without opening anything', async () => {
    start(140, 50, live);
    await until('the prune line', () => screen().includes('Prune saved'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('prune');
    await until('the actions', () => ['Prune Now', 'Prune On', 'Prune Off'].every((title) => screen().includes(title)));
    key('Down');
    key('Down');
    enter();
    await until('the list closes', () => !screen().includes('Prune Now'), 10_000);
    await sleep(800);
    assert.ok(!screen().includes('╭'), `nothing else opened\n${screen()}`);
    type('still typing');
    await until('the composer takes text', has('still typing'));
  });

  it('draws the Pruning page after Truffle and writes its fields to the file', async () => {
    start(140, 50, live);
    await until('the prune line', () => screen().includes('Prune saved'), 60_000);
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    tmux('send-keys', '-t', session, '-l', '\x1b[Z');
    await until('the Pruning page', () => ['Prune results', 'Minimum saving', 'Protected tools', 'Replace stale tool output.'].every(has_));

    enter();
    await until('the switch flips', () => existsSync(pruneFile()) && stored().enabled === false);

    key('Down');
    enter();
    type('4');
    type('0');
    await sleep(200);
    enter();
    await until('the number is written', () => stored().gate?.minTokens === 40);

    key('Down');
    enter();
    await sleep(200);
    type('read, grep');
    enter();
    await until('the list is an array', () => JSON.stringify(stored().protect?.tools) === '["read","grep"]');

    key('C-r');
    await until('the list resets', () => stored().protect === undefined);
    assert.equal(stored().gate.minTokens, 40);
  });
});

function has_(text) { return screen().includes(text); }
