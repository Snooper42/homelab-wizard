// Cards packed (web/src/finances/ui/Packed.tsx): each under the one above it, no hole left between them, none over another. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: "export { place, stack } from './web/src/finances/ui/Packed'; export { flow, nearest, spanOf, widthFor, choices } from './web/src/finances/ui/flow';", resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', platform: 'node', jsx: 'automatic', jsxImportSource: 'preact' });
const { place, stack, flow, nearest, spanOf, widthFor, choices } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const ok = (what, yes) => { if (!yes) { console.error('packed: ' + what); failed++; } };
const gap = 16, box = (h, span = 1) => ({ h, span });

// Each card as tall at any width, the harder case: a wider one is shorter on the page.
const put = (cards, cols) => {
  const puts = place(cards.map((c) => Array(cols + 1).fill(c.h)), cards.map((c) => c.span), cols, gap);
  const boxes = puts.map((p) => box(cards[p.i].h, p.span));
  return { puts, boxes, ...stack(boxes, cols, gap, puts.map((p) => p.col)) };
};
/** The tallest hole in the board, under a card or at the end. */
const hole = ({ boxes, spots, tall }, cols) => {
  let most = 0;
  for (let c = 0; c < cols; c++) {
    let y = 0;
    for (const [i, s] of [...spots.entries()].filter(([i, s]) => s.col <= c && c < s.col + boxes[i].span).sort((a, b) => a[1].top - b[1].top)) { most = Math.max(most, s.top - y); y = s.top + boxes[i].h + gap; }
    most = Math.max(most, tall - y);
  }
  return most;
};

// Tall beside short, as a household's Dashboard was: rows left about a third of it empty.
const board = [box(1000), box(420), box(420), box(290), box(780), box(165)];
const { tall } = put(board, 2);
ok(`two columns come to ${tall}, not near the shortest`, tall <= (board.reduce((t, b) => t + b.h + gap, 0) / 2) + 200);
ok('two of a height swapped', JSON.stringify(put([box(300), box(300)], 2).puts.map((p) => [p.i, p.col])) === '[[0,0],[1,1]]');
ok('the second card is not beside a wide first one', JSON.stringify(put([box(500, 2), box(530), box(340), box(280), box(950)], 3).puts.slice(0, 2).map((p) => [p.i, p.col, p.span])) === '[[0,0,2],[1,2,1]]');
ok('nothing to place', put([], 3).puts.length === 0);

// Any cards, any columns: each once, the first at the top left, none over another, none past the edge or narrower than it was.
let seed = 7, holes = 0, boards = 0;
const rand = (n) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n; };
for (let i = 0; i < 300; i++) {
  const cols = 2 + rand(2), cards = Array.from({ length: 1 + rand(13) }, () => box(80 + rand(900), rand(5) ? 1 : 1 + rand(cols)));
  const got = put(cards, cols), { puts, boxes, spots } = got;
  ok(`cards ${JSON.stringify(cards)}: one missing or twice`, new Set(puts.map((p) => p.i)).size === cards.length && puts.length === cards.length);
  ok(`cards ${JSON.stringify(cards)}: the first is not first`, puts[0].i === 0 && puts[0].col === 0);
  ok(`cards ${JSON.stringify(cards)}: one narrower than its own width`, puts.every((p) => p.span >= cards[p.i].span));
  const over = spots.some((a, x) => a.col + boxes[x].span > cols || spots.some((b, y) => y > x && a.col < b.col + boxes[y].span && b.col < a.col + boxes[x].span && a.top < b.top + boxes[y].h + gap && b.top < a.top + boxes[x].h + gap));
  ok(`cards ${JSON.stringify(cards)} in ${cols} overlap`, !over);
}
// As many cards as the Dashboard has, a few of them wide (a relative's Mac, Dec 25: Investments alone in the middle of an
// empty row): a gap no taller than a card grows by.
for (let i = 0; i < 200; i++) {
  const cards = Array.from({ length: 8 + rand(4) }, (_, n) => box(200 + rand(500), n === 0 || n === 6 ? 2 : 1));
  boards++;
  if (hole(put(cards, 3), 3) > 150) holes++;
}
ok(`${holes} of ${boards} Dashboards have a hole`, holes <= boards * 0.02);

// Arranged by hand (ui/flow.ts): in their order, none over another, and one held goes where it is held.
for (let i = 0; i < 300; i++) {
  const cards = Array.from({ length: 1 + rand(14) }, () => box(80 + rand(900), [2, 3, 4, 6][rand(4)])), { spots } = flow(cards, gap);
  ok(`arranged ${JSON.stringify(cards)} overlap`, !spots.some((a, x) => a.col + cards[x].span > 6 || spots.some((b, y) => y !== x && a.col < b.col + cards[y].span && b.col < a.col + cards[x].span && a.top < b.top + cards[y].h && b.top < a.top + cards[x].h)));
  // Held right over another place it can have, it takes that place.
  const held = cards.pop(), to = rand(cards.length + 1), want = flow([...cards.slice(0, to), held, ...cards.slice(to)], gap).spots[to];
  const got = nearest(cards, held, cards.length, want, gap, 180), there = flow([...cards.slice(0, got), held, ...cards.slice(got)], gap).spots[got];
  ok(`held over ${JSON.stringify(want)} it went to ${JSON.stringify(there)}`, Math.hypot((there.col - want.col) * 180, there.top - want.top) <= 24);
}
ok('a small move of the pointer moved a card', nearest([box(300, 3), box(300, 3)], box(300, 3), 0, { col: 0.3, top: 20 }, gap, 180) === 0);
ok('a third is not half of a middling board', spanOf('third', 800) === 3 && spanOf('two', 800) === 6 && spanOf('half', 600) === 6);
ok('widths picked by hand', widthFor(0.6, 1200) === 'two' && widthFor(0.36, 1200) === 'third' && widthFor(0.4, 800) === 'half' && widthFor(0.9, 800) === 'full' && choices(500).length === 1);
if (failed) process.exit(1);
console.log('packed: ok');
