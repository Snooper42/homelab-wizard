import { useState } from 'preact/hooks';
import { Mark } from '../Mark';
import { groups } from '../model';
import { categoryHue } from '../hues';
import { Actions, type EditProps, categories, input } from './shared';

/** The icons a category can take (Mark.tsx's glyphs), as people would say them. */
const categoryIcons: [string, string][] = [['', 'None'], ['home', 'Home'], ['utilities', 'Power'], ['water', 'Water'], ['internet', 'Internet'], ['phone', 'Phone'], ['heat', 'Gas or heat'],
  ['food', 'Food'], ['spending', 'Shopping cart'], ['car', 'Car'], ['insurance', 'Insurance'], ['subscriptions', 'Repeat'], ['streaming', 'TV'], ['music', 'Music'], ['software', 'Software'],
  ['cloud', 'Cloud'], ['gaming', 'Games'], ['news', 'News'], ['fitness', 'Fitness'], ['health', 'Health'], ['school', 'School'], ['savings', 'Money in'], ['trash', 'Trash'], ['other', 'Box']];

/** What just opened, whole on the screen. */
const inView = (e: HTMLElement | null) => { if (e && !e.dataset.seen) { e.dataset.seen = '1'; e.closest('li')!.scrollIntoView({ block: 'nearest' }); } };

type Row = { id: number; was: string; name: string; /** Its group's row, by ID: a group renamed keeps what is under it. */ under?: number; icon: string; income: boolean };

