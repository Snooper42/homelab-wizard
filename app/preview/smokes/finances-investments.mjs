// Finances' smokes: Investments, the Watchlist and Ghostfolio.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { runningToo, status } from '../fixtures/home.mjs';
import { finances } from '../fixtures/finances.mjs';
import { finAdd, finAt, finTab } from '../fixtures/steps-finances.mjs';

export const financesInvestmentsSmokes = [
  // F12, Tidy the structure: Investments and Goals are screens of their own; Net worth is about net
  // worth (its figure and chart, what moved it, where it's heading, the loans); the accounts paycheck by paycheck are Paychecks' Forecast.
  { name: 'Finances: Investments and Goals are screens of their own, and Net worth is about net worth', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.locator('#finRoot .fx-worthchart').waitFor({ timeout: 5000 });
    for (const [sel, what] of [['.fx-invest', 'Investments'], ['.fx-goals', 'Goals'], ['.fx-fire', 'Financial independence'], ['.finpost', 'the accounts paycheck by paycheck']]) {
      if (await page.locator(`#finRoot ${sel}`).count()) throw new Error(`${what} still on Net worth`);
    }
    for (const sel of ['.fx-moved', '.fx-years', '.fx-loans']) if (!(await page.locator(`#finRoot ${sel}`).count())) throw new Error(`${sel} gone from Net worth`);
    await finTab(page, 'Investments', { timeout: 5000 });
    await page.locator('#finRoot .fx-invest').waitFor({ timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`the menu marks ${await finAt(page)}`);
    if (await page.locator('#finRoot .fx-worthchart, #finRoot .fx-goals').count()) throw new Error('Investments shows more than investments');
    if ((await page.textContent('#finRoot .fx-addsplit > .fx-primary')).trim() !== 'Add an account') throw new Error(`Investments' main button: ${await page.textContent('#finRoot .fx-addsplit > .fx-primary')}`);
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.locator('#finRoot .fx-goals').waitFor({ timeout: 5000 });
    if ((await finAt(page)) !== 'Goals') throw new Error(`the menu marks ${await finAt(page)}`);
    if (!(await page.locator('#finRoot .fx-fire').count())) throw new Error('Financial independence not on Goals');
    // The page's main button adds a goal; the card doesn't say it again.
    if ((await page.textContent('#finRoot .fx-addsplit > .fx-primary')).trim() !== 'Add a goal') throw new Error(`Goals' main button: ${await page.textContent('#finRoot .fx-addsplit > .fx-primary')}`);
    if (await page.locator('#finRoot .fx-goals button:text-is("Add a goal")').count()) throw new Error('Add a goal twice on Goals');
    await page.click('#finRoot .fx-addsplit > .fx-primary');
    await page.waitForSelector('#finSheet h2:text-is("Add a goal")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.locator('#finRoot .fx-accounts .fx-acctsum').waitFor({ timeout: 5000 });
    if (await page.locator('#finRoot .fx-accounts table').count()) throw new Error('Accounts still has the paycheck-by-paycheck table');
  } },
  { name: 'Finances: the Dashboard’s Investments and the sidebar’s Investments open the Investments screen', screen: 'finances', run: async (page) => {
    await page.locator('.fx-dash .fx-investsum').waitFor({ timeout: 5000 });
    await page.click('.fx-dash .fx-investsum button[aria-label="Open Investments"]');
    await page.locator('#finRoot .fx-invest').waitFor({ timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`the Dashboard's ↗ opened ${await finAt(page)}`);
    await finTab(page, 'Dashboard', { timeout: 5000 });
    await page.click('#finNav button.fx-balance:has(.fx-legendlabel:text-is("Investments"))');
    await page.locator('#finRoot .fx-invest').waitFor({ timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`the sidebar's Investments opened ${await finAt(page)}`);
    // Another group still opens Net worth on it.
    await page.click('#finNav button.fx-balance:has(.fx-legendlabel:text-is("Cash"))');
    await page.locator('#finRoot .fx-groupcard').waitFor({ timeout: 5000 });
  } },
  // From Ghostfolio: each account's worth (cash and holdings) fills the box of the account with its name and currency;
  // one in another currency, or with no account of its name, said not matched; then saved.
  { name: 'Finances: balances read from Ghostfolio into Update balances', screen: 'finances', mock: { status: runningToo('ghostfolio'), ghostfolio: [{ name: 'Robinhood', balance: 8420.5, currency: 'USD' }, { name: 'Fidelity 401(k)', balance: 39120, currency: 'USD' }, { name: 'Trading 212', balance: 2100, currency: 'EUR' }] }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    if (await page.$('#finSheet button:text-is("From Firefly III")')) throw new Error('From Firefly III with Firefly III not running');
    await page.click('#finSheet button:text-is("From Ghostfolio")');
    await page.waitForSelector('#finSheet .fromapp [role=status]:text-is("Filled from Ghostfolio: Robinhood, Fidelity 401(k). Not matched: Trading 212. Check them, then Save.")', { timeout: 5000 });
    if ((await page.inputValue('#bal-brk')) !== '8420.50' || (await page.inputValue('#bal-k401')) !== '39120' || (await page.inputValue('#bal-chk')) !== '2512.40') throw new Error('the boxes were not filled as read');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.accounts.find((a) => a.id === 'brk').balance !== 8420.5 || plan.accounts.find((a) => a.id === 'k401').balance !== 39120) throw new Error('not saved');
  } },
  { name: 'Finances: Ghostfolio not read says why', screen: 'finances', mock: { status: runningToo('ghostfolio'), ghostfolioProblem: "Ghostfolio refused the security token: put the one you sign in with in Settings › GHOSTFOLIO_SECURITY_TOKEN" }, run: async (page) => {
    await finAdd(page, 'Update balances', { timeout: 5000 });
    await page.click('#finSheet button:text-is("From Ghostfolio")');
    await page.waitForSelector('#finSheet .fromapp .formerr:has-text("refused the security token")', { timeout: 5000 });
  } },
  // Net worth › Investments: what Ghostfolio last read, kept in the plan, shown with Ghostfolio stopped: four figures, the
  // split by account, a row a holding (the 401(k)'s cash a row of its own); a holding opens its worth at each read.
  { name: 'Finances: Investments, from what was last read', screen: 'finances', run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} h2:has-text("from Ghostfolio, read 7:02 AM")`, { timeout: 5000 });
    for (const t of ['Total value', 'You paid', 'Gain', 'This month']) await page.waitForSelector(`${card} .fx-investfigs .fx-caption:text-is("${t}")`, { timeout: 2000 });
    await page.waitForSelector(`${card} .fx-investfigs .fx-sub:text-is("9 holdings in 3 accounts")`, { timeout: 2000 });
    // The five largest, and the rest on a click: no endless list.
    if ((await page.$$(`${card} tbody.fx-hold`)).length !== 5) throw new Error('not the five largest');
    await page.click(`${card} button:text-is("Show all 10")`);
    if ((await page.$$(`${card} tbody.fx-hold`)).length !== 10) throw new Error('not a row a holding and the cash');
    await page.waitForSelector(`${card} tbody.fx-hold:has(strong:text-is("Cash")):has-text("Fidelity 401(k)")`, { timeout: 2000 });
    if (await page.$(`${card} .fx-investsaid`)) throw new Error('a read said with nothing read');
    const vti = `${card} button.fx-holdbtn:has(strong:text-is("VTI"))`;
    await page.click(vti);
    await page.waitForSelector(`${card} .fx-holddetail figure[aria-label^="VTI at each read"] svg`, { timeout: 2000 });
    if ((await page.getAttribute(vti, 'aria-expanded')) !== 'true') throw new Error('VTI not said open');
    await page.waitForSelector(`${card} .fx-holddetail :text("A share is worth")`, { timeout: 2000 });
    await page.click(vti);
    await page.waitForSelector(`${card} .fx-holddetail`, { state: 'detached', timeout: 2000 });
    if (await page.$(`${card} .fx-investleft`)) throw new Error('accounts to match with none left');
    // Add a holding is there whether or not Status reports Ghostfolio running: it may not see the one that answers.
    await page.waitForSelector(`${card} button:text-is("Add a holding")`, { timeout: 2000 });
  } },
  // No bar of what each account holds (each kept apart reads better); a
  // traditional list: each holding's price and its trend over the year beside its worth and gain, and the total's
  // worth over time on top.
  // What it is made of: a bar and each kind's share, of the accounts picked; no figure while amounts are hidden.
  { name: 'Finances: Investments say their mix, hidden with the amounts', screen: 'finances', run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const mix = async () => (await page.textContent('.fx-mix .fx-legend', { timeout: 5000 }));
    const shares = [...(await mix()).matchAll(/(\d+)%/g)].map((m) => +m[1]);
    if (shares.length < 2 || Math.abs(shares.reduce((a, b) => a + b, 0) - 100) > shares.length) throw new Error('the shares: ' + await mix());
    await page.click('#finRoot .fx-eye');
    await page.waitForFunction(() => document.querySelector('.fx-mix .fx-legend')?.textContent.includes('••'), null, { timeout: 5000 });
    // The bar keeps its place, every part of it as long as the next.
    const long = await page.$$eval('.fx-mix .fx-split > span', (l) => l.map((x) => Math.round(x.getBoundingClientRect().width)));
    if (/\d/.test(await mix()) || Math.max(...long) - Math.min(...long) > 1) throw new Error(`hidden, the mix still says: ${await mix()}, ${long}`);
  } },
  { name: 'Finances: Investments list each holding with its price and trend, and no share bar', screen: 'finances', run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} tbody.fx-hold`, { timeout: 5000 });
    if (await page.locator(`${card} .fx-splitbar, ${card} [aria-label*="What each account holds"]`).count()) throw new Error('the share bar is still there');
    const head = await page.locator(`${card} .fx-holdings thead th`).allTextContents();
    if (!head.includes('Price') || !head.includes('Year')) throw new Error(`columns: ${head.join(' | ')}`);
    const vti = page.locator(`${card} tbody.fx-hold:has(strong:text-is("VTI"))`);
    const price = await vti.locator('.fx-holdprice').textContent();
    if (price.replace(/\s/g, '') !== '$285.93') throw new Error(`VTI's price: ${price} (26,420 for 92.4 shares)`);
    if (!(await vti.locator('.fx-holdtrend svg').count())) throw new Error('no trend for VTI');
  } },
  // One line, of the accounts picked (the owner: "one trend line that I can choose to only show one, two together, all three"):
  // from all, a tap shows one alone, another adds to it, a tap again takes it off. The value, the figures and the positions
  // are of those too. The line starts the day all of them had a balance: no cliff where the Roth joins.
  ...[['on the computer', 1280, undefined], ['on a phone', 390, ['companion', 'finances']]].map(([where, w, phone]) => ({ name: `Finances: Investments, one line of the accounts picked, ${where}`, screen: 'finances', ...(phone ? { phone } : {}),
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'roth' ? { ...a, history: a.history.slice(-5) } : a)) } } }, run: async (page) => {
    await page.setViewportSize({ width: w, height: 900 });
    await finTab(page, 'Investments', { timeout: 5000 });
    const at = async () => page.evaluate(() => ({ lines: [...document.querySelectorAll('#finRoot .fx-trend figure')].map((f) => f.getAttribute('aria-label')),
      total: document.querySelector('#finRoot .fx-investfigs .fx-investfig').textContent, on: [...document.querySelectorAll('#finRoot .fx-pick[aria-pressed=true]')].map((b) => b.dataset.account || 'all').join(),
      held: [...new Set([...document.querySelectorAll('#finRoot tbody.fx-hold .fx-holdwho small')].map((s) => s.firstChild.textContent))].sort().join() }));
    const want = async (on, total, line, held) => { const g = await at(); if (g.lines.length !== 1 || g.on !== on || g.total !== total || !g.lines[0].startsWith(line) || (held && g.held !== held)) throw new Error(`${on}: ${JSON.stringify(g)}`); };
    const tap = (id) => page.click(`#finRoot .fx-pick[data-account="${id}"]`);
    await page.waitForSelector('#finRoot .fx-trend figure svg', { timeout: 5000 });
    await want('all', '$61,300.00', 'Fidelity 401(k) and Roth IRA and Robinhood from Oct');
    await tap('k401');
    await want('k401', '$38,500.00', 'Fidelity 401(k) from Jul 31', 'Fidelity 401(k)');
    await tap('brk');
    await want('k401,brk', '$46,700.00', 'Fidelity 401(k) and Robinhood from Jul 31', 'Fidelity 401(k),Robinhood');
    await tap('k401');
    await want('brk', '$8,200.00', 'Robinhood from Jul 31', 'Robinhood');
    await tap('roth'); await tap('k401');
    await want('all', '$61,300.00', 'Fidelity 401(k) and Roth IRA and Robinhood from Oct');
    await tap('k401');
    await page.click('#finRoot .fx-trendhead [role=radio]:text-is("1M")');
    await want('k401', '$38,500.00', 'Fidelity 401(k) from Sep 30');
    await page.click('#finRoot .fx-pick:has-text("All accounts")');
    await page.selectOption('#finRoot .fx-holdhead select', 'gain');
    if ((await page.textContent('#finRoot tbody.fx-hold strong')) !== 'NVDA') throw new Error('best gain first is not NVDA');
    if (await page.locator('#finRoot button:text-is("Read now")').count()) throw new Error('Read now is still there');
    // Slim: the whole card in under two screens of a phone.
    const tall = await page.$eval('#finRoot .fx-invest', (e) => e.offsetHeight);
    if (tall > (w < 700 ? 1500 : 1150)) throw new Error(`the card is ${tall}px tall`);
  } })),
  // Money put in is not growth: once what was paid in is kept at both ends of the line, it says how much of the change was
  // put in and how much was made, and drops the percent that counted both. Any picked account without it: as before.
  ...[['on the computer', undefined], ['on a phone', ['companion', 'finances']]].map(([where, phone]) => ({ name: `Finances: Investments tells money put in from gain, ${where}`, screen: 'finances', ...(phone ? { phone } : {}),
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'k401' ? { ...a, paidIn: [{ date: '2026-09-01', amount: 25000 }, { date: finances.today, amount: 25600 }] } : a)) } } }, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Investments', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-trend figure svg', { timeout: 5000 });
    await page.click('#finRoot .fx-trendhead [role=radio]:text-is("1M")');
    if (await page.locator('.fx-trendput').count()) throw new Error('all accounts: put in is said with two accounts unknown');
    if (!(await page.textContent('.fx-trendby')).includes('%')) throw new Error('all accounts: no percent');
    await page.click('#finRoot .fx-pick[data-account="k401"]');
    await page.waitForSelector('.fx-trendput', { timeout: 3000 });
    const by = await page.textContent('.fx-trendby'), put = await page.textContent('.fx-trendput');
    const n = (s) => Number(s.replace(/[^0-9−-]/g, '').replace('−', '-'));
    const [, inn, gain] = put.match(/Put in (.*?) · Gain (.*)$/) || [];
    if (n(inn) !== 600 || Math.abs(n(by.split('since')[0]) - 600 - n(gain)) > 1) throw new Error(`“${by}”, then “${put}”`);
    if (by.includes('%')) throw new Error(`the percent still counts what was put in: ${by}`);
    const month = await page.textContent('.fx-investfigs > div:has(.fx-caption:text-is("This month"))');
    if (!month.includes('Put in $600') || month.includes('%')) throw new Error(`This month: ${month}`);
  } })),
  // Set against a followed ticker: the same money in it, deposits and all, where what was put in is known; else only how the
  // ticker did. One with no prices that far back says so; nothing is said once it's set back.
  ...[['on the computer', undefined], ['on a phone', ['companion', 'finances']]].map(([where, phone]) => ({ name: `Finances: Investments set against a followed ticker, ${where}`, screen: 'finances', ...(phone ? { phone } : {}),
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'k401' ? { ...a, paidIn: [{ date: '2026-09-01', amount: 25000 }, { date: '2026-10-15', amount: 25600 }] } : a)),
      watch: [{ symbol: 'VOO', name: 'Vanguard S&P 500 ETF', dataSource: 'YAHOO', currency: 'USD', since: '2026-10-30', from: 120, price: 120, history: Array.from({ length: 43 }, (_, i) => new Date(Date.UTC(2026, 8, 18 + i)).toISOString().slice(0, 10)).map((date) => ({ date, amount: date < '2026-10-15' ? 100 : 120 })) },
        { symbol: 'GLBX', dataSource: 'YAHOO', currency: 'USD', since: '2026-10-29', from: 45, price: 48, history: [{ date: '2026-10-29', amount: 45 }, { date: '2026-10-30', amount: 48 }] },
        { symbol: 'EUX', dataSource: 'YAHOO', currency: 'EUR', since: '2026-10-29', from: 45, price: 48, history: [{ date: '2026-10-30', amount: 48 }] }] } } }, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Investments', { timeout: 5000 });
    await page.click('#finRoot .fx-trendhead [role=radio]:text-is("1M")', { timeout: 5000 });
    const card = (sym) => `#finRoot .fx-comparecard[data-symbol="${sym}"]`, line = '#finRoot .fx-line.against';
    if (phone) { if (await page.$('#finRoot .fx-comparecard')) throw new Error('the cards are out before a tap'); await page.click('#finRoot .fx-askcompare'); }
    // Cards to tick took the place of the list: one kept in another currency is not offered.
    if (await page.$('#finRoot .fx-trendhead select')) throw new Error('the list to compare with is still there');
    const offered = await page.$$eval('#finRoot .fx-comparecard > span', (o) => o.map((x) => x.textContent));
    if (!['S&P 500,US stocks,Overseas,Bonds,GLBX', 'S&P 500,GLBX'].includes(offered.join())) throw new Error('offered: ' + offered);
    if (await page.$(line + ', #finRoot .fx-comparecard[aria-pressed="true"]')) throw new Error('compared before it was asked');
    if (await page.textContent(card('VOO') + ' b') !== '+20.0%') throw new Error('VOO: ' + await page.textContent(card('VOO')));
    await page.click(card('VOO'));
    await page.waitForSelector('#finRoot .fx-noline', { timeout: 3000 });
    if (await page.$(line)) throw new Error('a line drawn with what was put in unknown');
    await page.click('#finRoot .fx-pick[data-account="k401"]');
    await page.waitForSelector(line, { timeout: 3000, state: 'attached' });
    if (await page.$('#finRoot .fx-noline')) throw new Error('a line, and it says there is none');
    // Worth the same on the first day, up 20%, and the 600 put in on the day it had risen already.
    const n = (s) => Number(s.replace(/[^0-9]/g, ''));
    const label = await page.getAttribute('#finRoot .fx-trend figure', 'aria-label'), end = Number(label.match(/to \$([\d,.]+) today/)[1].replace(/,/g, ''));
    const by = (await page.textContent('.fx-trendby')).split('since')[0], start = end - n(by) * (/−/.test(by) ? -1 : 1);
    const [, apart, way] = (await page.textContent(card('VOO') + ' small')).match(/^(.*?) (ahead|behind)$/) || [];
    const same = start * 1.2 + 600;
    if (Math.abs(n(apart) - Math.abs(end - same)) > 2 || way !== (end < same ? 'behind' : 'ahead')) throw new Error(`${start} to ${end}, ${same} in VOO: ${await page.textContent(card('VOO'))}`);
    const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (over > 0) throw new Error(`the page scrolls sideways by ${over}`);
    // Two at once; one with no prices that far back says so, and draws nothing.
    await page.click(card('GLBX'));
    await page.waitForSelector(card('GLBX') + ':has-text("No price on")', { timeout: 3000 });
    if (await page.locator(line).count() !== 1) throw new Error('a line drawn without its prices');
    await assertCleanLayout(page);
    await page.click(card('VOO'));
    await page.waitForSelector(line, { state: 'detached', timeout: 3000 });
    if (await page.getAttribute(card('GLBX'), 'aria-pressed') !== 'true') throw new Error('taking one off took both');
  } })),
  // Each holding's bar: right for a gain, left for a loss, the longest the most any did; none with amounts hidden.
  ...[false, true].map((hideAmounts) => ({ name: `Finances: each holding has a gain bar${hideAmounts ? ', none with amounts hidden' : ''}`, screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, hideAmounts } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-holdgain', { timeout: 5000, state: 'attached' });
    const bars = await page.$$eval('#finRoot .fx-invest .fx-hold', (rows) => rows.map((r) => { const b = r.querySelector('.fx-gainbar'); return { said: r.querySelector('.fx-holdgain').textContent, down: b?.classList.contains('down'), wide: b && parseFloat(b.firstChild.style.width) }; }).filter((x) => x.said));
    if (hideAmounts) { if (bars.some((b) => b.wide !== null)) throw new Error('A bar gives a hidden gain away'); return; }
    if (!bars.length || bars.some((b) => b.down !== b.said.startsWith('−'))) throw new Error(JSON.stringify(bars));
    if (Math.max(...bars.map((b) => b.wide)) > 50) throw new Error('A bar runs past its half');
  } })),
  // Nothing followed yet: the S&P 500 is offered, and picking it follows VOO.
  { name: 'Finances: Investments offers the S&P 500 to compare with', screen: 'finances', mock: { status: runningToo('ghostfolio'), quotes: { VOO: 556.25 } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    await page.click('#finRoot .fx-comparecard:has-text("S&P 500")', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-comparecard[aria-pressed="true"]:has-text("No price on")', { timeout: 3000 });
    const followed = await page.evaluate(() => window.__MOCK.followed);
    if (String(followed) !== 'VOO') throw new Error('followed: ' + followed);
  } },
  // The Watchlist: tickers followed without owning them, priced at each read, never in the worth.
  // Follow a ticker looks one up and follows it; Unfollow takes it off; one Ghostfolio has no price for says so.
  { name: 'Finances: the Watchlist follows a ticker, says its change since, and unfollows', screen: 'finances', mock: { status: runningToo('ghostfolio'), quotes: { VOO: 556.25 },
    finances: { ...finances, plan: { ...finances.plan, watch: [{ symbol: 'GLBX', name: 'Globex Energy', dataSource: 'YAHOO', currency: 'USD', since: '2026-10-02', from: 45.4, price: 48.12, history: [{ date: '2026-10-02', amount: 45.4 }, { date: '2026-10-20', amount: 46.9 }, { date: '2026-10-30', amount: 48.12 }] }] } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const watch = page.locator('#finRoot .fx-invest .fx-watch');
    const glbx = watch.locator('li:has(strong:text-is("GLBX"))');
    await glbx.waitFor({ timeout: 5000 });
    const said = await glbx.textContent();
    for (const w of ['$48.12', '+6.0% since Oct 2', 'Globex Energy']) if (!said.includes(w)) throw new Error(`GLBX: ${said}`);
    if (!(await glbx.locator('.spark').count())) throw new Error('no line for GLBX');
    const before = await page.textContent('#finRoot .fx-investfigs');
    await watch.locator('button:text-is("Follow a ticker")').click();
    await watch.locator('input').fill('VOO');
    await watch.locator('button:text-is("Look it up")').click();
    await watch.locator('.fx-watchadd li:has(strong:text-is("VOO")) button:text-is("Follow")').click();
    await watch.locator('li:has(strong:text-is("VOO")):has-text("$556.25")').waitFor({ timeout: 5000 });
    if ((await page.textContent('#finRoot .fx-investfigs')) !== before) throw new Error('a followed ticker changed the worth');
    // One Ghostfolio can't price is said, and nothing is added.
    await watch.locator('button:text-is("Follow a ticker")').click();
    await watch.locator('input').fill('AAPL');
    await watch.locator('button:text-is("Look it up")').click();
    await watch.locator('.fx-watchadd li:has(strong:text-is("AAPL")) button:text-is("Follow")').click();
    await watch.locator('[role="alert"]:has-text("no price for AAPL")').waitFor({ timeout: 5000 });
    await glbx.locator('button:text-is("Unfollow")').click();
    await watch.locator('li:has(strong:text-is("GLBX"))').waitFor({ state: 'detached', timeout: 5000 });
  } },
  { name: 'The phone, view only: the Watchlist shows, with nothing to follow or unfollow', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, plan: { ...finances.plan, watch: [{ symbol: 'GLBX', name: 'Globex Energy', since: '2026-10-02', from: 45.4, price: 48.12, history: [] }] } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const watch = page.locator('#finRoot .fx-invest .fx-watch');
    await watch.locator('li:has(strong:text-is("GLBX"))').waitFor({ timeout: 5000 });
    if (await watch.locator('button').count()) throw new Error('a view-only phone can follow or unfollow');
  } },
  // After the first read, Finances reads Ghostfolio once as it opens, the last read being from another day; not again on
  // coming back. Sync now reads it again and says when; an account Ghostfolio has that nothing matched is matched by hand
  // (here, as a new account), kept, and read again.
  { name: 'Finances: Investments read once as Finances opens, Sync now, and a match by hand', screen: 'finances', mock: { status: runningToo('ghostfolio'), investUnmatched: ['Coinbase'] }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} [role=status]:has-text("Read from Ghostfolio at")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text(": 9 holdings in 3 accounts.")`, { timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.investReads)) !== 1) throw new Error('not read once on opening');
    await finTab(page, 'Dashboard');
    await finTab(page, 'Investments');
    await page.waitForTimeout(300);
    if ((await page.evaluate(() => window.__MOCK.investReads)) !== 1) throw new Error('read again on coming back');
    await page.click(`${card} button:text-is("Sync now")`);
    await page.waitForFunction(() => window.__MOCK.investReads === 2, null, { timeout: 5000 });
    await page.waitForSelector(`${card} h2:has-text("from Ghostfolio, read")`, { timeout: 2000 });
    await page.selectOption(`${card} .fx-investleft select`, 'new');
    await page.waitForFunction(() => window.__MOCK.investReads === 3, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const added = plan.accounts.find((a) => a.ghostfolio === 'Coinbase');
    if (!added || added.name !== 'Coinbase' || added.kind !== 'investment') throw new Error('Coinbase not added as an account matched by hand');
  } },
  { name: 'Finances: Investments say why Ghostfolio could not be read', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } }, investProblem: 'Ghostfolio does not answer on this machine: is it running? (Status)' }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Sync now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} .formerr[role=alert]:text-is("Could not read Ghostfolio: Ghostfolio does not answer on this machine: is it running? (Status)")`, { timeout: 5000 });
    // What was last read is still shown.
    if ((await page.$$(`${card} tbody.fx-hold`)).length !== 5) throw new Error('the holdings went with the failed read');
  } },
  // Read only on Sync now, when so set: opening Finances reads nothing; the box turns the morning's read back on.
  { name: 'Finances: Investments read only on Sync now, when so set', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const box = '#finRoot .fx-invest .fx-investauto input[type=checkbox]';
    await page.waitForSelector(box, { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.evaluate(() => window.__MOCK.investReads)) throw new Error('read on opening, set to read by hand');
    if (await page.isChecked(box)) throw new Error('the box says it reads each day');
    await page.click(box);
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved.at(-1).readByHand)) throw new Error('still read by hand');
  } },
  // Never read: with Ghostfolio running, the card says what it would read and that only symbols leave the homelab.
  { name: 'Finances: Investments never read offer a first read', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, holdingsRead: undefined, accounts: finances.plan.accounts.map(({ holdings, ...a }) => a) } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} .fx-investintro:has-text("Only ticker symbols leave the homelab")`, { timeout: 5000 });
    await page.waitForSelector(`${card} button:text-is("Sync now")`, { timeout: 2000 });
    if (await page.evaluate(() => window.__MOCK.investReads)) throw new Error('read before the first Sync now');
  } },
  // A first read of a Ghostfolio with nothing in it yet still says the token worked, and what to add there.
  { name: 'Finances: Investments say the token worked when Ghostfolio is still empty', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, holdingsRead: undefined, accounts: finances.plan.accounts.map(({ holdings, ...a }) => a) } }, investAccounts: 0, investHoldings: 0 }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Sync now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Signed in to Ghostfolio at")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("it has no accounts yet. Add yours there, named as they are here, then Sync now.")`, { timeout: 2000 });
    if (await page.$(`${card} .fx-investintro`)) throw new Error('"nothing matched" said beside the read');
    await page.evaluate(() => { window.__MOCK.investAccounts = 2; });
    await page.click(`${card} button:text-is("Sync now")`);
    await page.waitForSelector(`${card} [role=status]:has-text("its 2 accounts hold nothing yet. Add a buy for each holding there, then Sync now.")`, { timeout: 5000 });
  } },
  // Add a holding: a buy typed on the card, the ticker picked from what Ghostfolio finds, put into Ghostfolio, then read back.
  { name: 'Finances: Investments add a buy to Ghostfolio from the card', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Add a holding")`, { timeout: 5000 });
    const form = `${card} form.fx-investadd`;
    await page.waitForSelector(`${form} h3:text-is("Add a holding")`, { timeout: 2000 });
    // Nothing picked yet: said, and Ghostfolio is not asked.
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(`${form} .formerr:text-is("Type a ticker or a name, then pick it from the list.")`, { timeout: 2000 });
    await page.selectOption(`${form} select`, 'k401');
    await page.fill(`${form} input[placeholder^="A ticker"]`, 'vti');
    await page.click(`${form} button.fx-symbol:has(strong:text-is("VTI"))`, { timeout: 3000 });
    await page.waitForSelector(`${form} .fx-symbolpicked:has-text("Vanguard Total Stock Market")`, { timeout: 2000 });
    if ((await page.inputValue(`${form} input[placeholder^="A ticker"]`)) !== 'VTI') throw new Error('the box does not say what was picked');
    await page.fill(`${form} input[placeholder="10"]`, '0');
    await page.fill(`${form} .moneyfield input`, '2000');
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(`${form} .formerr:text-is("How many shares: more than 0.")`, { timeout: 2000 });
    if (await page.evaluate(() => window.__MOCK.investAdded)) throw new Error('Ghostfolio asked with 0 shares');
    // A part of a share: 11.038 is eleven and a bit, not eleven thousand; what a share comes to is said before it goes.
    await page.fill(`${form} input[placeholder="10"]`, '11.038');
    await page.fill(`${form} .moneyfield input`, '6653.35');
    await page.waitForSelector(`${form} .fx-eachshare:text-is("11.038 shares at $602.77 each.")`, { timeout: 2000 });
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(form, { state: 'detached', timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Added to Ghostfolio: bought 11.038 VTI. Read again at")`, { timeout: 2000 });
    const x = await page.evaluate(() => window.__MOCK.investAdded[0]);
    if (x.account !== 'k401' || x.symbol !== 'VTI' || x.dataSource !== 'YAHOO' || x.currency !== 'USD' || x.shares !== 11.038 || x.total !== 6653.35 || x.sold || x.newName || !/^\d{4}-\d\d-\d\d$/.test(x.date)) throw new Error(`sent ${JSON.stringify(x)}`);
  } },
  // A holding Ghostfolio has no prices for yet: worth today's price it looked up, and said so in its details; one with prices says nothing.
  { name: 'Finances: Investments say a worth is today\'s price while Ghostfolio has none of its own', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'roth' ? { ...a, holdings: a.holdings.map((h) => (h.symbol === 'VOO' ? { ...h, quoted: true } : h)) } : a)) } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} tbody.fx-hold:has(strong:text-is("VOO")) button.fx-holdbtn`, { timeout: 5000 });
    await page.waitForSelector(`${card} tbody.fx-hold:has(strong:text-is("VOO")) .fx-quoted:has-text("Ghostfolio has no prices of its own for VOO yet")`, { timeout: 2000 });
    await page.click(`${card} tbody.fx-hold:has(strong:text-is("BND")) button.fx-holdbtn`, { timeout: 5000 });
    await page.waitForSelector(`${card} tbody.fx-hold:has(strong:text-is("BND")) .fx-holdhist`, { timeout: 2000 });
    if (await page.$(`${card} tbody.fx-hold:has(strong:text-is("BND")) .fx-quoted`)) throw new Error('a holding with prices said to have none');
  } },
  // Ghostfolio's holdings counted VOO a thousand times over (its buys say 8): the card showed millions. Sync now brings the
  // count from the buys and sales, the holding says so in one line, and the totals come back to what was paid and a little
  // more; a holding that agreed says nothing. One whose buys and sales couldn't be read, worth far more than was paid, says to check it.
  { name: 'Finances: Investments use the buys and sales when Ghostfolio counts a holding wrong', screen: 'finances', mock: (() => {
    const roth = finances.plan.accounts.find((a) => a.id === 'roth');
    const voo = roth.holdings.find((h) => h.symbol === 'VOO');
    const wrong = { ...roth, balance: roth.balance - voo.value + voo.value * 1000, holdings: roth.holdings.map((h) => (h === voo ? { ...h, shares: h.shares * 1000, value: h.value * 1000, quoted: true } : h)) };
    const right = { ...roth, holdings: roth.holdings.map((h) => (h === voo ? { ...h, quoted: true, recounted: true } : h)) };
    return { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true, accounts: finances.plan.accounts.map((a) => (a.id === 'roth' ? wrong : a)) } }, investedRead: { roth: right } };
  })(), run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    const fig = async (n) => Number((await page.textContent(`${card} .fx-investfigs > div:nth-child(${n}) .fx-investfig`)).replace(/[^0-9.]/g, ''));
    const voo = `${card} tbody.fx-hold:has(strong:text-is("VOO"))`;
    await page.waitForSelector(`${voo} .fx-holdshares:text-is("8,000")`, { timeout: 5000 });
    await page.click(`${card} button:text-is("Sync now")`);
    await page.waitForFunction(() => window.__MOCK.investReads === 1, null, { timeout: 5000 });
    // Worth what was paid and a little more, not millions.
    const total = await fig(1), paid = await fig(2);
    if (!(total > paid * 0.9 && total < paid * 2)) throw new Error(`total ${total} against ${paid} paid`);
    await page.waitForSelector(`${voo} .fx-holdshares:text-is("8")`, { timeout: 2000 });
    await page.click(`${voo} button.fx-holdbtn`);
    await page.waitForSelector(`${voo} .fx-recounted:text-is("Ghostfolio's holdings count disagreed with its buys and sales; this uses the buys and sales.")`, { timeout: 2000 });
    if (await page.$(`${voo} .fx-doubtful`)) throw new Error('a recounted holding said to check');
    const bnd = `${card} tbody.fx-hold:has(strong:text-is("BND"))`;
    await page.click(`${bnd} button.fx-holdbtn`);
    await page.waitForSelector(`${bnd} .fx-holdhist`, { timeout: 2000 });
    if (await page.$(`${bnd} .fx-recounted, ${bnd} .fx-doubtful`)) throw new Error('a holding that agreed said it did not');
  } },
  { name: 'Finances: Investments say to check a holding worth far more than was paid', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'roth' ? { ...a, holdings: a.holdings.map((h) => (h.symbol === 'VOO' ? { ...h, doubtful: true } : h)) } : a)) } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const voo = '#finRoot .fx-invest tbody.fx-hold:has(strong:text-is("VOO"))';
    await page.click(`${voo} button.fx-holdbtn`, { timeout: 5000 });
    await page.waitForSelector(`${voo} .fx-doubtful:has-text("This looks wrong: check VOO in Ghostfolio.")`, { timeout: 2000 });
  } },
  // A buy typed wrong, put right from the card: an open holding lists its buys and sales from Ghostfolio, each to Change (what
  // is typed checked first; Ghostfolio's no said in its words, the form kept) or Delete (asked first; Keep it leaves it). Each
  // reads Ghostfolio again, so the row and the figures follow; the last buy deleted takes the holding off the card.
  { name: 'Finances: Investments change a buy typed wrong, and delete one', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    const voo = `${card} tbody.fx-hold:has(strong:text-is("VOO"))`;
    await page.click(`${voo} button.fx-holdbtn`, { timeout: 5000 });
    const trades = `${voo} .fx-trades`;
    await page.waitForSelector(`${trades} h4:text-is("Buys and sales in Ghostfolio")`, { timeout: 2000 });
    const line = `${trades} li.fx-trade:has-text("Bought 8 shares")`;
    await page.waitForSelector(`${line}:has-text("paid $3,620.00")`, { timeout: 3000 });
    await page.click(`${line} button:text-is("Change")`);
    const form = `${trades} form.fx-tradeform`;
    await page.waitForSelector(`${form} h3:text-is("Change this buy of VOO")`, { timeout: 2000 });
    if ((await page.inputValue(`${form} .moneyfield input`)) !== '3620.00') throw new Error('the form does not start from what Ghostfolio has');
    await page.fill(`${form} label:has-text("Shares") input`, '0');
    await page.click(`${form} button:text-is("Save in Ghostfolio")`);
    await page.waitForSelector(`${form} .formerr:text-is("How many shares: more than 0.")`, { timeout: 2000 });
    if (await page.evaluate(() => window.__MOCK.investChanged)) throw new Error('Ghostfolio asked with 0 shares');
    await page.fill(`${form} label:has-text("Shares") input`, '8');
    await page.fill(`${form} .moneyfield input`, '4,000');
    await page.evaluate(() => { window.__MOCK.investTradeProblem = 'Ghostfolio did not take it: date must be a valid ISO 8601 date string'; });
    await page.click(`${form} button:text-is("Save in Ghostfolio")`);
    await page.waitForSelector(`${form} .formerr:has-text("date must be a valid")`, { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.investTradeProblem = ''; });
    await page.click(`${form} button:text-is("Save in Ghostfolio")`);
    await page.waitForSelector(form, { state: 'detached', timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Changed in Ghostfolio: the buy of VOO on")`, { timeout: 2000 });
    const x = await page.evaluate(() => window.__MOCK.investChanged[0]);
    if (x.account !== 'roth' || x.symbol !== 'VOO' || x.shares !== 8 || x.total !== 4000 || x.sold || !x.id) throw new Error(`sent ${JSON.stringify(x)}`);
    await page.waitForSelector(`${voo} .fx-holdpaid:has-text("$4,000.00")`, { timeout: 3000 });
    await page.waitForSelector(`${line}:has-text("paid $4,000.00")`, { timeout: 3000 });
    // Delete: asked first; Keep it leaves it.
    await page.click(`${line} button:text-is("Delete")`);
    await page.waitForSelector(`${line} [role=group]:has-text("Delete it from Ghostfolio?")`, { timeout: 2000 });
    await page.click(`${line} button:text-is("Keep it")`);
    await page.waitForSelector(`${line} button:text-is("Change")`, { timeout: 2000 });
    if (await page.evaluate(() => window.__MOCK.investDeleted)) throw new Error('deleted after Keep it');
    await page.click(`${line} button:text-is("Delete")`);
    await page.click(`${line} .fx-tradeask button:text-is("Delete")`);
    await page.waitForSelector(voo, { state: 'detached', timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Deleted from Ghostfolio: the buy of VOO on")`, { timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.investDeleted)).length !== 1) throw new Error('not deleted once');
    await page.waitForSelector(`${card} .fx-investfigs .fx-sub:text-is("8 holdings in 3 accounts")`, { timeout: 2000 });
  } },
  // A sale into a new account, made in Finances and Ghostfolio by one name; turned down by Ghostfolio first, in its words, the form kept.
  { name: 'Finances: Investments add a sale into a new account, and say why Ghostfolio turned it down', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } }, investAddProblem: 'Ghostfolio did not take it: Could not find a price for the asset AAPL' }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Add a holding")`, { timeout: 5000 });
    const form = `${card} form.fx-investadd`;
    await page.click(`${form} .seg button:text-is("Sold")`);
    await page.waitForSelector(`${form} label:has-text("What you got in all")`, { timeout: 2000 });
    await page.selectOption(`${form} select`, 'new');
    await page.fill(`${form} input[placeholder="Roth IRA"]`, 'Coinbase');
    await page.fill(`${form} input[placeholder^="A ticker"]`, 'apple');
    await page.click(`${form} button.fx-symbol:has(strong:text-is("AAPL"))`, { timeout: 3000 });
    await page.fill(`${form} input[placeholder="10"]`, '2');
    await page.fill(`${form} .moneyfield input`, '450');
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(`${form} .formerr:text-is("Ghostfolio did not take it: Could not find a price for the asset AAPL")`, { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.investAddProblem = ''; });
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(form, { state: 'detached', timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Added to Ghostfolio: sold 2 AAPL, in Coinbase.")`, { timeout: 2000 });
    const x = await page.evaluate(() => window.__MOCK.investAdded[0]);
    if (x.account || x.newName !== 'Coinbase' || !x.sold || x.shares !== 2 || x.total !== 450) throw new Error(`sent ${JSON.stringify(x)}`);
  } },
  { name: 'Finances: Investments say when Ghostfolio finds nothing, and Cancel closes the form', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Add a holding")`, { timeout: 5000 });
    const form = `${card} form.fx-investadd`;
    await page.fill(`${form} input[placeholder^="A ticker"]`, 'zzzz');
    await page.waitForSelector(`${form} #investFound:has-text("Ghostfolio found nothing for “zzzz”.")`, { timeout: 3000 });
    await page.click(`${form} button:text-is("Cancel")`);
    await page.waitForSelector(form, { state: 'detached', timeout: 2000 });
    await page.waitForSelector(`${card} button:text-is("Add a holding")`, { timeout: 2000 });
  } },
  // A phone allowed to change Finances reads Ghostfolio and adds a holding through the computer, as the computer does.
  { name: 'The phone: Investments read and add a holding, allowed to change Finances', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Sync now")`, { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.investReads === 1, null, { timeout: 5000 });
    await page.click(`${card} button:text-is("Add a holding")`);
    const form = `${card} form.fx-investadd`;
    await page.fill(`${form} input[placeholder^="A ticker"]`, 'voo');
    await page.click(`${form} button.fx-symbol:has(strong:text-is("VOO"))`, { timeout: 3000 });
    await page.fill(`${form} input[placeholder="10"]`, '2');
    await page.fill(`${form} .moneyfield input`, '1000');
    await page.click(`${form} button:text-is("Add to Ghostfolio")`);
    await page.waitForSelector(form, { state: 'detached', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.investAdded?.[0]?.symbol)) !== 'VOO') throw new Error('not added from the phone');
  } },
  // Status not reporting Ghostfolio (it runs elsewhere, or Status has not been read yet): the card still offers a first read and Add.
  { name: 'Finances: Investments offer a first read and Add a holding with Ghostfolio not on Status', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, holdingsRead: undefined, accounts: finances.plan.accounts.map(({ holdings, ...a }) => a) } } }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} button:text-is("Sync now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} button:text-is("Add a holding")`, { timeout: 2000 });
  } },
  { name: 'The phone, view only: Investments shown, with nothing to read or match', screen: 'finances', phone: ['companion', 'finances'], mock: { status: runningToo('ghostfolio'), finances: { ...finances, readOnly: true }, investUnmatched: ['Coinbase'] }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} button.fx-holdbtn:has(strong:text-is("VTI"))`, { timeout: 5000 });
    if (await page.$(`${card} button:text-is("Sync now")`) || await page.$(`${card} .fx-investauto`) || await page.$(`${card} select:not(.fx-payorder)`)) throw new Error('something to read or change on a phone allowed only to look');
    await page.waitForTimeout(300);
    if (await page.evaluate(() => window.__MOCK.investReads)) throw new Error('read on a phone');
    await page.click(`${card} button.fx-holdbtn:has(strong:text-is("VTI"))`);
    await page.waitForSelector(`${card} .fx-holddetail svg`, { timeout: 2000 });
  } },
  // Ghostfolio in a container the homelab did not start (Status: Runs elsewhere) still answers on its port: Finances reads
  // it once as it opens (the last read being old), and Update balances offers From Ghostfolio, as for one it runs itself.
  { name: 'Finances: a Ghostfolio that runs elsewhere is read as Finances opens, and offered in Update balances', screen: 'finances', mock: { status: { ...status, apps: [...status.apps, { id: 'ghostfolio', name: 'Ghostfolio', state: 'elsewhere', container: 'my-ghostfolio' }] } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.investReads === 1, null, { timeout: 5000 });
    await finAdd(page, 'Update balances');
    await page.waitForSelector('#finSheet button:text-is("From Ghostfolio")', { timeout: 5000 });
  } },
  // The Dashboard's latest transactions: the five newest (today's Costco first, Lumora Pro on Oct 23 left out), each opening its form; See all opens
  // Transactions. With no ledger, no card; on a phone allowed only to look, the rows open nothing.
  // The Dashboard's Investments card (with its "+3.1% this month"): what the
  // brokerage, the IRA and the 401(k) hold together, the change since the 1st as a chip, and each account largest first
  // with its own change; the card opens Net worth.
  { name: "Finances: the Dashboard's Investments, with this month's change", screen: 'finances', run: async (page) => {
    const card = page.locator('#finRoot .fx-investsum');
    await card.waitFor({ timeout: 5000 });
    await card.scrollIntoViewIfNeeded();
    if ((await card.locator('.card-figurelabel').textContent()) !== '3 accounts') throw new Error(`label: ${await card.locator('.card-figurelabel').textContent()}`);
    const chip = (await card.locator('.chip-cmp').textContent()).replace(/\s+/g, ' ').trim();
    if (!/^[+−]\d+\.\d% ?this month$/.test(chip)) throw new Error(`the chip: ${chip}`);
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      await card.screenshot({ path: join(process.env.SMOKE_SHOTS, `investments-card-${await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) });
    }
    const names = await card.locator('.fx-rows li .grow').allTextContents();
    if (names.map((n) => n.trim()).join() !== 'Fidelity 401(k),Roth IRA,Robinhood') throw new Error(`rows: ${names}`);
    await card.locator('button[aria-label="Open Investments"]').click();
    await page.waitForSelector('#finRoot .fx-invest', { timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`its ↗ opened ${await finAt(page)}`);
  } },
  // A brokerage, a Roth IRA, and a 401(k) are one group, Investments; the home and car are Home & car.
  { name: 'Finances: Investments holds the brokerage, the IRA, and the 401(k)', screen: 'finances', run: async (page) => {
    const groups = await page.$$eval('#finNav .fx-balance', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (!groups.some((g) => g.includes('Investments') && g.includes('$61.3k')) || groups.some((g) => g.includes('Retirement'))) throw new Error(`the groups: ${groups}`);
    if (!groups.some((g) => g.includes('Home & car'))) throw new Error(`the groups: ${groups}`);
  } },
  // Nothing followed: the Watchlist's one line sits under its name, with none left over below it. On a phone a
  // holding's gain is its percent alone, with no bar.
  { name: 'The phone: an empty Watchlist is one line, and a holding has no gain bar', screen: 'finances', phone: ['companion', 'finances'], mock: { status: runningToo('ghostfolio') }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Investments', { timeout: 5000 });
    const watch = page.locator('#finRoot .fx-watch');
    await watch.waitFor({ timeout: 5000 });
    const said = (await watch.locator('.fx-watchhead .fx-sub').textContent()).trim();
    if (said !== 'Prices of what you don’t own') throw new Error('it says ' + said);
    if (await watch.locator('.fx-say').count()) throw new Error('a second line is left under the Watchlist');
    if (await page.locator('#finRoot .fx-gainbar:visible').count()) throw new Error('a bar shows under a gain');
  } },
];
