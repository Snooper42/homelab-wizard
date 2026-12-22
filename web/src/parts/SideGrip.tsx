// The sidebar's inner edge (its right one, or its left when it sits on the right), dragged to make it wider or narrower (the owner, Dec 18). Its width is this computer's own
// (localStorage), never .env; a double-click puts the default back. A phone, a touch screen and the narrow window's
// icon rail have no grip (style.css).
import { render } from './guard';
import { useEffect, useRef, useState } from 'preact/hooks';

const key = 'homelab.sideWidth';
export const sideMin = 180;
export const sideMax = 360;
const step = 8;

/** A width kept within the sidebar's bounds, in whole CSS pixels. */
export const clampSide = (w: number) => Math.round(Math.min(sideMax, Math.max(sideMin, w)));

const root = () => document.documentElement;
function apply(w: number | null) {
  if (w === null) { root().style.removeProperty('--side-w'); root().classList.remove('side-sized'); return; }
  root().style.setProperty('--side-w', w + 'px');
  root().classList.add('side-sized');
}
function keep(w: number | null) {
  try { if (w === null) localStorage.removeItem(key); else localStorage.setItem(key, String(w)); } catch { /* this visit only */ }
}
/** The width kept from last time, if any. */
export function keptSide(): number | null {
  try { const w = Number(localStorage.getItem(key)); return w ? clampSide(w) : null; } catch { return null; }
}

/** Which way wider is: the pointer's right, or its left with the sidebar on the right. */
const outward = () => (root().classList.contains('side-right') ? -1 : 1);

/** The grip on the sidebar's inner edge: drag it, double-click it, or ← → on it. */
export function SideGrip({ side }: { side: HTMLElement }) {
  const [now, setNow] = useState(() => side.offsetWidth);
  const from = useRef<{ x: number; w: number; scale: number } | null>(null);
  const set = (w: number | null, kept: boolean) => {
    apply(w);
    if (kept) keep(w);
    setNow(side.offsetWidth);
  };
  useEffect(() => setNow(side.offsetWidth), []);
  const end = () => {
    if (!from.current) return;
    from.current = null;
    root().classList.remove('side-dragging');
    set(clampSide(side.offsetWidth), true);
  };
  return (
    <div class="sidegrip" role="separator" aria-orientation="vertical" aria-label="Sidebar width" aria-valuemin={sideMin} aria-valuemax={sideMax} aria-valuenow={now}
      title="Drag to resize · double-click for the default" tabIndex={0}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
        // The window's text size zooms the page: a pointer's pixels are not the sidebar's.
        const scale = side.getBoundingClientRect().width / (side.offsetWidth || 1) || 1;
        from.current = { x: e.clientX, w: side.offsetWidth, scale };
        root().classList.add('side-dragging');
      }}
      onPointerMove={(e) => { const f = from.current; if (f) set(clampSide(f.w + (outward() * (e.clientX - f.x)) / f.scale), false); }}
      onPointerUp={end} onPointerCancel={end}
      onDblClick={() => set(null, true)}
      onKeyDown={(e) => {
        const w = e.key === 'ArrowLeft' ? clampSide(side.offsetWidth - outward() * step) : e.key === 'ArrowRight' ? clampSide(side.offsetWidth + outward() * step) : e.key === 'Home' ? null : undefined;
        if (w === undefined) return;
        e.preventDefault();
        set(w, true);
      }} />
  );
}

/** Puts the grip into box, on side's edge, and the kept width back. */
export function mountSideGrip(box: Element, side: HTMLElement) {
  apply(keptSide());
  render(<SideGrip side={side} />, box);
}
