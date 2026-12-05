// Crush extension e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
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
const rows = () => screen().split('\n');
const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const has = (text) => () => screen().includes(text);
const rowOf = (text) => rows().findIndex((row) => row.includes(text)) + 1;
const clickText = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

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

const files = {
  'agent/skills/demo/SKILL.md': '---\nname: demo\ndescription: Demo skill for the e2e.\n---\n\n# Demo heading\n\nSome **bold** text.\n',
  'work/parity-read-target.txt': 'alpha\nbeta\ngamma\n',
  'work/parity-edit-target.txt': 'before REPLACE_ME after\n',
};

function start(width, height) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark' }));
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(dirname(join(dir, path)), { recursive: true });
    writeFileSync(join(dir, path), text);
  }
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

const liveDir = () => join(dir, 'agent', 'pig-crush', 'live');
const liveFiles = () => (existsSync(liveDir()) ? readdirSync(liveDir()).filter((name) => name.endsWith('.json')) : []);
const liveState = () => JSON.parse(readFileSync(join(liveDir(), liveFiles()[0]), 'utf8'));

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const command = async (text) => {
  type(text);
  await sleep(300);
  enter();
};

// The sidebar is the rightmost 31 cells of the terminal less the 1-cell margin.
const sidebar = (columns) => rows().map((row) => row.slice(columns - 40)).join('\n');

describe('crush extension', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('writes the live file the sidebar reads: skills first, then a context percentage', async () => {
    await until('the live file', () => liveFiles().length === 1, 30_000);
    await until('the skill in the live file', () => liveState().skills?.some((skill) => skill.name === 'demo' && skill.path?.endsWith('SKILL.md')), 30_000);
    assert.ok(liveState().updatedAt > 0);
    await until('the skill in the sidebar', () => sidebar(140).includes('▲ demo'), 30_000);
    await submit('reply with exactly: hello-live');
    await until('the answer', () => rows().filter((row) => row.includes('hello-live')).length >= 2);
    await until('a context percentage', () => /CONTEXT\s+\d+% /.test(sidebar(140)), 30_000);
    await until('the stats in the live file', () => liveState().stats?.endedAt > 0, 30_000);
    assert.ok(sidebar(140).includes('CONTEXT'), 'the usage block shows once a message is done');
  });

  it('draws a read as numbered lines', async () => {
    await submit('Run: read parity-read-target.txt');
    await until('the read header', () => /✓ View parity-read-target\.txt · 3 lines/.test(screen()), 30_000);
    assert.ok(!/1 {2}alpha/.test(screen()), 'the body stays folded');
    clickText('View parity-read-target');
    await until('the numbered lines', () => /1 {2}alpha/.test(screen()), 10_000);
    assert.match(screen(), /3 {2}gamma/);
  });

  it('draws an edit as a diff', async () => {
    await submit('Run: edit parity-edit-target.txt');
    await until('the edit header', () => /✓ Edit parity-edit-target\.txt \+1 −1/.test(screen()), 30_000);
    assert.ok(!screen().includes('REPLACED'), 'the diff stays folded');
    clickText('Edit parity-edit-target');
    await until('the diff', () => screen().includes('REPLACED'), 10_000);
    assert.match(screen(), /-1 before REPLACE_ME after/);
    assert.match(screen(), /\+1 before REPLACED after/);
  });

  it('shows /context as a dialog with the window split', async () => {
    await command('/context');
    await until('the context screen', has('Window'), 30_000);
    assert.ok(screen().includes('System prompt'), screen());
    assert.ok(screen().includes('╭'), 'drawn in the dialog frame');
    key('Escape');
    await until('the screen closed', () => !has('System prompt')());
  });

  it('shows /tools and /cost', async () => {
    await command('/tools');
    await until('the tools screen', () => screen().includes('builtin') && screen().includes('bash'), 30_000);
    key('Escape');
    await until('the screen closed', () => !has('builtin ─')());
    await command('/cost');
    await until('the cost screen', has('Tokens and cost'), 30_000);
    key('Escape');
    await until('the screen closed', () => !has('Tokens and cost')());
  });

  it('lists sessions with /sessions', async () => {
    await command('/sessions');
    await until('the sessions dialog', () => screen().includes('Sessions') && screen().includes('hello-live'), 30_000);
    key('Escape');
  });
});
