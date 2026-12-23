// OpenAI-compatible mock provider for e2e tests: an HTTP server on 127.0.0.1 that streams replies, reasoning, usage and
// tool calls in the chat-completions SSE format. Prompt keywords pick the scenario, as the black-box tester's
// mock_model.py did. No request leaves the machine.
import { createServer } from 'node:http';

// startMockProvider listens on a free loopback port and returns its URL, the requests seen and a close function.
// Scenarios: a message holding "read", "write", "edit", "todo", "ask", "delegate", "slowbash", "background", "bash",
// "grep", "long" or "error" streams that tool call or reply; "429" answers HTTP 429. failNext makes the next request
// answer that HTTP status once.
// get, when given, answers a GET: it takes the path after /v1 and returns the data member, or undefined for a 404.
export async function startMockProvider({ get } = {}) {
  const requests = [];
  const state = { nextStatus: 0, id: 0 };

  const server = createServer((req, res) => {
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf8');
      let body = {};
      try {
        body = raw ? JSON.parse(raw) : {};
      } catch {
        res.writeHead(400, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: { message: 'bad json' } }));
        return;
      }
      requests.push({ method: req.method, url: req.url, body });
      if (req.method === 'GET' && get) {
        const data = get(req.url.replace(/^\/v1/, ''));
        res.writeHead(data === undefined ? 404 : 200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ data }));
        return;
      }
      if (req.method === 'GET') {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ object: 'list', data: [{ id: 'mock-1', object: 'model' }] }));
        return;
      }
      if (state.nextStatus) {
        const status = state.nextStatus;
        state.nextStatus = 0;
        sendError(res, status);
        return;
      }
      handleChat(res, body, state).catch(() => { /* the client closed the stream */ });
    });
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;

  return {
    url: `http://127.0.0.1:${port}/v1`,
    port,
    requests,
    failNext(status = 429) {
      state.nextStatus = status;
    },
    close() {
      return new Promise((resolve) => server.close(resolve));
    },
  };
}

function sendError(res, status) {
  res.writeHead(status, { 'content-type': 'application/json', 'retry-after': '0' });
  res.end(JSON.stringify({ error: { message: `mock error ${status}`, type: status === 429 ? 'rate_limit_error' : 'mock_error' } }));
}

