// Finances' smokes: amounts hidden. Covering them moves nothing: every card, row and line stays where it was and the size it
// was, on every page, and no figure is left to read.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { finances, ledgerMonths } from '../fixtures/finances.mjs';
import { finTab } from '../fixtures/steps-finances.mjs';
import { kept, said } from './finances-trust.mjs';

const mock = { ledger: ledgerMonths, finances: { ...finances, plan: { ...finances.plan, said, accounts: finances.plan.accounts.map((a) => (a.id === finances.checking ? { ...a, history: kept } : a)) } } };

const pages = ['Dashboard', 'Transactions', 'Accounts', 'Net worth', 'Recurring', 'Calendar', 'Pay › Forecast', 'Pay › Income', 'Pay › More', 'Goals', 'Budgets', 'Reports', 'Investments'];
const phonePages = ['Dashboard', 'Dashboard › Paycheck', 'Dashboard › Spending', 'Dashboard › Worth', 'Transactions', 'Accounts', 'Net worth', 'Recurring', 'Pay › Forecast', 'Pay › Paycheck', 'Pay › Income', 'Pay › More', 'Goals', 'Budgets', 'Reports', 'Investments'];

/** Where each card, row and line is, and what runs past its box. */
const places = () => {
  const root = document.querySelector('#finRoot'), seen = {}, at = {}, over = {};
  const top = root.getBoundingClientRect().top;
  for (const e of root.querySelectorAll('.card, .fx-widget, section, li, tr, p, h2, h3, .fx-stats > *, .chip-cmp, .fx-tile')) {
    if (!e.offsetParent || e.closest('.fx-dots, .sr, .fx-hidden, .fx-room')) continue;
    const what = `${e.closest('.fx-widget, .card')?.querySelector('h2')?.textContent.replace(/[$\d.,•]+/g, '') || ''} ${e.tagName.toLowerCase()}.${String(e.className).split(' ').filter((c) => !/^(fx-)?(warn|out|in|ok|good|bad|flat|veil)$/.test(c))[0] || ''}`;
    const r = e.getBoundingClientRect(), n = (seen[what] = (seen[what] || 0) + 1);
    at[`${what} ${n}`] = [r.x, r.y - top, r.width, r.height].map(Math.round);
  }
  for (const e of root.querySelectorAll('*')) {
    if (!e.offsetParent || e.closest('svg') || !e.clientWidth || e.scrollWidth <= e.clientWidth + 1) continue;
    const s = getComputedStyle(e);
    if (s.overflowX === 'visible' && s.display !== 'inline') over[String(e.className).split(' ')[0] || e.tagName] = e.scrollWidth - e.clientWidth;
  }
  return { at, over };
};

const settle = (page) => page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {}))).then(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))));

async function flip(page, on, name) {
  await page.click('#finRoot .fx-eye');
  await page.waitForSelector(`#finRoot .fx-eye[aria-pressed="${on}"]`, { timeout: 5000 }).catch(() => { throw new Error(`${name}: the eye didn't ${on ? 'hide' : 'show'} amounts`); });
  await page.mouse.move(0, 0);
  await settle(page);
}

