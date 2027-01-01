// Finances' smokes: payments, paychecks and the pay period, and their forms.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { finances, ledger, moneyIn, movedIn, paidCards, ratedLoans, since } from '../fixtures/finances.mjs';
import { acctForm, finAdd, finCardPage, finTab, flowTypical } from '../fixtures/steps-finances.mjs';

export const financesBillsSmokes = [
  // A shorter list never moves the choices you are clicking, nor leaves an empty half beside the page's cards.
  ...[[1024, 720], [1280, 800], null].map((size) => ({ name: `Finances: picking a kind of payment holds the page still${size ? ` at ${size[0]}` : ', on a phone'}`, screen: 'finances', ...(!size && { phone: ['companion', 'finances', 'can-change'] }), run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] });
    await finTab(page, size ? 'Bills & paychecks' : 'Recurring', { timeout: 5000 });
    const seg = page.locator('.fx-payments .seg');
    await seg.waitFor({ timeout: 5000 });
    if (size) {
      const cards = await page.evaluate(() => { const b = document.querySelector('.fx-pagecards > .fx-board'); return { board: b.getBoundingClientRect().right, last: b.lastElementChild.getBoundingClientRect().right, two: getComputedStyle(b).gridTemplateColumns.split(' ').length === 2 }; });
      if (cards.two && cards.board - cards.last > 2) throw new Error('an empty half beside the last card: ' + JSON.stringify(cards));
    }
    // As far down as the whole list goes, the choices still on the screen.
    const top = () => page.evaluate(() => document.querySelector('.fx-payments .seg').getBoundingClientRect().top);
    await page.evaluate(() => { const m = document.querySelector('main'); m.scrollTop += document.querySelector('.fx-payments .seg').getBoundingClientRect().top - m.getBoundingClientRect().top - 60; });
    await page.waitForTimeout(100);
    const at = await top();
    // Every picture drawn on the way counts, not only where it comes to rest. The click comes right after a reading: between
    // a frame and its reading, the next would be of a page not drawn yet (it failed now and then, on main too).
    await page.evaluate(() => { window.__tops = []; const see = () => { window.__tops.push(document.querySelector('.fx-payments .seg').getBoundingClientRect().top); window.__pick?.(); window.__pick = null; requestAnimationFrame(() => setTimeout(see)); }; see(); });
    for (const kind of ['Cards', 'Bills', 'Subscriptions', 'Saving', 'Spending', 'All']) {
      await page.evaluate((k) => { window.__pick = () => [...document.querySelectorAll('.fx-payments .seg button')].find((b) => b.textContent.startsWith(k)).click(); }, kind);
      await page.waitForTimeout(150);
      if (Math.abs((await top()) - at) > 1) throw new Error(`${kind} moved the choices from ${at} to ${await top()}`);
    }
    const moved = await page.evaluate((y) => window.__tops.filter((t) => Math.abs(t - y) > 1).length, at);
    if (moved) throw new Error(`the choices were drawn out of place ${moved} times`);
    // Back at the top, a short list leaves no empty room under the page.
    await page.evaluate(() => [...document.querySelectorAll('.fx-payments .seg button')].find((b) => b.textContent.startsWith('Cards')).click());
    await page.waitForTimeout(900);
    await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
    await page.waitForTimeout(150);
    if (await page.evaluate(() => document.getElementById('finRoot').style.minHeight)) throw new Error('the room it kept is still there');
  } })),
  // This month's bills: what is paid and what is still to come, of the plan's payments; on a phone too.
  ...[false, true].map((phone) => ({ name: `Finances: this month's bills, paid and still to come${phone ? ', on a phone' : ''}`, screen: 'finances', ...(phone && { phone: ['companion', 'finances', 'can-change'] }), run: async (page) => {
    if (phone) {
      // The page's top is the title and its buttons on one line, over the menu.
      const [h1, add] = await page.evaluate(() => ['#finRoot h1', '#finRoot .fx-addsplit > .btn'].map((q) => { const r = document.querySelector(q).getBoundingClientRect(); return { top: r.top, bottom: r.bottom, right: r.right }; }));
      if (add.top > h1.bottom || add.right > 390) throw new Error(`Add is not beside the title: ${JSON.stringify([h1, add])}`);
      if ((await page.getAttribute('#finRoot .fx-addsplit > .btn', 'aria-label')) !== 'Add a transaction') throw new Error('Add does not say what it adds');
    }
    await finTab(page, phone ? 'Recurring' : 'Bills & paychecks', { timeout: 5000 });
    const card = page.locator('.fx-monthbills');
    await card.waitFor({ timeout: 5000 });
    const text = (await card.innerText()).replace(/\s+/g, ' ');
    // The preview's October: Verizon, Lumora Pro and the Roth IRA paid; Saturday's groceries left.
    if (!/October's bills/.test(text) || !/\$200\.00 Still to come, 1 payment/.test(text) || !/\$545\.00 Paid, 3 payments/.test(text)) throw new Error(`reads ${text}`);
    if ((await card.locator('.fx-budgetbar').getAttribute('aria-label')) !== '73% paid') throw new Error('the bar is not 73%');
  } })),
  // A form opens at its top with the cursor in its first field; a command's sheet keeps the focus on its first button.
  // What is on the cards and not in this paycheck's bills: said beside Bills left, by card on hover, and gone when nothing is owed.
  { name: 'Finances: what is on the cards already is beside the bills left', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finOnCards', { timeout: 5000 });
    // Chase Freedom's 1,240.55 and 84.10 pending, with Amex Gold's all paid by the end of the paycheck shown, it isn't said.
    if (!(await page.textContent('#finOnCards .fx-figure')).includes('−$1,324.65')) throw new Error(await page.textContent('#finOnCards'));
    await page.click('#finOnCards');
    const card = page.locator('.fx-working:has-text("Left with those paid too")');
    await card.waitFor({ timeout: 3000 });
    const says = (await card.textContent()).replace(/\s+/g, ' ');
    for (const w of ['Chase Freedom', '−$1,324.65', '−$584.88']) if (!says.includes(w)) throw new Error(`no ${w}: ${says}`);
    if (says.includes('Amex')) throw new Error('a card paid by then is listed: ' + says);
  } },
  { name: 'Finances: nothing on the cards, nothing said of them', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.kind === 'card' ? { ...a, balance: 0, pending: 0 } : a)) } } }, run: async (page) => {
    await page.waitForSelector('#finNow', { timeout: 5000 });
    if (await page.locator('#finOnCards').count()) throw new Error('it shows with nothing owed');
  } },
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
  { name: 'On the smallest phone: a form’s title is whole, its picture round, and level with the ✕', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 320, height: 568 });
    for (const [tab, title, picture] of [['Pay', 'Add a paycheck', true], ['Goals', 'Add a goal', false]]) {
      await finTab(page, tab, { timeout: 5000 });
      await page.locator('#finances button:has-text("Add")').filter({ visible: true }).first().click();
      const head = page.locator('#finSheet .formhead');
      await head.waitFor({ timeout: 3000 });
      const m = await head.evaluate((e) => {
        const h = e.querySelector('h2'), pic = e.firstElementChild === h ? null : e.firstElementChild.getBoundingClientRect(), mid = (r) => (r.top + r.bottom) / 2;
        const x = [...e.closest('.sheet').querySelectorAll('button')].find((b) => /close/i.test(b.getAttribute('aria-label') || b.title || ''));
        return { says: h.textContent, cut: h.scrollWidth > h.clientWidth + 1, pic: pic && [Math.round(pic.width), Math.round(pic.height)], off: x ? Math.round(Math.abs(mid(h.getBoundingClientRect()) - mid(x.getBoundingClientRect()))) : null };
      });
      if (m.says !== title || m.cut) throw new Error(`${tab}: its title is cut or wrong: ${JSON.stringify(m)}`);
      if (picture !== !!m.pic || (m.pic && m.pic[0] !== m.pic[1])) throw new Error(`${tab}: its picture is out of shape: ${JSON.stringify(m)}`);
      if (m.off === null || m.off > 3) throw new Error(`${tab}: the title isn't level with the ✕: ${JSON.stringify(m)}`);
      await page.keyboard.press('Escape');
      await head.waitFor({ state: 'hidden', timeout: 3000 });
    }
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
    await page.click('#finAfterPay');
    const card = '.fx-clear .hovercard:has(.fx-working):visible';
    await page.waitForSelector(card, { timeout: 5000 });
    const text = await page.textContent(card);
    for (const want of ['Checking now', 'Groceries and gas', 'Mortgage', 'Netflix', 'Peloton', "Alex's paycheck", 'Once the paycheck is in', '2,557.91', 'One payment due']) {
      if (!text.includes(want)) throw new Error(`how it adds up has no ${want}: ${text}`);
    }
    // The keyboard reaches the other: its working starts from the balance as typed in, with what has happened since.
    await page.mouse.move(0, 0);
    await page.focus('#finNow');
    await page.keyboard.press('Enter');
    await page.waitForSelector(card, { timeout: 5000 });
    const since = await page.textContent(card);
    if (!since.includes('Checking, typed in') || !since.includes('Shell') || !since.includes('2,560.60')) throw new Error(`checking now's working: ${since}`);
    await page.keyboard.press('Escape');
    await page.waitForSelector(card, { state: 'hidden', timeout: 5000 });
  } },
  { name: 'The phone, view only: a tap on checking after the paycheck shows how it adds up', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Dashboard › Paycheck');
    await page.waitForSelector('.fx-clear #finAfterPay', { timeout: 5000 });
    await page.click('#finAfterPay');
    await page.waitForSelector('.fx-clear .hovercard:has(.fx-working):visible', { timeout: 5000 });
    const box = await page.$eval('.fx-clear .hovercard:has(.fx-working)', (e) => { const r = e.getBoundingClientRect(); return { l: r.left, r: r.right, w: innerWidth }; });
    if (box.l < 0 || box.r > box.w) throw new Error(`the card leaves the screen: ${JSON.stringify(box)}`);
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
    for (const [tab, sel] of [['Recurring', '.fx-payments li:has-text("Netflix")'], ['Pay › Income', '.fx-person h2:has-text("Alex")'], ['Accounts', '.fx-acctgroup li:has-text("RAV4")'], ['Dashboard', '.fx-lead']]) {
      await finTab(page, tab);
      await page.waitForSelector(sel, { timeout: 5000 });
    }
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
  // The picker's 640 logos held the form back for seconds: only those near the view are drawn, the rest as they come to it.
  { name: 'Finances: the logo picker draws the logos in view, and the rest as they are scrolled to', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    // The logos are a click away: the form is its details, not a wall of them.
    if (await page.$('#finSheet .brandgrid')) throw new Error('Add a payment opens on its logos');
    await page.click('#finSheet button:text-is("Change logo")');
    const grid = page.locator('#finSheet .brandgrid');
    await grid.locator('.fmark.logo').first().waitFor({ timeout: 5000 });
    const tiles = await grid.locator('button').count(), drawn = await grid.locator('.fmark.logo').count();
    if (tiles < 600 || drawn > 120) throw new Error(`${drawn} of ${tiles} logos drawn at once`);
    await grid.evaluate((g) => { g.scrollTop = g.scrollHeight / 2; });
    await page.waitForFunction(() => {
      const g = document.querySelector('#finSheet .brandgrid'), r = g.getBoundingClientRect();
      const seen = [...g.querySelectorAll('button[data-brand]')].filter((b) => { const t = b.getBoundingClientRect(); return t.bottom > r.top && t.top < r.bottom; });
      return seen.length > 4 && seen.every((b) => b.querySelector('.fmark.logo'));
    }, null, { timeout: 5000 });
  } },
  // Usability task 15, item 3: the logo grid is one Tab stop (arrows inside), after Name and Amount, so Tab reaches Name at once.
  { name: 'Finances: from opening Add a payment, Tab reaches Name in 5 presses or fewer, and the logos by arrow keys', screen: 'finances', run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 5000 });
    const onName = () => page.evaluate(() => { const a = document.activeElement; return !!a && a.matches('#finSheet input') && !!a.closest('label')?.textContent?.startsWith('Name'); });
    let presses = 0;
    while (!(await onName()) && presses < 6) { await page.keyboard.press('Tab'); presses++; }
    if (!(await onName())) throw new Error('Tab took more than 5 presses to reach Name');
    await page.click('#finSheet button:text-is("Change logo")');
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
    await finCardPage(page, '.fx-paycheck');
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
  // Budgets on a phone, with the Mac having kept something else meanwhile: one Save keeps both.
  { name: 'Finances: budgets saved on a phone go in beside another device’s change', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { financesConflict: true, finances: { ...finances, plan: { ...finances.plan, budgets: [{ category: 'Groceries', amount: 600 }] } } }, run: async (page) => {
    await finTab(page, 'Budgets');
    await page.click('#finRoot .finbody button:text-matches("^(Edit|Set budgets)")', { timeout: 5000 });
    await page.fill('#finSheet input[aria-label="Budget 1 amount"]', '777');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
    if (saved?.cushion !== 750 || saved.budgets[0].amount !== 777) throw new Error(`saved cushion ${saved?.cushion}, budget ${saved?.budgets?.[0]?.amount}`);
    if (await page.isVisible('#error')) throw new Error('it still says it was changed elsewhere');
  } },
  { name: 'Finances: a save after another device’s, to the same thing, says so by Save and keeps the form', screen: 'finances', mock: { financesConflict: true, financesElsewhere: { cushion: 750, payments: [] } }, run: async (page) => {
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.fill('#finSheet label:has-text("Amount") input', '40');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#error:not([hidden]):has-text("changed on another device")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .formerr:has-text("changed on another device")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.financesReads >= 2, null, { timeout: 5000 });
    if (!(await page.isVisible('#finSheet')) || (await page.inputValue('#finSheet label:has-text("Name") input')) !== 'Gym') throw new Error('the form closed or lost what was typed');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
    if (saved?.cushion !== 750 || !saved.payments.some((x) => x.name === 'Gym')) throw new Error(`saved cushion ${saved?.cushion}, payments ${saved?.payments.map((x) => x.name)}`);
  } },
  { name: 'Finances: every account after each paycheck, and a column picks its paycheck', screen: 'finances', run: async (page) => {
    // BofA Savings: $6,500 today; Alex's Nov 6 check moves $200 into it, and it earns its interest.
    await finTab(page, 'Pay', { timeout: 5000 });
    const cell = async (row, col) => (await page.getAttribute(`.fx-foretable tr:has(th:has-text("${row}")) td:nth-of-type(${col})`, 'title', { timeout: 5000 }));
    if (!(await cell('BofA Savings', 2)).includes('$6,712.22')) throw new Error(`savings after Nov 6: ${await cell('BofA Savings', 2)}`);
    if (!(await cell('Chase Checking', 2)).includes('$739.77')) throw new Error(`checking after Nov 6: ${await cell('Chase Checking', 2)}`);
    await page.click('.fx-foretable thead button:has-text("Nov 20")');
    await page.waitForSelector('.fx-foretable thead button[aria-pressed=true]:has-text("Nov 20")', { timeout: 5000 });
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
  { name: 'Finances: a paycheck\'s deductions show without its gross', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.map((e) => (e.id === 'alex' ? { ...e, gross: 0 } : e)) } } }, run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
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
  { name: 'Finances: money moved in from savings comes in, and a check into savings says where it goes', screen: 'finances', mock: { finances: movedIn }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-paycheck li:has-text("From savings"):has-text("from BofA Savings") .fx-in:has-text("+$500.00")', { timeout: 5000 });
    // It counts toward what the paycheck leaves: $331.86 without it.
    await page.waitForSelector('.fx-paycheck .fx-badge.fx-in:has-text("+$831.86")', { timeout: 5000 });
    await finTab(page, 'Pay › Income');
    await page.$$eval('.fx-paymonth', (ms) => ms.forEach((m) => { m.open = true; }));
    await page.waitForSelector('.fx-paydays li:has-text("Sam (into BofA Savings)"):has-text("+$640.00")', { timeout: 5000 });
  } },
  { name: 'Finances: Recurring keeps saving apart from spending', screen: 'finances', run: async (page) => {
    // Savings ($200 every 2 weeks, $433.33 a month) and the Roth IRA ($250) are kept, $683 a month; Alex's 401(k), $397 a
    // month, is kept before the pay. A typical month is the Dashboard's Cash flow now (F12: said once, not on Recurring too):
    // spending without them, left over after them, and saved as a share of the pay with the 401(k) in, ($683 + $397) of
    // ($7,058 + $397), 14%.
    const flow = (await page.textContent('.fx-dash .fx-flow', { timeout: 5000 })).replace(/\s+/g, '');
    for (const want of ['+$1,110', 'Spent$5,265', 'Saved14%']) if (!flow.includes(want)) throw new Error(`Cash flow, ${want}: ${flow}`);
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('#finRoot .fx-payments .seg button:has-text("Spending")');
    const names = await page.$$eval('.fx-payments li', (lis) => lis.map((li) => li.querySelector('.grow > strong')?.textContent));
    if (names.join() !== 'Groceries and gas') throw new Error(`Spending shows ${names}`);
  } },
  // Pay's next paychecks month by month, each with how many and what they bring: December has four (Alex's Jan 1 moved
  // to Dec 31), and January, read to its end, is whole.
  { name: 'Finances: the next paychecks by month, each with its total', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
    const heads = await page.$$eval('.fx-paydays .fx-paymonth summary', (hs) => hs.map((h) => h.textContent.replace(/\s+/g, ' ').trim()));
    const want = ['November · 3 paychecks+$6,700.00', 'December · 4 paychecks, one extra+$8,850.00', 'January 2027 · 3 paychecks+$6,700.00'];
    if (JSON.stringify(heads) !== JSON.stringify(want)) throw new Error(`months: ${JSON.stringify(heads)}`);
    await page.$$eval('.fx-paymonth', (ms) => ms.forEach((m) => { m.open = true; }));
    await page.waitForSelector('.fx-paymonth[aria-label="December"] li:has-text("Thu, Dec 31"):has-text("New Year")', { timeout: 5000 });
  } },
  // Recurring's payments say what those shown come to a month and a year (All: the typical month's spent and saved
  // together), and follow the filter; Subscriptions has its own summary instead.
  { name: 'Finances: the payments shown say what they come to a month', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const said = () => page.textContent('.fx-payments .fx-paysum', { timeout: 5000 }).then((t) => t.replace(/\s+/g, ' ').trim());
    if ((await said()) !== 'About $5,948.10 a month, $71,377 a year') throw new Error(`all: ${await said()}`);
    await page.click('.fx-payments .seg button:has-text("Bills")');
    if (!/^About \$[\d,]+\.\d\d a month, \$[\d,]+ a year$/.test(await said())) throw new Error(`bills: ${await said()}`);
    await page.click('.fx-payments .seg button:has-text("Subscriptions")');
    if (await page.$('.fx-payments .fx-paytotal')) throw new Error('Subscriptions has a second total');
  } },
  // Accounts: what is owned and owed on top, the kinds in two columns with no hole beside a long one, and no table under them.
  ...[1280, 1024, 700].map((width) => ({ name: `Finances: Accounts is a sum and its cards, side by side where there is room, at ${width}`, screen: 'finances', run: async (page) => {
    await page.setViewportSize({ width, height: 800 });
    await finTab(page, 'Accounts', { timeout: 5000 });
    const sum = (await page.textContent('#finRoot .fx-acctsum .fx-tiles', { timeout: 5000 })).replace(/\s+/g, '');
    if (sum !== 'Youown$498,812Youowe$300,351Together$198,462') throw new Error(`on top: ${sum}`);
    if (await page.$('#finRoot .fx-accounts table')) throw new Error('the paycheck-by-paycheck table is still on Accounts');
    const cards = await page.$$eval('#finRoot .fx-acctgroup', (cs) => cs.map((c) => { const r = c.getBoundingClientRect(); return { x: Math.round(r.left), top: r.top, bottom: r.bottom }; }));
    const lanes = [...new Set(cards.map((c) => c.x))];
    if (lanes.length !== (width > 700 ? 2 : 1)) throw new Error(`${lanes.length} columns at ${width}`);
    for (const x of lanes) { const l = cards.filter((c) => c.x === x).sort((a, b) => a.top - b.top); l.slice(1).forEach((c, i) => { const gap = c.top - l[i].bottom; if (gap < 6 || gap > 30) throw new Error(`a gap of ${gap} between two cards`); }); }
    await assertCleanLayout(page);
  } })),
  // A payment's form lists its last few from the transactions linked to it, each with how far it was from the plan,
  // and their average when they differ; one with none has no such list.
  { name: 'Finances: a payment\'s form says what it was paid lately', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions,
    { id: 'e1', date: '2026-08-18', account: 'chk', amount: -140, payee: 'FPL', payment: 'electric' },
    { id: 'e2', date: '2026-09-18', account: 'chk', amount: -131.1, payee: 'FPL', payment: 'electric' },
    { id: 'e3', date: '2026-10-18', account: 'chk', amount: -152.4, payee: 'FPL', payment: 'electric' }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    // An amount that's about right says so beside the figure, not as a word left over on the line under its name.
    const electric = await page.innerText('.fx-payments li:has(.grow > strong:text-is("Electric"))');
    if (!/≈\s*\$140\.00/.test(electric) || /about/i.test(electric)) throw new Error('Electric says ' + electric);
    await page.click('.fx-payments li:has(.grow > strong:text-is("Electric")) button');
    await page.waitForSelector('#finSheet .paidlately h3:has-text("Paid lately, $141.17 on average")', { timeout: 5000 });
    const rows = await page.$$eval('#finSheet .paidlately li', (l) => l.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['Sun, Oct 18FPL$12.40 more$152.40', 'Fri, Sep 18FPL$8.90 less$131.10', 'Tue, Aug 18FPL$140.00'])) throw new Error(`rows: ${JSON.stringify(rows)}`);
    await page.click('#finSheet button:text-is("Cancel")');
    await page.click('.fx-payments li:has(.grow > strong:text-is("Internet")) button');
    await page.waitForSelector('#finSheet:not([hidden]) h2', { timeout: 5000 });
    if (await page.$('#finSheet .paidlately')) throw new Error('a payment never paid lists what it was paid');
  } },
  // Pay: each person's take-home a year too; one with no gross or deductions typed in says what they would show, with
  // Add them opening the form. None on a phone allowed only to look.
  { name: 'Finances: Pay says a year\'s take-home, and asks for the gross where none is typed', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Alex") .fx-caption:text-is("Take-home, each paycheck · about $55,900 a year")', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Jordan") .fx-caption:text-is("Take-home, each paycheck · about $28,800 a year")', { timeout: 5000 });
    if (await page.$('.fx-person:has-text("Alex") .fx-payhint')) throw new Error('Alex, with a gross, is asked for one');
    await page.click('.fx-person:has-text("Jordan") .fx-payhint button:text-is("Add them")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Jordan")', { timeout: 5000 });
  } },
  // A raise from a day on: typed in Jordan's form, saved oldest first; Pay then lists it under the take-home, with how much more.
  { name: 'Finances: a raise typed into a paycheck is saved and listed ahead on Pay', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
    if (await page.$('.fx-paychanges')) throw new Error('pay changes are listed with none typed in');
    await page.click('.fx-person:has-text("Jordan") button[aria-label="Edit Jordan\'s pay"]');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Jordan")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Add a raise or pay change")');
    await page.fill('#finSheet .chgrow input[aria-label="Take-home from then"]', '2650');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet .formerr:has-text("Give each pay change its day.")', { timeout: 5000 });
    await page.fill('#finSheet .chgrow input[aria-label="Pay from"]', '2027-01-01');
    await page.click('#finSheet button:text-is("Add a raise or pay change")');
    await page.fill('#finSheet .chgrow >> nth=1 >> input[aria-label="Pay from"]', '2026-12-01');
    await page.fill('#finSheet .chgrow >> nth=1 >> input[aria-label="Take-home from then"]', '2500');
    await page.fill('#finSheet .chgrow >> nth=1 >> input[aria-label="Gross from then"]', '3300');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1));
    const j = saved?.people.find((q) => q.id === 'jordan');
    if (JSON.stringify(j?.changes) !== JSON.stringify([{ from: '2026-12-01', net: 2500, gross: 3300 }, { from: '2027-01-01', net: 2650 }]) || j.net !== 2400) throw new Error(`saved ${JSON.stringify(j)}`);
    const rows = await page.$$eval('.fx-person:has-text("Jordan") .fx-paychanges li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 2 || !/From 1 Dec|From Dec 1/.test(rows[0]) || !rows[0].includes('$100.00 more') || !rows[0].includes('$2,500.00') || !/From (1 Jan|Jan 1), 2027/.test(rows[1]) || !rows[1].includes('$150.00 more')) throw new Error(`listed ${JSON.stringify(rows)}`);
    if (await page.$('.fx-person:has-text("Alex") .fx-paychanges')) throw new Error('Alex, with no change, lists one');
  } },
  // A raise already in: the take-home shown, and the year's, are the pay now; the change before today is no longer listed.
  { name: 'Finances: a raise already in is the take-home Pay shows', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.map((e) => (e.id === 'jordan' ? { ...e, changes: [{ from: '2026-10-01', net: 2500 }] } : e)) } } }, run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
    await page.waitForSelector('.fx-person:has-text("Jordan") .fx-caption:text-is("Take-home, each paycheck · about $30,000 a year")', { timeout: 5000 });
    if (await page.$('.fx-person:has-text("Jordan") .fx-paychanges')) throw new Error('a change before today is listed as ahead');
  } },
  // The forecast: every account after each paycheck, or each month for a year; a column picked is the paycheck under it.
  { name: 'Finances: Paychecks says what every account comes to after each paycheck, and each month', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    const row = (name) => page.locator(`.fx-foretable tbody tr:has(th:has-text("${name}"))`).evaluate((r) => [...r.querySelectorAll('td')].map((c) => c.textContent.trim()));
    await page.waitForSelector('.fx-foretable tbody tr:has-text("BofA Savings")', { timeout: 5000 });
    const at = async (name, want) => { const got = (await row(name)).slice(0, 3); if (got.join() !== want) throw new Error(`${name}: ${got.join(' ')}`); };
    await at('Starts with', '$2,512,$408,$740'); await at('Comes in', '$0,$2,150,$2,150'); await at('Goes out', '−$2,104,−$1,818,−$1,820');
    await at('Chase Checking', '$408,$740,$1,070'); await at('BofA Savings', '$6,504,$6,712,$6,915'); await at('Amex Gold', '−$386,−$110,−$160');
    if (!(await page.textContent('.fx-foretop .fx-stat, .fx-foretop')).includes('$407.91')) throw new Error('checking\'s lowest is not said');
    if (!(await page.$('.fx-foretable tbody tr:has(th:has-text("Chase Checking")) td .fx-warn:text-is("$408")'))) throw new Error('under the cushion is not yellow');
    if (await page.$('.fx-foretable th:has-text("Mortgage")')) throw new Error('loans show before they are asked for');
    await page.click('.fx-forecast button:text-is("Investments and loans")');
    await page.waitForSelector('.fx-foretable th:has-text("Mortgage")', { timeout: 5000 });
    // A paycheck picked is the one under it; stepped on there, it stays in sight here.
    await page.click('.fx-foretable thead button:has-text("Nov 25")');
    await page.waitForSelector('.fx-paycheck .fx-dates:text-is("Nov 25 – Dec 3")', { timeout: 5000 });
    for (let i = 0; i < 9; i++) await page.click('.fx-paycheck button[aria-label="The next paycheck"]');
    await page.waitForSelector('.fx-foretable thead button[aria-pressed="true"]:has-text("Feb 26")', { timeout: 5000 });
    if (await page.isEnabled('.fx-paycheck button[aria-label="The next paycheck"]')) throw new Error('steps past the last paycheck');
    // An account picked is the one drawn.
    await page.click('.fx-foretable th button:has-text("BofA Savings")');
    await page.waitForSelector('.fx-forecast figure[aria-label^="BofA Savings after each paycheck"]', { timeout: 5000 });
    await page.click('.fx-forecast [role=radio]:text-is("By month")');
    await page.waitForFunction(() => document.querySelector('.fx-foretable thead th')?.textContent.startsWith('Oct'), null, { timeout: 5000 });
    await at('Chase Checking', '$2,312,$2,710,$5,769');
    await at('Lowest', '$2,312,$408,$850');
    if (await page.$('.fx-yeartable, .fx-yearahead')) throw new Error('the old year ahead table is still there');
    if (await page.$('.fx-foretable thead button')) throw new Error('a month can be picked as a paycheck');
  } },
  // The card over the forecast (the owner, Dec 23): the day ran into its amount, "May 6$2,709.74", and was said twice; the shaded paycheck had no day.
  { name: 'Finances: the forecast\'s card keeps the day, the amount and the account apart', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay');
    const plot = page.locator('.fx-forecast .fx-plot');
    const card = async (share) => {
      await plot.scrollIntoViewIfNeeded();
      const r = await plot.boundingBox();
      await page.mouse.move(r.x + r.width * share, r.y + 60);
      await page.waitForSelector('.fx-forecast .fx-tip', { timeout: 5000 });
      return page.evaluate(() => {
        const tip = document.querySelector('.fx-forecast .fx-tip'), [day, amount] = [...tip.querySelector('.fx-tiphead').children].map((e) => e.getBoundingClientRect());
        return { day: tip.querySelector('.fx-tiphead span').textContent, under: tip.querySelector('.fx-caption').textContent, gap: amount.left - day.right, lines: day.height };
      });
    };
    for (const share of [0.3, 0.9]) {
      const c = await card(share);
      if (!/^[A-Z][a-z]{2} \d+ paycheck$/.test(c.day) || !/, by [A-Z][a-z]{2} \d+$/.test(c.under)) throw new Error(`the card says ${JSON.stringify(c)}`);
      if (c.gap < 8 || c.lines > 24) throw new Error(`the day runs into its amount: ${JSON.stringify(c)}`);
    }
    const shaded = await page.evaluate(() => {
      const mid = (e) => { const r = e.getBoundingClientRect(); return r.left + r.width / 2; };
      const on = document.querySelectorAll('.fx-forecast .fx-xlabels .on');
      return on.length === 1 ? Math.abs(mid(on[0]) - mid(document.querySelector('.fx-forecast .fx-band'))) : -1;
    });
    if (shaded < 0 || shaded > 3) throw new Error(`the shaded paycheck's day is not under it: ${shaded}`);
    await page.click('.fx-forecast [role=radio]:text-is("By month")');
    const m = await card(0.5);
    if (!m.under.endsWith("at the month's end") || await page.$('.fx-forecast .fx-xlabels .on')) throw new Error(`by month: ${JSON.stringify(m)}`);
  } },
  // Changes tried together stay on the forecast, each figure with how far it is from the plan; nothing is saved until Keep them.
  ...[['', undefined], ['The phone: ', ['companion', 'finances', 'can-change']]].map(([who, phone]) => ({ name: `${who}Finances: changes tried together show on the forecast, and Keep them saves them`, screen: 'finances', phone, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Pay', { timeout: 5000 });
    if (await page.$('.fx-tries, .fx-forediff')) throw new Error('something is tried before it was');
    const add = async (kind, fill) => {
      await page.click('.fx-forecast button:text-is("Try a change")', { timeout: 5000 });
      await page.click(`#finSheet .finway [role=radio]:text-is("${kind}")`, { timeout: 5000 });
      await fill();
      await page.click('#finSheet button:text-is("Add to forecast")', { timeout: 5000 });
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    };
    await add('One-off', async () => {
      await page.selectOption('#finSheet label:has-text("Money") select', 'in');
      await page.fill('#finSheet label:has-text("Name") input', 'Tax refund');
      await page.fill('#finSheet label:has-text("Amount") input', '900');
    });
    await page.waitForSelector('.fx-trychip:has-text("Tax refund"):has-text("+$900")', { timeout: 5000 });
    await add('Save more', async () => { await page.fill('#finSheet label:has-text("Amount") input', '150'); });
    await page.waitForSelector('.fx-trychip:has-text("Into BofA Savings"):has-text("each paycheck")', { timeout: 5000 });
    // The mock takes $100 off for each one added, from the first paycheck on: two, $200.
    await page.waitForSelector('.fx-foretable tr:has(th:has-text("Chase Checking")) .fx-forediff :text-is("−$200")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('trying saved the plan');
    await assertCleanLayout(page);
    await page.click('.fx-trychip:has-text("Tax refund") button');
    await page.waitForSelector('.fx-foretable tr:has(th:has-text("Chase Checking")) .fx-forediff :text-is("−$100")', { timeout: 5000 });
    await page.click('.fx-tries button:text-is("Keep it")');
    await page.waitForSelector('.fx-tries', { state: 'detached', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.at(-1));
    if (saved.to !== 'sav' || saved.amount !== 150 || saved.schedule.every !== 'paycheck') throw new Error(`kept ${JSON.stringify(saved)}`);
    if (await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.some((x) => x.name === 'Tax refund'))) throw new Error('one dropped was kept');
  } })),
  // On a phone each part is a view of its own, not one long page; a paycheck's heading opens it.
  { name: 'The phone: Paychecks is a part at a time, and a paycheck opens from the forecast', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-foretable', { timeout: 5000 });
    const tall = async (what) => { const h = await page.evaluate(() => document.querySelector('#finRoot').getBoundingClientRect().height); if (h > 1700) throw new Error(`${what} is ${Math.round(h)}px of scrolling`); };
    if (await page.$('.fx-paycheck, .fx-person, .fx-fair, .fx-paysettings')) throw new Error('more than the forecast is on the forecast');
    await tall('the forecast');
    await page.click('.fx-foretable thead button >> nth=1');
    await page.waitForSelector('.fx-paycheck .fx-dates:text-is("Nov 6 – Nov 19")', { timeout: 5000 });
    if (await page.$('.fx-forecast')) throw new Error('the forecast is still over the paycheck');
    await tall('a paycheck');
    for (const [view, sel] of [['Income', '.fx-person'], ['More', '.fx-paysettings']]) {
      await page.click(`.fx-payviews [role=radio]:text-is("${view}")`);
      await page.waitForSelector(sel, { timeout: 5000 });
      await tall(view);
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (wide > 0) throw new Error(`${view} scrolls sideways by ${wide}`);
    }
  } },
  // The paychecks before now, from Transactions: what was spent on each.
  { name: 'Finances: Paychecks lists the past ones with what was spent', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › Income', { timeout: 5000 });
    await page.waitForSelector('.fx-pastpay li:has-text("Oct 26"):has-text("$48.20 spent"):has-text("+$2,351.80")', { timeout: 5000 });
    if ((await page.textContent('.fx-pastpay li:has-text("Oct 23")')).includes('−')) throw new Error('a paycheck not in Transactions reads as a loss');
  } },
  // Try a change: a new bill read forward against the year as planned, nothing kept until Keep it; Keep it saves the bill.
  { name: 'Finances: Try a change shows a new bill against the year ahead, and Keep it saves it', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.click('.fx-forecast button:text-is("Try a change")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Try a change")', { timeout: 5000 });
    await page.click('#finSheet .finway [role=radio]:text-is("A new bill")');
    await page.waitForSelector('#finSheet .fx-whatifwait:text-is("Type how much.")', { timeout: 5000 });
    if (await page.isEnabled('#finSheet button:text-is("Keep it")')) throw new Error('Keep it with nothing to keep');
    if (await page.$('#finSheet .fx-whatiftable')) throw new Error('a year ahead with no change in it');
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.fill('#finSheet label:has-text("Amount") input', '100');
    await page.waitForSelector('#finSheet .fx-whatiftable tbody tr', { timeout: 5000 });
    const end = (await page.textContent('#finSheet .fx-whatifsays > div:first-child')).replace(/\s+/g, ' ');
    if (!/Checking at the end of September 2027/.test(end) || !end.includes('$13,535.82') || !end.includes('−$1,200.00')) throw new Error(`the year's end: ${end}`);
    const tried = await page.evaluate(() => window.__MOCK.tried?.at(-1)?.payments?.at(-1));
    if (tried?.name !== 'Gym' || tried.amount !== 100 || tried.schedule.every !== 'month') throw new Error(`tried ${JSON.stringify(tried)}`);
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('trying a change saved the plan');
    await page.click('#finSheet button:text-is("Keep it")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const kept = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.payments?.at(-1));
    if (kept?.name !== 'Gym' || kept.amount !== 100) throw new Error(`kept ${JSON.stringify(kept)}`);
  } },
  { name: 'Finances: Try a change has its kinds whole on the Mac, each on one line', screen: 'finances', run: async (page) => {
    for (const [width, height] of [[1280, 800], [1024, 720]]) {
      await page.setViewportSize({ width, height });
      await finTab(page, 'Pay', { timeout: 5000 });
      await page.click('.fx-forecast button:text-is("Try a change")');
      await page.waitForSelector('#finSheet .finway [role=radio]:text-is("Extra on a debt")', { timeout: 5000 });
      const kinds = await page.$$eval('#finSheet .finway [role=radio]', (els) => els.map((e) => { const r = document.createRange(); r.selectNodeContents(e); return { says: e.textContent, lines: new Set([...r.getClientRects()].map((c) => Math.round(c.top))).size, cut: r.getBoundingClientRect().width > e.clientWidth }; }));
      if (kinds.length !== 6 || kinds.some((k) => k.lines !== 1 || k.cut)) throw new Error(`at ${width}: ${JSON.stringify(kinds)}`);
      await assertCleanLayout(page);
      await page.click('#finSheet button:text-is("Cancel")');
    }
  } },
  { name: 'Finances on a phone: Try a change has its kinds whole, each on one line', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    for (const [width, height] of [[390, 844], [382, 580], [320, 640]]) {
      await page.setViewportSize({ width, height });
      await finTab(page, 'Pay', { timeout: 5000 });
      await page.click('.fx-forecast button:text-is("Try a change")');
      await page.waitForSelector('#finSheet .finway [role=radio]:text-is("Extra on a debt")', { timeout: 5000 });
      const kinds = await page.$$eval('#finSheet .finway [role=radio]', (els) => els.map((e) => { const r = document.createRange(); r.selectNodeContents(e); return { says: e.textContent, lines: new Set([...r.getClientRects()].map((c) => Math.round(c.top))).size, cut: r.getBoundingClientRect().width > e.clientWidth }; }));
      if (kinds.length !== 6 || kinds.some((k) => k.lines !== 1 || k.cut)) throw new Error(`at ${width}: ${JSON.stringify(kinds)}`);
      // The months below: a table with its heads, every amount under its own.
      await page.click('#finSheet .finway [role=radio]:text-is("A new bill")');
      await page.fill('#finSheet label:has-text("Amount") input', '100');
      await page.waitForSelector('#finSheet .fx-whatiftable tbody tr', { timeout: 5000 });
      const months = await page.$$eval('#finSheet .fx-whatiftable tr', (l) => l.map((r) => [...r.children].map((c) => Math.round(c.getBoundingClientRect().right))));
      if (!await page.isVisible('#finSheet .fx-whatiftable th:text-is("As planned")')) throw new Error(`at ${width}: the amounts have no heads`);
      if (months.length < 3 || months.some((r) => String(r) !== String(months[0]))) throw new Error(`at ${width}: the columns don't line up: ${JSON.stringify(months)}`);
      const wide = await page.$eval('#finSheet .fx-whatiftable', (t) => t.scrollWidth - t.clientWidth);
      if (wide > 1) throw new Error(`at ${width}: the table is ${wide}px too wide`);
      await assertCleanLayout(page);
      await page.click('#finSheet button:text-is("Cancel")');
    }
  } },
  // Extra on a debt: both orders side by side, the one picked read forward, and kept as a payment to that debt.
  { name: 'Finances: Try a change puts extra on a debt, highest rate or smallest first', screen: 'finances', mock: { finances: { ...finances, loans: ratedLoans } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.click('.fx-forecast button:text-is("Try a change")');
    await page.click('#finSheet .finway [role=radio]:text-is("Extra on a debt")', { timeout: 5000 });
    if (await page.locator('#finSheet .fx-debtway').count()) throw new Error('two ways with no amount');
    await page.fill('#finSheet label:has-text("Extra a month") input', '200');
    const ways = await page.$$eval('#finSheet .fx-debtway', (xs) => xs.map((x) => x.textContent));
    if (ways.length !== 2 || !/^Highest rate first.*Debt-free [A-Z][a-z]{2} 20\d\d.*less interest$/.test(ways[0]) || !/^Smallest balance first/.test(ways[1])) throw new Error('the ways: ' + ways.join(' | '));
    await assertCleanLayout(page);
    await page.waitForSelector('#finSheet .fx-whatiftable tbody tr', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Keep it")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const kept = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.at(-1));
    if (kept.to !== 'visa' || kept.amount !== 200 || !/^Extra on /.test(kept.name)) throw new Error(`kept ${JSON.stringify(kept)}`);
  } },
  // A raise is a pay change on its day; a bill stopped ends on its last one: each is what is read forward, the rest as planned.
  { name: 'Finances: Try a change reads a raise and a bill stopped forward', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.click('.fx-forecast button:text-is("Try a change")');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Try a change")', { timeout: 5000 });
    await page.selectOption('#finSheet label:has-text("Who") select', 'jordan');
    await page.fill('#finSheet label:has-text("Take-home per check from then") input', '2600');
    await page.fill('#finSheet label:text-is("From") input', '2027-01-01');
    await page.waitForFunction(() => window.__MOCK.tried?.some((p) => p.people.find((e) => e.id === 'jordan')?.changes?.some((c) => c.from === '2027-01-01' && c.net === 2600)), null, { timeout: 5000 });
    const alex = await page.evaluate(() => window.__MOCK.tried.at(-1).people.find((e) => e.id === 'alex'));
    if (alex.changes) throw new Error(`Alex's pay changed too: ${JSON.stringify(alex.changes)}`);
    await page.click('#finSheet .finway [role=radio]:text-is("Stop a bill")');
    await page.selectOption('#finSheet label:has-text("Bill") select', 'netflix');
    await page.fill('#finSheet label:text-is("Last one") input', '2026-11-30');
    await page.waitForFunction(() => window.__MOCK.tried?.at(-1)?.payments.find((x) => x.id === 'netflix')?.schedule.until === '2026-11-30', null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.tried.at(-1).people.find((e) => e.id === 'jordan').changes)) throw new Error('the raise tried before is still in the bill stopped');
    await page.click('#finSheet button:text-is("Cancel")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('Cancel saved the change');
  } },
  { name: 'The phone: Try a change reads the plan forward at the homelab, and keeps nothing until asked', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.click('.fx-forecast button:text-is("Try a change")', { timeout: 5000 });
    await page.click('#finSheet .finway [role=radio]:text-is("Extra on a debt")', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Extra a month") input', '200');
    await page.waitForFunction(() => window.__MOCK.tried?.length > 0, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('trying saved it');
    const wide = await page.evaluate(() => { const p = document.querySelector('#finSheet'); return p.scrollWidth - p.clientWidth; });
    if (wide > 1) throw new Error(`the sheet scrolls sideways by ${wide}`);
  } },
  { name: 'The phone, view only: no Try a change', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-foretable', { timeout: 5000 });
    if (await page.$('.fx-forecast button:text-is("Try a change")')) throw new Error('a phone that may only look can try a change');
  } },
  { name: 'Finances: no year ahead without months read', screen: 'finances', mock: { finances: { ...finances, months: [] } }, run: async (page) => {
    await finTab(page, 'Pay', { timeout: 5000 });
    await page.waitForSelector('.fx-foretable', { timeout: 5000 });
    if (await page.$('.fx-forecast [role=radio]:text-is("By month")')) throw new Error('the year ahead shows with nothing in it');
  } },
  // Soonest first: under the paycheck that pays them, each with its total; another order, or one kind's own list, has no headings.
  { name: 'Finances: Recurring is grouped by the paycheck that pays each', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const heads = () => page.$$eval('.fx-payments .fx-paycheckgroup h3', (hs) => hs.map((h) => [...h.children].map((c) => c.textContent).join(' ')));
    await page.waitForSelector('.fx-paycheckgroup', { timeout: 5000 });
    const got = await heads();
    if (got[0] !== 'Now, before the next paycheck $2,104.49' || got[1] !== "Alex's paycheck, Nov 6 $1,418.14") throw new Error(`headings: ${got.join(' | ')}`);
    const first = await page.$$eval('.fx-paycheckgroup:first-of-type li .grow > strong', (s) => s.map((x) => x.textContent).join());
    if (first !== 'Groceries and gas,Mortgage,Netflix,Peloton') throw new Error(`now: ${first}`);
    if ((await page.locator('.fx-paycheckgroup li').count()) !== 18) throw new Error('a payment is missing, or twice');
    await assertCleanLayout(page);
    await page.selectOption('.fx-payments select[aria-label="Order"]', 'size');
    if ((await heads()).length || (await page.locator('.fx-payments li').count()) !== 18) throw new Error('largest first is still grouped');
  } },
  // Recurring's payments soonest first, or by what each costs a month, largest first (the mortgage, then the card paid in
  // full, then groceries every Saturday: $866.67 a month).
  { name: 'Finances: Recurring\'s payments largest first on asking', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const names = () => page.$$eval('.fx-payments li .grow > strong', (s) => s.map((x) => x.textContent));
    if ((await names())[0] !== 'Groceries and gas') throw new Error(`soonest: ${await names()}`);
    // A payment not monthly says what it comes to a month; a monthly one does not.
    const sub = (name) => page.textContent(`.fx-payments li:has(.grow > strong:text-is("${name}")) .grow`).then((t) => t.replace(/\s+/g, ' '));
    if (!(await sub('Groceries and gas')).includes('Every Saturday · $866.67 a month') || !(await sub('Lumora Pro')).includes('Yearly on Oct 23 · $16.67 a month')) throw new Error(`${await sub('Groceries and gas')} | ${await sub('Lumora Pro')}`);
    if ((await sub('Netflix')).includes('a month')) throw new Error(await sub('Netflix'));
    await page.selectOption('.fx-payments select[aria-label="Order"]', 'size');
    const big = await names();
    if (JSON.stringify(big.slice(0, 3)) !== JSON.stringify(['Mortgage', 'Chase Freedom', 'Groceries and gas'])) throw new Error(`largest: ${big}`);
  } },
  // The pay period card says checking at the end of payday, once that day's own payments are out (what a spreadsheet
  // counting paychecks against a month of bills comes to), beside the period's end; stepping on, the next payday's.
  { name: 'Finances: the pay period says checking on payday, once its own payments are out', screen: 'finances', run: async (page) => {
    const want = (day) => page.evaluate((d) => '$' + window.__MOCK.finances.days.find((x) => x.date === d).balance.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 }), day);
    const said = () => page.textContent('.fx-paycheck .fx-onpayday', { timeout: 5000 }).then((t) => t.replace(/\s+/g, ' ').trim());
    // This paycheck on Paychecks follows the period the Dashboard's bar picked.
    await finCardPage(page, '.fx-paycheck');
    if ((await said()) !== `On payday, Nov 6, once its own payments are out: ${await want('2026-11-06')}`) throw new Error(await said());
    await finTab(page, 'Dashboard');
    await page.click('#finPeriod button[aria-label="The pay period after"]');
    await finCardPage(page, '.fx-paycheck');
    await page.waitForFunction(() => document.querySelector('.fx-paycheck .fx-onpayday')?.textContent.includes('Nov 20'), null, { timeout: 5000 });
    if ((await said()) !== `On payday, Nov 20, once its own payments are out: ${await want('2026-11-20')}`) throw new Error(await said());
  } },
  // One pay period card: whose paycheck and its days, each account after its bills with money in lit, ‹ › and Today;
  // the grid of every account by paycheck is Net worth's, not the dashboard's.
  { name: 'Finances: one pay period card steps through the paychecks, its accounts side by side', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finPeriod:has(h2:text-is("Alex\'s paycheck")):has(.fx-dates:text-matches("^Fri, Nov 6 "))', { timeout: 5000 });
    if (await page.$('#finRoot .fx-foretable, .fx-flow .fx-barcol')) throw new Error('the dashboard still has the grid or the paycheck bars');
    // This paycheck, on Paychecks, follows the bar.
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
    if (!spent.includes('Spent$5,965')) throw new Error(`Spent: ${spent}`);
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has-text("Chase Freedom"):has-text("With each paycheck · the card\'s balance")', { timeout: 5000 });
    await page.click('.fx-payments li:has-text("Chase Freedom") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Chase Freedom")', { timeout: 5000 });
    if (!(await page.isChecked('#finSheet label:has-text("I pay it off in full with each paycheck") input'))) throw new Error('the card is not paid off with each paycheck');
    if ((await page.inputValue('#finSheet label:has-text("Spending on it between paychecks") input')) !== '450') throw new Error('its spending is not 450');
  } },
  { name: 'Finances: a card paid off by a payment cannot be paid off with each paycheck too', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '.fx-acctgroup li:has-text("Chase Freedom") button');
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
  // Saving with each paycheck, whoever is paid. What an account comes to after it is Paychecks' Forecast, not a line on each row.
  { name: 'Finances: saving with each paycheck', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Savings"))', { timeout: 5000 });
    if (/today, |from the current balance/.test(await page.textContent('.fx-payments'))) throw new Error('a row still says its account, or its paycheck, again');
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
  // Paid, from the ledger: a planned payment a transaction paid says so on its row, and by how much it differed.
  { name: 'Finances: Recurring says what the ledger paid, and by how much it differed', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const [name, said] of [['Verizon', 'Paid Oct 22'], ['Lumora Pro', 'Paid Oct 23'], ['Roth IRA', 'Paid Oct 27']]) await page.waitForSelector(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fx-paidline:text-is("${said}")`, { timeout: 5000 });
    if (await page.$('.fx-payments li:has(.grow > strong:text-is("Netflix")) .fx-paidline')) throw new Error('Netflix says paid with nothing in the ledger for it');
  } },
  { name: 'Finances: a payment paid late and for more says both', screen: 'finances', mock: { finances: { ...finances, paid: [{ payment: 'phones', due: '2026-10-22', date: '2026-10-24', amount: 110, planned: 95, transaction: 't1' }] } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Verizon")) .fx-paidline:has-text("Paid Oct 24, for Oct 22: $110.00, $15.00 more than planned")', { timeout: 5000 });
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
  // Recurring: each planned payment on its day, added or skipped with a tap, each undone from its note.
  { name: 'Finances: Recurring adds, matches or skips one, with Undo', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [{ id: 'near', date: '2026-10-19', account: finances.checking, amount: -138.2, payee: 'City Power' }, { id: 'in', date: '2026-10-19', account: finances.checking, amount: 140, payee: 'Refund' }] } }, run: async (page) => {
    const row = '.fx-recurring li:has-text("Electric")', undo = '#undoNote button:text-is("Undo")';
    const ledger = () => page.evaluate(() => window.__MOCK.ledger.transactions);
    await page.waitForSelector(row + ':has-text("Sun, Oct 18")', { timeout: 5000 });
    if (await page.$('text=/Bills? not seen yet|Mark paid/')) throw new Error('the old card is still there');
    await page.click(row + ' button:text-is("Add")');
    await page.waitForSelector('#undoNote:has-text("Electric added")', { timeout: 5000 });
    const t = (await ledger()).filter((x) => x.payment === 'electric');
    if (t.length !== 1 || t[0].date !== '2026-10-18' || t[0].amount !== -140 || t[0].category !== 'Electric') throw new Error('added ' + JSON.stringify(t));
    await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
    await page.click(undo);
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.length === 2, null, { timeout: 5000 });
    await page.waitForSelector(row, { timeout: 5000 });
    await page.click(row + ' button:has-text("Match")');
    const items = await page.$$eval(row + ' [role=menuitem]', (l) => l.map((e) => e.textContent));
    if (items.length !== 1 || !items[0].includes('City Power')) throw new Error('Match offers ' + items.join(' | '));
    await page.click(row + ' [role=menuitem]');
    await page.waitForSelector('#undoNote:has-text("matched")', { timeout: 5000 });
    if ((await ledger()).find((x) => x.id === 'near').payment !== 'electric') throw new Error('not matched');
    await page.click(undo);
    await page.waitForFunction(() => !window.__MOCK.ledger.transactions.some((x) => x.payment), null, { timeout: 5000 });
    await page.click(row + ' button:text-is("Skip")');
    await page.waitForSelector('#undoNote:has-text("skipped this time")', { timeout: 5000 });
    await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
    if ((await ledger()).length !== 2) throw new Error('a skip changed the transactions');
    await page.click(undo);
    await page.waitForSelector(row, { timeout: 5000 });
  } },
  // After payday: the household's own sum, line by line. Another paycheck adds its pay and its bills; the cards are what they owe
  // now, once, with nothing guessed; a card's line opens what it owes to type it in.
  ...[false, true].map((phone) => ({ name: `Finances: After payday adds up as a spreadsheet does${phone ? ', on the phone' : ''}`, screen: phone ? 'status' : 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]'); }
    await page.waitForSelector('.fx-postpay .fx-rows', { timeout: 5000 });
    const num = (s) => Number(s.replace(/[^0-9.−-]/g, '').replace('−', '-'));
    const read = async () => { const [total, lines] = await page.$eval('.fx-postpay', (e) => [e.querySelector('.fx-stat, .fx-figure, [class*=stat]')?.textContent, [...e.querySelectorAll('.fx-rows > li:not(.fx-addparts)')].map((l) => [l.querySelector('strong').textContent, l.querySelector('.when').textContent])]); return { total: num(total.split(/In checking/)[0]), lines: Object.fromEntries(lines.map(([k, v]) => [k, num(v)])) }; };
    const adds = (r) => { const sum = Object.values(r.lines).reduce((t, n) => t + n, 0); if (Math.abs(sum - r.total) > 0.005) throw new Error(`the lines come to ${sum}, the figure is ${r.total}: ${JSON.stringify(r.lines)}`); };
    const one = await read(); adds(one);
    if (one.lines['Chase Freedom'] !== -1324.65 || one.lines['Amex Gold'] !== -386.2) throw new Error(`the cards: ${JSON.stringify(one.lines)}`);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/postpay-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('.fx-postpay button[aria-label="One paycheck more"]');
    await page.waitForSelector('.fx-postpay .fx-periodname:text-is("2 paychecks")', { timeout: 5000 });
    const two = await read(); adds(two);
    if (!(two.lines['2 paychecks'] > one.lines['1 paycheck']) || two.lines['Chase Freedom'] !== -1324.65) throw new Error(`two paychecks: ${JSON.stringify(two.lines)}`);
    if (!phone) await assertCleanLayout(page);
    await page.locator('.fx-postpay .fx-rows li:has-text("Chase Freedom") button').first().click();
    await page.waitForSelector('#finSheet input#bal-visa', { timeout: 5000 });
    if (await page.$('#finSheet input#bal-chk')) throw new Error('a card\'s line opens every account');
  } })),
  // Payday: the balances typed in that day, then the card and a bill paid with a tap each. Each is kept with the
  // moment, as the balance typed earlier doesn't have it, and Undo takes it back; one the balance has already isn't asked about.
  ...[false, true].map((phone) => ({ name: `Finances: a card and a bill paid on payday come out of the balances typed that day${phone ? ', on the phone' : ''}`, screen: phone ? 'status' : 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined, mock: { ledger: { rev: 'r1', transactions: [{ id: 'old', date: '2026-10-01', account: 'chk', amount: -5, payee: 'Cafe' }] },
    finances: { ...finances, dues: { hoa: ['2026-10-30'] }, payDue: [], plan: { ...finances.plan, updated: '2026-10-30', accounts: finances.plan.accounts.map((a) => ({ ...a, updated: '2026-10-30', ...(a.id === 'chk' ? { balance: 3000 } : a.id === 'visa' ? { balance: 500, pending: 100, paidEach: true } : {}) })) },
      since: [{ key: 'payment:card:visa:2026-10-30', date: '2026-10-30', payment: 'card:visa', amount: 600, typed: true }, { key: 'payment:hoa:2026-10-30', date: '2026-10-30', payment: 'hoa', amount: 310, typed: true }, { key: 'payment:card:amex:2026-10-30', date: '2026-10-30', payment: 'card:amex', amount: 386.2, typed: true, inBalance: true }] } }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]'); }
    const row = (name) => `.fx-recurring li:has-text("${name}")`;
    await page.waitForSelector(`${row('Chase Freedom')}:has-text("600.00")`, { timeout: 5000 });
    if (await page.$(row('Amex'))) throw new Error('a card already in the balance is asked about');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/payday-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click(`${row('Chase Freedom')} button:text-is("Add")`);
    await page.waitForSelector('#undoNote:has-text("Chase Freedom added")', { timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledger.transactions.at(-1));
    if (t.to !== 'visa' || t.account !== 'chk' || t.amount !== -600 || t.payment !== 'card:visa' || t.date !== '2026-10-30') throw new Error(`added ${JSON.stringify(t)}`);
    if (!t.at) throw new Error('no moment kept: the balance typed today would be taken to have it');
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.length === 1, null, { timeout: 5000 });
    // Opened to change first: the same once saved, by what was typed.
    await page.click(`${row('HOA')} .fx-recface`, { timeout: 5000 });
    await page.locator('#finSheet label.field').filter({ hasText: /^Amount/ }).locator('input').fill('320');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const hoa = await page.evaluate(() => window.__MOCK.ledger.transactions.find((t) => t.payment === 'hoa'));
    if (hoa?.amount !== -320 || !hoa.at) throw new Error(`changed first: ${JSON.stringify(hoa)}`);
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('the balances typed in were changed');
  } })),
  // A purchase today, once today's balances are typed: on top of them, unless said to be in them. The form's day is the real one.
  ...[false, true].map((phone) => ({ name: `Finances: a purchase the day its balance was typed goes on top of it${phone ? ', on the phone' : ''}`, screen: phone ? 'status' : 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined, mock: { finances: (() => {
    const d = new Date(), today = [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n) => String(n).padStart(2, '0')).join('-');
    return { ...finances, today, plan: { ...finances.plan, updated: today, accounts: finances.plan.accounts.map((a) => ({ ...a, updated: today })) } };
  })() }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]'); }
    for (const had of [false, true]) {
      await page.click('#finRoot .fx-addsplit > .btn', { timeout: 5000 });
      await page.locator('#finSheet label.field').filter({ hasText: /^Paid to/ }).locator('input').fill(had ? 'Had' : 'Lunch');
      await page.locator('#finSheet label.field').filter({ hasText: /^Amount/ }).locator('input').fill('40');
      const box = page.locator('#finSheet label:has-text("Already in the balance typed today") input');
      await box.waitFor({ timeout: 5000 });
      if (had) await box.check();
      if (!phone && !had) await assertCleanLayout(page, { root: '#finSheet' });
      if (process.env.SMOKE_SHOTS && !had) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/hadit-${phone ? 'phone' : 'mac'}.png` });
      await page.click('#finSheet button:text-is("Save")');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
      const at = await page.evaluate((n) => window.__MOCK.ledger.transactions.find((t) => t.payee === n)?.at, had ? 'Had' : 'Lunch');
      if (!!at === had) throw new Error(`${had ? 'said to be in it' : 'not in it'}, kept at ${at}`);
    }
  } })),
  // Taps one after another, faster than the homelab keeps them: every one counts. Add all, and its Undo, are one change.
  { name: 'The phone, Finances: Recurring, taps in a row all count, and Add all', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.waitForSelector('.fx-recurring li:has-text("HOA")', { timeout: 5000 });
    const first = await page.evaluate(() => { const c = [...document.querySelectorAll('#finRoot .fx-board > *')]; return c.shift()?.classList.contains('fx-postpay') && c[0]?.classList.contains('fx-safe') && c[1]?.classList.contains('fx-recurring'); });
    if (!first) throw new Error('not first on the phone, under Safe to spend');
    for (const b of await page.$$('.fx-reclist button.small')) { const r = await b.boundingBox(); if (r.height < 44 || r.width < 44) throw new Error(`a button ${r.width}×${r.height}`); }
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/recurring-phone-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    const n = await page.$$eval('.fx-reclist > li', (l) => l.length), had = await page.evaluate(() => window.__MOCK.ledger.transactions.length);
    await page.evaluate(() => { for (const b of [...document.querySelectorAll('.fx-recadd')].slice(0, 2)) b.click(); });
    await page.waitForFunction((k) => window.__MOCK.ledger.transactions.length === k, had + 2, { timeout: 5000 });
    if (n > 2) await page.waitForFunction((k) => document.querySelectorAll('.fx-reclist > li').length === k, n - 2, { timeout: 5000 });
    // Again on Transactions, where one is added on the go: it lists the same, and nothing twice.
    const pays = await page.evaluate(() => window.__MOCK.ledger.transactions.filter((t) => t.payment).map((t) => t.payment + t.date));
    if (new Set(pays).size !== pays.length) throw new Error('one was added twice: ' + pays);
  } },
  { name: 'Finances: Recurring, Add all adds each once and its Undo takes back only those', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-recurring button:text-matches("^Add all")', { timeout: 5000 });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/recurring-mac-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    const had = await page.evaluate(() => window.__MOCK.ledger.transactions.map((t) => t.id)), n = await page.$$eval('.fx-reclist > li', (l) => l.length);
    await page.click('.fx-recurring button:text-matches("^Add all")');
    await page.waitForSelector(`#undoNote:has-text("${n} added")`, { timeout: 5000 });
    await page.waitForSelector('.fx-recurring', { state: 'detached', timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.ledger.transactions.length) !== had.length + n) throw new Error('not each once');
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction((k) => window.__MOCK.ledger.transactions.length === k, had.length, { timeout: 5000 });
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.ledger.transactions.map((t) => t.id))) !== JSON.stringify(had)) throw new Error('Undo took another');
    await page.waitForSelector('.fx-recurring', { timeout: 5000 });
  } },
  { name: 'Finances: Recurring, Add all leaves one that was typed in already', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [{ id: 'near', date: '2026-10-19', account: finances.checking, amount: -138.2, payee: 'City Power' }] },
    finances: { ...finances, paid: [], plan: { ...finances.plan, payments: finances.plan.payments.filter((x) => ['electric', 'hoa', 'rothpay'].includes(x.id)) } } }, run: async (page) => {
    await page.click('.fx-recurring button:text-is("Add 2")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.length === 3, null, { timeout: 5000 });
    const left = await page.$$eval('.fx-reclist > li strong', (l) => l.map((e) => e.textContent));
    if (left.join() !== 'Electric') throw new Error('left: ' + left);
  } },
  // What to follow up: a trial kept or cancelled, and money that came back; each undone. No such thing, no card.
  { name: 'Finances: nothing to chase, no card', screen: 'finances', run: async (page) => {
    await page.waitForSelector('.fx-recurring', { timeout: 5000 });
    if (await page.$('.fx-chase')) throw new Error('an empty To chase');
  } },
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Finances: To chase, a trial and money back${size ? ` at ${size[0]}` : ', on a phone'}`, screen: 'finances', ...(!size && { phone: ['companion', 'finances', 'can-change'] }),
    mock: { ledger: { rev: 'r1', transactions: [{ id: 'ret', date: '2026-10-10', account: finances.checking, amount: -80, payee: 'Target', category: 'Shopping', back: 42.1, backBy: '2026-10-24' }] },
      finances: { ...finances, back: [{ transaction: 'ret', payee: 'Target', amount: 42.1, by: '2026-10-24' }], plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'hulu', name: 'Hulu', amount: 17.99, kind: 'subscriptions', trial: true, schedule: { every: 'month', start: '2026-11-01' } }, { id: 'far', name: 'Far off', amount: 5, kind: 'subscriptions', trial: true, schedule: { every: 'month', start: '2026-12-20' } }] } } }, run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] });
    await page.waitForSelector('.fx-chase li', { timeout: 5000 });
    const rows = (await page.$$eval('.fx-chase li .fx-recname', (l) => l.map((e) => e.textContent.replace(/\s+/g, ' '))));
    if (rows.length !== 2 || !/^HuluTrial ends .*Nov.* then \$17\.99/.test(rows[0]) || !/^Target\$42\.10 back · due .*24/.test(rows[1])) throw new Error('rows: ' + rows.join(' | '));
    if (await page.$$eval('.fx-chase .fx-recname > *', (l) => l.some((e) => e.scrollWidth > e.clientWidth + 1))) throw new Error('a line cut short');
    if (!size) for (const b of await page.$$('.fx-chase button.small')) { const r = await b.boundingBox(); if (r.height < 44 || r.width < 44) throw new Error(`a button ${r.width}×${r.height}`); }
    if (process.env.SMOKE_SHOTS) await page.locator('.fx-chase').screenshot({ path: `${process.env.SMOKE_SHOTS}/chase-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
    const undo = '#undoNote button:text-is("Undo")', hulu = () => page.evaluate(() => window.__MOCK.finances.plan.payments.find((x) => x.id === 'hulu') || null);
    await page.click('.fx-chase li:has-text("Target") button:text-is("Got it")');
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.some((t) => t.amount === 42.1 && t.payee === 'Target' && t.category === 'Shopping'), null, { timeout: 5000 });
    await page.click(undo);
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.length === 1, null, { timeout: 5000 });
    await page.click('.fx-chase li:has-text("Hulu") button:text-is("Cancelled")');
    await page.waitForSelector('.fx-chase li:has-text("Hulu")', { state: 'detached', timeout: 5000 });
    if (await hulu()) throw new Error('still on the plan');
    await page.click(undo);
    await page.waitForSelector('.fx-chase li:has-text("Hulu")', { timeout: 5000 });
    await page.click('.fx-chase li:has-text("Hulu") button:text-is("Keep")');
    await page.waitForSelector('.fx-chase li:has-text("Hulu")', { state: 'detached', timeout: 5000 });
    const kept = await hulu();
    if (!kept || kept.trial) throw new Error('kept: ' + JSON.stringify(kept));
  } })),
  // A contract that needs notice: the last day to cancel, kept or cancelled, each undone; and where the notice is typed.
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Finances: the last day to cancel${size ? ` at ${size[0]}` : ', on a phone'}`, screen: 'finances', ...(!size && { phone: ['companion', 'finances', 'can-change'] }),
    mock: { finances: { ...finances, cancelBy: [{ payment: 'gym', by: '2026-11-08', renews: '2026-12-08' }], plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'gym', name: 'Gym', amount: 480, kind: 'subscriptions', notice: 30, schedule: { every: 'year', start: '2025-12-08' } }] } } }, run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] });
    await page.waitForSelector('.fx-chase li', { timeout: 5000 });
    const row = await page.$eval('.fx-chase li .fx-recname', (e) => e.textContent.replace(/\s+/g, ' '));
    if (!/^GymCancel by .*Nov.* · or \$480\.00 on .*Dec/.test(row)) throw new Error('row: ' + row);
    if (await page.$$eval('.fx-chase .fx-recname > *', (l) => l.some((e) => e.scrollWidth > e.clientWidth + 1))) throw new Error('a line cut short');
    if (!size) for (const b of await page.$$('.fx-chase button.small')) { const r = await b.boundingBox(); if (r.height < 44 || r.width < 44) throw new Error(`a button ${r.width}×${r.height}`); }
    await assertCleanLayout(page);
    const gym = () => page.evaluate(() => window.__MOCK.finances.plan.payments.find((x) => x.id === 'gym') || null), undo = '#undoNote button:text-is("Undo")';
    await page.click('.fx-chase button:text-is("Cancelled")');
    await page.waitForSelector('.fx-chase', { state: 'detached', timeout: 5000 });
    if (await gym()) throw new Error('still on the plan');
    await page.click(undo);
    await page.waitForSelector('.fx-chase li', { timeout: 5000 });
    await page.click('.fx-chase button:text-is("Keep")');
    await page.waitForSelector('.fx-chase', { state: 'detached', timeout: 5000 });
    if ((await gym())?.kept !== '2026-12-08') throw new Error('kept: ' + JSON.stringify(await gym()));
    await page.click(undo);
    await page.click('.fx-chase .fx-recface');
    const box = page.locator('.finform label:has-text("notice to cancel") input');
    if (await box.inputValue() !== '30') throw new Error('the form does not say 30');
    await page.locator('.finform select:has(option[value="6 months"])').selectOption('month');
    if (await box.count()) throw new Error('a monthly one asks for notice');
  } })),
  { name: 'Finances: a transaction asks for its money back, a new subscription starts as a trial', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [{ id: 'ret', date: '2026-10-10', account: finances.checking, amount: -80, payee: 'Target', category: 'Shopping' }] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot button:has-text("Target")', { timeout: 5000 });
    await page.click('.txform button:text-is("Money back")');
    const amt = page.locator('.txform label:has-text("Coming back") input');
    if (Number(await amt.inputValue()) !== 80) throw new Error('starts at ' + await amt.inputValue());
    if (!(await page.inputValue('.txform label:has-text("By") input[type=date]'))) throw new Error('no day to start from');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/chase-form-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await amt.fill('90'); await page.click('.txform button[type=submit]');
    await page.waitForSelector('.txform :text("More is coming back than it cost.")', { timeout: 5000 });
    await amt.fill('42.10'); await page.click('.txform button[type=submit]');
    await page.waitForFunction(() => window.__MOCK.ledger.transactions[0].back === 42.1 && window.__MOCK.ledger.transactions[0].backBy, null, { timeout: 5000 });
    await finTab(page, 'Recurring', { timeout: 5000 });
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('.finform input[placeholder="Mortgage"]', 'Hulu');
    await page.fill('.finform label:has-text("Amount") input', '17.99');
    const box = '.finform label:has-text("Free trial until")';
    await page.click(box, { timeout: 5000 });
    // Only a subscription has one.
    await page.selectOption('.finform label:has-text("Category") select', 'subscriptions');
    await page.click('.finform button[type=submit]');
    await page.waitForFunction(() => window.__MOCK.finances.plan.payments.some((x) => x.name === 'Hulu' && x.trial), null, { timeout: 5000 });
  } },
  // A payday with no paycheck in Transactions: added as money in, said to be theirs, or skipped; each undone.
  { name: 'Finances: Recurring adds, matches or skips a paycheck, with Undo', screen: 'finances', mock: { ledger: { rev: 'r1', transactions: [{ id: 'typed', date: '2026-10-22', account: finances.checking, amount: 1200, payee: 'Acme' }] },
    finances: { ...finances, paid: [], payIn: [], payDue: [{ person: 'alex', due: '2026-10-23', amount: 2150 }], plan: { ...finances.plan, payments: finances.plan.payments.filter((x) => x.id === 'electric') } } }, run: async (page) => {
    const row = '.fx-recurring li:has-text("paycheck")', undo = '#undoNote button:text-is("Undo")';
    const ledger = () => page.evaluate(() => window.__MOCK.ledger.transactions);
    await page.waitForSelector(row + ':has-text("Alex\u2019s paycheck")', { timeout: 5000 });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/paycheck-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click(row + ' button:text-is("Add")');
    await page.waitForSelector('#undoNote:has-text("paycheck added")', { timeout: 5000 });
    const t = (await ledger()).filter((x) => x.pay === 'alex');
    if (t.length !== 1 || t[0].date !== '2026-10-23' || t[0].amount !== 2150 || t[0].payment) throw new Error('added ' + JSON.stringify(t));
    await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
    await page.click(undo);
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.length === 1, null, { timeout: 5000 });
    await page.waitForSelector(row, { timeout: 5000 });
    await page.click(row + ' button:text-is("Skip")');
    await page.waitForSelector('#undoNote:has-text("skipped this time")', { timeout: 5000 });
    if (!(await page.evaluate(() => window.__MOCK.financesSaved.at(-1).skipped)).includes('pay:alex:2026-10-23')) throw new Error('not skipped');
    if ((await ledger()).length !== 1) throw new Error('a skip changed the transactions');
    await page.click(undo);
    await page.waitForSelector(row, { timeout: 5000 });
    // Its name opens the form, and what is saved there is still said to be Alex's.
    await page.click(row + ' .fx-recface');
    await page.waitForSelector('#finSheet form', { timeout: 5000 });
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => window.__MOCK.ledger.transactions.some((x) => x.pay === 'alex' && x.amount === 2150), null, { timeout: 5000 });
  } },
  // Its name opens the form filled in, the cursor on the amount: a bill that came to something else is one number.
  { name: 'Finances: Recurring, one that came to another amount', screen: 'finances', run: async (page) => {
    await page.click('.fx-recurring li:has-text("Electric") .fx-recface', { timeout: 5000 });
    await page.waitForSelector('#finSheet form', { timeout: 5000 });
    await page.waitForFunction(() => document.activeElement?.closest('.moneyfield') && document.activeElement.value === '140', null, { timeout: 5000 });
    await page.keyboard.type('151.20');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const t = await page.evaluate(() => window.__MOCK.ledger.transactions.filter((x) => x.payment === 'electric'));
    if (t.length !== 1 || t[0].amount !== -151.2 || t[0].date !== '2026-10-18') throw new Error(JSON.stringify(t));
    await page.waitForSelector('.fx-recurring li:has-text("Electric")', { state: 'detached', timeout: 5000 });
    // The next new one starts empty.
    await page.keyboard.press('n');
    await page.waitForSelector('#finSheet form', { timeout: 5000 });
    if (await page.inputValue('#finSheet .moneyfield input')) throw new Error('the next new one is filled in too');
  } },
  { name: 'Finances: Recurring, one that isn’t kept comes back', screen: 'finances', mock: { ledgerConflict: 'the disk is full' }, run: async (page) => {
    await page.click('.fx-recurring li:has-text("Electric") button:text-is("Add")', { timeout: 5000 });
    await page.waitForSelector('text=/the disk is full/', { timeout: 5000 });
    await page.waitForSelector('.fx-recurring li:has-text("Electric") button:text-is("Add")', { timeout: 5000 });
  } },
  { name: 'The phone, view only: Recurring has nothing to press', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await page.waitForSelector('.fx-recurring li:has-text("Electric")', { timeout: 5000 });
    if (await page.$('.fx-recurring button')) throw new Error('a phone that may only look can change it');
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
  { name: 'Finances: a yearly subscription’s new price is said after one charge', screen: 'finances', mock: { finances: { ...finances,
    plan: { ...finances.plan, payments: finances.plan.payments.map((x) => (x.id === 'spotify' ? { ...x, amount: 99, schedule: { every: 'year', start: '2024-10-12' } } : x)) },
    paid: [...(finances.paid || []), { payment: 'spotify', due: '2026-10-12', date: '2026-10-12', amount: 119, planned: 99, transaction: 'x3' }] } }, run: async (page) => {
    const row = page.locator('.fx-prices li:has-text("is now $119.00, was $99.00")');
    await row.waitFor({ timeout: 5000 });
    if ((await row.textContent()).includes('the time before')) throw new Error('says two charges for one');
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
    await page.waitForSelector('.fx-since li:has-text("Jordan\'s paycheck"):has-text("since you typed it") [role=radio][aria-checked=true]:text-is("In")', { timeout: 5000 });
    await page.waitForSelector('.fx-since li:has-text("HOA"):has-text("not yet: it comes today") [role=radio][aria-checked=true]:text-is("Not yet")', { timeout: 5000 });
    await page.click('.fx-since li:has-text("Jordan\'s paycheck") [role=radio]:text-is("Not yet")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    if (saved.waiting?.join() !== 'payment:hoa:2026-10-28,pay:jordan:2026-10-26' || saved.notYet) throw new Error(`waiting ${saved.waiting}, notYet ${saved.notYet}`);
  } },
  // A bill due the day the balances were typed in comes out that day; Paid says the balance has it, and is kept.
  { name: 'Finances: a bill on the day the balances were typed comes out, unless Paid', screen: 'finances', mock: { finances: { ...since, plan: { ...since.plan, waiting: ['payment:hoa:2026-10-28'] }, since: [
    { key: 'payment:netflix:2026-10-25', date: '2026-10-25', payment: 'netflix', amount: 15.49, typed: true },
    ...since.since,
  ] } }, run: async (page) => {
    await page.waitForSelector('.fx-since li:has-text("Netflix"):has-text("still comes out") [role=radio][aria-checked=true]:text-is("Not yet")', { timeout: 5000 });
    if (!(await page.textContent('.fx-since .fx-lead')).includes('Did the balance you typed have these already?')) throw new Error('the list does not ask about a bill that day');
    await page.click('.fx-since li:has-text("Netflix") [role=radio]:text-is("Paid")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    // What waits stays waiting; the bill is now in the balance.
    if (saved.inBalance?.join() !== 'payment:netflix:2026-10-25' || saved.waiting?.join() !== 'payment:hoa:2026-10-28') throw new Error(`in the balance ${saved.inBalance}, waiting ${saved.waiting}`);
  } },
  // Balances typed on a payday: whether the bank has the paycheck, the bill and the card's payment already is asked where they are typed,
  // with checking at the end of today as it is answered; All paid answers for the bills. The card pays what it is typed to owe.
  ...[false, true].map((phone) => ({ name: `Finances: Update balances asks what was due today is in them${phone ? ', on the phone' : ''}`, screen: phone ? 'status' : 'finances', phone: phone ? ['companion', 'finances', 'can-change'] : undefined, mock: { finances: { ...finances,
    plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'visapay', name: 'Chase Freedom', amount: 400, kind: 'debt', card: 'visa', to: 'visa', schedule: { every: 'biweekly', start: '2026-10-30' } }] },
    since: [{ key: 'pay:jordan:2026-10-30', date: '2026-10-30', person: 'jordan', amount: 2400, in: true, typed: true }, { key: 'payment:hoa:2026-10-30', date: '2026-10-30', payment: 'hoa', amount: 310, typed: true }],
    days: [{ ...finances.days[0], events: [{ payment: 'visapay', amount: -1324.65 }, { payment: 'hoa', amount: -310 }] }, ...finances.days.slice(1)] } }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]'); }
    await finAdd(page, 'Update balances', { timeout: 5000 });
    const row = (name) => `#finSheet .baldue li:has-text("${name}")`, tonight = (sum) => page.waitForSelector(`#finSheet .baltonight strong:text-is("${sum}")`, { timeout: 5000 });
    await page.waitForSelector(`${row("Jordan's paycheck")} [role=radio][aria-checked=true]:text-is("Arrived")`, { timeout: 5000 });
    await page.fill('#finSheet input#bal-chk', '3000');
    await page.fill('#finSheet input#bal-visa', '500');
    await page.fill('#finSheet input[aria-label="Chase Freedom pending"]', '100');
    await tonight('$2,090.00'); // 3,000 less the card's 600 and the HOA's 310
    await page.$eval('#finSheet .baltonight', (e) => e.scrollIntoView({ block: 'end' }));
    await assertCleanLayout(page, { root: '#finSheet' });
    const shot = async (n) => { if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/duetoday-${phone ? 'phone' : 'mac'}-${n}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };
    await shot(1);
    // Its payment added here is today's: nothing more comes out for the card.
    const add = page.locator('#finSheet li:has(#bal-visa) .balwhy button:text-is("Add a payment")');
    await add.click({ timeout: 5000 });
    await page.waitForSelector(`${row('Chase Freedom')} [role=radio][aria-checked=true]:text-is("Paid")`, { timeout: 5000 });
    await page.locator('#finSheet li:has(#bal-visa) .balwhy button:has-text("Payment")').click();
    await page.waitForSelector(`${row('Chase Freedom')} [role=radio][aria-checked=true]:text-is("Not yet")`, { timeout: 5000 });
    await page.click(`${row("Jordan's paycheck")} [role=radio]:text-is("Not yet")`);
    await tonight('$4,490.00');
    await page.click('#finSheet .baldue button:text-is("All paid")');
    await tonight('$5,400.00');
    await shot(2);
    await page.click(`${row('HOA')} [role=radio]:text-is("Not yet")`);
    await tonight('$5,090.00');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[0]);
    if (saved.inBalance?.join() !== 'payment:visapay:2026-10-30' || saved.waiting?.join() !== 'pay:jordan:2026-10-30') throw new Error(`in the balance ${saved.inBalance}, waiting ${saved.waiting}`);
  } })),
  { name: 'The phone, view only: what is taken as done is shown, with nothing to mark', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...since, readOnly: true, since: [{ key: 'payment:netflix:2026-10-25', date: '2026-10-25', payment: 'netflix', amount: 15.49, typed: true, inBalance: true }, ...since.since] } }, run: async (page) => {
    await page.waitForSelector('.fx-since li:has-text("Netflix"):has-text("in the balance")', { timeout: 5000 });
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
  { name: 'Finances: Pay keeps the bank holidays and currency picked', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    if (await page.$('.finsettings')) throw new Error('the settings are open before they are asked for');
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.selectOption('.finsettings select >> nth=0', 'uk');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    await page.selectOption('.finsettings select >> nth=1', 'GBP');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 2, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved[1]);
    if (saved.holidays !== 'uk' || saved.currency !== 'GBP') throw new Error(`saved ${saved.holidays} ${saved.currency}`);
    await page.click('.fx-payviews [role=radio]:text-is("Income")');
    await page.waitForSelector('.fx-person:has-text("£")', { timeout: 5000 });
  } },
];
