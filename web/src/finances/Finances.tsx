import { BudgetsWidget } from './widgets/Budgets';
import { ThisMonthWidget } from './widgets/ThisMonth';
import type { ComponentChildren } from 'preact';
import { CheckingWidget } from './widgets/Checking';
import { MoneyFlowWidget, SpendingWidget } from './widgets/Flow';
import { PaycheckWidget } from './widgets/Paycheck';
import { RenewingWidget } from './widgets/Subscriptions';
import { TrendWidget } from './widgets/Trend';
import { PostPayWidget } from './widgets/Ledger';
import { FireWidget } from './widgets/Fire';
import { GoalsWidget } from './widgets/Goals';
import { InvestmentsWidget, type InvestmentsProps } from './widgets/Investments';
import { Card } from '../parts/Card';
import { CardPage, CollectionPage } from './Collection';
import { render } from 'preact';
import { HideAmounts } from './ui/HideAmounts';
import { useEffect, useState } from 'preact/hooks';
import { MenuButton, type MenuItem } from '../parts/MenuButton';
import { aheadCsv, aheadName, monthName, monthPage, planJson, planName } from './exportData';
import { Segmented } from '../parts/Segmented';
import { Empty } from '../parts/Empty';
import type { What } from './Edit';
import { Calendar, showDay } from './Calendar';
import { Mark, setOwnLogos } from './Mark';
import { Widget } from './ui/Widget';
import { Amount } from './ui/Amount';
import { Row, Rows } from '../parts/Row';
import { AccountPage } from './Account';
import { AccountRow, AccountsPage } from './Accounts';
import { setCategories } from './hues';
import { type Running } from './homelab';
import { Reports } from './Reports';
import { showTransactions, Transactions } from './Transactions';
import { openOn, Pay, Recurring, type SaveSettings } from './Lists';
import { cardOf, daysBetween, dayShort, isoDay, type Lookup, lookup, setCurrency } from './money';
import { grouped } from './model';
import { Overview, type OverviewProps } from './Overview';
import { NetWorth } from './Worth';
import { mirrored } from '../mirror';

export interface FinancesProps {
  /** The plan read forward; null until it is read. */
  v: finance.View | null;
  /** What actually happened (the ledger); null until it is read. */
  ledger: finance.Ledger | null;
  /** Why it could not be read, and reading it again. */
  error?: string;
  retry: () => void;
  tab: string;
  setTab: (tab: string) => void;
  sel: number;
  pick: (i: number) => void;
  setSince: OverviewProps['setSince'];
  saveSettings: SaveSettings;
  /** Keeps the plan as it is given (Add to the plan); false when it failed. */
  keep: (plan: finance.Plan) => Promise<boolean>;
  /** Opens a form: one that exists by its id, or a new account of a kind. */
  edit: (what: What, id?: string, kind?: string) => void;
  /** The calendar feed's link (Pay › Paydays and money); on the computer only. */
  calendar?: () => Promise<string>;
  /** The apps running here, each with the paid services it stands in for (Recurring says which payments they do the job of). */
  running?: Running[];
  /** Wallos's subscriptions, read on a click (Recurring); on the computer, while Wallos runs. */
  fromWallos?: () => Promise<financeapps.Subscription[]>;
  /** Reads a receipt by its name: a phone allowed only to look shows it under its transaction. */
  readReceipt: (name: string) => Promise<string>;
  readCardPicture?: (name: string) => Promise<string>;
  /** Each card's prices over time, by its id. */
  readCardPrices?: () => Promise<Record<string, finance.Point[]>>;
  /** Update prices (TCGdex, on the click); none on a phone allowed only to look. */
  updatePrices?: () => Promise<cardprice.Result>;
  /** Keeps the ledger (a link to a planned payment, from Transactions); false when it failed. */
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Saves an export (Reports' CSV, the plan, what's ahead) and says where it went; "" when cancelled. */
  exportFile: (name: string, text: string) => Promise<string>;
  /** Opens a month's page to print (the browser prints it); on a phone, shared or downloaded. Says where it went. */
  printMonth: (name: string, html: string) => Promise<string>;
  /** Shown on a phone (the companion), not on the computer. */
  phone?: boolean;
  /** The group of accounts Net worth shows on its own (a sidebar balance), "" for all; and picking another. */
  group?: string;
  setGroup?: (group: string) => void;
  /** Hides every amount, or shows them again (the eye); none on a phone allowed only to look. */
  toggleHidden?: () => void;
  /** Investments: Read now and what it said; on the computer only. */
  investments?: Omit<InvestmentsProps, 'v' | 'keep'>;
}

