// Finances' smokes: the Dashboard, its period, menus and the first things to add.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { demo, financesFirst, finances, insightLedger, ledgerMonths } from '../fixtures/finances.mjs';
import { assertCleanLayout, layoutScreens } from '../fixtures/layout.mjs';
import { finCardPage, finPart, finTab } from '../fixtures/steps-finances.mjs';

const empty = { finances: { ...financesFirst, checking: '', accounts: undefined, periods: [], days: [], plan: { rev: 'new' } }, ledger: { rev: 'new', transactions: [] }, demo };
const demoSmoke = async (page) => {
  // Offered where there is nothing yet; then every page is the made-up household's, and says so.
  await page.click('.fx-trydemo button');
  await page.waitForSelector('.fx-demo', { timeout: 5000 });
  if (!/^Demo/.test(await page.textContent('.fx-demo'))) throw new Error('the demo does not say so');
  if (await page.locator('.fx-trydemo').count()) throw new Error('the demo is still offered while it is on');
  await finTab(page, 'Accounts', { timeout: 5000 });
  const name = demo.view.plan.accounts[0].name;
  await page.waitForFunction((n) => document.querySelector('#finRoot').textContent.includes(n), name, { timeout: 5000 });
  if (!await page.locator('.fx-demo').count()) throw new Error('Accounts does not say it is the demo');
  await assertCleanLayout(page);
  // A change made in it is kept in it, and nothing reaches the homelab.
  const change = await page.evaluate(() => { const c = window.__MOCK; return { plan: (c.financesSaved || []).length, ledger: (c.ledgerSaved || []).length }; });
  if (change.plan || change.ledger) throw new Error(`the demo was saved to the homelab: ${JSON.stringify(change)}`);
  // Off: the real Finances again, with nothing of the demo left.
  await page.click('.fx-demo button');
  await page.waitForSelector('.fx-trydemo', { timeout: 5000 });
  const left = await page.evaluate((n) => ({ demo: !!document.querySelector('.fx-demo'), named: document.querySelector('#finRoot').textContent.includes(n) }), name);
  if (left.demo || left.named) throw new Error(`the demo is still there: ${JSON.stringify(left)}`);
};

// Back, once the demo has ended, to one of its accounts' pages: Accounts, never an empty page.
const demoAccountSmoke = async (page) => {
  await page.click('.fx-trydemo button');
  await page.waitForSelector('.fx-demo', { timeout: 5000 });
  await finTab(page, 'Accounts', { timeout: 5000 });
  const name = demo.view.plan.accounts[0].name;
  await page.click(`#finRoot .fx-accts button:has-text(${JSON.stringify(name)}), #finRoot button:has-text(${JSON.stringify(name)})`);
  await page.waitForSelector(`.fx-account h2:text-is(${JSON.stringify(name)})`, { timeout: 5000 });
  await page.click('.fx-demo button');
  await page.waitForSelector('.fx-trydemo', { timeout: 5000 });
  await page.evaluate(() => document.getElementById('finRoot').dispatchEvent(new MouseEvent('mouseup', { button: 3, bubbles: true, cancelable: true })));
  await page.waitForSelector('h1:text-is("Accounts")', { timeout: 5000 });
  await page.waitForSelector('#finRoot button:text-is("Add an account")', { timeout: 5000 });
  const said = await page.textContent('#finRoot');
  if (/any more/.test(said) || said.includes(name)) throw new Error(`a page of the demo's is still open: ${said.slice(0, 200)}`);
  await assertCleanLayout(page);
};

// The layout list's own Budgets, with every note a row can have.
const budgetsOpen = () => { const [, screen, go, extra] = layoutScreens.find(([label]) => label === 'Finances › Budgets, everything else open'); return { screen, go, ...(extra || {}) }; };

