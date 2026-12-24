import { ordered } from '../parts/ordered';
import { rateOf, todayOf } from './today';
import { allPayments, isoDay, type Lookup, owed, parseDay, payOn, perMonth, saving } from './money';

/** A month of pay, and what it pays: spent, kept (savings, an investment, retirement), and left. */
export interface Month {
  in: number;
  spent: number;
  saved: number;
  left: number;
  /** A 401(k) and the like, kept before the take-home pay. */
  viaPay: number;
  /** What is spent, by the payment's kind (home, cards, …), largest first. */
  byKind: { kind: string; amount: number }[];
  /** Money from someone outside the household (a share of the mortgage), each a month: in In too. */
  others: { name: string; payer: string; amount: number }[];
  /** Each payment that is spent, and what it comes to a month. */
  list: { payment: finance.Payment; amount: number }[];
}

export function month(v: finance.View, L: Lookup): Month {
  const people = (v.plan.people || []).map((e) => payOn(e, v.today));
  // A card paid off with each paycheck is a payment here, its spending counted once: there, not as each bill on it.
  const payments = allPayments(v.plan, v.cardSpend);
  const income = people.reduce((t, e) => t + e.net * perMonth(e.schedule), 0);
  const kept = (id?: string) => saving(L.account[id || '']?.kind);
  const onCard = (x: finance.Payment) => L.account[x.from || '']?.kind === 'card';
  const fromPay = payments.filter((x) => !x.payer && (!x.from || x.from === v.checking || onCard(x)) && !(x.to && x.to === v.checking));
  const each = (x: finance.Payment) => x.amount * perMonth(x.schedule, people, v.checking);
  const fromOthers = payments.filter((x) => x.payer);
  const others = fromOthers.map((x) => ({ name: x.name, payer: x.payer!, amount: each(x) }));
  const spentList = fromPay.filter((x) => !kept(x.to));
  const spent = spentList.reduce((t, x) => t + each(x), 0);
  const saved = [...fromPay, ...fromOthers].filter((x) => kept(x.to)).reduce((t, x) => t + each(x), 0);
  const viaPay = people.reduce((t, e) => t + (e.deductions || []).filter((d) => kept(d.account)).reduce((u, d) => u + d.amount, 0) * perMonth(e.schedule), 0);
  const kinds: Record<string, number> = {};
  for (const x of spentList) kinds[x.kind || 'other'] = (kinds[x.kind || 'other'] || 0) + each(x);
  const byKind = Object.entries(kinds).map(([kind, amount]) => ({ kind, amount })).filter((k) => k.amount > 0.005).sort((a, b) => b.amount - a.amount);
  const all = income + others.reduce((t, o) => t + o.amount, 0);
  return { in: all, spent, saved, left: all - spent - saved, viaPay, byKind, others, list: spentList.map((payment) => ({ payment, amount: each(payment) })) };
}

/** A payment kind as people say it. */
export const kindName = (kind: string): string => ({ home: 'Home', utilities: 'Utilities', car: 'Car', subscriptions: 'Subscriptions', loans: 'Loans', cards: 'Cards', spending: 'Spending', savings: 'Saving', other: 'Other' })[kind] || kind;

export function inHome(plan: finance.Plan, txs: finance.Transaction[]): finance.Transaction[] {
  if (!plan.rates || !Object.keys(plan.rates).length) return txs;
  const rate = new Map((plan.accounts || []).map((a) => [a.id, rateOf(plan, a)]));
  const r2 = (n: number) => Math.round(n * 100) / 100;
  return txs.map((t) => {
    const r = rate.get(t.account) || 1;
    return r === 1 ? t : { ...t, amount: r2(t.amount * r), splits: t.splits?.map((sp) => ({ ...sp, amount: r2(sp.amount * r) })) };
  });
}

/** The category a payment into a loan is spent under: the mortgage's, the car's, or Loans. */
function loanCategory(v: finance.View, t: finance.Transaction): string {
  if (t.category) return t.category;
  const kinds = [(v.plan.payments || []).find((x) => x.id === t.payment)?.kind, (v.plan.accounts || []).find((a) => a.loan === t.to)?.kind, (v.plan.payments || []).find((x) => x.to === t.to)?.kind];
  const kind = kinds.find((k) => k === 'home' || k === 'car');
  const named = (name: string) => (v.categories || []).find((c) => c.name.toLowerCase() === name)?.name;
  return (kind === 'home' ? named('mortgage or rent') || named('home') : kind === 'car' ? named('car') : undefined) || named('loans') || 'Loans';
}

