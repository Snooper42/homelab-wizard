import { sentence } from './ui/veil';
import { useState } from 'preact/hooks';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Spark } from '../Spark';
import { Amount, Tiles } from './ui/Amount';
import { BankSyncRow, type SyncBank } from './widgets/Sync';
import { BestCardWidget } from './widgets/BestCard';
import { Widget } from './ui/Widget';
import { ArrangeAccounts } from './ArrangeAccounts';
import { AcctMark, Mark } from './Mark';
import { useWhose } from './whose';
import { ago, boughtFor, detailOf } from './Worth';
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
  /** Update balances: every one to type again; none on a phone allowed only to look. */
  updateAll?: () => void;
  /** Types one account's balance in again (its Update); none on a phone allowed only to look. */
  update?: (id: string) => void;
  /** Keeps the plan, for the accounts' order; none on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
  /** How Bank Sync stands; its setup on the homelab's own computer. None on a phone allowed only to look. */
  sync?: SyncBank;
  setUpBank?: () => void;
  bankSeen?: number;
}

/** Every account, in the sidebar's groups: its balance, when it was updated (in yellow once over a month), and its last
 * 90 days as a line; a click opens its page. */
export function AccountsPage({ v, ledger, open, add, updateAll, update, keep, sync, setUpBank, bankSeen }: AccountsProps) {
  const bankSync = sync && <BankSyncRow sync={sync} setUp={setUpBank} seen={bankSeen} />;
  const { who, shown, picker } = useWhose(v);
  const [arranging, setArranging] = useState(false);
  const list = grouped(shown);
  if (!v.plan.accounts?.length) {
    return <div class="fin fx-accounts"><div class="fx-board"><Widget title="Accounts" span="all" kind="finstart">
      {add ? <Rows kind="fx-rows"><Row lead={<Mark kind="checking" name="Accounts" />} title="Bank accounts, cards, and investments" end={<button class="small" onClick={add}>Add an account</button>} /></Rows>
        : <Empty>No accounts typed in yet.</Empty>}
      {bankSync}
    </Widget></div></div>;
  }
  if (arranging && keep) return <ArrangeAccounts v={v} keep={keep} done={() => setArranging(false)} />;
  const all = ledger?.transactions || [];
  const worths = list.flatMap((g) => g.accounts.map((a) => worthOf(v, a)));
  const own = worths.filter((n) => n > 0).reduce((t, n) => t + n, 0), owe = -worths.filter((n) => n < 0).reduce((t, n) => t + n, 0);
  return (
    <div class="fin fx-accounts">
      {picker}
      <div class="fx-board">
        {!list.length && <Widget title="Accounts" span="all"><Empty>None here.</Empty></Widget>}
        {!!list.length && <Widget title={who === 'ours' ? 'Shared accounts' : who ? `${v.plan.people!.find((p) => p.id === who)!.name}’s accounts` : 'All accounts'} span="all" kind="fx-acctsum" actions={(updateAll || keep) && <>
          {keep && (v.plan.accounts?.length || 0) > 1 && <button type="button" class="small" title="Put the accounts in your own order" onClick={() => setArranging(true)}>Arrange</button>}
          {updateAll && <button type="button" class="small" onClick={updateAll}>Update balances</button>}
        </>}>
          <Tiles items={[{ label: 'You own', value: <Amount value={own} form="whole" /> }, { label: 'You owe', value: <Amount value={owe} form="whole" /> }, { label: 'Together', value: <Amount value={own - owe} form="whole" /> }]} />
          {bankSync}
        </Widget>}
        {!!list.length && <div class="fx-acctcols">{sides(list).map((side, n) => <div key={n} class="fx-acctside">{side.map((g) => (
          <Widget key={g.key} title={g.name} span="all" kind="fx-acctgroup" actions={<strong class="fx-acctsumof"><Amount value={Math.abs(g.total)} form="whole" /></strong>}>
            <Rows kind="fx-rows">{g.accounts.map((a) => <AccountRow key={a.id} v={v} a={a} all={all} open={open} update={update} />)}</Rows>
          </Widget>
        ))}</div>)}</div>}
        <BestCardWidget v={shown} open={open} />
      </div>
    </div>
  );
}

/** The kinds in two columns, in their order, cut where the two come out nearest in height. */
function sides<T extends { accounts: finance.Account[] }>(list: T[]): T[][] {
  const tall = (part: T[]) => part.reduce((n, g) => n + g.accounts.length + 1.5, 0);
  const uneven = (at: number) => Math.abs(tall(list.slice(0, at)) - tall(list.slice(at)));
  let cut = 1;
  for (let at = 2; at < list.length; at++) if (uneven(at) < uneven(cut)) cut = at;
  return [list.slice(0, cut), list.slice(cut)].filter((side) => side.length);
}

export function AccountRow({ v, a, all, open, update }: { v: finance.View; a: finance.Account; all: finance.Transaction[]; open: (id: string) => void; update?: (id: string) => void }) {
  const day = updatedOn(a);
  const again = wantsUpdate(v, a);
  const late = again || (!!day && daysBetween(day, v.today) > staleDays);
  const said = day ? ago(day, v.today).replace(/^updated /i, '') : '';
  const when = said ? said[0].toUpperCase() + said.slice(1) : '';
  // When it was updated: said of one getting old, and of one with nothing else to say.
  const detail = () => detailOf(v, a), sub = sentence(() => (detail() && !late ? detail() : [when, detail()].filter(Boolean).join(' · ')));
  const { values } = balanceSeries(v, a, all, trendDays);
  const moved = values.some((x) => Math.abs(x - values[0]) >= 0.5);
  const w = worthOf(v, a);
  const row = <Row lead={<AcctMark a={a} />} title={a.name} sub={<span title={boughtFor(a) || undefined}>{sub}</span>} subTone={late ? 'warn' : ''}
    end={moved ? <span class="fx-accttrend" title={`Last ${trendDays} days`}><Spark values={values} w={96} h={24} title={`${a.name}, last ${trendDays} days`} /></span> : undefined}
    when={<Amount value={Math.abs(w)} form="full" />} whenPlain
    onOpen={() => open(a.id)} openLabel="open" />;
  if (!again || !update) return row;
  return <li class="fx-again"><Rows kind="fx-rows">{row}</Rows><button type="button" class="small" aria-label={`Update ${a.name}`} onClick={() => update(a.id)}>Update</button></li>;
}
