// Movies' and TV's pages in Music's shape (the owner's pick, Dec 20): one line for what Tdarr is shrinking (how fast, and
// Apply smaller files), To do, Genres, TV's missing episodes and Recently done folded to a line each, then every film or
// show in a table with no state column (the owner: no status column): the filters across its top say which could shrink,
// are shrinking, or (TV) miss episodes. Decypharr's links and .strm streams are never counted in a size or shrunk.
import type { TidyActions, TidyJob } from './types';
import { about, count, factsOf, languages, last, n, size, tdarrAway } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import { Hover } from '../parts/Hover';
import { Segmented } from '../parts/Segmented';
import type { Todo } from './todos';
import { DoneWidget, genresOf, PACES } from './widgets';
import { ItemTable } from './Table';

/** What Tdarr is shrinking, in one line: the video, how far, how long, how many after it; how fast it goes; Apply. */
function ShrinkStrip({ l, d, job, act, pace }: { l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; pace?: string }) {
  const c = l.counts || {}, sh = l.shrinking;
  const left = sh ? sh.left : n(c.queued) + n(l.waiting);
  if (!left) return null;
  const away = tdarrAway(l), now = Date.now() / 1000, on = sh?.on[0];
  // Details on demand (the Shrinking and Space cards said them): when all are done, how long each takes, what Tdarr makes.
  const more = [!away && on && sh?.doneAt ? `All done in ${about(sh.doneAt - now)}` : '', !away && sh?.each ? `About ${about(sh.each).replace(/^about /, '')} each` : '',
    d.tdarr?.[l.kind] ? `Tdarr: ${(d.settings.TIDY_VIDEO_CODEC || 'hevc').toUpperCase()}, ${languages(d.settings.TIDY_KEEP_LANGUAGES || 'eng')} only` : ''].filter(Boolean).join(' · ');
  return (
    <div class="tidyswap tidyshrinkstrip tidyshrink" role="group" aria-label="Shrinking">
      <i class="tidyshrinkdot" aria-hidden="true" />
      <span class="grow" title={more || undefined}>
        {away ? <strong class="warn" title="It's paused on battery until this computer is plugged in, or stopped: start it from Home">Tdarr isn't answering</strong>
          : on ? <><strong>Shrinking {on.name}</strong><span class="muted"> · {on.percent}%{on.doneAt ? ` · ${about(on.doneAt - now)}` : ''}{left > 1 ? ` · ${left - 1} after it` : ''}</span></>
            : <><strong>{left.toLocaleString()} to shrink</strong>{sh?.doneAt && <span class="muted"> · all done in {about(sh.doneAt - now)}</span>}</>}
      </span>
      <span class="tidypace" title="Gentle: one at a time. Fast: two at a time, with more memory and heat.">
        <Segmented label="How fast Tdarr shrinks" value={pace === 'gentle' ? 'gentle' : 'fast'} pick={act.pace} options={PACES} />
      </span>
      <Go label="Apply smaller files" job={job} title="Puts the smaller ones Tdarr has finished in place now" onClick={() => act.run(l.kind, 'collect')} />
    </div>
  );
}

export function VideoPage({ l, d, job, act, rows, pace }: { l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; rows: Todo[]; pace?: string }) {
  const main = rows.find((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  const scan = last(l, 'scan')?.result;
  const gaps = l.kind === 'tv' ? (scan?.missing_list || []) as { show: string; season: number | null; episodes: number[] }[] : [];
  // The scan's own totals: its list stops at 50 seasons, so adding the list up said 623 where the scan said 670.
  const missing = l.kind === 'tv' ? Math.max(n(scan?.missing), gaps.reduce((t, x) => t + x.episodes.length, 0)) : 0;
  const shows = Math.max(n(scan?.missing_shows), new Set(gaps.map((x) => x.show)).size);
  const perShow = missingByShow(scan?.missing_by_show as { show: string; episodes: number; seasons: number }[] | undefined, gaps);
  const tv = l.kind === 'tv';
  return (
    <div class="tidymusic tidyvideo">
      <ShrinkStrip l={l} d={d} job={job} act={act} pace={pace} />
      <div class="tidyfolds">
        {!!rows.length && (
          <Fold id="tidyTodo" kind="tidyneeds tidytodo" head="To do" sub={count(rows.length, 'thing')}>
            {rows.map((t, i) => <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
              sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.sub}</span> : undefined}
              end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={t === main} job={job} onClick={t.go.run} />)}</>} />)}
          </Fold>
        )}
        <GenresFold l={l} d={d} />
        {!!missing && (
          <Fold id="tidyMissing" kind="tidymissing" head="Missing episodes"
            sub={<span title={scan?.missing_from === 'sonarr' ? 'From Sonarr: monitored, aired, no file' : 'From gaps in the file names'}>{missing.toLocaleString()}, in {count(shows, 'show')}</span>}>
            {perShow.map((x) => <FoldRow key={x.show} lead={<LibIcon kind="tv" />} name={<>{x.show}{x.which.length > 0 && !x.said && <Hover label="" cls="helptip tidyhint" lazy tip={<>{x.which.map((w) => <div key={w}>{w}</div>)}</>} />}</>}
              sub={x.said ? x.which[0] : x.seasons > 1 ? `${count(x.episodes, 'episode')} · ${count(x.seasons, 'season')}` : count(x.episodes, 'episode')} />)}
          </Fold>
        )}
        <DoneWidget d={d} job={job} act={act} kind={l.kind} boxed max={6} />
      </div>
      <ItemTable act={act} kind={l.kind} one={tv ? 'show' : 'film'} label={tv ? 'Shows' : 'Films'} cls={tv ? 'tidytvtable' : 'tidyfilmtable'}
        find={tv ? 'Find a show' : 'Find a film'} empty={tv ? 'No shows here yet.' : 'No films here yet.'}
        filters={[['All', ''], ['Could shrink', 'could'], ['Shrinking', 'shrinking'], ...(tv && missing ? [['Missing', 'missing'] as [string, string]] : [])]}
        cols={tv ? [
          { sort: 'title', label: 'Show', cell: (it) => it.title },
          { label: 'Seasons', r: true, cell: (it) => (it.seasons ? count(it.seasons, 'season') : '') },
          { label: 'Episodes', r: true, cell: (it) => (it.episodes ? count(it.episodes, 'episode') : '') },
          { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
        ] : [
          { sort: 'title', label: 'Film', cell: (it) => it.title },
          { sort: 'year', label: 'Year', r: true, cell: (it) => it.year || '' },
          { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
        ]} />
    </div>
  );
}

