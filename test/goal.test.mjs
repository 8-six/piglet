// Goal e2e: the goal extension continues the model without another user message, the model completes or blocks it
// through the goal tool, pause/resume/clear clear the pill, configurable budgets in /settings apply to new goals,
// /goal reports the status without an overlay, the budget stops continuation, and a denied tool call in a
// continuation still asks permission.
import assert from 'node:assert/strict';
import { after, describe, it } from 'node:test';
import { createServer } from 'node:http';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import {
  binary, use, tmux, type, enter, key, screen, rows, resize, sleep, until, stop, stopSession,
  liveState, workDir, goCaches,
} from './tmux.mjs';

const POST = 'POST';
const CHAT = '/chat/completions';
const agentDir = () => join(dirname(workDir()), 'agent');
const permissionsFile = () => join(agentDir(), 'pig-crush', 'permissions.json');
const goalSettingsFile = () => join(agentDir(), 'pig-crush', 'goal.json');
const goalSettings = () => JSON.parse(readFileSync(goalSettingsFile(), 'utf8'));
const work = (name) => join(workDir(), name);
const goal = () => {
  try {
    return liveState().goal;
  } catch {
    return undefined;
  }
};
const posts = (mock) => mock.requests.filter((request) => request.method === POST);

function contentOf(message) {
  if (Array.isArray(message.content)) {
    return message.content.map((part) => (part && typeof part === 'object' ? String(part.text ?? '') : '')).join('\n');
  }

  return String(message.content ?? '');
}

