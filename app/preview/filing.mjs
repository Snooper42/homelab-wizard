// What a transaction files itself as (web/src/finances/filing.ts, guessCategory.ts): every brand drawn has a category or is left
// out on purpose, a local place goes by its words, a household's own names are met, and what was filed by hand is never argued with.
// Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { filedAs, leftOut, wordsFiled, kept } from './web/src/finances/filing'; export { categoryFor, sortable, usualAccount, usualPlaces } from './web/src/finances/guessCategory'; export { brands } from './web/src/finances/logos';`, resolveDir: root, loader: 'ts' }, bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'], logLevel: 'error' });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`filing: ${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); failed++; } };

const cats = [['Income', '', true], ['Paycheck', 'Income', true], ['Interest', 'Income', true], ['Refunds', 'Income', true], ['Home'], ['Mortgage or rent', 'Home'], ['Repairs', 'Home'], ['Utilities'], ['Electric', 'Utilities'], ['Water', 'Utilities'],
  ['Internet', 'Utilities'], ['Phone', 'Utilities'], ['Food'], ['Groceries', 'Food'], ['Eating out', 'Food'], ['Car'], ['Gas', 'Car'], ['Car insurance', 'Car'], ['Subscriptions'], ['Streaming and music', 'Subscriptions'], ['Software and apps', 'Subscriptions'],
  ['Cloud and homelab', 'Subscriptions'], ['Health'], ['Fitness', 'Health'], ['Shopping'], ['Kids and school'], ['Gifts and giving'], ['Travel'], ['Fees and interest'], ['Entertainment'], ['Other']].map(([name, parent, income]) => ({ name, parent, income }));
const file = (payee, amount = -20, { categories = cats, ledger, plan = {}, pays } = {}) => m.categoryFor({ payee, amount, account: 'chk' }, { accounts: [{ id: 'chk', name: 'Checking', kind: 'checking' }], ...plan }, categories, ledger, pays);

// Every brand the app draws files itself, or is left out on purpose; and each one named here is drawn.
same('brands with no category', Object.keys(m.brands).filter((k) => !m.filedAs[k] && k !== 'apple' && !m.leftOut(k, m.brands[k].kind)), []);
same('brands filed that the app does not draw', Object.keys(m.filedAs).filter((k) => !m.brands[k]), []);
for (const [k, b] of Object.entries(m.brands)) if (m.filedAs[k] && !file(b.name)) same(`${b.name} typed`, file(b.name), 'a category');

for (const [want, names] of Object.entries({
  'Eating out': ['Chipotle', 'chipotle', 'McDonald’s', 'Starbucks', "Luigi's Pizzeria", 'Oak St Grill', 'La Taqueria', 'Joe’s Diner', 'Café Luna', 'Thai Orchid', 'Golden Wok Hibachi', 'Hot Dog Stand', 'Corner Bakery', 'Boston Market', 'The Sub Shop', 'Hard Rock Cafe', "Michael's Pizza", 'Lucky Noodle', 'Blue Door Bistro', 'Lunch', 'DoorDash', 'Texas Roadhouse', 'Shake Shack', 'Ikea Restaurant'],
  Groceries: ['Publix', 'Costco', 'Whole Foods', 'Main Street Market', 'Supermercado El Sol', 'Oak Farmers Market', 'Meat Market', 'Hello Fresh', 'Amazon Fresh'],
  Gas: ['Shell', 'Costco Gas', 'Wawa', 'Main St Gas Station', 'Kroger Fuel'],
  Car: ['Oak Car Wash', 'Tire Kingdom', 'City Parking', 'Miller Auto Repair', 'Costco Tire', 'AutoZone', 'SunPass'],
  Health: ['Oak Street Dental', 'CVS', 'Walmart Pharmacy', 'Springfield Urgent Care', 'Family Vision Center', 'Supercuts', 'Bella Nail Bar', 'Tony the Barber'],
  Shopping: ['Target', 'Amazon', 'LEGO', 'Oak Street Books', 'Flea Market', 'Petco', 'Oak Animal Hospital', 'Steam'],
  Travel: ['Uber', 'Delta', 'Royal Caribbean', 'Seaside Resort', 'Yellow Cab', 'Airport Shuttle'],
  Entertainment: ['Regal', 'Oak Cinema', 'City Zoo', 'Ticketmaster', 'Strike Bowling'],
  Repairs: ['Home Depot', 'Lowe’s', 'Bob the Plumber', 'Oak Hardware', 'Cool Air Conditioning'],
  Home: ['Oak Pest Control', 'Green Lawn Care', 'Truly Nolen'],
  Electric: ['FPL', 'Springfield Electric'], Water: ['Springfield Water and Sewer'], Internet: ['Xfinity'], Phone: ['T-Mobile'],
  Fitness: ['Planet Fitness', 'Oak Yoga'], 'Kids and school': ['Little Stars Daycare', 'Oak Montessori'], 'Gifts and giving': ['Oak Street Church', 'Rose Florist'],
  'Streaming and music': ['Netflix', 'Spotify'], 'Software and apps': ['ChatGPT', 'Apple'], 'Cloud and homelab': ['Backblaze'], 'Car insurance': ['Geico'], 'Mortgage or rent': ['Rent', 'Oak HOA'], 'Fees and interest': ['Late fee'], Other: ['ATM'],
})) for (const n of names) same(n, file(n), want);

