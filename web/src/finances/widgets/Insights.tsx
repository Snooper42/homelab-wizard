import {  } from '../ui/veil';
import { Rows, Row } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { Mark } from '../Mark';
import { iconOf, TxMark } from '../Transactions';
import { categoryHue } from '../hues';
import { insights, type Insight } from '../insights';
import { dayShort, money } from '../money';
import type { showTransactions } from '../Transactions';

/** What stands out in the transactions: each a click from the transactions it is about. None, no widget. */
export function InsightsWidget({ v, ledger, show }: { v: finance.View; ledger?: finance.Ledger | null; show?: (f: Parameters<typeof showTransactions>[0]) => void }) {
  const list = ledger ? insights(ledger.transactions, v.categories || [], v.today) : [];
  if (!list.length) return null;
  // Its parts break apart on a narrow card, never inside one ("Oct" from "15").
  const sub = (i: Insight) => {
    const [a, b] = i.kind === 'twice' ? ['Charged twice?', dayShort(i.date!)] : i.kind === 'rise' ? [`Up from ${money(i.usual)}`, dayShort(i.date!)] : i.kind === 'charge' ? [`Usually ${money(i.usual)}`, dayShort(i.date!)] : ['This month so far', `usually ${money(i.usual)}`];
    return <><span class="fx-keep">{a} ·</span>{' '}<span class="fx-keep">{b}</span></>;
  };
  return (
    <Widget title="Worth a look" span={1} kind="fx-insights">
      <Rows kind="fx-rows">
        {list.map((i) => {
          const icon = iconOf(v.categories, i.name);
          return <Row key={i.kind + i.name} lead={i.kind === 'category' ? <Mark kind={icon} type={icon} name={i.name} hue={categoryHue(i.name, v.categories)} />
            : <TxMark t={{ id: '', date: i.date!, account: '', amount: -i.amount, payee: i.name, category: i.category }} categories={v.categories} />}
            title={i.name} sub={sub(i)} when={<Amount value={i.amount} form="full" tone="warn" />} whenPlain
            onOpen={show && (() => show(i.kind === 'category' ? { category: i.name, month: v.today.slice(0, 7) } : { q: i.name }))} openLabel={show ? 'see its transactions' : undefined} />;
        })}
      </Rows>
    </Widget>
  );
}
