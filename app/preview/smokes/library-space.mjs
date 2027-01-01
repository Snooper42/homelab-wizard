// Library's smokes for Free up space (homelab links space): TV's row, its shows to tick, how far it is, and the recycle bin.
import { best, bestMock, space, spaceDone, spaceRunning, withSpace } from '../fixtures/library-best.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const said = (page) => page.evaluate(() => JSON.stringify(window.__MOCK.spaceSet || []));
const mock = (s, more) => ({ folded: false, ...withSpace(s), ...more });
const gone = async (page, sel) => { if (await page.locator(sel).count()) throw new Error(sel + ' is there'); };
export const librarySpaceSmokes = [
  { name: 'Library: Free up space swaps only the shows left ticked, once told', screen: 'tidy', mock: mock(space), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidyTodo li:has-text("TV on your drive") button:text-is("Free up…")', { timeout: 5000 });
    const rows = await page.$$eval('#tidySheet .tidypicks li input', (xs) => xs.map((x) => x.checked));
    if (rows.length !== 3 || rows.includes(false)) throw new Error('ticks: ' + rows);
    await page.click('#tidySheet .tidypicks li:has-text("Robot Chicken") input');
    if (await said(page) !== '[]') throw new Error('it began before the yes');
    await page.click('#tidySheet button:text-is("Swap 2")');
    await page.waitForSelector('#tidySpace :text("0 of 48 episodes")', { timeout: 5000 });
    if (await said(page) !== '[["FreeUpSpace",[3,9]]]') throw new Error(await said(page));
    await gone(page, '#tidyTodo li:has-text("TV on your drive")');
    await page.click('#tidySpace button:text-is("Stop")');
    await page.waitForSelector('#tidySpace', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('#tidyTodo li:has-text("TV on your drive")', { timeout: 5000 });
  } },
  { name: 'Library: Free up space is on TV alone, not Movies or the front page', screen: 'tidy', mock: mock(space), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyTodo li:has-text("TV on your drive")', { timeout: 5000 });
    for (const t of ['Movies', 'Overview']) { await tidyTab(page, t); await gone(page, '#tidy :text("TV on your drive")'); }
  } },
  { name: 'Library: the recycle bin is emptied only on a second click', screen: 'tidy', mock: mock(spaceDone), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyTodo li:has-text("46 episodes swapped, 2 stayed")', { timeout: 5000 });
    await gone(page, '#tidySpace');
    await page.click('#tidyTodo li:has-text("recycle bin") button:text-is("Empty…")');
    await page.click('#tidySheet button:text-is("Empty it")');
    if (await said(page) !== '[]') throw new Error('emptied on the first click');
    await page.click('#tidySheet button[aria-label^="Click again"]');
    await page.waitForSelector('#tidyTodo li:has-text("recycle bin")', { state: 'detached', timeout: 5000 });
    if (await said(page) !== '[["EmptyRecycleBin"]]') throw new Error(await said(page));
  } },
  ...[['shared', { shared: 'Radarr' }], ['not known to be Sonarr’s alone', { unasked: 'Lidarr' }]].map(([w, b]) => ({ name: `Library: a recycle bin ${w} has no Empty`, screen: 'tidy', mock: mock({ ...spaceDone, bin: { ...spaceDone.bin, ...b } }), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyTodo li:has-text("recycle bin")', { timeout: 5000 });
    await gone(page, '#tidyTodo button:text-is("Empty…")');
  } })),
  { name: 'Library: Free up space says what holds it, and why it could not begin', screen: 'tidy', mock: mock({ ...spaceRunning, why: 'no-bin' }), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidySpace .warn:has-text("Sonarr has no recycle bin")', { timeout: 5000 });
  } },
  { name: 'Library: no Free up space before the drive was read, nor with Best versions off', screen: 'tidy', mock: { folded: false, ...bestMock({ ...best, on: false, status: { ...best.status, space } }) }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyBest', { timeout: 5000 });
    await gone(page, '#tidy :text("TV on your drive")');
    await page.evaluate((b) => { window.__MOCK.best = b; }, best);
    await gone(page, '#tidySpace');
  } },
  { name: 'The mirror: Free up space is seen, and only the Mac starts, stops or empties it', screen: 'tidy', mock: mock(space, { mirror: { host: 'Mac mini', os: 'darwin' } }), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyTodo li:has-text("TV on your drive")', { timeout: 5000 });
    await gone(page, '#tidyTodo button:text-is("Free up…")');
    await page.waitForSelector('#tidyTodo :text("Only on the Mac")', { timeout: 5000 });
  } },
  { name: 'The mirror: Free up space under way has no Stop', screen: 'tidy', mock: mock(spaceRunning, { mirror: { host: 'Mac mini', os: 'darwin' } }), run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidySpace :text("14 of 48 episodes")', { timeout: 5000 });
    await gone(page, '#tidySpace button');
  } },
];
