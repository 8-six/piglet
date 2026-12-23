// piglin-core extension e2e: drives the built piglin binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, liveDir, liveFiles, liveState, until, goCaches, stop, overlayOpen, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';
const clickText = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

const files = {
  'agent/skills/demo/SKILL.md': '---\nname: demo\ndescription: Demo skill for the e2e.\n---\n\n# Demo heading\n\nSome **bold** text.\n',
  'work/parity-read-target.txt': 'alpha\nbeta\ngamma\n',
  'work/parity-edit-target.txt': 'before REPLACE_ME after\n',
};

function start(width, height) {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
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
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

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

// boxFoot is the box's bottom border, where the model and the context figures sit.
const boxFoot = () => rows().findLast((row) => row.trimStart().startsWith('╰─ mode ')) ?? '';

describe('piglin-core extension', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('writes the live file the frontend reads and shows the context on the box', async () => {
    await until('the live file', () => liveFiles().length === 1, 30_000);
    assert.ok(liveState().updatedAt > 0);
    await submit('reply with exactly: hello-live');
    await until('the answer', () => rows().filter((row) => row.includes('hello-live')).length >= 2);
    await until('a context percentage', () => /\d+% [\d.]+k?\/128k/.test(boxFoot()), 30_000);
    await until('the context in the live file', () => liveState().context?.categories?.length > 0, 30_000);
  });

  it('draws a read as one row on its rail and opens to numbered lines', async () => {
    await submit('Run: read parity-read-target.txt');
    await until('the read row', () => /│ read {2}parity-read-target\.txt {2}3 lines/.test(screen()), 30_000);
    assert.ok(!/1 {2}alpha/.test(screen()), 'the body stays folded');
    clickText('read  parity-read-target');
    await until('the numbered lines', () => /1 {2}alpha/.test(screen()), 10_000);
    assert.match(screen(), /3 {2}gamma/);
  });

  it('draws an edit with its diff', async () => {
    await submit('Run: edit parity-edit-target.txt');
    await until('the edit row', () => /│ edit {2}parity-edit-target\.txt {2}\+1 −1/.test(screen()), 30_000);
    assert.match(screen(), /│ 1 - before REPLACE_ME after/);
    assert.match(screen(), /│ 1 \+ before REPLACED after/);
  });

  it('shows a typed /context as the Context overlay with the window split', async () => {
    await command('/context');
    await until('the context overlay', has('Auto-compact buffer'), 30_000);
    assert.ok(overlayOpen(), 'drawn in the dialog frame');
    key('Escape');
    await until('the overlay closed', () => !has('Auto-compact buffer')());
  });

  it('shows /tools and /cost', async () => {
    await command('/tools');
    await until('the tools screen', () => screen().includes('builtin') && screen().includes('bash'), 30_000);
    assert.ok(rows().some((row) => row.includes('● active') && row.includes('◦ inactive')),
      `tools legend missing\n${screen()}`);
    key('Escape');
    await until('the screen closed', () => !has('builtin ─')());
    await command('/cost');
    await until('the cost screen', has('Tokens and cost'), 30_000);
    key('Escape');
    await until('the screen closed', () => !has('Tokens and cost')());
  });

  it('lists sessions with /sessions', async () => {
    await command('/sessions');
    await until('the sessions dialog', () => screen().includes('─ Sessions ─') && screen().includes('New session'), 30_000);
    key('Escape');
  });
});
