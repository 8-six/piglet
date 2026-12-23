// OpenRouter e2e: the /openrouter screen, the rules in a request, the notices and the quota, against a mock of its API.
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { afterEach, describe, it } from 'node:test';
import { startMockProvider } from './mock_provider.mjs';
import { model, openRouter } from './openrouter_api.mjs';
import { dialogText, enter, has, key, screen, sleep, startMock, stop, type, until, workDir } from './tmux.mjs';

let mock;

async function start(options) {
  mock = await startMockProvider({ get: openRouter(options) });
  await startMock({ mock, provider: 'openrouter', model, width: 120, height: 44 });
  await until('the composer', has('│  Ready'), 60_000);
}

const send = async (text) => { type(text); await sleep(200); enter(); };
const file = () => join(workDir(), '..', 'agent', 'pig-openrouter', 'settings.json');
const rules = () => (existsSync(file()) ? JSON.parse(readFileSync(file(), 'utf8')) : {});
const chats = () => mock.requests.filter((r) => r.method === 'POST' && r.body.stream);

afterEach(async () => { stop(); await mock.close(); });

describe('openrouter', () => {
  it('asks nothing before it is used, then prefers a provider and sends the rule', async () => {
    await start();
    await sleep(1000);
    assert.deepEqual(mock.requests, [], 'the start asked OpenRouter');

    await send('/openrouter');
    await until('the providers', has('5 of 6 providers may answer'));
    type('zdr');
    await until('the filter', () => screen().includes('Fireworks') && !screen().includes('Novita'));
    enter();
    await until('the provider', has('zero data retention'));
    enter();
    await until('the rule', has('yes, number 1'));
    assert.deepEqual(rules().models, { [model]: { order: ['fireworks'] } });
    for (let i = 0; i < 3; i++) { key('Escape'); await sleep(300); }
    await until('the chat', () => !screen().includes('OpenRouter ─'));

    await send('hello');
    await until('the reply', has('OK from mock model.'));
    assert.deepEqual(chats().at(-1).body.provider, { order: ['fireworks'] });
  });

  it('turns rules in the Routing tab and warns when no provider is left', async () => {
    await start();
    await send('/openrouter routing');
    await until('the rules', has('Zero data retention'));
    key('Up');
    for (let i = 0; i < 8; i++) key('Down');
    await sleep(300);
    enter();
    await until('the price field', has('enter save'));
    type('0.1');
    enter();
    await until('the price', () => screen().includes('$0.1') && screen().includes('enter change'));
    key('BTab');
    await until('the warning', () => dialogText().includes('No provider passes your rules'));
    await until('the reasons', has('over your price'));
  });

  it('shows the balance, the last reply and the quota of a key without a limit', async () => {
    await start({ credits: 23 });
    await send('hello');
    await until('the reply', has('OK from mock model.'));
    await until('the notice', has('The OpenRouter balance is down to $1.60.'));
    await until('the record of the reply', () => mock.requests.some((r) => r.url.includes('/generation')));
    await send('/openrouter account');
    await until('the balance', has('$1.60 of $23.00 bought'));
    await until('the last reply', has('Failed before it'));
    key('Escape');
    await sleep(500);
    await send('/quota');
    await until('the quota', () => screen().includes('Credits and spend') && screen().includes('$1.60'));
  });

  it('opens from the model list', async () => {
    await start();
    key('C-l');
    await until('the models', has('Select model'));
    await until('the key', has('ctrl+o routing'));
    key('C-o');
    await until('the screen', () => screen().includes('Providers') && screen().includes('SiliconFlow'));
  });
});