function goalPrompt(messages) {
  for (let i = messages.length - 1; i >= 0; i -= 1) {
    const message = messages[i];
    if (message.role !== 'user') continue;
    const content = contentOf(message);
    if (!content.startsWith('Goal:')) continue;
    return {
      text: content.split('\n')[0].replace(/^Goal: /, ''),
      turns: Number(/Turns: (\d+)\//.exec(content)?.[1] ?? 0),
      content,
    };
  }

  return undefined;
}

// startGoalMock is a local OpenAI-compatible provider whose replies depend on the goal objective and turn.
async function startGoalMock() {
  const requests = [];
  let callID = 0;

  const sendJSON = (res, status, body) => {
    res.writeHead(status, { 'content-type': 'application/json' });
    res.end(JSON.stringify(body));
  };

  const server = createServer((req, res) => {
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf8');
      let body = {};
      try {
        body = raw ? JSON.parse(raw) : {};
      } catch {
        sendJSON(res, 400, { error: { message: 'bad json' } });
        return;
      }

      requests.push({ method: req.method, url: req.url, body });
      if (req.method === 'GET') {
        sendJSON(res, 200, { object: 'list', data: [{ id: 'mock-1', object: 'model' }] });
        return;
      }

      if (!req.url.endsWith(CHAT)) {
        sendJSON(res, 404, { error: { message: 'not found' } });
        return;
      }

      handle(res, body, () => {
        callID += 1;
        return `call_goal_${callID}`;
      }).catch(() => { /* the client closed the stream */ });
    });
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;

  return {
    url: `http://127.0.0.1:${port}/v1`,
    requests,
    close() {
      return new Promise((resolve) => server.close(resolve));
    },
  };
}

function usage(total) {
  return {
    prompt_tokens: Math.max(0, total - 2),
    completion_tokens: 2,
    total_tokens: total,
    prompt_tokens_details: { cached_tokens: 0 },
  };
}

function startStream(res) {
  res.writeHead(200, {
    'content-type': 'text/event-stream',
    'cache-control': 'no-cache',
    connection: 'keep-alive',
  });

  const chunk = (delta, finish = null, tokens = undefined) => {
    if (res.destroyed) return;
    const event = {
      id: 'chatcmpl-goal',
      object: 'chat.completion.chunk',
      created: Math.floor(Date.now() / 1000),
      model: 'mock-1',
      choices: [{ index: 0, delta, finish_reason: finish }],
    };
    if (tokens !== undefined) event.usage = usage(tokens);
    res.write('data: ' + JSON.stringify(event) + '\n\n');
  };

  const done = () => {
    if (!res.destroyed) res.end('data: [DONE]\n\n');
  };

  return { chunk, done };
}

async function replyText(res, text, tokens = 1000) {
  const stream = startStream(res);
  stream.chunk({ role: 'assistant', content: text });
  stream.chunk({}, 'stop', tokens);
  stream.done();
}

async function replyTool(res, id, name, args, tokens = 1000) {
  const stream = startStream(res);
  stream.chunk({
    role: 'assistant',
    tool_calls: [{ index: 0, id, type: 'function', function: { name, arguments: '' } }],
  });
  stream.chunk({ tool_calls: [{ index: 0, function: { arguments: JSON.stringify(args) } }] });
  stream.chunk({}, 'tool_calls', tokens);
  stream.done();
}

async function handle(res, body, nextID) {
  const messages = body.messages ?? [];
  const last = messages[messages.length - 1] ?? {};
  const lastText = contentOf(last);
  const prompt = goalPrompt(messages);

  if (last.role === 'tool') {
    if (/denied/i.test(lastText)) {
      await replyText(res, 'The write was denied.');
      return;
    }

    if (prompt?.text.includes('Checkpoint task') && !lastText.includes('Goal paused') &&
      !lastText.includes('Goal marked')) {
      await replyText(res, 'Wrote the checkpoint file.');
      return;
    }

    await replyText(res, 'Goal call finished.');
    return;
  }

  if (last.role === 'user' && prompt && lastText.startsWith('Goal:')) {
    const objective = prompt.text;

    if (objective.includes('Ship the milestone')) {
      if (prompt.turns === 0) {
        await replyText(res, 'Working on the milestone.');
      } else {
        await replyTool(res, nextID(), 'goal', { action: 'complete', reason: 'milestone shipped' });
      }

      return;
    }

    if (objective.includes('Pausable task')) {
      await sleep(1400);
      await replyText(res, 'Still working on the pausable task.');
      return;
    }

    if (objective.includes('Budget task')) {
      await replyText(res, 'Spent the whole budget.', 200001);
      return;
    }

    if (objective.includes('Permission task')) {
      if (prompt.turns === 0) {
        await replyTool(res, nextID(), 'write', { path: 'denied-by-goal.txt', content: 'must not exist\n' });
      } else {
        await replyTool(res, nextID(), 'goal', { action: 'blocked', reason: 'write was denied' });
      }

      return;
    }

    if (objective.includes('Checkpoint task')) {
      if (prompt.turns === 0) {
        await replyTool(res, nextID(), 'write', { path: 'goal-note.txt', content: 'from goal\n' });
      } else {
        await replyTool(res, nextID(), 'goal', { action: 'complete', reason: 'wrote the note' });
      }

      return;
    }

    if (objective.includes('Reopen task')) {
      await replyTool(res, nextID(), 'goal', { action: 'blocked', reason: 'needs the user' });
      return;
    }

    if (objective.includes('Blocked capture')) {
      await replyTool(res, nextID(), 'goal', { action: 'blocked', reason: 'waiting for review' });
      return;
    }
  }

  await replyText(res, 'OK from goal mock.');
}

let mock;
let dir = '';

function freshDir() {
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-goal-'));
  for (const sub of ['agent', 'agent/pig-crush', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
}

function launch(flags = '') {
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), TERM: 'xterm-256color', COLORTERM: 'truecolor',
    PATH: `${dirname(process.execPath)}:${process.env.PATH}`, ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  const session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', '140', '-y', '40', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' ${flags} --model mock/mock-1`);
}

function prepareSession() {
  freshDir();
  writeFileSync(join(dir, 'agent', 'settings.json'), JSON.stringify({ theme: 'dark', defaultProjectTrust: 'always' }));
  writeFileSync(join(dir, 'agent', 'models.json'), JSON.stringify({ providers: {
    mock: {
      baseUrl: mock.url, api: 'openai-completions', apiKey: 'mock',
      models: [{
        id: 'mock-1', name: 'Goal Mock', reasoning: true, input: ['text'],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096,
      }],
    },
  } }));
}

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

describe('goal', () => {
  it('sets a goal, continues without another user message, and stops when the tool completes it', async () => {
    mock = await startGoalMock();
    prepareSession();
    launch();
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(2000);

    await submit('/goal Ship the milestone');
    await until('the goal to continue', () => goal()?.turns >= 1 || goal()?.status === 'completed', 30_000);
    await until('the goal to complete', () => goal()?.status === 'completed', 30_000);

    const state = goal();
    assert.equal(state.stopReason, 'completed');
    assert.equal(state.reason, 'milestone shipped');
    assert.equal(state.turns, 1);
    assert.equal(state.tokens, 2000);
    assert.equal(state.maxTurns, 20);
    assert.equal(state.maxTokens, 200000);

    const requests = posts(mock).map((request) => goalPrompt(request.body.messages ?? []))
      .filter(Boolean);
    assert.ok(requests.some((prompt) => prompt.turns === 0 && prompt.text === 'Ship the milestone'), JSON.stringify(requests));
    assert.ok(requests.some((prompt) => prompt.turns === 1 && prompt.content.includes('call the goal tool') &&
      prompt.content.includes('Never change or request new permissions')), JSON.stringify(requests));

    await until('the goal tool card', () => screen().includes('milestone shipped') || screen().includes('Goal marked completed'));
    await until('the final answer after completion', () => screen().includes('Goal call finished.'), 10_000);
    const count = posts(mock).length;
    await sleep(1000);
    assert.equal(posts(mock).length, count, 'continuation ran after completion');
    await until('the completed sidebar row', () => screen().includes('Goal ─') && screen().includes('Ship the milestone') &&
      screen().includes('completed'), 10_000);
    assert.ok(!screen().includes('Goal 1/20'), 'the active pill stayed after completion');
  });

  it('reports the goal status on /goal and has no Goal overlay, keybind or palette row', async () => {
    await until('the completed sidebar', () => screen().includes('Goal ─') && screen().includes('Ship the milestone') &&
      screen().includes('completed'), 10_000);

    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('goal');
    await until('no Goal palette row', () => !screen().includes('Switch Model') && screen().includes('No matches.'));
    key('Escape');
    await until('the commands to close', () => !screen().includes('No matches.'));

    type('?');
    await until('the keybinds', () => screen().includes('Keybinds'));
    assert.ok(!screen().includes('ctrl+shift+g') && !screen().includes('Goal overlay'), screen());
    key('Escape');
    await until('the keybinds to close', () => !screen().includes('Keybinds'));

    await submit('/goal');
    await until('the status notice', () => ['Goal        Ship the milestone', 'Status      completed',
      'Turns       1/20', 'Tokens      2000/200000', 'Stop reason completed', 'milestone shipped']
      .every((text) => screen().includes(text)), 10_000);
    assert.ok(!screen().includes('esc close'), `a Goal overlay opened\n${screen()}`);
  });

  it('pauses, resumes and clears the goal without continuing after each command', async () => {
    const before = posts(mock).length;
    await submit('/goal Pausable task');
    await until('the pausable goal to start', () => goal()?.status === 'active' && posts(mock).length > before, 30_000);
    await until('the active pill', () => /Goal \d+\/20/.test(screen()) && screen().includes('Goal ─'), 10_000);
    await submit('/goal pause');
    await until('the paused state', () => goal()?.status === 'paused' && goal()?.stopReason === 'paused', 10_000);
    await sleep(1800);
    const pausedPosts = posts(mock).length;
    assert.equal(goal().turns, 0);
    assert.equal(posts(mock).length, pausedPosts, 'continuation ran while paused');
    assert.ok(!screen().includes('Goal 0/20'), 'the pill stayed while paused');

    await submit('/goal resume');
    await until('the resumed goal', () => goal()?.status === 'active' && posts(mock).length > pausedPosts, 10_000);
    await submit('/goal clear');
    await until('the cleared tombstone', () => goal()?.status === 'cleared', 10_000);
    const cleared = goal();
    assert.equal(cleared.text, '');
    assert.equal(cleared.turns, 0);
    assert.equal(cleared.tokens, 0);
    assert.equal(cleared.stopReason, 'cleared');
    await sleep(1800);
    assert.equal(posts(mock).length, pausedPosts + 1, 'continuation ran after clear');
    await until('the sidebar to hide the goal', () => !screen().includes('Goal ─'));
    await submit('/goal');
    await until('the cleared status notice', () => screen().includes('Goal cleared.'), 10_000);
    assert.ok(!screen().includes('esc close'), `a Goal overlay opened\n${screen()}`);
  });

  it('stops continuation when the token budget is exhausted', async () => {
    const before = posts(mock).length;
    await submit('/goal Budget task');
    await until('the budget stop', () => goal()?.status === 'budget-exhausted', 30_000);
    const state = goal();
    assert.equal(state.stopReason, 'budget');
    assert.ok(state.tokens >= 200000, JSON.stringify(state));
    assert.equal(posts(mock).length, before + 1, 'continuation ran after the budget stop');
    await until('the budget sidebar row', () => screen().includes('budget-exhausted'), 10_000);
    assert.ok(!screen().includes('Goal 0/20'), 'the active pill stayed after the budget stop');
  });

  it('still asks permission for a tool call during a continuation and respects the denial', async () => {
    writeFileSync(permissionsFile(), JSON.stringify({ enabled: true, permission: { write: 'ask' } }));
    await submit('/goal Permission task');
    await until('the permission dialog', () => screen().includes('Permission Required') &&
      /Tool\s+write/.test(screen()) && screen().includes('denied-by-goal.txt'), 30_000);
    key('Escape');
    await until('the blocked goal after denial', () => goal()?.status === 'paused' &&
      goal()?.stopReason === 'blocked', 30_000);
    assert.equal(goal().reason, 'write was denied');
    assert.ok(!existsSync(work('denied-by-goal.txt')), 'the denied write created a file');
    assert.ok(screen().includes('denied this write call') || screen().includes('The write was denied'),
      screen());
  });

  it('records files changed by a tool call in a continuation as a checkpoint', async () => {
    writeFileSync(permissionsFile(), JSON.stringify({ enabled: false }));
    await submit('/goal Checkpoint task');
    await until('the checkpoint file', () => existsSync(work('goal-note.txt')) &&
      readFileSync(work('goal-note.txt'), 'utf8') === 'from goal\n', 30_000);
    await until('the completed checkpoint goal', () => goal()?.status === 'completed', 30_000);
    await until('the checkpoint report', () => {
      try {
        return liveState().checkpoints?.checkpoints?.some((cp) =>
          cp.files?.some((file) => file.path === 'goal-note.txt' && file.change === 'created'));
      } catch {
        return false;
      }
    }, 30_000);
    const checkpoint = liveState().checkpoints.checkpoints.find((cp) =>
      cp.files?.some((file) => file.path === 'goal-note.txt'));
    assert.ok(checkpoint, JSON.stringify(liveState().checkpoints));
  });

  it('shows a blocked goal in the sidebar and reports its status at both sizes', async () => {
    await submit('/goal Blocked capture');
    await until('the blocked goal', () => goal()?.status === 'paused' && goal()?.stopReason === 'blocked' &&
      goal()?.reason === 'waiting for review', 30_000);
    await until('the paused sidebar', () => screen().includes('Goal ─') && screen().includes('Blocked capture') &&
      screen().includes('paused') && screen().includes('blocked'), 10_000);

    for (const [w, h] of [[140, 40], [119, 30]]) {
      resize(w, h);
      await sleep(500);
      await submit('/goal');
      await until(`the ${w}x${h} status notice`, () => ['Goal        Blocked capture', 'Status      paused',
        'Stop reason blocked (waiting for review)'].every((text) => screen().includes(text)), 10_000);
      assert.ok(!screen().includes('esc close'), `${w}x${h} opened a Goal overlay\n${screen()}`);
    }

    resize(140, 40);
    await sleep(300);
  });

  after(async () => {
    stop();
    await mock?.close();
  });
});

describe('goal budgets settings', () => {
  const openGoalSettings = async () => {
    type('/settings');
    await sleep(400);
    enter();
    await until('the settings', () => screen().includes('Settings'), 10_000);
    for (let i = 0; i < 15 && !screen().includes('Objective length'); i += 1) {
      key('Tab');
      await sleep(120);
    }
    await until('the Goal settings page', () => ['Objective length', 'Turn budget', 'Token budget'].every(
      (text) => screen().includes(text)), 10_000);
  };

  const editField = async (label, input, shown, key, expected) => {
    enter();
    await sleep(150);
    type(input);
    await sleep(100);
    enter();
    await until(`the ${label} value`, () => rows().some((row) => row.includes(label) && row.includes(shown)) &&
      goalSettings()[key] === expected, 10_000);
  };

  it('edits budgets in /settings and applies them to new goals', async () => {
    mock = await startGoalMock();
    prepareSession();
    launch();
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(2000);

    await openGoalSettings();
    assert.ok(rows().some((row) => row.includes('Objective length') && row.includes('4k chars')), screen());
    assert.ok(rows().some((row) => row.includes('Turn budget') && row.includes('20 turns')), screen());
    assert.ok(rows().some((row) => row.includes('Token budget') && row.includes('200k tokens')), screen());

    await editField('Objective length', '100', '100 chars', 'maxText', 100);
    key('Down');
    await sleep(150);
    await editField('Turn budget', '3', '3 turns', 'maxTurns', 3);
    key('Down');
    await sleep(150);
    await editField('Token budget', '5000', '5k tokens', 'maxTokens', 5000);
    assert.deepEqual(goalSettings(), { maxText: 100, maxTurns: 3, maxTokens: 5000 });
    key('Escape');
    await until('the settings to close', () => !screen().includes('Objective length'), 10_000);

    await submit(`/goal ${'x'.repeat(101)}`);
    await until('the objective limit notice', () => screen().includes('goal text is too long') &&
      screen().includes('limit is 100'), 10_000);
    assert.ok(!goal()?.text && !goal()?.status, `the rejected objective started a goal\n${JSON.stringify(goal())}`);

    await submit('/goal Pausable task');
    await until('the configured goal', () => goal()?.status === 'active' && goal()?.maxTurns === 3 &&
      goal()?.maxTokens === 5000, 30_000);
    await until('the configured active pill and sidebar', () => /Goal \d+\/3/.test(screen()) &&
      screen().includes('/5k active') && screen().includes('Goal ─') &&
      screen().includes('Pausable task'), 10_000);
    await submit('/goal pause');
    await until('the paused configured goal', () => goal()?.status === 'paused', 10_000);
    await submit('/goal');
    await until('the configured status notice', () => screen().includes('Goal        Pausable task') &&
      screen().includes('Status      paused') && /Turns       \d+\/3/.test(screen()) &&
      /Tokens      \d+\/5000/.test(screen()), 10_000);
    assert.ok(!screen().includes('esc close'), `a Goal overlay opened\n${screen()}`);
    await sleep(1800);

    const before = posts(mock).length;
    await submit('/goal Budget task');
    await until('the configured budget stop', () => goal()?.status === 'budget-exhausted', 30_000);
    const state = goal();
    assert.equal(state.stopReason, 'budget');
    assert.equal(state.maxTurns, 3);
    assert.equal(state.maxTokens, 5000);
    assert.ok(state.tokens >= 5000, JSON.stringify(state));
    await sleep(1000);
    assert.equal(posts(mock).length, before + 1, 'continuation ran after the configured budget stop');
    await submit('/goal');
    await until('the budget status notice', () => screen().includes('Goal        Budget task') &&
      screen().includes('Status      budget-exhausted') && /Turns       \d+\/3/.test(screen()) &&
      /Tokens      \d+\/5000/.test(screen()), 10_000);
  });

  after(async () => {
    stop();
    await mock?.close();
  });
});

describe('goal persistence', () => {
  it('restores the goal of a reopened session', async () => {
    mock = await startGoalMock();
    prepareSession();
    launch();
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(2000);

    await submit('/goal Reopen task');
    await until('the persisted blocked goal', () => goal()?.status === 'paused' && goal()?.reason === 'needs the user',
      30_000);
    await until('the final answer after blocking', () => screen().includes('Goal call finished.'), 10_000);
    await sleep(300);
    const sessions = join(dir, 'agent', 'sessions');
    const files = existsSync(sessions) ? readdirSync(sessions, { recursive: true }) : [];
    const sessionFiles = files.filter((file) => String(file).endsWith('.jsonl'));
    assert.ok(sessionFiles.some((file) => readFileSync(join(sessions, String(file)), 'utf8')
      .includes('"customType":"crush-goal"')), `no crush-goal entry in ${sessionFiles}`);

    const postsBefore = posts(mock).length;
    stopSession();
    launch('--continue');
    await until('the reopened goal', () => goal()?.text === 'Reopen task' && goal()?.status === 'paused' &&
      goal()?.stopReason === 'blocked' && goal()?.reason === 'needs the user', 60_000);
    await until('the reopened sidebar', () => screen().includes('Goal ─') && screen().includes('Reopen task') &&
      screen().includes('paused'), 30_000);
    await sleep(1000);
    assert.equal(posts(mock).length, postsBefore, 'reopening a paused goal started a run');

    await submit('/goal');
    await until('the reopened status notice', () => ['Goal        Reopen task', 'Status      paused',
      'Stop reason blocked (needs the user)'].every((text) => screen().includes(text)), 10_000);
    assert.ok(!screen().includes('esc close'), `reopening opened a Goal overlay\n${screen()}`);
  });

  after(async () => {
    stop();
    await mock?.close();
  });
});
