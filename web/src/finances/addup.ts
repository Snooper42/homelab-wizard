// What checking holds after so many paychecks, added up as a household does it on paper: what is there now, the paychecks,
// less the bills, less what the cards owe. The forecast's own days and lines (View.periods), only grouped.
import { type Lookup, owed } from './money';
import { rateOf } from './model';

const cents = (n: number) => Math.round(n * 100) / 100;

/** A line's parts, each named once: "Mortgage", twice, $3,690. */
export interface Part { id: string; name: string; times: number; amount: number }
export interface AddUp {
  /** The last day counted: the day before the paycheck after these. */
  last: string;
  now: number;
  pay: Part[]; other: Part[]; bills: Part[]; saved: Part[];
  /** What the cards owe today, paid off by then; and what is put on them after, by the usual spending. */
  owed: Part[]; spending: Part[];
  /** What is earned or charged on checking itself, and cents lost to rounding. */
  interest: number;
  left: number;
  /** Savings now and then. */
  savings?: { now: number; then: number };
  /** Cards with something owed that no payment pays: left out of the sum. */
  unpaid: Part[];
}

export const sumOf = (list: Part[]): number => cents(list.reduce((t, x) => t + x.amount, 0));

/** Up to the end of the i-th period: 0 is before the next paycheck, 1 after one, and so on. */
export function addUp(v: finance.View, L: Lookup, i: number): AddUp | undefined {
  const upTo = v.periods.slice(0, i + 1), end = upTo.at(-1);
  if (!end || !v.checking) return undefined;
  const at = (id: string) => v.start?.[id] ?? 0;
  const put = (list: Part[], id: string, name: string, amount: number) => {
    if (amount < 0.005) return;
    const had = list.find((x) => x.id === id);
    if (had) { had.times++; had.amount = cents(had.amount + amount); } else list.push({ id, name, times: 1, amount: cents(amount) });
  };
  const out: AddUp = { last: end.last, now: upTo[0].carried, pay: [], other: [], bills: [], saved: [], owed: [], spending: [], interest: 0, left: end.left, unpaid: [] };
  const paid = new Set<string>();
  for (const p of upTo) {
    if (p.pay) { const who = p.pay.people.map((id) => L.person[id]?.name || id).join(' and '); put(out.pay, p.pay.people.join('+'), `${who}'s paycheck`, p.pay.amount); }
    for (const r of p.rows) {
      const x = L.payment[r.payment], name = x?.name || r.payment;
      if (r.outside) continue;
      if (r.into) put(out.other, r.payment, name, r.amount);
      else if (x?.card) {
        // Its first payment clears what is owed now; whatever is over that, and every one after, is new spending.
        const first = paid.has(x.card) ? 0 : Math.min(r.amount, Math.max(0, at(x.card)));
        paid.add(x.card);
        put(out.owed, x.card, name, first);
        put(out.spending, x.card, name, r.amount - first);
      } else put(r.saved ? out.saved : out.bills, r.payment, name, r.amount);
    }
  }
  const pays = new Set((v.plan.payments || []).map((x) => x.card || x.to).filter(Boolean));
  for (const a of v.plan.accounts || []) {
    if (a.kind === 'card' && owed(a.kind) && !a.paidEach && !pays.has(a.id)) put(out.unpaid, a.id, a.name, v.start?.[a.id] ?? (a.balance + (a.pending || 0)) * rateOf(v.plan, a));
  }
  out.interest = cents(out.left - (out.now + sumOf(out.pay) + sumOf(out.other) - sumOf(out.bills) - sumOf(out.saved) - sumOf(out.owed) - sumOf(out.spending)));
  const kept = (v.plan.accounts || []).filter((a) => a.kind === 'savings');
  if (kept.length) out.savings = { now: cents(kept.reduce((t, a) => t + at(a.id), 0)), then: cents(kept.reduce((t, a) => t + (end.accounts?.[a.id] ?? at(a.id)), 0)) };
  for (const list of [out.bills, out.saved, out.owed, out.spending, out.other]) list.sort((a, b) => b.amount - a.amount);
  return out;
}
