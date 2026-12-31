import { useState } from 'preact/hooks';
import { Row, Rows } from '../../parts/Row';
import { howClose, usuallyOff } from '../trust';
import { amountsHidden, dayLong, dayShort, money, plural } from '../money';
import { Amount, Stat } from '../ui/Amount';
import { sentence, veil } from '../ui/veil';
import { Widget } from '../ui/Widget';

const shown = 4;

/** What the forecast said each paycheck would leave, against what checking held: whether to believe the next one. */
export function HowCloseWidget({ v, ledger }: { v: finance.View; ledger?: finance.Ledger | null }) {
  const [all, setAll] = useState(false);
  const list = howClose(v, ledger?.transactions || []);
  if (!list.length) return null;
  return (
    <Widget title="How close it came" span="all" kind="fx-howclose">
      <Stat value={<Amount value={usuallyOff(list)} form="full" />} caption={list.length === 1 ? 'How far off, over the one paycheck so far' : `How far off, usually, over ${plural(list.length, 'paycheck')}`} />
      <Rows kind="fx-rows">
        {(all ? list : list.slice(0, shown)).map((x) => {
          const why = [Math.abs(x.moreOut || 0) >= 1 && `${money(Math.abs(x.moreOut!))} ${amountsHidden() ? 'apart' : x.moreOut! > 0 ? 'more' : 'less'} went out`, Math.abs(x.moreIn || 0) >= 1 && `${money(Math.abs(x.moreIn!))} ${amountsHidden() ? 'apart' : x.moreIn! > 0 ? 'more' : 'less'} came in`].filter(Boolean);
          return <Row key={x.last} title={dayLong(x.last)} sub={sentence(() => [`Said ${money(x.said)} on ${dayShort(x.on)}`, ...why].join(' · '))}
            when={<span class="fx-whenstack"><Amount value={x.was} form="full" />{veil(() => <span class="fx-sub">{Math.abs(x.off) < 0.005 ? 'exactly' : `${money(Math.abs(x.off))} ${x.off > 0 ? 'more' : 'less'}`}</span>)}</span>} whenPlain />;
        })}
      </Rows>
      {list.length > shown && <p class="actions fx-more"><button type="button" class="small" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${list.length}`}</button></p>}
    </Widget>
  );
}
