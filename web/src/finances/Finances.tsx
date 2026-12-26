import { Blank, pageIcons } from './ui/Blank';
import { arrange as startArranging, ArrangedBoard, Place } from './Arrange';
import { startIn } from './forms/shared';
import type { SyncBank } from './widgets/Sync';
import { BudgetsWidget } from './widgets/Budgets';
import { leftToBudget } from './budgetPlan';
import { ThisMonthWidget } from './widgets/ThisMonth';
import type { ComponentChildren } from 'preact';
import { CheckingWidget } from './widgets/Checking';
import { MonthBillsWidget } from './widgets/MonthBills';
import { WaitingHome } from './widgets/WaitingHome';
import type { Bare, Held } from './waiting';
import { PackedBoard } from './ui/Packed';
import { holdStill } from './ui/steady';
import { MoneyFlowWidget, SpendingWidget } from './widgets/Flow';
import { RenewingWidget } from './widgets/Subscriptions';
import { TrendWidget } from './widgets/Trend';
import { FireWidget } from './widgets/Fire';
import { GoalsWidget } from './widgets/Goals';
import { InvestTrends } from './widgets/InvestTrends';
import { InvestmentsWidget, type InvestmentsProps } from './widgets/Investments';
import { Card } from '../parts/Card';
import { CardPage, CollectionPage } from './Collection';
import { render } from '../parts/guard';
import { HideAmounts } from './ui/HideAmounts';
import { CalcButton } from '../parts/Calculator';
import { useEffect, useState } from 'preact/hooks';
import { Segmented } from '../parts/Segmented';
import { SideDropdown } from '../parts/SideMenu';
import { MenuButton, type MenuItem } from '../parts/MenuButton';
import { aheadCsv, aheadName, monthName, monthPage, planJson, planName } from './exportData';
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
import { Reports, showReport } from './Reports';
import { showTransactions, Transactions } from './Transactions';
import { openOn, Pay, Recurring, type SaveSettings } from './Lists';
import { cardOf, daysBetween, dayShort, isoDay, type Lookup, lookup, setCurrency } from './money';
import { grouped } from './model';
import { Overview, type OverviewProps } from './Overview';
import { NetWorth } from './Worth';
import { mirrored } from '../mirror';
import { arrange, useSideKept } from '../parts/sideOrder';

export interface FinancesProps {
  /** The plan read forward; null until it is read. */
  v: finance.View | null;
  /** What actually happened (the ledger); null until it is read. */
  ledger: finance.Ledger | null;
  /** Why it could not be read, and reading it again. */
  error?: string;
  /** The transactions couldn't be read: why, and reading them again. */
  unread?: { why: string; again: () => void };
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
  /** Offers the iPhone's Apple Pay Shortcut (Transactions › Manage): not on a member's phone, whose Finances are their own. */
  applePay?: boolean;
  /** Transactions added on this phone, waiting for home to answer. */
  waiting?: Held['items'];
  /** The made-up household is shown in place of the real one, and turning it on or off (none where it isn't offered). */
  demo?: boolean;
  setDemo?: (on: boolean) => void;
  /** Opened away from home: what this phone knows by name, to add one with. */
  awayWith?: Bare | null;
  /** The apps running here, each with the paid services it stands in for (Recurring says which payments they do the job of). */
  running?: Running[];
  /** Wallos's subscriptions, read on a click (Recurring); on the computer, while Wallos runs. */
  fromWallos?: () => Promise<financeapps.Subscription[]>;
  /** Reads a receipt by its name: a phone allowed only to look shows it under its transaction. */
  readReceipt: (name: string) => Promise<string>;
  readCardPicture?: (name: string) => Promise<string>;
  /** Each card's prices over time, by its id. */
  /** Reads a plan forward without keeping it (Paychecks' forecast). */
  tryPlan?: (plan: finance.Plan) => Promise<finance.View>;
  readCardPrices?: () => Promise<Record<string, finance.Point[]>>;
  /** Update prices (TCGdex, on the click); none on a phone allowed only to look. */
  updatePrices?: () => Promise<cardprice.Result>;
  /** Keeps the ledger (a link to a planned payment, from Transactions); false when it failed. */
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Saves an export (Reports' CSV, the plan, what's ahead) and says where it went; "" when cancelled. */
  exportFile: (name: string, text: string) => Promise<string>;
  /** Opens a month's page to print (the browser prints it); on a phone, shared or downloaded. Says where it went. */
  printMonth: (name: string, html: string) => Promise<string>;
  /** Shown on a phone (the companion), not on the computer: what it may do there (no bank, no logo service, files saved
   *  rather than opened). */
  phone?: boolean;
  /** A bank connected no longer lets the homelab in (on the computer). */
  bankAgain?: boolean;
  /** How the bank's daily read stands, anywhere, and how many times its sheet has closed. */
  bankStands?: SyncBank;
  bankSeen?: number;
  /** Sync now, on a phone or another computer (the host's window has From the bank). */
  sync?: SyncBank;
  /** The phone's compact layout (its dropdown, its own dashboard): the web page on a narrow screen. A wider browser (an iPad,
   *  a laptop) draws the desktop app's, with Finances' menu in the sidebar. */
  compact?: boolean;
  /** The group of accounts Net worth shows on its own (a sidebar balance), "" for all; and picking another. */
  group?: string;
  setGroup?: (group: string) => void;
  /** Hides every amount, or shows them again (the eye); none on a phone allowed only to look. */
  toggleHidden?: () => void;
  /** Investments: Read now and what it said; on the computer only. */
  investments?: Omit<InvestmentsProps, 'v' | 'keep'>;
}

