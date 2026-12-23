// What Finances finds worth a look: a category past its usual month, a charge well over a payee's usual, and a regular
// price that went up; nothing until the ledger holds three full months, nor for a planned payment's charge (the
// plan's own widgets say those). Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { leftToBudget } from './web/src/finances/budgetPlan'; export { highlights, spendingPace } from './web/src/finances/reportData'; export { understand, answer } from './web/src/finances/ask'; export { partsOf, shopOf } from './web/src/finances/receiptRead'; export { insights, largeCharges } from './web/src/finances/insights'; export { whyOff, slips, offBy } from './web/src/finances/check'; export { safeToSpend } from './web/src/finances/safe'; export { moveRows, moveAccounts, moveIn, accountNamed } from './web/src/finances/moveIn'; export { ruleFor, ruled, withRules, allRules } from './web/src/finances/importData'; export { changes, stretchBefore, worthOver, ranges } from './web/src/finances/reportData'; export { assetMix, kindOfHolding } from './web/src/finances/assetMix'; export { recurringDue, transactionOf, maybePaid, skipKey } from './web/src/finances/recurring';`, resolveDir: root, loader: 'ts' }, bundle: true, format: 'esm', write: false, logLevel: 'warning', platform: 'neutral', mainFields: ['module', 'main'] });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`insights: ${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); failed++; } };

// What stood out in a year: planned bills, transfers and other years left out; one place that is both said once.
{
  const t = (payee, date, amount, more = {}) => ({ id: payee + date, payee, date, amount, account: 'chk', ...more });
  const list = [...Array(9)].map((_, i) => t('Cafe', `2026-0${i + 1}-05`, -5)).concat([t('Store', '2026-02-01', -300), t('Store', '2026-03-01', -200), t('Rent', '2026-04-01', -1500, { payment: 'rent' }),
    t('Fridge Co', '2026-05-09', -450), t('Sav', '2026-05-10', -9000, { to: 'sav' }), t('Old', '2025-05-09', -9999), t('Pay', '2026-05-09', 5000)]);
  const r = { from: '2026-01-01', to: '2026-12-31' };
  same('what stood out', m.highlights(list, r).map((h) => [h.what, h.name, h.sub || '', h.amount].join('|')), ['Most spent at|Store|2 times|500', 'Most visited|Cafe|9 times|45', 'Biggest purchase|Fridge Co|May 9|450', 'Most expensive month|April||1505']);
  same('too few to say', m.highlights(list.slice(0, 5), r), []);
}

// Spending by day, this month over last: transfers and pay left out, a refund taken off, a short month held level to the end.
{
  const t = (date, amount, more = {}) => ({ id: date + amount, payee: 'x', date, amount, account: 'chk', category: 'Food', ...more });
  const list = [t('2026-01-20', -1), t('2026-02-01', -100), t('2026-02-10', -50), t('2026-02-28', -30), t('2026-02-05', -900, { to: 'sav' }), t('2026-03-01', -20), t('2026-03-03', -60), t('2026-03-04', 10), t('2026-03-02', 4000, { category: 'Pay' }), t('2026-03-09', -500)];
  const p = m.spendingPace(list, [{ name: 'Food' }, { name: 'Pay', income: true }], '2026-03-05');
  same('this month by day', p.now, [20, 20, 80, 70, 70]);
  same('last month by day', [0, 8, 9, 27, 30].map((i) => p.then[i]), [100, 100, 150, 180, 180]);
  same('last month', [p.then.length, p.before, p.beforeEnd], [31, '2026-02-01', '2026-02-28']);
  same('January looks at December', m.spendingPace([t('2025-11-30', -1), t('2025-12-09', -5)], [], '2026-01-02').before, '2025-12-01');
  same('no whole month before', m.spendingPace(list.slice(2), [], '2026-03-05'), null);
}

