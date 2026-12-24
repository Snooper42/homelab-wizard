// Net worth read decades out, against sums worked out by hand: growth, saving, each kind of life event, a loan paid off,
// a home sold for another, and money running out. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { yearsAhead, monthOn, monthsTo, payment } from './web/src/finances/yearsAhead';`, resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', platform: 'node', jsx: 'automatic', jsxImportSource: 'preact', logLevel: 'error' });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const near = (what, got, want, by = 1) => { if (!(Math.abs(got - want) <= by)) { console.error(`years: ${what}: ${got}, not ${want}`); failed++; } };
const view = (accounts, loans = []) => ({ today: '2026-10-30', plan: { accounts, people: [], payments: [] }, start: Object.fromEntries(accounts.map((a) => [a.id, a.balance])), loans });
const flat = { growth: 0, put: 1000, spend: 3000 };
const net = (v, events, a, n) => m.yearsAhead(v, events, a, n).at[n].net;
const cash = { id: 'chk', kind: 'checking', balance: 10000 }, ira = { id: 'ira', kind: 'retirement', balance: 100000 };

near('today is what is had less what is owed', net(view([cash, ira, { id: 'l', kind: 'loan', balance: 5000 }]), [], flat, 0), 105000);
near('put by a month adds up', net(view([cash]), [], flat, 24), 34000);
near('only what is invested grows', net(view([cash, ira]), [], { ...flat, put: 0, growth: 5 }, 12), 115000);
near('a year from October', m.monthsTo('2026-10-30', '2027-10'), 12);
if (m.monthOn('2026-10-30', 3) !== '2027-01') { console.error('years: the month after December', m.monthOn('2026-10-30', 3)); failed++; }

near('a cost once', net(view([cash]), [{ kind: 'cost', on: '2027-01', amount: 4000 }], flat, 12), 18000);
near('a cost a month, for a year', net(view([cash]), [{ kind: 'child', on: '2027-10', monthly: 500, years: 1 }], flat, 36), 46000 - 6000);
near('money in a month, for good', net(view([cash]), [{ kind: 'income', on: '2027-10', monthly: 500 }], flat, 24), 34000 + 6000);
near('one already past counts for nothing', net(view([cash]), [{ kind: 'cost', on: '2026-01', amount: 4000 }], flat, 12), 22000);

// Retiring: nothing more put by, a year's living taken out, and the month it is gone.
near('retired, a year to live on', net(view([ira]), [{ kind: 'retire', on: '2027-10', amount: 24000 }], flat, 24), 100000 + 12000 - 24000);
near('retired, the plan\'s spending', net(view([ira]), [{ kind: 'retire', on: '2027-10' }], flat, 24), 112000 - 36000);
near('money runs out', m.yearsAhead(view([{ ...ira, balance: 12000 }]), [{ kind: 'retire', on: '2026-10', amount: 12000 }], flat, 36).out, 13, 0);
if (m.yearsAhead(view([ira]), [], flat, 360).out !== undefined) { console.error('years: money runs out with none spent'); failed++; }

// A home: worth what it cost, less its loan, so buying one alone changes nothing that month; then its loan is paid.
near('a loan\'s payment', m.payment(320000, 6, 360), 1918.56, 0.01);
const home = { kind: 'home', on: '2027-10', amount: 400000, down: 80000, rate: 6 };
near('the month a home is bought', net(view([ira]), [home], flat, 12), 112000);
near('a month on: its interest is gone', net(view([ira]), [home], flat, 13), 113000 - 1600);
near('its rent no longer paid', net(view([ira]), [{ ...home, monthly: 1500 }], flat, 13), 113000 - 1600 + 1500);

// A home sold for another: its loan paid off from it, and what paid the loan is kept until it would have ended.
const own = [ira, { id: 'h', kind: 'home', balance: 300000, loan: 'm' }, { id: 'm', kind: 'loan', balance: 24000 }];
const paid = [{ account: 'm', monthly: 1000, path: Array.from({ length: 24 }, (_, i) => 24000 - 1000 * (i + 1)) }];
near('a loan paid down', net(view(own, paid), [], flat, 24), 100000 + 300000 + 24000);
const move = { kind: 'home', on: '2027-10', amount: 200000, down: 200000, sell: true };
near('the month one is sold for another', net(view(own, paid), [move], flat, 12), 100000 + 12000 + 300000 - 12000);
near('and once its loan would have ended', net(view(own, paid), [move], flat, 48), 100000 + 48000 + 300000);
if (failed) process.exit(1);
console.log('years: net worth read decades out, each event against sums by hand: checks passed');
