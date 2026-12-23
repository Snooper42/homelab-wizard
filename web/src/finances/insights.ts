import { byCategory, type Range } from './reportData';
import { isoDay, parseDay } from './money';
import { cleanPayee } from './payees';

/** One thing worth a look: a charge that came twice, a category past its usual month, a charge well over a payee's usual, or a regular charge whose price went up. */
export interface Insight {
  kind: 'twice' | 'category' | 'charge' | 'rise';
  /** What it is about: the category, or the payee as it reads. */
  name: string;
  /** This month's so far, or the charge. */
  amount: number;
  /** A usual month, the payee's usual charge, or the price before (a charge that came twice: the same). */
  usual: number;
  /** The charge's day and category (a charge or a rise). */
  date?: string;
  category?: string;
}

/** How many full months before this one a category's usual month is read from. */
const months = 3;
/** How many earlier charges a payee needs before one stands out, and how far back they are read. */
const earlier = 3, back = 365;
/** How recent a charge is to be listed. */
const recent = 30;
/** A charge that came twice is listed this long, and is at least this much. */
const twiceDays = 14, twiceLeast = 5;
/** At most this many are listed, charged twice first, then price rises. */
const most = 5;

const day = (d: Date) => isoDay(d);
const median = (xs: number[]) => { const s = [...xs].sort((a, b) => a - b), m = s.length >> 1; return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2; };

/** What stands out in the transactions as of today: none until the ledger holds enough to know what is usual. */
export function insights(txs: finance.Transaction[], cats: finance.Category[], today: string): Insight[] {
  const out: Insight[] = [];
  const t0 = parseDay(today);
  const monthStart = day(new Date(t0.getFullYear(), t0.getMonth(), 1));
  const first = txs.reduce((m, t) => (t.date < m ? t.date : m), today);

  // A payee's latest charge in the last month set against its earlier ones: a regular price that went up, or one well over its usual.
  // A charge of a planned payment is the plan's (Bills' averages and New prices say those).
  const from = day(new Date(t0.getFullYear(), t0.getMonth(), t0.getDate() - recent));
  const spends = txs.filter((t) => t.amount < 0 && !t.to && !t.payment && !t.splits?.length && t.date <= today).sort((a, b) => b.date.localeCompare(a.date) || a.id.localeCompare(b.id));
  const names = new Map<string, string>();
  const nameOf = (raw?: string) => { const k = raw || ''; let n = names.get(k); if (n === undefined) names.set(k, (n = cleanPayee(k))); return n; };
  const seen = new Set<string>();

  // The same payee, account and sum within a day of each other: perhaps charged twice. Not where that is usual (two
  // fares a day), nor once one came back.
  const pairs = (t: finance.Transaction) => spends.filter((u) => u.id !== t.id && u.account === t.account && Math.abs(u.amount - t.amount) < 0.005
    && nameOf(u.payee).toLowerCase() === nameOf(t.payee).toLowerCase());
  const apart = (a: string, b: string) => Math.round(Math.abs(parseDay(a).getTime() - parseDay(b).getTime()) / 864e5);
  const twiceFrom = day(new Date(t0.getFullYear(), t0.getMonth(), t0.getDate() - twiceDays));
  const told = new Set<string>();
  for (const t of spends) {
    if (t.date < twiceFrom) break;
    const name = nameOf(t.payee), key = name.toLowerCase();
    if (!key || told.has(key) || -t.amount < twiceLeast) continue;
    const same = pairs(t), near = same.filter((u) => apart(u.date, t.date) <= 1);
    if (near.length !== 1) continue;
    const old = same.filter((u) => u !== near[0]);
    if (old.some((u) => old.some((w) => w !== u && apart(u.date, w.date) <= 1))) continue;
    if (txs.some((u) => u.amount > 0 && u.date >= near[0].date && Math.abs(u.amount + t.amount) < 0.005 && nameOf(u.payee).toLowerCase() === key)) continue;
    told.add(key);
    out.push({ kind: 'twice', name, amount: round(-t.amount), usual: round(-t.amount), date: t.date, category: t.category });
  }
  // The categories of the charges listed this month, with how much over they were: a category over by no more is explained.
  const over = new Map<string, number>();
  const flag = (t: finance.Transaction, by: number) => { if (t.date >= monthStart && t.category) over.set(t.category.toLowerCase(), (over.get(t.category.toLowerCase()) || 0) + by); };
  for (const t of spends) {
    if (t.date < from) break;
    const name = nameOf(t.payee);
    const key = name.toLowerCase();
    if (!key || seen.has(key)) continue;
    seen.add(key);
    const since = day(new Date(parseDay(t.date).getTime() - back * 864e5));
    const was = spends.filter((u) => u !== t && u.date <= t.date && u.date >= since && nameOf(u.payee).toLowerCase() === key).map((u) => -u.amount);
    if (was.length < earlier) continue;
    const now = -t.amount, last = was.slice(0, earlier);
    // The same price the last three times: a regular charge.
    if (last.every((a) => Math.abs(a - last[0]) < 0.005)) {
      if (now > last[0] + 0.5 && now < last[0] * 1.5) { out.push({ kind: 'rise', name, amount: round(now), usual: last[0], date: t.date, category: t.category }); flag(t, now - last[0]); }
      continue;
    }
    const usual = median(was);
    if (now >= usual * 1.5 && now - usual >= 25) { out.push({ kind: 'charge', name, amount: round(now), usual: round(usual), date: t.date, category: t.category }); flag(t, now - usual); }
  }
  // A category whose flagged charge is why it is over says the same thing twice: the charge is listed, not the category.
  // A category already past its usual month: this month so far over the mean of the three full months before.
  const monthRange = (n: number): Range => ({ key: String(n), label: '', from: day(new Date(t0.getFullYear(), t0.getMonth() + n, 1)), to: n === 0 ? today : day(new Date(t0.getFullYear(), t0.getMonth() + n + 1, 0)) });
  // A ledger begun in that month's first week holds it.
  if (first <= monthRange(-months).from.slice(0, 8) + '07') {
    const now = byCategory(txs, cats, monthRange(0));
    const before = Array.from({ length: months }, (_, i) => byCategory(txs, cats, monthRange(-1 - i)));
    for (const g of now) {
      if (g.name === 'No category') continue;
      const usual = before.reduce((t, b) => t + (b.find((x) => x.name === g.name)?.amount || 0), 0) / months;
      const past = (n: number) => n > usual + Math.max(25, usual * 0.1);
      if (usual >= 20 && past(g.amount) && past(g.amount - (over.get(g.name.toLowerCase()) || 0))) out.push({ kind: 'category', name: g.name, amount: round(g.amount), usual: round(usual) });
    }
  }

  const order = { twice: 0, rise: 1, charge: 2, category: 3 };
  return out.sort((a, b) => order[a.kind] - order[b.kind] || b.amount - b.usual - (a.amount - a.usual)).slice(0, most);
}

