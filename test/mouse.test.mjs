// Mouse e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, primary, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, settings = { theme: 'dark' }) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ defaultProjectTrust: 'always', ...settings }));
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

// The dark theme's selection band: selectedBg = blueBg, as "r;g;b" for capture-pane -e.
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const sgr = (code, column, row, end = 'M') => type(`\x1b[<${code};${column};${row}${end}`);
const wheel = (up, column, row) => sgr(up ? 64 : 65, column, row);

// The text painted on the primary background in a row, joined.
const selBg = '33;59;73';
const highlighted = (row) => [...row.matchAll(new RegExp(`48;2;${selBg}[;0-9]*m([^\\x1b]*)`, 'g'))].map((m) => m[1]).join('');
const highlightedText = () => colored().map(highlighted).filter(Boolean).join('\n');

// Drags across `length` cells of row (1-based) from 0-based `column`, then lets go.
async function drag(column, row, length) {
  sgr(0, column + 1, row);
  await sleep(60);
  for (let i = 1; i < length; i += 1) sgr(32, column + 1 + i, row);
  await sleep(60);
  sgr(0, column + length, row, 'm');
}

async function doubleClick(column, row) {
  for (let i = 0; i < 2; i += 1) {
    sgr(0, column + 1, row);
    sgr(0, column + 1, row, 'm');
  }
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

describe('mouse', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('drags to select and highlight chat text, and toasts the copy', async () => {
    await submit('reply with exactly: hello-top');
    await until('the answer', () => rows().filter((row) => row.includes('hello-top')).length >= 2);
    const row = rows().findLastIndex((line) => line.includes('hello-top')) + 1;
    const column = rows()[row - 1].indexOf('hello-top');
    await drag(column, row, 'hello-top'.length);
    await until('the highlight', () => highlightedText() !== '');
    assert.equal(highlightedText(), 'hello-top');
    await until('the toast', has('Copied to clipboard'));
    assert.ok(screen().includes('✓ Copied to clipboard'), 'the toast carries the success icon');
  });

  it('highlights a word on double click', async () => {
    const row = rows().findLastIndex((line) => line.includes('hello-top')) + 1;
    const column = rows()[row - 1].indexOf('hello-top') + 2;
    sgr(0, 1, 1);
    sgr(0, 1, 1, 'm');
    await sleep(500);
    await doubleClick(column, row);
    await until('the word', () => highlightedText() === 'hello-top');
  });

  it('selects a line on triple click', async () => {
    const row = rows().findLastIndex((line) => line.includes('reply with exactly: hello-top')) + 1;
    await sleep(500);
    for (let i = 0; i < 3; i += 1) {
      sgr(0, 8, row);
      sgr(0, 8, row, 'm');
    }
    await until('the line', () => highlightedText().includes('reply with exactly: hello-top'));
  });

  it('selects in the sidebar and stays out of the chat', async () => {
    const sidebarStart = 140 - 40;
    const line = rows().findIndex((text) => /\S{4}/.test(text.slice(sidebarStart + 2)) && !text.slice(sidebarStart).includes('█'));
    assert.ok(line >= 0, screen());
    const slice = rows()[line].slice(sidebarStart + 2);
    const word = slice.match(/\S{4,}/)[0];
    const column = sidebarStart + 2 + slice.indexOf(word);
    await drag(column, line + 1, word.length);
    await until('the sidebar highlight', () => highlightedText() === word);
    assert.ok(!screen().includes('╭'), 'no dialog opened');
  });

  it('never types a mouse report into the editor', async () => {
    sgr(0, 5, 5);
    sgr(0, 5, 5, 'm');
    sgr(35, 30, 20);
    await sleep(300);
    assert.ok(!/\[<\d+;\d+;\d+[Mm]/.test(screen()), screen());
    assert.ok(!screen().includes('[<'), screen());
  });

  it('expands a tool card on click and shifts its colour on hover', async () => {
    await submit('Run: bash long output');
    await until('the header', () => /✓ Bash .*seq 1 30 · ok in/.test(screen()), 30_000);
    const row = rows().findIndex((line) => line.includes('✓ Bash')) + 1;
    const column = rows()[row - 1].indexOf('Bash');
    const before = colored()[row - 1];
    sgr(35, column + 1, row);
    await until('the hover colour', () => colored()[row - 1] !== before);
    sgr(0, column + 1, row);
    sgr(0, column + 1, row, 'm');
    await until('the body cut to ten rows', has('… 20 more lines · space to expand'));
    await sleep(500); // past the double-click window, so this is a second single click
    sgr(0, column + 1, row);
    sgr(0, column + 1, row, 'm');
    await until('the card to expand', () => !screen().includes('more lines'));
    assert.ok(rows().some((line) => /^\s*│\s+30\s*$/.test(line.slice(0, 98))), `line 30 is visible\n${rows().map((line) => line.slice(0, 108)).join("\n")}`);
  });

  it('shifts the colour of the model in the help row on hover', async () => {
    await until('the help row, after the copy notice', () => rowOf('ctrl+d quit') > 0, 30_000);
    const row = rowOf('ctrl+d quit');
    assert.ok(row > 0, screen());
    const column = rows()[row - 1].lastIndexOf('Test Faux');
    const before = colored()[row - 1];
    sgr(35, column + 3, row);
    await until('the hover colour', () => colored()[row - 1] !== before);
    sgr(35, 2, 2);
    await until('the colour to go back', () => colored()[row - 1] === before);
  });

  it('scrolls the chat with the wheel', async () => {
    for (let i = 0; i < 3; i += 1) {
      await submit(`reply with exactly: filler-${i}`);
      await until(`filler ${i}`, () => rows().filter((row) => row.includes(`filler-${i}`)).length >= 2);
    }
    await until('the newest message', has('filler-2'));
    assert.ok(!has('hello-top')(), 'the oldest message starts out of view');
    for (let i = 0; i < 40 && !has('hello-top')(); i += 1) {
      wheel(true, 20, 10);
      await sleep(40);
    }
    assert.ok(has('hello-top')(), `scrolled up to the first message\n${screen()}`);
    for (let i = 0; i < 80 && !has('filler-2')(); i += 1) {
      wheel(false, 20, 10);
      await sleep(40);
    }
    assert.ok(has('filler-2')(), 'scrolled back down');
  });

  it('keeps a chat selection on its text across a wheel turn', async () => {
    const row = rows().findLastIndex((line) => line.includes('filler-1')) + 1;
    const column = rows()[row - 1].indexOf('filler-1');
    await sleep(500);
    await drag(column, row, 'filler-1'.length);
    await until('the highlight', () => highlightedText() === 'filler-1');
    wheel(true, 20, 10);
    await until('the chat to scroll', () => rows().findLastIndex((line) => line.includes('filler-1')) + 1 !== row);
    await sleep(200);
    assert.equal(highlightedText(), 'filler-1', 'the highlight moved with its text');
  });
});

describe('mouse selection without theme colours', () => {
  before(async () => {
    start(140, 40, {});
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('still shows the selection with the fallback dark band', async () => {
    await submit('reply with exactly: hello-top');
    await until('the answer', () => rows().filter((row) => row.includes('hello-top')).length >= 2);
    const row = rows().findLastIndex((line) => line.includes('hello-top')) + 1;
    const column = rows()[row - 1].indexOf('hello-top');
    await drag(column, row, 'hello-top'.length);
    await until('the selection band', () => colored()[row - 1].includes('\x1b[48;2;59;55;80mhello-top'));
  });
});
