// Cards packed (the Dashboard's, and those over a page): each goes under the one above it in its column, so a short card beside a tall one leaves
// no hole. Which goes where is what leaves the least empty, the cards kept near their order; it is picked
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

/** One card's place: which card, in which column, how wide. */
export interface Put { i: number; col: number; span: number }

/** A gap this short under a card is taken by the card itself, so the bottoms line up. */
const slack = 150;
/** Much better than what is there, to move a card for: a hole this tall, a column wide. */
const worth = 140;

/** What a gap costs: one a card grows into little, a real hole all of it. */
const gapCost = (h: number) => (h <= 1 ? 0 : h <= slack ? h / 6 : h * 3);

/** What a card costs wider than its own width: the room it takes and has nothing for. */
const widened = (tall: number[], usual: number, span: number) => (span === usual ? 0 : 60 + Math.max(0, span * tall[span] - usual * tall[usual]) / 2);

/** How good a placing is, lower better: the empty space, then the cards in their order and at their own width. */
export function cost(tall: number[][], usual: number[], cols: number, gap: number, puts: Put[]): number {
  const ends = Array<number>(cols).fill(0);
  let c = 0;
  puts.forEach((p, n) => {
    const over = ends.slice(p.col, p.col + p.span), top = Math.max(...over);
    for (const e of over) c += gapCost(top - e);
    c += Math.abs(p.i - n) * 25 + widened(tall[p.i], usual[p.i], p.span);
    for (let k = p.col; k < p.col + p.span; k++) ends[k] = top + tall[p.i][p.span] + gap;
  });
  const end = Math.max(...ends);
  return ends.reduce((t, e) => t + gapCost(end - e), c) + end / 4;
}

/** The cards placed to leave the least empty: next comes one of the first six left, anywhere it fits, wider if that
 *  fills a row. tall[i][span] is how tall card i is at that width. The best few ways are carried along, not every one. */
export function place(tall: number[][], usual: number[], cols: number, gap: number): Put[] {
  interface Way { puts: Put[]; ends: number[]; left: number[]; c: number }
  // Beside a wide first card (the Dashboard's lead) goes the second: they are the page's two that matter most.
  const pair = usual.length > 1 && usual[0] > 1 && usual[0] + usual[1] <= cols;
  let ways: Way[] = [{ puts: [], ends: Array<number>(cols).fill(0), left: usual.map((_, i) => i), c: 0 }];
  for (let n = 0; n < usual.length; n++) {
    const next: Way[] = [];
    for (const w of ways) {
      const held = n === 0 || (pair && n === 1);
      for (const i of w.left.slice(0, held ? 1 : 6)) {
        for (let span = usual[i]; span <= (held && pair ? usual[i] : cols); span++) {
          for (let col = 0; col + span <= cols; col++) {
            if (n === 0 && col > 0) break;
            const over = w.ends.slice(col, col + span), top = Math.max(...over);
            if (pair && n === 1 && top > 0) continue;
            const ends = [...w.ends];
            for (let k = col; k < col + span; k++) ends[k] = top + tall[i][span] + gap;
            const c = w.c + over.reduce((t, e) => t + gapCost(top - e), 0) + Math.abs(i - n) * 25 + widened(tall[i], usual[i], span);
            next.push({ puts: [...w.puts, { i, col, span }], ends, left: w.left.filter((x) => x !== i), c });
          }
        }
      }
    }
    // Judged with what is still to come: ragged columns are fine while the cards left can level them.
    const rank = new Map(next.map((w) => {
      const end = Math.max(...w.ends), short = w.ends.reduce((t, e) => t + end - e, 0);
      const room = w.left.reduce((t, i) => t + (tall[i][usual[i]] + gap) * usual[i], 0);
      return [w, w.c + end / 4 + short * 0.3 + Math.max(0, short - room) * 3];
    }));
    ways = next.sort((a, b) => rank.get(a)! - rank.get(b)!).slice(0, 80);
  }
  // The best few of them, and the tallest first each where the board is shortest; in each, one card at a time moved to
  // wherever it helps most, until none does.
  const judge = (p: Put[]) => cost(tall, usual, cols, gap, p);
  const fixed = pair ? 2 : 1;
  const starts = ways.map((w) => w.puts).sort((a, b) => judge(a) - judge(b)).slice(0, 4);
  if (starts.length && usual.length > fixed) {
    const puts = starts[0].slice(0, fixed), ends = Array<number>(cols).fill(0);
    const put = (p: Put) => { const top = Math.max(...ends.slice(p.col, p.col + p.span)); for (let k = p.col; k < p.col + p.span; k++) ends[k] = top + tall[p.i][p.span] + gap; };
    puts.forEach(put);
    for (const i of usual.map((_, i) => i).slice(fixed).sort((a, b) => tall[b][usual[b]] - tall[a][usual[a]])) {
      let best = 0, low = Infinity;
      for (let c = 0; c + usual[i] <= cols; c++) { const t = Math.max(...ends.slice(c, c + usual[i])); if (t < low) { low = t; best = c; } }
      puts.push({ i, col: best, span: usual[i] });
      put(puts[puts.length - 1]);
    }
    starts.push(puts);
  }
  const settle = (from: Put[]): Put[] => {
    let puts = from;
    for (let round = 0; round < 12; round++) {
      let best = puts, low = judge(puts) - 1;
      for (let at = fixed; at < puts.length; at++) {
        const { i } = puts[at], rest = puts.filter((_, n) => n !== at);
        for (let to = fixed; to <= rest.length; to++) {
          for (let span = usual[i]; span <= cols; span++) {
            for (let col = 0; col + span <= cols; col++) {
              const now = [...rest.slice(0, to), { i, col, span }, ...rest.slice(to)], c = judge(now);
              if (c < low) { low = c; best = now; }
            }
          }
        }
      }
      if (best === puts) break;
      puts = best;
    }
    return puts;
  };
  return starts.map(settle).sort((a, b) => judge(a) - judge(b))[0] || [];
}

