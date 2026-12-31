// Fix all (homelab media fix), for Library's smokes and the layout check.
import { cleanupTidy, found as cleanup } from './library-cleanup.mjs';
import { tidyAt } from './library.mjs';

const parts = [['films-twice', 'movies', 3], ['films-names', 'movies', 12], ['episodes-names', 'tv', 41], ['music-names', 'music', 4], ['music-twice', 'music', 6], ['albums', 'music', 26], ['pictures', 'audiobooks', 36], ['series', 'audiobooks', 11], ['collections', 'audiobooks', 14], ['books', 'books', 18], ['film-series', 'movies', 9]];
const fixFound = { found: parts.map(([id, kind, n]) => ({ id, kind, n })), count: 180, needs: [] };
const fixUnlooked = { found: [], count: 0, needs: [], unlooked: true };
/** After an update: a new part was never looked at, beside what the last look found. */
const fixPartly = { found: fixFound.found.filter((x) => x.id !== 'series'), count: 169, needs: [], unlooked: true };
const fixTidyNow = { found: [], count: 0, needs: [] };
const fixDone = { found: [], count: 0, stuck: [
  { part: 'episodes-names', kind: 'tv', id: 'e1', name: 'the.bear.s01e03.720p.mkv', why: 'another file has that name' }, { part: 'episodes-names', kind: 'tv', id: 'e2', name: 'south.park.s26e05.mkv', why: 'Fixed, but it came back' }],
  needs: [{ id: 'artists', kind: 'music', n: 2 }, { id: 'books-held', kind: 'books', n: 1 }],
  last: { at: tidyAt(0.05), parts: parts.map(([id, kind, n]) => (id === 'episodes-names'
    ? { id, kind, done: n - 2, failed: 2, undo: true } : id === 'books' ? { id, kind, done: 0, why: 'Calibre is open: close it first' } : { id, kind, done: n, undo: true })) } };
const fixTidy = (fix) => ({ ...cleanupTidy(cleanup), fix });
/** Library with Fix all as it stands, and what pressing it says on the way. */
const fixMock = (fix, after = fixDone) => ({ tidy: fixTidy(fix), tidyAfter: { 'fix all': { tidy: fixTidy(after) }, 'fix look': { tidy: fixTidy(fixFound) } }, tidyEvents: {
  'fix look': [{ type: 'fix', id: 'films-names', kind: 'movies', state: 'looking' }],
  'fix all': [
    { type: 'fix', id: 'films-twice', kind: 'movies', state: 'running' }, { type: 'fix', id: 'films-twice', kind: 'movies', state: 'done', done: 3 },
    { type: 'fix', id: 'films-names', kind: 'movies', state: 'running' }, { type: 'fix', id: 'films-names', kind: 'movies', state: 'done', done: 12 },
    { type: 'fix', id: 'episodes-names', kind: 'tv', state: 'running', done: 19, of: 41 }] } });
/** What a part would change, as its last look found it. */
const fixRows = {
  books: [...Array(44)].map((_, i) => (i ? { name: `Made-Up Book ${i}`, changes: [{ field: 'series_index', old: '0', new: String(i) }] }
    : { name: 'Harbour Tales [03]: The Salt Road', changes: [{ field: 'title', old: 'Harbour Tales [03]: The Salt Road', new: 'The Salt Road' }, { field: 'series', old: '', new: 'Harbour Tales' }, { field: 'cover', old: '', new: 'A sharper cover' }] })),
  'films-twice': [{ name: 'Night Ferry (2011) 720p.mkv', changes: [{ field: '', old: '', new: 'To the Trash' }, { field: 'kept', old: '', new: 'Night Ferry (2011) 1080p.mkv' }] }],
  series: [{ name: 'High Water', sub: 'Ann Harbor', changes: [{ field: 'series', old: 'River Saga #3', new: 'River Saga #2' }] }, { name: 'Neap Tide', sub: 'Ann Harbor', changes: [{ field: 'series', old: '', new: 'River Saga #4' }] },
    { name: 'Night Train', sub: 'Bo Quill', changes: [{ field: 'series', old: 'Unabridged', new: '' }] }],
  'books-held': [{ name: 'A Field Guide to Lighthouses', sub: 'Ann Harbor', changes: [{ field: 'why', old: '', new: 'Its file says “Salt and Stone” by Bo Quill' }] },
    { name: 'Low Water', sub: 'Bo Quill', changes: [{ field: 'why', old: '', new: 'Its description is about Ann Harbor' }, { field: 'why', old: '', new: 'Title and author look swapped' }] }],
};
/** Extra film copies with one tried: it took, or it didn't. */
const twice = (n) => ({ found: [{ id: 'films-twice', kind: 'movies', n }, { id: 'books', kind: 'books', n: 115 }], count: n + 115, needs: [] });
const triedOne = (more) => ({ ...twice(2), tried: [{ id: 'films-twice', kind: 'movies', done: 1, undo: true, runs: ['movies-dedupe-1'], checked: true, row: { id: '/m/Night Ferry.mkv', ...fixRows['films-twice'][0] }, ...more }] });
const tryMock = (more) => ({ ...fixMock(twice(3)), fixRows, tidyAfter: { 'fix try': { tidy: fixTidy(triedOne(more)) }, 'fix untry': { tidy: fixTidy(twice(3)) } }, tidyEvents: {
  'fix try': [{ type: 'fix', id: 'films-twice', kind: 'movies', state: 'running' }, { type: 'fix', id: 'films-twice', kind: 'movies', state: 'checking', done: 40, of: 300 }] } });
const openFix = async (page) => { await page.click('#tidyFix button', { timeout: 5000 }); await page.waitForSelector('#fixSheet:not([hidden]) .fixrow', { timeout: 5000 }); };
const startFix = async (page) => { await openFix(page); await page.click('#fixAll', { timeout: 5000 }); await page.waitForSelector('#fixSheet :text("19 of 41")', { timeout: 5000 }); };

/** The one-press copy, kept where a smoke can read it. */
const keepCopy = (page) => page.evaluate(() => { const to = async (t) => { window.__copied = t; }; if (window.runtime) window.runtime.ClipboardSetText = to; Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: to } }); });

export { triedOne, tryMock, fixDone, fixFound, fixMock, fixPartly, fixRows, fixTidy, fixTidyNow, fixUnlooked, keepCopy, openFix, startFix };
