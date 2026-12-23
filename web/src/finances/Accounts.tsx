import type { ComponentChildren } from 'preact';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Spark } from '../Spark';
import { Amount } from './ui/Amount';
import { BestCardWidget } from './widgets/BestCard';
import { Widget } from './ui/Widget';
import { AcctMark, Mark } from './Mark';
import { useWhose } from './whose';
import { ago } from './Worth';
import { staleDays, updatedOn } from './widgets/Worth';
import { balanceSeries, grouped, wantsUpdate, worthOf } from './model';
import { daysBetween, type Lookup } from './money';

/** How far back each account's line goes: days. */
export const trendDays = 90;

export interface AccountsProps {
  v: finance.View;
  L: Lookup;
  ledger: finance.Ledger | null;
  /** Opens an account's own page. */
  open: (id: string) => void;
  /** Add an account; none on a phone allowed only to look. */
  add?: () => void;
  /** Under the list: the accounts shown, paycheck by paycheck. */
  ahead?: (shown: finance.View) => ComponentChildren;
  /** Types one account's balance in again (its Update); none on a phone allowed only to look. */
  update?: (id: string) => void;
}

/** Every account, in the sidebar's groups: its balance, when it was updated (in yellow once over a month), and its last
 * 90 days as a line; a click opens its page. */
export function AccountsPage({ v, ledger, open, add, ahead, update }: AccountsProps) {
  const { shown, picker } = useWhose(v);
  const list = grouped(shown);
  if (!v.plan.accounts?.length) {
    return <div class="fin fx-accounts"><div class="fx-board"><Widget title="Accounts" span="all" kind="finstart">
      {add ? <Rows kind="fx-rows"><Row lead={<Mark kind="checking" name="Accounts" />} title="Bank accounts, cards, and investments" end={<button class="small" onClick={add}>Add an account</button>} /></Rows>
        : <Empty>No accounts typed in yet.</Empty>}
    </Widget></div></div>;
  }
  const all = ledger?.transactions || [];
  return (
    <div class="fin fx-accounts">
      {picker}
      <div class="fx-board">
        {!list.length && <Widget title="Accounts" span="all"><Empty>None here.</Empty></Widget>}
        {list.map((g) => (
          <Widget key={g.key} title={<>{g.name} <span class="fx-sub"><Amount value={Math.abs(g.total)} form="whole" /></span></>} span="all" kind="fx-acctgroup">
            <Rows kind="fx-rows">{g.accounts.map((a) => <AccountRow key={a.id} v={v} a={a} all={all} open={open} update={update} />)}</Rows>
          </Widget>
        ))}
        <BestCardWidget v={shown} open={open} />
        {ahead?.(shown)}
      </div>
    </div>
  );
}

export function AccountRow({ v, a, all, open, update }: { v: finance.View; a: finance.Account; all: finance.Transaction[]; open: (id: string) => void; update?: (id: string) => void }) {
  const day = updatedOn(a);
  const again = wantsUpdate(v, a);
  const late = again || (!!day && daysBetween(day, v.today) > staleDays);
  const said = day ? ago(day, v.today) : '';
  const sub = said ? said[0].toUpperCase() + said.slice(1) : '';
  const { values } = balanceSeries(v, a, all, trendDays);
  const moved = values.some((x) => Math.abs(x - values[0]) >= 0.5);
  const w = worthOf(v, a);
  const row = <Row lead={<AcctMark a={a} />} title={a.name} sub={sub} subTone={late ? 'warn' : ''}
    end={moved ? <span class="fx-accttrend" title={`Last ${trendDays} days`}><Spark values={values} w={96} h={24} title={`${a.name}, last ${trendDays} days`} /></span> : undefined}
    when={<Amount value={Math.abs(w)} form="full" />} whenPlain
    onOpen={() => open(a.id)} openLabel="open" />;
  if (!again || !update) return row;
  return <li class="fx-again"><Rows kind="fx-rows">{row}</Rows><button type="button" class="small" aria-label={`Update ${a.name}`} onClick={() => update(a.id)}>Update</button></li>;
}