// A receipt: its shop, and its parts, only when the things add up; the tax shared out, to the cent.
{
  const cats = ['Groceries', 'Home', 'Personal care', 'Shopping', 'Eating out', 'Other'].map((name) => ({ name }));
  const items = [['GG MILK', 4.19, 'grocery'], ['BANANAS', 1.77], ['TOWEL SET', 12, 'home'], ['TOOTHPASTE', 4.49]].map(([name, amount, section]) => ({ name, amount, section }));
  const parts = (r, total, shop) => m.partsOf(r, total, shop, cats).map((p) => [p.category, p.amount, p.note].join('|'));
  same('split by item', parts({ items, tax: 1.15 }, 23.6, 'Shopping'), ['Home|12.61|TOWEL SET', 'Groceries|6.27|GG MILK, BANANAS', 'Personal care|4.72|TOOTHPASTE']);
  same('the tax unread', parts({ items }, 23.6, 'Shopping').length, 3);
  same('things that miss some', parts({ items: items.slice(1), tax: 1.15 }, 23.6, 'Shopping'), []);
  same('all of a kind', parts({ items: items.slice(0, 2) }, 5.96, 'Groceries'), []);
  same('a restaurant', parts({ items, tax: 1.15 }, 23.6, 'Eating out'), []);
  same('the shop', [['123 456', 'SUPER TARGET', '100 Main Street'], ['WELCOME', '22 Oak Street', 'CORNER MARKET'], ["Luigi's Pizzeria"], ['12/20/2026']].map(m.shopOf), ['Target', 'Corner Market', "Luigi's Pizzeria", '']);
}

// Asked in plain words: the days, the category and what is wanted; plain words are left a plain search.
{
  const cats = ['Eating out', 'Groceries', 'Gas', 'Car', 'Fun', 'Income'];
  const said = (q) => { const a = m.understand(q, '2026-10-30', cats); return a && [a.want, a.from || '', a.to || '', a.when, a.category || '', a.way || '', a.words].join('|'); };
  for (const [q, want] of [
    ['costco', null], ['eating out', null], ['march of dimes', null], ['>100', null], ['oct 28', null], ['may', null], ['total wine', null], ['total on gas', 'sum||||Gas||'],
    ['eating out since June', 'sum|2026-06-01|2026-10-30|since June|Eating out||'],
    ['How much did I spend at Costco last month?', 'sum|2026-09-01|2026-09-30|last month||out|costco'],
    ['how much on restaurants in december', 'sum|2025-12-01|2025-12-31|in December 2025|Eating out||'],
    ['biggest purchase this year', 'biggest|2026-01-01|2026-12-31|this year||out|'],
    ['what was my biggest charge in 2025', 'biggest|2025-01-01|2025-12-31|in 2025||out|'],
    ['how often do I go to Starbucks', 'often||||||starbucks'],
    ['how much do we spend on groceries a month', 'average||||Groceries|out|'],
    ['average gas', 'average||||Gas||'],
    ['bed bath and beyond last 3 months', 'sum|2026-07-31|2026-10-30|in the last 3 months|||bed bath and beyond'],
    ['spent on fun from june to august', 'sum|2026-06-01|2026-08-31|June to August|Fun|out|'],
    ['groceries from november to january', 'sum|2025-11-01|2026-01-31|November 2025 to January|Groceries||'],
    ['kroger since july 4', 'sum|2026-07-04|2026-10-30|since Jul 4|||kroger'],
    ['how much did I make last year', 'sum|2025-01-01|2025-12-31|last year||in|'],
    ['last 7 days', 'sum|2026-10-24|2026-10-30|in the last 7 days|||'],
    ['yesterday', 'sum|2026-10-29|2026-10-29|yesterday|||'],
  ]) same(q, said(q), want);
  const t = (id, date, amount, more = {}) => ({ id, date, amount, account: 'chk', payee: id, ...more });
  const list = [t('a', '2026-08-01', -30), t('b', '2026-09-01', -50.5), t('c', '2026-10-01', -20), t('move', '2026-10-02', -900, { to: 'sav' }), t('ahead', '2026-11-05', -400)];
  const got = m.answer(list, (x) => x.amount, m.understand('costco since august', '2026-10-30', cats), '2026-10-30');
  same('what it comes to', [got.n, got.total, got.monthly, got.biggest.id, got.every], [3, -100.5, -40.25, 'b', 30]);
  same('nothing found', m.answer([], (x) => x.amount, m.understand('yesterday', '2026-10-30', cats), '2026-10-30').n, 0);
}

