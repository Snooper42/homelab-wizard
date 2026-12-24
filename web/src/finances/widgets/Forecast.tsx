import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { AcctMark } from '../Mark';
import { type Try, clearTries, dropTry, useTries, withTries } from '../forecast';
import { compact, dayShort, type Lookup, money, owed, parseDay, plural, tick, whole } from '../money';
import { Amount, Stat } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { IconButton, Widget } from '../ui/Widget';
import { monthName } from './YearAhead';

/** One stretch ahead, a paycheck's or a month's: what checking starts with, gets and pays, and what every account is at its end. */
interface Stretch {
  key: string;
  head: string;
  sub: string;
  /** Its days, or its month, in full: on hover, and to a screen reader. */
  title: string;
  /** Its last day, for a paycheck's. */
  last?: string;
  starts: number;
  in: number;
  out: number;
  saved: number;
  end: number;
  low: number;
  lowDate: string;
  accounts: Record<string, number>;
}

const names = (ids: string[], L: Lookup) => ids.map((id) => L.person[id]?.name || id).join(' & ');

/** Each paycheck ahead, now first. */
export function byPaycheck(v: finance.View, L: Lookup): Stretch[] {
  return v.periods.map((p) => {
    // Checking's lowest between this paycheck and the next: after one of its payments, or at the end.
    let low = p.left, lowDate = p.last;
    for (const r of p.rows) if (!r.outside && r.after < low) { low = r.after; lowDate = r.date; }
    return { key: p.start, head: p.now ? 'Now' : dayShort(p.pay!.date), sub: p.now ? `to ${dayShort(p.last)}` : names(p.pay!.people, L), title: `${dayShort(p.start)} – ${dayShort(p.last)}`, last: p.last,
      starts: p.carried, in: p.in, out: p.out, saved: p.saved, end: p.left, low, lowDate, accounts: p.accounts || {} };
  });
}

/** Each month ahead for a year, this one from today. */
export function byMonth(v: finance.View): Stretch[] {
  return (v.months || []).map((m, i, all) => ({ key: m.month, head: parseDay(m.month + '-01').toLocaleDateString(undefined, { month: 'short' }), sub: i === 0 && m.month === v.today.slice(0, 7) ? 'From today' : m.month.slice(0, 4),
    title: monthName(m.month, v.today) + (m.paychecks ? ` · ${plural(m.paychecks, 'paycheck')}` : ''), starts: i ? all[i - 1].end : v.start?.[v.checking] ?? 0,
    in: m.in, out: m.out, saved: m.saved, end: m.end, low: m.low, lowDate: m.lowDate, accounts: m.accounts || {} }));
}

const first = ['savings', 'card'], rest = ['investment', 'retirement', 'loan'];

/**
 * What every account comes to after each paycheck, or each month: a column each, as a budget spreadsheet has it, with one account drawn over
 * them. Changes being tried (forecast.ts) are in it, each figure with how far it is from the plan, until they are kept or dropped.
 */
