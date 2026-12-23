// Agents e2e: the count on the box, the subagents page, the Agents overlay and the Agents page of /settings from a
// live-file fixture, then the real extension: its report in the live file and the silent mode switch.
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, sleep, has, rowOf, liveDir, liveFiles, liveState, until, goCaches, stop, overlayOpen, plainIcons } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const sgr = (button, column, row, suffix = 'M') => type(`\x1b[<${button};${column};${row}${suffix}`);

// start opens piglin in a fresh temporary home. A live-file fixture replaces the extension's file when makeLive is
// given; files are written into the working directory first.
function start(width, height, { makeLive, files = {} } = {}) {
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'piglin-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  for (const [name, text] of Object.entries(files)) writeFileSync(join(dir, 'work', name), text);
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  if (makeLive) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(makeLive(dir)));
    env.PIGLIN_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  sgr(0, column, row);
  sgr(0, column, row, 'm');
};

const openAgents = async () => {
  key('C-p');
  await until('the commands', () => screen().includes('Switch model'));
  type('agents');
  await until('the filter', () => screen().includes('Agents') && !screen().includes('Switch model'));
  enter();
  await until('the overlay', has('enter open'));
};

const agentsFile = () => join(dir, 'agents.json');
const stored = () => JSON.parse(readFileSync(agentsFile(), 'utf8'));
const ago = (ms) => Date.now() - ms;
const foot = () => rows().findLast((row) => row.trimStart().startsWith('╰─ mode ')) ?? '';

const live = (at, extra = 0) => ({
  updatedAt: 1,
  agents: {
    mode: 'plan', cycleKey: 'alt+a', maxConcurrent: 4,
    modes: [
      { name: 'plan', description: 'Plans without changing files.', role: 'primary', source: 'built-in:plan.mode', active: true },
      { name: 'explore', description: 'Searches the code.', role: 'subagent', source: 'built-in:subagent-explore.mode' },
    ],
    runs: [
      ...Array.from({ length: extra }, (_, i) => ({
        id: `bulk-${i}`, mode: 'general', description: `bulk task ${i}`, status: 'done', started: ago(600_000), ended: ago(590_000), turns: 1,
      })),
      { id: 'explore-2', mode: 'explore', description: 'find the parser', status: 'running', started: ago(75_000), tokens: 12300, turns: 3, tool: 'grep', prompt: 'Find where the parser lives' },
      { id: 'general-1', mode: 'general', description: 'fix tests', status: 'done', started: ago(300_000), ended: ago(240_000), turns: 4, report: 'All tests pass now.', prompt: 'Fix the failing tests' },
    ],
  },
  settingsTabs: [{
    id: 'pig-agents', title: 'Agents', order: 60, file: join(at, 'agents.json'), note: 'Saved to the file.',
    groups: [{
      title: 'Subagents',
      fields: [
        { key: 'defaultMode', label: 'Start in mode', help: 'The primary mode a session starts in.', type: 'string', default: '' },
        { key: 'subagents.maxConcurrent', label: 'Running at once', help: 'Runs that go at once.', type: 'int', min: 1, max: 32, default: 4 },
        { key: 'subagents.background', label: 'Run in background', help: 'Start runs asynchronously.', type: 'bool', default: true },
      ],
    }],
  }],
});

