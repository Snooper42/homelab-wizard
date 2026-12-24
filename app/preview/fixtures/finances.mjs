// The example household's Finances: the plan, the ledger, and the states of Finances a smoke swaps in.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { root } from './base.mjs';
/** Logos as Finances meets them (F15): a solid square tile, one on clear, one on white, and a site's 16 px icon. */
const LOGO_FX = {"mark": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAJAAAACQCAYAAADnRuK4AAAB8ElEQVR42u3dwY0CQRAEwdXagDnYhP8/sADxY7qqIyy4HdUkoJPgugAAAAAAAAAAAAAAqPV4Pd9O4bvbEfwejxEZEAZ09qVLhQwIAzr7xlmFDAgDOvuxXYUMCAM6Ux8VMiAM6Gx9VMiAMKCz9VEhA8KAztZHhQwIAzpbHxVSIAxoRjW2VkiBMKAptdhYIQXCgCZVYluFFAgDmlaHTRW6jceIDAgDaqzBhgopEAY0uQLtFVIgDGj67W+ukAJhQAm3vrVCCoQBpdz2xgopEAaUdMvbKqRAGFDa7W6qkAJhQIm3uqVCCoQBpd7mhgopELsHlH6L0/9+BWLvgFo+ySQ/hwKxc0Bt/1NKfZ7bYXsuL2EY0Pb6pD6fArFnQFu+sCDpORWIHQPa9s1fKc+rQPQPaOt3MCc8twLRPaDtv4Yz/fkViN4B+UXA+eegQHQOSH0yzkOB6BuQ+uSciwLRNSD1yTofBaJnQOqTd04KRMeA1CfzvBSI/AGpT+653Q7BiLyEsXNA6pN/jgpE5oDUp+M8FYi8AalPz7kqEFkDUp+u81UgcgakPn3nrEBkDEh9OiukQMwfkPr0VkiBmD0g9emukAIxd0Dq018hBWLmgNRnR4UUiHkDUp89FVIgZg1IffZ+IgMAAAAAAAAAAAAAAAD+4gNs2LdO8c3wCQAAAABJRU5ErkJggg==", "tile": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAAAt0lEQVR42u3dsQ2AMAwAQTtiI5guqdmOncwKFJZCcb+AJZ+cNhnzrNC2hhUAACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAPR27Btf9/G4ZuS4X4AkSAAACAEAAAAgAAAEAIAAABACAAAAQAAACAEAAAAgAAAEAIAAABACAAAAQAAD6XPrCxAUAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABAKCeXqhoBxmG4V1yAAAAAElFTkSuQmCC", "clear": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAABV0lEQVR42u3cPVLEMAyG4VgHoaLg/qehoOIi0FLC4ESW9Lz1Ft+PpezObHxdAAAAAAAAAACgO6uS2I+Xt6/ffvb1830p4MHAqxayOodeoYw1KfgTi1gTgz+piJgefraONTn4E6YhhJ+rL4SfqzOEn6s3hJ+rO4Sfqz+En+sjhJ/rJy6kEk5/rq8Qfq4/K6jTCup++u/waQK6TMCU07/brwno+DUUDxcwbf3s9G0CrCAFoHIBU/f/Lv8mwApSABSgAChAAVCAAqAABfyJKm8j3sV//ZsAK0gBqF7A1OfADt8mwApSwDHjOG39mIBuK2jKFOz0aQK6PYS7T8Fuf1FBZNfwraDOvwO6TcFdfqKi6C7hP7KCqpdwt/7oYKKy7uhkpqLe6Giqks7obK6CvtQwTnq3IOtgxETTJ+lwc24y7o5WwDNluD394UKm/2MPAAAAAAAAAIAffAMd8Zx4OgNdBwAAAABJRU5ErkJggg==", "white": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAAAsklEQVR42u3c0QkAIAhAwYpWcP8BHcJmKIgI7i0geNhnvaqq6VnDCgAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBA+83bAyLi+yVlpgvwBAkAAAEAIAAABACAAAAQAAACAEDHdR+3ugAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAABovwWllAu5XHEVqgAAAABJRU5ErkJggg==", "tiny": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAYAAAAf8/9hAAAALklEQVR42mOUizrxn4ECwMRAIRh4A1jQBR4uNcerQT765HALg1EDGBgYR/MCAwBqkAef0IeRcwAAAABJRU5ErkJggg=="};

// The example household on Finances, read forward by the Go side (internal/finance TestPreview).
const finances = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance.json'), 'utf8'));
// What actually happened to it (ledger.json, from the same test): finance.json is read forward with it.
const ledger = JSON.parse(readFileSync(join(root, 'app', 'preview', 'ledger.json'), 'utf8'));
// Brought in from a bank's file and not looked over yet: they wait under To review (a guess, none, one in, a transfer).
const reviewLedger = { ...ledger, transactions: [...ledger.transactions,
  { id: 'r1', date: '2026-10-29', account: 'chk', amount: -42.1, payee: 'Kroger', category: 'Groceries', note: 'KROGER #123', review: true },
  { id: 'r2', date: '2026-10-29', account: 'chk', amount: -6.45, payee: 'Corner Bakery', note: 'CORNER BAKERY CAFE', review: true },
  { id: 'r3', date: '2026-10-30', account: 'visa', amount: -18.2, payee: 'Kroger', category: 'Groceries', review: true },
  { id: 'r4', date: '2026-10-30', account: 'chk', amount: 25, payee: 'Venmo Sam', review: true },
  { id: 'r5', date: '2026-10-30', account: 'chk', amount: -100, to: 'sav', payee: 'Transfer to savings', review: true }] };
// Every logo's key (web/src/finances/logos.ts), for the test sheet: a payment for each.
const logoKeys = [...readFileSync(join(root, 'web', 'src', 'finances', 'logos.ts'), 'utf8').matchAll(/^  "([a-z0-9]+)": \{/gm),
  ...readFileSync(join(root, 'web', 'src', 'finances', 'drawn.ts'), 'utf8').matchAll(/^  "([a-z0-9]+)": \[/gm)].map((m) => m[1]).filter((k, i, all) => all.indexOf(k) === i);
const logoSheet = { ...finances, plan: { ...finances.plan, payments: [
  ...logoKeys.map((k, i) => ({ id: 'logo' + i, name: k, amount: 1, kind: 'other', institution: k, schedule: { every: 'month', start: '2026-01-02' } })),
  // Rows with no brand among them: a kind's icon, a name's glyph, and a letter.
  { id: 'nologo1', name: 'HOA', amount: 1, kind: 'home', schedule: { every: 'month', start: '2026-01-02' } },
  { id: 'nologo2', name: 'Water and sewer', amount: 1, kind: 'utilities', schedule: { every: 'month', start: '2026-01-02' } },
  { id: 'nologo3', name: 'Questlog', amount: 1, schedule: { every: 'month', start: '2026-01-02' } },
] } };
// The ledger with August and September before it, for Reports' longer stretches.
const ledgerMonths = { ...ledger, transactions: [
  { id: 'h1', date: '2026-08-26', account: 'chk', amount: 2400, payee: "Jordan's paycheck", category: 'Income' },
  { id: 'h2', date: '2026-08-28', account: 'chk', amount: -120, payee: "Trader Joe's", category: 'Groceries' },
  { id: 'h3', date: '2026-09-12', account: 'chk', amount: -60, payee: 'Chipotle', category: 'Eating out' },
  { id: 'h4', date: '2026-09-25', account: 'chk', amount: 2400, payee: "Jordan's paycheck", category: 'Income' },
  { id: 'h5', date: '2026-09-27', account: 'chk', amount: -140, payee: 'Costco', category: 'Groceries' },
  { id: 'h6', date: '2026-09-30', account: 'chk', amount: 25, payee: 'Costco', category: 'Groceries', note: 'Returned' },
  ...ledger.transactions,
] };
const wallosSubs = [
  { name: 'Netflix Premium', amount: 22.99, every: 'month', cycle: 'every month', next: '2026-11-12', category: 'Entertainment' },
  { name: 'Proton Mail', amount: 9.99, every: 'month', cycle: 'every month', next: '2026-11-20', category: 'Software' },
  { name: 'YouTube Premium', amount: 139.99, every: 'year', cycle: 'every year', next: '2027-02-03', category: 'Entertainment' },
  { name: 'Home insurance', amount: 610, every: '', cycle: 'every 6 months', next: '2027-01-15', category: 'Insurance' },
  { name: 'Hulu', amount: 7.99, every: 'month', cycle: 'every month', next: '2026-11-08', off: true },
];
// The car loan read from its papers: $6,997.69 at 8.38%, $221.28 a month from Aug 9, three made; half of it a payment in the plan.
function papersMock() {
  const rows = [];
  let b = 6997.69;
  for (let k = 0; b > 0.005; k++) {
    const interest = Math.round(b * 8.38 / 1200 * 100) / 100, payment = Math.min(221.28, Math.round((b + interest) * 100) / 100);
    b = Math.round((b + interest - payment) * 100) / 100;
    const d = new Date(2026, 7 + k, 9);
    rows.push({ date: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-09`, payment, principal: Math.round((payment - interest) * 100) / 100, interest, after: b });
  }
  const left = rows.slice(3);
  const plan = { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'carloan' ? { ...a, original: 6997.69, rate: 8.38, firstDue: '2026-08-09', payment: 221.28, term: 36, balance: rows[2].after } : a)),
    payments: finances.plan.payments.map((x) => (x.id === 'carpay' ? { ...x, amount: 110.64 } : x)) };
  return { ...finances, plan, start: { ...finances.start, carloan: rows[2].after },
    loans: [finances.loans[0], { account: 'carloan', balance: rows[2].after, rate: 8.38, monthly: 221.28, months: left.length, date: left.at(-1).date.slice(0, 7), interest: Math.round(left.reduce((t, x) => t + x.interest, 0) * 100) / 100, path: left.map((x) => x.after), rows, made: 3 }] };
}
const ratedLoans = [
  { account: 'mortgage', balance: 287400, rate: 6.25, monthly: 1845, months: 322, date: '2053-08', interest: 304893.68, path: Array.from({ length: 322 }, (_, i) => Math.max(0, 287400 - (i + 1) * 892.5)) },
  { account: 'carloan', balance: 11240, rate: 4.9, monthly: 412, months: 29, date: '2029-03', interest: 701.16, path: Array.from({ length: 29 }, (_, i) => Math.max(0, 11240 - (i + 1) * 388)) },
  { account: 'visa', balance: 1324.65, rate: 24.99, monthly: 60, months: 27, date: '2029-01', interest: 300, path: Array.from({ length: 27 }, (_, i) => Math.max(0, 1324.65 - (i + 1) * 49.1)) },
];
// The first day: one checking account, nothing else (finance-first.json).
const financesFirst = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance-first.json'), 'utf8'));
// The same household with both cards paid off in full with each paycheck (finance-cards.json).
const paidCards = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance-cards.json'), 'utf8'));
// The same household with a share of the mortgage, $900, sent by Sam (outside it) on the 3rd (finance-moneyin.json).
const moneyIn = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance-moneyin.json'), 'utf8'));
// The same household with $500 moved from savings into checking on Nov 8,
// and Sam's check going into savings on the 12th.
// The same household with its balances typed in on the 25th: Jordan's
// check since, the 28th's HOA not out yet, and today's on the day.
const since = { ...finances, typed: '2026-10-25', since: [
  { key: 'pay:jordan:2026-10-26', date: '2026-10-26', person: 'jordan', amount: 2400, in: true },
  { key: 'payment:rothpay:2026-10-27', date: '2026-10-27', payment: 'rothpay', amount: 250 },
  { key: 'payment:hoa:2026-10-28', date: '2026-10-28', payment: 'hoa', amount: 310, waiting: true },
] };
// Pokémon cards beside the example household's accounts: collectibles, a group of their own.
const collected = { ...finances, start: { ...finances.start, pokemon: 2400 }, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'pokemon', name: 'Pokémon cards', kind: 'collectible', balance: 2400, updated: '2026-10-30' }] } };
const movedIn = (() => {
  const f = structuredClone(finances), now = f.periods[1];
  f.plan.payments.push({ id: 'pull', name: 'From savings', amount: 500, kind: 'savings', from: 'sav', to: 'chk', schedule: { every: 'once', start: '2026-11-08' } });
  f.plan.people.push({ id: 'sam', name: 'Sam', net: 640, account: 'sav', schedule: { every: 'month', start: '2026-01-12' } });
  const at = now.rows.findIndex((r) => r.date > '2026-11-08');
  for (const r of now.rows.slice(at)) r.after += 500;
  now.rows.splice(at, 0, { date: '2026-11-08', payment: 'pull', amount: 500, after: now.rows[at - 1].after + 500, into: true });
  now.in += 500;
  now.left += 500;
  for (const p of f.periods.slice(1)) { p.accounts.chk += 500; p.accounts.sav -= 500; }
  f.paydays.splice(1, 0, { date: '2026-11-12', people: ['sam'], amount: 0, total: 640 });
  return f;
})();
// Three months of the household's spending and then October with what stands out (Worth a look): Netflix up from
// $15.99, a phone line well over its usual, and food past its usual month a little at a time.
const insightLedger = (() => {
  const t = [];
  let n = 0;
  const tx = (date, amount, payee, category, more = {}) => t.push({ id: 'in' + n++, date, account: 'chk', amount, payee, category, ...more });
  for (const mo of ['07', '08', '09']) {
    tx(`2026-${mo}-05`, -140 - +mo, 'Corner Bakery', 'Eating out');
    tx(`2026-${mo}-20`, -160 + +mo, 'Chipotle', 'Eating out');
    tx(`2026-${mo}-10`, -150, "Trader Joe's", 'Groceries');
    tx(`2026-${mo}-08`, -15.99, 'Netflix', 'Subscriptions');
    tx(`2026-${mo}-15`, -90 - +mo, 'T-Mobile', 'Utilities');
    tx(`2026-${mo}-22`, -95, 'Verizon', 'Utilities', { payment: 'phones' });
  }
  tx('2026-10-08', -17.99, 'Netflix', 'Subscriptions');
  tx('2026-10-15', -165, 'T-Mobile', 'Utilities');
  tx('2026-10-03', -140, 'Corner Bakery', 'Eating out');
  tx('2026-10-12', -125, 'Corner Bakery', 'Eating out');
  tx('2026-10-21', -150, 'Chipotle', 'Eating out');
  return { ...ledger, transactions: [...ledger.transactions, ...t] };
})();
// What the household shares with a member (member.go's memberShared), made up.
const householdShared = { currency: 'USD', shares: ['bills', 'subscriptions', 'budgets'], bills: [{ name: 'Made-up Power', kind: 'utility', amount: 120, date: '2026-11-20', every: 'month' }], subscriptions: [{ name: 'Made-up Stream', amount: 15.99, every: 'month' }], budgets: [{ category: 'Groceries', amount: 600, spent: 200, left: 400 }] };

// Pending at the bank (Account.unposted): five on a card, one on checking.
const financesPending = { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.name === 'Chase Freedom' ? { ...a, simplefin: 'ACT-2', unposted: [
  { date: '2026-10-29', amount: -42.1, payee: 'Shell' }, { date: '2026-10-29', amount: -18.4, payee: 'Corner Bakery and a Long Name After It That Goes On' }, { date: '2026-10-28', amount: -64.02, payee: 'Trader Joe’s' }, { date: '2026-10-28', amount: 25, payee: 'Target' }, { date: '2026-10-27', amount: -9.99, payee: 'Netflix' }] }
  : a.name === 'Chase Checking' ? { ...a, simplefin: 'ACT-1', unposted: [{ date: '2026-10-26', amount: -120, payee: 'City Water' }] } : a)) } };
// Two people paid, a savings of Sam's own and the 401(k) Alex's; everything else is shared.
const financesTwo = (() => {
  const f = structuredClone(finances);
  if (f.plan.people.length < 2) f.plan.people.push({ id: 'sam', name: 'Sam', net: 1000, schedule: { every: 'month', start: '2026-01-12' } });
  const [one, two] = f.plan.people;
  const mark = { k401: one.id, sav: two.id };
  f.plan.accounts = f.plan.accounts.map((x) => (mark[x.id] ? { ...x, whose: mark[x.id] } : x));
  return f;
})();
// The made-up household the demo starts as (demo.json, from the same test).
const demo = JSON.parse(readFileSync(join(root, 'app', 'preview', 'demo.json'), 'utf8'));
export { demo, financesTwo, collected, financesFirst, finances, financesPending, householdShared, insightLedger, ledger, ledgerMonths, LOGO_FX, logoKeys, logoSheet, moneyIn, movedIn, paidCards, papersMock, ratedLoans, reviewLedger, since, wallosSubs };

// A collection: made-up cards, in a collectible account worth what they are.
export const pokemon = { id: 'pokemon-cards', name: 'Pokémon cards', kind: 'collectible', balance: 417.55, updated: '2026-10-29', history: [{ date: '2026-06-01', amount: 260 }, { date: '2026-10-29', amount: 417.55 }] };
export const collection = [
  { id: 'ember-fox', account: 'pokemon-cards', name: 'Ember Fox', set: 'Set A', number: '4/102', grade: 'Near mint', paid: 45, paidOn: '2025-11-03', price: 182.4, priceOn: '2026-10-29' },
  { id: 'moon-moth', account: 'pokemon-cards', name: 'Moon Moth', grade: 'Graded 9', paid: 120, price: 150, priceOn: '2026-10-02', typed: true },
  { id: 'tide-turtle', account: 'pokemon-cards', name: 'Tide Turtle', set: 'Set A', number: '2/102', paid: 30, price: 64.1, priceOn: '2026-10-29' },
  { id: 'leaf-lizard', account: 'pokemon-cards', name: 'Leaf Lizard', set: 'Set B', number: '44/64', paid: 8.5, price: 11.25, priceOn: '2026-10-29' },
  { id: 'volt-mouse', account: 'pokemon-cards', name: 'Volt Mouse', set: 'Promo', number: '25', paid: 12, price: 9.8, priceOn: '2026-10-29' },
];
