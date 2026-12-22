// What Finances finds worth a look: a category past its usual month, a charge well over a payee's usual, and a regular
// price that went up; nothing until the ledger holds three full months, nor for a planned payment's charge (the
// plan's own widgets say those). Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { insights, largeCharges } from './web/src/finances/insights'; export { assetMix, kindOfHolding } from './web/src/finances/assetMix';`, resolveDir: root, loader: 'ts' }, bundle: true, format: 'esm', write: false, logLevel: 'warning', platform: 'neutral', mainFields: ['module', 'main'] });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`insights: ${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); failed++; } };

let n = 0;
const tx = (date, amount, payee, category, more = {}) => ({ id: 't' + n++, date, account: 'chk', amount, payee, category, ...more });
const today = '2026-12-12';
// Three full months before December: eating out about $300 a month, groceries $600, Netflix $15.99, the phone ~$95.
const base = [];
for (const mo of ['09', '10', '11']) {
  base.push(tx(`2026-${mo}-05`, -140 - +mo, 'Corner Bakery', 'Eating out'), tx(`2026-${mo}-20`, -160 + +mo, 'Taco Place', 'Eating out'));
  base.push(tx(`2026-${mo}-03`, -600, 'Trader Joes', 'Groceries'));
  base.push(tx(`2026-${mo}-08`, -15.99, 'NETFLIX.COM', 'Subscriptions'));
  base.push(tx(`2026-${mo}-15`, -90 - +mo, 'Verizon', 'Utilities'));
  base.push(tx(`2026-${mo}-01`, -1845, 'Mortgage', 'Home', { payment: 'mortgage' }));
}

// 1. Nothing out of the way: nothing listed.
same('a usual month', m.insights([...base, tx('2026-12-05', -100, 'Corner Bakery', 'Eating out'), tx('2026-12-08', -15.99, 'NETFLIX.COM', 'Subscriptions')], [], today), []);

// 2. Eating out past its usual month by mid-December; groceries under theirs aren't listed.
same('a category past its usual', m.insights([...base, tx('2026-12-02', -140, 'Corner Bakery', 'Eating out'), tx('2026-12-06', -120, 'Corner Bakery', 'Eating out'), tx('2026-12-10', -150, 'Taco Place', 'Eating out'), tx('2026-12-03', -400, 'Trader Joes', 'Groceries')], [], today),
  [{ kind: 'category', name: 'Eating out', amount: 410, usual: 300 }]);
// Just over, under $25 more: not worth a look.
same('a little over', m.insights([...base, tx('2026-12-05', -160, 'Corner Bakery', 'Eating out'), tx('2026-12-09', -160, 'Taco Place', 'Eating out')], [], today), []);
// Begun in the first week of the third month back, it holds that month.
same('begun on the 5th', m.insights([...base.filter((t) => t.date >= '2026-09-05'), tx('2026-12-02', -140, 'Corner Bakery', 'Eating out'), tx('2026-12-06', -120, 'Corner Bakery', 'Eating out'), tx('2026-12-10', -150, 'Taco Place', 'Eating out')], [], today).map((i) => i.kind), ['category']);
// Without three full months in the ledger, no usual month: nothing.
same('too new to know', m.insights([...base.filter((t) => t.date >= '2026-10-01'), tx('2026-12-05', -900, 'Corner Bakery', 'Eating out')], [], today), []);

// 3. Netflix the same three times, then more: a price that went up, listed before the rest.
same('a price that went up', m.insights([...base, tx('2026-12-08', -17.99, 'NETFLIX.COM', 'Subscriptions'), tx('2026-12-02', -140, 'Corner Bakery', 'Eating out'), tx('2026-12-06', -120, 'Corner Bakery', 'Eating out'), tx('2026-12-10', -150, 'Taco Place', 'Eating out')], [], today),
  [{ kind: 'rise', name: 'Netflix', amount: 17.99, usual: 15.99, date: '2026-12-08', category: 'Subscriptions' }, { kind: 'category', name: 'Eating out', amount: 410, usual: 300 }]);
