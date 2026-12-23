// A transaction added on a phone that can't reach home waits on the phone, and is saved once home answers. Only what was
// added there is kept, never the ledger; each has its own ID from the start, so one that got through after all, its answer
// lost on the way, is found there and never saved twice. Beside it, what adding one needs when the page itself is opened away
// from home: the accounts' names, the categories, and the places typed lately. No amount, balance or day is among them.

const KEY = 'homelab.finances.waiting';
type Tx = finance.Transaction;

export interface Held {
  /** The pairing it was added under: given to someone else, the phone keeps none of it. */
  phone: string;
  items: { t: Tx; /** Changed since it was first sent. */ edited?: boolean; /** Why home would not keep it. */ why?: string }[];
  /** Taken back while waiting: one that got through is taken out there too. */
  gone: string[];
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** What next adds to base, when adding is all it does: anything else changed can't wait, and is none. */
export function added(base: finance.Ledger, next: finance.Ledger): Tx[] | null {
  const { transactions: was, rev: _a, ...rest } = base, { transactions: now, rev: _b, ...more } = next;
  if (!same(rest, more)) return null;
  const there = new Map(now.map((t) => [t.id, t]));
  for (const t of was) { const n = there.get(t.id); if (!n || (n !== t && !same(n, t))) return null; }
  const had = new Set(was.map((t) => t.id));
  return now.filter((t) => !had.has(t.id));
}

/** What waits after the phone holds list: one that waited already and changed is marked, one no longer there is taken back. */
export function hold(held: Held, list: Tx[]): Held {
  const was = new Map(held.items.map((i) => [i.t.id, i]));
  const ids = new Set(list.map((t) => t.id));
  return {
    ...held,
    items: list.map((t) => { const w = was.get(t.id); return !w ? { t } : same(w.t, t) ? w : { t, edited: true }; }),
    gone: [...held.gone.filter((id) => !ids.has(id)), ...held.items.map((i) => i.t.id).filter((id) => !ids.has(id))],
  };
}

/** What still waits, given what home has: one there as it was sent waits no more. */
export function left(held: Held, home: finance.Ledger): Held {
  const there = new Set(home.transactions.map((t) => t.id));
  return { ...held, items: held.items.filter((i) => i.edited || !there.has(i.t.id)), gone: held.gone.filter((id) => there.has(id)) };
}

/** Home's ledger with what waits in it, as the phone shows it and sends it. */
export function withHeld(home: finance.Ledger, held: Held): finance.Ledger {
  if (!held.items.length && !held.gone.length) return home;
  const mine = new Map(held.items.map((i) => [i.t.id, i.t])), gone = new Set(held.gone);
  const there = new Set(home.transactions.map((t) => t.id));
  return { ...home, transactions: [...home.transactions.filter((t) => !gone.has(t.id)).map((t) => mine.get(t.id) || t), ...held.items.filter((i) => !there.has(i.t.id)).map((i) => i.t)] };
}

/** An ID no other transaction has, for one new on this phone. */
export const named = (l: finance.Ledger): finance.Ledger => l.transactions.every((t) => t.id) ? l
  : { ...l, transactions: l.transactions.map((t) => (t.id ? t : { ...t, id: 'p' + Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => b.toString(16).padStart(2, '0')).join('') })) };

/** Which pairing this is, never the token itself. */
function pairing(): string {
  let h = 5381;
  for (const c of localStorage.getItem('homelab.companion.token') || '') h = ((h * 33) ^ c.charCodeAt(0)) >>> 0;
  return h.toString(36);
}

let held: Held = { phone: '', items: [], gone: [] };
try {
  const k = JSON.parse(localStorage.getItem(KEY) || 'null') as Held | null;
  if (k && k.phone === pairing() && Array.isArray(k.items)) held = { ...k, gone: k.gone || [] };
  else if (k) localStorage.removeItem(KEY);
} catch { /* none kept */ }

export const waiting = () => held;
/** Keeps what waits; false when the phone can't (its storage full or off), so nothing is said to be kept that isn't. */
export function setWaiting(h: Held): boolean {
  try {
    if (h.items.length || h.gone.length) localStorage.setItem(KEY, JSON.stringify({ ...h, phone: pairing() }));
    else localStorage.removeItem(KEY);
  } catch { return false; }
  held = h;
  return true;
}
/** What is sent home of l: one home refused, unchanged since, stays behind, so it never keeps another from being saved. */
export const sendable = (l: finance.Ledger): finance.Ledger => {
  const stuck = new Map(held.items.filter((i) => i.why).map((i) => [i.t.id, i.t]));
  return stuck.size ? { ...l, transactions: l.transactions.filter((t) => !stuck.has(t.id) || !same(stuck.get(t.id), t)) } : l;
};

const BARE = 'homelab.finances.names';
export interface Bare { phone: string; checking: string; accounts: finance.Account[]; categories: finance.Category[]; places: { payee: string; account: string; category?: string; institution?: string }[] }

/** What the form needs to add one, and nothing that says how much there is or was spent. */
export function bareOf(v: finance.View, l: finance.Ledger): Bare {
  return {
    phone: '', checking: v.checking,
    accounts: (v.plan.accounts || []).map(({ id, name, kind, currency }) => ({ id, name, kind, currency }) as finance.Account),
    categories: (v.categories || []).map(({ name, parent, icon, income }) => ({ name, parent, icon, income }) as finance.Category),
    places: l.transactions.filter((t) => t.amount < 0 && !t.to && !t.payment && !t.bank && t.payee?.trim()).slice(-60)
      .map((t) => ({ payee: t.payee!, account: t.account, category: t.category, institution: t.institution })),
  };
}
/** The ledger the form is given away from home: those places, so it knows the usual ones. Never sent. */
export const placesLedger = (b: Bare): finance.Ledger => ({ transactions: b.places.map((p, i) => ({ id: 'place' + i, date: '', amount: -1, ...p })) }) as finance.Ledger;

let lastBare = '';
export function keepBare(b: Bare | null) {
  try {
    const s = b && JSON.stringify({ ...b, phone: pairing() });
    if ((s || '') === lastBare) return;
    if (s) localStorage.setItem(BARE, s); else localStorage.removeItem(BARE);
    lastBare = s || '';
  } catch { /* not kept: away, there is only the screen's own line */ }
}
export function readBare(): Bare | null {
  try {
    const b = JSON.parse(localStorage.getItem(BARE) || 'null') as Bare | null;
    if (b && b.phone !== pairing()) { localStorage.removeItem(BARE); return null; }
    return b;
  } catch { return null; }
}
