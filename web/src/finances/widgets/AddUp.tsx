import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { Row, Rows } from '../../parts/Row';
import { type AddUp, addUp, type Part, sumOf } from '../addup';
import { AcctMark } from '../Mark';
import { linesBehind } from '../trust';
import { amountsHidden, currencySign, dayLong, dayShort, daysBetween, type Lookup, money, parseAmount, plural, whole } from '../money';
import { Amount, Stat } from '../ui/Amount';
import { sentence } from '../ui/veil';
import { IconButton, Widget } from '../ui/Widget';

/** Where today's figure comes from: the balance typed in or synced, and what has moved since. */
function startsFrom(w: finance.Working, today: string): string {
  const n = w.steps.length;
  return `${w.from === today ? "Today's balance" : `The balance of ${dayShort(w.from)}`}${n ? `, and ${plural(n, 'change')} since` : ''}`;
}

/** One line of the sum; opened, the parts it is made of. */
function Line({ title, sub, parts, minus, children }: { title: string; sub?: ComponentChildren; parts: (Part & { sub?: string })[]; minus?: boolean; children?: ComponentChildren }) {
  const [open, setOpen] = useState(false);
  const total = sumOf(parts);
  if (!parts.length) return null;
  return <>
    <Row title={title} sub={sub} onOpen={() => setOpen(!open)} openLabel={open ? 'hide what it is made of' : 'show what it is made of'} pressed={open}
      when={<Amount value={minus ? -total : total} sign={!minus} tone={minus ? '' : 'in'} form="full" />} whenPlain />
    {open && <li class="fx-addparts"><Rows kind="fx-rows">{parts.map((x) => <Row key={x.id} title={x.name} sub={x.sub || (x.times > 1 ? `${x.times} times` : undefined)} when={<Amount value={minus ? -x.amount : x.amount} form="full" />} whenPlain />)}{children}</Rows></li>}
  </>;
}

/** The Dashboard's first card: the household's own sum (finance.PostPay, which the iPhone app reads too), line by line. Cards go up as they're spent on, and this goes down by it. */
export function PostPayWidget({ v, L, update }: { v: finance.View; L: Lookup; update?: (id?: string) => void }) {
  const [want, setN] = useState(1);
  const all = v.postPay || [], most = all.length, n = Math.max(1, Math.min(want, most)), s = all[n - 1];
  if (!s) return null;
  // One that isn't among the accounts any more still has its line.
  const card = (c: Part): finance.Account => (v.plan.accounts || []).find((a) => a.id === c.id) || { id: c.id, name: c.name, kind: 'card', balance: c.amount };
  return (
    <Widget title="After payday" span="all" kind="fx-addup fx-postpay" actions={<span class="fx-period" role="group" aria-label="How many paychecks">
        <IconButton icon="minus" label="One paycheck fewer" disabled={n === 1} onClick={() => setN(n - 1)} />
        <span class="fx-periodname" aria-live="polite">{plural(n, 'paycheck')}</span>
        <IconButton icon="plus" label="One paycheck more" disabled={n >= most} onClick={() => setN(n + 1)} />
      </span>}>
      <Stat value={<Amount value={s.left} tone={s.left < 0 ? 'out' : ''} />} caption={`In checking on ${dayLong(s.date)}, cards and bills paid`}
        aside={s.savings && <div class="fx-right"><Amount value={s.savings.then} form="full" /><div class="fx-sub">in savings</div></div>} />
      <Rows kind="fx-rows">
        <Row title="Checking now" sub={v.checkingNow && startsFrom(v.checkingNow, v.today)} when={<Amount value={s.now} form="full" />} whenPlain
          end={update && <button type="button" class="small" onClick={() => update()}>Update</button>} />
        <Line title={plural(s.pay.reduce((t, x) => t + x.times, 0), 'paycheck')} parts={s.pay} />
        <Line title="Other money in" parts={s.other} />
        <Line title="Bills" sub={`${plural(s.bills.reduce((t, x) => t + x.times, 0), 'payment')} by ${dayShort(s.date)}`} parts={s.bills} minus />
        <Line title="Savings and investments" parts={s.saved} minus />
        {s.cards.map((c) => { const a = card(c), pending = a.pending || 0;
          return <Row key={c.id} lead={<AcctMark a={a} size="sm" />} title={c.name} sub={pending > 0 ? sentence(() => `${money(pending)} pending`) : 'Owes now'}
            onOpen={update && (() => update(c.id))} openLabel="type what it owes" when={<Amount value={-c.amount} form="full" />} whenPlain />; })}
      </Rows>
    </Widget>
  );
}

