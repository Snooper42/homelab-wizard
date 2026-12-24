import { isoDay, parseAmount } from './money';
import { cleanPayee } from './payees';

/** A row of a bank's file, read: its day, amount (money in a plus), payee, and the bank's own ID when it gives one. */
export interface Imported { date: string; amount: number; payee: string; memo?: string; id?: string; /** The town a file's City/State column names for the row (American Express's), to take off its payee. */ town?: string; /** What the file's Category column calls the row ("Restaurant-Restaurant", "Food & Drink"): a guess at its category when nothing better says. */ kind?: string }

/** A CSV's text as rows of cells: commas or semicolons, quotes, and "" inside them. */
export function csvRows(text: string): string[][] {
  const first = text.split(/\r?\n/, 1)[0] || '';
  const sep = (first.match(/;/g) || []).length > (first.match(/,/g) || []).length ? ';' : first.includes('\t') && !first.includes(',') ? '\t' : ',';
  const rows: string[][] = [];
  let row: string[] = [], cell = '', quoted = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === '"' && text[i + 1] === '"') { cell += '"'; i++; } else if (c === '"') quoted = false; else cell += c;
    } else if (c === '"') quoted = true;
    else if (c === sep) { row.push(cell); cell = ''; }
    else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++;
      row.push(cell); cell = '';
      if (row.some((x) => x.trim())) rows.push(row);
      row = [];
    } else cell += c;
  }
  row.push(cell);
  if (row.some((x) => x.trim())) rows.push(row);
  return rows.map((r) => r.map((x) => x.trim()));
}

/** A CSV's rows from its header on: a bank's summary above it (Bank of America's checking file opens with its balances,
 *  then a blank line, then Date,Description,Amount) is left out. The header is the first row naming a day and an amount;
 *  with none, the first row. */
export function csvTable(text: string): string[][] {
  const rows = csvRows(text);
  const at = rows.slice(0, 30).findIndex((r) => { const c = guessColumns(r); return c.date >= 0 && (c.amount >= 0 || c.debit >= 0 || c.credit >= 0); });
  if (at > 0) return rows.slice(at);
  // No header at all (Wells Fargo's: "10/02/2026","-12.30","*","","CORNER BAKERY"): its first row is a transaction, so a
  // header goes above it, by what each column holds, the day's and the first amount's named.
  if (at < 0 && rows.length && isRow(rows[0])) {
    const width = Math.max(...rows.map((r) => r.length));
    const body = rows.slice(0, 30);
    const all = (i: number, ok: (c: string) => boolean) => { const cells = cellsOf(body, i); return cells.length > 0 && cells.length === body.length && cells.every(ok); };
    const date = [...Array(width).keys()].find((i) => all(i, (c) => !!readDay(c)));
    const amount = [...Array(width).keys()].find((i) => i !== date && all(i, isAmount));
    if (date !== undefined && amount !== undefined) return [[...Array(width).keys()].map((i) => (i === date ? 'Date' : i === amount ? 'Amount' : '')), ...rows];
  }
  return rows;
}

/** A cell that is an amount of money: digits, with cents. */
const isAmount = (c: string) => /^[-+(]?[$€£]?\d[\d,.]*[.,]\d{2}\)?-?$/.test(c.trim());

/** A row that is a transaction rather than a header: a day in it, and an amount. */
const isRow = (r: string[]) => r.some((c) => !!readDay(c)) && r.some((c) => isAmount(c));

/** Which column holds what: indexes into a row, -1 for none. Debit and credit are a bank's two money columns. */
export interface Columns { date: number; amount: number; debit: number; credit: number; payee: number; memo: number; town?: number; kind?: number }

export function guessColumns(header: string[], body: string[][] = []): Columns {
  const lower = header.map((h) => h.toLowerCase());
  const find = (...words: string[]) => { for (const w of words) { const i = lower.findIndex((h) => h.includes(w)); if (i >= 0) return i; } return -1; };
  const col: Columns = {
    date: find('date', 'posted', 'day', 'datum'),
    amount: find('amount', 'value', 'betrag'),
    debit: find('debit', 'withdrawal', 'money out', 'paid out'),
    credit: find('credit', 'deposit', 'money in', 'paid in'),
    payee: find('payee', 'description', 'name', 'merchant', 'details', 'empfänger', 'beschreibung'),
    memo: find('memo', 'note', 'reference'),
    town: find('city'),
    kind: find('category'),
  };
  if (body.length && !namesIn(body, col.payee)) {
    const taken = new Set([col.date, col.amount, col.debit, col.credit, col.memo, col.town, col.kind]);
    const better = header.map((_, i) => i).filter((i) => !taken.has(i) && namesIn(body, i))
      .sort((a, b) => kinds(body, b) - kinds(body, a))[0];
    if (better !== undefined) col.payee = better;
  }
  return col;
}

