// Home's smokes: adding apps: Find an app, the plan, installing, Connect apps, stacks, your own app.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { guides } from '../fixtures/base.mjs';
import { host, pageMock, pastedRead, settings, status, withOwnStack } from '../fixtures/home.mjs';
import { backendCalls, diffCalls } from '../fixtures/browser.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { closeSheet, findApp, homeRows, installSheet, newStack, openAppPage, openSet, pick, showAll, stackPage, toBackups, toStacks, toStatusPart } from '../fixtures/steps.mjs';

// Update all apps now, running 13 apps in two steps, the second naming them all; held open after.
const updateAllApps = ['sonarr', 'radarr', 'lidarr', 'prowlarr', 'bazarr', 'qbittorrent', 'sabnzbd', 'seerr', 'flaresolverr', 'gluetun', 'decypharr', 'slskd', 'droppedneedle'];
// What Connect apps answers on a homelab like the owner's (Dec 18), as wiring.Link with its app and label: DroppedNeedle
// signed in by hand (its sign-in to do, three links blocked by it), LazyLibrarian's step done in it, and the rest connected.

// Open WebUI's note as services/documents/Open WebUI.md has it (the parts the Store reads).
export const storeGuide = {
  purpose: ['A private ChatGPT-style chat whose models run on this Mac through Ollama. Prompts and answers never leave the house.'],
  everyday: ['**Chat:** **New Chat**, pick a model at the top, and type.', '**Phone:** open `https://<TAILSCALE_HOST>:3080` in Home mode, or `https://ai.example.com` with a domain, and add it to the home screen; it works as an app.'],
  connects: [{ id: 'karakeep', label: 'Karakeep', text: 'Karakeep can use the same Ollama for automatic tags.' },
    { id: 'pocket-id', label: 'Pocket ID', text: 'Pocket ID is its sign-in once `./homelab sso setup` has run (`OPENID_PROVIDER_URL`, `OAUTH_CLIENT_ID`, `OAUTH_CLIENT_SECRET`, `ENABLE_OAUTH_SIGNUP`, and the rest in `data/sso/open-webui.env`); accounts with the same email are merged.' },
    { id: 'home-assistant', label: 'Home Assistant', text: 'Home Assistant has its own Ollama integration if you want a local model behind its voice assistant.' }],
};

export const wiredLinks = [
  { state: 'done', text: 'Prowlarr sends indexers to Sonarr', app: 'prowlarr', label: 'Indexers to Sonarr' },
  { state: 'done', text: 'Prowlarr sends indexers to Radarr', app: 'prowlarr', label: 'Indexers to Radarr' },
  { state: 'already', text: 'Sonarr keeps its library in /tv', app: 'sonarr', label: 'Library: /tv' },
  { state: 'already', text: 'Sonarr stops importing with under 50 GB free on the drive', app: 'sonarr', label: 'Min free space: 50 GB' },
  { state: 'done', text: 'Sonarr skips foreign dubs with no English', app: 'sonarr', label: 'Foreign dubs: skipped' },
  { state: 'already', text: 'Radarr keeps its library in /movies', app: 'radarr', label: 'Library: /movies' },
  { state: 'manual', text: 'DroppedNeedle signs in with the login in Sign-in details', app: 'droppedneedle', label: 'Sign-in', settings: ['DROPPEDNEEDLE_PASSWORD', 'DROPPEDNEEDLE_USER'],
    detail: "its first account was made by hand: put that account's password in Settings (DROPPEDNEEDLE_PASSWORD, and DROPPEDNEEDLE_USER if it isn't admin), then connect again" },
  { state: 'failed', text: 'DroppedNeedle files into its folder in downloads, and only reads Music', app: 'droppedneedle', label: 'Files into its folder in downloads, and only reads Music', blocked: true, detail: "DroppedNeedle couldn't be signed in to (see its first link)" },
  { state: 'failed', text: 'DroppedNeedle never upgrades, and fetches what Library keeps', app: 'droppedneedle', label: 'Never upgrades, and fetches what Library keeps', blocked: true, detail: "DroppedNeedle couldn't be signed in to (see its first link)" },
  { state: 'failed', text: 'DroppedNeedle asks slskd for songs', app: 'droppedneedle', label: 'Asks slskd for songs', blocked: true, detail: "DroppedNeedle couldn't be signed in to (see its first link)" },
  { state: 'manual', text: 'LazyLibrarian leaves finished downloads for Library', app: 'lazylibrarian', label: 'Finished downloads: Library', open: 'http://localhost:5299',
    detail: 'In LazyLibrarian › Settings › Searching, set Post-Processing Interval to 0; Library picks its books up from the download folder' },
];

export const updateAllRunning = { cliSteps: { 'update-all': ['Updating navidrome', 'Updating ' + updateAllApps.join(', ')] }, jobApps: { 'update-all': updateAllApps }, homelabDelay: 60000 };
export async function openUpdateAllRunning(page) {
  await page.click('#updateAll', { timeout: 5000 });
  await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
  await page.waitForFunction(() => document.querySelectorAll('#cliApps li.done').length === 13, null, { timeout: 15000 });
}

/** Update apps with four updates, ntfy's registry not answering, and Mealie on its newest. */
export const updateFour = { homelabDelay: 60000, updatePlan: { apps: [...[['sonarr', 'Sonarr'], ['radarr', 'Radarr'], ['bazarr', 'Bazarr'], ['ghostfolio', 'Ghostfolio']].map(([id, name]) => ({ id, name, news: '', image: 'ready' })),
  { id: 'ntfy', name: 'ntfy', news: '' }, { id: 'mealie', name: 'Mealie', news: 'current', image: 'current' }], held: [] } };
/** Update all while it fetches: the images here wait still, one downloads. */
export async function openUpdateAllGetting(page) {
  await page.click('#updateAll', { timeout: 5000 });
  await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
  await page.waitForSelector('#cliActions button:has-text("Hide")', { timeout: 5000 });
  await page.waitForTimeout(400);
  await page.evaluate(() => {
    window.__emit('cli:step', { n: 2, total: 2, text: 'Checking ghostfolio' });
    for (const [app, name, stage, words, percent] of [['sonarr', 'Sonarr', 'downloaded', 'Downloaded', 100], ['radarr', 'Radarr', 'downloaded', 'Downloaded', 100], ['ghostfolio', 'Ghostfolio', 'downloading', 'Downloading', -1]]) window.__emit('job:app', { app, name, stage, words, percent, done: false });
  });
  await page.waitForSelector('#cliApps .jobmark.here', { timeout: 3000 });
}

