import { alreadyIn, csvRows, daysFirst, pairDays, readDay } from './importData';
import { parseAmount, parseDay } from './money';
import { cleanPayee } from './payees';

/** A row of a file that holds every account (Monarch's, Mint's or YNAB's export): with the account's name, its category, notes and tags. */
export interface MoveRow { date: string; amount: number; payee: string; raw?: string; category?: string; note?: string; account: string; tags: string[] }

/** One of the file's accounts: how many rows, and its first and last days. */
export interface MoveAccount { name: string; rows: number; from: string; to: string }

/** A category that is a move between accounts, not spending. */
const isMove = (c?: string) => /^(transfers?|credit card payments?|internal transfer|transfer\s*:.*)$/i.test((c || '').trim());

/** The rows of a file whose Account column names more than one account; null for any other, which is one bank's. */
export function moveRows(text: string): MoveRow[] | null {
  const all = csvRows(text), head = (all[0] || []).map((h) => h.toLowerCase().trim());
  const at = (...names: string[]) => { for (const n of names) { const i = head.indexOf(n); if (i >= 0) return i; } return -1; };
  const col = { date: at('date'), account: at('account', 'account name'), payee: at('merchant', 'payee', 'description', 'name'), raw: at('original statement', 'original description'), category: at('category'),
    note: at('notes', 'memo', 'note'), amount: at('amount'), out: at('outflow'), in: at('inflow'), way: at('transaction type'), tags: at('tags', 'labels') };
  if (col.date < 0 || col.account < 0 || col.payee < 0 || (col.amount < 0 && (col.out < 0 || col.in < 0))) return null;
  const body = all.slice(1), dayFirst = daysFirst(body.map((r) => r[col.date] || ''));
  const cell = (r: string[], i: number) => (i >= 0 ? (r[i] || '').trim() : '');
  const sum = (s: string) => parseAmount(s) || 0;
  const rows: MoveRow[] = [];
  for (const r of body) {
    let amount = col.amount >= 0 ? sum(cell(r, col.amount)) : sum(cell(r, col.in)) - sum(cell(r, col.out));
    // Mint writes every amount as a plus, and beside it which way it went.
    if (/^(debit|credit)$/i.test(cell(r, col.way))) amount = Math.abs(amount) * (/^debit$/i.test(cell(r, col.way)) ? -1 : 1);
    amount = Math.round(amount * 100) / 100;
    const date = readDay(cell(r, col.date), dayFirst), account = cell(r, col.account);
    if (!date || !amount || !account) continue;
    const category = cell(r, col.category), said = cell(r, col.raw), payee = cell(r, col.payee) || cleanPayee(said);
    rows.push({ date, amount, account, payee, raw: said && said.toLowerCase() !== payee.toLowerCase() ? said : undefined, note: cell(r, col.note) || undefined,
      category: category && !/^(uncategorized|uncategorised)$/i.test(category) ? category : undefined, tags: [...new Set(cell(r, col.tags).split(/[,;]/).map((t) => t.trim().toLowerCase()).filter(Boolean))] });
  }
  return new Set(rows.map((r) => r.account)).size > 1 ? rows : null;
}

/** The file's accounts, the ones with most in them first. */
export function moveAccounts(rows: MoveRow[]): MoveAccount[] {
  const by = new Map<string, MoveAccount>();
  for (const r of rows) {
    const a = by.get(r.account) || { name: r.account, rows: 0, from: r.date, to: r.date };
    by.set(r.account, { name: a.name, rows: a.rows + 1, from: r.date < a.from ? r.date : a.from, to: r.date > a.to ? r.date : a.to });
  }
  return [...by.values()].sort((a, b) => b.rows - a.rows);
}

/** Which of the household's accounts a name in the file is: the same name, or every word of the shorter one in the other, for one account only. */
export function accountNamed(name: string, accounts: finance.Account[]): string {
  const words = (s: string) => s.toLowerCase().replace(/[^a-z0-9 ]/g, ' ').split(/\s+/).filter(Boolean);
  const same = accounts.find((a) => a.name.trim().toLowerCase() === name.trim().toLowerCase());
  if (same) return same.id;
  const theirs = words(name);
  const near = accounts.filter((a) => { const [few, many] = [theirs, words(a.name)].sort((x, y) => x.length - y.length); return few.length > 1 && few.every((w) => many.includes(w)); });
  return near.length === 1 ? near[0].id : '';
}