/** The transactions as what was spent: in the plan's currency, and a payment into a loan (the mortgage, the car) spent rather than moved,
 *  as the plan counts it. A card paid off stays moved: what was bought on it is the spending. */
export function asSpent(v: finance.View, txs: finance.Transaction[]): finance.Transaction[] {
  const loans = new Set((v.plan.accounts || []).filter((a) => a.kind === 'loan').map((a) => a.id));
  return inHome(v.plan, txs).map((t) => (t.to && loans.has(t.to) && !loans.has(t.account) ? { ...t, to: undefined, category: loanCategory(v, t) } : t));
}

/** Its worth today: what is there as a plus, what is owed as a minus. */
export const worthOf = (v: finance.View, a: finance.Account): number => (owed(a.kind) ? -todayOf(v, a) : todayOf(v, a));

/** The groups accounts are shown in, in order; each keeps its colour (--cat-N). */
export const groups: { key: string; name: string; kinds: string[]; color: number }[] = [
  { key: 'cash', name: 'Cash', kinds: ['checking', 'savings'], color: 1 },
  { key: 'cards', name: 'Credit cards', kinds: ['card'], color: 8 },
  // A brokerage, a Roth or traditional IRA, and a 401(k) are all Investments.
  { key: 'investments', name: 'Investments', kinds: ['investment', 'retirement'], color: 2 },
  { key: 'property', name: 'Home & car', kinds: ['home', 'car'], color: 4 },
  { key: 'collectibles', name: 'Collection', kinds: ['collectible'], color: 5 },
  { key: 'other', name: 'Other', kinds: ['other'], color: 6 },
  { key: 'loans', name: 'Loans', kinds: ['loan'], color: 7 },
];

/** A kind's own name in the plan's accountOrder, beside the accounts' IDs. */
export const groupKey = (key: string) => 'group:' + key;

/** Each group with accounts in it, in the household's order (Arrange, on Accounts): its accounts and their worth together. */
export function grouped(v: finance.View): { key: string; name: string; color: number; accounts: finance.Account[]; total: number }[] {
  const accounts = v.plan.accounts || [];
  const order = v.plan.accountOrder || [];
  return ordered(groups, (g) => groupKey(g.key), order).map((g) => {
    const list = ordered(accounts.filter((a) => g.kinds.includes(a.kind)), (a) => a.id, order);
    return { key: g.key, name: g.name, color: g.color, accounts: list, total: list.reduce((t, a) => t + worthOf(v, a), 0) };
  }).filter((g) => g.accounts.length);
}

/** Net worth today: what is there less what is owed. */
export const netWorth = (v: finance.View): number => (v.plan.accounts || []).reduce((t, a) => t + worthOf(v, a), 0);

/** An account's balance on a day, in the plan's currency: its last kept on or before it; before its first, that one; with none kept, today's. */
function balanceOn(v: finance.View, a: finance.Account, day: string): number {
  // Before the first balance typed in, worked back from it (Track from): its month's end, in the plan's currency.
  const back = v.worthBack?.find((b) => b.account === a.id)?.ends?.[day];
  if (back !== undefined) return owed(a.kind) ? -back : back;
  const h = a.history || [];
  let at: number | undefined;
  for (const p of h) if (p.date <= day) at = p.amount;
  // Kept in the account's own currency: in the plan's at its rate.
  const kept = at ?? h[0]?.amount;
  return kept !== undefined ? kept * rateOf(v.plan, a) : todayOf(v, a);
}

export function balanceAfter(acct: finance.Account, all: finance.Transaction[], day: string): number {
  // What a transaction did to the account: money out of it, or a transfer into it; a card or loan owes the more for a charge.
  const effect = (t: finance.Transaction) => (t.account === acct.id ? t.amount : t.to === acct.id ? -t.amount : 0) * (owed(acct.kind) ? -1 : 1);
  const at = acct.updated!;
  return all.reduce((n, t) => n + (day < at ? (t.date > day && t.date <= at ? -effect(t) : 0) : (t.date > at && t.date <= day ? effect(t) : 0)), acct.balance);
}

