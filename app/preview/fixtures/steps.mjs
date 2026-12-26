// The steps a smoke takes across Home, an app's page, All apps and Settings.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
// Settings opens on General (redesign-loop R8): This Mac (This PC on Windows) is a click in its list.
async function thisMachinePage(page) {
  await page.click('#settingsNav .pagebtn[data-page^="This "]', { timeout: 5000 });
}
/** Opens a Status page (Analytics, Subscriptions, a category) from its menu: the sidebar's, or on a phone its dropdown. */
async function toStatusPart(page, key) {
  // Whichever shows: the sidebar's button on the computer, the dropdown on a phone (the other is in the page, hidden).
  await page.waitForFunction((k) => [document.querySelector(`#statusSide button[data-key="${k}"]`), document.querySelector('#statusChips .sidedropbtn')].some((e) => e?.checkVisibility()), key, { timeout: 8000 });
  if (await page.isVisible(`#statusSide button[data-key="${key}"]`)) return page.click(`#statusSide button[data-key="${key}"]`);
  await page.click('#statusChips .sidedropbtn');
  await page.click(`#statusChips .sidemenulist button[data-key="${key}"]`);
}
/** Picks a screen as a person would: Backups through Status' menu, the rest by their button in the strip. */
async function pickScreen(page, screen) {
  if (screen === 'backups') return toBackups(page);
  if (screen === 'setup') return toSetup(page);
  await page.click(`nav button[data-screen="${screen}"]`);
}
/** Setup, a page of Settings (the owner, Nov 28): Settings first, then Setup in its list. */
async function toSetup(page) {
  if (!(await page.evaluate(() => !!document.querySelector('nav > button[data-screen="settings"].active')))) await page.click('nav > button[data-screen="settings"]');
  await page.click('#settingsNav .pagebtn[data-page="Setup"]', { timeout: 5000 });
  await page.waitForSelector('#setup.screen.active', { timeout: 5000 });
}
/** Backups, an item in Status' menu: Status first from another screen. */
async function toBackups(page) {
  if (!(await page.evaluate(() => !!document.querySelector('nav > button[data-screen="status"].active')))) await page.click('nav > button[data-screen="status"]');
  await toStatusPart(page, 'backups');
  await page.waitForSelector('#backups.screen.active', { timeout: 5000 });
}
/** Find an app on Status (Choose apps folded into it, the owner, Nov 25): All apps, with what's typed in its box. */
async function findApp(page, text = '') {
  await page.evaluate(() => window.__emit('navigate', 'choose'));
  await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
  await page.fill('#statusPart .catfind input', text);
}
/** Home's overview once read: its category card's rows (the overview's only list since the owner, Dec 4). */
const homeRows = '#statusPanelCard .ovrow';
/** An installed app's tile, on All apps (where every app is, Home's list of every app gone, the owner, Dec 4). */
/** An installed app's page, from its tile on All apps. */
async function openAppPage(page, name) {
  await (await appTile(page, name)).locator('.catname').click();
  await page.waitForSelector('#app.active', { timeout: 5000 });
}
/** What an app's tile says of its state (its line's whole words, on hover where they're cut). */
async function tileWords(page, name) {
  const tile = await appTile(page, name);
  return (await tile.locator('.catline').getAttribute('title')) || (await tile.locator('.catline').textContent()) || '';
}
async function appTile(page, name) {
  await findApp(page, '');
  const tile = page.locator(`#statusPart .cattile:not(.toadd):has(.catname:text-is("${name}"))`).first();
  await tile.waitFor({ timeout: 5000 });
  await tile.scrollIntoViewIfNeeded();
  return tile;
}
/** An app's page to add, from its tile: its head, facts, what to know, and the plan with Install. */
async function installSheet(page, id) {
  await page.click(`#statusPart .cattile.toadd[data-app="${id}"] .catname`);
  await page.waitForSelector('#status[data-part="add"] #storeHead h1', { timeout: 5000 });
}
/** Back from that page, by its breadcrumbs' back button. */
async function closeSheet(page) {
  await page.click('#shellNav button.back');
  await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
}
/** An app's page to add, from All apps. */
async function pick(page, id) { await findApp(page, ''); await installSheet(page, id); }
// Scrolls a picture so a card starts whole just below the shell's bar, never cut by it ("centre" sliced the cards above).
async function underBar(page, selector) {
  for (let i = 0; i < 2; i++) { // twice: the bar holds still once it sticks
    await page.evaluate((sel) => {
      const el = document.querySelector(sel);
      const bar = document.querySelector('.shellnav')?.getBoundingClientRect().bottom || 0;
      let box = el.parentElement;
      while (box && !(box.scrollHeight > box.clientHeight && /auto|scroll/.test(getComputedStyle(box).overflowY))) box = box.parentElement;
      (box || document.scrollingElement).scrollTop += el.getBoundingClientRect().top - bar - 12;
    }, selector);
  }
}

