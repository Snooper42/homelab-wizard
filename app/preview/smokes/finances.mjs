// Finances' smokes: every page, its forms and imports, the phone's Finances.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { LOGO_FX, acctForm, apps, collected, finAdd, finAt, finCardPage, finMore, finTab, finances, flowTypical, history, host, householdShared, keptInPage, ledger, ledgerMonths, logoSheet, makePrivate, mock, moneyIn, movedIn, paidCards, papersMock, people, ratedLoans, reviewLedger, runningToo, since, status, wallosSubs, withWallos } from '../fixtures.mjs';

export const financesSmokes = [
  { name: 'Finances: the Dashboard is arranged, kept on this device, and Reset', screen: 'finances', run: async (page) => {
    const ids = () => page.$$eval('#finRoot .fx-board.arranged > .fx-slot', (l) => l.filter((x) => x.querySelector('.card')).map((x) => x.dataset.card));
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-board.arranged.editing .fx-slot[data-card="networth"] .fx-slotbar', { timeout: 5000 });
    const before = await ids();
    await page.click('#finRoot .fx-slot[data-card="networth"] button[aria-label="Move Net worth up"]');
    const moved = await ids();
    if (moved.indexOf('networth') !== before.indexOf('networth') - 1) throw new Error(`Net worth didn't move up: ${before.join(' ')} → ${moved.join(' ')}`);
    await page.click('#finRoot .fx-slot[data-card="cashflow"] .fx-widths button:has-text("Full")');
    const wide = await page.evaluate(() => { const s = document.querySelector('#finRoot .fx-slot[data-card="cashflow"]'), b = document.querySelector('#finRoot .fx-board.arranged'); return s.className.includes('w-full') && s.getBoundingClientRect().width > b.getBoundingClientRect().width - 2; });
    if (!wide) throw new Error('Cash flow is not the whole row');
    await page.click('#finRoot .fx-slot[data-card="spent"] button:has-text("Hide")');
    await page.waitForSelector('#finRoot .fx-hiddencards button:has-text("+ Where the money went")', { timeout: 3000 });
    if ((await ids()).includes('spent')) throw new Error('Where the money went still shows');
    await page.click('#finRoot button:text-is("Done")');
    if (await page.locator('#finRoot .fx-slotbar').count()) throw new Error('the bars stayed after Done');
    // Kept on this device: after a reload, as it was left. What the page kept is carried over by hand, as the
    // quitting case does: a reloaded file:// page in this browser can start with empty storage when the machine is
    // busy (a second's wait still lost it, Nov 13 on #678), so the board came back unarranged.
    const stored = await page.evaluate(() => JSON.stringify({ ...localStorage }));
    if (!JSON.parse(stored)['homelab.finances.layout']) throw new Error('the layout was not kept on this device');
    await page.addInitScript((k) => { for (const [key, value] of Object.entries(JSON.parse(k))) localStorage.setItem(key, value); }, stored);
    await page.reload();
    await page.waitForSelector('#finRoot .fx-board.arranged .fx-slot[data-card="networth"] .card', { timeout: 5000 });
    const kept = await ids();
    if (kept.includes('spent') || kept.join(' ') !== moved.filter((id) => id !== 'spent').join(' ')) throw new Error(`not kept: ${kept.join(' ')}, was ${moved.join(' ')}`);
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]');
    await page.click('#finRoot button:text-is("Reset to the usual")');
    await page.click('#finRoot button:text-is("Done")');
    await page.waitForSelector('#finRoot .fx-board:not(.arranged) .fx-widget', { timeout: 3000 });
    if (await page.evaluate(() => localStorage.getItem('homelab.finances.layout'))) throw new Error('Reset kept the layout');
  } },
  { name: 'The phone: the Dashboard has no Arrange, and stacks as before', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.waitForSelector('#finances.active .fx-board .fx-widget', { timeout: 5000 });
    if (await page.locator('#finRoot button[aria-label="Arrange the Dashboard"], #finRoot .fx-board.arranged').count()) throw new Error('the phone offers Arrange');
  } },
  // A change saved while private is sealed again on the phone: the computer gets a new envelope, never the plan; when
  // another of her devices saved first, the save is refused in plain words and hers is shown again.
  { name: 'Private Finances: a change is kept sealed, and one made elsewhere first is said plainly', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true }, run: async (page) => {
    await makePrivate(page, '');
    const save = (cushion) => page.evaluate(async (c) => {
      const v = await window.go.main.App.Finances();
      try { const w = await window.go.main.App.SaveFinances({ ...v.plan, cushion: c }); return { cushion: w.plan.cushion, rev: w.plan.rev }; } catch (e) { return { error: String(e.message) }; }
    }, cushion);
    const before = await page.evaluate(() => window.__MOCK.sealedRev);
    const was = await page.evaluate(() => window.__MOCK.sealed.sealed);
    const r = await save(777);
    const m = await page.evaluate(() => ({ rev: window.__MOCK.sealedRev, saved: window.__MOCK.financesSaved, sealed: window.__MOCK.sealed.sealed }));
    if (r.cushion !== 777 || r.rev !== m.rev || m.rev === before || m.saved || m.sealed === was) throw new Error('the change was not kept sealed: ' + JSON.stringify({ r, before, rev: m.rev, saved: m.saved }));
    await page.evaluate(() => { window.__MOCK.sealedConflict = true; });
    const c = await save(888);
    if (!/changed on another of your devices after this was read/.test(c.error || '')) throw new Error('a save another device beat was not said plainly: ' + JSON.stringify(c));
  } },
  // What the household shares with her (FinancesShared): read-only, beside her own, and still there while hers are
  // locked, as it is the household's and never sealed with hers.
  { name: 'A member’s phone: what the household shares shows read-only, locked or not', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true, shared: householdShared }, run: async (page) => {
    const card = page.locator('#finShared');
    await card.locator(':text("Shared with you")').waitFor({ timeout: 5000 });
    for (const t of ['Coming up', 'Made-up Power', 'Subscriptions', 'Made-up Stream', 'Budgets this month', 'Groceries', '$400 left']) {
      if (!(await card.locator(`:text("${t}")`).count())) throw new Error('the household card has no ' + t);
    }
    if (await card.locator('button, input, a').count()) throw new Error('the household card offers a change');
    await makePrivate(page, '');
    await page.click('#finPrivateOpen button:text-is("Lock")');
    await page.waitForSelector('#finPrivateLocked', { timeout: 3000 });
    if (!(await card.locator(':text("Made-up Power")').isVisible())) throw new Error('locked, the household card went too');
  } },
  { name: 'A member’s phone with nothing shared: no household card', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna' }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-board .fx-widget', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#finShared .fx-household').count()) throw new Error('a household card with nothing shared');
  } },
  // Privacy turned off from her phone, after she confirms: her plan and ledger kept plain again, a sealed receipt
  // opened on the phone and kept plain, the ledger naming it; then the offer to make them private comes back.
  { name: 'Private Finances: turned off from her phone, receipts and all, after she confirms', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true, ledger: { rev: 'l1', transactions: [{ id: 't1', date: '2026-11-02', payee: 'Made-up Grocer', amount: -42.17, receipt: '0'.repeat(31) + '9.jpg' }] }, receipts: { ['0'.repeat(31) + '9.jpg']: 'data:image/jpeg;base64,AAAA' } }, run: async (page) => {
    await makePrivate(page, '');
    const sealed = await page.evaluate(() => Object.values(window.__MOCK.sealedReceipts || {}));
    if (sealed.length !== 1 || sealed[0].includes('AAAA')) throw new Error('the receipt was not sealed: ' + JSON.stringify(sealed));
    await page.click('#finPrivateOpen button:text-is("Turn privacy off…")');
    const ask = page.locator('#finPrivateOff');
    await ask.locator(':text("the person who runs it can read them")').waitFor({ timeout: 3000 });
    if (await page.evaluate(() => window.__MOCK.unsealed)) throw new Error('turned off before she confirmed');
    await ask.locator('button:text-is("Cancel")').click();
    await page.waitForSelector('#finPrivateOpen', { timeout: 3000 });
    await page.click('#finPrivateOpen button:text-is("Turn privacy off…")');
    await page.click('#finPrivateOff button:text-is("Turn privacy off")');
    await page.waitForSelector('#finPrivateOn button:text-is("Make them private…")', { timeout: 8000 });
    const m = await page.evaluate(() => ({ sealed: window.__MOCK.sealed, unsealed: window.__MOCK.unsealed, ledger: window.__MOCK.ledger, saved: window.__MOCK.receiptsSaved }));
    if (m.sealed || !m.unsealed) throw new Error('privacy is still on');
    const t = m.ledger.transactions.find((x) => x.id === 't1');
    if (!t || !/^[0-9a-f]{32}\.jpg$/.test(t.receipt || '') || (m.saved || []).at(-1) !== 'data:image/jpeg;base64,AAAA') throw new Error('the receipt did not come back plain: ' + JSON.stringify({ t, saved: m.saved }));
    await page.waitForSelector('#finRoot:not([hidden]) .fx-board .fx-widget', { timeout: 5000 });
  } },
  // Offline (2E step 6, the page's half): her phone keeps only the sealed copy (IndexedDB), opens it with no
  // connection, keeps a change on the phone and sends it when the homelab answers again.
  { name: 'Private Finances offline: opened with no connection, a change kept and sent when home again', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true }, run: async (page) => {
    const words = await makePrivate(page, '');
    await page.click('#finPrivateOpen button:text-is("Lock")');
    // The page opened afresh away from home: no answer from the computer, nor from /api/me.
    const m = await page.evaluate(() => ({ sealed: window.__MOCK.sealed, sealedRev: window.__MOCK.sealedRev, sealedSaves: window.__MOCK.sealedSaves }));
    await page.evaluate((m) => sessionStorage.setItem('mock.next', JSON.stringify({ ...m, away: true, meAway: true })), m);
    await page.reload();
    await page.evaluate(() => document.documentElement.classList.add('preview', 'companion', 'finances'));
    await page.click('nav button[data-screen="finances"]');
    await page.waitForSelector('#finPrivateLocked', { timeout: 5000 });
    await page.click('#finPrivateLocked button:text-is("Use your recovery code")');
    await page.fill('#finPrivateWords', words.join(' '));
    await page.click('#finPrivateLocked button:text-is("Unlock")');
    await page.waitForSelector('#finPrivateOpen :text("Offline")', { timeout: 8000 });
    await page.waitForSelector('#finRoot:not([hidden]) .fx-board .fx-widget', { timeout: 5000 });
    const before = await page.evaluate(() => window.__MOCK.sealedRev);
    const r = await page.evaluate(async () => { const v = await window.go.main.App.Finances(); const w = await window.go.main.App.SaveFinances({ ...v.plan, cushion: 777 }); return w.plan.cushion; });
    if (r !== 777) throw new Error('the change was not kept on the phone');
    await page.waitForSelector('#finPrivateOpen :text("1 change waits for the homelab")', { timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.sealedRev)) !== before) throw new Error('saved while away?');
    const kept = await keptInPage(page);
    // What's readable in it: its keys, numbers and plain strings, not what's sealed (base64) nor when it was read
    // (a time ending .777 matched "777" by chance, Nov 13 on #686).
    const readable = (json) => { const out = []; const walk = (v) => {
      if (typeof v === 'string') { if (!/^[A-Za-z0-9+/=]+$/.test(v) && !/^\d{4}-\d\d-\d\dT[\d:.]+Z$/.test(v)) out.push(v); }
      else if (typeof v === 'number') out.push(String(v));
      else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) { out.push(k); walk(x); }
    }; walk(JSON.parse(json)); return out.join(' '); };
    if (!/"pending"/.test(kept.sealed) || /cushion|777|Made-up/.test(readable(kept.sealed))) throw new Error('the waiting change is not kept sealed: ' + readable(kept.sealed).slice(0, 300));
    // Home again: sent by itself, and the line goes.
    await page.evaluate(() => { window.__MOCK.away = false; window.dispatchEvent(new Event('online')); });
    await page.waitForFunction((b) => window.__MOCK.sealedRev !== b, before, { timeout: 5000 });
    await page.waitForSelector('#finPrivateOpen:not(:has-text("Offline"))', { timeout: 5000 });
    if (/"pending"/.test((await keptInPage(page)).sealed)) throw new Error('the change sent still waits');
  } },
  { name: 'Private Finances offline: a change another device made meanwhile is said plainly when home again', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true }, run: async (page) => {
    await makePrivate(page, '');
    await page.evaluate(() => { window.__MOCK.away = true; });
    await page.evaluate(async () => { const v = await window.go.main.App.Finances(); await window.go.main.App.SaveFinances({ ...v.plan, cushion: 777 }); });
    await page.waitForSelector('#finPrivateOpen :text("1 change waits for the homelab")', { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.sealedRev = 'sealed-elsewhere'; window.__MOCK.away = false; window.dispatchEvent(new Event('online')); });
    await page.waitForSelector('#finPrivate [role=alert]:has-text("While you were away, your Finances were changed on another of your devices")', { timeout: 5000 });
    if (/"pending"/.test((await keptInPage(page)).sealed)) throw new Error('the beaten change still waits');
  } },
  // Turned off: the sealed copy goes from the phone too.
  { name: 'Private Finances: turned off, nothing kept on the phone', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true }, run: async (page) => {
    await makePrivate(page, '');
    await page.click('#finPrivateOpen button:text-is("Turn privacy off…")');
    await page.click('#finPrivateOff button:text-is("Turn privacy off")');
    await page.waitForSelector('#finPrivateOn button:text-is("Make them private…")', { timeout: 8000 });
    const kept = await keptInPage(page);
    if (kept.sealed !== 'null') throw new Error('the sealed copy is still kept: ' + kept.sealed.slice(0, 100));
  } },
  // The owner, Dec 3: "A proper accounts page." Accounts, in the sidebar's groups: each account's balance, when it was
  // updated (in yellow once over a month), and a line of its last 90 days; a click opens its page, under Accounts.
  // Not Net worth: no What you own there.
  { name: 'Finances: Accounts lists each account by group, when it was updated and its trend, and opens its page', screen: 'finances',
    mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'k401' ? { ...a, updated: '2026-09-10' } : a)) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const list = page.locator('#finRoot .fx-accounts');
    await list.waitFor({ timeout: 5000 });
    const heads = (await list.locator('.fx-acctgroup h2').allTextContents()).map((t) => t.replace(/\s+/g, ' ').trim());
    const order = ['Cash', 'Credit cards', 'Investments', 'Home & Car', 'Loans'];
    if (heads.length !== order.length || heads.some((h, i) => !h.startsWith(order[i]))) throw new Error(`the groups: ${heads.join(' | ')}`);
    const row = (name) => list.locator(`li:has(strong:text-is("${name}"))`);
    if ((await row('Chase Checking').locator('.muted').textContent()).trim() !== 'Updated today') throw new Error(`checking: ${await row('Chase Checking').textContent()}`);
    const old = row('Fidelity 401(k)').locator('.warn');
    if (!(await old.count()) || (await old.textContent()).trim() !== 'Updated Sep 10') throw new Error(`the old one isn't marked: ${await row('Fidelity 401(k)').textContent()}`);
    if (!(await row('Chase Checking').locator('svg.spark').count())) throw new Error('no trend line');
    if (!(await row('Chase Checking').textContent()).includes('$2,512.40')) throw new Error(`checking's balance: ${await row('Chase Checking').textContent()}`);
    if (await page.locator('#finRoot .fx-ownlist, #finRoot .fx-worthchart').count()) throw new Error('Net worth shows on Accounts');
    await row('Chase Checking').locator('.rowopen').click();
    await page.locator('#finRoot .fx-account h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    const trail = (await page.textContent('#shellNav .crumbs ol')).replace(/\s*›\s*/g, ' › ').trim();
    if (trail !== 'Accounts › Chase Checking') throw new Error(`the crumbs: ${trail}`);
    if ((await finAt(page)) !== 'Accounts') throw new Error(`the menu marks ${await finAt(page)}`);
    await page.click('#shellNav .crumbs button.crumb:text-is("Accounts")');
    await list.waitFor({ timeout: 5000 });
  } },
  // F12, Tidy the structure (the owner, Dec 3): Investments and Goals are screens of their own; Net worth is about net
  // worth (its figures, its chart, what's owned and owed, the loans); the accounts paycheck by paycheck are on Accounts.
  { name: 'Finances: Investments and Goals are screens of their own, and Net worth is about net worth', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.locator('#finRoot .fx-worthchart').waitFor({ timeout: 5000 });
    for (const [sel, what] of [['.fx-invest', 'Investments'], ['.fx-goals', 'Goals'], ['.fx-fire', 'Financial independence'], ['.finpost', 'the accounts paycheck by paycheck']]) {
      if (await page.locator(`#finRoot ${sel}`).count()) throw new Error(`${what} still on Net worth`);
    }
    for (const sel of ['.fx-ownlist', '.fx-owelist', '.fx-loans']) if (!(await page.locator(`#finRoot ${sel}`).count())) throw new Error(`${sel} gone from Net worth`);
    // What's owed is a figure, as its neighbours are; how the loans moved is on hover, not a sentence.
    const owed = page.locator('#finRoot .fx-figurecard:has(h2:text-is("What\'s owed"))');
    if (await owed.locator('.fx-say').count()) throw new Error(`What's owed is a sentence: ${await owed.textContent()}`);
    if (!(await owed.textContent()).includes('$300,350')) throw new Error(`What's owed: ${await owed.textContent()}`);
    if (!/^Most of it on loans, \$11,070 smaller than on Jul 31$/.test(await owed.locator('.fx-owedmove').getAttribute('title'))) throw new Error(`its hover: ${await owed.locator('.fx-owedmove').getAttribute('title')}`);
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
    await page.locator('#finRoot .fx-accounts .finpost').first().waitFor({ timeout: 5000 });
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
    await page.click('#shellNav .crumbs button.crumb:text-is("Accounts")');
    await page.click('#finRoot .fx-accounts li:has(strong:text-is("Chase Freedom")) .rowopen', { timeout: 5000 });
    await acct.locator('h2:text-is("Chase Freedom")').waitFor({ timeout: 5000 });
    const due = (await acct.locator('.fx-acctbalance .fx-acctdue').textContent()).replace(/\s+/g, ' ').trim();
    if (!due.includes('Due Nov 21') || !due.includes('$1,324.65')) throw new Error(`its due: ${due}`);
    const card = (await acct.locator('.fx-register li').allTextContents()).map((t) => t.replace(/\s+/g, ' '));
    if (!card[0]?.includes('Costco') || !card[0].includes('$1,240.55') || !card[1]?.includes('$1,154.45')) throw new Error(`the card's register: ${card.join(' | ')}`);
    if (!(await acct.locator('.fx-acctcoming li:has-text("Chase Freedom")').textContent()).includes('+$1,324.65')) throw new Error('its payoff is not money in');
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
  // The owner, Nov 12: clicking an account on Net worth opened the form to update its balance and logo. It opens the
  // account's own page: its balance and a chart of it, its latest transactions, and Update balance and Edit as buttons;
  // Back goes back to Net worth.
  { name: 'Finances: an account opens its own page, with its chart and latest transactions', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const acct = page.locator('#finRoot .fx-account');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    if (await page.locator('#finSheet:not([hidden])').count()) throw new Error('the balance form opened instead of the page');
    // Under Accounts now (the owner, Dec 3: a proper accounts page), wherever it was opened from.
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
    // Back: the account's page, then Net worth.
    await page.keyboard.press('Meta+BracketLeft');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 3000 });
    await page.keyboard.press('Meta+BracketLeft');
    await page.waitForSelector('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 3000 });
  } },
  // The owner, Nov 12: their share of the mortgage goes as a Zelle payment to the person they share it with, and the
  // loan's page should say what's left, and link those payments to it. A loan's page: its share still owed, its
  // payment each month, rate and payoff; the payments linked to it; one over the plan's payment asked about each
  // time (the owner's pick); Link a payment… links another, and the same payee's next ones are offered by themselves.
  { name: 'Finances: a loan’s page lists the payments linked to it, and links another', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'z1', date: '2026-10-01', account: 'chk', amount: -1845, payee: 'Zelle to Sam', category: 'Housing', payment: 'mortgagepay' },
    { id: 'z2', date: '2026-09-01', account: 'chk', amount: -1945, payee: 'Zelle to Sam', category: 'Housing', payment: 'mortgagepay' },
    { id: 'z3', date: '2026-10-29', account: 'chk', amount: -1845, payee: 'Zelle to Sam', category: 'Housing' }] } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .fx-owelist .rowopen:has(strong:text-is("Mortgage"))', { timeout: 5000 });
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
  { name: 'The phone, view only: an account’s page has nothing to change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    const acct = page.locator('#finRoot .fx-account');
    await acct.locator('h2:text-is("Chase Checking")').waitFor({ timeout: 5000 });
    if (await acct.locator('button:text-is("Edit"), button:text-is("Update balance")').count()) throw new Error('a view-only phone can change it');
    if (!(await acct.locator('.fx-acctlatest li').count())) throw new Error('no latest transactions');
  } },
  // ⌘K sends the page the window is on: a Finances tab only to a phone that sees Finances.
  { name: 'The command palette sends the page you are on to a phone', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.keyboard.press('Meta+k'); // the mock's computer is a Mac
    await page.keyboard.type('send');
    const offered = await page.locator('#palette [role=option]').allTextContents();
    if (!offered.some((o) => o.includes("Send Finances › Recurring to Sam's iPhone")) || offered.some((o) => o.includes('The iPad') || o.includes('Anna'))) throw new Error(`offered: ${offered}`);
    await page.click('#palette [role=option]:has-text("Send Finances › Recurring to Sam\'s iPhone")');
    const sent = await page.evaluate(() => window.__MOCK.sent?.at(-1));
    if (sent?.device !== 'p1' || sent.link !== 'homelab://finances/recurring' || sent.title !== 'Finances › Recurring') throw new Error(`sent: ${JSON.stringify(sent)}`);
  } },
  // A form opens at its top with the cursor in its first field; a command's sheet keeps the focus on its first button.
  { name: 'Keyboard: a Finances form opens at its top, the cursor in its first field', screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.waitForTimeout(500);
    const s = await page.evaluate(() => {
      const p = document.querySelector('.panel.sheet:not([hidden])'), f = document.activeElement, t = p.querySelector('h2');
      return { top: p.scrollTop, field: f.matches('input, select, textarea') && p.contains(f), focus: `${f.tagName.toLowerCase()} "${(f.textContent || f.name || '').trim().slice(0, 20)}"`, title: t.getBoundingClientRect().top >= p.getBoundingClientRect().top - 1 };
    });
    if (!s.field) throw new Error(`the focus is on ${s.focus}, not a field`);
    if (s.top > 1 || !s.title) throw new Error(`the form opens scrolled ${Math.round(s.top)} px down, its title out of sight`);
  } },
  // Finances' bars in a contrast theme keep their track, and a low balance is hatched.
  { name: 'Windows high contrast: Finances\' bars keep their colours', screen: 'finances', mock: { platform: 'Win32' }, run: async (page) => {
    await page.emulateMedia({ forcedColors: 'active' });
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.waitForSelector('#finRoot .fx-flow .fx-split > span', { timeout: 5000 });
    // A bar the contrast theme repainted in Canvas would vanish into its card.
    const look = (sel) => page.$$eval(sel, (es) => es.filter((e) => e.checkVisibility()).map((e) => { const t = getComputedStyle(e); return { cls: e.className, adjust: t.forcedColorAdjust, fill: t.backgroundColor, card: getComputedStyle(e.closest('.card')).backgroundColor }; }));
    const bars = [...await look('#finRoot .fx-split > span')];
    await finTab(page, 'Net worth');
    await page.waitForSelector('#finRoot .fx-worthchart .fx-seg', { timeout: 5000 });
    bars.push(...await look('#finRoot .fx-seg'));
    if (!bars.length) throw new Error('no bars');
    const flat = bars.filter((b) => b.adjust !== 'none' || b.fill === b.card || /rgba\(0, 0, 0, 0\)/.test(b.fill));
    if (flat.length) throw new Error(`${flat.length} of ${bars.length} bars lose their colour: ${JSON.stringify(flat[0])}`);
  } },
  // Finances by its own width: the board lays as many widgets in a row as
  // fit, so nothing is crushed (a letter a line) or slides sideways at any
  // text size.
  ...[['Dashboard', 1280, 1], ['Net worth', 1280, 1], ['Net worth', 1440, 1], ['Dashboard', 1280, 1.5], ['Net worth', 1280, 1.5], ['Recurring', 860, 2], ['Pay', 860, 2], ['Net worth', 860, 2]].map(([view, w, zoom]) => ({ name: `Finances, ${view}, ${w}px at text size ${zoom}: nothing crushed or sliding sideways`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: w, height: 800 });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), String(zoom));
    await page.waitForSelector('#finMenu .finmenu', { timeout: 5000 });
    await finTab(page, view);
    await page.waitForTimeout(400);
    const out = await page.evaluate(() => {
      const found = [], m = document.querySelector('main');
      if (m.scrollWidth > m.clientWidth + 1) found.push(`the page slides sideways (${m.scrollWidth} px in ${m.clientWidth})`);
      for (const t of document.querySelectorAll('#finRoot li *, #finRoot .fx-widget h2 *')) {
        if (t.children.length || t.tagName === 'BUTTON' || t.textContent.trim().length < 4 || !t.checkVisibility()) continue;
        const lines = t.getBoundingClientRect().height / (parseFloat(getComputedStyle(t).lineHeight) || 18), words = t.textContent.trim().split(/\s+/).length;
        if (lines > words * 2 + 2) found.push(`"${t.textContent.trim().slice(0, 24)}" takes ${Math.round(lines)} lines`);
      }
      return [...new Set(found)];
    });
    if (out.length) throw new Error(out.slice(0, 5).join('; '));
  } })),
  { name: 'The phone, view only: Finances with nothing to edit, add, or save, in every view', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, payToday: finances.periods[1].pay } }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    if (!(await page.textContent('#finances .lead')).includes('view only')) throw new Error('the heading does not say view only');
    for (const view of ['Dashboard', 'Recurring', 'Pay', 'Net worth']) {
      await finTab(page, view);
      await page.waitForTimeout(150);
      // What only looks may stay: an account's row on Net worth (it opens the account's page, which only looks: its own case),
      // the views and ranges, the pay period's ‹ › and Today, Renewing soon's, Budgets to watch's, and Goals' See all, Coming up's Calendar, a paycheck's column, Show all, Open Net worth, Export (which saves a copy and changes nothing), checking's two figures (each shows how it adds up), a holding on Investments (it opens its worth at each read), and what opens Transactions on what is behind it (Latest transactions' See all, a category of Spent this month, a month of Cash flow's six, a budget), a card's title that opens what it sums up, the look back's account and how far back, and the order Recurring's payments are listed in.
      const found = await page.evaluate(() => [...document.querySelectorAll('#finances button, #finances select, #finances input')].filter((e) => e.checkVisibility() && !e.closest('.seg, .finpost thead, .fx-clearfig, .fx-moneyflow, .fx-paycheck .fx-actions, #finPeriod, .fx-renewing .fx-actions, .fx-budgets .fx-actions, .fx-comingup .fx-actions, .fx-goals .fx-actions, .fx-more, .fx-export, .fx-holdings, .fx-latest .fx-actions, .fx-spentrows, .fx-monthbars, .fx-budgets .fx-rows, .fx-paytotal, .fx-ownlist .rowopen, .fx-owelist .rowopen, .fx-titleopen, .fx-trend .fx-actions') && !e.matches('button[aria-label^="Open "]')).map((e) => e.textContent.trim() || e.getAttribute('aria-label') || e.tagName));
      if (found.length) throw new Error(`${view}: ${found.join(', ')}`);
    }
    // Net worth's change shows on a phone that may not make changes (.change once hid it).
    if (!(await page.isVisible('.fx-figurecard:has(h2:has-text("Since")) .fx-badge'))) throw new Error('the net worth change is hidden');
  } },
  ...[[390, 844], [320, 568]].map(([w, h]) => ({ name: `The phone, ${w}px: every Finances view fits, nothing slides sideways`, screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    for (const view of ['Dashboard', 'Recurring', 'Pay', 'Net worth']) {
      await finTab(page, view);
      await page.waitForTimeout(200);
      // Point at a chart, if the view has one, so its card shows.
      const plot = page.locator('#finances .fx-worthchart .fx-stackcol.on, #finances .fx-checking .fx-plot').first();
      if (await plot.count()) {
        await plot.scrollIntoViewIfNeeded();
        const box = await plot.boundingBox();
        await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        await page.waitForTimeout(150);
      }
      const bad = await page.evaluate(() => {
        const out = document.documentElement.scrollWidth > innerWidth + 1 ? [`the page is ${document.documentElement.scrollWidth}px wide`] : [];
        const right = document.querySelector('main').getBoundingClientRect().right;
        for (const e of document.querySelectorAll('#finances button, #finances .fx-amount, #finances .num')) {
          const r = e.getBoundingClientRect();
          if (e.checkVisibility() && r.width && r.right > right + 1 && !e.closest('.seg, .finpostscroll')) out.push(`${(e.textContent || '').trim().slice(0, 30)} ends at ${Math.round(r.right)}px`);
        }
        // A chart's card stays inside the chart's.
        for (const e of document.querySelectorAll('#finances .fx-tip')) {
          const r = e.getBoundingClientRect(), card = e.closest('.card').getBoundingClientRect();
          if (r.right > card.right + 1 || r.left < card.left - 1) out.push(`a chart's card runs past its card (${Math.round(r.left)}–${Math.round(r.right)}px)`);
        }
        // A pick may scroll inside its card, never run past it.
        for (const e of document.querySelectorAll('#finances .seg')) {
          const r = e.getBoundingClientRect(), card = e.closest('.card')?.getBoundingClientRect();
          if (e.checkVisibility() && r.right > (card ? card.right : right) + 1) out.push(`${e.getAttribute('aria-label')} ends at ${Math.round(r.right)}px, past its card`);
        }
        return out.slice(0, 4);
      });
      if (bad.length) throw new Error(`${view}: ${bad.join('; ')}`);
    }
  } })),
  // Quick add (the owner, Dec 3: "I want it to feel less cumbersome adding new transactions"): N from anywhere in
  // Finances, who and how much, what it guessed on one line (the payee's last category and account, today), Enter saves.
  { name: 'Finances: quick add, two fields and Enter', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 });
    const costco = await page.evaluate(() => [...window.__MOCK.ledger.transactions].reverse().find((t) => t.payee === 'Costco'));
    await page.keyboard.press('n');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    if (!(await page.evaluate(() => document.activeElement?.closest('label')?.textContent?.startsWith('Paid to')))) throw new Error('Paid to has not the cursor');
    // The rest waits behind More details: none of it shows yet.
    for (const sel of ['label:has-text("Note") input', 'label:has-text("Tags") input', 'button:text-is("Split it")', 'button:text-is("Change logo")', 'label:has-text("Day") input', 'label:has-text("Category") input']) {
      if (await page.locator(`#finSheet ${sel}`).count()) throw new Error(`${sel} shows before More details`);
    }
    await page.keyboard.type('Costco');
    const line = page.locator('#finSheet .fx-quickline > span').first();
    const acct = await page.evaluate((id) => window.__MOCK.finances.plan.accounts.find((a) => a.id === id).name, costco.account);
    if ((await line.textContent()) !== `${costco.category} · ${acct} · Today`) throw new Error('the line says ' + (await line.textContent()));
    await page.keyboard.press('Tab');
    await page.keyboard.type('12.50');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.at(-1));
    const today = await page.evaluate(() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
    const want = { payee: 'Costco', amount: -12.5, category: costco.category, account: costco.account, date: today };
    for (const [k, v] of Object.entries(want)) if (t[k] !== v) throw new Error(`${k}: ${t[k]}, not ${v}`);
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
  { name: 'Finances: N types an n while in a box, and adds nothing', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot input[placeholder^="Search"]');
    await page.keyboard.press('n');
    await page.waitForTimeout(300);
    if (await page.locator('#finSheet:not([hidden])').count()) throw new Error('N opened Add a transaction while typing');
    if ((await page.inputValue('#finRoot input[placeholder^="Search"]')) !== 'n') throw new Error('the n was not typed');
  } },
  // Finances: post-pay checking for the next paycheck first; picking another changes it.
  // Hide amounts: Ctrl+Shift+H (⌘⇧H on a Mac) writes every amount as $••• on every view and in the sidebar, labels and
  // tooltips included, saves it in the plan, and the eye shows them again; a figure keeps no sign or colour meanwhile.
  { name: 'Finances: Hide amounts hides every amount, and the eye shows them again', screen: 'finances', run: async (page) => {
    const shown = () => page.evaluate(() => {
      const els = [document.getElementById('finRoot'), document.getElementById('finNav')];
      const text = els.map((e) => [e.innerText, ...[...e.querySelectorAll('[aria-label], [title]')].map((x) => `${x.getAttribute('aria-label') || ''} ${x.getAttribute('title') || ''}`)].join('\n')).join('\n');
      return (text.match(/[$€£]\s?\d[\d,.]*k?/g) || []).slice(0, 5);
    });
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    if (!(await shown()).length) throw new Error('no amount shown to begin with');
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    await page.keyboard.press(mac ? 'Meta+Shift+H' : 'Control+Shift+H');
    await page.waitForSelector('#finRoot .fx-eye[aria-pressed="true"]', { timeout: 3000 });
    // Each figure is there, as $•••: not gone.
    const figure = (await page.textContent('#finRoot .fx-lead .card-figurevalue')).trim();
    if (figure !== '$•••') throw new Error(`the lead card's figure says "${figure}"`);
    const narrow = await page.$$eval('#finRoot .fx-amount, #finNav .fx-amount', (els) => els.filter((e) => e.checkVisibility() && e.getBoundingClientRect().width < 8).length);
    if (narrow) throw new Error(`${narrow} hidden amounts take no room: they cannot be seen`);
    const groups = await page.$$eval('#finNav .fx-balance .fx-amount', (els) => els.map((e) => e.textContent.trim()));
    if (!groups.length || groups.some((t) => t !== '$•••')) throw new Error(`the sidebar's groups say ${groups.join(', ')}`);
    for (const tab of ['Dashboard', 'Calendar', 'Transactions', 'Reports', 'Recurring', 'Pay', 'Net worth']) {
      await finTab(page, tab);
      await page.waitForTimeout(150);
      const left = await shown();
      if (left.length) throw new Error(`${tab} still shows ${left.join(', ')}`);
    }
    if (!(await page.textContent('#finNav')).includes('$•••')) throw new Error('the sidebar does not say $•••');
    if (await page.$('#finRoot .fx-amount.fx-out, #finRoot .fx-amount.fx-in')) throw new Error('a hidden amount still says which way it went');
    const saved = await page.evaluate(() => window.__MOCK.financesSaved || []);
    if (!saved.length || !saved[saved.length - 1].hideAmounts) throw new Error('hidden amounts were not kept in the plan');
    // The sidebar's eye by the accounts (on Finances only, redesign-loop R2) shows them again.
    await page.click('#finNav .fx-eye');
    await page.waitForFunction(() => !(window.__MOCK.financesSaved.at(-1).hideAmounts), null, { timeout: 3000 });
    if (!(await page.textContent('#finNav')).match(/\$\d/)) throw new Error('the sidebar did not show its amounts again');
  } },
  // A phone allowed only to look follows the plan: amounts hidden, saying so, with no eye to show them.
  { name: 'The phone, view only: hidden amounts stay hidden', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, plan: { ...finances.plan, hideAmounts: true } } }, run: async (page) => {
    await page.waitForSelector('#finRoot .pill:text-is("Amounts hidden")', { timeout: 5000 });
    if (await page.$('.fx-eye')) throw new Error('a phone that may only look can show the amounts');
    const text = await page.textContent('#finRoot');
    if (/\$\d/.test(text) || !text.includes('$•••')) throw new Error('an amount shows on the phone');
    await page.keyboard.press((await page.evaluate(() => /Mac/.test(navigator.platform))) ? 'Meta+Shift+H' : 'Control+Shift+H');
    await page.waitForTimeout(300);
    if (await page.evaluate(() => (window.__MOCK.financesSaved || []).length)) throw new Error('the shortcut saved from a phone that may only look');
  } },
  // Checking now and after the next paycheck, each with how it adds up: resting on it, Tab, or a tap shows the start, every row, and the result.
  { name: 'Finances: checking now and after the next paycheck say how they add up', screen: 'finances', mock: {
    finances: { ...finances, checkingNow: { date: '2026-10-30', from: '2026-10-27', start: 2560.6, steps: [{ date: '2026-10-28', transaction: 't6', name: 'Shell', amount: -48.2, after: 2512.4 }], result: 2512.4 } },
  }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-clear #finAfterPay', { timeout: 5000 });
    const now = await page.textContent('#finNow .fx-figure'), after = await page.textContent('#finAfterPay .fx-figure');
    if (!now.includes('2,512') || !after.includes('2,557')) throw new Error(`checking now ${now}, after the paycheck ${after}`);
    // The redesign's lead card (docs/Redesign.md): "After payday, Nov 6" under the chart; whose paycheck is in its working.
    if (!(await page.textContent('#finAfterPay .fx-caption')).includes('After payday')) throw new Error('the figure does not say after payday');
    await page.hover('#finAfterPay');
    const card = '.fx-clear .hovercard:has(.fx-working):visible';
    await page.waitForSelector(card, { timeout: 5000 });
    const text = await page.textContent(card);
    for (const want of ['Checking now', 'Groceries and gas', 'Mortgage', 'Netflix', 'Peloton', "Alex's paycheck", 'Once the paycheck is in', '2,557.91', 'One payment due']) {
      if (!text.includes(want)) throw new Error(`how it adds up has no ${want}: ${text}`);
    }
    // The keyboard reaches the other: its working starts from the balance as typed in, with what has happened since.
    await page.mouse.move(0, 0);
    await page.focus('#finNow');
    await page.waitForSelector(card, { timeout: 5000 });
    const since = await page.textContent(card);
    if (!since.includes('Checking, typed in') || !since.includes('Shell') || !since.includes('2,560.60')) throw new Error(`checking now's working: ${since}`);
    await page.keyboard.press('Escape');
    await page.waitForSelector(card, { state: 'hidden', timeout: 5000 });
  } },
  { name: 'The phone, view only: a tap on checking after the paycheck shows how it adds up', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await page.waitForSelector('.fx-clear #finAfterPay', { timeout: 5000 });
    await page.click('#finAfterPay');
    await page.waitForSelector('.fx-clear .hovercard:has(.fx-working):visible', { timeout: 5000 });
    const box = await page.$eval('.fx-clear .hovercard:has(.fx-working)', (e) => { const r = e.getBoundingClientRect(); return { l: r.left, r: r.right, w: innerWidth }; });
    if (box.l < 0 || box.r > box.w) throw new Error(`the card leaves the screen: ${JSON.stringify(box)}`);
  } },
  // Finances takes the sidebar over (docs/Redesign.md, The computer's sidebar; redesign-loop R2): the homelab's five screens
  // as icons, Finances' own menu in place of its tabs, then the accounts, which no other screen's sidebar shows.
  { name: "Finances: its own menu in the sidebar, the homelab's screens as icons, and the accounts only here", screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finMenu .finmenu', { timeout: 5000 });
    const current = async () => (await page.textContent('#finMenu [aria-current="page"]'))?.trim();
    if ((await current()) !== 'Dashboard') throw new Error(`the menu opens on ${await current()}`);
    if (await page.locator('#finances .seg').filter({ hasText: 'Spending' }).count()) throw new Error("the tabs are still on Finances' page");
    for (const s of ['status', 'tidy', 'finances']) {
      const b = page.locator(`nav > button[data-screen="${s}"]`);
      if (!(await b.isVisible())) throw new Error(`the ${s} icon is not in the strip`);
      if ((await b.boundingBox()).width > 60) throw new Error(`the ${s} button is a whole line, not an icon`);
    }
    if (!(await page.isVisible('#finNav'))) throw new Error('the accounts are not in the sidebar');
    await page.click('#finMenu button:has-text("Transactions")');
    await page.waitForSelector('#finRoot .fx-transactions', { timeout: 5000 });
    if ((await current()) !== 'Transactions') throw new Error(`Transactions picked, the menu marks ${await current()}`);
    await page.click('#finMenu button:has-text("Bills & paychecks")');
    await page.waitForSelector('#finMenu .finsubmenu button:has-text("Paychecks")', { timeout: 5000 });
    await page.click('#finMenu .finsubmenu button:has-text("Paychecks")');
    if ((await current()) !== 'Paychecks') throw new Error(`Paychecks picked, the menu marks ${await current()}`);
    // Back goes to the page before, and the menu follows.
    await page.keyboard.press((await page.evaluate(() => /Mac/.test(navigator.platform))) ? 'Meta+BracketLeft' : 'Alt+ArrowLeft');
    await page.waitForFunction(() => document.querySelector('#finMenu [aria-current="page"]')?.textContent.trim() === 'Recurring', null, { timeout: 5000 });
    // Another screen: the homelab's sidebar, without the bank balances or Finances' menu.
    await page.click('nav > button[data-screen="status"]');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (await page.isVisible('#finNav') || await page.isVisible('#finMenu')) throw new Error("Status's sidebar shows Finances' menu or the balances");
    if (!(await page.isVisible('nav > button[data-screen="settings"]'))) throw new Error('Settings left the sidebar off Finances');
  } },
  // A menu opens whole, in sight and on top (the owner, Nov 25: Finances' ▾ ran behind the sidebar): every item of the
  // Add ▾ menu can be clicked where it shows, and the button's tooltip is gone while the menu is open.
  { name: 'Finances: the Add ▾ menu opens whole, every item on top and in sight', screen: 'finances', run: async (page) => {
    await page.click('.fx-addsplit .fx-addmore', { timeout: 5000 });
    await page.waitForSelector('.fx-addsplit .menu [role=menuitem]', { timeout: 3000 });
    const bad = await page.$$eval('.fx-addsplit .menu [role=menuitem]', (bs) => bs.filter((b) => { const r = b.getBoundingClientRect(); const at = document.elementFromPoint(r.left + 6, r.top + r.height / 2); return !at || !b.contains(at) || r.left < 0 || r.bottom > innerHeight; }).map((b) => b.textContent));
    if (bad.length) throw new Error('hidden or cut off: ' + bad.join(', '));
    if (await page.getAttribute('.fx-addsplit .fx-addmore', 'title')) throw new Error('the tooltip stays over the open menu');
  } },
  // Usability task 15, item 4: on the phone (390px, and 320px with text at 1.5×, which is 213px), back, the period's name
  // and forward on one line, the name wrapping between them.
  ...[390, 213].map((w) => ({ name: `Finances: the period bar's arrows on one line with its name, on the phone at ${w}px`, screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: w, height: 700 });
    await page.waitForSelector('#finances.active #finPeriod h2', { timeout: 5000 });
    for (const by of ['Paycheck', 'Month']) {
      await page.click(`#finPeriod [role=radio]:text-is("${by}")`);
      const box = await page.$eval('#finPeriod', (bar) => {
        const r = (q) => bar.querySelector(q).getBoundingClientRect();
        const back = r('button[aria-label$=" before"]'), on = r('button[aria-label$=" after"]'), name = r('.fx-periodname');
        return { back: [back.top, back.left, back.right], on: [on.top, on.left, on.right], name: [name.left, name.right], w: document.documentElement.clientWidth };
      });
      if (Math.abs(box.back[0] - box.on[0]) > 1) throw new Error(`${by}: the arrows' tops differ: ${JSON.stringify(box)}`);
      if (!(box.back[2] <= box.name[0] + 1 && box.name[1] <= box.on[1] + 1)) throw new Error(`${by}: the name is not between the arrows: ${JSON.stringify(box)}`);
      if (box.on[2] > box.w) throw new Error(`${by}: forward leaves the screen: ${JSON.stringify(box)}`);
    }
  } })),
  // One period picker for the whole Dashboard (finances-handoff.md, Step 4): a bar above every card, with the period's
  // name and days, ‹ › and Today; the paycheck card has no ‹ › of its own and follows it, as the checking chart does.
  { name: 'Finances: one period picker atop the Dashboard, the cards follow it', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finances.active #finPeriod h2', { timeout: 5000 });
    const first = await page.$eval('#finPeriod', (e) => !!(e.compareDocumentPosition(document.querySelector('#finRoot .fx-board')) & Node.DOCUMENT_POSITION_FOLLOWING) && !e.closest('.fx-board'));
    if (!first) throw new Error('the period bar is not above the cards');
    // The lead card follows the bar (redesign-loop R3): checking on the period's last day, after its bills.
    const label = () => page.textContent('.fx-lead .card-figurelabel');
    const dates = await label(), days = await page.textContent('#finPeriod .fx-dates');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    // The bar and the card both moved on (a slow runner read the bar before it had, Nov 24), then the card says the bar's last day.
    await page.waitForFunction(([d, b]) => document.querySelector('.fx-lead .card-figurelabel')?.textContent !== d && document.querySelector('#finPeriod .fx-dates')?.textContent !== b, [dates, days], { timeout: 5000 });
    const bar = await page.textContent('#finPeriod .fx-dates');
    const last = bar.split(' – ')[1].replace(/^\w+, /, '');
    await page.waitForFunction((l) => document.querySelector('.fx-lead .card-figurelabel')?.textContent.includes(`on ${l},`), last, { timeout: 5000 })
      .catch(async () => { throw new Error(`the bar says ${bar}, the lead card ${await label()}`); });
    await page.click('#finPeriod button[aria-label="The pay period before"]');
    await page.waitForFunction((d) => document.querySelector('.fx-lead .card-figurelabel')?.textContent === d, dates, { timeout: 5000 });
    // Today: now, until the next paycheck, and then Today waits.
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('#finPeriod h2:text-matches("^Now")', { timeout: 5000 });
    if (!(await page.isDisabled('#finPeriod button:text-is("Today")'))) throw new Error('Today is offered while today is picked');
  } },
  // Step 4, PR 2: ‹ from now steps back to the paychecks that happened (View.before, from the plan's schedules run back),
  // each read from the ledger, not the plan: what came in and went out (a transfer to the Roth is neither), its
  // transactions in the paycheck card's place, and where it went; Latest transactions steps aside. The example's ledger:
  // Jordan's paycheck on Oct 26 ($2,400) and Shell on the 28th ($48.20); Claude Pro and Trader Joe's on Alex's Oct 23.
  { name: 'Finances: the period bar steps back to what happened, from the transactions', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finances.active #finPeriod h2', { timeout: 5000 });
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('#finPeriod h2:text-matches("^Now")', { timeout: 5000 });
    await page.click('#finPeriod button[aria-label="The pay period before"]');
    await page.waitForSelector('#finPeriod h2:text-is("Jordan\'s paycheck")', { timeout: 5000 });
    if ((await page.textContent('#finPeriod .fx-dates')) !== 'Mon, Oct 26 – Thu, Oct 29, what happened') throw new Error(`the days: ${await page.textContent('#finPeriod .fx-dates')}`);
    await page.waitForSelector('.fx-past', { timeout: 5000 });
    if (await page.$('.fx-paycheck, .fx-latest')) throw new Error('the plan\'s paycheck card, or Latest transactions, shows for a period before now');
    const sum = async (caption) => (await page.textContent(`.fx-past .fx-stat:has(.fx-caption:text-is("${caption}")) .fx-figure`)).replace(/\s+/g, '');
    if (!(await sum('Came in')).startsWith('$2,400')) throw new Error(`came in: ${await sum('Came in')}`);
    if (!(await sum('Went out')).startsWith('$48')) throw new Error(`went out (the Roth is a transfer): ${await sum('Went out')}`);
    await page.waitForSelector('.fx-past li:has-text("Shell")', { timeout: 5000 });
    if (await page.$('.fx-past li:has-text("Trader Joe")')) throw new Error('a transaction from before the period');
    await page.waitForSelector('.fx-spentmonth h2:text-is("Where it went")', { timeout: 5000 });
    // A paycheck further back: Alex's, Oct 23 to 25.
    await page.click('#finPeriod button[aria-label="The pay period before"]');
    await page.waitForSelector('#finPeriod:has(h2:text-is("Alex\'s paycheck")):has(.fx-dates:text-matches("^Fri, Oct 23 "))', { timeout: 5000 });
    await page.waitForSelector('.fx-past li:has-text("Trader Joe")', { timeout: 5000 });
    await page.waitForSelector('.fx-past li:has-text("Claude Pro")', { timeout: 5000 });
    if (!(await sum('Went out')).startsWith('$263')) throw new Error(`went out: ${await sum('Went out')}`);
    // Today: the plan's again.
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    await page.waitForSelector('.fx-latest', { timeout: 5000 });
    // Accounts' paycheck-by-paycheck grid reads the plan's periods only: a pick before now leaves it on now.
    await page.click('#finPeriod button[aria-label="The pay period before"]');
    await finTab(page, 'Accounts');
    await page.waitForSelector('.finpost tbody tr', { timeout: 5000 });
  } },
  // Step 4, PR 3: By month on the period bar. The example's today is Oct 30: October is so far (from the ledger) and
  // still to come (the plan's Oct 31); November is the plan; September is what happened (nothing kept that month).
  // Back to By paycheck, the paycheck card again.
  { name: 'Finances: By month steps months, and the cards follow', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finances.active #finPeriod h2', { timeout: 5000 });
    await page.click('#finPeriod .seg button:text-is("Month")');
    await page.waitForSelector('#finPeriod h2:text-is("October 2026")', { timeout: 5000 });
    if ((await page.textContent('#finPeriod .fx-dates')) !== 'Oct 1 – Oct 31, so far, then the plan') throw new Error(`the days: ${await page.textContent('#finPeriod .fx-dates')}`);
    if (await page.$('.fx-paycheck')) throw new Error('the paycheck card shows by month');
    await page.waitForSelector('.fx-past h2:text-is("So far this month")', { timeout: 5000 });
    // October's seven, the newest six first: Costco on the 30th, then Show all for Verizon on the 22nd.
    await page.waitForSelector('.fx-past li:has-text("Costco")', { timeout: 5000 });
    await page.click('.fx-past button:text-is("Show all 7 transactions")');
    await page.waitForSelector('.fx-past li:has-text("Verizon")', { timeout: 5000 });
    await page.waitForSelector('.fx-planned h2:text-is("Still to come")', { timeout: 5000 });
    await page.waitForSelector('.fx-planned li:has-text("Groceries and gas")', { timeout: 5000 });
    // November: the plan, its paychecks and payments; nothing spent yet, so no spending ring.
    await page.click('#finPeriod button[aria-label="The month after"]');
    await page.waitForSelector('#finPeriod h2:text-is("November 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-planned h2:text-is("The plan")', { timeout: 5000 });
    await page.waitForSelector('.fx-planned li:has-text("Alex\'s paycheck")', { timeout: 5000 });
    if (await page.$('.fx-past, .fx-spentmonth')) throw new Error('what happened, or the spending ring, shows for a month ahead');
    // September: what happened, from the ledger, which kept nothing then.
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('#finPeriod h2:text-is("October 2026")', { timeout: 5000 });
    await page.click('#finPeriod button[aria-label="The month before"]');
    await page.waitForSelector('#finPeriod h2:text-is("September 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-past :text("No transactions kept for these days.")', { timeout: 5000 });
    if (await page.$('.fx-planned')) throw new Error('the plan shows for a month before now');
    // By paycheck again: the paycheck card, and the bar's paycheck.
    await page.click('#finPeriod .seg button:text-is("Paycheck")');
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    await page.waitForSelector('#finPeriod h2:text-matches("paycheck|^Now")', { timeout: 5000 });
  } },
  { name: 'Finances: the next paycheck, picking another, and every view', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    const first = await page.textContent('.fx-lead .card-figurevalue');
    if (!first.includes('739')) throw new Error(`post-pay checking after the next paycheck: ${first}`);
    // The period bar atop the Dashboard steps to the paycheck after, and the one after that: Jordan's.
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await page.waitForSelector('#finPeriod h2:has-text("Jordan")', { timeout: 5000 });
    if ((await page.textContent('.fx-lead .card-figurevalue')) === first) throw new Error('picking another paycheck changed nothing');
    for (const [tab, sel] of [['Recurring', '.fx-payments li:has-text("Netflix")'], ['Pay', '.fx-person h2:has-text("Alex")'], ['Net worth', '.fx-ownlist li:has-text("RAV4")'], ['Dashboard', '.fx-lead']]) {
      await finTab(page, tab);
      await page.waitForSelector(sel, { timeout: 5000 });
    }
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
    await finTab(page, 'Net worth');
    await page.waitForSelector('.fin li:has-text("BofA Savings") .line:has-text("€6,500.00 · ")', { timeout: 5000 });
    await finTab(page, 'Pay');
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
    await finTab(page, 'Pay', { timeout: 5000 });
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
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-ownlist li:has-text("RAV4") .line:has-text("bought for $32,000, Mar 2022")', { timeout: 5000 });
    await acctForm(page, '.fx-ownlist li:has-text("RAV4") button');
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
  // Financial independence: an estimate, said to be one; what is enough, how far there, and when, two growth points either way.
  // The two assumptions are kept as they change, within reason.
  { name: 'Finances: financial independence, an estimate and its two assumptions', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-fire .fx-firenote:text-is("An estimate from two assumptions below, not advice.")', { timeout: 5000 });
    const says = (await page.textContent('.fx-fire .fx-firesays')).replace(/\s+/g, ' ').trim();
    if (says !== "$1,579,429 would be enough: a year's spending of $63,177, drawing 4% of it a year. The investment and retirement accounts hold $61,300, 4% of it.") throw new Error(`says ${says}`);
    await page.waitForSelector('.fx-fire .fx-firewhen:text-is("At $1,080 a month put by and 5% growth a year after rising prices, about Apr 2062 (Aug 2055 at 7%, Jan 2074 at 3%).")', { timeout: 5000 });
    await page.fill('.fx-fire input[aria-label="Growth a year after rising prices, %"]', '25');
    await page.press('.fx-fire input[aria-label="Growth a year after rising prices, %"]', 'Tab');
    await page.waitForSelector('.fx-fire .formerr:text-is("Growth a year is between -10% and 20%.")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('growth of 25% was kept');
    await page.fill('.fx-fire input[aria-label="Share to spend a year, %"]', '3.5');
    await page.press('.fx-fire input[aria-label="Share to spend a year, %"]', 'Tab');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.withdraw !== 3.5 || plan.growth) throw new Error(`kept ${plan.withdraw} ${plan.growth}`);
  } },
  { name: 'The phone, view only: the estimate shown, its assumptions not changed', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-fire .fx-firewhen', { timeout: 5000 });
    if (await page.$('.fx-fireset')) throw new Error('a phone allowed only to look can change the estimate');
  } },
  // A payment an app running here does the job of (docs/Savings.md through the catalog): said with what it still costs a year;
  // Cancelled it takes it out and keeps it, and the total of those cancelled because of the homelab shows under them.
  { name: 'Finances: payments the homelab does the job of, and one cancelled', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-homelab li:has-text("Netflix"):has-text("Jellyfin is running: Netflix still costs $185.88 a year")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-homelab li', (ls) => ls.map((l) => l.querySelector('.grow > strong').textContent));
    if (rows.join() !== 'Netflix,Spotify') throw new Error(`replaced: ${rows}`);
    if (await page.$('.fx-homelab .fx-cancelled')) throw new Error('a total with nothing cancelled');
    await page.click('.fx-homelab li:has-text("Netflix") button:text-is("Cancelled it")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const c = plan.cancelled?.[0];
    if (plan.payments.some((x) => x.id === 'netflix') || plan.cancelled.length !== 1 || c.name !== 'Netflix' || c.annual !== 185.88 || c.because !== 'Jellyfin' || !/^\d{4}-\d{2}-\d{2}$/.test(c.date)) throw new Error(`saved ${JSON.stringify(plan.cancelled)}`);
    await page.waitForSelector('.fx-homelab .fx-cancelled:has-text("Cancelled because of the homelab: $185.88 a year (Netflix)")', { timeout: 5000 });
  } },
  { name: 'The phone, view only: the homelab says what it does, nothing to cancel', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-homelab li:has-text("Netflix")', { timeout: 5000 });
    if (await page.$('.fx-homelab button')) throw new Error('a phone allowed only to look can cancel a payment');
  } },
  // Set aside on Pay: each bill that comes less often than monthly with what it needs a paycheck, and a payment into savings
  // with each paycheck that covers them all, added, then brought up to date when a bill changed.
  { name: 'Finances: set aside each paycheck for bills that come less often', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside .fx-setasidesays:text-is("$18.47 from each paycheck covers them as they come.")', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Water and sewer"):has-text("$480.00 a year · next Jan 10, 2027"):has-text("$13.03 a paycheck")', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Claude Pro"):has-text("$200.00 a year · next Oct 23, 2027"):has-text("$5.43 a paycheck")', { timeout: 5000 });
    await page.click('.fx-setaside button:text-is("Set it aside with each paycheck")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    let x = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.find((q) => q.name === 'Set aside for bills'));
    if (x?.amount !== 18.47 || x.to !== 'sav' || x.kind !== 'savings' || x.schedule.every !== 'paycheck' || x.schedule.person) throw new Error(`added ${JSON.stringify(x)}`);
    await page.waitForSelector('.fx-setaside .fx-setasidesays:has-text("“Set aside for bills” moves it into BofA Savings.")', { timeout: 5000 });
    if (await page.$('.fx-setaside button')) throw new Error('offered again when it is up to date');
  } },
  { name: 'Finances: set aside brought up to date when the bills changed', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'aside', name: 'Set aside for bills', amount: 10, kind: 'savings', to: 'sav', schedule: { every: 'paycheck', start: '2026-10-30' } }] } } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside .fx-setasidesays:has-text("“Set aside for bills” moves $10.00 now.")', { timeout: 5000 });
    await page.click('.fx-setaside button:text-is("Make it $18.47 a paycheck")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const list = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.filter((q) => q.name === 'Set aside for bills'));
    if (list.length !== 1 || list[0].id !== 'aside' || list[0].amount !== 18.47) throw new Error(`kept ${JSON.stringify(list)}`);
  } },
  // The reminders through ntfy, each on to start and kept off or on again as it is ticked.
  { name: 'Finances: reminders turned off and on again', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector(".finreminders legend:text-is(\"Reminders through the homelab's ntfy\")", { timeout: 5000 });
    const on = await page.$$eval('.finreminders input[type=checkbox]', (bs) => bs.map((b) => b.checked));
    if (on.join() !== 'true,true,true,true') throw new Error(`to start: ${on}`);
    await page.click('.finreminders label:has-text("A bill or card due tomorrow") input');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.financesSaved.at(-1).quiet)) !== '["due"]') throw new Error('due not kept off');
    await page.waitForFunction(() => !document.querySelector('.finreminders label:first-of-type input').checked, null, { timeout: 5000 });
    await page.click('.finreminders label:has-text("A bill or card due tomorrow") input');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 2, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved.at(-1).quiet)) throw new Error('due not on again');
  } },
  // The calendar feed: a link made with a random key (with amounts, as asked), shown to copy; a new one replaces the key,
  // amounts go off, and Turn it off takes the key away.
  { name: 'Finances: a calendar link made, made again, and turned off', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fincalendar legend:text-is("Calendar feed")', { timeout: 5000 });
    await page.click('.fincalendar label:has-text("With amounts") input');
    await page.click('.fincalendar button:text-is("Make a calendar link")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    let plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const key = plan.calendarKey;
    if (!/^[0-9a-f]{48}$/.test(key || '') || plan.calendarAmounts !== true) throw new Error(`made ${key} ${plan.calendarAmounts}`);
    await page.waitForFunction((k) => document.querySelector('.fincalendar input[aria-label="Calendar link"]')?.value === `https://homelab.tail1.ts.net:8099/finances.ics?key=${k}`, key, { timeout: 5000 });
    await page.click('.fincalendar button:text-is("Make a new link (the old one stops working)")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 2, null, { timeout: 5000 });
    plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (!/^[0-9a-f]{48}$/.test(plan.calendarKey) || plan.calendarKey === key || plan.calendarAmounts !== true) throw new Error(`made again ${plan.calendarKey}`);
    await page.click('.fincalendar label:has-text("With amounts") input');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 3, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved.at(-1).calendarAmounts)) throw new Error('amounts not off');
    await page.click('.fincalendar button:text-is("Turn it off")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 4, null, { timeout: 5000 });
    plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.calendarKey || plan.calendarAmounts) throw new Error(`not off: ${plan.calendarKey}`);
    await page.waitForSelector('.fincalendar button:text-is("Make a calendar link")', { timeout: 5000 });
  } },
  { name: 'Finances: a calendar link says why it cannot be made here', screen: 'finances', mock: { calendarProblem: 'the calendar needs Tailscale or the homelab\'s own domain: it is never sent over the home Wi-Fi', finances: { ...finances, plan: { ...finances.plan, calendarKey: 'a'.repeat(48) } } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fincalendar .formerr:has-text("never sent over the home Wi-Fi")', { timeout: 5000 });
    if (await page.$('.fincalendar input[aria-label="Calendar link"]')) throw new Error('a link with nowhere to serve it');
  } },
  { name: 'The phone: a calendar link, as on the computer', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.finreminders', { timeout: 5000 });
    await page.waitForSelector('.fincalendar', { timeout: 5000 });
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
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-loans li:has-text("Mortgage")', { timeout: 5000 });
    if (await page.$('.fx-paymore, .fx-loans li button')) throw new Error('a phone allowed only to look can type into or open a loan');
  } },
  // Goals on Net worth: each with what is left, what it needs a month and a paycheck by its day, and its pace (amber when that is late).
  { name: 'Finances: goals say what is left, what they need, and their pace', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    // What it needs (a paycheck first) under its name; under its bar, what is saved and the pace lately.
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund"):has-text("$5,500.00 left"):has-text("$90.16 a paycheck ($274.91 a month) to be there by Jun 30, 2028")', { timeout: 5000 });
    const saved = (await page.textContent('.fx-goals li:has-text("Emergency fund") .fx-goalsaved', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (saved !== '$6,500.00 of $12,000.00 · $889.78 a month lately: there by May 2027') throw new Error(`under the bar: ${saved}`);
    await page.waitForSelector('.fx-goals li:has-text("Japan trip") .fx-warn:has-text("there by Oct 2031")', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Japan trip") .fx-budgetbar.warn', { timeout: 5000 });
    if (await page.$('.fx-goals li:has-text("Emergency fund") .fx-warn')) throw new Error('a goal on pace is marked behind');
  } },
  // The goals together need more a month than the plan puts by: said over them. What if: another amount a paycheck, or another day.
  { name: 'Finances: goals that need more than is put by, and what if', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals .fx-goalsshort:has-text("Together the goals need $1,060.78 a month to be there in time"):has-text("short")', { timeout: 5000 });
    await page.selectOption('.fx-whatif select[aria-label="Which goal"]', 'japan');
    await page.waitForSelector('.fx-whatif [role=status]:has-text("Nothing is saved")', { timeout: 5000 });
    await page.fill('.fx-whatif input[aria-label="Put by a paycheck"]', '300');
    await page.waitForSelector('.fx-whatif [role=status]:has-text("At $300.00 a paycheck (about $920.87 a month), Japan trip gets there by Mar 2027, 1 month before its day.")', { timeout: 5000 });
    await page.fill('.fx-whatif input[aria-label="Put by a paycheck"]', '');
    await page.fill('.fx-whatif input[aria-label="Want it by"]', '2027-01-31');
    await page.waitForSelector('.fx-whatif [role=status]:has-text("By Jan 31, 2027, it needs $438.89 a paycheck (9 paychecks).")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('What if saved something');
  } },
  { name: 'Finances: goals put by in time say nothing over them', screen: 'finances', mock: { finances: { ...finances, goals: finances.goals.map((g) => ({ ...g, needsMonth: 100 })) } }, run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund")', { timeout: 5000 });
    if (await page.$('.fx-goalsshort')) throw new Error('goals needing $200 a month said to be short');
  } },
  // A goal added from shares of accounts: what other goals take of one is said, and more than the rest is refused.
  { name: 'Finances: a goal added, and one deleted', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    // Goals' own screen: Add a goal is its main button (F12), not the card's.
    await finAdd(page, 'Add a goal', { timeout: 5000 });
    await page.waitForSelector('#finSheet h2:text-is("Add a goal")', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'New car');
    await page.fill('#finSheet label:has-text("How much it needs") input', '8000');
    await page.waitForSelector('#finSheet .goalshares li:has-text("Robinhood") small:text-is("25% for other goals")', { timeout: 5000 });
    if (await page.$('#finSheet .goalshares li:has-text("Chase Freedom")')) throw new Error('a card is offered to a goal');
    await page.click('#finSheet .goalshares li:has-text("Robinhood") input[type=checkbox]');
    if ((await page.inputValue('#finSheet input[aria-label="Share of Robinhood, %"]')) !== '75') throw new Error('the share does not start at what is left of it');
    await page.fill('#finSheet input[aria-label="Share of Robinhood, %"]', '80');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Robinhood: the other goals have 25% of it, so this one can have 75% at most.")', { timeout: 5000 });
    await page.fill('#finSheet input[aria-label="Share of Robinhood, %"]', '75');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    const car = plan.goals.find((g) => g.name === 'New car');
    if (plan.goals.length !== 3 || car.target !== 8000 || car.date || JSON.stringify(car.shares) !== JSON.stringify([{ account: 'brk', percent: 75 }])) throw new Error(`saved ${JSON.stringify(plan.goals)}`);
    await page.click('.fx-goals li:has-text("Japan trip") button');
    await page.waitForSelector('#finSheet h2:text-is("Japan trip")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Delete")');
    await page.click('#finSheet button:text-is("Click again to delete")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.goals.some((g) => g.id === 'japan')) throw new Error('the trip was not deleted');
  } },
  { name: 'The phone, view only: goals shown, none added or opened', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    // The Dashboard's goals: none opened, only the ↗ to Goals.
    await page.waitForSelector('.fx-board > .fx-goals li:has-text("Emergency fund")', { timeout: 5000 });
    if (await page.$('.fx-goals li button, .fx-goals input, .fx-goals select')) throw new Error('a phone allowed only to look can open or type into a goal on the Dashboard');
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund")', { timeout: 5000 });
    if (await page.$('.fx-goals button, .fx-goals input, .fx-goals select')) throw new Error('a phone allowed only to look can add, open, or type into a goal');
  } },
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
  // Parity, part 4 (the owner, Nov 26): the web page adds from Wallos as the computer does, nothing refused.
  { name: 'The phone: From Wallos adds every one not in the plan, as on the computer', screen: 'finances', phone: ['companion', 'finances'], mock: { status: withWallos, wallos: wallosSubs }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 });
    await page.click('.fx-wallos button:text-is("Add all 2")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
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
  // The owner, Nov 12: no bar of what each account holds ("I like the look when they're all separated out"); a
  // traditional list: each holding's price and its trend over the year beside its worth and gain, and the total's
  // worth over time on top.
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
    if (!(await page.locator(`${card} figure.fx-area[aria-label*="Investments"]`).count())) throw new Error("no chart of the investments' worth");
  } },
  // The Watchlist (the owner, Nov 12): tickers followed without owning them, priced at each read, never in the worth.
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
  // coming back. Read now reads it again and says when; an account Ghostfolio has that nothing matched is matched by hand
  // (here, as a new account), kept, and read again.
  { name: 'Finances: Investments read once as Finances opens, Read now, and a match by hand', screen: 'finances', mock: { status: runningToo('ghostfolio'), investUnmatched: ['Coinbase'] }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} [role=status]:has-text("Read from Ghostfolio at")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text(": 9 holdings in 3 accounts.")`, { timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.investReads)) !== 1) throw new Error('not read once on opening');
    await finTab(page, 'Dashboard');
    await finTab(page, 'Investments');
    await page.waitForTimeout(300);
    if ((await page.evaluate(() => window.__MOCK.investReads)) !== 1) throw new Error('read again on coming back');
    await page.click(`${card} button:text-is("Read now")`);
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
    await page.click(`${card} button:text-is("Read now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} .formerr[role=alert]:text-is("Could not read Ghostfolio: Ghostfolio does not answer on this machine: is it running? (Status)")`, { timeout: 5000 });
    // What was last read is still shown.
    if ((await page.$$(`${card} tbody.fx-hold`)).length !== 10) throw new Error('the holdings went with the failed read');
  } },
  // Read only on Read now, when so set: opening Finances reads nothing; the box turns the morning's read back on.
  { name: 'Finances: Investments read only on Read now, when so set', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, readByHand: true } } }, run: async (page) => {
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
    await page.waitForSelector(`${card} button:text-is("Read now")`, { timeout: 2000 });
    if (await page.evaluate(() => window.__MOCK.investReads)) throw new Error('read before the first Read now');
  } },
  // A first read of a Ghostfolio with nothing in it yet still says the token worked, and what to add there.
  { name: 'Finances: Investments say the token worked when Ghostfolio is still empty', screen: 'finances', mock: { status: runningToo('ghostfolio'), finances: { ...finances, plan: { ...finances.plan, holdingsRead: undefined, accounts: finances.plan.accounts.map(({ holdings, ...a }) => a) } }, investAccounts: 0, investHoldings: 0 }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.click(`${card} button:text-is("Read now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("Signed in to Ghostfolio at")`, { timeout: 5000 });
    await page.waitForSelector(`${card} [role=status]:has-text("it has no accounts yet. Add yours there, named as they are here, then Read now.")`, { timeout: 2000 });
    if (await page.$(`${card} .fx-investintro`)) throw new Error('"nothing matched" said beside the read');
    await page.evaluate(() => { window.__MOCK.investAccounts = 2; });
    await page.click(`${card} button:text-is("Read now")`);
    await page.waitForSelector(`${card} [role=status]:has-text("its 2 accounts hold nothing yet. Add a buy for each holding there, then Read now.")`, { timeout: 5000 });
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
  // Ghostfolio's holdings counted VOO a thousand times over (its buys say 8): the card showed millions. Read now brings the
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
    await page.click(`${card} button:text-is("Read now")`);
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
    await page.click(`${card} button:text-is("Read now")`, { timeout: 5000 });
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
    await page.waitForSelector(`${card} button:text-is("Read now")`, { timeout: 5000 });
    await page.waitForSelector(`${card} button:text-is("Add a holding")`, { timeout: 2000 });
  } },
  { name: 'The phone, view only: Investments shown, with nothing to read or match', screen: 'finances', phone: ['companion', 'finances'], mock: { status: runningToo('ghostfolio'), finances: { ...finances, readOnly: true }, investUnmatched: ['Coinbase'] }, run: async (page) => {
    await finTab(page, 'Investments', { timeout: 5000 });
    const card = '#finRoot .fx-invest';
    await page.waitForSelector(`${card} button.fx-holdbtn:has(strong:text-is("AAPL"))`, { timeout: 5000 });
    if (await page.$(`${card} button:text-is("Read now")`) || await page.$(`${card} .fx-investauto`) || await page.$(`${card} select`)) throw new Error('something to read or change on a phone allowed only to look');
    await page.waitForTimeout(300);
    if (await page.evaluate(() => window.__MOCK.investReads)) throw new Error('read on a phone');
    await page.click(`${card} button.fx-holdbtn:has(strong:text-is("AAPL"))`);
    await page.waitForSelector(`${card} .fx-holddetail svg`, { timeout: 2000 });
  } },
  // From the bank (SimpleFIN, the owner's own, opt-in): off, the sheet asks for a setup code; connected, each bank account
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
  // F14 (the owner's pictures): the sidebar's *Mortgag / e* broke mid-word and *2022 Toyota…* was cut; Coming up's dates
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
  // Imported rows take what they are plainly for: a known company's category, a planned payment's, a payroll deposit a
  // Paycheck; paying the household's own card, and money in from its own savings account, are moves, not spending; a Zelle
  // payment to someone is left for the household to pick. The preview says each before it comes in.
  // Finances' menu in the sidebar (redesign-loop R2; it was four tabs with a second row, the owner's of Nov 10): Dashboard,
  // Transactions, Bills & paychecks (Recurring and Paychecks under it while it's open), Calendar, Accounts, Net worth, Collection,
  // Reports. A part with pages opens again on the page it was left on; a way into a page (a Dashboard card) marks it.
  { name: "Finances: its menu in the sidebar, Bills & paychecks with its pages under it", screen: 'finances', run: async (page) => {
    const top = await page.$$eval('#finMenu .finmenu > li > button', (bs) => bs.map((b) => b.textContent.trim()));
    if (top.join('|') !== 'Dashboard|Transactions|Budgets|Bills & paychecks|Calendar|Goals|Accounts|Net worth|Investments|Collection|Reports') throw new Error(`the menu: ${top.join('|')}`);
    if (await page.isVisible('#finMenu .finsubmenu')) throw new Error("Bills & paychecks' pages show on the Dashboard");
    const sub = () => page.$$eval('#finMenu .finsubmenu button', (bs) => bs.map((b) => `${b.textContent.trim()}${b.getAttribute('aria-current') === 'page' ? '*' : ''}`).join('|'));
    await finTab(page, 'Paychecks');
    if ((await sub()) !== 'Recurring|Paychecks*') throw new Error(`Bills & paychecks' pages ${await sub()}`);
    await finTab(page, 'Reports');
    if (await page.isVisible('#finMenu .finsubmenu')) throw new Error("Bills & paychecks' pages stay open on Reports");
    // It opens again on the page it was left on.
    await page.click('#finMenu .finmenu > li > button:has(span:text-is("Bills & paychecks"))');
    if ((await sub()) !== 'Recurring|Paychecks*') throw new Error(`Bills & paychecks again ${await sub()}`);
    // From the Dashboard, a card that opens Recurring marks it.
    await finTab(page, 'Dashboard');
    await page.click('.fx-flow button[aria-label^="Open Recurring"]', { timeout: 5000 });
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Recurring")', { timeout: 5000 });
    if ((await sub()) !== 'Recurring*|Paychecks') throw new Error(`from the Dashboard ${await sub()}`);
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
  // Ghostfolio in a container the homelab did not start (Status: Runs elsewhere) still answers on its port: Finances reads
  // it once as it opens (the last read being old), and Update balances offers From Ghostfolio, as for one it runs itself.
  { name: 'Finances: a Ghostfolio that runs elsewhere is read as Finances opens, and offered in Update balances', screen: 'finances', mock: { status: { ...status, apps: [...status.apps, { id: 'ghostfolio', name: 'Ghostfolio', state: 'elsewhere', container: 'my-ghostfolio' }] } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.investReads === 1, null, { timeout: 5000 });
    await finAdd(page, 'Update balances');
    await page.waitForSelector('#finSheet button:text-is("From Ghostfolio")', { timeout: 5000 });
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
  { name: 'Finances: add a payment', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.fill('#finSheet label:has-text("Amount") input', '40');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]);
    const gym = saved?.payments.find((x) => x.name === 'Gym');
    if (!gym || gym.amount !== 40 || gym.schedule.every !== 'month') throw new Error(`saved ${JSON.stringify(gym)}`);
  } },
  // Usability task 15, item 3: the logo grid is one Tab stop (arrows inside), after Name and Amount, so Tab reaches Name at once.
  { name: 'Finances: from opening Add a payment, Tab reaches Name in 5 presses or fewer, and the logos by arrow keys', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    const onName = () => page.evaluate(() => { const a = document.activeElement; return !!a && a.matches('#finSheet input') && !!a.closest('label')?.textContent?.startsWith('Name'); });
    let presses = 0;
    while (!(await onName()) && presses < 6) { await page.keyboard.press('Tab'); presses++; }
    if (!(await onName())) throw new Error('Tab took more than 5 presses to reach Name');
    // The grid: one stop, its picked tile (None, for a new one); the arrows move inside it, Space picks.
    let stops = 0, inGrid = false;
    for (let i = 0; i < 40 && !inGrid; i++) { await page.keyboard.press('Tab'); stops++; inGrid = await page.evaluate(() => !!document.activeElement?.closest('#finSheet .brandgrid')); }
    if (!inGrid) throw new Error('Tab never reached the logos');
    const at = () => page.evaluate(() => document.activeElement?.textContent || '');
    if (await at() !== 'None') throw new Error(`the logos' Tab stop is ${await at()}, not the picked None`);
    await page.keyboard.press('Home');
    const first = await at();
    await page.keyboard.press('ArrowRight');
    const second = await at();
    if (!first || !second || first === second) throw new Error(`the arrows didn't move in the logos: ${first}, ${second}`);
    await page.keyboard.press('Space');
    if (await page.evaluate(() => document.querySelector('#finSheet .brandgrid .on')?.textContent) !== second) throw new Error('Space did not pick the logo');
    await page.keyboard.press('Tab');
    if (await page.evaluate(() => !!document.activeElement?.closest('#finSheet .brandgrid'))) throw new Error('Tab stayed in the logos');
  } },
  // Money in from someone outside the household: Comes in from someone asks who sends it, and keeps no account it comes out of.
  { name: 'Finances: add money that comes in from someone', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    await page.click('#finSheet .finway [role=radio]:text-is("Comes in from someone")');
    if (await page.$('#finSheet label:has-text("Comes out of")') || await page.$('#finSheet label:has-text("Pays off a card")')) throw new Error('money in asks what it comes out of');
    await page.fill('#finSheet label:has-text("Name") input', 'Mortgage share');
    await page.fill('#finSheet label:has-text("Amount") input', '900');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Say who sends it")', { timeout: 5000 });
    await page.fill('#finSheet label:text-is("From") input', 'Sam');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
    const x = saved?.payments.find((q) => q.name === 'Mortgage share');
    if (!x || x.amount !== 900 || x.payer !== 'Sam' || x.from || x.card || x.to) throw new Error(`saved ${JSON.stringify(x)}`);
  } },
  { name: 'The phone, view only: money from someone shows, with nothing to change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...moneyIn, readOnly: true } }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-paycheck', { timeout: 5000 });
    await page.click('#finPeriod button[aria-label="The pay period before"]').catch(() => {});
    await page.waitForSelector('.fx-paycheck li:has-text("Mortgage share"):has-text("from Sam"):has-text("+$900.00")', { timeout: 5000 });
    if (await page.$('.fx-paycheck li:has-text("Mortgage share") button')) throw new Error('a phone that may only look can open the payment');
  } },
  // Money from Sam on the 3rd: in the pay period's rows, Recurring, the month, the money flow, and the calendar, as money in.
  { name: 'Finances: money from someone shows as money in, everywhere it is planned', screen: 'finances', mock: { finances: moneyIn }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-lead', { timeout: 5000 });
    await page.click('#finPeriod button:text-is("Today")', { timeout: 2000 }).catch(() => {});
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-paycheck li:has-text("Mortgage share"):has-text("from Sam"):has-text("+$900.00")', { timeout: 5000 });
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has-text("Mortgage share"):has-text("from Sam"):has-text("+$900.00")', { timeout: 5000 });
    // A typical month counts what Sam sends: Money flow's (on Reports), read from the plan.
    await finTab(page, 'Reports');
    await flowTypical(page);
    await page.waitForSelector('.fx-moneyflow :text("Mortgage share, from Sam")', { timeout: 5000 });
    await finTab(page, 'Calendar');
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.click('.fx-month button[data-day="2026-11-03"]');
    await page.waitForSelector('.fx-dayone li:has-text("Mortgage share"):has-text("From Sam"):has-text("+$900.00")', { timeout: 5000 });
  } },
  // Another device saved after this one read: the save is refused, the
  // latest is read, and the form stays open with what was typed, so Save
  // again keeps both changes.
  { name: 'Finances: a save after another device’s reads the latest and keeps the form', screen: 'finances', mock: { financesConflict: true }, run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.fill('#finSheet label:has-text("Amount") input', '40');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#error:not([hidden]):has-text("changed on another device")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesReads >= 2, null, { timeout: 5000 });
    if (!(await page.isVisible('#finSheet')) || (await page.inputValue('#finSheet label:has-text("Name") input')) !== 'Gym') throw new Error('the form closed or lost what was typed');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
    if (saved?.cushion !== 750 || !saved.payments.some((x) => x.name === 'Gym')) throw new Error(`saved cushion ${saved?.cushion}, payments ${saved?.payments.map((x) => x.name)}`);
  } },
  { name: 'Finances: every account post-pay, paycheck by paycheck, and a column picks its paycheck', screen: 'finances', run: async (page) => {
    // BofA Savings: $6,500 today; Alex's Nov 6 check moves $200 into it, and it earns its interest.
    await finTab(page, 'Accounts', { timeout: 5000 });
    const cell = async (row, col) => (await page.textContent(`.finpost tbody tr:has(th:has-text("${row}")) td:nth-of-type(${col})`)).replace(/\s+/g, ' ');
    if (!(await cell('BofA Savings', 1)).includes('$6,500.00')) throw new Error(`savings today: ${await cell('BofA Savings', 1)}`);
    const nov6 = await cell('BofA Savings', 3);
    if (!nov6.includes('$6,712.22') || !nov6.includes('+$')) throw new Error(`savings after Nov 6: ${nov6}`);
    if (!(await cell('Chase Checking', 3)).includes('$739.77')) throw new Error(`checking after Nov 6: ${await cell('Chase Checking', 3)}`);
    await page.click('.finpost thead button:has-text("Nov 20")');
    await page.waitForSelector('.finpost thead button[aria-pressed=true]:has-text("Nov 20")', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await page.waitForSelector('#finPeriod:has-text("Nov 20")', { timeout: 5000 });
  } },
  { name: 'Finances: a payment with each of someone\'s paychecks', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'To savings');
    await page.fill('#finSheet label:has-text("Amount") input', '500');
    await page.selectOption('#finSheet label:has-text("How often") select', 'paycheck:alex');
    // Its start: none with each paycheck (an end, "Ends (if it does)", may be).
    if (await page.isVisible('#finSheet input[type=date][name=start]')) throw new Error('asks for a start date with each paycheck');
    await page.selectOption('#finSheet label:has-text("Goes into") select', 'sav');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const x = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.payments.find((p) => p.name === 'To savings'));
    if (x?.schedule.every !== 'paycheck' || x.schedule.person !== 'alex' || x.to !== 'sav') throw new Error(`saved ${JSON.stringify(x)}`);
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has-text("To savings"):has-text("With each of Alex\'s paychecks")', { timeout: 5000 });
  } },
  { name: 'Finances: net worth by month, what is owned and owed, and each account\'s change', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    // Kept months, then the months ahead faded, and net worth's line through both.
    await page.waitForSelector('.fx-worthchart .fx-stackcol:not(.ahead)', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-stackcol.ahead', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-netline.ahead', { timeout: 5000 });
    const since = (await page.textContent('.fx-figurecard:has(h2:has-text("Since"))')).replace(/\s+/g, '');
    if (!since.includes('SinceJul31') || !since.includes('+$20,298') || !since.includes('+11.4%')) throw new Error(`the change: ${since}`);
    // What is owned and owed, account by account, largest first, each with its change.
    await page.waitForSelector('.fx-ownlist h2:has-text("$498,812")', { timeout: 5000 });
    const owned = await page.$$eval('.fx-ownlist li strong', (l) => l.map((e) => e.textContent));
    if (owned[0] !== 'Home' || !owned.includes('BofA Savings')) throw new Error(`owned: ${owned}`);
    await page.waitForSelector('.fx-ownlist li:has-text("BofA Savings"):has-text("updated today") .fx-change.fx-in', { timeout: 5000 });
    await page.waitForSelector('.fx-owelist li:has-text("Toyota Financial"):has-text("53% of $24,000 paid") .fx-change:has-text("less owed")', { timeout: 5000 });
    // A longer range reads back only as far as balances were kept.
    await page.click('.fx-worthchart [role=radio]:text-is("1 year")');
    await page.waitForSelector('.fx-figurecard h2:has-text("Since Jul 31")', { timeout: 5000 });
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
    for (const want of ['Home & Car, less their loans$129,860.00', 'Other debts−$1,710.85', 'Net worth$198,461.55']) if (!said.replace(/ /g, '').includes(want.replace(/ /g, ''))) throw new Error(`the month's card: ${said}`);
    await page.mouse.move(0, 0);
    await page.click('.fx-worthchart [role=radio]:text-is("Without Home & Car")');
    const liquid = await cash();
    if (liquid < all * 2.5) throw new Error(`cash is ${liquid.toFixed(1)}px without the home and car, ${all.toFixed(1)}px with`);
    const without = (await tip()).replace(/ /g, '');
    if (!without.includes('NetworthwithoutHome&Car$68,601.55') || without.includes('Home&Car,less')) throw new Error(`the month's card: ${without}`);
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
  { name: 'Finances: a card paid off is still under what is owed', screen: 'finances', mock: { finances: { ...finances, start: { ...finances.start, amex: 0 }, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'amex' ? { ...a, balance: 0 } : a)) } } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-owelist li:has-text("Amex Gold"):has-text("$0.00")', { timeout: 5000 });
    if (await page.isVisible('.fx-ownlist li:has-text("Amex Gold")')) throw new Error('a card paid off is listed as owned');
  } },
  { name: 'Finances: a paycheck\'s deductions show without its gross', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.map((e) => (e.id === 'alex' ? { ...e, gross: 0 } : e)) } } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Alex") li:has-text("401(k)"):has-text("into Fidelity 401(k)")', { timeout: 5000 });
    if (await page.isVisible('.fx-person:has-text("Alex") li:has-text("Gross")')) throw new Error('a gross of $0 is listed');
  } },
  // A bank's logo, an icon, and a person's initial line up, and so do the
  // names after them (a logo once took the sidebar's .brand margins).
  ...['Dashboard', 'Net worth'].map((view) => ({ name: `Finances, ${view}: logos, icons and initials line up, and the names after them`, screen: 'finances', run: async (page) => {
    await finTab(page, view, { timeout: 5000 });
    await page.waitForTimeout(300);
    const bad = await page.evaluate(() => {
      const out = [];
      for (const m of document.querySelectorAll('#finances .fmark, #finances .fwho:not(.fwho + .fwho)')) {
        const cs = getComputedStyle(m);
        if (m.checkVisibility() && [cs.marginLeft, cs.marginRight, cs.marginBottom].some((v) => v !== '0px')) out.push(`${m.className} has margins ${cs.marginLeft} ${cs.marginRight} ${cs.marginBottom}`);
      }
      // A row that opens what it is holds its logo and name in its button.
      for (const list of document.querySelectorAll('#finances ul.fx-rows')) {
        const lefts = [...list.children].map((li) => li.querySelector(':scope > .rowopen') || li).filter((r) => r.firstElementChild?.matches('.fmark:not(.sm), .fwho:not(.sm)')).map((r) => [r.querySelector('.grow strong')?.textContent, Math.round(r.querySelector('.grow').getBoundingClientRect().left)]);
        const want = lefts[0]?.[1];
        for (const [name, x] of lefts) if (Math.abs(x - want) > 1) out.push(`${name} starts at ${x}px, the first at ${want}px`);
      }
      return out.slice(0, 4);
    });
    if (bad.length) throw new Error(bad.join('; '));
  } })),
  { name: 'Finances: a bill charged to a card', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Hulu');
    await page.fill('#finSheet label:has-text("Amount") input', '18');
    await page.selectOption('#finSheet label:has-text("charged to") select', 'visa');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const hulu = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.payments.find((x) => x.name === 'Hulu'));
    if (hulu?.from !== 'visa' || hulu.amount !== 18) throw new Error(`saved ${JSON.stringify(hulu)}`);
  } },
  { name: 'Finances: a loan keeps its interest rate', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-owelist .rowopen:has(strong:text-is("Toyota Financial"))');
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
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-owelist .rowopen:has(strong:text-is("Toyota Financial"))');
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
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-ownlist .rowopen:has(strong:text-is("BofA Savings"))');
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
    if (first.join() !== 'Acorns,Ameriprise,Betterment') throw new Error(`the first brokers: ${first}`);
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
  // A form opens with the logo picked in view, however far down the list it is.
  { name: 'Finances: a form opens with its logo picked in view', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-owelist .rowopen:has(strong:text-is("Mortgage"))');
    await page.waitForTimeout(300);
    const seen = await page.$eval('#finSheet .brandgrid', (g) => { const on = g.querySelector('.on').getBoundingClientRect(), r = g.getBoundingClientRect(); return on.top >= r.top - 1 && on.bottom <= r.bottom + 1; });
    if (!seen) throw new Error('Wells Fargo, picked, is scrolled out of sight');
    // With none picked, the grid starts at its top, not at "None" at its end.
    await page.keyboard.press('Escape');
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.waitForTimeout(300);
    if (await page.$eval('#finSheet .brandgrid', (g) => g.scrollTop) > 0) throw new Error('a new account opens its banks scrolled down');
  } },
  // Fidelity (no simple-icons mark) stands as its initial on its green, as a bank in no library does.
  { name: 'Finances: Fidelity shows its initial, and a bank with no mark its initials', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    const fid = await page.$eval('.fx-ownlist li:has-text("Fidelity 401(k)") .fmark.logo.mono', (e) => [e.textContent, getComputedStyle(e).backgroundColor]);
    if (fid[0] !== 'F' || fid[1] !== 'rgb(54, 135, 39)') throw new Error(`Fidelity is ${fid}`);
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet .brandsearch', 'ally');
    await page.waitForSelector('#finSheet .brandgrid button:has-text("Ally") .fmark.mono:text-is("A")', { timeout: 5000 });
  } },
  // Collectibles (cards, jewelry): owned, worth what is typed in, a group of their own.
  { name: 'Finances: add collectibles', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Collectibles"))');
    if (await page.isVisible('#finSheet .brandpick')) throw new Error('collectibles ask for a bank');
    await page.fill('#finSheet label:has-text("Name") input', 'Pokémon cards');
    await page.fill('#finSheet label:has-text("Worth") input', '2400');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const a = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (a?.kind !== 'collectible' || a.balance !== 2400 || a.name !== 'Pokémon cards') throw new Error(`saved ${JSON.stringify(a)}`);
  } },
  { name: 'Finances: collectibles are their own group, with and without the home and car', screen: 'finances', mock: { finances: collected }, run: async (page) => {
    await page.waitForSelector('#finNav .fx-balance:has-text("Collectibles"):has-text("$2.40k")', { timeout: 5000 });
    await finTab(page, 'Net worth');
    await page.waitForSelector('.fx-ownlist li:has-text("Pokémon cards"):has-text("$2,400.00")', { timeout: 5000 });
    await page.waitForSelector('.fx-worthchart .fx-legend li:has-text("Collectibles")', { timeout: 5000 });
    await page.click('.fx-worthchart [role=radio]:text-is("Without Home & Car")');
    await page.waitForSelector('.fx-worthchart .fx-legend li:has-text("Collectibles")', { timeout: 5000 });
    // A payment neither comes out of collectibles nor goes into them.
    await finTab(page, 'Recurring');
    await finAdd(page, 'Add a payment');
    const options = await page.$$eval('#finSheet select option', (os) => os.map((o) => o.textContent));
    if (options.includes('Pokémon cards')) throw new Error('a payment can use collectibles');
  } },
  { name: 'Finances: something typed in as Other can be made collectibles', screen: 'finances', mock: { finances: { ...finances, start: { ...finances.start, ring: 3000 }, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'ring', name: 'Ring', kind: 'other', balance: 3000 }] } } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-ownlist .rowopen:has(strong:text-is("Ring"))');
    await page.waitForSelector('#finSheet:not([hidden]) input:focus', { timeout: 5000 });
    const picks = await page.$$eval('#finSheet .kindswap [role=radio]', (bs) => bs.map((b) => b.textContent));
    if (picks.join() !== 'Collectibles,Something else') throw new Error(`the kinds offered: ${picks}`);
    await page.click('#finSheet .kindswap [role=radio]:text-is("Collectibles")');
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
  { name: 'Finances: balances a week old say so', screen: 'finances', mock: { finances: { ...finances, typed: '2026-10-21' } }, run: async (page) => {
    await page.waitForSelector('#finances .lead.warn:has-text("9 days ago")', { timeout: 5000 });
  } },
  { name: 'Finances: a file that cannot be read says why, and nothing can be added over it', screen: 'finances', mock: { financesError: 'unexpected end of JSON input' }, run: async (page) => {
    await page.waitForSelector('#finRoot .empty:has-text("unexpected end of JSON input")', { timeout: 5000 });
    if (!(await page.isDisabled('#finRoot .toolbar button'))) throw new Error('Add is offered over a file that could not be read');
    await page.click('#finRoot .empty button:text-is("Try again")');
  } },
  { name: 'Finances: a payment without an amount says so and is not saved', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("how much")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('saved without an amount');
    // Something is typed: the first Escape asks, the second drops it.
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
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
  { name: 'Finances: money moved in from savings comes in, and a check into savings says where it goes', screen: 'finances', mock: { finances: movedIn }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-paycheck li:has-text("From savings"):has-text("from BofA Savings") .fx-in:has-text("+$500.00")', { timeout: 5000 });
    // It counts toward what the paycheck leaves: $331.86 without it.
    await page.waitForSelector('.fx-paycheck .fx-badge.fx-in:has-text("+$831.86")', { timeout: 5000 });
    await finTab(page, 'Pay');
    await page.waitForSelector('.fx-paydays li:has-text("Sam (into BofA Savings)"):has-text("+$640.00")', { timeout: 5000 });
  } },
  { name: 'Finances: Recurring keeps saving apart from spending', screen: 'finances', run: async (page) => {
    // Savings ($200 every 2 weeks, $433.33 a month) and the Roth IRA ($250) are kept, $683 a month; Alex's 401(k), $397 a
    // month, is kept before the pay. A typical month is the Dashboard's Cash flow now (F12: said once, not on Recurring too):
    // spending without them, left over after them, and saved as a share of the pay with the 401(k) in, ($683 + $397) of
    // ($7,058 + $397), 14%.
    const flow = (await page.textContent('.fx-dash .fx-flow', { timeout: 5000 })).replace(/\s+/g, '');
    for (const want of ['+$1,110', 'Spending$5,265', 'Saved14%']) if (!flow.includes(want)) throw new Error(`Cash flow, ${want}: ${flow}`);
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('#finRoot .fx-payments .seg button:has-text("Spending")');
    const names = await page.$$eval('.fx-payments li', (lis) => lis.map((li) => li.querySelector('.grow > strong')?.textContent));
    if (names.join() !== 'Groceries and gas') throw new Error(`Spending shows ${names}`);
  } },
  { name: 'Finances: a payment with no logo picked shows the brand in its name, and a yearly one its next day', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const name of ['AMC A-List', 'Claude Pro']) await page.waitForSelector(`.fx-payments li:has-text("${name}") .fmark.logo`, { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has-text("Claude Pro") .fx-next:has-text("Oct 23, 2027"):has-text("in 12 months")', { timeout: 5000 });
    if (await page.$('.fx-payments li:has-text("HOA") .fmark.logo')) throw new Error('HOA has a logo: no brand is in its name');
  } },
  // A bill with no brand shows what it is for, read from its name; the checking line's day card shows each mark.
  { name: 'Finances: a payment with no brand shows what it is for, and the day card its marks', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-checking');
    await page.locator('.fx-checking .fx-plot').scrollIntoViewIfNeeded({ timeout: 5000 });
    const box = await page.locator('.fx-checking .fx-plot').boundingBox({ timeout: 5000 });
    let found = false;
    for (let x = 2; x < box.width && !found; x += box.width / 62) {
      await page.mouse.move(box.x + x, box.y + box.height / 2);
      found = !!(await page.$('.fx-checking .fx-tip .fx-tiprow:has-text("Mortgage") .fmark.logo'));
    }
    if (!found) throw new Error('no day card shows the mortgage with its logo');
    await page.mouse.move(0, 0);
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const [name, icon] of [['Internet', 'internet'], ['Water and sewer', 'water'], ['Car insurance', 'insurance'], ['Groceries and gas', 'spending'], ['Electric', 'utilities'], ['HOA', 'home']]) {
      const got = await page.getAttribute(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark.icon`, 'data-icon', { timeout: 5000 });
      if (got !== icon) throw new Error(`${name} shows ${got}, not ${icon}`);
    }
  } },
  // The money calendar: today's month first; each day its marks, a bank holiday, checking under the cushion;
  // a day picked says what moves on it, and the keys move day by day and into the next month.
  { name: 'Finances: the calendar shows each day\'s money, and the keys move through it', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone h2:has-text("Oct 30, today")', { timeout: 5000 });
    if (!(await page.isDisabled('.fx-calendar button[aria-label="The month before"]'))) throw new Error('the month before today can be shown');
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector('.fx-calendar h2:has-text("November 2026")', { timeout: 5000 });
    // Checking is $467.40 after the mortgage on Nov 1, under the $500 cushion.
    await page.waitForSelector('.fx-month td.fx-low button[data-day="2026-11-01"] .fmark.logo', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2026-11-11"] .fx-hol:text-is("Veterans Day")', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2026-11-26"] .fx-hol:text-is("Thanksgiving")', { timeout: 5000 });
    await page.click('.fx-month button[data-day="2026-11-06"]');
    await page.waitForSelector('.fx-dayone h2:has-text("Nov 6")', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone li:has-text("Alex\'s paycheck") .fwho', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone li:has-text("Savings") .fmark.logo', { timeout: 5000 });
    // Jordan's Nov 26 payday comes the day before Thanksgiving.
    await page.click('.fx-month button[data-day="2026-11-25"]:has(.fx-movedtag)');
    await page.waitForSelector('.fx-dayone .fx-daynote:has-text("Jordan\'s payday moved from Thu, Nov 26: Thanksgiving")', { timeout: 5000 });
    const label = await page.textContent('.fx-month button[data-day="2026-11-06"] .fx-hidden');
    if (!label.includes("Alex's paycheck +$") || !label.includes('checking $')) throw new Error(`Nov 6 reads out as: ${label}`);
    await page.click('.fx-month button[data-day="2026-11-06"]');
    // Nov 6 picked and focused before the keys (they move from the day picked).
    await page.waitForSelector('.fx-month button[data-day="2026-11-06"][aria-pressed=true]:focus', { timeout: 5000 });
    await page.keyboard.press('ArrowRight');
    await page.waitForSelector('.fx-month button[data-day="2026-11-07"][aria-pressed=true]:focus', { timeout: 5000 });
    for (const day of ['14', '21', '28']) {
      await page.keyboard.press('ArrowDown');
      await page.waitForSelector(`.fx-month button[data-day="2026-11-${day}"][aria-pressed=true]:focus`, { timeout: 5000 });
    }
    await page.keyboard.press('ArrowDown');
    await page.waitForSelector('.fx-calendar h2:has-text("December 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2026-12-05"][aria-pressed=true]:focus', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2026-12-25"] .fx-hol:text-is("Christmas")', { timeout: 5000 });
    // T, from the day the keys reached, goes back to today, the focus with it.
    await page.keyboard.press('t');
    await page.waitForSelector('.fx-month button[data-day="2026-10-30"][aria-pressed=true]:focus', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.click('.fx-calendar button:text-is("Today")');
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
    // A payment's row opens its form.
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.click('.fx-month button[data-day="2026-11-03"]');
    await page.click('.fx-dayone li:has-text("Netflix") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Netflix")', { timeout: 5000 });
  } },
  // Further ahead: past the chart's days, a year of what is planned, with no balance; Claude Pro, yearly on Oct 23, shows
  // in October 2027, and the calendar goes no further.
  { name: 'Finances: the calendar reads a year ahead, a yearly renewal in its month', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
    for (let i = 0; i < 12; i++) await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector('.fx-calendar h2:has-text("October 2027")', { timeout: 5000 });
    if (!(await page.isDisabled('.fx-calendar button[aria-label="The month after"]'))) throw new Error('the calendar goes past a year');
    await page.waitForSelector('.fx-calendar .fx-lead:has-text("What is planned this month")');
    if (await page.$('.fx-month .fx-daybal')) throw new Error('a balance shows past where checking is read');
    await page.click('.fx-month button[data-day="2027-10-23"]');
    await page.waitForSelector('.fx-dayone li:has-text("Claude Pro"):has-text("$200.00")', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone .fx-daynote:has-text("its balance is not shown")');
    if (await page.$('.fx-dayone .fx-stat')) throw new Error('the day card shows a balance it did not read');
    const label = await page.textContent('.fx-month button[data-day="2027-10-23"] .fx-hidden');
    if (!label.includes('Claude Pro') || label.includes('checking $')) throw new Error(`Oct 23 reads out as: ${label}`);
    // A month in between: the mortgage on the 1st, and the July 4th holiday on its day.
    for (let i = 0; i < 3; i++) await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar h2:has-text("July 2027")', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2027-07-01"] .fmark', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2027-07-05"] .fx-hol', { timeout: 5000 });
    // January 2027 holds both: checking each day to Jan 30, then what is planned.
    for (let i = 0; i < 6; i++) await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar .fx-lead:has-text("after it, what is planned")', { timeout: 5000 });
  } },
  // Before today: what the ledger recorded on each day, its payees' marks and the day's total, back to its first month;
  // a day picked lists them, each opening its form; a month before reads what it came to; a transfer is in no total.
  { name: 'Finances: the calendar shows what was recorded on the days before today', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone h2:has-text("Oct 30, today")', { timeout: 5000 });
    await page.waitForSelector('.fx-month td.fx-past button[data-day="2026-10-28"] .fmark.logo', { timeout: 5000 });
    const bal = await page.textContent('.fx-month button[data-day="2026-10-28"] .fx-daybal');
    if (bal !== '−$48') throw new Error(`Oct 28 shows ${bal}`);
    // Jordan's paycheck is money in; the Roth IRA transfer moves money between the household's own accounts: no total.
    await page.waitForSelector('.fx-month button[data-day="2026-10-26"] .fx-daybal.fx-in:text-is("+$2.40k")', { timeout: 5000 });
    if (await page.$('.fx-month button[data-day="2026-10-27"] .fx-daybal')) throw new Error('a transfer has a total');
    const label = await page.textContent('.fx-month button[data-day="2026-10-28"] .fx-hidden');
    if (!label.includes('Shell −$48.20') || !label.includes('in all')) throw new Error(`Oct 28 reads out as: ${label}`);
    await page.click('.fx-month button[data-day="2026-10-28"]');
    await page.waitForSelector('.fx-dayone .fx-stat:has-text("What your transactions recorded")', { timeout: 5000 });
    await page.click('.fx-dayone li:has-text("Shell") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Shell")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    // The month before: September, read from the ledger, and no further back than its first month (August).
    await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar h2:has-text("September 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-calendar .fx-lead:text-is("What your transactions recorded: 2 payments out, +$2,225.00 in all.")', { timeout: 5000 });
    // A month past is what was recorded, not "so far".
    await page.waitForSelector('.fx-monthone li:has(.grow > strong:text-is("Recorded")):has-text("+$2,225.00")', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar h2:has-text("August 2026")', { timeout: 5000 });
    if (!(await page.isDisabled('.fx-calendar button[aria-label="The month before"]'))) throw new Error('the calendar goes back past the ledger\'s first month');
    await page.click('.fx-calendar button:text-is("Today")');
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
  } },
  // The month in all, beside the day: its paychecks, its bills, the lowest checking gets (under the cushion, said), and what was
  // recorded so far; the month after has no recorded line. Narrow, it comes before the week list.
  { name: 'Finances: the calendar sums up the month shown', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    const card = '.fx-monthone';
    await page.waitForSelector(`${card} h2:text-is("October in all")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has-text("Lowest in checking"):has-text("Sat, Oct 31"):has-text("$2,312.40")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has-text("Recorded so far"):has-text("1 in, 5 out"):has-text("+$1,906.95")`, { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector(`${card} h2:text-is("November in all")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has-text("Paychecks"):has-text("3 paychecks · Alex, Jordan"):has-text("+$6,700.00")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has-text("Lowest in checking"):has-text("Thu, Nov 5, under your $500 cushion"):has-text("$407.91")`, { timeout: 5000 });
    if (await page.$(`${card} li:has-text("Recorded so far")`)) throw new Error('a month ahead says what was recorded');
    await page.setViewportSize({ width: 860, height: 900 });
    await page.waitForSelector('.fx-weeks', { state: 'visible', timeout: 5000 });
    const above = await page.evaluate(() => document.querySelector('.fx-monthone').getBoundingClientRect().top < document.querySelector('.fx-calendar').getBoundingClientRect().top);
    if (!above) throw new Error('narrow, the month in all comes after the week list');
  } },
  // No card alone with half its row empty: the Dashboard's Net worth the whole row; at two columns (1280px) What you own and What you owe side by side and By tag
  // the whole row; at three (1500px), the day picked and the month in all one above the other beside the calendar.
  { name: 'Finances: no card sits alone with half its row empty', screen: 'finances', run: async (page) => {
    const box = (sel) => page.$eval(sel, (e) => { const r = e.getBoundingClientRect(); return { x: Math.round(r.left), y: Math.round(r.top), w: Math.round(r.width) }; });
    const row = async (sel) => page.$eval(sel, (e) => { const b = e.parentElement.getBoundingClientRect(), r = e.getBoundingClientRect(); return Math.round(r.right - r.left) / Math.round(b.width); });
    // The Dashboard's grid (redesign-loop R3): Latest transactions beside the lead card, on its row; Net worth starts the next.
    await page.waitForSelector('.fx-worthmini', { timeout: 5000 });
    const lead = await box('.fx-lead'), latest = await box('.fx-latest'), worth = await box('.fx-worthmini');
    if (latest.y !== lead.y || latest.x <= lead.x + lead.w - 1) throw new Error(`lead ${JSON.stringify(lead)}, latest ${JSON.stringify(latest)}`);
    if (worth.x !== lead.x || worth.y <= lead.y) throw new Error(`lead ${JSON.stringify(lead)}, net worth ${JSON.stringify(worth)}`);
    await finTab(page, 'Net worth', { timeout: 5000 });
    const own = await box('.fx-ownlist'), owe = await box('.fx-owelist');
    if (own.y !== owe.y || owe.x <= own.x) throw new Error(`own ${JSON.stringify(own)}, owe ${JSON.stringify(owe)}`);
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-bytag', { timeout: 5000 });
    if ((await row('.fx-bytag')) < 0.99) throw new Error('By tag takes half its row');
    await page.setViewportSize({ width: 1500, height: 900 });
    await finTab(page, 'Calendar');
    await page.waitForSelector('.fx-monthone', { timeout: 5000 });
    const cal = await box('.fx-calendar'), day = await box('.fx-dayone'), month = await box('.fx-monthone');
    if (day.x !== month.x || month.y <= day.y || day.x <= cal.x + cal.w - 1) throw new Error(`calendar ${JSON.stringify(cal)}, day ${JSON.stringify(day)}, month ${JSON.stringify(month)}`);
  } },
  // Pay's next paychecks month by month, each with how many and what they bring: December has four (Alex's Jan 1 moved
  // to Dec 31), and January, read to its end, is whole.
  { name: 'Finances: the next paychecks by month, each with its total', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    const heads = await page.$$eval('.fx-paydays .fx-paymonth h3', (hs) => hs.map((h) => h.textContent.replace(/\s+/g, ' ').trim()));
    const want = ['November · 3 paychecks+$6,700.00', 'December · 4 paychecks+$8,850.00', 'January 2027 · 3 paychecks+$6,700.00'];
    if (JSON.stringify(heads) !== JSON.stringify(want)) throw new Error(`months: ${JSON.stringify(heads)}`);
    await page.waitForSelector('.fx-paymonth[aria-label="December"] li:has-text("Thu, Dec 31"):has-text("New Year")', { timeout: 5000 });
  } },
  // Recurring's payments say what those shown come to a month and a year (All: the typical month's spent and saved
  // together), and follow the filter; Subscriptions has its own summary instead.
  { name: 'Finances: the payments shown say what they come to a month', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const said = () => page.textContent('.fx-payments .fx-paysum', { timeout: 5000 }).then((t) => t.replace(/\s+/g, ' ').trim());
    if ((await said()) !== "18 payments: about $5,948.10 a month, $71,377 a year, with each card's balance as it is now.") throw new Error(`all: ${await said()}`);
    await page.click('.fx-payments .seg button:has-text("Bills")');
    if (!/^8 payments: about \$[\d,]+\.\d\d a month, \$[\d,]+ a year\.$/.test(await said())) throw new Error(`bills: ${await said()}`);
    await page.click('.fx-payments .seg button:has-text("Subscriptions")');
    if (await page.$('.fx-payments .fx-paytotal')) throw new Error('Subscriptions has a second total');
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
    await page.waitForSelector('.fx-transactions h2:text-is("Transactions")', { timeout: 5000 });
  } },
  // The Dashboard's Cash flow and Where it goes each open Recurring, where the typical month is, payment by payment.
  // Where it goes lives on Recurring now (redesign-loop R3): Cash flow is the Dashboard's card that opens it.
  { name: 'Finances: Cash flow opens Recurring', screen: 'finances', run: async (page) => {
    for (const card of ['.fx-flow']) {
      await finTab(page, 'Dashboard', { timeout: 5000 });
      await page.click(`${card} button[aria-label^="Open Recurring"]`, { timeout: 5000 });
      await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Recurring")', { timeout: 5000 });
      // A typical month is Where it goes there now (F12: said once, not in a card of its own too).
      await page.waitForSelector('#finRoot .fx-spend .fx-caption:text-is("Spent in a typical month")', { timeout: 5000 });
    }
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
  // Net worth's paycheck-by-paycheck table, wider than its card: its right edge is shaded while more columns lie past it
  // (a Mac hides its scroll bar), and the shade is gone once scrolled to the end.
  { name: 'Finances: the paycheck-by-paycheck table shows there is more to its right', screen: 'finances', run: async (page) => {
    // A window narrow enough that the table is wider than its card whatever the fonts (CI's are narrower than a Mac's).
    await page.setViewportSize({ width: 900, height: 800 });
    await finTab(page, 'Accounts', { timeout: 5000 });
    const edge = () => page.$eval('.finpostscroll', (e) => {
      const bg = getComputedStyle(e).backgroundImage;
      return { more: e.scrollWidth > e.clientWidth + 1, end: e.scrollLeft + e.clientWidth >= e.scrollWidth - 1, layers: (bg.match(/gradient/g) || []).length, local: getComputedStyle(e).backgroundAttachment };
    });
    const a = await edge();
    if (!a.more || a.end || a.layers !== 2 || !/local/.test(a.local)) throw new Error(`at the start: ${JSON.stringify(a)}`);
    await page.$eval('.finpostscroll', (e) => { e.scrollLeft = e.scrollWidth; });
    if (!(await edge()).end) throw new Error('it does not scroll to its end');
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
  // This month's money out against last month's to the same day (Sep 30: Chipotle and Costco, the return being money in);
  // with no last month in the ledger, nothing is said.
  { name: 'Finances: this month\'s money out against last month to the same day', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finCardPage(page, '.fx-txsum');
    const said = (await page.textContent('.fx-txsum .fx-txvs', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (said !== '+$293.05vs Sep 30 last month ($200.00)' && said !== '+$293.05 vs Sep 30 last month ($200.00)') throw new Error(said);
    // More out than last month: the red chip, its arrow up, beside Money out.
    await page.waitForSelector('.fx-txsum .card-figure:has(.card-figurelabel:text-is("Money out")) .fx-txvs .chip-pill.bad', { timeout: 5000 });
  } },
  { name: 'Finances: no last month, no comparison', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-txsum');
    await page.waitForSelector('.fx-txsum .card-figure', { timeout: 5000 });
    if (await page.$('.fx-txvs')) throw new Error('it compares with a month that has no transactions');
  } },
  // A plan with only a checking account and no cushion: nothing owed said plainly, A typical month with no dangling dots,
  // and the calendar's key for checking not drawn as under a cushion.
  { name: 'Finances: a new plan, only checking, says so plainly', screen: 'finances', mock: { finances: { ...finances, plan: { accounts: [{ id: 'chk', name: 'Checking', kind: 'checking', balance: 1200, updated: '2026-10-30' }] }, checking: 'chk', periods: finances.periods.slice(0, 1).map((p) => ({ ...p, rows: [], in: 0, out: 0, saved: 0 })), paydays: [], loans: [], goals: [], budgets: [], found: [], investments: undefined } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-say:text-is("Nothing owed: no card balance, no loan.")', { timeout: 5000 });
    // A typical month with no paychecks: Recurring and the Dashboard's Cash flow leave no caption hanging on a "·" (F12: the
    // typical month's own card, which said "In · no paychecks yet", went from Recurring).
    await finTab(page, 'Recurring');
    await page.waitForSelector('#finRoot .fx-payments', { timeout: 5000 });
    const caps = await page.$$eval('#finRoot .fx-caption', (c) => c.map((x) => x.textContent.trim()));
    await finTab(page, 'Dashboard');
    caps.push(...await page.$$eval('.fx-dash .fx-flow .fx-caption', (c) => c.map((x) => x.textContent.trim())));
    if (caps.some((c) => /·\s*$/.test(c))) throw new Error(`captions: ${JSON.stringify(caps)}`);
    await finTab(page, 'Calendar');
    if (await page.$('.fx-callegend .fx-keylow')) throw new Error('with no cushion, the key is drawn as under one');
  } },
  // The checking chart's key names only the marks it has: no bill of $300 or more ahead, no key for one.
  { name: 'Finances: the checking chart keys only what it marks', screen: 'finances', mock: { finances: { ...finances, days: finances.days.map((d) => ({ ...d, events: (d.events || []).filter((e) => e.people?.length || Math.abs(e.amount) < 300) })) } }, run: async (page) => {
    await finCardPage(page, '.fx-checking');
    const keys = await page.$$eval('.fx-checking .fx-legend li', (l) => l.map((x) => x.textContent.trim()), { timeout: 5000 });
    if (!keys.includes('Paycheck') || keys.some((k) => k.startsWith('Bill of'))) throw new Error(`keys: ${keys}`);
  } },
  // A payment's form lists its last few from the transactions linked to it, each with how far it was from the plan,
  // and their average when they differ; one with none has no such list.
  { name: 'Finances: a payment\'s form says what it was paid lately', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'e1', date: '2026-08-18', account: 'chk', amount: -140, payee: 'FPL', payment: 'electric' },
    { id: 'e2', date: '2026-09-18', account: 'chk', amount: -131.1, payee: 'FPL', payment: 'electric' },
    { id: 'e3', date: '2026-10-18', account: 'chk', amount: -152.4, payee: 'FPL', payment: 'electric' }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('.fx-payments li:has(.grow > strong:text-is("Electric")) button');
    await page.waitForSelector('#finSheet .paidlately h3:has-text("Paid lately, $141.17 on average")', { timeout: 5000 });
    const rows = await page.$$eval('#finSheet .paidlately li', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['Sun, Oct 18FPL$12.40 more$152.40', 'Fri, Sep 18FPL$8.90 less$131.10', 'Tue, Aug 18FPL$140.00'])) throw new Error(`rows: ${JSON.stringify(rows)}`);
    await page.click('#finSheet button:text-is("Cancel")');
    await page.click('.fx-payments li:has(.grow > strong:text-is("Internet")) button');
    await page.waitForSelector('#finSheet:not([hidden]) h2', { timeout: 5000 });
    if (await page.$('#finSheet .paidlately')) throw new Error('a payment never paid lists what it was paid');
  } },
  // The Dashboard's latest transactions: the five newest (today's Costco first, Claude Pro on Oct 23 left out), each opening its form; See all opens
  // Transactions. With no ledger, no card; on a phone allowed only to look, the rows open nothing.
  // The Dashboard's Investments card (redesign-loop R3, the owner's ask of Nov 23 for its "+3.1% this month"): what the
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
  // Budgets, a page of its own on the computer (redesign-loop R4, as the picture's menu): This month and the budgets, a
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
  // A category with no colour (income) has no dot, and no room kept for one: its word starts where the others' dots do,
  // in Transactions' table and in the Dashboard's and an account's one-line rows (the owner, Nov 24: off-centre names).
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
  // The picture's line over the table, and its dates as pay periods (redesign-loop R4): how many are shown with what came
  // in and went out; This paycheck and Last paycheck in the date picker, each with its days, filtering to them.
  { name: "Finances: Transactions says how many with in and out, and picks this paycheck's days", screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const line = '.fx-transactions .fx-txsummary';
    await page.waitForSelector(`${line}:has-text("transactions"):has-text("In"):has-text("Out")`, { timeout: 5000 });
    const all = Number((await page.textContent(`${line} strong`)).replace(/,/g, ''));
    const pay = await page.$$eval('.fx-txfilters select[aria-label="Month"] option', (o) => o.map((x) => [x.value, x.textContent]).find(([v]) => v === 'pay:0'));
    if (!pay || !/^This paycheck · \w{3} \d+ – \w{3} \d+$/.test(pay[1])) throw new Error(`no This paycheck: ${JSON.stringify(pay)}`);
    await page.selectOption('.fx-txfilters select[aria-label="Month"]', 'pay:0');
    await page.waitForFunction((n) => { const s = document.querySelector('.fx-transactions .fx-txsummary strong'); return s && Number(s.textContent.replace(/,/g, '')) < n; }, all, { timeout: 5000 });
    await page.waitForSelector(`${line} .fx-txtotal:has-text("Together")`);
  } },
  // Transactions' table as the picture (redesign-loop R4): the category a tag in its colour, the account with its mark,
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
  { name: 'Finances: the Dashboard lists the latest transactions', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-latest li', { timeout: 5000 });
    const rows = await page.$$eval('.fx-latest li .grow', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    // One line each (redesign-loop R3): the payee over its category; the day under the amount.
    if (JSON.stringify(rows) !== JSON.stringify(['CostcoGroceries', 'ShellGas', 'Roth IRATransfer', "Jordan's paycheckIncome", "Trader Joe'sGroceries", 'Claude ProSubscriptions', 'VerizonUtilities'])) throw new Error(`rows: ${JSON.stringify(rows)}`);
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
    await page.waitForSelector('.fx-latest li', { timeout: 5000 });
    if (await page.$('.fx-latest li button')) throw new Error('a row can be opened to change');
  } },
  { name: 'Finances: no ledger, no latest transactions', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [] } }, run: async (page) => {
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    if (await page.$('.fx-latest')) throw new Error('an empty card of latest transactions');
  } },
  // A day clicked on the checking chart opens it on the calendar (Alex's Nov 6 paycheck, its green mark); the Calendar
  // tab picked after opens on today again.
  { name: 'Finances: a day clicked on the checking chart opens it on the calendar', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-checking');
    await page.locator('.fx-checking .fx-mark.fx-h-in').first().scrollIntoViewIfNeeded({ timeout: 5000 });
    const mark = await page.$eval('.fx-checking .fx-mark.fx-h-in', (m) => { const r = m.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; }, { timeout: 5000 });
    await page.mouse.click(mark.x, mark.y);
    await page.waitForSelector('.fx-calendar h2:has-text("November 2026")', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone h2:text-is("Fri, Nov 6")', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2026-11-06"][aria-pressed=true]', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await finTab(page, 'Calendar');
    await page.waitForSelector('.fx-dayone h2:has-text("Oct 30, today")', { timeout: 5000 });
  } },
  // Spent this month, from the ledger, beside the latest transactions: its total and each category, largest first; a
  // category opens this month's transactions of it.
  { name: 'Finances: the Dashboard says what was spent this month, a category opening its transactions', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-spentmonth .fx-stat:has-text("$493.05")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-spentmonth li .grow', (l) => l.map((x) => x.textContent.trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['Subscriptions', 'Food', 'Utilities', 'Car'])) throw new Error(`rows: ${rows}`);
    // On the computer's Dashboard it's the picture's Where the money went (redesign-loop R3).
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
  // An account's form lists its last balances as kept, newest first, each with how it moved from the one before.
  { name: 'Finances: an account\'s form says its balances lately', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '.fx-ownlist li:has-text("Chase Checking") button');
    await page.waitForSelector('#finSheet .paidlately h3:text-is("Balances lately")', { timeout: 5000 });
    const rows = await page.$$eval('#finSheet .paidlately li', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 6 || rows[0] !== 'Fri, Oct 30+$55.50$2,512.40' || rows[5] !== 'Fri, Sep 25+$30.84$2,333.57') throw new Error(`rows: ${JSON.stringify(rows)}`);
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
  // Pay: each person's take-home a year too; one with no gross or deductions typed in says what they would show, with
  // Add them opening the form. None on a phone allowed only to look.
  { name: 'Finances: Pay says a year\'s take-home, and asks for the gross where none is typed', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Alex") .fx-caption:text-is("Take-home, each paycheck · about $55,900 a year")', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Jordan") .fx-caption:text-is("Take-home, each paycheck · about $28,800 a year")', { timeout: 5000 });
    if (await page.$('.fx-person:has-text("Alex") .fx-payhint')) throw new Error('Alex, with a gross, is asked for one');
    await page.click('.fx-person:has-text("Jordan") .fx-payhint button:text-is("Add them")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Jordan")', { timeout: 5000 });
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
  // A day with more than one in or out says what they came to together; a day with one does not.
  { name: 'Finances: each day says its total', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'x1', date: '2026-10-28', account: 'chk', amount: -12.5, payee: 'Starbucks', category: 'Eating out' }].sort((p, q) => p.date.localeCompare(q.date)) } }, run: async (page) => {
    // In date order, as the ledger is kept (CleanLedger).
    await finTab(page, 'Transactions', { timeout: 5000 });
    const sum = (await page.textContent('.fx-txday[aria-label="Wed, Oct 28"] .fx-txdaysum', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (sum !== '−$60.70 in all that day') throw new Error(`Oct 28: ${sum}`);
    // A day of one has its total too, as the picture's table (redesign-loop R4).
    if (!(await page.$('.fx-txday[aria-label="Thu, Oct 22"] .fx-txdaysum'))) throw new Error('a day of one has no total');
  } },
  // Where it goes: every kind its own colour (Cards was Spending's purple, Loans Car's yellow).
  { name: 'Finances: Where it goes draws each kind in a colour of its own', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-spend');
    await page.waitForSelector('.fx-spend .fx-spentrows li', { timeout: 5000 });
    const hues = await page.$$eval('.fx-spend .fx-spentrows li', (l) => l.map((x) => [x.querySelector('.grow').textContent, [...x.querySelector('.fx-dot').classList].find((c) => /^fx-h\d$/.test(c))]));
    const seen = new Map();
    for (const [label, hue] of hues) { if (seen.has(hue)) throw new Error(`${label} and ${seen.get(hue)} are both ${hue}`); seen.set(hue, label); }
  } },
  // A narrow Dashboard card puts its ring above the names, so no name breaks mid-word ("Utilitie / s", the owner's
  // screenshot, Nov 12): the ring and its list side by side only where the card, not the window, has the room.
  ...[1000, 1180, 1440].map((w) => ({ name: `Finances: Where it goes and Spent this month break no name mid-word, at ${w}px`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width: w, height: 900 });
    // Each card where it lives on the computer (redesign-loop R3): Where it goes on Recurring, Where the money went on the Dashboard.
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
    await page.click('.fx-transactions button:text-is("Show all")');
    // The budgets are on Budgets on the computer (redesign-loop R4).
    await finTab(page, 'Budgets');
    await page.click('.fx-budgets li:has(.grow > strong:text-is("Food")) button', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions h2:text-is("2 transactions of 7")', { timeout: 5000 });
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food' || (await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('not Food in October');
  } },
  // Recurring's payments soonest first, or by what each costs a month, largest first (the mortgage, then the card paid in
  // full, then groceries every Saturday: $866.67 a month).
  { name: 'Finances: Recurring\'s payments largest first on asking', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const names = () => page.$$eval('.fx-payments li .grow > strong', (s) => s.map((x) => x.textContent));
    if ((await names())[0] !== 'Groceries and gas') throw new Error(`soonest: ${await names()}`);
    // A payment not monthly says what it comes to a month; a monthly one does not.
    const sub = (name) => page.textContent(`.fx-payments li:has(.grow > strong:text-is("${name}")) .grow`).then((t) => t.replace(/\s+/g, ' '));
    if (!(await sub('Groceries and gas')).includes('Every Saturday · $866.67 a month') || !(await sub('Claude Pro')).includes('Yearly on Oct 23 · $16.67 a month')) throw new Error(`${await sub('Groceries and gas')} | ${await sub('Claude Pro')}`);
    if ((await sub('Netflix')).includes('a month')) throw new Error(await sub('Netflix'));
    await page.selectOption('.fx-payments select[aria-label="Order"]', 'size');
    const big = await names();
    if (JSON.stringify(big.slice(0, 3)) !== JSON.stringify(['Mortgage', 'Chase Freedom', 'Groceries and gas'])) throw new Error(`largest: ${big}`);
  } },
  // A calendar day adds on itself: a day ahead a payment starting on it, a day before today (or today) a transaction on it;
  // a new payment from the header afterwards starts today again.
  { name: 'Finances: a calendar day adds a payment or a transaction on itself', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.click('.fx-month button[data-day="2026-11-12"]');
    await page.click('.fx-dayone button:text-is("Add a payment")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a payment")', { timeout: 5000 });
    if ((await page.inputValue('#finSheet label:has-text("Next on") input')) !== '2026-11-12') throw new Error(`starts ${await page.inputValue('#finSheet label:has-text("Next on") input')}`);
    await page.click('#finSheet button:text-is("Cancel")');
    await finAdd(page, 'Add a payment');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a payment")', { timeout: 5000 });
    // Today by this machine's clock, as the form's own default (todayISO): on Nov 12 itself the day picked and today are one.
    const today = await page.evaluate(() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
    const next = await page.inputValue('#finSheet label:has-text("Next on") input');
    if (next !== today) throw new Error(`the next form starts ${next}, not today (${today}): the day stuck to it`);
    await page.click('#finSheet button:text-is("Cancel")');
    await page.click('.fx-calendar button:text-is("Today")');
    await page.click('.fx-month button[data-day="2026-10-28"]');
    await page.click('.fx-dayone button:text-is("Add a transaction")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    await finMore(page); // the rest of a new one is behind More details (quick add)
    if ((await page.inputValue('#finSheet label:has-text("Day") input')) !== '2026-10-28') throw new Error(`on ${await page.inputValue('#finSheet label:has-text("Day") input')}`);
  } },
  // Transactions opened from another view has Back to it: from Reports (a payee), and from the Dashboard (See all); picked
  // from its own tab, none.
  { name: 'Finances: Transactions opened from a report or a card goes back to it', screen: 'finances', run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.click('.fx-payees li:has-text("Shell") button');
    await page.click('#shellNav ol button.crumb:text-is("Reports")', { timeout: 5000 });
    await page.waitForSelector('.fx-reportsum', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await page.click('.fx-latest button[aria-label="Open Transactions"]');
    await page.click('#shellNav ol button.crumb:text-is("Dashboard")', { timeout: 5000 });
    await page.waitForSelector('.fx-latest', { timeout: 5000 });
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txfilters', { timeout: 5000 });
    // Opened from its own tab, the shell's bar names it with no trail back to where it wasn't opened from.
    await page.waitForSelector('#shellNav .crumb.here', { timeout: 5000 });
    if (await page.locator('#shellNav ol button.crumb').count()) throw new Error('Back from its own page: ' + (await page.textContent('#shellNav ol')));
  } },
  // On a phone, a budget's figures take only the room they need: each bar keeps most of the row, the same as the others.
  { name: 'The phone: budgets keep their bars wide', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const bars = await page.$$eval('.fx-budgets .fx-budgetbar', (b) => b.map((x) => Math.round(x.getBoundingClientRect().width)), { timeout: 5000 });
    if (bars.length !== 3 || Math.min(...bars) < 150 || Math.max(...bars) - Math.min(...bars) > 1) throw new Error(`bars ${bars}`);
  } },
  // The Collection (the owner's yes to the mockup, Nov 13): made-up cards in a collectible account worth what they are.
  ...(() => {
    const pokemon = { id: 'pokemon-cards', name: 'Pokémon cards', kind: 'collectible', balance: 417.55, updated: '2026-10-29', history: [{ date: '2026-06-01', amount: 260 }, { date: '2026-10-29', amount: 417.55 }] };
    const collection = [
      { id: 'ember-fox', account: 'pokemon-cards', name: 'Ember Fox', set: 'Set A', number: '4/102', grade: 'Near mint', paid: 45, paidOn: '2025-11-03', price: 182.4, priceOn: '2026-10-29' },
      { id: 'moon-moth', account: 'pokemon-cards', name: 'Moon Moth', grade: 'Graded 9', paid: 120, price: 150, priceOn: '2026-10-02', typed: true },
      { id: 'tide-turtle', account: 'pokemon-cards', name: 'Tide Turtle', set: 'Set A', number: '2/102', paid: 30, price: 64.1, priceOn: '2026-10-29' },
      { id: 'leaf-lizard', account: 'pokemon-cards', name: 'Leaf Lizard', set: 'Set B', number: '44/64', paid: 8.5, price: 11.25, priceOn: '2026-10-29' },
      { id: 'volt-mouse', account: 'pokemon-cards', name: 'Volt Mouse', set: 'Promo', number: '25', paid: 12, price: 9.8, priceOn: '2026-10-29' },
    ];
    const withCards = { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, pokemon], collection } } };
    return [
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
        await page.click('#finRoot .fx-collection button:text-is("Add a card")');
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
        if (await page.$('#finRoot .fx-collection button:text-is("Add a card")')) throw new Error('a look-only phone can add a card');
        if (await page.$('#finRoot .fx-collection button:text-is("Update prices")')) throw new Error('a look-only phone can update the prices');
        await page.click('#finRoot .fx-cards li:has-text("Ember Fox") button.rowopen');
        await page.waitForSelector('#finRoot .fx-card h2:text-is("Ember Fox")', { timeout: 5000 });
        if (await page.$('#finRoot .fx-card button:text-is("Edit")')) throw new Error('a look-only phone can edit a card');
      } },
    ];
  })(),
  // Step 6 (the owner's yes, Nov 12): Transactions in columns on a wide screen (Payee, Category, Account, Amount, each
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
  { name: 'The phone: Transactions is the list, no columns to sort', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions .fx-txday', { timeout: 5000 });
    if (await page.isVisible('.fx-txhead')) throw new Error('a header over the list on a phone');
  } },
  // Step 5 (the owner's yes, Nov 12): the Dashboard looks back as well as ahead. Checking, last 90 days, from the balance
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
    await plot.scrollIntoViewIfNeeded();
    const box = await plot.boundingBox();
    await page.mouse.move(box.x + box.width * 0.86, box.y + box.height / 2);
    const day = await page.textContent('#finRoot .fx-lookback .fx-tip strong', { timeout: 5000 });
    await page.mouse.click(box.x + box.width * 0.86, box.y + box.height / 2);
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Calendar")', { timeout: 5000 });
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
  // The pay period card says checking at the end of payday, once that day's own payments are out (what a spreadsheet
  // counting paychecks against a month of bills comes to), beside the period's end; stepping on, the next payday's.
  { name: 'Finances: the pay period says checking on payday, once its own payments are out', screen: 'finances', run: async (page) => {
    const want = (day) => page.evaluate((d) => '$' + window.__MOCK.finances.days.find((x) => x.date === d).balance.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 }), day);
    const said = () => page.textContent('.fx-paycheck .fx-onpayday', { timeout: 5000 }).then((t) => t.replace(/\s+/g, ' ').trim());
    // This paycheck on Paychecks (redesign-loop R3) follows the period the Dashboard's bar picked.
    await finCardPage(page, '.fx-paycheck');
    if ((await said()) !== `On payday, Nov 6, once its own payments are out: ${await want('2026-11-06')}`) throw new Error(await said());
    await finTab(page, 'Dashboard');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await finCardPage(page, '.fx-paycheck');
    await page.waitForFunction(() => document.querySelector('.fx-paycheck .fx-onpayday')?.textContent.includes('Nov 20'), null, { timeout: 5000 });
    if ((await said()) !== `On payday, Nov 20, once its own payments are out: ${await want('2026-11-20')}`) throw new Error(await said());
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
  // A day's cells are the whole of its button: the platform's own table padding once inset every day in its cell.
  { name: 'Finances: a calendar day fills its cell', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    const gap = await page.$eval('.fx-month button[data-day="2026-10-30"]', (b) => { const c = b.parentElement.getBoundingClientRect(), r = b.getBoundingClientRect(); return Math.max(Math.abs(c.top - r.top), Math.abs(c.left - r.left), Math.abs(c.width - r.width)); });
    if (gap > 1) throw new Error(`the day is ${gap}px inside its cell`);
  } },
  // A bill charged to a card moves no checking money, yet shows on its day, on its card and with the card's due day, apart
  // from checking: its mark in the cell, a row in the day's card, and read out; on the phone, in the day's list.
  ...[[false, 'Finances: a card’s charge shows on its day, on its card'], [true, 'The phone: a card’s charge shows in the day’s list']].map(([phone, name]) => ({ name, screen: 'finances', ...(phone ? { phone: ['companion', 'finances'] } : {}),
    mock: { finances: { ...finances, ...(phone ? { readOnly: true } : {}), days: finances.days.map((d) => (d.date === '2026-11-12' ? { ...d, charges: [{ payment: 'spotify', amount: -11.99, card: 'visa', due: '2026-11-21' }] } : d)) } }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    if (phone) {
      await page.waitForSelector('.fx-weeks .fx-weekday:has(h3:has-text("Nov 12")) li:has-text("Spotify"):has-text("On Chase Freedom, due Nov 21")', { timeout: 5000 });
      return;
    }
    await page.waitForSelector('.fx-month button[data-day="2026-11-12"] .fx-daymarks > *:nth-child(2)', { timeout: 5000 });
    const label = await page.textContent('.fx-month button[data-day="2026-11-12"] .fx-hidden');
    if (!label.includes('Spotify $11.99 on Chase Freedom, due Nov 21')) throw new Error(`Nov 12 reads out as: ${label}`);
    await page.click('.fx-month button[data-day="2026-11-12"]');
    await page.waitForSelector('.fx-dayone li:has-text("Spotify"):has-text("On Chase Freedom, due Nov 21"):has-text("$11.99")', { timeout: 5000 });
    if (await page.$('.fx-dayone li:has-text("Spotify") .fx-out, .fx-dayone li:has-text("Spotify") .fx-in')) throw new Error('a charge reads as checking money');
  } })),
  { name: 'The phone, the calendar is a list of the days something happens', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector('.fx-weeks .fx-weekday.fx-low h3:has-text("Nov 1")', { timeout: 5000 });
    await page.waitForSelector('.fx-weeks .fx-weekday:has-text("Veterans Day")', { timeout: 5000 });
    await page.waitForSelector('.fx-weeks .fx-weekday:has(h3:has-text("Nov 6")) li:has-text("Alex\'s paycheck")', { timeout: 5000 });
    if (await page.isVisible('.fx-month')) throw new Error('the month grid shows on a phone');
    if (await page.$('.fx-weeks li button')) throw new Error('a phone allowed only to look can open a payment');
  } },
  // The phone's Dashboard opens with the next two weeks of bills (a card's charge on its card, not counted as checking
  // money; savings and paychecks left out), then the goals, short, with See all; the computer's Dashboard is as it was.
  ...[[true, 'The phone: Finances opens with the bills coming up and the goals'], [false, 'Finances: the computer’s Dashboard has Coming up, as the picture']].map(([phone, name]) => ({ name, screen: 'finances', ...(phone ? { phone: ['companion', 'finances'] } : {}),
    mock: { finances: { ...finances, days: finances.days.map((d) => (d.date === '2026-11-05' ? { ...d, charges: [{ payment: 'spotify', amount: -11.99, card: 'visa', due: '2026-11-21' }] } : d)) } }, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    if (!phone) {
      await page.waitForSelector('#finances .fx-board > .fx-comingup', { timeout: 5000 });
      if (await page.$('#finances .fx-board > .fx-goals')) throw new Error('the goals show on the computer’s Dashboard');
      return;
    }
    const first = await page.evaluate(() => [...document.querySelectorAll('#finances .fx-board > .card')].slice(0, 2).map((e) => e.querySelector('h2')?.textContent));
    if (first.join() !== 'Coming up,Goals') throw new Error('the Dashboard opens with ' + first.join(', '));
    // A paycheck is a line of its own (its person's initial leading), before the first bill after its day; the rest are bills.
    // A day's spaces are non-breaking (F14: kept on one line); read as plain spaces.
    const all = await page.$$eval('.fx-comingup li', (ls) => ls.map((l) => ({ pay: !!l.querySelector('.fwhos'), text: l.textContent.replace(/\u00a0/g, ' ') })));
    const at = all.findIndex((r) => r.pay);
    if (at < 0 || !all[at].text.includes("Alex's paycheck") || !all[at].text.includes('In 7 days, Fri, Nov 6') || !all[at].text.includes('+$2,150.00')
      || !all[at - 1].text.includes('Thu, Nov 5') || !all[at + 1].text.includes('Sat, Nov 7')) throw new Error('the paycheck is not between Nov 5 and Nov 7: ' + all.map((r) => r.text).join(' | '));
    if (!(await page.textContent('.fx-comingup .fx-beforepay')).includes("$2,104.49 of it before Alex's paycheck on Nov 6")) throw new Error('before payday reads ' + await page.textContent('.fx-comingup .fx-beforepay'));
    const rows = all.filter((r) => !r.pay).map((r) => r.text);
    if (!rows.some((r) => r.includes('Mortgage') && r.includes('In 2 days, Sun, Nov 1') && r.includes('$1,845.00'))) throw new Error('no Mortgage in 2 days: ' + rows.join(' | '));
    if (!rows[0].includes('Tomorrow, Sat, Oct 31')) throw new Error('the first is not tomorrow’s: ' + rows[0]);
    if (!rows.some((r) => r.includes('Spotify') && r.includes('on Chase Freedom, due Nov 21') && r.includes('$11.99'))) throw new Error('the card’s charge is not on its card: ' + rows.join(' | '));
    if (rows.some((r) => /Savings|paycheck/.test(r))) throw new Error('savings or a paycheck is listed as a bill');
    if (rows.some((r) => r.includes('Nov 13'))) throw new Error('a bill past the two weeks is listed');
    // The charge is paid with the card, so the total out of checking is the other bills'.
    const stat = await page.textContent('.fx-comingup .fx-stat');
    if (!stat.includes('$2,958.64') || !stat.includes('1 charge on cards')) throw new Error('the total reads ' + stat);
    if (await page.$('.fx-board > .fx-goals .fx-whatif, .fx-board > .fx-goals .fx-goalsshort, .fx-board > .fx-goals button:text-is("Add a goal")')) throw new Error('the Dashboard’s goals ask What if, or add');
    if (!(await page.textContent('.fx-goals li:has-text("Emergency fund")')).includes('$90.16 a paycheck, by Jun 30, 2028')) throw new Error('the goal does not say what it needs a paycheck');
    await page.click('.fx-goals button.fx-icon[aria-label="Open Goals"]');
    await page.waitForSelector('.fx-whatif', { timeout: 3000 });
    await finTab(page, 'Dashboard');
    await page.click('.fx-comingup button:text-is("Calendar")');
    await page.waitForSelector('.fx-calendar', { timeout: 3000 });
  } })),
  // Nothing due in two weeks, and no goals: it says so, and draws no empty Goals.
  { name: 'The phone: Coming up with nothing due', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, goals: [], days: finances.days.map((d) => ({ ...d, events: (d.events || []).filter((e) => e.people?.length), charges: [] })) } }, run: async (page) => {
    await page.waitForSelector('.fx-comingup:has-text("Nothing due in the next 14 days.")', { timeout: 5000 });
    if (await page.$('#finances .fx-board > .fx-goals')) throw new Error('an empty Goals shows on the Dashboard');
  } },
  // The homelab's own bills show their logos from their names, as typed.
  { name: 'Finances: the homelab\'s bills show their logos', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, ...['Plex Pass', 'Tailscale', 'Cloudflare', 'Hetzner', 'DigitalOcean', 'AWS', 'Namecheap', 'Porkbun', 'Bitwarden', 'Mullvad', 'GitHub Copilot', 'Docker Hub', 'Synology C2', 'Twitch Turbo', 'Discord Nitro'].map((name, i) => ({ id: 'hl' + i, name, amount: 5, kind: 'subscriptions', schedule: { every: 'month', start: '2026-01-02' } }))] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const name of ['Plex Pass', 'Tailscale', 'Cloudflare', 'Hetzner', 'DigitalOcean', 'AWS', 'Namecheap', 'Porkbun', 'Bitwarden', 'Mullvad', 'GitHub Copilot', 'Docker Hub', 'Synology C2', 'Twitch Turbo', 'Discord Nitro']) {
      if (!(await page.$(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark.logo`))) throw new Error(`${name} has no logo`);
    }
  } },
  // Subscriptions: each a month and a year, dearest first; what renews in a week and a month; yearly against monthly; each one's due day.
  { name: 'Finances: subscriptions, what they cost and when each renews', screen: 'finances', mock: { finances: { ...finances, last: { ...finances.last, spotify: '2026-10-29' } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")');
    // Netflix $15.49, Peloton $44, AMC $29.95, and Spotify $11.99 a month; Claude Pro $200 a year.
    for (const [stat, want] of [['A month', '$118'], ['A year', '$1,417'], ['Renewing in 7 days', '$59'], ['In 30 days', '$101']]) {
      const text = (await page.textContent(`.fx-subs .fx-stat:has(.fx-caption:has-text("${stat}"))`, { timeout: 5000 })).replace(/\s+/g, ' ');
      if (!text.includes(want)) throw new Error(`${stat}: ${text}`);
    }
    await page.waitForSelector('.fx-subsplit:has-text("Paid yearly: 1 subscription, $200 a year. Paid more often: 4, $1,217 a year.")', { timeout: 5000 });
    const names = await page.$$eval('.fx-subs .fx-rows > li', (lis) => lis.map((li) => li.querySelector('.grow > strong')?.textContent));
    if (names.join() !== 'Peloton,AMC A-List,Claude Pro,Netflix,Spotify') throw new Error(`in order: ${names}`);
    for (const [name, due] of [['Netflix', 'In 4 days'], ['Claude Pro', 'Oct 23, 2027'], ['Spotify', 'Just paid']]) await page.waitForSelector(`.fx-subs li:has-text("${name}") .fx-due:has-text("${due}")`, { timeout: 5000 });
    await page.waitForSelector('.fx-subs li:has-text("Claude Pro"):has-text("$17 a month")', { timeout: 5000 });
    await page.click('.fx-subs li:has-text("Peloton") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Peloton")', { timeout: 5000 });
  } },
  // A subscription's type: suggested from its logo or name, picked by hand, kept; its glyph with no brand; the year by type.
  { name: 'Finances: a subscription\'s type is suggested, can be picked, and sums by type', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'quest', name: 'Questlog', amount: 4, kind: 'subscriptions', type: 'gaming', schedule: { every: 'month', start: '2026-01-02' } }] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    if ((await page.getAttribute('.fx-payments li:has(.grow > strong:text-is("Questlog")) .fmark.icon', 'data-icon', { timeout: 5000 })) !== 'gaming') throw new Error('a gaming subscription with no brand does not show the gaming glyph');
    await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")');
    // Netflix, AMC, and Spotify are streaming ($689 a year), Peloton fitness ($528), Claude software ($200), Questlog gaming ($48).
    for (const [type, year] of [['Streaming and music', '$689'], ['Fitness', '$528'], ['Software and apps', '$200'], ['Gaming', '$48']]) await page.waitForSelector(`.fx-subtypes li:has-text("${type}"):has-text("${year}")`, { timeout: 5000 });
    await page.waitForSelector('.fx-subs li:has-text("Claude Pro"):has-text("Software and apps · Yearly")', { timeout: 5000 });
    await finAdd(page, 'Add a payment');
    await page.selectOption('#finSheet label:has-text("Category") select', 'subscriptions');
    await page.fill('#finSheet label:has-text("Name") input', 'Hetzner Cloud');
    await page.waitForSelector('#finSheet label:has-text("Type") option[value=""]:text-is("Cloud and homelab (from its logo)")', { state: 'attached', timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Local news');
    await page.waitForSelector('#finSheet label:has-text("Type") option[value=""]:text-is("News and reading (from its name)")', { state: 'attached', timeout: 5000 });
    await page.selectOption('#finSheet label:has-text("Type") select', 'gaming');
    await page.fill('#finSheet label:has-text("Amount") input', '7');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.payments);
    if (saved?.find((x) => x.name === 'Local news')?.type !== 'gaming') throw new Error(`saved ${JSON.stringify(saved?.find((x) => x.name === 'Local news'))}`);
    if (saved.find((x) => x.id === 'netflix').type !== undefined) throw new Error('a subscription never given a type was saved with one');
  } },
  // One pay period card: whose paycheck and its days, each account after its bills with money in lit, ‹ › and Today;
  // the grid of every account by paycheck is Net worth's, not the dashboard's.
  { name: 'Finances: one pay period card steps through the paychecks, its accounts side by side', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finPeriod:has(h2:text-is("Alex\'s paycheck")):has(.fx-dates:text-matches("^Fri, Nov 6 "))', { timeout: 5000 });
    if (await page.$('#finRoot .finpost, .fx-flow .fx-barcol')) throw new Error('the dashboard still has the grid or the paycheck bars');
    // This paycheck, on Paychecks (redesign-loop R3), follows the bar.
    await finCardPage(page, '.fx-paycheck');
    // The paycheck's row (a person) and its payments' rows (logos) start their titles at one place.
    const lefts = await page.$$eval('.fx-paycheck .fx-rows > li .grow', (gs) => [...new Set(gs.map((g) => Math.round(g.getBoundingClientRect().left)))]);
    if (lefts.length !== 1) throw new Error(`titles start at ${lefts}`);
    await page.waitForSelector('.fx-paycheck .fx-dates:text-is("Nov 6 – Nov 19")', { timeout: 5000 });
    const tile = (name) => `.fx-acctrow li:has(.fx-acctname:has-text("${name}"))`;
    await page.waitForSelector(`${tile('Chase Checking')}:not(.fx-gets) .fx-amount:text-is("$739.77")`, { timeout: 5000 });
    // Alex's Nov 6 check puts $200 into savings and $183 into the 401(k); the Roth gets nothing until the 27th.
    await page.waitForSelector(`${tile('BofA Savings')}.fx-gets .fx-gotin:text-is("$200 in")`, { timeout: 5000 });
    await page.waitForSelector(`${tile('Fidelity 401(k)')}.fx-gets .fx-gotin:text-is("$183 in")`, { timeout: 5000 });
    await page.waitForSelector(`${tile('Roth IRA')}:not(.fx-gets)`, { timeout: 5000 });
    await page.waitForSelector(`${tile('Cards')}`, { timeout: 5000 });
    if (await page.$(`${tile('Mortgage')}, ${tile('Home')}`)) throw new Error('a loan or the home is in the row');
    await finTab(page, 'Dashboard');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await page.waitForSelector('#finPeriod:has(h2:text-is("Jordan\'s paycheck")):has(.fx-dates:text-matches("^Wed, Nov 25 "))', { timeout: 5000 });
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector(`${tile('Roth IRA')}.fx-gets .fx-gotin:text-is("$250 in")`, { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('#finPeriod:has(h2:text-is("Now")):has(.fx-dates:text-matches("Thu, Nov 5, from today$"))', { timeout: 5000 });
    // Before now are the paychecks that happened (View.before): ‹ steps back into them.
    if (await page.isDisabled('#finPeriod button[aria-label="The pay period before"]')) throw new Error('no period before now can be picked');
    await finTab(page, 'Accounts');
    await page.waitForSelector('.finpost tbody tr:has(th:has-text("Roth IRA"))', { timeout: 5000 });
  } },
  // Cards paid off in full with each paycheck: each payday into checking pays each card's whole balance (today's on Nov 6,
  // then what went on it since), post-pay checking counts it, and a month's spending counts the cards once.
  { name: 'Finances: cards paid off with each paycheck', screen: 'finances', mock: { finances: paidCards }, run: async (page) => {
    await page.waitForSelector('.fx-lead .card-figurevalue:has-text("−$584")', { timeout: 5000 });
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-paycheck li:has-text("Chase Freedom"):has-text("Nov 6 · Cards"):has-text("−$1,324.65")', { timeout: 5000 });
    await page.waitForSelector('.fx-paycheck li:has-text("Amex Gold"):has-text("−$386.20")', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-paycheck li:has-text("Chase Freedom"):has-text("−$450.00")', { timeout: 5000 });
    await finTab(page, 'Dashboard');
    // Alex's 26 checks a year and Jordan's 12 into checking: $600 of card spending each, $1,900 a month, not the $1,200 of card
    // payments. A typical month is said on the Dashboard's Cash flow (F12: not on Recurring too).
    const spent = (await page.textContent('.fx-dash .fx-flow', { timeout: 5000 })).replace(/\s+/g, '');
    if (!spent.includes('Spending$5,965')) throw new Error(`Spent: ${spent}`);
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has-text("Chase Freedom"):has-text("With each paycheck · the card\'s balance")', { timeout: 5000 });
    await page.click('.fx-payments li:has-text("Chase Freedom") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Chase Freedom")', { timeout: 5000 });
    if (!(await page.isChecked('#finSheet label:has-text("I pay it off in full with each paycheck") input'))) throw new Error('the card is not paid off with each paycheck');
    if ((await page.inputValue('#finSheet label:has-text("Spending on it between paychecks") input')) !== '450') throw new Error('its spending is not 450');
  } },
  { name: 'Finances: a card paid off by a payment cannot be paid off with each paycheck too', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '.fx-owelist li:has-text("Chase Freedom") button');
    await page.check('#finSheet label:has-text("I pay it off in full with each paycheck") input');
    await page.fill('#finSheet label:has-text("Spending on it between paychecks") input', '450');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("“Chase Freedom” pays it off already")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('saved a card paid off twice');
  } },
  // A box ticked by a real click stays ticked: the form drawn again between its input and change events once undid it.
  { name: 'Finances: a box ticked with the mouse stays ticked and is saved', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Electric');
    await page.fill('#finSheet label:has-text("Amount") input', '140');
    await page.click('#finSheet label:has-text("The amount changes each time") input');
    if (!(await page.isChecked('#finSheet label:has-text("The amount changes each time") input'))) throw new Error('the box did not stay ticked');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.payments.at(-1));
    if (!saved?.estimate) throw new Error(`saved ${JSON.stringify(saved)}`);
  } },
  // Saving with each paycheck, whoever is paid; savings and the Roth show today's balance and the one after the paycheck that pays them.
  { name: 'Finances: saving with each paycheck, and the accounts it goes into today and after', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Savings")) .fx-kept:text-is("BofA Savings: $6,500.00 today, $6,712.22 after Nov 19")', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Roth IRA")) .fx-kept:text-is("Roth IRA: $14,600.00 today, $14,850.00 after Dec 3")', { timeout: 5000 });
    if (await page.$('.fx-payments li:has(.grow > strong:text-is("Netflix")) .fx-kept')) throw new Error('a bill shows an account it goes into');
    await finAdd(page, 'Add a payment');
    await page.fill('#finSheet label:has-text("Name") input', 'Emergency fund');
    await page.fill('#finSheet label:has-text("Amount") input', '500');
    await page.selectOption('#finSheet label:has-text("Category") select', 'savings');
    await page.selectOption('#finSheet label:has-text("How often") select', { label: 'With each paycheck, whoever is paid' });
    await page.selectOption('#finSheet label:has-text("Goes into") select', { label: 'BofA Savings' });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.payments.at(-1));
    if (saved?.schedule.every !== 'paycheck' || saved.schedule.person || saved.to !== 'sav') throw new Error(`saved ${JSON.stringify(saved)}`);
  } },
  // An account's logo comes from its name as it is typed, a car's from its model, until one is picked; None picked by hand stays.
  { name: 'Finances: an account picks its logo from its name, a car from its model', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'cx5', name: '2021 CX-5', kind: 'car', balance: 21000 }, { id: 'fund', name: 'Model 3 fund', kind: 'savings', balance: 900 }] } } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-ownlist li:has-text("2021 CX-5") .fmark.logo', { timeout: 5000 });
    if (await page.$('.fx-ownlist li:has-text("Model 3 fund") .fmark.logo')) throw new Error('a savings account took a car make from a model name');
    const picked = () => page.textContent('#finSheet .brandgrid button[aria-checked=true] > span:not(.fmark)');
    for (const [kind, name, want] of [['Checking', 'Chase Checking', 'Chase'], ['Credit card', 'Amex Platinum', 'American Express'], ['Retirement', 'Fidelity 401(k)', 'Fidelity'], ['Savings', 'BofA Savings', 'Bank of America'], ['Car', 'Ford F-150', 'Ford'], ['Car', 'My CX-5', 'Mazda']]) {
      await finAdd(page, 'Add an account');
      await page.click(`#finSheet button.kindrow:has(strong:text-is("${kind}"))`);
      await page.fill('#finSheet label:has-text("Name") input', name);
      if ((await picked()).trim() !== want) throw new Error(`${name} picked ${await picked()}, not ${want}`);
      await page.click('#finSheet button:text-is("Cancel")');
      if (await page.isVisible('#finSheet')) await page.click('#finSheet button:text-is("Cancel")');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    }
    // None by hand stays None while the name goes on being typed, and is kept.
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet label:has-text("Name") input', 'Chase');
    await page.click('#finSheet .brandgrid button:has-text("Another bank")');
    await page.fill('#finSheet label:has-text("Name") input', 'Chase joint checking');
    if ((await picked()).trim() !== 'Another bank') throw new Error(`None picked by hand became ${await picked()}`);
    await page.fill('#finSheet label:has-text("Balance") input', '10');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (saved?.institution !== 'none') throw new Error(`saved ${JSON.stringify(saved)}`);
  } },
  // More institutions: a mark from simple-icons, or initials on the brand's colour where it has none (Fidelity, GEICO);
  // a brand that is an everyday word is read only from a name that is the brand ("Delta Dental" is no airline).
  { name: 'Finances: more institutions, initials where there is no mark, and no airline in Delta Dental', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, ...['GEICO', 'State Farm', 'Steam', 'Delta Dental', 'Farmers market', 'Rocket Mortgage', 'Spectrum internet', 'Box plan'].map((name, i) => ({ id: 'more' + i, name, amount: 5, kind: 'other', schedule: { every: 'month', start: '2026-01-02' } }))] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const mark = (name) => `.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark`;
    for (const [name, sel] of [['GEICO', '.logo.mono'], ['State Farm', '.logo.mono.two'], ['Steam', '.logo:not(.mono)'], ['Rocket Mortgage', '.logo.mono'], ['Spectrum internet', '.logo:not(.mono)'], ['Box plan', '.logo']]) {
      if (!(await page.$(mark(name) + sel))) throw new Error(`${name} has no ${sel}`);
    }
    for (const name of ['Delta Dental', 'Farmers market']) if (await page.$(mark(name) + '.logo')) throw new Error(`${name} took a brand's logo`);
    // Fidelity's is its initial on its green, not a picture.
    await finTab(page, 'Net worth');
    if ((await page.textContent('.fx-ownlist li:has-text("Fidelity 401(k)") .fmark.logo.mono')).trim() !== 'F') throw new Error('Fidelity is not its initial');
    if (await page.$('#finRoot .fmark.art')) throw new Error('a logo is still a picture');
  } },
  // Your own image for a brand: picked from a file, made small on this device, kept in the plan, and drawn
  // everywhere the brand is; one for a payment with no brand goes by its name; Remove takes it out.
  { name: 'Finances: your own image for a logo, kept and shown wherever the brand is', screen: 'finances', run: async (page) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAEklEQVR4nGM4IafxHx9mGBkKAJwVg0EdiZhbAAAAAElFTkSuQmCC', 'base64');
    await finTab(page, 'Net worth', { timeout: 5000 });
    await acctForm(page, '.fx-ownlist li:has-text("Chase Checking") button');
    await page.click('#finSheet .ownlogo button:text-is("Use your own image for Chase")');
    await page.setInputFiles('#finSheet .ownlogo input[type=file]', { name: 'chase.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet .formhead .fmark.own img', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.logos);
    if (!/^data:image\/png;base64,/.test(saved?.chase || '')) throw new Error(`saved ${JSON.stringify(saved)?.slice(0, 80)}`);
    // A payment with no brand keeps one by its name.
    await finTab(page, 'Recurring');
    await page.click('.fx-payments li:has(.grow > strong:text-is("HOA")) button');
    await page.click('#finSheet .ownlogo button:text-is("Use your own image for HOA")');
    await page.setInputFiles('#finSheet .ownlogo input[type=file]', { name: 'hoa.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet .formhead .fmark.own img', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const hoa = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos);
    if (!hoa?.['name:hoa'] || !hoa.chase) throw new Error(`saved ${Object.keys(hoa || {})}`);
  } },
  { name: 'Finances: a brand\'s own image shows on every row of it, and Remove takes it out', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, logos: { chase: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAEklEQVR4nGM4IafxHx9mGBkKAJwVg0EdiZhbAAAAAElFTkSuQmCC' } } } }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-acctrow li:has(.fx-acctname:has-text("Chase Checking")) .fmark.own img', { timeout: 5000 });
    if (await page.$('.fx-acctrow li:has(.fx-acctname:has-text("BofA Savings")) .fmark.own')) throw new Error('another brand took the image');
    // The Chase Freedom card's payment is Chase's too.
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Chase Freedom")) .fmark.own img', { timeout: 5000 });
    await finTab(page, 'Net worth');
    await acctForm(page, '.fx-owelist li:has-text("Chase Freedom") button');
    await page.click('#finSheet .ownlogo button:text-is("Remove your image")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]);
    if (saved?.logos?.chase) throw new Error('the image is still kept');
  } },
  // The logo test sheet: a row for every logo, and rows with none. Each mark is the same size and its drawing
  // centred in it, initials fit their tile, and every row's title starts at the same place.
  ...[[1280, 'desktop'], [390, 'phone']].map(([w, label]) => ({ name: `Finances: every logo on one sheet, the same size, centred, and lined up (${label})`, screen: 'finances', phone: w < 500 ? ['companion', 'finances'] : undefined, mock: { finances: logoSheet }, run: async (page) => {
    await page.setViewportSize({ width: w, height: 900 });
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Questlog"))', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const out = [];
      const rows = [...document.querySelectorAll('.fx-payments .fx-rows > li')];
      const lefts = new Set();
      for (const li of rows) {
        const name = li.querySelector('.grow > strong')?.textContent;
        const m = li.querySelector('.fmark');
        if (!m) { out.push(`${name}: no mark`); continue; }
        const r = m.getBoundingClientRect();
        if (Math.round(r.width) !== 32 || Math.round(r.height) !== 32) out.push(`${name}: ${r.width}×${r.height}`);
        const inner = m.querySelector('svg, img') || m;
        const ir = inner === m ? (() => { const g = document.createRange(); g.selectNodeContents(m); return g.getBoundingClientRect(); })() : inner.getBoundingClientRect();
        const dx = Math.abs(ir.left + ir.width / 2 - (r.left + r.width / 2)), dy = Math.abs(ir.top + ir.height / 2 - (r.top + r.height / 2));
        if (dx > 1.5 || dy > 2) out.push(`${name}: off centre by ${dx.toFixed(1)}, ${dy.toFixed(1)}`);
        if (m.classList.contains('mono') && (m.scrollWidth > m.clientWidth || ir.width > r.width - 4)) out.push(`${name}: its initials do not fit (${ir.width.toFixed(1)}px)`);
        if (m.classList.contains('mono') && parseFloat(getComputedStyle(m).fontSize) < 10) out.push(`${name}: initials at ${getComputedStyle(m).fontSize}`);
        lefts.add(Math.round(li.querySelector('.grow').getBoundingClientRect().left));
      }
      if (lefts.size > 1) out.push(`titles start at ${[...lefts].join(', ')}`);
      return [rows.length, out];
    });
    if (bad[0] < 290) throw new Error(`the sheet has ${bad[0]} rows`);
    if (bad[1].length) throw new Error(bad[1].slice(0, 6).join('; ') + (bad[1].length > 6 ? `; and ${bad[1].length - 6} more` : ''));
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      const scheme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
      await page.locator('.fx-payments').screenshot({ path: join(process.env.SMOKE_SHOTS, `logo-sheet-${label}-${scheme}.png`) });
    }
  } })),
  // A brokerage, a Roth IRA, and a 401(k) are one group, Investments; the home and car are Home & Car.
  { name: 'Finances: Investments holds the brokerage, the IRA, and the 401(k)', screen: 'finances', run: async (page) => {
    const groups = await page.$$eval('#finNav .fx-balance', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (!groups.some((g) => g.includes('Investments') && g.includes('$61.3k')) || groups.some((g) => g.includes('Retirement'))) throw new Error(`the groups: ${groups}`);
    if (!groups.some((g) => g.includes('Home & Car'))) throw new Error(`the groups: ${groups}`);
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
  { name: 'With amounts hidden, a balance’s hover hides them too', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, hideAmounts: true } } }, run: async (page) => {
    const cash = '#finNav .fx-balance:has-text("Cash")';
    await page.waitForSelector(cash, { state: 'visible', timeout: 5000 });
    await page.hover(cash);
    const id = await page.$eval(cash, (b) => b.getAttribute('aria-describedby'));
    await page.waitForSelector(`#${id}`, { state: 'visible', timeout: 3000 });
    const shown = await page.$$eval(`#${id} .fx-amount`, (a) => a.map((e) => [e.classList.contains('fx-masked'), e.textContent]));
    if (!shown.length || shown.some(([m, t]) => !m || /\d/.test(t))) throw new Error('amounts show: ' + JSON.stringify(shown));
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
    const listed = await page.$$eval('#finRoot .fx-ownlist li strong', (s) => s.map((e) => e.textContent.trim()));
    if (listed.some((n) => /Robinhood|Roth|Fidelity|Home/.test(n)) || !listed.includes('Chase Checking')) throw new Error(`listed: ${listed}`);
    if (await page.isVisible('#finRoot .fx-owelist')) throw new Error('What you owe shows for Cash');
    await card.locator('button:text-is("Show everything")').click();
    await card.waitFor({ state: 'detached', timeout: 2000 });
    if (!(await page.$$eval('#finRoot .fx-ownlist li strong', (s) => s.map((e) => e.textContent))).some((n) => /Robinhood/.test(n))) throw new Error('Show everything left the list narrowed');
    await page.click('#finNav .fx-balance:has-text("Loans")');
    await page.waitForSelector('#finRoot .fx-groupcard h2:has-text("Loans")', { timeout: 3000 });
    if (await page.isVisible('#finRoot .fx-ownlist')) throw new Error('What you own shows for Loans');
    await finTab(page, 'Dashboard');
    await finTab(page, 'Net worth');
    if (await page.isVisible('#finRoot .fx-groupcard')) throw new Error('another view did not forget the group');
  } },
  // Collectibles: a tile of their own in the pay period card, a group in the sidebar, and in net worth.
  { name: 'Finances: collectibles in the pay period card, the sidebar, and net worth', screen: 'finances', mock: { finances: collected }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-acctrow li:has(.fx-acctname:has-text("Collectibles")) .fx-amount:text-is("$2,400.00")', { timeout: 5000 });
    const side = await page.$$eval('#finNav .fx-balance', (bs) => bs.map((b) => b.textContent.replace(/\s+/g, ' ').trim()));
    if (!side.some((t) => t.includes('Collectibles') && t.includes('$2.40k'))) throw new Error(`the sidebar: ${side}`);
    // $198,461.55 before them, and $2,400 of cards.
    if (!(await page.textContent('#finNav')).includes('$200.9k')) throw new Error(`net worth: ${await page.textContent('#finNav')}`);
  } },
  // Renewing soon: the subscriptions due in the next week, soonest first, and what they come to; See all opens
  // Recurring's Subscriptions; with none due it is not drawn.
  { name: 'Finances: Renewing soon says which subscriptions renew this week', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-renewing');
    await page.waitForSelector('.fx-renewing .fx-figure:has-text("$59.49")', { timeout: 5000 });
    const rows = await page.$$eval('.fx-renewing .fx-rows > li', (ls) => ls.map((l) => `${l.querySelector('.grow > strong').textContent} ${l.querySelector('.fx-due').textContent}`));
    if (rows.join() !== 'Netflix In 4 days,Peloton In 6 days') throw new Error(`renewing: ${rows}`);
    await page.click('.fx-renewing button.fx-icon[aria-label="Open Recurring\'s subscriptions"]');
    await page.waitForSelector('#finRoot .fx-payments .seg button[aria-checked=true]:has-text("Subscriptions")', { timeout: 5000 });
    await page.waitForSelector('.fx-subs', { timeout: 5000 });
    // Back on the Dashboard and to Recurring by its tab, it opens on All again.
    await finTab(page, 'Dashboard');
    await finTab(page, 'Recurring');
    await page.waitForSelector('#finRoot .fx-payments .seg button[aria-checked=true]:has-text("All")', { timeout: 5000 });
  } },
  { name: 'Finances: with nothing renewing this week, no Renewing soon', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: finances.plan.payments.filter((x) => x.kind !== 'subscriptions') } } }, run: async (page) => {
    // Renewing soon lives on Recurring on the computer (redesign-loop R3), on the Dashboard on the phone.
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    if (await page.locator('#finMenu .finmenu').isVisible()) { await finTab(page, 'Recurring'); await page.waitForSelector('.fx-payments', { timeout: 5000 }); }
    if (await page.$('.fx-renewing')) throw new Error('Renewing soon with nothing renewing');
  } },
  // The logo picker as the name is typed: the logo it picks comes into view, and a new payment's category follows the
  // logo (Netflix a subscription, Toyota the car, Verizon a utility) until one is picked by hand.
  { name: 'Finances: typing a payee picks its logo in view, and its category', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    const category = () => page.inputValue('#finSheet label:has-text("Category") select');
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
  // a category; a month; in or out; the total of what shows; Show all clears them.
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
    if ((await names()) !== 'Claude Pro') throw new Error(`subscriptions out: ${await names()}`);
    await page.fill('.fx-txsearch', 'nothing like this');
    await page.waitForSelector('.fx-transactions :text("None match")', { timeout: 5000 });
    await page.click('.fx-txfilters button:text-is("Show all")');
    if ((await names()).split(',').length !== 7) throw new Error(`Show all: ${await names()}`);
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
  { name: 'Finances: a tag picked in Transactions and in Reports', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Shell") .fx-tag:text-is("road trip")', { timeout: 5000 });
    await page.selectOption('.fx-txfilters select[aria-label="Tag"]', 'road trip');
    const names = await page.$$eval('.fx-txday li .grow > strong', (ss) => ss.map((s) => s.textContent).join());
    if (names !== 'Shell') throw new Error(`road trip: ${names}`);
    await page.waitForSelector('.fx-transactions h2:text-is("1 transaction of 7")', { timeout: 5000 });
    await page.click('.fx-txfilters button:text-is("Show all")');
    if ((await page.inputValue('.fx-txfilters select[aria-label="Tag"]')) !== '') throw new Error('Show all kept the tag');
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-bytag li:has-text("road trip"):has-text("1 transaction"):has-text("$48.20")', { timeout: 5000 });
    await page.click('.fx-bytag li:has-text("road trip") button');
    await page.waitForSelector('.fx-reportsum h2:text-is("Reports, tagged road trip")', { timeout: 5000 });
    const out = (await page.textContent('.fx-reportsum .fx-stat:has(.fx-caption:has-text("Money out"))')).replace(/\s+/g, '');
    if (!out.includes('$48')) throw new Error(`money out, tagged: ${out}`);
    if (await page.$('.fx-bytag')) throw new Error('By tag shown with a tag picked');
    await page.selectOption('.fx-reportsum select[aria-label="Tag"]', '');
    await page.waitForSelector('.fx-reportsum h2:text-is("Reports")', { timeout: 5000 });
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
    // In the ▾ beside the main action (Finances' top bar, redesign-loop R2).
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
  // Finances' top bar on each system (redesign-loop R2): the main action, its ▾, the eye and the customise button sit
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
  // Paid, from the ledger: a planned payment a transaction paid says so on its row, and by how much it differed.
  { name: 'Finances: Recurring says what the ledger paid, and by how much it differed', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const [name, said] of [['Verizon', 'Paid Oct 22'], ['Claude Pro', 'Paid Oct 23'], ['Roth IRA', 'Paid Oct 27']]) await page.waitForSelector(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fx-paidline:text-is("${said}")`, { timeout: 5000 });
    if (await page.$('.fx-payments li:has(.grow > strong:text-is("Netflix")) .fx-paidline')) throw new Error('Netflix says paid with nothing in the ledger for it');
  } },
  { name: 'Finances: a payment paid late and for more says both', screen: 'finances', mock: { finances: { ...finances, paid: [{ payment: 'phones', due: '2026-10-22', date: '2026-10-24', amount: 110, planned: 95, transaction: 't1' }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Verizon")) .fx-paidline:has-text("Paid Oct 24, for Oct 22: $110.00, $15.00 more than planned")', { timeout: 5000 });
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
    await page.waitForSelector('#finCategories option[value="Eating out"]', { state: 'attached', timeout: 5000 });
    // Typed by hand, the category stays when the payee changes.
    await page.fill('#finSheet label:has-text("Category") input', 'Gifts and giving');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Shell');
    if ((await page.inputValue('#finSheet label:has-text("Category") input')) !== 'Gifts and giving') throw new Error('a category typed by hand changed with the payee');
  } },
  // The categories: renamed on every transaction, deleted into its group, each name once.
  { name: 'Finances: categories renamed and deleted, the transactions following', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Categories")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Categories")', { timeout: 5000 });
    const row = (name) => `#finSheet .catlist li[data-was="${name}"]`;
    await page.fill(`${row('Groceries')} input[aria-label="Name"]`, 'Food shopping');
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
    await page.click('#finSheet button[aria-label="Remove budget 2"]');
    await page.click('#finSheet button:text-is("Add a budget")');
    await page.selectOption('#finSheet select[aria-label="Budget 3 category"]', 'Food');
    await page.fill('#finSheet input[aria-label="Budget 3 amount"]', '50');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Food has two budgets")', { timeout: 5000 });
    await page.selectOption('#finSheet select[aria-label="Budget 3 category"]', 'Utilities');
    await page.selectOption('#finSheet select[aria-label="Budget 3 per"]', 'paycheck');
    await page.click('#finSheet .budgetlist li:nth-child(3) .fcheckbox input');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const b = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.budgets);
    // Ticked today, it rolls over from today's pay period on (F13): the day it was turned on is kept.
    if (JSON.stringify(b) !== JSON.stringify([{ category: 'Food', amount: 700 }, { category: 'Subscriptions', amount: 150 }, { category: 'Utilities', amount: 50, per: 'paycheck', rollover: true, since: '2026-10-30' }])) throw new Error(`saved ${JSON.stringify(b)}`);
  } },
  // F13, rollover adds up: a budget rolling over says what came with it, and one that rolled before the day it was
  // turned on was kept keeps last time's (the day before this month) when the form is saved; another stays as it was.
  { name: 'Finances: a budget rolling over says so, and keeps rolling from when it began', screen: 'finances', mock: { finances: { ...finances,
    plan: { ...finances.plan, budgets: [{ category: 'Food', amount: 600, rollover: true }, { category: 'Car', amount: 300, rollover: true, since: '2026-08-12' }, { category: 'Subscriptions', amount: 150 }] },
    budgets: finances.budgets.map((b) => (b.category === 'Food' ? { ...b, amount: 640, rolled: 40, left: 490.15 } : b.category === 'Car' ? { ...b, amount: 270, rolled: -30, left: 221.8 } : b)) } }, run: async (page) => {
    await finTab(page, 'Budgets', { timeout: 5000 });
    const sub = (cat) => page.textContent(`.fx-budgets li:has(.grow > strong:text-is("${cat}")) .grow > .muted`, { timeout: 5000 });
    if (!(await sub('Food')).includes('(with $40.00 rolled over)')) throw new Error(`Food: ${await sub('Food')}`);
    if (!(await sub('Car')).includes('(less $30.00 rolled over)')) throw new Error(`Car: ${await sub('Car')}`);
    if ((await sub('Subscriptions')).includes('rolled')) throw new Error(`Subscriptions: ${await sub('Subscriptions')}`);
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
    if (!said.includes('This month, to Oct 31') || !said.includes('$107.50 spent')) throw new Error(`Everything else says ${said}`);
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
    const rows = await page.$$eval('#finSheet .budgetlist li', (ls) => ls.map((l) => [l.querySelector('select').value, l.querySelector('input[inputmode]').value, l.querySelectorAll('select')[1].value]));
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
    await page.waitForSelector('.fx-budgets :text("No budgets yet: set how much a category may take")', { timeout: 5000 });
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
    if (payees !== "Costco $226.10, Claude Pro $200.00, Trader Joe's $183.75, Verizon $95.00, Chipotle $60.00") throw new Error(`payees: ${payees}`);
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
  { name: "Finances: a category's trend says when a year before is not in yet", screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('.fx-trend .fx-yoy:has-text("A year before is not in the transactions yet.")', { timeout: 5000 });
  } },
  { name: 'Finances: reports with no transactions say so', screen: 'finances', mock: { ledger: null }, run: async (page) => {
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('.fin :text("No transactions yet.")', { timeout: 5000 });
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
  // The Dashboard shows a few to review and the way to all of them; Transactions takes them all at once, and Undo puts them back.
  { name: 'Finances: the Dashboard shows a few to review, Transactions takes all at once, Undo puts them back', screen: 'finances', mock: { ledger: reviewLedger }, run: async (page) => {
    await page.waitForSelector('.fx-dash .fx-review h2:text-is("5 to review")', { timeout: 5000 });
    if (await page.locator('.fx-dash .fx-review li').count() !== 3) throw new Error('the Dashboard lists more or fewer than three');
    if (await page.locator('.fx-dash .fx-review button:text-is("All look right")').count()) throw new Error('All look right is on the Dashboard');
    // A transfer and a split take no category: no menu, no Always.
    await page.click('.fx-dash .fx-review button[aria-label="Review them on Transactions"]');
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
    const tr = '.fx-review li:has-text("Chase Checking → ")';
    await page.waitForSelector(tr, { timeout: 5000 });
    if (await page.locator(`${tr} select, ${tr} button:text-is("Always for this payee")`).count()) throw new Error('a transfer is offered a category');
    // Money in is offered income categories only.
    const opts = await page.locator('.fx-review li:has-text("Venmo Sam") select option').allTextContents();
    if (!opts.includes('Refunds') || opts.includes('Groceries')) throw new Error(`money in offered ${opts}`);
    // Always for Kroger takes both of Kroger's.
    await page.click('.fx-review li:has-text("Kroger"):has-text("Today") button:text-is("Always for this payee")');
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
  // Rules (the owner's yes, Nov 11): a transaction renamed to the start of its name (Pine Pest Control 80 to Pine Pest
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
  // A sheet puts its cursor in its first field a frame after it opens, but not once the cursor is already in one of its
  // fields: a click into Category as it opens stays there, and what is typed goes into Category, not onto Paid to.
  { name: 'A sheet leaves the cursor in the field it was put in as it opened', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [
    { id: 'c1', date: '2026-10-20', account: 'chk', amount: -12, payee: 'Corner Cafe' },
  ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const where = await page.evaluate(async () => {
      document.querySelector('.fx-txday li button').click();
      const cat = [...document.querySelectorAll('#finSheet label.field')].find((l) => /^Category/.test(l.textContent.trim()))?.querySelector('input');
      if (!cat) return 'no Category field';
      cat.focus();
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      return document.activeElement === cat ? 'Category' : document.activeElement?.closest('label')?.textContent.trim() || document.activeElement?.tagName;
    });
    if (where !== 'Category') throw new Error(`the cursor moved to ${where}`);
    await page.keyboard.type('Eating out');
    const payee = await page.locator('#finSheet label.field').filter({ hasText: /^Paid to/ }).locator('input').inputValue();
    if (payee !== 'Corner Cafe') throw new Error(`Paid to became ${payee}`);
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
  // Logos: each payee and account showing initials, its website guessed from its brand; Get them all asks each website (the
  // computer's FinancesFetchLogo), one with none says so, and Save keeps the ones got in the plan under their brand.
  { name: 'Finances: Logos gets the real logos from each company\'s website, and keeps them', screen: 'finances', mock: { noLogo: ['traderjoes.com'] }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:text-is("Logos")');
    await page.waitForSelector('#finSheet h2:text-is("Logos")', { timeout: 5000 });
    const costco = page.locator('#finSheet .logolist li:has-text("Costco")');
    if (await costco.locator('input').inputValue() !== 'costco.com') throw new Error('Costco\'s website was not guessed');
    await page.click('#finSheet button:has-text("Get them all")');
    await page.waitForSelector('#finSheet .logolist li:has-text("Costco") :text("From costco.com")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .logolist li:has-text("Trader Joe") .bad:has-text("no logo")', { timeout: 5000 });
    if (!(await costco.locator('.fmark.own img').count())) throw new Error('the logo got is not shown');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const logos = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos || {});
    if (!/^data:image\/(png|webp);base64,/.test(logos.costco || '') || logos.traderjoes) throw new Error(`kept ${Object.keys(logos)}`);
    const asked = await page.evaluate(() => window.__MOCK.logosFetched);
    if (!asked.includes('costco.com') || asked.some((s) => /local|192\.168|127\./.test(s))) throw new Error(`asked ${asked}`);
  } },
  // The owner, Dec 4: some logos showed as "a mini square that looks low res and ugly". A logo that is a solid square tile (as
  // Logo.dev's and a site's phone icon are) fills its circle; one on clear or white keeps its inset on white; a site's tiny
  // icon is refused rather than blown up.
  { name: 'Finances: a square-tile logo fills its circle, a clear one stays inset', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, logos: { costco: LOGO_FX.tile, shell: LOGO_FX.white, 'name:trader joes': LOGO_FX.clear, traderjoes: LOGO_FX.clear } } } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const fill = (name) => page.evaluate((n) => {
      const row = [...document.querySelectorAll('.fx-txday li')].find((l) => l.textContent.includes(n));
      const m = row?.querySelector('.fmark.own'), img = m?.querySelector('img');
      if (!m || !img?.complete) return null;
      const a = m.getBoundingClientRect(), b = img.getBoundingClientRect();
      return Math.round((b.width / a.width) * 100);
    }, name);
    await page.waitForFunction(() => [...document.querySelectorAll('.fx-txday .fmark.own img')].every((i) => i.complete), null, { timeout: 5000 });
    await page.waitForTimeout(200);
    const tile = await fill('Costco'), white = await fill('Shell'), clear = await fill("Trader Joe's");
    if (tile !== 100) throw new Error(`the square tile takes ${tile}% of its circle, not all of it`);
    if (!(white < 90) || !(clear < 90)) throw new Error(`a clear or white logo isn't inset: white ${white}%, clear ${clear}%`);
    if (!(await page.locator('.fx-txday li:has-text("Costco") .fmark.own.full').count())) throw new Error('the tile has no .full');
    if (await page.locator('.fx-txday li:has-text("Shell") .fmark.own.full, .fx-txday li:has-text("Trader Joe") .fmark.own.full').count()) throw new Error('a clear or white logo is drawn as a tile');
  } },
  { name: "Finances: a site's tiny icon is refused, not blown up", screen: 'finances', mock: { logoImage: LOGO_FX.tiny }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.click('#finSheet button:text-is("Get the real logo")');
    await page.waitForSelector('#finSheet [role=alert]:has-text("too small")', { timeout: 5000 });
    if (await page.locator('#finSheet .getlogofrom').count()) throw new Error('a tiny icon was taken');
  } },
  // A transaction's logo: Change logo offers its website, and the real logo got is kept for that payee with the transaction.
  { name: 'Finances: a transaction gets its payee\'s real logo from the website', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    const site = page.locator('#finSheet .getlogo input');
    if (await site.inputValue() !== 'costco.com') throw new Error(`guessed ${await site.inputValue()}`);
    await page.click('#finSheet button:text-is("Get the real logo")');
    await page.waitForSelector('#finSheet .getlogofrom:text("From costco.com")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const logos = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos || {});
    if (!logos.costco || !(await page.evaluate(() => window.__MOCK.ledgerSaved?.length))) throw new Error(`kept ${Object.keys(logos)}`);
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
    // The fifth to the seventh rows shown (Trader Joe's, Claude Pro, Verizon): none a transfer.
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
  // The owner, Nov 29: the sidebar cut names to "Chase …" and "Credit ca…". Each name is whole now, on two lines at most,
  // its balance beside it, and the accounts sit half as far in under their group (11px).
  { name: 'Finances: the sidebar shows long account and group names whole, on two lines', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-balances .fx-balacct:has-text("Chase Checking")', { timeout: 5000 });
    const names = await page.$$eval('.fx-balances :is(.fx-balrow .fx-legendlabel, .fx-balacct .fx-balname > span:last-child)', (els) => els.map((e) => {
      const lh = parseFloat(getComputedStyle(e).lineHeight);
      return { text: e.textContent, cut: e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1, lines: Math.round(e.getBoundingClientRect().height / lh), ellipsis: getComputedStyle(e).textOverflow === 'ellipsis' };
    }));
    for (const want of ['Chase Checking', 'BofA Savings', 'Chase Freedom', 'Credit cards', 'Investments']) {
      const n = names.find((x) => x.text === want);
      if (!n) throw new Error(`no ${want} in the sidebar: ${names.map((x) => x.text).join(', ')}`);
      if (n.cut || n.ellipsis) throw new Error(`${want} is cut off`);
      if (n.lines > 2) throw new Error(`${want} takes ${n.lines} lines`);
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
  // The owner, Nov 29: Transactions' filters wrapped into a ragged second row. The search has the top row, Show all at its
  // end; the pickers share the next row in equal widths, at a narrow window as at a wide one.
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
    const [s2, all] = await Promise.all([page.locator('.fx-txsearch').boundingBox(), page.locator('.fx-txfind button:text-is("Show all")').boundingBox()]);
    if (Math.abs(s2.y - all.y) > s2.height || all.x < s2.x + s2.width) throw new Error('Show all is not at the search\'s end');
  } })),
  // Sentence case on Finances' buttons, as everywhere (the owner, Nov 29: "Track From Then").
  { name: 'Finances: Net worth\'s Track from then says it in sentence case', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth');
    await page.waitForSelector('.fx-goesbackform button:text-is("Track from then")', { timeout: 5000 });
    if (await page.locator('button:text-matches("[a-z] [A-Z][a-z]+ [A-Z]")').count()) throw new Error('a button in Title Case');
  } },
  // The sidebar lists each group's accounts under it, each with its round logo and balance; a group's arrow folds them away,
  // and they stay folded when the app opens again; an account opens its own page (the owner, Dec 3: a proper accounts page).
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
  // On Finances every mark is round, a logo on a coin: a payment's logo on Recurring, an account's on Net worth, a
  // category's icon on Transactions.
  { name: 'Finances: logos and icons are round on every row', screen: 'finances', run: async (page) => {
    const round = (sel) => page.$eval(sel, (e) => getComputedStyle(e).borderRadius === '50%');
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has-text("Netflix") .fmark.logo', { timeout: 5000 });
    if (!(await round('.fx-payments li:has-text("Netflix") .fmark'))) throw new Error('a payment\'s logo is not round');
    await finTab(page, 'Net worth');
    await page.waitForSelector('.fx-ownlist li:has-text("RAV4") .fmark', { timeout: 5000 });
    if (!(await round('.fx-ownlist li:has-text("RAV4") .fmark'))) throw new Error('an account\'s logo is not round');
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txday .fmark', { timeout: 5000 });
    if (!(await page.$$eval('.fx-txday .fmark', (ms) => ms.every((e) => getComputedStyle(e).borderRadius === '50%')))) throw new Error('a transaction\'s mark is not round');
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
  // A bill paid in the ledger before with nothing for its last day, three days on: the Dashboard says so. One not followed
  // in the ledger, or due two days ago, is not said.
  { name: 'Finances: a bill paid before but not seen yet is said on the Dashboard', screen: 'finances', mock: { finances: { ...finances, paid: [...(finances.paid || []),
    { payment: 'electric', due: '2026-09-18', date: '2026-09-17', amount: 140, planned: 140, transaction: 'x1' },
    { payment: 'hoa', due: '2026-09-28', date: '2026-09-28', amount: 310, planned: 310, transaction: 'x2' }] } }, run: async (page) => {
    await page.waitForSelector('.fx-missing li:has-text("Electric"):has-text("Due Sun, Oct 18, 12 days ago")', { timeout: 5000 });
    if ((await page.$$('.fx-missing li')).length !== 1) throw new Error('more than Electric is said: ' + await page.textContent('.fx-missing'));
    await page.click('.fx-missing button:text-is("Transactions")');
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
  } },
  // A subscription charged the same new price twice in a row: the Dashboard asks to update the plan; Keep is remembered on
  // this device, Update keeps the new amount. Charged a new price once, it asks nothing.
  ...[['Update to $17.99', 17.99], ['Keep $15.49', 15.49]].map(([button, want]) => ({ name: `Finances: a subscription's new price, ${button}`, screen: 'finances', mock: { finances: { ...finances, paid: [...(finances.paid || []),
    { payment: 'netflix', due: '2026-09-03', date: '2026-09-03', amount: 17.99, planned: 15.49, transaction: 'x1' },
    { payment: 'netflix', due: '2026-10-03', date: '2026-10-03', amount: 17.99, planned: 15.49, transaction: 'x2' },
    { payment: 'spotify', due: '2026-10-12', date: '2026-10-12', amount: 12.99, planned: 11.99, transaction: 'x3' }] } }, run: async (page) => {
    await page.waitForSelector('.fx-prices li:has-text("Netflix is now $17.99, was $15.49")', { timeout: 5000 });
    if (await page.$('.fx-prices li:has-text("Spotify")')) throw new Error('one new charge asks to change the plan');
    await page.click(`.fx-prices button:text-is("${button}")`);
    if (want === 17.99) {
      await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
      const x = await page.evaluate(() => window.__MOCK.financesSaved[0].payments.find((q) => q.id === 'netflix'));
      if (x.amount !== 17.99) throw new Error(`saved ${JSON.stringify(x)}`);
    } else {
      await page.waitForSelector('.fx-prices', { state: 'detached', timeout: 5000 });
      if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('Keep saved the plan');
      // Opened again: what this device kept is what it starts with. Carried over by hand, as Status's place is: a reloaded
      // file:// page in this browser can start with empty storage when the machine is busy.
      const kept = await page.evaluate(() => JSON.stringify({ ...localStorage }));
      if (!Object.keys(JSON.parse(kept)).some((k) => k.startsWith('homelab.finances.keptPrice.netflix.'))) throw new Error('Keep kept nothing on this device');
      await page.addInitScript((k) => { for (const [key, value] of Object.entries(JSON.parse(k))) localStorage.setItem(key, value); }, kept);
      await page.reload();
      await page.waitForSelector('#finances.active .fx-lead', { timeout: 5000 });
      if (await page.$('.fx-prices')) throw new Error('Keep was not remembered');
    }
  } })),
  { name: 'The phone, view only: a subscription\'s new price is said, with nothing to press', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, paid: [
    { payment: 'netflix', due: '2026-09-03', date: '2026-09-03', amount: 17.99, planned: 15.49, transaction: 'x1' },
    { payment: 'netflix', due: '2026-10-03', date: '2026-10-03', amount: 17.99, planned: 15.49, transaction: 'x2' }] } }, run: async (page) => {
    await page.waitForSelector('.fx-prices li:has-text("Netflix is now $17.99, was $15.49")', { timeout: 5000 });
    if (await page.$('.fx-prices button')) throw new Error('a phone that may only look can change the price');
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
  // Transactions already in the ledger that look like planned payments are offered, each to link or say Not it; once
  // linked, a row says what it pays. Not it is kept, so it is not offered again.
  { name: 'Finances: transactions that look like planned payments can be linked, or said not to be', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'e1', date: '2026-10-17', account: 'chk', amount: -142.1, payee: 'Electric Co' },
    { id: 'n1', date: '2026-10-29', account: 'chk', amount: -15.49, payee: 'NETFLIX.COM' },
    { id: 'p1', date: '2026-10-29', account: 'chk', amount: -60, payee: 'Peloton' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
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
  // A logo picked on a transaction is its payee's: every transaction to it takes it, and a new one too; None picked stays none.
  { name: 'Finances: a logo picked on a transaction goes with its payee', screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'bb1', date: '2026-10-20', account: 'chk', amount: -5.75, payee: 'Blue Bottle', category: 'Eating out' }, { id: 'bb2', date: '2026-10-21', account: 'chk', amount: -6.25, payee: 'Blue Bottle', category: 'Eating out' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Blue Bottle") button');
    if (await page.$('#finSheet .formhead .fmark.logo:not(.auto)')) throw new Error('Blue Bottle has a logo to start');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.fill('#finSheet .txlogo .brandsearch', 'kroger');
    await page.click('#finSheet .txlogo .brandgrid button:has-text("Kroger")');
    await page.waitForSelector('#finSheet .formhead .fmark.logo:not(.auto)', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.filter((t) => t.payee === 'Blue Bottle').map((t) => t.institution));
    if (txs.join() !== 'kroger,kroger') throw new Error(`Blue Bottle took ${txs}`);
    await finAdd(page, 'Add a transaction');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Blue Bottle');
    await page.waitForSelector('#finSheet .formhead .fmark.logo:not(.auto)', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Amount") input', '12');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.filter((t) => t.payee === 'Blue Bottle').map((t) => t.institution));
    if (txs.join() !== 'kroger,kroger,kroger') throw new Error(`a new one took ${txs}`);
    // None picked for Costco: no logo, though its name has one.
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.click('#finSheet .txlogo .brandgrid button:has-text("None")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((t) => t.id === 't7').institution)) !== 'none') throw new Error('None not kept');
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fmark:not(.logo)', { timeout: 5000 });
  } },
  // A payee with no brand and no category's icon gets its own mark: its initials on the colour its name picks, the same for each
  // of its transactions; a brand keeps its logo, a category its icon, and money moved between accounts its arrows.
  { name: "Finances: a payee with no brand has a mark of its own", screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'bb1', date: '2026-10-20', account: 'chk', amount: -5.75, payee: 'SQ *BLUE BOTTLE' }, { id: 'bb2', date: '2026-10-21', account: 'chk', amount: -6.25, payee: 'Blue Bottle' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const marks = await page.$$eval('.fx-txday li:has-text("BLUE BOTTLE"), .fx-txday li:has-text("Blue Bottle")', (ls) => ls.map((l) => { const m = l.querySelector('.fmark'); return `${m.textContent}|${m.className}`; }));
    if (marks.length !== 2 || new Set(marks).size !== 1 || !/^BB\|fmark logo mono auto a[0-7] two$/.test(marks[0])) throw new Error(`Blue Bottle's marks: ${marks}`);
    // A category's icon comes first: the paycheck keeps its Income icon.
    await page.waitForSelector(".fx-txday li:has-text(\"Jordan's paycheck\") .fmark.icon[data-icon=\"savings\"]", { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fmark.logo:not(.auto)', { timeout: 5000 });
    if (await page.$('.fx-txday li:has-text("Roth IRA") .fmark.auto')) throw new Error('money moved between accounts took a mark of its own');
  } },
  // Everyday chains have their logos, from a bank's wording too: a mark from simple-icons, or initials on the brand's colour;
  // an everyday word that is also a brand's name gets none unless it is the brand itself.
  { name: 'Finances: everyday chains show their logos', screen: 'finances', mock: { ledger: { ...ledger, transactions: [
    { id: 'c1', date: '2026-10-21', account: 'chk', amount: -4.5, payee: 'DUNKIN #3456' }, { id: 'c2', date: '2026-10-21', account: 'chk', amount: -210, payee: 'BOOKING.COM' },
    { id: 'c3', date: '2026-10-21', account: 'chk', amount: -89, payee: 'IKEA' }, { id: 'c4', date: '2026-10-21', account: 'chk', amount: -2.9, payee: 'MTA NYC SUBWAY FARE' },
    { id: 'c5', date: '2026-10-21', account: 'chk', amount: -9.25, payee: "TRADER JOE'S #552" }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const mark = (who) => page.$eval(`.fx-txday li:has-text("${who}") .fmark`, (m) => `${m.className}|${m.textContent}`);
    const got = { dunkin: await mark('DUNKIN'), booking: await mark('BOOKING.COM'), ikea: await mark('IKEA'), subway: await mark('SUBWAY FARE'), tj: await mark("TRADER JOE'S") };
    if (got.dunkin !== 'fmark logo mono|D' || !/^fmark logo\|$/.test(got.booking) || !/^fmark logo\|$/.test(got.ikea) || !/ auto /.test(got.subway) || got.tj !== 'fmark logo mono two|TJ') throw new Error(`marks ${JSON.stringify(got)}`);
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
  { name: 'Finances: add, change, and delete a transaction', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a transaction")', { timeout: 5000 });
    await finMore(page); // the rest of a new one is behind More details (quick add)
    // A planned payment fills in what is still empty.
    await page.selectOption('#finSheet label:has-text("Pays a planned payment") select', 'netflix');
    if ((await page.inputValue('#finSheet label:has-text("Paid to") input')) !== 'Netflix' || (await page.inputValue('#finSheet label:has-text("Amount") input')) !== '15.49' || (await page.inputValue('#finSheet label:has-text("Category") input')) !== 'Subscriptions') throw new Error('the planned payment did not fill the form');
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
    // Between my accounts needs the account it went into.
    await finAdd(page, 'Add a transaction');
    await finMore(page); // the rest of a new one is behind More details (quick add)
    await page.click('#finSheet .kindswap [role=radio]:text-is("Between my accounts")');
    await page.fill('#finSheet label:has-text("Amount") input', '100');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Pick the account it went into")', { timeout: 5000 });
  } },
  { name: 'Finances: a save of transactions after another device\'s reads the latest and keeps the form', screen: 'finances', mock: { ledgerConflict: true }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await finAdd(page, 'Add a transaction');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Bakery');
    await page.fill('#finSheet label:has-text("Amount") input', '7');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#error:not([hidden]):has-text("changed on another device")', { timeout: 5000 });
    if (!(await page.isVisible('#finSheet')) || (await page.inputValue('#finSheet label:has-text("Paid to") input')) !== 'Bakery') throw new Error('the form closed or lost what was typed');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  { name: 'The phone, view only: transactions with nothing to add or open', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco")', { timeout: 5000 });
    if (await page.$('.fx-txday li button, #finRoot .toolbar button, .fx-budgets .fx-actions button, .fx-transactions .fx-actions button')) throw new Error('a phone allowed only to look can add or open a transaction, or edit budgets or categories');
    // A budget only shows its transactions (the list filtered to it), and nothing is saved.
    await page.click('.fx-budgets li:has(.grow > strong:text-is("Food")) button');
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== 'Food') throw new Error('a budget did not show its transactions');
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length || window.__MOCK.ledgerSaved?.length)) throw new Error('a phone allowed only to look saved something');
  } },
  { name: 'Finances: no transactions yet says how to add one', screen: 'finances', mock: { ledger: null }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('.fx-transactions :text("No transactions yet: add what you spend")', { timeout: 5000 });
  } },
  { name: 'Finances: twice a month on the same day twice says so and is not saved', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Rent');
    await page.fill('#finSheet label:has-text("Amount") input', '900');
    await page.selectOption('#finSheet label:has-text("How often") select', 'twice a month');
    await page.fill('#finSheet input[type=date][name=start]', '2026-11-15');
    await page.fill('#finSheet label:has-text("And on day") input', '15');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("the first one again")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('saved the 15th and the 15th');
  } },
  { name: 'Finances: a payment that ends: before it starts says so and is not saved, then on its day it is', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Car lease');
    await page.fill('#finSheet label:has-text("Amount") input', '389');
    await page.fill('#finSheet input[type=date][name=start]', '2026-12-15');
    await page.fill('#finSheet input[type=date][name=until]', '2026-11-15');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("It ends before it starts")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('saved one that ends before it starts');
    await page.fill('#finSheet input[type=date][name=until]', '2027-01-15');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0].payments.find((x) => x.name === 'Car lease'));
    if (saved?.schedule?.until !== '2027-01-15') throw new Error('the end not saved: ' + JSON.stringify(saved?.schedule));
  } },
  { name: 'Finances: what is taken as done since the balances were typed in can be marked Not yet', screen: 'finances', mock: { finances: since }, run: async (page) => {
    await page.waitForSelector('.fx-since li:has-text("Jordan\'s paycheck"):has-text("since the balance") [role=radio][aria-checked=true]:text-is("In")', { timeout: 5000 });
    await page.waitForSelector('.fx-since li:has-text("HOA"):has-text("not yet: it comes today") [role=radio][aria-checked=true]:text-is("Not yet")', { timeout: 5000 });
    await page.click('.fx-since li:has-text("Jordan\'s paycheck") [role=radio]:text-is("Not yet")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    if (saved.waiting?.join() !== 'payment:hoa:2026-10-28,pay:jordan:2026-10-26' || saved.notYet) throw new Error(`waiting ${saved.waiting}, notYet ${saved.notYet}`);
  } },
  // A bill due the day the balances were typed in comes out that day; Already in says the balance has it, and is kept.
  { name: 'Finances: a bill on the day the balances were typed comes out, unless Already in', screen: 'finances', mock: { finances: { ...since, plan: { ...since.plan, waiting: ['payment:hoa:2026-10-28'] }, since: [
    { key: 'payment:netflix:2026-10-25', date: '2026-10-25', payment: 'netflix', amount: 15.49, typed: true },
    ...since.since,
  ] } }, run: async (page) => {
    await page.waitForSelector('.fx-since li:has-text("Netflix"):has-text("due the day the balance was typed") [role=radio][aria-checked=true]:text-is("Comes out")', { timeout: 5000 });
    if (!(await page.textContent('.fx-since .fx-lead')).includes('A bill due that day still comes out')) throw new Error('the list does not say a bill that day comes out');
    await page.click('.fx-since li:has-text("Netflix") [role=radio]:text-is("Already in")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    // What waits stays waiting; the bill is now in the balance.
    if (saved.inBalance?.join() !== 'payment:netflix:2026-10-25' || saved.waiting?.join() !== 'payment:hoa:2026-10-28') throw new Error(`in the balance ${saved.inBalance}, waiting ${saved.waiting}`);
  } },
  { name: 'The phone, view only: what is taken as done is shown, with nothing to mark', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...since, readOnly: true, since: [{ key: 'payment:netflix:2026-10-25', date: '2026-10-25', payment: 'netflix', amount: 15.49, typed: true, inBalance: true }, ...since.since] } }, run: async (page) => {
    await page.waitForSelector('.fx-since li:has-text("Netflix"):has-text("already in the balance")', { timeout: 5000 });
    if (await page.$('.fx-since [role=radio]')) throw new Error('a phone that may only look can mark what is taken as done');
  } },
  { name: 'Finances: typed changes are not dropped by one Cancel or Escape', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet:not([hidden]) .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved)) throw new Error('saved on Cancel');
    // Nothing typed: one Cancel closes.
    await finAdd(page, 'Add a payment');
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  // Cancel asked about, then Save: what stops the save is what shows, not the Cancel's question.
  { name: 'Finances: a Save after Cancel says what stops it', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet:not([hidden]) .formerr:text-is("Type how much it is.")', { timeout: 5000 });
    // And Cancel asks again before it drops what was typed.
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet:not([hidden]) .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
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
    await page.waitForSelector('.fx-transactions h2:text-is("Transactions")', { timeout: 5000 });
    if (await page.$('.fx-transactions :text("None match")')) throw new Error('filtered by a category with nothing in it');
    if ((await page.inputValue('.fx-txfilters select[aria-label="Category"]')) !== '') throw new Error('the menu still has a pick');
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
  { name: 'Finances: Pay keeps the bank holidays and currency picked', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.selectOption('.finsettings select >> nth=0', 'uk');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    await page.selectOption('.finsettings select >> nth=1', 'GBP');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 2, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[1]);
    if (saved.holidays !== 'uk' || saved.currency !== 'GBP') throw new Error(`saved ${saved.holidays} ${saved.currency}`);
    await page.waitForSelector('.fx-person:has-text("£")', { timeout: 5000 });
  } },
  // Usability task 15, item 1: with a checking account and no paycheck or payment yet, the three things stay on the
  // Dashboard, the account ticked, until all three are there.
  { name: 'Finances: the three things stay until each is there, the done ones ticked', screen: 'finances', mock: { finances: { plan: { people: [], accounts: [{ id: 'chk', name: 'Example Checking', kind: 'checking', balance: 1200, updated: '2026-10-30' }], payments: [], cushion: 0 }, today: '2026-10-30', checking: 'chk', periods: [], days: [] } }, run: async (page) => {
    const card = page.locator('.finstart');
    await card.waitFor({ timeout: 5000 });
    for (const b of ['Add a paycheck', 'Add a payment']) if (!(await card.locator(`button:text-is("${b}")`).count())) throw new Error(`no ${b}`);
    if (await card.locator('button:text-is("Add an account")').count()) throw new Error('the account is offered again');
    if (!/✓\s*Example Checking/.test(await card.textContent())) throw new Error('the account is not ticked as done');
  } },
  { name: 'Finances: a new homelab starts with three things to add', screen: 'finances', mock: { finances: null }, run: async (page) => {
    await page.click('.finstart button:text-is("Add an account")', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Add a checking account")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
];
