// Home's smokes: the numbers on Home, Library and Backups, put right with one click (status/clearNumbers.tsx).
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { hoursAgo } from '../fixtures/base.mjs';
import { backups, status, watchdog } from '../fixtures/home.mjs';
import { finances } from '../fixtures/finances.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { tidy } from '../fixtures/library.mjs';

const well = { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) };
/** A failing check no job puts right. */
export const numbersWatchdog = { ...watchdog, failing: [{ name: 'crowdsec bouncer', problem: 'no pull for 9 minutes', since: hoursAgo(0.3) }] };
const number = (page, id, want) => page.waitForFunction(([i, w]) => document.getElementById(i).textContent.trim() === w, [id, want], { timeout: 8000 });
const oldCopy = { ...backups, stale: 1, plainExports: [], copies: backups.copies.map((c) => (c.id === 'mealie' ? { ...c, app: '', state: 'stale' } : { ...c, state: c.state === 'stale' ? 'fresh' : c.state })) };
// The new music library swapped in, its check not passed, with one download only you can place and one still coming in.
const swappedIn = (more) => ({ ...tidy, checks: [], libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped', ...more } : l)),
  needs: [{ path: '/Users/you/Downloads/stuff', name: 'stuff', kind: '', why: "Couldn't tell what it is" }, { path: '/Users/you/Downloads/Dune.Part.Two.2024', name: 'Dune.Part.Two.2024', kind: 'movies', why: 'still downloading', waiting: true }] });
const iPad = (page) => page.setViewportSize({ width: 1210, height: 834 });
const backupsNumber = '#statusSide button[data-key="backups"] .count';

export const homeNumbersSmokes = [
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
    await page.waitForSelector('#tidyNeeds li.tidygroup:has-text("Waiting")', { timeout: 5000 });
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
    await page.waitForSelector('#numbersSheet li:has-text("crowdsec bouncer") button:text-is("Open")', { timeout: 8000 });
    await page.click('#numbersSheet button:text-is("Hide the number")');
    await page.waitForSelector('#numbersSheet', { state: 'hidden', timeout: 2000 });
    await number(page, 'statusCount', '');
    await page.evaluate((w) => window.__emit('status:changed', { status: { ...w, apps: w.apps.map((a, i) => (i ? a : { ...a, health: 'unhealthy' })) } }), well);
    await number(page, 'statusCount', '2');
  } },
  { name: 'The numbers: a certificate about to run out is listed by name', screen: 'status', mock: { status: well, watchdog: { ...watchdog, failing: [{ name: 'website certificate', problem: 'the certificate runs out in 12 days', since: hoursAgo(3) }] } }, run: async (page) => {
    await number(page, 'statusCount', '1');
    await page.click('#statusCount');
    await page.waitForSelector('#numbersSheet li:has-text("Website certificate"):has-text("Runs out soon") button:text-is("Open")', { timeout: 8000 });
    if (await page.isVisible('#numbersSheet :text("Check failing")')) throw new Error('still only a failing check');
  } },
  { name: "The numbers: a problem in an app's log opens the app, a key turned away its setting", screen: 'status', mock: { status: { ...well, apps: well.apps.map((a, i) => (i ? a : { ...a, repeating: 'Certificate not renewed' })) }, watchdog: { ...watchdog, failing: [{ name: `log (${well.apps[0].name})`, problem: 'Certificate not renewed, 24 times', since: hoursAgo(3) }, { name: 'saved key (Cloudflare API token)', problem: 'it no longer works', since: hoursAgo(3) }] } }, run: async (page) => {
    await number(page, 'statusCount', '2');
    await page.click('#statusCount');
    await page.waitForSelector(`#numbersSheet li:has-text("${well.apps[0].name}"):has-text("Certificate not renewed")`, { timeout: 8000 });
    const key = '#numbersSheet li:has-text("Cloudflare API token"):has-text("No longer works") button:text-is("Open")';
    await page.waitForSelector(key, { timeout: 8000 });
    if (await page.isVisible('#numbersSheet :text("Check failing")') || await page.isVisible('#numbersSheet :text("saved key (")')) throw new Error("the check's own name shows");
    await page.click(key);
    await page.waitForSelector('#settings:visible :text("Cloudflare API token")', { timeout: 8000 });
  } },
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
