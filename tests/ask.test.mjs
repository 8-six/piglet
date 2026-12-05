// ask e2e: drives the built pig-crush binary in tmux; the faux provider calls the tool with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';

const binary = process.env.PIG_CRUSH_BINARY;
if (!binary) throw new Error('PIG_CRUSH_BINARY must name the built pig-crush binary (just test-e2e sets it)');

let session = '';
let dir = '';
const tmux = (...args) => execFileSync('tmux', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const type = (text) => tmux('send-keys', '-t', session, '-l', text);
const enter = () => tmux('send-keys', '-t', session, 'Enter');
const key = (name) => tmux('send-keys', '-t', session, name);
const screen = () => tmux('capture-pane', '-p', '-t', session);
// The dialog's rows only: the chat repeats the tool call's arguments, preview included.
const dialogText = () => {
  const lines = screen().split('\n');
  const top = lines.findIndex((row) => row.includes('╭'));
  const bottom = lines.findIndex((row) => row.includes('╰'));
  return top < 0 ? '' : lines.slice(top, bottom + 1).join('\n');
};
const rows = () => screen().split('\n');
const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const has = (text) => () => screen().includes(text);
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session);

async function until(what, ready, ms = 20_000) {
  const deadline = Date.now() + ms;
  while (!ready()) {
    assert.ok(Date.now() < deadline, `timed out waiting for ${what}\n--- screen ---\n${screen()}`);
    await sleep(50);
  }
}

function goCaches() {
  const [GOCACHE, GOMODCACHE] = execFileSync('go', ['env', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }).trim().split('\n');
  return { GOCACHE, GOMODCACHE };
}

function start(width, height) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark' }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

function stop() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  rmSync(dir, { recursive: true, force: true });
}


const sgr = (code, column, row, end = 'M') => type(`\x1b[<${code};${column};${row}${end}`);

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

// The dark theme's accent: dark.json colors.accent = violet, as "r;g;b" for capture-pane -e.
const primary = [0xa7, 0x98, 0xd7].join(';');

const ask = (questions) => `Run: ext tool ask ${JSON.stringify({ questions })}`;

const option = (label, description, preview) => ({ label, description, ...(preview ? { preview } : {}) });

const single = {
  question: 'Which database should the service use?',
  header: 'Database',
  options: [
    option('Postgres (Recommended)', 'Relational, the team knows it', 'CREATE TABLE users (id int);'),
    option('SQLite', 'Embedded, no server to run'),
  ],
};

const second = {
  question: 'Which extras do you want?',
  header: 'Extras',
  multiSelect: true,
  options: [option('Metrics', 'Prometheus endpoint'), option('Tracing', 'OpenTelemetry spans')],
};

const open = async (...questions) => {
  await submit(ask(questions));
  await until('the question dialog', () => screen().includes('Questions ╱'), 30_000);
};