// What comes round by itself: each day nothing has paid, for two weeks, from the day itself.
{
  const pay = (id, more = {}) => ({ id, name: id, amount: 50, kind: 'subscriptions', schedule: { every: 'month', start: '2026-01-01' }, ...more });
  const view = (more = {}) => ({ today: '2026-10-30', checking: 'chk', paid: [], plan: { accounts: [{ id: 'chk', kind: 'checking' }, { id: 'bank', kind: 'card', simplefin: 'x' }, { id: 'sav', kind: 'savings' }], skipped: ['payment:skipped:2026-10-20'], payments: [
    pay('today'), pay('late'), pay('old'), pay('ahead'), pay('skipped'), pay('done'), pay('card', { card: 'visa' }), pay('nothing', { amount: 0 }), pay('new', { schedule: { every: 'month', start: '2026-10-25' } }),
    pay('food', { kind: 'spending' }), pay('weekly', { from: 'chk', to: 'sav', kind: 'savings' }), pay('rent in', { payer: 'Sam', to: 'sav' }), pay('bank new', { from: 'bank' }), pay('bank had', { from: 'bank' }), pay('bank fresh', { from: 'bank' })] },
    dues: { today: ['2026-09-30', '2026-10-30'], late: ['2026-10-16'], old: ['2026-10-15'], ahead: ['2026-10-31'], skipped: ['2026-10-20'], done: ['2026-10-21'], card: ['2026-10-21'], nothing: ['2026-10-21'], new: ['2026-10-20', '2026-10-25'],
      food: ['2026-10-24'], weekly: ['2026-10-19', '2026-10-26'], 'rent in': ['2026-10-29'], 'bank new': ['2026-10-20'], 'bank had': ['2026-10-20'], 'bank fresh': ['2026-10-28'] }, ...more });
  const paid = ['done:2026-10-21', 'bank had:2026-09-20', 'bank fresh:2026-09-28'].map((k) => ({ payment: k.split(':')[0], due: k.split(':')[1] }));
  const ledger = { transactions: [{ id: '1', date: '2026-10-01', account: 'chk', amount: -9, payee: 'late', category: 'Fun', payment: 'late' }] };
  const said = (v, l) => m.recurringDue(v, l).map((w) => `${w.payment} ${w.due.slice(5)}`);
  same('what came round', said(view({ paid }), ledger), ['late 10-16', 'weekly 10-19', 'bank had 10-20', 'new 10-25', 'weekly 10-26', 'rent in 10-29', 'today 10-30']);
  same('an allowance once paid by one transaction', said(view({ paid: [...paid, { payment: 'food', due: '2026-10-17' }] }), ledger).includes('food 10-24'), true);
  same('an account whose bank file comes in', said(view({ paid }), { transactions: [{ id: '2', date: '2026-10-12', account: 'chk', amount: -9, bank: 'f' }] }).filter((x) => !x.startsWith('rent')), ['bank had 10-20']);
  same('no transactions kept: nothing asked', said(view(), { transactions: [] }), []);
  const v = view({ paid });
  same('a transfer, no category', m.transactionOf(v, ledger, { payment: 'weekly', due: '2026-10-26' }), { id: '', date: '2026-10-26', account: 'chk', amount: -50, payee: 'weekly', payment: 'weekly', to: 'sav' });
  same('money in, where it goes', m.transactionOf(v, ledger, { payment: 'rent in', due: '2026-10-29' }), { id: '', date: '2026-10-29', account: 'sav', amount: 50, payee: 'rent in', payment: 'rent in' });
  same('its last category', m.transactionOf(v, ledger, { payment: 'late', due: '2026-10-16' }).category, 'Fun');
  same('its kind, with none before', m.transactionOf(v, ledger, { payment: 'today', due: '2026-10-30' }).category, 'Subscriptions');
  const near = (more) => ({ id: 'n', date: '2026-10-15', account: 'chk', amount: -49, payee: 'X', ...more });
  const may = (...ts) => m.maybePaid(v, { transactions: ts.map((t, i) => ({ ...near(t), id: String(i) })) }, { payment: 'late', due: '2026-10-16' }).map((t) => t.id);
  same('what may be it', may({}, { amount: -80 }, { amount: 50 }, { payment: 'today' }, { notPlanned: true }, { to: 'sav' }, { date: '2026-09-20' }, { amount: -50 }), ['7', '0']);
}

