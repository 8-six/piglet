// Permissions e2e: crush-permissions asks before a call its rules mark "ask", and the frontend draws the ask as Crush's
// Permission Required dialog. The faux provider calls todo with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, sleep, until, goCaches, stop } from './tmux.mjs';

let dir = '';

const policy = (permission) =>
  writeFileSync(join(dir, 'agent', 'pig-crush', 'permissions.json'), JSON.stringify({ enabled: true, permission }));

function start() {
  const session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'agent/pig-crush', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  policy({ todo: 'ask' });
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', '140', '-y', '50', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const todo = (content) =>
  `Run: ext tool todo ${JSON.stringify({ todos: [{ content, status: 'in_progress', activeForm: content }] })}`;

describe('permissions', () => {
  before(async () => {
    start();
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(stop);

  it('asks with the Permission Required dialog and runs the call once allowed', async () => {
    await submit(todo('Allowed item'));
    await until('the dialog', () => screen().includes('Permission Required'), 30_000);
    const text = screen();
    for (const want of ['Tool     todo', 'Rule     todo', 'Allow for this session', 'Deny with a reason', 'esc deny']) {
      assert.ok(text.includes(want), `dialog lacks ${want}\n${text}`);
    }
    enter();
    await until('the pill', () => screen().includes('To-Do 0/1'), 30_000);
  });

  it('blocks the call when the user denies it', async () => {
    await submit(todo('Refused item'));
    await until('the dialog', () => screen().includes('Permission Required'), 30_000);
    key('Escape');
    await until('the denial', () => screen().includes('denied this todo call'), 30_000);
    assert.ok(screen().includes('ext-tool-error: The user denied'), screen());
  });

  it('shows control characters of the subject instead of sending them to the terminal', async () => {
    policy({ bash: 'ask' });
    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'echo spoof\u001b[2K\u001b[1Gharmless' })}`);
    await until('the dialog', () => screen().includes('Permission Required'), 30_000);
    assert.ok(screen().includes('echo spoof^[[2K^[[1Gharmless'), screen());
    key('Escape');
    await until('the denial', () => screen().includes('denied this bash call'), 30_000);
  });

  it('denies without asking when a rule says deny', async () => {
    policy({ todo: { action: 'deny', reason: 'Lists are off today' } });
    await submit(todo('Denied item'));
    await until('the rule reason', () => screen().includes('Lists are off today'), 30_000);
    assert.ok(!screen().includes('Permission Required'), screen());
  });
});
