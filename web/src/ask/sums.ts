// The Ask box's sums: what the question asks for (internal/ask), added up here from the transactions this page already
// has, so that no amount ever leaves it. The figures are Reports' own (finances/reportData.ts).
import { byCategory, inWords, stretchBefore, topPayees, totals, type Range } from './reports';

export interface Line { name: string; amount: number; hint?: string }
/** An answer: one figure or a short list, what it covers, and how it stands against the time before. */
export interface Answer {
  amount?: number;
  lines?: Line[];
  about: string;
  /** now less then: under 0, less than before. */
  than?: { amount: number; name: string };
  none?: boolean;
}

const low = (s: string) => s.toLowerCase();

/** What q asks for. null when it isn't something the transactions can say. */
export function answer(q: ask.Question, txs: finance.Transaction[], cats: finance.Category[], today: string): Answer | null {
  if (q.what === 'other') return null;
  const first = txs.reduce((a, t) => (t.date < a ? t.date : a), today);
  const range = inWords(q.from, q.to, today, first);
  const picked = new Set(q.categories.map(low));
  // A group's name covers those under it.
  const under = new Set([...picked, ...cats.filter((c) => picked.has(low(c.parent || ''))).map((c) => low(c.name))]);
  const payee = low(q.payee);
  const list = payee ? txs.filter((t) => low(t.payee || '').includes(payee)) : txs;
  // A split counts by its parts: only those asked about are kept.
  const of = !picked.size ? list : list.flatMap((t) => {
    if (!t.splits?.length) return under.has(low(t.category || 'No category')) ? [t] : [];
    const splits = t.splits.filter((s) => under.has(low(s.category)));
    return splits.length ? [{ ...t, splits, amount: splits.reduce((s, p) => s + p.amount, 0) }] : [];
  });
  const about = [q.payee || q.categories.join(', '), range.label].filter(Boolean).join(' · ');
  const inside = (t: finance.Transaction) => !t.to && t.date >= range.from && t.date <= range.to;
  const lines = (l: Line[]): Answer => ({ lines: l, about, none: !l.length });
  if (q.what === 'largest') {
    return lines(of.filter((t) => inside(t) && t.amount < 0).sort((a, b) => a.amount - b.amount).slice(0, 5)
      .map((t) => ({ name: t.payee || t.category || 'No name', amount: -t.amount, hint: t.date })));
  }
  if (q.what === 'payees') return lines(topPayees(of, range).map((p) => ({ name: p.payee, amount: p.amount })));
  if (q.what === 'categories') return lines(byCategory(of, cats, range).slice(0, 5).map((g) => ({ name: g.name, amount: g.amount })));
  const sum = (r: Range) => (q.what === 'income' ? totals(of, r).in : byCategory(of, cats, r).reduce((s, g) => s + g.amount, 0));
  const out: Answer = { amount: sum(range), about, none: !of.some(inside) };
  const before = q.compare ? stretchBefore(range, today, first) : null;
  if (before) out.than = { amount: sum(before.now) - sum(before.then), name: before.name };
  // None this time is still less than some the time before.
  if (out.than?.amount) out.none = false;
  return out;
}
