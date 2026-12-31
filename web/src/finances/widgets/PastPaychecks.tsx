import { sentence } from '../ui/veil';
import { useState } from 'preact/hooks';
import { Row, Rows } from '../../parts/Row';
import { Who } from '../Mark';
import { asSpent, pastPeriods } from '../model';
import { dayLong, type Lookup, money } from '../money';
import { totals } from '../reportData';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';

const shown = 3;

/** The paychecks before now, newest first: what really came in and went out until the next one, from Transactions. */
export function PastPaychecks({ v, L, ledger }: { v: finance.View; L: Lookup; ledger?: finance.Ledger | null }) {
  const [all, setAll] = useState(false);
  const txs = asSpent(v, ledger?.transactions || []);
  // Only the stretches Transactions reaches back over whole: half of one would say too little was spent.
  const since = txs.reduce((d, t) => (t.date < d ? t.date : d), v.today);
  const past = pastPeriods(v).filter((p) => p.start >= since).map((p) => ({ p, sum: totals(txs, { key: 'period', label: '', from: p.start, to: p.last }) })).filter(({ sum }) => sum.in || sum.out);
  if (!past.length) return null;
  return (
    <Widget title="Past paychecks" kind="fx-pastpay">
      <Rows kind="fx-rows">
        {(all ? past : past.slice(0, shown)).map(({ p, sum }) => {
          // What it was against what was expected, when it came in for another amount.
          const got = (v.payIn || []).filter((x) => p.pay.people.includes(x.person) && x.due === p.pay.date);
          const off = got.reduce((t, x) => t + x.amount - x.planned, 0);
          return <Row key={p.start} lead={<span class="fwhos">{p.pay.people.map((id) => <Who key={id} name={L.person[id]?.name} n={L.order[id] ?? 0} />)}</span>} title={dayLong(p.start)}
            sub={sentence(() => <>{money(sum.out)} spent{Math.abs(off) >= 0.5 ? ` · paid ${money(Math.abs(off))} ${off > 0 ? 'more' : 'less'}` : ''}</>)}
            when={sum.in >= 0.005 ? <span title="Came in less what was spent"><Amount value={sum.in - sum.out} sign form="full" tone="auto" /></span> : undefined} whenPlain />;
        })}
      </Rows>
      {past.length > shown && <p class="actions fx-more"><button type="button" class="small" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${past.length}`}</button></p>}
    </Widget>
  );
}
