import { after, afterEach, before, beforeEach, describe, it } from 'node:test';
// Composer image blocks, tool blocks and the model overlay e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, csi, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, { settings, live, thinking, history } = {}) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (thinking) {
    writeFileSync(join(dir, 'agent', 'models.json'), JSON.stringify({ providers: { 'test-reasoner': {
      baseUrl: 'http://localhost:0', api: 'openai-completions', apiKey: 'fixture', models: [{
        id: 'faux-1', name: 'Test Faux', reasoning: true, input: ['text'],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096,
      }],
    } } }));
  }
  if (settings) {
    mkdirSync(join(dir, 'agent', 'truffle'));
    writeFileSync(join(dir, 'agent', 'truffle', 'settings.json'), JSON.stringify(settings));
  }
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  let resume = '';
  if (history) {
    const file = join(dir, 'history.jsonl');
    const header = { type: 'session', version: 3, id: '0190f000-0000-7000-8000-000000000001',
      timestamp: '2026-12-07T00:00:00.000Z', cwd: join(dir, 'work') };
    writeFileSync(file, [header, ...history].map((entry) => JSON.stringify(entry)).join('\n') + '\n');
    resume = ` --session '${file}'`;
  }
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.TRUFFLE_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model ${thinking ? 'test-reasoner' : 'test-faux'}/faux-1${thinking ? ` --thinking ${thinking}` : ''}${resume}`);
}

const open = async (options, width = 140, height = 40) => {
  start(width, height, options);
  await until('the editor', () => screen().trim().length > 0, 60_000);
  await sleep(1500);
};

const imagePath = '/tmp/pi-clipboard-123e4567-e89b-12d3-a456-426614174000.png';
const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};
const storedSettings = () => join(dir, 'agent', 'truffle', 'settings.json');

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
    await until('the hint', has('… 20 more lines · space to expand'), 30_000);
    assert.ok(!screen().includes(' · ok in'), screen());
  });

  it('renders nested tool arguments as a tree in full mode', async () => {
    await open({ settings: { toolBlocks: 'full' } });
    type('Run: ext tool ask {"questions":[{"question":" ","header":"Tree"}]}');
    await sleep(150);
    enter();
    await until('the argument tree', () => screen().includes('└─ questions') && screen().includes('header: Tree'), 30_000);
    assert.match(screen(), /[├└]─ header: Tree/);
  });

  it('titles agent tool calls Agent', async () => {
    await open({ settings: { toolBlocks: 'full' } });
    type('Run: ext tool agent {"action":"status","id":"missing"}');
    await sleep(150);
    enter();
    await until('the agent card', () => rows().some((row) => /× Agent\b/.test(row)), 30_000);
  });

  it('steps the settings rows of both blocks and writes the file', async () => {
    await open();
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    for (let i = 0; i < 3; i += 1) key('Tab'); // General, Display, Images, then Truffle; Pruning comes after it
    await sleep(300);
    await until('truffle rows', has('Tool card lines'));
    type('Tool blocks'); // the filter narrows the list to the row, wherever it sits
    await until('the row', () => !screen().includes('Tool card lines'));
    csi('\x1b[1;1:1B');
    await sleep(300);
    enter(); // left and right stay with the filter while it has text
    await until('the look flips', () => rows().some((row) => row.includes('Tool blocks') && row.includes('full')));
    assert.match(readFileSync(storedSettings(), 'utf8'), /"toolBlocks": "full"/);
    key('C-u');
    type('Image blocks');
    await until('the row', () => !screen().includes('Tool blocks'));
    csi('\x1b[1;1:1B');
    await sleep(300);
    enter(); // left and right stay with the filter while it has text
    await until('images flip', () => rows().some((row) => row.includes('Image blocks') && row.includes('off')));
    assert.match(readFileSync(storedSettings(), 'utf8'), /"imageBlocks": false/);
  });
});

describe('model overlay', () => {
  afterEach(stop);

  const models = {
    models: {
      current: 'test-faux/faux-1', thinking: 'high', levels: ['off', 'low', 'high'],
      available: [
        { provider: 'test-faux', id: 'faux-1', name: 'faux-1', contextWindow: 128000 },
        { provider: 'zeta', id: 'big', name: 'Zeta Big', contextWindow: 272000 },
      ],
    },
  };

  for (const [level, label] of [['medium', 'Medium'], ['off', 'Thinking Off']]) {
    it(`shows ${label} in the help row`, async () => {
      await open({ thinking: level });
      await until(`the ${label} label`, () => rows().some((row) => row.includes('ctrl+p commands') && row.includes(label)));
      assert.ok(rows().some((row) => row.includes('Test Faux') && row.includes(label)), screen());
    });
  }

  it('opens from the model in the help row, filters, marks the current model and closes on esc', async () => {
    await open({ live: models });
    click('faux-1');
    await until('the overlay', has('Select model'));
    assert.ok(/test-faux ─/.test(screen()) && /faux-1 ✓ 128k/.test(screen()) && /big 272k/.test(screen()) &&
      screen().includes('Zeta Big'), screen());
    type('zeta');
    await until('the filter', () => !screen().includes('test-faux ─') && screen().includes('Zeta Big'));
    csi('\x1b[27;1:1u');
    await until('esc closes', () => !screen().includes('Select model'), 5_000);
  });

  it('opens the same overlay from ctrl+l as from a click on the model', async () => {
    await open({ live: models });
    await until('the model in the help row', has('faux-1'));
    await sleep(1500); // the live file with the model list is read every 500 ms
    key('C-l');
    await until('the overlay', has('Select model'));
    assert.ok(/test-faux ─/.test(screen()) && /faux-1 ✓ 128k/.test(screen()) && /big 272k/.test(screen()) &&
      screen().includes('Zeta Big'), screen());
    csi('\x1b[27;1:1u');
    await until('esc closes', () => !screen().includes('Select model'), 5_000);
  });

  it('applies a choice with a silent command that opens nothing and leaves the composer usable', async () => {
    await open({ live: models });
    click('faux-1');
    await until('the overlay', has('Select model'));
    key('Enter');
    await until('the overlay closes', () => !screen().includes('Select model'), 10_000);
    await sleep(800);
    assert.ok(!screen().includes('╭'), `nothing else opened\n${screen()}`);
    type('still typing');
    await until('the composer takes text', has('still typing'));
  });
  async function slash(command, title) {
    await open({ live: models, thinking: 'high' });
    await sleep(1500); // the live file is read every 500 ms
    type(command);
    await sleep(500);
    enter();
    await sleep(500);
    if (!has(title)()) enter(); // the autocomplete may take the first Enter first
    await until(`our ${title} overlay`, has(title), 10_000);
  }

  it('draws a bare /model as our overlay, with groups and the current mark, and esc gives the editor back', async () => {
    await slash('/model', 'Select model');
    await until('our groups', () => /test-faux ─/.test(screen()) && /faux-1 ✓ 128k/.test(screen()));
    assert.ok(!screen().includes('scoped'), `PiG's own selector shows\n${screen()}`);
    csi('\x1b[27;1:1u');
    await until('esc closes', () => !screen().includes('Select model'), 5_000);
    type('typed after');
    await until('the composer takes text', has('typed after'));
  });

  it('draws a bare /thinking as our Reasoning Effort overlay and applies a choice', async () => {
    await slash('/thinking', 'Reasoning Effort');
    assert.ok(!screen().includes('Thinking Level'), `PiG's own selector shows\n${screen()}`);
    key('Up');
    key('Enter');
    await until('the overlay closes', () => !screen().includes('Reasoning Effort'), 10_000);
    await until('the composer is back', () => { type('x'); return has('x')(); });
  });
});

