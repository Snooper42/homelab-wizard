import { sentence, veil } from './ui/veil';
import { useEffect, useState } from 'preact/hooks';
import { Blank } from './ui/Blank';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Amount, Stat } from './ui/Amount';
import { type Hue, Legend, type Part, SplitBar } from './ui/Legend';
import { ArrangedBoard, Place } from './Arrange';
import { IconButton, Widget } from './ui/Widget';
import { brandOf, kindForBrand, Mark, PayMark, Who } from './Mark';
import { SetAsideWidget } from './widgets/SetAside';
import { FairWidget } from './widgets/Fair';
import { ForecastWidget } from './widgets/Forecast';
import { PastPaychecks } from './widgets/PastPaychecks';
import { usualSpending } from './trust';
import { AddUpWidget } from './widgets/AddUp';
import { HowCloseWidget } from './widgets/HowClose';
import { PaycheckWidget } from './widgets/Paycheck';
import { HomelabWidget } from './widgets/Homelab';
import { WallosWidget } from './widgets/Wallos';
import { replacedBy, type Running } from './homelab';
import { SubscriptionsSummary } from './widgets/Subscriptions';
import { todayOf } from './model';
import { amountsHidden, allPayments, currencySign, dayLong, dayShort, daysBetween, type Lookup, money, parseAmount, payOn, perMonth, plural, saving, scheduleText, todayISO, whole, times } from './money';

export interface ListProps {
  v: finance.View;
  L: Lookup;
  /** Opens the form for one, or a new one; none on a phone allowed only to look. */
  edit?: (what: 'account' | 'person' | 'payment', id?: string) => void;
}

/** Keeps the plan's currency, bank holidays, and rates for the other currencies accounts are kept in; false when it failed. */
export type SaveSettings = (s: { currency: string; holidays: string; rates?: Record<string, number>; quiet?: string[]; calendarKey?: string; calendarAmounts?: boolean }) => Promise<boolean>;

const currencies = ['USD', 'CAD', 'EUR', 'GBP', 'AUD', 'NZD', 'CHF', 'SEK', 'NOK', 'DKK', 'JPY', 'MXN', 'INR', 'ZAR'];
/** A new calendar link's key: 24 random bytes as hex, made on this device. */
const newKey = () => Array.from(crypto.getRandomValues(new Uint8Array(24)), (b) => b.toString(16).padStart(2, '0')).join('');

function CalendarFeed({ v, calendar, busy, set }: { v: finance.View; calendar: () => Promise<string>; busy: boolean; set: (key: string | undefined, amounts: boolean) => void }) {
  const key = v.plan.calendarKey, amounts = !!v.plan.calendarAmounts;
  const [link, setLink] = useState<{ key?: string; url?: string; problem?: string }>({});
  const [said, setSaid] = useState('');
  const [withAmounts, setWithAmounts] = useState(false);
  useEffect(() => {
    if (!key || link.key === key) return;
    calendar().then((url) => setLink({ key, url }), (e) => setLink({ key, problem: String(e?.message || e) }));
  }, [key]);
  const copy = async () => {
    try { if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(link.url!); else await navigator.clipboard.writeText(link.url!); setSaid('Copied.'); } catch { setSaid('Select the link and copy it.'); }
  };
  return (
    <fieldset class="fincalendar">
      <legend>Calendar feed</legend>
      {!key ? <>
        <p class="fx-sub">Paydays and bills in your phone's calendar, through a private link.</p>
        <label class="fcheckbox"><input type="checkbox" checked={withAmounts} onClick={(e) => setWithAmounts((e.currentTarget as HTMLInputElement).checked)} /> With amounts</label>
        <p><button type="button" class="small" disabled={busy} onClick={() => set(newKey(), withAmounts)}>Make a calendar link</button></p>
      </> : <>
        {link.key === key && link.url && <div class="fincalendarlink">
          <input readOnly value={link.url} aria-label="Calendar link" onFocus={(e) => (e.target as HTMLInputElement).select()} />
          <button type="button" class="small" onClick={copy}>Copy</button>
        </div>}
        {link.key === key && link.problem && <span class="formerr bad" role="alert">{link.problem}</span>}
        <p class="fx-sub" role="status">{said || 'Subscribe to it in your phone\'s calendar (on an iPhone: Settings › Calendar › Accounts › Add Account › Other › Add Subscribed Calendar). Anyone with the link sees what it shows.'}</p>
        <label class="fcheckbox"><input type="checkbox" disabled={busy} checked={amounts} onClick={(e) => set(key, (e.currentTarget as HTMLInputElement).checked)} /> With amounts</label>
        <p class="fincalendarbuttons">
          <button type="button" class="small" disabled={busy} onClick={() => { setSaid(''); set(newKey(), amounts); }}>Make a new link (the old one stops working)</button>
          <button type="button" class="small" disabled={busy} onClick={() => { setSaid(''); set(undefined, false); }}>Turn it off</button>
        </p>
      </>}
    </fieldset>
  );
}

