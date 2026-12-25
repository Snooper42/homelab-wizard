// A library's own page, every one in Music's shape (the owner's pick, Dec 20): Music, Movies and TV, Books (its review),
// and Audiobooks and Comics; what each could do next is worked out here and handed to its page.
import { ago } from '../format';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { count, last, lib, n, reviewApplied, things } from './words';
import { FolderGone } from './shared';
import { Standing } from './Standing';
import { MusicPage } from './Music';
import { type Todo, todosFor, toolFor, toolsRow } from './todos';
import { hostOnlyJob } from '../mirror';
import { genreAsk, genresOf } from './widgets';
import { explicitRow } from './explicit';
import { cleanupRows } from './cleanup';
import { VideoPage } from './Video';
import { BooksPage } from './Books';
import { ShelfPage } from './Shelf';

export function LibraryTab({ kind, d, job, act, review, reviewError, reloadReview, skip, toggle, pick, reviewing }: { kind: string; d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; reviewError?: string; reloadReview?: () => void; skip: Set<number>; toggle: (id: number) => void; pick: (t: TidyTab) => void;
  /** Look… or Review was pressed on Books: its review is open. */
  reviewing?: boolean }) {
  const l = lib(d, kind);
  const todos = todosFor(l, d, act, review, pick);
  const extra: Todo[] = [];
  if (kind === 'music' && l.found) {
    const genres = last(l, 'genres');
    if (!genres || n(genres.result?.to_fix) > 0) extra.push({ kind: 'music', title: n(genres?.result?.to_fix) ? `${count(n(genres!.result!.to_fix), 'song')} outside your 14 genres` : 'Fold every song into one of your 14 genres', sub: '', hint: 'Looks first: you see the list before anything changes', go: { label: 'Check genres', run: () => act.run('music', 'genres'), quiet: true } });
    if ((l.stage === 'swapped' || l.stage === 'verified' || l.stage === 'freed') && !last(l, 'navidrome-cleanup')?.ok) extra.push({ kind: 'music', title: 'Tidy Navidrome after the swap', sub: '', hint: 'A full scan, and the old paths it still lists removed', go: { label: 'Tidy Navidrome', run: () => act.run('music', 'navidrome-cleanup'), quiet: true } });
    if (!last(l, 'playlists')?.ok) extra.push({ kind: 'music', title: 'A smart playlist for each genre', sub: '', hint: 'Navidrome fills them by itself as music is added', go: { label: 'Make playlists', onHost: hostOnlyJob('music', 'playlists'), run: () => act.run('music', 'playlists'), quiet: true } });
    if (l.soulseek) extra.push(explicitRow(l, act, d.trash));
    extra.push(...cleanupRows(l, d, act));
    // Lyrics always have a row here once checked: when, and Check again; what the check counted is behind ⓘ (the rows
    // above already say what to add or tidy, and are the row then). Before, a check that found nothing to tidy or add left no lyrics option anywhere.
    const lr = last(l, 'lyrics'), ly = lr?.result;
    if (lr && ly && !todos.some((t) => t.kind === 'lyrics')) {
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
    extra.push({ kind: 'inbox', title: kind === 'tv' ? 'Auto-file new TV downloads' : 'Auto-file new movie downloads', sub: `${kind === 'tv' ? 'Sonarr' : 'Radarr'} downloads, Library names and files`, go: { label: 'Turn on…', quiet: true, run: () => act.ask({ title: 'File the downloads in Library?', action: 'Turn on', lead: "Sonarr, Radarr, and Lidarr keep finding and downloading; they stop renaming files and stop moving finished downloads into the libraries. They're filed here instead, so the two never rename each other's files.", go: () => act.run('arr', 'apply') }) } });
  }
  // The tools this library needs and hasn't got (Calibre's for books, ffmpeg for films and TV), as one row.
  const tools = l.found ? toolsRow(d, act, (needs) => needs === 'all' || (toolFor[needs] || []).includes(kind)) : [];
  // With the review open below, its Apply is the one main button: Look… (which opens that review) is the quiet one here
  // (Library audit L10: two main buttons, one opening what was already open).
  // The review shows once Look… (or Review) is pressed, or once applied (its Undo); else its row says how many could look
  // tidier, with Look… (the owner: no empty box of a review on Books).
  const listing = kind === 'books' && !l.noCalibre && (!!reviewing || reviewApplied(l));
  // Movies, TV and Books in Music's shape (the owner's pick, Dec 20): genres not counted yet are a row in To do, not an empty card.
  if (kind === 'movies' || kind === 'tv' || kind === 'books') {
    const counted = last(l, 'genre-counts');
    // Counted before each one's genre was kept: counted once more, for the table's genres.
    // Counted, and nothing had a genre: how many were read, why behind ⓘ, and the key's own field a click away.
    const why = counted && counted.result?.why ? String(counted.result.why) : '';
    const read = counted ? n(counted.result?.items) : 0;
    const genreRow: Todo[] = !l.found || (genresOf(d)[kind] && counted?.result?.each) ? [] : [{ kind, title: counted && !genresOf(d)[kind] ? (read ? `No genres in ${kind === 'tv' ? count(read, 'show') : things(kind, read)}` : 'No genres found yet') : 'Genres not counted yet',
      hint: why ? why.charAt(0).toUpperCase() + why.slice(1) : genreAsk[kind], sub: '',
      go: { label: counted && !genresOf(d)[kind] ? 'Count again' : 'Count', run: () => act.run(kind, 'genre-counts'), quiet: true },
      also: /API key isn't set/.test(why) ? { label: 'Add Jellyfin’s API key', run: () => act.settings(['JELLYFIN_API_KEY']) } : undefined }];
    if (kind === 'books') {
      // The review's own line takes "N books could look tidier · Look…"; the rest are To do. With no Calibre library,
      // its row (Make a Calibre library…) is To do's and there's no review.
      const look = l.noCalibre ? undefined : todos.find((t) => t.go?.label === 'Look…');
      return (
        <FolderGone.Provider value={!l.found}>
          <Standing d={d} kind={kind} act={act} />
          {l.found && <BooksPage l={l} d={d} job={job} act={act} look={look} listing={listing} applied={reviewApplied(l)}
            review={review} reviewError={reviewError} reloadReview={reloadReview} skip={skip} toggle={toggle}
            rows={[...tools, ...todos.filter((t) => !t.shrink && t !== look), ...extra, ...(l.noCalibre ? [] : genreRow)]} />}
        </FolderGone.Provider>
      );
    }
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
  // Audiobooks and Comics, in the same shape.
  return (
    <FolderGone.Provider value={!l.found}>
      <Standing d={d} kind={kind} act={act} />
      {l.found && <ShelfPage l={l} d={d} job={job} act={act} rows={[...tools, ...todos.filter((t) => !t.shrink)]} />}
    </FolderGone.Provider>
  );
}

