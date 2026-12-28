import { type ComponentChildren } from 'preact';
import { render } from './guard';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { nav } from '../history';

export interface Crumb {
  label: string;
  /** Opens that step; none for a step that is only a name. */
  go?: () => void;
}

// The shell's back bar (#shellNav, ShellNav below): only on a page reached from another (an app's page, an app to
// add, an account), as one button back to that page, "‹ Media automation". A page from the sidebar (Home's pages,
// Backups, Settings) has none. A page names where it was reached from with <Crumbs>, which draws nothing itself: it
// hands its trail to the bar while the page shows.

interface Shown { trail: Crumb[]; here: ComponentChildren; at: Element | null }
/** Each page's place, by the page: a page hidden keeps its place here, so the bar asks which one shows. */
const pages = new Map<object, Shown>();
const listeners = new Set<() => void>();
const changed = () => listeners.forEach((f) => f());
/** Whether a page's marker is on screen: its screen active and the part holding it drawn. Home's pages share one
 * screen, so an app to add, hidden as Analytics shows, kept its trail in the bar (Home › Media automation › slskd
 * on Analytics) while only the screen was asked. */
const onScreen = (at: Element | null) => !!at?.closest('.screen')?.classList.contains('active') && !!at.parentElement?.getClientRects().length;
const showing = (): Shown | null => {
  for (const p of pages.values()) if (onScreen(p.at)) return p;
  return null;
};
/** The page a trail leads back to: its last step that opens. */
export const parentOf = (trail: Crumb[]): Crumb | undefined => [...trail].reverse().find((c) => c.go);

/** A page's place: the trail to it and its own name. It draws only a hidden marker of where it is. */
export function Crumbs({ trail, here }: { trail: Crumb[]; here: ComponentChildren }) {
  const me = useRef({}).current, at = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => { pages.set(me, { trail, here, at: at.current }); changed(); });
  useLayoutEffect(() => () => { pages.delete(me); changed(); }, []);
  return <span ref={at} class="crumbsmark" hidden />;
}

/** The page shown changed (a screen, or one of Home's pages): the bar follows. */
export const shellNavChanged = changed;

const chevron = (d: string) => <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>;

/** The shell's bar: one button back to the page this one was reached from, or nothing. Back and Forward through
 * where the window has been stay on their keys, the mouse's buttons and the trackpad's swipe. */
export function ShellNav() {
  const [, redraw] = useState(0);
  useEffect(() => {
    const again = () => redraw((n) => n + 1);
    listeners.add(again);
    const off = nav.trail.subscribe(again);
    // A way back only a phone needs goes as the window widens past one (an iPad turned, a browser made wider).
    const narrow = matchMedia('(max-width: 700px)');
    narrow.addEventListener('change', again);
    return () => { listeners.delete(again); off(); narrow.removeEventListener('change', again); };
  }, []);
  const page = showing(), parent = parentOf(page?.trail || []);
  if (!parent) return null;
  return (
    // A div, not a <nav>: style.css draws every nav as the sidebar.
    // data-title is the page's own name, which style.css draws in the bar's middle once its heading is out of sight.
    <div class="crumbs shellcrumbs" role="navigation" aria-label="Back" data-title={typeof page?.here === 'string' ? page.here : undefined}>
      <button type="button" class="back up" title={`Back to ${parent.label}`} onClick={parent.go}>{chevron('M15 18l-6-6 6-6')}<span class="backlabel">{parent.label}</span></button>
    </div>
  );
}

/** Solid only while the page is scrolled under it: at rest it was a flat strip with a hard edge across the top. And it
 * names the page (data-named) once the page's own heading has gone up under it, as an iPad's bars do. */
function underPage(el: HTMLElement) {
  const main = el.closest('main');
  const headingGone = () => {
    const h = [...(showing()?.at?.closest('.screen')?.querySelectorAll('h1, h2') || [])].find((x) => x.getClientRects().length);
    return !!h && h.getBoundingClientRect().bottom <= el.getBoundingClientRect().bottom;
  };
  const mark = () => {
    const over = (main?.scrollTop || 0) > 2;
    el.toggleAttribute('data-over', over);
    el.toggleAttribute('data-named', over && headingGone());
  };
  main?.addEventListener('scroll', mark, { passive: true });
  listeners.add(() => requestAnimationFrame(mark)); // another page keeps or loses its place without a scroll
  mark();
}

export const mountShellNav = (el: HTMLElement) => { render(<ShellNav />, el); underPage(el); };

/** A whole screen's way back where only a phone needs one (Setup: its row in the sidebar's list is there on wider pages):
 * its element, drawn at a phone's width alone, holds the marker. */
export const mountWayBack = (el: Element, label: string, go: () => void) => render(<Crumbs trail={[{ label, go }]} here="" />, el);
