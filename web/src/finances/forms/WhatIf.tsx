import { useEffect, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { Amount } from '../ui/Amount';
import { dayShort, money, scheduleText, todayISO } from '../money';
import { addTry, type Try } from '../forecast';
import { monthName } from '../widgets/YearAhead';
import { type Debt, payDown } from '../payoffPlan';
import { type EditProps, Field, MoneyField, ScheduleFields, input, num } from './shared';

/** The month so many from now, as Mar 2031. */
const monthsOn = (today: string, n: number) => new Date(+today.slice(0, 4), +today.slice(5, 7) - 1 + n, 1).toLocaleDateString('en-US', { month: 'short', year: 'numeric' });

type Kind = 'raise' | 'bill' | 'stop' | 'once' | 'save' | 'debt';


/**
 * Try a change: a raise, a new bill, a bill stopped, one thing bought or money in once, more saved, or extra on a debt (highest rate or smallest balance first), read forward against the year as planned
 * (TryFinances keeps nothing). Keep it saves the change into the plan; Add to forecast (from
 * Paychecks) keeps it there to look at beside others; Cancel leaves the plan as it was.
 */
export function WhatIfForm(props: EditProps) {
  const { plan, months = [], tryPlan } = props;
  const people = plan.people || [];
  const bills = (plan.payments || []).filter((x) => !x.payer && x.schedule.every !== 'once');
  const [kind, setKind] = useState<Kind>(people.length ? 'raise' : 'bill');
  const [person, setPerson] = useState(people[0]?.id || '');
  const [bill, setBill] = useState(bills[0]?.id || '');
  const [name, setName] = useState('');
  const debts: Debt[] = (props.loans || []).filter((p) => p.balance > 0.005 && p.monthly > 0).map((p) => ({ id: p.account, balance: p.balance, rate: p.rate || 0, monthly: p.monthly }));
  const [way, setWay] = useState<'avalanche' | 'snowball'>('avalanche');
  // The debt the extra goes to first, each way; the others follow as it is paid off.
  const firstOf = (w: typeof way) => [...debts].sort(w === 'avalanche' ? (x, y) => y.rate - x.rate || x.balance - y.balance : (x, y) => x.balance - y.balance || y.rate - x.rate)[0];
  const debtName = (id?: string) => plan.accounts?.find((a) => a.id === id)?.name || '';
  const [amount, setAmount] = useState('');
  const [every, setEvery] = useState('month');
  // Saving more goes with each paycheck to start, as it is usually done; and into savings.
  const [payday, setPayday] = useState('');
  const savers = (plan.accounts || []).filter((a) => ['savings', 'investment', 'retirement'].includes(a.kind));
  const [into, setInto] = useState(savers[0]?.id || '');
  const [way1, setWay1] = useState<'out' | 'in'>('out');
  const today = props.today || todayISO();
  const monthWord = (m: string) => monthName(m, today);
  const [from, setFrom] = useState(today);
  const [day2, setDay2] = useState('15');
  const [tried, setTried] = useState<finance.View | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  // The change, or why there is none yet: what it does to a plan, and its chip on Paychecks.
  const made = ((): Try | string => {
    const n = num(amount);
    if (!from) return 'Pick the day it starts.';
    const adds = (x: finance.Payment, sign: 1 | -1, when: string): Try => ({ name: x.name, amount: sign * n, when, change: (p) => ({ ...p, payments: [...(p.payments || []), x] }) });
    if (kind === 'raise') {
      const e = people.find((q) => q.id === person);
      if (!e) return 'Pick who is paid.';
      if (n <= 0) return 'Type the take-home from then.';
      return { name: `${e.name}, take-home`, amount: n, when: `from ${dayShort(from)}`, change: (p) => ({ ...p, people: (p.people || []).map((q) => (q.id === e.id
        ? { ...q, changes: [...(q.changes || []).filter((c) => c.from !== from), { from, net: n }].sort((a, b) => a.from.localeCompare(b.from)) } : q)) }) };
    }
    if (kind === 'stop') {
      const x = bills.find((q) => q.id === bill);
      if (!x) return 'Pick the bill.';
      return { name: `No ${x.name}`, amount: x.amount, when: `after ${dayShort(from)}`, change: (p) => ({ ...p, payments: (p.payments || []).map((q) => (q.id === x.id ? { ...q, schedule: { ...q.schedule, until: from } } : q)) }) };
    }
    if (n <= 0) return 'Type how much.';
    if (kind === 'debt') {
      const d = firstOf(way);
      if (!d) return 'Nothing is owed.';
      return adds({ id: '', name: `Extra on ${debtName(d.id)}`, amount: n, kind: 'other', to: d.id, schedule: { every: 'month', start: from } }, -1, 'each month');
    }
    const often: finance.Schedule = kind === 'once' ? { every: 'once', start: from }
      : { every, start: from, day2: every === 'twice a month' ? num(day2) : undefined, person: every === 'paycheck' ? payday || undefined : undefined };
    const when = kind === 'once' ? dayShort(from) : every === 'paycheck' ? 'each paycheck' : scheduleText(often).toLowerCase();
    if (kind === 'save') {
      if (!into) return 'Pick where it goes.';
      return adds({ id: '', name: `Into ${debtName(into)}`, amount: n, kind: 'savings', to: into, schedule: often }, -1, when);
    }
    const getting = kind === 'once' && way1 === 'in';
    const said = name.trim() || (getting ? 'Money in' : kind === 'once' ? 'One-off' : 'New bill');
    return adds({ id: '', name: said, amount: n, kind: 'other', schedule: often, ...(getting ? { payer: said } : {}) }, getting ? 1 : -1, when);
  })();
  const changed = typeof made === 'string' ? made : made.change(plan);

  // Read forward a moment after the last keystroke; an answer to an older change is dropped.
  const key = typeof changed === 'string' ? '' : JSON.stringify(changed);
  useEffect(() => {
    if (!key || !tryPlan) { setTried(null); return; }
    let live = true;
    const t = setTimeout(() => {
      tryPlan(JSON.parse(key)).then((v) => { if (live) { setTried(v); setProblem(''); } }, (e) => { if (live) { setTried(null); setProblem(String((e as Error)?.message || e)); } });
    }, 300);
    return () => { live = false; clearTimeout(t); };
  }, [key]);

  const after = tried?.months || [];
  const pairs = months.map((m) => ({ m, a: after.find((x) => x.month === m.month) })).filter((p) => p.a);
  const low = (list: finance.MonthAhead[]) => list.reduce<finance.MonthAhead | null>((l, m) => (!l || m.low < l.low ? m : l), null);
  const lowWas = low(months), lowNow = low(after);
  const last = pairs.at(-1);
  const cushion = plan.cushion || 0;
  const keep = async () => {
    if (typeof changed === 'string' || busy) return;
    setBusy(true);
    const ok = await props.save(changed);
    setBusy(false);
    if (ok) props.close();
  };

  return (
    <form class="finform fx-try" onSubmit={(e) => { e.preventDefault(); keep(); }}>
      <div class="formhead"><h2 id="finSheetTitle">Try a change</h2></div>
      <div class="finway"><Segmented label="What changes" value={kind} pick={(k) => { setKind(k as Kind); setEvery(k === 'save' && people.length ? 'paycheck' : 'month'); }}
        options={[...(people.length ? [['raise', 'A raise']] : []), ['bill', 'A new bill'], ...(bills.length ? [['stop', 'Stop a bill']] : []), ['once', 'One-off'], ...(savers.length ? [['save', 'Save more']] : []), ...(debts.length ? [['debt', 'Extra on a debt']] : [])] as [string, string][]} /></div>
      <div class="formgrid">
        {kind === 'raise' && <>
          <Field label="Who"><select value={person} onChange={input(setPerson)}>{people.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}</select></Field>
          <MoneyField label="Take-home per check from then" value={amount} set={setAmount} />
          <Field label="From"><input type="date" value={from} onInput={input(setFrom)} required /></Field>
        </>}
        {kind === 'stop' && <>
          <Field label="Bill"><select value={bill} onChange={input(setBill)}>{bills.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
          <Field label="Last one"><input type="date" value={from} onInput={input(setFrom)} required /></Field>
        </>}
        {kind === 'debt' && <>
          <MoneyField label="Extra a month" value={amount} set={setAmount} />
          <Field label="From"><input type="date" value={from} onInput={input(setFrom)} required /></Field>
        </>}
        {kind === 'save' && <>
          <Field label="Into"><select value={into} onChange={input(setInto)}>{savers.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}</select></Field>
          <MoneyField label="Amount" value={amount} set={setAmount} />
          <ScheduleFields every={every} setEvery={setEvery} start={from} setStart={setFrom} day2={day2} setDay2={setDay2} startLabel="First one" people={people} person={payday} setPerson={setPayday} />
        </>}
        {(kind === 'bill' || kind === 'once') && <>
          {kind === 'once' && <Field label="Money"><select value={way1} onChange={input((k: string) => setWay1(k as 'in' | 'out'))}><option value="out">Going out</option><option value="in">Coming in</option></select></Field>}
          <Field label="Name"><input value={name} onInput={input(setName)} placeholder={kind === 'once' ? (way1 === 'in' ? 'Tax refund' : 'A new sofa') : 'Gym'} /></Field>
          <MoneyField label="Amount" value={amount} set={setAmount} />
          {kind === 'bill' ? <ScheduleFields every={every} setEvery={setEvery} start={from} setStart={setFrom} day2={day2} setDay2={setDay2} startLabel="First one" />
            : <Field label="On"><input type="date" value={from} onInput={input(setFrom)} required /></Field>}
        </>}
      </div>
      {kind === 'debt' && num(amount) > 0 && <div class="fx-debtways" role="radiogroup" aria-label="Which debt first">
        {(debts.length > 1 ? ['avalanche', 'snowball'] as const : ['avalanche'] as const).map((w) => {
          const s = payDown(debts, num(amount), w), now = payDown(debts, 0, w);
          return <button key={w} type="button" role="radio" class="fx-debtway" aria-checked={way === w} onClick={() => setWay(w)}>
            <strong>{debts.length > 1 ? (w === 'avalanche' ? 'Highest rate first' : 'Smallest balance first') : debtName(debts[0].id)}</strong>
            <span class="fx-sub">{debts.length > 1 && <>{debtName(firstOf(w)?.id)}, then the rest</>}</span>
            <span>{s.ok ? <>Debt-free {monthsOn(today, s.months)}{now.ok && now.interest - s.interest >= 1 ? <>, <Amount value={now.interest - s.interest} form="whole" /> less interest</> : ''}</> : 'Never paid off at this rate'}</span>
          </button>;
        })}
      </div>}
      {typeof changed !== 'string' && last && lowWas && lowNow ? <div class="fx-whatifsays" aria-live="polite">
        <div><span class="fx-caption">Checking at the end of {monthWord(last.m.month)}</span>
          <span class="fx-whatiffig"><Amount value={last.a!.end} form="full" /><span class="fx-sub">{signedMoney(last.a!.end - last.m.end)}</span></span></div>
        <div><span class="fx-caption">Lowest</span>
          <span class="fx-whatiffig"><Amount value={lowNow.low} form="full" tone={lowNow.low < 0 ? 'out' : lowNow.low < cushion ? 'warn' : ''} /><span class="fx-sub">{dayShort(lowNow.lowDate)}, was {money(lowWas.low)}</span></span></div>
        <table class="fx-holdings fx-whatiftable" aria-label="Checking at each month's end, as planned and with the change">
          <thead><tr><th scope="col">Month</th><th scope="col" class="n">As planned</th><th scope="col" class="n">With it</th></tr></thead>
          <tbody>{pairs.map(({ m, a }) => <tr key={m.month}><th scope="row">{monthWord(m.month)}</th><td class="n"><Amount value={m.end} form="full" /></td>
            <td class={'n' + (Math.abs(a!.end - m.end) >= 0.005 ? ' fx-whatifdiff' : '')}><Amount value={a!.end} form="full" tone={a!.low < 0 ? 'out' : a!.low < cushion ? 'warn' : ''} /></td></tr>)}</tbody>
        </table>
      </div> : <p class="fx-sub fx-whatifwait">{problem || (typeof changed === 'string' ? changed : 'Reading the year ahead…')}</p>}
      <div class="actions finactions">
        <span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>Cancel</button>
        {props.kind === 'forecast' && <button type="button" class="small" disabled={typeof made === 'string' || busy || !tried} onClick={() => { if (typeof made !== 'string') { addTry(made); props.close(); } }}>Add to forecast</button>}
        <button type="submit" class="primary small" disabled={typeof changed === 'string' || busy || !tried}>Keep it</button>
      </div>
    </form>
  );
}

const signedMoney = (n: number) => (Math.abs(n) < 0.005 ? 'no change' : `${n > 0 ? '+' : '−'}${money(Math.abs(n))}`);
