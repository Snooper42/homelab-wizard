// Library's example state.
// Tidy Up: a music library swapped in and checked, films waiting to shrink,
// and what the last weeks did (app/tidy.go's TidyUp).
const tidyAt = (h) => new Date(Date.now() - h * 3600e3).toISOString();
/** Yesterday at 3:04 AM, this machine's time: a job that started before last midnight. */
const tidyYesterday = () => { const d = new Date(); d.setDate(d.getDate() - 1); d.setHours(3, 4, 0, 0); return d.toISOString(); };
const tidyRun = (action, h, result, ok = true) => ({ action, ok, exit: ok ? 0 : 1, at: tidyAt(h), result });
// What Tdarr is shrinking of the films, as Collect last read its worker a minute ago (app/tidy.go's TidyShrinking): one
// film 40% in with half an hour to go, three after it at 50 minutes each. Its times are read when a check sends the mock
// (getters), not when this file loads: the whole run takes long enough to move "30 min left".
const tidyNow = () => Date.now() / 1000;
const shrinking = { get at() { return tidyNow() - 60; }, left: 4, each: 3000, get doneAt() { return tidyNow() + 1800 + 3 * 3000; },
  on: [{ name: 'Heat (1995)', percent: 40, get doneAt() { return tidyNow() + 1800; } }] };
