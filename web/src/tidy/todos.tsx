// The libraries, as things to do: what each could do now, in the order to do them, and their rows.
import { remote } from '../core';
import { hostOnlyJob } from '../mirror';
import { diskBytes } from '../format';
import type { TidyActions, TidyTab } from './types';
import { about, count, last, lead, lib, LIBRARIES, n, names, present, reviewApplied, tdarrAway, things } from './words';

/** One thing a library could do now: what, why, what it wins back, and its one button. */
export interface Todo {
  kind: string;
  title: string;
  sub: string;
  /** How it works, behind ⓘ beside the title (on hover or a click), as Settings has it, not a line under it: the page
   * says little. Its "i" is drawn by the style sheet and its card only while it shows, so the title's words are all
   * the row's name holds
   * (CLAUDE.md, Say little, as System Settings does). */
  hint?: string;
  /** What Tdarr is shrinking: on a film or TV tab, its own card says it (ShrinkWidget), so the row is Overview's alone. */
  shrink?: boolean;
  /** Bytes it wins back, when known. */
  gain?: number;
  /** risky: it throws things away (to the Trash), so it is never the screen's one main button. */
  /** onHost: on the mirror, a job only someone at the host runs (companion.OnlyOnHostJobs): said in its place. */
  go?: { label: string; run: () => void; quiet?: boolean; risky?: boolean; onHost?: boolean; free?: boolean };
  /** Something wrong (a drive away, a tool missing): said, in amber. */
  warn?: boolean;
  /** A drive or a folder away: fixed (plugged in, or chosen), not OK'd, so not in the count of things that need your OK. */
  away?: boolean;
  /** A second, quieter button beside go (Add Jellyfin's API key beside Count again). */
  also?: { label: string; run: () => void };
  /** Only you can say (a match it wasn't sure of): after what's blocked, before what can be tidier. */
  look?: boolean;
  /** Fix all does it (homelab media fix): on Library's front page its card says so, not a row of its own. */
  fixAll?: boolean;
  /** Only you can say, and it can't wait: on Library's front page too, not only its library's. */
  front?: boolean;
  /** Music's next swap step: Music's page shows it in the steps' bar, not its To do. */
  step?: boolean;
}

