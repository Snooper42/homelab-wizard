// Where arranged cards go: in their order, each as high as it fits and then as far left, so nothing leaves a hole a card
// after it could fill. A card held over the board goes to the place in the order that puts it nearest where it is held.
import { cost, stack, type Box, type Spot } from './Packed';

/** Six columns: a third is two of them, a half three. */
export const columns = 6;

/** Each box's place, taken in order. */
export function flow(boxes: Box[], gap: number, cols = columns): { spots: Spot[]; ends: number[]; tall: number } {
  const ends = Array<number>(cols).fill(0);
  const at = boxes.map((b) => {
    let best = 0, low = Infinity;
    for (let c = 0; c + b.span <= cols; c++) { const t = Math.max(...ends.slice(c, c + b.span)); if (t < low - 1) { low = t; best = c; } }
    for (let c = best; c < best + b.span; c++) ends[c] = low + b.h + gap;
    return best;
  });
  return stack(boxes, cols, gap, at);
}

/** The same cards with fewer holes between them: moved in the order, or made wider or narrower, only where that fills one.
 *  tall[i][span] is how tall card i is at each width it may have; spans, how wide each is now. */
export function fill(tall: number[][], spans: number[], gap: number): { i: number; span: number }[] {
  const judge = (list: { i: number; span: number }[]) => {
    const { spots } = flow(list.map((x) => ({ span: x.span, h: tall[x.i][x.span] })), gap);
    return cost(tall, spans, columns, gap, list.map((x, n) => ({ ...x, col: spots[n].col })));
  };
  let now = spans.map((span, i) => ({ i, span })), low = judge(now);
  for (let round = 0; round < 12; round++) {
    let best = now;
    now.forEach((x, at) => {
      const rest = now.filter((_, n) => n !== at);
      for (const span of Object.keys(tall[x.i]).map(Number)) for (let to = 0; to <= rest.length; to++) {
        const next = [...rest.slice(0, to), { i: x.i, span }, ...rest.slice(to)], c = judge(next);
        if (c < low - 1) { low = c; best = next; }
      }
    });
    if (best === now) break;
    now = best;
  }
  return now;
}

/** Which place in the order puts the held box nearest to want; now keeps its place unless another is clearly nearer. */
export function nearest(others: Box[], held: Box, now: number, want: { col: number; top: number }, gap: number, colWidth: number): number {
  const far = (i: number) => {
    const s = flow([...others.slice(0, i), held, ...others.slice(i)], gap).spots[i];
    return Math.hypot((s.col - want.col) * colWidth, s.top - want.top);
  };
  let best = now, low = far(now) - 24;
  for (let i = 0; i <= others.length; i++) { const d = far(i); if (d < low) { low = d; best = i; } }
  return best;
}

export type Width = 'third' | 'half' | 'two' | 'full';
export const widths: Width[] = ['third', 'half', 'two', 'full'];

/** The columns a width takes: a middling board has room for two cards across, a narrow one for one. */
export function spanOf(w: Width, board: number): number {
  if (board <= 620) return columns;
  if (board <= 860) return w === 'third' || w === 'half' ? 3 : columns;
  return { third: 2, half: 3, two: 4, full: columns }[w];
}

/** The widths that differ on a board this wide. */
export function choices(board: number): Width[] {
  return board <= 620 ? ['full'] : board <= 860 ? ['half', 'full'] : widths;
}

/** The width nearest to a share of the board. */
export function widthFor(share: number, board: number): Width {
  return choices(board).reduce((a, b) => (Math.abs(spanOf(b, board) / columns - share) < Math.abs(spanOf(a, board) / columns - share) ? b : a));
}
