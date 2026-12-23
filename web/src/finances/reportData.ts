import { dayShort, isoDay, monthName, parseDay } from './money';

export interface Range { key: string; label: string; from: string; to: string }

/** The ranges Reports offers, from today. */
export function ranges(today: string, first: string): Range[] {
  const d = parseDay(today);
  const month = (n: number) => isoDay(new Date(d.getFullYear(), d.getMonth() + n, 1));
  const end = (n: number) => isoDay(new Date(d.getFullYear(), d.getMonth() + n + 1, 0));
  return [
    { key: 'month', label: 'This month', from: month(0), to: end(0) },
    { key: 'last', label: 'Last month', from: month(-1), to: end(-1) },
    { key: 'three', label: '3 months', from: month(-2), to: end(0) },
    { key: 'year', label: 'This year', from: `${d.getFullYear()}-01-01`, to: `${d.getFullYear()}-12-31` },
    { key: 'before', label: 'Last year', from: `${d.getFullYear() - 1}-01-01`, to: `${d.getFullYear() - 1}-12-31` },
    { key: 'all', label: 'All', from: first < month(0) ? first : month(0), to: end(0) },
  ];
}

/** The stretch before one, the same length, to set it against: a month's is the month before, a year's the year before,
 *  days typed the same number of days. One still going is read to today and set against the same days before. None for
 *  All, nor when the transactions don't go back that far (a ledger begun in its first week does). */
export function stretchBefore(r: Range, today: string, first: string): { now: Range; then: Range; name: string } | null {
  if (r.key === 'all' || r.from > today) return null;
  const from = parseDay(r.from), going = r.to > today;
  const back = (d: Date, months: number) => { const end = new Date(d.getFullYear(), d.getMonth() - months + 1, 0); return isoDay(new Date(end.getFullYear(), end.getMonth(), Math.min(d.getDate(), end.getDate()))); };
  const now = { ...r, to: going ? today : r.to };
  const months = { month: 1, last: 1, three: 3, year: 12, before: 12 }[r.key];
  let then: Range, name: string;
  if (months) {
    // A whole stretch is set against a whole one: February's end against January's 31st.
    then = { key: '', label: '', from: back(from, months), to: going ? back(parseDay(today), months) : isoDay(new Date(from.getFullYear(), from.getMonth(), 0)) };
    name = r.key === 'three' ? 'the 3 months before' : months === 12 ? then.from.slice(0, 4) : monthName(then.from);
  } else {
    const days = Math.round((Date.parse(now.to) - Date.parse(r.from)) / 864e5) + 1;
    then = { key: '', label: '', from: isoDay(new Date(from.getFullYear(), from.getMonth(), from.getDate() - days)), to: isoDay(new Date(from.getFullYear(), from.getMonth(), from.getDate() - 1)) };
    name = days === 1 ? 'the day before' : `the ${days} days before`;
  }
  return first <= isoDay(new Date(parseDay(then.from).getTime() + 7 * 864e5)) ? { now, then, name } : null;
}

export interface Change { name: string; now: number; then: number }

/** What changed most between two stretches, by group: the largest differences first, small ones left out. */
export function changes(txs: finance.Transaction[], cats: finance.Category[], now: Range, then: Range, n = 5): Change[] {
  const a = byCategory(txs, cats, now), b = byCategory(txs, cats, then);
  const at = (l: Group[], name: string) => l.find((g) => g.name === name)?.amount || 0;
  return [...new Set([...a, ...b].map((g) => g.name))].map((name) => ({ name, now: at(a, name), then: at(b, name) }))
    .filter((c) => Math.abs(c.now - c.then) >= 10).sort((x, y) => Math.abs(y.now - y.then) - Math.abs(x.now - x.then)).slice(0, n);
}

/** What net worth went from and to over a stretch: null with no point at or before its start. */
export function worthOver(points: finance.Point[], r: Range): { from: number; to: number } | null {
  const upTo = (day: string) => points.filter((p) => p.date <= day).at(-1);
  const start = upTo(r.from), end = upTo(r.to);
  return start && end && end.date > start.date ? { from: start.amount, to: end.amount } : null;
}

const inRange = (t: finance.Transaction, r: Range) => t.date >= r.from && t.date <= r.to;

/** Each part a transaction spends in a category: money out a plus, a refund a minus; money in to an income category, nothing. */
function parts(t: finance.Transaction, income: Set<string>): { category: string; amount: number }[] {
  if (t.to) return [];
  const list = t.splits?.length ? t.splits.map((s) => ({ category: s.category, amount: s.amount })) : [{ category: t.category || 'No category', amount: t.amount }];
  return list.filter((p) => !(p.amount > 0 && income.has(p.category.toLowerCase()))).map((p) => ({ category: p.category, amount: -p.amount }));
}