export function PackedBoard({ kind, children }: { kind?: string; children: ComponentChildren }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const board = ref.current!;
    let last = '';
    const kept: Record<string, Put[]> = {};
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
        // How tall each is at its own width, and at each wider one.
        const usual = run.map((x) => x.span);
        const talls: number[][] = run.map(() => []);
        for (let more = 0; more < cols; more++) {
          run.forEach((x, i) => { x.e.style.gridColumn = `span ${Math.min(cols, usual[i] + more)}`; });
          run.forEach((x, i) => {
            const span = Math.min(cols, usual[i] + more);
            talls[i][span] ??= Math.ceil(x.e.getBoundingClientRect().height / (x.e.getBoundingClientRect().width / x.e.offsetWidth || 1));
          });
        }
        const key = cols + run.map((x) => x.e.className + x.span).join('|');
        let puts = place(talls, usual, cols, gap);
        if (kept[key] && cost(talls, usual, cols, gap, kept[key]) - cost(talls, usual, cols, gap, puts) < worth) puts = kept[key];
        kept[key] = puts;
        const boxes: Box[] = puts.map((p) => ({ span: p.span, h: talls[p.i][p.span] }));
        const { spots, tall } = stack(boxes, cols, gap, puts.map((p) => p.col));
        puts.forEach((p, i) => {
          const e = run[p.i].e, s = spots[i], end = s.top + boxes[i].h + gap;
          // What is under it: the next card down in any of its columns, or the end.
          const under = Math.min(tall, ...spots.filter((q, j) => q.top >= end && q.col < s.col + p.span && s.col < q.col + boxes[j].span).map((q) => q.top));
          const h = under - end <= slack ? under - s.top - gap : boxes[i].h;
          e.style.gridColumn = `${s.col + 1} / span ${p.span}`;
          e.style.gridRow = `${from + s.top + 1} / span ${h + gap}`;
          if (h > boxes[i].h) { grown.set(e, e.offsetHeight); e.style.minHeight = `${h}px`; }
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
