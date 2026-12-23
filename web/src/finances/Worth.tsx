import { ArrangedBoard, Place } from './Arrange';
import { type JSX } from 'preact';
import { useState } from 'preact/hooks';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { useParts } from './ui/Parts';
import { Amount, Delta, Stat } from './ui/Amount';
import { StackedBars } from './ui/charts';
import { Dot, type Hue, Legend } from './ui/Legend';
import { Widget } from './ui/Widget';
import { AcctMark, Mark } from './Mark';
import { ScoresWidget } from './widgets/Scores';
import { LoansWidget } from './widgets/Loans';
import { firstKept, grouped, groups, rateOf, todayOf, type WorthMonth, worthByMonth, worthOf, worthOn, worthStart } from './model';
import { amountsHidden, compact, daysBetween, dayShort, type Lookup, money, moneyIn, monthName, owed, parseDay, tick, whole } from './money';
import { useWhose } from './whose';

export interface NetWorthProps {
  /** A phone: a part at a time. */
  phone?: boolean;
  v: finance.View;
  L: Lookup;
  /** Opens the form for one, or a new one; none on a phone allowed only to look. */
  edit?: (what: 'account' | 'person' | 'payment' | 'goal' | 'score', id?: string, kind?: string) => void;
  /** Opens an account's own page (its row's click; Edit is a button there). */
  open?: (id: string) => void;
  /** Keeps the plan as it is given (the FIRE estimate's assumptions); none on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
  /** One group of accounts shown on its own (a sidebar balance opens it): its accounts month by month, and only them listed. */
  group?: string;
  setGroup?: (group: string) => void;
}

/** How far back the chart goes: months. */
const ranges: [string, string, number][] = [['3', '3 months', 3], ['6', '6 months', 6], ['12', '1 year', 12], ['all', 'All', 600]];

export function ago(day: string | undefined, today: string): string {
  if (!day) return 'not typed in yet';
  const n = daysBetween(day, today);
  return n <= 0 ? 'updated today' : n === 1 ? 'updated yesterday' : n < 14 ? `updated ${n} days ago` : `updated ${dayShort(day)}`;
}

const month = (day: string) => monthName(day).slice(0, 3);

/** What an account says of itself past its balance: its own currency's figure, its equity, how much of it is paid off,
 * what is pending, what a car cost. Nothing for most. */
export function detailOf(v: finance.View, a: finance.Account): string {
  const rate = rateOf(v.plan, a), loan = a.loan ? v.plan.accounts?.find((x) => x.id === a.loan) : undefined;
  return [
    // Kept in another currency: its own figure first, as the bank shows it.
    a.currency && moneyIn(Math.abs(todayOf(v, a)) / rate, a.currency),
    loan ? `${money(todayOf(v, a) - todayOf(v, loan))} equity`
      : a.original && amountsHidden() ? '' : a.original ? `${Math.round(Math.max(0, Math.min(1, (a.original - todayOf(v, a) / rate) / a.original)) * 100)}% of ${a.currency ? moneyIn(a.original, a.currency).replace(/\.\d\d$/, '') : whole(a.original)} paid`
      : a.kind === 'card' && a.pending ? `${moneyIn(a.pending, a.currency)} pending` : '',
    // A car read from its purchase says so: what it cost, and when.
    a.kind === 'car' && a.bought && a.boughtOn && `bought for ${a.currency ? moneyIn(a.bought, a.currency) : whole(a.bought)}, ${monthName(a.boughtOn).slice(0, 3)} ${a.boughtOn.slice(0, 4)}`,
  ].filter(Boolean).join(' · ');
}

