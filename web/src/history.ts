// Back and Forward, as one list for every screen (app.ts walks it; parts/Crumbs.tsx draws its buttons).
// Pure but for the listeners, so app/preview/history.mjs checks it under Node.

/** Where the window is: a screen, an app's page with its app, a screen's tab. */
export type Place = { screen: string; app?: string; tab?: string };

/** How many steps Back and Forward each keep. */
export const KEEP = 100;

export const same = (a?: Place, b?: Place) => !!a && !!b && a.screen === b.screen && a.app === b.app && a.tab === b.tab;

/** A kept list as it can be trusted: places only, of screens there are, no step twice in a row, the newest KEEP. */
export function sanitize(list: unknown, known: (screen: string) => boolean): Place[] {
  if (!Array.isArray(list)) return [];
  const out: Place[] = [];
  for (const p of list) {
    if (!p || typeof p !== 'object' || typeof p.screen !== 'string' || !known(p.screen)) continue;
    const place: Place = { screen: p.screen };
    if (typeof p.app === 'string') place.app = p.app;
    if (typeof p.tab === 'string') place.tab = p.tab;
    if (p.screen === 'app' && !place.app) continue;
    if (!same(out[out.length - 1], place)) out.push(place);
  }
  return out.slice(-KEEP);
}

export class Trail {
  back: Place[];
  ahead: Place[];
  current?: Place;
  /** The tab each screen was last on, for its sidebar button. */
  last: Record<string, string>;
  private listeners = new Set<() => void>();

  constructor(kept: any = {}, known: (screen: string) => boolean = () => true) {
    this.back = sanitize(kept?.back, known);
    this.ahead = sanitize(kept?.ahead, known);
    this.last = {};
    if (kept?.last && typeof kept.last === 'object') {
      for (const [k, v] of Object.entries(kept.last)) if (typeof v === 'string' && known(k)) this.last[k] = v;
    }
  }

  /** The window went to next: a step for Back (true) unless it is where it was. */
  move(next: Place): boolean {
    if (next.tab !== undefined) this.last[next.screen] = next.tab;
    if (!this.current || same(this.current, next)) { this.current = next; this.changed(); return false; }
    if (!same(this.back[this.back.length - 1], this.current)) this.back.push(this.current);
    if (this.back.length > KEEP) this.back.splice(0, this.back.length - KEEP);
    this.ahead.length = 0;
    this.current = next;
    this.changed();
    return true;
  }

  /** The place Back goes to, taken off the list (undefined when there is none). */
  stepBack(): Place | undefined { return this.step(this.back, this.ahead); }
  /** The place Forward goes to, taken off the list. */
  stepForward(): Place | undefined { return this.step(this.ahead, this.back); }

  private step(from: Place[], to: Place[]): Place | undefined {
    let p = from.pop();
    while (p && same(p, this.current)) p = from.pop(); // a step to where the window is already is no step
    if (!p) { this.changed(); return undefined; }
    if (this.current) { to.push(this.current); if (to.length > KEEP) to.splice(0, to.length - KEEP); }
    this.current = p;
    this.changed();
    return p;
  }

  /** The page was read again `by` steps from the entry it was last on (from): each step moves a place across, and the one
   * landed on is in neither list. */
  land(by: number, last?: Place) {
    this.current = undefined;
    const [from, to] = by < 0 ? [this.back, this.ahead] : [this.ahead, this.back];
    if (by && last) to.push(last);
    for (let i = Math.abs(by); i > 0 && from.length; i--) { const p = from.pop()!; if (i > 1) to.push(p); }
  }

  /** Where a step's own visit landed: no new step. */
  settle(next: Place) { if (next.tab !== undefined) this.last[next.screen] = next.tab; this.current = next; this.changed(); }

  peekBack(): Place | undefined { return this.back[this.back.length - 1]; }
  peekForward(): Place | undefined { return this.ahead[this.ahead.length - 1]; }

  /** What is kept between runs. */
  toJSON() { return { back: this.back.slice(-KEEP), ahead: this.ahead.slice(-KEEP), last: this.last }; }

  subscribe(f: () => void): () => void { this.listeners.add(f); return () => { this.listeners.delete(f); }; }
  private changed() { for (const f of this.listeners) f(); }
}

/** The window's list and its steps, set up by app.ts; parts/Crumbs.tsx draws Back and Forward from it. */
export const nav = {
  trail: new Trail(),
  back: (): boolean => false,
  forward: (): boolean => false,
  /** A place's name, as its button says it. */
  label: (p: Place): string => p.screen,
  /** The shortcuts, as this system writes them. */
  keys: { back: 'Alt+←', forward: 'Alt+→' },
};

/** The window settled where it is after a step (Back's own visit): no new step. */
export function settle(t: Trail, next: Place) { t.settle(next); }
