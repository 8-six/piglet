// D5 e2e: /new and a session switch clear the old screen and show the new sidebar within 0.5 s.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { type, enter, screen, rows, sleep, until, startMock, stop, workDir } from './tmux.mjs';

let provider;

// sessionDir is the workspace's session directory under the pane's agent directory.
function sessionDir() {
  const cwd = workDir();
  const encoded = `--${cwd.replace(/^[/\\]/, '').replace(/[/\\:]/g, '-')}--`;
  return join(cwd, '..', 'agent', 'sessions', encoded);
}

// writeFixture writes one session file with a session_info name and one user text.
function writeFixture(id, name, modified, text) {
  const dir = sessionDir();
  mkdirSync(dir, { recursive: true });
  const iso = (ms) => new Date(ms).toISOString();
  const header = JSON.stringify({
    type: 'session', version: 3, id, cwd: workDir(), timestamp: iso(modified - 3_600_000),
  });
  const info = JSON.stringify({ type: 'session_info', id: 'n', timestamp: iso(modified - 1_000), name });
  const message = JSON.stringify({
    type: 'message', id: 'm1', parentId: 'n', timestamp: iso(modified),
    message: { role: 'user', content: [{ type: 'text', text }], timestamp: modified },
  });
  const file = `${iso(modified).replaceAll(':', '-').replaceAll('.', '-')}_${id}.jsonl`;
  writeFileSync(join(dir, file), `${header}\n${info}\n${message}\n`);
}

describe('session transitions', () => {
  before(async () => {
    ({ mock: provider } = await startMock());
    await until('the editor', () => rows().some((row) => /│ {2}Ready(?:!|\.\.\.|\?| for instructions)/.test(row)),
      60_000);
    await sleep(1500);
  });

  after(async () => {
    stop();
    await provider?.close();
  });

  it('clears the old chat and figures at 0.5 s after /new, and shows the new session after a switch', async () => {
    const now = Date.now();
    writeFixture('alpha-id', 'Alpha plan', now - 5 * 60_000, 'Alpha plan prompt');
    const foot = (text) => text.split('\n').findLast((row) => row.trimStart().startsWith('╰─ mode ')) ?? '';

    type('hello');
    await sleep(150);
    enter();
    await until('the finished mock reply', () => screen().includes('OK from mock model.') && screen().includes('tok/s'), 30_000);
    await until('the box of the first session', () => foot(screen()).includes('mode default') &&
      foot(screen()).includes('Mock Model') && !/ 0% 0\//.test(foot(screen())), 10_000);

    type('/new');
    await sleep(150);
    const newAt = Date.now();
    enter();
    await sleep(Math.max(0, 500 - (Date.now() - newAt)));
    const afterNew = screen();
    assert.ok(!afterNew.includes('OK from mock model.') && !afterNew.includes('hello') && !afterNew.includes('tok/s'),
      `the old chat stayed at 0.5 s after /new:\n${afterNew}`);
    assert.match(foot(afterNew), / 0% 0\/128k/, `the context did not clear at 0.5 s after /new:\n${afterNew}`);

    type('hi');
    await sleep(150);
    enter();
    await until('the second reply', () => screen().includes('OK from mock model.'), 30_000);
    await until('the turn figures', () => screen().includes('tok/s'), 10_000);

    type('\x1b[106;6u');
    await until('the session list', () => screen().includes('─ Sessions ─') &&
      screen().includes('Alpha plan'), 10_000);
    type('Alpha');
    await until('the filtered list', () => screen().includes('> Alpha') &&
      screen().includes('Alpha plan'), 10_000);

    const switchAt = Date.now();
    enter();
    await sleep(Math.max(0, 500 - (Date.now() - switchAt)));
    const afterSwitch = screen();
    assert.ok(afterSwitch.includes('Alpha plan prompt'), `the switched chat is missing at 0.5 s:\n${afterSwitch}`);
    assert.ok(!afterSwitch.includes('tok/s'), `the old session's chat stayed at 0.5 s after the switch:\n${afterSwitch}`);
    assert.ok(foot(afterSwitch).includes('mode default') && /Mock Model|mock-1/.test(foot(afterSwitch)),
      `the new session's box is missing at 0.5 s:\n${afterSwitch}`);
  });
});
