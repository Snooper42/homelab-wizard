// Finances' smokes: bank files, From the bank, Wallos, Firefly III and Update balances.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { runningToo, withWallos } from '../fixtures/home.mjs';
import { finances, ledger, moneyIn, wallosSubs } from '../fixtures/finances.mjs';
import { finAdd, finTab } from '../fixtures/steps-finances.mjs';

export const financesImportsSmokes = [
  // From Firefly III: each account found by its name fills its box (the difference shown), one not matched said; then saved.
  { name: 'Finances: balances read from Firefly III into Update balances', screen: 'finances', mock: { status: runningToo('firefly-iii'), firefly: [{ name: 'Chase Checking', balance: 2600, currency: 'USD' }, { name: 'BofA Savings', balance: 6550, currency: 'USD' }, { name: 'Ally Savings', balance: 100, currency: 'USD' }] }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.click('#finSheet button:text-is("From Firefly III")');
    await page.waitForSelector('#finSheet .fromapp [role=status]:text-is("Filled from Firefly III: Chase Checking, BofA Savings. Not matched: Ally Savings. Check them, then Save.")', { timeout: 5000 });
    if ((await page.inputValue('#bal-chk')) !== '2600' || (await page.inputValue('#bal-sav')) !== '6550') throw new Error('the boxes were not filled');
    await page.waitForSelector('#finSheet li:has(#bal-chk) small:has-text("+$87.60")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.accounts.find((a) => a.id === 'chk').balance !== 2600 || plan.accounts.find((a) => a.id === 'sav').balance !== 6550) throw new Error('not saved');
  } },
  { name: 'Finances: Firefly III not read says why', screen: 'finances', mock: { status: runningToo('firefly-iii'), fireflyProblem: "Firefly III's token is not set: make one in Firefly III (Profile › OAuth › Personal access tokens) and put it in Settings › FIREFLY_IMPORTER_TOKEN" }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.click('#finSheet button:text-is("From Firefly III")');
    await page.waitForSelector('#finSheet .fromapp .formerr:has-text("token is not set")', { timeout: 5000 });
  } },
  // From Wallos, on Recurring while Wallos runs: those not in the plan to add (each, or all), with their logos and types;
  // one in the plan already (by its brand), one on a rhythm Finances doesn't keep, and one turned off, each named, not added.
  { name: 'Finances: subscriptions brought in from Wallos', screen: 'finances', mock: { status: withWallos, wallos: wallosSubs }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos [role=status]:text-is("2 subscriptions not in the plan yet.")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-wallos li', (ls) => ls.map((l) => [l.querySelector('.grow > strong').textContent, l.querySelector('.grow > small, .grow > .muted, .grow > span')?.textContent || '']));
    if (rows.map((r) => r[0]).join() !== 'Proton Mail,YouTube Premium') throw new Error(`offered ${JSON.stringify(rows)}`);
    await page.waitForSelector('.fx-wallos li:has-text("Proton Mail"):has-text("$9.99 a month · next Nov 20 · Software and apps")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos li:has-text("YouTube Premium") .fmark:not(.auto)', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("In the plan already: Netflix Premium.")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("On a rhythm Finances doesn\'t keep, so add them by hand: Home insurance (every 6 months).")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("Turned off in Wallos, so left out: Hulu.")', { timeout: 5000 });
    await page.click('.fx-wallos li:has-text("Proton Mail") button:text-is("Add")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const x = plan.payments.at(-1);
    if (x.name !== 'Proton Mail' || x.amount !== 9.99 || x.kind !== 'subscriptions' || x.institution !== 'proton' || x.type !== 'software' || x.schedule.every !== 'month' || x.schedule.start !== '2026-11-20' || x.id) throw new Error(`added ${JSON.stringify(x)}`);
    if (plan.payments.length !== 19) throw new Error(`${plan.payments.length} payments`);
    // Now in the plan: named with Netflix, and only YouTube Premium is left to add, on its own (no Add all).
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("In the plan already: Netflix Premium, Proton Mail.")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos [role=status]:text-is("1 subscription not in the plan yet.")', { timeout: 5000 });
    if (await page.$('.fx-wallos .fx-wallosall')) throw new Error('Add all for one');
  } },
  { name: 'Finances: Add all from Wallos adds every one not in the plan', screen: 'finances', mock: { status: withWallos, wallos: wallosSubs }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("Add all 2")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const added = plan.payments.slice(-2).map((x) => `${x.name}/${x.institution}/${x.type}/${x.schedule.every}`);
    if (added.join() !== 'Proton Mail/proton/software/month,YouTube Premium/youtube/streaming/year') throw new Error(`added ${added}`);
    await page.waitForSelector('.fx-wallos [role=status]:text-is("Nothing in Wallos to add.")', { timeout: 5000 });
  } },
  { name: 'Finances: Wallos not read says why', screen: 'finances', mock: { status: withWallos, wallosProblem: "Wallos's API key is not set: copy it from Wallos (Profile › API Key) and put it in Settings › WALLOS_API_KEY" }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .formerr:has-text("API key is not set")', { timeout: 5000 });
  } },
  { name: 'Finances: no From Wallos while Wallos is not running', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-homelab', { timeout: 5000 });
    if (await page.$('.fx-wallos')) throw new Error('From Wallos with Wallos not running');
  } },
  // Parity, part 4: the web page adds from Wallos as the computer does, nothing refused.
  { name: 'The phone: From Wallos adds every one not in the plan, as on the computer', screen: 'finances', phone: ['companion', 'finances'], mock: { status: withWallos, wallos: wallosSubs }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("Add all 2")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  // From the bank (SimpleFIN, opt-in): off, the sheet asks for a setup code; connected, each bank account
  // comes in as a bank's file does, into the account named alike, and the account takes the bank's balance and is matched.
  { name: 'Finances: From the bank connects with a setup code and brings each account in', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions #fromBank');
    await page.waitForSelector('#finSheet h2:text-is("Connect your bank")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read before it was connected');
    await page.fill('#bankCode', 'aHR0cHM6Ly9iZXRhLWJyaWRnZS5zaW1wbGVmaW4ub3JnL2NsYWltL2RlbW8=');
    await page.click('#finSheet button:text-is("Connect")');
    await page.waitForSelector('#finSheet h2:text-is("From the bank")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formsub:has-text("2 to bring in")', { timeout: 5000 });
    if (await page.inputValue('#finSheet label:has-text("Into") select') !== 'chk') throw new Error('TOTAL CHECKING not into Chase Checking');
    if (!(await page.textContent('#finSheet .importnote:has-text("Balance")')).includes('$2,600.10')) throw new Error('balance not shown');
    await page.click('#finSheet button:text-is("Bring in 2")');
    // Then the card, still in the sheet, into the card named alike.
    await page.waitForSelector('#finSheet .formsub:has-text("1 to bring in")', { timeout: 5000 });
    if (await page.inputValue('#bankFrom') !== 'ACT-2') throw new Error('not on to the card');
    if (await page.inputValue('#finSheet label:has-text("Into") select') !== 'visa') throw new Error('FREEDOM not into Chase Freedom');
    await page.click('#finSheet button:text-is("Bring in 1")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const M = await page.evaluate(() => window.__MOCK);
    const txs = M.ledgerSaved.at(-1).transactions;
    const bank = txs.filter((t) => String(t.bank || '').startsWith('SF-')).map((t) => `${t.account} ${t.amount} ${t.bank} ${t.review}`).join('|');
    if (bank !== 'chk -14.25 SF-1 true|chk -61.4 SF-2 true|visa -23.99 SF-3 true') throw new Error(`brought in ${bank}`);
    const acc = Object.fromEntries(M.financesSaved.at(-1).accounts.map((a) => [a.id, a]));
    if (acc.chk.simplefin !== 'ACT-1' || acc.chk.balance !== 2600.1 || acc.chk.updated !== '2026-10-29') throw new Error(`checking ${JSON.stringify(acc.chk)}`);
    if (acc.visa.simplefin !== 'ACT-2' || acc.visa.balance !== 512.3) throw new Error(`card ${JSON.stringify(acc.visa)}`);
  } },
  { name: 'Finances: From the bank skips what is in already, says a refused code, and turns off', screen: 'finances', mock: { bankOn: true, ledger: { rev: 'r1', transactions: [{ id: 'x1', date: '2026-10-27', account: 'chk', amount: -14.25, payee: 'Blue Bottle', bank: 'SF-1' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions #fromBank');
    await page.waitForSelector('#finSheet .formsub:has-text("1 to bring in")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formsub:has-text("1 already in, skipped")', { timeout: 2000 });
    if (await page.$('#finSheet h2:text-is("Connect your bank")')) throw new Error('asked to connect while connected');
    await page.click('#bankOff');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankOn)) throw new Error('still on');
    // Off again: a code SimpleFIN refuses is said, and nothing is read.
    await page.evaluate(() => { window.__MOCK.bankCodeProblem = 'SimpleFIN says that setup code was used already: make a new one at simplefin.org'; window.__MOCK.bankReads = 0; });
    await page.click('.fx-transactions #fromBank');
    await page.fill('#bankCode', 'used');
    await page.click('#finSheet button:text-is("Connect")');
    await page.waitForSelector('#finSheet .formerr:has-text("used already")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read with a refused code');
  } },
  { name: 'The phone: no From the bank (SimpleFIN is read on the computer only)', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
    if (await page.locator('#fromBank').count() !== 0) throw new Error('From the bank on a phone');
  } },
  // F14: the sidebar's *Mortgag / e* broke mid-word and *2022 Toyota…* was cut; Coming up's dates
  // wrapped (*In 2 days, Sun, Nov / 1*). Each name whole, no word split across lines; each date on one line.
  ...[[1280, 800], [1024, 720], [1440, 900]].map(([w, h]) => ({ name: `Finances F14: whole names in the sidebar, dates on one line in Coming up at ${w}×${h}`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#finRoot .fx-comingrows', { timeout: 5000 });
    await page.waitForSelector('.fx-balances .fx-balacct', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const out = [];
      // Each word's own boxes: more than one is a word broken across lines.
      const split = (el, re) => {
        const t = el.firstChild?.nodeType === 3 ? el.firstChild : [...el.childNodes].find((n) => n.nodeType === 3);
        if (!t) return [];
        const found = [];
        for (const m of t.textContent.matchAll(re)) {
          const r = document.createRange(); r.setStart(t, m.index); r.setEnd(t, m.index + m[0].length);
          const tops = new Set([...r.getClientRects()].filter((b) => b.width > 0).map((b) => Math.round(b.top)));
          if (tops.size > 1) found.push(m[0]);
        }
        return found;
      };
      for (const el of document.querySelectorAll('.fx-balrow .fx-legendlabel, .fx-balacct .fx-balname > span:last-child')) {
        if (el.scrollHeight > el.clientHeight + 1) out.push(`cut: ${el.textContent}`);
        for (const word of split(el, /\S+/g)) out.push(`split: ${word} in ${el.textContent}`);
      }
      for (const el of document.querySelectorAll('#finRoot .fx-comingrows .grow > :not(strong)')) {
        for (const d of split(el, /[A-Z][a-z]{2}[\s\u00a0]\d{1,2}/g)) out.push(`date wrapped: ${d} in ${el.textContent}`);
      }
      return out;
    });
    if (bad.length) throw new Error(bad.join(' | '));
  } })),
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
    await page.click('#finSheet button:text-is("Fix 2")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const txs = await page.evaluate(() => window.__MOCK.ledgerSaved?.at(-1)?.transactions);
    const by = (id) => txs.find((t) => t.id === id);
    if (txs.length !== 3 || by('m1').payee !== 'Acme Cruises' || by('m1').category !== 'Pay' || by('m2').payee !== 'Car payment' || by('m3').payee !== 'Apple Savings') throw new Error(`renamed ${JSON.stringify(txs)}`);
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
  { name: 'Finances: Update balances reads from no app that is not running, nor on a phone', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.waitForSelector('#finSheet input#bal-chk', { timeout: 5000 });
    if (await page.$('#finSheet .fromapp')) throw new Error('reading from an app that is not running');
  } },
  { name: 'The phone: Update balances reads from the apps running, as on the computer', screen: 'finances', phone: ['companion', 'finances'], mock: { status: runningToo('firefly-iii', 'ghostfolio') }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.waitForSelector('#finSheet input#bal-chk', { timeout: 5000 });
    await page.waitForSelector('#finSheet .fromapp', { timeout: 5000 });
  } },
  // Update balances: one panel with every account, each box at what is expected today, the difference as it is typed;
  // Enter keeps them all, each as today's, and the cushion with them.
  { name: 'Finances: Update balances keeps the balances typed in', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.waitForSelector('#finSheet input#bal-chk:focus', { timeout: 5000 });
    for (const [id, want] of [['chk', '2512.40'], ['sav', '6500'], ['roth', '14600'], ['visa', '1240.55'], ['mortgage', '287400'], ['home', '410000']]) {
      const got = await page.inputValue(`#finSheet input#bal-${id}`);
      if (got !== want) throw new Error(`${id} starts at ${got}, not ${want}`);
    }
    await page.fill('#finSheet input#bal-chk', '3000');
    await page.waitForSelector('#finSheet .balancelist li:has(#bal-chk) small:has-text("expected $2,512.40, +$487.60")', { timeout: 5000 });
    // What Save changes in all: nothing else differs yet; then the card owing $59.45 more, and its pending $15.90 less.
    if (await page.$('#finSheet .balsum')) {
      if ((await page.textContent('#finSheet .balsum')).trim() !== '1 balance differs from what was expected: net worth +$487.60.') throw new Error(await page.textContent('#finSheet .balsum'));
    } else throw new Error('no line says what Save changes');
    await page.fill('#finSheet input#bal-visa', '1300');
    await page.fill('#finSheet input[aria-label="Chase Freedom pending"]', '68.20');
    await page.waitForFunction(() => document.querySelector('#finSheet .balsum')?.textContent.trim() === '2 balances differ from what was expected: net worth +$444.05.', null, { timeout: 5000 })
      .catch(async () => { throw new Error(`two changed: ${await page.textContent('#finSheet .balsum')}`); });
    await page.fill('#finSheet input#bal-visa', '1240.55');
    await page.fill('#finSheet input[aria-label="Chase Freedom pending"]', '84.10');
    await page.fill('#finSheet label:has-text("Flag checking under") input', '600');
    // Enter keeps them, as Save does.
    await page.press('#finSheet input#bal-chk', 'Enter');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]);
    if (saved?.accounts.find((a) => a.id === 'chk').balance !== 3000 || !saved.updated || saved.cushion !== 600) throw new Error(`saved ${JSON.stringify(saved?.accounts[0])}, cushion ${saved?.cushion}`);
    if (saved.accounts.some((a) => a.updated !== saved.updated)) throw new Error('an account was not kept as today\'s');
    if (saved.accounts.find((a) => a.id === 'sav').balance !== 6500) throw new Error('an account left as expected changed');
    // Accounts' paycheck-by-paycheck grid opens the same panel.
    await finTab(page, 'Accounts');
    await page.click('.finpost button:text-is("Update balances")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Update balances")', { timeout: 5000 });
  } },
  { name: 'Finances: a balance box left empty keeps the balance', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.waitForSelector('#finSheet input#bal-chk:focus', { timeout: 5000 });
    await page.fill('#finSheet input#bal-chk', '');
    await page.fill('#finSheet input#bal-sav', '$7,000.50');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const acc = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts);
    if (acc?.find((a) => a.id === 'chk').balance !== 2512.4 || acc.find((a) => a.id === 'sav').balance !== 7000.5) throw new Error(`saved ${JSON.stringify(acc?.slice(0, 2))}`);
  } },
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
  // Update balances lists the accounts under their groups, each heading in its colour, the cursor in the first box shown.
  { name: 'Finances: Update balances lists the accounts by group', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    const heads = await page.$$eval('#finSheet .balgrouphead', (h) => h.map((x) => x.textContent.trim()), { timeout: 5000 });
    if (JSON.stringify(heads) !== JSON.stringify(['Cash', 'Credit cards', 'Investments', 'Home & Car', 'Loans'])) throw new Error(`groups: ${heads}`);
    const cards = await page.$$eval('#finSheet .balgroup:has(.balgrouphead:text-is("Credit cards")) li strong', (s) => s.map((x) => x.textContent));
    if (JSON.stringify(cards) !== JSON.stringify(['Chase Freedom', 'Amex Gold'])) throw new Error(`cards: ${cards}`);
    await page.waitForSelector('#finSheet input#bal-chk:focus', { timeout: 5000 });
  } },
  // A bank's file into the ledger: a CSV's columns guessed, those already in skipped (the same day and amount, a payee
  // alike), a payee bringing its last category; an OFX statement by the bank's own IDs, so the same file twice is once.
  { name: 'Finances: a bank\'s CSV comes into the ledger, what is in already skipped', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Import a file")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Import a bank\'s file")', { timeout: 5000 });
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
  // What a bank's file brings in waits under To review (F11): OK takes its category, another picked fixes it (the row stays,
  // done, for Always), and Always for this payee makes a Rule; one typed in by hand never waits.
  { name: 'Finances: what a bank\'s file brings in waits to be reviewed, one click takes or fixes it, Always makes a rule', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    if (await page.locator('.fx-review').count()) throw new Error('To review shows before anything was brought in');
    await page.click('.fx-transactions button:text-is("Import a file")');
    const csv = 'Date,Description,Amount\n10/29/2026,STARBUCKS STORE 123,-6.45\n10/29/2026,CORNER BAKERY CAFE,-12.30\n10/30/2026,STARBUCKS STORE 123,-4.10\n';
    await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
    await page.click('#finSheet button:text-is("Bring in 3")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const fresh = txs.filter((t) => !t.id);
    if (fresh.length !== 3 || !fresh.every((t) => t.review) || txs.some((t) => t.id && t.review)) throw new Error(`brought in ${JSON.stringify(txs)}`);
    await page.waitForSelector('.fx-review h2:text-is("3 to review")', { timeout: 5000 });
    // OK: its guess taken, and it no longer waits.
    const sb = '.fx-review li:has-text("Starbucks"):has-text("Today")';
    if (await page.locator(sb + ' select').inputValue() !== 'Eating out') throw new Error('Starbucks does not come in as Eating out');
    await page.click(sb + ' button:text-is("OK")');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 2, null, { timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const ok = txs.find((t) => t.payee === 'Starbucks' && t.date === '2026-10-30');
    if (!ok || ok.review || ok.category !== 'Eating out') throw new Error(`OK saved ${JSON.stringify(ok || txs.slice(-4))}`);
    await page.waitForSelector(sb, { state: 'detached', timeout: 5000 });
    await page.waitForSelector('.fx-review h2:text-is("2 to review")', { timeout: 5000 });
    // Another category picked: fixed and taken at once; the row stays, done, with Always.
    const cb = '.fx-review li:has-text("Corner Bakery")';
    if (await page.locator(cb + ' button:text-is("Always for this payee")').count()) throw new Error('Always is offered with no category');
    await page.selectOption(cb + ' select', 'Eating out');
    await page.waitForFunction(() => window.__MOCK.ledgerSaved.length === 3, null, { timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    const fixed = txs.find((t) => t.amount === -12.3);
    if (!fixed || fixed.payee !== 'Corner Bakery Cafe' || fixed.review || fixed.category !== 'Eating out') throw new Error(`a fix saved ${JSON.stringify(fixed)}`);
    await page.waitForSelector(cb + ' .fx-reviewed', { timeout: 5000 });
    if (await page.locator(cb + ' button:text-is("OK")').count()) throw new Error('a fixed row still offers OK');
    await page.waitForSelector('.fx-review h2:text-is("1 to review")', { timeout: 5000 });
    // Always for this payee: a Rule kept in the plan.
    await page.click(cb + ' button:text-is("Always for this payee")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const rules = await page.evaluate(() => window.__MOCK.financesSaved[0].rules);
    if (JSON.stringify(rules) !== JSON.stringify([{ match: 'Corner Bakery Cafe', category: 'Eating out' }])) throw new Error(`rules ${JSON.stringify(rules)}`);
    // The last one through its form: saved, it is looked over.
    await page.click('.fx-txday li:has-text("Starbucks"):has-text("6.45") .rowopen');
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.click('#finSheet button[type=submit]');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review)) throw new Error(`saved through its form, still waits ${JSON.stringify(txs.filter((t) => t.review))}`);
    // One typed in by hand never waits.
    await page.keyboard.press('n');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    await page.keyboard.type('Corner Bakery');
    await page.keyboard.press('Tab');
    await page.keyboard.type('7.25');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions);
    if (txs.some((t) => t.review) || !txs.some((t) => t.amount === -7.25)) throw new Error(`typed ${JSON.stringify(txs.at(-1))}`);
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
    await page.click('#finSheet label:has-text("Always do this for “Pine Pest Control 80”") input');
    if (!(await page.isChecked('#finSheet label:has-text("Any name starting with") input[type=radio]'))) throw new Error('not starts-with by default');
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
    await page.click('.fx-transactions button:text-is("Rules (1)")', { timeout: 5000 });
    await page.fill('#finSheet .rulelist input[aria-label="Category for Pine Pest Control"]', 'Home');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.rules?.[0]?.category)) !== 'Home') throw new Error('the category changed in the Rules sheet was not kept');
    await page.click('.fx-transactions button:text-is("Rules (1)")', { timeout: 5000 });
    await page.click('#finSheet .rulelist li button:text-is("Remove")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => (window.__MOCK.financesSaved?.at(-1)?.rules || []).length)) !== 0) throw new Error('Remove was not kept');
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
    await page.click('#finSheet label:has-text("Always do this for “Corner Cafe”") input');
    if (!(await page.isChecked('#finSheet label:has-text("Only “Corner Cafe”") input[type=radio]'))) throw new Error('not only by default');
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