describe('agents (live file fixture)', () => {
  afterEach(stop);

  it('shows the running subagent count and current mode on the bottom border', async () => {
    start(140, 50, { makeLive: live });
    await until('the count', () => screen().includes('▸ 1 subagent running'), 60_000);
    assert.ok(foot().includes('mode plan'), screen());
  });

  it('opens the subagents page from a click on the count, and the overlay from ctrl+p; escape closes each', async () => {
    start(140, 50, { makeLive: live });
    await until('the count', () => screen().includes('1 subagent running'), 60_000);
    click('1 subagent running');
    await until('the subagents page', () => screen().includes('1 running') && screen().includes('explore  find the parser'));
    key('Escape');
    await until('the page to close', () => !screen().includes('find the parser'));
    await openAgents();
    for (const want of ['Agents', 'primary', '→ ● plan', 'm switch mode', 'alt+w', 'esc close']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
    key('Escape');
    await until('closed', () => !screen().includes('enter open'));
  });

  it('drills into a run on alt+w and goes back one level with escape', async () => {
    start(140, 50, { makeLive: live });
    await until('the count', () => screen().includes('1 subagent running'), 60_000);
    key('M-w');
    await until('the runs', () => has('1 running · 1 ended')() && has('general  fix tests')());
    assert.ok(has('x stop')(), screen());
    enter();
    await until('the run page', has('Find where the parser lives'));
    for (const want of ['Subagent · explore', '3 turns', 'grep', 'esc back']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
    key('Escape');
    await until('the list', has('general  fix tests'));
    key('Down');
    await until('an ended run', () => !has('x stop')());
    enter();
    await until('its report', has('All tests pass now.'));
    key('Escape');
    await until('the list again', has('1 running · 1 ended'));
    key('Escape');
    await until('closed', () => !has('general  fix tests')());
  });

  it('scrolls the runs with the cursor and lights a mode under the pointer', async () => {
    start(140, 30, { makeLive: (at) => live(at, 40) });
    await until('the count', () => screen().includes('1 subagent running'), 60_000);
    key('M-w');
    await until('the runs', has('bulk task 0'));
    key('End');
    await until('the last run', has('general  fix tests'));
    key('Escape');
    await until('closed', () => !has('general  fix tests')());
    await openAgents();
    const row = rowOf('explore  subagent'); // the cursor is on the other one
    const before = colored()[row - 1];
    sgr(35, rows()[row - 1].indexOf('explore') + 1, row);
    await until('the hover colour', () => colored()[row - 1] !== before);
  });

  it('lists the Agents and Switch mode entries in ctrl+p', async () => {
    start(140, 50, { makeLive: live });
    await until('the count', () => screen().includes('1 subagent running'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch model'));
    type('mode');
    await until('the entry', () => /Switch mode(?!l)/.test(screen()));
  });

  it('draws the Agents page of /settings and writes its fields to the file', async () => {
    start(140, 50, { makeLive: live });
    await until('the count', () => screen().includes('1 subagent running'), 60_000);
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    tmux('send-keys', '-t', session, '-l', '\x1b[Z');
    await until('the page', () => ['Running at once', 'The primary mode a session starts in.'].every((text) => screen().includes(text)));
    key('Down');
    key('Right');
    await until('the number steps', () => existsSync(agentsFile()) && stored().subagents?.maxConcurrent === 5);
    key('Down');
    enter();
    await until('the switch flips', () => stored().subagents?.background === false);
    key('C-r');
    await until('the switch resets', () => stored().subagents?.background === undefined);
  });
});

describe('agents (the extension)', () => {
  afterEach(stop);

  it('shows default at startup on the box and switches to plan on alt+a', async () => {
    start(140, 50);
    await until('the editor', () => rows().some((row) => /│ {2}Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
    await until('the report', () => liveFiles().length === 1 && liveState().agents?.modes?.length >= 3, 60_000);
    const report = liveState().agents;
    assert.equal(report.mode, 'default');
    assert.deepEqual(report.modes.map((mode) => [mode.name, mode.role]).sort(),
      [['default', 'all'], ['explore', 'all'], ['plan', 'all']]);
    assert.equal(report.maxConcurrent, 4);
    const tabs = liveState().settingsTabs ?? [];
    const permissions = tabs.find((tab) => tab.id === 'pig-agents-permissions');
    const agents = tabs.find((tab) => tab.id === 'pig-agents');
    assert.equal(permissions?.title, 'Permissions');
    assert.equal(permissions?.order, 45);
    assert.equal(agents?.title, 'Agents');
    assert.equal(agents?.order, 60);

    await until('default mode at startup', () => foot().includes('mode default'), 30_000);
    tmux('send-keys', '-t', session, '-l', '\x1b[97;3u'); // alt+a in the kitty form
    await until('the mode is active', () => liveFiles().length === 1 && liveState().agents?.mode === 'plan', 30_000);
    await until('the mode on the box', () => foot().includes('mode plan'), 30_000);
    assert.ok(!overlayOpen(), `nothing opened\n${screen()}`);
  });

  it('switches to the next mode on shift+tab and keeps the draft', async () => {
    start(140, 50);
    await until('the editor', () => rows().some((row) => /│ {2}Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
    await until('default mode at startup', () => foot().includes('mode default'), 60_000);
    tmux('send-keys', '-t', session, '-l', 'draft');
    tmux('send-keys', '-t', session, 'BTab');
    await until('plan', () => foot().includes('mode plan'), 30_000);
    tmux('send-keys', '-t', session, '-l', '\x1b[9;2u'); // shift+tab in the kitty form
    await until('explore', () => foot().includes('mode explore'), 30_000);
    assert.ok(rows().some((row) => row.includes('│  draft')), `the draft is kept\n${screen()}`);
  });

  it('opens the mode picker from the bottom border and switches to the chosen primary mode', async () => {
    start(140, 50);
    await until('the mode report', () => liveFiles().length === 1 && liveState().agents?.modes?.length > 0, 60_000);
    await until('the editor', () => rows().some((row) => /│ {2}Ready(?:!|\.\.\.|\?| for instructions)/.test(row)), 60_000);
    await until('the bottom border', () => foot().includes('mode default'));
    click('mode default');
    await until('the picker', has('Switch mode'));
    assert.match(screen(), /→ ● default/);
    assert.ok(screen().includes('explore'), screen());
    type('plan');
    await until('the filtered plan choice', () => rows().some((row) => /→\s+plan/.test(row)));
    key('Enter');
    await until('the selected mode', () => foot().includes('mode plan') && !overlayOpen(), 30_000);
  });
});
