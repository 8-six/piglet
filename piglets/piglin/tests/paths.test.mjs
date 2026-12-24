// The files of piglin: each kind in its XDG base directory, and ~/.pig never created.

import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, afterEach, before, beforeEach, describe, it } from 'node:test';

import { startMockProvider } from './mock_provider.mjs';
import { binary, enter, has, key, plainIcons, screen, sleep, stop, stopSession, tmux, type, until, use } from './tmux.mjs';

let mock;
let home;

const config = () => join(home, '.config', 'piglin');
const data = () => join(home, 'data', 'piglin');
const state = () => join(home, '.local', 'state', 'piglin');
const cache = () => join(home, '.cache', 'piglin');

function prepare() {
  home = mkdtempSync(join(tmpdir(), 'piglin-paths-'));
  mkdirSync(config(), { recursive: true });
  writeFileSync(join(config(), 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  writeFileSync(join(config(), 'models.json'), JSON.stringify({ providers: {
    mock: {
      baseUrl: mock.url, api: 'openai-completions', apiKey: 'mock',
      models: [{
        id: 'mock-1', name: 'Mock Model', reasoning: true, input: ['text'],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096,
      }],
    },
  } }));
  plainIcons(config());
}

// launch opens piglin in the home directory, where the project directory would be ~/.pig too. Only XDG_DATA_HOME is set.
async function launch(flags = '') {
  const env = {
    HOME: home, XDG_DATA_HOME: join(home, 'data'), TERM: 'xterm-256color', COLORTERM: 'truecolor',
    PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  const unset = ['PIG_HOME', 'PIG_CODING_AGENT_DIR', 'XDG_CONFIG_HOME', 'XDG_STATE_HOME', 'XDG_CACHE_HOME']
    .map((name) => `-u ${name}`).join(' ');
  const session = `piglin-${process.pid}-${Date.now() % 100000}`;
  use(session, home);
  tmux('new-session', '-d', '-s', session, '-x', '120', '-y', '40', '-c', home,
    `env ${unset} ${exports} '${binary}' ${flags} --model mock/mock-1`);
  await until('the composer', has('mode default'), 60_000);
  await sleep(1500);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const files = (dir) => (existsSync(dir) ? readdirSync(dir, { recursive: true }).map(String) : []);

describe('the files of piglin', () => {
  before(async () => { mock = await startMockProvider(); });
  after(async () => { await mock.close(); });
  beforeEach(prepare);
  afterEach(stop);

  it('go to the XDG directories, and --continue finds the session and its to-dos', async () => {
    await launch();
    await submit('todo');
    await until('the to-dos', has('0/2 to-dos'), 30_000);
    await submit('background');
    await until('the job', has('1 job'), 30_000);
    await until('the session', () => files(join(data(), 'sessions')).some((f) => f.endsWith('.jsonl')), 10_000);
    stopSession();

    assert.ok(files(join(state(), 'pig-background', 'bash')).some((f) => f.endsWith('.log')), 'the log of the job');
    assert.ok(files(join(state(), 'pig-durable', 'locks')).length > 0, 'the lock of the session');
    assert.ok(existsSync(join(data(), 'auth.json')), 'the logins');
    assert.ok(existsSync(join(cache(), 'docs')), 'the documentation');
    assert.deepEqual(files(config()).filter((f) => !/^(settings|models)\.json$|^piglin(\/settings\.json)?$/.test(f)), [],
      'only settings are in the configuration directory');

    await launch('--continue');
    await until('the question about the cut job', has('Resume 1 bash job?'), 30_000);
    key('Escape');
    await until('the old message', has('│ background'), 30_000);
    await until('the to-dos', has('0/2 to-dos'), 10_000);
    assert.ok(!existsSync(join(home, '.pig')), '~/.pig exists');
  });
});

describe('the first opening', () => {
  after(stop);

  it('goes to the chat, and asks about the project in the words of piglin', async () => {
    home = mkdtempSync(join(tmpdir(), 'piglin-paths-'));
    const project = join(home, 'project');
    mkdirSync(join(project, '.pig'), { recursive: true });
    writeFileSync(join(project, '.pig', 'settings.json'), '{}');
    const session = `piglin-${process.pid}-${Date.now() % 100000}`;
    use(session, home);
    // env -i: a key in the environment of the machine is a provider.
    tmux('new-session', '-d', '-s', session, '-x', '80', '-y', '24', '-c', project,
      `env -i HOME='${home}' TERM=xterm-256color COLORTERM=truecolor PATH=/usr/bin:/bin '${binary}'`);
    await until('the question', has('╭─ Trust project folder?'), 60_000);
    assert.match(screen(), /This allows piglin to load \.pig/);
    assert.match(screen(), /↑\/↓ choose • enter select • esc cancel/);
    enter();
    await until('the composer', has('mode default'), 60_000);
    assert.doesNotMatch(screen(), /PiG|Welcome/);
    assert.ok(!existsSync(join(home, '.pig')), '~/.pig exists');
  });
});
