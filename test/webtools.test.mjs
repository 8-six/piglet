// Web tools e2e: crush-web-tools runs web_search against a local SearXNG stand-in and refuses to fetch a local address.
// The faux provider calls the tools with `Run: ext tool`; no request leaves the machine.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { createServer } from 'node:http';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, sleep, until, goCaches, stop } from './tmux.mjs';

let server, second;
let dir = '';
let session = '';
const requests = [], secondRequests = [];

function start(port) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'agent/pig-crush', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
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
    second = createServer((req, res) => {
      secondRequests.push(`${req.method} ${req.url}`);
      res.setHeader('content-type', 'application/json');
      res.end(JSON.stringify({ results: [{ title: 'Second Backend Title', url: 'https://example.com/b', content: 'other' }] }));
    });
    await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
    await new Promise((resolve) => second.listen(0, '127.0.0.1', resolve));
    start(server.address().port);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
  });
  after(() => {
    stop();
    server.close();
    second.close();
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

  it('uses the active provider override backend', async () => {
    const url = (port) => `http://127.0.0.1:${port}`;
    writeFileSync(join(dir, 'agent', 'pig-crush', 'web-tools.json'), JSON.stringify({
      enabled: true, backend: 'searxng', searxngUrl: url(server.address().port),
      providers: { 'test-faux': { enabled: true, mode: 'backend', backend: 'searxng', searxngUrl: url(second.address().port) } },
    }));
    requests.length = 0;
    secondRequests.length = 0;
    await submit(`Run: ext tool web_search ${JSON.stringify({ query: 'pig crush override' })}`);
    await until('the second backend', () => secondRequests.length === 1, 30_000);
    assert.equal(requests.length, 0);
    assert.match(secondRequests[0], /^GET \/search\?format=json&q=pig\+crush\+override/);
    await until('the second result', () => screen().includes('Second Backend Title'), 30_000);
  });

  it('turns the active provider off when its mode is off', async () => {
    writeFileSync(join(dir, 'agent', 'pig-crush', 'web-tools.json'), JSON.stringify({
      enabled: true, backend: 'searxng', searxngUrl: `http://127.0.0.1:${server.address().port}`,
      providers: { 'test-faux': { mode: 'off' } },
    }));
    requests.length = 0;
    secondRequests.length = 0;
    await submit(`Run: ext tool web_search ${JSON.stringify({ query: 'pig crush off' })}`);
    await until('the off error', () => screen().includes('Tool web_search not found') || screen().includes('web_search is off'), 30_000);
    assert.equal(requests.length + secondRequests.length, 0);
  });

  it('edits a provider row in the Web Tools settings page', async () => {
    writeFileSync(join(dir, 'agent', 'pig-crush', 'web-tools.json'), JSON.stringify({ enabled: false }));
    type('/settings');
    await sleep(400);
    enter();
    await until('settings', () => screen().includes('Settings'), 30_000);
    for (let i = 0; i < 12 && !screen().includes('Search backend'); i += 1) {
      key('Tab');
      await sleep(150);
    }
    await until('the Web Tools page', () => screen().includes('Search backend'), 10_000);
    for (let i = 0; i < 4; i += 1) key('Down');
    await until('the provider enabled row', () => screen().includes('enables this provider even while'), 10_000);
    enter();
    const file = join(dir, 'agent', 'pig-crush', 'web-tools.json');
    const wait = Date.now() + 10_000;
    while (Date.now() < wait) {
      if (JSON.parse(readFileSync(file, 'utf8')).providers?.claude?.enabled === true) return;
      await sleep(100);
    }
    assert.fail(`provider row not written: ${readFileSync(file, 'utf8')}\n${screen()}`);
  });
});
