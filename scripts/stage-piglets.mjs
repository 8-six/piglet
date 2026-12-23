// Stage the Piglets for a build, as Pigpen does: PiG refuses a local: Package that leaves its Piglet's folder, so each
// Piglet is copied to dist/staged/piglets/<name>/ with the shared components/ beside its piglet.yaml. The Go modules of
// patches/modules are copied to its third_party/ with their patches, and its frontend uses those copies.
//
// Usage: node scripts/stage-piglets.mjs [repository-root]
import { execFileSync } from 'node:child_process';
import { appendFileSync, cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { download, writable } from './pig-source.mjs';

const skipped = new Set(['.git', 'node_modules', 'dist']);
const copy = (from, to) => cpSync(from, to, { recursive: true, filter: (path) => !skipped.has(basename(path)) });

// rewrite replaces every occurrence of from in the file at path, which may be absent.
const rewrite = (path, from, to) => {
  if (existsSync(path)) writeFileSync(path, readFileSync(path, 'utf8').replaceAll(from, to));
};

// patchModules puts each module of patches/modules, patched, under destination and points the frontend's go.mod at it.
function patchModules(root, destination, fetch) {
  const patches = join(root, 'patches', 'modules');
  if (!existsSync(patches)) return;
  for (const name of readdirSync(patches)) {
    const release = JSON.parse(readFileSync(join(patches, name, 'upstream.json'), 'utf8'));
    const copied = join(destination, 'third_party', name);
    cpSync(fetch(release), copied, { recursive: true });
    writable(copied);
    for (const file of readdirSync(join(patches, name)).filter((entry) => entry.endsWith('.patch')).sort()) {
      // Outside a repository, git apply takes the paths as they are instead of skipping the ignored dist/.
      execFileSync('git', ['apply', join(patches, name, file)], {
        cwd: copied, env: { ...process.env, GIT_CEILING_DIRECTORIES: dirname(copied) },
      });
    }
    appendFileSync(join(destination, 'frontend', 'go.mod'), `\nreplace ${release.module} => ../third_party/${name}\n`);
  }
}

export function stage(root, fetch = download) {
  const output = join(root, 'dist', 'staged');
  const piglets = readdirSync(join(root, 'piglets'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && existsSync(join(root, 'piglets', entry.name, 'piglet.yaml')));
  rmSync(output, { recursive: true, force: true });
  for (const { name } of piglets) {
    const destination = join(output, 'piglets', name);
    mkdirSync(destination, { recursive: true });
    copy(join(root, 'piglets', name), destination);
    copy(join(root, 'components'), join(destination, 'components'));
    copy(join(root, 'LICENSE'), join(destination, 'LICENSE'));
    rewrite(join(destination, 'piglet.yaml'), 'local:../../components/', 'local:./components/');
    // The frontend's replace directives climb to the shared components, one level closer once staged.
    rewrite(join(destination, 'frontend', 'go.mod'), '=> ../../../components/', '=> ../components/');
    patchModules(root, destination, fetch);
  }
  return piglets.map((entry) => entry.name);
}

if (resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) {
  const root = resolve(process.argv[2] ?? join(dirname(fileURLToPath(import.meta.url)), '..'));
  console.log(`Staged ${stage(root).join(', ')} under ${join(root, 'dist', 'staged')}`);
}
