import { useMemo, useRef, useState } from 'preact/hooks';
import { showUndo } from '../../status/UndoNote';
import { allRules, ruled, ruleFor, withRules } from '../importData';
import { Mark, payeeBrand } from '../Mark';
import { type Lookup, money, plural } from '../money';
import { AccountSelect, Actions, cents, type EditProps, Field, input, MoneyField, num, tick, useSaving } from './shared';

/** One rule as it is typed; add is whether the ones already in take it too. */
interface Typed { id: number; match: string; prefix: boolean; payee: string; category: string; min: string; max: string; account: string; tag: string; add: boolean }

const typed = (r: finance.Rule, id: number): Typed => ({ id, match: r.match, prefix: !!r.prefix, payee: r.payee || '', category: r.category || '', min: r.min ? cents(r.min) : '', max: r.max ? cents(r.max) : '', account: r.account || '', tag: r.tag || '', add: false });
const ruleOf = (r: Typed): finance.Rule => ({ match: r.match.trim(), prefix: r.prefix || undefined, payee: r.payee.trim() || undefined, category: r.category.trim() || undefined,
  min: num(r.min) || undefined, max: num(r.max) || undefined, account: r.account || undefined, tag: r.tag.trim().toLowerCase() || undefined });

/** When a rule is for: "$30.00 to $60.00", on one account. */
export const ruleWhen = (r: finance.Rule, account: Record<string, finance.Account>): string => [
  r.min && r.max ? (r.min === r.max ? money(r.min) : `${money(r.min)} to ${money(r.max)}`) : r.min ? `${money(r.min)} or more` : r.max ? `Up to ${money(r.max)}` : '',
  r.account ? account[r.account]?.name || 'One account' : ''].filter(Boolean).join(' · ');

