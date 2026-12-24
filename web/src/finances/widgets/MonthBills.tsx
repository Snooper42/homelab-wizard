import { Amount, Stat } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { amountsHidden, monthName, plural } from '../money';

/** This month's payments: what is paid, by the day each was due, and what the plan still has to pay by its last day. */
export function monthBills(v: finance.View): { paid: number; paidCount: number; left: number; leftCount: number } {
  const month = v.today.slice(0, 7), key = (payment: string, due: string) => payment + ' ' + due;
  const paid = (v.paid || []).filter((p) => p.due.startsWith(month)), done = new Set((v.paid || []).map((p) => key(p.payment, p.due)));
  const left = (v.days || []).filter((d) => d.date.startsWith(month)).flatMap((d) => (d.events || []).filter((e) => e.payment && e.amount < 0 && !done.has(key(e.payment, d.date))));
  const sum = (l: { amount: number }[]) => Math.abs(l.reduce((t, x) => t + x.amount, 0));
  return { paid: sum(paid), paidCount: paid.length, left: sum(left), leftCount: left.length };
}

/** How far through the month's payments: paid, and still to come. None once the month has neither. */
export function MonthBillsWidget({ v }: { v: finance.View }) {
  const m = monthBills(v), whole = m.paid + m.left;
  if (!whole) return null;
  const share = Math.round((m.paid / whole) * 100);
  return (
    <Widget title={`${monthName(v.today)}'s bills`} span="all" kind="fx-monthbills">
      <div class="fx-stats">
        <Stat size="sm" value={<Amount value={m.left} form="full" />} caption={m.leftCount ? `Still to come, ${plural(m.leftCount, 'payment')}` : 'All paid'} />
        <Stat size="sm" value={<Amount value={m.paid} form="full" />} caption={`Paid, ${plural(m.paidCount, 'payment')}`} />
      </div>
      <div class="fx-budgetbar" role="img" aria-label={amountsHidden() ? 'Paid so far' : `${share}% paid`}><span style={{ width: `${share}%` }} /></div>
    </Widget>
  );
}
