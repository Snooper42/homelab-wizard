import { render } from '../parts/guard';
import { diskTone as toneOfDisk, diskWord } from '../parts/diskState';
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { catLabel } from '../choose/InstallSheet';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { Row, Rows } from '../parts/Row';
import { ago, bytes, diskBytes } from '../format';
import { formatMem, helperOwners, homelabMemory, memoryByApp, type Footprint } from './memory';
import { segments, StorageLegend, StorageParts } from '../parts/storage';
import { AnalyticsPart, type PartKey } from './AnalyticsPart';
import { InternetCard } from './InternetCard';
import type { Pending } from './AppList';

/** The whole machine's samples, oldest first: the apps' processor (percent of one core) and memory (bytes). */
export interface Totals { at: number[]; cpu: number[]; mem: number[] }

/** Samples of the whole machine kept: an hour at one every 10 seconds. */
export const keepTotals = 360;

/** Adds one sample of every app's use to totals. */
export function recordTotals(t: Totals, stats: docker.Stat[], catalog: api.Catalog | null, now = Date.now()) {
  if (!stats.length) return;
  const mem = Object.values(memoryByApp(stats, catalog)).reduce((s, n) => s + n, 0);
  t.at.push(now); t.cpu.push(stats.reduce((s, x) => s + x.cpu, 0)); t.mem.push(mem);
  for (const k of ['at', 'cpu', 'mem'] as const) if (t[k].length > keepTotals) t[k].shift();
}

export interface AnalyticsProps {
  stats: docker.Stat[];
  totals: Totals;
  /** This computer's processor cores; none from an older homelab (a phone's own would mislead). */
  cores?: number;
  /** The drive the apps keep their data on: free and total bytes. */
  disk: { free: number; total: number; low?: boolean; filling?: boolean; name?: string; parts?: { kind: string; name: string; bytes: number }[] } | null;
  /** This computer's memory in bytes. */
  ram?: number;
  /** Each app's folder, as the nightly backup measured it. */
  storage: storage.Record | null;
  apps: api.AppStatus[];
  catalog: api.Catalog | null;
  /** The apps stopped on purpose, homelab's own rests with what they gave back. */
  stopped?: Record<string, stopped.Stop>;
  icons?: Record<string, string>;
  page: (a: api.AppStatus) => void;
  /** The watchdog's word that memory is nearly full, with the biggest apps; none while it isn't. */
  pressure?: health.Memory | null;
  /** The machine's memory in use, as its own monitor says (Activity Monitor), in bytes; none where it can't be told. */
  memUsed?: number;
  /** What the homelab itself takes of the memory (its engine, Jellyfin, the app, its jobs), where the computer can tell. */
  homelab?: Footprint;
  /** The machine's processor in use, 0 to 100, as its own monitor says (every process, not the apps' alone). */
  cpuUsed?: number;
  /** Stops an app by its id: Stop beside each of the biggest. */
  stop?: (id: string) => void;
  /** Stops these apps, one after another, with Undo after; none on a device that only looks. */
  stopApps?: (apps: api.AppStatus[]) => void;
  /** What an app is doing until Status confirms it: Stopping…, or that it didn't. */
  pending?: Record<string, Pending>;
  /** Lets an app sleep while nobody uses it, or keeps it running; none on a device that only looks. */
  sleep?: (a: api.AppStatus, on: boolean) => Promise<void>;
  /** Every drive the homelab uses, for Drives' own screen; none in a browser until it asks. */
  disks?: app.Disk[];
  /** Opens one of the three screens of its own: a card's click. */
  open?: (part: PartKey | 'month') => void;
}

/** Memory as Docker sets it, in binary units: 2.1 GB, 900 MB. */
const memText = (n: number) => (n >= 2 ** 30 ? `${(n / 2 ** 30).toFixed(1)} GB` : `${Math.round(n / 2 ** 20)} MB`);

