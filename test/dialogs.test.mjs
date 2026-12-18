// Dialogs e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, afterEach, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, primary, until, goCaches, classicLook, stop } from './tmux.mjs';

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

// The dark theme's accent: dark.json colors.accent = violet = okhsl(295 50% 67%), as "r;g;b" for capture-pane -e.
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');

// The dialog's border row, the one holding the top-left corner.
const topRow = () => colored().find((row) => row.includes('╭'));

describe('dialogs', () => {
  afterEach(stop);

  it('draws the model selector in a rounded frame in the theme primary', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const top = topRow();
    assert.ok(top.includes(`38;2;${primary}m`), `border is not the theme primary ${primary}\n${JSON.stringify(top)}`);
    assert.ok(!/38;2;(0;0;255|0;95;255)/.test(top), 'border is a fixed blue');
    for (const corner of ['╮', '╰', '╯', '│']) assert.ok(screen().includes(corner), `${corner} missing\n${screen()}`);
  });

  it('has a title with the diagonal fill and a help line below the list', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const title = rows().find((row) => row.includes('╱╱╱') && row.includes('│'));
    assert.ok(title && /\w .*╱╱╱╱/.test(title.replace(/[│]/g, '')), `no title with ╱ fill\n${screen()}`);
    const help = rows().findIndex((row) => row.includes('enter confirm') && row.includes('esc close'));
    const bottom = rows().findIndex((row) => row.includes('╰'));
    assert.ok(help > 0 && help === bottom - 1, `help line not just above the bottom border\n${screen()}`);
  });

  it('paints the selected row on the SelBg band with SelFg text', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const selBg = '33;59;73';
    const selected = colored().filter((row) => row.includes(`48;2;${selBg}m`));
    assert.equal(selected.length, 1, `want one selected row\n${colored().join('\n')}`);
    assert.ok(selected[0].includes('38;2;222;224;225m') && selected[0].includes('▸'), `no SelFg text colour or cursor\n${selected[0]}`);
  });

  it('stays usable through PiG: keys reach the selector and esc closes it', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    type('faux');
    await until('the typed filter in the input row', () => rows().some((row) => row.includes('│') && row.includes('> faux')), 10_000);
    key('Escape');
    await until('the dialog to close', () => !screen().includes('╭'), 10_000);
    assert.ok(screen().includes(' > '), screen());
  });

  it('keeps Commands, Model and Settings inside the chat pane with the sidebar untouched', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    const baseline = rows();
    const sidebarStart = baseline.find((row) => row.includes('CONTEXT')).indexOf('CONTEXT');
    const dialogs = [
      ['Commands', async () => { key('C-p'); }],
      ['Select model', async () => { key('C-l'); }],
      ['Settings', async () => {
        key('C-p');
        await until('the commands overlay', has('Commands'));
        type('Settings');
        await sleep(300);
        enter();
      }],
    ];

    for (const [title, open] of dialogs) {
      await open();
      await until(`the ${title} dialog`, () => screen().includes('╭') && screen().includes(title));
      await sleep(200);
      const lines = rows();
      const top = lines.findIndex((row) => row.includes('╭'));
      const bottom = lines.findIndex((row) => row.includes('╰'));
      assert.ok(top >= 0 && bottom > top, `no dialog box for ${title}\n${screen()}`);
      const left = lines[top].indexOf('╭');
      const right = lines[top].indexOf('╮');
      assert.ok(left >= 0 && right > left, `no box borders for ${title}\n${screen()}`);
      assert.ok(right < sidebarStart, `${title} box ends at ${right}, sidebar starts at ${sidebarStart}\n${screen()}`);

      for (let r = top; r <= bottom; r += 1) {
        const gap = lines[r].slice(right + 1, sidebarStart).trim();
        assert.equal(gap, '', `${title}: sidebar text in the chat row ${r + 1}\n${screen()}`);
        const side = lines[r].slice(sidebarStart).trimEnd();
        const expected = baseline[r].slice(sidebarStart).trimEnd();
        assert.equal(side, expected, `${title}: sidebar changed on dialog row ${r + 1}\n${screen()}`);
      }

      key('Escape');
      await until(`the ${title} dialog closes`, () => !screen().includes('╭'));
      await sleep(200);
    }
  });

  it('keeps the dialog inside a small terminal', async () => {
    start(60, 16);
    await until('the editor', () => screen().includes(' > '), 60_000);
    await sleep(1000);
    key('C-l');
    await until('the selector frame', () => screen().includes('╭'), 20_000);
    const lines = rows();
    assert.ok(lines.every((row) => row.length <= 60), screen());
    assert.ok(lines.some((row) => row.includes('╰')), `bottom border cut off\n${screen()}`);
  });
});

after(stop);
