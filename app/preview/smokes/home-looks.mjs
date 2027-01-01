// Home's smokes: how every screen looks and moves: keyboard, contrast, motion, each system, Back and Forward, breadcrumbs.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { host, otherContainers, pageMock, status, update, ownAddresses } from '../fixtures/home.mjs';
import { movingNow } from '../fixtures/browser.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { cardSays, findApp, homeRows, openAppPage, pickScreen, settingsPage, toBackups, toStatusPart } from '../fixtures/steps.mjs';
import { finAt, finTab } from '../fixtures/steps-finances.mjs';
import { tidyItem, tidyTab } from '../fixtures/steps-library.mjs';

// Quits and opens again: what the app kept (it must have kept each of keys) handed to the page that opens. Under load this
// browser drops a file:// page's storage as it reloads (Dec 22: about one reload in eight, the app's code or not).
const reopen = async (page, keys) => {
  const kept = await page.evaluate(() => ({ ...localStorage }));
  for (const k of keys) if (!(k in kept)) throw new Error(`${k} is not kept`);
  await page.addInitScript((all) => { for (const [k, v] of Object.entries(all)) localStorage.setItem(k, v); }, kept);
  await page.reload();
};

export const homeLooksSmokes = [
  // The owner, Dec 23: a double-click along the window's top fills the screen, as in other Mac apps. Over the sidebar and
  // over the page, not on a tab or a row, nor lower down; and never on Windows or Linux, whose title bar is their own.
  ...['MacIntel', 'Win32'].map((platform) => ({ name: `A double-click along the top of the window (${platform})`, screen: 'status', mock: { statusOpen: '', platform }, run: async (page) => {
    const clicks = () => page.evaluate(() => window.__MOCK.titleClicks || 0);
    const want = async (n, where) => { await page.waitForTimeout(120); if ((await clicks()) !== n) throw new Error(`${where}: asked ${await clicks()} times, not ${n}`); };
    const mac = platform === 'MacIntel' ? 1 : 0;
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await page.mouse.dblclick(150, 20);
    await want(mac, 'over the sidebar');
    const main = await page.$eval('main', (m) => { m.scrollTop = 300; const r = m.getBoundingClientRect(); return r.left + r.width / 2; });
    await page.mouse.dblclick(main, 12);
    await want(2 * mac, 'over the page, scrolled');
    const row = await page.$eval('#statusSide button', (b) => { const r = b.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; });
    await page.mouse.dblclick(row.x, row.y);
    await want(2 * mac, 'on a row');
    await page.mouse.dblclick(150, 500);
    await want(2 * mac, 'below the rows');
  } })),
  // The owner, Dec 18: no breadcrumb bar. A page from the sidebar has none at all; a page reached from another has one
  // button back to it, "‹ Security", which stays put as the page scrolls. Back and Forward through where the window has
  // been stay on the keys. Home → Security → Vaultwarden → ‹ Security → ⌘[ → ⌘].
  { name: 'The shell bar: nothing on the sidebar\'s pages, one ‹ back to where a page was reached from, history on the keys', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    const bar = '#shellNav';
    const empty = async (where) => { if ((await page.$eval(bar, (b) => b.childElementCount)) !== 0) throw new Error(`${where}: the bar shows ${await page.textContent(bar)}`); };
    const keys = (await page.evaluate(() => /Mac/.test(navigator.platform))) ? ['Meta+BracketLeft', 'Meta+BracketRight'] : ['Alt+ArrowLeft', 'Alt+ArrowRight'];
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await empty('Home');
    await page.click('#statusSide button[data-key="security"]');
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="security"]', { timeout: 5000 });
    await empty('Security');
    await page.click('#statusPart :text-is("Vaultwarden")');
    await page.waitForSelector('#app h1:has-text("Vaultwarden")', { timeout: 5000 });
    const back = `${bar} button.back`;
    if ((await page.textContent(back)).trim() !== 'Security') throw new Error(`Vaultwarden's back: ${await page.textContent(bar)}`);
    // One button: no Forward, no trail of every step, no page name beside it.
    if (await page.locator(`${bar} .fwd, ${bar} ol, ${bar} .crumb`).count()) throw new Error('the bar still has a trail or Forward: ' + (await page.innerHTML(bar)));
    if ((await page.locator('#statusPart .crumbs, #appPage .crumbs, #finRoot .crumbs').count()) !== 0) throw new Error('a page draws its own crumbs');
    const spot = () => page.$eval(back, (b) => { const x = b.getBoundingClientRect(); return [Math.round(x.x), Math.round(x.y)].join(','); });
    const before = await spot();
    await page.evaluate(() => { document.querySelector('main').scrollTop = 400; });
    await page.waitForTimeout(100);
    if ((await spot()) !== before) throw new Error(`scrolled, ‹ moved: ${await spot()} from ${before}`);
    await page.click(back);
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="security"]', { timeout: 5000 });
    await empty('back on Security');
    // ‹ went up a step; the keys go through history: back to Vaultwarden's page, then forward to Security again.
    await page.keyboard.press(keys[0]);
    await page.waitForSelector('#app.active h1:has-text("Vaultwarden")', { timeout: 5000 });
    await page.keyboard.press(keys[1]);
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="security"]', { timeout: 5000 });
    await empty('Forward to Security');
  } },
  // The sidebar (the owner, Dec 18): its right edge drags it wider or narrower, within bounds, kept after quitting (this
  // computer's, never .env), and a double-click puts the default back; Home's categories fold under Categories, kept too;
  // Settings stays at its foot, never scrolled away; each name on one line.
  // The owner, Dec 21: "Media automation" was sliced in half above Settings.
  { name: 'The sidebar: its list fades where more waits past an edge, and only there', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const last = page.locator('#statusSide .sidemenulist button').last();
    await last.waitFor({ timeout: 8000 });
    const box = page.locator('nav > .navbody');
    const is = async (more, why) => {
      await page.waitForFunction((m) => (document.querySelector('nav > .navbody').dataset.more || '') === m, more, { timeout: 3000 }).catch(async () => { throw new Error(`${why}: fades "${await box.getAttribute('data-more')}", not "${more}"`); });
      const mask = await box.evaluate((b) => getComputedStyle(b).maskImage);
      if ((mask !== 'none') !== !!more) throw new Error(`${why}: the mask is ${mask}`);
    };
    await is('', 'all of it fits');
    const [l, s] = [await last.boundingBox(), await page.locator('nav > button[data-screen="settings"]').boundingBox()];
    if (l.y + l.height > s.y) throw new Error('the last category is under Settings at 1280×800');
    await page.setViewportSize({ width: 1024, height: 560 });
    await is('below', 'a short window');
    await box.evaluate((b) => { b.scrollTop = 40; });
    await is('above below', 'scrolled part way');
    await box.evaluate((b) => { b.scrollTop = b.scrollHeight; });
    await is('above', 'scrolled to the end');
    // Folded away, everything fits again.
    await page.click('#statusSide .sidefoldhead');
    await is('', 'Categories folded');
  } },
  // An iPhone held sideways has room for a few rows: the open page's own is never one of those half gone in the fade.
  { name: 'The web page on an iPhone held sideways: the open page’s row is clear of the fade, and a list scrolled by hand stays', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 844, height: 390 });
    const rows = '#settingsSide .pagebtn';
    await page.waitForSelector(rows, { timeout: 8000 });
    const clear = () => page.evaluate(() => {
      const box = document.querySelector('nav > .navbody'), b = box.getBoundingClientRect(), r = box.querySelector('.pagebtn.active').getBoundingClientRect(), more = box.dataset.more || '';
      return r.top >= b.top + (more.includes('above') ? 43 : -1) && r.bottom <= b.bottom - (more.includes('below') ? 43 : -1);
    });
    for (const k of await page.$$eval(rows, (l) => l.map((e) => e.dataset.page))) {
      await page.evaluate(([q, key]) => [...document.querySelectorAll(q)].find((e) => e.dataset.page === key).click(), [rows, k]);
      await page.waitForSelector(`#settingsSide .pagebtn.active[data-page="${k}"]`, { timeout: 3000 });
      await page.waitForTimeout(60);
      if (!await clear()) throw new Error(k + ' is open, its row in the fade');
    }
    await page.evaluate(() => { document.querySelector('nav > .navbody').scrollTop = 0; });
    await page.waitForTimeout(150);
    if (await page.evaluate(() => document.querySelector('nav > .navbody').scrollTop)) throw new Error('the list scrolled by hand went back');
  } },
  // The owner, Dec 22: customize the sidebar and move it, everywhere in the app.
  { name: 'The sidebar, customized in place: rows dragged, hidden and kept, by hand and by keys, Reset puts them back', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const menu = () => page.$$eval('#statusSide .finmenuitem', (bs) => bs.map((b) => b.dataset.key));
    const rows = () => page.$$eval('#sideEdit .siderow', (ls) => ls.map((l) => l.dataset.key));
    const eq = (a, b, why) => { if (JSON.stringify(a) !== JSON.stringify(b)) throw new Error(`${why}: ${a.join(' ')}, not ${b.join(' ')}`); };
    await page.waitForSelector('#statusSide [data-key="media"]', { timeout: 8000 });
    const usual = await menu();
    if (await page.locator('#sideEdit .siderow').count()) throw new Error('rows to drag before Customize');
    await page.hover('#statusSide [data-key="backups"]');
    const clear = await page.evaluate(() => { const r = document.createRange(); r.selectNodeContents(document.getElementById('foot')); return document.querySelector('.sideeditbtn .icon').getBoundingClientRect().left - r.getBoundingClientRect().right; });
    if (clear < 3) throw new Error(`its button is ${clear}px from the foot's words`);
    // Straight under the calculator, not out at the sidebar's edge (Dec 26).
    const ends = await page.evaluate(() => ['.sideeditbtn .icon', 'nav .calcopen .icon'].map((s) => document.querySelector(s).getBoundingClientRect().right));
    if (Math.abs(ends[0] - ends[1]) > 0.5) throw new Error(`its icon ends at ${ends[0]}, the calculator's at ${ends[1]}`);
    await page.click('.sideeditbtn');
    await page.waitForSelector('#sideEdit .siderow');
    eq(await rows(), usual, 'the editor lists the menu');
    if (await page.isVisible('#statusSide')) throw new Error('the menu shows beside its editor');
    if (await page.isVisible('nav > #foot')) throw new Error('the foot shows under Done');
    if (await page.locator('#sideEdit [aria-label="Show Overview"]').count()) throw new Error('Overview can be hidden');
    // Backups dragged up over All apps, by its name.
    const at = (k) => page.locator(`#sideEdit .siderow[data-key="${k}"] .siderowname`).boundingBox();
    const a = await at('backups'), b = await at('find');
    await page.mouse.move(a.x + 50, a.y + a.height / 2); await page.mouse.down();
    await page.mouse.move(a.x + 50, b.y + 4, { steps: 12 });
    if (!(await page.locator('#sideEdit .siderow.held[data-key="backups"]').count())) throw new Error('the dragged row is not lifted');
    await page.mouse.up();
    const moved = ['overview', 'backups', ...usual.filter((k) => !['overview', 'backups'].includes(k))];
    eq(await rows(), moved, 'dragged');
    if (await page.locator('#sideEdit .siderow.held').count()) throw new Error('still lifted after the drop');
    // A category moves among the categories alone; by keys, its handle keeps the focus.
    await page.focus('#sideEdit .sidehandle[data-key="media"]');
    await page.keyboard.press('ArrowUp');
    const i = moved.indexOf('media'); [moved[i - 1], moved[i]] = [moved[i], moved[i - 1]];
    eq(await rows(), moved, 'by keys');
    if ((await page.evaluate(() => document.activeElement.dataset.key)) !== 'media') throw new Error('the focus left the row moved');
    await page.click('#sideEdit [aria-label="Show Subscriptions"]');
    if ((await page.getAttribute('#sideEdit [aria-label="Show Subscriptions"]', 'aria-pressed')) !== 'false') throw new Error('its eye does not say hidden');
    await page.click('.sidedone');
    await page.waitForSelector('#sideEdit .siderow', { state: 'detached' });
    const kept = moved.filter((k) => k !== 'subscriptions');
    eq(await menu(), kept, 'after Done');
    await reopen(page, ['homelab.sidebar']);
    await page.waitForSelector('#statusSide [data-key="media"]', { timeout: 8000 });
    eq(await menu(), kept, 'after quitting');
    // Reset, then Escape to close: the usual rows, nothing kept, the focus on the button that opened it.
    await page.hover('#statusSide [data-key="backups"]');
    await page.click('.sideeditbtn');
    await page.click('.sidereset');
    eq(await rows(), usual, 'after Reset');
    if (!(await page.isDisabled('.sidereset'))) throw new Error('Reset offered with nothing to reset');
    await page.focus('#sideEdit .sidehandle');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#sideEdit .siderow', { state: 'detached' });
    eq(await menu(), usual, 'after Reset and Escape');
    if (await page.evaluate(() => localStorage.getItem('homelab.sidebar'))) throw new Error('something is still kept');
    if (!(await page.evaluate(() => document.activeElement.classList.contains('sideeditbtn')))) throw new Error('Escape lost the focus');
  } },
  { name: 'The sidebar, customized in Library, Finances and Settings: each its own rows, a search shows the hidden page', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const first = (sel) => page.$$eval(sel, (bs) => bs.map((b) => b.textContent.trim().replace(/\d+$/, '')));
    for (const [screen, sel, name] of [['tidy', '#tidyMenu .finmenuitem', 'Movies'], ['finances', '#finMenu .finmenuitem:not(.sub)', 'Goals'], ['settings', '#settingsNav .pagebtn', 'Alerts']]) {
      await page.click(`nav > button[data-screen="${screen}"]`);
      await page.waitForSelector(sel, { timeout: 8000 });
      await page.locator(sel, { hasText: name }).first().waitFor({ timeout: 8000 });
      const was = await first(sel);
      await page.hover(sel);
      await page.click('.sideeditbtn');
      const row = page.locator('#sideEdit .siderow', { has: page.locator('.siderowname', { hasText: new RegExp(`^${name}$`) }) });
      await row.locator('.sidehandle').focus();
      await page.keyboard.press('ArrowUp');
      await page.locator('#sideEdit .siderow .sideeye').last().click();
      const gone = (await page.locator('#sideEdit .siderow.off .siderowname').textContent()).trim();
      await page.click('.sidedone');
      const now = await first(sel), want = [...was], i = want.indexOf(name);
      [want[i - 1], want[i]] = [want[i], want[i - 1]];
      if (now.join('|') !== want.filter((n) => n !== gone).join('|')) throw new Error(`${screen}: ${now.join(', ')}, not ${want.join(', ')} without ${gone}`);
      if (screen === 'settings') {
        await page.fill('#settingsSearch', 'a');
        await page.waitForFunction((n) => [...document.querySelectorAll('#settingsNav .pagebtn')].some((b) => b.dataset.page === n), gone, { timeout: 3000 });
        await page.fill('#settingsSearch', '');
      }
    }
    // Open on one screen, it follows to the next, each with its own rows.
    await page.hover('#settingsNav .pagebtn');
    await page.click('.sideeditbtn');
    // Settings' search stays with its list: it came over the page, on top of its first row.
    await page.waitForSelector('#sideEdit .siderow');
    await page.waitForTimeout(200);
    if (await page.locator('#settingsTools > #settingsSearch').count()) throw new Error("Search settings came over the page's first card");
    if (!(await page.locator('#sideSearch > #settingsSearch').count())) throw new Error('Search settings left the sidebar');
    await page.click('nav > button[data-screen="status"]');
    await page.waitForSelector('#sideEdit .siderow[data-key="overview"]', { timeout: 3000 });
    if (!(await page.isDisabled('.sidereset'))) throw new Error('Home was never changed, but Reset is offered');
  } },
  // Its first row takes the focus as it opens: later than that, it took the arrow key from a row picked at once.
  { name: 'The sidebar, customized: a row picked the moment they show keeps the focus', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await page.hover(homeRows);
    const got = await page.evaluate(async () => {
      const shown = new Promise((r) => { new MutationObserver((_, o) => { const b = document.querySelectorAll('#sideEdit .sidehandle')[2]; if (b) { o.disconnect(); b.focus(); r(b); } }).observe(document.body, { childList: true, subtree: true }); });
      document.querySelector('.sideeditbtn').click();
      const b = await shown;
      await new Promise((r) => { setTimeout(r, 300); });
      return [b.dataset.key, document.activeElement?.dataset.key];
    });
    if (got[0] !== got[1]) throw new Error(`${got[0]} was picked, and ${got[1] || 'nothing'} has the focus`);
  } },
  { name: 'The sidebar on the right: the page beside it, its edge drags the other way, kept after quitting', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const box = (sel) => page.$eval(sel, (e) => { const r = e.getBoundingClientRect(); return { l: Math.round(r.left), r: Math.round(r.right), w: Math.round(r.width) }; });
    const side = 'nav[aria-label="Screens"]';
    // From the right-click menu, as from its button.
    await page.click('nav > button[data-screen="status"]', { button: 'right' });
    await page.locator('#contextMenu [role=menuitem]', { hasText: 'Customize sidebar' }).click();
    await page.click('#sideEditFoot [role=radio]:has-text("Right")');
    const right = async (why) => { const n = await box(side), m = await box('main'); if (n.r < 1270 || m.l > 10 || m.r > n.l + 1) throw new Error(`${why}: sidebar ${JSON.stringify(n)}, page ${JSON.stringify(m)}`); };
    await right('picked');
    await page.click('.sidedone');
    const was = (await box(side)).w, g = await box('.sidegrip');
    if (g.l !== (await box(side)).l) throw new Error('the grip is not on the inner edge');
    await page.mouse.move(g.l + 3, 400); await page.mouse.down(); await page.mouse.move(g.l - 37, 400, { steps: 4 }); await page.mouse.up();
    if (Math.abs((await box(side)).w - was - 40) > 2) throw new Error(`dragged 40px out: ${was} to ${(await box(side)).w}`);
    await reopen(page, ['homelab.sidebar', 'homelab.sideWidth']);
    await page.waitForSelector(homeRows, { timeout: 8000 });
    await right('after quitting');
    // The Mac's window buttons stay over the page: nothing of it under them.
    if (await page.evaluate(() => document.documentElement.classList.contains('os-mac'))) {
      const top = await page.$eval('#status h1', (h) => h.getBoundingClientRect().top);
      if (top < 40) throw new Error(`the title is under the window buttons: ${top}`);
    }
    await page.hover('#statusSide [data-key="backups"]');
    await page.click('.sideeditbtn');
    await page.click('#sideEditFoot [role=radio]:has-text("Left")');
    if ((await box(side)).l > 10) throw new Error('Left did not bring it back');
  } },
  { name: 'The sidebar: dragged wider and kept, a double-click resets it, Categories folds, Settings stays at the foot', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const side = 'nav[aria-label="Screens"]';
    const width = () => page.$eval(side, (n) => Math.round(n.getBoundingClientRect().width));
    const start = await width();
    if ((await page.$eval('.sidegrip', (e) => getComputedStyle(e).cursor)) !== 'col-resize') throw new Error('no resize cursor on the edge');
    // The grip on the sidebar's very edge, dragged by dx.
    const drag = async (dx) => {
      const g = await page.$eval('.sidegrip', (e) => { const r = e.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + 300, edge: Math.round(r.right) }; });
      if (g.edge !== (await width())) throw new Error(`the grip is not on the edge: ${g.edge} for a ${await width()}px sidebar`);
      await page.mouse.move(g.x, g.y); await page.mouse.down(); await page.mouse.move(g.x + dx, g.y, { steps: 4 }); await page.mouse.up();
    };
    await drag(60);
    if ((await width()) !== start + 60) throw new Error(`dragged 60px: ${start} → ${await width()}`);
    // Bounds: dragged far either way, it stops.
    await drag(900);
    if ((await width()) !== 360) throw new Error(`dragged far right: ${await width()}, not 360`);
    await drag(-900);
    if ((await width()) !== 180) throw new Error(`dragged far left: ${await width()}, not 180`);
    await drag(100);
    if ((await width()) !== 280) throw new Error(`dragged to 280: ${await width()}`);
    // Kept on this computer, and nothing saved to .env.
    if ((await page.evaluate(() => localStorage.getItem('homelab.sideWidth'))) !== '280') throw new Error('the width is not kept');
    if (await page.evaluate(() => window.__MOCK.saved)) throw new Error('a setting was saved to .env: ' + JSON.stringify(await page.evaluate(() => window.__MOCK.saved)));
    // Categories folds, and stays folded after quitting.
    if (!(await page.isVisible('#statusSide button[data-key="media"]'))) throw new Error('the categories are not shown at first');
    await page.click('#statusSide .sidefoldhead');
    if (await page.isVisible('#statusSide button[data-key="media"]')) throw new Error('Categories did not fold');
    if ((await page.getAttribute('#statusSide .sidefoldhead', 'aria-expanded')) !== 'false') throw new Error('the fold says it is open');
    await reopen(page, ['homelab.sideWidth']);
    await page.evaluate(() => document.documentElement.classList.add('preview'));
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if ((await width()) !== 280) throw new Error(`after quitting: ${await width()}, not 280`);
    if (await page.isVisible('#statusSide button[data-key="media"]')) throw new Error('Categories opened again after quitting');
    await page.click('#statusSide .sidefoldhead');
    await page.waitForSelector('#statusSide button[data-key="media"]', { state: 'visible', timeout: 3000 });
    // A double-click on the edge: the default width, and nothing kept.
    await page.dblclick('.sidegrip');
    if ((await width()) !== start) throw new Error(`a double-click left it at ${await width()}, not ${start}`);
    if (await page.evaluate(() => localStorage.getItem('homelab.sideWidth'))) throw new Error('the default is still a kept width');
    // Settings at the foot, whole, with every category open in a short window; each name on one line.
    await page.setViewportSize({ width: 1024, height: 560 });
    await page.waitForTimeout(200);
    const foot = await page.$eval(`${side} > button[data-screen="settings"]`, (b) => { const r = b.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, at: document.elementFromPoint(r.left + 20, r.top + r.height / 2)?.closest('button')?.dataset.screen }; });
    if (foot.bottom > 560 || foot.at !== 'settings') throw new Error('Settings is cut off or covered: ' + JSON.stringify(foot));
    const tall = await page.$$eval('#statusSide .finmenuitem', (bs) => { const h = bs.map((b) => Math.round(b.getBoundingClientRect().height)); return [Math.min(...h), Math.max(...h)]; });
    if (tall[0] !== tall[1]) throw new Error(`a name wraps: rows ${tall.join('–')}px tall`);
    // The menu shows the page you are on: a category picked is marked.
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="media"]', { timeout: 3000 });
    if (await page.locator('#statusSide [aria-current="page"]').count() !== 1) throw new Error('more than one page marked');
  } },
  // Parity with the computer on the web page (the owner, Nov 26): on a wide window, from a device that may change things,
  // an app's page has Open on a phone (its QR code), its sign-in details' ⚙ and Remove; Status has Update apps; Backups'
  // Recovery kit opens; and none of it is refused as the computer's own.
  { name: 'The web page has the computer\'s: an app\'s page, Update apps, the recovery kit', screen: 'app:vikunja', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#app.active', { timeout: 5000 });
    for (const [what, sel] of [['Open on a phone', '#app button.openphone'], ['the sign-in ⚙', '#app button.gear'], ['Remove', '#appMore button.danger']]) {
      if (!(await page.isVisible(sel))) throw new Error(`no ${what} on an app's page`);
    }
    await page.click('#app button.openphone');
    await page.waitForSelector('img[src^="data:image/svg+xml"], .qr img, .qr svg', { timeout: 3000 });
    await page.keyboard.press('Escape');
    await page.click('nav button[data-screen=status]');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (!(await page.isVisible('#updateAll'))) throw new Error('no Update apps on Status');
    await toBackups(page);
    await page.waitForSelector('#backups.active #recoveryKit', { timeout: 5000 });
    await page.click('#recoveryKit');
    await page.waitForTimeout(300);
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  { name: 'The web page on a device that only looks: no Update apps, no Remove', screen: 'app:vikunja', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#app.active', { timeout: 5000 });
    if (await page.isVisible('#appMore button.danger')) throw new Error('Remove shows on a device that only looks');
    await page.click('nav button[data-screen=status]');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (await page.isVisible('#updateAll')) throw new Error('Update apps shows on a device that only looks');
  } },
  // Remember where you were: each screen keeps its own scroll and open sections between visits (another screen starts at its
  // own place, not this one's) and after the app is opened again.
  { name: 'Each screen keeps where you were: its scroll, after quitting too', screen: 'backups', run: async (page) => {
    const top = () => page.evaluate(() => Math.round(document.querySelector('main').scrollTop));
    const scrollTo = (y) => page.evaluate((v) => { document.querySelector('main').scrollTop = v; }, y);
    // What is at the top of the window, just under the shell's bar: the same after opening again, though a card drawn
    // late above moves the pixels.
    const atTop = () => page.evaluate(() => { const m = document.querySelector('main').getBoundingClientRect(), bar = document.getElementById('shellNav').getBoundingClientRect(); return document.elementFromPoint(m.left + m.width / 2, Math.max(m.top + 60, bar.bottom + 30))?.closest('label, li, h2, summary, p, tr, .card')?.textContent.trim().slice(0, 60) || ''; });
    await page.waitForSelector('#backups.active #copiesCard', { timeout: 5000 });
    // Low enough that Home, its cards one line each, still has somewhere to scroll.
    await page.setViewportSize({ width: 1280, height: 420 });
    await page.waitForFunction(() => document.querySelector('main').scrollHeight > 800, null, { timeout: 5000 });
    // What is well is folded on Backups (Dec 25), so it is shorter too.
    await scrollTo(350);
    const chose = await top(), shown = await atTop();
    if (chose !== 350 || !shown) throw new Error(`Backups only scrolls to ${chose} (${shown})`);
    await page.click('nav button[data-screen=status]');
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if ((await top()) !== 0) throw new Error(`Status opened ${await top()}px down, Backups' place`);
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(r)));
    // The overview is its categories alone now (the owner, Dec 4): shorter, so a smaller scroll.
    await scrollTo(200);
    // Where it is as it is left (a card drawn late above moves it, keeping the rows in view).
    await page.waitForTimeout(500);
    const status = await top();
    if (status < 150) throw new Error(`Status only scrolls to ${status}`);
    await toBackups(page);
    await page.waitForFunction((y) => Math.abs(document.querySelector('main').scrollTop - y) <= 1, chose, { timeout: 3000 }).catch(() => {});
    if (Math.abs((await top()) - chose) > 1) throw new Error(`back on Backups at ${await top()}, not ${chose}`);
    await page.click('nav button[data-screen=status]');
    await page.waitForFunction((y) => Math.abs(document.querySelector('main').scrollTop - y) <= 1, status, { timeout: 3000 }).catch(() => {});
    if (Math.abs((await top()) - status) > 1) throw new Error(`back on Status at ${await top()}, not ${status}`);
    // Quit and open again (on Backups): it is where it was, and so is Status. Quitting is the page going away
    // (pagehide keeps Status's place); what it kept is what the app's storage holds when it opens again. Carried over by
    // hand: a reloaded file:// page in this browser can start with empty storage when the machine is busy.
    await page.evaluate(() => dispatchEvent(new Event('pagehide')));
    const kept = await page.evaluate(() => JSON.stringify({ ...localStorage }));
    if (!JSON.parse(kept)['homelab.place']) throw new Error('nothing kept on quitting');
    await page.addInitScript((k) => { for (const [key, value] of Object.entries(JSON.parse(k))) localStorage.setItem(key, value); }, kept);
    await page.reload();
    await page.waitForSelector('#backups.active #copiesCard', { timeout: 5000 });
    await page.waitForFunction((y) => document.querySelector('main').scrollTop >= y - 1, chose, { timeout: 3000 }).catch(() => {});
    await page.waitForTimeout(500);
    if ((await atTop()) !== shown) throw new Error(`after opening again: at ${await top()} showing "${await atTop()}", not "${shown}"`);
    await page.click('nav button[data-screen=status]');
    await page.waitForFunction((y) => Math.abs(document.querySelector('main').scrollTop - y) <= 1, status, { timeout: 3000 }).catch(() => {});
    if (Math.abs((await top()) - status) > 1) throw new Error(`Status after opening again at ${await top()}, not ${status}`);
  } },
  // The web page's Back and Forward are the browser's (the owner, Nov 26): each screen it opens is a browser step, and
  // the browser's buttons (Safari's edge swipe) walk them, as the app's own Back does.
  { name: "The web page: the browser's Back and Forward go between its screens", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#status.active', { timeout: 5000 });
    await pickScreen(page, 'backups');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.goBack();
    await page.waitForSelector('#backups.active', { timeout: 5000 });
    await page.goBack();
    await page.waitForSelector('#status.active', { timeout: 5000 });
    await page.goForward();
    await page.waitForSelector('#backups.active', { timeout: 5000 });
    if (!page.url().startsWith('file:')) throw new Error('the page left: ' + page.url());
  } },
  // The owner, Dec 23, on an iPad with its Magic Keyboard: "the swipe back and forth" did nothing. The page keeps the
  // browser's own swipe from it, so the app's answers there too; once, where the browser answers as well; and after the
  // page is read again, as an iPad does to a tab left a while.
  { name: 'The web page on an iPad: a two-finger swipe goes back and forth, once each, after a reload too', screen: 'status', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    const on = () => page.evaluate(() => document.querySelector('.screen.active')?.id);
    // way: -1 fingers to the right (Back), 1 to the left. also: the browser goes the same way itself, this long after.
    const swipe = (way, also = 0) => page.evaluate(([way, also]) => new Promise((done) => {
      const frames = [2, 6, 12, 20, 26, 28, 26, 22, 16, 10, 7, 5, 3, 2, 1];
      let i = 0;
      const step = () => { if (i >= frames.length) return setTimeout(done, 500); document.elementFromPoint(700, 400).dispatchEvent(new WheelEvent('wheel', { deltaX: way * frames[i++], bubbles: true })); setTimeout(step, 16); };
      step();
      if (also) setTimeout(() => history.go(way), also);
    }), [way, also]);
    const at = async (want, what) => { await page.waitForTimeout(150); if ((await on()) !== want) throw new Error(`${what}: on ${await on()}, not ${want}`); };
    await page.click('nav button[data-screen="settings"]');
    await page.click('nav button[data-screen="finances"]');
    await page.click('nav button[data-screen="tidy"]');
    await swipe(-1); await at('finances', 'a swipe back');
    await swipe(-1); await at('settings', 'another');
    await swipe(1); await at('finances', 'a swipe forward');
    // Pulled sideways a little, or up and down, it stays.
    await page.evaluate(() => { for (const d of [[-30, 4], [-20, 60], [0, 90]]) document.elementFromPoint(700, 400).dispatchEvent(new WheelEvent('wheel', { deltaX: d[0], deltaY: d[1], bubbles: true })); });
    await page.waitForTimeout(400); await at('finances', 'a scroll');
    // Read again: the browser's entries still lead where they did.
    const before = await page.evaluate(() => history.state.homelab);
    // The server marks the page itself (internal/companion Page), before its script.
    await page.addInitScript(() => { const mark = () => document.documentElement?.classList.add('preview', 'companion', 'can-change', 'finances'); mark(); if (!document.documentElement) new MutationObserver((_, o) => { if (document.documentElement) { mark(); o.disconnect(); } }).observe(document, { childList: true }); });
    // Another tab of the same page went elsewhere meanwhile: its steps are its own.
    await page.evaluate(() => localStorage.setItem('homelab.history', JSON.stringify({ back: [{ screen: 'backups' }], ahead: [], last: {} })));
    await page.reload();
    await page.waitForSelector('.screen.active', { timeout: 8000 });
    await page.waitForTimeout(600);
    const opened = await on(), n = await page.evaluate(() => history.state.homelab);
    if (n < before) throw new Error(`the page numbers its steps from the start again: ${n}, after ${before}`);
    await page.click('nav button[data-screen="tidy"]'); await at('tidy', 'Library');
    await swipe(-1); await at(opened, 'a swipe back after a reload');
    // Past the reload: the pages from before it, in their order.
    const back = [];
    for (let i = 0; i < n - before + 1; i++) { await swipe(-1); await page.waitForTimeout(150); back.push(await on()); }
    if (back.at(-1) !== 'settings') throw new Error(`back past the reload went to ${back.join(', ')}, not to Settings`);
    // Where the browser answers the swipe too, one step, and from then on only the browser's.
    await page.click('nav button[data-screen="settings"]');
    await page.click('nav button[data-screen="finances"]');
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForTimeout(1100);
    await swipe(-1, 330); await page.waitForTimeout(300); await at('finances', 'a swipe both answered');
    await page.waitForTimeout(1100);
    await swipe(-1, 330); await at('settings', "a swipe the browser's own by now");
  } },
  // The owner, Dec 23, on an iPad: a swipe back from an account's page loaded for a second and opened Home's Overview. Safari
  // drops a page it has no room for and reads it again on the way back: each entry opens on its own place, with the steps
  // round it as they were.
  { name: 'The web page read again on a step back opens the page that step was, not Overview', screen: 'finances', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.addInitScript(() => { const mark = () => document.documentElement?.classList.add('preview', 'companion', 'can-change', 'finances'); mark(); if (!document.documentElement) new MutationObserver((_, o) => { if (document.documentElement) { mark(); o.disconnect(); } }).observe(document, { childList: true }); window.__MOCK.screen = ''; });
    const where = () => page.evaluate(() => [document.querySelector('.screen.active')?.id, document.querySelector('#finMenu .on')?.textContent.trim(), document.querySelector('#finRoot .fx-account h2')?.textContent]);
    const is = async (what, want) => { for (let i = 0; i < 20 && JSON.stringify(await where()) !== JSON.stringify(want); i++) await page.waitForTimeout(100); const now = await where(); if (JSON.stringify(now) !== JSON.stringify(want)) throw new Error(`${what}: ${JSON.stringify(now)}, not ${JSON.stringify(want)}`); };
    await page.click('nav button[data-screen="tidy"]');
    await page.click('nav button[data-screen="finances"]');
    await page.click('#finMenu button:has-text("Accounts")');
    await page.click('#finRoot .fx-accounts li:has(strong:text-is("Chase Checking")) .rowopen');
    const account = ['finances', 'Accounts', 'Chase Checking'], accounts = ['finances', 'Accounts', null];
    await is('the account', account);
    await page.reload();
    await is('read again', account);
    // Back, to a page Safari dropped: the browser is on that entry already as the page is read.
    await page.goBack(); await is('back', accounts);
    await page.evaluate(() => { sessionStorage.setItem('homelab.entry', String(history.state.homelab + 1)); sessionStorage.setItem('homelab.at', JSON.stringify({ screen: 'finances', tab: 'account:checking' })); const h = JSON.parse(sessionStorage.getItem('homelab.history')); h.back.push({ screen: 'finances', tab: 'accounts' }); h.ahead = []; sessionStorage.setItem('homelab.history', JSON.stringify(h)); });
    await page.reload();
    await is('back, read again', accounts);
    await page.goForward(); await is('forward from there', account);
    await page.goBack(); await is('and back', accounts);
    await page.goBack(); await page.goBack();
    if ((await where())[0] !== 'tidy') throw new Error(`further back: ${await where()}`);
  } },
  // Pulled past its top or its end the page stays (the owner, Dec 23: "I can pull so far down here").
  { name: 'The web page on an iPad: nothing pulls it past its edges, and no bar beside the sidebar', screen: 'finances', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#finances.active', { timeout: 5000 });
    const css = await page.evaluate(() => Object.fromEntries(['html', 'body', 'main', 'nav[aria-label="Screens"] > .navbody'].map((q) => { const c = getComputedStyle(document.querySelector(q)); return [q, [c.overscrollBehaviorY, c.overscrollBehaviorX, c.scrollbarWidth]]; })));
    for (const [q, [y, x]] of Object.entries(css)) if (y !== 'none' || x !== 'none') throw new Error(`${q} pulls past its edge: ${y} ${x}`);
    if (css['nav[aria-label="Screens"] > .navbody'][2] !== 'none') throw new Error("the sidebar's list has a scroll bar");
  } },
  { name: 'Bigger text with the keyboard', screen: 'status', run: async (page) => {
    const mod = (await page.evaluate(() => navigator.platform)).startsWith('Mac') ? 'Meta' : 'Control';
    await page.keyboard.press(`${mod}+Equal`);
    await page.keyboard.press(`${mod}+Equal`);
    const z = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--zoom').trim());
    if (z !== '1.2') throw new Error(`zoom ${z}`);
    const fits = await page.evaluate(() => document.body.getBoundingClientRect().bottom <= window.innerHeight + 1);
    if (!fits) throw new Error('the window scrolls past the app');
    await page.keyboard.press(`${mod}+Digit0`);
  } },
  { name: 'Screen readers hear the screen change', screen: 'status', run: async (page) => {
    // Backups, from Status' menu: its heading takes the focus, Status the screen and Backups the page in its menu.
    await toStatusPart(page, 'backups');
    await page.waitForSelector('#backups.screen.active', { timeout: 5000 });
    const where = await page.evaluate(() => [document.activeElement.textContent, document.querySelector('nav > button[aria-current="page"]')?.dataset.screen, document.querySelector('#statusSide [aria-current="page"]')?.dataset.key]);
    if (where.join() !== 'Backups,status,backups') throw new Error(`focus ${where}`);
  } },
  { name: 'Links that act work from the keyboard', screen: 'status', mock: { update }, run: async (page) => {
    await page.click('#updateLater', { timeout: 5000 });
    await page.focus('#footUpdate', { timeout: 5000 });
    await page.keyboard.press('Enter');
    await page.waitForSelector('#updateLine:not([hidden])', { timeout: 5000 });
  } },
  { name: 'Keyboard: F1 opens the guide on Windows', screen: 'status', mock: { platform: 'Win32' }, run: async (page) => {
    await page.keyboard.press('F1');
    const url = await page.evaluate(() => window.__MOCK.opened);
    if (!/Getting%20Started/.test(url || '')) throw new Error(`F1 opened ${url}`);
  } },
  { name: 'Keyboard: F5 checks the screen again on Windows', screen: 'status', mock: { platform: 'Win32' }, run: async (page) => {
    await page.evaluate(() => {
      const app = window.go.main.App, status = app.StatusBoard;
      window.__statusCalls = 0;
      app.StatusBoard = (...a) => { window.__statusCalls++; return status(...a); };
    });
    await page.keyboard.press('F5');
    await page.waitForFunction(() => window.__statusCalls > 0, null, { timeout: 5000 });
  } },
  { name: 'Windows high contrast: the selected screen and the status dots keep a mark', screen: 'status', mock: { platform: 'Win32' }, run: async (page) => {
    await page.emulateMedia({ forcedColors: 'active' });
    const marks = await page.evaluate(() => ({
      // The selected screen's mark is its bar (the outline is the focus's).
      nav: ((a) => a.display !== 'none' && a.forcedColorAdjust === 'none' && parseFloat(a.width) >= 3 ? 'bar' : 'none')(getComputedStyle(document.querySelector('nav button.active'), '::before')),
      dot: getComputedStyle(document.querySelector('.dot')).forcedColorAdjust,
    }));
    if (marks.nav !== 'bar' || marks.dot !== 'none') throw new Error(JSON.stringify(marks));
  } },
  { name: 'Windows high contrast: an app’s week shows the day with missed checks', screen: 'app:vikunja', mock: { ...pageMock, platform: 'Win32' }, run: async (page) => {
    await page.emulateMedia({ forcedColors: 'active' });
    await page.waitForSelector('.weekbars .bar.ok', { timeout: 5000 });
    // The system would paint every bar in its own background colour: they keep theirs, solid or hatched.
    const bars = await page.evaluate(() => {
      const look = (e) => e && { adjust: getComputedStyle(e).forcedColorAdjust, color: getComputedStyle(e).backgroundColor, image: getComputedStyle(e).backgroundImage };
      return { good: look(document.querySelector('.weekbars .bar.ok')), missed: look(document.querySelector('.weekbars .bar:is(.warn, .bad)')) };
    });
    if (!bars.missed) throw new Error('the example week has no day with missed checks');
    if (bars.good.adjust !== 'none' || bars.missed.adjust !== 'none') throw new Error('the system repaints the week bars all alike');
    if (!/gradient/.test(bars.missed.image) || bars.good.image !== 'none') throw new Error(`a day with missed checks is not hatched: ${JSON.stringify(bars)}`);
  } },
  { name: 'Windows high contrast: a switch shows whether it is on', screen: 'app:vikunja', mock: { ...pageMock, platform: 'Win32' }, run: async (page) => {
    await page.emulateMedia({ forcedColors: 'active' });
    await page.waitForSelector('#appSettings input.switch', { timeout: 5000 });
    // The same switch drawn on and off: its track and its knob must differ.
    const look = () => page.$eval('#appSettings input.switch', (e) => [getComputedStyle(e).forcedColorAdjust, getComputedStyle(e).backgroundColor, getComputedStyle(e, '::after').backgroundColor, getComputedStyle(e).borderTopColor]);
    const on = await page.$eval('#appSettings input.switch', (e) => e.checked);
    const first = await look();
    await page.$eval('#appSettings input.switch', (e) => { e.checked = !e.checked; });
    await page.waitForTimeout(400); // past the switch's colour transition
    const second = await look();
    if (first[0] !== 'none') throw new Error('the system repaints the switch, knob and track alike');
    if (first[1] === second[1]) throw new Error(`the track is ${first[1]} both ${on ? 'on' : 'off'} and ${on ? 'off' : 'on'}`);
    if (first[2] === first[1] || second[2] === second[1]) throw new Error('the knob is the colour of its track');
  } },
  { name: 'Windows: buttons and links take the accent of Windows’ own Settings, once picked', screen: 'status', mock: { look: { accent: 'system' }, platform: 'Win32', host: { ...host, os: 'Windows 11', accent: { light: '#c30052', dark: '#ff4fa3' } } }, run: async (page) => {
    await page.waitForSelector('html.sys-accent', { timeout: 5000 });
    const [accent, dark] = await page.evaluate(() => [getComputedStyle(document.documentElement).getPropertyValue('--accent').trim(), matchMedia('(prefers-color-scheme: dark)').matches]);
    if (accent !== (dark ? '#ff4fa3' : '#c30052')) throw new Error(`--accent is ${accent}`);
  } },
  // The owner, Dec 31: "what happened to the purple hue everywhere in the app?" Purple whatever the system's accent, and
  // the glow behind every screen, none with more contrast asked for.
  ...['status', 'tidy', 'finances', 'settings'].map((screen) => ({ name: `Purple is the app's own color, with its glow: ${screen}`, screen, mock: { host: { ...host, accent: { light: '#007aff', dark: '#0a84ff' } } }, run: async (page) => {
    await page.waitForSelector(`#${screen}.active`, { timeout: 5000 });
    await page.waitForTimeout(400);
    const read = () => page.evaluate((id) => { const s = getComputedStyle(document.getElementById(id)); return [s.getPropertyValue('--accent').trim(), getComputedStyle(document.querySelector('main')).backgroundImage, matchMedia('(prefers-color-scheme: dark)').matches]; }, screen);
    const [accent, glow, dark] = await read();
    if (accent !== (dark ? '#9c86f5' : '#6d4ae0')) throw new Error(`--accent is ${accent}`);
    if ((glow.match(/radial-gradient/g) || []).length !== 2) throw new Error(`the backdrop is ${glow}`);
    await page.emulateMedia({ contrast: 'more' });
    if ((await read())[1] !== 'none') throw new Error('the glow stays with more contrast');
    await page.emulateMedia({ contrast: 'no-preference' });
  } })),
  // The owner's iPhone, Jan 1: the glow began in a hard line under the status bar, which takes the body's colour.
  ...['status', 'tidy', 'finances', 'settings'].map((screen) => ({ name: `The phone: the glow comes up out of the status bar's color, with no edge: ${screen}`, screen, phone: ['companion', 'finances', 'can-change'], touch: true, run: async (page) => {
    await page.waitForSelector(`#${screen}.active`, { timeout: 5000 });
    await page.waitForTimeout(400);
    // The pixels down the left edge, where the glow is strong and nothing is written, as [red, green, blue] by row.
    const rows = async () => {
      const png = (await page.screenshot({ scale: 'css', clip: { x: 0, y: 0, width: 390, height: 200 } })).toString('base64');
      return page.evaluate(async (b64) => {
        const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode();
        const c = document.createElement('canvas'); c.width = 390; c.height = 200;
        const g = c.getContext('2d'); g.drawImage(img, 0, 0);
        const at = (x, y) => [...g.getImageData(x, y, 1, 1).data].slice(0, 3);
        g.fillStyle = getComputedStyle(document.body).backgroundColor; g.fillRect(0, 199, 1, 1);
        return { bar: at(0, 199), top: [3, 90, 200, 300, 387].map((x) => at(x, 0)), down: at(6, 150) };
      }, png);
    };
    const off = (a, b) => Math.max(...a.map((v, i) => Math.abs(v - b[i])));
    const still = await rows();
    if (await page.$eval('main', (m) => getComputedStyle(m).boxShadow) !== 'none') throw new Error("the sidebar's edge down a page with no sidebar");
    for (const p of still.top) if (off(p, still.bar) > 2) throw new Error(`the page begins in ${p} under a bar of ${still.bar}`);
    if (off(still.down, still.bar) < 4) throw new Error(`no glow left: ${still.down}`);
    await page.evaluate(() => { document.querySelector('main').scrollTop = 300; });
    await page.waitForTimeout(200);
    const moved = await rows();
    for (const p of [moved.top[0], moved.top[4]]) if (off(p, moved.bar) > 2) throw new Error(`scrolled, the page begins in ${p} under a bar of ${moved.bar}`);
    await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
  } })),
  { name: 'Mac: the Dock icon shows how many apps need a look', screen: 'status', run: async (page) => {
    await page.waitForFunction(() => window.__MOCK.attention !== undefined, null, { timeout: 5000 });
    const [dock, side] = await page.evaluate(() => [window.__MOCK.attention, document.getElementById('statusCount').textContent]);
    if (String(dock) !== side) throw new Error(`Dock ${dock}, sidebar ${side}`);
  } },
  { name: 'Mac: the accent from System Settings, once picked, with dark text on yellow', screen: 'status', mock: { look: { accent: 'system' }, host: { ...host, accent: { light: '#ffcc00', dark: '#ffd60a', text: '#000' } } }, run: async (page) => {
    await page.waitForSelector('html.os-mac.sys-accent', { timeout: 5000 });
    const css = await page.evaluate(() => { const s = getComputedStyle(document.documentElement); return [s.getPropertyValue('--accent').trim(), s.getPropertyValue('--accent-text').trim(), matchMedia('(prefers-color-scheme: dark)').matches]; });
    if (css[0] !== (css[2] ? '#ffd60a' : '#ffcc00') || css[1] !== '#000') throw new Error(css.join(' '));
  } },
  { name: 'KDE (SteamOS): drawn as Breeze, with bordered buttons', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }, run: async (page) => {
    await page.waitForSelector('html.os-linux.de-kde', { timeout: 5000 });
    const border = await page.evaluate(() => getComputedStyle(document.getElementById('updateAll')).borderTopStyle);
    if (border !== 'solid') throw new Error(`Update apps border: ${border}`);
  } },
  { name: 'Increase contrast: lines take the stronger grey', screen: 'status', run: async (page) => {
    await page.emulateMedia({ contrast: 'more' });
    const css = await page.evaluate(() => { const s = getComputedStyle(document.documentElement); return [s.getPropertyValue('--line').trim(), s.getPropertyValue('--line-strong').trim(), s.getPropertyValue('--muted').trim()]; });
    if (!css[0] || css[0] !== css[1] || !css[2].startsWith('color-mix')) throw new Error(css.join(' '));
  } },
  { name: 'Increase contrast on KDE too', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', desktop: 'kde' } }, run: async (page) => {
    await page.emulateMedia({ contrast: 'more' });
    await page.waitForSelector('html.os-linux.de-kde', { timeout: 5000 });
    const css = await page.evaluate(() => { const s = getComputedStyle(document.documentElement); return [s.getPropertyValue('--line').trim(), s.getPropertyValue('--line-strong').trim()]; });
    if (css[0] !== css[1] || !css[0]) throw new Error(`--line ${css[0]}, --line-strong ${css[1]}`);
  } },
  { name: 'Keyboard: ⌘, opens Settings, and the View menu\'s events work', screen: 'status', run: async (page) => {
    await page.keyboard.press('Meta+Comma');
    await page.waitForSelector('#settings.screen.active', { timeout: 5000 });
    await page.evaluate(() => window.__emit('navigate', 'backups'));
    await page.waitForSelector('#backups.screen.active', { timeout: 5000 });
  } },
  { name: 'Windows: the Settings-style pane, Mica only where Windows draws it', screen: 'status', mock: { platform: 'Win32' }, run: async (page) => {
    const [pane, dark] = await page.evaluate(() => [getComputedStyle(document.querySelector('nav')).backgroundColor, matchMedia('(prefers-color-scheme: dark)').matches]);
    if (pane !== (dark ? 'rgb(32, 32, 32)' : 'rgb(243, 243, 243)')) throw new Error(`pane ${pane}`);
    await page.evaluate(() => window.__emit && document.documentElement.classList.add('backdrop'));
    const glass = await page.evaluate(() => getComputedStyle(document.querySelector('nav')).backgroundColor);
    if (glass !== 'rgba(0, 0, 0, 0)') throw new Error(`with Mica the pane should be clear: ${glass}`);
  } },
  { name: 'Linux: a grey sidebar, not the navy one', screen: 'status', mock: { platform: 'Linux x86_64' }, run: async (page) => {
    const [pane, dark] = await page.evaluate(() => [getComputedStyle(document.querySelector('nav')).backgroundColor, matchMedia('(prefers-color-scheme: dark)').matches]);
    if (pane !== (dark ? 'rgb(46, 46, 50)' : 'rgb(235, 235, 237)')) throw new Error(`pane ${pane}`);
  } },
  { name: 'Buttons show the arrow, labels do not select', screen: 'status', run: async (page) => {
    const [cursor, select, field] = await page.evaluate(() => [getComputedStyle(document.querySelector('nav button')).cursor, getComputedStyle(document.querySelector('h1')).userSelect, getComputedStyle(document.querySelector('input')).userSelect]);
    if (cursor !== 'default' || select !== 'none' || field !== 'text') throw new Error(`cursor ${cursor}, h1 ${select}, field ${field}`);
  } },
  // The owner, Dec 3: "The back and forth is still not fully native feeling. It breaks quite a bit. Especially when
  // trying to swipe to the right on the trackpad." A swipe as a Mac sends it (growing deltas, then momentum after the
  // fingers lift): two in a row go back twice, the second while the first's momentum still comes; Settings comes back
  // on the page it left; and the swipe, the bar's ‹ ›, ⌘] and the mouse's buttons walk the same list.
  { name: 'Two swipes back in a row go back twice, to the page each left', screen: 'status', run: async (page) => {
    const on = () => page.evaluate(() => document.querySelector('.screen.active')?.id);
    const swipe = (dir, gap) => page.evaluate(([dir, gap]) => new Promise((done) => {
      const frames = [2, 6, 12, 20, 26, 28, 26, 22, 16, 10].map((v, i) => [dir * v, i ? 16 : gap]);
      for (let v = 10; v >= 0.5; v *= 0.93) frames.push([dir * v, 16]);
      if (gap) frames.splice(30); // fingers set down again: the momentum before stops
      let i = 0;
      const step = () => { if (i >= frames.length) return done(); const [dx, wait] = frames[i++]; setTimeout(() => { document.elementFromPoint(640, 400).dispatchEvent(new WheelEvent('wheel', { deltaX: dx, bubbles: true })); step(); }, wait); };
      step();
    }), [dir, gap]);
    await page.click('nav button[data-screen="settings"]');
    await settingsPage(page, 'Storage');
    await page.click('nav button[data-screen="tidy"]');
    await page.click('nav button[data-screen="status"]');
    // The second swipe starts 40ms after the first's momentum is cut short, as a quick second swipe does.
    await page.evaluate(() => { window.__went = []; new MutationObserver(() => { const s = document.querySelector('.screen.active')?.id; if (window.__went.at(-1) !== s) window.__went.push(s); }).observe(document.body, { subtree: true, attributes: true, attributeFilter: ['class'] }); });
    await Promise.all([swipe(-1, 0), page.waitForTimeout(500).then(() => swipe(-1, 40))]);
    await page.waitForTimeout(300);
    const went = await page.evaluate(() => window.__went);
    if ((await on()) !== 'settings') throw new Error(`two swipes back went to ${went.join(', ')}, not Library then Settings`);
    await page.waitForSelector('#setting-DISK_CLEANUP', { state: 'visible', timeout: 3000 });
    if (!(await page.locator('#settingsNav .pagebtn.active[data-page="Storage"]').count())) throw new Error('Settings came back on another page than Storage');
    // Forward again with each of the others: the mouse's forward button, ⌘], then back with the mouse's back.
    await page.waitForTimeout(400);
    await page.evaluate(() => document.elementFromPoint(640, 400).dispatchEvent(new MouseEvent('mouseup', { button: 4, bubbles: true, cancelable: true })));
    if ((await on()) !== 'tidy') throw new Error(`the mouse's forward button went to ${await on()}`);
    await page.keyboard.press('Meta+BracketRight');
    if ((await on()) !== 'status') throw new Error(`⌘] went to ${await on()}`);
    await page.evaluate(() => document.elementFromPoint(640, 400).dispatchEvent(new MouseEvent('mouseup', { button: 3, bubbles: true, cancelable: true })));
    if ((await on()) !== 'tidy') throw new Error(`the mouse's back button went to ${await on()}`);
    // A swipe left (the fingers) is Forward.
    await swipe(1, 0);
    await page.waitForTimeout(100);
    if ((await on()) !== 'status') throw new Error(`a swipe left went to ${await on()}`);
  } },
  // Back and Forward between screens, as a browser has them (the owner, Nov 11): ⌘[ and ⌘], an app's page coming back
  // with its app, and a two-finger swipe on a trackpad (sideways wheel), right for Back, left for Forward.
  { name: 'Back and Forward between screens: ⌘[ and ⌘], and a two-finger swipe', screen: 'status', run: async (page) => {
    const on = () => page.evaluate(() => document.querySelector('.screen.active')?.id);
    await toBackups(page);
    await page.click('nav button[data-screen="finances"]');
    await page.keyboard.press('Meta+BracketLeft');
    if ((await on()) !== 'backups') throw new Error(`Back went to ${await on()}`);
    await page.keyboard.press('Meta+BracketLeft');
    if ((await on()) !== 'status') throw new Error(`Back again went to ${await on()}`);
    await page.keyboard.press('Meta+BracketRight');
    if ((await on()) !== 'backups') throw new Error(`Forward went to ${await on()}`);
    // An app's page comes back with its own app.
    await page.click('nav button[data-screen="status"]');
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 5000 });
    await page.click('nav button[data-screen="settings"]');
    await page.keyboard.press('Meta+BracketLeft');
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 5000 });
    // A two-finger swipe: fingers to the right (the page moves left) is Back; to the left, Forward.
    await page.mouse.move(640, 400);
    await page.evaluate(() => { window.__lastWheel = performance.now(); addEventListener('wheel', () => { window.__lastWheel = performance.now(); }, { capture: true, passive: true }); });
    await Promise.all([1, 2, 3, 4, 5, 6].map(() => page.mouse.wheel(-60, 0))); // one stroke, not a wait for the page between its events
    await page.waitForFunction(() => document.querySelector('.screen.active')?.id === 'status', null, { timeout: 3000 });
    // The first swipe's last events can reach a busy page late: the pause is counted from the last of them, as the page
    // counts it (swipePause), or the second swipe reads as the first going on.
    await page.waitForFunction(() => performance.now() - window.__lastWheel > 400, null, { timeout: 3000 });
    await Promise.all([1, 2, 3, 4, 5, 6].map(() => page.mouse.wheel(60, 0))); // one stroke, not a wait for the page between its events
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 3000 });
  } },
  // One stroke is one step however long the page takes over it: a page slow to draw (held here past swipePause at its
  // third event, where Back goes) read the rest of the stroke as a second swipe, and went back twice.
  // The owner, Dec 31: nothing of the app's own pops up by pointing at it. An ⓘ opens on a press, and goes on the next.
  { name: 'Nothing pops up by resting the mouse on a row or an ⓘ; an ⓘ opens on a press', screen: 'settings', run: async (page) => {
    const tips = '.tip, #tips, .hovercard:not([hidden])', i = page.locator('#settings .screenpart:visible .helptip, #settings .helptip:visible').first();
    await i.waitFor({ state: 'visible', timeout: 5000 });
    await i.hover();
    await page.waitForTimeout(700);
    if (await page.locator(tips).count()) throw new Error('something popped up under a resting mouse');
    await i.click();
    await i.locator('.hovercard').waitFor({ state: 'visible', timeout: 2000 });
    await i.click();
    await i.locator('.hovercard').waitFor({ state: 'hidden', timeout: 2000 });
    await i.press('Enter');
    await i.locator('.hovercard').waitFor({ state: 'visible', timeout: 2000 });
    await page.mouse.click(4, 4);
    await i.locator('.hovercard').waitFor({ state: 'hidden', timeout: 2000 });
    await page.click('nav button[data-screen="status"]');
    const row = page.locator('.ovrow[data-key="network"]');
    await row.hover();
    await page.waitForTimeout(700);
    if (await row.getAttribute('title') || await page.locator(tips).count()) throw new Error('a row still names its apps in a bubble');
  } },
  { name: 'One long swipe goes back once while the page is busy', screen: 'status', run: async (page) => {
    await toBackups(page);
    await page.click('nav button[data-screen="settings"]');
    await page.evaluate(() => { let n = 0; window.__wheels = 0; addEventListener('wheel', () => { n++; if (n === 3) { const t = performance.now(); while (performance.now() - t < 450); } window.__wheels = n; }, { passive: true }); });
    await page.mouse.move(640, 400);
    await Promise.all([1, 2, 3, 4, 5, 6, 7, 8].map(() => page.mouse.wheel(-60, 0)));
    await page.waitForFunction(() => window.__wheels >= 4, null, { timeout: 5000 });
    await page.waitForTimeout(500);
    const on = await page.evaluate(() => [document.querySelector('.screen.active')?.id, window.__wheels]);
    if (on[0] !== 'backups') throw new Error(`one swipe back from Settings went to ${on[0]} (${on[1]} events)`);
  } },
  // The owner, Nov 12: Back from Finances' Recurring or Spending went straight to Status. Back steps through the tabs a
  // screen was on (Finances' and Tidy Up's), then to the screen before it; Forward steps back through them again.
  { name: 'Back and Forward step through a screen’s tabs before leaving it', screen: 'status', run: async (page) => {
    const on = () => page.evaluate(() => document.querySelector('.screen.active')?.id);
    await page.click('nav button[data-screen="finances"]');
    await page.waitForSelector('#finMenu .finmenu', { timeout: 5000 });
    await finTab(page, 'Transactions');
    await finTab(page, 'Recurring');
    // Each page is a step of its own, as a browser has it, and Finances' menu follows.
    await page.keyboard.press('Meta+BracketLeft');
    if ((await on()) !== 'finances') throw new Error(`Back from Recurring left Finances for ${await on()}`);
    if ((await finAt(page)) !== 'Transactions') throw new Error(`Back from Recurring went to ${await finAt(page)}`);
    await page.keyboard.press('Meta+BracketLeft');
    if ((await on()) !== 'finances' || (await finAt(page)) !== 'Dashboard') throw new Error(`Back again went to ${await on()}: ${await finAt(page)}`);
    await page.keyboard.press('Meta+BracketLeft');
    if ((await on()) !== 'status') throw new Error(`Back a third time went to ${await on()}`);
    for (let i = 0; i < 3; i++) await page.keyboard.press('Meta+BracketRight');
    if ((await on()) !== 'finances' || (await finAt(page)) !== 'Recurring') throw new Error(`Forward three times: ${await on()}: ${await finAt(page)}`);
    // Tidy Up's tabs too.
    await page.click('nav button[data-screen="tidy"]');
    await tidyTab(page, 'Music');
    await tidyTab(page, 'Books');
    await page.keyboard.press('Meta+BracketLeft');
    await page.waitForSelector('#tidy.active', { timeout: 3000 });
    await page.waitForSelector(tidyItem('Music') + '.on', { timeout: 3000 });
  } },
  // From the keyboard: Shift+F10 (or the context-menu key) on a row's button opens the menu under its name with the first item
  // focused; the arrows move through it and Return runs one. Tell me if it stops turns its alerts off. A stopped app's menu offers
  // Start, not Restart or Stop.
  { name: 'An app’s menu from the keyboard, and a stopped app’s', screen: 'status', run: async (page) => {
    await findApp(page, '');
    // Room under Vikunja, the last row, for the whole menu (near the bottom it opens upward: its own case).
    // Tall enough that the list's last row has room under it, below the Overview's three cards.
    await page.setViewportSize({ width: 1280, height: 2400 });
    const row = page.locator('#statusPart .cattile:has(.catname:text-is("Vikunja"))');
    await row.locator('.catbtn button').waitFor({ timeout: 5000 });
    await row.evaluate((e) => e.scrollIntoView({ block: 'center' }));
    await row.locator('.catbtn button').focus({ timeout: 5000 });
    await page.keyboard.press('Shift+F10');
    const menu = page.locator('.rowmenu');
    await menu.waitFor({ timeout: 2000 });
    await page.waitForFunction(() => document.activeElement?.closest('.rowmenu') && document.activeElement.textContent === 'Open', null, { timeout: 2000 });
    const name = await row.locator('.catname').boundingBox(), m = await menu.boundingBox();
    if (m.y < name.y + name.height || m.y > name.y + name.height + 12) throw new Error('the menu did not open under the app’s name');
    // End is Pin; one up, Tell me if it stops.
    await page.keyboard.press('End');
    await page.keyboard.press('ArrowUp');
    await page.keyboard.press('Enter');
    await menu.waitFor({ state: 'detached', timeout: 1000 });
    await page.waitForFunction(() => window.__MOCK.calls.SetAppSetting >= 1, null, { timeout: 3000 });
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.settingsSet?.[0])) !== '["vikunja","alerts",false]') throw new Error('set ' + JSON.stringify(await page.evaluate(() => window.__MOCK.settingsSet)));
    if (!(await row.locator('.catbtn button').evaluate((b) => b === document.activeElement))) throw new Error('the focus did not come back to the row');
    await page.keyboard.press('ContextMenu');
    await menu.waitFor({ timeout: 2000 });
    await page.waitForFunction(() => document.activeElement?.closest('.rowmenu') && document.activeElement.textContent === 'Open', null, { timeout: 2000 });
    // Open, Open on a phone, Copy address, Send to my phone ›, then Restart.
    for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowDown');
    if ((await page.evaluate(() => document.activeElement.textContent)) !== 'Restart') throw new Error('the arrows did not reach Restart');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 3000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the row now');
    const mealie = page.locator('#statusPart .cattile:has(.catname:text-is("Mealie"))');
    await mealie.scrollIntoViewIfNeeded();
    const box = await mealie.locator('.catline').boundingBox();
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
    await menu.waitFor({ timeout: 2000 });
    const labels = await menu.locator('[role^=menuitem]').allTextContents();
    if (!labels.includes('Start') || labels.includes('Restart') || labels.includes('Stop') || labels.includes('Open')) throw new Error(`a stopped app's menu: ${labels.join(', ')}`);
  } },
  // A sheet of shortcuts: ? on any screen, the focus not in a field, lists the screen's own shortcuts first, then those
  // that work everywhere and each screen's key, as this system writes them; on Status it doesn't start the filter. In a
  // field, ? is typed. The palette's Keyboard shortcuts opens it too, and Close puts the focus back where it was.
  { name: 'Keyboard shortcuts: ? and the palette open them, the screen’s own first', screen: 'status', run: async (page) => {
    const sheet = '#keysSheet';
    const heads = () => page.$$eval(`${sheet} h3`, (h) => h.map((x) => x.textContent));
    const text = () => page.$eval(sheet, (s) => s.innerText.replace(/\s+/g, ' '));
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await page.keyboard.press('?');
    await page.waitForSelector(`${sheet}:not([hidden])`, { timeout: 3000 });
    if ((await heads()).join('|') !== 'On Home|Everywhere|The screens') throw new Error(`the sections: ${await heads()}`);
    // From its top: Close at the end of the list takes the focus, and took the page down with it.
    await page.waitForTimeout(100);
    if (await page.$eval(sheet, (s) => s.scrollTop) > 0) throw new Error('it opens scrolled down');
    if (!await page.$eval(sheet, (s) => s.contains(document.activeElement))) throw new Error('the focus is not in the sheet');
    let said = await text();
    for (const want of ['Start typing an app’s name', '⌘K The command palette', '⌘R Check the screen again', '⌘⇧H Hide every amount', '⌘2 Home', '⌘, Settings']) {
      if (!said.includes(want)) throw new Error(`no "${want}" in: ${said}`);
    }
    if (said.includes('Ctrl') || /\bF1 /.test(said) || said.includes('F5')) throw new Error(`another system's keys on a Mac: ${said}`);
    if (await page.locator('#statusPart .catpage h1:text-is("All apps")').count()) throw new Error('? went to Find an app');
    await page.keyboard.press('Escape');
    await page.waitForSelector(`${sheet}`, { state: 'hidden', timeout: 2000 });
    // In a field, ? is a character like any other.
    await findApp(page, 'what');
    await page.focus('#statusPart .catfind input');
    await page.keyboard.press('?');
    if ((await page.inputValue('#statusPart .catfind input')) !== 'what?') throw new Error(`the field holds "${await page.inputValue('#statusPart .catfind input')}"`);
    if (await page.isVisible(sheet)) throw new Error('? in a field opened the sheet');
    await page.fill('#statusPart .catfind input', '');
    // From the palette, on Finances: the calendar's keys, and Close back where the focus was.
    await page.click('nav button[data-screen="finances"]');
    await page.focus('nav button[data-screen="finances"]');
    await page.keyboard.press('Meta+k');
    await page.fill('.palette .palfield', 'keyboard');
    await page.keyboard.press('Enter');
    await page.waitForSelector(`${sheet}:not([hidden])`, { timeout: 3000 });
    if ((await heads())[0] !== 'On Finances') throw new Error(`the first section: ${await heads()}`);
    said = await text();
    if (!said.includes('Page Up Page Down The month before or after')) throw new Error(`no calendar keys in: ${said}`);
    await page.click(`${sheet} button:text-is("Close")`);
    await page.waitForSelector(`${sheet}`, { state: 'hidden', timeout: 2000 });
    await page.waitForFunction(() => document.activeElement?.matches('nav button[data-screen="finances"]'), null, { timeout: 2000 })
      .catch(async () => { throw new Error(`the focus went to ${await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80))}`); });
  } },
  // The same sheet on Windows: Ctrl, F5 beside Ctrl+R, the menu key, and F1 for the guide.
  { name: 'Keyboard shortcuts as Windows: Ctrl, F5, and F1', screen: 'backups', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2', machine: 'this PC' } }, run: async (page) => {
    await page.keyboard.press('?');
    await page.waitForSelector('#keysSheet:not([hidden])', { timeout: 3000 });
    const said = await page.$eval('#keysSheet', (s) => s.innerText.replace(/\s+/g, ' '));
    for (const want of ['Ctrl+K The command palette', 'Ctrl+R F5 Check the screen again', 'Shift+F10 Menu key', 'F1 The guide', 'Ctrl+, Settings']) {
      if (!said.includes(want)) throw new Error(`no "${want}" in: ${said}`);
    }
    if (said.includes('⌘')) throw new Error(`a Mac's keys on Windows: ${said}`);
    if (await page.$('#keysSheet h3:text-is("On Backups")')) throw new Error('a section for a screen with no keys of its own');
  } },
  { name: "Keyboard: Status's More… menu opens, moves with the arrows, and closes when the focus leaves it", screen: 'status', run: async (page) => {
    const state = () => page.evaluate(() => `${document.getElementById('statusMenu').hidden ? 'closed' : 'open'} ${(document.activeElement.textContent || '').trim()}`);
    const expect = async (step, want) => { await page.waitForTimeout(120); const got = await state(); if (got !== want) throw new Error(`${step}: ${got}, not ${want}`); };
    await page.focus('#statusMore');
    await page.keyboard.press('Enter'); await expect('Enter on More…', 'open Test everything');
    await page.keyboard.press('ArrowDown'); await expect('Down from Test everything', 'open Connect apps');
    await page.keyboard.press('ArrowDown'); await expect('Down', 'open Clean up old containers');
    // Pause updates, beside Update apps, is the menu's last item since Nov 29.
    await page.keyboard.press('ArrowDown'); await expect('Down again', 'open Pause updates');
    await page.keyboard.press('ArrowDown'); await expect('Down from the last item', 'open Test everything');
    await page.keyboard.press('ArrowUp'); await expect('Up from the first item', 'open Pause updates');
    await page.keyboard.press('Escape'); await expect('Escape', 'closed More…');
    await page.keyboard.press('ArrowDown'); await expect('Down on More…', 'open Test everything');
    for (let i = 0; i < 4 && await page.evaluate(() => !!document.activeElement.closest('.menuwrap')); i++) await page.keyboard.press('Tab');
    await page.waitForTimeout(120);
    if (!(await page.$eval('#statusMenu', (m) => m.hidden))) throw new Error('the menu stays open after the focus left it');
  } },
  { name: 'Keyboard: Tab and Shift+Tab stay inside an open sheet, before and after its job', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    const walk = async (key) => {
      const out = [];
      for (let i = 0; i < 8; i++) {
        await page.keyboard.press(key);
        out.push(await page.evaluate(() => { const e = document.activeElement; return e.closest('.panel.sheet:not([hidden])') ? '' : `${e.tagName.toLowerCase()} "${(e.textContent || '').trim().slice(0, 20)}"`; }));
      }
      return out.filter(Boolean);
    };
    let out = [...await walk('Tab'), ...await walk('Shift+Tab')];
    if (out.length) throw new Error(`the focus left the sheet for ${out.join(', ')}`);
    await page.click('#cliActions button:has-text("Update all")');
    await page.waitForSelector('#cliActions button:text-is("Done")', { timeout: 8000 });
    out = [...await walk('Tab'), ...await walk('Shift+Tab')];
    if (out.length) throw new Error(`after the job, the focus left the sheet for ${out.join(', ')}`);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(300);
    if (!(await page.$eval('#updateAll', (e) => e === document.activeElement))) throw new Error('closing the sheet did not put the focus back on Update apps');
  } },
  { name: 'The job window keeps each app’s words readable at big text', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '2'));
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.waitForSelector('#cliApps .jobwords', { timeout: 5000 });
    const cut = await page.$$eval('#cliApps .jobwords', (w) => w.filter((e) => e.textContent.trim() && e.scrollWidth > e.clientWidth + 1 && e.clientWidth < 120).map((e) => e.textContent.trim()));
    if (cut.length) throw new Error(`cut to a few letters: ${cut.join(', ')}`);
  } },
  ...[['0.15.0', '1.5'], ['0.15.0', '2'], ['0.15.0-beta.12+build.7d9be080888433f9', '1']].map(([version, zoom]) => ({ name: `The update line keeps Update now in reach, version ${version} at text size ${zoom}`, screen: 'status', mock: { update: { ...update, version } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
    await page.waitForSelector('#updateNow', { timeout: 5000 });
    await page.waitForTimeout(100);
    const cut = await page.evaluate(() => {
      const line = document.getElementById('updateLine').getBoundingClientRect();
      return ['updateLater', 'updateNow'].filter((id) => { const r = document.getElementById(id).getBoundingClientRect(); return r.right > line.right + 1 || r.bottom > line.bottom + 1; });
    });
    if (cut.length) throw new Error(`cut off: ${cut.join(', ')}`);
  } })),
  // A computer set to another language: the app's dates stay in English words, in that computer's order and clock.
  ...[['German', 'de-DE', /Montag|Dienstag|Mittwoch|Donnerstag|Freitag|Samstag|Sonntag|\d+\. (Jan|Feb|März|Apr|Mai|Juni|Juli|Aug|Sept|Okt|Nov|Dez)/], ['Japanese', 'ja-JP', /[月火水木金土日]曜日|\d+月\d+日/]].map(([lang, locale, foreign]) => ({ name: `A computer set to ${lang}: an app's dates in English, in its own order`, screen: 'app:vikunja', locale, mock: pageMock, run: async (page) => {
    await page.waitForSelector('#app .weekbars', { timeout: 5000 });
    const text = await page.$eval('#app', (e) => e.innerText);
    const found = text.match(foreign);
    if (found) throw new Error(`says "${found[0]}" in an English sentence`);
    if (!/Tested \d{1,2} [A-Z][a-z]{2}\b/.test(text)) throw new Error(`the restore test's date is not day then month: ${(text.match(/Tested [^\n]*/) || [''])[0]}`);
    const letters = await page.$$eval('#app .weekbars .day', (d) => d.map((x) => x.textContent.trim()));
    if (letters.some((l) => !/^[SMTWF]$/.test(l))) throw new Error(`the week's days are ${letters.join(' ')}`);
  } })),
  { name: 'A computer in the US keeps its dates as they were', screen: 'app:vikunja', locale: 'en-US', mock: pageMock, run: async (page) => {
    await page.waitForSelector('#app .weekbars', { timeout: 5000 });
    const text = await page.$eval('#app', (e) => e.innerText);
    if (!/Tested [A-Z][a-z]{2} \d{1,2}\b/.test(text)) throw new Error(`the restore test's date is not month then day: ${(text.match(/Tested [^\n]*/) || [''])[0]}`);
    // The owner, Dec 1, "way less words": gone from an app's page.
    for (const w of ['Restore test passed', 'of memory', 'of a processor', 'Every check passed']) if (text.includes(w)) throw new Error(`still says "${w}"`);
    if (!/(Today|Yesterday), \d{1,2}:\d{2} (AM|PM)/.test(text)) throw new Error('the last backup is not on a 12-hour clock');
  } },
  { name: 'A wide window keeps the full sidebar at big text', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1600, height: 1000 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.waitForTimeout(200);
    if (!(await page.isVisible('nav button[data-screen="status"] span:text-is("Home")'))) throw new Error('the sidebar lost its names in a wide window');
  } },
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }]].map(([sys, m]) => ({ name: `A screen's toolbar stays one line at big text, ${sys}`, screen: 'backups', mock: m, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.waitForSelector('#openDuplicati', { state: 'visible', timeout: 5000 });
    const tops = await page.$$eval('#backups .header .toolbar > button:not([hidden])', (b) => b.map((e) => Math.round(e.getBoundingClientRect().top)));
    if (new Set(tops).size !== 1) throw new Error(`the toolbar's buttons are on ${new Set(tops).size} lines`);
  } })),
  { name: 'Keyboard: a command sheet still takes the focus, not a field', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.waitForTimeout(300);
    const f = await page.evaluate(() => { const e = document.activeElement; return e.closest('.panel.sheet') && !e.matches('input, select, textarea') ? '' : `${e.tagName.toLowerCase()} "${(e.textContent || '').trim().slice(0, 20)}"`; });
    if (f) throw new Error(`the focus is on ${f}`);
  } },
  // The icon sidebar: no badge on an icon but Home's count, even with sixteen apps stopped (the owner, Nov 28: "I don't
  // like excessive badge indicators"; Dec 10: Home's count says what needs a look, in place of the line on every screen).
  ...[['Mac', 'MacIntel'], ['Windows', 'Win32'], ['Linux', 'Linux x86_64']].map(([os, platform]) => ({ name: `${os}: in the icon sidebar, only Home's count, amber, with sixteen apps stopped`, screen: 'status', mock: { platform, status: { ...status, apps: status.apps.map((a, i) => (i < 16 ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.waitForTimeout(400);
    await page.waitForSelector('nav button[data-screen="status"] .icon', { state: 'visible', timeout: 5000 });
    const shown = await page.$$eval('nav .count', (cs) => cs.filter((c) => c.checkVisibility() && c.textContent.trim()).map((c) => `${c.closest('button')?.dataset.screen}: ${c.textContent}`));
    if (shown.length !== 1 || shown[0] !== 'status: 17') throw new Error('badges in the sidebar: ' + shown.join(', '));
    if (!(await page.$eval('#statusCount', (c) => c.classList.contains('mild') && !c.classList.contains('bad')))) throw new Error('stopped apps alone left Home\'s count red');
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile', { timeout: 5000 });
    if (!(await page.$$eval('#statusPart .cattile:not(.toadd) .catline', (ls) => ls.filter((l) => /Stopped/.test(l.textContent)).length >= 16))) throw new Error('the sixteen stopped apps are not on All apps');
  } })),
  // Counts in words, in the Apps card's mark: "3 of the homelab's own apps, Not running"; the other containers a link at the right of Your apps, not a
  // sentence (the owner, Dec 18), to Your own apps.
  ...[[1, 1, '1 of the homelab’s own apps', '1 other container ›'], [3, 7, '3 of the homelab’s own apps', '7 other containers ›']].map(([missing, unmatched, down, other]) => ({ name: `Status counts in words: ${down}, ${unmatched} other container${unmatched === 1 ? '' : 's'}`, screen: 'status', mock: { status: { ...status, missing, unmatched } }, run: async (page) => {
    await page.waitForSelector('#tiles .tile', { timeout: 5000 });
    const text = await page.$eval('#status', (e) => e.innerText);
    const said = await cardSays(page, '#statusApps');
    if (said[0].name !== down || said[0].why !== 'Not running' || text.includes(down)) throw new Error(`the Apps card's mark: ${JSON.stringify(said[0])}`);
    if (/catalog apps?\./.test(text)) throw new Error('the other containers are still a sentence');
    if ((await page.textContent('#statusOthers')).trim() !== other) throw new Error(`the link: ${await page.textContent('#statusOthers')}`);
    const [link, bar] = await page.evaluate(() => [document.getElementById('statusOthers').getBoundingClientRect().right, document.querySelector('.statusbar').getBoundingClientRect().right]);
    if (Math.abs(link - bar) > 2) throw new Error('the link is not at the right');
    await page.click('#statusOthers');
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="own"]', { timeout: 5000 });
  } })),
  // The containers that aren't the homelab's (the owner, Dec 23: "bring them in and monitor them"): named on Your own
  // apps, each with Watch; watched, they are in its row on Home, and the link that counted them goes.
  ...[['on the computer', undefined], ['on the web page', ['companion', 'can-change', 'finances']]].map(([where, phone]) => ({ name: `Other containers are rows with a switch for alerts, ${where}`, screen: 'status', phone, mock: { status: { ...status, unmatched: 2, others: otherContainers } }, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#statusOthers:not([hidden])', { timeout: 5000 });
    if (await page.locator('#statusPanel [data-key="own"]').count()) throw new Error('Your own apps is on Home with none watched');
    await page.click('#statusOthers');
    // Rows in a box, as Settings has (the owner, Dec 23: "look more native"): no tiles, no letters, no name said twice.
    const rows = page.locator('#otherContainers .boxrow');
    await rows.first().waitFor({ timeout: 5000 });
    const said = await rows.evaluateAll((l) => l.map((t) => `${t.querySelector('.boxname > span').textContent}: ${t.querySelector('.boxsub').textContent}`));
    if (said.length !== 2 || !/^Garden bot: Up 3 days$/.test(said[0]) || !/^Portainer: Up/.test(said[1])) throw new Error(`the rows say ${said.join(', ')}`);
    if (await page.locator('#statusPart :is(.cattile, .catfind)').filter({ visible: true }).count()) throw new Error('tiles or a search over two rows');
    if (/other containers on the|Add your own$/m.test(await page.innerText('#statusPart'))) throw new Error('its headings repeat themselves');
    // It only looks: nothing here starts, stops, updates or removes one. The switch is for alerts, and says so.
    if (await rows.locator('button').count() || (await rows.locator('label:has-text("Alerts") input[role=switch]').count()) !== 2) throw new Error('not one switch each, named Alerts');
    for (const name of ['garden-bot', 'portainer']) { await page.click(`#otherContainers [data-page="${name}"] input`); await page.waitForSelector(`#otherContainers [data-page="${name}"] input:checked:not([disabled])`, { timeout: 5000 }); }
    const asked = await page.evaluate(() => JSON.stringify(window.__MOCK.watchSet));
    if (asked !== '[["garden-bot",true],["portainer",true]]') throw new Error(`asked for ${asked}`);
    await page.click('#statusSide [data-key="overview"]');
    await page.waitForSelector('#statusPanel [data-key="own"]', { timeout: 5000 });
    if (!/2 running/.test(await page.textContent('#statusPanel [data-key="own"]'))) throw new Error(`its row: ${await page.textContent('#statusPanel [data-key="own"]')}`);
    if (await page.isVisible('#statusOthers')) throw new Error('the link still counts containers it watches');
  } })),
  { name: 'A watched container that stopped is said on Home, with no Fix, and can be let go', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health || 'healthy' })), unmatched: 1, others: [{ ...otherContainers[0], state: 'stopped', since: undefined, wrong: 'stopped (exit code 1)', watched: true }, { ...otherContainers[1], state: 'unhealthy', wrong: 'running but unhealthy' }] } }, run: async (page) => {
    await page.waitForSelector('#statusPanel [data-key="own"] .pill.warn', { timeout: 5000 });
    const line = await page.innerText('#statusPanel [data-key="own"]'), card = await cardSays(page, '#statusApps', true);
    if (!/Garden bot stopped/.test(line) || !/0 of 1/.test(line)) throw new Error(`the row: ${line}`);
    if (card.length !== 1 || card[0].name !== 'Garden bot' || card[0].why !== 'Stopped' || card[0].tip !== 'Stopped (exit code 1)') throw new Error(`the Apps card: ${JSON.stringify(card)}`);
    if (await page.locator('.statepop li .btn, .statepop li .primary').count()) throw new Error('the mark offers a press for a container the homelab never touches');
    await assertCleanLayout(page, { root: '.statepop' });
    await page.keyboard.press('Escape');
    if (await page.locator('#statusPanel .ovfix, #statusApps button:text-is("Start")').count()) throw new Error('a Fix or Start for a container the homelab never touches');
    // The one nobody watches is still the link's.
    if ((await page.textContent('#statusOthers')).trim() !== '1 other container ›') throw new Error('the link');
    await cardSays(page, '#statusApps', true);
    await page.click('.statepop .linkbtn:text-is("Garden bot")');
    const row = page.locator('#otherContainers [data-page="garden-bot"]');
    await row.waitFor({ timeout: 5000 });
    if ((await row.locator('.boxsub .bad').textContent()) !== 'Stopped' || (await row.locator('.boxsub .bad').getAttribute('title')) !== 'Stopped (exit code 1)') throw new Error('its row');
    // A refusal is said, and the switch stays as it was.
    await page.evaluate(() => { window.__MOCK.watchError = 'watched.json can’t be written'; });
    await row.locator('input').click();
    await page.waitForFunction(() => document.body.innerText.includes('can’t be written'), null, { timeout: 5000 });
    if (!(await row.locator('input').isChecked())) throw new Error('it says it stopped watching');
  } },
  // An address of your own (what Uptime Kuma was kept for): added in place, refused in words, said on Home when it stops
  // answering, and let go. It is no app, so the Apps card's count of what runs leaves it out.
  ...[['on the computer', undefined], ['on a phone', ['companion', 'can-change', 'finances']]].map(([where, phone]) => ({ name: `Watch an address of your own, ${where}`, screen: 'status', phone, mock: { status: { ...status, others: [] } }, run: async (page) => {
    await toStatusPart(page, 'own');
    await page.click('#ownAddresses [data-page="addaddress"]', { timeout: 5000 });
    await page.fill('#addressName', 'My router');
    await page.fill('#addressAt', 'ftp://x');
    await page.evaluate(() => { window.__MOCK.addressError = 'type a site (https://example.com)'; });
    await page.press('#addressAt', 'Enter');
    await page.waitForSelector('#ownAddresses [role=alert]:has-text("Type a site")', { timeout: 5000 });
    await assertCleanLayout(page, { root: '#ownAddresses' });
    await page.evaluate(() => { window.__MOCK.addressError = ''; });
    await page.fill('#addressAt', '192.168.1.1');
    await page.click('#ownAddresses button:text-is("Add")');
    const row = page.locator('#ownAddresses [data-page="My router"]');
    await row.waitFor({ timeout: 5000 });
    if ((await row.locator('.boxsub').textContent()) !== '192.168.1.1 · 12 ms') throw new Error(await row.innerText());
    if (await page.locator('#addressName').count()) throw new Error('the form stays open');
    await row.locator('button:text-is("Remove")').click();
    await row.waitFor({ state: 'detached', timeout: 5000 });
    const asked = await page.evaluate(() => JSON.stringify(window.__MOCK.addressSet));
    if (asked !== '[["My router","ftp://x"],["My router","192.168.1.1"],["My router",""]]') throw new Error(`asked for ${asked}`);
  } })),
  ...[['on the computer', undefined], ['on a phone', ['companion', 'can-change', 'finances']]].map(([where, phone]) => ({ name: `A link of your own, on Home and for everyone, ${where}`, screen: 'status', phone, mock: { status: { ...status, others: [] } }, run: async (page) => {
    if (await page.locator('#statusLinks').count()) throw new Error('an empty card of links');
    await toStatusPart(page, 'own');
    await page.click('#ownAddresses [data-page="addaddress"]', { timeout: 5000 });
    await page.fill('#addressName', 'School calendar');
    await page.fill('#addressAt', 'https://example.org/calendar?class=3');
    await page.click('#addressAlerts');
    await assertCleanLayout(page, { root: '#ownAddresses' });
    await page.click('#ownAddresses button:text-is("Add")');
    const row = page.locator('#ownAddresses [data-page="School calendar"]');
    await row.waitFor({ timeout: 5000 });
    if ((await row.locator('.boxsub').textContent()) !== 'example.org/calendar?class=3') throw new Error(await row.innerText());
    await row.locator('button:text-is("Edit")').click();
    if (await page.locator('.siteedit label:has-text("Alert me") + *, .siteedit [id$="-alerts"]:checked').count()) throw new Error('a link that alerts');
    await assertCleanLayout(page, { root: '#ownAddresses' });
    await page.click('.siteedit [id$="-everyone"]');
    await page.waitForFunction(() => (window.__MOCK.addressesSet || []).length === 2, null, { timeout: 5000 });
    const asked = await page.evaluate(() => JSON.stringify(window.__MOCK.addressesSet));
    if (asked !== '[[{"name":"School calendar","address":"https://example.org/calendar?class=3","quiet":true}],[{"name":"School calendar","address":"https://example.org/calendar?class=3","quiet":true,"everyone":true}]]') throw new Error(`asked for ${asked}`);
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusLinks button:has-text("School calendar")', { timeout: 5000 });
    await page.click('#statusLinks button:has-text("School calendar")');
    await assertCleanLayout(page, { root: '#statusLinks' });
    const went = await page.evaluate(() => window.__MOCK.opened || '');
    if (went !== 'https://example.org/calendar?class=3') throw new Error(`opened ${went}`);
  } })),
  { name: "Homepage's bookmarks are brought over as links", screen: 'status', mock: { status: { ...status, others: [], apps: status.apps.map((a) => (a.id === 'homepage' ? { ...a, state: 'running' } : a)).concat(status.apps.some((a) => a.id === 'homepage') ? [] : [{ ...status.apps[0], id: 'homepage', name: 'Homepage', state: 'running' }]) },
    bookmarks: { found: [{ name: 'Bank', address: 'https://bank.example.com', quiet: true }], already: 1 } }, run: async (page) => {
    await toStatusPart(page, 'own');
    await page.click('#ownAddresses [data-page="from-homepage"]', { timeout: 5000 });
    await page.click('#bringOver button:text-is("Add 1")', { timeout: 5000 });
    await page.waitForSelector('#ownAddresses [data-page="Bank"] .boxsub:has-text("bank.example.com")', { timeout: 5000 });
    const asked = await page.evaluate(() => JSON.stringify(window.__MOCK.addressesSet));
    if (asked !== '[[{"name":"Bank","address":"https://bank.example.com","quiet":true}]]') throw new Error(`asked for ${asked}`);
  } },
  ...[['on the computer', undefined], ['on a phone', ['companion', 'can-change', 'finances']]].map(([where, phone]) => ({ name: `Uptime Kuma's list is brought over, ${where}`, screen: 'status', phone, mock: { status: { ...status, others: [], apps: status.apps.map((a) => (a.id === 'uptime-kuma' ? { ...a, state: 'running' } : a)) },
    kuma: { found: [{ name: 'Family blog', address: 'https://blog.example.com' }, { name: 'NAS', address: 'nas.local:445' }], apps: 12, left: ['Nightly script'] } }, run: async (page) => {
    await toStatusPart(page, 'own');
    await page.click('#ownAddresses [data-page="from-uptime-kuma"]', { timeout: 5000 });
    await page.waitForSelector('#bringOver button:text-is("Add 2")', { timeout: 5000 });
    const said = await page.innerText('#bringOver');
    for (const w of ['12 more are here already', 'Stays behind: Nightly script']) if (!said.includes(w)) throw new Error(`no "${w}": ${said}`);
    await assertCleanLayout(page, { root: '#bringOver' });
    await page.click('#bringOver label:text-is("Family blog")');
    await page.click('#bringOver button:text-is("Add 1")');
    await page.waitForSelector('#ownAddresses [data-page="NAS"]', { timeout: 5000 });
    if (await page.locator('#bringOver, #ownAddresses [data-page="Family blog"]').count()) throw new Error('the list stays, or one that was unticked came over');
    const asked = await page.evaluate(() => JSON.stringify(window.__MOCK.addressesSet));
    if (asked !== '[[{"name":"NAS","address":"nas.local:445"}]]') throw new Error(`asked for ${asked}`);
  } })),
  { name: "Uptime Kuma's list before its first copy says when", screen: 'status', mock: { status: { ...status, others: [], apps: status.apps.map((a) => (a.id === 'uptime-kuma' ? { ...a, state: 'running' } : a)) }, kumaError: "tonight's backup copies Uptime Kuma's list: look again tomorrow" }, run: async (page) => {
    await toStatusPart(page, 'own');
    await page.click('#ownAddresses [data-page="from-uptime-kuma"]', { timeout: 5000 });
    await page.waitForSelector('#bringOver [role=alert]:has-text("look again tomorrow")', { timeout: 5000 });
    await page.click('#bringOver button:text-is("Done")');
    await page.waitForSelector('#ownAddresses [data-page="from-uptime-kuma"]', { timeout: 5000 });
  } },
  { name: "An address that doesn't answer is said on Home, and counts as no app", screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health || 'healthy' })), others: ownAddresses } }, run: async (page) => {
    await page.waitForSelector('#statusPanel [data-key="own"] .pill.warn', { timeout: 5000 });
    const line = await page.innerText('#statusPanel [data-key="own"]'), card = await cardSays(page, '#statusApps', true);
    if (!/Family blog doesn’t answer/.test(line)) throw new Error(`the row: ${line}`);
    if (card.length !== 1 || card[0].name !== 'Family blog' || card[0].why !== 'Doesn’t answer' || card[0].tip !== 'No answer in time') throw new Error(`the Apps card: ${JSON.stringify(card)}`);
    if (new RegExp(`${status.apps.length + 1}`).test(await page.innerText('#statusApps .antfig'))) throw new Error('an address counted as an app');
    await page.keyboard.press('Escape');
    await toStatusPart(page, 'own');
    await page.waitForSelector('#ownAddresses [data-page="Family blog"] .bad:text-is("No answer in time · 3 hours")', { timeout: 5000 });
    await page.waitForSelector('#ownAddresses [data-page="My router"] .boxsub:has-text("192.168.1.1 · 4 ms")', { timeout: 5000 });
  } },
  { name: "Other containers on a device that may not change anything: named, with no switch", screen: 'status', phone: ['companion'], mock: { status: { ...status, unmatched: 2, others: otherContainers } }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.click('#statusOthers');
    await page.waitForSelector('#otherContainers .boxrow', { timeout: 5000 });
    if (await page.locator('#otherContainers :is(button, input)').count()) throw new Error('a button it can’t use');
  } },
  // Home's This Mac (the owner, Dec 18): the storage bar in the warning's colour when it is getting full; Find an app
  // says ⌘K; a hover card goes when the page scrolls under it.
  { name: 'Home: a disk getting full in the warning\'s colour, said in a word, ⌘K in Find an app', screen: 'status', mock: { host: { ...host, disks: host.disks.map((d, i) => (i ? d : { ...d, filling: true })) } }, run: async (page) => {
    await page.waitForSelector('#statusMac .antfig.warn', { timeout: 5000 });
    // Its mark turns with it, and says it in a word when pressed; no used line, no bar.
    await page.waitForSelector('#statusMac .statemark.warn', { timeout: 5000 });
    const said = (await cardSays(page, '#statusMac')).map((r) => `${r.name}: ${r.why}`).join();
    if (said !== 'Storage: Getting full') throw new Error('its mark opens: ' + said);
    if (await page.locator('#statusMac :is(.antused, .antline, .diskline, .antbar)').count()) throw new Error('words or a bar beside the mark');
    if ((await page.textContent('#statusFindKey')).trim() !== '⌘K') throw new Error(`the hint: ${await page.textContent('#statusFindKey')}`);
  } },
  // Settings › Appearance › Motion and Transparency, on every screen.
  { name: 'Motion None: nothing moves on any screen, a running job and an open sheet included', screen: 'status', mock: { look: { motion: 'none' }, actionDelay: 1500 }, run: async (page) => {
    await findApp(page, '');
    for (const screen of ['backups', 'setup', 'settings', 'finances', 'status']) {
      await pickScreen(page, screen);
      await page.waitForTimeout(250);
      const moving = await page.evaluate(movingNow);
      if (moving.length) throw new Error(`${screen}: ${moving.slice(0, 4).join('; ')}`);
    }
    await page.click('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catname', { timeout: 5000 });
    await page.waitForTimeout(250);
    const onPage = await page.evaluate(movingNow);
    if (onPage.length) throw new Error(`an app's page: ${onPage.slice(0, 4).join('; ')}`);
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Restarting…")', { timeout: 2000 });
    const restarting = await page.evaluate(movingNow);
    if (restarting.length) throw new Error(`a restart on its page: ${restarting.slice(0, 4).join('; ')}`);
    // A sheet and its job: Update apps (Start, Stop, and Restart open none now).
    await page.click('nav button[data-screen="status"]');
    await toStatusPart(page, 'overview');
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliPanel:not([hidden])', { timeout: 2000 });
    const moving = await page.evaluate(movingNow);
    if (moving.length) throw new Error(`an open sheet and a job: ${moving.slice(0, 4).join('; ')}`);
  } },
  { name: 'Motion Less: the sheet and the job bar stop moving, colours still fade', screen: 'status', mock: { look: { motion: 'less' }, actionDelay: 1500 }, run: async (page) => {
    // A sheet and its job bar: Update apps (Start, Stop, and Restart open none now).
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliPanel:not([hidden])', { timeout: 2000 });
    const anims = await page.evaluate(() => document.getAnimations().map((a) => a.animationName || a.transitionProperty));
    if (anims.length) throw new Error('still animating: ' + anims.join(', '));
    const fade = await page.evaluate(() => getComputedStyle(document.querySelector('#statusPanelCard .ovrow')).transitionProperty);
    if (!/opacity/.test(fade)) throw new Error("the categories' rows no longer fade: " + fade);
  } },
  { name: 'Motion System follows the system turning on reduce motion', screen: 'status', run: async (page) => {
    if (await page.evaluate(() => document.documentElement.classList.contains('motion-less'))) throw new Error('reduced before the system asked');
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.waitForFunction(() => document.documentElement.classList.contains('motion-less'), null, { timeout: 2000 });
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await page.waitForFunction(() => !document.documentElement.classList.contains('motion-less'), null, { timeout: 2000 });
  } },
  // Every screen's sidebar as Finances' (the owner, Nov 24): the homelab's screens a strip of icons, then the screen's own
  // menu (parts/SideMenu), then Settings and the computer's line at the foot; a pick in the menu goes to its part.
  // The strip is one box of three, Home, Library and Finances, each its icon with its name under it (the owner, Nov 28);
  // Setup is a page of Settings, with cases of its own.
  { name: "Every screen's sidebar is laid out as Finances': the icons in a strip, then its own menu", screen: 'status', run: async (page) => {
    for (const [screen, menu, first] of [['status', '#statusSide', 'Overview'], ['finances', '#finMenu', 'Dashboard'], ['tidy', '#tidyMenu', 'Overview']]) {
      await page.click(`nav > button[data-screen="${screen}"]`);
      await page.waitForSelector(`#${screen}.active`, { timeout: 5000 });
      await page.waitForSelector(`${menu} [aria-current="page"]:has-text("${first}")`, { timeout: 5000 });
      const tops = [];
      for (const s of ['status', 'tidy', 'finances']) {
        const box = await page.locator(`nav > button[data-screen="${s}"]`).boundingBox();
        if (!box || box.width > 90) throw new Error(`on ${screen}, the ${s} button is a whole line, not one of the box's three`);
        const name = await page.locator(`nav > button[data-screen="${s}"] > span:not(.count)`).boundingBox();
        if (!name || name.width < 20 || name.y < box.y + box.height / 2) throw new Error(`on ${screen}, the ${s} button's name is not under its icon`);
        tops.push(Math.round(box.y));
      }
      if (new Set(tops).size !== 1) throw new Error(`on ${screen}, the icons are not one row: ${tops}`);
      const shown = await page.$$eval('.sidemenu, #finMenu, #tidyMenu', (els) => els.filter((e) => e.getClientRects().length && e.textContent.trim()).map((e) => e.id));
      if (shown.length !== 1 || `#${shown[0]}` !== menu) throw new Error(`on ${screen}, the menus shown: ${shown}`);
      // The menu as it shows: the pages' list scrolls in its own row (the owner, Dec 18: Settings pinned at the foot), so
      // what reaches past that row is scrolled out of sight, never over Settings.
      const menuBox = await page.$eval(menu, (m) => { const r = m.getBoundingClientRect(), b = m.closest('.navbody')?.getBoundingClientRect() || r; return { y: r.top, bottom: Math.min(r.bottom, b.bottom) }; });
      const settings = await page.locator('nav > button[data-screen="settings"]').boundingBox();
      if (menuBox.y <= tops[0] || (screen !== 'finances' && settings.y < menuBox.bottom - 1)) throw new Error(`on ${screen}, the menu is not between the icons and Settings: ${JSON.stringify({ menuBox, settings, top: tops[0] })}`);
    }
    // Status's menu shows a category's page (the owner, Nov 25), in place of the overview.
    await page.click('nav > button[data-screen="status"]');
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="media"]');
    // Backups is an item in Status' menu, under Subscriptions (the owner, Nov 25), not a button in the strip; its page has
    // its parts (Last night, Restore test, Off-site, Each app) and leads back to Status.
    if (await page.isVisible('nav > button[data-screen="backups"]')) throw new Error('Backups is still a button in the strip');
    // All apps sits under Overview (the owner, Dec 4: where the stacks are found).
    const order = await page.$$eval('#statusSide button[data-key]', (bs) => bs.map((b) => b.dataset.key).slice(0, 5).join());
    if (order !== 'overview,find,analytics,subscriptions,backups') throw new Error(`Status' menu: ${order}`);
    await page.click('#statusSide button[data-key="backups"]');
    await page.waitForSelector('#backups.screen.active #copiesCard', { timeout: 5000 });
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="backups"]', { timeout: 3000 });
    if (!(await page.isVisible('nav > button[data-screen="status"].active'))) throw new Error('Status is not the screen picked on Backups');
    for (const part of ['#copiesTile', '#restoreTile', '#offsiteTile', '#copiesCard']) if (!(await page.$(part))) throw new Error(`Backups' page has no ${part}`);
    // A page of the sidebar: no bar over it (the owner, Dec 18); Overview in the sidebar goes back.
    if (await page.$eval('#shellNav', (b) => b.childElementCount)) throw new Error('Backups has a bar: ' + (await page.textContent('#shellNav')));
    await page.click('#statusSide button[data-key="overview"]');
    await page.waitForSelector('#status.screen.active', { timeout: 3000 });
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="overview"]', { timeout: 3000 });
  } },
  // The phone's page mimics the computer (the owner, Nov 25): on a wide window the same strip of icons (only the phone's
  // screens, no empty columns) with Status' menu under it; narrow, the tab bar, and Status' menu as one dropdown; a
  // category's page either way, its shelf with Install on a phone that may change things (the owner, Nov 26: parity).
  { name: "The phone's page: the computer's strip and Status' menu when wide, chips when narrow, a category's page in each", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1100, height: 760 });
    await page.waitForSelector('#statusSide button[data-key="media"]', { state: 'visible', timeout: 5000 });
    const strip = await page.$$eval('nav > button[data-screen]', (bs) => bs.filter((b) => b.checkVisibility() && b.dataset.screen !== 'settings').map((b) => [b.dataset.screen, Math.round(b.getBoundingClientRect().top), Math.round(b.getBoundingClientRect().width)]));
    // Backups is in Status' menu now (the owner, Nov 25), so a phone without Finances has Status alone in the strip: one
    // row, each section its column of the computer's box (Dec 3), no wider.
    const box = await page.$eval('nav[aria-label="Screens"]', (n) => n.getBoundingClientRect().width);
    if (!strip.length || strip.some((x) => x[0] === 'backups') || new Set(strip.map((x) => x[1])).size !== 1 || strip.some((x) => x[2] > box / strip.length)) throw new Error('not a strip of icons: ' + JSON.stringify(strip));
    if (await page.isVisible('#statusChips')) throw new Error('chips on a wide window');
    if (await page.isVisible('#backupsSide .finmenuitem')) throw new Error("Backups' menu shows on Status");
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h2:has-text("On the Mac")', { timeout: 5000 });
    if (!(await page.$('#statusPart .cattile.toadd button'))) throw new Error('no Install on a phone that may change things');
    await page.setViewportSize({ width: 390, height: 844 });
    // Narrow, Status' menu is one dropdown at the top (the owner, Nov 25), not chips: every part and category in it, each
    // whole on the screen.
    await page.waitForSelector('#statusChips .sidedropbtn', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#statusSide')) throw new Error("Status' sidebar menu in the tab bar");
    await page.click('#statusChips .sidedropbtn');
    await page.waitForSelector('#statusChips .sidemenulist button[data-key="analytics"]', { state: 'visible', timeout: 5000 });
    const off = await page.$$eval('#statusChips .sidemenulist button', (bs) => bs.filter((b) => b.getBoundingClientRect().right > innerWidth + 1 || b.getBoundingClientRect().left < -1).map((b) => b.textContent));
    if (off.length) throw new Error('menu items off the screen: ' + off.join(', '));
    await page.click('#statusChips .sidemenulist button[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h2:has-text("On the Mac")', { timeout: 5000 });
    const across = await page.$$eval('#statusPart .cattiles:first-of-type > li', (els) => new Set(els.slice(0, 2).map((e) => Math.round(e.getBoundingClientRect().top))).size);
    if (across !== 1) throw new Error('not two across on a phone');
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="overview"]');
    await page.waitForSelector('#statusPart .ovcards, #tiles', { state: 'visible', timeout: 5000 });
    if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)) throw new Error('the page scrolls sideways');
  } },
  // A page reached from another has one button back to it, named for where it goes (the owner, Dec 18): an app's page
  // opened from All apps, an account's opened from Net worth.
  { name: "Back: an app's page and an account's have one ‹ back to where they were opened from", screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    const back = '#shellNav button.back';
    await page.waitForSelector(back, { timeout: 5000 });
    if ((await page.textContent(back)).trim() !== 'All apps') throw new Error(`the app's page: ${await page.textContent('#shellNav')}`);
    if ((await page.getAttribute(back, 'title')) !== 'Back to All apps') throw new Error('the back button is not named');
    if (await page.locator('#shellNav ol, #shellNav .fwd').count()) throw new Error('a trail or Forward beside it');
    await page.click(back);
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="find"]', { timeout: 5000 });
    await page.click('nav button[data-screen="finances"]');
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    await page.waitForSelector(back, { timeout: 5000 });
    if ((await page.textContent(back)).trim() !== 'Accounts') throw new Error(`the account's page: ${await page.textContent('#shellNav')}`);
    await page.keyboard.press('Tab');
    await page.focus(back);
    await page.keyboard.press('Enter');
    // An account's page sits under Accounts (the sidebar marks it there): ‹ Accounts goes up to it.
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Accounts")', { timeout: 5000 });
    if (await page.isVisible('#finRoot .fx-account')) throw new Error('the back button did not leave the account');
  } },
  // No bar on a page of the sidebar (the owner, Dec 18), and none left over from a page seen before: an app to add,
  // left for Analytics, kept "Home › Media automation › slskd" over Analytics, Subscriptions and Home.
  { name: "No bar on Home's pages, none left over from an app to add", screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    const bar = async () => (await page.$eval('#shellNav', (b) => b.childElementCount)) ? (await page.textContent('#shellNav')).trim() : '';
    await page.click('#statusSide button[data-key="media-automation"]', { timeout: 5000 });
    await page.click('#statusPart .cattile.toadd[data-app="slskd"]', { timeout: 5000 });
    await page.waitForSelector('#shellNav button.back .backlabel:text-is("Media automation")', { timeout: 5000 });
    for (const [key, name] of [['analytics', 'Analytics'], ['subscriptions', 'Subscriptions'], ['backups', 'Backups'], ['media', 'Media'], ['find', 'All apps'], ['overview', 'Home']]) {
      await page.click(`#statusSide button[data-key="${key}"]`, { timeout: 5000 });
      await page.waitForSelector(`#statusSide [aria-current="page"][data-key="${key}"]`, { timeout: 5000 });
      await page.waitForTimeout(100);
      if (await bar()) throw new Error(`${name} has a bar: ${await bar()}`);
    }
  } },
  { name: "Back on the phone: the back button says where it goes", screen: 'status', phone: ['companion', 'finances'], mock: { statusOpen: '' }, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
    if ((await page.textContent('#shellNav button.back')).trim() !== 'All apps') throw new Error(`the phone's back: ${await page.textContent('#shellNav button.back')}`);
    if (await page.locator('#shellNav .crumbs ol').count()) throw new Error('the trail shows on the phone');
  } },
  // The sidebar's balances show on Finances only (docs/Redesign.md: bank accounts appear only in Finances); a group opens
  // Net worth.
  { name: "The sidebar shows the balances on Finances, not on another screen, and a group opens Net worth (Investments its own screen)", screen: 'status', run: async (page) => {
    await page.waitForSelector('#status.active', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('#finNav')) throw new Error("Status's sidebar shows the balances");
    await page.click('nav button[data-screen="finances"]');
    await page.waitForSelector('#finNav .fx-balance:has-text("Investments")', { state: 'visible', timeout: 5000 });
    if (!(await page.textContent('#finNav')).includes('Net worth')) throw new Error(`the sidebar: ${await page.textContent('#finNav')}`);
    await page.click('#finNav .fx-balance:has-text("Cash")');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Net worth")', { timeout: 5000 });
    await page.click('#finNav .fx-balance:has-text("Investments")');
    await page.waitForSelector('#finRoot .fx-invest', { timeout: 5000 });
    if ((await finAt(page)) !== 'Investments') throw new Error(`the sidebar's Investments opened ${await finAt(page)}`);
  } },
];
