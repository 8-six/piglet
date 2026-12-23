import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Overlay e2e: drives the built piglin binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, csi, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, stop, dialogText, liveFiles, liveState, overlayOpen, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height) {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const styled = () => tmux('capture-pane', '-e', '-p', '-t', session).split('\n');
// The row painted with a background inside a dialog is the picked one.
const pickedRow = () => styled().findIndex((row) => /│(?:\x1b\[[0-9;:]*m| )*\x1b\[(?:[0-9;:]*;)?48;2;/.test(row));
const settingsFile = () => join(dir, 'agent', 'piglin', 'settings.json');

async function open(width = 140, height = 40) {
  start(width, height);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
}

// The kitty forms the session's flags 7 make a terminal send for each key.
const script = [
  ['down', '\x1b[1;1:1B'], ['up', '\x1b[1;1:1A'], ['pgdn', '\x1b[6;1:1~'],
  ['home', '\x1b[1;1:1H'], ['end', '\x1b[1;1:1F'],
];

const overlays = [
  ['settings', async () => { type('/settings'); await sleep(400); enter(); }, 'Settings', true],
  ['model selector', async () => csi('\x0c'), 'Select model', false],
  ['ctrl+, settings', async () => csi('\x1b[44;5u'), 'Auto-compact', true],
];

// pickedText is the picked row's text: the list may have scrolled under it.
const pickedText = () => rows()[pickedRow()]?.replaceAll(/[│┃]/g, '').trim();

describe('one key script in every overlay', () => {
  afterEach(stop);

  for (const [name, openOverlay, title, moves] of overlays) {
    it(`${name} answers arrows in kitty forms and closes on esc`, async () => {
      await open();
      await openOverlay();
      await until(`the ${name}`, () => screen().includes(title));

      const before = pickedText();
      assert.ok(before, screen());
      csi(script[0][1]);
      if (moves) await until('down moves the pick', () => pickedText() !== before, 5_000);
      csi(script[1][1]);
      await until('up moves it back', () => pickedText() === before, 5_000);
      for (const [, sequence] of script.slice(2)) csi(sequence);
      await sleep(300);
      assert.ok(overlayOpen(), `still open\n${screen()}`);
      csi('\x1b[27;1:1u');
      await until('esc closes', () => !overlayOpen(), 5_000);
    });
  }
});

describe('settings dialog', () => {
  beforeEach(async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
  });
  afterEach(stop);

  it('shows tabs and switches them with tab', async () => {
    await until('tab labels', () => ['General', 'Piglin'].every((label) => screen().includes(label)));
    for (let i = 0; i < 3; i += 1) key('Tab');
    await until('the Piglin tab', () => screen().includes('Tool card lines'), 5_000);
  });

  it('cycles a bool, marks a modified value and resets it', async () => {
    for (let i = 0; i < 3; i += 1) key('Tab'); // General, Display, Images, then Piglin; Pruning comes after it
    await sleep(300);
    await until('piglin rows', has('Git status marks'));
    assert.ok(rows().some((row) => row.includes('Git status marks') && !row.includes(' *')), screen());
    for (let i = 0; i < 2; i += 1) csi('\x1b[1;1:1B');
    await sleep(200);
    csi('\x1b[1;1:1C');
    await until('the value flips', () => rows().some((row) => row.includes('Git status marks') && row.includes('off')));
    assert.ok(rows().some((row) => row.includes('Git status marks *')), screen());
    assert.match(readFileSync(settingsFile(), 'utf8'), /"gitMarks": false/);
    key('C-r');
    await until('reset', () => rows().some((row) => row.includes('Git status marks') && !row.includes(' *') && row.includes('on')));
  });

  it('types a number and rejects a bad one', async () => {
    for (let i = 0; i < 3; i += 1) key('Tab'); // General, Display, Images, then Piglin; Pruning comes after it
    await sleep(300);
    await until('piglin rows', has('Tool card lines'));
    enter();
    type('25');
    await until('the input', () => rows().some((row) => row.includes('Tool card lines') && row.includes('25')));
    enter();
    await until('the value', () => rows().some((row) => row.includes('Tool card lines') && row.includes('25 lines')));
    assert.match(readFileSync(settingsFile(), 'utf8'), /"toolLines": 25/);
    enter();
    type('999');
    enter();
    await until('the error', has('must be a number'));
    key('Escape');
  });

  it('steps a fixed number list on one Right press', async () => {
    for (let i = 0; i < 3; i += 1) key('Tab'); // General, Display, Images, then Piglin
    await sleep(300);
    await until('piglin rows', has('Tool card lines'));
    assert.ok(rows().some((row) => row.includes('Tool card lines') && row.includes('10 lines')), screen());
    csi('\x1b[1;1:1C');
    await until('the next step', () => rows().some((row) => row.includes('Tool card lines') && row.includes('15 lines')));
    assert.match(readFileSync(settingsFile(), 'utf8'), /"toolLines": 15/);
  });

  it('keeps one height and the tab hint on all ten tabs, and wraps the Permissions help', async () => {
    await until('the settings title', () => screen().includes('─ Settings ─'), 20_000);
    await until('the extension settings pages', () => liveFiles().length > 0 &&
      (liveState().settingsTabs?.length ?? 0) >= 7, 30_000);

    const tabs = [
      ['General', 'Auto-compact'], ['Display', 'Show hardware cursor'], ['Images', 'Auto-resize images'],
      ['Piglin', 'Tool card lines'], ['Pruning', 'Repeated calls'], ['Permissions', 'Permission rules'],
      ['Agents', 'Start in mode'], ['Tasks', 'Objective length'],
      ['Claude Code', 'Metered 1M context'], ['Quota', 'OpenKodo'],
    ];

    let height = 0;
    let topRow = 0;

    for (const [i, [name, marker]] of tabs.entries()) {
      await until(`the ${name} tab`, () => screen().includes(marker), 10_000);
      await sleep(150);

      const lines = rows();
      const top = lines.findIndex((row) => /╭─ \S/.test(row));
      const bottom = lines.findIndex((row, r) => r > top && row.includes('╰'));
      assert.ok(top >= 0 && bottom > top, `${name}: no dialog box\n${screen()}`);
      const boxHeight = bottom - top + 1;

      if (i === 0) {
        height = boxHeight;
        topRow = top;
        assert.ok(boxHeight <= lines.length - 4, `${name}: dialog is ${boxHeight} rows tall\n${screen()}`);
        assert.ok(lines[top].includes('─ Settings ─'), `title row moved\n${screen()}`);
      } else {
        assert.equal(boxHeight, height, `${name}: box height\n${screen()}`);
        assert.equal(top, topRow, `${name}: top row\n${screen()}`);
      }

      const help = lines[bottom - 1];
      assert.ok(help.includes('tab tabs'), `${name}: footer lacks the tab hint\n${screen()}`);

      if (name === 'Permissions') {
        const wanted = `Check each tool call against the rules. Saved to ` +
          `${join(dir, 'agent', 'pig-agents', 'permissions.json')}. Rules go in its "permission" map, in pigpen's ` +
          `format: a tool, or a tool with`;
        const compact = (s) => s.replaceAll(/\s+/g, '');
        assert.ok(compact(dialogText()).includes(compact(wanted)),
          `Permissions help is not shown in full\n${screen()}`);
        assert.ok(!dialogText().includes('…'), `Permissions help is cut\n${screen()}`);
      }

      if (i < tabs.length - 1) {
        key('Tab');
      }
    }
  });
});

describe('composer selection', () => {
  beforeEach(async () => open());
  afterEach(stop);

  const text = () => (rows().find((row) => /^\s*[>:]{1,3}\s/.test(row) && row.includes('hello')) ?? '');

  it('replaces a shift-selected word when typing', async () => {
    type('hello world');
    await sleep(300);
    csi('\x1b[1;6D'); // ctrl+shift+left
    await sleep(200);
    type('X');
    await until('replaced', () => screen().includes('hello X') && !screen().includes('world'), 5_000);
    assert.ok(text() !== undefined);
  });

  it('shift+home then backspace deletes the line', async () => {
    type('hello world');
    await sleep(300);
    csi('\x1b[1;2H');
    await sleep(200);
    csi('\x7f');
    await until('deleted', () => !screen().includes('hello world'), 5_000);
  });
});

describe('mouse wheel over an overlay', () => {
  afterEach(stop);

  it('moves the pick with the pointer outside the dialog, with modifier bits set', async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    const before = pickedRow();
    csi('\x1b[<65;2;2M'); // wheel down at the top-left corner, over the chat
    await until('the wheel moves the pick', () => pickedRow() !== before, 5_000);
    const moved = pickedRow();
    csi('\x1b[<69;60;20M'); // wheel down with shift held
    await until('shift wheel moves it too', () => pickedRow() !== moved, 5_000);
    csi('\x1b[<64;60;20M');
    csi('\x1b[<64;60;20M');
    await until('wheel up moves back', () => pickedRow() < moved, 5_000);
  });
});

describe("PiG's lists", () => {
  before(() => open());
  after(stop);

  const command = async (text, title) => {
    type(text);
    await sleep(400);
    enter();
    await until(title, () => overlayOpen() && has(title)(), 10_000);
    await sleep(200);
  };
  const press = (column, row) => {
    type(`\x1b[<0;${column};${row}M`);
    type(`\x1b[<0;${column};${row}m`);
  };
  const picked = () => rows()[pickedRow()] ?? '';

  it('turns the views of the tree with tab and jumps to its ends', async () => {
    for (const text of ['one', 'two']) {
      type(text);
      await sleep(150);
      enter();
      await sleep(1500);
    }
    await command('/tree', 'Session tree');
    key('Tab');
    await until('the next view', has('[no-tools]'), 5_000);
    key('BTab');
    await until('the first view again', () => !has('[no-tools]')(), 5_000);
    key('Home');
    await until('the first row', () => /system|user: one/.test(picked()), 5_000);
    const top = pickedRow();
    key('End');
    await until('the last row', () => pickedRow() > top + 1, 5_000);
  });

  it('closes the tree and the settings on a click outside, but not over a typed filter', async () => {
    press(2, 2);
    await until('the tree to close', () => !overlayOpen(), 5_000);
    await command('/settings', 'Settings');
    type('them');
    await until('the filter', has('> them'));
    press(2, 2);
    await sleep(400);
    assert.ok(overlayOpen(), screen());
    key('Escape');
    await until('no filter', () => !has('> them')(), 5_000);
    await sleep(300);
    press(2, 2);
    await until('the settings to close', () => !overlayOpen(), 5_000);
  });
});
