// Asked in plain words, in the search of Transactions: "how much on eating out since June", "biggest purchase this
// year", "how often do I go to Costco". The days, the category and what is wanted are read out of it; whatever is left
// is searched for as it always was. Read here, on the device: nothing is sent anywhere. Plain words are a plain search.
import { dayShort, isoDay, monthName, parseDay } from './money';

export type Want = 'sum' | 'biggest' | 'often' | 'average';
export interface Asked {
  want: Want;
  /** The first and last day asked about; none, any day. */
  from?: string;
  to?: string;
  /** Those days in words: "since June", "last month". */
  when: string;
  category?: string;
  way?: 'in' | 'out';
  /** What is left to search for. */
  words: string;
}

const MONTHS = ['january', 'february', 'march', 'april', 'may', 'june', 'july', 'august', 'september', 'october', 'november', 'december'];
const M = '(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)';
const DAY = '(\\d{1,2})(?:st|nd|rd|th)?';
const monthAt = (s: string) => MONTHS.findIndex((m) => m.startsWith(s.slice(0, 3)));
/** Other words for a category, and what its own name may hold. */
const ALSO: [RegExp, RegExp][] = [
  [/\b(restaurants?|dining( out)?|eating out|takeout|take-out|food out)\b/, /eating|dining|restaurant/],
  [/\b(gas|fuel|petrol)\b/, /\bgas\b|fuel/], [/\b(groceries|grocery|supermarkets?)\b/, /grocer/], [/\bcoffee\b/, /coffee/],
  [/\b(travel|trips?|vacations?)\b/, /travel|vacation|trip/], [/\bsubscriptions?\b/, /subscription/], [/\b(clothes|clothing)\b/, /cloth/],
];

