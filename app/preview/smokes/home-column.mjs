// Home on a wide window (web/src/status/HomeColumn.tsx): Needs you and Happening now over the apps, each there
// only while it has something, and nothing of it in a narrower window, on a wall screen or on a phone.
import { join } from 'node:path';
import { hoursAgo } from '../fixtures/base.mjs';
import { backups, status, watchdog } from '../fixtures/home.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

const minutesAgo = (n) => new Date(Date.now() - n * 6e4).toISOString();
const failing = [{ name: 'website certificate', problem: 'expires in 6 days', since: hoursAgo(1) }];
const quiet = { running: { now: {} }, shrinking: [], done: [] };
const busy = {
  running: { lock: { pid: 1, kind: 'music', action: 'run', start: minutesAgo(20), flags: [] }, now: { progress: { type: 'progress', done: 30, total: 120, label: 'Albums' } } },
  shrinking: [{ kind: 'movies', name: 'A Made Up Film (2020)', percent: 62 }],
  done: [{ at: minutesAgo(1), text: 'Restarted Navidrome', more: 'it had lost its drive' }, { at: minutesAgo(2), text: 'Updated 3 apps', more: 'Gitea, Immich, Mealie' }],
};
const wide = async (page, w = 1600, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.waitForSelector('#statusPanelCard', { timeout: 8000 }); };
const cards = (page) => page.$$eval('#homeColumn .card', (l) => l.filter((x) => x.checkVisibility()).map((x) => x.id));
const same = (got, want, what) => { if (JSON.stringify(got) !== JSON.stringify(want)) throw new Error(`${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); };
const noUpdates = { updatePlan: { apps: [], held: [] } };

export const homeColumnSmokes = [
  { name: 'Home, wide: what needs you and what runs stand over the apps, and no list of what happened', screen: 'status', mock: { ...noUpdates, lately: busy, watchdog: { ...watchdog, failing } }, run: async (page) => {
    await wide(page);
    await page.waitForSelector('#homeNow', { timeout: 15000 });
    same(await cards(page), ['homeNeeds', 'homeNow'], 'the cards');
    if (/Restarted Navidrome|Updated 3 apps|Backup finished/.test(await page.innerText('#status'))) throw new Error('what happened is listed on Home');
    // Across the page over the apps, sharing its width, and the apps in two columns: no part of the page stands empty.
    const at = await page.evaluate(() => { const r = (q) => document.querySelector(q).getBoundingClientRect(); const a = r('#statusPanelCard'), b = r('#homeNeeds'), c = r('#homeNow'), t = r('#tiles');
      return { over: b.bottom < a.top && c.bottom < a.top, top: Math.abs(b.top - c.top), left: Math.abs(b.left - t.left), right: Math.abs(c.right - t.right), apps: Math.abs(a.width - t.width), rows: new Set([...document.querySelectorAll('#statusPanelCard .ovli')].map((x) => Math.round(x.getBoundingClientRect().left))).size }; });
    if (!at.over || at.top > 1 || at.left > 1 || at.right > 1 || at.apps > 1 || at.rows !== 2) throw new Error('the cards: ' + JSON.stringify(at));
    const now = await page.$$eval('#homeNow li', (l) => l.map((x) => x.innerText.replace(/\s+/g, ' ')));
    if (!/25%/.test(now[0]) || now[1] !== 'Shrinking a film 62%') throw new Error('now: ' + now);
    await assertCleanLayout(page);
  } },
  { name: 'Home, wide: a certificate is renewed from the column, and its card goes', screen: 'status', mock: { ...noUpdates, lately: quiet, watchdog: { ...watchdog, failing } }, run: async (page) => {
    await wide(page);
    await page.waitForSelector('#homeNeeds button:text-is("Renew")', { timeout: 8000 });
    await page.evaluate(() => { window.__MOCK.watchdog = { ...window.__MOCK.watchdog, failing: [] }; });
    await page.click('#homeNeeds button:text-is("Renew")');
    await page.waitForSelector('#homeNeeds', { state: 'detached', timeout: 8000 });
    if (await page.locator('#bgJob .bgjob').count()) throw new Error('a chip repeats the column');
    if (await page.isVisible('#numbersSheet')) throw new Error('a list opened by itself');
  } },
  { name: 'Home, wide: a drive OrbStack lost comes back from the column', screen: 'status', mock: { ...noUpdates, lately: quiet, homelabDelay: 600, watchdog: { ...watchdog, failing: [{ name: "apps' drive", problem: "Navidrome can't read it: quit OrbStack and open it again", since: hoursAgo(1) }] } }, run: async (page) => {
    await wide(page);
    await page.waitForSelector('#homeNeeds li:has-text("Drive"):has-text("Apps lost it") button:text-is("Restart OrbStack")', { timeout: 8000 });
    await assertCleanLayout(page);
    await page.evaluate(() => { window.__MOCK.watchdog = { ...window.__MOCK.watchdog, failing: [] }; });
    await page.click('#homeNeeds button:text-is("Restart OrbStack")');
    await page.waitForSelector('#homeNeeds .fixdo:has-text("Restarting OrbStack…")', { timeout: 5000 });
    await assertCleanLayout(page);
    await page.waitForSelector('#homeNeeds', { state: 'detached', timeout: 8000 });
  } },
  { name: 'Home, wide: app updates wait in the column, and Show opens them', screen: 'status', mock: { lately: quiet,
    updatePlan: { apps: [{ id: 'immich-server', name: 'Immich', image: 'ready', news: 'new', running: 'v1.0.0', newest: 'v1.1.0' }], held: [] } }, run: async (page) => {
    await wide(page);
    await page.waitForSelector('#homeNeeds li:has-text("1 app update")', { timeout: 15000 });
    await page.waitForFunction(() => document.querySelector('#homeNeeds .ovlogos img')?.naturalWidth > 0, null, { timeout: 5000 });
    if (!(await page.getAttribute('#homeNeeds .ovlogos img', 'src')).includes('immich')) throw new Error('not its logo');
    // Alone it takes the whole width: beside the apps it left the rest of its column empty (the owner, Dec 31).
    const w = await page.evaluate(() => ['#homeNeeds', '#statusPanelCard', '#tiles'].map((q) => Math.round(document.querySelector(q).getBoundingClientRect().width)));
    if (new Set(w).size !== 1) throw new Error('the widths: ' + w);
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `home-update-${process.env.THEME || ''}.png`) });
    await page.click('#homeNeeds button:text-is("Show")');
    await page.waitForSelector('#cliPanel .updrows li', { timeout: 5000 });
  } },
  { name: 'Home, wide: with nothing to say there is no column, and the apps take the width', screen: 'status', mock: { ...noUpdates, lately: quiet, backups: { ...backups, lastRun: hoursAgo(30) } }, run: async (page) => {
    await wide(page);
    await page.waitForFunction(() => window.__MOCK.latelyAsked > 0, null, { timeout: 15000 });
    await page.waitForTimeout(300);
    same(await cards(page), [], 'the cards');
    const w = await page.evaluate(() => [document.querySelector('#statusPanelCard').offsetWidth, document.querySelector('#tiles').offsetWidth]);
    if (Math.abs(w[0] - w[1]) > 1) throw new Error('the apps: ' + w);
  } },
  { name: 'Home, narrower: no column, and nothing read for it', screen: 'status', mock: { ...noUpdates, lately: busy, watchdog: { ...watchdog, failing } }, run: async (page) => {
    for (const [w, h] of [[1280, 800], [1024, 720]]) {
      await wide(page, w, h);
      await page.waitForTimeout(400);
      same(await cards(page), [], `the cards at ${w}`);
      const cols = await page.$$eval('#statusPanelCard .ovli', (l) => new Set(l.map((x) => Math.round(x.getBoundingClientRect().left))).size);
      if (cols !== 2) throw new Error(`the apps in ${cols} columns at ${w}`);
    }
  } },
  { name: 'Home, wide: an app that stopped is said by its row, not again in the column', screen: 'status', mock: { ...noUpdates, lately: quiet, status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'stopped' } : a)) } }, run: async (page) => {
    await wide(page);
    await page.waitForFunction(() => window.__MOCK.latelyAsked > 0, null, { timeout: 15000 });
    await page.waitForTimeout(300);
    if (await page.locator('#homeNeeds').count()) throw new Error('needs you: ' + await page.innerText('#homeNeeds'));
  } },
];
