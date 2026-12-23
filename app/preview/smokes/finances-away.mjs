// A transaction added on a phone that can't reach home: kept there, saved once home answers, never twice (finances/waiting.ts).
import { finTab } from '../fixtures/steps-finances.mjs';

const phone = ['companion', 'finances', 'can-change'];
const shot = async (page, name) => { if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/${name}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };
const add = async (page, who, amount, button = '#finRoot .fx-addsplit > .btn') => {
  await page.click(button);
  await page.waitForSelector('#finSheet .fx-quickline', { timeout: 5000 });
  await page.fill('#finSheet label:has-text("Paid to") input', who);
  await page.fill('#finSheet .moneyfield input', amount);
  await page.click('#finSheet button[type=submit]');
  await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 12000 });
};
const card = '#finRoot .fx-waiting';
const back = (page) => page.evaluate(() => { window.__MOCK.unreachable = false; window.dispatchEvent(new Event('online')); });
const there = (page, who) => page.evaluate((w) => (window.__MOCK.ledger?.transactions || []).filter((t) => t.payee === w).length, who);
const none = (page) => page.waitForSelector(card, { state: 'detached', timeout: 8000 });
const again = async (page, next) => {
  // What the page kept, carried over the reload: on a busy machine Chromium can lose what was written just before one.
  await page.addInitScript(() => { for (const [k, v] of JSON.parse(sessionStorage.getItem('smoke.kept') || '[]')) if (localStorage.getItem(k) === null) localStorage.setItem(k, v); sessionStorage.removeItem('smoke.kept'); });
  await page.evaluate((n) => { sessionStorage.setItem('smoke.kept', JSON.stringify(Object.entries(localStorage))); sessionStorage.setItem('mock.next', JSON.stringify(n)); }, next);
  await page.reload();
  await page.evaluate((c) => document.documentElement.classList.add('preview', ...c), phone);
  await page.click('nav button[data-screen="finances"]');
};