/** What each library could do now, from where it stands. The order is the order to do them in. */
export function todosFor(l: library.TidyLibrary, d: library.TidyUp, act: TidyActions, review: library.TidyBook[] | null, pick: (t: TidyTab) => void): Todo[] {
  if (!l.found) return [];
  const k = l.kind, out: Todo[] = [];
  const scan = last(l, 'scan')?.result;
  if (k === 'music') {
    // Songs that read differently from before with nobody having touched them (the guard, a few a day).
    const hurt = l.damaged || [];
    if (hurt.length) {
      const song = (p: string) => (p.split(/[\\/]/).pop() || p).replace(/\.[^.]+$/, '');
      out.push({ kind: k, look: true, front: true, title: `${count(hurt.length, 'song')} may be damaged`, sub: hurt.slice(0, 3).map(song).join(', ') + (hurt.length > 3 ? `, and ${hurt.length - 3} more` : ''),
        hint: 'Changed on the drive by itself. A backup may still have the good one.',
        go: { label: 'Look…', quiet: true, run: () => act.ask({ title: `${count(hurt.length, 'song')} may be damaged`, action: hurt.length > 1 ? 'They play fine' : 'It plays fine',
          lead: 'Play each to the end. If one skips, bring it back from a backup: this goes away by itself.',
          steps: [...hurt.slice(0, 6), ...(hurt.length > 6 ? [`And ${hurt.length - 6} more`] : [])], go: () => act.run('music', 'fine') }) } });
    }
    const run = last(l, 'run')?.result, files = n(scan?.files), songs = n(run?.in_library);
    const swap = () => act.ask({
      title: 'Swap in your tidy library?', action: 'Swap in',
      lead: `${songs ? count(songs, 'song') + ' are ready. ' : ''}It takes about a minute, and you can undo it until you free the space.`,
      steps: ['Pause the apps that use your music (Navidrome, beets, Lidarr)', 'Back up Navidrome: plays, favourites, and playlists', "Clear Navidrome's artwork cache, so covers don't show as blank records", 'Swap the folders: your old library is kept as a hidden backup', 'Start everything again: Navidrome rescans on its own'],
      go: () => act.run('music', 'finalize', [], true),
    });
    const free = () => act.ask({
      title: 'Free the space?', action: 'Free the space', twice: true,
      lead: `Every song is checked first. Then the old library and the duplicates set aside go to ${d.trash}; after that, the swap can't be undone from here.`,
      keep: ['Your new library and everything Navidrome shows', 'The Navidrome backup from the swap', "Songs that weren't imported or couldn't be read, in the reports folder"],
      go: () => act.run('music', 'free-space'),
    });
    const step: Record<string, Todo> = {
      new: { step: true, kind: k, title: 'Look at your music first', sub: '', hint: 'A scan reads every song and changes nothing', go: { label: 'Scan', run: () => act.run('music', 'scan') } },
      scanned: { step: true, kind: k, title: `Build a tidy copy of ${files ? count(files, 'song') : 'your music'}`, sub: '', hint: 'Your originals stay as they are, and Navidrome keeps playing', go: { label: 'Build', onHost: hostOnlyJob('music', 'run'), run: () => act.run('music', 'run') } },
      built: { step: true, kind: k, title: 'Swap in your tidy library', sub: songs ? count(songs, 'song') + ' ready' : '', hint: 'Navidrome is paused and backed up first', go: { label: 'Swap in…', onHost: hostOnlyJob('music', 'finalize'), run: swap } },
      swapped: { step: true, look: true, front: true, kind: k, title: 'Check nothing went missing', sub: '', hint: 'Every song in the old library is looked for in the new one', go: { label: 'Check', run: () => act.run('music', 'verify') } },
      verified: { step: true, kind: k, title: 'Free the old music library', sub: 'Every song made it', hint: n(run?.set_aside) ? `${lead(count(n(run?.set_aside), 'copy', 'copies'))} set aside go with it, to ${d.trash}` : undefined, go: { label: 'Free it…', run: free, risky: true, onHost: hostOnlyJob('music', 'free-space') } },
    };
    // A check that found songs missing: said, with what's short, and both ways on (the old library is still kept).
    const ver = last(l, 'verify');
    if (l.stage === 'swapped' && ver && !ver.ok && n(ver.result?.missing) > 0) {
      const short = ((ver.result?.artists_with_fewer || []) as { artist: string; fewer: number; folder_missing?: boolean }[]);
      const who = short.slice(0, 3).map((a) => a.folder_missing ? `${a.artist} (all of it)` : `${a.artist} (${a.fewer} fewer)`).join(', ') + (short.length > 3 ? `, and ${short.length - 3} more` : '');
      out.push({ kind: k, title: `${count(n(ver.result!.missing), 'song')} didn't make it into the new library`, warn: true,
        sub: `${who ? who + ' · ' : ''}Your old library is still kept, so nothing is lost: put it back, or check again once they're in`,
        go: { label: 'Put the old library back…', quiet: true, onHost: hostOnlyJob('music', 'undo'), run: () => act.ask({ title: 'Put the old library back?', action: 'Put it back', lead: 'Navidrome is paused while the folders swap back, exactly as they were.', go: () => act.run('music', 'undo', [], true) }) } });
      out.push({ kind: k, title: 'Check again', sub: '', hint: 'Every song in the old library is looked for in the new one', go: { label: 'Check', run: () => act.run('music', 'verify'), quiet: true } });
    } else if (step[l.stage]) out.push(step[l.stage]);
    const lyr = last(l, 'lyrics')?.result;
    // Only songs not yet asked about: those LRCLIB had nothing for wait a month before they're asked again. Songs whose
    // lyrics carry a translation after a caret on each line (two languages on one line) are set apart by the same job.
    const none = n(lyr?.none), apart = n(lyr?.to_clean);
    const notOn = n(lyr?.not_found) ? ` · ${count(n(lyr!.not_found), 'song')} without online lyrics yet` : '';
    // Setting lyrics right is done on this computer (--tidy): it never waits for LRCLIB, which thousands of songs would.
    if (lyr && apart > 0) out.push({ kind: 'lyrics', title: `${count(apart, 'song')} show two languages on one line`, sub: '', go: { label: 'Tidy lyrics', onHost: hostOnlyJob('music', 'lyrics'), run: () => act.run('music', 'lyrics', ['--tidy']) } });
    if (lyr && none > 0) out.push({ kind: 'lyrics', title: `${count(none, 'song')} could get lyrics`, sub: notOn.replace(/^ · /, ''), go: { label: 'Add lyrics', onHost: hostOnlyJob('music', 'lyrics'), run: () => act.run('music', 'lyrics') } });
    // A check from before Tidy Up counted those: one more, which changes nothing, finds them.
    // Never checked: say so on Overview too (it was on the Music tab only, so lyrics seemed to have no option at all).
    if (!lyr) out.push({ kind: 'lyrics', title: 'See how many songs have lyrics', sub: '', go: { label: 'Check lyrics', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
    if (lyr && lyr.to_clean === undefined && none === 0) out.push({ kind: 'lyrics', title: 'Look over the lyrics again', sub: '', go: { label: 'Check lyrics', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
  } else if (k === 'movies' || k === 'tv') {
    const c = l.counts || {}, bloated = n(c.bloated), withTdarr = n(c.queued) + n(l.waiting);
    const reasons = Object.keys((scan?.reasons || {}) as Record<string, number>).slice(0, 2).map((r) => r.replace(/\b([Hh])\.?26([45])\b/g, 'H.26$2')).join(', ');
    if (!scan) out.push({ kind: k, title: `Look at your ${k === 'tv' ? 'shows' : 'films'} first`, sub: '', go: { label: 'Scan', run: () => act.run(k, 'scan') } });
    else if (bloated && !d.tdarr?.[k]) out.push({ kind: k, title: `Set up Tdarr to shrink ${things(k, bloated)}`, sub: '', gain: n(scan.saving), go: { label: 'Set up Tdarr', run: () => act.run('tdarr', 'setup', ['--apply']) } });
    else if (bloated) out.push({ kind: k, title: `Shrink ${things(k, bloated)}`, sub: reasons ? lead(reasons) : '', gain: n(scan.saving), go: { label: 'Shrink', onHost: hostOnlyJob(k, 'run'), run: () => act.run(k, 'run') } });
    // The same film or episode twice, as the last scan found (until the extras are removed).
    const dupes = n(scan?.duplicates), dd = last(l, 'dedupe'), scanned = last(l, 'scan');
    if (dupes && !(dd?.ok && scanned && dd.at > scanned.at)) {
      const list = ((scan?.duplicate_list || []) as { keep: string; extra: string[] }[]);
      const extras = list.reduce((t, x) => t + x.extra.length, 0) || dupes;
      const file = (p: string) => p.split(/[\\/]/).pop() || p;
      out.push({ kind: k, fixAll: true, title: `${lead(things(k, dupes))} ${dupes === 1 ? 'is' : 'are'} in the library twice`, sub: '', gain: n(scan?.duplicate_bytes),
        go: { label: 'Remove extras…', risky: true, onHost: hostOnlyJob(k, 'dedupe'), run: () => act.ask({
          title: 'Put the extra copies in the Trash?', action: 'Put them in the Trash',
          lead: `${count(extras, 'copy', 'copies')}, each checked again first: one changed since the scan, or of another length, stays. They go to ${d.trash}, never straight away.`,
          steps: [...list.slice(0, 4).map((x) => `${x.extra.map(file).join(' and ')} ${x.extra.length === 1 ? 'goes' : 'go'}; ${file(x.keep)} stays`), ...(list.length > 4 ? [`And ${things(k, list.length - 4)} more`] : [])],
          go: () => act.run(k, 'dedupe', [], true),
        }) } });
    }
    // Copies a shrink cut short left beside their originals (the owner, Dec 21: keep the originals), until cleared.
    const left = n(scan?.leftovers), lo = last(l, 'leftovers');
    if (left && !(lo?.ok && scanned && lo.at > scanned.at)) {
      const list = ((scan?.leftover_list || []) as { copy: string; original: string }[]);
      const file = (p: string) => p.split(/[\\/]/).pop() || p;
      out.push({ kind: k, title: `${count(left, 'unfinished shrink')}`, sub: '', gain: n(scan?.leftover_bytes),
        hint: 'A smaller copy beside its original, left when a shrink was cut short. Both play.',
        go: { label: 'Keep originals…', risky: true, onHost: hostOnlyJob(k, 'leftovers'), run: () => act.ask({
          title: 'Keep the originals?', action: 'Put the copies in the Trash',
          lead: `${count(left, 'copy', 'copies')} go to ${d.trash}, each only once its original still plays and is the same length. Undo puts them back.`,
          steps: [...list.slice(0, 4).map((x) => `${file(x.copy)} goes; ${file(x.original)} stays`), ...(list.length > 4 ? [`And ${list.length - 4} more`] : [])],
          go: () => act.run(k, 'leftovers', [], true),
        }) } });
    }
    // What was let go on the phone or here (Keep or let go), until it's in the Trash.
    const going = l.going || [];
    if (going.length) {
      const what = (m: number) => count(m, k === 'tv' ? 'show' : 'film'), bytes = going.reduce((t, g) => t + g.size, 0);
      out.push({ kind: k, title: `${what(going.length)} to let go`, sub: going.slice(0, 3).map((g) => g.title).join(', ') + (going.length > 3 ? `, and ${going.length - 3} more` : ''), gain: bytes,
        go: { label: 'Let go…', risky: true, onHost: hostOnlyJob(k, 'letgo'), run: () => act.ask({
          title: `Put ${what(going.length)} in the Trash?`, action: 'Put them in the Trash',
          lead: `${lead(diskBytes(bytes))}, to ${d.trash}. ${k === 'tv' ? 'Sonarr' : 'Radarr'} stops looking for ${going.length === 1 ? 'it' : 'them'}. Undo puts ${going.length === 1 ? 'it' : 'them'} back.`,
          steps: [...going.slice(0, 8).map((g) => `${g.title} · ${diskBytes(g.size)}`), ...(going.length > 8 ? [`And ${going.length - 8} more`] : [])],
          go: () => act.run(k, 'letgo', going.map((g) => g.id), true),
        }) } });
    }
    // What Jellyfin shows with no poster (the scan asks it), until it's been asked to look again.
    const bare = n(scan?.posterless), asked = last(l, 'posters');
    if (bare && !(asked?.ok && scanned && asked.at > scanned.at)) {
      const names = ((scan?.posterless_list || []) as string[]);
      out.push({ kind: k, title: `${count(bare, k === 'tv' ? 'show' : 'film')} ${bare === 1 ? 'has' : 'have'} no poster in Jellyfin`, sub: names.slice(0, 3).join(', ') + (bare > 3 ? `, and ${bare - 3} more` : ''),
        go: { label: 'Fetch posters', quiet: true, run: () => act.run(k, 'posters') } });
    }
    // The last look at Tdarr's work couldn't reach it (paused on battery, or stopped): said, rather than a row that seems stuck.
    const away = tdarrAway(l), sh = l.shrinking;
    if (withTdarr) out.push({ kind: k, title: `Making ${things(k, withTdarr)} smaller`, warn: away, shrink: true,
      sub: away ? "Tdarr isn't answering, so nothing is shrinking: it's paused on battery until this computer is plugged in, or stopped (start it from Home)"
        : [sh?.on[0]?.name, sh?.doneAt ? `all done in ${about(sh.doneAt - Date.now() / 1000)}` : ''].filter(Boolean).join(' · '),
      go: { label: 'Apply smaller files', onHost: hostOnlyJob(k, 'collect'), run: () => act.run(k, 'collect'), quiet: true } });
  } else if (k === 'books') {
    const rv = last(l, 'review');
    // Before the review's list is read (it is, on the Books tab), its count says how many.
    const changing = review ? review.filter((b) => !b.held).map((b) => b.title) : [];
    const many = review ? changing.length : Math.max(0, n(rv?.result?.changes) - ((rv?.result?.held as unknown[]) || []).length);
    // A folder of books with no Calibre library (no metadata.db): made first, or nothing else here can read them.
    if (l.noCalibre) {
      const many = n(l.loose);
      if (many) out.push({ kind: k, title: `Make a Calibre library from your ${things(k, many)}`, sub: '',
        go: { label: 'Make it…', onHost: hostOnlyJob('books', 'build'), run: () => act.ask({ title: `Make a Calibre library from ${things(k, many)}?`, action: 'Make it',
          lead: `Calibre adds each book with the details and cover beside it. Calibre-Web is paused meanwhile. Nothing is deleted: your books' folders move to "${l.folder.split(/[\\/]/).pop()} (before Calibre)" beside it, and stay there until you've looked.`,
          steps: ['Their folders move aside, on the same drive', 'Calibre adds each one as a book, its formats together', 'Every book is counted in before it says done'],
          go: () => act.run('books', 'build', [], true) }) } });
      else out.push({ kind: k, title: 'Not a Calibre library yet', sub: 'No books in folders of their own were found here: put each book in a folder of its own, or point Books at your Calibre library in Settings', warn: true });
      return out;
    }
    // A review that came back with nothing to change is the answer: no "Look over your books" beside "Every book already looks tidy".
    if (!rv && !(review && !changing.length)) out.push({ kind: k, fixAll: true, title: 'Look over your books', sub: '', go: { label: 'Review', run: () => act.review() } });
    else if (many && !reviewApplied(l)) out.push({ kind: k, fixAll: true, title: `${things(k, many)} could look tidier`, sub: changing.length ? changing.slice(0, 2).join(', ') + (changing.length > 2 ? `, and ${changing.length - 2} more` : '') : '', go: { label: 'Look…', run: () => act.review() } });
  } else if (k === 'audiobooks') {
    if (!scan) out.push({ kind: k, title: 'Look at your audiobooks first', sub: '', go: { label: 'Scan', run: () => act.run('audiobooks', 'scan') } });
    else if (n(scan.books)) out.push({ kind: k, title: `Merge ${things(k, n(scan.books))}`, sub: `${count(n(scan.files), 'file')} into one .m4b each, with chapters and one cover`, gain: n(scan.saving), go: { label: 'Merge', onHost: hostOnlyJob('audiobooks', 'run'), run: () => act.run('audiobooks', 'run') } });
    // Nothing split: said with how many are whole, rather than a bare nought.
    else if (n(scan.whole)) out.push({ kind: k, title: `All ${things(k, n(scan.whole))} are one file each`, sub: 'Nothing to merge' });
    // Matching through Audiobookshelf, where it's set up (its podcasts are looked at): offered until the first match,
    // then the books it wasn't sure of, each with why.
    const m = last(l, 'match')?.result, waiting = n(m?.waiting);
    if (d.podcasts && !m) out.push({ kind: k, title: 'Match titles, authors and covers', sub: '', hint: 'Through Audiobookshelf. Undo puts them back.', go: { label: 'Match', run: () => act.run('audiobooks', 'match') } });
    else if (waiting) {
      const list = (m?.needs || []) as { title: string; why: string }[];
      out.push({ kind: k, look: true, title: `${count(waiting, 'book')} ${waiting === 1 ? 'needs' : 'need'} a look`,
        sub: list.slice(0, 3).map((b) => `${b.title}: ${b.why.toLowerCase()}`).join(' · ') + (waiting > 3 ? ` · and\u00a0${waiting - 3}\u00a0more` : ''),
        hint: "Audiobookshelf wasn't sure of these. Fix them there, then match again.", go: { label: 'Match again', quiet: true, run: () => act.run('audiobooks', 'match') } });
    }
  } else if (k === 'comics') {
    // Comic Vine's key first (Settings › Library); then a check, which changes nothing; then the filing, Mac only.
    const check = () => act.run('comics', 'scan');
    const filed = last(l, 'file');
    const sinceFiled = !!(scan && filed?.ok && n(filed.result?.filed) > 0 && Date.parse(filed.at) > Date.parse(last(l, 'scan')!.at));
    if (!l.comicVineKey) {
      out.push({ kind: k, title: 'Add a Comic Vine key', sub: '', hint: "Free from Comic Vine's API page, signed in. Each comic is matched against Comic Vine with it.", go: act.comicKey && { label: 'Add key…', free: true, run: act.comicKey } });
      return out;
    }
    if (!scan || scan.skipped) {
      out.push({ kind: k, title: 'Check your comics against Comic Vine', sub: '', hint: 'Each comic and manga volume is matched. Nothing on disk changes.', go: { label: 'Check', run: check } });
      return out;
    }
    if (n(scan.left)) out.push({ kind: k, title: `${count(n(scan.left), 'comic')} left to check`, sub: '', hint: 'Comic Vine allows 200 lookups an hour: each check carries on where the last one stopped.', go: { label: 'Carry on', run: check } });
    const ready = sinceFiled ? 0 : n(scan.to_file ?? scan.to_move);
    if (ready) {
      out.push({ kind: k, title: `File ${count(ready, 'comic')}`, sub: '', hint: "A folder for each series, its issues numbered (manga by volume), Comic Vine's details written in. Undo puts them back.",
        go: { label: 'File…', onHost: hostOnlyJob('comics', 'file'), run: () => act.ask({ title: `File ${count(ready, 'comic')}?`, action: 'File them',
          lead: 'Your originals are kept, and Undo puts every one back where it was.',
          steps: ["Copy each one, with Comic Vine's details written in (a .cbr becomes a .cbz)", 'Pause the apps that read your comics (Komga, Kavita)', 'Move the originals aside and the copies in', 'Start them again, and ask them to rescan'],
          go: () => act.run('comics', 'file', ['--apply'], true) }) } });
    }
    const waiting = n(scan.waiting);
    if (waiting) {
      // One entry a series, however many of its comics wait: forty of one read as one thing to fix.
      const groups = (scan.groups || ((scan.needs || []) as object[]).map((c) => ({ ...c, n: 1 }))) as { series: string; issue?: string; why: string; n: number }[];
      const more = groups.length - 3;
      out.push({ kind: k, look: true, title: `${count(waiting, 'comic')} ${waiting === 1 ? 'needs' : 'need'} a look`,
        sub: groups.slice(0, 3).map((g) => `${g.series}${g.n > 1 ? ` (${g.n})` : g.issue ? ' #' + g.issue : ''}: ${g.why.toLowerCase()}`).join(' · ') + (more > 0 ? ` · and\u00a0${more}\u00a0more` : ''),
        // Check again is the card's own, above: no second one here.
        hint: "Comic Vine wasn't sure of these. Name each by its series, number and year, then check again." });
    }
  }
  return out;
}

/** Whose lines a tab's Recently done shows: its own, and music's lyrics. */
export const ours = (tab: string, kind: string) => kind === tab || (tab === 'music' && kind === 'lyrics');

/** The tools a library needs (a check's needs): ffmpeg for films and TV, Calibre's for books; Python for every one, a newer one for music. */
export const toolFor: Record<string, string[]> = { all: [...LIBRARIES], video: ['movies', 'tv'], books: ['books'], music: ['music'] };
const TOOLS = new Set(['python', 'music-python', 'ffmpeg', 'calibredb']);

/** A fix without its own "Install Python 3: " at the start, which the row's title already says. */
const dropTitle = (fix: string, name: string) => (fix.toLowerCase().startsWith(`install ${name.toLowerCase()}: `) ? fix.slice(`install ${name}: `.length) : fix);

/** The tools missing, in one row: "Install Python 3 and ffmpeg", each one's fix under it, and Install when the app can
 * fetch one (ffmpeg, music's Python). only: the libraries they're for (a tool no library here needs yet isn't asked for). */
export function toolsRow(d: library.TidyUp, act: TidyActions, only: (needs: string) => boolean): Todo[] {
  const missing = d.checks.filter((c) => !c.ok && TOOLS.has(c.id) && only(c.needs || ''));
  if (!missing.length) return [];
  const short: Record<string, string> = { ffmpeg: 'ffmpeg' }; // "ffmpeg and ffprobe" in a list of three reads badly
  const names = missing.map((c) => short[c.id] || c.name);
  const listed = names.length === 1 ? names[0] : names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1];
  const fetch = missing.find((c) => c.install);
  const alone = missing.length === 1 ? missing[0].id : '';
  return [{ kind: 'machine', title: `Install ${listed}`, warn: true,
    // Each one's fix, without its own "Install Python 3:" (the row's title says that).
    sub: missing.map((c) => (missing.length > 1 ? `${short[c.id] || c.name}: ` : '') + dropTitle(c.fix || c.note || '', short[c.id] || c.name)).join(' · '),
    go: fetch ? { label: names.length > 1 ? `Install ${short[fetch.id] || fetch.name}` : 'Install', run: () => act.install(undefined, fetch.install) }
      : alone === 'calibredb' ? { label: 'Get Calibre', run: () => act.open('https://calibre-ebook.com/download'), quiet: true }
        : alone === 'music-python' ? { label: 'Get Python', run: () => act.open('https://www.python.org/downloads/'), quiet: true } : undefined }];
}

/** Of those, what holds things up or only you can say: Library's front page has these. The rest are on their library's page. */
export const frontNeeds = (list: Todo[]) => list.filter((t) => t.warn || t.away || t.front);

export function needsFor(d: library.TidyUp, act: TidyActions, review: library.TidyBook[] | null, pick: (t: TidyTab) => void): Todo[] {
  const drive = d.checks.find((c) => c.id === 'drive' && !c.ok);
  const root = drive?.note?.replace(/ isn't there$/, '') || '';
  // Hidden, or never set up: not asked about (Not set up is said on its tile and tab).
  const away = d.libraries.filter((l) => !l.found && !l.hidden && !l.notSetUp);
  const onIt = root ? away.filter((l) => l.folder === root || l.folder.startsWith(root.replace(/[\\/]$/, '') + '/') || l.folder.startsWith(root.replace(/[\\/]$/, '') + '\\')) : [];
  const listed = (ls: library.TidyLibrary[]) => { const w = ls.map((l) => names[l.kind]); return w.length === 1 ? w[0] : w.slice(0, -1).join(', ') + ' and ' + w[w.length - 1]; };
  const plug: Todo[] = drive ? [{ kind: 'machine', warn: true, away: true, title: `Plug in ${drive.name.replace(/^The /, 'the ')}`,
    sub: onIt.length ? `${listed(onIt)} ${onIt.length === 1 ? 'is' : 'are'} on it` : root,
    hint: `${onIt.length ? root + '. ' : ''}Each library shows up once it's back; or choose the folder your media is in.`,
    go: { label: 'Choose another…', onHost: remote(), run: () => act.places(true), quiet: true } }] : [];
  // Not on the missing drive: the folder itself is gone from a drive that's here (moved or renamed): choosing where the libraries live is the fix.
  // Comics is optional (its folder comes with Komga or Kavita): one never used isn't asked about.
  const gone: Todo[] = away.filter((l) => !onIt.includes(l) && !(l.kind === 'comics' && !Object.keys(l.last || {}).length)).map((l) => ({ kind: l.kind, title: `${names[l.kind]}: folder not found`, sub: l.folder, hint: 'Its drive is plugged in: moved or renamed?', warn: true, away: true,
    go: { label: 'Choose another…', onHost: remote(), run: () => act.places(true), quiet: true } }));
  // A tool only a library that's away needs waits for it: with the drive unplugged, only Python is asked for.
  const here = new Set(d.libraries.filter((l) => l.found).map((l) => l.kind));
  const tools = toolsRow(d, act, (needs) => needs === 'all' || (toolFor[needs] || []).some((k) => here.has(k)));
  const machine: Todo[] = d.checks.filter((c) => !c.ok && c.needs && c.id !== 'drive' && !TOOLS.has(c.id)).map((c) => ({ kind: 'machine', title: c.name, sub: `${c.note}. ${c.fix}`, warn: true }));
  return [...plug, ...tools, ...machine, ...present(d).flatMap((k) => todosFor(lib(d, k), d, act, review, pick)).filter((t) => !(act.fix && t.fixAll)), ...gone];
}
