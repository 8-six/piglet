// Bash tool e2e: foreground and background calls, /bg and the completion notice, driven by PiG's faux provider.
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, boxFoot, use, tmux, type, enter, key, screen, rows, sleep, has, rowOf, until, goCaches, stop, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';

// start opens piglin in a fresh temporary home.
function start(width, height) {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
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

const open = async () => {
  start(160, 45);
  await until('the editor', () => rows().some((row) => /│ Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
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
    await until('the card', hasRow(/ bash {2}\$ printf hi {2}ok · /), 30_000);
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
    await until('the agent is free', hasRow(/│ Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
  });

  it('says so when /bg has nothing to promote or list, and keeps it out of the chat', async () => {
    await open();
    type('/bg');
    await sleep(300);
    key('Escape'); // dismiss the argument completion before submitting the command
    await sleep(500);
    enter();
    await until('the notice', has('No background jobs.'), 10_000);
    assert.ok(rows().some((row) => /^ {20,}▌ . No background jobs\./.test(row)), screen());
    await until('the notice to pass', () => !screen().includes('No background jobs.'), 10_000);
  });

  it('asks for a second ctrl+d while a job runs', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 60","background":true}');
    await until('the job on the status row', () => boxFoot().includes('1 job'), 30_000);
    await until('the agent is free', hasRow(/│ Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
    key('C-d');
    await until('the question', has('ctrl+d again quits and stops 1 job'), 10_000);
    key('C-d');
    await until('piglin to quit', () => {
      try { tmux('has-session', '-t', session); return false; } catch { return true; }
    }, 20_000);
  });

  it('asks for a second ctrl+c while a job runs, and quits on it', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 60","background":true}');
    await until('the job on the status row', () => boxFoot().includes('1 job'), 30_000);
    await until('the agent is free', hasRow(/│ Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
    key('C-c');
    await until('the question', has('ctrl+c again quits and stops 1 job'), 10_000);
    key('C-c');
    await until('piglin to quit', () => {
      try { tmux('has-session', '-t', session); return false; } catch { return true; }
    }, 20_000);
  });

  it('shows the output of a job on alt+w and stops it with x', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"echo building; sleep 60","background":true}');
    await until('the job on the status row', () => boxFoot().includes('1 job'), 30_000);
    await until('the agent is free', hasRow(/│ Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
    key('M-w');
    await until('the jobs', hasRow(/bash {2}echo building; sleep 60/));
    enter();
    await until('its output', hasRow(/^ *│ +building *│$/));
    assert.ok(hasRow(/Log .*\.log/)() && has('x stop')(), screen());
    type('x');
    await until('the job to stop', hasRow(/stopped · <?\d+s/), 20_000);
    assert.ok(!has('x stop')(), screen());
    key('Escape');
    await until('the job in the list', has('0 running · 1 ended'));
  });

  it('moves a command to the background and says where it went', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 45"}');
    await until('the command', hasRow(/\$ sleep 45 .*running/), 30_000);
    await sleep(500);
    type('\x1b[98;6u');
    await until('the notice', has('Moved to the background: sleep 45 · alt+w'), 10_000);
  });

  it('offers the id of a running job when completing /bg stop', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 30","background":true}');
    await until('the job card', hasRow(/Started background job \S+/), 30_000);
    const id = screen().match(/Started background job (\S+?)\.?(?:\s|$)/m)[1];
    await until('the agent is free', hasRow(/│ Ready(?:!|\.\.\.|\?| for instructions)/), 30_000);
    const before = screen().split(id).length;
    type('/bg stop ');
    await until('the id in the completion', () => screen().split(id).length > before, 30_000);
  });

  it('tells the agent when a short background job finishes', async () => {
    await open();
    await ask('Run: ext tool bash {"command":"sleep 1; echo done-marker","background":true}');
    await until('the finish notice', hasRow(/✓ bash job {2}\w+ {2}finished/), 60_000);
  });
});
