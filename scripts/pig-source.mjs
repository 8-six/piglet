// The PiG source that piglin is built from: the release in patches/upstream.json with its patches of patches/ applied in
// the order of their numbers, one commit each. A patch of one of the modules of upstream.json is not one of them.
//
// Usage: node scripts/pig-source.mjs apply    # write .pig/source, unless it is current
//        node scripts/pig-source.mjs export   # write the commits of .pig/source back to patches/
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  chmodSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const base = 'upstream'; // the tag of the unpatched release
const stamp = '.git/patches.sha256';

// Fixed names, dates and settings give the same commits on every machine, whatever its Git configuration.
const identity = { NAME: 'piglin', EMAIL: 'piglin@localhost', DATE: '2000-01-01T00:00:00Z' };
const env = { ...process.env, GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1' };
for (const [key, value] of Object.entries(identity)) {
  env[`GIT_AUTHOR_${key}`] = value;
  env[`GIT_COMMITTER_${key}`] = value;
}

const git = (dir, ...args) =>
  execFileSync('git', ['-c', 'core.autocrlf=false', '-c', 'gc.auto=0', ...args], {
    cwd: dir, env, encoding: 'utf8', maxBuffer: 1 << 28, stdio: ['ignore', 'pipe', 'pipe'],
  });

export const upstream = (root) => JSON.parse(readFileSync(join(root, 'patches', 'upstream.json'), 'utf8'));

// patchFiles lists the files of patches/, <number>-<area>-<topic>.patch, in the order they apply. The area of a patch of
// a dependency is the name that upstream.json gives the module.
export const patchFiles = (root) =>
  readdirSync(join(root, 'patches')).filter((file) => file.endsWith('.patch')).sort().map((file) => {
    const area = /^\d{4}-([a-z]+)-[a-z0-9-]+\.patch$/.exec(file)?.[1];
    if (!area) throw new Error(`patches/${file} is not named <number>-<area>-<topic>.patch`);
    return { file, area };
  });

// series lists the patches of PiG.
export const series = (root) => {
  const { modules = {} } = upstream(root);
  return patchFiles(root).filter(({ area }) => !Object.hasOwn(modules, area)).map(({ file }) => file);
};

// digest changes with the release, the order and the content of the patches.
export const digest = (root) => {
  const hash = createHash('sha256').update(readFileSync(join(root, 'patches', 'upstream.json')));
  for (const name of series(root)) hash.update(`\n${name}\n`).update(readFileSync(join(root, 'patches', name)));
  return hash.digest('hex');
};

// download fetches a release through the Go module proxy and returns its folder in the module cache.
export function download({ module, version, sum }) {
  const out = execFileSync('go', ['mod', 'download', '-json', `${module}@${version}`], {
    cwd: tmpdir(), encoding: 'utf8', env: { ...process.env, GOWORK: 'off', GOFLAGS: '-mod=mod' },
  });
  const got = JSON.parse(out);
  if (got.Sum !== sum) throw new Error(`${module}@${version} has checksum ${got.Sum}, patches/upstream.json says ${sum}`);
  return got.Dir;
}

// writable undoes the read-only modes of the module cache.
export function writable(dir) {
  chmodSync(dir, 0o755);
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) writable(path);
    else if (entry.isFile()) chmodSync(path, statSync(path).mode | 0o200);
  }
}

// edited reports commits or changes in dir that no export has saved: apply would lose them.
const edited = (dir) => {
  if (!existsSync(join(dir, stamp))) return false;
  const [, head] = readFileSync(join(dir, stamp), 'utf8').split(' '); // a conflict has no head
  return git(dir, 'rev-parse', 'HEAD').trim() !== head || git(dir, 'status', '--porcelain') !== '';
};

const mark = (root, dir) =>
  writeFileSync(join(dir, stamp), `${digest(root)} ${git(dir, 'rev-parse', 'HEAD').trim()}`);

export function apply(root, fetch = download) {
  const dir = join(root, '.pig', 'source');
  if (existsSync(join(dir, stamp)) && readFileSync(join(dir, stamp), 'utf8').startsWith(digest(root))) return dir;
  if (edited(dir)) throw new Error(`${dir} has changes that are not in patches/: export or delete them`);

  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
  cpSync(fetch(upstream(root)), dir, { recursive: true });
  writable(dir);
  // The release's workspace names modules that its module zip leaves out.
  for (const name of ['go.work', 'go.work.sum']) rmSync(join(dir, name), { force: true });

  git(dir, 'init', '--quiet', '--initial-branch=piglin');
  git(dir, 'add', '--all', '--force');
  git(dir, 'commit', '--quiet', '--message', 'upstream');
  git(dir, 'tag', base);
  const files = series(root).map((name) => join(root, 'patches', name));
  try {
    if (files.length) git(dir, 'am', '--quiet', '--keep-non-patch', '--committer-date-is-author-date', ...files);
  } catch (error) {
    writeFileSync(join(dir, stamp), 'conflict');
    throw new Error(`A patch does not apply. Resolve it in ${dir}, run git am --continue there, then export.\n${error.stderr}`);
  }
  mark(root, dir);
  return dir;
}

// exportPatches writes each commit after the release to patches/, numbered in order, under the name of its "Patch:" line.
export function exportPatches(root) {
  const dir = join(root, '.pig', 'source');
  if (existsSync(join(dir, '.git', 'rebase-apply'))) throw new Error(`finish git am in ${dir} first`);
  if (git(dir, 'status', '--porcelain')) throw new Error(`commit the changes in ${dir} first`);

  const patches = join(root, 'patches');
  const { modules = {} } = upstream(root);
  const old = series(root);
  const names = [];
  const scratch = mkdtempSync(join(tmpdir(), 'patches-'));
  try {
    const written = new Map(); // nothing changes in patches/ unless every commit has a name
    for (const commit of git(dir, 'rev-list', '--reverse', `${base}..HEAD`).split('\n').filter(Boolean)) {
      const message = git(dir, 'show', '--no-patch', '--format=%B', commit);
      const [, name, area] = /^Patch: (([a-z]+)-[a-z0-9-]+\.patch)$/m.exec(message) ?? [];
      if (!name || Object.hasOwn(modules, area)) {
        throw new Error(`commit ${commit} needs a last line "Patch: <area>-<topic>.patch"`);
      }
      if (written.has(name)) throw new Error(`two commits write ${name}`);
      written.set(name, git(dir, 'format-patch', '-1', '--zero-commit', '--no-signature', '--no-numbered',
        '--full-index', '--output-directory', join(scratch, commit), commit).trim());
    }
    for (const file of old) rmSync(join(patches, file));
    for (const [name, file] of written) {
      names.push(`${String(names.length + 1).padStart(4, '0')}-${name}`);
      cpSync(file, join(patches, names.at(-1)));
    }
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
  mark(root, dir);
  return names;
}

if (resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) {
  const root = join(dirname(fileURLToPath(import.meta.url)), '..');
  try {
    switch (process.argv[2]) {
      case 'apply':
        console.log(`PiG source in ${apply(root)}`);
        break;
      case 'export':
        console.log(exportPatches(root).map((name) => `patches/${name}`).join('\n'));
        break;
      default:
        throw new Error('usage: node scripts/pig-source.mjs apply|export');
    }
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
