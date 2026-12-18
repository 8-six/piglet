// Pinned models and the compact help row chip e2e, from live-file fixtures.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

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

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

const models = {
  updatedAt: 1,
  models: {
    current: 'test-faux/faux-1', thinking: 'high', levels: ['off', 'low', 'high'],
    available: [
      { provider: 'test-faux', id: 'faux-1', name: 'faux-1' },
      { provider: 'zeta', id: 'big', name: 'Zeta Big' },
    ],
  },
};
const settingsFile = () => join(dir, 'agent', 'truffle', 'settings.json');
const press = (name) => tmux('send-keys', '-t', session, name);
const rowText = (text) => rows().find((row) => row.includes(text)) ?? '';

describe('pinned models', () => {
  afterEach(stop);

  it('pins with p, keeps the pin in the settings file, and lists the pinned model first', async () => {
    start(140, 40, models);
    await until('the help row', has('faux-1'), 60_000);
    click('faux-1');
    await until('the overlay', has('Select model'));
    assert.ok(!screen().includes('★') && screen().includes('p pin'), screen());
    press('Down');
    await until('the second row is selected', () => rowText('Zeta Big').includes('☆'));
    type('p');
    await until('the star is filled', () => rowText('Zeta Big').includes('★'));
    assert.deepEqual(JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels, ['zeta/big']);
    await until('pinned rows come first', () => rowOf('Zeta Big') < rowOf('faux-1'));
    type('p');
    await until('the pin is gone', () => !screen().includes('★'));
    assert.ok(!JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels?.length);
  });

  it('shows pins stored earlier, toggles them with a click on the star and filters with p', async () => {
    start(140, 40, models);
    await until('the help row', has('faux-1'), 60_000);
    mkdirSync(dirname(settingsFile()), { recursive: true });
    writeFileSync(settingsFile(), JSON.stringify({ pinnedModels: ['zeta/big'] }));
    await sleep(1200);
    click('faux-1');
    await until('the overlay', has('Select model'));
    await until('the pinned model on top', () => rowOf('Zeta Big') < rowOf('faux-1') && rowText('Zeta Big').includes('★'));
    const row = rowOf('Zeta Big');
    const column = rows()[row - 1].indexOf('★') + 1;
    type(`\x1b[<0;${column};${row}M`);
    type(`\x1b[<0;${column};${row}m`);
    await until('the click unpins', () => !screen().includes('★'));
    type('z');
    await until('a typed p filters once text is there', () => screen().includes('Zeta Big') && !screen().includes('test-faux ─'));
    type('p');
    assert.ok(!JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels?.length, 'p after text is filter text');
  });
});

describe('compact mode ctx chip', () => {
  afterEach(stop);

  const usage = { updatedAt: 1, context: { categories: [] } };

  it('opens the Context overlay from the help row and lists it in ctrl+p', async () => {
    start(100, 28, usage);
    await until('the compact header', () => rows().slice(0, 3).some((row) => row.includes('TRUFFLE')), 60_000);
    await until('the chip', () => /ctx \S+\/\S+/.test(screen()));
    const chip = screen().match(/ctx \S+\/\S+/)[0];
    assert.ok(rows().every((row) => row.length <= 100), 'no overflow');
    click(chip);
    await until('the overlay', has('No context data yet'));
    press('Escape');
    await until('the overlay closes', () => !screen().includes('No context data yet'));
    key('C-p');
    await until('the commands', has('Switch Model'));
    type('context');
    enter();
    await until('the overlay from ctrl+p', has('No context data yet'));
  });

  it('keeps the help row inside 80 columns', async () => {
    start(80, 24, usage);
    await until('the chip', () => /ctx \S+\/\S+/.test(screen()), 60_000);
    assert.ok(rows().every((row) => row.trimEnd().length <= 80), screen());
  });
});
