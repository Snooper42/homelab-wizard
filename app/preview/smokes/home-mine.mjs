import { assertCleanLayout } from '../fixtures/layout.mjs';
// A household member's own Homelab on their phone (web/src/phone/mine): their Home, the Library to browse, Edit.
const phone = ['companion', 'finances'];
const due = (n) => new Date(Date.now() + n * 864e5).toLocaleDateString('en-CA');
const shared = { currency: 'USD', shares: ['bills'], bills: [{ name: 'Mortgage', amount: 1450, date: due(9) }, { name: 'Electricity', amount: 96.4, estimate: true, date: due(3) }] };
const apps = { mineApps: ['immich-server', 'jellyfin', 'mealie', 'vaultwarden', 'seerr', 'audiobookshelf', 'navidrome'] };
const home = (page) => page.waitForSelector('#mineHome .mineapp', { timeout: 5000 });
const shown = (page, sel) => page.evaluate((s) => [...document.querySelectorAll(s)].filter((e) => e.checkVisibility()).map((e) => e.textContent.trim()), sel);

export const homeMineSmokes = [
  { name: 'Mine: a member’s Home has their apps, their money and what is shared, none of the owner’s', screen: 'status', phone, mock: { person: 'anna', ...apps, shared }, run: async (page) => {
    await home(page);
    await page.waitForSelector('.mineshared li', { timeout: 5000 });
    const h1 = await page.textContent('#mineHome h1');
    if (!/^Good (night|morning|afternoon|evening), Anna$/.test(h1)) throw new Error(`greeted "${h1}"`);
    const owners = await shown(page, '#status > :not(#mineHome, #mineEditBox), #statusCount, nav button[data-screen="settings"], #statusSide, #sideEditBtn');
    if (owners.length) throw new Error('the owner’s Home shows too: ' + owners.join(' | ').slice(0, 200));
    const tabs = (await shown(page, 'nav button[data-screen] > span:first-of-type')).join();
    if (tabs !== 'Home,Library,Finances') throw new Error('tabs: ' + tabs);
    const first = await page.textContent('.mineshared li');
    if (!/Electricity.*≈ \$96\.40/.test(first)) throw new Error('the next bill is not first: ' + first);
    await page.waitForFunction(() => /left|short/.test(document.querySelector('.minemoney strong')?.textContent || ''), null, { timeout: 5000 });
  } },
  { name: 'Mine: the links the owner gave everyone open from their Home', screen: 'status', phone, mock: { person: 'anna', ...apps, myLinks: [{ name: 'School calendar', address: 'https://example.org/calendar?class=3' }, { name: 'Bank', address: 'https://bank.example.com' }] }, run: async (page) => {
    await home(page);
    await page.waitForSelector('.minelinks li:nth-child(2)', { timeout: 5000 });
    await assertCleanLayout(page, { root: '#mineHome' });
    await page.click('.minelinks button:text-is("School calendar")');
    const went = await page.evaluate(() => window.__MOCK.opened);
    if (went !== 'https://example.org/calendar?class=3') throw new Error(`opened ${went}`);
  } },
  { name: 'Mine: an app asleep wakes from their phone, then opens', screen: 'status', phone, mock: { person: 'anna', ...apps, mineAsleep: ['audiobookshelf'] }, run: async (page) => {
    await home(page);
    const app = '.mineapp[data-app=audiobookshelf]';
    await page.waitForSelector(`${app}:not(.off):not(.stuck) .minesub:text-is("Asleep")`, { timeout: 5000 });
    await page.click(`${app} .mineopen`);
    await page.waitForFunction((s) => !/Asleep|Waking/.test(document.querySelector(s).textContent), app, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.opened || JSON.stringify(window.__MOCK.restarted)) !== '["audiobookshelf"]') throw new Error('not woken, or opened at once');
    await page.click(`${app} .mineopen`);
    await page.waitForFunction(() => /audiobookshelf/.test(window.__MOCK.opened || ''), null, { timeout: 5000 });
  } },
  { name: 'Mine: an app that isn’t working says so, and restarts from their phone', screen: 'status', phone, mock: { person: 'anna', ...apps, stuck: ['immich-server'] }, run: async (page) => {
    await home(page);
    const app = '.mineapp[data-app=immich-server]';
    await page.waitForSelector(`${app} .minesub:text-is("Not working")`, { timeout: 5000 });
    if ((await page.$$('.mineapp button.small')).length !== 1) throw new Error('Restart is on an app that works');
    await page.click(`${app} button.small`);
    await page.waitForSelector(`${app}:not(.stuck)`, { timeout: 5000 });
    const did = await page.evaluate(() => window.__MOCK.restarted);
    if (did.join() !== 'immich-server') throw new Error('restarted ' + did);
    if (await page.$(`${app} button.small`)) throw new Error('Restart is still there');
  } },
  { name: 'Mine: a restart that failed says so under the app', screen: 'status', phone, mock: { person: 'anna', ...apps, stuck: ['immich-server'], restartError: 'it didn’t restart: ask whoever runs the homelab' }, run: async (page) => {
    await home(page);
    await page.click('.mineapp[data-app=immich-server] button.small');
    await page.waitForSelector('.mineapp[data-app=immich-server] .minesaid:has-text("ask whoever runs")', { timeout: 5000 });
  } },
  { name: 'Mine: Edit moves and hides apps, and keeps the theme, the color and the first page', screen: 'status', phone, mock: { person: 'anna', ...apps }, run: async (page) => {
    await home(page);
    const order = () => page.$$eval('.mineapp', (l) => l.map((e) => e.dataset.app));
    const before = await order();
    await page.click('#mineEdit');
    await page.waitForSelector('#mineEditSheet:not([hidden])');
    const row = (n) => page.locator('#mineEditSheet .boxrow').nth(n);
    await row(1).locator('button[aria-label$=" up"]').click();
    await row(2).locator('input.switch').click();
    await page.click('#mineEditSheet button[role=radio]:text-is("Dark")');
    await page.click('#mineEditSheet .swatch[title=Pink]');
    await page.click('#mineEditSheet button[role=radio]:text-is("Library")');
    await page.waitForFunction(() => window.__MOCK.mineSaved?.length === 5, null, { timeout: 5000 });
    const kept = await page.evaluate(() => window.__MOCK.mine);
    if (kept.order[0] !== before[1] || kept.order[1] !== before[0] || kept.hidden.join() !== before[2]) throw new Error('kept ' + JSON.stringify(kept));
    if (kept.look !== 'dark' || kept.colour !== '#db2777' || kept.start !== 'library') throw new Error('kept ' + JSON.stringify(kept));
    await page.click('#mineEditSheet button:text-is("Done")');
    const now = await order();
    if (now[0] !== before[1] || now.includes(before[2])) throw new Error('Home shows ' + now);
    if (!(await page.evaluate(() => document.documentElement.classList.contains('user-accent')))) throw new Error('the color is not on the page');
  } },
  { name: 'Mine: a change the homelab did not take is put back, and said', screen: 'status', phone, mock: { person: 'anna', ...apps, saveMineError: 'the disk is full' }, run: async (page) => {
    await home(page);
    const before = await page.$$eval('.mineapp', (l) => l.length);
    await page.click('#mineEdit');
    await page.locator('#mineEditSheet .boxrow input.switch').first().click();
    await page.waitForSelector('#error:not([hidden]):has-text("the disk is full")', { timeout: 5000 });
    await page.waitForFunction((n) => document.querySelectorAll('.mineapp').length === n, before, { timeout: 5000 });
  } },
  { name: 'Mine: Finances not locked yet show how to lock them, and nothing to fill in', screen: 'status', phone, mock: { person: 'anna', ...apps, lockFirst: true, passkey: true }, run: async (page) => {
    await home(page);
    await page.click('.minemoney:has-text("Set up")');
    await page.waitForSelector('#finPrivateOn', { timeout: 5000 });
    if (await page.evaluate(() => document.getElementById('finRoot').checkVisibility())) throw new Error('the plan shows before it is locked');
    await page.click('#finPrivateOn button.primary');
    await page.click('#finPrivateOn button:text-is("Continue")');
    const code = await page.$$eval('#finPrivateCode li', (l) => l.map((e) => e.textContent));
    await page.click('#finPrivateOn button:text-is("I wrote them down")');
    for (const label of await page.$$('#finPrivateOn .field')) {
      const n = Number(/Word (\d+)/.exec(await label.textContent())[1]);
      await (await label.$('input')).fill(code[n - 1]);
    }
    await page.click('#finPrivateOn button.primary');
    await page.waitForFunction(() => document.getElementById('finRoot').checkVisibility() && !document.documentElement.classList.contains('lockfirst'), null, { timeout: 8000 });
    await page.click('nav button[data-screen=status]');
    await page.waitForSelector('.minemoney strong:text-is("Locked")', { timeout: 5000 });
  } },
  { name: 'Mine: the Library is there to browse, find and open, with nothing to change', screen: 'tidy', phone, mock: { person: 'anna', ...apps }, run: async (page) => {
    await page.waitForSelector('#mineLibrary .minecovers li', { timeout: 5000 });
    const owners = await shown(page, '#tidy > :not(#mineLibrary), #tidyMenu');
    if (owners.length) throw new Error('the owner’s Library shows too: ' + owners.join(' | ').slice(0, 200));
    await page.click('.minekinds button:text-is("Films")');
    await page.waitForFunction(() => document.querySelectorAll('.minecovers li.movies').length === 40, null, { timeout: 5000 });
    await page.waitForSelector('.minecovers li.movies img', { timeout: 5000 });
    const title = await page.locator('.minecovers .minename').nth(3).textContent();
    await page.fill('.minefind input', title);
    await page.waitForFunction((t) => { const l = [...document.querySelectorAll('.minecovers .minename')]; return l.length > 0 && l.length < 40 && l.every((e) => e.textContent.includes(t)); }, title, { timeout: 5000 });
    await page.click('.minecovers li button');
    await page.waitForSelector('#mineItem:not([hidden]) .minefoot button.primary:has-text("Open in Jellyfin")', { timeout: 5000 });
    const buttons = await shown(page, '#mineItem button');
    if (buttons.some((b) => /delete|remove|trash|convert|match|edit/i.test(b))) throw new Error('something to change: ' + buttons);
    if (/\/Users|Hobbies/.test(await page.textContent('#mineItem'))) throw new Error('it names a folder');
    await page.click('#mineItem button:text-is("Close")');
    await page.waitForSelector('#mineItem', { state: 'hidden' });
  } },
  { name: 'Mine: the Library not answering says so, with Try again', screen: 'tidy', phone, mock: { person: 'anna', ...apps, libraryError: 'the Library isn’t there right now' }, run: async (page) => {
    await page.waitForSelector('#mineLibrary .empty:has-text("isn’t there right now")', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.libraryError = ''; });
    await page.click('#mineLibrary button:text-is("Try again")');
    await page.waitForSelector('#mineLibrary .minecovers li', { timeout: 5000 });
  } },
  { name: 'Mine: no shortcut leads to the owner’s screens', screen: 'status', phone, mock: { person: 'anna', ...apps, platform: 'MacIntel' }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await home(page);
    for (const key of ['Meta+,', 'Meta+3', 'Meta+4', 'Meta+5', 'Meta+k', '?']) {
      await page.keyboard.press(key);
      await page.waitForTimeout(150);
      const at = await page.evaluate(() => [document.querySelector('.screen.active')?.id, document.documentElement.classList.contains('sheet-open')].join());
      if (at !== 'status,false' || !(await page.isVisible('#mineHome .mineapp'))) throw new Error(`${key} led to ${at}`);
    }
    await page.keyboard.press('Meta+7');
    await page.waitForSelector('#mineLibrary .minecovers li', { timeout: 5000 });
  } },
  { name: 'Mine: the homelab not answering says so, with Try again', screen: 'status', phone, mock: { person: 'anna', ...apps, mineError: 'it stopped' }, run: async (page) => {
    await page.waitForSelector('#mineHome .minefail', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.mineError = ''; });
    await page.click('#mineHome .minefail button');
    await home(page);
    if (await page.$('.minefail')) throw new Error('it still says so');
  } },
  { name: 'Mine: nothing runs off the side of the narrowest phone', screen: 'status', phone, mock: { person: 'anna', ...apps, shared, stuck: ['immich-server'] }, run: async (page) => {
    await page.setViewportSize({ width: 320, height: 568 });
    const wide = async (where) => { const by = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth); if (by > 0) throw new Error(`${where} is ${by}px too wide`); };
    await home(page);
    await wide('Home');
    await page.click('#mineHome button:has-text("Edit")');
    await page.waitForSelector('#mineEditSheet .minerow');
    const out = await page.evaluate(() => { const r = document.querySelector('#mineEditSheet').getBoundingClientRect(); return [...document.querySelectorAll('#mineEditSheet :is(button, input)')].filter((e) => e.checkVisibility() && (e.getBoundingClientRect().right > r.right || e.getBoundingClientRect().left < r.left)).map((e) => e.id || e.className || e.textContent); });
    if (out.length) throw new Error('Edit is cut off: ' + out.join());
    await page.keyboard.press('Escape');
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#mineLibrary .minecovers li', { timeout: 5000 });
    await wide('the Library');
  } },
  { name: 'Mine: without Finances on this phone there is no money and no Finances tab', screen: 'status', phone: ['companion'], mock: { person: 'anna', ...apps, phoneFinances: 'none', shared }, run: async (page) => {
    await home(page);
    const tabs = (await shown(page, 'nav button[data-screen] > span:first-of-type')).join();
    if (tabs !== 'Home,Library' || await page.$('.minemoney, .mineshared')) throw new Error('money shows: ' + tabs);
  } },
];