/** Checking after so many paychecks, added up as on paper: now, plus the paychecks, less the bills and what the cards owe. */
export function AddUpWidget({ v, L, sel, pick, edit, usual }: { v: finance.View; L: Lookup; sel: number; pick: (i: number) => void; edit?: (what: 'account', id: string) => void;
  /** What usually goes a day that no bill plans (trust.ts). */
  usual?: { daily: number; weeks: number } }) {
  const [comparing, setComparing] = useState(false);
  const n = Math.max(0, Math.min(sel, v.periods.length - 1));
  const s = addUp(v, L, n);
  if (!s) return null;
  const cushion = v.plan.cushion || 0;
  const other = usual ? Math.round(usual.daily * daysBetween(v.today, s.last) * 100) / 100 : 0;
  // One line for the cards; opened, what each owes now, then what is still to go on it.
  const ahead = sumOf(s.spending);
  const cards = [...s.owed.map((x) => ({ ...x, id: 'owed:' + x.id, times: 1, sub: 'Owes now' })), ...s.spending.map((x) => ({ ...x, id: 'more:' + x.id, times: 1, sub: 'Still to go on it, by what usually does' }))];
  return (
    <Widget title="What you'll have" span="all" kind="fx-addup" actions={<>
      <button type="button" class="small" aria-expanded={comparing} onClick={() => setComparing(!comparing)}>Compare</button>
      <span class="fx-period" role="group" aria-label="How many paychecks">
        <IconButton icon="minus" label="One paycheck fewer" disabled={n === 0} onClick={() => pick(n - 1)} />
        <span class="fx-periodname" aria-live="polite">{n ? plural(n, 'paycheck') : 'Before payday'}</span>
        <IconButton icon="plus" label="One paycheck more" disabled={n >= v.periods.length - 1} onClick={() => pick(n + 1)} />
      </span></>}>
      <Stat value={<Amount value={s.left} tone={s.left < 0 ? 'out' : s.left < cushion ? 'warn' : ''} />} caption={`In checking on ${dayLong(s.last)}`}
        aside={s.savings && <div class="fx-right"><Amount value={s.savings.then} form="full" /><div class="fx-sub">in savings</div></div>} />
      {comparing && <Compare key={s.last} v={v} L={L} s={s} n={n} usual={other} />}
      <Rows kind="fx-rows">
        <Row title="Checking now" sub={v.checkingNow && startsFrom(v.checkingNow, v.today)} when={<Amount value={s.now} form="full" />} whenPlain />
        <Line title={plural(s.pay.reduce((t, x) => t + x.times, 0), 'paycheck')} sub={s.pay.map((x) => x.name + (x.times > 1 ? `, ${x.times} times` : '')).join(' · ')} parts={s.pay} />
        <Line title="Other money in" parts={s.other} />
        <Line title="Bills" sub={plural(s.bills.reduce((t, x) => t + x.times, 0), 'payment')} parts={s.bills} minus />
        <Line title="Savings and investments" parts={s.saved} minus />
        <Line title="Credit cards" sub={sentence(() => (ahead >= 1 ? `What they owe now, and about ${whole(ahead)} more by then` : 'What they owe now'))} parts={cards} minus />
        {Math.abs(s.interest) >= 0.005 && <Row title="Interest" when={<Amount value={s.interest} sign form="full" />} whenPlain />}
        <Row title={<strong>Left in checking</strong>} sub={other >= 1 && sentence(() => `About ${whole(s.left - other)} if other spending goes as usual, ${whole(usual!.daily)} a day`)} when={<strong><Amount value={s.left} form="full" tone={s.left < 0 ? 'out' : ''} /></strong>} whenPlain />
        {s.unpaid.map((x) => <Row key={x.id} title={`${x.name} isn't counted`} subTone="warn" sub={sentence(() => `It owes ${money(x.amount)}, and nothing here pays it`)}
          end={edit && <button type="button" class="small" onClick={() => edit('account', x.id)}>Pay it off each paycheck</button>} />)}
      </Rows>
    </Widget>
  );
}

/** The household's own number for the day beside this one: how far apart, and the line that explains it. */
function Compare({ v, L, s, n, usual }: { v: finance.View; L: Lookup; s: AddUp; n: number; usual: number }) {
  const [typed, setTyped] = useState('');
  const yours = parseAmount(typed), diff = Math.round((yours - s.left) * 100) / 100, off = Math.abs(diff), given = !!typed && !isNaN(yours);
  const says = () => {
    if (amountsHidden()) return 'Show amounts to compare.';
    if (off < 0.005) return 'The same, to the cent.';
    const apart = `Yours is ${money(off)} ${diff > 0 ? 'more' : 'less'}. `;
    // A whole line first (the cards' new spending, say, which a sheet often leaves out), then a bill or two of them.
    const line = ([[s.spending, 'What is still to go on the cards comes', false], [s.owed, 'What the cards owe now comes', false], [s.saved, 'What goes to savings comes', false], [s.bills, 'The bills come', false], [s.pay, 'The paychecks come', true], [s.other, 'Other money in comes', true]] as [Part[], string, boolean][])
      .find(([list]) => list.length && Math.abs(sumOf(list) - off) < 0.005);
    const have = (into: boolean) => ((diff > 0) !== into ? 'yours may not have it' : 'yours may have it twice');
    if (line) return `${apart}${line[1]} to that: ${have(line[2])}.`;
    const behind = linesBehind(diff, v.periods.slice(0, n + 1).flatMap((p) => p.rows), L);
    if (behind.length) return `${apart}${behind.map((x) => `${x.name} on ${dayShort(x.row.date)}`).join(' and ')} ${behind.length > 1 ? 'come' : 'comes'} to that: ${have(!!behind[0].row.into)}.`;
    if (diff < 0 && usual >= 1 && Math.abs(off - usual) <= usual * 0.2) return `${apart}About what goes on other spending by then.`;
    return `${apart}No line here is that amount. Go down both lists: the first that differs is it.`;
  };
  return (
    <div class="fx-comparemine">
      <label>What you have for {dayShort(s.last)} <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" autocomplete="off" value={typed} aria-label={`What you have for ${dayLong(s.last)}`} onInput={(e) => setTyped((e.target as HTMLInputElement).value)} /></span></label>
      <p class="fx-sub" role="status">{given ? sentence(says) : 'From your own spreadsheet. It isn\'t kept.'}</p>
    </div>
  );
}