const tabs: [string, string][] = [['overview', 'Dashboard'], ['calendar', 'Calendar'], ['transactions', 'Transactions'], ['budgets', 'Budgets'], ['reports', 'Reports'], ['recurring', 'Recurring'], ['pay', 'Paychecks'], ['goals', 'Goals'], ['accounts', 'Accounts'], ['worth', 'Net worth'], ['investments', 'Investments'], ['collection', 'Collection']];

const groups: [string, string, string[]][] = [['overview', 'Dashboard', ['overview']], ['spending', 'Spending', ['transactions', 'reports']],
  ['plan', 'Plan', ['calendar', 'recurring', 'pay', 'goals']], ['worth', 'Net worth', ['worth', 'accounts', 'investments', 'collection']]];
// An account's own page ("account:<id>") is under Accounts, a card's ("card:<id>") under its Collection.
const pageFor = (tab: string) => (tab.startsWith('account:') ? 'accounts' : tab.startsWith('card:') ? 'collection' : tab);
const groupOf = (tab: string) => groups.find(([, , pages]) => pages.includes(pageFor(tab))) || groups[0];
/** The page each tab was left on, so it opens there again (Plan on Paychecks); its first until one is. */
const leftOn: Record<string, string> = {};
const pageOf = (group: string) => leftOn[group] || groups.find(([k]) => k === group)![2][0];
/** Everything the ▾ beside the main action can add, in this order (the page's own main action left out). */
const addAll: [What, string][] = [['transaction', 'Add a transaction'], ['payment', 'Add a payment'], ['person', 'Add a paycheck'], ['account', 'Add an account'], ['goal', 'Add a goal'], ['card', 'Add a card']];
const adds: Record<string, [What, string]> = { overview: ['transaction', 'Add a transaction'], calendar: ['payment', 'Add a payment'], transactions: ['transaction', 'Add a transaction'], budgets: ['transaction', 'Add a transaction'], reports: ['transaction', 'Add a transaction'], recurring: ['payment', 'Add a payment'], pay: ['person', 'Add a paycheck'], accounts: ['account', 'Add an account'], worth: ['account', 'Add an account'], investments: ['account', 'Add an account'], goals: ['goal', 'Add a goal'], collection: ['card', 'Add a card'] };

/** The export choices and what the last one said ("Saved to …"), for the phone's Export menu and the computer's ▾. */
function useExport(v: finance.View | null, exportFile: FinancesProps['exportFile'], printMonth: FinancesProps['printMonth']) {
  const [said, setSaid] = useState('');
  if (!v) return { said, items: [] as MenuItem[] };
  const run = (go: () => Promise<string>) => async () => {
    setSaid('Saving…');
    try { setSaid(await go()); } catch (e) { setSaid(`Not saved: ${(e as Error)?.message || e}`); }
  };
  // The month here, not in UTC: toISOString would give the month before east of UTC+12 (New Zealand in summer).
  const month = (k: number) => { const d = new Date(v.today + 'T12:00:00'); d.setDate(1); d.setMonth(d.getMonth() + k); return isoDay(d).slice(0, 7); };
  const label = (m: string) => new Date(m + '-01T12:00:00').toLocaleDateString('en-US', { month: 'long' });
  const print = (k: number) => run(() => printMonth(monthName(month(k)), monthPage(v, month(k), 'Finances')));
  return { said, items: [
    { label: 'The plan, as JSON', onClick: run(() => exportFile(planName(v.today), planJson(v.plan))) },
    { label: 'The year ahead, as a spreadsheet (CSV)', onClick: run(() => exportFile(aheadName(v.today), aheadCsv(v))) },
    { label: `${label(month(0))}, to print`, onClick: print(0) },
    { label: `${label(month(1))}, to print`, onClick: print(1) },
  ] as MenuItem[] };
}