/** The reminders Finances sends, as the household reads them (internal/finance's RemindKinds). */
const reminders: [string, string][] = [['due', 'A bill or card due tomorrow'], ['cushion', 'Three days before a paycheck leaves checking under the cushion'], ['renewal', 'A week before a yearly payment renews'], ['balances', 'Each week the balances go without an update'], ['chase', 'A free trial about to end, or money not back yet']];
const calendars: [string, string][] = [['us', 'US bank holidays'], ['uk', 'UK bank holidays (England and Wales)'], ['none', 'Weekends only']];

function Settings({ v, save, calendar }: { v: finance.View; save: SaveSettings; calendar?: () => Promise<string> }) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [shown, setShown] = useState(false);
  const currency = v.plan.currency || 'USD', holidays = v.plan.holidays || 'us', rates = v.plan.rates || {};
  const keep = async (s: { currency: string; holidays: string; rates?: Record<string, number>; quiet?: string[]; calendarKey?: string; calendarAmounts?: boolean }) => { setBusy(true); await save({ rates: v.plan.rates, quiet: v.plan.quiet, calendarKey: v.plan.calendarKey, calendarAmounts: v.plan.calendarAmounts, ...s }); setBusy(false); };
  // A reminder on or off: kept at once, as the household's quiet ones.
  const quiet = v.plan.quiet || [];
  const remind = (kind: string) => (e: MouseEvent) => { const on = (e.currentTarget as HTMLInputElement).checked; keep({ currency, holidays, quiet: on ? quiet.filter((k) => k !== kind) : [...quiet, kind] }); };
  // The other currencies the accounts are kept in, each with the accounts in it.
  const others = [...new Set((v.plan.accounts || []).map((a) => a.currency || '').filter((c) => c && c !== currency))].sort();
  const setRate = (code: string, text: string) => {
    const n = parseAmount(text);
    if (!(n > 0)) { setProblem(`Type how many ${currency} one ${code} is.`); return; }
    setProblem('');
    keep({ currency, holidays, rates: { ...rates, [code]: n } });
  };
  return (
    <Widget title="Paydays and money" span="all" kind="fx-paysettings" actions={<button type="button" class="small" aria-expanded={shown} onClick={() => setShown(!shown)}>{shown ? 'Hide' : 'Show'}</button>}>
      {!shown ? <p class="fx-sub">Holidays, currency, reminders{calendar ? ', calendar feed' : ''}</p> : <><div class="finsettings">
        <label class="field">A payday on a weekend or <select disabled={busy} value={holidays} onChange={(e) => keep({ currency, holidays: (e.target as HTMLSelectElement).value })}>{calendars.map(([k, t]) => <option key={k} value={k}>{t}</option>)}</select> comes the business day before</label>
        <label class="field">Amounts in <select disabled={busy} value={currency} onChange={(e) => keep({ currency: (e.target as HTMLSelectElement).value, holidays })}>{(currencies.includes(currency) ? currencies : [currency, ...currencies]).map((c) => <option key={c} value={c}>{c}</option>)}</select></label>
      </div>
      {!!others.length && <div class="finrates">
        <p class="fx-sub">Typed in by you; never looked up.</p>
        {others.map((code) => (
          <label key={code} class="field finrate">1 {code} is <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" disabled={busy} value={rates[code] ?? ''} aria-label={`1 ${code} in ${currency}`} onChange={(e) => setRate(code, (e.target as HTMLInputElement).value)} /></span>
            <small class="muted">{(v.plan.accounts || []).filter((a) => a.currency === code).map((a) => a.name).join(', ')}</small></label>
        ))}
        {problem && <span class="formerr bad" role="alert">{problem}</span>}
      </div>}
      <fieldset class="finreminders">
        <legend>Reminders through the homelab's ntfy</legend>
        {reminders.map(([kind, words]) => <label key={kind} class="fcheckbox"><input type="checkbox" disabled={busy} checked={!quiet.includes(kind)} onClick={remind(kind)} /> {words}</label>)}
      </fieldset>
      {calendar && <CalendarFeed v={v} calendar={calendar} busy={busy} set={(key, amounts) => keep({ currency, holidays, calendarKey: key, calendarAmounts: amounts })} />}</>}
    </Widget>
  );
}