/** The cells of a column with something in them. */
const cellsOf = (body: string[][], i: number) => body.map((r) => (r[i] || '').trim()).filter(Boolean);

/** How many different words a column holds. */
const kinds = (body: string[][], i: number) => new Set(cellsOf(body, i).map((c) => c.toLowerCase())).size;

/** Whether a column holds names: some cell that is not which way the money went, a figure, or a day. */
const namesIn = (body: string[][], i: number) => i >= 0 && cellsOf(body, i).some((c) => !wayOnly(c) && !/^[-+()$€£\d.,\s/:]+$/.test(c));

export function readDay(s: string, dayFirst = false): string {
  s = s.trim();
  let m = s.match(/^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})/) || s.match(/^(20\d{2})(\d{2})(\d{2})$/);
  if (m) return ymd(+m[1], +m[2], +m[3]);
  m = s.match(/^(\d{1,2})([/.-])(\d{1,2})\2(\d{2,4})/);
  if (m) {
    const year = m[4].length === 2 ? 2000 + +m[4] : +m[4];
    const [mo, d] = m[2] === '.' || dayFirst ? [+m[3], +m[1]] : [+m[1], +m[3]];
    return ymd(year, mo, d);
  }
  // Written out (Oct 29, 2026), with its year: the browser's own reading took -12.30 for Dec 30, 2001.
  if (!/[a-z]{3}/i.test(s) || !/\b\d{4}\b/.test(s)) return '';
  const t = Date.parse(s);
  return isNaN(t) ? '' : isoDay(new Date(t));
}

// A day that is on the calendar: 02/31 is none.
const ymd = (y: number, m: number, d: number) => (m >= 1 && m <= 12 && d >= 1 && d <= new Date(Date.UTC(y, m, 0)).getUTCDate() ? `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}` : '');

