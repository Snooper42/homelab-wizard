import { assertCleanLayout } from '../fixtures/layout.mjs';
// Finances' smokes: what comes in from other apps and the bank: Firefly III, Wallos, From the bank, Update balances.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { runningToo, withWallos } from '../fixtures/home.mjs';
import { wallosSubs, finances, ledger } from '../fixtures/finances.mjs';
import { finAdd, finTab } from '../fixtures/steps-finances.mjs';
import { phoneSettings, settingsPage } from '../fixtures/steps.mjs';

export const financesSourcesSmokes = [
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
    const rows = await page.$$eval('.fx-wallos ul:not(.fx-wallosprices) > li', (ls) => ls.map((l) => [l.querySelector('.grow > strong').textContent, l.querySelector('.grow > small, .grow > .muted, .grow > span')?.textContent || '']));
    if (rows.map((r) => r[0]).join() !== 'Proton Mail,YouTube Premium') throw new Error(`offered ${JSON.stringify(rows)}`);
    await page.waitForSelector('.fx-wallos li:has-text("Proton Mail"):has-text("$9.99 a month · next Nov 20 · Software and apps")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos li:has-text("YouTube Premium") .fmark:not(.auto)', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("In the plan already: Netflix Premium.")', { timeout: 5000 });
    await page.waitForSelector('.fx-wallos .fx-wallosnote:text-is("On a rhythm Finances doesn\'t keep, so add them by hand: Home insurance (every 3 years).")', { timeout: 5000 });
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
  // Sync now, on a phone: only with a bank read here; what is new is counted and in the list; one that fails says why.
  { name: 'The phone: Sync now reads the bank and brings in what is new', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { finances, ledger, bankQuick: { on: true, last: '2026-10-30T06:00:00Z' },
    bankNew: [{ id: 'n1', date: '2026-10-30', account: 'visa', amount: -6.5, payee: 'Kiosk on the corner' }] }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Transactions');
    const b = page.locator('.fx-sync button');
    await b.waitFor({ timeout: 5000 });
    if (await page.locator('#fromBank').count()) throw new Error('the phone offers the bank’s own sheet');
    if (await page.evaluate(() => window.__MOCK.bankSyncs)) throw new Error('it read the bank before it was asked');
    await b.click();
    await page.waitForSelector('.fx-sync [role=status]:text-is("1 new")', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions li:has-text("Kiosk on the corner")', { timeout: 5000 });
    await b.click();
    await page.waitForSelector('.fx-sync [role=status]:text-is("Nothing new")', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.bankSyncProblem = 'the bank did not answer'; });
    await b.click();
    await page.waitForSelector('.fx-sync [role=alert]:has-text("the bank did not answer")', { timeout: 5000 });
  } },
  ...[['no bank is read here', { mock: { finances, ledger, bankQuick: { on: false } }, phone: ['companion', 'finances', 'can-change'] }],
    ['a phone may only look', { mock: { finances: { ...finances, readOnly: true }, ledger, bankQuick: { on: true } }, phone: ['companion', 'finances'] }],
    ['the computer has From the bank', { mock: { finances, ledger, bankQuick: { on: true } } }]].map(([why, o]) => ({ name: `Finances: no Sync now where ${why}`, screen: 'finances', ...o, run: async (page) => {
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-transactions li', { timeout: 5000 });
    await page.waitForTimeout(200);
    if (await page.locator('.fx-sync').count()) throw new Error('Sync now shows');
  } })),
  // Netflix is 15.49 in the plan and 22.99 in Wallos: said, and one press takes Wallos's; then it isn't said.
  { name: 'Finances: a price Wallos has otherwise is said, and taken by Update', screen: 'finances', mock: { status: withWallos, wallos: wallosSubs }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    const row = page.locator('.fx-wallos .fx-wallosprices li');
    await row.waitFor({ timeout: 5000 });
    const says = (await row.textContent()).replace(/\s+/g, ' ');
    if (!says.includes('Netflix') || !says.includes('$15.49 here, $22.99 in Wallos')) throw new Error(says);
    await row.locator('button:text-is("Update")').click();
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.payments.length !== 18 || plan.payments.find((x) => x.id === 'netflix').amount !== 22.99) throw new Error('saved ' + JSON.stringify(plan.payments.find((x) => x.id === 'netflix')));
    await row.waitFor({ state: 'detached', timeout: 5000 });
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
  { name: 'Finances: From the bank connects with a setup code and brings each account in', screen: 'finances', mock: { bankNew: [{ id: 'n1', date: '2026-10-28', account: 'chk', amount: -61.4, payee: 'Trader Joe’s', bank: 'SF-2', review: true }] }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions #fromBank');
    await page.waitForSelector('#finSheet h2:text-is("Connect your bank")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read before it was connected');
    await page.click('#finSheet button:text-is("Use SimpleFIN")');
    await page.fill('#bankCode', 'aHR0cHM6Ly9iZXRhLWJyaWRnZS5zaW1wbGVmaW4ub3JnL2NsYWltL2RlbW8=');
    await page.click('#finSheet button:text-is("Connect")');
    // Every account at once, each into the one alike.
    await page.waitForSelector('#finSheet .fx-matches li:nth-child(2)', { timeout: 5000 });
    if (await page.inputValue('#finSheet select[aria-label="TOTAL CHECKING is"]') !== 'chk') throw new Error('TOTAL CHECKING not into Chase Checking');
    if (await page.inputValue('#finSheet select[aria-label="FREEDOM is"]') !== 'visa') throw new Error('FREEDOM not into Chase Freedom');
    await assertCleanLayout(page);
    await page.click('#finSheet button:text-is("Bring them in")');
    await page.waitForSelector('#finSheet p:text-is("2 accounts · 1 transaction to review")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Done")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const M = await page.evaluate(() => window.__MOCK);
    if (M.bankSyncs !== 1) throw new Error(`read ${M.bankSyncs} times once matched`);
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
    await page.click('#bankLinks');
    await page.click('#finSheet button[aria-label="Disconnect SimpleFIN"]');
    if (!await page.evaluate(() => window.__MOCK.bankOn)) throw new Error('disconnected on the first press');
    await page.click('#finSheet button:text-is("Disconnect now")');
    await page.waitForSelector('#finSheet h2:text-is("Connect your bank")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankOn)) throw new Error('still on');
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    // Off again: a code SimpleFIN refuses is said, and nothing is read.
    await page.evaluate(() => { window.__MOCK.bankCodeProblem = 'SimpleFIN says that setup code was used already: make a new one at simplefin.org'; window.__MOCK.bankReads = 0; });
    await page.click('.fx-transactions #fromBank');
    await page.click('#finSheet button:text-is("Use SimpleFIN")');
    await page.fill('#bankCode', 'used');
    await page.click('#finSheet button:text-is("Connect")');
    await page.waitForSelector('#finSheet .formerr:has-text("used already")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read with a refused code');
  } },
  // A bank that stopped letting the homelab in is said on the button, and signed in to again in place.
  { name: 'Finances: a bank that stopped is reconnected in place, SimpleFIN and Plaid alike', screen: 'finances', mock: { bankOn: true, bankRefused: true, plaidKeys: true, plaidBanks: [{ id: 'ins_1', name: 'Chase', again: true }, { id: 'ins_2', name: 'Ally' }] }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('#fromBank.warn:text-is("Reconnect your bank")', { timeout: 5000 });
    await page.click('#fromBank');
    await page.waitForSelector('#finSheet h2:text-is("Your banks")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read before it was reconnected');
    if (await page.locator('#finSheet button[aria-label="Reconnect Ally"]').count()) throw new Error('Reconnect on a bank that is well');
    await assertCleanLayout(page);
    await page.click('#finSheet button[aria-label="Reconnect Chase"]');
    await page.waitForSelector('#finSheet h2:text-is("Sign in to Chase")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Open Plaid"):not([disabled])');
    await page.waitForSelector('#finSheet :text("Waiting for your sign-in…")', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.signedIn = true; });
    await page.waitForSelector('#finSheet h2:text-is("Your banks")', { timeout: 8000 });
    if (await page.locator('#finSheet button[aria-label="Reconnect Chase"]').count()) throw new Error('still to reconnect');
    if (await page.evaluate(() => window.__MOCK.plaidBanks.length) !== 2) throw new Error('connected a second time');
    await page.click('#finSheet button[aria-label="Reconnect SimpleFIN"]');
    await page.fill('#bankCode', 'a-new-code');
    await page.click('#finSheet button:text-is("Connect")');
    // No account was matched to it yet, so it asks which is which.
    await page.waitForSelector('#finSheet h2:text-is("Your accounts")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#fromBank:not(.warn):text-is("From the bank")', { timeout: 5000 });
  } },
  { name: 'Finances: Plaid connects from the screen, with the household’s own keys', screen: 'finances', mock: { bankRead: { accounts: [{ id: 'p1', name: 'TOTAL CHECKING', kind: 'checking', bank: 'Chase', currency: 'USD', balance: 2600.1, balanceDate: '2026-10-29', transactions: [] }, { id: 'p2', name: 'Chase Savings', kind: 'savings', bank: 'Chase', currency: 'USD', balance: 9100, balanceDate: '2026-10-29', transactions: [] }, { id: 'p3', name: 'FREEDOM UNLIMITED', kind: 'card', bank: 'Chase', currency: 'USD', balance: -512.3, balanceDate: '2026-10-29', transactions: [] }] } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('.fx-banksync button:text-is("Connect a bank")', { timeout: 5000 });
    await page.waitForSelector('#finSheet strong:text-is("Read-only")', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.click('#finSheet button:text-is("Continue")');
    await page.fill('#plaidClient', 'client-id'); await page.fill('#plaidSecret', 'made-up');
    if (await page.getAttribute('#plaidSecret', 'type') !== 'password') throw new Error('the secret shows as it is typed');
    await page.click('#finSheet button:text-is("Save keys")');
    await page.waitForSelector('#plaidSecret', { state: 'detached', timeout: 5000 });
    await page.click('#finSheet button:text-is("Open Plaid"):not([disabled])');
    await page.waitForSelector('#finSheet [role="status"]:has-text("Waiting")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.opened) !== 'https://secure.example.test/hl/1') throw new Error('Plaid’s page was not opened in the browser');
    if (await page.evaluate(() => window.__MOCK.bankReads)) throw new Error('read before the sign-in was over');
    await page.evaluate(() => { window.__MOCK.signedIn = true; });
    await page.waitForSelector('#finSheet h2:text-is("American Express is connected")', { timeout: 8000 });
    await page.waitForSelector('#finSheet .fx-matches li:nth-child(3)', { timeout: 5000 });
    // The savings here are another bank's, so Chase's are added as new, never put into them.
    if (await page.inputValue('#finSheet select[aria-label="Chase Savings is"]') !== 'new:savings') throw new Error('Chase’s savings into another bank’s account');
    await assertCleanLayout(page);
    await page.click('#finSheet button:text-is("Bring them in")');
    await page.waitForSelector('#finSheet button:text-is("Done")', { timeout: 5000 });
    const accounts = (await page.evaluate(() => window.__MOCK.financesSaved.at(-1))).accounts, added = accounts.find((a) => a.simplefin === 'p2');
    if (!added || added.id || added.name !== 'Chase Savings' || added.kind !== 'savings' || added.balance !== 9100 || added.institution !== 'chase') throw new Error(`added ${JSON.stringify(added)}`);
    if (accounts.find((a) => a.id === 'visa').simplefin !== 'p3') throw new Error('the card was not matched');
  } },
  // From an iPad or a phone: the page opens beside this one, and no key is asked for there.
  { name: 'The phone: a bank is connected on Plaid’s own page, and its window closed after', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { finances, ledger, plaidKeys: true, bankRead: { accounts: [{ id: 'p1', name: 'TOTAL CHECKING', kind: 'checking', bank: 'Chase', currency: 'USD', balance: 2600.1, balanceDate: '2026-10-29', transactions: [] }, { id: 'p2', name: 'Chase Savings', kind: 'savings', bank: 'Chase', currency: 'USD', balance: 9100, balanceDate: '2026-10-29', transactions: [] }, { id: 'p3', name: 'FREEDOM UNLIMITED', kind: 'card', bank: 'Chase', currency: 'USD', balance: -512.3, balanceDate: '2026-10-29', transactions: [] }] } }, run: async (page) => {
    await page.evaluate(() => { window.open = () => (window.__win = { opener: 1, location: {}, close() { this.closed = true; } }); });
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('.fx-banksync button:text-is("Connect a bank")', { timeout: 5000 });
    await page.waitForSelector('#finSheet h2:text-is("Connect your bank")', { timeout: 5000 });
    if (await page.locator('#finSheet button:text-is("Use SimpleFIN")').count()) throw new Error('a setup code is offered on a phone');
    await assertCleanLayout(page);
    await page.click('#finSheet button:text-is("Continue")');
    await page.click('#finSheet button:text-is("Open Plaid"):not([disabled])');
    const win = await page.evaluate(() => ({ to: window.__win.location.href, opener: window.__win.opener }));
    if (win.to !== 'https://secure.example.test/hl/1' || win.opener !== null) throw new Error(`the window ${JSON.stringify(win)}`);
    await page.evaluate(() => { window.__MOCK.signedIn = true; });
    await page.waitForSelector('#finSheet .fx-matches li:nth-child(3)', { timeout: 8000 });
    if (!await page.evaluate(() => window.__win.closed)) throw new Error('Plaid’s window was left open');
    await assertCleanLayout(page);
  } },
  { name: 'The phone: with no Plaid keys, a bank says where they go', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('.fx-banksync button:text-is("Connect a bank")', { timeout: 5000 });
    await page.waitForSelector('#finSheet p:text-is("First add your Plaid keys here, on the Mac.")', { timeout: 5000 });
    if (await page.isEnabled('#finSheet button:text-is("Continue")')) throw new Error('Continue leads nowhere');
    if (await page.locator('#plaidSecret').count()) throw new Error('a key is asked for on a phone');
  } },
  // Bank Sync on Accounts: set up on the homelab's own computer, and anywhere else where that is, or Sync now.
  // Settings › Connections: each service Finances reads from, how it stands, and what to press about it.
  { name: 'Settings: Connections lists the banks and apps, and reconnects one', screen: 'settings', mock: { plaidKeys: true, plaidBanks: [{ id: 'ins_chase', name: 'Chase', again: true }, { id: 'ins_amex', name: 'American Express' }], bankQuick: { on: true, last: '2026-10-30T07:10:00Z', again: true } }, run: async (page) => {
    await settingsPage(page, 'Connections');
    await page.waitForSelector('#connectionsCard li:has-text("Chase") .warn:text-is("Sign in again")', { timeout: 5000 });
    await page.waitForSelector('#connectionsCard li:has-text("American Express"):has-text("Read ") button:text-is("Manage")', { timeout: 5000 });
    await page.waitForSelector('#connectionsCard li:has-text("Apple Pay") button', { timeout: 5000 });
    await assertCleanLayout(page);
    // Its sheet opens in Finances, and closing it comes back here.
    await page.click('#connectionsCard button[aria-label="Reconnect Chase"]');
    await page.waitForSelector('#finSheet:not([hidden]) button[aria-label="Reconnect Chase"]', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.keyboard.press('Escape');
    await page.waitForSelector('#settings.active #connectionsCard li', { timeout: 5000 });
    if (await page.isVisible('#finSheet')) throw new Error('the sheet is still up');
    await settingsPage(page, 'Alerts');
    if (await page.locator('#connectionsCard li').count()) throw new Error('still there on Alerts');
  } },
  { name: 'Settings: Connections with no bank offers to connect one', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Connections');
    await page.click('#connectionsCard li:has-text("Your banks"):has-text("Off") button:text-is("Connect a bank")', { timeout: 5000 });
    await page.waitForSelector('#finSheet h2:text-is("Connect your bank")', { timeout: 5000 });
    if (await page.locator('#connectionsCard button:text-is("Sync now")').count()) throw new Error('Sync now with no bank');
  } },
  { name: 'The phone: Connections is in Settings for one that may change Finances', screen: 'status', phone: ['companion', 'finances', 'can-change'], mock: { finances, ledger }, run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    await phoneSettings(page, 'Connections');
    await page.waitForSelector('#connectionsCard button:text-is("Connect a bank")', { timeout: 5000 });
    await assertCleanLayout(page);
  } },
  { name: 'The phone: Connections is not in Settings for one that may only look', screen: 'settings', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true }, ledger }, run: async (page) => {
    await page.waitForSelector('#settingsPick .frontlist [data-page="General"]', { timeout: 5000 });
    if (await page.locator('#settingsPick [data-page="Connections"]').count()) throw new Error('Connections for one that may only look');
  } },
  { name: 'Finances: Bank Sync is on Accounts, and connects a bank', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-banksync:has-text("Off")', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.click('.fx-banksync button:text-is("Connect a bank")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Connect your bank")', { timeout: 5000 });
  } },
  { name: 'Finances: Bank Sync connected with no account matched asks for them, never Set up', screen: 'finances', mock: { bankOn: true, bankQuick: { on: false, unmatched: true } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-banksync:has-text("Pick the accounts to bring in") button:text-is("Finish")', { timeout: 5000 });
    if (await page.locator('.fx-banksync button:text-is("Connect a bank")').count()) throw new Error('a connected bank is still to connect');
  } },
  // Its answer moves nothing: the line is there before it, and goes if the homelab can't be asked.
  { name: 'Finances: Bank Sync keeps its line until it answers', screen: 'finances', run: async (page) => {
    await page.evaluate(() => { window.go.main.App.FinancesSync = () => new Promise((yes, no) => { window.__yes = yes; window.__no = no; }); });
    await finTab(page, 'Accounts');
    const line = page.locator('#finRoot .fx-banksync'), under = page.locator('#finRoot .fx-acctcols');
    await line.waitFor({ timeout: 5000 });
    if (/Off|Read/.test(await line.innerText())) throw new Error('says how it stands before it knows: ' + await line.innerText());
    const was = (await under.boundingBox()).y;
    await page.waitForFunction(() => window.__yes, null, { timeout: 3000 });
    await page.evaluate(() => window.__yes({ on: false }));
    await line.locator(':text("Off")').waitFor({ timeout: 3000 });
    const now = (await under.boundingBox()).y;
    if (Math.abs(now - was) > 1) throw new Error(`the accounts moved ${Math.round(now - was)}`);
  } },
  { name: 'The phone: Bank Sync reads a connected bank from Accounts', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { finances, ledger, bankQuick: { on: true, last: '2026-10-30T06:00:00Z' } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('.fx-banksync button:text-is("Sync now")', { timeout: 5000 });
    await page.waitForSelector('.fx-banksync [role=status]:text-is("Nothing new")', { timeout: 5000 });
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
    // Accounts' top card opens the same panel.
    await finTab(page, 'Accounts');
    await page.click('.fx-acctsum button:text-is("Update balances")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Update balances")', { timeout: 5000 });
  } },
  // Checked against the bank: a charge typed in twice is found from the difference alone, and one click with Save takes
  // the second out and keeps the bank's figure; one on its way is kept in the balance; and one with no reason can be added.
  ...['', 'The phone, '].map((where) => ({ name: `${where}Finances: a balance that is off says why, and is put right`, screen: 'finances', phone: where ? ['companion', 'finances', 'can-change'] : undefined, mock: {
    finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'chk' ? { ...a, updated: '2026-10-25' } : a)) } },
    ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'dup', date: '2026-10-29', account: 'chk', amount: -48.2, payee: 'Shell' }] } }, run: async (page) => {
    if (where) await page.setViewportSize({ width: 390, height: 844 });
    const open = async () => { await finTab(page, 'Accounts', { timeout: 5000 }); await page.click('#finRoot li:has(strong:text-is("Chase Checking"))'); await page.click('#finRoot button:text-is("Update balance")', { timeout: 5000 }); await page.waitForSelector('#finSheet h2:text-is("Update Chase Checking")', { timeout: 5000 }); };
    await open();
    if (await page.$('#finSheet .balwhy')) throw new Error('a reason with nothing off');
    await page.fill('#finSheet #bal-chk', '2560.60');
    await page.waitForSelector('#finSheet .balwhy li:has-text("Shell, Oct 29, is in twice")', { timeout: 5000 });
    await page.fill('#finSheet #bal-chk', '2500.00');
    await page.waitForSelector('#finSheet .balwhy li:has-text("Nothing in Transactions explains it")', { timeout: 5000 });
    if (await page.$('#finSheet .balwhy li:has-text("twice")')) throw new Error('the last reason stayed');
    await page.click('#finSheet .balwhy button:text-is("Add $12.40 out")');
    await page.fill('#finSheet #bal-chk', '2560.60');
    await page.click('#finSheet .balwhy button:text-is("Remove one")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .balwhy button[aria-pressed=true]:has-text("Remove one")', { timeout: 5000 });
    if (!where) await assertCleanLayout(page);
    const out = await page.evaluate(() => { const f = document.querySelector('#finSheet .balancelist').getBoundingClientRect(); return [...document.querySelectorAll('#finSheet .balancelist li *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > f.right + 1; }).map((e) => e.className || e.tagName); });
    if (out.length) throw new Error(`past the form's edge: ${out}`);
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const [led, plan] = await page.evaluate(() => [window.__MOCK.ledgerSaved, window.__MOCK.financesSaved]);
    if (led?.length !== 1 || led[0].transactions.filter((t) => t.payee === 'Shell').length !== 1 || led[0].transactions.some((t) => t.payee === 'Balance correction')) throw new Error(`the ledger kept: ${JSON.stringify(led?.at(-1)?.transactions.slice(-3))}`);
    if (plan?.length !== 1 || plan[0].accounts.find((a) => a.id === 'chk').balance !== 2560.6) throw new Error('the balance kept is not the bank\'s');
  } })),
  // A card that owes less than expected was paid: one click makes the payment, out of checking and into the card, with the
  // card's logo, and checking's box goes down by as much. A payment already in checking is made the card's instead of a second.
  ...['', 'The phone, '].flatMap((where) => [false, true].map((there) => ({ name: `${where}Finances: a card that owes less was paid${there ? ', by the payment already in checking' : ''}`, screen: 'finances', phone: where ? ['companion', 'finances', 'can-change'] : undefined, mock: {
    finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'chk' ? { ...a, updated: '2026-10-25' } : a)) } },
    ledger: { ...ledger, transactions: there ? [...ledger.transactions, { id: 'was', date: '2026-10-28', account: 'chk', amount: -20, payee: 'CARD AUTOPAY', category: 'Other' }] : ledger.transactions } }, run: async (page) => {
    if (where) await page.setViewportSize({ width: 390, height: 844 });
    await finAdd(page, 'Update balances', { timeout: 5000 });
    const row = page.locator('#finSheet .balancelist li:has(.pendingfield)').first();
    await row.waitFor({ timeout: 5000 });
    const box = row.locator('input[id^="bal-"]'), id = (await box.getAttribute('id')).slice(4), was = Number(await box.inputValue()), chk = Number(await page.inputValue('#bal-chk'));
    await box.fill((was - 20).toFixed(2));
    if (there) await row.locator('.balwhy button:text-is("It paid this card")').click({ timeout: 5000 });
    else {
      await row.locator('.balwhy button:text-is("Add a payment")').click({ timeout: 5000 });
      if (Math.abs(Number(await page.inputValue('#bal-chk')) - (chk - 20)) > 0.001) throw new Error(`checking stays at ${await page.inputValue('#bal-chk')}`);
      // Not picked, checking is as it was; picked again, down once.
      await row.locator('.balwhy button:has-text("Payment")').click();
      if (Number(await page.inputValue('#bal-chk')) !== chk) throw new Error('let go, checking did not come back');
      await row.locator('.balwhy button:text-is("Add a payment")').click();
      if (!where) await assertCleanLayout(page);
    }
    if (process.env.SMOKE_SHOTS) await page.locator('#finSheet').screenshot({ path: `${process.env.SMOKE_SHOTS}/paid-${where ? 'phone' : 'mac'}-${there}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const [led, plan] = await page.evaluate(() => [window.__MOCK.ledgerSaved?.at(-1), window.__MOCK.financesSaved?.at(-1)]);
    const paid = led.transactions.filter((t) => t.to === id && t.amount === -20 && t.account === 'chk');
    if (paid.length !== 1 || (there ? paid[0].id !== 'was' || paid[0].category : !/ payment$/.test(paid[0].payee)) || led.transactions.some((t) => t.payee === 'Balance correction')) throw new Error(`the ledger kept: ${JSON.stringify(led.transactions.slice(-2))}`);
    const kept = (x) => plan.accounts.find((a) => a.id === x).balance;
    if (Math.abs(kept(id) - (was - 20)) > 0.001 || Math.abs(kept('chk') - (there ? chk : chk - 20)) > 0.001) throw new Error(`kept: the card ${kept(id)}, checking ${kept('chk')}`);
  } }))),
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
  // Update balances lists the accounts under their groups, each heading in its colour, the cursor in the first box shown.
  { name: 'Finances: Update balances lists the accounts by group', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    const heads = await page.$$eval('#finSheet .balgrouphead', (h) => h.map((x) => x.textContent.trim()), { timeout: 5000 });
    if (JSON.stringify(heads) !== JSON.stringify(['Cash', 'Credit cards', 'Investments', 'Home & car', 'Loans'])) throw new Error(`groups: ${heads}`);
    const cards = await page.$$eval('#finSheet .balgroup:has(.balgrouphead:text-is("Credit cards")) li strong', (s) => s.map((x) => x.textContent));
    if (JSON.stringify(cards) !== JSON.stringify(['Chase Freedom', 'Amex Gold'])) throw new Error(`cards: ${cards}`);
    await page.waitForSelector('#finSheet input#bal-chk:focus', { timeout: 5000 });
  } },
];