// An account that is off from its bank: each reason alone, what a click does about it, and none made up.
{
  const chk = { id: 'chk', name: 'Checking', kind: 'checking', updated: '2026-10-20' }, visa = { id: 'visa', name: 'Visa', kind: 'card', updated: '2026-10-20' };
  const plan = { accounts: [chk, visa], payments: [{ id: 'gym', name: 'Gym', amount: 30, kind: 'subscriptions', schedule: { every: 'month', start: '2026-01-02' } }, { id: 'rent', name: 'Rent', amount: 900, kind: 'bills', schedule: { every: 'month', start: '2026-01-25' } }] };
  const known = { today: '2026-10-30', checking: 'chk', dues: { gym: ['2026-11-02'], rent: ['2026-10-25'] }, since: [{ key: 'payment:rent:2026-10-25', date: '2026-10-25', payment: 'rent', amount: 900 }] };
  const tx = (id, date, amount, payee, more = {}) => ({ id, date, account: 'chk', amount, payee, ...more });
  const list = [tx('a', '2026-10-21', -45.2, 'Kroger'), tx('b', '2026-10-28', -12, 'Cafe'), tx('c', '2026-10-29', -12, 'cafe'), tx('d', '2026-10-27', -60, 'Shell'), tx('e', '2026-10-23', -77, 'Books', { account: 'visa' }), tx('f', '2026-10-19', -33, 'Early bird'), tx('g', '2026-10-22', -18, 'Bank row', { bank: 'x' })];
  const why = (diff, a = chk, k = known, l = list) => m.whyOff(a, diff, plan, { transactions: l }, k);
  const one = (diff, ...more) => why(diff, ...more).map((w) => w.key.split(':')[0] + (w.fix ? ': ' + w.fix : ''));
  same('nothing off, nothing said', why(0), []);
  same('in twice', one(12), ['twice: Remove one']);
  same('one of the two goes', why(12)[0].ledger(list).filter((t) => t.payee.toLowerCase() === 'cafe').length, 1);
  same('digits swapped', [one(2.7), why(2.7).map((w) => w.amount)], [['slip: Fix it'], [-42.5]]);
  same('digits put right', why(2.7)[0].ledger(list)[0].amount, -42.5);
  same('the wrong way round', [one(120), why(120)[0].ledger(list)[3].amount], [['turned: Turn it around'], 60]);
  same('assumed out, not yet', [one(900), why(900)[0].plan(plan).waiting], [['waits: Not yet'], ['payment:rent:2026-10-25']]);
  same('still on its way', [one(60), why(60)[0].coming], [['way: On its way'], -60]);
  same('two on their way', [one(72), why(72)[0].coming], [['way: On their way'], -72]);
  same('never got there', one(45.2), ['gone: Remove it']);
  same('on another account', [one(-77), why(-77)[0].ledger(list)[4].account], [['moved: Move it here'], 'chk']);
  same('came early', [one(-30), why(-30)[0].ledger(list).at(-1).payment, why(-30)[0].ledger(list).at(-1).date], [['early: Add it'], 'gym', '2026-10-30']);
  same('before the last balance', one(-33), ['before']);
  same('one from the bank is never doubted', one(18), []);
  same('nothing made up', one(3.33), []);
  same('a card owing more is a minus', m.offBy(visa, 110, 100), -10);
  same('slips', m.slips(45.2).includes(54.2) && m.slips(45.2).includes(452) && m.slips(45.2).includes(4.52) && !m.slips(45.2).includes(45.2), true);
}

// Safe to spend: the lowest day ahead is the limit, whichever paycheck it falls after; never under nothing.
{
  const day = (date, balance, events = []) => ({ date, balance, events });
  const v = (more = {}, accounts = []) => ({ today: '2026-10-30', checking: 'chk', start: {}, days: [day('2026-10-30', 900), day('2026-11-06', 1400), day('2026-12-01', 760, [{ payment: 'ins', amount: -640 }, { payment: 'x', amount: -5 }]), day('2026-12-04', 1900)],
    periods: [{ now: true, start: '2026-10-30' }, { start: '2026-11-06', pay: {} }], plan: { cushion: 500, accounts, payments: [{ id: 'cardpay', card: 'visa', amount: 0 }] }, ...more });
  const L = { payment: { ins: { name: 'Insurance' } } };
  const said = (view) => { const s = m.safeToSpend(view, L); return s && [s.free, s.short, s.day, s.cause, s.days, s.cards.length]; };
  same('the lowest day ahead', said(v()), [260, 0, '2026-12-01', 'Insurance', 7, 0]);
  const cards = [{ id: 'visa', name: 'Visa', kind: 'card', balance: 100 }, { id: 'amex', name: 'Amex', kind: 'card', balance: 200, pending: 10 }];
  same('a card nothing pays is spent already; one with a payment is in the days', said(v({}, cards)), [50, 0, '2026-12-01', 'Insurance', 7, 1]);
  same('short of the cushion', said(v({ days: [day('2026-10-30', 408)] })), [0, 92, '2026-10-30', '', 7, 0]);
  same('no paycheck ahead', said(v({ periods: [{ now: true, start: '2026-10-30' }] }))[4], 0);
  same('no checking', said(v({ checking: '' })), undefined);
}

