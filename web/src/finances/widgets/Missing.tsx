import { useRef, useState } from 'preact/hooks';
import { MenuButton } from '../../parts/MenuButton';
import { Row, Rows } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { PayMark } from '../Mark';
import { showUndo } from '../../status/UndoNote';
import { dayLong, dayShort, daysBetween, type Lookup, money } from '../money';

/** Days after its day before a bill counts as not seen; and how long it is said. */
const grace = 3, said = 14;

/** A bill not seen yet: its payment and its day. */
export interface Missing { payment: string; due: string }

/** Each followed bill whose last day passed three days to two weeks ago with nothing paid for it. */
export function missingBills(v: finance.View): Missing[] {
  const paid = v.paid || [];
  const out: Missing[] = [];
  for (const x of v.plan.payments || []) {
    const due = v.last?.[x.id];
    if (!due || v.plan.skipped?.includes(`payment:${x.id}:${due}`) || x.card || x.payer || !(x.amount > 0)) continue;
    const late = daysBetween(due, v.today);
    if (late < grace || late > said) continue;
    // Followed: paid in the ledger before; not seen: nothing for this day.
    if (!paid.some((p) => p.payment === x.id && p.due < due) || paid.some((p) => p.payment === x.id && p.due === due)) continue;
    out.push({ payment: x.id, due });
  }
  return out.sort((a, b) => a.due.localeCompare(b.due));
}

/** What may have paid it: money out within the days a bill is matched in, paying nothing planned yet, the nearest amount first. */
export function maybePaid(ledger: finance.Ledger | null | undefined, x: finance.Payment, due: string): finance.Transaction[] {
  const off = (t: finance.Transaction) => Math.abs(-t.amount - x.amount);
  return (ledger?.transactions || []).filter((t) => t.amount < 0 && !t.payment && !t.to && Math.abs(daysBetween(due, t.date)) <= 16)
    .sort((a, b) => off(a) - off(b) || b.date.localeCompare(a.date)).slice(0, 6);
}

export interface MissingProps {
  v: finance.View;
  L: Lookup;
  open?: () => void;
  /** The ledger and the plan, and keeping them (Mark paid, Match, Skip); none on a phone allowed only to look. */
  ledger?: finance.Ledger | null;
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  keep?: (plan: finance.Plan) => Promise<boolean>;
}

export function MissingWidget({ v, L, open, ledger, saveLedger, keep }: MissingProps) {
  const [busy, setBusy] = useState(false);
  // Both as now, for an Undo pressed after they changed.
  const now = useRef({ ledger, plan: v.plan });
  now.current = { ledger, plan: v.plan };
  const list = missingBills(v).filter((m) => L.payment[m.payment]);
  if (!list.length) return null;
  const run = async (words: string, go: () => Promise<boolean>, undo: () => void) => {
    setBusy(true);
    const ok = await go();
    setBusy(false);
    if (ok) showUndo(words, undo);
  };
  const paid = (x: finance.Payment, due: string) => {
    const had = new Set(ledger!.transactions.map((t) => t.id));
    const t: finance.Transaction = { id: '', date: due, account: x.from || v.checking, amount: -x.amount, payee: x.name, institution: x.institution, payment: x.id, ...(x.to || x.card ? { to: x.to || x.card } : {}) };
    run(`${x.name} marked paid`, () => saveLedger!({ ...ledger!, transactions: [...ledger!.transactions, t] }), () => {
      const l = now.current.ledger!;
      saveLedger!({ ...l, transactions: l.transactions.filter((q) => had.has(q.id) || q.payment !== x.id || q.date !== due) });
    });
  };
  const match = (x: finance.Payment, id: string) => {
    const link = (payment: string | undefined) => { const l = now.current.ledger!; return saveLedger!({ ...l, transactions: l.transactions.map((t) => (t.id === id ? { ...t, payment } : t)) }); };
    run(`${x.name} matched`, () => link(x.id), () => link(undefined));
  };
  const skip = (x: finance.Payment, due: string) => {
    const key = `payment:${x.id}:${due}`;
    run(`${x.name} skipped this time`, () => keep!({ ...v.plan, skipped: [...(v.plan.skipped || []), key] }), () => {
      const p = now.current.plan;
      keep!({ ...p, skipped: (p.skipped || []).filter((k) => k !== key) });
    });
  };
  return (
    <Widget title={list.length === 1 ? 'A bill not seen yet' : 'Bills not seen yet'} span="all" kind="fx-missing"
      actions={open && <button type="button" class="small" onClick={open}>Transactions</button>}>
      <Rows kind="fx-rows">
        {list.map((m) => {
          const x = L.payment[m.payment];
          const could = saveLedger && ledger ? maybePaid(ledger, x, m.due) : [];
          return <Row key={m.payment} lead={<PayMark x={x} />} title={x.name} sub={`Due ${dayLong(m.due)}, ${daysBetween(m.due, v.today)} days ago`}
            when={<Amount value={-x.amount} form="full" />} whenPlain
            end={(saveLedger || keep) && <span class="fx-missingdo">
              {saveLedger && ledger && x.amount > 0 && !x.payer && <button type="button" class="small" disabled={busy} title="Adds it to your transactions, on its day" onClick={() => paid(x, m.due)}>Mark paid</button>}
              {!!could.length && <MenuButton cls="small" label="Match" menuLabel={`What paid ${x.name}`} title="It's one of your transactions" disabled={busy}
                items={could.map((t) => ({ label: `${t.payee || t.category || 'A transaction'} · ${dayShort(t.date)} · ${money(-t.amount)}`, onClick: () => match(x, t.id) }))} />}
              {keep && <button type="button" class="small" disabled={busy} title="Not this time: nothing comes out for it" onClick={() => skip(x, m.due)}>Skip</button>}
            </span>} />;
        })}
      </Rows>
    </Widget>
  );
}
