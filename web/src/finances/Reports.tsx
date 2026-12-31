import { covered, sentence } from './ui/veil';
import type { ComponentChildren } from 'preact';
import { Blank } from './ui/Blank';
import { useEffect, useRef, useState } from 'preact/hooks';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Amount, Delta, Stat } from './ui/Amount';
import { StackedBars } from './ui/charts';
import { Dot } from './ui/Legend';
import { ArrangedBoard, Place } from './Arrange';
import { useParts } from './ui/Parts';
import { Widget } from './ui/Widget';
import { Mark, payeeBrand } from './Mark';
import { HighlightRows } from './widgets/MonthReview';
import { iconOf } from './Transactions';
import type { showTransactions } from './Transactions';
import { asSpent, counted, inHome, tracked } from './model';
import { amountsHidden, currencyCode, dayShort, money, monthName, parseDay, plural, tick, times, dotted } from './money';
import { byCategory, byMonth, byTag, changes, highlights, stretchBefore, worthOver, categoryTrend, csvName, ranges, tagsOf, isTaxed, taxYear, taxYears, toCsv, topPayees, totals, twelveMonths, yearOnYear } from './reportData';
import { categoryHue } from './hues';

/** Opens Reports, the next time it is shown, on a stretch of ranges'. */
export const showReport = (key: string) => { opening = key; };
let opening = '';

