import { useState } from 'preact/hooks';
import { Mark } from '../Mark';
import { categoryHue } from '../hues';
import { currencySign, money, todayISO } from '../money';
import { Actions, type EditProps, input, money2, num, useSaving } from './shared';

export function BudgetsForm(props: EditProps) {
  const { plan } = props;
  const names = (props.categories || []).map((c) => c.name);
  const groupOf = (name: string) => (props.categories || []).find((c) => c.name.toLowerCase() === name.toLowerCase())?.parent?.toLowerCase() || '';
  type BudgetRow = { category: string; amount: string; per: string; rollover: boolean; since: string };
  const [rows, setRows] = useState<BudgetRow[]>(() => (plan.budgets || []).map((b) => ({ category: b.category, amount: money2(b.amount), per: b.per || 'month', rollover: !!b.rollover, since: b.since || '' })));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  // One open to change at a time, its amount always in reach.
  const [open, setOpen] = useState(-1);
  // A row given another category forgets the day the old one began rolling over.
  const set = (i: number, k: string, val: string | boolean) => setRows(rows.map((r, j) => (j === i ? { ...r, [k]: val, ...(k === 'category' ? { since: '' } : {}) } : r)));
  // Budgets made from what was spent: a spending group's typical month, for each not yet budgeted, nor any of its own.
  const ideas = (props.budgetIdeas || []).filter((b) => !rows.some((r) => r.category && (r.category.toLowerCase() === b.category.toLowerCase() || groupOf(r.category) === b.category.toLowerCase())));
  // Rolling over adds up from when it was turned on: a budget ticked now from this month or pay period on; one that
  // rolled before that day was kept, from the time before this one, so last time's still rolls.
  const sinceOf = (r: BudgetRow) => {
    if (!r.rollover) return undefined;
    if (r.since) return r.since;
    const before = (plan.budgets || []).find((b) => b.rollover && b.category.toLowerCase() === r.category.toLowerCase());
    const now = before && (props.budgetsNow || []).find((b) => b.category.toLowerCase() === r.category.toLowerCase());
    return now ? dayBefore(now.start) : props.today || todayISO();
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const used = rows.filter((r) => r.category || r.amount.trim());
    const cats = used.map((r) => r.category.toLowerCase());
    const twice = cats.find((c, i) => cats.indexOf(c) !== i);
    const wrong = used.some((r) => !r.category) ? 'Pick each budget\'s category.' : used.some((r) => !(num(r.amount) > 0)) ? 'Type how much each budget may take.' : twice ? `${used.find((r) => r.category.toLowerCase() === twice)!.category} has two budgets.` : '';
    setProblem(wrong);
    if (wrong) {
      // The one to put right opens.
      const bad = rows.findIndex((r) => (r.category || r.amount.trim()) && !r.category);
      if (bad >= 0) setOpen(bad); else if (twice) setOpen(rows.map((r) => r.category.toLowerCase()).lastIndexOf(twice));
      return;
    }
    keep({ ...plan, budgets: used.length ? used.map((r) => ({ category: r.category, amount: num(r.amount), per: r.per === 'paycheck' ? 'paycheck' : undefined, rollover: r.rollover || undefined, since: sinceOf(r) })) : undefined });
  };
  return (
    <form class="finform fincats" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Budgets</h2></div>
      <ul class="catlist fx-cats budgetlist">
        {rows.map((r, i) => {
          const on = open === i, c = (props.categories || []).find((x) => x.name === r.category);
          const icon = c?.icon || (props.categories || []).find((x) => x.name === c?.parent)?.icon || undefined;
          return (
            <li key={i} class={on ? 'open' : ''}>
              <div class="fx-budgetline">
                <button type="button" class="fx-catrow" aria-expanded={on} onClick={() => setOpen(on ? -1 : i)}>
                  <Mark kind={icon} type={icon} name={r.category || '?'} size="sm" hue={r.category ? categoryHue(c?.parent || r.category, props.categories) : undefined} />
                  <span class="fx-cut">{r.category || 'New budget'}{(r.per === 'paycheck' || r.rollover) && <span class="fx-sub">{[r.per === 'paycheck' && 'Each paycheck', r.rollover && 'Rolls over'].filter(Boolean).join(' · ')}</span>}</span>
                  <span class="fx-catcaret" aria-hidden="true" />
                </button>
                <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`Budget ${i + 1} amount`} inputmode="decimal" value={r.amount} onInput={(ev) => set(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
              </div>
              {on && <div class="fx-catedit">
                <label><span>For</span><select aria-label={`Budget ${i + 1} category`} value={r.category} onChange={(ev) => set(i, 'category', (ev.target as HTMLSelectElement).value)}>
                  <option value="">Pick a category</option>
                  {[...new Set([...names, r.category].filter(Boolean))].map((n) => <option key={n} value={n}>{n}</option>)}
                </select></label>
                <label><span>Each</span><select aria-label={`Budget ${i + 1} per`} value={r.per} onChange={(ev) => set(i, 'per', (ev.target as HTMLSelectElement).value)}>
                  <option value="month">Month</option>
                  <option value="paycheck">Paycheck</option>
                </select></label>
                <div class="fx-budgetlast">
                  <label class="fcheckbox"><input type="checkbox" checked={r.rollover} onClick={(ev) => set(i, 'rollover', (ev.currentTarget as HTMLInputElement).checked)} /> Rolls over</label>
                  <button type="button" class="small danger" aria-label={`Remove budget ${i + 1}`} onClick={() => { setRows(rows.filter((_, j) => j !== i)); setOpen(-1); }}>Remove</button>
                </div>
              </div>}
            </li>
          );
        })}
      </ul>
      <p class="budgetadd">
        <button type="button" class="small addded" onClick={() => { setRows([...rows, { category: '', amount: '', per: 'month', rollover: false, since: '' }]); setOpen(rows.length); }}>Add a budget</button>
        {!!ideas.length && <button type="button" class="small" title={ideas.map((b) => `${b.category}: ${money(b.amount)}`).join('\n')}
          onClick={() => { setRows([...rows.filter((r) => r.category || r.amount.trim()), ...ideas.map((b) => ({ category: b.category, amount: money2(b.amount), per: 'month', rollover: false, since: '' }))]); setOpen(-1); }}>From what was spent</button>}
      </p>
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

/** The day before a day (YYYY-MM-DD). */
const dayBefore = (d: string) => { const t = new Date(d + 'T12:00:00'); t.setDate(t.getDate() - 1); return `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, '0')}-${String(t.getDate()).padStart(2, '0')}`; };
