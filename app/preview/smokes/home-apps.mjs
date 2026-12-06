// Home's smokes: an app's page and tile: start, stop, restart, remove, its log, its settings and sign-in details, menus and the palette.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { actionLog, host, pageMock, protection, qbit, sampleIcon, status, stoppedByItself, tinyIcon, usage, watchdog } from '../fixtures/home.mjs';
import { backendCalls, diffCalls } from '../fixtures/browser.mjs';
import { appTile, findApp, homeRows, openAppPage, tileWords, toStatusPart } from '../fixtures/steps.mjs';

export const homeAppsSmokes = [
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
  // A stopped app's week, with the watchdog running (Status's header says checks are on): not "once Setup turns it on",
  // but that the watchdog doesn't check it while it's stopped (Account 3's tester, task 2).
  { name: "A stopped app's week says it isn't checked while stopped, not to turn Setup on", screen: 'app:mealie', mock: { ...pageMock, watchdog }, run: async (page) => {
    await page.waitForSelector('.tile:has-text("This week"):has-text("The watchdog doesn\'t check it while it\'s stopped")', { timeout: 5000 });
    if (await page.isVisible('.tile:has-text("This week"):has-text("once Setup turns it on")')) throw new Error('it says to turn on what is on');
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
  { name: 'A phone allowed to make changes can restart, from the page', screen: 'app:vikunja', phone: ['companion', 'can-change'], run: async (page) => {
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the row now');
    if (!(await page.isVisible('#app button:has-text("Remove")'))) throw new Error('no Remove on a phone allowed to make changes (the computer has it)');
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
  { name: 'No Explain without a local model', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appLog .applog .line', { timeout: 5000 });
    if (await page.isVisible('#appLog button:has-text("Explain this")')) throw new Error('Explain shows without Ollama');
  } },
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
];