export function Reports({ unread, v, ledger, keep, exportFile, open, flow, lookBack, phone }: { /** Finances says over it that it can't be read. */ unread?: boolean; v: finance.View; ledger: finance.Ledger | null;
  /** Saves the plan, for a report kept by name; none where nothing can be changed. */
  keep?: (plan: finance.Plan) => Promise<boolean>;
  exportFile?: (name: string, text: string) => Promise<string>;
  /** Money flow, under the stretch's figures (the one place it is on the computer). */
  flow?: ComponentChildren;
  /** A phone: a part at a time. */
  phone?: boolean;
  /** One account's balance over time, last. */
  lookBack?: ComponentChildren;
  /** Opens Transactions filtered to a row's category or payee (and its month or year). */
  open?: (f: Parameters<typeof showTransactions>[0]) => void; }) {
  const parts = useParts(phone, 'Reports', [['sum', 'Summary'], ['where', 'Where it went'], ['flow', 'Flow']]);
  const [key, setKey] = useState(() => { const k = opening || 'month'; opening = ''; return k; });
  const [saved, setSaved] = useState('');
  const [tag, setTag] = useState('');
  // One account's, or every one's; the days typed under Dates.
  const [acct, setAcct] = useState('');
  const [days, setDays] = useState({ from: '', to: '' });
  const [trendOf, setTrendOf] = useState('');
  // Every payee, not the five largest (Show all); back to five with Show fewer.
  const [allPayees, setAllPayees] = useState(false);
  if (!ledger) return unread ? null : <div class="fin"><Empty>Reading…</Empty></div>;
  // From Track from on (the rest stay in Transactions), so no month shows spending with nothing in.
  const kept = counted(v, ledger.transactions);
  const tags = tagsOf(kept);
  const picked = tags.includes(tag) ? tag : '';
  const used = new Set(kept.map((t) => t.account));
  const accounts = (v.plan.accounts || []).filter((a) => used.has(a.id));
  const only = accounts.find((a) => a.id === acct);
  const typed = kept.filter((t) => (!picked || t.tags?.includes(picked)) && (!only || t.account === only.id));
  // Read in the plan's currency, so an account kept in another adds up; the export keeps each as typed.
  const txs = asSpent(v, typed);
  const all = ranges(v.today, txs[0]?.date || v.today);
  // Typed the wrong way round, the two days still name the stretch between them.
  const [a, b] = [days.from || v.today.slice(0, 8) + '01', days.to || v.today].sort();
  const dates = key === 'dates';
  const r = dates ? { key, label: `${dayShort(a)} to ${dayShort(b)}`, from: a, to: b } : all.find((x) => x.key === key) || all[0];
  // The page's name is above it: its first card says the days it covers.
  const reach = r.key === 'all' ? 'Since the start' : `${dayShort(r.from)} to ${r.to >= v.today ? 'today' : dayShort(r.to)}`;
  const against = stretchBefore(r, v.today, kept[0]?.date && kept.reduce((m, t) => (t.date < m ? t.date : m), v.today) || v.today);
  const changed = against ? changes(txs, v.categories || [], against.now, against.then) : [];
  const worth = !picked && !only && r.key !== 'all' ? worthOver(v.worth || [], r) : null;
  const sum = totals(txs, r);
  const stood = highlights(txs, r);
  const groups = byCategory(txs, v.categories || [], r);
  const months = byMonth(txs, r).filter((m) => tracked(v, m.month));
  const everyPayee = topPayees(txs, r, Infinity);
  const payees = allPayees ? everyPayee : everyPayee.slice(0, 5);
  const tagged = picked ? [] : byTag(txs, v.categories || [], r);
  const account = (id: string) => v.plan.accounts?.find((a) => a.id === id)?.name || id;
  const save = async () => {
    setSaved('Saving…');
    try {
      const currency = v.plan.rates && Object.keys(v.plan.rates).length ? (id: string) => v.plan.accounts?.find((a) => a.id === id)?.currency || currencyCode() : undefined;
      setSaved(await exportFile!(csvName(r, picked), toCsv(typed, r, account, currency)));
    } catch (e) { setSaved(`Not saved: ${(e as Error)?.message || e}`); }
  };
  const yearGroups = byCategory(txs, v.categories || [], twelveMonths(v.today));
  const most = groups[0]?.amount || 1;
  const spent = groups.reduce((s, g) => s + g.amount, 0);
  // A row opens what is behind it on Transactions: in the same month or year, else every month.
  const inMonth = key === 'month' || key === 'last' ? r.from.slice(0, 7) : key === 'year' || key === 'before' ? 'year:' + r.from.slice(0, 4) : undefined;
  const opens = (f: { category?: string; q?: string; month?: string }) => (open ? () => open({ ...f, month: f.month || inMonth }) : undefined);
  const stretches: [string, string][] = [...all.map((x): [string, string] => [x.key, x.label]), ['dates', 'Dates']];
  const stretch = (k: string) => { if (k === 'dates' && !days.from) setDays({ from: r.from, to: r.to > v.today ? v.today : r.to }); setKey(k); };
  // Nothing kept at all: no row of zeros over it.
  if (!ledger.transactions.length) return <div class="fin"><div class="fx-board"><Widget title="Reports" span="all"><Blank icon="reports">Reports start with your first transaction</Blank></Widget></div></div>;
  return (
    <div class="fin">
      {parts.bar}
      <ArrangedBoard page="finances.reports" phone={phone}>
        {!parts.shows('flow') || !phone ? <Widget title={picked ? `${reach}, tagged ${picked}` : reach} span="all" kind="fx-reportsum" actions={exportFile && !!txs.length && <button type="button" class="small" onClick={save}>Export CSV</button>}>
          <SavedReports v={v} keep={keep} now={{ stretch: r.key, from: dates ? a : undefined, to: dates ? b : undefined, account: only?.id, tag: picked || undefined }}
            suggest={[only?.name, picked, dates ? r.label : r.key === 'all' ? '' : r.label.toLowerCase()].filter(Boolean).join(', ')}
            show={(x) => { setKey(x.stretch); setDays({ from: x.from || '', to: x.to || '' }); setAcct(x.account || ''); setTag(x.tag || ''); setSaved(''); }} />
          <div class="fx-reportfilters">
          {/* A phone hasn't the width for every stretch side by side: the last was cut off. */}
          {phone ? <select class="fx-reporttag" aria-label="Which stretch" value={r.key} onChange={(e) => stretch((e.target as HTMLSelectElement).value)}>{stretches.map(([k, label]) => <option key={k} value={k}>{label}</option>)}</select>
            : <Segmented label="Which stretch" value={r.key} pick={stretch} options={stretches} />}
          {dates && <span class="fx-reportdates">
            <input type="date" aria-label="From" value={days.from} onChange={(e) => setDays({ ...days, from: (e.target as HTMLInputElement).value })} />
            <span aria-hidden="true">to</span>
            <input type="date" aria-label="To" value={days.to} onChange={(e) => setDays({ ...days, to: (e.target as HTMLInputElement).value })} />
          </span>}
          {accounts.length > 1 && <select class="fx-reporttag" aria-label="Account" value={only?.id || ''} onChange={(e) => setAcct((e.target as HTMLSelectElement).value)}>
            <option value="">Every account</option>
            {accounts.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
          </select>}
          {!!tags.length && <select class="fx-reporttag" aria-label="Tag" value={picked} onChange={(e) => setTag((e.target as HTMLSelectElement).value)}>
            <option value="">Every tag</option>
            {tags.map((x) => <option key={x} value={x}>{x}</option>)}
          </select>}
          </div>
          <div class="fx-stats">
            <Stat value={<Amount value={sum.in} form="whole" tone="in" />} caption="Money in" />
            <Stat value={<Amount value={sum.out} form="whole" tone="out" />} caption="Money out" />
            <Stat value={<Amount value={sum.in - sum.out} form="whole" sign tone="auto" />} caption={sum.in < sum.out && !amountsHidden() ? 'More out than in' : sum.in > 0.005 ? `Kept, ${dotted(String(Math.round((Math.abs(sum.in - sum.out) / sum.in) * 100)))}%${phone ? '' : ' of what came in'}` : 'Kept'} />
            {worth && <Stat value={<Amount value={worth.to - worth.from} form="whole" sign tone="auto" />} caption="Net worth" />}
          </div>
          <p class="fx-sub fx-exported" role="status">{saved}</p>
        </Widget> : null}
        {parts.shows('flow') && flow && <Place id="flow" title="Money flow">{flow}</Place>}
        {!txs.length ? (!parts.shows('flow') || !phone) && <Widget title="Nothing yet" span="all"><Empty>No transactions yet.</Empty></Widget> : <>
          {parts.shows('where') && <Widget title="Spending by category" kind="fx-bycat">
            {groups.length ? <Rows kind="fx-rows">
              {groups.map((g) => {
                const icon = iconOf(v.categories, g.name), hue = categoryHue(g.name, v.categories);
                return <Row key={g.name} lead={<Mark kind={icon} type={icon} name={g.name} hue={hue} />} title={g.name}
                  sub={sentence(() => [dotted(`${Math.round((g.amount / (spent || 1)) * 100)}%`) + ' of the spending', ...g.children.map((c) => `${c.name} ${money(c.amount)}`)].join(' · '))}
                  when={<Amount value={g.amount} form="full" />} whenPlain
                  onOpen={g.name === 'No category' ? undefined : opens({ category: g.name })} openLabel="see its transactions">
                  <span class={'fx-budgetbar fx-catbar' + (hue ? ' fx-h' + hue : '')} aria-hidden="true"><span style={{ width: `${Math.max(1, (g.amount / most) * 100)}%` }} /></span>
                </Row>;
              })}
            </Rows> : <Empty>Nothing spent in this stretch.</Empty>}
          </Widget>}
          {parts.shows('where') && <Widget title="Where it went" kind="fx-payees" actions={everyPayee.length > 5 && <button type="button" class="small" aria-expanded={allPayees} onClick={() => setAllPayees(!allPayees)}>{allPayees ? 'Show fewer' : `Show all ${everyPayee.length}`}</button>}>
            {payees.length ? <Rows kind="fx-rows">
              {payees.map((p) => <Row key={p.payee} lead={<Mark brand={payeeBrand(undefined, p.payee)} name={p.payee} auto />} title={p.payee} sub={times(p.count)}
                when={<Amount value={p.amount} form="full" />} whenPlain onOpen={opens({ q: p.payee })} openLabel="see its transactions" />)}
            </Rows> : <Empty>Nothing paid out in this stretch.</Empty>}
          </Widget>}
          {parts.shows('sum') && (r.key === 'year' || r.key === 'before') && !!stood.length && <Widget title="Highlights" kind="fx-standout"><HighlightRows list={stood} see={open && ((f) => opens(f)?.())} /></Widget>}
          {parts.shows('sum') && !!changed.length && <Widget title="What changed" kind="fx-changed">
            <p class="fx-sub">Against {against!.name}{r.to > v.today && !dates ? ', the same days' : ''}</p>
            <Rows kind="fx-rows">
              {changed.map((c) => {
                const icon = iconOf(v.categories, c.name);
                return <Row key={c.name} lead={<Mark kind={icon} type={icon} name={c.name} hue={categoryHue(c.name, v.categories)} />} title={c.name}
                  sub={<><span class="fx-keep">{covered(() => money(c.now))}</span>{' '}<span class="fx-keep">from {covered(() => money(c.then))}</span></>} when={<Delta value={c.now - c.then} downIsGood />} whenPlain
                  onOpen={c.name === 'No category' ? undefined : opens({ category: c.name })} openLabel="see its transactions" />;
              })}
            </Rows>
          </Widget>}
          {parts.shows('where') && !!tagged.length && <Widget title="By tag" kind="fx-bytag">
            <Rows kind="fx-rows">
              {tagged.map((x) => <Row key={x.tag} title={<span class="fx-tag">{x.tag}</span>} sub={plural(x.count, 'transaction')}
                when={<Amount value={x.amount} form="full" />} whenPlain onOpen={() => setTag(x.tag)} openLabel="see only these" />)}
            </Rows>
          </Widget>}
          {parts.shows('sum') && <Place id="taxes" title="For taxes" width="half"><Taxes txs={inHome(v.plan, ledger.transactions)} save={exportFile && ((year) => exportFile(`taxes-${year}.csv`, toCsv(ledger.transactions.filter((t) => isTaxed(t) && !t.to), { key: year, label: year, from: `${year}-01-01`, to: `${year}-12-31` }, account, v.plan.rates && Object.keys(v.plan.rates).length ? (id) => v.plan.accounts?.find((a) => a.id === id)?.currency || currencyCode() : undefined)))} /></Place>}
          {parts.shows('sum') && !!yearGroups.length && <Place id="trend" title="Month by month"><Trend v={v} txs={txs} groups={yearGroups} group={trendOf} pick={setTrendOf} open={open} /></Place>}
          {parts.shows('sum') && months.length > 1 && <Widget title="In and out, month by month" span="all" kind="fx-inout">
            <StackedBars format={tick} height={220}
              label={`Money in above the line and out below it, each month ${r.label.toLowerCase()}; the line is what was kept. The table under it has every number.`}
              columns={months.map((m) => ({ label: m.label, up: [{ value: m.in, color: 'in' }], down: [{ value: m.out, color: 'out' }], line: m.in - m.out }))}
              onPick={open && ((i) => open({ month: months[i].month }))}
              tip={(i) => <>
                <div class="fx-caption">{months[i].label} {months[i].month.slice(0, 4)}</div>
                <div class="fx-tiprow"><Dot color="in" /><span>Money in</span><Amount value={months[i].in} form="full" /></div>
                <div class="fx-tiprow"><Dot color="out" /><span>Money out</span><Amount value={-months[i].out} form="full" /></div>
                <div class="fx-tiptotal"><span>Kept</span><Amount value={months[i].in - months[i].out} form="full" /></div>
              </>} />
            <table class="sr"><caption>Money in and out by month</caption>
              <thead><tr><th scope="col">Month</th><th scope="col">In</th><th scope="col">Out</th></tr></thead>
              <tbody>{months.map((m) => <tr key={m.month}><th scope="row">{m.label} {m.month.slice(0, 4)}</th><td>{money(m.in)}</td><td>{money(m.out)}</td></tr>)}</tbody>
            </table>
          </Widget>}
        </>}
        {parts.shows('flow') && lookBack && <Place id="lookback" title="One account, looked back at">{lookBack}</Place>}
      </ArrangedBoard>
    </div>
  );
}

type Narrowed = Omit<finance.SavedReport, 'name'>;
const sameReport = (a: Narrowed, b: Narrowed) => (['stretch', 'from', 'to', 'account', 'tag'] as const).every((k) => (a[k] || '') === (b[k] || ''));

/** The reports kept by name, each a click away; and Save, once this one is narrowed to something not kept yet. */
function SavedReports({ v, keep, now, suggest, show }: { v: finance.View; keep?: (plan: finance.Plan) => Promise<boolean>; now: Narrowed; suggest: string; show: (r: Narrowed) => void }) {
  const [name, setName] = useState<string | null>(null);
  const [gone, setGone] = useState<finance.SavedReport[] | null>(null);
  const [busy, setBusy] = useState(false);
  const list = v.plan.reports || [];
  // Each time it opens, not only the page's first (all autofocus does): the name is ready to type over.
  const box = useRef<HTMLInputElement>(null), naming = name !== null;
  useEffect(() => { if (naming) box.current?.select(); }, [naming]);
  const on = list.find((x) => sameReport(x, now));
  const plain = sameReport(now, { stretch: 'month' });
  const put = async (reports: finance.SavedReport[]) => { setBusy(true); const ok = await keep!({ ...v.plan, reports }); setBusy(false); return ok; };
  const save = async (e: Event) => {
    e.preventDefault();
    const called = (name || '').trim();
    if (!called || busy) return;
    if (await put([...list.filter((x) => x.name.toLowerCase() !== called.toLowerCase()), { ...now, name: called }])) { setName(null); setGone(null); }
  };
  const remove = async () => { const was = list; if (await put(list.filter((x) => x !== on))) setGone(was); };
  const offers = keep && !on && !plain && name === null;
  if (!list.length && !offers && name === null && !gone) return null;
  return (
    <div class="fx-picks fx-savedreports" role="group" aria-label="Saved reports">
      {list.map((x) => <button type="button" key={x.name} class="fx-pick" aria-pressed={x === on} onClick={() => { setName(null); setGone(null); show(x === on ? { stretch: 'month' } : x); }}>{x.name}</button>)}
      {offers && <button type="button" class="small" onClick={() => { setGone(null); setName((suggest[0]?.toUpperCase() + suggest.slice(1)).slice(0, 40)); }}>Save report</button>}
      {keep && name !== null && !on && <form class="fx-savereport" onSubmit={save}>
        <input aria-label="Report name" maxLength={40} value={name} ref={box} onInput={(e) => setName(e.currentTarget.value)}
          onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); setName(null); } }} />
        <button type="submit" class="small" disabled={busy || !name.trim()}>Save</button>
        <button type="button" class="small" onClick={() => setName(null)}>Cancel</button>
      </form>}
      {keep && on && !gone && <button type="button" class="small" disabled={busy} aria-label={`Remove ${on.name}`} onClick={remove}>Remove</button>}
      {keep && gone && <span class="fx-sub" role="status">Removed <button type="button" class="small" disabled={busy} onClick={async () => { if (await put(gone)) setGone(null); }}>Undo</button></span>}
    </div>
  );
}