// The stretch a report is set against, and what changed between the two.
{
  const at = (key, today, first = '2020-01-01') => { const b = m.stretchBefore(m.ranges(today, first).find((r) => r.key === key), today, first); return b && [b.now.from, b.now.to, b.then.from, b.then.to, b.name].join(' '); };
  same('this month, still going', at('month', '2026-10-30'), '2026-10-01 2026-10-30 2026-09-01 2026-09-30 September');
  same('the 31st against a shorter month', at('month', '2026-03-31'), '2026-03-01 2026-03-31 2026-02-01 2026-02-28 February');
  same('last month, whole against whole', at('last', '2026-03-15'), '2026-02-01 2026-02-28 2026-01-01 2026-01-31 January');
  same('three months over a new year', at('three', '2026-01-15'), '2025-11-01 2026-01-15 2025-08-01 2025-10-15 the 3 months before');
  same('this year on Feb 29', at('year', '2028-02-29'), '2028-01-01 2028-02-29 2027-01-01 2027-02-28 2027');
  same('last year', at('before', '2026-10-30'), '2025-01-01 2025-12-31 2024-01-01 2024-12-31 2024');
  same('all has nothing before it', at('all', '2026-10-30'), null);
  same('transactions that begin too late', at('month', '2026-10-30', '2026-09-20'), null);
  const days = (from, to) => { const b = m.stretchBefore({ key: 'dates', label: '', from, to }, '2026-10-30', '2020-01-01'); return b && [b.then.from, b.then.to, b.name].join(' '); };
  // Over the clocks going back, still ten days.
  same('typed days', days('2025-10-28', '2025-11-06'), '2025-10-18 2025-10-27 the 10 days before');
  same('one day', days('2026-10-10', '2026-10-10'), '2026-10-09 2026-10-09 the day before');
  same('days to come', days('2026-11-10', '2026-11-12'), null);
  const t = (date, amount, category) => ({ id: date + category, date, account: 'chk', amount, category });
  const oct = { from: '2026-10-01', to: '2026-10-31' }, sep = { from: '2026-09-01', to: '2026-09-30' };
  same('what changed, one gone and one new', m.changes([t('2026-09-02', -100, 'Food'), t('2026-10-02', -160, 'Food'), t('2026-09-03', -300, 'Travel'), t('2026-10-04', -40, 'Gifts'), t('2026-09-05', -50, 'Gas'), t('2026-10-05', -55, 'Gas')], [], oct, sep),
    [{ name: 'Travel', now: 0, then: 300 }, { name: 'Food', now: 160, then: 100 }, { name: 'Gifts', now: 40, then: 0 }]);
  const pts = [{ date: '2026-09-28', amount: 100 }, { date: '2026-10-15', amount: 130 }, { date: '2026-11-02', amount: 90 }];
  same('net worth over a month', m.worthOver(pts, oct), { from: 100, to: 130 });
  same('net worth not kept yet', m.worthOver(pts, { from: '2026-08-01', to: '2026-08-31' }), null);
}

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

// The same payee, account and sum a day apart: perhaps charged twice, listed first. Not on another account, nor weeks
// apart, nor where two a day is usual, nor once one came back, nor for small change.
{
  const two = (more = [], a = {}, b = {}) => m.insights([...base, tx('2026-12-09', -48.2, 'KROGER #412', 'Groceries', a), tx('2026-12-10', -48.2, 'KROGER #412', 'Groceries', b), ...more], [], today).filter((i) => i.kind === 'twice');
  same('charged twice', two(), [{ kind: 'twice', name: two()[0]?.name, amount: 48.2, usual: 48.2, date: '2026-12-10', category: 'Groceries' }]);
  same('on two accounts', two([], {}, { account: 'card' }), []);
  same('weeks apart', two([], { date: '2026-12-02' }), []);
  same('one came back', two([tx('2026-12-11', 48.2, 'KROGER #412', 'Groceries')]), []);
  same('two a day is usual', two([tx('2026-11-03', -48.2, 'KROGER #412', 'Groceries'), tx('2026-11-03', -48.2, 'KROGER #412', 'Groceries')]), []);
  same('small change', m.insights([tx('2026-12-10', -2.9, 'Metro', 'Transport'), tx('2026-12-10', -2.9, 'Metro', 'Transport')], [], today), []);
  same('a while ago', m.insights([tx('2026-11-20', -48, 'Kroger', 'Groceries'), tx('2026-11-20', -48, 'Kroger', 'Groceries')], [], today), []);
}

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