/** The income categories (and their groups' own), by name in lower case. */
function incomeOf(cats: finance.Category[]): Set<string> {
  const top = new Set(cats.filter((c) => c.income && !c.parent).map((c) => c.name.toLowerCase()));
  return new Set(cats.filter((c) => c.income || top.has((c.parent || '').toLowerCase())).map((c) => c.name.toLowerCase()));
}

export interface Group { name: string; amount: number; children: { name: string; amount: number }[] }

/** Spending in a range by group, each with its own categories under it, largest first; nothing spent, left out. */
export function byCategory(txs: finance.Transaction[], cats: finance.Category[], r: Range): Group[] {
  const income = incomeOf(cats);
  const parent = new Map(cats.map((c) => [c.name.toLowerCase(), c.parent || '']));
  const name = new Map(cats.map((c) => [c.name.toLowerCase(), c.name]));
  const groups = new Map<string, Group>();
  for (const t of txs) {
    if (!inRange(t, r)) continue;
    for (const p of parts(t, income)) {
      const key = p.category.toLowerCase();
      const g = parent.get(key) || name.get(key) || p.category;
      const top = groups.get(g) || { name: g, amount: 0, children: [] };
      top.amount += p.amount;
      if (parent.get(key)) {
        const child = top.children.find((c) => c.name.toLowerCase() === key) || (top.children.push({ name: name.get(key) || p.category, amount: 0 }), top.children.at(-1)!);
        child.amount += p.amount;
      }
      groups.set(g, top);
    }
  }
  const round = (n: number) => Math.round(n * 100) / 100;
  return [...groups.values()].map((g) => ({ ...g, amount: round(g.amount), children: g.children.map((c) => ({ ...c, amount: round(c.amount) })).filter((c) => Math.abs(c.amount) >= 0.005).sort((a, b) => b.amount - a.amount) }))
    .filter((g) => g.amount >= 0.005).sort((a, b) => b.amount - a.amount);
}

export interface Pace { /** Spent by the end of each day this month, to today. */ now: number[]; /** Last month's, held level to this month's end where it is shorter. */ then: number[]; /** Last month's first and last day. */ before: string; beforeEnd: string }

/** Spending added up day by day, this month's and last month's; null without spending in a last month the ledger holds whole. */
export function spendingPace(txs: finance.Transaction[], cats: finance.Category[], today: string): Pace | null {
  const income = incomeOf(cats), y = +today.slice(0, 4), m = +today.slice(5, 7);
  const daysIn = (yy: number, mm: number) => new Date(Date.UTC(yy, mm, 0)).getUTCDate();
  const py = m === 1 ? y - 1 : y, pm = m === 1 ? 12 : m - 1, prev = `${py}-${String(pm).padStart(2, '0')}`;
  const first = txs.reduce((a, t) => (t.date < a ? t.date : a), today);
  const days = Math.max(daysIn(y, m), daysIn(py, pm));
  const run = (month: string, n: number) => {
    const by = new Array<number>(n).fill(0);
    for (const t of txs) if (t.date.startsWith(month) && +t.date.slice(8) <= n) by[+t.date.slice(8) - 1] += parts(t, income).reduce((a, p) => a + p.amount, 0);
    let sum = 0;
    return by.map((d) => Math.round((sum += d) * 100) / 100);
  };
  const then = run(prev, days);
  if (first > prev + '-01' || then[days - 1] < 0.5) return null;
  return { now: run(today.slice(0, 7), +today.slice(8, 10)), then, before: prev + '-01', beforeEnd: `${prev}-${daysIn(py, pm)}` };
}

export interface Month { month: string; label: string; in: number; out: number }

/** Money in and out each month of a range, outside transfers. */
export function byMonth(txs: finance.Transaction[], r: Range): Month[] {
  const out: Month[] = [];
  for (let d = parseDay(r.from.slice(0, 7) + '-01'); isoDay(d) <= r.to; d = new Date(d.getFullYear(), d.getMonth() + 1, 1)) {
    const m = isoDay(d).slice(0, 7);
    const list = txs.filter((t) => !t.to && t.date.startsWith(m));
    out.push({ month: m, label: monthName(m + '-01').slice(0, 3), in: list.filter((t) => t.amount > 0).reduce((s, t) => s + t.amount, 0), out: -list.filter((t) => t.amount < 0).reduce((s, t) => s + t.amount, 0) });
  }
  return out;
}

