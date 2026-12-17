// Sidebar e2e: drives the built truffle binary in tmux with PiG's faux provider.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, rowOf, until, goCaches, stop } from './tmux.mjs';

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
    ...goCaches(),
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

import { after, afterEach, describe, it } from 'node:test';

const fixture = {
  updatedAt: 1,
  quota: { provider: 'anthropic', plan: 'Team', updatedAt: 1, windows: [
    { id: '5h', label: '5h', used: 3, resetsAt: Math.floor(Date.now() / 1000) + 4 * 3600 },
    { id: '7d', label: '7d', used: 85, resetsAt: Math.floor(Date.now() / 1000) + 5 * 86400 },
  ] },
  lsps: [{ name: 'gopls', state: 'ready', errors: 2, warnings: 1 }],
  mcps: [{ name: 'filesystem', tools: 4 }],
  skills: ['commit', 'review'],
  stats: { speeds: [10, 19.7], avg: 56.2, peak: 125, out: 2700, read: 23900000, write: 0, new: 282000, endedAt: 1 },
};

// The sidebar is the rightmost 31 cells of the terminal less the 1-cell margin.
const sidebarRows = (columns) => rows().map((row) => row.slice(columns - 40));

describe('sidebar', () => {
  afterEach(stop);

  it('draws the TRUFFLE logo, not CRUSH or PIG, and no tag', async () => {
    start(140, 40, fixture);
    await until('the usage block', () => /CONTEXT/.test(screen()), 60_000);
    const side = sidebarRows(140).join('\n');
    assert.ok(side.includes('▀█▀ █▀▀▄ █  █ █▀▀▀ █▀▀▀ █    █▀▀▀'), side);
    assert.ok(!/CRUSH|Crush|Charm|PiG|PIG/.test(side), side);
    assert.ok(!side.includes('╱'), side);
  });

  it('shows the usage block without a header: bars always drawn, details folded until a click', async () => {
    start(140, 50, fixture);
    await until('the usage block', () => screen().includes('CACHE'), 60_000);
    const side = sidebarRows(140).join('\n');
    for (const want of ['CONTEXT', '█', '░', 'SPEED', '20 tok/s', 'CACHE', '% hit']) {
      assert.ok(side.includes(want), `${want} missing\n${side}`);
    }
    assert.ok(!/^\s*Usage ─/m.test(side), side);
    for (const hidden of ['avg 56 tok/s', 'peak 125 tok/s', 'read 23.9M', 'idle']) {
      assert.ok(!side.includes(hidden), `${hidden} shows before the click\n${side}`);
    }
    assert.ok(side.indexOf('CONTEXT') > side.indexOf('work'), 'the usage block sits below the path');
    const click = (text) => {
      const row = rowOf(text);
      const column = rows()[row - 1].indexOf(text) + 1;
      type(`\x1b[<0;${column};${row}M`);
      type(`\x1b[<0;${column};${row}m`);
    };
    click('CACHE');
    await until('the cache details', () => screen().includes('read 23.9M'));
    assert.ok(screen().includes('write 0') && screen().includes('idle'), screen());
    assert.ok(!screen().includes('avg 56 tok/s'), 'SPEED stays folded');
    click('SPEED');
    await until('the speed details', () => screen().includes('avg 56 tok/s'));
    assert.ok(screen().includes('peak 125 tok/s') && screen().includes('out 2.7k'), screen());
    assert.ok(!screen().includes('New Session'), screen());
  });

  it('draws the card usage layout, always open, when usageStyle is card', async () => {
    start(140, 50, fixture, (work) => {
      const agent = join(work, '..', 'agent');
      mkdirSync(join(agent, 'truffle'), { recursive: true });
      writeFileSync(join(agent, 'truffle', 'settings.json'), '{"usageStyle":"card"}');
    });
    await until('the card', () => screen().includes('read 23.9M'), 60_000);
    const side = sidebarRows(140).join('\n');
    for (const want of ['CONTEXT', 'SPEED', 'CACHE', 'avg 56 tok/s', 'peak 125 tok/s', 'read 23.9M', 'new 282k']) {
      assert.ok(side.includes(want), `${want} missing\n${side}`);
    }
  });

  it('lists the sections in order, the to-do list last, and a double click on a header toggles once', async () => {
    start(140, 50, fixture);
    await until('the skills section', () => screen().includes('Skills ─'), 60_000);
    const side = sidebarRows(140).join('\n');
    const order = ['CONTEXT', 'LSPs ─', 'MCPs ─', 'Skills ─'];
    order.reduce((last, want) => {
      const at = side.indexOf(want);
      assert.ok(at > last, `${want} out of order\n${side}`);
      return at;
    }, -1);
    const header = rowOf('Skills ─');
    const column = rows()[header - 1].indexOf('Skills') + 1;
    for (let i = 0; i < 2; i += 1) {
      type(`\x1b[<0;${column};${header}M`);
      type(`\x1b[<0;${column};${header}m`);
    }
    await until('folded once', () => !screen().includes('review'));
    await sleep(700);
    assert.ok(!screen().includes('review'), 'a double click folds once and does not unfold again');
  });

  it('folds LSPs and MCPs headers and leaves their rows read-only', async () => {
    start(140, 50, fixture);
    await until('the MCP section', () => screen().includes('MCPs ─'), 60_000);
    const click = (text) => {
      const row = rowOf(text);
      const column = rows()[row - 1].indexOf(text) + 1;
      type(`\x1b[<0;${column};${row}M`);
      type(`\x1b[<0;${column};${row}m`);
    };
    click('filesystem');
    await sleep(500);
    assert.ok(!screen().includes('MCP & LSP'), screen());
    assert.ok(!screen().includes('esc close'), screen());
    click('MCPs ─');
    await until('MCPs folded', () => !screen().includes('filesystem') && screen().includes('MCPs ─'));
    assert.ok(screen().includes('gopls'), 'LSPs stay open');
    await sleep(600);
    click('MCPs ─');
    await until('MCPs unfolded', () => screen().includes('filesystem'));
    await sleep(600);
    click('LSPs ─');
    await until('LSPs folded', () => !screen().includes('gopls') && screen().includes('LSPs ─'));
    await sleep(600);
    click('LSPs ─');
    await until('LSPs unfolded', () => screen().includes('gopls'));
  });

  it('lists the sections and never Modified Files', async () => {
    start(140, 50, fixture);
    await until('the skills section', () => screen().includes('Skills'), 60_000);
    const side = sidebarRows(140).join('\n');
    for (const want of ['LSPs ─', 'gopls', '× 2', 'MCPs ─', '4 tools', 'Skills ─', '▲ commit']) {
      assert.ok(side.includes(want), `${want} missing\n${side}`);
    }
    assert.ok(!screen().includes('Modified Files'), screen());
    assert.ok(side.indexOf('LSPs') > side.indexOf('CONTEXT'), side);
  });

  it('shows the git status after the branch and the directory fish-style', async () => {
    start(140, 40, undefined, (work) => {
      execFileSync('git', ['init', '-q', '-b', 'trunk', work]);
      writeFileSync(join(work, 'a.txt'), 'a');
      writeFileSync(join(work, 'b.txt'), 'b');
    });
    await until('the untracked marker', () => /trunk .*\?2/.test(screen()), 60_000);
    assert.ok(sidebarRows(140).some((row) => /trunk \?2/.test(row)), screen());
  });

  it('names what an empty section lacks and works without a live file', async () => {
    start(140, 50);
    await until('the skills section', () => screen().includes('Skills'), 60_000);
    assert.ok(!screen().includes('Plan usage'), screen());
    for (const empty of ['No language servers', 'No MCP servers', 'No skills loaded']) {
      assert.ok(screen().includes(empty), `${empty}\n${screen()}`);
    }
    assert.ok(!/^\s*none\s*$/m.test(sidebarRows(140).join('\n')), screen());
  });

  it('keeps the sidebar within 40 columns of the right edge', async () => {
    start(140, 40, fixture);
    await until('the usage block', () => /CONTEXT/.test(screen()), 60_000);
    const context = rows().find((row) => /CONTEXT/.test(row.slice(100)));
    assert.ok(context.indexOf('CONTEXT', 100) >= 140 - 40, context);
    assert.ok(!rows().some((row) => row.slice(0, 100).includes('LSPs')), screen());
  });

  it('uses the one-line logo when the sidebar is shorter than 30 rows', async () => {
    start(140, 31, fixture);
    await until('the usage block', () => /CONTEXT/.test(screen()), 60_000);
    const side = sidebarRows(140).join('\n');
    assert.ok(side.includes('TRUFFLE') && !side.includes('╱'), side);
    assert.ok(!side.includes('█▀▀▄'), side);
  });

  it('follows the sidebar setting live and goes back when the file goes', async () => {
    start(140, 40, fixture);
    await until('the sidebar', () => screen().includes('LSPs'), 60_000);
    mkdirSync(join(dir, 'agent', 'truffle'), { recursive: true });
    const file = join(dir, 'agent', 'truffle', 'settings.json');
    writeFileSync(file, '{"sidebar":"never"}');
    await until('the compact header', () => !screen().includes('LSPs') && rows().slice(0, 3).some((row) => row.includes('TRUFFLE')));
    rmSync(file);
    await until('the sidebar back', () => screen().includes('LSPs'));
  });

  it('folds a section to its header on a click and unfolds it on a second click', async () => {
    start(140, 50, fixture);
    await until('the skills', () => screen().includes('\u25b2 commit'), 60_000);
    const header = rowOf('Skills \u2500');
    const column = rows()[header - 1].indexOf('Skills') + 1;
    const click = () => {
      type(`\x1b[<0;${column};${header}M`);
      type(`\x1b[<0;${column};${header}m`);
    };
    click();
    await until('folded', () => !screen().includes('\u25b2 commit') && screen().includes('\u25b8 Skills \u2500'));
    assert.ok(screen().includes('gopls'), 'other sections stay open');
    await sleep(500);
    click();
    await until('unfolded', () => screen().includes('\u25b2 commit') && screen().includes('\u25be Skills \u2500'));
  });

  it('hides the sidebar in compact mode and shows the details in the header', async () => {
    start(100, 28, fixture);
    await until('the compact header', () => rows().slice(0, 3).some((row) => row.includes('TRUFFLE')), 60_000);
    assert.ok(!screen().includes('LSPs'), screen());
    const header = rows().slice(0, 3).find((row) => row.includes('TRUFFLE'));
    assert.ok(header.includes('× 2'), header);
    assert.ok(/\d+%/.test(header), header);
  });
});

