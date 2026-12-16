// Checkpoints e2e: the sidebar section, the Checkpoints overlay and the Checkpoints page of /settings from a live-file
// fixture, then the real extension: snapshots before the agent's writes, undo, redo and restore.
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, sleep, has, rowOf, dialogText, liveDir, liveFiles, liveState, until, goCaches, stop } from './tmux.mjs';

let session = '';
let dir = '';
const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const sgr = (button, column, row, suffix = 'M') => type(`\x1b[<${button};${column};${row}${suffix}`);

// start opens pig-crush in a fresh temporary home. A live-file fixture replaces the extension's file when makeLive is
// given; files are written into the working directory first.
function start(width, height, { makeLive, files = {} } = {}) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-pane-'));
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
    env.PIG_CRUSH_LIVE_FILE = join(dir, 'live.json');
  }
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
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

const openCheckpoints = async () => {
  key('C-p');
  await until('the commands', () => screen().includes('Switch Model'));
  type('checkpoints');
  await until('the filter', () => screen().includes('Checkpoints') && !screen().includes('Switch Model'));
  enter();
  await until('the overlay', has('enter files'));
};

const checkpointsFile = () => join(dir, 'checkpoints.json');
const stored = () => JSON.parse(readFileSync(checkpointsFile(), 'utf8'));
const work = (name) => join(dir, 'work', name);

const ago = (ms) => Date.now() - ms;

const live = (at, extra = 0) => ({
  updatedAt: 1,
  checkpoints: {
    enabled: true, tools: ['edit', 'write'], size: 5300, undone: [
      { id: 2, label: 'undone prompt', time: ago(3_600_000), size: 100, files: [{ path: 'x.go', change: 'modified', size: 100 }] },
    ],
    checkpoints: [
      ...Array.from({ length: extra }, (_, i) => ({
        id: 100 + i, label: `bulk prompt ${i}`, time: ago(10_000), size: 10, files: [{ path: `bulk${i}.txt`, change: 'created', size: 10 }],
      })),
      {
        id: 3, label: 'fix the parser', time: ago(180_000), size: 1500, files: [
          { path: 'src/parser.go', change: 'modified', size: 1200 },
          { path: 'src/parser_test.go', change: 'created', size: 300 },
        ],
      },
      { id: 1, label: 'first prompt', time: ago(7_200_000), size: 800, files: [{ path: 'main.go', change: 'deleted', size: 800 }] },
    ],
  },
  settingsTabs: [{
    id: 'crush-checkpoints', title: 'Checkpoints', order: 50, file: join(at, 'checkpoints.json'), note: 'Saved to the file.',
    groups: [{
      title: 'Checkpoints',
      fields: [
        { key: 'enabled', label: 'Checkpoints', help: 'Keep each file the agent edits.', type: 'bool', default: true },
        { key: 'tools', label: 'Tracked tools', help: 'Tools whose calls are checkpointed.', type: 'list', default: ['edit', 'write'] },
      ],
    }],
  }],
});

