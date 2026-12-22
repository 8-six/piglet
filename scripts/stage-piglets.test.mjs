import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';

import { stage } from './stage-piglets.mjs';

test('stage puts the shared components inside each Piglet and repoints its paths', (t) => {
  const root = mkdtempSync(join(tmpdir(), 'stage-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const dir of ['components/a', 'piglets/p/frontend']) mkdirSync(join(root, dir), { recursive: true });
  writeFileSync(join(root, 'LICENSE'), 'license');
  writeFileSync(join(root, 'components/a/file'), 'a');
  writeFileSync(join(root, 'piglets/p/piglet.yaml'), 'packages:\n  a: local:../../components/a\n');
  writeFileSync(join(root, 'piglets/p/frontend/go.mod'), 'replace x => ../../../components/a\n');

  assert.deepEqual(stage(root), ['p']);

  const staged = join(root, 'dist/staged/piglets/p');
  const read = (path) => readFileSync(join(staged, path), 'utf8');
  assert.equal(read('piglet.yaml'), 'packages:\n  a: local:./components/a\n');
  assert.equal(read('frontend/go.mod'), 'replace x => ../components/a\n');
  assert.equal(read('components/a/file'), 'a');
});
