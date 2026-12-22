// Stage the Piglets for a build, as Pigpen does: PiG refuses a local: Package that leaves its Piglet's folder, so each
// Piglet is copied to dist/staged/piglets/<name>/ with the shared components/ beside its piglet.yaml.
//
// Usage: node scripts/stage-piglets.mjs [repository-root]
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const skipped = new Set(['.git', 'node_modules', 'dist']);
const copy = (from, to) => cpSync(from, to, { recursive: true, filter: (path) => !skipped.has(basename(path)) });

// rewrite replaces every occurrence of from in the file at path, which may be absent.
const rewrite = (path, from, to) => {
  if (existsSync(path)) writeFileSync(path, readFileSync(path, 'utf8').replaceAll(from, to));
};

export function stage(root) {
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
  }
  return piglets.map((entry) => entry.name);
}

if (resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) {
  const root = resolve(process.argv[2] ?? join(dirname(fileURLToPath(import.meta.url)), '..'));
  console.log(`Staged ${stage(root).join(', ')} under ${join(root, 'dist', 'staged')}`);
}