describe('checkpoints (live file fixture)', () => {
  afterEach(stop);

  it('shows the section in the sidebar with the count and the latest checkpoints', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    for (const want of ['2 checkpoints · 5.2 KiB · 1 undone', '#3 fix the parser', '2 files · 3m', '#1 first prompt']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
  });

  it('wraps the empty-state sentence at word boundaries', async () => {
    start(140, 50, {
      makeLive: () => ({ updatedAt: 1, checkpoints: { enabled: true, tools: ['edit', 'write'], checkpoints: [], undone: [] } }),
    });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1000);
    await openCheckpoints();
    const sentence = 'No checkpoints yet. Each file the agent edits, writes or changes through bash is kept here, per prompt, before it changes.';
    assert.ok(dialogText().includes(sentence), `wrapped sentence missing\n${screen()}`);
  });

  it('folds the section on a click on its header', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    click('Checkpoints ─');
    await until('the rows to fold', () => !screen().includes('#3 fix the parser'));
    await sleep(700);
    click('Checkpoints ─');
    await until('the rows to come back', has('#3 fix the parser'));
  });

  it('opens the overlay from a click on the sidebar rows and from ctrl+p', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('#3 fix the parser'), 60_000);
    click('#3 fix the parser');
    await until('the overlay', has('enter files'));
    for (const want of ['3m ago', '2 files', '1.5 KiB', '2h ago', 'Undone', 'undone prompt', 's restore', 'u undo', 'r redo', 'esc close']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
    key('Escape');
    await until('closed', () => !screen().includes('enter files'));
    await openCheckpoints();
    key('Escape');
    await until('closed again', () => !screen().includes('enter files'));
  });

  it('drills into the files and goes back one level with escape', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('#3 fix the parser'), 60_000);
    await openCheckpoints();
    enter();
    await until('the files', has('src/parser_test.go'));
    for (const want of ['src/parser.go', 'modified', 'created', '1.2 KiB', 'esc back']) {
      assert.ok(screen().includes(want), `${want}\n${screen()}`);
    }
    key('Escape');
    await until('the list', () => screen().includes('first prompt') && !screen().includes('src/parser_test.go'));
    key('Escape');
    await until('closed', () => !screen().includes('enter files'));
  });

  it('grows with its content, scrolls with the wheel and lights the row under the pointer', async () => {
    start(140, 30, { makeLive: (at) => live(at, 40) });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    await openCheckpoints();
    const top = rows().findIndex((row) => row.includes('╭'));
    const bottom = rows().findLastIndex((row) => row.includes('╰'));
    assert.ok(bottom - top + 1 <= 30, 'never taller than the window');
    assert.ok(!screen().includes('#1  '), 'the list is longer than the window');
    for (let i = 0; i < 12; i += 1) sgr(65, 70, 15);
    await until('the list to scroll', () => screen().includes('#1 ') || screen().includes('first prompt'));
    const row = rowOf('first prompt') || rowOf('bulk prompt');
    const before = colored()[row - 1];
    sgr(35, rows()[row - 1].indexOf('prompt') + 1, row);
    await until('the hover colour', () => colored()[row - 1] !== before);
  });

  it('shrinks to a short list', async () => {
    start(140, 50, {
      makeLive: (at) => {
        const data = live(at);
        data.checkpoints.undone = [];
        data.checkpoints.checkpoints.pop();
        return data;
      },
    });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    await openCheckpoints();
    const top = rows().findIndex((row) => row.includes('╭'));
    const bottom = rows().findLastIndex((row) => row.includes('╰'));
    assert.ok(bottom - top + 1 <= 7, `a short list is a short dialog, got ${bottom - top + 1} rows\n${screen()}`);
  });

  it('lists the Checkpoints, Undo and Redo entries in ctrl+p and runs one silently', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('do');
    await until('the actions', () => ['Undo', 'Redo'].every((title) => screen().includes(title)));
    assert.ok(!screen().includes('Checkpoints   '), 'only the silent actions match');
    key('Down');
    enter();
    await until('the list closes', () => !screen().includes('Undo'), 10_000);
    await sleep(800);
    assert.ok(!screen().includes('╭'), `nothing else opened\n${screen()}`);
    type('still typing');
    await until('the composer takes text', has('still typing'));
  });

  it('draws the Checkpoints page of /settings and writes its fields to the file', async () => {
    start(140, 50, { makeLive: live });
    await until('the section', () => screen().includes('Checkpoints ─'), 60_000);
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', has('Settings'));
    tmux('send-keys', '-t', session, '-l', '\x1b[Z');
    await until('the page', () => ['Tracked tools', 'Keep each file the agent edits.'].every(has_));
    enter();
    await until('the switch flips', () => existsSync(checkpointsFile()) && stored().enabled === false);
    key('Down');
    enter();
    await sleep(200);
    key('Right'); // keep the existing list and append to it
    type(', multiedit');
    enter();
    await until('the list is an array', () => JSON.stringify(stored().tools) === '["edit","write","multiedit"]');
    key('C-r');
    await until('the list resets', () => stored().tools === undefined);
    assert.equal(stored().enabled, false);
  });
});

function has_(text) { return screen().includes(text); }

const write = (path, text) => `Run: ext tool write ${JSON.stringify({ path, content: text })}`;

