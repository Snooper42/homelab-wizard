// Home's smokes: an app's tile and row: start, stop, restart, stopped apps, menus, pins and the command palette.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { actionLog, host, pageMock, protection, status, stoppedByItself, usage } from '../fixtures/home.mjs';
import { backendCalls, diffCalls, open } from '../fixtures/browser.mjs';
import { appTile, cardMark, findApp, homeRows, openAppPage, tileWords, toStatusPart } from '../fixtures/steps.mjs';

/** Mealie, updated yesterday, whose roll back was cut short. */
const halfRolled = { ...status, stopped: { mealie: { since: new Date().toISOString(), why: 'half' } }, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'stopped', halfPutBack: true, updatedAt: new Date(Date.now() - 864e5).toISOString() } : a)) };

export const homeAppsSmokes = [
  // Leaner on memory (the owner, Dec 19): a logo is decoded no bigger than it's drawn. All apps shows every logo; at
  // 1x each is the 96 px copy, on a Retina screen a tile's (64 pt) is the 192 px one and a small mark's the 96: never
  // the 512 px original, a megabyte each once decoded.
  { name: 'All apps decodes each logo no bigger than it draws it', screen: 'status', run: async (page) => {
    const tally = (p) => p.$$eval('img[src^="applogos/"]', (is) => is.map((i) => ({ src: i.currentSrc.replace(/^.*\/applogos\//, ''), w: Math.round(i.getBoundingClientRect().width), set: !!i.srcset })));
    const check = async (p, scale) => {
      await toStatusPart(p, 'find');
      await p.waitForSelector('#statusPart .cattile img[src^="applogos/"]', { timeout: 5000 });
      await p.waitForFunction(() => [...document.querySelectorAll('img[src^="applogos/"]')].every((i) => i.complete), null, { timeout: 5000 });
      const all = await tally(p);
      if (all.length < 20) throw new Error(`only ${all.length} logos on All apps`);
      const big = all.filter((l) => !/^(96|192)\//.test(l.src) || !l.set);
      if (big.length) throw new Error(`${scale}x: decoded at full size: ${big.slice(0, 3).map((l) => l.src).join(', ')}`);
      const blurry = all.filter((l) => l.w > 0 && parseInt(l.src) < l.w * scale);
      if (blurry.length) throw new Error(`${scale}x: a logo drawn bigger than its copy: ${blurry.slice(0, 3).map((l) => `${l.src} at ${l.w}px`).join(', ')}`);
      return all;
    };
    await check(page, 1);
    const scheme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
    const two = await open(page.context().browser(), { screen: 'status' }, { scheme, scale: 2 });
    try {
      const all = await check(two.page, 2);
      if (!all.some((l) => l.src.startsWith('192/'))) throw new Error('2x: no tile took the 192 px copy');
    } finally { await two.ctx.close(); }
  } },
  // The sheet is one for every command: sign-in details opened after Update apps show only themselves, never Update
  // apps' rows and "N up to date" (the owner, Dec 21: slskd's sign-in under AdGuard Home's "Updated ✓").
  { name: 'Sign-in details after Update apps: nothing of the update left in the sheet', screen: 'status',
    mock: { status: { ...status, apps: [...status.apps, { id: 'sonarr', name: 'Sonarr', state: 'running', health: 'healthy', url: 'http://localhost:8989' }] } }, run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliApps .updrows', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Close")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    await openAppPage(page, 'Sonarr');
    await page.click('#app.active .pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:has-text("Sonarr: sign-in details")');
    await page.waitForSelector('#cliActions .signin:has-text("Address")');
    const left = await page.evaluate(() => ({ rows: document.querySelectorAll('#cliApps *').length, plan: document.getElementById('cliPlan').checkVisibility(),
      words: /up to date|can’t check|Update ready|Updated/.test(document.getElementById('cliPanel').innerText) }));
    if (left.rows || left.plan || left.words) throw new Error('Update apps left in the sign-in sheet: ' + JSON.stringify(left));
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
    await page.waitForSelector(key + ' button.copied:has-text("✓ Copied")');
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
  { name: 'Open Jellyfin when it is not running', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'jellyfin' ? { ...a, state: 'not running', health: '' } : a)) } }, run: async (page) => {
    await findApp(page, '');
    await page.click('#statusPart .cattile:has(.catname:text-is("Jellyfin")) .catbtn button:has-text("Open")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.openedNative)) !== 'jellyfin') throw new Error('Jellyfin was not opened');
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
    // The Apps card's mark names it, and Household's row on the overview is amber.
    await cardMark(page, '#statusApps', 'Mealie: Stopped');
    await page.waitForSelector('#statusPanel .ovrow[data-key="household"] .pill.warn', { timeout: 3000 });
    if (!(await tileWords(page, 'Mealie')).includes('Stopped: it restarted 5 times in an hour')) throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    const mealie = await appTile(page, 'Mealie');
    if (!(await mealie.locator('.dot.bad').count())) throw new Error('stopped by the watchdog has no red dot');
    await mealie.locator('.catbtn button:text-is("Start")').waitFor({ timeout: 3000 });
  } },
  // A roll back cut short (the power, a crash): its data is half of each day, so nothing offers Start; Undo puts back what it held.
  { name: 'A roll back cut short: its tile and page say so and offer Undo, never Start', screen: 'status', mock: { statusOpen: '', status: halfRolled }, run: async (page) => {
    await cardMark(page, '#statusApps', 'Mealie: Stopped');
    if (!(await tileWords(page, 'Mealie')).includes('Stopped: its roll back was cut short')) throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    const mealie = await appTile(page, 'Mealie');
    await mealie.locator('.catbtn button:text-is("Undo")').waitFor({ timeout: 3000 });
    if (await mealie.locator('button:text-is("Start")').count()) throw new Error('its tile offers Start');
    await openAppPage(page, 'Mealie');
    await page.waitForSelector('.pagehead .stopnext:has-text("half old and half new. Undo the roll back puts back what it held before.")', { timeout: 5000 });
    if (await page.locator('#appPage button:text-is("Start"), #appPage button:text-is("Roll back")').count()) throw new Error('its page offers Start or Roll back');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/half-rolled-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('.pagehead button:text-is("Undo the roll back")');
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.acted) === '[["mealie","undo"]]', null, { timeout: 5000 });
  } },
  { name: 'A roll back cut short, on a phone: it says to undo it on the computer, with no button for it', screen: 'status', phone: ['companion', 'can-change'], mock: { statusOpen: '', status: halfRolled }, run: async (page) => {
    await openAppPage(page, 'Mealie');
    await page.waitForSelector('.pagehead .stopnext:has-text("half old and half new. Undo the roll back on the computer.")', { timeout: 5000 });
    if (await page.locator('#appPage button:text-is("Undo the roll back"), #appPage button:text-is("Start")').count()) throw new Error('a phone offers it');
  } },
  // An app that stopped by itself, not from the app: its row says when, and why when Docker knows (out of memory, an
  // error, a port taken), with a red dot, and the headline names it; one Docker gave no reason for says only when.
  // Its own row still offers Start.
  { name: 'Stopped by itself: its tile says when and why, and it needs a look', screen: 'status', mock: stoppedByItself(), run: async (page) => {
    await cardMark(page, '#statusApps', 'Mealie: Stopped');
    if (!(await tileWords(page, 'Mealie')).includes('Stopped at 3:12 AM: it ran out of memory')) throw new Error('Mealie says: ' + await tileWords(page, 'Mealie'));
    const mealie = await appTile(page, 'Mealie');
    if (!(await mealie.locator('.dot.bad').count())) throw new Error('an app that ran out of memory has no red dot');
    // One Docker gave no reason for says only when.
    if ((await tileWords(page, 'Vikunja')).replace(/\s+/g, ' ').trim() !== 'Stopped yesterday, 9:40 PM') throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
    await mealie.locator('.catbtn button:text-is("Start")').waitFor({ timeout: 3000 });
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
    const want = ['Open', 'Open on a phone', 'Copy address', 'Send to my phone ›', 'Restart', 'Stop', 'Stop for a while ›', 'Back up now', 'Tell me if it stops', 'Pin'];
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
    await page.waitForSelector('#finRoot .fx-topbar .fx-billview [aria-checked="true"]:text-is("List")', { timeout: 5000 });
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
    await page.waitForSelector('#finances.active #finRoot .fintabs .sidedropbtn:has-text("Recurring")', { timeout: 5000 });
    await page.evaluate(() => window.__emit('phone:open', { link: 'homelab://app/vikunja', title: 'Vikunja' }));
    await page.click('#undoNote button:text-is("Open")', { timeout: 5000 });
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 5000 });
    // Not one of the app's own pages: nothing shows.
    await page.evaluate(() => window.__emit('phone:open', { link: 'https://example.com', title: 'Somewhere' }));
    await page.waitForTimeout(300);
    if (await page.isVisible('#undoNote .undonote')) throw new Error('a link that is not the app\'s own showed');
  } },
  // A card whose data fails says so in two words, with its reason to copy; the cards beside it and the categories stay
  // (the owner, Dec 21: the three cards went, nothing in their place).
  ...[
    ['the backups fail to read', { backupsError: 'open ledger.json: permission denied' }, 'statusBackups', ['statusApps', 'statusMac'], /permission denied/],
    ['the machine fails to read', { healthFails: true }, 'statusMac', ['statusApps', 'statusBackups'], /the agent is not answering/],
    ['the watchdog says something unreadable', { watchdog: { lastRun: '2026-12-21T10:00:00Z', checks: 1, failing: [], pending: 0, daily: 'x' } }, 'statusApps', ['statusBackups', 'statusMac'], /TypeError/],
  ].map(([what, mock, bad, fine, why]) => ({ name: `Home's cards: when ${what}, that card alone says Can't read`, screen: 'status', mock, run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector(`#${bad} .antfig:text-is("Can’t read")`, { timeout: 8000 });
    // Its name beside its mark, as on the two others: it went to the far side.
    const gap = await page.$eval(`#${bad} .anthead`, (h) => h.querySelector('h2').getBoundingClientRect().left - h.firstElementChild.getBoundingClientRect().right);
    if (gap > 20) throw new Error(`the card's name is ${Math.round(gap)}px from its mark`);
    const reason = await page.getAttribute(`#${bad} .antfig`, 'title');
    if (!why.test(reason || '')) throw new Error(`the reason on hover: ${reason}`);
    if (await page.isVisible(`#${bad} :text("${reason.split('\n')[0]}")`)) throw new Error('the reason is spelled out in the card');
    await page.click(`#${bad} button:text-is("Copy details")`);
    await page.waitForSelector(`#${bad} button:text-is("Copied")`, { timeout: 2000 });
    for (const id of fine) {
      const said = await page.locator(`#${id} .antfig`).textContent({ timeout: 5000 });
      if (/Can’t read/.test(said)) throw new Error(`#${id} went with it: ${said}`);
    }
    if (await page.locator('#tiles .ovcard').count() !== 3) throw new Error('not three cards');
    if (await page.locator('#error:visible').count()) throw new Error('said on top of the page too');
    await page.waitForSelector(homeRows, { timeout: 8000 });
  } })),
  // Status fails after a good reading, then answers: the cards never leave a blank space, and come back by themselves
  // (they stayed away until the app restarted: the box was emptied behind Preact's back).
  { name: "Home's cards: with the apps' reading failing they say so, then come back without a restart", screen: 'status', run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusApps .antfig:has-text("running")', { timeout: 8000 });
    const again = (error) => page.evaluate((e) => { window.__MOCK.statusError = e; window.__emit('status:changed'); }, error);
    for (let round = 0; round < 2; round++) {
      await again('the container runtime is not running');
      await page.waitForSelector('#statusApps .antfig:text-is("Can’t read")', { timeout: 5000 });
      if (!(await page.isVisible('#statusApps button:text-is("Copy details")'))) throw new Error('no Copy details');
      if (await page.isVisible('#statusApps :text("running")')) throw new Error('the old count shows with the reading failed');
      if (!(await page.isVisible('#statusBackups .antfig')) || !(await page.isVisible('#statusMac .antfig'))) throw new Error('the other two cards went');
      await again('');
      await page.waitForSelector('#statusApps .antfig:has-text("running")', { timeout: 5000 });
      if (await page.locator('#tiles :text("Can’t read")').count()) throw new Error("still says Can't read after it answered");
      if (await page.locator('#tiles .ovcard:visible').count() !== 3) throw new Error('not three cards once it answered');
    }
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
    // With a srcset, naturalWidth is scaled to the size the page asked for, so
    // read the chosen file's own pixels.
    const marks = await page.$$eval('.palette [role=option] .brandicon', (bs) => Promise.all(bs.map(async (b) => {
      const img = b.querySelector('img'), box = b.getBoundingClientRect();
      const file = new Image();
      file.src = img?.currentSrc || img?.src || '';
      await file.decode().catch(() => {});
      return { src: img?.getAttribute('src') || '', natural: file.naturalWidth || 0, shown: Math.round(box.width) };
    })));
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
    for (const want of ['Open Navidrome', 'Navidrome’s page', 'Restart Navidrome', 'Stop Navidrome']) if (!nav.includes(want)) throw new Error(`"navid" offers no ${want}: ${nav.join(', ')}`);
    if (nav.some((o) => /logs?$/i.test(o))) throw new Error('it still offers the log: ' + nav.join(', '));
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
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:text-is("2 updates ready")', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:text-is("Update all")', { timeout: 5000 });
    // Its list, read once as data: nothing run until Update all.
    const ran = (await page.evaluate(() => window.__MOCK.homelabRan || [])).filter((r) => r !== 'backup');
    if (ran.length || (await page.evaluate(() => window.__MOCK.calls.UpdatePlan)) !== 1) throw new Error('ran: ' + ran.join());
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
    // A failure: the tile says so in red; its page says why, and offers no log.
    await page.waitForSelector(`${row} .catline.bad:has-text("Could not restart")`, { timeout: 5000 });
    await page.click(`${row} .catname`);
    await page.waitForSelector('#app .rowerr:has-text("Could not restart: port 9925 is taken by another program")', { timeout: 5000 });
    if (await page.locator('#app .rowerr button').count()) throw new Error('Details is still offered');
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
  { name: 'An app’s Restart waits its turn behind a running command, saying so, and the other rows stay usable', screen: 'status', mock: { homelabDelay: 2500, jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.click('#cliActions button:text-is("Hide")', { timeout: 5000 });
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    await findApp(page, '');
    const row = (name) => page.locator(`#statusPart .cattile:has(.catname:text-is("${name}"))`).first();
    // Every row's buttons are there to press while it runs.
    if (await row('Vaultwarden').locator('button:has-text("Open")').isDisabled()) throw new Error('the rows are held while the command runs');
    await row('Vaultwarden').click({ button: 'right' });
    await page.click('.rowmenu [role=menuitem]:has-text("Restart")', { timeout: 3000 });
    await row('Vaultwarden').locator('text=Waiting for “Updating apps” to finish').waitFor({ timeout: 3000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction || 0)) throw new Error('the restart ran beside the command');
    // Then it runs, in its turn.
    await page.waitForFunction(() => (window.__MOCK.calls.AppAction || 0) > 0, null, { timeout: 15000 });
  } },
  // As each system, and on the phone: the sheet's place is the same rule everywhere, so each must hold still.
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }], ['Linux', { platform: 'Linux x86_64' }]].map(([sys, mock]) => ({ name: `Update apps holds still, ${sys}: the window does not move as rows come, nothing to cancel while it runs, Status waits behind it`, screen: 'status', mock, run: async (page) => {
    // Fourteen apps, as an update of a whole homelab gives.
    // Each on the list as Update ready: only those have a row while their images are fetched.
    await page.evaluate(() => {
      const apps = window.__MOCK.catalog.apps.slice(0, 14);
      window.__MOCK.jobApps = { 'update-all': apps.map((a) => a.id) };
      window.__MOCK.updatePlan = { apps: apps.map((a) => ({ id: a.id, name: a.name, news: '', image: 'ready' })), held: [] };
    });
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    const top = () => page.evaluate(() => Math.round(document.getElementById('cliPanel').getBoundingClientRect().top));
    // The window slides in (sheet-in, .18s): measured before it settled, a slow runner read it a pixel off (73px, then
    // 72px; #631's CI, Nov 12). Its own animations finish first; then it must not move at all.
    await page.evaluate(() => Promise.all(document.getElementById('cliPanel').getAnimations().map((a) => a.finished)));
    const before = await top();
    const calls = await backendCalls(page);
    await page.click('#cliActions button:has-text("Update all")');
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
    await page.waitForSelector('#cliActions button:text-is("Done")', { timeout: 10000 });
    const after = await backendCalls(page);
    await page.click('#cliActions button:text-is("Done")');
    // Closed, Status catches up on what it missed.
    await page.waitForFunction((n) => (window.__MOCK.calls.StatusBoard || 0) > n, after.StatusBoard || 0, { timeout: 3000 });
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
    await page.waitForSelector('#appLog .problems li:has-text("No problems today")', { timeout: 5000 });
    if (await page.locator('#app .applog').count()) throw new Error('its log is on the page');
    await page.waitForSelector('#appPeople li:has-text("Anna Smith")', { timeout: 5000 });
    if (await page.isVisible('#appPeople li:has-text("Cleo Smith")')) throw new Error('someone who does not use Vikunja is listed');
    await page.click('#shellNav button.back');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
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
  // Its name slid under the bar with Home on it, cut in half; and "Running (native app)" is only Running (the owner, Dec 22).
  { name: "An app's page opens with its name clear of the bar, and Jellyfin only says Running", screen: 'status', run: async (page) => {
    const clear = async (what) => {
      await page.waitForTimeout(400);
      const [bar, top] = await page.evaluate((q) => [document.querySelector('.shellnav').getBoundingClientRect().bottom, document.querySelector(q).getBoundingClientRect().top], what);
      if (top < bar) throw new Error(`${what} is under the bar: ${Math.round(top)} above ${Math.round(bar)}`);
    };
    await page.setViewportSize({ width: 1024, height: 500 });
    await page.click('#statusSide button[data-key="media"]', { timeout: 5000 });
    await page.click('#statusPart .cattile[data-app="jellyfin"] .catname', { timeout: 5000 });
    await page.waitForSelector('#appPage .pagehead h1:text-is("Jellyfin")', { timeout: 5000 });
    await clear('#appPage .pagehead');
    const moved = await page.evaluate(() => document.querySelector('main').scrollTop);
    if (moved) throw new Error(`the page opened scrolled by ${moved}`);
    const pill = (await page.textContent('#appPage .titlerow .pill')).trim();
    if (pill !== 'Running · up 4 days') throw new Error('its state: ' + pill);
    if ((await page.textContent('body')).includes('native app)')) throw new Error('"(native app)" is still said');
    // Any jump inside a screen stops below the bar too.
    await page.evaluate(() => { document.querySelector('#appPage .pagehead').id = 'jump'; document.getElementById('jump').scrollIntoView({ block: 'start' }); });
    await clear('#jump');
  } },
];
