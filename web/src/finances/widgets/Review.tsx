import { useMemo, useRef, useState } from 'preact/hooks';
import { largeCharges } from '../insights';
import { Row, Rows } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { TxMark, txTitle } from '../Transactions';
import { dayShort, type Lookup, money, plural } from '../money';
import { showUndo } from '../../status/UndoNote';
import { CategoryPick } from '../CategoryPick';

/** What waits to be looked over, newest first: brought in from a bank's file and not yet taken or fixed. */
export function toReview(ledger: finance.Ledger | null | undefined, also?: Set<string>): finance.Transaction[] {
  return (ledger?.transactions || []).map((t, i) => ({ t, i })).filter((x) => x.t.review || also?.has(x.t.id))
    .sort((a, b) => b.t.date.localeCompare(a.t.date) || b.i - a.i).map((x) => x.t);
}

/** The plan's rules with one more: this payee always in this category (one already for its name takes the category). */
export function withRule(rules: finance.Rule[] | undefined, payee: string, category: string): finance.Rule[] {
  const all = rules || [], name = payee.trim();
  const at = all.findIndex((r) => !r.prefix && r.match.trim().toLowerCase() === name.toLowerCase());
  return at >= 0 ? all.map((r, i) => (i === at ? { ...r, category } : r)) : [...all, { match: name, category }];
}

/** How many rows it lists before Show more. */
const firstRows = 8;

export interface ReviewProps {
  v: finance.View;
  L: Lookup;
  ledger: finance.Ledger;
  save: (l: finance.Ledger) => Promise<boolean>;
  /** Keeps the plan, for Always for a payee (a Rule, ticked in the category's menu); none, it isn't offered. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
  /** The Dashboard's: a few, and the way to all of them on Transactions. */
  few?: number;
  all?: () => void;
  /** Opens one, to split it or change it. */
  open?: (id: string) => void;
}

