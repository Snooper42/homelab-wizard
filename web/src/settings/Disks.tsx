import { useEffect, useRef, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { diskBytes, purgeableWords } from '../format';
import { diskTone, diskWord } from '../parts/diskState';
import { segments, StorageLegend, StorageParts } from '../parts/storage';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { errorText } from '../core';
import { hostOnlyWords, hostSystem } from '../mirror';
import type { DriveRow } from '../tidy/Space';

/** Where a drive's own Trash is emptied: macOS lets no other app do it. */
const bin = hostSystem === 'mac' ? 'empty it in Finder' : hostSystem === 'windows' ? 'empty it in File Explorer' : 'empty it in your file manager';

/** One disk as a storage bar, as in System Settings: its name and what is free, the used part split by what takes it
 * (Movies, Photos, Apps…) with a legend; one fill until it is first measured. Every disk is drawn the same way: one
 * getting full (yellow) or nearly full (red: diskState) says so in its words alone (the owner, Dec 22). What lives on
 * it, why it is full and what could be freed, on hover. */
function DiskBar({ d, rows, empty }: { d: app.Disk; rows: DriveRow[]; empty?: () => void }) {
  const used = d.total ? Math.min(100, Math.max(1, Math.round(100 * (1 - d.free / d.total)))) : 0;
  const tone = diskTone(d);
  const segs = segments(d);
  // As the iPad's and the Mac's own Storage draw it (the owner, Dec 20: "tighter, like this"): what's used of what, the
  // kinds side by side, what's free written in its part, the legend names only (sizes on hover).
  const split = !!d.total && segs.length > 0;
  const free = split && d.free / d.total < 0.12;
  return (
    <div class={'disk' + (tone ? ' ' + tone : '')} title={[d.hint, purgeableWords(d.purgeable)].filter(Boolean).join('. ')}>
      <div class="dhead"><strong>{d.name || 'Internal disk'}</strong><span class="muted">{tone && <><span class={tone}>{diskWord(d)}</span>{' · '}</>}{split
        ? `${diskBytes(d.total - d.free)} of ${diskBytes(d.total)} used${free ? ` · ${diskBytes(d.free)} free` : ''}`
        : d.space.replace(/\s*\(\d+%\)$/, '')}</span></div>
      {!!d.total && (split
        ? <StorageParts total={d.total} free={d.free} segs={segs} label={`${used}% used`} showFree />
        : <div class="storagebar" role="meter" aria-valuenow={used} aria-valuemin={0} aria-valuemax={100} aria-label={`${used}% used`}><span style={`width:${used}%`} /></div>)}
      {segs.length
        ? <StorageLegend segs={segs} />
        : <div class="muted small">{d.label}</div>}
      {!!(d.held?.length || rows.length) && <Rows kind="heldlist">{d.held?.map((h) => h.library
        ? <Row key="library" title="Library’s trash" sub={`${diskBytes(h.bytes)} · empties itself within a week`}
          end={empty ? <button type="button" class="small" aria-label={`Empty Library’s trash on ${d.name}`} onClick={empty}>Empty…</button> : <span class="muted small">{hostOnlyWords}</span>} />
        : <Row key="own" title="Trash" sub={`${diskBytes(h.bytes)} · ${bin}`} />)}
        {rows.map((r) => <Row key={r.title} title={r.title} sub={`${diskBytes(r.bytes)} · ${r.sub}`}
          end={r.run && <button type="button" class="small" aria-label={`${r.label} ${r.title}`} onClick={r.run}>{r.label}</button>} />)}</Rows>}
    </div>
  );
}

export interface DisksProps {
  disks: app.Disk[];
  /** Measures the folders now and gives the disks back (Measure now); none on a phone or a paired computer. */
  measure?: () => Promise<app.Disk[]>;
  /** Empties Library's trash on a drive; only at the homelab's computer. */
  empty?: (d: app.Disk) => Promise<unknown>;
  /** Sonarr's recycle bin and the TV that could be links, as Library's To do has them; only at the homelab's computer. */
  space?: DriveRow[];
}

/** The disk a row is under: the one its folder is on. Downloads with no folder of its own set is with the media. */
const under = (d: app.Disk, all: app.Disk[], r: DriveRow) => {
  const on = (f: string) => all.find((x) => x.keeps?.includes(f));
  return d === (on(r.folder) || on('media'));
};

/** Settings › Storage: the disks the homelab uses, over its storage settings (they were on This Mac's page, the Settings handoff). */
export function Disks({ disks, measure, empty, space = [] }: DisksProps) {
  const [shown, setShown] = useState<app.Disk[] | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setShown(null), [disks]); // the machine read again: its disks, not the last Measure now's
  const [asked, setAsked] = useState<app.Disk | null>(null);
  const [emptying, setEmptying] = useState(false);
  const [why, setWhy] = useState('');
  useEffect(() => { const el = document.getElementById('trashSheet'); if (el) el.hidden = !asked; }, [asked]);
  const list = shown || disks;
  const now = async () => {
    setBusy(true);
    try { setShown(await measure!()); } catch { /* the error is shown by the caller */ } finally { setBusy(false); }
  };
  const go = async () => {
    setEmptying(true); setWhy('');
    try { await empty!(asked!); setAsked(null); } catch (e) { setWhy(errorText(e)); } finally { setEmptying(false); }
  };
  // Emptied: what the bar says of Downloads is measured again.
  const binned = space.find((r) => r.folder === 'downloads')?.bytes || 0, before = useRef(0);
  useEffect(() => { if (before.current && !binned && measure) void now(); before.current = binned; }, [binned]);
  if (!list.length) return null;
  const holds = asked?.held?.find((h) => h.library)?.bytes || 0;
  return (<>
    <section class="setgroup">
      {measure && <div class="disksbar"><button class="small" id="measureNow" disabled={busy} onClick={now}>{busy ? 'Measuring…' : 'Measure now'}</button></div>}
      <div class="setbox"><div id="diskSpace" class="disks">{list.map((d) => <DiskBar key={d.label + d.name} d={d} rows={space.filter((r) => under(d, list, r))} empty={empty && d.name ? () => { setWhy(''); setAsked(d); } : undefined} />)}</div></div>
    </section>
    <Sheet id="trashSheet" titleId="trashTitle">
      <h2 id="trashTitle">{asked && `Empty Library’s trash on ${asked.name}?`}</h2>
      <p class="lead">{asked && `${diskBytes(holds)} that Library replaced or threw away, deleted for good. Undo can’t bring it back. Your libraries stay as they are.`}</p>
      {why && <p class="bad" role="alert">{why}</p>}
      <div class="actions"><button type="button" class="small" disabled={emptying} onClick={() => setAsked(null)}>Cancel</button><button type="button" class="btn danger" id="trashGo" disabled={emptying} onClick={go}>{emptying ? 'Emptying…' : 'Empty it'}</button></div>
    </Sheet>
  </>);
}

export const mountDisks = (el: Element, props: DisksProps) => render(<Disks {...props} />, el);