/** Memory nearly full: how much of what Docker has, since when, and the biggest apps, each with Stop. */
export function Pressure({ m, stop }: { m: health.Memory; stop?: (id: string) => void }) {
  const share = m.total ? Math.round((m.used / m.total) * 100) : 0;
  return (
    <Card kind="antpressure" id="memoryPressure" role="status">
      <div class="anthead"><h2 class="bad">Memory nearly full</h2><span class="muted">{m.since ? `since ${ago(m.since)}` : ''}</span></div>
      <p class="muted">{share}% of {memText(m.total)}</p>
      <Rows>
        {(m.biggest || []).map((a) => (
          <Row key={a.name} dot="warn" title={a.name} end={<>
            <span class="muted">{memText(a.bytes)}</span>
            {a.id && stop && <button class="small memstop" aria-label={`Stop ${a.name}`} onClick={() => stop(a.id!)}>Stop</button>}
          </>} />
        ))}
      </Rows>
    </Card>
  );
}

/** A drive's or a folder's size in 1024s, as This Mac, the sidebar and the CLI give it. */
export const formatDisk = (b: number): string => diskBytes(Math.max(0, b));

/** The machine's memory as its spec says it, in 1024s: 16 GB, 8 GB. */
export const ramText = (n: number) => { const g = n / 2 ** 30; return `${g >= 10 ? Math.round(g) : g.toFixed(1).replace(/\.0$/, '')} GB`; };
/** The machine's memory in use as Activity Monitor says it, in the same binary units as what it has: 12.5 GB of 16 GB. */
export const usedText = (n: number) => { const g = n / 2 ** 30; return `${g >= 100 ? Math.round(g) : g.toFixed(1)} GB`; };

/** A share of the processor, to a tenth: 0.0%, 1.5%, 12.3%. */
export const cpuText = (n: number) => `${(Math.round(n * 10) / 10).toFixed(1)}%`;
const minutesOf = (t: Totals) => (t.at.length > 1 ? Math.max(1, Math.round((t.at[t.at.length - 1] - t.at[0]) / 60000)) : 0);
const clock = (ms: number) => new Date(ms).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

type ChartKind = 'cpu' | 'mem' | 'net';
/** The scale's step: the smallest round one whose four hold the peak. */
function roundStep(peak: number, kind: ChartKind) {
  const steps = kind === 'net' ? [1, 2.5, 5, 10, 25, 50, 100, 250, 500, 1000, 2500] : kind === 'cpu' ? [2.5, 5, 10, 15, 20, 25] : [0.1, 0.25, 0.5, 1, 2, 3, 4, 5, 8, 10, 15, 20, 30, 40, 80];
  return steps.find((s) => s * 4 >= peak * 1.05) ?? peak / 4;
}

/** A line over time with its area under it, scaled from 0 to past its peak in round steps: three marks on the right, its start, middle and
 * end below it, and the reading under the pointer on hover. */
