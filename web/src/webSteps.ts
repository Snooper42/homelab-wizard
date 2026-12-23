// The web page's Back and Forward are the browser's: each step the page takes is one of its entries, numbered from where
// the page opened. And the two-finger swipe on a trackpad, in the app and on the web page alike (swipe.ts).
import { asApp, isMac, onPhone } from './core';
import type { Place } from './history';
import { Swipe } from './swipe';

// The numbers go on after the page is read again, as an iPad does to a tab left a while: from 0 again, an older entry's
// number said Forward for a step back, and a swipe did nothing.
let entry = 0, newest = 0, numbered = false;
function keepNewest() { try { sessionStorage.setItem('homelab.newest', String(newest)); sessionStorage.setItem('homelab.entry', String(entry)); } catch { /* none kept */ } }
// Each entry says which place it is of. An iPad drops a page it has no room for and reads it again on a step back: it opened
// on Overview, whatever that entry had shown (the owner, Dec 23).
let landing: { at: Place; by: number; from?: Place } | undefined;
const keepAt = (at: Place) => { try { sessionStorage.setItem('homelab.at', JSON.stringify(at)); } catch { /* none kept */ } };
/** The place the entry the page was read again on is of, and how many steps that is from the one it was last on; once. */
export function landed() { const l = landing; landing = undefined; return l; }
export function numberSteps() {
  if (numbered || !onPhone()) return;
  numbered = true;
  const n = history.state?.homelab;
  if (typeof n === 'number') {
    entry = newest = n;
    let last = n, from: Place | undefined;
    try { newest = Math.max(n, Number(sessionStorage.getItem('homelab.newest')) || 0); last = Number(sessionStorage.getItem('homelab.entry') ?? n); from = JSON.parse(sessionStorage.getItem('homelab.at') || 'null') || undefined; } catch { /* none kept */ }
    if (history.state.at) landing = { at: history.state.at, by: n - last, from };
  } else history.replaceState({ homelab: 0 }, '');
  keepNewest();
}
/** The page took a step: an entry of the browser's, on the web page. */
export function stepTaken(at: Place) {
  if (!onPhone()) return;
  history.pushState({ homelab: (newest = ++entry), at }, '');
  keepNewest(); keepAt(at);
}
/** The entry the page is on is of this place. */
export function stepIsAt(at: Place) {
  if (!onPhone() || !numbered) return;
  history.replaceState({ homelab: entry, at }, '');
  keepAt(at);
}

// Safari may answer a two-finger swipe itself: a step nobody here asked for, as one goes. From then on the swipe is its
// own, and the step both took is taken once.
let asked = 0, stroke = -Infinity, swiped = { at: -Infinity, by: 0 }, browserSwipes = false;
/** Back through the browser, while it has the step; the page follows as it goes (wireSteps). */
export function browserBack(): boolean {
  if (!onPhone() || entry <= 0) return false;
  asked++;
  history.back();
  return true;
}
export function browserForward(): boolean {
  if (!onPhone() || entry >= newest) return false;
  asked++;
  history.forward();
  return true;
}
export function wireSteps(back: () => boolean, forward: () => boolean, be: (at: Place) => void) {
  addEventListener('popstate', (e) => {
    const n = e.state?.homelab;
    if (typeof n !== 'number') return;
    const steps = n - entry, now = performance.now();
    if (asked) asked--;
    else if (now - stroke < 1000) {
      browserSwipes = true;
      if (now - swiped.at < 1500 && Math.sign(steps) === swiped.by) { asked++; history.go(-steps); return; }
    }
    const at: Place | undefined = e.state.at;
    entry = n;
    keepNewest();
    for (let i = 0; i < -steps && back(); i++);
    for (let i = 0; i < steps && forward(); i++);
    if (at) be(at); // where the list and the browser's entries differ, the entry's own place
  });
}

function scrollsSideways(t: EventTarget | null, dx: number): boolean {
  for (let el = t instanceof Element ? t : null; el && el !== document.body; el = el.parentElement) {
    if (!/(auto|scroll)/.test(getComputedStyle(el).overflowX) || el.scrollWidth <= el.clientWidth + 1) continue;
    if (dx < 0 ? el.scrollLeft > 0 : el.scrollLeft + el.clientWidth < el.scrollWidth - 1) return true;
  }
  return false;
}
// On the web page too, but for a phone's width and a wall screen (the owner, Dec 23, on an iPad's Magic Keyboard: "the
// swipe back and forth"): the page keeps the browser's own from it (overscroll-behavior), so nothing answered.
const none = () => browserSwipes || !asApp();
// An iPad's deltas follow the fingers, but say they don't (webkitDirectionInvertedFromDevice is false there).
const iPad = /iPhone|iPad|iPod/.test(navigator.userAgent) || (isMac && navigator.maxTouchPoints > 1);
type Wheel = WheelEvent & { webkitDirectionInvertedFromDevice?: boolean };
/** A two-finger swipe on a trackpad goes back and forward; pinch-zoom (ctrlKey) is not one. */
export function wireSwipe(back: () => boolean, forward: () => boolean) {
  const swipe = new Swipe();
  addEventListener('wheel', (e: Wheel) => {
    if (e.ctrlKey || none()) return;
    const sideways = Math.abs(e.deltaX) > Math.abs(e.deltaY);
    if (sideways) stroke = performance.now();
    // When the fingers moved, not when a busy page got to it: a page slow to draw where Back went read the rest of the
    // same stroke as a second swipe, and went back twice.
    const now = e.timeStamp;
    if (e.deltaX && sideways && scrollsSideways(e.target, e.deltaX)) { swipe.taken(e.deltaX, e.deltaY, now); return; }
    const way = swipe.feed(e.deltaX, e.deltaY, now, iPad ? undefined : e.webkitDirectionInvertedFromDevice);
    if (!way) return;
    swiped = { at: performance.now(), by: way === 'back' ? -1 : 1 };
    if (way === 'back') back(); else forward();
  }, { passive: true });
}