/** What is tagged tax, hsa or fsa in a year, and a spreadsheet of it for whoever does the taxes. */
function Taxes({ txs, save }: { txs: finance.Transaction[]; save?: (year: string) => Promise<string> }) {
  const years = taxYears(txs);
  const [picked, pick] = useState('');
  const [said, setSaid] = useState('');
  if (!years.length) return null;
  const year = years.includes(picked) ? picked : years[0];
  const run = async () => { setSaid('Saving…'); try { setSaid(await save!(year)); } catch (e) { setSaid(`Not saved: ${(e as Error)?.message || e}`); } };
  return (
    <Widget title="For taxes" kind="fx-taxes" actions={<>
      {years.length > 1 && <select aria-label="Tax year" value={year} onChange={(e) => pick((e.target as HTMLSelectElement).value)}>{years.map((y) => <option key={y} value={y}>{y}</option>)}</select>}
      {save && <button type="button" class="small" onClick={run}>Export {year}</button>}
    </>}>
      <Rows kind="fx-rows">{taxYear(txs, year).map((x) => <Row key={x.tag} title={x.name} sub={plural(x.count, 'transaction')} when={<Amount value={x.amount} form="full" />} whenPlain />)}</Rows>
      {said && <p class="fx-sub fx-exported" role="status">{said}</p>}
    </Widget>
  );
}

