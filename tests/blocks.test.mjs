import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Composer image blocks, tool blocks and the model overlay e2e: drives the built pig-crush binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';

const binary = process.env.PIG_CRUSH_BINARY;
if (!binary) throw new Error('PIG_CRUSH_BINARY must name the built pig-crush binary (just test-e2e sets it)');

let session = '';
let dir = '';
const tmux = (...args) => execFileSync('tmux', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const type = (text) => tmux('send-keys', '-t', session, '-l', text);
const enter = () => tmux('send-keys', '-t', session, 'Enter');
const key = (name) => tmux('send-keys', '-t', session, name);
const screen = () => tmux('capture-pane', '-p', '-t', session);
const rows = () => screen().split('\n');
const resize = (x, y) => tmux('resize-window', '-t', session, '-x', String(x), '-y', String(y));
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const has = (text) => () => screen().includes(text);
const rowOf = (text) => rows().findIndex((row) => row.includes(text)) + 1;

async function until(what, ready, ms = 20_000) {
  const deadline = Date.now() + ms;
  while (!ready()) {
    assert.ok(Date.now() < deadline, `timed out waiting for ${what}\n--- screen ---\n${screen()}`);
    await sleep(50);
  }
}

function goCaches() {
  const [GOCACHE, GOMODCACHE] = execFileSync('go', ['env', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }).trim().split('\n');
  return { GOCACHE, GOMODCACHE };
}

function start(width, height, { settings, live } = {}) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark' }));
  if (settings) {
    mkdirSync(join(dir, 'agent', 'pig-crush'));
    writeFileSync(join(dir, 'agent', 'pig-crush', 'settings.json'), JSON.stringify(settings));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.PIG_CRUSH_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

function stop() {
  try { tmux('kill-session', '-t', session); } catch { /* already gone */ }
  rmSync(dir, { recursive: true, force: true });
}

const open = async (options, width = 140, height = 40) => {
  start(width, height, options);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
};

const imagePath = '/tmp/pi-clipboard-123e4567-e89b-12d3-a456-426614174000.png';
const csi = (sequence) => tmux('send-keys', '-t', session, '-l', sequence);
const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};
const storedSettings = () => join(dir, 'agent', 'pig-crush', 'settings.json');

describe('image blocks in the composer', () => {
  afterEach(stop);

  it('draws a pasted image path as one block that moves and deletes as a unit', async () => {
    await open();
    type(`see ${imagePath}`);
    await until('the block', has('▣ image #1'));
    assert.ok(!screen().includes('pi-clipboard'), `the path stays out of view\n${screen()}`);
    csi('\x1b[1;1:1D'); // left: skips the whole block
    await sleep(400);
    type('X');
    await until('typed before the block', () => /see X.*▣ image #1/.test(screen()));
    key('BSpace');
    key('End');
    key('BSpace');
    await until('the block is gone with its path', () => !screen().includes('▣ image'));
    assert.match(screen(), /see/);
  });

  it('numbers the blocks in order and selects one with a click', async () => {
    await open();
    type(`${imagePath} and ${imagePath}`);
    await until('both blocks', () => screen().includes('▣ image #2'));
    click('▣ image #1');
    key('BSpace');
    await until('one block left', () => screen().includes('▣ image #1') && !screen().includes('▣ image #2'));
  });

  it('shows the chip in the sent message, and the path when the setting is off', async () => {
    await open();
    type(`look ${imagePath}`);
    await sleep(200);
    enter();
    await until('the sent chip', () => rows().some((row) => row.includes('│ look') && row.includes('▣ image #1')), 30_000);
    assert.ok(!rows().some((row) => row.includes('│ look') && row.includes('pi-clipboard')), screen());
    stop();
    await open({ settings: { imageBlocks: false } });
    type(`see ${imagePath}`);
    await until('the plain path', () => screen().includes('pi-clipboard-123e4567'));
    assert.ok(!screen().includes('▣ image'), screen());
  });
});

describe('tool blocks', () => {
  afterEach(stop);

  it('keeps the old look with toolBlocks full', async () => {
    await open({ settings: { toolBlocks: 'full' } });
    type('Run: bash long output');
    await sleep(150);
    enter();
    await until('the hint', has('… (20 lines hidden) [click or space to expand]'), 30_000);
    assert.ok(!screen().includes(' · ok in'), screen());
  });

  it('steps the settings rows of both blocks and writes the file', async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    csi('\x1b[Z');
    await until('pig-crush rows', has('Tool card lines'));
    csi('\x1b[1;1:1F');
    await sleep(300);
    csi('\x1b[1;1:1A');
    await sleep(300);
    csi('\x1b[1;1:1A');
    await sleep(300);
    csi('\x1b[1;1:1C');
    await until('the look flips', () => rows().some((row) => row.includes('Tool blocks') && row.includes('full')));
    assert.match(readFileSync(storedSettings(), 'utf8'), /"toolBlocks": "full"/);
    csi('\x1b[1;1:1A');
    await sleep(300);
    csi('\x1b[1;1:1C');
    await until('images flip', () => rows().some((row) => row.includes('Image blocks') && row.includes('false')));
    assert.match(readFileSync(storedSettings(), 'utf8'), /"imageBlocks": false/);
  });
});

describe('model overlay', () => {
  afterEach(stop);

  const models = {
    models: {
      current: 'test-faux/faux-1', thinking: 'high', levels: ['off', 'low', 'high'],
      available: [
        { provider: 'test-faux', id: 'faux-1', name: 'faux-1' },
        { provider: 'zeta', id: 'big', name: 'Zeta Big' },
      ],
    },
  };

  it('opens from the model in the help row, filters, marks the current model and closes on esc', async () => {
    await open({ live: models });
    click('faux-1');
    await until('the overlay', has('Switch Model'));
    assert.ok(/faux-1 .*✓ test-faux/.test(screen()) && screen().includes('Zeta Big'), screen());
    type('zeta');
    await until('the filter', () => !/✓ test-faux/.test(screen()) && screen().includes('Zeta Big'));
    csi('\x1b[27;1:1u');
    await until('esc closes', () => !screen().includes('Switch Model'), 5_000);
  });

  it('applies a choice with a silent command that opens nothing and leaves the composer usable', async () => {
    await open({ live: models });
    click('faux-1');
    await until('the overlay', has('Switch Model'));
    key('Enter');
    await until('the overlay closes', () => !screen().includes('Switch Model'), 10_000);
    await sleep(800);
    assert.ok(!screen().includes('╭'), `nothing else opened\n${screen()}`);
    type('still typing');
    await until('the composer takes text', has('still typing'));
  });
});
