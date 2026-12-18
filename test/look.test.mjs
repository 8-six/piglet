// Default look e2e: drives the built truffle binary in tmux with PiG's faux provider and no TRUFFLE_STYLE, so it shows
// the look Truffle starts with: the composer in a box, the model as provider/model and tool cards without glyphs.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, before, describe, it } from 'node:test';
import { binary, use, tmux, type, enter, screen, rows, sleep, until, goCaches, stop } from './tmux.mjs';

function start(width, height) {
  const session = `truffle-${process.pid}-${Date.now() % 100000}`;
  const dir = mkdtempSync(join(tmpdir(), 'truffle-look-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  writeFileSync(join(dir, 'work', 'notes.txt'), 'one\ntwo\nthree\n');
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env -u TRUFFLE_STYLE -u TRUFFLE_LAYOUT -u TRUFFLE_CARDS ${exports} '${binary}' --model test-faux/faux-1`);
}

describe('default look', () => {
  before(async () => {
    start(100, 40);
    await until('the composer', () => screen().includes('send'), 90_000);
  });
  after(stop);

  it('draws the composer in a box with the model as provider/model on its border', async () => {
    await until('the model on the border', () => rows().some((row) => row.includes('╰') && row.includes('test-faux/faux-1')));
    assert.ok(rows().some((row) => row.includes('╭')), screen());
    assert.ok(!/CONTEXT/.test(screen()), `no sidebar expected:\n${screen()}`);
  });

  it('draws a tool card as its lower-case name and target, with no status glyph', async () => {
    type('Run: ext tool read {"path":"notes.txt"}');
    await sleep(150);
    enter();
    await until('the read card', () => rows().some((row) => /│ read {2}notes\.txt/.test(row)), 90_000);
    const card = rows().find((row) => /│ read {2}notes\.txt/.test(row));
    assert.ok(!/[✓✔✗✘●○◇]/.test(card), card);
  });
});
