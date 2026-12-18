import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Editor e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height) {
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
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const pane = (row) => row.slice(0, 100);
const promptRows = () => rows().map(pane).filter((row) => row.includes('::: ') && row.replace(/[:\s]/g, '') !== '');
const padRows = () => rows().map(pane).filter((row) => row.trim() === ':::');
const editorTop = () => rows().findIndex((row) => row.includes(' > '));

describe('editor', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('shows a Crush placeholder while empty', () => {
    assert.match(screen(), /Ready!|Ready\.\.\.|Ready\?|Ready for instructions/);
    assert.ok(editorTop() >= 0, `no ' > ' prompt\n${screen()}`);
  });

  it('fills its default height with ::: rows below the prompt', () => {
    const top = editorTop();
    assert.equal(pane(rows()[top + 1]).trim(), ':::', screen());
    assert.equal(pane(rows()[top + 2]).trim(), ':::', screen());
    assert.equal(padRows().length, 2, screen());
  });

  it('has exactly three text rows, then the blank margin, then the help bar', () => {
    const top = editorTop();
    assert.equal(pane(rows()[top + 3]).trim(), '', screen());
    assert.ok(rows()[top + 5].includes('ctrl+j newline'), screen());
    assert.equal(rows().slice(top - 1, top).map(pane).join('').trim(), '', 'no chip row without chips');
  });

  it('paints the ::: rows in the TextSubtle colour', () => {
    const colored = tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
    const pad = colored.find((row) => row.includes(':::'));
    assert.ok(pad.includes('38;2;126;136;142m::: '), `the ::: rows are not TextSubtle\n${JSON.stringify(pad)}`);
  });

  it('lists ctrl+j newline in the help bar and no refresh icon anywhere', () => {
    assert.match(screen(), /ctrl\+j newline/);
    assert.ok(!screen().includes('\u21bb'), `found a refresh icon\n${screen()}`);
  });

  it('ctrl+j adds a ::: row and the editor grows', async () => {
    assert.equal(promptRows().length, 0);
    const helpBefore = rowOf('ctrl+j newline');
    const topBefore = editorTop();
    type('one');
    key('C-j');
    type('two');
    await until('a ::: row', () => promptRows().some((row) => row.includes('two')));
    for (const word of ['three', 'four', 'five']) {
      key('C-j');
      type(word);
    }
    await until('four ::: rows', () => promptRows().length >= 4);
    assert.ok(editorTop() < topBefore, `editor did not grow\n${screen()}`);
    assert.equal(rowOf('ctrl+j newline'), helpBefore, 'help bar moved');
  });

  it('shift+enter also inserts a newline', async () => {
    key('C-u');
    await sleep(200);
    tmux('send-keys', '-t', session, '-l', '\x1b[13;2u');
    type('x');
    await sleep(500);
    assert.ok(rows().some((row) => row.includes('::: x')), screen());
  });

  it('inserts a newline for the kitty forms of shift+enter and ctrl+j', async () => {
    for (const sequence of ['\x1b[13;2:1u', '\x1b[106;5u']) {
      key('C-u');
      await sleep(200);
      tmux('send-keys', '-t', session, '-l', sequence);
      type('y');
      await sleep(500);
      assert.ok(rows().some((row) => row.includes('::: y')), `${JSON.stringify(sequence)}\n${screen()}`);
    }
  });
});

describe('overlay shortcuts', () => {
  beforeEach(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  afterEach(stop);

  const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);

  for (const [name, sequence, title] of [
    ['ctrl+comma opens the tabbed settings on the Truffle tab', '\x1b[44;5u', 'Tool card lines'],
    ['ctrl+shift+j opens the session list', '\x1b[106;6u', 'Sessions'],
  ]) {
    it(name, async () => {
      csi(sequence);
      await until(title, () => screen().includes(title) && screen().includes('╭'));
      key('Escape');
      await until('closed', () => !screen().includes('╭'));
    });
  }

  it('does not open an overlay on the removed ctrl+shift+m shortcut', async () => {
    csi('\x1b[109;6u');
    await sleep(500);
    assert.ok(!screen().includes('MCP & LSP'), screen());
    assert.ok(!screen().includes('╭'), screen());
  });

  it('keeps ctrl+k and ctrl+h from opening anything and ctrl+j a newline', async () => {
    type('abc');
    csi('\x1b[107;5u');
    csi('\x1b[104;5u');
    await sleep(800);
    assert.ok(!screen().includes('╭'), screen());
    csi('\x1b[106;5u');
    type('d');
    await until('a newline', () => rows().some((row) => row.includes('::: d')));
  });

  it('lists only the main hints in the help bar', () => {
    const help = rows().find((row) => row.includes('ctrl+j newline'));
    assert.ok(!/ctrl\+shift|ctrl\+,|settings/.test(help), help);
  });
});

