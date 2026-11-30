import { render, type ComponentChildren } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { nav } from '../history';

export interface Crumb {
  label: string;
  /** Opens that step; none for a step that is only a name. */
  go?: () => void;
}

// One bar for every screen (the owner, Nov 29): < > and where you are, drawn once in the shell (index.html's
// #shellNav, ShellNav below) at the same place on every route, root screens included, rather than by each page,
// where it moved from one to the next and was missing on Home, Library and Finances. A page names its trail with
// <Crumbs>, which draws nothing itself: it hands the trail to the bar while the page shows.

interface Shown { trail: Crumb[]; here: ComponentChildren; at: Element | null }
/** Each page's place, by the page: a screen hidden keeps its page drawn, so the bar shows the active screen's. */
const pages = new Map<object, Shown>();
const listeners = new Set<() => void>();
const changed = () => listeners.forEach((f) => f());
const showing = (): Shown | null => {
  for (const p of pages.values()) if (p.at?.closest('.screen')?.classList.contains('active')) return p;
  return null;
};

/** A page's place: its trail and its own name, for the shell's bar. It draws only a hidden marker of where it is. */
export function Crumbs({ trail, here }: { trail: Crumb[]; here: ComponentChildren }) {
  const me = useRef({}).current, at = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => { pages.set(me, { trail, here, at: at.current }); changed(); });
  useLayoutEffect(() => () => { pages.delete(me); changed(); }, []);
  return <span ref={at} class="crumbsmark" hidden />;
}

/** The screen changed (app.ts calls it as it shows one): the bar follows. */
export const shellNavChanged = changed;

const chevron = (d: string) => <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>;

/** The shell's bar: Back and Forward through where the window has been (as a browser's, dimmed at either end, with
 * their shortcuts), then where you are. A screen without its own trail says its name. */
export function ShellNav() {
  const [, redraw] = useState(0);
  useEffect(() => {
    const again = () => redraw((n) => n + 1);
    listeners.add(again);
    const off = nav.trail.subscribe(again);
    return () => { listeners.delete(again); off(); };
  }, []);
  const back = nav.trail.peekBack(), fwd = nav.trail.peekForward();
  const backName = back ? `Back to ${nav.label(back)} (${nav.keys.back})` : `Back (${nav.keys.back})`;
  const fwdName = fwd ? `Forward to ${nav.label(fwd)} (${nav.keys.forward})` : `Forward (${nav.keys.forward})`;
  const shown = showing();
  const here = shown ? shown.here : nav.trail.current ? nav.label(nav.trail.current) : '';
  return (
    // A div, not a <nav>: style.css draws every nav as the sidebar.
    <div class="crumbs shellcrumbs" role="navigation" aria-label="Where you are">
      <button type="button" class="back" title={backName} aria-label={backName} disabled={!back} onClick={() => nav.back()}>{chevron('M15 18l-6-6 6-6')}{back && <span class="backlabel" aria-hidden="true">{nav.label(back)}</span>}</button>
      <button type="button" class="fwd" title={fwdName} aria-label={fwdName} disabled={!fwd} onClick={() => nav.forward()}>{chevron('M9 18l6-6-6-6')}</button>
      <ol>
        {(shown?.trail || []).map((c) => (
          <li key={c.label}>
            {c.go ? <button type="button" class="crumb" onClick={c.go}>{c.label}</button> : <span class="crumb">{c.label}</span>}
            <span class="crumbsep" aria-hidden="true">›</span>
          </li>
        ))}
        {here && <li aria-current="page"><span class="crumb here">{here}</span></li>}
      </ol>
    </div>
  );
}

export const mountShellNav = (el: Element) => render(<ShellNav />, el);