describe('ask', () => {
  before(async () => {
    start(120, 40);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('draws one question in the dialog frame with options, descriptions and a free-text row', async () => {
    await open(single);
    const text = screen();
    assert.ok(text.includes('╭') && text.includes('╰'), 'drawn in the dialog frame');
    for (const want of ['Database', 'Which database should the service use?', '▸ ○ Postgres (Recommended)',
      'Relational, the team knows it', '○ SQLite', 'Embedded, no server to run', 'Type something…',
      'enter choose']) {
      assert.ok(text.includes(want), `missing ${want}\n${text}`);
    }
    const border = colored().split('\n').find((row) => row.includes('╭'));
    assert.ok(border.includes(`38;2;${primary}m`), `border is not the theme primary\n${JSON.stringify(border)}`);
    const focused = colored().split('\n').find((row) => row.includes('Postgres (Recommended)'));
    assert.ok(focused.includes(`38;2;${primary}m`), 'the focused row is not in the primary colour');
  });

  it('shows the preview of the focused option only', async () => {
    assert.ok(dialogText().includes('CREATE TABLE users'), screen());
    key('Down');
    await until('the preview gone', () => !dialogText().includes('CREATE TABLE users'));
    key('Up');
    await until('the preview back', () => dialogText().includes('CREATE TABLE users'));
  });

  it('hands the choice to the model and closes', async () => {
    key('Down');
    await sleep(200);
    enter();
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the answer in the transcript', () => screen().includes('SQLite') && screen().includes('Database'), 30_000);
  });

  it('escape dismisses without answering', async () => {
    await open(single);
    key('Escape');
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the dismissal reaches the model', () => screen().includes('dismissed the questions'), 30_000);
  });

  it('walks tabs, multi-select and the review tab, then submits', async () => {
    await open(single, second);
    assert.ok(screen().includes('○ Database') && screen().includes('Extras') && screen().includes('Submit'), screen());
    enter();
    await until('the second question', () => screen().includes('Which extras do you want?'));
    assert.ok(screen().includes('✓ Database'), 'the answered tab carries a check');
    assert.ok(screen().includes('☐ Metrics'), screen());
    key('Space');
    await until('the toggle', () => screen().includes('☒ Metrics'));
    key('Down');
    key('Space');
    await until('both toggled', () => screen().includes('☒ Tracing'));
    enter();
    await until('the review tab', () => screen().includes('Postgres (Recommended)') && screen().includes('→ '), 30_000);
    assert.ok(screen().includes('Metrics, Tracing'), screen());
    assert.ok(screen().includes('enter submit'), screen());
    enter();
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the answers reach the model', () => screen().includes('Metrics, Tracing'), 30_000);
  });

  it('takes a typed answer', async () => {
    await open(single);
    key('Up');
    enter();
    await until('the typing hint', () => screen().includes('type your answer'));
    type('Cockroach');
    await until('the typed text', () => screen().includes('Cockroach▏'));
    enter();
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the typed answer reaches the model', () => screen().includes('Cockroach'), 30_000);
  });

  it('wheel moves the focus and a click on an option chooses it like enter', async () => {
    await open(single);
    assert.ok(screen().includes('▸ ○ Postgres (Recommended)'), screen());
    sgr(65, 60, 20);
    await until('the focus moved down', () => screen().includes('▸ ○ SQLite'));
    sgr(64, 60, 20);
    await until('the focus moved back up', () => screen().includes('▸ ○ Postgres (Recommended)'));
    const row = rows().findIndex((line) => line.includes('○ SQLite'));
    const column = rows()[row].indexOf('SQLite');
    sgr(0, column + 1, row + 1);
    sgr(0, column + 1, row + 1, 'm');
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the clicked answer reaches the model', () => screen().includes('SQLite') && screen().includes('Database'), 30_000);
  });

  it('a click on a multiple choice toggles and the Submit tab submits', async () => {
    await open(single, second);
    const at = (text) => {
      const top = rows().findIndex((line) => line.includes('Questions ╱'));
      const row = rows().findIndex((line, i) => i > top && line.includes(text));
      return [rows()[row].indexOf(text) + 1, row + 1];
    };
    const click = (text) => {
      const [column, row] = at(text);
      sgr(0, column, row);
      sgr(0, column, row, 'm');
    };
    click('SQLite');
    await until('the second question', () => screen().includes('Which extras do you want?'));
    click('Tracing');
    await until('the toggle', () => screen().includes('☒ Tracing'));
    click('Tracing');
    await until('the toggle off', () => screen().includes('☐ Tracing'));
    click('Metrics');
    await until('the toggle on', () => screen().includes('☒ Metrics'));
    click('Submit');
    await until('the review tab', () => screen().includes('enter submit'));
    click('Submit');
    await until('the dialog closed', () => !screen().includes('Questions ╱'));
    await until('the answers reach the model', () => screen().includes('SQLite') && screen().includes('Metrics'), 30_000);
  });

  it('reports a malformed call to the model instead of opening a dialog', async () => {
    await submit(ask([{ ...single, question: ' ' }]));
    await until('the error', () => screen().includes('question is empty'), 30_000);
    assert.ok(!screen().includes('Questions ╱'));
  });
});
