// Finances' smokes: reports, money flow, cash flow, budgets, categories and exports.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { host } from '../fixtures/home.mjs';
import { collection, pokemon, finances, ledger, ledgerMonths } from '../fixtures/finances.mjs';
import { finAt, finCardPage, finTab, flowTypical } from '../fixtures/steps-finances.mjs';

export const financesReportsSmokes = [
  // F12: each chart in one place. Money flow is Reports' (not Recurring's too), and a typical month is said once on
  // Recurring (Where it goes).
  { name: 'Finances: each chart in one place, Money flow on Reports, a typical month once on Recurring', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.locator('#finRoot .fx-payments').waitFor({ timeout: 5000 });
    if (await page.locator('#finRoot .fx-moneyflow').count()) throw new Error('Money flow still on Recurring');
    if (await page.locator('#finRoot .fx-monthsum').count()) throw new Error('A typical month card still on Recurring');
    const typical = await page.locator('#finRoot :text-matches("typical month", "i")').count();
    if (typical !== 1) throw new Error(`a typical month said ${typical} times on Recurring`);
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.locator('#finRoot .fx-reportsum').waitFor({ timeout: 5000 });
    if ((await page.locator('#finRoot .fx-moneyflow').count()) !== 1) throw new Error('Money flow not on Reports once');
    // The stretch's figures first, then the flow.
    const order = await page.$$eval('#finRoot .fx-reportsum, #finRoot .fx-moneyflow', (es) => es.map((e) => (e.classList.contains('fx-reportsum') ? 'sum' : 'flow')).join(','));
    if (order !== 'sum,flow') throw new Error(`Reports' order: ${order}`);
  } },
  // Money flow on Recurring: a typical month, each person's pay before taxes (Alex's $3,050 every other week is $6,608.33 a
  // month; $599 of each is taxes, $1,297.83 a month) into all of it, out to taxes, each kind of bill, and saving, which goes
  // into the 401(k), the Roth IRA, and savings, the rest kept as cash ($1,110.24, what was left over before). A band for each
  // way money goes; a box a button for each.
  { name: 'Finances: money flow, pay to bills, saving, and what is left', screen: 'finances', run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await flowTypical(page);
    await page.waitForSelector('.fx-moneyflow .fx-sankey svg', { timeout: 5000 });
    const rows = await page.$$eval('.fx-moneyflow .sr table tbody tr', (rs) => rs.map((r) => [...r.cells].map((c) => c.textContent).join('|')));
    for (const want of ["Alex's pay|Total income|$6,608.33", "Jordan's pay|Total income|$2,400.00", 'Total income|Taxes|$1,297.83', 'Expenses|Taken from pay|$255.67', 'Savings|Fidelity 401(k)|$396.50', 'Savings|Kept as cash|$1,110.24']) {
      if (!rows.includes(want)) throw new Error(`no ${want} in ${rows.join(' / ')}`);
    }
    if (rows.some((r) => r.startsWith('From your accounts'))) throw new Error('a month with more in than out takes from the accounts');
    const bands = await page.$$eval('.fx-moneyflow path.fx-sband', (ps) => ps.length);
    const boxes = await page.$$eval('.fx-moneyflow button.fx-snode', (bs) => bs.length);
    if (bands !== rows.length || boxes !== rows.length + 1) throw new Error(`${bands} bands and ${boxes} boxes for ${rows.length} rows`);
    if (!(await page.textContent('.fx-flowstrip')).replace(/\s+/g, '').includes('Saved$2,190.0724%savingsrate')) throw new Error('the strip: ' + await page.textContent('.fx-flowstrip'));
    await page.click('.fx-moneyflow button.fx-snode:has-text("Kept as cash")');
    await page.waitForSelector('.fx-flowpick p:has-text("stayed where it came in")', { timeout: 5000 });
  } },
  // Money flow on the Dashboard: this month from the ledger (Jordan's paycheck in; Costco and Trader Joe's are Food, Shell is
  // Car; the Roth IRA's transfer is saved). Picking a box lists what is behind it, each opening its transaction; ‹ goes to a
  // typical month from the plan, where Top 5 makes the rest Other; the keyboard picks a box too.
  { name: 'Finances: the money flow opens what is behind each box, month by month', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-moneyflow');
    await page.waitForSelector('#finances.active .fx-moneyflow .fx-periodname:text-is("Oct 2026")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-moneyflow .sr table tbody tr', (rs) => rs.map((r) => [...r.cells].map((c) => c.textContent).join('|')));
    for (const want of ["Jordan's paycheck|Total income|$2,400.00", 'Expenses|Food|$149.85', 'Expenses|Car|$48.20', 'Savings|Roth IRA|$250.00']) {
      if (!rows.includes(want)) throw new Error(`no ${want} in ${rows.join(' / ')}`);
    }
    await page.click('.fx-moneyflow button.fx-snode:has-text("Food")');
    await page.waitForSelector('.fx-flowpick h3:has-text("Food")', { timeout: 5000 });
    const items = await page.$$eval('.fx-flowpick li', (ls) => ls.map((l) => l.textContent));
    if (items.length !== 2 || !items[0].includes('Costco') || !items[0].includes('−$86.10') || !items[1].includes("Trader Joe's")) throw new Error(`food: ${items.join(' | ')}`);
    await page.click('.fx-flowpick li:has-text("Costco") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Costco")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.click('.fx-moneyflow button[aria-label="The month before"]');
    await page.waitForSelector('.fx-moneyflow .fx-periodname:text-is("A typical month")', { timeout: 5000 });
    if (await page.$('.fx-flowpick')) throw new Error('the box picked in October stays picked in another month');
    await page.selectOption('.fx-moneyflow select.fx-top', '5');
    await page.waitForSelector('.fx-moneyflow button.fx-snode:has-text("Other (3)")', { timeout: 5000 });
    await page.focus('.fx-moneyflow button.fx-snode:has-text("Taxes")');
    await page.keyboard.press('Enter');
    await page.waitForSelector('.fx-flowpick li:has-text("Alex\'s taxes")', { timeout: 5000 });
    if ((await page.getAttribute('.fx-moneyflow button.fx-snode:has-text("Taxes")', 'aria-pressed')) !== 'true') throw new Error('the box picked does not say so');
  } },
  { name: 'The phone, view only: the money flow opens, with nothing to change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Reports › Flow');
    await page.waitForSelector('.fx-moneyflow .fx-sankey svg', { timeout: 5000 });
    await page.click('.fx-moneyflow button.fx-snode:has-text("Food")');
    await page.waitForSelector('.fx-flowpick li:has-text("Costco")', { timeout: 5000 });
    if (await page.$('.fx-flowpick li button')) throw new Error('a phone that may only look can open a transaction');
  } },
  // A month that takes more than comes in: the rest comes out of the accounts, and nothing is left over.
  { name: 'Finances: money flow when a month takes more than comes in', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'rent', name: 'Rent', amount: 5000, kind: 'home', schedule: { every: 'month', start: '2026-01-01' } }] } } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await flowTypical(page);
    // Out: taxes, bills with rent, and $1,079.83 into savings accounts; in: $9,008.33; from the accounts, $3,889.76.
    await page.waitForSelector('.fx-moneyflow .sr table tbody tr:has-text("From your accounts"):has-text("$3,889.76")', { state: 'attached', timeout: 5000 });
    if ((await page.textContent('.fx-moneyflow .sr table')).includes('Kept as cash')) throw new Error('kept as cash with more out than in');
    if (!(await page.textContent('.fx-flowstrip')).includes('Short')) throw new Error('the strip does not say it is short');
  } },
  // A Reports row opens what is behind it: a category (a group finds its own, Food its Groceries) or a payee, on Transactions,
  // this month's; a category's line leads with its share of the spending, its own categories after.
  { name: 'Finances: a Reports row opens its transactions', screen: 'finances', run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const sub = (await page.textContent('.fx-bycat li:has(.grow > strong:text-is("Food")) .grow')).replace(/\s+/g, ' ');
    if (!sub.includes('30% of the spending · Groceries $149.85')) throw new Error(`Food says ${sub}`);
    await page.click('.fx-bycat li:has(.grow > strong:text-is("Food")) button');
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food' || (await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('not filtered to Food in October');
    const payees = await page.$$eval('.fx-txday li .grow > strong', (s) => s.map((x) => x.textContent));
    if (JSON.stringify(payees) !== JSON.stringify(['Costco', "Trader Joe's"])) throw new Error(`Food shows ${payees}`);
    await finTab(page, 'Reports');
    await page.click('.fx-payees li:has-text("Shell") button');
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txsearch')) !== 'Shell') throw new Error('not searched for Shell');
    // Opened again from its tab, Transactions shows everything.
    await finTab(page, 'Calendar');
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-transactions h2:text-matches("^[0-9]+ transactions$")', { timeout: 5000 });
  } },
  // The Dashboard's Cash flow and Where it goes each open Recurring, where the typical month is, payment by payment.
  // Where it goes lives on Recurring now: Cash flow is the Dashboard's card that opens it.
  { name: 'Finances: Cash flow opens Recurring', screen: 'finances', run: async (page) => {
    for (const card of ['.fx-flow']) {
      await finTab(page, 'Dashboard', { timeout: 5000 });
      await page.click(`${card} button[aria-label^="Open Recurring"]`, { timeout: 5000 });
      await page.waitForSelector('#finRoot .fx-topbar .fx-billview [aria-checked="true"]:text-is("List")', { timeout: 5000 });
      // A typical month is Where it goes there now (F12: said once, not in a card of its own too).
      await page.waitForSelector('#finRoot .fx-spend .fx-caption:text-is("Spent in a typical month")', { timeout: 5000 });
    }
  } },
  // Budgets, a page of its own on the computer (as the picture's menu): This month and the budgets, a
  // category opening its transactions; Transactions opens on its table. The phone keeps them over its Transactions.
  { name: 'Finances: Budgets is a page of its own, and Transactions opens on its table', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-transactions', { timeout: 5000 });
    if (await page.$('#finRoot .fx-txsum, #finRoot .fx-budgets')) throw new Error('This month or the budgets still sit over the table');
    await finTab(page, 'Budgets');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Budgets")', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-txsum .card-figure:has-text("Money in")', { timeout: 5000 });
    await page.click('#finRoot .fx-budgets li:has-text("Food") button', { timeout: 5000 });
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Transactions")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food') throw new Error('not filtered to Food');
    await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
    // The Dashboard's Budgets to watch opens it.
    await finTab(page, 'Dashboard');
    await page.click('#finRoot .fx-budgets button.fx-icon[aria-label="Open Budgets"]', { timeout: 5000 });
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Budgets")', { timeout: 5000 });
  } },
  // Spent this month, from the ledger, beside the latest transactions: its total and each category, largest first; a
  // category opens this month's transactions of it.
  { name: 'Finances: the Dashboard says what was spent this month, a category opening its transactions', screen: 'finances', run: async (page) => {
    // The month's total is the ring's middle, said once.
    await page.waitForSelector('.fx-spentmonth strong:text-is("$493")', { timeout: 5000 });
    if (await page.locator('.fx-spentmonth .fx-stat').count()) throw new Error('the total is there twice');
    const rows = await page.$$eval('.fx-spentmonth li .grow', (l) => l.map((x) => x.textContent.trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['Subscriptions', 'Food', 'Utilities', 'Car'])) throw new Error(`rows: ${rows}`);
    // On the computer's Dashboard it's the picture's Where the money went.
    if ((await page.textContent('.fx-spentmonth h2')).trim() !== 'Where the money went') throw new Error(`its title: ${await page.textContent('.fx-spentmonth h2')}`);
    await page.click('.fx-spentmonth li:has-text("Food") button');
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food') throw new Error('not filtered to Food');
  } },
  // Cash flow's last six months from the ledger (May to October, August on having transactions), in beside out; a month opens
  // its transactions. With one month alone (the default ledger), none: a typical month already says as much.
  { name: 'Finances: Cash flow shows the last six months, a month opening its transactions', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.waitForSelector('.fx-flow .fx-monthbar', { timeout: 5000 });
    const bars = await page.$$eval('.fx-flow .fx-monthbar', (b) => b.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    if (bars.length !== 6 || bars[0] !== 'May 2026: $0.00 in, $0.00 out, see its transactions' || bars[4] !== 'Sep 2026: $2,425.00 in, $200.00 out, see its transactions') throw new Error(`bars: ${JSON.stringify(bars)}`);
    await page.click('.fx-flow .fx-monthbar:has-text("Sep 2026")');
    await page.waitForSelector('.fx-transactions h2:text-is("4 transactions of 13")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-09') throw new Error('not filtered to September');
  } },
  { name: 'Finances: one month of transactions, no six months on Cash flow', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-flow .fx-tiles', { timeout: 5000 });
    if (await page.$('.fx-flow .fx-lastmonths')) throw new Error('six months drawn from one');
  } },
  // Reports' payees: the five largest, then Show all for every one (six in all of the ledger, Costco twice), and Show fewer.
  { name: 'Finances: Reports shows every payee on asking', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-reportsum button:text-is("All")');
    const count = () => page.$$eval('.fx-payees li', (l) => l.length);
    if ((await count()) !== 5) throw new Error(`${await count()} payees at first`);
    await page.click('.fx-payees button:text-is("Show all 6")');
    if ((await count()) !== 6) throw new Error(`${await count()} payees with all`);
    await page.click('.fx-payees button:text-is("Show fewer")');
    if ((await count()) !== 5) throw new Error(`${await count()} payees with fewer`);
  } },
  // Reports' month columns open what is behind them: In and out's September its transactions, and Food's October (the
  // largest category over the year, the trend's first) Food's of October.
  { name: 'Finances: a month on a Reports chart opens its transactions', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-reportsum button:text-is("3 months")');
    await page.locator('.fx-inout .fx-stackcol').nth(1).click({ timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("4 transactions of 13")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-09') throw new Error('not September');
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-trend h2:text-is("Food, month by month")', { timeout: 5000 });
    // In Food's own colour, as its rows and its slice are.
    const hue = await page.$eval('.fx-bycat li:has(.grow > strong:text-is("Food")) .fx-catbar', (e) => [...e.classList].find((c) => /^fx-h\d$/.test(c)));
    if (!hue || !(await page.$(`.fx-trend .fx-seg.${hue}`))) throw new Error(`the trend is not in Food's ${hue}`);
    await page.locator('.fx-trend .fx-stackcol').last().click();
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 13")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food' || (await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('not Food in October');
  } },
  // Where it goes: every kind its own colour (Cards was Spending's purple, Loans Car's yellow).
  { name: 'Finances: Where it goes draws each kind in a colour of its own', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-spend');
    await page.waitForSelector('.fx-spend .fx-spentrows li', { timeout: 5000 });
    const hues = await page.$$eval('.fx-spend .fx-spentrows li', (l) => l.map((x) => [x.querySelector('.grow').textContent, [...x.querySelector('.fx-dot').classList].find((c) => /^fx-h\d$/.test(c))]));
    const seen = new Map();
    for (const [label, hue] of hues) { if (seen.has(hue)) throw new Error(`${label} and ${seen.get(hue)} are both ${hue}`); seen.set(hue, label); }
  } },
  // A narrow Dashboard card puts its ring above the names, so no name breaks mid-word ("Utilitie / s"): the ring and its list side by side only where the card, not the window, has the room.
  ...[1000, 1180, 1440].map((w) => ({ name: `Finances: Where it goes and Spent this month break no name mid-word, at ${w}px`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: w, height: 900 });
    // Each card where it lives on the computer: Where it goes on Recurring, Where the money went on the Dashboard.
    const midWord = (els) => els.flatMap((el) => {
      const text = el.firstChild;
      if (!text || text.nodeType !== 3) return [];
      const out = [];
      for (const m of text.data.matchAll(/\S+/g)) {
        const r = document.createRange();
        r.setStart(text, m.index);
        r.setEnd(text, m.index + m[0].length);
        if (new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size > 1) out.push(m[0]);
      }
      return out;
    });
    await finCardPage(page, '.fx-spend');
    await page.waitForSelector('.fx-spend .fx-spentrows li', { timeout: 5000 });
    const broken = await page.$$eval('.fx-spend .fx-spentrows .grow > strong', midWord);
    await finTab(page, 'Dashboard');
    await page.waitForSelector('.fx-spentmonth', { timeout: 5000 });
    broken.push(...await page.$$eval('.fx-spentmonth .grow > strong, .fx-spentmonth .fx-legendlabel', midWord));
    if (broken.length) throw new Error(`broken mid-word: ${broken.join(', ')}`);
  } })),
  // Where it goes: a kind opens Recurring on its payments (Cards on Cards; Home, a bill, on Bills).
  { name: 'Finances: a kind on Where it goes opens its payments', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-spend');
    await page.click('.fx-spend li:has-text("Cards") button', { timeout: 5000 });
    await page.waitForSelector('.fx-payments .seg button[aria-checked=true]:has-text("Cards"), .fx-payments .seg button[aria-pressed=true]:has-text("Cards")', { timeout: 5000 });
    await finCardPage(page, '.fx-spend');
    await page.click('.fx-spend li:has-text("Home") button');
    await page.waitForSelector('.fx-payments .seg button[aria-checked=true]:has-text("Bills"), .fx-payments .seg button[aria-pressed=true]:has-text("Bills")', { timeout: 5000 });
  } },
  // A budget opens its transactions: on Transactions, Food's this month (its Groceries); on the Dashboard, Budgets to
  // watch's Subscriptions.
  { name: 'Finances: a budget opens its transactions', screen: 'finances', run: async (page) => {
    await page.click('.fx-budgets li:has-text("Subscriptions") button', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Subscriptions') throw new Error('not Subscriptions');
    await page.click('.fx-transactions .fx-txfilters button:text-is("Clear")');
    // The budgets are on Budgets on the computer.
    await finTab(page, 'Budgets');
    await page.click('.fx-budgets li:has(.grow > strong:text-is("Food")) button', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food' || (await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('not Food in October');
  } },
  // On a phone, a budget's figures take only the room they need: each bar keeps most of the row, the same as the others.
  { name: 'The phone: budgets keep their bars wide', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    if (await page.isVisible('.fx-budgets')) throw new Error('the budgets still push the transactions down');
    await finTab(page, 'Budgets', { timeout: 5000 });
    const bars = await page.$$eval('.fx-budgets li .fx-budgetbar', (b) => b.map((x) => Math.round(x.getBoundingClientRect().width)), { timeout: 5000 });
    const all = Math.round((await page.locator('.fx-budgetall .fx-budgetbar').boundingBox()).width);
    if (all < Math.max(...bars)) throw new Error(`all together ${all}, a budget ${bars}`);
    if (bars.length !== 3 || Math.min(...bars) < 150 || Math.max(...bars) - Math.min(...bars) > 1) throw new Error(`bars ${bars}`);
  } },
  // The Collection: made-up cards in a collectible account worth what they are.
  ...(() => {
    const withCards = { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, pokemon], collection } } };
    return [
      // The owner (Dec 19): sort the cards; and "15 cards, prices from Dec 13" never strands the 13.
      { name: 'Finances › Collection: cards sort by value, change, paid, name or set, the same with amounts hidden', screen: 'finances', mock: withCards, run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        await page.waitForSelector('.fx-cards .fx-cardsort', { timeout: 5000 });
        const names = () => page.$$eval('.fx-cards .fx-rows li', (ls) => ls.map((l) => l.querySelector('.title, strong')?.textContent.trim()));
        const want = { added: 'Ember Fox|Moon Moth|Tide Turtle|Leaf Lizard|Volt Mouse', value: 'Ember Fox|Moon Moth|Tide Turtle|Leaf Lizard|Volt Mouse', change: 'Ember Fox|Tide Turtle|Leaf Lizard|Moon Moth|Volt Mouse',
          paid: 'Moon Moth|Ember Fox|Tide Turtle|Volt Mouse|Leaf Lizard', name: 'Ember Fox|Leaf Lizard|Moon Moth|Tide Turtle|Volt Mouse', set: 'Volt Mouse|Tide Turtle|Ember Fox|Leaf Lizard|Moon Moth' };
        if ((await names()).join('|') !== want.added) throw new Error('as added: ' + (await names()).join(', '));
        for (const k of ['value', 'change', 'paid', 'name', 'set']) {
          await page.selectOption('.fx-cards .fx-cardsort', k);
          if ((await names()).join('|') !== want[k]) throw new Error(`by ${k}: ${(await names()).join(', ')}`);
        }
        // Amounts hidden: the order is the plan's, not the page's words.
        await page.selectOption('.fx-cards .fx-cardsort', 'value');
        await page.click('button[aria-label="Hide amounts"]', { timeout: 5000 });
        await page.waitForFunction(() => /•••/.test(document.querySelector('.fx-cards .fx-cardworth')?.textContent || ''), null, { timeout: 3000 });
        if ((await names()).join('|') !== want.value) throw new Error('hidden, by value: ' + (await names()).join(', '));
        // The title in a narrow window: "5 cards," and "prices from Oct 29" each whole, the date never alone on a line.
        await page.setViewportSize({ width: 780, height: 800 });
        await page.waitForTimeout(300);
        const parts = await page.$$eval('.fx-collcount > span', (ss) => ss.map((x) => new Set([...x.getClientRects()].map((r) => Math.round(r.top))).size));
        if (parts.length !== 2 || parts.some((n) => n !== 1)) throw new Error('the title broke inside a part: ' + parts.join(','));
      } },
      { name: 'Finances: the Collection lists your cards, and a card opens large', screen: 'finances', mock: withCards, run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        await page.waitForSelector('#finRoot .fx-collection .fx-figure, #finRoot .fx-collection .fx-stat', { timeout: 5000 });
        const head = await page.textContent('#finRoot .fx-collection');
        if (!head.includes('5 cards') || !head.includes('$417') || !head.includes('+$202.05') || !head.includes('$215.50')) throw new Error(`the collection says: ${head.replace(/\s+/g, ' ').slice(0, 300)}`);
        const rows = await page.$$eval('#finRoot .fx-cards li .grow > strong', (els) => els.map((e) => e.textContent));
        if (rows.join('|') !== 'Ember Fox|Moon Moth|Tide Turtle|Leaf Lizard|Volt Mouse') throw new Error(`rows: ${rows}`);
        const volt = await page.textContent('#finRoot .fx-cards li:has-text("Volt Mouse")');
        if (!volt.includes('$9.80') || !volt.includes('−$2.20') && !volt.includes('-$2.20')) throw new Error(`Volt Mouse: ${volt}`);
        await page.click('#finRoot .fx-cards li:has-text("Ember Fox") button.rowopen');
        await page.waitForSelector('#finRoot .fx-card h2:text-is("Ember Fox")', { timeout: 5000 });
        const card = await page.textContent('#finRoot .fx-card');
        if (!card.includes('$182') || !card.includes('You paid $45.00') || !card.includes('Set A · 4/102 · Near mint')) throw new Error(`the card's page: ${card.replace(/\s+/g, ' ').slice(0, 300)}`);
        if ((await finAt(page)) !== 'Collection') throw new Error('a card is not under the Collection');
        await page.click('#shellNav button.back');
        await page.waitForSelector('#finRoot .fx-cards', { timeout: 5000 });
      } },
      { name: 'Finances: Add a card keeps it in a new Pokémon cards account', screen: 'finances', run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        if (await page.$('#finRoot .fx-collection button:text-is("Add a card")')) throw new Error('Add a card twice on one page');
        await page.click('#finRoot .fx-addsplit > button >> nth=0');
        await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a card")', { timeout: 5000 });
        await page.fill('#finSheet label:has-text("Name") input', 'Ember Fox');
        await page.fill('#finSheet label:has-text("Number") input', '4/102');
        await page.fill('#finSheet label:has-text("Paid, each") input', '45');
        await page.fill('#finSheet label:has-text("Worth now, each") input', '182.40');
        await page.click('#finSheet button:text-is("Save")');
        await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
        const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
        const acct = saved?.accounts?.find((a) => a.kind === 'collectible' && a.name === 'Pokémon cards');
        const c = saved?.collection?.[0];
        if (!acct || c?.account !== acct.id || c.name !== 'Ember Fox' || c.number !== '4/102' || c.paid !== 45 || c.price !== 182.4 || !/^\d{4}-\d\d-\d\d$/.test(c.priceOn || '')) throw new Error(`saved: ${JSON.stringify({ acct, c })}`);
      } },
      { name: "Finances: a card's own photo, picked in its form, is kept and shown on its page", screen: 'finances', mock: withCards, run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        await page.click('#finRoot .fx-cards li:has-text("Ember Fox") button.rowopen');
        await page.click('#finRoot .fx-card button:text-is("Edit")', { timeout: 5000 });
        await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Ember Fox")', { timeout: 5000 });
        // A made-up photo (a plain 600×840 PNG), picked from a file.
        const png = await page.evaluate(async () => { const c = new OffscreenCanvas(600, 840); c.getContext('2d').fillRect(0, 0, 600, 840); const b = await c.convertToBlob({ type: 'image/png' }); return [...new Uint8Array(await b.arrayBuffer())]; });
        await page.setInputFiles('#finSheet .fx-cardphoto input[type=file]', { name: 'card.png', mimeType: 'image/png', buffer: Buffer.from(png) });
        await page.waitForSelector('#finSheet .fx-cardphoto img.fx-cardpic', { timeout: 5000 });
        const kept = await page.evaluate(() => Object.values(window.__MOCK.cardPictures || {})[0] || '');
        if (!kept.startsWith('data:image/jpeg;base64,')) throw new Error(`kept: ${kept.slice(0, 40)}`);
        await page.click('#finSheet button:text-is("Save")');
        await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
        const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.collection?.find((c) => c.name === 'Ember Fox'));
        if (saved?.picture !== 'ab'.repeat(16) + '.jpg') throw new Error(`the card's picture: ${saved?.picture}`);
        // Its page shows it, read back from the computer, large.
        await page.waitForSelector('#finRoot .fx-card img.fx-cardpic.lg[src^="data:image/jpeg"]', { timeout: 5000 });
      } },
      { name: "Finances: Update prices says what it read, and a card's page draws its price over time", screen: 'finances', mock: withCards, run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        await page.click('#finRoot .fx-collection button:text-is("Update prices")');
        await page.waitForSelector('#finRoot .fx-pricesaid:has-text("Updated 3 cards from TCGplayer\'s prices.")', { timeout: 5000 });
        const said = await page.textContent('#finRoot .fx-pricesaid');
        if (!said.includes('Not found: Leaf Lizard (check its name and number).') || !said.includes('More than one printing: Volt Mouse (add its set).') || !said.includes('1 card keeps your own price.')) throw new Error(`said: ${said}`);
        if (await page.evaluate(() => window.__MOCK.calls.FinancesUpdatePrices) !== 1) throw new Error('not asked once');
        await page.click('#finRoot .fx-cards li:has-text("Ember Fox") button.rowopen');
        await page.waitForSelector('#finRoot .fx-cardnow figure[aria-label*="price on each day"]', { timeout: 5000 });
      } },
      { name: 'The phone, view only: the Collection shows, with nothing to add or change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...withCards.finances, readOnly: true } }, run: async (page) => {
        await finTab(page, 'Collection', { timeout: 5000 });
        await page.waitForSelector('#finRoot .fx-cards li', { timeout: 5000 });
        if (await page.$('#finRoot .fx-addsplit, #finRoot button:text-is("Add a card")')) throw new Error('a look-only phone can add a card');
        if (await page.$('#finRoot .fx-collection button:text-is("Update prices")')) throw new Error('a look-only phone can update the prices');
        await page.click('#finRoot .fx-cards li:has-text("Ember Fox") button.rowopen');
        await page.waitForSelector('#finRoot .fx-card h2:text-is("Ember Fox")', { timeout: 5000 });
        if (await page.$('#finRoot .fx-card button:text-is("Edit")')) throw new Error('a look-only phone can edit a card');
      } },
    ];
  })(),
  // Step 5: the Dashboard looks back as well as ahead. Checking, last 90 days, from the balance
  // typed in through its transactions (the same line as the account's own page): 30 days or a year instead, another
  // account picked, and a day clicked opens it on the calendar. The title opens the account's page.
  { name: 'Finances: Reports looks back at an account, and a day opens on the calendar', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-lookback');
    await page.waitForSelector('#finRoot .fx-lookback h2:text-is("Chase Checking, last 90 days")', { timeout: 5000 });
    // Its last point is today's end, as the account's own page has it.
    const said = await page.getAttribute('#finRoot .fx-lookback figure', 'aria-label');
    await page.click('#finRoot .fx-lookback .seg button:text-is("A year")');
    await page.waitForSelector('#finRoot .fx-lookback h2:text-is("Chase Checking, last year")', { timeout: 5000 });
    await page.selectOption('#finRoot .fx-lookback select[aria-label="Account"]', { label: 'BofA Savings' });
    await page.waitForSelector('#finRoot .fx-lookback h2:text-is("BofA Savings, last year")', { timeout: 5000 });
    await page.selectOption('#finRoot .fx-lookback select[aria-label="Account"]', { label: 'Chase Checking' });
    await page.click('#finRoot .fx-lookback .seg button:text-is("90 days")');
    await page.click('#finRoot .fx-lookback button.fx-titleopen');
    await page.waitForSelector('#finRoot .fx-account h2:text-is("Chase Checking")', { timeout: 5000 });
    const own = await page.getAttribute('#finRoot .fx-acctbalance figure', 'aria-label');
    const today = (x) => x?.match(/(\S+) today$/)?.[1];
    if (!today(said) || today(said) !== today(own)) throw new Error(`Looking back ends at ${today(said)}, the account's page at ${today(own)}`);
    await finTab(page, 'Reports');
    // A day near the end (in October, which the calendar holds from the 1st): the one its tip names opens there.
    const plot = page.locator('#finRoot .fx-lookback .fx-plot');
    // hover waits until the page has stopped moving under it (Reports goes back to where it was scrolled as it fills in).
    const { width, height } = await plot.boundingBox();
    await plot.hover({ position: { x: width * 0.86, y: height / 2 }, timeout: 5000 });
    const day = await page.textContent('#finRoot .fx-lookback .fx-tip strong', { timeout: 5000 });
    await plot.click({ position: { x: width * 0.86, y: height / 2 }, timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-billview [aria-checked="true"]:text-is("Calendar")', { timeout: 5000 });
    const opened = await page.textContent('#finRoot .fx-dayone h2', { timeout: 5000 });
    if (!opened.includes(day.replace(/^\w+, /, ''))) throw new Error(`the tip said ${day}, the calendar opened ${opened}`);
  } },
  // On a phone, Reports' twelve months label every other month, this one always: no two labels touch.
  { name: 'The phone: a twelve-month chart\'s labels do not run together', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const shown = await page.$$eval('.fx-trend .fx-barlabels span', (l) => l.filter((x) => getComputedStyle(x).visibility === 'visible').map((x) => { const r = document.createRange(); r.selectNodeContents(x); const b = r.getBoundingClientRect(); return [x.textContent, b.left, b.right]; }), { timeout: 5000 });
    if (shown.at(-1)[0] !== 'Oct') throw new Error(`this month is not labelled: ${JSON.stringify(shown)}`);
    for (let i = 1; i < shown.length; i++) if (shown[i][1] < shown[i - 1][2] + 4) throw new Error(`${shown[i - 1][0]} and ${shown[i][0]} touch`);
  } },
  // Export CSV: the stretch's transactions (a tag's, when one is picked) for a spreadsheet, saved where the dialog says.
  { name: 'Finances: Reports exports the stretch as a CSV', screen: 'finances', run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-reportsum button:text-is("Export CSV")');
    await page.waitForSelector('.fx-exported:has-text("Saved to /Users/alex/Downloads/finances-2026-10-01-to-2026-10-31.csv")', { timeout: 5000 });
    let x = await page.evaluate(() => window.__MOCK.exported.at(-1));
    const lines = x.text.split('\r\n');
    if (lines[0] !== 'Date,Account,Payee,Category,Amount,Note,Tags,Transfer to' || lines.length !== 9 || lines[8] !== '') throw new Error(`exported ${JSON.stringify(lines)}`);
    for (const want of ['2026-10-28,Chase Checking,Shell,Gas,-48.20,Road trip,road trip,', '2026-10-27,Chase Checking,Roth IRA,,-250.00,,,Roth IRA', "2026-10-24,Chase Checking,Trader Joe's,Groceries,-63.75,,,"]) {
      if (!lines.includes(want)) throw new Error(`no line ${want} in ${JSON.stringify(lines)}`);
    }
    await page.selectOption('.fx-reportsum select[aria-label="Tag"]', 'road trip');
    await page.click('.fx-reportsum button:text-is("Export CSV")');
    await page.waitForSelector('.fx-exported:has-text("finances-2026-10-01-to-2026-10-31-road-trip.csv")', { timeout: 5000 });
    x = await page.evaluate(() => window.__MOCK.exported.at(-1));
    if (x.text.split('\r\n').length !== 3) throw new Error(`the tag's export: ${JSON.stringify(x.text)}`);
    // Cancelled, nothing is said.
    await page.evaluate(() => { window.__MOCK.exportPick = ''; });
    await page.click('.fx-reportsum button:text-is("Export CSV")');
    await page.waitForFunction(() => window.__MOCK.exported.length === 3, null, { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('.fx-exported').textContent === '', null, { timeout: 5000 });
  } },
  // Export (F18): the plan as JSON (finance.json's own shape), the year ahead as a CSV (each payday and payment with
  // checking after), and this month or the next on a page that prints itself; each says where it went.
  { name: 'Finances: Export the plan, the year ahead, and a month to print', screen: 'finances', run: async (page) => {
    // In the ▾ beside the main action (Finances' top bar).
    const menu = async (item) => {
      await page.click('#finRoot .fx-addsplit .fx-addmore', { timeout: 5000 });
      await page.click(`#finRoot .fx-addsplit [role=menuitem]:has-text("${item}")`, { timeout: 3000 });
    };
    await menu('Export the plan, as JSON');
    await page.waitForSelector('.fx-exportsaid:has-text("Saved to /Users/alex/Downloads/finances-plan-")', { timeout: 5000 });
    let x = await page.evaluate(() => window.__MOCK.exported.at(-1));
    if (!/^finances-plan-\d{4}-\d\d-\d\d\.json$/.test(x.name)) throw new Error('named ' + x.name);
    const plan = JSON.parse(x.text);
    if (!plan.accounts?.length || !plan.payments?.length || !plan.people?.length) throw new Error('the plan exported: ' + Object.keys(plan).join(', '));
    await menu('Export the year ahead');
    await page.waitForFunction(() => /^finances-ahead-.*\.csv$/.test(window.__MOCK.exported.at(-1).name), null, { timeout: 5000 });
    x = await page.evaluate(() => window.__MOCK.exported.at(-1));
    const lines = x.text.split('\r\n');
    if (lines[0] !== 'Date,What,Kind,Amount,Account,Checking after') throw new Error('header ' + lines[0]);
    if (!lines.some((l) => /,Payday,\d+\.\d\d,/.test(l)) || !lines.some((l) => /,Payment,-\d+\.\d\d,/.test(l))) throw new Error('no payday or payment: ' + lines.slice(0, 6).join(' | '));
    const dates = lines.slice(1, -1).map((l) => l.slice(0, 10));
    if (dates.join() !== [...dates].sort().join()) throw new Error('not oldest first');
    const months = new Set(dates.map((d) => d.slice(0, 7)));
    if (months.size < 12) throw new Error(`only ${months.size} months ahead`);
    await page.click('#finRoot .fx-addsplit .fx-addmore');
    const printItems = await page.$$eval('#finRoot .fx-addsplit [role=menuitem]', (b) => b.map((x) => x.textContent).filter((t) => t.startsWith('Print ')));
    if (printItems.length !== 2) throw new Error('print items: ' + printItems.join(', '));
    await page.click(`#finRoot .fx-addsplit [role=menuitem]:text-is("${printItems[0]}")`);
    await page.waitForSelector('.fx-exportsaid:has-text("Opened /Users/alex/Homelab/reports/finances/finances-")', { timeout: 5000 });
    const p = await page.evaluate(() => window.__MOCK.printed.at(-1));
    if (!/^finances-\d{4}-\d\d\.html$/.test(p.name) || !p.html.includes('<body onload="print()">') || !p.html.includes('<h1>Finances: ')) throw new Error('the page: ' + p.name);
    if (/<script|https?:\/\//.test(p.html)) throw new Error('the printed page loads something from elsewhere');
  } },
  // Tagged for taxes: a click on the form tags it, Reports adds the year up, and Export has those alone.
  { name: 'Finances: what is tagged for taxes is added up by year, and exported', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'a', date: '2026-03-02', account: 'chk', amount: -120, payee: 'Red Cross', category: 'Gifts', tags: ['tax'] },
    { id: 'b', date: '2026-10-28', account: 'chk', amount: -40, payee: 'Pharmacy', category: 'Health', tags: ['hsa'] },
    { id: 'c', date: '2025-05-05', account: 'chk', amount: -75, payee: 'Old gift', category: 'Gifts', tags: ['tax-deductible'] },
    { id: 'd', date: '2026-10-29', account: 'chk', amount: -9, payee: 'Lunch', category: 'Eating out' }] } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const said = async () => (await page.textContent('.fx-taxes .alertlist', { timeout: 5000 })).replace(/\s+/g, ' ');
    if (!/Tax-deductible.*\$120\.00.*HSA.*\$40\.00/.test(await said()) || /FSA|75/.test(await said())) throw new Error('2026: ' + await said());
    await assertCleanLayout(page);
    await page.click('.fx-taxes button:text-is("Export 2026")');
    await page.waitForFunction(() => window.__MOCK.exported?.length, null, { timeout: 5000 });
    const csv = await page.evaluate(() => JSON.stringify(window.__MOCK.exported.at(-1)));
    if (!csv.includes('taxes-2026.csv') || !csv.includes('Red Cross') || !csv.includes('Pharmacy') || /Lunch|Old gift/.test(csv)) throw new Error('exported ' + csv);
    await page.selectOption('.fx-taxes select', '2025');
    if (!/\$75\.00/.test(await said())) throw new Error('2025: ' + await said());
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions :text("Lunch")');
    // The tax tags wait behind Taxes, for one that has none.
    await page.waitForSelector('#finSheet .fx-extras', { timeout: 5000 });
    if (await page.$('#finSheet .fx-taxtags')) throw new Error('the tax tags are out on one that is not for taxes');
    await page.click('#finSheet .fx-extras button:text-is("Taxes")');
    await page.click('#finSheet .fx-taxtags button:text-is("FSA")', { timeout: 5000 });
    if (await page.inputValue('#finSheet label:has-text("Tags") input') !== 'fsa') throw new Error('not tagged');
    await page.click('#finSheet .fx-taxtags button:text-is("FSA")');
    if (await page.inputValue('#finSheet label:has-text("Tags") input') !== '') throw new Error('not untagged');
  } },
  // The page's name alone at the top, as Library's pages have: no trail to it, and nothing to press in it.
  { name: 'Finances: each page has its name at the top, with no breadcrumb', screen: 'finances', run: async (page) => {
    const title = async () => (await page.textContent('#finRoot .fx-topbar h1', { timeout: 5000 })).trim();
    if (await title() !== 'Finances') throw new Error('the Dashboard: ' + await title());
    for (const [tab, name] of [['Goals', 'Goals'], ['Investments', 'Investments'], ['Pay', 'Bills & paychecks']]) {
      await finTab(page, tab, { timeout: 5000 });
      if (await title() !== name) throw new Error(`${tab}: ${await title()}`);
      if (await page.locator('#finRoot .fx-topbar h1 button, #finRoot .fx-where').count() || (await page.textContent('#finRoot .fx-topbar')).includes('›')) throw new Error(`${tab}: the breadcrumb is back`);
    }
    await assertCleanLayout(page);
  } },
  // Finances' top bar on each system: the main action, its ▾, the eye and the customise button sit
  // level, their middles within half a pixel, on one row.
  ...[['Mac', 'MacIntel', 'macOS 26.0'], ['Windows', 'Win32', 'Windows 11'], ['Linux', 'Linux x86_64', 'Ubuntu 24.04']].map(([sys, platform, os]) => ({
    name: `Finances: the top bar's buttons sit level on ${sys}`, screen: 'finances', mock: { platform, host: { ...host, os } }, run: async (page) => {
      await page.waitForSelector('#finRoot .fx-topbar .fx-addmore', { timeout: 5000 });
      const mids = await page.evaluate(() => ['.fx-addsplit > .btn', '.fx-addmore', '.fx-topicons .fx-eye', '.fx-arrangebtn'].map((q) => {
        const r = document.querySelector('#finRoot .fx-topbar ' + q).getBoundingClientRect(); return r.top + r.height / 2;
      }));
      if (Math.max(...mids) - Math.min(...mids) > 0.5) throw new Error(`the buttons' middles: ${mids.map((m) => m.toFixed(1)).join(', ')}`);
    } })),
  // A phone allowed only to look exports too (it changes nothing): the plan downloads.
  { name: 'The phone, view only: Export downloads the plan', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await page.click('#finances .header .fx-export button[aria-haspopup=menu]:has-text("Export")', { timeout: 5000 });
    const [file] = await Promise.all([page.waitForEvent('download', { timeout: 5000 }), page.click('#finances .header [role=menuitem]:has-text("The plan, as JSON")')]);
    if (!/^finances-plan-.*\.json$/.test(file.suggestedFilename())) throw new Error('downloaded ' + file.suggestedFilename());
  } },
  { name: 'The phone, view only: Reports exports as a download', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const [file] = await Promise.all([page.waitForEvent('download', { timeout: 5000 }), page.click('.fx-reportsum button:text-is("Export CSV")')]);
    if (file.suggestedFilename() !== 'finances-2026-10-01-to-2026-10-31.csv') throw new Error(`downloaded ${file.suggestedFilename()}`);
    if (await page.evaluate(() => window.__MOCK.exported?.length)) throw new Error('the phone asked the computer to save');
    await page.waitForSelector('.fx-exported:has-text("Downloaded finances-2026-10-01-to-2026-10-31.csv")', { timeout: 5000 });
  } },
  // Renamed, a category's budget, what was moved to it and its rules go by the new name; one deleted hands its budget to
  // its group only when the group has none, and a rule that gave only that category goes.
  { name: 'Finances: a category renamed takes its budget and rules with it', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan,
    budgets: [{ category: 'Food', amount: 600 }, { category: 'Groceries', amount: 400 }, { category: 'Gas', amount: 90 }, { category: 'Eating out', amount: 80 }],
    budgetMoves: [{ day: '2026-10-20', from: 'Food', to: 'Groceries', amount: 5 }],
    rules: [{ match: 'KROGER', category: 'Groceries' }, { match: 'SHELL', payee: 'Shell', category: 'Gas' }] } } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Categories")');
    const row = (name) => `#finSheet .catlist li[data-was="${name}"]`;
    const opened = (name) => page.click(`${row(name)} .fx-catrow`, { timeout: 5000 });
    await opened('Groceries');
    await page.fill(`${row('Groceries')} input[aria-label="Name"]`, 'Food shopping', { timeout: 5000 });
    await opened('Gas');
    await page.click(`${row('Gas')} button:text-is("Delete")`);
    await opened('Eating out');
    await page.click(`${row('Eating out')} button:text-is("Delete")`);
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const p = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const got = JSON.stringify([p.budgets, p.budgetMoves, p.rules]);
    const want = JSON.stringify([[{ category: 'Food', amount: 600 }, { category: 'Food shopping', amount: 400 }, { category: 'Car', amount: 90 }], [{ day: '2026-10-20', from: 'Food', to: 'Food shopping', amount: 5 }],
      [{ match: 'KROGER', category: 'Food shopping' }, { match: 'SHELL', payee: 'Shell', category: 'Car' }]]);
    if (got !== want) throw new Error(got);
  } },
  // The categories: renamed on every transaction, deleted into its group, each name once.
  { name: 'Finances: categories renamed and deleted, the transactions following', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Categories")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Categories")', { timeout: 5000 });
    const row = (name) => `#finSheet .catlist li[data-was="${name}"]`;
    const opened = (name) => page.click(`${row(name)} .fx-catrow`, { timeout: 5000 });
    await opened('Groceries');
    await page.fill(`${row('Groceries')} input[aria-label="Name"]`, 'Food shopping');
    await opened('Gas');
    await page.click(`${row('Gas')} button:text-is("Delete")`);
    // Two of a name are refused, then put right.
    await page.click('#finSheet button:text-is("Add a category")');
    await page.fill('#finSheet .catlist li:last-child input[aria-label="Name"]', 'Travel');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Two categories are called “Travel”")', { timeout: 5000 });
    await page.fill('#finSheet .catlist li:last-child input[aria-label="Name"]', 'Pets');
    await page.selectOption('#finSheet .catlist li:last-child select[aria-label="Pets\'s icon"]', 'other');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const cats = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.categories);
    if (!cats?.some((c) => c.name === 'Food shopping' && c.parent === 'Food') || cats.some((c) => c.name === 'Gas' || c.name === 'Groceries') || !cats.some((c) => c.name === 'Pets' && c.icon === 'other')) throw new Error(`categories saved: ${JSON.stringify(cats?.map((c) => c.name))}`);
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const cat = (payee) => txs?.find((t) => t.payee === payee)?.category;
    if (cat("Trader Joe's") !== 'Food shopping' || cat('Costco') !== 'Food shopping' || cat('Shell') !== 'Car' || cat('Verizon') !== 'Utilities') throw new Error(`the ledger: ${JSON.stringify(txs?.map((t) => [t.payee, t.category]))}`);
  } },
  // A line each, one open at a time; a group renamed keeps its own, and what opens is whole on the screen.
  { name: 'The phone: Categories is a line each, one opened to change', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Categories")');
    const row = (name) => `#finSheet .catlist li[data-was="${name}"]`;
    await page.waitForSelector(row('Food'), { timeout: 5000 });
    if (await page.$('#finSheet .catlist :is(input, select), #finSheet .catlist button:text-is("Delete")')) throw new Error('fields or Delete show before one is opened');
    const tall = await page.$eval(row('Food'), (e) => e.offsetHeight);
    if (tall > 52) throw new Error(`a category is ${tall}px tall`);
    await page.click(`${row('Food')} .fx-catrow`);
    await page.fill(`${row('Food')} input[aria-label="Name"]`, '');
    await page.fill(`${row('Food')} input[aria-label="Name"]`, 'Eats');
    await page.click(`${row('Groceries')} .fx-catrow`);
    if ((await page.$$('#finSheet .fx-catedit')).length !== 1) throw new Error('two are open at once');
    const del = page.locator(`${row('Groceries')} button:text-is("Delete")`);
    const [b, foot] = [await del.boundingBox(), await page.locator('#finSheet button:text-is("Save")').boundingBox()];
    if (b.y + b.height > foot.y) throw new Error('Delete is under the form’s own buttons');
    if (await del.evaluate((e) => e.scrollWidth > e.clientWidth + 1)) throw new Error('Delete does not fit its button');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const cats = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).categories);
    if (cats.find((c) => c.name === 'Groceries')?.parent !== 'Eats' || cats.some((c) => c.parent === 'Food')) throw new Error('a group renamed lost what was under it: ' + JSON.stringify(cats.filter((c) => /Groc|Eat|Food/.test(c.name))));
  } },
  // Budgets: each category's this month from the ledger, what is left or how far over; Edit budgets changes them.
  { name: 'Finances: budgets say what is left, and over in red', screen: 'finances', run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    const left = (cat) => page.textContent(`.fx-budgets li:has(.grow > strong:text-is("${cat}")) .fx-budgetleft`, { timeout: 5000 });
    // What is left, and under it how much a day keeps it on budget to the month's end (Oct 30 and 31: two days; the
    // end is in the line under the name).
    for (const [cat, want] of [['Food', '$450.15 left$225.08 a day'], ['Car', '$251.80 left$125.90 a day'], ['Subscriptions', '$50.00 over']]) {
      if ((await left(cat)).replace(/\s+/g, ' ').trim() !== want) throw new Error(`${cat}: ${await left(cat)}`);
    }
    await page.waitForSelector('.fx-budgets li:has-text("Subscriptions") .fx-budgetleft.fx-out', { timeout: 5000 });
    await page.waitForSelector('.fx-budgets li:has-text("Food") .fx-budgetbar[aria-label="Food: $149.85 spent of $600.00"]', { timeout: 5000 });
    await page.click('.fx-budgets button:text-is("Edit budgets")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Budgets")', { timeout: 5000 });
    await page.fill('#finSheet input[aria-label="Budget 1 amount"]', '700');
    // A line each: only the category and its amount until one is pressed.
    if (await page.$('#finSheet .budgetlist select, #finSheet .budgetlist .fcheckbox')) throw new Error('every budget is open at once');
    await page.click('#finSheet .budgetlist li:nth-child(2) .fx-catrow');
    await page.click('#finSheet button[aria-label="Remove budget 2"]');
    await page.click('#finSheet button:text-is("Add a budget")');
    await page.click('#finSheet .budgetlist li:nth-child(3) .fx-cattagbtn');
    await page.click('.fx-catmenu .fx-catopt:text-is("Food")');
    await page.fill('#finSheet input[aria-label="Budget 3 amount"]', '50');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Food has two budgets")', { timeout: 5000 });
    await page.click('#finSheet .budgetlist li:nth-child(3) .fx-cattagbtn');
    await page.click('.fx-catmenu .fx-catopt:text-is("Utilities")');
    // No list of the browser's own anywhere in it.
    if (await page.locator('#finSheet .budgetlist select').count()) throw new Error('a budget opens the browser\'s own list');
    await page.click('#finSheet .budgetlist li:nth-child(3) button:text-is("Paycheck")');
    await page.click('#finSheet .budgetlist li:nth-child(3) .fcheckbox input');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const b = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.budgets);
    // Ticked today, it rolls over from today's pay period on (F13): the day it was turned on is kept.
    if (JSON.stringify(b) !== JSON.stringify([{ category: 'Food', amount: 700 }, { category: 'Subscriptions', amount: 150 }, { category: 'Utilities', amount: 50, per: 'paycheck', rollover: true, since: '2026-10-30' }])) throw new Error(`saved ${JSON.stringify(b)}`);
  } },
  // In columns on a computer, what is planned changed where it stands: Enter keeps it (Undo puts it back), Esc doesn't.
  { name: 'Finances: Budgets in columns, a planned amount changed in place', screen: 'finances', run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    const saved = () => page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.budgets?.[0].amount);
    if ((await page.textContent('.fx-tobudget')).replace(/\s+/g, ' ').trim() !== 'Left to budget $2,781$7,058 in · $2,544 bills · $683 saved · $1,050 budgets') throw new Error(await page.textContent('.fx-tobudget'));
    if (/ of \$/.test(await page.textContent('.fx-budgets'))) throw new Error('what was spent is said twice');
    const food = page.locator('.fx-planamount input[aria-label="Food budget"]');
    await food.fill('900'); await food.press('Escape');
    if (await food.inputValue() !== '600') throw new Error('Esc left ' + await food.inputValue());
    await food.fill('0'); await food.press('Enter');
    if (await food.inputValue() !== '600' || await saved() !== undefined) throw new Error('nothing was kept as a budget');
    await food.fill('650'); await food.press('Enter');
    await page.waitForSelector('.fx-tobudgetsum .fx-amount:text-is("$2,731")', { timeout: 5000 });
    if (await saved() !== 650) throw new Error('saved ' + await saved());
    await page.click('button:text-is("Undo")', { timeout: 5000 });
    await page.waitForSelector('.fx-tobudgetsum .fx-amount:text-is("$2,781")', { timeout: 5000 });
    await assertCleanLayout(page);
    // Hidden, nothing is left to read or change.
    await page.click('#finRoot .fx-eye');
    await page.waitForFunction(() => [...document.querySelectorAll('.fx-planamount input')].every((i) => i.disabled && i.value === '•••'), null, { timeout: 5000 });
    const text = await page.textContent('.fx-budgets');
    if (/\d/.test(text)) throw new Error('hidden, still: ' + text);
  } },
  { name: 'The phone: Budgets keeps its rows, with what is left to budget', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.waitForSelector('.fx-tobudgetsum .fx-amount:text-is("$2,781")', { timeout: 5000 });
    if (await page.locator('.fx-budgethead, .fx-planamount').count()) throw new Error('columns on a phone');
    await assertCleanLayout(page);
  } },
  // One gone over is covered from another with money left, for this month only; Undo puts it back, and what was moved can
  // be given back later. A budget with money left offers nothing.
  { name: 'Finances: a budget gone over is covered from another', screen: 'finances', run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.waitForSelector('.fx-cover button', { timeout: 5000 });
    if ((await page.$$('.fx-cover')).length !== 1) throw new Error('more than the one over offers to be covered');
    const says = (await page.textContent('.fx-cover button')).trim();
    if (!says.startsWith('Cover $50.00 from')) throw new Error('says ' + says);
    await page.click('.fx-cover button');
    const items = await page.$$eval('.fx-cover [role=menuitem]', (bs) => bs.map((b) => b.textContent));
    if (JSON.stringify(items) !== JSON.stringify(['Food · $450.15 left', 'Car · $251.80 left'])) throw new Error(JSON.stringify(items));
    if ((await page.textContent('.fx-cover .menufoot')) !== 'For this month only') throw new Error('does not say for how long');
    await page.click('.fx-cover [role=menuitem]:has-text("Food")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => { const p = window.__MOCK.financesSaved.at(-1); return [p.budgetMoves, p.budgets.map((b) => b.amount)]; });
    if (JSON.stringify(saved) !== JSON.stringify([[{ day: '2026-10-30', from: 'Food', to: 'Subscriptions', amount: 50 }], finances.plan.budgets.map((b) => b.amount)])) throw new Error('saved ' + JSON.stringify(saved));
    await page.click('button:text-is("Undo")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesSaved.length === 2 && !window.__MOCK.financesSaved[1].budgetMoves, null, { timeout: 5000 });
  } },
  { name: 'Finances: a budget covered says so, and can give it back', screen: 'finances', mock: { finances: { ...finances,
    plan: { ...finances.plan, budgetMoves: [{ day: '2026-10-20', from: 'Food', to: 'Subscriptions', amount: 50 }, { day: '2026-09-20', from: 'Car', to: 'Subscriptions', amount: 9 }] },
    budgets: finances.budgets.map((b) => (b.category === 'Subscriptions' ? { ...b, amount: b.amount + 50, moved: 50, left: 0 } : b.category === 'Food' ? { ...b, amount: b.amount - 50, moved: -50, left: b.left - 50 } : b)) } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    const sub = (cat) => page.textContent(`.fx-budgets li:has(.grow > strong:text-is("${cat}")) .grow > .muted`, { timeout: 5000 });
    if (!(await sub('Subscriptions')).includes('$50.00 moved in') || !(await sub('Food')).includes('$50.00 moved out')) throw new Error((await sub('Subscriptions')) + ' / ' + (await sub('Food')));
    if ((await page.$$('.fx-cover')).length !== 1) throw new Error('not one line of what was moved');
    await page.click('.fx-cover button:has-text("Moved")');
    await page.click('.fx-cover [role=menuitem]:text-is("Give back what was moved")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const left = await page.evaluate(() => window.__MOCK.financesSaved[0].budgetMoves);
    if (JSON.stringify(left) !== JSON.stringify([{ day: '2026-09-20', from: 'Car', to: 'Subscriptions', amount: 9 }])) throw new Error('kept ' + JSON.stringify(left));
  } },
  // F13, rollover adds up: a budget rolling over says what came with it, and one that rolled before the day it was
  // turned on was kept keeps last time's (the day before this month) when the form is saved; another stays as it was.
  { name: 'Finances: a budget rolling over says so, and keeps rolling from when it began', screen: 'finances', mock: { finances: { ...finances,
    plan: { ...finances.plan, budgets: [{ category: 'Food', amount: 600, rollover: true }, { category: 'Car', amount: 300, rollover: true, since: '2026-08-12' }, { category: 'Subscriptions', amount: 150 }] },
    budgets: finances.budgets.map((b) => (b.category === 'Food' ? { ...b, amount: 640, rolled: 40, left: 490.15 } : b.category === 'Car' ? { ...b, amount: 270, rolled: -30, left: 221.8 } : b)) } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    const sub = (cat) => page.textContent(`.fx-budgets li:has(.grow > strong:text-is("${cat}")) .grow > .muted`, { timeout: 5000 });
    if (!(await sub('Food')).includes('+$40.00 rolled over')) throw new Error(`Food: ${await sub('Food')}`);
    if (!(await sub('Car')).includes('−$30.00 rolled over')) throw new Error(`Car: ${await sub('Car')}`);
    // Planned is the budget as it was set; what rolled over is said beside it.
    if (await page.inputValue('.fx-planamount input[aria-label="Food budget"]') !== '600') throw new Error('planned counts what rolled over');
    if (await page.locator('.fx-budgets li:has(.grow > strong:text-is("Subscriptions")) :text("rolled")').count()) throw new Error('Subscriptions rolled over');
    if (await page.locator('.fx-budgets :text("from last time")').count()) throw new Error('a budget still says "from last time"');
    await page.click('.fx-budgets button:text-is("Edit budgets")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Budgets")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const b = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.budgets);
    if (JSON.stringify(b) !== JSON.stringify([{ category: 'Food', amount: 600, rollover: true, since: '2026-09-30' }, { category: 'Car', amount: 300, rollover: true, since: '2026-08-12' }, { category: 'Subscriptions', amount: 150 }])) throw new Error(`saved ${JSON.stringify(b)}`);
  } },
  // F13, Everything else: this month's spending no budget covers, last on Budgets, its categories a click away, each
  // opening its transactions; never on the Dashboard's Budgets to watch, nor with nothing in it.
  { name: 'Finances: Budgets says what no budget covers as Everything else', screen: 'finances', mock: { finances: { ...finances, unbudgeted: { start: '2026-10-01', last: '2026-10-31', spent: 107.5, categories: [{ category: 'Utilities', spent: 95 }, { category: '', spent: 12.5 }] } } }, run: async (page) => {
    if (await page.locator('.fx-budgets :text("Everything else")').count()) throw new Error('Everything else on the Dashboard\'s Budgets to watch');
    await finTab(page, 'Budgets', { timeout: 5000 });
    const names = await page.$$eval('.fx-budgets li .grow > strong', (ss) => ss.map((s) => s.textContent).join());
    if (names !== 'Food,Car,Subscriptions,Everything else') throw new Error(`Budgets lists ${names}`);
    const rest = '.fx-budgets li:has(.grow > strong:text-is("Everything else"))';
    const said = (await page.textContent(rest)).replace(/\s+/g, ' ').trim();
    if (said.includes('to Oct 31') || !said.includes('$107.50 spent')) throw new Error(`Everything else says ${said}`);
    if (await page.locator(`${rest} .fx-budgetbar`).count()) throw new Error('Everything else has a bar with no budget to fill');
    if (await page.locator('.fx-budgets li .grow > strong:text-is("Utilities")').count()) throw new Error('its categories shown before it was opened');
    await page.click(`${rest} button`);
    await page.waitForSelector(`${rest} button[aria-pressed="true"]`, { timeout: 5000 });
    const cats = await page.$$eval('.fx-budgets li:has(.fx-restlead)', (ls) => ls.map((l) => `${l.querySelector('.grow > strong').textContent} ${l.querySelector('.when').textContent}`));
    if (JSON.stringify(cats) !== JSON.stringify(['Utilities $95.00', 'No category $12.50'])) throw new Error(`its categories: ${JSON.stringify(cats)}`);
    if (await page.locator('.fx-budgets li:has(.fx-restlead):has-text("No category") button').count()) throw new Error('No category opens transactions it cannot filter to');
    await page.click('.fx-budgets li:has(.fx-restlead):has-text("Utilities") button');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Transactions")', { timeout: 5000 });
    if (await page.inputValue('.fx-transactions select[aria-label="Category"]') !== 'Utilities') throw new Error('Utilities opened another category');
  } },
  // A month before: its own spending against the budgets as they are, all of them together on top, and no pace or days
  // left, which are only this month's. Its transactions open for that month.
  { name: 'Finances: Budgets looks back a month at a time, with all of them together', screen: 'finances', mock: { finances: { ...finances, budgetMonths: [finances.budgetMonths[0], { month: '2026-09', amount: 1050, spent: 1100, budgets: [
    { category: 'Food', per: 'month', start: '2026-09-01', last: '2026-09-30', amount: 600, spent: 710, left: -110, pace: 600 }, { category: 'Car', per: 'month', start: '2026-09-01', last: '2026-09-30', amount: 300, spent: 295, left: 5, pace: 300 },
    { category: 'Subscriptions', per: 'month', start: '2026-09-01', last: '2026-09-30', amount: 150, spent: 95, left: 55, pace: 150 }], unbudgeted: { start: '2026-09-01', last: '2026-09-30', spent: 40, categories: [{ category: 'Gifts', spent: 40 }] } }] } }, run: async (page) => {
    if (await page.locator('.fx-budgetall, .fx-budgetmonth').count()) throw new Error('the months are on the Dashboard');
    await finTab(page, 'Budgets', { timeout: 5000 });
    const all = async () => (await page.textContent('.fx-budgetall')).replace(/\s+/g, ' ').trim();
    if (!/\$1,050\.00\s*\$398\.05/.test(await all()) || !(await all()).includes('$651.95 left')) throw new Error('this month: ' + await all());
    if (await page.isEnabled('.fx-budgetmonth button[aria-label="The month after"]')) throw new Error('a month after this one');
    await page.click('.fx-budgetmonth button[aria-label="The month before"]');
    await page.waitForSelector('.fx-budgetmonth :text-is("September")', { timeout: 5000 });
    if (!(await all()).includes('$50.00 over')) throw new Error('September: ' + await all());
    const food = (await page.textContent('.fx-budgets li:has(.grow > strong:text-is("Food"))')).replace(/\s+/g, ' ');
    if (!/\$600\.00\s*\$710\.00/.test(food) || !food.includes('$110.00 over') || /This month|a day/.test(food)) throw new Error('September’s food: ' + food);
    if (await page.locator('.fx-budgets .fx-budgetbar > i').count()) throw new Error('a pace for a month that is over');
    if (await page.isEnabled('.fx-budgetmonth button[aria-label="The month before"]')) throw new Error('a month before the first');
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('.fx-budgets').screenshot({ path: join(process.env.SMOKE_SHOTS, `budgets-past-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) }); }
    await page.click('.fx-budgets li:has(.grow > strong:text-is("Food")) button');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Transactions")', { timeout: 5000 });
    if (await page.inputValue('.fx-transactions select[aria-label="Category"]') !== 'Food') throw new Error('Food opened another category');
  } },
  { name: 'Finances: nothing outside the budgets, no Everything else', screen: 'finances', mock: { finances: { ...finances, unbudgeted: { start: '2026-10-01', last: '2026-10-31', spent: 0, categories: [] } } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.waitForSelector('.fx-budgets li .fx-budgetbar', { timeout: 5000 });
    if (await page.locator('.fx-budgets :text("Everything else")').count()) throw new Error('Everything else with nothing in it');
  } },
  // F13, a budget made from what was spent: the form adds one for each spending group without a budget (nor one of its
  // own), at its typical month; none offered once each has one.
  { name: 'Finances: budgets made from what was spent', screen: 'finances', mock: { finances: { ...finances,
    budgetIdeas: [{ category: 'Food', amount: 330 }, { category: 'Shopping', amount: 120 }, { category: 'Utilities', amount: 100 }, { category: 'Car', amount: 60 }],
    plan: { ...finances.plan, budgets: [{ category: 'Groceries', amount: 400 }, { category: 'Car', amount: 300 }] } } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.click('.fx-budgets button:text-is("Edit budgets")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Budgets")', { timeout: 5000 });
    // An empty row left from Add a budget goes; Food (Groceries is one of its own) and Car (budgeted) aren't offered.
    await page.click('#finSheet button:text-is("Add a budget")');
    await page.click('#finSheet button:text-is("From what was spent")');
    const rows = await page.$$eval('#finSheet .budgetlist li', (ls) => ls.map((l) => [l.querySelector('.fx-catrow .fx-cut').firstChild.textContent, l.querySelector('input[inputmode]').value, l.querySelector('.fx-catrow .fx-sub') ? 'other' : 'month']));
    if (JSON.stringify(rows) !== JSON.stringify([['Groceries', '400', 'month'], ['Car', '300', 'month'], ['Shopping', '120', 'month'], ['Utilities', '100', 'month']])) throw new Error(`the form: ${JSON.stringify(rows)}`);
    if (await page.locator('#finSheet button:text-is("From what was spent")').count()) throw new Error('From what was spent offered with every idea taken');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const b = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.budgets);
    if (JSON.stringify(b) !== JSON.stringify([{ category: 'Groceries', amount: 400 }, { category: 'Car', amount: 300 }, { category: 'Shopping', amount: 120 }, { category: 'Utilities', amount: 100 }])) throw new Error(`saved ${JSON.stringify(b)}`);
  } },
  { name: 'Finances: with nothing spent to go on, no budgets from it', screen: 'finances', mock: { finances: { ...finances, budgetIdeas: undefined } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.click('.fx-budgets button:text-is("Edit budgets")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Budgets")', { timeout: 5000 });
    if (await page.locator('#finSheet button:text-is("From what was spent")').count()) throw new Error('From what was spent with nothing spent to go on');
  } },
  { name: 'Finances: with no budgets, Budgets says what they are for', screen: 'finances', mock: { finances: { ...finances, budgets: undefined, plan: { ...finances.plan, budgets: undefined } } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.waitForSelector('.fx-budgets button:text-is("Set budgets")', { timeout: 5000 });
    await page.waitForSelector('.fx-budgets .fx-blank:has-text("No budgets yet") button:text-is("Set budgets")', { timeout: 5000 });
  } },
  // The Dashboard's Budgets to watch: only those over, ahead of their pace, or nine tenths gone; See all opens Transactions.
  { name: 'Finances: the Dashboard shows the budgets to watch', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-budgets h2:text-is("Budgets to watch")', { timeout: 5000 });
    const cats = await page.$$eval('.fx-budgets li .grow > strong', (ss) => ss.map((s) => s.textContent).join());
    if (cats !== 'Subscriptions') throw new Error(`to watch: ${cats}`);
    await page.click('.fx-budgets button.fx-icon[aria-label="Open Budgets"]');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Budgets")', { timeout: 5000 });
    await page.waitForSelector('.fx-budgets h2:text-is("Budgets")', { timeout: 5000 });
  } },
  { name: 'Finances: no budget to watch, no card', screen: 'finances', mock: { finances: { ...finances, budgets: finances.budgets.filter((b) => b.category !== 'Subscriptions') } }, run: async (page) => {
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    if (await page.$('.fx-budgets')) throw new Error('a Budgets to watch card with nothing to watch');
  } },
  // Reports: money in and out over a stretch, spending by category (a group with its own under it, a refund off),
  // where it went by payee, and month by month with a table for a screen reader; a transfer is neither.
  { name: 'Finances: reports, this month and three months', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const stat = async (cap) => (await page.textContent(`.fx-reportsum .fx-stat:has(.fx-caption:text-is("${cap}"))`, { timeout: 5000 })).replace(/\s+/g, '');
    if (!(await stat('Money in')).includes('$2,400') || !(await stat('Money out')).includes('$493')) throw new Error(`this month: ${await stat('Money in')} ${await stat('Money out')}`);
    const cats = () => page.$$eval('.fx-bycat .fx-rows > li', (ls) => ls.map((l) => `${l.querySelector('.grow > strong').textContent} ${l.querySelector('.when').textContent.trim()}`).join(', '));
    if ((await cats()) !== 'Subscriptions $200.00, Food $149.85, Utilities $95.00, Car $48.20') throw new Error(`by category: ${await cats()}`);
    await page.waitForSelector('.fx-bycat li:has-text("Food"):has-text("Groceries $149.85")', { timeout: 5000 });
    // No month by month for one month.
    if (await page.$('.fx-inout')) throw new Error('month by month for a single month');
    await page.click('.fx-reportsum [role=radio]:text-is("3 months")');
    if (!(await stat('Money in')).includes('$7,225') || !(await stat('Money out')).includes('$813')) throw new Error(`3 months: ${await stat('Money in')} ${await stat('Money out')}`);
    await page.waitForSelector('.fx-bycat li:has-text("Food"):has-text("$444.85"):has-text("Groceries $384.85 · Eating out $60.00")', { timeout: 5000 });
    const payees = await page.$$eval('.fx-payees .fx-rows > li', (ls) => ls.map((l) => `${l.querySelector('.grow > strong').textContent} ${l.querySelector('.when').textContent.trim()}`).join(', '));
    if (payees !== "Costco $226.10, Lumora Pro $200.00, Trader Joe's $183.75, Verizon $95.00, Chipotle $60.00") throw new Error(`payees: ${payees}`);
    await page.waitForSelector('.fx-payees li:has-text("Costco"):has-text("2 times")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-inout table.sr tbody tr', (rs) => rs.map((r) => r.textContent).join(' | '));
    if (rows !== 'Aug 2026$2,400.00$120.00 | Sep 2026$2,425.00$200.00 | Oct 2026$2,400.00$493.05') throw new Error(`months: ${rows}`);
  } },
  // A category's last twelve months, and this month so far against the same days a year before (Oct 31, 2025 is after them).
  { name: "Finances: a category's trend, and this month against a year before", screen: 'finances', mock: { ledger: { ...ledgerMonths, transactions: [
    { id: 'y1', date: '2025-10-12', account: 'chk', amount: -100, payee: "Trader Joe's", category: 'Groceries' },
    { id: 'y2', date: '2025-10-31', account: 'chk', amount: -50, payee: "Trader Joe's", category: 'Groceries' },
    ...ledgerMonths.transactions] } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('.fx-trend h2:text-is("Food, month by month")', { timeout: 5000 });
    const yoy = async () => (await page.textContent('.fx-trend .fx-yoy')).replace(/\s+/g, ' ').trim();
    if ((await yoy()) !== 'This month to Oct 30: $149.85; the same days of October 2025: $100.00, $49.85 more (50%).') throw new Error(`a year before: ${await yoy()}`);
    const rows = await page.$$eval('.fx-trend table.sr tbody tr', (rs) => rs.map((r) => r.textContent));
    if (rows.length !== 12 || rows[0] !== 'November 2025$0.00' || rows.slice(-3).join(' | ') !== 'August 2026$120.00 | September 2026$175.00 | October 2026$149.85') throw new Error(`trend: ${rows.join(' | ')}`);
    if ((await page.$$('.fx-trend .fx-stackcol')).length !== 12 || await page.$('.fx-trend .fx-netline')) throw new Error('the trend is not twelve bars and no line');
    await page.selectOption('.fx-trend select[aria-label="Which category"]', 'Car');
    await page.waitForSelector('.fx-trend h2:text-is("Car, month by month")', { timeout: 5000 });
    if ((await yoy()) !== 'This month to Oct 30: $48.20; the same days of October 2025: $0.00.') throw new Error(`Car a year before: ${await yoy()}`);
  } },
  { name: "Finances: a category's trend with no year before says only this month, and starts where the spending does", screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    const said = (await page.textContent('.fx-trend .fx-yoy', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (said !== 'This month to Oct 30: $149.85') throw new Error(`a year before that is not in: ${said}`);
    const rows = await page.$$eval('.fx-trend table.sr tbody tr', (rs) => rs.map((r) => r.textContent));
    if (rows.length !== 3 || rows[0] !== 'August 2026$120.00') throw new Error(`trend: ${rows.join(' | ')}`);
  } },
  // Any days, one account, and what changed against the stretch before: the filters under the title, not in it.
  { name: 'Finances: Reports for one account, over any days, with what changed', screen: 'finances', mock: { ledger: { ...ledgerMonths, transactions: [{ id: 'h0', date: '2026-08-02', account: 'chk', amount: -10, payee: 'Shell', category: 'Gas' }, ...ledgerMonths.transactions] } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    // The report leads the page; an account's balance is last.
    const order = await page.$$eval('#finRoot .fx-board > .fx-widget', (ws) => ws.map((w) => (w.classList.contains('fx-reportsum') ? 'report' : w.classList.contains('fx-lookback') ? 'account' : '')));
    if (order[0] !== 'report' || order.at(-1) !== 'account') throw new Error(`the page's order: ${order}`);
    if (await page.$('.fx-reportsum .fx-actions .seg, .fx-reportsum .fx-actions select')) throw new Error('the filters are still in the title');
    const stat = async (cap) => (await page.textContent(`.fx-reportsum .fx-stat:has(.fx-caption:text-is("${cap}"))`, { timeout: 5000 })).replace(/\s+/g, '');
    await page.waitForSelector('.fx-reportsum .fx-caption:text-is("Kept, 79% of what came in")', { timeout: 5000 });
    await page.click('.fx-reportsum [role=radio]:text-is("Last month")');
    await page.waitForSelector('.fx-changed .fx-sub:text-is("Against August")', { timeout: 5000 });
    const rows = () => page.$$eval('.fx-changed .fx-rows > li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()).join(' | '));
    if (!/^Food.*\$175\.00 from \$120\.00.*\$55\.00/.test(await rows())) throw new Error(`what changed: ${await rows()}`);
    // Dates opens on the days in view, and reads whichever are typed.
    await page.click('.fx-reportsum [role=radio]:text-is("Dates")');
    if ((await page.inputValue('.fx-reportsum input[aria-label="From"]')) !== '2026-09-01' || (await page.inputValue('.fx-reportsum input[aria-label="To"]')) !== '2026-09-30') throw new Error('Dates did not open on last month');
    await page.fill('.fx-reportsum input[aria-label="From"]', '2026-09-26');
    if (!(await stat('Money in')).includes('$25') || !(await stat('Money out')).includes('$140')) throw new Error(`typed days: ${await stat('Money in')} ${await stat('Money out')}`);
    if (await page.$('.fx-changed')) await page.waitForSelector('.fx-changed .fx-sub:text-is("Against the 5 days before")', { timeout: 5000 });
    await page.click('.fx-reportsum [role=radio]:text-is("All")');
    if (await page.$('.fx-changed, .fx-reportsum input[type=date]')) throw new Error('All is set against something, or still asks for days');
    // One account's only.
    const other = await page.$$eval('.fx-reportsum select[aria-label="Account"] option', (o) => o.map((x) => x.textContent));
    if (other[0] !== 'Every account' || other.length < 3) throw new Error(`accounts: ${other}`);
    const all = await stat('Money out');
    await page.selectOption('.fx-reportsum select[aria-label="Account"]', { label: other.find((x) => x !== 'Every account' && x !== 'Chase Checking') });
    await page.waitForFunction((was) => ![...document.querySelectorAll('.fx-reportsum .fx-stat')].some((x) => x.textContent.replace(/\s+/g, '') === was), all, { timeout: 5000 });
  } },
  // On a phone the stretches are a pop-up, each in full (the last was cut off), and what was kept is one line.
  { name: 'The phone: Reports picks its stretch from a pop-up, nothing cut off', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('.fx-reportfilters select[aria-label="Which stretch"]', { timeout: 5000 });
    if (await page.$('.fx-reportfilters [role=radiogroup], .fx-reportfilters .segmented')) throw new Error('the row of stretches is still there');
    await page.waitForFunction(() => [...document.querySelectorAll('.fx-reportsum .fx-caption')].some((e) => /^Kept, \d+%$/.test(e.textContent)), null, { timeout: 5000 });
    await page.selectOption('.fx-reportfilters select[aria-label="Which stretch"]', { label: 'Dates' });
    await page.waitForSelector('.fx-reportdates input[aria-label="From"]', { timeout: 5000 });
    // On the smallest iPhone too, both days stay inside the card.
    await page.setViewportSize({ width: 320, height: 640 });
    const over = await page.$eval('.fx-reportdates', (e) => Math.round(Math.max(...[...e.children].map((c) => c.getBoundingClientRect().right)) - e.closest('.card').getBoundingClientRect().right));
    if (over > 0) throw new Error(`the days run ${over}px past the card`);
  } },
  // A report narrowed is kept by name, opened with a click, and taken away with an Undo; This month has nothing to save.
  ...[['on the computer', {}], ['on a phone', { phone: ['companion', 'finances', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Finances: a report is saved by name, opened again and removed ${where}`, screen: 'finances', mock: { ledger: ledgerMonths }, ...o, run: async (page) => {
      if (small) await page.setViewportSize({ width: 390, height: 844 });
      await finTab(page, 'Reports', { timeout: 5000 });
      const row = '.fx-savedreports', sum = '.fx-reportsum';
      // A row of stretches on the computer, a pop-up on the phone.
      const stretch = (label) => (small ? page.selectOption(`${sum} select[aria-label="Which stretch"]`, { label }) : page.click(`${sum} [role=radio]:text-is("${label}")`));
      await page.waitForSelector(`${sum} .fx-stat`, { timeout: 5000 });
      if (await page.$(row)) throw new Error('This month offers to be saved');
      await stretch('3 months');
      await page.selectOption(`${sum} select[aria-label="Account"]`, { index: 1 });
      const account = await page.inputValue(`${sum} select[aria-label="Account"]`), figures = await page.textContent(`${sum} .fx-stats`);
      const box = `${row} input[aria-label="Report name"]`;
      await page.selectOption(`${sum} select[aria-label="Account"]`, '');
      await page.click(`${row} button:text-is("Save report")`);
      if ((await page.inputValue(box)) !== '3 months') throw new Error('suggested: ' + (await page.inputValue(box)));
      await page.click(`${row} button:text-is("Cancel")`);
      await stretch('This year');
      await page.click(`${row} button:text-is("Save report")`);
      if ((await page.inputValue(box)) !== 'This year') throw new Error('suggested: ' + (await page.inputValue(box)));
      await page.click(`${row} button:text-is("Cancel")`);
      await stretch('3 months');
      await page.selectOption(`${sum} select[aria-label="Account"]`, account);
      await page.click(`${row} button:text-is("Save report")`);
      if (!/, 3 months$/.test(await page.inputValue(box))) throw new Error('suggested: ' + (await page.inputValue(box)));
      await page.waitForFunction((b) => document.activeElement === document.querySelector(b), box, { timeout: 2000 });
      await page.keyboard.type('Everyday');
      await page.keyboard.press('Enter');
      const kept = `${row} .fx-pick:text-is("Everyday")`;
      await page.waitForSelector(`${kept}[aria-pressed=true]`, { timeout: 3000 });
      if (await page.$(`${box}, ${row} button:text-is("Save report")`)) throw new Error('still offers to save what is kept');
      const sent = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).reports);
      if (JSON.stringify(sent) !== JSON.stringify([{ stretch: 'three', account, name: 'Everyday' }])) throw new Error('kept: ' + JSON.stringify(sent));
      // A click on it goes back to This month, everyone's; another opens it as it was.
      await page.click(kept);
      await page.waitForSelector(`${kept}[aria-pressed=false]`, { timeout: 3000 });
      if ((await page.inputValue(`${sum} select[aria-label="Account"]`)) !== '') throw new Error('the account stayed on');
      await page.click(kept);
      await page.waitForFunction(([s, f]) => document.querySelector(s).textContent === f, [`${sum} .fx-stats`, figures], { timeout: 3000 });
      const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (over > 0) throw new Error(`the page scrolls sideways by ${over}`);
      await page.click(`${row} button:text-is("Remove")`);
      await page.waitForSelector(`${row} [role=status]:has-text("Removed")`, { timeout: 3000 });
      if (await page.$(kept)) throw new Error('still there once removed');
      await page.click(`${row} button:text-is("Undo")`);
      await page.waitForSelector(`${kept}[aria-pressed=true]`, { timeout: 3000 });
    } })),
  // View only: what is kept opens, and nothing offers to keep or remove.
  { name: 'The phone, view only: a saved report opens, with no Save or Remove', screen: 'finances', phone: ['companion', 'finances'], mock: { ledger: ledgerMonths, finances: { ...finances, readOnly: true, plan: { ...finances.plan, reports: [{ name: 'Three months', stretch: 'three' }] } } }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-savedreports .fx-pick:text-is("Three months")', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('.fx-reportsum select[aria-label="Which stretch"]')?.selectedOptions[0].textContent === '3 months', null, { timeout: 3000 });
    if (await page.$('.fx-savedreports button:text-is("Remove")')) throw new Error('Remove is offered');
    await page.selectOption('.fx-reportsum select[aria-label="Which stretch"]', { label: 'Last month' });
    if (await page.$('.fx-savedreports button:text-is("Save report")')) throw new Error('Save is offered');
  } },
  { name: 'Finances: reports with no transactions say so', screen: 'finances', mock: { ledger: null }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('.fin .fx-blank:has-text("Reports start with your first transaction")', { timeout: 5000 });
  } },
  // One colour per category, everywhere: Food (the third top category, so the third colour) on a transaction with no logo,
  // its budget, its row and bar on Reports, and its box in the money flow; a payment's kind takes its category's colour
  // (Groceries and gas is Shopping, the seventh). The icon reads on its tint at 4.5:1 (lint.mjs checks the tokens).
  { name: 'Finances: a category keeps one colour on every row, budget, report, and chart', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'd1', date: '2026-10-29', account: 'chk', amount: -12.5, payee: 'Corner Deli', category: 'Eating out', institution: 'none' }] } }, run: async (page) => {
    const tintOf = (sel) => page.$eval(sel, (e) => { const s = getComputedStyle(e); return `${s.backgroundColor}/${s.color}`; });
    await finCardPage(page, '.fx-moneyflow');
    await page.waitForSelector('.fx-moneyflow rect.fx-snoderect.fx-h3', { state: 'attached', timeout: 5000 });
    await finTab(page, 'Budgets');
    await page.waitForSelector('.fx-budgets li:has-text("Food") .fmark.tint.t3', { timeout: 5000 });
    const food = await tintOf('.fx-budgets li:has-text("Food") .fmark.tint');
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txday li:has-text("Corner Deli") .fmark.tint.t3', { timeout: 5000 });
    if ((await tintOf('.fx-txday li:has-text("Corner Deli") .fmark.tint')) !== food) throw new Error('the transaction and its budget differ in colour');
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-bycat li:has-text("Food") .fmark.tint.t3', { timeout: 5000 });
    if ((await tintOf('.fx-bycat li:has-text("Food") .fmark.tint')) !== food) throw new Error('the report row and the budget differ in colour');
    if (!(await page.$('.fx-bycat li:has-text("Food") .fx-catbar.fx-h3'))) throw new Error('the report bar is not in Food\'s colour');
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has-text("Groceries and gas") .fmark.tint.t7', { timeout: 5000 });
  } },
];
