// Dialogs e2e: drives the built piglin binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { after, afterEach, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, accent, until, goCaches, stop, overlayOpen, selected, composerTop, plainIcons } from './tmux.mjs';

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

const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');

// The dialog's border row, the one holding the top-left corner.
// strongBorder is the colour of a dialog's frame.
const strongBorder = [0x78, 0x78, 0x80].join(';');
const topRow = () => colored().find((row) => /╭─ \S/.test(row.replace(/\x1b\[[0-9;:]*m/g, '')));

// modelsListed waits for piglin-core, which gives the box its context figures: ctrl+l has nothing to open before it.
const modelsListed = async () => {
  await until('the box', () => /mode default.* test-faux\/faux-1/.test(screen()), 30_000);
  await sleep(300);
};

describe('dialogs', () => {
  afterEach(stop);

  it('draws the model selector in a rounded frame in the strong border colour', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    key('C-l');
    await until('the selector frame', () => overlayOpen(), 20_000);
    const top = topRow();
    assert.ok(top.includes(`38;2;${strongBorder}m`), `border is not ${strongBorder}\n${JSON.stringify(top)}`);
    assert.ok(!/38;2;(0;0;255|0;95;255)/.test(top), 'border is a fixed blue');
    for (const corner of ['╮', '╰', '╯', '│']) assert.ok(screen().includes(corner), `${corner} missing\n${screen()}`);
  });

  it('has its title on the border rule and a help line below the list', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    key('C-l');
    await until('the selector frame', () => overlayOpen(), 20_000);
    const title = rows().find((row) => /╭─ \S/.test(row));
    assert.match(title, /╭─ Select model ─{4,}╮/, `no title on the border rule\n${screen()}`);
    const help = rows().findIndex((row) => row.includes('enter select') && row.includes('esc close'));
    const bottom = rows().findIndex((row) => row.includes('╰'));
    assert.ok(help > 0 && help === bottom - 1, `help line not just above the bottom border\n${screen()}`);
  });

  it('paints the selected row on the selection with the focus bar', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    key('C-l');
    await until('the selector frame', () => overlayOpen(), 20_000);
    const picked = colored().filter((row) => row.includes(`48;2;${selected}m`));
    assert.equal(picked.length, 1, `want one selected row\n${colored().join('\n')}`);
    assert.ok(picked[0].includes(`38;2;${accent}m`) && picked[0].includes('▌') && picked[0].includes('\x1b[1m'), `no focus bar or bold text\n${picked[0]}`);
  });

  it('stays usable through PiG: keys reach the selector and esc closes it', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    key('C-l');
    await until('the selector frame', () => overlayOpen(), 20_000);
    type('faux');
    await until('the typed filter in the input row', () => rows().some((row) => row.includes('│') && row.includes('› faux')), 10_000);
    key('Escape');
    await until('the filter to clear', has('Type to filter'), 10_000);
    key('Escape');
    await until('the dialog to close', () => !overlayOpen(), 10_000);
    assert.ok(screen().includes('│ Ready'), screen());
  });

  it('keeps Commands, Model and Settings inside the terminal and above the box, which stays as it was', async () => {
    start(140, 40);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    await until('the name of the model', has('test-faux/faux-1'));
    const baseline = rows();
    const box = composerTop(baseline);
    const boxEnd = baseline.findIndex((row, i) => i > box && row.trimStart().startsWith('╰'));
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
      await until(`the ${title} dialog`, () => overlayOpen() && screen().includes(title));
      await sleep(200);
      const lines = rows();
      const top = lines.findIndex((row) => /╭─ \S/.test(row));
      const bottom = lines.findIndex((row, i) => i > top && row.includes('╰'));
      assert.ok(top >= 0 && bottom > top, `no dialog box for ${title}\n${screen()}`);
      const right = lines[top].indexOf('╮');
      assert.ok(lines[top].indexOf('╭') >= 0 && right > 0 && right < 140, `no box borders for ${title}\n${screen()}`);
      assert.ok(bottom < box, `${title} ends on row ${bottom}, over the box at ${box}\n${screen()}`);
      const empty = (row) => row.replace('Ready!', '      '); // PiG's own dialogs hide the placeholder
      assert.deepEqual(lines.slice(box, boxEnd + 1).map(empty), baseline.slice(box, boxEnd + 1).map(empty),
        `${title}: the composer moved\n${screen()}`);

      key('Escape');
      await until(`the ${title} dialog closes`, () => !overlayOpen());
      await sleep(200);
    }
  });

  it('keeps the dialog inside a small terminal', async () => {
    start(60, 16);
    await until('the editor', () => screen().includes('│ Ready'), 60_000);
    await modelsListed();
    key('C-l');
    await until('the selector frame', () => overlayOpen(), 20_000);
    const lines = rows();
    assert.ok(lines.every((row) => row.length <= 60), screen());
    assert.ok(lines.some((row) => row.includes('╰')), `bottom border cut off\n${screen()}`);
  });
});

after(stop);
