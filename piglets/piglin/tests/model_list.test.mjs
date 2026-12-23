// Lists of models read on demand, and a Claude login found after the start.
import assert from 'node:assert/strict';
import { afterEach, describe, it } from 'node:test';
import { enter, has, key, liveState, screen, sleep, startMock, stop, type, until } from './tmux.mjs';

const loggedIn = `sleep 2; echo '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}'`;

describe('the list of models', () => {
  let mock;
  afterEach(() => {
    stop();
    mock?.close();
  });

  it('is read when the overlay opens, with the current model selected', async () => {
    ({ mock } = await startMock({ models: ['mock-1', 'mock-2'] }));
    await until('the box', has('╰─ mode'), 60_000);
    await sleep(1000);
    assert.equal(liveState().models.partial, true, 'nobody asked for the list yet');
    assert.deepEqual(liveState().models.available.map((model) => model.id), ['mock-1']);

    key('C-l');
    await until('the overlay', has('Select model'));
    await until('the list', () => liveState().models.available.length > 1 && !screen().includes('Reading the models'));
    assert.match(screen(), /mock-1/, 'the current model is not in view');
    key('Down');
    enter();
    await until('the switch', () => liveState().models.current === 'mock/mock-2');
  });

  it('is read for the next model', async () => {
    ({ mock } = await startMock({ models: ['mock-1', 'mock-2'] }));
    await until('the box', has('╰─ mode'), 60_000);
    await sleep(500);
    key('C-p');
    await until('the palette', has('Commands'));
    type('next model');
    await sleep(200);
    enter();
    await until('a switch', () => liveState().models.current !== 'mock/mock-1');
  });

  it('gets the Claude models when the login is found after the start', async () => {
    const start = Date.now();
    ({ mock } = await startMock({ claude: loggedIn }));
    await until('the box', has('╰─ mode'), 60_000);
    assert.ok(Date.now() - start < 2000, `the start waited ${Date.now() - start} ms for Claude Code`);

    await sleep(3000);
    key('C-l');
    await until('the overlay', has('Select model'));
    await until('a Claude model', () => liveState().models.available.some((model) => model.provider === 'claude'));
  });
});
