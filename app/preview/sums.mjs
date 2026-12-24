// The calculator's sums, and those typed into an amount field: worked out as a pocket calculator does, and never a guess
// for one that isn't finished. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { workOut, isSum } from './web/src/parts/sum';`, resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', logLevel: 'silent' });
const { workOut, isSum } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (!Object.is(got, want)) { console.error(`sums: ${what}: ${got}, not ${want}`); failed++; } };
for (const [sum, want] of [['12.50+30', 42.5], ['0.1+0.2', 0.3], ['2+3×4', 14], ['10−4−3', 3], ['100÷8÷2', 6.25], ['6×−2', -12], ['−5+2', -3], ['200+10%', 220], ['200−10%', 180],
  ['200×10%', 20], ['50%', 0.5], ['50%×8', 4], ['1,200 + 34.50', 1234.5], ['$1,200.50 / 2', 600.25], ['.5+.25', 0.75], ['1.234×1000', 1234], ['7', 7]]) same(sum, workOut(sum), want);
for (const bad of ['', '+', '5+', '5÷0', '5÷(2)', 'alert(1)', '5++', '2 apples', '%', '5÷0+1']) same(`"${bad}"`, workOut(bad), NaN);
for (const sum of ['12.50+30', '100-20', '5 x 3', '40/2', '200+10%', '−5+2']) same(`${sum} is a sum`, isSum(sum), true);
for (const one of ['12.50', '-12.30', '12.30-', '1,234.56', '$20', '']) same(`${one} is one number`, isSum(one), false);

// The Ask box's own (web/src/ask/sums.ts): what a question asks for, added up on the page as Reports adds it.
const asked = await build({ stdin: { contents: `export { answer } from './web/src/ask/sums';`, resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm', logLevel: 'silent', platform: 'neutral', mainFields: ['module', 'main'] });
const { answer } = await import('data:text/javascript;base64,' + Buffer.from(asked.outputFiles[0].text).toString('base64'));
const cats = [{ name: 'Food' }, { name: 'Eating out', parent: 'Food' }, { name: 'Groceries', parent: 'Food' }, { name: 'Pay', income: true }, { name: 'Home' }];
const t = (date, payee, amount, category, more) => ({ id: date + payee, date, payee, amount, category, ...more });
const txs = [t('2026-10-01', 'Old', -1, 'Home'), t('2026-12-01', 'Employer', 2000, 'Pay'), t('2026-12-12', 'Cafe', -30, 'Eating out'), t('2026-12-18', 'Cafe', -10.5, 'Eating out'),
  t('2026-12-20', 'Store', -100, '', { splits: [{ category: 'Groceries', amount: -60 }, { category: 'Home', amount: -40 }] }), t('2026-12-21', 'Store', 15, 'Groceries'),
  t('2026-12-22', 'Savings', -500, '', { to: 'savings' }), t('2026-11-05', 'Cafe', -99, 'Eating out')];
const q = (more) => answer({ what: 'spent', categories: [], payee: '', from: '2026-12-01', to: '2026-12-23', compare: false, ...more }, txs, cats, '2026-12-23');
const week = { from: '2026-12-17', to: '2026-12-23' };
same('a week on eating out', q({ ...week, categories: ['Eating out'] }).amount, 10.5);
same('what it covers', q({ ...week, categories: ['Eating out'] }).about.startsWith('Eating out · '), true);
same('against the week before', q({ ...week, categories: ['Eating out'], compare: true }).than.amount, -19.5);
same('a group with those under it, a split by its part, less the refund', q({ categories: ['food'] }).amount, 85.5);
same('a group and one under it, counted once', q({ categories: ['Food', 'Groceries'] }).amount, 85.5);
same('everything, without a transfer', q({}).amount, 125.5);
same('the month by its name', q({}).about, 'This month');
same('a payee', q({ payee: 'cafe' }).amount, 40.5);
same('money in', q({ what: 'income' }).amount, 2015);
same('the largest', q({ what: 'largest' }).lines.map((l) => l.amount).join(), '100,30,10.5');
same('the largest in a category, by its part', q({ what: 'largest', categories: ['Home'] }).lines[0].amount, 40);
same('where most went', q({ what: 'payees' }).lines[0].name, 'Store');
same('what on', q({ what: 'categories' }).lines.map((l) => l.name).join(), 'Food,Home');
same('none now and none before', q({ ...week, payee: 'nobody', compare: true }).none, true);
same('none this week, less than the week before', q({ from: '2026-12-13', to: '2026-12-17', categories: ['Eating out'], compare: true }).than.amount, -30);
same('and it is not called nothing', q({ from: '2026-12-13', to: '2026-12-17', categories: ['Eating out'], compare: true }).none, false);
same('nothing there', q({ payee: 'nobody' }).none, true);
same('not about spending', q({ what: 'other' }), null);
if (failed) process.exit(1);
console.log('sums: ok');
