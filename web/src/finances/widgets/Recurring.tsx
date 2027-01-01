import { useEffect, useRef, useState } from 'preact/hooks';
import { MenuButton } from '../../parts/MenuButton';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { PayMark, Who } from '../Mark';
import { showUndo } from '../../status/UndoNote';
import { startWith } from '../forms/shared';
import { dayLong, dayShort, daysBetween, type Lookup, money, amountsHidden } from '../money';
import { maybePaid, movedBy, recurringDue, skipKey, transactionOf, type Waiting, withMoved } from '../recurring';

export interface RecurringProps {
  v: finance.View;
  L: Lookup;
  /** The ledger and the plan, and keeping them (Add, Match, Skip); none on a phone allowed only to look. */
  ledger?: finance.Ledger | null;
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  keep?: (plan: finance.Plan) => Promise<boolean>;
  /** Opens a new transaction's form, filled in with the one tapped. */
  edit?: () => void;
}

/** How many show before Show all. */
const few = 5;

/** What comes round by itself, on its day: added to Transactions with one tap, or skipped. Nothing to show, no card. */
export function RecurringWidget({ v, L, ledger, saveLedger, keep, edit }: RecurringProps) {
  // Both as now: for the next of several taps, and for an Undo pressed after they changed.
  const now = useRef({ ledger, plan: v.plan });
  now.current = { ledger, plan: v.plan };
  // Tapped, on their way: gone from the list at once, back if they weren't kept. One is saved after another, each on what
  // the last left, so taps in a row all count.
  const [gone, setGone] = useState<Set<string>>(new Set());
  const line = useRef<Promise<unknown>>(Promise.resolve());
  const [all, setAll] = useState(false);
  const due = recurringDue(v, ledger).filter((w) => (w.person ? L.person[w.person] : L.payment[w.payment]));
  const nameOf = (w: Waiting) => (w.person ? `${L.person[w.person]?.name}’s paycheck` : L.payment[w.payment]?.name);
  useEffect(() => {
    const still = new Set(due.map(skipKey));
    setGone((g) => { const left = [...g].filter((k) => still.has(k)); return left.length === g.size ? g : new Set(left); });
  }, [v]);
  const list = due.filter((w) => !gone.has(skipKey(w)));
  if (!list.length) return null;
  const hide = (ws: Waiting[], on: boolean) => setGone((g) => { const next = new Set(g); for (const w of ws) if (on) next.add(skipKey(w)); else next.delete(skipKey(w)); return next; });
  /** Does one change once those before it are kept and shown, and offers its Undo. */
  const run = (ws: Waiting[], words: string, go: () => Promise<boolean>, undo: () => Promise<unknown>) => {
    hide(ws, true);
    const next = line.current.then(async () => {
      const was = now.current;
      const ok = await go().catch(() => false);
      if (!ok) { hide(ws, false); return; }
      showUndo(words, () => { line.current = line.current.then(() => undo()).then(() => hide(ws, false), () => hide(ws, false)); });
      // Drawn with what was kept before the next is built on it.
      for (let i = 0; i < 40 && now.current.ledger === was.ledger && now.current.plan === was.plan; i++) await new Promise((r) => setTimeout(r, 25));
    });
    line.current = next;
  };
  const add = (ws: Waiting[]) => {
    let had = new Set<string>(), by: Record<string, number> = {}, was: finance.Account[] = [];
    run(ws, ws.length === 1 ? `${nameOf(ws[0])} added` : `${ws.length} added`, async () => {
      const l = now.current.ledger!, made = ws.map((w) => transactionOf(v, l, w));
      had = new Set(l.transactions.map((t) => t.id));
      if (!(await saveLedger!({ ...l, transactions: [...l.transactions, ...made] }))) return false;
      // Paid the day the balances were typed: they go down with it.
      by = keep ? movedBy(v, now.current.plan, made) : {};
      was = now.current.plan.accounts || [];
      return !Object.keys(by).length || keep!(withMoved(now.current.plan, by));
    }, async () => {
      // Back to what each was, unless it was typed in again since.
      if (Object.keys(by).length) {
        const then = withMoved({ ...now.current.plan, accounts: was }, by).accounts!, p = now.current.plan;
        await keep!({ ...p, accounts: p.accounts?.map((a) => (by[a.id] && then.some((q) => q.id === a.id && q.balance === a.balance && (q.pending || 0) === (a.pending || 0)) ? { ...a, balance: was.find((q) => q.id === a.id)!.balance, pending: was.find((q) => q.id === a.id)!.pending } : a)) });
      }
      const l = now.current.ledger!;
      return saveLedger!({ ...l, transactions: l.transactions.filter((t) => had.has(t.id) || !ws.some((w) => (w.person ? t.pay === w.person && t.date === w.due : t.payment === w.payment && (t.date === w.due || t.date === v.today)))) });
    });
  };
  const match = (w: Waiting, id: string) => {
    const link = (on: boolean) => { const l = now.current.ledger!; return saveLedger!({ ...l, transactions: l.transactions.map((t) => (t.id === id ? { ...t, [w.person ? 'pay' : 'payment']: on ? w.person || w.payment : undefined } : t)) }); };
    run([w], `${nameOf(w)} matched`, () => link(true), () => link(false));
  };
  const skip = (w: Waiting) => run([w], `${nameOf(w)} skipped this time`,
    () => keep!({ ...now.current.plan, skipped: [...(now.current.plan.skipped || []), skipKey(w)] }),
    () => { const p = now.current.plan; return keep!({ ...p, skipped: (p.skipped || []).filter((k) => k !== skipKey(w)) }); });
  const dayOf = (d: string) => { const n = daysBetween(d, v.today); return n === 0 ? 'Today' : n === 1 ? 'Yesterday' : <><span class="fx-recday">{dayLong(d)}</span><span class="fx-recshort">{dayShort(d)}</span></>; };
  const canAdd = !!saveLedger && !!ledger;
  // One that looks typed in already (its Match) is for a person to say: Add all leaves it.
  const could = new Map(list.map((w) => [skipKey(w), canAdd ? maybePaid(v, ledger, w) : []]));
  const sure = list.filter((w) => !could.get(skipKey(w))!.length);
  const shown = all || list.length <= few + 1 ? list : list.slice(0, few);
  return (
    <Widget title="Recurring" span="all" kind="fx-recurring"
      actions={canAdd && sure.length > 1 && <button type="button" class="small" title={sure.length < list.length ? 'Leaves the ones that look added already' : 'Adds each to Transactions, on its day'} onClick={() => add(sure)}>{sure.length < list.length ? `Add ${sure.length}` : `Add all ${list.length}`}</button>}>
      <ul class="fx-reclist">
        {shown.map((w) => {
          const x = L.payment[w.payment], name = nameOf(w), t = transactionOf(v, ledger, w);
          const maybe = could.get(skipKey(w))!;
          const face = <>
            {w.person ? <Who name={L.person[w.person]!.name} n={L.order[w.person] ?? 0} /> : <PayMark x={x} />}
            <span class="fx-recname"><strong>{name}</strong>
              <span class="muted">{amountsHidden() ? <span class="fx-amount fx-masked">{money(t.amount)}</span> : <Amount value={t.amount} sign={t.amount > 0} tone={t.amount > 0 ? 'in' : ''} form="full" />} · {dayOf(w.due)}</span></span>
          </>;
          return <li key={skipKey(w)}>
            {canAdd && edit ? <button type="button" class="fx-recface" title="Change it first" onClick={() => { startWith(t); edit(); }}>{face}<span class="sr">, change it first</span></button> : <span class="fx-recface">{face}</span>}
            {!!maybe.length && <MenuButton cls="small" label="Match" menuLabel={`What was ${name}`} title="It's one of your transactions"
              items={maybe.map((q) => ({ label: `${q.payee || q.category || 'A transaction'} · ${dayShort(q.date)} · ${money(Math.abs(q.amount))}`, onClick: () => match(w, q.id) }))} />}
            {keep && <button type="button" class="small" aria-label={`Skip ${name}`} title="Not this time" onClick={() => skip(w)}>Skip</button>}
            {canAdd && <button type="button" class="small fx-recadd" aria-label={`Add ${name}`} title="Adds it to Transactions, on its day" onClick={() => add([w])}>Add</button>}
          </li>;
        })}
      </ul>
      {shown.length < list.length && <button type="button" class="small fx-recmore" onClick={() => setAll(true)}>Show all {list.length}</button>}
    </Widget>
  );
}
