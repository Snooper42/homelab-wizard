// Safe to spend: what can go today without checking falling under its cushion on any day read ahead.
import { daysBetween, type Lookup, owed } from './money';
import { rateOf } from './model';

export interface Safe {
  /** What can go: never under zero. */
  free: number;
  /** What it falls short by, when nothing can. */
  short: number;
  /** The day that holds it: checking's lowest, and what comes out by then. */
  day: string; low: number; cause: string;
  cushion: number;
  /** On a card no payment is planned for: spent, and still to come out. */
  cards: { name: string; amount: number }[];
  /** Until the next paycheck into checking, in days, today counted; and its day. */
  days: number; until: string;
}

const cents = (n: number) => Math.round(n * 100) / 100;

export function safeToSpend(v: finance.View, L: Lookup): Safe | undefined {
  const ahead = (v.days || []).filter((d) => d.date >= v.today);
  // Before a paycheck or a bill is known, all of checking would look free.
  if (!v.checking || !ahead.length || !(v.plan.people?.length || v.plan.payments?.length)) return undefined;
  // Spending today lowers every day after it, so the lowest one ahead is the limit, not the next payday's.
  const low = ahead.reduce((m, d) => (d.balance < m.balance - 0.005 ? d : m));
  const cushion = v.plan.cushion || 0;
  const paid = new Set((v.plan.payments || []).filter((x) => x.amount > 0 || x.card).map((x) => x.card || x.to).filter(Boolean));
  const cards = (v.plan.accounts || []).filter((a) => a.kind === 'card' && owed(a.kind) && !paid.has(a.id))
    .map((a) => ({ name: a.name, amount: cents((v.start?.[a.id] ?? (a.balance + (a.pending || 0)) * rateOf(v.plan, a))) })).filter((c) => c.amount > 0.005);
  const free = cents(low.balance - cushion - cards.reduce((t, c) => t + c.amount, 0));
  // The largest that comes out on that day says what it is held for.
  const out = (low.events || []).filter((e) => e.amount < 0).sort((a, b) => a.amount - b.amount)[0];
  const until = v.periods.find((p) => p.pay && p.start > v.today)?.start || '';
  return { free: Math.max(0, free), short: Math.max(0, -free), day: low.date, low: cents(low.balance), cause: (out?.payment && L.payment[out.payment]?.name) || '', cushion, cards,
    days: until ? Math.max(1, daysBetween(v.today, until)) : 0, until };
}
