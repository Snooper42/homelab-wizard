import { veil } from '../ui/veil';
import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { month } from '../model';
import { milestones } from '../Worth';
import { amountsHidden, compact, currencySign, type Lookup, monthName, parseAmount, tick } from '../money';
import { type Assumed, monthOn, monthsTo, yearsAhead } from '../yearsAhead';
import { Amount, Stat } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { Widget } from '../ui/Widget';

const said = (ym: string) => `${monthName(ym + '-01').slice(0, 3)} ${ym.slice(0, 4)}`;

/** The same assumptions as Financial independence's, so the two never disagree. */
function assumed(v: finance.View, L: Lookup): Assumed {
  const m = month(v, L), p = v.plan;
  return { growth: p.growth || 5, put: p.fireSave ?? m.saved + m.viaPay, spend: p.fireSpend || m.spent };
}

/** Each flag's row, so two near each other don't cover one another: as wide as its name, against the plot's. */
function lanes(list: { pct: number; name: string }[], wide: number): number[] {
  const ends: number[] = [];
  return list.map(({ pct, name }) => {
    const w = (Math.min(150, name.length * 7.5 + 26) / wide) * 100, from = pct - (w * pct) / 100;
    let k = ends.findIndex((end) => from > end + 0.5);
    if (k < 0) k = ends.length;
    ends[k] = from + w;
    return k;
  });
}

