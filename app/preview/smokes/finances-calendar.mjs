// Finances' smokes: the calendar, its link, reminders and subscriptions.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { finances, ledger, ledgerMonths } from '../fixtures/finances.mjs';
import { finAdd, finCardPage, finMore, finTab } from '../fixtures/steps-finances.mjs';

export const financesCalendarSmokes = [
  // The empty pages' style took the blank days' name, and the month's first days slid under the wrong weekdays (ISSUE-0179).
  ...[undefined, ['companion', 'finances', 'can-change']].map((phone) => ({ name: `Finances: every day of the calendar sits under its own weekday${phone ? ', on the web page too' : ''}`, screen: 'finances', phone, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    for (const [title, year, month] of [['October 2026', 2026, 9], ['December 2026', 2026, 11]]) {
      for (let i = 0; i < 3 && !(await page.locator(`.fx-calendar h2:has-text("${title}")`).count()); i++) await page.click('.fx-calendar button[aria-label="The month after"]');
      await page.waitForSelector(`.fx-calendar h2:has-text("${title}")`, { timeout: 5000 });
      const { wrong, seen } = await page.evaluate(([y, m]) => {
        const mid = (e) => { const r = e.getBoundingClientRect(); return r.x + r.width / 2; };
        const heads = [...document.querySelectorAll('.fx-month thead th')].map((h) => [h.abbr, mid(h)]);
        const days = [...document.querySelectorAll('.fx-month tbody td:not(.fx-noday)')];
        const wrong = days.flatMap((td, i) => {
          const under = heads.reduce((a, h) => (Math.abs(h[1] - mid(td)) < Math.abs(a[1] - mid(td)) ? h : a))[0];
          const its = new Date(y, m, i + 1).toLocaleDateString('en-US', { weekday: 'long' });
          return under === its ? [] : [`${i + 1} is under ${under}, not ${its}`];
        });
        return { wrong, seen: days.length };
      }, [year, month]);
      if (seen !== 31) throw new Error(`${title} shows ${seen} days`);
      if (wrong.length) throw new Error(`${title}: ${wrong.join('; ')}`);
    }
  } })),
  // The reminders through ntfy, each on to start and kept off or on again as it is ticked.
  { name: 'Finances: reminders turned off and on again', screen: 'finances', run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector(".finreminders legend:text-is(\"Reminders through the homelab's ntfy\")", { timeout: 5000 });
    const on = await page.$$eval('.finreminders input[type=checkbox]', (bs) => bs.map((b) => b.checked));
    if (on.join() !== 'true,true,true,true,true') throw new Error(`to start: ${on}`); // the fifth: what's to chase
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
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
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
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('.fincalendar .formerr:has-text("never sent over the home Wi-Fi")', { timeout: 5000 });
    if (await page.$('.fincalendar input[aria-label="Calendar link"]')) throw new Error('a link with nowhere to serve it');
  } },
  { name: 'The phone: a calendar link, as on the computer', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('.finreminders', { timeout: 5000 });
    await page.waitForSelector('.fincalendar', { timeout: 5000 });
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
  // Further ahead: past the chart's days, a year of what is planned, with no balance; Lumora Pro, yearly on Oct 23, shows
  // in October 2027, and the calendar goes no further.
  // A window made narrow (the owner's, Dec 23): the month kept half the width beside its day, and each day was a sliver.
  { name: 'Finances: a squished window keeps the calendar, holdings and money flow readable', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    const at = async (tab, widths, more) => {
      await page.setViewportSize({ width: 1280, height: 860 });
      await finTab(page, tab);
      for (const width of widths) {
        await page.setViewportSize({ width, height: 860 });
        await page.waitForTimeout(150);
        await assertCleanLayout(page);
        const bad = more && await page.evaluate(more);
        if (bad) throw new Error(`${tab} at ${width}: ${bad}`);
      }
    };
    await at('Calendar', [900, 980, 1000, 1020, 1040, 1180, 1340], () => {
      const day = document.querySelector('.fx-month td').getBoundingClientRect().width;
      const cut = [...document.querySelectorAll('.fx-daybal')].filter((e) => e.scrollWidth > e.clientWidth + 1).length;
      return day < 72 ? `a day is ${Math.round(day)}px wide` : cut ? `${cut} amounts are cut` : '';
    });
    await at('Investments', [1040, 1100, 1180], () => {
      const who = Math.min(...[...document.querySelectorAll('.fx-holdings .fx-holdwho')].map((e) => e.getBoundingClientRect().height));
      const tall = Math.max(...[...document.querySelectorAll('.fx-holdings .fx-holdwho')].map((e) => e.getBoundingClientRect().height));
      return !who || tall > 64 ? `a holding's name is ${Math.round(tall)}px tall` : '';
    });
    await at('Reports', [1040, 1100, 1180]);
  } },
  { name: 'Finances: the calendar reads a year ahead, a yearly renewal in its month', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
    for (let i = 0; i < 12; i++) await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector('.fx-calendar h2:has-text("October 2027")', { timeout: 5000 });
    if (!(await page.isDisabled('.fx-calendar button[aria-label="The month after"]'))) throw new Error('the calendar goes past a year');
    await page.waitForSelector('.fx-calendar .fx-lead:has-text("What is planned; balances are read to")');
    if (await page.$('.fx-month .fx-daybal')) throw new Error('a balance shows past where checking is read');
    await page.click('.fx-month button[data-day="2027-10-23"]');
    await page.waitForSelector('.fx-dayone li:has-text("Lumora Pro"):has-text("$200.00")', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone .fx-daynote:has-text("its balance is not shown")');
    if (await page.$('.fx-dayone .fx-stat')) throw new Error('the day card shows a balance it did not read');
    const label = await page.textContent('.fx-month button[data-day="2027-10-23"] .fx-hidden');
    if (!label.includes('Lumora Pro') || label.includes('checking $')) throw new Error(`Oct 23 reads out as: ${label}`);
    // A month in between: the mortgage on the 1st, and the July 4th holiday on its day.
    for (let i = 0; i < 3; i++) await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar h2:has-text("July 2027")', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2027-07-01"] .fmark', { timeout: 5000 });
    await page.waitForSelector('.fx-month button[data-day="2027-07-05"] .fx-hol', { timeout: 5000 });
    // January 2027 holds both: checking each day to Jan 30, then what is planned.
    for (let i = 0; i < 6; i++) await page.click('.fx-calendar button[aria-label="The month before"]');
    await page.waitForSelector('.fx-calendar .fx-lead:has-text("then what is planned")', { timeout: 5000 });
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
    await page.waitForSelector('.fx-calendar .fx-lead:text-is("2 payments out, +$2,225.00 in all")', { timeout: 5000 });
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
    // Narrow, the month is still a month, and the day pressed comes right under it.
    await page.setViewportSize({ width: 860, height: 900 });
    await page.waitForSelector('.fx-month', { state: 'visible', timeout: 5000 });
    const order = await page.evaluate(() => ['.fx-calendar', '.fx-dayone', '.fx-monthone'].map((q) => document.querySelector(q).getBoundingClientRect().top));
    if (!(order[0] < order[1] && order[1] < order[2])) throw new Error(`narrow: ${order}`);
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
  // A day with more than one in or out says what they came to together; a day with one does not.
  { name: 'Finances: each day says its total', screen: 'finances', mock: { ledger: { ...ledger, transactions: [...ledger.transactions, { id: 'x1', date: '2026-10-28', account: 'chk', amount: -12.5, payee: 'Starbucks', category: 'Eating out' }].sort((p, q) => p.date.localeCompare(q.date)) } }, run: async (page) => {
    // In date order, as the ledger is kept (CleanLedger).
    await finTab(page, 'Transactions', { timeout: 5000 });
    const sum = (await page.textContent('.fx-txday[aria-label="Wed, Oct 28"] .fx-txdaysum', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (sum !== '−$60.70 in all that day') throw new Error(`Oct 28: ${sum}`);
    // A day of one has its total too, as the picture's table.
    if (!(await page.$('.fx-txday[aria-label="Thu, Oct 22"] .fx-txdaysum'))) throw new Error('a day of one has no total');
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
  // A day's cells are the whole of its button: the platform's own table padding once inset every day in its cell.
  { name: 'Finances: a calendar day fills its cell', screen: 'finances', run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    const gap = await page.$eval('.fx-month button[data-day="2026-10-30"]', (b) => { const c = b.parentElement.getBoundingClientRect(), r = b.getBoundingClientRect(); return Math.max(Math.abs(c.top - r.top), Math.abs(c.left - r.left), Math.abs(c.width - r.width)); });
    if (gap > 1) throw new Error(`the day is ${gap}px inside its cell`);
  } },
  // A bill charged to a card moves no checking money, yet shows on its day, on its card and with the card's due day, apart
  // from checking: its mark in the cell, a row in the day's card, and read out; on the phone, in the day's list.
  ...[[false, 'Finances: a card’s charge shows on its day, on its card'], [true, 'The phone: a card’s charge is a ring on its day, and in the day’s card']].map(([phone, name]) => ({ name, screen: 'finances', ...(phone ? { phone: ['companion', 'finances'] } : {}),
    mock: { finances: { ...finances, ...(phone ? { readOnly: true } : {}), days: finances.days.map((d) => (d.date === '2026-11-12' ? { ...d, charges: [{ payment: 'spotify', amount: -11.99, card: 'visa', due: '2026-11-21' }] } : d)) } }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    if (phone) {
      await page.waitForSelector('.fx-month button[data-day="2026-11-12"] .fx-dotc', { state: 'visible', timeout: 5000 });
      await page.click('.fx-month button[data-day="2026-11-12"]');
      await page.waitForSelector('.fx-dayone li:has-text("Spotify"):has-text("On Chase Freedom, due Nov 21")', { timeout: 5000 });
      return;
    }
    await page.waitForSelector('.fx-month button[data-day="2026-11-12"] .fx-daymarks > *:nth-child(2)', { timeout: 5000 });
    const label = await page.textContent('.fx-month button[data-day="2026-11-12"] .fx-hidden');
    if (!label.includes('Spotify $11.99 on Chase Freedom, due Nov 21')) throw new Error(`Nov 12 reads out as: ${label}`);
    await page.click('.fx-month button[data-day="2026-11-12"]');
    await page.waitForSelector('.fx-dayone li:has-text("Spotify"):has-text("On Chase Freedom, due Nov 21"):has-text("$11.99")', { timeout: 5000 });
    if (await page.$('.fx-dayone li:has-text("Spotify") .fx-out, .fx-dayone li:has-text("Spotify") .fx-in')) throw new Error('a charge reads as checking money');
  } })),
  // A phone's calendar is a month, as every calendar is: seven columns that fit, dots for what moves, the day pressed under
  // it, a swipe turns the month; no long list of days.
  { name: 'The phone, the calendar is a month, and a day pressed opens under it', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.click('.fx-calendar button[aria-label="The month after"]');
    await page.waitForSelector('.fx-month td.fx-low button[data-day="2026-11-01"]', { state: 'visible', timeout: 5000 });
    const seen = await page.evaluate(() => {
      const row = [...document.querySelectorAll('.fx-month tbody tr')][1], cells = [...row.cells].map((c) => c.getBoundingClientRect());
      return { cols: new Set(cells.map((r) => Math.round(r.left))).size, rows: new Set(cells.map((r) => Math.round(r.top))).size, right: Math.max(...cells.map((r) => r.right)), wide: innerWidth, small: Math.min(...[...document.querySelectorAll('.fx-day')].map((b) => Math.min(b.clientWidth, b.clientHeight))), cut: [...document.querySelectorAll('.fx-daynum')].some((n) => n.scrollWidth > n.parentElement.clientWidth), heads: [...document.querySelectorAll('.fx-month th')].filter((h) => h.offsetWidth).length };
    });
    if (seen.cols !== 7 || seen.rows !== 1 || seen.right > seen.wide || seen.small < 34 || seen.cut || seen.heads !== 7) throw new Error(`the month: ${JSON.stringify(seen)}`);
    if (await page.$('.fx-weeks, .fx-weekday')) throw new Error('the long list of days is still there');
    await page.waitForSelector('.fx-month button[data-day="2026-11-06"] .fx-doti', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('.fx-month .fx-daymarks')) throw new Error('logos are squeezed in a phone\'s day');
    await page.click('.fx-month button[data-day="2026-11-06"]');
    await page.waitForSelector('.fx-dayone li:has-text("Alex\'s paycheck")', { state: 'visible', timeout: 5000 });
    await page.click('.fx-month button[data-day="2026-11-11"]');
    await page.waitForSelector('.fx-dayone:has-text("Veterans Day")', { timeout: 5000 });
    if (await page.$('.fx-dayone li button')) throw new Error('a phone allowed only to look can open a payment');
    const swipe = (dx, dy) => page.evaluate(([x, y]) => { const t = document.querySelector('.fx-month'), at = (cx, cy) => new Touch({ identifier: 1, target: t, clientX: cx, clientY: cy });
      t.dispatchEvent(new TouchEvent('touchstart', { bubbles: true, touches: [at(200, 300)], changedTouches: [at(200, 300)] }));
      t.dispatchEvent(new TouchEvent('touchend', { bubbles: true, touches: [], changedTouches: [at(200 + x, 300 + y)] })); }, [dx, dy]);
    await swipe(-30, 200); // a scroll turns nothing
    await page.waitForTimeout(100);
    if (!(await page.textContent('.fx-calendar h2')).includes('November')) throw new Error('scrolling turned the month');
    await swipe(120, 5);
    await page.waitForSelector('.fx-calendar h2:has-text("October 2026")', { timeout: 5000 });
  } },
  // The phone's Dashboard opens with the next two weeks of bills (a card's charge on its card, not counted as checking
  // money; savings and paychecks left out), then the goals, short, with See all; the computer's Dashboard is as it was.
  ...[[true, 'The phone: Finances opens with the bills coming up and the goals'], [false, 'Finances: the computer’s Dashboard has Coming up, as the picture']].map(([phone, name]) => ({ name, screen: 'finances', ...(phone ? { phone: ['companion', 'finances'] } : {}),
    mock: { finances: { ...finances, days: finances.days.map((d) => (d.date === '2026-11-05' ? { ...d, charges: [{ payment: 'spotify', amount: -11.99, card: 'visa', due: '2026-11-21' }] } : d)) } }, run: async (page) => {
    await page.waitForSelector(phone ? '#finances.active .fx-safe' : '#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
    if (!phone) {
      await page.waitForSelector('#finances .fx-board > .fx-comingup', { timeout: 5000 });
      if (await page.$('#finances .fx-board > .fx-goals')) throw new Error('the goals show on the computer’s Dashboard');
      return;
    }
    const first = await page.evaluate(() => [...document.querySelectorAll('#finances .fx-board > .card')].slice(0, 4).map((e) => e.querySelector('h2, strong')?.textContent));
    if (first.join() !== 'After payday,Safe to spend,Recurring,Coming up') throw new Error('the Dashboard opens with ' + first.join(', '));
    // A few bills at first; the rest on asking.
    if ((await page.$$('.fx-comingrows > li')).length !== 5) throw new Error('not five bills at first');
    await page.click('.fx-comingup .fx-showrest');
    if (await page.$('.fx-comingup .fx-showrest')) throw new Error('Show all stays once all show');
    // The paychecks are a list of their own (each person's initial leading), under the bills and never among them.
    // A day's spaces are non-breaking (F14: kept on one line); read as plain spaces.
    const all = await page.$$eval('.fx-comingup li', (ls) => ls.map((l) => ({ pay: !!l.querySelector('.fwhos'), text: l.textContent.replace(/\u00a0/g, ' ') })));
    const pay = all.find((r) => r.pay);
    if (!pay || !pay.text.includes("Alex's paycheck") || !pay.text.includes('Fri, Nov 6') || !pay.text.includes('+$2,150.00')) throw new Error('no paycheck: ' + all.map((r) => r.text).join(' | '));
    if (await page.$('.fx-comingrows .fwhos') || !(await page.$('.fx-comingpays .fwhos'))) throw new Error('the paychecks are among the bills');
    if (!(await page.textContent('.fx-comingup .fx-beforepay')).includes("$2,104.49 of it by Alex's paycheck on Nov 6")) throw new Error('before payday reads ' + await page.textContent('.fx-comingup .fx-beforepay'));
    const rows = all.filter((r) => !r.pay).map((r) => r.text);
    if (!rows.some((r) => r.includes('Mortgage') && r.includes('Sun, Nov 1') && !r.includes('In 2 days') && r.includes('$1,845.00'))) throw new Error('no Mortgage in 2 days: ' + rows.join(' | '));
    if (!rows[0].includes('Tomorrow')) throw new Error('the first is not tomorrow’s: ' + rows[0]);
    if (!rows.some((r) => r.includes('Spotify') && r.includes('on Chase Freedom, due Nov 21') && r.includes('$11.99'))) throw new Error('the card’s charge is not on its card: ' + rows.join(' | '));
    if (rows.some((r) => /Savings|paycheck/.test(r))) throw new Error('savings or a paycheck is listed as a bill');
    if (rows.some((r) => r.includes('Nov 13'))) throw new Error('a bill past the two weeks is listed');
    // The charge is paid with the card, so the total out of checking is the other bills'.
    const stat = await page.textContent('.fx-comingup .fx-stat');
    if (!stat.includes('$2,958.64') || !stat.includes('1 charge on cards')) throw new Error('the total reads ' + stat);
    if (await page.$('.fx-board > :is(.fx-goals, .fx-lead, .fx-moneyflow, .fx-latest)')) throw new Error('another part’s card shows on Today');
    await finTab(page, 'Dashboard › Worth');
    await page.waitForSelector('.fx-board > .fx-goals li', { timeout: 3000 });
    if (await page.$('.fx-board > .fx-goals .fx-whatif, .fx-board > .fx-goals .fx-goalsshort, .fx-board > .fx-goals button:text-is("Add a goal")')) throw new Error('the Dashboard’s goals ask What if, or add');
    if (!(await page.textContent('.fx-goals li:has-text("Emergency fund")')).includes('$90.16 a paycheck, by Jun 30, 2028')) throw new Error('the goal does not say what it needs a paycheck');
    await page.click('.fx-goals button.fx-icon[aria-label="Open Goals"]');
    await page.waitForSelector('.fx-goals button:text-is("What if")', { timeout: 3000 });
    await finTab(page, 'Dashboard');
    await page.click('.fx-comingup button:text-is("Calendar")');
    await page.waitForSelector('.fx-calendar', { timeout: 3000 });
  } })),
  // Nothing due in two weeks, and no goals: it says so, and draws no empty Goals.
  { name: 'The phone: Coming up with nothing due', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, goals: [], days: finances.days.map((d) => ({ ...d, events: (d.events || []).filter((e) => e.people?.length), charges: [] })) } }, run: async (page) => {
    await page.waitForSelector('.fx-comingup:has-text("Nothing due in the next 14 days.")', { timeout: 5000 });
    if (await page.$('#finances .fx-board > .fx-goals')) throw new Error('an empty Goals shows on the Dashboard');
  } },
  // Subscriptions: each a month and a year, dearest first; what renews in a week and a month; yearly against monthly; each one's due day.
  { name: 'Finances: subscriptions, what they cost and when each renews', screen: 'finances', mock: { finances: { ...finances, last: { ...finances.last, spotify: '2026-10-29' } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")');
    // Netflix $15.49, Peloton $44, AMC $29.95, and Spotify $11.99 a month; Lumora Pro $200 a year.
    for (const [stat, want] of [['A month', '$118'], ['A year', '$1,417'], ['Renewing in 7 days', '$59'], ['In 30 days', '$101']]) {
      const text = (await page.textContent(`.fx-subs .fx-stat:has(.fx-caption:has-text("${stat}"))`, { timeout: 5000 })).replace(/\s+/g, ' ');
      if (!text.includes(want)) throw new Error(`${stat}: ${text}`);
    }
    await page.waitForSelector('.fx-subsplit:has-text("Paid yearly: 1 subscription, $200 a year. Paid more often: 4, $1,217 a year.")', { timeout: 5000 });
    const names = await page.$$eval('.fx-subs .fx-rows > li', (lis) => lis.map((li) => li.querySelector('.grow > strong')?.textContent));
    if (names.join() !== 'Peloton,AMC A-List,Lumora Pro,Netflix,Spotify') throw new Error(`in order: ${names}`);
    for (const [name, due] of [['Netflix', 'In 4 days'], ['Lumora Pro', 'Oct 23, 2027'], ['Spotify', 'Just paid']]) await page.waitForSelector(`.fx-subs li:has-text("${name}") .fx-due:has-text("${due}")`, { timeout: 5000 });
    await page.waitForSelector('.fx-subs li:has-text("Lumora Pro"):has-text("$17 a month")', { timeout: 5000 });
    await page.click('.fx-subs li:has-text("Peloton") button');
    await page.waitForSelector('#finSheet:not([hidden]) h2:has-text("Peloton")', { timeout: 5000 });
  } },
  // A subscription's type: suggested from its logo or name, picked by hand, kept; its glyph with no brand; the year by type.
  { name: 'Finances: a subscription\'s type is suggested, can be picked, and sums by type', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'quest', name: 'Questlog', amount: 4, kind: 'subscriptions', type: 'gaming', schedule: { every: 'month', start: '2026-01-02' } }] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    if ((await page.getAttribute('.fx-payments li:has(.grow > strong:text-is("Questlog")) .fmark.icon', 'data-icon', { timeout: 5000 })) !== 'gaming') throw new Error('a gaming subscription with no brand does not show the gaming glyph');
    await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")');
    // Netflix, AMC, and Spotify are streaming ($689 a year), Peloton fitness ($528), Lumora Pro software by hand ($200), Questlog gaming ($48).
    for (const [type, year] of [['Streaming and music', '$689'], ['Fitness', '$528'], ['Software and apps', '$200'], ['Gaming', '$48']]) await page.waitForSelector(`.fx-subtypes li:has-text("${type}"):has-text("${year}")`, { timeout: 5000 });
    await page.waitForSelector('.fx-subs li:has-text("Lumora Pro"):has-text("Software and apps · Yearly")', { timeout: 5000 });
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
  // Renewing soon: the subscriptions due in the next week, soonest first, and what they come to; See all opens
  // Recurring's Subscriptions; with none due it is not drawn.
  { name: 'The phone: the Dashboard leaves renewals to Coming up and Recurring', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await finTab(page, 'Dashboard › Spending', { timeout: 5000 });
    await page.waitForSelector('.fx-latest li', { timeout: 5000 });
    if (await page.$('.fx-renewing')) throw new Error('Renewing soon is still on Spending');
    const titles = await page.$$eval('#finRoot .fx-widget h2', (hs) => hs.map((h) => h.textContent.trim()));
    if (!/^Spent/.test(titles[0]) || titles[1] !== 'Latest transactions') throw new Error(`Spending starts with ${titles}`);
    if ((await page.locator('.fx-latest li').count()) !== 4) throw new Error('not the latest four');
    await finTab(page, 'Dashboard › Paycheck');
    await page.waitForSelector('.fx-paycheck li', { timeout: 5000 });
    if (await page.$('.fx-paycheck .fx-acctrow, .fx-paycheck .fx-onpayday, .fx-paycheck .fx-stat')) throw new Error('the accounts, or what is left again, are still on the Dashboard; Paychecks has them');
    // Recurring: now and the next paycheck, the rest on asking; what the homelab replaces comes after them.
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-paycheckgroup', { timeout: 5000 });
    if ((await page.locator('.fx-paycheckgroup').count()) !== 2) throw new Error('more than two paychecks before they are asked for');
    if (await page.$('.fx-homelab ~ .fx-payments')) throw new Error('the homelab card is before the payments');
    await page.click('.fx-payments button:text-is("Show later paychecks")');
    if ((await page.locator('.fx-paycheckgroup li').count()) !== 18) throw new Error('not every payment');
    if (await page.locator('.fx-payments button:text-is("Show later paychecks")').count()) throw new Error('still offered');
  } },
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
    // Renewing soon lives on Recurring on the computer, on the Dashboard on the phone.
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    if (await page.locator('#finMenu .finmenu').isVisible()) { await finTab(page, 'Recurring'); await page.waitForSelector('.fx-payments', { timeout: 5000 }); }
    if (await page.$('.fx-renewing')) throw new Error('Renewing soon with nothing renewing');
  } },
  { name: 'The phone, view only: a subscription\'s new price is said, with nothing to press', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, paid: [
    { payment: 'netflix', due: '2026-09-03', date: '2026-09-03', amount: 17.99, planned: 15.49, transaction: 'x1' },
    { payment: 'netflix', due: '2026-10-03', date: '2026-10-03', amount: 17.99, planned: 15.49, transaction: 'x2' }] } }, run: async (page) => {
    await page.waitForSelector('.fx-prices li:has-text("Netflix is now $17.99, was $15.49")', { timeout: 5000 });
    if (await page.$('.fx-prices button')) throw new Error('a phone that may only look can change the price');
  } },
  { name: "Finances: a calendar day's recorded transactions sit right under their heading", screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Calendar', { timeout: 5000 });
    await page.waitForSelector('.fx-dayone .fx-daysub:text-is("Recorded today")', { timeout: 5000 });
    const gap = await page.evaluate(() => document.querySelector('.fx-dayone .fx-daysub + .fx-rows li').getBoundingClientRect().top - document.querySelector('.fx-dayone .fx-daysub').getBoundingClientRect().bottom);
    if (gap < 0 || gap > 16) throw new Error(`the first one is ${gap}px under its heading`);
  } },
];
