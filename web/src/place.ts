import { $1 } from './core';
import type { Place as At } from './history';
import { tabbed } from './tabs';

const key = 'homelab.place';
/** The screens that keep a place. */
const kept = new Set(['choose', 'status', 'backups', 'setup', 'settings', 'finances', 'tidy']);

interface Place { top: number; tab?: string; open: string[]; shut: string[] }
let places: Record<string, Place> = {};
try { places = JSON.parse(localStorage.getItem(key) || '{}') || {}; } catch { places = {}; }

const sections = (screen: string) => [...document.querySelectorAll<HTMLDetailsElement>(`#${screen} details[id]:not(.jobdetails)`)];
const main = () => $1('main') as HTMLElement;

// A place being put back, not reached yet (the screen still drawing): leaving keeps it, not where the screen got to.
let aiming = { screen: '', top: 0 };

/** Keeps where screen is: its scroll and its open sections. */
export function leavePlace(screen: string | undefined) {
  if (!screen || !kept.has(screen)) return;
  const all = sections(screen), top = aiming.screen === screen ? aiming.top : Math.round(main().scrollTop), tab = pageOf(tabbed[screen]?.now());
  tops[`${screen}/${tab}`] = top;
  places[screen] = { top, tab, open: all.filter((d) => d.open).map((d) => d.id), shut: all.filter((d) => !d.open).map((d) => d.id) };
  try { localStorage.setItem(key, JSON.stringify(places)); } catch { /* not kept */ }
}

// Each section's place while the app is open (Library's Music, Finances' Reports), for Back.
const tops: Record<string, number> = {};
/** A section's page: Finances' Net worth is one page, whichever group it looks into. */
const pageOf = (tab?: string) => (tab || '').split('|')[0];
let shown: At | undefined, scrolled = 0;
// As it was before the next section was drawn: a shorter one has already pulled the page up by the time it is asked.
main().addEventListener('scroll', () => { scrolled = main().scrollTop; }, { passive: true });

/** The window shows at. A section opened is at its top, not as far down as the one before it was scrolled; Back, or an
 * account's page closed, shows the one it goes to where it was left. */
export function arriveSection(at: At, back: boolean) {
  const was = shown;
  shown = { ...at };
  if (at.tab === undefined || !kept.has(at.screen)) return;
  const page = pageOf(at.tab), key = `${at.screen}/${page}`;
  if (was?.screen !== at.screen) {
    // The screen came back as it was left (arrivePlace), but on another of its sections.
    const p = places[at.screen];
    if (was && p?.tab !== undefined && p.tab !== page) aim(at.screen, back ? tops[key] || 0 : 0);
    return;
  }
  const from = pageOf(was.tab);
  if (from === page) return;
  tops[`${at.screen}/${from}`] = aiming.screen === at.screen ? aiming.top : Math.round(scrolled);
  aim(at.screen, back || /^(account|card):/.test(from) ? tops[key] || 0 : 0);
}

let stop = () => {};
let anchorTimer = 0;

/** Puts screen back where it was, or at its top the first time. */
export function arrivePlace(screen: string) {
  stop();
  // The place was kept with the screen drawn whole: while it fills in again, the browser's scroll anchoring
  // would shift it by what is drawn above, against nodes still being replaced. Off for a moment, it stays put.
  clearTimeout(anchorTimer);
  main().style.overflowAnchor = 'none';
  anchorTimer = window.setTimeout(() => { main().style.overflowAnchor = ''; }, 2000);
  const p = kept.has(screen) ? places[screen] : undefined;
  if (p) {
    for (const d of sections(screen)) {
      if (p.open.includes(d.id)) d.open = true;
      else if (p.shut.includes(d.id)) d.open = false;
    }
  }
  aim(screen, p?.top || 0);
}

/** Scrolls screen to want, as soon as it is drawn that far. */
function aim(screen: string, want: number) {
  stop();
  const m = main();
  m.scrollTop = want;
  if (!want || m.scrollTop >= want - 1) return;
  // Not drawn that far yet (its data is still coming): try again for a moment, unless you scroll first, or
  // the screen scrolls itself somewhere (a sidebar balance to its group's card).
  aiming = { screen, top: want };
  let tries = 0, set = m.scrollTop;
  const yours = () => stop();
  const moved = () => { if (Math.abs(m.scrollTop - set) > 1) stop(); };
  const timer = setInterval(() => {
    m.scrollTop = want;
    set = m.scrollTop;
    if (set >= want - 1 || ++tries >= 20) stop();
  }, 100);
  const input = ['wheel', 'touchstart', 'keydown', 'mousedown'];
  for (const e of input) m.addEventListener(e, yours, { passive: true });
  m.addEventListener('scroll', moved, { passive: true });
  stop = () => {
    aiming = { screen: '', top: 0 };
    clearInterval(timer);
    for (const e of input) m.removeEventListener(e, yours);
    m.removeEventListener('scroll', moved);
    stop = () => {};
  };
}
