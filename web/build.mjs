// Builds the frontend: web/src (TypeScript and Preact TSX) into
// web/dist/app.js, and web/src/styles into web/dist/style.css. Neither is
// committed: make, CI, the releases and ./homelab run this first (npm run
// build), and the Go builds fail without them (web/web.go). With --check it
// only says whether both are there and current.
import { build } from 'esbuild';
import { readFileSync, renameSync, utimesSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { joinStyles } from './styles.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const check = process.argv.includes('--check');
const result = await build({
  entryPoints: [join(here, 'src', 'app.ts')],
  bundle: true,
  format: 'iife',
  target: ['es2022', 'safari15'], // the WebKit of macOS 12, the oldest the app runs on
  charset: 'utf8',
  jsx: 'automatic', // TSX components, with Preact's runtime
  jsxImportSource: 'preact',
  outfile: join(here, 'dist', 'app.js'),
  write: false,
  logLevel: 'warning',
});
// app.js last: its time says when both were built (homelab, the Makefile).
for (const [name, text] of [['style.css', joinStyles()], ['app.js', result.outputFiles[0].text]]) {
  const out = join(here, 'dist', name);
  let old;
  try { old = readFileSync(out, 'utf8'); } catch { /* not built yet */ }
  if (check) {
    if (old === text) continue;
    console.error(`web/dist/${name} is ${old === undefined ? 'not built' : 'out of date with web/src'}: npm run build`);
    process.exit(1);
  }
  if (old === text) { utimesSync(out, new Date(), new Date()); continue; }
  // Whole or not at all: the smokes read it while another run builds.
  writeFileSync(`${out}.${process.pid}`, text);
  renameSync(`${out}.${process.pid}`, out);
}
if (check) console.log('web/dist is built from web/src');