/** What kind of account a name reads as. */
export const kindNamed = (name: string): string => (/\b(401|403|ira|roth|retirement|pension)/i.test(name) ? 'retirement' : /brokerage|invest|stock|crypto/i.test(name) ? 'investment' : /mortgage|loan/i.test(name) ? 'loan'
  : /saving|money market|\bcd\b/i.test(name) ? 'savings' : /card|visa|amex|mastercard|credit|sapphire|freedom|platinum|rewards/i.test(name) ? 'card' : 'checking');

/** What the file brings in: the transactions, how many were in already, how many moves were joined from their two halves, and categories the plan hasn't. */
export interface Move { add: finance.Transaction[]; known: number; joined: number; categories: finance.Category[] }

/** The file's rows as the ledger keeps them, each in the account its name was given (into; none, left out). What has a
 *  category was looked over where it came from: only what has none waits to be reviewed. */
export function moveIn(rows: MoveRow[], into: Record<string, string>, have: finance.Transaction[], categories: finance.Category[]): Move {
  const on = new Map<string, { row: MoveRow; to: string }[]>();
  for (const row of rows) if (into[row.account]) { const k = into[row.account] + ' ' + row.date; on.set(k, [...(on.get(k) || []), { row, to: into[row.account] }]); }
  const dayNo = (s: string) => Math.round(parseDay(s).getTime() / 864e5);
  // The transfers in already, by where they went and how much: their arriving half may be days after the one kept.
  const arrived = new Map<string, finance.Transaction[]>();
  for (const q of have) if (q.to) { const k = `${q.to} ${-q.amount}`; arrived.set(k, [...(arrived.get(k) || []), q]); }
  const days = new Map<string, finance.Transaction[]>();
  for (const q of have) { const k = q.account + ' ' + q.date; days.set(k, [...(days.get(k) || []), q]); }
  const names = new Map(categories.map((c) => [c.name.toLowerCase(), c.name])), made = new Map<string, { name: string; in: number; out: number }>();
  const add: finance.Transaction[] = [];
  let known = 0;
  for (const [k, list] of on) {
    const account = list[0].to, there = (days.get(k) || []).map((q) => ({ ...q, to: undefined }));
    const is = alreadyIn(list.map(({ row }) => row), account, there);
    list.forEach(({ row }, i) => {
      const came = arrived.get(`${account} ${row.amount}`) || [], at = came.findIndex((q) => Math.abs(dayNo(q.date) - dayNo(row.date)) <= pairDays);
      if (!is.has(i) && at >= 0) { came.splice(at, 1); known++; return; }
      if (is.has(i)) { known++; return; }
      const move = isMove(row.category), named = row.category && !move ? names.get(row.category.toLowerCase()) || made.get(row.category.toLowerCase())?.name || row.category : undefined;
      if (named && !names.has(named.toLowerCase())) { const m = made.get(named.toLowerCase()) || { name: named, in: 0, out: 0 }; m[row.amount > 0 ? 'in' : 'out']++; made.set(named.toLowerCase(), m); }
      add.push({ id: '', date: row.date, account, amount: row.amount, payee: row.payee || undefined, category: named, note: [row.note, row.raw && (row.note ? `(${row.raw})` : row.raw)].filter(Boolean).join(' ') || undefined,
        tags: row.tags.length ? row.tags : undefined, review: named ? undefined : true });
    });
  }
  // A move's two halves, one row on each account: one transaction out of the one into the other, as the app keeps it.
  const moves = new Set(rows.filter((r) => isMove(r.category)).map((r) => `${r.date} ${r.amount}`));
  const half = (t: finance.Transaction) => !t.category && moves.has(`${t.date} ${t.amount}`);
  const ins = new Map<number, finance.Transaction[]>(), gone = new Set<finance.Transaction>();
  for (const t of add) if (t.amount > 0 && half(t)) ins.set(t.amount, [...(ins.get(t.amount) || []), t]);
  let joined = 0;
  const out = add.map((t) => {
    if (t.amount > 0 || !half(t)) return t;
    const other = (ins.get(-t.amount) || []).filter((q) => !gone.has(q) && q.account !== t.account && Math.abs(dayNo(q.date) - dayNo(t.date)) <= pairDays)
      .sort((a, b) => Math.abs(dayNo(a.date) - dayNo(t.date)) - Math.abs(dayNo(b.date) - dayNo(t.date)))[0];
    if (!other) return t;
    gone.add(other); joined++;
    return { ...t, to: other.account, review: undefined };
  });
  return { add: out.filter((t) => !gone.has(t)).sort((a, b) => a.date.localeCompare(b.date)), known, joined,
    categories: [...made.values()].map((m) => ({ name: m.name, income: m.in > m.out || undefined })) };
}
