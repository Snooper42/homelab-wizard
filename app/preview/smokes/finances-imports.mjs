// Finances' smokes: a bank's file read in: CSV columns, card files, payees and categories, OFX, a European bank.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { finances, ledger } from '../fixtures/finances.mjs';
import { finTab } from '../fixtures/steps-finances.mjs';

export const financesImportsSmokes = [
  // Moving in from another app: one file, every account. Each of its accounts is put with one here or added, a transfer's
  // two halves join, its categories come with it, and Undo takes it all out again.
  { name: 'Finances: a file with every account moves in at once, with Undo', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Merchant,Category,Account,Original Statement,Notes,Amount,Tags\n2026-09-02,Corner Bakery,Bakeries,Chase Checking (...1111),CORNER BAKERY 0042,,-12.30,\n2026-09-03,Costco,Groceries,Rewards Visa (...2222),COSTCO WHSE,,-80.00,Trip\n'
      + '2026-09-05,Card Payment,Credit Card Payment,Chase Checking (...1111),PAYMENT TO CARD,,-80.00,\n2026-09-06,Payment,Credit Card Payment,Rewards Visa (...2222),THANK YOU,,80.00,\n2026-09-07,Old Shop,Shopping,Closed Store Card,OLD,,-5.00,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'transactions.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet h2:text-is("Move in")', { timeout: 5000 });
    if (await page.locator('#finSheet label:has-text("Into the ledger of")').count()) throw new Error('one account is still asked for');
    const goes = (n) => page.locator(`#finSheet select[aria-label="Where ${n} goes"]`);
    if ((await goes('Chase Checking (...1111)').inputValue()) !== 'chk' || (await goes('Rewards Visa (...2222)').inputValue()) !== 'new:card') throw new Error('not put where they belong');
    await goes('Closed Store Card').selectOption('');
    await page.fill('#finSheet input[aria-label="Rewards Visa (...2222): owed today"]', '120+30');
    await page.waitForSelector('#finSheet .importnote:has-text("1 transfer joined"):has-text("1 new category")', { timeout: 5000 });
    // Its controls are the app's, not the browser's own grey.
    const edge = await goes('Closed Store Card').evaluate((e) => getComputedStyle(e).borderRadius);
    if (edge !== '7px') throw new Error(`the account's menu is unstyled: ${edge}`);
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('#finSheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `move-in-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) }); }
    const before = await page.evaluate(() => window.__MOCK.ledger?.transactions.length);
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const card = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).accounts.at(-1));
    if (card.name !== 'Rewards Visa (...2222)' || card.kind !== 'card' || card.balance !== 150) throw new Error('added ' + JSON.stringify(card));
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const move = txs.find((t) => t.to === card.id);
    if (move?.account !== 'chk' || move.amount !== -80 || txs.some((t) => t.payee === 'Old Shop' || t.payee === 'Payment')) throw new Error('brought in ' + JSON.stringify(txs.slice(-4)));
    await page.click('#undoNote button:text-is("Undo")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2, null, { timeout: 5000 });
    const left = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.length);
    if (left !== txs.length - 3 || (before && left !== before)) throw new Error(`${left} left after Undo`);
  } },
  // A direct debit or deposit loses its codes (PPD or WEB ID, its entry wording, a long reference); Zelle says who, in
  // ordinary capitals; a card paid from checking says which; Comcast's wording is Xfinity, Apple's savings transfer Apple Savings.
  { name: "Finances: a Chase CSV's direct debits, Zelle, and card payments come in by the names a person would write", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'CREDIT,11/06/2026,"ACME CRUISES AD_PAYMENT PPD ID: 1234567890",1500.00,ACH_CREDIT,5000.00,,\n'
      + 'DEBIT,11/05/2026,"MAZDA FINANCIAL WEB ABCD1234EFGH5 WEB ID: 1111111111",-250.00,ACH_DEBIT,3500.00,,\n'
      + 'DEBIT,11/04/2026,"COMCAST-XFINITY CABLE SVCS PPD ID: 0000000001",-80.00,ACH_DEBIT,3750.00,,\n'
      + 'DEBIT,11/03/2026,"APPLE GS SAVINGS TRANSFER 123456789012 WEB ID: 2222222222",-300.00,ACH_DEBIT,3830.00,,\n'
      + 'DEBIT,11/02/2026,"Payment to Chase card ending in 1234 11/02",-120.00,LOAN_PMT,4130.00,,\n'
      + 'CREDIT,11/01/2026,"Zelle payment from JANE Q DOE 12345678901",40.00,QUICKPAY_CREDIT,4250.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("6 to bring in")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 6")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).slice(-6);
    const names = txs.map((t) => t.payee).join('|');
    if (names !== 'Acme Cruises|Mazda|Xfinity|Apple Savings|Payment to Chase card ••1234|Zelle from Jane Q Doe') throw new Error(`named ${names}`);
    if (!txs[0].note?.includes('ACME CRUISES AD_PAYMENT PPD ID: 1234567890')) throw new Error(`the bank's wording not kept: ${txs[0].note}`);
  } },
  // An American Express file: charges as plus amounts, a payment as minus. Into a card it is read the other way round,
  // said so, and can be turned off; into checking, as written.
  { name: 'Finances: an American Express file reads its plus amounts as charges', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n'
      + '11/05/2026,AMAZON.COM AMZN.COM/BILL WA,56.61\n'
      + '11/04/2026,PET SUPERMARKET #100SUNRISE FL,30.34\n'
      + '11/02/2026,AIRCOOL FLORIDA MIAMI FL,402.00\n'
      + '11/01/2026,AUTOPAY PAYMENT RECEIVED - THANK YOU,-500.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'amex');
    await page.waitForSelector('#finSheet .formsub:has-text("4 to bring in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importnote:has-text("read as charges")', { timeout: 2000 });
    if (!(await page.isChecked('#finSheet label:has-text("Charges are plus amounts") input'))) throw new Error('not read as charges');
    const shown = await page.$$eval('#finSheet .importlist li > span:last-child', (s) => s.map((x) => x.textContent));
    if (shown.join(' ') !== '−$56.61 −$30.34 −$402.00 +$500.00') throw new Error(`shown ${shown.join(' ')}`);
    // Turned off, as written.
    await page.click('#finSheet label:has-text("Charges are plus amounts") input');
    if ((await page.textContent('#finSheet .importlist li > span:last-child')) !== '+$56.61') throw new Error('turned off, still the other way round');
    await page.click('#finSheet label:has-text("Charges are plus amounts") input');
    await page.click('#finSheet button:text-is("Bring in 4")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).slice(-4);
    if (txs.map((t) => `${t.account} ${t.amount}`).join('|') !== 'amex -56.61|amex -30.34|amex -402|amex 500') throw new Error(`saved ${txs.map((t) => `${t.account} ${t.amount}`)}`);
  } },
  // American Express's own wording: AplPay before the shop, WWP* and WL * (its processors), and the town and state after it,
  // padded into columns, glued to a store number, or in the file's City/State column. Each comes in as the shop, the
  // wording kept in its note.
  { name: "Finances: an American Express file's payees lose AplPay, WWP*, WL * and the town", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount,Extended Details,Appears On Your Statement As,Address,City/State,Zip Code,Country,Reference,Category\n'
      + '11/08/2026,AplPay STARBUCKS SEATTLE WA,6.10,,,,"SEATTLE\nWA",98101,UNITED STATES,,Restaurant\n'
      + '11/08/2026,AplPay PINE CAFE MIAMI FL,12.40,,,,"MIAMI\nFL",33101,UNITED STATES,,Restaurant\n'
      + '11/07/2026,WWP*SUNNY DAYS SCHOOL 877-555-0100 FL,250.00,,,,"877-555-0100\nFL",33101,UNITED STATES,,Education\n'
      + '11/07/2026,WL *STEAM PURCHASE   425-555-0100        WA,19.99,,,,,,,,Entertainment\n'
      + '11/06/2026,BLUE BOTTLE COFFEE  OAKLAND             CA,5.75,,,,,,,,Restaurant\n'
      + '11/06/2026,PET SUPERMARKET #100SUNRISE FL,30.34,,,,,,,,Merchandise\n'
      + '11/05/2026,AplPay TST* JOES CAFE FORT LAUDERDALE FL,22.00,,,,"FORT LAUDERDALE\nFL",33301,UNITED STATES,,Restaurant\n'
      + '11/05/2026,AMAZON.COM AMZN.COM/BILL WA,56.61,,,,,,,,Merchandise\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'amex');
    await page.waitForSelector('#finSheet .formsub:has-text("8 to bring in")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 8")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).filter((t) => t.account === 'amex' && t.date >= '2026-11-05');
    const want = ['Starbucks', 'Pine Cafe', 'Sunny Days School', 'Steam', 'Blue Bottle Coffee', 'Pet Supermarket', 'Joes Cafe', 'Amazon'];
    const got = txs.map((t) => t.payee);
    if ([...got].sort().join('|') !== [...want].sort().join('|')) throw new Error(`payees ${got.join('|')}`);
    // The bank's wording stays in the note, on one line.
    const steam = txs.find((t) => t.payee === 'Steam');
    if (!(steam?.note || '').includes('WL *STEAM PURCHASE 425-555-0100 WA')) throw new Error(`Steam's note ${JSON.stringify(steam?.note)}`);
  } },
  // A bank's file that says what each row is (American Express's Category column: "Restaurant-Restaurant",
  // "Merchandise & Supplies-Groceries"; Chase's: "Food & Drink") gives a shop the household's own category for it when
  // nothing better says (a known brand's still wins: Starbucks is Eating out whatever the file calls it). One that
  // says nothing the household has (Other-Miscellaneous) is left to pick, and the bank's word isn't a note. A company's
  // ending (LLC, Inc.) goes, as its town does.
  { name: "Finances: an American Express file's Category column gives each shop the household's category", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount,Extended Details,Appears On Your Statement As,Address,City/State,Zip Code,Country,Reference,Category\n'
      + '11/08/2026,PINE CAFE MIAMI FL,12.40,,,,"MIAMI\nFL",,,,Restaurant-Restaurant\n'
      + '11/08/2026,CORNER MARKET MIAMI FL,40.00,,,,"MIAMI\nFL",,,,Merchandise & Supplies-Groceries\n'
      + '11/07/2026,SUNNY DAYS SCHOOL MIAMI FL,250.00,,,,"MIAMI\nFL",,,,Other-Education\n'
      + '11/07/2026,RIVERSIDE INN ASHEVILLE NC,180.00,,,,"ASHEVILLE\nNC",,,,Travel-Lodging\n'
      + '11/06/2026,FUEL STOP 12 MIAMI FL,35.00,,,,"MIAMI\nFL",,,,Transportation-Fuel\n'
      + '11/06/2026,HOMETOWN HARDWARE MIAMI FL,22.00,,,,"MIAMI\nFL",,,,Merchandise & Supplies-Hardware Supplies\n'
      + '11/05/2026,BIG STORE MIAMI FL,60.00,,,,"MIAMI\nFL",,,,Merchandise & Supplies-Department Stores\n'
      + '11/05/2026,STARBUCKS SEATTLE WA,6.10,,,,"SEATTLE\nWA",,,,Merchandise & Supplies-Groceries\n'
      + '11/04/2026,MYSTERY LLC MIAMI FL,9.00,,,,"MIAMI\nFL",,,,Other-Miscellaneous\n'
      + '11/04/2026,"SUNSHINE DENTAL, INC. MIAMI FL",90.00,,,,"MIAMI\nFL",,,,Business Services-Health Care Services\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'amex');
    await page.waitForSelector('#finSheet .formsub:has-text("10 to bring in")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 10")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).filter((t) => t.account === 'amex' && t.date >= '2026-11-04');
    const got = Object.fromEntries(txs.map((t) => [t.payee, t.category || '']));
    const want = { 'Pine Cafe': 'Eating out', 'Corner Market': 'Groceries', 'Sunny Days School': 'Kids and school', 'Riverside Inn': 'Travel', 'Fuel Stop 12': 'Gas', 'Hometown Hardware': 'Repairs', 'Big Store': 'Shopping', Starbucks: 'Eating out', Mystery: '', 'Sunshine Dental': 'Health' };
    for (const [payee, cat] of Object.entries(want)) if (got[payee] !== cat) throw new Error(`${payee}: ${JSON.stringify(got[payee])}, not ${JSON.stringify(cat)} (${JSON.stringify(got)})`);
    if (txs.some((t) => /Restaurant|Merchandise|Miscellaneous/.test(t.note || ''))) throw new Error('the bank\'s category went into a note');
  } },
  // Chase's file says it in its own words, in a Category column beside its Memo.
  { name: "Finances: a Chase file's Category column gives each shop the household's category", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Transaction Date,Post Date,Description,Category,Type,Amount,Memo\n'
      + '11/08/2026,11/09/2026,PINE CAFE,Food & Drink,Sale,-12.40,\n'
      + '11/07/2026,11/08/2026,CORNER MARKET,Groceries,Sale,-40.00,\n'
      + '11/06/2026,11/07/2026,FUEL STOP 12,Gas,Sale,-35.00,\n'
      + '11/05/2026,11/06/2026,TOWN CLINIC,Health & Wellness,Sale,-80.00,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("4 to bring in")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 4")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).filter((t) => t.date >= '2026-11-05' && t.amount < 0);
    const got = Object.fromEntries(txs.map((t) => [t.payee, t.category || '']));
    const want = { 'Pine Cafe': 'Eating out', 'Corner Market': 'Groceries', 'Fuel Stop 12': 'Gas', 'Town Clinic': 'Health' };
    for (const [payee, cat] of Object.entries(want)) if (got[payee] !== cat) throw new Error(`${payee}: ${JSON.stringify(got[payee])}, not ${JSON.stringify(cat)} (${JSON.stringify(got)})`);
  } },
  // A card's file brought into checking (left on the sheet's first account): most rows are money in, which a card's file
  // writes its charges as. The sheet says so before anything comes in, and moves it to the American Express card in one
  // tap, read as charges; a line says what comes in, out and in, before Bring in.
  { name: 'Finances: an American Express file left on checking says so, and moves to the card in one tap', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n'
      + '11/05/2026,AMAZON.COM AMZN.COM/BILL WA,56.61\n'
      + '11/04/2026,BLUE BOTTLE COFFEE  OAKLAND   CA,30.34\n'
      + '11/02/2026,SUNNY DAYS SCHOOL  MIAMI   FL,402.00\n'
      + '11/01/2026,AUTOPAY PAYMENT RECEIVED - THANK YOU,-500.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importnote:has-text("Most of these rows are money coming in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importsum:text-is("1 out, $500.00 · 3 in, $488.95")', { timeout: 2000 });
    await page.click('#finSheet button:text-is("Bring it into Amex Gold")');
    if ((await page.$eval('#finSheet label:has-text("Into the ledger of") select', (e) => e.value)) !== 'amex') throw new Error('not moved to the card');
    await page.waitForSelector('#finSheet .importnote:has-text("read as charges")', { timeout: 2000 });
    await page.waitForSelector('#finSheet .importsum:text-is("3 out, $488.95 · 1 in, $500.00")', { timeout: 2000 });
    if (await page.isVisible('#finSheet .importnote:has-text("Most of these rows are money coming in")')) throw new Error('still warns on the card');
  } },
  // The card picked, but Charges are plus amounts unticked: the same warning, with Read them as charges.
  { name: 'Finances: an American Express file read as money in on the card says so, and reads them as charges in one tap', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n11/05/2026,AMAZON.COM AMZN.COM/BILL WA,56.61\n11/04/2026,BLUE BOTTLE COFFEE  OAKLAND   CA,30.34\n11/02/2026,SUNNY DAYS SCHOOL  MIAMI   FL,402.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'amex');
    await page.click('#finSheet label:has-text("Charges are plus amounts") input');
    await page.waitForSelector('#finSheet .importnote:has-text("on Amex Gold lowers what it owes")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Read them as charges")');
    if (!(await page.isChecked('#finSheet label:has-text("Charges are plus amounts") input'))) throw new Error('not read as charges');
    await page.waitForSelector('#finSheet .importsum:text-is("3 out, $488.95 · 0 in, $0.00")', { timeout: 2000 });
  } },
  // American Express's own cuts: a padded file whose town runs into a store number, its spelling of the marketplace, and a
  // name cut at its column with the town run into it. Each reads as the shop.
  { name: "Finances: an American Express name cut short or run into its town reads as the shop", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n'
      + '11/04/2026,PET SUPERMARKET #100SUNRISE           FL,30.34\n'
      + '11/03/2026,AMAZON MARKEPLACE NA PA,4.98\n'
      + '11/02/2026,ANTHROPIC CLAUDE SUSAN FRANCISCO CA,20.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'amex');
    await page.waitForSelector('#finSheet .formsub:has-text("3 to bring in")', { timeout: 5000 });
    const names = await page.$$eval('#finSheet .importlist li strong', (s) => s.map((x) => x.textContent));
    if (names.join('|') !== 'Pet Supermarket|Amazon|Claude') throw new Error(`names ${names.join('|')}`);
  } },
  // A game store's wording is its brand, with its logo (Steam, PlayStation, Xbox, Nintendo, Epic Games, GameStop, Roblox),
  // and its row goes into the household's own Gaming category; with none, Shopping.
  ...[[true, 'Gaming'], [false, 'Shopping']].map(([own, cat]) => ({ name: `Finances: a game store comes in as its brand, with its logo, into ${own ? 'your Gaming category' : 'Shopping without one'}`, screen: 'finances',
    mock: own ? { finances: { ...finances, categories: [...finances.categories, { name: 'Gaming', icon: 'gaming' }], plan: { ...finances.plan, categories: [...finances.categories, { name: 'Gaming', icon: 'gaming' }] } } } : {}, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n'
      + '11/08/2026,WL *STEAM PURCHASE 425-555-0100 WA,-19.99\n'
      + '11/08/2026,STEAMGAMES.COM 4259522985 WA,-4.99\n'
      + '11/07/2026,PLAYSTATION NETWORK 800-555-0199 CA,-69.99\n'
      + '11/07/2026,MICROSOFT*XBOX,-29.99\n'
      + '11/06/2026,NINTENDO CA1234567 WA,-59.99\n'
      + '11/06/2026,EPIC GAMES STORE,-14.99\n'
      + '11/05/2026,GAMESTOP #1234,-39.99\n'
      + '11/05/2026,ROBLOX CORPORATION,-9.99\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'activity.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("8 to bring in")', { timeout: 5000 });
    for (const who of ['Steam', 'PlayStation', 'Xbox', 'Nintendo', 'Epic Games', 'GameStop', 'Roblox']) {
      await page.waitForSelector(`#finSheet .importlist li:has(strong:text-is("${who}")) small:has-text(" · ${cat}")`, { timeout: 2000 });
      await page.waitForSelector(`#finSheet .importlist li:has(strong:text-is("${who}")) .fmark.logo`, { timeout: 2000 });
    }
    await page.click('#finSheet button:text-is("Bring in 8")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).slice(-8);
    const got = txs.map((t) => `${t.payee} ${t.category}`).sort().join('|');
    const want = ['Steam', 'Steam', 'PlayStation', 'Xbox', 'Nintendo', 'Epic Games', 'GameStop', 'Roblox'].map((p) => `${p} ${cat}`).sort().join('|');
    if (got !== want) throw new Error(`saved ${got}`);
  } })),
  // The same file imported again over rows brought in before with the bank's codes in their names: those take the clearer
  // name, keeping their category; a payee typed in by hand stays as it is; nothing comes in twice.
  { name: 'Finances: a CSV imported again gives rows named with the bank\'s codes clearer names, never one typed by hand', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'm1', date: '2026-11-06', account: 'chk', amount: 1500, payee: 'Acme Cruises Ad_payment Ppd Id', category: 'Pay', note: 'ACME CRUISES AD_PAYMENT PPD ID: 1234567890' },
    { id: 'm2', date: '2026-11-05', account: 'chk', amount: -250, payee: 'Car payment', note: 'MAZDA FINANCIAL WEB ABCD1234EFGH5 WEB ID: 1111111111' },
    { id: 'm3', date: '2026-11-03', account: 'chk', amount: -300, payee: 'Apple', note: 'APPLE GS SAVINGS TRANSFER 123456789012 WEB ID: 2222222222' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'CREDIT,11/06/2026,"ACME CRUISES AD_PAYMENT PPD ID: 1234567890",1500.00,ACH_CREDIT,5000.00,,\n'
      + 'DEBIT,11/05/2026,"MAZDA FINANCIAL WEB ABCD1234EFGH5 WEB ID: 1111111111",-250.00,ACH_DEBIT,3500.00,,\n'
      + 'DEBIT,11/03/2026,"APPLE GS SAVINGS TRANSFER 123456789012 WEB ID: 2222222222",-300.00,ACH_DEBIT,3830.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("0 to bring in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formsub:has-text("2 brought in before, given clearer names")', { timeout: 2000 });
    await page.waitForSelector('#finSheet .formsub:has-text("1 already in, skipped")', { timeout: 2000 });
    await page.click('#finSheet button:text-is("Fix 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const by = (id) => txs.find((t) => t.id === id);
    if (txs.length !== 3 || by('m1').payee !== 'Acme Cruises' || by('m1').category !== 'Pay' || by('m2').payee !== 'Car payment' || by('m2').category !== 'Car' || by('m3').payee !== 'Apple Savings') throw new Error(`renamed ${JSON.stringify(txs)}`);
  } },
  { name: 'Finances: an import fills in what each row is plainly for, and money between your own accounts moves', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'apple', name: 'Apple Savings', kind: 'savings', balance: 1000 }] } } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'DEBIT,11/07/2026,"SHELL OIL 57444",-48.00,DEBIT_CARD,5000.00,,\n'
      + 'CREDIT,11/06/2026,"ACME CORP PAYROLL PPD ID: 12345",2000.00,ACH_CREDIT,5048.00,,\n'
      + 'DEBIT,11/05/2026,"Payment to Chase card ending in 1234 11/05",-120.00,LOAN_PMT,3048.00,,\n'
      + 'CREDIT,11/04/2026,"APPLE GS SAVINGS TRANSFER 123456789012 WEB ID: 2222222222",500.00,ACH_CREDIT,3168.00,,\n'
      + 'DEBIT,11/03/2026,"Zelle payment to Sam Lee 12345678901",-30.00,QUICKPAY_DEBIT,2668.00,,\n'
      + 'DEBIT,11/02/2026,"WHOLEFDS MKT 10234 AUSTIN TX",-64.10,DEBIT_CARD,2698.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("6 to bring in")', { timeout: 5000 });
    for (const [who, said] of [['Shell', ' · Gas'], ['Acme Corp Payroll', ' · Paycheck'], ['Payment to Chase card ••1234', ' · moves to Chase Freedom'], ['Apple Savings', ' · moves from Apple Savings']]) {
      await page.waitForSelector(`#finSheet .importlist li:has(strong:text-is("${who}")) small:has-text("${said}")`, { timeout: 2000 });
    }
    await page.click('#finSheet button:text-is("Bring in 6")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).slice(-6);
    const by = (p) => txs.find((t) => t.payee === p);
    if (by('Shell')?.category !== 'Gas' || by('Acme Corp Payroll')?.category !== 'Paycheck') throw new Error(`categories ${JSON.stringify(txs)}`);
    const card = by('Payment to Chase card ••1234'), sav = by('Apple Savings'), zelle = by('Zelle to Sam Lee');
    if (card?.to !== 'visa' || card.account !== 'chk' || card.amount !== -120 || card.category) throw new Error(`the card payment ${JSON.stringify(card)}`);
    if (sav?.account !== 'apple' || sav.to !== 'chk' || sav.amount !== -500 || sav.category) throw new Error(`the savings transfer ${JSON.stringify(sav)}`);
    if (!zelle || zelle.category || zelle.to) throw new Error(`the Zelle payment ${JSON.stringify(zelle)}`);
  } },
  // Rows brought in before with no category take one when the same file is imported again; one with a category keeps it.
  { name: 'Finances: a CSV imported again gives rows brought in before with no category theirs', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'c1', date: '2026-11-07', account: 'chk', amount: -48, payee: 'Shell', note: 'SHELL OIL 57444' },
    { id: 'c2', date: '2026-11-06', account: 'chk', amount: 2000, payee: 'Acme Corp Payroll', category: 'Refunds', note: 'ACME CORP PAYROLL PPD ID: 12345' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\n'
      + 'DEBIT,11/07/2026,"SHELL OIL 57444",-48.00,DEBIT_CARD,5000.00,,\n'
      + 'CREDIT,11/06/2026,"ACME CORP PAYROLL PPD ID: 12345",2000.00,ACH_CREDIT,5048.00,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("1 brought in before, given a category")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Fix 1")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    if (txs.length !== 2 || txs.find((t) => t.id === 'c1').category !== 'Gas' || txs.find((t) => t.id === 'c2').category !== 'Refunds') throw new Error(`categorized ${JSON.stringify(txs)}`);
  } },
  // A bank's file into the ledger: a CSV's columns guessed, those already in skipped (the same day and amount, a payee
  // alike), a payee bringing its last category; an OFX statement by the bank's own IDs, so the same file twice is once.
  { name: 'Finances: a bank\'s CSV comes into the ledger, what is in already skipped', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Import a file")', { timeout: 5000 });
    const csv = 'Date,Description,Amount\n10/24/2026,TRADER JOE\'S #552,-63.75\n10/27/2026,TRANSFER TO ROTH,-250.00\n10/31/2026,STARBUCKS STORE 123,-6.45\n11/01/2026,PAYROLL ACME,"2,150.00"\n10/31/2026,Trader Joe\'s,-20.00\n,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("3 to bring in"):has-text("2 already in, skipped")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:not(.dup):has-text("STARBUCKS STORE 123") .fmark.logo', { timeout: 5000 });
    await page.waitForSelector('#finSheet .importlist li:not(.dup):has-text("Trader Joe\'s"):has-text("Groceries")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    // Each payee as a person writes it; the bank's wording kept in the note when it says more than other capitals.
    const sb = txs?.find((t) => t.payee === 'Starbucks'), pay = txs?.find((t) => t.payee === 'Payroll Acme'), tj = txs?.find((t) => t.payee === "Trader Joe's" && t.date === '2026-10-31');
    if (txs?.length !== 10 || sb?.amount !== -6.45 || sb.account !== 'chk' || sb.date !== '2026-10-31' || sb.note !== 'STARBUCKS STORE 123' || pay?.amount !== 2150 || pay.note || tj?.category !== 'Groceries') throw new Error(`brought in ${JSON.stringify(txs?.slice(-3))}, ${txs?.length}`);
  } },
  { name: 'Finances: a Chase checking CSV takes its payee from Description, not Details', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\nDEBIT,11/06/2026,"COSTCO WHSE #0123",-236.15,DEBIT_CARD,4321.00,,\nCREDIT,11/06/2026,"ACME CORP PAYROLL PPD ID: 12345",2169.24,ACH_CREDIT,4557.15,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("2 to bring in")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 2")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = (await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions)).slice(-2);
    if (txs.some((t) => /^(CREDIT|DEBIT)$/i.test(t.payee || '')) || txs[0].amount !== -236.15 || txs[1].amount !== 2169.24) throw new Error(`brought in ${JSON.stringify(txs)}`);
  } },
  // A Chase file read before as CREDIT and DEBIT, imported again: those rows take their payees (and keep a category given
  // them since), rather than coming in twice; a row not in the ledger yet still comes in.
  { name: 'Finances: a Chase CSV imported again gives rows brought in as CREDIT or DEBIT their payees', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'w1', date: '2026-11-06', account: 'chk', amount: -236.15, payee: 'DEBIT', category: 'Groceries' },
    { id: 'w2', date: '2026-11-06', account: 'chk', amount: 2169.24, payee: 'CREDIT' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Details,Posting Date,Description,Amount,Type,Balance,Check or Slip #\nDEBIT,11/06/2026,"COSTCO WHSE #0123",-236.15,DEBIT_CARD,4321.00,,\nCREDIT,11/06/2026,"ACME CORP PAYROLL PPD ID: 12345",2169.24,ACH_CREDIT,4557.15,,\nDEBIT,11/04/2026,"SHELL OIL 57444",-48.00,DEBIT_CARD,4569.15,,\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'Chase1234_Activity.CSV', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("1 to bring in"):has-text("2 brought in before as CREDIT or DEBIT")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 1, fix 2")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const w1 = txs.find((t) => t.id === 'w1'), w2 = txs.find((t) => t.id === 'w2');
    if (txs.length !== 3 || !/costco/i.test(w1?.payee || '') || w1.category !== 'Groceries' || !/acme/i.test(w2?.payee || '') || !txs.some((t) => /shell/i.test(t.payee || ''))) throw new Error(`fixed ${JSON.stringify(txs)}`);
  } },
  // A file whose Payee column only says which way the money went: the names come from the column that has them, and
  // a payee column picked by hand that has none is said to have none.
  { name: 'Finances: a CSV whose payee column says only Withdrawal or Deposit reads names from another column', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Payee,Amount,Text\n11/02/2026,Withdrawal,-12.50,CORNER BAKERY 44\n11/03/2026,Deposit,300.00,REFUND FROM ACME\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .importlist li:has-text("Corner Bakery")', { timeout: 5000 });
    if (await page.locator('#finSheet .importnote.bad').count()) throw new Error('warned with names found');
    await page.locator('#finSheet label.field').filter({ hasText: /^Payee/ }).locator('select').selectOption({ label: 'Payee' });
    await page.waitForSelector('#finSheet .importnote.bad:has-text("No payee here is a name")', { timeout: 5000 });
  } },
  // A bank's wording made the name a person writes, each with its logo where it has one; one kept in the ledger as the bank
  // wrote it still shows its logo.
  { name: "Finances: a bank's wording comes in as the payee's own name, with its logo", screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'raw1', date: '2026-10-29', account: 'chk', amount: -15.49, payee: 'NETFLIX.COM' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("NETFLIX.COM") .fmark.logo', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/25/2026,SQ *BLUE BOTTLE,-5.75\n10/26/2026,AMZN MKTP US*2K4AB1,-42.10\n10/27/2026,WM SUPERCENTER #1234,-88.30\n10/28/2026,PAYPAL *SPOTIFY,-11.99\n10/29/2026,POS DEBIT SHELL OIL 57444 SAN JOSE CA,-48.00\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.waitForSelector('#finSheet .formsub:has-text("5 to bring in")', { timeout: 5000 });
    const rows = await page.$$eval('#finSheet .importlist li', (ls) => ls.map((l) => `${l.querySelector('strong').textContent}|${!!l.querySelector('.fmark.logo:not(.auto)')}`));
    if (rows.join() !== 'Blue Bottle|false,Amazon|true,Walmart|true,Spotify|true,Shell|true') throw new Error(`read as ${rows}`);
    await page.waitForSelector('#finSheet .importlist li:has-text("Amazon") small:has-text("AMZN MKTP US*2K4AB1")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Bring in 5")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.slice(-5).map((t) => `${t.payee}|${t.note}`));
    if (txs.join() !== 'Blue Bottle|SQ *BLUE BOTTLE,Amazon|AMZN MKTP US*2K4AB1,Walmart|WM SUPERCENTER #1234,Spotify|PAYPAL *SPOTIFY,Shell|POS DEBIT SHELL OIL 57444 SAN JOSE CA') throw new Error(`saved ${txs}`);
  } },
  { name: 'Finances: an OFX statement comes in once, however often it is imported', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const ofx = 'OFXHEADER:100\n<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><BANKTRANLIST>\n<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261031120000<TRNAMT>-15.49<FITID>X1<NAME>NETFLIX.COM<MEMO>Streaming\n</STMTTRN></BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>\n';
    for (const round of [1, 2]) {
      await page.click('.fx-transactions button:text-is("Import a file")');
      await page.selectOption('#finSheet label:has-text("Into the ledger of") select', 'visa');
      await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'freedom.qfx', mimeType: 'application/x-ofx', buffer: Buffer.from(ofx) });
      if (round === 1) {
        await page.waitForSelector('#finSheet .formsub:has-text("1 to bring in")', { timeout: 5000 });
        await page.click('#finSheet button:text-is("Bring in 1")');
        await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
        const nf = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions.find((t) => t.bank === 'X1'));
        // The payee as a person writes it, the bank's own wording kept in the note with its memo.
        if (nf?.payee !== 'Netflix' || nf.amount !== -15.49 || nf.account !== 'visa' || nf.note !== 'Streaming (NETFLIX.COM)') throw new Error(`saved ${JSON.stringify(nf)}`);
      } else {
        await page.waitForSelector('#finSheet .formsub:has-text("0 to bring in"):has-text("1 already in, skipped")', { timeout: 5000 });
        if (!(await page.isDisabled('#finSheet button:text-is("Bring in")'))) throw new Error('the same statement can be brought in twice');
      }
    }
  } },
  { name: 'Finances: a European bank\'s CSV reads its days and amounts', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'konto.csv', mimeType: 'text/csv', buffer: Buffer.from('Datum;Empfänger;Betrag\n30.10.2026;REWE Markt;-1.234,56\n') });
    await page.waitForSelector('#finSheet .importlist li:has-text("REWE Markt"):has-text("Fri, Oct 30"):has-text("−$1,234.56")', { timeout: 5000 });
  } },
];
