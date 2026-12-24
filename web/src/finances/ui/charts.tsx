import type { ComponentChildren } from 'preact';
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { amountsHidden, whole } from '../money';
import { type Hue, hue } from './Legend';

/** Round steps for an axis from lo to hi, about count of them, zero among them when it is in range. */
export function ticks(lo: number, hi: number, count = 4): { ticks: number[]; top: number; bottom: number } {
  const span = Math.max(hi - lo, 1);
  const raw = span / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) || 10 * mag;
  const bottom = Math.floor(lo / step) * step, top = Math.ceil(hi / step) * step;
  const out: number[] = [];
  for (let t = bottom; t <= top + step / 1e6; t += step) out.push(Math.round(t * 100) / 100);
  return { ticks: out, top, bottom };
}

/** Where a tip sits beside a point at x% across: on the right of it, or on the left near the end. */
const tipSide = (x: number) => (x < 60 ? { left: `calc(${x}% + 14px)` } : { right: `calc(${100 - x}% + 14px)` });

/** The y axis: its labels, right-aligned beside the plot. */
function Axis({ marks, y, format }: { marks: number[]; y: (n: number) => number; format: (n: number) => string }) {
  return <div class="fx-axis" aria-hidden="true">{marks.map((t) => <span key={t} class={t === 0 ? 'zero' : ''} style={{ top: `${y(t)}px` }}>{format(t)}</span>)}</div>;
}

export interface AreaChartProps {
  /** One value a step (a day). */
  values: number[];
  /** Labels under the plot, at their step. */
  xLabels: { i: number; label: string; /** The step picked: stands out. */ on?: boolean }[];
  /** Marks on the line: money in (green) or out (red) that step. */
  marks?: { i: number; tone: 'in' | 'out' }[];
  /** A dashed level across, named in the legend: the cushion. */
  threshold?: number;
  /** Steps from this one on are ahead, drawn dashed. */
  aheadFrom?: number;
  /** Steps up to this one are worked back, not typed in (net worth before the first balance): drawn dashed, unfilled. */
  behindTo?: number;
  /** A stretch shaded behind the line (the paycheck picked). */
  band?: { from: number; to: number };
  /** Another line to set it against, a step for each of its own: dashed, no area under it. */
  beside?: number[];
  /** Other lines set against it, each in its own colour. */
  against?: { values: number[]; color: Hue }[];
  height?: number;
  /** An axis label: "$2k". */
  format: (n: number) => string;
  /** The card for the step pointed at. */
  tip?: (i: number) => ComponentChildren;
  /** What the chart shows, in one sentence. */
  label: string;
  /** Where its own line ends, short of the plot (today, within a month): nothing of it is drawn after. */
  upTo?: number;
  /** Its scale starts at zero (the default); off, it fits the values, for a trend. */
  zero?: boolean;
  /** Not from zero: the least its scale spans, so a small move doesn't fill the chart. */
  least?: number;
  /** Laid over the plot, placed by percent across it: events to drag. */
  over?: ComponentChildren;
  /** Its y axis and grid (the default); off, a bare trend. */
  axis?: boolean;
  /** It grows into the room its card leaves, height its least (a card stretched to its row's height). */
  fill?: boolean;
  /** A click on the plot opens its step (the calendar on that day); what is there is in the tip, and reachable elsewhere by keyboard. */
  onPick?: (i: number) => void;
  /** Drawn as stairs, flat through each step and straight up or down at the next: a balance that moves only when money does. */
  stepped?: boolean;
}

