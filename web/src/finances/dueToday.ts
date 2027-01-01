// What falls due the day the balances are typed in: Update balances asks whether the bank has each already, and Taken as done asks the
// same after. Left unasked, a card paid that morning came out of a balance it had already left.
import { rateOf } from './model';

export interface DueToday {
  key: string;
  name: string;
  amount: number;
  /** A paycheck: taken to be in the balance, where a bill is taken to be still to come. */
  pay?: boolean;
  /** The card a payment pays off: it pays what that card is typed to owe. */
  card?: string;
  person?: string;
  payment?: string;
  /** Whether the balance has it already. */
  done: boolean;
}

/** Today's paychecks and bills through checking, as they stand: those already asked about (View.Since), then those still ahead today. */
export function dueToday(plan: finance.Plan, today: string, since: finance.Past[] = [], events: finance.Event[] = []): DueToday[] {
  const out: DueToday[] = [];
  const bill = (key: string, id: string, amount: number, done: boolean) => {
    const x = (plan.payments || []).find((p) => p.id === id);
    const card = (plan.accounts || []).find((a) => a.kind === 'card' && (a.id === x?.card || id === `card:${a.id}`));
    out.push({ key, name: x?.name || card?.name || id, amount, payment: id, card: card?.id, done });
  };
  const person = (id: string) => (plan.people || []).find((p) => p.id === id);
  for (const s of since) {
    // One said to be late counts today whatever its day.
    if ((s.date !== today && !s.waiting) || s.outside || (s.payment && s.in)) continue;
    if (s.person) out.push({ key: s.key, name: `${person(s.person)?.name || s.person}'s paycheck`, amount: s.amount, pay: true, person: s.person, done: !s.waiting });
    else if (s.payment) bill(s.key, s.payment, s.amount, !!s.inBalance);
  }
  const has = (key: string) => out.some((d) => d.key === key);
  for (const e of events) {
    for (const id of e.people || []) {
      const key = `pay:${id}:${today}`;
      if (!out.some((d) => d.person === id)) out.push({ key, name: `${person(id)?.name || id}'s paycheck`, amount: e.people!.length === 1 ? e.amount : person(id)?.net || 0, pay: true, person: id, done: true });
    }
    if (e.payment && e.amount < 0 && !has(`payment:${e.payment}:${today}`) && !out.some((d) => d.payment === e.payment)) bill(`payment:${e.payment}:${today}`, e.payment, -e.amount, false);
  }
  return out;
}

/** What one takes out of checking or puts in, in the plan's currency: a card's payment is what the card is typed to owe. */
export const amountOf = (d: DueToday, plan: finance.Plan, owes: (card: finance.Account) => number) => {
  const card = d.card && (plan.accounts || []).find((a) => a.id === d.card);
  return card ? Math.round(owes(card) * rateOf(plan, card) * 100) / 100 : d.amount;
};

/** Checking at the end of today: as typed, less what it doesn't have yet. */
export const tonight = (typed: number, due: DueToday[], plan: finance.Plan, owes: (card: finance.Account) => number) =>
  Math.round(due.reduce((t, d) => (d.done ? t : t + (d.pay ? 1 : -1) * amountOf(d, plan, owes)), typed) * 100) / 100;

/** The plan with each answer kept: a paycheck not in yet waits, a bill paid already is in the balance. */
export function answered(plan: finance.Plan, due: DueToday[], since: finance.Past[] = []): finance.Plan {
  const waiting = new Set(since.filter((s) => s.waiting).map((s) => s.key)), held = new Set(since.filter((s) => s.inBalance).map((s) => s.key));
  for (const d of due) {
    if (d.pay) { if (d.done) waiting.delete(d.key); else waiting.add(d.key); continue; }
    if (d.done) { waiting.delete(d.key); held.add(d.key); } else held.delete(d.key);
  }
  return { ...plan, waiting: waiting.size ? [...waiting] : undefined, inBalance: held.size ? [...held] : undefined, notYet: undefined };
}