const tidy = {
  libraries: [
    { kind: 'music', folder: '/Volumes/Hobbies/music', found: true, stage: 'verified', freed: 0, inUse: 'its clean-up is part-way', last: {
      scan: tidyRun('scan', 60, { files: 13990 }), run: tidyRun('run', 40, { in_library: 13932, set_aside: 68, needs_attention: '/Users/you/Homelab/reports/media/Music - Needs Attention' }),
      finalize: tidyRun('finalize', 30, {}), verify: tidyRun('verify', 2, { original: 14000, new: 13932, set_aside: 68, missing: 0 }), genres: tidyRun('genres', 2, { applied: 27 }),
      lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, plain: 2210, none: 2402, instrumental: 200 }),
      'genre-counts': tidyRun('genre-counts', 2, { songs: 13932, unplaced: 0, genres: { Rock: 3120, 'Hip-Hop': 2480, Pop: 2010, Electronic: 1650, Jazz: 1390, 'Soul & R&B': 1120, Classical: 640, Folk: 520, Metal: 410, Country: 300, Reggae: 160, Blues: 80, Latin: 40, World: 12 } }) },
      size: 520e9 },
    { kind: 'books', folder: '/Volumes/Hobbies/Books', found: true, stage: 'reviewed', freed: 0, inUse: 'its review waits on you', size: 12e9, last: { review: tidyRun('review', 1, { books: 412, changes: 3, held: [77] }) } },
    { kind: 'movies', folder: '/Volumes/Hobbies/movies', found: true, stage: 'scanned', freed: 412e9, counts: { lean: 310, bloated: 42, queued: 3 }, waiting: 1, size: 1.4e12, shrinking, inUse: 'it is being shrunk',
      last: { scan: tidyRun('scan', 3, { files: 355, bloated: 45, saving: 380e9, reasons: { 'video is H264': 41, 'uncompressed or lossless audio': 12, '2 extra audio tracks': 9 } }),
        'genre-counts': tidyRun('genre-counts', 3, { items: 352, unplaced: 0, each: true, source: 'Jellyfin', genres: { Drama: 88, Action: 71, Comedy: 60, Thriller: 52, 'Science Fiction': 38, Animation: 24, Horror: 12, Documentary: 7 } }) } },
    { kind: 'tv', folder: '/Volumes/Hobbies/tv', found: true, stage: 'new', freed: 0, size: 820e9 },
    { kind: 'audiobooks', folder: '/Volumes/Hobbies/audiobooks', found: false, stage: 'new', freed: 0 },
    // Comics: no folder yet (it comes with Komga or Kavita), never used, so nothing asks about it.
    { kind: 'comics', folder: '/Volumes/Hobbies/comics', found: false, stage: 'new', freed: 0, notSetUp: true },
  ],
  // Games: RomM's ROMs, counted by platform (read only).
  games: { folder: '/Volumes/Hobbies/games', found: true, games: 1342, size: 4.2e9, platforms: [{ slug: 'snes', games: 412 }, { slug: 'psx', games: 288, bios: 3 }, { slug: 'gba', games: 251 }, { slug: 'n64', games: 140 }, { slug: 'genesis', games: 133 }, { slug: 'ps2', games: 76 }, { slug: 'dc', games: 42 }] },
  // Podcasts: Audiobookshelf's folder, a folder each (read only).
  podcastsFolder: { folder: '/Volumes/Hobbies/podcasts', found: true, podcasts: 12, episodes: 2140, size: 40.3e9 },
  activity: [
    { at: tidyAt(30), kind: 'music', text: 'Cleaned library swapped in', sub: 'Navidrome paused and backed up' },
    { at: tidyAt(28), kind: 'music', text: 'Navidrome tidied', sub: '558 missing entries removed, full scan' },
    { at: tidyAt(2), kind: 'music', text: 'Nothing went missing', sub: '14,000 songs before = 13,932 songs + 68 songs set aside' },
    { at: tidyAt(1), kind: 'movies', text: 'Movies shrunk', sub: '12 files replaced', action: 'collect', freed: 412e9 },
  ],
  freed: 412e9,
  checks: [
    { id: 'python', name: 'Python 3', ok: true, note: 'Python 3.12', needs: 'all' },
    { id: 'drive', name: 'The Hobbies drive', ok: true, note: '/Volumes/Hobbies', needs: 'all' },
    { id: 'runtime', name: 'Docker', ok: true, note: 'Running' },
    { id: 'gpu', name: 'Graphics for transcoding', ok: true, note: 'None found: Tdarr transcodes on the processor (slower, same result)' },
    { id: 'power', name: 'Power', ok: true, note: 'Plugged in', needs: 'heavy' },
    { id: 'ffmpeg', name: 'ffmpeg and ffprobe', ok: true, note: 'Installed', needs: 'video' },
    { id: 'ffsubsync', name: 'ffsubsync (subtitle timing)', ok: false, note: 'Not installed', fix: 'pip install ffsubsync: subtitles are kept either way, aligned only with it' },
    { id: 'calibredb', name: "Calibre's tools", ok: true, note: 'Installed', needs: 'books' },
  ],
  inbox: { folders: ['/Users/you/Downloads', '/Volumes/Hobbies/downloads'], when: 'arrive', watching: true,
    last: tidyRun('scan', 0.2, { filed: { movies: ['/Volumes/Hobbies/movies/Heat (1995)/Heat (1995).mkv'], music: ['/Volumes/Hobbies/music/Radiohead/OK Computer (1997)'] }, waiting: [{ path: '/Users/you/Downloads/Dune.Part.Two.2024.2160p', why: 'still downloading' }] }) },
  settings: { TIDY_UP: 'true', TIDY_VIDEO_CODEC: 'hevc', TIDY_KEEP_LANGUAGES: 'eng', TIDY_LYRICS: 'embed' }, mediaRoot: '/Volumes/Hobbies',
  reports: '/Users/you/Homelab/reports/media', trash: 'the Trash', tdarr: { movies: 'tidyup-movies', tv: 'tidyup-tv' },
  drive: { name: 'Hobbies', free: 1.2e12, total: 4e12 },
};
// Tdarr away (paused on battery, or stopped): the films' last Collect could not reach it.
// Library's last look at Audiobookshelf's podcasts (app/tidy.go's TidyUp.podcasts): nine, all keeping up; one whose
// feed stopped answering; and Audiobookshelf itself stopped. With the audiobooks' folder there, so the tab shows its cards.
const podTidy = (result, ok = true) => ({ ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)),
  podcasts: { ...tidyRun('tend', 0.2, result, ok), ...(ok ? {} : { why: "Audiobookshelf isn't answering at http://localhost:13378" }) },
  activity: [...tidy.activity, { at: tidyAt(0.5), kind: 'podcasts', text: 'Podcast episodes caught up', sub: '3 episodes · The Daily' }] });
