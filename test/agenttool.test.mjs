// Agent tool e2e: the status action, an invalid action, /agent completion and the silent mode switch.
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

// start opens truffle in a fresh temporary home.
function start(width, height) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const open = async () => {
  start(160, 45);
  await until('the editor', () => rows().some((row) => / > Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
  await sleep(1500);
};

const ask = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const hasRow = (pattern) => () => rows().some((row) => pattern.test(row));

describe('agent tool and /agent', () => {
  afterEach(stop);

  it('titles a status call with no runs Agent', async () => {
    await open();
    await ask('Run: ext tool agent {"action":"status"}');
    await until('the agent card', hasRow(/\bAgent\b(?!s)/), 30_000);
    assert.ok(!screen().includes('unknown agent action'), screen());
  });

  it('shows an error result for an invalid action', async () => {
    await open();
    await ask('Run: ext tool agent {"action":"bogus"}');
    await until('the error', has('Validation failed for tool "agent"'), 30_000);
    assert.ok(screen().includes('expected one of ["run","status","steer","stop"]'), screen());
    assert.ok(rows().some((row) => /× Agent\b/.test(row)), screen());
  });

  it('lists the modes when completing /agent', async () => {
    await open();
    type('/agent ');
    await until('the modes', hasRow(/default\s+Leave the current mode/), 30_000);
    assert.ok(rows().some((row) => /\bplan\s+Plans without changing files/.test(row)), screen());
  });

  it('moves a foreground run to the background on ctrl+b', async () => {
    await open();
    await ask('Run: ext tool agent {"action":"run","run_in_background":false,"prompt":"R\\u0075n: ext tool bash {\\"command\\":\\"sleep 30\\"}"}');
    await until('the running card', hasRow(/\(general\) running/), 30_000);
    tmux('send-keys', '-t', session, 'C-b');
    await until('the moved result', has('Moved to the background: general-'), 30_000);
    assert.ok(/to the background\. Its report arrives/.test(screen()), screen());
  });

  it('leaves ctrl+b to the editor when no subagent runs, with no shortcut conflict at startup', async () => {
    await open();
    assert.ok(!screen().includes('shortcut conflict'), screen());
    type('abc');
    await until('the typed text', hasRow(/> abc/));
    tmux('send-keys', '-t', session, 'C-b');
    type('X');
    await until('the cursor moved left', hasRow(/> abXc/), 5_000);
    assert.ok(!screen().includes('No subagent is running'), screen());
  });

  it('switches the mode with /agent plan on the first Enter', async () => {
    await open();
    type('/agent plan');
    await sleep(300);
    enter();
    await until('the sidebar mode', has('Mode  plan'), 30_000);
  });
});
