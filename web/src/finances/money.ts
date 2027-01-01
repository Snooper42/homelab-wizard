// Money and dates as the Finances screen writes them, and what it looks
// up in the plan by ID.
import { dayText } from '../format';

// The plan's currency (an ISO 4217 code), set as the screen draws.
let format = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' });
let code = 'USD';
/** Writes amounts in a currency from now on (USD when empty or unknown). */
export function setCurrency(c?: string) {
  const want = (c || 'USD').toUpperCase();
  if (want === code) return;
  try {
    format = new Intl.NumberFormat('en-US', { style: 'currency', currency: want });
    code = want;
  } catch { /* an unknown code: keep the last */ }
}
let hidden = false;
/** Writes every amount as "$•••" from now on (true), or as it is. */
export function setHidden(h: boolean) {
  hidden = !!h;
  // Hidden, nothing on the page tells either: no red or green, no bar filled to where it is (46-finances.css).
  if (typeof document !== 'undefined') document.documentElement.classList.toggle('amounts-hidden', hidden);
}
/** Whether amounts are hidden. */
export const amountsHidden = (): boolean => hidden;
const mask = (sign: string) => sign + '•••';
/** What make writes as if amounts showed, for the room it takes alone (ui/veil): never put on the page as it is. */
export function asShown<T>(make: () => T): T {
  const was = hidden;
  hidden = false;
  try { return make(); } finally { hidden = was; }
}
/** Words with a count or a share in them: its digits are dots while amounts are hidden, "••% of the spending". */
export const dotted = (s: string): string => (hidden ? s.replace(/[\d.,]*\d/g, (n) => (n.length > 1 ? '••' : '•')) : s);

/** The plan's currency, as set: "USD", "EUR". */
export const currencyCode = (): string => code;

// Formats for the other currencies an account may be kept in, made once each.
const others = new Map<string, Intl.NumberFormat>();
/** "€1,234.56" in an account's own currency; the plan's when none, or one this cannot write. */
export function moneyIn(n: number, currency?: string): string {
  const c = (currency || '').toUpperCase();
  if (!c || c === code) return money(n);
  if (hidden) return mask(signOf(c));
  let f = others.get(c);
  if (!f) {
    try { f = new Intl.NumberFormat('en-US', { style: 'currency', currency: c }); } catch { return money(n); }
    others.set(c, f);
  }
  return (n < -0.005 ? '−' : '') + f.format(Math.abs(n));
}

/** The sign of an account's own currency ("€"), the plan's when none. */
export function signOf(currency?: string): string {
  if (!currency || currency.toUpperCase() === code) return currencySign();
  try { return new Intl.NumberFormat('en-US', { style: 'currency', currency }).formatToParts(0).find((p) => p.type === 'currency')?.value || currency; } catch { return currencySign(); }
}

/** The currency's sign alone: "$", "€", "£", "CA$". */
export const currencySign = (): string => format.formatToParts(0).find((p) => p.type === 'currency')?.value || '$';

/** "$1,234.56"; "−$12.00" below nothing; "€1,234.56" in euros. */
export const money = (n: number): string => (hidden ? mask(currencySign()) : (n < -0.005 ? '−' : '') + format.format(Math.abs(n)));

/** Whole units: "$1,235", "−$12". */
export const whole = (n: number): string => (hidden ? mask(currencySign()) : (n <= -0.5 ? '−' : '') + currencySign() + Math.round(Math.abs(n)).toLocaleString('en-US'));

/** An axis label: "$750k", "$2.5k", "$1.2M", "−$250k", "$0". */
export function tick(n: number): string {
  if (hidden) return mask(currencySign());
  const a = Math.abs(n), sign = n <= -0.5 ? '−' : '';
  const trim = (x: number) => String(+x.toFixed(2));
  return sign + currencySign() + (a >= 1e6 ? `${trim(a / 1e6)}M` : a >= 1e3 ? `${trim(a / 1e3)}k` : String(Math.round(a)));
}

/** Short, for a list of totals or an axis: "$812", "$9.01k", "$428.5k", "$1.24M". */
export function compact(n: number): string {
  if (hidden) return mask(currencySign());
  const a = Math.abs(n), sign = n <= -0.5 ? '−' : '';
  const s = a >= 1e6 ? `${(a / 1e6).toFixed(2)}M` : a >= 1e4 ? `${(a / 1e3).toFixed(1)}k` : a >= 1e3 ? `${(a / 1e3).toFixed(2)}k` : String(Math.round(a));
  return sign + currencySign() + s;
}

