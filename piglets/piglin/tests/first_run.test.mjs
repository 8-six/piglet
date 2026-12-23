// First run e2e: no provider, no login and no Claude Code on PATH.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, it } from 'node:test';
import { binary, use, tmux, type, enter, screen, sleep, until, goCaches, stop, plainIcons } from './tmux.mjs';

after(stop);

it('says how to get a model, and keeps a message it cannot send in the editor', async () => {
  const session = `piglin-${process.pid}-${Date.now() % 100000}`;
  const dir = mkdtempSync(join(tmpdir(), 'piglin-first-'));
  for (const sub of ['agent', 'home', 'work', 'pighome', 'bin']) mkdirSync(join(dir, sub));
  for (const tool of ['go', 'git', 'bash', 'sh', 'env']) {
    symlinkSync(execFileSync('sh', ['-c', `command -v ${tool}`], { encoding: 'utf8' }).trim(), join(dir, 'bin', tool));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: join(dir, 'bin'),
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  // env -i: a key in the environment of the machine is a provider.
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', '100', '-y', '30', '-c', join(dir, 'work'),
    `/usr/bin/env -i ${exports} '${binary}'`);

  await until('the way to a model', () => screen().includes('No model yet. /provider login'), 60_000);
  assert.ok(!screen().includes('Claude'), screen());
  await sleep(1000);
  type('hello');
  await sleep(200);
  enter();
  await until('the reason', () => screen().includes('Not sent: no model yet. /provider login'), 20_000);
  assert.match(screen(), /│ {2}hello/);
  await sleep(4000);
  assert.match(screen(), /No model yet\. \/provider login[^]*│ {2}hello/);
  assert.ok(!screen().includes('claude executable'), screen());
});