/** An area over steps, its line in the accent, with marks on it and a card for the step pointed at. */
export function AreaChart({ values, beside, against = [], xLabels, marks = [], threshold, upTo, aheadFrom, behindTo, band, height = 200, format, tip, label, zero = true, least = 0, over, axis: showAxis = true, fill, onPick, stepped }: AreaChartProps) {
  const [at, setAt] = useState(-1);
  const n = values.length;
  // Filling, the plot is as tall as the room it is given, measured, so the line and the pin stay on its scale.
  const plot = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState(0);
  useLayoutEffect(() => {
    if (!fill || !plot.current) return;
    const watch = new ResizeObserver(([e]) => setRoom(Math.round(e.contentRect.height)));
    watch.observe(plot.current);
    return () => watch.disconnect();
  }, [fill, n >= 2]);
  if (n < 2) return null;
  const tall = fill ? Math.max(height, room) : height;
  // Fitted to the values (zero off), a dashed level stays in sight too: the cushion under a balance.
  const others = [...(beside || []), ...against.flatMap((l) => l.values)];
  const lo = zero ? Math.min(0, ...values, ...others, threshold ?? 0) : Math.min(...values, ...others, threshold ?? Infinity), hi = zero ? Math.max(...values, ...others, threshold ?? 0, 1) : Math.max(...values, ...others, threshold ?? -Infinity);
  const axis = zero ? ticks(lo, hi * 1.08) : ticks(lo - Math.max((hi - lo) * 0.1, (least - hi + lo) / 2), hi + Math.max((hi - lo) * 0.1, (least - hi + lo) / 2));
  const y = (v: number) => ((axis.top - v) / (axis.top - axis.bottom || 1)) * tall;
  const x = (i: number) => (i / (n - 1)) * 1000;
  const pct = (i: number) => (i / (n - 1)) * 100;
  const cut = Math.min(n - 1, upTo ?? aheadFrom ?? n - 1);
  const path = (from: number, to: number) => values.slice(from, to + 1).map((v, k) => (k
    ? stepped ? `H${x(from + k).toFixed(1)} V${y(v).toFixed(1)}` : `L${x(from + k).toFixed(1)} ${y(v).toFixed(1)}`
    : `M${x(from).toFixed(1)} ${y(v).toFixed(1)}`)).join(' ');
  const behind = behindTo === undefined ? 0 : Math.max(0, Math.min(cut, behindTo));
  const solid = path(behind, cut);
  const move = (e: PointerEvent) => {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    setAt(Math.max(0, Math.min(n - 1, Math.round(((e.clientX - r.left) / r.width) * (n - 1)))));
  };
  return (
    <figure class={'fx-chart fx-area' + (fill ? ' fill' : '')} aria-label={label}>
      <div class="fx-plotrow">
        {showAxis && <Axis marks={axis.ticks} y={y} format={format} />}
        <div ref={plot} class={'fx-plot' + (onPick ? ' pick' : '')} style={fill ? { minHeight: `${height}px` } : { height: `${height}px` }} onPointerMove={move} onPointerLeave={() => setAt(-1)}
          onClick={onPick && ((e: MouseEvent) => { const r = (e.currentTarget as HTMLElement).getBoundingClientRect(); onPick(Math.max(0, Math.min(n - 1, Math.round(((e.clientX - r.left) / r.width) * (n - 1))))); })}>
          {showAxis && axis.ticks.map((t) => <span key={t} class={'fx-grid' + (t === 0 ? ' zero' : '')} style={{ top: `${y(t)}px` }} />)}
          {band && <span class="fx-band" style={{ left: `${pct(band.from)}%`, width: `${pct(band.to) - pct(band.from)}%` }} />}
          {threshold !== undefined && <span class="fx-threshold" style={{ top: `${y(threshold)}px` }} />}
          <svg viewBox={`0 0 1000 ${tall}`} preserveAspectRatio="none" aria-hidden="true">
            <path class="fx-areafill" d={`${solid} L${x(cut).toFixed(1)} ${tall} L${x(behind).toFixed(1)} ${tall} Z`} />
            {behind > 0 && <path class="fx-line ahead behind" d={path(0, behind)} vector-effect="non-scaling-stroke" />}
            <path class="fx-line" d={solid} vector-effect="non-scaling-stroke" />
            {beside && <path class="fx-line beside" d={beside.map((b, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(b).toFixed(1)}`).join(' ')} vector-effect="non-scaling-stroke" />}
            {against.map((l, k) => <path key={k} class={'fx-line against ' + hue(l.color)} d={l.values.map((b, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(b).toFixed(1)}`).join(' ')} vector-effect="non-scaling-stroke" />)}
            {upTo === undefined && cut < n - 1 && <path class="fx-line ahead" d={path(cut, n - 1)} vector-effect="non-scaling-stroke" />}
          </svg>
          {marks.map((m, k) => <span key={k} class={'fx-mark fx-h-' + m.tone} style={{ left: `${pct(m.i)}%`, top: `${y(values[m.i])}px` }} />)}
          {over}
          {at >= 0 && <>
            <span class="fx-cross" style={{ left: `${pct(at)}%` }} />
            {at <= (upTo ?? n) && <span class="fx-pin" style={{ left: `${pct(at)}%`, top: `${y(values[at])}px` }} />}
            {tip && <div class="fx-tip" style={tipSide(pct(at))}>{tip(at)}</div>}
          </>}
        </div>
      </div>
      <div class={'fx-xlabels' + (showAxis ? '' : ' bare')} aria-hidden="true">{xLabels.map((l) => <span key={l.i} class={l.on ? 'on' + (l.i > 0 && l.i < n - 1 ? ' mid' : '') : undefined} style={{ left: `${pct(l.i)}%` }}>{l.label}</span>)}</div>
    </figure>
  );
}

