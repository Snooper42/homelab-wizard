import { useState } from 'preact/hooks';
import { Who } from '../Mark';
import { currencySign, money, owed, parseDay, todayISO } from '../money';
import { AccountSelect, Actions, type EditProps, Field, MoneyField, ScheduleFields, held, input, money2, num, useSaving } from './shared';

export function PersonForm(props: EditProps) {
  const { plan, id, checking } = props;
  const e = (plan.people || []).find((q) => q.id === id);
  const [name, setName] = useState(e?.name || '');
  const [net, setNet] = useState(money2(e?.net));
  const [gross, setGross] = useState(money2(e?.gross));
  const [every, setEvery] = useState(e?.schedule.every || '2 weeks');
  const [start, setStart] = useState(e?.schedule.start || todayISO());
  const [day2, setDay2] = useState(String(e?.schedule.day2 || 15));
  const [account, setAccount] = useState(e?.account || checking || '');
  const [deds, setDeds] = useState((e?.deductions || []).map((d) => ({ name: d.name, amount: money2(d.amount), account: d.account || '' })));
  const [changes, setChanges] = useState((e?.changes || []).map((c) => ({ from: c.from, net: money2(c.net), gross: money2(c.gross) })));
  const { busy, keep, touched, watch } = useSaving(props);
  const accounts = (plan.accounts || []).filter((a) => !owed(a.kind) && !held(a.kind));
  const [problem, setProblem] = useState('');
  const setDed = (i: number, k: string, v: string) => setDeds(deds.map((d, j) => (j === i ? { ...d, [k]: v } : d)));
  const setChange = (i: number, k: string, v: string) => setChanges(changes.map((c, j) => (j === i ? { ...c, [k]: v } : c)));
  const kept = changes.filter((c) => c.from || c.net.trim());
  const submit = (ev: Event) => {
    ev.preventDefault();
    const wrong = !name.trim() ? 'Give their name.' : num(net) <= 0 ? 'Type the take-home pay on each check.' : every === 'twice a month' && !(num(day2) >= 1 && num(day2) <= 31) ? 'The second day is 1 to 31.' : every === 'twice a month' && num(day2) === parseDay(start).getDate() ? 'The second day is the first one again: pick another.'
      : kept.some((c) => !c.from) ? 'Give each pay change its day.' : kept.some((c) => num(c.net) <= 0) ? 'Type the take-home from each pay change.'
      : new Set(kept.map((c) => c.from)).size < kept.length ? 'Two pay changes on one day: keep one.' : '';
    setProblem(wrong);
    if (wrong) return;
    const p: finance.Earner = { id: e?.id || '', name: name.trim(), net: num(net), gross: num(gross) || undefined, account: account === checking ? undefined : account || undefined,
      schedule: { every, start, day2: every === 'twice a month' ? num(day2) : undefined },
      deductions: deds.filter((d) => d.name.trim()).map((d) => ({ name: d.name.trim(), amount: num(d.amount), account: d.account || undefined })),
      changes: kept.length ? kept.map((c) => ({ from: c.from, net: num(c.net), gross: num(c.gross) || undefined })).sort((a, b) => a.from.localeCompare(b.from)) : undefined };
    const list = (plan.people || []).slice();
    const at = list.findIndex((q) => q.id === e?.id);
    if (at >= 0) list[at] = p; else list.push(p);
    keep({ ...plan, people: list });
  };
  const remove = () => keep({ ...plan, people: (plan.people || []).filter((q) => q.id !== e?.id),
    // Their credit scores stay, under the name they had.
    scores: plan.scores?.map((s) => (s.who === e?.id ? { ...s, who: e!.name } : s)) });
  const taken = deds.reduce((t, d) => t + num(d.amount), 0);
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><Who name={name || '?'} n={Math.max(0, (plan.people || []).findIndex((q) => q.id === e?.id)) + (e ? 0 : (plan.people || []).length)} size="lg" /><h2 id="finSheetTitle">{e ? e.name : 'Add someone who gets paid'}</h2></div>
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(setName)} required /></Field>
        <MoneyField label="Take-home per check" value={net} set={setNet} />
        <ScheduleFields every={every} setEvery={setEvery} start={start} setStart={setStart} day2={day2} setDay2={setDay2} startLabel={e ? 'A payday' : 'Next payday'} />
        <AccountSelect label="Lands in" value={account} set={setAccount} accounts={accounts} none={accounts.length ? undefined : 'Checking'} />
        <MoneyField label="Gross per check (optional)" value={gross} set={setGross} />
      </div>
      <h3 class="formsub">Deductions <span class="muted">{gross && taken ? `${money(num(gross) - taken)} left of gross` : ''}</span></h3>
      {deds.map((d, i) => (
        <div class="dedrow" key={i}>
          <input aria-label="Deduction" value={d.name} placeholder="401(k)" onInput={(ev) => setDed(i, 'name', (ev.target as HTMLInputElement).value)} />
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`${d.name || 'Deduction'} amount`} inputmode="decimal" value={d.amount} onInput={(ev) => setDed(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
          <select aria-label={`${d.name || 'Deduction'} goes into`} value={d.account} onChange={(ev) => setDed(i, 'account', (ev.target as HTMLSelectElement).value)}>
            <option value="">Nowhere (tax, insurance)</option>
            {(plan.accounts || []).filter((a) => a.kind === 'retirement' || a.kind === 'savings' || a.kind === 'investment').map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
          <button type="button" class="small" aria-label={`Remove ${d.name || 'deduction'}`} onClick={() => setDeds(deds.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <p><button type="button" class="small addded" onClick={() => setDeds([...deds, { name: '', amount: '', account: '' }])}>Add a deduction</button></p>
      <h3 class="formsub">Pay changes</h3>
      {!!changes.length && <div class="dedrow chghead" aria-hidden="true"><span>From</span><span>Take-home</span><span>Gross (optional)</span><span /></div>}
      {changes.map((c, i) => (
        <div class="dedrow chgrow" key={i}>
          <input type="date" aria-label="Pay from" value={c.from} onInput={(ev) => setChange(i, 'from', (ev.target as HTMLInputElement).value)} />
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label="Take-home from then" placeholder="Take-home" inputmode="decimal" value={c.net} onInput={(ev) => setChange(i, 'net', (ev.target as HTMLInputElement).value)} /></span>
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label="Gross from then" placeholder="Gross" inputmode="decimal" value={c.gross} onInput={(ev) => setChange(i, 'gross', (ev.target as HTMLInputElement).value)} /></span>
          <button type="button" class="small" aria-label={`Remove the pay change${c.from ? ' from ' + c.from : ''}`} onClick={() => setChanges(changes.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <p><button type="button" class="small addded addchange" onClick={() => setChanges([...changes, { from: '', net: '', gross: '' }])}>Add a raise or pay change</button></p>
      <Actions busy={busy} exists={!!e} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
