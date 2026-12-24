// Finances' smokes: what an import brings, reviewed: taking or fixing a row, Always do this, renames, links to the plan.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { ledger, moneyIn } from '../fixtures/finances.mjs';
import { finTab } from '../fixtures/steps-finances.mjs';

export const financesReviewSmokes = [
  // A payee linked to a payment before links again, its name saying nothing of it: the HOA, paid as Sunset Palms in
  // September and linked, comes in October ten days early and $5 off. A large amount to the cent links within two weeks
  // (a $412.00 car payment from a lender named nothing like it, eight days off); a small one only within a few days.
  { name: 'Finances: an import links a payee it has linked before, and a large amount to the cent', screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'h0', date: '2026-09-28', account: 'chk', amount: -310, payee: 'Sunset Palms Eas Sunset Pal', payment: 'hoa' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'DEBIT,10/18/2026,"SUNSET PALMS EAS SUNSET PAL FT446739428 WEB ID: 2HOA",-305.00,ACH_DEBIT,1000.00,,\n'
      + 'DEBIT,10/07/2026,"WESTLAKE FIN SVC PMT WEB ID: 77",-412.00,ACH_DEBIT,700.00,,\n'
      + 'DEBIT,10/12/2026,"ACME STREAM 555",-15.49,DEBIT_CARD,600.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has-text("Sunset") :text("Looks like HOA")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:has-text("Westlake") :text("Looks like Car payment")', { timeout: 5000 });
    // Netflix's $15.49 nine days from its day, by a name saying nothing of it: too small to link by the cents alone that far off.
    if (await page.$('#finSheet .importlist li:has-text("Acme") :text("Looks like")')) throw new Error('a small amount linked far from its day');
  } },
  // What needs a look most is first: a charge well over its payee's usual (said), then one with no category; Edit splits it.
  { name: 'Finances: To review starts with a large charge, then the uncategorized, and Edit opens one', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    ...['07', '08', '09'].map((m) => ({ id: 'v' + m, date: `2026-${m}-11`, account: 'chk', amount: -100, payee: 'Verizon', category: 'Utilities' })),
    { id: 'plain', date: '2026-10-30', account: 'chk', amount: -12, payee: 'Costco', category: 'Groceries', review: true },
    { id: 'bare', date: '2026-10-29', account: 'chk', amount: -20, payee: 'Sam Lee', review: true },
    { id: 'big', date: '2026-10-28', account: 'chk', amount: -260, payee: 'Verizon', category: 'Utilities', review: true }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-review h2:text-is("3 to review")', { timeout: 5000 });
    const order = await page.$$eval('.fx-review li .grow > strong', (xs) => xs.map((x) => x.textContent));
    if (order.join() !== 'Verizon,Sam Lee,Costco') throw new Error('the order: ' + order);
    const usual = await page.$$eval('.fx-review li .warn', (xs) => xs.map((x) => x.textContent));
    if (usual.join() !== 'Usually $100.00') throw new Error('what is usual: ' + usual);
    await page.click('.fx-review button[aria-label^="Edit Verizon"]');
    await page.waitForSelector('#finSheet button:text-is("Split it")', { timeout: 5000 });
  } },
  // What a bank's file brings in waits under To review (F11): ✓ takes its category, another picked from its tag fixes it (the
  // row stays, done), and Always ticked in the tag's menu makes a Rule; one typed in by hand never waits.
  { name: 'Finances: what a bank\'s file brings in waits to be reviewed, one click takes or fixes it, Always makes a rule', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    if (await page.locator('.fx-review').count()) throw new Error('To review shows before anything was brought in');
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/29/2026,STARBUCKS STORE 123,-6.45\n10/29/2026,JAMIE LEE,-12.30\n10/30/2026,STARBUCKS STORE 123,-4.10\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const fresh = txs.filter((t) => !t.id);
    if (fresh.length !== 3 || !fresh.every((t) => t.review) || txs.some((t) => t.id && t.review)) throw new Error(`brought in ${JSON.stringify(txs)}`);
    await page.waitForSelector('.fx-review h2:text-is("3 to review")', { timeout: 5000 });
    // The old controls are gone: no list box, no OK, no Always button beside the row.
    if (await page.locator('.fx-review select, .fx-review button:text-is("OK"), .fx-review button:text-is("Always for this payee")').count()) throw new Error('To review still has its list box, OK or Always button');
    // ✓: its guess taken, and it no longer waits.
    const sb = '.fx-review li:has-text("Starbucks"):has-text("Today")';
    if ((await page.locator(sb + ' .fx-cattagbtn').textContent()).replace('▾', '') !== 'Eating out') throw new Error('Starbucks does not come in as Eating out');
    await page.click(sb + ' .fx-reviewok');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2, null, { timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const ok = txs.find((t) => t.payee === 'Starbucks' && t.date === '2026-10-30');
    if (!ok || ok.review || ok.category !== 'Eating out') throw new Error(`OK saved ${JSON.stringify(ok || txs.slice(-4))}`);
    await page.waitForSelector(sb, { state: 'detached', timeout: 5000 });
    await page.waitForSelector('.fx-review h2:text-is("2 to review")', { timeout: 5000 });
    // Another category picked from its tag: fixed and taken at once; the row stays, done.
    const cb = '.fx-review li:has-text("Jamie Lee")';
    await page.waitForSelector(cb + ' .fx-cattagbtn.fx-catnone:text("Pick a category")', { timeout: 5000 });
    await page.click(cb + ' .fx-cattagbtn');
    await page.waitForSelector('.fx-catmenu .fx-catsearch:focus', { timeout: 5000 });
    await page.click('.fx-catmenu .fx-catopt:text-is("Eating out")');
    await page.waitForSelector('.fx-catmenu', { state: 'detached', timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 3, null, { timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const fixed = txs.find((t) => t.amount === -12.3);
    if (!fixed || fixed.payee !== 'Jamie Lee' || fixed.review || fixed.category !== 'Eating out') throw new Error(`a fix saved ${JSON.stringify(fixed)}`);
    await page.waitForSelector(cb + ' .fx-reviewed', { timeout: 5000 });
    if (await page.locator(cb + ' .fx-reviewok').count()) throw new Error('a fixed row still offers ✓');
    await page.waitForSelector('.fx-review h2:text-is("1 to review")', { timeout: 5000 });
    // Always for the payee, ticked in its tag's menu: a Rule kept in the plan.
    await page.click(cb + ' .fx-cattagbtn');
    await page.check('.fx-catmenu .fx-catalways input');
    await page.click('.fx-catmenu .fx-catopt:text-is("Eating out")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const rules = await page.evaluate(() => window.__MOCK.financesSaved[0].rules);
    if (JSON.stringify(rules) !== JSON.stringify([{ match: 'Jamie Lee', category: 'Eating out' }])) throw new Error(`rules ${JSON.stringify(rules)}`);
    // The last one through its form: saved, it is looked over.
    await page.click('.fx-txday li:has-text("Starbucks"):has-text("6.45") .rowopen');
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.click('#finSheet button[type=submit]');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review)) throw new Error(`saved through its form, still waits ${JSON.stringify(txs.filter((t) => t.review))}`);
    // One typed in by hand never waits. Typed straight away, on a machine whose next frame comes late, every key goes into
    // the sheet: none to the Starbucks row the last sheet closed back to (a space there opened it over this one).
    await page.evaluate(() => { const raf = window.requestAnimationFrame; window.__raf = raf; window.requestAnimationFrame = (f) => setTimeout(() => raf(f), 300); });
    await page.keyboard.press('n');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    if (!(await page.evaluate(() => document.activeElement?.closest('#finSheet label.field')?.textContent.startsWith('Paid to')))) throw new Error('the sheet shows without Paid to taking the keys');
    await page.keyboard.type('Corner Bakery');
    await page.keyboard.press('Tab');
    await page.keyboard.type('7.25');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.evaluate(() => { window.requestAnimationFrame = window.__raf; });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review) || !txs.some((t) => t.amount === -7.25 && t.payee === 'Corner Bakery')) throw new Error(`typed ${JSON.stringify(txs.at(-1))}`);
  } },
  // Chase's checking CSV: Details (CREDIT or DEBIT) comes before Description, the payee, and each row ends in an empty cell.
  // A Chase file's bills by their company's name (FPL, Mazda, Apple Cash), a card paid off moving to that card, and a bill
  // whose name says nothing (FPL paying Electric, the HOA's own wording paying HOA) paying the planned one of its amount to
  // the cent; the list leaves the bank's wording out (it stays in the note).
  { name: 'Finances: bills come in by their company, a card payment moves to its card, and an amount to the cent pays its bill', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'DEBIT,10/18/2026,"FPL DIRECT DEBIT ELEC PYMT PPD ID: 3590247775",-140.00,ACH_DEBIT,1000.00,,\n'
      + 'DEBIT,10/19/2026,"AMERICAN EXPRESS ACH PMT M8056 WEB ID: 2005032111",-300.00,ACH_DEBIT,700.00,,\n'
      + 'DEBIT,10/15/2026,"MAZDA FINANCIAL WEB NZTZP5VXA0Y1UPE WEB ID: 1111111111",-399.00,ACH_DEBIT,301.00,,\n'
      + 'DEBIT,10/28/2026,"SUNSET PALMS EAS SUNSET PAL FT446739428 WEB ID: 2HOA",-310.00,ACH_DEBIT,0.00,,\n'
      + 'CREDIT,10/26/2026,"APPLE CASH BANK XFER JANE Q DOE WEB ID: 6192912998",107.00,ACH_CREDIT,107.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("5 to bring in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:has-text("American Express"):has-text("moves to Amex Gold")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 5")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).filter((t) => t.date >= '2026-10-15' && (t.note || '').length > 20);
    const by = (p) => txs.find((t) => t.payee === p);
    const fpl = by('FPL'), amex = by('American Express'), mazda = by('Mazda'), hoa = by('Sunset Palms Eas Sunset Pal'), cash = by('Apple Cash');
    if (!fpl || fpl.payment !== 'electric' || fpl.category !== 'Electric' || !/FPL DIRECT DEBIT/.test(fpl.note)) throw new Error(`FPL ${JSON.stringify(fpl)}`);
    if (!amex || amex.to !== 'amex' || amex.category) throw new Error(`American Express ${JSON.stringify(amex)}`);
    // A car's make pays the plan's car payment by what it is (#508), $399 about its planned $412.
    if (!mazda || mazda.payment !== 'carpay') throw new Error(`Mazda ${JSON.stringify(mazda)}`);
    if (!hoa || hoa.payment !== 'hoa') throw new Error(`HOA ${JSON.stringify(hoa)}`);
    if (!cash || cash.amount !== 107) throw new Error(`Apple Cash ${JSON.stringify(cash)}`);
    // The list shows the clean name, not the bank's wording.
    const row = page.locator('.fx-txday li:has-text("FPL")').first();
    await row.waitFor({ timeout: 5000 });
    if (/PPD ID|3590247775/.test(await row.innerText())) throw new Error('the bank wording is shown in the list');
  } },
  // Bank of America's checking file opens with its balances, then the header: its rows come in, at their real amounts
  // (one written 12.30- is money out), and nothing of the summary or the beginning balance does.
  { name: 'Finances: a Bank of America file brings in its rows under its summary, and 12.30- is money out', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Description,,Summary Amt.\nBeginning balance as of 10/01/2026,,"1,234.56"\nTotal credits,,"100.00"\nTotal debits,,"-56.08"\nEnding balance as of 10/31/2026,,"1,278.48"\n\n'
      + 'Date,Description,Amount,Running Bal.\n10/01/2026,Beginning balance as of 10/01/2026,,"1,234.56"\n'
      + '10/27/2026,"CORNER BAKERY CAFE","-43.78","1,190.78"\n10/28/2026,"TRADER JOES #552",12.30-,"1,178.48"\n10/29/2026,"ZELLE FROM SAM","100.00","1,278.48"\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'stmt.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.click('#finSheet button:text-is("Bring in 3")', { timeout: 5000 });
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const fresh = (await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions)).filter((t) => t.review);
    const got = fresh.map((t) => `${t.date} ${t.amount}`).sort().join(', ');
    if (got !== '2026-10-27 -43.78, 2026-10-28 -12.3, 2026-10-29 100') throw new Error(`brought in ${got}`);
    if (fresh.some((t) => /balance|total/i.test(`${t.payee} ${t.note}`))) throw new Error(`the summary came in ${JSON.stringify(fresh)}`);
  } },
  // Wells Fargo's checking file has no header: every row comes in, its first too, with no column picked by hand.
  { name: 'Finances: a Wells Fargo file with no header brings in every row, its first too', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = '"10/27/2026","-43.78","*","","CORNER BAKERY CAFE"\n"10/28/2026","-12.30","*","","TRADER JOES #552"\n"10/29/2026","100.00","*","","ZELLE FROM SAM"\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Checking1.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.click('#finSheet button:text-is("Bring in 3")', { timeout: 5000 });
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const fresh = (await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions)).filter((t) => t.review);
    const got = fresh.map((t) => `${t.date} ${t.amount}`).sort().join(', ');
    if (got !== '2026-10-27 -43.78, 2026-10-28 -12.3, 2026-10-29 100') throw new Error(`brought in ${got}`);
  } },
  // A file brought in again later the same day: the coffee in already is skipped, and the second one bought since, at the
  // same shop and amount, comes in beside it.
  { name: 'Finances: the same file later in the day brings in a second coffee like the first', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 's1', date: '2026-10-29', account: 'chk', amount: -4.1, payee: 'Starbucks', category: 'Eating out', note: 'STARBUCKS STORE 123' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/29/2026,STARBUCKS STORE 123,-4.10\n10/29/2026,STARBUCKS STORE 123,-4.10\n10/29/2026,CORNER BAKERY CAFE,-12.30\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("1 already in, skipped")', { timeout: 5000 });
    if (await page.locator('#finSheet .formsub:has-text("2 already in")').count()) throw new Error('both coffees taken for the one in');
    await page.click('#finSheet button:text-is("Bring in 2")', { timeout: 5000 });
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const coffees = txs.filter((t) => t.payee === 'Starbucks' && t.date === '2026-10-29' && t.amount === -4.1);
    if (coffees.length !== 2 || !txs.some((t) => t.amount === -12.3)) throw new Error(`kept ${JSON.stringify(txs)}`);
  } },
  // A bill paid by what the payee is, its name saying nothing of it: FPL pays Electric though $157.06 is a tenth and more over
  // the planned $140 (a utility changes each time), and a car's make pays the car payment (Mazda, the plan's car payment
  // set up as a Toyota, about its amount); a grocer pays no spending envelope however close its amount.
  { name: 'Finances: an electric company pays the Electric bill, and a car make the car payment, by what they are', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'DEBIT,10/18/2026,"FPL DIRECT DEBIT ELEC PYMT PPD ID: 3590247775",-157.06,ACH_DEBIT,1000.00,,\n'
      + 'DEBIT,10/16/2026,"MAZDA FINANCIAL WEB NZTZP5VXA0Y1UPE WEB ID: 2953775816",-405.00,ACH_DEBIT,600.00,,\n'
      + 'DEBIT,10/31/2026,"COSTCO WHSE #1234",-198.00,DEBIT_CARD,400.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has-text("FPL") :text("Looks like Electric")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:has-text("Mazda") :text("Looks like Car payment")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const by = (p) => txs.find((t) => t.payee === p);
    if (by('FPL')?.payment !== 'electric' || by('Mazda')?.payment !== 'carpay' || by('Costco')?.payment) throw new Error(`linked ${JSON.stringify(txs.slice(-3))}`);
  } },
  // Rules: a transaction renamed to the start of its name (Pine Pest Control 80 to Pine Pest
  // Control) and given a category, with Always ticked, makes a rule for every name starting so: the ones already in
  // take the name and the category (one picked before too), and the next import of another branch comes in so. The
  // Rules sheet lists it; its category changed there is kept; Remove takes it away.
  { name: 'Finances: Always do this for a payee, and the next import does it', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'p1', date: '2026-10-20', account: 'chk', amount: -50, payee: 'Pine Pest Control 80' },
    { id: 'p2', date: '2026-09-20', account: 'chk', amount: -50, payee: 'Pine Pest Control 81', category: 'Other' },
    { id: 'p3', date: '2026-08-20', account: 'chk', amount: -50, payee: 'Pine Pest Control 112' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Pine Pest Control 80") button >> nth=0');
    await page.locator('#finSheet label.field').filter({ hasText: /^Paid to/ }).locator('input').fill('Pine Pest Control');
    await page.locator('#finSheet label.field').filter({ hasText: /^Category/ }).locator('input').fill('Repairs');
    await page.click('#finSheet label:has-text("Do this every time") input');
    if ((await page.getAttribute('#finSheet .ruleopts [role=radio]:text-is("Starting with")', 'aria-checked')) !== 'true') throw new Error('not starts-with by default');
    if ((await page.inputValue('#finSheet input[aria-label="Names starting with"]')) !== 'Pine Pest Control') throw new Error('the start');
    if (!(await page.isChecked('#finSheet label:has-text("Also change the 2 already in") input'))) throw new Error('not applied to those already in');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const rules = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.rules);
    if (JSON.stringify(rules) !== JSON.stringify([{ match: 'Pine Pest Control', prefix: true, payee: 'Pine Pest Control', category: 'Repairs' }])) throw new Error(`rules ${JSON.stringify(rules)}`);
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.filter((t) => t.payee === 'Pine Pest Control' && t.category === 'Repairs').length !== 3) throw new Error(`those already in ${JSON.stringify(txs)}`);
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n11/20/2026,PINE PEST CONTROL 205  TUCSON   AZ,-50.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has(strong:text-is("Pine Pest Control")) small:has-text(" · Repairs")', { timeout: 5000 });
    // Cancel with a file picked asks once more (nothing is saved yet): pressed again, the sheet closes.
    await page.click('#finSheet button:text-is("Cancel")');
    if (await page.isVisible('#finSheet .formerr:has-text("Cancel again")')) await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Rules (1)")', { timeout: 5000 });
    await page.click('#finSheet .rulerow[aria-label="Rule for Pine Pest Control"]');
    await page.fill('#finSheet .rulelist input[aria-label="Category for Pine Pest Control"]', 'Home');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.rules?.[0]?.category)) !== 'Home') throw new Error('the category changed in the Rules sheet was not kept');
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Rules (1)")', { timeout: 5000 });
    await page.click('#finSheet .rulerow[aria-label="Rule for Pine Pest Control"]');
    await page.click('#finSheet .rulelist li button:text-is("Remove")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => (window.__MOCK.financesSaved?.at(-1)?.rules || []).length)) !== 0) throw new Error('Remove was not kept');
  } },
  // A rule for some amounts, on one account, with a tag: added in the Rules sheet, it says how many already in it would
  // change, changes those alone, and Undo puts them back. One made from a transaction can be for its amount only.
  { name: 'Finances: a rule for some amounts and one account changes those already in, with Undo', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'g1', date: '2026-10-20', account: 'chk', amount: -45, payee: 'Costco', category: 'Groceries' },
    { id: 'g2', date: '2026-10-21', account: 'chk', amount: -52.10, payee: 'Costco', category: 'Groceries', tags: ['trip'] },
    { id: 'g3', date: '2026-10-22', account: 'chk', amount: -180, payee: 'Costco', category: 'Groceries' },
    { id: 'g4', date: '2026-10-23', account: 'amex', amount: -45, payee: 'Costco', category: 'Groceries' },
  ] } }, run: async (page) => {
    const manage = async (item) => { await page.click('.fx-transactions button:has-text("Manage")'); await page.click(`.fx-transactions [role=menuitem]:text-is("${item}")`, { timeout: 5000 }); };
    const field = (name) => page.locator('#finSheet .ruleedit label.field').filter({ hasText: new RegExp('^' + name) }).locator('input, select');
    await finTab(page, 'Transactions', { timeout: 5000 });
    await manage('Rules');
    await page.click('#finSheet button:text-is("Add a rule")');
    await field('Payee').fill('Costco');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("does nothing")', { timeout: 5000 });
    await field('Amount from').fill('30'); await field('Amount to').fill('60');
    if (await page.locator('#finSheet .formerr').count()) throw new Error('what was wrong still shows once it is changed');
    await field('Account').selectOption('chk');
    await field('Category').fill('Gas'); await field('Add a tag').fill('Car');
    await page.click('#finSheet .ruleedit label:has-text("Change the 2 already in") input', { timeout: 5000 });
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('#finSheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `rule-edit-${await page.evaluate(() => document.documentElement.dataset.theme || 'light')}.png`) }); }
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.rules?.length || JSON.stringify(plan.narrowRules) !== JSON.stringify([{ match: 'Costco', category: 'Gas', min: 30, max: 60, account: 'chk', tag: 'car' }])) throw new Error(`kept ${JSON.stringify([plan.rules, plan.narrowRules])}`);
    const said = () => page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.map((t) => `${t.id} ${t.category} ${(t.tags || []).join('+')}`).join(', '));
    if ((await said()) !== 'g1 Gas car, g2 Gas trip+car, g3 Groceries , g4 Groceries ') throw new Error('changed: ' + await said());
    await page.click('#undoNote button:text-is("Undo")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2, null, { timeout: 5000 });
    if ((await said()) !== 'g1 Groceries , g2 Groceries trip, g3 Groceries , g4 Groceries ') throw new Error('put back: ' + await said());
    await page.click('.fx-txday li:has-text("180.00") button >> nth=0');
    await page.locator('#finSheet label.field').filter({ hasText: /^Category/ }).locator('input').fill('Electronics');
    await page.click('#finSheet label:has-text("Do this every time") input');
    await page.click('#finSheet .ruleopts [role=radio]:text-is("A range")');
    await page.fill('#finSheet input[aria-label="The least it is for"]', '150');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const made = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).narrowRules);
    if (made?.length !== 2 || JSON.stringify(made[1]) !== JSON.stringify({ match: 'Costco', min: 150, max: 180, category: 'Electronics' })) throw new Error(`made ${JSON.stringify(made)}`);
    if ((await said()) !== 'g1 Groceries , g2 Groceries trip, g3 Electronics , g4 Groceries ') throw new Error('from the transaction: ' + await said());
    await manage('Rules (2)');
    if (process.env.SMOKE_SHOTS) await page.locator('#finSheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `rules-${await page.evaluate(() => document.documentElement.dataset.theme || 'light')}.png`) });
    if (!(await page.locator('#finSheet .rulerow:has-text("$30.00 to $60.00")').count())) throw new Error('the list does not say when a rule is for');
  } },
  // The rule's boxes are the form's own: the brand's short name filled in from the bank's long one, nothing to switch on
  // before a box takes a click, every one big enough to land on, and none under the ✕.
  { name: 'Finances: a rule made in a transaction starts with the short name, its boxes there to click', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: { rev: 'r1', transactions: [
    { id: 'm1', date: '2026-10-20', account: 'chk', amount: -64.25, payee: 'Macys Springfield Mall 12' },
    { id: 'm2', date: '2026-09-20', account: 'chk', amount: -20, payee: 'Macys Riverside 4' },
  ] } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 });
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("64.25") button >> nth=0');
    await page.locator('#finSheet label.field').filter({ hasText: /^Paid to/ }).locator('input').fill('Macy\'s');
    await page.click('#finSheet label:has-text("Do this every time") input');
    if ((await page.inputValue('#finSheet input[aria-label="Names starting with"]')) !== 'Macys') throw new Error('not the short name');
    if (await page.locator('#finSheet .ruleopts input:disabled').count()) throw new Error('a box that takes no click');
    if (await page.locator('#finSheet .ruleopts input[type=radio], #finSheet .rulesize').count()) throw new Error('the old choices are still there');
    if (await page.locator('#finSheet input[aria-label="The least it is for"]').count()) throw new Error('amounts before a range is picked');
    await page.click('#finSheet .ruleopts [role=radio]:text-is("A range")');
    for (const l of ['Names starting with', 'The least it is for', 'The most it is for']) {
      const box = page.locator(`#finSheet input[aria-label="${l}"]`), at = await box.boundingBox();
      if (at.height < 34) throw new Error(`${l} is ${at.height} tall`);
      // By its edge, as a pointer lands: it takes the typing.
      await page.mouse.click(at.x + 4, at.y + at.height - 3);
      if (!(await box.evaluate((e) => e === document.activeElement))) throw new Error(`${l} missed a click by its edge`);
    }
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `rule-form-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) }); }
    await page.click('#finSheet .ruleopts [role=radio]:text-is("Any")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const rules = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.rules);
    if (rules?.length !== 1 || rules[0].match !== 'Macys' || !rules[0].prefix || rules[0].min) throw new Error(`rules ${JSON.stringify(rules)}`);
  } },
  // Only that name: a category given with Always, the name kept, is a rule for that name alone; a name that only starts
  // the same (Corner Cafe Downtown) is left as it was.
  { name: 'Finances: Always do this for only that name leaves a name starting the same alone', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'c1', date: '2026-10-20', account: 'chk', amount: -12, payee: 'Corner Cafe' },
    { id: 'c2', date: '2026-10-21', account: 'chk', amount: -9, payee: 'Corner Cafe Downtown' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has(strong:text-is("Corner Cafe")) button >> nth=0');
    await page.locator('#finSheet label.field').filter({ hasText: /^Category/ }).locator('input').fill('Eating out');
    await page.click('#finSheet label:has-text("Do this every time") input');
    if ((await page.getAttribute('#finSheet .ruleopts [role=radio]:text-is("Only this one")', 'aria-checked')) !== 'true') throw new Error('not only by default');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const rules = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.rules);
    if (JSON.stringify(rules) !== JSON.stringify([{ match: 'Corner Cafe', category: 'Eating out' }])) throw new Error(`rules ${JSON.stringify(rules)}`);
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.find((t) => t.id === 'c2')?.category) throw new Error('a name starting the same was changed');
  } },
  // A payee renamed by hand renames the others by its old name (unless unticked), and the next import of that wording comes in by the new one.
  { name: 'Finances: a payee renamed renames its other transactions, and the next import comes in by that name', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'h1', date: '2026-09-28', account: 'chk', amount: -310, payee: 'Sunset Palms Eas Sunset Pal', note: 'SUNSET PALMS EAS SUNSET PAL FT446739428 WEB ID: 2HOA' },
    { id: 'h2', date: '2026-10-28', account: 'chk', amount: -310, payee: 'Sunset Palms Eas Sunset Pal', note: 'SUNSET PALMS EAS SUNSET PAL FT446739999 WEB ID: 2HOA' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Sunset Palms") button >> nth=0');
    const box = page.locator('#finSheet label.field').filter({ hasText: /^Paid to/ }).locator('input');
    await box.fill('HOA');
    await page.waitForSelector('#finSheet .renameall:has-text("Rename the other transaction from “Sunset Palms Eas Sunset Pal” too")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.filter((t) => t.payee === 'HOA').length !== 2) throw new Error(`renamed ${JSON.stringify(txs)}`);
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\nDEBIT,10/29/2026,"SUNSET PALMS EAS SUNSET PAL FT447000001 WEB ID: 2HOA",-310.00,ACH_DEBIT,0.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has-text("HOA")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 1")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.filter((t) => t.payee === 'HOA').length !== 3) throw new Error(`after import ${JSON.stringify(txs)}`);
  } },
  // A row that plainly pays a planned payment (its name or brand, its amount give or take a tenth, near one of its days) is
  // linked to it, so the plan does not take it out again; the preview says so, and the link can be taken off there.
  { name: 'Finances: an imported bill paid early is linked to its planned payment, and can be unlinked', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/29/2026,NETFLIX.COM,-15.49\n10/29/2026,PELOTON INTERACTIVE,-60.00\n10/28/2026,ELECTRIC COMPANY,-150.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("3 to bring in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:has(strong:text-is("Netflix")) .importlink:has-text("Looks like Netflix, planned $15.49")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:has(strong:text-is("Electric Company")) .importlink:has-text("Looks like Electric, planned $140.00")', { timeout: 5000 });
    // $60 is too far from Peloton's $44 to be it.
    if (await page.$('#finSheet .importlist li:has(strong:text-is("Peloton Interactive")) .importlink')) throw new Error('a charge a third over Peloton\'s is linked to it');
    if (!(await page.isVisible('#finSheet .importnote'))) throw new Error('the preview does not say what a link does');
    await page.selectOption('#finSheet .importlist li:has(strong:text-is("Electric Company")) select', '');
    await page.waitForSelector('#finSheet .importlist li:has(strong:text-is("Electric Company")) .importlink:has-text("Not a planned payment")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.slice(-3).map((t) => `${t.payee}|${t.payment || ''}`));
    if (txs.join() !== 'Netflix|netflix,Peloton Interactive|,Electric Company|') throw new Error(`saved ${txs}`);
  } },
  // Money in from someone, in a bank's file by their name, is linked to what they send as planned.
  { name: 'Finances: an imported transfer from someone is linked to the money they send', screen: 'finances', mock: { finances: moneyIn }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/30/2026,ZELLE FROM SAM,900.00\n10/30/2026,ZELLE FROM PAT,900.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has(strong:text-is("Zelle from Sam")) .importlink:has-text("Looks like Mortgage share, planned $900.00")', { timeout: 5000 });
    if (await page.$('#finSheet .importlist li:has(strong:text-is("Zelle from Pat")) .importlink')) throw new Error('money from someone else is linked to what Sam sends');
    await page.click('#finSheet button:text-is("Bring in 2")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.slice(-2).map((t) => `${t.payee}|${t.payment || ''}`));
    if (txs.join() !== 'Zelle from Sam|share,Zelle from Pat|') throw new Error(`saved ${txs}`);
  } },
  // A minus on checking and the same plus on savings a day later look like one transfer: Join makes them one, its arriving
  // half's bank ID kept, so the savings statement brought in again skips it. Not one transfer keeps them apart.
  ...['Join', 'Not one transfer'].map((button) => ({ name: `Finances: two rows that look like one transfer, ${button}`, screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'o1', date: '2026-10-28', account: 'chk', amount: -500, payee: 'TRANSFER TO SAVINGS', bank: 'C1' },
    { id: 'i1', date: '2026-10-29', account: 'sav', amount: 500, payee: 'TRANSFER FROM CHECKING', bank: 'S1' },
    { id: 'o2', date: '2026-10-20', account: 'chk', amount: -40, payee: 'Gas' },
    { id: 'i2', date: '2026-10-21', account: 'sav', amount: 45, payee: 'Interest' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-tocheck:has-text("1 transfer to check") button:text-is("Review")', { timeout: 5000 });
    await page.waitForSelector('.fx-pairs li:has-text("Chase Checking → BofA Savings"):has-text("$500.00")', { timeout: 5000 });
    if ((await page.$$('.fx-pairs li')).length !== 1) throw new Error('$40 out and $45 in are taken as one transfer');
    await page.click(`.fx-pairs button:text-is("${button}")`);
    await page.waitForFunction(() => window.__MOCK.ledgerSaved?.length === 1, null, { timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved[0].transactions);
    const o1 = txs.find((t) => t.id === 'o1'), i1 = txs.find((t) => t.id === 'i1');
    if (button === 'Join') {
      if (i1 || o1?.to !== 'sav' || o1.amount !== -500 || o1.toBank !== 'S1' || o1.bank !== 'C1') throw new Error(`joined ${JSON.stringify(txs.slice(-4))}`);
      await page.waitForSelector('.fx-pairs', { state: 'detached', timeout: 5000 });
      await page.waitForSelector('.fx-txday li:has-text("Chase Checking → BofA Savings")', { timeout: 5000 });
      // The savings statement again: its half is in already.
      await page.click('.fx-transactions button:text-is("Import a file")');
      const ofx = '<OFX><BANKTRANLIST><STMTTRN><DTPOSTED>20261029<TRNAMT>500.00<FITID>S1<NAME>TRANSFER FROM CHECKING</STMTTRN></BANKTRANLIST></OFX>';
      await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'sav');
      await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'savings.ofx', mimeType: 'application/x-ofx', buffer: Buffer.from(ofx) });
      await page.waitForSelector('#finSheet .formsub:has-text("1 already in, skipped")', { timeout: 5000 });
    } else {
      if (!o1?.apart || !i1?.apart || o1.to) throw new Error(`apart ${JSON.stringify([o1, i1])}`);
      await page.waitForSelector('.fx-pairs', { state: 'detached', timeout: 5000 });
    }
  } })),
];