export interface Column {
  label: string;
  /** What is above zero, bottom first. */
  up: { value: number; color: Hue }[];
  /** What is below zero, top first (as positive amounts). */
  down: { value: number; color: Hue }[];
  /** The line's value at this column (net worth). */
  line: number;
  ahead?: boolean;
  /** Worked back before the first balance typed in, not typed: drawn as faint as ahead. */
  estimated?: boolean;
}

/** Bars stacked above zero and below it, a line through their middles (none when lineless), and the column pointed at (or the last typed in) carded. */
export function StackedBars({ columns, height = 260, format, tip, label, lineless, onPick }: { columns: Column[]; height?: number; format: (n: number) => string; tip: (i: number) => ComponentChildren; label: string; lineless?: boolean;
  /** A click on a column opens what is behind it (its month's transactions); the table beside the chart has its numbers. */
  onPick?: (i: number) => void }) {
  const last = columns.map((c) => !c.ahead).lastIndexOf(true);
  const [at, setAt] = useState(-1);
  // The column pointed at gets its card; with none, the last typed in is raised.
  const shown = at >= 0 ? at : last;
  const lines = lineless ? [] : columns.map((c) => c.line);
  const top = Math.max(...columns.map((c) => c.up.reduce((t, p) => t + p.value, 0)), ...lines, 1);
  const bottom = Math.min(0, ...columns.map((c) => -c.down.reduce((t, p) => t + p.value, 0)), ...lines);
  const axis = ticks(bottom, top, 4);
  // The scale ends a little past what it draws, not at the next round step (a $1.7k card balance under a
  // $212k net worth would take a whole $100k below zero); the labels are the steps inside it.
  const pad = (top - bottom) * 0.04;
  const ceil = Math.min(axis.top, top + pad), floor = bottom < 0 ? Math.max(axis.bottom, bottom - pad) : 0;
  const marks = axis.ticks.filter((t) => t <= ceil + 1e-6 && t >= floor - 1e-6);
  const y = (v: number) => ((ceil - v) / (ceil - floor || 1)) * height;
  const n = columns.length;
  const cx = (i: number) => ((i + 0.5) / n) * 1000;
  const line = (from: number, to: number) => columns.slice(from, to + 1).map((c, k) => `${cx(from + k).toFixed(1)},${y(c.line).toFixed(1)}`).join(' ');
  return (
    <figure class={'fx-chart fx-stacked' + (at >= 0 ? ' lighting' : '')} aria-label={label}>
      <div class="fx-plotrow">
        <Axis marks={marks} y={y} format={format} />
        <div class="fx-plot" style={{ height: `${height}px` }} onPointerLeave={() => setAt(-1)}>
          {marks.map((t) => <span key={t} class={'fx-grid' + (t === 0 ? ' zero' : '')} style={{ top: `${y(t)}px` }} />)}
          {floor < 0 && <span class="fx-below" style={{ top: `${y(0)}px` }} />}
          {columns.map((c, i) => {
            let up = 0, down = 0;
            return (
              <div key={i} class={'fx-stackcol' + (c.ahead || c.estimated ? ' ahead' : '') + (i === shown ? ' on' : '') + (onPick ? ' pick' : '')} style={{ left: `${(i / n) * 100}%`, width: `${100 / n}%` }} onPointerEnter={() => setAt(i)} onClick={onPick && (() => onPick(i))}>
                {c.up.map((p, k) => { const t = y(up + p.value), h = y(up) - t; up += p.value; return <span key={'u' + k} class={'fx-seg ' + hue(p.color) + (k === c.up.length - 1 ? ' cap' : '')} style={{ top: `${t}px`, height: `${Math.max(h, p.value > 0 ? 1 : 0)}px` }} />; })}
                {c.down.map((p, k) => { const t = y(-down), h = y(-down - p.value) - t; down += p.value; return <span key={'d' + k} class={'fx-seg ' + hue(p.color) + (k === c.down.length - 1 ? ' foot' : '')} style={{ top: `${t}px`, height: `${Math.max(h, p.value > 0 ? 1 : 0)}px` }} />; })}
              </div>
            );
          })}
          {!lineless && <svg viewBox={`0 0 1000 ${height}`} preserveAspectRatio="none" aria-hidden="true">
            <polyline class="fx-netline" points={line(0, last)} vector-effect="non-scaling-stroke" />
            {last < n - 1 && <polyline class="fx-netline ahead" points={line(last, n - 1)} vector-effect="non-scaling-stroke" />}
          </svg>}
          {!lineless && columns.map((c, i) => <span key={i} class={'fx-netdot' + (i === shown ? ' on' : '')} style={{ left: `${((i + 0.5) / n) * 100}%`, top: `${y(c.line)}px` }} />)}
          {at >= 0 && <div class="fx-tip wide" style={tipSide(((at + 0.5) / n) * 100)}>{tip(at)}</div>}
        </div>
      </div>
      <div class={'fx-barlabels' + (n > 8 ? ' many' : '')} aria-hidden="true" style={{ gridTemplateColumns: `repeat(${n}, minmax(0, 1fr))` }}>
        {columns.map((c, i) => <span key={i} class={i === shown ? 'on' : ''}>{c.label}</span>)}
      </div>
    </figure>
  );
}