describe('checkpoints (the extension)', () => {
  afterEach(stop);

  it('opens the diff of a file of a checkpoint and goes back to its files with escape', async () => {
    start(140, 50, { files: { 'note.txt': 'same line\nold line\n' } });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);
    await submit(write('note.txt', 'same line\nnew line\n'));
    await until('the checkpoint', () => liveFiles().length === 1 &&
      liveState().checkpoints?.checkpoints?.[0]?.files?.[0]?.change === 'modified', 40_000);
    const file = liveState().checkpoints.checkpoints[0].files[0];
    assert.ok(file.before && file.after, `blob paths ${JSON.stringify(file)}`);

    await openCheckpoints();
    await sleep(300);
    enter();
    await until('the files', has('enter diff'));
    enter();
    await until('the diff', () => screen().includes('-old line') && screen().includes('+new line'));
    assert.ok(screen().includes(' same line') && screen().includes('esc back'), screen());
    key('Escape');
    await until('the files again', () => screen().includes('enter diff') && !screen().includes('+new line'));
  });

  it('keeps the file before each write, lists it, and undoes, redoes and restores', async () => {
    start(140, 50, { files: { 'note.txt': 'v0\n' } });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);

    await submit(write('note.txt', 'v1\n'));
    await until('the first checkpoint', () => liveFiles().length === 1 &&
      liveState().checkpoints?.checkpoints?.[0]?.files?.[0]?.change === 'modified', 40_000);
    const first = liveState().checkpoints;
    assert.equal(first.enabled, true);
    assert.deepEqual(first.tools, ['edit', 'write']);
    assert.equal(first.checkpoints[0].label.startsWith('Run: ext tool write'), true);
    assert.deepEqual(first.checkpoints[0].files.map((file) => [file.path, file.change]), [['note.txt', 'modified']]);
    assert.equal(first.checkpoints[0].files[0].size, 3);
    await until('the sidebar section', () => screen().includes('1 checkpoint ·'), 30_000);

    await submit(write('note.txt', 'v2\n'));
    await submit(write('made.txt', 'new\n'));
    await until('three checkpoints', () => {
      const list = liveState().checkpoints?.checkpoints;
      return list?.length === 3 && list[0]?.files?.[0]?.change === 'created';
    }, 60_000);
    assert.deepEqual(liveState().checkpoints.checkpoints[0].files.map((file) => file.change), ['created']);

    type('/undo');
    await sleep(300);
    enter();
    await until('the file is undone', () => !existsSync(work('made.txt')), 30_000);
    await until('the compact block', has('✓ Checkpoints Undid #3'), 30_000);
    assert.equal(readFileSync(work('note.txt'), 'utf8'), 'v2\n');
    await until('the report', () => liveState().checkpoints.undone.length === 1, 30_000);

    type('/redo');
    await sleep(300);
    enter();
    await until('the file is back', () => existsSync(work('made.txt')), 30_000);
    await until('the redo block', has('✓ Checkpoints Redid #3'), 30_000);
    await until('the report', () => liveState().checkpoints.undone.length === 0, 30_000);
    await until('the sidebar to follow', has('3 checkpoints ·'), 30_000);

    await openCheckpoints();
    key('Down');
    await sleep(300);
    key('s');
    await until('restored to before checkpoint 2', () => readFileSync(work('note.txt'), 'utf8') === 'v1\n' && !existsSync(work('made.txt')), 30_000);
    await until('the restore block', has('✓ Checkpoints Restored #3'), 30_000);
    await until('two undone', () => liveState().checkpoints.undone.length === 2, 30_000);

    await openCheckpoints();
    key('r');
    await until('the redo from the overlay', () => readFileSync(work('note.txt'), 'utf8') === 'v2\n', 30_000);
  });
});

const bash = (command) => `Run: ext tool bash ${JSON.stringify({ command })}`;

