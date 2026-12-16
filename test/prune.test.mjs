// Prune e2e: drives the built pig-crush binary in tmux; the faux provider calls crush_compress with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, liveDir, liveFiles, liveState, until, goCaches, stopSession, stop } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session);

function start(width, height, flags = '') {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  if (!dir) {
    dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
    for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
    writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
    mkdirSync(join(dir, 'agent', 'pig-crush'));
    writeFileSync(join(dir, 'agent', 'pig-crush', 'prune.json'), JSON.stringify({ compress: { enabled: true } }));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' ${flags} --model test-faux/faux-1`);
}

const compress = (ids, summary) => `Run: ext tool crush_compress ${JSON.stringify({ tool_call_ids: ids, summary })}`;

describe('prune', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => rows().some((row) => / > Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
    await sleep(1500);
  });
  after(stop);

  it('completes prune arguments', async () => {
    type('/prune ');
    await until('the prune choices', () => ['now', 'on', 'off'].every((choice) => rows().some((row) => new RegExp(`\\b${choice}\\b`).test(row))));
    key('C-u');
    await until('the composer to clear', () => !screen().includes('/prune'));
  });

  it('runs /prune off with one Enter', async () => {
    type('/prune off');
    await sleep(300);
    enter();
    await until('the paused prune line', () => screen().includes('Prune paused'), 30_000);
    assert.equal(liveState().prune?.paused, true);
    type('/prune on');
    await sleep(300);
    enter();
    await until('pruning on again', () => liveState().prune?.paused === false, 30_000);
  });

  it('relays its figures and its settings page into the live file', async () => {
    await until('the prune report', () => liveFiles().length === 1 && liveState().prune?.enabled === true, 30_000);
    const live = liveState();
    assert.equal(live.prune.cap.maxTokens, 350000);
    assert.equal(live.prune.compress.enabled, true);
    const page = live.settingsTabs.find((tab) => tab.id === 'crush-cache-aware-prune');
    assert.ok(page, 'the Pruning page is relayed');
    const keys = page.groups.flatMap((group) => group.fields.map((field) => field.key));
    assert.equal(keys.length, 16);
    assert.ok(page.groups.every((group) => group.fields.every((field) => field.help && field.default !== undefined)));
  });

  it('draws a compress call as a compact block with its summary', async () => {
    const prompt = compress(['call-1', 'call-2'], 'kept the paths');
    type(prompt);
    await until('the compress prompt', () => screen().includes('Run: ext tool crush_compress') && screen().includes('kept the paths'));
    enter();
    await until('the prompt to be submitted', () => !rows().some((row) => row.includes('> Run: ext tool crush_compress')));
    await until('the summary', () => screen().includes('kept the paths'), 30_000);
    await until('the result', () => screen().includes('Compressed the output of 2 tool call(s)'), 30_000);
    assert.ok(!screen().includes('tool_call_ids=['), 'the raw argument line is gone');
  });

  it('counts the compressed outputs in the report', async () => {
    await until('the count', () => liveState().prune?.compress?.results === 2, 30_000);
    assert.equal(liveState().prune.applied.results.compress, 2);
  });
});