/**
 * A ring split in proportion with its list beside it, lit together: what is pointed at, touched or reached with Tab stays,
 * its row with it, and the rest fades; the middle says that part's name, share and amount in place of the whole's.
 * children is the list, a row for each slice, in order.
 */
export function RingWithRows({ slices, center, size = 150, label, children }: { slices: { label: string; value: number; color: Hue }[]; center: ComponentChildren; size?: number; label: string; children: ComponentChildren }) {
  const [at, setAt] = useState(-1);
  const box = useRef<HTMLDivElement>(null);
  const total = slices.reduce((t, s) => t + Math.max(0, s.value), 0) || 1;
  const r = 56, c = 2 * Math.PI * r, gap = slices.length > 1 ? 2 : 0;
  let run = 0;
  const share = (v: number) => `${Math.round((v / total) * 100)}%`;
  const said = slices.map((s) => `${s.label} ${share(s.value)}`).join(', ');
  const on = slices[at];
  // The rows are the shared list's: marked where they are, not redrawn with a prop of their own.
  useLayoutEffect(() => { box.current?.querySelectorAll(':scope > ul > li').forEach((li, i) => li.classList.toggle('lit', i === at)); });
  const which = (e: Event) => {
    const t = e.target as Element, li = t.closest('li');
    if (li) return [...li.parentElement!.children].indexOf(li);
    const k = t.closest('[data-slice]')?.getAttribute('data-slice');
    return k ? +k : -1;
  };
  const point = (e: Event) => { const k = which(e); setAt(k < slices.length ? k : -1); };
  return (
    <div ref={box} class={'fx-donutrow' + (on ? ' lighting' : '')} onPointerOver={(e) => { if (e.pointerType === 'mouse') point(e); }} onPointerLeave={(e) => { if (e.pointerType === 'mouse') setAt(-1); }}
      onFocusIn={(e: FocusEvent) => { if ((e.target as Element).matches(':focus-visible')) point(e); }} onFocusOut={() => setAt(-1)}>
      <div class="fx-donut" style={{ width: `${size}px`, height: `${size}px` }}>
        <svg viewBox="0 0 150 150" role="img" aria-label={amountsHidden() ? label : `${label}: ${said}`} onClick={(e: MouseEvent) => { const k = which(e); setAt((had) => ((e as PointerEvent).pointerType !== 'mouse' && had === k ? -1 : k)); }}>
          {slices.map((s, i) => {
            const len = (Math.max(0, s.value) / total) * c;
            const el = <circle key={s.label} data-slice={i} class={'fx-slice ' + hue(s.color) + (i === at ? ' on' : '')} cx="75" cy="75" r={r} stroke-dasharray={`${Math.max(len - gap, 0.5).toFixed(2)} ${c.toFixed(2)}`} stroke-dashoffset={(-run).toFixed(2)} />;
            run += len;
            return el;
          })}
        </svg>
        <div class="fx-donutcenter">{on ? <><strong>{whole(on.value)}</strong><span class="fx-donutname">{on.label}</span>{!amountsHidden() && <span>{share(on.value)}</span>}</> : center}</div>
      </div>
      {children}
    </div>
  );
}
