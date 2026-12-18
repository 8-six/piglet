// Sidebar e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, dialogText, until, goCaches, classicLook, stop } from './tmux.mjs';

let session = '';
let dir = '';

function start(width, height, live, prepare) {
  session = `truffle-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'truffle-pane-'));
  for (const sub of ['agent', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  if (prepare) prepare(join(dir, 'work'));
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(), ...classicLook(),
  };
  if (live) {
    writeFileSync(join(dir, 'live.json'), JSON.stringify(live));
    env.TRUFFLE_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', String(width), '-y', String(height), '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
}

import { afterEach, describe, it } from 'node:test';

const click = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  type(`\x1b[<0;${column};${row}M`);
  type(`\x1b[<0;${column};${row}m`);
};

const fixture = {
  updatedAt: 1,
  context: {
    model: 'faux-1', window: 272000, used: 127100, buffer: 16384,
    categories: [
      { id: 'system', label: 'System Prompt', tokens: 12000, preview: [{ title: 'System prompt', tokens: 12000, excerpt: 'You are a coding agent.' }] },
      { id: 'instructions', label: 'Instruction files', tokens: 3000, preview: [{ title: '/work/AGENTS.md', tokens: 3000, excerpt: 'Rules of the repo' }] },
      { id: 'output', label: 'Tool output', tokens: 90000, children: [{ label: 'read', tokens: 60000 }, { label: 'bash', tokens: 30000 }],
        preview: [{ title: 'read', tokens: 60000, excerpt: 'package main\nfunc big() {}' }] },
      { id: 'user', label: 'User messages', tokens: 22100, preview: [{ title: 'User message', tokens: 22100, excerpt: 'please refactor everything' }] },
    ],
  },
};

describe('context overlay (live file fixture)', () => {
  afterEach(stop);

  it('opens on a click on CONTEXT with the grid, categories and a preview; w, z and esc work', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('127.1k of 272k tokens used'));
    const shown = screen();
    for (const want of ['System Prompt', 'Instruction files', 'Tool output', 'read', 'bash', 'User messages',
      'Auto-compact buffer', '█', 'One cell is about', 'Free space', 'faux-1', 'tokens', '47%']) {
      assert.ok(shown.includes(want), `${want} missing\n${shown}`);
    }
    for (const old of ['Token counts are approximate', 'space fold']) {
      assert.ok(!shown.includes(old), `${old} unexpectedly present\n${shown}`);
    }
    assert.match(shown, /System Prompt[\s·]+12k\s+4%/);
    assert.ok(shown.includes('↑/↓ choose • enter preview'), shown);
    key('Down');
    key('Enter');
    await until('the preview', () => screen().includes('Largest items') && screen().includes('Rules of the repo'));
    assert.ok(screen().includes('/work/AGENTS.md'), screen());
    key('Escape');
    await until('the list again', () => screen().includes('Auto-compact buffer') && !screen().includes('Largest items'));

    assert.match(screen(), /System Prompt[\s·]+12k\s+4%/);
    type('w');
    await until('content percentages', () => /System Prompt[\s·]+12k\s+9%/.test(screen()));
    type('z');
    await until('zoom grows the map', () => rows().filter((row) => /█{20,}/.test(row)).length >= 6);
    type('z');
    key('Escape');
    await until('the overlay closes', () => !screen().includes('Auto-compact buffer'));
  });

  it('keeps the flat list visible when fold keys are pressed', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('Auto-compact buffer'));
    type(' ');
    key('Left');
    key('Right');
    await sleep(200);
    for (const label of ['System Prompt', 'Tool output', 'read', 'bash', 'User messages']) {
      assert.ok(screen().includes(label), `${label} missing\n${screen()}`);
    }
    assert.ok(!screen().includes('space fold'), screen());
  });

  it('opens from a click on the context bar and is only as tall as its content', async () => {
    start(140, 50, { updatedAt: 1, context: { window: 1000, used: 100, categories: [{ id: 'user', label: 'User messages', tokens: 100 }] } },
      (work) => {
        const agent = join(work, '..', 'agent');
        mkdirSync(join(agent, 'truffle'), { recursive: true });
        writeFileSync(join(agent, 'truffle', 'settings.json'), '{"contextGrid":"off"}');
      });
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    const row = rowOf('CONTEXT');
    const column = rows()[row - 1].indexOf('CONTEXT') + 2;
    type(`\x1b[<0;${column};${row + 1}M`);
    type(`\x1b[<0;${column};${row + 1}m`);
    await until('the overlay', () => screen().includes('User messages'));
    const top = rows().findIndex((line) => line.includes('╭'));
    const bottom = rows().findIndex((line) => line.includes('╰'));
    assert.ok(bottom - top < 14, `overlay is ${bottom - top + 1} rows tall for a short body\n${screen()}`);
    assert.ok(rows()[bottom - 1].includes('esc close'), `no footer just above the border\n${screen()}`);
  });

  it('shows a preview on a click on a category', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('User messages'));
    const row = rows().findIndex((line) => /█ User messages[\s·]+[\d.]+k/.test(line)) + 1;
    const column = rows()[row - 1].indexOf('User messages') + 1;
    type(`\x1b[<0;${column};${row}M`);
    type(`\x1b[<0;${column};${row}m`);
    await until('the preview', () => screen().includes('please refactor everything'));
    key('BSpace');
    await until('the list', () => screen().includes('Auto-compact buffer'));
  });

  it('opens an item of the preview in full on enter or a click; esc goes back one page at a time', async () => {
    const live = structuredClone(fixture);
    const full = 'please refactor everything\nthen write the tests\nTHE LAST LINE OF THE MESSAGE';
    start(140, 50, live, (work) => {
      const path = join(work, 'item.txt');
      writeFileSync(path, full);
      live.context.categories[3].preview[0].path = path;
    });
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('User messages'));
    const row = rows().findIndex((line) => /█ User messages[\s·]+[\d.]+k/.test(line)) + 1;
    const column = rows()[row - 1].indexOf('User messages') + 1;
    type(`\x1b[<0;${column};${row}M`);
    type(`\x1b[<0;${column};${row}m`);
    await until('the preview', () => screen().includes('please refactor everything'));
    assert.ok(screen().includes('enter open'), screen());
    assert.ok(!screen().includes('THE LAST LINE'), screen());
    key('Enter');
    await until('the reading page', () => screen().includes('THE LAST LINE OF THE MESSAGE'));
    key('Escape');
    await until('the preview again', () => screen().includes('Largest items') && !screen().includes('THE LAST LINE'));
    click('please refactor everything');
    await until('the reading page from a click', () => screen().includes('THE LAST LINE OF THE MESSAGE'));
    key('Escape');
    await until('the preview after a click', () => !screen().includes('THE LAST LINE'));
    key('Escape');
    await until('the list', () => !screen().includes('Largest items') && screen().includes('User messages'));
  });

  it('opens with ctrl+shift+c at 100x28, where the sidebar is not drawn', async () => {
    start(100, 28, fixture);
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
    type('\x1b[99;6u');
    await until('the overlay', () => screen().includes('System Prompt') && screen().includes('127.1k of 272k'));
    for (const row of rows()) assert.ok(row.length <= 100);
    key('Escape');
    await until('the overlay closes', () => !screen().includes('System Prompt'));
  });

  it('wraps the empty-state sentence at word boundaries with no context data', async () => {
    start(140, 40, { updatedAt: 1 });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
    type('\x1b[99;6u');
    await until('the empty context overlay', () => screen().includes('No context data yet'), 20_000);
    const sentence = 'The truffle-core extension writes it after the first turn.';
    assert.ok(dialogText().includes(sentence), `wrapped sentence missing\n${screen()}`);
  });

  it('draws no grid when contextGrid is off', async () => {
    start(140, 50, fixture, (work) => {
      const agent = join(work, '..', 'agent');
      mkdirSync(join(agent, 'truffle'), { recursive: true });
      writeFileSync(join(agent, 'truffle', 'settings.json'), '{"contextGrid":"off"}');
    });
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('Auto-compact buffer'));
    assert.ok(!screen().includes('Each cell ≈'), screen());
  });
});

describe('context overlay (real extension data)', () => {
  afterEach(stop);

  it('lists System Prompt and built-in tools from the extension', async () => {
    start(140, 50);
    const live = () => join(dir, 'agent', 'truffle', 'live');
    await until('the live context', () => {
      if (!existsSync(live())) return false;
      const names = readdirSync(live()).filter((name) => name.endsWith('.json'));
      return names.length > 0 && JSON.parse(readFileSync(join(live(), names[0]), 'utf8')).context?.categories?.length > 0;
    }, 60_000);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    click('CONTEXT');
    await until('the overlay', () => screen().includes('System Prompt'));
    assert.ok(screen().includes('Free space'), `Free space missing from the usage table\n${screen()}`);
    await sleep(1000);
    assert.ok(screen().includes('Built-in tools'), screen());
    assert.ok(!screen().includes('truffle-context-refresh'), 'the refresh command stays out of the chat');
  });

  it('shows the path and context figures once while /context and /prompts are open', async () => {
    start(140, 40);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    await sleep(1500);
    const workDir = join(dir, 'work');
    const once = (label) => {
      const lines = rows();
      assert.equal(lines.filter((row) => row.includes(workDir)).length, 2, `${label}: path lines:\n${screen()}`);
      const figures = lines.filter((row) => row.includes('CONTEXT') && row.includes('/128k'));
      assert.equal(figures.length, 1, `${label}: context figures:\n${screen()}`);
      assert.ok(!screen().includes('(auto)'), `${label}: PiG footer status line still drawn:\n${screen()}`);
    };

    for (const [command, title] of [['/context', 'Context'], ['/prompts', 'Prompts']]) {
      type(command);
      await sleep(500);
      enter();
      await until(`the ${command} overlay`, () => screen().includes('╭') && screen().includes(title), 30_000);
      await sleep(500);
      once(command);
      key('Escape');
      await until('the overlay closes', () => !screen().includes('╭'), 10_000);
      await sleep(300);
    }
  });

  it('draws /tools, /cost and /prompts in the shared frame with padding and hints', async () => {
    start(140, 40);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    await sleep(1500);
    for (const [command, title] of [['/tools', 'Tools'], ['/cost', 'Cost'], ['/prompts', 'Prompts']]) {
      type(command);
      await sleep(500);
      enter();
      await until(`the ${title} overlay`, () => screen().includes('╭') && screen().includes(`${title} ╱`), 30_000);
      await sleep(200);
      const lines = rows();
      const titleRow = lines.find((row) => row.includes(`${title} ╱`));
      assert.ok(titleRow && /╱{4,}/.test(titleRow), `${title} title bar lacks the diagonal fill\n${screen()}`);
      const body = lines.find((row) => {
        const line = row.trimStart();
        if (!line.startsWith('│') || line.includes(`${title} ╱`) || line.includes('↑/↓')) return false;
        return line.slice(1, line.lastIndexOf('│')).trim().length > 0;
      });
      assert.ok(body, `${title} has no body row\n${screen()}`);
      const inner = body.trimStart().slice(1, body.trimStart().lastIndexOf('│'));
      assert.ok(inner.startsWith(' ') && !inner.startsWith('  '),
        `${title} body touches the border: ${JSON.stringify(inner)}\n${screen()}`);
      assert.ok(screen().includes('↑/↓ scroll • pgup/pgdn page • esc close'), `${title} shared hints missing\n${screen()}`);
      const hint = tmux('capture-pane', '-p', '-e', '-t', session).split('\n')
        .find((row) => row.replaceAll(/\x1b\[[0-9;]*m/g, '').includes('↑/↓ scroll • pgup/pgdn page • esc close'));
      assert.ok(hint && /\x1b\[1m/.test(hint), `${title} hints are not bold keys\n${JSON.stringify(hint)}`);
      key('Escape');
      await until('the overlay closes', () => !screen().includes('╭'), 10_000);
      await sleep(300);
    }
  });

  it('closes the report underneath when the Context overlay is closed with the mouse', async () => {
    start(140, 50);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    await sleep(1500);
    type('/context');
    await sleep(500);
    enter();
    await until('the overlay', () => screen().includes('Built-in tools') && screen().includes('Usage'), 30_000);
    type('\x1b[<0;2;2M');
    type('\x1b[<0;2;2m');
    await until('the overlay and its report to close', () => !screen().includes('Built-in tools') && !screen().includes('esc close'), 10_000);
  });

  it('shows the Context overlay for a typed /context, and esc closes it and gives the editor back', async () => {
    start(140, 50);
    await until('the usage block', () => screen().includes('CONTEXT'), 60_000);
    await sleep(1500);
    type('/context');
    await sleep(500);
    enter();
    await until('the overlay', () => screen().includes('Built-in tools') && screen().includes('Usage'), 30_000);
    key('Escape');
    await until('the overlay to close', () => !screen().includes('Auto-compact buffer'));
    type('typed after');
    await until('the editor to take input again', () => screen().includes('typed after'));
  });
});