function ExportMenu({ exp }: { exp: ReturnType<typeof useExport> }) {
  return (
    <span class="fx-export">
      {exp.said && <span class="muted fx-exportsaid" role="status">{exp.said}</span>}
      <MenuButton label="Export" menuLabel="Export" title="Your plan and what's ahead, to keep, open in a spreadsheet, or print" items={exp.items} />
    </span>
  );
}

function FinancesScreen({ v, ledger, error, retry, tab, setTab, sel, pick, setSince, saveSettings, keep, edit: open, exportFile, printMonth, readReceipt, readCardPicture, readCardPrices, updatePrices, saveLedger, running, calendar, fromWallos, phone, toggleHidden, group, setGroup, investments }: FinancesProps) {
  // A card's payoff with each paycheck is no payment of its own: it opens the card's form.
  const edit = (what: What, id?: string, kind?: string) => (cardOf(id) ? open('account', cardOf(id)) : open(what, id, kind));
  const L = v ? lookup(v.plan) : null;
  setCurrency(v?.plan.currency);
  setOwnLogos(v?.plan.logos);
  setCategories(v?.categories);
  // An account's own page is under Accounts: its button adds an account too.
  const [what, label] = adds[pageFor(tab)] || adds.overview;
  const exp = useExport(v, exportFile, printMonth);
  // Where Transactions was opened from, filtered (a report's row, a Dashboard card), for its Back; a tab picked forgets it.
  const [from, setFrom] = useState('');
  // A card on a page opening something on that same page (Checking ahead a day on Calendar, Renewing soon or Where it goes a
  // list on Recurring): the page drawn afresh, since each reads what to open when it's first drawn.
  const [freshAt, setFreshAt] = useState(0);
  const fresh = () => setFreshAt((n) => n + 1);
  const toTx = (f: Parameters<typeof showTransactions>[0]) => { showTransactions(f); setFrom(tab); setTab('transactions'); };
  const pickTab = (t: string) => { setFrom(''); setTab(t); };
  // A page picked anywhere else (Finances' menu in the sidebar, Back and Forward) forgets where Transactions came from.
  useEffect(() => { if (tab !== 'transactions') setFrom(''); }, [tab]);
  // N adds a transaction from anywhere in Finances (not while typing, nor with a sheet open, nor on a phone allowed only
  // to look): the quickest way in.
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'n' || e.metaKey || e.ctrlKey || e.altKey || e.repeat || !v || v.readOnly) return;
      const at = document.activeElement as HTMLElement | null;
      if (at && (at.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(at.tagName))) return;
      if (document.querySelector('.sheet:not([hidden]), dialog[open]')) return;
      if (!document.getElementById('finRoot')?.checkVisibility?.()) return;
      e.preventDefault();
      edit('transaction');
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  }, [v]);
  if (groupOf(tab)[2].includes(tab)) leftOn[groupOf(tab)[0]] = tab;
  const back = from && from !== 'transactions' ? { label: tabs.find(([k]) => k === from)?.[1] || from, go: () => pickTab(from) } : undefined;
  const ro = !!v?.readOnly;
  // Every number reads from the balances typed in (the oldest of checking's
  // and the cards'), with what has happened since: a week old, they say so.
  const age = v?.typed ? daysBetween(v.typed, v.today) : -1;
  const lead = (age < 0 ? (phone ? 'Typed in by you, kept on your homelab' : 'Typed in by you, kept on this machine')
    : age === 0 ? 'Balances from today' : `Balances from ${dayShort(v.typed)}, with what's happened since` + (age >= 7 ? `: ${age} days ago${ro ? '' : ', bring them up to date with Update balances'}` : ''))
    + (ro ? ' · view only' : '');
  const addBtn = <button class="btn fx-primary" onClick={() => edit(what)} disabled={!v} title={what === 'transaction' ? 'Add a transaction (N)' : undefined}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>{label}</button>;
  const updateBtn = !!v?.plan.accounts?.length && <button class="btn" onClick={() => edit('balances')}>Update balances</button>;
  const eye = toggleHidden && v && <HideAmounts hidden={!!v.plan.hideAmounts} toggle={toggleHidden} small={!phone} />;
  return (
    <>
      {phone ? <div class="row header">
        <div><h1>Finances</h1><p class={'lead' + (age >= 7 ? ' warn' : '')}>{lead}</p></div>
        {/* Export on its own, before the toolbar's capsule: it wraps by itself on a narrow screen, and the capsule keeps to what fits.
            The two share a box at the header's top, level by their middles. */}
        <div class="fx-headtools">
          {v && <ExportMenu exp={exp} />}
          {ro && v?.plan.hideAmounts && <div class="toolbar"><span class="pill">Amounts hidden</span></div>}
          {!ro && <div class="toolbar">{eye}{updateBtn}{addBtn}</div>}
        </div>
      </div>
        : <>
          <h1 class="sr">Finances</h1>
          <div class="fx-topbar">
            <div class="toolbar fx-addsplit">{addBtn}<MenuButton cls="btn fx-primary fx-addmore" disabled={!v} menuLabel="Add and more"
              title="Add something else, update balances, or export"
              label={null}
              items={[...addAll.filter(([w]) => w !== what).map(([w, l]) => ({ label: l, onClick: () => edit(w) })),
                ...(v?.plan.accounts?.length ? [{ label: 'Update balances', onClick: () => edit('balances') }] : []),
                ...exp.items.map((x) => ({ ...x, label: x.label.startsWith('The ') ? `Export the${x.label.slice(3)}` : `Print ${x.label.replace(', to print', '')}` }))]} /></div>
            <div id="finTopPeriod" class="fx-topperiod" />
            <div class="fx-topicons">
              {exp.said && <span class="muted fx-exportsaid" role="status">{exp.said}</span>}
              {eye}
              {pageFor(tab) === 'overview' && <button type="button" class="iconbtn fx-arrangebtn" aria-label="Arrange the Dashboard" title="Arrange the Dashboard: move, resize or hide its cards"
                onClick={() => dispatchEvent(new Event('homelab:arrange'))}>
                <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4" /></svg>
              </button>}
            </div>
          </div>
          {age >= 7 && <p class="lead warn fx-stale">{lead}</p>}
        </>}
      {/* On the computer, Finances' menu in the sidebar picks the page (FinMenu); the phone keeps its tabs. */}
      {phone && <Segmented label="View" value={groupOf(tab)[0]} pick={(g) => pickTab(pageOf(g))} options={groups.map(([k, label]) => [k, label] as [string, string])} />}
      {phone && groupOf(tab)[2].length > 1 && <div class="fx-subtabs"><Segmented label={groupOf(tab)[1]} value={pageFor(tab)} pick={pickTab} options={tabs.filter(([k]) => groupOf(tab)[2].includes(k))} /></div>}
      <div class="finbody">
        {!v && error ? <Empty>The finances file could not be read: {error} <button class="small" onClick={retry}>Try again</button></Empty>
          : !v ? <Empty>Reading…</Empty>
          : ro ? <View v={v} L={L} phone={phone} ledger={ledger} setTab={setTab} toTx={toTx} back={back} exportFile={exportFile} readReceipt={readReceipt} readCardPicture={readCardPicture} readCardPrices={readCardPrices} running={running} tab={tab} sel={sel} pick={pick} openWorth={() => setTab('worth')} openSubscriptions={() => { openOn('subscriptions'); setTab('recurring'); }} openRecurring={(f?: string) => { if (f) openOn(f); setTab('recurring'); }} openTransactions={() => toTx({})} showIn={toTx} openCalendar={(day?: string) => { if (day) showDay(day); setTab('calendar'); }} openPay={() => setTab('pay')} openAccount={(id: string) => setTab(`account:${id}`)} group={group} setGroup={setGroup} />
          : tab === 'calendar' ? <>{!phone && <PageCards><CheckingWidget v={v} L={L!} sel={Math.max(0, sel)} openDay={(day) => { showDay(day); fresh(); }} /></PageCards>}<Calendar key={freshAt} v={v} L={L} ledger={ledger} edit={(w, id) => edit(w, id)} /></>
          : tab === 'transactions' ? <Transactions v={v} L={L} ledger={ledger} edit={(w, id) => edit(w, id)} saveLedger={saveLedger} keep={keep} logos={!phone} bank={!phone && !mirrored()} back={back} summary={phone} />
          : tab === 'budgets' ? <div class="fin"><div class="fx-board"><ThisMonthWidget v={v} ledger={ledger} /><BudgetsWidget v={v} edit={() => edit('budgets')} show={(category, month) => toTx({ category, month })} /></div></div>
          : tab === 'reports' ? <>{!phone && <PageCards><TrendWidget v={v} ledger={ledger} openDay={(day) => { showDay(day); setTab('calendar'); }} openAccount={(id) => setTab(`account:${id}`)} /></PageCards>}<Reports v={v} ledger={ledger} exportFile={exportFile} open={toTx} flow={!phone && <MoneyFlowWidget v={v} L={L!} ledger={ledger} edit={(w, id) => edit(w, id)} />} /></>
          : tab === 'recurring' ? <>{!phone && <PageCards><RenewingWidget v={v} L={L!} edit={(w, id) => edit(w, id)} all={() => { openOn('subscriptions'); fresh(); }} /><SpendingWidget v={v} L={L!} openKind={(f) => { openOn(f); fresh(); }} /></PageCards>}<Recurring key={freshAt} v={v} L={L} edit={edit} keep={keep} running={running} fromWallos={fromWallos} /></>
          : tab === 'pay' ? <>{!phone && <PageCards><PaycheckWidget v={v} L={L!} sel={Math.max(0, sel)} edit={(w, id) => edit(w, id)} /></PageCards>}<Pay v={v} L={L} edit={edit} saveSettings={saveSettings} keep={keep} calendar={calendar} /></>
          : tab.startsWith('account:') ? <AccountPage v={v} L={L} ledger={ledger} id={tab.slice(8)} done={() => setTab('accounts')} edit={() => edit('account', tab.slice(8))} update={() => edit('balances')} toTx={toTx} editTx={(w, id) => edit(w, id)} saveLedger={saveLedger} keep={keep} />
          : tab === 'accounts' ? <AccountsPage v={v} L={L} ledger={ledger} open={(id) => setTab('account:' + id)} add={() => edit('account')} ahead={<PostPayWidget v={v} L={L!} sel={Math.min(Math.max(0, sel), v.periods.length - 1)} pick={pick} update={() => edit('balances')} />} />
          : tab === 'worth' ? <NetWorth v={v} L={L} edit={edit} open={(id) => setTab('account:' + id)} keep={keep} group={group} setGroup={setGroup} />
          : tab === 'investments' ? <InvestmentsPage v={v} ledger={ledger} keep={keep} invest={investments} open={(id) => setTab('account:' + id)} add={() => edit('account')} />
          : tab === 'goals' ? <GoalsPage v={v} L={L!} edit={(w, id) => edit(w, id)} keep={keep} />
          : tab === 'collection' ? <CollectionPage v={v} open={(id) => setTab('card:' + id)} edit={(id) => edit('card', id)} read={readCardPicture} update={updatePrices} />
          : tab.startsWith('card:') ? <CardPage v={v} id={tab.slice(5)} done={() => setTab('collection')} edit={() => edit('card', tab.slice(5))} read={readCardPicture} prices={readCardPrices} />
          : <Overview v={v} L={L} ledger={ledger} sel={sel} pick={pick} setSince={ro ? undefined : setSince} keep={ro ? undefined : keep} saveLedger={ro ? undefined : saveLedger} add={(w, k) => edit(w, undefined, k)} edit={(w, id) => edit(w, id)} openWorth={() => setTab('worth')} openInvestments={() => setTab('investments')} openGoals={() => setTab('goals')} openSubscriptions={() => { openOn('subscriptions'); setTab('recurring'); }} openRecurring={(f?: string) => { if (f) openOn(f); setTab('recurring'); }} openTransactions={() => toTx({})} openBudgets={phone ? undefined : () => setTab('budgets')} showIn={toTx} openCalendar={(day?: string) => { if (day) showDay(day); setTab('calendar'); }} openPay={() => setTab('pay')} openAccount={(id: string) => setTab(`account:${id}`)} phone={phone} />}
      </div>
    </>
  );
}

