// Finances' smokes: goals, set aside, financial independence and what the homelab does.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { finances } from '../fixtures/finances.mjs';
import { finAdd, finTab } from '../fixtures/steps-finances.mjs';

const scorePlan = (scores, more) => ({ finances: { ...finances, plan: { ...finances.plan, scores, ...more } } });
const eventPlan = (events, more) => ({ finances: { ...finances, plan: { ...finances.plan, events, ...more } } });
const lifeEvents = [{ id: 'e1', kind: 'child', name: 'Have a child', on: '2028-06', monthly: 900, years: 18 }, { id: 'e2', kind: 'home', name: 'A bigger home', on: '2031-03', amount: 550000, down: 150000, rate: 6.5, sell: true }, { id: 'e4', kind: 'retire', name: 'Retire', on: '2055-06' }];
const alex = finances.plan.people[0].id;
const twoScores = [{ id: 's1', who: alex, on: '2026-08-01', score: 731, kind: 'fico' }, { id: 's2', who: alex, on: '2026-10-12', score: 742, kind: 'fico' }];

export const financesGoalsSmokes = [
  // The owner's iPhone Duo, closed: a short goal's name broke in two beside its mark.
  { name: "Finances: a goal's name keeps one line on a folded phone", screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 382, height: 580 });
    await finTab(page, 'Goals', { timeout: 5000 });
    const lines = await page.$$eval('.fx-goalname strong', (l) => l.map((x) => [x.textContent, Math.round(x.getBoundingClientRect().height / parseFloat(getComputedStyle(x).lineHeight))]));
    if (!lines.length || lines.some(([, n]) => n !== 1)) throw new Error('names over more than a line: ' + JSON.stringify(lines));
    await assertCleanLayout(page);
  } },
  // On an iPad upright: a card's title broke in two beside its buttons, and one figure of Reports was left alone on a row.
  ...[['iPad', 834, 1194], ['iPhone', 390, 844]].map(([device, width, height]) => ({ name: `Finances: titles keep one line and no figure stands alone, ${device}`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    for (const tab of ['Transactions', 'Net worth', 'Reports', 'Goals', 'Accounts']) {
      await finTab(page, tab, { timeout: 5000 });
      const bad = await page.$$eval('#finRoot .card.fx-widget.spanall > .row', (rows) => rows.filter((r) => r.checkVisibility()).flatMap((r) => {
        const h = r.querySelector('h2'), acts = r.querySelector('.fx-actions'), hb = h.getBoundingClientRect(), out = [];
        if (hb.height > 1.6 * parseFloat(getComputedStyle(h).fontSize) * 1.3) out.push(h.textContent + ' breaks in two');
        // Buttons under their title start where it does.
        const ab = acts?.getBoundingClientRect();
        if (ab && ab.top >= hb.bottom && Math.abs(ab.left - hb.left) > 1) out.push(h.textContent + "'s buttons stand apart from it");
        return out;
      }));
      if (bad.length) throw new Error(`${tab}: ${bad.join('; ')}`);
      if (tab === 'Reports') {
        const rows = await page.$$eval('.fx-reportsum .fx-stats > *', (l) => l.map((x) => Math.round(x.getBoundingClientRect().top)));
        if (rows.length !== 4 || rows[0] !== rows[1] || rows[2] !== rows[3]) throw new Error('the four figures stand at ' + rows);
        if (device === 'iPad') {
          const flow = await page.$$eval('.fx-flowstrip > *', (l) => l.map((x) => Math.round(x.getBoundingClientRect().top)));
          if (new Set(flow).size !== 1) throw new Error("Money flow's figures stand at " + flow);
        }
      }
      if (tab === 'Net worth') {
        const [figure, change] = await page.$eval('.fx-worthchart .fx-stat.lg', (s) => ['.fx-figure', '.fx-aside .fx-amount'].map((q) => { const b = s.querySelector(q).getBoundingClientRect(); return { left: b.left, top: b.top, bottom: b.bottom }; }));
        if (change.top >= figure.bottom - 2 && Math.abs(change.left - figure.left) > 1) throw new Error(`the change starts at ${change.left}, the figure at ${figure.left}`);
      }
      await assertCleanLayout(page);
    }
  } })),
  // The years ahead: net worth decades out, each life event a flag to drag to another month, press to change, or move by keyboard.
  { name: 'Finances: the years ahead, an event dragged, moved by keyboard, and opened', screen: 'finances', mock: eventPlan(lifeEvents), run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    const card = page.locator('.fx-years'), flag = card.locator('.fx-flag:text-is("A bigger home")');
    await flag.scrollIntoViewIfNeeded();
    await assertCleanLayout(page);
    const said = () => page.locator('.fx-years .fx-stat').innerText();
    const before = await said(), box = await flag.boundingBox(), plot = await card.locator('.fx-plot').boundingBox();
    await page.mouse.move(box.x + 20, box.y + 10); await page.mouse.down();
    await page.mouse.move(plot.x + plot.width / 2, box.y + 10, { steps: 8 });
    await card.locator('.fx-flag.held').waitFor();
    if (await said() === before) throw new Error('The forecast holds still while an event is dragged');
    await page.mouse.up();
    const on = () => page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.events.find((e) => e.id === 'e2').on);
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1);
    if (!/^204[12]-/.test(await on())) throw new Error(`Dropped halfway through 30 years, it is ${await on()}`);
    if (await page.locator('#finSheet[open]').count()) throw new Error('Letting go of an event opened it');
    await flag.focus(); await page.keyboard.press('Shift+ArrowLeft');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 2, null, { timeout: 5000 });
    await page.click('.fx-years .fx-flag:text-is("Retire")');
    await page.waitForSelector('#finSheet h2:text-is("Retire")');
  } },
  { name: 'Finances: an event is added to the years ahead, and the plan is as it was', screen: 'finances', run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    if (await page.locator('.fx-years .fx-flag').count()) throw new Error('An event nobody added');
    await page.click('.fx-years button:text-is("Add an event")');
    await page.click('#finSheet button:text-is("A cost")');
    await page.click('#finSheet button[type=submit]');
    await page.waitForSelector('#finSheet :text("Type an amount.")');
    await page.locator('#finSheet label:has-text("Cost once") input').fill('9000');
    await page.click('#finSheet button[type=submit]');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.at(-1)?.events?.length === 1);
    const p = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (p.events[0].kind !== 'cost' || p.events[0].amount !== 9000) throw new Error(JSON.stringify(p.events));
    if (p.payments.length !== finances.plan.payments.length || JSON.stringify(p.goals) !== JSON.stringify(finances.plan.goals)) throw new Error('The plan changed with it');
  } },
  { name: 'Finances: the years ahead say nothing with amounts hidden', screen: 'finances', mock: eventPlan([{ id: 'e4', kind: 'retire', name: 'Retire', on: '2027-01' }], { hideAmounts: true }), run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-years .fx-flag');
    const text = await page.locator('.fx-years').innerText();
    if (/\$\d|runs out|growth|about /i.test(text)) throw new Error(`Hidden, it says ${text}`);
  } },
  { name: 'Finances: the years ahead say when money runs out', screen: 'finances', mock: eventPlan([{ id: 'e4', kind: 'retire', name: 'Retire', on: '2027-01', amount: 60000 }]), run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-years .fx-stat:has-text("Money runs out")');
  } },
  { name: 'The phone, view only: the years ahead shown, nothing to move or add', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, plan: { ...finances.plan, events: lifeEvents } } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .fx-parts button:text-is("Ahead")');
    await page.waitForSelector('.fx-years .fx-flag:disabled');
    if (await page.locator('.fx-years button:has-text("Add"), .fx-years button:has-text("What it counts"), .fx-years .fx-flag:enabled').count()) throw new Error('It can be changed');
  } },
  // Credit scores: typed in by hand, a trend for each person and kind, the kinds never compared.
  { name: 'Finances: a credit score is typed in, and a second makes a trend', screen: 'finances', mock: scorePlan(twoScores.slice(0, 1)), run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-scores .fx-scorefig:text-is("731")');
    if (await page.locator('.fx-scores .fx-area').count()) throw new Error('One score draws a trend');
    await page.click('.fx-scores .fx-scorehead button');
    // Whose it is: one control, as the kind under it, no loose buttons (the owner, Dec 28).
    await page.waitForSelector('#finSheet [role=radiogroup][aria-label="Whose"] [aria-checked="true"]', { timeout: 3000 });
    if (await page.locator('#finSheet .fx-goalstarts').count()) throw new Error('Whose is still loose buttons');
    await page.fill('#finSheet input[placeholder="742"]', '7420');
    await page.click('#finSheet button[type=submit]');
    await page.waitForSelector('#finSheet :text("A score is from 250 to 900.")');
    await page.fill('#finSheet input[placeholder="742"]', '745');
    await page.fill('#finSheet input[type=date]', '2026-10-20');
    await page.click('#finSheet button[type=submit]');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.at(-1)?.scores?.length === 2);
    const s = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).scores[1]);
    if (s.score !== 745 || s.kind !== 'fico' || s.on !== '2026-10-20' || !s.who) throw new Error(JSON.stringify(s));
  } },
  { name: 'Finances: credit scores say how they moved, and each can be opened to change', screen: 'finances', mock: scorePlan([...twoScores, { id: 's3', who: 'Sam', on: '2026-10-01', score: 690, kind: 'vantage' }]), run: async (page) => {
    await page.waitForSelector('#finRoot .fx-scoresnow:has-text("742"):has-text("Sam")');
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-score:has-text("FICO"):has-text("Very good"):has-text("Up 11")');
    if (await page.locator('.fx-score .fx-area').count() !== 1) throw new Error('A trend for a single score, or for two kinds together');
    await assertCleanLayout(page);
    await page.click('.fx-score button:text-is("All 2")');
    await page.click('.fx-score li:has-text("731") button');
    await page.waitForSelector('#finSheet h2:text-is("Credit score")');
    if (await page.inputValue('#finSheet input[placeholder="742"]') !== '731') throw new Error('Opened another');
  } },
  { name: 'Finances: hidden amounts hide credit scores too', screen: 'finances', mock: scorePlan(twoScores, { hideAmounts: true }), run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.waitForSelector('.fx-scores .fx-scorefig:text-is("•••")');
    const html = await page.locator('.fx-scores').evaluate((e) => e.outerHTML);
    for (const tell of ['742', '731', 'Very good', 'Good', 'fx-area', 'fx-in', 'Up ']) if (html.includes(tell)) throw new Error(`Hidden, it still says ${tell}`);
  } },
  { name: 'The phone, view only: credit scores shown, none added', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true, plan: { ...finances.plan, scores: twoScores } } }, run: async (page) => {
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .fx-parts button:text-is("Credit")');
    await page.waitForSelector('.fx-scores .fx-scorefig:text-is("742")');
    if (await page.locator('.fx-scores button:has-text("Add")').count()) throw new Error('A score can be added');
  } },
  // A small phone, Dec 26: "$61.3k of $1.58M ·" ended its line in the dot.
  { name: 'The phone: financial independence says how far in a line of its own, with no dot left at its end', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-fire .fx-firehave', { timeout: 5000 });
    const have = (await page.innerText('.fx-fire .fx-firehave')).trim();
    if (!/^\$[\d.]+k? of \$[\d.]+M$/.test(have)) throw new Error('its first line says ' + have);
    const box = await page.$eval('.fx-fire .fx-firesays', (p) => { const r = document.createRange(); r.selectNodeContents(p.lastChild); return [p.querySelector('.fx-firehave').getBoundingClientRect().bottom, r.getBoundingClientRect().top]; });
    if (box[1] < box[0] - 3) throw new Error('the rest starts on the same line');
  } },
  // Financial independence: an estimate, said to be one; what is enough, how far there, and when, two growth points either way.
  // The two assumptions are kept as they change, within reason.
  { name: 'Finances: financial independence, an estimate and its two assumptions', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-fire .fx-firewhen:has-text("About Apr 2062"):has-text("An estimate, not advice")', { timeout: 5000 });
    const says = (await page.textContent('.fx-fire .fx-firesays')).replace(/\s+/g, ' ').trim();
    if (says !== '$61.3k of $1.58M · $63.2k a year to live on · $1.08k a month put by') throw new Error(`says ${says}`);
    if ((await page.getAttribute('.fx-fire .fx-firewhen', 'title')) !== 'Aug 2055 at 7% growth, Jan 2074 at 3%') throw new Error('either way reads ' + await page.getAttribute('.fx-fire .fx-firewhen', 'title'));
    if (await page.$('.fx-fire input')) throw new Error('its fields show before they are asked for');
    await page.click('.fx-fire button:text-is("What it counts")');
    await page.fill('.fx-fire input[aria-label="Growth a year after rising prices, %"]', '25');
    await page.press('.fx-fire input[aria-label="Growth a year after rising prices, %"]', 'Tab');
    await page.waitForSelector('.fx-fire .formerr:text-is("Growth a year is between -10% and 20%.")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.financesSaved?.length)) throw new Error('growth of 25% was kept');
    await page.fill('.fx-fire input[aria-label="Share to spend a year, %"]', '3.5');
    await page.press('.fx-fire input[aria-label="Share to spend a year, %"]', 'Tab');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (plan.withdraw !== 3.5 || plan.growth) throw new Error(`kept ${plan.withdraw} ${plan.growth}`);
    // What it counts: a month's spending typed over, savings counted too, then all back to the plan's own.
    await page.waitForSelector('.fx-fire .fx-firesays:has-text("of $1.81M")', { timeout: 5000 });
    if (await page.$('.fx-fire button:text-is("Reset to actual")')) throw new Error('Reset to actual with nothing changed');
    await page.fill('.fx-fire input[aria-label="Spending a month"]', '4000');
    await page.press('.fx-fire input[aria-label="Spending a month"]', 'Tab');
    await page.waitForSelector('.fx-fire .fx-firesays:has-text("$48.0k a year to live on")', { timeout: 5000 });
    await page.click('.fx-fire .fx-fireaccts li:has-text("BofA Savings") input');
    await page.waitForFunction(() => window.__MOCK.financesSaved.at(-1).fireAccounts?.length > 1, null, { timeout: 5000 });
    await page.click('.fx-fire button:text-is("Reset to actual")');
    await page.waitForSelector('.fx-fire .fx-firesays:has-text("$63.2k a year to live on")', { timeout: 5000 });
    const back = await page.evaluate(() => window.__MOCK.financesSaved.at(-1));
    if (back.fireAccounts || back.fireSpend || back.fireSave !== undefined) throw new Error('Reset to actual kept ' + JSON.stringify([back.fireAccounts, back.fireSpend, back.fireSave]));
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
    await page.waitForSelector('.fx-homelab li:has-text("Netflix"):has-text("Jellyfin is running"):has-text("$185.88 a year")', { timeout: 5000 });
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
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside .fx-setasidesays:text-is("$18.47 from each paycheck covers them as they come.")', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Water and sewer"):has-text("$480.00 a year · next Jan 10, 2027"):has-text("$13.03 a paycheck")', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Lumora Pro"):has-text("$200.00 a year · next Oct 23, 2027"):has-text("$5.43 a paycheck")', { timeout: 5000 });
    await page.click('.fx-setaside button:text-is("Set it aside with each paycheck")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    let x = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.find((q) => q.name === 'Set aside for bills'));
    if (x?.amount !== 18.47 || x.to !== 'sav' || x.kind !== 'savings' || x.schedule.every !== 'paycheck' || x.schedule.person) throw new Error(`added ${JSON.stringify(x)}`);
    await page.waitForSelector('.fx-setaside .fx-setasidesays:has-text("“Set aside for bills” moves it into BofA Savings.")', { timeout: 5000 });
    if (await page.$('.fx-setaside button')) throw new Error('offered again when it is up to date');
  } },
  // Every 6 months and every 2 years, wherever a rhythm is said: picked in the form, on its row, and in what is set aside.
  { name: 'Finances: a bill every 6 months and one every 2 years', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments,
    { id: 'carins', name: 'Car insurance twice a year', amount: 540, kind: 'car', schedule: { every: '6 months', start: '2026-07-15' } },
    { id: 'domain', name: 'Domain name', amount: 48, kind: 'subscriptions', type: 'software', schedule: { every: '2 years', start: '2026-03-03' } }] } } }, run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Car insurance twice a year"):has-text("$1,080.00 a year")', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside li:has-text("Domain name"):has-text("$24.00 a year")', { timeout: 5000 });
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")');
    await page.waitForSelector('.fx-subs li:has-text("Domain name"):has-text("Every 2 years on Mar 3 · $24 a year")', { timeout: 5000 });
    await page.waitForSelector('.fx-subsplit:has-text("Paid yearly or less often: 2 subscriptions")', { timeout: 5000 });
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    const has = await page.$$eval('#finSheet select option', (os) => os.map((o) => o.textContent));
    for (const t of ['Every 2 months', 'Every 4 months', 'Every 6 months', 'Every 2 years']) if (!has.includes(t)) throw new Error('not offered: ' + t);
  } },
  { name: 'Finances: set aside brought up to date when the bills changed', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, { id: 'aside', name: 'Set aside for bills', amount: 10, kind: 'savings', to: 'sav', schedule: { every: 'paycheck', start: '2026-10-30' } }] } } }, run: async (page) => {
    await finTab(page, 'Pay › More', { timeout: 5000 });
    await page.waitForSelector('.fx-setaside .fx-setasidesays:has-text("“Set aside for bills” moves $10.00 now.")', { timeout: 5000 });
    await page.click('.fx-setaside button:text-is("Make it $18.47 a paycheck")');
    await page.waitForFunction(() => window.__MOCK.financesSaved?.length === 1, null, { timeout: 5000 });
    const list = await page.evaluate(() => window.__MOCK.financesSaved.at(-1).payments.filter((q) => q.name === 'Set aside for bills'));
    if (list.length !== 1 || list[0].id !== 'aside' || list[0].amount !== 18.47) throw new Error(`kept ${JSON.stringify(list)}`);
  } },
  // Goals on Net worth: each with what is left, what it needs a month and a paycheck by its day, and its pace (amber when that is late).
  { name: 'Finances: goals say what is left, what they need, and their pace', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    // A card each: a ring round its icon, what is left large, what it needs, and its pace.
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund"):has-text("$5,500.00 left"):has-text("$90.16 a paycheck, by Jun 30, 2028")', { timeout: 5000 });
    const saved = (await page.textContent('.fx-goals li:has-text("Emergency fund") .fx-goalsaved', { timeout: 5000 })).replace(/\s+/g, ' ').trim();
    if (saved !== '$6,500.00 of $12,000.00') throw new Error(`what is saved: ${saved}`);
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund"):has-text("54%"):has-text("There by May 2027 at this pace")', { timeout: 5000 });
    if (await page.locator('.fx-goals .fx-budgetbar').count()) throw new Error('a goal has a bar as well as its ring');
    const on = await page.$eval('.fx-goals li:has-text("Emergency fund") .fx-goalring circle.on', (c) => { const [a, b] = c.getAttribute('stroke-dasharray').split(' ').map(Number); return a / b; });
    if (Math.abs(on - 6500 / 12000) > 0.01) throw new Error(`the ring is ${on} round`);
    await page.waitForSelector('.fx-goals li:has-text("Japan trip") .fx-warn:has-text("There by Oct 2031")', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Japan trip") .fx-goalring.warn', { timeout: 5000 });
    if (await page.$('.fx-goals li:has-text("Emergency fund") .fx-warn')) throw new Error('a goal on pace is marked behind');
  } },
  // The goals together need more a month than the plan puts by: said over them. What if: another amount a paycheck, or another day.
  { name: 'Finances: goals that need more than is put by, and what if', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals .fx-goalsshort:has-text("$377.45 a month short"):has-text("$1,060.78 needed, $683.33 put by")', { timeout: 5000 });
    if (await page.$('.fx-goals .fx-whatif')) throw new Error('What if is open before it is asked for');
    await page.click('.fx-goals button:text-is("What if")');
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
  // A goal to pay off a card or loan, from one click; and a goal's money reserved with each paycheck, then undone.
  { name: 'Finances: a debt to pay off as a goal, and money reserved each paycheck', screen: 'finances', run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Japan trip") .pill:text-is("Behind")', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund") .pill:text-is("On track")', { timeout: 5000 });
    if (await page.$('.fx-goals [aria-haspopup]')) throw new Error('reserving is still in a menu');
    await page.click('.fx-goals li:has-text("Emergency fund") button:text-is("Reserve $90.16")');
    await page.waitForSelector('#undoNote:has-text("reserved for Emergency fund")', { timeout: 5000 });
    const x = (await page.evaluate(() => window.__MOCK.financesSaved.at(-1))).payments.at(-1);
    if (x.name !== 'For Emergency fund' || x.amount !== 90.16 || x.schedule.every !== 'paycheck' || !x.to || x.to === finances.checking) throw new Error('reserved ' + JSON.stringify(x));
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund"):has-text("$90.16 reserved each paycheck") button:text-is("Stop reserving")', { timeout: 5000 });
    await page.click('#undoNote button:text-is("Undo")');
    await page.waitForFunction(() => !document.querySelector('.fx-goals').textContent.includes('reserved each paycheck'), null, { timeout: 5000 });
    await finAdd(page, 'Add a goal', { timeout: 5000 });
    await page.click('#finSheet .fx-goalstarts button:text-is("Emergency fund")');
    if (!(+(await page.inputValue('#finSheet label:has-text("How much it needs") input')).replace(/,/g, '') > 0)) throw new Error('an emergency fund starts from nothing');
    await page.click('#finSheet .fx-goalstarts button:has-text("Pay off")');
    if (await page.$('#finSheet .goalshares')) throw new Error('a debt still asks which savings count');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const g = (await page.evaluate(() => window.__MOCK.financesSaved.at(-1))).goals.at(-1);
    if (!g.debt || g.shares || !g.name.startsWith('Pay off ') || !(g.target > 0)) throw new Error('kept ' + JSON.stringify(g));
  } },
  { name: 'The phone: Finances reserves for a goal on its card, and keeps Manage', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund") button:text-is("Reserve $90.16")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")', { timeout: 5000 });
    await page.click('.fx-transactions [role=menuitem]:text-is("Categories")', { timeout: 5000 });
    await page.waitForSelector('#finSheet:not([hidden]) h2:text-is("Categories")', { timeout: 5000 });
  } },
  // A goal's amount runs whole on one line under its name, close to it, with the mark on the name's own line.
  { name: 'The phone: what the goals are short by never breaks inside its amounts', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goalsshort .fx-keep', { timeout: 5000 });
    const lines = await page.$$eval('.fx-goalsshort > *', (els) => els.map((e) => { const r = document.createRange(); r.selectNodeContents(e); return new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size; }));
    if (lines.length !== 2 || lines.some((n) => n !== 1)) throw new Error('lines each takes: ' + lines.join(', '));
  } },
  { name: "The phone: a goal's name, mark and amount each keep to one line", screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goaltop .fx-goalpill', { timeout: 5000 });
    const bad = await page.$$eval('.fx-goaltop', (tops) => tops.flatMap((t) => {
      const box = (q) => t.querySelector(q)?.getBoundingClientRect();
      const name = box('.fx-goalname strong'), saved = box('.fx-goalsaved'), pill = box('.fx-goalpill');
      const said = t.textContent;
      return [saved.height > 24 && `${said}: its amount wraps`, name.height > 30 && `${said}: its name wraps`, saved.top - name.bottom > 14 && `${said}: ${saved.top - name.bottom}px under its name`,
        pill && Math.abs((pill.top + pill.bottom) / 2 - (name.top + name.bottom) / 2) > 5 && `${said}: its mark is off the name's line`].filter(Boolean);
    }));
    if (bad.length) throw new Error(bad.join('; '));
  } },
  { name: 'The phone, view only: goals shown, none added or opened', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } }, run: async (page) => {
    // The Dashboard's goals: none opened, only the ↗ to Goals.
    await finTab(page, 'Dashboard › Worth');
    await page.waitForSelector('.fx-board > .fx-goals li:has-text("Emergency fund")', { timeout: 5000 });
    if (await page.$('.fx-goals li button, .fx-goals input, .fx-goals select')) throw new Error('a phone allowed only to look can open or type into a goal on the Dashboard');
    await finTab(page, 'Goals', { timeout: 5000 });
    await page.waitForSelector('.fx-goals li:has-text("Emergency fund")', { timeout: 5000 });
    if (await page.$('.fx-goals button, .fx-goals input, .fx-goals select')) throw new Error('a phone allowed only to look can add, open, or type into a goal');
  } },
];