const podsUp = podTidy({ podcasts: 9, fetched: [], put_back: [], behind: [] });
const podsBehind = podTidy({ podcasts: 9, fetched: [], put_back: ['Hardcore History'], behind: [{ title: 'Hardcore History', why: 'Feed not answering' }, { title: 'The Daily', why: "1 episode won't download" }] });
const podsDown = podTidy({}, false);
// Audiobooks matched through Audiobookshelf (L2): set up (its podcasts are looked at), the folder there, every book whole;
// with the last match's result, and lines for Recently done.
const absTidy = (match, activity = []) => { const t = podsUp; return { ...t, activity: [...t.activity, ...activity],
  libraries: t.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, last: { scan: tidyRun('scan', 3, { books: 0, files: 0, whole: 40 }), ...(match ? { match } : {}) } } : l)) }; };
const absNeeds = tidyRun('match', 1, { matched: 3, waiting: 4, known: 12, needs: [{ title: 'Leviathan Wakes', author: 'James S.A. Corey', why: 'Title differs', found: "Caliban's War by James S. A. Corey" },
  { title: 'The Hobbit', author: 'J.R.R. Tolkien', why: 'Author differs', found: 'The Hobbit by Bilbo Baggins' }, { title: 'Untitled 03', author: '', why: 'No match', found: '' }, { title: 'Zoo', author: '', why: 'No author to check', found: 'Zoo by James Patterson' }] });
const absMatched = absTidy(absNeeds, [{ at: tidyAt(1), kind: 'audiobooks', text: 'Audiobooks matched', sub: '3 books through Audiobookshelf', action: 'match' }]);
// Comics (L4): the folder there, with or without Comic Vine's key; a check that matched most, with some that need a look
// and some left for the next hour; ComicTagger missing (nothing to install); collected editions that wait, by series; and filed, with Undo in Recently done.
const comicsNeeds = [{ file: 'Watchman 001 (1986).cbz', series: 'Watchman', issue: '1', why: 'Series differs', found: 'Watchmen (1986)' },
  { file: 'Saga 099 (2012).cbz', series: 'Saga', issue: '99', why: 'No such issue', found: 'Saga (2012)' },
  { file: 'Batman 404.cbz', series: 'Batman', issue: '404', why: 'Several series', found: 'Batman (1940), Batman (2011), Batman (2016)' },
  { file: 'Untitled scan.cbz', series: 'Untitled scan', issue: '', why: 'No issue number', found: '' }];
const comicsScan = (more = {}, h = 2) => tidyRun('scan', h, { files: 240, matched: 212, to_move: 188, to_file: 196, known: 9, waiting: 4, left: 0, needs: comicsNeeds, calls: 140, ...more });
// A check waiting, or comics filed (Undo), are work under way: the Mac sends why it can't be hidden (internal/library's inUse).
const comicsTidy = (lib = {}, extra = {}) => ({ ...tidy, ...extra, libraries: tidy.libraries.map((l) => (l.kind === 'comics' ? { ...l, found: true, size: 96e9, comicVineKey: true, notSetUp: false,
  ...(lib.stage === 'scanned' || lib.stage === 'filed' ? { inUse: 'its Comic Vine check waits on you' } : {}), ...lib } : l)) });
const comicsNoKey = comicsTidy({ comicVineKey: false });
const comicsUnchecked = comicsTidy();
const comicsChecked = comicsTidy({ stage: 'scanned', last: { scan: comicsScan() } });
const comicsLeft = comicsTidy({ stage: 'scanned', last: { scan: comicsScan({ left: 60, matched: 120, to_file: 112 }) } });
const comicsNoTagger = comicsTidy({ stage: 'scanned', last: { scan: comicsScan() } },
  { checks: [...tidy.checks, { id: 'comictagger', name: 'ComicTagger', ok: false, note: 'Not installed', fix: 'Optional: Library files comics without it' }] });
