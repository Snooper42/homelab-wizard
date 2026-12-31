import { veil } from '../ui/veil';
import { Amount, Stat } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { Widget } from '../ui/Widget';
import { counted, asSpent, tracked } from '../model';
import { spendingPace } from '../reportData';
import { amountsHidden, dayShort, monthName, tick } from '../money';
import type { showTransactions } from '../Transactions';

/** This month's spending, day by day, over last month's: whether it runs ahead, while there is time to slow down. None without a whole month before it. */
export function PaceWidget({ v, ledger, open }: { v: finance.View; ledger?: finance.Ledger | null; open?: (f: Parameters<typeof showTransactions>[0]) => void }) {
  if (!ledger?.transactions.length) return null;
  const p = spendingPace(asSpent(v, counted(v, ledger.transactions)), v.categories || [], v.today);
  if (!p || !tracked(v, p.before.slice(0, 7)) || (v.plan.trackFrom || '') > p.before) return null;
  const on = p.now.length - 1, n = p.then.length, last = p.now[on], was = p.then[on], by = last - was, hidden = amountsHidden();
  const day = (first: string, i: number) => first.slice(0, 8) + String(i + 1).padStart(2, '0');
  const month = monthName(p.before), end = +p.beforeEnd.slice(8) - 1;
  return (
    <Widget title="Spending so far" kind="fx-pace" open={open && (() => open({ month: v.today.slice(0, 7) }))} openLabel="Open this month's transactions">
      <Stat value={<Amount value={last} form="whole" />} caption={hidden ? <><Amount value={Math.abs(by)} form="whole" /> apart from {dayShort(day(p.before, Math.min(on, end)))}</> : Math.abs(by) < 1 ? `The same as by ${dayShort(day(p.before, Math.min(on, end)))}`
        : <><Amount value={Math.abs(by)} form="whole" /> {by < 0 ? 'less' : 'more'} than by {dayShort(day(p.before, Math.min(on, end)))}</>} />
      <AreaChart values={Array.from({ length: n }, (_, i) => p.now[Math.min(i, on)])} upTo={on} beside={hidden ? undefined : p.then} height={130} format={tick}
        xLabels={[{ i: 0, label: '1' }, { i: 14, label: '15' }, { i: n - 1, label: String(n) }]}
        tip={(i) => <><div class="fx-caption">Day {i + 1}</div>
          {i <= on && <div class="fx-tiptotal"><span>{monthName(v.today)}</span><Amount value={p.now[i]} form="whole" /></div>}
          <div class="fx-tiptotal"><span>{month}</span><Amount value={p.then[i]} form="whole" /></div></>}
        label={hidden ? 'Spending this month, day by day' : `Spending this month, day by day, over ${month}'s`} />
      {veil(() => <p class="fx-sub"><i class="fx-besidekey" aria-hidden="true" />{month}</p>)}
    </Widget>
  );
}