export const financesAwaySmokes = [
  { name: 'The phone, Finances away from home: one added waits, and is saved once home answers', screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const before = await page.evaluate(() => window.__MOCK.ledger.transactions.length);
    if (await page.locator(card).count()) throw new Error('says something waits when nothing does');
    await page.evaluate(() => { window.__MOCK.unreachable = true; });
    await add(page, 'Corner Bakery', '6.50');
    await add(page, 'Shell', '41.20');
    await page.waitForSelector(`${card} :text("Corner Bakery")`, { timeout: 3000 });
    if (!(await page.locator('#error').isHidden())) throw new Error('an error shows for one that was kept');
    if (!(await page.textContent(card)).includes('Saves by itself when you’re back.')) throw new Error('the card says ' + (await page.textContent(card)));
    if (await there(page, 'Corner Bakery')) throw new Error('saved while away?');
    const [a, b] = [await page.locator(card).boundingBox(), await page.locator(`${card} ~ .card, ${card} ~ * .card`).first().boundingBox()];
    if (b.y - a.y - a.height < 8) throw new Error('it touches the card under it');
    await shot(page, 'away-waiting');
    // Taken back while it waits: home never hears of it. One changed goes as changed.
    await page.click(`${card} button:has-text("Shell")`);
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 3000 });
    await page.fill('#finSheet .moneyfield input', '42.20');
    await page.click('#finSheet button[type=submit]');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await add(page, 'Typo Shop', '1');
    await page.click(`${card} button:has-text("Typo Shop")`);
    await page.click('#finSheet button:has-text("Delete")');
    if (await page.locator('#finSheet:not([hidden]) button:has-text("Delete")').count()) await page.click('#finSheet button:has-text("Delete")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    await back(page);
    await none(page);
    const l = await page.evaluate(() => window.__MOCK.ledger.transactions);
    if (l.length !== before + 2 || l.filter((t) => t.payee === 'Corner Bakery').length !== 1 || !l.some((t) => t.payee === 'Shell' && t.amount === -42.2) || l.some((t) => t.payee === 'Typo Shop')) throw new Error('home has ' + JSON.stringify(l.slice(-4)));
    if (await page.evaluate(() => localStorage.getItem('homelab.finances.waiting'))) throw new Error('still kept on the phone');
  } },
  { name: 'The phone, Finances away from home: saved with its answer lost, it is there once', screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.answerLost = true; });
    await add(page, 'Corner Bakery', '6.50');
    await page.waitForSelector(`${card} :text("Corner Bakery")`, { timeout: 3000 });
    await back(page);
    await none(page);
    if ((await there(page, 'Corner Bakery')) !== 1) throw new Error(`home has it ${await there(page, 'Corner Bakery')} times`);
  } },
  { name: 'The phone, Finances away from home: one home refuses keeps none of the others back', screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.unreachable = true; window.__MOCK.refusePayee = 'Bad One'; });
    await add(page, 'Bad One', '5');
    await add(page, 'Corner Bakery', '6.50');
    await back(page);
    await page.waitForSelector(`${card} .bad:has-text("Not saved")`, { timeout: 8000 });
    if ((await there(page, 'Corner Bakery')) !== 1 || await there(page, 'Bad One')) throw new Error('the good one was not saved alone');
    await shot(page, 'away-refused');
    // With it still there, a new one saves at home as ever.
    await add(page, 'Kroger', '30');
    if ((await there(page, 'Kroger')) !== 1) throw new Error('the refused one keeps new ones from being saved');
    // Fixed, it goes too.
    await page.click(`${card} button:has-text("Bad One")`);
    await page.fill('#finSheet label:has-text("Paid to") input', 'Good One');
    await page.click('#finSheet button[type=submit]');
    await none(page);
    if ((await there(page, 'Good One')) !== 1) throw new Error('the one fixed was not saved');
  } },
  { name: 'The phone, Finances opened away from home: a transaction can be added, with nothing of the money kept on the phone', screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const m = await page.evaluate(() => { const l = window.__MOCK.ledger; window.__MOCK.ledger = l; return { ledger: l, finances: window.__MOCK.finances }; });
    const kept = JSON.parse(await page.evaluate(() => localStorage.getItem('homelab.finances.names')));
    const numbers = JSON.stringify([kept.accounts, kept.places, kept.categories]).match(/:-?\d/g);
    if (numbers || /balance|amount|date|limit|rate/.test(JSON.stringify(kept))) throw new Error('more than names is kept: ' + JSON.stringify(kept).slice(0, 400));
    await again(page, { ledger: m.ledger, unreachable: true });
    await page.waitForSelector(`${card} h2:has-text("Away from home"), ${card} h3:has-text("Away from home")`, { timeout: 15000 });
    if (await page.locator('#finRoot :text("could not be read")').count()) throw new Error('says the file could not be read');
    if (!(await page.locator('#error').isHidden())) throw new Error('an error lies over it: ' + (await page.textContent('#error')));
    if (await page.locator('#finRoot .fx-addsplit').count()) throw new Error('the usual Add shows, with things that need home');
    if ((await page.locator(`${card} button.primary`).boundingBox()).height < 44) throw new Error('its button is small for a thumb');
    await shot(page, 'away-opened');
    await add(page, 'Corner Bakery', '6.50', `${card} button:text-is("Add a transaction")`);
    await page.waitForSelector(`${card} :text("Corner Bakery")`, { timeout: 3000 });
    await shot(page, 'away-opened-one');
    // The page closed and opened again, still away: it is still there.
    await again(page, { ledger: m.ledger, unreachable: true });
    await page.waitForSelector(`${card} :text("Corner Bakery")`, { timeout: 15000 });
    await back(page);
    await none(page);
    await page.waitForSelector('#finRoot .fx-board .fx-widget, #finRoot .fx-rows', { timeout: 15000 });
    const l = await page.evaluate(() => window.__MOCK.ledger.transactions);
    if (l.length !== m.ledger.transactions.length + 1 || l.filter((t) => t.payee === 'Corner Bakery').length !== 1 || l.some((t) => !t.date || /^place/.test(t.id))) throw new Error('home has ' + l.length + ' of ' + m.ledger.transactions.length + ': ' + JSON.stringify(l.slice(0, 2)));
  } },
  { name: 'The phone, Finances away from home: a recurring one added waits, and is not offered again', screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const rows = '#finRoot .fx-recurring li:has(button:text-is("Add"))';
    await page.waitForSelector(rows, { timeout: 5000 });
    const n = await page.locator(rows).count();
    await page.evaluate(() => { window.__MOCK.unreachable = true; });
    await page.locator(rows).first().locator('button:text-is("Add")').click();
    await page.waitForSelector(card, { timeout: 5000 });
    if ((await page.locator(rows).count()) !== n - 1) throw new Error(`${await page.locator(rows).count()} offered, after one of ${n} was added`);
  } },
];
