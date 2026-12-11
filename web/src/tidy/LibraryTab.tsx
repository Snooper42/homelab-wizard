// A library's own tab: its header, what could be tidier, and its cards (the books' review among them).
import { useEffect, useState } from 'preact/hooks';
import { hostOnlyJob } from '../mirror';
import { ago } from '../format';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { Widget } from '../finances/ui/Widget';
import { hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { awayBecause, count, last, lead, lib, meterOf, n, names, reviewApplied, size, unit } from './words';
import { FolderGone, Go, LibIcon, looks, OnHost } from './shared';
import { ours, type Todo, TodoRows, todosFor, toolFor, toolsRow } from './todos';
import { DoneWidget, genreAsk, GenresWidget, PodcastsWidget, ShrinkWidget, SpaceWidget } from './widgets';

/** What a tab says while its library's folder is not there, above everything else. */
function Gone({ l, d, act }: { l: library.TidyLibrary; d: library.TidyUp; act: TidyActions }) {
  if (l.found) return null;
  // A few words and the folder; the why behind ⓘ (CLAUDE.md, Say little; Library audit L14).
  if (awayBecause(d, l) === 'drive') return <Card kind="notice" role="status"><strong>{names[l.kind]}: drive not plugged in<Hover label="" cls="helptip tidyhint" lazy tip="Nothing here runs until it's back." /></strong><span class="muted">{l.folder}</span></Card>;
  return (
    <Card kind="notice" role="status"><strong>{names[l.kind]}: folder not found<Hover label="" cls="helptip tidyhint" lazy tip="Its drive is plugged in: moved or renamed? Nothing here runs until it's found." /></strong>
      <span class="muted">{l.folder}</span>
      <span><button type="button" class="btn small" onClick={() => act.places(true)}>Choose another…</button></span>
    </Card>
  );
}

// ------------------------------------------------------------ a book in the review

const fieldNames: Record<string, string> = { title: 'Title', series: 'Series', series_index: 'Number', publisher: 'Publisher', tags: 'Genre' };

function BookRow({ b, on, toggle, cover }: { b: library.TidyBook; on: boolean; toggle: () => void; cover: TidyActions['cover'] }) {
  const [art, setArt] = useState<[string, string] | null>(null);
  useEffect(() => { if (b.cover) Promise.all([cover(b.id, 'current'), cover(b.id, 'new')]).then((c) => setArt([c[0], c[1]])).catch(() => {}); }, [b.id]);
  return (
    <Row dot={b.held ? 'warn' : on ? 'ok' : ''} title={b.title}
      sub={b.held ? 'Looks misfiled, so it is left alone' : b.changes.map((c) => `${fieldNames[c.field] || c.field}: ${c.old || '—'} → ${c.new}`).join(' · ') || 'A sharper cover'}
      end={<>
        {art && <span class="tidycovers">{art[0] ? <img src={art[0]} alt="Cover now" /> : <span class="nocover">No cover</span>}<span aria-hidden="true">→</span>{art[1] ? <img src={art[1]} alt="New cover" /> : <span class="nocover">No cover</span>}</span>}
        {!b.held && <label class="switch"><input type="checkbox" checked={on} onChange={toggle} /><span class="sr">Change {b.title}</span><span aria-hidden="true">{on ? 'Change' : 'Leave'}</span></label>}
      </>} />
  );
}

/** Music's clean-up, as the steps it goes through: each one done (and when), the next, and those after. */
const MUSIC_STEPS: [string, string, string][] = [['scanned', 'scan', 'Scanned'], ['built', 'run', 'Tidy copy built'], ['swapped', 'finalize', 'Swapped in'], ['verified', 'verify', 'Every song checked'], ['freed', 'free-space', 'Old library freed']];
const STAGES = ['new', 'scanned', 'built', 'swapped', 'verified', 'freed'];
function MusicSteps({ l }: { l: library.TidyLibrary }) {
  const at = Math.max(0, STAGES.indexOf(l.stage));
  return (
    <ol class="tidysteps tidytrack" aria-label="The clean-up, step by step">
      {MUSIC_STEPS.map(([, action, label], i) => {
        const done = at > i, now = at === i, r = last(l, action);
        return (
          <li key={label} class={done ? 'done' : now ? 'now' : ''}>
            <span class="num" aria-hidden="true">{done ? <svg viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5" /></svg> : i + 1}</span>
            <span class="grow"><strong>{label}</strong><span class="muted">{done ? (r ? ago(r.at) : 'Done') : now ? 'Next' : 'Later'}</span></span>
          </li>
        );
      })}
    </ol>
  );
}

/** A library's tab opens on it: its mark and colour, where it is, what it holds, and (music) how far its clean-up is. */
function LibHero({ l }: { l: library.TidyLibrary }) {
  const c = l.counts || {};
  const many = l.kind === 'music' ? n(last(l, 'run')?.result?.in_library) || n(last(l, 'scan')?.result?.files)
    : l.kind === 'movies' || l.kind === 'tv' ? n(c.lean) + n(c.bloated) + n(c.queued) + n(l.waiting)
    : l.kind === 'books' ? n(last(l, 'review')?.result?.books) || n(l.loose) : 0;
  const m = meterOf(l);
  const facts: [string, string][] = [
    ...(many ? [[lead(unit[l.kind][1]), many.toLocaleString()] as [string, string]] : []),
    ...(l.size ? [['On the drive', size(l.size)] as [string, string]] : []),
    ...(m ? [[lead(m.words), `${Math.round(m.share * 100)}%`] as [string, string]] : []),
    ...(l.freed ? [['Won back', size(l.freed)] as [string, string]] : []),
  ];
  return (
    <Widget title={<><LibIcon kind={l.kind} />{names[l.kind]}</>} span="all" kind={'tidyhero ' + hue(looks[l.kind].hue)}>
      <div class="tidyherorow">
        <span class="muted tidyfolder">{l.folder}</span>
        {!!facts.length && <dl class="tidyfacts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
      </div>
      {l.kind === 'music' && <MusicSteps l={l} />}
    </Widget>
  );
}

export function LibraryTab({ kind, d, job, act, review, reviewError, reloadReview, skip, toggle, pick }: { kind: string; d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; reviewError?: string; reloadReview?: () => void; skip: Set<number>; toggle: (id: number) => void; pick: (t: TidyTab) => void }) {
  const l = lib(d, kind);
  const todos = todosFor(l, d, act, review, pick);
  const scanned = !!last(l, 'scan') || !!last(l, 'review');
  const again = kind === 'books' ? (last(l, 'review') && <Go label="Review again" job={job} onClick={() => act.run('books', 'review')} />)
    // Comics' check, once a key let one match: the tab says check, as its rows do.
    : kind === 'comics' ? (l.comicVineKey && scanned && !last(l, 'scan')?.result?.skipped ? <Go label="Check again" job={job} onClick={() => act.run('comics', 'scan')} /> : null)
    : kind !== 'music' && scanned ? <Go label="Scan again" job={job} onClick={() => act.run(kind, 'scan')} /> : null;
  const extra: Todo[] = [];
  if (kind === 'music' && l.found) {
    const genres = last(l, 'genres');
    if (!genres || n(genres.result?.to_fix) > 0) extra.push({ kind: 'music', title: n(genres?.result?.to_fix) ? `${count(n(genres!.result!.to_fix), 'song')} outside your 14 genres` : 'Fold every song into one of your 14 genres', sub: '', hint: 'Looks first: you see the list before anything changes', go: { label: 'Check genres', run: () => act.run('music', 'genres'), quiet: true } });
    if ((l.stage === 'swapped' || l.stage === 'verified' || l.stage === 'freed') && !last(l, 'navidrome-cleanup')?.ok) extra.push({ kind: 'music', title: 'Tidy Navidrome after the swap', sub: '', hint: 'A full scan, and the old paths it still lists removed', go: { label: 'Tidy Navidrome', run: () => act.run('music', 'navidrome-cleanup'), quiet: true } });
    if (!last(l, 'playlists')?.ok) extra.push({ kind: 'music', title: 'A smart playlist for each genre', sub: '', hint: 'Navidrome fills them by itself as music is added', go: { label: 'Make playlists', run: () => act.run('music', 'playlists'), quiet: true } });
    // Lyrics always have a row here once checked: when, and Check again; what the check counted is behind ⓘ (the rows
    // above already say what to add or tidy). Before, a check that found nothing to tidy or add left no lyrics option anywhere.
    const lr = last(l, 'lyrics'), ly = lr?.result;
    if (lr && ly) {
      const parts = [['synced', 'time-synced'], ['plain', 'plain'], ['none', 'without lyrics'], ['not_found', "without online lyrics yet"]]
        .filter(([key]) => n(ly[key]) > 0).map(([key, words], i) => `${i ? n(ly[key]).toLocaleString() : count(n(ly[key]), 'song')} ${words}`);
      const found = n(ly.to_clean) ? `${count(n(ly.to_clean), 'song')} with two languages on one line` : 'none with two languages on one line';
      extra.push({ kind: 'lyrics', title: 'Lyrics', sub: `Checked ${ago(lr.at)}`, hint: `${parts.join(' · ') || 'No songs read yet'} · ${found}`,
        go: { label: 'Check again', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
    }
  }
  // Episodes missing (Sonarr's list where it answered, else a gap in a season's numbering): said, with nothing to
  // press; where the list came from behind the ⓘ.
  const scan = last(l, 'scan')?.result;
  const gaps = kind === 'tv' && l.found ? n(scan?.missing) : 0;
  if (gaps) {
    const list = (scan?.missing_list || []) as { show: string; season: number | null; episodes: number[] }[];
    const where = list.slice(0, 3).map((g) => `${g.show}${g.season === 0 ? ' specials' : g.season ? ' season ' + g.season : ''}: ${g.episodes.slice(0, 6).join(', ')}${g.episodes.length > 6 ? '…' : ''}`).join(' · ');
    extra.push({ kind: 'tv', title: `${count(gaps, 'episode')} ${gaps === 1 ? 'is' : 'are'} missing from ${count(new Set(list.map((g) => g.show)).size, 'show')}`, sub: where + (list.length > 3 ? ` · and ${count(list.length - 3, 'season')} more` : ''),
      hint: scan?.missing_from === 'sonarr' ? 'From Sonarr: monitored, aired, no file' : 'From gaps in the file names' });
  }
  // Until the download apps are handed over (that leaves a line in what was done), it's offered here.
  if ((kind === 'movies' || kind === 'tv') && l.found && !d.activity.some((a) => a.kind === 'arr')) {
    extra.push({ kind: 'inbox', title: kind === 'tv' ? 'Auto-file new TV downloads' : 'Auto-file new movie downloads', sub: "They find and download; it's renamed and filed here", go: { label: 'Turn on…', quiet: true, run: () => act.ask({ title: 'File the downloads in Library?', action: 'Turn on', lead: "Sonarr, Radarr, and Lidarr keep finding and downloading; they stop renaming files and stop moving finished downloads into the libraries. They're filed here instead, so the two never rename each other's files.", go: () => act.run('arr', 'apply') }) } });
  }
  // The tools this library needs and hasn't got (Calibre's for books, ffmpeg for films and TV), as one row.
  const tools = l.found ? toolsRow(d, act, (needs) => needs === 'all' || (toolFor[needs] || []).includes(kind)) : [];
  // With the review open below, its Apply is the one main button: Look… (which opens that review) is the quiet one here
  // (Library audit L10: two main buttons, one opening what was already open).
  const reviewOpen = kind === 'books' && !l.noCalibre && !!review;
  const rows = [...tools, ...todos.filter((t) => !t.shrink).map((t) => (reviewOpen && t.go && t.go.label === 'Look…' ? { ...t, go: { ...t.go, quiet: true } } : t)), ...extra];
  const changing = (review || []).filter((b) => !b.held && !skip.has(b.id));
  const apply = () => act.ask({
    title: `Apply the changes to ${count(changing.length, 'book')}?`, action: 'Apply',
    lead: `Calibre-Web is paused while Calibre's database is written, and started again after. ${skip.size ? count(skip.size, 'book') + ' you left alone stay as they are. ' : ''}Undo puts back what this changes.`,
    go: () => act.run('books', 'apply', skip.size ? ['--skip', [...skip].join(',')] : [], true),
  });
  const recent = d.activity.some((a) => ours(kind, a.kind));
  // Tidy, with nothing done lately: one card that says so, not "Can be tidier" and "Recently done" both empty.
  const allClear = l.found && !rows.length && !recent && kind !== 'books' && !todos.some((t) => t.shrink);
  return (
    <FolderGone.Provider value={!l.found}>
      <Gone l={l} d={d} act={act} />
      <div class="fx-board">
        {l.found && <LibHero l={l} />}
        {/* A library that's away has its notice above: no card of "Plug in its drive…" or "Nothing yet" below it (Library audit L5). */}
        {(l.found || !!rows.length) && !(allClear && !rows.length) && <Widget title="Can be tidier" span="all" kind="fx-paycheck tidyneeds" actions={again || undefined}>
          {rows.length ? <TodoRows todos={rows} job={job} /> : <Empty>{l.found ? `Your ${names[kind].toLowerCase()} ${kind === 'music' ? 'is' : 'are'} tidy. Anything new shows up here.` : 'Plug in its drive to see what could be tidier.'}</Empty>}
        </Widget>}
        {kind === 'audiobooks' && <PodcastsWidget d={d} />}
        {/* Comic Vine asks for a link back wherever its data shows: under what the check found. */}
        {kind === 'comics' && l.found && last(l, 'scan') && !last(l, 'scan')!.result?.skipped && (
          <p class="muted tidycredit">Series and issues from <a href="https://comicvine.gamespot.com" onClick={(e) => { e.preventDefault(); act.open('https://comicvine.gamespot.com'); }}>Comic Vine</a></p>
        )}
        {(kind === 'movies' || kind === 'tv') && l.found && <ShrinkWidget l={l} job={job} act={act} pace={d.settings.TIDY_TDARR_PACE} />}
        {kind === 'books' && !l.noCalibre && !review && reviewError && (
          <Widget title="The review" id="tidyReviewError" span="all" kind="fx-renewing tidyreview">
            <p class="warn" role="alert">Couldn't read the last review: {reviewError}</p>
            <div class="actions"><button class="small" onClick={reloadReview}>Try again</button></div>
          </Widget>
        )}
        {kind === 'books' && !l.noCalibre && !review && !reviewError && last(l, 'review') && (
          <Widget title="The review" span="all" kind="fx-renewing tidyreview"><Empty>Reading the last review…</Empty></Widget>
        )}
        {kind === 'books' && !l.noCalibre && review && (
          <Widget title="The review" id="tidyReview" span="all" kind="fx-renewing tidyreview" actions={!!changing.length && !reviewApplied(l) && <Go primary label={`Apply to ${count(changing.length, 'book')}…`} job={job} onClick={apply} />}>
            {reviewApplied(l) ? (
              <Empty>Applied {ago(last(l, 'apply')!.at)}: the books in it were changed. <strong>Review again</strong> to see whether anything is left.</Empty>
            ) : review.length ? (
              <Rows kind="tidybooks">
                {review.map((b) => <BookRow key={b.id} b={b} on={!b.held && !skip.has(b.id)} toggle={() => toggle(b.id)} cover={act.cover} />)}
              </Rows>
            ) : <Empty>Every book already looks tidy.</Empty>}
            {reviewApplied(l) && <div class="actions">{hostOnlyJob('books', 'undo') ? <OnHost what="Undo the last apply" /> : <Go label="Undo the last apply" job={job} onClick={() => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) })} />}</div>}
          </Widget>
        )}
        {/* Films and TV pair Genres with Space (lean, could shrink, with Tdarr); elsewhere the space is the header's
            (On the drive, Won back), so Genres takes the row rather than sit beside a card of one figure. */}
        {kind in genreAsk && !l.noCalibre && <GenresWidget d={d} job={job} act={act} only={kind} span={kind === 'movies' || kind === 'tv' ? 1 : 'all'} />}
        {(kind === 'movies' || kind === 'tv') && <SpaceWidget l={l} d={d} />}
        {/* Only with something in it: no card of "Nothing yet" (Library audit L13). */}
        {!allClear && recent && <DoneWidget d={d} job={job} act={act} kind={kind} />}
        {allClear && <Widget title="All clear" span="all" kind="fx-renewing tidyclear"><Empty>{`Your ${names[kind].toLowerCase()} ${kind === 'music' ? 'is' : 'are'} tidy, and nothing was done lately. Anything new shows up here.`}</Empty></Widget>}
      </div>
    </FolderGone.Provider>
  );
}