export interface Payee { payee: string; amount: number; count: number }

/** Where the money went, by payee, in a range: largest first, the first n. */
export function topPayees(txs: finance.Transaction[], r: Range, n = 5): Payee[] {
  const by = new Map<string, Payee>();
  for (const t of txs) {
    if (t.to || t.amount >= 0 || !inRange(t, r) || !t.payee) continue;
    const key = t.payee.toLowerCase();
    const p = by.get(key) || { payee: t.payee, amount: 0, count: 0 };
    p.amount -= t.amount;
    p.count++;
    by.set(key, p);
  }
  return [...by.values()].sort((a, b) => b.amount - a.amount).slice(0, n);
}

export interface Highlight { what: string; name: string; sub?: string; amount: number; q?: string; month?: string }

/** What stood out over a year, outside the planned bills: where most went, the place gone to most, the biggest purchase
 *  and the dearest month. None without a few of each to choose from. */
export function highlights(txs: finance.Transaction[], r: Range): Highlight[] {
  const bought = txs.filter((t) => !t.to && !t.payment && t.amount < 0 && t.payee && inRange(t, r));
  if (bought.length < 12) return [];
  const places = topPayees(bought, r, Infinity), most = places[0];
  const often = [...places].sort((a, b) => b.count - a.count || b.amount - a.amount)[0];
  const top = bought.reduce((a, b) => (b.amount < a.amount ? b : a));
  const months = new Map<string, number>();
  for (const t of txs) if (!t.to && t.amount < 0 && inRange(t, r)) months.set(t.date.slice(0, 7), (months.get(t.date.slice(0, 7)) || 0) - t.amount);
  const dear = [...months].sort((a, b) => b[1] - a[1])[0];
  return [
    { what: 'Most spent at', name: most.payee, sub: most.count > 1 ? `${most.count} times` : undefined, amount: most.amount, q: most.payee },
    ...(often.count > 2 && often.payee !== most.payee ? [{ what: 'Most visited', name: often.payee, sub: `${often.count} times`, amount: often.amount, q: often.payee }] : []),
    { what: 'Biggest purchase', name: top.payee!, sub: dayShort(top.date), amount: -top.amount, q: top.payee },
    ...(months.size > 2 ? [{ what: 'Most expensive month', name: monthName(dear[0] + '-01'), amount: dear[1], month: dear[0] }] : []),
  ];
}

/** Money in and out in a range, outside transfers. */
export function totals(txs: finance.Transaction[], r: Range): { in: number; out: number } {
  const list = txs.filter((t) => !t.to && inRange(t, r));
  return { in: list.filter((t) => t.amount > 0).reduce((s, t) => s + t.amount, 0), out: -list.filter((t) => t.amount < 0).reduce((s, t) => s + t.amount, 0) };
}

export interface Tagged { tag: string; amount: number; count: number }

/** Spending in a range by tag, largest first: money out less refunds, a split counted whole; transfers and income left out. */
export function byTag(txs: finance.Transaction[], cats: finance.Category[], r: Range): Tagged[] {
  const income = incomeOf(cats);
  const by = new Map<string, Tagged>();
  for (const t of txs) {
    if (!t.tags?.length || !inRange(t, r)) continue;
    const spent = parts(t, income).reduce((s, p) => s + p.amount, 0);
    if (Math.abs(spent) < 0.005) continue;
    for (const tag of t.tags) {
      const x = by.get(tag) || { tag, amount: 0, count: 0 };
      x.amount += spent;
      x.count++;
      by.set(tag, x);
    }
  }
  return [...by.values()].map((x) => ({ ...x, amount: Math.round(x.amount * 100) / 100 })).filter((x) => x.amount >= 0.005).sort((a, b) => b.amount - a.amount);
}

/** Every tag in the ledger, in order. */
export const tagsOf = (txs: finance.Transaction[]): string[] => [...new Set(txs.flatMap((t) => t.tags || []))].sort();

/** The tags a year's taxes are gathered by, and how each reads. */
export const taxTags: [tag: string, name: string][] = [['tax', 'Tax-deductible'], ['hsa', 'HSA'], ['fsa', 'FSA']];
const taxTag = (tag: string) => (/^tax([- ]|$)/.test(tag) ? 'tax' : tag);
export const isTaxed = (t: finance.Transaction) => !!t.tags?.some((x) => taxTags.some(([k]) => k === taxTag(x)));