/** Whether a file's days read as day first (a 13th or later in the first place, or dots): 30/10/2026 is. */
export function daysFirst(cells: string[]): boolean {
  return cells.some((c) => /^\d{1,2}\./.test(c) || (/^(\d{1,2})\//.exec(c) && +/^(\d{1,2})\//.exec(c)![1] > 12));
}

export function fromCsv(rows: string[][], col: Columns): Imported[] {
  const body = rows.slice(1);
  const dayFirst = daysFirst(body.map((r) => r[col.date] || ''));
  const money = (s: string | undefined) => { const n = parseAmount((s || '').replace(/[()]/g, (p) => (p === '(' ? '-' : ''))); return isNaN(n) ? 0 : n; };
  const out: Imported[] = [];
  for (const r of body) {
    const date = readDay(r[col.date] || '', dayFirst);
    const amount = col.amount >= 0 ? money(r[col.amount]) : money(r[col.credit]) - Math.abs(money(r[col.debit]));
    if (!date || !amount) continue;
    out.push({ date, amount: Math.round(amount * 100) / 100, payee: (r[col.payee] || '').trim(), memo: col.memo >= 0 ? r[col.memo] || undefined : undefined, town: (col.town ?? -1) >= 0 ? r[col.town!] || undefined : undefined, kind: (col.kind ?? -1) >= 0 ? r[col.kind!]?.trim() || undefined : undefined });
  }
  return out;
}

export function chargesPlus(rows: Imported[]): boolean {
  const n = rows.filter((t) => t.amount).length;
  return n >= 3 && rows.filter((t) => t.amount > 0).length > n / 2;
}

/** An OFX or QFX statement's transactions: each STMTTRN's day, amount, name (or memo), and the bank's FITID. */
export function fromOfx(text: string): Imported[] {
  const out: Imported[] = [];
  for (const block of text.split(/<STMTTRN>/i).slice(1)) {
    const tag = (name: string) => block.match(new RegExp(`<${name}>([^<\\r\\n]*)`, 'i'))?.[1].trim() || '';
    const d = tag('DTPOSTED');
    // Read as a CSV's are: some banks write the cents after a comma (-12,30).
    const amount = parseAmount(tag('TRNAMT'));
    if (!/^\d{8}/.test(d) || isNaN(amount)) continue;
    out.push({ date: `${d.slice(0, 4)}-${d.slice(4, 6)}-${d.slice(6, 8)}`, amount: Math.round(amount * 100) / 100, payee: (tag('NAME') || tag('MEMO')).replace(/\s+/g, ' '), memo: tag('NAME') && tag('MEMO') ? tag('MEMO') : undefined, id: tag('FITID') || undefined });
  }
  return out;
}

/** A payee that is only a bank's word for which way the money went: CREDIT, DEBIT (Chase's Details column, read as the payee before). */
export const wayOnly = (payee?: string): boolean => /^(credit|debit|dr|cr|withdrawal|deposit)$/i.test((payee || '').trim());

export function wayOnlyFixes(found: Imported[], account: string, ledger: finance.Transaction[]): Map<number, string> {
  const out = new Map<number, string>(), used = new Set<string>();
  found.forEach((t, i) => {
    if (!t.payee || wayOnly(t.payee)) return;
    const q = ledger.find((q) => !used.has(q.id) && q.account === account && !q.to && q.date === t.date && Math.abs(q.amount - t.amount) < 0.005 && wayOnly(q.payee));
    if (q) { used.add(q.id); out.set(i, q.id); }
  });
  return out;
}

export function renameFixes(found: (Imported & { raw?: string })[], account: string, ledger: finance.Transaction[], skip: Map<number, string>): Map<number, string> {
  const out = new Map<number, string>(), used = new Set(skip.values());
  const words = (x: string) => x.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim().split(' ').filter(Boolean);
  found.forEach((t, i) => {
    if (skip.has(i) || !t.payee || !t.raw) return;
    const raw = new Set(words(t.raw));
    const q = ledger.find((q) => !used.has(q.id) && q.account === account && !q.to && q.date === t.date && Math.abs(q.amount - t.amount) < 0.005
      && !!q.payee && q.payee.toLowerCase() !== t.payee!.toLowerCase() && (q.note || '').includes(t.raw!) && words(q.payee).every((w) => raw.has(w)));
    if (q) { used.add(q.id); out.set(i, q.id); }
  });
  return out;
}

/** The bank's wording an import kept in a note: the whole note, or the part in brackets after a memo ("memo (WORDING)"). */
export const wordingOf = (note: string): string => note.match(/\(([^()]+)\)\s*$/)?.[1] || note;

export function renameMemory(ledger: finance.Transaction[], clean: (raw: string) => string): Map<string, string> {
  const out = new Map<string, string>();
  const words = (x: string) => x.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim().split(' ').filter(Boolean);
  for (const q of ledger) {
    if (!q.payee || !q.note || q.to) continue;
    const said = wordingOf(q.note), from = clean(said);
    if (!from || from.toLowerCase() === q.payee.toLowerCase() || from.toLowerCase() === said.toLowerCase()) continue;
    const raw = new Set(words(said));
    if (!words(q.payee).every((w) => raw.has(w))) out.set(from.toLowerCase(), q.payee);
  }
  return out;
}

/** Whether a rule is for a payee: its name in any capitals, or for a "starts with" rule, a name starting with its words. */
export function ruleMatches(r: Pick<finance.Rule, 'match' | 'prefix'>, name: string | undefined): boolean {
  const want = (name || '').trim().toLowerCase(), m = r.match.trim().toLowerCase();
  return !!m && (want === m || (!!r.prefix && want.startsWith(m + ' ')));
}

/** Every rule of the plan. Those for some amounts, one account, or with a tag are kept apart (Plan.NarrowRules says why). */
export const allRules = (plan: finance.Plan): finance.Rule[] => [...(plan.rules || []), ...(plan.narrowRules || [])];

/** How much narrower than its name a rule is. */
export const ruleLimits = (r: finance.Rule): number => [r.min, r.max, r.account].filter(Boolean).length;

/** The plan with these rules, each kept where it belongs. */
export function withRules(plan: finance.Plan, rules: finance.Rule[]): finance.Plan {
  const apart = (r: finance.Rule) => ruleLimits(r) > 0 || !!r.tag;
  const plain = rules.filter((r) => !apart(r)), narrow = rules.filter(apart);
  return { ...plan, rules: plain.length ? plain : undefined, narrowRules: narrow.length ? narrow : undefined };
}

/** Whether a rule's amounts and account are the transaction's: how much it was, in or out. */
const ruleHolds = (r: finance.Rule, t: { amount: number; account: string }): boolean => {
  const size = Math.round(Math.abs(t.amount) * 100) / 100;
  return size >= (r.min || 0) && (!r.max || size <= r.max) && (!r.account || r.account === t.account);
};

/** The words of a bank's name for a payee that are the name given it, read without case or marks: "Macys" of "Macys
 * Springfield Mall 12" for Macy's. Nothing when it doesn't start so, or is all of it. */
export function startOf(name: string, bank: string): string {
  const bare = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
  const want = bare(name), words = bank.trim().split(/\s+/);
  if (!want) return '';
  for (let i = 1, had = ''; i < words.length; i++) {
    had += bare(words[i - 1]);
    if (had === want) return words.slice(0, i).join(' ');
  }
  return '';
}

/** The rule for a payee as it comes in: one for its name first, else the longest start; of two alike, the narrower. finance.RuleFor is the same. */
export function ruleFor(rules: finance.Rule[] | undefined, t: { payee?: string; amount: number; account: string }): finance.Rule | undefined {
  if (!(t.payee || '').trim()) return undefined;
  const long = (r: finance.Rule) => (r.prefix ? r.match.trim().length : Infinity);
  let best: finance.Rule | undefined;
  for (const r of rules || []) {
    if (!ruleMatches(r, t.payee) || !ruleHolds(r, t)) continue;
    if (!best || long(r) > long(best) || (long(r) === long(best) && ruleLimits(r) > ruleLimits(best))) best = r;
  }
  return best;
}

/** What a rule makes of a transaction: its name, category (a split one keeps its own) and tag; itself when nothing changes. */
export function ruled(t: finance.Transaction, r: finance.Rule): finance.Transaction {
  const category = t.splits?.length ? t.category : r.category || t.category, payee = r.payee || t.payee;
  const tags = r.tag && !t.tags?.includes(r.tag) ? [...(t.tags || []), r.tag] : t.tags;
  return category === t.category && payee === t.payee && tags === t.tags ? t : { ...t, payee, category, tags };
}

/** One already in by the bank's wording kept in its note, on the account, day, and amount: whatever it was renamed since. */
export function noted(t: Imported & { raw?: string }, account: string, ledger: finance.Transaction[]): boolean {
  return ledger.some((q) => notedAs(t, account, q));
}

const notedAs = (t: Imported & { raw?: string }, account: string, q: finance.Transaction): boolean => {
  const said = t.raw || t.payee;
  return !!said && q.account === account && !q.to && q.date === t.date && Math.abs(q.amount - t.amount) < 0.005 && (q.note || '').includes(said);
};

/** Whether a file's text is an OFX or QFX statement rather than a CSV. */
export const isOfx = (text: string): boolean => /<OFX>|OFXHEADER/i.test(text.slice(0, 2000));

export function already(t: Imported, account: string, ledger: finance.Transaction[]): boolean {
  return ledger.some((q) => byBank(t, account, q) || sameAs(t, account, q));
}

const byBank = (t: Imported, account: string, q: finance.Transaction): boolean => !!t.id && ((q.account === account && q.bank === t.id) || (q.to === account && q.toBank === t.id));
const sameAs = (t: Imported, account: string, q: finance.Transaction): boolean => (q.account === account || q.to === account)
  && (q.date === t.date || (q.to === account && Math.abs(dayNo(q.date) - dayNo(t.date)) <= pairDays))
  && Math.abs((q.to === account ? -q.amount : q.amount) - t.amount) < 0.005
  && (!q.payee || !t.payee || alike(q.payee, t.payee) || (q.to === account && !!q.toBank));

/** Which of a file's rows are in the ledger already: each transaction there is one row, so a second coffee the same day, at
 *  the same shop and amount, comes in beside the first instead of being taken for it. By the bank's ID first, then by
 *  day, amount and payee (or the bank's wording), then by that wording kept in a note. */
export function alreadyIn(rows: (Imported & { raw?: string })[], account: string, ledger: finance.Transaction[]): Set<number> {
  const used = new Set<finance.Transaction>(), out = new Set<number>();
  const take = (i: number, ok: (q: finance.Transaction) => boolean) => {
    if (out.has(i)) return;
    const q = ledger.find((x) => !used.has(x) && ok(x));
    if (q) { used.add(q); out.add(i); }
  };
  rows.forEach((t, i) => take(i, (q) => byBank(t, account, q)));
  rows.forEach((t, i) => take(i, (q) => sameAs(t, account, q) || (!!t.raw && sameAs({ ...t, payee: t.raw }, account, q))));
  rows.forEach((t, i) => take(i, (q) => notedAs(t, account, q)));
  return out;
}

/** How far apart the two halves of a transfer may be: money leaves one account and lands in another a few days on. */
export const pairDays = 3;

/** A transfer's two halves as two rows: money out of one account, the same into another. */
export interface Pair { out: finance.Transaction; in: finance.Transaction }

export function pairs(txs: finance.Transaction[]): Pair[] {
  const free = (t: finance.Transaction) => !t.to && !t.payment && !t.apart && !t.splits?.length;
  const outs = txs.filter((t) => free(t) && t.amount < 0), ins = txs.filter((t) => free(t) && t.amount > 0);
  const all: (Pair & { gap: number })[] = [];
  // By amount, to the cent: years of purchases against years of deposits is too many to try each with each.
  const cents = (n: number) => Math.round(Math.abs(n) * 100);
  const byAmount = new Map<number, finance.Transaction[]>();
  for (const i of ins) { const k = cents(i.amount), had = byAmount.get(k); if (had) had.push(i); else byAmount.set(k, [i]); }
  for (const o of outs) for (const i of byAmount.get(cents(o.amount)) || []) {
    const gap = dayNo(i.date) - dayNo(o.date);
    if (i.account !== o.account && Math.abs(i.amount + o.amount) < 0.005 && Math.abs(gap) <= pairDays) all.push({ out: o, in: i, gap: Math.abs(gap) });
  }
  const used = new Set<string>(), out: Pair[] = [];
  for (const p of all.sort((a, b) => a.gap - b.gap || a.out.date.localeCompare(b.out.date))) {
    if (used.has(p.out.id) || used.has(p.in.id)) continue;
    used.add(p.out.id); used.add(p.in.id);
    out.push({ out: p.out, in: p.in });
  }
  return out.sort((a, b) => b.out.date.localeCompare(a.out.date));
}

/** Two halves as one transfer: the leaving half's day and payee, into the other's account, its bank ID kept. */
export function joined(p: Pair): finance.Transaction {
  return { ...p.out, to: p.in.account, toBank: p.in.bank, payee: p.out.payee || p.in.payee, note: p.out.note || p.in.note, category: undefined, institution: undefined, notPlanned: undefined };
}

/** The words of a payee that say who it is: three letters or more, no store numbers. */
const named = (s: string): string[] => s.toLowerCase().replace(/[^a-z\s]/g, ' ').split(/\s+/).filter((w) => w.length >= 3 && !['the', 'and', 'inc', 'llc', 'payment', 'purchase', 'card', 'debit', 'pos'].includes(w));

/** Two payees for the same: the same words, or one of them in the other ("Trader Joe's" and "TRADER JOE'S STORE 552", "Roth IRA" and "TRANSFER TO ROTH"). */
export function alike(a: string, b: string): boolean {
  const x = named(a), y = new Set(named(b));
  return a.toLowerCase() === b.toLowerCase() || x.some((w) => y.has(w));
}

/** How far a row may be from a payment's day and still pay it: early or late by two weeks (finance's matchWindow). */
export const matchDays = 16;

/** How far a row's amount may be from a payment's and still be it: a tenth either way. */
const near = 0.1;

/** A bill that changes each time (marked so, or a utility: electric, water, gas) may be off its planned amount by up to two fifths. */
const tolerance = (x: finance.Payment): number => (x.estimate || x.kind === 'utilities' ? 0.4 : near);

const dayNo = (s: string) => Math.round(Date.parse(s + 'T00:00:00Z') / 86400000);

/** A planned payment a row of a bank's file pays, and the day of it. */
export interface Planned { payment: string; due: string }

export function plannedFor(t: Imported, account: string, payments: finance.Payment[], dues: Record<string, string[]>, checking: string, taken: Set<string>, same: (payee: string, x: finance.Payment) => boolean): Planned | undefined {
  if (!t.amount || !t.payee) return undefined;
  const paid = Math.abs(t.amount);
  let best: (Planned & { gap: number; off: number }) | undefined, tie = false;
  // Money out pays a bill out of this account; money in is from someone outside, by their name or the payment's.
  const fits = (x: finance.Payment) => (x.payer
    ? t.amount > 0 && (x.to || checking) === account && (same(t.payee!, x) || alike(t.payee!, x.payer))
    : t.amount < 0 && (x.from || checking) === account && same(t.payee!, x));
  for (const x of payments) {
    if (x.card || !(x.amount > 0) || Math.abs(paid - x.amount) > x.amount * tolerance(x) + 0.005 || !fits(x)) continue;
    for (const due of dues[x.id] || []) {
      const gap = Math.abs(dayNo(due) - dayNo(t.date)), off = Math.abs(paid - x.amount);
      if (gap > matchDays || taken.has(x.id + ' ' + due)) continue;
      if (!best || gap < best.gap || (gap === best.gap && off < best.off)) { tie = !!best && best.payment !== x.id && gap === best.gap && off === best.off; best = { payment: x.id, due, gap, off }; }
      else if (gap === best.gap && off === best.off && x.id !== best.payment) tie = true;
    }
  }
  if (best) return tie ? undefined : { payment: best.payment, due: best.due };
  // By the amount alone: to the cent, a few days from one of its days, and one payment only.
  const exact: (Planned & { gap: number })[] = [];
  for (const x of payments) {
    if (x.card || !(x.amount > 0) || Math.abs(paid - x.amount) >= 0.005) continue;
    if (x.payer ? !(t.amount > 0 && (x.to || checking) === account) : !(t.amount < 0 && (x.from || checking) === account)) continue;
    for (const due of dues[x.id] || []) {
      const gap = Math.abs(dayNo(due) - dayNo(t.date));
      // A large amount to the cent ($780.15, the HOA) is plain enough within the usual two weeks; a small one ($15.49) only within a few days.
      if (gap <= (x.amount >= bigAmount ? matchDays : byAmountDays) && !taken.has(x.id + ' ' + due)) exact.push({ payment: x.id, due, gap });
    }
  }
  if (new Set(exact.map((e) => e.payment)).size !== 1) return undefined;
  const at = exact.sort((a, b) => a.gap - b.gap)[0];
  return { payment: at.payment, due: at.due };
}

/** How far a row may be from a payment's day and pay it by its amount alone (its name saying nothing of the payment). */
export const byAmountDays = 5;

/** From this amount up, the cents alone make a payment plain enough to link within matchDays of its day. */
export const bigAmount = 100;

/** A payee as it is known across files: its clean name (payees.ts), lower case, its spaces one. */
const payeeKey = (s: string): string => cleanPayee(s).toLowerCase().replace(/\s+/g, ' ').trim();

export function learnedLinks(txs: finance.Transaction[]): (payee: string, x: finance.Payment) => boolean {
  const by = new Map<string, Set<string>>();
  for (const t of txs) {
    if (!t.payment || !t.payee?.trim() || t.to) continue;
    const k = payeeKey(t.payee);
    if (!by.has(k)) by.set(k, new Set());
    by.get(k)!.add(t.payment);
  }
  return (payee, x) => !!by.get(payeeKey(payee))?.has(x.id);
}

/** A way of telling a payee pays a payment, with what the ledger has learned beside it. */
export const withLearned = (same: (payee: string, x: finance.Payment) => boolean, txs: finance.Transaction[]): ((payee: string, x: finance.Payment) => boolean) => {
  const learned = learnedLinks(txs);
  return (payee, x) => same(payee, x) || learned(payee, x);
};

/** The payment days the ledger has paid already, as "payment day": each linked transaction's nearest day of its payment. */
export function paidDays(ledger: finance.Transaction[], dues: Record<string, string[]>): Set<string> {
  const out = new Set<string>();
  for (const q of ledger) {
    const days = q.payment ? dues[q.payment] : undefined;
    if (!days?.length) continue;
    const at = days.reduce((a, b) => (Math.abs(dayNo(b) - dayNo(q.date)) < Math.abs(dayNo(a) - dayNo(q.date)) ? b : a));
    if (Math.abs(dayNo(at) - dayNo(q.date)) <= matchDays) out.add(q.payment + ' ' + at);
  }
  return out;
}

export function suggestLinks(txs: finance.Transaction[], payments: finance.Payment[], dues: Record<string, string[]>, checking: string, same: (payee: string, x: finance.Payment) => boolean): Map<string, Planned> {
  const taken = paidDays(txs, dues);
  const out = new Map<string, Planned>();
  for (const t of [...txs].sort((a, b) => a.date.localeCompare(b.date))) {
    if (t.payment || t.notPlanned || t.to) continue;
    const g = plannedFor({ date: t.date, amount: t.amount, payee: t.payee || '' }, t.account, payments, dues, checking, taken, same);
    if (g) { taken.add(g.payment + ' ' + g.due); out.set(t.id, g); }
  }
  return out;
}