/** Transactions brought in that wait to be looked over: each one's category taken (✓) or fixed (its tag, a category picked) in one click. */
export function ReviewWidget({ v, L, ledger, save, keep, few, all, open }: ReviewProps) {
  const [busy, setBusy] = useState(false);
  const [more, setMore] = useState(false);
  // Fixed here (another category picked): kept in view, done, its tag still open to Always.
  const [fixed, setFixed] = useState<Set<string>>(new Set());
  // The ledger as now, for an Undo pressed after it changed.
  const latest = useRef(ledger);
  latest.current = ledger;
  // What needs a look most comes first: a charge unusually large, one with no category, then the rest, newest first.
  const waiting = toReview(ledger, fixed);
  const large = useMemo(() => largeCharges(ledger.transactions, new Set(waiting.map((t) => t.id))), [ledger, fixed]);
  const rank = (t: finance.Transaction) => (large.has(t.id) ? 0 : !t.category && !t.to && !t.splits?.length ? 1 : 2);
  const rows = [...waiting].sort((a, b) => rank(a) - rank(b));
  const list = rows.filter((t) => t.review);
  if (!rows.length) return null;
  const shown = rows.slice(0, few || (more ? rows.length : firstRows));
  // A change to some, kept, then undone with Undo while its note shows: each put back as it was.
  const change = async (words: string, ids: Set<string>, to: (t: finance.Transaction) => finance.Transaction) => {
    if (busy) return false;
    setBusy(true);
    const was = ledger.transactions.filter((t) => ids.has(t.id));
    const ok = await save({ ...ledger, transactions: ledger.transactions.map((t) => (ids.has(t.id) ? to(t) : t)) });
    setBusy(false);
    if (ok) {
      showUndo(words, () => {
        const back = new Map(was.map((t) => [t.id, t])), now = latest.current;
        save({ ...now, transactions: now.transactions.map((t) => back.get(t.id) || t) });
      });
    }
    return ok;
  };
  const done = (t: finance.Transaction, category = t.category) => {
    if (category !== t.category && !few) setFixed(new Set([...fixed, t.id]));
    return change(category && category !== t.category ? `${txTitle(t, L)} put in ${category}` : `${txTitle(t, L)} reviewed`,
      new Set([t.id]), (x) => ({ ...x, category: category || undefined, review: undefined }));
  };
  // Always for this payee: a Rule (what a bank's file brings in next takes it), and each of its own waiting here taken in it.
  const always = async (t: finance.Transaction, category: string) => {
    if (!keep || !t.payee || busy) return;
    const same = rows.filter((x) => !x.to && !x.splits?.length && x.payee?.trim().toLowerCase() === t.payee!.trim().toLowerCase());
    if (!(await change(`${t.payee} always in ${category}`, new Set(same.map((x) => x.id)), (x) => ({ ...x, category, review: undefined })))) return;
    setBusy(true);
    await keep({ ...v.plan, rules: withRule(v.plan.rules, t.payee, category) });
    setBusy(false);
  };
  const names = (v.categories || []);
  const optionsFor = (t: finance.Transaction) => {
    const fit = names.filter((c) => !!c.income === t.amount > 0).map((c) => c.name);
    return t.category && !fit.some((c) => c.toLowerCase() === t.category!.toLowerCase()) ? [t.category, ...fit] : fit;
  };
  return (
    <Widget title={list.length ? `${list.length.toLocaleString('en-US')} to review` : 'All reviewed'} span="all" kind="fx-review" open={all} openLabel="Review them on Transactions"
      actions={list.length > 1 && <button type="button" class="small" disabled={busy} onClick={() => change(`${plural(list.length, 'transaction')} reviewed`, new Set(list.map((t) => t.id)), (x) => ({ ...x, review: undefined }))}>All look right</button>}>
      <Rows kind="fx-rows">
        {shown.map((t) => {
          const a = L.account[t.account];
          const plain = !!t.to || !!t.splits?.length, waits = !!t.review;
          const when = `${t.date === v.today ? 'Today' : dayShort(t.date)} · ${t.to ? `${a?.name || t.account} → ${L.account[t.to]?.name || t.to}` : a?.name || t.account}`;
          const usual = large.get(t.id);
          return <Row key={t.id} lead={<TxMark t={t} categories={v.categories} to={L.account[t.to || '']} />} title={txTitle(t, L)} sub={usual === undefined ? when : <>{when} · <span class="warn">{usual ? `Usually ${money(usual)}` : 'Large'}</span></>}
            when={<Amount value={t.amount} sign={t.amount > 0} tone={t.amount > 0 && !t.to ? 'in' : ''} form="full" currency={a?.currency} />} whenPlain
            end={<span class={'fx-reviewbtns' + (plain ? ' plain' : '')}>
              {open && waits && !t.to && <button type="button" class="small" disabled={busy} aria-label={`Edit ${txTitle(t, L)} on ${dayShort(t.date)}`} title="Split it, or change it" onClick={() => open(t.id)}>Edit</button>}
              {!plain && <CategoryPick category={t.category} options={optionsFor(t)} categories={v.categories} label={`Category for ${txTitle(t, L)} on ${dayShort(t.date)}`}
                always={keep && t.payee ? t.payee : undefined} disabled={busy}
                pick={(c, rule) => (rule ? always(t, c) : done(t, c))} />}
              {waits ? <button type="button" class="fx-reviewok" disabled={busy} aria-label={`${txTitle(t, L)} on ${dayShort(t.date)} looks right`} title="Looks right" onClick={() => done(t)}>
                  <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" /></svg></button>
                : <span class="fx-reviewed" role="img" aria-label="Reviewed"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" /></svg></span>}
            </span>} />;
        })}
      </Rows>
      {!few && rows.length > shown.length && <p class="fx-txmore"><button type="button" class="small" onClick={() => setMore(true)}>Show {rows.length - shown.length} more</button></p>}
    </Widget>
  );
}
