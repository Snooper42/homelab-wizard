// What Library's number counts, the same on its icon and on Overview: what holds everything up, the new music library's
// check, and downloads only you can place. One still downloading or being shared sorts itself, so it isn't counted.
import { count, last, n } from './words';

export interface NeedsRow { key: string; name: string; why: string; tip?: string }

/** Songs the new music library is short of, as its last check found; 0 when it found none, or hasn't run. */
export const songsShort = (l: library.TidyLibrary) => { const v = last(l, 'verify'); return v && !v.ok ? n(v.result?.missing) : 0; };

/** The music library swapped in whose check is still to pass. */
export const swapped = (d?: library.TidyUp | null) => (d?.libraries || []).filter((l) => l.stage === 'swapped');

export const needsYou = (d?: library.TidyUp | null): NeedsRow[] => [
  ...(d?.checks || []).filter((c) => !c.ok && c.needs === 'all').map((c) => ({ key: c.id, name: c.name, why: c.id === 'drive' ? 'Not plugged in' : c.note || 'Not ready', tip: c.fix })),
  ...swapped(d).map((l) => ({ key: `swapped:${l.kind}`, name: 'Your new music library', why: songsShort(l) ? `${count(songsShort(l), 'song')} short` : 'Not checked yet' })),
  ...(d?.needs || []).filter((x) => x && !x.waiting).map((x) => ({ key: x.path, name: x.name, why: x.why })),
];
