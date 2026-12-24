// Net worth read decades out: what is owned and owed today, what is put by, growth, and the life events typed in.
// All in today's money. An estimate, and no other figure in Finances reads it.
import { todayOf } from './today';

export interface Assumed { /** Percent a year, after rising prices. */ growth: number; /** Put by a month. */ put: number; /** Spent a month. */ spend: number }

export interface At { net: number; invested: number; cash: number; property: number; other: number; owes: number }
export interface Ahead { at: At[]; /** The first month there is nothing left to spend. */ out?: number }

const isHome = (k: string) => k === 'home' || k === 'property';

/** How many months from a day's month to another (YYYY-MM). */
export const monthsTo = (day: string, on: string) => (+on.slice(0, 4) - +day.slice(0, 4)) * 12 + +on.slice(5, 7) - +day.slice(5, 7);
/** The month (YYYY-MM) n months on from a day. */
export const monthOn = (day: string, n: number) => { const k = +day.slice(0, 4) * 12 + +day.slice(5, 7) - 1 + n; return `${Math.floor(k / 12)}-${String((k % 12) + 1).padStart(2, '0')}`; };

/** A loan's payment a month, to be paid off in so many months. */
export const payment = (owed: number, rate: number, months: number) => { const r = rate / 1200; return r ? (owed * r) / (1 - Math.pow(1 + r, -months)) : owed / months; };

const mortgage = 360;

export function yearsAhead(v: finance.View, events: finance.LifeEvent[], a: Assumed, months: number): Ahead {
  const accounts = v.plan.accounts || [];
  const sum = (is: (x: finance.Account) => boolean) => accounts.filter(is).reduce((t, x) => t + todayOf(v, x), 0);
  let invested = sum((x) => x.kind === 'investment' || x.kind === 'retirement');
  let cash = sum((x) => x.kind === 'checking' || x.kind === 'savings');
  let homes = sum((x) => isHome(x.kind));
  let cars = sum((x) => x.kind === 'car');
  const other = sum((x) => !['investment', 'retirement', 'checking', 'savings', 'car', 'loan', 'card'].includes(x.kind) && !isHome(x.kind));
  const paths = new Map((v.loans || []).map((l) => [l.account, l]));
  const onHome = new Set(accounts.filter((x) => isHome(x.kind) && x.loan).map((x) => x.loan!));
  // Each debt month by month as Loans reads it; one nothing pays off stays as it is.
  let debts = accounts.filter((x) => x.kind === 'loan' || x.kind === 'card').map((x) => {
    const p = paths.get(x.id);
    return { home: onHome.has(x.id), monthly: p?.monthly || 0, path: p?.path?.length && !p.never ? p.path : undefined, owes: todayOf(v, x) };
  });
  const owesAt = (d: (typeof debts)[number], n: number) => (n === 0 || !d.path ? d.owes : d.path[n - 1] ?? 0);
  const bought: { from: number; owed: number; rate: number; pay: number }[] = [];
  const on = events.map((e) => ({ e, n: monthsTo(v.today, e.on) })).filter(({ n }) => n >= 0);
  const retire = on.find(({ e }) => e.kind === 'retire');
  const r = Math.pow(1 + a.growth / 100, 1 / 12) - 1, wear = Math.pow(0.88, 1 / 12);
  /** What comes in is invested; what goes out is cash first. */
  const move = (x: number) => {
    if (x >= 0) { const owed = Math.min(x, Math.max(0, -cash)); cash += owed; invested += x - owed; return; }
    const fromCash = Math.min(-x, Math.max(0, cash)); cash -= fromCash;
    const rest = -x - fromCash, fromInvested = Math.min(rest, invested); invested -= fromInvested;
    cash -= rest - fromInvested;
  };
  /** What paid off a home that was sold: kept until its loan would have ended. */
  const freed: { monthly: number; until: number }[] = [];
  let out: number | undefined;
  const at: At[] = [];
  for (let n = 0; n <= months; n++) {
    if (n > 0) {
      invested *= 1 + r; cars *= wear;
      let flow = freed.filter((f) => n <= f.until).reduce((t, f) => t + f.monthly, 0);
      if (retire && n > retire.n) {
        // What a year costs unless typed: the plan's spending, less the loans paid off by then.
        const gone = debts.filter((d) => d.path && d.path.length < n).reduce((t, d) => t + d.monthly, 0) + freed.filter((f) => n > f.until).reduce((t, f) => t + f.monthly, 0);
        flow -= retire.e.amount ? retire.e.amount / 12 : Math.max(0, a.spend - gone);
      } else flow += a.put;
      for (const { e, n: from } of on) {
        if (n <= from || (e.years && n > from + e.years * 12)) continue;
        if (e.kind === 'child' || e.kind === 'cost') flow -= e.monthly || 0;
        else if (e.kind === 'income' || e.kind === 'home') flow += e.monthly || 0;
      }
      for (const b of bought) {
        if (b.owed <= 0) continue;
        const due = b.owed * (1 + b.rate / 1200), pay = Math.min(due, b.pay);
        b.owed = due - pay; flow -= pay;
      }
      move(flow);
    }
    for (const { e, n: from } of on) {
      if (from !== n) continue;
      if (e.kind === 'cost' || e.kind === 'child') move(-(e.amount || 0));
      else if (e.kind === 'income') move(e.amount || 0);
      else if (e.kind === 'home') {
        if (e.sell) {
          const owed = debts.filter((d) => d.home);
          move(homes - owed.reduce((t, d) => t + owesAt(d, n), 0));
          for (const d of owed) if (owesAt(d, n) > 0) freed.push({ monthly: d.monthly, until: d.path ? d.path.length : Infinity });
          homes = 0; debts = debts.filter((d) => !d.home);
          for (const b of bought) { move(-b.owed); b.owed = 0; }
        }
        const owe = (e.amount || 0) - (e.down || 0);
        move(-(e.down || 0)); homes += e.amount || 0;
        if (owe > 0) bought.push({ from: n, owed: owe, rate: e.rate || 0, pay: payment(owe, e.rate || 0, mortgage) });
      }
    }
    const owes = debts.reduce((t, d) => t + owesAt(d, n), 0) + bought.reduce((t, b) => t + b.owed, 0);
    if (out === undefined && cash < -0.5 && invested <= 0.5) out = n;
    at.push({ net: invested + cash + homes + cars + other - owes, invested, cash, property: homes + cars, other, owes });
  }
  return { at, out };
}
