// Own session list e2e: drives the built piglin binary in tmux against the mock provider.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { type, enter, key, screen, rows, rowOf, sleep, until, startMock, stop, workDir, overlayOpen } from './tmux.mjs';

let provider;

const closed = () => !overlayOpen();

// sessionDir is the workspace's session directory under the pane's agent directory.
function sessionDir() {
  const cwd = workDir();
  const encoded = `--${cwd.replace(/^[/\\]/, '').replace(/[/\\:]/g, '-')}--`;
  return join(cwd, '..', 'agent', 'sessions', encoded);
}

const fixturePaths = {};

// writeFixture writes one session file with a session_info name.
function writeFixture(id, name, modified, cwd = workDir(), dir = sessionDir()) {
  mkdirSync(dir, { recursive: true });
  const iso = (ms) => new Date(ms).toISOString();
  const header = JSON.stringify({
    type: 'session', version: 3, id, cwd, timestamp: iso(modified - 3_600_000),
  });
  const info = JSON.stringify({ type: 'session_info', id: 'n', timestamp: iso(modified), name });
  const message = JSON.stringify({
    type: 'message', id: 'm1', parentId: 'n', timestamp: iso(modified),
    message: { role: 'user', content: [{ type: 'text', text: `${name} prompt` }], timestamp: modified },
  });
  const file = `${iso(modified).replaceAll(':', '-').replaceAll('.', '-')}_${id}.jsonl`;
  const path = join(dir, file);
  writeFileSync(path, `${header}\n${info}\n${message}\n`);
  fixturePaths[id] = path;
}

// clickText left-clicks once on the text, at its first cell.
function clickText(text) {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
}

