// Finances' smokes: whether checking's forecast can be relied on. Each paycheck line by line with what is left after it, what
// goes that no bill plans, the household's own number beside it, and how close the forecast came before.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { finances, ledgerMonths, paidCards } from '../fixtures/finances.mjs';
import { finTab } from '../fixtures/steps-finances.mjs';

const plan = finances.plan;
// Debit card shopping in every two weeks of the last ten: $70, and once $900 for a sofa, which is no habit.
const debit = Array.from({ length: 6 }, (_, k) => [3, 9].map((n) => {
  const d = new Date(Date.UTC(2026, 9, 30 - 14 * k - n));
  return { id: `deb${k}${n}`, date: d.toISOString().slice(0, 10), account: 'chk', amount: n === 3 ? -40 : -30, payee: n === 3 ? 'Corner market' : 'Farm stand', category: 'Other' };
})).flat();
const sofa = { id: 'sofa', date: '2026-10-02', account: 'chk', amount: -900, payee: 'Sofa shop', category: 'Other' };
/** Three paychecks behind: what was said of each, and checking typed in that day. */
export const said = [{ last: '2026-09-24', on: '2026-09-11', left: 900, in: 2150, out: 1800 }, { last: '2026-10-08', on: '2026-09-25', left: 1000, in: 2400, out: 1500 }, { last: '2026-10-22', on: '2026-10-09', left: 1200, in: 0, out: 400 }];
export const kept = [{ date: '2026-09-24', amount: 912.5 }, { date: '2026-10-08', amount: 955 }, { date: '2026-10-22', amount: 1200 }];
const mock = {
  ledger: { ...ledgerMonths, transactions: [...debit, sofa] },
  finances: { ...finances, plan: { ...plan, said, payments: plan.payments.filter((x) => x.kind !== 'spending'), accounts: plan.accounts.map((a) => (a.id === finances.checking ? { ...a, history: kept } : a)) } },
};
const cents = (t) => Math.round(+t.replace(/[^\d.−-]/g, '').replace('−', '-') * 100);

/** Every line's amount and what it says is left after it. */
const lines = (page) => page.$$eval('.fx-paycheck .fx-rows > li', (all) => all.map((li) => ({ title: li.querySelector('strong, .fx-rowtitle, b')?.textContent || li.textContent.slice(0, 40), figures: [...li.querySelectorAll('.when .fx-amount')].map((a) => a.textContent) })));

const addsUp = async (page) => {
  await page.waitForSelector('.fx-paycheck .fx-rows li', { timeout: 5000 });
  const all = (await lines(page)).filter((l) => l.figures.length);
  let at = cents(all[0].figures[0]), end = 0;
  for (const l of all.slice(1)) {
    if (l.figures.length === 2) {
      at += cents(l.figures[0]);
      if (Math.abs(at - cents(l.figures[1])) > 0) throw new Error(`${l.title}: ${l.figures.join(', ')}, by hand ${at / 100}`);
    } else if (/^Left on/.test(l.title) && (end = cents(l.figures[0])) !== at) throw new Error(`the last line leaves ${at / 100}, the paycheck ${end / 100}`);
  }
  if (!end) throw new Error('no line says what is left at the end: ' + JSON.stringify(all.map((l) => l.title)));
  return end;
};

