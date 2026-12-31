import { type ComponentChildren, type JSX } from 'preact';
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { putAt } from './place';

let made = 0;

export interface HoverCardOptions {
  /** A card wide enough for a strip of the week. */
  wide?: boolean;
  /** Its content drawn only while it shows: one that reads something (release notes) reads it then, not with every row. */
  lazy?: boolean;
}

export function useHoverCard<T extends HTMLElement>(tip: ComponentChildren, { wide, lazy }: HoverCardOptions = {}) {
  const [open, setOpen] = useState(false);
  const [id] = useState(() => `hover-${++made}`);
  const at = useRef<T>(null);
  const box = useRef<HTMLSpanElement>(null);
  const show = () => setOpen(!open);
  const hide = () => setOpen(false);
  useLayoutEffect(() => {
    const t = at.current, c = box.current;
    if (!open || !t || !c) return;
    const r = t.getBoundingClientRect(), pad = 8;
    c.style.maxWidth = '';
    let { width: w, height: h } = c.getBoundingClientRect();
    let left: number, top: number;
    // Whole inside what clips it sideways (the phone page's gutter), not only the window: a card pushed against the
    // window's edge was cut off there.
    let lo = pad, hi = innerWidth - pad;
    for (let e = c.parentElement; e; e = e.parentElement) {
      if (getComputedStyle(e).overflowX === 'visible') continue;
      const b = e.getBoundingClientRect();
      lo = Math.max(lo, b.left + pad); hi = Math.min(hi, b.right - pad);
      break;
    }
    if (w > hi - lo) { // wider than there is room for (the smallest phone): narrower, over more lines
      c.style.maxWidth = `${Math.floor((hi - lo) * c.offsetWidth / w)}px`;
      ({ width: w, height: h } = c.getBoundingClientRect());
    }
    left = Math.max(lo, Math.min(r.left, hi - w));
    const below = r.bottom + 6;
    top = below + h > innerHeight - pad && r.top - h - 6 > pad ? r.top - h - 6 : below;
    // Room neither way: kept whole in the window, over the trigger's neighbours rather than cut off.
    top = Math.max(pad, Math.min(top, innerHeight - h - pad));
    putAt(c, left, top);
  }, [open]);
  // Gone once the page moves or the window goes to the back: a card left open over the screen's heading otherwise
  // stayed there (the owner, Dec 18), its trigger scrolled away from under the pointer.
  // Only a move of its trigger closes it: a tap first scrolls its button into view, and that scroll arrives after the card
  // opened, with the button already where it stays (the phone's view-only page lost its card that way).
  useLayoutEffect(() => {
    if (!open) return;
    const t = at.current, from = t?.getBoundingClientRect();
    const moved = () => { const r = t?.getBoundingClientRect(); return !r || !from || Math.abs(r.top - from.top) > 2 || Math.abs(r.left - from.left) > 2; };
    const away = (e: Event) => { if (e.type !== 'scroll' || moved()) hide(); };
    addEventListener('scroll', away, true);
    addEventListener('blur', away);
    // Safari gives a pressed button no focus, so no blur says the next press was elsewhere.
    const elsewhere = (e: Event) => { if (!t?.contains(e.target as Node) && !box.current?.contains(e.target as Node)) hide(); };
    document.addEventListener('pointerdown', elsewhere, true);
    return () => { document.removeEventListener('pointerdown', elsewhere, true); removeEventListener('scroll', away, true); removeEventListener('blur', away); };
  }, [open]);
  const on = {
    ref: at,
    'aria-describedby': id,
    onBlur: hide,
    onKeyDown: (e: KeyboardEvent) => {
      if (e.key === 'Escape' && open) { e.stopPropagation(); hide(); }
      // A button presses itself.
      if ((e.key === 'Enter' || e.key === ' ') && e.currentTarget === e.target && (e.target as Element).tagName !== 'BUTTON') { e.preventDefault(); show(); }
    },
  };
  const card: JSX.Element = <span id={id} role="tooltip" class={'hovercard' + (wide ? ' wide' : '')} ref={box} hidden={!open}>{(!lazy || open) && tip}</span>;
  return { on, card, show, open };
}

/** Words that answer when they're pressed, never by pointing at them (the owner, Dec 31): a badge in a row, its card inside it. */
export function Hover({ label, cls = '', tip, wide, lazy }: {
  /** What shows in the row: the badge's words. */
  label: ComponentChildren;
  cls?: string;
  /** The card's content. */
  tip: ComponentChildren;
  wide?: boolean;
  lazy?: boolean;
}) {
  const { on, card, show, open } = useHoverCard<HTMLSpanElement>(tip, { wide, lazy });
  return (
    <span class={'hovers ' + cls} role="button" aria-label={!label || label === 'i' ? 'Details' : undefined} aria-expanded={open} tabIndex={0} {...on} onClick={(e) => { e.preventDefault(); e.stopPropagation(); show(); }}>
      {label}
      {card}
    </span>
  );
}