const groups: Record<string, (k: string) => boolean> = {
  all: () => true,
  bills: (k) => ['home', 'utilities', 'car', 'loans', 'other', ''].includes(k || ''),
  cards: (k) => k === 'cards',
  subscriptions: (k) => k === 'subscriptions',
  spending: (k) => k === 'spending',
  saving: (k) => k === 'savings',
};

/** How far off a day past the paychecks read ahead is: "in 11 months", "in 3 weeks". */
function after(day: string, today = todayISO()): string {
  const d = daysBetween(today, day);
  const months = Math.round(d / 30.4);
  return months >= 2 ? `in ${months} months` : d >= 14 ? `in ${Math.round(d / 7)} weeks` : `in ${plural(d, 'day')}`;
}

/** Each payment's next date and the paycheck that covers it. */
function nextOf(v: finance.View) {
  const out: Record<string, { date: string; period: finance.Period }> = {};
  for (const p of v.periods) for (const r of p.rows) if (!out[r.payment]) out[r.payment] = { date: r.date, period: p };
  return out;
}

/** The filter Recurring opens on next (the Dashboard's See all asks for Subscriptions), then All again. */
let opening = '';
export const openOn = (filter: string) => { opening = filter; };

/** A payment's category from a transaction's (Groceries is Spending, Netflix's Subscriptions is a subscription). */
const kindFromCategory = (cat: string | undefined, cats: finance.Category[] | undefined): string => {
  const c = (cats || []).find((q) => q.name.toLowerCase() === (cat || '').toLowerCase());
  const top = (c?.parent || c?.name || cat || '').toLowerCase();
  return ({ home: 'home', utilities: 'utilities', car: 'car', subscriptions: 'subscriptions', food: 'spending', shopping: 'spending' } as Record<string, string>)[top] || 'other';
};

function FoundWidget({ v, add }: { v: finance.View; add?: (x: finance.Payment) => void }) {
  if (!v.found?.length || !add) return null;
  const every: Record<string, string> = { week: 'weekly', '2 weeks': 'every other week', month: 'monthly', '3 months': 'every 3 months', year: 'yearly' };
  return (
    <Widget title="Found in your transactions" span="all" kind="fx-found">
      <Rows kind="fx-rows">
        {v.found.map((f) => (
          <Row key={f.payee + f.account} lead={<Mark brand={brandOf(f.institution, f.payee)} name={f.payee} />} title={f.payee}
            sub={sentence(() => `${money(f.amount)} ${every[f.every] || f.every} since ${dayShort(f.since)} · ${times(f.times)}${f.next ? ` · next about ${dayShort(f.next)}` : ''}`)}
            end={<button type="button" class="small" onClick={() => add({ id: '', name: f.payee, amount: f.amount, institution: f.institution,
              kind: kindForBrand(brandOf(f.institution, f.payee)) || kindFromCategory(f.category, v.categories),
              from: f.account === v.checking ? undefined : f.account, schedule: { every: f.every, start: f.next || f.last } })}>Add to the plan</button>} />
        ))}
      </Rows>
    </Widget>
  );
}

