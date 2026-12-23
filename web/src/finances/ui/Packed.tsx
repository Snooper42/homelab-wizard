// Cards packed (the Dashboard's, and those over a page): each goes under the one above it in its column, so a short card beside a tall one leaves
// no hole. Which column is the one that leaves the board shortest, the cards kept in their order down each; it is picked
// once for the cards there are, and again only when keeping it would leave a big hole, so nothing hops about.
import type { ComponentChildren } from 'preact';
import { useLayoutEffect, useRef } from 'preact/hooks';

export interface Box { span: number; h: number }
export interface Spot { col: number; top: number }

/** Where each box goes, in columns cols picked; and how tall they come to. */
export function stack(boxes: Box[], cols: number, gap: number, at: number[]): { spots: Spot[]; ends: number[]; tall: number } {
  const ends = Array<number>(cols).fill(0);
  const spots = boxes.map((b, i) => {
    const over = ends.slice(at[i], at[i] + b.span);
    const top = Math.max(...over);
    for (let c = at[i]; c < at[i] + b.span; c++) ends[c] = top + b.h + gap;
    return { col: at[i], top };
  });
  return { spots, ends, tall: Math.max(0, ...ends) };
}

/** A hole this tall is worth moving a card for. */
const worth = 140;

/** How good a placing is, lower better: the board's height, then the first cards first. */
function cost(boxes: Box[], cols: number, gap: number, at: number[]): number {
  const { spots, tall } = stack(boxes, cols, gap, at);
  let late = 0;
  spots.forEach((s, i) => { for (let j = i + 1; j < spots.length; j++) if (spots[j].top < s.top - 1 || (Math.abs(spots[j].top - s.top) <= 1 && spots[j].col < s.col)) late++; });
  // Beside a wide first card (the Dashboard's lead) goes the second: they are the page's two that matter most.
  const apart = boxes.length > 1 && boxes[0].span > 1 && boxes[0].span + boxes[1].span <= cols && spots[1].top > spots[0].top;
  return tall + late * 6 + (apart ? 1e5 : 0);
}

/** The columns that leave the least empty: every way tried while there are few, else each into the shortest. */
export function place(boxes: Box[], cols: number, gap: number): number[] {
  if (boxes.length > 10) {
    const at: number[] = [], ends = Array<number>(cols).fill(0);
    for (const b of boxes) {
      let best = 0, low = Infinity;
      for (let c = 0; c + b.span <= cols; c++) { const t = Math.max(...ends.slice(c, c + b.span)); if (t < low) { low = t; best = c; } }
      for (let c = best; c < best + b.span; c++) ends[c] = low + b.h + gap;
      at.push(best);
    }
    return at;
  }
  let best: number[] = boxes.map(() => 0), low = Infinity;
  const at: number[] = [];
  const next = () => {
    const i = at.length;
    if (i === boxes.length) { const c = cost(boxes, cols, gap, at); if (c < low) { low = c; best = [...at]; } return; }
    for (let c = 0; c + boxes[i].span <= cols; c++) { at.push(c); next(); at.pop(); }
  };
  next();
  return best;
}

/** A gap this short under a column's last card is taken by the card itself, so the bottoms line up. */
const slack = 150;