/** A picture of AdGuard Home's DNS card in this theme, for the pull request (SMOKE_SHOTS=folder). */
async function dnsShot(page, name) {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  const theme = await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
  await page.locator('#appDNS').screenshot({ path: join(process.env.SMOKE_SHOTS, `dns-${name}-${theme}.png`) });
}
/** Opens a page of Settings by its name in the list on the left; an app's page from Apps, by its row there (with Show
 * uninstalled for an app not installed). */
async function settingsPage(page, name) {
  await page.waitForSelector('#settingsNav .pagebtn', { timeout: 5000 });
  const btn = page.locator(`#settingsNav .pagebtn[data-page="${name}"]`);
  if (await btn.count()) {
    await btn.first().click({ timeout: 5000 });
    await page.waitForTimeout(150);
    return;
  }
  await page.locator('#settingsNav .pagebtn[data-page="Apps"]').click({ timeout: 5000 });
  await page.waitForSelector('#appsListCard:not(.offpage) .boxrow', { timeout: 5000 });
  const row = page.locator('#appsListCard .boxrow.open', { has: page.locator(`.boxname:text-is("${name}")`) });
  if (!(await row.count())) await page.locator('#appsListCard .appslistall input').check();
  await row.first().click({ timeout: 5000 });
  await page.waitForTimeout(150);
}
/** All apps, scrolled to its stacks. */
async function toStacks(page) {
  await findApp(page, '');
  await page.locator('#statusPart .cattile.newstack').waitFor({ timeout: 5000 });
  await page.locator('#statusPart .cattile.newstack').scrollIntoViewIfNeeded();
}
/** New stack's sheet, from its tile on All apps. */
async function newStack(page) {
  await toStacks(page);
  await page.click('#statusPart .cattile.newstack button:text-is("New")');
  await page.waitForSelector('#stackSheet:not([hidden]) #stackName', { timeout: 3000 });
}
/** A stack's page, from its tile on All apps. */
/** All apps: everything there is to add, then a stack's page. A line of each shows first (CategoryPage's Shelves). */
async function showAll(page) {
  await page.waitForSelector('#statusPart .catpage', { timeout: 5000 });
  while (await page.locator('#statusPart .shelfall').count()) await page.locator('#statusPart .shelfall').first().click();
}
async function openSet(page, id) {
  await showAll(page);
  await page.click(`#statusPart .cattile.set[data-set="${id}"] .catname`, { timeout: 5000 });
}
async function stackPage(page, id) {
  await toStacks(page);
  await openSet(page, id);
  await page.waitForSelector('#status[data-part="add"] #storeHead h1', { timeout: 5000 });
}
// The web page's screens (the owner, Dec 3: "i meant ipad, web browser, iphone. it's all pretty rough all around"), at an
// iPhone's, an iPad's upright (a mini's and an Air's) and an iPad's on its side, from a device that may make changes.
/** On an iPhone: Settings' list, back from a page (or an app's own, two steps), then a page of it. */
async function phoneSettings(page, name) {
  await page.waitForSelector('#settings.active.listed', { timeout: 5000 });
  for (let i = 0; i < 2 && !(await page.isVisible('#settingsPick .frontlist')); i++) await page.click('#shellNav .back');
  await page.click(`#settingsPick [data-page="${name}"]`, { timeout: 5000 });
  await page.waitForSelector('#shellNav .back', { timeout: 5000 });
}
/** Opens a page of Settings on the web page: from the list on the left, or on an iPhone from the list Settings opens on. */
async function webSettingsPage(page, name) {
  await page.waitForSelector('#settings.active :is(#generalCard .genboard, .frontlist)', { timeout: 5000 });
  if (await page.locator('#settings.listed').count()) await phoneSettings(page, name);
  else await settingsPage(page, name);
  await page.waitForTimeout(200);
}

