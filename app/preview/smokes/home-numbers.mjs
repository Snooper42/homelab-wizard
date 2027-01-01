// Home's smokes: the numbers on Home, Library and Backups, put right with one click (status/clearNumbers.tsx).
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { tidyHistory } from '../fixtures/steps-library.mjs';
import { hoursAgo } from '../fixtures/base.mjs';
import { backups, status, watchdog } from '../fixtures/home.mjs';
import { finances } from '../fixtures/finances.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { tidy } from '../fixtures/library.mjs';

const well = { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) };
/** A failing check no job puts right. */
// The owner's drive Hobbies, kept by the first folder on it (it showed as "photos · Getting full"), and the computer's own.
export const fullDisks = { ...watchdog, failing: [
  { name: 'disk space (photos)', shown: 'Hobbies', problem: '/Volumes/Hobbies holds photos, media, 18 GB free of 4.0 TB (0%)', since: hoursAgo(3) },
  { name: 'disk runway (homelab folder)', shown: "This Mac's disk", problem: 'the disk with homelab folder is filling by about 4.0 GB a day', since: hoursAgo(2) }] };
export const numbersWatchdog = { ...watchdog, failing: [{ name: 'crowdsec bouncer', problem: 'no pull for 9 minutes', since: hoursAgo(0.3) }] };
export const proxied = { ...well, apps: [...well.apps.filter((a) => a.id !== 'nginx-proxy-manager'), { id: 'nginx-proxy-manager', name: 'Nginx Proxy Manager', state: 'running', health: 'healthy', repeating: 'Certificate not renewed' }] };
export const needsWatchdog = { ...watchdog, failing: [
  { name: 'log (Nginx Proxy Manager)', problem: 'Certificate not renewed, 24 times since Thu 1:46 AM', since: hoursAgo(3) },
  { name: 'website certificate', problem: 'the certificate runs out in 12 days', since: hoursAgo(3) },
  { name: 'duplicati Homelab Photos', problem: 'the last run failed: the folder does not exist', since: hoursAgo(3) }] };
const lostDrive = { ...watchdog, failing: [{ name: "apps' drive", problem: "Navidrome, beets can't read it: quit OrbStack and open it again", since: hoursAgo(0.3) }] };
const picture = async (page, name) => { if (!process.env.SMOKE_SHOTS) return; await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/${name}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };
const needsList = async (page, n) => { await number(page, 'statusCount', n); await page.click('#statusCount'); await page.waitForSelector('#numbersSheet li', { timeout: 8000 }); };
const number = (page, id, want) => page.waitForFunction(([i, w]) => document.getElementById(i).textContent.trim() === w, [id, want], { timeout: 8000 });
const oldCopy = { ...backups, stale: 1, plainExports: [], copies: backups.copies.map((c) => (c.id === 'mealie' ? { ...c, app: '', state: 'stale' } : { ...c, state: c.state === 'stale' ? 'fresh' : c.state })) };
// The new music library swapped in, its check not passed, with one download only you can place and one still coming in.
const swappedIn = (more) => ({ ...tidy, checks: [], libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped', ...more } : l)),
  needs: [{ path: '/Users/you/Downloads/stuff', name: 'stuff', kind: '', why: "Couldn't tell what it is" }, { path: '/Users/you/Downloads/Dune.Part.Two.2024', name: 'Dune.Part.Two.2024', kind: 'movies', why: 'still downloading', waiting: true }] });
const iPad = (page) => page.setViewportSize({ width: 1210, height: 834 });
const backupsNumber = '#statusSide button[data-key="backups"] .count';

export const domainNear = { ...watchdog, failing: [
  { name: 'domain registration', problem: 'example.com runs out on Mar 3: renew it where you bought it, unless it renews by itself there', since: hoursAgo(3) },
  { name: 'duplicati Homelab Photos', problem: 'the last run failed: the folder does not exist', since: hoursAgo(3) }] };