export function Recurring({ v, L, edit, keep, running, fromWallos, phone }: ListProps & { /** One column: the payments first, the next paychecks' only until the rest are asked for. */ phone?: boolean; keep?: (plan: finance.Plan) => Promise<boolean>; running?: Running[]; fromWallos?: () => Promise<financeapps.Subscription[]> }) {
  const [later, setLater] = useState(false);
  const [filter, setFilter] = useState(() => { const f = opening || 'all'; opening = ''; return f; });
  // Soonest first (by the next day each comes), or what each costs a month, largest first.
  const [order, setOrder] = useState<'next' | 'size'>('next');
  const payments = allPayments(v.plan, v.cardSpend);
  const next = nextOf(v);
  const onCard = (x: finance.Payment) => L.account[x.from || '']?.kind === 'card';
  const monthly = (x: finance.Payment) => x.amount * perMonth(x.schedule, v.plan.people || [], v.checking);
  const list = payments.filter((x) => groups[filter](x.kind)).sort((a, b) => (order === 'size' ? monthly(b) - monthly(a) : 0) || (next[a.id]?.date || '9').localeCompare(next[b.id]?.date || '9'));
  const count = (g: string) => payments.filter((x) => groups[g](x.kind)).length;
  // What the payments shown come to in a typical month and a year: out, and apart from it what comes in from someone.
  const each = (x: finance.Payment) => x.amount * perMonth(x.schedule, v.plan.people || [], v.checking);
  const outMonth = list.filter((x) => !x.payer).reduce((t, x) => t + each(x), 0);
  const inMonth = list.filter((x) => x.payer).reduce((t, x) => t + each(x), 0);
  // Paid, as the ledger says: its latest in the last six weeks, and what it came to when that was not what was planned.
  const paidLine = (x: finance.Payment) => {
    const pd = (v.paid || []).filter((q) => q.payment === x.id && daysBetween(q.date, v.today) <= 42).sort((a, b) => b.date.localeCompare(a.date))[0];
    if (!pd) return null;
    const off = pd.amount - pd.planned;
    return <span class="fx-kept fx-paidline">Paid {dayShort(pd.date)}{pd.due !== pd.date ? `, for ${dayShort(pd.due)}` : ''}{Math.abs(off) >= 0.005 && <>: {money(pd.amount)}{veil(() => <>, <span class={off > 0 ? 'fx-out' : 'fx-in'}>{off > 0 ? `${money(off)} more` : `${money(-off)} less`}</span> than planned</>)}</>}</span>;
  };
  // Soonest first is by the paycheck that pays them, each with what it pays in all.
  const homelab = <HomelabWidget v={v} replaced={replacedBy(v.plan, running || [])} keep={keep} />;
  const soon = phone && !later ? 2 : Infinity;
  const byCheck = order === 'next' && filter !== 'subscriptions';
  const amountOf = (x: finance.Payment) => (x.card && next[x.id] ? (next[x.id].period.rows.find((r) => r.payment === x.id)?.amount ?? x.amount) : x.amount);
  const checks: { key: string; name: string; out: number; list: finance.Payment[] }[] = [];
  for (const x of byCheck ? list : []) {
    const p = next[x.id]?.period, key = p ? p.last : 'later';
    const name = !p ? 'Later' : p.now ? 'Now, before the next paycheck' : `${p.pay.people.map((id) => L.person[id]?.name).join(' and ')}'s paycheck, ${dayShort(p.pay.date)}`;
    let c = checks.find((q) => q.key === key);
    if (!c) checks.push((c = { key, name, out: 0, list: [] }));
    c.list.push(x);
    if (!x.payer) c.out += amountOf(x);
  }
  const rowOf = (x: finance.Payment) => {
      const n = next[x.id];
      // Past the paychecks read ahead (a yearly one that just came): its own next day.
      const later = n ? '' : v.next?.[x.id] || '';
      // The paycheck that covers it; money moved into checking needs none.
      const from = n && (x.payer ? 'from ' + x.payer : x.to && x.to === v.checking ? 'into checking' : onCard(x) ? 'on ' + L.account[x.from].name : byCheck ? '' : n.period.now ? 'from the current balance' : `${n.period.pay.people.map((id) => L.person[id]?.name).join(' and ')}'s ${dayShort(n.period.pay.date)} check`);
      // Into the account it is named for (Mortgage → Mortgage) says nothing.
      const into = x.to ? (L.account[x.to]?.name === x.name ? '' : ' → ' + (L.account[x.to]?.name || x.to)) : x.payer ? ' → ' + (L.account[v.checking]?.name || 'checking') : '';
      return <Row key={x.id} lead={<PayMark x={x} />}
        title={x.name} sub={<>{scheduleText(x.schedule, L) + into + (x.card ? ' · the card\'s balance' : '')
          // Not monthly (weekly, every 3 months, yearly…): what it comes to a month, as Largest first orders by.
          + (!x.card && (!phone || order === 'size') && Math.abs(perMonth(x.schedule, v.plan.people || [], v.checking) - 1) > 0.001 && monthly(x) > 0.005 ? ` · ${money(monthly(x))} a month` : '')}{paidLine(x)}</>}
        end={<span class="fx-next">{n ? <><span>{dayLong(n.date)}</span>{from && <span class="fx-sub">{from}</span>}</> : later ? <><span>{dayLong(later)}{later.slice(0, 4) !== v.today.slice(0, 4) ? ', ' + later.slice(0, 4) : ''}</span><span class="fx-sub">{after(later, v.today)}</span></> : <span class="fx-sub">Nothing ahead</span>}</span>}
        when={<>{x.estimate && !x.card && <span title="About">≈ </span>}<Amount value={amountOf(x)} sign={!!x.payer} tone={x.payer ? 'in' : ''} form="full" /></>} whenPlain
        onOpen={edit ? () => edit('payment', x.id) : undefined} openLabel="edit" />;
  };
  return (
    <div class="fin">
      <div class="fx-board">
        {!phone && homelab}
        <FoundWidget v={v} add={keep && ((x) => { keep({ ...v.plan, payments: [...(v.plan.payments || []), x] }); })} />
        {keep && fromWallos && <WallosWidget v={v} read={fromWallos} keep={keep} />}
        <Widget title="Payments" span="all" kind="fx-payments"
          actions={!!payments.length && <Segmented label="Show" value={filter} pick={setFilter} options={[['all', `All ${count('all')}`], ['bills', `Bills ${count('bills')}`], ['cards', `Cards ${count('cards')}`], ['subscriptions', `Subscriptions ${count('subscriptions')}`], ['spending', `Spending ${count('spending')}`], ['saving', `Saving ${count('saving')}`]]} />}>
          {filter !== 'subscriptions' && !!list.length && <p class="fx-sub fx-paytotal"><span class="fx-paysum">About <strong><Amount value={outMonth} form="full" /></strong> a month<span class="fx-wide">, <Amount value={outMonth * 12} form="whole" /> a year</span>{inMonth > 0.005 && <><span class="fx-wide">; <Amount value={inMonth} form="full" sign tone="in" /> a month comes in</span></>}</span>
            <select class="fx-payorder" aria-label="Order" value={order} onChange={(e) => setOrder((e.target as HTMLSelectElement).value as 'next' | 'size')}>
              <option value="next">Soonest first</option><option value="size">Largest first</option>
            </select></p>}
          {filter === 'subscriptions' ? <SubscriptionsSummary v={v} L={L} edit={edit ? (w, id) => edit(w, id) : undefined} />
            : !list.length ? (payments.length ? <Empty>None of this kind.</Empty> : <Blank icon="bills">No payments yet</Blank>)
            : byCheck ? <>{checks.slice(0, soon).map((c) => (
              <section key={c.key} class="fx-paycheckgroup" aria-label={c.name}>
                <h3><span>{c.name}</span><Amount value={c.out} form="full" /></h3>
                <Rows kind="fx-rows">{c.list.map(rowOf)}</Rows>
              </section>))}
              {checks.length > soon && <p class="actions fx-more"><button type="button" class="small" onClick={() => setLater(true)}>Show later paychecks</button></p>}</>
            : <Rows kind="fx-rows">{list.map(rowOf)}</Rows>}
        </Widget>
        {phone && homelab}
      </div>
    </div>
  );
}