export function RulesForm(props: EditProps) {
  const { plan } = props;
  const { busy, touched, watch } = useSaving(props);
  const [rules, setRulesState] = useState<Typed[]>(() => allRules(plan).map(typed));
  // The rules as last typed: Save reads them here, so a Save pressed straight after typing keeps the last change, drawn
  // or not.
  const latest = useRef(rules);
  const next = useRef(rules.length);
  const setRules = (list: Typed[]) => { latest.current = list; setRulesState(list); setProblem(''); };
  const [open, setOpen] = useState<number | null>(null);
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState('');
  const accounts = plan.accounts || [];
  const account = useMemo(() => Object.fromEntries(accounts.map((a) => [a.id, a])) as Lookup['account'], [plan]);
  const set = (id: number, change: Partial<Typed>) => setRules(latest.current.map((r) => (r.id === id ? { ...r, ...change } : r)));
  const names = (props.categories || []).map((c) => c.name);
  const txs = props.ledger?.transactions || [];
  // What each rule would change of those already in, the narrowest rule for each the one that does.
  const changesOf = (list: Typed[]) => {
    const all = list.map(ruleOf), out = new Map<number, finance.Transaction[]>();
    for (const t of txs) {
      if (t.to) continue;
      const r = ruleFor(all, t);
      if (!r) continue;
      const after = ruled(t, r), id = list[all.indexOf(r)].id;
      if (after !== t) out.set(id, [...(out.get(id) || []), after]);
    }
    return out;
  };
  const changes = useMemo(() => changesOf(rules), [rules, props.ledger]);
  const add = () => { const id = next.current++; setRules([...latest.current, typed({ match: '' }, id)]); setOpen(id); };
  const submit = async (e: Event) => {
    e.preventDefault();
    if (saving) return;
    // One added and left empty is no rule.
    const list = latest.current.filter((r) => [r.match, r.payee, r.category, r.tag, r.min, r.max].some((x) => x.trim()));
    const wrong = (r: Typed) => { const q = ruleOf(r); return !q.match ? 'Each rule needs the name it is for.' : !q.payee && !q.category && !q.tag ? `The rule for ${q.match} does nothing: give it a name, a category or a tag.` : q.max && q.max < (q.min || 0) ? `The rule for ${q.match}: the first amount is over the second.` : ''; };
    const bad = list.find(wrong);
    if (bad) { setProblem(wrong(bad)); setOpen(bad.id); return; }
    const found = changesOf(list), after = new Map(list.filter((r) => r.add).flatMap((r) => found.get(r.id) || []).map((t) => [t.id, t]));
    const was = txs.filter((t) => after.has(t.id));
    setSaving(true);
    const ok = await props.save(withRules(plan, list.map(ruleOf))) && (!after.size || await props.saveLedger!({ ...props.ledger!, transactions: txs.map((t) => after.get(t.id) || t) }));
    setSaving(false);
    if (!ok) return;
    props.close();
    if (was.length && props.putBack) showUndo(`${plural(was.length, 'transaction')} changed`, () => props.putBack!(was));
  };
  return (
    <form class="finform finrules" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Rules</h2></div>
      <datalist id="finRuleCategories">{names.map((n) => <option key={n} value={n} />)}</datalist>
      <ul class="rulelist">
        {rules.map((r) => {
          const q = ruleOf(r), what = q.match || 'New rule', shown = open === r.id, when = ruleWhen(q, account), n = changes.get(r.id)?.length || 0;
          const brand = payeeBrand(undefined, q.payee || q.match);
          return <li key={r.id} class={shown ? 'on' : ''}>
            <button type="button" class="rulerow" aria-expanded={shown} aria-label={`Rule for ${what}`} onClick={() => setOpen(shown ? null : r.id)}>
              <Mark brand={brand} name={q.payee || what} size="sm" auto={!brand} />
              <span class="grow"><strong>{what}{r.prefix && '…'}</strong>{when && <small>{when}</small>}</span>
              <span class="rulegives">{[q.payee, q.category, q.tag && `#${q.tag}`].filter(Boolean).join(' · ')}</span>
              <svg class="rulechev" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4" /></svg>
            </button>
            {shown && <div class="ruleedit">
              <div class="formgrid">
                <Field label="Payee"><input aria-label={`Name to match for ${what}`} value={r.match} onInput={input((s) => set(r.id, { match: s }))} /></Field>
                <label class="fcheckbox rulestart"><input type="checkbox" checked={r.prefix} onClick={tick((on) => set(r.id, { prefix: on }))} /> And names starting so</label>
                <MoneyField label="Amount from" value={r.min} set={(s) => set(r.id, { min: s })} hint="Any" />
                <MoneyField label="Amount to" value={r.max} set={(s) => set(r.id, { max: s })} hint="Any" />
                <AccountSelect label="Account" value={r.account} set={(s) => set(r.id, { account: s })} accounts={accounts} none="Any account" />
                <Field label="Category"><input aria-label={`Category for ${what}`} value={r.category} placeholder="No change" list="finRuleCategories" onInput={input((s) => set(r.id, { category: s }))} /></Field>
                <Field label="Rename to"><input aria-label={`Name to give for ${what}`} value={r.payee} placeholder="No change" onInput={input((s) => set(r.id, { payee: s }))} /></Field>
                <Field label="Add a tag"><input aria-label={`Tag for ${what}`} value={r.tag} placeholder="None" onInput={input((s) => set(r.id, { tag: s }))} /></Field>
              </div>
              <div class="ruleend">
                {n > 0 && props.saveLedger && <label class="fcheckbox"><input type="checkbox" checked={r.add} onClick={tick((on) => set(r.id, { add: on }))} /> Change the {n === 1 ? 'one' : n.toLocaleString('en-US')} already in</label>}
                <span class="grow" />
                <button type="button" class="small" aria-label={`Remove the rule for ${what}`} onClick={() => setRules(latest.current.filter((x) => x.id !== r.id))}>Remove</button>
              </div>
            </div>}
          </li>;
        })}
      </ul>
      {!rules.length && <p class="muted">No rules yet.</p>}
      <p><button type="button" class="small addded" onClick={add}>Add a rule</button></p>
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <Actions busy={busy || saving} exists={false} remove={() => {}} close={props.close} touched={touched || JSON.stringify(rules) !== JSON.stringify(allRules(plan).map(typed))} />
    </form>
  );
}
