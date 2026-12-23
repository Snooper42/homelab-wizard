// A number put away (the owner, Dec 23: "I hate badge icons"): kept with what it was for, so it comes back only when
// something new needs a look. This device's own (localStorage): a convenience, never the truth.
const key = 'homelab.numbersPutAway';
type Kept = Record<string, string[]>;
const read = (): Kept => { try { return JSON.parse(localStorage.getItem(key) || '{}') || {}; } catch { return {}; } };

/** Whether each of these was there when the number was put away: some put right since don't bring it back. */
export function isPutAway(which: string, keys: string[]): boolean {
  const had = read()[which];
  return !!had && keys.length > 0 && keys.every((k) => had.includes(k));
}

export function putAway(which: string, keys: string[]) {
  try { localStorage.setItem(key, JSON.stringify({ ...read(), [which]: keys })); } catch { /* it shows again next time */ }
}
