// Home's smokes: an app's page: its cards, actions, log, settings, reach and sign-in details.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { toStatusPart } from '../fixtures/steps.mjs';
import { hoursAgo } from '../fixtures/base.mjs';
import { linksBroken, linksHeld, linksUnprotected, films, playerDown, playerLost, playerNew, playerOff, playerOn, logTrouble, pageMock, protection, qbit, runningToo, sampleIcon, status, stoppedByItself, tinyIcon, watchdog } from '../fixtures/home.mjs';
import { homeRows, openAppPage } from '../fixtures/steps.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

// Pocket ID on the homelab's domain, once someone has an account; and just installed, when nobody has.
const pocket = { ...status.apps.find((a) => a.id === 'vaultwarden'), id: 'pocket-id', name: 'Pocket ID', url: 'http://localhost:1411', address: 'id.example.test' };
const pocketIn = { ...status, apps: [...status.apps, pocket] };
const pocketNew = { ...status, apps: [...status.apps, { ...pocket, start: '/setup' }] };

const linkApps = runningToo('decypharr', 'sonarr', 'radarr');

export const homeAppPageSmokes = [
  { name: 'Decypharr’s page: Fix has the links TorBox dropped fetched again, and goes once they are', screen: 'app:decypharr', mock: { status: linkApps, links: linksBroken, homelabDelay: 400 }, run: async (page) => {
    const fix = page.locator('#appLinks li:has-text("Broken") button');
    await fix.waitFor({ timeout: 5000 });
    await page.evaluate(() => { const l = window.__MOCK.links; window.__MOCK.links = { ...l, links: { ...l.links, refetching: 3, words: '3 fetching again', warn: false } }; });
    await fix.click();
    await page.waitForSelector('#appLinks button:disabled:text-is("Fixing…")', { timeout: 3000 });
    await fix.waitFor({ state: 'detached', timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["links-check",""]]') throw new Error(JSON.stringify(ran));
    if (await page.locator('#appLinks .linksword.warn').count()) throw new Error('still yellow with all three being fetched again');
  } },
  { name: 'Decypharr’s page: a check held back can be run again', screen: 'app:decypharr', mock: { status: linkApps, links: linksHeld }, run: async (page) => {
    await page.click('#appLinks li:has-text("Last checked") button:text-is("Check again")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.homelabFor?.[0]?.[0] === 'links-check', null, { timeout: 5000 });
    if (await page.locator('#appLinks li:has-text("Broken") button').count()) throw new Error('Fix on counts taken in an outage');
  } },
  ...[[], ['companion']].map((phone) => ({ name: `Decypharr’s page: links that keep protection off are said quietly${phone.length ? ', on a phone' : ''}`, screen: 'app:decypharr', ...(phone.length && { phone }), mock: { status: linkApps, links: linksUnprotected }, run: async (page) => {
    if (phone.length) await page.setViewportSize({ width: 390, height: 844 });
    const row = page.locator('#appLinks li:has-text("Link protection")');
    await row.waitFor({ timeout: 5000 });
    if (await page.locator('#appLinks .warn').count()) throw new Error('yellow, with nothing broken');
    if (await page.getByText("doesn't know").isVisible()) throw new Error('the reason shows before it is asked for');
    await row.getByText('Off', { exact: true }).click();
    await page.getByText("3 links open at an address the homelab doesn't know. Everything plays as before, and nothing needs doing.").waitFor({ timeout: 3000 });
    await assertCleanLayout(page);
  } })),
  { name: 'Decypharr’s page: no word of the homelab’s own player while it is off', screen: 'app:decypharr', mock: { status: linkApps, links: playerOff }, run: async (page) => {
    await page.waitForSelector('#appLinks li:has-text("Last checked")', { timeout: 5000 });
    if (await page.getByText('Play without Decypharr').count() || await page.locator('#appLinks input').count()) throw new Error('the player is offered before it has been tried');
  } },
  { name: 'Decypharr’s page: the homelab’s own player turned off', screen: 'app:decypharr', mock: { status: linkApps, links: playerOn, homelabDelay: 400, homelabFails: { 'player-off': 'it stays on: 1462 of your links play only through it' } }, run: async (page) => {
    const row = page.locator('#appLinks li:has-text("Play without Decypharr")'), box = row.locator('input.switch');
    await row.getByText('1,462 links').waitFor({ timeout: 5000 });
    if (await page.getByText('The homelab plays these links itself').isVisible()) throw new Error('the reason shows before it is asked for');
    await row.locator('.helptip').click();
    await page.getByText('The homelab plays these links itself. The rest play through Decypharr.').waitFor({ timeout: 3000 });
    await page.keyboard.press('Escape');
    // Refused, it stays on, and why is said.
    await box.click();
    await row.getByText('Turning off…').waitFor({ timeout: 3000 });
    if (!(await box.isDisabled())) throw new Error('it can be pressed again while it turns off');
    await page.getByText('1462 of your links play only through it').first().waitFor({ timeout: 5000 });
    await page.waitForFunction(() => { const b = document.querySelector('#appLinks input.switch'); return b?.checked && !b.disabled; }, null, { timeout: 5000 });
    // Turned off, its row goes.
    await page.evaluate((l) => { window.__MOCK.homelabFails = {}; window.__MOCK.links = l; }, playerOff);
    await box.click();
    await row.waitFor({ state: 'detached', timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabFor.map((x) => x[0]).join());
    if (ran !== 'player-off,player-off') throw new Error(ran);
  } },
  ...[['the computer', undefined], ['a phone that may make changes', ['companion', 'can-change']]].map(([where, phone]) => ({ name: `Decypharr’s page: one film tried on the homelab’s own player and taken back, on ${where}`, screen: 'app:decypharr', phone, mock: { status: linkApps, links: playerNew, films, homelabDelay: 300, homelabFails: { 'player-back': "Heat (1995): Decypharr doesn't play it any more, so it stays" } }, run: async (page) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    const sheet = page.locator('#filmsSheet');
    await page.click('#filmsOpen', { timeout: 5000 });
    await sheet.getByText('No films tried yet').waitFor({ timeout: 5000 });
    await sheet.getByRole('searchbox').fill('heat');
    await page.keyboard.press('Enter');
    await sheet.getByRole('button', { name: 'Try Heat (1995)' }).click({ timeout: 5000 });
    await sheet.getByText('Trying…').waitFor({ timeout: 3000 });
    await sheet.getByText('Heat (1995) plays without Decypharr').waitFor({ timeout: 5000 });
    await sheet.getByText('Play it in Infuse and in Jellyfin, skip ahead twice, and stop.').waitFor({ timeout: 3000 });
    if (await sheet.getByRole('button', { name: 'Try Heat (1995)' }).count()) throw new Error('it can be tried again while the homelab plays it');
    await assertCleanLayout(page);
    // Refused, it stays, why is said, and nothing says it went.
    const back = sheet.getByRole('button', { name: 'Take back Heat (1995)' });
    await back.click();
    await sheet.getByRole('alert').getByText("Decypharr doesn't play it any more").waitFor({ timeout: 5000 });
    if (await sheet.locator('.filmssaid').count()) throw new Error('it says the film went, and it did not');
    // Opened again, it starts at the one to take back.
    await sheet.getByRole('button', { name: 'Done', exact: true }).click();
    await page.locator('#appLinks li:has-text("Play without Decypharr")').getByText('1 link', { exact: true }).waitFor({ timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.homelabFails = {}; });
    await page.click('#filmsOpen');
    await back.click({ timeout: 5000 });
    await sheet.getByText('Decypharr plays Heat (1995) again').waitFor({ timeout: 5000 });
    const ran = await page.evaluate(() => JSON.stringify(window.__MOCK.homelabFor));
    const heat = '/movies/Heat (1995)/Heat (1995).strm';
    if (ran !== JSON.stringify([['player-move', heat], ['player-back', heat], ['player-back', heat]])) throw new Error(ran);
  } })),
  { name: 'Decypharr’s page: no film is tried from a device that only looks', screen: 'app:decypharr', phone: ['companion'], mock: { status: linkApps, links: playerNew, films }, run: async (page) => {
    await page.locator('#appLinks').getByText('Play without Decypharr').waitFor({ timeout: 5000 });
    if (await page.locator('#filmsOpen, #filmsSheet').count()) throw new Error('a film can be tried from a device that only looks');
  } },
  ...[['on', playerOn, '1,462 links'], ['not answering', playerDown, 'Not answering'], ['with links it can’t play', playerLost, '3 don’t play']].map(([state, links, says]) => ({ name: `The web page: the homelab’s own player ${state}, only to see, on a phone`, screen: 'app:decypharr', phone: ['companion', 'can-change'], mock: { status: linkApps, links }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const row = page.locator('#appLinks li:has-text("Play without Decypharr")');
    await row.getByText(says, { exact: true }).waitFor({ timeout: 5000 });
    if (await row.locator('input').count()) throw new Error('a switch away from the homelab’s computer');
    await assertCleanLayout(page);
  } })),
  { name: 'The web page: Decypharr’s links, with Fix where changes are allowed', screen: 'app:decypharr', phone: ['companion', 'can-change'], mock: { status: linkApps, links: linksBroken }, run: async (page) => {
    await page.click('#appLinks li:has-text("Broken") button:text-is("Fix")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.homelabFor?.[0]?.[0] === 'links-check', null, { timeout: 5000 });
    await assertCleanLayout(page);
  } },
  { name: 'The web page: Decypharr’s links on a device that only looks, no Fix', screen: 'app:decypharr', phone: ['companion'], mock: { status: linkApps, links: linksBroken }, run: async (page) => {
    await page.waitForSelector('#appLinks .linksword.warn', { timeout: 5000 });
    if (await page.locator('#appLinks button').count()) throw new Error('a button on a device that only looks');
    const [bar, first] = await page.$eval('.apppage .toolbar', (t) => [t, [...t.children].find((e) => e.checkVisibility())].map((e) => e.getBoundingClientRect().left));
    if (first - bar > 1) throw new Error(`room kept for buttons that aren't there: ${first - bar}px`);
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
    await card.locator('h2:text-is("Activity")').waitFor({ timeout: 5000 });
    const rows = card.locator('li');
    await rows.first().waitFor({ timeout: 3000 });
    const texts = await rows.allTextContents();
    if (texts.length !== 3 || !texts[0].startsWith('Restarted') || texts.some((t) => t.includes('Vikunja')) || !texts[0].includes('by this computer') || !texts[1].includes('by the watchdog') || texts.some((t) => t.includes('Immich'))) throw new Error(`Vikunja's newest first, only its own: ${JSON.stringify(texts)}`);
    await card.getByRole('button', { name: 'All activity…' }).click();
    const sheet = page.locator('#doneSheet');
    await sheet.locator('h2:text-is("All activity")').waitFor({ timeout: 3000 });
    await sheet.locator('li:has-text("Stopped Immich")').waitFor({ timeout: 3000 });
    // Its search box spans it, as every other list's does, and Close stays in sight however low the window.
    const full = page.viewportSize();
    await page.setViewportSize({ width: 860, height: 400 });
    const m = await page.evaluate(() => { const box = (q) => document.querySelector(q).getBoundingClientRect(), s = box('#doneSheet'), f = box('#doneSheet .donesearch'), c = box('#doneSheet .finactions button'); return { wide: f.width / s.width, close: c.bottom <= Math.min(innerHeight, s.bottom) }; });
    if (m.wide < 0.85 || !m.close) throw new Error(`All activity: ${JSON.stringify(m)}`);
    await page.setViewportSize(full);
    await sheet.getByLabel('Search what was done').fill('iphone');
    await page.waitForFunction(() => document.querySelectorAll('#doneSheet li').length === 1, null, { timeout: 3000 });
    await sheet.getByLabel('Search what was done').fill('nothing like this');
    await sheet.getByText('Nothing done matches “nothing like this”.').waitFor({ timeout: 3000 });
    await sheet.getByRole('button', { name: 'Close' }).click();
    await sheet.waitFor({ state: 'hidden', timeout: 3000 });
  } },
  // The owner, Jan 1: an app's page was "a bit rough" on an iPhone and a Duo.
  ...[['an iPhone', 402, 750, 1], ['a closed Duo', 382, 580, 1], ['a turned Duo', 594, 368, 1], ['an opened Duo', 669, 867, 2]].map(([on, w, h, cols]) => ({
    name: `An app's page on ${on}: its state under its name, the facts in one card, nothing cut`, screen: 'app:vikunja', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForSelector('#appUpdates', { timeout: 5000 });
      await page.waitForTimeout(250);
      const bad = await page.evaluate((want) => {
        const out = [], box = (q) => document.querySelector(q).getBoundingClientRect(), facts = box('#app .tiles.facts');
        if (box('#app .titlerow .pill').top < box('#app .titlerow h1').bottom - 1) out.push('the state is beside the name');
        if (document.querySelector('#app .openphone')?.checkVisibility()) out.push('Open on a phone, on a phone');
        // The owner, Jan 1: "the open button is far too big".
        for (const b of document.querySelectorAll('#app .pagehead .primary, #app #appMore button')) if (b.getBoundingClientRect().width > b.textContent.length * 9 + 50) out.push(`${b.textContent} is ${Math.round(b.getBoundingClientRect().width)} wide`);
        for (const t of document.querySelectorAll('#app .tiles.facts > .tile')) {
          const r = t.getBoundingClientRect(), v = t.querySelector('.value');
          if (r.left < facts.left + 12 || r.right > facts.right - 12) out.push(t.textContent + ' runs out of the card');
          if (v.scrollWidth > v.clientWidth + 1) out.push(v.textContent + ' is cut');
        }
        const lefts = new Set([...document.querySelectorAll('#app .pagecard')].map((e) => Math.round(e.getBoundingClientRect().left))).size;
        if (lefts !== want) out.push(`${lefts} columns of cards, not ${want}`);
        if (document.documentElement.scrollWidth > innerWidth) out.push('it scrolls sideways');
        return out;
      }, cols);
      if (bad.length) throw new Error(bad.join('; '));
      await assertCleanLayout(page, { root: '#app' });
    } })),
  // The owner, Jan 1: "why would this be outside the homelab?" on the companion's page.
  { name: 'The phone companion’s page: its last backup, and no update of its own', screen: 'app:homelab-companion', run: async (page) => {
    await page.waitForSelector('#appUpdates', { timeout: 5000 });
    const said = await page.textContent('#app');
    if (said.includes('Outside the homelab')) throw new Error('it says it is outside the homelab');
    if (!(await page.textContent('#appUpdates')).includes('It updates with Homelab Wizard.')) throw new Error('its updates: ' + await page.textContent('#appUpdates'));
    if (await page.locator('#appUpdates button').count()) throw new Error('an update to check for');
  } },
  // The owner's iPad, Dec 31: four rows of "A repeating error", "Updated AdGuard Home" five times, and half the page empty.
  { name: 'An app’s page says the same thing once: its repeating errors, and what was done to it', screen: 'app:vikunja', mock: {
    logProblems: { vikunja: { ...logTrouble, problems: [18, 10, 8, 8].map((count, i) => ({ text: 'error ' + i, count, first: hoursAgo(20), last: hoursAgo(1 + i), repeating: true })).concat({ text: 'odd', count: 1, first: hoursAgo(5), last: hoursAgo(5) }) } },
    history: [[240, 'Started Vikunja', 'this computer'], [241, 'Updated Vikunja', 'this computer'], [264, 'Updated Vikunja', 'this computer'], [288, 'Updated Vikunja', 'the nightly update'], [300, 'Restarted Vikunja: it stopped answering', 'the watchdog'], [320, 'Updated Vikunja', 'this computer']]
      .map(([h, text, who], i) => ({ id: 90 - i, at: hoursAgo(h), kind: 'update', app: 'vikunja', who, text })),
  }, run: async (page) => {
    await page.waitForSelector('#appLog .problems li', { timeout: 5000 });
    const wrong = await page.locator('#appLog .problems > li').allInnerTexts();
    const each = page.locator('#appLog .problemfold details ul');
    if (await each.isVisible()) throw new Error('each one is listed before it is asked for');
    if (wrong.length !== 2 || !/^4 repeating errors\s+44 times, last /.test(wrong[0]) || !/^One other error/.test(wrong[1])) throw new Error(JSON.stringify(wrong));
    if (await page.locator('#appLog :text-is("A repeating error")').count()) throw new Error('a row each is left');
    // Pressed: each one's own times, and still no line of the log.
    await page.click('#appLog .problemfold summary');
    const times = await each.locator('li').allInnerTexts();
    if (times.length !== 4 || !/^18 times, last /.test(times[0]) || !/^10 times, last /.test(times[1]) || /error \d/.test(await page.locator('#appLog').innerText())) throw new Error(JSON.stringify(times));
    await page.waitForSelector('#appDone li', { timeout: 5000 });
    const done = (await page.locator('#appDone > ul li, #appDone > .rows li').allInnerTexts()).map((t) => t.replace(/\s*\n\s*/g, ' / '));
    if (done.length !== 5 || !/^Started \/ 10 days ago, by this computer$/.test(done[0]) || !/^Updated \/ 2 times, last 10 days ago, by this computer$/.test(done[1]) || !/^Updated \/ 12 days ago, by the nightly update$/.test(done[2]) || !/^Restarted: it stopped answering \//.test(done[3]) || !/^Updated \/ 13 days ago, by this computer$/.test(done[4])) throw new Error(JSON.stringify(done));
    // Every one of them is still in All activity.
    await page.click('#appDone button:has-text("All activity")');
    await page.waitForFunction(() => document.querySelectorAll('#doneSheet li').length === 6, null, { timeout: 3000 });
    if (await page.locator('#doneSheet li:has-text("Updated Vikunja")').count() !== 4) throw new Error('All activity lost some');
    await page.click('#doneSheet button:has-text("Close")');
    // Both sides of the page are used: Updates is beside, under Settings. In one column it stays above Activity.
    const columns = () => page.$$eval('#app .pagecol', (cols) => cols.map((c) => [...c.children].map((x) => x.id)));
    const beside = await columns();
    if (beside[0].includes('appUpdates') || beside[1].indexOf('appUpdates') !== beside[1].indexOf('appSettings') + 1) throw new Error(JSON.stringify(beside));
    await page.setViewportSize({ width: 590, height: 800 });
    await page.waitForFunction(() => document.querySelector('#app .pagecol').contains(document.getElementById('appUpdates')), null, { timeout: 3000 });
    const [first, second] = await columns();
    if (first.indexOf('appUpdates') !== first.indexOf('appDone') - 1 || second.includes('appUpdates')) throw new Error(JSON.stringify([first, second]));
  } },
  { name: 'An app’s page with nothing done to it says so', screen: 'app:vikunja', mock: { history: [] }, run: async (page) => {
    await page.locator('#appDone').getByText('Nothing yet.', { exact: true }).waitFor({ timeout: 5000 });
  } },
  { name: 'CrowdSec’s page on a quiet day', screen: 'app:crowdsec', mock: { protection: { ...protection, today: [], todayCount: 0, todayGroups: [], bannedNow: 0 } }, run: async (page) => {
    await page.locator('#appStopped').getByText(/^Nothing yet today; 14 this week, the last /).waitFor({ timeout: 5000 });
  } },
  { name: 'CrowdSec’s page on a quiet week says today too, as its title does', screen: 'app:crowdsec', mock: { protection: { ...protection, today: [], todayCount: 0, todayGroups: [], bannedNow: 0, week: 0, recent: [] } }, run: async (page) => {
    await page.locator('#appStopped').getByText('Nothing today or this week.', { exact: true }).waitFor({ timeout: 5000 });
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
  // The owner's iPad (Dec 27): "Not yet", in red, and QBITTORRENT_PASSWORD to look up, for a password one press puts right.
  { name: 'qBittorrent’s page: another password is put right there', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] }, privacy: { private: false, said: "Can't ask qBittorrent: its password isn't the one homelab has. The VPN is connected, and qBittorrent has no other network.", fix: 'qbit-password' } }, run: async (page) => {
    const card = page.locator('#appPrivate');
    await card.locator('li:has(.dot.warn):has-text("Can’t check")').waitFor({ timeout: 5000 });
    if (await card.locator('.dot.bad, :text("Not yet"), :text("QBITTORRENT_"), button:text-is("Connect apps")').count()) throw new Error('it still says Not yet, or names a setting');
    for (const [width, height] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width, height }); await assertCleanLayout(page); }
    if (process.env.SMOKE_SHOTS) { await card.scrollIntoViewIfNeeded(); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/qbitpw-${process.env.THEME}.png` }); }
    await page.evaluate(() => { window.__MOCK.privacy = { private: true, said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection." }; });
    await card.getByRole('button', { name: 'Fix password' }).click();
    await card.locator('li:has(.dot.ok):has-text("Yes: only through the VPN")').waitFor({ timeout: 5000 });
    if (!await page.evaluate(() => window.__MOCK.qbitPasswordGiven)) throw new Error('qBittorrent was not given its password');
    if (await card.getByRole('button', { name: 'Fix password' }).count()) throw new Error('Fix password stays once it is done');
  } },
  { name: 'qBittorrent’s page when the check can’t be read', screen: 'app:qbittorrent', mock: { status: { ...status, apps: [...status.apps, qbit] } }, run: async (page) => {
    await page.locator('#appPrivate').getByText("Can't check right now.").waitFor({ timeout: 5000 });
  } },
  { name: 'An app’s page: Latest with its image on hover, and an empty card is one line', screen: 'app:mealie', run: async (page) => {
    const v = page.locator('#appUpdates .version');
    await v.waitFor({ timeout: 5000 });
    if ((await v.textContent()) !== 'Latest' || !/mealie:latest · 0c1d2e3f4a5b/.test(await v.getAttribute('title'))) throw new Error(`the version: ${await v.textContent()}, on hover ${await v.getAttribute('title')}`);
    for (const id of ['appPeople', 'appDone']) {
      const h = await page.$eval(`#${id}`, (c) => c.getBoundingClientRect().height);
      if (h > 110) throw new Error(`#${id} is ${h}px tall with nothing in it`);
    }
    if (await page.locator('#appPeople .foot, #appMore .remove').count()) throw new Error('the line under Who uses it, or the one over Remove, is still there');
    await page.click('#appPeople button:text-is("Add…")');
    await page.waitForSelector('#settings.active #peopleCard', { timeout: 5000 });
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
    await page.waitForSelector('#cliActions .signin:has-text("Password") button.copied:has-text("Copied")');
    if (!(await page.evaluate(() => window.__MOCK.copiedSettings || [])).includes('NPM_API_PASSWORD')) throw new Error('the password was not copied by the computer');
    if (await page.locator('#cliActions .signin:has-text("Email") button.copied').count()) throw new Error('only the last copy is highlighted');
  } },
  { name: 'Sign-in details: Duplicati’s passphrases are under Keep safe', screen: 'app:duplicati', run: async (page) => {
    await page.click('.pagehead button.gear', { timeout: 5000 });
    const keep = '#cliActions .signingroup:has(h4:text-is("Keep safe"))';
    await page.waitForSelector(`${keep}:has-text("Without this the backups can’t be opened")`);
    if ((await page.locator(`${keep} .signin`).count()) !== 2) throw new Error('both passphrases are listed');
    if (await page.locator('#cliActions .signin:has-text("Settings key")').count()) throw new Error('an internal secret is listed');
  } },
  { name: 'Sign-in details: an app with nothing to copy says so', screen: 'app:vikunja', run: async (page) => {
    await page.click('.pagehead button.gear', { timeout: 5000 });
    await page.waitForSelector('#cliActions .signinempty:text-is("No sign-in kept here")');
    await page.waitForSelector('#cliActions .signin:has-text("Address")');
    // Close on its own line under the rows, at the right; no bar or job row of an earlier command (the owner, Dec 21).
    const at = await page.evaluate(() => {
      const r = (sel) => document.querySelector(sel).getBoundingClientRect();
      const close = r('#cliActions .signinfoot button'), rows = r('#cliActions .signins'), sheet = r('#cliActions');
      const copy = r('#cliActions .signin .copybtn');
      return { under: close.top >= rows.bottom - 1, right: Math.abs(close.right - sheet.right) < 2, copyLined: Math.abs(copy.right - close.right) < 2,
        bar: document.getElementById('cliProgress').checkVisibility(), jobRows: document.querySelectorAll('#cliApps *').length,
        long: /first time you open it/.test(document.getElementById('cliActions').innerText) };
    });
    if (!at.under || !at.right || !at.copyLined || at.bar || at.jobRows || at.long) throw new Error('the sheet: ' + JSON.stringify(at));
  } },
  // A stopped app's week, with the watchdog running (Status's header says checks are on): not "once Setup turns it on",
  // but that the watchdog doesn't check it while it's stopped (Account 3's tester, task 2).
  { name: "A stopped app's week says it isn't checked while stopped, not to turn Setup on", screen: 'app:mealie', mock: { ...pageMock, watchdog }, run: async (page) => {
    // UI PR 3: the word on the tile, the why on its hover (details on demand).
    const tile = '.tile:has-text("This week")';
    await page.waitForSelector(`${tile}:has-text("Not checked")`, { timeout: 5000 });
    if ((await page.getAttribute(tile, 'title')) !== "The watchdog doesn't check it while it's stopped") throw new Error('the why on hover: ' + await page.getAttribute(tile, 'title'));
    if (await page.isVisible(`${tile}:has-text("once Setup turns it on")`) || /Setup/.test(await page.getAttribute(tile, 'title') || '')) throw new Error('it says to turn on what is on');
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
  // Its page says the same at the top, beside Start.
  { name: 'Stopped by itself: its page says when and why', screen: 'app:mealie', mock: stoppedByItself(), run: async (page) => {
    await page.waitForSelector('.pill.bad:has-text("Stopped at 3:12 AM: it ran out of memory")', { timeout: 5000 });
  } },
  // The facts under an app's name keep to one left edge with its logo: two across, the second row had the line and the
  // step in of a fact beside another, with nothing beside it.
  { name: "An app's page: its facts start at the page's edge, two across and one", screen: 'app:vikunja', mock: pageMock, run: async (page) => {
    for (const [width, across] of [[1024, 2], [540, 1], [1280, 4]]) {
      await page.setViewportSize({ width, height: 800 });
      await page.waitForFunction((n) => getComputedStyle(document.querySelector('.tiles.facts')).gridTemplateColumns.split(' ').length === n, across, { timeout: 3000 });
      const off = await page.$$eval('.tiles.facts > .tile', (ts, n) => ts.map((t, i) => { const c = getComputedStyle(t); return [i % n === 0, parseFloat(c.borderLeftWidth) > 0, parseFloat(c.paddingLeft) > 0, t.querySelector('.label').textContent]; })
        .filter(([first, line, step]) => line === first || step === first).map((x) => x[3]), across);
      if (off.length) throw new Error(`${width} wide, ${across} across: ${off.join(', ')}`);
    }
  } },
  // The owner, Jan 1: stopped the proxy from the phone, away from home, and was locked out.
  ...[true, false].map((phone) => ({ name: phone ? 'A phone can’t stop what it comes in through, only for a while' : 'The computer can still stop the proxy', screen: 'app:adguard-home', phone: phone ? ['companion', 'can-change'] : undefined, run: async (page) => {
    await page.waitForSelector('.pagehead .btngroup', { timeout: 5000 });
    const words = await page.$$eval('.pagehead .btngroup button', (l) => l.map((b) => b.textContent.trim()).filter((t) => t !== '▾'));
    const want = phone ? 'Restart' : 'Restart, Stop';
    if (words.filter((w) => !w.startsWith('Stop for a while')).join(', ') !== want) throw new Error(`it offers ${words.join(', ')}, not ${want}`);
    if (!words.some((w) => w.startsWith('Stop for a while'))) throw new Error('no Stop for a while');
  } })),
  // On an app's page, Stop for a while opens its times under it; the one picked stops the app until then.
  // Stop on an app's page asks for a second click, as a group's Stop does; it goes back to Stop when the focus leaves it.
  { name: 'Stop on an app’s page asks for a second click', screen: 'app:vikunja', mock: pageMock, run: async (page) => {
    const stop = page.locator('#app .pagehead .btngroup button:text-is("Stop")');
    await stop.click({ timeout: 5000 });
    await page.waitForSelector('#app .pagehead button.confirm[aria-label^="Click again to stop "]', { timeout: 1000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction)) throw new Error('one click on Stop stopped the app');
    await page.keyboard.press('Tab');
    await page.waitForSelector('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 1000 });
    await stop.click();
    await page.click('#app .pagehead button[aria-label^="Click again to stop "]');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
  // The owner, Jan 1: "The status screen moves a lot when you click stop." Asked again, nothing on the page moves.
  { name: 'Stop asks again in its own place: nothing on the page moves, at any phone’s width or text size', screen: 'app:vikunja', phone: ['companion', 'can-change'], mock: pageMock, run: async (page) => {
    // Its words in its middle, and no wider than the longer of them needs.
    const middle = async (b) => { const m = await b.evaluate((e) => { const r = document.createRange(); r.selectNodeContents(e); const w = r.getBoundingClientRect(), q = e.getBoundingClientRect(); return { off: (w.left + w.right - q.left - q.right) / 2, high: (w.top + w.bottom - q.top - q.bottom) / 2, spare: q.width - w.width }; }); if (Math.abs(m.off) > 1.5 || Math.abs(m.high) > 1 || m.spare > 44) throw new Error(`its words: ${JSON.stringify(m)}`); };
    await middle(page.locator('#app .pagehead .btngroup > button').nth(1));
    const places = () => page.$$eval('#app .pagehead, #app .pagehead button, #app .tiles.facts > .tile, #app .pagecard', (l) => l.filter((e) => e.checkVisibility())
      .map((e) => { const r = e.getBoundingClientRect(); return [e.id || e.getAttribute('aria-label')?.replace(/^Click again.*/, 'Stop') || e.textContent.slice(0, 24), ...[r.left, r.top, r.width, r.height].map((n) => Math.round(n * 2) / 2)].join(' '); }));
    for (const width of [360, 375, 390, 402, 430, 820]) {
      for (const zoom of [1, 1.2, 1.5]) {
        await page.setViewportSize({ width, height: 844 });
        await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', String(z)), zoom);
        await page.waitForTimeout(60);
        const stop = page.locator('#app .pagehead .btngroup > button').nth(1);
        const names = (l) => l.map((x) => x.replace(/^(Stop|Sure\?) /, 'Stop '));
        const before = names(await places());
        await stop.click();
        await page.waitForSelector('#app .pagehead button.confirm', { timeout: 1000 });
        const after = names(await places());
        const moved = after.filter((x, i) => x !== before[i]);
        if (moved.length || after.length !== before.length) throw new Error(`${width}px, text at ${zoom * 100}%: ${moved.slice(0, 4).join('; ')}`);
        if (zoom === 1) await middle(stop);
        if (await stop.getAttribute('aria-label') !== 'Click again to stop Vikunja' || await stop.innerText() !== 'Sure?') throw new Error('it does not ask');
        if (await stop.evaluate((b) => { const i = document.createElement('i'); i.style.color = 'var(--bad)'; b.after(i); const same = getComputedStyle(i).color === getComputedStyle(b).color; i.remove(); return !same; })) throw new Error('asked again, it is not red');
        await stop.evaluate((b) => b.blur());
        await page.waitForSelector('#app .pagehead button.confirm', { state: 'detached', timeout: 1000 });
      }
    }
  } },
  // "the centering on the copy symbol also is weird too": it stood at the far edge, away from an address of two lines.
  { name: 'The copy sign is right beside an address, level with its first line, on one line or more, and Problems’ is at its card’s edge', screen: 'app:vikunja', phone: ['companion', 'can-change'], mock: { ...pageMock, logProblems: { vikunja: logTrouble },
    status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, url: 'https://vikunja-tasks-and-lists.a-rather-long-homelab-name.example.com', address: 'vikunja-tasks-and-lists.a-rather-long-homelab-name.example.com' } : a)) } }, run: async (page) => {
    for (const width of [360, 390, 430, 820]) {
      await page.setViewportSize({ width, height: 844 });
      await page.waitForTimeout(60);
      const m = await page.$eval('#app .addrline', (l) => {
        const r = document.createRange(); r.selectNodeContents(l.querySelector('a'));
        const q = [...r.getClientRects()], s = l.querySelector('.copyicon svg').getBoundingClientRect();
        return { lines: new Set(q.map((x) => Math.round(x.top))).size, gap: s.left - Math.max(...q.map((x) => x.right)), off: (s.top + s.bottom - q[0].top - q[0].bottom) / 2, out: l.querySelector('.copyicon').getBoundingClientRect().right - l.getBoundingClientRect().right };
      });
      if (m.lines < 2 || m.gap < 2 || m.gap > 14 || Math.abs(m.off) > 2 || m.out > 1) throw new Error(`${width}px: ${JSON.stringify(m)}`);
      await assertCleanLayout(page);
      const edge = await page.$eval('#helpCopy', (b) => { const card = b.closest('.card, .pagecard'), c = card.getBoundingClientRect(); return c.right - parseFloat(getComputedStyle(card).paddingRight) - b.querySelector('svg').getBoundingClientRect().right; });
      if (Math.abs(edge) > 2) throw new Error(`${width}px: Problems' copy sign is ${edge}px off its card's edge`);
    }
    await page.evaluate(() => { navigator.clipboard.writeText = (t) => { window.__copied = t; return Promise.resolve(); }; });
    await page.click('#app .addrline .copyicon');
    await page.waitForSelector('#app .addrline .copyicon.copied', { timeout: 2000 });
  } },
  { name: 'Stop for a while on an app’s page', screen: 'app:vikunja', mock: pageMock, run: async (page) => {
    const btn = page.locator('.pagehead button:has-text("Stop for a while")');
    await btn.waitFor({ timeout: 5000 });
    // One control: the ▾ as tall as Restart and Stop, on their line (it sat at the top, a third shorter).
    const run = await page.$$eval('.pagehead .btngroup .btn', (bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.bottom)].join('-'); }));
    if (run.length !== 3 || new Set(run).size !== 1) throw new Error(`Restart, Stop and its ▾ aren't one height: ${run.join(' | ')}`);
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
  // ⌘Z (Ctrl+Z) undoes too while the note shows, as Undo does; the note goes by itself after 10 seconds, but not while the
  // pointer is on it.
  { name: 'Undo: ⌘Z after a Stop, and the note’s 10 seconds', screen: 'app:vikunja', run: async (page) => {
    await page.click('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 5000 });
    await page.click('#app .pagehead button[aria-label^="Click again to stop "]');
    await page.waitForSelector('.undonote .undowords:text-is("Stopped Vikunja")', { timeout: 5000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Stop: it runs on the row now');
    const mac = await page.evaluate(() => /Mac/.test(navigator.platform));
    await page.keyboard.press(mac ? 'Meta+z' : 'Control+z');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 2, null, { timeout: 5000 });
    if (await page.isVisible('.undonote')) throw new Error('the note stayed after ⌘Z');
    await page.waitForSelector('#app .pagehead .btngroup button:text-is("Stop")', { timeout: 5000 });
    await page.click('#app .pagehead .btngroup button:text-is("Stop")');
    await page.click('#app .pagehead button[aria-label^="Click again to stop "]');
    const note = page.locator('.undonote');
    await note.waitFor({ timeout: 5000 });
    await note.hover();
    await page.waitForTimeout(10600);
    if (!(await note.isVisible())) throw new Error('the note went while the pointer was on it');
    await page.mouse.move(5, 5);
    await note.waitFor({ state: 'detached', timeout: 11000 });
  } },
  // An app that answers on the computer alone (http://localhost:…): that is another device's own localhost, so no Open there.
  ...[true, false].map((phone) => ({ name: `An app only on the computer: ${phone ? 'the web page says so, with no Open' : 'the Mac opens it'}`, screen: 'app:vikunja', ...(phone && { phone: ['companion', 'can-change'] }), mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, address: undefined, url: 'http://localhost:3456' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#app.active .facts .tile', { timeout: 5000 });
    const address = (await page.locator('#app .facts .tile').first().innerText()).replace(/\s+/g, ' ');
    const open = await page.locator('#app .toolbar button:text-is("Open")').count();
    if (phone && (open || !/Only on the Mac/.test(address) || /localhost|Copy/.test(address))) throw new Error(`${open} Open, and it reads ${address}`);
    if (!phone && (!open || !/localhost:3456/.test(address))) throw new Error(`${open} Open, and it reads ${address}`);
  } })),
  // Nobody's film is cut off by one press: who plays is counted, never named, and a Restart asks once more.
  ...[false, true].map((phone) => ({ name: `Somebody plays from it: the page says so, and Restart asks first${phone ? ', on a phone' : ''}`, screen: 'app:navidrome', ...(phone && { phone: ['companion', 'can-change'] }), mock: { playing: { navidrome: 2 } }, run: async (page, shot) => {
    if (phone) await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForSelector('#app .titlerow .pill:has-text("2 playing")', { timeout: 5000 });
    const before = await page.locator('#app .toolbar').boundingBox();
    await page.click('#app .toolbar button:text-is("Restart")', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.calls.AppAction || 0)) throw new Error('one press restarted it under somebody');
    await page.waitForSelector('#app .toolbar button:text-is("Sure?")', { timeout: 2000 });
    const after = await page.locator('#app .toolbar').boundingBox();
    if (Math.abs(after.height - before.height) > 1) throw new Error(`the buttons moved: ${before.height} to ${after.height}`);
    if (shot) await shot(`Somebody plays${phone ? ' phone' : ''}`);
    await page.click('#app .toolbar button:text-is("Sure?")', { timeout: 2000 });
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } })),
  { name: 'Nobody plays from it: Restart is one press, as ever', screen: 'app:navidrome', mock: { playing: {} }, run: async (page) => {
    await page.waitForSelector('#app .titlerow .pill', { timeout: 5000 });
    if (/playing/.test(await page.locator('#app .titlerow .pill').innerText())) throw new Error('it says somebody plays');
    await page.click('#app .toolbar button:text-is("Restart")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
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
    if (await page.isVisible('#appLog .explained') || await page.evaluate(() => window.__leaked)) throw new Error("Vikunja's answer shows on Navidrome's page");
  } },
  // The owner (Dec 24): "make debugging in general a lot more simple", and "The UI needs to be nice too. No log UI."
  { name: "An app's problems are rows in plain words, each with the way to its fix, and no line of the log", screen: 'app:vikunja', mock: { logProblems: { vikunja: logTrouble }, logs: { vikunja: 'one\ntwo\n' } }, run: async (page) => {
    await page.waitForSelector('#appLog .problems li', { timeout: 5000 });
    const rows = await page.locator('#appLog .problems li').allInnerTexts();
    if (rows.length !== 4 || !/^Cloudflare refused the token\s+24 times, last .+\s+Open Settings$/.test(rows[0]) || !/^A repeating error/.test(rows[2]) || !/^One other error/.test(rows[3])) throw new Error(JSON.stringify(rows));
    const card = await page.locator('#appLog').innerText();
    if (/certbot|9109|project 12/.test(card)) throw new Error('the log shows on the page: ' + card);
    // Copy takes the homelab's own text, with nothing private in it, as it stands.
    await page.click('#helpCopy[aria-label="Copy for help"]');
    await page.waitForSelector('#helpCopy.copied', { timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.clipboard)) !== logTrouble.help) throw new Error('it copied something else');
    // No way to the log, nor its lines in a tooltip (the owner, Dec 31).
    if (await page.locator('#appLog :text-is("Show log"), #appLog :text-is("Show"), #appLog li[title], #logSheet, [role=log]').count()) throw new Error('a way to the log is left');
    if (await page.evaluate(() => window.__MOCK.calls.Logs || 0)) throw new Error('the page read the log');
    await page.click('#appLog .problems li:first-child button:text-is("Open Settings")');
    await page.waitForSelector('#settings.screen.active :text("Cloudflare API token")', { timeout: 5000 });
  } },
  { name: "An app with no problems says so on one line, and offers nothing to copy", screen: 'app:vikunja', mock: { logs: { vikunja: Array.from({ length: 200 }, (_, i) => `line ${i + 1}`).join('\n') } }, run: async (page) => {
    await page.waitForSelector('#appLog .noproblems:has-text("No problems today")', { timeout: 5000 });
    if (await page.locator('#helpCopy').count()) throw new Error('Copy for help with nothing wrong');
  } },
  { name: "An app's problems on a device that only looks change nothing", screen: 'app:vikunja', phone: ['companion'], mock: { ...pageMock, logProblems: { vikunja: logTrouble } }, run: async (page) => {
    await page.waitForSelector('#appLog .problems li', { timeout: 5000 });
    const said = await page.locator('#appLog .problems button').allInnerTexts();
    if (said.length) throw new Error('a button to change something: ' + said);
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (wide > 0) throw new Error(`the page is ${wide}px too wide`);
  } },
  { name: "An app's problems on an iPad allowed to change things: Settings opens there, and Renew renews the certificate", screen: 'app:vikunja', phone: ['companion', 'can-change'], mock: { ...pageMock, logProblems: { vikunja: logTrouble } }, run: async (page) => {
    await page.setViewportSize({ width: 1000, height: 690 });
    await page.waitForSelector('#appLog .problems li:nth-child(1) button:text-is("Open Settings")', { timeout: 5000 });
    if (await page.locator('#appLog .hostonly, #appLog button:text-is("Open Setup")').count()) throw new Error('it still sends you to the Mac');
    await page.click('#appLog .problems li:nth-child(2) button:text-is("Renew")');
    await page.waitForSelector('#numbersSheet li:has-text("Website certificate") .muted:text-is("Renewed")', { timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabRan);
    if (JSON.stringify(ran) !== '["domain-renew"]') throw new Error(JSON.stringify(ran));
  } },
  { name: "An app's tile says what its log keeps saying, and one the homelab doesn't know stays off Home's number", screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', repeating: 'Same error, 24 times' } : a.id === 'navidrome' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', repeating: 'Another app refused its key' } : a)) } }, run: async (page) => {
    await toStatusPart(page, 'find');
    await page.waitForSelector('#statusPart .cattile:has-text("Vikunja"):has-text("Same error, 24 times")', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile:has-text("Navidrome"):has-text("Another app refused its key")', { timeout: 5000 });
    const said = await page.evaluate(() => document.querySelector('#statusCount')?.title || '');
    if (/Vikunja/.test(said)) throw new Error('it raised Home’s number: ' + said);
  } },
  // The owner (Dec 28): Sonarr, Radarr, Lidarr and Prowlarr each had an orange triangle for what puts itself right.
  { name: "What puts itself right is no warning on an app's tile, and is still on its page", screen: 'status', mock: { logProblems: { vikunja: { app: 'vikunja', name: 'Vikunja', problems: [{ known: 'too-many', title: 'A site asked it to slow down', text: 'status code: 429', count: 40, repeating: true }], help: '' } }, status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', repeating: 'A site asked it to slow down', repeatingSettles: true } : a)) } }, run: async (page) => {
    await toStatusPart(page, 'find');
    const tile = page.locator('#statusPart .cattile[data-app="vikunja"]');
    await tile.locator('.dot.ok').waitFor({ timeout: 5000 });
    if (await tile.locator('.dot.warn, .dot.bad').count() || /slow down/.test(await tile.innerText())) throw new Error('still marked: ' + await tile.innerText());
    await tile.locator('.catname').click();
    await page.waitForSelector('#appLog .problems li:has-text("A site asked it to slow down")', { timeout: 5000 });
  } },
  // The owner (Dec 23) had just installed Pocket ID: with no account yet its sign-in page only went round. Open goes where
  // the first account is made, the page still shows the plain address, and No passkey? is for this computer alone.
  { name: "A new Pocket ID opens where the first account is made", screen: 'app:pocket-id', mock: { status: pocketNew }, run: async (page) => {
    await openAppPage(page, 'Pocket ID');
    await page.click('#app .pagehead button.primary:text-is("Open")', { timeout: 5000 });
    const at = await page.evaluate(() => window.__MOCK.opened);
    if (at !== 'https://id.example.test/setup') throw new Error(`Open went to ${at}`);
    const shown = await page.textContent('#app .facts');
    if (!shown.includes('id.example.test') || shown.includes('/setup')) throw new Error(`the address shows as: ${shown}`);
    await page.click('#app button:text-is("No passkey?")');
    await page.waitForSelector('#cliTitle:text-is("Make your Pocket ID account")', { timeout: 5000 });
    if (!(await page.isVisible('#cliActions img'))) throw new Error('no code to scan');
    await page.evaluate(() => { window.__MOCK.opened = ''; });
    await page.click('#cliActions button:text-is("Open here")');
    if ((await page.evaluate(() => window.__MOCK.opened)) !== 'https://id.example.test/setup') throw new Error('Open here did not open it');
    await assertCleanLayout(page);
  } },
  { name: 'No passkey? signs the admin of Pocket ID in once', screen: 'app:pocket-id', mock: { status: pocketIn, wayIn: { link: 'https://id.example.test/lc/once', username: 'sam' } }, run: async (page) => {
    await openAppPage(page, 'Pocket ID');
    await page.click('#app .pagehead button.primary:text-is("Open")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.opened)) !== 'https://id.example.test') throw new Error('one with an account opened somewhere else');
    await page.click('#app button:text-is("No passkey?")');
    await page.waitForSelector('#cliTitle:text-is("Sign sam in to Pocket ID")', { timeout: 5000 });
    const words = await page.textContent('#cliActions');
    if (!words.includes('Works once, for 15 minutes')) throw new Error(`the sheet says: ${words}`);
    if (words.includes('Point the phone’s camera')) throw new Error('two sentences on what to do');
    await assertCleanLayout(page);
  } },
  { name: "No passkey? is on Pocket ID's page alone, and only on the homelab's own computer", screen: 'app:vikunja', run: async (page) => {
    await openAppPage(page, 'Vikunja');
    if (await page.isVisible('#app button:text-is("No passkey?")')) throw new Error("No passkey? shows on Vikunja's page");
  } },
  { name: 'The web page opens a new Pocket ID at its first page, and has no No passkey?', screen: 'app:pocket-id', phone: ['companion', 'can-change'], mock: { status: pocketNew }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#app .pagehead button.primary:text-is("Open")', { timeout: 5000 });
    if (await page.isVisible('#app button:text-is("No passkey?")')) throw new Error('a browser is offered a way in');
    await page.click('#app .pagehead button.primary:text-is("Open")');
    if ((await page.evaluate(() => window.__MOCK.opened)) !== 'https://id.example.test/setup') throw new Error('Open went somewhere else');
  } },
  { name: 'No Explain without a local model', screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appLog .noproblems', { timeout: 5000 });
    if (await page.isVisible('#appLog button:has-text("Explain this")')) throw new Error('Explain shows without Ollama');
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
    await page.click('#app button[aria-label^="Click again to stop "]', { timeout: 1000 });
    await page.waitForSelector('#app .pill:has-text("Stopping…")', { timeout: 300 });
    await page.waitForSelector('#app .rowerr:has-text("Could not stop: the container runtime stopped answering")', { timeout: 5000 });
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Vikunja")) .catline.bad:has-text("Could not stop")', { state: 'attached', timeout: 2000 });
    if (!(await page.isVisible('#app .pill.ok:has-text("Running")'))) throw new Error('the page did not go back to Running');
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Stop: it runs on the row now');
    await page.click('#app button:text-is("Restart")', { timeout: 2000 });
    await page.waitForSelector('#app .rowerr:has-text("Could not restart")', { timeout: 5000 });
    if (await page.isVisible('#app .rowerr:has-text("Could not stop")')) throw new Error('the old failure stayed after another action');
  } },
  { name: "Restart from an app's page, which says so at once", screen: 'app:vikunja', mock: { actionDelay: 600 }, run: async (page) => {
    await page.click('#app button:text-is("Restart")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Restarting…")', { timeout: 2000 });
    if (await page.isVisible('#cliPanel')) throw new Error('a sheet opened for a Restart: it runs on the page now');
    await page.waitForSelector('#app .pill.ok:has-text("Running")', { timeout: 5000 });
  } },
  { name: "An app's page copies its address and explains its log", screen: 'app:vikunja', mock: { explainer: 'llama3.2:latest', explained: { vikunja: 'Vikunja is fine.' } }, run: async (page) => {
    // The copy sign alone, on the address's own line (the owner, Dec 31); no Copy button, and no line under it.
    await page.click('#app .addrline button[aria-label="Copy address"]', { timeout: 5000 });
    await page.waitForSelector('#app .addrline button[aria-label="Copied"]', { timeout: 2000 });
    // A tick for 2 seconds (DEV-07), then the copy sign again.
    await page.waitForSelector('#app .addrline button[aria-label="Copy address"]', { timeout: 2600 });
    const tile = page.locator('#app .tile:has-text("Address")');
    if (/Copy|internet/.test(await tile.innerText())) throw new Error('the Address still says ' + (await tile.innerText()));
    if (await tile.locator('button').count() !== 1) throw new Error('more than the copy sign');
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
  // Its updates in one card (the owner, Dec 18): Nightly, Sundays only or Off, said at once; Tell me if it stops in
  // Settings, which no longer holds the updates or the backup.
  // UI PR 3 (the owner, Dec 18: 11:32 PM on the strip and 11:26 PM in Settings): one backup time and one Backups ›, on
  // the tile; the version it runs from its image's tag, in Updates; one gear-like button in the header, named.
  { name: "An app's page: one backup time, the version it runs, one settings button", screen: 'app:vikunja', run: async (page) => {
    await page.waitForSelector('#appBackup', { timeout: 5000 });
    const links = await page.locator('#app a:text-is("Backups ›"), #app button:text-is("Backups ›")').count();
    if (links !== 1) throw new Error(`${links} Backups › links`);
    if (await page.locator('#appSettings :text("backup")').count()) throw new Error('a backup time still in Settings');
    const times = await page.$$eval('#app', (as) => (as[0].textContent.match(/\b\d{1,2}:\d\d\s?(AM|PM)\b/g) || []).filter((t, i, all) => all.indexOf(t) === i));
    if (times.length > 1) throw new Error('two backup times on the page: ' + times.join(', '));
    await page.waitForSelector('#appUpdates .version', { timeout: 5000 });
    const v = (await page.textContent('#appUpdates .version')).trim();
    if (v !== '0.24.6' || (await page.getAttribute('#appUpdates .version', 'title')) !== 'vikunja/vikunja:0.24.6') throw new Error(`the version: ${v}`);
    for (const label of ['Check for an update', 'Roll back']) if (!(await page.locator(`#appUpdates :is(button, a):has-text("${label}")`).count())) throw new Error(`no ${label} in Updates`);
    const gears = await page.$$eval('.pagehead .iconbtn.gear', (bs) => bs.map((b) => b.getAttribute('aria-label') || ''));
    if (gears.length !== 1 || !gears[0]) throw new Error('the header’s settings buttons: ' + JSON.stringify(gears));
    if (await page.locator('.pagehead button[aria-label="Settings"]').count()) throw new Error('a second Settings button in the header');
  } },
  { name: "An app's updates and alerts change at once, and say so", screen: 'app:vikunja', mock: { settingDelay: 600 }, run: async (page) => {
    const when = (label) => `#appUpdates .seg button[aria-checked="true"]:text-is("${label}")`;
    const sw = (label) => `#appSettings input.switch[aria-label="${label}"]`;
    await page.waitForSelector(when('Nightly'), { timeout: 5000 });
    if (!(await page.isChecked(sw('Tell me if it stops')))) throw new Error('Tell me if it stops starts off');
    // Gone from Settings: the updates' switches and the backup's own line (one backup time, on the tile).
    for (const gone of [sw('Nightly updates'), sw('Only on Sundays'), '#appSettings :text("In the nightly backup")']) if (await page.locator(gone).count()) throw new Error(`${gone} is still in Settings`);
    // Vikunja can't be published: no Reach it away from home.
    if (await page.$(sw('Reach it away from home'))) throw new Error('Vikunja shows the reach switch');
    await page.click('#appUpdates .seg button:text-is("Off")');
    await page.waitForSelector(when('Off'), { timeout: 300 });
    await page.waitForSelector('#appUpdates .updwhen:not(.busy)', { timeout: 5000 });
    await page.click(sw('Tell me if it stops'));
    await page.waitForSelector('#appSettings:has-text("Shown on Home only")', { timeout: 300 });
    await page.waitForSelector(`${sw('Tell me if it stops')}:not([disabled])`, { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['vikunja', 'updates', false], ['vikunja', 'alerts', false]])) throw new Error('set ' + JSON.stringify(set));
    // Status says so too, once read again: still Off.
    await page.waitForTimeout(300);
    await page.waitForSelector(when('Off'), { timeout: 5000 });
  } },
  // Home only: a public app's Reach it away from home switch, on its page only (not on Vikunja, which can't be
  // published: the settings case checks that); off says home only at once and is the setting "away".
  { name: "An app's reach: Reach it away from home shows on a public app and turns it home only", screen: 'app:paperless', mock: { settingDelay: 600 }, run: async (page) => {
    const sw = `#appSettings input.switch[aria-label="Reach it away from home"]`;
    await page.waitForSelector(sw, { timeout: 5000 });
    if (!(await page.isChecked(sw))) throw new Error('a public app reached away starts off');
    await page.waitForSelector('#appSettings:has-text("Through Cloudflare, which can see what passes")');
    await page.click(sw);
    if (await page.isChecked(sw)) throw new Error('the switch did not move at once');
    await page.waitForSelector('#appSettings:has-text("Home Wi-Fi only")', { timeout: 300 });
    await page.waitForSelector(`${sw}:not([disabled])`, { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['paperless', 'away', false]])) throw new Error('set ' + JSON.stringify(set));
    if (await page.isChecked(sw)) throw new Error('the switch went back after Status was read');
    const reach = await page.evaluate(() => window.__MOCK.status.apps.find((a) => a.id === 'paperless').reach);
    if (reach !== 'home') throw new Error('Status says ' + reach);
  } },
  // The owner, Dec 31: the Address is the address. Whether it is reached away from home is said once, by its switch below.
  { name: "An app's Address leaves being on the internet to Reach it away from home", screen: 'app:paperless', run: async (page) => {
    const sw = `#appSettings input.switch[aria-label="Reach it away from home"]`;
    await page.waitForSelector(sw, { timeout: 5000 });
    const said = () => page.evaluate(() => document.querySelector('#app .facts')?.textContent || '');
    if (!(await page.isChecked(sw)) || /private network|internet/.test(await said())) throw new Error('away: ' + (await said()));
    await page.waitForSelector('#appSettings:has-text("Through Cloudflare")', { timeout: 5000 });
    await page.click(sw);
    await page.waitForSelector('#appSettings:has-text("Home Wi-Fi only")', { timeout: 5000 });
    if (await page.isChecked(sw)) throw new Error('the switch is on');
    // The owner, Dec 1: home only is the usual case, and says nothing.
    if (/private network|internet/.test(await said())) throw new Error('home only: ' + (await said()));
  } },
  // An update window per app: Sundays only, said at once; days set from the CLI named instead; Off holds them.
  { name: "An app's update window: Sundays only, and the days the CLI set", screen: 'app:vikunja', mock: { settingDelay: 600 }, run: async (page) => {
    const when = (label) => `#appUpdates .seg button[aria-checked="true"]:text-is("${label}")`;
    await page.waitForSelector(when('Nightly'), { timeout: 5000 });
    await page.click('#appUpdates .seg button:text-is("Sundays only")');
    await page.waitForSelector(when('Sundays only'), { timeout: 300 });
    await page.waitForSelector('#appUpdates .updwhen:not(.busy)', { timeout: 5000 });
    const set = await page.evaluate(() => window.__MOCK.settingsSet);
    if (JSON.stringify(set) !== JSON.stringify([['vikunja', 'sundays', true]])) throw new Error('set ' + JSON.stringify(set));
    await page.waitForSelector(when('Sundays only'), { timeout: 5000 });
    // Days set from the CLI (homelab updates days vikunja sat+sun): the choice names them.
    await page.evaluate(() => { const M = window.__MOCK; M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, updateDays: ['sat', 'sun'] } : a)) }; });
    await page.click('#appSettings input.switch[aria-label="Tell me if it stops"]'); // a change reads Status again
    await page.waitForSelector(when('Saturdays and Sundays only'), { timeout: 5000 });
    await page.waitForSelector('#appUpdates .updwhen:not(.busy)', { timeout: 5000 });
    await page.click('#appUpdates .seg button:text-is("Off")');
    await page.waitForSelector(when('Off'), { timeout: 300 });
  } },
  { name: "A stopped app's nightly updates can be held too", screen: 'app:vikunja', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await page.click('#appUpdates .seg button:text-is("Off")', { timeout: 5000 });
    await page.waitForSelector('#appUpdates .seg button[aria-checked="true"]:text-is("Off")', { timeout: 5000 });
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
    await page.waitForSelector('#cliPlan:has-text("Its data is backed up first, and stays on disk.")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.homelabRan)).length !== 1) throw new Error('it ran before the confirm');
    await page.click('#cliActions button:has-text("Back up and remove")');
    await page.waitForSelector('#cliActions button:has-text("Close")', { timeout: 5000 });
    await page.waitForSelector('#app .pill:has-text("Not installed")', { timeout: 5000 });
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
];