/** A view as a phone allowed only to look draws it: the same, without a way to change anything (an export changes nothing). */
function View({ v, L, phone, ledger, setTab, toTx, back, tab, sel, pick, openWorth, openSubscriptions, openRecurring, openTransactions, showIn, openCalendar, openPay, openAccount, exportFile, readReceipt, readCardPicture, readCardPrices, running, group, setGroup }: { v: finance.View; L: Lookup; phone?: boolean; ledger: finance.Ledger | null; setTab: (tab: string) => void; toTx: (f: Parameters<typeof showTransactions>[0]) => void; back?: { label: string; go: () => void }; exportFile: FinancesProps['exportFile']; readReceipt: FinancesProps['readReceipt']; readCardPicture?: FinancesProps['readCardPicture']; readCardPrices?: FinancesProps['readCardPrices']; running?: Running[]; tab: string; sel: number; pick: (i: number) => void; openWorth: () => void; openSubscriptions: () => void; openRecurring: (filter?: string) => void; openTransactions: () => void; showIn: (f: Parameters<typeof showTransactions>[0]) => void; openCalendar: (day?: string) => void; openPay: () => void; openAccount: (id: string) => void; group?: string; setGroup?: (group: string) => void }) {
  return tab === 'calendar' ? <Calendar v={v} L={L} ledger={ledger} />
    : tab === 'transactions' ? <Transactions v={v} L={L} ledger={ledger} readReceipt={readReceipt} back={back} />
    : tab === 'reports' ? <Reports v={v} ledger={ledger} exportFile={exportFile} open={toTx} flow={!phone && <MoneyFlowWidget v={v} L={L} ledger={ledger} />} />
    : tab === 'recurring' ? <Recurring v={v} L={L} running={running} />
    : tab === 'pay' ? <Pay v={v} L={L} />
    : tab.startsWith('account:') ? <AccountPage v={v} L={L} ledger={ledger} id={tab.slice(8)} done={() => setTab('accounts')} toTx={toTx} />
    : tab === 'accounts' ? <AccountsPage v={v} L={L} ledger={ledger} open={(id) => setTab('account:' + id)} ahead={<PostPayWidget v={v} L={L} sel={Math.min(Math.max(0, sel), v.periods.length - 1)} pick={pick} />} />
    : tab === 'worth' ? <NetWorth v={v} L={L} open={(id) => setTab('account:' + id)} group={group} setGroup={setGroup} />
    : tab === 'investments' ? <InvestmentsPage v={v} ledger={ledger} open={(id) => setTab('account:' + id)} />
    : tab === 'goals' ? <GoalsPage v={v} L={L} />
    : tab === 'collection' ? <CollectionPage v={v} open={(id) => setTab('card:' + id)} read={readCardPicture} />
    : tab.startsWith('card:') ? <CardPage v={v} id={tab.slice(5)} done={() => setTab('collection')} read={readCardPicture} prices={readCardPrices} />
    : <Overview v={v} L={L} ledger={ledger} sel={sel} pick={pick} openWorth={openWorth} openInvestments={() => setTab('investments')} openGoals={() => setTab('goals')} openSubscriptions={openSubscriptions} openRecurring={openRecurring} openTransactions={openTransactions} showIn={showIn} openCalendar={openCalendar} openPay={openPay} openAccount={openAccount} phone={phone} />;
}

