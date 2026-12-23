// Slash command e2e: runs each overlay command with one Enter under the mock provider, finds its overlay and checks
// that no prompt reaches the provider.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { type, enter, key, screen, rows, sleep, until, startMock, stop, overlayOpen } from './tmux.mjs';

let provider;

const closed = () => !overlayOpen();

describe('overlay slash commands', () => {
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

  it('opens each overlay with one Enter and sends no prompt to the model', async () => {
    const commands = [
      ['/quota', 'Quota', 'No quota data yet'],
      ['/agent', 'Agents', 'm switch mode'],
      ['/prune results', 'Pruned results', 'Nothing is pruned'],
    ];

    for (const [command, title, marker] of commands) {
      type(command);
      await sleep(300);
      enter();
      await until(`${command} overlay`, () => rows().some((row) => row.includes(`╭─ ${title} ─`)) &&
        screen().includes(marker), 30_000);
      key('Escape');
      await until(`${command} to close`, closed, 10_000);
    }

    type('/todo');
    await sleep(300);
    enter();
    await until('the notice of an empty list', () => screen().includes('No list yet') && !overlayOpen(), 30_000);

    type('/settings');
    await sleep(300);
    enter();
    await until('/settings overlay', () => screen().includes('Settings') && screen().includes('General') &&
      overlayOpen(), 30_000);
    key('Escape');
    await until('/settings to close', closed, 10_000);

    type('/hotkeys');
    await sleep(500);
    enter();
    await until('the keybinds in place of the keys of PiG', () => screen().includes('─ Keybinds ─'), 10_000);
    key('Escape');
    await until('the keybinds to close', closed, 10_000);

    type('/theme dark');
    await sleep(300);
    enter();
    await until('the warning', () => screen().includes('Unknown command /theme'), 10_000);
    assert.ok(rows().some((row) => row.includes('│  /theme dark')), `the text is gone\n${screen()}`);

    const posts = provider.requests.filter((request) => request.method === 'POST');
    assert.equal(posts.length, 0, JSON.stringify(posts.map((request) => request.body)));
  });
});
