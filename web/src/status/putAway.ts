// A number put away (the owner, Dec 23: "I hate badge icons"): kept with what it was for, so it comes back only when
// something new needs a look. This device's own (localStorage): a convenience, never the truth.
const key = 'homelab.numbersPutAway';
/** Each thing the number was for, and since when it is put right (0 while it isn't). */
type Kept = Record<string, Record<string, number>>;
/** Put right for this long, the same trouble again is new; an app that keeps falling over isn't, each time. */
const anew = 24 * 3600 * 1000;

function read(): Kept {
  try {
    const kept = JSON.parse(localStorage.getItem(key) || '{}') || {};
    // The first version kept the names alone.
    for (const w of Object.keys(kept)) if (Array.isArray(kept[w])) kept[w] = Object.fromEntries(kept[w].map((k: string) => [k, 0]));
    return kept;
  } catch { return {}; }
}
const write = (kept: Kept) => { try { localStorage.setItem(key, JSON.stringify(kept)); } catch { /* it shows again next time */ } };

/** Whether each of these was there when the number was put away: some put right since don't bring it back. */
export function isPutAway(which: string, keys: string[]): boolean {
  const had = read()[which];
  return !!had && keys.length > 0 && keys.every((k) => k in had);
}

export function putAway(which: string, keys: string[]) {
  write({ ...read(), [which]: Object.fromEntries(keys.map((k) => [k, 0])) });
}

/** What needs a look now, once it is known: notes what was put right, and forgets it a day later. `kind` is the start of
 * the keys this reading covers, where a number counts two (Home: `app:` and `check:`). */
export function stillThere(which: string, keys: string[], kind = '') {
  const kept = read(), had = kept[which], now = Date.now();
  if (!had) return;
  let changed = false;
  for (const k of Object.keys(had).filter((x) => x.startsWith(kind))) {
    const here = keys.includes(k), since = had[k];
    if (since && now - since > anew) delete had[k];
    else if (here === !since) continue;
    else had[k] = here ? 0 : now;
    changed = true;
  }
  if (changed) write(kept);
}
