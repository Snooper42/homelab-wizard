// An account checked against its bank: what in Transactions explains a difference, and what puts it right.
import { dayShort, daysBetween, owed } from './money';
import { type Waiting, transactionOf } from './recurring';

/** One reading of a difference that accounts for all of it. */
export interface Why {
  key: string;
  /** What is off ("Costco, Oct 27, is in twice"), its amount, and the transactions it is about. */
  says: string; amount: number; about: finance.Transaction[];
  /** What a click does ("Remove one"); none when there is nothing to put right. */
  fix?: string;
  /** Transactions as they'd be. */
  ledger?: (all: finance.Transaction[]) => finance.Transaction[];
  /** The plan as it'd be: a payment assumed out that isn't yet. */
  plan?: (p: finance.Plan) => finance.Plan;
  /** The bank hasn't it yet: this much more than the bank says is kept as the balance. */
  coming?: number;
}

/** What is known beside the account: the view's days, and how a planned payment is written as a transaction. */
export interface Known { today: string; checking: string; since?: finance.Past[]; dues?: Record<string, string[]>; categories?: finance.Category[] }

const near = (x: number, y: number) => Math.abs(x - y) < 0.005;
const round = (x: number) => Math.round(x * 100) / 100;

/** Amounts a slip of the keys could have meant: two digits next to each other swapped, or the point a place out. */
export function slips(amount: number): number[] {
  const c = String(Math.round(Math.abs(amount) * 100)), out = new Set<number>();
  for (let i = 0; i + 1 < c.length; i++) {
    if (c[i] === c[i + 1] || (i === 0 && c[1] === '0')) continue;
    out.add(+(c.slice(0, i) + c[i + 1] + c[i] + c.slice(i + 2)) / 100);
  }
  if (+c % 10 === 0) out.add(+c / 1000);
  out.add(+c / 10);
  out.delete(+c / 100);
  return [...out].filter((x) => x >= 0.01);
}

/** What a transaction does to an account, signed as the account sees it: 0 for one that isn't on it. */
export const onAccount = (t: finance.Transaction, id: string) => (t.account === id ? t.amount : t.to === id ? -t.amount : 0);

/** The likeliest reasons an account's bank and its expected balance differ by diff (the bank's figure less what was
 *  expected, as money held: a card that owes more is a minus), the best first, three at most. */