// Twice the price is no price rise but one charge well over the usual.
same('a regular charge at twice its price', m.insights([...base, tx('2026-12-08', -31.98, 'NETFLIX.COM', 'Subscriptions')], [], today).map((i) => i.kind), []);

// What a holding is: by its ticker, else its fund's name; a share of a company when neither says fund.
for (const [sym, name, want] of [['VOO', '', 'US stocks'], ['VXUS', '', 'International stocks'], ['BND', '', 'Bonds'], ['BTC-USD', 'Bitcoin', 'Crypto'], ['BTCUSD', '', 'Crypto'], ['SPAXX', '', 'Cash'], ['AAPL', 'Apple Inc.', 'Company shares'],
  ['VTTSX', 'Vanguard Target Retirement 2060 Fund', 'Target date and mixed'], ['XYZAX', 'Acme Total Bond Index Fund', 'Bonds'], ['XYZIX', 'Acme International Index Fund', 'International stocks'], ['XYZUX', 'Acme 500 Index Fund', 'US stocks']]) same(`${sym} ${name}`, m.kindOfHolding(sym, name), want);
// An account's money outside its holdings is cash; one with no holdings read says nothing.
same('the mix', m.assetMix({}, [{ id: 'a', kind: 'investment', balance: 100, holdings: [{ symbol: 'VTI', shares: 1, paid: 50, value: 70 }] }, { id: 'b', kind: 'investment', balance: 900 }]), [{ kind: 'US stocks', value: 70 }, { kind: 'Cash', value: 30 }]);

// To review: a charge well over its payee's usual says the usual; one from a new payee is large among a year of others.
const big = tx('2026-12-11', -160, 'Verizon', 'Utilities', { id: 'big', review: true }), fine = tx('2026-12-11', -101, 'Verizon', 'Utilities', { id: 'fine', review: true });
same('large for the payee', [...m.largeCharges([...base, big, fine], new Set(['big', 'fine']))], [['big', 100]]);
const year = Array.from({ length: 60 }, (_, i) => tx(`2026-0${1 + (i % 9)}-11`, -10 - i, 'Shop ' + i, 'Shopping'));
const sofa = tx('2026-12-10', -900, 'Sofa World', '', { id: 'sofa' }), lamp = tx('2026-12-10', -30, 'Lamp World', '', { id: 'lamp' });
same('large from someone new', [...m.largeCharges([...year, sofa, lamp], new Set(['sofa', 'lamp']))], [['sofa', 0]]);
same('too few to say what is large', [...m.largeCharges([...year.slice(0, 10), sofa], new Set(['sofa']))], []);

// 4. The phone at $160 against its usual ~$100: well over, and listed once (not Utilities too, which it alone put over).
same('a charge well over its usual', m.insights([...base, tx('2026-12-11', -160, 'Verizon', 'Utilities')], [], today),
  [{ kind: 'charge', name: 'Verizon', amount: 160, usual: 100, date: '2026-12-11', category: 'Utilities' }]);
same('a charge a little over', m.insights([...base, tx('2026-12-11', -110, 'Verizon', 'Utilities')], [], today).filter((i) => i.kind !== 'category'), []);
// Utilities over for more than the phone: both are said.
same('a category over for more than its charge', m.insights([...base, tx('2026-12-11', -160, 'Verizon', 'Utilities'), tx('2026-12-02', -200, 'Power Co', 'Utilities')], [], today).map((i) => i.kind), ['charge', 'category']);
// One more than a month ago is old news.
same('an old charge', m.insights([...base, tx('2026-11-05', -250, 'Verizon', 'Utilities')], [], today).filter((i) => i.kind !== 'category'), []);
// A planned payment's charge (the mortgage, linked to it) is the plan's to say, however big; a transfer is no spending.
same('planned and transfers', m.insights([...base, tx('2026-12-01', -3000, 'Mortgage', 'Home', { payment: 'mortgage' }), tx('2026-12-02', -5000, 'To savings', '', { to: 'sav' })], [], today).filter((i) => i.kind !== 'category'), []);

if (failed) process.exit(1);
console.log('insights: ok');
