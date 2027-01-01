// Finances' smokes: the ledger: adding, finding, selecting, linking and receipts.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { finances, ledger, ledgerMonths, reviewLedger, financesPending } from '../fixtures/finances.mjs';
import { assertCleanLayout, safariBars } from '../fixtures/layout.mjs';
import { finAdd, finCardPage, finMore, finTab } from '../fixtures/steps-finances.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

// Every kind of row: a short and a long category, a split, none, a transfer, a note with tags and a receipt, an account that is gone.
const kinds = [{ category: 'Gas' }, { category: 'Groceries' }, { category: 'Subscriptions and memberships' }, {}, { splits: [{ category: 'Groceries', amount: -20 }, { category: 'Eating out', amount: -22 }] },
  { to: 'sav', payee: '' }, { category: 'Gas', note: 'Filled up before the drive', tags: ['trip', 'shared'], receipt: 'r.jpg' }, { category: 'Gas', account: 'gone' }, { category: 'Income', amount: 12345.67 }, { category: 'Gas', payee: 'A Shop With A Very Long Name That Goes On And On' }];
const mixed = { ...ledger, transactions: [...kinds.map((k, i) => ({ id: `k${i}`, date: `2026-10-${String(29 - (i % 3) * 13).padStart(2, '0')}`, account: i % 2 ? 'visa' : 'chk', amount: -42 - i, payee: `Shop ${i}`, ...k })), ...ledger.transactions] };
const oneEdge = (page, flat) => page.evaluate((flat) => {
  const rows = [...document.querySelectorAll('.fx-transactions .fx-rows li')].filter((l) => l.querySelector('.fx-txacct'));
  const seen = (e) => e && e.getClientRects().length ? e.getBoundingClientRect() : null;
  const at = (sel, side) => [...new Set(rows.map((l) => seen(l.querySelector(sel))).filter(Boolean).map((r) => Math.round(r[side])))];
  const wide = !!seen(document.querySelector('.fx-txhead')), wrong = [];
  const one = (what, xs) => { if (xs.length !== 1) wrong.push(`${what} at ${xs}`); };
  one('accounts', at('.fx-txacct', 'left')); one('their names', at('.fx-txacctname', 'left')); one('amounts end', at('.when', 'right'));
  one(wide ? 'categories' : 'categories end', at('.fx-txcat', wide ? 'left' : 'right'));
  if (!wide && !flat) one('accounts and payees', [...new Set([...at('.fx-txacct', 'left'), ...at('.grow > strong', 'left')])]);
  for (const l of rows) {
    const [c, a] = ['.fx-txcat', '.fx-txacct'].map((s) => seen(l.querySelector(s)));
    if (c && a && Math.abs(c.top + c.height / 2 - a.top - a.height / 2) > 1.5) wrong.push(`${l.innerText.split('\n')[0]}: the category is ${Math.round(c.top + c.height / 2 - a.top - a.height / 2)}px off its account's line`);
    if (c && a && c.left < a.right - 1 && c.right > a.left + 1) wrong.push(`${l.innerText.split('\n')[0]}: they overlap`);
  }
  return wrong;
}, flat);