/** What the words ask, or null for a plain search: only days or a question make it one. */
export function understand(q: string, today: string, categories: string[]): Asked | null {
  let s = ` ${q.toLowerCase().replace(/[?!,;"“”]/g, ' ').replace(/[’]/g, "'").replace(/\s+/g, ' ').trim()} `;
  const now = parseDay(today), y = now.getFullYear(), m = now.getMonth();
  const day = (yy: number, mm: number, d: number) => isoDay(new Date(yy, mm, d));
  // A month with no year is the last one that has begun.
  const yearOf = (mm: number, year?: string) => (year ? +year : mm > m ? y - 1 : y);
  const name = (mm: number, yy: number) => monthName(day(yy, mm, 1)) + (yy === y ? '' : ` ${yy}`);
  const out: Asked = { want: 'sum', when: '', words: '' };
  const take = (re: RegExp, use: (g: string[]) => void): boolean => {
    const g = re.exec(s);
    if (!g) return false;
    s = `${s.slice(0, g.index)} ${s.slice(g.index + g[0].length)}`.replace(/\s+/g, ' ');
    use(g);
    return true;
  };
  const span = (from: string, to: string, when: string) => { out.from = from; out.to = to; out.when = when; };
  const back = (n: number, unit: string): string => (unit === 'day' ? day(y, m, now.getDate() - n + 1) : unit === 'week' ? day(y, m, now.getDate() - 7 * n + 1) : unit === 'month' ? day(y, m - n, now.getDate() + 1) : day(y - n, m, now.getDate() + 1));

  // The question itself.
  let question = false;
  const ask = (re: RegExp, use: () => void = () => {}) => { while (take(re, use)) question = true; };
  ask(/ (?:what (?:is|was|were|are)|what's) (?:my |the |our )*(?=biggest|largest|average|most expensive)/);
  ask(/ (?:biggest|largest|highest|most expensive)(?: (?:purchases?|charges?|expenses?|transactions?|buys?|bills?))?(?= )/, () => { out.want = 'biggest'; });
  ask(/ (?:how often|how many times)(?: (?:do|did|have|has|does))?(?: (?:i|we))?(?: (?:go|went|been|gone|buy|bought|shop|shopped|order|ordered|eat|pay|paid))?(?= )/, () => { out.want = 'often'; });
  ask(/ (?:on average|average|typical(?:ly)?|usual(?:ly)?)(?= )/, () => { out.want = 'average'; });
  ask(/ (?:how much|what|how many)(?: money)?(?: (?:do|did|have|has|does))?(?: (?:i|we))?(?: (?:usually|normally))?(?: (?:spend|spent|pay|paid))(?= )/, () => { out.way = 'out'; });
  ask(/ (?:how much|what)(?: money)?(?: (?:do|did|have|has|does))?(?: (?:i|we))?(?: (?:earn|earned|make|made|get|got|receive|received|bring in|brought in))(?= )/, () => { out.way = 'in'; });
  ask(/ (?:how much|total(?= (?:spent|spending|on|for|at|in) ))(?= )/);
  if (out.want === 'biggest' && !out.way) out.way = 'out';

  // The days.
  const dayAsk = [
    () => take(/ (?:so far )?today /, () => span(today, today, 'today')),
    () => take(/ yesterday /, () => { const d = day(y, m, now.getDate() - 1); span(d, d, 'yesterday'); }),
    () => take(/ (?:in |over |during |for )?(?:the )?(?:last|past) (\d{1,3}) (day|week|month|year)s? /, (g) => span(back(+g[1], g[2]), today, `in ${+g[1] === 1 ? 'the last' : `the last ${g[1]}`} ${g[2]}${+g[1] === 1 ? '' : 's'}`)),
    () => take(/ (?:so far )?(?:in |during )?this week /, () => span(day(y, m, now.getDate() - now.getDay()), today, 'this week')),
    () => take(/ (?:in |during )?last week /, () => span(day(y, m, now.getDate() - now.getDay() - 7), day(y, m, now.getDate() - now.getDay() - 1), 'last week')),
    () => take(/ (?:so far )?(?:in |during )?this month /, () => span(day(y, m, 1), day(y, m + 1, 0), 'this month')),
    () => take(/ (?:in |during )?last month /, () => span(day(y, m - 1, 1), day(y, m, 0), 'last month')),
    () => take(/ (?:so far )?(?:in |during )?this year /, () => span(day(y, 0, 1), day(y, 11, 31), 'this year')),
    () => take(/ (?:in |during )?last year /, () => span(day(y - 1, 0, 1), day(y - 1, 11, 31), 'last year')),
    () => take(new RegExp(` (?:from|between) ${M} (?:to|and|through|until|-) ${M}(?: (20\\d\\d))? `), (g) => {
      const a = monthAt(g[1]), b = monthAt(g[2]), yb = yearOf(b, g[3]), ya = a > b ? yb - 1 : yb;
      span(day(ya, a, 1), day(yb, b + 1, 0), `${name(a, ya)} to ${name(b, yb)}`);
    }),
    () => take(new RegExp(` since ${M} ${DAY}(?: (20\\d\\d))? `), (g) => {
      const a = monthAt(g[1]); let from = day(yearOf(a, g[3]), a, +g[2]);
      if (from > today) from = day(y - 1, a, +g[2]);
      span(from, today, `since ${dayShort(from)}`);
    }),
    () => take(new RegExp(` since (?:last )?${M}(?: (20\\d\\d))? `), (g) => { const a = monthAt(g[1]), yy = yearOf(a, g[2]); span(day(yy, a, 1), today, `since ${name(a, yy)}`); }),
    () => take(/ since (20\d\d) /, (g) => span(`${g[1]}-01-01`, today, `since ${g[1]}`)),
    () => take(new RegExp(` on ${M} ${DAY}(?: (20\\d\\d))? `), (g) => {
      const a = monthAt(g[1]); let d = day(yearOf(a, g[3]), a, +g[2]);
      if (d > today) d = day(y - 1, a, +g[2]);
      span(d, d, `on ${dayShort(d)}`);
    }),
    () => take(new RegExp(` (?:in|during|for|last) ${M}(?: (20\\d\\d))? `), (g) => { const a = monthAt(g[1]), yy = yearOf(a, g[2]); span(day(yy, a, 1), day(yy, a + 1, 0), `in ${name(a, yy)}`); }),
    () => take(new RegExp(` ${M} (20\\d\\d) `), (g) => { const a = monthAt(g[1]); span(day(+g[2], a, 1), day(+g[2], a + 1, 0), `in ${name(a, +g[2])}`); }),
    () => take(/ (?:in|during|for) (20\d\d) /, (g) => span(`${g[1]}-01-01`, `${g[1]}-12-31`, `in ${g[1]}`)),
  ].some((f) => f());
  if (!question && !dayAsk) return null;
  // "a month" asks for the average.
  if (question) take(/ (?:a|per|each|every) month /, () => { out.want = out.want === 'sum' ? 'average' : out.want; });

  // A category, the longest name first; then by its other words, when just one category answers to them.
  for (const c of [...categories].sort((a, b) => b.length - a.length)) {
    const at = ` ${c.toLowerCase()} `;
    if (c && s.includes(at)) { out.category = c; s = s.replace(at, ' '); break; }
  }
  if (!out.category) {
    for (const [said, named] of ALSO) {
      const own = categories.filter((c) => named.test(c.toLowerCase()));
      if (own.length === 1 && take(new RegExp(` ${said.source.replace(/\\b/g, '')} `), () => { out.category = own[0]; })) break;
    }
  }
  // Small words around what is left; one inside a name ("Bed Bath and Beyond") stays.
  const small = /^(?:i|we|me|my|our|on|at|in|for|to|from|the|a|an|of|and|did|do|does|have|has|spend|spent|spending|pay|paid|go|money|show|all|purchases?|transactions?|charges?|total|with|so|far)$/;
  const left = s.trim().split(' ').filter(Boolean);
  while (left.length && small.test(left[0])) { if (/^spen[dt]|^spending$|^paid$/.test(left[0])) out.way ||= 'out'; left.shift(); }
  while (left.length && small.test(left.at(-1)!)) left.pop();
  out.words = left.join(' ');
  return out;
}

export interface Answer { n: number; total: number; monthly?: number; biggest?: finance.Transaction; every?: number }

/** What the transactions asked about come to. monthly: over the whole months of them, as the bars by month say it (the
 *  one still going left out); none under two. */
export function answer(txs: finance.Transaction[], amount: (t: finance.Transaction) => number, a: Asked, today: string): Answer {
  const list = txs.filter((t) => !t.to && t.date <= today);
  const total = Math.round(list.reduce((n, t) => n + amount(t), 0) * 100) / 100;
  const first = list.reduce((d, t) => (t.date < d ? t.date : d), today);
  const from = a.from && a.from > first ? a.from : first, to = a.to && a.to < today ? a.to : today;
  const days = Math.round((Date.parse(to) - Date.parse(from)) / 864e5) + 1;
  // Whole months: from the first with any to the last one over.
  const start = parseDay(from), end = parseDay(to), over = isoDay(new Date(end.getFullYear(), end.getMonth() + 1, 0)) === to && to < today;
  const last = isoDay(new Date(end.getFullYear(), end.getMonth() + (over ? 1 : 0), 0));
  const months = (parseDay(last).getFullYear() - start.getFullYear()) * 12 + parseDay(last).getMonth() - start.getMonth() + 1;
  const whole = list.filter((t) => t.date <= last).reduce((n, t) => n + amount(t), 0);
  const seen = new Set(list.map((t) => t.date));
  return { n: list.length, total, monthly: months > 1 ? whole / months : undefined, biggest: list.reduce<finance.Transaction | undefined>((b, t) => (!b || Math.abs(amount(t)) > Math.abs(amount(b)) ? t : b), undefined),
    every: seen.size > 2 ? Math.round(days / seen.size) : undefined };
}