export interface TaxLine { tag: string; name: string; amount: number; count: number }

/** A year's tagged for taxes, by tag: what was paid less what came back. One tagged two ways is in both. */
export function taxYear(txs: finance.Transaction[], year: string): TaxLine[] {
  return taxTags.map(([tag, name]) => {
    const of = txs.filter((t) => t.date.startsWith(year + '-') && !t.to && t.tags?.some((x) => taxTag(x) === tag));
    return { tag, name, count: of.length, amount: Math.round(of.reduce((s, t) => s - t.amount, 0) * 100) / 100 };
  }).filter((x) => x.count);
}

/** The years with anything tagged for taxes, the latest first. */
export const taxYears = (txs: finance.Transaction[]): string[] => [...new Set(txs.filter((t) => isTaxed(t) && !t.to).map((t) => t.date.slice(0, 4)))].sort().reverse();

/** A cell of a CSV: quoted when it holds a comma, quote, or line break; text a spreadsheet would run as a formula starts with an apostrophe. */
function cell(s: string): string {
  if (/^[=+\-@\t\r]/.test(s)) s = "'" + s;
  return /[",\r\n;]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

export function toCsv(txs: finance.Transaction[], r: Range, account: (id: string) => string, currency?: (id: string) => string): string {
  const rows = [['Date', 'Account', 'Payee', 'Category', 'Amount', 'Note', 'Tags', 'Transfer to', ...(currency ? ['Currency'] : [])]];
  for (const t of txs) {
    if (!inRange(t, r)) continue;
    const parts = t.splits?.length ? t.splits : [{ category: t.category || '', amount: t.amount }];
    for (const p of parts) rows.push([t.date, account(t.account), t.payee || '', p.category, p.amount.toFixed(2), t.note || '', (t.tags || []).join(', '), t.to ? account(t.to) : '', ...(currency ? [currency(t.account)] : [])]);
  }
  // The amount is a number, its minus a minus: never a formula's.
  return rows.map((row) => row.map((c, i) => (i === 4 ? c : cell(c))).join(',')).join('\r\n') + '\r\n';
}

/** An export's file name: the stretch's days, and its tag. */
export const csvName = (r: Range, tag = ''): string => `finances-${r.from}-to-${r.to}${tag ? '-' + tag.replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '').toLowerCase() : ''}.csv`;

export interface Trend { month: string; label: string; amount: number }

/** A group's spending (its own categories' with it) each of the n months to today's, oldest first. */
export function categoryTrend(txs: finance.Transaction[], cats: finance.Category[], group: string, today: string, n = 12): Trend[] {
  const d = parseDay(today);
  const out: Trend[] = [];
  for (let k = n - 1; k >= 0; k--) {
    const first = new Date(d.getFullYear(), d.getMonth() - k, 1);
    const r = { key: '', label: '', from: isoDay(first), to: isoDay(new Date(first.getFullYear(), first.getMonth() + 1, 0)) };
    const g = byCategory(txs, cats, r).find((x) => x.name.toLowerCase() === group.toLowerCase());
    out.push({ month: r.from.slice(0, 7), label: monthName(r.from).slice(0, 3), amount: g?.amount || 0 });
  }
  return out;
}

/** The twelve months to today's, as a range. */
export function twelveMonths(today: string): Range {
  const d = parseDay(today);
  return { key: 'twelve', label: 'The last 12 months', from: isoDay(new Date(d.getFullYear(), d.getMonth() - 11, 1)), to: isoDay(new Date(d.getFullYear(), d.getMonth() + 1, 0)) };
}

export function yearOnYear(txs: finance.Transaction[], cats: finance.Category[], group: string, today: string): { now: number; then: number | null } {
  const d = parseDay(today);
  const spent = (from: Date, to: Date) => byCategory(txs, cats, { key: '', label: '', from: isoDay(from), to: isoDay(to) }).find((g) => g.name.toLowerCase() === group.toLowerCase())?.amount || 0;
  const start = new Date(d.getFullYear() - 1, d.getMonth(), 1);
  // The same day a year before, or the month's last when it has fewer days (Feb 29).
  const end = new Date(d.getFullYear() - 1, d.getMonth(), Math.min(d.getDate(), new Date(d.getFullYear() - 1, d.getMonth() + 1, 0).getDate()));
  return { now: spent(new Date(d.getFullYear(), d.getMonth(), 1), d), then: txs.some((t) => t.date <= isoDay(end)) ? spent(start, end) : null };
}