type Gap = { show: string; season: number | null; episodes: number[] };

/** Runs of numbers as ranges: 1, 2, 3, 5 → 1–3, 5. */
export const ranges = (xs: number[]) => xs.reduce<[number, number][]>((r, x) => {
  const t = r[r.length - 1];
  if (t && x === t[1] + 1) t[1] = x; else r.push([x, x]);
  return r;
}, []).map(([a, b]) => (a === b ? `${a}` : b === a + 1 ? `${a}, ${b}` : `${a}–${b}`)).join(', ');

/** TV's missing episodes, one row a show (the owner, Dec 21: not one a season): its count from the scan's
 * missing_by_show (every show), else the list's seasons added up (a scan from before it); which ones, by season,
 * where the list has them, for the row's hover. */
export function missingByShow(by: { show: string; episodes: number; seasons: number }[] | undefined, gaps: Gap[]) {
  const which = new Map<string, string[]>();
  for (const g of gaps) {
    const where = g.season === 0 ? 'Specials' : g.season ? `Season ${g.season}` : g.episodes.length > 1 ? 'Episodes' : 'Episode';
    which.set(g.show, [...(which.get(g.show) || []), `${where}: ${ranges(g.episodes)}`]);
  }
  const rows = by?.length ? by : [...gaps.reduce((m, g) => {
    const s = m.get(g.show) || { show: g.show, episodes: 0, seasons: 0 };
    s.episodes += g.episodes.length; s.seasons += 1;
    return m.set(g.show, s);
  }, new Map<string, { show: string; episodes: number; seasons: number }>()).values()];
  return rows.map((r) => {
    const w = which.get(r.show) || [];
    // One short season says itself in the row (Season 4: 7); no ⓘ to repeat it.
    return { ...r, which: w, said: r.seasons === 1 && w.length === 1 && w[0].length <= 24 };
  });
}

/** A library's first line: what it holds and its size (the folder is a click away, in More › Show in Finder). */
export const videoLead = (l: library.TidyLibrary) => factsOf(l).replace(/\u00a0/g, ' ');

/** A library's genres, folded: each with its count and share, and (counted in the whole) what had none. */
export function GenresFold({ l, d }: { l: library.TidyLibrary; d: library.TidyUp }) {
  const g = genresOf(d)[l.kind];
  if (!g) return null;
  // What the genre count found no genre for (no Jellyfin key, no .nfo, no Calibre tag): its own row, in the whole.
  const unplaced = n(last(l, 'genre-counts')?.result?.unplaced);
  const counted = g.total + unplaced;
  return (
    <Fold id="tidyGenres" kind="tidygenrelist" head="Genres" sub={`${g.genres.length > 3 ? `${g.genres.slice(0, 3).map(([k]) => k).join(', ')} and ${g.genres.length - 3} more` : g.genres.map(([k]) => k).join(', ')}${unplaced ? ` · ${unplaced.toLocaleString()} with none` : ''}`}>
      {g.genres.map(([name, v]) => <FoldRow key={name} name={name} end={<><span class="muted">{v.toLocaleString()}</span><span class="tidyshare">{Math.round((v / counted) * 100)}%</span></>} />)}
      {!!unplaced && <FoldRow name={<span class="muted">No genre</span>} end={<><span class="muted">{unplaced.toLocaleString()}</span><span class="tidyshare muted">{Math.round((unplaced / counted) * 100)}%</span></>} />}
    </Fold>
  );
}
