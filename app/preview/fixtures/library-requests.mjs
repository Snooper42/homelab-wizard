// Library's Requests page, for its smokes, the layout check and the pictures.
import { best, bestMock } from './library-best.mjs';

const at = (mins) => new Date(Date.now() + mins * 60_000).toISOString();
const day = 24 * 60;
let n = 0;
const film = (title, year, state, more = {}) => ({ kind: 'movies', id: ++n, title, year, poster: `/p${n}.jpg`, state, asked: at(-day - n), ...more });
const show = (title, year, state, more = {}) => film(title, year, state, { kind: 'tv', ...more });

const usual = { rows: [
  film('The Truman Show', 1998, 'coming', { percent: 64, by: 'iPhone' }), film('Heat', 1995, 'coming'), show('Severance', 2022, 'coming', { percent: 70 }),
  film('Home Alone 4', 2002, 'arrived', { done: at(-5) }), film('Paddington 2', 2017, 'arrived', { done: at(-day) }), show('Slow Horses', 2022, 'arrived', { done: at(-3 * day) }), film('Clue', 1985, 'arrived', { done: at(-9 * day) }),
  film('Lost Highway', 1997, 'looking', { why: 'none', next: at(2 * day) }), film('The Straight Story', 1999, 'looking', { why: 'not-ready', next: at(0) }), film('Akira', 1988, 'sending'), film('Dune: Part Three', 2026, 'approval'),
  film('The Incredibly Long and Winding Story of a Film Nobody Could Ever Quite Find Anywhere', 1971, 'again', { poster: undefined }),
  film('The Batman Part II', 2027, 'soon', { out: at(280 * day) }), show('A New Show', 2027, 'soon'),
] };
/** Before their names are known, one of them never to be. */
const nameless = { rows: usual.rows.map((r, i) => (i === 8 ? { ...r, title: '', year: 0, poster: undefined, unknown: true } : i % 2 ? r : { ...r, title: '', year: 0, poster: undefined })) };
const hundreds = { rows: [...usual.rows, ...Array.from({ length: 400 }, (_, i) => film(`Film number ${i + 1}`, 1950 + (i % 70), 'looking', { why: 'none', next: at(day + i) }))] };
const requestHits = [
  { kind: 'movies', id: 9001, title: 'Fargo', year: 1996, poster: '/f1.jpg', state: 'here' },
  { kind: 'tv', id: 9002, title: 'Fargo', year: 2014, poster: '/f2.jpg', state: 'part' },
  { kind: 'movies', id: 9003, title: 'Fargo: The Making of a Midwestern Masterpiece and Everything That Went Wrong on the Way', year: 2003, poster: '/f3.jpg' },
  { kind: 'movies', id: 9004, title: 'Fargo Express', year: 1933 },
];

const list = { id: 'l1', name: 'Top 100 films, 1990s', kind: 'movies', done: 38, of: 71, left: 66 };
const running = { ...usual, lists: [list, { id: 'l2', name: 'Top 50 shows, 2010s, Science fiction and fantasy', kind: 'tv', done: 0, of: 42, left: 420 }] };
const nineties = [['The Shawshank Redemption', 1994], ['Schindler’s List', 1993], ['Pulp Fiction', 1994], ['The Green Mile', 1999], ['Fight Club', 1999], ['Goodfellas', 1990], ['Se7en', 1995], ['The Silence of the Lambs', 1991], ['Léon: The Professional', 1994], ['American History X', 1998], ['The Usual Suspects', 1995], ['The Matrix', 1999]];
const requestTop = [
  ...Array.from({ length: 100 }, (_, i) => ({ kind: 'movies', id: 7000 + i, title: nineties[i]?.[0] || `Film ${i + 1}`, year: nineties[i]?.[1] || 1990 + (i % 10), poster: `/t${i}.jpg`, ...(i % 5 === 1 ? { state: 'here' } : i === 88 ? { state: 'blocked' } : i % 12 === 4 ? { state: 'looking' } : {}) })),
  ...['Breaking Bad', 'Fargo'].map((title, i) => ({ kind: 'tv', id: 8000 + i, title, year: 2008 + i * 6, poster: `/s${i}.jpg`, ...(i ? { state: 'part' } : {}) })),
];

const season = (n, episodes, why, more = {}) => ({ season: n, episodes, why, next: at(day), ...more });
const missing = [
  { id: 1, title: 'Bluey', poster: '/m1.jpg', seasons: [season(3, 1, undefined, { coming: true })] },
  { id: 2, title: 'The Office', poster: '/m2.jpg', seasons: [season(6, 3, 'none')] },
  { id: 3, title: 'Top Gear', seasons: [season(0, 12, 'none', { next: at(3 * day) }), season(14, 7, 'not-ready', { next: at(5 * day) }), season(15, 1, 'refused')] },
  { id: 4, title: 'The Marvellous and Quite Unreasonably Long Adventures of a Show Nobody Could Name Shortly', seasons: [season(1, 2, 'drive-low')] },
  ...Array.from({ length: 5 }, (_, i) => ({ id: 10 + i, title: `Show ${i + 1}`, poster: `/n${i}.jpg`, seasons: [season(1 + i, 1 + i, 'resting', { next: undefined })] })),
];
const gaps = { rows: usual.rows.slice(0, 4), missing };

/** What airs or comes out in the next two weeks, by day. */
const on = (days) => { const d = new Date(); d.setDate(d.getDate() + days); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
const upcoming = [
  { kind: 'tv', id: 1, title: 'Severance', poster: '/u1.jpg', day: on(0), time: '23:59', season: 3, episode: 2 },
  { kind: 'movies', id: 2, title: 'Dune: Part Three', poster: '/u2.jpg', day: on(1) },
  { kind: 'tv', id: 3, title: 'The Marvellous and Quite Unreasonably Long Adventures of a Show Nobody Could Name Shortly', day: on(2), time: '00:00', season: 12, episode: 101, episodes: 10 },
  { kind: 'tv', id: 4, title: 'Top Gear', day: on(4), time: '20:00', season: 0, episode: 7 },
  ...Array.from({ length: 5 }, (_, i) => ({ kind: 'tv', id: 20 + i, title: `Show ${i + 1}`, poster: `/v${i}.jpg`, day: on(6 + i), time: '21:30', season: 1, episode: i + 1 })),
];
const ahead = { rows: usual.rows.filter((r) => r.state !== 'looking'), upcoming };

/** The page with Best versions off. */
const bestOff = { ...bestMock({ ...best, on: false }), requests: { rows: usual.rows.slice(0, 4) } };

export { ahead, bestOff, gaps, hundreds, nameless, requestHits, requestTop, running, usual };