export function Chart({ values, at, kind, label, mark, unit = 1, when = clock, end = 'Now' }: { values: number[]; at: number[]; kind: ChartKind; label: string; mark: (v: number) => string;
  /** How a time is said, and the last one: the hour and Now, unless it is days. */ when?: (ms: number) => string; end?: string;
  /** What one of the scale's units is in values: a percent of the processor, a GB. */ unit?: number }) {
  const [hover, setHover] = useState(-1);
  const w = 600, h = 110;
  const top = roundStep(Math.max(...values, 0) / unit, kind) * 4 * unit;
  const x = (i: number) => (i / Math.max(1, values.length - 1)) * w, y = (v: number) => h - (v / top) * h;
  const line = values.map((v, i) => `${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(' ');
  const move = (e: MouseEvent) => {
    const r = (e.currentTarget as Element).getBoundingClientRect();
    setHover(Math.max(0, Math.min(values.length - 1, Math.round(((e.clientX - r.left) / Math.max(1, r.width)) * (values.length - 1)))));
  };
  // Its start, middle and Now; a window just opened has all of them in one minute, and says that minute once.
  const ticks = at.length > 1 ? [...new Set([when(at[0]), when(at[Math.floor((at.length - 1) / 2)])])].filter((t) => t !== when(at[at.length - 1])).concat(end || when(at[at.length - 1])) : [];
  return (
    <figure class={'antimeline ' + kind}>
      <figcaption>{label}{hover >= 0 && <span class="antread">{when(at[hover])} · {mark(values[hover])}</span>}</figcaption>
      <div class="antplot">
        <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" role="img" aria-label={`${label}: ${mark(values[values.length - 1])} ${end ? 'now' : 'last'}, ${mark(Math.max(...values))} at most`}
          onMouseMove={move} onMouseLeave={() => setHover(-1)}>
          {[0.25, 0.5, 0.75].map((f) => <line key={f} class="grid" x1="0" x2={w} y1={h * f} y2={h * f} />)}
          <polygon class="area" points={`0,${h} ${line} ${w},${h}`} />
          <polyline class="line" points={line} vector-effect="non-scaling-stroke" />
          {hover >= 0 && <line class="cursor" x1={x(hover)} x2={x(hover)} y1="0" y2={h} vector-effect="non-scaling-stroke" />}
        </svg>
        <span class="antmarks" aria-hidden="true">{[0.75, 0.5, 0.25].map((f) => <span key={f}>{mark(top * f).replace('.0 ', ' ')}</span>)}</span>
      </div>
      {ticks.length > 0 && <div class="antticks" aria-hidden="true">{ticks.map((t) => <span key={t}>{t}</span>)}</div>}
    </figure>
  );
}

/** A bar of how much of something is used: one share, or several side by side. */
function Meter({ parts, label, tone }: { parts: { share: number; kind: string; title?: string }[]; label: string; tone?: string }) {
  return (
    <div class={'antbar antmeter' + (tone ? ' ' + tone : '')} role="img" aria-label={label}>
      {parts.filter((p) => p.share > 0).map((p) => <span key={p.kind} class={p.kind} title={p.title} style={{ width: `${Math.min(100, Math.max(1, p.share))}%` }} />)}
    </div>
  );
}

type SortKey = 'app' | 'mem' | 'cpu' | 'disk';
const sortStore = 'homelab.analyticsSort';
/** The table's order, as last picked in this window (never in .env): Memory, heaviest first, at first. */
function keptSort(): { key: SortKey; down: boolean } {
  try {
    const v = JSON.parse(localStorage.getItem(sortStore) || 'null');
    if (v && ['app', 'mem', 'cpu', 'disk'].includes(v.key)) return { key: v.key, down: !!v.down };
  } catch { /* none kept */ }
  return { key: 'mem', down: true };
}

/** Rows ordered by key, every one with no figure (—) after those with one, whichever way. */
export function sortRows<T>(rows: T[], value: (r: T) => number | string | null, down: boolean): T[] {
  return [...rows].sort((a, b) => {
    const x = value(a), y = value(b);
    if (x === null || y === null) return x === null && y === null ? 0 : x === null ? 1 : -1;
    const c = typeof x === 'string' ? x.localeCompare(String(y)) : x - (y as number);
    return down ? -c : c;
  });
}

/** Each app's disk: its folder in data/appdata and its named volumes, each given to the app it belongs to (a helper's to
 * the app it helps, "immich-pgdata" to Immich), and Immich's photos to Immich. */
export function diskByApp(storage: storage.Record | null, catalog: api.Catalog | null, helpers: Record<string, string>): Record<string, number> {
  const apps = catalog?.apps || [];
  const owner = (name: string) => {
    if (apps.some((a) => a.id === name)) return helpers[name] || name;
    const stem = name.split('-')[0];
    const main = apps.find((a) => a.kind !== 'helper' && a.id.split('-')[0] === stem);
    return main ? main.id : name;
  };
  const out: Record<string, number> = {};
  for (const f of [...(storage?.apps || []), ...(storage?.volumes || [])]) out[owner(f.app)] = (out[owner(f.app)] || 0) + f.bytes;
  const photos = (storage?.photos || []).reduce((s, p) => s + p.bytes, 0);
  if (photos && apps.some((a) => a.id === 'immich-server')) out['immich-server'] = (out['immich-server'] || 0) + photos;
  return out;
}

/** What the samples add up to, the same on Analytics and on each of its own screens. */
export function readings({ stats, cores, storage, apps, catalog, memUsed, cpuUsed, homelab }: Pick<AnalyticsProps, 'stats' | 'cores' | 'storage' | 'apps' | 'catalog' | 'memUsed' | 'cpuUsed' | 'homelab'>) {
  const byId = Object.fromEntries(apps.map((a) => [a.id, a]));
  const info = (id: string) => catalog?.apps.find((a) => a.id === id);
  const nameOf = (id: string) => byId[id]?.name || info(id)?.name || id;
  const mem = memoryByApp(stats, catalog);
  // An app's processor: its own and its helpers', as its memory is counted.
  const helpers = helperOwners(catalog);
  const cpu: Record<string, number> = {};
  for (const s of stats) {
    const id = helpers[s.name] || s.name;
    cpu[id] = (cpu[id] || 0) + s.cpu;
  }
  const disked = diskByApp(storage, catalog, helpers);
  const ids = [...new Set([...Object.keys(mem), ...Object.keys(cpu)])].filter((id) => byId[id] || catalog?.apps.some((a) => a.id === id));
  const totalCpu = stats.reduce((s, x) => s + x.cpu, 0), totalMem = Object.values(mem).reduce((s, n) => s + n, 0);
  // The machine's own figure once it is read and holds the apps' (it always should); the apps' sum before that.
  const inUse = memUsed && memUsed >= totalMem ? memUsed : totalMem;
  // The homelab's own part of it, all that it runs in one figure (the owner, Dec 24), the apps' sum where it can't be told.
  const mine = stats.length ? homelabMemory(homelab, totalMem) : null;
  // Counted with what the computer has compressed, it can come to more than is in use: the bar holds the one in the other.
  const mineShare = Math.min(mine ? mine.total : totalMem, inUse), mineName = mine ? 'Your whole homelab' : 'Apps', mineText = mine ? usedText(mine.total) : formatMem(totalMem);
  const inUseText = inUse === memUsed ? usedText(inUse) : formatMem(inUse);
  // An app's processor as a share of the whole machine, as the card's figure and the chart are.
  const share = (v: number) => (cores ? v / cores : v);
  // The machine's processor, as Activity Monitor says it, the apps' part of it in the bar, as Memory: the apps' alone read
  // 3.6% on a Mac at 61% (the owner, Dec 20). The apps' sum where the machine's can't be told.
  const appsCpu = share(totalCpu);
  const cpuNow = cores && cpuUsed && cpuUsed >= appsCpu ? cpuUsed : appsCpu;
  return { byId, info, nameOf, mem, cpu, disked, ids, totalMem, inUse, inUseText, mine, mineShare, mineName, mineText, share, appsCpu, cpuNow, read: stats.length > 0 };
}

/** What the lines cover: totals keep an hour, so a full hour is the last hour, less is everything since this window opened. */
export const spanOf = (t: Totals) => (minutesOf(t) >= 59 ? 'Last hour' : 'Since launch');

export function Analytics({ open, stats, totals, cores, ram, disk, storage, apps, catalog, icons, page, pressure, stop, memUsed, cpuUsed, homelab }: AnalyticsProps) {
  const [all, setAll] = useState(false);
  const [sort, setSortNow] = useState(keptSort);
  // The header picked stays where it was on the screen as the rows reorder: WebKit has no scroll anchoring, and the
  // page jumped to the middle on a sort (the owner, Dec 19).
  const held = useRef<{ el: Element; top: number } | null>(null);
  useLayoutEffect(() => {
    const h = held.current;
    held.current = null;
    const m = h?.el.closest('main');
    if (!h || !m) return;
    const keep = () => { if (h.el.isConnected) m.scrollTop += h.el.getBoundingClientRect().top - h.top; };
    keep();
    // And once more on the next frame, for a scroll the engine makes after the rows are moved.
    const f = requestAnimationFrame(keep);
    return () => cancelAnimationFrame(f);
  }, [sort]);
  const [cat, setCat] = useState('');
  const [stack, setStack] = useState('');
  const [find, setFind] = useState('');
  const { byId, info, nameOf, mem, cpu, disked, ids, inUse, inUseText, mine, mineShare, mineName, mineText, share, appsCpu, cpuNow } = readings({ stats, cores, storage, apps, catalog, memUsed, cpuUsed, homelab });
  const busiest = [...ids].sort((a, b) => (cpu[b] || 0) - (cpu[a] || 0))[0];
  const heaviest = [...ids].sort((a, b) => (mem[b] || 0) - (mem[a] || 0))[0];
  const read = stats.length > 0;
  const span = spanOf(totals);
  const top = (id: string | undefined, words: string) => id
    ? <span class="antwho">Top app: <span class="antname">{nameOf(id)}</span><span class="antfigs"> · {words}</span></span>
    : <span class="antwho">Not read yet</span>;
  const used = disk && disk.total ? Math.max(0, disk.total - disk.free) : 0;
  const folders = Object.values(disked).reduce((s, n) => s + n, 0) - (storage?.photos || []).reduce((s, p) => s + p.bytes, 0);
  const photos = (storage?.photos || []).reduce((s, p) => s + p.bytes, 0);
  const other = Math.max(0, used - folders - photos);
  const of = (n: number) => (disk?.total ? (n / disk.total) * 100 : 0);
  const diskTone = toneOfDisk(disk);
  // Measured (Settings › Storage): split by every kind, as there; until then Apps, Photos and Other from Home's own reading.
  const segs = diskTone ? [] : segments(disk);
  // The table: by category, stack and name, then in the order picked; the top 10 until Show all, or every match.
  const cats = (catalog?.categories || []).filter((c) => ids.some((id) => info(id)?.category === c.id));
  const stacks = (catalog?.presets || []).filter((p) => p.id.startsWith('stack:') && p.apps.some((a) => ids.includes(a)));
  const q = find.trim().toLowerCase();
  const shown = ids.filter((id) => (!cat || info(id)?.category === cat) && (!stack || stacks.find((s) => s.id === stack)?.apps.includes(id)) && (!q || nameOf(id).toLowerCase().includes(q)));
  const value = (id: string): number | string | null => sort.key === 'app' ? nameOf(id).toLowerCase() : sort.key === 'mem' ? (id in mem ? mem[id] : null) : sort.key === 'cpu' ? (id in cpu ? cpu[id] : null) : disked[id] || null;
  const rows = sortRows(shown, value, sort.key === 'app' ? !sort.down : sort.down);
  const filtered = !!(cat || stack || q);
  const many = !filtered && !all && rows.length > 10;
  const most = Math.max(1, ...ids.map((id) => mem[id] || 0));
  const setSort = (key: SortKey, from?: Element) => {
    if (from) held.current = { el: from, top: from.getBoundingClientRect().top };
    const next = { key, down: sort.key === key ? !sort.down : key !== 'app' };
    setSortNow(next);
    try { localStorage.setItem(sortStore, JSON.stringify(next)); } catch { /* kept for now only */ }
  };
  const head = (key: SortKey, label: string, num = true) => (
    <th class={num ? 'num' : undefined} aria-sort={sort.key === key ? (sort.down ? 'descending' : 'ascending') : 'none'}>
      <button type="button" class="antsort" onClick={(e) => setSort(key, (e.currentTarget as Element).closest('thead') || undefined)}>{label}{sort.key === key ? (sort.down ? ' ↓' : ' ↑') : ''}</button>
    </th>
  );
  const sum = (xs: Record<string, number>) => shown.reduce((s, id) => s + (xs[id] || 0), 0);
  const what = [cats.find((c) => c.id === cat), stacks.find((s) => s.id === stack)].filter(Boolean).map((x) => ('label' in x! ? catLabel(x!.id, x!.label) : (x as api.Preset).name));
  return (
    <div class="antpage">
      <div class="row header"><div><h1>Analytics</h1></div>{open && <button type="button" class="small" id="antMonth" onClick={() => open('month')}>This month</button>}</div>
      <div class="anttiles">
        <Card kind={'anttile' + (open ? ' opens' : '')} id="antCpu">
          <div class="anthead"><h2>{open ? <button type="button" class="antopen" onClick={() => open('cpu')}>Processor</button> : 'Processor'}</h2><span class="muted">{cores ? `${cores} cores` : ''}</span></div>
          <div class="antfig">{read ? <>{cpuText(cpuNow).replace('%', '')}<small>%</small> <span class="muted">{cores ? 'in use' : 'of a core'}</span></> : '—'}</div>
          <div class="antline muted">{read && busiest && cpu[busiest] >= 0.05 ? top(busiest, cpuText(share(cpu[busiest]))) : read ? <span class="antwho">Every app idle</span> : top(undefined, '')}</div>
          <div class="antfoot">{read ? <Meter label={`${cpuText(cpuNow)} in use`} parts={[
            { share: appsCpu, kind: 'cpu', title: `Apps · ${cpuText(appsCpu)}` },
            { share: cpuNow - appsCpu, kind: 'other', title: `Everything else · ${cpuText(cpuNow - appsCpu)}` }]} /> : <span class="antempty" />}</div>
        </Card>
        <Card kind={'anttile' + (open ? ' opens' : '')} id="antMem">
          <div class="anthead"><h2>{open ? <button type="button" class="antopen" onClick={() => open('mem')}>Memory</button> : 'Memory'}</h2><span class="muted">{ram ? ramText(ram) : ''}</span></div>
          {/* The machine's memory in use, as Activity Monitor says it, the apps' part of it in the bar: the apps' sum alone
              read 1.6 GB of 16 GB on a Mac using 12.5 GB (the owner, Dec 19). */}
          <div class="antfig">{read ? <>{inUseText.replace(/ (\w+)$/, '')}<small>{inUseText.replace(/^[^ ]+/, '')}</small> <span class="muted">in use</span></> : '—'}</div>
          <div class="antline muted">{mine ? <span class="antwho" id="antMine">{mineName}<span class="antfigs"> · {mineText}</span></span> : read && heaviest ? top(heaviest, formatMem(mem[heaviest] || 0)) : top(undefined, '')}</div>
          <div class="antfoot">{read && ram ? <Meter label={`${Math.round((inUse / ram) * 100)}% of memory in use`} parts={[
            { share: (mineShare / ram) * 100, kind: 'mem', title: `${mineName} · ${mineText}` },
            { share: ((inUse - mineShare) / ram) * 100, kind: 'other', title: `Everything else · ${mine ? usedText(inUse - mineShare) : formatMem(inUse - mineShare)}` }]} /> : <span class="antempty" />}</div>
        </Card>
        <Card kind={'anttile' + (open ? ' opens' : '')} id="antDisk">
          <div class="anthead"><h2>{open ? <button type="button" class="antopen" onClick={() => open('disk')}>Drives</button> : 'Drives'}</h2><span class="muted">{disk?.total ? formatDisk(disk.total) : ''}</span></div>
          <div class={'antfig' + (diskTone ? ' ' + diskTone : '')}>{disk ? <>{formatDisk(disk.free).replace(/ (\w+)$/, '')}<small>{formatDisk(disk.free).replace(/^[^ ]+/, '')}</small> <span class="muted">free</span></> : '—'}</div>
          <div class="antline muted"><span class="antwho">{diskTone ? <span class={diskTone + ' diskfull'}>{diskWord(disk)}</span> : null}
            {disk && segs.length ? <StorageLegend segs={segs} /> : disk ? <span class={'antlegend' + (diskTone ? ' ' + diskTone : '')}>{[['apps', 'Apps', folders], ['photos', 'Photos', photos], ['other', 'Other', other]].filter(([, , n]) => (n as number) > 0).map(([k, l, n]) => <span key={k as string} class={'key ' + k} title={formatDisk(n as number)}>{l}</span>)}</span> : 'Not read yet'}</span></div>
          <div class="antfoot">{disk?.total && segs.length ? <StorageParts thin total={disk.total} free={disk.free} segs={segs} label={`${Math.round(of(used))}% used`} /> : disk?.total ? <Meter tone={diskTone} label={`${Math.round(of(used))}% used`} parts={[
            { share: of(Math.max(0, folders)), kind: 'apps', title: `Apps · ${formatDisk(Math.max(0, folders))}` }, { share: of(photos), kind: 'photos', title: `Photos · ${formatDisk(photos)}` }, { share: of(other), kind: 'other', title: `Other · ${formatDisk(other)}` }]} /> : <span class="antempty" />}</div>
        </Card>
      </div>
      {pressure && pressure.total > 0 && <Pressure m={pressure} stop={stop} />}
      {totals.cpu.length > 2 && <Card kind="antweek" id="antTime">
        <div class="anthead"><h2>{span}</h2><span class="muted" /></div>
        <Chart values={totals.cpu} at={totals.at} kind="cpu" label="Processor" unit={cores || 1} mark={(v) => `${Math.round(cores ? v / cores : v)}%`} />
        <Chart values={totals.mem} at={totals.at} kind="mem" label="Memory" unit={1e9} mark={(v) => formatMem(v)} />
      </Card>}
      {byId['speedtest-tracker'] && <InternetCard open={() => page(byId['speedtest-tracker'])} />}
      <Card kind="antapps" id="antApps">
        <div class="anthead">
          <h2>Apps</h2>
          <span class="antfilters">
            {cats.length > 1 && <select id="antCat" aria-label="Category" value={cat} onChange={(e) => setCat((e.target as HTMLSelectElement).value)}>
              <option value="">Category</option>{cats.map((c) => <option key={c.id} value={c.id}>{catLabel(c.id, c.label)}</option>)}
            </select>}
            {stacks.length > 0 && <select id="antStack" aria-label="Stack" value={stack} onChange={(e) => setStack((e.target as HTMLSelectElement).value)}>
              <option value="">Stack</option>{stacks.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
            </select>}
            {read && <input type="search" id="antFind" placeholder="Search" aria-label="Search apps" value={find} onInput={(e) => setFind((e.target as HTMLInputElement).value)} />}
          </span>
        </div>
        {filtered && <p class="antsub muted" id="antSubtotal">{[...what, `${shown.length} ${shown.length === 1 ? 'app' : 'apps'}`, formatMem(sum(mem)), sum(disked) ? formatDisk(sum(disked)) : ''].filter(Boolean).join(' · ')}</p>}
        {rows.length ? <table class="anttable">
          <thead><tr>{head('app', 'App', false)}{head('mem', 'Memory')}{head('cpu', 'CPU')}{head('disk', 'Disk')}<th class="go"><span class="sr">Open</span></th></tr></thead>
          <tbody>
            {(many ? rows.slice(0, 10) : rows).map((id) => (
              <tr key={id} class={byId[id] ? 'topage' : undefined} data-app={id} onClick={byId[id] ? () => page(byId[id]) : undefined}>
                <td><span class="antapp"><AppMark id={id} name={nameOf(id)} icon={icons?.[id] || ''} small /><span class="antappname">{nameOf(id)}</span></span></td>
                <td class="num"><span class="antmem"><span class="antbar"><span style={{ width: `${mem[id] ? Math.max(2, Math.round((mem[id] / most) * 100)) : 0}%` }} /></span><span class="antmemfig">{id in mem ? formatMem(mem[id]) : '—'}</span></span></td>
                <td class="num">{id in cpu ? cpuText(share(cpu[id])) : '—'}</td>
                <td class="num">{disked[id] ? formatDisk(disked[id]) : '—'}</td>
                <td class="go">{byId[id] && <button type="button" class="iconbtn" aria-label={`Open ${nameOf(id)}`} onClick={(e) => { e.stopPropagation(); page(byId[id]); }}>›</button>}</td>
              </tr>
            ))}
          </tbody>
        </table> : <p class="muted antwait">{read ? 'No match' : 'Not read yet'}</p>}
        {!filtered && rows.length > 10 && <button type="button" class="linkbtn antall" onClick={() => setAll(!all)}>{all ? 'Show top 10' : 'Show all'}</button>}
      </Card>
    </div>
  );
}

export const mountAnalytics = (el: Element, props: (AnalyticsProps & { part?: PartKey }) | null) => render(props && (props.part ? <AnalyticsPart key={props.part} {...props} part={props.part} /> : <Analytics {...props} />), el);
