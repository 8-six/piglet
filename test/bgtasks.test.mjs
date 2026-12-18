// Bash tool e2e: foreground and background calls, /bg and the completion notice, driven by PiG's faux provider.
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

describe('bash tool and /bg', () => {
  afterEach(stop);

  it('runs a foreground command without an exit status line', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"printf hi"}');
    await until('the card', hasRow(/Bash printf hi · ok in/), 30_000);
    await until('the output', has('ext-tool-done: hi'), 30_000);
    await sleep(500);
    assert.ok(!screen().includes('Exit status'), screen());
    assert.ok(!screen().includes('Started background job'), screen());
  });

  it('starts a background job with an id and log path and does not hold the agent', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 30","background":true}');
    await until('the job card', has('Started background job'), 30_000);
    assert.match(screen(), /Started background job \S+/, screen());
    await until('the log path', () => screen().includes('Log:'), 30_000);
    await until('the agent is free', hasRow(/ > Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
  });

  it('says so when /bg has no foreground command to promote', async () => {
    await open();
    type('/bg');
    await sleep(300);
    key('Escape'); // dismiss the argument completion before submitting the command
    await sleep(500);
    enter();
    await until('the notice', has('No foreground bash command is running.'), 10_000);
  });

  it('offers the id of a running job when completing /bg stop', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 30","background":true}');
    await until('the job card', hasRow(/Started background job \S+/), 30_000);
    const id = screen().match(/Started background job (\S+?)\.?(?:\s|$)/m)[1];
    await until('the agent is free', hasRow(/ > Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
    const before = screen().split(id).length;
    type('/bg stop ');
    await until('the id in the completion', () => screen().split(id).length > before, 30_000);
  });

  it('tells the agent when a short background job finishes', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 1; echo done-marker","background":true}');
    await until('the finish notice', has('finished (exit 0)'), 60_000);
  });
});