async function handleChat(res, req, state) {
  const messages = req.messages ?? [];
  const last = messages[messages.length - 1] ?? {};
  const role = last.role;
  let content = last.content ?? '';
  if (Array.isArray(content)) {
    content = content.map((part) => (part && typeof part === 'object' ? String(part.text ?? '') : '')).join('\n');
  }
  content = String(content);

  if (/\b429\b/.test(content)) {
    sendError(res, 429);
    return;
  }

  const stream = new Stream(res, state);
  if (role === 'tool') {
    await stream.text('Done with tool. ' + content.slice(0, 120).replaceAll('\n', ' '));
    return;
  }
  if (role !== 'user') {
    await stream.text('Ack.');
    return;
  }

  const low = content.toLowerCase();
  if (low.includes('read')) {
    await stream.toolCall('read', { path: 'main.go' });
  } else if (low.includes('write')) {
    await stream.toolCall('write', { path: 'created_by_model.txt', content: 'hello from mock\n' });
  } else if (low.includes('edit')) {
    await stream.toolCall('edit', { path: 'notes.txt', edits: [{ oldText: 'line2', newText: 'line2 edited' }] });
  } else if (low.includes('todo')) {
    await stream.toolCall('todo', { todos: [
      { content: 'First task', status: 'in_progress', activeForm: 'Doing first task' },
      { content: 'Second task', status: 'pending', activeForm: 'Doing second task' },
    ] });
  } else if (low.includes('ask')) {
    await stream.toolCall('ask', { questions: [{
      question: 'Pick one?',
      header: 'Choice',
      options: [
        { label: 'Alpha', description: 'first option' },
        { label: 'Beta', description: 'second option' },
      ],
    }] });
  } else if (low.includes('delegate')) {
    await stream.toolCall('agent', {
      action: 'run', run_in_background: false, prompt: 'CHILD look', subagent_type: 'explore',
    });
  } else if (low.includes('background')) {
    await stream.toolCall('bash', { command: 'sleep 3; echo bg-done', background: true });
  } else if (low.includes('slowbash')) {
    await stream.toolCall('bash', { command: 'sleep 6; echo slow-done' });
  } else if (low.includes('bash')) {
    await stream.toolCall('bash', { command: 'echo hello-from-mock' });
  } else if (low.includes('grep')) {
    await stream.toolCall('grep', { pattern: 'hello', path: '.' });
  } else if (low.includes('long')) {
    await stream.long();
  } else if (low.includes('error')) {
    stream.start();
    stream.chunk({ role: 'assistant', content: 'before error ' });
    await sleep(20);
    stream.chunk({}, 'error');
    stream.done();
  } else {
    await stream.text('OK from mock model.');
  }
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const chunkDelay = 80; // keeps a turn over stats.MinSpeedTime (200 ms) so SPEED has a sample

class Stream {
  constructor(res, state) {
    this.res = res;
    this.state = state;
    this.started = false;
  }

  start() {
    if (this.started) return;
    this.started = true;
    this.res.writeHead(200, {
      'content-type': 'text/event-stream',
      'cache-control': 'no-cache',
      connection: 'keep-alive',
    });
  }

  send(obj) {
    if (this.res.destroyed) return;
    this.res.write('data: ' + JSON.stringify(obj) + '\n\n');
  }

  chunk(delta, finish = null, usage) {
    this.start();
    const obj = {
      id: 'chatcmpl-mock',
      object: 'chat.completion.chunk',
      created: Math.floor(Date.now() / 1000),
      model: 'mock-1',
      choices: [{ index: 0, delta, finish_reason: finish }],
    };
    if (usage !== undefined) obj.usage = usage;
    this.send(obj);
  }

  done() {
    if (!this.res.destroyed) {
      this.res.write('data: [DONE]\n\n');
      this.res.end();
    }
  }

  async text(text) {
    this.chunk({ role: 'assistant', reasoning_content: 'Considering the request briefly.' });
    await sleep(20);
    this.chunk({ role: 'assistant', content: '' });
    const words = text.split(' ');
    for (let i = 0; i < words.length; i++) {
      this.chunk({ content: words[i] + (i < words.length - 1 ? ' ' : '') });
      await sleep(chunkDelay);
    }
    this.chunk({}, 'stop', {
      prompt_tokens: 1000,
      completion_tokens: words.length,
      total_tokens: 1000 + words.length,
      prompt_tokens_details: { cached_tokens: 600 },
    });
    this.done();
  }

  async toolCall(name, args) {
    const argText = JSON.stringify(args);
    this.chunk({ role: 'assistant', reasoning_content: `Calling ${name}.` });
    this.chunk({ role: 'assistant', tool_calls: [{
      index: 0, id: 'call_mock_1', type: 'function', function: { name, arguments: '' },
    }] });
    await sleep(chunkDelay);
    for (let i = 0; i < argText.length; i += 12) {
      this.chunk({ tool_calls: [{ index: 0, function: { arguments: argText.slice(i, i + 12) } }] });
      await sleep(20);
    }
    this.chunk({}, 'tool_calls', {
      prompt_tokens: 1000,
      completion_tokens: 10,
      total_tokens: 1010,
      prompt_tokens_details: { cached_tokens: 600 },
    });
    this.done();
  }

  async long() {
    for (let i = 1; i <= 14; i++) {
      this.chunk({ role: 'assistant', reasoning_content: `Reasoning step ${i}. `.repeat(5) });
      await sleep(30);
    }
    for (let i = 1; i <= 30; i++) {
      this.chunk({ content: `Line ${String(i).padStart(2, '0')} of a long mock response with some text to scroll.\n` });
      await sleep(30);
    }
    this.chunk({}, 'stop', {
      prompt_tokens: 1000,
      completion_tokens: 200,
      total_tokens: 1200,
      prompt_tokens_details: { cached_tokens: 600 },
    });
    this.done();
  }
}
