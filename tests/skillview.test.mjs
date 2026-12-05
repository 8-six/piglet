// Sidebar e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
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
const rows = () => screen().split('\n');
const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const has = (text) => () => screen().includes(text);
const rowOf = (text) => rows().findIndex((row) => row.includes(text)) + 1;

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

function start(width, height, live, prepare) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  if (prepare) prepare(join(dir, 'work'));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.PIG_CRUSH_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

function stop() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  rmSync(dir, { recursive: true, force: true });
}

import { afterEach, describe, it } from 'node:test';

const skillDir = mkdtempSync(join(tmpdir(), 'pig-crush-skill-'));
const skillPath = join(skillDir, 'SKILL.md');
const bodyLines = Array.from({ length: 80 }, (_, n) => `Line number ${n + 1} of the demo skill.`).join('\n\n');
writeFileSync(skillPath, `---\nname: demo-skill\ndescription: >\n  A demo skill that has a folded\n  description.\nlicense: MIT\n---\n\n# Demo heading\n\nSome **bold** text.\n\n${bodyLines}\n\nEND-MARKER\n`);

const fixture = {
  updatedAt: 1,
  skills: [{ name: 'demo-skill', path: skillPath }, { name: 'no-file' }, 'plain'],
};

// SGR mouse reports count from 1.
const sgr = (code, column, row, end = 'M') => type(`\x1b[<${code};${column};${row}${end}`);
const click = (column, row) => {
  sgr(0, column, row);
  sgr(0, column, row, 'm');
};
const clickSkill = (name) => {
  const row = rowOf(`\u25b2 ${name}`);
  assert.ok(row > 0, `no ${name} row\n${screen()}`);
  click(rows()[row - 1].indexOf(name) + 1, row);
};

describe('skill viewer', () => {
  afterEach(stop);

  it('opens on a click, shows the table and the Markdown body, and scrolls', async () => {
    start(140, 40, fixture);
    await until('the skills', () => screen().includes('\u25b2 demo-skill'), 60_000);
    clickSkill('demo-skill');
    await until('the viewer', () => screen().includes('Skill demo-skill') && screen().includes('esc close'));

    const view = screen();
    assert.ok(view.includes('\u256d') && view.includes('\u2571'), view);
    for (const want of ['name', 'demo-skill', 'description', 'A demo skill that has a folded description.', 'license', 'MIT']) {
      assert.ok(view.includes(want), `${want} missing\n${view}`);
    }
    assert.ok(view.includes('Demo heading') && view.includes('bold'), view);
    assert.ok(!view.includes('**bold**') && !view.includes('# Demo heading'), `Markdown not rendered\n${view}`);
    assert.ok(!view.includes('END-MARKER'), view);

    key('End');
    await until('the end of the skill', has('END-MARKER'));
    assert.ok(!screen().includes('Demo heading'), screen());
    key('Home');
    await until('the top again', has('Demo heading'));
    key('NPage');
    await until('a page down', () => !screen().includes('Demo heading'));
  });

  it('scrolls with the wheel and does not type into the editor', async () => {
    start(140, 40, fixture);
    await until('the skills', () => screen().includes('\u25b2 demo-skill'), 60_000);
    clickSkill('demo-skill');
    await until('the viewer', has('esc close'));
    type('zzz');
    for (let i = 0; i < 12; i += 1) sgr(65, 70, 20);
    await until('the wheel scrolled', () => !screen().includes('Demo heading'));
    key('Escape');
    await until('closed', () => !screen().includes('esc close'));
    assert.ok(!screen().includes('zzz'), screen());
  });

  it('closes on esc and on a click outside', async () => {
    start(140, 40, fixture);
    await until('the skills', () => screen().includes('\u25b2 demo-skill'), 60_000);
    clickSkill('demo-skill');
    await until('the viewer', has('esc close'));
    key('Escape');
    await until('closed by esc', () => !screen().includes('esc close'));
    clickSkill('demo-skill');
    await until('the viewer again', has('esc close'));
    click(2, 2);
    await until('closed by a click outside', () => !screen().includes('esc close'));
  });

  it('shows a notice for a skill with no file and still lists a plain name', async () => {
    start(140, 40, fixture);
    await until('the skills', () => screen().includes('\u25b2 plain'), 60_000);
    clickSkill('no-file');
    await until('the notice', has('Cannot open skill no-file'));
    assert.ok(!screen().includes('esc close'), screen());
  });
});