export const homeNumbersSmokes = [
  { name: "The numbers: a domain about to run out says when and what to do, and opens its setting", screen: 'status', mock: { status: well, watchdog: domainNear }, run: async (page) => {
    await needsList(page, '2');
    const row = page.locator('#numbersSheet li:has-text("Domain")');
    const said = (await row.innerText()).replace(/\s+/g, ' ');
    if (!said.includes('Runs out Mar 3: renew it where you bought it') || said.includes('unless')) throw new Error('it says ' + said);
    await picture(page, 'domain-near');
    await row.locator('button').first().click();
    await page.waitForSelector('#setting-HOMELAB_DOMAIN:not([hidden])', { state: 'visible', timeout: 5000 });
  } },
  // The owner, Dec 23: "a global one click to run the necessary script to fix to have them disappear. I hate badge icons."
  { name: "The numbers: a click on Home's runs Fix it at once, and both go", screen: 'status', mock: { status: { ...well, apps: well.apps.map((a, i) => (i ? a : { ...a, health: 'unhealthy' })) },
    fixPlan: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: well.apps[0].id, name: well.apps[0].name }] }] }, fixPlanAfter: { runtime: true, items: [] } }, run: async (page) => {
    await number(page, 'statusCount', '1');
    await page.evaluate((s) => { window.__MOCK.status = s; }, well);
    await page.click('#statusCount');
    await page.waitForSelector('#cliTitle:has-text("Fixed")', { timeout: 8000 });
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 5000 });
    await number(page, 'statusCount', '');
    if (await page.isVisible('#numbersSheet')) throw new Error('a list with nothing on it');
  } },
  { name: "The numbers: a click on Backups' makes a new copy, and it goes", screen: 'backups', phone: ['companion', 'can-change'], mock: { status: well, backups: oldCopy }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 }); // an iPad's page: only Home's number shows on the Mac
    await number(page, 'backupsCount', '1');
    await page.click('nav button[data-screen="status"]');
    await page.waitForSelector(backupsNumber, { timeout: 8000 });
    await page.evaluate((b) => { window.__MOCK.backups = { ...b, stale: 0, copies: b.copies.map((c) => ({ ...c, state: 'fresh' })) }; }, oldCopy);
    await page.click(backupsNumber);
    await page.waitForFunction((s) => !document.querySelector(s), backupsNumber, { timeout: 8000 });
    if (!(await page.isVisible('#status.screen.active'))) throw new Error('it left Home');
  } },
  { name: "The numbers: a click on Library's checks the new library, in place", screen: 'tidy', phone: ['companion', 'can-change'], mock: { status: well, tidy: { ...tidy, checks: [], libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped' } : l)) } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 }); // an iPad's page: only Home's number shows on the Mac
    await number(page, 'tidyCount', '1');
    await page.click('nav button[data-screen="status"]');
    await page.evaluate(() => { const M = window.__MOCK; M.tidyAfter = { 'music verify': { tidy: { ...M.tidy, libraries: M.tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'verified' } : l)) } } }; });
    await page.click('#tidyCount');
    await number(page, 'tidyCount', '');
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs) !== '[["music","verify",[],false]]') throw new Error(JSON.stringify(runs));
    if (!(await page.isVisible('#status.screen.active'))) throw new Error('it left Home');
  } },
  // The owner, Dec 23: "It's not immediately clear to me how to fix these 4 badge icons". The number is the same in both
  // places, counts nothing that sorts itself, and opens the list its buttons are on.
  { name: "The numbers: Library's and Overview's agree, and Overview's opens what it counts", screen: 'tidy', phone: ['companion', 'can-change'], mock: { status: well, folded: true, tidy: swappedIn() }, run: async (page) => {
    await iPad(page);
    await number(page, 'tidyCount', '2');
    const over = page.locator('#tidyMenu button[data-tab="overview"]');
    if ((await over.locator('.count, .total').first().textContent()).trim() !== '2') throw new Error('Overview counts otherwise');
    if (await page.isVisible('#tidyNeeds li')) throw new Error('open before it was asked');
    await over.click();
    await page.waitForSelector('#tidyNeeds li:has-text("stuff")', { timeout: 5000 });
    if (await page.locator('#tidyNeeds h3:text-is("Waiting")').count()) throw new Error('what sorts itself is still under Needs you');
    await assertCleanLayout(page);
    await tidyHistory(page);
    await page.waitForSelector('#tidyWaits li', { timeout: 5000 });
    await assertCleanLayout(page);
  } },
  { name: "The numbers: a check with nothing left to compare is over, and says no error", screen: 'tidy', phone: ['companion', 'can-change'], mock: { status: well, tidy: { ...swappedIn(), needs: [] } }, run: async (page) => {
    await iPad(page);
    await number(page, 'tidyCount', '1');
    await page.evaluate(() => { const M = window.__MOCK; M.tidyFails = { 'music verify': 'There is no backup of your originals' }; M.tidy = { ...M.tidy, libraries: M.tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'freed' } : l)) }; });
    await page.click('#tidyCount');
    await number(page, 'tidyCount', '');
    if (await page.locator('.toast:visible, #error:visible, [role=alert]:visible').count()) throw new Error('it says something is wrong');
    if (await page.isVisible('#numbersSheet')) throw new Error('a list with nothing on it');
  } },
  { name: "The numbers: songs found short are said, and not looked for again", screen: 'tidy', phone: ['companion', 'can-change'], mock: { status: well, tidy: { ...swappedIn({ last: { verify: { action: 'verify', ok: false, exit: 1, at: hoursAgo(1), result: { missing: 3 } } } }), needs: [] } }, run: async (page) => {
    await iPad(page);
    await number(page, 'tidyCount', '1');
    await page.click('#tidyCount');
    await page.waitForSelector('#numbersSheet li:has-text("3 songs short")', { timeout: 5000 });
    if ((await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) !== 0) throw new Error('it ran the same check again');
    await page.click('#numbersSheet button:text-is("Open")');
    await page.waitForSelector('#tidyNeeds.open', { timeout: 5000 });
  } },
  { name: 'The numbers: what no job puts right is listed, and Hide keeps it away until something new', screen: 'status', mock: { status: well, watchdog: numbersWatchdog }, run: async (page) => {
    await number(page, 'statusCount', '1');
    await page.click('#statusCount');
    await page.waitForSelector('#numbersSheet li:has-text("CrowdSec"):has-text("Not blocking") button:text-is("Open")', { timeout: 8000 });
    await page.click('#numbersSheet button:text-is("Hide the number")');
    await page.waitForSelector('#numbersSheet', { state: 'hidden', timeout: 2000 });
    await number(page, 'statusCount', '');
    await page.evaluate((w) => window.__emit('status:changed', { status: { ...w, apps: w.apps.map((a, i) => (i ? a : { ...a, health: 'unhealthy' })) } }), well);
    await number(page, 'statusCount', '2');
  } },
  // The owner's PC, Dec 26: an app whose https address was never made. The watchdog makes it; one it can't is one press here.
  { name: 'The numbers: apps that don’t open at their secure address are put right from the row', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: { ...needsWatchdog, failing: [{ name: 'app addresses', problem: 'Uptime Kuma: no secure address yet, so a browser can’t open it. Set up the domain again in Setup' }] }, checkNow: { ...needsWatchdog, failing: [] }, homelabDelay: 500 }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 }); // an iPad
    await needsList(page, '1');
    const row = '#numbersSheet li:has-text("Secure addresses")';
    if (!/Uptime Kuma: no secure address/.test(await page.getAttribute(`${row} .muted`, 'title'))) throw new Error('which app is not on hover');
    if (/app addresses|domain/i.test(await page.innerText('#numbersSheet'))) throw new Error('it talks of its insides: ' + await page.innerText('#numbersSheet'));
    await assertCleanLayout(page);
    await page.click(`${row} button:text-is("Fix")`);
    await page.waitForSelector(`${row} .fixdo:has-text("Fixing…")`, { timeout: 5000 });
    await page.waitForSelector(`${row} .muted:text-is("Fixed")`, { timeout: 8000 });
    await number(page, 'statusCount', '');
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["domain-repair",""]]') throw new Error(JSON.stringify(ran));
  } },
  // The owner, Dec 26: sixteen requests sat at Processing, and nothing said so or put it right.
  { name: 'The numbers: requests that never arrive are put right from the row, and a refused TorBox key opens its field', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: { ...needsWatchdog, failing: [{ name: 'requests arriving', problem: '16 asked for, and nothing arrives from Decypharr' }, { name: 'saved key (TorBox key)', problem: 'TorBox turned down its key in Sign-in details' }] }, checkNow: { ...needsWatchdog, failing: [] }, homelabDelay: 700 }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await needsList(page, '2');
    const row = '#numbersSheet li:has-text("Requests")';
    if (!/^Requests\s+Nothing arrives\s+Fix$/.test((await page.innerText(row)).trim())) throw new Error(await page.innerText(row));
    if (!/^16 asked for/.test(await page.getAttribute(`${row} .muted`, 'title'))) throw new Error('how many is not on hover');
    if (!/TorBox key\s+No longer works/.test(await page.innerText('#numbersSheet'))) throw new Error(await page.innerText('#numbersSheet'));
    await assertCleanLayout(page);
    await page.click(`${row} button:text-is("Fix")`);
    await page.waitForSelector(`${row} .fixdo:has-text("Restarting Decypharr…")`, { timeout: 5000 });
    await page.waitForSelector(`${row} .muted:text-is("Sent again")`, { timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["links-unstick",""]]') throw new Error(JSON.stringify(ran));
  } },
  // Nothing is found, rather than nothing arriving: with every search site out the row says so, and Fix tests them.
  ...[[390, 844], [1024, 720], [1280, 800]].map(([width, height]) => ({ name: `The numbers: no search site answers is put right from the row (${width})`, screen: 'status', ...(width < 500 && { phone: ['companion', 'can-change'] }), mock: { status: proxied, watchdog: { ...needsWatchdog, failing: [{ name: 'requests arriving', problem: 'no search site answers' }] }, checkNow: { ...needsWatchdog, failing: [] }, homelabDelay: 700 }, run: async (page) => {
    await page.setViewportSize({ width, height });
    await needsList(page, '1');
    const row = '#numbersSheet li:has-text("Requests")';
    if (!/^Requests\s+No search site answers\s+Fix$/.test((await page.innerText(row)).trim())) throw new Error(await page.innerText(row));
    await assertCleanLayout(page);
    await picture(page, `sites-${width}`);
    await page.click(`${row} button:text-is("Fix")`);
    await page.waitForSelector(`${row} .fixdo:has-text("Testing the sites…")`, { timeout: 5000 });
    if (/Decypharr/.test(await page.innerText(row))) throw new Error('it says Decypharr is restarted, which it is not');
    await assertCleanLayout(page);
    await page.waitForSelector(`${row} .muted:text-is("Answering again")`, { timeout: 8000 });
    if (await page.locator(`${row}:has-text("Sent again")`).count()) throw new Error('it says something was sent');
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["links-unstick",""]]') throw new Error(JSON.stringify(ran));
  } })),
  // Which sites are on is the owner's to choose: the row opens Prowlarr, and has no Fix that couldn't.
  { name: 'The numbers: with no search site on, the row opens Prowlarr and offers no Fix', screen: 'status', mock: { status: proxied, watchdog: { ...needsWatchdog, failing: [{ name: 'requests arriving', problem: 'no search site is on in Prowlarr' }] } }, run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    await needsList(page, '1');
    const row = '#numbersSheet li:has-text("Requests")';
    if (!/^Requests\s+No search site is on\s+Open$/.test((await page.innerText(row)).trim())) throw new Error(await page.innerText(row));
    if (await page.locator(`${row} button:text-is("Fix")`).count()) throw new Error('a Fix that cannot fix it');
    await assertCleanLayout(page);
    await picture(page, 'sites-off');
  } },
  // The owner's Mac, Dec 27: Homelab Wizard was off in Login Items, so the old helper ran beside it, and only Settings said so.
  { name: 'The numbers: Homelab Wizard off in Login Items is turned on from the row, in amber, and stays put away', screen: 'status', mock: { status: well, watchdog: { ...watchdog, failing: [] }, checkNow: { ...watchdog, failing: [] }, loginItemOff: true }, run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    await needsList(page, '1');
    if (!(await page.locator('#statusCount.mild').count()) || await page.locator('#statusCount.bad').count()) throw new Error('its number is not amber');
    const row = '#numbersSheet li:has-text("Login Items")';
    if (!/^Login Items\s+Homelab Wizard is off\s+Turn on…$/.test((await page.innerText(row)).trim())) throw new Error(await page.innerText(row));
    await assertCleanLayout(page);
    await picture(page, 'login');
    const back = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
    const tries = (n) => page.waitForFunction((x) => window.__MOCK.loginItemTries?.length === x, n, { timeout: 5000 });
    // Back without switching it on: said, with the same press again.
    await page.click(`${row} button:text-is("Turn on…")`);
    await tries(1);
    await page.waitForSelector(`${row} .fixdo:has-text("Switch it on there…")`, { timeout: 5000 });
    if (await page.isVisible(`${row} button`)) throw new Error('the button is still there while it waits');
    await assertCleanLayout(page);
    await picture(page, 'login-wait');
    await page.waitForTimeout(200);
    await back();
    await page.waitForSelector(`${row} .bad:text-is("Still off")`, { timeout: 5000 });
    await assertCleanLayout(page);
    await picture(page, 'login-still');
    // Hidden, it stays so when the computer is read again; Open leads to its row in Settings.
    await page.click('#numbersSheet button:text-is("Hide the number")');
    await number(page, 'statusCount', '');
    await page.click('#checkNow');
    await page.waitForFunction(() => !document.getElementById('checkNow').disabled, null, { timeout: 8000 });
    await page.waitForTimeout(300);
    if ((await page.textContent('#statusCount')).trim()) throw new Error('its number came back');
    await page.evaluate(() => { localStorage.removeItem('homelab.numbersPutAway'); });
    await page.click('#checkNow');
    await needsList(page, '1');
    await page.click(`${row} button:text-is("Turn on…")`);
    await tries(3);
    await page.waitForTimeout(200);
    await back();
    await page.click(`${row} button:text-is("Open")`);
    await page.waitForSelector('#settings.active #loginItemOn', { timeout: 5000 });
    await page.click('#side button[data-screen="status"], button[data-screen="status"]');
    await page.click('#statusCount');
    // Switched on this time.
    await page.click(`${row} button:is(:text-is("Try again"), :text-is("Turn on…"))`);
    await tries(5);
    await page.waitForTimeout(200);
    await page.evaluate(() => { window.__MOCK.loginItemAllowed = true; });
    await back();
    await page.waitForSelector(`${row} .muted:text-is("On")`, { timeout: 5000 });
    await number(page, 'statusCount', '');
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.loginItemTries)) !== '[true,false,true,false,true,false]') throw new Error('tried again unasked');
  } },
  { name: 'The numbers: a phone is told nothing of the Mac’s Login Items', screen: 'status', phone: ['companion', 'can-change'], mock: { status: well, watchdog: { ...watchdog, failing: [] }, loginItemOff: true }, run: async (page) => {
    await page.waitForTimeout(1500);
    if ((await page.textContent('#statusCount')).trim()) throw new Error('a number on the phone');
    if (/Login Items/.test(await page.innerText('body'))) throw new Error('Login Items on the phone');
  } },
  // The owner, Dec 27: OrbStack lost the drive, and getting the music back took a terminal over SSH.
  { name: 'The numbers: a drive OrbStack lost comes back from the row, on a phone too', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: lostDrive, checkNow: { ...needsWatchdog, failing: [] }, homelabDelay: 700, homelabLost: 300 }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await needsList(page, '1');
    const row = '#numbersSheet li:has-text("Drive")';
    if (!/^Drive\s+Apps lost it\s+Restart OrbStack$/.test((await page.innerText(row)).trim())) throw new Error(await page.innerText(row));
    if (!/^Navidrome, beets can't read it/.test(await page.getAttribute(`${row} .muted`, 'title'))) throw new Error('which apps is not on hover');
    await assertCleanLayout(page);
    await picture(page, 'drive');
    await page.click(`${row} button:text-is("Restart OrbStack")`);
    await page.waitForSelector(`${row} .fixdo:has-text("Restarting OrbStack…")`, { timeout: 5000 });
    if (await page.isVisible(`${row} button:text-is("Restart OrbStack")`)) throw new Error('the button is still there while it runs');
    await assertCleanLayout(page);
    await picture(page, 'drive-busy');
    await page.waitForSelector(`${row} .muted:text-is("Drive is back")`, { timeout: 8000 });
    await number(page, 'statusCount', '');
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["drives-reconnect",""]]') throw new Error(JSON.stringify(ran));
  } },
  { name: 'The numbers: a drive that stays lost says why, with Try again', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: lostDrive, homelabFails: { 'drives-reconnect': 'something is playing' } }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await needsList(page, '1');
    const row = '#numbersSheet li:has-text("Drive")';
    await page.click(`${row} button:text-is("Restart OrbStack")`);
    await page.waitForSelector(`${row} .bad:text-is("Something is playing")`, { timeout: 5000 });
    await page.waitForSelector(`${row} button:text-is("Try again")`, { timeout: 5000 });
    await assertCleanLayout(page);
    await picture(page, 'drive-bad');
  } },
  { name: 'The numbers: a drive Docker Desktop lost has no button', screen: 'status', mock: { status: proxied, watchdog: { ...lostDrive, failing: [{ ...lostDrive.failing[0], problem: "Navidrome can't read it: quit Docker Desktop and open it again" }] } }, run: async (page) => {
    await needsList(page, '1');
    if (await page.isVisible('#numbersSheet button:text-is("Restart OrbStack")')) throw new Error('it offers to restart what it can’t');
    if (!/quit Docker Desktop and open it again/.test(await page.getAttribute('#numbersSheet li:has-text("Drive") .muted', 'title'))) throw new Error('what to do is not on hover');
  } },
  // The owner, Dec 24, on the iPad: "None of these lead to where they should and I can't fix it in one step". The
  // certificate, its proxy's log and its token are one row with one button; a backup that failed runs again from its own.
  { name: 'The numbers: a certificate and a backup are put right from their own rows', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: needsWatchdog, checkNow: { ...needsWatchdog, failing: [] }, homelabDelay: 700 }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 }); // an iPad
    await needsList(page, '2');
    const rows = await page.$$eval('#numbersSheet li', (l) => l.map((x) => x.innerText.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== '["Website certificate Runs out soon Renew","Photos backup The folder does not exist Back up now"]') throw new Error(JSON.stringify(rows));
    if (await page.isVisible('#numbersSheet button:text-is("Open")') || await page.isVisible('#numbersSheet :text("Check failing")')) throw new Error('a row still only opens something');
    if (await page.getAttribute('#numbersSheet li:has-text("Photos backup") .muted', 'title') !== needsWatchdog.failing[2].problem) throw new Error('why it failed is not on hover');
    await picture(page, 'needs');
    await page.click('#numbersSheet button:text-is("Renew")');
    await page.waitForSelector('#numbersSheet li:has-text("Website certificate") .fixdo:has-text("Renewing…")', { timeout: 5000 });
    await page.evaluate((w) => { window.__MOCK.checkNow = { ...w, failing: w.failing.slice(2) }; }, needsWatchdog);
    await page.waitForSelector('#numbersSheet li:has-text("Website certificate") .muted:text-is("Renewed")', { timeout: 8000 });
    await number(page, 'statusCount', '1');
    await page.evaluate((w) => { window.__MOCK.checkNow = { ...w, failing: [] }; }, needsWatchdog);
    await page.click('#numbersSheet button:text-is("Back up now")');
    await page.waitForSelector('#numbersSheet li:has-text("Photos backup") .muted:text-is("Backed up")', { timeout: 8000 });
    await number(page, 'statusCount', '');
    if (await page.isVisible('#numbersSheet button:text-is("Hide the number")')) throw new Error('a number to hide, with none left');
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["domain-renew",""],["duplicati-run","Homelab Photos"]]') throw new Error(JSON.stringify(ran));
    await page.click('#numbersSheet button:text-is("Done")');
    await page.waitForSelector('#numbersSheet', { state: 'hidden', timeout: 2000 });
  } },
  { name: 'The numbers: a refused Cloudflare token is asked for there, and the renewal goes on by itself', screen: 'status', phone: ['companion', 'can-change'], mock: { status: proxied, watchdog: { ...needsWatchdog, failing: needsWatchdog.failing.slice(0, 2) }, checkNow: { ...needsWatchdog, failing: [] }, homelabFails: { 'domain-renew': 'the Cloudflare API token doesn’t work (code 9109)' } }, run: async (page) => {
    await page.evaluate(() => { window.__MOCK.clipboard = 'fake-bad-token'; });
    await needsList(page, '1');
    await page.click('#numbersSheet button:text-is("Renew")');
    await page.waitForSelector('#numbersSheet .needstoken:has-text("Cloudflare needs a new token") button:text-is("Paste token")', { timeout: 5000 });
    if (await page.isVisible('#numbersSheet button:text-is("Renew")')) throw new Error('Renew beside the token it waits for');
    await picture(page, 'needs-token');
    await page.click('#numbersSheet button:text-is("Paste token")');
    await page.waitForSelector('#numbersSheet .needstoken .bad:has-text("Cloudflare didn’t take that token")', { timeout: 5000 });
    // Where the clipboard may not be read, a field; what is pasted there is enough.
    await page.evaluate(() => { window.__MOCK.clipboard = ''; });
    await page.click('#numbersSheet button:text-is("Paste token")');
    await page.waitForSelector('#numbersSheet input[aria-label="Cloudflare token"]', { timeout: 5000 });
    await picture(page, 'needs-field');
    await page.evaluate(() => { const d = new DataTransfer(); d.setData('text', 'fake-good-token'); document.querySelector('#numbersSheet input').dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true })); });
    await page.waitForSelector('#numbersSheet .muted:text-is("Renewed")', { timeout: 8000 });
    await number(page, 'statusCount', '');
    const [set, ran, left] = await page.evaluate(() => [window.tokenSet, window.__MOCK.homelabRan, document.body.innerHTML.includes('fake-good-token')]);
    if (JSON.stringify(set) !== '["fake-bad-token","fake-good-token"]' || ran.length !== 2 || left) throw new Error(JSON.stringify([set, ran, left]));
  } },
  // It opened Settings, which a phone has no key box in.
  { name: 'The numbers: a Comic Vine key that stopped working is pasted there', screen: 'status', phone: ['companion', 'can-change'], mock: { status: well, watchdog: { ...needsWatchdog, failing: [{ name: 'saved key (Comic Vine key)', since: hoursAgo(5), problem: "Comic Vine didn't accept this key" }] } }, run: async (page) => {
    await iPad(page);
    await page.evaluate(() => { window.__MOCK.clipboard = 'fake-bad-key'; });
    await needsList(page, '1');
    if (await page.isVisible('#numbersSheet button:text-is("Open")')) throw new Error('it still only opens something');
    await page.click('#numbersSheet button:text-is("New key")');
    await page.click('#numbersSheet .needstoken:has-text("Comic Vine needs a new key") button:text-is("Paste key")', { timeout: 5000 });
    await page.waitForSelector('#numbersSheet .needstoken .bad:has-text("Comic Vine didn")', { timeout: 5000 });
    await picture(page, 'needs-comic-key');
    await page.evaluate((w) => { window.__MOCK.clipboard = 'fake-good-key'; window.__MOCK.checkNow = { ...w, failing: [] }; }, needsWatchdog);
    await page.click('#numbersSheet button:text-is("Paste key")');
    await page.waitForSelector('#numbersSheet .muted:text-is("Saved")', { timeout: 8000 });
    await number(page, 'statusCount', '');
    const [keys, left] = await page.evaluate(() => [window.__MOCK.comicKeys, document.body.innerHTML.includes('fake-good-key')]);
    if (JSON.stringify(keys) !== '["fake-bad-key","fake-good-key"]' || left) throw new Error(JSON.stringify([keys, left]));
  } },
  // The owner, Dec 24: "I clicked the yellow 3 badge icon and it's not immediately clear what and how I need to fix this".
  { name: 'The numbers: backups that failed for one reason are one row, which says why and what to do', screen: 'status', phone: ['companion', 'can-change'], mock: { status: well, homelabPace: 500, homelabSays: { 'duplicati-run': ['  → Homelab Photos: checking the folder', '  → starting Duplicati again: the backup folder doesn\'t answer', '  → Homelab Photos: fetching 40%', '  → Homelab Photos: waiting for Homelab Files', '  → Homelab Photos: checking', '  → Homelab Photos: 45%', '  → Homelab Databases: backing up…', '  → Homelab Databases: waiting for the backup folder', '  → Homelab AppData: finishing'] }, homelabFails: { 'duplicati-run': "Homelab Photos: Couldn't read a backup file" },
    watchdog: { ...needsWatchdog, failing: ['Photos', 'Databases', 'AppData'].map((n) => ({ name: `duplicati Homelab ${n}`, since: hoursAgo(9),
      problem: "the last run failed: Couldn't read a backup file. Back up now fetches it again first. If it fails again, open Proton Drive on the Mac and let it finish syncing." })) } }, run: async (page) => {
    await iPad(page);
    await needsList(page, '1');
    const row = '#numbersSheet .fixrows li', how = 'Back up now fetches it again first. If it fails again, open Proton Drive on the Mac and let it finish syncing.';
    const want = `AppData, Databases and Photos backups Couldn't read a backup file Back up now ${how}`;
    const rows = await page.$$eval(row, (l) => l.map((x) => x.innerText.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== JSON.stringify([want])) throw new Error(JSON.stringify(rows));
    if (await page.isVisible('#numbersSheet :text("Last run failed")')) throw new Error('it still says only that it failed');
    for (const [w, h] of [[1210, 834], [1280, 800], [1024, 720], [390, 844], [320, 640]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); await picture(page, `needs-why-${w}`); }
    await iPad(page);
    await page.evaluate((r) => {
      window.__said = [];
      const note = () => { const w = document.querySelector(`${r} .fixdo`)?.innerText.trim(); if (w && w !== window.__said.at(-1)) window.__said.push(w); };
      new MutationObserver(note).observe(document.querySelector('#numbersSheet'), { subtree: true, childList: true, characterData: true });
    }, row);
    await page.click(`${row} button:text-is("Back up now")`);
    await page.waitForSelector('#numbersSheet button:text-is("Minimize")', { timeout: 5000 });
    if (await page.isVisible('#numbersSheet button:text-is("Hide the number")') || await page.isVisible('#numbersSheet button:text-is("Done")')) throw new Error('Done, or a number to hide, while it backs up');
    // Every step it says is noted as it shows, in order: looked for one by one, a slow computer missed one gone in half a second.
    const steps = ['Checking the backup folder · 1 of 3', 'Restarting Duplicati…', 'Getting files ready 1 of 3 · 40%', 'Waiting for Files · 1 of 3', 'Checking 1 of 3…', 'Backing up 1 of 3 · 45%', 'Backing up 2 of 3…', 'Waiting for the backup folder · 2 of 3', 'Finishing 3 of 3…'];
    await page.waitForFunction((n) => window.__said.length && window.__said.some((w) => w.includes(n)), steps.at(-1), { timeout: 15000 });
    const said = await page.evaluate(() => window.__said);
    let from = 0;
    for (const words of steps) {
      const at = said.findIndex((w, k) => k >= from && w.includes(words));
      if (at < 0) throw new Error(`"${words}" wasn't said, or not in its turn: ${JSON.stringify(said)}`);
      from = at;
    }
    // It failed again: why, once, and what to do is still there.
    await page.waitForSelector(`${row} button:text-is("Try again")`, { timeout: 5000 });
    if (await page.locator(`${row} .bad:text-is("Couldn't read a backup file")`).count() !== 1 || !(await page.isVisible(`${row} .needshow`))) throw new Error(await page.innerText(row));
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran.map((r) => r[1])) !== '["Homelab Photos, Homelab Databases, Homelab AppData"]') throw new Error(JSON.stringify(ran));
    await picture(page, 'needs-why-again');
  } },
  // The owner, Dec 24: "I should have the option here to minimize this window on iPad Mac iPhone and continue having the
  // backup run". One command runs them all, so nothing waits on the page.
  ...[['on the Mac', [], 1280, 800], ['on an iPad', ['companion', 'can-change'], 1210, 834], ['on an iPhone', ['companion', 'can-change'], 390, 844]].map(([where, phone, width, height]) => ({ name: `The numbers: a backup goes on with its window minimized, ${where}`, screen: 'status', ...(phone.length && { phone }), mock: { status: well, checkNow: { ...needsWatchdog, failing: [] }, homelabPace: 1500, homelabSays: { 'duplicati-run': ['  → Homelab Photos: 45%', '  → Homelab Databases: 50%', '  → Homelab Databases: finishing'] },
    watchdog: { ...needsWatchdog, failing: ['Photos', 'Databases'].map((n) => ({ name: `duplicati Homelab ${n}`, since: hoursAgo(9), problem: "the last run failed: Couldn't read a backup file. Back up now fetches it again first." })) } }, run: async (page) => {
    await page.setViewportSize({ width, height });
    await needsList(page, '1');
    if (await page.$('#bgJob .bgjob')) throw new Error('a chip before anything runs');
    await page.click('#numbersSheet button:text-is("Back up now")');
    await page.click('#numbersSheet button:text-is("Minimize")', { timeout: 5000 });
    await page.waitForSelector('#numbersSheet', { state: 'hidden', timeout: 2000 });
    await page.waitForSelector('#bgJob .bgjob.running:has(.bgtitle:text-is("Backups")) .bgstep:text-is("Backing up 1 of 2 · 45%")', { timeout: 5000 });
    await assertCleanLayout(page);
    // Really in sight: on the iPhone it was drawn, and cut off by the tab bar it belongs to. Turned sideways too, on a Duo.
    const seen = () => page.$eval('#bgJob .bgopen', (b) => { const r = b.getBoundingClientRect(); return [[r.x + 4, r.y + 8], [r.right - 4, r.bottom - 8], [r.x + r.width / 2, r.y + r.height / 2]].every(([x, y]) => b.contains(document.elementFromPoint(x, y))); });
    if (!(await seen())) throw new Error('the chip is covered or cut off');
    if (width === 390) { await page.setViewportSize({ width: 594, height: 368 }); await page.waitForTimeout(200); if (!(await seen())) throw new Error('turned sideways, the chip is covered or cut off'); await picture(page, 'needs-minimized-turned'); await page.setViewportSize({ width, height }); }
    await picture(page, `needs-minimized-${width}`);
    // It follows onto another screen, and a tap brings the window back as it is now.
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#bgJob .bgjob.running .bgstep:text-is("Backing up 2 of 2 · 50%")', { timeout: 5000 });
    await page.click('#bgJob .bgopen');
    await page.waitForSelector('#numbersSheet:not([hidden]) .fixdo:has-text("2 of 2")', { timeout: 3000 });
    if (await page.$('#bgJob .bgjob')) throw new Error('the chip stayed with its window open');
    await page.click('#numbersSheet button:text-is("Minimize")');
    await page.waitForSelector('#bgJob .bgjob.done .bgstep:text-is("Backed up")', { timeout: 8000 });
    await picture(page, `needs-minimized-done-${width}`);
    await page.click('#bgJob .bgdismiss');
    if (await page.$('#bgJob .bgjob')) throw new Error('the chip stayed once dismissed');
    if ((await page.evaluate(() => window.__MOCK.homelabRan)).length !== 1) throw new Error('more than one command ran');
  } })),
  // The owner, Dec 25: "this still gets stuck!!" A backup that never moves ends, with what to do, and Try again frees it.
  { name: 'The numbers: a backup that stopped moving says so, and what to do', screen: 'status', phone: ['companion', 'can-change'], mock: { status: well, watchdog: { ...needsWatchdog, failing: needsWatchdog.failing.slice(2) }, homelabFails: { 'duplicati-run': "The backup stopped moving. Open Proton Drive on the Mac and let it finish syncing, then try again: that starts Duplicati again first" } }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await needsList(page, '1');
    await page.click('#numbersSheet button:text-is("Back up now")');
    await page.waitForSelector('#numbersSheet .bad:text-is("The backup stopped moving")', { timeout: 8000 });
    await page.waitForSelector('#numbersSheet .needshow:has-text("Open Proton Drive on the Mac")', { timeout: 2000 });
    await page.waitForSelector('#numbersSheet button:text-is("Try again")', { timeout: 2000 });
    await assertCleanLayout(page);
    await picture(page, 'needs-stuck');
  } },
  { name: 'The numbers: backups this tab began are followed again after Safari loads the page anew', screen: 'status', phone: ['companion', 'can-change'], mock: { status: well, jobLeft: 'duplicati-run', homelabDelay: 1500, checkNow: { ...needsWatchdog, failing: [] },
    begun: { key: 'k', name: 'AppData and Photos backups', why: 'x', fix: { label: 'Back up now', does: 'job', jobs: ['Homelab AppData', 'Homelab Photos'] } } }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#bgJob .bgjob.running:has(.bgtitle:text-is("Backups"))', { timeout: 5000 });
    if (await page.isVisible('#numbersSheet')) throw new Error('its window opened by itself');
    await page.waitForSelector('#bgJob .bgjob.done .bgstep:text-is("Backed up")', { timeout: 8000 });
    if (await page.evaluate(() => sessionStorage.getItem('homelab.backup.row') || (window.__MOCK.homelabRan || []).length)) throw new Error('still noted, or run again');
  } },
  { name: 'The numbers: a backup that fails again says why, with the way there', screen: 'status', mock: { status: well, watchdog: { ...needsWatchdog, failing: needsWatchdog.failing.slice(2) }, homelabFails: { 'duplicati-run': 'Homelab Photos: the folder does not exist' } }, run: async (page) => {
    await needsList(page, '1');
    await page.click('#numbersSheet button:text-is("Back up now")');
    await page.waitForSelector('#numbersSheet .bad:text-is("The folder does not exist")', { timeout: 8000 });
    await page.waitForSelector('#numbersSheet button:text-is("Try again")', { timeout: 2000 });
    await picture(page, 'needs-failed');
    await page.click('#numbersSheet button:text-is("Open")');
    await page.waitForSelector('#backups.screen.active', { timeout: 5000 });
  } },
  { name: "The numbers: a problem in an app's log opens the app, a drive its Storage", screen: 'status', mock: { status: { ...well, apps: well.apps.map((a, i) => (i ? a : { ...a, repeating: 'The disk is full' })) }, watchdog: { ...watchdog, failing: [{ name: `log (${well.apps[0].name})`, problem: 'The disk is full, 24 times', since: hoursAgo(3) }, { name: 'disk space (media)', problem: '/Volumes/Media holds media, 12 GB free', since: hoursAgo(3) }] } }, run: async (page) => {
    await needsList(page, '2');
    if (await page.isVisible('#numbersSheet :text("Check failing")') || await page.isVisible('#numbersSheet :text("disk space (")')) throw new Error("the check's own name shows");
    await page.click('#numbersSheet li:has-text("Media"):has-text("Nearly full") button:text-is("Open")');
    await page.waitForSelector('#settingsSide .pagebtn.active[data-page="Storage"]', { timeout: 8000 });
    await page.click('#statusCount');
    await page.click(`#numbersSheet li:has-text("${well.apps[0].name}"):has-text("The disk is full") button:text-is("Open")`);
    await page.waitForSelector('#app.screen.active', { timeout: 8000 });
  } },
  ...[['on the Mac', {}], ['on a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `The numbers: a full disk goes by its drive's name, ${where}`, screen: 'status', ...at, mock: { status: well, watchdog: fullDisks }, run: async (page) => {
      if (at.phone) await page.setViewportSize({ width: 390, height: 844 });
      await needsList(page, '2');
      const rows = await page.locator('#numbersSheet li').allTextContents();
      if (!/^Hobbies.*Nearly full/s.test(rows[0].trim()) || !/^This Mac's disk.*Full soon/s.test(rows[1].trim())) throw new Error(rows.join(' | '));
      const said = await page.textContent('#numbersSheet');
      if (/photos|homelab folder|Getting full|disk space|disk runway/.test(said)) throw new Error(`a folder, the check's own name or the milder word shows: ${said}`);
      if (/photos|Getting full/.test(await page.evaluate(() => document.getElementById('statusCountWhy')?.textContent || ''))) throw new Error('the count is described by the folder');
      await assertCleanLayout(page);
      await picture(page, `full-disks-${at.phone ? 'phone' : 'mac'}`);
    } })),
  { name: 'The numbers: one put away stays away overnight, and comes back when it breaks again days later', screen: 'status', mock: { status: { ...well, apps: well.apps.map((a, i) => (i ? a : { ...a, state: 'stopped', stoppedAt: new Date(Date.now() - 60000).toISOString() })) } }, run: async (page) => {
    await number(page, 'statusCount', '1');
    const say = (first) => page.evaluate(([w, f]) => window.__emit('status:changed', { status: { ...w, apps: w.apps.map((a, i) => (i ? a : { ...a, ...f })) } }), [well, first]);
    const later = (hours) => page.evaluate((h) => { const now = Date.now(); Date.now = () => now + h * 3600e3; }, hours);
    const sick = { health: 'unhealthy' };
    await say(sick);
    await page.evaluate((id) => { localStorage.setItem('homelab.numbersPutAway', JSON.stringify({ status: [`app:${id}:Unhealthy`, `app:${id}:stopped:2026-01-02T03:04:05Z`] })); }, well.apps[0].id); // as the first version kept it
    await say({ state: 'stopped', health: '', stoppedAt: '2026-01-02T03:04:05Z' }); // its words say another day by now
    await number(page, 'statusCount', '');
    await say(sick);
    await number(page, 'statusCount', '');
    await say({});
    await later(2);
    await say(sick); // it fell over again within the day
    await number(page, 'statusCount', '');
    await say({});
    await later(30);
    await say({});
    await say(sick);
    await number(page, 'statusCount', '1');
  } },
  // The number's own room never reaches the button it sits on: a press on Home's icon or name opens Home and fixes nothing.
  { name: "The numbers: the button under one still opens its screen", screen: 'settings', mock: { status: well, watchdog: numbersWatchdog }, run: async (page) => {
    await number(page, 'statusCount', '1');
    await page.click('nav button[data-screen="status"]');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.calls.FixPlan) || await page.isVisible('#numbersSheet')) throw new Error('it started a fix');
  } },
  { name: "The numbers: Finances' opens Paychecks", screen: 'status', phone: ['companion', 'finances', 'can-change'], mock: { status: well, finances: { ...finances, plan: { ...finances.plan, cushion: 1e6 } } }, run: async (page) => {
    await iPad(page);
    // Read once Finances has been opened.
    await page.click('nav button[data-screen="finances"]');
    await page.waitForFunction(() => +document.getElementById('financesCount').textContent > 0, null, { timeout: 8000 });
    await page.click('#financesCount');
    await page.click('#numbersSheet button:text-is("Open") >> nth=0', { timeout: 5000 });
    // Its page is Paychecks, on the forecast.
    await page.waitForSelector('#finRoot :text-is("After each paycheck")', { timeout: 5000 });
  } },
  // A device that only looks: the number is its screen's button, as before.
  { name: 'The numbers: a device that only looks opens the screen', screen: 'settings', phone: ['companion'], mock: { status: well, watchdog: numbersWatchdog }, run: async (page) => {
    await number(page, 'statusCount', '1');
    await page.click('#statusCount');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
    if (await page.isVisible('#numbersSheet')) throw new Error('it offers what it may not do');
  } },
];