describe('encrypted reasoning', () => {
  afterEach(stop);

  it('leaves a provider\'s encrypted reasoning token out of the thinking block', async () => {
    const token = `rt1.0.${'QmFzZTY0+/='.repeat(12)}`;
    const at = '2026-12-07T00:00:01.000Z';
    await open({ history: [
      { type: 'message', id: 'u1', parentId: null, timestamp: at,
        message: { role: 'user', content: 'say hi', timestamp: 1796601601000 } },
      { type: 'message', id: 'a1', parentId: 'u1', timestamp: at, message: {
        role: 'assistant', api: 'openai-completions', provider: 'test-faux', model: 'faux-1', stopReason: 'stop',
        timestamp: 1796601602000, usage: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0, totalTokens: 2,
          cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 } },
        content: [
          { type: 'thinking', thinking: `greet them back\n\n${token}`, thinkingSignature: 'reasoning' },
          { type: 'text', text: 'Hello from the stored turn' },
        ],
      } },
    ] });
    await until('the stored turn', has('Hello from the stored turn'));
    const text = screen();
    assert.ok(text.includes('greet them back'), `the readable reasoning shows\n${text}`);
    assert.ok(!text.includes('rt1.0') && !text.includes('QmFz'), `the token stays hidden\n${text}`);
  });
});
