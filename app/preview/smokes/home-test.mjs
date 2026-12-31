// Test everything, from Home's More…: what passed by name, what needs you with its way to a fix, and a result to paste.
import { status } from '../fixtures/home.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

const names = ['docker engine', 'vikunja', 'paperless', 'vaultwarden', 'vaultwarden backup', 'duplicati Homelab Photos', 'disk space (photos)', 'drive health (Hobbies)', 'website certificate', 'home dns', 'crowdsec bouncer', 'requests arriving'];
const run = { lastRun: new Date().toISOString(), checks: names.length, names, shown: { 'disk space (photos)': 'Hobbies' }, failing: [], pending: 0, week: {} };
const well = { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) };
const wrong = { ...run, failing: [{ name: 'website certificate', problem: 'it runs out in 5 days', since: new Date().toISOString(), found: true }] };
const openIt = async (page) => {
  await page.click('#statusMore', { timeout: 5000 });
  await page.click('#testAll', { timeout: 3000 });
};
const shot = async (page, name) => { if (!process.env.SMOKE_SHOTS) return; await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/test-${name}-${process.env.THEME}.png` }); };
const sizes = [[1280, 800], [1024, 720]];

export const homeTestSmokes = [
  ...[['on the Mac', {}], ['from a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `Home: Test everything says what passed, ${where}`, screen: 'status', ...at, mock: { status: well, checkNow: run, checkNowMs: 300 }, run: async (page) => {
      await openIt(page);
      await page.waitForSelector('#testTitle:text-is("Testing…")', { timeout: 3000 });
      await page.waitForSelector('#testTitle:text-is("Everything works")', { timeout: 5000 });
      if (await page.locator('#testSheet .testneeds').count() || await page.locator('#testFix').count()) throw new Error('something to fix, with all well');
      await page.click('#testSheet .testkind:has-text("Drives")');
      await page.waitForSelector('#testSheet .testnames:has-text("Hobbies: health, Hobbies: space")', { timeout: 3000 });
      const said = await page.textContent('#testSheet');
      if (/photos: space|duplicati|docker engine \(|vaultwarden backup/.test(said)) throw new Error(`a check's own name shows: ${said}`);
      if (at.phone) { if (await page.locator('#testCopy').count()) throw new Error('Copy result on a phone, whose computer it is not'); await assertCleanLayout(page); } else {
        for (const [w, h] of sizes) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
        await page.click('#testCopy');
        await page.waitForSelector('#testCopy:text-is("Copied")', { timeout: 3000 });
      }
      await shot(page, at.phone ? 'phone' : 'mac');
      await page.click('#testSheet [data-closes]');
      await page.waitForSelector('#testSheet', { state: 'hidden', timeout: 3000 });
    } })),
  { name: 'Home: Test everything names what needs you, not among what passed, and leads to its fix', screen: 'status', mock: { checkNow: wrong, checkNowMs: 50 }, run: async (page) => {
    await openIt(page);
    await page.waitForSelector('#testSheet .testneeds li:has-text("Website certificate")', { timeout: 5000 });
    await page.waitForSelector('#testTitle:text-matches("need")', { timeout: 3000 });
    for (const k of await page.locator('#testSheet .testkind').all()) await k.click();
    if (/Website certificate/.test((await page.locator('#testSheet .testnames').allTextContents()).join())) throw new Error('it passed and it needs you');
    for (const [w, h] of sizes) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    await shot(page, 'needs');
    await page.click('#testFix');
    await page.waitForSelector('#numbersSheet:not([hidden]) button:text-is("Renew")', { timeout: 3000 });
    if (await page.isVisible('#testSheet')) throw new Error('the test stayed under the fix');
  } },
  { name: 'Home: Test everything that can’t run says why, and never that all is well', screen: 'status', mock: { checkNowError: 'could not read the drives', checkNowMs: 50 }, run: async (page) => {
    await openIt(page);
    await page.waitForSelector('#testSheet [role=alert]:has-text("could not read the drives")', { timeout: 5000 });
    if (await page.locator('#testSheet:has-text("Everything works"), #testSheet .testtick').count()) throw new Error('it says something passed');
    await assertCleanLayout(page);
    await shot(page, 'failed');
    await page.evaluate(() => { delete window.__MOCK.checkNowError; });
    await page.click('#testAgain');
    await page.waitForSelector('#testSheet [role=alert]', { state: 'detached', timeout: 5000 });
  } },
  { name: 'Home: a device that may only look has no Test everything', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.click('#statusMore', { timeout: 5000 });
    if (await page.isVisible('#testAll')) throw new Error('Test everything on a device that only looks');
  } },
];
