import { useState } from 'preact/hooks';
import { AcctMark } from '../Mark';
import { perMonth } from '../money';
import { Actions, type EditProps, Field, MoneyField, input, money2, num, tick, useSaving } from './shared';

/** The accounts a goal can count: those that hold money (internal/finance's goalKinds). */
const goalKinds = ['checking', 'savings', 'investment', 'retirement', 'other'];

export function GoalForm(props: EditProps) {
  const { plan, id } = props;
  const g = (plan.goals || []).find((q) => q.id === id);
  const others = (plan.goals || []).filter((q) => q.id !== g?.id);
  const accounts = (plan.accounts || []).filter((a) => goalKinds.includes(a.kind));
  const taken = (acct: string) => others.reduce((t, q) => t + (q.shares || []).filter((s) => s.account === acct).reduce((u, s) => u + s.percent, 0), 0);
  const [name, setName] = useState(g?.name || '');
  const [target, setTarget] = useState(money2(g?.target));
  const [date, setDate] = useState(g?.date || '');
  const [shares, setShares] = useState<Record<string, string>>(() => Object.fromEntries((g?.shares || []).map((s) => [s.account, String(s.percent)])));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  // A card or loan to pay off, in place of what is saved in accounts.
  const [debt, setDebt] = useState(g?.debt || '');
  const debts = (plan.accounts || []).filter((a) => a.kind === 'card' || a.kind === 'loan');
  const owes = (a: finance.Account) => props.start?.[a.id] ?? a.balance;
  // Three months of the plan's bills, for an emergency fund to start from.
  const threeMonths = Math.ceil((plan.payments || []).filter((x) => !x.to && !x.payer && !x.card).reduce((t, x) => t + x.amount * perMonth(x.schedule), 0) * 3 / 100) * 100;
  const start = (what: string, much = 0, owed = '') => { setName(what); setTarget(money2(much || undefined)); setDebt(owed); if (owed) setShares({}); setProblem(''); };
  const toggle = (acct: string) => (on: boolean) => setShares((s) => { const next = { ...s }; if (on) next[acct] = String(Math.max(0, Math.min(100, 100 - taken(acct)))); else delete next[acct]; return next; });
  const submit = (e: Event) => {
    e.preventDefault();
    const list = Object.entries(shares).map(([account, pct]) => ({ account, percent: num(pct) }));
    const over = list.find((s) => s.percent + taken(s.account) > 100.0001);
    const wrong = !name.trim() ? 'Give it a name.' : !(num(target) > 0) ? 'Type how much it needs.'
      : list.some((s) => !(s.percent > 0) || s.percent > 100) ? 'Each share is more than nothing and at most 100%.'
      : over ? `${accounts.find((a) => a.id === over.account)?.name}: the other goals have ${taken(over.account)}% of it, so this one can have ${Math.max(0, 100 - taken(over.account))}% at most.` : '';
    setProblem(wrong);
    if (wrong) return;
    const next: finance.Goal = { id: g?.id || '', name: name.trim(), target: num(target), date: date || undefined, shares: list.length && !debt ? list : undefined, debt: debt || undefined };
    const goals = (plan.goals || []).slice();
    const at = goals.findIndex((q) => q.id === g?.id);
    if (at >= 0) goals[at] = next; else goals.push(next);
    keep({ ...plan, goals });
  };
  const remove = () => keep({ ...plan, goals: (plan.goals || []).filter((q) => q.id !== g?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{g ? g.name : 'Add a goal'}</h2></div>
      {!g && <div class="fx-goalstarts" role="group" aria-label="Start from">
        {([['Emergency fund', threeMonths], ['A trip'], ['A car'], ['A down payment']] as [string, number?][]).map(([w, n]) => <button key={w} type="button" class="small" aria-pressed={name === w} onClick={() => start(w, n)}>{w}</button>)}
        {debts.filter((a) => owes(a) > 0).map((a) => <button key={a.id} type="button" class="small" aria-pressed={debt === a.id} onClick={() => start(`Pay off ${a.name}`, owes(a), a.id)}>Pay off {a.name}</button>)}
      </div>}
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(setName)} placeholder="Emergency fund" /></Field>
        <MoneyField label={debt ? 'What it owed at the start' : 'How much it needs'} value={target} set={setTarget} hint="10000" />
        <Field label="Wanted by (optional)"><input type="date" value={date} onInput={input(setDate)} /></Field>
      </div>
      {!debt && <h3 class="formsub">What counts toward it</h3>}
      {debt ? <p class="muted">Counts what is paid off {debts.find((a) => a.id === debt)?.name || 'it'}.</p> : accounts.length ? <ul class="goalshares">
        {accounts.map((a) => {
          const on = a.id in shares, rest = taken(a.id);
          return (
            <li key={a.id}>
              <label class="fcheckbox"><input type="checkbox" checked={on} onClick={tick(toggle(a.id))} /> <AcctMark a={a} size="sm" /> {a.name}</label>
              {on && <span class="pctfield"><input aria-label={`Share of ${a.name}, %`} inputmode="decimal" value={shares[a.id]} onInput={(e) => setShares({ ...shares, [a.id]: (e.target as HTMLInputElement).value })} /><span aria-hidden="true">%</span></span>}
              {rest > 0 && <small class="muted">{rest}% for other goals</small>}
            </li>
          );
        })}
      </ul> : <p class="muted">No account holds money yet: add a savings account first.</p>}
      <Actions busy={busy} exists={!!g} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
