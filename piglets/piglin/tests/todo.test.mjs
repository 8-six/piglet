// To-do e2e: drives the built piglin binary in tmux; the faux provider calls todo with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, primary, liveDir, liveFiles, liveState, until, goCaches, stopSession, stop, overlayOpen, composerBottom, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session);

function start(width, height, flags = '') {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  if (!dir) {
    dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
    for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
    writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  }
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
    `env ${exports} '${binary}' ${flags} --model test-faux/faux-1`);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

// The dark theme's accent: dark.json colors.accent = violet, as "r;g;b" for capture-pane -e.

const todos = (...items) => `Run: ext tool todo ${JSON.stringify({ todos: items })}`;
const item = (content, status, activeForm) => ({ content, status, activeForm });

const plan = [
  item('Plan the work', 'completed', 'Planning the work'),
  item('Write the tests', 'in_progress', 'Writing the tests'),
  item('Ship it', 'pending', 'Shipping it'),
];

// boxFoot is the box's bottom border, where the to-dos are counted.
const boxFoot = () => {
  const lines = rows();
  return lines[composerBottom(lines)] ?? '';
};
const click = (text) => {
  const row = rows().findIndex((line) => line.includes(text)) + 1;
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

describe('todo', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('shows no count and no list before any list', () => {
    assert.ok(!boxFoot().includes('to-dos') && !screen().includes('to-do'), screen());
  });

  it('counts the list on the box and draws the call as a card with its boxes', async () => {
    await submit(todos(...plan));
    await until('the count and the card', () => boxFoot().includes('▸ 1/3 to-dos') &&
      screen().includes('│ to-do  1 of 3 done'), 30_000);
    assert.ok(!screen().includes('todos=['), 'the raw argument line is gone');
    for (const want of ['│ [x] Plan the work', '│ [~] Writing the tests', '│ [ ] Ship it']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
  });

  it('opens the to-dos page from a click on the count and closes it with escape', async () => {
    click('1/3 to-dos');
    await until('the page', () => rows().slice(rows().findLastIndex((row) => row.trimStart().startsWith('╭─')))
      .some((row) => row.includes('Ship it')), 10_000);
    key('Escape');
    await until('the composer back', () => screen().includes('│ Ready'), 10_000);
  });

  it('relays the list into the live file', async () => {
    await until('todos in the live file', () => liveFiles().length === 1 && liveState().todos?.length === 3, 30_000);
    assert.deepEqual(liveState().todos.map((todo) => todo.status), ['completed', 'in_progress', 'pending']);
  });

  it('opens the to-dos page from ctrl+p and closes it with escape', async () => {
    key('C-p');
    await until('the commands', () => screen().includes('Switch model'), 30_000);
    type('to-dos');
    await until('the entry', () => screen().includes('To-dos') && !screen().includes('Switch model'));
    enter();
    await until('the page', () => !overlayOpen() && screen().includes('1 of 3 done') && screen().includes('esc close'),
      30_000);
    key('Down');
    await sleep(300);
    assert.ok(screen().includes('esc close'), 'an arrow keeps the page open');
    key('Escape');
    await until('the composer back', () => screen().includes('│ Ready'), 10_000);
  });

  it('rejects two items in progress and keeps the list', async () => {
    await submit(todos(item('a', 'in_progress', 'A'), item('b', 'in_progress', 'B')));
    await until('the error', () => screen().includes('2 items are in_progress'), 30_000);
    assert.ok(boxFoot().includes('1/3 to-dos'), 'the previous list is kept');
  });

  it('survives a session reload', async () => {
    stopSession();
    start(140, 50, '--continue');
    await until('the count after reload', () => boxFoot().includes('1/3 to-dos'), 60_000);
  });

  it('checks every item once everything is done', async () => {
    await sleep(1000);
    await submit(todos(...plan.map((todo) => ({ ...todo, status: 'completed' }))));
    await until('all checked', () => screen().includes('│ to-do  3 of 3 done') && screen().includes('│ [x] Ship it'), 30_000);
  });

  it('scrolls a long list from /todo', async () => {
    await submit(todos(...Array.from({ length: 20 }, (_, i) => item(`Step ${i + 1}.`, 'pending', `Doing ${i + 1}`))));
    await until('the count', () => boxFoot().includes('0/20 to-dos'), 30_000);
    await submit('/todo');
    await until('the page', () => screen().includes('↓ 12 more') && !overlayOpen(), 30_000);
    key('End');
    await until('the end of the list', () => screen().includes('↑ 12 more') && screen().includes('Step 20.'), 10_000);
    key('Escape');
    await until('the composer back', () => screen().includes('│ Ready'), 10_000);
  });

  it('clears the list', async () => {
    await submit(todos());
    await until('the count gone', () => !boxFoot().includes('to-dos'), 30_000);
  });
});
