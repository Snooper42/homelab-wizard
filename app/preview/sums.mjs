// The calculator's sums, and those typed into an amount field: worked out as a pocket calculator does, and never a guess
// for one that isn't finished. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { workOut, isSum } from './web/src/parts/sum';`, resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', logLevel: 'silent' });
const { workOut, isSum } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (!Object.is(got, want)) { console.error(`sums: ${what}: ${got}, not ${want}`); failed++; } };
for (const [sum, want] of [['12.50+30', 42.5], ['0.1+0.2', 0.3], ['2+3×4', 14], ['10−4−3', 3], ['100÷8÷2', 6.25], ['6×−2', -12], ['−5+2', -3], ['200+10%', 220], ['200−10%', 180],
  ['200×10%', 20], ['50%', 0.5], ['50%×8', 4], ['1,200 + 34.50', 1234.5], ['$1,200.50 / 2', 600.25], ['.5+.25', 0.75], ['1.234×1000', 1234], ['7', 7]]) same(sum, workOut(sum), want);
for (const bad of ['', '+', '5+', '5÷0', '5÷(2)', 'alert(1)', '5++', '2 apples', '%', '5÷0+1']) same(`"${bad}"`, workOut(bad), NaN);
for (const sum of ['12.50+30', '100-20', '5 x 3', '40/2', '200+10%', '−5+2']) same(`${sum} is a sum`, isSum(sum), true);
for (const one of ['12.50', '-12.30', '12.30-', '1,234.56', '$20', '']) same(`${one} is one number`, isSum(one), false);
if (failed) process.exit(1);
console.log('sums: ok');
