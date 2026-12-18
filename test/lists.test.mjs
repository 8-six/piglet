// Lists and scrollbars e2e: drives the built truffle binary in tmux with PiG's faux provider.

import assert from 'node:assert/strict';
import { after, afterEach, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, csi, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, { settings, live } = {}) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (settings) {
    mkdirSync(join(dir, 'agent', 'truffle'));
    writeFileSync(join(dir, 'agent', 'truffle', 'settings.json'), JSON.stringify(settings));
  }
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

const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const strip = (row) => row.replace(/\x1b\[[0-9;:]*[A-Za-z]/g, '');
const open = async (options) => {
  start(140, 40, options);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
};
// Clicks the last row that shows text: the help row sits under PiG's own footer, which shows the model too.
const click = (text) => {
  const row = rows().findLastIndex((line) => line.includes(text)) + 1;
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};
// The highlighted row of the open dialog: the one painted on a background.
const highlighted = () => {
  const row = colored().find((line) => line.includes('│') && line.includes('48;2;'));
  return row ? strip(row).replace(/[│\s]+/g, ' ').trim().replace(/^[▸ ]+/, '').replace(/^[★☆] /, '') : '';
};

const count = 200;
const catalog = {
  models: {
    current: 'test-faux/faux-1', thinking: 'high', levels: ['off', 'low', 'high'],
    available: Array.from({ length: count }, (_, i) => ({
      provider: 'prov', id: `m${String(i).padStart(3, '0')}`, name: `Model ${String(i).padStart(3, '0')} ${'long-name-'.repeat(4)}`,
    })),
  },
};

describe('list navigation', () => {
  afterEach(stop);

  it('moves exactly one row per key, wraps at both ends and never loops', async () => {
    await open({ live: catalog });
    click('faux-1');
    await until('the overlay', has('Select model'));
    await until('the first row', () => highlighted().startsWith('Model 000'));
    tmux('send-keys', '-t', session, ...Array(300).fill('Down'));
    await until('300 downs from the top', () => highlighted().startsWith('Model 100'));
    await sleep(1000);
    assert.ok(highlighted().startsWith('Model 100'), `the highlight moved on its own\n${highlighted()}`);
    tmux('send-keys', '-t', session, ...Array(100).fill('Up'));
    await until('back at the top', () => highlighted().startsWith('Model 000'));
    key('Up');
    await until('up at the top wraps to the last', () => highlighted().startsWith(`Model ${count - 1}`));
    await sleep(1000);
    assert.ok(highlighted().startsWith(`Model ${count - 1}`), highlighted());
    key('Down');
    await until('down at the end wraps to the first', () => highlighted().startsWith('Model 000'));
  });

  it('keeps the scrollbar thumb in the dialog and the highlight in view while scrolling', async () => {
    await open({ live: catalog });
    click('faux-1');
    await until('the overlay', has('Select model'));
    tmux('send-keys', '-t', session, ...Array(60).fill('Down'));
    await until('row 60', () => highlighted().startsWith('Model 060'));
    const frame = rows().filter((row) => row.includes('│'));
    assert.ok(frame.some((row) => row.includes('┃')), `no thumb in the dialog\n${frame.join('\n')}`);
  });
});

describe('sidebar scrollbar', () => {
  afterEach(stop);

  const live = {
    updatedAt: 1,
    mcps: Array.from({ length: 8 }, (_, i) => ({ name: `mcp${i}`, tools: 4 })),
    skills: Array.from({ length: 25 }, (_, i) => `skill${i}`),
  };

  it('draws one thumb column at the right edge beside the scrolling content only, and no track at rest', async () => {
    await open({ live });
    await until('the skills', has('skill0'), 60_000);
    const thumbs = () => rows().map((row, i) => ({ i, at: [...row].indexOf('┃') })).filter((cell) => cell.at >= 0);
    await until('a thumb', () => thumbs().length > 0);
    const columns = new Set(thumbs().map((cell) => cell.at));
    assert.equal(columns.size, 1, `the thumb moves between columns: ${[...columns]}`);
    assert.ok([...columns][0] >= 138, `the thumb is not at the right edge: ${[...columns]}`);
    assert.ok(thumbs()[0].i >= rowOf('CONTEXT') - 3, 'the thumb starts above the content');
    assert.ok(!rows().some((row) => row.includes('│') && row.slice(120).includes('│') && !row.includes('╭')),
      'a track is drawn at rest');
  });

  it('keeps the sidebar scrollbar visible while it has focus and leaves focus on esc', async () => {
    await open({ live });
    const thumbColumn = () => rows().map((row) => [...row].indexOf('┃')).find((at) => at >= 130);
    await until('the sidebar thumb', () => thumbColumn() >= 0, 60_000);
    const column = thumbColumn();
    const track = () => rows().filter((row) => [...row][column] === '│').length;
    assert.equal(track(), 0, `a track shows at rest\n${screen()}`);

    csi('\x1b[115;6u');
    await until('the focused sidebar scrollbar', () => track() > 0, 5_000);
    key('End');
    await until('the last skill', has('skill24'));
    await sleep(3000);
    assert.ok(track() > 0, `the focused sidebar hid its scrollbar\n${screen()}`);

    key('Escape');
    await until('the scrollbar to hide after leaving focus', () => track() === 0);
    type('?');
    await until('the keybinds overlay', has('Keybinds'));
    type('G');
    await until('the focus key in the table', () => screen().includes('ctrl+shift+s'));
    assert.ok(screen().includes('focus the sidebar'), screen());
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });
});
