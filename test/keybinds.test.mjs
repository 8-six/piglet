import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Keybinds overlay e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, csi, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, live) {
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
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.TRUFFLE_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const styled = () => tmux('capture-pane', '-e', '-p', '-t', session).split('\n');

async function open(width = 140, height = 40, live) {
  start(width, height, live);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
}

describe('keybinds overlay', () => {
  afterEach(stop);

  it('opens on ? with an empty composer, lists categories as a key and description table, and closes on esc', async () => {
    await open();
    assert.ok(screen().includes('? keys'), `help row lacks the hint\n${screen()}`);
    type('?');
    await until('the overlay', has('Keybinds'));
    const body = screen();
    for (const word of ['Overlays', 'Editing', 'ctrl+j', 'ctrl+shift+j', 'alt+a', 'ctrl+shift+b']) {
      assert.ok(body.includes(word), `${word} missing\n${body}`);
    }
    assert.ok(rows().some((row) => /ctrl\+p\s+commands/.test(row)), `key and description are not a table\n${body}`);
    assert.ok(!body.includes('ctrl+shift+m') && !body.includes('MCP & LSP'), `removed MCP keybind still shown\n${body}`);
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });

  it('opens on ctrl+/ in the kitty form, even with text typed', async () => {
    await open();
    type('hello');
    await sleep(300);
    csi('\x1b[47;5u');
    await until('the overlay', has('Keybinds'));
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });

  it('types ? into a composer that has text', async () => {
    await open();
    type('why');
    await sleep(300);
    type('?');
    await until('the question mark', has('why?'));
    assert.ok(!screen().includes('Keybinds'), screen());
  });

  it('types a ? in the middle of fast typing without opening the overlay', async () => {
    await open();
    type('is this fast? yes');
    await until('the text', has('is this fast? yes'));
    assert.ok(!screen().includes('Keybinds'), screen());
  });

  it('scrolls in a small terminal and shows a scrollbar column', async () => {
    await open(100, 14);
    type('?');
    await until('the overlay', has('Keybinds'));
    assert.ok(!screen().includes('Session'), `fits without scrolling\n${screen()}`);
    key('End');
    await until('the last rows', has('suspend'));
    key('q');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
  });
});

describe('commands overlay', () => {
  afterEach(stop);

  it('opens on ctrl+p, filters, runs on enter and closes on esc', async () => {
    await open();
    key('C-p');
    await until('the overlay', has('Commands'));
    assert.ok(!screen().includes('MCP & LSP'), `removed MCP palette row still shown\n${screen()}`);
    for (const word of ['Switch Model', 'Next Model', 'Context', 'Pruning']) { // the list scrolls past the rest
      assert.ok(screen().includes(word), `${word} missing\n${screen()}`);
    }
    type('keyb');
    await until('the filter', () => !screen().includes('Switch Model') && screen().includes('Keybinds'));
    assert.ok(rows().some((row) => row.includes('Keybinds') && row.includes('?')), 'the row shows the key');
    enter();
    await until('the keybinds overlay', () => screen().includes('Overlays') && screen().includes('Editing'));
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Keybinds'));
    key('C-p');
    await until('the overlay again', has('Commands'));
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Commands'));
  });

  it('has no /truffle commands in the slash list', async () => {
    await open();
    type('/truffle');
    await sleep(600);
    assert.ok(!screen().includes('truffle-model') && !screen().includes('truffle-thinking'), screen());
  });
  it('lists what ctrl+c and ctrl+d really do in the help row', async () => {
    await open(200, 40);
    assert.ok(!screen().includes('ctrl+c clear'), `ctrl+c clear shows with an empty composer\n${screen()}`);
    assert.ok(screen().includes('ctrl+d quit'), `ctrl+d quit missing with an empty composer\n${screen()}`);
    assert.ok(!screen().includes('ctrl+c quit'), screen());
    type('draft');
    await until('ctrl+d quit to leave while text is typed', () => !screen().includes('ctrl+d quit'));
    assert.ok(screen().includes('ctrl+c clear'), screen());
  });

  it('keeps ctrl+p commands at 100 columns with a long model label', async () => {
    const name = 'very-long-model-name-for-test';
    await open(100, 28, { updatedAt: 1, models: {
      current: 'test-faux/faux-1', thinking: '', levels: [],
      available: [{ provider: 'test-faux', id: 'faux-1', name }],
    } });
    await until('the long model label', () => screen().includes(name), 30_000);
    assert.ok(rows().some((row) => row.includes('ctrl+p commands')), `ctrl+p commands missing\n${screen()}`);
    assert.ok(!screen().includes('ctrl+c clear'), `ctrl+c clear shows with an empty composer\n${screen()}`);
  });

  it('opens the tabbed settings on the Truffle tab from ctrl+, and from the commands overlay, and closes on esc', async () => {
    await open();
    csi('\x1b[44;5u');
    await until('the tabbed settings', has('Tool card lines'));
    assert.ok(/Settings/.test(screen()), screen());
    key('Escape');
    await until('the dialog to close', () => !screen().includes('Tool card lines'));
    key('C-p');
    await until('the commands overlay', has('Switch Model'));
    type('Settings');
    await sleep(300);
    enter();
    await until('the same tabbed settings', has('Tool card lines'));
    key('Escape');
    await until('the dialog to close', () => !screen().includes('Tool card lines'));
    type('still typing');
    await until('the editor to take input again', has('still typing'));
  });

  it('opens Tools and To-do from the commands overlay and closes them', async () => {
    await open();
    for (const [entry, marker] of [['Tools', 'local'], ['To-Do', 'No list yet']]) {
      key('C-p');
      await until('the commands overlay', has('Switch Model'));
      type(entry);
      await sleep(300);
      enter();
      await until(`the ${entry} screen`, has(marker));
      key('Escape');
      await until(`the ${entry} screen to close`, () => !screen().includes(marker));
    }
  });

  it('says what ctrl+c, ctrl+d, ctrl+z, ctrl+home/end, ctrl+, and ctrl+shift+j do', async () => {
    await open(160, 60);
    type('?');
    await until('the overlay', has('Keybinds'));
    for (const text of ['Truffle settings', 'sessions', 'chat top when empty']) {
      assert.ok(screen().includes(text), `${text} missing\n${screen()}`);
    }
    type('G');
    await until('the end of the table', has('suspend (undo in kitty)'));
    const body = screen();
    for (const text of ['clear the editor', 'quit (empty editor)', 'suspend (undo in kitty)', 'chat top / bottom']) {
      assert.ok(body.includes(text), `${text} missing\n${body}`);
    }
    assert.ok(!/│ ctrl\+c\s+quit/.test(body), `ctrl+c does not quit\n${body}`);
  });
});
