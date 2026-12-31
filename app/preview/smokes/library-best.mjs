// Library's smokes for Best versions (homelab links best): its line on Movies and TV, and its sheet, in Connect apps' shape.
import { best, bestMock } from '../fixtures/library-best.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const said = (page) => page.evaluate(() => window.__MOCK.bestSet || []);
export const libraryBestSmokes = [
  { name: 'Library: Best versions says what is on its way, and its sheet lists it', screen: 'tidy', mock: bestMock(best), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyBest :text("1 on the way")', { timeout: 5000 });
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyBest :text("Looking for 2")', { timeout: 5000 });
    await page.click('#tidyBest button');
    await page.waitForSelector('#bestSheet:not([hidden]) #bestComing', { timeout: 5000 });
    const open = await page.$$eval('#bestSheet .bestrow', (rs) => rs.map((r) => r.textContent));
    if (open.length !== 1 || !open[0].includes('Avatar')) throw new Error('what shows first: ' + JSON.stringify(open));
    await page.click('#bestLooking button');
    const why = await page.textContent('#bestLooking + ul');
    if (!/Season 3 · No copy yet.*Bee Movie.*A search site is resting.*Specials · Not on TorBox yet/.test(why)) throw new Error('why: ' + why);
    await page.click('#bestUnreleased button');
    const soon = await page.textContent('#bestUnreleased + ul');
    if (!/Harry Potter.*\d.*The Odyssey.*No date yet/.test(soon)) throw new Error('not out yet: ' + soon);
    await page.click('#bestDone button');
    const text = await page.textContent('#bestSheet .bestbody');
    for (const w of ['Specials', 'Season 3', '4K Remux', '1080p Web']) if (!text.includes(w)) throw new Error(`no ${w}: ${text}`);
    if (/2160p|Bluray|WEBDL/.test(text)) throw new Error('a quality in the apps’ own words: ' + text);
    await page.keyboard.press('Escape');
    await page.waitForSelector('#bestSheet', { state: 'hidden', timeout: 5000 });
    if ((await said(page)).length) throw new Error('looking changed something');
  } },
  { name: 'Library: Best versions says the drive is low, not that TorBox lacks it', screen: 'tidy',
    mock: bestMock({ ...best, status: { ...best.status, waiting: best.status.waiting.map((w) => (w.why === 'not-ready' ? { ...w, why: 'drive-low' } : w)) } }), run: async (page) => {
      await tidyTab(page, 'TV');
      await page.click('#tidyBest button', { timeout: 5000 });
      await page.click('#bestLooking button', { timeout: 5000 });
      const why = await page.textContent('#bestLooking + ul');
      if (!why.includes('Specials · No link, drive low') || why.includes('Not on TorBox yet')) throw new Error('why: ' + why);
    } },
  { name: 'Library: Best versions turns on from its sheet, and off again', screen: 'tidy', mock: bestMock({ ...best, on: false }), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyBest button:text-is("Turn on…")', { timeout: 5000 });
    if (await page.locator('#bestComing').count()) throw new Error('off, and it says something is on its way');
    if ((await said(page)).length) throw new Error('on before the yes');
    await page.click('#bestOn');
    await page.waitForSelector('#bestOff:not([disabled])', { timeout: 5000 });
    if (await page.locator('#bestOn').count()) throw new Error('Turn on is still there');
    await page.click('#bestOff');
    await page.waitForSelector('#bestOn:not([disabled])', { timeout: 5000 });
    if (JSON.stringify(await said(page)) !== '[true,false]') throw new Error(JSON.stringify(await said(page)));
  } },
  { name: 'Library: Best versions says why it could not turn on, and what it needs', screen: 'tidy', mock: { ...bestMock({ ...best, on: false }), bestFails: "Decypharr isn't running in the homelab" }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidyBest button', { timeout: 5000 });
    await page.click('#bestOn');
    await page.waitForSelector('#bestSheet .bad:has-text("Decypharr isn\'t running")', { timeout: 5000 });
    await page.waitForSelector('#bestOn:not([disabled])', { timeout: 5000 });
  } },
  { name: 'Library: Best versions without a TorBox key opens Settings at it', screen: 'tidy', mock: bestMock({ on: false, status: { key: false, waiting: [], done: [] } }), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyBest button', { timeout: 5000 });
    if (!await page.isDisabled('#bestOn')) throw new Error('it can be turned on without the key');
    await page.click('#bestSheet .bestkey button');
    await page.waitForSelector('#setting-TORBOX_API_KEY', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#bestSheet')) throw new Error('the sheet stayed over Settings');
  } },
  { name: 'Library: no Best versions without Decypharr', screen: 'tidy', mock: { best }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForTimeout(400);
    if (await page.locator('#tidyBest').count()) throw new Error('offered with no Decypharr running');
  } },
  { name: 'Library: Best versions looks now when asked', screen: 'tidy', mock: bestMock(best), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidyBest button', { timeout: 5000 });
    await page.waitForSelector('#bestSheet:not([hidden]) #bestComing', { timeout: 5000 });
    await page.click('#bestLooking button');
    await page.waitForSelector('#bestLooking + ul :text("Again")', { timeout: 5000 });
    await page.click('#bestAgain');
    await page.waitForSelector('#bestAgain', { state: 'detached', timeout: 5000 });
    const text = await page.textContent('#bestLooking + ul');
    if (!text.includes('Looking…') || text.includes('Again')) throw new Error(text);
    if (JSON.stringify(await said(page)) !== '["again"]') throw new Error(JSON.stringify(await said(page)));
  } },
  { name: 'Library: Best versions has no Look now while off', screen: 'tidy', mock: bestMock({ ...best, on: false }), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyBest button', { timeout: 5000 });
    await page.waitForSelector('#bestOn', { timeout: 5000 });
    if (await page.locator('#bestAgain').count()) throw new Error('offered while off');
  } },
  { name: 'The mirror: Best versions, as on the Mac', screen: 'tidy', mock: { ...bestMock(best), mirror: { host: 'Mac mini', os: 'darwin' } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyBest button', { timeout: 5000 });
    await page.waitForSelector('#bestSheet:not([hidden]) #bestComing', { timeout: 5000 });
  } },
  { name: 'The phone: Best versions fits, names whole', screen: 'tidy', phone: ['companion', 'can-change'], mock: bestMock(best), run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await tidyTab(page, 'Movies');
    await page.click('#tidyBest button', { timeout: 5000 });
    await page.waitForSelector('#bestSheet:not([hidden]) #bestComing', { timeout: 5000 });
    await page.click('#bestLooking button');
    await page.waitForSelector('#bestAgain', { timeout: 5000 });
    const wide = await page.evaluate(() => Math.max(document.documentElement.scrollWidth - innerWidth, ...[...document.querySelectorAll('#bestSheet .bestrow, #bestSheet .bestfoot')].map((n) => n.scrollWidth - n.clientWidth)));
    if (wide > 0) throw new Error(`it runs over by ${wide}`);
    const squeezed = await page.$$eval('#bestSheet .bestname', (ns) => ns.filter((n) => n.clientWidth < 130).map((n) => n.textContent));
    if (squeezed.length) throw new Error('names squeezed: ' + squeezed.join(', '));
    await page.click('#bestUnreleased button');
    const cut = await page.$$eval('#bestSheet .bestname strong', (els) => els.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
    if (cut.length) throw new Error('names cut: ' + cut);
  } },
];