describe('autocomplete', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('draws the slash list above the prompt without moving the editor or the help bar', async () => {
    const promptRow = editorTop();
    const helpRow = rowOf('ctrl+j newline');
    type('/');
    await until('the command list', () => rowOf('(1/') > 0 || rowOf('settings') > 0);
    const list = rowOf('settings') - 1;
    assert.ok(list < editorTop() && list >= 0, screen());
    assert.equal(editorTop(), promptRow, screen());
    assert.equal(rowOf('ctrl+j newline') - 1, helpRow - 1, screen());
    assert.ok(rows().slice(editorTop() + 1).every((row) => !row.includes('settings')), screen());
    assert.ok(rows().slice(editorTop() - 9, editorTop()).filter((row) => /^\s+[→ ] ?\s*\w/.test(row)).length <= 9);
  });
});

describe('editing keys', () => {
  beforeEach(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  afterEach(stop);

  const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);
  const text = () => (rows().find((row) => row.includes(' > ')) ?? '').replace(/^\s*>\s?/, '').trimEnd();

  const cases = [
    ['ctrl+backspace deletes the word before the cursor', '\x1b[127;5u', 'foo bar.baz'],
    ['ctrl+backspace with an event type', '\x1b[127;5:1u', 'foo bar.baz'],
    ['alt+backspace stays PiG\'s', '\x1b\x7f', 'foo bar.baz'],
    ['ctrl+w stays PiG\'s', '\x17', 'foo bar.baz'],
    ['alt+left moves a word left (PiG)', '\x1b[1;3D', 'foo bar.baz Xqux'],
    ['ctrl+left moves a word left (PiG)', '\x1b[1;5D', 'foo bar.baz Xqux'],
    ['home moves to the start (PiG)', '\x1b[H', 'Xfoo bar.baz qux'],
    ['ctrl+home moves to the start of the text', '\x1b[1;5H', 'Xfoo bar.baz qux'],
  ];

  for (const [name, sequence, want] of cases) {
    it(name, async () => {
      type('foo bar.baz qux');
      await until('the text', () => text() === 'foo bar.baz qux');
      csi(sequence);
      if (want.includes('X')) type('X');
      await until(name, () => text() === want, 5_000);
    });
  }

  it('ctrl+delete and ctrl+end work from the start of the text', async () => {
    type('foo bar');
    await until('the text', () => text() === 'foo bar');
    csi('\x1b[1;5H');
    await sleep(500);
    csi('\x1b[3;5~');
    await until('the first word gone', () => text() === ' bar');
    await sleep(500);
    csi('\x1b[1;5F');
    await sleep(500);
    type('!');
    await until('the cursor at the end', () => text() === ' bar!');
  });

  it('ctrl+z undoes in kitty and ctrl+shift+z redoes', async () => {
    type('one');
    await sleep(300);
    key('C-u');
    await until('cleared', () => text() === '' || text().startsWith('Ready'));
    csi('\x1b[122;5u');
    await until('undone', () => text() === 'one');
    csi('\x1b[122;6u');
    await until('redone', () => text() === '' || text().startsWith('Ready'));
  });

  it('ctrl+u right after Escape on a completion popup clears the composer', async () => {
    type('/pr');
    await until('the completion popup', () => rows().some((row) => row.includes('prune')), 5_000);
    tmux('send-keys', '-t', session, 'Escape');
    tmux('send-keys', '-t', session, 'C-u');
    await until('the composer empty', () => text() === '' || text().startsWith('Ready'), 5_000);
    await until('the popup closed', () => !rows().some((row) => row.includes('prune')), 5_000);
  });
});

describe('editing keys in an overlay input', () => {
  beforeEach(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
    type('/settings');
    await sleep(500);
    enter();
    await until('the settings', has('Type to filter'));
  });
  afterEach(stop);

  const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);
  const query = () => (rows().find((row) => /│ > /.test(row)) ?? '').replace(/^.*?│ > /, '').replace(/│.*$/, '').trim();

  for (const [name, sequence, want] of [
    ['alt+left moves a word in the filter', '\x1b[1;3D', 'foo bar.baz Xqux'],
    ['ctrl+left moves a word in the filter', '\x1b[1;5D', 'foo bar.baz Xqux'],
    ['home moves to the start of the filter', '\x1b[H', 'Xfoo bar.baz qux'],
    ['ctrl+a moves to the start of the filter', '\x01', 'Xfoo bar.baz qux'],
    ['ctrl+w deletes a word in the filter', '\x17', 'foo bar.baz X'],
    ['alt+backspace deletes a word in the filter', '\x1b\x7f', 'foo bar.baz X'],
  ]) {
    it(name, async () => {
      type('foo bar.baz qux');
      await until('the query', () => query().startsWith('foo bar.baz qux'));
      csi(sequence);
      type('X');
      await until(name, () => query().replace(/\s+$/, '') === want, 5_000);
    });
  }
});