// Money the other way, and what says nothing.
same('a refund', file('Target', 30), 'Refunds');
same('a paycheck', file('Acme payroll', 900), 'Paycheck');
same('a big thing from Apple', file('Apple', -999), 'Shopping');
for (const n of ['Sam', 'Zelle', 'Chase', 'Apple Card', 'American Express', '']) same(`${n || 'nobody'} says nothing`, file(n), undefined);

// A household's own names for them.
const own = (...names) => names.map((name) => ({ name }));
same('Restaurants', file('Chipotle', -9, { categories: own('Food', 'Restaurants', 'Other') }), 'Restaurants');
same('in its own words', file('Chipotle', -9, { categories: own('Food', 'Restaurants & coffee', 'Other') }), 'Restaurants & coffee');
same('only the group', file('Chipotle', -9, { categories: own('Food', 'Other') }), 'Food');
same('Pets of its own', file('Petco', -9, { categories: [...cats, ...own('Pets')] }), 'Pets');
same('none of it kept', file('Chipotle', -9, { categories: own('Rent') }), undefined);

// What was filed by hand goes first, and for its whole chain; a rule goes before all.
const tx = (payee, category, more = {}) => ({ id: payee, date: '2026-10-01', account: 'chk', amount: -9, payee, category, ...more });
const ledger = { transactions: [tx('Costco', 'Shopping'), tx('Chipotle', 'Entertainment'), tx('Sam', 'Gifts and giving')] };
same('as last time', file('Costco', -9, { ledger }), 'Shopping');
same('another of its chain', file('Chipotle 1024', -9, { ledger }), 'Entertainment');
same('its gas is still gas', file('Costco Gas', -9, { ledger }), 'Gas');
same('a person, once filed', file('sam', -9, { ledger }), 'Gifts and giving');
same('a rule', file('Costco', -9, { ledger, plan: { rules: [{ match: 'Costco', category: 'Food' }] } }), 'Food');
same('what it pays', file('Acme 1', -9, { pays: { id: 'n', name: 'Netflix', kind: 'subscriptions' } }), 'Streaming and music');

// The ones in already with none: only those, never a move, a split, or one with a category.
same('sorted', [...m.sortable({ transactions: [tx('Chipotle', ''), tx('Shell', 'Travel'), tx('Target', '', { to: 'sav' }), tx('Aldi', '', { splits: [{ category: 'Food', amount: -9 }] }), tx('Zelle', '')] }, { accounts: [] }, cats, () => true)], [['Chipotle', 'Eating out']]);
// The places gone to, and the card in the wallet: only what was typed by hand, and only once it is a habit.
const went = (payee, account = 'visa', more = {}) => tx(payee, '', { account, ...more });
const wallet = { transactions: [went('Chipotle'), went('Shell'), went('chipotle'), went('Shell'), went('Chipotle'), went('Once'), went('Rent', 'chk', { payment: 'rent' }), went('Rent', 'chk', { payment: 'rent' }), went('Aldi', 'chk', { bank: 'ALDI 1' }), went('Aldi', 'chk', { bank: 'ALDI 2' }), went('Acme', 'chk', { amount: 9 }), went('Acme', 'chk', { amount: 9 })] };
const accts = [{ id: 'chk' }, { id: 'visa' }];
same('the places gone to', m.usualPlaces(wallet).join(), 'Chipotle,Shell');
same('none yet', m.usualPlaces(null).join(), '');
same('the card in the wallet', m.usualAccount(wallet, accts), 'visa');
same('too few to say', m.usualAccount({ transactions: [went('A'), went('B')] }, accts), undefined);
same('half and half', m.usualAccount({ transactions: ['chk', 'visa', 'chk', 'visa', 'chk', 'visa'].map((a) => went('A', a)) }, accts), undefined);
same('an account gone', m.usualAccount(wallet, [{ id: 'chk' }]), undefined);

if (failed) process.exit(1);
