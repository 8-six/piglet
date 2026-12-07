// Web tools e2e: crush-web-tools runs web_search against a local SearXNG stand-in and refuses to fetch a local address.
// The faux provider calls the tools with `Run: ext tool`; no request leaves the machine.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { createServer } from 'node:http';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, screen, sleep, until, goCaches, stop } from './tmux.mjs';

let server;
const requests = [];

function start(port) {
  const session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  const dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'agent/pig-crush', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark' }));
  writeFileSync(join(dir, 'agent', 'pig-crush', 'web-tools.json'),
    JSON.stringify({ enabled: true, backend: 'searxng', searxngUrl: `http://127.0.0.1:${port}` }));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', '140', '-y', '50', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

describe('web tools', () => {
  before(async () => {
    server = createServer((req, res) => {
      requests.push(`${req.method} ${req.url}`);
      res.setHeader('content-type', 'application/json');
      res.end(JSON.stringify({ results: [{ title: 'Local Result Title', url: 'https://example.com/a', content: 'snippet' }] }));
    });
    await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
    start(server.address().port);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(() => {
    stop();
    server.close();
  });

  it('searches with one GET to the configured backend', async () => {
    await submit(`Run: ext tool web_search ${JSON.stringify({ query: 'pig crush' })}`);
    await until('the result', () => screen().includes('Local Result Title'), 30_000);
    assert.equal(requests.length, 1, requests.join('\n'));
    assert.match(requests[0], /^GET \/search\?format=json&q=pig/);
  });

  it('refuses to fetch a local address', async () => {
    await submit(`Run: ext tool web_fetch ${JSON.stringify({ url: `http://127.0.0.1:${server.address().port}/` })}`);
    await until('the refusal', () => screen().includes('private or local address'), 30_000);
    assert.equal(requests.length, 1, 'the fetch reached the local server');
  });
});