describe('checkpoints (bash)', () => {
  afterEach(stop);

  it('checkpoints bash writes, creates and deletes with the bash marker, and undo, redo and restore put them back', async () => {
    start(140, 50, { files: { 'note.txt': 'v0\n', 'gone.txt': 'bye\n' } });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);

    await submit(bash("printf 'v1\\n' > note.txt && printf 'new\\n' > made.txt && rm gone.txt"));
    await until('the bash checkpoint', () => {
      const cp = liveState().checkpoints?.checkpoints?.[0];
      return cp?.files?.length === 3 && cp.files.every((f) => f.tool === 'bash');
    }, 60_000);

    let cp = liveState().checkpoints.checkpoints[0];
    assert.equal(cp.label.startsWith('Run: ext tool bash'), true);
    assert.deepEqual(Object.fromEntries(cp.files.map((f) => [f.path, f.change])), {
      'made.txt': 'created', 'note.txt': 'modified', 'gone.txt': 'deleted',
    });
    assert.equal(cp.files.find((f) => f.path === 'note.txt').before !== undefined, true);
    assert.equal(cp.files.find((f) => f.path === 'note.txt').after !== undefined, true);
    await until('the sidebar bash marker', () => screen().includes('1 checkpoint') && screen().includes('bash'), 30_000);

    await openCheckpoints();
    enter();
    await until('the bash file list', () => screen().includes('made.txt') && screen().includes('[bash]') === false && screen().includes('bash'), 30_000);
    assert.match(screen(), /bash\s+made\.txt/);
    assert.match(screen(), /bash\s+note\.txt/);
    key('Escape');
    await until('the list', () => screen().includes('esc close'));
    key('Escape');
    await until('closed', () => !screen().includes('esc close'));

    await submit(bash("printf 'v2\\n' > note.txt"));
    await until('the second checkpoint', () => {
      const list = liveState().checkpoints?.checkpoints;
      return list?.length === 2 && list[0]?.files?.[0]?.path === 'note.txt';
    }, 60_000);
    cp = liveState().checkpoints.checkpoints[0];
    assert.equal(cp.files[0].tool, 'bash');
    assert.equal(cp.files[0].change, 'modified');

    type('/undo');
    await sleep(300);
    enter();
    await until('the bash undo', () => readFileSync(work('note.txt'), 'utf8') === 'v1\n' &&
      existsSync(work('made.txt')) && !existsSync(work('gone.txt')), 30_000);
    await until('the undo report', () => liveState().checkpoints.undone.length === 1, 30_000);
    await until('the undo block', has('✓ Checkpoints Undid #2'), 30_000);

    type('/redo');
    await sleep(300);
    enter();
    await until('the bash redo', () => readFileSync(work('note.txt'), 'utf8') === 'v2\n', 30_000);
    await until('the redo report', () => liveState().checkpoints.undone.length === 0, 30_000);

    type('/restore 1');
    await sleep(300);
    key('Escape');
    await sleep(200);
    enter();
    await until('the bash restore', () => readFileSync(work('note.txt'), 'utf8') === 'v0\n' &&
      readFileSync(work('gone.txt'), 'utf8') === 'bye\n' && !existsSync(work('made.txt')), 30_000);
    await until('the restore report', () => liveState().checkpoints.undone.length === 2, 30_000);
  });

  it('asks for confirmation when the file changed since the bash call', async () => {
    start(140, 50, { files: { 'note.txt': 'v0\n' } });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);

    await submit(bash("printf 'v1\\n' > note.txt"));
    await until('the bash checkpoint', () => liveState().checkpoints?.checkpoints?.[0]?.files?.[0]?.tool === 'bash', 60_000);

    writeFileSync(work('note.txt'), 'user\n');

    type('/undo');
    await sleep(300);
    enter();
    await until('the conflict dialog', () => screen().includes('Files changed since the agent edited them') &&
      screen().includes('Restore anyway, losing those changes?'), 30_000);
    assert.ok(screen().includes('note.txt'), screen());
    assert.equal(readFileSync(work('note.txt'), 'utf8'), 'user\n');

    enter(); // Yes is preselected
    await until('the forced bash undo', () => readFileSync(work('note.txt'), 'utf8') === 'v0\n', 30_000);
  });

  it('skips background jobs and oversized or binary files with notices', async () => {
    start(140, 50, { files: { 'bin.dat': 'text\n' } });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(1500);

    await submit(`Run: ext tool bash ${JSON.stringify({ command: "printf 'bg\\n' > bg.txt", background: true })}`);
    await until('the editor again', () => screen().includes('Ready'), 30_000);
    await until('the background skip', () => {
      const cp = liveState().checkpoints?.checkpoints?.[0];
      return cp?.skipped?.some((k) => k.reason === 'background job not tracked' && k.tool === 'bash') &&
        cp.files.length === 0;
    }, 60_000);

    await submit(bash("dd if=/dev/zero of=bin.dat bs=1 count=4 2>/dev/null && truncate -s 17M big.dat && printf 'ok\\n' > ok.txt"));
    await until('the second bash checkpoint', () => {
      const cp = liveState().checkpoints?.checkpoints?.[0];
      return cp?.files?.some((f) => f.path === 'ok.txt' && f.change === 'created' && f.tool === 'bash') &&
        cp?.skipped?.some((k) => k.path === 'bin.dat' && k.reason === 'binary file' && k.tool === 'bash') &&
        cp?.skipped?.some((k) => k.path === 'big.dat' && k.reason === 'too large to keep' && k.tool === 'bash');
    }, 60_000);

    await openCheckpoints();
    await sleep(300);
    enter();
    await until('the skip notices', () => screen().includes('bin.dat') && screen().includes('binary file') &&
      screen().includes('big.dat') && screen().includes('too large to keep'), 30_000);
    assert.match(screen(), /bash\s+ok\.txt/);
    assert.match(screen(), /\[bash\] bin\.dat/);
    assert.match(screen(), /\[bash\] big\.dat/);
    assert.ok(readFileSync(work('ok.txt'), 'utf8') === 'ok\n');
  });
});
