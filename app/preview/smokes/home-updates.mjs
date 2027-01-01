// Home's smokes: the app's own updates and Update apps.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { host, status, update, upgrade } from '../fixtures/home.mjs';
import { homeRows, openAppPage, settingsPage, thisMachinePage, webSettingsPage } from '../fixtures/steps.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { mkdirSync } from 'node:fs';

// Two apps with an update, for the sheet's own tests.
const twoUpdates = { apps: [
  { id: 'navidrome', name: 'Navidrome', news: 'new', running: '0.53.3', newest: '0.54.0', releases: 1, image: 'ready', page: 'https://github.com/navidrome/navidrome/releases' },
  { id: 'mealie', name: 'Mealie', news: '', image: 'ready' }, { id: 'vikunja', name: 'Vikunja', news: 'current' },
], held: [] };
const openUpdates = async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.waitForSelector('#cliApps .updrows', { timeout: 5000 }); };
const title = async (page) => (await page.textContent('#cliTitle')).trim();
const sheetButtons = (page) => page.$$eval('#cliActions button', (b) => b.map((e) => e.textContent.trim() + (e.classList.contains('primary') ? '*' : '')).join());
const checkUpdate = async (page) => { await page.click('#appUpdates button:has-text("Check for an update")', { timeout: 5000 }); await page.waitForSelector('#cliApps .updrows', { timeout: 5000 }); };
/** Each row in view, as read: its name and what's under it, then its right side. */
const updateRows = (page) => page.$$eval('#cliApps .updrows > .fixrows > li', (l) => l.map((li) => ([...li.querySelector('.fixname').children].map((e) => e.textContent).join(' ') + ' / ' + li.querySelector('.fixdo').textContent).replace(/\s+/g, ' ').trim()));

const shooter = (page) => async (name) => {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/${name}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
};
/** A server already running apps of its own: one that comes along whole, one that won't start, one that would leave its files. */
const elsewhere = ['vaultwarden', 'paperless', 'sonarr'];
const moveMock = {
  status: { ...status, apps: status.apps.map((a) => (elsewhere.includes(a.id) ? { ...a, state: 'elsewhere', health: undefined, since: undefined } : a)) },
  moveIn: { others: ['my-bot', 'old-site'], apps: [
    { id: 'sonarr', name: 'Sonarr', from: ['sonarr'], ready: false, why: ['its /tv is /mnt/shows, but Settings says /srv/media/tv'] },
    { id: 'vaultwarden', name: 'Vaultwarden', from: ['vaultwarden'], ready: true },
    { id: 'paperless', name: 'Paperless-ngx', from: ['docs-app-1', 'docs-db-1'], ready: true }] },
  moveInSays: ['Vaultwarden', '  ✓ Vaultwarden moved in', 'Paperless-ngx', '  ✗ Paperless-ngx: paperless-db keeps restarting; not adopted, and running as before: docs-db-1, docs-app-1', '  ✗ not moved: Paperless-ngx'],
};

