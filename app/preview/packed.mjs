// Cards packed (web/src/finances/ui/Packed.tsx): each under the one above it, the board as short as it can be, none over another,
// each column in the cards' own order. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: "export { place, stack } from './web/src/finances/ui/Packed';", resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', platform: 'node', jsx: 'automatic', jsxImportSource: 'preact' });
const { place, stack } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const ok = (what, yes) => { if (!yes) { console.error('packed: ' + what); failed++; } };
const gap = 16, box = (h, span = 1) => ({ h, span });

// Tall beside short, as a household's Dashboard was: rows left about a third of it empty.
const board = [box(1000), box(420), box(420), box(290), box(780), box(165)];
const at = place(board, 2, gap), { tall } = stack(board, 2, gap, at);
ok(`two columns come to ${tall}, not the shortest`, tall <= (board.reduce((t, b) => t + b.h + gap, 0) / 2) + 60);
ok('the first card is not at the top left', at[0] === 0);
ok('two of a height swapped', JSON.stringify(place([box(300), box(300)], 2, gap)) === '[0,1]');
ok('the second card is not beside a wide first one', JSON.stringify(place([box(500, 2), box(530), box(340), box(280), box(950)], 3, gap).slice(0, 2)) === '[0,2]');
ok('nothing to place', place([], 3, gap).length === 0);

// Any cards, any columns: none over another, none past the edge, in their order down each column; past ten too.
let seed = 7;
const rand = (n) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n; };
for (let i = 0; i < 300; i++) {
  const cols = 2 + rand(2), cards = Array.from({ length: 1 + rand(13) }, () => box(80 + rand(900), rand(5) ? 1 : 1 + rand(cols)));
  const where = place(cards, cols, gap), { spots } = stack(cards, cols, gap, where);
  const over = spots.some((a, x) => a.col + cards[x].span > cols || spots.some((b, y) => y > x && a.col < b.col + cards[y].span && b.col < a.col + cards[x].span && b.top < a.top + cards[x].h + gap));
  ok(`cards ${JSON.stringify(cards)} in ${cols} overlap or leave their order`, !over);
}
if (failed) process.exit(1);
console.log('packed: ok');
