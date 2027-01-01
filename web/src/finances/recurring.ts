// What comes round by itself, ready to go into Transactions: each planned payment on its day, to add or to skip.
import { allPayments, daysBetween, owed } from './money';
import { kindNames, rateOf } from './model';
import { categoryFor } from './guessCategory';

/** How long one is asked about, in days; and, on an account a bank or its file fills in, how long it is given to come in by itself. */
const asked = 14, grace = 3;

/** One of a payment's days, or a person's payday, not in Transactions yet. */
export interface Waiting { payment: string; due: string; person?: string; /** A card's payment: what the card owes. */ amount?: number }

/** Its name in Plan.Skipped. */
export const skipKey = (w: Waiting) => (w.person ? `pay:${w.person}:${w.due}` : `payment:${w.payment}:${w.due}`);

/** An account whose transactions come in by themselves: matched to a bank, or with a bank's rows in it lately. */
export function filledIn(v: finance.View, ledger: finance.Ledger | null | undefined, account: string): boolean {
  return !!v.plan.accounts?.find((a) => a.id === account)?.simplefin
    || (ledger?.transactions || []).some((t) => !!t.bank && (t.account === account || t.to === account) && daysBetween(t.date, v.today) <= 45);
}

/** The account it happens on: where money in goes, or what it comes out of. */
const accountOf = (v: finance.View, x: finance.Payment) => (x.payer ? x.to : x.from) || v.checking;

/** Each payment's days from two weeks ago to today that nothing in Transactions pays and that weren't skipped, the oldest first.
 *  One on an account that fills itself in waits a few days for it, and is asked about only once the ledger has had one. */
export function recurringDue(v: finance.View, ledger?: finance.Ledger | null): Waiting[] {
  if (!ledger?.transactions?.length && !v.paid?.length) return [];
  const paid = v.paid || [], skipped = new Set(v.plan.skipped || []);
  const out: Waiting[] = [];
  for (const x of v.plan.payments || []) {
    if (x.card || !(x.amount > 0)) continue;
    const had = paid.some((p) => p.payment === x.id);
    // An allowance (groceries, gas) is spent a bit at a time: no one transaction, unless one has paid it before.
    if (x.kind === 'spending' && !had) continue;
    const self = filledIn(v, ledger, accountOf(v, x));
    for (const due of v.dues?.[x.id] || []) {
      const late = daysBetween(due, v.today);
      if (late < (self ? grace : 0) || late > asked || due < x.schedule.start) continue;
      if (self && !paid.some((p) => p.payment === x.id && p.due < due)) continue;
      const w = { payment: x.id, due };
      // On its day in the ledger: added on a phone still away from home, the plan hasn't heard of it yet.
      if (skipped.has(skipKey(w)) || paid.some((p) => p.payment === x.id && p.due === due) || ledger?.transactions?.some((t) => t.payment === x.id && t.date === due)) continue;
      out.push(w);
    }
  }
  // A card's payment, for what it owes: each day checking counts one on (View.Since), unless the balance has it already.
  for (const s of v.since || []) {
    const x = s.payment && allPayments(v.plan).find((p) => p.id === s.payment);
    if (!x || !x.card || s.inBalance || s.amount < 0.005 || daysBetween(s.date, v.today) > asked) continue;
    if (filledIn(v, ledger, accountOf(v, x)) && daysBetween(s.date, v.today) < grace) continue;
    if (ledger?.transactions?.some((t) => t.payment === x.id && t.date >= s.date)) continue;
    out.push({ payment: x.id, due: s.date, amount: s.amount });
  }
  // The paydays the ledger has no paycheck for (View.payDue): on an account its bank fills in, once it has had one.
  for (const { person, due } of v.payDue || []) {
    if (ledger?.transactions?.some((t) => t.pay === person && t.date === due)) continue;
    const self = filledIn(v, ledger, v.plan.people?.find((p) => p.id === person)?.account || v.checking);
    if (self && (daysBetween(due, v.today) < grace || !v.payIn?.some((p) => p.person === person && p.due < due))) continue;
    out.push({ payment: '', person, due });
  }
  return out.sort((a, b) => a.due.localeCompare(b.due) || a.payment.localeCompare(b.payment));
}