const still = (list) => async (page) => {
  await page.waitForSelector('#finRoot .fx-widget', { timeout: 10000 }); // The balances read, not the page that waits for them.
  const wrong = [];
  for (const name of list) {
    if (name !== 'Dashboard') await finTab(page, name);
    await settle(page);
    const shown = await page.evaluate(places);
    await flip(page, true, name);
    const hidden = await page.evaluate(places);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/hidden-${page.viewportSize().width}-${name.replace(/ › /g, '-')}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`, fullPage: true });
    const moved = Object.entries(shown.at).filter(([k, a]) => !hidden.at[k] || hidden.at[k].some((n, i) => Math.abs(n - a[i]) > (i % 2 ? 2 : 4)));
    // A covered digit's room is a hair narrower than a digit in some fonts: 4 across, 2 down.
    // The first to change is the cause: those after it moved because of it.
    if (moved.length) wrong.push(`${name}: ${moved.length} moved, first ${moved.slice(0, 3).map(([k, a]) => `"${k}" ${a} to ${hidden.at[k] || 'gone'}`).join('; ')}`);
    // A figure left alone over a covered line is level with its row, and nothing trails off after a covered one ("FICO ·").
    const off = await page.evaluate(() => [...document.querySelectorAll('#finRoot .fx-whenstack:has(> .fx-veil)')].filter((e) => e.offsetParent).map((e) => { const a = e.querySelector('.fx-masked').getBoundingClientRect(), b = e.getBoundingClientRect(); return Math.round(a.y + a.height / 2 - b.y - b.height / 2); }).filter((n) => Math.abs(n) > 3));
    if (off.length) wrong.push(`${name}: an amount is ${off[0]} off its row's middle`);
    const trails = await page.evaluate(() => [...document.querySelectorAll('#finRoot .fx-rows > li')].filter((e) => e.offsetParent).flatMap((e) => e.innerText.split('\n')).find((l) => /\S\s*·\s*$/.test(l)));
    if (trails) wrong.push(`${name}: "${trails}" ends in nothing`);
    const past = Object.entries(hidden.over).filter(([k, n]) => n > (shown.over[k] || 0) + 1);
    if (past.length) wrong.push(`${name}: runs past its box, ${past.map((x) => x.join(' by ')).join(', ')}`);
    // Neither in the words nor in what holds a figure's width open: noughts, whatever the figure.
    const told = await page.evaluate(() => [...document.querySelectorAll('#finRoot .fx-veil, #finRoot .fx-masked, #finRoot .fx-room')].map((e) => e.outerHTML).filter((h) => /\d/.test(h.replace(/<svg[\s\S]*?<\/svg>/g, '').replace(/ (class|style)="[^"]*"/g, '').replace(/ data-(size|cents|n)="[^1-9"]*"/g, ''))).slice(0, 2));
    if (told.length) wrong.push(`${name}: a figure is still there: ${told.join(' ').slice(0, 300)}`);
    // Nor a word or a colour that says how it stands: "Behind", "Very good", red.
    const says = await page.evaluate(() => [...document.querySelectorAll('#finRoot :is(.fx-veil, .fx-room)')].flatMap((e) => [e, ...e.querySelectorAll('*')]).map((e) => `${e.className?.baseVal ?? e.className} ${[...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join(' ')}`).filter((t) => /\b(behind|ahead|good|fair|poor|over|under|more|less|short|up|down|runs out)\b|(^|\s)(fx-(in|out|warn)|bad|warn)(\s|$)/i.test(t)));
    if (says.length) wrong.push(`${name}: it still tells: ${says.slice(0, 3).join(' | ')}`);
    const dollars = await page.evaluate(() => document.querySelector('#finRoot').innerText.match(/[^\n]*\$\d[^\n]*/)?.[0]);
    if (dollars) wrong.push(`${name}: says "${dollars}"`);
    await flip(page, false, name);
  }
  if (wrong.length) throw new Error('hiding amounts changes the page: ' + wrong.join(' | '));
};

const half = Math.ceil(pages.length / 2), part = Math.ceil(phonePages.length / 2);
export const financesHiddenSmokes = [
  ...[1280, 1600, 900].flatMap((w) => [pages.slice(0, half), pages.slice(half)].map((list, i) => ({ name: `Finances: hiding amounts moves nothing, at ${w}, ${i + 1} of 2`, screen: 'finances', mock, run: async (page) => {
    await page.setViewportSize({ width: w, height: 800 });
    await still(list)(page);
  } }))),
  { name: 'Finances: the boxes amounts are typed in are empty while they are hidden', screen: 'finances', mock, run: async (page) => {
    await finTab(page, 'Net worth');
    await flip(page, true, 'Net worth');
    await page.click('.fx-years button:text-is("What it counts")');
    const boxes = page.locator('.fx-years .fx-fireset input.wide');
    if (await boxes.count() !== 2) throw new Error(`${await boxes.count()} boxes, not 2`);
    for (const b of await boxes.all()) if (await b.inputValue() || await b.isVisible()) throw new Error('a hidden amount can be read in its box');
    await flip(page, false, 'Net worth');
    for (const b of await boxes.all()) if (!/^\d+$/.test(await b.inputValue())) throw new Error('shown again, a box is empty');
  } },
  ...[phonePages.slice(0, part), phonePages.slice(part)].map((list, i) => ({ name: `The phone: hiding amounts moves nothing, ${i + 1} of 2`, screen: 'finances', phone: ['companion', 'finances', 'can-change'], mock, run: still(list) })),
];
