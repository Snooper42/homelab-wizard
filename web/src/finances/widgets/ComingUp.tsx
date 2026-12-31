import { sentence } from '../ui/veil';
import { useState } from 'preact/hooks';
import { Empty } from '../../parts/Empty';
import { Row, Rows } from '../../parts/Row';
import { Amount, Stat } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { onCard } from '../Calendar';
import { PayMark, Who } from '../Mark';
import { dayLong, dayShort, daysBetween, type Lookup, money, plural, saving } from '../money';

/** How many days ahead it reads, today included. */
export const comingDays = 14;

/** A bill on its day: money out of checking, or a charge to a card. */
export interface Bill {
  date: string;
  e: finance.Event;
  /** Charged to a card: no checking money moves that day. */
  charge: boolean;
}

/** The bills from today to comingDays on, in order (a day's checking bills before its card charges, each the larger first). */
/** A day kept on one line (F14: "Sun, Nov / 1"): its spaces don't break. */
const oneLine = (s: string) => s.replace(/ /g, '\u00a0');

export function billsAhead(v: finance.View, L: Lookup): Bill[] {
  const out: Bill[] = [];
  const seen = new Set<string>();
  for (const d of [...(v.days || []), ...(v.later || [])]) {
    const n = daysBetween(v.today, d.date);
    if (n < 0 || n >= comingDays || seen.has(d.date)) continue;
    seen.add(d.date);
    const bill = (e: finance.Event) => !!e.payment && !e.people?.length && !saving(L.payment[e.payment]?.kind);
    const day = [
      ...(d.events || []).filter((e) => bill(e) && e.amount < 0).sort((a, b) => a.amount - b.amount).map((e) => ({ date: d.date, e, charge: false })),
      ...(d.charges || []).filter(bill).sort((a, b) => a.amount - b.amount).map((e) => ({ date: d.date, e, charge: true })),
    ];
    out.push(...day);
  }
  return out.sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
}

/** How soon, in words: "Today", "Tomorrow", "In 5 days". */
export const soon = (today: string, day: string): string => {
  const n = daysBetween(today, day);
  return n === 0 ? 'Today' : n === 1 ? 'Tomorrow' : `In ${plural(n, 'day')}`;
};

/** The day itself, a line whatever the card's width: Today and Tomorrow by name, the rest by date. */
const onDay = (today: string, day: string) => (daysBetween(today, day) <= 1 ? soon(today, day) : oneLine(dayLong(day)));

export function ComingUpWidget({ v, L, calendar, few }: { v: finance.View; L: Lookup; calendar?: () => void; /** How many bills at first, the rest on asking (a phone). */ few?: number }) {
  const [all, setAll] = useState(false);
  const bills = billsAhead(v, L);
  const shown = few && !all && bills.length > few + 1 ? bills.slice(0, few) : bills;
  // What leaves checking: a card's charge is paid later, with the card.
  const out = bills.filter((b) => !b.charge).reduce((t, b) => t - b.e.amount, 0);
  const charged = bills.filter((b) => b.charge).length;
  // The paychecks of the two weeks, under the bills, apart from what goes out.
  const pays = (v.paydays || []).filter((p) => { const n = daysBetween(v.today, p.date); return n >= 0 && n < comingDays; });
  const who = (p: finance.Payday) => p.people.map((id) => L.person[id]?.name || id).join(' and ');
  const first = pays[0];
  const before = first ? bills.filter((b) => !b.charge && b.date <= first.date).reduce((t, b) => t - b.e.amount, 0) : 0;
  const payLine = (p: finance.Payday) => <Row key={'pay' + p.date} lead={<span class="fwhos">{p.people.map((id) => <Who key={id} name={L.person[id]?.name} n={L.order[id] ?? 0} />)}</span>}
    title={`${who(p)}'s paycheck`} sub={onDay(v.today, p.date)}
    when={<Amount value={p.total} sign tone="in" form="full" />} whenPlain />;
  return (
    <Widget title="Coming up" kind="fx-comingup" actions={calendar && <button type="button" class="small" onClick={() => calendar()}>Calendar</button>}>
      {bills.length ? <>
        <Stat value={<Amount value={out} form="full" />} caption={`Out of checking in the next ${comingDays} days` + (charged ? ` · ${plural(charged, 'charge')} on cards` : '')} />
        {first && <p class="fx-sub fx-beforepay">{sentence(() => (before > 0.005 ? `${money(before)} of it by ${who(first)}'s paycheck on ${dayShort(first.date)}` : `None of it by ${who(first)}'s paycheck on ${dayShort(first.date)}`))}</p>}
        <Rows kind="fx-rows fx-comingrows">
          {shown.map((b, i) => {
            const x = L.payment[b.e.payment || ''];
            // Today and tomorrow in amber: the ones to have the money for now.
            const near = daysBetween(v.today, b.date) <= 1;
            return <Row key={b.date + i} lead={<PayMark x={x} />} title={x?.name || b.e.payment}
              sub={onDay(v.today, b.date) + (b.charge ? ` · ${onCard(b.e, L)}` : '')} subTone={near ? 'warn' : ''}
              when={<Amount value={-b.e.amount} form="full" tone={b.charge ? 'muted' : ''} />} whenPlain />;
          })}
        </Rows>
        {shown.length < bills.length && <button type="button" class="small fx-showrest" onClick={() => setAll(true)}>Show all {bills.length}</button>}
        {!!pays.length && <><h3 class="fx-cominghead">{pays.length === 1 ? 'Paycheck' : 'Paychecks'}</h3><Rows kind="fx-rows fx-comingpays">{pays.map(payLine)}</Rows></>}
      </> : <Empty>Nothing due in the next {comingDays} days.</Empty>}
    </Widget>
  );
}
