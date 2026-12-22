// What Home's Subscriptions page reads, once it opens: what each app replaces, at its price (docs/Savings.md), and each
// service's real logo, kept on the computer (SubscriptionLogos), asked again while a round finds them.
import { go, showError } from '../core';
import type { FreeOffer, Offer } from './Subscriptions';

let offers: Offer[] | null = null;
let offersAsked = false;
let free: FreeOffer[] | null = null;
let subLogos: Record<string, string> = {};
let subLogosTries = 0;
function askSubLogos(isOpen: () => boolean, redraw: () => void) {
  Promise.resolve((go() as any).SubscriptionLogos?.()).then((l: servicelogo.Logos | null) => {
    if (!l) return;
    const had = Object.keys(subLogos).length;
    subLogos = l.logos || {};
    if (Object.keys(subLogos).length !== had && isOpen()) redraw();
    // A round on the computer: ask again in a few seconds, for two minutes at most, while Subscriptions is open.
    if (l.finding && subLogosTries++ < 24) setTimeout(() => { if (isOpen()) askSubLogos(isOpen, redraw); else subLogosTries = 0; }, 5000);
  }, () => {});
}
/** The offers and logos as read so far; the first call asks for them, and redraw runs (while isOpen) as they come in. */
export function subscriptionsNow(isOpen: () => boolean, redraw: () => void): { offers: Offer[] | null; logos: Record<string, string>; free: FreeOffer[] | null } {
  if (!offersAsked) { offersAsked = true;
    // An older computer has no such list: no tab.
    Promise.resolve((go() as any).FreeSoftware?.()).then((l) => { free = l || null; if (isOpen()) redraw(); }, () => { free = null; });
    Promise.resolve((go() as any).SavingsRows?.()).then((o) => { offers = o || []; if (isOpen()) redraw(); }, () => { offers = []; }); }
  if (!subLogosTries) { subLogosTries = 1; askSubLogos(isOpen, redraw); }
  return { offers, logos: subLogos, free };
}
/** Ticks or unticks a program at once, and puts it back if the computer didn't keep it. */
export function setFree(replaces: string, used: boolean, redraw: () => void) {
  const mark = (v: boolean) => { free = (free || []).map((f) => (f.replaces === replaces ? { ...f, used: v } : f)); redraw(); };
  mark(used);
  Promise.resolve((go() as any).SetFreeSoftware(replaces, used)).catch((e) => { mark(!used); showError(e); });
}
