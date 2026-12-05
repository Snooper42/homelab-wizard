// Home's smokes: Overview, All apps and an app's page, Analytics, Subscriptions, Backups.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { join } from 'node:path';
import { actionLog, appTile, apps, backendCalls, backups, blocked, catalog, closeSheet, crashed, dayAt, diffCalls, dnsReached, dnsShot, dnsUnreached, done, duplicatiJobs, fillingDisks, finAdd, finAt, finTab, findApp, guides, health, help, here, history, homeRows, host, hoursAgo, installSheet, installed, memoryHigh, mock, movingNow, newStack, open, openAppPage, pageMock, pastedRead, phoneMethods, phones, pick, pickScreen, protection, qbit, redDot, sampleIcon, savingsRows, settings, settingsPage, setup, since, stackPage, status, stoppedByItself, thisMachinePage, tidyItem, tidyTab, tileWords, tinyIcon, toBackups, toSetup, toStacks, toStatusPart, update, upgrade, usage, usageSeries, version, watchdog, withOwnStack } from '../fixtures.mjs';

export const homeSmokes = [
  // With the list of every app gone (the owner, Dec 4), a letter typed on Home goes to its Find an app, which opens All
  // apps with it; on a category's page, to that page's own box. Keys that aren't a letter for a name do nothing.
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
  // A wall screen (kiosk) shows Home's categories, each with its name.
  { name: 'Kiosk mode names each category of apps', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.evaluate(() => document.documentElement.classList.add('companion', 'kiosk'));
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const names = await page.$$eval('#statusPanelCard .ovrow .ovname strong', (n) => n.filter((x) => x.checkVisibility()).map((x) => x.textContent));
    for (const want of ['Network', 'Security', 'Media']) if (!names.includes(want)) throw new Error('the wall screen names: ' + names.join(', '));
    // Each card keeps its name: Backups' is a button elsewhere (it opens Backups), and the wall shows no buttons.
    if (!(await page.locator('#tiles h2:text-is("Backups")').isVisible())) throw new Error("the wall screen's Backups card has no name");
  } },
  // The owner, Dec 4: "It's not just pinned!!! it's everything that shows up": with the window made narrow, the whole
  // app list (every group, its rows) showed under the overview's categories. Then, by pop-up: no rule to hide it,
  // remove Show every app and the list. The overview is its categories alone, at every width.
  ...[[1280, 800], [1024, 720], [900, 800], [760, 800]].map(([w, h]) => ({ name: `The overview shows only its categories, no app list under them, at ${w}`, screen: 'status',
    mock: { statusOpen: '', status: { ...status, pinned: ['navidrome', 'vaultwarden', 'immich-server'] } }, run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForSelector('#statusPanelCard', { timeout: 8000 });
      await page.waitForTimeout(250);
      if (await page.locator('#status table.grouped, #statusRows').count()) throw new Error(`the app list is on the overview at ${w}`);
      if (await page.locator('#status :text-is("Show every app"), #statusAllBox').count()) throw new Error('Show every app is still there');
      if (process.env.SMOKE_SHOTS) await page.setViewportSize({ width: w, height: Math.max(h, await page.evaluate(() => document.querySelector('main').scrollHeight + 60)) });
    } })),
  // The owner, Dec 4: "im not abel to find all apps to see the new stacks screen": All apps opened only from what was
  // typed in Find an app. It is a row of Home's sidebar now, under Overview, opening with Stacks and New stack.
  { name: "Home's sidebar has All apps under Overview, opening on its stacks", screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    const rows = await page.locator('#statusSide button').allTextContents();
    const at = rows.findIndex((r) => r.trim().startsWith('All apps'));
    if (at < 0 || !rows[at - 1]?.trim().startsWith('Overview')) throw new Error('the sidebar: ' + rows.map((r) => r.trim()).join(' | '));
    await page.click('#statusSide button:has-text("All apps")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    if ((await page.inputValue('#statusPart .catfind input')) !== '') throw new Error('All apps opened with a search');
    await page.locator('#statusPart h2.cathead:has-text("Stacks")').waitFor({ timeout: 3000 });
    await page.locator('#statusPart .cattile.newstack').waitFor({ timeout: 3000 });
    if (!(await page.locator('#statusSide button[aria-current], #statusSide button.here, #statusSide button.active').filter({ hasText: 'All apps' }).count())) throw new Error('All apps is not marked as the page shown');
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
      if (alpha && Number(alpha[1]) < 1) throw new Error('the bar is see-through: ' + r.bg);
    } })),
  // The owner, Dec 3: Cloudflare Tunnel, never set up (Tailscale instead), showed red as Not running on Home and in
  // Settings. Status leaves an app not set up out, as an optional one (internal/api's NotSetUp): its tile is one to
  // add with Install, never red, and nothing across the top names it; on the web page too.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `Cloudflare Tunnel not set up is one to add, never red${phone ? ', on the web page' : ''}`, screen: 'status', phone,
    mock: { status: { ...status, apps: status.apps.filter((a) => a.id !== 'cloudflared') } }, run: async (page) => {
      await page.waitForSelector('#statusApps', { timeout: 8000 });
      if (await page.isVisible('#oneLine') && /Cloudflare/.test(await page.textContent('#oneLine'))) throw new Error('the line across the top names the tunnel: ' + await page.textContent('#oneLine'));
      if (await page.locator('#statusApps :text("Cloudflare Tunnel")').count()) throw new Error('Cloudflare Tunnel is among Your apps');
      await toStatusPart(page, 'network');
      const tile = page.locator('.cattile[data-app="cloudflared"]');
      await tile.waitFor({ timeout: 5000 });
      if (!(await tile.evaluate((e) => e.classList.contains('toadd')))) throw new Error('the tunnel\'s tile is not one to add');
      if (await tile.locator(':text("Not running"), .bad').count()) throw new Error('the tunnel\'s tile is red: ' + await tile.textContent());
      if (!(await tile.locator('button:has-text("Install")').count())) throw new Error('no Install on the tunnel\'s tile');
      await page.click('nav button[data-screen="settings"]');
      await page.waitForTimeout(400);
      if (await page.isVisible('#oneLine') && /Cloudflare/.test(await page.textContent('#oneLine'))) throw new Error('Settings\' line names the tunnel');
    } })),
  // A disk down to 15% free: a few words in yellow in This Mac's card, the details on hover; no banner across the
  // top (the owner, Dec 2: "more subtle", as System Settings says it). The red stays for under 5%.
  { name: 'Home says a disk is getting full in yellow, in a few words', screen: 'status', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac .antfig.warn', { timeout: 5000 });
    const own = page.locator('#statusMac .diskfull.warn:text-is("Getting full")'), drive = page.locator('#statusMac .diskfull.warn:text-is("Hobbies getting full")');
    await drive.waitFor({ timeout: 5000 });
    if ((await own.count()) !== 1) throw new Error("this Mac's own disk isn't said");
    if ((await drive.getAttribute('title')) !== '97 GB free of 931 GB (10%). Grew this week: TV +12 GB, Music +3.0 GB') throw new Error('on hover: ' + (await drive.getAttribute('title')));
    // Gone from where it was: no banner across the top, no button.
    if (await page.locator('[id^="statusDiskFull"], #tiles .warnbanner').count()) throw new Error('a getting-full banner across the top');
    if (await page.locator('#statusMac .antfig.bad').count()) throw new Error('10% free is yellow, not red');
    if ((await page.textContent('#tiles')).includes('Grew')) throw new Error('what grew is said on the page, not on hover');
  } },
  // Space freed: Home reads the disks again within 5 minutes, and the yellow goes by itself (no × to press).
  { name: 'Home drops the yellow once the disk has room again', screen: 'status', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await page.clock.install();
    await page.reload();
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac .diskfull:text-is("Hobbies getting full")', { timeout: 5000 });
    await page.evaluate((disks) => { window.__MOCK.host = { ...window.__MOCK.host, disks }; }, [fillingDisks[0], { ...fillingDisks[1], space: '300 GB free of 931 GB (32%)', free: 300e9, filling: false, grew: '' }]);
    await page.clock.runFor(6 * 60000);
    await page.waitForSelector('#statusMac .diskfull:text-is("Hobbies getting full")', { state: 'detached', timeout: 5000 });
    if (!(await page.locator('#statusMac .diskfull:text-is("Getting full")').count())) throw new Error("this Mac's disk, still at 10%, lost its words");
  } },
  // Room on every disk, or the heads-up switched off (Settings › Storage, 0): no yellow, and none of its words.
  { name: 'Home says nothing of a disk with room', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac', { timeout: 5000 });
    if (await page.locator('#statusMac .diskfull, [id^="statusDiskFull"]').count()) throw new Error('getting full said with room on the disks');
    if (await page.locator('#statusMac .antfig.warn, #statusMac .antfig.bad').count()) throw new Error('the free space coloured with room');
    if ((await page.textContent('#tiles')).includes('getting full')) throw new Error('getting full said with room');
  } },
  { name: 'Home keeps the red for a disk under 5%, without the yellow', screen: 'status', mock: { host: { ...host, disks: [{ ...fillingDisks[0], space: '6.0 GB free of 460 GB (1%)', free: 6e9, filling: false, low: true }, host.disks[1]] } }, run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac .antfig.bad', { timeout: 5000 });
    if (await page.locator('#statusMac .diskfull').count()) throw new Error('the yellow beside the red');
  } },
  // The relay as a switch (the owner, Dec 1, from the mockups): Answer the house from this Mac turns it on, says
  // Turning on…, and the card shows the address once the house reaches it; no Terminal.
  { name: "AdGuard Home's page: Answer the house turns the relay on, and the address answers", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    const sw = '#appDNS input.switch[aria-label="Answer the house from this Mac"]';
    await page.click(sw, { timeout: 5000 });
    await page.waitForSelector('#appDNS .dnsstate.warn:text-is("Turning on…")', { timeout: 3000 });
    await dnsShot(page, 'relay-turning-on');
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.16")', { timeout: 8000 });
    if ((await page.textContent('#appDNS .dnsstate')) !== 'Answering') throw new Error('its state: ' + (await page.textContent('#appDNS .dnsstate')));
    if (!(await page.isChecked(sw))) throw new Error('the switch is off, answering');
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-on')) throw new Error('relay on never ran');
    await dnsShot(page, 'relay-answering');
  } },
  // macOS refusing the port: why, in its words, Try again, and still no address to copy.
  { name: "AdGuard Home's page: a port the relay can't take is said, with Try again", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached, relayRefuses: "the relay couldn't take port 53 at 10.0.0.16: listen udp 10.0.0.16:53: bind: permission denied" }, run: async (page) => {
    await page.click('#appDNS input.switch[aria-label="Answer the house from this Mac"]', { timeout: 5000 });
    await page.waitForSelector('#appDNS li:has-text("didn\'t let the relay answer on port 53") button:text-is("Try again")', { timeout: 8000 });
    const text = await page.textContent('#appDNS');
    // The owner, Dec 1: macOS refused it, and Allow never helped; the way round it is said, the raw reason on hover.
    if (!text.includes('Use Tailscale below instead') || text.includes('Allow')) throw new Error('the way round it: ' + text);
    if (!(await page.locator('#appDNS [title*="permission denied"]').count())) throw new Error('the reason is not on hover: ' + text);
    if (text.includes('permission denied')) throw new Error('the raw reason is on the card: ' + text);
    if ((await page.locator('#appDNS .dnsip, #appDNS .dnsaddr button:text-is("Copy")').count()) !== 0) throw new Error('an address offered that does not answer');
    if (/homelab /.test(text)) throw new Error('a command on the page: ' + text);
    await dnsShot(page, 'relay-refused');
  } },
  // Off puts it back: the switch goes off and the house is told to stay on Automatic.
  { name: "AdGuard Home's page: switching the relay off puts it back", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsUnreached, lanAnswers: true, relayOn: true, engine: undefined, problem: undefined } }, run: async (page) => {
    const sw = '#appDNS input.switch[aria-label="Answer the house from this Mac"]';
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.16")', { timeout: 5000 });
    await page.uncheck(sw);
    await page.waitForSelector('#appDNS .dnsstate.bad:text-is("Not reachable")', { timeout: 8000 });
    if (await page.isChecked(sw)) throw new Error('the switch stayed on');
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-off')) throw new Error('relay off never ran');
  } },
  // Home's DNS banner: the one button that fixes it (the relay), and AdGuard Home's page.
  { name: "Home's DNS banner: Answer the house opens AdGuard Home's page with the relay turning on", screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '. Keep your devices\' DNS on Automatic for now. Or have this Mac answer the house itself: homelab adguard relay on.' }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS button:text-is("Open AdGuard Home")', { timeout: 8000 });
    await page.click('#statusDNS button:text-is("Answer the house from this Mac")');
    await page.waitForSelector('#app h1:has-text("AdGuard Home")', { timeout: 5000 });
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.16")', { timeout: 10000 });
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-on')) throw new Error('relay on never ran');
  } },
  // Check now (the owner, Dec 2: "why isn't there like a global refresh button to help sync the app"): every check at
  // once, and Home read again, so a warning fixed since the last run goes in seconds, not 15 minutes. A small icon
  // beside Find an app (the owner, Dec 3: "can't it be a bit more subtle?"), no words, and no Check again on the warning.
  { name: 'Check now clears a warning fixed since the last run', screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNow: { ...watchdog, failing: [] }, checkNowMs: 1200 }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    if ((await page.textContent('#checkNow')).trim()) throw new Error('Check now has words: ' + (await page.textContent('#checkNow')));
    if ((await page.getAttribute('#checkNow', 'aria-label')) !== 'Check now') throw new Error('Check now has no name');
    if (await page.locator('#statusDNS button:text-is("Check again"), #dnsRecheck').count()) throw new Error('Check again is still on the warning');
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow.checking:disabled[aria-label="Checking…"]', { timeout: 2000 });
    await page.click('#checkNow', { force: true }); // a second press while it runs: nothing more
    await page.waitForSelector('#checkNow:enabled:not(.checking)[aria-label="Check now"]', { timeout: 8000 });
    await page.waitForSelector('#statusDNS', { state: 'detached', timeout: 5000 });
    if ((await page.locator('#statusDNS').count()) !== 0) throw new Error('the fixed warning is still across the top');
    const ran = await page.evaluate(() => window.__MOCK.checkNowRan);
    if (ran !== 1) throw new Error(`Check now ran ${ran} times`);
  } },
  { name: 'Check now leaves a warning still failing', screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow:enabled:not(.checking)', { timeout: 8000 });
    await page.waitForSelector('#statusDNS', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.checkNowRan)) !== 1) throw new Error('the checks did not run');
  } },
  // Nothing pops up (the owner, Dec 3): checks that couldn't run turn the icon yellow, with why on hover.
  { name: 'Check now turns its icon yellow when the checks could not run, with no message bar', screen: 'status', mock: { checkNowError: 'the checks took too long: try again', checkNowMs: 100 }, run: async (page) => {
    await page.waitForSelector('#checkNow:visible', { timeout: 8000 });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow.failed:enabled:not(.checking)', { timeout: 5000 });
    const why = await page.getAttribute('#checkNow', 'title');
    if (why !== 'Couldn’t check: the checks took too long: try again') throw new Error('on hover: ' + why);
    if (await page.locator('#error:visible').count()) throw new Error('a message bar popped up');
    // The next press that works puts it back.
    await page.evaluate(() => { window.__MOCK.checkNowError = ''; });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow:not(.failed):not(.checking)[title="Check now"]', { timeout: 5000 });
  } },
  { name: 'Check now shows a new problem at once', screen: 'status', mock: { homeDNS: dnsUnreached, checkNow: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0), problem: dnsUnreached.problem + '.', found: true }] }, checkNowMs: 300 }, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    if (await page.locator('#statusDNS').count()) throw new Error('the warning was there before the check');
    await page.click('#checkNow');
    await page.waitForSelector('#statusDNS', { timeout: 5000 });
    if (await page.locator('#error:visible, .sheet:visible, dialog[open]').count()) throw new Error('a screen opened');
  } },
  // The iPad's and the iPhone's web page, paired to make changes (the owner, Dec 3, by pop-up: "Yes, on the iPad too"):
  // the same small icon, and a warning fixed since the last run goes, through the computer's checks (CheckNow).
  ...[[820, 1180], [390, 844]].map(([w, h]) => ({ name: `Check now on the web page, at ${w}×${h}`, screen: 'status', phone: ['companion', 'can-change'], mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNow: { ...watchdog, failing: [] }, checkNowMs: 600 }, run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    await page.click('#checkNow', { timeout: 5000 });
    await page.waitForSelector('#statusDNS', { state: 'detached', timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.checkNowRan);
    if (ran !== 1) throw new Error(`Check now ran ${ran} times`);
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } })),
  { name: "Home's DNS banner: no buttons on the phone", screen: 'status', phone: ['companion'], mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    if (await page.locator('#statusDNS button').count()) throw new Error('a relay button on the phone');
  } },
  // AdGuard Home's page says which address to give the devices (the owner, Nov 30: "make it easy for me to locate the
  // DNS that I have to configure manually on every device"): large, with Copy, and how to set it on each device.
  { name: "AdGuard Home's page: the address to give the devices, to copy, and how to set it", screen: 'app:adguard-home', mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsip:text-is("192.168.1.10")', { timeout: 5000 });
    if ((await page.textContent('#appDNS .dnsstate')).trim() !== 'Answering') throw new Error('its state: ' + (await page.textContent('#appDNS .dnsstate')));
    await page.click('#appDNS .dnsaddr button:text-is("Copy")');
    await page.waitForSelector('#appDNS .dnsaddr button:has-text("Copied")', { timeout: 3000 });
    // The owner, Dec 1, "way less words": Set up your devices… walks the router and each device (its own test
    // below); the list beside it, and "Set it as your router's DNS server", went.
    await page.waitForSelector('#appDNS button:text-is("Set up your devices…")', { timeout: 3000 });
    if (await page.locator('#appDNS .dnshow, #appDNS :text("Set it as your router")').count()) throw new Error('the per-device list is still beside Set up your devices…');
    await dnsShot(page, 'answering');
    // No Tailscale route yet: the way to set it up, which opens its page to add.
    await page.click('#appDNS button:text-is("Set it up")');
    await page.waitForSelector('#status[data-part="add"] #storeHead h1:text-is("Ad blocking on the tailnet")', { timeout: 5000 });
  } },
  // The owner's house, Nov 30: AdGuard Home answered on the Mac and nothing on the home network reached it. The page
  // says so, offers no address that doesn't answer, says to leave the devices on Automatic, and names OrbStack's switch.
  // The setup walkthrough (the owner's mockup, Dec 1): four steps in the card, and step 4 sees a real device's lookup.
  { name: "AdGuard Home's page: the setup walks four steps and sees a device look something up", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsReached, relayOn: true } }, run: async (page) => {
    await page.click('#appDNS button:text-is("Set up your devices…")');
    // The walkthrough takes the card's place: the address block and the switches are gone while it is open.
    if (await page.locator('#appDNS .dnsip').count()) throw new Error('the address block is still under the walkthrough');
    if (await page.locator('#appDNS input.switch').count()) throw new Error('the switches are still under the walkthrough');
    const now = async () => (await page.locator('#appDNS .dnssteps li.now').innerText()).replace(/\s+/g, ' ');
    if (!/Answer the house from this Mac.*192\.168\.1\.10 answers\./.test(await now())) throw new Error('step 1: ' + await now());
    await dnsShot(page, 'setup-1');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    const two = await now();
    for (const want of ['Point your devices at 192.168.1.10', '192.168.1.1', 'Configure DNS', 'DNS server assignment'])
      if (!two.includes(want)) throw new Error(`step 2 lacks ${want}: ${two}`);
    await dnsShot(page, 'setup-2');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    if (!/Keep this Mac's address.*reserve 192\.168\.1\.10/.test(await now())) throw new Error('step 3: ' + await now());
    // Back goes back a step, and the done step shows its tick.
    await page.click('#appDNS .dnsnav button:text-is("Back")');
    if (!(await now()).startsWith('2')) throw new Error('Back: ' + await now());
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    if (!/Waiting for its lookup/.test(await now())) throw new Error('step 4 waits: ' + await now());
    // A phone looks something up: the relay notes its address, and step 4 sees it on its next read.
    await page.evaluate(() => { window.__MOCK.homeDNS = { ...window.__MOCK.homeDNS, lastDevice: '192.168.1.42', lastDeviceAt: new Date().toISOString() }; });
    await page.waitForSelector('#appDNS .dnssteps li.now:has-text("192.168.1.42 looked something up just now")', { timeout: 8000 });
    await dnsShot(page, 'setup-4');
    await page.click('#appDNS .dnsnav button:text-is("Done")');
    if (await page.locator('#appDNS .dnssteps').count()) throw new Error('Done left the walkthrough open');
    await page.waitForSelector('#appDNS .dnsip', { timeout: 3000 });
  } },
  { name: "AdGuard Home's page: an old lookup doesn't pass step 4", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsReached, relayOn: true, lastDevice: '192.168.1.42', lastDeviceAt: hoursAgo(3) } }, run: async (page) => {
    await page.click('#appDNS button:text-is("Set up your devices…")');
    for (let i = 0; i < 3; i++) await page.click('#appDNS .dnsnav button:text-is("Next")');
    const text = await page.locator('#appDNS .dnssteps li.now').innerText();
    if (/looked something up/.test(text) || !/Waiting/.test(text)) throw new Error('a 3-hour-old lookup passed: ' + text);
  } },
  { name: "AdGuard Home's page: no setup while the house can't reach it", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsstate.bad', { timeout: 5000 });
    if (await page.locator('#appDNS button:text-is("Set up your devices…")').count()) throw new Error('a setup for an address nothing reaches');
  } },
  { name: "AdGuard Home's page: an address the house can't reach is never offered", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsstate.bad:text-is("Not reachable")', { timeout: 5000 });
    const text = await page.textContent('#appDNS');
    for (const w of ["can't reach it at 10.0.0.16", 'Automatic']) if (!text.includes(w)) throw new Error(`no "${w}": ${text}`);
    // This computer can answer the house itself: the relay's switch, off, in place of OrbStack's tip (Dec 1).
    if (!(await page.locator('#appDNS input.switch[aria-label="Answer the house from this Mac"]:not(:checked)').count())) throw new Error('no relay switch: ' + text);
    if ((await page.locator('#appDNS .dnsip, #appDNS .dnshow, #appDNS button:text-is("Copy")').count()) !== 0) throw new Error('an address offered that does not answer');
    if (/homelab |tailnet-dns/.test(text)) throw new Error('a command on the page: ' + text);
    await dnsShot(page, 'not-reachable');
  } },
  // With ad blocking on the tailnet: the Tailscale address to copy, and no Set it up.
  { name: "AdGuard Home's page: the Tailscale address, with ad blocking on the tailnet", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsUnreached, engine: undefined, problem: undefined, tailnet: '100.64.0.7' } }, run: async (page) => {
    await page.waitForSelector('#appDNS li:has-text("Tailscale 100.64.0.7") button:text-is("Copy")', { timeout: 5000 });
    // The owner, Dec 1, "way less words": the admin console's path is gone from the row.
    if (await page.locator('#appDNS :text("Set it in Tailscale")').count()) throw new Error('the Tailscale row still says where to set it');
    if (await page.locator('#appDNS button:text-is("Set it up")').count()) throw new Error('Set it up, with it set up');
    if ((await page.textContent('#appDNS .dnsstate.ok')) !== 'Through Tailscale') throw new Error('the household has DNS through Tailscale, and the card says otherwise');
    if (await page.locator('#appDNS :text("Local Network")').count()) throw new Error("OrbStack's switch named on another engine");
    await dnsShot(page, 'tailscale');
  } },
  // Only AdGuard Home's page has it, and only on this computer.
  { name: "Your devices' DNS is on AdGuard Home's page only", screen: 'app:vikunja', mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#app h1:has-text("Vikunja")', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#appDNS').count()) throw new Error("on Vikunja's page");
  } },
  { name: "Your devices' DNS is not on the phone", screen: 'app:adguard-home', phone: ['companion'], mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#app h1:has-text("AdGuard Home")', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#appDNS').count()) throw new Error('on the phone');
  } },
  // The owner, Nov 29: one bar of < > and where you are, in the shell, at the very same place on every screen (Home's
  // too), and Back and Forward through where the window has been: Home → Security → Vaultwarden → Back → Back → Forward.
  { name: 'The shell bar: < and > stay put on every screen, and go back and forward through history', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    const bar = '#shellNav';
    const spots = [];
    const look = async (where, here) => {
      await page.waitForSelector(`${bar} .crumb.here:text-is("${here}")`, { timeout: 5000 }).catch(async () => { throw new Error(`${where}: the bar says ${await page.textContent(bar)}`); });
      const r = await page.$$eval(`${bar} button.back, ${bar} button.fwd`, (bs) => bs.map((b) => { const x = b.getBoundingClientRect(); return [Math.round(x.x), Math.round(x.y), Math.round(x.width), Math.round(x.height)].join(','); }));
      spots.push([where, r.join(' ')]);
      if ((await page.locator('#statusPart .crumbs, #appPage .crumbs, #finRoot .crumbs').count()) !== 0) throw new Error(`${where}: a page draws its own crumbs too`);
    };
    await look('Home', 'Home');
    if (!(await page.isDisabled(`${bar} button.fwd`))) throw new Error('Forward is not dimmed with nowhere to go');
    await page.click('#statusSide button[data-key="security"]');
    await look('Security', 'Security');
    await page.click('#statusPart :text-is("Vaultwarden")');
    await page.waitForSelector('#app h1:has-text("Vaultwarden")', { timeout: 5000 });
    await look('Vaultwarden', 'Vaultwarden');
    await page.click(`${bar} button.back`);
    await look('Back to Security', 'Security');
    await page.click(`${bar} button.back`);
    await look('Back to Home', 'Home');
    await page.click(`${bar} button.fwd`);
    await look('Forward to Security', 'Security');
    if (new Set(spots.map(([, r]) => r)).size !== 1) throw new Error('< and > moved: ' + JSON.stringify(spots));
    // Scrolled, they stay where they were.
    await page.evaluate(() => { document.querySelector('main').scrollTop = 400; });
    await page.waitForTimeout(100);
    const scrolled = await page.$$eval(`${bar} button.back, ${bar} button.fwd`, (bs) => bs.map((b) => { const x = b.getBoundingClientRect(); return [Math.round(x.x), Math.round(x.y), Math.round(x.width), Math.round(x.height)].join(','); }).join(' '));
    if (scrolled !== spots[0][1]) throw new Error(`scrolled, they moved: ${scrolled} from ${spots[0][1]}`);
    // Equal buttons, each chevron at its centre.
    const centred = await page.$$eval(`${bar} button.back, ${bar} button.fwd`, (bs) => bs.every((b) => { const r = b.getBoundingClientRect(), s = b.querySelector('svg').getBoundingClientRect(); return Math.abs(r.left + r.width / 2 - (s.left + s.width / 2)) < 1 && Math.abs(r.top + r.height / 2 - (s.top + s.height / 2)) < 1; }));
    if (!centred) throw new Error('a chevron is off its button\'s centre');
  } },
  { name: 'Home on a phone: Pause updates stays in This machine, which has no More…', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#statusMachine button:has-text("updates")', { timeout: 5000 });
  } },
  // Memory nearly full, from the watchdog: on Analytics, how much of what Docker has, and the biggest apps, each with Stop
  // (none on a container the catalog doesn't know, none on a phone that only looks); nothing when memory is fine.
  { name: 'Analytics: memory nearly full, the biggest apps each with Stop', screen: 'status', mock: { watchdog: { ...watchdog, memory: memoryHigh } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#memoryPressure:has-text("The apps use 94% of the 8.0 GB Docker has")', { timeout: 5000 });
    const rows = await page.locator('#memoryPressure li').allInnerTexts();
    if (rows.length !== 3 || !/Immich/.test(rows[0]) || !/2\.5 GB/.test(rows[0]) || !/900 MB/.test(rows[2])) throw new Error(`rows: ${JSON.stringify(rows)}`);
    if (await page.locator('#memoryPressure li:has-text("someones-own") button').count()) throw new Error('Stop on a container the catalog does not know');
    await page.click('#memoryPressure button[aria-label="Stop Immich"]');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
  { name: 'Analytics: memory nearly full on a phone that only looks, no Stop', screen: 'status', phone: ['companion'], mock: { watchdog: { ...watchdog, memory: memoryHigh } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#memoryPressure li:has-text("Immich")', { timeout: 5000 });
    if (await page.isVisible('#memoryPressure button.memstop')) throw new Error('a phone that only looks may stop an app');
  } },
  { name: 'Status: This Mac and the sidebar give the same free space', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusMac .antfig', { timeout: 5000 });
    await page.waitForSelector('#foot .machine .part', { timeout: 5000 });
    const card = (await page.locator('#statusMac .antfig').innerText()).replace(/\s+/g, ' ').trim();
    const foot = (await page.locator('#foot .machine .part').innerText()).split(' · ')[0];
    if (card !== foot) throw new Error(`This Mac says ${card}, the sidebar ${foot}`);
  } },
  { name: 'Analytics: Drives and the sidebar give the same free space', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antDisk .antfig', { timeout: 5000 });
    await page.waitForSelector('#foot .machine .part', { timeout: 5000 });
    const card = (await page.locator('#antDisk .antfig').innerText()).replace(/\s+/g, ' ').trim();
    const foot = (await page.locator('#foot .machine .part').innerText()).split(' · ')[0];
    if (card !== foot) throw new Error(`Analytics says ${card}, the sidebar ${foot}`);
  } },
  { name: 'Status lines up: More… beside Update apps, and every category name in one column', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 5000 });
    const [update, more] = await Promise.all(['#updateAll', '#statusMore'].map((s) => page.locator(s).boundingBox()));
    if (Math.abs(update.y - more.y) > 1 || Math.abs(update.height - more.height) > 1) throw new Error(`Update apps ${JSON.stringify(update)}, More… ${JSON.stringify(more)}`);
    const lefts = await page.$$eval('#statusPanelCard .ovname', (els) => els.map((e) => Math.round(e.getBoundingClientRect().left)));
    if (new Set(lefts).size > 2) throw new Error(`category names start at ${lefts.join(', ')}`);
  } },
  { name: 'Analytics: no app uses more of the processor than all of them together', screen: 'status', clock: true, mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antCpu .antwho .antfigs', { timeout: 5000 });
    const num = (t) => Number((t.match(/(\d+(?:\.\d+)?)%/) || [])[1]);
    const total = num(await page.textContent('#antCpu .antfig'));
    const busiest = num(await page.textContent('#antCpu .antwho .antfigs'));
    const cells = await page.$$eval('#antApps tbody td', (ts) => ts.map((t) => t.textContent || '').filter((t) => /^\s*\d+(\.\d+)?%\s*$/.test(t)));
    const each = cells.map(num);
    if (!each.length) throw new Error('no processor figures in the list');
    if (!(busiest <= total) || each.some((n) => n > total)) throw new Error(`the machine ${total}%, the busiest app ${busiest}%, the list ${each.join(', ')}`);
  } },
  // The owner, Dec 3: "pushing the logos, all across the app ... logodev". With the household's key the computer finds
  // each service's real logo once (SubscriptionLogos says finding while it asks); the page asks again and draws them in
  // place of letters. A service with none keeps its mark. Without the key: nothing drawn, nothing asked again.
  { name: 'Subscriptions: real logos found on the computer show in place of letters as they come', screen: 'status', mock: {
    subLogos: [{ on: true, finding: true }, { on: true, logos: { 'Hulu (No Ads)': redDot } }] }, run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    const hulu = '#subNow .subtile:has(.subsvcname strong:text-is("Hulu"))';
    await page.waitForSelector(hulu, { timeout: 5000 });
    if (await page.locator(hulu + ' .fmark.own img').count()) throw new Error('a logo before the computer found one');
    await page.waitForSelector(hulu + ' .fmark.own img', { timeout: 9000 });
    const ynab = '#subNow .subtile:has(.subsvcname strong:text-is("YNAB")) .fmark';
    if (await page.locator(ynab + '.own').count() || !(await page.locator(ynab).count())) throw new Error('YNAB has none found: it keeps its own mark');
  } },
  { name: 'Subscriptions: without the Logo.dev key, no logo drawn and nothing asked again', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    await page.waitForTimeout(6000);
    if (await page.locator('#statusPart .fmark.own').count()) throw new Error('a found logo without the key');
    const asked = await page.evaluate(() => window.__MOCK.subLogosAsked);
    if (asked !== 1) throw new Error(`asked ${asked} times, want once`);
  } },
  { name: 'Subscriptions: every card’s heading sits the same way at its top', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    const heads = await page.$$eval('#statusPart .subcard', (cs) => cs.map((c) => { const h = c.querySelector('h2'); return { id: c.id, gap: Math.round(h.getBoundingClientRect().top - c.getBoundingClientRect().top), size: getComputedStyle(h).fontSize }; }));
    if (new Set(heads.map((h) => `${h.gap} ${h.size}`)).size > 1) throw new Error(JSON.stringify(heads));
  } },
  { name: 'Backups on a phone: each skipped app’s name beside its logo, and the cards padded', screen: 'backups', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#needsYou .bkneedlist li', { timeout: 5000 });
    const rows = await page.$$eval('#needsYou .bkneedlist li', (ls) => ls.map((l) => { const m = l.querySelector('.appmark').getBoundingClientRect(); const n = l.querySelector('.grow strong').getBoundingClientRect(); return { name: l.querySelector('.grow strong').textContent, beside: n.top < m.bottom && n.left > m.right }; }));
    if (rows.some((r) => !r.beside)) throw new Error('names below their logos: ' + rows.filter((r) => !r.beside).map((r) => r.name).join(', '));
    const pads = await page.$$eval('#backupTiles > .bkcard', (cs) => cs.map((c) => [c.id, Math.round(c.querySelector('h2, .row').getBoundingClientRect().left - c.getBoundingClientRect().left)]));
    if (pads.some(([, p]) => p < 8)) throw new Error('a card without padding: ' + JSON.stringify(pads));
  } },
  { name: 'On a phone, Status’ menu names All apps while it shows, and Overview again after', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.evaluate(() => window.__emit('navigate', 'choose'));
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("All apps")', { timeout: 5000 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="overview"]');
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("Overview")', { timeout: 5000 });
  } },
  { name: 'Subscriptions: each year’s sum in whole dollars, a month’s price with its cents', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    const years = await page.$$eval('#statusPart .sublegend strong, #subCould .subprice strong, #statusPart .subsave, #subHero .subheroyear', (es) => es.map((e) => e.textContent.trim()));
    const cents = years.filter((t) => /\.\d\d/.test(t));
    if (!years.length || cents.length) throw new Error('with cents: ' + cents.join(', '));
    if (!(await page.$$eval('#statusPart .subbig', (es) => es.some((e) => /\.\d\d$/.test(e.textContent.trim()))))) throw new Error('no month with its cents');
  } },
  { name: 'Backups: every copy of an app shows its logo, MoneyMatter’s attachments too', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#backupTiles', { timeout: 5000 });
    await page.evaluate(() => document.querySelectorAll('tr.copygroup:not(.open)').forEach((r) => r.click()));
    await page.waitForSelector('td.name:has-text("MoneyMatter (attachments)")', { timeout: 5000 });
    const letters = await page.$$eval('td.name', (ts) => ts.filter((t) => t.querySelector('.appmark') && !t.querySelector('.appmark img')).map((t) => t.textContent.trim()));
    if (letters.length) throw new Error('a letter for a logo: ' + letters.join(', '));
  } },
  { name: 'Analytics: no memory warning while memory is fine', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antMem', { timeout: 5000 });
    await page.waitForTimeout(500);
    if (await page.locator('#memoryPressure').count()) throw new Error('a memory warning with memory fine');
  } },
  // The web page on an iPad upright, where the page is narrower than the computer's window ever is (860px): each list
  // whole, none broken across lines (the owner, Dec 3: "Lists break apart").
  ...[[768, 1024], [820, 1180]].map(([w, h]) => ({ name: `The web page's lists hold together on an iPad upright, at ${w}×${h}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    // Home's categories: each row's name on one line, its count on the row (the overview is its categories alone, the
    // owner, Dec 4).
    await page.waitForSelector(homeRows, { timeout: 8000 });
    const rows = await page.$$eval('#statusPanelCard .ovrow', (rs) => rs.filter((r) => r.checkVisibility()).map((r) => {
      const name = r.querySelector('.ovname strong').getBoundingClientRect(), pill = r.querySelector('.pill').getBoundingClientRect(), row = r.getBoundingClientRect();
      return { row: r.textContent.trim().slice(0, 24), oneLine: name.height < 26, pillIn: pill.right <= row.right + 1 && pill.top >= row.top - 1 };
    }));
    const bad = rows.filter((r) => !r.oneLine || !r.pillIn);
    if (!rows.length || bad.length) throw new Error("categories' rows broken: " + JSON.stringify(bad.slice(0, 3)));
    // Subscriptions: one card across, each app's name on one line.
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    const cols = await page.$eval('#subNow .subtiles', (e) => getComputedStyle(e).gridTemplateColumns.split(' ').length);
    if (cols !== 1) throw new Error(`Replaced now has ${cols} cards across`);
    const tall = await page.$$eval('#subNow .subappname', (es) => es.filter((e) => e.getBoundingClientRect().height > 30).map((e) => e.textContent.trim()));
    if (tall.length) throw new Error('an app’s name on two lines: ' + tall.join(', '));
    // Backups › Each app: each row's when on the line of its name, as the computer's table.
    await toStatusPart(page, 'backups');
    await page.waitForSelector('#backupRows tr.copy td.when', { timeout: 5000 });
    const split = await page.$$eval('#backupRows tr.copy', (trs) => trs.filter((tr) => tr.checkVisibility()).filter((tr) => tr.querySelector('td.when').getBoundingClientRect().top > tr.querySelector('td.name').getBoundingClientRect().top + 12).map((tr) => tr.querySelector('td.name').textContent.trim()));
    if (split.length) throw new Error('Each app rows broken onto a second line: ' + split.slice(0, 4).join(', '));
  } })),
  // The web page's sidebar on an iPad or a browser: the computer's box of sections, a name under each icon, and no
  // empty column (it had two columns for Home alone); with Finances allowed, two.
  ...[[['companion', 'can-change'], 1], [['companion', 'can-change', 'finances'], 2]].map(([phone, n]) => ({ name: `The web page's sidebar: ${n === 1 ? 'Home' : 'Home and Finances'} named, no empty column`, screen: 'status', phone, run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    const strip = await page.evaluate(() => {
      const nav = document.querySelector('nav[aria-label="Screens"]');
      const shown = [...nav.querySelectorAll(':scope > button:is([data-screen="status"], [data-screen="finances"], [data-screen="tidy"], [data-screen="choose"], [data-screen="backups"], [data-screen="setup"])')].filter((b) => b.checkVisibility());
      return { cols: getComputedStyle(nav).gridTemplateColumns.split(' ').length, shown: shown.length, names: shown.map((b) => { const s = b.querySelector('span:not(.count)'); return s && s.getBoundingClientRect().width > 8 ? s.textContent.trim() : ''; }) };
    });
    if (strip.shown !== n || strip.cols !== n) throw new Error(`the strip: ${JSON.stringify(strip)}`);
    if (strip.names.some((x) => !x)) throw new Error('a section with no name under its icon: ' + JSON.stringify(strip));
  } })),
  // The bar: on an iPhone, iOS's ‹ and where Back goes, with no › beside it and nothing dimmed at Home; on an iPad,
  // the computer's ‹ › and the page's name.
  ...[[390, 844], [820, 1180]].map(([w, h]) => ({ name: `The web page's bar at ${w}×${h}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    const bar = () => page.evaluate(() => ({ back: !!document.querySelector('.shellcrumbs .back')?.checkVisibility(), fwd: !!document.querySelector('.shellcrumbs .fwd')?.checkVisibility(), here: [...document.querySelectorAll('.shellcrumbs .crumb.here')].find((e) => e.checkVisibility())?.textContent.trim() || '' }));
    const home = await bar();
    if (w <= 700 ? home.back || home.fwd : !home.back || !home.fwd || home.here !== 'Home') throw new Error('at Home: ' + JSON.stringify(home));
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#settings.active #generalCard .genboard', { timeout: 5000 });
    const set = await bar();
    if (w <= 700 ? !set.back || set.fwd : set.here !== 'General') throw new Error('on Settings: ' + JSON.stringify(set));
  } })),
  // Parity, part 2 (the owner, Nov 26): the web page adds apps as the computer does. From a device allowed to make
  // changes, a category's shelf has Install, the plan comes, and Install runs to Done; Connect apps runs; nothing is
  // refused as the computer's own. A device that only looks sees the shelf without Install.
  { name: 'The web page adds apps: Install from a category, the plan, Done, and Connect apps', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#connect', { timeout: 3000 });
    await page.waitForFunction(() => (window.__MOCK.calls.Wire || 0) >= 1, null, { timeout: 5000 });
    await pick(page, 'qbittorrent');
    await page.waitForSelector('#inputs .fieldName:has-text("ProtonVPN WireGuard key")', { timeout: 5000 });
    await page.fill('#inputs input', 'wg-key-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#started li', { timeout: 10000 });
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  { name: 'The web page on a device that only looks: a category shows what to add, no Install', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile.toadd', { timeout: 5000 });
    if (await page.locator('#statusPart .cattile.toadd button:has-text("Install")').count()) throw new Error('Install on a device that only looks');
    if (await page.isVisible('#statusMore')) throw new Error('More… on a device that only looks');
  } },
  // Parity with the computer on the web page (the owner, Nov 26): on a wide window, from a device that may change things,
  // an app's page has Open on a phone (its QR code), its sign-in details' ⚙ and Remove; Status has Update apps; Backups'
  // Recovery kit opens; and none of it is refused as the computer's own.
  { name: 'The web page has the computer\'s: an app\'s page, Update apps, the recovery kit', screen: 'app:vikunja', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#app.active', { timeout: 5000 });
    for (const [what, sel] of [['Open on a phone', '#app button.openphone'], ['the sign-in ⚙', '#app button.gear'], ['Remove', '#app .remove button']]) {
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
    if (await page.isVisible('#app .remove button')) throw new Error('Remove shows on a device that only looks');
    await page.click('nav button[data-screen=status]');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (await page.isVisible('#updateAll')) throw new Error('Update apps shows on a device that only looks');
  } },
  { name: 'After a crash, Status says so and sends the report', screen: 'status', mock: { crash: crashed }, run: async (page) => {
    await page.waitForSelector('#crashNote:not([hidden]) strong:has-text("The background agent stopped unexpectedly yesterday")', { timeout: 5000 });
    await page.click('#crashNote button:has-text("Send the report")');
    await page.waitForSelector('#settings.screen.active #thisMacCard:not(.offpage)', { timeout: 5000 });
    await page.waitForSelector('#emailReport', { timeout: 10000 });
    const [ran, seen] = await page.evaluate(() => [window.__MOCK.homelabRan || [], window.__MOCK.crashSeen]);
    if (!ran.includes('report') || !seen) throw new Error(`report run: ${ran}, seen: ${seen}`);
  } },
  { name: 'A crash note hidden stays hidden', screen: 'status', mock: { crash: crashed }, run: async (page) => {
    await page.click('#crashNote button:has-text("Hide")', { timeout: 5000 });
    await page.waitForSelector('#crashNote[hidden]', { state: 'attached', timeout: 5000 });
    if (!(await page.evaluate(() => window.__MOCK.crashSeen))) throw new Error('not marked seen');
  } },
  { name: 'No crash, no note', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#crashNote')) throw new Error('a note without a crash');
  } },
  { name: 'Fix it for an unwell app', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) } }, run: async (page) => {
    await page.click('#fixIt');
    await page.waitForSelector('#cliLog:has-text("restart the apps that are unwell")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Fix these")');
    await page.waitForSelector('#cliLog:has-text("done; homelab doctor")', { timeout: 5000 });
  } },
  { name: 'No Fix it when all is well', screen: 'status', run: async (page) => {
    await page.waitForSelector('#tiles .tile', { timeout: 5000 });
    if (await page.isVisible('#fixIt')) throw new Error('Fix it should be hidden');
  } },
  { name: 'A starter set installs its apps together', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="music"] .catname');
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
    await page.waitForSelector('#storeNotes .aboutnote:has-text("Goes with Navidrome, which you run: Tags and sorts the music")', { timeout: 5000 });
    await page.waitForSelector('#storePlan #plan:has-text("beets")', { timeout: 5000 });
    await closeSheet(page);
    await findApp(page, 'paperless');
    const ai = await page.$$eval('#statusPart .cattile.toadd', (ls) => ls.map((l) => l.dataset.app));
    let found = false;
    for (const id of ai) {
      await installSheet(page, id);
      if (await page.locator('#storeNotes .aboutnote').filter({ hasText: 'Goes with Paperless-ngx, which you run: Titles, tags, and correspondents' }).count()) found = true;
      await closeSheet(page);
    }
    if (!found) throw new Error('no app says it goes with Paperless-ngx');
  } },
  // An app's page before it's installed reads its note: what it does, the day to day, what it works with (each opening
  // its own page), setting it up, and where to read more; and what it can replace, at its price, from Subscriptions.
  { name: 'Find an app: its page says what it does and what it replaces', screen: 'status', run: async (page) => {
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    await page.waitForSelector('#storeNotes .storeabout:has-text("A second backup of the homelab, made by different software")', { timeout: 5000 });
    await page.waitForSelector('#storeNotes .guidefact:has-text("Uses about 300 MB of memory")', { timeout: 3000 });
    await page.waitForSelector('#storeNotes .storedocs ol > li code:text-is("./homelab install kopia")', { timeout: 3000 });
    await page.waitForSelector('#storeNotes .storeuse li strong:text-is("Snapshots:")', { timeout: 3000 });
    if (await page.locator('#storeNotes .storesaves').count()) throw new Error('Kopia is not counted against a subscription, yet its page lists one');
    await page.click('#storeNotes .storelearn a:text-is("kopia.io")');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://kopia.io', null, { timeout: 3000 })
      .catch(async () => { throw new Error('Learn more opened ' + (await page.evaluate(() => window.__MOCK.opened))); });
    await page.click('#storeNotes .storeworks button:has-text("Duplicati")');
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
    await findApp(page, 'tandoor');
    await installSheet(page, 'tandoor');
    await page.waitForSelector('#storeNotes .storesaves li:has-text("Plan to Eat"):has-text("$5.95 a month")', { timeout: 5000 });
    await page.waitForSelector('#storeNotes .storesaves .pill:text-is("Up to $49 a year")', { timeout: 3000 });
    await closeSheet(page);
  } },
  // Two apps that do the same job: an app's page says which one you already run and why one might keep one or both,
  // from whichever side the pair is written; an app you run is a tile of its own, not one to add.
  { name: 'Find an app: an app that does what one you run does says so', screen: 'status', run: async (page) => {
    await findApp(page, 'kavita');
    await installSheet(page, 'kavita');
    await page.locator('#storeNotes .aboutnote').filter({ hasText: 'You already run Komga: Both read comics and manga from the same folders' }).waitFor({ timeout: 5000 });
    await page.locator('#storeNotes .aboutnote').filter({ hasText: 'You already run Calibre-Web: Both serve your e-books' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    // Written on Mealie's side, said on Tandoor's; Mealie is installed though stopped.
    await findApp(page, 'tandoor');
    await installSheet(page, 'tandoor');
    await page.locator('#storeNotes .aboutnote').filter({ hasText: 'You already run Mealie: Both keep recipes' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    await findApp(page, 'kopia');
    await installSheet(page, 'kopia');
    await page.locator('#storeNotes .aboutnote').filter({ hasText: 'You already run Duplicati: Meant to run beside it' }).waitFor({ timeout: 3000 });
    await closeSheet(page);
    // Komga runs: its tile is its own, with no page to add it.
    await findApp(page, 'komga');
    await page.waitForSelector('#statusPart .cattile:not(.toadd)[data-app="komga"]', { timeout: 3000 });
    if (await page.locator('#statusPart .cattile.toadd[data-app="komga"]').count()) throw new Error('an app you run is offered to add');
  } },
  { name: 'Find an app as a Mac: Beszel sees the VM, Frigate the processor', screen: 'status', run: async (page) => {
    await pick(page, 'beszel');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("OrbStack\'s Linux VM")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'frigate');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("containers reach no Coral")', { timeout: 5000 });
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
    await page.setViewportSize({ width: 1280, height: 500 });
    await page.waitForFunction(() => document.querySelector('main').scrollHeight > 1100, null, { timeout: 5000 });
    await scrollTo(600);
    const chose = await top(), shown = await atTop();
    if (chose < 500 || !shown) throw new Error(`Backups only scrolls to ${chose} (${shown})`);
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
  { name: 'Find an app as Windows: what Beszel and Frigate do there', screen: 'status', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2', machine: 'this PC' } }, run: async (page) => {
    await pick(page, 'beszel');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("Docker Desktop\'s WSL VM")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'frigate');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("NVIDIA card")', { timeout: 5000 });
  } },
  { name: 'Find an app as Linux: Beszel as everywhere, Frigate by hand', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine' } }, run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("a Coral or the graphics")', { timeout: 5000 });
    await closeSheet(page);
    await pick(page, 'beszel');
    if (await page.locator('#storeNotes .aboutnote').count()) throw new Error('Beszel has a note on Linux, where it sees the machine itself');
  } },
  { name: 'Find an app as SteamOS: Frigate with its AMD graphics', screen: 'status', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }, run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#storeNotes .aboutnote:has-text("AMD graphics")', { timeout: 5000 });
  } },
  { name: 'Nothing left to install says why', screen: 'status', run: async (page) => {
    // A set whose apps all run (Passwords: Vaultwarden): the plan says so, and Install is greyed out.
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="passwords"] .catname');
    await page.waitForSelector('#nothingToInstall:has-text("already running")', { timeout: 5000 });
    if (!(await page.isDisabled('#installBtn'))) throw new Error('Install should be greyed out');
  } },
  // A backup's contents: hover (or Tab to) an off-site job's time for its last run, how long it took, what it holds, the
  // versions kept, its folders, and its next run; a job Duplicati says little about says only that.
  // Savings over time: the year's figure on Status, hovered (or reached with Tab), says what has been saved since the
  // first record, month by month, newest first, and the card is not cut off.
  { name: 'Subscriptions has no old Instead of subscriptions tile under it', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#statusPart .subpage', { timeout: 5000 });
    if (await page.$('#savingsCard, #subscriptionsMore')) throw new Error('the old savings tile is still there');
  } },
  // What changed since last night: a copy's size beside the night before's, said when it moved by a tenth, and a
  // copy less than half the night before's warned about on its row.
  { name: 'Backups: a copy beside the night before’s, and one that shrank', screen: 'backups', mock: { backups: { ...backups, shrank: 1, copies: backups.copies.map((c) =>
    c.id === 'immich-database' ? { ...c, size: 9e6, before: 61e6, shrank: true }
    : c.id === 'navidrome' ? { ...c, before: 6.1e6 }
    : c.id === 'vikunja' ? { ...c, before: 405e3 } : c) } }, run: async (page) => {
    const row = (name) => page.locator(`#copiesCard tr.copy:has(td.name:has-text("${name}"))`).first();
    await row('Immich database').locator('.note.bad').getByText('Under half the night before\'s 58 MB').waitFor({ timeout: 5000 });
    if (!(await row('Immich database').locator('.dot.bad').count())) throw new Error('the shrunk copy has no red dot');
    // Grown by a third: both sizes shown. Within a tenth: its own size only, the night before's on hover.
    await row('Navidrome').locator('td.size .was').getByText('(was 5.8 MB)').waitFor({ timeout: 3000 });
    if (await row('Vikunja').locator('td.size .was').count()) throw new Error('a copy within a tenth of the night before\'s says was');
    if ((await row('Vikunja').locator('td.size').getAttribute('title')) !== 'The night before: 396 KB') throw new Error(`Vikunja's hover: ${await row('Vikunja').locator('td.size').getAttribute('title')}`);
  } },
  { name: 'Backups: hover a job’s time for its last run, what it holds, and how long it took', screen: 'backups', run: async (page) => {
    const when = '#dupCard li:has-text("Homelab Photos") .when .hovers';
    await page.waitForSelector(when, { timeout: 5000 });
    await page.hover(when);
    const card = await page.waitForSelector(`${when} [role=tooltip]`, { state: 'visible', timeout: 3000 });
    const said = (await card.innerText()).replace(/\s+/g, ' ');
    for (const want of [/^Last ran .+, in 41 minutes/, /Holds 301\.2 GB of yours, 48,211 files/, /286 GB where it is kept, 9 versions to go back to/, /Copies library, upload/, /Next run /]) {
      if (!want.test(said)) throw new Error(`no ${want} in: ${said}`);
    }
    const inside = await card.evaluate((c) => { const r = c.getBoundingClientRect(); const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return r.left >= 0 && r.right <= innerWidth && r.bottom <= innerHeight && c.contains(hit); });
    if (!inside) throw new Error('the card is cut off or covered');
    await page.mouse.move(5, 5);
    await page.waitForSelector(`${when} [role=tooltip]`, { state: 'hidden', timeout: 2000 });
    // Tab reaches another; one Duplicati says little about says only what it knows.
    const secrets = '#dupCard li:has-text("Homelab Secrets") .when .hovers';
    await page.focus(secrets);
    const small = (await (await page.waitForSelector(`${secrets} [role=tooltip]`, { state: 'visible', timeout: 2000 })).innerText()).replace(/\s+/g, ' ');
    if (!/^Last ran /.test(small) || /, in |Holds|versions|Copies/.test(small)) throw new Error('Secrets says: ' + small);
  } },
  // The weekly integrity check (homelab backup-check): a job whose check found a damaged file says so in red and
  // counts as needing a look; one that passed says when on its hover.
  { name: 'Backups: the weekly check, a damaged file in red and a passed one on hover', screen: 'backups', mock: { duplicatiJobs: duplicatiJobs.map((j) => (j.name === 'Homelab Photos' ? { ...j, checked: hoursAgo(30), checkProblem: 'Hash mismatch on file "duplicati-b9e2.dblock.zip.aes"' } : j.name === 'Homelab AppData' ? { ...j, checked: hoursAgo(30) } : j)) }, run: async (page) => {
    await page.waitForSelector('#dupCard h2 + * .warn:text-is("1 need a look"), #dupCard .warn:text-is("1 need a look")', { timeout: 5000 });
    const photos = page.locator('#dupCard li:has-text("Homelab Photos")');
    const sub = (await photos.innerText()).replace(/\s+/g, ' ');
    if (!/Failed its check .+: Hash mismatch on file "duplicati-b9e2\.dblock\.zip\.aes"\. A version may not restore/.test(sub)) throw new Error(`Photos says: ${sub}`);
    if (!(await photos.locator('.dot.bad, [class*="bad"]').count())) throw new Error('the damaged job is not marked bad');
    const when = '#dupCard li:has-text("Homelab AppData") .when .hovers';
    await page.hover(when);
    const said = (await (await page.waitForSelector(`${when} [role=tooltip]`, { state: 'visible', timeout: 3000 })).innerText()).replace(/\s+/g, ' ');
    if (!/Checked .+: a sample of its files matched/.test(said)) throw new Error(`AppData's hover: ${said}`);
  } },
  // One problem, one badge (docs/Redesign.md): a stale copy of a running app is Backups' to badge; of a stopped app,
  // Status's alone.
  { name: 'One problem, one badge: a running app\'s stale copy badges Backups, a stopped one\'s only Status', screen: 'backups', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running' } : a)) } }, run: async (page) => {
    await page.waitForSelector('tr.copy.stale:has-text("Mealie")', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#statusSide button[data-key="backups"] .count')?.textContent.trim() === '1', null, { timeout: 5000 });
    if ((await page.textContent('#statusCount')).trim() !== '') throw new Error(`Status badges a running app: ${await page.textContent('#statusCount')}`);
  } },
  // Backups as the redesign's picture (redesign-loop R7): Last night says what was skipped, and Skipped lists it with its
  // fix: Mealie's copy is out of date because Mealie is stopped, so Start, which starts it; the paused ones wait for their drive.
  { name: 'Backups: Skipped lists a skipped copy with Start, and the paused ones waiting for their drive', screen: 'backups', mock: { backups: { ...backups, copies: backups.copies.map((c) => (c.id === 'mealie' ? { ...c, state: 'stale', newest: new Date(Date.now() - 80 * 3600e3).toISOString() } : c)) } }, run: async (page) => {
    await page.waitForSelector('#copiesTile .bkskipped:text-is("Mealie skipped")', { timeout: 5000 });
    await page.waitForSelector('#needsYou li:has-text("Mealie"):has-text("stopped")', { timeout: 5000 });
    await page.waitForSelector('#needsYou li:has-text("Komga"):has-text("Waiting for the Hobbies drive")');
    if (await page.locator('#needsYou li:has-text("Komga") button').count()) throw new Error('a paused copy offers a button');
    // The count beside Skipped is the rows under it, the paused ones too.
    const [count, rows] = await page.evaluate(() => [document.querySelector('#needsYou .bkcount')?.textContent.trim(), document.querySelectorAll('#needsYou .bkneedlist li').length]);
    if (count !== String(rows)) throw new Error(`Skipped says ${count} over ${rows} rows`);
    await page.click('#needsYou li:has-text("Mealie") button:text-is("Start")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
  } },
  { name: 'Backups: nothing skipped, the card says every copy is up to date', screen: 'backups', mock: { backups: { ...backups, copies: backups.copies.filter((c) => c.state === 'fresh') } }, run: async (page) => {
    await page.waitForSelector('#needsYou:has-text("Every copy is up to date")', { timeout: 5000 });
    if (/needs you/i.test(await page.textContent('#backups'))) throw new Error('Backups says "needs you"');
    const v = (await page.textContent('#copiesTile .value')).replace(/\s+/g, ' ').trim();
    if (!/^(\d+) of \1 copied$/.test(v)) throw new Error(`Last night: ${v}`);
  } },
  { name: 'Backups: copies paused while their apps wait for a drive, the place named, one line a copy', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#needsYou li:has-text("Komga"):has-text("Waiting for the Hobbies drive")', { timeout: 5000 });
    const value = await page.textContent('#copiesTile .value');
    if (value.replace(/\s+/g, ' ').trim() !== '11 of 12 copied') throw new Error(`copies up to date: ${value}`);
    await page.waitForSelector('#offsiteTile .value:text-is("Proton Drive")', { timeout: 5000 });
    await page.waitForSelector('#offsiteTile:has-text("homelab-backups")');
    // Paused is folded, with its names and why; stale and up to date are open.
    await page.waitForSelector('tr.copygroup.paused:not(.open) .names:text-is("Komga, Kavita wait for the Hobbies drive")');
    if (await page.isVisible('tr.copy.paused')) throw new Error('the paused copies show before their group is opened');
    await page.waitForSelector('tr.copygroup.stale.open + tr.copy.stale:has-text("Mealie")');
    await page.click('tr.copygroup.paused .foldbtn');
    await page.waitForSelector('tr.copy.paused:has-text("Komga")');
    if (await page.isVisible('tr.copy:has-text("Komga") .dot.bad')) throw new Error('a paused copy shows red');
    // Mealie's copy is stale because Mealie is stopped: Status's badge, not Backups' (one problem, one badge); and the
    // paused copies are no problem at all.
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 5000 });
    if (await page.$('#statusSide button[data-key="backups"] .count')) throw new Error(`Backups' badge: ${await page.textContent('#statusSide button[data-key="backups"]')} (a paused copy, or a stopped app's, counted)`);
    // One line a copy: no cell wraps, nor says "database" under the name. A copy with a note under its name (why it is
    // stale, or that it shrank) is that one line and the note: its other cells stay on one line each.
    const tall = await page.$$eval('tr.copy', (rows) => rows.filter((r) => (r.querySelector('.note')
      ? [...r.querySelectorAll('td:not(.name)')].some((td) => { const g = document.createRange(); g.selectNodeContents(td); return new Set([...g.getClientRects()].map((x) => Math.round(x.top))).size > 1; })
      : r.getBoundingClientRect().height > 44)).map((r) => r.textContent));
    if (tall.length) throw new Error(`copies on more than one line: ${tall.join(' | ')}`);
    if (await page.isVisible('#copiesCard .local')) throw new Error('"database" under each name');
    // Off-site sizes as the app's other sizes: 3.311 GiB → 3.3 GB.
    await page.waitForSelector('#dupCard .size:text-is("3.3 GB")');
    await page.waitForSelector('#dupCard h2:text-is("Encrypted to Proton Drive")');
  } },
  { name: "Backups: Duplicati waiting for its drive, in words, not Go's error", screen: 'backups', mock: { duplicatiError: 'Post "http://127.0.0.1:8200/api/v1/auth/login": dial tcp 127.0.0.1:8200: connect: connection refused', status: { ...status, apps: [...status.apps, { id: 'duplicati', name: 'Duplicati', state: 'stopped', health: '', waitingFor: '/Volumes/Hobbies' }] } }, run: async (page) => {
    await page.waitForSelector('#dupCard:has-text("Duplicati waits for the Hobbies drive: the jobs show here once it is plugged in.")', { timeout: 5000 });
    if (await page.isVisible('#dupCard:has-text("dial tcp")')) throw new Error("Go's error shows");
  } },
  { name: 'The vault export, moving, and how the backups work: one line each, opening for the rest', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#vaultCard .morerow:not([open]) summary:has-text("Password vault export")', { timeout: 5000 });
    if (await page.isVisible('#vaultCard p')) throw new Error('the vault how-to shows before How');
    await page.click('#vaultCard summary');
    await page.waitForSelector('#vaultCard p:has-text("Tools › Export vault")');
    if (await page.isVisible('#moveOut')) throw new Error('Move out shows before its row is opened');
  } },
  { name: 'Test a restore', screen: 'backups', run: async (page) => {
    await page.click('#restoreTest');
    await page.waitForSelector('#backupTitle:has-text("Restore test passed")', { timeout: 5000 });
  } },
  { name: 'Create the backup jobs', screen: 'backups', mock: { duplicatiJobs: [] }, run: async (page) => {
    await page.click('#dupCard button:has-text("Create the backup jobs")');
    await page.waitForSelector('#backupTitle:has-text("Backup jobs created")', { timeout: 5000 });
  } },
  // Quality-loop D1: Not in any backup lists the folders no job copies, where they are and why; Add for the synced Files
  // makes the job (duplicati setup), and the media library, left out on purpose, has no Add.
  { name: 'Backups: Not in any backup, with Add for the synced Files', screen: 'backups', mock: { backupGaps: [
    { name: 'The synced Files (Syncthing)', path: '/Users/you/Homelab/data/sync', job: 'Homelab Files', why: 'No backup job yet' },
    { name: 'Films, shows and music', path: '/Volumes/Hobbies/media', why: 'Too big for a nightly copy: keep a copy of your own' },
  ] }, run: async (page) => {
    // In Backups' top, a card of its own after Needs you, across the whole width (R7).
    const card = page.locator('#backupTiles #gapsTile');
    await card.locator('li:has-text("The synced Files (Syncthing)"):has-text("No backup job yet")').waitFor({ timeout: 5000 });
    const [gap, board, needs] = await page.evaluate(() => ['gapsTile', 'backupTiles', 'needsYou'].map((id) => document.getElementById(id)?.getBoundingClientRect()));
    if (Math.abs(gap.width - board.width) > 2) throw new Error(`Not in any backup is ${gap.width} wide in a board ${board.width} wide`);
    if (needs && gap.top < needs.bottom) throw new Error('Not in any backup comes before Needs you');
    if (await card.locator('li:has-text("Films, shows and music") button').count()) throw new Error('the media library offers Add');
    if (!(await card.locator('li:has-text("Films, shows and music")').textContent()).includes('Too big')) throw new Error('the media library says no why');
    await card.locator('li:has-text("The synced Files") button:text-is("Add")').click();
    await page.waitForSelector('#backupTitle:has-text("Backup job added")', { timeout: 5000 });
    if (!(await page.evaluate(() => (window.__MOCK.homelabRan || []).includes('duplicati-setup')))) {
      const ran = await page.evaluate(() => JSON.stringify(window.__MOCK.homelabRan));
      throw new Error('Add ran no duplicati setup: ' + ran);
    }
  } },
  // R7 with quality-loop Q4 (a): the last fourteen nights as squares under Last night, the last three amber (Mealie
  // stopped) and the rest green, each its weekday's letter; each app's last seven as dots, Mealie's last three amber.
  { name: 'Backups: the last fourteen nights as squares, each app\'s seven as dots', screen: 'backups', run: async (page) => {
    const nights = page.locator('#copiesTile .bknights');
    await nights.waitFor({ timeout: 5000 });
    const tones = await nights.locator('.bknight').evaluateAll((es) => es.map((e) => e.className.replace('bknight', '').trim()));
    if (tones.length !== 14 || tones.slice(0, 11).some((t) => t !== 'ok') || tones.slice(11).some((t) => t !== 'warn')) throw new Error(`the nights: ${tones}`);
    const last = await nights.locator('.bknight').last().getAttribute('aria-label');
    if (!last.includes('copied') || !last.includes('Mealie stopped')) throw new Error(`last night says: ${last}`);
    const mealie = page.locator('#backupRows tr.copy:has-text("Mealie") td.nights .dot');
    if ((await mealie.count()) !== 7) throw new Error(`Mealie has ${await mealie.count()} nights`);
    const mealieTones = await mealie.evaluateAll((es) => es.map((e) => e.className));
    if (mealieTones.slice(4).some((c) => !c.includes('warn')) || mealieTones.slice(0, 4).some((c) => !c.includes('ok'))) throw new Error(`Mealie's nights: ${mealieTones}`);
    const vault = page.locator('#backupRows tr.copy:has-text("Vaultwarden") td.nights .dot.ok');
    if ((await vault.count()) !== 7) throw new Error('Vaultwarden\'s seven nights aren\'t all copied');
  } },
  { name: 'Backups: no nights kept yet, no squares and no dots', screen: 'backups', mock: { backups: { ...backups, nights: undefined } }, run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('.bknights, td.nights').count()) throw new Error('nights drawn with none kept');
  } },
  { name: 'Backups: Not in any backup hides while nothing is left out', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('#gapsTile')) throw new Error('an empty Not in any backup shows');
    // The restore test and off-site keep half the row each.
    const [r, o] = await page.evaluate(() => ['restoreTile', 'offsiteTile'].map((id) => Math.round(document.getElementById(id).getBoundingClientRect().width)));
    if (Math.abs(r - o) > 2) throw new Error(`restore test ${r} and off-site ${o} differ`);
  } },
  { name: 'Restore drills: timing and record', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#restoreTile .value:text-is("Passed")', { timeout: 5000 });
    const title = await page.getAttribute('#restoreTile', 'title');
    if (!title || !title.includes('(2)') || !title.includes('passed in 4 minutes')) throw new Error(`record: ${title}`);
  } },
  { name: 'A failed restore test shows', screen: 'backups', mock: { backups: { ...backups, restoreTest: { ...backups.restoreTest, history: [...backups.restoreTest.history, { when: hoursAgo(20), seconds: 40, passed: false, summary: '2 of 12 sampled files differ' }] } } }, run: async (page) => {
    await page.waitForSelector('#restoreTile .bad:has-text("2 of 12 sampled files differ")', { timeout: 5000 });
  } },
  { name: 'No Kopia line without Kopia', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#dupCard .next', { timeout: 5000 });
    if (!(await page.isHidden('#kopiaCard'))) throw new Error('the Kopia line shows without Kopia');
  } },
  { name: "Kopia's line on Backups, and its restore test", screen: 'backups', mock: { backups: { ...backups, kopia: { repository: '/Volumes/Spare/Homelab Kopia', lastTest: hoursAgo(5 * 24), due: false } } }, run: async (page) => {
    await page.waitForSelector('#kopiaCard:not([hidden]) .ok:has-text("Restore proven")', { timeout: 5000 });
    await page.waitForSelector('#kopiaCard:has-text("…/Spare/Homelab Kopia")', { timeout: 5000 });
    await page.click('#kopiaCard button:has-text("Test Kopia\'s restore")');
    await page.waitForSelector('#backupTitle:has-text("Kopia\'s restore test passed")', { timeout: 5000 });
  } },
  { name: "Kopia's failed restore test shows", screen: 'backups', mock: { backups: { ...backups, kopia: { repository: './backups-kopia', lastTest: hoursAgo(40 * 24), failed: '3 of 12 sampled files differ', due: true } } }, run: async (page) => {
    await page.waitForSelector('#kopiaCard .bad:has-text("Restore test failed")', { timeout: 5000 });
    await page.waitForSelector('#kopiaCard:has-text("3 of 12 sampled files differ")', { timeout: 5000 });
  } },
  { name: 'Next Duplicati runs', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#dupCard .next:has-text("next in")', { timeout: 5000 });
  } },
  { name: 'Back up now', screen: 'backups', run: async (page) => {
    await page.click('#backupNow');
    await page.waitForSelector('#backupTitle:has-text("Backup done")', { timeout: 5000 });
    await page.waitForSelector('#backupProgress:not([hidden]) .step:text-is("Done")', { timeout: 5000 });
    if (await page.isVisible('#cliProgress')) throw new Error('the command sheet took the backup steps');
    // The owner, Nov 20: a finished job doesn't just sit there. Its log folds away, and Done takes the panel off.
    if (await page.evaluate(() => document.querySelector('#backupDetails').open)) throw new Error('the log of a backup that went fine stays open');
    await page.click('#backupDone');
    await page.waitForSelector('#backupPanel', { state: 'hidden', timeout: 2000 });
  } },
  // Setup is in the sidebar while something needs you; once every step is
  // done it leaves (owner, 29 Oct), and still opens from its shortcut.
  // Setup is a page of Settings (the owner, Nov 28): never a button in the sidebar's strip, open or not; while it
  // shows, Settings is lit and Setup is the page lit in Settings' list; another page there leaves it for Settings.
  { name: 'Setup is a page of Settings once nothing needs you', screen: 'status', mock: { setup: setup.map((s) => ({ ...s, state: 'done' })) }, run: async (page) => {
    await page.waitForSelector('nav button[data-screen="setup"]', { state: 'hidden', timeout: 5000 });
    const mod = (await page.evaluate(() => navigator.platform)).startsWith('Mac') ? 'Meta' : 'Control';
    await page.keyboard.press(`${mod}+4`);
    await page.waitForSelector('#setup.active #checkTitle:text-is("Everything is set up")', { timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="setup"]')) throw new Error('Setup, open, is a button in the sidebar');
    if ((await page.getAttribute('nav > button[data-screen="settings"]', 'aria-current')) !== 'page') throw new Error('Settings is not lit while Setup shows');
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="Setup"]', { timeout: 5000 });
    await page.waitForSelector('#checklist li.alldone:has-text("steps are done")');
    await page.click('#settingsNav .pagebtn[data-page="General"]');
    await page.waitForSelector('#settings.screen.active', { timeout: 5000 });
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="General"]', { timeout: 5000 });
  } },
  { name: 'Setup is a page of Settings while a step is left', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('nav button[data-screen="setup"]')) throw new Error('Setup is a button in the sidebar');
    await toSetup(page);
    await page.waitForSelector('#checklist li', { state: 'visible', timeout: 5000 });
  } },
  // The phone's Status shows Setup's unfinished steps (Setup isn't one of its tabs; redesign-loop R10): how many are left,
  // the next few by name, and Continue to Setup. Not on the computer, whose Settings has Setup.
  { name: "The owner's phone: Status shows Setup's unfinished steps, and Continue opens Setup", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    const card = '#setupOnStatus .setuponstatus';
    await page.waitForSelector(`${card}:has-text("Finish setting up")`, { timeout: 5000 });
    const said = await page.textContent(`${card} p`);
    if (!/^\d+ left$/.test(said.trim())) throw new Error(said);
    if (!(await page.locator(`${card} .setupnext li`).count())) throw new Error('no step named');
    await page.click(`${card} button:text-is("Continue")`);
    await page.waitForSelector('#setup.active', { timeout: 5000 });
  } },
  // The phone's Status beside Backups: This machine from the computer's machine card (core.Machine), as the iPhone app's,
  // in place of the Nightly updates tile; the updates and Pause under it. On battery is amber; little room is red.
  { name: "The phone's Status: This machine beside Backups, its free space and power", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig:has-text("412 GB")', { timeout: 5000 });
    if ((await page.textContent('#statusMachine .anthead h2')).trim() !== 'This machine') throw new Error('not named This machine');
    // A machine that's fine says nothing on its line.
    if (/Plugged in/.test(await page.textContent('#statusMachine'))) throw new Error('the card says Plugged in');
    await page.waitForSelector('#statusMachine .antfoot button');
    if (await page.locator('#tiles .tile:has(.label:text-is("Nightly updates"))').count()) throw new Error('the Nightly updates tile is still there');
  } },
  { name: "The phone's Status: This machine says when the computer is on battery or short of room", screen: 'status', phone: ['companion'], mock: { machine: { free: 3e9, total: 994e9, low: true, power: 'battery', keptAwake: true } }, run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig.bad:has-text("3.0 GB")', { timeout: 5000 });
    await page.waitForSelector('#statusMachine .antline .warn:has-text("On battery")');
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
  { name: "The machine card from a computer that doesn't send its memory: no bar, no Up", screen: 'status', phone: ['companion'], run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig:has-text("412")', { timeout: 5000 });
    if (await page.locator('#statusMachine .memline').count()) throw new Error('a memory line without the memory');
    if (!(await page.locator('#statusMachine .ovbar:has-text("used")').count())) throw new Error("the drive's bar is gone");
    if (/\bUp (\d|a |an )/.test(await page.textContent('#statusMachine'))) throw new Error('Up without a boot time');
  } },
  { name: "The computer's Status doesn't repeat Setup's steps", screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 5000 });
    if (await page.isVisible('#setupOnStatus')) throw new Error("Setup's steps on the computer's Status");
  } },
  // The machine's line moved into Status' This Mac card and the sidebar's foot (the redesign): what's wrong in its tone,
  // once, and the foot's dot as the worst; the system and version in the foot's tooltip.
  { name: "Status' This Mac card and the sidebar's foot say how the machine is", screen: 'status', mock: { health: { agent: 'running', lastCheck: new Date().toISOString(), power: 'battery', keptAwake: true } }, run: async (page) => {
    await page.waitForSelector('#statusMac .antline .warn:has-text("On battery")', { timeout: 5000 });
    if (await page.locator('#statusMac .warn:text-is("On battery")').count() !== 1) throw new Error('On battery said twice');
    await page.waitForSelector('#foot .machine .dot.warn', { timeout: 5000 });
    const said = (await page.textContent('#foot .machine')).trim();
    if (!/^\d[\d.,]* [KMGT]B free · on battery$/.test(said)) throw new Error('the foot says: ' + said);
    if (!/\S · \S/.test(await page.getAttribute('#foot .machine', 'title') || '')) throw new Error('no system and version in its tooltip');
    if (await page.locator('#healthLine').count()) throw new Error('the old line is back');
  } },
  { name: 'Update now: the homelab files, then Updated to, without leaving the screen', screen: 'backups', mock: { update: { ...update, app: false } }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]) .head:text-is("Homelab Wizard 0.15.0 is ready")', { timeout: 5000 });
    await page.click('#updateNow');
    await page.waitForSelector('#updateLine .head:text-is("Updating…")', { timeout: 2000 });
    await page.waitForSelector('#updateLine.done .head:text-is("Updated to 0.15.0")', { timeout: 5000 });
    if (!(await page.isVisible('#backups.screen.active'))) throw new Error('the update took the window to another screen');
    if (await page.isVisible('#setupLog')) throw new Error('the update showed a log');
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#updateNotes li:has-text("Settings, organized by category")');
    await page.click('#updateClose');
    await page.waitForSelector('#updateLine', { state: 'hidden' });
  } },
  { name: 'Update now puts the files in place, then the app, which opens again', screen: 'status', mock: { update }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.appInstalled === true, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.updating);
    if (!ran) throw new Error('Update now did not run');
    if (!(await page.isVisible('#updateLine .head:text-is("Updating…")'))) throw new Error('the line does not say it is updating');
  } },
  { name: 'Move out asks twice', screen: 'backups', run: async (page) => {
    await page.click('#moveCard > summary', { timeout: 5000 });
    await page.click('#moveOut', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.moved)) throw new Error('moved on the first click');
    await page.click('#moveOut');
    await page.waitForSelector('#backupTitle:has-text("This machine is stopped")', { timeout: 5000 });
  } },
  { name: 'Move in, or cancel the file dialog', screen: 'backups', mock: { moveFile: '' }, run: async (page) => {
    await page.click('#moveCard > summary', { timeout: 5000 });
    await page.click('#moveIn', { timeout: 5000 });
    await page.waitForTimeout(500);
    if (!(await page.isHidden('#backupPanel'))) throw new Error('a cancelled dialog should leave nothing behind');
  } },
  { name: 'Open an app on a phone, from its page', screen: 'app:vaultwarden', run: async (page) => {
    await page.click('#app button:has-text("Open on a phone")', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Open Vaultwarden on a phone")');
    await page.waitForSelector('#cliActions img[alt^="QR code for https://"]');
    await page.waitForSelector('#cliActions:has-text("Bitwarden")');
  } },
  // Usability task 2's re-run, item 17's words: an app's page says where it's reached without "tailnet", and Status'
  // Status names a setting as Settings does, never by its code name.
  { name: 'An app’s page and Status in plain words: no tailnet, no setting’s code name', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#app .tile:has-text("Address") .value a', { timeout: 5000 });
    const facts = await page.$eval('#app', (e) => e.innerText);
    if (/tailnet/i.test(facts)) throw new Error('the page says tailnet');
    // The owner, Dec 1, "way less words": home only, the usual case, says nothing of where it is reached.
    if (/own private network/.test(facts)) throw new Error('the Address still says "own private network"');
    await page.click('button[data-screen="status"]');
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const shown = await page.$eval('main', (m) => m.innerText);
    const code = shown.match(/\b[A-Z][A-Z0-9]*_[A-Z0-9_]+=(true|false)\b/);
    if (code) throw new Error(`Status says ${code[0]}`);
  } },
  // What CrowdSec stopped: the proxy's page lists today's with where each came from and what it tried, says how
  // many more there were, and other apps' pages have no such card.
  // The owner, Dec 3: 309 rows of "Suspicious requests", and "and 259 more today" did nothing. Each kind from each
  // place is one row with how many and the last; five shown; "2 more" opens them all; the old row is gone.
  ...[[undefined, 'app'], [['companion', 'can-change'], 'web page']].map(([phone, where]) => ({ name: `The proxy’s page: what CrowdSec stopped today, grouped, in the ${where}`, screen: 'app:nginx-proxy-manager', phone, run: async (page) => {
    const card = page.locator('#appStopped');
    await card.locator('h2:has-text("What CrowdSec stopped today")').first().waitFor({ timeout: 5000 });
    await card.locator('text=309 today · 2 banned now').waitFor({ timeout: 3000 });
    const shown = await card.locator('li').evaluateAll((ls) => ls.filter((l) => !l.closest('#stoppedSheet')).map((l) => l.textContent));
    if (shown.length !== 5) throw new Error(`${shown.length} rows on the card, want 5: ${JSON.stringify(shown)}`);
    if (!shown[0].includes('Suspicious requests') || !shown[0].includes('287 today')) throw new Error('the 287 are not one row: ' + shown[0]);
    if (!shown[1].includes('Probing for a known security hole') || !shown[1].includes('Netherlands · Example Hosting B.V. · 3 today') || !shown[1].includes('Banned')) throw new Error('a banned group: ' + shown[1]);
    if (new Set(shown.map((t) => t.replace(/\d+:\d+.*/, ''))).size !== 5) throw new Error('two rows alike: ' + JSON.stringify(shown));
    if (await card.locator('li:has-text("more today")').count()) throw new Error('the old "and N more today" row is still there');
    await page.click('#stoppedMore');
    const sheet = page.locator('#stoppedSheet');
    await sheet.waitFor({ state: 'visible', timeout: 3000 });
    if ((await sheet.locator('li').count()) !== 7) throw new Error(`the sheet lists ${await sheet.locator('li').count()}, want all 7`);
    await sheet.getByRole('button', { name: 'Close' }).click();
    await sheet.waitFor({ state: 'hidden', timeout: 3000 });
  } })),
  // Clear: the homelab keeps when (every screen alike); what came before is gone, a new stop shows again. Not on a
  // device that only looks.
  { name: 'The proxy’s page: Clear empties what CrowdSec stopped today', screen: 'app:nginx-proxy-manager', run: async (page) => {
    await page.click('#stoppedClear', { timeout: 5000 });
    await page.locator('#appStopped').getByText(/^Nothing new since \d/).waitFor({ timeout: 3000 });
    if (!(await page.evaluate(() => window.__MOCK.calls.ClearStopped))) throw new Error('Clear did not ask the homelab');
    if (await page.locator('#stoppedClear, #stoppedMore').count()) throw new Error('Clear or more is still there with nothing to show');
  } },
  { name: 'The proxy’s page: no Clear on a device that only looks', screen: 'app:nginx-proxy-manager', phone: ['companion'], run: async (page) => {
    await page.locator('#appStopped li').first().waitFor({ timeout: 5000 });
    if (await page.locator('#stoppedClear').count()) throw new Error('Clear on a device that only looks');
  } },
  { name: 'An app’s page says what was done to it, and everything is searchable', screen: 'app:vikunja', run: async (page) => {
    const card = page.locator('#appDone');
    await card.locator('h2:has-text("Recently done")').waitFor({ timeout: 5000 });
    const rows = card.locator('li');
    await rows.first().waitFor({ timeout: 3000 });
    const texts = await rows.allTextContents();
    if (texts.length !== 3 || !texts[0].includes('Restarted Vikunja') || !texts[0].includes('by this computer') || !texts[1].includes('by the watchdog') || texts.some((t) => t.includes('Immich'))) throw new Error(`Vikunja's newest first, only its own: ${JSON.stringify(texts)}`);
    await card.getByRole('button', { name: 'Everything that was done…' }).click();
    const sheet = page.locator('#doneSheet');
    await sheet.locator('h2:has-text("Everything that was done")').waitFor({ timeout: 3000 });
    await sheet.locator('li:has-text("Stopped Immich")').waitFor({ timeout: 3000 });
    await sheet.getByLabel('Search what was done').fill('iphone');
    await page.waitForFunction(() => document.querySelectorAll('#doneSheet li').length === 1, null, { timeout: 3000 });
    await sheet.getByLabel('Search what was done').fill('nothing like this');
    await sheet.getByText('Nothing done matches “nothing like this”.').waitFor({ timeout: 3000 });
    await sheet.getByRole('button', { name: 'Close' }).click();
    await sheet.waitFor({ state: 'hidden', timeout: 3000 });
  } },
  { name: 'An app’s page with nothing done to it says so', screen: 'app:vikunja', mock: { history: [] }, run: async (page) => {
    await page.locator('#appDone').getByText('Nothing yet.', { exact: true }).waitFor({ timeout: 5000 });
  } },
  { name: 'CrowdSec’s page on a quiet day', screen: 'app:crowdsec', mock: { protection: { ...protection, today: [], todayCount: 0, todayGroups: [], bannedNow: 0 } }, run: async (page) => {
    await page.locator('#appStopped').getByText(/^Nothing yet today; 14 this week, the last /).waitFor({ timeout: 5000 });
  } },
  { name: 'The proxy’s page when CrowdSec can’t be read', screen: 'app:nginx-proxy-manager', mock: { protection: null }, run: async (page) => {
    await page.locator('#appStopped').getByText('CrowdSec can\'t be read: it and the proxy need to be running.').waitFor({ timeout: 5000 });
  } },
  { name: 'Other apps’ pages have no CrowdSec card', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appUpdates', { timeout: 5000 });
    if (await page.locator('#appStopped').count()) throw new Error('Vikunja\'s page shows what CrowdSec stopped');
  } },
  // Downloads are private (arr item 2): qBittorrent's page says whether its downloads leave only through the VPN,
  // why not in words, and offers Connect apps when that ties it to the tunnel; then it asks again.
  { name: 'qBittorrent’s page: downloads are private', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] }, privacy: { private: true, said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection." } }, run: async (page) => {
    const card = page.locator('#appPrivate');
    await card.locator('h2:has-text("Downloads are private")').waitFor({ timeout: 5000 });
    await card.locator('li:has(.dot.ok):has-text("Yes: only through the VPN")').waitFor({ timeout: 3000 });
    await card.getByText('never your home connection').waitFor({ timeout: 3000 });
    if (await card.getByRole('button', { name: 'Connect apps' }).count()) throw new Error('Connect apps offered while private');
  } },
  // Arr item 2b: the card says where searching leaves from too, through the VPN or from home.
  { name: 'qBittorrent’s page: searching through the VPN too', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] }, privacy: { private: true, said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection.", search: 'Searching goes through ProtonVPN too: the search sites see its address, not yours.' } }, run: async (page) => {
    const card = page.locator('#appPrivate');
    await card.locator('li:has(.dot.ok):has-text("Searching: through the VPN too")').waitFor({ timeout: 5000 });
  } },
  { name: 'qBittorrent’s page: searching from home says so', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] }, privacy: { private: true, said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection.", search: 'Searching leaves through your home connection: the search sites see your address. Turn on Search through the VPN in Settings to change that (it needs the ProtonVPN key).' } }, run: async (page) => {
    const card = page.locator('#appPrivate');
    await card.locator('li:has(.dot.warn):has-text("Searching: from your home connection")').waitFor({ timeout: 5000 });
    await card.getByText('Search through the VPN in Settings').waitFor({ timeout: 3000 });
  } },
  { name: 'qBittorrent’s page: not tied to the VPN yet, Connect apps ties it', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] }, privacy: { private: false, said: "The VPN is connected, but qBittorrent isn't tied to the VPN's tunnel yet. Connect apps ties it.", fix: 'wire' } }, run: async (page) => {
    const card = page.locator('#appPrivate');
    await card.locator('li:has(.dot.bad):has-text("Not yet")').waitFor({ timeout: 5000 });
    await card.getByText("isn't tied to the VPN's tunnel yet").waitFor({ timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.privacy = { private: true, said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection." }; });
    await card.getByRole('button', { name: 'Connect apps' }).click();
    await card.locator('li:has(.dot.ok):has-text("Yes: only through the VPN")').waitFor({ timeout: 5000 });
  } },
  { name: 'qBittorrent’s page when the check can’t be read', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] } }, run: async (page) => {
    await page.locator('#appPrivate').getByText("Can't check right now.").waitFor({ timeout: 5000 });
  } },
  { name: 'Other apps’ pages have no Downloads are private card', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appUpdates', { timeout: 5000 });
    if (await page.locator('#appPrivate').count()) throw new Error('Vikunja\'s page shows Downloads are private');
  } },
  { name: 'Sign-in details for the proxy, from its page', screen: 'app:nginx-proxy-manager', run: async (page) => {
    await page.click('#appPeople button:has-text("Sign-in details")', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Nginx Proxy Manager: sign-in details")');
    await page.waitForSelector('#cliActions .signingroup:has(h4:text-is("Sign in")) .signin:has-text("homelab@example.com")');
    await page.click('#cliActions .signin:has-text("Email") button');
    if ((await page.evaluate(() => window.__MOCK.clipboard)) !== 'homelab@example.com') throw new Error('the email was not copied');
    await page.click('#cliActions .signin:has-text("Password") button');
    // The copy shows on the button itself, saying where to paste it; the password went to the clipboard, not the page.
    await page.waitForSelector('#cliActions .signin:has-text("Password") button.copied:has-text("Copied. Paste it into Proton Pass")');
    if (!(await page.evaluate(() => window.__MOCK.copiedSettings || [])).includes('NPM_API_PASSWORD')) throw new Error('the password was not copied by the computer');
    if (await page.locator('#cliActions .signin:has-text("Email") button.copied').count()) throw new Error('only the last copy is highlighted');
  } },
  // Arr item 8: media automation folded away. Seerr, where the household asks, shows beside Jellyfin in Media; the apps
  // in between sit last on Status, folded under one line saying what they do (their names on hover), and open on a click.
  { name: 'Status: on the overview, media automation last under its one line, Seerr in Media', screen: 'status',
    mock: { statusOpen: '', status: { ...status, apps: [...status.apps,
      { id: 'jellyfin', name: 'Jellyfin', state: 'running', health: 'healthy', url: 'http://localhost:8096' },
      { id: 'seerr', name: 'Seerr', state: 'running', health: 'healthy', url: 'http://localhost:5055' },
      { id: 'prowlarr', name: 'Prowlarr', state: 'running', health: 'healthy', url: 'http://localhost:9696' },
      { id: 'sonarr', name: 'Sonarr', state: 'running', health: 'healthy', url: 'http://localhost:8989' },
      { id: 'radarr', name: 'Radarr', state: 'running', health: 'healthy', url: 'http://localhost:7878' }] } }, run: async (page) => {
    // On the overview's panel: Media automation last of the catalog's, under its one line; Seerr in Media's row.
    await page.waitForSelector('#statusPanel .ovrow[data-key="media-automation"]', { timeout: 5000 });
    const rows = await page.$$eval('#statusPanel .ovrow', (rs) => rs.map((r) => r.dataset.key).filter((k) => k !== 'own'));
    if (rows[rows.length - 1] !== 'media-automation') throw new Error('panel rows: ' + rows.join(', '));
    // The owner, Dec 1, "way less words": a category's row is its name; the line under it went (arr item 8's
    // "Finds and downloads what you ask for in Seerr" with it). Its apps stay named on hover.
    if (await page.locator('#statusPanel .ovrow[data-key="media-automation"] .ovname .muted').count()) throw new Error('a line still sits under Media automation');
    if (!/Prowlarr/.test(await page.getAttribute('#statusPanel .ovrow[data-key="media-automation"]', 'title'))) throw new Error('its apps are not named on hover');
    // Its row names two and counts the rest; every one of them is in its tooltip.
    if (!/Seerr/.test(await page.getAttribute('#statusPanel .ovrow[data-key="media"]', 'title'))) throw new Error('Seerr is not in Media');
  } },
  { name: 'Status: media automation sits last, Seerr beside Jellyfin', screen: 'status',
    mock: { statusOpen: '', status: { ...status, apps: [...status.apps,
      { id: 'jellyfin', name: 'Jellyfin', state: 'running', health: 'healthy', url: 'http://localhost:8096' },
      { id: 'seerr', name: 'Seerr', state: 'running', health: 'healthy', url: 'http://localhost:5055' },
      { id: 'prowlarr', name: 'Prowlarr', state: 'running', health: 'healthy', url: 'http://localhost:9696' },
      { id: 'sonarr', name: 'Sonarr', state: 'running', health: 'healthy', url: 'http://localhost:8989' },
      { id: 'radarr', name: 'Radarr', state: 'running', health: 'healthy', url: 'http://localhost:7878' }] } }, run: async (page) => {
    // The overview's categories: Media automation last (Your own apps aside).
    await page.waitForSelector(homeRows, { timeout: 5000 });
    const order = await page.$$eval('#statusPanelCard .ovrow', (rs) => rs.map((r) => r.dataset.key));
    if (order.filter((k) => k !== 'own').pop() !== 'media-automation') throw new Error(`categories: ${order.join(', ')}`);
    // Seerr is in Media with Jellyfin, not with the automation.
    await toStatusPart(page, 'media');
    const media = await page.$$eval('#statusPart .cattile:not(.toadd) .catname', (n) => n.map((x) => x.textContent));
    if (!media.includes('Seerr') || !media.includes('Jellyfin')) throw new Error('Media: ' + media.join(', '));
    await toStatusPart(page, 'media-automation');
    const auto = await page.$$eval('#statusPart .cattile:not(.toadd) .catname', (n) => n.map((x) => x.textContent));
    if (auto.includes('Seerr') || !auto.includes('Sonarr')) throw new Error('Media automation: ' + auto.join(', '));
  } },
  // The ⚙ on every app's page (on every Status row until the owner, Dec 4; the owner, Nov 19): Sonarr's own API key, from its config.xml, to paste into another app;
  // the bounce goes with Reduce Motion, the highlight stays.
  { name: 'The gear on Sonarr’s page copies its API key', screen: 'status',
    mock: { status: { ...status, apps: [...status.apps, { id: 'sonarr', name: 'Sonarr', state: 'running', health: 'healthy', url: 'http://localhost:8989' }] } }, run: async (page) => {
    await openAppPage(page, 'Sonarr');
    await page.click('#app.active .pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Sonarr: sign-in details")');
    await page.waitForSelector('#cliActions .signin:has-text("Address"):has-text("localhost:8989")');
    const key = '#cliActions .signingroup:has(h4:text-is("Paste into another app")) .signin:has-text("API key")';
    if ((await page.textContent(key + ' strong')) !== '••••••••') throw new Error('the key shows as dots');
    await page.click(key + ' button');
    await page.waitForSelector(key + ' button.copied:has-text("Copied. Paste it into Proton Pass")');
    if ((await page.evaluate(() => window.__MOCK.copiedKeys || [])).join() !== 'sonarr') throw new Error('Sonarr’s key was not copied by the computer');
    if ((await page.$eval(key + ' button', (b) => getComputedStyle(b).animationName)) !== 'copybounce') throw new Error('no bounce');
    // The ring around it shows, over each system's own button look.
    if (!/\b2px\b/.test(await page.$eval(key + ' button', (b) => getComputedStyle(b).boxShadow))) throw new Error('no highlight around the button');
    await page.emulateMedia({ reducedMotion: 'reduce' });
    if ((await page.$eval(key + ' button', (b) => getComputedStyle(b).animationName)) !== 'none') throw new Error('it bounces with Reduce Motion');
  } },
  // 1b (the owner, Nov 19): after a copy, a quiet Saved tick, kept by name; the ⚙'s dot goes once nothing is left.
  { name: 'Sign-in details: Saved in Proton Pass clears the dot on the gear', screen: 'status',
    mock: { unkeptApps: { sonarr: 1 }, status: { ...status, apps: [...status.apps, { id: 'sonarr', name: 'Sonarr', state: 'running', health: 'healthy', url: 'http://localhost:8989' }] } }, run: async (page) => {
    const gear = '#app.active .pagehead button.gear';
    await openAppPage(page, 'Sonarr');
    await page.waitForSelector(`${gear} .gearDot`, { timeout: 5000 });
    await page.click(gear);
    const key = '#cliActions .signin:has-text("API key")';
    await page.waitForSelector(key + ' button');
    if (await page.locator(key + ' .signinkept').count()) throw new Error('the tick shows before a copy');
    await page.click(key + ' button');
    await page.click(key + ' .signinkept input');
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.markedKept)) !== '[["app:sonarr",true]]') throw new Error('not ticked by name');
    await page.waitForSelector(`${gear}:not(:has(.gearDot))`, { timeout: 5000 });
  } },
  { name: 'Sign-in details: Duplicati’s passphrases are under Keep safe', screen: 'app:duplicati', run: async (page) => {
    await page.click('.pagehead button.gear', { timeout: 5000 });
    const keep = '#cliActions .signingroup:has(h4:text-is("Keep safe"))';
    await page.waitForSelector(`${keep}:has-text("Without this the backups can’t be opened")`);
    if ((await page.locator(`${keep} .signin`).count()) !== 2) throw new Error('both passphrases are listed');
    if (await page.locator('#cliActions .signin:has-text("Settings key")').count()) throw new Error('an internal secret is listed');
  } },
  // Two passwords in one group are told apart by name, not both called "Password".
  { name: 'Sign-in details: PsiTransfer’s two passwords are named', screen: 'status',
    mock: { status: { ...status, apps: [...status.apps, { id: 'psitransfer', name: 'PsiTransfer', state: 'running', health: 'healthy', url: 'http://localhost:3030' }] } }, run: async (page) => {
    await openAppPage(page, 'PsiTransfer');
    await page.click('#app.active .pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliActions .signingroup:has(h4:text-is("Sign in")) .signin');
    const labels = await page.$$eval('#cliActions .signingroup:has(h4:text-is("Sign in")) .signin > span.muted:first-child', (s) => s.map((e) => e.textContent));
    if (labels.length !== 2 || new Set(labels).size !== 2 || !labels.some((l) => /upload/i.test(l))) throw new Error('labels: ' + labels.join(' | '));
  } },
  { name: 'Sign-in details: Tdarr’s login and the key Tidy Up uses', screen: 'status',
    mock: { status: { ...status, apps: [...status.apps, { id: 'tdarr', name: 'Tdarr', state: 'running', health: 'healthy', url: 'http://localhost:8265' }] } }, run: async (page) => {
    await openAppPage(page, 'Tdarr');
    await page.click('#app.active .pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliActions .signingroup:has(h4:text-is("Sign in")) .signin:has-text("User name")');
    await page.waitForSelector('#cliActions .signingroup:has(h4:text-is("Paste into another app")) .signin');
  } },
  { name: 'Sign-in details: an app with nothing to copy says so', screen: 'app:vikunja', run: async (page) => {
    await page.click('.pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliActions .signinempty:has-text("Nothing to sign in with here")');
    await page.waitForSelector('#cliActions .signin:has-text("Address")');
  } },
  // Shapes as well as colours: on Status a running app's dot is a circle, one that needs a look a triangle, one that is
  // down a cross, so the state reads without telling green from red, and still in forced colours (Windows' contrast
  // themes), where every dot is drawn in one colour.
  { name: 'Status: the dot of each state has its own shape, in forced colours too', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, health: 'unhealthy' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .dot.bad', { timeout: 5000 });
    const shapes = () => page.evaluate(() => Object.fromEntries(['ok', 'warn', 'bad'].map((t) => {
      const d = document.querySelector(`#statusPart .cattile .dot.${t}`);
      return [t, d ? getComputedStyle(d).clipPath : 'missing'];
    })));
    for (const forced of ['none', 'active']) {
      await page.emulateMedia({ forcedColors: forced });
      const s = await shapes();
      if (s.ok !== 'none' || !s.warn.startsWith('polygon') || !s.bad.startsWith('polygon') || s.warn === s.bad) throw new Error(`forced colours ${forced}: ${JSON.stringify(s)}`);
    }
    await page.emulateMedia({ forcedColors: 'none' });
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
  { name: 'After Later, the sidebar says an update is ready, and brings the line back', screen: 'status', mock: { update }, run: async (page) => {
    if (await page.isVisible('#footUpdate')) throw new Error('the sidebar repeats the line');
    await page.click('#updateLater', { timeout: 5000 });
    await page.waitForSelector('#updateLine', { state: 'hidden' });
    await page.click('#footUpdate:has-text("Update ready")', { timeout: 5000 });
    await page.waitForSelector('#updateLine:not([hidden]) #updateNow');
    if (await page.isVisible('#setup.active')) throw new Error('it opened Setup');
  } },
  { name: 'A build made by hand is told to get the newest, in one line', screen: 'status', mock: { update: { state: 'blocked', app: false, files: 0, blocked: 'This build was made by hand: build or download the newest one' }, upgrade: { ...upgrade, behind: 0, changes: [], appBehind: 2, appCommit: '0123456789', web: 'https://github.com/o/r' } }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]) .sub:has-text("made by hand")', { timeout: 5000 });
    if (await page.isVisible('#updateNow')) throw new Error('Update now offered where it cannot');
    await page.click('nav button[data-screen="settings"]');
    // The version is on the machine's own page of Settings, which General opens before (as #hostInfo's case).
    await thisMachinePage(page);
    await page.waitForSelector('#versionInfo:has-text("build 0123456")');
  } },
  { name: 'A copy that cannot replace itself offers its download', screen: 'status', mock: { host: { ...host, os: 'Windows 11', machine: 'this machine' }, update: { state: 'blocked', version: '0.15.0', app: true, files: 0, blocked: 'This copy of the app cannot replace itself: download the new one', page: 'https://github.com/o/r/releases/tag/v0.15.0' } }, run: async (page) => {
    await page.click('#updateDownload', { timeout: 5000 });
    const opened = await page.evaluate(() => window.__MOCK.opened || '');
    if (!opened.includes('/releases/tag/v0.15.0')) throw new Error(`opened ${opened}`);
    await page.click('nav button[data-screen="settings"]');
    // The machine's facts are on its own page of Settings (General opens first since #935): there, a copy on Windows says
    // Tray icon. Without opening it the case passed only while the card had not yet been put off the page.
    await thisMachinePage(page);
    await page.waitForSelector('#hostInfo:has-text("Tray icon")');
  } },
  // On the Mac, where it was asked to try again before the new build was found again: the line is red, as a failure,
  // and Try again runs Update now (which reads the newest build itself), so it is not a line that only says what to do.
  { name: 'An update that did not install is red, and Try again runs the update', screen: 'status', mock: { update: { state: '', files: 0, app: false, version: '0.16.42', notInstalled: 'The update to 0.16.42 did not install: the new build was not put in place. Install it by hand from its release page, or try again.', page: 'https://github.com/o/r/releases/latest' } }, run: async (page) => {
    await page.waitForSelector('#updateLine.failed .line.failed .head:has-text("did not install")', { timeout: 5000 });
    const bg = await page.$eval('#updateLine', (e) => getComputedStyle(e).backgroundColor);
    const soft = await page.evaluate(() => { const d = document.createElement('div'); d.style.background = 'var(--bad-soft)'; document.body.append(d); const c = getComputedStyle(d).backgroundColor; d.remove(); return c; });
    if (bg !== soft) throw new Error(`the line's colour is ${bg}, not the failure's ${soft}`);
    await page.waitForSelector('#updateDownload');
    await page.click('#updateRetry');
    await page.waitForFunction(() => window.__MOCK.calls.UpdateNow >= 1, null, { timeout: 3000 });
  } },
  { name: 'An update that did not install says so and why, offers its download, and goes when closed', screen: 'status', mock: { host: { ...host, os: 'Windows 11', machine: 'this machine' }, update: { ...update, files: 0, notInstalled: 'The update to 0.15.0 did not install: Windows blocked the new build. Install it by hand from its release page, or try again.', page: 'https://github.com/o/r/releases/tag/v0.15.0' } }, run: async (page) => {
    await page.waitForSelector('#updateLine .line.failed .head:text-is("Homelab Wizard 0.15.0 did not install")', { timeout: 5000 });
    await page.waitForSelector('#updateLine .sub:has-text("Windows blocked the new build")');
    if (await page.$('#updateNow')) throw new Error('it offers Update now as if nothing happened');
    await page.waitForSelector('#updateRetry');
    await page.click('#updateDownload');
    const opened = await page.evaluate(() => window.__MOCK.opened || '');
    if (!opened.includes('/releases/tag/v0.15.0')) throw new Error(`opened ${opened}`);
    await page.click('#updateClose');
    await page.waitForSelector('#updateLine .head:text-is("Homelab Wizard 0.15.0 is ready")', { timeout: 5000 });
  } },
  // Settings on the phone's page (#596's gap 6), as the iPhone app has them: the settings this phone may change, none
  // of its secrets nor what it connects through, Save on a phone allowed changes; nothing on a wall screen.
  { name: 'Settings on a phone that may change things: the everyday ones, saved', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    // At a phone's width the pages are a pop-up to pick from, where the computer's narrow window has it.
    await page.selectOption('#settingsPick select', 'Alerts', { timeout: 5000 });
    // General, People and Phones as on the computer (the owner, Nov 26: parity; Dec 3: the web page as the app's);
    // Appearance is the computer's own window.
    const pages = await page.$$eval('#settingsPick option', (o) => o.map((x) => x.value));
    if (pages.includes('Appearance')) throw new Error("the computer's own Appearance on the phone: " + pages.join(', '));
    for (const want of ['General', 'People', 'Devices']) if (!pages.includes(want)) throw new Error(`no ${want} on a phone that may change things: ${pages.join(', ')}`);
    await page.fill('#setting-QUIET_HOURS input', '23-6');
    await page.click('#saveSettings:text-is("Save 1 change")', { timeout: 3000 });
    await page.waitForSelector('#saveSettings', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.saved || {})).QUIET_HOURS !== '23-6') throw new Error('not saved');
    // Nothing a phone can't change or use: no secret, no setting it connects through; Phones, People and Uninstall only
    // on their own pages, not on Alerts.
    for (const sel of ['#setting-CLOUDFLARE_API_TOKEN', '#setting-PHONE_COMPANION', '#phonesCard', '#peopleCard', '#uninstallCard', '#report']) {
      if (await page.isVisible(sel)) throw new Error(`${sel} on the phone`);
    }
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('asked what a phone is refused: ' + refused.join(', '));
  } },
  { name: 'Settings on a phone that only looks: read, no Save', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    await page.selectOption('#settingsPick select', 'Alerts', { timeout: 5000 });
    await page.waitForSelector('#setting-QUIET_HOURS', { timeout: 3000 });
    if (await page.isEnabled('#setting-QUIET_HOURS input')) throw new Error('a field to type in, on a phone that only looks');
    if (await page.isVisible('#saveSettings')) throw new Error('Save on a phone that only looks');
  } },
  { name: 'Settings is not on a wall screen', screen: 'status', phone: ['companion', 'kiosk'], run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="settings"]')) throw new Error('Settings on a wall screen');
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
  { name: 'A homelab with no apps yet: Status says to choose some, with no empty list', screen: 'status', mock: { status: { ...status, apps: [], savings: 0 } }, run: async (page) => {
    await page.waitForSelector('#statusEmpty:has-text("No apps yet")', { timeout: 5000 });
    for (const sel of ['#tiles .tile', '#status table.grouped', '#statusAll']) if (await page.isVisible(sel)) throw new Error(`${sel} shows with no apps`);
    await page.click('#statusEmpty button:text-is("Find an app")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    // With no apps yet, the starter sets are there to start from.
    await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 });
  } },
  { name: 'Backups before the first night: no 0 of 0, and no restore test said to be proven', screen: 'backups', mock: { backups: { ...backups, lastRun: undefined, envCopied: undefined, stale: 0, paused: 0, copies: [], restoreTest: { history: [] } } }, run: async (page) => {
    await page.waitForSelector('#copiesTile .value:text-is("None yet")', { timeout: 5000 });
    await page.waitForSelector('#restoreTile .value:text-is("Never")');
    if (await page.isVisible('#restoreTile:has-text("Proven")')) throw new Error('a restore test that never ran is called proven');
  } },
  // An app's week says when it was last down, for how long, and why (the watchdog's outages), not "Missed checks on
  // Thursday": with two, how many times; with misses but no outage, that each passed the next time; from an older agent
  // with no outages, how many checks it didn't answer.
  ...[
    // The owner, Dec 1, "way less words": when, on the tile; why (the raw error), on hover.
    ['its last outage, and why', { vikunja: [{ from: dayAt(5, 14, 0), to: dayAt(5, 14, 30), problem: 'nothing answers on its port' }, { from: dayAt(3, 3, 10), to: dayAt(3, 3, 55), problem: 'HTTP 502' }] },
      (d) => `Down ${d} at 3:10 AM for 45 minutes · 2 outages`, 'HTTP 502'],
    // Misses that each passed the next time: nothing to say under Up 99%.
    ['misses that passed the next time', {}, () => '', ''],
    ['from an older agent', undefined, (d, long) => `It didn't answer 3 of its checks on ${long}`, ''],
  ].map(([what, outages, want, why]) => ({ name: `An app's week says ${what}`, screen: 'app:vikunja', mock: { ...pageMock, watchdog: { ...watchdog, ...(outages ? { outages } : {}) } }, run: async (page) => {
    const d = new Date(); d.setDate(d.getDate() - 3);
    const words = want(d.toLocaleDateString('en-US', { weekday: 'short' }), d.toLocaleDateString('en-US', { weekday: 'long' }));
    const tile = '.tile:has-text("This week")';
    await page.waitForSelector(`${tile} .value:has-text("Up")`, { timeout: 5000 });
    if (words) await page.waitForSelector(`${tile}:has-text("${words}")`, { timeout: 5000 });
    const text = await page.textContent(tile);
    for (const w of ['Last down', 'Each check it missed passed the next time', 'HTTP 502', 'Every check passed']) if (text.includes(w)) throw new Error(`the tile still says "${w}": ${text}`);
    if (why && !(await page.locator(`${tile} [title*="${why}"]`).count())) throw new Error(`"${why}" is not on hover`);
  } })),
  // A stopped app's week, with the watchdog running (Status's header says checks are on): not "once Setup turns it on",
  // but that the watchdog doesn't check it while it's stopped (Account 3's tester, task 2).
  { name: "A stopped app's week says it isn't checked while stopped, not to turn Setup on", screen: 'app:mealie', mock: { ...pageMock, watchdog }, run: async (page) => {
    await page.waitForSelector('.tile:has-text("This week"):has-text("The watchdog doesn\'t check it while it\'s stopped")', { timeout: 5000 });
    if (await page.isVisible('.tile:has-text("This week"):has-text("once Setup turns it on")')) throw new Error('it says to turn on what is on');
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
  { name: 'Windows: buttons and links take the accent picked in Settings', screen: 'status', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11', accent: { light: '#c30052', dark: '#ff4fa3' } } }, run: async (page) => {
    await page.waitForSelector('html.sys-accent', { timeout: 5000 });
    const [accent, dark] = await page.evaluate(() => [getComputedStyle(document.documentElement).getPropertyValue('--accent').trim(), matchMedia('(prefers-color-scheme: dark)').matches]);
    if (accent !== (dark ? '#ff4fa3' : '#c30052')) throw new Error(`--accent is ${accent}`);
  } },
  { name: 'Mac: the Dock icon shows how many apps need a look', screen: 'status', run: async (page) => {
    await page.waitForFunction(() => window.__MOCK.attention !== undefined, null, { timeout: 5000 });
    const [dock, side] = await page.evaluate(() => [window.__MOCK.attention, document.getElementById('statusCount').textContent]);
    if (String(dock) !== side) throw new Error(`Dock ${dock}, sidebar ${side}`);
  } },
  { name: 'Mac: the accent from System Settings, with dark text on yellow', screen: 'status', mock: { host: { ...host, accent: { light: '#ffcc00', dark: '#ffd60a', text: '#000' } } }, run: async (page) => {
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
    const [cursor, select, field] = await page.evaluate(() => [getComputedStyle(document.querySelector('nav button')).cursor, getComputedStyle(document.querySelector('h1')).userSelect, getComputedStyle(document.querySelector('pre') || document.body).userSelect]);
    if (cursor !== 'default' || select !== 'none' || field !== 'text') throw new Error(`cursor ${cursor}, h1 ${select}, pre ${field}`);
  } },
  // Health in one line: at the top of every screen but Status, the one thing that needs you; nothing when all is well.
  // On every screen but Home and its pages (Backups among them, the owner, Nov 28): on Settings, the one app that needs a look.
  { name: 'Health in one line: on Settings the one app that needs a look, and Open Home; none on Backups', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#backups.active #copiesCard', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('#oneLine')) throw new Error('the line shows on Backups, a page of Home');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#oneLine.trouble:has-text("Mealie: Stopped")', { timeout: 5000 });
    await page.click('#oneOpen');
    await page.waitForSelector('#status.active', { timeout: 3000 });
    if (await page.isVisible('#oneLine')) throw new Error('the line shows on Status too');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForSelector('#oneLine:has-text("Mealie: Stopped")', { timeout: 5000 });
    // A page shows under the line: Settings opened before it was read once kept no page, and came back empty.
    await page.waitForSelector('#settings .setgroup:visible', { timeout: 5000 });
  } },
  // The owner, Nov 29: "Fix 3 apps" up top, over an Apps card of 36 running and category rows all green ticks. Every
  // app running, two with changed settings: the button, the Apps card and each row's amber pill count them alike.
  { name: 'Status: Fix N apps matches what the rows show', screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 });
    if ((await page.textContent('#fixIt')).trim() !== 'Fix 2 apps') throw new Error('the button says ' + (await page.textContent('#fixIt')));
    await page.waitForSelector('#statusApps .antfix .pillgo:has-text("Apply new settings · 2 apps")', { timeout: 3000 });
    // The owner, Dec 1: the headline is the count alone; what needs a look is the line under it.
    if (await page.locator('#statusApps .antfig:has-text("need attention")').count()) throw new Error('"need attention" is still in the Apps headline');
    await page.waitForSelector('#statusPanelCard .ovli .ovfix', { timeout: 5000 });
    const pills = await page.$$eval('#statusPanelCard .ovfix', (ps) => ps.map((p) => p.textContent.replace(/\D+/g, ' ').trim()));
    const sum = pills.reduce((n, t) => n + Number(t.split(' ')[0]), 0);
    if (sum !== 2) throw new Error('the rows\' amber pills count ' + JSON.stringify(pills));
    await page.click('#statusPanelCard .ovli:has(.ovfix) .ovrow');
    await page.waitForSelector('#statusPart :text("Its settings changed: Fix applies them")', { timeout: 5000 });
  } },
  // The owner, Dec 1: "a small x next to the yellow indicators to be able to remove them". × on a row's amber pill
  // hides it, and the Apps card's line and Fix's count with it, until something new goes wrong with those apps.
  { name: 'Home: × hides a yellow warning until something new goes wrong', screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.waitForSelector('#statusPanelCard .ovfix .pillx', { timeout: 5000 });
    const rows = await page.locator('#statusPanelCard .ovfix').count();
    for (let i = 0; i < rows; i++) await page.click('#statusPanelCard .ovfix .pillx');
    await page.waitForFunction(() => !document.querySelector('#statusPanelCard .ovfix'), null, { timeout: 3000 })
      .catch(() => { throw new Error('the amber pill stayed after ×'); });
    if (await page.locator('#statusApps .antfix').count()) throw new Error('the Apps card still says what needs a look');
    if (!(await page.isHidden('#fixIt'))) throw new Error('Fix still counts the hidden warnings: ' + (await page.textContent('#fixIt')));
    // Kept by app and reason: closed for another reason than the one it has now, it shows again.
    await page.evaluate(() => {
      const d = JSON.parse(localStorage.getItem('homelab.dismissed') || '{}');
      for (const id of Object.keys(d)) d[id] = 'not-answering';
      localStorage.setItem('homelab.dismissed', JSON.stringify(d));
    });
    await page.reload();
    await page.waitForSelector('#statusPanelCard .ovfix .pillx', { timeout: 8000 })
      .catch(() => { throw new Error('a warning closed for another reason stayed hidden'); });
  } },
  // The owner, Dec 1: "the yellow should be interactable and then serve as a call to action". A row's yellow says
  // what it does and does it: Apply new settings restarts exactly the apps it names, and the Apps card's line too.
  { name: 'Home: the yellow is the action, and restarts only the apps it names', screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    const named = await page.evaluate(() => window.__MOCK.status.apps.filter((a) => a.settingsChanged).map((a) => a.id).sort());
    const go = page.locator('#statusPanelCard .ovfix .pillgo').first();
    await go.waitFor({ timeout: 5000 });
    // Short on the row, so the category's name keeps its room; the rest on hover.
    if (!/^Apply \(\d\)$/.test((await go.textContent()).trim())) throw new Error('its label: ' + (await go.textContent()));
    if (!/^Apply new settings: /.test(await go.evaluate((b) => b.closest('.ovfix').title))) throw new Error('its hover: ' + (await go.evaluate((b) => b.closest('.ovfix').title)));
    if (await page.locator('#statusPanelCard .ovfix:has-text("need attention")').count()) throw new Error('a pill still says "need attention" in place of what it does');
    const rowApps = await go.evaluate((b) => b.closest('.ovfix').title.replace(/^[^:]*: /, '').split(', '));
    await go.click();
    await page.waitForFunction((n) => (window.__MOCK.acted || []).length >= n, rowApps.length, { timeout: 8000 });
    const acted = await page.evaluate(() => window.__MOCK.acted);
    if (acted.some(([, action]) => action !== 'restart')) throw new Error('not a restart: ' + JSON.stringify(acted));
    const ids = acted.map(([id]) => id).sort();
    if (!ids.every((id) => named.includes(id))) throw new Error('restarted an app it did not name: ' + JSON.stringify(acted) + ' named ' + named);
  } },
  { name: "Home: the Apps card's yellow line restarts the apps it counts", screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.click('#statusApps .antfix .pillgo', { timeout: 5000 });
    await page.waitForFunction(() => (window.__MOCK.acted || []).length >= 2, null, { timeout: 8000 });
    const acted = await page.evaluate(() => window.__MOCK.acted);
    if (acted.length !== 2 || acted.some(([, action]) => action !== 'restart')) throw new Error('acted: ' + JSON.stringify(acted));
  } },
  // An app's own page: the pill says New settings with Apply, which restarts it with them, and ×.
  { name: "An app's page: New settings, with Apply and ×", screen: 'app:vikunja', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', settingsChanged: true } : a)) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.waitForSelector('.pagehead .pill.warn .pillact:text-is("Apply new settings")', { timeout: 5000 });
    if (await page.locator('.pagehead :text("Fix applies them")').count()) throw new Error('the pill still names a Fix the page has no button for');
    if (await page.locator('.pagehead .pill.warn:has-text(" up ")').count()) throw new Error('the amber pill still says how long it has been up');
    await page.click('.pagehead .pill .pillx');
    await page.waitForSelector('.pagehead .pill.ok:has-text("Running")', { timeout: 3000 });
    if (await page.locator('.pagehead .pillact').count()) throw new Error('Apply stayed after ×');
    // Reopened with the warning back, the yellow itself applies them: a restart of this app.
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.reload();
    await page.click('.pagehead .pillact:text-is("Apply new settings")', { timeout: 8000 });
    await page.waitForFunction(() => (window.__MOCK.acted || []).some(([id, action]) => id === 'vikunja' && action === 'restart'), null, { timeout: 5000 })
      .catch(async () => { throw new Error('Apply did not restart it: ' + JSON.stringify(await page.evaluate(() => window.__MOCK.acted))); });
  } },
  // The owner, Nov 29: the nights before backups were set up looked like nights that failed. Before the first copy, a
  // hatched outline saying so; a night that failed after it is still red.
  { name: 'Home: the nights before backups were set up are not failed nights', screen: 'status', mock: { statusOpen: '', backups: { ...backups, nights: backups.nights.map((n, k) => ({ ...n, apps: k < 10 ? Object.fromEntries(Object.keys(n.apps).map((id) => [id, 'none'])) : k === 12 ? { ...n.apps, mealie: 'failed' } : n.apps })) } }, run: async (page) => {
    const strip = '#statusBackups .ovdays i';
    await page.waitForSelector(strip, { timeout: 8000 });
    const tones = await page.$$eval(strip, (es) => es.map((e) => e.className));
    // The card shows the last 7 or 14 of the 14 nights: those from before the 11th are before the first copy.
    const pre = 10 - (14 - tones.length);
    if (tones.slice(0, pre).some((t) => t !== 'pre') || tones.slice(pre).includes('pre') || tones[tones.length - 2] !== 'bad') throw new Error('the nights: ' + tones.join(' '));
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
    // Forward again with each of the others: the bar's ›, ⌘], and the mouse's forward button, then back with its back.
    await page.waitForTimeout(400);
    await page.click('#shellNav .fwd');
    if ((await on()) !== 'tidy') throw new Error(`the bar's › went to ${await on()}`);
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
    for (let i = 0; i < 6; i++) await page.mouse.wheel(-60, 0);
    await page.waitForFunction(() => document.querySelector('.screen.active')?.id === 'status', null, { timeout: 3000 });
    await page.waitForTimeout(400);
    for (let i = 0; i < 6; i++) await page.mouse.wheel(60, 0);
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 3000 });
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
  { name: 'Open Jellyfin when it is not running', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'jellyfin' ? { ...a, state: 'not running', health: '' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile:has(.catname:text-is("Jellyfin")) .catbtn button:has-text("Open")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.openedNative)) !== 'jellyfin') throw new Error('Jellyfin was not opened');
  } },
  { name: 'The phone companion before the scheduled jobs: why it is not running', screen: 'status', mock: { statusOpen: 'all', status: { ...status, apps: status.apps.map((a) => (a.id === 'homelab-companion' ? { ...a, state: 'not running' } : a)) } }, run: async (page) => {
    // Not counted yet: System's row on the overview isn't amber, and the Apps card counts every app but it (the preview has
    // Mealie stopped, so "N of M running").
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#statusPanelCard .ovrow[data-key="system"] .pill.warn')) throw new Error('System is amber for it');
    const tile = (await page.textContent('#statusApps .antfig')).replace(/\s+/g, ' ').trim();
    if (!(tile === `${status.apps.length - 1} running` || tile.endsWith(` of ${status.apps.length - 1} running`))) throw new Error(`Apps card: ${tile}`);
    // Its tile says why.
    if (!(await tileWords(page, 'Phone companion')).includes('Starts with the scheduled jobs')) throw new Error(await tileWords(page, 'Phone companion'));
    if (await page.isVisible('#statusPart .cattile:has(.catname:text-is("Phone companion")) .dot.warn')) throw new Error('marked as a warning');
  } },
  { name: 'Start Jellyfin on Linux when it is not running', screen: 'status', mock: { platform: 'Linux x86_64', status: { ...status, apps: status.apps.map((a) => (a.id === 'jellyfin' ? { ...a, state: 'not running', health: '' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile:has(.catname:text-is("Jellyfin")) .catbtn button:has-text("Start")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.openedNative)) !== 'jellyfin') throw new Error('Jellyfin was not started');
  } },
  { name: 'Start Jellyfin on Linux says it asks for the password', screen: 'status', mock: { platform: 'Linux x86_64', status: { ...status, apps: status.apps.map((a) => (a.id === 'jellyfin' ? { ...a, state: 'not running', health: '' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    const title = await page.getAttribute('#statusPart .cattile:has(.catname:text-is("Jellyfin")) .catbtn button:has-text("Start")', 'title', { timeout: 5000 });
    if (!title || !title.includes('asks for your password')) throw new Error(`Linux: ${title}`);
  } },
  { name: 'Start Jellyfin on Windows says it asks for approval', screen: 'status', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2' }, status: { ...status, apps: status.apps.map((a) => (a.id === 'jellyfin' ? { ...a, state: 'not running', health: '' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    const title = await page.getAttribute('#statusPart .cattile:has(.catname:text-is("Jellyfin")) .catbtn button:has-text("Start")', 'title', { timeout: 5000 });
    if (!title || !title.includes('Windows asks for approval')) throw new Error(`Windows: ${title}`);
  } },
  { name: 'A long plan scrolls, so Install stays in reach', screen: 'status', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="arr"] .catname');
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
  } },
  { name: 'After a new app opens, its homelab files follow by themselves', screen: 'status', mock: { update: { state: 'ready', files: 1, app: false, finish: true, version: '0.15.0', notes: ['A change'] } }, run: async (page) => {
    await page.waitForSelector('#updateLine.done .head:text-is("Updated to 0.15.0")', { timeout: 5000 });
    if (await page.isVisible('#updateNow')) throw new Error('it asked for what goes in place by itself');
  } },
  { name: 'An update found in the background: What’s new, no Check again needed', screen: 'status', mock: { update }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]):has-text("Homelab Wizard 0.15.0 is ready")', { timeout: 5000 });
    if (await page.isVisible('#updateNotes')) throw new Error('the notes show before What’s new');
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#updateNotes li:has-text("Updates are found by themselves")');
    // The window coming forward looks again (at most every 10 minutes, app/updates.go).
    const before = await page.evaluate(() => window.__MOCK.looks || 0);
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await page.waitForFunction((n) => (window.__MOCK.looks || 0) > n, before, { timeout: 5000 });
  } },
  { name: 'An update the app finds while open shows by itself', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#updateLine')) throw new Error('a line before an update');
    await page.evaluate((u) => window.__emit('update:state', { ...u, looked: new Date().toISOString(), installOnQuit: true, canInstallOnQuit: true }), update);
    await page.waitForSelector('#updateLine:not([hidden]) #updateNow', { timeout: 2000 });
  } },
  { name: 'Update now shows how far it has come', screen: 'status', mock: { update: { ...update, files: 0, downloaded: false }, downloadSteps: [10, 80] }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForFunction(() => Number(document.querySelector('#updateLine [role="progressbar"]')?.getAttribute('aria-valuenow')) >= 88, null, { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.appInstalled === true);
  } },
  { name: 'An update that stops says why, with Details and Try again', screen: 'status', mock: { update: { ...update, app: false }, updateFails: 'the homelab folder has local changes to compose/media.yaml' }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForSelector('#updateLine.failed .sub:has-text("local changes to compose/media.yaml")', { timeout: 5000 });
    await page.click('#updateDetails');
    await page.waitForSelector('#updateLog:has-text("homelab upgrade --apply")');
    await page.waitForSelector('#updateRetry');
  } },
  { name: 'Later hides the update line', screen: 'status', mock: { update: { ...update, notes: [] } }, run: async (page) => {
    if (await page.isVisible('#updateWhatsNew', { timeout: 5000 })) throw new Error('What’s new shows with no notes');
    await page.click('#updateLater', { timeout: 5000 });
    await page.waitForSelector('#updateLine', { state: 'hidden' });
  } },
  { name: 'No update line without an update', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#updateLine')) throw new Error('the update line shows with no update');
  } },
  { name: 'An app that updates itself never asks for a download', screen: 'status', mock: { update }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]) #updateNow', { timeout: 5000 });
    if (await page.isVisible('#updateDownload') || await page.isVisible('#updateLine:has-text("drag")')) throw new Error('a self-updating app is told to download');
  } },
  { name: 'Paused on battery', screen: 'status', mock: { status: { ...status, batteryPaused: ['navidrome'], apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#statusNote:has-text("On battery: 1 app paused")', { timeout: 5000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Paused on battery")');
  } },
  // An app stopped on purpose says so, and Start them leaves it (its own row has Start); one stopped for a while
  // says until when. A group whose only stopped app was stopped on purpose needs no look, so it stays folded.
  { name: 'Stopped by you: its tile says so, and nothing counts it as a problem', screen: 'status', mock: { statusOpen: '', status: { ...status, stopped: { mealie: { since: new Date().toISOString() }, vikunja: { since: new Date().toISOString(), until: new Date(new Date().getFullYear(), new Date().getMonth(), new Date().getDate() + 1, 8).toISOString() } },
    apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'stopped', health: '', since: undefined } : a)) } }, run: async (page) => {
    // Nothing stopped by itself: the Apps card says all answering, and Household's row on the overview isn't amber.
    await page.waitForSelector('#statusApps .antfig', { timeout: 5000 });
    if (await page.$('#statusApps .antfig.warn')) throw new Error('the Apps card counts an app stopped on purpose as a problem');
    if (await page.$('#statusPanel .ovrow[data-key="household"] .pill.warn')) throw new Error("Household's row is amber for apps stopped on purpose");
    // Each app's tile (on All apps) says why, as its row used to: by you, or until when.
    if ((await tileWords(page, 'Mealie')).replace(/\s+/g, ' ').trim() !== 'Stopped by you') throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    if (!(await tileWords(page, 'Vikunja')).includes('Stopped until tomorrow, 8')) throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
    const mealie = await appTile(page, 'Mealie');
    if (await mealie.locator('.dot.warn, .dot.bad').count()) throw new Error('stopped on purpose is shown as a warning');
    await mealie.locator('.catbtn button:text-is("Start")').click();
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
  } },
  // A restart that keeps failing: the watchdog stopped it, and unlike one stopped by you it needs a look: its row
  // says why with a red dot, the headline names it, its group opens, and the group menu does not call it yours.
  { name: 'Stopped for restarting over and over: its tile says so, and it needs a look', screen: 'status', mock: { statusOpen: '', status: { ...status, stopped: { mealie: { since: new Date().toISOString(), why: 'restarting', restarts: 5 } } } }, run: async (page) => {
    // The Apps card names it, and Household's row on the overview is amber.
    await page.waitForSelector('#statusApps .antline:has-text("Mealie")', { timeout: 5000 });
    await page.waitForSelector('#statusPanel .ovrow[data-key="household"] .pill.warn', { timeout: 3000 });
    if (!(await tileWords(page, 'Mealie')).includes('Stopped: it restarted 5 times in an hour')) throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    const mealie = await appTile(page, 'Mealie');
    if (!(await mealie.locator('.dot.bad').count())) throw new Error('stopped by the watchdog has no red dot');
    await mealie.locator('.catbtn button:text-is("Start")').waitFor({ timeout: 3000 });
  } },
  // An app that stopped by itself, not from the app: its row says when, and why when Docker knows (out of memory, an
  // error, a port taken), with a red dot, and the headline names it; one Docker gave no reason for says only when.
  // Its own row still offers Start.
  { name: 'Stopped by itself: its tile says when and why, and it needs a look', screen: 'status', mock: stoppedByItself(), run: async (page) => {
    await page.waitForSelector('#statusApps .antline:has-text("Mealie")', { timeout: 5000 });
    if (!(await tileWords(page, 'Mealie')).includes('Stopped at 3:12 AM: it ran out of memory')) throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    const mealie = await appTile(page, 'Mealie');
    if (!(await mealie.locator('.dot.bad').count())) throw new Error('an app that ran out of memory has no red dot');
    // One Docker gave no reason for says only when.
    if ((await tileWords(page, 'Vikunja')).replace(/\s+/g, ' ').trim() !== 'Stopped yesterday, 9:40 PM') throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
    await mealie.locator('.catbtn button:text-is("Start")').waitFor({ timeout: 3000 });
  } },
  // The Apps card (the owner's web-wide pictures, Nov 25; never "needs you"): one app stopped is named with what
  // happened, with Start, Logs and its page; two or more, Start all and See them; all well, how many run and the week.
  { name: 'Status: the Apps card names the app that stopped, with Start, Logs and its page', screen: 'status', mock: (() => { const m = stoppedByItself(); m.status.apps = m.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy' } : a)); return m; })(), run: async (page) => {
    const card = '#statusApps';
    await page.waitForSelector(`${card} .antfig.warn`, { timeout: 5000 });
    await page.waitForSelector(`${card} .antline:has-text("Mealie stopped at 3:12 AM: it ran out of memory")`);
    if (/needs? you/i.test(await page.textContent(card))) throw new Error('the card says needs you');
    await page.click(`${card} button:has-text("Start")`);
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
    await page.click(`${card} button:has-text("Logs")`);
    await page.waitForSelector('#app.active #appLog', { timeout: 5000 });
  } },
  { name: 'Status: the Apps card with two stopped offers Start all and See them', screen: 'status', mock: stoppedByItself(), run: async (page) => {
    await page.waitForSelector('#statusApps .antline:has-text("Mealie, Vikunja stopped")', { timeout: 5000 });
    // See them: All apps, where every app is.
    await page.click('#statusApps button:has-text("See them")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja"))', { state: 'visible', timeout: 5000 });
    await toStatusPart(page, 'overview');
    await page.click('#statusApps button:has-text("Start all")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
  } },
  { name: 'Status: the Apps card when all is well, with the week as squares', screen: 'status', mock: { statusOpen: '', status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) } }, run: async (page) => {
    await page.waitForSelector('#statusApps .antfig', { timeout: 5000 });
    if ((await page.textContent('#statusApps .antline')).trim()) throw new Error('the Apps card has a line with nothing wrong');
    const fig = (await page.textContent('#statusApps .antfig')).replace(/\s+/g, ' ').trim();
    if (!/^\d+ running$/.test(fig)) throw new Error(fig);
    await page.waitForSelector('#statusApps .ovdays i', { timeout: 5000 });
    if (await page.locator('#statusApps .ovdays i').count() !== 7) throw new Error('not a square a day of the week');
    // The three cards of one anatomy: their tops and heights the same.
    const boxes = await page.$$eval('#tiles > .ovcard', (cs) => cs.map((c) => { const r = c.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.height)].join(); }));
    if (boxes.length !== 3 || new Set(boxes).size !== 1) throw new Error('the cards differ: ' + boxes.join(' | '));
    // The categories as one panel, each row opening its page.
    await page.click('#statusPanel .ovrow[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
  } },
  // Subscriptions takes each service's price and kind from the row the computer counts (lane D, D1: `counted`), so the
  // page and Status' yearly figure agree: here a service two apps replace at different prices, the cheaper one counted.
  { name: 'Subscriptions: a service two apps replace shows the counted row', screen: 'status', mock: {
    savingsRows: [
      { apps: ['vaultwarden'], replaces: 'Test Vault', kind: 'Equivalent', monthly: 9, annual: 90, condition: 'a', counted: false },
      { apps: ['ntfy'], replaces: 'Test Vault', kind: 'Direct', monthly: 5, annual: 50, condition: 'b', counted: true },
    ],
  }, run: async (page) => {
    await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 });
    const tile = '#subNow .subtile:has-text("Test Vault")';
    await page.waitForSelector(tile, { timeout: 5000 });
    if (await page.locator('#subNow .subtile:has-text("Test Vault")').count() !== 1) throw new Error('the service shows twice');
    const said = (await page.textContent(tile)).replace(/\s+/g, ' ');
    if (!/\$5\.00 a month/.test(said) || !/Direct/.test(said) || !/\$50 a year/.test(said)) throw new Error('not the counted row: ' + said);
    if (!/Vaultwarden/.test(said) || !/ntfy/.test(said)) throw new Error('not both apps: ' + said);
  } },
  // The owner's picture has 14 squares (lane D, D3): from the watchdog's daily summary, two weeks, each with its day's
  // words on hover; a day it didn't run is grey, a day an app was down amber.
  { name: 'Status: the Apps card with the last two weeks as fourteen squares', screen: 'status', mock: {
    status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) },
    watchdog: { ...watchdog, failing: [], daily: Array.from({ length: 14 }, (_, i) => { const d = new Date(); d.setDate(d.getDate() - (13 - i)); return { date: d.toISOString().slice(0, 10), failed: i === 9 ? 1 : 0, runs: i === 3 ? 0 : 96 }; }) },
  }, run: async (page) => {
    await page.waitForSelector('#statusApps .ovdays.fourteen i', { timeout: 5000 });
    const sq = await page.$$eval('#statusApps .ovdays i', (is) => is.map((i) => i.className));
    if (sq.length !== 14 || sq[3] !== 'none' || sq[9] !== 'warn' || sq.filter((c) => c === 'ok').length !== 12) throw new Error('the squares: ' + sq.join(' '));
    if ((await page.textContent('#statusApps .antline')).trim()) throw new Error('the Apps card has a line with nothing wrong');
    // A day's words are in the app's own hover card (the owner, Nov 28), opened by focus as by the pointer.
    const amber = await page.$eval('#statusApps .ovdays i >> nth=9', (i) => { i.focus(); return i.getAttribute('aria-describedby'); }).catch(() => null);
    await page.waitForTimeout(80);
    if (!amber || !/1 app down/.test((await page.textContent('#' + amber)) || '')) throw new Error('no words on the amber day');
    const boxes = await page.$$eval('#tiles > .ovcard', (cs) => cs.map((c) => { const r = c.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.height)].join(); }));
    if (new Set(boxes).size !== 1) throw new Error('the cards differ: ' + boxes.join(' | '));
  } },
  // On the phone, 320px wide and with big text (213px is 320 at 1.5×): the why is all there, on a line of its own if
  // need be, and nothing slides sideways.
  ...[320, 213].map((w) => ({ name: `Stopped by itself, on the phone at ${w}px: the why is all there`, screen: 'status', phone: ['companion'], mock: stoppedByItself(), run: async (page) => {
    await findApp(page, '');
    await page.setViewportSize({ width: w, height: 640 });
    // The Overview keeps the list behind Show every app (the owner's picture, Nov 25): opened first.
    const cell = page.locator('#statusPart .cattile:has(.catname:text-is("Mealie")) .catline');
    await cell.waitFor({ timeout: 5000 });
    await cell.scrollIntoViewIfNeeded();
    const text = (await cell.textContent()).trim();
    if (!text.includes('Stopped at 3:12 AM: it ran out of memory')) throw new Error(`Mealie's row says "${text}"`);
    const bad = await cell.evaluate((e) => {
      const m = document.querySelector('main'), edge = m.getBoundingClientRect().right + 1, found = [];
      if (m.scrollWidth > m.clientWidth + 1) found.push(`the page slides sideways (${m.scrollWidth} px in ${m.clientWidth})`);
      for (const x of [e, ...e.querySelectorAll('*')]) {
        if (getComputedStyle(x).textOverflow === 'ellipsis' && x.scrollWidth > x.clientWidth + 2) found.push('the why is cut off');
        if (x.getBoundingClientRect().right > edge) found.push('the why sticks out');
      }
      return [...new Set(found)];
    });
    if (bad.length) throw new Error(bad.join('; '));
  } })),
  // Its page says the same at the top, beside Start.
  { name: 'Stopped by itself: its page says when and why', screen: 'app:mealie', mock: stoppedByItself(), run: async (page) => {
    await page.waitForSelector('.pill.bad:has-text("Stopped at 3:12 AM: it ran out of memory")', { timeout: 5000 });
  } },
  // On a phone that only looks, a stopped app says where to start it, on Status and on its page; one that may make
  // changes has Start, and no such words.
  { name: 'A stopped app on a phone that only looks: start it from the computer', screen: 'status', phone: ['companion'], run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Mealie")) .lookonly:visible:text-is("Start it from the computer")', { timeout: 5000 });
    if (await page.isVisible('#statusPart .cattile:has(.catname:text-is("Mealie")) .catbtn button')) throw new Error('a look-only phone shows Start');
    await page.click('#statusPart .cattile:has(.catname:text-is("Mealie")) .catname');
    await page.waitForSelector('.pagehead .stopnext:has-text("It was stopped outside the homelab") .lookonly:visible:has-text("Start it from the computer: this phone can only look.")', { timeout: 5000 });
    if (await page.isVisible('.pagehead .stopnext .change')) throw new Error('a look-only phone is told to press Start');
  } },
  { name: 'A stopped app on a phone that may make changes: Start', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Mealie")) .catbtn button:visible:text-is("Start")', { timeout: 5000 });
    if (await page.isVisible('#statusPart .cattile:has(.catname:text-is("Mealie")) .lookonly')) throw new Error('a phone that may change says to use the computer');
  } },
  ...[[], ['companion']].map((phone) => ({ name: `Status in a household's words${phone.length ? ', on the phone' : ''}`, screen: 'status', phone, mock: { protection }, run: async (page) => {
    await page.waitForSelector('#statusApps:has-text("running")', { timeout: 5000 });
    if (/stack|baseline/i.test(await page.locator('#statusApps').textContent())) throw new Error('the Apps card speaks of stacks');
    const words = ['stacks', 'baseline', 'Replaces a year', 'vpatch-', 'http-probing', '203.0.113.7'];
    const check = async (where) => { const said = await page.evaluate(() => document.body.innerText); for (const w of words) if (said.includes(w)) throw new Error(`${where} says "${w}"`); };
    await check('the overview');
    // Instead of subscriptions on Subscriptions, what CrowdSec caught on Analytics (the owner, Nov 25).
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#statusPart .subpage');
    await check('Subscriptions');
    await toStatusPart(page, 'analytics');
    await check('Analytics');
    if (await page.locator('nav button[data-screen="choose"]').count()) throw new Error('Choose apps is still in the sidebar');
  } })),
  // Finding 5: on the phone, an app's log wraps its lines: none runs out of its box.
  { name: "An app's log on the phone wraps its lines, 390px wide", screen: 'app:vikunja', phone: ['companion'], mock: pageMock, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const log = page.locator('#appLog .applog');
    await log.waitFor({ timeout: 5000 });
    const wide = await log.evaluate((e) => e.scrollWidth > e.clientWidth + 1);
    if (wide) throw new Error('a log line runs out of its box');
  } },
  // The phone's Backups: a copy's when, size, and how many are kept on one line under its name, not three lines with
  // the size alone at the far right.
  { name: "The phone's Backups: each copy on two lines", screen: 'backups', phone: ['companion'], run: async (page) => {
    const row = page.locator('tr.copy:has-text("Vaultwarden")');
    await row.waitFor({ timeout: 5000 });
    const tops = await row.evaluate((r) => ['td.name', 'td.when', 'td.size', 'td.kept'].map((q) => Math.round(r.querySelector(q).getBoundingClientRect().top)));
    if (!(tops[1] > tops[0] && tops[1] === tops[2] && tops[2] === tops[3])) throw new Error(`the lines' tops: ${tops.join(', ')}`);
    if (!(await row.innerText()).includes('7 kept')) throw new Error('how many are kept is hidden');
  } },
  // On an app's page, Stop for a while opens its times under it; the one picked stops the app until then.
  // Stop on an app's page asks for a second click, as a group's Stop does; it goes back to Stop when the focus leaves it.
  { name: 'Stop on an app’s page asks for a second click', screen: 'app:vikunja', mock: pageMock, run: async (page) => {
    const stop = page.locator('#app .pagehead .btngroup button:text-is("Stop")');
    await stop.click({ timeout: 5000 });
    await page.waitForSelector('#app .pagehead button.confirm:text-is("Click again to stop")', { timeout: 1000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction)) throw new Error('one click on Stop stopped the app');
    await page.keyboard.press('Tab');
    await page.waitForSelector('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 1000 });
    await stop.click();
    await page.click('#app .pagehead button:text-is("Click again to stop")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
  { name: 'Stop for a while on an app’s page', screen: 'app:vikunja', mock: pageMock, run: async (page) => {
    const btn = page.locator('.pagehead button:has-text("Stop for a while")');
    await btn.waitFor({ timeout: 5000 });
    await btn.click();
    await page.waitForSelector('.pagehead .menu [role=menuitem]:has-text("For an hour")', { timeout: 3000 });
    const missed = await page.$$eval('.pagehead .menu [role=menuitem]', (bs) => bs.filter((b) => { const r = b.getBoundingClientRect(); const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !at || !b.contains(at); }).map((b) => b.textContent.trim()));
    if (missed.length) throw new Error(`cut off: ${missed.join(', ')}`);
    if (await page.evaluate(() => window.__MOCK.calls.StopUntil)) throw new Error('opening the menu stopped the app');
    await page.keyboard.press('Escape');
    await page.waitForSelector('.pagehead .menu', { state: 'detached', timeout: 2000 });
    if (!(await btn.evaluate((b) => b === document.activeElement))) throw new Error('Escape did not put the focus back on the button');
    await btn.click();
    await page.locator('.pagehead .menu [role=menuitem]').last().click(); // 8 AM: this morning before 6, else tomorrow
    await page.waitForFunction(() => (window.__MOCK.stoppedUntil || []).length === 1, null, { timeout: 5000 });
    const [{ id, until }] = await page.evaluate(() => window.__MOCK.stoppedUntil);
    const t = new Date(until);
    if (id !== 'vikunja' || t.getHours() !== 8 || t.getMinutes() !== 0) throw new Error(`stopped ${id} until ${until}`);
    await page.waitForSelector('.pagehead .pill:has-text("Stopped until")', { timeout: 5000 });
    await page.waitForSelector('.pagehead button:text-is("Start")');
  } },
  // A right-click on an app's row opens its own menu where the pointer is: everything its page offers, each item whole on
  // screen. Copy address copies it and says so under the row; Stop asks for a second click; Escape closes it back on what had
  // the focus, and a press elsewhere (as WebKit's, which moves no focus) closes it too.
  { name: 'Right-click an app’s tile: its menu', screen: 'status', run: async (page) => {
    await findApp(page, '');
    // Tall enough for the whole menu under the pointer (Send to my phone › made it a row longer); a menu that would not
    // fit moves up, its own case.
    // Tall enough that the list's last row has room under it, below the Overview's three cards.
    await page.setViewportSize({ width: 1280, height: 2400 });
    const row = page.locator('#statusPart .cattile:has(.catname:text-is("Vikunja"))');
    await row.waitFor({ timeout: 5000 });
    await row.evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const box = await row.locator('.catline').boundingBox();
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
    const menu = page.locator('.rowmenu');
    await menu.waitFor({ timeout: 2000 });
    const labels = (await menu.locator('[role^=menuitem]').allTextContents()).map((t) => t.replace('✓', '').trim());
    const want = ['Open', 'Open on a phone', 'Copy address', 'Send to my phone ›', 'Restart', 'Stop', 'Stop for a while ›', 'Logs', 'Back up now', 'Tell me if it stops', 'Pin'];
    if (labels.join('|') !== want.join('|')) throw new Error(`items: ${labels.join(', ')}`);
    const m = await menu.boundingBox();
    if (Math.abs(m.x - (box.x + 20)) > 2 || Math.abs(m.y - (box.y + box.height / 2)) > 2) throw new Error(`the menu opened at ${m.x},${m.y}, not at the pointer`);
    const missed = await page.$$eval('.rowmenu [role^=menuitem]', (bs) => bs.filter((b) => { const r = b.getBoundingClientRect(); const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !at || !b.contains(at); }).map((b) => b.textContent.trim()));
    if (missed.length) throw new Error(`cut off: ${missed.join(', ')}`);
    if ((await menu.locator('[role=menuitemcheckbox]:has-text("Tell me if it stops")').getAttribute('aria-checked')) !== 'true') throw new Error('Tell me if it stops is not ticked for an app with alerts on');
    await menu.locator('[role=menuitem]:text-is("Stop")').click();
    await menu.locator('[role=menuitem]:has-text("Click again to stop Vikunja")').waitFor({ timeout: 1000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction)) throw new Error('one click on Stop stopped it');
    await page.keyboard.press('Escape');
    await menu.waitFor({ state: 'detached', timeout: 1000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction)) throw new Error('Escape stopped it');
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
    await menu.locator('[role=menuitem]:text-is("Copy address")').click();
    await row.locator('.catline:text-is("Address copied")').waitFor({ timeout: 2000 });
    const copied = await page.evaluate(() => window.__MOCK.clipboard);
    if (copied !== 'https://todo.example.com') throw new Error(`copied ${copied}`);
    if (await page.isVisible('#app.active')) throw new Error('a click in the menu opened the app’s page');
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
    await menu.waitFor({ timeout: 2000 });
    await page.locator('#tiles').dispatchEvent('mousedown', { detail: 1 });
    await menu.waitFor({ state: 'detached', timeout: 1000 });
  } },
  // Open, your way: ⇧-click (Shift-click) Open uses its address on this machine instead of the domain; a plain click
  // still opens the domain; its tooltip says so. (⌥-click on an address went with Home's list of every app, the owner,
  // Dec 4; the menu's Copy address copies it.)
  ...[['Mac', 'MacIntel', '⇧'], ['Windows', 'Win32', 'Shift-']].map(([sys, platform, shift]) => ({
    name: `Open, your way: ⇧-click opens it on this machine, ${sys}`, screen: 'status', mock: { platform, host: sys === 'Mac' ? host : { ...host, os: 'Windows 11', machine: 'this PC' } }, run: async (page) => {
      const row = await appTile(page, 'Vikunja');
      const local = await page.evaluate(() => window.__MOCK.status.apps.find((a) => a.id === 'vikunja').url);
      const open = row.locator('.catbtn button:text-is("Open")');
      if ((await open.getAttribute('title')) !== `Open Vikunja (${shift}click: on this machine, ${local.replace('http://', '')})`) throw new Error('Open says: ' + await open.getAttribute('title'));
      await open.click({ modifiers: ['Shift'] });
      if ((await page.evaluate(() => window.__MOCK.opened)) !== local) throw new Error('⇧-click opened ' + await page.evaluate(() => window.__MOCK.opened));
      await open.click();
      if ((await page.evaluate(() => window.__MOCK.opened)) !== 'https://todo.example.com') throw new Error('a click opened ' + await page.evaluate(() => window.__MOCK.opened));
      if (await page.isVisible('#app.active')) throw new Error('Open opened its page too');
    } })),
  // Send to my phone (the owner, Nov 12: pick a phone each time): a row's menu lists the phones its page can go to, a
  // member's only for their own apps, never a wall screen; one picked gets the app's own link, and the row says so.
  { name: "Status: an app's menu sends its page to a phone picked from the paired ones", screen: 'status', run: async (page) => {
    await findApp(page, '');
    const sendFrom = async (app) => {
      const row = page.locator(`#statusPart .cattile:has(.catname:text-is("${app}"))`);
      await row.waitFor({ timeout: 5000 });
      await row.scrollIntoViewIfNeeded();
      const box = await row.locator('.catline').boundingBox();
      await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
      await page.click('.rowmenu button:text-is("Send to my phone ›")', { timeout: 2000 });
      return (await page.locator('.rowmenu [role=menuitem]').allTextContents()).map((t) => t.trim());
    };
    let phones = await sendFrom('Immich');
    if (phones.join('|') !== "Sam's iPhone|The iPad|Anna's iPhone|‹ Back") throw new Error(`Immich goes to: ${phones}`);
    await page.click('.rowmenu button:text-is("The iPad")');
    const sent = await page.evaluate(() => window.__MOCK.sent?.at(-1));
    if (sent?.device !== 'p2' || sent.link !== 'homelab://app/immich-server' || sent.title !== 'Immich') throw new Error(`sent: ${JSON.stringify(sent)}`);
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Immich")) :text("Sent to The iPad")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    phones = await sendFrom('Vikunja');
    if (phones.includes("Anna's iPhone")) throw new Error(`Anna's phone is offered an app that isn't hers: ${phones}`);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
  } },
  // Open on the computer: a page a phone asked for, the window goes to it; anything but the app's own pages, nothing.
  { name: 'Open on the computer: the window goes to the page a phone asked for', screen: 'status', run: async (page) => {
    await page.evaluate(() => window.__emit('open:link', { link: 'homelab://finances/recurring', from: "Sam's iPhone" }));
    await page.waitForSelector('#finances.active', { timeout: 5000 });
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Recurring")', { timeout: 5000 });
    await page.evaluate(() => window.__emit('open:link', { link: 'homelab://app/vikunja', from: "Sam's iPhone" }));
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 5000 });
    await page.evaluate(() => window.__emit('open:link', { link: 'https://example.com', from: "Sam's iPhone" }));
    await page.waitForTimeout(300);
    if (!(await page.isVisible('#app.active h1:has-text("Vikunja")'))) throw new Error('a link that is not the app\'s own moved the window');
  } },
  // On the phone's page, a page the computer sent shows at the bottom with Open, which goes there.
  { name: 'The phone: a page sent from the computer shows with Open', screen: 'status', phone: ['companion', 'finances'], run: async (page) => {
    await page.evaluate(() => window.__emit('phone:open', { link: 'homelab://finances/recurring', title: 'Finances › Recurring' }));
    await page.waitForSelector('#undoNote .undonote:has-text("From the computer: Finances › Recurring")', { timeout: 5000 });
    await page.click('#undoNote button:text-is("Open")');
    await page.waitForSelector('#finances.active #finRoot .seg button[aria-checked="true"]:text-is("Recurring")', { timeout: 5000 });
    await page.evaluate(() => window.__emit('phone:open', { link: 'homelab://app/vikunja', title: 'Vikunja' }));
    await page.click('#undoNote button:text-is("Open")', { timeout: 5000 });
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 5000 });
    // Not one of the app's own pages: nothing shows.
    await page.evaluate(() => window.__emit('phone:open', { link: 'https://example.com', title: 'Somewhere' }));
    await page.waitForTimeout(300);
    if (await page.isVisible('#undoNote .undonote')) throw new Error('a link that is not the app\'s own showed');
  } },
  // Pin (a row's right-click): the owner, Dec 4, "it shouldn't show that entire bottom section there ... re-add the
  // functionality to show pinned on the sidebar": the overview lists its categories only, a pinned app in its own; the
  // sidebar has Pinned, under Backups, whose page holds the pinned apps in the order pinned. Ticked in the menu while pinned.
  { name: 'Pin an app: it shows on the sidebar\'s Pinned, not under the overview', screen: 'status', run: async (page) => {
    const menuFor = async (name) => {
      const row = await appTile(page, name);
      const box = await row.locator('.catline').boundingBox();
      await page.mouse.click(box.x + 20, box.y + box.height / 2, { button: 'right' });
      return page.locator('.rowmenu [role=menuitemcheckbox]:has-text("Pin")');
    };
    await page.waitForSelector(homeRows, { timeout: 8000 });
    if (await page.locator('#statusSide button[data-key="pinned"]').count()) throw new Error('Pinned is on the sidebar with nothing pinned');
    await (await menuFor('Vikunja')).click({ timeout: 2000 });
    await page.locator('#statusSide button[data-key="pinned"]').waitFor({ timeout: 3000 });
    await (await menuFor('Immich')).click({ timeout: 2000 });
    await page.waitForFunction(() => window.__MOCK.status.pinned?.join() === 'vikunja,immich-server', null, { timeout: 3000 });
    // The overview: its categories alone, no Pinned among them, at every width (the owner, Dec 4).
    await toStatusPart(page, 'overview');
    for (const [w, h] of [[1280, 800], [1024, 720], [860, 800]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForTimeout(200);
      if (await page.locator('#statusPanelCard .ovrow[data-key="pinned"], #statusPanelCard .ovrow:has-text("Pinned")').count()) throw new Error(`Pinned on the overview at ${w}`);
      if (await page.locator('#status table.grouped').count()) throw new Error(`a list under the categories at ${w}`);
    }
    // The sidebar: Pinned right under Backups, with its count; its page, the pinned apps in the order pinned.
    const keys = await page.$$eval('#statusSide button[data-key]', (bs) => bs.map((b) => b.dataset.key));
    if (keys[keys.indexOf('backups') + 1] !== 'pinned') throw new Error('the sidebar: ' + keys.join(', '));
    await page.click('#statusSide button[data-key="pinned"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Pinned")', { timeout: 5000 });
    const tiles = await page.$$eval('#statusPart .cattile:not(.toadd) .catname', (n) => n.map((x) => x.textContent));
    if (tiles.join() !== 'Vikunja,Immich') throw new Error('Pinned\'s page: ' + tiles.join(', '));
    // Ticked while pinned; unpinned, it leaves the page.
    const item = await menuFor('Vikunja');
    if ((await item.getAttribute('aria-checked')) !== 'true') throw new Error('Pin is not ticked for a pinned app');
    await item.click();
    await page.waitForFunction(() => window.__MOCK.status.pinned?.join() === 'immich-server', null, { timeout: 3000 });
    const sets = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(sets) !== JSON.stringify([['vikunja', 'pinned', true], ['immich-server', 'pinned', true], ['vikunja', 'pinned', false]])) throw new Error('set: ' + JSON.stringify(sets));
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
  // The command palette: ⌘K (Ctrl+K) on any screen opens a field over it; an app's name lists its Open, page, Restart,
  // Stop, and Logs, the arrows pick, Return runs, a name nothing has says so, and Escape closes it with the focus back
  // where it was. Its field is a combobox whose active option follows the arrows (VoiceOver reads it).
  // The owner, Nov 29: every app's logo crisp and local. ⌘K's rows for an app show its logo, drawn from a picture at
  // least twice its size (sharp on a Retina screen) and from this computer; the screens' rows keep the same left edge.
  { name: 'Command palette: an app’s rows show its logo, sharp and local', screen: 'backups', run: async (page) => {
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    await page.waitForSelector('#recoveryKit', { timeout: 5000 });
    await page.keyboard.press(mac ? 'Meta+k' : 'Control+k');
    await page.waitForSelector('.palette .palfield', { timeout: 3000 });
    await page.keyboard.type('vault');
    await page.waitForFunction(() => [...document.querySelectorAll('.palette [role=option] .brandicon img')].some((i) => i.complete && i.naturalWidth > 0), null, { timeout: 5000 });
    const marks = await page.$$eval('.palette [role=option] .brandicon', (bs) => bs.map((b) => {
      const img = b.querySelector('img'), box = b.getBoundingClientRect();
      return { src: img?.getAttribute('src') || '', natural: img?.naturalWidth || 0, shown: Math.round(box.width) };
    }));
    if (!marks.length) throw new Error('no logo beside the app');
    for (const x of marks) {
      if (/^https?:/.test(x.src)) throw new Error('a logo fetched from ' + x.src);
      if (x.natural < x.shown * 2) throw new Error(`a ${x.natural}px picture drawn ${x.shown}px wide: blurry on a Retina screen`);
    }
    await page.keyboard.press('Control+a');
    await page.keyboard.press('Backspace');
    const lefts = await page.$$eval('.palette [role=option] .pallabel', (ls) => [...new Set(ls.map((l) => Math.round(l.getBoundingClientRect().left)))]);
    if (lefts.length !== 1) throw new Error('the rows start at different places: ' + lefts.join(', '));
    await page.keyboard.press('Escape');
  } },
  { name: 'Command palette: ⌘K, an app’s name, the arrows, and Escape', screen: 'backups', run: async (page) => {
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    const palette = () => page.keyboard.press(mac ? 'Meta+k' : 'Control+k');
    const options = () => page.$$eval('.palette [role=option]', (os) => os.map((o) => o.querySelector('.pallabel').textContent));
    const picked = () => page.evaluate(() => {
      const f = document.querySelector('.palette .palfield'), on = document.querySelectorAll('.palette [role=option][aria-selected=true]');
      return on.length === 1 && f.getAttribute('aria-activedescendant') === on[0].id ? on[0].querySelector('.pallabel').textContent : `${on.length} picked, the field says ${f.getAttribute('aria-activedescendant')}`;
    });
    await page.waitForSelector('#recoveryKit', { timeout: 5000 });
    await page.focus('#recoveryKit');
    await palette();
    await page.waitForSelector('.palette .palfield', { timeout: 3000 });
    if (!(await page.evaluate(() => document.activeElement?.matches('.palette .palfield')))) throw new Error('the field does not have the focus');
    if (!(await options()).includes('Back up now')) throw new Error('with nothing typed it offers: ' + (await options()).join(', '));
    await page.keyboard.type('navid');
    const nav = await options();
    for (const want of ['Open Navidrome', 'Navidrome’s page', 'Restart Navidrome', 'Stop Navidrome', 'Navidrome’s logs']) if (!nav.includes(want)) throw new Error(`"navid" offers no ${want}: ${nav.join(', ')}`);
    if (nav.some((o) => !/Navidrome/.test(o))) throw new Error('"navid" offers others too: ' + nav.join(', '));
    if (nav[0] !== 'Open Navidrome') throw new Error('Open is not first: ' + nav.join(', '));
    if ((await picked()) !== nav[0]) throw new Error('the first is not picked: ' + (await picked()));
    await page.keyboard.press('ArrowDown');
    if ((await picked()) !== nav[1]) throw new Error('Down did not pick the second: ' + (await picked()));
    await page.keyboard.press('ArrowUp');
    await page.keyboard.press('ArrowUp');
    if ((await picked()) !== nav[nav.length - 1]) throw new Error('Up from the first did not go round to the last: ' + (await picked()));
    // A name nothing has: said, with nothing to pick.
    await page.fill('.palette .palfield', 'zzzz');
    await page.waitForSelector('.palette .palfoot:text-is("Nothing has “zzzz”")', { timeout: 3000 });
    if ((await options()).length) throw new Error('zzzz offers something');
    await page.keyboard.press('Enter');
    // Escape: closed, the focus where it was.
    await page.keyboard.press('Escape');
    if (await page.$('.palette')) throw new Error('Escape did not close it');
    await page.waitForFunction(() => document.activeElement?.id === 'recoveryKit', null, { timeout: 2000 })
      .catch(async () => { throw new Error('the focus went to ' + (await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80)))); });
    // Return runs the picked one: an app's page, from another screen.
    await palette();
    await page.keyboard.type('vikunja page');
    if ((await picked()) !== 'Vikunja’s page') throw new Error('"vikunja page" picks ' + (await picked()));
    await page.keyboard.press('Enter');
    await page.waitForSelector('#app.active h1:text-is("Vikunja")', { timeout: 5000 });
    if (await page.$('.palette')) throw new Error('it stayed open after Return');
  } },
  // Stop from the palette asks for a second press, as the row's menu does (Return again, or a click again); "stop media"
  // finds the group's Stop first, which stops each of its apps and offers Undo.
  { name: 'Command palette: Stop asks twice, and stop media stops the group', screen: 'status', mock: { usage }, run: async (page) => {
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    const palette = () => page.keyboard.press(mac ? 'Meta+k' : 'Control+k');
    const calls = () => page.evaluate(() => window.__MOCK.calls.AppAction || 0);
    await page.waitForSelector(homeRows, { timeout: 8000 });
    await palette();
    await page.waitForSelector('.palette .palfield', { timeout: 3000 });
    await page.keyboard.type('stop media');
    const first = await page.textContent('.palette [role=option][aria-selected=true] .pallabel');
    const n = Number(first.match(/^Stop the (\d+) Media apps$/)?.[1]);
    if (!n) throw new Error('"stop media" picks ' + first);
    await page.keyboard.press('Enter');
    await page.waitForSelector(`.palette [role=option].danger .pallabel:text-is("Press Return again to stop the ${n} Media apps")`, { timeout: 2000 });
    if (await calls()) throw new Error('one Return stopped them');
    await page.keyboard.press('Enter');
    if (await page.$('.palette')) throw new Error('it stayed open');
    await page.waitForFunction((k) => (window.__MOCK.calls.AppAction || 0) >= k, n, { timeout: 8000 });
    await page.waitForSelector(`.undonote .undowords:text-is("Stopped ${n} Media apps")`, { timeout: 8000 });
    // One app, by clicks: the first click asks, the second stops it.
    await palette();
    await page.waitForSelector('.palette .palfield', { timeout: 3000 });
    await page.keyboard.type('stop vikunja');
    const stop = page.locator('.palette [role=option]', { hasText: 'Stop Vikunja' });
    await stop.click();
    await page.waitForSelector('.palette [role=option].danger .pallabel:text-is("Click again to stop Vikunja")', { timeout: 2000 });
    if ((await calls()) !== n) throw new Error('one click stopped Vikunja');
    await stop.click();
    await page.waitForFunction((k) => window.__MOCK.calls.AppAction === k + 1, n, { timeout: 5000 });
  } },
  // The commands used now and then: Back up now starts the backup on Backups, Update all shows its list first (nothing
  // applied), ⌘K does nothing while that sheet is open, and a press outside closes the palette.
  { name: 'Command palette: back up now, update all, and a press outside', screen: 'status', run: async (page) => {
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    const palette = async () => { await page.keyboard.press(mac ? 'Meta+k' : 'Control+k'); await page.waitForSelector('.palette .palfield', { timeout: 3000 }); };
    await page.waitForSelector(homeRows, { timeout: 8000 });
    // A press outside it closes it, as WebKit sends one (no focus moves).
    await palette();
    await page.dispatchEvent('#status h1', 'mousedown', { detail: 1 });
    if (await page.$('.palette')) throw new Error('a press outside did not close it');
    await palette();
    await page.keyboard.type('back up now');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#backups.active #backupPanel:not([hidden])', { timeout: 5000 });
    if (!/Backing up|Backup done/.test(await page.textContent('#backupTitle'))) throw new Error('the backup did not start: ' + (await page.textContent('#backupTitle')));
    await palette();
    await page.keyboard.type('update all');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:text-is("Update all apps now")', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:text-is("Update them")', { timeout: 5000 });
    // Its list, once: nothing applied until Update them.
    const ran = (await page.evaluate(() => window.__MOCK.homelabRan || [])).filter((r) => r !== 'backup');
    if (ran.join() !== 'update-all') throw new Error('ran: ' + ran.join());
    // A sheet owns the window: ⌘K leaves it be.
    await page.keyboard.press(mac ? 'Meta+k' : 'Control+k');
    await page.waitForTimeout(200);
    if (await page.$('.palette')) throw new Error('it opened over a sheet');
  } },
  { name: 'Status: Start runs quietly, a download said on the row, and Details after a failure', screen: 'status', mock: { statusOpen: 'all', actionDelay: 700,
    actionLog: { ...actionLog, start: [' %s Pulling', ' 4f4fb700ef54 Downloading [=====>     ]  12.5MB/50MB', ' Container %s  Starting', ' Container %s  Started'] } }, run: async (page) => {
    await findApp(page, '');
    const row = '#statusPart .cattile:has(.catname:text-is("Mealie"))';
    await page.click(`${row} button:text-is("Start")`, { timeout: 5000 });
    await page.waitForSelector(`${row} .catline:has-text("Downloading the app…")`, { timeout: 3000 })
      .catch(async () => { throw new Error('the tile says ' + (await page.textContent(`${row} .catline`))); });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for Start');
    await page.waitForSelector(`${row} .dot.ok`, { timeout: 8000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened after Start');
    await page.evaluate(() => { window.__MOCK.actionError = 'port 9925 is taken by another program'; window.__MOCK.actionDelay = 0; });
    await page.click(`${row} button:text-is("Restart")`).catch(async () => {
      await page.click(`${row}`, { button: 'right' });
      await page.click('.rowmenu [role=menuitem]:text-is("Restart")');
    });
    // A failure: the tile says so in red; its page says why, with Details for what Docker said.
    await page.waitForSelector(`${row} .catline.bad:has-text("Could not restart")`, { timeout: 5000 });
    await page.click(`${row} .catname`);
    await page.waitForSelector('#app .rowerr:has-text("Could not restart: port 9925 is taken by another program")', { timeout: 5000 });
    await page.click('#app .rowerr button:text-is("Details")');
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:text-is("Mealie: what happened")', { timeout: 3000 });
    if (!(await page.textContent('#cliLog')).includes('$ homelab restart mealie')) throw new Error('Details: ' + (await page.textContent('#cliLog')));
  } },
  // ⌘Z (Ctrl+Z) undoes too while the note shows, as Undo does; the note goes by itself after 10 seconds, but not while the
  // pointer is on it.
  { name: 'Undo: ⌘Z after a Stop, and the note’s 10 seconds', screen: 'app:vikunja', run: async (page) => {
    await page.click('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 5000 });
    await page.click('#app .pagehead button:text-is("Click again to stop")');
    await page.waitForSelector('.undonote .undowords:text-is("Stopped Vikunja")', { timeout: 5000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Stop: it runs on the row now');
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    await page.keyboard.press(mac ? 'Meta+z' : 'Control+z');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 2, null, { timeout: 5000 });
    if (await page.isVisible('.undonote')) throw new Error('the note stayed after ⌘Z');
    await page.waitForSelector('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 5000 });
    await page.click('#app .pagehead .btngroup button:text-is("Stop")');
    await page.click('#app .pagehead button:text-is("Click again to stop")');
    const note = page.locator('.undonote');
    await note.waitFor({ timeout: 5000 });
    await note.hover();
    await page.waitForTimeout(10600);
    if (!(await note.isVisible())) throw new Error('the note went while the pointer was on it');
    await page.mouse.move(5, 5);
    await note.waitFor({ state: 'detached', timeout: 11000 });
  } },
  { name: 'Waiting for a drive', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '', waitingFor: '/Volumes/Hobbies' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#statusNote:has-text("Plug in Hobbies")', { timeout: 5000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Waiting for the Hobbies drive")', { timeout: 5000 });
  } },
  { name: 'A running app that does not answer needs a look', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, notAnswering: 'HTTP 502' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#statusApps .antline:has-text("Vikunja"):has-text("not answering")', { timeout: 5000 });
    await page.waitForSelector('#fixIt:not([hidden])');
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:has-text("Not answering: HTTP 502")', { timeout: 5000 });
  } },
  { name: 'Status follows the engine', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .dot.ok', { timeout: 5000 });
    await page.evaluate(() => {
      const M = window.__MOCK;
      M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) };
      window.__emit('status:changed', { apps: ['navidrome'] });
    });
    // Well before the minute's poll.
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Stopped")', { timeout: 2000 });
  } },
  // Status read aloud: a screen reader hears each row's change as it is drawn, through one polite live region: a
  // Restart's step and its end, and apps that go down together in one line. Nothing on the first draw, nor while
  // another screen is shown.
  { name: 'Status read aloud: a row’s change, a job’s step, and two apps at once', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .dot.ok', { timeout: 5000 });
    await page.evaluate(() => {
      window.__said = [];
      const el = document.getElementById('statusAloud');
      new MutationObserver(() => { if (el.textContent) window.__said.push(el.textContent); }).observe(el, { childList: true, characterData: true, subtree: true });
    });
    const said = () => page.evaluate(() => window.__said);
    if ((await page.getAttribute('#statusAloud', 'role')) !== 'status') throw new Error('the region is not a status');
    await page.waitForTimeout(400);
    if ((await said()).length) throw new Error(`said on the first draw: ${await said()}`);
    // A Restart: its step as it starts, and the state it ends in.
    await page.evaluate(() => { window.__MOCK.actionDelay = 900; });
    await page.click('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catmore');
    await page.click('.rowmenu button:text-is("Restart")');
    await page.waitForFunction(() => window.__said.includes('Vikunja: Restarting…'), null, { timeout: 3000 })
      .catch(async () => { throw new Error(`no "Vikunja: Restarting…" in ${JSON.stringify(await said())}`); });
    await page.waitForFunction(() => window.__said.at(-1) === 'Vikunja: Running', null, { timeout: 5000 })
      .catch(async () => { throw new Error(`the end not said: ${JSON.stringify(await said())}`); });
    // Two apps down at once: one line.
    await page.evaluate(() => {
      const M = window.__MOCK;
      M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'vikunja' || a.id === 'navidrome' ? { ...a, health: 'unhealthy' } : a)) };
      window.__emit('status:changed', { apps: ['vikunja', 'navidrome'], status: M.status });
    });
    await page.waitForFunction(() => /^(Vikunja and Navidrome|Navidrome and Vikunja): Unhealthy$/.test(window.__said.at(-1) || ''), null, { timeout: 3000 })
      .catch(async () => { throw new Error(`two apps not said together: ${JSON.stringify(await said())}`); });
    // On another screen, Status's changes are not read out.
    const n = (await said()).length;
    await page.click('nav button[data-screen="settings"]');
    await page.evaluate(() => {
      const M = window.__MOCK;
      M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) };
      window.__emit('status:changed', { apps: ['navidrome'], status: M.status });
    });
    await page.waitForTimeout(600);
    if ((await said()).length !== n) throw new Error(`said on Backups: ${JSON.stringify((await said()).slice(n))}`);
  } },
  { name: "The agent's change carries Status: drawn on any screen, nothing asked", screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .dot.ok', { timeout: 5000 });
    await page.click('nav button[data-screen="settings"]');
    const before = await backendCalls(page);
    await page.evaluate(() => {
      const M = window.__MOCK;
      const st = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) };
      window.__emit('status:changed', { apps: ['navidrome'], status: st });
    });
    await page.click('nav button[data-screen="status"]');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Stopped")', { timeout: 2000 });
    const asked = diffCalls(before, await backendCalls(page)).filter((c) => c.startsWith('StatusBoard '));
    if (asked.length) throw new Error(`Status was asked again: ${asked}`);
  } },
  // One request when Status opens: what it shows comes with it, each part drawn as it is read.
  { name: 'Status opens in one request', screen: 'status',
    mock: { status: { ...status, checking: true }, answers: { vikunja: 'HTTP 502' }, cardDelay: { week: 1500 } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
      // The pages' answers came in the same request: an app's tile on All apps says it, with nothing read again.
      await findApp(page, '');
      await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:has-text("Not answering: HTTP 502")', { state: 'attached', timeout: 2000 });
      const reads = ['Status', 'StatusBoard', 'Watchdog', 'LastCrash', 'SavingsHistory', 'Alerts', 'Storage', 'Usage', 'Weekly', 'Protection', 'Answers'];
      const asked = Object.entries(await backendCalls(page)).filter(([k]) => reads.includes(k)).map(([k, n]) => `${k} ×${n}`);
      if (asked.join(', ') !== 'StatusBoard ×1') throw new Error('Status asked: ' + asked.join(', '));
    } },
  { name: 'A live change keeps the focus where it was', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.focus('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catbtn button');
    await page.evaluate(() => {
      const M = window.__MOCK;
      M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) };
      window.__emit('status:changed', { apps: ['navidrome'] });
    });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Stopped")', { timeout: 2000 });
    const kept = await page.evaluate(() => !!document.activeElement?.closest('.catbtn') && !!document.activeElement.closest('.cattile')?.textContent.includes('Vikunja'));
    if (!kept) throw new Error('the focus was lost: ' + await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80)));
  } },
  { name: 'Going back to a screen draws what was read', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    for (const screen of ['backups', 'setup', 'settings', 'status']) {
      await pickScreen(page, screen);
      await page.waitForTimeout(400);
    }
    await page.waitForSelector('#settingsNav .pagebtn', { state: 'attached', timeout: 5000 });
    const before = await backendCalls(page);
    for (const screen of ['backups', 'setup', 'settings', 'status', 'setup', 'status']) await pickScreen(page, screen);
    await page.waitForTimeout(300);
    await page.waitForSelector(homeRows, { timeout: 2000 });
    const asked = diffCalls(before, await backendCalls(page));
    if (asked.length) throw new Error('going back asked the backend: ' + asked.join(', '));
  } },
  { name: "The engine's change reads Status on Status, and marks it on another screen", screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await findApp(page, '');
    await page.waitForTimeout(300);
    const reads = () => page.evaluate(() => window.__MOCK.calls.StatusBoard || 0);
    let n = await reads();
    await page.evaluate(() => { window.__MOCK.status.apps = window.__MOCK.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'stopped', health: '' } : a)); window.__emit('status:changed'); });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:has-text("Stopped")', { timeout: 3000 });
    if (await reads() !== n + 1) throw new Error(`Status read ${await reads() - n} times for one change`);
    await page.click('nav button[data-screen="settings"]');
    await page.waitForTimeout(300);
    n = await reads();
    await page.evaluate(() => window.__emit('status:changed'));
    await page.waitForTimeout(300);
    if (await reads() !== n) throw new Error('Status was read while Backups showed');
    await page.click('nav button[data-screen="status"]');
    await page.waitForFunction((was) => window.__MOCK.calls.StatusBoard > was, n, { timeout: 3000 });
  } },
  // The window opens on the agent's last reading, marked with its age,
  // while a slow engine reads a fresh one; then the fresh one replaces it.
  { name: 'Status draws the last reading at once, then the fresh one', screen: 'status',
    mock: { statusDelay: 3000, lastStatus: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
      await page.waitForSelector('#statusAge:not([hidden]):has-text("As it was a few seconds ago; checking now")', { timeout: 1500 });
      await findApp(page, '');
      await page.waitForSelector('#status.active #statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:has-text("Stopped")', { timeout: 1000 });
      if (await page.evaluate(() => window.__MOCK.statusAnswered)) throw new Error('the engine answered before the check: not slow enough');
      await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .dot.ok', { timeout: 5000 });
      await page.waitForSelector('#statusAge', { state: 'hidden', timeout: 1000 });
      if (await page.evaluate(() => window.__MOCK.calls.StatusBoard) !== 1) throw new Error(`Status read ${await page.evaluate(() => window.__MOCK.calls.StatusBoard)} times`);
    } },
  { name: 'With no last reading, Status waits for the engine', screen: 'status', mock: { statusDelay: 1500 }, run: async (page) => {
    await findApp(page, '');
    if (await page.isVisible('#statusAge')) throw new Error('an age with nothing kept');
    await page.waitForSelector('#status.active #statusPart .cattile:has(.catname:text-is("Vikunja")) .dot.ok', { timeout: 4000 });
    if (await page.isVisible('#statusAge')) throw new Error('an age on a fresh reading');
  } },
  { name: 'The plan in a few lines, asking for what an app needs', screen: 'status', run: async (page) => {
    await pick(page, 'qbittorrent');
    await page.waitForSelector('#plan li:has-text("Gluetun"):has-text("fill in ProtonVPN WireGuard key below")', { timeout: 5000 });
    await page.waitForSelector('#inputs .fieldName:has-text("ProtonVPN WireGuard key")');
    // A setting a picked app waits for is never called optional (usability task 3, item 19), and says where it's made.
    const help = await page.textContent('#inputs .help');
    if (/optional/i.test(help) || !/Needed/.test(help) || !/account\.protonvpn\.com/.test(help)) throw new Error(`the key's help: ${help}`);
    await page.fill('#inputs input', 'wg-key-test');
    await page.waitForSelector('#plan .planLead:has-text("Installs 1 app")', { timeout: 5000 });
    await closeSheet(page);
    if (await page.locator('#statusPart .cattile.set[data-set^="stack:"]').count()) throw new Error("a stack's own preset is a set");
  } },
  // Arr item 2: the VPN key's field walks through where to find it, step by step, and says first that it
  // needs a paid Proton plan; a button opens Proton's page for it.
  { name: 'The VPN key: a paid plan first, the steps, and Proton’s page a click away', screen: 'status', run: async (page) => {
    await pick(page, 'qbittorrent');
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
  // Arr item 7: one plain question instead of quality profiles. Picking Sonarr asks "What do you mostly watch on?", with
  // Save space chosen at first (the owner's answer, Nov 21) and its size said; another answer is a click, and no code shows.
  { name: 'Choosing Sonarr asks what you mostly watch on, Save space first', screen: 'status', run: async (page) => {
    await pick(page, 'sonarr');
    const q = page.locator('#inputs .question');
    await q.waitFor({ timeout: 5000 });
    if (!/What do you mostly watch on\?/.test(await q.textContent())) throw new Error('no question');
    const pressed = async () => (await q.locator('button[aria-pressed="true"]').allTextContents()).join();
    if (await pressed() !== 'Save space' || !/2–4 GB a film/.test(await q.locator('.help').textContent())) throw new Error(`at first: ${await pressed()}`);
    await q.locator('button:has-text("A 4K TV")').click();
    await page.waitForFunction(() => document.querySelector('#inputs .question button[aria-pressed="true"]')?.textContent === 'A 4K TV', null, { timeout: 3000 });
    if (!/15–25 GB/.test(await q.locator('.help').textContent())) throw new Error('the 4K answer says no size');
    if (/MEDIA_QUALITY|save-space/.test(await q.textContent())) throw new Error('the question shows its code');
  } },
  // Usability task 3, item 21, now on a category's tiles: Tab from a tile's ⋯ reaches its own button (Open, Start).
  { name: 'A category’s tiles: Tab reaches each app’s ⋯ and its button', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    const tiles = page.locator('#statusPart .cattile:not(.toadd):has(.catmore):has(.catbtn button)');
    const n = await tiles.count();
    if (!n) throw new Error('no tile with a button to try');
    for (let i = 0; i < n; i++) {
      const tile = tiles.nth(i);
      await tile.locator('.catmore').focus();
      await page.keyboard.press('Tab');
      if (!(await tile.locator('.catbtn').evaluate((l) => l.contains(document.activeElement)))) throw new Error(`Tab went past ${await tile.locator('.catname').textContent()}'s button`);
    }
  } },
  // Usability task 5, item 23: Backups in plain words: a copy days old says how old, not "Stale"; the restore test
  // says what it checked, not "sampled"; the engine's page is Browse the backups, not Open Duplicati.
  { name: 'Backups in plain words: out of date by how old, files checked, Browse the backups', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    const text = await page.$eval('#backups', (e) => e.innerText);
    const bad = text.match(/\bStale\b|sampled|Open Duplicati/i);
    if (bad) throw new Error(`Backups says "${bad[0]}"`);
    if (!/Mealie\s+Stopped/.test(text)) throw new Error('the skipped copy doesn’t say why');
    if (/files checked|Encrypted before it leaves|Out of date:/.test(text)) throw new Error('Backups explains itself in sentences');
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
    await page.waitForSelector('#started li', { timeout: 10000 });
    const done = await page.textContent('#started');
    if (!/Gluetun/.test(done)) throw new Error(`Done leaves out the tunnel: ${done}`);
  } },
  // Usability task 3, item 18: picking Frigate, the plan says where its recordings go and the room there; once it's
  // installed, Done says what to do next (add a camera).
  { name: 'Installing: Frigate’s plan says where recordings go, and Done what to do next', screen: 'status', run: async (page) => {
    await pick(page, 'frigate');
    await page.waitForSelector('#plan :text("Frigate’s recordings go to"), #plan :text("Frigate\'s recordings go to")', { timeout: 5000 });
    const plan = await page.textContent('#plan');
    if (!/recordings go to \/Volumes\/Media\/frigate, on a drive with 1\.6 TB free/.test(plan) || !/Settings › Frigate picks another folder/.test(plan)) throw new Error(`the plan: ${plan}`);
    await page.click('#installBtn');
    await page.waitForSelector('#started li:has-text("Frigate")', { timeout: 10000 });
    if (!/Next: add your camera/.test(await page.textContent('#started'))) throw new Error(`Done says nothing to do next: ${await page.textContent('#started')}`);
  } },
  // Big text in the smallest window: the sidebar is a rail of icons, each still named, and no badge on it (the owner, Nov 28: no badges in the sidebar).
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }], ['GNOME', { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine', desktop: 'gnome' } }]]
    .map(([sys, m]) => ({ name: `The sidebar becomes icons when the text is big for the window, ${sys}`, screen: 'status', mock: m, run: async (page) => {
      await page.setViewportSize({ width: 860, height: 560 });
      await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() !== '', null, { timeout: 5000 });
      const nav = async () => page.evaluate(() => {
        const n = document.querySelector('nav'), b = document.querySelector('nav button[data-screen="status"]'), label = b.querySelector('span:not(.count)'), count = b.querySelector('.count');
        const r = b.getBoundingClientRect(), c = count.getBoundingClientRect(), z = parseFloat(getComputedStyle(document.documentElement).zoom) || 1;
        return { width: n.getBoundingClientRect().width / z, label: label.getBoundingClientRect().width, badge: c.width > 0, cut: n.scrollHeight > n.clientHeight + 1 && getComputedStyle(n).overflowY === 'hidden' };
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
        if (rail.badge) throw new Error(`at text size ${zoom} Home has a badge in the sidebar`);
        if (rail.cut) throw new Error(`at text size ${zoom} the sidebar is cut off at the bottom`);
        if (await page.getByRole('button', { name: /^Home/ }).count() !== 1) throw new Error('the Home button lost its name');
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
        for (const e of document.querySelectorAll('#app h1, #app .remove button')) if (e.getBoundingClientRect().right > screen.right + 1) out.push(`${e.textContent.trim().slice(0, 30)} sticks out`);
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
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    const out = await page.evaluate(() => {
      const r = document.getElementById('cliPanel').getBoundingClientRect(), b = [...document.querySelectorAll('#cliActions button')].find((e) => /Update them/.test(e.textContent)).getBoundingClientRect();
      return [r.left < -1 || r.right > innerWidth + 1 || r.top < -1 || r.bottom > innerHeight + 1 ? `the sheet is ${Math.round(r.left)},${Math.round(r.top)} to ${Math.round(r.right)},${Math.round(r.bottom)} in a ${innerWidth}×${innerHeight} window` : '',
        b.left < 0 || b.right > innerWidth ? 'Update them is out of the window' : ''].filter(Boolean);
    });
    if (out.length) throw new Error(out.join('; '));
  } })),
  { name: "Keyboard: Status's More… menu opens, moves with the arrows, and closes when the focus leaves it", screen: 'status', run: async (page) => {
    const state = () => page.evaluate(() => `${document.getElementById('statusMenu').hidden ? 'closed' : 'open'} ${(document.activeElement.textContent || '').trim()}`);
    const expect = async (step, want) => { await page.waitForTimeout(120); const got = await state(); if (got !== want) throw new Error(`${step}: ${got}, not ${want}`); };
    await page.focus('#statusMore');
    await page.keyboard.press('Enter'); await expect('Enter on More…', 'open Connect apps');
    await page.keyboard.press('ArrowDown'); await expect('Down', 'open Clean up old containers');
    // Pause updates, beside Update apps, is the menu's last item since Nov 29.
    await page.keyboard.press('ArrowDown'); await expect('Down again', 'open Pause updates');
    await page.keyboard.press('ArrowDown'); await expect('Down from the last item', 'open Connect apps');
    await page.keyboard.press('ArrowUp'); await expect('Up from the first item', 'open Pause updates');
    await page.keyboard.press('Escape'); await expect('Escape', 'closed More…');
    await page.keyboard.press('ArrowDown'); await expect('Down on More…', 'open Connect apps');
    for (let i = 0; i < 4 && await page.evaluate(() => !!document.activeElement.closest('.menuwrap')); i++) await page.keyboard.press('Tab');
    await page.waitForTimeout(120);
    if (!(await page.$eval('#statusMenu', (m) => m.hidden))) throw new Error('the menu stays open after the focus left it');
  } },
  { name: 'A long command can be hidden: it carries on, its bar in the sidebar, and comes back from there', screen: 'status', mock: { homelabDelay: 2500, jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update them")', { timeout: 5000 });
    // Running, the sheet offers Hide, and Escape presses it.
    await page.waitForSelector('#cliActions button:text-is("Hide")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    if (await page.evaluate(() => document.documentElement.classList.contains('sheet-open'))) throw new Error('the screen stayed dimmed');
    await page.waitForSelector('#bgJob .bgjob.running .bgtitle:text-is("Update all apps now")', { timeout: 3000 });
    // Another command waits for it, saying so, and leaves its sheet be.
    await page.click('#updateAll');
    await page.waitForSelector('#error:not([hidden]):has-text("Wait for “Update all apps now” to finish")', { timeout: 3000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a second command took the sheet');
    // The rest of the app is there to use meanwhile.
    await toBackups(page);
    // A job of another screen waits its turn, saying so, and the chip says what is next.
    await page.click('#backupNow');
    await page.waitForSelector('#backupPanel:not([hidden]) #backupTitle:has-text("Waiting for “Update all apps now” to finish, then: Backing up…")', { timeout: 3000 });
    await page.waitForSelector('#bgJob .bgnext:text-is("Then: Backing up")', { timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('backup')) throw new Error('the backup ran beside the command');
    // Done: the chip says so, and brings back the sheet, which says how it went.
    await page.waitForSelector('#bgJob .bgjob.done .bgstep:text-is("Done")', { timeout: 10000 });
    // Then the backup runs, in its turn.
    await page.waitForSelector('#backupTitle:text-is("Backup done")', { timeout: 10000 });
    await page.click('#bgJob .bgopen');
    await page.waitForSelector('#cliPanel:not([hidden]) #cliActions button:text-is("Close")', { timeout: 3000 });
    if (await page.$('#bgJob .bgjob')) throw new Error('the chip stayed with its sheet open');
    const ran = await page.evaluate(() => window.__MOCK.homelabRan || []);
    if (ran.join() !== 'update-all,update-all,backup') throw new Error('ran, in order: ' + ran.join());
  } },
  { name: 'An app’s Restart waits its turn behind a running command, saying so, and the other rows stay usable', screen: 'status', mock: { homelabDelay: 2500, jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.click('#cliActions button:text-is("Hide")', { timeout: 5000 });
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    await findApp(page, '');
    const row = (name) => page.locator(`#statusPart .cattile:has(.catname:text-is("${name}"))`).first();
    // Every row's buttons are there to press while it runs.
    if (await row('Vaultwarden').locator('button:has-text("Open")').isDisabled()) throw new Error('the rows are held while the command runs');
    await row('Vaultwarden').click({ button: 'right' });
    await page.click('.rowmenu [role=menuitem]:has-text("Restart")', { timeout: 3000 });
    await row('Vaultwarden').locator('text=Waiting for “Update all apps now” to finish').waitFor({ timeout: 3000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction || 0)) throw new Error('the restart ran beside the command');
    // Then it runs, in its turn.
    await page.waitForFunction(() => (window.__MOCK.calls.AppAction || 0) > 0, null, { timeout: 15000 });
  } },
  { name: 'Keyboard: Tab and Shift+Tab stay inside an open sheet, before and after its job', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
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
    await page.click('#cliActions button:has-text("Update them")');
    await page.waitForSelector('#cliActions button:has-text("Close")', { timeout: 8000 });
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
    await page.click('#cliActions button:has-text("Update them")', { timeout: 5000 });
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
  { name: 'Fix it is a button in the toolbar, not a bar across it', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, health: 'unhealthy' } : a)) } }, run: async (page) => {
    for (const w of [1280, 1100]) {
      await page.setViewportSize({ width: w, height: 800 });
      const b = await (await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 })).boundingBox();
      if (b.width > 160 || b.height > 48) throw new Error(`at ${w}px Fix it is ${Math.round(b.width)}×${Math.round(b.height)}`);
    }
  } },
  { name: 'Status has no Overnight line in the morning', screen: 'status', mock: { overnight: true }, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 5000 });
    if (await page.$('#overnightLine, .overnight')) throw new Error('an Overnight line');
  } },
  { name: 'A crash loop shows first, in red', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) } }, run: async (page) => {
    // The Apps card names it first; Media's row on the overview is amber, with its fix; its tile says it's restarting, in red.
    await page.waitForSelector('#tiles:has-text("Navidrome")', { timeout: 5000 });
    await page.waitForSelector('#statusPanel .ovli:has(.ovrow[data-key="media"]) .ovfix', { timeout: 3000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline.bad:has-text("Restarting")', { timeout: 3000 });
  } },
  { name: 'Keyboard: a command sheet still takes the focus, not a field', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.waitForTimeout(300);
    const f = await page.evaluate(() => { const e = document.activeElement; return e.closest('.panel.sheet') && !e.matches('input, select, textarea') ? '' : `${e.tagName.toLowerCase()} "${(e.textContent || '').trim().slice(0, 20)}"`; });
    if (f) throw new Error(`the focus is on ${f}`);
  } },
  // The icon sidebar: no badge on an icon, even with sixteen apps stopped (the owner, Nov 28: "I don't like excessive
  // badge indicators"). Home says what needs you at its top instead.
  ...[['Mac', 'MacIntel'], ['Windows', 'Win32'], ['Linux', 'Linux x86_64']].map(([os, platform]) => ({ name: `${os}: in the icon sidebar, no badge on an icon, with sixteen apps stopped`, screen: 'status', mock: { platform, status: { ...status, apps: status.apps.map((a, i) => (i < 16 ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.waitForTimeout(400);
    await page.waitForSelector('nav button[data-screen="status"] .icon', { state: 'visible', timeout: 5000 });
    const shown = await page.$$eval('nav .count', (cs) => cs.filter((c) => c.checkVisibility() && c.textContent.trim()).map((c) => `${c.closest('button')?.dataset.screen}: ${c.textContent}`));
    if (shown.length) throw new Error('badges in the sidebar: ' + shown.join(', '));
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile', { timeout: 5000 });
    if (!(await page.$$eval('#statusPart .cattile:not(.toadd) .catline', (ls) => ls.filter((l) => /Stopped/.test(l.textContent)).length >= 16))) throw new Error('the sixteen stopped apps are not on All apps');
  } })),
  // Counts in words: "1 of the homelab's own apps is down", "7 other containers … aren't".
  ...[[1, 1, "1 of the homelab's own apps is down", '1 other container on this machine isn’t a catalog app.'], [3, 7, "3 of the homelab's own apps are down", '7 other containers on this machine aren’t catalog apps.']].map(([missing, unmatched, down, other]) => ({ name: `Status counts in words: ${down}, ${unmatched} other container${unmatched === 1 ? '' : 's'}`, screen: 'status', mock: { status: { ...status, missing, unmatched } }, run: async (page) => {
    await page.waitForSelector('#tiles .tile', { timeout: 5000 });
    const text = await page.$eval('#status', (e) => e.innerText);
    for (const want of [down, other]) if (!text.includes(want)) throw new Error(`no "${want}" (${(text.match(/[^\n]*(\(s\)|own apps? (is|are)|other container)[^\n]*/g) || []).join(' | ')})`);
  } })),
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
    // General, where Settings opens (Dec 3): its switches locked, no button, no People or Phones.
    await page.waitForSelector('#generalCard .genboard', { timeout: 5000 });
    if (await page.$$eval('#generalCard input', (l) => !l.length || l.some((i) => !i.disabled))) throw new Error("a switch to change in General on a read-only phone");
    if (await page.locator('#generalCard button.small, #genPeople, #genPhones').filter({ visible: true }).count()) throw new Error('a button, People or Phones in General on a read-only phone');
    await page.selectOption('#settingsPick select', 'Alerts', { timeout: 5000 });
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
  { name: 'A phone allowed to make changes can restart, from the page', screen: 'app:vikunja', phone: ['companion', 'can-change'], run: async (page) => {
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the row now');
    if (!(await page.isVisible('#app button:has-text("Remove")'))) throw new Error('no Remove on a phone allowed to make changes (the computer has it)');
  } },
  // Finances on a phone: only where it may see them; a phone allowed to
  // look has no way to change them; every view fits a phone.
  { name: 'The phone: no Finances until the phone may see them', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.waitForSelector('nav button[data-screen="status"]', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="finances"]')) throw new Error('Finances in the tab bar of a phone not allowed them');
    await page.evaluate(() => document.documentElement.classList.add('finances'));
    await page.click('nav button[data-screen="finances"]', { timeout: 2000 });
    await page.waitForSelector('#finances.active .fx-lead .card-figurevalue', { timeout: 5000 });
  } },
  { name: 'Send a report shows only on the phone', screen: 'status', run: async (page) => {
    if (await page.isVisible('#phoneReport')) throw new Error('Send a report shows on the Mac');
    await page.evaluate(() => document.documentElement.classList.add('companion'));
    await page.waitForSelector('#phoneReport', { state: 'visible', timeout: 2000 });
  } },
  { name: 'Roll back an update, from its page', screen: 'status', run: async (page) => {
    await page.waitForSelector(homeRows, { timeout: 5000 });
    await openAppPage(page, 'Navidrome');
    await page.waitForSelector('#app h1:text-is("Navidrome")', { timeout: 5000 });
    if (await page.isVisible('#app button:text-is("Roll back")')) throw new Error('Roll back without an update');
    await page.click('#shellNav button.back');
    await openAppPage(page, 'Vikunja');
    await page.click('#appUpdates button:text-is("Roll back")', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Vikunja")', { timeout: 5000 });
  } },
  { name: 'Leaving an app’s page to add takes its plan away, and Forward brings it back', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="files"] .catname');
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
  { name: 'Update all apps now', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliPlan:has-text("These 3 apps have updates")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update them")');
    if (await page.isVisible('#cliPlan')) throw new Error('the plan stayed once it ran');
    await page.waitForSelector('#cliLog:has-text("Updated: Navidrome")', { state: 'attached', timeout: 5000 });
    // A row per app, each finished, with Docker's lines folded away.
    await page.waitForSelector('#cliApps li.done:has-text("Mealie")', { timeout: 8000 });
    if (await page.$$eval('#cliApps li.done', (l) => l.length) !== 3) throw new Error('not a finished row per app');
    if (await page.isVisible('#cliLog')) throw new Error('Show details stayed open under the rows');
    // The steps came as a bar, filled at the end.
    await page.waitForSelector('#cliProgress:not([hidden]) .step:text-is("Done")', { timeout: 5000 });
  } },
  // Usability task 4, item 11: before Update them, the sheet says what will happen in plain words, the apps by
  // their names and whose data is copied first, with the command and a terminal's marks folded under Show details.
  { name: 'Update apps says its plan in plain words before anything runs', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    const plan = await page.textContent('#cliPlan');
    if (!plan.includes('Navidrome, Vikunja, Mealie') || !/copied first.*Mealie/.test(plan)) throw new Error(`the plan: ${plan}`);
    if (await page.$eval('#cliDetails', (d) => d.open)) throw new Error('Show details is open before anything ran');
    const shown = await page.$eval('#cliPanel', (p) => p.innerText);
    for (const mark of ['✓', '$ homelab', '→', 'navidrome,']) if (shown.includes(mark)) throw new Error(`the sheet says "${mark}" before Update them: ${shown}`);
    await page.click('#cliDetails > summary');
    if (!(await page.textContent('#cliLog')).includes('$ homelab update-all')) throw new Error('the command is not under Show details');
  } },
  // Usability task 4, item 12: once Update apps is done, the sheet says what changed in words, above the rows:
  // which app went from which version to which, and which were already up to date.
  { name: 'Update apps, once done, says what changed and what was already up to date', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:text-is("Close")', { timeout: 8000 });
    await page.waitForSelector('#cliPlan:not([hidden])', { timeout: 3000 });
    const said = await page.textContent('#cliPlan');
    if (!said.includes('Updated: Navidrome 0.53.3 → 0.54.0.') || !said.includes('Already up to date: Vikunja, Mealie.')) throw new Error(`the sheet says: ${said}`);
    if (/These 3 apps|→ dumping/.test(said)) throw new Error(`the plan's or a terminal's words stayed: ${said}`);
    await page.$eval('#cliDetails', (d) => { d.open = false; });
    const fold = await page.$eval('#cliDetails > summary', (s) => getComputedStyle(s, '::after').content);
    if (/Docker/.test(fold) || !/as it ran/.test(fold)) throw new Error(`Show details reads ${fold}`);
  } },
  { name: 'Install shows a row per app', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="files"] .catname');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#installProgress:not([hidden]) .step', { timeout: 5000 });
    await page.waitForSelector('#installApps li', { timeout: 5000 });
    await page.waitForSelector('#started h2:text-is("Ready to open")', { timeout: 10000 });
    if (await page.$$eval('#installApps li:not(.done)', (l) => l.length)) throw new Error('an app row did not finish');
    if (await page.$$eval('#installProgress .step', (e) => e[0].textContent) !== 'Done') throw new Error('the bar did not end on Done');
  } },
  // A finished install can be put away: Close takes the bar, the rows, the details, and Ready to open away, and the
  // focus goes to the search, to pick what is next.
  // A finished install can be put away: Close takes the sheet, the bar, the rows, the details, and Ready to open away.
  { name: 'A finished install closes', screen: 'status', run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile.set[data-set="files"] .catname');
    await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 });
    await page.click('#installBtn');
    await page.waitForSelector('#started #installClose', { timeout: 10000 });
    await page.click('#installClose');
    await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 2000 });
    const left = await page.evaluate(() => ({
      bar: !document.getElementById('installProgress').hidden,
      rows: document.querySelectorAll('#installApps li').length,
      details: !document.getElementById('installDetails').hidden,
      started: !!document.querySelector('#started h2'),
    }));
    if (left.bar || left.rows || left.details || left.started) throw new Error(`left behind: ${JSON.stringify(left)}`);
  } },
  { name: 'Update shows what is new first', screen: 'app:vikunja', mock: { releaseNotes: { vikunja: { app: 'vikunja', repo: 'go-vikunja/vikunja', running: 'v0.24.4', placed: true, page: 'https://github.com/go-vikunja/vikunja/releases', releases: [
    { tag: 'v0.24.6', when: '2026-10-12T09:00:00Z', url: 'https://github.com/go-vikunja/vikunja/releases/tag/v0.24.6', notes: 'Fixes\n- Reminders are sent once again' },
    { tag: 'v0.24.5', name: 'Security release', when: '2026-09-30T09:00:00Z', url: 'https://github.com/go-vikunja/vikunja/releases/tag/v0.24.5', notes: '- Link shares respect their expiry' },
  ] } } }, run: async (page) => {
    await page.click('#appUpdates button:has-text("Check for an update")', { timeout: 5000 });
    await page.waitForSelector('#cliActions .notes p:has-text("runs v0.24.4; updating brings 2 releases, up to v0.24.6")', { timeout: 5000 });
    await page.waitForSelector('#cliActions .release strong:has-text("v0.24.5 — Security release")');
    if (await page.isVisible('#cliLog')) throw new Error('the empty log shows above the notes');
    await page.click('#cliActions button:has-text("Update")');
    await page.waitForSelector('#cliTitle:has-text("Vikunja: update done")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Close")');
    // Notes that cannot be read leave Update there.
    await page.click('#shellNav button.back');
    await openAppPage(page, 'Navidrome');
    await page.click('#appUpdates button:has-text("Check for an update")', { timeout: 5000 });
    await page.waitForSelector('#cliActions .notes p:has-text("could not be read")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Cancel")');
    await page.waitForSelector('#cliPanel', { state: 'hidden' });
  } },
  { name: 'Changed settings show, and Fix it applies them', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 });
    if (!(await tileWords(page, 'Vikunja')).includes('Its settings changed: Fix applies them')) throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
  } },
  { name: 'Explain a log with the AI on this machine', screen: 'app:vikunja', mock: { explainer: 'llama3.2:latest', explained: { vikunja: 'Something is wrong: Vikunja cannot reach its database.' } }, run: async (page) => {
    await page.click('#appLog button:has-text("Explain this")', { timeout: 5000 });
    await page.waitForSelector('#appLog .explained .answer:has-text("cannot reach its database")', { timeout: 5000 });
    await page.waitForSelector('#appLog .explained a:has-text("Ask again")');
  } },
  { name: 'An answer about one log never shows under another app\'s', screen: 'app:vikunja', mock: { explainer: 'llama3.2:latest', explained: { vikunja: 'Something is wrong: Vikunja cannot reach its database.' } }, run: async (page) => {
    await page.click('#appLog button:has-text("Explain this")', { timeout: 5000 });
    await page.waitForSelector('#appLog .explained .answer', { timeout: 5000 });
    await page.click('#shellNav button.back');
    // Watched from the click on, so even one frame of it counts.
    await page.evaluate(() => {
      window.__leaked = false;
      new MutationObserver(() => {
        if (document.querySelector('#app h1')?.textContent === 'Navidrome' && document.querySelector('#appLog .explained')) window.__leaked = true;
      }).observe(document.getElementById('app'), { childList: true, subtree: true, characterData: true });
    });
    await openAppPage(page, 'Navidrome');
    await page.waitForSelector('#app h1:text-is("Navidrome")', { timeout: 2000 });
    await page.waitForSelector('#appLog button:has-text("Explain this")', { timeout: 5000 });
    if (await page.isVisible('#appLog .explained') || await page.evaluate(() => window.__leaked)) throw new Error("Vikunja's answer shows under Navidrome's log");
  } },
  { name: "An app's log: Read it again reads it again, Show more of it reads more", screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appLog .applog .line', { timeout: 5000 });
    const reads = await page.evaluate(() => window.__MOCK.calls.Logs);
    await page.click('#appLog button[title="Read it again"]');
    await page.waitForFunction((n) => window.__MOCK.calls.Logs > n, reads, { timeout: 2000 });
    await page.click('#appLog a:has-text("Show more of it")');
    await page.waitForSelector('#appLog a:has-text("Show more of it")', { state: 'detached', timeout: 2000 });
  } },
  { name: "An app's log offers Dozzle while it runs", screen: 'app:vikunja', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'dozzle' ? { ...a, state: 'running', health: 'healthy', url: 'http://localhost:9999' } : a)) } }, run: async (page) => {
    await page.click('#appLog a:has-text("Dozzle")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.opened)) !== 'http://localhost:9999') throw new Error('Dozzle did not open');
  } },
  // As each system, and on the phone: the sheet's place is the same rule everywhere, so each must hold still.
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }], ['Linux', { platform: 'Linux x86_64' }]].map(([sys, mock]) => ({ name: `Update apps holds still, ${sys}: the window does not move as rows come, nothing to cancel while it runs, Status waits behind it`, screen: 'status', mock, run: async (page) => {
    // Fourteen apps, as an update of a whole homelab gives.
    await page.evaluate(() => { window.__MOCK.jobApps = { 'update-all': window.__MOCK.catalog.apps.slice(0, 14).map((a) => a.id) }; });
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    const top = () => page.evaluate(() => Math.round(document.getElementById('cliPanel').getBoundingClientRect().top));
    // The window slides in (sheet-in, .18s): measured before it settled, a slow runner read it a pixel off (73px, then
    // 72px; #631's CI, Nov 12). Its own animations finish first; then it must not move at all.
    await page.evaluate(() => Promise.all(document.getElementById('cliPanel').getAnimations().map((a) => a.finished)));
    const before = await top();
    const calls = await backendCalls(page);
    await page.click('#cliActions button:has-text("Update them")');
    // Nothing cancels it while it runs: Hide alone, which lets it carry on behind.
    const buttons = await page.$$eval('#cliActions button', (b) => b.map((x) => x.textContent));
    if (buttons.join() !== 'Hide') throw new Error(`buttons while it runs: ${buttons.join(', ')}`);
    // The engine says containers changed while the job runs: Status behind the sheet waits.
    await page.waitForSelector('#cliApps li', { timeout: 5000 });
    await page.evaluate(() => window.__emit('status:changed'));
    await page.waitForSelector('#cliApps li:nth-child(14)', { timeout: 8000 });
    const during = await top();
    if (during !== before) throw new Error(`the window moved from ${before}px to ${during}px as its rows came`);
    const read = diffCalls(calls, await backendCalls(page)).filter((c) => c.startsWith('StatusBoard '));
    if (read.length) throw new Error(`Status was read behind the open sheet: ${read.join(', ')}`);
    const rows = await page.evaluate(() => { const l = document.querySelector('#cliApps .jobapps'); return l.scrollHeight > l.clientHeight && getComputedStyle(l).overflowY === 'auto'; });
    if (!rows) throw new Error('the rows do not scroll in a box of their own');
    await page.waitForSelector('#cliActions button:has-text("Close")', { timeout: 10000 });
    const after = await backendCalls(page);
    await page.click('#cliActions button:has-text("Close")');
    // Closed, Status catches up on what it missed.
    await page.waitForFunction((n) => (window.__MOCK.calls.StatusBoard || 0) > n, after.StatusBoard || 0, { timeout: 3000 });
  } })),
  { name: 'A command shows its plan; Cancel or Escape leaves it unrun', screen: 'status', run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Cancel")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    const ran = await page.evaluate(() => (window.__MOCK.homelabRan || []).length);
    if (ran !== 2) throw new Error(`expected two previews and no run, the CLI ran ${ran} times`);
  } },
  // A click on the dimmed screen around a sheet closes it, as its Close or Cancel would; a click in it does not,
  // and a form with something typed asks first (its Cancel's own question).
  { name: 'A click on the dimmed screen closes a sheet', screen: 'status', run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update them")', { timeout: 5000 });
    await page.click('#cliPanel h2, #cliPanel .title, #cliPanel', { position: { x: 12, y: 12 } });
    if (!(await page.isVisible('#cliPanel'))) throw new Error('a click inside the sheet closed it');
    await page.mouse.click(8, 600);
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    const ran = await page.evaluate(() => (window.__MOCK.homelabRan || []).length);
    if (ran !== 1) throw new Error(`expected one preview and no run, the CLI ran ${ran} times`);
    await page.click('nav button[data-screen="finances"]');
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.mouse.click(8, 600);
    await page.waitForSelector('#finSheet .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
    await page.mouse.click(8, 600);
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  // Last night's count leaves out the apps waiting for a drive; it says so under it, so the count and Skipped's add up
  // (Home audit B2: "11 of 12 copied · Mealie skipped" above "Skipped 3").
  { name: "Backups: last night's count says who waits for a drive, so it and Skipped add up", screen: 'backups', run: async (page) => {
    await page.waitForSelector('#needsYou .bkcount', { timeout: 5000 });
    const waiting = (await page.textContent('#copiesTile .bkwaiting')).trim();
    if (waiting !== '2 wait for the Hobbies drive') throw new Error('it says: ' + waiting);
    const skipped = Number(await page.textContent('#needsYou .bkcount'));
    const chip = (await page.textContent('#copiesTile .bkskipped')).trim();
    const stale = /^(\d+) skipped$/.test(chip) ? Number(chip.match(/^(\d+)/)[1]) : 1;
    if (stale + 2 !== skipped) throw new Error(`${chip} and 2 waiting, beside Skipped ${skipped}`);
  } },
  // Subscriptions' pills say what they mean, on hover and to the keyboard (Home audit S1: Direct, Equivalent and Your own
  // media were nowhere explained).
  // The owner, Nov 29: "$1,544 a year · $163 a month" didn't agree, and the Your own media cards sat beside a total that left
  // them out. The year leads the page; its month is a twelfth of it; the kinds' shares add up to it, your own media counted
  // or not; each card left out says so; and the toggle puts them in.
  { name: 'Subscriptions: the headline, its month and where it comes from add up', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    const num = (t) => Number(t.replace(/[^0-9.]/g, ''));
    const read = async () => {
      const year = num(await page.textContent('#subHero .subheroyear'));
      const month = num((await page.textContent('#subHero .subheromonth')).split(' a month')[0]);
      const parts = await page.$$eval('#subWhere .sublegend strong', (es) => es.map((e) => Number(e.textContent.replace(/[^0-9.]/g, ''))));
      const out = await page.$$eval('#subNow .subtile.outoftotal .subsave', (es) => es.map((e) => Number(e.textContent.replace(/ a year/, '').replace(/[^0-9.]/g, ''))));
      return { year, month, parts, out };
    };
    const check = (r, what) => {
      const sum = r.parts.reduce((t, n) => t + n, 0);
      if (Math.abs(sum - r.year) > r.parts.length / 2 + 0.5) throw new Error(`${what}: the shares come to $${sum}, the headline $${r.year}`);
      if (Math.abs(r.month - r.year / 12) > 1) throw new Error(`${what}: $${r.month} a month beside $${r.year} a year`);
    };
    const off = await read();
    check(off, 'own media left out');
    if (!off.out.length) throw new Error('no card says Not in total');
    if (await page.locator('#subNow .subtile[data-kind="Library"]:not(.outoftotal)').count()) throw new Error('an own-media card without Not in total');
    await page.click('#subWhere .subown input');
    await page.waitForFunction(() => !document.querySelector('#subNow .subtile.outoftotal'), null, { timeout: 3000 });
    const on = await read();
    check(on, 'own media counted');
    const added = off.out.reduce((t, n) => t + n, 0);
    if (Math.abs(on.year - off.year - added) > off.out.length / 2 + 0.5) throw new Error(`counting own media added $${on.year - off.year}, its cards $${added}`);
    if (!(await page.locator('#subWhere .sublegendbtn:has-text("Your own media")').count())) throw new Error('own media is not a share once counted');
    await page.click('#subWhere .subown input'); // left as it was found
  } },
  // Where it comes from picks Replaced now's cards: a share (the bar's or the legend's) shows that kind of app only, with
  // a chip to undo it; the kind filters (All, Direct, Equivalent, Your own media) show one kind.
  { name: 'Subscriptions: a share of the bar and the kind filters pick the cards', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subtile', { timeout: 5000 });
    const all = await page.locator('#subNow .subtile').count();
    const label = (await page.textContent('#subWhere .sublegendbtn >> nth=0')).replace(/\$[\d,]+$/, '').trim();
    await page.click('#subWhere .subbar .subseg >> nth=0');
    await page.waitForSelector(`#subNow .subcatchip:has-text("${label}")`, { timeout: 3000 });
    const some = await page.locator('#subNow .subtile').count();
    if (!(some > 0 && some < all)) throw new Error(`${label}: ${some} of ${all} cards`);
    if ((await page.getAttribute('#subWhere .sublegendbtn >> nth=0', 'aria-pressed')) !== 'true') throw new Error('the legend does not show the share picked');
    await page.click('#subNow .subcatchip');
    await page.waitForFunction((n) => document.querySelectorAll('#subNow .subtile').length === n, all, { timeout: 3000 });
    for (const [word, kind] of [['Direct', 'Direct'], ['Equivalent', 'Equivalent'], ['Your own media', 'Library']]) {
      await page.click(`#subNow .subfilter:has-text("${word}")`);
      const kinds = await page.$$eval('#subNow .subtile', (ts) => ts.map((t) => t.dataset.kind));
      const said = Number((await page.textContent(`#subNow .subfilter:has-text("${word}") .n`)).trim());
      if (!kinds.length || kinds.some((k) => k !== kind) || kinds.length !== said) throw new Error(`${word}: ${kinds.join(', ')} (says ${said})`);
    }
    await page.click('#subNow .subfilter:has-text("All")');
    // The three kinds' pills are one shape.
    const shapes = await page.$$eval('#subNow .pill.subkind:not(.out)', (ps) => [...new Set(ps.map((p) => { const c = getComputedStyle(p); return `${c.borderRadius} ${c.fontSize} ${c.paddingTop}`; }))]);
    if (shapes.length !== 1) throw new Error('kind pills of different shapes: ' + shapes.join(' | '));
  } },
  // Could save: every app in the same framed tile, a way on to it, a short name for a long one, and See all for the rest.
  { name: 'Subscriptions: Could save frames every app, shortens long names, and sees all', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subCould .subnext li', { timeout: 5000 });
    const frames = await page.$$eval('#subCould .sublogos .appmark', (ms) => ms.map((m) => getComputedStyle(m).borderTopWidth));
    if (frames.some((w) => w !== '1px')) throw new Error('an app without its frame: ' + frames.join(', '));
    if ((await page.locator('#subCould .subnext li .subgo').count()) !== (await page.locator('#subCould .subnext li').count())) throw new Error('a row without its arrow');
    const names = await page.$$eval('#subCould .subnames .muted', (es) => es.map((e) => e.textContent));
    if (names.some((n) => /\(|\.io\b/.test(n))) throw new Error('a long name or web address: ' + names.join(', '));
    const more = await page.locator('#subMore .subtile').count();
    await page.click(`#subCould .subseeall:text-is("See all ${more} apps →")`);
    await page.waitForFunction(() => { const r = document.getElementById('subMore').getBoundingClientRect(); return r.top >= -2 && r.top < innerHeight / 2; }, null, { timeout: 3000 });
  } },
  { name: 'Subscriptions: each kind of pill says what it means on hover', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 });
    for (const [word, want] of [['Direct', 'replaces the service outright'], ['Equivalent', 'Does the same job its own way'], ['Your own media', 'Your own files']]) {
      const pill = page.locator(`.subsvcname .pill:has-text("${word}")`).first();
      await pill.focus();
      const id = await pill.getAttribute('aria-describedby');
      await page.waitForSelector(`#${id}:visible:has-text("${want}")`, { timeout: 3000 });
      await pill.blur();
    }
  } },
  // Home audit F6 and F7: before the first reading Home says it's reading, not a blank page; once read, Show every app is
  // the right end of the categories' heading, not a link alone between the cards and the list.
  { name: "Home: says it's reading before the first reading, then Your apps heads the categories", screen: 'status', mock: { statusOpen: '', statusDelay: 1500 }, run: async (page) => {
    await page.waitForSelector('#statusNote:has-text("Reading the apps…")', { timeout: 1200 });
    if (await page.isVisible('#statusAppsHead')) throw new Error('Your apps heads nothing while it reads');
    await page.waitForSelector('#statusAppsHead:visible', { timeout: 5000 });
    if (await page.isVisible('#statusNote:has-text("Reading the apps")')) throw new Error('still says it is reading');
    await page.waitForSelector(homeRows, { timeout: 1000 });
    const [h, card] = await Promise.all([page.locator('#statusAppsHead').boundingBox(), page.locator('#statusPanelCard').boundingBox()]);
    if (card.y < h.y + h.height || card.y - (h.y + h.height) > 24) throw new Error('Your apps is not right above the categories');
  } },
  // Backups' cards keep their contents inside their edges (Home audit B1: each app's last week of dots ran past the Each app
  // card's edge, two dots cut off), on the computer's widths where Each app is two columns.
  ...[[1280, 800], [1600, 900]].map(([w, h]) => ({ name: `Backups: every card keeps its contents inside its edges, ${w}px`, screen: 'backups', run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#copiesCard td.nights .dot', { timeout: 5000 });
    const out = await page.evaluate(() => {
      const res = [];
      for (const card of document.querySelectorAll('#backups .card')) {
        const cr = card.getBoundingClientRect();
        for (const e of card.querySelectorAll('*')) {
          const r = e.getBoundingClientRect();
          if (r.width && e.checkVisibility() && (r.right > cr.right + 1 || r.left < cr.left - 1)) res.push(`${card.id || card.className}: ${e.className || e.tagName} ${Math.round(r.left)}–${Math.round(r.right)} outside ${Math.round(cr.left)}–${Math.round(cr.right)}`);
        }
      }
      return res;
    });
    if (out.length) throw new Error(out.slice(0, 4).join('; '));
  } })),
  // Analytics' Recent (Home audit A1): no column of nothing before any app has a line to draw; once they have, each row
  // has its line. An app using no memory has no sliver of a bar (A3).
  { name: 'Analytics: Recent shows once there is a line to draw, and no memory is no bar', screen: 'status', mock: { usageSeries }, run: async (page) => {
    // The page's clock, from a fresh load: Home samples every 10 seconds.
    await page.clock.install();
    await page.reload();
    await page.click('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    await page.waitForSelector('#antApps .anttable tbody tr', { timeout: 5000 });
    const heads = () => page.$$eval('#antApps thead th', (ths) => ths.map((t) => t.textContent));
    if ((await heads()).includes('Recent')) throw new Error('Recent shows before any reading to draw: ' + (await heads()).join(', '));
    const zero = await page.$$eval('#antApps tbody tr', (rs) => rs.filter((r) => /\b0 MB\b/.test(r.textContent)).map((r) => r.querySelector('.antbar span').style.width));
    if (zero.some((w) => w !== '0%')) throw new Error('a bar for no memory: ' + zero.join(', '));
    await page.clock.runFor(65000);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    if (!(await heads()).includes('Recent')) throw new Error('no Recent once there are readings');
    if (!(await page.locator('#antApps td.antspark svg').count())) throw new Error('no line in Recent');
  } },
  // The owner's Home, Nov 28 ("this still looks a bit like shit"): with backups and checks stopped, the worst news leads
  // the page with its Start, not small words in This Mac's card; the Backups card says none runs tonight.
  { name: 'Home: stopped backups and checks lead the page, with Start, said once', screen: 'status', mock: { statusOpen: '', health: { agent: 'stopped', lastCheck: '0001-01-01T00:00:00Z', power: 'plugged', keptAwake: true } }, run: async (page) => {
    const banner = page.locator('#statusAgentDown');
    await banner.waitFor({ timeout: 5000 });
    const top = await page.$$eval('#tiles > .card', (cs) => cs.map((c) => c.id));
    if (top[0] !== 'statusAgentDown') throw new Error('the banner is not first: ' + top.join(', '));
    const [b, apps] = await Promise.all([banner.boundingBox(), page.locator('#statusApps').boundingBox()]);
    if (b.y + b.height > apps.y || b.width < apps.width * 2) throw new Error('the banner is not across the top');
    if (await page.locator('#statusMac :text("Backups and checks stopped")').count()) throw new Error("This Mac's card still says it");
    await page.waitForSelector('#statusBackups .antline .bad:has-text("None tonight")', { timeout: 5000 });
    await banner.locator('button:has-text("Start them")').click();
    await page.waitForFunction(() => window.__MOCK.agentStarted, null, { timeout: 5000 });
  } },
  // The owner's Mac, Nov 29: every device's DNS went dead when the router gave the Mac a new address, while every check
  // passed. The watchdog's words lead Home: what changed, strong, then how to fix it for good; the line elsewhere names it.
  { name: "Home: the devices' DNS lost leads the page, with what changed and the fix", screen: 'status', mock: { statusOpen: '',
    watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: "Your Mac's network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS. Fix it for good: in your router, reserve 192.168.1.10 for this Mac (a DHCP reservation, sometimes called a static lease), then renew the Mac's lease (System Settings › Network › Details › TCP/IP › Renew DHCP Lease). Every device works again without being touched. Or point the devices (or the router's DNS setting) at 192.168.1.23, then run homelab adguard accept." }] } }, run: async (page) => {
    const banner = page.locator('#statusDNS');
    await banner.waitFor({ timeout: 5000 });
    const top = await page.$$eval('#tiles > .card', (cs) => cs.map((c) => c.id));
    if (top[0] !== 'statusDNS') throw new Error('the DNS banner is not first: ' + top.join(', '));
    const strong = await banner.locator('strong').textContent();
    if (strong !== "Your Mac's network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS.") throw new Error('the headline: ' + strong);
    if (!/^Fix it for good: in your router, reserve 192\.168\.1\.10/.test(await banner.locator('.muted').textContent())) throw new Error('no fix under it');
    const [b, apps] = await Promise.all([banner.boundingBox(), page.locator('#statusApps').boundingBox()]);
    if (b.y + b.height > apps.y || b.width < apps.width * 2) throw new Error('the banner is not across the top');
  } },
  // Backups' squares and the Apps card's are one size: three nights so far are three squares after four outlines, with
  // what the strip spans under it (the owner's picture, Nov 28: three wide bars).
  { name: 'Home: three nights of backups are squares the size of the days, after outlines, with what they span', screen: 'status', mock: { statusOpen: '',
    status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) },
    backups: { ...backups, nights: backups.nights.slice(-3) } }, run: async (page) => {
    await page.waitForSelector('#statusBackups .ovdays i', { timeout: 5000 });
    const strip = (id) => page.$$eval(`#${id} .ovdays i`, (is) => is.map((i) => [i.classList.contains('slot'), Math.round(i.getBoundingClientRect().width)]));
    const [apps, nights] = await Promise.all([strip('statusApps'), strip('statusBackups')]);
    if (nights.length !== apps.length) throw new Error(`${nights.length} night squares beside ${apps.length} days`);
    if (nights.filter(([slot]) => slot).length !== apps.length - 3 || nights.slice(0, apps.length - 3).some(([slot]) => !slot)) throw new Error('not outlines first, then the three nights');
    if (new Set([...apps, ...nights].map(([, w]) => w)).size !== 1) throw new Error('squares of different sizes: ' + JSON.stringify({ apps, nights }));
    const cap = (await page.textContent('#statusBackups .ovcap')).replace(/\s+/g, ' ');
    if (!/nights ago.*Last night/.test(cap)) throw new Error('the strip says: ' + cap);
  } },
  // Fix it says how many it fixes, and names them on hover; This Mac's button says what it pauses (the owner, Nov 28).
  { name: "Home: Fix it says how many apps it fixes, and Pause says it's the updates", screen: 'status', mock: { statusOpen: '', status: { ...status, apps: status.apps.map((a, i) => ({ ...a, state: 'running', health: i === 1 ? 'unhealthy' : a.health === 'unhealthy' ? 'healthy' : a.health, settingsChanged: i === 2 })) } }, run: async (page) => {
    const fix = page.locator('#fixIt:not([hidden])');
    await fix.waitFor({ timeout: 5000 });
    if ((await fix.textContent()).trim() !== 'Fix 2 apps') throw new Error('Fix it says ' + (await fix.textContent()));
    const names = await fix.getAttribute('title');
    if (!/: unwell/.test(names) || !/: its settings changed/.test(names)) throw new Error('its names: ' + names);
    // Pause updates is beside Update apps, in More…; This Mac's card keeps the machine's own figures, each with its bar.
    if (await page.isVisible('#statusMac button:has-text("Pause updates")')) throw new Error('Pause updates is still in This Mac');
    await page.click('#statusMore');
    await page.waitForSelector('#statusMenu button:text-is("Pause updates")', { timeout: 3000 });
    const labels = await page.$$eval('#statusMac .ovbar .barlabel', (l) => l.map((x) => x.textContent));
    if (labels[0] !== 'Storage' || labels.some((l) => !['Storage', 'Memory'].includes(l)) || await page.$('#statusMac .ovbar:not(:has(.barlabel))')) throw new Error("This Mac's bars: " + JSON.stringify(labels));
  } },
  // A bad day's one thing to click (the owner's Vision for Home, Nov 28): with the runtime not running, Home's note
  // starts it, then reads the apps again until it answers; one that won't start says why; the phone's page has no Start.
  { name: "With the runtime down, Home's Start opens it, and the apps come back once it answers", screen: 'status', mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    const start = page.locator('#statusNote .notice button:has-text("Start OrbStack")');
    await start.waitFor({ timeout: 5000 });
    if (await page.isVisible('#statusNote .notice :text("open -a OrbStack")')) throw new Error('the Terminal hint shows beside Start');
    await page.evaluate(() => { const was = window.go.main.App.StartRuntime; window.go.main.App.StartRuntime = () => { window.__MOCK.started = true; window.__MOCK.statusError = ''; return was(); }; });
    await start.click();
    await page.waitForSelector(homeRows, { timeout: 10000 });
    if (!(await page.evaluate(() => window.__MOCK.started))) throw new Error('Start did not ask the computer to start OrbStack');
    if (await page.isVisible('#statusNote .notice')) throw new Error('the notice stayed after the runtime answered');
  } },
  { name: "With the runtime down, a Start that fails says why", screen: 'status', mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    await page.evaluate(() => { window.go.main.App.StartRuntime = () => Promise.reject(new Error('start it in Terminal: open -a OrbStack')); });
    await page.click('#statusNote .notice button:has-text("Start OrbStack")', { timeout: 5000 });
    await page.waitForSelector('#statusNote .notice .bad:has-text("start it in Terminal: open -a OrbStack")', { timeout: 5000 });
    if (await page.isDisabled('#statusNote .notice button')) throw new Error('Start stayed busy after it failed');
  } },
  { name: "With the runtime down, the phone's page says so, with no Start", screen: 'status', phone: ['companion', 'can-change'], mock: { statusError: 'OrbStack is not running: open -a OrbStack' }, run: async (page) => {
    await page.waitForSelector('#statusNote .notice strong:has-text("OrbStack isn’t running")', { timeout: 5000 });
    if (await page.isVisible('#statusNote .notice button')) throw new Error('a Start button on the phone');
    if (!(await page.isVisible('#statusNote .notice :text("open -a OrbStack")'))) throw new Error('no word on how to start it');
  } },
  { name: 'With the runtime down, Status says so, then shows the apps once it answers', screen: 'status', mock: { statusError: 'the container runtime is not running' }, run: async (page) => {
    // Named for this machine's runtime (OrbStack in the preview), with Start beside it (the owner, Nov 28).
    await page.waitForSelector('#statusNote .notice strong:has-text("OrbStack isn’t running")', { timeout: 5000 });
    if (await page.isVisible(homeRows)) throw new Error('the categories show with the runtime down');
    await page.evaluate(() => { window.__MOCK.statusError = ''; window.__emit('status:changed'); });
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#statusNote .notice')) throw new Error('the notice stayed after the runtime answered');
  } },
  // Arr: when Tidy Up's inbox waits for Tidy up now, the apps that keep filing are one line, and its button lets Tidy Up
  // file downloads as they arrive, then connects again.
  { name: 'Connect apps: one line for the apps that file their own downloads, and a button to hand them over', screen: 'status', mock: { wireLinks: [{ state: 'manual', text: 'Sonarr, Radarr and Lidarr file their own downloads', detail: 'Tidy Up files downloads only when you press Tidy up now, so they file what they download themselves', fix: 'inbox-arrive' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const btn = page.locator('#statusWiring button:has-text("File downloads in Library as they arrive")');
    await btn.waitFor({ timeout: 3000 });
    if (await page.locator('#statusWiring li').count() !== 1) throw new Error('more than one line');
    await btn.click();
    await page.waitForFunction(() => (window.__MOCK.saved || {}).TIDY_INBOX_WHEN === 'arrive', null, { timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.calls.Wire === 2, null, { timeout: 3000 });
  } },
  // The owner, Nov 21: "qBittorrent refused the sign-in" on both qBittorrent links. A qBittorrent whose own password isn't
  // the one in Settings says so, with one button (shown once for both links) that gives it Settings' password and connects again.
  { name: "Connect apps gives qBittorrent the password in Settings with one button", screen: 'status', mock: { wireLinks: [{ state: 'failed', text: 'qBittorrent stops sharing once a download is finished', detail: "qBittorrent keeps its own password, set before the homelab made one, so the one in Settings doesn't open it.", fix: 'qbit-password' }, { state: 'failed', text: "qBittorrent takes the VPN's forwarded port by itself", detail: "qBittorrent keeps its own password, set before the homelab made one, so the one in Settings doesn't open it.", fix: 'qbit-password' }], wireAfterQbitPassword: [{ state: 'done', text: 'qBittorrent stops sharing once a download is finished' }, { state: 'done', text: "qBittorrent takes the VPN's forwarded port by itself" }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const btn = page.locator('#statusWiring button:has-text("Give qBittorrent the password in Settings")');
    await btn.first().waitFor({ timeout: 3000 });
    if (await btn.count() !== 1) throw new Error(`${await btn.count()} buttons for one fix`);
    await btn.click();
    await page.waitForFunction(() => window.__MOCK.qbitPasswordGiven && window.__MOCK.calls.Wire === 2, null, { timeout: 3000 });
    await page.waitForSelector('#statusWiring :text("2 connected")', { timeout: 3000 });
  } },
  // Arr item 3: Seerr waiting for its first sign-in asks a Jellyfin administrator's name and password in Connect apps,
  // sends them with one run (WireSeerr), empties the password field, and shows that run's links.
  { name: 'Connect apps signs Seerr in to Jellyfin from a name and password', screen: 'status', mock: { wireLinks: [{ state: 'manual', text: 'Seerr signs in to Jellyfin', detail: "it needs a Jellyfin administrator's name and password once", fix: 'seerr-signin' }], wireAfterSignIn: [{ state: 'done', text: 'Seerr signs in to Jellyfin', detail: 'as alex; Seerr sees Films and Shows' }, { state: 'done', text: 'Seerr sends requests to Sonarr' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const form = page.locator('#statusWiring form.wireForm');
    await form.waitFor({ timeout: 3000 });
    if (!(await form.locator('button').isDisabled())) throw new Error('Sign Seerr in works with no name');
    await form.locator('input[type=text]').fill('alex');
    await form.locator('input[type=password]').fill('s3cret');
    await form.locator('button:has-text("Sign Seerr in")').click();
    // The run's links: once it ends, the ones that went fine fold into "2 connected" (the owner, Nov 20), so the link is
    // looked for in the page, not on screen, and the fold must say both.
    await page.waitForSelector('#statusWiring li:has-text("Seerr sends requests to Sonarr")', { state: 'attached', timeout: 3000 });
    await page.waitForSelector('#statusWiring li:has-text("Seerr signs in to Jellyfin"):has-text("as alex")', { state: 'attached', timeout: 3000 });
    const fold = page.locator('#statusWiring details.okLinks > summary');
    if ((await fold.count()) && !/2 connected/.test(await fold.textContent())) throw new Error(`the fold: ${await fold.textContent()}`);
    const m = await page.evaluate(() => ({ user: window.__MOCK.seerrUser, given: window.__MOCK.seerrPasswordGiven }));
    if (m.user !== 'alex' || !m.given) throw new Error(`sent ${JSON.stringify(m)}`);
    if (await page.locator('#statusWiring input[type=password]').count()) throw new Error('the password field stays after the sign-in');
    if (/s3cret/.test(await page.textContent('#statusWiring'))) throw new Error('the password shows');
  } },
  // The owner, Nov 20: finished results stay on the page. Once Connect apps ends, the links that went fine fold into one
  // line (open to see them), what needs you stays out, and Done takes the card away.
  { name: 'Connect apps folds what went fine, keeps what needs you, and Done closes it', screen: 'status', mock: { wireLinks: [{ state: 'done', text: 'Prowlarr sends indexers to Sonarr' }, { state: 'already', text: 'Sonarr keeps its library in /tv' }, { state: 'already', text: 'Radarr keeps its library in /movies' }, { state: 'manual', text: 'Bazarr → Sonarr', detail: 'set its API key in Bazarr' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    const sum = page.locator('#statusWiring details.okLinks > summary');
    await sum.waitFor({ timeout: 4000 });
    if (!/3 connected/.test(await sum.textContent())) throw new Error(`summary: ${await sum.textContent()}`);
    if (await page.isVisible('#statusWiring li:has-text("Sonarr keeps its library")')) throw new Error('a link that went fine is still listed');
    await page.waitForSelector('#statusWiring li:has-text("Bazarr → Sonarr")', { timeout: 1000 });
    await sum.click();
    await page.waitForSelector('#statusWiring li:has-text("Sonarr keeps its library")', { timeout: 1000 });
    await page.click('#statusWiring button:has-text("Done")');
    await page.waitForFunction(() => !document.querySelector('#statusWiring').textContent.trim(), null, { timeout: 2000 });
  } },
  { name: 'Connect apps lists each link as it finishes', screen: 'status', mock: { wireLinks: [{ state: 'done', text: 'Sonarr → Prowlarr' }, { state: 'manual', text: 'Bazarr → Sonarr', detail: 'set its API key in Bazarr' }] }, run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    await page.waitForSelector('#statusWiring h2:text-is("Connected for you")', { timeout: 2000 });
    await page.waitForSelector('#statusWiring li:has(.warn:has-text("!")):has-text("Bazarr → Sonarr") .detail:has-text("set its API key")', { timeout: 3000 });
    await page.waitForSelector('#statusWiring p.muted:empty', { state: 'attached', timeout: 3000 });
    await page.click('#statusWiring details.okLinks > summary');
    await page.waitForSelector('#statusWiring li:has(.ok:has-text("✓")):has-text("Sonarr → Prowlarr")', { timeout: 3000 });
  } },
  { name: 'Connect apps with nothing to connect says so', screen: 'status', run: async (page) => {
    await page.click('#statusMore');
    await page.click('#connect');
    await page.waitForSelector('#statusWiring p:has-text("Nothing to connect")', { timeout: 3000 });
  } },
  { name: 'Add your own app offers every category, Documents first picked', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="own"]', { timeout: 5000 });
    await page.click('#statusPart .cattile.addown');
    await page.waitForSelector('#customSheet:not([hidden]) #cCategory', { timeout: 5000 });
    const [n, value] = await page.evaluate(() => [document.querySelectorAll('#cCategory option').length, document.getElementById('cCategory').value]);
    const want = await page.evaluate(() => window.__MOCK.catalog.categories.length);
    if (n !== want || value !== 'documents') throw new Error(`${n} of ${want} categories, ${value} picked`);
  } },
  // The owner, Nov 29: stuck on Add your own app from Your own apps (0 on this Mac). Every way out closes it, and it
  // stays closed: Close, Escape, the dimmed screen, and the sidebar.
  { name: 'Add your own app closes every way, and stays closed', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="own"]', { timeout: 5000 });
    const open = async (how) => {
      await page.click('#statusPart .cattile.addown');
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
  { name: 'No Explain without a local model', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appLog .applog .line', { timeout: 5000 });
    if (await page.isVisible('#appLog button:has-text("Explain this")')) throw new Error('Explain shows without Ollama');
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
  // A click answers at once: the row says what it does before the runtime
  // answers, and goes back with the reason when the action fails.
  { name: 'A click answers at once: the row says Starting… before the runtime answers', screen: 'status', mock: { actionDelay: 2000 }, run: async (page) => {
    await findApp(page, '');
    const row = '#statusPart .cattile:has(.catname:text-is("Mealie"))';
    await page.waitForSelector(`${row} .catline:has-text("Stopped")`, { timeout: 5000 });
    await page.click(`${row} .catbtn button:has-text("Start")`);
    await page.waitForSelector(`${row} .catline:has-text("Starting…")`, { timeout: 300 });
    if (await page.evaluate(() => window.__MOCK.actionDone)) throw new Error('the runtime answered before the tile changed');
    await page.waitForSelector(`${row} .dot.ok`, { timeout: 6000 });
    if (await page.isVisible(`${row} .catline.bad`)) throw new Error('an error after a start that worked');
  } },
  { name: "A click on an app's page answers at once, there and on its row", screen: 'app:vikunja', mock: { actionDelay: 2000 }, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Restarting…")', { timeout: 300 });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:has-text("Restarting…")', { state: 'attached', timeout: 300 });
    if (await page.evaluate(() => window.__MOCK.actionDone)) throw new Error('the runtime answered before the page changed');
    await page.waitForSelector('#app .pill.ok:has-text("Running")', { timeout: 6000 });
  } },
  { name: 'A failed action puts the page and the row back and says why', screen: 'app:vikunja', mock: { actionDelay: 500, actionError: 'the container runtime stopped answering' }, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    await page.click('#app button:text-is("Stop")', { timeout: 5000 });
    await page.click('#app button:text-is("Click again to stop")', { timeout: 1000 });
    await page.waitForSelector('#app .pill:has-text("Stopping…")', { timeout: 300 });
    await page.waitForSelector('#app .rowerr:has-text("Could not stop: the container runtime stopped answering")', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline.bad:has-text("Could not stop")', { state: 'attached', timeout: 2000 });
    if (!(await page.isVisible('#app .pill.ok:has-text("Running")'))) throw new Error('the page did not go back to Running');
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Stop: it runs on the row now');
    await page.click('#app button:text-is("Restart")', { timeout: 2000 });
    await page.waitForSelector('#app .rowerr:has-text("Could not restart")', { timeout: 5000 });
    if (await page.isVisible('#app .rowerr:has-text("Could not stop")')) throw new Error('the old failure stayed after another action');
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
  { name: 'Motion Like the system follows the system turning on reduce motion', screen: 'status', run: async (page) => {
    if (await page.evaluate(() => document.documentElement.classList.contains('motion-less'))) throw new Error('reduced before the system asked');
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.waitForFunction(() => document.documentElement.classList.contains('motion-less'), null, { timeout: 2000 });
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await page.waitForFunction(() => !document.documentElement.classList.contains('motion-less'), null, { timeout: 2000 });
  } },
  { name: "An app's page opens from its row, and Status's button stays picked", screen: 'status', mock: pageMock, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#app.screen.active h1:text-is("Vikunja")', { timeout: 5000 });
    if (!(await page.isVisible('nav button[data-screen="status"].active'))) throw new Error('Status is not the picked screen on an app page');
    await page.waitForSelector('#app .pill.ok:has-text("Running · up 8 hours")');
    await page.waitForSelector('#app .tile:has-text("Address") .value a', { timeout: 5000 });
    await page.waitForSelector('#app .tile:has-text("Memory") .value:text-is("182 MB")', { timeout: 5000 });
    for (const w of ['of memory', 'of a processor', 'on disk']) if (await page.locator(`#app .facts :text("${w}")`).count()) throw new Error(`the Memory tile still says "${w}"`);
    await page.waitForSelector('#app .tile:has-text("This week") .value:has-text("Up 99")', { timeout: 5000 });
    if ((await page.$$('#app .weekbars .bar.warn')).length !== 1) throw new Error('the day with missed checks is not marked');
    await page.waitForSelector('#app .tile:has-text("Last backup") .value:has-text("Today"), #app .tile:has-text("Last backup") .value:has-text("Yesterday")', { timeout: 5000 });
    await page.waitForSelector('#appLog .applog .line:has-text("Starting server")', { timeout: 5000 });
    await page.waitForSelector('#appPeople li:has-text("Anna Smith")', { timeout: 5000 });
    if (await page.isVisible('#appPeople li:has-text("Cleo Smith")')) throw new Error('someone who does not use Vikunja is listed');
    await page.click('#shellNav button.back');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
  } },
  { name: "Restart from an app's page, which says so at once", screen: 'app:vikunja', mock: { actionDelay: 600 }, run: async (page) => {
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Restarting…")', { timeout: 2000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the page now');
    await page.waitForSelector('#app .pill.ok:has-text("Running")', { timeout: 5000 });
  } },
  { name: "An app's page copies its address and explains its log", screen: 'app:vikunja', mock: { explainer: 'llama3.2:latest', explained: { vikunja: 'Vikunja is fine.' } }, run: async (page) => {
    await page.click('#app .tile:has-text("Address") button:has-text("Copy")', { timeout: 5000 });
    await page.waitForSelector('#app .tile:has-text("Address") button:has-text("Copied")', { timeout: 2000 });
    const copied = await page.evaluate(() => window.__MOCK.clipboard);
    if (!/^https?:\/\//.test(copied || '')) throw new Error('copied ' + copied);
    await page.click('#appLog button:has-text("Explain this")');
    await page.waitForSelector('#appLog .explained .answer:has-text("Vikunja is fine.")', { timeout: 5000 });
    // Where it was explained: on this machine (the lock), by the model named.
    await page.waitForSelector('#appLog .explained .row .muted:has(svg):has-text("On this Mac · llama3.2")');
    await page.click('#appLog .explained a:has-text("Hide")');
    await page.waitForSelector('#appLog .explained', { state: 'detached', timeout: 2000 });
  } },
  // An app's mark: the logo shipped for it first (the iPhone app's set, the owner Nov 24: logos, not letters), else the icon
  // the computer kept from the app (a tiny favicon drawn larger, sharp), else its first letter (no icon, or a broken one).
  // The made-up apps have no shipped logo.
  { name: "An app's page shows the app's shipped logo, else its own icon, else its first letter", screen: 'app:vikunja', mock: {
    icons: { vikunja: sampleIcon, 'tiny-app': tinyIcon, 'broken-app': 'data:image/png;base64,bm90IGEgcGljdHVyZQ==' },
    status: { ...status, apps: [...status.apps,
      { id: 'tiny-app', name: 'Tiny App', state: 'running', health: 'healthy', url: 'http://localhost:9901' },
      { id: 'broken-app', name: 'Broken App', state: 'running', health: 'healthy', url: 'http://localhost:9902' },
      { id: 'plain-app', name: 'Plain App', state: 'running', health: 'healthy', url: 'http://localhost:9903' }] } }, run: async (page) => {
    const mark = async (name, want) => {
      await page.waitForSelector(`#app h1:text-is("${name}")`, { timeout: 5000 });
      await page.waitForFunction((w) => {
        const m = document.querySelector('#app .appmark');
        const img = m?.querySelector('img');
        if (w === 'letter') return !!m && !img && m.textContent.length === 1;
        if (w === 'shipped') return !!img && img.complete && img.naturalWidth > 0 && img.getAttribute('src').startsWith('applogos/');
        return !!img && img.complete && img.naturalWidth > 0 && !img.getAttribute('src').startsWith('applogos/') && (w === 'small' ? img.classList.contains('small') : !img.classList.contains('small'));
      }, want, { timeout: 5000 }).catch(() => { throw new Error(`${name}'s mark is not ${want}`); });
    };
    await mark('Vikunja', 'shipped');
    for (const [name, want] of [['Tiny App', 'small'], ['Broken App', 'letter'], ['Plain App', 'letter'], ['Vaultwarden', 'shipped']]) {
      await page.click('#shellNav button.back');
      await openAppPage(page, `${name}`);
      await mark(name, want);
    }
  } },
  // Besides its one button, a row has the ⚙ for its sign-in details (the owner, Nov 19) and the arrow to its page.
  { name: "A tile keeps one button: Open, or Start when stopped, beside its ⋯; a click on the tile opens its page", screen: 'status', run: async (page) => {
    await findApp(page, '');
    const row = (name) => `#statusPart .cattile:has(.catname:text-is("${name}"))`;
    await page.waitForSelector(`${row('Vikunja')} .catbtn button:text-is("Open")`, { timeout: 5000 });
    await page.waitForSelector(`${row('Mealie')} .catbtn button:text-is("Start")`);
    const extra = await page.evaluate(() => [...document.querySelectorAll('#statusPart .cattile:not(.toadd)')].flatMap((t) => {
      const buttons = [...t.querySelectorAll('button')].filter((b) => !b.classList.contains('catmore'));
      return buttons.length > 1 ? [`${t.querySelector('.catname').textContent}: ${buttons.map((b) => b.textContent.trim()).join(', ')}`] : [];
    }));
    if (extra.length) throw new Error('more than one button on a tile: ' + extra.slice(0, 5).join('; '));
    await page.click(`${row('Vikunja')} .catbtn button`);
    if (!/todo\.|vikunja|localhost/.test((await page.evaluate(() => window.__MOCK.opened)) || '')) throw new Error('Open did not open the app');
    if (await page.isVisible('#app.screen.active')) throw new Error('Open went to the page');
    await page.click(`${row('Vikunja')} .catline`);
    await page.waitForSelector('#app.screen.active h1:text-is("Vikunja")', { timeout: 5000 });
  } },
  { name: "An app's settings: Nightly updates and Tell me if it stops switch at once, and say so", screen: 'app:vikunja', mock: { settingDelay: 600 }, run: async (page) => {
    const sw = (label) => `#appSettings input.switch[aria-label="${label}"]`;
    await page.waitForSelector('#appSettings:has-text("In the nightly backup")', { timeout: 5000 });
    if (!(await page.isChecked(sw('Nightly updates'))) || !(await page.isChecked(sw('Tell me if it stops')))) throw new Error('a switch starts off');
    // Vikunja can't be published: no Reach it away from home.
    if (await page.$(sw('Reach it away from home'))) throw new Error('Vikunja shows the reach switch');
    await page.click(sw('Nightly updates'));
    if (await page.isChecked(sw('Nightly updates'))) throw new Error('the switch did not move at once');
    await page.waitForSelector('#appSettings .grow:has(strong:text-is("Nightly updates")):has-text("Held")', { timeout: 300 });
    await page.waitForSelector(`${sw('Nightly updates')}:not([disabled])`, { timeout: 5000 });
    await page.click(sw('Tell me if it stops'));
    await page.waitForSelector('#appSettings:has-text("Shown on Home only")', { timeout: 300 });
    if (await page.locator('#appSettings :text("without an alert")').count()) throw new Error('the old words are still under Tell me if it stops');
    await page.waitForSelector(`${sw('Tell me if it stops')}:not([disabled])`, { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['vikunja', 'updates', false], ['vikunja', 'alerts', false]])) throw new Error('set ' + JSON.stringify(set));
    // Status says so too, once read again: the page's own line.
    await page.waitForSelector('#app :text("Its updates are held")', { state: 'attached', timeout: 5000 });
    if (await page.isChecked(sw('Nightly updates'))) throw new Error('the switch went back after Status was read');
  } },
  // Home only: a public app's Reach it away from home switch, on its page only (not on Vikunja, which can't be
  // published: the settings case checks that); off says home only at once and is the setting "away".
  { name: "An app's reach: Reach it away from home shows on a public app and turns it home only", screen: 'app:paperless', mock: { settingDelay: 600 }, run: async (page) => {
    const sw = `#appSettings input.switch[aria-label="Reach it away from home"]`;
    await page.waitForSelector(sw, { timeout: 5000 });
    if (!(await page.isChecked(sw))) throw new Error('a public app reached away starts off');
    await page.waitForSelector('#appSettings:has-text("Opens anywhere through your Cloudflare tunnel")');
    await page.click(sw);
    if (await page.isChecked(sw)) throw new Error('the switch did not move at once');
    await page.waitForSelector('#appSettings:has-text("Home only: it opens on your home Wi-Fi")', { timeout: 300 });
    await page.waitForSelector(`${sw}:not([disabled])`, { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['paperless', 'away', false]])) throw new Error('set ' + JSON.stringify(set));
    if (await page.isChecked(sw)) throw new Error('the switch went back after Status was read');
    const reach = await page.evaluate(() => window.__MOCK.status.apps.find((a) => a.id === 'paperless').reach);
    if (reach !== 'home') throw new Error('Status says ' + reach);
  } },
  // The owner, Nov 29: Vaultwarden's Address said "on the internet through the Cloudflare Tunnel" above its Reach it away
  // from home switched off (Home only). Both read the app's real reach: away, both say the internet; home only, neither.
  { name: "An app's Address and its Reach it away from home always agree", screen: 'app:paperless', run: async (page) => {
    const sw = `#appSettings input.switch[aria-label="Reach it away from home"]`;
    await page.waitForSelector(sw, { timeout: 5000 });
    const said = () => page.evaluate(() => document.querySelector('#app .facts')?.textContent || '');
    if (!(await page.isChecked(sw)) || !(await said()).includes('Also on the internet')) throw new Error('away: ' + (await said()));
    await page.click(sw);
    await page.waitForFunction(() => !/on the internet/.test(document.querySelector('#app .facts')?.textContent || ''), null, { timeout: 5000 })
      .catch(async () => { throw new Error('home only, yet the Address says ' + (await said())); });
    if (await page.isChecked(sw)) throw new Error('the switch is on');
    // The owner, Dec 1: home only is the usual case, and says nothing.
    if (/private network|internet/.test(await said())) throw new Error('home only: ' + (await said()));
  } },
  // An update window per app: Only on Sundays under Nightly updates, said at once; one set to other days from the
  // CLI says those days, and a held app has no window to choose.
  { name: "An app's update window: Only on Sundays, and the days the CLI set", screen: 'app:vikunja', mock: { settingDelay: 600 }, run: async (page) => {
    const sw = (label) => `#appSettings input.switch[aria-label="${label}"]`;
    await page.waitForSelector(sw('Only on Sundays'), { timeout: 5000 });
    if (await page.isChecked(sw('Only on Sundays'))) throw new Error('an app with no window starts on Sundays only');
    if (await page.locator('#appSettings :text("Every night")').count()) throw new Error('"Every night" is still said under Nightly updates');
    await page.click(sw('Only on Sundays'));
    if (!(await page.isChecked(sw('Only on Sundays')))) throw new Error('the switch did not move at once');
    await page.waitForSelector('#appSettings:has-text("On Sundays only")', { timeout: 300 });
    await page.waitForSelector(`${sw('Only on Sundays')}:not([disabled])`, { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['vikunja', 'sundays', true]])) throw new Error('set ' + JSON.stringify(set));
    if (!(await page.isChecked(sw('Only on Sundays')))) throw new Error('the switch went back after Status was read');
    // Days set from the CLI (homelab updates days vikunja sat+sun): the switch names them, and off is every night.
    await page.evaluate(() => { const M = window.__MOCK; M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, updateDays: ['sat', 'sun'] } : a)) }; });
    await page.click(sw('Tell me if it stops')); // a change reads Status again
    await page.waitForSelector(sw('Only on Saturdays and Sundays'), { timeout: 5000 });
    await page.waitForSelector('#appSettings:has-text("On Saturdays and Sundays only")');
    // Held: no window to choose.
    await page.click(sw('Nightly updates'));
    await page.waitForSelector('#appSettings .grow:has(strong:text-is("Nightly updates")):has-text("Held")', { timeout: 300 });
    if (await page.locator(sw('Only on Saturdays and Sundays')).count()) throw new Error('a held app still offers its days');
  } },
  { name: "A stopped app's nightly updates can be held too", screen: 'app:vikunja', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    const sw = '#appSettings input.switch[aria-label="Nightly updates"]';
    await page.waitForSelector(`${sw}:not([disabled])`, { timeout: 5000 });
    await page.click(sw);
    await page.waitForSelector('#appSettings .grow:has(strong:text-is("Nightly updates")):has-text("Held")', { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['vikunja', 'updates', false]])) throw new Error('set ' + JSON.stringify(set));
  } },
  { name: "A setting that fails goes back and says why", screen: 'app:vikunja', mock: { settingError: 'another install or setup step is running' }, run: async (page) => {
    await page.click('#appSettings input.switch[aria-label="Tell me if it stops"]', { timeout: 5000 });
    await page.waitForSelector('#error:has-text("another install or setup step is running"), .error:has-text("another install or setup step is running")', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#appSettings input.switch[aria-label="Tell me if it stops"]')?.checked === true, null, { timeout: 5000 });
  } },
  { name: "Remove an app: what it does first, a backup, then it goes", screen: 'app:vikunja', run: async (page) => {
    await page.click('#appMore button:has-text("Remove Vikunja…")', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Remove Vikunja")', { timeout: 5000 });
    await page.waitForSelector('#cliLog:has-text("App data on disk is kept")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.homelabRan)).length !== 1) throw new Error('it ran before the confirm');
    await page.click('#cliActions button:has-text("Back up and remove")');
    await page.waitForSelector('#cliActions button:has-text("Close")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Not running")', { timeout: 5000 });
  } },
  { name: "A stopped app's page offers Start, and uses nothing", screen: 'app:mealie', run: async (page) => {
    await page.waitForSelector('#app h1:text-is("Mealie")', { timeout: 5000 });
    await page.waitForSelector('#app .pill.warn:has-text("Stopped")');
    await page.waitForSelector('#app .tile:has-text("Memory") .value:has-text("—")');
    await page.waitForSelector('#app .tile:has-text("Memory"):has-text("Not running")');
    if (await page.locator('#app .tile:has-text("Uses now")').count()) throw new Error('"Uses now" is still a tile');
    if (await page.isVisible('#app button:text-is("Restart")')) throw new Error('Restart on a stopped app');
    await page.click('#app button:text-is("Start")');
    await page.waitForSelector('#app .pill.ok:has-text("Running")', { timeout: 5000 });
  } },
  { name: 'Restart an app', screen: 'app:vikunja', mock: { actionDelay: 600 }, run: async (page) => {
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Restarting…")', { timeout: 2000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the row now');
    await page.waitForSelector('#app .pill.ok:has-text("Running")', { timeout: 5000 });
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
      const menuBox = await page.locator(menu).boundingBox(), settings = await page.locator('nav > button[data-screen="settings"]').boundingBox();
      if (menuBox.y <= tops[0] || (screen !== 'finances' && settings.y < menuBox.y + menuBox.height)) throw new Error(`on ${screen}, the menu is not between the icons and Settings`);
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
    await page.click('#shellNav button.crumb:text-is("Home")');
    await page.waitForSelector('#status.screen.active', { timeout: 3000 });
    await page.waitForSelector('#statusSide [aria-current="page"][data-key="overview"]', { timeout: 3000 });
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
      await page.waitForSelector(`#storePlan #plan:has-text("${first.name}")`, { timeout: 5000 });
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
    if (!(await page.$('#statusPart .cattile.addown'))) throw new Error('no Add your own app on your own apps');
  } },
  // Analytics (the owner, Nov 25): second in Status' menu; Processor, Memory and Drives drawn in every state (a dash before
  // the first read), the timeline once samples come, and each app's use heaviest first, 8 then Show all.
  { name: 'Status: Analytics has its three cards before and after a read, and each app heaviest first', screen: 'status', mock: { usageSeries }, run: async (page) => {
    // The page's clock, from a fresh load: Status samples every 10 seconds.
    await page.clock.install();
    await page.reload();
    await page.waitForSelector('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    const keys = await page.$$eval('#statusSide .finmenuitem', (bs) => bs.map((b) => b.dataset.key));
    if (keys[2] !== 'analytics') throw new Error('the menu: ' + keys.join(', '));
    await page.click('#statusSide button[data-key="analytics"]');
    await page.waitForSelector('#statusPart .antpage h1:text-is("Analytics")', { timeout: 5000 });
    for (const id of ['antCpu', 'antMem', 'antDisk', 'antApps']) if (!(await page.isVisible('#' + id))) throw new Error(`no ${id}`);
    // The timeline once samples come: no card for it before.
    if (await page.locator('#antTime').count()) throw new Error('a timeline card before any samples');
    const tops = await page.$$eval('.anttiles > .card', (cs) => cs.map((c) => [Math.round(c.getBoundingClientRect().top), Math.round(c.getBoundingClientRect().height)]));
    if (new Set(tops.map((t) => t.join())).size !== 1) throw new Error('the three cards differ in place or height: ' + JSON.stringify(tops));
    await page.clock.runFor(65000);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    const mem = await page.$$eval('#antApps tbody tr', (rs) => rs.map((r) => r.querySelector('.antmem').textContent));
    const bytes = (t) => parseFloat(t) * (/GB/.test(t) ? 1e3 : 1);
    for (let i = 1; i < mem.length; i++) if (bytes(mem[i]) > bytes(mem[i - 1])) throw new Error('not heaviest first: ' + mem.join(', '));
    if (!/\d/.test(await page.textContent('#antCpu .antfig'))) throw new Error('no processor figure after a read');
    await page.click('#statusSide button[data-key="overview"]');
    await page.waitForSelector(homeRows, { state: 'visible', timeout: 5000 });
  } },
  // Analytics on the web page (the owner, Nov 26: it "breaks on the web page"): Usage is a phone call, so the figures
  // and each app's use come every 10 seconds as on the computer, not a dash between Status' minutely reads.
  { name: "The web page's Analytics: the processor and each app's use, read every 10 seconds", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries }, run: async (page) => {
    await page.setViewportSize({ width: 1100, height: 760 });
    await page.clock.install();
    await page.reload();
    await page.waitForSelector('#statusSide button[data-key="analytics"]', { state: 'visible', timeout: 5000 });
    await page.click('#statusSide button[data-key="analytics"]');
    await page.waitForSelector('#statusPart .antpage h1:text-is("Analytics")', { timeout: 5000 });
    await page.clock.runFor(35000);
    await page.waitForSelector('#antApps tbody tr', { timeout: 5000 });
    if (!/\d/.test(await page.textContent('#antCpu .antfig'))) throw new Error('no processor figure');
    const refused = await page.evaluate(() => window.__MOCK.refused || []);
    if (refused.includes('Usage')) throw new Error('the phone was refused Usage');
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
    await page.waitForSelector('#statusPart .catpage h2:has-text("On the server")', { timeout: 5000 });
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
    await page.waitForSelector('#statusPart .catpage h2:has-text("On the server")', { timeout: 5000 });
    const across = await page.$$eval('#statusPart .cattiles:first-of-type > li', (els) => new Set(els.slice(0, 2).map((e) => Math.round(e.getBoundingClientRect().top))).size);
    if (across !== 1) throw new Error('not two across on a phone');
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="overview"]');
    await page.waitForSelector('#statusPart .ovcards, #tiles', { state: 'visible', timeout: 5000 });
    if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)) throw new Error('the page scrolls sideways');
  } },
  // From an app's page, a pick in Status' menu goes to that page (the owner, Nov 25: it "just stalls out"), the one it
  // came from too; a tile's ⋯ menu opens whole and on top of the tiles beside it.
  { name: "Status' menu from an app's page goes there, and a tile's ⋯ menu shows whole", screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    await page.click('#statusPart .cattile:not(.toadd) .catname');
    await page.waitForSelector('#app.active', { timeout: 5000 });
    await page.click('#statusSide button[data-key="media"]');
    await page.waitForSelector('#status.active #statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
    await page.click('#statusPart .cattile:not(.toadd) .catname');
    await page.waitForSelector('#app.active', { timeout: 5000 });
    await page.click('#statusSide button[data-key="security"]');
    await page.waitForSelector('#status.active #statusPart .catpage h1:text-is("Security")', { timeout: 5000 });
    await page.click('#statusPart .cattile:not(.toadd) .catmore');
    const item = page.locator('.rowmenu [role=menuitem]').first();
    await item.waitFor({ timeout: 3000 });
    const r = await item.boundingBox();
    const hit = await page.evaluate(([x, y]) => !!document.elementFromPoint(x, y)?.closest('.rowmenu'), [r.x + r.width / 2, r.y + r.height / 2]);
    if (!hit) throw new Error("the ⋯ menu is behind something");
  } },
  // A stopped app (Mealie, in the preview's state): an amber dot by its category's count, and its tile's Start.
  { name: "Status: a stopped app puts an amber dot by its category, and its tile says Start", screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusSide button[data-key="household"] .sidedot', { timeout: 5000 });
    const dots = await page.$$eval('#statusSide .sidedot', (els) => els.map((e) => e.closest('button').dataset.key));
    if (dots.join() !== 'household') throw new Error('amber dots on: ' + dots.join(', '));
    await page.click('#statusSide button[data-key="household"]');
    await page.waitForSelector('#statusPart .cattile[data-app="mealie"] button:has-text("Start")', { timeout: 5000 });
    const line = await page.textContent('#statusPart .cattile[data-app="mealie"] .catline');
    if (!/^Stopped/.test(line)) throw new Error('its line: ' + line);
  } },
  // Jellyfin, the Mac's own app: its tile says how long it's been up, as every container's does (the owner, Nov 28).
  { name: "Home: a native app's tile says how long it's been up, as the others do", screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile[data-app="jellyfin"] .catline', { timeout: 5000 });
    const line = await page.textContent('#statusPart .cattile[data-app="jellyfin"] .catline');
    if (line.trim() !== 'Up 4 days') throw new Error("Jellyfin's line: " + line);
  } },
  // Proper breadcrumbs and back buttons (the owner, Nov 23): a page under another leads with where it sits, each step a
  // link, and a round back button to the step above, named for a screen reader; on the phone's page, the back button
  // with the step above's name.
  { name: "Breadcrumbs: an app's page, an account's and a card's say where they sit, and go back up", screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    // An app's page from its tile on All apps (every app is there, the owner, Dec 4).
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#shellNav .crumbs', { timeout: 5000 });
    const trail = async () => (await page.textContent('#shellNav .crumbs ol')).replace(/\s*›\s*/g, ' › ').trim();
    if ((await trail()) !== 'Home › All apps › Vikunja') throw new Error(`the app's page: ${await trail()}`);
    // Back, through where the window has been, named with where it goes and its shortcut.
    if (!(await page.getAttribute('#shellNav button.back', 'aria-label')).startsWith('Back to Home (')) throw new Error('the back button is not named');
    if ((await page.getAttribute('#shellNav .crumbs [aria-current="page"]', 'aria-current')) !== 'page') throw new Error('the page itself is not marked');
    await page.click('#shellNav .crumbs button.crumb:text-is("Home")');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    // An account's page, under Accounts (opened from Net worth): the back button goes back where it came from.
    await page.click('nav button[data-screen="finances"]');
    await finTab(page, 'Net worth', { timeout: 5000 });
    await page.click('#finRoot .finbody li:has(strong:text-is("Chase Checking")) .rowopen', { timeout: 5000 });
    await page.waitForSelector('#shellNav .crumbs', { timeout: 5000 });
    if ((await trail()) !== 'Accounts › Chase Checking') throw new Error(`the account's page: ${await trail()}`);
    await page.keyboard.press('Tab');
    await page.focus('#shellNav button.back');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finMenu [aria-current="page"]:has-text("Net worth")', { timeout: 5000 });
    if (await page.isVisible('#finRoot .fx-account')) throw new Error('the back button did not leave the account');
  } },
  // Every page of Home but its overview opens with the same breadcrumbs, Home › the page, and Home goes back to the
  // overview (the owner, Nov 28: Analytics and Subscriptions had none, a category's page and Backups had Status').
  { name: "Breadcrumbs: every page of Home says Home › the page, and goes back", screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    const trail = async () => (await page.textContent('#shellNav .crumbs ol')).replace(/\s*›\s*/g, ' › ').trim();
    for (const [key, name] of [['analytics', 'Analytics'], ['subscriptions', 'Subscriptions'], ['backups', 'Backups'], ['media', 'Media']]) {
      await page.click(`#statusSide button[data-key="${key}"]`, { timeout: 5000 });
      await page.waitForSelector(`#shellNav .crumbs [aria-current="page"]:has-text("${name}")`, { timeout: 5000 });
      if ((await trail()) !== `Home › ${name}`) throw new Error(`${name}: ${await trail()}`);
      await page.click('#shellNav .crumbs button.crumb:text-is("Home")');
      await page.waitForSelector('#statusSide [aria-current="page"][data-key="overview"]', { timeout: 5000 });
    }
    // The overview has the same bar (the owner, Nov 29: on every screen), saying just where it is.
    if ((await trail()) !== 'Home') throw new Error('the overview\'s bar says ' + (await trail()));
  } },
  { name: "Breadcrumbs on the phone: the back button says where it goes", screen: 'status', phone: ['companion', 'finances'], mock: { statusOpen: '' }, run: async (page) => {
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
    if ((await page.textContent('#shellNav button.back')).trim() !== 'Home') throw new Error(`the phone's back: ${await page.textContent('#shellNav button.back')}`);
    if (await page.isVisible('#shellNav .crumbs ol')) throw new Error('the trail shows on the phone');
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
