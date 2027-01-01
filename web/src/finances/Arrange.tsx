import { type ComponentChildren, Fragment, type VNode, toChildArray } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { MenuButton } from '../parts/MenuButton';
import { PackedBoard, type Box } from './ui/Packed';
import { choices, columns, fill, flow, nearest, spanOf, widthFor, widths, type Width } from './ui/flow';

export type { Width } from './ui/flow';

/** What a device keeps: the cards' order (by id), the hidden ones, and each card's width when picked. */
export interface Layout { order: string[]; hidden: string[]; widths: Record<string, Width> }

/** One card on the board: its id, its name (for the buttons' words), its usual width, and what it draws (none: not now). */
export interface Slot { id: string; title: string; width: Width; node: ComponentChildren }

/** A page's card named for arranging, where the card can't say so itself (one of its own component's). */
export function Place({ children }: { id: string; title: string; width?: Width; children: ComponentChildren }) { return <>{children}</>; }

/** A page's cards as slots: each Place by its id, each card by its kind and title. */
export function slotsOf(children: ComponentChildren): Slot[] {
  return toChildArray(children).flatMap((c, i): Slot[] => {
    if (typeof c !== 'object') return [];
    const x = c as VNode<{ id?: string; kind?: string; title?: unknown; span?: unknown; width?: Width; children?: ComponentChildren }>, p = x.props;
    if (x.type === Fragment) return slotsOf(p.children);
    if (x.type === Place) return [{ id: p.id!, title: String(p.title), width: p.width || 'full', node: p.children }];
    return [{ id: p.kind || `card${i}`, title: typeof p.title === 'string' ? p.title : 'Card', width: p.span === 'all' ? 'full' : 'half', node: x }];
  });
}

/** What a slot holds: a card, or Library's folded group. */
const card = ':scope > .card, :scope > .setgroup';
/** Where a page's layout is kept on this device; the Dashboard's is finances. */
const keyOf = (page: string) => `homelab.${page}.layout`;
const widthName: Record<Width, string> = { third: 'A third', half: 'Half', two: 'Two thirds', full: 'Whole row' };

/** The layout this device keeps, or none (the usual board). */
export function readLayout(page = 'finances'): Layout | null {
  try {
    const l = JSON.parse(localStorage.getItem(keyOf(page)) || 'null');
    if (!l || !Array.isArray(l.order)) return null;
    const ok = (x: unknown): x is string => typeof x === 'string';
    const w: Record<string, Width> = {};
    for (const [id, v] of Object.entries((l.widths && typeof l.widths === 'object' ? l.widths : {}) as Record<string, unknown>)) if (widths.includes(v as Width)) w[id] = v as Width;
    return { order: l.order.filter(ok), hidden: Array.isArray(l.hidden) ? l.hidden.filter(ok) : [], widths: w };
  } catch { return null; }
}

/** Keeps a layout on this device, or forgets it (Reset). */
export function keepLayout(l: Layout | null, page = 'finances') {
  try { if (l) localStorage.setItem(keyOf(page), JSON.stringify(l)); else localStorage.removeItem(keyOf(page)); } catch { /* not kept: the board still shows it until reload */ }
}

/** The slots in a layout's order: those it names first, as it names them, then any it doesn't (a card new since), in their usual places. */
export function ordered(slots: Slot[], l: Layout | null): Slot[] {
  if (!l) return slots;
  const at = (id: string) => l.order.indexOf(id);
  const named = slots.filter((s) => at(s.id) >= 0).sort((a, b) => at(a.id) - at(b.id));
  return [...named, ...slots.filter((s) => at(s.id) < 0)];
}

/** A card as it stood on the usual board: known by its classes, each kind of card having its own. */
interface Stood { kind: string; left: number; top: number; share: number; wide: number }

function stood(board: Element | null): Stood[] {
  const b = board as HTMLElement | null, all = b?.getBoundingClientRect();
  if (!b || !all?.width) return [];
  return [...b.children].filter((e) => (e as HTMLElement).offsetHeight).map((e) => { const r = e.getBoundingClientRect(); return { kind: e.className, left: r.left, top: r.top, share: r.width / all.width, wide: b.offsetWidth }; });
}