export const financesTransactionsSmokes = [
  // The account came after the category, so it started wherever that ended (the owner, Dec 26).
  ...[['app', undefined, [860, 940, 1024, 1100, 1280, 1728, 3440]], ['phone', ['companion', 'finances', 'can-change'], [350, 390, 440, 600, 744, 834, 1024, 1180, 1366]]].map(([where, phone, widths]) => ({
  name: `Finances: Transactions' accounts start in one line at every width (${where})`, screen: 'finances', phone, mock: { finances: financesPending, ledger: mixed }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Shop 0")', { timeout: 5000 });
    const wrong = [];
    for (const flat of [false, true]) {
      if (flat) await page.evaluate(() => { const s = document.querySelector('.fx-txsortpick'); s.value = 'account:true'; s.dispatchEvent(new Event('change', { bubbles: true })); });
      if (flat) await page.waitForSelector('.fx-transactions .fx-txflat', { timeout: 5000 });
      for (const w of widths) {
        await page.setViewportSize({ width: w, height: 900 });
        await page.waitForTimeout(120);
        for (const x of await oneEdge(page, flat)) wrong.push(`${w}px${flat ? ', sorted' : ''}: ${x}`);
      }
    }
    if (wrong.length) throw new Error(wrong.join('; '));
    await assertCleanLayout(page);
  } })),
  // Found by a whole year, by any dates, and by an amount and more; the found ones tagged at once, with Undo.
  { name: 'Finances: transactions by year, by dates and by amount, and many tagged at once with Undo', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const month = '.fx-txfilters select[aria-label="Month"]', total = async () => Number((await page.innerText('.fx-txsummary strong')).replace(/,/g, ''));
    const count = (f) => ledgerMonths.transactions.filter(f).length, every = ledgerMonths.transactions.length;
    await page.selectOption(month, 'year:2026');
    if ((await total()) !== count((t) => t.date.startsWith('2026'))) throw new Error(`2026 shows ${await total()}`);
    if (await page.locator('.fx-txfilters .fx-reportdates').count()) throw new Error('dates to type before Dates is picked');
    await page.selectOption(month, 'dates');
    await page.fill('.fx-txfilters input[aria-label="From"]', '2026-09-12');
    await page.fill('.fx-txfilters input[aria-label="To"]', '2026-09-27');
    await page.waitForSelector('.fx-txchip:has-text("12")', { timeout: 5000 });
    const mid = count((t) => t.date >= '2026-09-12' && t.date <= '2026-09-27');
    if ((await total()) !== mid || mid === every) throw new Error(`the dates show ${await total()}, not ${mid}`);
    await page.click('.fx-txclear');
    await page.fill('.fx-txsearch', '> 100');
    const big = count((t) => Math.abs(t.amount) >= 100);
    if ((await total()) !== big) throw new Error(`over 100 shows ${await total()}, not ${big}`);
    await page.click('.fx-transactions button:text-is("Select")');
    await page.click('.fx-txpick button:has-text("Select all")');
    if (!(await page.isDisabled('.fx-txpick button:text-is("Add tag")'))) throw new Error('Add tag with no tag typed');
    await page.fill('.fx-txpick input[aria-label="Tag for the selected"]', '#Big');
    const tops = await page.$$eval('.fx-txpick > :is(button, select)', (l) => l.map((e) => { const r = e.getBoundingClientRect(); return Math.round(r.top + r.height / 2); }));
    if (Math.max(...tops) - Math.min(...tops) > 4) throw new Error(`the selection's controls are on more than one line: ${tops}`);
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('.fx-transactions').screenshot({ path: join(process.env.SMOKE_SHOTS, `tagging-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) }); }
    await page.click('.fx-txpick button:text-is("Add tag")');
    await page.waitForFunction((n) => window.__MOCK.ledgerSaved?.at(-1).transactions.filter((t) => t.tags?.includes('big')).length === n, big, { timeout: 5000 });
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2 && !window.__MOCK.ledgerSaved.at(-1).transactions.some((t) => t.tags?.includes('big')), null, { timeout: 5000 });
  } },
  // The owner (Dec 19), at a split window's width: the buttons wrapped raggedly, the filters cut to "Every a…", and the
  // column names that sort were hidden, so nothing sorted. A Sort pop-up there, the filters whole, the buttons from the left.
  { name: 'Finances › Transactions, narrow: a Sort pop-up, filters whole, buttons from the left; wide: the columns sort, no pop-up', screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: 780, height: 800 });
    await finTab(page, 'Transactions', { timeout: 5000 });
    const pick = page.locator('.fx-transactions .fx-txsortpick');
    await pick.waitFor({ state: 'visible', timeout: 5000 });
    if (await page.locator('.fx-transactions .fx-txhead').isVisible()) throw new Error('the column names show at 780 as well as the pop-up');
    const first = () => page.$$eval('.fx-transactions .fx-rows li', (ls) => ls.slice(0, 1).map((l) => l.querySelector('.grow strong, strong')?.textContent.trim())[0]);
    await pick.selectOption('amount:true');
    if ((await first()) !== 'Roth IRA') throw new Error('most out first: ' + await first());
    await pick.selectOption('amount:false');
    if ((await first()) !== "Jordan's paycheck") throw new Error('most in first: ' + await first());
    // The same order with the amounts hidden: sorted from the ledger, not the page's words.
    await page.click('button[aria-label="Hide amounts"]', { timeout: 5000 });
    await page.waitForFunction(() => /•••/.test(document.querySelector('.fx-transactions .fx-rows li')?.textContent || ''), null, { timeout: 3000 });
    if ((await first()) !== "Jordan's paycheck") throw new Error('hidden, most in first: ' + await first());
    await pick.selectOption('payee:true');
    const payees = await page.$$eval('.fx-transactions .fx-rows li', (ls) => ls.map((l) => l.querySelector('.grow strong, strong')?.textContent.trim()));
    if (payees.join('|') !== payees.slice().sort((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' })).join('|')) throw new Error('payee A to Z: ' + payees.join(', '));
    // The filters each at least 150px, none cut; the buttons on a row of their own, starting under the title.
    const narrow = await page.$$eval('.fx-txselects > select', (ss) => ss.filter((x) => x.checkVisibility()).map((x) => Math.round(x.getBoundingClientRect().width)).filter((w) => w < 150));
    if (narrow.length) throw new Error('a filter cut narrow: ' + narrow.join(', '));
    const [title, btn] = await page.evaluate(() => [document.querySelector('.fx-transactions > .row > h2'), document.querySelector('.fx-transactions > .row > .fx-actions > button')].map((e) => Math.round(e.getBoundingClientRect().left)));
    if (btn !== title) throw new Error(`the buttons start at ${btn}, the title at ${title}`);
    // Wide: the column names sort; the pop-up goes, the choice kept.
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.waitForSelector('.fx-transactions .fx-txhead', { state: 'visible', timeout: 5000 });
    if (await pick.isVisible()) throw new Error('the Sort pop-up shows beside the column names');
    if ((await page.getAttribute('.fx-txcol-payee', 'aria-pressed')) !== 'true') throw new Error('the payee sort was not kept for the columns');
  } },
  // The owner (Dec 22): a card's file leaves its reference number as the note ('3202…'), and it read as a line of its own
  // under the payee. It stays in the transaction, for imports to know it again; a note a person wrote still shows.
  { name: "Finances › Transactions: a bank's reference number isn't shown, a written note is", screen: 'finances', mock: { ledger: { ...ledger, transactions: [
    { id: 'n1', date: '2026-10-30', account: 'visa', amount: -18.2, payee: 'Kroger', category: 'Groceries', note: "'320261230004567891'" },
    { id: 'n2', date: '2026-10-30', account: 'visa', amount: -9.5, payee: 'Costco', category: 'Groceries', note: "'320261230004567892' (COSTCO WHSE 0118 SPRINGFIELD OH)" },
    { id: 'n3', date: '2026-10-30', account: 'visa', amount: -7, payee: 'Chipotle', note: 'Birthday lunch' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions .fx-rows li', { timeout: 5000 });
    const text = await page.locator('.fx-transactions .fx-rows').evaluateAll((all) => all.map((x) => x.textContent).join(' '));
    if (/32026|SPRINGFIELD/.test(text)) throw new Error('the reference number shows: ' + text);
    if (!text.includes('Birthday lunch')) throw new Error('a written note went too: ' + text);
    const kept = await page.evaluate(() => window.__MOCK.ledger.transactions[0].note);
    if (kept !== "'320261230004567891'") throw new Error('the note itself changed: ' + kept);
  } },
  // Quick add: N from anywhere in
  // Finances, who and how much, what it guessed on one line (the payee's last category and account, today), Enter saves.
  // The same place again: a new one from an old, today, the old one left as it was, and nothing of its day's copied.
  // On an iPad with Safari's bars showing, the window ended below the screen with nothing left to scroll: Save, Cancel and
  // Delete cut in two (the owner, Dec 24). They stand whole in it from the start, and nothing is under them at the end.
  { name: "Finances: a transaction's window ends above the screen's edge, under Safari's bars too", screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: { rev: 'r1', transactions: [
    { id: 't1', date: '2026-10-12', account: 'chk', amount: -84.12, payee: 'Kroger', category: 'Groceries' }] } }, run: async (page) => {
    await safariBars(page);
    await page.setViewportSize({ width: 1000, height: 581 });
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot .rowopen:has-text("Kroger")', { timeout: 5000 });
    await page.waitForSelector('.txform button:text-is("Delete")', { timeout: 5000 });
    for (const [w, h] of [[1000, 581], [1210, 690], [820, 1050], [390, 750]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForFunction(() => document.querySelector('#finSheet').getAnimations().length === 0);
      const at = await page.evaluate(() => {
        const sheet = document.querySelector('#finSheet'), foot = () => [...sheet.querySelectorAll('.finactions button')].filter((b) => b.checkVisibility()).map((b) => Math.round(b.getBoundingClientRect().bottom));
        const first = foot(); sheet.scrollTop = 1e6;
        const change = [...sheet.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Change logo').getBoundingClientRect().bottom;
        const end = foot(), bar = sheet.querySelector('.finactions').getBoundingClientRect().top; sheet.scrollTop = 0;
        return { sheet: Math.round(sheet.getBoundingClientRect().bottom), first, end, clear: change <= bar + 1 };
      });
      if (at.sheet > h || at.first.length < 3 || [...at.first, ...at.end].some((b) => b > h) || !at.clear) throw new Error(`${w}×${h}: ${JSON.stringify(at)}`);
      if (w === 1000 && process.env.SMOKE_SHOTS) await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `tx-ipad-${page.context()._options?.colorScheme || 'x'}.png`) });
    }
  } },
  { name: 'Finances: Add again makes a new one like it, today', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 't1', date: '2026-10-12', account: 'chk', amount: -84.12, payee: 'Kroger', category: 'Groceries', note: 'party food', tags: ['party'] }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot .rowopen:has-text("Kroger")', { timeout: 5000 });
    await page.click('.txform button:text-is("Add again")', { timeout: 5000 });
    await page.waitForSelector('#finSheet h2:text-is("Add a transaction")', { timeout: 3000 });
    if (await page.locator('.txform button:text-is("Add again"), .txform button:text-is("Delete")').count()) throw new Error('the new one still offers what only a kept one has');
    const amount = '.txform label:has-text("Amount") input';
    if ((await page.inputValue('.txform input[aria-label="Paid to"]')) !== 'Kroger' || (await page.inputValue(amount)) !== '84.12') throw new Error('the place or the amount did not come along');
    await page.fill(amount, '31.50');
    await page.click('.txform button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const list = await page.evaluate(() => window.__MOCK.ledger.transactions);
    const was = list.find((t) => t.id === 't1'), now = list.find((t) => t.id !== 't1');
    if (list.length !== 2 || was.amount !== -84.12 || was.date !== '2026-10-12' || was.note !== 'party food') throw new Error('the old one changed: ' + JSON.stringify(list));
    const today = await page.evaluate(() => { const n = new Date(); return `${n.getFullYear()}-${String(n.getMonth() + 1).padStart(2, '0')}-${String(n.getDate()).padStart(2, '0')}`; });
    if (now.amount !== -31.5 || now.date !== today || now.category !== 'Groceries' || now.account !== 'chk' || now.note || now.tags) throw new Error('the new one: ' + JSON.stringify(now));
    // Something typed and not saved: no way to lose it by a copy.
    await page.click('#finRoot .rowopen:has-text("Kroger")', { timeout: 5000 });
    await page.fill(amount, '99');
    if (await page.locator('.txform button:text-is("Add again")').count()) throw new Error('Add again shows over changes not saved');
  } },
  // The list slow to come, or not readable: one added then goes in with the rest, or isn't saved and says so. Never over them.
  { name: 'Finances: one added before the list is read joins it', screen: 'finances', mock: { ledgerMs: 4000, ledger: { rev: 'r1', transactions: [
    { id: 't1', date: '2026-10-12', account: 'chk', amount: -84.12, payee: 'Kroger', category: 'Groceries' }, { id: 't2', date: '2026-10-13', account: 'chk', amount: -20, payee: 'Costco', category: 'Groceries' }] } }, run: async (page) => {
    await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 });
    await page.keyboard.press('n');
    await page.fill('.txform label:has-text("Paid to") input', 'Target', { timeout: 3000 });
    await page.fill('.txform label:has-text("Amount") input', '12');
    await page.click('.txform button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 15000 });
    const list = await page.evaluate(() => window.__MOCK.ledger.transactions.map((t) => t.payee).sort().join());
    if (list !== 'Costco,Kroger,Target') throw new Error('kept: ' + list);
  } },
  { name: 'Finances: transactions that can’t be read say so, are tried again, and nothing is saved over them', screen: 'finances', mock: { ledgerError: 'the ledger has a comma out of place', ledger: { rev: 'r1', transactions: [
    { id: 't1', date: '2026-10-12', account: 'chk', amount: -84.12, payee: 'Kroger', category: 'Groceries' }] } }, run: async (page) => {
    const said = '#finRoot [role=alert]:has-text("Transactions can\'t be read")';
    for (const tab of ['Transactions', 'Reports']) {
      await finTab(page, tab, { timeout: 5000 });
      await page.waitForSelector(said, { timeout: 5000 });
      if (await page.locator('#finRoot :text-is("Reading…")').filter({ visible: true }).count()) throw new Error(`${tab} still says it is reading`);
      await assertCleanLayout(page);
    }
    await page.keyboard.press('n');
    await page.fill('.txform label:has-text("Paid to") input', 'Target', { timeout: 3000 });
    await page.fill('.txform label:has-text("Amount") input', '12');
    await page.click('.txform button:text-is("Save")');
    await page.waitForSelector(':text("so this wasn’t saved")', { timeout: 5000 });
    if (!(await page.isVisible('.txform')) || (await page.evaluate(() => window.__MOCK.ledger.transactions.length)) !== 1) throw new Error('the form closed, or something was saved');
    await page.evaluate(() => { window.__MOCK.ledgerError = ''; });
    await page.click('.txform button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.ledger.transactions.map((t) => t.payee).sort().join())) !== 'Kroger,Target') throw new Error('not both kept');
    if (await page.locator(said).count()) throw new Error('it still says it can’t be read');
  } },
  { name: 'Finances: quick add, two fields and Enter', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 });
    const costco = await page.evaluate(() => [...window.__MOCK.ledger.transactions].reverse().find((t) => t.payee === 'Costco'));
    await page.keyboard.press('n');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    // The sheet gives the cursor out one frame after it shows (parts/Sheet.tsx): waited for, not read at once.
    await page.waitForFunction(() => document.activeElement?.closest('label')?.textContent?.startsWith('Paid to'), null, { timeout: 3000 })
      .catch(() => { throw new Error('Paid to has not the cursor'); });
    // The rest waits behind More details: none of it shows yet.
    for (const sel of ['label:has-text("Note") input', 'label:has-text("Tags") input', 'button:text-is("Split it")', 'button:text-is("Change logo")', 'label.field:has-text("Day") input', 'label.field:has-text("Category") input']) {
      if (await page.locator(`#finSheet ${sel}`).count()) throw new Error(`${sel} shows before More details`);
    }
    await page.keyboard.type('Costco');
    const line = page.locator('#finSheet .fx-quickline'), filed = page.locator('#finSheet .fx-quickline .fx-cattagbtn');
    const acct = await page.evaluate((id) => window.__MOCK.finances.plan.accounts.find((a) => a.id === id).name, costco.account);
    if (!(await filed.textContent()).startsWith(costco.category)) throw new Error('filed as ' + (await filed.textContent()));
    if ((await line.locator('.fx-quickname').textContent()) !== acct || !(await line.locator('.fx-quickpick:has(input)').textContent()).startsWith('Today')) throw new Error('the line says ' + (await line.textContent()));
    await page.keyboard.press('Tab');
    await page.keyboard.type('12.50');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.at(-1));
    const today = await page.evaluate(() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
    const want = { payee: 'Costco', amount: -12.5, category: costco.category, account: costco.account, date: today };
    for (const [k, v] of Object.entries(want)) if (t[k] !== v) throw new Error(`${k}: ${t[k]}, not ${v}`);
  } },
  // The card, the day and a transfer's other account are picked on the line itself; the places typed most are one tap.
  ...[false, true].map((phone) => ({ name: `Finances: a new transaction's account and day in place, and the places you go${phone ? ', on the phone' : ''}`, screen: 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined,
    mock: { ledger: { rev: 'r1', transactions: ['Chipotle', 'Shell', 'Chipotle', 'Shell', 'Chipotle', 'Corner Shop'].map((payee, i) => ({ id: 'p' + i, date: `2026-10-${10 + i}`, account: finances.checking, amount: -9 - i, payee })) } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const open = async () => { if (phone) await page.click('#finRoot .fx-addsplit > .btn'); else await finAdd(page, 'Add a transaction'); await page.waitForSelector('#finSheet .fx-quickline', { timeout: 5000 }); };
    const saved = async (which) => { await page.click('#finSheet button[type=submit]'); await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 }); return (await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions)).filter(which); };
    await open();
    const places = await page.$$eval('#finSheet .fx-quickplace', (l) => l.map((b) => b.textContent.trim().replace(/^[A-Z](?=[A-Z])/, '')));
    if (places.join() !== 'Chipotle,Shell') throw new Error('places: ' + places);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/places-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    if (phone) await page.evaluate(() => Promise.all(document.getElementById('finSheet').getAnimations().map((x) => x.finished)));
    if (phone) for (const b of await page.$$('#finSheet .fx-quickplace, #finSheet .fx-quickpick')) { const r = await b.boundingBox(); if (r.height < 44) throw new Error(`${await b.textContent()} is ${r.height} tall`); }
    if (await page.locator('#finSheet .fx-cattagbtn').count()) throw new Error('asks for a category before a name');
    if (phone) { const [a, b] = [await page.locator('#finSheet .fx-quickplaces').boundingBox(), await page.locator('#finSheet .moneyfield').boundingBox()]; if (a.y > b.y) throw new Error('the places are under the amount'); }
    await page.click('#finSheet .fx-quickplace:has-text("Chipotle")');
    if (await page.locator('#finSheet .fx-quickplace').count()) throw new Error('places offered once one is picked');
    if (!(await page.evaluate(() => !!document.activeElement?.closest('.moneyfield')))) throw new Error('the cursor is not on the amount');
    await page.keyboard.type('14.20');
    const card = await page.evaluate(() => window.__MOCK.finances.plan.accounts.find((a) => a.kind === 'card').id);
    await page.selectOption('#finSheet .fx-quickpick select', card);
    await page.fill('#finSheet .fx-quickpick input[type=date]', '2026-10-28');
    if (!(await page.textContent('#finSheet .fx-quickpick:has(input)')).includes('Oct 28')) throw new Error('the day still says ' + (await page.textContent('#finSheet .fx-quickpick:has(input)')));
    const [t, twice] = await saved((x) => x.amount === -14.2);
    if (twice || t.payee !== 'Chipotle' || t.amount !== -14.2 || t.account !== card || t.date !== '2026-10-28' || t.category !== 'Eating out') throw new Error('kept ' + JSON.stringify(t));
    // A transfer says where to, without More details.
    await open();
    await page.click('#finSheet .kindswap button:text-is("Transfer")');
    if (await page.locator('#finSheet .fx-quickplace').count()) throw new Error('places offered for a transfer');
    const to = await page.evaluate(() => window.__MOCK.finances.plan.accounts.find((a) => a.kind === 'savings').id);
    await page.selectOption('#finSheet .fx-quickpick select[aria-label="Into"]', to);
    await page.fill('#finSheet label:has-text("Amount") input', '50');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/transfer-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    const [moved] = await saved((x) => x.amount === -50);
    if (moved?.to !== to || moved.account !== finances.checking || moved.amount !== -50) throw new Error('moved ' + JSON.stringify(moved));
  } })),
  // Apple Pay: an iPhone Shortcut's address and key, made, renewed and turned off (each asked again); why it can't be.
  ...[false, true].map((phone) => ({ name: `Finances: Apple Pay set up for an iPhone${phone ? ', on the phone' : ''}`, screen: phone ? 'status' : 'finances', mock: { tapProblem: 'this needs Tailscale or the homelab\'s own domain' }, phone: phone ? ['companion', 'finances', 'can-change'] : undefined, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]'); }
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Manage")');
    await page.click('[role="menuitem"]:text-is("Apple Pay")');
    await page.click('#finSheet button:text-is("Set it up")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formerr:has-text("needs Tailscale")', { timeout: 5000 });
    if (await page.locator('#finSheet .fx-taprow').count()) throw new Error('steps with nowhere to send');
    await page.evaluate(() => { window.__MOCK.tapProblem = ''; });
    await page.click('#finSheet button:text-is("Set it up")');
    await page.waitForSelector('#finSheet .fx-tapsteps', { timeout: 5000 });
    const row = (label) => page.inputValue(`#finSheet input[aria-label="${label}"]`);
    const press = (words) => page.click(`#finSheet .finactions button:text-is("${words}")`);
    const dark = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
    const look = async (n) => {
      await page.waitForSelector(`#finSheet .formhead:has-text("${n} of 5")`, { timeout: 5000 });
      await assertCleanLayout(page, { root: '#finSheet' });
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/applepay-${phone ? 'phone' : 'mac'}-${n}-${dark}.png` });
    };
    await look(1); await press('Next'); await look(2);
    if (await row('Address') !== 'https://homelab.tail1.ts.net:8099/finances/add') throw new Error('address ' + await row('Address'));
    await press('Next'); await look(3);
    const key = await row('Text');
    if (await row('Key') !== 'Authorization' || !/^\d{48}$/.test(key)) throw new Error('key ' + key);
    await page.evaluate(() => { window.__copied = ''; window.runtime = { ...window.runtime, ClipboardSetText: async (t) => { window.__copied = t; return true; } }; });
    await page.click('#finSheet button[aria-label="Copy Text"]');
    await page.waitForSelector('#finSheet button[aria-label="Copied"]', { timeout: 5000 });
    if (await page.evaluate(() => window.__copied) !== key) throw new Error('copied something else');
    // Closed on the way (the phone went to Shortcuts), it opens at the step it was left at.
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Manage")');
    await page.click('[role="menuitem"]:text-is("Apple Pay")');
    await look(3); await press('Next'); await look(4); await press('Next'); await look(5);
    await page.waitForSelector('#finSheet .fx-tapgot:has-text("Waiting for your iPhone")', { timeout: 5000 });
    // Closed, it asks no more.
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const asks = () => page.evaluate(() => window.__MOCK.tapped.length), before = await asks();
    await page.waitForTimeout(3500);
    if (await asks() !== before) throw new Error('still asking with the sheet closed');
    await page.click('.fx-transactions button:text-is("Manage")');
    await page.click('[role="menuitem"]:text-is("Apple Pay")');
    await look(5);
    // It says by itself when the iPhone got through, and why what it sent wasn't added.
    await page.evaluate(() => { window.__MOCK.tapLink.heard = { at: new Date().toISOString(), problem: 'no amount was sent' }; });
    await page.waitForSelector('#finSheet .fx-tapgot.warn:has-text("no amount was sent")', { timeout: 8000 });
    await page.evaluate(() => { window.__MOCK.tapLink.heard = { at: new Date().toISOString() }; });
    await page.waitForSelector('#finSheet .fx-tapgot.ok:has-text("got through. Now pay")', { timeout: 8000 });
    await assertCleanLayout(page, { root: '#finSheet' });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/applepay-${phone ? 'phone' : 'mac'}-works-${dark}.png` });
    await press('Done');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    // Set up, it says how it stands; a new key and turning it off each ask first.
    await page.evaluate(() => { window.__MOCK.tapLink.heard.added = new Date(Date.now() - 2 * 36e5).toISOString(); });
    await page.click('.fx-transactions button:text-is("Manage")');
    await page.click('[role="menuitem"]:text-is("Apple Pay")');
    await page.waitForSelector('#finSheet p:text-is("Last purchase added 2 hours ago.")', { timeout: 5000 });
    await assertCleanLayout(page, { root: '#finSheet' });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/applepay-${phone ? 'phone' : 'mac'}-on-${dark}.png` });
    await press('New key'); await press('Cancel'); await press('New key');
    if (await page.evaluate(() => window.__MOCK.tapped.filter(Boolean).join()) !== 'on,on') throw new Error('a new key at one click');
    await press('Make a new key'); await look(1); await press('Next'); await press('Next');
    if (await row('Text') === key) throw new Error('the old key');
    await press('Back'); await press('Back'); await press('Turn off'); await press('Turn off');
    await page.waitForSelector('#finSheet button:text-is("Set it up")', { timeout: 5000 });
    if (await page.locator('#finSheet .fx-taprow').count()) throw new Error('the key still shown, turned off');
    const asked = await page.evaluate(() => window.__MOCK.tapped.filter(Boolean).join());
    if (asked !== 'on,on,on,off') throw new Error('asked ' + asked);
  } })),
  // What Apple Pay sent: filed and done when its card is known; one whose card was a guess stays to look over.
  { name: 'Finances: what Apple Pay paid files itself, and a guessed card waits to be looked over', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'p1', date: '2026-10-29', account: finances.plan.accounts.find((a) => a.kind === 'card').id, amount: -9.4, payee: 'Chipotle', tap: 'Freedom', review: true }, { id: 'p2', date: '2026-10-29', account: finances.plan.accounts.find((a) => a.kind === 'card').id, amount: -31, payee: 'Kroger', tap: 'Some Card', unsure: true, review: true }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length || window.__MOCK.ledger.transactions[0].category, null, { timeout: 5000 });
    const [a, b] = await page.evaluate(() => (window.__MOCK.ledgerSaved?.at(-1) || window.__MOCK.ledger).transactions);
    if (a.category !== 'Eating out' || a.review || a.tap !== 'Freedom') throw new Error('kept ' + JSON.stringify(a));
    if (!b.category || !b.review || !b.unsure) throw new Error('guessed one ' + JSON.stringify(b));
  } },
  // Filed by itself as it is typed, on the phone too: a chain, a local place by its words; one that says nothing is one tap, then known.
  ...[false, true].map((phone) => ({ name: `Finances: a new transaction files itself${phone ? ', on the phone' : ''}`, screen: 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const tag = page.locator('#finSheet .fx-quickline .fx-cattagbtn'), chips = page.locator('#finSheet .fx-quickcats button');
    const open = async (who) => {
      if (phone) await page.click('#finRoot .fx-addsplit > .btn');
      else await finAdd(page, 'Add a transaction');
      await page.waitForSelector('#finSheet .fx-quickline', { timeout: 5000 });
      if (who) await page.fill('#finSheet label:has-text("Paid to") input', who);
    };
    const kept = async (how) => {
      await page.fill('#finSheet label:has-text("Amount") input', '12.50');
      await page.waitForTimeout(100);
      if (phone && how) await page.screenshot({ path: `${process.env.SMOKE_SHOTS || '/tmp'}/filed-${how}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
      await page.click('#finSheet button[type=submit]');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
      return page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.at(-1).category);
    };
    await open('');
    if (await chips.count()) throw new Error('categories offered before a name');
    for (const [who, want] of [['Chipotle', 'Eating out'], ['Shell', 'Gas'], ["Luigi's Pizzeria", 'Eating out']]) {
      await page.fill('#finSheet label:has-text("Paid to") input', who);
      if (!(await tag.textContent()).startsWith(want)) throw new Error(`${who} is filed as ${await tag.textContent()}`);
    }
    if (await chips.count()) throw new Error('categories offered for a place it knows');
    // Under 16px, an iPhone zooms the page in when a field is tapped.
    if (phone) {
      // Come to rest first: it slides in at 98% of its size, and a 44px field measures 43 on the way.
      await page.evaluate(() => Promise.all(document.getElementById('finSheet').getAnimations().map((x) => x.finished)));
      const small = await page.$$eval('#finSheet .finform label.field input', (xs) => xs.filter((x) => parseFloat(getComputedStyle(x).fontSize) < 16 || (x.closest('.moneyfield') || x).getBoundingClientRect().height < 44).length);
      if (small) throw new Error(`${small} fields too small to tap`);
    }
    if ((await kept('known')) !== 'Eating out') throw new Error('kept in another');
    // Nothing says what Sam is: the usual ones wait, one tap, and Sam is known from then on.
    await open('Sam');
    await page.locator('#finSheet label:has-text("Paid to") input').blur();
    await chips.first().waitFor({ timeout: 3000 });
    if ((await chips.count()) > 4) throw new Error('too many offered');
    if (phone) await page.screenshot({ path: `${process.env.SMOKE_SHOTS || '/tmp'}/filed-unknown-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    const picked = (await chips.first().textContent()).trim();
    await chips.first().click();
    if (await chips.count()) throw new Error('still asked once picked');
    if ((await kept()) !== picked) throw new Error('not kept as picked');
    await open('sam');
    if (!(await tag.textContent()).startsWith(picked)) throw new Error('Sam is asked about again');
    // Changed on its tag, the pick stays whatever is typed after.
    await tag.click();
    await page.fill('.fx-catmenu input', 'Travel');
    await page.click('.fx-catmenu .fx-catopt:text-is("Travel")');
    if (await page.locator('#finSheet').isHidden()) throw new Error('picking a category closed the form');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Chipotle');
    if ((await kept()) !== 'Travel') throw new Error('the one picked was argued with');
  } })),
  // The category's list is whole wherever its tag is: a form cuts off what hangs over its edge (the owner's iPad, Dec 23).
  ...[['an iPad', 1180, 820], ['a small window', 1024, 720], ['a phone', 390, 844]].map(([w, width, height]) => ({ name: `Finances: a new transaction's category list is whole, on ${w}`, screen: 'finances', ...(width < 400 ? { phone: ['companion', 'finances'] } : {}), run: async (page) => {
    await page.setViewportSize({ width, height });
    await finTab(page, 'Transactions');
    await page.click('#finances button:text-is("Add a transaction"):visible, #finances button[aria-label="Add a transaction"]:visible', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Paid to") input', 'Holy Smokes');
    await page.click('#finSheet .fx-cattagbtn', { timeout: 5000 });
    await page.waitForSelector('.fx-catmenu .fx-catsearch:focus', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const m = document.querySelector('.fx-catmenu'), r = m.getBoundingClientRect(), t = document.querySelector('#finSheet .fx-cattagbtn').getBoundingClientRect();
      const seen = (x, y) => m.contains(document.elementFromPoint(x, y));
      const out = [[r.left + 6, r.top + 6], [r.right - 6, r.top + 6], [r.left + 6, r.bottom - 6], [r.right - 6, r.bottom - 6]].filter(([x, y]) => !seen(x, y)).map((p) => `cut off at ${p.map(Math.round)}`);
      if (m.querySelector('.fx-catopts').scrollTop) out.push('with none picked, it does not start at its top');
      if (Math.abs(r.left - t.left) > 2) out.push(`it starts at ${Math.round(r.left)}, its tag at ${Math.round(t.left)}`);
      return out;
    });
    if (bad.length) throw new Error(bad.join('; '));
    // The focus on the list itself, as touch leaves it: a key typed goes to its search.
    await page.evaluate(() => document.querySelector('.fx-catmenu').focus());
    await page.keyboard.type('gas');
    if (await page.inputValue('.fx-catsearch') !== 'gas' || await page.locator('.fx-catopt').first().textContent() !== 'Gas') throw new Error('typing did not search the list');
    await page.keyboard.press('Escape');
    if (await page.locator('.fx-catmenu').count() || await page.locator('#finSheet').isHidden()) throw new Error('Esc closes the list, and only the list');
    // A split's: the same, styled as the fields beside it, and by touch no keyboard opens over the list.
    await page.click('#finSheet button:text-is("More details")');
    await page.click('#finSheet button:has-text("Split")');
    const last = page.locator('#finSheet .dedrow [role=combobox]').last();
    await last.pressSequentially('g');
    const part = await last.evaluate((f) => {
      const l = f.parentElement.querySelector('.fx-suggestions'), r = l.getBoundingClientRect(), out = [];
      for (const [x, y] of [[r.left + 6, r.top + 8], [r.right - 6, r.bottom - 8]]) if (!l.contains(document.elementFromPoint(x, y))) out.push(`a part's list is cut off at ${Math.round(x)},${Math.round(y)}`);
      const b = f.getBoundingClientRect();
      if (r.top < b.bottom && r.bottom > b.top) out.push('it covers what is typed');
      const note = f.closest('.dedrow').querySelector('input[aria-label$="note"]');
      for (const k of ['borderTopWidth', 'borderRadius', 'backgroundColor']) if (getComputedStyle(f)[k] !== getComputedStyle(note)[k]) out.push(`a part's category has another ${k} than its note`);
      return out;
    });
    if (part.length) throw new Error(part.join('; '));
    await page.click('#finSheet .fx-suggestions li:text-is("Gas")');
    if (await last.inputValue() !== 'Gas' || await page.locator('.fx-suggestions').count()) throw new Error('the one picked is not in, or the list stayed');
  } })),
  // The ones in already: Sort takes those that say what they are, and Undo puts them back; a bank's, just in, sort themselves.
  { name: 'Finances: Sort files the uncategorized ones, with Undo, and a bank’s file themselves', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'a', date: '2026-10-28', account: 'chk', amount: -11, payee: 'Chipotle' }, { id: 'b', date: '2026-10-28', account: 'chk', amount: -40, payee: 'Shell' }, { id: 'c', date: '2026-10-27', account: 'chk', amount: -5, payee: 'Sam' },
    { id: 'd', date: '2026-10-29', account: 'chk', amount: -30, payee: 'Oak Street Dental', bank: 'x1', review: true }, { id: 'e', date: '2026-10-29', account: 'chk', amount: -3, payee: 'Zelle', bank: 'x2', review: true }] } }, run: async (page) => {
    const cats = () => page.evaluate(() => window.__MOCK.ledger.transactions.map((t) => `${t.id}:${t.category || ''}`).sort().join(' '));
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 1, null, { timeout: 5000 }).catch(() => { throw new Error('the bank’s were not filed'); });
    if ((await cats()) !== 'a: b: c: d:Health e:') throw new Error('by itself: ' + await cats());
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txsortall:text-is("Sort 2")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2, null, { timeout: 5000 });
    if ((await cats()) !== 'a:Eating out b:Gas c: d:Health e:') throw new Error('sorted: ' + await cats());
    await page.waitForSelector('.fx-txsortall', { state: 'detached', timeout: 3000 });
    await page.click('button:text-is("Undo")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 3, null, { timeout: 5000 });
    if ((await cats()) !== 'a: b: c: d:Health e:') throw new Error('undone: ' + await cats());
    await page.waitForSelector('.fx-txsortall:text-is("Sort 2")', { timeout: 3000 });
  } },
  { name: 'Finances: More details opens the rest, and a transaction opened to edit shows it all', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await page.click('#finSheet button:text-is("More details")');
    for (const sel of ['label:has-text("Note") input', 'label:has-text("Tags") input', 'button:text-is("Split it")', 'label:has-text("Day") input']) {
      await page.locator(`#finSheet ${sel}`).first().waitFor({ timeout: 3000 });
    }
    if (await page.locator('#finSheet button:text-is("More details")').count()) throw new Error('More details stays once open');
    await page.click('#finSheet button:text-is("Cancel")');
    await page.click('#finSheet button:text-is("Cancel")').catch(() => {});
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.click('.fx-txday li:has(.grow > strong:text-is("Costco")) button, .fx-txday li:has(.grow > strong:text-is("Costco"))');
    await page.waitForSelector('#finSheet:not([hidden]) label:has-text("Note") input', { timeout: 5000 });
    if (await page.locator('#finSheet button:text-is("More details")').count()) throw new Error('editing hides fields behind More details');
  } },
  // Transactions on a euro account: each in euros on its row, the month's totals and Reports in dollars at the rate,
  // the export with each amount as typed and its currency.
  { name: 'Finances: transactions in another currency add up at the rate', screen: 'finances', mock: {
    finances: { ...finances, plan: { ...finances.plan, rates: { EUR: 1.1 }, accounts: finances.plan.accounts.map((a) => (a.id === 'sav' ? { ...a, currency: 'EUR' } : a)) } },
    ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'e1', date: '2026-10-29', account: 'sav', amount: -100, payee: 'Boulangerie', category: 'Eating out' }] },
  }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Boulangerie") .when:has-text("−€100.00")', { timeout: 5000 });
    await finCardPage(page, '.fx-txsum');
    for (const [stat, want] of [['Money out', '$603'], ['7 transactions', '+$1,797']]) {
      const text = (await page.textContent(`.fx-txsum .card-figure:has(.card-figurelabel:has-text("${stat}")) .card-figurevalue`, { timeout: 5000 })).replace(/\s+/g, '');
      if (!text.includes(want)) throw new Error(`${stat}: ${text}`);
    }
    await finTab(page, 'Reports');
    const out = (await page.textContent('.fx-reportsum .fx-stat:has(.fx-caption:has-text("Money out"))')).replace(/\s+/g, '');
    if (!out.includes('$603')) throw new Error(`Reports' money out: ${out}`);
    await page.waitForSelector('.fx-bycat li:has-text("Food"):has-text("Eating out $110.00")', { timeout: 5000 });
    await page.click('.fx-reportsum button:text-is("Export CSV")');
    await page.waitForSelector('.fx-exported:not(:empty)', { timeout: 5000 });
    const lines = (await page.evaluate(() => window.__MOCK.exported.at(-1).text)).split('\r\n');
    if (!lines[0].endsWith(',Transfer to,Currency') || !lines.includes('2026-10-29,BofA Savings,Boulangerie,Eating out,-100.00,,,,EUR') || !lines.includes("2026-10-24,Chase Checking,Trader Joe's,Groceries,-63.75,,,,USD")) throw new Error(`exported ${JSON.stringify(lines)}`);
  } },
  // ⌘F on Transactions goes to its search, its words picked to type over; elsewhere on Finances it does nothing.
  { name: 'Keyboard: ⌘F searches Finances’ transactions', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finances.active', { timeout: 5000 });
    await page.keyboard.press('Meta+f');
    if (await page.evaluate(() => document.activeElement?.matches('input'))) throw new Error('⌘F on the Dashboard went to a box');
    await finTab(page, 'Transactions');
    await page.fill('.fx-txsearch', 'Shell');
    await page.click('.fx-transactions h2');
    await page.keyboard.press('Meta+f');
    await page.waitForSelector('.fx-txsearch:focus', { timeout: 5000 });
    if (await page.evaluate(() => { const b = document.querySelector('.fx-txsearch'); return b.selectionEnd - b.selectionStart; }) !== 5) throw new Error('the words typed before are not picked');
  } },
  // A long ledger (a year of bank files): the newest 200 drawn, Show more for the next 200, the count and totals of every one
  // still; another filter starts again from the newest 200.
  { name: 'Finances: a long ledger draws 200 transactions at a time', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: Array.from({ length: 450 }, (_, i) => ({ id: 'n' + i, date: `2026-${String(10 - Math.floor(i / 60)).padStart(2, '0')}-${String(1 + (i % 28)).padStart(2, '0')}`, account: 'chk', amount: -10, payee: i % 2 ? 'Costco' : 'Shell', category: i % 2 ? 'Groceries' : 'Gas' })) } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const rows = () => page.$$eval('.fx-txday li', (l) => l.length);
    await page.waitForSelector('.fx-txmore:has-text("200 of 450 shown, newest first")', { timeout: 5000 });
    if ((await rows()) !== 200) throw new Error(`${await rows()} drawn`);
    await page.click('.fx-txmore button:text-is("Show 200 more")');
    await page.waitForSelector('.fx-txmore:has-text("400 of 450 shown")', { timeout: 5000 });
    await page.click('.fx-txmore button:text-is("Show 50 more")');
    await page.waitForSelector('.fx-txmore', { state: 'detached', timeout: 5000 });
    if ((await rows()) !== 450) throw new Error(`${await rows()} drawn after all`);
    await page.fill('.fx-txsearch', 'Costco');
    await page.waitForSelector('.fx-transactions h2:text-is("225 transactions of 450")', { timeout: 5000 });
    await page.waitForSelector('.fx-txmore:has-text("200 of 225 shown")', { timeout: 5000 });
    await page.waitForSelector('.fx-txtotal:has-text("−$2,250.00")', { timeout: 5000 });
  } },
  // A category with no colour (income) has no dot, and no room kept for one: its word starts where the others' dots do,
  // in Transactions' table and in the Dashboard's and an account's one-line rows (off-centre names).
  { name: 'Finances: income has no dot and no gap where one would be, in the table and the one-line rows', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const pay = '.fx-transactions li:has-text("Jordan\'s paycheck") .fx-cattag';
    await page.waitForSelector(pay, { timeout: 5000 });
    if (await page.locator(`${pay} .fx-cattagdot`).count()) throw new Error('income has a dot');
    if (!(await page.locator('.fx-transactions li:has-text("Costco") .fx-cattag .fx-cattagdot').count())) throw new Error('Groceries lost its dot');
    await finTab(page, 'Dashboard');
    const row = '.fx-latest li:has-text("Jordan\'s paycheck") .fx-txcat';
    await page.waitForSelector(row, { timeout: 5000 });
    if (await page.locator(`${row} .fx-dot`).count()) throw new Error('income has a dot on the Dashboard');
    if (!(await page.locator('.fx-latest li:has-text("Costco") .fx-txcat .fx-dot').count())) throw new Error('Groceries lost its dot on the Dashboard');
  } },
  // The picture's line over the table, and its dates as pay periods: how many are shown with what came
  // in and went out; This paycheck and Last paycheck in the date picker, each with its days, filtering to them.
  { name: "Finances: Transactions says how many with in and out, and picks this paycheck's days", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const line = '.fx-transactions .fx-txsummary';
    await page.waitForSelector(`${line}:has-text("transactions"):has-text("In"):has-text("Out")`, { timeout: 5000 });
    // Right under the filters they add up, no loose gap (Dec 26).
    const gap = await page.evaluate((l) => document.querySelector(l).getBoundingClientRect().top - document.querySelector('.fx-transactions .fx-txfilters').getBoundingClientRect().bottom, line);
    if (gap < 8 || gap > 20) throw new Error(`In and Out are ${gap}px under the filters`);
    const all = Number((await page.textContent(`${line} strong`)).replace(/,/g, ''));
    const pay = await page.$$eval('.fx-txfilters select[aria-label="Month"] option', (o) => o.map((x) => [x.value, x.textContent]).find(([v]) => v === 'pay:0'));
    if (!pay || !/^This paycheck · \w{3} \d+ – \w{3} \d+$/.test(pay[1])) throw new Error(`no This paycheck: ${JSON.stringify(pay)}`);
    await page.selectOption('.fx-txfilters select[aria-label="Month"]', 'pay:0');
    await page.waitForFunction((n) => { const s = document.querySelector('.fx-transactions .fx-txsummary strong'); return s && Number(s.textContent.replace(/,/g, '')) < n; }, all, { timeout: 5000 });
    await page.waitForSelector(`${line} .fx-txtotal:has-text("Together")`);
  } },
  // Transactions' table as the picture: the category a tag in its colour, the account with its mark,
  // Linked to the planned bill or paycheck a row paid, and each day's total, one row or more.
  { name: "Finances: Transactions' table has the category's tag, the account's mark, Linked to, and each day's total", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const row = (payee) => page.locator(`.fx-transactions .fx-txday li:has(.grow > strong:text-is("${payee}"))`);
    await row('Costco').waitFor({ timeout: 5000 });
    if ((await row('Costco').locator('.fx-cattag').textContent()) !== 'Groceries') throw new Error('Costco has no Groceries tag');
    if (!/\bfx-h\d\b/.test(await row('Costco').locator('.fx-cattag').getAttribute('class'))) throw new Error("the tag isn't in its category's colour");
    if (!(await row('Costco').locator('.fx-txacct .fmark').count())) throw new Error("the account has no mark");
    if (!(await page.isVisible('.fx-txhead .fx-txcol-link'))) throw new Error('no Linked to heading');
    if ((await row('Roth IRA').locator('.fx-txlinked').textContent()).trim() !== 'Roth IRA') throw new Error(`Roth IRA links to ${await row('Roth IRA').locator('.fx-txlinked').textContent()}`);
    const band = (await page.textContent('.fx-txday:has(li:has-text("Costco")) h3 .fx-txdaysum')).replace(/\s+/g, ' ');
    if (!band.startsWith('−$86.10')) throw new Error(`the day's total: ${band}`);
  } },
  // The odd jobs are one menu; those with no category are one click; and nothing linked, no column of dashes.
  { name: 'Finances: Transactions has Manage, Uncategorized, and Linked to only when something is', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'a', date: '2026-10-28', account: finances.checking, amount: -20, payee: 'Corner Shop' },
    { id: 'b', date: '2026-10-28', account: finances.checking, amount: -30, payee: 'Costco', category: 'Groceries' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li', { timeout: 5000 });
    for (const gone of ['Logos', 'Categories']) if (await page.$(`.fx-transactions .card-head button:text-is("${gone}")`)) throw new Error(gone + ' is still a button of its own');
    if (await page.isVisible('.fx-txcol-link') || await page.isVisible('.fx-txlinked')) throw new Error('Linked to shows with nothing linked');
    await page.click('.fx-transactions button:has-text("Manage")');
    const items = await page.$$eval('.fx-transactions [role=menuitem]', (l) => l.map((e) => e.textContent));
    if (!items.includes('Categories') || !items.includes('Logos')) throw new Error('Manage has ' + items.join(', '));
    await page.keyboard.press('Escape');
    await page.click('.fx-txbare:has-text("1")');
    await page.waitForFunction(() => document.querySelectorAll('.fx-txday li').length === 1, null, { timeout: 5000 });
    if (!(await page.textContent('.fx-txday li')).includes('Corner Shop')) throw new Error('Uncategorized shows ' + await page.textContent('.fx-txday li'));
    await page.click('.fx-txchip:has-text("Uncategorized")');
    await page.waitForFunction(() => document.querySelectorAll('.fx-txday li').length === 2, null, { timeout: 5000 });
  } },
  { name: 'Finances: the Dashboard lists the latest transactions', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-latest li', { timeout: 5000 });
    const rows = await page.$$eval('.fx-latest li .grow', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    // One line each: the payee over its category; the day under the amount.
    if (JSON.stringify(rows) !== JSON.stringify(['CostcoGroceries', 'ShellGas', 'Roth IRATransfer', "Jordan's paycheckIncome", "Trader Joe'sGroceries", 'Lumora ProSubscriptions', 'VerizonUtilities'])) throw new Error(`rows: ${JSON.stringify(rows)}`);
    const days = await page.$$eval('.fx-latest li .fx-whenstack .fx-sub', (l) => l.map((x) => x.textContent));
    if (days.join() !== 'Today,Oct 28,Oct 27,Oct 26,Oct 24,Oct 23,Oct 22') throw new Error(`days: ${days}`);
    await page.click('.fx-latest li:has-text("Shell") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Shell")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.click('.fx-latest button[aria-label="Open Transactions"]');
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
  } },
  { name: 'The phone, view only: the latest transactions open nothing', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Dashboard › Spending');
    await page.waitForSelector('.fx-latest li', { timeout: 5000 });
    if (await page.$('.fx-latest li button')) throw new Error('a row can be opened to change');
  } },
  { name: 'Finances: no ledger, no latest transactions', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [] } }, run: async (page) => {
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    if (await page.$('.fx-latest')) throw new Error('an empty card of latest transactions');
  } },
  // A charge found by what it came to: 86.10 finds Costco, and 2,400 with its comma Jordan's paycheck; Oct 28 finds that day's.
  { name: 'Finances: a transaction found by its amount', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.fill('.fx-txsearch', '86.10');
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco")', { timeout: 5000 });
    await page.fill('.fx-txsearch', '2,400');
    await page.waitForSelector('.fx-txday li:has-text("Jordan\'s paycheck")', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    // And by its day as shown.
    await page.fill('.fx-txsearch', 'oct 28');
    await page.waitForSelector('.fx-txday li:has-text("Shell")', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
  } },
  // Transactions opened from another view has Back to it: from Reports (a payee), and from the Dashboard (See all); picked
  // from its own tab, none.
  { name: 'Finances: Transactions opened from a report or a card goes back to it', screen: 'finances', run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-payees li:has-text("Shell") button');
    await page.click('#shellNav button.back .backlabel:text-is("Reports")', { timeout: 5000 });
    await page.waitForSelector('.fx-reportsum', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await page.click('.fx-latest button[aria-label="Open Transactions"]');
    await page.click('#shellNav button.back .backlabel:text-is("Dashboard")', { timeout: 5000 });
    await page.waitForSelector('.fx-latest', { timeout: 5000 });
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txfilters', { timeout: 5000 });
    // Opened from its own tab, no bar: nowhere it was opened from to go back to.
    await page.waitForTimeout(200);
    if (await page.$eval('#shellNav', (b) => b.childElementCount)) throw new Error('Back from its own page: ' + (await page.textContent('#shellNav')));
  } },
  // The owner's iPhone, Jan 1: "left over breadcrumbs UI" above Finances, and hidden amounts out of line with each other.
  { name: 'The phone: Transactions opened from a card has no second way back, and hidden amounts stay in line', screen: 'status', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="finances"]');
    await finTab(page, 'Dashboard › Spending');
    await page.locator('#finRoot .fx-spentmonth .cardhead button, #finRoot .fx-spentmonth button[aria-label]').first().click({ timeout: 5000 });
    await page.fill('.fx-txsearch', 'Shell', { timeout: 5000 });
    await page.waitForSelector('.fx-txsummary .fx-txtotal', { timeout: 5000 });
    await page.click('#finRoot .fx-eye');
    await page.waitForSelector('.fx-txsummary .fx-dots', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const out = [], top = (e) => e.getBoundingClientRect().top, right = (e) => e.getBoundingClientRect().right;
      if (document.querySelector('#shellNav').childElementCount) out.push('a way back over the page: ' + document.querySelector('#shellNav').textContent);
      const sums = [...document.querySelectorAll('.fx-txsummary > span:not(.sr) .fx-dots')].map(top);
      if (sums.length < 3 || Math.max(...sums) - Math.min(...sums) > 1) out.push('In, Out and Together stand at ' + sums.map(Math.round));
      for (const h of document.querySelectorAll('.fx-txday h3')) { const d = h.querySelector('.fx-txdaysum .fx-dots'); if (d && right(h) - right(d) > 14) out.push(`${h.firstChild.textContent}: its total ends ${Math.round(right(h) - right(d))}px short`); }
      return out;
    });
    if (bad.length) throw new Error(bad.join('; '));
  } },
  // Step 6: Transactions in columns on a wide screen (Payee, Category, Account, Amount, each
  // in line down the rows), sorted by any column from the header above them: Amount most out first, again for most in;
  // Payee A to Z; Date again gives the days back. Narrow (800px, a phone) it is the list as before, no header.
  { name: 'Finances: Transactions in columns, sorted by any of them; the list again when narrow', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txhead button:text-is("Amount")', { timeout: 5000 });
    const left = (sel) => page.$$eval(sel, (els) => [...new Set(els.slice(0, 12).map((e) => Math.round(e.getBoundingClientRect().left)))]);
    for (const col of ['.fx-txcat', '.fx-txacct']) {
      const xs = await left(`.fx-transactions li ${col}`);
      if (xs.length !== 1) throw new Error(`${col} is not in one column: ${xs}`);
    }
    const amounts = () => page.$$eval('.fx-transactions li .when', (els) => els.map((e) => parseFloat(e.textContent.replace(/[−–]/g, '-').replace(/[^0-9.-]/g, ''))));
    await page.click('.fx-txhead button:text-is("Amount")');
    let a = await amounts();
    if (a[0] !== Math.min(...a)) throw new Error(`Amount: the first is ${a[0]}, not the most out (${Math.min(...a)})`);
    if (await page.$('.fx-transactions .fx-txday')) throw new Error('sorted by amount, still by day');
    await page.click('.fx-txhead button:has-text("Amount")');
    a = await amounts();
    if (a[0] !== Math.max(...a)) throw new Error(`Amount again: the first is ${a[0]}, not the most in (${Math.max(...a)})`);
    await page.click('.fx-txhead button:text-is("Payee")');
    const names = await page.$$eval('.fx-transactions li .grow > strong', (els) => els.map((e) => e.textContent.trim().toLowerCase()));
    if (names.some((n, i) => i && names[i - 1].localeCompare(n) > 0)) throw new Error(`Payee: not A to Z: ${names.slice(0, 6)}`);
    await page.click('.fx-txhead button:text-is("Date")');
    await page.waitForSelector('.fx-transactions .fx-txday', { timeout: 5000 });
    await page.setViewportSize({ width: 800, height: 900 });
    await page.waitForTimeout(200);
    if (await page.isVisible('.fx-txhead')) throw new Error('at 800px, a header over the list');
    const xs = await left('.fx-transactions li .fx-txcat');
    const names2 = await left('.fx-transactions li .grow > strong');
    if (xs.length === 1 && xs[0] > names2[0] + 200) throw new Error('at 800px, still in columns');
  } },
  // An iPhone opens the whole of a browser's own list over the form the moment its field is tapped. The places typed
  // before show under the field instead, a few, and only once something is typed.
  // Years of transactions: each letter searched read every date and matched every shop's name again (two seconds a letter with
  // 8,000). Counted, not timed: a letter typed after the first says almost no dates of its own.
  { name: 'Finances: years of transactions, and a letter searched does its work once', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    ...Array.from({ length: 6000 }, (_, i) => ({ id: `y${i}`, date: new Date(Date.UTC(2026, 9, 20) - Math.floor(i / 5) * 864e5).toISOString().slice(0, 10), account: 'chk', amount: -(5 + (i * 37) % 180), payee: ['Kroger', 'Costco', 'Shell', 'Target'][i % 4], category: 'Groceries' }))] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 15000 });
    await page.waitForSelector('.fx-txsearch', { timeout: 15000 });
    await page.fill('.fx-txsearch', 'k');
    await page.waitForSelector('.fx-transactions h2:has-text("of 6,"), .fx-transactions :text("transactions of 6")', { timeout: 15000 });
    await page.evaluate(() => { window.__days = 0; const say = Date.prototype.toLocaleDateString; Date.prototype.toLocaleDateString = function (...a) { window.__days++; return say.apply(this, a); }; });
    await page.fill('.fx-txsearch', 'kro');
    await page.waitForFunction(() => { const l = [...document.querySelectorAll('.fx-transactions .fx-rows li')]; return l.length > 20 && l.every((r) => /kroger/i.test(r.textContent)); }, null, { timeout: 15000 });
    const days = await page.evaluate(() => window.__days);
    if (days > 1000) throw new Error(`a letter searched said ${days} dates`);
    if (await page.locator('.fx-transactions .fx-rows li').count() > 200) throw new Error('every row drawn at once');
    // What is searched for still finds a day, an amount and an account.
    for (const [q, hit] of [['oct 3', /Oct/], ['117.00', /117\.00/]]) {
      await page.fill('.fx-txsearch', q);
      await page.waitForFunction(() => document.querySelectorAll('.fx-transactions .fx-rows li').length > 0, null, { timeout: 15000 });
      if (!hit.test(await page.locator('.fx-transactions').textContent())) throw new Error(q + ' found nothing of it');
    }
  } },
  { name: 'The phone: a new transaction opens with nothing over it, and offers a few places as one is typed', screen: 'finances', phone: ['companion', 'finances', 'can-change'],
    mock: { ledger: { ...ledger, transactions: [...ledger.transactions, ...['Cosmo Pizza', 'Coffee Corner', 'Taco Company', 'Copper Pot', 'Ace Hardware', 'Costco', 'Costco'].map((payee, i) => ({ id: `p${i}`, date: '2026-10-20', account: 'chk', amount: -9, payee, category: 'Eating out' }))] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot .fx-addsplit > button >> nth=0');
    const who = '.txform input[aria-label="Paid to"]', alike = '.txform [aria-label="Typed before"] button';
    await page.waitForSelector(who, { timeout: 5000 });
    if (await page.$('.txform datalist, .txform input[list]')) throw new Error('the browser’s own list is still there');
    if (await page.$(`${alike}, .txform [role=listbox]`)) throw new Error('a list shows before anything is typed');
    await page.locator(who).pressSequentially('co');
    await page.waitForSelector(alike, { timeout: 5000 });
    const names = await page.$$eval(alike + ' > span:last-child', (l) => l.map((b) => b.textContent.trim()));
    if (names.length !== 4 || names[0] !== 'Costco' || names.includes('Ace Hardware')) throw new Error('offered ' + names.join(', '));
    // More details, pressed while they show, is still under the finger (once the sheet has come up: a slow machine typed first).
    await page.waitForFunction(() => !document.querySelector('#finSheet').getAnimations().some((a) => a.playState === 'running'), null, { timeout: 3000 });
    const more = await page.locator('.txform button:text-is("More details")').boundingBox();
    await page.mouse.move(more.x + more.width / 2, more.y + more.height / 2); await page.mouse.down(); await page.waitForTimeout(80); await page.mouse.up();
    await page.waitForSelector('.txform label:has-text("Category") input', { timeout: 3000 });
    // One picked fills in its name and category, and the amount is next.
    await page.fill(who, 'cosm');
    await page.click(`${alike}:has-text("Cosmo Pizza")`);
    if ((await page.inputValue(who)) !== 'Cosmo Pizza' || (await page.inputValue('.txform label:has-text("Category") input')) !== 'Eating out') throw new Error('the place picked did not fill the form');
    if (!(await page.evaluate(() => !!document.activeElement.closest('.moneyfield')))) throw new Error('the amount is not next');
    if (await page.$(alike)) throw new Error('the places stay once one is picked');
    // The category's own few, by the keys too; Escape lets go of them and not of the form.
    const cat = '.txform label:has-text("Category") input';
    await page.fill(cat, 'gr');
    await page.waitForSelector('.txform [role=option]:text-is("Groceries")', { timeout: 3000 });
    await page.press(cat, 'Escape');
    if (await page.$('.txform [role=option]') || !(await page.isVisible('.txform'))) throw new Error('Escape did not let go of the list alone');
    await page.fill(cat, 'gro');
    await page.press(cat, 'ArrowDown'); await page.press(cat, 'Enter');
    if ((await page.inputValue(cat)) !== 'Groceries') throw new Error('the keys did not pick it: ' + (await page.inputValue(cat)));
  } },
  // A phone's list starts sooner and goes further: no month over it, two buttons not five, and a purchase in two lines.
  { name: 'The phone: Transactions fits twice as many, with Select and Import a file in Manage', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco")', { timeout: 5000 });
    const bar = '.fx-transactions .fx-actions';
    for (const gone of ['.fx-txsum', `${bar} > button:text-is("Select")`, `${bar} > button:text-is("Import a file")`]) if (await page.$(gone)) throw new Error(`still over the list: ${gone}`);
    if (await page.isVisible('.fx-txsortpick')) throw new Error('the sort shows before Filters is asked for');
    // Costco: the account beside its category, not under it; a transfer says from where to where, whole.
    const [cat, acct] = await page.$eval('.fx-txday li:has-text("Costco")', (li) => ['.fx-txcat', '.fx-txacct'].map((q) => { const r = li.querySelector(q).getBoundingClientRect(); return r.top + r.height / 2; }));
    if (Math.abs(cat - acct) > 4) throw new Error(`the account is ${Math.round(acct - cat)}px off its category's line`);
    const moved = await page.$eval('.fx-txday li:has-text("\u2192")', (li) => { const e = li.querySelector('.fx-txacctname'); return { pill: !!li.querySelector('.fx-txcat').getClientRects().length, cut: e.scrollWidth > e.clientWidth + 1 }; });
    if (moved.pill || moved.cut) throw new Error('a transfer: ' + JSON.stringify(moved));
    // The sort is with the filters; one other than newest first stays in sight once they fold.
    await page.click('.fx-txfilterbtn');
    await page.selectOption('.fx-txsortpick', { label: 'Amount, most out first' });
    await page.click('.fx-txfilterbtn');
    if (!(await page.isVisible('.fx-txsortpick'))) throw new Error('sorted another way, with nothing to say so');
    await page.click(`${bar} button:has-text("Manage")`);
    await page.click('[role=menuitem]:text-is("Select")');
    await page.waitForSelector('.fx-txpick', { timeout: 5000 });
    await page.click(`${bar} > button:text-is("Done")`);
    await page.waitForSelector('.fx-txpick', { state: 'detached', timeout: 5000 });
    await page.click(`${bar} button:has-text("Manage")`);
    await page.click('[role=menuitem]:text-is("Import a file")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Import a file")', { timeout: 5000 });
  } },
  { name: 'The phone: Transactions is the list, no columns to sort', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    // The list starts near the top: no budgets before it, and the pop-ups wait behind Filters.
    if (await page.isVisible('.fx-budgets')) throw new Error('the budgets come before the list');
    if (await page.isVisible('.fx-txselects')) throw new Error('the filters show before they are asked for');
    await page.click('.fx-txfilterbtn');
    await page.waitForSelector('.fx-txselects select[aria-label="Account"]', { state: 'visible', timeout: 5000 });
    await page.click('.fx-txfilterbtn');
    await page.waitForSelector('.fx-transactions .fx-txday', { timeout: 5000 });
    if (await page.isVisible('.fx-txhead')) throw new Error('a header over the list on a phone');
  } },
  // The logo picker as the name is typed: the logo it picks comes into view, and a new payment's category follows the
  // logo (Netflix a subscription, Toyota the car, Verizon a utility) until one is picked by hand.
  { name: 'Finances: typing a payee picks its logo in view, and its category', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    const category = () => page.inputValue('#finSheet label:has-text("Category") select');
    await page.click('#finSheet button:text-is("Change logo")');
    const inView = () => page.$eval('#finSheet .brandgrid', (g) => { const on = g.querySelector('.on'); if (!on) return false; const a = g.getBoundingClientRect(), b = on.getBoundingClientRect(); return b.top >= a.top - 1 && b.bottom <= a.bottom + 1; });
    for (const [name, want] of [['Netflix', 'subscriptions'], ['Toyota payment', 'car'], ['Verizon', 'utilities'], ['Costco run', 'spending']]) {
      await page.fill('#finSheet label:has-text("Name") input', name);
      await page.waitForTimeout(100);
      if ((await category()) !== want) throw new Error(`${name}: ${await category()}, not ${want}`);
      if (!(await inView())) throw new Error(`${name}: its logo is out of view`);
    }
    await page.selectOption('#finSheet label:has-text("Category") select', 'other');
    await page.fill('#finSheet label:has-text("Name") input', 'Netflix');
    if ((await category()) !== 'other') throw new Error('a category picked by hand changed with the name');
  } },
  // Transactions: what actually happened, newest first by day; this month's money in and out (a transfer is
  // neither); a row opens its form; a new one is added, one changed, one deleted, each saved to the ledger.
  { name: 'Finances: transactions, newest first, with this month in and out', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-txsum');
    for (const [stat, want] of [['Money in', '$2,400'], ['Money out', '$493'], ['Kept · 6 transactions', '+$1,907']]) {
      const text = (await page.textContent(`.fx-txsum .card-figure:has(.card-figurelabel:has-text("${stat}")) .card-figurevalue`, { timeout: 5000 })).replace(/\s+/g, '');
      if (!text.includes(want)) throw new Error(`${stat}: ${text}`);
    }
    await finTab(page, 'Transactions', { timeout: 5000 });
    const days = await page.$$eval('.fx-txday h3', (hs) => hs.map((h) => h.firstElementChild.textContent));
    if (days[0] !== 'Fri, Oct 30, today' || days.at(-1) !== 'Thu, Oct 22') throw new Error(`days: ${days}`);
    await page.waitForSelector('.fx-txday li:has-text("Roth IRA"):has-text("Transfer · Chase Checking → Roth IRA")', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Shell"):has-text("Road trip")', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fmark.logo', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Jordan\'s paycheck") .fx-in:has-text("+$2,400.00")', { timeout: 5000 });
  } },
  // One account picked: what it held after each day, worked back from the balance typed in on its day (checking's $2,512.40
  // on Oct 30) through each transaction in or out of it, a transfer out too; a card says what it owed, more after a charge.
  // With every account, no balance shows.
  { name: 'Finances: one account picked, each day says what it held after', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    if (await page.$('.fx-txday .fx-txbal')) throw new Error('a balance shows with every account');
    await page.selectOption('.fx-txfilters select[aria-label="Account"]', 'chk');
    const bal = (day) => page.textContent(`.fx-txday[aria-label="${day}"] .fx-txbal`, { timeout: 5000 }).then((t) => t.replace(/\s+/g, ' ').trim());
    for (const [day, want] of [['Wed, Oct 28', '$2,512.40'], ['Tue, Oct 27', '$2,560.60'], ['Mon, Oct 26', '$2,810.60'], ['Sat, Oct 24', '$410.60'], ['Thu, Oct 22', '$474.35']]) {
      const got = await bal(day);
      if (!got.startsWith(want + ' ')) throw new Error(`${day}: ${got}, not ${want}`);
    }
    await page.waitForSelector('.fx-txrunning:has-text("worked from the $2,512.40 typed in on Oct 30")', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Account"]', 'visa');
    if (!(await bal('Fri, Oct 30')).startsWith('$1,240.55 owed') || !(await bal('Fri, Oct 23')).startsWith('$1,154.45 owed')) throw new Error(`the card: ${await bal('Fri, Oct 30')}, ${await bal('Fri, Oct 23')}`);
  } },
  // Finding transactions: words in the payee, category, or note; an account (a transfer into it counts as money in);
  // a category; a month; in or out; the total of what shows; a chip takes one off, Clear all.
  { name: 'Finances: transactions found by search and filters, with their total', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const names = () => page.$$eval('.fx-txday li .grow > strong', (ss) => ss.map((s) => s.textContent).join());
    await page.fill('.fx-txsearch', 'groceries');
    if ((await names()) !== "Costco,Trader Joe's") throw new Error(`groceries: ${await names()}`);
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 7")', { timeout: 5000 });
    await page.waitForSelector('.fx-txtotal:has-text("−$149.85")', { timeout: 5000 });
    await page.fill('.fx-txsearch', 'road trip');
    if ((await names()) !== 'Shell') throw new Error(`road trip: ${await names()}`);
    await page.fill('.fx-txsearch', '');
    await page.selectOption('.fx-txfilters select[aria-label="Account"]', 'roth');
    if ((await names()) !== 'Roth IRA') throw new Error(`Roth IRA's: ${await names()}`);
    await page.waitForSelector('.fx-txtotal:has-text("+$250.00")', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Account"]', '');
    await page.selectOption('.fx-txfilters select[aria-label="In or out"]', 'in');
    if ((await names()) !== "Jordan's paycheck") throw new Error(`money in: ${await names()}`);
    await page.selectOption('.fx-txfilters select[aria-label="In or out"]', 'out');
    await page.selectOption('.fx-txfilters select[aria-label="Category"]', 'Subscriptions');
    if ((await names()) !== 'Lumora Pro') throw new Error(`subscriptions out: ${await names()}`);
    await page.fill('.fx-txsearch', 'nothing like this');
    await page.waitForSelector('.fx-transactions :text("None match")', { timeout: 5000 });
    // Each filter in use is a chip (DEV-13): its × takes that one off, Clear all of them; no Show all.
    const chips = () => page.$$eval('.fx-txchip > span:first-child', (ss) => ss.map((s) => s.textContent).join('|'));
    if ((await chips()) !== '“nothing like this”|Subscriptions|Money out') throw new Error(`chips: ${await chips()}`);
    if (await page.$('.fx-txfilters button:text-is("Show all")')) throw new Error('Show all is still there');
    await page.click('.fx-txchip[aria-label="Stop filtering by “nothing like this”"]');
    if ((await page.inputValue('.fx-txsearch')) !== '' || (await names()) !== 'Lumora Pro') throw new Error(`the search's ×: ${await names()}`);
    if ((await chips()) !== 'Subscriptions|Money out') throw new Error(`chips after ×: ${await chips()}`);
    await page.click('.fx-txfilters button:text-is("Clear")');
    if ((await names()).split(',').length !== 7) throw new Error(`Clear: ${await names()}`);
    if (await page.$('.fx-txchips')) throw new Error('chips with nothing filtered');
    if (await page.$('.fx-txtotal')) throw new Error('a total with nothing filtered');
  } },
  // A transaction split across categories, its parts coming to the whole, and tags; the list and the filters read both.
  { name: 'Finances: a transaction split across categories, with tags', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Split it")');
    if ((await page.inputValue('#finSheet input[aria-label="Part 1 category"]')) !== 'Groceries' || (await page.inputValue('#finSheet input[aria-label="Part 1 amount"]')) !== '86.10') throw new Error('the first part is not the whole');
    await page.fill('#finSheet input[aria-label="Part 1 amount"]', '60');
    await page.fill('#finSheet input[aria-label="Part 2 category"]', 'Home');
    await page.fill('#finSheet input[aria-label="Part 2 amount"]', '20');
    await page.waitForSelector('#finSheet .formsub:has-text("$6.10 left to place")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("The parts come to $80.00, not $86.10")', { timeout: 5000 });
    await page.fill('#finSheet input[aria-label="Part 2 amount"]', '26.10');
    await page.waitForSelector('#finSheet .formsub:has-text("all of it placed")', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Tags") input', 'Household, costco run, household');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions.find((q) => q.id === 't7'));
    if (JSON.stringify(t.splits) !== JSON.stringify([{ category: 'Groceries', amount: -60 }, { category: 'Home', amount: -26.1 }]) || t.category || t.tags.join() !== 'household,costco run') throw new Error(`saved ${JSON.stringify(t)}`);
    await page.waitForSelector('.fx-txday li:has-text("Costco"):has-text("Groceries, Home · Chase Freedom")', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Category"]', 'Home');
    await page.waitForSelector('.fx-txday li:has-text("Costco")', { timeout: 5000 });
    await page.fill('.fx-txsearch', 'costco run');
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
  } },
  // A tag: shown on its transaction, picked in Transactions to see only those, and in Reports, By tag, which narrows every report to it.
  // What the bank still shows as pending: on top, not counted, nothing to open; gone while something is filtered.
  { name: 'Finances: pending charges on top of Transactions, counted nowhere and never edited', screen: 'finances', mock: { finances: financesPending }, run: async (page) => {
    await finTab(page, 'Transactions');
    const pend = page.locator('.fx-txpending');
    await pend.waitFor({ timeout: 5000 });
    if ((await pend.locator('li').count()) !== 5) throw new Error('not the first five');
    const first = (await pend.locator('li').first().textContent()).replace(/\s+/g, ' ');
    if (!first.includes('Shell') || !first.includes('−$42.10') || !first.includes('Chase Freedom')) throw new Error('the newest: ' + first);
    if (await pend.locator('li button').count()) throw new Error('a pending charge opens');
    const box = await pend.boundingBox(), day = await page.locator('.fx-txday:not(.fx-txpending)').first().boundingBox();
    if (box.y >= day.y) throw new Error('pending is under the days');
    const counted = await page.textContent('.fx-txsummary strong');
    await pend.locator('button:text-is("Show 1 more")').click();
    if ((await pend.locator('li').count()) !== 6) throw new Error('the rest don’t show');
    if (Number(counted.replace(/,/g, '')) !== ledger.transactions.length) throw new Error(`${counted} counted, ${ledger.transactions.length} posted`);
    await page.fill('.fx-txsearch', 'groceries');
    await pend.waitFor({ state: 'detached', timeout: 3000 });
  } },
  { name: 'Finances: a tag picked in Transactions and in Reports', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Shell") .fx-tag:text-is("road trip")', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Tag"]', 'road trip');
    const names = await page.$$eval('.fx-txday li .grow > strong', (ss) => ss.map((s) => s.textContent).join());
    if (names !== 'Shell') throw new Error(`road trip: ${names}`);
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    await page.click('.fx-txfilters .fx-txchips button:text-is("Clear")');
    if ((await page.inputValue('.fx-txfilters select[aria-label="Tag"]')) !== '') throw new Error('Clear kept the tag');
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-bytag li:has-text("road trip"):has-text("1 transaction"):has-text("$48.20")', { timeout: 5000 });
    await page.click('.fx-bytag li:has-text("road trip") button');
    await page.waitForSelector('.fx-reportsum h2:text-is("Oct 1 to today, tagged road trip")', { timeout: 5000 });
    const out = (await page.textContent('.fx-reportsum .fx-stat:has(.fx-caption:has-text("Money out"))')).replace(/\s+/g, '');
    if (!out.includes('$48')) throw new Error(`money out, tagged: ${out}`);
    if (await page.$('.fx-bytag')) throw new Error('By tag shown with a tag picked');
    await page.selectOption('.fx-reportsum select[aria-label="Tag"]', '');
    await page.waitForSelector('.fx-reportsum h2:text-is("Oct 1 to today")', { timeout: 5000 });
  } },
  // A transaction's document in Paperless: its link or number kept as the number, opened at this homelab's own Paperless.
  { name: 'Finances: a transaction opens its document in Paperless', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    const more = page.locator('#finSheet button:text-is("More details")');
    if (await more.count()) await more.click();
    if (await page.locator('#finSheet .fx-paperless').count()) throw new Error('the Paperless box shows before it is asked for');
    await page.click('#finSheet button:text-is("Paperless")');
    const doc = page.locator('#finSheet .fx-paperless input');
    await doc.fill('the receipt');
    await page.click('#finSheet .finactions button:text-is("Save")');
    await page.waitForSelector('#finSheet [role=alert]:has-text("Paperless")', { timeout: 5000 });
    if (await page.locator('#finSheet .fx-paperless button').count()) throw new Error('Open shows with no document');
    await doc.fill('https://paperless.example.test/documents/123/details');
    await page.click('#finSheet .fx-paperless button:text-is("Open")');
    const at = await page.evaluate(() => window.__MOCK.opened);
    if (!/\/documents\/123\/details$/.test(at || '')) throw new Error(`opened ${at}`);
    await page.click('#finSheet .finactions button:text-is("Save")');
    await page.waitForFunction(() => window.__MOCK.ledger?.transactions?.some((x) => x.paperless), null, { timeout: 5000 });
    const t = (await page.evaluate(() => window.__MOCK.ledger)).transactions.find((x) => x.payee === 'Costco' && x.paperless);
    if (t?.paperless !== 123) throw new Error(`saved ${JSON.stringify(t)}`);
  } },
  // A receipt: a photo made smaller here and kept at once, shown in the form, saved by its name, read back, and removed.
  { name: 'Finances: a receipt kept with a transaction', screen: 'finances', run: async (page) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'costco.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet img.receiptview[alt="The receipt"]', { timeout: 5000 });
    const sent = await page.evaluate(() => window.__MOCK.receiptsSaved);
    if (sent?.length !== 1 || !sent[0].startsWith('data:image/jpeg;base64,')) throw new Error(`kept ${JSON.stringify(sent?.map((x) => x.slice(0, 30)))}`);
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((q) => q.id === 't7'));
    if (t.receipt !== '0'.repeat(31) + '1.jpg') throw new Error(`saved ${JSON.stringify(t)}`);
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fx-txreceipt:has-text("Receipt")', { timeout: 5000 });
    // Opened again, it is read back; removed, the transaction keeps none.
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.waitForSelector('#finSheet img.receiptview', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Remove the receipt")');
    if (await page.$('#finSheet img.receiptview')) throw new Error('a removed receipt still shows');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((q) => q.id === 't7'));
    if (t.receipt) throw new Error(`still ${t.receipt}`);
  } },
  // A new one from its receipt: the photo is read at home and fills in what is empty; what was typed stays; it splits by item.
  { name: 'Finances: a receipt scanned fills in a new transaction, split by item', screen: 'finances', mock: { receiptSays: { read: true, top: ['CORNER MARKET', '100 Main Street'], day: '2026-10-28', total: 23.6, tax: 1.15, items: [{ name: 'GG MILK', amount: 4.19, section: 'grocery' }, { name: 'BANANAS', amount: 1.77, section: 'grocery' }, { name: 'TOWEL SET', amount: 12, section: 'home' }, { name: 'TOOTHPASTE', amount: 4.49 }] } }, run: async (page) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
    const scan = () => page.setInputFiles('#finSheet input[aria-label="A receipt to read"]', { name: 'r.png', mimeType: 'image/png', buffer: png });
    const box = (name) => page.locator(`#finSheet label:has-text("${name}") input`).first().inputValue();
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await scan();
    await page.waitForSelector('#finSheet .fx-scan:has-text("Read from the receipt")', { timeout: 5000 });
    if (await box('Paid to') !== 'Corner Market' || await box('Amount') !== '23.60' || !(await page.textContent('#finSheet .fx-quickline')).includes('Oct 28')) throw new Error(`filled in ${await box('Paid to')} ${await box('Amount')} ${await page.textContent('#finSheet .fx-quickline')}`);
    if (await page.$('#finSheet button:text-is("Scan a receipt")')) throw new Error('still asks for a receipt it has');
    await assertCleanLayout(page);
    await page.click('#finSheet .fx-scan button:has-text("Split:")');
    await page.waitForSelector('#finSheet .formsub:has-text("all of it placed")', { timeout: 5000 });
    if (await page.$('#finSheet .fx-scan')) throw new Error('still offers the split it made');
    await page.click('#finSheet button.primary');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.at(-1));
    if (t.payee !== 'Corner Market' || t.amount !== -23.6 || t.date !== '2026-10-28' || !t.receipt || t.splits?.length < 2 || Math.abs(t.splits.reduce((n, p) => n + p.amount, 0) + 23.6) > 0.005) throw new Error(`saved ${JSON.stringify(t)}`);
    // What was typed first is kept.
    await finAdd(page, 'Add a transaction');
    await page.fill('#finSheet input[aria-label="Paid to"]', 'Costco');
    await page.locator('#finSheet label:has-text("Amount") input').fill('80');
    await scan();
    await page.waitForSelector('#finSheet .fx-scan:has-text("Read from the receipt")', { timeout: 5000 });
    if (await box('Paid to') !== 'Costco' || await box('Amount') !== '80') throw new Error('a receipt wrote over what was typed');
    if (await page.$('#finSheet .fx-scan button')) throw new Error('a split that does not add up is offered');
  } },
  { name: 'Finances: a receipt it can\'t read is kept, on a phone', screen: 'status', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="finances"]');
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot .fx-addsplit > .btn');
    await page.setInputFiles('#finSheet input[aria-label="A receipt to read"]', { name: 'r.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet .fx-scan:has-text("The receipt is kept")', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.fill('#finSheet input[aria-label="Paid to"]', 'Costco');
    await page.locator('#finSheet label:has-text("Amount") input').fill('12');
    await page.click('#finSheet button.primary');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.at(-1));
    if (!t.receipt || t.amount !== -12) throw new Error(`saved ${JSON.stringify(t)}`);
  } },
  // A PDF is kept as it is and shown in a frame; one over 2 MB, or a file that is no picture, is refused with why.
  { name: 'Finances: a PDF receipt, and one refused', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'big.pdf', mimeType: 'application/pdf', buffer: Buffer.alloc((2 << 20) + 1, 'x') });
    await page.waitForSelector('#finSheet .receipt .formerr:has-text("That PDF is over 2 MB")', { timeout: 5000 });
    await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('not a picture') });
    await page.waitForSelector('#finSheet .receipt .formerr:has-text("not a picture this can read")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.receiptsSaved?.length)) throw new Error('a refused file was kept');
    await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'hardware.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4\n a receipt') });
    await page.waitForSelector('#finSheet object.receiptview.pdf', { timeout: 5000 });
    if (await page.$('#finSheet .receipt .formerr')) throw new Error('the problem stayed after a good file');
    const sent = await page.evaluate(() => window.__MOCK.receiptsSaved);
    if (sent.length !== 1 || sent[0] !== 'data:application/pdf;base64,' + Buffer.from('%PDF-1.4\n a receipt').toString('base64')) throw new Error(`kept ${sent}`);
  } },
  // Categories: a transaction with no logo shows its category's icon; a payee typed again brings its last category;
  // the household's categories are offered as the category is typed.
  { name: 'Finances: a transaction takes its category\'s icon, and its payee\'s last category', screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'cm1', date: '2026-10-19', account: 'chk', amount: -31.2, payee: 'Corner Market', category: 'Groceries' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const icon = (name) => page.getAttribute(`.fx-txday li:has(.grow > strong:text-is("${name}")) .fmark.icon`, 'data-icon', { timeout: 5000 });
    // A payee with no brand shows its category's icon (Corner Market, Groceries).
    if ((await icon('Corner Market')) !== 'spending') throw new Error(`Corner Market shows ${await icon('Corner Market')}`);
    if ((await icon("Jordan's paycheck")) !== 'savings') throw new Error(`the paycheck shows ${await icon("Jordan's paycheck")}`);
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.fill('#finSheet label:has-text("Paid to") input', 'Corner Market');
    if ((await page.inputValue('#finSheet label:has-text("Category") input')) !== 'Groceries') throw new Error('the payee did not bring its category');
    await page.waitForSelector('#finSheet .formhead .fmark.icon[data-icon="spending"]', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Category") input', 'eat');
    await page.waitForSelector('#finSheet [role=option]:text-is("Eating out")', { timeout: 5000 });
    // Typed by hand, the category stays when the payee changes.
    await page.fill('#finSheet label:has-text("Category") input', 'Gifts and giving');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Shell');
    if ((await page.inputValue('#finSheet label:has-text("Category") input')) !== 'Gifts and giving') throw new Error('a category typed by hand changed with the payee');
  } },
  // What was done, with Undo: on a phone in as few lines as fit, above the tab bar and never over a tab.
  ...[[390, 844], [382, 580], [594, 368]].map(([width, height]) => ({ name: `Finances on a phone: Undo's words stand clear of the tab bar at ${width}×${height}`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: reviewLedger }, run: async (page) => {
    await page.setViewportSize({ width, height });
    await finTab(page, 'Transactions');
    await page.click('.fx-review li:has-text("Corner Bakery") .fx-cattagbtn', { timeout: 5000 });
    await page.click('.fx-catmenu .fx-catopt:text-is("Groceries")');
    await page.waitForSelector('#undoNote:has-text("Corner Bakery put in Groceries")', { timeout: 5000 });
    const at = await page.evaluate(() => {
      const box = (q) => document.querySelector(q).getBoundingClientRect(), n = box('#undoNote .undonote'), bar = box('nav'), words = box('#undoNote .undowords');
      return { over: n.left < bar.right && n.right > bar.left && n.top < bar.bottom && n.bottom > bar.top, out: n.left < 0 || n.right > innerWidth, tall: words.height };
    });
    if (at.over) throw new Error('it covers the tab bar');
    if (at.out) throw new Error('it runs off the screen');
    if (at.tall > 44) throw new Error(`its words take ${at.tall}px, more than two lines`);
    await assertCleanLayout(page);
  } })),
  // The Dashboard shows a few to review and the way to all of them; Transactions takes them all at once, and Undo puts them back.
  { name: 'Finances: the Dashboard shows a few to review, Transactions takes all at once, Undo puts them back', screen: 'finances', mock: { ledger: reviewLedger }, run: async (page) => {
    await page.waitForSelector('.fx-dash .fx-review h2:text-is("5 to review")', { timeout: 5000 });
    if (await page.locator('.fx-dash .fx-review li').count() !== 3) throw new Error('the Dashboard lists more or fewer than three');
    if (await page.locator('.fx-dash .fx-review button:text-is("All look right")').count() !== 1) throw new Error('All look right is not on the Dashboard');
    // A transfer and a split take no category: no tag, no Always.
    await page.click('.fx-dash .fx-review button[aria-label="Review them on Transactions"]');
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
    const tr = '.fx-review li:has-text("Chase Checking → ")';
    await page.waitForSelector(tr, { timeout: 5000 });
    if (await page.locator(`${tr} .fx-cattagbtn, ${tr} select`).count()) throw new Error('a transfer is offered a category');
    // Money in is offered income categories only; Escape closes the menu, back on its tag.
    await page.click('.fx-review li:has-text("Venmo Sam") .fx-cattagbtn');
    const opts = await page.locator('.fx-catmenu .fx-catopt').allTextContents();
    if (!opts.includes('Refunds') || opts.includes('Groceries')) throw new Error(`money in offered ${opts}`);
    await page.keyboard.press('Escape');
    await page.waitForSelector('.fx-catmenu', { state: 'detached', timeout: 5000 });
    if (!(await page.evaluate(() => document.activeElement?.closest('li')?.textContent.includes('Venmo Sam')))) throw new Error('Escape left the focus off its tag');
    // Always for Kroger, ticked in its menu, takes both of Kroger's.
    await page.click('.fx-review li:has-text("Kroger"):has-text("Today") .fx-cattagbtn');
    await page.check('.fx-catmenu .fx-catalways input');
    await page.click('.fx-catmenu .fx-catopt:text-is("Groceries")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.filter((t) => t.payee === 'Kroger').some((t) => t.review || t.category !== 'Groceries')) throw new Error(`Always left ${JSON.stringify(txs.filter((t) => t.payee === 'Kroger'))}`);
    await page.waitForSelector('.fx-review h2:text-is("3 to review")', { timeout: 5000 });
    await page.click('.fx-review button:text-is("All look right")');
    await page.waitForSelector('.fx-review', { state: 'detached', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review)) throw new Error('All look right left some waiting');
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForSelector('.fx-review h2:text-is("3 to review")', { timeout: 5000 });
    // The Dashboard's card goes once none waits.
    await page.click('.fx-review button:text-is("All look right")');
    await page.waitForSelector('.fx-review', { state: 'detached', timeout: 5000 });
    await finTab(page, 'Dashboard', { timeout: 5000 });
    await page.waitForSelector('.fx-dash', { timeout: 5000 });
    if (await page.locator('.fx-review').count()) throw new Error('the Dashboard still shows To review');
  } },
  // On the Dashboard: a category typed in its tag's search and Enter takes it; All look right takes every one waiting, the
  // ones not listed too, and Undo puts them back.
  { name: 'Finances: the Dashboard reviews with a typed category, and All look right takes all five', screen: 'finances', mock: { ledger: reviewLedger }, run: async (page) => {
    await page.waitForSelector('.fx-dash .fx-review h2:text-is("5 to review")', { timeout: 5000 });
    // The bakery files itself, and still waits to be looked over.
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 1, null, { timeout: 5000 });
    const own = await page.evaluate(() => window.__MOCK.ledgerSaved[0].transactions.filter((t) => t.review).map((t) => t.category || ''));
    if (own.join() !== 'Groceries,Eating out,Groceries,,') throw new Error('filed by themselves: ' + own);
    await page.click('.fx-dash .fx-review li:has-text("Venmo Sam") .fx-cattagbtn');
    await page.keyboard.type('refu');
    if (JSON.stringify(await page.locator('.fx-catmenu .fx-catopt').allTextContents()) !== '["Refunds"]') throw new Error('the search does not narrow the categories');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 2, null, { timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const venmo = txs.find((t) => t.payee === 'Venmo Sam');
    if (venmo.review || venmo.category !== 'Refunds') throw new Error(`the typed category saved ${JSON.stringify(venmo)}`);
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('a rule was made with Always left unticked');
    await page.waitForSelector('.fx-dash .fx-review h2:text-is("4 to review")', { timeout: 5000 });
    await page.click('.fx-dash .fx-review button:text-is("All look right")');
    await page.waitForSelector('.fx-dash .fx-review', { state: 'detached', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review)) throw new Error('All look right on the Dashboard left some waiting');
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForSelector('.fx-dash .fx-review h2:text-is("4 to review")', { timeout: 5000 });
  } },
  // Deleted, they come back with Undo; and with Ctrl+Z (⌘Z) after another delete.
  { name: 'Finances: deleted transactions come back with Undo', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const n = await page.locator('.fx-transactions .fx-txday li.opens').count();
    const del = async (count) => {
      await page.click('.fx-transactions button:text-is("Select")');
      for (let i = 0; i < count; i++) await page.click(`.fx-transactions .fx-txday li.opens >> nth=${i}`);
      await page.click(`.fx-txpick button:text-is("Delete ${count}")`);
      await page.click(`.fx-txpick button:has-text("Click again to delete")`);
      await page.waitForSelector(`#undoNote :text("Deleted ${count === 1 ? '1 transaction' : count + ' transactions'}")`, { timeout: 5000 });
      await page.click('.fx-transactions button:text-is("Done")');
    };
    await del(2);
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction((n) => window.__MOCK.ledgerSaved?.at(-1)?.transactions.length === n, n, { timeout: 5000 });
    await page.waitForSelector('#undoNote .undonote', { state: 'detached', timeout: 5000 });
    await del(1);
    await page.keyboard.press((await page.evaluate(() => navigator.platform.startsWith('Mac'))) ? 'Meta+z' : 'Control+z');
    await page.waitForFunction((n) => window.__MOCK.ledgerSaved?.at(-1)?.transactions.length === n, n, { timeout: 5000 });
  } },
  // Shift+click picks a range; Move to puts them in another account, Undo puts them back; a category set is undone too.
  { name: 'Finances: selected transactions move to another account, a Shift+click range, with Undo', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const rows = '.fx-transactions .fx-txday li.opens';
    const ids = await page.evaluate(() => window.__MOCK.ledger?.transactions?.length);
    await page.click('.fx-transactions button:text-is("Select")');
    // The fifth to the seventh rows shown (Trader Joe's, Lumora Pro, Verizon): none a transfer.
    await page.click(`${rows} >> nth=4`);
    await page.click(`${rows} >> nth=6`, { modifiers: ['Shift'] });
    await page.waitForSelector('.fx-txpick :text("3 transactions selected")', { timeout: 5000 });
    await page.selectOption('.fx-txpick select[aria-label="Move the selected to an account"]', { label: 'Amex Gold' });
    await page.waitForSelector('#undoNote :text("Moved 3 transactions to Amex Gold")', { timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const moved = txs.filter((t) => t.account === 'amex').map((t) => t.id);
    if (moved.length !== 3) throw new Error(`moved ${JSON.stringify(txs)}`);
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction((m) => { const t = window.__MOCK.ledgerSaved?.at(-1)?.transactions; return t && !t.some((x) => m.includes(x.id) && x.account === 'amex'); }, moved, { timeout: 5000 });
    // A category set, then undone: each back to its own.
    await page.click(`${rows} >> nth=4`);
    await page.fill('.fx-txpick input[aria-label="Category for the selected"]', 'Fun');
    await page.click('.fx-txpick button:text-is("Set category")');
    await page.waitForSelector('#undoNote :text("1 transaction put in Fun")', { timeout: 5000 });
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction(() => !window.__MOCK.ledgerSaved?.at(-1)?.transactions.some((t) => t.category === 'Fun'), null, { timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (ids && txs.length !== ids) throw new Error(`${txs.length} of ${ids}`);
  } },
  // While selecting, Ctrl+A (⌘A on a Mac) takes every row shown and Escape stops selecting.
  { name: 'Finances: while selecting transactions, Ctrl+A selects them all and Escape stops', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const n = await page.locator('.fx-transactions .fx-txday li.opens').count();
    await page.click('.fx-transactions button:text-is("Select")');
    await page.waitForSelector('.fx-txpick :text("None selected")', { timeout: 5000 });
    await page.keyboard.press('ControlOrMeta+a');
    await page.waitForSelector(`.fx-txpick :text("${n} transactions selected")`, { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('.fx-txpick', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('.fx-transactions button:text-is("Select")', { timeout: 5000 });
  } },
  // Select: rows picked by a click, or every one a filter shows; Delete asks once more, then they go; a category given to each.
  { name: 'Finances: transactions selected together are deleted or given a category', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const before = await page.locator('.fx-transactions .fx-txday li.opens').count();
    await page.click('.fx-transactions button:text-is("Select")');
    await page.click('.fx-transactions .fx-txday li.opens >> nth=0');
    await page.click('.fx-transactions .fx-txday li.opens >> nth=1');
    await page.waitForSelector('.fx-txpick :text("2 transactions selected")', { timeout: 5000 });
    if (await page.locator('.fx-transactions .rowopen[aria-pressed=true]').count() !== 2) throw new Error('two rows should be pressed');
    await page.fill('.fx-txpick input[aria-label="Category for the selected"]', 'Fun');
    await page.click('.fx-txpick button:text-is("Set category")');
    await page.waitForSelector('.fx-txpick :text("None selected")', { timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.filter((t) => t.category === 'Fun').length < 2) throw new Error(`categories ${JSON.stringify(txs)}`);
    await page.click(`.fx-txpick button:text-is("Select all ${before}")`);
    await page.click(`.fx-txpick button:text-is("Delete ${before}")`);
    await page.click(`.fx-txpick button:text-is("Click again to delete ${before} transactions")`);
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions.length === 0, null, { timeout: 5000 });
  } },
  // An estimated bill paid three times or more in six months, its average 3% or more off the plan's: the Dashboard asks to
  // use the average. Use keeps it; Keep is remembered on this device. Twice is too few to ask.
  ...[['Use $152.00', 152], ['Keep $140.00', 140]].map(([button, want]) => ({ name: `Finances: a bill that changes, its average offered, ${button}`, screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: finances.plan.payments.map((x) => (x.id === 'water' ? { ...x, estimate: true } : x)) }, paid: [
    { payment: 'electric', due: '2026-07-18', date: '2026-07-17', amount: 148, planned: 140, transaction: 'x1' },
    { payment: 'electric', due: '2026-08-18', date: '2026-08-18', amount: 161, planned: 140, transaction: 'x2' },
    { payment: 'electric', due: '2026-09-18', date: '2026-09-19', amount: 147, planned: 140, transaction: 'x3' },
    { payment: 'water', due: '2026-09-20', date: '2026-09-20', amount: 150, planned: 120, transaction: 'x4' },
    { payment: 'water', due: '2026-10-20', date: '2026-10-20', amount: 150, planned: 120, transaction: 'x5' }] } }, run: async (page) => {
    await page.waitForSelector('.fx-averages li:has-text("Electric has averaged $152.00 over 3 months")', { timeout: 5000 });
    if (await page.$('.fx-averages li:has-text("Water")')) throw new Error('two payments are taken as an average');
    await page.click(`.fx-averages button:text-is("${button}")`);
    if (want === 152) {
      await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
      const x = await page.evaluate(() => window.__MOCK.financesSaved[0].payments.find((q) => q.id === 'electric'));
      if (x.amount !== 152 || !x.estimate) throw new Error(`saved ${JSON.stringify(x)}`);
    } else {
      await page.waitForSelector('.fx-averages', { state: 'detached', timeout: 5000 });
      if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('Keep saved the plan');
    }
  } })),
  // Transactions already in the ledger that look like planned payments are offered, each to link or say Not it; once
  // linked, a row says what it pays. Not it is kept, so it is not offered again.
  { name: 'Finances: transactions that look like planned payments can be linked, or said not to be', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'e1', date: '2026-10-17', account: 'chk', amount: -142.1, payee: 'Electric Co' },
    { id: 'n1', date: '2026-10-29', account: 'chk', amount: -15.49, payee: 'NETFLIX.COM' },
    { id: 'p1', date: '2026-10-29', account: 'chk', amount: -60, payee: 'Peloton' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    // One bar says how many (DEV-13); its lists open under Review, never on their own.
    await page.waitForSelector('.fx-tocheck:has-text("2 planned payments to check")', { timeout: 5000 });
    if (await page.$('.fx-links')) throw new Error('the planned payments show before Review');
    await page.click('.fx-tocheck button:text-is("Review")');
    await page.waitForSelector('.fx-links li:has-text("Electric Co"):has-text("looks like Electric, planned $140.00 for Oct 18")', { timeout: 5000 });
    await page.waitForSelector('.fx-links li:has-text("NETFLIX.COM"):has-text("looks like Netflix")', { timeout: 5000 });
    if (await page.$('.fx-links li:has-text("Peloton")')) throw new Error('$60 to Peloton, planned $44, is offered');
    await page.waitForSelector('.fx-links button:text-is("Link all 2")', { timeout: 5000 });
    await page.click('.fx-links li:has-text("NETFLIX.COM") button:text-is("Not it")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 1, null, { timeout: 5000 });
    const n1 = await page.evaluate(() => window.__MOCK.ledgerSaved[0].transactions.find((t) => t.id === 'n1'));
    if (!n1.notPlanned || n1.payment) throw new Error(`Not it saved ${JSON.stringify(n1)}`);
    await page.waitForSelector('.fx-links li:has-text("NETFLIX.COM")', { state: 'detached', timeout: 5000 });
    await page.click('.fx-links li:has-text("Electric Co") button:text-is("Link")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 2, null, { timeout: 5000 });
    const e1 = await page.evaluate(() => window.__MOCK.ledgerSaved[1].transactions.find((t) => t.id === 'e1'));
    if (e1.payment !== 'electric') throw new Error(`Link saved ${JSON.stringify(e1)}`);
    await page.waitForSelector('.fx-links', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('.fx-tocheck', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Electric Co") :is(.fx-txpays, .fx-txlinked):visible:has-text("Electric")', { timeout: 5000 });
  } },
  // A transaction typed in links itself to what it plainly pays, saying so; picking None keeps it from being offered again.
  { name: 'Finances: a typed transaction links itself to the planned payment it pays', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Paid to") input', 'Netflix');
    await page.fill('#finSheet label:has-text("Amount") input', '15.49');
    await page.fill('#finSheet label:has-text("Day") input', '2026-10-29');
    await page.waitForSelector('#finSheet .fx-looks:has-text("Looks like Netflix, planned $15.49")', { timeout: 5000 });
    if ((await page.inputValue('#finSheet label:has-text("Pays a planned payment") select')) !== 'netflix') throw new Error('the pick does not show the link');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((q) => q.payee === 'Netflix'));
    if (t.payment !== 'netflix' || t.notPlanned) throw new Error(`saved ${JSON.stringify(t)}`);
    // Peloton, with None picked: it pays nothing planned, and says so.
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.fill('#finSheet label:has-text("Paid to") input', 'Peloton');
    await page.fill('#finSheet label:has-text("Amount") input', '44');
    await page.fill('#finSheet label:has-text("Day") input', '2026-11-04');
    await page.waitForSelector('#finSheet .fx-looks:has-text("Looks like Peloton")', { timeout: 5000 });
    await page.selectOption('#finSheet label:has-text("Pays a planned payment") select', '');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((q) => q.payee === 'Peloton'));
    if (t.payment || !t.notPlanned) throw new Error(`saved ${JSON.stringify(t)}`);
  } },
  // Found in the ledger: a payee paid on a rhythm the plan does not have, added to it in one click.
  { name: 'Finances: a bill found in the transactions is added to the plan', screen: 'finances', mock: { finances: { ...finances, found: [{ payee: 'Hulu', account: 'chk', amount: 17.99, every: 'month', since: '2026-06-03', last: '2026-10-03', next: '2026-11-03', times: 5, category: 'Streaming and music' }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-found li:has-text("Hulu"):has-text("$17.99 monthly since Jun 3 · 5 times · next about Nov 3") .fmark.logo', { timeout: 5000 });
    await page.click('.fx-found li:has-text("Hulu") button:text-is("Add to the plan")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length, null, { timeout: 5000 });
    const x = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.find((p) => p.name === 'Hulu'));
    if (x?.amount !== 17.99 || x.kind !== 'subscriptions' || x.schedule.every !== 'month' || x.schedule.start !== '2026-11-03' || x.from) throw new Error(`added ${JSON.stringify(x)}`);
  } },
  // A phone allowed only to look opens no form, but a row with a receipt opens it under the row; one no longer kept says so.
  { name: 'The phone, view only: a receipt shown under its transaction', screen: 'finances', phone: ['companion', 'finances'], mock: {
    finances: { ...finances, readOnly: true },
    ledger: { ...ledger, transactions: ledger.transactions.map((t) => (t.id === 't7' ? { ...t, receipt: '0'.repeat(31) + '7.jpg' } : t.id === 't6' ? { ...t, receipt: '0'.repeat(31) + '8.pdf' } : t)) },
    receipts: { ['0'.repeat(31) + '7.jpg']: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==' },
  }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco") button:has(.sr:text-is(", see the receipt"))', { timeout: 5000 });
    if (await page.$('.fx-txday li:has-text("Trader Joe") button')) throw new Error('a row with no receipt opens on a phone allowed only to look');
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.waitForSelector('.fx-receiptshown img.receiptview[alt="The receipt"]', { timeout: 5000 });
    if (await page.$('#finSheet:not([hidden])')) throw new Error('a form opened on a phone allowed only to look');
    await page.waitForSelector('.fx-txday li:has-text("Costco") button:has(.sr:text-is(", hide the receipt"))', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.waitForSelector('.fx-receiptshown', { state: 'detached', timeout: 5000 });
    await page.click('.fx-txday li:has-text("Shell") button');
    await page.waitForSelector('.fx-receiptshown .formerr:has-text("is not kept here any more")', { timeout: 5000 });
  } },
  { name: 'The phone, view only: nothing found is offered to add', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, found: [{ payee: 'Hulu', account: 'chk', amount: 17.99, every: 'month', since: '2026-06-03', last: '2026-10-03', next: '2026-11-03', times: 5 }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments', { timeout: 5000 });
    if (await page.$('.fx-found')) throw new Error('a phone allowed only to look is offered to add a payment');
  } },
  // A sum typed as an amount is worked out as it is saved: 12.50+30 is $42.50, not $12.50 or $1,250.30.
  { name: 'Finances: a sum typed as an amount is worked out', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions');
    await finAdd(page, 'Add a transaction');
    await page.fill('#finSheet label:has-text("Amount") input', '12.50+30', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Paid to") input', 'Corner Bakery');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const kept = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions.find((t) => t.payee === 'Corner Bakery')?.amount);
    if (kept !== -42.5) throw new Error('kept ' + kept);
  } },
  { name: 'Finances: add, change, and delete a transaction', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    await finMore(page); // the rest of a new one is behind More details (quick add)
    // A planned payment fills in what is still empty.
    await page.selectOption('#finSheet label:has-text("Pays a planned payment") select', 'netflix');
    if ((await page.inputValue('#finSheet label:has-text("Paid to") input')) !== 'Netflix' || (await page.inputValue('#finSheet label:has-text("Amount") input')) !== '15.49' || (await page.inputValue('#finSheet label:has-text("Category") input')) !== 'Streaming and music') throw new Error('the planned payment did not fill the form: ' + (await page.inputValue('#finSheet label:has-text("Category") input')));
    await page.waitForSelector('#finSheet .formhead .fmark.logo', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let saved = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const nf = saved?.find((t) => t.payee === 'Netflix');
    if (!nf || nf.amount !== -15.49 || nf.account !== 'chk' || nf.payment !== 'netflix' || saved.length !== 8) throw new Error(`saved ${JSON.stringify(nf)}, ${saved?.length}`);
    // Costco changed to $90.
    await page.click('.fx-txday li:has-text("Costco") button');
    // The sheet open on Costco, its cursor put in its first field (a frame
    // after it opens), before the amount is typed: on a slow runner the 90
    // once went into the payee ("Costco90").
    await page.waitForSelector('#finSheet:not([hidden]) #finSheetTitle:text-is("Costco")', { timeout: 5000 });
    await page.waitForFunction(() => document.getElementById('finSheet')?.contains(document.activeElement), null, { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Amount") input', '90');
    if ((await page.inputValue('#finSheet label:has-text("Amount") input')) !== '90' || (await page.inputValue('#finSheet label:has-text("Paid to") input')) !== 'Costco') throw new Error('the amount was not typed into Amount alone');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    saved = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (saved.find((t) => t.id === 't7')?.amount !== -90) throw new Error(`Costco saved as ${JSON.stringify(saved.find((t) => t.id === 't7'))}`);
    // Shell deleted, asked twice.
    await page.click('.fx-txday li:has-text("Shell") button');
    await page.click('#finSheet button:text-is("Delete")');
    await page.click('#finSheet button:text-is("Click again to delete")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    saved = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (saved.some((t) => t.payee === 'Shell') || saved.length !== 7) throw new Error(`after delete: ${saved.map((t) => t.payee)}`);
    // A transfer needs the account it went into.
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.click('#finSheet .kindswap [role=radio]:text-is("Transfer")');
    await page.fill('#finSheet label:has-text("Amount") input', '100');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Pick the account it went into")', { timeout: 5000 });
  } },
  // Something else went in on the Mac meanwhile: one Save keeps both.
  { name: 'Finances: a transaction added on a phone goes in beside another device’s', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledgerConflict: true, ledgerElsewhere: { id: 'mac1', date: '2026-10-30', account: 'chk', amount: -12, payee: 'Hardware shop' } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot .fx-addsplit > button >> nth=0');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Bakery');
    await page.fill('#finSheet label:has-text("Amount") input', '7');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const names = await page.evaluate(() => window.__MOCK.ledger.transactions.slice(-3).map((t) => t.payee));
    if (!names.includes('Bakery') || !names.includes('Hardware shop')) throw new Error(`kept ${names}`);
    if (await page.isVisible('#error')) throw new Error('it still says it was changed elsewhere');
  } },
  { name: 'Finances: a transaction added on two devices is asked about, not counted twice', screen: 'finances', mock: { ledgerConflict: true, ledgerElsewhere: { id: 'mac1', date: new Date().toLocaleDateString('en-CA'), account: 'chk', amount: -7, payee: 'Bakery' } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    // The other device's day, not the clock's: a run past midnight made them two days, so two transactions.
    await page.fill('#finSheet input[type="date"]', await page.evaluate(() => window.__MOCK.ledgerElsewhere.date));
    await page.fill('#finSheet label:has-text("Paid to") input', 'Bakery');
    await page.fill('#finSheet label:has-text("Amount") input', '7');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#error:not([hidden]):has-text("changed on another device")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formerr:has-text("changed on another device")', { timeout: 5000 });
    if (!(await page.isVisible('#finSheet')) || (await page.inputValue('#finSheet label:has-text("Paid to") input')) !== 'Bakery') throw new Error('the form closed or lost what was typed');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  { name: 'The phone, view only: transactions with nothing to add or open', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco")', { timeout: 5000 });
    if (await page.$('.fx-txday li button, #finRoot .toolbar button, .fx-budgets .fx-actions button, .fx-transactions .fx-actions button')) throw new Error('a phone allowed only to look can add or open a transaction, or edit budgets or categories');
    // A budget only shows its transactions (the list filtered to it), and nothing is saved.
    await finTab(page, 'Budgets', { timeout: 5000 });
    if (await page.$('.fx-budgets button:text-is("Edit budgets")')) throw new Error('a phone allowed only to look can edit the budgets');
    await page.click('.fx-budgets li:has(.grow > strong:text-is("Food")) button');
    await page.waitForFunction(() => document.querySelector('.fx-txfilters select[aria-label="Category"]')?.value === 'Food', null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length || window.__MOCK.ledgerSaved?.length)) throw new Error('a phone allowed only to look saved something');
  } },
  { name: 'Finances: no transactions yet says how to add one', screen: 'finances', mock: { ledger: null }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions .fx-blank:has-text("No transactions yet")', { timeout: 5000 });
    // The page's own button adds one: not said twice.
    if (await page.locator('#finRoot button:text-is("Add a transaction"), #finRoot .fx-addsplit > button:has-text("Add a transaction")').count() !== 1) throw new Error('Add a transaction is not there once');
  } },
  // A filter whose last transaction is deleted lets go: its menu would say Every category over an empty list.
  { name: 'Finances: a transaction filter lets go when its last transaction goes', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Category"]', 'Gas');
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Shell") button');
    await page.click('#finSheet button:text-is("Delete")');
    await page.click('#finSheet button:text-is("Click again to delete")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-matches("^[0-9]+ transactions$")', { timeout: 5000 });
    if (await page.$('.fx-transactions :text("None match")')) throw new Error('filtered by a category with nothing in it');
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== '') throw new Error('the menu still has a pick');
  } },
  // A form is a narrow card in the middle, whole, whatever the window and the text size. In a browser it was as wide as the
  // window, and with larger text cut off at both sides (the owner's iPad, Dec 23).
  ...[['an iPad', 1210, 780, 1.2], ['a browser', 1440, 900, 1], ['a phone', 390, 844, 1], ['a phone, larger text', 390, 844, 1.2], ['the app', 1280, 800, 1]].map(([where, w, h, zoom]) => ({
    name: `Finances: the forms are a neat card, whole on ${where}`, screen: 'finances', ...(where === 'the app' ? {} : { phone: ['companion', 'finances', 'can-change'] }), run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', String(z)), zoom);
      const whole = async (what) => {
        await page.waitForSelector('#finSheet:not([hidden]) .finform', { timeout: 5000 });
        await page.waitForTimeout(250);
        const r = await page.evaluate(() => { const s = document.querySelector('#finSheet'), b = s.getBoundingClientRect(); return { l: b.left, r: innerWidth - b.right, t: b.top, b: innerHeight - b.bottom, w: b.width, over: s.scrollWidth - s.clientWidth }; });
        // On a phone it comes up from the bottom edge, as wide as the screen (Dec 24); anywhere else it is a card with room around it.
        const sits = w <= 700 ? Math.abs(r.l) <= 1 && Math.abs(r.r) <= 1 && Math.abs(r.b) <= 1 && r.t >= 8 : r.l >= 8 && r.r >= 8 && r.t >= 8 && r.b >= 8 && Math.abs(r.l - r.r) <= 2;
        if (!sits || r.over > 0) throw new Error(`${what}: not whole, in its place: ${JSON.stringify(r)}`);
        if (w > 700 && r.w > 520 * zoom) throw new Error(`${what}: ${Math.round(r.w)}px wide`);
        const row = await page.$eval('#finSheet label.field:has-text("Amount"), #finSheet label.field:has-text("Take-home")', (e) => { const a = e.getBoundingClientRect(), c = e.querySelector('.moneyfield').getBoundingClientRect(); return { h: a.height, beside: c.left - a.left }; });
        if (row.h > 62 * zoom || row.beside < 60) throw new Error(`${what}: a detail is not on one line: ${JSON.stringify(row)}`);
      };
      await finTab(page, 'Transactions', { timeout: 5000 });
      await page.click('.fx-transactions li:has-text("Costco") button, .fx-transactions :text("Costco")');
      await whole('a transaction');
      if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `form-${where.replace(/\W+/g, '-')}.png`) }); }
      await page.click('#finSheet .sheetx');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
      await finTab(page, 'Pay › Income');
      await page.click('.fx-person button[aria-label^="Edit"]');
      await whole('a paycheck');
    } })),
  // Any pop-up in a browser is the app's: centred, no wider than it needs, and whole with larger text.
  ...[[1210, 780, 1.2], [1440, 900, 1], [820, 1180, 1]].map(([w, h, zoom]) => ({ name: `The web page: a pop-up is centred and whole at ${w}px, text size ${zoom}`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', String(z)), zoom);
    await finAdd(page, 'Add an account', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden]) button.kindrow', { timeout: 5000 });
    await page.waitForTimeout(250);
    const r = await page.$eval('#finSheet', (e) => { const b = e.getBoundingClientRect(); return { l: b.left, r: innerWidth - b.right, b: innerHeight - b.bottom, w: b.width }; });
    if (r.l < 20 || Math.abs(r.l - r.r) > 2 || r.b < 8 || r.w > 722 * zoom) throw new Error(JSON.stringify(r));
  } })),
  // Escape by whichever name the browser gives it, ⌘. , the ✕, and a tap on the dimmed page; what was typed is asked about first.
  // Safari keeps layout containment on every query container, which stacks each on its own: the sheet was drawn under its own
  // dimmed screen there, and the tab bar over its buttons (the owner's iPhone, Dec 23). Chromium does the same once told to.
  ...[['finances', 'Finances', async (page) => { await page.click('#finRoot .toolbar .fx-primary', { timeout: 10000 }); return '#finSheet'; }],
    ['tidy', 'Library', async (page) => { await tidyTab(page, 'Movies'); await page.click('#tidy .tidytable .tidytr:has-text("Heat") [role=cell]:last-child', { timeout: 10000 }); return '#tidyItem'; }]].map(([screen, where, opens]) => ({ name: `The phone: a pop-up is in front of its dimmed screen and the tab bar, in Safari too, ${where}`, screen, phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 640 });
    await page.waitForTimeout(300);
    await page.evaluate(() => { for (const e of document.querySelectorAll('*')) if (getComputedStyle(e).containerType !== 'normal') e.style.contain = 'layout'; });
    const sheet = await opens(page);
    await page.waitForSelector(`${sheet}:not([hidden])`, { timeout: 5000 });
    await page.waitForTimeout(300);
    const found = await page.evaluate((q) => {
      const s = document.querySelector(q), r = s.getBoundingClientRect(), out = [];
      if (!s.matches(':popover-open')) out.push('not in the top layer');
      if (r.top < 0 || r.bottom > innerHeight || r.left < 0 || r.right > innerWidth) out.push(`it leaves the screen (${[r.left, r.top, r.right, r.bottom].map(Math.round)})`);
      for (const b of [...s.querySelectorAll('button')].filter((e) => e.checkVisibility())) {
        const c = b.getBoundingClientRect(), x = c.left + c.width / 2, y = c.top + c.height / 2;
        if (y > r.top && y < r.bottom && !s.contains(document.elementFromPoint(x, y))) out.push(`something is over ${b.textContent || b.getAttribute('aria-label')}`);
      }
      // Its own colours, not the browser's for a popover, whose border and margin would keep it off the screen's edges
      // (every pop-up on a phone reaches both, Dec 24).
      const c = getComputedStyle(s);
      if (c.color !== getComputedStyle(document.body).color) out.push(`its text is ${c.color}`);
      if (c.borderTopWidth !== '0px' || c.marginTop !== '0px') out.push(`its edge is ${c.borderTopWidth}, its margin ${c.marginTop}`);
      if (Math.round(r.left) !== 0 || Math.round(r.right) !== innerWidth || Math.round(r.bottom) !== innerHeight) out.push(`it stops short of an edge (${[r.left, r.right, r.bottom].map(Math.round)} of ${innerWidth}x${innerHeight})`);
      return out;
    }, sheet);
    if (found.length) throw new Error(found.join('; '));
    // The dimmed screen is behind it: as bright with it as without.
    const at = await page.locator(sheet).boundingBox();
    const shot = async () => (await page.screenshot({ animations: 'disabled', caret: 'hide', clip: { x: at.x + 20, y: at.y + 20, width: at.width - 40, height: at.height - 40 } })).toString('base64');
    // As it settles: a logo still coming in is not the dimmed screen.
    let lit = await shot();
    for (let i = 0; i < 10; i++) { await page.waitForTimeout(100); const next = await shot(); if (next === lit) break; lit = next; }
    await page.addStyleTag({ content: 'html.sheet-open body::after { display:none !important; }' });
    // Dimming darkens nearly every pixel; the browser drawing it again may round one by a shade (Dec 23: 1 of 109,536, by 1).
    const dimmed = await page.evaluate(async (shots) => {
      const [a, b] = await Promise.all(shots.map(async (s) => {
        const img = await createImageBitmap(new Blob([Uint8Array.from(atob(s), (c) => c.charCodeAt(0))], { type: 'image/png' }));
        const c = new OffscreenCanvas(img.width, img.height).getContext('2d'); c.drawImage(img, 0, 0);
        return c.getImageData(0, 0, img.width, img.height).data;
      }));
      let off = 0;
      for (let i = 0; i < a.length; i += 4) if ([0, 1, 2].some((k) => Math.abs(a[i + k] - b[i + k]) > 1)) off++;
      return a.length === b.length ? off : -1;
    }, [lit, await shot()]);
    if (dimmed) throw new Error(`the dimmed screen is over it: ${dimmed} pixels change`);
    await page.keyboard.press('Escape');
    await page.waitForSelector(sheet, { state: 'hidden', timeout: 3000 });
    if (await page.$(`${sheet}:popover-open`)) throw new Error('closed, it stays in the top layer');
  } })),
  { name: 'Finances: a form closes by Escape as an iPad says it, by ✕, and by a tap outside', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await finTab(page, 'Transactions', { timeout: 5000 });
    const open = async () => { await page.click('.fx-transactions :text("Costco")'); await page.waitForSelector('#finSheet:not([hidden]) .finform', { timeout: 5000 }); };
    const gone = (how) => page.waitForSelector('#finSheet', { state: 'hidden', timeout: 3000 }).catch(() => { throw new Error(`${how} did not close it`); });
    const key = (init) => page.evaluate((k) => { document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...k })); }, init);
    await open(); if (!(await page.evaluate(() => document.activeElement.matches('#finSheet input')))) throw new Error('the first field is not focused'); await key({ key: 'UIKeyInputEscape' }); await gone('Escape in a field on an iPad');
    await open(); await key({ key: '.', metaKey: true }); await gone('⌘.');
    await open(); await page.keyboard.press('Escape'); await gone('Escape');
    await open(); await page.evaluate(() => document.activeElement.blur()); await page.keyboard.press('Escape'); await gone('Escape with nothing focused');
    // A full stop typed is a full stop.
    await open(); await page.keyboard.press('.'); if (await page.isHidden('#finSheet')) throw new Error('a full stop closed it');
    // Typed in: ✕ asks once, then drops it.
    await page.click('#finSheet .sheetx'); await page.waitForSelector('#finSheet .formerr:has-text("Nothing here is saved")', { timeout: 3000 });
    await page.click('#finSheet .sheetx'); await gone('✕');
    const touch = (moved) => page.evaluate((dy) => {
      const at = (y) => new Touch({ identifier: 1, target: document.body, clientX: 20, clientY: y });
      document.body.dispatchEvent(new TouchEvent('touchstart', { bubbles: true, cancelable: true, touches: [at(400)], changedTouches: [at(400)] }));
      return !document.body.dispatchEvent(new TouchEvent('touchend', { bubbles: true, cancelable: true, touches: [], changedTouches: [at(400 + dy)] }));
    }, moved);
    await open(); await touch(60); if (await page.isHidden('#finSheet')) throw new Error('a swipe outside closed it');
    if (!(await touch(0))) throw new Error('the tap goes on to what is under it'); await gone('a tap outside');
    if (await page.evaluate(() => window.__MOCK.ledgerSaved?.length)) throw new Error('closing it saved something');
  } },
  { name: 'A folding phone: opened, turned and closed mid-form, a new transaction keeps what was typed', screen: 'finances', mock: { ledger: ledgerMonths }, phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 382, height: 580 });
    await finTab(page, 'Transactions', { timeout: 5000 });
    // The day whole beside its buttons, on the narrowest of them.
    const cut = await page.$$eval('.fx-reclist .fx-recname .muted', (l) => l.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
    if (cut.length) throw new Error('a day cut short: ' + cut.join('; '));
    await page.locator('#finances button:has-text("Add")').filter({ visible: true }).first().click();
    await page.fill('.finform .formgrid label:first-child input', 'Corner cafe');
    await page.fill('.finform .moneyfield input', '12.50');
    for (const [width, height] of [[669, 867], [951, 585], [594, 368], [382, 580]]) {
      await page.setViewportSize({ width, height }); await page.waitForTimeout(350);
      const m = await page.evaluate(() => {
        const form = document.querySelector('.finform'), money = form?.querySelector('.moneyfield input'), save = form?.querySelector('.finactions .primary')?.getBoundingClientRect();
        const r = money?.getBoundingClientRect(), hit = r && document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
        return { typed: [form?.querySelector('.formgrid label:first-child input')?.value, money?.value].join(' '), save: !!save && save.bottom <= innerHeight && save.right <= innerWidth, amount: hit === money };
      });
      if (m.typed !== 'Corner cafe 12.50' || !m.save || !m.amount) throw new Error(`${width}×${height}: ${JSON.stringify(m)}`);
    }
    // Its keyboard up (Safari 27.3 shrinks the page): Save above it, the box being typed in in view.
    await page.focus('.finform .moneyfield input');
    await page.setViewportSize({ width: 382, height: 300 }); await page.waitForTimeout(200);
    const up = await page.evaluate(() => { document.activeElement.scrollIntoView({ block: 'nearest' }); const box = document.activeElement.getBoundingClientRect(), save = document.querySelector('.finform .finactions .primary').getBoundingClientRect(); return { box: [box.top, box.bottom].map(Math.round), save: [save.top, save.bottom].map(Math.round), room: innerHeight }; });
    if (up.save[1] > up.room || up.box[0] < 0 || up.box[1] > up.save[0]) throw new Error('with the keyboard up: ' + JSON.stringify(up));
  } },
];