export function NetWorth({ v: all, L, edit, open, keep, group, setGroup, phone }: NetWorthProps) {
  const parts = useParts(phone && !group, 'Net worth', [['time', 'Over time'], ['loans', 'Loans'], ['credit', 'Credit']]);
  // Drawn from the accounts of whoever is picked; what is kept is kept in the whole plan.
  const { shown: v, picker } = useWhose(all);
  const [range, setRange] = useState('3');
  const [counted, setCounted] = useState('all');
  const accounts = v.plan.accounts || [];
  if (!accounts.length && picker) return <div class="fin">{picker}<Card kind="finstart"><Empty>None here.</Empty></Card></div>;
  if (!accounts.length && !edit) return <div class="fin"><Card kind="finstart"><Empty>No accounts typed in yet.</Empty></Card></div>;
  if (!accounts.length) {
    return (
      <div class="fin"><div class="fx-board"><Widget title="Nothing here yet" span="all" kind="finstart">
        <Rows kind="fx-rows">
          <Row lead={<Mark kind="checking" name="Accounts" />} title="Bank accounts, cards, and investments" sub="What each holds, typed in" end={<button class="small" onClick={() => edit('account')}>Add an account</button>} />
          <Row lead={<Mark kind="home" name="Home" />} title="A home or a car" sub="What it is worth, and the loan against it: its equity" end={<button class="small" onClick={() => edit('account')}>Add property</button>} />
        </Rows>
      </Widget></div></div>
    );
  }
  // As far back as balances were kept, at most the range picked.
  const kept = parseDay(worthStart(v)), today = parseDay(v.today);
  const back = Math.max(1, Math.min(ranges.find(([k]) => k === range)?.[2] ?? 3, (today.getFullYear() - kept.getFullYear()) * 12 + today.getMonth() - kept.getMonth()));
  const months = worthByMonth(v, back, 3);
  const start = months[0];
  // A group opened from the sidebar: only its accounts are listed.
  const focus = group ? grouped(v).find((g) => g.key === group) : undefined;
  const ownedKeys = groups.filter((g) => g.key !== 'cards' && g.key !== 'loans' && months.some((m) => (m.owned[g.key] || 0) > 0));
  const netted = months.some((m) => m.secured > 0);
  const hasHome = ownedKeys.some((g) => g.key === 'property');
  const homeToo = counted === 'all' || !hasHome;
  const keys = ownedKeys.filter((g) => homeToo || g.key !== 'property');
  const named = (g: { key: string; name: string }) => (netted && g.key === 'property' ? `${g.name}, less their loans` : g.name);
  const bars = (m: WorthMonth) => {
    const equity = (m.owned.property || 0) - m.secured;
    const up = keys.map((g) => ({ key: g.key, value: g.key === 'property' ? Math.max(equity, 0) : m.owned[g.key] || 0, color: g.color }));
    return { up, down: m.owes - m.secured + (homeToo ? Math.max(-equity, 0) : 0), net: homeToo ? m.net : m.net - equity };
  };
  const nowAt = bars(months.find((m) => m.date === v.today)!).net, thenAt = bars(start).net;
  const anyOwed = months.some((m) => bars(m).down > 0.005);
  const owedName = netted ? 'Other debts' : 'Owed';
  const netName = homeToo ? 'Net worth' : 'Net worth without Home & car';
  const sorted = (list: finance.Account[]) => [...list].sort((a, b) => Math.abs(worthOf(v, b)) - Math.abs(worthOf(v, a)));
  const row = (a: finance.Account) => {
    const w = worthOf(v, a), d = w - worthOn(v, a, start.date);
    return <Row key={a.id} lead={<AcctMark a={a} />} title={a.name} sub={detailOf(v, a) || ago(a.updated, v.today)}
      end={Math.abs(d) >= 0.5 && !amountsHidden() ? <span class={'fx-change ' + (d > 0 ? 'fx-in' : 'fx-out')} title={`Since ${dayShort(start.date)}`}><span aria-hidden="true">{(d > 0) === (w >= 0) ? '↑ ' : '↓ '}</span>{compact(Math.abs(d))}<span class="fx-hidden"> {w >= 0 ? (d > 0 ? 'more' : 'less') : d > 0 ? 'less owed' : 'more owed'} since {dayShort(start.date)}</span></span> : undefined}
      when={<Amount value={Math.abs(w)} form="full" />} whenPlain
      onOpen={open ? () => open(a.id) : edit ? () => edit('account', a.id) : undefined} openLabel={open ? 'open' : 'edit'} />;
  };
  return (
    <div class="fin">
      {picker}
      {parts.bar}
      <ArrangedBoard page={focus ? 'finances.worth.group' : 'finances.worth'} phone={phone}>
        {focus && <Place id="group" title={focus.name}><GroupCard v={v} focus={focus} months={months} range={range} setRange={setRange} clear={() => setGroup?.('')} /></Place>}
        {parts.shows('time') && <Widget title={netName} span="all" kind="fx-worthchart"
          actions={<>
            {hasHome && <Segmented label="What it counts" value={counted} pick={setCounted} options={[['all', 'Everything'], ['liquid', 'Without Home & car']]} />}
            <Segmented label="How far back" value={range} pick={setRange} options={ranges.map(([k, t]) => [k, t])} />
          </>}>
          <Stat size="lg" value={<Amount value={nowAt} />} caption="Today"
            aside={<div class="fx-right"><Amount value={nowAt - thenAt} sign tone="auto" form="full" /><div class="fx-sub">since {dayShort(start.date)}{thenAt > 0 && <> <Delta value={nowAt - thenAt} base={thenAt} shareOnly /></>}</div></div>} />
          <StackedBars format={tick} height={280}
            label={`${netName} at each month's end, what is owned stacked above zero${homeToo && netted ? ' (a home and car less their loans)' : ''} and what is owed below: ${months.map((m) => `${month(m.date)} ${money(bars(m).net)}${m.ahead ? ' ahead' : ''}`).join(', ')}.`}
            columns={months.map((m) => ({
              label: m.date === v.today ? 'Now' : month(m.date),
              up: bars(m).up.map(({ value, color }) => ({ value, color })),
              down: anyOwed ? [{ value: bars(m).down, color: 8 }] : [],
              line: bars(m).net,
              ahead: m.ahead,
              estimated: m.estimated,
            }))}
            tip={(i) => {
              const m = months[i], b = bars(m);
              return <>
                <div class="fx-caption">{m.date === v.today ? 'Today' : `${dayShort(m.date)}${m.ahead ? ', ahead' : m.estimated ? ', worked back from your transactions' : ''}`}</div>
                <div class="fx-tiphead fx-gap"><span>Owned</span><Amount value={b.up.reduce((t, p) => t + p.value, 0)} form="full" tone="in" /></div>
                {keys.map((g, k) => <div key={g.key} class="fx-tiprow"><Dot color={g.color} /><span>{named(g)}</span><Amount value={b.up[k].value} form="full" /></div>)}
                <div class="fx-tiphead fx-gap"><span>{owedName}</span><Amount value={-b.down} form="full" tone="out" /></div>
                <div class="fx-tiptotal"><span>{netName}</span><Amount value={b.net} form="full" /></div>
              </>;
            }} />
          <Legend layout="inline" items={[
            ...keys.map((g) => ({ label: named(g), color: g.color })),
            ...(anyOwed ? [{ label: owedName, color: 8 }] : []),
            { label: netName, color: 'muted', shape: 'line' },
            ...(months.some((m) => m.ahead) ? [{ label: 'Ahead', color: 'muted' as const, shape: 'dash' as const }] : []),
            ...(months.some((m) => m.estimated) ? [{ label: 'Worked back', color: 'muted' as const, shape: 'dash' as const }] : []),
          ]} />
          {!focus && <TrackFrom v={all} L={L} keep={keep} />}
        </Widget>}

        {!focus && parts.shows('time') && <Place id="moved" title="What moved it"><Moved v={v} start={start.date} without={homeToo ? undefined : 'property'} row={row} /></Place>}
        {!focus && parts.shows('time') && <Place id="heading" title="Where it’s heading"><Heading now={nowAt} then={thenAt} since={start.date} today={v.today} /></Place>}
        {focus && <Widget title={focus.accounts.every((a) => owed(a.kind)) ? 'What you owe' : 'What you own'} span="all" kind="fx-grouplist"><Rows kind="fx-rows">{sorted(focus.accounts).map(row)}</Rows></Widget>}
        {parts.shows('loans') && <Place id="loans" title="Loans"><LoansWidget v={v} L={L} edit={edit} /></Place>}
        {!focus && parts.shows('credit') && <Place id="credit" title="Credit scores"><ScoresWidget v={all} L={L} edit={edit} /></Place>}
      </ArrangedBoard>
    </div>
  );
}