function PageCards({ children }: { children: ComponentChildren }) {
  return <div class="fin fx-pagecards"><div class="fx-board">{children}</div></div>;
}

/** Investments, a screen of its own: what Ghostfolio says each account holds; with nothing read from it, the investment
 * and retirement accounts as typed in. */
function InvestmentsPage({ v, ledger, keep, invest, open, add }: { v: finance.View; ledger: finance.Ledger | null; keep?: FinancesProps['keep']; invest?: FinancesProps['investments'];
  open: (id: string) => void; add?: () => void }) {
  const g = grouped(v).find((x) => x.key === 'investments');
  const held = (v.plan.accounts || []).some((a) => a.holdings?.length);
  if (!g && !held && !invest) return <div class="fin"><Card kind="finstart"><Empty>No investments yet.</Empty></Card></div>;
  return (
    <div class="fin fx-investpage">
      <div class="fx-board">
        <InvestmentsWidget v={v} keep={keep} {...invest} />
        {!held && (g ? <Widget title={<>Accounts <span class="fx-sub"><Amount value={g.total} form="whole" /></span></>} span="all" kind="fx-acctgroup">
          <Rows kind="fx-rows">{g.accounts.map((a) => <AccountRow key={a.id} v={v} a={a} all={ledger?.transactions || []} open={open} />)}</Rows>
        </Widget> : add && <Widget title="Accounts" span="all" kind="finstart">
          <Rows kind="fx-rows"><Row lead={<Mark kind="investment" name="Investments" />} title="A brokerage or retirement account" end={<button class="small" onClick={add}>Add an account</button>} /></Rows>
        </Widget>)}
      </div>
    </div>
  );
}

