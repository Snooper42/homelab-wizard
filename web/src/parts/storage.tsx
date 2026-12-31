import { diskBytes } from '../format';
import { hostSystem } from '../mirror';

const systemAndOther = { mac: 'macOS and other', windows: 'Windows and other', linux: 'System and other' }[hostSystem];

/** Each kind's colour from the categorical palette (style.css .c1–.c8); what isn't measured is grey. */
export const colour: Record<string, string> = { apps: 'c1', movies: 'c2', photos: 'c3', books: 'c4', backups: 'c5', downloads: 'c6', tv: 'c7', music: 'c8', trash: 'trash',
  // Library's own kinds (its drive bar): never shown beside apps, photos or backups.
  audiobooks: 'c3', comics: 'c5' };

export interface Segment { kind: string; name: string; bytes: number }

/** What takes a disk, as every storage bar draws it (Settings, Home, Analytics): the measured kinds (scaled down if
 * they add up to more than is used, as a folder measured before files were removed can), then the rest as Other. */
export function segments(d: { total: number; free: number; name?: string; parts?: { kind: string; name: string; bytes: number }[] } | null | undefined): Segment[] {
  if (!d) return [];
  const used = Math.max(0, d.total - d.free);
  const parts = d.parts || [];
  if (!used || !parts.length) return [];
  const sum = parts.reduce((s, p) => s + p.bytes, 0);
  const scale = sum > used ? used / sum : 1;
  const out: Segment[] = parts.map((p) => ({ kind: p.kind, name: p.name, bytes: p.bytes * scale }));
  const rest = used - sum * scale;
  if (rest >= d.total * 0.005) out.push({ kind: 'other', name: d.name ? 'Other' : systemAndOther, bytes: rest });
  return out;
}

/** The kinds' names with their colours, sizes on hover (or beside each name, with `sizes`). */
export function StorageLegend({ segs, sizes }: { segs: Segment[]; sizes?: boolean }) {
  return <ul class="dlegend">{segs.map((s) => <li key={s.kind} title={diskBytes(s.bytes)}><i class={'dot ' + (colour[s.kind] || 'other')} /><span class="dname">{s.name}</span>{sizes && <span class="muted dsize">{diskBytes(s.bytes)}</span>}</li>)}</ul>;
}

/** The used part split by kind, side by side; what's free is the bar's own ground (written in it when `free` is). */
export function StorageParts({ total, free, segs, label, showFree, thin }: { total: number; free: number; segs: Segment[]; label: string; showFree?: boolean; thin?: boolean }) {
  const pct = (b: number) => `${Math.max(0.4, (100 * b) / total)}%`;
  const used = Math.min(100, Math.max(1, Math.round(100 * (1 - free / total))));
  return (
    <div class={'storagebar parts' + (thin ? ' thin' : '')} role="meter" aria-valuenow={used} aria-valuemin={0} aria-valuemax={100} aria-label={label}>
      {segs.map((s) => <span key={s.kind} class={colour[s.kind] || 'other'} style={`width:${pct(s.bytes)}`} title={`${s.name} · ${diskBytes(s.bytes)}`} />)}
      <span class="free">{showFree && free / total >= 0.12 ? diskBytes(free) : ''}</span>
    </div>
  );
}