export function PackedBoard({ kind, children }: { kind?: string; children: ComponentChildren }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const board = ref.current!;
    let last = '';
    const kept: Record<string, number[]> = {};
    /** The cards made taller to line up, and how tall each is by itself. */
    const grown = new Map<HTMLElement, number>();
    const wipe = (e: HTMLElement) => { e.style.gridColumn = ''; e.style.gridRow = ''; e.style.minHeight = ''; };
    const pack = () => {
      const all = [...board.children] as HTMLElement[];
      const cards = all.filter((e) => e.offsetHeight);
      if (!board.offsetWidth) return;
      const sign = () => board.offsetWidth + ':' + cards.map((e) => `${e.className}@${e.offsetWidth}x${e.offsetHeight}`).join('|');
      if (sign() === last) return;
      // Its height held while it is measured again: the page isn't shortened under you.
      board.style.minHeight = `${board.offsetHeight}px`;
      board.classList.remove('packed');
      all.forEach(wipe);
      grown.clear();
      const style = getComputedStyle(board), cols = style.gridTemplateColumns.split(' ').length, gap = parseFloat(style.columnGap) || 0;
      if (cols < 2) { board.style.minHeight = ''; last = sign(); return; }
      // Each card's width as the style sheet has it, a run of cards between two whole-row ones packed by itself.
      const spanOf = (e: HTMLElement) => { const s = getComputedStyle(e); return s.gridColumnEnd === '-1' ? cols : Math.min(cols, Number(/span (\d+)/.exec(s.gridColumnStart + ' ' + s.gridColumnEnd)?.[1] || 1)); };
      const runs: { e: HTMLElement; span: number }[][] = [[]];
      for (const e of cards) {
        const span = spanOf(e);
        if (span === cols) runs.push([{ e, span }], []); else runs[runs.length - 1].push({ e, span });
      }
      board.classList.add('packed');
      let from = 0;
      for (const run of runs) {
        if (!run.length) continue;
        // Too few to fill a row: the last takes what is left of it.
        const wide = run.reduce((t, x) => t + x.span, 0);
        if (wide < cols) run[run.length - 1].span += cols - wide;
        const measure = (): Box[] => {
          for (const x of run) x.e.style.gridColumn = `span ${x.span}`;
          return run.map((x) => ({ span: x.span, h: Math.ceil(x.e.getBoundingClientRect().height / (x.e.getBoundingClientRect().width / x.e.offsetWidth || 1)) }));
        };
        // As they are; and, while that leaves a hole at the end, with the last ones a whole row each.
        const usual = run.map((x) => x.span);
        const key = cols + run.map((x) => x.e.className + x.span).join('|');
        const hole = (b: Box[], a: number[]) => { const { ends, tall } = stack(b, cols, gap, a); return Math.max(...ends.map((e) => tall - e)); };
        let boxes = measure(), at = place(boxes, cols, gap), spans = usual;
        if (kept[key] && stack(boxes, cols, gap, kept[key]).tall - stack(boxes, cols, gap, at).tall < worth) at = kept[key];
        kept[key] = at;
        for (let n = 1, low = hole(boxes, at); low > slack && n <= Math.min(2, run.length); n++) {
          run.forEach((x, k) => { x.span = k >= run.length - n ? cols : usual[k]; });
          if (run.length - n === 1) run[0].span = cols;
          const b = measure(), a = place(b, cols, gap), left = hole(b, a);
          if (left < low) { low = left; boxes = b; at = a; spans = run.map((x) => x.span); }
        }
        run.forEach((x, k) => { x.span = spans[k]; });
        const { spots, tall } = stack(boxes, cols, gap, at);
        run.forEach((x, i) => {
          const s = spots[i], end = s.top + boxes[i].h + gap;
          // What is under it: the next card down in any of its columns, or the end.
          const under = Math.min(tall, ...spots.filter((q, j) => q.top >= end && q.col < s.col + x.span && s.col < q.col + run[j].span).map((q) => q.top));
          const h = under - end <= slack ? under - s.top - gap : boxes[i].h;
          x.e.style.gridColumn = `${s.col + 1} / span ${x.span}`;
          x.e.style.gridRow = `${from + s.top + 1} / span ${h + gap}`;
          if (h > boxes[i].h) { grown.set(x.e, x.e.offsetHeight); x.e.style.minHeight = `${h}px`; }
        });
        from += tall;
      }
      board.style.minHeight = '';
      last = sign();
    };
    pack();
    const sizes = new ResizeObserver(pack);
    const watch = () => { sizes.disconnect(); sizes.observe(board); for (const e of board.children) sizes.observe(e); };
    watch();
    const cards = new MutationObserver(() => { last = ''; watch(); pack(); });
    cards.observe(board, { childList: true });
    // One made taller holds that height as what is in it goes: looked at again when its contents change.
    let soon = 0;
    const inside = new MutationObserver(() => {
      if (soon || !grown.size) return;
      soon = requestAnimationFrame(() => {
        soon = 0;
        for (const [e, h] of grown) {
          const min = e.style.minHeight;
          e.style.minHeight = '';
          const now = e.offsetHeight;
          e.style.minHeight = min;
          if (Math.abs(now - h) > 1) { last = ''; pack(); return; }
        }
      });
    });
    inside.observe(board, { childList: true, subtree: true, characterData: true });
    return () => { sizes.disconnect(); cards.disconnect(); inside.disconnect(); cancelAnimationFrame(soon); };
  }, []);
  return <div ref={ref} class={'fx-board' + (kind ? ' ' + kind : '')}>{children}</div>;
}