// Home's count in the sidebar (or the phone's tab bar): what it says, its tone, its hover and the button's description; and whether
// the line that once crossed every screen's top, or its Open Home, is back.
const homeCount = (page) => page.evaluate(() => {
  const el = document.getElementById('statusCount'), r = el.getBoundingClientRect(), cs = getComputedStyle(el);
  const probe = (v) => { const p = document.createElement('i'); p.style.color = `var(${v})`; document.body.append(p); const c = getComputedStyle(p).color; p.remove(); return c; };
  return { text: el.textContent.trim(), shown: r.width > 0 && r.height > 0 && cs.display !== 'none', tone: cs.backgroundColor === probe('--count-bad') ? 'bad' : cs.backgroundColor === probe('--amber') ? 'warn' : cs.backgroundColor,
    title: el.title, label: el.closest('button').getAttribute('aria-describedby') === 'statusCountWhy' ? document.getElementById('statusCountWhy').textContent : '', name: el.closest('button').getAttribute('aria-label'), line: !!document.getElementById('oneLine'), openHome: [...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Open Home') };
});

export { appTile, closeSheet, dnsShot, findApp, homeCount, homeRows, installSheet, newStack, openAppPage, pick, phoneSettings, pickScreen, settingsPage, openSet, showAll, stackPage, thisMachinePage, tileWords, toBackups, toSetup, toStacks, toStatusPart, underBar, webSettingsPage };

/** Home's three cards as they are drawn: where each one, its name and its figure are, and its mark's colour. */
/** What a card of Home's says when its mark is pressed (status/StatePop.tsx): each row's name, words and hover. The panel
 * is left open with keep, else Esc closes it. */
export async function cardSays(page, card, keep = false) {
  await page.click(`${card} button.statebtn`, { timeout: 8000 });
  await page.waitForSelector('.statepop', { timeout: 5000 });
  const rows = await page.$$eval('.statepop :is(li, .statefine)', (l) => l.map((e) => ({ name: (e.querySelector('.statewhat > :first-child') || e).textContent.trim(), why: e.querySelector('.statewhat > .muted')?.textContent.trim() || '', tip: e.querySelector('.statewhat')?.title || '' })));
  if (!keep) { await page.keyboard.press('Escape'); await page.waitForSelector('.statepop', { state: 'detached', timeout: 5000 }); }
  return rows;
}
/** Waits until a card's mark says this (its name for a screen reader, which lists what is wrong). */
export const cardMark = (page, card, words) => page.waitForSelector(`${card} .statebtn[aria-label*="${words}"]`, { timeout: 5000 });
export async function homeCards(page) {
  await page.waitForFunction(() => document.querySelectorAll('#tiles > .ovcard .antfig').length === 3, null, { timeout: 5000 });
  return page.$$eval('#tiles > .ovcard', (cards) => cards.map((c) => {
    const words = (el) => { const g = document.createRange(); g.selectNodeContents(el); const r = g.getBoundingClientRect(); return { left: Math.round(r.left), right: Math.round(r.right), mid: Math.round((r.top + r.bottom) / 2) }; };
    const b = c.getBoundingClientRect();
    return { id: c.id, box: { top: Math.round(b.top), left: Math.round(b.left), width: Math.round(b.width), height: Math.round(b.height) },
      name: words(c.querySelector('h2')), figure: words(c.querySelector('.antfig')), state: words(c.querySelector('.statebtn')), mark: getComputedStyle(c.querySelector('.homemark')).backgroundImage };
  }));
}
