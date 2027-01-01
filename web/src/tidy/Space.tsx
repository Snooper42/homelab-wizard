// Free up space (homelab links space): TV on the drive becomes TorBox links, for the shows ticked. On TV's page: a row in
// To do, a line while it goes, and Sonarr's recycle bin after. Any device sees it; only the Mac starts, stops and empties.
import { remote } from '../core';
import { diskBytes } from '../format';
import { OnHost } from './shared';
import type { Todo } from './todos';
import type { TidyActions } from './types';
import { count } from './words';

export interface SpaceActs { data: wiring.SpaceStatus; busy: boolean; start: (shows: number[]) => void; stop: () => void; empty: () => void }

const whyWords: Record<string, string> = { 'no-bin': 'Sonarr has no recycle bin', 'no-drive': 'The drive isn’t answering', off: 'Best versions is off' };

const binTitle = 'Sonarr’s recycle bin';

/** Its rows in TV's To do. */
export function spaceRows(act: Pick<TidyActions, 'space' | 'ask'>): Todo[] {
  const s = act.space, out: Todo[] = [];
  if (!s || s.data.running) return out;
  const { shows, size, bin, swapped, stay } = s.data, onHost = remote();
  if (shows.length) out.push({ kind: 'tv', title: 'TV on your drive', sub: count(shows.length, 'show'), gain: size,
    hint: 'Each episode becomes a TorBox link, once one as good plays. Links need the internet.',
    go: { label: 'Free up…', quiet: true, onHost, run: () => act.ask({
      title: 'Swap these shows for links?', action: 'Swap',
      lead: `An episode goes only once a link as good plays. The old files wait in Sonarr’s recycle bin${bin?.days ? ` for ${count(bin.days, 'day')}` : ' until you empty it'}.`,
      picks: [{ name: 'Shows', rows: shows.map((x) => ({ id: String(x.id), name: x.name, sub: `${count(x.episodes, 'episode')} · ${diskBytes(x.size)}` })) }],
      go: (_, picked) => s.start(picked.map(Number)),
    }) } });
  if (bin && bin.size >= 100_000_000) out.push({ kind: 'tv', title: binTitle, sub: swapped ? `${count(swapped, 'episode')} swapped${stay ? `, ${stay} stayed` : ''}` : '', gain: bin.size,
    hint: bin.shared ? `${bin.shared} keeps its files there too, so it isn’t emptied from here.` : bin.unasked ? `${bin.unasked} may keep files there too, and isn’t answering.`
      : 'What Sonarr replaced or deleted.' + (bin.days ? ` It empties it after ${count(bin.days, 'day')}.` : ''),
    go: bin.shared || bin.unasked ? undefined : { label: 'Empty…', risky: true, onHost, run: () => act.ask({
      title: 'Empty Sonarr’s recycle bin?', action: 'Empty it', twice: true,
      lead: `All ${diskBytes(bin.size)} in it, deleted for good. Your shows stay as they are. Play a few of the new links first.`, go: () => s.empty(),
    }) } });
  return out;
}

/** The same as rows under their drive in Settings › Storage, from the size a trash is shown at (diskspace.HeldFrom). */
export interface DriveRow { title: string; sub: string; bytes: number; folder: 'media' | 'downloads'; label?: string; run?: () => void }
export function driveRows(act: Pick<TidyActions, 'space' | 'ask'>): DriveRow[] {
  const b = act.space?.data.bin;
  return spaceRows(act).filter((t) => (t.gain || 0) >= 100_000_000).map((t) => {
    const mine = t.title === binTitle;
    return { title: t.title, bytes: t.gain!, folder: mine && !b!.path.startsWith('/tv/') ? 'downloads' : 'media', label: t.go?.label, run: t.go?.run,
      sub: !mine ? t.sub || '' : b!.shared ? `shared with ${b!.shared}` : b!.unasked ? `${b!.unasked} isn’t answering` : b!.days ? `empties itself after ${count(b!.days, 'day')}` : 'kept until you empty it' };
  });
}

/** How far it is, while it goes. */
export function SpaceStrip({ space: s }: { space: SpaceActs }) {
  const d = s.data;
  if (!d.running) return null;
  const seen = Math.min(d.episodes, d.swapped + d.stay), pct = d.episodes ? Math.floor((seen / d.episodes) * 100) : 0;
  return (
    <div class="tidystrip" id="tidySpace" role="group" aria-label="Free up space">
      <span class="grow"><strong>Freeing up space</strong>{d.why ? <span class="warn"> · {whyWords[d.why] || d.why}</span> : <span class="muted"> · {seen.toLocaleString()} of {count(d.episodes, 'episode')}</span>}</span>
      <span class="track jobtrack tidyspacetrack" role="progressbar" aria-label="Freeing up space" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}><span class="fill" style={{ width: `${pct}%` }} /></span>
      {remote() ? <OnHost what="Stop" /> : <button type="button" class="small" disabled={s.busy} onClick={s.stop}>Stop</button>}
    </div>
  );
}
