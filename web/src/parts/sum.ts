// A sum as it's typed on a calculator, or into an amount field ("12.50+30"): worked out here, never run as code.
import { parseCount } from '../finances/money';

/** What a sum comes to: + − × ÷ with × and ÷ first, a minus before a number, and % as a pocket calculator reads it (200 + 10%
 *  is 220, 200 × 10% is 20). NaN for one that isn't finished, isn't a sum, or divides by nothing. */
export function workOut(typed: string): number {
  const text = String(typed ?? '').replace(/[\s\u00a0\u202f$€£]/g, '').replace(/[×xX]/g, '*').replace(/÷/g, '/').replace(/[−–]/g, '-');
  const parts = text.match(/\d[\d.,]*|\.\d+|[-+*/%]/g) || [];
  if (!parts.length || parts.join('') !== text) return NaN;
  let i = 0;
  const number = (): number => {
    let sign = 1;
    while (parts[i] === '-' || parts[i] === '+') { if (parts[i] === '-') sign = -sign; i++; }
    const p = parts[i];
    if (p === undefined || !/\d/.test(p)) return NaN;
    i++;
    return sign * parseCount(p.startsWith('.') ? '0' + p : p);
  };
  // A term: numbers multiplied and divided; percent is whether it is one number with % alone, the sum's to take a share of.
  const term = (): { n: number; percent: boolean } => {
    let n = number(), percent = false;
    if (parts[i] === '%') { i++; percent = true; }
    while (parts[i] === '*' || parts[i] === '/') {
      if (percent) { n /= 100; percent = false; }
      const by = parts[i++];
      let m = number();
      if (parts[i] === '%') { i++; m /= 100; }
      n = by === '*' ? n * m : m === 0 ? NaN : n / m;
    }
    return { n, percent };
  };
  const first = term();
  let total = first.percent ? first.n / 100 : first.n;
  while (parts[i] === '+' || parts[i] === '-') {
    const minus = parts[i++] === '-', t = term();
    const n = t.percent ? (total * t.n) / 100 : t.n;
    total = minus ? total - n : total + n;
  }
  // 0.1 + 0.2 is 0.3, not the binary's 0.30000000000000004.
  return i === parts.length && Number.isFinite(total) ? Number(total.toPrecision(12)) : NaN;
}

/** Whether what's typed is a sum rather than one number: "-12.30" and "12.30-" are numbers. */
export const isSum = (typed: string) => /[\d%.]\s*[-+*/×÷−xX]\s*[-−]?[\d.$€£]/.test(typed);
