// A library's own tab: its header, what could be tidier, and its cards (the books' review among them).
import { useEffect, useState } from 'preact/hooks';
import { hostOnlyJob } from '../mirror';
import { ago } from '../format';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Widget } from '../finances/ui/Widget';
import { hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { count, last, lead, lib, meterOf, n, names, reviewApplied, size, things, unit } from './words';
import { FolderGone, Go, HideButton, LibIcon, looks, OnHost } from './shared';
import { Standing } from './Standing';
import { MusicPage } from './Music';
import { ours, type Todo, TodoRows, todosFor, toolFor, toolsRow } from './todos';
import { DoneWidget, genreAsk, genresOf, GenresWidget, PodcastsWidget, ShrinkWidget, SpaceWidget } from './widgets';
import { VideoPage } from './Video';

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
function LibHero({ l, act }: { l: library.TidyLibrary; act: TidyActions }) {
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
    // The page's title already names it: the card's heading is where it lives.
    <Widget title={<><LibIcon kind={l.kind} /><span class="tidyfolder">{l.folder}</span></>} span="all" kind={'tidyhero ' + hue(looks[l.kind].hue)} actions={<HideButton kind={l.kind} inUse={l.inUse} act={act} />}>
      <div class="tidyherorow">
        {!!facts.length && <dl class="tidyfacts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
      </div>
      {/* The swap's five steps stay in sight until the old library is freed (Step 5). */}
      {l.kind === 'music' && l.stage !== 'freed' && <MusicSteps l={l} />}
    </Widget>
  );
}

export function LibraryTab({ kind, d, job, act, review, reviewError, reloadReview, skip, toggle, pick, reviewing }: { kind: string; d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; reviewError?: string; reloadReview?: () => void; skip: Set<number>; toggle: (id: number) => void; pick: (t: TidyTab) => void;
  /** Look… or Review was pressed on Books: its review is open. */
  reviewing?: boolean }) {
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
  // TV's page has a fold of its own for them (Missing episodes); the row is for a page without one.
  if (gaps && kind !== 'tv') {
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
  // The review shows once Look… (or Review) is pressed, or once applied (its Undo); else its row says how many could look
  // tidier, with Look… (the owner: no empty box of a review on Books).
  const listing = kind === 'books' && !l.noCalibre && (!!reviewing || reviewApplied(l));
  const reviewOpen = listing && !!review;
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
  const tidyWords = `Your ${names[kind].toLowerCase()} ${kind === 'music' ? 'is' : 'are'} tidy`;
  // Every library's page, one shape: its header (and Music's steps) across; what could be tidier and the work under way on
  // the left; genres, space and what was done on the right.
  const main = [
    /* A library that's away has its notice above: no card of "Plug in its drive…" or "Nothing yet" below it (Library audit L5). */
    (l.found || !!rows.length) && !(allClear && !rows.length) && <Widget key="tidier" title="Can be tidier" span="all" kind="fx-paycheck tidyneeds" actions={again || undefined}>
      {rows.length ? <TodoRows todos={rows} job={job} /> : <Empty>{l.found ? `${tidyWords}. Anything new shows up here.` : 'Plug in its drive to see what could be tidier.'}</Empty>}
    </Widget>,
    allClear && <Widget key="clear" title="All clear" span="all" kind="fx-renewing tidyclear"><Empty>{`${tidyWords}, and nothing was done lately. Anything new shows up here.`}</Empty></Widget>,
    (kind === 'movies' || kind === 'tv') && l.found && <ShrinkWidget key="shrink" l={l} job={job} act={act} pace={d.settings.TIDY_TDARR_PACE} />,
    listing && !review && reviewError && (
      <Widget key="reviewerror" title="The review" id="tidyReviewError" span="all" kind="fx-renewing tidyreview">
        <p class="warn" role="alert">Couldn't read the last review: {reviewError}</p>
        <div class="actions"><button class="small" onClick={reloadReview}>Try again</button></div>
      </Widget>
    ),
    listing && !review && !reviewError && last(l, 'review') && (
      <Widget key="reviewreading" title="The review" span="all" kind="fx-renewing tidyreview"><Empty>Reading the last review…</Empty></Widget>
    ),
    listing && review && (
      <Widget key="review" title="The review" id="tidyReview" span="all" kind="fx-renewing tidyreview" actions={!!changing.length && !reviewApplied(l) && <Go primary label={`Apply to ${count(changing.length, 'book')}…`} job={job} onClick={apply} />}>
        {reviewApplied(l) ? (
          <Empty>Applied {ago(last(l, 'apply')!.at)}: the books in it were changed. <strong>Review again</strong> to see whether anything is left.</Empty>
        ) : review.length ? (
          <Rows kind="tidybooks">
            {review.map((b) => <BookRow key={b.id} b={b} on={!b.held && !skip.has(b.id)} toggle={() => toggle(b.id)} cover={act.cover} />)}
          </Rows>
        ) : <Empty>Every book already looks tidy.</Empty>}
        {reviewApplied(l) && <div class="actions">{hostOnlyJob('books', 'undo') ? <OnHost what="Undo the last apply" /> : <Go label="Undo the last apply" job={job} onClick={() => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) })} />}</div>}
      </Widget>
    ),
    kind === 'audiobooks' && <PodcastsWidget key="podcasts" d={d} />,
    /* Comic Vine asks for a link back wherever its data shows: under what the check found. */
    kind === 'comics' && l.found && last(l, 'scan') && !last(l, 'scan')!.result?.skipped && (
      <p key="credit" class="muted tidycredit">Series and issues from <a href="https://comicvine.gamespot.com" onClick={(e) => { e.preventDefault(); act.open('https://comicvine.gamespot.com'); }}>Comic Vine</a></p>
    ),
  ].filter(Boolean);
  const side = [
    kind in genreAsk && !l.noCalibre && <GenresWidget key="genres" d={d} job={job} act={act} only={kind} />,
    (kind === 'movies' || kind === 'tv') && <SpaceWidget key="space" l={l} d={d} />,
    /* Only with something in it: no card of "Nothing yet" (Library audit L13). */
    !allClear && recent && <DoneWidget key="done" d={d} job={job} act={act} kind={kind} span={1} />,
  ].filter(Boolean);
  // Movies and TV in Music's shape (the owner's pick, Dec 20): genres not counted yet are a row in To do, not an empty card.
  if (kind === 'movies' || kind === 'tv') {
    const counted = last(l, 'genre-counts');
    // Counted, and nothing had a genre: how many were read, why behind ⓘ, and the key's own field a click away.
    const why = counted && counted.result?.why ? String(counted.result.why) : '';
    const read = counted ? n(counted.result?.items) : 0;
    const genreRow: Todo[] = !l.found || genresOf(d)[kind] ? [] : [{ kind, title: counted ? (read ? `No genres in ${kind === 'tv' ? count(read, 'show') : things(kind, read)}` : 'No genres found yet') : 'Count genres',
      hint: why ? why.charAt(0).toUpperCase() + why.slice(1) : genreAsk[kind], sub: '',
      go: { label: counted ? 'Count again' : 'Count genres', run: () => act.run(kind, 'genre-counts'), quiet: true },
      also: /API key isn't set/.test(why) ? { label: 'Add Jellyfin’s API key', run: () => act.settings(['JELLYFIN_API_KEY']) } : undefined }];
    return (
      <FolderGone.Provider value={!l.found}>
        <Standing d={d} kind={kind} act={act} />
        {l.found && <VideoPage l={l} d={d} job={job} act={act} pace={d.settings.TIDY_TDARR_PACE} rows={[...tools, ...todos.filter((t) => !t.shrink), ...extra, ...genreRow]} />}
      </FolderGone.Provider>
    );
  }
  // Music's page, as the owner picked it (Gemini's brief, Dec 20); the other libraries keep theirs until they're done the same way.
  if (kind === 'music') return (
    <FolderGone.Provider value={!l.found}>
      <Standing d={d} kind={kind} act={act} />
      {l.found && <MusicPage l={l} d={d} job={job} act={act} rows={[...tools, ...todos.filter((t) => !t.shrink), ...extra]} />}
    </FolderGone.Provider>
  );
  return (
    <FolderGone.Provider value={!l.found}>
      <Standing d={d} kind={kind} act={act} />
      {l.found && <div class="fx-board tidyherorowboard"><LibHero l={l} act={act} /></div>}
      {!!(main.length || side.length) && (
        <div class={'tidydash' + (side.length ? '' : ' solo') + (main.length ? '' : ' sideonly')}>
          {!!main.length && <div class="tidymain">{main}</div>}
          {!!side.length && <div class="tidyside">{side}</div>}
        </div>
      )}
    </FolderGone.Provider>
  );
}

