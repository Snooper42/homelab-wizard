// Analytics' own screens (the owner, Dec 24): Processor, Memory and Drives, each in full. Live only: what is used now and
// since the window opened, never a month's history (docs/Known Issues.md, decided).
import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { go } from '../core';
import { Switch } from '../page/controls';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { Rows } from '../parts/Row';
import { diskTone, diskWord } from '../parts/diskState';
import { segments, StorageLegend, StorageParts } from '../parts/storage';
import { Chart, cpuText, formatDisk, Pressure, ramText, readings, spanOf, type AnalyticsProps } from './Analytics';
import { givenBack, heldText } from './memory';
import { Running } from './Running';

export type PartKey = 'cpu' | 'mem' | 'disk';
export const partNames: Record<PartKey, string> = { cpu: 'Processor', mem: 'Memory', disk: 'Drives' };

interface Share { kind: string; name: string; part: number; text: string }

/** What is used, split in named parts, its free part the bar's own ground. */
function Split({ parts, label }: { parts: Share[]; label: string }) {
  return (
    <>
      <div class="antbar antmeter antsplit" role="img" aria-label={label}>{parts.filter((p) => p.part > 0 && p.kind !== 'free').map((p) => <span key={p.kind} class={p.kind} style={{ width: `${Math.min(100, Math.max(1, p.part))}%` }} />)}</div>
      <ul class="antkeys">{parts.map((p) => <li key={p.kind}><i class={p.kind} aria-hidden="true" />{p.name}<strong>{p.text}</strong></li>)}</ul>
    </>
  );
}

const Figure = ({ n, unit, words, tone }: { n: string; unit?: string; words: string; tone?: string }) => <div class={'antfig' + (tone ? ' ' + tone : '')}>{n}{unit && <small>{unit}</small>} <span class="muted">{words}</span></div>;
const figure = (text: string) => { const [n, ...unit] = text.split(' '); return { n, unit: unit.length ? ' ' + unit.join(' ') : '' }; };

/** The apps by what they use of this, heaviest first; the ones using none of it are left out. */
function Heaviest({ p, use, text, title }: { p: AnalyticsProps; use: Record<string, number>; text: (n: number) => string; title: string }) {
  const [all, setAll] = useState(false);
  const { ids, nameOf, byId } = readings(p);
  const list = ids.filter((id) => use[id] > 0 && !/^0(\.0)?\D/.test(text(use[id]))).sort((a, b) => use[b] - use[a]);
  const most = use[list[0]] || 1;
  return (
    <Card kind="antapps" id="antHeaviest">
      <div class="anthead"><h2>{title}</h2></div>
      {list.length ? <ul class="antlist">{(all ? list : list.slice(0, 10)).map((id) => {
        const row = <><AppMark id={id} name={nameOf(id)} icon={p.icons?.[id] || ''} small /><span class="antappname">{nameOf(id)}</span><span class="antbar" aria-hidden="true"><span style={{ width: `${Math.max(2, Math.round((use[id] / most) * 100))}%` }} /></span><span class="antuse">{text(use[id])}</span></>;
        return <li key={id} data-app={id}>{byId[id] ? <button type="button" class="antrow" aria-label={`${nameOf(id)}, ${text(use[id])}`} onClick={() => p.page(byId[id])}>{row}</button> : <span class="antrow">{row}</span>}</li>;
      })}</ul> : <p class="muted antwait">{p.stats.length ? 'Every app idle' : 'Not read yet'}</p>}
      {list.length > 10 && <button type="button" class="linkbtn antall" onClick={() => setAll(!all)}>{all ? 'Show top 10' : 'Show all'}</button>}
    </Card>
  );
}

const Page = ({ part, children }: { part: PartKey; children: ComponentChildren }) => <div class={'antpage antpart ' + part}><div class="row header"><div><h1>{partNames[part]}</h1></div></div>{children}</div>;

