// Layout e2e: drives the built piglin binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, stop, overlayOpen, composerTop, composerBottom, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';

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

import { after, before, describe, it } from 'node:test';

describe('layout', () => {
  before(async () => {
    start(140, 40);
    await until('the first frame', () => screen().trim().length > 0, 60_000);
  });
  after(stop);

  // box is the composer's frame: the rows over and under the text, and how wide it is.
  const box = () => {
    const lines = rows();
    const top = composerTop(lines);
    const bottom = composerBottom(lines);
    return { top, bottom, line: lines[bottom] ?? '', width: [...(lines[bottom] ?? '').trimEnd()].length };
  };

  it('frames the composer across the chat column at 140x40, with no sidebar', async () => {
    await until('the box', () => box().line.includes('mode default') && /\bfaux\b/i.test(box().line));
    const { top, bottom, width } = box();
    assert.ok(top >= 0 && bottom - top >= 4, `the box is not around the editor\n${screen()}`);
    assert.ok(width >= 134, `the box is ${width} cells wide at 140 columns\n${screen()}`);
    assert.ok(!screen().includes('CONTEXT'), `a sidebar is drawn\n${screen()}`);
  });

  it('centres a dialog at 210x56 above the composer', async () => {
    resize(210, 56);
    await until('the wide box', () => box().width >= 204 && rows().length >= 55);
    await until('the end of the turn', has('> Ready'), 30_000);
    key('C-l');
    await until('the dialog', overlayOpen);
    const lines = rows();
    const top = lines.findIndex((row) => row.includes('╭─ Select model'));
    const left = lines[top].indexOf('╭');
    const right = lines[top].indexOf('╮');
    assert.ok(Math.abs(left - (209 - right)) <= 1, `the dialog spans ${left} to ${right}\n${screen()}`);
    assert.ok(box().bottom > top + 10, `the box is gone\n${screen()}`);
    key('Escape');
    await until('the dialog closed', () => !overlayOpen());
    resize(140, 40);
    await until('the old size', () => box().width < 140);
  });

  it('stays across the terminal at 80x24 and 60x20, and back', async () => {
    for (const [width, height] of [[80, 24], [60, 20], [140, 40]]) {
      resize(width, height);
      await until(`the box at ${width}x${height}`, () => box().width >= width - 6 && box().width <= width &&
        box().line.includes('mode default'));
    }
  });
});
