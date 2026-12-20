import { useEffect, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { diskBytes, purgeableWords } from '../format';
import { diskTone, diskWord } from '../parts/diskState';
import { segments, StorageLegend, StorageParts } from '../parts/storage';

/** One disk as a storage bar, as in System Settings: its name and what is free, the used part split by what takes it
 * (Movies, Photos, Apps…) with a legend; one fill until it is first measured, or while it is getting full (yellow) or
 * nearly full (red: diskState). What lives on it, why it is full and what could be freed, on hover. */
function DiskBar({ d }: { d: app.Disk }) {
  const used = d.total ? Math.min(100, Math.max(1, Math.round(100 * (1 - d.free / d.total)))) : 0;
  const tone = diskTone(d);
  const segs = segments(d);
  // As the iPad's and the Mac's own Storage draw it (the owner, Dec 20: "tighter, like this"): what's used of what, the
  // kinds side by side, what's free written in its part, the legend names only (sizes on hover).
  const split = !!d.total && segs.length > 0 && !tone;
  return (
    <div class={'disk' + (tone ? ' ' + tone : '')} title={[d.hint, purgeableWords(d.purgeable)].filter(Boolean).join('. ')}>
      <div class="dhead"><strong>{d.name || 'Internal disk'}</strong><span class={tone || 'muted'}>{split
        ? `${diskBytes(d.total - d.free)} of ${diskBytes(d.total)} used${d.free / d.total < 0.12 ? ` · ${diskBytes(d.free)} free` : ''}`
        : [diskWord(d), d.space.replace(/\s*\(\d+%\)$/, '')].filter(Boolean).join(' · ')}</span></div>
      {/* Getting full or nearly full keeps its one yellow or red fill, the legend still saying what takes it. */}
      {!!d.total && (split
        ? <StorageParts total={d.total} free={d.free} segs={segs} label={`${used}% used`} showFree />
        : <div class="storagebar" role="meter" aria-valuenow={used} aria-valuemin={0} aria-valuemax={100} aria-label={`${used}% used`}><span style={`width:${used}%`} /></div>)}
      {segs.length
        ? <StorageLegend segs={segs} />
        : <div class="muted small">{d.label}</div>}
    </div>
  );
}

export interface DisksProps {
  disks: app.Disk[];
  /** Measures the folders now and gives the disks back (Measure now); none on a phone or a paired computer. */
  measure?: () => Promise<app.Disk[]>;
}

/** Settings › Storage: the disks the homelab uses, over its storage settings (they were on This Mac's page, the Settings handoff). */
export function Disks({ disks, measure }: DisksProps) {
  const [shown, setShown] = useState<app.Disk[] | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setShown(null), [disks]); // the machine read again: its disks, not the last Measure now's
  const list = shown || disks;
  if (!list.length) return null;
  const now = async () => {
    setBusy(true);
    try { setShown(await measure!()); } catch { /* the error is shown by the caller */ } finally { setBusy(false); }
  };
  return (
    <section class="setgroup">
      {measure && <div class="disksbar"><button class="small" id="measureNow" disabled={busy} onClick={now}>{busy ? 'Measuring…' : 'Measure now'}</button></div>}
      <div class="setbox"><div id="diskSpace" class="disks">{list.map((d) => <DiskBar key={d.label + d.name} d={d} />)}</div></div>
    </section>
  );
}

export const mountDisks = (el: Element, disks: app.Disk[], measure?: () => Promise<app.Disk[]>) => render(<Disks disks={disks} measure={measure} />, el);