function Processor(p: AnalyticsProps) {
  const r = readings(p), { cores, totals } = p;
  return (
    <Page part="cpu">
      <Card kind="anthero" id="antNow">
        <div class="anthead"><h2>Now</h2><span class="muted">{cores ? `${cores} cores` : ''}</span></div>
        {r.read ? <><Figure n={cpuText(r.cpuNow).replace('%', '')} unit="%" words={cores ? 'in use' : 'of a core'} />
          {!!cores && <Split label={`${cpuText(r.cpuNow)} in use`} parts={[{ kind: 'cpu', name: 'Apps', part: r.appsCpu, text: cpuText(r.appsCpu) },
            ...(r.cpuNow > r.appsCpu ? [{ kind: 'other', name: 'Everything else', part: r.cpuNow - r.appsCpu, text: cpuText(r.cpuNow - r.appsCpu) }] : []),
            { kind: 'free', name: 'Free', part: 100 - r.cpuNow, text: cpuText(Math.max(0, 100 - r.cpuNow)) }]} />}</> : <div class="antfig">—</div>}
      </Card>
      {totals.cpu.length > 2 && <Card kind="antweek" id="antTime"><Chart values={totals.cpu} at={totals.at} kind="cpu" unit={1 / (r.share(1) || 1)} label={`Your apps, ${spanOf(totals).toLowerCase()}`} mark={(v) => `${Math.round(r.share(v))}%`} /></Card>}
      <Heaviest p={p} title="Busiest apps" use={r.cpu} text={(n) => cpuText(r.share(n))} />
    </Page>
  );
}

function Memory(p: AnalyticsProps) {
  const r = readings(p), { ram, totals } = p, f = figure(heldText(r.inUse));
  const of = (n: number) => (ram ? (n / ram) * 100 : 0);
  return (
    <Page part="mem">
      {p.pressure && p.pressure.total > 0 && <Pressure m={p.pressure} stop={p.stop} />}
      <Card kind="anthero" id="antNow">
        <div class="anthead"><h2>Now</h2><span class="muted">{ram ? ramText(ram) : ''}</span></div>
        {r.read ? <><Figure n={f.n} unit={f.unit} words="in use" />
          {!!ram && <Split label={`${Math.round(of(r.inUse))}% of memory in use`} parts={[{ kind: 'mem', name: r.mineName, part: of(r.mineShare), text: heldText(r.mine ? r.mine.total : r.totalMem) },
            ...(r.inUse > r.mineShare ? [{ kind: 'other', name: 'Everything else', part: of(r.inUse - r.mineShare), text: heldText(r.inUse - r.mineShare) }] : []),
            { kind: 'free', name: 'Free', part: of(ram - r.inUse), text: heldText(Math.max(0, ram - r.inUse)) }]} />}</> : <div class="antfig">—</div>}
      </Card>
      {r.mine && <Card kind="antapps" id="antMineParts">
        <div class="anthead"><h2>Your whole homelab</h2><span class="muted">{heldText(r.mine.total)}</span></div>
        <ul class="antlist">{r.mine.parts.map((x) => <li key={x.kind + x.name}><span class="antrow"><span class="antappname">{x.name}</span><span class="antbar" aria-hidden="true"><span style={{ width: `${Math.max(2, Math.round((x.bytes / r.mine!.parts[0].bytes) * 100))}%` }} /></span><span class="antuse">{heldText(x.bytes)}</span></span></li>)}</ul>
        {r.mine.unread.length > 0 && <p class="antsub muted" id="antUnread">Not read: {r.mine.unread.join(', ')}</p>}
      </Card>}
      {totals.mem.length > 2 && <Card kind="antweek" id="antTime"><Chart values={totals.mem} at={totals.at} kind="mem" unit={2 ** 30} label={`Your apps, ${spanOf(totals).toLowerCase()}`} mark={(v) => heldText(v).replace(/\.?0+ GB$/, ' GB')} /></Card>}
      <Running p={p} />
      <Resting p={p} />
      <Sleep p={p} />
    </Page>
  );
}

/** The apps homelab has put to rest, and the memory each gave back. */
function Resting({ p }: { p: AnalyticsProps }) {
  const { byId, nameOf } = readings(p), back = givenBack(p.stopped, p.catalog);
  const ids = Object.keys(back).filter((id) => byId[id]?.state === 'stopped').sort((a, b) => back[b] - back[a] || nameOf(a).localeCompare(nameOf(b)));
  if (!ids.length) return null;
  const sum = ids.reduce((n, id) => n + back[id], 0), most = back[ids[0]];
  return (
    <Card kind="antapps" id="antResting">
      <div class="anthead"><h2>Resting now</h2><span class="muted">{heldText(sum)} given back</span></div>
      <ul class="antlist">{ids.map((id) => (
        <li key={id} data-app={id}><button type="button" class="antrow" aria-label={`${nameOf(id)}, ${heldText(back[id])} given back`} onClick={() => p.page(byId[id])}>
          <AppMark id={id} name={nameOf(id)} icon={p.icons?.[id] || ''} small /><span class="antappname">{nameOf(id)}</span>
          <span class="antbar" aria-hidden="true"><span style={{ width: `${Math.max(2, Math.round((back[id] / most) * 100))}%` }} /></span><span class="antuse">{heldText(back[id])}</span></button></li>
      ))}</ul>
    </Card>
  );
}