export function whyOff(a: finance.Account, diff: number, plan: finance.Plan, ledger: finance.Ledger | null | undefined, k: Known): Why[] {
  diff = round(diff);
  if (near(diff, 0)) return [];
  const all = ledger?.transactions || [], typed = a.updated || plan.updated || k.today;
  const age = (t: finance.Transaction) => daysBetween(t.date, k.today);
  const mine = all.filter((t) => onAccount(t, a.id)).sort((x, y) => y.date.localeCompare(x.date));
  // Only what came after the balance was last typed moved the figure expected.
  const since = mine.filter((t) => t.date > typed && t.date <= k.today);
  const called = (t: finance.Transaction) => `${t.payee || (t.to ? 'A transfer' : t.category || 'One with no name')}, ${dayShort(t.date)},`;
  const out: Why[] = [], add = (w: Why) => { if (!out.some((o) => o.key === w.key || o.about.some((t) => w.about.some((q) => q.id === t.id)))) out.push(w); };
  const edit = (t: finance.Transaction, change: Partial<finance.Transaction>) => (list: finance.Transaction[]) => list.map((q) => (q.id === t.id ? { ...q, ...change } : q));

  // A card owes less, and checking (or savings) has a payment of just that, on nobody's account yet: it is the card's.
  if (a.kind === 'card' && diff > 0) for (const t of [...all].sort((x, y) => y.date.localeCompare(x.date))) {
    const from = plan.accounts?.find((q) => q.id === t.account);
    if (t.to || t.payment || t.splits?.length || !from || !['checking', 'savings'].includes(from.kind) || (from.currency || '') !== (a.currency || '') || age(t) < 0 || age(t) > 31 || !near(-t.amount, diff)) continue;
    add({ key: 'paid:' + t.id, says: `${called(t)} on ${from.name}, may have paid it`, amount: diff, about: [t], fix: 'It paid this card', ledger: edit(t, { to: a.id, category: undefined }) });
    break;
  }
  // In twice: the same payee and amount within three days, one of them not at the bank.
  for (const t of since) if (!t.payment && near(-onAccount(t, a.id), diff)) {
    const twin = mine.find((q) => q.id !== t.id && near(q.amount, t.amount) && (q.payee || '').toLowerCase() === (t.payee || '').toLowerCase() && Math.abs(daysBetween(q.date, t.date)) <= 3);
    // The one that came from the bank is the real one.
    const drop = twin?.bank || !t.bank ? t : undefined;
    if (twin && drop) add({ key: 'twice:' + [t.id, twin.id].sort()[0], says: `${called(t)} is in twice`, amount: t.amount, about: [t, twin], fix: 'Remove one', ledger: (list) => list.filter((q) => q.id !== drop.id) });
  }
  // Two digits swapped, or the point out by a place.
  for (const t of since) if (!t.bank && !t.splits?.length) {
    const s = onAccount(t, a.id), meant = slips(s).find((x) => near(Math.sign(s) * (x - Math.abs(s)), diff));
    if (meant) add({ key: 'slip:' + t.id, says: `${called(t)} may be`, amount: Math.sign(t.amount) * meant, about: [t], fix: 'Fix it', ledger: edit(t, { amount: Math.sign(t.amount) * meant }) });
  }
  // The wrong way round: out for in.
  for (const t of since) if (!t.bank && !t.splits?.length && near(-2 * onAccount(t, a.id), diff)) {
    add({ key: 'turned:' + t.id, says: `${called(t)} went the other way`, amount: -t.amount, about: [t], fix: 'Turn it around', ledger: edit(t, t.to ? { account: t.to, to: t.account } : { amount: -t.amount }) });
  }
  // A payment the plan took to have gone out (or come in), and the bank hasn't seen. The plan's amounts are in its own currency.
  if (!a.currency || a.currency === plan.currency) for (const p of k.since || []) {
    if (!p.payment || p.typed || p.waiting || p.inBalance) continue;
    const x = plan.payments?.find((q) => q.id === p.payment);
    if (!x) continue;
    const from = x.payer ? '' : x.from || k.checking, s = (from === a.id ? -p.amount : 0) + ((x.payer ? x.to || k.checking : x.to || x.card) === a.id ? p.amount : 0);
    if (s && near(-s, diff)) add({ key: 'waits:' + p.key, says: `${x.name}, due ${dayShort(p.date)}, isn’t at the bank`, amount: s, about: [], fix: 'Not yet', plan: (was) => ({ ...was, waiting: [...(was.waiting || []).filter((q) => q !== p.key), p.key] }) });
  }
  // Still on its way: one, or the last few together, within the week.
  const late = since.filter((t) => !t.bank && age(t) <= 7).slice(0, 8);
  for (const t of late) if (near(-onAccount(t, a.id), diff)) add({ key: 'way:' + t.id, says: `${called(t)} isn’t at the bank yet`, amount: t.amount, about: [t], fix: 'On its way', coming: onAccount(t, a.id) });
  if (!out.length) search: for (let i = 0; i < late.length; i++) for (let j = i + 1; j < late.length; j++) {
    const sum = onAccount(late[i], a.id) + onAccount(late[j], a.id);
    if (near(-sum, diff)) { add({ key: `way:${late[i].id}:${late[j].id}`, says: `${late[i].payee || 'One'} and ${late[j].payee || 'another'} aren’t at the bank yet`, amount: sum, about: [late[i], late[j]], fix: 'On their way', coming: sum }); break search; }
  }
  // Older than a week and still not there.
  for (const t of since) if (!t.payment && !t.bank && age(t) > 7 && near(-onAccount(t, a.id), diff)) add({ key: 'gone:' + t.id, says: `${called(t)} never reached the bank`, amount: t.amount, about: [t], fix: 'Remove it', ledger: (list) => list.filter((q) => q.id !== t.id) });
  // On another account, for exactly this much.
  for (const t of [...all].sort((x, y) => y.date.localeCompare(x.date))) if (!t.to && !t.bank && t.account !== a.id && t.date > typed && t.date <= k.today && near(t.amount, diff)) {
    const other = plan.accounts?.find((q) => q.id === t.account);
    if (other && (other.currency || '') === (a.currency || '')) add({ key: 'moved:' + t.id, says: `${called(t)} is on ${other.name}`, amount: t.amount, about: [t], fix: 'Move it here', ledger: edit(t, { account: a.id }) });
  }
  // A planned one that came early, or was never added.
  if (!a.currency || a.currency === plan.currency) for (const x of plan.payments || []) {
    if (x.card || !(x.amount > 0) || x.kind === 'spending') continue;
    const due = k.dues?.[x.id]?.find((d) => { const n = daysBetween(k.today, d); return n >= 0 && n <= 7 && !all.some((t) => t.payment === x.id && t.date === d); });
    if (!due) continue;
    const t = transactionOf({ plan, checking: k.checking, categories: k.categories } as unknown as finance.View, ledger, { payment: x.id, due } as Waiting);
    if (near(onAccount(t, a.id), diff)) add({ key: 'early:' + x.id, says: `${x.name}, due ${dayShort(due)}, came early`, amount: t.amount, about: [], fix: 'Add it', ledger: (list) => [...list, { ...t, date: k.today }] });
  }
  // Dated on or before the day the balance was last typed: taken to be in it then, and it wasn't.
  if (!out.length) for (const t of mine) if (t.date <= typed && daysBetween(t.date, typed) <= 7 && near(onAccount(t, a.id), diff)) { add({ key: 'before:' + t.id, says: `${called(t)} wasn’t in the last balance`, amount: t.amount, about: [t] }); break; }
  return out.slice(0, 3);
}

/** What a card is paid from: its planned payment's account, else checking. */
export const paidFrom = (card: finance.Account, plan: finance.Plan, checking: string): finance.Account | undefined => {
  const id = plan.payments?.find((x) => x.card === card.id)?.from || checking, from = plan.accounts?.find((a) => a.id === id);
  return from && (from.currency || '') === (card.currency || '') ? from : undefined;
};

/** A card paid off, as one transaction: out of the account that paid, into the card. */
export const cardPayment = (card: finance.Account, from: finance.Account, amount: number, date: string): finance.Transaction => ({ id: '', date, account: from.id, to: card.id, amount: -round(Math.abs(amount)), payee: `${card.name} payment` });

/** With nothing that explains it, the difference as a transaction of its own, so the months still add up. */
export const correction = (a: finance.Account, diff: number, today: string, payee = 'Balance correction'): finance.Transaction => ({ id: '', date: today, account: a.id, amount: round(diff), payee, note: 'To match the bank' });

/** The bank's figure less what was expected, as money held: a card that owes more is a minus. */
export const offBy = (a: finance.Account, bank: number, expected: number) => round(owed(a.kind) ? expected - bank : bank - expected);