export function ForecastWidget({ v, L, sel, pick, open, tryChange, tryPlan, keep }: { v: finance.View; L: Lookup; /** The paycheck shown under it, and picking another. */ sel: number; pick: (i: number) => void; /** A paycheck's heading opens it, where it isn't under this. */ open?: (i: number) => void;
  /** Opens Try a change; reads a plan forward without keeping it; keeps one. None where Finances is only looked at. */
  tryChange?: () => void; tryPlan?: (plan: finance.Plan) => Promise<finance.View>; keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const [by, setBy] = useState<'paycheck' | 'month'>('paycheck');
  const [account, setAccount] = useState('');
  const [more, setMore] = useState(false);
  const [at, setAt] = useState(0);
  const [fits, setFits] = useState(6);
  const [narrow, setNarrow] = useState(false);
  const tries = useTries();
  const [tried, setTried] = useState<{ v: finance.View; of: Try[] } | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  // The plan read forward again with what is tried, for each change tried and each plan kept; an older answer is dropped.
  useEffect(() => {
    if (!tries.length || !tryPlan) { setTried(null); setProblem(''); return undefined; }
    let live = true;
    tryPlan(withTries(v.plan, tries)).then((t) => { if (live) { setTried({ v: t, of: tries }); setProblem(''); } }, (e) => { if (live) { setTried(null); setProblem(String((e as Error)?.message || e)); } });
    return () => { live = false; };
  }, [tries, v]);
  // As many columns as fit beside the names.
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const fit = () => { const w = el.clientWidth, slim = w < 520; setNarrow(slim); setFits(Math.max(2, Math.floor((w - (slim ? 98 : 176)) / (slim ? 66 : 88)))); };
    const watch = new ResizeObserver(fit);
    watch.observe(el);
    fit();
    return () => watch.disconnect();
  }, []);

  const read = by === 'month' ? byMonth : (x: finance.View) => byPaycheck(x, L);
  const planned = read(v), now = tried && tries.length ? read(tried.v) : planned;
  const n = planned.length;
  // The picked paycheck stays in sight, whether picked here or stepped to under it.
  useEffect(() => { if (by === 'paycheck') setAt((a) => (sel < a ? sel : sel >= a + fits ? sel - fits + 1 : a)); }, [sel, fits, by]);
  if (n < 2 || !v.checking) return null;
  const start = Math.max(0, Math.min(at, n - fits)), cols = planned.slice(start, start + fits).map((p, i) => ({ p, w: now[start + i] || p, i: start + i }));

  const accounts = v.plan.accounts || [];
  const mine = accounts.filter((a) => first.includes(a.kind)).sort((a, b) => first.indexOf(a.kind) - first.indexOf(b.kind));
  const others = accounts.filter((a) => rest.includes(a.kind)).sort((a, b) => rest.indexOf(a.kind) - rest.indexOf(b.kind));
  const drawn = accounts.find((a) => a.id === account) || L.account[v.checking];
  const isChecking = !drawn || drawn.id === v.checking;
  // What is owed is a minus here, so up is always better.
  const of = (a: finance.Account | undefined, s: Stretch) => (!a || a.id === v.checking ? s.end : (s.accounts[a.id] ?? v.start?.[a.id] ?? a.balance ?? 0) * (owed(a.kind) ? -1 : 1));
  const cushion = v.plan.cushion || 0;
  const low = now.reduce((l, s) => (s.low < l.low ? s : l), now[0]);
  const tone = (x: number) => (x < 0 ? 'out' : x < cushion ? 'warn' : '') as 'out' | 'warn' | '';
  // The paycheck picked is shaded, so its day is always named under it, and the days too close to it give way.
  const every = Math.ceil(n / (narrow ? 4 : 7)), marked = by === 'paycheck' && sel < n ? sel : -1;
  const span = (s: Stretch) => (by === 'month' ? s.title : `${s.head === 'Now' ? 'Now' : `The ${s.head} paycheck`}, ${s.title}`);

  // A figure, and under it how far the changes tried move it from the plan.
  const cell = (key: string, value: number, was: number, cls = '', t: 'in' | 'out' | 'warn' | '' = '', title = '') => {
    const d = value - was;
    return <td key={key} class={cls} title={[title, money(value)].filter(Boolean).join(': ')}><Amount value={value} form="whole" tone={t} />{Math.abs(d) >= 0.5 && <span class="fx-forediff"><Amount value={d} form="whole" sign tone={d < 0 ? 'out' : 'in'} /></span>}</td>;
  };
  const on = (i: number) => (by === 'paycheck' && i === sel ? ' on' : '');
  const accountRow = (a: finance.Account) => (
    <tr key={a.id} class={a.id === drawn?.id ? 'fx-foredrawn' : ''}>
      <th scope="row"><button type="button" aria-pressed={a.id === drawn?.id} title={`Draw ${a.name}`} onClick={() => setAccount(a.id)}>{!narrow && <AcctMark a={a} size="sm" />}<span>{a.name}</span></button></th>
      {cols.map(({ p, w, i }) => cell(p.key, of(a, w), of(a, p), (a.id === v.checking ? 'fx-foremain' : '') + on(i), a.id === v.checking ? tone(w.end) : ''))}
    </tr>
  );
  const keepAll = async () => {
    if (!keep || busy) return;
    setBusy(true);
    const ok = await keep(withTries(v.plan, tries));
    setBusy(false);
    if (ok) clearTries();
  };

  return (
    <Widget title="Forecast" kind="fx-forecast" span="all" actions={tryChange && <button type="button" class="small" onClick={tryChange}>Try a change</button>}>
      <div class="fx-foretop">
        {(v.months || []).length > 1 && <Segmented label="Balances by" value={by} pick={(k) => { setBy(k as 'paycheck' | 'month'); setAt(0); }} options={[['paycheck', 'By paycheck'], ['month', 'By month']]} />}
        <Stat value={<Amount value={low.low} form="full" tone={tone(low.low)} />} caption={<>Checking's lowest, {dayShort(low.lowDate)}</>} />
      </div>
      {!!tries.length && <div class="fx-tries" aria-live="polite">
        <span class="fx-caption">Trying</span>
        {tries.map((t, i) => <span key={i} class="fx-trychip"><span>{t.name} <Amount value={t.amount} form="whole" sign={t.amount > 0} /> <span class="fx-sub">{t.when}</span></span><button type="button" aria-label={`Drop ${t.name}`} title="Drop it" onClick={() => dropTry(t)}>✕</button></span>)}
        <span class="fx-tryend"><button type="button" class="small" disabled={busy} onClick={clearTries}>Clear</button>{keep && <button type="button" class="small" disabled={busy || !tried} onClick={keepAll}>{tries.length > 1 ? 'Keep them' : 'Keep it'}</button>}</span>
      </div>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <AreaChart values={now.map((s) => of(drawn, s))} beside={tried && tries.length ? planned.map((s) => of(drawn, s)) : undefined} threshold={isChecking && cushion ? cushion : undefined} zero={isChecking} height={narrow ? 120 : 150}
        band={by === 'paycheck' && sel < n ? { from: Math.max(0, sel - 0.4), to: Math.min(n - 1, sel + 0.4) } : undefined} onPick={by === 'paycheck' ? pick : undefined} format={tick}
        xLabels={now.map((s, i) => ({ i, label: s.head, on: i === marked })).filter(({ i, on }) => on || (i % every === 0 && i < n - (narrow ? 1 : 0) && !(marked >= 0 && Math.abs(i - marked) < every)))}
        tip={(i) => <><div class="fx-tiphead"><span>{by === 'month' ? monthName(now[i].key, v.today) : i ? `${now[i].head} paycheck` : 'Now'}</span><Amount value={of(drawn, now[i])} form="full" /></div>
          <div class="fx-caption">{drawn?.name || 'Checking'}, {by === 'month' ? "at the month's end" : `by ${dayShort(now[i].last!)}`}</div></>}
        label={`${drawn?.name || 'Checking'} after each ${by}: from ${money(of(drawn, now[0]))} to ${money(of(drawn, now[n - 1]))}`} />
      <div class="fx-forenav">
        <span class="fx-sub">{tried && tries.length ? 'Dashed: as planned' : `After each ${by}`}</span>
        {n > fits && <span class="fx-foresteps"><IconButton icon="prev" label={`Earlier ${by}s`} disabled={start === 0} onClick={() => setAt(Math.max(0, start - fits))} />
          <span>{cols[0].p.head} – {cols.at(-1)!.p.head}</span>
          <IconButton icon="next" label={`Later ${by}s`} disabled={start + fits >= n} onClick={() => setAt(Math.min(n - fits, start + fits))} /></span>}
      </div>
      <div ref={box} class={'fx-forebox' + (narrow ? ' narrow' : '')}>
        <table class="fx-foretable" aria-label={`Every account after each ${by}`}>
          <thead><tr><td />{cols.map(({ p, i }) => <th key={p.key} scope="col" class={on(i).trim()} title={span(p)}>
            {by === 'paycheck' ? <button type="button" aria-pressed={i === sel} aria-label={span(p)} onClick={() => (open || pick)(i)}><span>{p.head}</span><span class="fx-sub">{p.sub}</span></button> : <><span>{p.head}</span><span class="fx-sub">{p.sub}</span></>}</th>)}</tr></thead>
          <tbody class="fx-foresum">
            <tr><th scope="row">Starts with</th>{cols.map(({ p, w, i }) => cell(p.key, w.starts, p.starts, on(i)))}</tr>
            <tr><th scope="row">Comes in</th>{cols.map(({ p, w, i }) => cell(p.key, w.in, p.in, on(i), w.in ? 'in' : ''))}</tr>
            <tr><th scope="row">Goes out</th>{cols.map(({ p, w, i }) => cell(p.key, -w.out, -p.out, on(i), '', w.saved >= 0.5 ? `${money(w.saved)} of it saved` : ''))}</tr>
            {L.account[v.checking] && accountRow(L.account[v.checking])}
            <tr class="fx-forelow"><th scope="row">Lowest</th>{cols.map(({ p, w, i }) => cell(p.key, w.low, p.low, on(i), tone(w.low), `On ${dayShort(w.lowDate)}`))}</tr>
          </tbody>
          {!!(mine.length || more) && <tbody>{mine.map(accountRow)}{more && others.map(accountRow)}</tbody>}
        </table>
      </div>
      {!!others.length && <p class="actions fx-more"><button type="button" class="small" aria-expanded={more} onClick={() => setMore(!more)}>{more ? 'Fewer accounts' : 'Investments and loans'}</button></p>}
    </Widget>
  );
}

/** Where a paycheck goes, for its bar: bills, cards, spending, savings, and what is left of it. */
export function goesTo(v: finance.View, L: Lookup, p: finance.Period): { label: string; value: number; color: number | 'save' | 'in' }[] {
  const sum = { bills: 0, cards: 0, spending: 0 };
  let saved = 0;
  for (const r of p.rows) {
    if (r.outside || r.into) continue;
    const k = L.payment[r.payment]?.kind || '';
    if (r.saved) saved += r.amount;
    else if (k === 'cards' || L.payment[r.payment]?.card) sum.cards += r.amount;
    else if (k === 'spending' || k === 'subscriptions') sum.spending += r.amount;
    else sum.bills += r.amount;
  }
  return [{ label: 'Bills', value: sum.bills, color: 1 as const }, { label: 'Cards', value: sum.cards, color: 3 as const }, { label: 'Spending', value: sum.spending, color: 4 as const }, { label: 'Saved', value: saved, color: 'save' as const }, { label: 'Left', value: p.in - p.out, color: 'in' as const }].filter((x) => x.value >= 0.005);
}
