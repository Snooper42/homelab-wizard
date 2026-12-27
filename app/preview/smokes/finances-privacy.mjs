// Finances' smokes: private Finances, the household’s share, and hidden amounts.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { collection, financesPending, financesTwo, finances, householdShared, insightLedger, pokemon } from '../fixtures/finances.mjs';
import { finTab, keptInPage, makePrivate } from '../fixtures/steps-finances.mjs';

export const financesPrivacySmokes = [
  // A change saved while private is sealed again on the phone: the computer gets a new envelope, never the plan; when
  // another of her devices saved first, the save is refused in plain words and hers is shown again.
  { name: 'A phone whose Finances were taken away opens Home, never an empty page, Back included', screen: 'finances', phone: ['companion', 'can-change'], run: async (page) => {
    const on = () => page.evaluate(() => { const e = document.querySelector('.screen.active'); return { id: e?.id, tall: e?.offsetHeight || 0 }; });
    await page.waitForFunction(() => document.querySelector('.screen.active'), null, { timeout: 5000 });
    let at = await on();
    if (at.id !== 'status' || at.tall < 100) throw new Error(`it opened on ${JSON.stringify(at)}`);
    // The page read again on an entry of the browser's that was Finances, then Back to it from Library.
    await page.evaluate(() => history.replaceState({ homelab: history.state.homelab, at: { screen: 'finances', tab: 'accounts' } }, ''));
    await page.reload();
    await page.waitForFunction(() => document.querySelector('.screen.active')?.offsetHeight > 100, null, { timeout: 5000 });
    if ((at = await on()).id !== 'status') throw new Error(`read again: ${JSON.stringify(at)}`);
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidy.active', { timeout: 5000 });
    await page.goBack();
    await page.waitForFunction(() => document.querySelector('.screen.active')?.id !== 'tidy', null, { timeout: 5000 });
    if ((at = await on()).id !== 'status' || at.tall < 100) throw new Error(`Back led to ${JSON.stringify(at)}`);
  } },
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
    // Set as the page opens, not through its sessionStorage: Chromium now and then gives a file:// page a new window as
    // it reloads, with nothing in it (browser.mjs, served), and the computer then answered that nothing is private.
    await page.addInitScript((m) => { Object.assign(window.__MOCK, m, { away: true, meAway: true }); window.phoneMe = Promise.resolve({}); }, m);
    // The server marks the page itself, before its script: marked only after, the page opened without Finances first.
    await page.addInitScript(() => { const mark = () => document.documentElement?.classList.add('preview', 'companion', 'finances'); mark(); if (!document.documentElement) new MutationObserver((_, o) => { if (document.documentElement) { mark(); o.disconnect(); } }).observe(document, { childList: true }); });
    await page.reload();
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
  { name: 'Private Finances offline: a change the phone could not keep is refused, never said to wait', screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', passkey: true }, run: async (page) => {
    await makePrivate(page, '');
    const r = await page.evaluate(async () => {
      window.__MOCK.away = true;
      const app = window.go.main.App, v = await app.Finances(), put = IDBObjectStore.prototype.put;
      // Its storage is full: the write is taken, then undone.
      IDBObjectStore.prototype.put = function (...a) { const q = put.apply(this, a); q.addEventListener('success', () => this.transaction.abort()); return q; };
      let said = '';
      try { await app.SaveFinances({ ...v.plan, cushion: 777 }); } catch (e) { said = e.message; }
      IDBObjectStore.prototype.put = put;
      return { said, cushion: (await app.Finances()).plan.cushion };
    });
    if (!/couldn’t keep this change/.test(r.said) || r.cushion === 777) throw new Error(JSON.stringify(r));
    if (await page.locator('#finPrivateOpen :text("waits for the homelab")').count()) throw new Error('it says the change waits');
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
  // Finances: post-pay checking for the next paycheck first; picking another changes it.
  // Hide amounts: Ctrl+Shift+H (⌘⇧H on a Mac) writes every amount as $••• on every view and in the sidebar, labels and
  // tooltips included, saves it in the plan, and the eye shows them again; a figure keeps no sign or colour meanwhile.
  { name: 'Finances: Hide amounts hides every amount, and the eye shows them again', screen: 'finances', run: async (page) => {
    const shown = () => page.evaluate(() => {
      const els = [document.getElementById('finRoot'), document.getElementById('finNav')];
      const text = els.map((e) => [e.innerText, ...[...e.querySelectorAll('[aria-label], [title]')].map((x) => `${x.getAttribute('aria-label') || ''} ${x.getAttribute('title') || ''}`)].join('\n')).join('\n');
      return (text.match(/[$€£] ?\d[\d,.]*k?/g) || []).slice(0, 5);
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
    // The one eye, in the top bar, shows them again; the sidebar has none.
    if (await page.locator('.fx-eye').count() !== 1) throw new Error('more than one eye');
    await page.click('#finRoot .fx-eye');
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
  { name: 'With amounts hidden, a balance’s hover hides them too', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, hideAmounts: true } } }, run: async (page) => {
    const cash = '#finNav .fx-balance:has-text("Cash")';
    await page.waitForSelector(cash, { state: 'visible', timeout: 5000 });
    await page.hover(cash);
    const id = await page.$eval(cash, (b) => b.getAttribute('aria-describedby'));
    await page.waitForSelector(`#${id}`, { state: 'visible', timeout: 3000 });
    const shown = await page.$$eval(`#${id} .fx-amount`, (a) => a.map((e) => [e.classList.contains('fx-masked'), e.textContent]));
    if (!shown.length || shown.some(([m, t]) => !m || /\d/.test(t))) throw new Error('amounts show: ' + JSON.stringify(shown));
  } },
  // The sweep: every page, on the computer and a phone, in everything a person or a screen reader meets (words, labels,
  // hovers, a chart's axis and its tooltip under the pointer, what a field holds): no amount, with its sign or without.
  ...[['the computer', undefined], ['a phone', ['companion', 'finances', 'can-change']]].map(([where, phone]) => ({
    name: `Finances: with amounts hidden, no page shows one, on ${where}`, screen: 'finances', phone,
    mock: { ledger: insightLedger, finances: { ...financesPending, plan: { ...financesPending.plan, people: financesTwo.plan.people, hideAmounts: true, collection,
      accounts: [...financesPending.plan.accounts.map((a) => ({ ...a, whose: financesTwo.plan.accounts.find((x) => x.id === a.id)?.whose })), pokemon] } } }, run: async (page) => {
      if (phone) await page.setViewportSize({ width: 390, height: 844 });
      const found = new Map();
      const look = async (at) => {
        const left = await page.evaluate(() => {
          const said = [document.title];
          for (const el of [document.body, ...document.body.querySelectorAll('*')]) {
            if (!el.checkVisibility?.() || el.closest('script, style')) continue;
            // Not money: a chart's range (3M is three months), and this computer's version.
            if (el.closest('[role=radio]') && /^\d+[MY]$/.test(el.textContent.trim())) continue;
            for (const k of ['aria-label', 'title', 'aria-valuetext', 'aria-description', 'placeholder', 'data-label']) if (el.hasAttribute(k)) said.push(el.getAttribute(k));
            if (el.matches('input:not([type=date], [type=checkbox], [type=radio], [type=file])')) said.push(el.value);
            const own = [...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join('').trim();
            if (own) said.push(own);
          }
          const amount = /[$€£]\s?[−-]?\d|\d{1,3}(,\d{3})+|(?<![\d.])\d+\.\d\d(?![\d%])|(?<![\w.])\d+(\.\d+)?[kKM]\b/;
          const left = said.filter((t) => amount.test(t) && !/^(macOS|Windows|Linux) [\d.]+ · [\d.]+$/.test(t));
          // Nor which way it went, or how far (the owner, Dec 23): no share of one, no "over" beside it, no red or green, no
          // bar filled to where it is.
          for (const el of document.querySelectorAll('#finRoot *, #finNav *')) {
            if (!el.checkVisibility()) continue;
            const own = [...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join('').trim();
            const said = `${own} ${el.getAttribute('aria-label') || ''} ${el.getAttribute('title') || ''}`;
            if (/\d\s?%/.test(said) && !/\d% growth/.test(said)) // (A "what if" on Financial independence's date is no share of anything held.)
              left.push(`a share: ${said.trim()}`);
            const [r, g, b] = getComputedStyle(el).color.match(/[\d.]+/g).map(Number);
            const line = /[$€£]•••/.test(own) ? el.textContent : /[$€£]•••/.test(el.parentElement.textContent) && el.parentElement.textContent.length < 60 && own ? el.parentElement.textContent : '';
            if (line && /••• ?(over|short|more|less|under|above|below)\b/.test(line)) left.push(`which way: ${line}`);
            if (line && !el.closest('button, a, [role=tooltip]') && Math.max(r, g, b) - Math.min(r, g, b) > 60) left.push(`in colour: ${line} (${el.tagName} ${el.className} in ${el.parentElement.className})`);
          }
          for (const s of document.querySelectorAll('.fx-holdtrend .spark')) {
            const [r, g, b] = getComputedStyle(s).color.match(/[\d.]+/g).map(Number);
            if (Math.max(r, g, b) - Math.min(r, g, b) > 60) left.push(`a holding's line in colour, in ${s.closest('li, tr')?.textContent}`);
          }
          for (const f of document.querySelectorAll('.fx-budgetbar > span')) if (f.getBoundingClientRect().width > 1) left.push(`a bar filled: ${f.parentElement.getAttribute('aria-label')}`);
          return [...new Set(left)].slice(0, 40);
        });
        for (const t of left) if (!found.has(t)) found.set(t, at);
      };
      for (const tab of ['Dashboard', 'Transactions', 'Budgets', 'Recurring', 'Calendar', 'Pay', 'Goals', 'Accounts', 'Net worth', 'Investments', 'Collection', 'Reports']) {
        await finTab(page, tab, { timeout: 5000 });
        await page.waitForTimeout(120);
        await look(tab);
        const charts = page.locator('#finRoot svg:not(.spark)');
        for (let i = 0, n = await charts.count(); i < n; i++) {
          const box = await charts.nth(i).boundingBox();
          if (!box || box.width < 150 || box.height < 60) continue;
          await charts.nth(i).scrollIntoViewIfNeeded();
          const at = await charts.nth(i).boundingBox();
          await page.mouse.move(at.x + at.width * 0.6, at.y + at.height * 0.5);
          await page.waitForTimeout(60);
          await look(`${tab}, a chart's hover`);
        }
      }
      for (const name of ['Chase Checking', 'Roth IRA', 'Mortgage', 'Pokémon cards']) {
        await finTab(page, 'Accounts');
        await page.locator('#finRoot .fx-acctgroup li', { hasText: name }).first().locator('.rowopen').click();
        await page.waitForTimeout(120);
        await look(`${name}'s page`);
      }
      // A transaction opened: its amount is dots until its field is the one tapped.
      await finTab(page, 'Transactions');
      await page.locator('#finRoot .fx-txrow .rowopen, #finRoot .fx-rows .rowopen').first().click();
      const amount = page.locator('.finform .moneyfield input').first();
      await amount.waitFor({ state: 'visible', timeout: 3000 });
      const dots = () => amount.evaluate((e) => getComputedStyle(e).webkitTextSecurity);
      await page.waitForTimeout(150);
      if (!(await amount.inputValue())) throw new Error('the opened transaction holds no amount to hide');
      if (await dots() !== 'disc') throw new Error(`an opened transaction shows its amount (${await dots()})`);
      await amount.click();
      if (await dots() !== 'none') throw new Error('an amount being changed cannot be read');
      await page.keyboard.press('Escape');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 3000 });
      // Every other form too: what it says, and each amount it holds.
      const forms = [['Budgets', () => page.click('#finRoot button:text-is("Edit budgets")'), 'Budgets'],
        ['Accounts', () => page.locator('#finRoot button:has-text("Update balance")').first().click(), 'Update balances'],
        ['Goals', () => page.locator('#finRoot .fx-goals .rowopen, #finRoot .fx-goals button[aria-label*="dit"]').first().click(), 'a goal'],
        ['Recurring', () => page.locator('#finRoot .rowopen').first().click(), 'a bill'],
        ['Collection', async () => { await page.locator('#finRoot .fx-cards .rowopen').first().click(); await page.click('#finRoot button:text-is("Edit")'); }, 'a card']];
      for (const [tab, open, name] of forms) {
        await finTab(page, tab);
        await open();
        await page.waitForSelector('#finSheet:not([hidden]) .finform', { timeout: 3000 });
        await page.waitForTimeout(150);
        const shown = await page.evaluate(() => [...document.querySelectorAll('#finSheet input')].filter((i) => i !== document.activeElement && i.checkVisibility() && /\d/.test(i.value) && i.closest('.moneyfield') && getComputedStyle(i).webkitTextSecurity === 'none').map((i) => i.getAttribute('aria-label') || i.closest('label')?.textContent || i.value));
        if (shown.length) found.set(shown.join(', '), `${name}'s form`);
        const said = await page.evaluate(() => (document.querySelector('#finSheet').innerText.match(/[$€£] ?\d[\d,.]*/g) || []));
        if (said.length) found.set(said.join(', '), `${name}'s form says`);
        await page.keyboard.press('Escape');
        await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 3000 });
      }
      if (found.size) throw new Error([...found].map(([t, at]) => `${at}: “${t.slice(0, 90)}”`).join(' | '));
    } })),
];
