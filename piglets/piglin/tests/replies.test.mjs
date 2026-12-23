// Replies e2e: what the chat keeps of a prompt, a model, an error and a cancelled turn, against a mock provider.
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { after, before, describe, it } from 'node:test';
import { enter, has, key, rows, screen, sleep, startMock, stop, tmux, type, until } from './tmux.mjs';

const item = 'the first item is long enough to wrap in a chat column of the usual width and to go on under its own text';
const reply = `- ${item}\n\n| a | b |\n|---|---|\n| x | y |\n\nend of the reply`;

// startServer answers "slow" without an end, "overloaded" with HTTP 529 and anything else with reply.
async function startServer() {
  const server = createServer((req, res) => {
    let raw = '';
    req.on('data', (chunk) => { raw += chunk; });
    req.on('end', () => {
      if (req.method === 'GET') { res.end(JSON.stringify({ object: 'list', data: [] })); return; }
      const last = JSON.stringify(JSON.parse(raw).messages.at(-1));
      if (last.includes('overloaded')) {
        res.writeHead(529, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: { message: 'too many requests now', type: 'overloaded_error' } }));
        return;
      }
      res.writeHead(200, { 'content-type': 'text/event-stream' });
      const send = (delta, end = null) => res.write(`data: ${JSON.stringify({
        id: 'x', object: 'chat.completion.chunk', model: 'm', choices: [{ index: 0, delta, finish_reason: end }],
      })}\n\n`);
      send({ role: 'assistant', content: last.includes('slow') ? 'thinking it over' : reply });
      if (last.includes('slow')) return;
      send({}, 'stop');
      res.write('data: [DONE]\n\n');
      res.end();
    });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  return { url: `http://127.0.0.1:${server.address().port}/v1`, close: () => { server.closeAllConnections(); server.close(); } };
}

const row = (pattern) => rows().find((line) => pattern.test(line));
const say = async (text) => { type(text); await sleep(200); enter(); };
const ready = () => until('the empty editor', () => /│ {2}Ready/.test(screen()), 60_000);

describe('replies', () => {
  let mock;

  before(async () => {
    mock = await startServer();
    await startMock({ mock, width: 100, height: 60, models: ['mock-1', 'mock-2'] });
    await ready();
    await sleep(1500);
  });
  after(() => { stop(); mock?.close(); });

  it('keeps the line breaks and indents of a pasted prompt', async () => {
    tmux('set-buffer', '-b', 'piglin-paste', 'def f(x):\n    return x\ndone');
    tmux('paste-buffer', '-p', '-d', '-b', 'piglin-paste', '-t', tmux('list-sessions', '-F', '#{session_name}')
      .split('\n').find((name) => name.startsWith(`piglin-${process.pid}-`)));
    await sleep(300);
    enter();
    await until('the answer', has('end of the reply'), 30_000);
    assert.match(screen(), /› def f\(x\):\s*\n\s+return x\s*\n\s+done\s*\n/);
    assert.equal(row(/return x/).search(/\S/), row(/done/).search(/\S/) + 4);
  });

  it('wraps an item under its text and keeps a table as wide as its content', async () => {
    assert.equal(row(/the first item/).indexOf('the'), row(/its own text|own text|text\s*$/).search(/\S/), screen());
    assert.ok(row(/^\s*───┼───\s*$/), screen());
  });

  it('keeps the model of a reply after a switch', async () => {
    await say('/model mock/mock-2');
    await sleep(1000);
    enter(); // in the selector, filtered to the model
    await until('the second model', () => /╰─ .*Mock Model mock-2/.test(screen()));
    await ready();
    await say('again');
    await until('the second footer', () => row(/mock \/ Mock Model mock-2 · /), 30_000);
    assert.ok(row(/mock \/ Mock Model · /), screen());
  });

  it('says a turn the user stopped was cancelled, without an error', async () => {
    await say('slow');
    await until('the reply to start', has('thinking it over'), 30_000);
    await sleep(300);
    key('Escape');
    await until('the word', has('Cancelled'));
    assert.ok(!screen().includes('Operation aborted') && !/│ Error/.test(screen()), screen());
    await ready();
  });

  it('shows one error for all attempts, in words and with a next step', async () => {
    await say('overloaded');
    await until('the last attempt', has('attempt 4'), 60_000);
    await sleep(1500);
    assert.equal(screen().split('too many requests now').length, 2, screen());
    assert.ok(row(/│ too many requests now \(529\)/), screen());
    assert.ok(has('/model to switch')(), screen());
  });
});
