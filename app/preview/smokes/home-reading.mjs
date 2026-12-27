// Home's smokes: how Home reads and redraws: the engine's changes, the last reading, the focus kept, the runtime down.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { status } from '../fixtures/home.mjs';
import { backendCalls, diffCalls } from '../fixtures/browser.mjs';
import { findApp, homeRows, pickScreen, toBackups, toStatusPart } from '../fixtures/steps.mjs';

export const homeReadingSmokes = [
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
      await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline:text-is("Not answering")', { state: 'attached', timeout: 2000 });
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
    await page.click('#cliActions button:has-text("Update all")', { timeout: 5000 });
    // Running, the sheet offers Hide, and Escape presses it.
    await page.waitForSelector('#cliActions button:text-is("Hide")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#cliPanel', { state: 'hidden', timeout: 3000 });
    if (await page.evaluate(() => document.documentElement.classList.contains('sheet-open'))) throw new Error('the screen stayed dimmed');
    await page.waitForSelector('#bgJob .bgjob.running .bgtitle:text-is("Updating apps")', { timeout: 3000 });
    // Another command waits for it, saying so, and leaves its sheet be.
    await page.click('#updateAll');
    await page.waitForSelector('#error:not([hidden]):has-text("Wait for “Updating apps” to finish")', { timeout: 3000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a second command took the sheet');
    // The rest of the app is there to use meanwhile.
    await toBackups(page);
    // A job of another screen waits its turn, saying so, and the chip says what is next.
    await page.click('#backupNow');
    await page.waitForSelector('#backupPanel:not([hidden]) #backupTitle:has-text("Waiting for “Updating apps” to finish, then: Backing up…")', { timeout: 3000 });
    await page.waitForSelector('#bgJob .bgnext:text-is("Then: Backing up")', { timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('backup')) throw new Error('the backup ran beside the command');
    // Done: the chip says so, and brings back the sheet, which says how it went.
    await page.waitForSelector('#bgJob .bgjob.done .bgstep:text-is("Done")', { timeout: 10000 });
    // Then the backup runs, in its turn.
    await page.waitForSelector('#backupTitle:text-is("Backup done")', { timeout: 10000 });
    await page.click('#bgJob .bgopen');
    await page.waitForSelector('#cliPanel:not([hidden]) #cliActions button:text-is("Done")', { timeout: 3000 });
    if (await page.$('#bgJob .bgjob')) throw new Error('the chip stayed with its sheet open');
    const ran = await page.evaluate(() => window.__MOCK.homelabRan || []);
    if (ran.join() !== 'update-all,backup') throw new Error('ran, in order: ' + ran.join());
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
  // A bad day's one thing to click (the owner's Vision for Home, Nov 28): with the runtime not running, Home's note
  // starts it, then reads the apps again until it answers; one that won't start says why; a phone that only looks has no Start (home-phone).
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
  // Open and never answering: Start would do nothing, so the note says what does.
  { name: 'With the runtime frozen, Home says to quit it, with no Start', screen: 'status', mock: { statusError: "OrbStack doesn't answer: quit it and open it again" }, run: async (page) => {
    await page.waitForSelector('#statusNote .notice strong:text-is("OrbStack isn’t responding")', { timeout: 5000 });
    const said = await page.textContent('#statusNote .notice');
    if (!said.includes('Quit it and open it again.')) throw new Error(`no word on what to do: ${said}`);
    if (/until it starts|not running|isn’t running/.test(said)) throw new Error(`said to be stopped: ${said}`);
    if (await page.isVisible('#statusNote .notice button')) throw new Error('a Start that does nothing');
  } },
  { name: 'With the runtime down, Status says so, then shows the apps once it answers', screen: 'status', mock: { statusError: 'the container runtime is not running' }, run: async (page) => {
    // Named for this machine's runtime (OrbStack in the preview), with Start beside it (the owner, Nov 28).
    await page.waitForSelector('#statusNote .notice strong:has-text("OrbStack isn’t running")', { timeout: 5000 });
    if (await page.isVisible(homeRows)) throw new Error('the categories show with the runtime down');
    await page.evaluate(() => { window.__MOCK.statusError = ''; window.__emit('status:changed'); });
    await page.waitForSelector(homeRows, { timeout: 5000 });
    if (await page.isVisible('#statusNote .notice')) throw new Error('the notice stayed after the runtime answered');
  } },
];
