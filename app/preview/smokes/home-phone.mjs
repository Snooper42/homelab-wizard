// Home's smokes: Home on a phone and on a wall screen (kiosk): what each may do and see.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { phoneMethods } from '../fixtures/base.mjs';
import { assertCleanLayout, layoutScreens, safariBars, webLayoutScreens } from '../fixtures/layout.mjs';
import { host, status, usageSeries, withOwnStack } from '../fixtures/home.mjs';
import { findApp, homeCards, homeCount, homeRows, openAppPage, phoneSettings, stackPage, toStatusPart } from '../fixtures/steps.mjs';
import { wiredLinks } from './home-add.mjs';

/** What on a phone's page runs past its right edge: each control and line of words, with where it ends. */
const phoneFits = (page, at) => page.$eval(at, (box) => {
  const right = document.querySelector('main').getBoundingClientRect().right - 10;
  return [...box.querySelectorAll('button, a, input, select, textarea, strong, .muted, .label')].filter((e) => e.checkVisibility() && e.getBoundingClientRect().width > 1 && e.getBoundingClientRect().right > right)
    .map((e) => `${e.getAttribute('aria-label') || e.id || e.textContent.trim().slice(0, 30) || e.tagName} ends at ${Math.round(e.getBoundingClientRect().right)} of ${Math.round(right)}`);
});

/** What sits over the page and runs past the window, or slides sideways inside: each with its edges. */
const popupsOut = (page) => page.evaluate(() => [...document.querySelectorAll('.panel.sheet, .palette, .tip, .hovercard, #undoNote')].filter((e) => e.checkVisibility() && e.getClientRects().length)
  .map((e) => ({ e, r: e.getBoundingClientRect() })).filter(({ e, r }) => r.left < 0 || r.top < 0 || r.right > innerWidth || r.bottom > innerHeight || e.scrollWidth > e.clientWidth + 1)
  .map(({ e, r }) => `${e.id || e.className} ${[r.left, r.top, r.right, r.bottom].map(Math.round)} in ${innerWidth}×${innerHeight}`));
/** The web page's pop-ups at an iPad's sizes and a phone's, each with bigger text too (⌘+). */
const popupsFit = async (page, id) => {
  await safariBars(page);
  for (const [width, height] of [[1210, 690], [744, 1050], [390, 750]]) {
    for (const zoom of [1, 1.2, 1.5]) {
      await page.setViewportSize({ width, height });
      await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', String(z)), zoom);
      await page.waitForFunction((s) => document.querySelector(s).getAnimations().length === 0, id);
      const out = await popupsOut(page);
      if (out.length) throw new Error(`${width}×${height}, text at ${zoom * 100}%: ${out.join('; ')}`);
      // As wide as on the computer, not the whole screen's width.
      const wide = await page.$eval(id, (e) => e.offsetWidth);
      if (wide > 720) throw new Error(`${width}×${height}, text at ${zoom * 100}%: ${wide} wide`);
    }
  }
};

