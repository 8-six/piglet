// Permissions e2e: pig-agents is the single gate. It loads permissions.json, intersects it with the active primary
// mode (a mode cannot loosen a base deny or ask), turns a final ask into allow under yolo mode in the main session
// only, remembers Allow for this session per tool and subject, and hands the base rules to children, where an ask
// denies. The faux provider calls tools with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, sleep, until, goCaches, stop, plainIcons } from './tmux.mjs';

let dir = '';

const policy = (permission, { yoloMode = false } = {}) =>
  writeFileSync(
    join(dir, 'agent', 'pig-agents', 'permissions.json'),
    JSON.stringify({ enabled: true, yoloMode, permission }),
  );

const mode = (name, description, permission) =>
  writeFileSync(join(dir, 'agent', 'agents', `${name}.md`), [
    '---',
    `name: ${name}`,
    `description: ${description}`,
    'mode: primary',
    'permission:',
    `  ${permission}`,
    '---',
    `${description} Mode body.`,
    '',
  ].join('\n'));

function start() {
  const session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'agent/piglin', 'agent/pig-agents', 'agent/agents', 'home', 'work', 'pighome']) {
    mkdirSync(join(dir, sub));
  }
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  policy({ todo: 'ask' });
  mode('loose', 'Allows what the base asks or denies.', 'bash: allow');
  mode('strict', 'Denies todo calls.', 'todo: deny');
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', '140', '-y', '50', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const switchMode = async (name) => {
  type(`/agent mode ${name}`);
  await sleep(300);
  enter();
  await until(`mode ${name}`, () => rows().some((row) => row.trimStart().startsWith(`╰─ mode ${name} `)), 30_000);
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

  it('asks in the box as Claude Code does and runs the call once allowed', async () => {
    await submit(todo('Allowed item'));
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    const text = screen();
    for (const want of ['╭─ Todo call ', '│   todo ', '→ 1. Yes', "2. Yes, and don't ask again for todo this session", '3. No',
      '4. No, and tell the agent what to do instead', 'esc no']) {
      assert.ok(text.includes(want), `dialog lacks ${want}\n${text}`);
    }
    assert.ok(!text.includes('(no arguments)'), text);
    enter();
    await until('the dialog to close', () => !screen().includes('Do you want to proceed?'), 30_000);
    await until('the card', () => /│ to-do {2}0 of 1 done(?! {2}waiting)/.test(screen()), 30_000);
  });

  it('blocks the call when the user denies it', async () => {
    await submit(todo('Refused item'));
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    key('Escape');
    await until('the denial', () => screen().includes('denied this todo call'), 30_000);
    assert.ok(screen().includes('ext-tool-error: The user denied'), screen());
  });

  it('shows control characters of the subject instead of sending them to the terminal', async () => {
    policy({ bash: 'ask' });
    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'echo spoof\u001b[2K\u001b[1Gharmless' })}`);
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    assert.ok(screen().includes('echo spoof^[[2K^[[1Gharmless'), screen());
    key('Escape');
    await until('the denial', () => screen().includes('denied this bash call'), 30_000);
  });

  it('shows what an edit changes, and esc in the reason goes back to the choices', async () => {
    policy({ edit: 'ask', write: 'ask' });
    const file = join(dir, 'work', 'notes.txt');
    writeFileSync(file, 'first\nsecond\n');
    await submit(`Run: ext tool edit ${
      JSON.stringify({ path: 'notes.txt', edits: [{ oldText: 'second', newText: 'SECOND' }] })}`);
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    for (const want of ['notes.txt', '- second', '+ SECOND']) assert.ok(screen().includes(want), `${want}\n${screen()}`);
    type('4');
    await until('the reason field', () => screen().includes('esc back'), 10_000);
    key('Escape');
    await until('the choices again', () => screen().includes('1-4 answer'), 10_000);
    enter();
    await until('the edit', () => readFileSync(file, 'utf8') === 'first\nSECOND\n', 30_000);

    const content = Array.from({ length: 60 }, (_, i) => `line ${i + 1}.`).join('\n');
    await submit(`Run: ext tool write ${JSON.stringify({ path: 'long.txt', content })}`);
    await until('the content', () => screen().includes('1  line 1.') && screen().includes('of 60'), 30_000);
    for (let i = 0; i < 4; i++) key('PageDown');
    await until('its end', () => screen().includes('60  line 60.'), 10_000);
    key('Escape');
    await until('the denial', () => screen().includes('denied this write call'), 30_000);
    assert.ok(!existsSync(join(dir, 'work', 'long.txt')));
  });

  it('denies without asking when a rule says deny', async () => {
    policy({ todo: { action: 'deny', reason: 'Lists are off today' } });
    await submit(todo('Denied item'));
    await until('the rule reason', () => screen().includes('Lists are off today'), 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
  });

  it('keeps base ask and deny when the active mode tries to allow them, asking once', async () => {
    policy({ bash: 'ask' });
    await switchMode('loose');
    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'echo mode-$((6*7))' })}`);
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    enter();
    await until('the call to run', () => screen().includes('mode-42'), 30_000);
    await until('the single dialog to close', () => !screen().includes('Do you want to proceed?'), 30_000);

    policy({ bash: { action: 'deny', reason: 'Shell stays off' } });
    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'echo deny-$((6*7))' })}`);
    await until('the base deny', () => screen().includes('Permission denied for bash: Shell stays off'), 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
    assert.ok(!screen().includes('deny-42'), screen());
    await switchMode('default');
  });

  it('denies a call the active mode adds a deny for, without asking', async () => {
    policy({});
    await switchMode('strict');
    await submit(todo('Strict item'));
    await until('the mode deny', () => screen().includes('Permission denied for todo by rule todo'), 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
    await switchMode('default');
  });

  it('turns final asks into allow under yolo mode and still denies', async () => {
    policy(
      { bash: 'ask', todo: { action: 'deny', reason: 'Yolo stops at deny' } },
      { yoloMode: true },
    );
    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'echo yolo-$((6*7))' })}`);
    await until('the yolo bash output', () => screen().includes('yolo-42'), 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
    await submit(todo('Yolo denied item'));
    await until('the yolo deny', () => screen().includes('Yolo stops at deny'), 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
  });

  it('remembers Allow for this session per tool and subject', async () => {
    policy({ bash: 'ask' });
    const file = join(dir, 'work', 'grant-count.txt');
    const command = 'printf x >> grant-count.txt';
    await submit(`Run: ext tool bash ${JSON.stringify({ command })}`);
    await until('the dialog', () => screen().includes('Do you want to proceed?'), 30_000);
    key('Down');
    await sleep(100);
    enter();
    await until('the first write', () => existsSync(file) && readFileSync(file, 'utf8') === 'x', 30_000);
    await until('the dialog to close', () => !screen().includes('Do you want to proceed?'), 30_000);

    await submit(`Run: ext tool bash ${JSON.stringify({ command })}`);
    await until('the second write without a dialog', () => readFileSync(file, 'utf8') === 'xx', 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());

    await submit(`Run: ext tool bash ${JSON.stringify({ command: 'printf y >> grant-count.txt' })}`);
    await until('the dialog for another subject', () => screen().includes('Do you want to proceed?'), 30_000);
    key('Escape');
    await until('the denial', () => screen().includes('denied this bash call'), 30_000);
    assert.equal(readFileSync(file, 'utf8'), 'xx');
  });

  it('applies base rules to children and denies a child ask', async () => {
    const child = (prompt) =>
      `Run: ext tool agent ${JSON.stringify({ prompt, subagent_type: 'default', run_in_background: false })}`;
    const idle = () => screen().split('\n').some((row) => /│ {2}Ready/.test(row));

    policy({ bash: { action: 'deny', reason: 'Child shell is off' } });
    await submit(child(`Run: ext tool bash ${JSON.stringify({ command: 'echo child-denied-$((6*7))' })}`));
    await until(
      'the child deny reason',
      () => screen().includes('Permission denied for bash: Child shell is off'),
      30_000,
    );
    await until('the child turn to end', idle, 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
    assert.ok(!screen().includes('child-denied-42'), screen());

    policy({ bash: 'ask' });
    await submit(child(`Run: ext tool bash ${JSON.stringify({ command: 'echo child-ask-$((6*7))' })}`));
    await until("the child ask denial", () => screen().includes("needs the user's approval"), 30_000);
    await until('the child turn to end', idle, 30_000);
    assert.ok(!screen().includes('Do you want to proceed?'), screen());
    assert.ok(!screen().includes('child-ask-42'), screen());
  });
});