const shot = async (page, name, of) => { if (process.env.SMOKE_SHOTS) await page.locator(of).screenshot({ path: `${process.env.SMOKE_SHOTS}/trust-${name}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };

/** What you'll have: every line's figure, by its title. */
const sum = async (page) => Object.fromEntries((await page.$$eval('.fx-addup .fx-rows > li:not(.fx-addparts)', (all) => all.filter((li) => !li.closest('.fx-addparts')).map((li) => [li.querySelector('.grow > strong')?.textContent, li.querySelector('.when')?.textContent]))).filter(([k, n]) => k && n).map(([k, n]) => [k, cents(n)]));

export const financesTrustSmokes = [
  ...[null, ['companion', 'finances', 'can-change']].map((phone) => ({ name: `${phone ? 'The phone' : 'Finances'}: a paycheck adds up line by line`, screen: 'finances', ...(phone ? { phone } : {}), mock, run: async (page) => {
    await finTab(page, phone ? 'Pay › Paycheck' : 'Pay');
    for (let k = 0; k < 3; k++) {
      const rest = page.locator('.fx-paycheck button:text-matches("^Show all")'); // A phone shows the first three.
      if (await rest.count()) await rest.click();
      await addsUp(page);
      await page.click('.fx-paycheck button[aria-label="The next paycheck"]');
    }
    await page.setViewportSize({ width: phone ? 390 : 1280, height: 1600 });
    await shot(page, phone ? 'lines-phone' : 'lines', '.fx-paycheck');
  } })),
  // As the owner's spreadsheet has it: checking now, plus so many paychecks, less the bills, less what the cards owe.
  ...[null, ['companion', 'finances', 'can-change']].map((phone) => ({ name: `${phone ? 'The phone' : 'Finances'}: what you'll have after so many paychecks adds up, and the number typed beside it finds the line that differs`, screen: 'finances', ...(phone ? { phone } : {}), mock: { ...mock, finances: { ...paidCards, plan: { ...paidCards.plan, payments: paidCards.plan.payments.filter((x) => x.kind !== 'spending') } } }, run: async (page) => {
    await finTab(page, phone ? 'Pay › Paycheck' : 'Pay');
    const card = page.locator('.fx-addup');
    await card.waitFor({ timeout: 5000 });
    let left = 0;
    for (let k = 0; k < 3; k++) {
      const s = await sum(page), said = await card.locator('.fx-periodname').innerText();
      left = s['Left in checking'];
      const by = Object.entries(s).filter(([name]) => !/^Left in/.test(name)).reduce((t, [, n]) => t + n, 0);
      if (by !== left) throw new Error(`${said}: the lines come to ${by / 100}, it says ${left / 100}: ${JSON.stringify(s)}`);
      const last = cents(await page.locator('.fx-paycheck li:has-text("Left on") .when').innerText());
      if (last !== left) throw new Error(`${said}: ${left / 100}, but the paycheck's own lines end at ${last / 100}`);
      if (!s['Credit cards']) throw new Error(`${said}: what the cards owe is not taken off: ${JSON.stringify(s)}`);
      await page.click('.fx-addup button[aria-label="One paycheck more"]');
    }
    const s = await sum(page);
    left = s['Left in checking'];
    // About $5 a day on the debit card that no bill plans; the $900 sofa is not a habit.
    if (!/About −?\$[\d,]+ if other spending goes as usual, \$5 a day/.test(await card.innerText())) throw new Error('the usual other spending is not said, or not right: ' + (await card.innerText()).match(/About[^\n]*/)?.[0]);
    // A line opened says what it is made of, and that comes to the line.
    await card.locator('.rowopen:has-text("Bills")').click();
    const parts = (await card.locator('.fx-addparts .when').allInnerTexts()).reduce((t, x) => t + cents(x), 0);
    if (parts !== s.Bills) throw new Error(`the bills come to ${parts / 100}, not ${s.Bills / 100}`);
    const ends = await card.evaluate((c) => [c.querySelector('.fx-addparts .when'), c.querySelector('.fx-rows > li:first-child .when')].map((e) => Math.round(e.getBoundingClientRect().right)));
    if (ends[0] !== ends[1]) throw new Error(`the parts end at ${ends[0]}, the lines at ${ends[1]}`);
    // The cards on one line; opened, what each owes now by itself, which comes with what is still to go on them to the line.
    await card.locator('.rowopen:has-text("Bills")').click();
    await card.locator('.rowopen:has-text("Credit cards")').click();
    const owed = (await card.locator('.fx-addparts li:has-text("Owes now") .when').allInnerTexts()).reduce((t, x) => t + cents(x), 0), all = (await card.locator('.fx-addparts .when').allInnerTexts()).reduce((t, x) => t + cents(x), 0);
    if (all !== s['Credit cards'] || !owed) throw new Error(`the cards come to ${all / 100}, not ${s['Credit cards'] / 100}, ${owed / 100} of it owed now`);
    await page.setViewportSize({ width: phone ? 390 : 1280, height: 1600 });
    await card.locator('button:text-is("Compare")').click();
    const own = card.locator('.fx-comparemine input'), says = async (n) => { await own.fill((n / 100).toFixed(2)); return card.locator('.fx-comparemine [role=status]').innerText(); };
    if (!/The same, to the cent/.test(await says(left))) throw new Error('the same number is not the same');
    const cards = await says(left - owed);
    if (!/What the cards owe now comes to that: yours may not have it/.test(cards)) throw new Error('the cards left out are not found: ' + cards);
    if (!/The bills come to that: yours may have it twice/.test(await says(left + s.Bills))) throw new Error('the bills counted twice are not found');
    if (!/No line here is that amount/.test(await says(left + 1234567))) throw new Error('nothing to go on, and it does not say so');
    await says(left - owed);
    await shot(page, phone ? 'phone' : 'mac', '.fx-addup');
  } })),
  { name: 'Finances: how close the forecast came, each paycheck behind', screen: 'finances', mock, run: async (page) => {
    await finTab(page, 'Pay');
    const card = page.locator('.fx-howclose');
    await card.waitFor({ timeout: 5000 });
    const text = await card.innerText();
    // Off by $12.50, $45 and nothing: the middle one.
    for (const want of [/\$12\.50/, /How far off, usually, over 3 paychecks/, /exactly/, /\$45\.00 less/, /\$12\.50 more/, /Said \$1,000\.00 on Sep 25(?! ·)/]) if (!want.test(text)) throw new Error(`${want} is not in: ${text}`);
    await shot(page, 'close', '.fx-howclose');
  } },
  { name: 'Finances: nothing about how close before a paycheck has gone by', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay');
    await page.waitForSelector('.fx-paycheck', { timeout: 5000 });
    if (await page.locator('.fx-howclose').count()) throw new Error('an empty card');
  } },
];