/** Every page: its name, and what its main button adds. */
const pageList: [string, string, [What, string]][] = [['overview', 'Dashboard', ['transaction', 'Add a transaction']], ['calendar', 'Calendar', ['payment', 'Add a payment']],
  ['transactions', 'Transactions', ['transaction', 'Add a transaction']], ['budgets', 'Budgets', ['transaction', 'Add a transaction']], ['reports', 'Reports', ['transaction', 'Add a transaction']],
  ['recurring', 'Recurring', ['payment', 'Add a payment']], ['pay', 'Paychecks', ['person', 'Add a paycheck']], ['goals', 'Goals', ['goal', 'Add a goal']],
  ['accounts', 'Accounts', ['account', 'Add an account']], ['worth', 'Net worth', ['account', 'Add an account']], ['investments', 'Investments', ['account', 'Add an account']],
  ['collection', 'Collection', ['card', 'Add a card']]];
const tabs: [string, string][] = pageList.map(([k, label]) => [k, label]);

/** The page asked for; an account's or a card's that is gone (removed, the demo ended, Finances begun again) is the list it was in. */
const stillThere = (v: finance.View, tab: string) => {
  const [page, id] = [tab.slice(0, tab.indexOf(':')), tab.slice(tab.indexOf(':') + 1)];
  if (page === 'account' && !(v.plan.accounts || []).some((a) => a.id === id)) return 'accounts';
  if (page === 'card' && !(v.plan.collection || []).some((c) => c.id === id)) return 'collection';
  return tab;
};
// An account's own page ("account:<id>") is under Accounts, a card's ("card:<id>") under its Collection.
const pageFor = (tab: string) => (tab.startsWith('account:') ? 'accounts' : tab.startsWith('card:') ? 'collection' : tab);
/** Which of Bills & paychecks' pages it was left on, so it opens there again. */
let billsOn = 'recurring';
/** Everything the ▾ beside the main action can add, in this order (the page's own main action left out). */
const addAll: [What, string][] = [['transaction', 'Add a transaction'], ['payment', 'Add a payment'], ['person', 'Add a paycheck'], ['account', 'Add an account'], ['goal', 'Add a goal'], ['card', 'Add a card'], ['score', 'Add a credit score']];
const adds: Record<string, [What, string]> = Object.fromEntries(pageList.map(([k, , add]) => [k, add]));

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