export function parseAmount(typed: string): number {
  let t = String(typed ?? '').replace(/[\s\u00a0\u202f']/g, '').replace(/[^0-9.,\-−]/g, '').replace('−', '-');
  // A minus after the figure, as some banks' files write money out (12.30-): it is -12.30, not 1230.
  if (/\d-$/.test(t) && !t.startsWith('-')) t = '-' + t.slice(0, -1);
  const mark = t.search(/[.,]\d{1,2}$/);
  if (mark >= 0) t = t.slice(0, mark).replace(/[.,]/g, '') + '.' + t.slice(mark + 1);
  else t = t.replace(/[.,]/g, '');
  return t === '' || t === '-' ? NaN : parseFloat(t);
}

export function parseCount(typed: string): number {
  let t = String(typed ?? '').replace(/[\s\u00a0\u202f']/g, '').replace(/[^0-9.,\-−]/g, '').replace('−', '-');
  const dots = t.split('.').length - 1, commas = t.split(',').length - 1;
  if (dots && commas) {
    const mark = t.lastIndexOf('.') > t.lastIndexOf(',') ? '.' : ',';
    t = t.replace(mark === '.' ? /,/g : /\./g, '').replace(',', '.');
  } else if (dots > 1) t = t.replace(/\./g, '');
  else if (commas > 1 || /^-?\d{1,3},\d{3}$/.test(t)) t = t.replace(/,/g, '');
  else t = t.replace(',', '.');
  return t === '' || t === '-' || t === '.' ? NaN : parseFloat(t);
}

/** Rounded to the cent. */
export const cents = (n: number): number => Math.round(n * 100) / 100;

/** "+$12.00" or "−$12.00". */
export const signed = (n: number): string => (hidden ? money(n) : (n < -0.005 ? '−' : '+') + money(Math.abs(n)));

/** The dollars and the cents apart, to set the cents smaller: ["$1,234", ".56"] (no cents in yen). */
export function split(n: number): [string, string] {
  const s = money(n), i = s.lastIndexOf('.');
  return i < 0 ? [s, ''] : [s.slice(0, i), s.slice(i)];
}

/** A YYYY-MM-DD day at midnight here. */
export const parseDay = (s: string): Date => new Date(s + 'T00:00:00');

export const dayLong = (s: string): string => dayText(parseDay(s), { weekday: 'short', day: 'numeric', month: 'short' });

export const dayShort = (s: string): string => {
  let said = daysSaid.get(s);
  if (said === undefined) {
    said = dayText(parseDay(s), { day: 'numeric', month: 'short' });
    if (daysSaid.size >= 4000) daysSaid.clear();
    daysSaid.set(s, said);
  }
  return said;
};
/** The days said so far: a date's words cost the system far more than the rest of a transaction's row. */
const daysSaid = new Map<string, string>();

/** A month's name: "December". */
export const monthName = (s: string): string => dayText(parseDay(s), { month: 'long' });

/** Days from a to b, both YYYY-MM-DD. */
export const daysBetween = (a: string, b: string): number => Math.round((parseDay(b).getTime() - parseDay(a).getTime()) / 864e5);

/** A day as YYYY-MM-DD, here (not in UTC, as toISOString would). */
export const isoDay = (d: Date): string => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/** Today as YYYY-MM-DD, here. */
export const todayISO = (): string => isoDay(new Date());

/** Someone as paid on a day: the last pay change on or before it over the pay typed in, a gross left out kept from before (Go's Earner.On). */
export function payOn(e: finance.Earner, day: string): finance.Earner {
  let o = e;
  for (const c of e.changes || []) if (c.from <= day) o = { ...o, net: c.net, gross: c.gross || o.gross };
  return o;
}

/** "3 payments", "1 payment". */
export const plural = (n: number, word: string): string => `${n.toLocaleString('en-US')} ${word}${n === 1 ? '' : 's'}`;

/** "1st", "22nd". */
export const ordinal = (n: number): string => n + (n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th');

/** How often, in words: "Monthly on the 1st", "Every other Friday", "With each of Alex's paychecks". */
export function scheduleText(s: finance.Schedule, L?: Lookup): string {
  const base = scheduleBase(s, L);
  if (!base || !s?.until || s.every === 'once') return base;
  // One that ends: until its last day, or that it has.
  const year = s.until.slice(0, 4) !== todayISO().slice(0, 4) ? `, ${s.until.slice(0, 4)}` : '';
  return `${base} · ${s.until < todayISO() ? 'ended' : 'until'} ${dayShort(s.until)}${year}`;
}

function scheduleBase(s: finance.Schedule, L?: Lookup): string {
  if (s?.every === 'paycheck') {
    const who = L?.person[s.person]?.name;
    return who ? `With each of ${who}'s paychecks` : 'With each paycheck';
  }
  if (!s?.start) return '';
  const d = parseDay(s.start);
  const weekday = dayText(d, { weekday: 'long' });
  switch (s.every) {
    case 'once': return 'Once, ' + dayShort(s.start);
    case 'week': return 'Every ' + weekday;
    case '2 weeks': return 'Every other ' + weekday;
    case 'twice a month': return `The ${ordinal(d.getDate())} and ${ordinal(s.day2 || 15)}`;
    case 'month': return 'Monthly on the ' + ordinal(d.getDate());
    case '2 months': case '3 months': case '4 months': case '6 months': return `Every ${s.every} on the ${ordinal(d.getDate())}`;
    case 'year': return 'Yearly on ' + dayShort(s.start);
    case '2 years': return 'Every 2 years on ' + dayShort(s.start);
  }
  return s.every;
}

/** The rhythms that come less often than monthly. */
export const seldom = (every?: string) => ['2 months', '3 months', '4 months', '6 months', 'year', '2 years'].includes(every || '');

/** A rhythm in words: "monthly", "every 6 months". */
export const rhythmWords = (every: string): string =>
  ({ week: 'weekly', '2 weeks': 'every other week', 'twice a month': 'twice a month', month: 'monthly', year: 'yearly', paycheck: 'with each paycheck', once: 'once' } as Record<string, string>)[every] || (every && 'every ' + every);

export function perMonth(s: finance.Schedule, people?: finance.Earner[], checking?: string): number {
  // One that has ended comes no more: nothing a month.
  if (s?.until && s.until < todayISO()) return 0;
  if (s?.every === 'paycheck' && !s.person) return (people || []).filter((e) => !e.account || e.account === checking).reduce((t, e) => t + perMonth(e.schedule), 0);
  if (s?.every === 'paycheck') return perMonth((people || []).find((e) => e.id === s.person)?.schedule);
  return ({ week: 52 / 12, '2 weeks': 26 / 12, 'twice a month': 2, month: 1, '2 months': 1 / 2, '3 months': 1 / 3, '4 months': 1 / 4, '6 months': 1 / 6, year: 1 / 12, '2 years': 1 / 24 })[s?.every] || 0;
}

/** The plan's people, accounts, and payments by ID. */
export interface Lookup {
  person: Record<string, finance.Earner>;
  /** Each person's place, for their colour (person-0, person-1, …). */
  order: Record<string, number>;
  account: Record<string, finance.Account>;
  payment: Record<string, finance.Payment>;
}

export function lookup(p: finance.Plan): Lookup {
  const by = <T extends { id: string }>(list: T[]) => Object.fromEntries((list || []).map((x) => [x.id, x])) as Record<string, T>;
  return { person: by(p.people), order: Object.fromEntries((p.people || []).map((e, i) => [e.id, i % 4])), account: by(p.accounts), payment: by(allPayments(p)) };
}

/** A card paid off with each paycheck's payoff, by its ID ("card:visa"); its form is the card's. */
export const cardOf = (paymentId: string | undefined): string => (paymentId?.startsWith('card:') ? paymentId.slice(5) : '');

export function allPayments(p: finance.Plan, worked?: Record<string, number>): finance.Payment[] {
  const cards = (p.accounts || []).filter((a) => a.kind === 'card' && a.paidEach)
    .map((a): finance.Payment => ({ id: 'card:' + a.id, name: a.name, amount: a.spend || worked?.[a.id] || 0, kind: 'cards', institution: a.institution, card: a.id, schedule: { every: 'paycheck', start: '' } }));
  return [...(p.payments || []), ...cards];
}

/** Whether money into an account of this kind is kept, not spent: savings, an investment, retirement (finance.Saving). */
export const saving = (kind?: string): boolean => kind === 'savings' || kind === 'investment' || kind === 'retirement';

/** Whether an account kind is a debt (what it holds is owed). */
export const owed = (kind: string): boolean => kind === 'card' || kind === 'loan';

/** How often, in words: Once, 3 times. */
export const times = (n: number) => (n === 1 ? 'Once' : `${n} times`);