// The rule for a transaction, as finance.RuleFor finds it (TestRuleFor): its name before a start, then the narrower.
const rules = [{ match: 'Costco', category: 'Groceries' }, { match: 'Costco', category: 'Gas', min: 30, max: 60 }, { match: 'Costco', category: 'Card gas', min: 30, max: 60, account: 'amex' },
  { match: 'Costco', prefix: true, category: 'Any' }, { match: 'Costco Travel', prefix: true, category: 'Travel' }, { match: 'Rent', category: 'Big', min: 1000 }];
for (const [payee, account, amount, want] of [['COSTCO', 'chk', -12, 'Groceries'], ['Costco', 'chk', -30, 'Gas'], ['Costco', 'chk', 60, 'Gas'], ['Costco', 'chk', -60.01, 'Groceries'], ['Costco', 'amex', -45, 'Card gas'],
  ['Costco 114', 'amex', -45, 'Any'], ['Costco Travel 9', 'chk', -900, 'Travel'], ['Costcode', 'chk', -45, ''], ['Rent', 'chk', -999.99, ''], ['Rent', 'chk', -2000, 'Big'], ['', 'chk', -45, '']])
  same(`the rule for ${payee} ${amount} on ${account}`, m.ruleFor(rules, { payee, account, amount })?.category || '', want);
const split = { id: 's', payee: 'Costco', amount: -40, account: 'chk', category: undefined, splits: [{ category: 'Food', amount: -40 }], tags: ['trip'] };
same('a split one keeps its parts, and its tags', m.ruled(split, { match: 'Costco', category: 'Gas', tag: 'car' }), { ...split, tags: ['trip', 'car'] });
same('rules apart', (({ rules: a, narrowRules: b }) => [a.length, b.length])(m.withRules({}, [...rules, { match: 'Clinic', tag: 'hsa' }])), [3, 4]);
// Moving in: a file with every account in it. Made-up rows, as each app writes them.
const monarch = `Date,Merchant,Category,Account,Original Statement,Notes,Amount,Tags
2026-10-02,Corner Bakery,Restaurants & Bars,Everyday Checking (...1111),CORNER BAKERY 0042,,-12.30,
2026-10-03,Costco,Groceries,Rewards Card (...2222),COSTCO WHSE #1,"for the party, again",-80.00,"Trip,Food"
2026-10-05,Card Payment,Credit Card Payment,Everyday Checking (...1111),PAYMENT TO CARD,,-80.00,
2026-10-06,Payment,Credit Card Payment,Rewards Card (...2222),PAYMENT THANK YOU,,80.00,
2026-10-07,Card Payment,Transfer,Everyday Checking (...1111),ODD ONE,,-15.00,
2026-10-08,Acme,Paychecks,Everyday Checking (...1111),ACME PAYROLL,,900.00,`;
const moved = m.moveRows(monarch);
same('its accounts', m.moveAccounts(moved).map((a) => [a.name, a.rows, a.from, a.to]), [['Everyday Checking (...1111)', 4, '2026-10-02', '2026-10-08'], ['Rewards Card (...2222)', 2, '2026-10-03', '2026-10-06']]);
const goes = { 'Everyday Checking (...1111)': 'chk', 'Rewards Card (...2222)': 'card' }, cats = [{ name: 'groceries' }];
const got = m.moveIn(moved, goes, [], cats);
same('moved in', got.add.map((t) => [t.date, t.account, t.to || '', t.amount, t.payee, t.category || '', t.note || '', (t.tags || []).join('+'), !!t.review]), [
  ['2026-10-02', 'chk', '', -12.3, 'Corner Bakery', 'Restaurants & Bars', 'CORNER BAKERY 0042', '', false],
  ['2026-10-03', 'card', '', -80, 'Costco', 'groceries', 'for the party, again (COSTCO WHSE #1)', 'trip+food', false],
  ['2026-10-05', 'chk', 'card', -80, 'Card Payment', '', 'PAYMENT TO CARD', '', false], ['2026-10-07', 'chk', '', -15, 'Card Payment', '', 'ODD ONE', '', true], ['2026-10-08', 'chk', '', 900, 'Acme', 'Paychecks', 'ACME PAYROLL', '', false]]);