after(stop);

describe('sidebar scrollbar while resizing', () => {
  afterEach(stop);

  const many = { ...fixture, skills: Array.from({ length: 60 }, (_, i) => `skill-${String(i).padStart(2, '0')}`) };
  // The scrollbar cells of the sidebar zone as [row, column] pairs.
  const barCells = (columns) => {
    const cells = [];
    rows().forEach((row, r) => {
      [...row].forEach((ch, c) => { if (c >= columns - 40 && (ch === '\u2503' || ch === '\u2502')) cells.push([r, c]); });
    });
    return cells;
  };
  const wheel = (code, column, row) => type(`\x1b[<${code};${column};${row}M`);

  it('keeps the thumb in one column inside the sidebar and the offset clamped at every size', async () => {
    start(140, 40, many);
    await until('the skills', () => screen().includes('skill-00'), 60_000);
    wheel(65, 130, 20);
    wheel(65, 130, 20);
    for (let i = 0; i < 40; i += 1) wheel(65, 130, 20);
    await until('the end of the list', () => screen().includes('skill-59'));

    let previous = 40;
    for (const [columns, height] of [[140, 30], [160, 45], [130, 33], [121, 44], [140, 40]]) {
      resize(columns, height);
      await sleep(800);
      const cells = barCells(columns).filter(([, c]) => c >= columns - 3);
      const barColumns = new Set(cells.map(([, c]) => c));
      const where = `${columns}x${height}\n${screen()}`;
      assert.ok(barColumns.size === 1, `scrollbar must be one column, got ${[...barColumns]} at ${where}`);
      assert.ok(cells.every(([r, c]) => r < height && c < columns), `bar cell outside the screen at ${where}`);
      const track = cells.map(([r]) => r);
      const thumb = cells.filter(([r]) => rows()[r][[...barColumns][0]] === '\u2503').map(([r]) => r);
      assert.ok(thumb.length > 0, `no thumb at ${where}`);
      for (let k = 1; k < track.length; k += 1) assert.equal(track[k], track[k - 1] + 1, `track not contiguous at ${where}`);
      for (let k = 1; k < thumb.length; k += 1) assert.equal(thumb[k], thumb[k - 1] + 1, `thumb not contiguous at ${where}`);
      if (height > previous) {
        assert.ok(sidebarRows(columns).join('\n').includes('skill-59'), `offset not clamped when growing to ${where}`);
        assert.equal(thumb.at(-1), track.at(-1), `thumb is off the bottom of the track after growing to ${where}`);
      }
      previous = height;
    }
  });
});
