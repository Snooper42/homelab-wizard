import { useEffect, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { Amount } from '../ui/Amount';
import { dayShort, money, todayISO } from '../money';
import { monthName } from '../widgets/YearAhead';
import { type EditProps, Field, MoneyField, ScheduleFields, input, num } from './shared';

type Kind = 'raise' | 'bill' | 'stop' | 'once';


/**
 * Try a change: a raise, a new bill, a bill stopped, or one thing bought, read forward against the year as planned
 * (TryFinances keeps nothing). Keep it saves the change into the plan; Cancel leaves the plan as it was.
 */
export function WhatIfForm(props: EditProps) {
  const { plan, months = [], tryPlan } = props;
  const people = plan.people || [];
  const bills = (plan.payments || []).filter((x) => !x.payer && x.schedule.every !== 'once');
  const [kind, setKind] = useState<Kind>(people.length ? 'raise' : 'bill');
  const [person, setPerson] = useState(people[0]?.id || '');
  const [bill, setBill] = useState(bills[0]?.id || '');
  const [name, setName] = useState('');
  const [amount, setAmount] = useState('');
  const [every, setEvery] = useState('month');
  const today = props.today || todayISO();
  const monthWord = (m: string) => monthName(m, today);
  const [from, setFrom] = useState(today);
  const [day2, setDay2] = useState('15');
  const [tried, setTried] = useState<finance.View | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  // The plan with the change in it, or why there is none yet.
  const changed = ((): finance.Plan | string => {
    const n = num(amount);
    if (!from) return 'Pick the day it starts.';
    if (kind === 'raise') {
      const e = people.find((q) => q.id === person);
      if (!e) return 'Pick who is paid.';
      if (n <= 0) return 'Type the take-home from then.';
      const changes = [...(e.changes || []).filter((c) => c.from !== from), { from, net: n }].sort((a, b) => a.from.localeCompare(b.from));
      return { ...plan, people: people.map((q) => (q.id === e.id ? { ...q, changes } : q)) };
    }
    if (kind === 'stop') {
      const x = bills.find((q) => q.id === bill);
      if (!x) return 'Pick the bill.';
      return { ...plan, payments: (plan.payments || []).map((q) => (q.id === x.id ? { ...q, schedule: { ...q.schedule, until: from } } : q)) };
    }
    if (n <= 0) return 'Type how much.';
    const x: finance.Payment = { id: '', name: name.trim() || (kind === 'once' ? 'One-off' : 'New bill'), amount: n, kind: 'other',
      schedule: kind === 'once' ? { every: 'once', start: from } : { every, start: from, day2: every === 'twice a month' ? num(day2) : undefined } };
    return { ...plan, payments: [...(plan.payments || []), x] };
  })();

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
      <div class="finway"><Segmented label="What changes" value={kind} pick={(k) => setKind(k as Kind)}
        options={[...(people.length ? [['raise', 'A raise']] : []), ['bill', 'A new bill'], ...(bills.length ? [['stop', 'Stop a bill']] : []), ['once', 'One-off']] as [string, string][]} /></div>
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
        {(kind === 'bill' || kind === 'once') && <>
          <Field label="Name"><input value={name} onInput={input(setName)} placeholder={kind === 'once' ? 'A new sofa' : 'Gym'} /></Field>
          <MoneyField label="Amount" value={amount} set={setAmount} />
          {kind === 'bill' ? <ScheduleFields every={every} setEvery={setEvery} start={from} setStart={setFrom} day2={day2} setDay2={setDay2} startLabel="First one" />
            : <Field label="On"><input type="date" value={from} onInput={input(setFrom)} required /></Field>}
        </>}
      </div>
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
        <button type="submit" class="primary small" disabled={typeof changed === 'string' || busy || !tried}>Keep it</button>
      </div>
    </form>
  );
}

const signedMoney = (n: number) => (Math.abs(n) < 0.005 ? 'no change' : `${n > 0 ? '+' : '−'}${money(Math.abs(n))}`);