same('its count', [got.known, got.joined, got.categories], [0, 1, [{ name: 'Restaurants & Bars' }, { name: 'Paychecks', income: true }]]);
const twice = m.moveIn(moved, goes, got.add, cats);
same('brought in again: nothing, the transfer’s halves too', [twice.add.length, twice.known], [0, 6]);
same('one left out', m.moveIn(moved, { ...goes, 'Rewards Card (...2222)': '' }, [], cats).add.length, 4);
same('Mint', m.moveRows('Date,Description,Original Description,Amount,Transaction Type,Category,Account Name,Labels,Notes\n10/02/2026,Cafe,CAFE 1,4.50,debit,Coffee,A,,\n10/03/2026,Pay,PAY,20.00,credit,Income,B,,')?.map((r) => r.amount), [-4.5, 20]);
same('YNAB', m.moveRows('Account,Flag,Date,Payee,Category Group/Category,Category Group,Category,Memo,Outflow,Inflow,Cleared\nA,,10/02/2026,Cafe,Fun: Coffee,Fun,Coffee,,$4.50,$0.00,Cleared\nB,,10/03/2026,Pay,,,,,$0.00,$20.00,Cleared')?.map((r) => [r.amount, r.category || '']), [[-4.5, 'Coffee'], [20, '']]);
same('one account’s file is a bank’s', m.moveRows('Date,Description,Amount,Account\n10/02/2026,Cafe,-4.50,A\n10/03/2026,Shop,-5.50,A'), null);
same('which account', ['Chase Checking (...1111)', 'chase freedom', 'Chase', 'Rewards Card'].map((n) => m.accountNamed(n, [{ id: 'a', name: 'Chase Checking' }, { id: 'b', name: 'Chase Freedom' }, { id: 'c', name: 'Rewards Card' }])), ['a', 'b', '', 'c']);
// What a month has left to budget: pay, less saving, the bills no budget covers, and the budgets.
{
  const v = { today: '2026-10-30', checking: 'chk', categories: [{ name: 'Food' }, { name: 'Restaurants', parent: 'Food' }, { name: 'Subscriptions' }, { name: 'Home' }],
    plan: { accounts: [{ id: 'chk', kind: 'checking' }, { id: 'sav', kind: 'savings' }], people: [{ id: 'a', name: 'Alex', net: 1000, schedule: { every: 'twice a month', start: '2026-01-01' } }],
      payments: [{ id: 'rent', name: 'Rent', amount: 600, kind: 'home', schedule: { every: 'month', start: '2026-01-01' } }, { id: 'nf', name: 'Netflix', amount: 15, kind: 'subscriptions', schedule: { every: 'month', start: '2026-01-01' } },
        { id: 'card', name: 'Rewards Card', amount: 300, kind: 'cards', schedule: { every: 'month', start: '2026-01-01' } }, { id: 's', name: 'Put by', amount: 100, kind: 'savings', to: 'sav', schedule: { every: 'month', start: '2026-01-01' } }],
      budgets: [{ category: 'Food', amount: 400 }, { category: 'Restaurants', amount: 100 }, { category: 'Gas', amount: 50, per: 'paycheck' }] } };
  const L = { account: { chk: v.plan.accounts[0], sav: v.plan.accounts[1] }, person: {}, order: {}, payment: {} };
  // The restaurants are part of Food; gas is 50 twice a month; the card's payment is spending budgeted where it was made.
  same('left to budget', m.leftToBudget(v, L), { in: 2000, bills: 615, saved: 100, budgets: 500, left: 785 });
  v.plan.budgets.push({ category: 'Home', amount: 700 });
  same('a bill its budget covers is not counted twice', m.leftToBudget(v, L), { in: 2000, bills: 15, saved: 100, budgets: 1200, left: 685 });
  same('no budgets, nothing to say', m.leftToBudget({ ...v, plan: { ...v.plan, budgets: undefined } }, L), null);
}
if (failed) process.exit(1);
console.log('insights: ok');
