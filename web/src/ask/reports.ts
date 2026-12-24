import { dayShort } from '../finances/money';
import { ranges, type Range } from '../finances/reportData';

export { byCategory, stretchBefore, topPayees, totals, type Range } from '../finances/reportData';

/** Two days as a range with its name: Reports' own when they are one (This month), else the days. */
export function inWords(from: string, to: string, today: string, first: string): Range {
  const same = ranges(today, first).find((r) => r.key !== 'all' && r.from === from && (r.to === to || (r.to > today && to === today)));
  if (same) return same;
  const year = (d: string) => (d.slice(0, 4) === today.slice(0, 4) ? '' : ', ' + d.slice(0, 4));
  const day = (d: string) => dayShort(d) + year(d);
  return { key: '', label: from === to ? (from === today ? 'Today' : day(from)) : `${day(from)} – ${day(to)}`, from, to };
}
