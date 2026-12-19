import { render } from '../parts/guard';
import { purgeableWords } from '../format';
import { diskTone, diskWord } from '../parts/diskState';

/** One disk as a storage bar, as in System Settings: its name and what is free, the used part filled (yellow when getting
 * full, red when nearly full: diskState), and what lives on it. Why it is full, and what could be freed, on hover. */
function DiskBar({ d }: { d: app.Disk }) {
  const used = d.total ? Math.min(100, Math.max(1, Math.round(100 * (1 - d.free / d.total)))) : 0;
  const tone = diskTone(d);
  return (
    <div class={'disk' + (tone ? ' ' + tone : '')} title={[d.hint, purgeableWords(d.purgeable)].filter(Boolean).join('. ')}>
      <div class="dhead"><strong>{d.name || 'Internal disk'}</strong><span class={tone || 'muted'}>{[diskWord(d), d.space.replace(/\s*\(\d+%\)$/, '')].filter(Boolean).join(' · ')}</span></div>
      {!!d.total && <div class="storagebar" role="meter" aria-valuenow={used} aria-valuemin={0} aria-valuemax={100} aria-label={`${used}% used`}><span style={`width:${used}%`} /></div>}
      <div class="muted small">{d.label}</div>
    </div>
  );
}

/** Settings › Storage: the disks the homelab uses, over its storage settings (they were on This Mac's page, the Settings handoff). */
export function Disks({ disks }: { disks: app.Disk[] }) {
  if (!disks.length) return null;
  return (
    <section class="setgroup"><div class="setbox"><div id="diskSpace" class="disks">{disks.map((d) => <DiskBar key={d.label + d.name} d={d} />)}</div></div></section>
  );
}

export const mountDisks = (el: Element, disks: app.Disk[]) => render(<Disks disks={disks} />, el);
