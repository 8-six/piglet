// Pinned models and the compact help row chip e2e, from live-file fixtures.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, stop, plainIcons } from './tmux.mjs';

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
const settingsFile = () => join(dir, 'agent', 'piglin', 'settings.json');
const press = (name) => tmux('send-keys', '-t', session, name);
const rowText = (text) => rows().find((row) => row.includes(text)) ?? '';

describe('pinned models', () => {
  afterEach(stop);

  it('pins with p, keeps the pin in the settings file, and lists the pinned model first', async () => {
    start(140, 40, models);
    await until('the model on the box', has('faux-1'), 60_000);
    click('faux-1');
    await until('the overlay', has('Select model'));
    assert.ok(!screen().includes('✦') && screen().includes('p pin'), screen());
    press('Down');
    await until('the second row is selected', () => rowText('big ').includes('✧'));
    type('p');
    await until('the star is filled', () => rowText('big ').includes('✦'));
    assert.deepEqual(JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels, ['zeta/big']);
    await until('pinned rows come first', () => rowOf('big ') < rowOf('faux-1'));
    type('p');
    await until('the pin is gone', () => !screen().includes('✦'));
    assert.ok(!JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels?.length);
  });

  it('closes a provider with left and with a click, and remembers it', async () => {
    start(140, 40, models);
    await until('the model on the box', has('faux-1'), 60_000);
    click('faux-1');
    await until('the providers', () => /▾ test-faux +1 /.test(screen()) && /▾ zeta +1 /.test(screen()));
    press('Left');
    await until('the closed provider', () => /▸ test-faux\s+● 1 /.test(screen()));
    click('▾ zeta');
    await until('both closed', () => screen().includes('▸ zeta') && !screen().includes('big '));
    assert.deepEqual(JSON.parse(readFileSync(settingsFile(), 'utf8')).closedProviders, ['test-faux', 'zeta']);
    type('zeta');
    await until('a match in a closed provider', has('big '));
    press('Escape');
    await until('the filter to clear', has('Type to filter'));
    press('Escape');
    await until('the overlay to close', () => !screen().includes('Select model'));
    press('C-l');
    await until('still closed', () => screen().includes('▸ zeta') && screen().includes('▸ test-faux'));
    press('Right');
    await until('the models back', () => screen().includes('▾ test-faux'));
  });

  it('connects a provider from the model overlay', async () => {
    start(140, 40, models);
    await until('the model on the box', has('faux-1'), 60_000);
    press('C-l');
    await until('the overlay', has('Connect or manage providers'));
    press('C-n');
    await until('the providers page', () => screen().includes('─ Providers ─') &&
      screen().includes('Disconnect a provider') && screen().includes('esc back'));
    press('Escape');
    await until('the models again', has('Select model'));
    click('Connect or manage providers');
    await until('the providers page', has('Connect a provider'));
    click('Connect a provider');
    await until("PiG's sign-in", () => /sign-in method|API key/i.test(screen()), 10_000);
    press('Escape');
    await until('esc to close it', () => !/sign-in method/i.test(screen()), 5_000);
    type('/model');
    await sleep(300);
    enter();
    await until("the overlay over PiG's selector", has('Select model'));
    press('C-n');
    await until('the providers page', has('Disconnect a provider'));
    enter();
    await until("PiG's sign-in again", () => /sign-in method/i.test(screen()), 10_000);
    press('Escape');
    await until('esc to close it again', () => !/sign-in method/i.test(screen()), 5_000);
  });

  it('shows pins stored earlier, toggles them with a click on the star and filters with p', async () => {
    start(140, 40, models);
    await until('the model on the box', has('faux-1'), 60_000);
    mkdirSync(dirname(settingsFile()), { recursive: true });
    writeFileSync(settingsFile(), JSON.stringify({ icons: 'none', pinnedModels: ['zeta/big'] }));
    await sleep(1200);
    click('faux-1');
    await until('the overlay', has('Select model'));
    await until('the pinned model on top', () => rowOf('big ') < rowOf('faux-1') && rowText('big ').includes('✦'));
    const row = rowOf('big ');
    const column = rows()[row - 1].indexOf('✦') + 1;
    type(`\x1b[<0;${column};${row}M`);
    type(`\x1b[<0;${column};${row}m`);
    await until('the click unpins', () => !screen().includes('✦'));
    type('z');
    await until('a typed p filters once text is there', () => screen().includes('big ') && !screen().includes('▾ test-faux'));
    type('p');
    assert.ok(!JSON.parse(readFileSync(settingsFile(), 'utf8')).pinnedModels?.length, 'p after text is filter text');
  });
});

describe('context on the box', () => {
  afterEach(stop);

  const usage = { updatedAt: 1, context: { categories: [] } };
  const figure = () => (rows().findLast((row) => row.trimStart().startsWith('mode ')) ?? '').match(/\d+% \S+\/\S+/)?.[0];

  it('opens the Context overlay from the figures on the box and lists it in ctrl+p', async () => {
    start(100, 28, usage);
    await until('the figures', () => figure() !== undefined, 60_000);
    assert.ok(rows().every((row) => row.length <= 100), 'no overflow');
    click(figure());
    await until('the overlay', has('No context data yet'));
    press('Escape');
    await until('the overlay closes', () => !screen().includes('No context data yet'));
    key('C-p');
    await until('the commands', has('Switch model'));
    type('context');
    enter();
    await until('the overlay from ctrl+p', has('No context data yet'));
  });

  it('keeps every row inside 80 columns', async () => {
    start(80, 24, usage);
    await until('the figures', () => figure() !== undefined, 60_000);
    assert.ok(rows().every((row) => row.trimEnd().length <= 80), screen());
  });
});
