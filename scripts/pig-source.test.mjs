import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';

import { apply, exportPatches, series } from './pig-source.mjs';

// repository is a root with a release that holds a.txt and the workspace file a module zip cannot use.
function repository(t) {
  const root = mkdtempSync(join(tmpdir(), 'pig-source-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const release = join(root, 'release');
  for (const dir of ['patches', 'release']) mkdirSync(join(root, dir));
  writeFileSync(join(release, 'a.txt'), 'one\ntwo\nthree\n');
  writeFileSync(join(release, 'go.work'), 'use ./missing\n');
  writeFileSync(join(root, 'patches/upstream.json'), '{"modules":{"dep":{}}}');
  return { root, source: join(root, '.pig/source'), fetch: () => release };
}

const git = (dir, ...args) =>
  execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false', ...args], {
    cwd: dir, encoding: 'utf8',
  });

const commit = (dir, text, name) => {
  writeFileSync(join(dir, 'a.txt'), text);
  git(dir, 'commit', '--quiet', '--all', '--message', `change\n\nPatch: ${name}`);
};

test('an exported commit applies again and gives the same source', (t) => {
  const { root, source, fetch } = repository(t);
  apply(root, fetch);
  assert.ok(!existsSync(join(source, 'go.work')));

  writeFileSync(join(root, 'patches/9001-dep-other.patch'), 'a patch of a module');
  commit(source, 'one\n2\nthree\n', 'area-two.patch');
  assert.deepEqual(exportPatches(root), ['0001-area-two.patch']);
  assert.deepEqual(series(root), ['0001-area-two.patch']);
  assert.ok(existsSync(join(root, 'patches/9001-dep-other.patch')));

  const heads = [0, 1].map(() => {
    rmSync(source, { recursive: true });
    apply(root, fetch);
    return git(source, 'rev-parse', 'HEAD');
  });
  assert.equal(heads[0], heads[1]);
  assert.equal(readFileSync(join(source, 'a.txt'), 'utf8'), 'one\n2\nthree\n');
});

test('apply keeps a current source and refuses to drop work', (t) => {
  const { root, source, fetch } = repository(t);
  apply(root, fetch);
  writeFileSync(join(source, 'a.txt'), 'edited');
  apply(root, () => assert.fail('a current source is not fetched again'));

  writeFileSync(join(root, 'patches/9001-dep-other.patch'), 'a patch of a module');
  apply(root, fetch); // a patch of a module changes nothing
  writeFileSync(join(root, 'patches/upstream.json'), '{"version":"next"}');
  assert.throws(() => apply(root, fetch), /has changes that are not in patches/);
});

test('a patch that no longer applies stops with the way to resolve it', (t) => {
  const { root, source, fetch } = repository(t);
  apply(root, fetch);
  commit(source, 'one\n2\nthree\n', 'area-two.patch');
  exportPatches(root);
  rmSync(source, { recursive: true });
  writeFileSync(join(fetch(), 'a.txt'), 'other\n');

  assert.throws(() => apply(root, fetch), /git am --continue/);
  assert.throws(() => exportPatches(root), /finish git am/);
});

test('a commit without a Patch line is refused', (t) => {
  const { root, source, fetch } = repository(t);
  apply(root, fetch);
  writeFileSync(join(source, 'a.txt'), 'x');
  git(source, 'commit', '--quiet', '--all', '--message', 'no name');
  assert.throws(() => exportPatches(root), /needs a last line/);
});

test('a new commit takes its number from its place in the history', (t) => {
  const { root, source, fetch } = repository(t);
  apply(root, fetch);
  commit(source, 'one\n2\nthree\n', 'area-two.patch');
  exportPatches(root);
  commit(source, 'one\n2\n3\n', 'area-three.patch');
  assert.deepEqual(exportPatches(root), ['0001-area-two.patch', '0002-area-three.patch']);
  assert.deepEqual(series(root), ['0001-area-two.patch', '0002-area-three.patch']);
});

test('a patch without a number is refused', (t) => {
  const { root, fetch } = repository(t);
  writeFileSync(join(root, 'patches/loose.patch'), '');
  assert.throws(() => apply(root, fetch), /is not named/);
});