export const homeUpdatesSmokes = [
  // Remove old containers (the owner's yes to the mock-up, Dec 19): a row per old container, not the command's words.
  { name: 'Remove old containers: a row per container, Remove 1, then Removed; no log', screen: 'status', run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#cleanup');
    const row = page.locator('#cliApps .cleanrows li[data-key="decypharr"]');
    await row.waitFor({ timeout: 5000 });
    if ((await page.textContent('#cliTitle')) !== 'Remove old containers') throw new Error('title: ' + await page.textContent('#cliTitle'));
    const words = await row.innerText();
    if (!/Decypharr/.test(words) || !/cy01\/blackhole:latest/.test(words) || !/Stopped/.test(words)) throw new Error('its row: ' + words);
    if (!(await page.isVisible('#cliApps .cleanrows .updheld:has-text("Volumes and folders stay")'))) throw new Error('no word that volumes and folders stay');
    // The command's words are gone from the sheet's face: no $ homelab cleanup, no --volumes advice.
    if (await page.locator('#cliPanel :text("--volumes")').evaluateAll((es) => es.some((e) => e.checkVisibility()))) throw new Error('the --volumes advice still shows');
    if (await page.locator('#cliPanel :is(pre, details, [role=log])').count()) throw new Error('a log in the sheet');
    if (await page.locator('#cliActions button:text-is("Remove them")').count()) throw new Error('the old Remove them button');
    const buttons = await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent + (b.classList.contains('primary') ? '*' : '')));
    if (buttons.join(',') !== 'Cancel,Remove 1*') throw new Error('buttons: ' + buttons.join(','));
    await page.click('#cliActions button:text-is("Remove 1")');
    await page.waitForSelector('#cliApps .cleanrows li[data-key="decypharr"] .fixdo:has-text("Removed")', { timeout: 8000 });
    if ((await page.textContent('#cliTitle')) !== 'Removed 1 container') throw new Error('after: ' + await page.textContent('#cliTitle'));
    if (await page.isVisible('#cliApps .updheld')) throw new Error('Volumes and folders stay still shows after');
    if (!(await page.evaluate(() => (window.__MOCK.homelabRan || []).includes('cleanup')))) throw new Error('cleanup never ran');
    await page.click('#cliActions button:text-is("Done")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    // Opened again: nothing left.
    await page.click('#statusMore');
    await page.click('#cleanup');
    await page.waitForSelector('#cliApps .fixclear:has-text("No old containers left behind")', { timeout: 5000 });
    if ((await page.textContent('#cliTitle')) !== 'Nothing to remove') throw new Error('empty title: ' + await page.textContent('#cliTitle'));
    if ((await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent))).join(',') !== 'Close') throw new Error('an empty sheet offers more than Close');
  } },
  { name: 'Remove old containers: a removal that fails says Not removed, and why', screen: 'status', mock: { cleanupFails: 'Error response from daemon: conflict', cleanupAfter: undefined }, run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#cleanup');
    await page.click('#cliActions button:text-is("Remove 1")', { timeout: 5000 });
    await page.waitForSelector('#cliApps .cleanrows li .fixdo:has-text("Not removed")', { timeout: 8000 });
    if ((await page.textContent('#cliTitle')) !== 'Nothing removed') throw new Error('title: ' + await page.textContent('#cliTitle'));
    if (!/^Didn't finish: .*conflict/.test(await page.textContent('#cliProgress .step'))) throw new Error('it says ' + await page.textContent('#cliProgress .step'));
  } },
  // Someone with a server of their own already running (the owner's friend, Dec 24): every app in one list, one button.
  { name: 'Move apps in: every app found in one list, one button, then each Moved in or Put back', screen: 'status', mock: { ...moveMock, homelabPace: 250 }, run: async (page) => {
    const shot = shooter(page);
    const papers = await page.locator('#statusPanelCard .ovrow:has(strong:text-is("Documents"))').innerText({ timeout: 8000 });
    if (!/Runs elsewhere/.test(papers) || /\brunning/.test(papers)) throw new Error('Documents says ' + papers);
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#moveApps');
    await page.waitForSelector('#cliApps .moverows li', { timeout: 5000 });
    const rows = () => page.$$eval('#cliApps .moverows li', (l) => l.map((e) => `${e.dataset.key}|${e.querySelector('.muted').textContent}|${e.querySelector('.fixdo').textContent.trim() || (e.querySelector('.switch').checked ? 'on' : 'off')}`));
    if ((await rows()).join('\n') !== 'vaultwarden|vaultwarden|on\npaperless|docs-app-1, docs-db-1|on\nsonarr|Its /tv is /mnt/shows, but Settings says /srv/media/tv|Stays') throw new Error((await rows()).join('\n'));
    if (await page.locator('#cliPanel').evaluate((e) => /homelab adopt|--apply/.test(e.innerText))) throw new Error('the command shows');
    await assertCleanLayout(page);
    // Its buttons sit together at the foot, as every other pop-up's, not one in the top corner.
    const tops = await page.$$eval('#cliActions button', (bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return r.top + r.height / 2; }));
    if (tops.length !== 2 || Math.abs(tops[0] - tops[1]) > 2) throw new Error('the buttons are at ' + tops);
    await shot('movein-list');
    await page.click('#cliApps li[data-key="paperless"] .switch');
    await page.waitForSelector('#cliActions button:text-is("Move 1 in")', { timeout: 2000 });
    await page.click('#cliApps li[data-key="paperless"] .switch');
    await page.click('#cliActions button:text-is("Move 2 in")');
    await page.waitForSelector('#cliApps li[data-key="vaultwarden"] .fixdo span:text-is("Moving…")', { timeout: 3000 });
    if (!/Waiting/.test(await page.textContent('#cliApps li[data-key="paperless"] .fixdo'))) throw new Error('the second does not wait');
    await page.waitForSelector('#cliApps li[data-key="vaultwarden"] .fixdo span:text-is("Moved in")', { timeout: 3000 });
    await page.waitForSelector('#cliTitle:text-is("Moved 1 app in")', { timeout: 8000 });
    const after = await rows();
    if (!/^paperless\|Paperless-db keeps restarting\|Put back/.test(after[1]) || !/Stays$/.test(after[2])) throw new Error(after.join('\n'));
    await page.waitForTimeout(200);
    await assertCleanLayout(page);
    if (/Didn't finish/.test(await page.innerText('#cliPanel'))) throw new Error("says Didn't finish over a row that says why");
    await shot('movein-done');
    const asked = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(asked) !== '[["movein","vaultwarden,paperless"]]') throw new Error(JSON.stringify(asked));
    await page.click('#cliActions button:text-is("Done")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
  } },
  { name: 'Move apps in: not offered with nothing to move, nor on a phone that only looks; one that may change things has it', screen: 'status', run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    if (await page.isVisible('#moveApps')) throw new Error('offered with every app here already');
  } },
  { name: 'Move apps in on a phone that may change things', screen: 'status', phone: ['companion', 'can-change'], mock: moveMock, run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#moveApps');
    await page.waitForSelector('#cliApps .moverows li:nth-child(3)', { timeout: 5000 });
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (wide > 0) throw new Error(`the page is ${wide}px too wide`);
    await shooter(page)('movein-phone');
  } },
  { name: 'Move apps in on a phone that only looks: not there', screen: 'status', phone: ['companion'], mock: moveMock, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 8000 });
    if (await page.evaluate(() => !document.getElementById('moveApps').hidden)) throw new Error('offered to a phone that only looks');
  } },
  // The owner (Dec 19): Home "all jumpy too while it's updating in the background": each app restarts as it is updated,
  // and its category grew a stopped line, an amber "3 of 4", a Fix pill, then took them back. An app the job is updating
  // is Updating, not stopped; an app stopped outside the job still says so.
  { name: 'Home holds still while a job updates apps; an app stopped outside it still shows', screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 8000 });
    const rows = () => page.$$eval('#statusPanelCard .ovli', (ls) => ls.map((l) => `${l.querySelector('.ovname strong').textContent}|${Math.round(l.getBoundingClientRect().height)}|${l.querySelector('.ovrow :is(.pill, .ovrun)').className}|${l.querySelector('.ovrow :is(.pill, .ovrun)').textContent}|${l.querySelector('.ovfix') ? 'fix' : ''}`));
    const before = await rows();
    const stop = (ids) => page.evaluate((ids) => {
      const M = window.__MOCK;
      M.status = { ...M.status, apps: M.status.apps.map((a) => (ids.includes(a.id) ? { ...a, state: 'stopped', health: '' } : a)) };
      window.__emit('status:changed', { apps: ids, status: M.status });
    }, ids);
    // Navidrome and Vikunja being replaced by Update all, their containers stopped for the moment.
    await page.evaluate(() => { for (const [app, name] of [['navidrome', 'Navidrome'], ['vikunja', 'Vikunja']]) window.__emit('job:app', { app, name, stage: 'replacing', words: 'Replacing', percent: -1, done: false }); });
    await stop(['navidrome', 'vikunja']);
    await page.waitForTimeout(800);
    const during = await rows();
    if (JSON.stringify(during) !== JSON.stringify(before)) throw new Error(`Home moved while apps updated:\n${during.join('\n')}\nwas\n${before.join('\n')}`);
    // Navidrome's tile in its category says Updating, not Stopped.
    await page.click('#statusPanelCard .ovrow[data-key="media"]', { timeout: 5000 });
    const line = page.locator('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline');
    await line.waitFor({ timeout: 5000 });
    if (!/Updating/.test(await line.textContent()) || /Stopped/.test(await line.textContent())) throw new Error(`Navidrome's tile: ${await line.textContent()}`);
    // Mealie stopped by itself, no job near it: its category says so, amber.
    await page.click('#statusSide :text("Overview")', { timeout: 5000 });
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 5000 });
    await stop(['mealie']);
    await page.waitForFunction(() => [...document.querySelectorAll('#statusPanelCard .ovrow')].some((r) => /Mealie stopped/.test(r.textContent) && r.querySelector('.pill.warn')), null, { timeout: 5000 });
    // The job's failure is no update: a failed app shows as it is.
    await page.evaluate(() => window.__emit('job:app', { app: 'navidrome', name: 'Navidrome', stage: 'failed', words: 'Couldn’t start', percent: -1, done: true, failed: true }));
    await stop(['navidrome']);
    await page.waitForFunction(() => [...document.querySelectorAll('#statusPanelCard .ovrow')].some((r) => /Navidrome[^·]*stopped/.test(r.textContent)), null, { timeout: 5000 });
  } },
  // The owner (Dec 20, a picture of Network): the updates had finished and every tile still said Updating. Once the job
  // says an app is done, its tile says how it is, at once, with no new status from Docker to draw it again.
  { name: 'Updating goes from an app once the job is done with it', screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 8000 });
    await page.click('#statusPanelCard .ovrow[data-key="media"]', { timeout: 5000 });
    const line = page.locator('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline');
    await line.waitFor({ timeout: 5000 });
    const was = (await line.textContent()).trim();
    await page.evaluate(() => window.__emit('job:app', { app: 'navidrome', name: 'Navidrome', stage: 'replacing', words: 'Replacing', percent: -1, done: false }));
    await page.evaluate(() => window.__emit('status:changed', { apps: ['navidrome'], status: window.__MOCK.status }));
    await page.waitForFunction(() => /Updating/.test(document.querySelector('#statusPart .cattile .catline') && [...document.querySelectorAll('#statusPart .cattile')].find((t) => t.querySelector('.catname')?.textContent === 'Navidrome')?.querySelector('.catline')?.textContent || ''), null, { timeout: 5000 });
    // Done: started again. Docker's status is the same as before, so nothing but the job's word can draw it again.
    await page.evaluate(() => window.__emit('job:app', { app: 'navidrome', name: 'Navidrome', stage: 'running', words: 'Running', percent: 100, done: true }));
    await page.waitForFunction(() => !/Updating/.test([...document.querySelectorAll('#statusPart .cattile')].find((t) => t.querySelector('.catname')?.textContent === 'Navidrome')?.querySelector('.catline')?.textContent || 'Updating'), null, { timeout: 5000 });
    const now = (await line.textContent()).trim();
    if (now !== was) throw new Error(`Navidrome's tile says ${JSON.stringify(now)}, was ${JSON.stringify(was)} before the update`);
  } },
  { name: 'Update now: the homelab files, then Updated to, without leaving the screen', screen: 'backups', mock: { update: { ...update, app: false } }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]) .head:text-is("Homelab Wizard 0.15.0 is ready")', { timeout: 5000 });
    // The app's own icon on a plain card, with no arrow and no tint across the page.
    if (!(await page.isVisible('#updateLine img.wizardmark')) || await page.locator('#updateLine .mark').count()) throw new Error('the line has no app icon, or its arrow is still there');
    await assertCleanLayout(page);
    await page.click('#updateNow');
    await page.waitForSelector('#updateLine .head:text-is("Updating to 0.15.0…")', { timeout: 2000 });
    await page.waitForSelector('#updateLine.done .head:text-is("Updated to 0.15.0")', { timeout: 5000 });
    if (!(await page.isVisible('#backups.screen.active'))) throw new Error('the update took the window to another screen');
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#whatsNewSheet .newsgroup.improved li:has(strong:text-is("Settings, organized by category"))');
    if (!/^Version 0\.15\.0 · /.test(await page.textContent('#whatsNewSheet .newshead p'))) throw new Error('not the version and its day: ' + await page.textContent('#whatsNewSheet .newshead p'));
    if (await page.locator('#whatsNewUpdate').count()) throw new Error('an update that is in is offered');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#whatsNewSheet', { state: 'hidden' });
    await page.click('#updateClose');
    await page.waitForSelector('#updateLine', { state: 'hidden' });
  } },
  { name: 'Update now puts the files in place, then the app, which opens again', screen: 'status', mock: { update }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.appInstalled === true, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.updating);
    if (!ran) throw new Error('Update now did not run');
    if (!(await page.isVisible('#updateLine .head:text-is("Updating to 0.15.0…")'))) throw new Error('the line does not say it is updating');
  } },
  // A relative's Mac, Dec 25: the last update's Updated to was kept, and Later and Hide left the line where it was.
  { name: 'Later puts an update away though the last one still says Updated, and an update with no groups lists all its notes', screen: 'status', mock: { update: { ...update, news: undefined, notes: Array.from({ length: 8 }, (_, i) => `Change ${i + 1}`), updated: { version: '0.14.0', notes: [], at: new Date().toISOString() } } }, run: async (page) => {
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#whatsNewSheet li:has-text("Change 8")');
    if (await page.locator('#whatsNewSheet h3').count()) throw new Error('a heading over one plain list');
    if (await page.locator('#updateLine li').count() || (await page.innerText('#updateWhatsNew')).trim() !== 'What’s new') throw new Error('the notes still open under the line');
    await page.click('#whatsNewSheet .newsfoot button:text-is("Close")');
    if (await page.locator('#updateLine button:text-is("Hide")').count()) throw new Error('Hide is still there');
    await page.click('#updateLater', { timeout: 5000 });
    await page.waitForSelector('#updateLine', { state: 'hidden', timeout: 3000 });
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await page.waitForTimeout(400);
    if (await page.isVisible('#updateLine')) throw new Error('it came back');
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
    // The build on the version's ⓘ (the Settings handoff), not after it.
    await page.waitForSelector('#versionRows .helptip .hovercard:has-text("Build 0123456")', { state: 'attached', timeout: 5000 });
    if ((await page.textContent('#versionInfo')).includes('0123456')) throw new Error('the build is on the line: ' + await page.textContent('#versionInfo'));
  } },
  // The files came in but the apps did not start on them: it carries on by itself, once, and This Mac never says it is
  // up to date meanwhile.
  { name: 'An update that stopped before its apps started is finished by itself, and not called up to date', screen: 'status', mock: { update: { state: 'ready', app: false, files: 1, finish: true }, upgrade: { ...upgrade, behind: 0, changes: [], unfinished: true } }, run: async (page) => {
    await page.waitForFunction(() => window.__MOCK.calls.UpdateNow === 1, null, { timeout: 5000 });
    await page.click('nav button[data-screen="settings"]');
    await thisMachinePage(page);
    await page.waitForSelector('#upgradeState .warn:text-is("Not finished")', { timeout: 5000 });
    if (await page.locator('#versionInfo:has-text("Up to date")').count()) throw new Error('an unfinished update is called up to date');
    if (await page.evaluate(() => window.__MOCK.calls.UpdateNow) !== 1) throw new Error('it ran more than once');
  } },
  { name: 'A copy that cannot replace itself offers its download', screen: 'status', mock: { host: { ...host, os: 'Windows 11', machine: 'this machine' }, update: { state: 'blocked', version: '0.15.0', app: true, files: 0, blocked: 'This copy of the app cannot replace itself: download the new one', page: 'https://github.com/o/r/releases/tag/v0.15.0' } }, run: async (page) => {
    await page.click('#updateDownload', { timeout: 5000 });
    const opened = await page.evaluate(() => window.__MOCK.opened || '');
    if (!opened.includes('/releases/tag/v0.15.0')) throw new Error(`opened ${opened}`);
    await page.click('nav button[data-screen="settings"]');
    // Start at login lives in General (Settings handoff, PR 2): there, a copy on Windows says tray icon in its ⓘ, and
    // This Mac's facts no longer carry the tray row.
    await settingsPage(page, 'General');
    await page.waitForSelector('#genBasics .boxrow:has(#trayAtLogin) .hovercard', { state: 'attached', timeout: 5000 });
    const tip = await page.$eval('#genBasics .boxrow:has(#trayAtLogin) .hovercard', (e) => e.textContent);
    if (!tip.includes('tray icon') || tip.includes('menu bar item')) throw new Error(`Start at login's ⓘ on Windows says: ${tip}`);
    await thisMachinePage(page);
    if (await page.locator('#hostInfo:has-text("Tray icon")').count()) throw new Error('This Mac still has a Tray icon row');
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
  { name: 'After a new app opens, its homelab files follow by themselves', screen: 'status', mock: { update: { state: 'ready', files: 1, app: false, finish: true, version: '0.15.0', notes: ['A change'] } }, run: async (page) => {
    await page.waitForSelector('#updateLine.done .head:text-is("Updated to 0.15.0")', { timeout: 5000 });
    if (await page.isVisible('#updateNow')) throw new Error('it asked for what goes in place by itself');
  } },
  { name: 'An update found in the background: What’s new, no Check again needed', screen: 'status', mock: { update }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]):has-text("Homelab Wizard 0.15.0 is ready")', { timeout: 5000 });
    if (await page.isVisible('#whatsNewSheet')) throw new Error('the notes show before What’s new');
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#whatsNewSheet li:has-text("Updates are found by themselves")');
    const heads = (await page.locator('#whatsNewSheet h3').allTextContents()).join();
    if (heads !== 'New,Improved,Fixed') throw new Error('the groups: ' + heads);
    if (await page.locator('#updateLine ul').count()) throw new Error('the notes still open under the line');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#whatsNewSheet', { state: 'hidden' });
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
  { name: 'An update that stops says why, with Try again and no log', screen: 'status', mock: { update: { ...update, app: false }, updateFails: 'the homelab folder has local changes to compose/media.yaml' }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForSelector('#updateLine.failed .sub:has-text("local changes to compose/media.yaml")', { timeout: 5000 });
    await page.waitForSelector('#updateRetry');
    if (await page.locator('#updateLine :is(pre, :text-is("Details"))').count()) throw new Error('its log is offered');
  } },
  // A relative's Mac, Dec 25: two copies of the app, each with its own files for the folder, so there was always one to finish.
  { name: 'An update that is never finished is finished by itself once, then is a button', screen: 'status', mock: { update: { ...update, app: false, finish: true }, updateNeverEnds: true }, run: async (page) => {
    await page.waitForFunction(() => window.__MOCK.updateRuns === 1, null, { timeout: 5000 });
    for (let i = 0; i < 3; i++) { await page.evaluate(() => window.dispatchEvent(new Event('focus'))); await page.waitForTimeout(250); }
    const runs = await page.evaluate(() => window.__MOCK.updateRuns);
    if (runs !== 1) throw new Error(`it ran ${runs} times by itself`);
    await page.waitForSelector('#updateLine #updateNow', { timeout: 5000 });
  } },
  { name: 'An update behind another job waits, says so, then names the apps it starts', screen: 'status', mock: { update: { ...update, app: false }, updateWaits: 4000, updateApps: [
    { app: 'mealie', name: 'Mealie', stage: 'starting', words: 'Starting', percent: -1, done: false }, { app: 'vikunja', name: 'Vikunja', stage: 'waiting', words: 'Waiting for the apps it needs', percent: -1, done: false }] }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForSelector('#updateLine:has-text("Update waiting"):has-text("Another job is still running")', { timeout: 5000 });
    for (const [w, h] of [[1024, 720], [1280, 800]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    if (await page.locator('#updateLine:has-text("after the install")').count()) throw new Error('it still says it waits for an install');
    const bar = () => page.$eval('#updateLine [role="progressbar"]', (e) => Number(e.getAttribute('aria-valuenow')));
    await page.waitForSelector('#updateLine .sub:has-text("Mealie: starting")', { timeout: 5000 });
    const first = await bar();
    if (first < 50) throw new Error(`the bar stands at ${first}%`);
    await page.waitForSelector('#updateLine .sub:has-text("Vikunja: waiting")', { timeout: 5000 });
    if (await bar() < first) throw new Error('the bar went back');
  } },
  { name: 'An update that stopped can be put away', screen: 'status', mock: { update: { ...update, app: false }, updateFails: 'Docker isn’t running' }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.click('#updateLine.failed #updateClose', { timeout: 5000 });
    await page.waitForSelector('#updateLine', { state: 'hidden' });
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await page.waitForTimeout(200);
    if (await page.isVisible('#updateLine')) throw new Error('it came back at once');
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
  // Lead and Bugs, Jan 1: until then, an app that didn't start turned off the nightly updates of every app beside it, unsaid.
  // Those an update turned off are offered back, one press each; one a person turned off is only named.
  { name: 'Update apps: nightly updates an update turned off are turned on again by a press, never a person’s', screen: 'status', phone: ['companion', 'can-change'], mock: { updatePlan: { apps: [], held: [{ id: 'sonarr', name: 'Sonarr' }, { id: 'radarr', name: 'Radarr', byUpdate: true }, { id: 'vikunja', name: 'Vikunja', byUpdate: true }] } }, run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    await page.click('#updateAllMenu', { timeout: 5000 });
    await page.waitForSelector('#cliApps .updoff li', { timeout: 5000 });
    const off = page.locator('#cliApps .updoff');
    const rows = () => off.locator('li').evaluateAll((l) => l.map((li) => li.querySelector('.fixname').textContent + ' / ' + li.querySelector('.fixdo').textContent).join(' | '));
    if (await rows() !== 'Radarr / Turn on | Vikunja / Turn on') throw new Error(`offered: ${await rows()}`);
    if (!(await off.innerText()).includes('Any of them may fail again')) throw new Error('no word that one of them may be at fault');
    if ((await page.textContent('#cliApps .updheld')).trim() !== 'Updates off: Sonarr') throw new Error(`a person's own: ${await page.textContent('#cliApps .updheld')}`);
    if (await page.evaluate(() => (window.__MOCK.settingsSet || []).length)) throw new Error('turned on with nothing pressed');
    await assertCleanLayout(page);
    // A refusal leaves the button there, to press again.
    await page.evaluate(() => { window.__MOCK.settingError = 'Library is moving files'; });
    await off.locator('li[data-key="radarr"] button').click();
    await page.waitForFunction(() => (window.__MOCK.settingsSet || []).length === 1, null, { timeout: 5000 });
    await page.waitForTimeout(200);
    if (await rows() !== 'Radarr / Turn on | Vikunja / Turn on') throw new Error(`after a refusal: ${await rows()}`);
    await page.evaluate(() => { window.__MOCK.settingError = ''; });
    await off.locator('li[data-key="radarr"] button').click();
    await page.waitForFunction(() => document.querySelector('#cliApps .updoff li[data-key="radarr"] .fixdo').textContent === 'On', null, { timeout: 5000 });
    if (await rows() !== 'Radarr / On | Vikunja / Turn on') throw new Error(`after the press: ${await rows()}`);
    const set = await page.evaluate(() => JSON.stringify(window.__MOCK.settingsSet));
    if (set !== '[["radarr","updates",true],["radarr","updates",true]]') throw new Error(`asked for: ${set}`);
    await assertCleanLayout(page);
  } },
  // Update apps for someone who has never updated an app (the owner, Dec 22, picked the simple list): only the apps with
  // an update, each with its own Update, Update all beside the title, the rest one quiet line, nothing run yet.
  { name: 'Update apps: a row per app with an update ready, the rest folded, nothing run yet', screen: 'status', mock: { releaseNotes: { navidrome: { app: 'navidrome', releases: [{ tag: 'v0.54.0', notes: 'Plays faster on phones' }] } }, updatePlan: { apps: [
    { id: 'vikunja', name: 'Vikunja', news: 'current', running: 'v0.24.6' },
    { id: 'tailscale', name: 'Tailscale', news: 'newer', newest: 'v1.106.7', page: 'https://github.com/tailscale/tailscale/releases' },
    { id: 'navidrome', name: 'Navidrome', news: 'new', running: '0.53.3', newest: '0.54.0', releases: 1, page: 'https://github.com/navidrome/navidrome/releases' },
    { id: 'mealie', name: 'Mealie', news: 'current' }, { id: 'couchdb', name: 'CouchDB', news: '' },
    // Their images name no version (the owner, Dec 21: "not known"); their registries say.
    { id: 'tdarr', name: 'Tdarr', news: '', image: 'ready' }, { id: 'sabnzbd', name: 'SABnzbd', news: 'newer', newest: '4.6.0', image: 'current' },
    // A newer release its image doesn't have yet: an update brings nothing.
    { id: 'komga', name: 'Komga', news: 'new', running: '1.24.0', newest: '1.24.1', releases: 1, image: 'current' },
  ], held: [{ id: 'sonarr', name: 'Sonarr' }] } }, run: async (page) => {
    await openUpdates(page);
    if (await title(page) !== '2 updates ready') throw new Error(`the title: ${await title(page)}`);
    // A row in view only for an app an update would change (the owner, Dec 21: the list never got smaller): Tailscale,
    // whose registry didn't answer, and Komga, whose image is the newest, wait in the fold (negative).
    const rows = await updateRows(page);
    if (rows.join(' | ') !== 'Navidrome What’s new / Update | Tdarr / Update') throw new Error(`rows: ${rows.join(' | ')}`);
    if (await page.locator('#cliApps .fixrows li:visible').count() !== 2) throw new Error('an app with nothing to update shows before the fold is opened');
    if (await page.locator('#cliApps .fixrows li .appmark').count() !== 8) throw new Error('a row without its logo');
    if ((await page.textContent('.updrest summary')).trim() !== '4 other apps are up to date · 2 couldn’t be checked') throw new Error(`the fold: ${await page.textContent('.updrest summary')}`);
    await page.click('.updrest summary');
    const rest = await page.$$eval('#cliApps .updrest li', (l) => l.map((li) => li.querySelector('.fixname').textContent + ' / ' + li.querySelector('.fixdo').textContent));
    if (rest.join(' | ') !== 'Tailscale / Couldn’t be checked | CouchDB / Couldn’t be checked | Vikunja / Up to date | Mealie / Up to date | SABnzbd / Up to date | Komga / Up to date') throw new Error(`the fold: ${rest.join(' | ')}`);
    await assertCleanLayout(page);
    await page.click('.updrest summary');
    if (await page.isVisible('.updrest li')) throw new Error('the up-to-date apps are listed before the fold is opened');
    if ((await page.textContent('.updheld')).trim() !== 'Updates off: Sonarr') throw new Error(`held: ${await page.textContent('.updheld')}`);
    // Neither the command's words nor the old sheet's (negative): no version numbers, Held or Can't check.
    const shown = await page.$eval('#cliPanel', (p) => p.innerText);
    for (const old of ['is the newest release', 'These ', '$ homelab', 'Update ready', 'Held', 'an’t check', '0.53.3', 'not known']) if (shown.includes(old)) throw new Error(`the sheet still says "${old}"`);
    if (await page.isVisible('#cliPlan')) throw new Error('the plan text shows before anything ran');
    // What's new opens here, with the versions; the project's page only when asked for (negative).
    await page.click('#cliApps li[data-key="navidrome"] button:text-is("What’s new")');
    await page.waitForSelector('#cliApps .updnews pre:text-is("Plays faster on phones")', { timeout: 3000 });
    if (!(await page.textContent('#cliApps .updnews')).includes('Version 0.53.3 → 0.54.0')) throw new Error(`what is new: ${await page.textContent('#cliApps .updnews')}`);
    if (await page.evaluate(() => window.__MOCK.opened || '')) throw new Error('What’s new opened a web page');
    await assertCleanLayout(page);
    await page.click('#cliApps .updnews button:text-is("Read more online")');
    if (!(await page.evaluate(() => window.__MOCK.opened || '')).includes('navidrome/navidrome/releases')) throw new Error('Read more did not open the releases page');
    if ((await page.evaluate(() => [...(window.__MOCK.homelabRan || []), ...(window.__MOCK.acted || [])])).length) throw new Error('something ran before Update all');
    if (await sheetButtons(page) !== 'Close,Update all*') throw new Error(`buttons: ${await sheetButtons(page)}`);
    const [t, b] = [await page.locator('#cliTitle').boundingBox(), await page.locator('#cliActions button.primary').boundingBox()];
    if (b.y > t.y + t.height || b.x < t.x) throw new Error('Update all is not beside the title');
    // Connect apps' frame: a line under the title and over the buttons, which stay put while the rows alone scroll.
    if (Math.abs(b.y + b.height / 2 - (t.y + t.height / 2)) > 4) throw new Error('Update all is not level with the title');
    await page.click('#cliApps .updrest summary');
    const frame = await page.evaluate(() => {
      const css = (id) => getComputedStyle(document.getElementById(id));
      return { over: css('cliTitle').borderBottomWidth, under: css('cliActions').borderTopWidth, sheet: css('cliPanel').overflowY, rows: css('cliApps').overflowY,
        inner: getComputedStyle(document.querySelector('#cliApps .updrest .fixrows')).maxHeight };
    });
    if (JSON.stringify(frame) !== JSON.stringify({ over: '1px', under: '1px', sheet: 'hidden', rows: 'auto', inner: 'none' })) throw new Error('the frame: ' + JSON.stringify(frame));
  } },
  // Once run: the job's rows while it runs, then each row says what happened, by the log's Updated line.
  { name: 'Update apps, once done, says Updated on each row it moved', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'mealie'] }, updatePlan: twoUpdates, cliLog: { 'update-all': ['Updated: Navidrome 0.53.3 → 0.54.0, Mealie (a newer build).'] } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliActions button:text-is("Update all")');
    await page.waitForSelector('#cliActions button:text-is("Done")', { timeout: 10000 });
    const rows = await updateRows(page);
    if (rows.join(' | ') !== 'Navidrome What’s new / Updated | Mealie / Updated') throw new Error(`rows: ${rows.join(' | ')}`);
    if (await title(page) !== 'Updated 2 apps') throw new Error(`the title: ${await title(page)}`);
    if (await page.isVisible('.updsay') || await sheetButtons(page) !== 'Done*') throw new Error('it still offers to update');
    if ((await page.evaluate(() => window.__MOCK.homelabRan || [])).join() !== 'update-all') throw new Error('Update all did not run once');
    if (await page.isVisible('#cliProgress')) throw new Error('the bar stayed once done');
  } },
  // One app alone: only it runs, its row says so, and the other can still be updated.
  { name: 'Update apps: one app updated alone, the other still ready', screen: 'status', mock: { updatePlan: twoUpdates, actionLog: { update: ['Updated: Navidrome 0.53.3 → 0.54.0.'] } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliApps li[data-key="navidrome"] button:text-is("Update")');
    await page.waitForSelector('#cliApps li[data-key="navidrome"] .fixdo:has-text("Updated")', { timeout: 10000 });
    const ran = await page.evaluate(() => [(window.__MOCK.acted || []).join(), (window.__MOCK.homelabRan || []).join()]);
    if (ran.join('|') !== 'navidrome,update|') throw new Error(`ran: ${ran}`);
    if (await title(page) !== '1 update ready') throw new Error(`the title: ${await title(page)}`);
    if ((await updateRows(page))[1] !== 'Mealie / Update') throw new Error(`rows: ${(await updateRows(page)).join(' | ')}`);
    // One left has its own Update, so no Update all beside it (negative).
    if (await sheetButtons(page) !== 'Done') throw new Error(`buttons: ${await sheetButtons(page)}`);
    await assertCleanLayout(page);
  } },
  // One that didn't work says why and what to do, in a few words, with Try again; never the command's words (negative).
  { name: 'Update apps: one that didn’t update says why, and can be tried again', screen: 'status', mock: { updatePlan: twoUpdates, homelabFails: { 'update-all': 'not updated: mealie (the rest were)' }, cliLog: { 'update-all': ['✗ mealie: could not reach ghcr.io; check the internet connection', 'Updated: Navidrome 0.53.3 → 0.54.0.'] },
    status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running', health: 'healthy' } : a)) } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliActions button:text-is("Update all")');
    await page.waitForSelector('#cliApps li[data-key="mealie"] .bad', { timeout: 10000 });
    const rows = await updateRows(page);
    if (rows.join(' | ') !== 'Navidrome What’s new / Updated | Mealie It couldn’t be downloaded: check the internet connection / Try again') throw new Error(`rows: ${rows.join(' | ')}`);
    if (await title(page) !== '1 app didn’t update') throw new Error(`the title: ${await title(page)}`);
    if (/ghcr\.io|not updated:|Logs/.test(await page.textContent('#cliApps'))) throw new Error('the command’s words are in a row');
    await assertCleanLayout(page);
    await page.click('#cliApps li[data-key="mealie"] button:text-is("Try again")');
    await page.waitForFunction(() => (window.__MOCK.acted || []).join() === 'mealie,update', null, { timeout: 5000 });
  } },
  // Two that failed for two reasons: each says its own, never the other's (they all said the first).
  { name: 'Update apps: two that didn’t update each say their own reason', screen: 'status', mock: { updatePlan: twoUpdates, homelabFails: { 'update-all': 'not updated: navidrome, mealie (the rest were)' }, cliLog: { 'update-all': ['Updating navidrome', 'write /data: no space left on device', '! navidrome: exit status 1', 'Updating mealie', '! mealie: could not reach ghcr.io; check the internet connection'] },
    status: { ...status, apps: status.apps.map((a) => (['navidrome', 'mealie'].includes(a.id) ? { ...a, state: 'running', health: 'healthy' } : a)) } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliActions button:text-is("Update all")');
    await page.waitForSelector('#cliApps li[data-key="mealie"] .bad', { timeout: 10000 });
    const rows = await updateRows(page);
    if (rows.join(' | ') !== 'Navidrome The disk is full: free some space first / Try again | Mealie It couldn’t be downloaded: check the internet connection / Try again') throw new Error(`rows: ${rows.join(' | ')}`);
    if (await title(page) !== '2 apps didn’t update') throw new Error(`the title: ${await title(page)}`);
    await assertCleanLayout(page);
  } },
  // The owner (Dec 27): qBittorrent said only "Something went wrong: try again" while its VPN was down.
  ...[['left as it is', "! mealie: Gluetun isn't connected, so it was left as it is"], ['refused by Docker', 'dependency failed to start: container homelab_media_automation-gluetun-1 is unhealthy']].map(([how, line]) => (
    { name: `Update apps: an app whose VPN is down says so, ${how}`, screen: 'status', mock: { updatePlan: twoUpdates, homelabFails: { 'update-all': 'not updated: mealie (the rest were)' }, cliLog: { 'update-all': ['Updated: Navidrome 0.53.3 → 0.54.0.', line] },
      status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running', health: 'healthy' } : a)) } }, run: async (page) => {
      await openUpdates(page);
      await page.click('#cliActions button:text-is("Update all")');
      await page.waitForSelector('#cliApps li[data-key="mealie"] .bad:text-is("The VPN isn’t connected: fix Gluetun first")', { timeout: 10000 });
      if (await page.locator('#cliApps :text("Something went wrong")').count()) throw new Error('it still says only that something went wrong');
      await assertCleanLayout(page);
    } })),
  // One an update left stopped isn't told to try again: its page is where to look.
  { name: 'Update apps: an app the update left stopped opens its page', screen: 'status', mock: { updatePlan: twoUpdates, homelabFails: { 'update-all': 'not updated: mealie (the rest were)' }, cliLog: { 'update-all': ['Updated: Navidrome 0.53.3 → 0.54.0.'] },
    status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'stopped' } : a)) } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliActions button:text-is("Update all")');
    await page.waitForSelector('#cliApps li[data-key="mealie"] .bad:text-is("It stopped: open its page")', { timeout: 10000 });
    await page.click('#cliApps li[data-key="mealie"] button:text-is("Open")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    await page.waitForSelector('#appUpdates', { timeout: 5000 });
  } },
  // An app the check couldn't tell, moved by Update all: it gets its row, so the count in the title is the rows' (it said
  // Updated 1 app over rows that all said Not updated); one already on its newest says so, with nothing to press.
  { name: 'Update apps, once done, gives a row to an app it moved from the fold', screen: 'status', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja'] }, updatePlan: { apps: [
    { id: 'navidrome', name: 'Navidrome', news: '' }, { id: 'tdarr', name: 'Tdarr', news: '', image: 'ready' }, { id: 'komga', name: 'Komga', news: '', image: 'ready' }, { id: 'vikunja', name: 'Vikunja', news: 'current' },
  ], held: [] } }, run: async (page) => {
    await openUpdates(page);
    await page.click('#cliActions button:text-is("Update all")');
    await page.waitForSelector('#cliApps .updrows > .fixrows li[data-key="navidrome"] .fixdo:has-text("Updated")', { timeout: 10000 });
    if ((await updateRows(page)).join(' | ') !== 'Tdarr / Already up to date | Komga / Already up to date | Navidrome / Updated') throw new Error(`rows: ${(await updateRows(page)).join(' | ')}`);
    if (await page.locator('#cliApps .updrest li[data-key="navidrome"]').count()) throw new Error('Navidrome is in the fold too');
  } },
  // Only apps that couldn't be checked besides the up to date: no tick claiming everything is (negative), and Check again.
  { name: 'Update apps with nothing newer known', screen: 'status', mock: { updatePlan: { apps: [{ id: 'vikunja', name: 'Vikunja', news: 'current' }, { id: 'tailscale', name: 'Tailscale', news: 'newer', newest: 'v1.106.7' }], held: [] } }, run: async (page) => {
    await openUpdates(page);
    if (await title(page) !== 'No updates found') throw new Error(`the title: ${await title(page)}`);
    // Close is by Check again, as it is on every other sheet, not up in Update all's corner.
    const tops = await page.$$eval('#cliActions button', (bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return (r.top + r.bottom) / 2; }));
    if (tops.length !== 2 || Math.abs(tops[0] - tops[1]) > 1) throw new Error(`Check again and Close aren't side by side: ${tops.join(' ')}`);
    if (await page.locator('#cliApps .updrows > .fixrows').count()) throw new Error('rows with nothing to show');
    if (await page.locator('#cliApps .fixtick').count()) throw new Error('a tick says every app is up to date');
    if ((await page.textContent('.updrest summary')).trim() !== '1 app is up to date · 1 couldn’t be checked') throw new Error(`the fold: ${await page.textContent('.updrest summary')}`);
    if (!/^Check again,Close/.test(await sheetButtons(page))) throw new Error(`buttons: ${await sheetButtons(page)}`);
    await page.click('#cliActions button:text-is("Check again")');
    await page.waitForFunction(() => window.__MOCK.calls.UpdatePlan === 2, null, { timeout: 5000 });
  } },
  // What an update closes is said on its row, those first; an update that closes none says nothing (negative).
  { name: 'Update apps: an update that closes a security hole says so, first', screen: 'status', mock: { updatePlan: { apps: [{ id: 'mealie', name: 'Mealie', news: '', image: 'ready' }, { id: 'vikunja', name: 'Vikunja', news: '', image: 'ready', fixes: ['CVE-2026-1'] }, { id: 'navidrome', name: 'Navidrome', news: '', image: 'ready', fixes: ['CVE-2026-1', 'CVE-2026-2'] }], held: [] } }, run: async (page) => {
    await openUpdates(page);
    const rows = await page.$$eval('#cliApps .updrows > .fixrows > li .fixname', (l) => l.map((e) => [...e.children].map((c) => c.textContent).join(': ')));
    if (rows.join(' | ') !== 'Navidrome: Closes 2 critical security holes | Vikunja: Closes a critical security hole | Mealie') throw new Error(`rows: ${rows.join(' | ')}`);
    await assertCleanLayout(page);
  } },
  // Nothing to update: it says so, and there's nothing to press but Close (the owner, Dec 22; it offered Update all).
  { name: 'Update apps with every app up to date', screen: 'status', mock: { updatePlan: { apps: [{ id: 'vikunja', name: 'Vikunja', news: 'current' }, { id: 'mealie', name: 'Mealie', news: 'current' }], held: [] } }, run: async (page) => {
    await openUpdates(page);
    if (await title(page) !== 'Everything is up to date') throw new Error(`the title: ${await title(page)}`);
    if (await page.locator('#cliApps .updrows > .fixrows').count()) throw new Error('rows with nothing to show');
    if (await sheetButtons(page) !== 'Close*') throw new Error(`buttons: ${await sheetButtons(page)}`);
  } },
  // Check for an update on an app's page: the same simple sheet with that app alone (the owner, Dec 22), what's new
  // open from the start; no Now and Newest figures, versions with build numbers, nor "None published" (negative).
  { name: 'Update from an app’s page: the simple sheet with that app alone, What’s new open', screen: 'app:vikunja', mock: { appUpdatePlan: { vikunja: { id: 'vikunja', name: 'Vikunja', news: 'new', image: 'ready', running: 'v0.24.4', newest: 'v0.24.6', releases: 2, page: 'https://github.com/go-vikunja/vikunja/releases' } }, releaseNotes: { vikunja: { app: 'vikunja', repo: 'go-vikunja/vikunja', running: 'v0.24.4', placed: true, page: 'https://github.com/go-vikunja/vikunja/releases', releases: [
    { tag: 'v0.24.6', when: '2026-10-12T09:00:00Z', url: 'https://github.com/go-vikunja/vikunja/releases/tag/v0.24.6', notes: 'Fixes\n- Reminders are sent once again' },
    { tag: 'v0.24.5', name: 'Security release', when: '2026-09-30T09:00:00Z', url: 'https://github.com/go-vikunja/vikunja/releases/tag/v0.24.5', notes: '- Link shares respect their expiry' },
  ] } }, actionLog: { update: ['Updated: Vikunja'] } }, run: async (page) => {
    await checkUpdate(page);
    if (await title(page) !== 'Update Vikunja') throw new Error(`the title: ${await title(page)}`);
    await page.waitForSelector('#cliApps .updnews:has-text("Version v0.24.4 → v0.24.6")', { timeout: 5000 });
    await page.waitForSelector('#cliApps .updnews strong:text-is("Security release")');
    if (!/It restarts as it updates/.test(await page.textContent('#cliApps .updsay'))) throw new Error('no word that it restarts');
    if ((await updateRows(page)).length !== 1 || await page.locator('#cliApps .updrest').count()) throw new Error('other apps are in it');
    if (await page.locator('#cliPanel .notes, #notesNow, #notesNewest').count()) throw new Error('the old sheet is still there');
    if (await sheetButtons(page) !== 'Close') throw new Error(`buttons: ${await sheetButtons(page)}`);
    if (!await page.evaluate(() => !!window.__MOCK.calls.AppUpdatePlan)) throw new Error('it did not ask for the one app');
    await page.click('#cliApps button[aria-label="Update Vikunja"].primary');
    await page.waitForSelector('#cliTitle:text-is("Updated Vikunja")', { timeout: 10000 });
    if (await sheetButtons(page) !== 'Done*') throw new Error(`buttons: ${await sheetButtons(page)}`);
  } },
  { name: 'Update from an app’s page, already up to date: it says so, with Close alone', screen: 'app:vikunja', mock: { appUpdatePlan: { vikunja: { id: 'vikunja', name: 'Vikunja', news: 'current', image: 'current', running: 'v0.24.6' } } }, run: async (page) => {
    await checkUpdate(page);
    if (await title(page) !== 'Vikunja is up to date') throw new Error(`the title: ${await title(page)}`);
    if ((await updateRows(page)).length) throw new Error('rows for an app with nothing to do');
    if (await sheetButtons(page) !== 'Close*') throw new Error(`buttons: ${await sheetButtons(page)}`);
  } },
  // An app that can't be checked (no registry's word) can still be updated.
  { name: 'Update from an app’s page, not checked: it says so, and Update is still there', screen: 'app:vikunja', mock: { appUpdatePlan: { vikunja: { id: 'vikunja', name: 'Vikunja', news: '' } }, actionLog: { update: ['Already up to date: Vikunja'] } }, run: async (page) => {
    await checkUpdate(page);
    if ((await updateRows(page)).join() !== 'Vikunja Couldn’t be checked / Update') throw new Error(`rows: ${await updateRows(page)}`);
    if (await page.locator('#cliApps .fixtick').count()) throw new Error('a tick says it is up to date');
    await page.click('#cliApps button[aria-label="Update Vikunja"]');
    await page.waitForSelector('#cliTitle:text-is("Vikunja is up to date")', { timeout: 10000 });
  } },
  // The owner (Dec 25): "the update flow should feel perfect and polished". On a phone: said on Home, pressed there, followed
  // through the app closing and opening again on the computer, and said to be in, on the new page.
  { name: 'The web page: an update is said on Home, followed to its end, and said to be in', screen: 'status', served: true, phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.74.0', drive: 'Hobbies', notes: ['Updates look tidier', 'Backups finish sooner'] },
    wizardSteps: [{ step: 'files', percent: 20 }, { step: 'app', percent: 72 }, 'away', 'away'] }, run: async (page) => {
    const line = (words) => page.waitForSelector(`#updateLine:has-text("${words}")`, { timeout: 9000 });
    await line('Homelab Wizard 0.74.0 is ready');
    await line('Then click Allow on your Mac, for the Hobbies drive');
    await page.waitForTimeout(400);
    await assertCleanLayout(page);
    await shooter(page)('flow-phone-ready');
    await page.click('#updateWhatsNew');
    await page.waitForSelector('#whatsNewSheet li:has-text("Backups finish sooner")');
    await assertCleanLayout(page);
    await page.click('#whatsNewUpdate');
    await page.waitForSelector('#whatsNewSheet', { state: 'hidden' });
    await line('Updating to 0.74.0…');
    if (await page.locator('#updateNow, #updateLater').count()) throw new Error('still offered while it goes in');
    await line('Downloading');
    if (Number(await page.getAttribute('#updateLine [role="progressbar"]', 'aria-valuenow')) !== 72) throw new Error('the bar is not where the update is');
    await assertCleanLayout(page);
    await shooter(page)('flow-phone-going');
    await line('Homelab Wizard opens again by itself');
    await line('Updated to 0.74.0');
    await page.waitForFunction(() => !sessionStorage.getItem('homelab.updated'), null, { timeout: 9000 });
    await line('Updated to 0.74.0');
    await page.waitForTimeout(500);
    await assertCleanLayout(page);
    await shooter(page)('flow-phone-done');
    await page.click('#updateClose');
    await page.waitForSelector('#updateLine', { state: 'hidden' });
  } },
  { name: 'The web page: Later puts an update away until a newer one, and Settings keeps it', screen: 'status', phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.74.0' } }, run: async (page) => {
    await page.click('#updateLater', { timeout: 9000 });
    await page.waitForSelector('#updateLine', { state: 'hidden' });
    // What Later kept is what the next opening reads. (The preview is a file: Chromium now and then drops a file page's
    // storage as it reloads, a marker of the test's own too, so it's put back as it was kept.)
    const kept = await page.evaluate(() => localStorage.getItem('homelab.updateLater'));
    if (!kept) throw new Error('Later kept nothing');
    await page.addInitScript((v) => localStorage.setItem('homelab.updateLater', v), kept);
    await page.reload();
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 9000 });
    await page.waitForTimeout(500);
    if (await page.isVisible('#updateLine')) throw new Error('it came back');
    await page.click('nav button[data-screen="settings"]');
    await webSettingsPage(page, 'This Mac');
    await page.waitForSelector('#updateWizard', { timeout: 5000 });
  } },
  // This Mac has the update in its Updates: the bar at the top said it a second time.
  ...[[390, 844], [820, 1180]].map(([w, h]) => ({ name: `The web page: This Mac says an update once, at ${w}`, screen: 'status', phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.74.0', notes: ['Backups finish sooner'] }, wizardSteps: [{ step: 'app', percent: 60 }, { error: 'GitHub did not answer' }] }, run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#updateLine:not([hidden]) #updateNow', { timeout: 9000 });
    await page.click('nav button[data-screen="settings"]');
    await page.waitForTimeout(200);
    if (!(await page.isVisible('#updateLine'))) throw new Error('the bar is gone from the list of settings too');
    await webSettingsPage(page, 'This Mac');
    await page.waitForSelector('#updateWizard', { timeout: 5000 });
    if (await page.isVisible('#updateLine')) throw new Error('the update is said twice');
    await assertCleanLayout(page);
    await shooter(page)(`this-mac-update-${w}`);
    // What it brings is still a tap away, and so is how it goes.
    await page.click('#showWhatsNew', { timeout: 3000 });
    await page.waitForSelector('#whatsNewSheet:has-text("Backups finish sooner")', { timeout: 3000 });
    await page.locator('#whatsNewSheet button:text-is("Close")').click({ timeout: 3000 });
    await page.click('#updateWizard');
    await page.waitForSelector('#updateLine.failed:has-text("GitHub did not answer")', { timeout: 9000 });
    if (!(await page.isVisible('#updateLine'))) throw new Error('an update that failed says nothing');
  } })),
  { name: 'The web page: an update that stops says why, and can be tried again', screen: 'status', phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.74.0' }, wizardSteps: [{ step: 'app', percent: 60 }, { error: 'GitHub did not answer' }] }, run: async (page) => {
    await page.click('#updateNow', { timeout: 9000 });
    await page.waitForSelector('#updateLine.failed:has-text("GitHub did not answer")', { timeout: 9000 });
    await page.waitForTimeout(300);
    await assertCleanLayout(page);
    await shooter(page)('flow-phone-failed');
    await page.click('#updateRetry');
    await page.waitForSelector('#updateLine:has-text("Updated to 0.74.0")', { timeout: 12000 });
  } },
  { name: 'The web page: an update begun on the computer is followed, not offered', screen: 'status', served: true, phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.74.0', step: 'files', percent: 40 } }, run: async (page) => {
    await page.waitForSelector('#updateLine:has-text("Updating to 0.74.0…")', { timeout: 9000 });
    if (await page.locator('#updateNow').count()) throw new Error('offered while it goes in');
    if (await page.evaluate(() => window.__MOCK.wizardAsked)) throw new Error('asked for by itself');
  } },
  ...[[['companion'], {}, 'a device that only looks'], [['companion', 'can-change'], { asks: true }, 'an update that needs the computer']].map(([phone, more, what]) => (
    { name: `The web page: Home says nothing of an update to ${what}`, screen: 'status', phone, mock: { wizard: { ready: true, version: '0.74.0', ...more } }, run: async (page) => {
      await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 9000 });
      await page.waitForTimeout(500);
      if (await page.isVisible('#updateLine')) throw new Error(await page.textContent('#updateLine'));
    } })),
];