/** The apps that may sleep while nobody uses them, each with its switch: the memory they give back is theirs above. */
function Sleep({ p }: { p: AnalyticsProps }) {
  const [now, setNow] = useState<Record<string, boolean>>({});
  const apps = p.apps.filter((a) => a.maySleep && ['running', 'stopped'].includes(a.state));
  if (!apps.length || !p.sleep) return null;
  const set = async (a: api.AppStatus, on: boolean) => {
    setNow((n) => ({ ...n, [a.id]: on }));
    await p.sleep!(a, on);
    setNow(({ [a.id]: _, ...rest }) => rest);
  };
  return (
    <Card kind="alerts pagecard antsleep" id="antSleep">
      <div class="anthead"><h2>Sleep when not used</h2><span class="muted">Opening one wakes it</span></div>
      <Rows>{apps.map((a) => <Switch key={a.id} label={a.name} sub={a.asleep ? 'Asleep' : undefined} on={now[a.id] ?? !!a.sleeps} disabled={a.id in now} set={(on) => { void set(a, on); }} />)}</Rows>
    </Card>
  );
}

/** When a drive is full at the rate it has been filling: "Full in about 3 weeks". */
export function fullWords(days: number | undefined): string {
  if (!days) return '';
  if (days <= 1) return 'Full in about a day';
  if (days < 21) return `Full in about ${days} days`;
  if (days < 60) return `Full in about ${Math.round(days / 7)} weeks`;
  return days < 700 ? `Full in about ${Math.round(days / 30)} months` : '';
}

function Drive({ d }: { d: app.Disk }) {
  const tone = diskTone(d), segs = segments(d), f = figure(formatDisk(d.free)), used = Math.max(0, d.total - d.free);
  const full = fullWords(d.fullIn);
  return (
    <Card kind="anthero antdrive">
      <div class="anthead"><h2>{d.name || 'Internal disk'}</h2><span class="muted">{formatDisk(d.total)}</span></div>
      <Figure n={f.n} unit={f.unit} words="free" tone={tone} />
      {(tone || full) && <p class="antline"><span class={tone || 'muted'}>{[tone && diskWord(d), full].filter(Boolean).join(' · ')}</span></p>}
      {segs.length ? <><StorageParts total={d.total} free={d.free} segs={segs} label={`${Math.round((used / d.total) * 100)}% used`} /><StorageLegend segs={segs} sizes /></>
        : <Split label={`${Math.round((used / d.total) * 100)}% used`} parts={[{ kind: 'other', name: 'Used', part: (used / d.total) * 100, text: formatDisk(used) }, { kind: 'free', name: 'Free', part: 0, text: formatDisk(d.free) }]} />}
    </Card>
  );
}

function Drives(p: AnalyticsProps) {
  const [disks, setDisks] = useState<app.Disk[] | null>(p.disks?.length ? p.disks : null);
  useEffect(() => {
    let here = true;
    // The Mac app's are the ones Setup read; a browser asks for them.
    if (!p.disks?.length) void Promise.resolve(go().Disks?.()).then((l) => { if (here && l) setDisks(l); }).catch(() => { /* Analytics' one drive stays */ });
    return () => { here = false; };
  }, []);
  const one = p.disk && p.disk.total ? [{ label: '', space: '', low: !!p.disk.low, filling: p.disk.filling, free: p.disk.free, total: p.disk.total, name: p.disk.name } as app.Disk] : [];
  const list = (p.disks?.length ? p.disks : disks) || one;
  return (
    <Page part="disk">
      <div class={'antdrives' + (list.length > 1 ? ' two' : '')}>{list.filter((d) => d.total).map((d) => <Drive key={d.name || 'internal'} d={d} />)}</div>
      <Heaviest p={p} title="Biggest apps" use={readings(p).disked} text={formatDisk} />
    </Page>
  );
}

export function AnalyticsPart({ part, ...p }: AnalyticsProps & { part: PartKey }) {
  return part === 'cpu' ? <Processor {...p} /> : part === 'mem' ? <Memory {...p} /> : <Drives {...p} />;
}
