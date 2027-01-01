import { useNarrow } from '../parts/narrow';
import { sentence } from './ui/veil';
import { RecurringWidget } from './widgets/Recurring';
import { Blank } from './ui/Blank';
import { Suggest } from './forms/Suggest';
import { Crumbs } from '../parts/Crumbs';
import { Fragment } from 'preact';
import { useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks';
import { Empty } from '../parts/Empty';
import { MenuButton } from '../parts/MenuButton';
import { Row, Rows } from '../parts/Row';
import { Amount, Stat } from './ui/Amount';
import { Widget } from './ui/Widget';
import { AcctMark, Mark, payeeBrand } from './Mark';
import { hue } from './ui/Legend';
import { paysBill, sortable } from './guessCategory';
import { joined, type Pair, pairs, suggestLinks, withLearned } from './importData';
import { categoryHue } from './hues';
import { balanceAfter, asSpent, pastPeriods, rateOf, runsFrom } from './model';
import { allPayments, dayLong, dayShort, type Lookup, money, moneyIn, monthName, owed, plural } from './money';
import { tagsOf } from './reportData';
import { understand } from './ask';
import { AnswerLine } from './widgets/Answer';
import { allRules } from './importData';
import { showUndo } from '../status/UndoNote';
import { ReviewWidget } from './widgets/Review';
import { type SyncBank, SyncButton } from './widgets/Sync';
import { shownNote } from './payees';

export interface TransactionsProps {
  /** Finances says over it that it can't be read. */
  unread?: boolean;
  phone?: boolean;
  v: finance.View;
  L: Lookup;
  /** The ledger; null until it is read. */
  ledger: finance.Ledger | null;
  /** Opens a transaction's form, or the categories; none on a phone allowed only to look. */
  edit?: (what: 'transaction' | 'categories' | 'budgets' | 'import' | 'bank' | 'logos' | 'rules' | 'applepay', id?: string) => void;
  /** Whether Logos is offered: the computer can ask a company's website for its real logo; a phone can't. */
  logos?: boolean;
  /** Offers the iPhone's Apple Pay Shortcut: to the household's own devices, not a member's. */
  tap?: boolean;
  /** Whether From the bank is offered: SimpleFIN is read on the computer only. */
  bank?: boolean;
  /** A bank connected no longer lets the homelab in. */
  bankAgain?: boolean;
  /** Sync now, on a phone or another computer. */
  sync?: SyncBank;
  /** Opened filtered from another view (a report's row, a Dashboard card): back to it. */
  back?: { label: string; go: () => void };
  /** Reads a receipt by its name, for a phone allowed only to look (its rows open no form). */
  readReceipt?: (name: string) => Promise<string>;
  /** Keeps the ledger, for a link made or said Not it; none on a phone allowed only to look. */
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Keeps the plan, for Always for this payee (a Rule) under To review. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
}

function LinksWidget({ v, L, ledger, save }: { v: finance.View; L: Lookup; ledger: finance.Ledger; save: (l: finance.Ledger) => Promise<boolean> }) {
  const [busy, setBusy] = useState(false);
  const found = suggestLinks(ledger.transactions, allPayments(v.plan).filter((x) => !x.card), v.dues || {}, v.checking, withLearned(paysBill, ledger.transactions));
  if (!found.size) return null;
  const list = ledger.transactions.filter((t) => found.has(t.id)).reverse();
  const keep = async (change: (t: finance.Transaction) => finance.Transaction) => {
    if (busy) return;
    setBusy(true);
    await save({ ...ledger, transactions: ledger.transactions.map(change) });
    setBusy(false);
  };
  const link = (ids: string[]) => keep((t) => (ids.includes(t.id) ? { ...t, payment: found.get(t.id)!.payment } : t));
  const notIt = (id: string) => keep((t) => (t.id === id ? { ...t, notPlanned: true } : t));
  return (
    <Widget title="These look like planned payments" span="all" kind="fx-links"
      actions={list.length > 1 && <button type="button" class="small" disabled={busy} onClick={() => link(list.map((t) => t.id))}>Link all {list.length}</button>}>
      <Rows kind="fx-rows">
        {list.map((t) => {
          const g = found.get(t.id)!, x = L.payment[g.payment];
          return <Row key={t.id} lead={<TxMark t={t} categories={v.categories} to={L.account[t.to || '']} />} title={txTitle(t, L)}
            sub={sentence(() => `${dayLong(t.date)} · looks like ${x?.name || g.payment}, planned ${money(x?.amount || 0)} for ${dayShort(g.due)}`)}
            when={<Amount value={t.amount} sign={t.amount > 0} tone={t.amount > 0 ? 'in' : ''} form="full" />} whenPlain
            end={<span class="fx-linkbtns">
              <button type="button" class="small" disabled={busy} aria-label={`Link ${t.payee || 'it'} on ${dayLong(t.date)} to ${x?.name}`} onClick={() => link([t.id])}>Link</button>
              <button type="button" class="small" disabled={busy} aria-label={`${t.payee || 'It'} on ${dayLong(t.date)} is not ${x?.name}`} onClick={() => notIt(t.id)}>Not it</button>
            </span>} />;
        })}
      </Rows>
    </Widget>
  );
}

export function ReceiptView({ url }: { url: string }) {
  return url.startsWith('data:application/pdf')
    ? <object class="receiptview pdf" data={url} type="application/pdf" aria-label="The receipt"><p class="muted">A PDF receipt, kept with this transaction.</p></object>
    : <img class="receiptview" src={url} alt="The receipt" />;
}

/** A category's icon: its own, else its group's; none, none. */
export function iconOf(categories: finance.Category[] | undefined, name: string | undefined): string | undefined {
  const c = (categories || []).find((q) => q.name.toLowerCase() === (name || '').toLowerCase());
  return c?.icon || (c?.parent ? iconOf(categories, c.parent) : undefined);
}

export function TxMark({ t, size, categories, to }: { t: finance.Transaction; size?: 'sm' | 'lg'; categories?: finance.Category[]; /** The account a transfer went into: a card's payment has the card's logo. */ to?: finance.Account }) {
  if (t.to && to) return <AcctMark a={to} size={size} />;
  const brand = t.to ? undefined : payeeBrand(t.institution, t.payee);
  const cat = t.splits?.length ? t.splits[0].category : t.category;
  const icon = t.to ? 'savings' : iconOf(categories, cat);
  return <Mark brand={brand} kind={brand ? undefined : icon} name={t.payee || '?'} type={brand ? undefined : icon} size={size} auto={!t.to && !icon && t.institution !== 'none' && !!t.payee?.trim()} hue={t.to ? undefined : categoryHue(cat, categories)} />;
}

/** What a transaction is, in words: its payee, or where a transfer went. */
export const txTitle = (t: finance.Transaction, L: Lookup): string => t.payee || (t.to ? `To ${L.account[t.to]?.name || 'another account'}` : 'No payee');

/** A transaction's categories: its own, or its parts'. */
const catsOf = (t: finance.Transaction): string[] => (t.splits?.length ? t.splits.map((s) => s.category) : t.category ? [t.category] : []);

/** What a word of the search asks of an amount: ">100" over it, "<20" under it; null for any other word. */
export function amountAsked(w: string): ((amount: number) => boolean) | null {
  const m = /^([<>])=?\$?(\d[\d,]*(?:\.\d+)?)$/.exec(w);
  if (!m) return null;
  const n = Number(m[2].replace(/,/g, ''));
  return (a) => (m[1] === '>' ? Math.abs(a) >= n : Math.abs(a) <= n);
}

/** What of a transaction the search reads, its accounts' names aside: worked out once for each (years of them took two seconds a letter
 * typed), and let go with it. A change makes a new one. */
const withCommas = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const ownWords = new WeakMap<finance.Transaction, string>();
const wordsOf = (t: finance.Transaction, L: Lookup): string => {
  let own = ownWords.get(t);
  if (own === undefined) {
    own = [t.payee, ...catsOf(t), t.note, ...(t.tags || []), Math.abs(t.amount).toFixed(2), withCommas.format(Math.abs(t.amount)), dayShort(t.date)].filter(Boolean).join(' ').toLowerCase();
    ownWords.set(t, own);
  }
  return [own, L.account[t.account]?.name, t.to && L.account[t.to]?.name].filter(Boolean).join(' ').toLowerCase();
};

/** Whether a transaction has every word typed (">100" and "<20" ask of its amount). */
export const finds = (t: finance.Transaction, L: Lookup, q: string): boolean =>
  q.toLowerCase().split(/\s+/).filter(Boolean).every((w) => { const amount = amountAsked(w); return amount ? amount(t.amount) : wordsOf(t, L).includes(w); });

function PairsWidget({ L, ledger, save }: { L: Lookup; ledger: finance.Ledger; save: (l: finance.Ledger) => Promise<boolean> }) {
  const [busy, setBusy] = useState(false);
  const list = pairs(ledger.transactions);
  if (!list.length) return null;
  const keep = async (change: (txs: finance.Transaction[]) => finance.Transaction[]) => {
    if (busy) return;
    setBusy(true);
    await save({ ...ledger, transactions: change(ledger.transactions) });
    setBusy(false);
  };
  const join = (ps: Pair[]) => keep((txs) => {
    const gone = new Set(ps.map((p) => p.in.id)), made = new Map(ps.map((p) => [p.out.id, joined(p)]));
    return txs.filter((t) => !gone.has(t.id)).map((t) => made.get(t.id) || t);
  });
  const apart = (p: Pair) => keep((txs) => txs.map((t) => (t.id === p.out.id || t.id === p.in.id ? { ...t, apart: true } : t)));
  const name = (id: string) => L.account[id]?.name || id;
  return (
    <Widget title="These look like transfers" span="all" kind="fx-pairs"
      actions={list.length > 1 && <button type="button" class="small" disabled={busy} onClick={() => join(list)}>Join all {list.length}</button>}>
      <Rows kind="fx-rows">
        {list.map((p) => (
          <Row key={p.out.id + p.in.id} lead={<TxMark t={joined(p)} />} title={`${name(p.out.account)} → ${name(p.in.account)}`}
            sub={`${p.out.payee || 'Out'}, ${dayShort(p.out.date)} · ${p.in.payee || 'in'}, ${dayShort(p.in.date)}`}
            when={<Amount value={-p.out.amount} form="full" />} whenPlain
            end={<span class="fx-linkbtns">
              <button type="button" class="small" disabled={busy} aria-label={`Join ${money(-p.out.amount)} from ${name(p.out.account)} to ${name(p.in.account)}`} onClick={() => join([p])}>Join</button>
              <button type="button" class="small" disabled={busy} aria-label={`${money(-p.out.amount)} from ${name(p.out.account)} to ${name(p.in.account)} is not one transfer`} onClick={() => apart(p)}>Not one transfer</button>
            </span>} />
        ))}
      </Rows>
    </Widget>
  );
}

/** What the import found to check, in one slim bar (DEV-13): how many transfers and planned payments, and Review,
 * which opens their two lists under it. None, no bar. */
function ToCheckBar({ v, L, ledger, save }: { v: finance.View; L: Lookup; ledger: finance.Ledger; save: (l: finance.Ledger) => Promise<boolean> }) {
  const [open, setOpen] = useState(false);
  // Every transaction is looked at: only when they or the plan change, never for each letter searched.
  const transfers = useMemo(() => pairs(ledger.transactions).length, [ledger.transactions]);
  const payments = useMemo(() => suggestLinks(ledger.transactions, allPayments(v.plan).filter((x) => !x.card), v.dues || {}, v.checking, withLearned(paysBill, ledger.transactions)).size, [ledger.transactions, v.plan, v.dues, v.checking]);
  if (!transfers && !payments) return null;
  const words = [transfers && plural(transfers, 'transfer'), payments && plural(payments, 'planned payment')].filter(Boolean).join(' · ');
  return (
    <>
      <div class="fx-tocheck" role="group" aria-label="To check">
        <span class="fx-tocheckwords">{words} to check</span>
        <button type="button" class="small" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Done' : 'Review'}</button>
      </div>
      {open && <PairsWidget L={L} ledger={ledger} save={save} />}
      {open && <LinksWidget v={v} L={L} ledger={ledger} save={save} />}
    </>
  );
}

/** What the bank still shows as pending, above the days: seen, never edited or counted, as each comes in by itself once posted. */
function PendingDay({ v, L, account }: { v: finance.View; L: Lookup; account: string }) {
  const [more, setMore] = useState(false);
  const rows = (v.plan.accounts || []).filter((a) => !account || a.id === account).flatMap((a) => (a.unposted || []).map((u) => ({ a, u }))).sort((x, y) => y.u.date.localeCompare(x.u.date));
  if (!rows.length) return null;
  const few = 5;
  return (
    <section class="fx-txday fx-txpending" aria-label="Pending">
      <h3><span>Pending</span><span class="fx-txdaysum"><Amount value={rows.reduce((n, { a, u }) => n + u.amount * rateOf(v.plan, a), 0)} sign form="full" /><span class="fx-hidden"> not posted yet</span></span></h3>
      <Rows kind="fx-rows">
        {(more ? rows : rows.slice(0, few)).map(({ a, u }, i) => <Row key={a.id + i} lead={<span class="fx-txlead"><TxMark t={{ id: '', account: a.id, date: u.date, amount: u.amount, payee: u.payee } as finance.Transaction} categories={v.categories} /></span>}
          title={u.payee || 'Pending'} sub={<><span class="fx-txcat">{dayShort(u.date)}</span><span class="fx-txsep"> · </span><span class="fx-txacct"><AcctMark a={a} size="sm" /><span class="fx-txacctname">{L.account[a.id]?.name || a.name}</span></span></>} when={<Amount value={u.amount} sign={u.amount > 0} form="full" currency={a.currency} />} whenPlain />)}
      </Rows>
      {rows.length > few && !more && <p class="fx-txmore"><button type="button" class="small" onClick={() => setMore(true)}>Show {rows.length - few} more</button></p>}
    </section>
  );
}

/** How many transactions are drawn at first, and more each time Show more is clicked. */
export const txPage = 200;

/** What Transactions is sorted by (the column header, on a wide screen), and whether up (oldest, A to Z, most out first). */
export type TxSort = { by: 'date' | 'payee' | 'category' | 'account' | 'amount'; up: boolean };
const sortKey = 'homelab.finances.txSort';
const newestFirst: TxSort = { by: 'date', up: false };
/** The sort this device keeps (newest first when none, or none can be read). */
const readSort = (): TxSort => {
  try {
    const x = JSON.parse(localStorage.getItem(sortKey) || 'null');
    if (x && ['date', 'payee', 'category', 'account', 'amount'].includes(x.by) && typeof x.up === 'boolean') return { by: x.by, up: x.up };
  } catch { /* none kept */ }
  return newestFirst;
};
const keepSort = (x: TxSort) => { try { localStorage.setItem(sortKey, JSON.stringify(x)); } catch { /* not kept */ } };
/** The columns a wide screen heads the rows with, and which way each sorts first: a date newest first, words A to Z, amounts most out first. */
/** The sort as a pop-up's choices, for a narrow page whose column names (which sort) aren't shown: each by its usual way. */
export const sortChoices: [string, string][] = [['date:false', 'Newest first'], ['date:true', 'Oldest first'], ['amount:true', 'Amount, most out first'], ['amount:false', 'Amount, most in first'],
  ['payee:true', 'Payee, A to Z'], ['category:true', 'Category, A to Z'], ['account:true', 'Account, A to Z']];
const sortValue = (x: TxSort) => (sortChoices.some(([k]) => k === `${x.by}:${x.up}`) ? `${x.by}:${x.up}` : `${x.by}:true`);
const sortOf = (k: string): TxSort => { const [by, up] = k.split(':'); return { by: by as TxSort['by'], up: up === 'true' }; };
const columns: [TxSort['by'], string, boolean][] = [['date', 'Date', false], ['payee', 'Payee', true], ['category', 'Category', true], ['account', 'Account', true], ['amount', 'Amount', true]];

/** What Transactions opens filtered to next (a Reports row picked it): a category or group, a month, words. Then everything again. */
let opening: { category?: string; month?: string; q?: string; account?: string } = {};
export const showTransactions = (f: { category?: string; month?: string; q?: string; account?: string }) => { opening = f; };

export function Transactions({ unread, v, L, ledger, edit, readReceipt, saveLedger, keep, logos, bank, bankAgain, tap, sync, back, phone }: TransactionsProps) {
  const narrow = useNarrow();
  // Taken once, as it opens: a later visit opens on everything.
  const [first] = useState(() => { const f = opening; opening = {}; return f; });
  // The receipt shown under its row, on a phone allowed only to look: read, still reading, or why not.
  const [seen, setSeen] = useState<{ id: string; url?: string; problem?: string } | null>(null);
  const look = async (t: finance.Transaction) => {
    if (seen?.id === t.id) { setSeen(null); return; }
    setSeen({ id: t.id });
    // Read late, after another row was opened (or this one closed), it is not shown.
    const still = (next: { id: string; url?: string; problem?: string }) => setSeen((now) => (now?.id === t.id ? next : now));
    try { still({ id: t.id, url: await readReceipt!(t.receipt!) }); } catch (e) { still({ id: t.id, problem: String((e as Error)?.message || e) }); }
  };
  const [q, setQ] = useState(first.q || '');
  const [accountPick, setAccount] = useState(first.account || '');
  const [categoryPick, setCategory] = useState(first.category || '');
  const [monthPick, setMonthPick] = useState(first.month || '');
  // The days typed under Dates….
  const [typedDays, setTypedDays] = useState({ from: '', to: '' });
  const [way, setWay] = useState('');
  // Only those with no category yet (Uncategorized).
  // On a phone the pop-ups wait behind Filters, so the list starts near the top.
  const [filters, setFilters] = useState(false);
  const [barePick, setBare] = useState(false);
  const [tagPick, setTag] = useState('');
  // How many rows are drawn, for the filters they were asked for: a year of bank files is thousands, and drawing every
  // one made typing in the search slow. Another filter starts again from the first page.
  const [drawn, setDrawn] = useState({ key: '', n: txPage });
  // Picking rows to change together: which are picked, the category typed for them, Delete asked once, saving.
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [catFor, setCatFor] = useState('');
  const [tagFor, setTagFor] = useState('');
  const [sure, setSure] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [sort, setSortState] = useState<TxSort>(readSort);
  const setSort = (x: TxSort) => { keepSort(x); setSortState(x); };
  // While selecting, outside a field or a sheet: Ctrl+A (⌘A) selects every row shown, Escape stops selecting (Shortcuts.tsx says so).
  const keyed = useRef({ all: () => {}, stop: () => {} });
  // The ledger as now, for an Undo pressed after it changed.
  const latest = useRef(ledger);
  // The row last clicked while selecting, where a Shift+click's range starts.
  const anchor = useRef('');
  latest.current = ledger;
  useLayoutEffect(() => {
    if (!picking) return undefined;
    const keys = (e: KeyboardEvent) => {
      if (e.defaultPrevented || document.documentElement.classList.contains('sheet-open') || !document.getElementById('finances')?.classList.contains('active')) return;
      if ((e.target as Element).closest?.('input, textarea, select, [contenteditable], [role=menu], dialog, .sheet')) return;
      if (e.key === 'Escape') { e.preventDefault(); keyed.current.stop(); }
      else if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'a') { e.preventDefault(); keyed.current.all(); }
    };
    document.addEventListener('keydown', keys);
    return () => document.removeEventListener('keydown', keys);
  }, [picking]);
  if (!ledger) return unread ? null : <div class="fin"><Empty>Reading…</Empty></div>;
  const all = ledger.transactions;
  // What each came to in the plan's currency, so the totals add up (an account may keep another).
  const home = new Map(asSpent(v, all).map((t) => [t.id, t]));
  const amt = (t: finance.Transaction) => home.get(t.id)?.amount ?? t.amount;
  // Between the household's own accounts; a payment into a loan is spent, under the category it is given.
  const moved = (t: finance.Transaction) => !!(home.get(t.id) || t).to;
  const catsHere = (t: finance.Transaction) => catsOf(home.get(t.id) || t);
  // Each category in the ledger, and the group of any that has one (Food, for Groceries and Eating out): a group finds all of its own.
  const groupOf = new Map((v.categories || []).filter((c) => c.parent).map((c) => [c.name.toLowerCase(), c.parent!]));
  const used = [...new Set(all.flatMap(catsHere))];
  const cats = [...new Set([...used, ...used.map((c) => groupOf.get(c.toLowerCase())).filter((g): g is string => !!g)])].sort();
  const inCategory = (t: finance.Transaction, c: string) => catsHere(t).some((x) => x === c || groupOf.get(x.toLowerCase())?.toLowerCase() === c.toLowerCase());
  const tags = tagsOf(all);
  const months = [...new Set(all.map((t) => t.date.slice(0, 7)))].sort().reverse();
  const accounts = (v.plan.accounts || []).filter((a) => all.some((t) => t.account === a.id || t.to === a.id));
  // A pick whose last transaction went (deleted, or moved to another category or month) filters by
  // nothing: its menu would show Every … while the list stayed empty.
  const account = accounts.some((a) => a.id === accountPick) ? accountPick : '';
  const category = cats.includes(categoryPick) ? categoryPick : '';
  const nowPay = v.periods[0], lastPay = pastPeriods(v)[0];
  const spans: Record<string, { start: string; last: string; label: string }> = {};
  if (nowPay) spans['pay:0'] = { start: nowPay.start, last: nowPay.last, label: `This paycheck · ${dayShort(nowPay.start)} – ${dayShort(nowPay.last)}` };
  if (lastPay) spans['pay:-1'] = { start: lastPay.start, last: lastPay.last, label: `Last paycheck · ${dayShort(lastPay.start)} – ${dayShort(lastPay.last)}` };
  const years = [...new Set(months.map((m) => m.slice(0, 4)))];
  for (const y of years) spans['year:' + y] = { start: `${y}-01-01`, last: `${y}-12-31`, label: y };
  // Typed the wrong way round, the two days still name the stretch between them; one left empty is open.
  const [d1, d2] = typedDays.from && typedDays.to ? [typedDays.from, typedDays.to].sort() : [typedDays.from, typedDays.to || '9999'];
  spans.dates = { start: d1, last: d2, label: d1 && typedDays.to ? `${dayShort(d1)} – ${dayShort(d2)}` : d1 ? `Since ${dayShort(d1)}` : typedDays.to ? `Up to ${dayShort(d2)}` : 'Dates' };
  const span = spans[monthPick];
  const month = months.includes(monthPick) || span ? monthPick : '';
  const tag = tags.includes(tagPick) ? tagPick : '';
  // Those with no category: money in or out, not a move between the household's own accounts, nor one paying a planned bill.
  const isBare = (t: finance.Transaction) => !t.to && !t.payment && !catsOf(t).some(Boolean);
  const bareCount = all.filter(isBare).length;
  const bare = barePick && bareCount > 0;
  // Those of them that say what they are, sorted in one go.
  const sorts = useMemo(() => (bareCount && saveLedger ? sortable(ledger, v.plan, v.categories || [], isBare) : new Map<string, string>()), [ledger, v.plan, v.categories, !saveLedger]);
  // Asked in words ("eating out since June"): the days and the category come out of them, the rest is searched for.
  const said = understand(q, v.today, cats);
  const asked = (said ? said.words : q).trim().toLowerCase().replace(/([<>]=?)\s+/g, '$1').split(/\s+/).filter(Boolean).map((w) => ({ w, amount: amountAsked(w) }));
  // Every filter but the month: what the bars by month are drawn from, so a month picked on them keeps the others.
  const anyMonth = all.filter((t) => (!account || t.account === account || t.to === account)
    && (!category || inCategory(t, category))
    && (!bare || isBare(t))
    && (!tag || !!t.tags?.includes(tag))
    && (!way || (way === 'move' ? moved(t) : !moved(t) && (way === 'in' ? t.amount > 0 : t.amount < 0)))
    && (!said || ((!said.from || t.date >= said.from) && (!said.to || t.date <= said.to) && (!said.category || inCategory(t, said.category)) && (!said.way || (!moved(t) && (said.way === 'in' ? t.amount > 0 : t.amount < 0)))))
    && asked.every(({ w, amount }) => (amount ? amount(t.amount) : wordsOf(t, L).includes(w))));
  const shown = !month ? anyMonth : anyMonth.filter((t) => (span ? t.date >= span.start && t.date <= span.last : t.date.startsWith(month)));
  // What of it the category picked takes: a split one's own parts, so the totals are the category's.
  const onlyCat = category || said?.category || '';
  const inPick = (x: string) => x === onlyCat || groupOf.get(x.toLowerCase())?.toLowerCase() === onlyCat.toLowerCase();
  const partOf = (t: finance.Transaction) => { const h = home.get(t.id) || t; return onlyCat && h.splits?.length ? h.splits.reduce((n, x) => n + (inPick(x.category) ? x.amount : 0), 0) : h.amount; };
  const filtered = shown.length !== all.length;
  // Each filter in use, as a chip that takes it off (DEV-13); Clear takes them all off.
  const ways: Record<string, string> = { out: 'Money out', in: 'Money in', move: 'Between my accounts' };
  const inUse = [
    q.trim() && { what: 'search', label: `“${q.trim()}”`, off: () => setQ('') },
    account && { what: 'account', label: L.account[account]?.name || account, off: () => setAccount('') },
    category && { what: 'category', label: category, off: () => setCategory('') },
    bare && { what: 'category', label: 'Uncategorized', off: () => setBare(false) },
    tag && { what: 'tag', label: `#${tag}`, off: () => setTag('') },
    month && { what: 'month', label: span ? span.label.split(' · ')[0] : `${monthName(month + '-01')} ${month.slice(0, 4)}`, off: () => setMonthPick('') },
    way && { what: 'in or out', label: ways[way] || way, off: () => setWay('') },
  ].filter((f): f is { what: string; label: string; off: () => void } => !!f);
  // What each row says in its columns, for the sort as for the row.
  const catOf = (t: finance.Transaction) => (t.splits?.length ? t.splits.map((x) => x.category).join(', ') : catsHere(t)[0] || (t.to ? 'Transfer' : 'No category'));
  const acctOf = (t: finance.Transaction) => (t.to ? `${L.account[t.account]?.name || t.account} → ${L.account[t.to]?.name || t.to}` : L.account[t.account]?.name || t.account);
  // Newest first (the ledger is oldest first), or by the column picked, newest first among the same; Show more and a
  // Shift+click range follow the order shown.
  const byWords = (f: (t: finance.Transaction) => string) => (x: finance.Transaction, y: finance.Transaction) => f(x).localeCompare(f(y), undefined, { sensitivity: 'base' });
  const cmp = sort.by === 'payee' ? byWords((t) => txTitle(t, L)) : sort.by === 'category' ? byWords(catOf) : sort.by === 'account' ? byWords(acctOf) : sort.by === 'amount' ? (x: finance.Transaction, y: finance.Transaction) => amt(x) - amt(y) : null;
  const newest = [...shown].reverse();
  const list = sort.by === 'date' ? (sort.up ? [...shown] : newest) : newest.map((t, i) => ({ t, i })).sort((x, y) => (sort.up ? 1 : -1) * cmp!(x.t, y.t) || x.i - y.i).map((x) => x.t);
  const byDay = sort.by === 'date';
  const filterKey = [q, account, category, month, month === 'dates' ? d1 + d2 : '', way, tag, bare].join('\u0000');
  const upTo = drawn.key === filterKey ? drawn.n : txPage;
  // What the picked act on: those picked that the filters still show.
  const chosen = shown.filter((t) => picked.has(t.id));
  const pick = (ids: Set<string>) => { setPicked(ids); setSure(false); setProblem(''); };
  // A click picks a row or lets it go; Shift+click picks every row from the last one clicked to it, as shown.
  const toggle = (id: string, range: boolean) => {
    const next = new Set(picked), order = list.map((t) => t.id), from = anchor.current ? order.indexOf(anchor.current) : -1, to = order.indexOf(id);
    if (range && from >= 0 && to >= 0) for (const x of order.slice(Math.min(from, to), Math.max(from, to) + 1)) next.add(x);
    else if (next.has(id)) next.delete(id); else next.add(id);
    anchor.current = id;
    pick(next);
  };
  const stopPicking = () => { setPicking(false); pick(new Set()); setCatFor(''); setTagFor(''); anchor.current = ''; };
  const pickAll = () => pick(new Set([...picked, ...shown.map((t) => t.id)]));
  keyed.current = { all: pickAll, stop: stopPicking };
  const change = async (txs: finance.Transaction[]) => {
    if (busy || !saveLedger) return false;
    setBusy(true);
    const ok = await saveLedger({ ...ledger, transactions: txs });
    setBusy(false);
    if (ok) pick(new Set()); else setProblem('It could not be kept: try again.');
    return ok;
  };
  // A change to the picked, kept, then undone with Undo (or ⌘Z) while its note shows: each as it was put back
  // into the ledger as it is then, a deleted one in again.
  const undoable = async (words: string, was: finance.Transaction[], txs: finance.Transaction[]) => {
    if (!(await change(txs))) return;
    showUndo(words, () => {
      const now = latest.current;
      if (!now || !saveLedger) return;
      const back = new Map(was.map((t) => [t.id, t])), there = new Set(now.transactions.map((t) => t.id));
      saveLedger({ ...now, transactions: [...now.transactions.map((t) => back.get(t.id) || t), ...was.filter((t) => !there.has(t.id))] });
    });
  };
  const sortThem = () => undoable(`${plural(sorts.size, 'transaction')} sorted`, all.filter((t) => sorts.has(t.id)), all.map((t) => (sorts.has(t.id) ? { ...t, category: sorts.get(t.id) } : t)));
  const removePicked = () => {
    if (!sure) { setSure(true); return; }
    const ids = new Set(chosen.map((t) => t.id));
    undoable(`Deleted ${plural(chosen.length, 'transaction')}`, chosen, all.filter((t) => !ids.has(t.id)));
  };
  // A category for each picked one that is not a transfer between the household's accounts; its parts, if split, are let go.
  const categorize = () => {
    const was = chosen.filter((t) => !t.to), ids = new Set(was.map((t) => t.id)), c = catFor.trim();
    if (!ids.size) { setProblem('Transfers between your accounts take no category.'); return; }
    undoable(c ? `${plural(was.length, 'transaction')} put in ${c}` : `Took the category off ${plural(was.length, 'transaction')}`, was,
      all.map((t) => (ids.has(t.id) ? { ...t, category: c || undefined, splits: undefined, review: undefined } : t)));
  };
  // A tag on each picked one, beside those it has.
  const tagThem = () => {
    const tag = tagFor.trim().replace(/^#/, '').toLowerCase(), was = chosen.filter((t) => !t.tags?.includes(tag)), ids = new Set(was.map((t) => t.id));
    if (!tag) return;
    if (!ids.size) { setProblem(`They all have #${tag} already.`); return; }
    undoable(`${plural(was.length, 'transaction')} tagged #${tag}`, was, all.map((t) => (ids.has(t.id) ? { ...t, tags: [...(t.tags || []), tag] } : t)));
  };
  // Into another account (a file brought into the wrong one): a transfer keeps the account it went into, so not one into this.
  const moveTo = (acct: string) => {
    const was = chosen.filter((t) => t.account !== acct && t.to !== acct), ids = new Set(was.map((t) => t.id));
    if (!ids.size) { setProblem(chosen.some((t) => t.to === acct) ? 'A transfer can’t come out of the account it goes into.' : 'They are in it already.'); return; }
    undoable(`Moved ${plural(was.length, 'transaction')} to ${L.account[acct]?.name || acct}`, was, all.map((t) => (ids.has(t.id) ? { ...t, account: acct } : t)));
  };
  const into = (v.plan.accounts || []).filter((a) => a.kind !== 'home' && a.kind !== 'car' && a.kind !== 'collectible');
  // One account picked: what it held after each day, worked back (and on) from its balance as typed in on its day,
  // through every transaction in or out of it. Not for a home, a car, or a collectible, whose worth no transaction moves.
  const acct = account ? L.account[account] : undefined;
  const runs = runsFrom(acct);
  const after = (day: string): number => (acct ? balanceAfter(acct, all, day) : 0);
  // By day, newest first, each day's transactions as they were entered, latest on top.
  const days: { date: string; list: finance.Transaction[] }[] = [];
  for (const t of list.slice(0, upTo)) {
    if (days.at(-1)?.date !== t.date) days.push({ date: t.date, list: [] });
    days.at(-1)!.list.push(t);
  }
  /** A transaction's row: its date first when the list isn't by day (sorted by another column). */
  const rowOf = (t: finance.Transaction, dated: boolean) => {
    const a = L.account[t.account];
    const where = acctOf(t);
    const what = catOf(t);
    // Its category's colour; 0 is none (income, no category): then no dot, and no room kept for one.
    const catHue = catsHere(t).length ? categoryHue(catsHere(t)[0], v.categories) : 0;
    const on = picking && picked.has(t.id);
    const opens = picking ? (e: MouseEvent) => toggle(t.id, e.shiftKey) : edit ? () => edit('transaction', t.id) : t.receipt && readReceipt ? () => look(t) : undefined;
    const open = !picking && seen?.id === t.id ? seen : null;
    return <Fragment key={t.id}><Row lead={<span class="fx-txlead">{picking && <span class={'fx-check' + (on ? ' on' : '')} aria-hidden="true"><svg viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-7" /></svg></span>}<TxMark t={t} categories={v.categories} to={L.account[t.to || '']} /></span>} title={txTitle(t, L)}
      sub={<>{dated && <span class="fx-txdate">{dayShort(t.date)}<span class="fx-txsep"> · </span></span>}<span class={'fx-txcat' + (t.to && what === 'Transfer' ? ' fx-txmoved' : '')} title={what}><span class={'fx-cattag' + (moved(t) || !catHue ? ' plain' : ' ' + hue(catHue))}>{!moved(t) && !!catHue && <span class="fx-cattagdot" aria-hidden="true" />}<span class="fx-cut">{what}</span></span></span><span class="fx-txsep"> · </span><span class="fx-txacct" title={where}>{a ? <AcctMark a={a} size="sm" /> : <span class="fmark sm none" aria-hidden="true" />}<span class="fx-txacctname">{where}</span></span><span class="fx-txlinked">{t.payment && L.payment[t.payment] ? <><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 0 0-5.66-5.66l-1 1M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 0 0 5.66 5.66l1-1" /></svg><span class="fx-cut">{L.payment[t.payment].name}</span></> : <span class="fx-hidden">Not linked</span>}</span><span class="fx-txextra">{t.payment && L.payment[t.payment] && L.payment[t.payment].name !== t.payee && <span class="fx-txpays"><span class="fx-txsep"> · </span>pays {L.payment[t.payment].name}</span>}{t.receipt && <span class="fx-txreceipt"><span class="fx-txsep"> · </span>Receipt</span>}{shownNote(t.note, t.payee) && <span class="fx-txnote"><span class="fx-txsep"> · </span>{shownNote(t.note, t.payee)}</span>}{!!t.tags?.length && <span class="fx-txtags">{t.tags.map((x) => <span key={x} class="fx-tag">{x}</span>)}</span>}</span></>}
      when={<Amount value={t.amount} sign={t.amount > 0} tone={t.amount > 0 && !t.to ? 'in' : ''} form="full" currency={a?.currency} />} whenPlain
      onOpen={opens} pressed={picking ? on : undefined} openLabel={picking ? undefined : edit ? 'edit' : opens ? (open ? 'hide the receipt' : 'see the receipt') : undefined} />
      {open && <li class="fx-receiptshown">{open.url ? <ReceiptView url={open.url} /> : open.problem ? <span class="formerr bad" role="alert">{open.problem}</span> : <span class="muted" role="status">Reading the receipt…</span>}</li>}
    </Fragment>;
  };
  return (
    <div class="fin">
      {/* Opened from another page (a report's row, a Dashboard card): the way back to it. None on a phone, where the
          pages' menu sits right above (the owner, Jan 1: "left over breadcrumbs"). */}
      {back && !narrow && <Crumbs trail={[{ label: back.label, go: back.go }]} here="Transactions" />}
      <div class="fx-board">
        <RecurringWidget v={v} L={L} ledger={ledger} saveLedger={saveLedger} keep={keep} edit={edit && (() => edit('transaction'))} />
        {saveLedger && <ReviewWidget v={v} L={L} ledger={ledger} save={saveLedger} keep={keep} open={edit && ((id) => edit('transaction', id))} />}
        {saveLedger && <ToCheckBar v={v} L={L} ledger={ledger} save={saveLedger} />}
        <Widget title={filtered ? `${plural(shown.length, 'transaction')} of ${all.length}` : all.length ? plural(all.length, 'transaction') : 'Transactions'} span="all" kind={'fx-transactions' + (picking ? ' fx-txpicking' : '') + (shown.some((t) => t.payment && L.payment[t.payment]) ? '' : ' fx-txnolinks')}
          actions={edit && <>
            {sync && <SyncButton sync={sync} />}
            {saveLedger && !!all.length && (!phone || picking) && <button type="button" class="small" aria-pressed={picking} onClick={() => (picking ? stopPicking() : setPicking(true))}>{picking ? 'Done' : 'Select'}</button>}
            {bank && <button type="button" id="fromBank" class={bankAgain ? 'small warn' : 'small'} title={bankAgain ? 'A bank wants you to sign in again' : undefined} onClick={() => edit('bank')}>{bankAgain ? 'Reconnect your bank' : 'From the bank'}</button>}
            {!phone && <button type="button" class="small" onClick={() => edit('import')}>Import a file</button>}
            <MenuButton cls="small" label="Manage" menuLabel="Manage" items={[
              // A phone's list starts sooner: what is pressed now and then is in here.
              ...(phone ? [...(saveLedger && all.length && !picking ? [{ label: 'Select', onClick: () => setPicking(true) }] : []), { label: 'Import a file', onClick: () => edit('import') }] : []),
              { label: 'Categories', onClick: () => edit('categories') },
              { label: allRules(v.plan).length ? `Rules (${allRules(v.plan).length})` : 'Rules', onClick: () => edit('rules') },
              ...(logos && all.length ? [{ label: 'Logos', onClick: () => edit('logos') }] : []),
              ...(tap ? [{ label: 'Apple Pay', onClick: () => edit('applepay') }] : [])]} />
          </>}>
          {!!all.length && <div class="fx-txfilters" role="search" aria-label="Find transactions">
            <div class="fx-txfind">
              <input type="search" class="fx-txsearch" value={q} onInput={(e) => setQ((e.target as HTMLInputElement).value)} placeholder={phone ? 'Search or ask' : 'Search, or ask: groceries since June'} title="By amount too: &gt;100 or &lt;20" aria-label="Search transactions" />
              <button type="button" class="small fx-txfilterbtn" aria-expanded={filters} aria-controls="fxTxFilters" onClick={() => setFilters(!filters)}>Filters</button>
              {!!bareCount && <button type="button" class="small fx-txbare" aria-pressed={bare} onClick={() => { setBare(!bare); setCategory(''); }}>Uncategorized <span class="fx-sub">{bareCount.toLocaleString('en-US')}</span></button>}
              {!!sorts.size && <button type="button" class="small fx-txsortall" disabled={busy} title="Give each its category" onClick={sortThem}>Sort {sorts.size.toLocaleString('en-US')}</button>}
            </div>
            <div id="fxTxFilters" class={'fx-txselects' + (filters ? ' open' : '')}>
            <select aria-label="Account" value={account} onChange={(e) => setAccount((e.target as HTMLSelectElement).value)}>
              <option value="">Every account</option>
              {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
            </select>
            <select aria-label="Category" value={category} onChange={(e) => setCategory((e.target as HTMLSelectElement).value)}>
              <option value="">Every category</option>
              {cats.map((c) => <option key={c} value={c}>{c}</option>)}
            </select>
            {!!tags.length && <select aria-label="Tag" value={tag} onChange={(e) => setTag((e.target as HTMLSelectElement).value)}>
              <option value="">Every tag</option>
              {tags.map((x) => <option key={x} value={x}>{x}</option>)}
            </select>}
            <select aria-label="Month" value={month} onChange={(e) => setMonthPick((e.target as HTMLSelectElement).value)}>
              <option value="">Every month</option>
              {Object.entries(spans).filter(([k]) => k.startsWith('pay')).map(([k, x]) => <option key={k} value={k}>{x.label}</option>)}
              <option value="dates">Dates…</option>
              {years.map((y) => <optgroup key={y} label={y}>
                <option value={'year:' + y}>All of {y}</option>
                {months.filter((m) => m.startsWith(y)).map((m) => <option key={m} value={m}>{monthName(m + '-01')} {y}</option>)}
              </optgroup>)}
            </select>
            {month === 'dates' && <span class="fx-reportdates">
              <input type="date" aria-label="From" value={typedDays.from} onChange={(e) => setTypedDays({ ...typedDays, from: (e.target as HTMLInputElement).value })} />
              <span aria-hidden="true">to</span>
              <input type="date" aria-label="To" value={typedDays.to} onChange={(e) => setTypedDays({ ...typedDays, to: (e.target as HTMLInputElement).value })} />
            </span>}
            <select aria-label="In or out" value={way} onChange={(e) => setWay((e.target as HTMLSelectElement).value)}>
              <option value="">In and out</option>
              <option value="out">Money out</option>
              <option value="in">Money in</option>
              <option value="move">Between my accounts</option>
            </select>
            </div>
            {!!inUse.length && <div class="fx-txchips" role="group" aria-label="Filters in use">
              {inUse.map((f) => <button type="button" key={f.what} class="fx-txchip" aria-label={`Stop filtering by ${f.label}`} title={f.what} onClick={f.off}>
                <span>{f.label}</span><span aria-hidden="true">×</span></button>)}
              <button type="button" class="linkbtn fx-txclear" onClick={() => { setQ(''); setAccount(''); setCategory(''); setMonthPick(''); setWay(''); setTag(''); setBare(false); }}>Clear</button>
            </div>}
          </div>}
          {said && <AnswerLine a={said} txs={shown} amount={partOf} today={v.today} name={(t) => txTitle(t, L)} open={edit && ((id) => edit('transaction', id))} />}
          {picking && <div class="fx-txpick" role="group" aria-label="The selected transactions">
            <span class="fx-txpicked" role="status">{chosen.length ? `${plural(chosen.length, 'transaction')} selected` : 'None selected: click a row to select it'}</span>
            {chosen.length < shown.length
              ? <button type="button" class="small" disabled={busy} onClick={pickAll}>Select all {shown.length}</button>
              : <button type="button" class="small" disabled={busy} onClick={() => pick(new Set())}>Select none</button>}
            {!!chosen.length && <>
              <span class="fx-txpickcat">
                <Suggest value={catFor} set={setCatFor} known={[...new Set([...(v.categories || []).map((c) => c.name), ...cats])]} placeholder="Category" aria-label="Category for the selected" />
                <button type="button" class="small" disabled={busy} onClick={categorize}>{catFor.trim() ? 'Set category' : 'Clear category'}</button>
              </span>
              <span class="fx-txpickcat">
                <Suggest value={tagFor} set={setTagFor} known={tags} placeholder="Tag" aria-label="Tag for the selected" />
                <button type="button" class="small" disabled={busy || !tagFor.trim()} onClick={tagThem}>Add tag</button>
              </span>
              {into.length > 1 && <select class="fx-txpickmove" aria-label="Move the selected to an account" value="" disabled={busy} onChange={(e) => { const a = (e.target as HTMLSelectElement).value; if (a) moveTo(a); }}>
                <option value="">Move to…</option>
                {into.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
              </select>}
              <button type="button" class="small danger" disabled={busy} onClick={removePicked}>{sure ? `Click again to delete ${plural(chosen.length, 'transaction')}` : `Delete ${chosen.length}`}</button>
            </>}
            {problem && <span class="formerr bad" role="alert">{problem}</span>}
          </div>}
          {runs && !!shown.length && <p class="fx-sub fx-txrunning">{sentence(() => <>After each day, what {acct!.name} {owed(acct!.kind) ? 'owed' : 'held'}: worked from the {moneyIn(acct!.balance, acct!.currency)} typed in on {dayShort(acct!.updated!)} through these transactions.</>)}</p>}
          {!!shown.length && <p class="fx-sub fx-txsummary"><span class="sr"><strong>{shown.length.toLocaleString('en-US')}</strong> {shown.length === 1 ? 'transaction' : 'transactions'}</span>
            <span>In <Amount value={shown.filter((t) => !moved(t) && partOf(t) > 0).reduce((s, t) => s + partOf(t), 0)} form="full" tone="in" /></span>
            <span>Out <Amount value={shown.filter((t) => !moved(t) && partOf(t) < 0).reduce((s, t) => s + partOf(t), 0)} form="full" /></span>
            {filtered && <span class="fx-txtotal">Together <Amount value={shown.filter((t) => !moved(t) || account).reduce((s, t) => s + (account && t.to === account ? -partOf(t) : partOf(t)), 0)} form="full" sign /></span>}
            {/* Shown only where the column names that sort are not (a narrower page): the same sort, as a pop-up. */}
            <select class={'fx-txsortpick' + (sort.by === 'date' && !sort.up ? ' plain' : '')} aria-label="Sort" value={sortValue(sort)} onChange={(e) => setSort(sortOf((e.target as HTMLSelectElement).value))}>
              {sortChoices.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
            </select></p>}
          {!picking && !!(q.trim() || category || tag) && <TxMonths txs={anyMonth} amt={partOf} moved={moved} today={v.today} bare={!!said} picked={months.includes(month) ? month : ''} pick={setMonthPick} />}
          {!!shown.length && <div class="fx-txhead" role="group" aria-label="Sort the transactions by">
            {columns.map(([by, label, up]) => {
              const on = sort.by === by;
              const next = on ? { by, up: !sort.up } : { by, up };
              const way = (x: TxSort) => (x.by === 'date' ? (x.up ? 'oldest first' : 'newest first') : x.by === 'amount' ? (x.up ? 'most out first' : 'most in first') : x.up ? 'A to Z' : 'Z to A');
              return <button key={by} type="button" class={'fx-txcol fx-txcol-' + by} aria-pressed={on} title={`Sort by ${label.toLowerCase()}, ${way(next)}`} onClick={() => setSort(next)}>{label}{on && <span aria-hidden="true">{sort.up ? ' ↑' : ' ↓'}</span>}{on && <span class="fx-hidden">, {way(sort)}</span>}</button>;
            })}
            {shown.some((t) => t.payment && L.payment[t.payment]) && <span class="fx-txcol fx-txcol-link" aria-hidden="true">Linked to</span>}
          </div>}
          {!byDay && !!shown.length && <Rows kind="fx-rows fx-txflat">{list.slice(0, upTo).map((t) => rowOf(t, true))}</Rows>}
          {byDay && !sort.up && !picking && !(q || category || month || way || tag || bare) && <PendingDay v={v} L={L} account={account} />}
          {byDay && days.map((d, i) => (<Fragment key={d.date}>
            {/* Track from: the rows before it are kept and listed, never counted. */}
            {!!v.plan.trackFrom && !sort.up && d.date < v.plan.trackFrom && (i === 0 || days[i - 1].date >= v.plan.trackFrom) &&
              <p class="fx-sub fx-trackline">Before {dayLong(v.plan.trackFrom)}, where you track from: kept here, not counted in charts or totals.</p>}
            <section key={d.date} class="fx-txday" aria-label={dayLong(d.date)}>
              <h3><span>{dayLong(d.date)}{d.date === v.today ? ', today' : ''}</span>
                {runs ? <span class="fx-txbal">{moneyIn(after(d.date), acct!.currency)}<span class="fx-hidden"> {owed(acct!.kind) ? 'owed' : 'in ' + acct!.name} after the day</span></span>
                  : d.list.some((t) => !moved(t)) && <span class="fx-txdaysum"><Amount value={d.list.filter((t) => !moved(t)).reduce((n, t) => n + amt(t), 0)} sign form="full" /><span class="fx-hidden"> in all that day</span></span>}</h3>
              <Rows kind="fx-rows">
                {d.list.map((t) => rowOf(t, false))}
              </Rows>
            </section>
          </Fragment>))}
          {!all.length && <Blank icon="transactions">No transactions yet</Blank>}
          {list.length > upTo && <p class="fx-txmore"><button type="button" class="small" onClick={() => setDrawn({ key: filterKey, n: upTo + txPage })}>Show {Math.min(txPage, list.length - upTo)} more</button>
            <span class="fx-sub">{upTo} of {list.length} shown, {sort.by === 'date' ? (sort.up ? 'oldest first' : 'newest first') : `by ${sort.by}`}</span></p>}
          {!!all.length && !shown.length && <Empty>{said ? 'Nothing for that' : 'None match: try fewer words, or Show all.'}</Empty>}
        </Widget>
      </div>
    </div>
  );
}

/** What a search, a category or a tag came to in each of the last twelve months, as bars: a click picks that month, or
 *  lets it go. From its first month on; none until two of them have any. */
function TxMonths({ txs, amt, moved, today, bare, picked, pick }: { bare?: boolean; txs: finance.Transaction[]; amt: (t: finance.Transaction) => number; moved: (t: finance.Transaction) => boolean; today: string; picked: string; pick: (month: string) => void }) {
  const now = today.slice(0, 7), y = +now.slice(0, 4), m = +now.slice(5);
  const sums = new Map<string, number>();
  for (const t of txs) if (!moved(t) && t.date <= today) sums.set(t.date.slice(0, 7), (sums.get(t.date.slice(0, 7)) || 0) + amt(t));
  const last = Array.from({ length: 12 }, (_, i) => { const d = new Date(y, m - 12 + i, 1); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`; });
  const first = last.findIndex((k) => sums.has(k));
  if (first < 0) return null;
  const list = last.slice(first).map((key) => ({ key, sum: sums.get(key) || 0 }));
  if (list.filter((x) => x.sum).length < 2) return null;
  // Money out unless more came in; a month the other way round (a refund) has no bar, only its words.
  const way = list.reduce((n, x) => n + x.sum, 0) > 0 ? 1 : -1;
  const top = Math.max(...list.map((x) => x.sum * way));
  const full = list.filter((x) => x.key !== now);
  const usual = full.length > 1 ? (full.reduce((n, x) => n + x.sum, 0) * way) / full.length : 0;
  return (
    <div class="fx-txmonths" role="group" aria-label="By month">
      {list.map((x) => {
        const name = `${monthName(x.key + '-01')} ${x.key.slice(0, 4)}`, h = top > 0 ? Math.max(0, (x.sum * way) / top) * 100 : 0;
        const says = `${name}: ${x.sum * way < 0 ? `${money(-x.sum * way)} ${way < 0 ? 'back' : 'out'}` : money(x.sum * way)}`;
        return <button type="button" key={x.key} aria-pressed={picked === x.key} aria-label={says} title={says} onClick={() => pick(picked === x.key ? '' : x.key)}>
          <span class="fx-txmonthbar" aria-hidden="true"><i style={{ height: `${h}%` }} /></span><span aria-hidden="true">{monthName(x.key + '-01').slice(0, 3)}</span></button>;
      })}
      {!bare && usual > 0.005 && <span class="fx-txusual"><strong><Amount value={usual} form="whole" /></strong><span class="fx-sub">a month</span></span>}
    </div>
  );
}
