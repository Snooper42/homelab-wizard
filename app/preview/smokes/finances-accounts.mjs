// Finances' smokes: accounts, their pages, loans, cars, collectibles, currencies and net worth.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { collected, collection, finances, financesTwo, ledger, papersMock, pokemon, ratedLoans } from '../fixtures/finances.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { acctForm, finAdd, finAt, finCardPage, finTab } from '../fixtures/steps-finances.mjs';

const [first, second] = financesTwo.plan.people;

export const financesAccountsSmokes = [
  // A card's rewards typed in once: the best card for each thing on Accounts, and offered as a purchase is added.
  { name: 'Finances: a card with rewards typed in, and one alone says nothing of which is best', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    if (await page.$('.fx-bestcards')) throw new Error('a best card with no rewards typed in');
    await page.click('#finRoot button:has-text("Chase Freedom")', { timeout: 5000 });
    await page.click('#finRoot button:text-is("Edit")', { timeout: 5000 });
    await page.click('.finform button:text-is("Add its rewards")', { timeout: 5000 });
    await page.fill('.fx-reward input', '1.5');
    await page.click('.finform button:text-is("Add a category")');
    await page.locator('.fx-reward').nth(1).locator('.fx-cattagbtn').click();
    await page.click('.fx-catmenu .fx-catopt:text-is("Groceries")');
    await page.fill('.fx-reward >> nth=1 >> input', '4');
    if (process.env.SMOKE_SHOTS) { await page.locator('.fx-reward').last().scrollIntoViewIfNeeded(); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/rewards-form-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); }
    await page.click('.finform button[type=submit]');
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.finances.plan.accounts.find((a) => a.rewards)?.rewards) === '[{"percent":1.5},{"category":"Groceries","percent":4}]', null, { timeout: 5000 });
  } },
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Finances: Best card for${size ? `, at ${size[0]}` : ', on a phone'}`, screen: 'finances', ...(!size && { phone: ['companion', 'finances', 'can-change'] }),
    mock: { ledger: { rev: 'r1', transactions: [] }, finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts.filter((a) => a.kind !== 'card'),
      { id: 'gold', name: 'Amex Gold', kind: 'card', institution: 'americanexpress', balance: 0, rewards: [{ category: 'Groceries', percent: 4 }, { category: 'Eating out', percent: 4 }, { percent: 1 }] },
      { id: 'flat', name: 'Citi Double Cash', kind: 'card', institution: 'citi', balance: 0, rewards: [{ percent: 2 }] }] } } }, run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] });
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-bestcards li', { timeout: 5000 });
    const rows = await page.$$eval('.fx-bestcards li', (l) => l.map((e) => [...e.querySelectorAll('.fx-recname > *, .fx-bestpct')].map((x) => x.textContent).join('/')));
    if (rows.join() !== 'Eating out/Amex Gold/4%,Groceries/Amex Gold/4%,Everything else/Citi Double Cash/2%') throw new Error('rows: ' + rows);
    await page.locator('.fx-bestcards').scrollIntoViewIfNeeded();
    if (process.env.SMOKE_SHOTS) await page.locator('.fx-bestcards').screenshot({ path: `${process.env.SMOKE_SHOTS}/bestcards-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
    // At the till: a grocer on the wrong card says which gives more, and one tap pays with it.
    await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
    await finTab(page, 'Transactions', { timeout: 5000 });
    if (size) await finAdd(page, 'Add a transaction', { timeout: 5000 }); else await page.click('#finRoot .fx-addsplit > .btn');
    await page.fill('.txform input[aria-label="Paid to"]', 'Kroger');
    await page.selectOption('.txform select[aria-label="Paid from"]', 'flat');
    await page.waitForSelector('.fx-better button:text-is("Amex Gold gives 4% back")', { timeout: 5000 });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/better-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('.fx-better button');
    if (await page.inputValue('.txform select[aria-label="Paid from"]') !== 'gold') throw new Error('not switched');
    if (await page.$('.fx-better')) throw new Error('still offered on the best card');
    // Neither is better there: the flat one is, and it isn't offered on itself.
    await page.fill('.txform input[aria-label="Paid to"]', 'Shell');
    await page.waitForSelector('.fx-better button:text-is("Citi Double Cash gives 2% back")', { timeout: 5000 });
  } })),
  { name: 'Finances: Accounts and Net worth show whose are picked, and keep the choice', screen: 'finances', mock: { finances: financesTwo }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const names = () => page.locator('#finRoot .fx-acctgroup li strong').allTextContents();
    const pick = (t) => page.click(`#finRoot .fx-whose [role=radio]:text-is("${t}")`, { timeout: 5000 });
    const every = (await names()).length;
    await pick(first.name);
    if ((await names()).join() !== 'Fidelity 401(k)') throw new Error(`${first.name}'s: ${await names()}`);
    // The figures on top are of the accounts shown, not of them all.
    const sum = (await page.textContent('#finRoot .fx-acctsum .fx-tiles')).replace(/\s+/g, '');
    if (sum !== 'Youown$38,500Youowe$0Together$38,500') throw new Error(`${first.name}'s on top: ${sum}`);
    // And its title says whose they are.
    const said = async (t) => { const now = (await page.textContent('#finRoot .fx-acctsum h2, #finRoot .fx-acctsum h3')).trim(); if (now !== t) throw new Error(`titled ${now}, not ${t}`); };
    await said(`${first.name}’s accounts`);
    await pick('Shared');
    await said('Shared accounts');
    if ((await names()).length !== every - 2) throw new Error(`shared: ${await names()}`);
    await pick(second.name);
    await finTab(page, 'Accounts');
    await page.waitForSelector(`#finRoot .fx-whose [role=radio][aria-checked=true]:text-is("${second.name}")`, { timeout: 5000 });
    if (await page.locator('#finRoot li strong:text-is("Fidelity 401(k)")').count()) throw new Error('Net worth lists the other person’s');
    await pick('All');
    await said('All accounts');
    await page.waitForSelector('#finRoot li strong:text-is("Fidelity 401(k)")', { timeout: 5000 });
  } },
  ...['Accounts', 'Net worth', 'Pay', 'Pay › More'].map((tab) => ({ name: `The phone: whose accounts and shared bills fit, ${tab}`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { finances: financesTwo }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, tab, { timeout: 5000 });
    await page.locator({ Pay: '.fx-foretable', 'Pay › More': '.fx-fair' }[tab] || '.fx-whose').scrollIntoViewIfNeeded({ timeout: 5000 });
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (wide > 0) throw new Error(`the page scrolls sideways by ${wide}`);
    // A name keeps its words whole: "Chase Checking" on two lines at most, never a few letters a line.
    if (tab === 'Accounts') {
      const cut = await page.evaluate(() => [...document.querySelectorAll('#finRoot .fx-acctgroup li strong')].filter((n) => n.getBoundingClientRect().height > 2.6 * parseFloat(getComputedStyle(n).fontSize) * 1.35 || n.parentElement.clientWidth < 100).map((n) => n.textContent));
      if (cut.length) throw new Error(`names squeezed: ${cut.join(', ')}`);
    }
    // The forecast keeps its headings on a phone, two columns at least, each figure whole.
    if (tab === 'Pay') {
      const heads = await page.$$eval('.fx-foretable thead th', (hs) => hs.filter((h) => h.offsetHeight > 0).map((h) => h.textContent));
      if (heads.length < 3 || !heads[0].startsWith('Now') || !heads[1].startsWith('Nov 6')) throw new Error(`the forecast's columns: ${heads}`);
      const cut = await page.$$eval('.fx-foretable td .fx-amount', (as) => as.filter((a) => a.getBoundingClientRect().left < a.closest('td').getBoundingClientRect().left - 1).map((a) => a.textContent));
      if (cut.length) throw new Error(`figures cut: ${cut}`);
    }
  } })),
  { name: 'Finances: no Whose with no account marked, nor in the form for one person', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.slice(0, 1) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-acctgroup', { timeout: 5000 });
    if (await page.locator('.fx-whose').count()) throw new Error('whose is asked for nobody');
    await finTab(page, 'Pay › More');
    if (await page.locator('.fx-fair').count()) throw new Error('one person has bills split');
  } },
  { name: 'Finances: shared bills split evenly, or by income, and the parts add up', screen: 'finances', mock: { finances: financesTwo }, run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    const parts = async () => (await page.locator('.fx-fair li').allTextContents()).map((t) => +t.replace(/,/g, '').match(/\$([\d.]+)/)[1]);
    await page.waitForSelector('.fx-fair', { timeout: 5000 });
    const even = await parts();
    if (even.length !== 2 || Math.abs(even[0] - even[1]) > 0.011) throw new Error(`evenly: ${even}`);
    await page.click('.fx-fair [role=radio]:text-is("By income")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    if (saved.split !== 'income' || saved.accounts.length !== financesTwo.plan.accounts.length) throw new Error(`saved ${saved.split}, ${saved.accounts.length} accounts`);
    await page.waitForFunction(() => { const t = [...document.querySelectorAll('.fx-fair li .muted')].map((x) => x.textContent); return t.length && t[0] !== '50%'; }, null, { timeout: 5000 });
    const by = await parts();
    if (Math.abs(by[0] + by[1] - even[0] - even[1]) > 0.011) throw new Error(`the parts no longer add up: ${even} then ${by}`);
  } },
  // Accounts, a page of its own, in the sidebar's groups: each account's balance, when it was
  // updated (in yellow once over a month), and a line of its last 90 days; a click opens its page, under Accounts.
  // Not Net worth: no What you own there.
  { name: 'Finances: Accounts lists each account by group, when it was updated and its trend, and opens its page', screen: 'finances',
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'k401' ? { ...a, updated: '2026-09-10' } : a)) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const list = page.locator('#finRoot .fx-accounts');
    await list.waitFor({ timeout: 5000 });
    const heads = (await list.locator('.fx-acctgroup h2').allTextContents()).map((t) => t.replace(/\s+/g, ' ').trim());
    const order = ['Cash', 'Credit cards', 'Investments', 'Home & car', 'Loans'];
    if (heads.length !== order.length || heads.some((h, i) => !h.startsWith(order[i]))) throw new Error(`the groups: ${heads.join(' | ')}`);
    const row = (name) => list.locator(`li:has(strong:text-is("${name}"))`);
    if ((await row('Chase Checking').locator('.muted').textContent()).trim() !== 'Today') throw new Error(`checking: ${await row('Chase Checking').textContent()}`);
    const old = row('Fidelity 401(k)').locator('.warn');
    if (!(await old.count()) || (await old.textContent()).trim() !== 'Sep 10') throw new Error(`the old one isn't marked: ${await row('Fidelity 401(k)').textContent()}`);
    if (!(await row('Chase Checking').locator('svg.spark').count())) throw new Error('no trend line');
    if (!(await row('Chase Checking').textContent()).includes('$2,512.40')) throw new Error(`checking's balance: ${await row('Chase Checking').textContent()}`);
    if (await page.locator('#finRoot .fx-moved, #finRoot .fx-worthchart').count()) throw new Error('Net worth shows on Accounts');
    await row('Chase Checking').locator('.rowopen').click();
    await page.locator('#finRoot .fx-account h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    const back = (await page.textContent('#shellNav button.back')).trim();
    if (back !== 'Accounts') throw new Error(`the back button: ${back}`);
    if ((await finAt(page)) !== 'Accounts') throw new Error(`the menu marks ${await finAt(page)}`);
    await page.click('#shellNav button.back');
    await list.waitFor({ timeout: 5000 });
  } },
  // The owner (Dec 23): the accounts in their own order. A kind or an account is dragged by its handle or moved a place by an
  // arrow; the sidebar follows, the plan's own list stays as it was, and Undo and Reset put it back.
  { name: 'Finances: accounts and their kinds are put in your own order, and the sidebar follows', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const names = (sel) => page.locator(sel).evaluateAll((all) => all.map((e) => e.textContent.trim()));
    const saved = () => page.evaluate(() => (window.__MOCK.financesSaved || []).at(-1));
    const is = async (what, got, want) => { if (JSON.stringify(await got()) !== JSON.stringify(want)) await page.waitForTimeout(300); const now = await got(); if (JSON.stringify(now) !== JSON.stringify(want)) throw new Error(`${what}: ${JSON.stringify(now)}, not ${JSON.stringify(want)}`); };
    const rows = () => names('#finRoot .fx-moveacct'), kinds = () => names('#finRoot .fx-movename');
    await page.click('#finRoot .fx-acctsum button:text-is("Arrange")');
    await page.waitForSelector('#finRoot .fx-movegroups');
    if (await page.locator('#finRoot .fx-acctsum, #finRoot .fx-acctgroup').count()) throw new Error('the page’s own cards are still there');
    await assertCleanLayout(page);
    const usual = await kinds(), first = await rows();
    if (await page.isEnabled('#finRoot .fx-arrange button:text-is("Reset to the usual")')) throw new Error('Reset is offered with nothing moved');
    await page.click('#finRoot button[aria-label="Move BofA Savings up"]');
    await is('the accounts', rows, ['BofA Savings', 'Chase Checking', ...first.slice(2)]);
    // At the top, its Up is off and the keyboard stays on the row.
    const on = await page.evaluate(() => document.activeElement?.getAttribute('aria-label'));
    if (on !== 'Move BofA Savings') throw new Error(`the keyboard is on ${on}`);
    await page.keyboard.press('ArrowUp');
    await is('past the top', rows, ['BofA Savings', 'Chase Checking', ...first.slice(2)]);
    const at = await saved();
    if (at.accounts.map((a) => a.id).join() !== (await page.evaluate(() => window.__MOCK.finances.plan.accounts.map((a) => a.id).join()))) throw new Error('the plan’s own list moved');
    if (at.accounts.find((a) => a.kind === 'checking' || a.kind === 'savings').name !== 'Chase Checking') throw new Error('the plan reads another checking');
    // A kind, dragged over the one above it.
    const grip = await page.locator('#finRoot button[aria-label="Move Credit cards"]').boundingBox(), top = await page.locator('#finRoot button[aria-label="Move Cash"]').boundingBox();
    await page.mouse.move(grip.x + 8, grip.y + 8); await page.mouse.down();
    await page.mouse.move(grip.x + 8, grip.y - 20, { steps: 4 }); await page.mouse.move(top.x + 8, top.y - 4, { steps: 6 });
    if (await page.locator('#finRoot .fx-movegroup.held').count() !== 1) throw new Error('the kind held isn’t raised');
    await page.mouse.up();
    await is('the kinds', kinds, ['Credit cards', 'Cash', ...usual.slice(2)]);
    await is('the sidebar', () => names('#finNav .fx-balance:not(.total) .fx-legendlabel'), ['Credit cards', 'Cash', ...usual.slice(2)]);
    await is('the sidebar’s accounts', async () => (await names('#finNav .fx-balname')).slice(0, 4), ['Chase Freedom', 'Amex Gold', 'BofA Savings', 'Chase Checking']);
    await page.click('#finRoot .fx-arrange button:text-is("Undo")');
    await is('Undo', kinds, usual);
    await page.click('#finRoot button[aria-label="Move Loans up"]');
    await page.click('#finRoot .fx-arrange button:text-is("Done")');
    await is('the page', async () => (await names('#finRoot .fx-acctgroup h2')).map((t) => t.replace(/\$.*/, '')), ['Cash', 'Credit cards', 'Investments', 'Loans', 'Home & car']);
    await page.click('#finRoot .fx-acctsum button:text-is("Arrange")');
    await page.click('#finRoot .fx-arrange button:text-is("Reset to the usual")');
    await is('Reset', kinds, usual); await is('Reset’s accounts', rows, first);
    if ((await saved()).accountOrder.length) throw new Error('Reset kept an order');
  } },
  { name: 'The phone: an account is dragged to its place', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .fx-acctsum button:text-is("Arrange")');
    await assertCleanLayout(page);
    const grip = page.locator('#finRoot button[aria-label="Move Roth IRA"]'), over = page.locator('#finRoot button[aria-label="Move Robinhood"]');
    await grip.evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const a = await grip.boundingBox(), b = await over.boundingBox();
    if (a.height < 38) throw new Error(`the handle is ${a.height}px tall`);
    await page.mouse.move(a.x + 10, a.y + 20); await page.mouse.down(); await page.mouse.move(b.x + 10, b.y + 6, { steps: 6 }); await page.mouse.up();
    const list = await page.locator('#finRoot ul[aria-label="Investments"] .fx-moveacct').allTextContents();
    if (list.join() !== 'Roth IRA,Robinhood,Fidelity 401(k)') throw new Error(`Investments: ${list.join()}`);
    // From anywhere on the row, by a finger held a moment; one that moves at once scrolls, and moves nothing.
    const names = () => page.locator('#finRoot ul[aria-label="Investments"] .fx-moveacct').allTextContents();
    const finger = (hold) => page.evaluate(async (ms) => {
      const row = (n) => [...document.querySelectorAll('#finRoot .fx-moverow')].find((r) => r.textContent.includes(n)).getBoundingClientRect();
      const from = row('Fidelity 401(k)'), to = row('Roth IRA'), x = from.left + from.width / 2, y = from.top + from.height / 2;
      const send = (type, at, on = window) => on.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 7, pointerType: 'touch', button: 0, clientX: x, clientY: at }));
      send('pointerdown', y, document.elementFromPoint(x, y));
      await new Promise((r) => setTimeout(r, ms));
      for (let i = 1; i <= 5; i++) { send('pointermove', y + ((to.top + 4 - y) * i) / 5); await new Promise((r) => requestAnimationFrame(r)); }
      send('pointerup', to.top + 4);
    }, hold);
    await finger(0);
    if ((await names()).join() !== 'Roth IRA,Robinhood,Fidelity 401(k)') throw new Error(`a scroll moved an account: ${(await names()).join()}`);
    await finger(350);
    if ((await names()).join() !== 'Fidelity 401(k),Roth IRA,Robinhood') throw new Error(`held and dragged: ${(await names()).join()}`);
  } },
  { name: 'The phone: one allowed only to look has no Arrange on Accounts', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-acctsum');
    if (await page.locator('#finRoot button:text-is("Arrange")').count()) throw new Error('Arrange shows');
  } },
  // An account's page: every transaction with the balance after it (newest first, Show more for the rest), what's coming
  // up from it in the next month, and a card's next payment beside its balance. Its old Latest transactions is gone.
  { name: 'Finances: an account’s page has a register with the balance after each, and what’s coming up', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .fx-accounts li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const acct = page.locator('#finRoot .fx-account');
    const reg = acct.locator('.fx-register');
    await reg.waitFor({ timeout: 5000 });
    if (!(await reg.locator('h2').textContent()).startsWith('Transactions')) throw new Error(`its title: ${await reg.locator('h2').textContent()}`);
    if (await acct.locator('h2:text-is("Latest transactions")').count()) throw new Error('Latest transactions is still there');
    const rows = (await reg.locator('li').allTextContents()).map((t) => t.replace(/\s+/g, ' '));
    // Newest first: Shell on Oct 28 leaves $2,512.40; the Roth IRA before it $2,560.60; the paycheck $2,810.60; Trader Joe's $410.60.
    const want = [['Shell', '$2,512.40'], ['Roth IRA', '$2,560.60'], ["Jordan's paycheck", '$2,810.60'], ["Trader Joe's", '$410.60'], ['Verizon', '$474.35']];
    if (rows.length !== want.length || want.some(([p, b], i) => !rows[i].includes(p) || !rows[i].includes(b))) throw new Error(`the register: ${rows.join(' | ')}`);
    const coming = acct.locator('.fx-acctcoming');
    await coming.waitFor({ timeout: 5000 });
    // The first six, then Show all for the rest of the month.
    if ((await coming.locator('li').count()) !== 6) throw new Error(`${await coming.locator('li').count()} coming up at first`);
    await coming.locator('button:has-text("Show all")').click();
    if (await coming.locator('button:has-text("Show all")').count()) throw new Error('Show all stays');
    const ahead = (await coming.locator('li').allTextContents()).map((t) => t.replace(/\s+/g, ' '));
    for (const [n, a] of [['Mortgage', '−$1,845.00'], ['Savings', '−$200.00'], ['Chase Freedom', '−$1,324.65']]) if (!ahead.some((r) => r.includes(n) && r.includes(a))) throw new Error(`no ${n} ${a} coming up: ${ahead.join(' | ')}`);
    // A card: when it's next paid and how much, beside what it owes; its payoff coming up as money in.
    await page.click('#shellNav button.back .backlabel:text-is("Accounts")');
    await page.click('#finRoot .fx-accounts li:has(strong:text-is("Chase Freedom")) .rowopen', { timeout: 5000 });
    await acct.locator('h2:text-is("Chase Freedom")').waitFor({ timeout: 5000 });
    const due = (await acct.locator('.fx-acctbalance .fx-acctdue').textContent()).replace(/\s+/g, ' ').trim();
    if (!due.includes('Due Nov 21') || !due.includes('$1,324.65')) throw new Error(`its due: ${due}`);
    const card = (await acct.locator('.fx-register li').allTextContents()).map((t) => t.replace(/\s+/g, ' '));
    if (!card[0]?.includes('Costco') || !card[0].includes('$1,240.55') || !card[1]?.includes('$1,154.45')) throw new Error(`the card's register: ${card.join(' | ')}`);
    if (!(await acct.locator('.fx-acctcoming li:has-text("Chase Freedom")').textContent()).includes('+$1,324.65')) throw new Error('its payoff is not money in');
    // On a phone its three figures (due, came in, went out) share one row.
    await page.setViewportSize({ width: 390, height: 844 });
    const ends = await acct.locator('.fx-acctmonth > div').evaluateAll((l) => l.map((e) => Math.round(e.getBoundingClientRect().bottom)));
    if (ends.length !== 3 || new Set(ends).size !== 1) throw new Error(`a card's figures aren't in one row on a phone: ${ends}`);
  } },
  { name: 'Finances: a long register shows 25, then more', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: Array.from({ length: 60 }, (_, i) => ({ id: 'n' + i, date: `2026-10-${String(1 + (i % 28)).padStart(2, '0')}`, account: 'chk', amount: -10, payee: 'Costco', category: 'Groceries' })) } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .fx-accounts li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const reg = page.locator('#finRoot .fx-register');
    await reg.waitFor({ timeout: 5000 });
    if ((await reg.locator('li').count()) !== 25) throw new Error(`${await reg.locator('li').count()} shown`);
    await reg.locator('button:text-is("Show more")').click();
    if ((await reg.locator('li').count()) !== 60) throw new Error(`${await reg.locator('li').count()} after Show more`);
    if (await reg.locator('button:text-is("Show more")').count()) throw new Error('Show more with all shown');
  } },
  // The sidebar: an account opens its own page (a group still opens Net worth on it), and Accounts the Accounts screen.
  { name: 'The sidebar: an account opens its page, Accounts the list', screen: 'finances', run: async (page) => {
    await page.click('#finNav .fx-balacct:has-text("Robinhood")', { timeout: 5000 });
    await page.locator('#finRoot .fx-account h2:text-is("Robinhood")').waitFor({ timeout: 5000 });
    if (await page.locator('#finRoot .fx-groupcard').count()) throw new Error('Net worth opened on the group');
    await page.click('#finNav button.fx-balhead', { timeout: 5000 });
    await page.locator('#finRoot .fx-accounts').waitFor({ timeout: 5000 });
    if ((await finAt(page)) !== 'Accounts') throw new Error(`the menu marks ${await finAt(page)}`);
  } },
  // Clicking an account on Net worth opened the form to update its balance and logo. It opens the
  // account's own page: its balance and a chart of it, its latest transactions, and Update balance and Edit as buttons;
  // Back goes back to Net worth.
  { name: 'Finances: an account opens its own page, with its chart and latest transactions', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const acct = page.locator('#finRoot .fx-account');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    if (await page.locator('#finSheet:not([hidden])').count()) throw new Error('the balance form opened instead of the page');
    // Under Accounts now, wherever it was opened from.
    const seg = await finAt(page);
    if (seg !== 'Accounts') throw new Error(`the page marked is ${seg}`);
    for (const b of ['Update balance', 'Edit']) if (!(await acct.locator(`button:text-is("${b}")`).count())) throw new Error(`no ${b}`);
    if (!(await acct.locator('figure.fx-area[aria-label*="Chase Checking"]').count())) throw new Error('no chart of its balance');
    const rows = await acct.locator('.fx-acctlatest li').count();
    if (rows < 3) throw new Error(`${rows} transactions`);
    // Edit opens its form, as the row used to.
    await acct.locator('button:text-is("Edit")').click();
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.keyboard.press('Escape');
    // All of them, its ↗ (as the Dashboard's Latest transactions): Transactions, that account picked.
    await acct.locator('.fx-acctlatest button.fx-icon[aria-label="Open Chase Checking\'s transactions"]').click();
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Transactions")', { timeout: 5000 });
    const picked = await page.evaluate(() => [...document.querySelectorAll('#finRoot select')].map((s) => s.selectedOptions[0]?.textContent || '').join('|'));
    if (!picked.includes('Chase Checking')) throw new Error(`Transactions opened on ${picked}`);
    // Back: the account's page, then Accounts.
    await page.keyboard.press('Meta+BracketLeft');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 3000 });
    await page.keyboard.press('Meta+BracketLeft');
    await page.waitForSelector('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 3000 });
  } },
  // Their share of the mortgage goes as a Zelle payment to the person they share it with, and the
  // loan's page should say what's left, and link those payments to it. A loan's page: its share still owed, its
  // payment each month, rate and payoff; the payments linked to it; one over the plan's payment asked about each
  // time; Link a payment… links another, and the same payee's next ones are offered by themselves.
  { name: 'Finances: a loan’s page lists the payments linked to it, and links another', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'z1', date: '2026-10-01', account: 'chk', amount: -1845, payee: 'Zelle to Sam', category: 'Housing', payment: 'mortgagepay' },
    { id: 'z2', date: '2026-09-01', account: 'chk', amount: -1945, payee: 'Zelle to Sam', category: 'Housing', payment: 'mortgagepay' },
    { id: 'z3', date: '2026-10-29', account: 'chk', amount: -1845, payee: 'Zelle to Sam', category: 'Housing' }] } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Mortgage"))', { timeout: 5000 });
    const loan = page.locator('#finRoot .fx-account .fx-loan');
    await loan.waitFor({ timeout: 5000 });
    const facts = await loan.locator('.fx-loanfacts').textContent();
    for (const w of ['$1,845.00', 'Paid off']) if (!facts.includes(w)) throw new Error(`the loan's facts: ${facts}`);
    const linked = page.locator('#finRoot .fx-loanlinked');
    await linked.locator('li:has-text("Oct 1")').waitFor({ timeout: 5000 });
    // $100 over the plan's payment: asked about, with Count it and Not this one.
    const over = linked.locator('li:has-text("Sep 1")');
    if (!(await over.textContent()).includes('$100.00 more')) throw new Error(`the one over: ${await over.textContent()}`);
    await over.locator('button:text-is("Count it")').click();
    await page.waitForFunction(() => (window.__MOCK.ledgerSaved || []).length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.ledgerSaved[0].transactions.find((t) => t.id === 'z2'));
    if (!saved.extra || saved.payment !== 'mortgagepay') throw new Error(`Count it saved ${JSON.stringify(saved)}`);
    await page.waitForFunction(() => !document.querySelector('#finRoot .fx-loanlinked li button[aria-label*="Count it"], #finRoot .fx-loanlinked li:has(button) .fx-loanask'), null, { timeout: 5000 }).catch(() => {});
    // The Zelle on Oct 29 isn't linked: offered, from the same payee as the linked ones; Link links it.
    const offer = page.locator('#finRoot .fx-loanoffer li:has-text("Oct 29")');
    await offer.waitFor({ timeout: 5000 });
    await offer.locator('button:text-is("Link")').click();
    await page.waitForFunction(() => (window.__MOCK.ledgerSaved || []).length === 2, null, { timeout: 5000 });
    const z3 = await page.evaluate(() => window.__MOCK.ledgerSaved[1].transactions.find((t) => t.id === 'z3'));
    if (z3.payment !== 'mortgagepay') throw new Error(`Link saved ${JSON.stringify(z3)}`);
    // Link a payment…: the outgoing ones not linked to anything, each with Link.
    await page.click('#finRoot .fx-loanlinked button:text-is("Link a payment…")');
    await page.waitForSelector('#finRoot .fx-loanpick li:has-text("Trader Joe")', { timeout: 5000 });
  } },
  // An investment account's page is its holdings: a share count typed over is a buy, or its newest buy put right.
  { name: 'Finances: an investment account’s page has its holdings, and their share counts change there', screen: 'finances', run: async (page) => {
    const roth = await page.evaluate(() => window.__MOCK.finances.plan.accounts.filter((a) => a.holdings?.length).map((a) => ({ id: a.id, name: a.name, holdings: a.holdings }))[0]);
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click(`#finRoot .fx-acctgroup .rowopen:has(strong:text-is("${roth.name}"))`, { timeout: 5000 });
    const held = page.locator('#finRoot .fx-account .fx-acctholdings');
    await held.waitFor({ timeout: 5000 });
    const names = await held.locator('.fx-holdwho strong').allTextContents();
    for (const h of roth.holdings) if (!names.includes(h.symbol)) throw new Error(`no ${h.symbol} in ${names}`);
    if (await page.locator('#finRoot .fx-register').count()) throw new Error('an empty list of transactions under the holdings');
    const h = roth.holdings[0];
    await held.locator(`.fx-holdbtn:has(strong:text-is("${h.symbol}"))`).click();
    await held.locator('button:text-is("Change shares")').click();
    const form = held.locator('form.fx-sharecount');
    await form.locator('label:has-text("Shares you hold now") input').fill(String(h.shares + 2));
    await form.locator('button:text-is("Bought 2")').waitFor({ timeout: 3000 });
    await form.locator('label:has-text("What you paid in all") input').fill('500');
    await assertCleanLayout(page);
    await form.locator('button:text-is("Save")').click();
    await page.waitForFunction(() => (window.__MOCK.investAdded || []).length === 1, null, { timeout: 5000 });
    const added = await page.evaluate(() => window.__MOCK.investAdded[0]);
    if (added.account !== roth.id || added.symbol !== h.symbol || added.shares !== 2 || added.total !== 500 || added.sold || !added.dataSource) throw new Error(`added ${JSON.stringify(added)}`);
    // Counted wrong: no buy is added, the newest one is put right.
    await held.locator('button:text-is("Change shares")').click();
    const now = Number(await form.locator('label:has-text("Shares you hold now") input').inputValue());
    await form.locator('label:has-text("Shares you hold now") input').fill(String(now - 1));
    await form.locator('button:text-is("Wrong count")').click();
    if (await form.locator('label:has-text("What you got in all")').count()) throw new Error('a wrong count asks what was paid');
    const before = await page.evaluate((s) => window.__MOCK.investTrades.filter((t) => t.symbol === s).reduce((n, t) => n + t.shares, 0), h.symbol);
    await form.locator('button:text-is("Save")').click();
    await form.waitFor({ state: 'detached', timeout: 5000 });
    const after = await page.evaluate((s) => window.__MOCK.investTrades.filter((t) => t.symbol === s).reduce((n, t) => n + t.shares, 0), h.symbol);
    if (Math.abs(before - 1 - after) > 1e-6) throw new Error(`${before} shares bought, then ${after}`);
    if (await page.evaluate(() => window.__MOCK.investAdded.length) !== 1) throw new Error('a wrong count added a sale');
  } },
  // A checking account's transactions are worked with on its page: searched, opened, and added to it.
  { name: 'Finances: an account’s transactions are searched and added on its page', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions, ...Array.from({ length: 8 }, (_, i) => ({ id: `more${i}`, date: `2026-09-1${i}`, account: 'chk', amount: -5 - i, payee: 'Kroger', category: 'Groceries' }))] } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Amex Gold")) .rowopen, #finRoot .finbody li:has(strong:text-is("BofA Savings")) .rowopen', { timeout: 5000 });
    const name = await page.locator('#finRoot .fx-account h2').first().textContent();
    await page.click('#finRoot .fx-register button:text-is("Add")');
    await page.waitForSelector('#finSheet:not([hidden]) .finform', { timeout: 5000 });
    const picked = await page.evaluate(() => [...document.querySelectorAll('#finSheet select')].map((s) => s.selectedOptions[0]?.textContent || '').join('|') + document.querySelector('#finSheet').textContent);
    if (!picked.includes(name)) throw new Error(`the form is not on ${name}`);
    await page.keyboard.press('Escape');
    await page.click('#finNav .fx-balacct:has-text("Chase Checking")');
    const reg = page.locator('#finRoot .fx-register');
    const all = await reg.locator('li').count();
    await reg.locator('input[type=search]').fill('trader');
    await page.waitForFunction((n) => { const r = document.querySelectorAll('#finRoot .fx-register li'); return r.length > 0 && r.length < n && [...r].every((x) => /trader/i.test(x.textContent)); }, all, { timeout: 5000 });
    await reg.locator('input[type=search]').fill('zzzz');
    await reg.locator(':text-is("Nothing found.")').waitFor({ timeout: 3000 });
  } },
  // The account a collection is kept in shows its cards: each opens its page, and Add a card puts one there.
  { name: 'Finances: a collection’s account shows its cards', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, pokemon], collection } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .rowopen:has(strong:text-is("Pokémon cards"))', { timeout: 5000 });
    const cards = page.locator('#finRoot .fx-account .fx-acctcards');
    await cards.waitFor({ timeout: 5000 });
    if ((await cards.locator('li').count()) !== collection.length) throw new Error('not every card');
    if (await page.locator('#finRoot .fx-register').count()) throw new Error('an empty list of transactions under the cards');
    await assertCleanLayout(page);
    await cards.locator('button:text-is("Add a card")').click();
    await page.waitForSelector('#finSheet:not([hidden]) .finform', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await cards.locator('li button:has-text("Ember Fox")').click();
    await page.locator('#finRoot .fx-card h2:text-is("Ember Fox")').waitFor({ timeout: 5000 });
  } },
  { name: 'The phone, view only: an account’s page has nothing to change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const acct = page.locator('#finRoot .fx-account');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    if (await acct.locator('button:text-is("Edit"), button:text-is("Update balance")').count()) throw new Error('a view-only phone can change it');
    if (!(await acct.locator('.fx-acctlatest li').count())) throw new Error('no latest transactions');
  } },
  { name: 'The phone: Accounts is the list, with no sideways table under it', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-accounts', { timeout: 5000 });
    if (await page.$('#finRoot .finpost')) throw new Error('the paycheck-by-paycheck table is still there; the Forecast has it');
  } },
  // An account kept in euros, at $1.10: Update balances asks for it in euros, Net worth shows both, and the rate is kept in
  // Pay › Paydays and money (one of nothing or less refused); with no such account there is no rate to set.
  { name: 'Finances: an account in euros in Update balances, Net worth, and the rates', screen: 'finances', mock: {
    finances: { ...finances, start: { ...finances.start, sav: 7150 }, plan: { ...finances.plan, rates: { EUR: 1.1 }, accounts: finances.plan.accounts.map((a) => (a.id === 'sav' ? { ...a, currency: 'EUR' } : a)) } },
  }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    if ((await page.inputValue('#bal-sav')) !== '6500') throw new Error(`BofA Savings starts at ${await page.inputValue('#bal-sav')}`);
    await page.waitForSelector('#finSheet li:has(#bal-sav) .moneyfield > span:text-is("€")', { timeout: 5000 });
    await page.waitForSelector('#finSheet li:has(#bal-sav) small:has-text("expected €6,500.00")', { timeout: 5000 });
    await page.fill('#bal-sav', '6600');
    await page.waitForSelector('#finSheet li:has(#bal-sav) small:has-text("+€100.00")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.accounts.find((a) => a.id === 'sav').balance !== 6600 || plan.accounts.find((a) => a.id === 'chk').balance !== 2512.4) throw new Error(`saved ${JSON.stringify(plan.accounts.slice(0, 2))}`);
    await finTab(page, 'Accounts');
    await page.waitForSelector('.fin li:has-text("BofA Savings") .line:has-text("€6,500.00")', { timeout: 5000 });
    await finTab(page, 'Pay › More');
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('.finrates label:has-text("1 EUR is"):has-text("BofA Savings")', { timeout: 5000 });
    if ((await page.inputValue('.finrates input[aria-label="1 EUR in USD"]')) !== '1.1') throw new Error('the rate is not shown');
    await page.fill('.finrates input[aria-label="1 EUR in USD"]', '0');
    await page.press('.finrates input[aria-label="1 EUR in USD"]', 'Tab');
    await page.waitForSelector('.finrates .formerr:has-text("Type how many USD one EUR is.")', { timeout: 5000 });
    const before = await page.evaluate(() => window.__MOCK.financesSaved.length);
    await page.fill('.finrates input[aria-label="1 EUR in USD"]', '1.2');
    await page.press('.finrates input[aria-label="1 EUR in USD"]', 'Tab');
    await page.waitForFunction((n) => window.__MOCK.financesSaved.length === n + 1, before, { timeout: 5000 });
    plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.rates?.EUR !== 1.2 || (plan.currency || 'USD') !== 'USD') throw new Error(`rates ${JSON.stringify(plan.rates)} ${plan.currency}`);
    if (await page.$('.finrates .formerr')) throw new Error('the problem stayed');
  } },
  { name: 'Finances: with every account in one currency, no rates are asked for', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('.finsettings', { timeout: 5000 });
    if (await page.$('.finrates')) throw new Error('rates asked for with no account in another currency');
  } },
  // Loans on Net worth: each read to zero (what goes to it a month, the month it is paid off), and the one picked charted to zero.
  { name: 'Finances: loans read to zero, and charted', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Mortgage"):has-text("$1,845.00 a month: paid off Oct 2039")', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Toyota Financial"):has-text("$412.00 a month: paid off Feb 2029")', { timeout: 5000 });
    await page.waitForSelector('.fx-loanchart h3:text-is("Mortgage, to zero")', { timeout: 5000 });
    await page.click('.fx-loanchart [role=radio]:text-is("Toyota Financial")');
    await page.waitForSelector('.fx-loanchart h3:text-is("Toyota Financial, to zero")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-loanchart table.sr tbody tr', (rs) => rs.map((r) => r.textContent));
    if (rows.join(' | ') !== 'Dec 2026$10,416.00 | Dec 2027$5,472.00 | Dec 2028$528.00 | Feb 2029$0.00') throw new Error(`the car loan's years: ${rows.join(' | ')}`);
    if (await page.$('.fx-loansdone')) throw new Error('a paid-off list with every loan owing');
  } },
  // A payment that does not keep up with the interest, or none at all, in amber; a loan owing nothing under Paid off, uncharted.
  { name: 'Finances: a loan never paid off at its payment, and one paid off', screen: 'finances', mock: { finances: { ...finances, loans: [{ account: 'mortgage', balance: 287400, rate: 6.25, monthly: 1400, never: true }, { account: 'carloan', balance: 0, monthly: 0 }] } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Mortgage") .fx-warn:text-is("$1,400.00 a month does not keep up with its interest · 6.25% a year")', { timeout: 5000 });
    await page.waitForSelector('.fx-loans h3.fx-loansdone + ul li:has-text("Toyota Financial"):has-text("Paid off")', { timeout: 5000 });
    if (await page.$('.fx-loanchart')) throw new Error('a loan never paid off was charted to zero');
  } },
  // A car read from its purchase: Net worth says what it cost and when; its form keeps the purchase, and a new one needs its day.
  { name: "Finances: a car's worth read from what it cost and when", screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-acctgroup li:has-text("RAV4") [title="Bought for $32,000, Mar 2022"]:has-text("equity")', { timeout: 5000 });
    if (await page.locator('.fx-acctgroup li:has-text("RAV4") :text("ought for")').count()) throw new Error("the car's line still spells out its purchase");
    await acctForm(page, '.fx-acctgroup li:has-text("RAV4") button');
    if ((await page.inputValue('#finSheet label:has-text("Bought for") input')) !== '32000' || (await page.inputValue('#finSheet label:has-text("Bought on") input')) !== '2022-03-15' || (await page.inputValue('#finSheet label:has-text("How it holds its value") select')) !== 'holds') throw new Error('the purchase is not in the form');
    await page.waitForSelector('#finSheet .formsub:has-text("At its age it is worth about $"):has-text("falls from the day you type it")', { timeout: 5000 });
    await page.selectOption('#finSheet label:has-text("How it holds its value") select', 'fast');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let car = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).accounts.find((a) => a.id === 'rav4'));
    if (car.bought !== 32000 || car.boughtOn !== '2022-03-15' || car.holds !== 'fast' || car.balance !== 18500) throw new Error(`saved ${JSON.stringify(car)}`);
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Car"))');
    await page.fill('#finSheet label:has-text("Name") input', 'Civic');
    await page.fill('#finSheet label:has-text("Bought for") input', '25000');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Pick the day it was bought, or leave what it cost empty.")', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Bought on") input', '2025-06-01');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    car = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).accounts.find((a) => a.name === 'Civic'));
    if (car?.bought !== 25000 || car.boughtOn !== '2025-06-01' || car.holds || car.balance !== 0) throw new Error(`saved ${JSON.stringify(car)}`);
  } },
  // Pay more: an extra amount a paycheck on the loan picked, and every debt (a card carrying a balance too) paid down two ways.
  { name: 'Finances: pay more on a loan, highest rate or smallest balance first', screen: 'finances', mock: { finances: { ...finances, loans: ratedLoans } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-loans h2:text-is("Loans and cards carrying a balance")', { timeout: 5000 });
    await page.waitForSelector('.fx-paymore [role=status]:has-text("Nothing is saved")', { timeout: 5000 });
    // Nothing typed, no figure a month: not "about $0.00 a month".
    if (/about/.test(await page.textContent('.fx-paymore label'))) throw new Error(`with nothing typed: ${await page.textContent('.fx-paymore label')}`);
    await page.fill('.fx-paymore input[aria-label="More a paycheck"]', '100');
    await page.waitForSelector('.fx-paymore label:has-text("(about $306.96 a month)")', { timeout: 5000 });
    await page.waitForSelector('.fx-paymore [role=status]:text-is("Mortgage paid off Nov 2045, 93 months sooner, $99,595.13 less interest.")', { timeout: 5000 });
    const ways = await page.$$eval('.fx-ways li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (ways[0] !== 'Highest rate first: all paid off May 2041, $156,764.05 interest. In turn: Chase Freedom Feb 2027, Toyota Financial Mar 2029, Mortgage May 2041.'
      || ways[1] !== 'Smallest balance first: all paid off May 2041, $156,920.90 interest. In turn: Chase Freedom Feb 2027, Toyota Financial Mar 2028, Mortgage May 2041.') throw new Error(`the two ways: ${JSON.stringify(ways)}`);
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('Pay more saved something');
  } },
  { name: 'The phone, view only: loans shown, nothing to type in', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Net worth › Loans', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Mortgage")', { timeout: 5000 });
    if (await page.$('.fx-paymore, .fx-loans li button')) throw new Error('a phone allowed only to look can type into or open a loan');
  } },
  { name: 'Finances: net worth by month, what moved it, and the years ahead', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    // Kept months, then the months ahead faded, and net worth's line through both.
    await page.waitForSelector('.fx-worthchart .fx-stackcol:not(.ahead)', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-stackcol.ahead', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-netline.ahead', { timeout: 5000 });
    // The figure and how it moved are the chart's own heading; the accounts' balances are Accounts' (and the sidebar's), not said again.
    const since = async () => (await page.textContent('.fx-worthchart .fx-stat')).replace(/\s+/g, '');
    const said = await since();
    if (!said.includes('$198,461.55') || !said.includes('sinceJul31') || !said.includes('+$20,298.90') || !said.includes('+11.4%')) throw new Error(`the figure: ${said}`);
    if (await page.locator('.fx-figurecard, .fx-ownlist, .fx-owelist').count()) throw new Error('the figures, or every account, are said again under the chart');
    // What moved it: the kinds, the most first, adding up to the change; a press shows a kind's accounts.
    const moved = await page.$$eval('.fx-moved > ul > li', (l) => l.map((e) => [e.querySelector('strong').textContent, e.querySelector('.fx-amount')?.textContent || '']));
    if (moved.map((m) => m[0]).join() !== 'Loans,Investments,Cash,Credit cards,Home & car') throw new Error(`what moved it: ${JSON.stringify(moved)}`);
    const sum = moved.reduce((t, m) => t + (+m[1].replace(/[^0-9]/g, '') || 0) * (/^[−-]/.test(m[1].trim()) ? -1 : 1), 0);
    if (Math.abs(sum - 20299) > 3) throw new Error(`what moved it adds up to ${sum}`);
    if (await page.$('.fx-movedin')) throw new Error('a kind is open before it is pressed');
    await page.click('.fx-moved .rowopen:has(strong:text-is("Loans"))');
    await page.waitForSelector('.fx-movedin li:has-text("Toyota Financial"):has-text("53% of $24,000 paid") .fx-change:has-text("less owed")', { timeout: 5000 });
    await page.click('.fx-moved .rowopen:has(strong:text-is("Loans"))');
    await page.waitForSelector('.fx-movedin', { state: 'detached', timeout: 5000 });
    // The years ahead took the place of Where it's heading, which read a few months on for good.
    if (await page.locator('.fx-heading').count() || (await page.textContent('#finRoot')).includes('Where it’s heading')) throw new Error('two readings of where it is going');
    await page.waitForSelector('.fx-years .fx-stat:has-text("in today’s money")', { timeout: 5000 });
    // Without the home and car, their loans go too, and the pace is what is left's.
    await page.click('.fx-worthchart [role=radio]:text-is("Without Home & car")');
    await page.waitForFunction(() => !/Home & car|Loans/.test(document.querySelector('.fx-moved').textContent), null, { timeout: 5000 });
    if (!(await since()).includes('$68,601.55')) throw new Error(`without the home and car: ${await since()}`);
    await page.click('.fx-worthchart [role=radio]:text-is("Everything")');
    // A longer range reads back only as far as balances were kept.
    await page.click('.fx-worthchart [role=radio]:text-is("1 year")');
    if (!(await since()).includes('sinceJul31')) throw new Error(`a year: ${await since()}`);
  } },
  // A home and its mortgage set the scale, and cash was a sliver: a home or car stands as its equity, and
  // without them what is left gets a scale of its own. Net worth is the same either way.
  { name: 'Finances: net worth by month shows cash, with and without the home and car', screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: 1440, height: 1000 });
    await finTab(page, 'Net worth', { timeout: 5000 });
    const cash = () => page.$eval('.fx-worthchart .fx-stackcol.on .fx-seg.fx-h1', (e) => e.getBoundingClientRect().height);
    const tip = async () => {
      const box = await page.locator('.fx-worthchart .fx-stackcol.on').boundingBox();
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      return (await page.textContent('.fx-worthchart .fx-tip', { timeout: 5000 })).replace(/\s+/g, ' ');
    };
    const all = await cash();
    if (all < 8) throw new Error(`cash is ${all.toFixed(1)}px tall with everything`);
    const said = await tip();
    for (const want of ['Home & car, less their loans$129,860.00', 'Other debts−$1,710.85', 'Net worth$198,461.55']) if (!said.replace(/ /g, '').includes(want.replace(/ /g, ''))) throw new Error(`the month's card: ${said}`);
    await page.mouse.move(0, 0);
    await page.click('.fx-worthchart [role=radio]:text-is("Without Home & car")');
    const liquid = await cash();
    if (liquid < all * 2.5) throw new Error(`cash is ${liquid.toFixed(1)}px without the home and car, ${all.toFixed(1)}px with`);
    const without = (await tip()).replace(/ /g, '');
    if (!without.includes('NetworthwithoutHome&car$68,601.55') || without.includes('Home&car,less')) throw new Error(`the month's card: ${without}`);
  } },
  // The small Net worth card stretches to its row; its chart takes the room, not a gap above Owned and Owed.
  { name: 'Finances: the Net worth card\'s chart fills its card', screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: 1440, height: 1000 });
    await page.waitForSelector('.fx-worthmini .fx-pair', { timeout: 5000 });
    await page.waitForTimeout(300);
    const gap = await page.$eval('.fx-worthmini', (c) => Math.round(c.querySelector('.fx-pair').getBoundingClientRect().top - c.querySelector('.fx-xlabels').getBoundingClientRect().bottom));
    if (gap > 24) throw new Error(`${gap}px between the chart and Owned and Owed`);
  } },
  { name: 'Finances: pointing at a month of net worth shows its card', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    // The net worth line is drawn over the columns; the pointer still reaches them.
    await page.hover('.fx-worthchart .fx-stackcol >> nth=1');
    await page.waitForSelector('.fx-worthchart .fx-tip:has-text("Aug 31"):has-text("Net worth")', { timeout: 5000 });
  } },
  { name: 'Finances: a card paid off is still a card', screen: 'finances', mock: { finances: { ...finances, start: { ...finances.start, amex: 0 }, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'amex' ? { ...a, balance: 0 } : a)) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-acctgroup li:has-text("Amex Gold"):has-text("$0.00")', { timeout: 5000 });
  } },
  // What the form doesn't show stays: a new name once threw away the account's balance over time and its bank's link.
  { name: 'Finances: an account renamed keeps its history and its bank', screen: 'finances',
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'carloan' ? { ...a, updated: '2026-10-28', history: [{ date: '2026-09-01', amount: 100 }, { date: '2026-10-28', amount: a.balance }], simplefin: 'ACT-9' } : a)) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Toyota Financial"))');
    await page.fill('#finSheet label:has-text("Name") input', 'The RAV4');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const loan = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.find((a) => a.id === 'carloan'));
    if (loan?.name !== 'The RAV4' || loan.history?.length !== 2 || loan.simplefin !== 'ACT-9' || loan.updated !== '2026-10-28') throw new Error(`saved ${JSON.stringify(loan)}`);
  } },
  { name: 'Finances: a loan keeps its interest rate', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Toyota Financial"))');
    // The sheet puts its cursor in the first field a frame after it opens; typing before then can land there.
    await page.waitForSelector('#finSheet:not([hidden]) input:focus', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Interest (APR)") input', '4.9');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const loan = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.find((a) => a.id === 'carloan'));
    if (loan?.rate !== 4.9 || loan.updated) throw new Error(`saved ${JSON.stringify(loan)}: the rate, and no new balance date`);
  } },
  // A loan read from its papers: the payments ring, what is paid down, the next payment split, who pays it, and every payment.
  { name: 'Finances: a loan read from its papers, its payments ring', screen: 'finances', mock: { finances: papersMock() }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Toyota Financial"):has-text("3 of 36 payments made · $221.28 a month: paid off")', { timeout: 5000 });
    await page.click('.fx-loanchart [role=radio]:text-is("Toyota Financial")');
    await page.waitForSelector('.fx-papers .fx-ring[aria-label="3 of 36 payments made"]', { timeout: 5000 });
    const down = await page.textContent('.fx-papersdown');
    if (!/^\$[\d,.]+ of \$6,997\.69 paid down, \d+%$/.test(down)) throw new Error(`paid down: ${down}`);
    await page.waitForSelector('.fx-papersfacts p:has-text("Next, Nov 9, 2026: $221.28 ($"):has-text("pays it down, $"):has-text("is interest).")', { timeout: 5000 });
    await page.waitForSelector('.fx-papersfacts p:has-text("Each month: Car payment $110.64, and $110.64 paid another way.")', { timeout: 5000 });
    if (await page.isVisible('.fx-paperstable')) throw new Error('every payment shown before it is opened');
    await page.click('.fx-papersrows summary');
    const rows = await page.$$eval('.fx-paperstable tbody tr', (rs) => rs.map((r) => r.className));
    if (rows.length !== 36 || rows.slice(0, 3).some((c) => c !== 'fx-made') || rows[3] !== 'fx-nextrow') throw new Error(`rows: ${rows.length}, ${rows.slice(0, 5)}`);
    // Update balances has no box for it: it is worked out.
    await finAdd(page, 'Update balances');
    await page.waitForSelector('#finSheet .balancelist li:has-text("Toyota Financial") .balpapers:text-is("From its papers")', { timeout: 5000 });
    if (await page.$('#bal-carloan')) throw new Error('a box for a loan read from its papers');
  } },
  // Its form: the papers' fields, what it owes worked out as they are typed, no Owed to type, and all of it saved.
  { name: "Finances: a loan's papers in its form", screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Toyota Financial"))');
    await page.waitForSelector('#finSheet:not([hidden]) input:focus', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formsub:has-text("With the day its first payment was due")', { timeout: 5000 });
    // $24,000 at no interest, $400 a month from the first of this month a year ago: thirteen due before today (twelve on the 1st).
    const now = new Date(), first = new Date(now.getFullYear() - 1, now.getMonth(), 1);
    const iso = `${first.getFullYear()}-${String(first.getMonth() + 1).padStart(2, '0')}-01`;
    const made = now.getDate() > 1 ? 13 : 12;
    await page.fill('#finSheet label:has-text("Interest (APR)") input', '');
    await page.fill('#finSheet label:has-text("First payment due") input', iso);
    await page.fill('#finSheet label:has-text("Each payment") input', '400');
    await page.fill('#finSheet label:has-text("Number of payments") input', '60');
    const owes = (24000 - made * 400).toLocaleString('en-US', { minimumFractionDigits: 2 });
    await page.waitForSelector(`#finSheet .formsub:has-text("Owes $${owes} today, after ${made} of 60 payments")`, { timeout: 5000 });
    if (await page.$$eval('#finSheet label.field', (ls) => ls.some((l) => l.firstChild?.textContent === 'Owed'))) throw new Error('Owed asked for with the papers typed in');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const loan = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.find((a) => a.id === 'carloan'));
    if (loan?.firstDue !== iso || loan.payment !== 400 || loan.term !== 60 || loan.charge || loan.balance !== 24000 - made * 400 || !loan.updated) throw new Error(`saved ${JSON.stringify({ ...loan, history: undefined })}`);
  } },
  { name: 'Finances: deleting an account asks about the payments that use it', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("BofA Savings"))');
    await page.click('#finSheet button:text-is("Delete")');
    await page.waitForSelector('#finSheet .formerr:has-text("“Savings” uses it")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Delete it and them")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]);
    if (saved.accounts.some((a) => a.id === 'sav') || saved.payments.some((x) => x.id === 'save')) throw new Error('the savings transfer stayed, now a $200 bill out of checking');
  } },
  // Adding an account: what kind first, in groups with what each is for; then its bank or broker by its mark.
  { name: 'Finances: adding an account starts with what kind, and Change goes back', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    const groups = await page.$$eval('#finSheet .kindgroup h3', (hs) => hs.map((h) => h.textContent));
    if (groups.join() !== 'Cash,Credit,Investing,What you own') throw new Error(`the groups: ${groups}`);
    await page.waitForSelector('#finSheet button.kindrow:has(strong:text-is("Retirement")):has-text("A 401(k), an IRA")', { timeout: 5000 });
    await page.click('#finSheet button.kindrow:has(strong:text-is("Investment"))');
    await page.waitForSelector('#finSheet h2:text-is("Add an investment account")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .brandsearch:focus', { timeout: 5000 });
    // Brokers first, then the banks.
    const first = await page.$$eval('#finSheet .brandgrid button > span:not(.fmark)', (bs) => bs.slice(0, 3).map((b) => b.textContent));
    if (first.join() !== 'Acorns,American Funds,Ameriprise') throw new Error(`the first brokers: ${first}`);
    await page.click('#finSheet button:text-is("Change")');
    await page.waitForSelector('#finSheet button.kindrow:has(strong:text-is("Checking"))', { timeout: 5000 });
    // Nothing typed: one Cancel closes.
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  // An account kept in another currency: its code, the rate typed in (asked for when missing), its amounts in its own sign.
  { name: 'Finances: an account kept in another currency, at a rate typed in', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Retirement"))');
    await page.fill('#finSheet label:has-text("Name") input', 'UK pension');
    await page.fill('#finSheet label:has-text("Worth") input, #finSheet label:has-text("Balance") input', '20000');
    await page.fill('#finSheet label:has-text("Currency, if not USD") input', 'gbp');
    await page.waitForSelector('#finSheet .moneyfield > span:text-is("£")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Type how many USD one GBP is.")', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("1 GBP is, in USD") input', '1.27');
    await page.waitForSelector('#finSheet .formsub:has-text("£20,000.00 is about $25,400.00 at this rate")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const a = plan.accounts.find((x) => x.name === 'UK pension');
    if (a?.currency !== 'GBP' || a.balance !== 20000 || plan.rates?.GBP !== 1.27) throw new Error(`saved ${JSON.stringify(a)} ${JSON.stringify(plan.rates)}`);
  } },
  // A store's own card (the owner, Dec 23): searching "BestBuy" for a new credit card found nothing, though its logo was here.
  { name: 'Finances: a new credit card finds a store by its name, run together or a letter off', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth');
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Credit card"))');
    const tiles = () => page.$$eval('#finSheet .brandgrid button > span:not(.fmark)', (bs) => bs.map((b) => b.textContent));
    const all = await tiles();
    for (const n of ['Chase', 'Best Buy', 'JCPenney', 'Target', 'Sears']) if (!all.includes(n)) throw new Error(`${n} is not offered for a card`);
    if (all.indexOf('Best Buy') < all.indexOf('Chase')) throw new Error('stores come before the banks');
    if (all.includes('Another bank')) throw new Error('a card is still another bank');
    for (const [q, want] of [['BestBuy', 'Best Buy'], ['JC Penny', 'JCPenney'], ['bofa', 'Bank of America'], ['harley', 'Harley-Davidson'], ['Zales', 'Zales']]) {
      await page.fill('#finSheet .brandsearch', q);
      const found = await tiles();
      if (found[0] !== want || await page.$('#finSheet .brandnone')) throw new Error(`${q} found ${found}`);
    }
    await page.fill('#finSheet .brandsearch', 'qqqqqq');
    await page.waitForSelector('#finSheet .brandnone:has-text("None by that name: pick Another card")', { timeout: 5000 });
    await page.fill('#finSheet .brandsearch', 'BestBuy');
    await page.click('#finSheet .brandgrid button:has-text("Best Buy")');
    await page.waitForSelector('#finSheet .brandgrid button.on .fmark.logo', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.fill('#finSheet label:has-text("Owed") input', '120');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const a = (await page.evaluate(() => window.__MOCK.financesSaved.at(-1))).accounts.at(-1);
    if (a.name !== 'Best Buy' || a.institution !== 'bestbuy' || a.kind !== 'card') throw new Error(`saved ${JSON.stringify(a)}`);
  } },
  { name: 'Finances: a bank found by search names the account, and a search alone is not typing', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet .brandsearch', 'fid');
    const found = await page.$$eval('#finSheet .brandgrid button > span:not(.fmark)', (bs) => bs.map((b) => b.textContent));
    if (found.join() !== 'Fidelity,Another bank') throw new Error(`found ${found}`);
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet .brandsearch', 'fid');
    await page.click('#finSheet .brandgrid button:has-text("Fidelity")');
    await page.fill('#finSheet label:has-text("Balance") input', '1200');
    await page.waitForSelector('#finSheet .formsays:text-is("Fidelity Checking · $1,200.00")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const a = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (a?.name !== 'Fidelity Checking' || a.institution !== 'fidelity' || a.kind !== 'checking' || a.balance !== 1200) throw new Error(`saved ${JSON.stringify(a)}`);
  } },
  // Collectibles (cards, jewelry): owned, worth what is typed in, a group of their own.
  { name: 'Finances: add collectibles', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Collection"))');
    if (await page.isVisible('#finSheet .brandpick')) throw new Error('collectibles ask for a bank');
    await page.fill('#finSheet label:has-text("Name") input', 'Pokémon cards');
    await page.fill('#finSheet label:has-text("Worth") input', '2400');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const a = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (a?.kind !== 'collectible' || a.balance !== 2400 || a.name !== 'Pokémon cards') throw new Error(`saved ${JSON.stringify(a)}`);
  } },
  { name: 'Finances: collectibles are their own group, with and without the home and car', screen: 'finances', mock: { finances: collected }, run: async (page) => {
    await page.waitForSelector('#finNav .fx-balance:has-text("Collection"):has-text("$2.40k")', { timeout: 5000 });
    await finTab(page, 'Net worth');
    await page.click('.fx-moved .rowopen:has(strong:text-is("Collection"))');
    await page.waitForSelector('.fx-movedin li:has-text("Pokémon cards"):has-text("$2,400.00")', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-legend li:has-text("Collection")', { timeout: 5000 });
    await page.click('.fx-worthchart [role=radio]:text-is("Without Home & car")');
    await page.waitForSelector('.fx-worthchart .fx-legend li:has-text("Collection")', { timeout: 5000 });
    // A payment neither comes out of collectibles nor goes into them.
    await finTab(page, 'Recurring');
    await finAdd(page, 'Add a payment');
    const options = await page.$$eval('#finSheet select option', (os) => os.map((o) => o.textContent));
    if (options.includes('Pokémon cards')) throw new Error('a payment can use collectibles');
  } },
  { name: 'Finances: something typed in as Other can be made collectibles', screen: 'finances', mock: { finances: { ...finances, start: { ...finances.start, ring: 3000 }, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'ring', name: 'Ring', kind: 'other', balance: 3000 }] } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Ring"))');
    await page.waitForSelector('#finSheet:not([hidden]) input:focus', { timeout: 5000 });
    const picks = await page.$$eval('#finSheet .kindswap [role=radio]', (bs) => bs.map((b) => b.textContent));
    if (picks.join() !== 'Collection,Something else') throw new Error(`the kinds offered: ${picks}`);
    await page.click('#finSheet .kindswap [role=radio]:text-is("Collection")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const ring = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.find((a) => a.id === 'ring'));
    if (ring?.kind !== 'collectible' || ring.balance !== 3000) throw new Error(`saved ${JSON.stringify(ring)}`);
  } },
  { name: 'Finances: add a car by its make', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Car"))');
    await page.click('#finSheet .brandgrid button:has-text("Honda")');
    await page.fill('#finSheet label:has-text("Name") input', '2021 CR-V');
    await page.fill('#finSheet label:has-text("Worth") input', '21000');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const car = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (car?.kind !== 'car' || car.institution !== 'honda' || car.balance !== 21000) throw new Error(`saved ${JSON.stringify(car)}`);
  } },
  { name: 'Finances: without a checking account, it says so and offers one', screen: 'finances', mock: { finances: { ...finances, checking: '', plan: { ...finances.plan, accounts: finances.plan.accounts.filter((a) => a.kind !== 'checking') } } }, run: async (page) => {
    await page.waitForSelector('.finnote:has-text("No checking account yet")', { timeout: 5000 });
    await page.click('.finnote button:text-is("Add your checking account")');
    // Straight to a checking account's form, past the choice of kind.
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a checking account")', { timeout: 5000 });
    if (await page.isVisible('#finSheet button:text-is("Change")')) throw new Error('a checking account offers another kind');
  } },
  // An account's form lists its last balances as kept, newest first, each with how it moved from the one before.
  { name: 'Finances: an account\'s form says its balances lately', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '.fx-acctgroup li:has-text("Chase Checking") button');
    await page.waitForSelector('#finSheet .paidlately h3:text-is("Balances lately")', { timeout: 5000 });
    const rows = await page.$$eval('#finSheet .paidlately li', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 6 || rows[0] !== 'Fri, Oct 30+$55.50$2,512.40' || rows[5] !== 'Fri, Sep 25+$30.84$2,333.57') throw new Error(`rows: ${JSON.stringify(rows)}`);
  } },
  // Resting on a group in the sidebar (or Tab to it) shows its accounts beside it: each balance, how long since it was
  // updated, and a dot on one older than a month; the click still opens Net worth, and hidden amounts stay hidden there.
  { name: 'A sidebar balance shows its accounts on hover, and how long since each was updated', screen: 'finances',
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'k401' ? { ...a, updated: '2026-09-10' } : a)) } } }, run: async (page) => {
    const inv = '#finNav .fx-balance:has-text("Investments")';
    await page.waitForSelector(inv, { state: 'visible', timeout: 5000 });
    const tipOf = (sel) => page.$eval(sel, (b) => b.getAttribute('aria-describedby'));
    const id = await tipOf(inv);
    if (await page.isVisible(`#${id}`)) throw new Error('a card shows before any hover');
    await page.hover(inv);
    const card = page.locator(`#${id}[role=tooltip]`);
    await card.waitFor({ state: 'visible', timeout: 3000 });
    const rows = (await card.locator('.fx-hoveracct').allInnerTexts()).map((t) => t.replace(/\s+/g, ' ').trim());
    if (rows.length !== 3) throw new Error(`rows: ${rows.join(' | ')}`);
    if (!rows.some((r) => r.startsWith('Robinhood') && /\$[\d,]+ updated 2 days ago$/.test(r))) throw new Error(`Robinhood: ${rows.join(' | ')}`);
    if (!rows.some((r) => r.startsWith('Fidelity 401(k)') && /updated Sep 10, over a month ago$/.test(r))) throw new Error(`Fidelity: ${rows.join(' | ')}`);
    if (await card.locator('.fx-hoveracct.stale .fx-staledot').count() !== 1) throw new Error('not one account marked as old');
    if (!/One is over a month old/.test(await card.innerText())) throw new Error('no word on the old one: ' + await card.innerText());
    if (/Checking|Savings|Mortgage/.test(await card.innerText())) throw new Error('another group’s account in it');
    // Beside the button, in the window, and nothing over it; the button's name is still its own.
    const placed = await page.evaluate((c) => {
      const r = document.querySelector(`[aria-describedby="${c}"]`).getBoundingClientRect(), k = document.getElementById(c).getBoundingClientRect();
      const hit = document.elementFromPoint(k.left + k.width / 2, k.top + k.height / 2);
      return k.left >= r.right && k.right <= innerWidth && k.bottom <= innerHeight && document.getElementById(c).contains(hit);
    }, id);
    if (!placed) throw new Error('the card is not beside the button, or is cut off or covered');
    if (/updated/.test(await page.textContent(inv))) throw new Error('the card is in the button’s name');
    await page.mouse.move(600, 400);
    await card.waitFor({ state: 'hidden', timeout: 2000 });
    // Tab reaches it; Escape closes it.
    await page.focus(inv);
    await card.waitFor({ state: 'visible', timeout: 2000 });
    await page.keyboard.press('Escape');
    await card.waitFor({ state: 'hidden', timeout: 2000 });
    // The click opens Investments, a screen of its own (F12).
    await page.click(inv);
    await page.waitForSelector('#finRoot .fx-invest', { timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`the click opened ${await finAt(page)}`);
  } },
  // A balance opens its own group: Net worth on Investments alone, each of its accounts a band of its own month by month
  // (its history), only its accounts listed, and Show everything back to all of them; another view forgets it.
  { name: 'A sidebar balance opens Net worth on its own group, each account month by month', screen: 'finances', run: async (page) => {
    // Cash (Investments opens its own screen since F12; its accounts month by month are that screen's).
    await page.click('#finNav .fx-balance:has-text("Cash")', { timeout: 5000 });
    const card = page.locator('#finRoot .fx-groupcard');
    await card.waitFor({ timeout: 5000 });
    if (!(await card.locator('h2').textContent()).startsWith('Cash')) throw new Error(`the card: ${await card.locator('h2').textContent()}`);
    const legend = (await card.locator('.fx-legend li').allTextContents()).map((t) => t.trim());
    for (const name of ['Chase Checking', 'BofA Savings']) if (!legend.includes(name)) throw new Error(`no ${name} in the legend: ${legend}`);
    if (legend.some((n) => /Robinhood|Roth|Fidelity|Amex|Mortgage/.test(n))) throw new Error(`another group's account in it: ${legend}`);
    const listed = await page.$$eval('#finRoot .fx-grouplist li strong', (s) => s.map((e) => e.textContent.trim()));
    if (listed.some((n) => /Robinhood|Roth|Fidelity|Home/.test(n)) || !listed.includes('Chase Checking')) throw new Error(`listed: ${listed}`);
    if ((await page.textContent('#finRoot .fx-grouplist h2')).trim() !== 'What you own') throw new Error('Cash is not said to be owned');
    await card.locator('button:text-is("Show everything")').click();
    await card.waitFor({ state: 'detached', timeout: 2000 });
    if (await page.isVisible('#finRoot .fx-grouplist') || !(await page.isVisible('#finRoot .fx-moved'))) throw new Error('Show everything left the list narrowed');
    await page.click('#finNav .fx-balance:has-text("Loans")');
    await page.waitForSelector('#finRoot .fx-groupcard h2:has-text("Loans")', { timeout: 3000 });
    if ((await page.textContent('#finRoot .fx-grouplist h2')).trim() !== 'What you owe') throw new Error('Loans are not said to be owed');
    await finTab(page, 'Dashboard');
    await finTab(page, 'Net worth');
    if (await page.isVisible('#finRoot .fx-groupcard')) throw new Error('another view did not forget the group');
  } },
  // Collectibles: a tile of their own in the pay period card, a group in the sidebar, and in net worth.
  { name: 'Finances: collectibles in the pay period card, the sidebar, and net worth', screen: 'finances', mock: { finances: collected }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-acctrow li:has(.fx-acctname:has-text("Collection")) .fx-amount:text-is("$2,400.00")', { timeout: 5000 });
    const side = await page.$$eval('#finNav .fx-balance', (bs) => bs.map((b) => b.textContent.replace(/\s+/g, ' ').trim()));
    if (!side.some((t) => t.includes('Collection') && t.includes('$2.40k'))) throw new Error(`the sidebar: ${side}`);
    // $198,461.55 before them, and $2,400 of cards.
    if (!(await page.textContent('#finNav')).includes('$200.9k')) throw new Error(`net worth: ${await page.textContent('#finNav')}`);
  } },
  // The sidebar cut names to "Chase …" and "Credit ca…". Each name is whole now, on two lines at most,
  // its balance beside it, and the accounts sit half as far in under their group (11px).
  { name: 'Finances: the sidebar shows long account and group names whole, on two lines', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-balances .fx-balacct:has-text("Chase Checking")', { timeout: 5000 });
    const names = await page.$$eval('.fx-balances :is(.fx-balrow .fx-legendlabel, .fx-balacct .fx-balname > span:last-child)', (els) => els.map((e) => {
      const lh = parseFloat(getComputedStyle(e).lineHeight);
      return { text: e.textContent, cut: e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1, lines: Math.round(e.getBoundingClientRect().height / lh), ellipsis: getComputedStyle(e).textOverflow === 'ellipsis' };
    }));
    for (const want of ['Chase Checking', 'BofA Savings', 'Chase Freedom']) {
      const n = names.find((x) => x.text === want);
      if (!n) throw new Error(`no ${want} in the sidebar: ${names.map((x) => x.text).join(', ')}`);
      if (n.cut || n.ellipsis) throw new Error(`${want} is cut off`);
      if (n.lines > 2) throw new Error(`${want} takes ${n.lines} lines`);
    }
    // A group's name on one line, whole at the sidebar's own width (UI PR 7: an ellipsis only once it is dragged narrow).
    for (const want of ['Credit cards', 'Investments', 'Home & car']) {
      const n = names.find((x) => x.text === want);
      if (!n) throw new Error(`no ${want} in the sidebar: ${names.map((x) => x.text).join(', ')}`);
      if (n.cut || n.lines !== 1) throw new Error(`${want}: ${n.lines} lines, cut ${n.cut}`);
    }
    if (!names.some((x) => x.lines === 2)) throw new Error('no long name wrapped: the sidebar is wider than the case means');
    const indent = await page.$eval('.fx-balaccts', (e) => getComputedStyle(e).paddingLeft);
    if (indent !== '11px') throw new Error('accounts indented ' + indent);
    // Each balance still sits at the row's right, level with its name.
    const level = await page.$$eval('.fx-balances .fx-balacct', (rows) => rows.every((r) => {
      const a = r.querySelector('.fx-amount').getBoundingClientRect(), b = r.getBoundingClientRect();
      return Math.abs(a.right - (b.right - parseFloat(getComputedStyle(r).paddingRight))) < 2;
    }));
    if (!level) throw new Error('a balance is not at its row\'s right');
  } },
  // UI PR 7: the tree's header is Accounts, with Expand all or Collapse all beside it (Hide amounts is the top bar's alone); the button says which it
  // does and does it to every group; it is kept on this device, never in .env; each button's words open under it, inside
  // the sidebar; Net worth sits under a hairline, its name in line with the groups'.
  { name: 'Finances: the sidebar tree expands and collapses all, kept, its words inside the sidebar', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finNav .fx-balances .fx-balall', { timeout: 5000 });
    const head = (await page.textContent('#finNav .fx-balhead')).trim();
    if (head !== 'Accounts' || (await page.$eval('#finNav .fx-balhead', (e) => getComputedStyle(e).textTransform)) === 'uppercase') throw new Error('the header: ' + head);
    const icons = await page.$$eval('#finNav .fx-balicons > button', (bs) => bs.map((b) => b.className));
    if (icons.length !== 1 || !/fx-balall/.test(icons[0])) throw new Error('the header buttons: ' + icons.join(' | '));
    const all = '#finNav .fx-balall';
    if ((await page.getAttribute(all, 'aria-label')) !== 'Collapse all') throw new Error('every group open, yet it says ' + await page.getAttribute(all, 'aria-label'));
    await page.click(all);
    await page.waitForFunction(() => !document.querySelector('#finNav .fx-balacct'), null, { timeout: 3000 });
    const open = await page.$$eval('#finNav .fx-balfold[aria-expanded]', (bs) => bs.filter((b) => b.getAttribute('aria-expanded') === 'true').length);
    if (open) throw new Error(`${open} groups still open`);
    if ((await page.getAttribute(all, 'aria-label')) !== 'Expand all') throw new Error('folded, it says ' + await page.getAttribute(all, 'aria-label'));
    // One group opened by hand: not every group is open, so the button still expands all.
    await page.click('#finNav .fx-balgroup:has-text("Cash") .fx-balfold');
    if ((await page.getAttribute(all, 'aria-label')) !== 'Expand all') throw new Error('one open, it says ' + await page.getAttribute(all, 'aria-label'));
    await page.click(all);
    await page.waitForSelector('#finNav .fx-balacct:has-text("Robinhood")', { timeout: 3000 });
    await page.click(all);
    const kept = await page.evaluate(() => JSON.stringify({ ...localStorage }));
    if (JSON.parse(JSON.parse(kept)['homelab.finances.foldedGroups'] || '[]').length < 5) throw new Error('Collapse all is not kept');
    await page.addInitScript((k) => { for (const [key, value] of Object.entries(JSON.parse(k))) localStorage.setItem(key, value); }, kept);
    await page.reload();
    await page.waitForSelector('#finNav .fx-balall[aria-label="Expand all"]', { timeout: 5000 });
    if (await page.locator('#finNav .fx-balacct').count()) throw new Error('reopened, a group is open again');
    const sent = await page.evaluate(() => JSON.stringify(window.__MOCK.saved || {}));
    if (/folded|Expand|Collapse/.test(sent)) throw new Error('the fold went into Settings: ' + sent);
    // Each button's words: under it, at its right, inside the sidebar, not over the header.
    for (const b of ['.fx-balall']) {
      await page.hover('#finNav ' + b);
      const id = await page.getAttribute('#finNav ' + b, 'aria-describedby');
      await page.waitForSelector(`#${id}:visible`, { timeout: 3000 });
      const [t, btn, nav] = await Promise.all([page.locator('#' + id).boundingBox(), page.locator('#finNav ' + b).boundingBox(), page.locator('nav[aria-label="Screens"]').boundingBox()]);
      if (t.y < btn.y + btn.height) throw new Error(`${b}'s words cover its header`);
      if (t.x < nav.x || t.x + t.width > nav.x + nav.width + 1) throw new Error(`${b}'s words run out of the sidebar: ${JSON.stringify([t, nav])}`);
      if (await page.getAttribute('#finNav ' + b, 'title')) throw new Error(`${b} has the system's tooltip too`);
      await page.mouse.move(600, 400);
    }
    await page.click('#finNav .fx-balall');
    // Net worth: under a hairline, its name where the groups' names start, its figure in even digits.
    const line = await page.$eval('#finNav .fx-baltotal', (e) => getComputedStyle(e).borderTopWidth);
    if (line !== '1px') throw new Error('no hairline over Net worth: ' + line);
    const xs = await page.$$eval('#finNav .fx-balrow .fx-legendlabel', (ls) => [...new Set(ls.map((l) => Math.round(l.getBoundingClientRect().left)))]);
    if (xs.length !== 1) throw new Error('Net worth not in line with the groups: ' + xs.join(', '));
    const nums = await page.$$eval('#finNav .fx-amount', (as) => [...new Set(as.map((a) => getComputedStyle(a).fontVariantNumeric))]);
    if (nums.some((n) => !/tabular-nums/.test(n))) throw new Error('amounts not in even digits: ' + nums.join(', '));
  } },
  // Hidden amounts stay hidden as Expand all opens every group: every account's balance and Net worth masked as drawn.
  { name: 'Finances: Expand all with amounts hidden shows no balance, not for a moment', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finNav .fx-balall', { timeout: 5000 });
    await page.click('#finNav .fx-balall');
    await page.waitForFunction(() => !document.querySelector('#finNav .fx-balacct'), null, { timeout: 3000 });
    await page.click('#finRoot .fx-eye');
    await page.waitForSelector('#finRoot .fx-eye[aria-pressed="true"]', { timeout: 3000 });
    // Every amount the tree draws from the click on, read as each row arrives.
    await page.evaluate(() => {
      window.__seen = [];
      new MutationObserver(() => { for (const a of document.querySelectorAll('#finNav .fx-amount')) window.__seen.push(a.textContent); }).observe(document.getElementById('finNav'), { subtree: true, childList: true, characterData: true });
    });
    await page.click('#finNav .fx-balall');
    await page.waitForSelector('#finNav .fx-balacct:has-text("Robinhood")', { timeout: 3000 });
    const seen = await page.evaluate(() => window.__seen);
    if (!seen.length) throw new Error('nothing drawn');
    const shown = seen.filter((t) => /\d/.test(t));
    if (shown.length) throw new Error('a balance showed: ' + [...new Set(shown)].slice(0, 5).join(', '));
    await page.click('#finRoot .fx-eye');
  } },
  // Transactions' filters wrapped into a ragged second row. The search has the top row; the pickers share the next
  // row in equal widths, at a narrow window as at a wide one; what is in use is a row of chips under them, Clear last.
  ...[1024, 1280, 1600].map((w) => ({ name: `Finances: Transactions' filters are two even rows at ${w}px`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: w, height: 800 });
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txselects select', { timeout: 5000 });
    const boxes = await page.$$eval('.fx-txselects select', (ss) => ss.map((x) => { const r = x.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.width)]; }));
    if (boxes.length < 4) throw new Error(`${boxes.length} pickers`);
    if (new Set(boxes.map(([t]) => t)).size !== 1) throw new Error('the pickers wrap: ' + JSON.stringify(boxes));
    if (Math.max(...boxes.map(([, x]) => x)) - Math.min(...boxes.map(([, x]) => x)) > 1) throw new Error('pickers of different widths: ' + JSON.stringify(boxes));
    const [search, row] = await Promise.all([page.locator('.fx-txsearch').boundingBox(), page.locator('.fx-txselects').boundingBox()]);
    if (search.y + search.height > row.y || Math.abs(search.x - row.x) > 1) throw new Error('the search is not above the pickers, level with them');
    const clipped = await page.$$eval('.fx-txselects select', (ss) => ss.filter((x) => x.scrollWidth > x.clientWidth + 1).map((x) => x.value || x.options[0].text));
    if (clipped.length) throw new Error('a picker cuts its words: ' + clipped.join(', '));
    await page.selectOption('.fx-txselects select[aria-label="Category"]', { index: 1 });
    const [pickers, chip, clear] = await Promise.all([page.locator('.fx-txselects').boundingBox(), page.locator('.fx-txchip').first().boundingBox(), page.locator('.fx-txchips button:text-is("Clear")').boundingBox()]);
    if (chip.y < pickers.y + pickers.height || Math.abs(chip.y - clear.y) > chip.height || clear.x < chip.x + chip.width) throw new Error('the chips are not a row under the pickers, Clear last');
    if (await page.locator('.fx-txfind button:visible').count()) throw new Error('a button beside the search');
  } })),
  // Sentence case on Finances' buttons, as everywhere ("Track From Then").
  { name: 'Finances: Net worth\'s Track from then says it in sentence case', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth');
    // The day it starts is a line; the rest is behind it.
    if (await page.isVisible('.fx-goesbackform')) throw new Error('Track from shows before it is asked for');
    await page.click('.fx-startson summary:text-is("Starts Jul 31, 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-goesbackform button:text-is("Track from then")', { timeout: 5000 });
    if (await page.locator('button:text-matches("[a-z] [A-Z][a-z]+ [A-Z]")').count()) throw new Error('a button in Title Case');
  } },
  // The sidebar lists each group's accounts under it, each with its round logo and balance; a group's arrow folds them away,
  // and they stay folded when the app opens again; an account opens its own page.
  { name: 'The sidebar lists each account under its group, and a group folds away', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-balances .fx-balgroup:has-text("Cash") .fx-balacct:has-text("Chase Checking") .fmark', { timeout: 5000 });
    if (!(await page.$eval('.fx-balances .fx-balacct:has-text("Chase Checking") .fmark', (e) => getComputedStyle(e).borderRadius === '50%'))) throw new Error('an account\'s logo in the sidebar is not round');
    const arrow = '.fx-balances .fx-balgroup:has-text("Cash") .fx-balfold';
    if ((await page.getAttribute(arrow, 'aria-expanded')) !== 'true') throw new Error('Cash starts folded');
    await page.click(arrow);
    await page.waitForSelector('.fx-balances .fx-balacct:has-text("Chase Checking")', { state: 'detached', timeout: 5000 });
    if ((await page.getAttribute(arrow, 'aria-expanded')) !== 'false') throw new Error('the arrow does not say Cash is folded');
    if (!(await page.$('.fx-balances .fx-balacct:has-text("Robinhood")'))) throw new Error('folding Cash folded Investments too');
    // Opened again: still folded. Carried over by hand, as Status's place is: a reloaded file:// page in this browser can
    // start with empty storage when the machine is busy.
    const kept = await page.evaluate(() => JSON.stringify({ ...localStorage }));
    if (!JSON.parse(kept)['homelab.finances.foldedGroups']?.includes('cash')) throw new Error('the fold is not kept on this device');
    await page.addInitScript((k) => { for (const [key, value] of Object.entries(JSON.parse(k))) localStorage.setItem(key, value); }, kept);
    await page.reload();
    await page.waitForSelector('.fx-balances .fx-balacct:has-text("Robinhood")', { timeout: 5000 });
    if (await page.$('.fx-balances .fx-balacct:has-text("Chase Checking")')) throw new Error('Cash opened again by itself');
    await page.click('.fx-balances .fx-balacct:has-text("Robinhood")');
    await page.waitForSelector('#finances.active .fx-account h2:text-is("Robinhood")', { timeout: 5000 });
  } },
  { name: 'Finances: amounts in euros, typed the European way', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, currency: 'EUR' } } }, run: async (page) => {
    await page.waitForSelector('.fx-lead .card-figurevalue:has-text("€")', { timeout: 5000 });
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.waitForSelector('#finSheet input#bal-chk:focus', { timeout: 5000 });
    await page.fill('#finSheet input#bal-sav', '7.000,50');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const sav = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.find((a) => a.id === 'sav'));
    if (sav?.balance !== 7000.5) throw new Error(`saved ${sav?.balance}`);
  } },
];