/** A group of accounts opened on its own (a sidebar balance): its total, each of its accounts month by month as a band
 * of its own (each account's history), and Show everything back to all of them. */
function GroupCard({ v, focus, months, range, setRange, clear }: {
  v: finance.View;
  focus: { key: string; name: string; accounts: finance.Account[]; total: number };
  months: WorthMonth[];
  range: string;
  setRange: (r: string) => void;
  clear: () => void;
}) {
  const list = [...focus.accounts].sort((a, b) => Math.abs(worthOf(v, b)) - Math.abs(worthOf(v, a)));
  const debt = list.every((a) => owed(a.kind));
  // Each account its own colour, as the legend says; what is owed drawn as what it comes to.
  const color = (i: number) => ((i % 7) + 1) as Hue;
  const at = (a: finance.Account, m: WorthMonth) => Math.abs(m.date === v.today ? worthOf(v, a) : worthOn(v, a, m.date));
  return (
    <Widget title={<>{focus.name} <span class="fx-sub"><Amount value={Math.abs(focus.total)} form="whole" />{debt ? ' owed' : ''}</span></>} span="all" kind="fx-groupcard"
      actions={<>
        <Segmented label="How far back" value={range} pick={setRange} options={ranges.map(([k, t]) => [k, t])} />
        <button type="button" class="small" onClick={clear}>Show everything</button>
      </>}>
      <StackedBars format={tick} height={220} lineless
        label={`${focus.name} at each month's end, each account a band of its own: ${months.map((m) => `${month(m.date)} ${list.map((a) => `${a.name} ${money(at(a, m))}`).join(', ')}`).join('; ')}.`}
        columns={months.map((m) => ({
          label: m.date === v.today ? 'Now' : month(m.date),
          up: list.map((a, i) => ({ value: at(a, m), color: color(i) })),
          down: [],
          line: list.reduce((t, a) => t + at(a, m), 0),
          ahead: m.ahead,
        }))}
        tip={(i) => {
          const m = months[i];
          return <>
            <div class="fx-caption">{m.date === v.today ? 'Today' : `${dayShort(m.date)}${m.ahead ? ', ahead' : ''}`}</div>
            {list.map((a, k) => <div key={a.id} class="fx-tiprow"><Dot color={color(k)} /><span>{a.name}</span><Amount value={at(a, m)} form="full" /></div>)}
            <div class="fx-tiptotal"><span>{focus.name}</span><Amount value={list.reduce((t, a) => t + at(a, m), 0)} form="full" /></div>
          </>;
        }} />
      <Legend layout="inline" items={list.map((a, i) => ({ label: a.name, color: color(i) }))} />
    </Widget>
  );
}

