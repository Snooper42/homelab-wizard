// What every Library card uses: the job button that waits (Go), its contexts, and each library's mark.
import { createContext } from 'preact';
import { useContext } from 'preact/hooks';
import { hostOnlyWords } from '../mirror';
import { hue, type Hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob } from './types';
import { busy } from './words';

/** A library's tab while its folder is not there (its drive unplugged): its jobs are off. */
export const FolderGone = createContext(false);

/** A job this window didn't start holds the lock (the agent's Collect, a terminal's run): what it is, for the buttons' hover. */
export const Elsewhere = createContext('');

/** Something else is the page's one main button (Organize N files): every Go steps back to a secondary one. */
export const Demoted = createContext(false);

/** On the mirror, in place of what only someone at the host does: Only on the Mac. */
export const OnHost = ({ what }: { what?: string }) => <span class="muted hostonly">{what ? `${what} · ${hostOnlyWords}` : hostOnlyWords}</span>;

/** A button that runs a job; every one waits while a job runs, this window's or another's. */
/** free: it runs nothing, so it waits for no job and no drive (a key to paste). */
export function Go({ label, primary: asked, job, title, free, onClick }: { label: string; primary?: boolean; free?: boolean; job: TidyJob | null; title?: string; onClick: () => void }) {
  const gone = useContext(FolderGone), other = useContext(Elsewhere), primary = asked && !useContext(Demoted);
  if (free) return <button class={primary ? 'primary small' : 'small'} title={title} onClick={onClick}>{label}</button>;
  const why = gone ? "Its folder isn't there: plug in its drive" : other ? `Waits for ${other.charAt(0).toLowerCase() + other.slice(1)} to finish` : busy(job) ? 'Waits for the job above to finish' : title;
  return <button class={primary ? 'primary small' : 'small'} disabled={busy(job) || gone || !!other} title={why} onClick={onClick}>{label}</button>;
}

/** Each library's colour (the same as its part of the drive's bar: parts/storage's colour) and icon, as Finances gives each bank its mark. */
export const looks: Record<string, { hue: Hue; icon: string }> = {
  music: { hue: 8, icon: 'M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z' },
  requests: { hue: 'muted', icon: 'M12 3v12M7 10l5 5 5-5M4 20h16' },
  movies: { hue: 2, icon: 'M2 2h20v20H2zM7 2v20M17 2v20M2 12h20M2 7h5M2 17h5M17 17h5M17 7h5' },
  tv: { hue: 7, icon: 'M2 7h20v15H2zM17 2l-5 5-5-5' },
  books: { hue: 4, icon: 'M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z' },
  audiobooks: { hue: 3, icon: 'M3 18v-6a9 9 0 0 1 18 0v6M21 19a2 2 0 0 1-2 2h-1a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2h3zM3 19a2 2 0 0 0 2 2h1a2 2 0 0 0 2-2v-3a2 2 0 0 0-2-2H3z' },
  // A page of panels.
  comics: { hue: 5, icon: 'M3 3h18v18H3zM3 11h10M13 3v18M13 14h8' },
  // A game controller.
  games: { hue: 1, icon: 'M6 12h4M8 10v4M15 13h.01M18 11h.01M17.32 5H6.68a4 4 0 0 0-3.98 3.59l-.9 8.2A2 2 0 0 0 3.79 19c.85 0 1.6-.45 2.04-1.16L7 16h10l1.17 1.84A2.4 2.4 0 0 0 20.21 19a2 2 0 0 0 1.99-2.21l-.9-8.2A4 4 0 0 0 17.32 5z' },
  inbox: { hue: 3, icon: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3' },
  machine: { hue: 'muted', icon: 'M2 4h20v12H2zM8 20h8M12 16v4' },
  drive: { hue: 3, icon: 'M22 12H2M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11zM6 16h.01M10 16h.01' },
  folder: { hue: 5, icon: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z' },
  podcasts: { hue: 6, icon: 'M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3zM19 10v2a7 7 0 0 1-14 0v-2M12 19v3' },
  lyrics: { hue: 5, icon: 'M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z' },
};

/** A library's mark: its icon on its colour. */
export function LibIcon({ kind }: { kind: string }) {
  const k = looks[kind] || looks.machine;
  return <span class={'fmark logo tidyicon ' + hue(k.hue)} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={k.icon} /></svg></span>;
}

/** Hide: takes a section out of Library's menu (Show, under Your libraries, brings it back). Not offered while it has
 * work under way, which the Mac refuses too (internal/library's SetHidden). */
export function HideButton({ kind, inUse, act }: { kind: string; inUse?: string; act: TidyActions }) {
  if (inUse) return null;
  return <button type="button" class="small" title="Show it again under Your libraries" onClick={() => act.hide(kind, true)}>Hide</button>;
}
