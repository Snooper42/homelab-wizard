import { useState } from 'preact/hooks';
import { money, todayISO } from '../money';
import { payment } from '../yearsAhead';
import { Actions, type EditProps, Field, input, MoneyField, money2, num, tick, useSaving } from './shared';

export const eventKinds: [string, string][] = [['home', 'Buy a home'], ['child', 'Have a child'], ['cost', 'A cost'], ['income', 'Money in'], ['retire', 'Retire']];
const nameOf = (kind: string) => eventKinds.find(([k]) => k === kind)?.[1] || '';

/** Something years off that Net worth's long forecast counts, and nothing else does. */
export function EventForm(props: EditProps) {
  const { plan, id } = props;
  const e = (plan.events || []).find((q) => q.id === id);
  const others = (plan.events || []).filter((q) => q.id !== e?.id);
  const kinds = eventKinds.filter(([k]) => k !== 'retire' || !others.some((o) => o.kind === 'retire'));
  const [kind, setKind] = useState(e?.kind || props.kind || 'home');
  const [name, setName] = useState(e?.name || nameOf(kind));
  const year = +todayISO().slice(0, 4);
  const [on, setOn] = useState((e?.on || `${year + 5}-01`) + '-01');
  const [amount, setAmount] = useState(money2(e?.amount));
  const [monthly, setMonthly] = useState(money2(e?.monthly));
  const [years, setYears] = useState(e?.years ? String(e.years) : e || kind !== 'child' ? '' : '18');
  const [down, setDown] = useState(money2(e?.down));
  const [rate, setRate] = useState(e?.rate !== undefined ? String(e.rate) : '6.5');
  const [sell, setSell] = useState(!!e?.sell);
  const [problem, setProblem] = useState('');
  const { busy, keep, touched, watch } = useSaving(props);
  const pick = (k: string) => { if (name === nameOf(kind) || !name.trim()) setName(nameOf(k)); setKind(k); setYears(k === 'child' ? '18' : ''); setProblem(''); };
  const owned = (plan.accounts || []).some((a) => a.kind === 'home');
  const home = kind === 'home', retire = kind === 'retire';
  const owes = Math.max(0, num(amount) - num(down));
  const submit = (ev: Event) => {
    ev.preventDefault();
    const wrong = !name.trim() ? 'Give it a name.' : !on ? 'Pick when.' : on.slice(0, 7) < todayISO().slice(0, 7) ? 'Pick a month still to come.'
      : !retire && !(num(amount) > 0) && !(num(monthly) > 0) ? 'Type an amount.' : home && !(num(amount) > 0) ? 'Type what it costs.'
      : home && num(down) > num(amount) ? 'That is more down than it costs.' : home && !(num(rate) >= 0 && num(rate) <= 30) ? 'The rate is from 0 to 30%.' : num(years) > 60 ? 'At most 60 years.' : '';
    setProblem(wrong);
    if (wrong) return;
    const next: finance.LifeEvent = { id: e?.id || '', kind, name: name.trim(), on: on.slice(0, 7), amount: num(amount) || undefined,
      monthly: retire ? undefined : num(monthly) || undefined, years: home || retire ? undefined : Math.round(num(years)) || undefined,
      down: home ? num(down) || undefined : undefined, rate: home ? num(rate) || undefined : undefined, sell: home && owned && sell || undefined };
    keep({ ...plan, events: [...others, next] });
  };
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{e ? e.name : 'Add to the years ahead'}</h2></div>
      {!e && <div class="fx-goalstarts" role="group" aria-label="What happens">
        {kinds.map(([k, l]) => <button key={k} type="button" class="small" aria-pressed={kind === k} onClick={() => pick(k)}>{l}</button>)}
      </div>}
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(setName)} /></Field>
        <Field label="When"><input type="date" value={on} onInput={input(setOn)} /></Field>
        <MoneyField label={home ? 'Price' : retire ? 'A year to live on (optional)' : kind === 'income' ? 'Once' : 'Cost once'} value={amount} set={setAmount} hint={home ? '400000' : undefined} />
        {home && <MoneyField label="Down payment" value={down} set={setDown} hint="80000" />}
        {home && <Field label="Loan rate, %"><input inputmode="decimal" value={rate} onInput={input(setRate)} /></Field>}
        {!retire && <MoneyField label={home ? 'Rent it replaces, a month' : kind === 'income' ? 'Each month' : 'Cost each month'} value={monthly} set={setMonthly} />}
        {!home && !retire && num(monthly) > 0 && <Field label="For how many years"><input inputmode="numeric" value={years} placeholder="For good" onInput={input(setYears)} /></Field>}
      </div>
      {home && owned && <label class="fcheckbox"><input type="checkbox" checked={sell} onClick={tick(setSell)} /> Sell the home I have</label>}
      {home && owes > 0 && num(rate) >= 0 && <p class="muted">About {money(payment(owes, num(rate), 360))} a month for 30 years.</p>}
      <p class="muted">In today’s money. Your plan and budgets stay as they are.</p>
      <Actions busy={busy} exists={!!e} remove={() => keep({ ...plan, events: others })} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