const comicsBooks = comicsTidy({ stage: 'scanned', last: { scan: comicsScan({ files: 136, matched: 88, to_file: 88, waiting: 48, groups: [{ series: 'Batman', issue: '2', why: 'Collected edition', n: 41 }, { series: 'Saga', issue: '99', why: 'No such issue', n: 1 },
  { series: 'Untitled scan', issue: '', why: 'No issue number', n: 4 }, { series: 'Zoo', issue: '1', why: 'No match', n: 2 }] }) } });
const comicsFiled = comicsTidy({ stage: 'filed', last: { scan: comicsScan({}, 3), file: tidyRun('file', 1, { filed: 196, skipped: [], applied: true, rescanned: ['komga'], waiting_for_own_scan: [] }) } },
  { activity: [...tidy.activity, { at: tidyAt(1), kind: 'comics', text: 'Comics filed', sub: '196 comics · Undo puts them back', action: 'file' }] });
// Games to file (the engine's own result, tools/media/games_organizer.py): some kept by series, one in two files, more than
// it lists, and one whose name is taken; then filed, with Undo; and a filing cut off part-way.
const gamesStand = (more = {}) => ({ to_file: 0, games: 1342, platforms: [{ folder: 'gba', name: 'Game Boy Advance', games: 251, to_file: 0 }, { folder: 'psx', name: 'PlayStation', games: 288, to_file: 0 }], moves: [], look: [], cut_off: false, can_undo: false, ...more });
const gamesBios = [{ folder: 'psx', state: 'complete', have: 3, of: 1, missing: [] }, { folder: 'gba', state: 'part', have: 0, of: 1, missing: ['gba_bios.bin'] },
  { folder: 'dc', state: 'part', have: 1, of: 3, missing: ['dc_flash.bin', 'naomi_boot.bin'] }, { folder: 'ps2', state: 'missing', have: 0, of: 1, missing: ['ps2-0200a-20040614.bin'] }];
const gamesPlan = { to_file: 212, platforms: [{ folder: 'gba', name: 'Game Boy Advance', games: 251, to_file: 210 }, { folder: 'psx', name: 'PlayStation', games: 288, to_file: 2 }],
  moves: [...Array.from({ length: 198 }, (_, i) => ({ name: `Mario Party Advance ${i + 1} (USA)`, platform: 'Game Boy Advance', from: 'roms/gba/Mario', to: `roms/gba/Mario Party Advance ${i + 1} (USA).zip`, files: 1 })),
    { name: 'Final Fantasy VII (USA)', platform: 'PlayStation', from: 'roms/psx/Final Fantasy', to: 'roms/psx/Final Fantasy VII (USA)', files: 4 },
    { name: 'The Legend of Heroes and a Very Long Subtitle That Goes On (Europe) (En,Fr,De)', platform: 'PlayStation', from: 'roms/psx/Legend of Heroes, all of them', to: 'roms/psx/x.chd', files: 1 }] };
const gamesTidy = (last, extra = {}) => ({ ...tidy, ...extra, games: { ...tidy.games, last } });
const gamesToFile = gamesTidy({ scan: tidyRun('scan', 1, gamesStand({ ...gamesPlan, look: [{ why: 'Another has its name already', n: 2, paths: ['roms/gba/Kirby/Kirby.zip', 'roms/gba/Old/Kirby.zip'] }] })) });
const gamesFiled = gamesTidy({ scan: tidyRun('scan', 2, gamesStand(gamesPlan)), file: tidyRun('file', 1, gamesStand({ applied: true, filed: 212, can_undo: true })) },
  { activity: [...tidy.activity, { at: tidyAt(1), kind: 'games', text: 'Games filed for RomM', sub: '212 games · Undo puts them back', action: 'file' }] });