/** A category's last twelve months, bar by bar, with a table for a screen reader; over them, this month so far against the same days a year before. */
function Trend({ v, txs, groups, group, pick, open }: { v: finance.View; txs: finance.Transaction[]; groups: { name: string }[]; group: string; pick: (name: string) => void; open?: (f: Parameters<typeof showTransactions>[0]) => void }) {
  const cats = v.categories || [];
  // Opens on the largest that changes: a mortgage is the same bar twelve times over.
  const varies = (name: string) => { const ms = categoryTrend(txs, cats, name, v.today).map((m) => m.amount).filter((n) => n > 0.005); return ms.length > 1 && Math.max(...ms) > Math.min(...ms) * 1.02; };
  const g = groups.find((x) => x.name === group) || groups.find((x) => varies(x.name)) || groups[0];
  const all = categoryTrend(txs, cats, g.name, v.today).filter((m) => tracked(v, m.month));
  const yoy = yearOnYear(txs, cats, g.name, v.today);
  // From the first month anything was spent on it, at least three: not months of nothing before. With something spent a
  // year ago, all twelve: a month of nothing since is part of the trend.
  const began = yoy.then ? 0 : all.findIndex((m) => Math.abs(m.amount) > 0.005);
  const trend = all.slice(Math.min(began < 0 ? all.length : began, Math.max(0, all.length - 3)));
  const d = parseDay(v.today);
  const lastYear = `${monthName(v.today)} ${d.getFullYear() - 1}`;
  const diff = yoy.then === null ? 0 : yoy.now - yoy.then;
  return (
    <Widget title={`${g.name}, month by month`} span="all" kind="fx-trend"
      actions={groups.length > 1 && <select class="fx-reporttag" aria-label="Which category" value={g.name} onChange={(e) => pick((e.target as HTMLSelectElement).value)}>
        {groups.map((x) => <option key={x.name} value={x.name}>{x.name}</option>)}
      </select>}>
      <p class="fx-sub fx-yoy">
        This month to {dayShort(v.today)}: <Amount value={yoy.now} form="full" />
        {yoy.then === null ? ''
          : <>; the same days of {lastYear}: <Amount value={yoy.then} form="full" />{Math.abs(diff) < 0.005 && !amountsHidden() ? ', the same.' : yoy.then > 0
            ? `, ${money(Math.abs(diff))} ${amountsHidden() ? 'apart' : diff > 0 ? 'more' : 'less'} (${dotted(String(Math.round((Math.abs(diff) / yoy.then) * 100)))}%).` : '.'}</>}
      </p>
      <StackedBars lineless format={tick} height={180}
        label={`${g.name}: what was spent each month, from ${trend[0]?.label || 'now'}. The table under it has every number.`}
        // In the category's own colour, as it is drawn everywhere else (hues.ts).
        columns={trend.map((t) => ({ label: t.label, up: [{ value: Math.max(0, t.amount), color: categoryHue(g.name, cats) || 'out' }], down: [], line: 0 }))}
        onPick={open && g.name !== 'No category' ? (i) => open({ category: g.name, month: trend[i].month }) : undefined}
        tip={(i) => <>
          <div class="fx-caption">{monthName(trend[i].month + '-01')} {trend[i].month.slice(0, 4)}</div>
          <div class="fx-tiptotal"><span>{g.name}</span><Amount value={trend[i].amount} form="full" /></div>
        </>} />
      <table class="sr"><caption>{g.name} by month</caption>
        <thead><tr><th scope="col">Month</th><th scope="col">Spent</th></tr></thead>
        <tbody>{trend.map((t) => <tr key={t.month}><th scope="row">{monthName(t.month + '-01')} {t.month.slice(0, 4)}</th><td>{money(t.amount)}</td></tr>)}</tbody>
      </table>
    </Widget>
  );
}
