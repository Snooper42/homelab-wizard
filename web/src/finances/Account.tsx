import { sentence } from './ui/veil';
import { ArrangedBoard, Place } from './Arrange';
import { Blank } from './ui/Blank';
import { Crumbs } from '../parts/Crumbs';
import { useState } from 'preact/hooks';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Amount, Stat } from './ui/Amount';
import { AreaChart } from './ui/charts';
import { Widget } from './ui/Widget';
import { ago } from './Worth';
import { latest } from './widgets/Latest';
import { soon } from './widgets/ComingUp';
import { finds, TxMark, txTitle } from './Transactions';
import { AccountCards } from './Collection';
import { AccountHoldings, type InvestmentsProps } from './widgets/Investments';
import { startIn } from './forms/shared';
import { AcctMark, PayMark, Who } from './Mark';
import { LoanSection } from './Loan';
import { balanceAfter, balanceSeries, runsFrom, todayOf } from './model';
import { compact, daysBetween, dayShort, type Lookup, money, owed } from './money';

const kindName: Record<string, string> = { checking: 'Checking', savings: 'Savings', card: 'Credit card', investment: 'Investments', retirement: 'Retirement', loan: 'Loan', home: 'Home', car: 'Car', collectible: 'Collectible' };
export const spans: [string, string, number][] = [['30', '30 days', 30], ['90', '90 days', 90], ['365', 'A year', 365]];

export interface AccountProps {
  v: finance.View;
  L: Lookup;
  ledger: finance.Ledger | null;
  /** The account's id. */
  id: string;
  /** A phone: its cards one under another, as they come. */
  phone?: boolean;
  /** Back to Accounts. */
  done: () => void;
  /** Its form (Edit); none on a phone allowed only to look. */
  edit?: () => void;
  /** Update balances; none on a phone allowed only to look. */
  update?: () => void;
  /** Transactions, this account picked. */
  toTx: (f: { account: string }) => void;
  /** A transaction's form; none on a phone allowed only to look. */
  editTx?: (what: 'transaction', id?: string) => void;
  /** Ghostfolio's side of an investment account: add, change; none on a phone allowed only to look. */
  invest?: Omit<InvestmentsProps, 'v' | 'keep'>;
  /** Investments, every account together. */
  toInvestments: () => void;
  /** A card's own page, and the whole Collection. */
  openCard: (id: string) => void;
  toCollection: () => void;
  /** Adds a card to this account; none on a phone allowed only to look. */
  addCard?: () => void;
  readCard?: (name: string) => Promise<string>;
  /** Saves the ledger (a loan's links); none on a phone allowed only to look. */
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Saves the plan (a loan: a payment that pays it); none on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
}

