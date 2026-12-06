// Home's smokes: Home's overview: its cards and warnings, Fix it, a crash, the runtime down, Status as it is read.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { hoursAgo, phoneMethods } from '../fixtures/base.mjs';
import { crashed, dnsUnreached, fillingDisks, host, setup, status, stoppedByItself, watchdog } from '../fixtures/home.mjs';
import { backendCalls, diffCalls } from '../fixtures/browser.mjs';
import { findApp, homeRows, openAppPage, pickScreen, tileWords, toBackups, toSetup, toStatusPart } from '../fixtures/steps.mjs';
import { finAdd } from '../fixtures/steps-finances.mjs';

export const homeOverviewSmokes = [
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
  { name: 'Home on a phone: Pause updates stays in This machine, which has no More…', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#statusMachine button:has-text("updates")', { timeout: 5000 });
  } },
  { name: 'Status lines up: More… beside Update apps, and every category name in one column', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 5000 });
    const [update, more] = await Promise.all(['#updateAll', '#statusMore'].map((s) => page.locator(s).boundingBox()));
    if (Math.abs(update.y - more.y) > 1 || Math.abs(update.height - more.height) > 1) throw new Error(`Update apps ${JSON.stringify(update)}, More… ${JSON.stringify(more)}`);
    const lefts = await page.$$eval('#statusPanelCard .ovname', (els) => els.map((e) => Math.round(e.getBoundingClientRect().left)));
    if (new Set(lefts).size > 2) throw new Error(`category names start at ${lefts.join(', ')}`);
  } },
  { name: 'On a phone, Status’ menu names All apps while it shows, and Overview again after', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.evaluate(() => window.__emit('navigate', 'choose'));
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("All apps")', { timeout: 5000 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="overview"]');
    await page.waitForSelector('#statusChips .sidedropbtn:has-text("Overview")', { timeout: 5000 });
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
  { name: "The computer's Status doesn't repeat Setup's steps", screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 5000 });
    if (await page.isVisible('#setupOnStatus')) throw new Error("Setup's steps on the computer's Status");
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
  { name: 'A homelab with no apps yet: Status says to choose some, with no empty list', screen: 'status', mock: { status: { ...status, apps: [], savings: 0 } }, run: async (page) => {
    await page.waitForSelector('#statusEmpty:has-text("No apps yet")', { timeout: 5000 });
    for (const sel of ['#tiles .tile', '#status table.grouped', '#statusAll']) if (await page.isVisible(sel)) throw new Error(`${sel} shows with no apps`);
    await page.click('#statusEmpty button:text-is("Find an app")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    // With no apps yet, the starter sets are there to start from.
    await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 });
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
  { name: 'Paused on battery', screen: 'status', mock: { status: { ...status, batteryPaused: ['navidrome'], apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#statusNote:has-text("On battery: 1 app paused")', { timeout: 5000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Paused on battery")');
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
  { name: 'Changed settings show, and Fix it applies them', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 });
    if (!(await tileWords(page, 'Vikunja')).includes('Its settings changed: Fix applies them')) throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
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
];
