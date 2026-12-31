// Subscriptions' sums (web/src/status/subsMath.ts), checked under Node: the headline is the sum of the kinds' shares
// whichever way your own media is counted, a month is the year over 12, a service two apps replace counts once, and
// what could be saved adds up. make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = await build({ entryPoints: [join(here, '..', '..', 'web', 'src', 'status', 'subsMath.ts')], bundle: true, format: 'esm', write: false, logLevel: 'warning' });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
const fail = (why) => { console.error('subsMath.ts: ' + why); process.exit(1); };
const near = (a, b, what) => { if (Math.abs(a - b) > 1e-6) fail(`${what}: ${a}, want ${b}`); };
const eq = (a, b, what) => { if (JSON.stringify(a) !== JSON.stringify(b)) fail(`${what}: ${JSON.stringify(a)}, want ${JSON.stringify(b)}`); };

const catalog = {
  apps: [{ id: 'navidrome', name: 'Navidrome', category: 'media' }, { id: 'feishin', name: 'Feishin', category: 'media' }, { id: 'jellyfin', name: 'Jellyfin', category: 'media' },
    { id: 'paperless', name: 'Paperless-ngx', category: 'documents' }, { id: 'crowdsec', name: 'CrowdSec', category: 'security' }, { id: 'vaultwarden', name: 'Vaultwarden', category: 'security' },
    { id: 'frigate', name: 'Frigate', category: 'security' }, { id: 'stirling', name: 'Stirling PDF', category: 'documents' }],
  categories: [{ id: 'media', label: 'Media' }, { id: 'documents', label: 'Documents' }, { id: 'security', label: 'Security' }],
};
const o = (replaces, kind, apps, monthly, annual, counted) => ({ replaces, kind, apps, monthly, annual, condition: '', counted });
const offers = [
  // A monthly plan dearer than a twelfth of the yearly one: the reason the old header disagreed with itself.
  o('Evernote Advanced', 'Direct', ['paperless'], 24.99, 249.99),
  o('Cloudflare Pro', 'Equivalent', ['crowdsec'], 25, 240),
  o('1Password Families', 'Direct', ['vaultwarden'], 4.99, 59.88, true),
  o('1Password Families', 'Equivalent', ['crowdsec'], 4.99, 70), // the same service, not counted twice
  o('Spotify Premium Family', 'Library', ['navidrome', 'feishin'], 21.99, 263.88),
  o('Netflix Standard', 'Library', ['jellyfin'], 19.99, 239.88),
  o('Google Home Premium Standard (formerly Nest Aware)', 'Equivalent', ['frigate'], 10, 100),
  o('Adobe Acrobat Pro', 'Equivalent', ['stirling'], 19.99, 239.88),
  o('A yearly-only plan', 'Direct', ['paperless'], 0, 120),
];
const running = new Set(['navidrome', 'feishin', 'jellyfin', 'paperless', 'crowdsec', 'vaultwarden']);
const total = (s) => s.parts.reduce((t, p) => t + p.n, 0);

for (const own of [false, true]) {
  const s = m.summarize(offers, running, catalog, own);
  near(total(s), s.year, `the kinds' shares add up to the headline (own media ${own ? 'counted' : 'left out'})`);
  near(s.counted.reduce((t, x) => t + x.annual, 0), s.year, 'the counted tiles add up to the headline');
  near(s.month, s.year / 12, 'a month is the year over 12');
  near(s.could, s.couldList.reduce((t, x) => t + x.annual, 0), 'could save is its rows');
  if (s.now.filter((x) => x.replaces === '1Password Families').length !== 1) fail('a service two apps replace counted twice');
}
const off = m.summarize(offers, running, catalog, false), on = m.summarize(offers, running, catalog, true);
near(off.year, 249.99 + 240 + 59.88 + 120, 'left out, the headline has no own media');
near(on.year - off.year, 263.88 + 239.88, 'counted, own media adds its year');
eq(on.parts.find((p) => p.id === 'library')?.label, 'Your own media', 'own media its own share');
if (off.parts.some((p) => p.id === 'library')) fail('own media in the shares while left out');
const pw = off.now.find((x) => x.replaces === '1Password Families');
eq([pw.apps.slice().sort(), pw.annual, pw.kind], [['crowdsec', 'vaultwarden'], 59.88, 'Direct'], 'both apps under one service, at the counted row\'s price and kind');
near(off.now.find((x) => x.replaces === 'A yearly-only plan').monthly, 10, 'a yearly-only plan is a twelfth a month');
eq(off.couldList.map((x) => x.replaces), ['Adobe Acrobat Pro', 'Google Home Premium Standard (formerly Nest Aware)'], 'could save, dearest first');
eq(m.summarize(null, running, catalog).year, 0, 'nothing read yet');
eq(m.shortName('Google Home Premium Standard (formerly Nest Aware)'), 'Nest Aware / Google Home', 'a long name shortened');
eq(m.shortName('changedetection.io (hosted)'), 'changedetection.io Cloud', 'the paid service named apart from the app');
eq(m.shortName('Dropbox Plus (2 TB)'), 'Dropbox Plus', 'the bracket dropped');
// Free software: only what's used counts, and Adobe's together never more than Creative Cloud.
const f = (replaces, group, annual, used) => ({ replaces, group, monthly: annual / 12, annual, apps: [], used });
const freeYear = (list) => m.freeGroups(list).reduce((t, g) => t + g.year, 0);
near(freeYear([f('A', 'Adobe', 275.88, true), f('B', 'Adobe', 275.88, false), f('C', 'CAD', 48, true)]), 323.88, 'only the used count');
near(freeYear([1, 2, 3, 4].map((i) => f('A' + i, 'Adobe', 275.88, true))), 779.88, 'four Adobe programs cost Creative Cloud');
eq(m.freeGroups([f('A', 'Adobe', 1, true), f('C', 'CAD', 2, true), f('B', 'Adobe', 3, true)]).map((g) => [g.label, g.rows.length, g.year]), [['Adobe', 2, 4], ['CAD', 1, 2]], 'by group, in order');
eq(freeYear([]), 0, 'no list');
// What the apps have saved so far: a day at the yearly figure over 365, a missed night the one before it, a year at most.
const day = (n) => new Date(Date.UTC(2026, 11, 31 - n)).toISOString().slice(0, 10);
const each = (n, annual) => Array.from({ length: n }, (_, i) => ({ date: day(n - 1 - i), annual }));
near(m.savedSoFar(each(10, 365), true, day(0)).total, 10, 'ten days at a dollar a day');
eq(m.savedSoFar(each(10, 365), true, day(0)).since, day(9), 'since the first night');
near(m.savedSoFar([{ date: day(9), annual: 365 }, { date: day(4), annual: 730 }], true, day(0)).total, 5 + 10, 'missed nights count the one before');
near(m.savedSoFar(each(400, 365), true, day(0)).total, 365, 'never more than a year');
eq(m.savedSoFar(each(400, 365), true, day(0)).since, '', 'a whole year says so');
near(m.savedSoFar([{ date: day(399), annual: 365 }], true, day(0)).total, 365, 'one old night, a year of it');
eq([m.savedSoFar([], true, day(0)), m.savedSoFar(each(6, 365), true, day(0))], [null, null], 'nothing in the first week');
near(m.savedSoFar([...each(20, 365).slice(0, 10), ...each(10, 730).map((p) => ({ ...p, library: 365 }))], false, day(0)).total, 10, 'your own media left out: the nights that kept it apart');
console.log('subsMath.ts: ok');
