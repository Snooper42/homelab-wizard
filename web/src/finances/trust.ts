// How far the checking forecast can be relied on: what usually goes that no bill plans, how close it came before, and which
// line is behind a number that differs from it.
import { daysBetween, type Lookup, perMonth } from './money';
import { asSpent, balanceAfter, runsFrom } from './model';

const cents = (n: number) => Math.round(n * 100) / 100;
const middle = (list: number[]) => { const s = [...list].sort((a, b) => a - b), k = s.length >> 1; return s.length % 2 ? s[k] : (s[k - 1] + s[k]) / 2; };

const block = 14, blocks = 6;

/** What leaves checking a day that the plan has no bill for (a debit card, cash), by the last weeks of transactions; none with
 * under four weeks of them. The middle two weeks of up to twelve, so one large purchase isn't taken for a habit. */
export function usualSpending(v: finance.View, all: finance.Transaction[]): { daily: number; weeks: number } | undefined {
  const mine = asSpent(v, all).filter((t) => t.account === v.checking && t.date < v.today && t.date >= (v.plan.trackFrom || ''));
  const first = mine.reduce((d, t) => (t.date < d ? t.date : d), v.today);
  const n = Math.min(blocks, Math.floor(daysBetween(first, v.today) / block));
  if (n < 2) return undefined;
  const bills = v.plan.payments || [], paid = new Set((v.paid || []).map((x) => x.transaction));
  const planned = (t: finance.Transaction) => !!t.payment || paid.has(t.id) || bills.some((x) => Math.abs(x.amount + t.amount) < 0.005 || (!!t.payee && x.name.toLowerCase() === t.payee.toLowerCase()));
  const sums = Array<number>(n).fill(0);
  for (const t of mine) {
    const k = Math.floor((daysBetween(t.date, v.today) - 1) / block);
    if (t.amount < 0 && !t.to && k < n && !planned(t)) sums[k] -= t.amount;
  }
  // Groceries planned as a payment are what some of it is: counted once.
  const kept = bills.filter((x) => x.kind === 'spending' && !x.payer && !x.card && !x.to && (!x.from || x.from === v.checking)).reduce((s, x) => s + (x.amount * perMonth(x.schedule, v.plan.people, v.checking)) / 30.44, 0);
  const daily = middle(sums) / block - kept;
  return daily >= 0.5 ? { daily, weeks: n * 2 } : undefined;
}

/** A paycheck behind: what the plan said it would leave, and what checking held. */
export interface Came { last: string; on: string; said: number; was: number; off: number;
  /** How much more came in, and went out, than planned; none when the transactions don't come to it. */
  moreIn?: number; moreOut?: number }

/** Each paycheck behind that was said and can be told, newest first. */
export function howClose(v: finance.View, all: finance.Transaction[]): Came[] {
  const a = (v.plan.accounts || []).find((x) => x.id === v.checking);
  if (!a) return [];
  const txs = all.filter((t) => t.account === a.id || t.to === a.id);
  const moved = (t: finance.Transaction) => (t.account === a.id ? t.amount : -t.amount);
  const between = (from: string, to: string) => txs.filter((t) => t.date > from && t.date <= to).map(moved);
  const out: Came[] = [];
  for (const s of v.plan.said || []) {
    if (s.last >= v.today) continue;
    const flows = between(s.on, s.last);
    // A balance typed in that day or just after says it best; else the transactions, from the balance typed in last.
    const typed = (a.history || []).find((p) => p.date >= s.last && daysBetween(s.last, p.date) <= 3);
    const was = typed ? typed.amount - between(s.last, typed.date).reduce((x, y) => x + y, 0) : flows.length && runsFrom(a) ? balanceAfter(a, txs, s.last) : undefined;
    if (was === undefined) continue;
    const came = flows.filter((x) => x > 0).reduce((x, y) => x + y, 0), went = -flows.filter((x) => x < 0).reduce((x, y) => x + y, 0);
    const off = cents(was - s.left), moreIn = cents(came - s.in), moreOut = cents(went - s.out);
    // Only transactions that come to the whole difference say why: some of them would blame what is merely not brought in.
    out.push({ last: s.last, on: s.on, said: s.left, was: cents(was), off, ...(flows.length && Math.abs(moreIn - moreOut - off) < 1 ? { moreIn, moreOut } : {}) });
  }
  return out.reverse();
}

/** How far off it usually is: the middle one. */
export const usuallyOff = (list: Came[]): number => middle(list.map((x) => Math.abs(x.off)));

/** The lines a difference from the household's own number comes to: one, or two together; from the first day on. */
export function linesBehind(diff: number, rows: finance.Row[], L: Lookup): { row: finance.Row; name: string }[] {
  const named = rows.filter((r) => !r.outside).map((row) => ({ row, name: L.payment[row.payment]?.name || row.payment, n: row.into ? -row.amount : row.amount }));
  const off = Math.abs(diff), same = (n: number) => Math.abs(Math.abs(n) - off) < 0.005;
  const one = named.find((x) => same(x.n));
  if (one) return [one];
  for (let i = 0; i < named.length; i++) for (let k = i + 1; k < named.length; k++) if (same(named[i].n + named[k].n)) return [named[i], named[k]];
  return [];
}