export const homeAddSmokes = [
  // The owner, Dec 28: show only what's installed, or not, in the order wanted.
  { name: 'All apps: only the installed, the stopped or the ones to add, sorted, kept on the way back from an app', screen: 'status', run: async (page) => {
    await findApp(page, '');
    const seg = (t) => page.click(`#statusPart .catbar .seg button:text-is("${t}")`);
    const seen = () => page.$$eval('#statusPart .cattile', (l) => ({ add: l.filter((t) => t.classList.contains('toadd')).length, here: l.filter((t) => !t.classList.contains('toadd')).length }));
    const heads = () => page.$$eval('#statusPart .cathead', (l) => l.map((h) => h.childNodes[0].textContent.trim()).join('|'));
    const all = await seen();
    await seg('Installed');
    let n = await seen();
    if (n.add || n.here !== all.here) throw new Error(`Installed: ${JSON.stringify(n)} of ${JSON.stringify(all)}`);
    if (/Goes with|Stacks|Add apps/.test(await heads())) throw new Error('Installed keeps ' + await heads());
    await assertCleanLayout(page);
    // By name, and by memory: the order changes, nothing is lost.
    const names = () => page.$$eval('#statusPart .cattile:not(.toadd) .catname', (l) => l.map((x) => x.textContent));
    await page.selectOption('#statusPart .catsort select', 'name');
    const by = await names();
    if (by.length !== all.here || by.join() !== [...by].sort((a, b) => a.localeCompare(b)).join()) throw new Error('not by name: ' + by.slice(0, 5));
    // Into an app and back: as it was left.
    await page.locator('#statusPart .cattile:not(.toadd) .catname').first().click();
    await page.waitForSelector('#app.active', { timeout: 5000 });
    await page.click('#shellNav button.back');
    await page.waitForSelector('#statusPart .catbar', { timeout: 5000 });
    if ((await seen()).add || (await names()).join() !== by.join()) throw new Error('forgotten on the way back');
    await seg('Stopped');
    n = await seen();
    if (n.add || !n.here || n.here >= all.here) throw new Error(`Stopped: ${JSON.stringify(n)}`);
    // A name that is running: said, with the way to look everywhere.
    await page.fill('#statusPart .catfind input', 'vikunja');
    await page.click('#statusPart .catnone .linkbtn:text-is("Look in all")');
    await page.waitForSelector('#statusPart .cattile:not(.toadd) .catname:text-is("Vikunja")', { timeout: 3000 });
    await page.fill('#statusPart .catfind input', '');
    await seg('Not installed');
    n = await seen();
    if (n.here || !n.add) throw new Error(`Not installed: ${JSON.stringify(n)}`);
    if (await page.locator('#statusPart .catsort').count()) throw new Error('a sort with nothing of yours to sort');
    if (await page.locator('#statusPart .catbtn:text-is("Installed")').count()) throw new Error('a stack that is all here, under Not installed');
    await assertCleanLayout(page);
  } },
  // With the list of every app gone (the owner, Dec 4), a letter typed on Home goes to its Find an app, which opens All
  // apps with it; on a category's page, to that page's own box. Keys that aren't a letter for a name do nothing.
  // The Photos stack is one app, and it runs: its tile's Install had nothing to do. It says Installed, after what there is to add.
  { name: 'All apps: a stack that is all here says Installed, after the ones to install', screen: 'choose', run: async (page) => {
    await showAll(page);
    const tile = '#statusPart .cattile.set[data-set="photos"]';
    await page.waitForSelector(`${tile} .catbtn:text-is("Installed")`, { timeout: 5000 });
    if (await page.locator(`${tile} button`).count()) throw new Error('Photos is all here and still has a button');
    const order = await page.$$eval('#statusPart .cattile.set', (l) => l.map((t) => !t.querySelector('button')));
    if (order.indexOf(true) < order.lastIndexOf(false)) throw new Error('a stack that is here comes before one to install: ' + order);
    await assertCleanLayout(page);
  } },
  { name: 'All apps: a stack that is all here with one app stopped has Start, not Install', screen: 'choose',
    mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'immich-server' ? { ...a, state: 'stopped' } : a)) } }, run: async (page) => {
      await showAll(page);
      await page.click('#statusPart .cattile.set[data-set="photos"] .catname');
      await page.waitForSelector('#installBtn:text-is("Start")', { state: 'visible', timeout: 5000 });
    } },
  { name: 'A letter typed on Home goes to Find an app, and opens All apps with it', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 8000 });
    await page.locator('body').click({ position: { x: 5, y: 400 } }).catch(() => {});
    await page.keyboard.press('?');
    await page.keyboard.press('Escape');
    if (await page.locator('#statusPart .catpage h1:text-is("All apps")').count()) throw new Error('? opened All apps');
    await page.locator('main h1:text-is("Home")').click();
    await page.keyboard.type('vik');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    if ((await page.inputValue('#statusPart .catfind input')) !== 'vik') throw new Error('All apps opened without what was typed: ' + await page.inputValue('#statusPart .catfind input'));
    const tiles = await page.$$eval('#statusPart .cattile:not(.toadd) .catname', (n) => n.map((x) => x.textContent));
    if (tiles.join() !== 'Vikunja') throw new Error('found: ' + tiles.join(', '));
  } },
  // Typed fast, the second letter came before the browser moved the focus off the overview's box (hidden by then):
  // it reopened All apps with that letter alone (CI, Dec 4: "v" for "vik"). The page's box has the focus as the
  // first letter opens it, in the same turn, so no letter can land anywhere else.
  { name: 'The first letter typed on Home gives the focus to All apps\' Find an app at once', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 8000 });
    const focused = await page.evaluate(() => {
      const box = document.getElementById('statusFind');
      box.focus();
      box.value = 'v';
      box.dispatchEvent(new Event('input', { bubbles: true }));
      const a = document.activeElement;
      return a?.closest('#statusPart .catfind') ? 'the page\'s box, at ' + a.selectionStart : (a?.id || a?.tagName);
    });
    if (focused !== 'the page\'s box, at 1') throw new Error('after the first letter the focus is on: ' + focused);
  } },
  // The owner, Dec 3: "a way to add stacks again, like a media stack or a cloud stack. Certain apps that jell together."
  // All apps' sets are Stacks again, New stack first; one made shows, opens and installs as the built-in ones.
  { name: 'New stack: a stack made shows with the others and opens on its page', screen: 'status', run: async (page) => {
    await toStacks(page);
    if (await page.locator('#statusPart h2.cathead:text-is("Sets"), #statusPart h2.cathead:has-text("Sets ")').count()) throw new Error('the heading still says Sets');
    await page.locator('#statusPart h2.cathead:has-text("Stacks")').waitFor({ timeout: 3000 });
    const first = await page.locator('#statusPart .cathead:has-text("Stacks") + .cattiles > li').first().getAttribute('class');
    if (!/newstack/.test(first || '')) throw new Error('New stack is not the first card: ' + first);
    await newStack(page);
    if (await page.isEnabled('#stackSave')) throw new Error('Make stack before a name and an app');
    await page.fill('#stackName', 'Cloud');
    await page.fill('#stackSheet .stackfind', 'vault');
    if (await page.locator('#stackSheet input[data-app="nextcloud"]').count()) throw new Error('Find an app did not narrow the list');
    await page.check('#stackSheet input[data-app="vaultwarden"]');
    await page.fill('#stackSheet .stackfind', '');
    await page.check('#stackSheet input[data-app="nextcloud"]');
    await page.click('#stackSave');
    await page.waitForSelector('#stackSheet', { state: 'hidden', timeout: 3000 });
    await page.locator('#storeHead h1:text-is("Cloud")').waitFor({ timeout: 5000 });
    await page.locator('#stackEdit').waitFor({ timeout: 3000 });
    const saved = await page.evaluate(() => window.__MOCK.saved);
    if (saved?.length !== 1 || saved[0][1] !== '' || saved[0][0].apps.join() !== 'vaultwarden,nextcloud') throw new Error('saved ' + JSON.stringify(saved));
    if (!(await page.locator('#storePlan #installBtn').isVisible())) throw new Error('its page has no Install');
    await toStacks(page);
    await page.locator('#statusPart .cattile.set[data-set="cloud"] .catname:text-is("Cloud")').waitFor({ timeout: 3000 });
  } },
  // Its buttons were below the edge on a phone turned on its side, and it had both a Close and a Cancel.
  { name: 'New stack: on a phone turned on its side, Make stack is in sight; one way out, Cancel', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await newStack(page);
    for (const [width, height] of [[844, 390], [594, 368], [320, 568]]) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(250);
      const m = await page.evaluate(() => { const b = document.getElementById('stackSave').getBoundingClientRect(); return { top: Math.round(b.top), bottom: Math.round(b.bottom), tall: innerHeight }; });
      if (m.top < 0 || m.bottom > m.tall) throw new Error(`Make stack is out of sight at ${width}×${height}: ${JSON.stringify(m)}`);
    }
    if (await page.locator('#stackSheet button:text-is("Close")').count()) throw new Error('Close is still beside the title');
    await page.click('#stackSheet button:text-is("Cancel")');
    await page.waitForSelector('#stackSheet', { state: 'hidden', timeout: 3000 });
  } },
  { name: "New stack: a name that's taken is said in the sheet, nothing kept", screen: 'status', run: async (page) => {
    await newStack(page);
    await page.fill('#stackName', 'Nextcloud');
    await page.check('#stackSheet input[data-app="vaultwarden"]');
    await page.click('#stackSave');
    await page.locator('#stackSheet .bad[role="alert"]:has-text("already an app")').waitFor({ timeout: 3000 });
    if (!(await page.isVisible('#stackSheet'))) throw new Error('the sheet closed');
  } },
  { name: 'New stack from a pasted compose file: what was left out is said, its apps added as your own, then the stack', screen: 'status', mock: { pasted: pastedRead }, run: async (page) => {
    await newStack(page);
    await page.fill('#stackName', 'Docs');
    await page.click('#stackSheet .stackpaste summary');
    await page.fill('#stackCompose', 'services:\n  portainer:\n    image: portainer/portainer-ce:2.21\n');
    await page.click('#stackRead');
    await page.locator('#stackSheet .stackleft li:text-is("Portainer: the Docker socket left out")').waitFor({ timeout: 3000 });
    await page.locator('#stackSheet .stackadd li:has-text("Paperless db")').waitFor({ timeout: 3000 });
    await page.click('#stackSave');
    await page.locator('#storeHead h1:text-is("Docs")').waitFor({ timeout: 8000 });
    const [added, saved] = await page.evaluate(() => [window.__MOCK.added, window.__MOCK.saved]);
    if (added?.join() !== 'portainer,paperless-db-2') throw new Error('added ' + JSON.stringify(added));
    if (saved?.[0]?.[0].apps.join() !== 'portainer,paperless-db-2') throw new Error('saved ' + JSON.stringify(saved));
  } },
  { name: 'A stack you made: Edit renames it, Remove takes the stack away and never its apps', screen: 'status', mock: withOwnStack, run: async (page) => {
    await stackPage(page, 'cloud');
    await page.click('#stackEdit');
    await page.waitForSelector('#stackSheet:not([hidden]) #stackRemove', { timeout: 3000 });
    if (await page.locator('#stackSheet .stackpaste').count()) throw new Error('Edit offers to paste a compose file');
    if (!(await page.isChecked('#stackSheet input[data-app="syncthing"]'))) throw new Error('its apps are not ticked');
    await page.fill('#stackName', 'Our cloud');
    await page.click('#stackSave');
    await page.locator('#storeHead h1:text-is("Our cloud")').waitFor({ timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.saved);
    if (saved?.[0]?.[1] !== 'cloud') throw new Error('saved as new: ' + JSON.stringify(saved));
    await page.click('#stackEdit');
    await page.waitForSelector('#stackSheet:not([hidden]) #stackRemove', { timeout: 3000 });
    const before = await backendCalls(page);
    await page.click('#stackRemove');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await showAll(page);
    if (await page.locator('#statusPart .cattile.set[data-set="our-cloud"], #statusPart .cattile.set[data-set="cloud"]').count()) throw new Error('the removed stack is still on All apps');
    const asked = diffCalls(before, await backendCalls(page)).filter((c) => !/^(Status|Catalog|StatusBoard|Plan|Storage|AppIcon)/.test(c));
    if (asked.join() !== 'RemoveStack ×1') throw new Error('removing asked ' + asked.join(', '));
  } },
  // A wall screen, or a device that may only look: no New stack and no Edit (the server refuses them anyway).
  { name: 'A device that may only look has no New stack and no Edit', screen: 'status', phone: ['companion'], mock: withOwnStack, run: async (page) => {
    await findApp(page, '');
    await page.locator('#statusPart .cattile.set[data-set="cloud"]').waitFor({ timeout: 5000 });
    if (await page.locator('#statusPart .cattile.newstack').count()) throw new Error('New stack shows');
    if (await page.locator('#stackEdit').count()) throw new Error('Edit shows');
  } },
  // The owner, Dec 3: on the web page "i can't read about those apps" (the ones not installed). The web page never
  // asked an app's notes (AppGuide), served now for the mirror: an app to add shows What it does there, as on the Mac.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `An app not installed has its notes${phone ? ', on the web page' : ''}`, screen: 'status', phone, mock: { guides: { ...guides, tailscale: guides.kopia } }, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    await toStatusPart(page, 'network');
    await page.click('.cattile.toadd[data-app="tailscale"]', { timeout: 5000 });
    await page.locator('.storeabout h2:text-is("What it does")').waitFor({ timeout: 5000 });
    if (!(await page.evaluate(() => window.__MOCK.calls.AppGuide))) throw new Error('the page did not ask for the notes');
  } })),
  // The bar (‹ › and where you are) stays at the very top while a page scrolls, solid, on the web page and in the app
  // (the owner, Dec 3: on the web page it floated a strip below the top, see-through, the page scrolling above it).
  ...[[1180, 820, ['companion', 'can-change']], [768, 1024, ['companion', 'can-change']], [390, 844, ['companion', 'can-change']], [1280, 800], [1024, 720]].map(([w, h, phone]) => ({
    name: `The bar stays at the top, solid, ${phone ? "on the web page" : 'in the app'} at ${w}`, screen: 'status', phone, run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      // All apps: long enough to scroll at any width (the overview is its categories alone since the owner, Dec 4).
      await findApp(page, '');
      await page.waitForSelector('#statusPart .cattile', { timeout: 8000 });
      await page.waitForTimeout(300);
      const r = await page.evaluate(() => {
        const bar = document.querySelector('#shellNav'), main = document.querySelector('main');
        main.scrollTop = 500;
        const b = bar.getBoundingClientRect(), m = main.getBoundingClientRect();
        // The first row of pixels of main, across the bar: the bar's own, nothing scrolled above it.
        const xs = [b.left + 8, b.left + b.width / 2, b.right - 8];
        const strip = xs.map((x) => document.elementFromPoint(x, m.top + 1)).filter((e) => !e || !bar.contains(e)).map((e) => e?.id || e?.className || e?.tagName);
        const bg = getComputedStyle(bar).backgroundColor;
        // Edge to edge across main (its scrollbar aside), so its solid colour never shows a box inside the page.
        const gap = [Math.round(b.left - m.left), Math.round(m.left + main.clientWidth - b.right)];
        return { scrolled: main.scrollTop, top: Math.round(b.top - m.top), strip, bg, gap };
      });
      if (r.scrolled < 100) throw new Error('the page did not scroll: ' + JSON.stringify(r));
      if (r.top > 0) throw new Error(`the bar sits ${r.top}px below the top, the page scrolling above it: ${r.strip.join(', ')}`);
      if (r.strip.length) throw new Error('above the bar, the page shows through: ' + r.strip.join(', '));
      if (r.gap.some((g) => Math.abs(g) > 1)) throw new Error(`the bar stops short of main's edges: ${r.gap.join('px left, ')}px right`);
      const alpha = /\/\s*([\d.]+)\)$/.exec(r.bg) || /rgba\([^)]*,\s*([\d.]+)\)$/.exec(r.bg);
      // With nothing in it, it paints nothing: a flat strip there cut the cards as they scrolled (Dec 23).
      if (Number(alpha?.[1]) !== 0) throw new Error('an empty bar paints a strip: ' + r.bg);
      // With ‹ in it: nothing painted at rest (a strip with a hard edge, the owner's iPad, Dec 23), solid once the page
      // is scrolled under it, and nothing again at the top.
      await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
      await openAppPage(page, 'Vikunja');
      await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
      const isSolid = (c) => /^rgb\([^)]*\)$|^color\([^/)]*\)$/.test(c);
      const at = async (y) => { await page.evaluate(async (to) => { const m = document.querySelector('main'); m.scrollTop = to; await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))); }, y); return page.$eval('#shellNav', (b) => getComputedStyle(b).backgroundColor); };
      await page.evaluate(() => { document.querySelector('main > .screen.active').style.minHeight = '3000px'; });
      const rest = await at(0), solid = await at(300), again = await at(0);
      if (isSolid(rest) || isSolid(again)) throw new Error(`a strip across the top at rest: ${rest}, ${again}`);
      if (!isSolid(solid)) throw new Error('the bar is see-through over the page: ' + solid);
      // Held, it is slim, in the page's own colour and names the page; at the top the page's heading does (the owner's
      // iPad, Dec 23: a tall grey slab with ‹ low in it).
      const held = async (y) => { await at(y); await page.waitForTimeout(260); return page.$eval('#shellNav', (b) => { const main = document.querySelector('main'), m = main.getBoundingClientRect(), r = b.getBoundingClientRect(), k = b.querySelector('.back').getBoundingClientRect(), t = getComputedStyle(b.querySelector('.shellcrumbs'), '::after'); return { tall: r.bottom - m.top, above: k.top - m.top, below: r.bottom - k.bottom, bar: getComputedStyle(b).backgroundColor, page: getComputedStyle(main).backgroundColor, name: t.content, shown: Number(t.opacity) }; }); };
      const top = await held(0), gone = await held(400);
      if (top.shown !== 0) throw new Error("the bar names the page beside its heading: " + JSON.stringify(top));
      if (gone.shown !== 1 || gone.name !== '"Vikunja"') throw new Error('the bar held does not name the page: ' + JSON.stringify(gone));
      if (gone.tall > 52 || gone.above < 2 || Math.abs(gone.above - gone.below) > 6) throw new Error('the bar held is tall, or ‹ is off its middle: ' + JSON.stringify(gone));
      if (gone.bar !== gone.page) throw new Error("the bar is not the page's colour: " + JSON.stringify(gone));
    } })),
  // The owner, Dec 3: Cloudflare Tunnel, never set up (Tailscale instead), showed red as Not running on Home and in
  // Settings. Status leaves an app not set up out, as an optional one (internal/api's NotSetUp): its tile is one to
  // add with Install, never red, and Home's count doesn't name it; on the web page too.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `Cloudflare Tunnel not set up is one to add, never red${phone ? ', on the web page' : ''}`, screen: 'status', phone,
    mock: { status: { ...status, apps: status.apps.filter((a) => a.id !== 'cloudflared') } }, run: async (page) => {
      await page.waitForSelector('#statusApps', { timeout: 8000 });
      if (/Cloudflare/.test(await page.getAttribute('#statusCount', 'title') || '')) throw new Error('Home\'s count names the tunnel: ' + await page.getAttribute('#statusCount', 'title'));
      if (await page.locator('#statusApps :text("Cloudflare Tunnel")').count()) throw new Error('Cloudflare Tunnel is among Your apps');
      await toStatusPart(page, 'network');
      const tile = page.locator('.cattile[data-app="cloudflared"]');
      await tile.waitFor({ timeout: 5000 });
      if (!(await tile.evaluate((e) => e.classList.contains('toadd')))) throw new Error('the tunnel\'s tile is not one to add');
      if (await tile.locator(':text("Not running"), .bad').count()) throw new Error('the tunnel\'s tile is red: ' + await tile.textContent());
      if (!(await tile.locator('button:has-text("Install")').count())) throw new Error('no Install on the tunnel\'s tile');
      await page.click('nav button[data-screen="settings"]');
      await page.waitForTimeout(400);
      if (/Cloudflare/.test(await page.getAttribute('#statusCount', 'title') || '')) throw new Error('Home\'s count names the tunnel from Settings');
    } })),
  // Parity, part 2 (the owner, Nov 26): the web page adds apps as the computer does. From a device allowed to make
  // changes, a category's shelf has Install, the plan comes, and Install runs to Done; Connect apps runs; nothing is
  // refused as the computer's own. A device that only looks sees the shelf without Install.
  { name: 'The web page adds apps: Install from a category, the plan, Done, and Connect apps', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#connect', { timeout: 3000 });
    await page.waitForFunction(() => (window.__MOCK.calls.Wire || 0) >= 1, null, { timeout: 5000 });
    await page.click('#connectDoneBtn', { timeout: 3000 });
    await page.waitForSelector('#connectSheet', { state: 'hidden', timeout: 3000 });
    await pick(page, 'qbittorrent');
    await page.waitForSelector('#inputs .fieldName:has-text("ProtonVPN WireGuard key")', { timeout: 5000 });
    await page.fill('#inputs input', 'wg-key-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#started .readyhead', { timeout: 10000 });
    // It answers on the computer alone, so this device is offered no Open that would go to its own localhost.
    if (!/^http:\/\/localhost/.test(await page.evaluate(() => window.__MOCK.urls.qbittorrent)) || await page.locator('#started button:text-is("Open")').count()) throw new Error('an Open that leads nowhere here');
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  { name: 'The web page on a device that only looks: a category shows what to add, no Install', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile.toadd', { timeout: 5000 });
    if (await page.locator('#statusPart .cattile.toadd button:has-text("Install")').count()) throw new Error('Install on a device that only looks');
    // Its More… has only Send a report: nothing that changes anything.
    await page.click('#statusSide button[data-key="overview"]');
    await page.click('#statusMore', { timeout: 5000 });
    const items = await page.$$eval('#statusMenu [role=menuitem]', (n) => n.filter((x) => x.checkVisibility()).map((x) => x.textContent));
    if (items.join() !== 'Send a report') throw new Error('More… on a device that only looks: ' + items.join(', '));
  } },
  { name: 'A starter set installs its apps together', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await openSet(page, 'music');
    // Navidrome and Feishin run already: the plan installs what's left of it.
    await page.waitForSelector('#storePlan #plan:has-text("beets")', { timeout: 5000 });
  } },
  { name: 'Find an app finds one by what it replaces', screen: 'status', run: async (page) => {
    await findApp(page, 'spotify');
    await page.waitForSelector('#statusPart .cattile[data-app="navidrome"]', { timeout: 5000 });
  } },
  // Suggestions from what you use: All apps opens on the apps that go with ones you run; an app's page says what it
  // brings; one whose partner you don't run is not suggested, and Install from it plans it.
  { name: 'Find an app: suggestions from what you run', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart h2:has-text("Goes with your apps")', { timeout: 5000 });
    const goes = await page.$$eval('#statusPart .cattiles:first-of-type > li', (ls) => ls.map((l) => l.dataset.app));
    if (!goes.includes('beets')) throw new Error('beets is not suggested: ' + goes.join(', '));
    if (goes.includes('bazarr')) throw new Error('Bazarr is suggested without Sonarr or Radarr');
    if (goes.includes('navidrome')) throw new Error('an app you run is suggested');
    await page.click('#statusPart .cattiles:first-of-type > li[data-app="beets"] .catname');
    await page.waitForSelector('#status[data-part="add"] #storeHead h1:text-is("beets")', { timeout: 5000 });
    // What it goes with is one row: Navidrome marked as running, why on hover, and no note that says it again.
    const nav = page.locator('#storeFacts .storefact:has(dt:text-is("Goes with")) .goes[data-app="navidrome"]');
    await nav.locator('.ok:text-is("· Running")').waitFor({ timeout: 5000 });
    if (!/^Tags and sorts the music/.test(await nav.getAttribute('title') || '')) throw new Error('why beets goes with Navidrome is not on hover');
    if (await page.locator('#storeFacts .storefact dt:text-is("Goes with")').count() !== 1) throw new Error('Goes with said in more than one row');
    if (await page.locator('#storeFacts .aboutnote', { hasText: 'which you run' }).count()) throw new Error('a note repeats what Goes with says');
    // beets alone: its Install by its name, no list of one under a Plan heading (the owner's picked mock-up, Dec 19).
    await page.waitForSelector('#storePlan #installBtn:not([disabled])', { timeout: 5000 });
    if (await page.isVisible('#storePlan .planLead') || await page.isVisible('#storePlan h2')) throw new Error('a Plan card for the page\'s one app');
    await closeSheet(page);
    await findApp(page, 'paperless');
    const ai = await page.$$eval('#statusPart .cattile.toadd', (ls) => ls.map((l) => l.dataset.app));
    let found = false;
    for (const id of ai) {
      await installSheet(page, id);
      const pl = page.locator('#storeFacts .goes[data-app="paperless"]');
      if (await pl.count() && /^Titles, tags, and correspondents/.test(await pl.getAttribute('title') || '') && await pl.locator('.ok').count()) found = true;
      await closeSheet(page);
    }
    if (!found) throw new Error('no app says it goes with Paperless-ngx');
  } },
  // Day to day: a tip that names its subject, bold or a short plain "Phone app:", is a row with that name on the
  // left; a tip that only starts in bold, or a long lead-in, stays one sentence across the whole row.
  { name: 'An app to add: Day to day names each tip by its subject', screen: 'status', mock: { guides: { ...guides, kopia: { ...guides.kopia, everyday: [
    '**Snapshots:** each one is a whole copy you can browse.',
    'Phone app: none; the web page works on a phone.',
    '**Policies** (on the left) say how long copies are kept.',
    'When a snapshot fails to finish: open its log from the list.',
  ] } } }, run: async (page) => {
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    // Its note is read after the page opens: wait for its tips before reading them.
    await page.waitForSelector('#storeNotes .storetips > div', { timeout: 5000 });
    const tips = await page.$$eval('#storeNotes .storetips > div', (ds) => ds.map((d) => [d.querySelector('dt')?.textContent || '', d.querySelector('dd')?.textContent || d.textContent]));
    const want = [['Snapshots', 'Each one is a whole copy you can browse.'], ['Phone app', 'None; the web page works on a phone.'], ['', 'Policies (on the left) say how long copies are kept.'], ['', 'When a snapshot fails to finish: open its log from the list.']];
    if (JSON.stringify(tips.map(([k, v]) => [k, v.trim()])) !== JSON.stringify(want)) throw new Error('tips read ' + JSON.stringify(tips));
  } },
  // Open WebUI's page (the owner, Dec 20): a household storefront, not a README. Works with rows alike, each one short
  // line with the commands and settings on hover and a running partner's state; no placeholder address or example
  // domain; Before you install in sentence case without the CLI's aside.
  { name: 'Store: Open WebUI reads as a storefront, Works with rows alike, no plumbing in the way', screen: 'status', mock: {
    status: { ...status, apps: [...status.apps.filter((a) => a.id !== 'open-webui' && a.id !== 'pocket-id'), { ...status.apps[0], id: 'pocket-id', name: 'Pocket ID', state: 'running' }] },
    guides: { 'open-webui': storeGuide } }, run: async (page) => {
    await findApp(page, 'Open WebUI');
    await installSheet(page, 'open-webui');
    await page.waitForSelector('#storeNotes .storeworks .storeapp', { timeout: 5000 });
    const notes = await page.textContent('#storeNotes');
    if (/<[A-Z_]+>|example\.com/.test(notes)) throw new Error('a placeholder address shows: ' + notes.match(/.{30}(<[A-Z_]+>|example\.com).{10}/)?.[0]);
    if (/OAUTH_CLIENT_ID|homelab sso setup|data\/sso/.test(notes)) throw new Error('Works with shows the plumbing');
    const pocket = page.locator('#storeNotes .storeapp:has(strong:text-is("Pocket ID"))');
    if ((await pocket.locator('.muted').last().textContent()).trim() !== 'Pocket ID is its sign-in.') throw new Error('Pocket ID line: ' + await pocket.locator('.muted').last().textContent());
    if (!(await pocket.getAttribute('title')).includes('./homelab sso setup')) throw new Error('the whole line is not on hover');
    await page.waitForSelector('#storeNotes .storeapp:has(strong:text-is("Pocket ID")) .storeappstate:text-is("Running")', { timeout: 2000 });
    if (await page.locator('#storeNotes .storeapp:has(strong:text-is("Karakeep")) .storeappstate').count()) throw new Error('a partner not installed shows a state');
    await page.waitForSelector('#storeNotes .storetips dd:text-is("Open its address, and add it to the home screen; it works as an app.")', { timeout: 2000 });
    const warn = (await page.textContent('#storeFacts .storefact.warn dd')).trim();
    const tone = await page.$eval('#storeFacts .storefact.warn', (f) => [f.querySelector('dt'), f.querySelector('dd'), document.querySelector('#storeNotes p')].map((e) => getComputedStyle(e).color));
    if (tone[0] === tone[1] || tone[1] !== tone[2]) throw new Error('Before you install: its words are in the warning colour, not its name alone: ' + tone.join(' / '));
    if (!/^Needs Ollama/.test(warn) || /homelab doctor/.test(warn)) throw new Error('Before you install: ' + warn);
    // Each Works with row the same box: the same padding and no border or background at rest.
    const looks = await page.$$eval('#storeNotes .storeapp', (bs) => bs.map((b) => { const c = getComputedStyle(b); return [c.paddingLeft, c.borderTopWidth, c.backgroundColor].join(' '); }));
    if (new Set(looks).size !== 1) throw new Error('Works with rows differ: ' + looks.join(' | '));
  } },
  // An install under way is a card of its own under the header: nothing of it on the app's name, its category or Before
  // you install (it sat in Install's corner). Done, and back to the page: Open, at the app's own address, not Install.
  { name: 'Store: installing keeps clear of the header, and Install becomes Open once it runs', screen: 'status', mock: {
    status: { ...status, apps: status.apps.filter((a) => a.id !== 'open-webui') }, guides: { 'open-webui': { ...storeGuide, updates: 'Nightly at 4 AM, with a copy of its data first', memory: 700 } } }, run: async (page) => {
    await findApp(page, 'Open WebUI');
    await installSheet(page, 'open-webui');
    await page.waitForSelector('#statusStore.inhead #installBtn:text-is("Install"):not([disabled])', { timeout: 5000 });
    const boxes = () => page.evaluate(() => { const r = (s) => { const b = document.querySelector(s)?.getBoundingClientRect(); return b && { x: b.x, y: b.y, r: b.right, b: b.bottom }; };
      return { plan: r('#storePlan'), head: r('#storeHead'), facts: r('#storeFacts'), title: r('#storeHead .titlerow') }; });
    const cross = (a, b) => a && b && a.x < b.r - 0.5 && b.x < a.r - 0.5 && a.y < b.b - 0.5 && b.y < a.b - 0.5;
    let at = await boxes();
    if (cross(at.plan, at.title) || cross(at.plan, at.facts)) throw new Error('Install is over the header\u2019s words: ' + JSON.stringify(at));
    await page.evaluate((a) => { window.__MOCK.status = { ...window.__MOCK.status, apps: [...window.__MOCK.status.apps, a] }; },
      { ...status.apps[0], id: 'open-webui', name: 'Open WebUI', state: 'running', url: 'http://localhost:3080', address: 'mac.tail0000.ts.net:3080' });
    await page.click('#installBtn');
    await page.waitForSelector('#installProgress:not([hidden])', { timeout: 3000 });
    at = await boxes();
    if (cross(at.plan, at.head) || cross(at.plan, at.facts)) throw new Error('the install is over the header or the facts: ' + JSON.stringify(at));
    if (await page.isVisible('#storePlan .planLead') || await page.isVisible('#storePlan .planApps')) throw new Error('the install lists the one app the page is about');
    // Done, before leaving the page: it says what an installed app's page does, beside its Ready card.
    await page.waitForSelector('#installClose', { timeout: 8000 });
    await page.waitForSelector('#storeFacts dt:text-is("To know")', { timeout: 3000 });
    if (await page.locator('#storeFacts dt:text-is("Before you install")').count()) throw new Error('Before you install, beside its Ready card');
    // Its Open takes it where every other Open does: its own address, not this machine's port.
    await page.click('#started .readyacts button:text-is("Open")', { timeout: 5000 });
    const went = await page.evaluate(() => window.__MOCK.opened);
    if (went !== 'https://mac.tail0000.ts.net:3080') throw new Error('Open went to ' + JSON.stringify(went));
    await page.click('#installClose', { timeout: 8000 });
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
    await page.evaluate(() => window.dispatchEvent(new MouseEvent('mouseup', { button: 4 })));
    await page.waitForSelector('#statusStore.inhead #installBtn:text-is("Open"):not([disabled])', { timeout: 5000 });
    if (await page.locator('#storePlan button:text-is("Install")').count()) throw new Error('Install still shows for an app that runs');
    await page.waitForSelector('#storeState.ok:text-is("Running")', { timeout: 2000 });
    if (await page.locator('#storeFacts dt:text-is("Before you install")').count()) throw new Error('Before you install, once it is installed');
    if ((await page.textContent('#storeAddress')) !== 'mac.tail0000.ts.net:3080') throw new Error('its address: ' + await page.textContent('#storeAddress'));
    await page.click('#installBtn');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://mac.tail0000.ts.net:3080', null, { timeout: 3000 });
  } },
  // Commands, settings' names and folders are under Setting it up; the page's own words are short, the rest behind More.
  // Pocket ID's row says SSO only once this app's sign-in through it is set up.
  { name: 'Store: short words, commands folded under Setting it up, SSO only when it is set up', screen: 'status', mock: {
    status: { ...status, apps: status.apps.filter((a) => a.id !== 'open-webui') }, guides: { 'open-webui': { ...storeGuide, updates: 'Nightly at 4 AM, with a copy of its data first', memory: 700,
      purpose: ['A private chat. Nothing leaves the house (`OPEN_WEBUI_PORT`). Local models are smaller. Run `./homelab logs open-webui` to look.'],
      everyday: [...storeGuide.everyday, '**Pause:** stop it: `./homelab stop open-webui`.', '**Feeds:** use `https://ai.example.com/api/feed`.'],
      connects: storeGuide.connects.map((l) => ({ ...l, sso: l.id === 'pocket-id' })) }, kopia: { ...guides.kopia, connects: storeGuide.connects } } }, run: async (page) => {
    await findApp(page, 'Open WebUI');
    await installSheet(page, 'open-webui');
    const about = page.locator('#storeNotes .storeabout');
    await about.locator('p:text-is("A private chat. Nothing leaves the house.")').waitFor({ timeout: 5000 });
    await about.locator('button:text-is("More")').click();
    await about.locator('p:text-is("A private chat. Nothing leaves the house. Local models are smaller.")').waitFor({ timeout: 2000 });
    const open = await page.evaluate(() => [...document.querySelectorAll('#storeNotes .storeabout, #storeNotes .storeuse, #storeFacts')].map((e) => e.textContent).join(' '));
    if (/\.\/homelab|OPEN_WEBUI_PORT|example\.com|TAILSCALE_HOST/.test(open)) throw new Error('plumbing in the page\u2019s words: ' + open);
    const feeds = await page.textContent('#storeNotes .storetips > div:has(dt:text-is("Feeds")) dd');
    if (feeds !== 'Use its address, then /api/feed.') throw new Error('an address with a path reads: ' + feeds);
    if (await page.locator('#storeNotes .storetips dt:text-is("Pause")').count()) throw new Error('a command shows in Day to day');
    await page.click('#storeNotes .storedocs summary:has-text("Setting it up")');
    await page.waitForSelector('#storeNotes .storedocs li:has-text("./homelab stop open-webui")', { timeout: 2000 });
    await page.waitForSelector('#storeNotes .storedocs li:has-text("./homelab logs open-webui")', { timeout: 2000 });
    await page.waitForSelector('#storeFacts .guidefact:has(dt:text-is("Updates")) dd span:text-is("Nightly")', { timeout: 2000 });
    if (await page.locator('#storeNotes .storeappstate:text-is("SSO")').count() !== 1) throw new Error('SSO is not on Pocket ID\u2019s row alone');
    await closeSheet(page);
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    await page.waitForSelector('#storeNotes .storeapp:has(strong:text-is("Pocket ID"))', { timeout: 5000 });
    if (await page.locator('#storeNotes .storeappstate:text-is("SSO")').count()) throw new Error('SSO shows before it is set up');
  } },
  // An app's page before it's installed reads its note: what it does, the day to day, what it works with (each opening
  // its own page), setting it up, and where to read more; and what it can replace, at its price, from Subscriptions.
  { name: 'Find an app: its page says what it does and what it replaces', screen: 'status', run: async (page) => {
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    await page.waitForSelector('#storeNotes .storeabout:has-text("A second backup of the homelab, made by different software")', { timeout: 5000 });
    await page.waitForSelector('#storeFacts .guidefact:has(dt:text-is("Memory")) dd span:text-is("About 300 MB")', { timeout: 3000 });
    // Setting it up, with its Terminal commands, folded until opened (the owner, Dec 18).
    if (await page.isVisible('#storeNotes .storedocs ol > li')) throw new Error('Setting it up shows its steps before it is opened');
    await page.click('#storeNotes .storedocs summary:has-text("Setting it up")');
    await page.waitForSelector('#storeNotes .storedocs ol > li code:text-is("./homelab install kopia")', { timeout: 3000 });
    // Day to day as rows, each tip's name to its left (the owner's picked mock-up, Dec 19).
    await page.waitForSelector('#storeNotes .storeuse .storetips dt:text-is("Snapshots")', { timeout: 3000 });
    if (await page.locator('#storeHead .storereplaces').count()) throw new Error('Kopia is not counted against a subscription, yet its page lists one');
    await page.click('#storeNotes .storelearn a:text-is("kopia.io")');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://kopia.io', null, { timeout: 3000 })
      .catch(async () => { throw new Error('Learn more opened ' + (await page.evaluate(() => window.__MOCK.opened))); });
    await page.click('#storeNotes .storeworks button:has-text("Duplicati")');
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
    await findApp(page, 'tandoor');
    await installSheet(page, 'tandoor');
    // What it replaces, once, under its name: one price, the year's; the monthly plan on hover (Dec 19).
    const strip = '#storeHead .storereplaces:has(strong:text-is("Plan to Eat"))';
    await page.waitForSelector(strip, { timeout: 5000 });
    if (!/^\$\d+ a year$/.test((await page.textContent(strip + ' .price')).trim())) throw new Error('its price: ' + await page.textContent(strip + ' .price'));
    if (!/\$5\.95 a month/.test(await page.getAttribute(strip, 'title') || '')) throw new Error('its monthly plan is not on hover');
    if (await page.locator('#storeNotes .storesaves, #storeNotes .storereplaces').count()) throw new Error('what it replaces is said twice');
    await closeSheet(page);
  } },
  // On a phone, the strip keeps Replaces, the service and its price on one line: how it replaces it, which would wrap
  // to a line of its own starting "·", is on hover only there, and still shown at the desktop's width.
  ...[[undefined, true], [['companion', 'can-change'], false]].map(([phone, shown]) => ({ name: `An app to add: what it replaces fits its strip${phone ? ', on the phone' : ''}`, screen: 'status', phone, run: async (page) => {
    await findApp(page, 'tandoor');
    await installSheet(page, 'tandoor');
    const strip = '#storeHead .storereplaces:has(strong:text-is("Plan to Eat"))';
    await page.waitForSelector(strip, { timeout: 5000 });
    if ((await page.isVisible(strip + ' .how')) !== shown) throw new Error(`how it replaces it is ${shown ? 'hidden' : 'shown'}`);
    if (!/does the same job|the same thing, at home|your own media instead/.test(await page.getAttribute(strip, 'title') || '')) throw new Error('how it replaces it is not on hover');
    // Its parts' tops within a few pixels of each other (baseline-aligned, of different sizes): one line.
    const spread = await page.$eval(strip, (e) => { const tops = [...e.children].filter((c) => c.checkVisibility()).map((c) => c.getBoundingClientRect().top); return Math.max(...tops) - Math.min(...tops); });
    if (spread > 8) throw new Error(`the strip wraps: its parts' tops ${Math.round(spread)}px apart`);
  } })),
  // Two apps that do the same job: an app's page says which one you already run and why one might keep one or both,
  // from whichever side the pair is written; an app you run is a tile of its own, not one to add.
  { name: 'Find an app: an app that does what one you run does says so', screen: 'status', run: async (page) => {
    await findApp(page, 'kavita');
    await installSheet(page, 'kavita');
    await page.locator('#storeFacts .aboutnote').filter({ hasText: 'You already run Komga: Both read comics and manga from the same folders' }).waitFor({ timeout: 5000 });
    await page.locator('#storeFacts .aboutnote').filter({ hasText: 'You already run Calibre-Web Automated: Both serve your e-books' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    // Written on Mealie's side, said on Tandoor's; Mealie is installed though stopped.
    await findApp(page, 'tandoor');
    await installSheet(page, 'tandoor');
    await page.locator('#storeFacts .aboutnote').filter({ hasText: 'You already run Mealie: Both keep recipes' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    await page.locator('#storeFacts .aboutnote').filter({ hasText: 'You already run Duplicati: Meant to run beside it' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    // Komga runs: its tile is its own, with no page to add it.
    await findApp(page, 'komga');
    await page.waitForSelector('#statusPart .cattile:not(.toadd)[data-app="komga"]', { timeout: 3000 });
    if (await page.locator('#statusPart .cattile.toadd[data-app="komga"]').count()) throw new Error('an app you run is offered to add');
  } },
  { name: 'Find an app as a Mac: Beszel sees the VM, Frigate the processor', screen: 'status', run: async (page) => {
    await pick(page, 'beszel');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("OrbStack\'s Linux VM")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'frigate');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("containers reach no Coral")', { timeout: 5000 });
  } },
  { name: 'Find an app as Windows: what Beszel and Frigate do there', screen: 'status', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2', machine: 'this PC' } }, run: async (page) => {
    await pick(page, 'beszel');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("Docker Desktop\'s WSL VM")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'frigate');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("NVIDIA card")', { timeout: 5000 });
  } },
  { name: 'Find an app as Linux: Beszel as everywhere, Frigate by hand', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine' } }, run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("a Coral or the graphics")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'beszel');
    if (await page.locator('#storeFacts .aboutnote').count()) throw new Error('Beszel has a note on Linux, where it sees the machine itself');
  } },
  { name: 'Find an app as SteamOS: Frigate with its AMD graphics', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }, run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#storeFacts .aboutnote:has-text("AMD graphics")', { timeout: 5000 });
  } },
  // A key .env holds already (the owner, Dec 18): one row, Set and Change, nothing in a field; installing sends
  // nothing for it, so .env keeps it; Change opens an empty field, and only what is typed there is sent.
  { name: 'A key set already is one row, kept as it is unless changed', screen: 'status', mock: { settings: settings.map((x) => (x.key === 'PROTONVPN_WIREGUARD_PRIVATE_KEY' ? { ...x, set: true } : x)) }, run: async (page) => {
    await pick(page, 'qbittorrent');
    const row = page.locator('#inputs .setrow[data-key="PROTONVPN_WIREGUARD_PRIVATE_KEY"]');
    await row.waitFor({ timeout: 5000 });
    if (!/ProtonVPN WireGuard key\s*Set\s*Change/.test((await row.textContent()).replace(/\s+/g, ' '))) throw new Error(`the row: ${await row.textContent()}`);
    if (await page.locator('#inputs input').count()) throw new Error('a field for a key set already');
    if (await page.locator('#settingsLeft').count()) throw new Error('a setting is counted as left');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#started .readyhead', { timeout: 10000 });
    const sent = await page.evaluate(() => window.__MOCK.installSent);
    if ('PROTONVPN_WIREGUARD_PRIVATE_KEY' in sent) throw new Error('the install sent the key it was to keep: ' + Object.keys(sent).join(', '));
    await closeSheet(page);
    await pick(page, 'sabnzbd');
    await page.click('#inputs .setrow[data-key="PROTONVPN_WIREGUARD_PRIVATE_KEY"] button:text-is("Change")', { timeout: 5000 });
    const field = page.locator('#inputs label.field', { has: page.locator('.fieldName:text-is("ProtonVPN WireGuard key")') }).locator('input');
    if ((await field.getAttribute('type')) !== 'password' || (await field.inputValue()) !== '') throw new Error('Change opened a field that is not empty and hidden');
    await page.waitForTimeout(400);
    if ('PROTONVPN_WIREGUARD_PRIVATE_KEY' in (await page.evaluate(() => window.__MOCK.planSent))) throw new Error('Change alone sent the key');
    await field.fill('wg-new');
    await page.waitForFunction(() => window.__MOCK.planSent?.PROTONVPN_WIREGUARD_PRIVATE_KEY === 'wg-new', null, { timeout: 3000 });
  } },
  // What an app to add says of itself, in values (the owner, Dec 18): no Replaces when it replaces nothing, what it
  // needs with its state now, the category as the sidebar names it.
  { name: 'An app to add: no empty Replaces, what it needs and its state now', screen: 'status', run: async (page) => {
    await pick(page, 'slskd');
    await page.waitForSelector('#storeFacts .storefact:has(dt:text-is("Needs")) dd:has-text("Gluetun")', { timeout: 5000 });
    if ((await page.textContent('#storeDep')).trim() !== 'Installs with it') throw new Error(`Gluetun's state: ${await page.textContent('#storeDep')}`);
    if (await page.locator('#storeHead .storereplaces').count()) throw new Error('Replaces shows with nothing in it');
    if (await page.locator('#statusStore :is(.tile, dt):text-is("Asks you")').count()) throw new Error('Asks you is back');
    if (!(await page.locator('#storeHead .pill.storecat:text-is("Media automation")').count())) throw new Error('the kind is not in sentence case');
    if (await page.locator('#storeFacts .tile').count()) throw new Error('the old Kind and Replaces tiles are back');
    await closeSheet(page);
    await pick(page, 'freshrss');
    await page.waitForSelector('#storeHead .storereplaces strong:text-is("Feedly Pro")', { timeout: 5000 });
  } },
  { name: 'Install sees Gluetun running', screen: 'status', mock: { status: { ...status, apps: [...status.apps, { ...status.apps[0], id: 'gluetun', name: 'Gluetun', state: 'running' }] } }, run: async (page) => {
    await pick(page, 'slskd');
    await page.waitForSelector('#storeDep.ok:text-is("Running")', { timeout: 5000 });
  } },
  { name: 'Nothing left to install says why', screen: 'status', run: async (page) => {
    // A set whose apps all run (Passwords: Vaultwarden): the plan says so, and Install is greyed out.
    await findApp(page, '');
    await openSet(page, 'passwords');
    await page.waitForSelector('#nothingToInstall:has-text("already running")', { timeout: 5000 });
    if (!(await page.isDisabled('#installBtn'))) throw new Error('Install should be greyed out');
  } },
  { name: 'A long plan scrolls, so Install stays in reach', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    await findApp(page, '');
    await openSet(page, 'arr');
    await page.waitForSelector('#plan .planLead', { timeout: 5000 });
    // The plan can still be growing after its first line shows (a slow runner): scroll to Install again until it
    // stops moving, then it must be within the window.
    let box = null, last = '';
    for (let i = 0; i < 20; i++) {
      await page.locator('#installBtn').scrollIntoViewIfNeeded();
      box = await page.locator('#installBtn').boundingBox();
      if (JSON.stringify(box) === last) break;
      last = JSON.stringify(box);
      await page.waitForTimeout(150);
    }
    if (!box || box.y + box.height > 720) throw new Error(`Install is out of reach: ${JSON.stringify(box)}`);
    // No box inside the page that scrolls on its own (the owner, Dec 18): the plan grows with the page.
    const inner = await page.$eval('#storePlan aside.plan', (p) => ({ overflow: getComputedStyle(p).overflowY, more: p.scrollHeight - p.clientHeight }));
    if (inner.overflow !== 'visible' || inner.more > 1) throw new Error('the plan scrolls inside itself: ' + JSON.stringify(inner));
    // Install sits above the settings, in view as the page opens.
    await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
    const top = await page.locator('#installBtn').boundingBox();
    if (!top || top.y + top.height > 720) throw new Error(`Install is not in view as the page opens: ${JSON.stringify(top)}`);
  } },
  { name: 'The plan in a few lines, asking for what an app needs', screen: 'status', run: async (page) => {
    await pick(page, 'qbittorrent');
    await page.waitForSelector('#inputs .fieldName:has-text("ProtonVPN WireGuard key")', { timeout: 5000 });
    if ((await page.textContent('#settingsLeft')).trim() !== '1 left') throw new Error(`the settings left: ${await page.textContent('#settingsLeft')}`);
    // Said once: the settings' count, not a line in the plan as well.
    if (/Waiting|After Gluetun|waits for/.test(await page.textContent('#plan'))) throw new Error('the plan repeats the setting it waits for: ' + await page.textContent('#plan'));
    // The plan says it in a few words (the owner, Dec 18): no sentence telling you to fill in what is below.
    if (/Fill in the settings below|fill in .* below/.test(await page.textContent('#plan'))) throw new Error('the plan still says to fill in the settings below');
    // Its help is behind its ⓘ, not under the field (the owner, Dec 18).
    if (await page.locator('#inputs .walk, #inputs .help').count()) throw new Error('the key\'s steps show before its ⓘ is pressed');
    await page.click('#inputs button.info[aria-label="About ProtonVPN WireGuard key"]');
    // A setting a picked app waits for is never called optional (usability task 3, item 19), and says where it's made.
    const help = await page.textContent('#inputs .walk');
    if (/optional/i.test(help) || !/Needed/.test(help) || !/account\.protonvpn\.com/.test(help)) throw new Error(`the key's help: ${help}`);
    await page.fill('#inputs input', 'wg-key-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
    const plan = (await page.textContent('#plan .planLead')).trim();
    if (plan !== 'Installs 1 app and 1 it needs') throw new Error(`the plan's line: ${plan}`);
    await closeSheet(page);
    if (await page.locator('#statusPart .cattile.set[data-set^="stack:"]').count()) throw new Error("a stack's own preset is a set");
  } },
  // Arr item 2: the VPN key's field walks through where to find it, step by step, and says first that it
  // needs a paid Proton plan; a button opens Proton's page for it.
  { name: 'The VPN key: a paid plan first, the steps, and Proton’s page a click away', screen: 'status', run: async (page) => {
    await pick(page, 'qbittorrent');
    await page.click('#inputs button.info', { timeout: 5000 });
    const walk = page.locator('#inputs .walk');
    await walk.waitFor({ timeout: 5000 });
    const lead = await walk.locator('.walkLead').textContent();
    if (!/paid Proton VPN plan/.test(lead) || !/free/.test(lead)) throw new Error(`the walkthrough doesn't start with the paid plan: ${lead}`);
    const steps = await walk.locator('ol > li').allTextContents();
    if (steps.length !== 4) throw new Error(`${steps.length} steps, not 4`);
    // In Proton's own order: Downloads in the left menu, the WireGuard form's parts 1 to 3, then part 4 (the server), the key.
    if (!/menu on the left/.test(steps[0]) || !/Router/.test(steps[1]) || !/NAT-PMP/.test(steps[1]) || !/part 4/.test(steps[2]) || !/PrivateKey/.test(steps[3])) throw new Error(`the steps: ${steps.join(' | ')}`);
    if (/PROTONVPN_|WIREGUARD_/.test(steps.join(' '))) throw new Error('a step names the setting by its code');
    await walk.locator('button:has-text("Open Proton’s WireGuard page")').click();
    const opened = await page.evaluate(() => window.__MOCK.opened);
    if (opened !== 'https://account.protonvpn.com/downloads') throw new Error(`opened ${opened}`);
  } },
  // Decypharr asks for the TorBox key the same way: a paid plan first, two steps, TorBox's page a click away,
  // and no code name on the screen.
  { name: 'Decypharr asks for the TorBox key, with where to find it', screen: 'status', run: async (page) => {
    await pick(page, 'decypharr');
    await page.waitForSelector('#inputs .fieldName:has-text("TorBox API key")', { timeout: 5000 });
    await page.click('#inputs button.info[aria-label="About TorBox API key"]');
    const walk = page.locator('#inputs .walk');
    if (!/paid TorBox plan/.test(await walk.locator('.walkLead').textContent())) throw new Error('the walkthrough leaves out the paid plan');
    const steps = await walk.locator('ol > li').allTextContents();
    if (steps.length !== 2 || !/Settings/.test(steps[0]) || !/API Key/.test(steps[1])) throw new Error(`the steps: ${steps.join(' | ')}`);
    if (/TORBOX_|DECYPHARR_/.test(await page.textContent('#inputs'))) throw new Error('the sheet names a setting by its code');
    await walk.locator('button:has-text("Open TorBox settings")').click();
    const opened = await page.evaluate(() => window.__MOCK.opened);
    if (opened !== 'https://torbox.app/settings') throw new Error(`opened ${opened}`);
    await page.fill('#inputs input', 'tb-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
  } },
  // slskd asks for a Soulseek login: no sign-up page to send anyone to, no code name on the screen, and its own
  // page login never asked (the install makes it).
  { name: 'slskd asks for a Soulseek login, with no sign-up to find', screen: 'status', run: async (page) => {
    await pick(page, 'slskd');
    await page.waitForSelector('#inputs .fieldName:has-text("Soulseek user name")', { timeout: 5000 });
    const names = await page.locator('#inputs .fieldName').allTextContents();
    if (!names.includes('Soulseek password')) throw new Error(`the fields: ${names.join(' | ')}`);
    if (names.some((n) => /slskd/.test(n))) throw new Error(`asks for slskd's own login: ${names.join(' | ')}`);
    await page.click('#inputs button.info[aria-label="About Soulseek user name"]');
    const walk = page.locator('#inputs .walk', { hasText: 'Soulseek' });
    if (!/No sign-up/.test(await walk.locator('.walkLead').textContent())) throw new Error('the walkthrough sends them to sign up');
    if (await walk.locator('button').count()) throw new Error('a page to open, where there is none');
    if (/SOULSEEK_|SLSKD_/.test(await page.textContent('#inputs'))) throw new Error('the sheet names a setting by its code');
    if (/qBittorrent/.test(await page.textContent('#inputs'))) throw new Error('the VPN key is said to be for qBittorrent alone');
    const field = (name) => page.locator('#inputs label.field', { has: page.locator(`.fieldName:text-is("${name}")`) }).locator('input');
    if (await field('Soulseek user name').getAttribute('type') !== 'text' || await field('Soulseek password').getAttribute('type') !== 'password') {
      throw new Error('the user name or password typed in the wrong kind of field');
    }
    await field('Soulseek user name').fill('listener');
    await field('Soulseek password').fill('pw');
    // With its login typed, only the VPN's key is left: the count says so, and no line waits on Gluetun, which that key is for.
    await page.waitForSelector('#storePlan :text-is("1 left")', { timeout: 5000 });
    if (/Waiting|After Gluetun/.test(await page.textContent('#plan'))) throw new Error('a wait the key below settles: ' + await page.textContent('#plan'));
    if (/Soulseek/.test(await page.textContent('#plan'))) throw new Error('still waiting on the Soulseek login');
  } },
  // DroppedNeedle asks nothing at install (Connect apps makes its login), says it goes with slskd and Navidrome,
  // and its install starts it alone.
  { name: 'Store: without a guide, Install ends where the page does', screen: 'status', run: async (page) => {
    await pick(page, 'droppedneedle');
    await page.waitForSelector('#statusStore.inhead #installBtn', { timeout: 5000 });
    const [b, s] = [await page.locator('#installBtn').boundingBox(), await page.locator('#statusStore').boundingBox()];
    if (Math.abs(b.x + b.width - s.x - s.width) > 1) throw new Error(`Install stops ${Math.round(s.x + s.width - b.x - b.width)}px short of the page's edge`);
  } },
  { name: 'ReadMeABook installs without asking anything, and brings its database', screen: 'status', run: async (page) => {
    await pick(page, 'readmeabook');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    if (await page.locator('#inputs .fieldName').count()) throw new Error(`asks for: ${(await page.locator('#inputs .fieldName').allTextContents()).join(' | ')}`);
    const said = await page.textContent('main');
    if (!/Audiobookshelf/.test(said)) throw new Error("doesn't say it goes with Audiobookshelf");
    if (/READMEABOOK_|readmeabook-db/.test(said)) throw new Error('a setting or its database named by its code');
  } },
  { name: 'SeerrNG asks for one thing, a Hardcover key, and says how to get it', screen: 'status', run: async (page) => {
    await pick(page, 'seerrng');
    await page.waitForSelector('#inputs input', { timeout: 5000 });
    const asked = await page.locator('#inputs .fieldName').allTextContents();
    if (asked.length !== 1 || !/Hardcover/.test(asked[0])) throw new Error(`asks for: ${asked.join(' | ')}`);
    // What it needs comes first, Install after it: a greyed button above an unseen box looks broken.
    const [box, btn] = [await page.locator('#inputs').boundingBox(), await page.locator('#installBtn').boundingBox()];
    if (btn.y < box.y + box.height - 1) throw new Error(`Install at ${Math.round(btn.y)}, above what it asks for, which ends at ${Math.round(box.y + box.height)}`);
    await page.click('#inputs button.info');
    if (!/hardcover\.app/.test(await page.textContent('#inputs .walk'))) throw new Error('no steps to get the key');
    if (/HARDCOVER_|CHAPTARRNG_|SEERRNG_/.test(await page.textContent('main'))) throw new Error('a setting named by its code');
    await page.fill('#inputs input', 'key-for-test');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
  } },
  { name: 'ROMarrNG installs without asking anything, and says it goes with SeerrNG and RomM', screen: 'status', run: async (page) => {
    await pick(page, 'romarrng');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    if (await page.locator('#inputs input').count()) throw new Error('asks for something');
    const said = await page.textContent('main');
    if (!/SeerrNG/.test(said) || !/RomM/.test(said)) throw new Error("doesn't say what it goes with");
    if (/ROMARRNG_/.test(said)) throw new Error('a setting named by its code');
  } },
  { name: 'Kapowarr asks for one thing, a Comic Vine key, and says how to get it', screen: 'status', run: async (page) => {
    await pick(page, 'kapowarr');
    await page.waitForSelector('#inputs input', { timeout: 5000 });
    const asked = await page.locator('#inputs .fieldName').allTextContents();
    if (asked.length !== 1 || !/Comic Vine/.test(asked[0])) throw new Error(`asks for: ${asked.join(' | ')}`);
    await page.click('#inputs button.info');
    if (!/comicvine\.gamespot\.com/.test(await page.textContent('#inputs .walk'))) throw new Error('no steps to get the key');
    if (/COMICVINE_|KAPOWARR_/.test(await page.textContent('main'))) throw new Error('a setting named by its code');
    await page.fill('#inputs input', 'key-for-test');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
  } },
  { name: 'A setting already saved is one line: its name, Set, Change', screen: 'status', run: async (page) => {
    await pick(page, 'paperless-ai');
    const row = page.locator('#inputs .field.setrow').first();
    await row.waitFor({ timeout: 5000 });
    const [n, c] = [await row.locator('.fieldName').boundingBox(), await row.locator('button').boundingBox()];
    if (c.x < n.x + n.width || Math.abs(c.y + c.height / 2 - n.y - n.height / 2) > 12) throw new Error('stacked, not on one line');
  } },
  { name: 'DroppedNeedle installs without asking anything', screen: 'status', run: async (page) => {
    await pick(page, 'droppedneedle');
    // It alone, nothing to fill in: Install by its name, the Plan card's "Installs 1 app" not shown (Dec 19).
    await page.waitForSelector('#storePlan #installBtn:not([disabled])', { timeout: 5000 });
    if (await page.isVisible('#storePlan .planLead')) throw new Error('a Plan card for the one app');
    // No guide and no plan card beside them: its facts start at the page's edge, not half way across it.
    const [facts, head] = await page.evaluate(() => ['#storeFacts', '#storeHead'].map((s) => Math.round(document.querySelector(s).getBoundingClientRect().left)));
    if (facts !== head) throw new Error(`its facts start ${facts - head}px in, beside nothing`);
    if (await page.locator('#inputs .fieldName').count()) throw new Error(`asks for: ${(await page.locator('#inputs .fieldName').allTextContents()).join(' | ')}`);
    if (/DROPPEDNEEDLE_|SLSKD_/.test(await page.textContent('main'))) throw new Error('a setting named by its code');
  } },
  // Arr item 7: one plain question instead of quality profiles. Picking Sonarr asks "What do you mostly watch on?", with
  // Save space chosen at first (the owner's answer, Nov 21) and its size said; another answer is a click, and no code shows.
  { name: 'Choosing Sonarr asks what you mostly watch on, Save space first', screen: 'status', run: async (page) => {
    await pick(page, 'sonarr');
    const q = page.locator('#inputs .question');
    await q.waitFor({ timeout: 5000 });
    if (!/What do you mostly watch on\?/.test(await q.textContent())) throw new Error('no question');
    const pressed = async () => (await q.locator('.choices [role=radio][aria-checked="true"] .choicename').allTextContents()).join();
    if (await pressed() !== 'Save space' || !/2–4 GB a film/.test(await q.locator('[aria-checked="true"] .choicedetail').textContent())) throw new Error(`at first: ${await pressed()}`);
    await q.locator('button:has-text("A 4K TV")').click();
    await page.waitForFunction(() => document.querySelector('#inputs .question [aria-checked="true"] .choicename')?.textContent === 'A 4K TV', null, { timeout: 3000 });
    if (!/15–25 GB/.test(await q.locator('[aria-checked="true"] .choicedetail').textContent())) throw new Error('the 4K answer says no size');
    // One list, each answer with its size beside it (the owner, Dec 28): no loose buttons, no size under them for one alone.
    if (await q.locator('.answers, .help, button.small').count()) throw new Error('the loose buttons are still there');
    if (await q.locator('.choicedetail').count() !== 3) throw new Error('an answer says no size until picked');
    await assertCleanLayout(page);
    if (/MEDIA_QUALITY|save-space/.test(await q.textContent())) throw new Error('the question shows its code');
  } },
  // Usability task 3, item 20: picking qBittorrent alone offers no "Connect the apps for me" (nothing to connect it to);
  // the VPN tunnel it brings shows ticked and greyed while it's needed; and Done names the tunnel too.
  { name: 'Installing: qBittorrent alone, no Connect the apps, its tunnel planned, and Done names it', screen: 'status', run: async (page) => {
    await pick(page, 'qbittorrent');
    await page.waitForSelector('#inputs .fieldName:has-text("ProtonVPN WireGuard key")', { timeout: 5000 });
    await page.fill('#inputs input', 'wg-key-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
    if (await page.isVisible('#wireRow')) throw new Error('Connect the apps for me is offered with nothing to connect qBittorrent to');
    if (!/Gluetun/.test(await page.textContent('#plan'))) throw new Error('the plan leaves out the tunnel qBittorrent brings');
    if (/helper|download client/i.test(await page.textContent('#planBox, #plan'))) throw new Error('the plan says helper or download client');
    await page.click('#installBtn');
    await page.waitForSelector('#started .readyhead', { timeout: 10000 });
    const done = await page.textContent('#started');
    if (!/Gluetun/.test(done)) throw new Error(`Done leaves out the tunnel: ${done}`);
    // The finished install is the card (the owner, Dec 21): ready, the tunnel a line of names, Open and Done; the plan,
    // the greyed Install, the bar, the rows and the settings gone, and no log.
    const card = await page.evaluate(() => {
      const seen = (sel) => { const e = document.querySelector(sel); return !!e && e.checkVisibility(); };
      return {
        head: document.querySelector('#started .readyhead')?.textContent, also: document.querySelector('#alsoStarted')?.textContent,
        buttons: [...document.querySelectorAll('#started .readyacts button')].map((b) => b.textContent),
        plan: seen('#plan'), install: seen('#installBtn'), bar: seen('#installProgress'), rows: seen('#installApps li'), inputs: seen('#inputs .field'),
        nothing: [...document.querySelectorAll('aside.plan *')].some((e) => e.checkVisibility() && /Nothing selected yet/.test(e.textContent)),
        gluetunWords: /tunnel that|traffic is forced/.test(document.querySelector('#started').textContent),
      };
    });
    if (card.head !== '✓qBittorrent is ready' || card.also !== 'With Gluetun · Running' || card.buttons.at(-1) !== 'Done') throw new Error('the card: ' + JSON.stringify(card));
    if (card.plan || card.install || card.bar || card.rows || card.inputs || card.nothing || card.gluetunWords) throw new Error('left in the card: ' + JSON.stringify(card));
  } },
  // Usability task 3, item 18: picking Frigate, the plan says where its recordings go and the room there; once it's
  // installed, Done says what to do next (add a camera).
  { name: 'Installing: Frigate’s plan says where recordings go, and Done what to do next', screen: 'status', run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#plan :text("Frigate’s recordings go to"), #plan :text("Frigate\'s recordings go to")', { timeout: 5000 });
    const plan = await page.textContent('#plan');
    if (!/recordings go to \/Volumes\/Media\/frigate, on a drive with 1\.6 TB free/.test(plan) || !/Settings › Frigate picks another folder/.test(plan)) throw new Error(`the plan: ${plan}`);
    await page.click('#installBtn');
    await page.waitForSelector('#started .readyhead:has-text("Frigate is ready")', { timeout: 10000 });
    if (!/Next: add your camera/.test(await page.textContent('#started'))) throw new Error(`Done says nothing to do next: ${await page.textContent('#started')}`);
  } },
  // Big text in the smallest window: the sidebar is a rail of icons, each still named, and no badge on it but Home's count (the owner,
  // Nov 28: no badges in the sidebar; Dec 10: Home's count says what needs a look), whole on its icon.
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }], ['GNOME', { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine', desktop: 'gnome' } }]]
    .map(([sys, m]) => ({ name: `The sidebar becomes icons when the text is big for the window, ${sys}`, screen: 'status', mock: m, run: async (page) => {
      await page.setViewportSize({ width: 860, height: 560 });
      await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() !== '', null, { timeout: 5000 });
      const nav = async () => page.evaluate(() => {
        const n = document.querySelector('nav'), b = document.querySelector('nav button[data-screen="status"]'), label = b.querySelector('span:not(.count)'), count = b.querySelector('.count');
        const r = b.getBoundingClientRect(), c = count.getBoundingClientRect(), z = parseFloat(getComputedStyle(document.documentElement).zoom) || 1;
        return { width: n.getBoundingClientRect().width / z, label: label.getBoundingClientRect().width, badge: c.width > 0, badgeIn: c.left >= r.left - 1 && c.right <= r.right + 1 && c.top >= r.top - 1 && c.bottom <= r.bottom + 1, others: [...n.querySelectorAll('.count:not(#statusCount)')].some((x) => x.getBoundingClientRect().width > 0), cut: n.scrollHeight > n.clientHeight + 1 && getComputedStyle(n).overflowY === 'hidden' };
      });
      const wide = await nav();
      // At text size 1 the screens are the strip's icons (each named for a screen reader) and the open screen's menu has its names.
      const menuLabel = await page.evaluate(() => document.querySelector('#statusSide .finmenuitem span')?.getBoundingClientRect().width || 0);
      if (wide.width < 180 || menuLabel < 20) throw new Error(`at text size 1 the sidebar is ${Math.round(wide.width)}px with its menu's names hidden`);
      for (const zoom of ['1.5', '2']) {
        await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
        await page.waitForTimeout(100);
        const rail = await nav();
        if (rail.width > 80) throw new Error(`at text size ${zoom} the sidebar is still ${Math.round(rail.width)}px wide`);
        if (rail.label > 3) throw new Error(`at text size ${zoom} the screen names still show in the rail`);
        if (!rail.badge || !rail.badgeIn) throw new Error(`at text size ${zoom} Home's count is ${rail.badge ? 'past its button' : 'hidden'}`);
        if (rail.others) throw new Error(`at text size ${zoom} another screen has a badge in the sidebar`);
        if (rail.cut) throw new Error(`at text size ${zoom} the sidebar is cut off at the bottom`);
        if (await page.getByRole('button', { name: /^Home/ }).count() !== 1) throw new Error('the Home button lost its name');
        // Analytics' arrow lay over its icon in the rail (Dec 24), and Analytics couldn't be opened: each icon takes its own press.
        const covered = await page.evaluate(() => [...document.querySelectorAll('#statusSide .finmenuitem')].filter((x) => { x.scrollIntoView({ block: 'nearest' }); const r = x.getBoundingClientRect(); if (!r.width) return false; const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return at && !x.contains(at); }).map((x) => x.dataset.key));
        if (covered.length) throw new Error(`at text size ${zoom} something lies over the icons of ${covered}`);
        const right = await page.evaluate(() => { const n = document.querySelector('nav').getBoundingClientRect(); return [...document.querySelectorAll('#statusSide .finmenuitem svg')].filter((x) => { const r = x.getBoundingClientRect(); return r.width && Math.abs((r.left + r.right) / 2 - (n.left + n.right) / 2) > 6; }).length; });
        if (right) throw new Error(`at text size ${zoom} ${right} icons are off the rail's middle`);
      }
      await toBackups(page);
    } })),
  // A long name and a long address (a deep subdomain on your own domain): the page wraps them, in a wide window and a narrow one.
  ...[[1280, 800, '1'], [860, 560, '1.25']].map(([w, h, zoom]) => ({ name: `A long name and address fit an app’s page, ${w}×${h} at text size ${zoom}`, screen: 'app:vikunja',
    mock: { ...pageMock, status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, name: 'Vikunja for the whole extended family and friends', address: 'todo.household-projects.snooper42-homelab-wizard.example.com' } : a)) } }, run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
      await page.waitForSelector('#app h1:has-text("extended family")', { timeout: 5000 });
      await page.waitForTimeout(200);
      const bad = await page.evaluate(() => {
        const m = document.querySelector('main'), screen = document.querySelector('#app').getBoundingClientRect(), out = [];
        if (m.scrollWidth > m.clientWidth + 1) out.push(`the page scrolls sideways (${m.scrollWidth}px in ${m.clientWidth}px)`);
        const address = [...document.querySelectorAll('#app .tile .value')].find((v) => v.textContent.includes('household-projects'));
        if (!address) out.push('no address shown');
        else if (address.scrollWidth > address.clientWidth + 1 || getComputedStyle(address).textOverflow === 'ellipsis') out.push('the address is cut short');
        for (const e of document.querySelectorAll('#app h1, #appMore button.danger')) if (e.getBoundingClientRect().right > screen.right + 1) out.push(`${e.textContent.trim().slice(0, 30)} sticks out`);
        return out;
      });
      if (bad.length) throw new Error(bad.join('; '));
    } })),
  { name: 'A long search without spaces wraps its no-match line', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await findApp(page, 'Supercalifragilisticexpialidocious'.repeat(3));
    await page.waitForSelector('#statusPart .catnone:has-text("None by that name")', { timeout: 5000 });
    const wide = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollWidth > m.clientWidth + 1 ? `${m.scrollWidth}px in ${m.clientWidth}px` : ''; });
    if (wide) throw new Error(`the screen scrolls sideways: ${wide}`);
  } },
  // Big text: the sheets, the update line, and the screens' columns go by the room there is at the text size.
  ...[[860, 560, '1.5'], [860, 560, '2'], [1280, 800, '2']].map(([w, h, zoom]) => ({ name: `A sheet stays inside the window, ${w}×${h} at text size ${zoom}`, screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    const out = await page.evaluate(() => {
      const r = document.getElementById('cliPanel').getBoundingClientRect(), b = [...document.querySelectorAll('#cliActions button')].find((e) => /Update all/.test(e.textContent)).getBoundingClientRect();
      return [r.left < -1 || r.right > innerWidth + 1 || r.top < -1 || r.bottom > innerHeight + 1 ? `the sheet is ${Math.round(r.left)},${Math.round(r.top)} to ${Math.round(r.right)},${Math.round(r.bottom)} in a ${innerWidth}×${innerHeight} window` : '',
        b.left < 0 || b.right > innerWidth ? 'Update all is out of the window' : ''].filter(Boolean);
    });
    if (out.length) throw new Error(out.join('; '));
  } })),
  { name: 'Leaving an app’s page to add takes its plan away, and Forward brings it back', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await openSet(page, 'files');
    await page.waitForSelector('#plan .planLead', { timeout: 5000 });
    // Back leaves it (the plan goes), and Forward is the set's page again, with its plan.
    await page.keyboard.press('Meta+BracketLeft');
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
    await page.waitForSelector('#plan:has-text("Nothing selected yet")', { state: 'attached', timeout: 5000 });
    await page.keyboard.press('Meta+BracketRight');
    await page.waitForSelector('#storePlan #plan .planLead', { timeout: 5000 });
  } },
  { name: 'Find an app puts the matches first, and the sets back once cleared', screen: 'status', run: async (page) => {
    await findApp(page, 'memos');
    await page.waitForSelector('#statusPart .cattile[data-app="memos"]', { timeout: 5000 });
    if (await page.locator('#statusPart .cattile.set').count()) throw new Error('the sets stayed while searching');
    await page.fill('#statusPart .catfind input', '');
    await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 });
  } },
  { name: 'Install shows a row per app', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await openSet(page, 'files');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#installProgress:not([hidden]) .step', { timeout: 5000 });
    await page.waitForSelector('#installApps li', { timeout: 5000 });
    await page.waitForSelector('#started .readyhead', { timeout: 10000 });
    if (await page.$$eval('#installApps li:not(.done)', (l) => l.length)) throw new Error('an app row did not finish');
    if (await page.$$eval('#installProgress .step', (e) => e[0].textContent) !== 'Done') throw new Error('the bar did not end on Done');
    // Several apps: a row each with its Open, and the bar and rows give way to the card.
    if (!/^✓\d+ apps are ready$/.test(await page.textContent('#started .readyhead'))) throw new Error(`the card's head: ${await page.textContent('#started .readyhead')}`);
    if (!(await page.locator('#started .readyapps li').count())) throw new Error('no row per app ready');
    if (await page.isVisible('#installProgress') || await page.isVisible('#installApps li') || await page.isVisible('#installBtn')) throw new Error('the bar, rows or Install stayed with the card');
  } },
  // A finished install can be put away: Close takes the bar, the rows, the details, and Ready to open away, and the
  // focus goes to the search, to pick what is next.
  // A finished install can be put away: Close takes the sheet, the bar, the rows, the details, and Ready to open away.
  { name: 'A finished install closes', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await openSet(page, 'files');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#started #installClose', { timeout: 10000 });
    await page.click('#installClose');
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 2000 });
    const left = await page.evaluate(() => ({
      bar: !document.getElementById('installProgress').hidden,
      rows: document.querySelectorAll('#installApps li').length,
      started: !!document.querySelector('#started h2'),
      installed: document.querySelector('aside.plan').classList.contains('installed'),
    }));
    if (left.bar || left.rows || left.started || left.installed) throw new Error(`left behind: ${JSON.stringify(left)}`);
  } },
  // DEV-21: Update all apps now, running: a step naming many apps says how many ("Updating 13 apps", never the groups' "2 of 2" after it, their
  // names on hover), each row has its app's logo, and each row's bar is a thin bar, never the empty white pill Library's
  // floating bar made of it.
  { name: 'Update all apps now: how many apps, a logo per row, and thin bars', screen: 'status', mock: updateAllRunning, run: async (page) => {
    await openUpdateAllRunning(page);
    const step = page.locator('#cliProgress .step');
    if ((await step.textContent()) !== 'Updating 13 apps') throw new Error(`the step: ${await step.textContent()}`);
    const names = await step.getAttribute('title');
    if (!/^Sonarr, Radarr, Lidarr, /.test(names || '') || names.split(', ').length !== 13) throw new Error(`its names on hover: ${names}`);
    const rows = await page.$$eval('#cliApps li', (l) => l.map((li) => ({ logo: !!li.querySelector('.appmark'), bar: !!li.querySelector('.jobappbar'), pill: !!li.querySelector('.jobbar') })));
    if (rows.length !== 13 || rows.some((r) => !r.logo || !r.bar)) throw new Error(`rows: ${JSON.stringify(rows)}`);
    if (rows.some((r) => r.pill)) throw new Error('a row still has the floating bar\'s class');
    const bar = await page.$eval('#cliApps li .jobappbar', (e) => { const s = getComputedStyle(e); return { h: e.getBoundingClientRect().height, shadow: s.boxShadow, position: s.position }; });
    if (bar.h > 6 || bar.shadow !== 'none' || bar.position === 'sticky') throw new Error(`a row's bar: ${JSON.stringify(bar)}`);
  } },
  // The owner, Dec 21, 0.68.0: "Checking Ghostfolio · 7 of 9" over ten rows and more, each Downloaded one still turning.
  // The steps are groups of apps, so the fetch says Getting updates with no count and fills the bar's first half; an app
  // whose image is here waits still; once updating starts, the apps with nothing new give up their rows.
  { name: 'Update all apps now: getting the updates, then updating, never a count that is not the rows\'', screen: 'status', mock: updateFour, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Hide")', { timeout: 5000 });
    await page.waitForTimeout(400);
    const say = (name, data) => page.evaluate(([n, d]) => window.__emit(n, d), [name, data]);
    const row = (app, name, stage, words, percent = -1, done = false) => say('job:app', { app, name, stage, words, percent, done, failed: false });
    const at = () => page.evaluate(() => ({ step: document.querySelector('#cliProgress .step').textContent, tip: document.querySelector('#cliProgress .step').title,
      bar: parseFloat(document.querySelector('#cliProgress .fill').style.width), rows: [...document.querySelectorAll('#cliApps li')].map((li) => ({
        name: li.querySelector('.jobname').textContent, turning: !!li.querySelector('.jobmark.busy'), here: !!li.querySelector('.jobmark.here'), tip: li.querySelector('.jobwords').title })) }));
    await say('cli:step', { n: 1, total: 2, text: 'Checking sonarr, radarr, bazarr' });
    for (const [id, name] of [['sonarr', 'Sonarr'], ['radarr', 'Radarr'], ['bazarr', 'Bazarr']]) await row(id, name, 'downloaded', 'Downloaded', 100);
    // The list said four: one it couldn't check is fetched too, to find out, with no row (the owner, Dec 21: the
    // screen before showed 3 apps, this one nine).
    await row('ntfy', 'ntfy', 'downloading', 'Downloading');
    await row('ntfy', 'ntfy', 'downloaded', 'Downloaded', 100);
    await say('cli:step', { n: 2, total: 2, text: 'Checking ghostfolio' });
    await row('ghostfolio', 'Ghostfolio', 'downloading', 'Downloading');
    const got = await at();
    if (got.step !== 'Getting updates' || got.tip || got.bar > 50) throw new Error('getting them: ' + JSON.stringify(got));
    if (got.rows.length !== 4 || got.rows.some((r) => r.turning !== (r.name === 'Ghostfolio') || r.here === r.turning || r.tip)) throw new Error('its rows: ' + JSON.stringify(got.rows));
    await row('ghostfolio', 'Ghostfolio', 'downloaded', 'Downloaded', 100);
    // One group left to update (a step of 1): still said, in the bar's second half, with only the app that moves.
    await say('cli:step', { n: 1, total: 1, text: 'Updating sonarr' });
    await row('sonarr', 'Sonarr', 'starting', 'Starting');
    const up = await at();
    if (up.step !== 'Updating Sonarr' || up.bar < 50) throw new Error('updating: ' + JSON.stringify(up));
    if (up.rows.map((r) => r.name).join() !== 'Sonarr' || !up.rows[0].turning) throw new Error('its rows: ' + JSON.stringify(up.rows));
    // It had a new image after all: now it has its row.
    await row('ntfy', 'ntfy', 'starting', 'Starting');
    const both = (await at()).rows.map((r) => r.name).join();
    if (both !== 'Sonarr,ntfy') throw new Error('an unchecked app that moves has no row: ' + both);
  } },
  { name: 'A command shows its plan; Cancel or Escape leaves it unrun', screen: 'status', run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Close")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    const ran = await page.evaluate(() => (window.__MOCK.homelabRan || []).length);
    if (ran !== 0 || (await page.evaluate(() => window.__MOCK.calls.UpdatePlan)) !== 2) throw new Error(`expected the plan read twice as data and no run, the CLI ran ${ran} times`);
  } },
  // A held click, as a hand gives one (the owner, Dec 19): the button down on an item, up a moment later. The menu
  // hid on the press, so WebKit dropped the click and none of the three did anything; each now does its job, and
  // More… is closed once it has.
  { name: 'More…: a held click on each item does its job', screen: 'status', run: async (page) => {
    for (const [id, did] of [['connect', () => window.__MOCK.calls.Wire >= 1 && !document.getElementById('connectSheet')?.hidden],
      ['cleanup', () => !document.getElementById('cliPanel').hidden],
      ['pauseUpdates', () => window.__MOCK.calls.SetUpdatesPaused >= 1]]) {
      await page.keyboard.press('Escape');
      await page.evaluate(() => { for (const id of ['cliPanel', 'connectSheet']) { const e = document.getElementById(id); if (e) e.hidden = true; } });
      await page.click('#statusMore', { timeout: 5000 });
      const b = await page.locator('#' + id).boundingBox();
      await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
      await page.mouse.down();
      await page.waitForTimeout(120);
      await page.mouse.up();
      await page.waitForFunction(did, null, { timeout: 3000 }).catch(() => { throw new Error(`a held click on #${id} did nothing`); });
      if (await page.isVisible('#statusMenu')) throw new Error(`More… stayed open after #${id}`);
    }
  } },
  // The owner's iPhone, Jan 1: a failed app's › fell on a line of its own, over an empty gap, and the count at the top was cut.
  { name: 'Connect apps on a phone: a failed app is one line with its › at the end, and the count is whole', screen: 'status', phone: ['companion', 'can-change'], mock: { wireLinks: [...wiredLinks, { text: 'Kapowarr leaves finished comics for Library', app: 'kapowarr', label: 'Leaves finished comics for Library', state: 'failed', detail: "Kapowarr didn't answer" }, { text: 'Kapowarr searches', app: 'kapowarr', label: 'Searches', state: 'failed', detail: "Kapowarr didn't answer", blocked: true }] }, run: async (page) => {
    await page.evaluate(() => document.getElementById('connect')?.click());
    const row = page.locator('#connectSheet .trouble[data-app="kapowarr"]');
    await row.waitFor({ timeout: 5000 });
    if (/…/.test(await page.textContent('#connectSummary'))) throw new Error('the count looks cut while it connects');
    for (const width of [320, 360, 390, 430]) {
      await page.setViewportSize({ width, height: 844 });
      await page.waitForTimeout(60);
      const m = await row.evaluate((r) => { const a = r.querySelector('.connectname').getBoundingClientRect(), b = r.querySelector('.connectmore').getBoundingClientRect(); return { off: Math.round((b.top + b.bottom - a.top - a.bottom) / 2), after: b.left >= a.right - 1 }; });
      if (Math.abs(m.off) > 4 || !m.after) throw new Error(`${width}px: the › is ${m.off}px off its app's line`);
      const sum = await page.$eval('#connectSummary', (e) => { const r = document.createRange(); r.selectNodeContents(e); const q = [...r.getClientRects()], s = e.closest('.sheet').getBoundingClientRect(); return { lines: new Set(q.map((x) => Math.round(x.top))).size, over: Math.max(...q.map((x) => x.right)) - s.right + 12, cut: e.scrollWidth - e.clientWidth }; });
      if (sum.lines > 1 || sum.over > 0 || sum.cut > 0) throw new Error(`${width}px: the count is cut or broken: ${JSON.stringify(sum)}`);
    }
  } },
  // Why Kapowarr failed and what to do next, whole at a phone's width, each under its own rule.
  { name: 'Connect apps on a phone: Kapowarr says why it failed and what to do next, all of it in view', screen: 'status', phone: ['companion', 'can-change'], mock: { wireLinks: [...wiredLinks, { text: 'Kapowarr leaves finished comics for Library', app: 'kapowarr', label: 'Leaves finished comics for Library', state: 'failed', detail: "Kapowarr can't write its database (disk I/O error): restart Kapowarr, then connect again" }, { text: 'Kapowarr searches', app: 'kapowarr', label: 'Searches the way Prowlarr does', state: 'failed', detail: "Kapowarr can't reach the internet through the VPN: check Gluetun is up, then connect again" }] }, run: async (page) => {
    await page.evaluate(() => document.getElementById('connect')?.click());
    const row = page.locator('#connectSheet .trouble[data-app="kapowarr"]');
    await row.waitFor({ timeout: 5000 });
    await row.locator('.connectmore').click();
    const said = await row.locator('.connectrules .muted').allTextContents();
    if (!/disk I\/O error\): restart Kapowarr, then connect again$/.test(said[0]) || !/through the VPN: check Gluetun is up/.test(said[1])) throw new Error(`said: ${said}`);
    for (const width of [320, 390, 430]) {
      await page.setViewportSize({ width, height: 844 });
      await page.waitForTimeout(60);
      const bad = await row.evaluate((r) => { const s = r.closest('.sheet').getBoundingClientRect(); return [...r.querySelectorAll('.connectrules span')].filter((e) => { const b = e.getBoundingClientRect(); return e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).display !== 'inline' || b.left < s.left || b.right > s.right || b.height < 1; }).map((e) => e.textContent); });
      if (bad.length) throw new Error(`${width}px: cut: ${bad}`);
    }
  } },
  // Connect apps opens its own sheet (the owner, Dec 18): More… closed at once, nothing written onto Home, the links in
  // rows by app. What needs you first, one row an app: DroppedNeedle's sign-in with the three links it blocks under it, no
  // setting named by its .env key, Open Settings straight to them; LazyLibrarian's step with Open LazyLibrarian. Then
  // Connected, folded while something needs you, an app a row with its count, opened for its rules in a few words.
  { name: 'Connect apps: a sheet of rows by app, the cause and what it blocks, Open Settings and Open the app', screen: 'status', mock: { wireLinks: wiredLinks }, run: async (page) => {
    await page.click('#statusMore');
    if (await page.locator('#statusMenu [role=menuitem][title]').count()) throw new Error('a menu item still has a tooltip of its own');
    await page.click('#connect');
    if (await page.isVisible('#statusMenu')) throw new Error('More… stayed open after a pick');
    const sheet = page.locator('#connectSheet');
    await sheet.waitFor({ timeout: 3000 });
    if (await page.locator('#statusWiring').count()) throw new Error('Connect apps still writes onto Home');
    await page.waitForSelector('#connectSummary:text-is("6 connected · 2 need attention")', { timeout: 5000 });
    const needle = sheet.locator('.trouble[data-app="droppedneedle"]');
    if ((await sheet.locator('.trouble[data-app="droppedneedle"]').count()) !== 1) throw new Error('DroppedNeedle is not one row');
    if (!/Sign-in needed · 3 links blocked/.test(await needle.textContent())) throw new Error(`DroppedNeedle says: ${await needle.textContent()}`);
    if (!(await needle.locator('.appmark').count())) throw new Error('no logo on its row');
    await needle.locator('button.connectmore').click();
    const rules = await needle.locator('.connectrules li').allTextContents();
    if (rules.length !== 4 || !rules.slice(1).every((r) => /Blocked/.test(r))) throw new Error(`under it: ${rules.join(' | ')}`);
    if (/[A-Z]+_[A-Z_]+/.test(await sheet.textContent())) throw new Error('a setting named by its .env key: ' + (await sheet.textContent()).match(/[A-Z]+_[A-Z_]+/)[0]);
    // Connected, folded while something needs you; opened, an app a row with its count.
    if (await sheet.locator('.connectrow[data-app="sonarr"]').count()) throw new Error('Connected is open while something needs you');
    await sheet.locator('button.connectfold').click();
    const sonarr = sheet.locator('.connectrow[data-app="sonarr"]');
    if ((await sonarr.locator('.connectn').textContent()).trim() !== '3') throw new Error('Sonarr\'s count');
    await sonarr.locator('button.connectmain').click();
    const set = (await sonarr.locator('.connectset li').evaluateAll((ls) => ls.map((l) => [...l.children].map((c) => c.textContent).join(': ')))).join('|');
    if (set !== 'Library: /tv|Min free space: 50 GB|Foreign dubs: Skipped') throw new Error(`Sonarr's rules: ${set}`);
    // LazyLibrarian's step is done in it: its page opens.
    await sheet.locator('.trouble[data-app="lazylibrarian"] button:text-is("Open LazyLibrarian")').click();
    if ((await page.evaluate(() => window.__MOCK.opened)) !== 'http://localhost:5299') throw new Error('LazyLibrarian did not open');
    // Connect again runs it again; Open Settings goes to DroppedNeedle's settings, the sheet put away.
    await sheet.locator('#connectAgain').click();
    await page.waitForFunction(() => window.__MOCK.calls.Wire === 2, null, { timeout: 3000 });
    await page.waitForSelector('#connectSummary:text-is("6 connected · 2 need attention")', { timeout: 5000 });
    await sheet.locator('.trouble[data-app="droppedneedle"] button:text-is("Open Settings")').click();
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    if (await sheet.isVisible()) throw new Error('the sheet stayed over Settings');
    if (await page.evaluate(() => window.__MOCK.saved)) throw new Error('something was saved on the way to Settings');
  } },
  // Arr: when Library's inbox waits for Tidy up now, the apps that keep filing are one row, and its button lets Library
  // file downloads as they arrive, then connects again.
  { name: 'Connect apps: one row for the apps that file their own downloads, and a button to hand them over', screen: 'status', mock: { wireLinks: [{ state: 'manual', text: 'Sonarr, Radarr and Lidarr file their own downloads', app: 'sonarr', label: ', Radarr and Lidarr file their own downloads', detail: 'Library files downloads only when you press Tidy up now, so they file what they download themselves', fix: 'inbox-arrive' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const btn = page.locator('#connectSheet button:has-text("File downloads as they arrive")');
    await btn.waitFor({ timeout: 3000 });
    if (await page.locator('#connectSheet .trouble').count() !== 1) throw new Error('more than one row');
    await btn.click();
    await page.waitForFunction(() => (window.__MOCK.saved || {}).TIDY_INBOX_WHEN === 'arrive', null, { timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.calls.Wire === 2, null, { timeout: 3000 });
  } },
  // The owner, Nov 21: "qBittorrent refused the sign-in" on both qBittorrent links. A qBittorrent whose own password isn't
  // the one in Settings is one row, with one button that gives it Settings' password and connects again.
  { name: "Connect apps gives qBittorrent the password in Settings with one button", screen: 'status', mock: { wireLinks: [{ state: 'failed', text: 'qBittorrent stops sharing once a download is finished', app: 'qbittorrent', label: 'Sharing: stops when done', detail: "qBittorrent keeps its own password, set before the homelab made one, so the one in Settings doesn't open it.", fix: 'qbit-password' }, { state: 'failed', text: "qBittorrent takes the VPN's forwarded port by itself", app: 'qbittorrent', label: "Port: the VPN's", blocked: true, detail: "qBittorrent keeps its own password, set before the homelab made one, so the one in Settings doesn't open it.", fix: 'qbit-password' }], wireAfterQbitPassword: [{ state: 'done', text: 'qBittorrent stops sharing once a download is finished', app: 'qbittorrent', label: 'Sharing: stops when done' }, { state: 'done', text: "qBittorrent takes the VPN's forwarded port by itself", app: 'qbittorrent', label: "Port: the VPN's" }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const btn = page.locator('#connectSheet button:has-text("Give qBittorrent its password")');
    await btn.first().waitFor({ timeout: 3000 });
    await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 3000 });
    if (await btn.count() !== 1) throw new Error(`${await btn.count()} buttons for one fix`);
    if (!/Failed · 1 link blocked/.test(await page.textContent('#connectSheet .trouble'))) throw new Error(await page.textContent('#connectSheet .trouble'));
    await btn.click();
    await page.waitForFunction(() => window.__MOCK.qbitPasswordGiven && window.__MOCK.calls.Wire === 2, null, { timeout: 3000 });
    await page.waitForSelector('#connectSummary:text-is("2 connected")', { timeout: 3000 });
    if (await page.locator('#connectSheet .trouble').count()) throw new Error('still needs attention');
  } },
  // Arr item 3: Seerr waiting for its first sign-in asks a Jellyfin administrator's name and password in Connect apps,
  // sends them with one run (WireSeerr), empties the password field, and shows that run's links.
  { name: 'Connect apps signs Seerr in to Jellyfin from a name and password', screen: 'status', mock: { wireLinks: [{ state: 'manual', text: 'Seerr signs in to Jellyfin', app: 'seerr', label: 'Signs in to Jellyfin', detail: "it needs a Jellyfin administrator's name and password once", fix: 'seerr-signin' }], wireAfterSignIn: [{ state: 'done', text: 'Seerr signs in to Jellyfin', app: 'seerr', label: 'Signs in to Jellyfin', detail: 'as alex; Seerr sees Films and Shows' }, { state: 'done', text: 'Seerr sends requests to Sonarr', app: 'seerr', label: 'Requests to Sonarr' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const form = page.locator('#connectSheet form.connectform');
    await form.waitFor({ timeout: 3000 });
    if (!(await form.locator('button').isDisabled())) throw new Error('it works with no name');
    await form.locator('input[type=text]').fill('alex');
    await form.locator('input[type=password]').fill('s3cret');
    await form.locator('button:text-is("Sign in to Jellyfin")').click();
    await page.waitForSelector('#connectSummary:text-is("2 connected")', { timeout: 3000 });
    await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 3000 });
    await page.locator('#connectSheet .connectrow[data-app="seerr"] button.connectmain').click();
    await page.waitForSelector('#connectSheet .connectset .rule:text-is("Requests to Sonarr")', { timeout: 3000 });
    const m = await page.evaluate(() => ({ user: window.__MOCK.seerrUser, given: window.__MOCK.seerrPasswordGiven }));
    if (m.user !== 'alex' || !m.given) throw new Error(`sent ${JSON.stringify(m)}`);
    if (await page.locator('#connectSheet input[type=password]').count()) throw new Error('the password field stays after the sign-in');
    if (/s3cret/.test(await page.textContent('#connectSheet'))) throw new Error('the password shows');
  } },
  // The owner, Dec 23 ("Let's improve this drop down UI a bit"): an app's own list is settings rows, what's set on the
  // left and what it's set to, or a tick, on the right, all ending on one line; one arrow that turns, no ▸ or ▾.
  { name: 'Connect apps: an app opens to rows, each with its value or a tick at the right', screen: 'status', mock: { wireLinks: [{ state: 'already', text: 'Sonarr quality', app: 'sonarr', label: 'Quality: 1080p, 4K when there is one' }, { state: 'already', text: 'Sonarr to Prowlarr', app: 'sonarr', label: 'Indexers from Prowlarr' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const row = page.locator('#connectSheet .connectrow[data-app="sonarr"]');
    await row.locator('button.connectmain').click({ timeout: 5000 });
    const got = await row.locator('.connectset li').evaluateAll((ls) => ls.map((l) => { const end = l.lastElementChild; return { rule: l.querySelector('.rule').textContent, value: l.querySelector('.ruleval')?.textContent || '', tick: end.matches('.connecttick'), right: Math.round(end.getBoundingClientRect().right) }; }));
    if (got.length !== 2 || got[0].rule !== 'Quality' || got[0].value !== '1080p, 4K when there is one' || got[0].tick || got[1].rule !== 'Indexers from Prowlarr' || !got[1].tick) throw new Error(JSON.stringify(got));
    if (Math.abs(got[0].right - got[1].right) > 1) throw new Error(`the right side is ragged: ${got.map((g) => g.right)}`);
    if (/[▸▾]/.test(await page.textContent('#connectSheet'))) throw new Error('the old triangles are back');
    if (await page.isVisible('#connectSheet .connectfold')) throw new Error('Connected says itself over the only list');
    await row.locator('button.connectmain').click();
    if (await row.locator('.connectset').count()) throw new Error('it stays open');
  } },
  // Nothing needing you: Connected is open at once; Done (and Escape) put the sheet away.
  { name: 'Connect apps with all connected opens Connected, and Done closes it', screen: 'status', mock: { wireLinks: wiredLinks.filter((l) => l.state === 'done' || l.state === 'already') }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    await page.waitForSelector('#connectSummary:text-is("6 connected")', { timeout: 5000 });
    await page.waitForSelector('#connectSheet .connectrow[data-app="sonarr"]', { timeout: 2000 });
    await page.click('#connectDoneBtn');
    await page.waitForSelector('#connectSheet', { state: 'hidden', timeout: 2000 });
    await page.click('#statusMore');
    await page.click('#connect');
    await page.waitForSelector('#connectSummary:text-is("6 connected")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#connectSheet', { state: 'hidden', timeout: 2000 });
  } },
  { name: 'Connect apps with nothing to connect says so', screen: 'status', run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    await page.waitForSelector('#connectSheet p:has-text("Nothing to connect")', { timeout: 3000 });
  } },
  { name: 'Add your own app offers every category, Documents first picked', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="own"]', { timeout: 5000 });
    await page.click('#statusPart [data-page="addown"]');
    await page.waitForSelector('#customSheet:not([hidden]) #cCategory', { timeout: 5000 });
    const [n, value] = await page.evaluate(() => [document.querySelectorAll('#cCategory option').length, document.getElementById('cCategory').value]);
    const want = await page.evaluate(() => window.__MOCK.catalog.categories.length);
    if (n !== want || value !== 'documents') throw new Error(`${n} of ${want} categories, ${value} picked`);
    // Add app was below the edge of the app's smallest window.
    await page.setViewportSize({ width: 860, height: 560 });
    const [add, sheet] = await page.evaluate(() => ['cAdd', 'customSheet'].map((id) => document.getElementById(id).getBoundingClientRect().bottom));
    if (add > sheet || add > 560) throw new Error(`Add app ends at ${add}, its sheet at ${sheet}`);
  } },
  // The owner, Nov 29: stuck on Add your own app from Your own apps (0 on this Mac). Every way out closes it, and it
  // stays closed: Close, Escape, the dimmed screen, and the sidebar.
  { name: 'Add your own app closes every way, and stays closed', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="own"]', { timeout: 5000 });
    const open = async (how) => {
      await page.click('#statusPart [data-page="addown"]');
      await page.waitForSelector('#customSheet:not([hidden])', { timeout: 3000 });
      await how();
      await page.waitForSelector('#customSheet', { state: 'hidden', timeout: 3000 }).catch(() => { throw new Error('still open after ' + how.name); });
      await page.waitForTimeout(300);
      if (await page.isVisible('#customSheet')) throw new Error('opened again after ' + how.name);
      if (await page.evaluate(() => document.documentElement.classList.contains('sheet-open'))) throw new Error('the screen stays dimmed after ' + how.name);
    };
    await open(async function close() { await page.click('#customSheet .sheethead button', { timeout: 5000 }); });
    await open(async function escape() { await page.keyboard.press('Escape'); });
    await open(async function dimmed() { await page.mouse.click(5, 300); });
    // Back (⌘[ on a Mac; Alt+← elsewhere, outside a text field, where it moves the cursor).
    const mac = await page.evaluate(() => document.documentElement.classList.contains('os-mac'));
    await open(async function back() { if (mac) await page.keyboard.press('Meta+BracketLeft'); else { await page.evaluate(() => document.activeElement.blur()); await page.keyboard.press('Alt+ArrowLeft'); } });
    await page.click('#statusSide button[data-key="own"]', { timeout: 5000 });
    await open(async function sidebar() { const b = await page.$('nav button[data-screen="tidy"]'); const r = await b.boundingBox(); await page.mouse.click(r.x + r.width / 2, r.y + r.height / 2); });
    if (!(await page.isVisible('#tidy'))) throw new Error('the sidebar click closed it but did not go on to Library');
  } },
  // A category's page for every category (the owner, Nov 25: computer-category-full-dark.png): the menu is Overview, each
  // catalog category with its apps' count (an amber dot where one is stopped), your own apps last, and no Needs a look,
  // Pinned or Stopped; a page has its apps on this machine as tiles (dot, one line, Open or Start, ⋯), then every catalog
  // app of the category not installed, each with Install, which opens its sheet: its page atop the plan.
  { name: "Status: a category's page has its apps as tiles and every app to add, Install going to the plan", screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusSide button[data-key="media"]', { timeout: 5000 });
    const menu = await page.$$eval('#statusSide .finmenuitem', (bs) => bs.map((b) => ({ key: b.dataset.key, label: b.querySelector('span').textContent, total: b.querySelector('.total')?.textContent || '', dot: !!b.querySelector('.sidedot') })));
    const keys = menu.map((m) => m.key);
    if (keys[0] !== 'overview' || keys[keys.length - 1] !== 'own') throw new Error('the menu: ' + keys.join(', '));
    for (const no of ['attention', 'pinned', 'stopped', 'other']) if (keys.includes(no)) throw new Error(`the menu has ${no}: ${keys.join(', ')}`);
    const { cats, apps, status } = await page.evaluate(async () => {
      const go = window.go.main.App;
      const c = await go.Catalog(), st = await go.Status();
      return { cats: c.categories.map((x) => x.id), apps: c.apps.map((x) => ({ id: x.id, name: x.name, category: x.category, kind: x.kind })), status: st.apps.map((a) => ({ id: a.id, name: a.name, state: a.state })) };
    });
    for (const c of cats) if (!keys.includes(c)) throw new Error(`no page for ${c}: ${keys.join(', ')}`);
    const catOf = Object.fromEntries(apps.map((x) => [x.id, x.id === 'seerr' ? 'media' : x.category]));
    const installed = new Set(status.map((a) => a.id));
    const mediaApps = status.filter((a) => catOf[a.id] === 'media');
    const media = menu.find((m) => m.key === 'media');
    if (media.total !== String(mediaApps.length || '')) throw new Error(`Media's count ${media.total}, not ${mediaApps.length}`);
    // Stop one: its category's dot comes, and its tile says Start.
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
    const tiles = await page.$$eval('#statusPart .cattile:not(.toadd) .catname', (els) => els.map((e) => e.textContent));
    if (tiles.length !== mediaApps.length) throw new Error(`tiles ${tiles.join(', ')}; on this machine ${mediaApps.map((a) => a.name).join(', ')}`);
    const shelf = await page.$$eval('#statusPart .cattile.toadd', (els) => els.map((e) => e.dataset.app).sort());
    const want = apps.filter((x) => catOf[x.id] === 'media' && x.kind !== 'helper' && !installed.has(x.id)).map((x) => x.id).sort();
    if (JSON.stringify(shelf) !== JSON.stringify(want)) throw new Error(`Add to Media: ${shelf.join(', ')}; the catalog's: ${want.join(', ')}`);
    const lead = await page.textContent('#statusPart .catpage .lead');
    if (!lead.includes(`${mediaApps.length} on this Mac`) || (want.length && !lead.includes(`${want.length} to add`))) throw new Error('its line: ' + lead);
    // Each tile: a dot, one line, and one button.
    const bad = await page.$$eval('#statusPart .cattile:not(.toadd)', (els) => els.filter((e) => !e.querySelector('.dot') || !e.querySelector('.catline').textContent.trim()).map((e) => e.dataset.app));
    if (bad.length) throw new Error('tiles without a dot or a line: ' + bad.join(', '));
    // Three across on the computer.
    const tops = await page.$$eval('#statusPart .cattiles:first-of-type > li', (els) => els.slice(0, 3).map((e) => Math.round(e.getBoundingClientRect().top)));
    if (tops.length === 3 && new Set(tops).size !== 1) throw new Error('not three across: ' + tops);
    // Find an app narrows both.
    if (want.length) {
      const first = apps.find((x) => x.id === want[0]);
      await page.fill('#statusPart .catfind input', first.name);
      await page.waitForFunction((id) => [...document.querySelectorAll('#statusPart .cattile.toadd')].map((e) => e.dataset.app).join() === id, first.id, { timeout: 5000 });
      await page.fill('#statusPart .catfind input', '');
      // Install: its sheet, with its page atop the plan.
      await page.click(`#statusPart .cattile.toadd[data-app="${first.id}"] button:has-text("Install")`);
      // Its own page, its Install by its name (Dec 19): the plan's list of one is hidden there, so the page is the app.
      await page.waitForSelector(`#storeHead h1:text-is("${first.name}")`, { timeout: 5000 });
      await page.waitForSelector('#storePlan #installBtn', { state: 'visible', timeout: 5000 });
      await page.waitForSelector(`#storePlan #plan:has-text("${first.name}")`, { state: 'attached', timeout: 5000 });
      await closeSheet(page);
      await page.click('nav > button[data-screen="status"]');
    }
    // Overview: the list again.
    await page.click('#statusSide button[data-key="overview"]');
    await page.waitForSelector(homeRows, { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#statusPart .catpage')) throw new Error("Overview left the category's page showing");
    // Your own apps: the apps of no catalog category, and no shelf.
    await page.click('#statusSide button[data-key="own"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Your own apps")', { timeout: 5000 });
    if (await page.$('#statusPart .cattile.toadd:not(.addown)')) throw new Error('your own apps have a shelf');
    if (!(await page.$('#statusPart [data-page="addown"]'))) throw new Error('no Add your own app on your own apps');
    // None yet: no "0 on this Mac", twice, nor a box to search nothing (Dec 23); an app's category has both.
    const none = () => page.$$eval('#statusPart .catpage :is(.lead, .cathead, .catfind)', (l) => l.filter((e) => e.checkVisibility()).map((e) => e.className + ': ' + e.textContent.trim()));
    if ((await none()).length) throw new Error('an empty page counts or searches nothing: ' + (await none()).join(', '));
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
    if ((await none()).length < 3) throw new Error('Media lost its counts or its search: ' + (await none()).join(', '));
  } },
  { name: "A stack's apps end where the plan above them does, in a narrow window", screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 760, height: 700 });
    await findApp(page, '');
    await openSet(page, 'files');
    const [plan, list] = await Promise.all(['#storePlan', '.storeapps.card'].map((q) => page.locator(q).boundingBox()));
    if (Math.abs(plan.x + plan.width - list.x - list.width) > 1) throw new Error(`the plan ends at ${plan.x + plan.width}, the apps at ${list.x + list.width}`);
    if (await page.$$eval('.storeapps.card .muted', (l) => l.some((e) => e.scrollWidth > e.clientWidth))) throw new Error('what an app does is cut off');
  } },
];
