// OpenRouter e2e: the /openrouter screen, the rules in a request, the notices and the quota, against a mock of its API.
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { afterEach, describe, it } from 'node:test';
import { startMockProvider } from './mock_provider.mjs';
import { model, openRouter } from './openrouter_api.mjs';
import { dialogText, enter, has, key, resize, screen, sleep, startMock, stop, type, until, workDir } from './tmux.mjs';

let mock;

async function start({ compaction, ...options } = {}, size = { width: 120, height: 44 }) {
  mock = await startMockProvider({ get: openRouter(options) });
  await startMock({ mock, provider: 'openrouter', model, compaction, ...size });
  await until('the composer', has('│ Ready'), 60_000);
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
    await until('the providers', has('5 of 7 providers may answer'));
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

  it('explains a tier to ask for and a provider that keeps prompts against abuse', async () => {
    await start();
    await send('/openrouter');
    await until('the providers', has('5 of 7 providers may answer'));
    type('fast');
    await until('the tier', () => !screen().includes('Novita'));
    enter();
    await until('how to use the tier', has('left out: OpenRouter uses the priority tier only when'));
    key('Escape');
    await until('the list', has('esc clear the filter'));
    key('Escape');
    await until('all providers', has('Novita'));
    type('novita');
    await until('Novita alone', () => !screen().includes('DeepInfra'));
    enter();
    await until('its privacy', has('may keep prompts to detect abuse'));
  });

  it('sends the rule with the summary of a compaction', async () => {
    await start({ compaction: { keepRecentTokens: 10, reserveTokens: 1000 } });
    mkdirSync(dirname(file()), { recursive: true });
    writeFileSync(file(), JSON.stringify({ routing: { zdr: true } }));

    for (const text of [`first ${'word '.repeat(60)}`, 'second']) {
      const before = chats().length;
      await send(text);
      await until('the request', () => chats().length > before);
      await sleep(1000);
    }

    await send('/compact');
    const isSummary = (r) => JSON.stringify(r.body.messages).includes('<conversation>');
    await until('the summary', () => chats().some(isSummary));
    assert.deepEqual(chats().map((r) => r.body.provider), chats().map(() => ({ zdr: true })));
  });

  it('sends the rule with the requests of a subagent, which reads nothing itself', async () => {
    await start();
    mkdirSync(dirname(file()), { recursive: true });
    writeFileSync(file(), JSON.stringify({ routing: { zdr: true } }));
    await send('delegate it');
    await until('the end of the turn', has('Done with tool.'), 30_000);

    const isChild = (r) => JSON.stringify(r.body.messages.at(-1)).includes('CHILD look');
    assert.ok(chats().some(isChild), 'no subagent ran');
    assert.deepEqual(chats().map((r) => r.body.provider), chats().map(() => ({ zdr: true })));
    assert.equal(mock.requests.filter((r) => r.url.endsWith('/credits')).length, 1);
  });

  it('sends nothing while the rules cannot be read, then sends them once the file is fixed', async () => {
    await start({ compaction: { keepRecentTokens: 10, reserveTokens: 1000 } });
    mkdirSync(dirname(file()), { recursive: true });
    writeFileSync(file(), '{"routing": {"zdr": true}');
    await send('hello');
    await until('the reason', () => screen().includes('are blocked until its rules can be read'));
    await until('the end of the turn', has('│ Ready'));
    assert.deepEqual(chats(), [], 'a prompt was sent without the rules');

    writeFileSync(file(), '{"routing": {"zdr": true}}');
    await send(`delegate it ${'word '.repeat(60)}`);
    await until('the reply', has('Done with tool.'), 30_000);
    assert.deepEqual(chats().map((r) => r.body.provider), chats().map(() => ({ zdr: true })));

    writeFileSync(file(), '{"routing":');
    const before = chats().length;
    await send('hello again');
    await until('the request', () => chats().length > before);
    assert.deepEqual(chats().at(-1).body.provider, { zdr: true }, 'the last rules are gone');
    await until('the notice', has('keeps the last rules'));

    await send('delegate more');
    await until('the end of the turn', () => chats().length >= before + 3, 30_000);
    await sleep(1500);
    const child = (r) => JSON.stringify(r.body.messages.at(-1)).includes('CHILD look');
    assert.equal(chats().slice(before).filter(child).length, 0, 'a subagent without rules sent its prompt');
  });

  it('sends no summary of a compaction while the rules cannot be read', async () => {
    await start({ compaction: { keepRecentTokens: 10, reserveTokens: 1000 } });
    for (const text of [`first ${'word '.repeat(60)}`, 'second']) {
      const before = chats().length;
      await send(text);
      await until('the request', () => chats().length > before);
      await sleep(1000);
    }

    mkdirSync(dirname(file()), { recursive: true });
    writeFileSync(file(), '{"routing":');
    const before = chats().length;
    await send('/compact');
    await until('the reason', has('are blocked until its rules can be read'));
    await sleep(1000);
    assert.equal(chats().length, before, 'the summary was sent without the rules');
  });

  it('turns rules in the Routing tab and warns when no provider is left', async () => {
    await start();
    await send('/openrouter routing');
    await until('the rules', has('Zero data retention'));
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

  for (const size of [{ width: 80, height: 24 }, { width: 40, height: 24 }]) {
    it(`fits a terminal of ${size.width} by ${size.height}`, async () => {
      await start({ credits: 23 }, size);
      await send('/openrouter');
      await until('the providers', has('DeepInfra'));
      const frame = () => screen().split('\n').filter((row) => /[╭╰].*[╮╯]/.test(row) && !/main|mode/.test(row));
      const before = frame().map((row) => row.trimEnd().length);
      for (let i = 0; i < 3; i++) {
        assert.match(screen(), /esc close/, 'the help line is gone');
        assert.deepEqual(frame().map((row) => row.trimEnd().length), before, 'the frame changed its size');
        key('Tab');
        await sleep(400);
      }
      type('zzz');
      await until('no match', has('No provider matches'));
      assert.deepEqual(frame().map((row) => row.trimEnd().length), before, 'an empty list has another size');
    });
  }

  it('is drawn again when only the height of the terminal changes', async () => {
    await start();
    await send('/openrouter routing');
    await until('the last rule', has('Clear these rules'));
    resize(120, 22);
    await until('the help line', () => screen().includes('esc close') && !screen().includes('Clear these rules'));
    resize(120, 44);
    await until('the last rule again', has('Clear these rules'));
  });

  it('closes on a click beside it, unless the filter has text', async () => {
    await start();
    await send('/openrouter');
    await until('the providers', has('DeepInfra'));
    type('fire');
    await until('the filter', () => !screen().includes('DeepInfra'));
    type('\x1b[<0;2;2M\x1b[<0;2;2m');
    await sleep(500);
    assert.ok(screen().includes('OpenRouter ─'), 'the filter was lost');
    key('Escape');
    await until('the list', has('DeepInfra'));
    type('\x1b[<0;2;2M\x1b[<0;2;2m');
    await until('the chat', () => !screen().includes('OpenRouter ─'));
  });

  it('sends the key to the address of the provider while another one is in use', async () => {
    mock = await startMockProvider({ get: openRouter() });
    const providers = { openrouter: {
      baseUrl: mock.url, api: 'openai-completions', apiKey: 'secret',
      models: [{ id: model, name: 'Large', contextWindow: 128000, maxTokens: 4096 }],
    } };
    await startMock({ mock, providers, width: 120, height: 44 });
    await until('the composer', has('│ Ready'), 60_000);
    await send('/openrouter account');
    await until('the key', () => mock.requests.some((r) => r.url === '/v1/key'));
  });

  it('opens from the model list', async () => {
    await start();
    key('C-l');
    await until('the models', has('Select model'));
    await until('the key', () => screen().includes('ctrl+o routes') && screen().includes('ctrl+n connect'));
    key('C-o');
    await until('the screen', () => screen().includes('Providers') && screen().includes('SiliconFlow'));
  });
});
