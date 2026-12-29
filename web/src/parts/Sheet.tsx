import type { ComponentChildren } from 'preact';
import { useLayoutEffect, useRef } from 'preact/hooks';
import { wireEscape } from './escapeKey';
import { fromFront, toFront } from './topLayer';

const field = 'input:not([disabled]):not([type=hidden]):not([type=checkbox]):not([type=file]):not([hidden]), select:not([disabled]), textarea:not([disabled])';
const openSheets = () => [...document.querySelectorAll<HTMLElement>('.panel.sheet:not([hidden])')];

// What Tab stops on in a sheet, as drawn now.
const stops = (sheet: HTMLElement) => [...sheet.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])')]
  .filter((e) => e.getClientRects().length > 0);

// The sheet's own Close, Cancel or Done (or Hide, for a command that carries on
// behind it), which Escape and the dimmed screen press.
// A sheet whose way out has another word (Connect apps' Done) marks it data-closes.
const closer = (sheet: HTMLElement) => sheet.querySelector<HTMLButtonElement>('button[data-closes]:not([disabled])')
  || [...sheet.querySelectorAll<HTMLButtonElement>('button:not([disabled])')].find((b) => /^(Close|Cancel|Hide|Done)$/.test(b.textContent!.trim()));

// A tap on the dimmed screen. An iPhone or iPad sends no click for one on the bare page, so it is told by the touch itself,
// and the click that might still follow is stopped: it would land on what was under the sheet.
function touches() {
  let from: Touch | null = null;
  document.addEventListener('touchstart', (e) => { from = e.touches.length === 1 && e.target === document.body && openSheets().length ? e.touches[0] : null; }, { passive: true });
  document.addEventListener('touchend', (e) => {
    const start = from, end = e.changedTouches[0];
    from = null;
    const open = openSheets().pop();
    if (!start || !open || Math.hypot(end.clientX - start.clientX, end.clientY - start.clientY) > 10) return;
    e.preventDefault();
    closer(open)?.click();
  }, { passive: false });
}

let listening = false;
function keys() {
  if (listening) return;
  listening = true;
  wireEscape();
  touches();
  let downOnDim = false;
  document.addEventListener('mousedown', (e) => { downOnDim = e.target === document.body && openSheets().length > 0; }, true);
  document.addEventListener('click', (e) => {
    const open = openSheets().pop();
    if (!open || !downOnDim || e.target !== document.body) return;
    downOnDim = false;
    closer(open)?.click();
    // The dimmed screen over a sidebar button: closing is not all it was for, so it goes there too.
    if (!openSheets().length) document.elementsFromPoint(e.clientX, e.clientY).find((el): el is HTMLElement => el.matches('nav button[data-screen]'))?.click();
  });
  document.addEventListener('keydown', (e) => {
    const open = openSheets().pop();
    if (!open) return;
    if (e.key === 'Escape') {
      const close = closer(open);
      if (close) { e.preventDefault(); close.click(); }
    } else if (e.key === 'Tab') {
      // After the last control back to the first (Shift+Tab the other way);
      // the screen behind the sheet never takes the focus.
      const all = stops(open);
      if (!all.length) { e.preventDefault(); open.focus(); return; }
      const at = all.indexOf(document.activeElement as HTMLElement);
      const next = at < 0 ? (e.shiftKey ? all.length - 1 : 0) : at + (e.shiftKey ? -1 : 1);
      if (at < 0 || next < 0 || next >= all.length) { e.preventDefault(); all[(next + all.length) % all.length].focus(); }
    }
  });
}

/** onClose: called when the last open sheet closes. x: a ✕ in its corner, which presses its own Cancel or Close. */
export function Sheet({ id, titleId, onClose, x, children }: { id: string; titleId: string; onClose?: () => void; x?: boolean; children: ComponentChildren }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    keys();
    const panel = ref.current!;
    let before: Element | null = null;
    // Only a change counts. Setting hidden to what it already is still makes a mutation, so an onClose that hides
    // its own sheet again (Add your own app's) made the next one, and so on forever: the window froze with the sheet
    // over it, and no Close, Escape, click or sidebar answered (the owner, Nov 29).
    let shown = !panel.hidden;
    const seen = new MutationObserver(() => {
      if (shown === !panel.hidden) return;
      shown = !panel.hidden;
      document.documentElement.classList.toggle('sheet-open', openSheets().length > 0);
      if (panel.hidden) fromFront(panel); else toFront(panel);
      if (!panel.hidden) {
        const first = () => panel.querySelector<HTMLElement>(field) || panel.querySelector<HTMLElement>('button:not([disabled], .sheetx)') || panel;
        // A sheet opens at its top: Close, under a long list (Keyboard shortcuts), took the focus and scrolled the list away.
        const focus = () => { const f = first(); f.focus({ preventScroll: !f.matches(field) }); };
        if (!panel.contains(document.activeElement)) {
          before = document.activeElement;
          // Into the sheet at once, not a frame later: a key pressed in that frame (N, then typing straight away, on a
          // busy machine) went to what was focused behind it, and a space there pressed the row a sheet had closed
          // back to, opening that transaction over the new one (main's smoke, Dec 12).
          panel.scrollTop = 0;
          focus();
          if (!panel.contains(document.activeElement)) panel.focus();
        }
        // Again a frame later, for a sheet whose controls are drawn after it shows.
        requestAnimationFrame(() => {
          const now = document.activeElement;
          if (panel.hidden || (now && now !== panel && panel.contains(now))) return;
          panel.scrollTop = 0;
          focus();
        });
      } else {
        if (before && document.contains(before)) (before as HTMLElement).focus();
        before = null;
        if (!openSheets().length) onClose?.();
      }
    });
    seen.observe(panel, { attributes: true, attributeFilter: ['hidden'] });
    return () => seen.disconnect();
  }, []);
  return <div ref={ref} id={id} class="panel sheet" role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1} hidden>
    {x && <button type="button" class="iconbtn sheetx" aria-label="Close" title="Close" onClick={() => closer(ref.current!)?.click()}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg></button>}
    {children}
  </div>;
}

/** Closes every open sheet, as its own Close would (leaving for another place: Back, Forward). False if one stays. */
export function closeSheets(): boolean {
  for (const sheet of openSheets().reverse()) closer(sheet)?.click();
  return openSheets().length === 0;
}