export function CategoriesForm(props: EditProps) {
  const { plan, ledger } = props;
  const [rows, setRows] = useState<Row[]>(() => {
    const all = props.categories || [];
    return all.map((c, id) => { const under = c.parent ? all.findIndex((g) => g.name === c.parent) : -1; return { id, was: c.name, name: c.name, under: under < 0 ? undefined : under, icon: c.icon || '', income: !!c.income }; });
  });
  // One open to change at a time; the rest are a line each.
  const [open, setOpen] = useState<number | undefined>();
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  const [problem, setProblem] = useState('');
  const set = (id: number, to: Partial<Row>) => { setTouched(true); setRows(rows.map((r) => (r.id === id ? { ...r, ...to } : r))); };
  const rowOf = (id?: number) => rows.find((r) => r.id === id);
  const parentOf = (r: Row) => rowOf(r.under)?.name.trim() || undefined;
  // A group is one with no group of its own: two levels, no more.
  const groups = rows.filter((r) => r.under === undefined);
  const ordered = groups.flatMap((g) => [g, ...rows.filter((r) => r.under === g.id)]);
  const submit = async (e: Event) => {
    e.preventDefault();
    const names = rows.map((r) => r.name.trim().toLowerCase());
    const twice = names.find((n, i) => n && names.indexOf(n) !== i);
    // The one to put right opens.
    const bad = rows.findIndex((r) => !r.name.trim()), again = rows.map((r) => r.name.trim().toLowerCase()).lastIndexOf(twice || '\n');
    if (bad >= 0 || again >= 0) setOpen(rows[bad >= 0 ? bad : again].id);
    const wrong = names.some((n) => !n) ? 'Give each category a name, or delete it.' : twice ? `Two categories are called “${rows.find((r) => r.name.trim().toLowerCase() === twice)!.name.trim()}”.` : '';
    setProblem(wrong);
    if (wrong) return;
    // What each old name is now: renamed, or (deleted) its group's new name, or none.
    const renamed = new Map(rows.filter((r) => r.was).map((r) => [r.was, r.name.trim()]));
    const now = (old?: string): string | undefined => {
      if (!old) return old;
      if (renamed.has(old)) return renamed.get(old);
      const gone = (props.categories || []).find((c) => c.name === old);
      if (!gone) return old; // typed on a transaction, never one of the list
      return gone.parent ? now(gone.parent) : undefined;
    };
    const categories = rows.map((r) => ({ name: r.name.trim(), parent: parentOf(r), icon: r.icon || undefined, income: r.income || undefined }));
    let changed = false;
    const transactions = (ledger?.transactions || []).map((t) => {
      const cat = now(t.category), splits = t.splits?.map((sp) => ({ ...sp, category: now(sp.category) || 'Other' }));
      if (cat === t.category && JSON.stringify(splits) === JSON.stringify(t.splits)) return t;
      changed = true;
      return { ...t, category: cat, splits };
    });
    setBusy(true);
    // The budgets and rules follow as the transactions do: a budget for one deleted joins its group's if that has none,
    // and a rule left giving nothing goes.
    const budgeted = new Set<string>();
    const kept = [...(plan.budgets || [])].map((b) => ({ ...b, category: now(b.category) || '', own: now(b.category) === b.category }))
      .sort((a, b) => +b.own - +a.own).filter((b) => { const k = b.category.toLowerCase(); if (!k || budgeted.has(k)) return false; budgeted.add(k); return true; });
    const order = (plan.budgets || []).map((b) => (now(b.category) || '').toLowerCase());
    const budgets = kept.sort((a, b) => order.indexOf(a.category.toLowerCase()) - order.indexOf(b.category.toLowerCase())).map(({ own: _, ...b }) => b);
    const budgetMoves = (plan.budgetMoves || []).map((m) => ({ ...m, from: now(m.from) || '', to: now(m.to) || '' })).filter((m) => m.from && m.to && m.from !== m.to);
    const ruled = (rs?: finance.Rule[]) => { const x = (rs || []).map((r) => ({ ...r, category: now(r.category) })).filter((r) => r.category || r.payee || r.tag); return x.length ? x : undefined; };
    const accounts = (plan.accounts || []).map((a) => (a.rewards ? { ...a, rewards: a.rewards.map((r) => ({ ...r, category: r.category && now(r.category), gone: !!r.category && !now(r.category) })).filter((r, i, all) => !r.gone && all.findIndex((q) => q.category === r.category) === i).map(({ gone: _, ...r }) => r) } : a));
    let ok = await props.save({ ...plan, accounts, categories, budgets: budgets.length ? budgets : undefined, budgetMoves: budgetMoves.length ? budgetMoves : undefined, rules: ruled(plan.rules), narrowRules: ruled(plan.narrowRules) });
    if (ok && changed && props.saveLedger) ok = await props.saveLedger({ ...(ledger || { transactions: [] }), transactions });
    setBusy(false);
    if (ok) props.close();
  };
  const add = () => { const id = Math.max(-1, ...rows.map((r) => r.id)) + 1; setTouched(true); setRows([...rows, { id, was: '', name: '', icon: '', income: false }]); setOpen(id); };
  const remove = (r: Row) => { setTouched(true); setOpen(undefined); setRows(rows.filter((q) => q !== r).map((c) => (c.under === r.id ? { ...c, under: r.under } : c))); };
  const hues = rows.map((q) => ({ name: q.name, parent: parentOf(q), income: q.income }));
  return (
    <form class="finform fincats" onSubmit={submit}>
      <div class="formhead"><h2 id="finSheetTitle">Categories</h2></div>
      <p class="fx-catadd"><button type="button" class="small addded" onClick={add}>Add a category</button></p>
      <ul class="catlist fx-cats">
        {ordered.map((r) => {
          // With no icon of its own, its group's, as its transactions show.
          const icon = r.icon || rowOf(r.under)?.icon || undefined, on = open === r.id;
          return (
            <li key={r.id} class={(r.under !== undefined ? 'sub' : '') + (on ? ' open' : '')} data-was={r.was || undefined}>
              <button type="button" class="fx-catrow" aria-expanded={on} onClick={() => setOpen(on ? undefined : r.id)}>
                <Mark kind={icon} type={icon} name={r.name || '?'} size="sm" hue={r.income ? undefined : categoryHue(parentOf(r) || r.name, hues)} />
                <span class="fx-cut">{r.name.trim() || 'New category'}</span>
                <span class="fx-catcaret" aria-hidden="true" />
              </button>
              {on && <div class="fx-catedit" ref={inView}>
                <label><span>Name</span><input aria-label="Name" value={r.name} title="Renaming changes every transaction" autoFocus={!r.was} onInput={(ev) => set(r.id, { name: ev.currentTarget.value })} /></label>
                {/* One with others under it stays a group. */}
                {!rows.some((c) => c.under === r.id) && groups.some((g) => g !== r) && <label><span>Under</span>
                  <select aria-label={`${r.name || 'Category'}'s group`} value={r.under ?? ''} onChange={(ev) => set(r.id, { under: ev.currentTarget.value === '' ? undefined : +ev.currentTarget.value })}>
                    <option value="">No group</option>
                    {groups.filter((g) => g !== r && g.name.trim()).map((g) => <option key={g.id} value={g.id}>{g.name}</option>)}
                  </select></label>}
                <label><span>Icon</span>
                  <select aria-label={`${r.name || 'Category'}'s icon`} value={r.icon} onChange={(ev) => set(r.id, { icon: ev.currentTarget.value })}>
                    {categoryIcons.map(([k, label]) => <option key={k} value={k}>{k || r.under === undefined ? label : 'Its group\u2019s'}</option>)}
                  </select></label>
                <button type="button" class="small danger" aria-label={`Delete ${r.name || 'this category'}`} onClick={() => remove(r)}>Delete</button>
              </div>}
            </li>
          );
        })}
      </ul>
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
