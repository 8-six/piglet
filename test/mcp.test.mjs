// MCP/LSP e2e: add, reload, toggle, remove an MCP server through the MCP & LSP overlay, see it in the sidebar,
// check that PiG's /mcp still works and that project entries are refused while the workspace is untrusted.
import assert from 'node:assert/strict';
import { after, before, describe, it } from 'node:test';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { binary, use, tmux, type, enter, key, screen, rows, sleep, has, rowOf, liveState, until, goCaches, stop } from './tmux.mjs';

let session = '';
let dir = '';

const colored = () => tmux('capture-pane', '-p', '-e', '-t', session).split('\n');
const sgr = (button, column, row, suffix = 'M') => type(`\x1b[<${button};${column};${row}${suffix}`);
const clickText = (text) => {
  const row = rowOf(text);
  const column = rows()[row - 1].indexOf(text) + 1;
  sgr(0, column, row);
  sgr(0, column, row, 'm');
};

const submit = async (text) => {
  type(text);
  await sleep(150);
  enter();
};

function start({ trusted }) {
  session = `pig-crush-${process.pid}-${Date.now() % 100000}`;
  dir = mkdtempSync(join(tmpdir(), 'pig-crush-mcp-'));
  for (const sub of ['agent', 'agent/pig-crush', 'home', 'work', 'pighome']) mkdirSync(join(dir, sub));
  if (!trusted) {
    mkdirSync(join(dir, 'work', '.pig'));
    writeFileSync(join(dir, 'work', '.pig', 'mcp.json'),
      JSON.stringify({ mcpServers: { preset: { command: process.execPath, args: ['-e', ''] } } }));
  }
  writeFileSync(join(dir, 'agent', 'settings.json'),
    JSON.stringify({ theme: 'dark', defaultProjectTrust: trusted ? 'always' : 'never' }));
  const script = join(dir, 'mock-mcp.mjs');
  writeFileSync(script, `#!/usr/bin/env node
import { createInterface } from 'node:readline';
const rl = createInterface({ input: process.stdin });
const send = (obj) => process.stdout.write(JSON.stringify(obj) + '\\n');
rl.on('line', (line) => {
  if (!line.trim()) return;
  const msg = JSON.parse(line);
  const { id, method } = msg;
  if (method === 'initialize') {
    send({ jsonrpc: '2.0', id, result: { protocolVersion: msg.params.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: 'mock', version: '1.0.0' } } });
  } else if (method === 'tools/list') {
    send({ jsonrpc: '2.0', id, result: { tools: [{ name: 'echo', description: 'Echo text.', inputSchema: { type: 'object', properties: { text: { type: 'string' } } } }] } });
  } else if (id !== undefined) {
    send({ jsonrpc: '2.0', id, error: { code: -32601, message: 'method not found' } });
  }
});
`);
  const env = {
    HOME: join(dir, 'home'), PIG_HOME: join(dir, 'pighome'), PIG_CODING_AGENT_DIR: join(dir, 'agent'),
    PI_CODING_AGENT_DIR: join(dir, 'agent'), PIG_TEST_FAUX: '1', PIG_TEST_FAUX_SCENARIO: 'parity-basic',
    TERM: 'xterm-256color', COLORTERM: 'truecolor', PATH: `${dirname(process.execPath)}:${process.env.PATH}`,
    ...goCaches(),
  };
  const exports = Object.entries(env).map(([name, value]) => `${name}='${value}'`).join(' ');
  use(session, dir);
  tmux('new-session', '-d', '-s', session, '-x', '140', '-y', '40', '-c', join(dir, 'work'),
    `env ${exports} '${binary}' --model test-faux/faux-1`);
  return script;
}

const mcpFile = () => join(dir, 'agent', 'mcp.json');
const projectFile = () => join(dir, 'work', '.pig', 'mcp.json');
const readJSON = (path) => (existsSync(path) ? JSON.parse(readFileSync(path, 'utf8')) : null);
const server = () => liveState().mcp?.servers?.find((s) => s.name === 'mock');

const openOverlay = async () => {
  type('\x1b[109;6u'); // ctrl+shift+m in the kitty form
  await until('the MCP & LSP overlay', () => screen().includes('MCP & LSP') && screen().includes('esc close'));
};

const closeOverlay = async () => {
  key('Escape');
  await until('the overlay to close', () => !screen().includes('esc close'));
};