/** Net worth decades out, with life's events on it: each a flag to drag to another month, or press to change. */
export function YearsWidget({ v, L, edit, keep }: { v: finance.View; L: Lookup; edit?: (what: 'event', id?: string, kind?: string) => void; keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const [years, setYears] = useState('30');
  const [open, setOpen] = useState(false);
  const [problem, setProblem] = useState('');
  const [held, setHeld] = useState<{ id: string; on: string } | null>(null);
  const [wide, setWide] = useState(800);
  const box = useRef<HTMLDivElement>(null);
  const drag = useRef<{ id: string; x: number; moved: boolean } | null>(null);
  const later = useRef<number | undefined>(undefined);
  useEffect(() => () => clearTimeout(later.current), []);
  useEffect(() => {
    const plot = box.current?.querySelector('.fx-plot');
    if (!plot) return;
    const watch = new ResizeObserver(([e]) => setWide(Math.max(200, e.contentRect.width)));
    watch.observe(plot);
    return () => watch.disconnect();
  }, []);
  const months = +years * 12, a = assumed(v, L);
  const events = (v.plan.events || []).map((e) => (held?.id === e.id ? { ...e, on: held.on } : e));
  const key = JSON.stringify([events, a, months]);
  const { full, bare, low, high } = useMemo(() => ({
    full: yearsAhead(v, events, a, months), bare: events.length ? yearsAhead(v, [], a, months) : undefined,
    low: yearsAhead(v, events, { ...a, growth: a.growth - 2 }, months), high: yearsAhead(v, events, { ...a, growth: a.growth + 2 }, months),
  }), [v, key]);
  const net = full.at.map((x) => x.net), end = net[months];
  const flags = events.map((e) => ({ e, n: monthsTo(v.today, e.on) })).filter((f) => f.n >= 0 && f.n <= months).sort((p, q) => p.n - q.n);
  const rows = lanes(flags.map((f) => ({ pct: (f.n / months) * 100, name: f.e.name })), wide);
  const tall = rows.length ? Math.max(...rows) + 1 : 0;
  const beyond = events.length - flags.length;
  const next = milestones(net[0], 6).map((to) => ({ to, n: net.findIndex((x) => x >= to) })).find((m) => m.n >= 12);
  const save = async (id: string, on: string) => {
    const was = v.plan.events || [];
    if (keep && was.find((e) => e.id === id)?.on !== on) await keep({ ...v.plan, events: was.map((e) => (e.id === id ? { ...e, on } : e)) });
    setHeld(null);
  };
  const down = (id: string) => (e: PointerEvent) => { if (!keep || e.button) return; drag.current = { id, x: e.clientX, moved: false }; (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); };
  const move = (e: PointerEvent) => {
    const d = drag.current;
    if (!d) return;
    e.stopPropagation();
    if (!d.moved && Math.abs(e.clientX - d.x) < 4) return;
    d.moved = true;
    const r = (e.currentTarget as HTMLElement).closest('.fx-plot')!.getBoundingClientRect();
    setHeld({ id: d.id, on: monthOn(v.today, Math.max(1, Math.min(months, Math.round(((e.clientX - r.left) / r.width) * months)))) });
  };
  const up = () => { const d = drag.current; if (d?.moved && held) void save(d.id, held.on); if (d && !d.moved) drag.current = null; };
  const dropped = () => { drag.current = null; setHeld(null); };
  const press = (id: string) => (e: MouseEvent) => {
    e.stopPropagation();
    // The click a drag ends with isn't a press.
    if (drag.current?.moved) { drag.current = null; return; }
    edit?.('event', id);
  };
  const keys = (id: string, n: number) => (e: KeyboardEvent) => {
    if (!keep || (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight')) return;
    e.preventDefault();
    const on = monthOn(v.today, Math.max(1, Math.min(months, n + (e.key === 'ArrowLeft' ? -1 : 1) * (e.shiftKey ? 12 : 1))));
    setHeld({ id, on });
    clearTimeout(later.current);
    later.current = window.setTimeout(() => void save(id, on), 700);
  };
  const set = (what: 'growth' | 'fireSave' | 'fireSpend', text: string, lo: number, hi: number) => {
    const n = parseAmount(text);
    if (isNaN(n) || n < lo || n > hi) { setProblem(what === 'growth' ? 'Growth a year is between -10% and 20%.' : 'Type an amount of nothing or more.'); return; }
    setProblem('');
    void keep!({ ...v.plan, [what]: n });
  };
  const start = +v.today.slice(0, 4), step = +years / 5;
  const labels = Array.from({ length: 6 }, (_, i) => ({ i: i * step * 12, label: String(start + i * step) }));
  return (
    <Widget title="The years ahead" span="all" kind="fx-years" actions={<>
      <Segmented label="How far ahead" value={years} pick={setYears} options={[['10', '10 years'], ['20', '20'], ['30', '30'], ['40', '40']]} />
      {keep && <button type="button" class="small" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Done' : 'What it counts'}</button>}
      {edit && <button type="button" class="small" onClick={() => edit('event')}>Add an event</button>}
    </>}>
      <Stat value={<Amount value={Math.round(end / 1000) * 1000} form="whole" />} caption={`About, in ${start + +years}, in today’s money`} aside={<div class="fx-right" role="status">
        {held ? <><strong>{events.find((e) => e.id === held.id)?.name}</strong><div class="fx-sub">{said(held.on)}</div></>
          : veil(() => (full.out !== undefined ? <><strong class="fx-out">Money runs out</strong><div class="fx-sub">{said(monthOn(v.today, full.out))}</div></>
          : next ? <><strong>{tick(next.to)}</strong><div class="fx-sub">about {said(monthOn(v.today, next.n))}</div></> : null))}
      </div>} />
      <div ref={box} class="fx-yearsplot" style={{ paddingTop: `${tall * 30 + 4}px` }}>
        <AreaChart values={net} beside={bare?.at.map((x) => x.net)} height={240} format={tick} xLabels={labels}
          label={`Net worth for the next ${years} years, an estimate: ${[0, 0.25, 0.5, 0.75, 1].map((p) => { const n = Math.round(months * p); return `${monthOn(v.today, n).slice(0, 4)} ${compact(net[n])}`; }).join(', ')}.`}
          over={flags.map(({ e, n }, k) => {
            const pct = (n / months) * 100, top = -(tall - rows[k]) * 30;
            return <span key={e.id}>
              <span class={'fx-stem' + (held?.id === e.id ? ' held' : '')} style={{ left: `${pct}%`, top: `${top + 13}px` }} />
              <button type="button" class={'fx-flag' + (held?.id === e.id ? ' held' : '')} disabled={!edit} title={keep ? `${said(e.on)}: drag to another year` : said(e.on)}
                aria-label={`${e.name}, ${said(e.on)}${keep ? '. Arrow keys move it a month, with Shift a year' : ''}`} style={{ left: `${pct}%`, top: `${top}px`, transform: `translateX(-${pct}%)` }}
                onPointerDown={down(e.id)} onPointerMove={move} onPointerUp={up} onPointerCancel={dropped} onClick={press(e.id)} onKeyDown={keys(e.id, n)}>{e.name}</button>
            </span>;
          })}
          tip={(i) => { const m = full.at[i]; return <>
            <div class="fx-caption">{said(monthOn(v.today, i))}</div>
            <div class="fx-tiptotal"><span>Net worth</span><Amount value={m.net} form="whole" /></div>
            {([['Invested', m.invested], ['Cash', m.cash], ['Home & car', m.property], ['Other', m.other], ['Owed', -m.owes]] as [string, number][]).filter(([, x]) => Math.abs(x) > 0.5).map(([w, x]) => <div key={w} class="fx-tiprow"><span>{w}</span><Amount value={x} form="whole" /></div>)}
            {bare && <div class="fx-tiprow"><span>Without the events</span><Amount value={bare.at[i].net} form="whole" /></div>}
          </>; }} />
      </div>
      <p class="fx-sub">An estimate. {veil(() => <span>{compact(low.at[months].net)} to {compact(high.at[months].net)} at {a.growth - 2}% to {a.growth + 2}% growth{bare ? '; dashed is without the events' : ''}.</span>)}{beyond > 0 && ` ${beyond} not shown: past, or further out.`}</p>
      {keep && open && <div class="fx-fireset">
        {veil(() => <>
          <label>Put by {currencySign()}<input class="wide" inputmode="decimal" aria-label="Put by a month" value={String(Math.round(a.put))} onChange={(e) => set('fireSave', (e.target as HTMLInputElement).value, 0, 1e9)} /> a month</label>
          <label>Spending {currencySign()}<input class="wide" inputmode="decimal" aria-label="Spending a month" value={String(Math.round(a.spend))} onChange={(e) => set('fireSpend', (e.target as HTMLInputElement).value, 1, 1e9)} /> a month</label>
        </>)}
        <label title="After rising prices">Growth <input inputmode="decimal" aria-label="Growth a year after rising prices, %" value={String(a.growth)} onChange={(e) => set('growth', (e.target as HTMLInputElement).value, -10, 20)} />% a year</label>
        <span class="fx-sub">Shared with Financial independence. Homes hold their price, cars lose 12% a year, loans are paid as planned.</span>
        {problem && <span class="formerr bad" role="alert">{problem}</span>}
      </div>}
    </Widget>
  );
}
