import { ScoresNow } from './widgets/Scores';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { PostPayWidget } from './widgets/AddUp';
import { Mark } from './Mark';
import { Widget } from './ui/Widget';
import type { Lookup } from './money';
import { CheckingWidget } from './widgets/Checking';
import { InvestSummaryWidget } from './widgets/InvestSummary';
import { LeadWidget } from './widgets/Now';
import { PricesWidget } from './widgets/Prices';
import { MonthReviewWidget } from './widgets/MonthReview';
import { ChaseWidget } from './widgets/Chase';
import { RecurringWidget } from './widgets/Recurring';
import { AveragesWidget } from './widgets/Averages';
import { CashFlowWidget, MoneyFlowWidget, SpendingWidget } from './widgets/Flow';
import { PaycheckWidget, paydayTitle, periodTitle } from './widgets/Paycheck';
import { keepBy, PeriodBar, type PeriodBarProps, type PeriodBy, pickedOf, readBy } from './widgets/Period';
import { PastWidget } from './widgets/Past';
import { PlannedWidget } from './widgets/Planned';
import { monthPeriods, pastPeriods } from './model';
import { dayLong, dayShort, isoDay, parseDay } from './money';
import { dayText } from '../format';
import { useEffect, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { RenewingWidget } from './widgets/Subscriptions';
import { BudgetsWidget, toWatch } from './widgets/Budgets';
import { NetWorthWidget } from './widgets/Worth';
import { SinceWidget, type SinceState } from './widgets/Ledger';
import { ComingUpWidget } from './widgets/ComingUp';
import { GoalsWidget } from './widgets/Goals';
import { LatestWidget } from './widgets/Latest';
import { useParts } from './ui/Parts';
import { SafeWidget } from './widgets/Safe';
import { ReviewWidget } from './widgets/Review';
import { PaceWidget } from './widgets/Pace';
import { SpentWidget } from './widgets/Spent';
import { InsightsWidget } from './widgets/Insights';
import { TrendWidget } from './widgets/Trend';
import { ArrangedBoard, type Slot } from './Arrange';
import type { showTransactions } from './Transactions';

/** What the dashboard draws; add, edit, and setSince are left out on a phone allowed only to look, so it offers no way to change anything. */
export interface OverviewProps {
  v: finance.View;
  L: Lookup;
  /** The period picked: 0 is now, 1 the next paycheck. */
  sel: number;
  pick: (i: number) => void;
  add?: (what: 'account' | 'person' | 'payment' | 'transaction', kind?: string) => void;
  /** Opens a payment's form, a goal's (the phone's Goals), or a transaction's (from the money flow). */
  edit?: (what: 'payment' | 'goal' | 'transaction' | 'balances', id: string) => void;
  /** The ledger, for a real month's money flow; null until it is read. */
  ledger?: finance.Ledger | null;
  /** Says what became of a paycheck or payment taken as done: counted, waiting (it comes today), or a bill the balance has already. */
  setSince?: (keys: string[], state: SinceState) => Promise<boolean>;
  /** Keeps the plan (a subscription's new price); left out on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
  /** Keeps the ledger (a transaction to review taken or fixed); left out on a phone allowed only to look. */
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Shows Net worth. */
  openWorth: () => void;
  /** Opens Investments, and Goals: each a screen of its own. */
  openInvestments?: () => void;
  openGoals?: () => void;
  /** Opens Reports on the month before this one. */
  openLastMonth?: () => void;
  openLastYear?: () => void;
  /** Shows Recurring's Subscriptions. */
  openSubscriptions?: () => void;
  /** Shows Recurring: a typical month, payment by payment; with a filter, on those payments (Bills, Cards…). */
  openRecurring?: (filter?: string) => void;
  /** Shows Transactions filtered (a category of this month's spending). */
  showIn?: (f: Parameters<typeof showTransactions>[0]) => void;
  /** Shows Transactions (and its budgets). */
  openTransactions?: () => void;
  openBudgets?: () => void;
  /** Shows the Calendar, on a day when one is given (the checking chart's). */
  openCalendar?: (day?: string) => void;
  /** Shows Paychecks: each pay period ahead. */
  openPay?: () => void;
  /** Shows an account's own page. */
  openAccount?: (id: string) => void;
  /** Drawn on a phone (the companion): what is coming up first, and the goals. */
  phone?: boolean;
  /** Shows a made-up household instead; none where it isn't offered. */
  tryDemo?: () => void;
}

/** The phone's Dashboard, a part at a time: what today asks for first, then the paycheck, the spending, and what it is all worth. */
type DashPart = 'today' | 'paycheck' | 'spending' | 'worth';

function StartThree({ v, add, tryDemo }: { v: finance.View; add: NonNullable<OverviewProps['add']>; tryDemo?: () => void }) {
  const acct = (v.plan.accounts || []).find((a) => a.kind === 'checking');
  const person = (v.plan.people || [])[0];
  const bill = (v.plan.payments || [])[0];
  const row = (done: string, lead: preact.ComponentChildren, title: string, sub: string, label: string, onAdd: () => void) => (
    <Row lead={lead} title={done ? `✓ ${done}` : title} sub={done ? 'Done' : sub} end={done ? undefined : <button class="small" onClick={onAdd}>{label}</button>} />
  );
  return (
    <Widget title="Start with three things" span="all" kind="finstart">
      <Rows kind="fx-rows">
        {row(acct?.name || '', <Mark kind="checking" name="Checking" />, 'Your checking account', 'Where paychecks land and bills come out', 'Add an account', () => add('account', 'checking'))}
        {row(person ? `${person.name}'s paycheck` : '', <Mark kind="savings" name="Pay" />, 'Who gets paid, and when', 'Every other Friday, the 26th, twice a month', 'Add a paycheck', () => add('person'))}
        {row(bill?.name || '', <Mark kind="home" name="Bills" />, 'What comes out each month', 'The mortgage, the car, subscriptions, a card\u2019s balance', 'Add a payment', () => add('payment'))}
      </Rows>
      {tryDemo && !acct && !person && <p class="fx-trydemo"><button type="button" class="small" onClick={tryDemo}>Try it with made-up numbers</button></p>}
    </Widget>
  );
}

const startedThree = (v: finance.View) => !!v.plan.people?.length && !!v.plan.payments?.length;

/** Whose paycheck: "Alex", "Alex and Jordan". */
const paidWhom = (ids: string[], L: Lookup) => ids.map((id) => L.person[id]?.name || id).join(' and ');

function TopPeriod({ bar }: { bar: PeriodBarProps | null }) {
  useEffect(() => {
    const slot = document.getElementById('finTopPeriod');
    if (slot) render(bar ? <PeriodBar {...bar} bare /> : null, slot);
  });
  useEffect(() => () => { const slot = document.getElementById('finTopPeriod'); if (slot) render(null, slot); }, []);
  return null;
}

export function Overview({ v, tryDemo, L, sel, pick, add, edit, setSince, keep, saveLedger, ledger, openWorth, openInvestments, openGoals, openLastMonth, openLastYear, openSubscriptions, openRecurring, openTransactions, openBudgets, openCalendar, openPay, openAccount, showIn, phone }: OverviewProps) {
  // The period bar: by paycheck (now and the paychecks ahead, the plan's; before now, what happened, from the ledger)
  // or by month (before this one from the ledger, this one so far and then the plan, after it the plan).
  const [by, setByState] = useState<PeriodBy>(readBy);
  const { months, now: thisMonth } = monthPeriods(v);
  const [monthAt, setMonthAt] = useState(thisMonth);
  const setBy = (b: PeriodBy) => { keepBy(b); setByState(b); };
  const parts = useParts<DashPart>(phone, 'Dashboard', [['today', 'Today'], ['paycheck', 'Paycheck'], ['spending', 'Spending'], ['worth', 'Worth']]);
  const past = pastPeriods(v);
  const picked = pickedOf(v, past, sel);
  const month = by === 'month' ? months[Math.max(0, Math.min(monthAt, months.length - 1))] : undefined;
  const was = by === 'pay' && picked < 0 ? past[-picked - 1] : undefined;
  const p = by === 'pay' && picked >= 0 ? v.periods[picked] : undefined;
  const bar: PeriodBarProps | null = month
    ? { by, setBy, title: dayText(parseDay(month.start), { month: 'long', year: 'numeric' }),
      dates: `${dayShort(month.start)} – ${dayShort(month.last)}`,
      say: month.when === 'past' ? 'what happened' : month.when === 'now' ? 'so far, then the plan' : 'the plan',
      step: (d) => setMonthAt(Math.max(0, Math.min(months.length - 1, monthAt + d))), canBack: monthAt > 0, canOn: monthAt < months.length - 1,
      today: () => setMonthAt(thisMonth), atToday: monthAt === thisMonth }
    : p || was ? { by, setBy, title: phone ? (p ? periodTitle(p, L) : paydayTitle(was!.pay, L)) : p?.now ? 'Now' : `${paidWhom((p ? p.pay! : was!.pay).people, L)}'s paycheck`,
      dates: phone ? (p ? `${dayShort(p.start)} – ${dayShort(p.last)}${p.now ? ', from today' : ''}` : `${dayShort(was!.start)} – ${dayShort(was!.last)}, what happened`)
        : `${dayLong(p ? p.start : was!.start)} – ${dayLong(p ? p.last : was!.last)}`,
      say: p?.now ? 'from today' : was ? 'what happened' : '',
      step: (d) => pick(picked + d), canBack: picked > -past.length, canOn: picked < v.periods.length - 1, today: () => pick(0), atToday: picked === 0 }
    : null;
  // The cards the period picked puts in the paycheck card's place, and the days the spending ring reads.
  const read = month ? (month.when === 'ahead' ? undefined : { start: month.start, last: month.when === 'now' ? v.today : month.last }) : was;
  const spentDays = month ? (month.when === 'past' ? { from: month.start, to: month.last } : undefined) : was && { from: was.start, to: was.last };
  if (!v.plan.accounts?.length && !v.plan.people?.length && !add) return <div class="fin"><Card kind="finstart"><Empty>Nothing typed in yet.</Empty></Card></div>;
  if (!v.plan.accounts?.length && !v.plan.people?.length) {
    return <div class="fin"><div class="fx-board"><StartThree v={v} add={add} tryDemo={tryDemo} /></div></div>;
  }
  return (
    <div class="fin">
      {add && !startedThree(v) && <div class="fx-board"><StartThree v={v} add={add} /></div>}
      {/* The three things say it while they show; otherwise the note does (on a phone that only looks too). */}
      {!v.checking && !(add && !startedThree(v)) && (
        <Card kind="finnote" role="status">
          <Mark kind="checking" name="Checking" />
          <span class="grow"><strong>No checking account yet.</strong> Paychecks land in it and payments come out of it, so until there is one every balance below reads $0.00.</span>
          {add && <button class="small" onClick={() => add('account', 'checking')}>Add your checking account</button>}
        </Card>
      )}
      {parts.bar}
      {bar && phone && parts.shows('paycheck') && <PeriodBar {...bar} />}
      {!phone && <TopPeriod bar={bar} />}
      {phone ? <ArrangedBoard phone slots={([
        // First on a phone: what came round today is a tap each, before the ones typed in.
        { id: 'postpay', part: 'today', title: 'After payday', width: 'full', node: <PostPayWidget v={v} L={L} update={edit && ((id) => edit('balances', id))} /> },
        { id: 'safe', part: 'today', title: 'Safe to spend', width: 'full', node: <SafeWidget v={v} L={L} /> },
        { id: 'missing', part: 'today', title: 'Recurring', width: 'full', node: <RecurringWidget v={v} L={L} ledger={ledger} saveLedger={saveLedger} keep={keep} edit={add && (() => add('transaction'))} /> },
        { id: 'chase', part: 'today', title: 'To chase', width: 'full', node: <ChaseWidget v={v} L={L} ledger={ledger} saveLedger={saveLedger} keep={keep} edit={edit} /> },
        { id: 'monthreview', part: 'today', title: 'Last month in review', width: 'full', node: <MonthReviewWidget v={v} ledger={ledger} open={openLastMonth} openYear={openLastYear} see={showIn && ((f) => showIn({ ...f, month: f.month || `year:${Number(v.today.slice(0, 4)) - 1}` }))} /> },
        { id: 'since', part: 'today', title: 'Since the balances', width: 'full', node: !!v.since?.length && <SinceWidget v={v} L={L} set={setSince} /> },
        { id: 'prices', part: 'today', title: 'New prices', width: 'full', node: <PricesWidget v={v} L={L} keep={keep} /> },
        { id: 'averages', part: 'today', title: "Bills' averages", width: 'full', node: <AveragesWidget v={v} L={L} keep={keep} /> },
        { id: 'comingup', part: 'today', title: 'Coming up', width: 'full', node: phone && <ComingUpWidget few={5} v={v} L={L} calendar={openCalendar} /> },
        { id: 'goals', part: 'worth', title: 'Goals', width: 'full', node: phone && <GoalsWidget v={v} L={L} edit={edit && ((w, id) => edit(w, id!))} all={openGoals || openWorth} /> },
        { id: 'nowphone', part: 'paycheck', title: "Left after this paycheck's bills", width: 'full', node: phone && <LeadWidget v={v} L={L} sel={p ? picked : 0} open={openPay} /> },
        { id: 'past', part: 'paycheck', title: 'What happened', width: 'full', node: read && <PastWidget v={v} L={L} past={read} title={month?.when === 'now' ? 'So far this month' : undefined} ledger={ledger} edit={edit} /> },
        { id: 'planned', part: 'paycheck', title: 'The plan', width: 'full', node: month && month.when !== 'past' && (() => {
          // The plan's days, from tomorrow for this month (today's are in So far), or the whole month after it.
          const from = month.when === 'now' ? isoDay(new Date(parseDay(v.today).getTime() + 864e5)) : month.start;
          return from <= month.last && <PlannedWidget v={v} L={L} title={month.when === 'now' ? 'Still to come' : 'The plan'} start={from} last={month.last} edit={edit} />;
        })() },
        { id: 'paycheck', part: 'paycheck', title: 'This paycheck', width: 'full', node: p && <PaycheckWidget brief v={v} L={L} sel={picked} edit={edit} open={openPay} update={edit && ((id) => edit('balances', id))} /> },
        { id: 'checking', part: 'paycheck', title: 'Checking ahead', width: 'half', node: <CheckingWidget v={v} L={L} sel={p ? picked : -1} openDay={openCalendar} /> },
        { id: 'trend', part: 'worth', title: 'Looking back', width: 'full', node: <TrendWidget v={v} ledger={ledger} openDay={openCalendar} openAccount={openAccount} /> },
        { id: 'budgets', part: 'today', title: 'Budgets to watch', width: 'half', node: <BudgetsWidget v={v} only={toWatch} title="Budgets to watch" span={1} open={openTransactions} show={showIn && ((category, month) => showIn({ category, month }))} /> },
        { id: 'insights', part: 'today', title: 'Worth a look', width: 'half', node: <InsightsWidget v={v} ledger={ledger} show={showIn} /> },
        { id: 'pace', part: 'spending', title: 'Spending so far', width: 'half', node: <PaceWidget v={v} ledger={ledger} open={showIn} /> },
        { id: 'spent', part: 'spending', title: 'Spent this month', width: 'half', node: <SpentWidget v={v} ledger={ledger} open={showIn} /> },
        { id: 'latest', part: 'spending', title: 'Latest transactions', width: 'half', node: <LatestWidget v={v} L={L} ledger={ledger} edit={edit} all={openTransactions} count={4} /> },
        { id: 'cashflow', part: 'spending', title: 'Cash flow', width: 'half', node: <CashFlowWidget v={v} L={L} open={openRecurring && (() => openRecurring())} ledger={ledger} showIn={showIn} /> },
        { id: 'spending', part: 'spending', title: 'Where it goes', width: 'half', node: <SpendingWidget v={v} L={L} open={openRecurring && (() => openRecurring())} openKind={openRecurring} /> },
        { id: 'networth', part: 'worth', title: 'Net worth', width: 'full', node: <NetWorthWidget v={v} open={openWorth} /> },
        { id: 'credit', part: 'worth', title: 'Credit scores', width: 'full', node: <ScoresNow v={v} L={L} open={openWorth} /> },
      ] as (Slot & { part: DashPart })[]).filter((c) => parts.shows(c.part))} />
        : <ArrangedBoard kind="fx-dash" slots={[
        { id: 'postpay', title: 'After payday', width: 'full', node: !was && (!month || month.when === 'now') && <PostPayWidget v={v} L={L} update={edit && ((id) => edit('balances', id))} /> },
        { id: 'review', title: 'To review', width: 'full', node: ledger && saveLedger && <ReviewWidget v={v} L={L} ledger={ledger} save={saveLedger} keep={keep} few={3} all={openTransactions} /> },
        { id: 'monthreview', title: 'Last month in review', width: 'full', node: <MonthReviewWidget v={v} ledger={ledger} open={openLastMonth} openYear={openLastYear} see={showIn && ((f) => showIn({ ...f, month: f.month || `year:${Number(v.today.slice(0, 4)) - 1}` }))} /> },
        { id: 'since', title: 'Since the balances', width: 'full', node: !!v.since?.length && <SinceWidget v={v} L={L} set={setSince} /> },
        { id: 'missing', title: 'Recurring', width: 'full', node: <RecurringWidget v={v} L={L} ledger={ledger} saveLedger={saveLedger} keep={keep} edit={add && (() => add('transaction'))} /> },
        { id: 'chase', title: 'To chase', width: 'full', node: <ChaseWidget v={v} L={L} ledger={ledger} saveLedger={saveLedger} keep={keep} edit={edit} /> },
        { id: 'prices', title: 'New prices', width: 'full', node: <PricesWidget v={v} L={L} keep={keep} /> },
        { id: 'averages', title: "Bills' averages", width: 'full', node: <AveragesWidget v={v} L={L} keep={keep} /> },
        { id: 'safe', title: 'Safe to spend', width: 'full', node: !was && (!month || month.when === 'now') && <SafeWidget v={v} L={L} /> },
        { id: 'now', title: "Left after this paycheck's bills", width: 'full', node: <LeadWidget v={v} L={L} sel={p ? picked : 0} open={openPay} /> },
        { id: 'latest', title: 'Latest transactions', width: 'third', node: !read && <LatestWidget v={v} L={L} ledger={ledger} edit={edit} all={openTransactions} count={9} /> },
        { id: 'past', title: 'What happened', width: 'full', node: read && <PastWidget v={v} L={L} past={read} title={month?.when === 'now' ? 'So far this month' : undefined} ledger={ledger} edit={edit} /> },
        { id: 'planned', title: 'The plan', width: 'full', node: month && month.when !== 'past' && (() => {
          const from = month.when === 'now' ? isoDay(new Date(parseDay(v.today).getTime() + 864e5)) : month.start;
          return from <= month.last && <PlannedWidget v={v} L={L} title={month.when === 'now' ? 'Still to come' : 'The plan'} start={from} last={month.last} edit={edit} />;
        })() },
        { id: 'networth', title: 'Net worth', width: 'third', node: <NetWorthWidget v={v} open={openWorth} /> },
        { id: 'cashflow', title: 'Cash flow', width: 'third', node: <CashFlowWidget v={v} L={L} open={openRecurring && (() => openRecurring())} ledger={ledger} showIn={showIn} /> },
        { id: 'pace', title: 'Spending so far', width: 'third', node: !was && (!month || month.when === 'now') && <PaceWidget v={v} ledger={ledger} open={showIn} /> },
        { id: 'spent', title: 'Where the money went', width: 'third', node: !(month?.when === 'ahead') && <SpentWidget v={v} ledger={ledger} open={showIn} days={spentDays} title={spentDays ? undefined : 'Where the money went'} /> },
        { id: 'comingup', title: 'Coming up', width: 'third', node: <ComingUpWidget v={v} L={L} calendar={openCalendar} /> },
        { id: 'budgets', title: 'Budgets to watch', width: 'half', node: <BudgetsWidget v={v} only={toWatch} title="Budgets to watch" span={1} open={openBudgets || openTransactions} show={showIn && ((category, month) => showIn({ category, month }))} /> },
        { id: 'insights', title: 'Worth a look', width: 'half', node: <InsightsWidget v={v} ledger={ledger} show={showIn} /> },
        { id: 'investments', title: 'Investments', width: 'third', node: <InvestSummaryWidget v={v} open={openInvestments || openWorth} openAccount={openAccount} /> },
        { id: 'credit', title: 'Credit scores', width: 'third', node: <ScoresNow v={v} L={L} open={openWorth} /> },
      ]} />}
    </div>
  );
}
