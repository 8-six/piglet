// Prune e2e: drives the built piglin binary in tmux; the faux provider calls compress with `Run: ext tool`.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, liveDir, liveFiles, liveState, until, goCaches, stopSession, stop, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session);

function start(width, height, flags = '') {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  if (!dir) {
    dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
    for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
    writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({
      theme: 'dark', defaultProjectTrust: 'always', compaction: { keepRecentTokens: 100 },
    }));
    mkdirSync(join(dir, 'agent', 'pig-prune'), { recursive: true });
    writeFileSync(join(dir, 'agent', 'pig-prune', 'prune.json'), JSON.stringify({ compress: { enabled: true } }));
    writeFileSync(join(dir, 'work', 'big-one.txt'), bigText('ONE'));
    writeFileSync(join(dir, 'work', 'big-two.txt'), bigText('TWO'));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' ${flags} --model test-faux/faux-1`);
}

const compress = (ids, summary) => `Run: ext tool compress ${JSON.stringify({ tool_call_ids: ids, summary })}`;
// composer joins the editor's wrapped rows, so a prompt reads whole wherever it wraps.
const composer = () => rows().map((row) => row.replace(/^\s*(?:>|:::) ?/, '').trimEnd()).join('');
const readFile = (path) => `Run: ext tool read ${JSON.stringify({ path })}`;
const projectFile = () => join(dir, 'work', '.pi', 'pig-prune.json');

function bigText(name) {
  return Array.from({ length: 100 }, (_, i) => `${name}-${String(i).padStart(3, '0')} `.padEnd(90, 'x')).join('\n') + `\nEND-${name}\n`;
}

const ask = async (prompt, marker) => {
  type(prompt);
  await sleep(150);
  enter();
  await until('the prompt to be submitted', () => !rows().some((row) => row.includes(`> ${prompt.slice(0, 24)}`)));
  await until(marker, () => screen().includes(marker), 30_000);
  await sleep(300);
};

const command = async (text) => {
  type(text);
  await sleep(200);
  enter();
  await until(`${text} to submit`, () => !rows().some((row) => row.includes(`│ ${text}`)));
  await sleep(300);
};

describe('prune', () => {
  before(async () => {
    start(140, 50);
    await until('the editor', () => rows().some((row) => /│ {2}Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
    await sleep(1500);
  });
  after(stop);

  it('checks every protected tool against the running session registry', async () => {
    assert.ok(!screen().includes('protected tools are not registered'), screen());
  });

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
    await until('the paused prune', () => liveState().prune?.paused === true, 30_000);
    await until('the prune off chip', () => screen().includes('prune off'), 10_000);
    type('/prune on');
    await sleep(300);
    enter();
    await until('pruning on again', () => liveState().prune?.paused === false, 30_000);
  });

  it('relays its figures and its settings page into the live file', async () => {
    await until('the prune report', () => liveFiles().length === 1 && liveState().prune?.enabled === true, 30_000);
    const live = liveState();
    assert.equal(live.prune.cap.maxTokens, 128000 - 16384);
    assert.equal(live.prune.cap.window, 128000);
    assert.equal(live.prune.cap.active, true);
    assert.equal(live.prune.compress.enabled, true);
    const page = live.settingsTabs.find((tab) => tab.id === 'pig-prune');
    assert.ok(page, 'the Pruning page is relayed');
    const keys = page.groups.flatMap((group) => group.fields.map((field) => field.key));
    assert.equal(keys.length, 17);
    assert.ok(page.groups.every((group) => group.fields.every((field) => field.help && field.default !== undefined)));
  });

  it('reads two files so compression has real tool calls', async () => {
    await ask(readFile('big-one.txt'), 'END-ONE');
    await ask(readFile('big-two.txt'), 'END-TWO');
  });

  it('draws a compress call as a compact block with its summary', async () => {
    const prompt = compress(['call_test_faux_1', 'call_test_faux_2'], 'kept the paths');
    type(prompt);
    await until('the compress prompt', () => composer().includes('Run: ext tool compress') && composer().includes('kept the paths'));
    enter();
    await until('the prompt to be submitted', () => !rows().some((row) => row.includes('> Run: ext tool compress')));
    await until('the summary', () => screen().includes('kept the paths'), 30_000);
    await until('the result', () => screen().includes('Compressed the output of 2 tool call(s)'), 30_000);
    assert.ok(!screen().includes('tool_call_ids=['), 'the raw argument line is gone');
  });

  it('counts the compressed outputs in the report', async () => {
    await until('the count', () => liveState().prune?.compress?.results === 2, 30_000);
    assert.equal(liveState().prune.applied.results.compress, 2);
  });

  it('recalls what a compaction took out of the context', async () => {
    await command('/compact');
    await until('the compaction', () => screen().includes('Compacted from'), 30_000);
    type(`Run: ext tool recall ${JSON.stringify({ query: 'END-ONE' })}`);
    await sleep(300);
    enter();
    await until('the matches', () => /[1-9]\d* match(es)? before the last compaction/.test(screen()), 30_000);
    assert.ok(rows().some((row) => row.includes('recall  "END-ONE"')), screen());
  });

  it('warns on reload about unregistered protected tools and invalid settings', async () => {
    const project = projectFile();
    mkdirSync(dirname(project), { recursive: true });
    writeFileSync(project, JSON.stringify({ protect: { tools: ['ghost_tool'] } }));
    await command('/prune reload');
    await until('the missing protected tool warning',
      () => screen().includes('protected tools are not registered: ghost_tool'), 30_000);
    writeFileSync(project, JSON.stringify({ enabled: 'yes' }));
    await command('/prune reload');
    await until('the invalid settings warning', () => screen().includes('must be true or false'), 30_000);
    await until('the reported settings error',
      () => liveState().prune?.settings?.errors?.some((text) => text.includes('enabled')), 30_000);
    writeFileSync(project, JSON.stringify({}));
  });
});
