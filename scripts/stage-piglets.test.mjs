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

test('stage patches the modules of patches/upstream.json and repoints the frontend to them', (t) => {
  const root = mkdtempSync(join(tmpdir(), 'stage-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const dir of ['components', 'piglets/p/frontend', 'patches', 'release']) {
    mkdirSync(join(root, dir), { recursive: true });
  }
  writeFileSync(join(root, 'LICENSE'), 'license');
  writeFileSync(join(root, 'piglets/p/piglet.yaml'), '');
  writeFileSync(join(root, 'piglets/p/frontend/go.mod'), 'module p\n');
  writeFileSync(join(root, 'release/file'), 'old\n');
  writeFileSync(join(root, 'patches/upstream.json'), '{"modules": {"m": {"module": "example.com/m"}}}');
  writeFileSync(join(root, 'patches/0001-other-not-m.patch'), 'not applied to m');
  writeFileSync(join(root, 'patches/9001-m-new.patch'), '--- a/file\n+++ b/file\n@@ -1 +1 @@\n-old\n+new\n');

  stage(root, () => join(root, 'release'));

  const staged = join(root, 'dist/staged/piglets/p');
  assert.equal(readFileSync(join(staged, 'third_party/m/file'), 'utf8'), 'new\n');
  assert.equal(readFileSync(join(staged, 'frontend/go.mod'), 'utf8'),
    'module p\n\nreplace example.com/m => ../third_party/m\n');
});