/** Goals, a screen of its own: each goal and what it needs, then financial independence. Add a goal is the page's own
 * main button, so the card doesn't say it again. */
function GoalsPage({ v, L, edit, keep }: { v: finance.View; L: Lookup; edit?: (what: 'goal', id?: string) => void; keep?: FinancesProps['keep'] }) {
  return (
    <div class="fin fx-goalspage">
      <div class="fx-board">
        <GoalsWidget v={v} L={L} edit={edit} own />
        <FireWidget v={v} L={L} keep={keep} />
      </div>
    </div>
  );
}

export function mountFinances(el: Element, props: FinancesProps) { render(<FinancesScreen {...props} />, el); }

/** A menu line's icon, drawn in the sidebar's stroke. */
const menuIcons: Record<string, string> = {
  overview: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
  transactions: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
  budgets: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10zM12 11a1 1 0 1 0 0 2 1 1 0 0 0 0-2z',
  bills: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM12 7v8M14.5 8.5H10.8a1.6 1.6 0 0 0 0 3.2h2.4a1.6 1.6 0 0 1 0 3.2H9.5',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4',
  goals: 'M5 21V4M5 4h12l-2.5 4L17 12H5',
  investments: 'M4 20h16M7 16v-5M12 16V7M17 16v-8',
  accounts: 'M3 9l9-5 9 5M5 9v9M10 9v9M14 9v9M19 9v9M3 20h18',
  worth: 'M3 17l6-6 4 4 8-8M15 7h6v6',
  collection: 'M7 3h10v18H7zM10 7h4',
  reports: 'M12 3a9 9 0 1 0 9 9h-9zM15 3.5A9 9 0 0 1 20.5 9H15z',
};