const round = (n: number) => Math.round(n * 100) / 100;

/** How many charges tell what is large for this household when a payee is new, and the least that is. */
const enough = 40, largest = 100;

/** Of the charges given, by id, those unusually large: well over the payee's own usual (which is said), or, from a payee
 *  hardly seen before, among the largest one in twenty of the last year's (0: it has no usual). */
export function largeCharges(txs: finance.Transaction[], ids: Set<string>): Map<string, number> {
  const out = new Map<string, number>();
  const spends = txs.filter((t) => t.amount < 0 && !t.to && !t.payment);
  for (const t of spends) {
    if (!ids.has(t.id)) continue;
    const since = day(new Date(parseDay(t.date).getTime() - back * 864e5)), now = -t.amount;
    const before = spends.filter((u) => u !== t && !ids.has(u.id) && u.date <= t.date && u.date >= since);
    const key = cleanPayee(t.payee || '').toLowerCase();
    const was = key ? before.filter((u) => cleanPayee(u.payee || '').toLowerCase() === key).map((u) => -u.amount) : [];
    if (was.length >= earlier) {
      const usual = median(was);
      if (now >= usual * 1.5 && now - usual >= 25) out.set(t.id, round(usual));
    } else if (now >= largest && before.length >= enough) {
      const all = before.map((u) => -u.amount).sort((a, b) => a - b);
      if (now >= all[Math.floor(all.length * 0.95)]) out.set(t.id, 0);
    }
  }
  return out;
}
