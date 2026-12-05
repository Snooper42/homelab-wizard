import { useRef, useState } from 'preact/hooks';
import { Actions, type EditProps, input, named, useSaving } from './shared';

export function RulesForm(props: EditProps) {
  const { plan } = props;
  const { busy, keep, touched, watch } = useSaving(props);
  const [rules, setRulesState] = useState<finance.Rule[]>(plan.rules || []);
  // The rules as last typed: Save reads them here, so a Save pressed straight after typing keeps the last change, drawn
  // or not.
  const latest = useRef(rules);
  const setRules = (next: finance.Rule[]) => { latest.current = next; setRulesState(next); };
  const [problem, setProblem] = useState('');
  const set = (i: number, change: Partial<finance.Rule>) => setRules(latest.current.map((r, j) => (j === i ? { ...r, ...change } : r)));
  const named = (props.categories || []).map((c) => c.name);
  const submit = (e: Event) => {
    e.preventDefault();
    const kept = latest.current.map((r) => ({ match: r.match.trim(), prefix: r.prefix || undefined, payee: (r.payee || '').trim() || undefined, category: (r.category || '').trim() || undefined }));
    const bad = kept.find((r) => !r.match || (!r.payee && !r.category));
    if (bad) { setProblem(bad.match ? `The rule for ${bad.match} does nothing: give it a name or a category.` : 'Each rule needs the name it is for.'); return; }
    keep({ ...plan, rules: kept.length ? kept : undefined });
  };
  return (
    <form class="finform finrules" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Rules</h2></div>
      <datalist id="finRuleCategories">{named.map((n) => <option key={n} value={n} />)}</datalist>
      <ul class="rulelist">
        {rules.map((r, i) => <li key={i}>
          <span class="grow rulefields">
            <input aria-label={`Name to match for ${r.match}`} value={r.match} onInput={(e) => set(i, { match: (e.target as HTMLInputElement).value })} />
            <label class="fcheckbox"><input type="checkbox" checked={!!r.prefix} onClick={(e) => set(i, { prefix: (e.target as HTMLInputElement).checked || undefined })} /> and names starting so</label>
            <input aria-label={`Name to give for ${r.match}`} value={r.payee || ''} placeholder="Its name as it comes in" onInput={(e) => set(i, { payee: (e.target as HTMLInputElement).value })} />
            <input aria-label={`Category for ${r.match}`} value={r.category || ''} placeholder="No category" list="finRuleCategories" onInput={(e) => set(i, { category: (e.target as HTMLInputElement).value })} />
          </span>
          <button type="button" class="small" aria-label={`Remove the rule for ${r.match}`} onClick={() => setRules(latest.current.filter((_, j) => j !== i))}>Remove</button>
        </li>)}
      </ul>
      {!rules.length && <p class="muted">No rules yet.</p>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} touched={touched || JSON.stringify(rules) !== JSON.stringify(plan.rules || [])} />
    </form>
  );
}