/** Paychecks a part at a time: balances ahead, the paycheck picked (a phone's own view), who is paid, and the rest. */
type PayView = 'forecast' | 'check' | 'income' | 'more';

export function Pay({ v, L, edit, saveSettings, keep, calendar, tryChange, tryPlan, sel, pick, update, ledger, phone }: ListProps & { /** One column: the paycheck picked is a view of its own, not under the forecast. */ phone?: boolean; sel: number; pick: (i: number) => void; update?: (id: string) => void; ledger?: finance.Ledger | null; tryPlan?: (plan: finance.Plan) => Promise<finance.View>; saveSettings?: SaveSettings; keep?: (plan: finance.Plan) => Promise<boolean>; calendar?: () => Promise<string>; /** Opens Try a change. */ tryChange?: () => void }) {
  const [view, setView] = useState<PayView>('forecast');
  const people = v.plan.people || [];
  // Every paycheck ahead, a check into savings too, which says where it goes.
  // The next ten paydays, and the rest of the last one's month when it was read, so each month's total is the whole month.
  const read = v.paydays || [];
  const lastMonth = read[9]?.date.slice(0, 7);
  const paydays = read.filter((p, i) => i < 10 || p.date.slice(0, 7) === lastMonth);
  const months: { month: string; list: finance.Payday[] }[] = [];
  for (const p of paydays) {
    if (months.at(-1)?.month !== p.date.slice(0, 7)) months.push({ month: p.date.slice(0, 7), list: [] });
    months.at(-1)!.list.push(p);
  }
  // The last month is whole when a payday after it was read; otherwise it is said to run to its last one.
  const wholeMonth = (m: string) => read.some((p) => p.date.slice(0, 7) > m);
  const monthWord = (m: string) => new Date(+m.slice(0, 4), +m.slice(5, 7) - 1, 1).toLocaleDateString(undefined, m.slice(0, 4) === v.today.slice(0, 4) ? { month: 'long' } : { month: 'long', year: 'numeric' });
  // Someone paid every two weeks gets a third check in some months: worth planning around.
  const spare = (list: finance.Payday[]) => people.find((e) => e.schedule.every === '2 weeks' && list.filter((p) => p.people.includes(e.id)).length > 2)?.name;
  const into = (id: string) => { const to = L.person[id]?.account; return to && to !== v.checking ? L.account[to]?.name || to : ''; };
  // Nobody paid yet: the one thing to do, not a countdown to a paycheck nobody typed in. The settings stay a tab away once there is one.
  if (!people.length && edit) return (
    <div class="fin"><div class="fx-board">
      <Widget title="Paychecks" span="all" kind="finstart"><Rows kind="fx-rows">
        <Row lead={<Mark kind="savings" name="Pay" />} title="Who gets paid, and when" sub="Every other Friday, the 26th, twice a month" end={<button type="button" class="small" onClick={() => edit('person')}>Add a paycheck</button>} />
      </Rows></Widget>
    </div></div>
  );
  return (
    <div class="fin">
      <div class="fx-payviews"><Segmented label="Paychecks" value={view} pick={(k) => setView(k as PayView)} options={[['forecast', 'Forecast'], ...(phone ? [['check', 'Paycheck']] : []), ['income', 'Income'], ['more', 'More']] as [string, string][]} /></div>
      <ArrangedBoard page={`finances.pay.${view}`} phone={phone}>
        {(view === 'check' || view === 'forecast' && !phone) && <Place id="addup" title="What you'll have"><AddUpWidget v={v} L={L} sel={sel} pick={pick} edit={edit && ((what, id) => edit(what, id))} usual={usualSpending(v, ledger?.transactions || [])} /></Place>}
        {view === 'forecast' && <Place id="forecast" title="Forecast"><ForecastWidget v={v} L={L} sel={sel} pick={pick} open={phone ? (i) => { pick(i); setView('check'); } : undefined} tryChange={tryChange} tryPlan={tryPlan} keep={keep} /></Place>}
        {(view === 'check' || view === 'forecast' && !phone) && <Place id="check" title="This paycheck"><PaycheckWidget phone={phone} v={v} L={L} sel={sel} pick={pick} edit={edit && ((what, id) => edit(what, id))} update={update} /></Place>}
        {(view === 'check' || view === 'forecast' && !phone) && <Place id="close" title="How close it came"><HowCloseWidget v={v} ledger={ledger} /></Place>}
        {view === 'income' && <>
        {people.map((typed) => {
          // As paid today; the changes still ahead are listed under it.
          const e = payOn(typed, v.today);
          const ahead = (typed.changes || []).filter((c) => c.from > v.today);
          const ded = e.deductions || [];
          const taken = ded.reduce((t, d) => t + d.amount, 0);
          return (
            <Place key={e.id} id={`person:${e.id}`} title={e.name} width="half"><Widget kind="fx-person" title={<span class="fx-who"><Who name={e.name} n={L.order[e.id] ?? 0} size="lg" /><span>{e.name}<span class="fx-sub">{scheduleText(e.schedule)} · into {L.account[e.account || v.checking]?.name || 'checking'}</span></span></span>}
              actions={edit && <IconButton icon="edit" label={`Edit ${e.name}'s pay`} onClick={() => edit('person', e.id)} />}>
              <Stat value={<Amount value={e.net} />} caption={sentence(() => `Take-home, each paycheck · about ${whole(e.net * perMonth(e.schedule) * 12)} a year`)} />
              {/* No gross or deductions yet: say what they would show, and open the form for them. */}
              {!e.gross && !ded.length && edit && <p class="fx-sub fx-payhint">Add the gross and what's taken out. <button type="button" class="small" onClick={() => edit('person', e.id)}>Add them</button></p>}
              {!!e.gross && (() => {
                const parts: Part[] = [{ label: 'Take-home', value: e.net, color: 'in' }, ...ded.map((d) => ({ label: d.name, value: d.amount, color: (d.account ? 'save' : 'track') as Hue })), ...(e.gross - e.net - taken > 0.5 ? [{ label: 'Taxes and the rest', value: e.gross - e.net - taken, color: 'muted' as Hue }] : [])];
                return <><SplitBar size="sm" label={`${e.name}'s pay`} parts={parts} /><Legend layout="inline" items={parts.map((p) => ({ label: p.label, color: p.color }))} /></>;
              })()}
              {!!ahead.length && <Rows kind="fx-rows fx-paychanges">
                {ahead.map((c, i) => {
                  const was = i ? ahead[i - 1].net : e.net;
                  return <Row key={c.from} title={`From ${dayShort(c.from)}${c.from.slice(0, 4) !== v.today.slice(0, 4) ? `, ${c.from.slice(0, 4)}` : ''}`} sub={c.net > was ? `${money(c.net - was)} more` : c.net < was ? `${money(was - c.net)} less` : ''} when={<Amount value={c.net} form="full" />} whenPlain />;
                })}
              </Rows>}
              {(!!e.gross || !!ded.length) && <Rows kind="fx-rows">
                {!!e.gross && <Row title="Gross" when={<Amount value={e.gross} form="full" />} whenPlain />}
                {ded.map((d, i) => <Row key={i} title={d.name} sub={d.account ? 'into ' + (L.account[d.account]?.name || d.account) : ''} when={<Amount value={-d.amount} form="full" />} whenPlain />)}
              </Rows>}
            </Widget></Place>
          );
        })}
        {!people.length && !edit && <Card><Empty>No paychecks typed in yet.</Empty></Card>}
        {!!paydays.length && <Widget title="Next paychecks" kind="fx-paydays">
          {/* Month by month, each with what it brings in all: a month with a third paycheck stands out. */}
          {months.map(({ month: m, list }) => (
            <details key={m} class="fx-paymonth" aria-label={monthWord(m)}>
              <summary><span>{monthWord(m)}<span class="fx-sub"> · {plural(list.length, 'paycheck')}{spare(list) && <span class="fx-in" title={`${spare(list)} is paid three times this month`}>, one extra</span>}{wholeMonth(m) ? '' : `, to ${dayShort(list.at(-1)!.date)}`}</span></span>
                <Amount value={list.reduce((n, p) => n + p.total, 0)} sign tone="in" form="full" /></summary>
              <Rows kind="fx-rows">
                {list.map((p) => <Row key={p.date} lead={<span class="fwhos">{p.people.map((id) => <Who key={id} name={L.person[id]?.name} n={L.order[id] ?? 0} />)}</span>}
                  title={dayLong(p.date)} sub={p.people.map((id) => L.person[id]?.name + (into(id) ? ` (into ${into(id)})` : '')).join(' and ')}
                  end={(p.moved || []).map((mv) => <span key={mv.person} class="fx-badge fx-muted">{mv.why.charAt(0).toUpperCase() + mv.why.slice(1)}, from {dayShort(mv.from)}</span>)}
                  when={<Amount value={p.total} sign tone="in" form="full" />} whenPlain />)}
              </Rows>
            </details>
          ))}
        </Widget>}
        <Place id="past" title="Past paychecks"><PastPaychecks v={v} L={L} ledger={ledger} /></Place>
        </>}
        {view === 'more' && <>
        <Place id="fair" title="Fair split"><FairWidget v={v} L={L} keep={keep} /></Place>
        <Place id="setaside" title="Set aside for bills"><SetAsideWidget v={v} keep={keep} /></Place>
        {saveSettings && <Place id="settings" title="Paydays and money"><Settings v={v} save={saveSettings} calendar={calendar} /></Place>}
        </>}
      </ArrangedBoard>
      {view === 'income' && edit && <button type="button" class="finadd" onClick={() => edit('person')}><span aria-hidden="true">+</span>Add someone who gets paid</button>}
    </div>
  );
}
