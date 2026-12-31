import { useRef, useState } from 'preact/hooks';
import { showUndo } from '../../status/UndoNote';
import { PayMark } from '../Mark';
import { TxMark } from '../Transactions';
import { dayShort, daysBetween, type Lookup, money, todayISO } from '../money';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';

export interface ChaseProps {
  v: finance.View;
  L: Lookup;
  ledger?: finance.Ledger | null;
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  keep?: (plan: finance.Plan) => Promise<boolean>;
  edit?: (what: string, id?: string) => void;
}

/** How many days ahead a free trial, or a last day to cancel, shows. */
const ahead = 14;

/** What to follow up: free trials about to be charged for, what must be cancelled soon or renews, and money still to come back. Nothing, no card. */
export function ChaseWidget({ v, L, ledger, saveLedger, keep, edit }: ChaseProps) {
  // As now, for an Undo pressed after they changed.
  const now = useRef({ ledger, plan: v.plan });
  now.current = { ledger, plan: v.plan };
  const [busy, setBusy] = useState(false);
  const trials = (v.plan.payments || []).filter((x) => { const n = daysBetween(v.today, x.schedule.start); return x.trial && n >= 0 && n <= ahead; })
    .sort((a, b) => a.schedule.start.localeCompare(b.schedule.start));
  const renewing = (v.cancelBy || []).filter((c) => daysBetween(v.today, c.by) <= ahead && L.payment[c.payment] && L.payment[c.payment].kept !== c.renews);
  const back = v.back || [];
  if (!trials.length && !renewing.length && !back.length) return null;
  const run = async (words: string, go: () => Promise<boolean>, undo: () => unknown) => {
    setBusy(true);
    const ok = await go().catch(() => false);
    setBusy(false);
    if (ok) showUndo(words, undo);
  };
  const canAdd = !!saveLedger && !!ledger;
  /** It came: money in from the same place, today, which ends the wait. */
  const cameBack = (o: finance.Owing) => {
    let had = new Set<string>();
    return run(`${o.payee}’s ${money(o.amount)} added`, () => {
      const l = now.current.ledger!, t = l.transactions.find((q) => q.id === o.transaction);
      if (!t) return Promise.resolve(false);
      had = new Set(l.transactions.map((q) => q.id));
      return saveLedger!({ ...l, transactions: [...l.transactions, { id: '', date: todayISO(), account: t.account, amount: t.back!, payee: t.payee, category: t.category || t.splits?.[0]?.category, institution: t.institution }] });
    }, () => {
      const l = now.current.ledger!;
      return saveLedger!({ ...l, transactions: l.transactions.filter((q) => had.has(q.id) || q.payee !== o.payee || q.amount <= 0) });
    });
  };
  const put = (x: finance.Payment, to: finance.Payment | null) => {
    const p = now.current.plan, list = (p.payments || []).filter((q) => q.id !== x.id || to);
    return keep!({ ...p, payments: list.some((q) => q.id === x.id) ? list.map((q) => (q.id === x.id ? to! : q)) : to ? [...list, to] : list });
  };
  const day = (d: string) => { const n = daysBetween(v.today, d); return n === 0 ? 'today' : n === 1 ? 'tomorrow' : dayShort(d); };
  return (
    <Widget title="To chase" span="all" kind="fx-chase">
      <ul class="fx-reclist">
        {trials.map((x) => {
          const face = <><PayMark x={x} />
            <span class="fx-recname"><strong>{x.name}</strong><span class={daysBetween(v.today, x.schedule.start) <= 2 ? 'warn' : 'muted'}>Trial ends {day(x.schedule.start)} · then <Amount value={x.amount} form="full" /></span></span></>;
          return <li key={x.id}>
            {edit ? <button type="button" class="fx-recface" title="Open it" onClick={() => edit('payment', x.id)}>{face}</button> : <span class="fx-recface">{face}</span>}
            {keep && <button type="button" class="small" disabled={busy} aria-label={`Keep ${x.name}`} title="Pay for it from then on" onClick={() => run(`${x.name} kept`, () => put(x, { ...x, trial: undefined }), () => put(x, x))}>Keep</button>}
            {keep && <button type="button" class="small" disabled={busy} aria-label={`${x.name} is cancelled`} title="You cancelled it with them: take it off your plan" onClick={() => run(`${x.name} taken off`, () => put(x, null), () => put(x, x))}>Cancelled</button>}
          </li>;
        })}
        {renewing.map((c) => {
          const x = L.payment[c.payment];
          const face = <><PayMark x={x} />
            <span class="fx-recname"><strong>{x.name}</strong><span class={daysBetween(v.today, c.by) <= 2 ? 'warn' : 'muted'}>Cancel by {day(c.by)} · or <Amount value={x.amount} form="full" /> on {dayShort(c.renews)}</span></span></>;
          return <li key={x.id}>
            {edit ? <button type="button" class="fx-recface" title="Open it" onClick={() => edit('payment', x.id)}>{face}</button> : <span class="fx-recface">{face}</span>}
            {keep && <button type="button" class="small" disabled={busy} aria-label={`Keep ${x.name}`} title="Let it renew; asks again the next time" onClick={() => run(`${x.name} kept`, () => put(x, { ...x, kept: c.renews }), () => put(x, x))}>Keep</button>}
            {keep && <button type="button" class="small" disabled={busy} aria-label={`${x.name} is cancelled`} title="You cancelled it with them: take it off your plan" onClick={() => run(`${x.name} taken off`, () => put(x, null), () => put(x, x))}>Cancelled</button>}
          </li>;
        })}
        {back.map((o) => {
          const t = ledger?.transactions.find((q) => q.id === o.transaction), late = !!o.by && o.by < v.today;
          const face = <>{t && <TxMark t={t} categories={v.plan.categories} />}
            <span class="fx-recname"><strong>{o.payee}</strong><span class={late ? 'warn' : 'muted'}><Amount value={o.amount} form="full" /> back{o.by ? (late ? ` · due ${dayShort(o.by)}` : ` by ${day(o.by)}`) : ''}</span></span></>;
          return <li key={o.transaction}>
            {edit && t ? <button type="button" class="fx-recface" title="Open it" onClick={() => edit('transaction', o.transaction)}>{face}</button> : <span class="fx-recface">{face}</span>}
            {canAdd && <button type="button" class="small fx-recadd" disabled={busy} aria-label={`${o.payee}’s money is back`} title="Adds it to Transactions, today" onClick={() => void cameBack(o)}>Got it</button>}
          </li>;
        })}
      </ul>
    </Widget>
  );
}