/** The usual board as a layout, so arranging begins from what was on the screen. */
function seen(was: Stood[], now: Element | null): Layout | null {
  const cards = [...(now?.querySelectorAll<HTMLElement>(':scope > .fx-slot') || [])].flatMap((e) => {
    const at = was.find((w) => w.kind === e.querySelector(card)?.className);
    return at ? [{ id: e.dataset.card!, at }] : [];
  });
  if (!cards.length) return null;
  cards.sort((a, b) => (Math.abs(a.at.top - b.at.top) > 2 ? a.at.top - b.at.top : a.at.left - b.at.left));
  return { order: cards.map((c) => c.id), hidden: [], widths: Object.fromEntries(cards.map((c) => [c.id, widthFor(c.at.share, c.at.wide)])) };
}

/** A gap this short under a card is taken by the card itself, so the bottoms line up. */
const slack = 150;
const calm = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

interface Grab {
  kind: 'move' | 'left' | 'right'; id: string; el: HTMLElement; pointer: number; from: Layout;
  /** Where the pointer went down, where it is now, and where the card was, in the window. */
  x: number; y: number; nowX: number; nowY: number; box: { left: number; top: number; width: number };
  scale: number; lifted: boolean; hold: number; frame: number; scroller: Element;
}

/** What scrolls the board. */
function scrollerOf(e: Element): Element {
  for (let p = e.parentElement; p; p = p.parentElement) if (/auto|scroll/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight + 1) return p;
  return document.scrollingElement || document.documentElement;
}

/** The cards where they were put. While arranging: a card is dragged from anywhere on it (held first, on a touch
 *  screen, so a swipe still scrolls), its sides resize it, and the others make room as it goes. */
