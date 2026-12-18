// To-do e2e: drives the built truffle binary in tmux; the faux provider calls todo with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, primary, liveDir, liveFiles, liveState, until, goCaches, classicLook, stopSession, stop } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session);

function start(width, height, flags = '') {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  if (!dir) {
    dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
    for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
    writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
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

// The sidebar is the rightmost 31 cells of the terminal less the 1-cell margin.
const sidebar = (columns) => rows().map((row) => row.slice(columns - 40)).join('\n');

describe('todo', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('shows no pill and no sidebar section before any list', () => {
    assert.ok(!screen().includes('To-Do'), screen());
    assert.ok(!sidebar(140).includes('To-do'), screen());
  });

  it('draws the pill above the editor, in the primary colour', async () => {
    await submit(todos(...plan));
    // The pill can draw before the tool card does, so wait for both.
    await until('the pill and the card', () => screen().includes('To-Do 1/3') && screen().includes('→ Writing the tests'), 30_000);
    const pillRow = rows().findLastIndex((row) => row.includes('To-Do 1/3'));
    const editorRow = rows().findIndex((row) => row.includes('> '));
    assert.ok(pillRow >= 0 && pillRow < editorRow, `the pill (${pillRow}) is not above the editor (${editorRow})`);
    const painted = colored().split('\n').findLast((row) => row.includes('To-Do'));
    assert.ok(painted.includes(`38;2;${primary}m`), `the pill is not primary\n${JSON.stringify(painted)}`);
  });

  it('draws the call as a card with the ratio and the glyph list', async () => {
    await until('the card header', () => screen().includes('To-Do 1/3 · Writing the tests'), 30_000);
    assert.ok(!screen().includes('todos=['), 'the raw argument line is gone');
    assert.match(screen(), /✓ Plan the work/);
  });

  it('draws a To-do section in the sidebar with Crush glyphs', async () => {
    await until('the section', () => sidebar(140).includes('To-do ─'), 30_000);
    const text = sidebar(140);
    assert.ok(text.includes('✓ Plan the work'), text);
    assert.ok(text.includes('⋯ Writing the tests'), text);
    assert.ok(text.includes('○ Ship it'), text);
    assert.ok(text.indexOf('To-do ─') > text.indexOf('Skills ─'), 'the section sits last, below Skills');
  });

  it('relays the list into the live file', async () => {
    await until('todos in the live file', () => liveFiles().length === 1 && liveState().todos?.length === 3, 30_000);
    assert.deepEqual(liveState().todos.map((todo) => todo.status), ['completed', 'in_progress', 'pending']);
  });

  it('shows the To-Do overlay from ctrl+p and closes it with escape', async () => {
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'), 30_000);
    type('to-do list');
    await until('the entry', () => screen().includes('To-Do List') && !screen().includes('Switch Model'));
    enter();
    await until('the overlay', () => screen().includes('1 of 3 done'), 30_000);
    const text = screen();
    assert.ok(text.includes('To-Do') && text.includes('esc close'), text);
    assert.ok(text.includes('Plan the work') && text.includes('Writing the tests') && text.includes('Ship it'), text);
    key('Escape');
    await until('the overlay closed', () => !screen().includes('1 of 3 done'));
  });

  it('rejects two items in progress and keeps the list', async () => {
    await submit(todos(item('a', 'in_progress', 'A'), item('b', 'in_progress', 'B')));
    await until('the error', () => screen().includes('2 items are in_progress'), 30_000);
    assert.ok(screen().includes('To-Do 1/3'), 'the previous list is kept');
  });

  it('survives a session reload', async () => {
    stopSession();
    start(140, 50, '--continue');
    await until('the pill after reload', () => screen().includes('To-Do 1/3'), 60_000);
    await until('the sidebar after reload', () => sidebar(140).includes('⋯ Writing the tests'), 30_000);
  });

  it('drops the pill once everything is done and keeps the sidebar list', async () => {
    await sleep(1000);
    await submit(todos(...plan.map((todo) => ({ ...todo, status: 'completed' }))));
    await until('the pill gone', () => !screen().includes('To-Do 3/3'), 30_000);
    await until('all checked in the sidebar', () => !sidebar(140).includes('○ ') && sidebar(140).includes('✓ Ship it'), 30_000);
  });

  it('clears the list', async () => {
    await submit(todos());
    await until('the section gone', () => !sidebar(140).includes('To-do ─'), 30_000);
  });
});