export function AccountPage({ v, L, ledger, id, done, edit, update, toTx, editTx, saveLedger, keep, invest, toInvestments, openCard, toCollection, addCard, readCard, phone }: AccountProps) {
  const [span, setSpan] = useState('90');
  const [allAhead, setAllAhead] = useState(false);
  const a = (v.plan.accounts || []).find((x) => x.id === id);
  if (!a) return null; // Finances opens Accounts instead
  const owes = owed(a.kind);
  const all = ledger?.transactions || [];
  // Newest first, and on a day the one entered last first, as Transactions lists them.
  const mine = latest(all.filter((t) => t.account === a.id || t.to === a.id), Infinity);
  const days = spans.find(([k]) => k === span)![2];
  const { steps, values, runs } = balanceSeries(v, a, all, days);
  const low = values.reduce((m, x, i) => (x < values[m] ? i : m), 0);
  const thisMonth = mine.filter((t) => t.date.startsWith(v.today.slice(0, 7)));
  const into = (t: finance.Transaction) => (t.to === a.id ? -t.amount : t.amount);
  const cameIn = thisMonth.reduce((s, t) => s + Math.max(0, into(t)), 0), wentOut = thisMonth.reduce((s, t) => s + Math.min(0, into(t)), 0);
  const sub = [kindName[a.kind] || a.kind, ago(a.updated, v.today)].join(' · ');
  const ahead = comingFor(v, L, a);
  // A card's next payment: the plan's payment that pays it off (or into it), and what it pays that day.
  const due = a.kind === 'card' ? ahead.find((c) => c.pays) : undefined;
  return (
    <div class="fin fx-account">
      <div class="fx-accthead">
        <Crumbs trail={[{ label: 'Accounts', go: done }]} here={a.name} />
        <div class="fx-accttitle">
          <AcctMark a={a} size="lg" />
          <div class="grow"><h2>{a.name}</h2><p class="muted">{sub}</p></div>
          {(edit || update) && <span class="actions">{edit && <button class="btn" onClick={edit}>Edit</button>}{update && <button class="btn fx-primary" onClick={update}>Update balance</button>}</span>}
        </div>
      </div>
      <ArrangedBoard page={`finances.account.${a.kind}`} phone={phone}>
        <Widget title={owes ? 'Owed today' : a.kind === 'home' || a.kind === 'car' || a.kind === 'collectible' ? 'Worth today' : 'Balance today'} span="all" kind="fx-acctbalance"
          actions={<Segmented label="How far back" value={span} pick={setSpan} options={spans.map(([k, t]) => [k, t] as [string, string])} />}>
          <Stat size="lg" value={<Amount value={Math.abs(todayOf(v, a))} />}
            aside={thisMonth.length || due ? <dl class="fx-acctmonth">
              {due && <div class="fx-acctdue"><dt>Due {dayShort(due.date)}</dt><dd><Amount value={due.amount} form="full" /></dd></div>}
              {!!thisMonth.length && <><div><dt>Came in this month</dt><dd><Amount value={cameIn} sign tone="in" form="full" /></dd></div><div><dt>Went out</dt><dd><Amount value={wentOut} form="full" /></dd></div></>}
            </dl> : undefined} />
          <AreaChart values={values} xLabels={[0, Math.round(days / 2), days].map((i) => ({ i, label: i === days ? 'Today' : dayShort(steps[i]) }))} zero={false} height={180} format={compact}
            label={`${a.name}, ${owes ? 'owed' : 'held'} at the end of each day over the last ${spans.find(([k]) => k === span)![1].toLowerCase()}: lowest ${money(values[low])} on ${dayShort(steps[low])}, ${money(values[values.length - 1])} today`}
            tip={(i) => <><strong>{dayShort(steps[i])}</strong><br />{money(values[i])}</>} />
          <p class="fx-sub">{sentence(() => runs ? `Lowest ${money(values[low])}, ${dayShort(steps[low])}. Worked from the balance typed in ${dayShort(a.updated!)} through its transactions.` : 'From the balances typed in over time.')}</p>
        </Widget>
        {(a.kind === 'investment' || a.kind === 'retirement') && <Place id="holdings" title="Holdings"><AccountHoldings v={v} a={a} invest={invest} all={toInvestments} /></Place>}
        {a.kind === 'collectible' && <Place id="cards" title="Cards"><AccountCards v={v} a={a} open={openCard} all={toCollection} add={addCard} read={readCard} /></Place>}
        {a.kind === 'loan' && <Place id="loan" title="Loan"><LoanSection v={v} L={L} ledger={ledger} a={a} saveLedger={saveLedger} keepPlan={keep} /></Place>}
        {!!ahead.length && <Widget title="Coming up" span="all" kind="fx-acctcoming">
          <Rows kind="fx-rows">{ahead.slice(0, allAhead ? ahead.length : aheadFirst).map((c, i) => <Row key={c.date + i}
            lead={c.people ? <span class="fwhos">{c.people.map((id) => <Who key={id} name={L.person[id]?.name} n={L.order[id] ?? 0} />)}</span> : <PayMark x={L.payment[c.payment!]} />}
            title={c.people ? `${c.people.map((id) => L.person[id]?.name || id).join(' and ')}'s paycheck` : L.payment[c.payment!]?.name || c.payment}
            sub={`${soon(v.today, c.date)}, ${dayShort(c.date)}`} when={<Amount value={c.amount} sign tone={c.amount > 0 ? 'in' : ''} form="full" currency={a.currency} />} whenPlain />)}</Rows>
          {!allAhead && ahead.length > aheadFirst && <p class="fx-more"><button type="button" class="small" onClick={() => setAllAhead(true)}>Show all {ahead.length}</button></p>}
        </Widget>}
        {(!quiet.includes(a.kind) || !!mine.length) && <Place id="transactions" title="Transactions"><Register v={v} L={L} a={a} all={all} mine={mine} toTx={toTx} editTx={editTx} /></Place>}
      </ArrangedBoard>
    </div>
  );
}

/** Accounts mostly without transactions of their own: the list shows once one has some. */
const quiet = ['loan', 'investment', 'retirement', 'collectible', 'home', 'car'];

/** How many the register shows at first, and each Show more adds. */
export const registerPage = 25;
/** How many Coming up shows before Show all. */
export const aheadFirst = 6;
/** More transactions than this and they can be searched. */
const searchFrom = 8;
/** How far ahead Coming up reads: days. */
export const aheadDays = 31;

/** Something the plan has coming for an account: into it (a plus) or out of it (a minus), as the account sees it. */
export interface Coming {
  date: string;
  /** The plan's payment, by its id; none for a paycheck. */
  payment?: string;
  /** A paycheck's people, by their ids. */
  people?: string[];
  amount: number;
  /** It pays the account (a card's payoff, money into savings). */
  pays: boolean;
}

/** What the plan has coming for an account over the next month, soonest first: its bills and what moves into it out of
 * checking, a card's charges and its payoff, and for checking its paychecks too. */