function FlowBoard({ shown, layout, editing, change, hide, rows }: { /** Up and down only: every card the whole row. */ rows?: boolean; shown: Slot[]; layout: Layout; editing: boolean; change: (l: Layout) => void; hide: (id: string) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  const spot = useRef<HTMLDivElement>(null);
  const live = useRef(layout);
  const grab = useRef<Grab | null>(null);
  const [wide, setWide] = useState(0);
  if (!grab.current) live.current = layout;
  const slotWidth = (id: string): Width => rows ? 'full' : live.current.widths[id] || shown.find((s) => s.id === id)?.width || 'half';

  /** Puts every card in its place; animate: from where it is seen now. */
  const lay = (animate?: boolean) => {
    const board = ref.current;
    if (!board?.offsetWidth) return;
    const g = grab.current, W = board.offsetWidth, gap = parseFloat(getComputedStyle(board).columnGap) || 0;
    const col = (W + gap) / columns;
    const at = (id: string) => { const i = live.current.order.indexOf(id); return i < 0 ? 1e6 : i; };
    const els = ([...board.children] as HTMLElement[]).filter((e) => e.dataset.card)
      .map((e, i) => ({ e, i })).sort((a, b) => at(a.e.dataset.card!) - at(b.e.dataset.card!) || a.i - b.i).map((x) => x.e);
    const was = animate && !calm() ? new Map(els.map((e) => [e, e.getBoundingClientRect()])) : null;
    const tall = board.style.height;
    for (const e of els) {
      for (const c of e.children) if (c.matches('.card, .setgroup')) (c as HTMLElement).inert = editing;
      e.style.minHeight = '';
      if (!(g?.lifted && g.kind !== 'move' && g.el === e)) e.style.width = `${spanOf(slotWidth(e.dataset.card!), W) * col - gap}px`;
    }
    const cards = els.filter((e) => e.querySelector(card));
    const boxes: Box[] = cards.map((e) => ({ span: spanOf(slotWidth(e.dataset.card!), W), h: e.offsetHeight }));
    const { spots, tall: end } = flow(boxes, gap);
    board.style.height = `${Math.max(0, end - gap)}px`;
    cards.forEach((e, i) => {
      const s = spots[i], foot = s.top + boxes[i].h + gap;
      const under = Math.min(end, ...spots.filter((q, j) => q.top >= foot - 1 && q.col < s.col + boxes[i].span && s.col < q.col + boxes[j].span).map((q) => q.top));
      const h = under - foot <= slack ? under - s.top - gap : boxes[i].h;
      if (g?.lifted && g.el === e) {
        const p = spot.current!;
        p.style.left = `${s.col * col}px`; p.style.top = `${s.top}px`; p.style.width = `${boxes[i].span * col - gap}px`; p.style.height = `${boxes[i].h}px`;
        return;
      }
      if (h > boxes[i].h) e.style.minHeight = `${h}px`;
      e.style.left = `${s.col * col}px`; e.style.top = `${s.top}px`;
    });
    if (was && tall) {
      const scale = board.getBoundingClientRect().width / W || 1;
      for (const e of cards) {
        if (g?.lifted && g.el === e) continue;
        const a = was.get(e)!;
        e.getAnimations().forEach((x) => x.cancel());
        const b = e.getBoundingClientRect(), dx = Math.min(a.left - b.left, board.getBoundingClientRect().right - b.right) / scale, /* never past the page's side */ dy = (a.top - b.top) / scale;
        if (a.width && Math.abs(dx) + Math.abs(dy) > 1) e.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 200, easing: 'cubic-bezier(.2,.8,.2,1)' });
      }
    }
    setWide(W);
  };

  // As each render leaves it: a change glides, the first one doesn't.
  const drawn = useRef(false);
  useLayoutEffect(() => { if (!grab.current) lay(drawn.current && editing); if (!drawn.current) requestAnimationFrame(() => { drawn.current = true; }); });
  const again = useRef(lay);
  again.current = lay;
  useEffect(() => {
    const board = ref.current!;
    let soon = 0;
    const later = () => { if (!soon) soon = requestAnimationFrame(() => { soon = 0; again.current(); }); };
    const sizes = new ResizeObserver(later);
    const watch = () => { sizes.disconnect(); sizes.observe(board); for (const e of board.children) sizes.observe(e); };
    watch();
    // One made taller to line up holds that height as what is in it goes: looked at again when its contents change.
    // At once, before it is painted, so a card that grew is never seen over the one under it; and once more next frame.
    const now = () => { if (soon) return; again.current(); later(); };
    const inside = new MutationObserver((l) => { if (l.some((m) => m.target === board)) watch(); now(); });
    inside.observe(board, { childList: true, subtree: true, characterData: true });
    addEventListener('resize', now);
    return () => { sizes.disconnect(); inside.disconnect(); removeEventListener('resize', now); cancelAnimationFrame(soon); };
  }, []);

  /** The held card under the pointer, and the others round it. */
  const follow = () => {
    const g = grab.current, board = ref.current;
    if (!g?.lifted || !board) return;
    const r = board.getBoundingClientRect(), W = board.offsetWidth, gap = parseFloat(getComputedStyle(board).columnGap) || 0, col = (W + gap) / columns;
    let left = (g.box.left + (g.kind === 'move' ? g.nowX - g.x : 0) - r.left) / g.scale;
    if (g.kind === 'move') left = Math.max(0, Math.min(W - g.el.offsetWidth, left)); // never past the page's sides
    const top = (g.box.top + (g.kind === 'move' ? g.nowY - g.y : 0) - r.top) / g.scale;
    if (g.kind !== 'move') {
      const by = (g.nowX - g.x) / g.scale, was = g.box.width / g.scale, least = spanOf(choices(W)[0], W) * col - gap;
      const w = Math.min(Math.max(g.kind === 'right' ? was + by : was - by, least), g.kind === 'right' ? W - left : was + left);
      if (g.kind === 'left') left += was - w;
      g.el.style.width = `${w}px`;
      const next = widthFor((w + gap) / (W + gap), W);
      if (spanOf(next, W) !== spanOf(slotWidth(g.id), W)) live.current = { ...live.current, widths: { ...live.current.widths, [g.id]: next } };
    }
    g.el.style.left = `${left}px`;
    g.el.style.top = `${top}px`;
    // The place in the order nearest to where it is held.
    const els = new Map(([...board.children] as HTMLElement[]).filter((e) => e.dataset.card && e.querySelector(card)).map((e) => [e.dataset.card!, e]));
    const ids = live.current.order.filter((id) => els.has(id)), others = ids.filter((id) => id !== g.id);
    const box = (id: string): Box => ({ span: spanOf(slotWidth(id), W), h: els.get(id)!.offsetHeight });
    const to = nearest(others.map(box), box(g.id), ids.indexOf(g.id), { col: left / col, top }, gap, col);
    others.splice(to, 0, g.id);
    const moved = others.join() !== ids.join();
    if (moved) live.current = { ...live.current, order: [...others, ...live.current.order.filter((id) => !others.includes(id))] };
    const sign = moved || g.kind !== 'move' ? JSON.stringify([live.current.order, live.current.widths]) : '';
    if (sign && sign !== board.dataset.sign) { board.dataset.sign = sign; lay(true); }
  };

  const lift = () => {
    const g = grab.current, board = ref.current;
    if (!g || g.lifted || !board) return;
    clearTimeout(g.hold);
    const r = g.el.getBoundingClientRect();
    g.box = { left: r.left, top: r.top, width: r.width };
    g.x = g.nowX; g.y = g.nowY;
    g.lifted = true;
    g.scroller = scrollerOf(board);
    try { g.el.setPointerCapture(g.pointer); } catch { /* let go already */ }
    g.el.classList.add(g.kind === 'move' ? 'lifted' : 'sizing');
    board.classList.add('held');
    lay();
    follow();
    // Held near the window's top or bottom, the page goes on.
    const run = () => {
      const h = grab.current;
      if (h !== g) return;
      if (g.kind === 'move') {
        const top = Math.max(0, g.scroller.getBoundingClientRect().top), low = Math.min(innerHeight, g.scroller === document.scrollingElement ? innerHeight : g.scroller.getBoundingClientRect().bottom);
        const by = g.nowY < top + 60 ? g.nowY - top - 60 : g.nowY > low - 60 ? g.nowY - low + 60 : 0;
        if (by) { const s = g.scroller.scrollTop; g.scroller.scrollTop += Math.max(-16, Math.min(16, by / 4)); if (g.scroller.scrollTop !== s) follow(); }
      }
      g.frame = requestAnimationFrame(run);
    };
    g.frame = requestAnimationFrame(run);
  };

  /** Let go: kept where it would land, or (Escape, a call coming in) back as it was. */
  const drop = (kept: boolean) => {
    const g = grab.current;
    if (!g) return;
    clearTimeout(g.hold);
    cancelAnimationFrame(g.frame);
    if (!g.lifted) { grab.current = null; return; }
    const after = live.current, same = JSON.stringify(after) === JSON.stringify(g.from);
    if (!kept) live.current = g.from;
    grab.current = null;
    g.el.classList.remove('lifted', 'sizing');
    ref.current?.classList.remove('held');
    delete ref.current?.dataset.sign;
    lay(true);
    if (kept && !same) change(after);
  };
  const letGo = useRef(drop);
  letGo.current = drop;
  useEffect(() => {
    if (!editing) return;
    const board = ref.current!;
    // Once a card is held, the finger moves it, not the page.
    const still = (e: TouchEvent) => { if (grab.current?.lifted && e.cancelable) e.preventDefault(); };
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape' && grab.current?.lifted) { e.preventDefault(); e.stopPropagation(); letGo.current(false); } };
    board.addEventListener('touchmove', still, { passive: false });
    addEventListener('keydown', esc, true);
    return () => { board.removeEventListener('touchmove', still); removeEventListener('keydown', esc, true); letGo.current(false); };
  }, [editing]);

  const down = (e: PointerEvent, id: string) => {
    if (!editing || grab.current || e.button !== 0 || !e.isPrimary || (e.target as Element).closest('.fx-slotmenu')) return;
    const el = e.currentTarget as HTMLElement, board = ref.current!;
    const side = (e.target as HTMLElement).dataset.side as 'left' | 'right' | undefined;
    // The window's text size zooms the page: a pointer's pixels are not the board's.
    const scale = board.getBoundingClientRect().width / (board.offsetWidth || 1) || 1;
    // Every card has its place in the order, one new since it was kept too.
    live.current = { ...live.current, order: [...live.current.order, ...shown.map((s) => s.id).filter((x) => !live.current.order.includes(x))] };
    const g: Grab = { kind: side || 'move', id, el, pointer: e.pointerId, from: live.current, x: e.clientX, y: e.clientY, nowX: e.clientX, nowY: e.clientY, box: { left: 0, top: 0, width: 0 }, scale, lifted: false, hold: 0, frame: 0, scroller: el };
    grab.current = g;
    if (side) { e.preventDefault(); lift(); } else if (e.pointerType === 'touch') g.hold = window.setTimeout(lift, 220);
  };
  const go = (e: PointerEvent) => {
    const g = grab.current;
    if (!g || e.pointerId !== g.pointer) return;
    const far = Math.hypot(e.clientX - g.x, e.clientY - g.y);
    if (!g.lifted && e.pointerType === 'touch') { if (far > 10) drop(false); return; } // a swipe: the page's
    if (!g.lifted && far < 4) return;
    if (!g.lifted) lift();
    g.nowX = e.clientX; g.nowY = e.clientY;
    follow();
  };

  /** The card before it or after it, of those that show: one with nothing to say has no place to pass. */
  const beside = (id: string, by: number) => {
    const ids = shown.map((s) => s.id).filter((x) => { const e = ref.current?.querySelector(`:scope > [data-card="${CSS.escape(x)}"]`); return !e || e.querySelector(card); });
    return ids[ids.indexOf(id) + by];
  };
  const step = (id: string, by: number) => {
    const ids = shown.map((s) => s.id), next = beside(id, by);
    if (!next) return;
    const to = ids.indexOf(next);
    ids.splice(ids.indexOf(id), 1);
    ids.splice(to, 0, id);
    change({ ...layout, order: [...ids, ...layout.order.filter((x) => !ids.includes(x))] });
    back(id);
  };
  /** The menu's button focused again, once its card has moved in the page. */
  const back = (id: string) => setTimeout(() => ref.current?.querySelector<HTMLElement>(`[data-card="${id}"] .fx-slotmenu button`)?.focus({ preventScroll: true }));
  const sizes = rows ? [] : choices(wide || 1000);
  return (
    <div ref={ref} class={'fx-board arranged' + (editing ? ' editing' : '')}>
      {shown.map((s) => (
        <div key={s.id} class="fx-slot" data-card={s.id} data-width={layout.widths[s.id] || s.width}
          onPointerDown={(e) => down(e, s.id)} onPointerMove={go} onPointerUp={() => drop(true)} onPointerCancel={() => drop(false)}>
          {s.node}
          {editing && <>
            <span class="fx-slotmenu"><MenuButton cls="iconbtn" title="More" menuLabel={s.title}
              label={<><span class="sr">{s.title}: more</span><span aria-hidden="true">•••</span></>}
              items={[
                ...(beside(s.id, -1) ? [{ label: 'Move earlier', onClick: () => step(s.id, -1) }] : []),
                ...(beside(s.id, 1) ? [{ label: 'Move later', onClick: () => step(s.id, 1) }] : []),
                ...(sizes.length > 1 ? sizes.filter((w) => spanOf(w, wide) !== spanOf(layout.widths[s.id] || s.width, wide)).map((w) => ({ label: widthName[w], onClick: () => { change({ ...layout, widths: { ...layout.widths, [s.id]: w } }); back(s.id); } })) : []),
                { label: 'Hide', onClick: () => hide(s.id) },
              ]} /></span>
            {sizes.length > 1 && <><i class="fx-edge left" data-side="left" title="Drag to resize" /><i class="fx-edge right" data-side="right" title="Drag to resize" /></>}
          </>}
        </div>
      ))}
      <div ref={spot} class="fx-spot" aria-hidden="true" />
    </div>
  );
}