describe('own session list', () => {
  before(async () => {
    ({ mock: provider } = await startMock());
    await until('the editor', () => rows().some((row) => /> Ready(?:!|\.\.\.|\?| for instructions)/.test(row)),
      60_000);
    await sleep(1500);
  });

  after(async () => {
    stop();
    await provider?.close();
  });

  it('opens from /sessions with the current empty session marked', async () => {
    type('/sessions');
    await sleep(300);
    enter();
    await until('the session list', () => screen().includes('─ Sessions ─') && screen().includes('New session') &&
      screen().includes('● (empty session)'), 30_000);
    for (const text of ['Type to filter', 'enter select', 'r rename', 'd delete', 'esc close']) {
      assert.ok(screen().includes(text), `${text} missing\n${screen()}`);
    }
    assert.ok(rows().some((row) => row.includes('│') && row.includes('● (empty session)')), screen());
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('opens on ctrl+shift+j and from the ctrl+p Sessions entry', async () => {
    type('\x1b[106;6u');
    await until('the ctrl+shift+j list', () => screen().includes('─ Sessions ─') &&
      screen().includes('● (empty session)'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);

    key('C-p');
    await until('the commands overlay', () => screen().includes('─ Commands ─') &&
      screen().includes('Switch model'), 10_000);
    type('Sessions');
    await sleep(300);
    enter();
    await until('the Sessions command list', () => screen().includes('─ Sessions ─') &&
      screen().includes('New session') && screen().includes('● (empty session)'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('filters the session rows by title', async () => {
    const now = Date.now();
    writeFixture('alpha-id', 'Alpha plan', now - 5 * 60_000);
    writeFixture('beta-id', 'Beta fix', now - 2 * 3_600_000);

    type('\x1b[106;6u');
    await until('both fixture sessions', () => screen().includes('Alpha plan') && screen().includes('Beta fix') &&
      screen().includes('● (empty session)'), 10_000);
    type('alp');
    await until('the filtered list', () => screen().includes('› alp') && screen().includes('Alpha plan') &&
      !screen().includes('Beta fix') && !screen().includes('New session'), 10_000);
    assert.ok(!screen().includes('● (empty session)'), screen());
    key('Escape');
    await until('the filter to clear', () => screen().includes('Type to filter') && screen().includes('Beta fix'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('starts a new session from the New session row', async () => {
    type('hello');
    await sleep(150);
    enter();
    await until('the mock reply', () => screen().includes('OK from mock model.'), 30_000);
    const posts = provider.requests.filter((request) => request.method === 'POST').length;

    type('\x1b[106;6u');
    await until('the session list after a message', () => screen().includes('─ Sessions ─') &&
      screen().includes('New session'), 10_000);
    clickText('New session');
    await until('the list to close', closed, 10_000);
    await until('the chat cleared by /new', () => !screen().includes('OK from mock model.'), 30_000);
    assert.equal(provider.requests.filter((request) => request.method === 'POST').length, posts);
  });

  it('switches to the picked session', async () => {
    type('\x1b[106;6u');
    await until('the list with fixtures', () => screen().includes('Alpha plan') &&
      screen().includes('Beta fix'), 10_000);
    clickText('Alpha plan');
    await until('the list to close', closed, 10_000);
    await until('the switched session content', () => screen().includes('Alpha plan prompt'), 30_000);

    type('\x1b[106;6u');
    await until('the current session marked', () => screen().includes('● Alpha plan'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('lists every folder on /resume and switches to a session of another one', async () => {
    const other = join(workDir(), '..', 'other');
    mkdirSync(other);
    writeFixture('gamma-id', 'Gamma elsewhere', Date.now() - 60_000, other, join(sessionDir(), '..', '--other--'));
    type('/resume');
    await sleep(300);
    enter();
    await until('the sessions of every folder', () => /Gamma elsewhere .*other {2}1m/.test(screen()) &&
      /─ Sessions ─.*This folder.*All/.test(screen()), 10_000);
    key('Tab');
    await until('this folder only', () => !screen().includes('Gamma elsewhere') && screen().includes('Alpha plan'), 5_000);
    key('BTab');
    await until('all again', () => screen().includes('Gamma elsewhere'), 5_000);
    clickText('Gamma elsewhere');
    await until('the session of the other folder', () => screen().includes('Gamma elsewhere prompt'), 30_000);
    await until('its folder on the border', () => /^ +\S*\/other( |$)/m.test(screen()), 10_000);
    type('/resume');
    await sleep(300);
    enter();
    await until('the first folder', () => screen().includes('Alpha plan'), 10_000);
    clickText('Alpha plan');
    await until('back', () => screen().includes('Alpha plan prompt'), 30_000);
  });

  it('renames a session from the list and reads the new name back', async () => {
    const path = fixturePaths['beta-id'];
    type('/sessions'); // the command's own screen holds PiG's input until it closes
    await sleep(300);
    enter();
    await until('the list before the rename', () => screen().includes('● Alpha plan') &&
      screen().includes('Beta fix'), 10_000);
    type('Beta');
    await until('the filtered list', () => screen().includes('› Beta') && screen().includes('Beta fix'),
      10_000);
    key('C-r');
    await until('the rename input', () => screen().includes('Rename session') &&
      screen().includes('enter rename') && screen().includes('esc cancel'), 10_000);
    type('Renamed beta');
    await sleep(150);
    enter();
    await until('the list to close', closed, 10_000);
    await until('the renamed session file', () => readFileSync(path, 'utf8').includes('"name":"Renamed beta"'), 20_000);

    type('\x1b[106;6u');
    await until('the reopened list', () => screen().includes('Renamed beta') &&
      screen().includes('● Alpha plan') && !screen().includes('Beta fix'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('refuses to delete the current session from the list', async () => {
    type('\x1b[106;6u');
    await until('the list before the current refusal', () => screen().includes('● Alpha plan') &&
      screen().includes('Renamed beta'), 10_000);
    key('C-d');
    await until('the current-session refusal', () => screen().includes('Cannot delete the current session') &&
      !screen().includes('Delete "'), 10_000);
    assert.ok(existsSync(fixturePaths['alpha-id']), 'the current session file was removed');
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

  it('declines one delete, confirms another, and sees it gone on reopen', async () => {
    const path = fixturePaths['beta-id'];
    type('\x1b[106;6u');
    await until('the list before deleting', () => screen().includes('● Alpha plan') &&
      screen().includes('Renamed beta'), 10_000);
    type('Renamed');
    await until('the filtered delete row', () => screen().includes('› Renamed') &&
      screen().includes('Renamed beta'), 10_000);
    key('C-d');
    await until('the delete confirmation', () => screen().includes('Delete "Renamed beta"?') &&
      screen().includes('y delete') && screen().includes('esc cancel'), 10_000);
    key('Escape');
    await until('the declined delete', () => screen().includes('─ Sessions ─') &&
      !screen().includes('Delete "') && screen().includes('Renamed beta'), 10_000);
    assert.ok(existsSync(path), 'declining removed the session file');

    key('C-d');
    await until('the second delete confirmation', () => screen().includes('Delete "Renamed beta"?'), 10_000);
    type('y');
    await until('the list to close', closed, 10_000);
    await until('the deleted session file', () => !existsSync(path), 20_000);
    assert.ok(existsSync(fixturePaths['alpha-id']), 'deleting another session removed the current file');

    type('\x1b[106;6u');
    await until('the list after deleting', () => screen().includes('● Alpha plan') &&
      !screen().includes('Renamed beta'), 10_000);
    key('Escape');
    await until('the list to close', closed, 10_000);
  });

});