function FinancesScreen({ v, demo, setDemo, waiting, awayWith, ledger, error, unread, retry, tab: asked, setTab, sel, pick, setSince, saveSettings, keep, edit: open, exportFile, printMonth, readReceipt, readCardPicture, tryPlan, readCardPrices, updatePrices, saveLedger, running, calendar, applePay, fromWallos, phone, sync, bankAgain, compact, toggleHidden, group, setGroup, investments, bankStands, bankSeen }: FinancesProps) {
  const tab = v ? stillThere(v, asked) : asked;
  // A card's payoff with each paycheck is no payment of its own: it opens the card's form.
  const edit = (what: What, id?: string, kind?: string) => (cardOf(id) ? open('account', cardOf(id)) : open(what, id, kind));
  const L = v ? lookup(v.plan) : null;
  setCurrency(v?.plan.currency);
  setOwnLogos(v?.plan.logos, v?.plan.logosPicked);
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
  const bills = tab === 'recurring' || tab === 'calendar' || tab === 'pay';
  if (bills) billsOn = tab;
  const back = from && from !== 'transactions' ? { label: tabs.find(([k]) => k === from)?.[1] || from, go: () => pickTab(from) } : undefined;
  const ro = !!v?.readOnly;
  // Every number reads from the balances typed in (the oldest of checking's and the cards'), with what has happened since.
  // One a week old says so on itself, with its Update (AccountRow, PaycheckWidget): no banner over the page.
  const age = v?.typed ? daysBetween(v.typed, v.today) : -1;
  const lead = (age < 0 ? (phone ? 'Typed in by you, kept on your homelab' : 'Typed in by you, kept on this machine')
    : age === 0 ? 'Balances from today' : `Balances from ${dayShort(v.typed)}`)
    + (ro ? ' · view only' : '');
  // Every page, once. On a phone allowed only to look, what changes anything is left out (may) and the cards beside a page
  // aren't drawn; a page it doesn't show (look: false) is the Dashboard.
  const may = <T,>(x: T): T | undefined => (ro ? undefined : x);
  const editAs = (w: What, id?: string) => edit(w, id);
  const openRecurring = (f?: string) => { if (f) openOn(f); setTab('recurring'); };
  const openCalendar = (day?: string) => { if (day) showDay(day); setTab('calendar'); };
  const openAccount = (id: string) => setTab(`account:${id}`);
  // Drawn by a call, not as a component of its own: one made afresh each time would start each page over.
  const page = (v: finance.View, L: Lookup) => {
    const id = tab.slice(tab.indexOf(':') + 1);
    const pages: Record<string, { cards?: ComponentChildren; page: ComponentChildren; look?: false }> = {
      calendar: { cards: <CheckingWidget v={v} L={L} sel={Math.max(0, sel)} openDay={(day) => { showDay(day); fresh(); }} />,
        page: <Calendar key={may(freshAt)} v={v} L={L} ledger={ledger} edit={may(editAs)} /> },
      transactions: { page: <Transactions unread={!!unread} sync={may(sync)} v={v} L={L} ledger={ledger} edit={may(editAs)} readReceipt={ro ? readReceipt : undefined} saveLedger={may(saveLedger)} keep={may(keep)} logos={may(!phone)} tap={may(applePay)} bank={may(!phone && !mirrored())} bankAgain={bankAgain} back={back} phone={compact} /> },
      budgets: { page: <div class="fin"><ArrangedBoard page="finances.budgets" phone={compact}><Place id="month" title="This month"><ThisMonthWidget v={v} ledger={ledger} /></Place><Place id="budgets" title="Budgets"><BudgetsWidget v={v} table={!compact} plan={leftToBudget(v, L, ledger)} edit={may(() => edit('budgets'))} keep={may(keep)} show={(category, month) => toTx({ category, month })} /></Place></ArrangedBoard></div> },
      // The report first; one account's balance, looked back at, under its figures and flow.
      reports: { page: <Reports unread={!!unread} phone={compact} lookBack={<TrendWidget v={v} ledger={ledger} openDay={(day) => { showDay(day); setTab('calendar'); }} openAccount={openAccount} />} v={v} ledger={ledger} keep={may(keep)} exportFile={exportFile} open={toTx} flow={<MoneyFlowWidget v={v} L={L} ledger={ledger} edit={may(editAs)} />} /> },
      recurring: { cards: <><MonthBillsWidget v={v} /><RenewingWidget v={v} L={L} edit={editAs} all={() => { openOn('subscriptions'); fresh(); }} /><SpendingWidget v={v} L={L} openKind={(f) => { openOn(f); fresh(); }} /></>,
        page: <>{compact && <PageCards><MonthBillsWidget v={v} /></PageCards>}<Recurring key={may(freshAt)} phone={compact} v={v} L={L} edit={may(edit)} keep={may(keep)} running={running} fromWallos={may(fromWallos)} /></> },
      pay: { page: <Pay phone={compact} sel={Math.min(Math.max(0, sel), v.periods.length - 1)} pick={pick} tryPlan={may(tryPlan)} update={may((id: string) => edit('balances', id))} ledger={ledger} v={v} L={L} edit={may(edit)} saveSettings={may(saveSettings)} keep={may(keep)} calendar={may(calendar)} tryChange={may(() => edit('whatif', undefined, 'forecast'))} /> },
      account: { page: <AccountPage phone={compact} v={v} L={L} ledger={ledger} id={id} done={() => setTab('accounts')} edit={may(() => edit('account', id))} update={may(() => edit('balances', id))} toTx={toTx} editTx={may(editAs)} saveLedger={may(saveLedger)} keep={may(keep)}
        invest={may(investments)} toInvestments={() => setTab('investments')} openCard={(c) => setTab('card:' + c)} toCollection={() => setTab('collection')} addCard={may(() => { startIn(id); edit('card'); })} readCard={readCardPicture} /> },
      accounts: { page: <AccountsPage v={v} L={L} ledger={ledger} open={(id) => setTab('account:' + id)} add={may(() => edit('account'))} update={may((id: string) => edit('balances', id))} updateAll={may(() => edit('balances'))} keep={may(keep)} sync={may(bankStands)} setUpBank={may(() => edit('connect'))} bankSeen={bankSeen} /> },
      worth: { page: <NetWorth phone={compact} v={v} L={L} edit={may(edit)} open={(id) => setTab('account:' + id)} keep={may(keep)} group={group} setGroup={setGroup} /> },
      investments: { page: <InvestmentsPage v={v} ledger={ledger} keep={may(keep)} invest={may(investments)} open={(id) => setTab('account:' + id)} add={may(() => edit('account'))} /> },
      goals: { page: <GoalsPage phone={compact} v={v} L={L} edit={may(editAs)} keep={may(keep)} tryChange={may(() => edit('whatif'))} /> },
      collection: { page: <CollectionPage v={v} open={(id) => setTab('card:' + id)} edit={may((id: string) => edit('card', id))} read={readCardPicture} update={may(updatePrices)} /> },
      card: { page: <CardPage v={v} id={id} done={() => setTab('collection')} edit={may(() => edit('card', id))} read={readCardPicture} prices={readCardPrices} /> },
      overview: { page: <Overview v={v} tryDemo={demo ? undefined : setDemo && (() => setDemo(true))} L={L} ledger={ledger} sel={sel} pick={pick} setSince={may(setSince)} keep={may(keep)} saveLedger={may(saveLedger)} add={may((w: What, k?: string) => edit(w, undefined, k))} edit={may(editAs)}
        openWorth={() => setTab('worth')} openInvestments={() => setTab('investments')} openGoals={() => setTab('goals')} openLastMonth={() => { showReport('last'); setTab('reports'); }} openLastYear={() => { showReport('before'); setTab('reports'); }} openSubscriptions={() => { openOn('subscriptions'); setTab('recurring'); }} openRecurring={openRecurring}
        openTransactions={() => toTx({})} openBudgets={may(compact ? undefined : () => setTab('budgets'))} showIn={toTx} openCalendar={openCalendar} openPay={() => setTab('pay')} openAccount={openAccount} phone={compact} /> },
    };
    const at = pages[tab.startsWith('account:') ? 'account' : tab.startsWith('card:') ? 'card' : tab];
    const p = at && !(ro && at.look === false) ? at : pages.overview;
    return <>{!compact && !ro && p.cards && <PageCards>{p.cards}</PageCards>}{p.page}</>;
  };
  // A phone's says Add alone, beside the title; what it adds is its name to a screen reader, and the page it is on.
  const addBtn = <button class="btn fx-primary" aria-label={compact ? label : undefined} onClick={() => edit(what)} disabled={!v} title={what === 'transaction' ? 'Add a transaction (N)' : undefined}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>{compact ? label.split(' ')[0] : label}</button>;
  const addSplit = <div class="toolbar fx-addsplit">{addBtn}<MenuButton cls="btn fx-primary fx-addmore" disabled={!v} menuLabel="Add and more"
              title="Add something else, update balances, or export"
              label={null}
              items={[...addAll.filter(([w]) => w !== what).map(([w, l]) => ({ label: l, onClick: () => edit(w) })),
                ...(v?.plan.accounts?.length ? [{ label: 'Update balances', onClick: () => edit('balances') }] : []),
                ...(demo ? [] : exp.items.map((x) => ({ ...x, label: x.label.startsWith('The ') ? `Export the${x.label.slice(3)}` : `Print ${x.label.replace(', to print', '')}` }))),
                ...(setDemo ? [{ label: demo ? 'Turn off the demo' : 'Try it with made-up numbers', onClick: () => setDemo(!demo) }] : [])]} /></div>;
  const eye = toggleHidden && v && <HideAmounts hidden={!!v.plan.hideAmounts} toggle={toggleHidden} small={!compact} />;
  return (
    <>
      {compact ? <div class="row header">
        <div><h1>Finances</h1><p class="lead">{lead}</p></div>
        {/* As on the computer: one Add, its ▾ holding everything else (another thing, Update balances, the exports). */}
        <div class="fx-headtools">
          {ro && v?.plan.hideAmounts && <span class="pill">Amounts hidden</span>}
          <CalcButton cls="btn" />
          {!ro && eye}
          {ro ? v && <ExportMenu exp={exp} /> : !awayWith && addSplit}
          {!ro && exp.said && <span class="muted fx-exportsaid" role="status">{exp.said}</span>}
        </div>
      </div>
        : <>
          <div class="fx-topbar">
            <h1>{titleOf(tab)}</h1>
            <div id="finTopPeriod" class="fx-topperiod" />
            {bills && v && <div class="fx-topperiod fx-billview"><Segmented label="Bills & paychecks" value={tab} options={[['recurring', 'List'], ['calendar', 'Calendar'], ['pay', 'Paychecks']]} pick={pickTab} /></div>}
            <div class="fx-topicons">
              {exp.said && <span class="muted fx-exportsaid" role="status">{exp.said}</span>}
              {v && (['overview', 'reports', 'pay', 'worth', 'budgets', 'goals'].includes(tab) || tab.startsWith('account:')) && <button type="button" class="iconbtn fx-arrangebtn" aria-label={tab === 'overview' ? 'Arrange the Dashboard' : 'Arrange this page'} title="Move, resize or hide its cards"
                onClick={() => startArranging('finances')}>
                <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4" /></svg>
              </button>}
              {!awayWith && addSplit}
              {eye}
            </div>
          </div>
        </>}
      {/* On the computer and a wide browser, Finances' menu in the sidebar picks the page (FinMenu); a narrow phone has the same pages in one dropdown. */}
      {compact && <div class="fintabs"><SideDropdown label="Finances" items={phoneMenu} here={lineFor(tab)} pick={pickTab} /></div>}
      {demo && <div class="fx-demo" role="status"><strong>Demo</strong><span>Made-up numbers</span>{setDemo && <button type="button" class="small" onClick={() => setDemo(false)}>Turn off</button>}</div>}
      <div class="finbody">
        {waiting && (!v || pageFor(tab) === 'overview' || tab === 'transactions') && <WaitingHome items={waiting} accounts={(v ? v.plan.accounts : awayWith?.accounts) || []} categories={(v || awayWith)?.categories} open={(id) => open('transaction', id)} add={awayWith ? () => open('transaction') : undefined} />}
        {!v && awayWith ? null : !v && error ? <Empty>The finances file could not be read: {error} <button class="small" onClick={retry}>Try again</button></Empty>
          : !v ? <Empty>Reading…</Empty>
          : <>{unread && !ledger && <div class="fin fx-unread"><Card kind="finnote" role="alert"><span class="grow"><strong>Transactions can't be read.</strong> {unread.why}</span><button type="button" class="small" onClick={unread.again}>Try again</button></Card></div>}
            {compact && bills && tab !== 'pay' && <div class="fx-billview"><Segmented label="Bills as" value={tab} options={[['recurring', 'List'], ['calendar', 'Calendar']]} pick={pickTab} /></div>}{page(v, L!)}</>}
      </div>
    </>
  );
}

function PageCards({ children }: { children: ComponentChildren }) {
  return <div class="fin fx-pagecards"><PackedBoard>{children}</PackedBoard></div>;
}

/** Investments, a screen of its own: what Ghostfolio says each account holds; with nothing read from it, the investment
 * and retirement accounts as typed in. */
function InvestmentsPage({ v, ledger, keep, invest, open, add }: { v: finance.View; ledger: finance.Ledger | null; keep?: FinancesProps['keep']; invest?: FinancesProps['investments'];
  open: (id: string) => void; add?: () => void }) {
  const g = grouped(v).find((x) => x.key === 'investments');
  const held = (v.plan.accounts || []).some((a) => a.holdings?.length);
  if (!g && !held && !invest) return <div class="fin"><Card kind="finstart"><Blank icon="investments">No investments yet</Blank></Card></div>;
  return (
    <div class="fin fx-investpage">
      <div class="fx-board">
        <InvestmentsWidget v={v} keep={keep} {...invest} />
        {!held && (g ? <Widget title={<>Accounts <span class="fx-sub"><Amount value={g.total} form="whole" /></span></>} span="all" kind="fx-acctgroup">
          <Rows kind="fx-rows">{g.accounts.map((a) => <AccountRow key={a.id} v={v} a={a} all={ledger?.transactions || []} open={open} />)}</Rows>
          <InvestTrends v={v} accounts={g.accounts} />
        </Widget> : add && <Widget title="Accounts" span="all" kind="finstart">
          <Rows kind="fx-rows"><Row lead={<Mark kind="investment" name="Investments" />} title="A brokerage or retirement account" end={<button class="small" onClick={add}>Add an account</button>} /></Rows>
        </Widget>)}
      </div>
    </div>
  );
}

/** Goals, a screen of its own: each goal and what it needs, then financial independence. Add a goal is the page's own
 * main button, so the card doesn't say it again. */
function GoalsPage({ v, L, edit, keep, tryChange, phone }: { phone?: boolean; v: finance.View; L: Lookup; edit?: (what: 'goal', id?: string, kind?: string) => void; keep?: FinancesProps['keep']; tryChange?: () => void }) {
  return (
    <div class="fin fx-goalspage">
      <ArrangedBoard page="finances.goals" phone={phone}>
        <Place id="goals" title="Goals"><GoalsWidget v={v} L={L} edit={edit} keep={keep} own /></Place>
        <Place id="fire" title="Financial independence"><FireWidget v={v} L={L} keep={keep} tryChange={tryChange} /></Place>
      </ArrangedBoard>
    </div>
  );
}

export function mountFinances(el: HTMLElement, props: FinancesProps) { holdStill(el); render(<FinancesScreen {...props} />, el); }

/** A menu line's icon, drawn in the sidebar's stroke. */

const menu: { key: string; label: string; pages: string[]; sub?: [string, string][] }[] = [
  { key: 'overview', label: 'Dashboard', pages: ['overview'] },
  { key: 'transactions', label: 'Transactions', pages: ['transactions'] },
  { key: 'budgets', label: 'Budgets', pages: ['budgets'] },
  // One line, whichever of its pages shows: List | Calendar | Paychecks are in the page's top bar, so the lines under it
  // never move (the owner, Dec 24). A phone's dropdown lists its two pages.
  { key: 'bills', label: 'Bills & paychecks', pages: ['recurring', 'calendar', 'pay'], sub: [['recurring', 'Recurring'], ['pay', 'Paychecks']] },
  { key: 'goals', label: 'Goals', pages: ['goals'] },
  { key: 'accounts', label: 'Accounts', pages: ['accounts'] },
  { key: 'worth', label: 'Net worth', pages: ['worth'] },
  { key: 'investments', label: 'Investments', pages: ['investments'] },
  { key: 'collection', label: 'Collection', pages: ['collection'] },
  { key: 'reports', label: 'Reports', pages: ['reports'] },
];
/** The same pages for a phone's dropdown, one under another: a part with two pages is both. */
const phoneMenu = menu.flatMap((m) => (m.sub || [[m.pages[0], m.label]]).map(([key, label]) => ({ key, label, icon: pageIcons[m.key] })));

/** The menu's line a page is under: the calendar is Recurring's. */
const lineFor = (tab: string) => (pageFor(tab) === 'calendar' ? 'recurring' : pageFor(tab));

/** The page's name alone, as Library's pages have; the Dashboard is Finances. */
function titleOf(tab: string): string {
  const part = menu.find((m) => m.pages.includes(lineFor(tab)));
  return !part || part.key === 'overview' ? 'Finances' : part.label;
}

function FinMenu({ tab, setTab }: { tab: string; setTab: (t: string) => void }) {
  const here = lineFor(tab);
  useSideKept();
  return (
    <ul class="finmenu" aria-label="Finances">
      {arrange('finances', '', menu, (m) => ({ key: m.key, label: m.label, icon: pageIcons[m.key], keep: m.key === 'overview' })).map((m) => {
        const open = m.pages.includes(here);
        return (
          <li key={m.key}>
            <button type="button" class={'finmenuitem' + (open ? ' on' : '')} aria-current={open ? 'page' : undefined}
              onClick={() => setTab(m.sub ? billsOn : m.pages[0])}>
              <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={pageIcons[m.key]} /></svg><span>{m.label}</span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

/** Finances' menu, into the sidebar (index.html's #finMenu); the sidebar shows it only while Finances does, on the computer and a wide browser. */
export function mountFinMenu(el: Element, props: { tab: string; setTab: (t: string) => void }) { render(<FinMenu {...props} />, el); }
