// Sidebar e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, live, prepare) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (prepare) prepare(join(dir, 'work'));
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

import { afterEach, describe, it } from 'node:test';

const skillDir = mkdtempSync(join(tmpdir(), 'truffle-skill-'));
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
