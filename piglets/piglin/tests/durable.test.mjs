// pig-durable e2e: a killed piglin offers, on reopen, the work it was doing; "Not now" leaves it stopped, "Resume"
// continues it and "Always resume automatically" stops asking.
import assert from 'node:assert/strict';
import { after, afterEach, before, describe, it } from 'node:test';
import { createServer } from 'node:http';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import {
  binary, use, tmux, type, enter, key, screen, rows, resize, sleep, has, until, goCaches, stop, stopSession, plainIcons
} from './tmux.mjs';

let mock;
let dir = '';
let session = '';

// startMock answers by the last message: SPAWN starts a background subagent and a background job, SLOW runs a long
// command, a subagent's own prompt stays silent until the restart notice, and everything else gets a short text.
async function startMock() {
  const requests = [];

  const server = createServer((req, res) => {
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf8');
      if (req.method === 'GET') {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ object: 'list', data: [{ id: 'mock-1', object: 'model' }] }));
        return;
      }

      const messages = JSON.parse(raw).messages ?? [];
      requests.push(messages);
      answer(res, messages);
    });
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));

  return {
    url: `http://127.0.0.1:${server.address().port}/v1`,
    requests,
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

const textOf = (message) => (Array.isArray(message?.content)
  ? message.content.map((part) => String(part?.text ?? '')).join('\n')
  : String(message?.content ?? ''));

function answer(res, messages) {
  res.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-cache' });

  const send = (delta, finish = null) => res.write(`data: ${JSON.stringify({
    id: 'c', object: 'chat.completion.chunk', created: 0, model: 'mock-1',
    choices: [{ index: 0, delta, finish_reason: finish }],
  })}\n\n`);
  const end = (finish) => {
    send({}, finish);
    res.end('data: [DONE]\n\n');
  };
  const reply = (text) => {
    send({ role: 'assistant', content: text });
    end('stop');
  };
  const call = (...calls) => {
    send({ role: 'assistant', tool_calls: calls.map(([name, args], index) => ({
      index, id: `call_${messages.length}_${index}`, type: 'function',
      function: { name, arguments: JSON.stringify(args) },
    })) });
    end('tool_calls');
  };

  const last = messages.at(-1) ?? {};
  const text = textOf(last);
  const child = messages.some((message) => message.role === 'user' && textOf(message).startsWith('CHILDTASK'));

  if (child) {
    if (text.startsWith('A restart interrupted you')) reply('Child finished after the restart.');
    return; // the first run never answers: it is cut off by the kill
  }

  if (last.role === 'user' && text.startsWith('QUESTION')) {
    call(['ask', { questions: [{
      question: 'Pick one?', header: 'Choice',
      options: [{ label: 'Alpha', description: 'first' }, { label: 'Beta', description: 'second' }],
    }] }]);
    return;
  }

  if (last.role === 'user' && text.startsWith('SPAWN')) {
    call(
      ['agent', { action: 'run', run_in_background: true, prompt: 'CHILDTASK look around', subagent_type: 'explore' }],
      ['bash', { command: 'sleep 31; echo never', background: true }],
    );
    return;
  }

  if (last.role === 'user' && text.includes('SLOW')) {
    call(['bash', { command: 'sleep 32; echo never' }]);
    return;
  }

  reply(last.role === 'tool' ? 'Waiting for it.' : 'OK from the mock.');
}

const agentDir = () => join(dir, 'agent');
const settingsFile = () => join(agentDir(), 'pig-durable', 'durable.json');

// entries are the lines of every main session file, subagent transcripts included.
function entries() {
  const sessions = join(agentDir(), 'sessions');
  if (!existsSync(sessions)) return [];

  return readdirSync(sessions, { recursive: true }).map(String).filter((file) => file.endsWith('.jsonl'))
    .flatMap((file) => readFileSync(join(sessions, file), 'utf8').split('\n').filter(Boolean))
    .flatMap((line) => {
      try {
        return [JSON.parse(line)];
      } catch {
        return []; // a line still being written
      }
    });
}

const records = (kind) => entries().filter((entry) => entry.customType === 'pig-durable' && entry.data?.kind === kind)
  .map((entry) => entry.data);

function prepare() {
  dir = mkdtempSync(join(tmpdir(), 'piglin-durable-'));
  for (const sub of ['agent', 'agent/piglin', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  writeFileSync(join(agentDir(), 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  writeFileSync(join(agentDir(), 'models.json'), JSON.stringify({ providers: {
    mock: {
      baseUrl: mock.url, api: 'openai-completions', apiKey: 'mock',
      models: [{
        id: 'mock-1', name: 'Durable Mock', reasoning: true, input: ['text'],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096,
      }],
    },
  } }));
}

// launch opens piglin in the prepared directory and waits for the composer.
async function launch(flags = '') {
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: agentDir(),
    PI_CODING_AGENT_DIR: agentDir(), TERM: 'xterm-256color', COLORTERM: 'truecolor',
    PATH: `${dirname(process.execPath)}:${process.env.PATH}`, ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  session = `piglin-${process.pid}-${Date.now() % 100000}`;
  use(session, dir);
  plainIcons(join(dir, 'agent'));
  tmux('new-session', '-d', '-s', session, '-x', '120', '-y', '40', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' ${flags} --model mock/mock-1`);
  await until('the composer', has('mode default'), 60_000);
  await sleep(1500);
}

// crash kills piglin the way a crash or the OOM killer would, with no chance to save anything.
function crash() {
  const pid = Number(tmux('display-message', '-p', '-t', session, '#{pane_pid}').trim());
  process.kill(pid, 'SIGKILL');
  stopSession();
}

// running tells whether a process of this test's piglin runs command.
function running(command) {
  const args = command.replaceAll(' ', '\0');

  return readdirSync('/proc').filter((name) => /^\d+$/.test(name)).some((pid) => {
    try {
      return readFileSync(`/proc/${pid}/cmdline`, 'utf8') === `${args}\0` &&
        readFileSync(`/proc/${pid}/environ`, 'utf8').includes(agentDir());
    } catch {
      return false; // it ended while being read
    }
  });
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

// frame is the open dialog: its rows from the top border to the bottom one.
function frame(title) {
  const lines = rows();
  const top = lines.findIndex((row) => row.includes(`─ ${title}`));
  const bottom = lines.findIndex((row, i) => i > top && row.includes('╰'));
  assert.ok(top >= 0 && bottom > top, `no ${title} dialog\n${screen()}`);

  return lines.slice(top, bottom + 1);
}

// capture keeps a screen for a person to look at, when the run asks for it.
function capture(name) {
  const out = process.env.DURABLE_CAPTURES;
  if (out) writeFileSync(join(out, `${name}.ansi`), tmux('capture-pane', '-e', '-p', '-t', session));
}

describe('resume after a restart', () => {
  before(async () => { mock = await startMock(); });
  after(async () => { await mock.close(); });
  afterEach(() => {
    stop();
    rmSync(dir, { recursive: true, force: true });
  });

  it('asks before resuming, then continues the subagent, reports the lost job and asks no more', async () => {
    prepare();
    await launch();
    await submit('SPAWN');
    await until('the records', () => records('agent').some((r) => r.status !== 'done') &&
      records('job').some((r) => r.status === 'running'), 40_000);
    await until('the agent to be idle', () => records('turn').at(-1)?.status === 'done', 30_000);
    crash();

    const seen = mock.requests.length;
    await launch('--continue');
    await until('the question', has('Resume 1 subagent, 1 bash job?'), 30_000);
    await sleep(500);
    assert.equal(mock.requests.length, seen, 'work resumed before the answer');

    const dialog = frame('Resume');
    for (const choice of ['Resume', 'Always resume automatically', 'Not now']) {
      assert.ok(dialog.some((row) => row.includes(choice)), dialog.join('\n'));
    }
    capture('question-120');
    resize(80, 24);
    await sleep(800);
    assert.ok(frame('Resume').every((row) => [...row].length <= 80), screen());
    capture('question-80');
    resize(120, 40);
    await sleep(800);

    key('Down');
    await sleep(150);
    enter();
    await until('the notice', has('✓ resumed  1 subagent, 1 bash job'), 30_000);
    await until('the subagent to finish', () => records('agent').at(-1)?.status === 'done', 40_000);
    await sleep(1000);
    capture('resumed-120');

    assert.equal(records('job').at(-1).status, 'lost');
    assert.match(screen(), /not run again/);
    assert.equal(JSON.parse(readFileSync(settingsFile(), 'utf8')).autoResume, true);
  });

  it('leaves the work stopped on "Not now", with the goal paused', async () => {
    prepare();
    await launch();
    await submit('/goal SLOW crawl');
    await until('the running turn', () => records('turn').at(-1)?.status === 'running' &&
      entries().some((entry) => JSON.stringify(entry).includes('sleep 32')), 40_000);
    crash();

    const seen = mock.requests.length;
    await launch('--continue');
    await until('the question', has('the goal, the last turn?'), 30_000);
    key('Escape');
    await until('the notice', has('/goal resume continues the goal.'), 20_000);
    await sleep(1500);
    assert.equal(mock.requests.length, seen, 'work resumed after "Not now"');
    assert.equal(entries().findLast((entry) => entry.customType === 'pig-goal').data.status, 'paused');
    capture('dismissed-120');

    // Nothing is offered a second time.
    stopSession();
    await launch('--continue');
    await sleep(2000);
    assert.ok(!screen().includes('Resume the'), screen());
  });

  it('resumes a cut turn without asking once told to, after a closed terminal', async () => {
    prepare();
    mkdirSync(join(agentDir(), 'pig-durable'));
    writeFileSync(settingsFile(), '{"autoResume": true}');
    await launch();
    await submit('SLOW');
    await until('the running turn', () => entries().some((entry) => JSON.stringify(entry).includes('sleep 32')), 40_000);
    stopSession(); // the terminal goes away: piglin gets SIGHUP and shuts down

    const seen = mock.requests.length;
    await launch('--continue');
    await until('the model to be told', () => mock.requests.length > seen, 30_000);
    const told = textOf(mock.requests.at(-1).at(-1));
    assert.match(told, /Your last turn was cut off/);
    await until('the reply', has('OK from the mock.'), 30_000);
    assert.ok(!screen().includes('Resume the last turn?'), screen());
    assert.equal(records('recovery').at(-1)?.attempts ?? 0, 0, 'a settled turn resets the count');
  });

  it('offers the goal and its turn after a signal ended piglin in the middle of it', async () => {
    prepare();
    await launch();
    await submit('/goal SLOW crawl');
    await until('the running turn', () => entries().some((entry) => JSON.stringify(entry).includes('sleep 32')), 40_000);
    process.kill(Number(tmux('display-message', '-p', '-t', session, '#{pane_pid}').trim()), 'SIGTERM');
    stopSession();

    assert.equal(records('turn').at(-1).status, 'running');
    await launch('--continue');
    await until('the question', has('the goal, the last turn?'), 30_000);
  });

  // PiG ends by force after 5 s when its shutdown hangs.
  it('ends like a quit when the terminal closes in the middle of a turn', async () => {
    prepare();
    const told = join(dir, 'session_shutdown');
    mkdirSync(join(agentDir(), 'extensions'));
    writeFileSync(join(agentDir(), 'extensions', 'probe.ts'), `import { writeFileSync } from 'node:fs';
export default (pi) => pi.on('session_shutdown', (event) => writeFileSync('${told}', event.reason));\n`);
    await launch();
    await submit('SPAWN');
    await until('the job', () => running('sleep 31'), 40_000);
    await until('the agent to be idle', () => records('turn').at(-1)?.status === 'done', 30_000);
    await submit('/goal SLOW crawl');
    await until('the command', () => running('sleep 32'), 40_000);

    const start = Date.now();
    stopSession();
    const took = Date.now() - start;

    assert.ok(existsSync(told), `no session_shutdown, piglin took ${took} ms to end`);
    assert.equal(readFileSync(told, 'utf8'), 'quit');
    assert.ok(!running('sleep 31'), 'the job outlived piglin');
    assert.ok(!running('sleep 32'), 'the command outlived piglin');
    assert.ok(took < 4000, `piglin took ${took} ms to end`);

    await launch('--continue');
    await until('the question', has('Resume 1 subagent, 1 bash job, the goal, the last turn?'), 30_000);
  });

  it('does not offer a turn stopped with esc before the terminal closed', async () => {
    prepare();
    await launch();
    await submit('SLOW');
    await until('the running turn', () => entries().some((entry) => JSON.stringify(entry).includes('sleep 32')), 40_000);
    key('Escape');
    await until('the stopped turn', () => records('turn').at(-1)?.status === 'done', 20_000);
    stopSession();

    await launch('--continue');
    await sleep(2000);
    assert.ok(!screen().includes('Resume the last turn?'), screen());
  });

  it('does not call a question\'s own card interrupted while it waits', async () => {
    prepare();
    await launch();
    await submit('QUESTION');
    await until('the dialog', has('enter select'), 30_000);
    await sleep(500);
    assert.ok(!screen().includes('interrupted'), screen());
  });

  it('survives /reload with a subagent running and asks where the question can be seen', async () => {
    prepare();
    await launch();
    await submit('SPAWN');
    await until('the agent to be idle', () => records('turn').at(-1)?.status === 'done', 40_000);
    await submit('/reload');
    await until('the question', has('Resume 1 subagent, 1 bash job?'), 40_000);
    await sleep(2500);
    assert.ok(screen().includes('Resume 1 subagent, 1 bash job?'), 'the reload hid the question\n' + screen());
    key('Escape');
    await until('the stopped card', () => rows().some((row) => /agent {2}explore.*stopped/.test(row)), 20_000);
  });

  it('draws the cards of earlier messages and commands when the session is reopened', async () => {
    prepare();
    await launch();
    await submit('SPAWN');
    await until('the agent to be idle', () => records('turn').at(-1)?.status === 'done', 40_000);
    await submit('!echo from-the-user');
    await until('the command card', has('bash  $ echo from-the-user'), 20_000);
    await until('the job report', has(' bash job '), 50_000);
    await sleep(1500);
    stopSession();
    await launch('--continue');
    // The question about the stopped subagent covers the middle of the chat.
    await until('the resume question', has('Resume 1 subagent?'), 20_000);
    key('Escape');
    // The reopened session is the user's, never a subagent's transcript.
    await until('the replayed cards', () => screen().includes(' bash job ') &&
      screen().includes('bash  $ echo from-the-user'), 20_000);
  });
});