const gamesUnseen = { ...gamesFiled, games: { ...gamesFiled.games, romm: 'off' } };
const gamesOld = { ...gamesFiled, games: { ...gamesFiled.games, last: { file: tidyRun('file', 50, gamesFiled.games.last.file.result) } } };
const gamesCut = gamesTidy({ scan: tidyRun('scan', 1, gamesStand({ cut_off: true })) });
const gamesBiosTidy = gamesTidy({ scan: tidyRun('scan', 1, gamesStand({ bios: gamesBios })) });
const gamesNeat = gamesTidy({ scan: tidyRun('scan', 1, gamesStand()) });
const tidyAway = { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, collect: { ...tidyRun('collect', 0.1, {}, false), why: "Tdarr isn't answering at http://localhost:8265: start it from Home (Tdarr), then try again. What's with it stays in its queue" } } } : l)) };
const tidyReview = [
  { id: 12, title: 'dune', changes: [{ field: 'title', old: 'dune', new: 'Dune', reason: 'case' }, { field: 'series', old: '', new: 'Dune', reason: 'online' }], cover: false, held: false },
  { id: 40, title: 'Project Hail Mary (Unabridged)', changes: [{ field: 'title', old: 'Project Hail Mary (Unabridged)', new: 'Project Hail Mary', reason: 'junk' }], cover: false, held: false },
  { id: 77, title: 'Untitled scan', changes: [{ field: 'tags', old: 'Misc', new: 'Fiction', reason: 'online' }], cover: false, held: true },
];
// Library on the mirror with what's Mac-only in each list: a download filed today (Undo), a song already in the library
// (Trash it, Show in Finder), and a books review applied (Undo the last apply).
const mirrorTidyBusy = { mirror: { host: 'Mac mini', os: 'darwin' }, tidy: { ...tidy,
  libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, stage: 'applied', last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2 }) } } : l)),
  today: [{ id: 'a1', kind: 'movies', title: 'Heat (1995)', where: 'Movies › Heat (1995)', did: ['renamed and filed'], from: '/Users/you/Downloads/Heat.1995.mkv', undo: true, at: tidyAt(2) }],
  needs: [{ path: '/Users/you/Downloads/01. Mustard - Intro.mp3', name: '01. Mustard - Intro.mp3', kind: 'music', why: 'Already in your library: Intro (Perfect Ten). Keep both, or Trash it.' }] } };

// Needs a look with downloads Radarr or Sonarr read otherwise, or don't know: both readings in the reason.
const arrNeeds = { ...tidy, needs: [
  { path: '/Users/you/Downloads/Heat.1986.1080p.BluRay.x264-GRP.mkv', name: 'Heat.1986.1080p.BluRay.x264-GRP.mkv', kind: 'movies', why: 'Radarr says Heat\u00a0(1995), not Heat\u00a0(1986).' },
  { path: '/Users/you/Downloads/The.Office.US.S02E04.720p.WEB.mkv', name: 'The.Office.US.S02E04.720p.WEB.mkv', kind: 'tv', why: 'Sonarr says The Office (US)\u00a0S02E03, not The Office US\u00a0S02E04.' },
  { path: '/Users/you/Downloads/Holiday.Clips.2019.mkv', name: 'Holiday.Clips.2019.mkv', kind: 'movies', why: 'Radarr finds no film Holiday Clips\u00a0(2019).' }] };

export { gamesBiosTidy, gamesCut, gamesFiled, gamesNeat, gamesOld, gamesToFile, gamesUnseen, comicsBooks, comicsChecked, comicsFiled, comicsLeft, comicsNoKey, comicsNoTagger, comicsUnchecked, absMatched, absNeeds, absTidy, arrNeeds, mirrorTidyBusy, podsBehind, podsDown, podsUp, podTidy, shrinking, tidy, tidyAt, tidyAway, tidyNow, tidyReview, tidyRun, tidyYesterday };