export const financesDashboardSmokes = [
  // A section opened as far down as the one before it was scrolled (Dec 26): it is at its top, and stays there; Back finds
  // the one before where it was left.
  { name: 'Finances: a page opens at its top, and Back finds the one before where it was', screen: 'finances', mock: { finances: demo.view, ledger: demo.ledger }, run: async (page) => {
    const top = () => page.evaluate(() => Math.round(document.querySelector('main').scrollTop));
    // Its place through the next second: what is drawn a moment later moves it neither.
    const stays = async (want, what) => { for (let i = 0; i < 8; i++) { const at = await top(); if (Math.abs(at - want) > 1) throw new Error(`${what} is ${at}px down, not ${want}`); await page.waitForTimeout(120); } };
    await page.waitForSelector('.fx-widget', { timeout: 5000 });
    await page.waitForTimeout(500);
    await page.evaluate(() => { document.querySelector('main').scrollTop = 200; });
    await page.waitForTimeout(300);
    const left = await top();
    if (left < 150) throw new Error(`only scrolls to ${left}: the case proves nothing`);
    await finTab(page, 'Transactions');
    await stays(0, 'Transactions');
    await page.evaluate(() => window.dispatchEvent(new MouseEvent('mouseup', { button: 3, bubbles: true, cancelable: true })));
    await page.waitForSelector('.fx-widget', { timeout: 5000 });
    await page.waitForTimeout(300);
    await stays(left, 'the page Back went to');
  } },
  ...[1280, 1024].map((width) => ({ name: `Finances: the demo, on and off, at ${width}`, screen: 'finances', mock: empty, run: async (page) => {
    await page.setViewportSize({ width, height: width === 1280 ? 800 : 720 });
    await demoSmoke(page);
  } })),
  { name: 'The phone: Finances’ demo, on and off', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: empty, run: demoSmoke },
  { name: 'Finances: back to an account of the demo’s once it has ended opens Accounts', screen: 'finances', mock: empty, run: demoAccountSmoke },
  { name: 'The phone: no demo where it may only look', screen: 'finances', phone: ['companion', 'finances'], mock: { ...empty, finances: { ...empty.finances, readOnly: true } }, run: async (page) => {
    await page.waitForSelector('#finRoot .finstart', { timeout: 5000 });
    if (await page.locator('.fx-trydemo').count()) throw new Error('the demo is offered to one who may only look');
  } },
  { name: 'Finances: a mortgage payment is spent, in every total', screen: 'finances', mock: { finances: demo.view, ledger: demo.ledger }, run: async (page) => {
    // The demo's October: a mortgage of $1,845 and a car payment of $412, into its loans.
    const cents = (s) => Math.round(Number(s.replace(/[^0-9.]/g, '')) * 100);
    await finTab(page, 'Reports', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-sankey, #finRoot svg', { timeout: 5000 });
    const reports = await page.textContent('#finRoot');
    if (!/Mortgage or rent/.test(reports)) throw new Error('Reports does not say what the mortgage took');
    // Month by month opens on what changes, not on twelve bars of the mortgage.
    if (!await page.locator('.fx-trend h2:text-is("Food, month by month")').count()) throw new Error('month by month opens on ' + await page.textContent('.fx-trend h2'));
    const out = cents(reports.match(/\$([\d,]+)\s*Money out/)?.[1] || '0') / 100;
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-txcat', { timeout: 5000 });
    const row = await page.evaluate(() => [...document.querySelectorAll('#finRoot li')].find((li) => /^Car payment/.test(li.innerText))?.querySelector('.fx-txcat').innerText.trim());
    if (row !== 'Car') throw new Error(`the car payment is under ${row}`);
    const saved = await page.evaluate(() => [...document.querySelectorAll('#finRoot li')].find((li) => /^Savings/.test(li.innerText))?.querySelector('.fx-txcat').innerText.trim());
    if (saved !== 'Transfer') throw new Error(`money into savings is under ${saved}`);
    await finTab(page, 'Budgets', { timeout: 5000 });
    await page.waitForSelector('.fx-txsum', { timeout: 5000 });
    const sum = await page.textContent('.fx-txsum');
    const here = cents(sum.match(/\$([\d,]+)\s*Money out/)?.[1] || '0') / 100;
    if (out < 1845 + 412 || here !== out) throw new Error(`Reports says ${out} went out, Budgets ${here}`);
  } },
  { name: 'Finances: a change in the demo stays in the demo', screen: 'finances', mock: { demo }, run: async (page) => {
    // Over a real household: hide the amounts in the demo, and the real plan is as it was.
    const real = finances.plan.accounts[0].name;
    await page.waitForSelector('#finRoot .fx-board', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.financesSaved = []; window.__MOCK.ledgerSaved = []; });
    await page.click('.fx-addmore');
    await page.click('text=Try it with made-up numbers');
    await page.waitForSelector('.fx-demo', { timeout: 5000 });
    await page.click('#finances button[aria-label="Hide amounts"]');
    await page.waitForFunction(() => window.__MOCK.demoAsked.length > 1, null, { timeout: 5000 });
    await page.waitForTimeout(200);
    const c = await page.evaluate(() => ({ plan: window.__MOCK.financesSaved.length, ledger: window.__MOCK.ledgerSaved.length, hidden: window.__MOCK.demoAsked.at(-1)[0].hideAmounts }));
    if (c.plan || c.ledger || !c.hidden) throw new Error(`where the demo's change went: ${JSON.stringify(c)}`);
    await page.click('.fx-demo button');
    await page.waitForFunction(() => !document.querySelector('.fx-demo') && document.querySelector('#finRoot .fx-board'), null, { timeout: 5000 });
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForFunction((n) => document.querySelector('#finRoot').textContent.includes(n), real, { timeout: 5000 });
    if (await page.evaluate(() => document.documentElement.innerHTML.includes('$•••'))) throw new Error("the demo hid the real amounts");
  } },
  // A relative's Mac, Dec 25: Investments' figure ran into its +2.7%, and a dot stood on a line of its own.
  { name: 'Finances: a figure and what is beside it never touch, at any width', screen: 'finances', mock: { finances: demo.view, ledger: demo.ledger }, run: async (page) => {
    for (const width of [860, 1024, 1150, 1175, 1230, 1280, 1366]) {
      await page.setViewportSize({ width, height: 800 });
      await page.waitForTimeout(250);
      const bad = await page.evaluate(() => {
        const box = (e) => { const r = document.createRange(); r.selectNodeContents(e); return r.getBoundingClientRect(); };
        const out = [...document.querySelectorAll('#finRoot .card-figure')].filter((f) => {
          const chip = f.querySelector('.card-figurechip');
          if (!chip?.offsetWidth) return false;
          const a = box(f.querySelector('.card-figurevalue')), b = chip.getBoundingClientRect();
          return a.right > b.left - 4 && a.bottom > b.top + 1 && a.top < b.bottom - 1;
        }).map((f) => f.textContent);
        // Under its figure, the comparison starts where the figure does, its words beside it.
        for (const f of document.querySelectorAll('#finRoot .fx-widget > .card-figure')) {
          const chip = f.querySelector('.card-figurechip'), words = chip?.querySelector('.chip-words');
          if (!chip?.offsetWidth || chip.getBoundingClientRect().top < f.querySelector('.card-figuremain').getBoundingClientRect().bottom - 1) continue;
          if (Math.abs(chip.getBoundingClientRect().left - f.getBoundingClientRect().left) > 1) out.push('hangs away from its figure: ' + f.textContent);
          if (words && words.offsetTop > chip.querySelector('.chip-pill').offsetTop + 12) out.push('its words on another line: ' + f.textContent);
        }
        for (const s of document.querySelectorAll('.fx-insights .line .fx-keep')) if (s.previousSibling?.textContent.trim() === '·') out.push('a dot by itself: ' + s.parentElement.textContent);
        return out;
      });
      if (bad.length) throw new Error(`at ${width}: ${bad.join(' | ')}`);
    }
  } },
  // The cards packed: no hole left beside a short one, none over another, on each page whose cards are of all heights.
  ...[1000, 1366].map((width) => ({ name: `Finances: cards leave no empty space between them at ${width}`, screen: 'finances', mock: { ledger: insightLedger }, run: async (page) => {
    await page.setViewportSize({ width, height: 800 });
    const look = () => page.evaluate(() => {
      const out = [];
      for (const board of [...document.querySelectorAll('#finRoot .fx-board.packed')].filter((b) => b.offsetHeight)) {
        const o = board.getBoundingClientRect(), cards = [...board.children].filter((e) => e.offsetHeight).map((e) => ({ name: e.querySelector('h2')?.textContent || e.textContent.slice(0, 30), r: e.getBoundingClientRect() }));
        let full = 0;
        for (const [i, a] of cards.entries()) {
          full += (a.r.width + 16) * (a.r.height + 16);
          if (a.r.right > o.right + 1) out.push(`${a.name} runs past the edge`);
          for (const b of cards.slice(i + 1)) if (a.r.left < b.r.right - 1 && b.r.left < a.r.right - 1 && a.r.top < b.r.bottom - 1 && b.r.top < a.r.bottom - 1) out.push(`${a.name} is over ${b.name}`);
        }
        const share = full / ((o.width + 16) * o.height);
        if (share < 0.92) out.push(`only ${Math.round(share * 100)}% of the board from ${cards[0]?.name} is cards`);
      }
      return out;
    });
    for (const tab of ['Dashboard', 'Bills & paychecks', 'Paychecks', 'Reports']) {
      await finTab(page, tab, { timeout: 5000 });
      await page.waitForSelector('#finRoot .fx-board.packed', { timeout: 5000 });
      await page.waitForTimeout(300);
      const bad = await look();
      if (bad.length) throw new Error(`${tab}: ${bad.join('; ')}`);
    }
    // A card whose list grows pushes what is under it down, and gives the room back.
    await finTab(page, 'Dashboard', { timeout: 5000 });
    await page.waitForSelector('.fx-dash.packed .fx-latest li', { timeout: 5000 });
    const tall = () => page.evaluate(() => document.querySelector('.fx-dash').offsetHeight);
    const before = await tall();
    await page.evaluate(() => { const d = document.createElement('div'); d.id = 'grown'; d.style.height = '700px'; d.style.flexShrink = 0; document.querySelector('.fx-dash .fx-latest').append(d); });
    await page.waitForTimeout(200);
    const over = (await look()).filter((x) => x.includes(' is over '));
    if (over.length || (await tall()) <= before) throw new Error('a taller card: ' + over.join('; '));
    await page.evaluate(() => document.getElementById('grown').remove());
    await page.waitForTimeout(200);
    if (Math.abs((await tall()) - before) > 150) throw new Error(`it stays ${await tall()} tall, from ${before}`);
  } })),
  // The month just ended, in the first week of the next: its figures, a click from its report, and gone once hidden or
  // once the week is over.
  // All January: the year just ended in place of December, and what stood out in it; each opens its transactions of that year.
  ...[false, true].map((phone) => ({ name: `Finances: the year in review, in January${phone ? ', on a phone' : ''}`, screen: phone ? 'status' : 'finances', ...(phone && { phone: ['companion', 'finances'] }), mock: { finances: { ...finances, today: '2027-01-20' }, ledger: insightLedger }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]', { timeout: 8000 }); }
    if (!phone) await finTab(page, 'Dashboard', { timeout: 5000 });
    const card = page.locator('.fx-yearreview');
    await card.waitFor({ timeout: 5000 });
    const text = (await card.innerText()).replace(/\s+/g, ' ');
    if (!/2026 in review/.test(text) || !/Most spent at · \d+ times/.test(text) || !/Biggest purchase/.test(text) || !/Most expensive month/.test(text) || /December in review/.test(text)) throw new Error(`reads ${text}`);
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await card.screenshot({ path: join(process.env.SMOKE_SHOTS, `yearreview-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) });
    if (phone) return;
    await card.locator('li:has-text("Most spent at") .rowopen').click();
    await page.waitForSelector('.fx-transactions .fx-txchip:has-text("2026")', { timeout: 5000 });
    if (!(await page.inputValue('.fx-txsearch'))) throw new Error('searched for nothing');
  } })),
  // Asked in words: one figure and what it is of, the list narrowed to it; plain words stay a plain search.
  ...[['at 1280', 1280, {}], ['at 1024', 1024, {}], ['on a phone', 390, { screen: 'status', phone: ['companion', 'finances'] }]].map(([where, w, o]) => ({ name: `Finances: asked in plain words ${where}`, screen: 'finances', ...o, mock: { ledger: insightLedger }, run: async (page) => {
    await page.setViewportSize({ width: w, height: w === 1024 ? 720 : 800 });
    if (w === 390) { await page.click('nav button[data-screen="finances"]', { timeout: 8000 }); await page.click('.fx-insights li:has-text("Netflix") .rowopen', { timeout: 8000 }); } else await finTab(page, 'Transactions', { timeout: 5000 });
    const says = async (q) => { await page.fill('.fx-txsearch', q); await page.waitForTimeout(80); return (await page.$('.fx-answer')) ? (await page.locator('.fx-answer').innerText()).replace(/\s+/g, ' ').trim() : ''; };
    for (const [q, want] of [
      ['netflix', /^$/],
      ['How much did I spend at Netflix since August?', /^\$49\.97 at “netflix” since August 3 transactions/],
      ['biggest charge last month', /^\$151\.00 last month T-Mobile|^\$[\d.]+ last month .+, Sep \d+$/],
      ['how often do I go to Corner Bakery', /^\d+ times at “corner bakery” about every \d+ days · \$/],
      ['groceries yesterday', /^None on Groceries yesterday$/],
      ['average eating out', /^\$300\.00 a month on Eating out \$1,315\.00 in all$/],
    ]) { const got = await says(q); if (!want.test(got)) throw new Error(`${q}: ${got}`); }
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `asked-${w}-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) });
  } })),
  ...[false, true].map((phone) => ({ name: `Finances: last month in review, the first week of the next${phone ? ', on a phone' : ''}`, screen: 'finances', ...(phone && { phone: 'companion' }), mock: { finances: { ...finances, today: '2026-10-03' }, ledger: ledgerMonths }, run: async (page) => {
    if (!phone) await finTab(page, 'Dashboard', { timeout: 5000 });
    const card = page.locator('.fx-monthreview');
    await card.waitFor({ timeout: 5000 });
    const text = await card.innerText();
    if (!/September in review/.test(text) || !/Money in/.test(text) || !/Money out/.test(text)) throw new Error(`reads ${text}`);
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await card.screenshot({ path: join(process.env.SMOKE_SHOTS, `monthreview-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')}.png`) }); }
    // Its four figures side by side on the computer, two by two on a phone, none over another.
    const boxes = await card.locator('.fx-stat').evaluateAll((l) => l.map((e) => { const r = document.createRange(); r.selectNodeContents(e.querySelector('.fx-figure')); const b = r.getBoundingClientRect(); return [Math.round(b.top), b.left, b.right]; }));
    if (new Set(boxes.map((b) => b[0])).size !== (phone ? 2 : 1)) throw new Error(`figures at ${JSON.stringify(boxes)}`);
    if (boxes.some((b, i) => i && boxes[i - 1][0] === b[0] && b[1] - boxes[i - 1][2] < 8)) throw new Error(`figures touch: ${JSON.stringify(boxes)}`);
    if (!phone) {
      await card.locator('button:text-is("Report")').click();
      await page.waitForSelector('.fx-reportsum [role=radio][aria-checked=true]:text-is("Last month")', { timeout: 5000 });
      await finTab(page, 'Dashboard', { timeout: 5000 });
    }
    await card.locator('button:text-is("Hide")').click();
    await card.waitFor({ state: 'detached', timeout: 5000 });
  } })),
  // The Dashboard was nine screens of scrolling on a phone, Net worth and Reports over three: each part is three at most.
  ...Object.entries({ Dashboard: ['Today', 'Paycheck', 'Spending', 'Worth'], 'Net worth': ['Over time', 'Loans'], Reports: ['Summary', 'Where it went', 'Flow'] }).map(([where, parts]) => ({ name: `The phone: ${where} is a part at a time, none of it long`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const seen = new Set();
    for (const part of parts) {
      await finTab(page, `${where} › ${part}`);
      await page.waitForTimeout(250);
      const tall = await page.evaluate(() => document.querySelector('main').scrollHeight);
      if (tall > 844 * 3) throw new Error(`${part} is ${tall}px long, over three screens`);
      if (process.env.SMOKE_SHOTS) { await page.setViewportSize({ width: 390, height: tall + 40 }); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/part-${where}-${part}.png` }); await page.setViewportSize({ width: 390, height: 844 }); }
      const cards = await page.evaluate(() => [...document.querySelectorAll('#finRoot .fx-widget > .card-head h2, #finRoot .fx-widget h2')].filter((e) => e.checkVisibility() && !e.closest('.fx-reportsum')).map((e) => e.textContent));
      for (const c of new Set(cards)) { if (seen.has(c) && !/^(Net worth|Since|What's owed)/.test(c)) throw new Error(`${c} is in two parts`); seen.add(c); }
    }
  } })),
  // The owner's picture (Dec 23): pointing at a part of the ring lights it and its row, and the rest fades; and back.
  // The first day, with one account typed in: each page says the one next thing, never figures nothing stands behind.
  { name: 'Finances: with one account and nothing else, no zeros or promises', screen: 'finances', mock: { finances: financesFirst, ledger: { transactions: [] } }, run: async (page) => {
    await page.waitForSelector('#finRoot h2:has-text("Start with three things")', { timeout: 5000 });
    const gone = async (what, sel) => { if (await page.locator(sel).filter({ visible: true }).count()) throw new Error(what); };
    await gone('Safe to spend before a bill is known', '#finRoot .fx-safe');
    await gone('a paycheck picked with none', '#finRoot .fx-legendlabel:text-is("The paycheck picked")');
    await finTab(page, 'Recurring');
    await page.waitForSelector('#finRoot :text("No payments yet")', { timeout: 5000 });
    await gone('filters over no payments', '#finRoot .fx-payments .seg');
    await finTab(page, 'Pay');
    await page.waitForSelector('#finRoot button:text-is("Add a paycheck")', { timeout: 5000 });
    await gone('a countdown to a paycheck nobody typed in', '#finRoot :text("Until the next paycheck")');
    await finTab(page, 'Reports');
    await page.waitForSelector('#finRoot .fx-blank:has-text("Reports start with your first transaction")', { timeout: 5000 });
    await gone('a row of zeros', '#finRoot .fx-stats');
    await finTab(page, 'Net worth');
    await page.waitForSelector('#finRoot .fx-worthchart .fx-seg', { timeout: 5000 });
    await gone('a debt drawn with nothing owed', '#finRoot .fx-worthchart .fx-seg.foot, #finRoot .fx-worthchart .fx-legendlabel:text-is("Owed")');
  } },
  { name: 'Finances: a part of the ring pointed at is lit with its row, the rest faded', screen: 'finances', mock: { ledger: insightLedger }, run: async (page) => {
    await page.waitForSelector('.fx-spentmonth .fx-slice', { timeout: 5000 });
    await page.locator('.fx-spentmonth').scrollIntoViewIfNeeded();
    const now = () => page.evaluate(() => ({ slices: [...document.querySelectorAll('.fx-spentmonth .fx-slice')].map((e) => +getComputedStyle(e).opacity), rows: [...document.querySelectorAll('.fx-spentmonth .fx-spentrows > li')].map((e) => +getComputedStyle(e).opacity), mid: document.querySelector('.fx-spentmonth .fx-donutcenter').textContent }));
    const before = await now();
    if ([...before.slices, ...before.rows].some((o) => o !== 1)) throw new Error('faded with nothing pointed at');
    const lit = async (how) => {
      await page.waitForTimeout(250);
      const at = await now(), row = (await page.locator('.fx-spentmonth .fx-spentrows > li').nth(1).locator('strong').textContent()).trim();
      if (at.slices.map((o) => o === 1).join() !== at.slices.map((_, i) => i === 1).join() || at.rows.map((o) => o === 1).join() !== at.rows.map((_, i) => i === 1).join()) throw new Error(`${how}: slices ${at.slices}, rows ${at.rows}`);
      if (!at.mid.includes(row) || !at.mid.includes('%')) throw new Error(`${how}: the middle says ${at.mid}, not ${row}`);
    };
    const card = await page.locator('.fx-spentmonth').boundingBox();
    await page.locator('.fx-spentmonth .fx-spentrows > li').nth(1).hover();
    await lit('from its row');
    if (process.env.SMOKE_SHOTS) await page.locator('.fx-spentmonth').screenshot({ path: `${process.env.SMOKE_SHOTS}/ring.png` });
    if ((await page.locator('.fx-spentmonth').boundingBox()).height !== card.height) throw new Error('the card changed its size');
    await page.mouse.move(5, 5);
    await page.waitForTimeout(250);
    if (JSON.stringify(await now()) !== JSON.stringify(before)) throw new Error('it stays faded once left');
    // From the ring itself: a point on its second part.
    const on = await page.evaluate(() => { const e = document.querySelectorAll('.fx-spentmonth .fx-slice')[1], r = e.ownerSVGElement.getBoundingClientRect(); for (let a = 0; a < 360; a += 3) { const x = r.left + r.width / 2 + Math.cos(a * Math.PI / 180) * r.width * 56 / 150, y = r.top + r.height / 2 + Math.sin(a * Math.PI / 180) * r.height * 56 / 150; if (document.elementFromPoint(x, y) === e) return [x, y]; } });
    if (!on) throw new Error('the second part cannot be pointed at');
    await page.mouse.move(...on);
    await lit('from the ring');
  } },
  // Safe to spend: one line first on a phone, and over the lead card on the computer; its working says what holds it.
  ...['', 'The phone, '].map((where) => ({ name: `${where}Finances: Safe to spend is one number, and says how it adds up`, screen: 'finances', phone: where ? ['companion', 'finances', 'can-change'] : undefined, mock: {
    finances: { ...finances, plan: { ...finances.plan, cushion: 200 } } }, run: async (page) => {
    if (where) await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#finRoot .fx-safe', { timeout: 5000 });
    const free = Math.round((Math.min(...finances.days.map((d) => d.balance)) - 200) * 100) / 100;
    const got = (await page.textContent('.fx-safe .fx-figure')).trim();
    if (got !== '$' + free.toFixed(2)) throw new Error(`safe to spend ${got}, not ${free}`);
    if (where && !(await page.evaluate(() => document.querySelector('#finRoot .fx-board > .fx-postpay + *')?.matches('.fx-safe')))) throw new Error('it is not right under After payday on the phone');
    await page.click('.fx-safebtn');
    await page.waitForSelector('.fx-working:has-text("Checking’s lowest"):has-text("Your cushion"):has-text("−$200.00")', { timeout: 5000 });
  } })),
  { name: 'Finances: last month is not reviewed after the first week', screen: 'finances', mock: { finances: { ...finances, today: '2026-10-08' }, ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, 'Dashboard', { timeout: 5000 });
    await page.waitForSelector('.fx-board .fx-widget, .fx-dash > *', { timeout: 5000 });
    if (await page.locator('.fx-monthreview').count()) throw new Error('still there on the 8th');
  } },
  // The web page on an iPad or a laptop draws Finances as the desktop app does (the owner, Dec 10: "the finances section is
  // still an older version"): its menu and balances in the sidebar, the computer's top bar, and none of the phone's four
  // tabs. Narrowed to a phone's width (Split View, a phone) it keeps the tabs; widened again, the menu is back.
  { name: 'The web page: Finances on an iPad has the menu, not the phone’s tabs', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    const seen = () => page.evaluate(() => {
      const on = (sel) => !!document.querySelector(sel)?.checkVisibility();
      return { menu: on('#finMenu .finmenu'), balances: on('#finNav .fx-navbalances, #finNav > *'), topbar: on('#finRoot .fx-topbar'), tabs: on('#finRoot .fintabs'), subtabs: on('#finRoot > .seg'), header: on('#finRoot > .row.header') };
    });
    for (const [w, h] of [[1180, 820], [820, 1180]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForSelector('#finMenu .finmenu', { state: 'visible', timeout: 5000 });
      const s = await seen();
      if (!s.menu || !s.balances || !s.topbar) throw new Error(`at ${w}×${h} the desktop layout is missing: ${JSON.stringify(s)}`);
      if (s.tabs || s.subtabs || s.header) throw new Error(`at ${w}×${h} the phone's tabs or header still show: ${JSON.stringify(s)}`);
    }
    // A page picked in the sidebar's menu opens, as on the computer.
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-transactions', { timeout: 5000 });
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#finRoot .fintabs', { state: 'visible', timeout: 5000 });
    const narrow = await seen();
    if (narrow.menu || narrow.topbar) throw new Error('a phone-wide page shows the desktop layout: ' + JSON.stringify(narrow));
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#finMenu .finmenu', { state: 'visible', timeout: 5000 });
    // The sidebar's menu is CSS and shows at once; Finances redraws on the width's change event, a moment later.
    await page.waitForSelector('#finRoot .fintabs', { state: 'hidden', timeout: 5000 }).catch(() => {});
    if ((await seen()).tabs) throw new Error('widened again, the phone’s tabs stayed');
  } },
  // Budgets was in none of the phone's four tabs, so a phone couldn't open it at all.
  { name: 'The web page on a phone: every Finances page is in one dropdown, Budgets too', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const btn = '#finRoot .fintabs .sidedropbtn';
    await page.waitForSelector(`${btn}:has-text("Dashboard")`, { state: 'visible', timeout: 5000 });
    if (await page.locator('#finRoot > .seg, #finRoot .fx-subtabs').count()) throw new Error('the two rows of tabs are still there');
    await page.click(btn);
    const rows = await page.$$eval('#finRoot .fintabs .finmenuitem', (bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return [b.textContent, Math.round(r.top), Math.round(r.height), r.bottom <= innerHeight]; }));
    if (rows.map(([t]) => t).join() !== 'Dashboard,Transactions,Budgets,Recurring,Paychecks,Goals,Accounts,Net worth,Investments,Collection,Reports') throw new Error('the pages: ' + JSON.stringify(rows));
    if (rows.some(([, t, h, seen], i) => h < 44 || !seen || (i && t <= rows[i - 1][1]))) throw new Error('not stacked, too small, or off the screen: ' + JSON.stringify(rows));
    await page.click('#finRoot .fintabs .finmenuitem:has-text("Budgets")');
    await page.waitForSelector(`${btn}:has-text("Budgets")`, { timeout: 5000 });
    if (await page.locator('#finRoot .fintabs .finmenuitem').count()) throw new Error('the list stayed open');
    if (!(await page.locator('#finRoot .finbody .card').count())) throw new Error('Budgets opened empty');
    await finTab(page, 'Dashboard');
    await page.waitForSelector(`${btn}:has-text("Dashboard")`, { timeout: 5000 });
  } },
  // Arranged with holes between the cards: Fill the gaps closes them, and Undo has them as they were.
  { name: 'Finances: Fill the gaps closes the holes in an arranged Dashboard', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-board.arranged.editing .fx-slot[data-card="networth"] .fx-slotmenu', { timeout: 5000 });
    const pick = async (id, what) => { await page.click(`#finRoot .fx-slot[data-card="${id}"] .fx-slotmenu button[aria-haspopup]`); await page.click(`#finRoot .fx-slot[data-card="${id}"] [role=menuitem]:text-is("${what}")`); };
    for (const id of ['now', 'latest']) if (await page.locator(`#finRoot .fx-slot[data-card="${id}"] [role=menuitem]`).count() === 0) await pick(id, 'A third').catch(() => {});
    const empty = () => page.evaluate(() => { const b = document.querySelector('#finRoot .fx-board.arranged'), cards = [...b.querySelectorAll(':scope > .fx-slot')].filter((e) => e.offsetHeight); return Math.round(100 * (1 - cards.reduce((t, e) => t + (e.offsetWidth + 20) * (e.offsetHeight + 20), 0) / ((b.offsetWidth + 20) * (b.offsetHeight + 20)))); });
    const looks = () => page.$$eval('#finRoot .fx-board.arranged > .fx-slot', (l) => JSON.stringify(l.map((e) => [e.dataset.card, e.dataset.width])));
    const had = await empty(), was = await looks();
    const start = Date.now();
    await page.click('#finRoot .fx-arrange button:text-is("Fill the gaps")');
    await page.waitForTimeout(400);
    const now = await empty();
    if (Date.now() - start > 4000) throw new Error(`it took ${Date.now() - start} ms`);
    if (now > had || now > 12) throw new Error(`${had}% empty before, ${now}% after`);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/filled-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`, fullPage: true });
    if (await looks() !== was) {
      await page.click('#finRoot .fx-arrange button:text-is("Undo")');
      if (await looks() !== was) throw new Error('Undo did not put them back');
    }
  } },
  { name: 'Finances: the Dashboard is arranged, kept on this device, and Reset', screen: 'finances', run: async (page) => {
    const ids = () => page.$$eval('#finRoot .fx-board.arranged > .fx-slot', (l) => l.filter((x) => x.querySelector('.card')).map((x) => x.dataset.card));
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-board.arranged.editing .fx-slot[data-card="networth"] .fx-slotmenu', { timeout: 5000 });
    // The bar of small buttons over each card is gone: its menu and its two sides are all it has.
    if (await page.locator('#finRoot .fx-slotbar, #finRoot .fx-handle, #finRoot .fx-widths').count()) throw new Error("the old bar of buttons is still over the cards");
    const pick = async (id, what) => { await page.click(`#finRoot .fx-slot[data-card="${id}"] .fx-slotmenu button[aria-haspopup]`); await page.click(`#finRoot .fx-slot[data-card="${id}"] [role=menuitem]:text-is("${what}")`); };
    const before = await ids();
    await pick('networth', 'Move earlier');
    const moved = await ids();
    if (moved.indexOf('networth') !== before.indexOf('networth') - 1) throw new Error(`Net worth didn't move earlier: ${before.join(' ')} → ${moved.join(' ')}`);
    await page.waitForFunction(() => document.activeElement?.closest('.fx-slot')?.dataset.card === 'networth', null, { timeout: 2000 }); // the keyboard stays with it
    await pick('cashflow', 'Whole row');
    const wide = await page.evaluate(() => { const s = document.querySelector('#finRoot .fx-slot[data-card="cashflow"]'), b = document.querySelector('#finRoot .fx-board.arranged'); return s.dataset.width === 'full' && s.getBoundingClientRect().width > b.getBoundingClientRect().width - 2; });
    if (!wide) throw new Error('Cash flow is not the whole row');
    await pick('spent', 'Hide');
    await page.waitForSelector('#finRoot .fx-hiddencards button:has-text("+ Where the money went")', { timeout: 3000 });
    if ((await ids()).includes('spent')) throw new Error('Where the money went still shows');
    await page.click('#finRoot button:text-is("Done")');
    if (await page.locator('#finRoot .fx-slotmenu, #finRoot .fx-edge, #finRoot .fx-arrange').count()) throw new Error('the arranging controls stayed after Done');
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
  // Spending so far: this month's line over last month's, and how they stand on the same day; hidden, neither tells.
  ...[['on the computer', {}], ['on a phone', { phone: ['companion', 'finances'] }], ['with amounts hidden', { hide: true }]].map(([where, { phone, hide }]) => ({ name: `Finances: spending so far against last month, ${where}`, screen: 'finances', ...(phone ? { phone } : {}),
    mock: { ledger: ledgerMonths, ...(hide ? { finances: { ...finances, plan: { ...finances.plan, hideAmounts: true } } } : {}) }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('#finRoot .fx-parts button:text-is("Spending")', { timeout: 5000 }); }
    const card = page.locator('#finRoot .fx-pace');
    await card.waitFor({ timeout: 5000 });
    const text = (await card.innerText()).replace(/\s+/g, ' ');
    if (hide) {
      if (/less|more|same|\$\d/.test(text) || await card.locator('.beside').count()) throw new Error(`Hidden, it says ${text}`);
      return;
    }
    if (!/\$[\d,]+ (less|more) than by Sep 30/.test(text) || await card.locator('.fx-line.beside').count() !== 1) throw new Error(text);
    if (await card.locator('.fx-line.ahead').count()) throw new Error('A line drawn past today');
    await assertCleanLayout(page);
  } })),
  // The owner, Dec 23: "being able to drag around each window. Easier and more natural feeling resizing."
  { name: 'Finances: arranging, a card is dragged from anywhere on it and a side pulled resizes it, the others making room as it goes', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    const shot = async (name) => { if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}-${name}.png`) }); } };
    const all = () => page.evaluate(() => {
      const b = document.querySelector('#finRoot .fx-board'), o = b.getBoundingClientRect();
      return Object.fromEntries([...b.children].filter((e) => e.offsetHeight && !e.classList.contains('fx-spot')).map((e) => { const r = e.getBoundingClientRect(); return [(e.querySelector(':scope > .card') || e).className, { l: r.left - o.left, t: r.top - o.top, w: r.width, h: r.height }]; }));
    });
    const card = (id) => page.locator(`#finRoot .fx-slot[data-card="${id}"]`);
    const box = async (id) => { const r = await card(id).boundingBox(), b = await page.locator('#finRoot .fx-board').boundingBox(); return { ...r, l: r.x - b.x, t: r.y - b.y }; };
    const settle = () => page.waitForFunction(() => ![...document.querySelectorAll('#finRoot .fx-slot')].some((e) => e.getAnimations().length), null, { timeout: 3000 });
    const overlap = () => page.evaluate(() => {
      const c = [...document.querySelectorAll('#finRoot .fx-board.arranged > .fx-slot')].filter((e) => e.offsetHeight).map((e) => [e.dataset.card, e.getBoundingClientRect()]);
      return c.flatMap(([a, x], i) => c.slice(i + 1).filter(([, y]) => x.left < y.right - 1 && y.left < x.right - 1 && x.top < y.bottom - 1 && y.top < x.bottom - 1).map(([b]) => a + '/' + b));
    });
    const kept = () => page.evaluate(() => localStorage.getItem('homelab.finances.layout'));
    await page.setViewportSize({ width: 1280, height: 1000 });
    await page.waitForSelector('#finRoot .fx-board.packed', { timeout: 5000 });
    // Arranging begins from the board as it stood: nothing hops, and nothing is kept for looking.
    const usual = await all();
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]');
    await page.waitForSelector('#finRoot .fx-slotmenu', { timeout: 5000 });
    await settle();
    const begun = await all();
    for (const [k, a] of Object.entries(usual)) if (!begun[k] || Math.abs(a.l - begun[k].l) > 3 || Math.abs(a.t - begun[k].t) > 3 || Math.abs(a.w - begun[k].w) > 3) throw new Error(`arranging moved ${k}: ${JSON.stringify(a)} → ${JSON.stringify(begun[k])}`);
    if (await kept()) throw new Error('a layout was kept before anything moved');
    await shot('arranging');
    // No card's menu lies over its figure (Safe to spend's amount was under it).
    const under = await page.evaluate(() => { const m = document.querySelector('#finRoot .fx-slot[data-card="safe"] .fx-slotmenu').getBoundingClientRect(), f = document.querySelector('#finRoot .fx-safebtn .fx-figure').getBoundingClientRect(); return f.width < 1 || f.right > m.left; });
    if (under) throw new Error('Safe to spend’s amount is under its card’s menu while arranging');
    // Dragged by its middle over the card beside it: that one moves away while it is still held, and what is held follows the pointer.
    await card('networth').evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const from = await box('networth'), over = await box('latest');
    await page.mouse.move(from.x + 90, from.y + 150);
    await page.mouse.down();
    await page.mouse.move(over.x >= from.x ? over.x + 190 : over.x - 10, Math.max(from.y - 200, 160), { steps: 12 }); // past the side it is on
    await settle();
    const held = await box('networth'), away = await box('latest');
    if (Math.abs(held.x - over.x) > 3) throw new Error(`the card held is at ${held.x}, the pointer took it past the side, ${over.x}`);
    if (Math.abs(away.t - over.t) < 50 && Math.abs(away.l - over.l) < 50) throw new Error('nothing made room while the card was held');
    if (!(await page.locator('#finRoot .fx-spot').isVisible())) throw new Error('where it would land is not shown');
    await shot('arranging, a card held');
    await page.mouse.up();
    await settle();
    const put = await box('networth');
    if (Math.abs(put.l - over.l) > 3 || !(await kept())) throw new Error(`dropped at ${put.l}, not the column it was held over (${over.l}), or not kept`);
    if ((await overlap()).length) throw new Error(`cards overlap: ${await overlap()}`);
    if (await page.locator('#finRoot .fx-spot').isVisible()) throw new Error('the landing place stayed');
    // Escape puts a card held back.
    const first = await all(), layout = await kept();
    await card('comingup').evaluate((e) => e.scrollIntoView({ block: 'start' }));
    const c = await box('comingup');
    await page.mouse.move(c.x + 90, c.y + 200);
    await page.mouse.down();
    await page.mouse.move(c.x + 500, c.y + 260, { steps: 8 });
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await settle();
    if ((await kept()) !== layout || JSON.stringify(await all()) !== JSON.stringify(first)) throw new Error('Escape did not put the card back');
    // A side pulled: it widens under the pointer, and lands on a width.
    await card('comingup').evaluate((e) => e.scrollIntoView({ block: 'start' }));
    const s = await box('comingup');
    // The side with room beside it: at the board's right edge, its left one.
    const wide = (await page.locator('#finRoot .fx-board').boundingBox()).width, last = s.l + s.width > wide - 20;
    const grip = await card('comingup').locator(last ? '.fx-edge.left' : '.fx-edge.right').boundingBox(), at = last ? grip.x + 4 : grip.x + grip.width - 4;
    await page.mouse.move(at, grip.y + 100);
    await page.mouse.down();
    await page.mouse.move(at + (last ? -210 : 210), grip.y + 100, { steps: 10 });
    await settle();
    const live = await box('comingup');
    if (Math.abs(live.width - s.width - 210) > 4) throw new Error(`the side pulled 210px made it ${live.width - s.width} wider`);
    await shot('arranging, a side pulled');
    await page.mouse.up();
    await settle();
    const width = await card('comingup').getAttribute('data-width');
    if (width !== 'half') throw new Error(`pulled from a third by a sixth of the board, it is ${width}`);
    if ((await overlap()).length) throw new Error(`cards overlap after resizing: ${await overlap()}`);
    // Undo and Done stay in view down the page, and Undo takes back one step at a time.
    if (!(await page.evaluate(() => { const r = document.querySelector('#finRoot .fx-arrange').getBoundingClientRect(); return r.top >= -1 && r.bottom < innerHeight; }))) throw new Error('Undo and Done scrolled out of view');
    await page.click('#finRoot button:text-is("Undo")');
    if ((await card('comingup').getAttribute('data-width')) !== 'third') throw new Error('Undo did not take the width back');
    await page.click('#finRoot button:text-is("Undo")');
    if (await kept()) throw new Error('Undo did not take the move back');
    if (!(await page.locator('#finRoot button:text-is("Undo")').isDisabled())) throw new Error('Undo with nothing left to undo');
    // The card's own buttons don't answer while arranging, and do after.
    const see = () => page.locator('#finRoot .fx-latest [aria-label="Open Transactions"]').isVisible();
    if (await see()) throw new Error("a card's own button shows under its menu");
    await page.click('#finRoot button:text-is("Done")');
    if (!(await see())) throw new Error("a card's own button did not come back");
  } },
  // An iPad: a swipe over a card scrolls the page; a card held for a moment lifts.
  { name: 'Finances: arranging by touch, a swipe scrolls and a card held is moved', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 900 });
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]');
    await page.waitForSelector('#finRoot .fx-slotmenu', { timeout: 5000 });
    const kept = () => page.evaluate(() => localStorage.getItem('homelab.finances.layout'));
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true });
    const touch = (type, x, y) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] });
    // Net worth starts level with the card beside it, so there is a place to land straight across.
    const card = page.locator('#finRoot .fx-slot[data-card="networth"]');
    await card.evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const top = () => card.evaluate((e) => e.getBoundingClientRect().top);
    const a = await card.boundingBox(), y0 = await top();
    await touch('touchStart', a.x + 100, a.y + 200);
    for (let i = 1; i <= 8; i++) await touch('touchMove', a.x + 100, a.y + 200 - i * 20);
    await touch('touchEnd');
    await page.waitForTimeout(300);
    if (Math.abs((await top()) - y0) < 40) throw new Error('a swipe over a card did not scroll the page');
    if (await kept()) throw new Error('a swipe moved a card');
    // The swipe's own momentum first: a touch while the page still glides is the page's (on a busy machine it glides past 300ms).
    await page.evaluate(() => new Promise((done) => { const at = () => document.querySelector('#finRoot .fx-slot[data-card="networth"]').getBoundingClientRect().top; let y = at(), still = 0; const t = setInterval(() => { const n = at(); still = n === y ? still + 1 : 0; y = n; if (still >= 6) { clearInterval(t); done(); } }, 50); }));
    await card.evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const b = await card.boundingBox(), y1 = await top();
    // To the other column, whichever it is not in: past the page's side a card does not go.
    const way = b.x > 400 ? -1 : 1;
    await touch('touchStart', b.x + 100, b.y + 200);
    await page.waitForSelector('#finRoot .fx-slot[data-card="networth"].lifted', { timeout: 2000 });
    for (let i = 1; i <= 10; i++) await touch('touchMove', b.x + 100 + way * i * 38, b.y + 200);
    // The last touch is drawn on the next frame: waited for, then measured.
    await page.waitForFunction((x) => Math.abs(document.querySelector('#finRoot .fx-slot[data-card="networth"]').getBoundingClientRect().left - x) <= 4, b.x + way * 380, { timeout: 2000 }).catch(() => {});
    const now = await card.boundingBox();
    if (Math.abs(now.x - (b.x + way * 380)) > 4 || Math.abs((await top()) - y1) > 4) throw new Error(`held and moved 380px across, it went ${now.x - b.x}, and the page scrolled ${(await top()) - y1}`);
    await touch('touchEnd');
    await page.waitForFunction(() => localStorage.getItem('homelab.finances.layout'), null, { timeout: 3000 });
    await page.waitForTimeout(300);
    if (Math.abs((await card.boundingBox()).x - (b.x + way * 384)) > 4) throw new Error('it did not land in the column it was moved to');
  } },
  // The owner's split window (Dec 19): three cards picked a third wide stayed three across at ~570px of page, each name a
  // letter a line. Now a third takes half the row in a middling window and the whole row in a narrow one.
  { name: 'Finances: cards picked a third wide go two across, then one, as the window narrows; no name a letter a line', screen: 'finances', run: async (page) => {
    // Kept before the page loads: a reload of a file:// page can start with empty storage on a busy machine.
    await page.addInitScript(() => localStorage.setItem('homelab.finances.layout', JSON.stringify({ order: ['now', 'networth', 'latest', 'cashflow'], hidden: [], widths: { networth: 'third', latest: 'third', cashflow: 'third' } })));
    await page.reload();
    for (const [w, across] of [[1440, 3], [1024, 2], [780, 1]]) {
      await page.setViewportSize({ width: w, height: 800 });
      await page.waitForSelector('#finRoot .fx-board.arranged .fx-slot[data-card="cashflow"] .card', { timeout: 5000 });
      await page.waitForTimeout(300);
      const seen = await page.evaluate(() => {
        const top = (id) => Math.round(document.querySelector(`#finRoot .fx-slot[data-card="${id}"]`).getBoundingClientRect().top);
        const row = ['networth', 'latest', 'cashflow'].filter((id) => top(id) === top('networth')).length;
        // A word broken a letter a line: a run of text taller than three lines in a box narrower than three letters.
        const crushed = [...document.querySelectorAll('#finRoot .fx-slot *')].filter((e) => e.checkVisibility() && [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim().length > 3)).filter((e) => {
          const r = e.getBoundingClientRect(), line = parseFloat(getComputedStyle(e).lineHeight) || 18;
          return r.width < 3 * parseFloat(getComputedStyle(e).fontSize) && r.height > 3 * line;
        }).map((e) => e.textContent.trim().slice(0, 20));
        return { row, crushed };
      });
      if (seen.row !== across) throw new Error(`at ${w}px ${seen.row} of the three cards share a row, not ${across}`);
      if (seen.crushed.length) throw new Error(`at ${w}px a name broken a letter a line: ${seen.crushed.join(', ')}`);
    }
  } },
  { name: 'The phone: the Dashboard has no Arrange, and stacks as before', screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.waitForSelector('#finances.active .fx-board .fx-widget', { timeout: 5000 });
    if (await page.locator('#finRoot button[aria-label="Arrange the Dashboard"], #finRoot .fx-board.arranged').count()) throw new Error('the phone offers Arrange');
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
    await page.waitForSelector('#finances.active .fx-safe .fx-figure', { timeout: 5000 });
    if (!(await page.textContent('#finances .lead')).includes('view only')) throw new Error('the heading does not say view only');
    for (const view of ['Dashboard', 'Dashboard › Paycheck', 'Dashboard › Spending', 'Dashboard › Worth', 'Budgets', 'Recurring', 'Pay', 'Net worth', 'Net worth › Loans', 'Reports', 'Reports › Flow']) {
      await finTab(page, view);
      await page.waitForTimeout(150);
      // What only looks may stay: an account's row on Net worth (it opens the account's page, which only looks: its own case),
      // the views and ranges, the pay period's ‹ › and Today, Renewing soon's, Budgets to watch's, and Goals' See all, Coming up's Calendar, a paycheck's column, the forecast's (each draws an account or opens a paycheck to read), Show all, Open Net worth, the calculator (it saves nothing), Export (which saves a copy and changes nothing), checking's two figures (each shows how it adds up), a holding on Investments (it opens its worth at each read), and what opens Transactions on what is behind it (Latest transactions' See all, a category of Spent this month, a month of Cash flow's six, a budget), a card's title that opens what it sums up, the look back's account and how far back, and the order Recurring's payments are listed in.
      const found = await page.evaluate(() => [...document.querySelectorAll('#finances button, #finances select, #finances input')].filter((e) => e.checkVisibility() && !e.closest('.fx-postpay .fx-period, .fx-postpay [aria-pressed], .calcopen, .seg, .fintabs, .fx-reportsum select, .fx-safe, .fx-showrest, .fx-forecast table, .fx-forecast [aria-label$=" paychecks"], .finpost thead, .fx-clearfig, .fx-moneyflow, .fx-paycheck .fx-actions, #finPeriod, .fx-renewing .fx-actions, .fx-budgets .fx-actions, .fx-comingup .fx-actions, .fx-goals .fx-actions, .fx-more, .fx-export, .fx-holdings, .fx-latest .fx-actions, .fx-spentrows, .fx-monthbars, .fx-budgets .fx-rows, .fx-paytotal, .fx-ownlist .rowopen, .fx-owelist .rowopen, .fx-titleopen, .fx-trend .fx-actions') && !/, (show|hide) its accounts$/.test(e.getAttribute('aria-label') || e.textContent) && !e.matches('button[aria-label^="Open "]') && e.textContent !== 'Export CSV').map((e) => e.textContent.trim() || e.getAttribute('aria-label') || e.tagName));
      if (found.length) throw new Error(`${view}: ${found.join(', ')}`);
    }
    await finTab(page, 'Net worth');
    // Net worth's change shows on a phone that may not make changes (.change once hid it).
    if (!(await page.isVisible('.fx-worthchart .fx-stat .fx-badge'))) throw new Error('the net worth change is hidden');
  } },
  ...[[390, 844], [320, 568]].map(([w, h]) => ({ name: `The phone, ${w}px: every Finances view fits, nothing slides sideways`, screen: 'finances', phone: ['companion', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#finances.active .fx-safe .fx-figure', { timeout: 5000 });
    for (const view of ['Dashboard', 'Dashboard › Paycheck', 'Dashboard › Spending', 'Dashboard › Worth', 'Budgets', 'Recurring', 'Pay', 'Net worth', 'Net worth › Loans', 'Reports', 'Reports › Flow']) {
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
          if (e.checkVisibility() && r.width && r.right > right + 1 && !e.closest('.seg, .fx-acctrow')) out.push(`${(e.textContent || '').trim().slice(0, 30)} ends at ${Math.round(r.right)}px`);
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
  { name: 'Finances: N types an n while in a box, and adds nothing', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('#finRoot input[placeholder^="Search"]');
    await page.keyboard.press('n');
    await page.waitForTimeout(300);
    if (await page.locator('#finSheet:not([hidden])').count()) throw new Error('N opened Add a transaction while typing');
    if ((await page.inputValue('#finRoot input[placeholder^="Search"]')) !== 'n') throw new Error('the n was not typed');
  } },
  // Finances takes the sidebar over (docs/Redesign.md, The computer's sidebar): the homelab's five screens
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
    const view = '#finRoot .fx-topbar .fx-billview [role=radio]';
    await page.click(`${view}:text-is("Paychecks")`, { timeout: 5000 });
    await page.waitForSelector(`${view}[aria-checked="true"]:text-is("Paychecks")`, { timeout: 5000 });
    if ((await current()) !== 'Bills & paychecks') throw new Error(`Paychecks picked, the menu marks ${await current()}`);
    // Back goes to the page before, and the menu follows.
    await page.keyboard.press((await page.evaluate(() => /Mac/.test(navigator.platform))) ? 'Meta+BracketLeft' : 'Alt+ArrowLeft');
    await page.waitForFunction(() => document.querySelector('#finRoot .fx-topbar .fx-billview [aria-checked="true"]')?.textContent.trim() === 'List', null, { timeout: 5000 });
    // Another screen: the homelab's sidebar, without the bank balances or Finances' menu.
    await page.click('nav > button[data-screen="status"]');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (await page.isVisible('#finNav') || await page.isVisible('#finMenu')) throw new Error("Status's sidebar shows Finances' menu or the balances");
    if (!(await page.isVisible('nav > button[data-screen="settings"]'))) throw new Error('Settings left the sidebar off Finances');
  } },
  // A menu opens whole, in sight and on top (Finances' ▾ ran behind the sidebar): every item of the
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
    await finPart(page, 'Paycheck');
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
    // The lead card follows the bar: checking on the period's last day, after its bills.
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
  // Jordan's paycheck on Oct 26 ($2,400) and Shell on the 28th ($48.20); Lumora Pro and Trader Joe's on Alex's Oct 23.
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
    await page.waitForSelector('.fx-past li:has-text("Lumora Pro")', { timeout: 5000 });
    if (!(await sum('Went out')).startsWith('$263')) throw new Error(`went out: ${await sum('Went out')}`);
    // Today: the plan's again.
    await page.click('#finPeriod button:text-is("Today")');
    await page.waitForSelector('.fx-lead', { timeout: 5000 });
    await page.waitForSelector('.fx-latest', { timeout: 5000 });
    // Paychecks' Forecast reads the plan's periods only: a pick before now leaves it on now.
    await page.click('#finPeriod button[aria-label="The pay period before"]');
    await finTab(page, 'Pay');
    await page.waitForSelector('.fx-foretable thead button[aria-pressed=true]:has-text("Now")', { timeout: 5000 });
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
    // Across its card, not in a strip down its middle: its three amounts side by side, its list from edge to edge.
    const across = async () => page.$eval('.fx-planned', (card) => {
      const box = (e) => e.getBoundingClientRect(), c = box(card), rows = box(card.querySelector('.fx-rows')), sums = [...card.querySelectorAll('.fx-pastsums > *')].map(box);
      return { list: rows.width / c.width, lines: new Set(sums.map((r) => Math.round(r.top))).size, sums: sums.length, title: box(card.querySelector('h2')).left - c.left };
    });
    for (const [w, h] of [[1280, 800], [1210, 834], [1024, 720]]) {
      await page.setViewportSize({ width: w, height: h });
      const a = await across();
      if (a.list < 0.9 || a.lines !== 1 || a.sums !== 3 || a.title > 40) throw new Error(`Still to come at ${w}: ${JSON.stringify(a)}`);
      await assertCleanLayout(page);
    }
    await page.setViewportSize({ width: 1280, height: 800 });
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
  // Imported rows take what they are plainly for: a known company's category, a planned payment's, a payroll deposit a
  // Paycheck; paying the household's own card, and money in from its own savings account, are moves, not spending; a Zelle
  // payment to someone is left for the household to pick. The preview says each before it comes in.
  // Finances' menu in the sidebar: one line each, and none opens more lines under it, so nothing slides as you go through it
  // (the owner, Dec 24). Bills & paychecks' three pages are in its top bar, List | Calendar | Paychecks; it opens again on
  // the one it was left on, and a way into one (a Dashboard card) picks it.
  { name: "Finances: its menu in the sidebar, Bills & paychecks' pages in its top bar", screen: 'finances', run: async (page) => {
    const top = () => page.$$eval('#finMenu button', (bs) => bs.map((b) => b.textContent.trim() + (b.getAttribute('aria-current') === 'page' ? '*' : '')).join('|'));
    const all = 'Dashboard|Transactions|Budgets|Bills & paychecks|Goals|Accounts|Net worth|Investments|Collection|Reports';
    if ((await top()) !== all.replace('Dashboard', 'Dashboard*')) throw new Error(`the menu: ${await top()}`);
    if (await page.locator('#finRoot .fx-billview').count()) throw new Error("Bills & paychecks' pages show on the Dashboard");
    const views = () => page.$$eval('#finRoot .fx-billview [role=radio]', (bs) => bs.map((b) => `${b.textContent.trim()}${b.getAttribute('aria-checked') === 'true' ? '*' : ''}`).join('|'));
    const on = async (want, where) => {
      if ((await views()) !== want) throw new Error(`${where}: ${await views()}`);
      if ((await top()) !== all.replace('Bills & paychecks', 'Bills & paychecks*')) throw new Error(`${where}, the menu: ${await top()}`);
    };
    await finTab(page, 'Paychecks');
    await on('List|Calendar|Paychecks*', 'on Paychecks');
    await finTab(page, 'Calendar');
    await page.waitForSelector('#finRoot .fx-calendar, #finRoot .fx-days, #finRoot .fx-dayone', { timeout: 5000 });
    await on('List|Calendar*|Paychecks', 'on the calendar');
    await page.click('#finRoot .fx-billview [role=radio]:text-is("List")');
    await page.waitForSelector('#finRoot .fx-payments', { timeout: 5000 });
    await finTab(page, 'Paychecks');
    await finTab(page, 'Reports');
    if (await page.locator('#finRoot .fx-billview').count()) throw new Error("Bills & paychecks' pages show on Reports");
    // It opens again on the page it was left on.
    await page.click('#finMenu .finmenu > li > button:has(span:text-is("Bills & paychecks"))');
    await on('List|Calendar|Paychecks*', 'opened again');
    // From the Dashboard, a card that opens Recurring picks List.
    await finTab(page, 'Dashboard');
    await page.click('.fx-flow button[aria-label^="Open Recurring"]', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-billview [aria-checked="true"]:text-is("List")', { timeout: 5000 });
    await on('List*|Calendar|Paychecks', 'from the Dashboard');
  } },
  // From page to page the title, Add, the eye, the menu's lines and the first card stand still (the owner, Dec 24). Too
  // narrow for one row, the period and the views go under the title, which still doesn't move.
  ...[['a Mac window', undefined, 1280, 800, true], ['a small window', undefined, 1024, 720, false], ['an iPad', ['companion', 'finances', 'can-change'], 1194, 834, true], ['an iPad held upright', ['companion', 'finances', 'can-change'], 834, 1194, false]].map(([where, phone, w, h, body]) => ({
    name: `Finances: nothing moves from page to page, on ${where}`, screen: 'finances', ...(phone ? { phone } : {}), run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForSelector('#finPeriod', { timeout: 5000 });
      const at = () => page.evaluate((body) => {
        const y = (e) => Math.round(e.getBoundingClientRect().top), q = (s) => document.querySelector(s);
        const over = q('#finRoot .fx-topbar'), eye = q('#finances button[aria-label="Hide amounts"]').getBoundingClientRect();
        return JSON.stringify({ title: y(q('#finRoot .fx-topbar h1')), add: y(q('#finRoot .fx-addsplit')), eye: Math.round(eye.left), menu: [...document.querySelectorAll('#finMenu button')].map(y), ...(body ? { body: y(q('#finRoot .finbody')) } : {}), wide: over.scrollWidth > over.clientWidth + 1 });
      }, body);
      const first = await at();
      if (JSON.parse(first).wide) throw new Error('the top bar is wider than the page');
      const same = async (page2) => { await page.waitForTimeout(60); const now = await at(); if (now !== first) throw new Error(`${page2}: ${now}, the Dashboard ${first}`); };
      await page.click('#finPeriod .seg button:text-is("Month")'); await same('the Dashboard by month');
      await page.click('#finPeriod button[aria-label="The month after"]'); await same('the month after');
      await page.click('#finPeriod .seg button:text-is("Paycheck")');
      for (const name of ['Transactions', 'Budgets', 'Recurring', 'Calendar', 'Paychecks', 'Goals', 'Accounts', 'Net worth', 'Investments', 'Collection', 'Reports', 'Dashboard']) { await finTab(page, name); await same(name); }
      await assertCleanLayout(page);
    } })),
  // A balance a week old says so where it is, with Update beside it, and nothing over the page: each cash account and card on
  // Accounts, and checking beside the paycheck. Never an investment or a home. Update asks for that one and moves only its day.
  ...[['on the computer', undefined], ['on a phone', ['companion', 'finances']]].map(([where, phone]) => ({ name: `Finances: a balance a week old has its own Update, and no banner, ${where}`, screen: 'finances', ...(phone ? { phone } : {}),
    mock: { finances: { ...finances, typed: '2026-10-21', plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (['chk', 'brk', 'home'].includes(a.id) ? { ...a, updated: '2026-10-21' } : a)) } } }, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-again > button', { timeout: 5000 });
    if (await page.locator('#finances .lead.warn, #finances .fx-stale, #finances :text("bring them up to date")').count()) throw new Error('the banner is still there');
    const which = await page.$$eval('#finRoot .fx-again > button', (bs) => bs.map((b) => b.getAttribute('aria-label')).join());
    if (which !== 'Update Chase Checking') throw new Error('Update on: ' + which);
    await page.click('#finRoot .fx-again > button');
    await page.waitForSelector('#finSheet h2:text-is("Update Chase Checking")', { timeout: 5000 });
    if ((await page.locator('#finSheet .balancelist li').count()) !== 1) throw new Error('it asks for other accounts too');
    await page.fill('#bal-chk', '2600');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const plan = await page.evaluate(() => window.__MOCK.financesSaved.at(-1)), of = (id) => plan.accounts.find((a) => a.id === id);
    if (of('chk').balance !== 2600 || of('chk').updated === '2026-10-21') throw new Error('checking not kept');
    if (of('brk').updated !== '2026-10-21' || of('sav').updated !== finances.plan.accounts.find((a) => a.id === 'sav').updated) throw new Error("another account's day moved");
  } })),
  { name: 'Finances: checking a week old is updated from beside the paycheck', screen: 'finances', mock: { finances: { ...finances, typed: '2026-10-21', plan: { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'chk' ? { ...a, updated: '2026-10-21' } : a)) } } }, run: async (page) => {
    await finTab(page, 'Paychecks', { timeout: 5000 });
    await page.click('#finRoot .fx-paycheck button:text-is("Update checking")', { timeout: 5000 });
    await page.waitForSelector('#finSheet h2:text-is("Update Chase Checking")', { timeout: 5000 });
  } },
  { name: 'Finances: a checking balance typed in today asks for nothing', screen: 'finances', run: async (page) => {
    await finTab(page, 'Paychecks', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-paycheck', { timeout: 5000 });
    if (await page.locator('#finRoot .fx-updatechk, #finRoot .fx-again').count()) throw new Error('Update asked for with nothing old');
  } },
  { name: 'Finances: a file that cannot be read says why, and nothing can be added over it', screen: 'finances', mock: { financesError: 'unexpected end of JSON input' }, run: async (page) => {
    await page.waitForSelector('#finRoot .empty:has-text("unexpected end of JSON input")', { timeout: 5000 });
    if (!(await page.isDisabled('#finRoot .toolbar button'))) throw new Error('Add is offered over a file that could not be read');
    await page.click('#finRoot .empty button:text-is("Try again")');
  } },
  // No card alone with half its row empty: the Dashboard's Net worth the whole row; at two columns (1280px) What you own and What you owe side by side and By tag
  // the whole row; at three (1500px), the day picked and the month in all one above the other beside the calendar.
  { name: 'Finances: no card sits alone with half its row empty', screen: 'finances', run: async (page) => {
    const box = (sel) => page.$eval(sel, (e) => { const r = e.getBoundingClientRect(); return { x: Math.round(r.left), y: Math.round(r.top), w: Math.round(r.width) }; });
    const row = async (sel) => page.$eval(sel, (e) => { const b = e.parentElement.getBoundingClientRect(), r = e.getBoundingClientRect(); return Math.round(r.right - r.left) / Math.round(b.width); });
    // The Dashboard's grid: Latest transactions beside the lead card, on its row; Net worth comes right under it.
    await page.waitForSelector('.fx-worthmini', { timeout: 5000 });
    const lead = await box('.fx-lead'), latest = await box('.fx-latest'), worth = await box('.fx-worthmini');
    if (latest.y !== lead.y || latest.x <= lead.x + lead.w - 1) throw new Error(`lead ${JSON.stringify(lead)}, latest ${JSON.stringify(latest)}`);
    // Packed, a card goes in whichever column leaves no hole: Net worth right under those two, in any of them.
    const low = await page.$eval('.fx-lead', (e) => Math.round(e.getBoundingClientRect().bottom));
    if (worth.y < low || worth.y - low > 60) throw new Error(`lead ${JSON.stringify(lead)}, net worth ${JSON.stringify(worth)}`);
    await finTab(page, 'Net worth', { timeout: 5000 });
    if ((await row('.fx-moved')) < 0.99) throw new Error('What moved it leaves a hole beside it');
    await finTab(page, 'Reports');
    await page.waitForSelector('.fx-bytag', { timeout: 5000 });
    if ((await row('.fx-bytag')) < 0.99) throw new Error('By tag takes half its row');
    await page.setViewportSize({ width: 1500, height: 900 });
    await finTab(page, 'Calendar');
    await page.waitForSelector('.fx-monthone', { timeout: 5000 });
    const cal = await box('.fx-calendar'), day = await box('.fx-dayone'), month = await box('.fx-monthone');
    if (day.x !== month.x || month.y <= day.y || day.x <= cal.x + cal.w - 1) throw new Error(`calendar ${JSON.stringify(cal)}, day ${JSON.stringify(day)}, month ${JSON.stringify(month)}`);
  } },
  // This month's money out against last month's to the same day (Sep 30: Chipotle and Costco, the return being money in);
  // with no last month in the ledger, nothing is said.
  // Worth a look: a price that went up first, then a charge well over its usual, then a category past its usual month;
  // each opens its transactions. With a ledger too new to say what is usual, none.
  { name: 'Finances: Worth a look lists a price rise, a charge over its usual, and a category past its month', screen: 'finances', mock: { ledger: insightLedger }, run: async (page) => {
    await page.waitForSelector('.fx-insights li', { timeout: 5000 });
    const rows = await page.$$eval('.fx-insights li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    const want = [/Netflix.*Up from \$15\.99.*\$17\.99/, /T-Mobile.*Usually \$98\.00.*\$165\.00/, /Food.*This month so far · usually \$450\.00.*\$564\.85/];
    if (rows.length !== 3 || want.some((w, i) => !w.test(rows[i]))) throw new Error(`listed ${JSON.stringify(rows)}`);
    if (rows.some((r) => r.startsWith('Subscriptions') || r.startsWith('Utilities'))) throw new Error('a category its charge alone put over is listed too');
    await page.click('.fx-insights li:has-text("Netflix") .rowopen');
    await page.waitForSelector('.fx-transactions', { timeout: 5000 });
    if ((await page.inputValue('.fx-transactions .fx-txsearch')) !== 'Netflix') throw new Error(`searched for ${await page.inputValue('.fx-transactions .fx-txsearch')}`);
  } },
  // The same shop, account and sum a day apart is listed first, as a question.
  { name: 'Finances: Worth a look asks about a charge that came twice', screen: 'finances', mock: { ledger: { ...insightLedger, transactions: [...insightLedger.transactions, ...['28', '29'].map((d) => ({ id: 'two' + d, date: '2026-10-' + d, account: 'chk', amount: -48.2, payee: 'Kroger', category: 'Groceries' }))] } }, run: async (page) => {
    await page.waitForSelector('.fx-insights li', { timeout: 5000 });
    const row = (await page.textContent('.fx-insights li')).replace(/\s+/g, ' ').trim();
    if (!/Kroger.*Charged twice\? · Oct 29.*\$48\.20/.test(row)) throw new Error('first: ' + row);
  } },
  // A payee searched, or a category or tag picked, by month: a bar picks its month and keeps the search; again lets it go.
  ...[['on the Mac', {}], ['on a phone', { screen: 'status', phone: ['companion', 'finances'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Finances: one payee by month ${where}`, screen: 'finances', ...o, mock: { ledger: insightLedger }, run: async (page) => {
      if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="finances"]', { timeout: 8000 }); }
      await page.click('.fx-insights li:has-text("Netflix") .rowopen', { timeout: 8000 });
      const bars = '.fx-txmonths button';
      await page.waitForSelector(bars, { state: 'visible', timeout: 5000 });
      const says = await page.$$eval(bars, (bs) => bs.map((b) => b.getAttribute('aria-label')));
      if (JSON.stringify(says) !== JSON.stringify(['July 2026: $15.99', 'August 2026: $15.99', 'September 2026: $15.99', 'October 2026: $17.99'])) throw new Error(JSON.stringify(says));
      if ((await page.textContent('.fx-txusual')).replace(/\s+/g, ' ') !== '$16a month') throw new Error('a month: ' + (await page.textContent('.fx-txusual')));
      const count = () => page.$eval('.fx-txsummary strong', (e) => e.textContent);
      await page.click(bars + ':nth-of-type(2)');
      await page.waitForSelector(bars + '[aria-pressed="true"]');
      if ((await count()) !== '1' || (await page.$$(bars)).length !== 4) throw new Error('August alone: ' + (await count()));
      await page.locator('.fx-txmonths').scrollIntoViewIfNeeded();
      if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)) throw new Error('the page scrolls sideways');
      await page.click(bars + ':nth-of-type(2)');
      await page.waitForFunction(() => document.querySelector('.fx-txsummary strong').textContent === '4');
      await page.locator('.fx-txmonths').scrollIntoViewIfNeeded();
    } })),
  { name: 'Finances: no Worth a look while the ledger is too new to know what is usual', screen: 'finances', run: async (page) => {
    await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.$('.fx-insights')) throw new Error('Worth a look shows with a week of transactions');
  } },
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
    await page.waitForSelector('#finRoot .fx-worthchart', { timeout: 5000 });
    // Nothing owed: no card about loans, and nothing said of it.
    if (await page.locator('#finRoot :text("Nothing owed"), #finRoot .fx-loans').count()) throw new Error('Net worth talks of loans there are none of');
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
  // The owner, Dec 23: "Most screens should have this customizability if possible and feasible."
  ...[['Reports', 'finances.reports', 'flow', 'fx-reportsum'], ['Net worth', 'finances.worth', 'moved', 'fx-worthchart'], ['Budgets', 'finances.budgets', 'budgets', 'month'], ['Goals', 'finances.goals', 'fire', 'goals'], ['Paychecks', 'finances.pay.forecast', 'forecast', 'addup']].map(([name, key, second, first]) => (
  { name: `Finances: ${name} is arranged as the Dashboard is, and only that page`, screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await finTab(page, name);
    const ids = () => page.$$eval('#finRoot .fx-board.arranged > .fx-slot', (l) => l.filter((x) => x.querySelector('.card')).map((x) => x.dataset.card));
    await page.click('#finRoot button[aria-label="Arrange this page"]', { timeout: 5000 });
    await page.waitForSelector(`#finRoot .fx-slot[data-card="${second}"] .fx-slotmenu`, { timeout: 5000 });
    const was = await ids();
    if (was[0] !== first || was[1] !== second) throw new Error(`it didn't start as it stood: ${was.join(' ')}`);
    await assertCleanLayout(page);
    // Dragged by its top to over the first; a window tall enough for both.
    await page.setViewportSize({ width: 1280, height: 2000 }); await page.waitForTimeout(200);
    const from = await page.locator(`#finRoot .fx-slot[data-card="${second}"]`).boundingBox(), to = await page.locator(`#finRoot .fx-slot[data-card="${first}"]`).boundingBox();
    await page.mouse.move(from.x + 200, from.y + 30); await page.mouse.down();
    await page.mouse.move(from.x + 200, from.y - 10, { steps: 4 }); await page.mouse.move(to.x + 200, to.y + 4, { steps: 10 }); await page.waitForTimeout(200); await page.mouse.up();
    await page.waitForFunction(([k, id]) => JSON.parse(localStorage.getItem(`homelab.${k}.layout`) || '{}').order?.[0] === id, [key, second], { timeout: 3000 }).catch(async () => { throw new Error('dragged up, it stayed: ' + (await page.evaluate((k) => localStorage.getItem(`homelab.${k}.layout`), key))); });
    const kept = await page.evaluate((k) => [JSON.parse(localStorage.getItem(`homelab.${k}.layout`))?.order?.[0], Object.keys(localStorage).filter((x) => /^homelab\..*layout$/.test(x)).length], key);
    if (kept[0] !== second || kept[1] !== 1) throw new Error(`kept: ${kept.join(', ')}`);
    await page.click('#finRoot button:text-is("Done")');
    if (await page.locator('#finRoot .fx-slotmenu, #finRoot .fx-edge, #finRoot .fx-arrange').count()) throw new Error('the arranging controls stayed after Done');
    await finTab(page, 'Dashboard');
    if (await page.locator('#finRoot .fx-board.arranged').count()) throw new Error("the Dashboard took this page's layout");
    await finTab(page, name);
    await page.waitForSelector('#finRoot .fx-board.arranged', { timeout: 5000 });
    await page.click('#finRoot button[aria-label="Arrange this page"]');
    await page.click('#finRoot button:text-is("Reset to the usual")');
    await page.click('#finRoot button:text-is("Done")');
    await page.waitForSelector('#finRoot .fx-board:not(.arranged) .fx-widget', { timeout: 3000 });
  } })),
  // The amounts kept a wide column of their own, so "Monthly on the 3rd" broke with room beside it.
  { name: 'Recurring on the smallest phone: a payment is two lines', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 320, height: 568 });
    await finTab(page, 'Recurring');
    const row = page.locator('#finRoot li.opens:has-text("Netflix"):visible').first();
    await row.waitFor({ timeout: 5000 });
    const tall = (await row.boundingBox()).height;
    if (tall > 64) throw new Error(`Netflix is ${tall}px tall`);
    await assertCleanLayout(page);
  } },
  { name: 'Finances on the smallest phone, and on its side: figures never run into each other', screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    for (const tab of ['Investments', 'Net worth', 'Budgets']) {
      await finTab(page, tab);
      await page.setViewportSize({ width: 320, height: 568 });
      await page.waitForSelector('#finRoot :is(.fx-stat.lg, .fx-holdings, .fx-keep)', { timeout: 5000 });
      await assertCleanLayout(page);
      const over = await page.$$eval('#finRoot .fx-stat.lg .fx-statmain:has(.fx-aside)', (l) => l.filter((m) => {
        const range = document.createRange(); range.selectNodeContents(m.querySelector('.fx-figure'));
        const a = range.getBoundingClientRect(), b = m.querySelector('.fx-aside').getBoundingClientRect();
        return a.right > b.left && a.bottom > b.top + 1 && a.top < b.bottom - 1;
      }).length);
      if (over) throw new Error(tab + ': the figure runs into its change');
      await page.setViewportSize({ width: 390, height: 844 });
    }
    await finTab(page, 'Budgets');
    await page.setViewportSize({ width: 844, height: 390 });
    const tops = await page.$$eval('.fx-txsum .card-figurevalue', (l) => l.map((e) => Math.round(e.getBoundingClientRect().top)));
    if (tops.length !== 3 || new Set(tops).size !== 1) throw new Error(`the month's figures at ${tops.join(', ')}`);
  } },
  { name: 'Finances in a narrow window: what rolled over in a budget is said whole', ...budgetsOpen(), run: async (page) => {
    await budgetsOpen().go(page);
    await page.setViewportSize({ width: 720, height: 640 });
    await page.waitForSelector('.fx-budgetcols .fx-keep:has-text("rolled over")', { timeout: 5000 });
    await assertCleanLayout(page);
  } },
  { name: 'Finances in a narrow window: budgets keep their names, and the month its three figures side by side', screen: 'finances', mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 720, height: 640 });
    const seg = await page.$$eval('#finPeriod .seg button', (l) => l.map((e) => e.getBoundingClientRect().top));
    if (new Set(seg).size !== 1) throw new Error('Paycheck and Month are on two lines');
    await finTab(page, 'Budgets');
    const tops = await page.$$eval('.fx-txsum .card-figurevalue', (l) => l.map((e) => Math.round(e.getBoundingClientRect().top)));
    if (tops.length !== 3 || new Set(tops).size !== 1) throw new Error(`the month's figures at ${tops.join(', ')}`);
    await assertCleanLayout(page);
  } },
  // An open folding phone (669 x 867): no card on Today is left tall and mostly empty beside a longer one, and no part
  // ends on a lone half-width card.
  { name: 'The phone: the Dashboard fills an open folding phone', screen: 'finances', phone: ['companion', 'finances'], mock: { ledger: ledgerMonths }, run: async (page) => {
    await page.setViewportSize({ width: 669, height: 867 });
    for (const part of ['Today', 'Spending']) {
      await page.click(`#finRoot .fx-payviews button:text-is("${part}")`, { timeout: 5000 });
      await page.waitForSelector(part === 'Today' ? '#finRoot .fx-comingup' : '#finRoot .fx-spend', { timeout: 5000 });
      const bad = await page.$eval('#finRoot .fx-board', (board) => {
        const w = board.getBoundingClientRect(), cards = [...board.children].filter((c) => c.getClientRects().length);
        const box = (c) => c.getBoundingClientRect(), named = (c) => c.querySelector('h2, h3')?.textContent;
        const last = cards.at(-1), lone = cards.filter((c) => Math.abs(box(c).top - box(last).top) < 2).length === 1 && box(last).width < w.width * 0.9;
        const empty = cards.filter((c) => { const end = Math.max(...[...c.children].map((x) => box(x).bottom)); return box(c).bottom - end > 120; });
        return [lone && `${named(last)} is alone in half the width`, ...empty.map((c) => `${named(c)} is mostly empty`)].filter(Boolean);
      });
      if (bad.length) throw new Error(`${part}: ${bad.join('; ')}`);
    }
  } },
];