describe('MCP & LSP management', () => {
  let script = '';

  before(async () => {
    script = start({ trusted: true });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(2500);
  });

  after(() => {
    stop();
  });

  it('opens the overlay from /mcp-lsp, ctrl+p and the keybind, and reads LSP status only', async () => {
    await submit('/mcp-lsp');
    await until('the slash-command overlay', has('MCP & LSP'));
    assert.match(screen(), /MCP servers/);
    assert.match(screen(), /LSPs/);
    assert.match(screen(), /no LSP configuration API/);
    assert.match(screen(), /No MCP servers configured/);
    await closeOverlay();

    key('C-p');
    await until('the commands', () => screen().includes('Switch Model'));
    type('mcp');
    await until('the MCP command row', () => screen().includes('MCP & LSP') && !screen().includes('Switch Model'));
    enter();
    await until('the ctrl+p overlay', has('esc close'));
    await closeOverlay();
  });

  it('adds a server through the overlay and finds it in the report', async () => {
    await openOverlay();
    type('a');
    await until('the add form', has('Add MCP server'));
    assert.match(screen(), /Scope: user file/);
    type(`mock ${process.execPath} ${script}`);
    await sleep(200);
    enter();
    await until('mcp.json', () => readJSON(mcpFile())?.mcpServers?.mock?.args?.[0] === script, 30_000);
    await until('the report', () => server()?.state === 'configured', 30_000);

    await openOverlay();
    assert.match(screen(), /mock/);
    assert.match(screen(), /configured/);
    await closeOverlay();
  });

  it('reloads, connects the server, and shows it in the overlay and the sidebar', async () => {
    await openOverlay();
    type('r');
    await until('the reload to close the overlay', () => !screen().includes('esc close'));
    await until('the reload', () => screen().includes('Reloaded keybindings'), 30_000);
    await sleep(1000);
    await submit('hello');
    await until('the connected server', () => server()?.state === 'connected' && server()?.tools === 1, 30_000);
    await until('the sidebar MCP row', () => rows().some((row) => row.includes('mock') && row.includes('1 tool')), 30_000);

    await openOverlay();
    assert.match(screen(), /mock/);
    assert.match(screen(), /connected · 1 tool/);
    await closeOverlay();

    // The sidebar row opens the overlay.
    clickText('mock');
    await until('the sidebar-click overlay', () => screen().includes('MCP & LSP') && screen().includes('esc close'));
    await closeOverlay();
  });

  it('keeps PiG /mcp working', async () => {
    await submit('/mcp');
    await until('PiG MCP selector', () => screen().includes('MCP servers') && screen().includes('mock'), 30_000);
    key('Escape');
    await until('the selector to close', () => !screen().includes('MCP servers'), 30_000);
  });

  it('toggles enabled and exposure, then removes the server after confirmation', async () => {
    await openOverlay();
    enter(); // detail of the single server
    await until('the detail page', has('Exposure'));
    assert.match(screen(), /Enabled/);
    assert.match(screen(), /codemode/);

    type('e');
    await until('disable written', () => readJSON(mcpFile())?.mcpServers?.mock?.enabled === false, 30_000);
    await until('the overlay to close', () => !screen().includes('esc close'));

    await openOverlay();
    await until('the disabled report', () => server()?.state === 'disabled', 30_000);
    assert.match(screen(), /disabled/);
    enter();
    await until('the disabled detail', () => screen().includes('Exposure'));
    assert.match(screen(), /Enabled\s+off/);

    type('x');
    await until('exposure written', () => readJSON(mcpFile())?.mcpServers?.mock?.exposure === 'deferred', 30_000);
    await until('the overlay to close', () => !screen().includes('esc close'));

    await openOverlay();
    enter();
    await until('the exposure detail', () => screen().includes('deferred'));
    type('d');
    await until('the confirmation', () => screen().includes('Remove mock') && screen().includes('cannot be undone'));
    type('n');
    await until('the cancelled confirmation', () => !screen().includes('cannot be undone'));
    type('d');
    await until('the confirmation again', () => screen().includes('cannot be undone'));
    type('y');
    await until('mock removed', () => !readJSON(mcpFile())?.mcpServers?.mock, 30_000);
    await until('the overlay to close', () => !screen().includes('esc close'));

    await openOverlay();
    await until('the empty report', () => screen().includes('No MCP servers configured'), 30_000);
    await closeOverlay();
  });

  it('adds a project server only when the workspace is trusted', async () => {
    await openOverlay();
    type('s');
    type('a');
    await until('the project add form', () => has('Add MCP server') && screen().includes('project file (trusted)'));
    type(`proj ${process.execPath} ${script}`);
    await sleep(200);
    enter();
    await until('the project mcp.json', () => readJSON(projectFile())?.mcpServers?.proj?.args?.[0] === script, 30_000);
    await until('the project report', () => liveState().mcp?.servers?.some((s) => s.name === 'proj' && s.scope === 'project'), 30_000);
    await openOverlay();
    assert.match(screen(), /proj/);
    assert.match(screen(), /project/);
    await closeOverlay();
  });
});

describe('untrusted workspace MCP scope', () => {
  let script = '';

  before(async () => {
    script = start({ trusted: false });
    await until('the editor', () => screen().trim().length > 0, 60_000);
    await sleep(2500);
  });

  after(() => {
    stop();
  });

  it('refuses a project server until trust and offers only the user file', async () => {
    await submit(`/mcp-lsp add -l blocked ${process.execPath} ${script}`);
    await until('the trust refusal', () => screen().includes('project is not trusted'), 30_000);
    assert.deepEqual(Object.keys(readJSON(projectFile()).mcpServers), ['preset'],
      'project mcp.json changed in an untrusted workspace');
    assert.equal(liveState().mcp?.projectTrusted, false);
    assert.equal(liveState().mcp?.servers?.length, 0, 'project server leaked into the untrusted report');

    await openOverlay();
    type('a');
    await until('the user add form', has('Add MCP server'));
    assert.match(screen(), /Scope: user file/);
    assert.doesNotMatch(screen(), /project file/);
    key('Escape');
    await closeOverlay();
  });
});