const menu: { key: string; label: string; pages: string[]; sub?: [string, string][] }[] = [
  { key: 'overview', label: 'Dashboard', pages: ['overview'] },
  { key: 'transactions', label: 'Transactions', pages: ['transactions'] },
  { key: 'budgets', label: 'Budgets', pages: ['budgets'] },
  { key: 'bills', label: 'Bills & paychecks', pages: ['recurring', 'pay'], sub: [['recurring', 'Recurring'], ['pay', 'Paychecks']] },
  { key: 'calendar', label: 'Calendar', pages: ['calendar'] },
  { key: 'goals', label: 'Goals', pages: ['goals'] },
  { key: 'accounts', label: 'Accounts', pages: ['accounts'] },
  { key: 'worth', label: 'Net worth', pages: ['worth'] },
  { key: 'investments', label: 'Investments', pages: ['investments'] },
  { key: 'collection', label: 'Collection', pages: ['collection'] },
  { key: 'reports', label: 'Reports', pages: ['reports'] },
];
/** The page a part opens on: the one it was left on, else its first. */
const lastOf = (pages: string[]) => pages.find((t) => Object.values(leftOn).includes(t)) || pages[0];

function FinMenu({ tab, setTab }: { tab: string; setTab: (t: string) => void }) {
  const here = pageFor(tab);
  return (
    <ul class="finmenu" aria-label="Finances">
      {menu.map((m) => {
        const open = m.pages.includes(here);
        return (
          <li key={m.key}>
            <button type="button" class={'finmenuitem' + (open ? ' on' : '')} aria-current={open && !m.sub ? 'page' : undefined}
              onClick={() => setTab(m.sub ? lastOf(m.pages) : m.pages[0])}>
              <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={menuIcons[m.key]} /></svg><span>{m.label}</span>
            </button>
            {open && m.sub && <ul class="finsubmenu">{m.sub.map(([t, label]) => (
              <li key={t}><button type="button" class={'finmenuitem sub' + (here === t ? ' on' : '')} aria-current={here === t ? 'page' : undefined} onClick={() => setTab(t)}>{label}</button></li>
            ))}</ul>}
          </li>
        );
      })}
    </ul>
  );
}

/** Finances' menu, into the sidebar (index.html's #finMenu); the sidebar shows it only while Finances does, on the computer. */
export function mountFinMenu(el: Element, props: { tab: string; setTab: (t: string) => void }) { render(<FinMenu {...props} />, el); }
