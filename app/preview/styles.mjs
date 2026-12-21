// The stylesheet's parts (web/src/styles) join into the page's style.css as
// they are, in order, and a part that would break the ones after it stops
// the build. No browser.
import assert from 'node:assert/strict';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { areas, joinStyles, stylesDir } from '../../web/styles.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const built = readFileSync(join(root, 'web', 'dist', 'style.css'));
const files = readdirSync(stylesDir).filter((f) => f.endsWith('.css')).sort();
assert.ok(built.equals(Buffer.concat(files.map((f) => readFileSync(join(stylesDir, f))))), 'web/dist/style.css is not its parts joined byte for byte');
for (const a of areas) assert.ok(files.some((f) => f.endsWith(`-${a}.css`)), `no part for ${a}`);

/** What joining these parts gives, or the reason it refuses. */
const join1 = (parts) => {
  const dir = mkdtempSync(join(tmpdir(), 'styles-'));
  try {
    for (const [name, text] of Object.entries(parts)) writeFileSync(join(dir, name), text);
    return joinStyles(dir);
  } catch (e) { return e.message; } finally { rmSync(dir, { recursive: true }); }
};
assert.equal(join1({ '02-home.css': 'b{}\n', '01-shared.css': 'a{}\n', '10-library.css': 'c{}\n' }), 'a{}\nb{}\nc{}\n');
assert.equal(join1({ '01-shared.css': 'a::after { content:"}"; } /* { */\n' }), 'a::after { content:"}"; } /* { */\n');
for (const [parts, why] of [
  [{ '01-shared.css': 'a { color:red;\n' }, /never closed/],
  [{ '01-shared.css': 'a {} }\n' }, /closes nothing/],
  [{ '01-shared.css': 'a {} /* the rest\n' }, /comment is never closed/],
  [{ '01-shared.css': 'a {}' }, /new line/],
  [{ '01-shared.css': 'a {}\n', '01-home.css': 'b {}\n' }, /number 01/],
  [{ '01-games.css': 'a {}\n' }, /NN-area/],
  [{ 'home.css': 'a {}\n' }, /NN-area/],
]) assert.match(join1(parts), why, JSON.stringify(parts));
console.log(`styles ok: ${files.length} parts join into style.css byte for byte`);