/** The transaction one makes: its amount, on its day, between its accounts, under what its payee was last filed as. */
export function transactionOf(v: finance.View, ledger: finance.Ledger | null | undefined, w: Waiting): finance.Transaction {
  if (w.person) {
    const e = v.plan.people!.find((q) => q.id === w.person)!, amount = v.payDue?.find((p) => p.person === w.person && p.due === w.due)?.amount || e.net;
    // As the last one was typed, else by the person's name.
    const had = (ledger?.transactions || []).filter((t) => t.pay === e.id || v.payIn?.some((p) => p.person === e.id && p.transaction === t.id)).at(-1);
    const t: finance.Transaction = { id: '', date: w.due, account: e.account || v.checking, amount, payee: had?.payee || `${e.name}’s paycheck`, pay: e.id };
    const category = had?.category || categoryFor({ payee: 'Paycheck', amount, account: t.account }, v.plan, v.categories || []);
    if (category) t.category = category;
    if (had?.institution) t.institution = had.institution;
    return t;
  }
  const x = allPayments(v.plan).find((q) => q.id === w.payment)!;
  // Said to be late: it is paid now, not on the day it was due.
  const date = v.since?.some((s) => s.waiting && s.key === skipKey(w)) ? v.today : w.due;
  if (x.card) return { id: '', date, account: accountOf(v, x), to: x.card, amount: -(w.amount || 0), payee: `${x.name} payment`, payment: x.id };
  const last = [...(ledger?.transactions || [])].reverse().find((t) => t.payment === x.id || t.payee?.toLowerCase() === x.name.toLowerCase());
  const t: finance.Transaction = { id: '', date, account: accountOf(v, x), amount: x.payer ? x.amount : -x.amount, payee: x.name, payment: x.id };
  const institution = last?.institution || x.institution;
  if (institution) t.institution = institution;
  if (!x.payer && x.to) t.to = x.to;
  else {
    const category = last?.category || (last?.splits?.length || x.payer ? undefined : categoryFor({ payee: x.name, amount: t.amount, account: t.account }, v.plan, v.categories || [], ledger, x) || kindNames.find(([k]) => k === x.kind)?.[1]);
    if (category) t.category = category;
  }
  return t;
}

/** What may be it already: a transaction near its day that pays nothing planned, for about as much. */
export function maybePaid(v: finance.View, ledger: finance.Ledger | null | undefined, w: Waiting): finance.Transaction[] {
  const want = transactionOf(v, ledger, w);
  const off = (t: finance.Transaction) => Math.abs(t.amount - want.amount);
  return (ledger?.transactions || []).filter((t) => !t.payment && !t.pay && !t.notPlanned && !v.payIn?.some((p) => p.transaction === t.id) && !t.to === !want.to && t.amount * want.amount > 0
    && off(t) <= Math.max(1, Math.abs(want.amount) * 0.25) && Math.abs(daysBetween(w.due, t.date)) <= 16)
    .sort((a, b) => off(a) - off(b) || b.date.localeCompare(a.date)).slice(0, 4);
}

/** What paying these does to the balances typed in: a payment made on the day its account was typed in, which that balance
 *  doesn't have (View.Since, not said to be in it), leaves it now. Any other day the transaction moves the balance by itself. */
export function movedBy(v: finance.View, plan: finance.Plan, added: finance.Transaction[]): Record<string, number> {
  const out: Record<string, number> = {}, left = (v.since || []).filter((s) => s.payment && !s.inBalance);
  for (const t of added) {
    const at = left.findIndex((s) => {
      const x = allPayments(plan).find((p) => p.id === s.payment);
      return !!x && (t.payment ? t.payment === x.id : !!t.to && t.to === x.card && t.account === accountOf(v, x));
    });
    if (at < 0) continue;
    left.splice(at, 1);
    const from = plan.accounts?.find((a) => a.id === t.account);
    for (const [id, sum] of [[t.account, t.amount], [t.to, -t.amount]] as const) {
      const a = id && plan.accounts?.find((q) => q.id === id);
      if (!a || (a.updated || plan.updated) !== t.date) continue;
      out[a.id] = (out[a.id] || 0) + (sum * (from ? rateOf(plan, from) : 1)) / rateOf(plan, a);
    }
  }
  return out;
}

/** The plan with each balance moved so: a debt goes down by what is paid into it, what has posted first, then what is pending. */
export function withMoved(plan: finance.Plan, by: Record<string, number>): finance.Plan {
  const r = (n: number) => Math.round(n * 100) / 100;
  return { ...plan, accounts: plan.accounts?.map((a) => {
    const sum = by[a.id] || 0;
    if (!sum) return a;
    if (!owed(a.kind)) return { ...a, balance: r(a.balance + sum) };
    const posted = Math.max(0, a.balance - sum), over = Math.max(0, sum - a.balance);
    return { ...a, balance: r(posted), pending: a.pending ? r(Math.max(0, a.pending - over)) : a.pending };
  }) };
}
