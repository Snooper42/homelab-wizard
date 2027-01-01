// Home's smokes: the overview: its cards, the yellow and Fix it, crash notes, Setup's steps, media automation's place.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { backups, crashed, host, setup, status, stoppedByItself, watchdog } from '../fixtures/home.mjs';
import { cardMark, cardSays, findApp, homeCards, homeCount, homeRows, tileWords, toSetup, toStatusPart } from '../fixtures/steps.mjs';
import { finAdd } from '../fixtures/steps-finances.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

export const homeOverviewSmokes = [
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
  { name: 'Status lines up: More… beside Update apps, and every category name in one column', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 5000 });
    const [update, more] = await Promise.all(['#updateAll', '#statusMore'].map((s) => page.locator(s).boundingBox()));
    if (Math.abs(update.y - more.y) > 1 || Math.abs(update.height - more.height) > 1) throw new Error(`Update apps ${JSON.stringify(update)}, More… ${JSON.stringify(more)}`);
    const lefts = await page.$$eval('#statusPanelCard .ovname', (els) => els.map((e) => Math.round(e.getBoundingClientRect().left)));
    if (new Set(lefts).size > 2) throw new Error(`category names start at ${lefts.join(', ')}`);
  } },
  { name: 'After a crash, Status says so and sends the report', screen: 'status', mock: { crash: crashed }, run: async (page) => {
    await page.waitForSelector('#crashNote:not([hidden]) strong:has-text("The background agent stopped unexpectedly yesterday")', { timeout: 5000 });
    await page.click('#crashNote button:has-text("Send the report")');
    await page.waitForSelector('#settings.screen.active #thisMacCard:not(.offpage)', { timeout: 5000 });
    await page.waitForSelector('#emailReport', { timeout: 10000 });
    const [ran, seen] = await page.evaluate(() => [window.__MOCK.homelabRan || [], window.__MOCK.crashSeen]);
    if (!ran.includes('report') || !seen) throw new Error(`report run: ${ran}, seen: ${seen}`);
  } },
  { name: 'The web page after a crash: the note, and its report is made there', screen: 'status', phone: ['companion', 'can-change'], mock: { crash: { who: crashed.who, when: crashed.when } }, run: async (page) => {
    await page.waitForSelector('#crashNote:not([hidden]) strong:has-text("stopped unexpectedly")', { timeout: 5000 });
    if (/undefined|\(\)/.test(await page.textContent('#crashNote'))) throw new Error(await page.textContent('#crashNote'));
    await page.click('#crashNote button:has-text("Send the report")');
    await page.waitForSelector('#phoneReport:text-is("Share the report"):not([disabled])', { timeout: 6000 });
    if (!(await page.evaluate(() => window.__MOCK.crashSeen)) || !(await page.isVisible('#status.active'))) throw new Error('left Home, or the note stays');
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
  // Fix it (the owner's mock-up, Dec 19): a row per app from what Fix it would do (homelab fix --json), why and what;
  // Fix N apps runs it and each row says Fixed. No raw log, no "Fix these".
  // The owner (Dec 20, a picture of Fix 1 app): the sheet's buttons sat 2px under its rows. Fix it, Update apps and
  // Remove old containers leave the same clear gap between their rows and their buttons as at the sheet's sides.
  { name: 'Fix it, Update apps and Remove old containers keep a clear gap, then a line, above their buttons', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) },
    fixPlan: { runtime: true, items: [{ kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }] }] },
    updatePlan: { apps: [{ id: 'navidrome', name: 'Navidrome', news: 'new', running: '0.53.3', newest: '0.54.0', releases: 1, page: 'https://github.com/navidrome/navidrome/releases' }, { id: 'mealie', name: 'Mealie', news: 'current' }], held: [] } }, run: async (page) => {
    const gap = (rows) => page.evaluate((sel) => { const l = document.querySelector(sel).getBoundingClientRect(), f = document.querySelector('#cliActions').getBoundingClientRect(), b = document.querySelector('#cliActions button:not(.primary)').getBoundingClientRect(); return [Math.round(f.top - l.bottom), Math.round(b.top - f.top)]; }, rows);
    const sheets = [
      ['Fix it', async () => page.click('#fixIt'), '#cliPanel .fixrows'],
      ['Update apps', async () => page.click('#updateAll'), '#cliApps .updrows'],
      ['Remove old containers', async () => { await page.click('#statusMore'); await page.click('#cleanup'); }, '#cliApps .cleanrows'],
    ];
    for (const [what, open, rows] of sheets) {
      await open();
      await page.waitForSelector(rows + ' li', { timeout: 5000 });
      await page.waitForTimeout(250);
      const g = await gap(rows);
      if (g.some((px) => px < 12 || px > 18)) throw new Error(`${what}: ${g[0]}px from its rows to the line, ${g[1]}px from the line to its buttons`);
      await page.click(`#cliActions button:text-is("${what === 'Update apps' ? 'Close' : 'Cancel'}")`);
      await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 5000 });
    }
  } },
  { name: 'Fix it shows a row per app, then Fixed', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) },
    fixPlan: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }, { kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }] }] } }, run: async (page) => {
    await page.click('#fixIt');
    await page.waitForSelector('#cliPanel .fixrows li[data-key="unwell:navidrome"]', { timeout: 5000 });
    if ((await page.textContent('#cliTitle')).trim() !== 'Fix 2 apps') throw new Error('title: ' + await page.textContent('#cliTitle'));
    const rows = await page.$$eval('#cliPanel .fixrows li', (ls) => ls.map((l) => l.textContent.trim()));
    if (!/Navidrome.*Not answering.*Restart$/.test(rows[0]) || !/Prowlarr.*Settings changed.*Restart with new settings$/.test(rows[1])) throw new Error('rows: ' + JSON.stringify(rows));
    if (await page.locator('#cliActions button:has-text("Fix these")').count()) throw new Error('the old Fix these button');
    if (await page.locator('#cliPanel :is(pre, details)').count()) throw new Error('a raw log in the sheet');
    const buttons = await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent.trim()));
    if (buttons.join('|') !== 'Cancel|Fix 2 apps') throw new Error('buttons: ' + buttons.join(', '));
    await page.click('#cliActions button:has-text("Fix 2 apps")');
    await page.waitForSelector('#cliPanel .fixrows li[data-key="changed:prowlarr"] .muted:text-is("Fixed")', { timeout: 8000 });
    if (await page.locator('#cliPanel .fixrows .bad').count()) throw new Error('a row said it didn\'t work');
    if ((await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent.trim()))).join('|') !== 'Done') throw new Error('not Done alone');
    await page.click('#cliActions button:has-text("Done")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
  } },
  // A fix that didn't take: still in the plan read after, its row says Didn't work, with the way to its app's page; Try again.
  { name: 'Fix it says which app it couldn\'t fix, and opens its page', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) },
    fixPlan: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }, { kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }] }] },
    fixPlanAfter: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] } }, run: async (page) => {
    await page.click('#fixIt');
    await page.click('#cliActions button:has-text("Fix 2 apps")', { timeout: 5000 });
    await page.waitForSelector('#cliPanel .fixrows li[data-key="unwell:navidrome"] .bad:has-text("Didn’t work")', { timeout: 8000 });
    await page.waitForSelector('#cliPanel .fixrows li[data-key="changed:prowlarr"] .muted:text-is("Fixed")', { timeout: 3000 });
    if ((await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent.trim()))).join('|') !== 'Try again|Done') throw new Error('no Try again');
    await page.click('#cliPanel .fixrows li[data-key="unwell:navidrome"] button:text-is("Open its page")');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    await page.waitForSelector('#app.active h1:text-is("Navidrome")', { timeout: 5000 });
  } },
  // A relative's Mac, Dec 25: Duplicati couldn't be installed for want of the media drive, and Fix it said only Didn't
  // work, with Logs of an app that has none.
  { name: 'Fix it: an app whose drive isn’t there says so, and offers where the media lives', screen: 'status', mock: { status: { ...status, missing: 1, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'missing', health: undefined } : a)) },
    fixPlan: { runtime: true, items: [{ kind: 'down', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] }, fixPlanAfter: { runtime: true, items: [{ kind: 'down', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] },
    cliLog: { fix: ['  Skip (1)', '    =  navidrome  the media drive /Volumes/Media is not mounted'] } }, run: async (page) => {
    await page.click('#fixIt');
    await page.click('#cliActions button:has-text("Fix 1 app")', { timeout: 5000 });
    const row = '#cliPanel .fixrows li[data-key="down:navidrome"]';
    await page.waitForSelector(`${row} .fixname .muted:has-text("Its folders are on a drive that isn’t here")`, { timeout: 8000 });
    if (await page.locator(`${row} button:has-text("Open its page")`).count()) throw new Error('two ways on');
    await page.click(`${row} button:text-is("Choose folder…")`);
    await page.waitForSelector('#tidy.active .tidyplaces', { timeout: 5000 });
    if (await page.isVisible('#cliPanel')) throw new Error('the sheet stays over it');
  } },
  // The owner (Dec 22, 0.69.1): Apply new settings, pressed for Calibre-Web Automated, showed nothing: its new image was
  // coming down, and a failure would have said nothing either. It opens a sheet that says how it goes, then why it
  // didn't work in a few words, what the command said on hover and never in the row (negative), with Try again.
  { name: 'Apply new settings shows it at work, and why it didn’t work', screen: 'status', mock: {
    status: { ...status, missing: 0, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, settingsChanged: true } : { ...a, state: 'running', health: 'healthy', notAnswering: '' })) },
    actionLog: { restart: [' Image crocodilestick/calibre-web-automated:latest Pulling'] }, actionDelay: 900,
    actionError: 'homelab restart: open /Volumes/Media/Books/metadata.db: operation not permitted' }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await cardSays(page, '#statusApps', true);
    await page.click('.statepop button:text-is("Apply")');
    const row = page.locator('#cliPanel .fixrows li[data-key="navidrome"]');
    await row.locator('.fixdo:has-text("Downloading…")').waitFor({ timeout: 5000 });
    if ((await page.textContent('#cliTitle')) !== 'Applying new settings') throw new Error(`the title: ${await page.textContent('#cliTitle')}`);
    await assertCleanLayout(page);
    await row.locator('.bad:text-is("Didn’t work")').waitFor({ timeout: 8000 });
    if ((await page.textContent('#cliTitle')) !== 'New settings not applied') throw new Error(`the title once done: ${await page.textContent('#cliTitle')}`);
    const why = row.locator('.fixname .muted');
    if ((await why.textContent()) !== 'Its files couldn’t be read: allow Homelab under Privacy & Security › Files & Folders') throw new Error(`why: ${await why.textContent()}`);
    if (!/operation not permitted/.test(await why.getAttribute('title'))) throw new Error('what the command said is not on hover');
    if (/metadata\.db|homelab restart|Settings changed|Downloading/.test(await page.textContent('#cliPanel .fixrows'))) throw new Error('the command’s words, or an old state, are in the row');
    await assertCleanLayout(page);
    // Tried again and done: applied, Done alone, and the amber gone from Home.
    await page.evaluate(() => { window.__MOCK.actionError = ''; });
    await page.click('#cliActions button:text-is("Try again")');
    await page.waitForSelector('#cliTitle:text-is("New settings applied")', { timeout: 8000 });
    if ((await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent.trim()))).join('|') !== 'Done') throw new Error('not Done alone');
    await page.click('#cliActions button:text-is("Done")');
    await cardMark(page, '#statusApps', 'all good');
  } },
  // The same from homelab fix's own log: each app's reason on its row.
  { name: 'Fix it says why an app didn’t take its new settings', screen: 'status', mock: {
    fixPlan: { runtime: true, items: [{ kind: 'changed', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] },
    fixPlanAfter: { runtime: true, items: [{ kind: 'changed', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] },
    status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, settingsChanged: true } : { ...a, state: 'running', health: 'healthy', notAnswering: '' })) },
    cliLog: { fix: ['[1/1] Recreating the apps whose settings changed', '  ! recreate navidrome, komga: copying /Volumes/Media/Books/metadata.db: the database is damaged: page 4'] } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.click('#fixIt', { timeout: 5000 });
    await page.click('#cliActions button:has-text("Fix 1 app")', { timeout: 5000 });
    const why = page.locator('#cliPanel .fixrows li[data-key="changed:navidrome"]:has(.bad) .fixname .muted');
    await why.waitFor({ timeout: 8000 });
    if ((await why.textContent()) !== 'Its library’s database is damaged, so it was left as it is') throw new Error(`why: ${await why.textContent()}`);
    await assertCleanLayout(page);
  } },
  // The owner (Dec 21, 0.68.0): Fix it after Update apps kept the old job on screen: its bar at Freeing space · 2 of 2
  // over the finished rows, under Fix 4 things. The run starts clean, keeps its own rows, and ends with no bar.
  { name: 'Fix it after an update: none of its rows or bar, and a title that says how it went', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) },
    updatePlan: { apps: [{ id: 'mealie', name: 'Mealie', news: 'new', running: '1.0', newest: '1.1', releases: 1 }], held: [] }, jobApps: { 'update-all': ['mealie'] },
    cliSteps: { fix: ['Restarting prowlarr', 'Freeing space'] }, homelabDelay: 900,
    fixPlan: { runtime: true, items: [{ kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }] }, { kind: 'space' }] },
    fixPlanAfter: { runtime: true, items: [{ kind: 'space' }] } }, run: async (page) => {
    await page.click('#updateAll', { timeout: 5000 });
    await page.click('#cliApps li[data-key="mealie"] button:text-is("Update")', { timeout: 5000 });
    await page.click('#cliActions button:text-is("Done")', { timeout: 15000 });
    await page.click('#fixIt', { timeout: 5000 });
    await page.click('#cliActions button:text-is("Fix 2 things")', { timeout: 5000 });
    await page.waitForSelector('#cliProgress .step:text-is("Freeing space · 2 of 2")', { timeout: 5000 });
    // An app the fix starts is a row already: the job draws no list of its own over them, nor the update's.
    await page.evaluate(() => window.__emit('job:app', { app: 'prowlarr', name: 'Prowlarr', stage: 'starting', words: 'Starting', percent: -1, done: false }));
    if (await page.locator('#cliApps .jobapps').count() || (await page.locator('#cliApps .fixrows li').count()) !== 2) throw new Error('the job\'s rows over Fix it\'s: ' + await page.textContent('#cliApps'));
    await page.waitForSelector('#cliActions button:text-is("Done")', { timeout: 8000 });
    if (await page.isVisible('#cliProgress')) throw new Error('the bar stayed: ' + await page.textContent('#cliProgress .step'));
    if ((await page.textContent('#cliTitle')).trim() !== 'Fixed 1 of 2') throw new Error('title: ' + await page.textContent('#cliTitle'));
    if ((await page.textContent('#cliPanel .fixrows li[data-key="space"] .bad')) !== 'Still full') throw new Error('the disk\'s row: ' + await page.textContent('#cliPanel .fixrows li[data-key="space"]'));
  } },
  // Nothing to fix: says so, with Close alone (it offered Fix these over "nothing to fix" before).
  { name: 'Fix it with nothing to fix says so, Close alone', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) } }, run: async (page) => {
    await page.click('#fixIt');
    await page.waitForSelector('#cliPanel .fixclear:has-text("All apps running")', { timeout: 5000 });
    if ((await page.textContent('#cliTitle')).trim() !== 'Nothing to fix') throw new Error('title: ' + await page.textContent('#cliTitle'));
    if ((await page.$$eval('#cliActions button', (bs) => bs.map((b) => b.textContent.trim()))).join('|') !== 'Close') throw new Error('more than Close');
    if (await page.locator('#cliPanel .fixrows').count()) throw new Error('rows with nothing to fix');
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
    // "Finds and downloads what you ask for in Seerr" with it). Its apps are inside, a click away.
    if (await page.locator('#statusPanel .ovrow[data-key="media-automation"] .ovname .muted').count()) throw new Error('a line still sits under Media automation');
    await page.click('#statusPanel .ovrow[data-key="media"]');
    await page.waitForSelector('#statusPart .cattile .catname:text-is("Seerr")', { timeout: 5000 });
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
      if (!d) return [t, null];
      const c = getComputedStyle(d, '::before'), sign = c.content === 'none' ? 'none' : c.maskImage || c.webkitMaskImage;
      return [t, { sign, wide: parseFloat(c.width) || 0, ink: c.backgroundColor }];
    })));
    for (const forced of ['none', 'active']) {
      await page.emulateMedia({ forcedColors: forced });
      const s = await shapes();
      // Each sign is a mask of its own, wide enough to read, and still inked when the system picks the colours.
      const drawn = (m) => m && m.sign.startsWith('url(') && m.wide >= 12 && !/, 0\)$|transparent/.test(m.ink);
      if (s.ok?.sign !== 'none' || !drawn(s.warn) || !drawn(s.bad) || s.warn.sign === s.bad.sign || s.warn.ink === s.bad.ink) throw new Error(`forced colours ${forced}: ${JSON.stringify(s)}`);
    }
    await page.emulateMedia({ forcedColors: 'none' });
  } },
  { name: 'A homelab with no apps yet: Status says to choose some, with no empty list', screen: 'status', mock: { status: { ...status, apps: [], savings: 0 } }, run: async (page) => {
    await page.waitForSelector('#statusEmpty:has-text("No apps yet")', { timeout: 5000 });
    for (const sel of ['#tiles .tile', '#status table.grouped', '#statusAll']) if (await page.isVisible(sel)) throw new Error(`${sel} shows with no apps`);
    await page.click('#statusEmpty button:text-is("Find an app")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    // With no apps yet, the starter sets are there to start from.
    await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 });
  } },
  // The owner, Dec 10: no line across the top of every screen; Home's count in the sidebar says it, the names on hover.
  ...['backups', 'settings', 'tidy', 'finances', 'app:vikunja'].map((screen) => ({ name: `Home's count names a stopped app in amber; no line across ${screen}'s top`, screen, run: async (page) => {
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() !== '', null, { timeout: 8000 });
    await page.waitForTimeout(300);
    const c = await homeCount(page);
    if (c.line || c.openHome) throw new Error(`the line across the top is still on ${screen}`);
    if (!c.shown || c.text !== '1' || c.tone !== 'warn') throw new Error(`Home's count: ${JSON.stringify(c)}`);
    if (c.title !== 'Mealie: Stopped' || !c.label === '1 needs a look: Mealie' && c.name === null) throw new Error(`Home's count says ${JSON.stringify(c.title)}, ${JSON.stringify(c.label)}`);
    await page.click('nav button[data-screen="status"]');
    await page.waitForSelector('#status.active', { timeout: 3000 });
  } })),
  // The owner, Nov 29: "Fix 3 apps" up top, over an Apps card of 36 running and category rows all green ticks. Every
  // app running, two with changed settings: the button, the Apps card and each row's amber pill count them alike.
  { name: 'Status: Fix N apps matches what the rows show', screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 });
    if ((await page.textContent('#fixIt')).trim() !== 'Fix 2 apps') throw new Error('the button says ' + (await page.textContent('#fixIt')));
    const marked = await cardSays(page, '#statusApps', true);
    if (marked.length !== 2 || marked.some((r) => r.why !== 'New settings')) throw new Error("the card's mark says " + JSON.stringify(marked));
    const presses = await page.$$eval('.statepop .btn, .statepop .primary', (l) => l.map((b) => b.textContent.trim()));
    if (presses.length !== 3 || presses[2] !== presses[0] + ' all') throw new Error('its buttons: ' + presses.join(' | '));
    await page.keyboard.press('Escape');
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
    await cardMark(page, '#statusApps', 'all good');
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
  { name: "Home: the Apps card's yellow mark restarts the apps it lists", screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 2 ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await cardSays(page, '#statusApps', true);
    await page.click('.statepop .statefoot .primary', { timeout: 5000 });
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
  // happened, with Start; two or more, Start all; all well, how many run and the week.
  { name: "Status: the Apps card's mark opens the app that stopped, with Start, and no words beside it", screen: 'status', mock: (() => { const m = stoppedByItself(); m.status.apps = m.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy' } : a)); return m; })(), run: async (page) => {
    const card = '#statusApps';
    await page.waitForSelector(`${card} .antfig.warn`, { timeout: 5000 });
    if (!/^Apps ?\d+ of \d+ running$/.test((await page.textContent(card)).replace(/\s+/g, ' ').trim())) throw new Error('words beside the mark: ' + await page.textContent(card));
    if (await page.locator('#tiles .ovcard :is(.antline, .antname, .antok, .antused, .btn, .primary)').count()) throw new Error("a card's old line is still there");
    // The three cards are level: the same height and place.
    const tops = await page.$$eval('#tiles > .ovcard', (cs) => new Set(cs.map((c) => { const r = c.getBoundingClientRect(); return `${Math.round(r.top)} ${Math.round(r.height)}`; })).size);
    if (tops !== 1) throw new Error('the cards differ');
    // When and why are on hover, and on its page.
    const [mealie, ...more] = await cardSays(page, card, true);
    if (mealie.name !== 'Mealie' || mealie.why !== 'Stopped' || more.length) throw new Error('it opens: ' + JSON.stringify([mealie, ...more]));
    if (!/Stopped at 3:12 AM: it ran out of memory/.test(mealie.tip)) throw new Error('the hover: ' + mealie.tip);
    await assertCleanLayout(page, { root: '.statepop' });
    // A press outside closes it, and so does a second one on the mark; Esc gives the mark the focus back.
    await page.mouse.click(700, 760);
    await page.waitForSelector('.statepop', { state: 'detached', timeout: 5000 });
    await page.click(`${card} .statebtn`); await page.waitForSelector('.statepop'); await page.click(`${card} .statebtn`);
    await page.waitForSelector('.statepop', { state: 'detached', timeout: 5000 });
    await cardSays(page, card);
    if (!(await page.evaluate(() => document.activeElement?.matches('#statusApps .statebtn')))) throw new Error('Esc leaves the focus nowhere');
    // Esc and a press outside work from the first moment it shows, before the browser has drawn it (a busy machine missed them).
    const quick = await page.evaluate(async () => {
      const out = [];
      for (const end of ['key', 'press']) {
        document.querySelector('#statusApps .statebtn').click();
        for (let i = 0; i < 50 && !document.querySelector('.statepop'); i++) await Promise.resolve();
        if (!document.querySelector('.statepop')) { out.push(`${end}: it never opened`); continue; }
        if (end === 'key') document.querySelector('.statepop').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        else document.querySelector('h1').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
        await new Promise((r) => setTimeout(r, 300));
        if (document.querySelector('.statepop')) { out.push(`${end}: still open`); document.querySelector('#statusApps .statebtn').click(); await new Promise((r) => setTimeout(r, 300)); }
      }
      return out;
    });
    if (quick.length) throw new Error('a quick press is missed: ' + quick.join(', '));
    if (!(await page.isVisible('#status.active #tiles'))) throw new Error("the mark opened the card's page");
    await cardSays(page, card, true);
    await page.click('.statepop button:text-is("Start")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
    if (await page.locator('.statepop').count()) throw new Error('it stayed open over what it started');
    if (!(await page.isVisible('#status.active #tiles'))) throw new Error('Start left the page');
  } },
  { name: "Home's marks: an app's name opens its page, the foot the card's own", screen: 'status', mock: stoppedByItself(), run: async (page) => {
    await cardSays(page, '#statusApps', true);
    await page.click('.statepop .linkbtn:text-is("Mealie")');
    await page.waitForSelector('#app.active h1:has-text("Mealie")', { timeout: 5000 });
    await page.click('nav button[data-screen="status"]');
    await toStatusPart(page, 'overview');
    await cardSays(page, '#statusMac', true);
    await page.click('.statepop .statefoot .linkbtn:has-text("Storage")');
    await page.waitForSelector('#settings.active #storageDisks', { state: 'visible', timeout: 5000 });
  } },
  { name: "Home's marks: Back up now, Keep awake, Resume and Hide each do it from there", screen: 'status', phone: ['companion', 'can-change'], mock: { statusOpen: '', backups: { ...backups, copies: backups.copies.map((c, i) => (i ? { ...c, state: 'fresh' } : { ...c, state: 'none' })) }, machine: { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: false, memory: 16 * 2 ** 30, memoryUsed: 15 * 2 ** 30 },
    status: { ...status, missing: 0, stopped: {}, updates: { ...status.updates, paused: true }, apps: status.apps.map((a) => ({ ...a, state: 'running', health: 'healthy', notAnswering: '', settingsChanged: a.id === 'navidrome' })) } }, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('homelab.dismissed'));
    await page.setViewportSize({ width: 390, height: 844 });
    const machine = (await cardSays(page, '#statusMachine', true)).map((r) => `${r.name}: ${r.why}`).join(', ');
    if (machine !== 'May sleep: The apps stop with it, Memory: 15 of 16 GB, Updates: Paused') throw new Error('This machine: ' + machine);
    await assertCleanLayout(page, { root: '.statepop' });
    await page.click('.statepop button:text-is("Keep awake")');
    await page.waitForFunction(() => window.__MOCK.saved?.KEEP_AWAKE === 'true', null, { timeout: 5000 });
    await cardSays(page, '#statusMachine', true);
    await page.click('.statepop button:text-is("Resume")');
    await page.waitForFunction(() => window.__MOCK.status.updates.paused === false, null, { timeout: 5000 });
    const [app] = await cardSays(page, '#statusApps', true);
    if (app.name !== 'Navidrome' || app.why !== 'New settings') throw new Error('Apps: ' + JSON.stringify(app));
    await page.click('.statepop .statehide');
    await page.waitForSelector('#statusApps .statemark.ok', { timeout: 5000 });
    await cardSays(page, '#statusBackups', true);
    await page.click('.statepop button:text-is("Back up now")');
    await page.waitForSelector('#backups.active', { timeout: 5000 });
  } },
  // Each card opens what it's about wherever it is clicked, with a › saying so, as the rows below; This Mac had no way in.
  ...[['statusApps', "#statusPart .catpage h1:text-is('All apps')"], ['statusBackups', '#backups.active'], ['statusMac', '#settings.active #storageDisks']].map(([id, there]) => ({
    name: `Home: a click anywhere on the ${id.slice(6)} card opens its page`, screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
      const card = page.locator('#' + id);
      await card.locator('.anthead > .icon').waitFor({ timeout: 5000 });
      const b = await card.boundingBox();
      await page.mouse.click(b.x + b.width - 80, b.y + b.height - 12);
      await page.waitForSelector(there, { state: 'visible', timeout: 5000 });
    } })),
  // The owner's iPad (Dec 27): Media automation's names stood a letter to a line between its count and Restart (3).
  { name: 'Home: a category with a Fix pill keeps its words whole at every width', screen: 'status', mock: { statusOpen: '', status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: 'unhealthy' })) } }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovfix .pillgo', { timeout: 5000 });
    for (const width of [1440, 1280, 1210, 1100, 1024, 834, 720]) {
      await page.setViewportSize({ width, height: 900 });
      await page.waitForTimeout(80);
      const bad = await page.$$eval('#statusPanelCard .ovli:has(.ovfix) .ovname', (ns) => ns.map((n) => { const m = n.querySelector('.muted'); return [Math.round(n.clientWidth), m ? Math.round(m.getBoundingClientRect().height) : 0]; }).filter(([w, h]) => w < 110 || h > 54));
      if (bad.length) throw new Error(`squeezed at ${width}: ${JSON.stringify(bad)}`);
      if (process.env.SMOKE_SHOTS && width === 1210) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/ovfix-${process.env.THEME}.png` });
    }
  } },
  // Quiet while all is well: a dot and the count; only trouble has a coloured pill. No line under the last row.
  { name: 'Home: healthy categories are quiet, only trouble is in colour, and the last row has no line', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrun', { timeout: 5000 });
    if (await page.locator('#statusPanelCard .pill.ok').count()) throw new Error('green pills are still there');
    const amber = await page.$$eval('#statusPanelCard .pill.warn:not(.ovfix)', (ps) => ps.length);
    if (amber !== 1) throw new Error(`${amber} amber pills for one stopped app`);
    for (const width of [1280, 1000]) {
      await page.setViewportSize({ width, height: 800 });
      const lines = await page.evaluate(() => { const card = document.getElementById('statusPanelCard').getBoundingClientRect(); return [...document.querySelectorAll('#statusPanelCard .ovrows > li')].filter((l) => parseFloat(getComputedStyle(l).borderBottomWidth) && card.bottom - l.getBoundingClientRect().bottom < 20).length; });
      if (lines) throw new Error(`a line under the last row at ${width}`);
    }
  } },
  { name: 'Status: the Apps card with two stopped offers Start all, and opens them all', screen: 'status', mock: stoppedByItself(), run: async (page) => {
    await cardMark(page, '#statusApps', 'Mealie: Stopped, Vikunja: Stopped');
    // All apps, where every app is.
    await cardSays(page, '#statusApps', true);
    await page.click('.statepop .statefoot .linkbtn:has-text("All apps")');
    await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja"))', { state: 'visible', timeout: 5000 });
    await toStatusPart(page, 'overview');
    await cardSays(page, '#statusApps', true);
    if (await page.locator('.statepop .primary').count() !== 1) throw new Error('more than one main button');
    await page.click('.statepop button:text-is("Start all")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
  } },
  { name: "On an iPad with its sidebar, Home's three cards are side by side, each in its own colour, and the categories in two columns", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    for (const [width, height] of [[1000, 690], [1133, 744], [1180, 820]]) {
      await page.setViewportSize({ width, height });
      const cards = await homeCards(page);
      if (new Set(cards.map((c) => c.box.top)).size !== 1 || new Set(cards.map((c) => c.box.left)).size !== 3) throw new Error(`${width}px: the cards are stacked: ${JSON.stringify(cards.map((c) => c.box))}`);
      if (new Set(cards.map((c) => c.mark)).size !== 3) throw new Error('the marks: ' + cards.map((c) => c.mark));
      const rows = await page.$$eval('#statusPanel .ovli', (l) => new Set(l.map((r) => Math.round(r.getBoundingClientRect().left))).size);
      if (rows !== 2) throw new Error(`${width}px: the categories are in ${rows} columns`);
      const cut = await page.$$eval('#tiles .antfig, #statusPanel .ovname strong', (l) => l.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
      if (cut.length) throw new Error(`${width}px: cut: ${cut.join(', ')}`);
    }
    await assertCleanLayout(page, { root: '#status' });
  } },
  { name: 'Status: the Apps card when all is well is a figure and a green mark, the week a press away', screen: 'status', mock: { statusOpen: '', status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) } }, run: async (page) => {
    await page.waitForSelector('#statusApps .antfig', { timeout: 5000 });
    if (/good/.test(await page.textContent('#tiles'))) throw new Error('words beside a mark: ' + await page.textContent('#tiles'));
    const [fine] = await cardSays(page, '#statusApps');
    if (fine.name !== 'All good' || !/outage this week$/.test(fine.why)) throw new Error('its mark opens: ' + JSON.stringify(fine));
    const fig = (await page.textContent('#statusApps .antfig')).replace(/\s+/g, ' ').trim();
    if (!/^\d+ running$/.test(fig)) throw new Error(fig);
    if (await page.locator('#tiles .ovdays, #tiles .ovstrip').count()) throw new Error('a strip of days is still on Home');
    // The three cards of one anatomy: their tops and heights the same.
    const boxes = await page.$$eval('#tiles > .ovcard', (cs) => cs.map((c) => { const r = c.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.height)].join(); }));
    if (boxes.length !== 3 || new Set(boxes).size !== 1) throw new Error('the cards differ: ' + boxes.join(' | '));
    // The categories as one panel, each row opening its page.
    await page.click('#statusPanel .ovrow[data-key="media"]');
    await page.waitForSelector('#statusPart .catpage h1:text-is("Media")', { timeout: 5000 });
  } },
  // The owner, Dec 26: each card's line has an icon for how it stands: a green shield, an amber triangle, a red octagon.
  // The owner, Dec 26: the coloured cards and their marks were off centre at many sizes.
  ...[['a Mac', null, 1280, 800], ['a small window', null, 900, 640], ['an iPad', 1, 1180, 820], ['an iPad upright', 1, 820, 1180], ['an iPhone', 1, 390, 844], ['a small iPhone', 1, 320, 568], ['an iPhone turned', 1, 844, 390], ['a turned Duo', 1, 594, 368], ['an opened Duo', 1, 669, 867]]
    .map(([on, web, w, h]) => ({ name: `Home's cards: marks centred, figures whole, on ${on}`, screen: 'status', phone: web ? ['companion', 'can-change', 'finances'] : undefined, run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForSelector('#tiles .statemark', { timeout: 8000 });
      await page.waitForTimeout(250);
      const bad = await page.evaluate(() => {
        const out = [], mid = (r) => (r.top + r.bottom) / 2;
        for (const c of document.querySelectorAll('#tiles .ovcard')) {
          const box = c.getBoundingClientRect(), name = c.querySelector('h2').textContent, mark = c.querySelector('.homemark').getBoundingClientRect(), fig = c.querySelector('.antfig').getBoundingClientRect();
          const f = c.querySelector('.antfig'), flat = mark.height > 34, stacked = c.querySelector('h2').getBoundingClientRect().top >= mark.bottom, s = c.querySelector('.statebtn svg')?.getBoundingClientRect(), b = c.querySelector('.statebtn')?.getBoundingClientRect();
          if (!s) { out.push(`${name}: no mark for how it stands`); continue; }
          if (flat && Math.abs(mid(mark) - mid(box)) > 1) out.push(`${name}: the icon is ${mid(mark) - mid(box)} off the card's middle`);
          if (flat && Math.abs(mid(s) - mid(box)) > 1) out.push(`${name}: the mark is ${mid(s) - mid(box)} off the card's middle`);
          if (stacked && Math.abs(mid(s) - mid(mark)) > 1) out.push(`${name}: the mark is ${mid(s) - mid(mark)} off its icon`);
          if (!flat && !stacked && Math.abs(mid(mark) - mid(c.querySelector('h2').getBoundingClientRect())) > 1.5) out.push(`${name}: the icon is off its name`);
          if (!flat && !stacked && Math.abs(mid(s) - mid(fig)) > 3) out.push(`${name}: the mark is ${mid(s) - mid(fig)} off its figure`);
          if (b.width < 44 || b.height < 44) out.push(`${name}: a mark ${b.width} by ${b.height} to press`);
          if (Math.abs(s.width - 26) > 0.5 || s.right > box.right - 8 || s.bottom > box.bottom - 6) out.push(`${name}: the mark is cut or runs out of its card`);
          if (f.scrollWidth > f.clientWidth + 1) out.push(`${name}: the figure is cut`);
          const g = document.createRange(); g.selectNodeContents(f);
          const t = g.getBoundingClientRect();
          if (t.right > s.left - 4 && t.bottom > s.top && t.top < s.bottom) out.push(`${name}: the figure runs into the mark`);
        }
        const b = document.querySelector('nav button[data-screen="status"]'), i = b.querySelector('svg').getBoundingClientRect(), n = b.querySelector('.count').getBoundingClientRect();
        if (n.height !== 16 || n.width < 16) out.push(`Home's number is ${n.width} by ${n.height}`);
        if (Math.abs(n.left - (i.right - 7)) > 0.6 || n.top >= i.top || n.bottom <= i.top) out.push(`Home's number is off the icon's corner: ${n.left - i.right}, ${n.top - i.top}`);
        return out;
      });
      if (bad.length) throw new Error(bad.join('; '));
    } })),
  ...[['', undefined], [', on the phone', ['companion', 'can-change']]].map(([where, phone]) => ({ name: `Status: each card's icon says good or needs attention${where}`, screen: 'status', phone, mock: { statusOpen: '', status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) } }, run: async (page) => {
    const marks = () => page.$$eval('#tiles > .ovcard', (cs) => cs.map((c) => [...c.querySelectorAll('.statemark')].map((m) => m.classList[1]).join('+')).join());
    const is = (want) => page.waitForFunction((w) => [...document.querySelectorAll('#tiles > .ovcard')].map((c) => [...c.querySelectorAll('.statemark')].map((m) => m.classList[1]).join('+')).join() === w, want, { timeout: 5000 }).catch(async () => { throw new Error(`the icons: ${await marks()}, not ${want}`); });
    await is('ok,warn,ok');
    // One mark a card, and nothing written beside it.
    if (await page.locator('#tiles .antline').count()) throw new Error("a card's old line is still there");
    await assertCleanLayout(page, { root: '#status' });
  } })),
  { name: "Status: a card's icon turns critical for an app of the homelab's own that is down, backups stopped, a drive nearly full", screen: 'status', mock: { status: { ...status, missing: 1, apps: status.apps.map((a) => ({ ...a, state: 'running', health: '' })) }, health: { agent: 'stopped', lastCheck: '0001-01-01T00:00:00Z', power: 'plugged', keptAwake: true }, host: { ...host, disks: host.disks.map((d, i) => (i ? d : { ...d, low: true })) } }, run: async (page) => {
    await page.waitForFunction(() => document.querySelectorAll('#tiles > .ovcard .statemark.bad').length === 3, null, { timeout: 5000 }).catch(async () => { throw new Error('the marks: ' + await page.$$eval('#tiles .statebtn', (l) => l.map((e) => e.getAttribute('aria-label')).join(' | '))); });
    if (await page.locator('#tiles .statemark').count() !== 3) throw new Error('more than one icon in a card');
  } },
  // The owner's picture has 14 squares (lane D, D3): from the watchdog's daily summary, two weeks, each with its day's
  // words on hover; a day it didn't run is grey, a day an app was down amber.
  { name: 'Status: the Apps card says the last two weeks\' outages when its mark is pressed', screen: 'status', mock: {
    status: { ...status, apps: status.apps.map((a) => ({ ...a, state: 'running', health: a.health === 'unhealthy' ? 'healthy' : a.health })) },
    watchdog: { ...watchdog, failing: [], daily: Array.from({ length: 14 }, (_, i) => { const d = new Date(); d.setDate(d.getDate() - (13 - i)); return { date: d.toISOString().slice(0, 10), failed: i === 9 ? 1 : 0, runs: i === 3 ? 0 : 96 }; }) },
  }, run: async (page) => {
    // One day of the fourteen had an app down; the day the watchdog didn't run is no outage.
    await cardSays(page, '#statusApps', true);
    await page.waitForSelector('.statepop :text-is("1 day with an outage in two weeks")', { timeout: 5000 }).catch(async () => { throw new Error('it opens: ' + await page.textContent('.statepop')); });
    if (await page.locator('#statusApps .ovdays').count()) throw new Error('the fourteen squares are still there');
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
    // With Mealie stopped beside it, the card's mark names both; the check's own word is on hover.
    await cardMark(page, '#statusApps', 'Vikunja: Not answering');
    const rows = await cardSays(page, '#statusApps');
    if (rows.length !== 2 || rows.find((r) => r.name === 'Vikunja').tip !== 'Not answering: HTTP 502') throw new Error('it opens: ' + JSON.stringify(rows));
    await page.waitForSelector('#fixIt:not([hidden])');
    // Its category says the same of it: it runs, so it never "stopped" (Mealie, beside it, did).
    const line = await page.textContent('.ovrow[data-key="household"] .ovname .muted');
    if (!line.includes('Vikunja not answering') || /Vikunja stopped/.test(line)) throw new Error(`Household: ${line}`);
    await findApp(page, '');
    // The check's own word for it is on hover, not on the tile or the card (negative).
    const tile = page.locator('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:text-is("Not answering")');
    await tile.waitFor({ timeout: 5000 });
    if ((await tile.getAttribute('title')) !== 'Not answering: HTTP 502') throw new Error(`the tile's hover: ${await tile.evaluate((e) => e.outerHTML)}`);
  } },
  // Every app runs, one doesn't answer: no "6 of 6 running" (negative), and not said to have stopped.
  { name: 'A category whose apps all run, one not answering', screen: 'status', mock: { status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running').map((a) => (a.id === 'navidrome' ? { ...a, notAnswering: 'HTTP 502' } : a)) } }, run: async (page) => {
    const row = page.locator('.ovrow[data-key="media"]');
    await row.waitFor({ timeout: 5000 });
    if (!/^Navidrome not answering$/.test((await row.locator('.ovname .muted').textContent()).trim())) throw new Error(`Media: ${await row.locator('.ovname .muted').textContent()}`);
    const pill = (await row.locator('.pill.warn').textContent()).trim();
    if (!/^\d+ running$/.test(pill)) throw new Error(`its pill: ${pill}`);
    const big = (await page.textContent('#statusApps .antfig')).trim();
    if (!/^\d+ running$/.test(big)) throw new Error(`the Apps card: ${big}`);
    await cardMark(page, '#statusApps', 'Navidrome: Not answering');
    if (/HTTP/.test(await page.innerText('main'))) throw new Error('Home shows the check’s own words, not only on hover');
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
    // The Apps card's mark names it first; Media's row on the overview is amber, with its fix; its tile says it's restarting, in red.
    await cardMark(page, '#statusApps', 'Apps: Navidrome: Restarting');
    await page.waitForSelector('#statusPanel .ovli:has(.ovrow[data-key="media"]) .ovfix', { timeout: 3000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline.bad:has-text("Restarting")', { timeout: 3000 });
  } },
  { name: 'Changed settings show, and Fix it applies them', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, settingsChanged: true } : a)) } }, run: async (page) => {
    await page.waitForSelector('#fixIt:not([hidden])', { timeout: 5000 });
    if (!(await tileWords(page, 'Vikunja')).includes('Its settings changed: Fix applies them')) throw new Error('Vikunja says: ' + await tileWords(page, 'Vikunja'));
  } },
  // A click on the dimmed screen around a sheet closes it, as its Close or Cancel would; a click in it does not,
  // and a form with something typed asks first (its Cancel's own question).
  { name: 'A click on the dimmed screen closes a sheet', screen: 'status', run: async (page) => {
    await page.click('#updateAll');
    await page.waitForSelector('#cliActions button:has-text("Update all")', { timeout: 5000 });
    await page.click('#cliPanel h2, #cliPanel .title, #cliPanel', { position: { x: 12, y: 12 } });
    if (!(await page.isVisible('#cliPanel'))) throw new Error('a click inside the sheet closed it');
    await page.mouse.click(8, 600);
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 2000 });
    const ran = await page.evaluate(() => (window.__MOCK.homelabRan || []).length);
    if (ran !== 0) throw new Error(`expected the plan read as data and no run, the CLI ran ${ran} times`);
    await page.click('nav button[data-screen="finances"]');
    await finAdd(page, 'Add a payment', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Name") input', 'Gym');
    await page.mouse.click(8, 600);
    await page.waitForSelector('#finSheet .formerr:has-text("Nothing here is saved")', { timeout: 5000 });
    await page.mouse.click(8, 600);
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
  } },
  // Backups' cards keep their contents inside their edges (Home audit B1: each app's last week of dots ran past the Each app
  // card's edge, two dots cut off), on the computer's widths where Each app is two columns.
  ...[[1280, 800], [1600, 900]].map(([w, h]) => ({ name: `Backups: every card keeps its contents inside its edges, ${w}px`, screen: 'backups', run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#copiesCard td.nights .dot', { timeout: 5000 });
    if (await page.locator('tr.copygroup.fresh:not(.open)').count()) await page.click('tr.copygroup.fresh .foldbtn'); // what's fine is folded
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
    // This Mac says what's used in one line, no bars (the owner, Dec 21: busy, and uneven).
    if (await page.locator('#statusMac .ovbar, #statusMac .antbar, #statusMac .storagebar').count()) throw new Error("This Mac still has its bars");
  } },
  // A relative's Mac, Dec 25: Duplicati's container never came up, and its row said Not running beside Install.
  { name: 'Home: an app with no container says Not installed, and every button for it says Install', screen: 'status', mock: { statusOpen: '', status: { ...status, missing: 1, apps: status.apps.filter((a) => a.state === 'running' && !a.settingsChanged && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a) => (a.id === 'navidrome' ? { ...a, state: 'missing', health: undefined, since: undefined } : a)) } }, run: async (page) => {
    const [gone, ...rest] = await cardSays(page, '#statusApps', true);
    if (gone.name !== 'Navidrome' || gone.why !== 'Not installed' || rest.length) throw new Error("the card's mark says " + JSON.stringify([gone, ...rest]));
    if (!(await page.isVisible('.statepop li button:text-is("Install")'))) throw new Error('no Install on it');
    if (await page.locator('.statepop :text-is("Start"), #statusApps :text-is("Start")').count()) throw new Error('the Apps card offers Start');
    await page.keyboard.press('Escape');
    await toStatusPart(page, 'media');
    // Its category has it on the shelf to add, never among the apps that are here (the owner, Dec 27).
    if (await page.locator('.cattile:not(.toadd)[data-app="navidrome"]').count()) throw new Error('it is still among the apps on this Mac');
    const words = await page.innerText('.cattile.toadd[data-app="navidrome"]');
    if (!words.includes('Install') || /Not installed|Not running|Start/.test(words)) throw new Error('its tile: ' + words);
  } },
];
