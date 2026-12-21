// Library's front page, as Home's overview is drawn (the owner's pick, Dec 20): the libraries as Home's two-column list,
// each with its icon and how many files it holds, opening its own page; the drive as one bar split by library; then
// what needs you, today's filing, Undo and what was done, each folded to one line until opened. A running shrink is the line under the title.
import type { TidyActions, TidyJob, TidyTab } from './types';
import { about, factsOf, hiddenOf, lib, names, shown, standing, things } from './words';
import { LibIcon } from './shared';
import { needsFor } from './todos';
import { DoneWidget } from './widgets';
import { InboxWidget, NeedsLookWidget, TodayWidget } from './Inbox';
import { PlacesWidget } from './Places';
import { diskBytes } from '../format';
import { Card, CardHead } from '../parts/Card';
import { segments, StorageLegend, StorageParts } from '../parts/storage';

export function Overview({ d, job, act, review, pick, placing, folders }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void; placing?: boolean; folders?: boolean }) {
  // The first time (no library anywhere, and no drive Tidy Up waits for), or when asked: where the libraries live, first.
  const first = d.libraries.every((l) => !l.found) && !d.checks.some((c) => c.id === 'drive' && !c.ok);
  if (first || placing) return <div class="fx-board"><PlacesWidget d={d} job={job} act={act} first={first && !placing} /></div>;
  return (
    <div class="tidyfront">
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
      <Libraries d={d} act={act} pick={pick} />
      <Drive d={d} />
      <NeedsLookWidget d={d} job={job} act={act} todos={needsFor(d, act, review, pick)} pick={pick} />
      <TodayWidget d={d} job={job} act={act} boxed />
      <DoneWidget d={d} job={job} act={act} only="undo" boxed />
      {/* What was done that can't be put back (the download apps' lines among them): one quiet line, last. */}
      <DoneWidget d={d} job={job} act={act} only="rest" boxed />
    </div>
  );
}

/** How many files a library holds, in its own word (13,932 songs, 356 films); nothing before it's been read. */
function held(d: library.TidyUp, k: string): string {
  if (k === 'games') return d.games?.games ? things('games', d.games.games) : '';
  if (k === 'podcasts') return d.podcastsFolder?.podcasts ? things('podcasts', d.podcastsFolder.podcasts) : '';
  return (factsOf(lib(d, k)).split(' · ')[0] || '').replace(/\u00a0/g, ' ').replace(/^\d.*\b(GB|MB|TB|KB|bytes)$/, '');
}

/** The libraries as Home lists its kinds of app: covers, the name, how many files, and ›. One that's away says so instead. */
function Libraries({ d, act, pick }: { d: library.TidyUp; act: TidyActions; pick: (t: TidyTab) => void }) {
  return (
    <Card kind="tidylibs" id="tidyLibraries">
      <CardHead title="Your libraries" />
      <ul class="ovrows">
        {shown(d).map((k) => {
          const away = standing(d, k);
          const what = away ? '' : held(d, k);
          const open = () => pick(k as TidyTab);
          return (
            <li key={k} class="ovli" data-kind={k}>
              <button type="button" class="ovrow" onClick={open}>
                {/* Each library's own icon, every row alike (the owner, Dec 20: Audiobooks' covers alone broke the rows'
                    uniformity, since the other libraries keep their art inside the files or in Jellyfin). Covers are on each page. */}
                <span class="ovlogos"><LibIcon kind={k} /></span>
                <span class="ovname"><strong>{names[k]}</strong>{what && <span class="muted">{what}</span>}</span>
                {away && <span class={'tidyaway' + (away === 'Not set up' ? ' muted' : ' warn')}>{away === 'Folder not found' ? 'Folder missing' : away}</span>}
              </button>
              <button type="button" class="ovchev" tabIndex={-1} aria-hidden="true" onClick={open}><svg class="icon" viewBox="0 0 24 24"><path d="m9 18 6-6-6-6" /></svg></button>
            </li>
          );
        })}
      </ul>
      {!!hiddenOf(d).length && <p class="muted tidyhidden">Hidden: {hiddenOf(d).map((k) => <button key={k} type="button" class="small" title={`Show ${names[k]} in Library again`} onClick={() => act.hide(k, false)}>Show {names[k]}</button>)}</p>}
    </Card>
  );
}

/** The drive the libraries are on: one bar split by library, its sizes under it, the rest as Other. */
function Drive({ d }: { d: library.TidyUp }) {
  const dr = d.drive;
  // Unplugged, there's nothing to measure: the libraries' rows say Drive not plugged in.
  if (!dr?.total || d.checks.some((c) => c.id === 'drive' && !c.ok)) return null;
  const parts = shown(d).filter((k) => k !== 'games' && k !== 'podcasts' && lib(d, k)?.size).map((k) => ({ kind: k, name: names[k], bytes: lib(d, k).size! }));
  const name = dr.name || 'Drive';
  const segs = segments({ total: dr.total, free: dr.free, name, parts });
  return (
    <Card kind="tidydrivecard" id="tidyDrive">
      <div class="tidydrivehead"><h2>{name}</h2><span class="muted">{diskBytes(dr.total - dr.free)} of {diskBytes(dr.total)} used</span></div>
      <StorageParts total={dr.total} free={dr.free} segs={segs} label={`${name}: ${diskBytes(dr.free)} free`} showFree />
      {!!segs.length && <StorageLegend segs={segs} sizes />}
    </Card>
  );
}

/** The line under the title: what Tdarr is shrinking now (the film or episode, how far, how long, how many after it). */
export function frontLead(d: library.TidyUp) {
  const l = d.libraries.find((x) => x.shrinking?.on.length && !x.hidden && x.found);
  if (!l?.shrinking) return null;
  const on = l.shrinking.on[0], now = Date.now() / 1000;
  const after = l.shrinking.left - 1;
  return <span class="tidyshrinkline" role="status"><i class="dot" aria-hidden="true" /><strong>Shrinking {on.name}</strong> · {on.percent}%{on.doneAt ? ` · ${about(on.doneAt - now)}` : ''}{after > 0 ? ` · ${after} after it` : ''}</span>;
}
