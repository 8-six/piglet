// Layout e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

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

import { after, before, describe, it } from 'node:test';

describe('layout', () => {
  before(async () => {
    start(140, 40);
    await until('the first frame', () => screen().trim().length > 0, 60_000);
  });
  after(stop);

  it('keeps the sidebar at 140x40', async () => {
    await until('the sidebar model line', () => /CONTEXT/.test(screen()));
    const sidebar = rows().filter((row) => row.length > 100 && /CONTEXT/.test(row.slice(100)));
    assert.ok(sidebar.length > 0, screen());
  });

  it('switches to the compact header below 120x30 and back', async () => {
    resize(100, 28);
    await until('the compact header', () => rows().slice(0, 3).some((row) => row.includes('╱')));
    assert.ok(!rows().some((row) => row.length > 80 && /CONTEXT/.test(row.slice(70))), screen());
    resize(140, 40);
    await until('the sidebar again', () => rows().some((row) => /CONTEXT/.test(row.slice(100))));
  });
});
