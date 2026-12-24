// The three icon sets: the default one, the ones of the settings file and a switch while piglin runs.
import assert from 'node:assert/strict';
import { afterEach, describe, it } from 'node:test';
import { composerBottom, enter, has, key, rows, screen, sleep, startMock, stop, type, until } from './tmux.mjs';

const nerdFont = /[\u{e000}-\u{f8ff}\u{f0000}-\u{fffff}]/u;
const folder = '\u{f07b}';

describe('icon sets', () => {
  let mock;
  afterEach(() => {
    stop();
    mock?.close();
  });

  const start = async (icons) => {
    ({ mock } = await startMock({ settings: { icons } }));
    await until('the box', has('mode default'), 60_000);
    await sleep(1000); // PiG takes no commands while it starts
  };

  it('draws Nerd Fonts icons when the settings name them', async () => {
    await start('nerd');
    assert.match(rows()[composerBottom() + 1], new RegExp(`^ +${folder} `, 'u'));
  });

  it('draws no picture with ascii, and its marks are ASCII', async () => {
    await start('ascii');
    key('C-l');
    await until('the overlay', has('Select model'));
    assert.doesNotMatch(screen(), nerdFont);
    assert.doesNotMatch(screen(), /[✓●◦▸▾✦✧]/u);
  });

  it('draws no picture and leaves no hole with none', async () => {
    await start('none');
    assert.match(rows()[composerBottom() + 1], /^ +[/~]/u);
    assert.doesNotMatch(screen(), nerdFont);
  });

  it('changes every icon on the screen when the setting changes', async () => {
    await start('none');
    type('/settings');
    enter();
    await until('the settings', has('Type to filter'));
    type('icons');
    await until('the setting', () => /▌ Icons .*none/.test(screen()));
    enter();
    await until('the default', () => /▌ Icons .*unicode/.test(screen()));
    enter();
    await until('the Nerd Fonts icons', () => rows().some((row) => row.includes(folder)));
    enter();
    await until('ASCII', () => !nerdFont.test(screen()) && /\| Icons .*ascii/.test(screen()));
  });
});