/** The day `n` days before an ISO day. */
export const daysBack = (day: string, n: number): string => {
  const d = new Date(+day.slice(0, 4), +day.slice(5, 7) - 1, +day.slice(8, 10) - n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

export function balanceSeries(v: finance.View, a: finance.Account, all: finance.Transaction[], days: number): { steps: string[]; values: number[]; runs: boolean } {
  const runs = runsFrom(a) && all.some((t) => t.account === a.id || t.to === a.id);
  const steps = Array.from({ length: days + 1 }, (_, i) => daysBack(v.today, days - i));
  return { steps, runs, values: steps.map((d) => (runs ? balanceAfter(a, all, d) : Math.abs(worthOn(v, a, d)))) };
}

/** Whether an account's balance can be worked through its transactions: typed in on a day, and not a thing whose worth none moves. */
export const runsFrom = (acct: finance.Account | undefined): boolean => !!acct?.updated && !['home', 'car', 'collectible'].includes(acct.kind);

/** An account's worth on a day (a plus, or a minus for what is owed), as balanceOn reads it. */
export const worthOn = (v: finance.View, a: finance.Account, day: string): number => (owed(a.kind) ? -balanceOn(v, a, day) : balanceOn(v, a, day));

/** A cash or card balance typed in this many days ago is worth another look (its account says Update). */
export const weekOld = 7;
/** Whether an account asks for its balance again: what is spent from, a week old; never an investment, a home or a collection. */
export const wantsUpdate = (v: finance.View, a: finance.Account): boolean => {
  const day = a.updated || (a.history || []).at(-1)?.date;
  return ['checking', 'savings', 'card'].includes(a.kind) && !!day && Math.round((Date.parse(v.today) - Date.parse(day)) / 86400000) >= weekOld;
};

/** The first day any balance was kept, or today. */
export const firstKept = (v: finance.View): string => (v.plan.accounts || []).flatMap((a) => (a.history || []).map((p) => p.date)).sort()[0] || v.today;

/** How far back net worth goes: Track from, worked back to it before the first balance kept, or after that balance, from it; else the first balance kept. */
export const worthStart = (v: finance.View): string => {
  const first = v.worthEstimated?.length ? v.worthEstimated[0].date : firstKept(v);
  return v.plan.trackFrom && v.plan.trackFrom > first ? v.plan.trackFrom : first;
};

/** Net worth at a month's end, split into what is owned (by group) and what is owed. */
export interface WorthMonth {
  /** The month's last day (YYYY-MM-DD), or today for this month. */
  date: string;
  /** Read forward from the paychecks and bills, not typed in. */
  ahead: boolean;
  /** Worked back before the first balance typed in (Track from), not typed in. */
  estimated?: boolean;
  /** What is owned, by group key (cash, investments, property, other). */
  owned: Record<string, number>;
  owes: number;
  /** Of what is owed, the loans against a home or car (the account's loan): its equity is its worth less them. */
  secured: number;
  net: number;
}

export function worthByMonth(v: finance.View, back = 3, ahead = 3): WorthMonth[] {
  const accounts = v.plan.accounts || [];
  const groupOf = (kind: string) => groups.find((g) => g.kinds.includes(kind))?.key || 'other';
  const against = new Set(accounts.filter((a) => groupOf(a.kind) === 'property' && a.loan).map((a) => a.loan));
  const split = (value: (a: finance.Account) => number) => {
    const owned: Record<string, number> = {};
    let owes = 0, secured = 0;
    for (const a of accounts) {
      const n = value(a);
      if (owed(a.kind)) { owes += n; if (against.has(a.id)) secured += n; }
      else owned[groupOf(a.kind)] = (owned[groupOf(a.kind)] || 0) + n;
    }
    const net = Object.values(owned).reduce((t, n) => t + n, 0) - owes;
    return { owned, owes, secured, net };
  };
  const out: WorthMonth[] = [];
  const today = parseDay(v.today);
  for (let i = back; i >= 1; i--) {
    const end = isoDay(new Date(today.getFullYear(), today.getMonth() - i + 1, 0));
    out.push({ date: end, ahead: false, estimated: end < firstKept(v) && !!v.worthEstimated?.length, ...split((a) => balanceOn(v, a, end)) });
  }
  out.push({ date: v.today, ahead: false, ...split((a) => todayOf(v, a)) });
  for (let i = 1; i <= ahead; i++) {
    const end = isoDay(new Date(today.getFullYear(), today.getMonth() + i + 1, 0));
    // Only as far as the paychecks read ahead reach: past them a month would repeat the last one's balances.
    if (!v.periods.some((q) => q.last >= end)) break;
    const p = [...v.periods].reverse().find((q) => q.last <= end && q.accounts);
    if (!p) break;
    out.push({ date: end, ahead: true, ...split((a) => p.accounts[a.id] ?? todayOf(v, a)) });
  }
  return out;
}

/** Checking at the end of each day for the next n days, with what happened on each. */
export const checkingDays = (v: finance.View, n = 31): finance.Day[] => (v.days || []).slice(0, n);

/** Left after a paycheck's bills (what it brings in less what it pays), for each paycheck ahead. */
export const surplus = (p: finance.Period): number => p.in - p.out;

/** How fast a car loses value, by how it holds it: its first year's share, then each year's (internal/finance's carClasses). */
const carClasses: Record<string, [number, number]> = { '': [0.2, 0.12], holds: [0.12, 0.08], fast: [0.25, 0.16] };

/** A car's share of its price, years after it was bought: never below a tenth (internal/finance's carFactor). */
export function carFactor(holds: string | undefined, years: number): number {
  const [first, later] = carClasses[holds || ''] || carClasses[''];
  const f = years <= 0 ? 1 : years < 1 ? 1 - first * years : (1 - first) * Math.pow(1 - later, years - 1);
  return Math.max(f, 0.1);
}

/** What a car is worth on a day from its price alone; undefined with no purchase. */
export function carFromPrice(a: Pick<finance.Account, 'bought' | 'boughtOn' | 'holds'>, day: string): number | undefined {
  if (!a.bought || !a.boughtOn || !/^\d{4}-\d{2}-\d{2}$/.test(a.boughtOn)) return undefined;
  const years = (parseDay(day).getTime() - parseDay(a.boughtOn).getTime()) / 864e5 / 365.25;
  return Math.round(a.bought * carFactor(a.holds, years) * 100) / 100;
}

/** A pay period before now: from a payday the computer kept (View.before) to the day before the next, read from the ledger. */
export interface PastPeriod { start: string; last: string; pay: finance.Payday }

/** The pay periods before now, the newest first: the last runs to the day before now's starts. */
export function pastPeriods(v: finance.View): PastPeriod[] {
  const nowStart = v.periods[0]?.start || v.today;
  const before = (s: string) => { const d = parseDay(s); d.setDate(d.getDate() - 1); return isoDay(d); };
  return (v.before || []).map((pay, k, all) => ({ start: pay.date, last: before(k === 0 ? nowStart : all[k - 1].date), pay }));
}

/** A calendar month for the Dashboard's period bar, by month: before this one read from the ledger, this one so far and then the plan, after it the plan. */
export interface MonthPeriod { start: string; last: string; when: 'past' | 'now' | 'ahead' }

/** How many months before this one the bar steps back to. */
export const monthsBack = 6;

/** The months the bar steps through, oldest first: monthsBack before this one, this one, and the months the plan's days reach (View.days). */
export function monthPeriods(v: finance.View): { months: MonthPeriod[]; now: number } {
  const today = parseDay(v.today);
  const reach = (v.days || []).at(-1)?.date || v.today;
  const months: MonthPeriod[] = [];
  for (let k = -monthsBack; ; k++) {
    const first = new Date(today.getFullYear(), today.getMonth() + k, 1);
    const start = isoDay(first);
    if (k > 0 && start > reach) break;
    const last = isoDay(new Date(first.getFullYear(), first.getMonth() + 1, 0));
    months.push({ start, last, when: k < 0 ? 'past' : k === 0 ? 'now' : 'ahead' });
  }
  return { months, now: monthsBack };
}

export function counted<T extends { date: string }>(v: finance.View, txs: T[]): T[] {
  const from = v.plan.trackFrom;
  return from ? txs.filter((t) => t.date >= from) : txs;
}

/** A month (YYYY-MM) a chart draws: none before Track from's. */
export const tracked = (v: finance.View, month: string) => !v.plan.trackFrom || month >= v.plan.trackFrom.slice(0, 7);

/** A planned payment's kinds, and what each is called: a transaction that pays one is filed under it until it had a category. */
export const kindNames: [string, string][] = [['home', 'Home'], ['utilities', 'Utilities'], ['car', 'Car'], ['subscriptions', 'Subscriptions'], ['loans', 'Loans'], ['cards', 'Cards'], ['spending', 'Spending'], ['savings', 'Saving'], ['other', 'Other']];

export { rateOf, todayOf };
