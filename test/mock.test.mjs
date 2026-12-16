// Mock provider e2e: drives the built pig-crush binary in tmux against the reusable OpenAI-compatible mock provider
// from ./mock_provider.mjs, configured through the agent's models.json. No request leaves the machine.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { type, enter, screen, rows, rowOf, workDir, sleep, until, startMock, stop } from './tmux.mjs';

let mock;

describe('mock provider', () => {
  before(async () => {
    ({ mock } = await startMock());
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });

  after(async () => {
    stop();
    await mock.close();
  });

  it('streams a reply and shows the speed and cache figures', async () => {
    type('hello');
    await sleep(150);
    enter();
    await until('the streamed reply', () => screen().includes('OK from mock model.'), 30_000);
    await until('the speed figure', () => /\d+\.\d+ tok\/s/.test(screen()), 30_000);
    await until('the cache figure', () => /60\.00% hit/.test(screen()), 30_000);
    const posts = mock.requests.filter((request) => request.method === 'POST');
    assert.equal(posts.length, 1, JSON.stringify(mock.requests.map((request) => request.url)));
    assert.match(posts[0].url, /\/chat\/completions$/);
  });

  it('answers a 429 when the prompt asks for it', async () => {
    mock.failNext(429);
    type('429');
    await sleep(150);
    enter();
    await until('the rate-limit error', () => /429|rate.?limit/i.test(screen()), 30_000);
  });

  it('counts blank lines in the read card header and shows them in the expanded body', async () => {
    writeFileSync(join(workDir(), 'main.go'),
      'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("hi") }\n');
    type('read main.go');
    await sleep(150);
    enter();
    await until('the read card header', () => rows().some((row) => row.includes('View main.go') && row.includes('5 lines')),
      30_000);
    assert.ok(!rows().some((row) => row.includes('View main.go') && row.includes('4 lines')), screen());

    const click = (text) => {
      const row = rowOf(text);
      const column = rows()[row - 1].indexOf(text) + 1;
      type(`\x1b[<0;${column};${row}M`);
      type(`\x1b[<0;${column};${row}m`);
    };
    click('View main.go');
    const numbered = (n) => rows().map((row) => row.slice(0, 80).trimEnd())
      .find((row) => new RegExp(`^\\s+${n}(?:  |$)`).test(row));
    await until('the expanded body', () => numbered(5)?.endsWith('func main() { fmt.Println("hi") }'), 10_000);
    assert.equal(numbered(1), '      1  package main', screen());
    assert.equal(numbered(2), '      2', screen());
    assert.equal(numbered(3), '      3  import "fmt"', screen());
    assert.equal(numbered(4), '      4', screen());
    assert.equal(numbered(5), '      5  func main() { fmt.Println("hi") }', screen());
  });

  it('draws a finished background job as a card, not a raw tag', async () => {
    type('background sleep 3');
    await sleep(150);
    enter();
    await until('the job to start', () => screen().includes('Started background job'), 30_000);
    await until('the finished job card', () => rows().some((row) =>
      row.includes('Bash job') && row.includes('finished (exit 0)')), 30_000);
    await until('the job output in the card', () => screen().includes('bg-done'), 10_000);
    assert.ok(!screen().includes('[crush-bg-tasks]'), `raw message tag shows\n${screen()}`);
  });
});

describe('PiG commands on an empty chat', () => {
  let provider;

  before(async () => {
    ({ mock: provider } = await startMock());
    await until('the editor', () => rows().some((row) => / > Ready(?:!|\.\.\.|\?| for instructions)/.test(row)),
      60_000);
    await sleep(1500);
  });

  after(async () => {
    stop();
    await provider?.close();
  });

  it('shows /session output before any message', async () => {
    assert.ok(!screen().includes('Session Info'), screen());
    type('/session');
    await sleep(150);
    enter();
    await until('the session info', () => screen().includes('Session Info'), 10_000);
    assert.ok(screen().includes('Messages'), screen());
  });
});