function TrackFrom({ v, L, keep }: { v: finance.View; L: Lookup; keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const [day, setDay] = useState(v.plan.trackFrom || '');
  const [busy, setBusy] = useState(false);
  const first = firstKept(v);
  const save = async (to: string) => {
    if (!keep || busy) return;
    setBusy(true);
    await keep({ ...v.plan, trackFrom: to || undefined });
    setBusy(false);
  };
  const back = v.worthBack || [];
  const short = back.filter((b) => b.how === 'transactions' && b.lowest < -0.005 && ['checking', 'savings'].includes(L.account[b.account]?.kind || ''));
  return (
    <div class="fx-goesback">
      <details class="fx-startson">
        <summary>{v.plan.trackFrom ? `Tracked from ${dayShort(v.plan.trackFrom)}, ${v.plan.trackFrom.slice(0, 4)}` : `Starts ${dayShort(first)}, ${first.slice(0, 4)}`}</summary>
      <p class="fx-sub">{v.plan.trackFrom
        ? <>The charts, reports and net worth start there. Transactions before it stay in your list, not counted.{v.worthEstimated?.length ? <> Net worth before your first balance ({dayShort(first)}) is worked back from your transactions.</> : null}</>
        : <>Your first balance.</>}</p>
      {keep && <div class="fx-goesbackform">
        <label>Track from <input type="date" name="trackFrom" value={day} max={v.today} onInput={(e) => setDay((e.target as HTMLInputElement).value)} /></label>
        <button type="button" class="small" disabled={busy || day === (v.plan.trackFrom || '') || (!!day && day > v.today)} onClick={() => save(day)}>Track from then</button>
        {v.plan.trackFrom && <button type="button" class="small" disabled={busy} onClick={() => { setDay(''); save(''); }}>Count everything</button>}
      </div>}
      {!!back.length && !!v.worthEstimated?.length && <details class="fx-goesbackhow">
        <summary>How each account went back</summary>
        <Rows kind="fx-rows">{back.map((b) => {
          const a = L.account[b.account];
          return <Row key={b.account} lead={a && <AcctMark a={a} />} title={a?.name || b.account}
            sub={b.how === 'transactions' ? 'From its transactions' : 'Nothing to go on: held where it is'}
            when={<Amount value={b.start} form="whole" />} whenPlain />;
        })}</Rows>
      </details>}
      </details>
      {short.map((b) => <p key={b.account} class="fx-say fx-warn">{L.account[b.account]?.name || b.account} would be under nothing on {dayShort(b.lowestOn || '')}: the transactions before then are missing money that came in. Import that month's file, or type that day's balance.</p>)}
    </div>
  );
}

/** What moved net worth since a day: each kind of account by how much it added or took, its accounts a press away. */
function Moved({ v, start, without, row }: { v: finance.View; start: string; /** A kind left out, with the loans against it. */ without?: string; row: (a: finance.Account) => JSX.Element }) {
  const [open, setOpen] = useState('');
  const all = v.plan.accounts || [];
  const against = new Set(without ? all.filter((a) => groups.find((g) => g.key === without)!.kinds.includes(a.kind)).map((a) => a.loan) : []);
  const list = grouped(v).filter((g) => g.key !== without).map((g) => {
    const accounts = g.accounts.filter((a) => !against.has(a.id));
    return { ...g, accounts, total: accounts.reduce((t, a) => t + worthOf(v, a), 0), change: accounts.reduce((t, a) => t + worthOf(v, a) - worthOn(v, a, start), 0) };
  }).filter((g) => g.accounts.length).sort((a, b) => Math.abs(b.change) - Math.abs(a.change));
  const most = Math.max(...list.map((g) => Math.abs(g.change)), 1);
  return (
    <Widget title={<>What moved it <span class="fx-sub">since {dayShort(start)}</span></>} span={2} kind="fx-moved">
      <Rows kind="fx-rows">
        {list.flatMap((g) => {
          const on = open === g.key, debt = g.total < 0 || ['cards', 'loans'].includes(g.key), still = Math.abs(g.change) < 0.5;
          return [
            <Row key={g.key} lead={<Mark kind={g.key === 'investments' ? 'investment' : g.key === 'property' ? 'home' : g.key === 'cash' ? 'checking' : g.key === 'collectibles' ? 'collectible' : g.key === 'cards' ? 'card' : 'loan'} name={g.name} hue={g.color} />} title={g.name}
              sub={`${whole(Math.abs(g.total))}${debt ? ' owed' : ''}`}
              when={still ? <span class="fx-sub">No change</span> : <Amount value={g.change} sign tone="auto" form="whole" />} whenPlain
              onOpen={() => setOpen(on ? '' : g.key)} openLabel={on ? 'hide its accounts' : 'show its accounts'}>
              {!still && <span class={'fx-budgetbar' + (g.change < 0 ? ' out' : '')} aria-hidden="true"><span style={{ width: `${Math.max(1, (Math.abs(g.change) / most) * 100)}%` }} /></span>}
            </Row>,
            ...(on ? [<li key={g.key + ':in'} class="fx-movedin"><Rows kind="fx-rows">{[...g.accounts].sort((a, b) => Math.abs(worthOf(v, b)) - Math.abs(worthOf(v, a))).map(row)}</Rows></li>] : []),
          ];
        })}
      </Rows>
    </Widget>
  );
}

/** The next round figures past an amount: $200k, $250k, $300k; from below zero, zero first. */
export function milestones(now: number, count = 3): number[] {
  const out: number[] = now < 0 ? [0] : [];
  for (let size = 1000; out.length < count && size <= 1e9; size *= 10) for (const k of [1, 1.5, 2, 2.5, 3, 4, 5, 7.5]) if (k * size > now && out.length < count) out.push(k * size);
  return out;
}

/** When it reaches the next round figures, at the pace it has gone. */
function Heading({ now, then, since, today }: { now: number; then: number; since: string; today: string }) {
  const months = daysBetween(since, today) / 30.44;
  const pace = months > 0.5 ? (now - then) / months : 0;
  const at = (to: number) => { const d = parseDay(today); return new Date(d.getFullYear(), d.getMonth() + Math.ceil((to - now) / pace), 1); };
  // Past fifty years says nothing.
  const list = pace > 0.5 ? milestones(now).filter((to) => (to - now) / pace < 600) : [];
  if (months <= 0.5) return null;
  return (
    <Widget title="Where it's heading" kind="fx-heading">
      {list.length ? <>
        <Rows kind="fx-rows">{list.map((to) => { const d = at(to); return <Row key={to} title={to ? <Amount value={to} form="whole" /> : 'Out of debt'}
          when={d.toLocaleDateString(undefined, { month: 'short', year: 'numeric' })} whenPlain />; })}</Rows>
        <p class="fx-sub"><Amount value={pace} sign form="whole" /> a month since {dayShort(since)}</p>
      </> : <Empty>Not growing since {dayShort(since)}.</Empty>}
    </Widget>
  );
}
