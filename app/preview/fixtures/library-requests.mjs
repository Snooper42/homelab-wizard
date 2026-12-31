// Library's Requests page, for its smokes, the layout check and the pictures.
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
const hundreds = { rows: [...usual.rows, ...Array.from({ length: 400 }, (_, i) => film(`Film number ${i + 1}`, 1950 + (i % 70), 'looking', { why: 'none', next: at(day + i) }))] };
const requestHits = [
  { kind: 'movies', id: 9001, title: 'Fargo', year: 1996, poster: '/f1.jpg', state: 'here' },
  { kind: 'tv', id: 9002, title: 'Fargo', year: 2014, poster: '/f2.jpg', state: 'part' },
  { kind: 'movies', id: 9003, title: 'Fargo: The Making of a Midwestern Masterpiece and Everything That Went Wrong on the Way', year: 2003, poster: '/f3.jpg' },
  { kind: 'movies', id: 9004, title: 'Fargo Express', year: 1933 },
];

export { hundreds, requestHits, usual };