export interface BoardProps {
  /** Its cards; or a page's own children, read by slotsOf. */
  slots?: Slot[];
  children?: ComponentChildren;
  /** The page, for the layout it keeps: finances (the Dashboard), finances.reports, library. */
  page?: string;
  phone?: boolean;
  /** A look of its own for the usual board (fx-dash: the Dashboard's grid). */
  kind?: string;
  /** The usual board's own class, drawn as the page always was: cards one under another, moved up and down only. */
  rows?: string;
}

/** Starts arranging the page shown: Finances', or Library's. */
export const arrange = (screen: 'finances' | 'library') => dispatchEvent(new CustomEvent('homelab:arrange', { detail: screen }));

/** One board for each page: another page's starts afresh. */
export function ArrangedBoard(p: BoardProps) { return <Arranged key={p.page} {...p} />; }

function Arranged({ slots: given, children, page = 'finances', phone, kind, rows }: BoardProps) {
  const slots = given || slotsOf(children);
  const [layout, setLayout] = useState<Layout | null>(() => readLayout(page));
  const [editing, setEditing] = useState(false);
  /** The usual board as it stood when arranging began, until something changes. */
  const [start, setStart] = useState<Layout | null>(null);
  const [past, setPast] = useState<(Layout | null)[]>([]);
  const whole = useRef<HTMLDivElement>(null);
  const was = useRef<Stood[]>([]);
  // The top bar's customise button (Finances.tsx) starts arranging; the Done here ends it.
  useEffect(() => {
    const begin = (e: Event) => {
      if ((e as CustomEvent).detail !== page.split('.')[0]) return;
      const usual = whole.current?.firstElementChild;
      was.current = usual && !usual.querySelector('.fx-board.arranged') && !usual.matches('.arranged, .fx-arrange') ? stood(usual) : [];
      setPast([]);
      setEditing(true);
    };
    addEventListener('homelab:arrange', begin);
    return () => removeEventListener('homelab:arrange', begin);
  }, []);
  // Before it is painted: the usual board's order and widths, as they stood.
  useLayoutEffect(() => {
    // Up and down only: its own order is what was on the screen, a card still loading among them.
    if (editing && !rows && was.current.length) setStart(seen(was.current, whole.current?.querySelector('.fx-board.arranged') || null));
    was.current = [];
  }, [editing]);
  const present = slots.filter((s) => !!s.node);
  // On a phone, or never arranged: the usual board, exactly as it was drawn before.
  // Rows are built alike on both, so a phone turned on its side keeps what was opened in them.
  if (phone && !rows) return <div class="fx-board">{present.map((s) => s.node)}</div>;
  if (phone || (!layout && !editing)) {
    return <div ref={whole}>{rows ? <div class={rows}>{present.map((s) => s.node)}</div> : <PackedBoard kind={kind}>{present.map((s) => s.node)}</PackedBoard>}</div>;
  }
  const now: Layout = layout || start || { order: present.map((s) => s.id), hidden: [], widths: {} };
  const all = ordered(present, now);
  const hidden = new Set(now.hidden);
  const put = (l: Layout | null) => { keepLayout(l, page); setLayout(l); };
  const change = (l: Layout) => { setPast((p) => [...p, layout]); put(l); };
  const hide = (id: string, off: boolean) => change({ ...now, hidden: off ? [...now.hidden, id] : now.hidden.filter((x) => x !== id) });
  /** Fills the holes between the cards: each measured at every width it may have, then moved or resized as little as that takes. */
  const level = () => {
    const board = whole.current?.querySelector<HTMLElement>('.fx-board.arranged');
    if (!board) return;
    const W = board.offsetWidth, gap = parseFloat(getComputedStyle(board).columnGap) || 0, col = (W + gap) / columns;
    const found = ([...board.children] as HTMLElement[]).filter((e) => e.dataset.card && e.querySelector(card)), at = (e: HTMLElement) => all.findIndex((s) => s.id === e.dataset.card);
    const els = found.sort((a, b) => at(a) - at(b)), can = choices(W);
    const tall = els.map((e) => {
      const { width, minHeight } = e.style, out: number[] = [];
      e.style.minHeight = '';
      for (const w of can) { const n = spanOf(w, W); e.style.width = `${n * col - gap}px`; out[n] = e.offsetHeight; }
      Object.assign(e.style, { width, minHeight });
      return out;
    });
    const spans = els.map((e) => spanOf(e.dataset.width as Width, W)), to = fill(tall, spans, gap);
    const ids = to.map((x) => els[x.i].dataset.card!), widths = { ...now.widths };
    for (const x of to) if (x.span !== spans[x.i]) widths[els[x.i].dataset.card!] = can.find((w) => spanOf(w, W) === x.span)!;
    if (ids.some((id, n) => id !== els[n].dataset.card) || to.some((x) => x.span !== spans[x.i])) change({ ...now, order: [...ids, ...now.order.filter((x) => !ids.includes(x))], widths });
  };
  return (
    <div ref={whole} class={rows}>
      {editing && <div class="fx-arrange">
        <span class="fx-arrangehint">{matchMedia('(pointer: coarse)').matches ? 'Hold a card to move it.' : 'Drag a card to move it.'}{!rows && ' Pull a side to resize.'}</span>
        {!rows && <button type="button" class="btn" onClick={level}>Fill the gaps</button>}
        <button type="button" class="btn" disabled={!past.length} onClick={() => { put(past[past.length - 1]); setPast(past.slice(0, -1)); }}>Undo</button>
        <button type="button" class="btn" disabled={!layout} onClick={() => { setPast([...past, layout]); put(null); }}>Reset to the usual</button>
        <button type="button" class={rows ? 'primary small' : 'btn fx-primary'} onClick={() => setEditing(false)}>Done</button>
      </div>}
      <FlowBoard rows={!!rows} shown={all.filter((s) => !hidden.has(s.id))} layout={now} editing={editing} change={change} hide={(id) => hide(id, true)} />
      {editing && hidden.size > 0 && <div class="fx-hiddencards">
        <span class="muted">Hidden</span>
        {all.filter((s) => hidden.has(s.id)).map((s) => <button key={s.id} type="button" class="small" onClick={() => hide(s.id, false)}>+ {s.title}</button>)}
      </div>}
    </div>
  );
}
