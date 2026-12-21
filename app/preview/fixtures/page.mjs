// The page, built before anything here needs it: it isn't committed, and the CLI the fixtures ask holds it, so it
// doesn't compile without it. Imported first by base.mjs, which every fixture reads.
import { execFileSync } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
execFileSync(process.execPath, [join(root, 'web', 'build.mjs')], { stdio: 'inherit' });
