import { useMemo, useState } from 'preact/hooks';
import { showUndo } from '../../status/UndoNote';
import { brandOf, Mark } from '../Mark';
import { dayText } from '../../format';
import { parseDay, plural as count, todayISO } from '../money';
import { accountNamed, kindNamed, moveAccounts, moveIn, type MoveRow } from '../moveIn';
import { type EditProps, input, num } from './shared';

const newKinds: [string, string][] = [['checking', 'New checking account'], ['savings', 'New savings account'], ['card', 'New credit card'], ['investment', 'New investment account'], ['retirement', 'New retirement account'], ['loan', 'New loan']];

/** "Mar 2022 to Dec 2026", or the one month. */
const span = (from: string, to: string) => { const [a, b] = [from, to].map((d) => dayText(parseDay(d), { month: 'short', year: 'numeric' })); return a === b ? a : `${a} to ${b}`; };
/** "4,210 transactions". */
const plural = (n: number, word: string) => count(n, word).replace(/^\d+/, n.toLocaleString('en-US'));

/** A file with every account in it, from another app: each of its accounts put with one here, or added, then all of it brought in at once. */
export function MoveIn({ rows, back, ...props }: EditProps & { rows: MoveRow[]; back: () => void }) {
  const { plan } = props;
  const accounts = plan.accounts || [], have = props.ledger?.transactions || [];
  const theirs = useMemo(() => moveAccounts(rows), [rows]);
  // Where each goes: an account's ID, "new:<kind>", or "" to leave it out.
  const [into, setInto] = useState<Record<string, string>>(() => Object.fromEntries(theirs.map((a) => [a.name, accountNamed(a.name, accounts) || 'new:' + kindNamed(a.name)])));
  const [balance, setBalance] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  // An ID for each one added, so its rows can point at it before the plan is kept.
  const ids = useMemo(() => {
    const used = new Set(accounts.map((a) => a.id)), out: Record<string, string> = {};
    for (const a of theirs) {
      const base = a.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'account';
      let id = base;
      for (let i = 2; used.has(id); i++) id = `${base}-${i}`;
      used.add(id); out[a.name] = id;
    }
    return out;
  }, [theirs, plan]);
  const idOf = (name: string) => (into[name]?.startsWith('new:') ? ids[name] : into[name] || '');
  const move = useMemo(() => moveIn(rows, Object.fromEntries(theirs.map((a) => [a.name, idOf(a.name)])), have, props.categories || []), [rows, into, props.ledger, props.categories]);
  const bring = async (e: Event) => {
    e.preventDefault();
    if (busy || !move.add.length) return;
    setBusy(true); setProblem('');
    const added: finance.Account[] = theirs.filter((a) => into[a.name].startsWith('new:')).map((a) => ({ id: ids[a.name], name: a.name, kind: into[a.name].slice(4), balance: num(balance[a.name] || ''), updated: props.today || todayISO() }));
    const next = { ...plan, accounts: [...accounts, ...added], categories: move.categories.length ? [...(props.categories || []), ...move.categories] : plan.categories };
    const ok = (!added.length && !move.categories.length || await props.save(next)) && await props.saveLedger!({ ...(props.ledger || { transactions: [] }), transactions: [...have, ...move.add] });
    setBusy(false);
    if (!ok) { setProblem('It could not be kept: try again.'); return; }
    props.close();
    if (props.putBack) showUndo(`${plural(move.add.length, 'transaction')} brought in`, () => props.putBack!(have, true));
  };
  const said = [move.known && `${move.known.toLocaleString('en-US')} already in`, move.joined && `${plural(move.joined, 'transfer')} joined`, move.categories.length && (move.categories.length === 1 ? '1 new category' : `${move.categories.length} new categories`)].filter(Boolean).join(' · ');
  return (
    <form class="finform finimport finmove" onSubmit={bring}>
      <div class="formhead"><h2 id="finSheetTitle">Move in</h2></div>
      <p class="formsub muted">{plural(theirs.length, 'account')} in this file.</p>
      <ul class="importlist movelist">
        {theirs.map((a) => {
          const to = into[a.name], brand = brandOf(undefined, a.name);
          return <li key={a.name}>
            <Mark brand={brand} kind={brand ? undefined : kindNamed(a.name)} name={a.name} size="sm" />
            <span class="grow"><strong>{a.name}</strong><small>{plural(a.rows, 'transaction')} · {span(a.from, a.to)}</small></span>
            <span class="moveto">
              <select aria-label={`Where ${a.name} goes`} value={to} onChange={(e) => setInto({ ...into, [a.name]: (e.target as HTMLSelectElement).value })}>
                {!!accounts.length && <optgroup label="Your accounts">{accounts.map((q) => <option key={q.id} value={q.id}>{q.name}</option>)}</optgroup>}
                <optgroup label="Add it">{newKinds.map(([k, label]) => <option key={k} value={'new:' + k}>{label}</option>)}</optgroup>
                <option value="">Leave it out</option>
              </select>
              {to.startsWith('new:') && <input class="amt" inputmode="decimal" aria-label={`${a.name}: ${to === 'new:card' || to === 'new:loan' ? 'owed' : 'balance'} today`} placeholder={to === 'new:card' || to === 'new:loan' ? 'Owed today' : 'Balance today'}
                value={balance[a.name] || ''} onInput={input((s) => setBalance({ ...balance, [a.name]: s }))} />}
            </span>
          </li>;
        })}
      </ul>
      {said && <p class="muted importnote">{said}</p>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions">
        <button type="button" class="small" onClick={back} disabled={busy}>Pick another file</button><span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>Cancel</button>
        <button type="submit" class="primary small" disabled={busy || !move.add.length}>{move.add.length ? `Bring in ${move.add.length.toLocaleString('en-US')}` : 'All in already'}</button>
      </div>
    </form>
  );
}