export function comingFor(v: finance.View, L: Lookup, a: finance.Account): Coming[] {
  const out: Coming[] = [];
  const seen = new Set<string>();
  for (const d of [...(v.days || []), ...(v.later || [])]) {
    const n = daysBetween(v.today, d.date);
    if (n < 0 || n >= aheadDays || seen.has(d.date)) continue;
    seen.add(d.date);
    // The day's checking events: out of (or into) checking, and so into (or out of) the account at the other end.
    for (const e of d.events || []) {
      if (e.people?.length) {
        // A paycheck: into checking, unless every one of them is paid elsewhere.
        if (a.id === v.checking && e.people.every((id) => !L.person[id]?.account || L.person[id]?.account === v.checking)) out.push({ date: d.date, people: e.people, amount: e.amount, pays: false });
        continue;
      }
      const p = e.payment ? L.payment[e.payment] : undefined;
      if (!p) continue;
      if (a.id === v.checking && (!p.from || p.from === a.id)) out.push({ date: d.date, payment: p.id, amount: e.amount, pays: false });
      else if (p.card === a.id || p.to === a.id) out.push({ date: d.date, payment: p.id, amount: -e.amount, pays: true });
      else if (p.from === a.id) out.push({ date: d.date, payment: p.id, amount: -e.amount, pays: false });
    }
    // A card's own charges: bills charged to it that day.
    for (const e of d.charges || []) if (e.card === a.id && e.payment) out.push({ date: d.date, payment: e.payment, amount: e.amount, pays: false });
  }
  return out.filter((c) => Math.abs(c.amount) >= 0.005);
}

/** Every transaction of the account, newest first, with what it held (or owed) after each; Show more for the older. */
function Register({ v, L, a, all, mine, toTx, editTx }: { v: finance.View; L: Lookup; a: finance.Account; all: finance.Transaction[]; mine: finance.Transaction[];
  toTx: (f: { account: string }) => void; editTx?: (what: 'transaction', id?: string) => void }) {
  const [shown, setShown] = useState(registerPage);
  const [q, setQ] = useState('');
  // Worked from the balance typed in: after the newest, then back through each.
  const after: number[] = [];
  if (runsFrom(a) && mine.length) {
    const effect = (t: finance.Transaction) => (t.account === a.id ? t.amount : -t.amount) * (owed(a.kind) ? -1 : 1);
    let at = balanceAfter(a, all, mine[0].date > a.updated! ? mine[0].date : a.updated!);
    for (const t of mine) { after.push(at); at -= effect(t); }
  }
  // Each with its own balance after it, whatever is searched for.
  const found = mine.map((t, i) => ({ t, after: after[i] })).filter(({ t }) => finds(t, L, q));
  const into = (t: finance.Transaction) => (t.to === a.id ? -t.amount : t.amount);
  return (
    <Widget title="Transactions" span="all" kind="fx-acctlatest fx-register" open={mine.length ? () => toTx({ account: a.id }) : undefined} openLabel={`Open ${a.name}'s transactions`}
      actions={editTx ? <button type="button" class="small" onClick={() => { startIn(a.id); editTx('transaction'); }}>Add</button> : undefined}>
      {mine.length > searchFrom && <input type="search" class="fx-txsearch fx-acctsearch" value={q} placeholder="Search" aria-label={`Search ${a.name}'s transactions`} onInput={(e) => { setQ((e.target as HTMLInputElement).value); setShown(registerPage); }} />}
      {mine.length ? <>
        {!found.length && <Empty>Nothing found.</Empty>}
        <Rows kind="fx-rows">{found.slice(0, shown).map(({ t, after }) => {
          const what = t.splits?.length ? t.splits.map((sp) => sp.category).join(', ') : t.category || (t.to ? 'Transfer' : '');
          return <Row key={t.id} lead={<TxMark t={t} categories={v.categories} to={L.account[t.to === a.id ? t.account : t.to || '']} />} title={t.to === a.id ? `From ${L.account[t.account]?.name || 'another account'}` : txTitle(t, L)}
            sub={[t.date === v.today ? 'Today' : dayShort(t.date), what].filter(Boolean).join(' · ')}
            when={<span class="fx-whenstack"><Amount value={into(t)} sign={into(t) > 0} tone={into(t) > 0 && !t.to ? 'in' : ''} form="full" currency={a.currency} />
              {after !== undefined && <span class="fx-sub fx-runbal" title={owed(a.kind) ? 'Owed after it' : 'Balance after it'}><Amount value={after} form="full" currency={a.currency} /></span>}</span>} whenPlain
            onOpen={editTx ? () => editTx('transaction', t.id) : undefined} openLabel={editTx ? 'edit' : undefined} />;
        })}</Rows>
        {found.length > shown && <p class="fx-more"><button type="button" class="small" onClick={() => setShown(shown + registerPage * 2)}>Show more</button></p>}
      </> : <Blank icon="transactions">No transactions yet</Blank>}
    </Widget>
  );
}