const here = dirname(fileURLToPath(import.meta.url));
export const homePhoneSmokes = [
  // All apps was thirteen screens on an iPhone, in tiles that didn't say what an app does.
  { name: 'All apps on a phone: apps to add are rows that say what they do, the first few over your own apps, the rest on a tap', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'find');
    const goes = page.locator('.catpage .shelves').first();
    await goes.locator('.catline').first().waitFor({ state: 'visible', timeout: 5000 });
    if (await goes.locator('.cattile').count() !== 3) throw new Error('what goes with your apps is listed whole before it is asked for');
    const row = await goes.locator('.cattile').first().evaluate((r) => { const box = (q) => r.querySelector(q).getBoundingClientRect(); return { h: r.getBoundingClientRect().height, beside: box('.catname').left > box('.appmark').right && box('.catbtn').left > box('.catname').left }; });
    if (!row.beside || row.h > 90) throw new Error(`a row is ${Math.round(row.h)}px tall, or its name isn't beside its logo`);
    await page.locator('.catpage .shelfall').first().click();
    if (await goes.locator('.cattile').count() <= 3) throw new Error('Show all shows no more');
    await page.waitForSelector('.catpage .cattile:not(.toadd)', { timeout: 3000 });
  } },
  { name: 'All apps on a phone: Sort is beside Find, and what to show under them', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'find');
    await page.waitForSelector('.catpage .row.header .catsort select', { timeout: 5000 });
    if (await page.locator('.catbar .catsort').count()) throw new Error('Sort has a line of its own');
    const [f, s] = await page.evaluate(() => ['.catfind', '.catsort'].map((q) => document.querySelector(q).getBoundingClientRect().top));
    if (Math.abs(f - s) > 6) throw new Error(`Sort is ${Math.round(s - f)}px under Find`);
    await page.click('.catbar .seg button:text-is("Not installed")');
    if (await page.locator('.catpage .cattile:not(.toadd)').count()) throw new Error('Not installed shows yours');
    await assertCleanLayout(page);
  } },
  { name: 'All apps on the computer: one line of what goes with your apps, one of stacks, then your own; the rest on a click', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'find');
    await page.waitForSelector('.catpage .shelves .cattile', { timeout: 5000 });
    const goes = page.locator('.catpage .shelves').first();
    if (await goes.evaluate((e) => getComputedStyle(e).display) !== 'grid') throw new Error('rows on the computer');
    if (await goes.locator('.cattile').count() !== 3) throw new Error('what goes with your apps is more than a line');
    const top = await page.locator('.catpage .cattile:not(.toadd)').first().evaluate((e) => e.getBoundingClientRect().top + document.querySelector('.catpage').getBoundingClientRect().top * -1);
    if (top > 800) throw new Error(`your own apps start ${Math.round(top)}px down`);
    await page.locator('.catpage .shelfall').first().click();
    if (await goes.locator('.cattile').count() <= 3) throw new Error('Show all shows no more');
  } },
  // The owner, Dec 23: "There's a lot of scrolling i will say especially on an iphone." A dozen apps that are fine, and six jobs that ran, were open.
  { name: 'Backups on a phone: what is fine is folded, what needs a look is open, and a tap shows the rest', screen: 'backups', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#backupRows tr.copy.stale:has-text("Mealie")', { timeout: 5000 });
    if (await page.locator('#backupRows tr.copy.fresh').count()) throw new Error('the apps that are fine are listed before they are asked for');
    if (await page.locator('#dupCard .rows.jobs').isVisible()) throw new Error('the jobs that ran are listed before they are asked for');
    const tall = await page.evaluate(() => document.querySelector('#backups').getBoundingClientRect().height);
    if (tall > 1100) throw new Error(`Backups is ${Math.round(tall)}px tall`);
    await page.click('tr.copygroup.fresh .foldbtn');
    await page.waitForSelector('#backupRows tr.copy.fresh:has-text("Vaultwarden")', { timeout: 3000 });
    await page.click('#dupCard summary');
    await page.waitForSelector('#dupCard :text-is("Photos")', { state: 'visible', timeout: 3000 });
  } },
  { name: 'An app’s page on a phone: a card with nothing in it yet is two lines beside its button', screen: 'app:mealie', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#appDone .empty', { timeout: 5000 });
    const h = await page.$eval('#appDone', (e) => e.getBoundingClientRect().height);
    if (h > 76) throw new Error(`Activity, empty, is ${Math.round(h)}px tall`);
    await page.click('#appDone button:has-text("All activity")');
    await page.waitForSelector('#doneSheet:not([hidden]) h2', { timeout: 3000 });
  } },
  // Every pop-up is the one sheet (parts/Sheet.tsx): one of each kind of content, opened as its layout check does.
  ...[['Update all apps now, getting the updates', '#cliPanel'], ['Connect apps, two apps need attention', '#connectSheet'], ['New stack, a compose file read', '#stackSheet'],
    ["The proxy's page, everything CrowdSec stopped", '#stoppedSheet'], ['Library › Games, what filing would do', '#tidySheet'], ['Library › a show with episodes missing, opened', '#tidyItem']].map(([name, id]) => {
    const [, screen, before, { mock } = {}] = layoutScreens.find((x) => x[0] === name);
    return { name: `The web page's pop-ups fit the window, with bigger text too: ${name}`, screen, mock, phone: ['companion', 'can-change'], run: async (page) => {
      await page.setViewportSize({ width: 1210, height: 834 });
      await before(page);
      await page.waitForSelector(`${id}:not([hidden])`, { timeout: 5000 });
      await popupsFit(page, id);
    } };
  }),
  { name: 'The search fits the window, with bigger text too', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 });
    await page.keyboard.press('Meta+k');
    await page.waitForSelector('.palette', { state: 'visible', timeout: 5000 });
    await popupsFit(page, '.palette');
  } },
  // A wall screen (kiosk) shows Home's categories, each with its name.
  { name: 'Kiosk mode names each category of apps', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.evaluate(() => document.documentElement.classList.add('companion', 'kiosk'));
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const names = await page.$$eval('#statusPanelCard .ovrow .ovname strong', (n) => n.filter((x) => x.checkVisibility()).map((x) => x.textContent));
    for (const want of ['Network', 'Security', 'Media']) if (!names.includes(want)) throw new Error('the wall screen names: ' + names.join(', '));
    // Each card keeps its name: Backups' is a button elsewhere (it opens Backups), and the wall shows no buttons.
    if (!(await page.locator('#tiles h2:text-is("Backups")').isVisible())) throw new Error("the wall screen's Backups card has no name");
  } },
  // The web page shows More… at every width, so Pause updates is there only, as on the computer, never also in This
  // machine (the card's second copy went in the browser lift, Dec 10).
  ...[390, 1180].map((width) => ({ name: `Home on the web page: Pause updates is in More…, not in This machine (${width} wide)`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height: 844 });
    await page.waitForSelector('#statusMachine .antfig:has-text("GB")', { timeout: 5000 });
    const inCard = await page.locator('#statusMachine button, #statusMac button').filter({ hasText: /Pause updates|Resume updates/ }).count();
    if (inCard !== 0) throw new Error(`${inCard} Pause updates in This machine`);
    await page.click('#statusMore');
    await page.waitForSelector('#statusMenu button#pauseUpdates:visible:text-is("Pause updates")', { timeout: 3000 });
  } })),
  { name: 'On a phone, Status’ menu names All apps while it shows, and Overview again after', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.evaluate(() => window.__emit('navigate', 'choose'));
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("All apps")', { timeout: 5000 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="overview"]');
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("Overview")', { timeout: 5000 });
  } },
  // The web page names the homelab's own computer, never the device it's opened on: a Mac's homelab was "This machine" on an
  // iPhone and "This PC" in a Windows browser, and a PC's or a Linux machine's said "Only on the Mac" (Dec 28).
  ...[['iPhone', 'iPhone', 390, {}, 'This Mac', 'Only on the Mac'], ['Windows browser', 'Win32', 1280, {}, 'This Mac', 'Only on the Mac'],
    ['iPad', 'MacIntel', 1180, { os: 'Windows 11', machine: 'Surface Laptop' }, 'This PC', 'Only on the PC'], ['iPhone', 'iPhone', 390, { os: 'Ubuntu 24.04', machine: 'ThinkCentre' }, 'This machine', 'Only on the computer']].map(([on, platform, width, its, name, only]) => ({
    name: `The web page on an ${on} names the homelab's computer: ${name}, ${only}`.replace('an Windows', 'a Windows'), screen: 'status', phone: ['companion', 'can-change'], mock: { platform, host: { ...host, ...its } }, run: async (page) => {
      await page.setViewportSize({ width, height: 844 });
      await page.waitForSelector(`#statusMachine .anthead:has-text("${name}")`, { timeout: 5000 });
      await page.click('nav button[data-screen="settings"]');
      await page.waitForSelector(`:is(#settings.active, #settingsSide) [data-page="${name}"]:visible`, { timeout: 5000 });
      for (const other of ['This Mac', 'This PC', 'This machine'].filter((x) => x !== name)) if (await page.locator(`:is(#settings, #settingsSide) [data-page="${other}"]:visible`).count()) throw new Error(`Settings also lists ${other}`);
      await page.click('nav button[data-screen="tidy"]');
      await page.waitForSelector(`#tidy .hostonly:text-is("${only}")`, { timeout: 5000 });
      if (only !== 'Only on the Mac' && await page.locator('#tidy :text("on the Mac")').count()) throw new Error('Library still says the Mac');
    } })),
  // All apps counts the apps on the homelab's own computer by its name, never "the server"; and the settings name it too.
  ...[['MacIntel', 'the Mac', 'this Mac', {}], ['Win32', 'the PC', 'this PC', { os: 'Windows 11' }]].map(([, where, here, os]) => ({ name: `The web page's All apps and settings say ${where}`, screen: 'status', phone: ['companion', 'can-change'], mock: { host: { ...host, ...os } }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await findApp(page, '');
    await page.waitForSelector(`#statusPart .catpage :text("on ${where}")`, { timeout: 5000 });
    if (/the server/i.test(await page.textContent('#statusPart'))) throw new Error('still says the server');
    await page.click('nav button[data-screen="settings"]');
    await page.click(`#settingsSide [data-page="${here.replace('this', 'This')}"]`, { timeout: 5000 });
    await page.waitForSelector(`#setting-KEEP_AWAKE .label:text-is("Keep ${here} awake")`, { timeout: 5000 });
  } })),
  // Setup's way back is a phone's alone, and goes as the window widens (an iPad turned).
  { name: "The web page: Setup's way back goes as the window widens", screen: 'setup', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#shellNav .back', { state: 'visible', timeout: 5000 });
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#shellNav .back', { state: 'detached', timeout: 3000 });
  } },
  // Setup in Settings' list on the web page too, while its steps are left, as on the computer; not where they can't be done.
  ...[[['companion', 'can-change'], 1], [['companion'], 0]].map(([phone, listed]) => ({ name: `The web page's Settings ${listed ? 'lists Setup while steps are left' : 'has no Setup on a device that only looks'}`, screen: 'settings', phone, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#settingsNav .pagebtn[data-page="General"]', { timeout: 5000 });
    if (!listed) await page.waitForTimeout(500);
    else await page.waitForSelector('#settingsNav .pagebtn[data-page="Setup"]', { timeout: 5000 });
    if (await page.locator('#settingsNav .pagebtn[data-page="Setup"]').count() !== listed) throw new Error('Setup in the list');
    if (!listed) return;
    await page.click('#settingsNav .pagebtn[data-page="Setup"]');
    await page.waitForSelector('#setup.active #checklist', { timeout: 5000 });
  } })),
  // The phone's Status shows Setup's unfinished steps (Setup isn't one of its tabs; redesign-loop R10): how many are left,
  // the next few by name, and Continue to Setup. Not on the computer, whose Settings has Setup.
  { name: "The owner's phone: Status shows Setup's unfinished steps, and Continue opens Setup", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const card = '#setupOnStatus .setuponstatus';
    await page.waitForSelector(`${card}:has-text("Finish setting up")`, { timeout: 5000 });
    const said = await page.textContent(`${card} h2 .n`);
    if (!/^\d+ left$/.test(said.trim())) throw new Error(said);
    if (!(await page.locator(`${card} .setupnext li`).count())) throw new Error('no step named');
    await page.click(`${card} button:text-is("Continue")`);
    await page.waitForSelector('#setup.active', { timeout: 5000 });
  } },
  // The owner's phone, Dec 30: "2 left" every day, for steps whose apps only rest. The homelab leaves those out
  // (internal/setup, media): with the rest done there is no card. Sites that are there but off are not "No search sites yet".
  ...[['resting apps leave nothing to finish', [], ''], ['search sites turned off say so', [{ id: 'search-sites', title: 'Search sites are off', why: 'x', detail: 'Your search sites are turned off in Prowlarr, so nothing is found.', open: 'http://localhost:9696/', state: 'todo', stage: 1 }], '1 left']].map(([what, more, left]) => (
    { name: `The owner's phone: ${what}`, screen: 'status', phone: ['companion', 'can-change'], mock: { setup: [
      { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 }, ...more,
      { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'done', stage: 2, manual: true }] }, run: async (page) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.waitForSelector('#statusPart', { state: 'attached', timeout: 5000 });
      if (left) {
        await page.waitForSelector(`#setupOnStatusCard h2 .n:text-is("${left}")`, { timeout: 5000 });
        if ((await page.locator('#setupOnStatusCard li').allTextContents()).join() !== 'Search sites are off') throw new Error('it names something else');
      } else {
        await page.waitForTimeout(800);
        if (await page.locator('#setupOnStatusCard').count()) throw new Error('something to finish, with only resting apps');
      }
      if (/No search sites yet|Keep downloads private|Downloads are private/.test(await page.textContent('#status'))) throw new Error('a step nobody could judge is said');
      await assertCleanLayout(page);
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/setup-${left ? 'sites-off' : 'resting'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    } })),
  // The owner's iPad, Dec 25 ("not being clear how to clear this pop up"): two optional steps counted as left to do, and
  // nothing on them to press. Each has a button that does it, or says where, and Not needed; Home's card goes with them.
  { name: "The owner's iPad: every step left in Setup can be done or put away, and Home's card goes", screen: 'status', phone: ['companion', 'can-change'], mock: { setup: [
    { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 },
    { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'done', stage: 2, manual: true },
    { id: 'password-manager', title: "2 passwords aren't in your password manager yet", why: 'x', state: 'todo', stage: 3, home: true, keep: [
      { app: 'duplicati', key: 'DUPLICATI_PASSPHRASE', label: 'Duplicati: passphrase', recovery: true }, { app: 'sonarr', key: 'app:sonarr', label: 'Sonarr: its API key', recovery: false }] },
    { id: 'tunnel', title: 'Access away from home (Cloudflare Tunnel)', why: 'x', state: 'todo', stage: 3 }] }, run: async (page) => {
    await page.waitForSelector('#worthDoingCard li[data-step="password-manager"]', { timeout: 8000 });
    if (await page.locator('#setupOnStatusCard').count()) throw new Error('Finish setting up shows for what is optional');
    await page.click('#worthDoingCard button:text-is("Save them")');
    await page.waitForSelector('#cliPanel .tosave li', { timeout: 5000 });
    if (await page.locator('.tosave li').count() !== 2) throw new Error('not every password is listed');
    await page.locator('.tosave li').first().locator('.copybtn').click();
    await page.waitForSelector('.tosave .copybtn:text-is("✓ Copied")', { timeout: 3000 });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/tosave-phone-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.locator('.tosave li input').first().check();
    await page.waitForSelector('.tosave .finactions:has-text("1 left")', { timeout: 3000 });
    await page.click('.tosave button:text-is("I have them all")');
    await page.waitForSelector('.tosave .finactions:has-text("All saved")', { timeout: 3000 });
    const kept = await page.evaluate(() => ({ marked: window.__MOCK.markedKept, settings: window.__MOCK.copiedSettings }));
    if (JSON.stringify(kept.marked) !== '[["DUPLICATI_PASSPHRASE",true],["app:sonarr",true]]') throw new Error('ticked ' + JSON.stringify(kept.marked));
    if (kept.settings.join() !== 'DUPLICATI_PASSPHRASE') throw new Error('copied ' + kept.settings);
    // The homelab checks again as it closes: the step is done, and so is the card.
    await page.evaluate(() => { const m = window.__MOCK; m.setup = m.setup.map((s) => (s.id === 'password-manager' ? { ...s, state: 'done', keep: undefined } : s)); });
    await page.click('.tosave button:text-is("Done")');
    await page.waitForSelector('#worthDoingCard', { state: 'detached', timeout: 5000 });
    await page.evaluate(() => window.__emit('navigate', 'setup'));
    await page.click('#toggleLater', { timeout: 5000 });
    const step = page.locator('#checklist li.todo', { has: page.locator('.title:has-text("Cloudflare Tunnel")') });
    if (!(await step.textContent()).includes('On the Mac')) throw new Error('it does not say where it is done: ' + await step.textContent());
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/setup-phone-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await step.locator('a.notneeded').click();
    await page.waitForFunction(() => window.__MOCK.skippedSteps?.tunnel === true, null, { timeout: 5000 });
    await page.waitForFunction(() => ![...document.querySelectorAll('#checklist li.todo:not(.fold) .title')].some((t) => /Tunnel/.test(t.textContent)), null, { timeout: 5000 });
  } },
  // One that only looks has nothing to press, and is not told to finish anything.
  { name: 'A phone that only looks: Setup offers no buttons, and Home no card to clear', screen: 'status', phone: ['companion'], mock: { setup: [
    { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 },
    { id: 'alerts', title: 'Alerts on the phone', why: 'x', state: 'todo', stage: 3, home: true }] }, run: async (page) => {
    await page.waitForSelector('#statusPart', { state: 'attached', timeout: 5000 });
    await page.waitForTimeout(800);
    if (await page.locator('#worthDoingCard, #setupOnStatusCard').count()) throw new Error('a card it can do nothing about');
  } },
  // Settings on the phone's page (#596's gap 6), as the iPhone app has them: the settings this phone may change, none
  // of its secrets nor what it connects through, Save on a phone allowed changes; nothing on a wall screen.
  { name: 'Settings on a phone that may change things: the everyday ones, saved', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    // General, People and Phones as on the computer (the owner, Nov 26: parity; Dec 3: the web page as the app's);
    // Appearance is the computer's own window.
    await page.waitForSelector('#settingsPick .frontlist', { timeout: 5000 });
    const pages = await page.$$eval('#settingsPick .boxrow', (o) => o.map((x) => x.dataset.page));
    if (pages.includes('Appearance')) throw new Error("the computer's own Appearance on the phone: " + pages.join(', '));
    for (const want of ['General', 'People', 'Devices']) if (!pages.includes(want)) throw new Error(`no ${want} on a phone that may change things: ${pages.join(', ')}`);
    await phoneSettings(page, 'Alerts');
    await page.selectOption('#setting-QUIET_HOURS select[aria-label="Quiet from"]', '23');
    await page.selectOption('#setting-QUIET_HOURS select[aria-label="Quiet until"]', '6');
    await page.click('#saveSettings:text-is("Save 1 change")', { timeout: 3000 });
    await page.waitForSelector('#saveSettings', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.saved || {})).QUIET_HOURS !== '23-6') throw new Error('not saved');
    // Saved rows aren't outlined as a Setup step's are (the owner, Dec 20: "this weird wrapper").
    if (await page.$('.setting.focus')) throw new Error('a saved row outlined after Save');
    // Nothing a phone can't change or use: no secret, no setting it connects through; Phones, People and Uninstall only
    // on their own pages, not on Alerts.
    for (const sel of ['#setting-CLOUDFLARE_API_TOKEN', '#setting-PHONE_COMPANION', '#phonesCard', '#peopleCard', '#uninstallCard', '#report']) {
      if (await page.isVisible(sel)) throw new Error(`${sel} on the phone`);
    }
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('asked what a phone is refused: ' + refused.join(', '));
  } },
  // An iPad upright has Settings' list beside a page as narrow as a phone's.
  { name: "Settings on an iPad upright: every page's controls are on the screen", screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    const pages = await page.$$eval('#settingsNav .pagebtn', (l) => l.filter((e) => e.checkVisibility()).map((e) => e.dataset.page)), bad = [];
    if (pages.length < 8) throw new Error('only these pages: ' + pages.join(', '));
    for (const name of pages) {
      await page.click(`#settingsNav .pagebtn[data-page="${name}"]`);
      if (await page.isVisible('#settingsAll')) await page.click('#settingsAll');
      await page.waitForTimeout(60);
      bad.push(...(await phoneFits(page, '#settings')).map((x) => `${name}: ${x}`));
    }
    if (bad.length) throw new Error(bad.slice(0, 12).join('; '));
  } },
  // Dec 22, 2026: Settings' pop-up of pages sat half under its search, and Quiet hours, the time zone and which apps show
  // ran off the right edge, out of reach.
  { name: "Settings on a phone: every page's controls are on the screen, its title clear of the way back", screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#settingsPick .frontlist', { state: 'visible', timeout: 5000 });
    const bad = [], pages = await page.$$eval('#settingsPick .boxrow', (o) => o.map((x) => x.dataset.page));
    if (pages.length < 8) throw new Error('only these pages: ' + pages.join(', '));
    if (!pages.includes('Setup')) throw new Error('no Setup with steps left');
    for (const name of pages) {
      await phoneSettings(page, name);
      // Setup is a screen of its own, reached from the list and left the same way.
      if (name === 'Setup') {
        await page.waitForSelector('#setup.active', { timeout: 5000 });
        bad.push(...(await phoneFits(page, '#setup')).map((x) => `${name}: ${x}`));
        await page.click('#shellNav .back');
        await page.waitForSelector('#settings.active.listed', { timeout: 5000 });
        continue;
      }
      if (await page.isVisible('#settingsAll')) await page.click('#settingsAll');
      await page.waitForTimeout(60);
      bad.push(...(await phoneFits(page, '#settings')).map((x) => `${name}: ${x}`));
      const [bar, title] = await page.evaluate(() => { document.querySelector('main').scrollTop = 0; return [document.querySelector('#shellNav .back').getBoundingClientRect().bottom, document.querySelector('#settingsTitle').textContent]; });
      if (title !== name) bad.push(`${name}: the page is headed ${title}`);
      if ((await page.$eval('#settingsTitle', (e) => e.getBoundingClientRect().top)) < bar) bad.push(`${name}: its title is under the way back`);
      // The drop-down and the search of every page are gone from it: both are the list's.
      if (await page.isVisible('#settingsPick select') || await page.isVisible('#settingsSearch')) bad.push(`${name}: the drop-down or the search is still over the page`);
    }
    if (bad.length) throw new Error(bad.slice(0, 12).join('; '));
  } },
  // The owner, Dec 23 (an iPhone): Settings much worse than on the iPad: a drop-down over nameless pages. It opens on the
  // list of its pages, as the iPhone's own Settings does.
  { name: "Settings on a phone is a list of its pages, each with a way back, and an alert's kind and a device's controls line up", screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#settingsPick .frontlist', { state: 'visible', timeout: 5000 });
    const front = await page.evaluate(() => { const box = (e) => e.getBoundingClientRect(), rows = [...document.querySelectorAll('#settingsPick .boxrow')]; return {
      title: document.querySelector('#settingsTitle').textContent, under: box(document.querySelector('#settingsTitle')).bottom, search: box(document.querySelector('#settingsSearch')), list: box(rows[0]).top,
      low: Math.min(...rows.map((r) => box(r).height)), marks: rows.filter((r) => r.querySelector('.sq svg') && r.querySelector('.boxchev')).length, rows: rows.length, page: document.querySelector('#generalCard').checkVisibility() }; });
    if (front.title !== 'Settings' || front.search.top < front.under || front.list < front.search.bottom || front.low < 44 || front.marks !== front.rows || front.page) throw new Error('not the title, the search, then rows to press: ' + JSON.stringify(front));
    if (await page.locator('#settingsPick select').count()) throw new Error('the drop-down of pages is still there');
    // Search: the settings found under the pages they are on, then the list again.
    await page.fill('#settingsSearch', 'quiet');
    await page.waitForSelector('#setting-QUIET_HOURS', { state: 'visible', timeout: 5000 });
    if ((await page.$$eval('#settingsPick .boxrow', (l) => l.map((r) => r.dataset.page))).join() !== 'Alerts') throw new Error('a search leaves pages with no match');
    await page.fill('#settingsSearch', '');
    await phoneSettings(page, 'Alerts');
    await page.waitForSelector('#alertHistoryCard .alertlist li', { timeout: 5000 });
    const kind = await page.$eval('#alertHistoryCard .alertlist li', (row) => row.querySelector('.badge').getBoundingClientRect().left - row.querySelector('.grow').getBoundingClientRect().left);
    if (Math.abs(kind) > 2) throw new Error(`an alert's kind starts ${Math.round(kind)}px off its words`);
    await phoneSettings(page, 'Devices');
    await page.locator('#phonesCard .devicegear').first().click();
    await page.waitForSelector('#phonesCard .deviceset select', { state: 'visible', timeout: 5000 });
    const dev = await page.$eval('#phonesCard .alertlist > li', (li) => {
      const at = (e) => { const r = e.getBoundingClientRect(); return { left: Math.round(r.left), right: Math.round(r.right), top: Math.round(r.top), bottom: Math.round(r.bottom) }; };
      return { name: at(li.querySelector('.grow')), gear: at(li.querySelector('.devicegear')), remove: at(li.querySelector('.deviceset > button')), lists: [...li.querySelectorAll('.deviceset select')].map(at) };
    });
    const { gear, remove, lists, name } = dev;
    if (gear.left < name.right - 1 || gear.top >= name.bottom || gear.bottom <= name.top) throw new Error('the gear is not beside the device: ' + JSON.stringify(dev));
    if (lists.length !== 3 || new Set(lists.map((l) => `${l.left} ${l.right} ${l.bottom - l.top}`)).size !== 1 || lists[0].top < name.bottom || lists.some((l, i) => i && l.top < lists[i - 1].bottom)
      || remove.top < lists[2].bottom || Math.abs(remove.right - lists[2].right) > 1) throw new Error("a device's lists do not line up under it: " + JSON.stringify(dev));
    // An app's own page goes back to Apps, then to the list; so does the browser's Back.
    await phoneSettings(page, 'Apps');
    await page.click('#appsListCard .boxrow:has(.boxname:text-is("Paperless-ngx"))');
    await page.waitForSelector('#shellNav .back:has-text("Apps")', { timeout: 5000 });
    await page.click('#shellNav .back');
    await page.waitForSelector('#settingsTitle:text-is("Apps")', { timeout: 5000 });
    await page.click('#shellNav .back:has-text("Settings")');
    await page.waitForSelector('#settingsPick .frontlist', { timeout: 5000 });
    await page.goBack();
    await page.waitForSelector('#settingsTitle:text-is("Apps")', { timeout: 5000 });
  } },
  // The owner, Dec 23 (an iPhone, on Your own apps): "when i click home im thinking it'll take me back to the home page".
  { name: 'On a phone, the tab you are on goes to its first page; from another tab it is where you left it', screen: 'status', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    const tab = (id) => page.click(`nav button[data-screen="${id}"]`);
    const home = async (from) => { await page.waitForFunction(() => document.querySelector('#status.active') && document.querySelector('#statusPanel')?.checkVisibility() && document.querySelector('main').scrollTop === 0, null, { timeout: 5000 }).catch(() => { throw new Error(`Home from ${from} is not Home's own page`); }); };
    await toStatusPart(page, 'media');
    await tab('finances'); await page.waitForSelector('#finances.active', { timeout: 5000 });
    await tab('status');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
    await tab('status'); await home('Media');
    if (await page.isVisible('#statusPart .catpage')) throw new Error('Media still shows');
    await openAppPage(page, 'Vikunja'); await page.waitForSelector('#app.screen.active', { timeout: 5000 });
    await tab('status'); await home("an app's page");
    await toStatusPart(page, 'backups'); await page.waitForSelector('#backups.active', { timeout: 5000 });
    await tab('status'); await home('Backups');
    await page.evaluate(() => { document.querySelector('main').scrollTop = 300; });
    await tab('status'); await home('further down');
    await tab('settings'); await phoneSettings(page, 'Storage');
    await tab('status'); await tab('settings');
    await page.waitForSelector('#settingsTitle:text-is("Storage")', { timeout: 5000 });
    await tab('settings'); await page.waitForSelector('#settingsPick .frontlist', { timeout: 5000 });
    // Finances and Library too.
    for (const id of ['finances', 'tidy']) {
      await tab(id); await page.waitForSelector(`#${id}.active`, { timeout: 5000 });
      await tab(id);
      const first = await page.evaluate((id) => JSON.parse(sessionStorage.getItem('homelab.history')).last[id], id);
      if (first !== 'overview') throw new Error(`${id} starts on ${first}`);
    }
  } },
  { name: 'On a phone, each of Home\'s cards is one short row in its own colour: its icon, its name over its figure, and its mark at the right', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const cards = await homeCards(page);
    for (const c of cards) {
      if (Math.abs(c.name.left - c.figure.left) > 2 || c.figure.mid <= c.name.mid) throw new Error(`${c.id}: its figure isn't under its name: ${JSON.stringify([c.name, c.figure])}`);
      if (c.state.left < c.figure.right || c.box.left + c.box.width - c.state.right > 30) throw new Error(`${c.id}: its mark isn't at the right: ${JSON.stringify([c.figure, c.state])}`);
      if (c.name.left > 90) throw new Error(`${c.id}: its name starts at ${c.name.left}`);
      if (c.box.height > 115) throw new Error(`${c.id} is ${c.box.height}px high`);
    }
    if (new Set(cards.map((c) => c.mark)).size !== 3) throw new Error('the marks: ' + cards.map((c) => c.mark));
  } },
  { name: "On a phone, a stack's apps stay in their card, their words whole", screen: 'status', phone: ['companion', 'can-change'], mock: withOwnStack, run: async (page) => {
    await stackPage(page, 'cloud');
    const bad = await phoneFits(page, '#statusStore');
    const cut = await page.$$eval('.storeapp .muted', (l) => l.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => 'cut: ' + e.textContent));
    if (!(await page.$('.storeapp .muted'))) throw new Error('no apps on the page');
    if (bad.length || cut.length) throw new Error([...bad, ...cut].join('; '));
  } },
  { name: "On a phone, Connect apps' button sits under its app's name, not on it", screen: 'status', phone: ['companion', 'can-change'], mock: { wireLinks: wiredLinks }, run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 }); await page.click('#connect'); await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 8000 });
    const rows = await page.$$eval('#connectSheet .trouble', (l) => l.map((r) => { const n = r.querySelector('.connectname > strong'), g = document.createRange(); g.selectNodeContents(n); return [n.textContent, g.getBoundingClientRect().bottom, r.querySelector('.connectacts').getBoundingClientRect().top]; }));
    if (rows.length < 2) throw new Error('only ' + rows.length + ' rows');
    for (const [name, under, top] of rows) if (top < under) throw new Error(`${name}'s button at ${top}, its name down to ${under}`);
  } },
  { name: 'On a phone, a long name goes on to a second line, and the search shows no key to press', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    if (await page.isVisible('#statusFindKey')) throw new Error('a key to press, on a phone');
    await findApp(page, 'Nginx Proxy');
    const cut = await page.$$eval('.cattile .catname', (l) => l.filter((e) => e.checkVisibility() && (e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1)).map((e) => e.textContent));
    if (!(await page.isVisible('.cattile .catname:text-is("Nginx Proxy Manager")'))) throw new Error('Nginx Proxy Manager not found');
    if (cut.length) throw new Error('cut: ' + cut.join(', '));
  } },
  { name: "On a phone, Subscriptions' long names and Backups' rows keep to their own lines", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.click('#subTabCould', { timeout: 5000 });
    const over = await page.$$eval('#subNow .subrow', (l) => l.filter((r) => { const n = r.querySelector('strong').getBoundingClientRect(), b = r.getBoundingClientRect(); return n.top < b.top || n.bottom > b.bottom || r.querySelector('strong').scrollWidth > r.querySelector('strong').clientWidth + 1; }).map((r) => r.querySelector('strong').textContent));
    if (over.length) throw new Error('over its row, or cut: ' + over.join(', '));
    await toStatusPart(page, 'backups');
    await page.waitForSelector('#copiesCard tr.copy', { timeout: 5000 });
    if (await page.isVisible('#copiesCard tr.colhead')) throw new Error("the columns' headings, with no columns");
    const off = await page.$$eval('#copiesCard tr.copy', (l) => l.map((r) => { const at = (e) => { const g = document.createRange(); g.selectNodeContents(e); return g.getBoundingClientRect().left; }; const when = r.querySelector('td.when'); return Math.round(at(when.firstChild) - r.querySelector('td.name .appmark, td.name img').getBoundingClientRect().right); }).filter((d) => d < 4 || d > 16));
    if (off.length) throw new Error('when starts away from the name: ' + off.join(', '));
  } },
  { name: 'Settings on a phone that only looks: read, no Save', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    await phoneSettings(page, 'Alerts');
    await page.waitForSelector('#setting-QUIET_HOURS', { timeout: 3000 });
    if (await page.isEnabled('#setting-QUIET_HOURS input')) throw new Error('a switch to flip, on a phone that only looks');
    if (await page.isEnabled('#setting-QUIET_HOURS select >> nth=0')) throw new Error('an hour to pick, on a phone that only looks');
    if (await page.isVisible('#saveSettings')) throw new Error('Save on a phone that only looks');
  } },
  { name: 'Settings is not on a wall screen', screen: 'status', phone: ['companion', 'kiosk'], run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="settings"]')) throw new Error('Settings on a wall screen');
  } },
  { name: 'The phone: buttons, chevrons, folds and switches a finger can hit', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const size = (sel) => page.$eval(sel, (e) => { const r = e.getBoundingClientRect(); return [Math.round(r.width), Math.round(r.height)]; });
    const small = [];
    // The overview's category rows, then an app's tile on All apps: its button and its ⋯.
    { const [sw, sh] = await size('#statusPanelCard .ovrow'); if (sh < 40) small.push(`a category's row is ${sw}×${sh}`); }
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile .catbtn button', { timeout: 5000 });
    for (const [sel, w, h] of [['#statusPart .cattile .catbtn button', 0, 36], ['#statusPart .cattile .catmore', 40, 40]]) {
      const [sw, sh] = await size(sel);
      if (sw < w || sh < h) small.push(`${sel} is ${sw}×${sh}`);
    }
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#app input.switch', { timeout: 5000 });
    for (const [sel, w, h] of [['#shellNav button.back', 0, 40], ['#app input.switch', 51, 31]]) {
      const [sw, sh] = await size(sel);
      if (sw < w || sh < h) small.push(`${sel} is ${sw}×${sh}`);
    }
    if (small.length) throw new Error(small.join('; '));
  } },
  // A paired phone asks only what homelab serve answers (serve_phone_*.go's
  // phoneMethods; the mock refuses the rest as the companion does), and
  // Status shows no red error for it: neither the error bar nor Status's
  // own note. On an older computer's serve, without StatusBoard and
  // LastStatus (0.14.9 and earlier), Status still comes, from Status.
  ...[['', phoneMethods], [', from an older computer without StatusBoard', phoneMethods.filter((m) => m !== 'StatusBoard' && m !== 'LastStatus')]].map(([older, methods]) => ({ name: `The phone: Status shows no red error after pairing${older}`, screen: 'status', phone: ['companion'], mock: { phoneMethods: methods }, run: async (page) => {
    await findApp(page, '');
    await page.waitForTimeout(2500); // Status, its cards, and the reads after it
    const red = await page.evaluate(() => {
      const shown = (e) => e && !e.closest('[hidden]') && e.getClientRects().length > 0 && e.textContent.trim();
      const out = [];
      if (shown(document.getElementById('error'))) out.push('the error bar: ' + document.getElementById('error').textContent);
      const note = document.querySelector('#statusNote .card');
      if (shown(note)) out.push('Status’s note: ' + note.textContent);
      for (const e of document.querySelectorAll('#status *')) if (shown(e) && /not on the phone/.test(e.textContent) && !e.children.length) out.push(e.textContent);
      return out;
    });
    if (red.length) throw new Error(red.join('; ') + ' (refused: ' + (await page.evaluate(() => window.__MOCK.refused.join(', '))) + ')');
    if (!(await page.isVisible('#statusPart .cattile:has(.catname:text-is("Vaultwarden"))'))) throw new Error('Status did not come');
    // It asks nothing a phone is not served, but what an older computer lacks;
    // there the cards come one by one.
    const refused = [...new Set(await page.evaluate(() => window.__MOCK.refused))].filter((m) => methods.includes(m) || !['StatusBoard', 'LastStatus'].includes(m));
    if (refused.length) throw new Error('the phone asked what it is not served: ' + refused.join(', '));
    await toStatusPart(page, 'analytics');
  } })),
  { name: 'A read-only phone has no restart, stop, start, or switches', screen: 'status', phone: ['companion'], run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catbtn button:has-text("Open")', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#statusPart .cattile:has(.catname:text-is("Mealie")) .catbtn button:has-text("Start")')) throw new Error('Start shows on a read-only phone');
    // Settings only to read (#596's gap 6): every field locked, no Save.
    await page.click('nav button[data-screen="settings"]');
    // General: its time zone locked, no button, no People or Phones.
    await phoneSettings(page, 'General');
    await page.waitForSelector('#generalCard .genboard', { timeout: 5000 });
    if (await page.$$eval('#generalCard :is(input, select)', (l) => !l.length || l.some((i) => !i.disabled))) throw new Error("a control to change in General on a read-only phone");
    if (await page.locator('#generalCard button.small, #genPeople, #genPhones').filter({ visible: true }).count()) throw new Error('a button, People or Phones in General on a read-only phone');
    await phoneSettings(page, 'Alerts');
    await page.waitForSelector('#setting-QUIET_HOURS', { timeout: 5000 });
    if (await page.$$eval('#settingsForm input', (l) => l.some((i) => !i.disabled))) throw new Error('a setting to change on a read-only phone');
    if (await page.isVisible('#saveSettings')) throw new Error('Save on a read-only phone');
    await page.click('nav button[data-screen="status"]');
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#app.screen.active h1:text-is("Vikunja")', { timeout: 5000 });
    for (const sel of ['button:text-is("Restart")', 'button:text-is("Stop")', 'input.switch', 'button:has-text("Remove")']) {
      if (await page.isVisible(`#app ${sel}`)) throw new Error(sel + ' shows on a read-only phone');
    }
    await page.waitForSelector('#appSettings li:has-text("Tell me if it stops") .switchstate:text-is("On")');
  } },
  // Finances on a phone: only where it may see them; a phone allowed to
  // look has no way to change them; every view fits a phone.
  { name: 'The phone: no Finances until the phone may see them', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.waitForSelector('nav button[data-screen="status"]', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="finances"]')) throw new Error('Finances in the tab bar of a phone not allowed them');
    await page.evaluate(() => document.documentElement.classList.add('finances'));
    await page.click('nav button[data-screen="finances"]', { timeout: 2000 });
    await page.waitForSelector('#finances.active .fx-safe .fx-figure', { timeout: 5000 });
  } },
  { name: 'Send a report is in More… on the web page only', screen: 'status', run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    if (await page.isVisible('#sendReport')) throw new Error('Send a report shows on the Mac');
    if (await page.isVisible('#updateAllMenu')) throw new Error('Update apps is in the menu too on the Mac');
    await page.evaluate(() => document.documentElement.classList.add('companion'));
    await page.waitForSelector('#sendReport', { state: 'visible', timeout: 2000 });
    if (await page.isVisible('#phoneReport')) throw new Error('the report has a button of its own before one is made');
  } },
  // The owner, Dec 23: it stayed on Making the report…. Made, the button beside the menu is Share the report, for a tap of
  // its own (Safari opens its share sheet only from one); closed without sharing it's still there; shared, it goes.
  { name: 'Send a report counts while it works, then shares from its own tap', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.evaluate(() => {
      window.__shared = [];
      navigator.canShare = () => true;
      navigator.share = async (d) => { window.__shared.push(d.files[0].name); if (window.__shared.length === 1) throw new DOMException('closed', 'AbortError'); };
    });
    await page.click('#statusMore');
    await page.click('#sendReport');
    await page.waitForSelector('#phoneReport[disabled]:has-text("0:01")', { timeout: 4000 });
    await page.waitForSelector('#phoneReport:text-is("Share the report"):not([disabled])', { timeout: 5000 });
    if (await page.evaluate(() => window.__shared.length)) throw new Error('shared with no tap');
    await page.click('#phoneReport');
    await page.waitForFunction(() => window.__shared.length === 1);
    if ((await page.textContent('#phoneReport')) !== 'Share the report') throw new Error('gone though it was not shared');
    await page.click('#phoneReport');
    await page.waitForSelector('#phoneReport', { state: 'hidden', timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.calls.ReportLive)) !== 1) throw new Error('made more than once');
  } },
  { name: 'Send a report that fails says why and can be asked for again', screen: 'status', phone: ['companion'], mock: { reportError: 'the report took too long: try again in a few minutes' }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#sendReport');
    await page.waitForSelector(':text("the report took too long")', { timeout: 6000 });
    await page.waitForSelector('#phoneReport', { state: 'hidden', timeout: 4000 });
    await page.click('#statusMore');
    await page.waitForSelector('#sendReport:not([disabled])', { timeout: 2000 });
  } },
  // The owner, Dec 24: "perfect the Web UI". Home's top on a phone is one row (its name, Fix, Check now, ⋯), then the search.
  { name: 'On a phone, Home’s top is one row, with Update apps in ⋯', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#tiles .ovcard', { timeout: 5000 });
    await page.evaluate(() => { document.getElementById('fixIt').hidden = false; });
    const mid = (s) => page.locator(s).boundingBox().then((b) => b.y + b.height / 2);
    const [name, fix, check, more, find] = await Promise.all(['#status > .row.header h1', '#fixIt', '#checkNow', '#statusMore', '.statusfind'].map(mid));
    for (const y of [fix, check, more]) if (Math.abs(y - name) > 6) throw new Error(`not one row: ${[name, fix, check, more]}`);
    if (find < more + 20) throw new Error('the search is beside them');
    if (await page.isVisible('#updateAll')) throw new Error('Update apps still has a button of its own');
    await page.click('#statusMore');
    await page.click('#updateAllMenu');
    await page.waitForSelector('#cliPanel:not([hidden])', { timeout: 5000 });
  } },
  { name: 'On a phone a pop-up comes up from the bottom, as wide as the screen; on an iPad it stays in the middle', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const box = async (w, h) => { await page.setViewportSize({ width: w, height: h }); await page.waitForTimeout(400); return page.locator('#connectSheet, #cliPanel').filter({ visible: true }).first().boundingBox(); };
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#connect');
    await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 8000 });
    const phone = await box(390, 844);
    if (Math.abs(phone.x) > 1 || Math.abs(phone.width - 390) > 1 || Math.abs(phone.y + phone.height - 844) > 1) throw new Error('on a phone: ' + JSON.stringify(phone));
    const ipad = await box(820, 1180);
    if (ipad.x < 40 || ipad.y + ipad.height > 1100) throw new Error('on an iPad: ' + JSON.stringify(ipad));
  } },
  { name: 'On an iPad held upright, Home’s cards are one short row together, with its controls on the name’s row', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.waitForSelector('#statusMachine .antfig, #statusMac .antfig', { timeout: 5000 });
    const cards = await page.$$eval('#tiles .ovcard', (n) => n.map((x) => x.getBoundingClientRect().toJSON()));
    const top = Math.min(...cards.map((c) => c.top)), foot = Math.max(...cards.map((c) => c.bottom));
    if (cards.length !== 3 || foot - top > 120) throw new Error(`${cards.length} cards, ${foot - top} tall together`);
    const [name, more] = await Promise.all(['#status > .row.header h1', '#statusMore'].map((s) => page.locator(s).boundingBox()));
    if (Math.abs(name.y + name.height / 2 - more.y - more.height / 2) > 6) throw new Error('More… is on a row of its own');
  } },
  // An alert's button (internal/notify/actions.go) opens the app's page; Restart waits for a tap. An older alert's Show Logs does too.
  { name: 'The web page: an alert opens the app’s page, never a log, and its Restart asks first', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const open = (link) => page.goto(page.url().split('#')[0] + '#open=' + encodeURIComponent(link)).then(() => page.reload());
    await open('homelab://app/vikunja?do=logs');
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 8000 });
    await page.waitForSelector('#appLog .problems', { timeout: 5000 });
    if (await page.locator('[role=log], #logSheet').count()) throw new Error('a log opened');
    await open('homelab://app/vikunja?do=restart');
    await page.waitForSelector('.undonote:has-text("Restart Vikunja?")', { timeout: 8000 });
    const acted = () => page.evaluate(() => window.__MOCK.calls.AppAction || 0);
    if (await acted()) throw new Error('restarted without a tap');
    await page.click('.undonote .undobtn:text-is("Restart")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
  { name: 'The web page on a device that only looks: an alert’s Restart opens the app’s page and offers nothing', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.goto(page.url().split('#')[0] + '#open=' + encodeURIComponent('homelab://app/vikunja?do=restart'));
    await page.reload();
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 8000 });
    await page.waitForTimeout(700);
    if (await page.locator('.undonote').count()) throw new Error('Restart is offered on a device that only looks');
  } },
  { name: 'On a phone, an app’s page keeps each switch and button at the end of its row, and the copy sign beside the address', screen: 'app:vikunja', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#appUpdates li .updwhen', { timeout: 5000 });
    const rows = await page.$$eval('#appUpdates li, #appSettings li', (n) => n.filter((li) => [...li.querySelectorAll('.switch, button')].some((e) => e.checkVisibility() && !e.closest('.grow'))).map((li) => { const a = li.querySelector('.grow').getBoundingClientRect(), b = [...li.querySelectorAll('.switch, button, .muted')].filter((e) => e.checkVisibility() && !e.closest('.grow')).pop().getBoundingClientRect(); return { t: li.textContent.slice(0, 30), under: b.top >= a.bottom, gap: li.getBoundingClientRect().right - b.right }; }));
    if (rows.length < 3) throw new Error('rows: ' + JSON.stringify(rows));
    for (const r of rows) if (r.under || r.gap > 12) throw new Error(JSON.stringify(r));
    const [addr, sign] = await page.$eval('#app .addrline', (t) => [t.querySelector('a'), t.querySelector('.copyicon')].map((e) => e.getBoundingClientRect().toJSON()));
    if (sign.left > addr.right + 12 || Math.abs((sign.top + sign.bottom) - (addr.top + addr.bottom)) > 6) throw new Error('the copy sign is not beside the address');
    // It draws small, and a finger anywhere in 44×44 presses it.
    const miss = await page.$eval('#app .addrline .copyicon', (b) => { b.scrollIntoView({ block: 'center' }); const r = b.getBoundingClientRect(), x = r.right - 22, y = r.bottom + 4 - 22; return [[-21, 0], [21, 0], [0, -21], [0, 21]].map(([dx, dy]) => document.elementFromPoint(x + dx, y + dy)).filter((e) => e !== b).map((e) => e?.outerHTML.slice(0, 80) || 'nothing'); });
    if (miss.length) throw new Error('the copy sign is too small for a finger: ' + miss.join(' | '));
    if (await page.locator('#app .tiles.facts > .tile').first().locator('.sub button').count()) throw new Error('Copy is still under the address');
  } },
  { name: 'On a phone, Analytics’ apps are a table with their memory and CPU in columns', screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.clock.install();
    await page.evaluate(() => sessionStorage.clear());
    await page.waitForSelector('#tiles .ovcard', { timeout: 5000 });
    await toStatusPart(page, 'analytics');
    await page.clock.runFor(25000);
    await page.waitForSelector('.anttable tbody tr', { timeout: 15000 });
    const cols = await page.$$eval('.anttable tr', (rows) => rows.map((r) => [...r.children].filter((c) => c.checkVisibility()).map((c) => Math.round(c.getBoundingClientRect().right)).join()));
    if (new Set(cols).size !== 1 || cols[0].split(',').length !== 4) throw new Error('its columns: ' + [...new Set(cols)].join(' | '));
    if (await page.locator('#statusPart h1').evaluate((h) => h.getBoundingClientRect().width > 2)) throw new Error('Analytics is named twice: in the menu and under it');
  } },
  { name: "With the runtime down, a phone that only looks says so, with no Start and no command", screen: 'status', phone: ['companion'], mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    await page.waitForSelector('#statusNote .notice strong:has-text("OrbStack isn’t running")', { timeout: 5000 });
    if (await page.isVisible('#statusNote .notice button')) throw new Error('a Start button on the phone');
    if (!(await page.isVisible('#statusNote .notice :text("Start it on the computer.")'))) throw new Error('no word on where to start it');
    if (await page.isVisible('#statusNote .notice :text("open -a")')) throw new Error('a command to type, on a phone');
    // What stopped comes before what is left to set up, and no card says only a dash.
    if (await page.isVisible('#setupOnStatus > *')) throw new Error('Finish setting up, over what stopped');
    if (await page.locator('#tiles h2:text-is("Updates")').count()) throw new Error('an Updates card with nothing to say');
    if (!/Can’t read/.test(await page.textContent('#statusMachine'))) throw new Error("this machine's card: " + await page.textContent('#statusMachine'));
  } },
  { name: 'With the runtime down, a phone allowed to make changes starts it, and the apps come back', screen: 'status', phone: ['companion', 'can-change'], mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    const start = page.locator('#statusNote .notice button:text-is("Start OrbStack")');
    await start.waitFor({ timeout: 5000 });
    if (await page.isVisible('#statusNote .notice :text("open -a")')) throw new Error('a command to type, on a phone');
    await assertCleanLayout(page);
    await page.evaluate(() => { window.go.main.App.StartRuntime = async () => { window.__MOCK.started = true; window.__MOCK.statusError = ''; }; });
    await start.click();
    await page.waitForSelector(homeRows, { timeout: 10000 });
    if (!(await page.evaluate(() => window.__MOCK.started))) throw new Error('Start asked the computer for nothing');
    if (await page.isVisible('#statusNote .notice')) throw new Error('the notice stayed after the runtime answered');
  } },
  ...[['can-change', true], ['kiosk', false]].map(([kind, may]) => ({ name: `No apps yet, on ${may ? 'a phone allowed to make changes: Find an app opens All apps' : 'a wall screen: no button'}`, screen: 'status', phone: ['companion', kind], mock: { status: { ...status, apps: [], savings: 0 } }, run: async (page) => {
    await page.waitForSelector('#statusEmpty:has-text("No apps yet")', { timeout: 5000 });
    const find = page.locator('#statusEmpty button:text-is("Find an app")');
    if (await find.isVisible() !== may) throw new Error(may ? 'no way to add the first app' : 'a wall screen offers to add apps');
    if (!may) return;
    await assertCleanLayout(page);
    await find.click();
    await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 });
  } })),
  { name: 'With the runtime down, the web page on an iPad says so first, not what is left to set up', screen: 'status', phone: ['companion', 'can-change'], mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 });
    await page.waitForSelector('#statusNote .notice strong:has-text("OrbStack isn’t running")', { timeout: 5000 });
    if (await page.isVisible('#setupOnStatus > *')) throw new Error('Finish setting up, over what stopped');
  } },
  { name: 'Kiosk mode shows Status only, without buttons', screen: 'status', run: async (page) => {
    await page.evaluate(() => document.documentElement.classList.add('companion', 'kiosk'));
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('nav')) throw new Error('the sidebar shows');
    const buttons = await page.evaluate(() => [...document.querySelectorAll('main button')].filter((b) => b.offsetParent).map((b) => b.textContent.trim() || b.title));
    if (buttons.length) throw new Error('buttons show: ' + buttons.join(', '));
    if (!(await page.isVisible('#tiles'))) throw new Error('the tiles are hidden');
  } },
  // A wall screen allowed the money card (companion.js marks it wallcard) shows it above the tiles: the next payday and
  // who is paid, what is left after its bills, and the next 3 bills, still with no button; with Finances hiding amounts,
  // the card says $••• for each. A screen not allowed it never asks for it.
  ...[[false, 'shows it'], [true, 'with its amounts hidden']].map(([hidden, what]) => ({ name: `Kiosk mode: the money card ${what}`, screen: 'status', phone: ['companion', 'kiosk'],
    mock: hidden ? { wall: { payday: '2026-11-06', who: ['Alex', 'Jordan'], left: 0, hidden: true, currency: 'USD', bills: [{ name: 'Mortgage', institution: 'wellsfargo', date: '2026-11-01', amount: 0 }] } } : {}, run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.calls.FinancesWall)) throw new Error('a screen not allowed the card asked for it');
    if (await page.isVisible('#wallCard')) throw new Error('the card shows on a screen not allowed it');
    await page.evaluate(() => { document.documentElement.classList.add('wallcard'); window.__emit('status:changed', window.__MOCK.status); });
    await page.waitForSelector('#wallCard:not([hidden]) .wallcard:has-text("Next payday")', { timeout: 5000 });
    const text = await page.textContent('#wallCard');
    if (hidden) {
      if (/\$\d/.test(text) || !text.includes('$•••') || !text.includes('Alex and Jordan')) throw new Error(`the hidden card says: ${text}`);
    } else {
      for (const want of ['Alex', 'Left after its bills', '$739.77', 'Mortgage', '$1,845.00', 'Netflix', 'Internet']) if (!text.includes(want)) throw new Error(`no "${want}" in: ${text}`);
    }
    const tiles = await page.evaluate(() => document.getElementById('wallCard').compareDocumentPosition(document.getElementById('tiles')) & Node.DOCUMENT_POSITION_FOLLOWING);
    if (!tiles) throw new Error('the card is not above the tiles');
    const buttons = await page.evaluate(() => [...document.querySelectorAll('main button')].filter((b) => b.offsetParent).map((b) => b.textContent.trim() || b.title));
    if (buttons.length) throw new Error('buttons show: ' + buttons.join(', '));
  } })),
  // The owner, Dec 10: on the web page too, no line across the top; Home's count, in the tab bar on a phone and in the
  // sidebar on an iPad or a laptop, says a stopped app in amber and names it; an unwell one turns it red.
  ...[[390, 844], [1180, 820]].map(([w, h]) => ({ name: `The web page at ${w}: Home's count names a stopped app, and no line across the top`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 8000 });
    await page.waitForTimeout(300);
    let c = await homeCount(page);
    if (c.line || c.openHome) throw new Error('the line across the top is on the web page');
    if (!c.shown || c.tone !== 'warn' || c.title !== 'Mealie: Stopped' || c.label !== '1 needs a look: Mealie' || c.name !== null) throw new Error(JSON.stringify(c));
    const inside = await page.evaluate(() => { const el = document.getElementById('statusCount'), r = el.getBoundingClientRect(), b = el.closest('button').getBoundingClientRect(); return r.left >= b.left - 1 && r.right <= b.right + 1 && r.top >= b.top - 1 && r.bottom <= b.bottom + 1 && r.right <= innerWidth; });
    if (!inside) throw new Error('the count runs past Home');
    await page.evaluate(() => window.__emit('status:changed', { status: { ...window.__MOCK.status, apps: window.__MOCK.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, health: 'unhealthy' } : a)) } }));
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '2', null, { timeout: 5000 });
    c = await homeCount(page);
    if (c.tone !== 'bad') throw new Error('an unwell app left the count ' + c.tone);
  } })),
  // The owner (Dec 24): "perfect the Web UI". Backups had a title and no way to Home's other pages but the tab bar.
  { name: "On a phone, Backups has Home's page menu, and says once why a copy was skipped", screen: 'backups', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#backupChips .sidedropbtn:has-text("Backups")', { timeout: 5000 });
    const title = await page.locator('#backups h1').evaluate((e) => e.parentElement.getBoundingClientRect().width);
    if (title > 1) throw new Error('the title is still drawn beside the menu');
    const row = page.locator('#backupRows tr.copy.stale').first();
    if (((await row.innerText()).match(/Stopped/g) || []).length !== 1) throw new Error('Stopped: ' + await row.innerText());
    const off = await row.evaluate((tr) => { const a = tr.querySelector('td.go').getBoundingClientRect(), r = tr.getBoundingClientRect(); return Math.abs((a.top + a.bottom) / 2 - (r.top + r.bottom) / 2); });
    if (off > 3) throw new Error(`the arrow is ${off}px off the row's middle`);
    await page.click('#backupChips .sidedropbtn');
    await page.click('#backupChips .sidemenulist button[data-key="analytics"]');
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("Analytics")', { timeout: 5000 });
    if (await page.locator('#backupChips').isVisible()) throw new Error('two menus');
  } },
  // Safari's toolbar shrinks as it likes: a page of 100% kept the height it had with the toolbar in full, and left a white band.
  ...[[1180, 820, 'On an iPad'], [390, 844, 'On a phone']].map(([w, h, who]) => ({ name: `${who} the page is as tall as what Safari shows, and never slides itself`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    // Chromium has no toolbar to tell the two apart, so the rule itself is read: the last height of the page's body.
    const css = readFileSync(join(here, '../../../web/dist/style.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
    const last = [...css.matchAll(/^[^\n{]*\bbody *\{[^}]*?\bheight:([^;}]+)[^}]*\}/gm)].at(-1)?.[0] || '';
    if (!/^html\.companion, html\.companion body \{.*height:calc\(100dvh [^;}]*\}$/.test(last.replace(/; \}$/, '}'))) throw new Error('its height: ' + last);
    const got = await page.evaluate(() => { scrollTo(0, 500); return { slid: scrollY, over: document.documentElement.scrollHeight - innerHeight, short: innerHeight - document.body.getBoundingClientRect().height }; });
    if (got.slid || got.over > 0 || Math.abs(got.short) > 1) throw new Error(JSON.stringify(got));
  } })),
  { name: 'On an iPad, Backups keeps its title, with no page menu over it', screen: 'backups', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.waitForSelector('#backupRows tr.copy', { timeout: 5000 });
    if (await page.locator('#backupChips').isVisible() || !(await page.locator('#backups h1').isVisible())) throw new Error('the phone\'s menu on an iPad');
    if (((await page.locator('#backupRows tr.copy.stale').first().innerText()).match(/Stopped/g) || []).length !== 1) throw new Error('Stopped, not once');
  } },
  { name: 'On a phone, Setup goes back to Settings', screen: 'setup', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#shellNav button.back:has-text("Settings")', { timeout: 5000 });
    await page.waitForSelector('#settings.active .frontlist', { timeout: 5000 });
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.click('#settingsNav .pagebtn, #settings .pagebtn', { timeout: 5000 });
  } },
  // A folding phone (iPhone Duo, in Safari's sizes): one phone's page closed, its bar at the side when turned, two columns open.
  ...['companion', 'finances'].map((who) => ({ name: `A folding phone: the bar at the side when it is turned, two columns when it is open${who === 'finances' ? ', in Finances' : ''}`, screen: who === 'finances' ? 'finances' : 'status', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    const at = async (width, height) => {
      await page.setViewportSize({ width, height }); await page.waitForTimeout(350);
      return page.evaluate(() => {
        const nav = [...document.querySelectorAll('nav')].find((n) => n.checkVisibility()).getBoundingClientRect(), main = document.querySelector('main').getBoundingClientRect();
        const cols = (sel) => new Set([...document.querySelectorAll(sel)].filter((e) => e.checkVisibility()).map((e) => Math.round(e.getBoundingClientRect().left))).size;
        return { left: nav.right <= main.left + 1 && nav.height > innerHeight - 2, side: nav.left >= main.right - 1 && nav.height > innerHeight - 2, foot: nav.top >= main.bottom - 1 && nav.width > innerWidth - 2, room: Math.round(main.height), over: document.documentElement.scrollWidth - innerWidth, tiles: cols('#tiles > *'), rows: cols('#statusPanelCard .ovrows > li'), cards: cols('#finances .fx-board > .fx-widget') };
      });
    };
    const said = (m, what) => { throw new Error(`${what}: ${JSON.stringify(m)}`); };
    const home = who !== 'finances';
    let m = await at(382, 580);
    if (!m.foot || m.side || (home ? m.tiles !== 1 || m.rows !== 1 : m.cards !== 1)) said(m, 'closed');
    m = await at(594, 368);
    if (!m.side || m.foot || m.room < 366 || m.over > 0) said(m, 'turned');
    // Spending's cards pair up; Today's are lists, each the full width (finances-dashboard.mjs checks those).
    if (!home) await page.click('#finRoot .fx-payviews button:text-is("Spending")', { timeout: 5000 });
    m = await at(669, 867);
    if (!m.foot || m.side || m.over > 0 || (home ? m.tiles !== 3 || m.rows !== 2 : m.cards !== 2)) said(m, 'open');
    // A wider phone turned, or an iPad, has the sidebar: no bar at its foot.
    m = await at(951, 585);
    if (m.foot || m.side || !m.left || m.over > 0) said(m, 'open and turned');
    // Safari's Vertical Tabs take their width from the page, half of the open screen is a closed phone's: whole at each.
    for (const [w, h] of [[540, 368], [617, 867], [899, 585], [701, 585], [385, 571]]) { m = await at(w, h); await assertCleanLayout(page, {}); if (m.over > 0 || [m.foot, m.side, m.left].filter(Boolean).length !== 1) said(m, `${w}×${h}`); }
  } })),
  // Safari 27.3 shrinks the page to what the keyboard leaves (index.html, interactive-widget): the bar isn't lifted over the keys.
  { name: 'On a phone, the bar is under the keyboard while something is typed, and back after', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    if (!(await page.getAttribute('meta[name=viewport]', 'content')).includes('interactive-widget=resizes-content')) throw new Error('the page does not make room for the keyboard');
    await page.setViewportSize({ width: 382, height: 580 });
    const bar = () => page.locator('nav').first().isVisible();
    if (!(await bar())) throw new Error('no bar to start with');
    await page.locator('main input[type=search]:visible, main input[placeholder*="Find"]:visible').first().click();
    await page.setViewportSize({ width: 382, height: 300 });
    if (await bar()) throw new Error('the bar stands on the keyboard');
    await page.evaluate(() => document.activeElement.blur());
    await page.setViewportSize({ width: 382, height: 580 });
    if (!(await bar())) throw new Error('the bar did not come back');
  } },
  // The owner, Jan 1: on the Home Screen the bar stood in the middle of the screen, as if the keyboard were still open.
  { name: 'From the Home Screen, the page is whole again once the keyboard has gone, though the phone keeps the smaller height', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const tall = () => page.evaluate(() => Math.round(document.body.getBoundingClientRect().height));
    const size = (height, width = 382) => page.setViewportSize({ width, height });
    const settled = (want, what) => page.waitForFunction((h) => Math.abs(document.body.getBoundingClientRect().height - h) < 2, want, { timeout: 3000 }).catch(async () => { throw new Error(`${what}: ${await tall()}, not ${want}`); });
    const type = async () => { await size(580); await settled(580, 'before'); await page.locator('main input[type=search]:visible, main input[placeholder*="Find"]:visible').first().click(); await size(300); await settled(300, 'typing'); };
    // In Safari the toolbar comes and goes: what it shows is the height, whatever it was.
    await type();
    await page.evaluate(() => document.activeElement.blur());
    await page.waitForTimeout(900);
    if (await tall() !== 300) throw new Error('in Safari the page is taller than what shows: ' + await tall());
    await page.evaluate(() => Object.defineProperty(navigator, 'standalone', { value: true }));
    await type();
    await page.evaluate(() => document.activeElement.blur());
    await settled(580, 'after the keyboard');
    const foot = await page.evaluate(() => document.querySelector('nav').getBoundingClientRect().bottom);
    if (Math.abs(foot - 580) > 2) throw new Error(`the bar ends at ${foot}`);
    // The phone says its real height later, or is turned, or typed on again: that is the height.
    await size(580); await settled(580, 'once it has said so');
    await page.waitForTimeout(2200);
    await size(400); await settled(400, 'a smaller window');
    await type(); await page.evaluate(() => document.activeElement.blur()); await settled(580, 'again');
    await size(382, 580); await settled(382, 'turned');
    // With bigger text, the same.
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.2'));
    const foot2 = () => page.evaluate(() => Math.round(document.querySelector('nav').getBoundingClientRect().bottom));
    await size(580); await page.waitForTimeout(100); const was = await foot2();
    await page.locator('main input[type=search]:visible, main input[placeholder*="Find"]:visible').first().click(); await size(300);
    await page.evaluate(() => document.activeElement.blur()); await page.waitForTimeout(1000);
    if (await foot2() !== was) throw new Error(`bigger text: the bar ends at ${await foot2()}, not ${was}`);
  } },
  { name: 'A field’s ring is the app’s own colour, not the browser’s', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    const ring = await page.evaluate(() => ['text', 'password', 'number', 'select', 'textarea'].map((t) => {
      const e = document.createElement(/select|textarea/.test(t) ? t : 'input'); if (e.tagName === 'INPUT') e.type = t;
      document.querySelector('#settings').append(e); e.focus();
      const probe = document.createElement('i'); probe.style.color = 'var(--accent)'; document.body.append(probe);
      const cs = getComputedStyle(e), out = [t, cs.outlineStyle, cs.outlineColor === getComputedStyle(probe).color]; e.remove(); probe.remove(); return out.join(' ');
    }).filter((x) => !/ solid true$/.test(x)));
    if (ring.length) throw new Error(ring.join('; '));
  } },
  // The owner, Dec 24: every version of the app on every phone. A stack's name broke in the middle of a word, a paired
  // device's lists were cut, an app's facts had a line down the left, and Update stood alone on the left.
  ...[
    ['A stack you made', (page) => page.$eval('.storehead h1', (h) => { const r = document.createRange(); r.selectNodeContents(h); return new Set([...r.getClientRects()].map((q) => Math.round(q.top))).size === 1 ? '' : 'the name is broken in two'; })],
    ['Settings › Devices', async (page) => { for (const shut = page.locator('#phonesCard .devicegear[aria-expanded="false"]'); await shut.count();) await shut.first().click(); return page.$$eval('#phonesCard .deviceset select', (l) => { const c = document.createElement('canvas').getContext('2d');
      return l.filter((e) => { if (!e.offsetParent) return !(e.disabled && e.matches('.untilpick')); const cs = getComputedStyle(e); c.font = `${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`; return c.measureText(e.selectedOptions[0].text).width > e.clientWidth - parseFloat(cs.paddingLeft) - 16; }).map((e) => e.selectedOptions[0].text + ' is cut').join(', ') || (l.length ? '' : 'no devices'); }); }],
    ['Settings › This Mac, an update waiting', (page) => page.$eval('#updateWizard', (b) => { const r = b.closest('li').getBoundingClientRect(); return r.right - b.getBoundingClientRect().right < 24 ? '' : 'Update stands away from the right'; })],
  ].map(([label, wrong]) => { const [, screen, go, extra] = webLayoutScreens.find((x) => x[0] === label);
    return { name: `On the smallest phone, and on its side: ${label}`, screen, phone: ['companion', 'can-change'], ...extra, run: async (page) => {
      await page.setViewportSize({ width: 390, height: 844 }); await go(page);
      for (const [width, height] of [[390, 844], [320, 568], [844, 390]]) {
        await page.setViewportSize({ width, height });
        await assertCleanLayout(page, { primaries: 2 });
        const said = await wrong(page); if (said) throw new Error(`${width}×${height}: ${said}`);
      }
    } }; }),
];
