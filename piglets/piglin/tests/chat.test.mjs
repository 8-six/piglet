// Chat e2e: drives the built piglin binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, stop, plainIcons } from './tmux.mjs';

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

import { after, before, describe, it } from 'node:test';

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

describe('chat', () => {
  before(async () => {
    start(140, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('starts at the top: the first user message is on row 2 or 3', async () => {
    await submit('reply with exactly: hello-top');
    await until('the answer', () => rows().filter((row) => row.includes('hello-top')).length >= 2);
    const row = rowOf('hello-top');
    assert.ok(row >= 2 && row <= 3, `first message on row ${row}\n${screen()}`);
    assert.match(rows()[row - 1], /› reply with exactly: hello-top/);
  });

  it('draws the turn footer after the answer', async () => {
    await until('the turn footer', () => /test-faux \/ Test Faux · (<1s|\d+s)/.test(screen()));
    const line = rows().find((row) => /test-faux \/ Test Faux · (<1s|\d+s)/.test(row));
    const from = line.search(/test-faux \/ Test Faux/);
    assert.ok(!line.slice(from, from + 40).includes('─'), `the footer has no trailing rule\n${line}`);
  });

  it('shows a finished bash call as its command and outcome over the end of its output', async () => {
    await submit('Run: bash long output');
    await until('the header', () => /│ bash {2}\$ seq 1 30 {2}ok · /.test(screen()), 30_000);
    await until('the folded rest', () => screen().includes('+25 lines'), 10_000);
    assert.match(screen(), /\+25 lines · ctrl\+o to expand\s*\n.*│ 26\s/, 'the hint stands above the last lines');
    assert.match(screen(), /│ 30\s*$/m, 'the last line shows');
  });

  it('follows the bottom of an overflowing list with no scrollbar, and shows one once scrolled up', async () => {
    for (let i = 0; i < 3; i += 1) {
      await submit(`reply with exactly: filler-${i}`);
      await until(`filler ${i}`, () => rows().filter((row) => row.includes(`filler-${i}`)).length >= 2);
    }
    assert.ok(has('filler-2')(), 'the newest message stays visible while following');
    assert.ok(!has('┃')(), `a scrollbar shows at the bottom\n${screen()}`);
    key('PageUp');
    await until('the scrollbar', has('┃'));
    key('PageDown');
    key('PageDown');
    await until('back at the bottom', () => has('filler-2')() && !has('┃')());
  });

  it('PageUp leaves follow mode and shows older rows; PageDown returns', async () => {
    key('PageUp');
    await until('the first message', has('hello-top'));
    key('PageDown');
    key('PageDown');
    await until('the bottom again', has('filler-2'));
  });

  // Kitty (flags 7) sends PageUp and PageDown as CSI sequences with modifiers and event types.
  for (const [name, up, down] of [
    ['modifier field', '\x1b[5;1~', '\x1b[6;1~'],
    ['event type', '\x1b[5;1:1~', '\x1b[6;1:1~'],
    ['CSI u keypad codes', '\x1b[57421u', '\x1b[57422;1:1u'],
  ]) {
    it(`PageUp and PageDown work as kitty sends them: ${name}`, async () => {
      type(up);
      await until('the first message', has('hello-top'));
      type('\x1b[5;1:3~'); // a release does nothing
      type(down);
      type(down);
      await until('the bottom again', () => has('filler-2')() && !has('hello-top')());
    });
  }

  it('ctrl+home and ctrl+end jump to the top and bottom while the editor is empty', async () => {
    type('\x1b[1;5H');
    await until('the first message', has('hello-top'));
    type('\x1b[1;5F');
    await until('the bottom again', () => has('filler-2')() && !has('hello-top')());
  });

  it('re-wraps on resize without leaving stale lines', async () => {
    resize(100, 28);
    await sleep(600);
    const narrow = rows();
    assert.ok(narrow.every((row) => row.length <= 100), 'no row wider than the terminal');
    resize(140, 40);
    await sleep(600);
    await submit('reply with exactly: after-resize');
    // Until the turn ends, the prompt may still stand in the box while the chat already shows it.
    await until('the new answer', () => !screen().includes('Working') &&
      rows().filter((row) => row.includes('after-resize')).length >= 2);
    const screenText = screen();
    assert.equal(screenText.split('after-resize').length - 1, 2, screenText);
  });
});
