// Library's smokes for Free up space (homelab links space): TV's row, its shows to tick, how far it is, and the recycle bin.
import { best, bestMock, space, spaceDone, spaceRunning, withSpace } from '../fixtures/library-best.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { settingsPage, webSettingsPage } from '../fixtures/steps.mjs';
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
  // The same two rows where space is looked for: Settings › Storage, under the drive they're on.
  { name: 'Settings › Storage: TV on the drive is freed from its row, in the sheet Library has', screen: 'settings', mock: mock(space), run: async (page) => {
    await settingsPage(page, 'Storage');
    const row = page.locator('#storageDisks .disk', { hasText: 'Hobbies' }).locator('.heldlist li', { hasText: 'TV on your drive' });
    await row.waitFor({ timeout: 5000 });
    if (!/54\.?1? GB · 3 shows/.test(await row.textContent())) throw new Error(await row.textContent());
    if (await page.locator('#storageDisks li:has-text("TV on your drive")').count() !== 1) throw new Error('it is under another disk too');
    await gone(page, '#storageDisks li:has-text("recycle bin")'); // an empty one
    await row.locator('button').click();
    await page.click('#tidySheet .tidypicks li:has-text("Robot Chicken") input', { timeout: 5000 });
    await assertCleanLayout(page);
    if (await said(page) !== '[]') throw new Error('it began before the yes');
    await page.click('#tidySheet button:text-is("Swap 2")');
    await row.waitFor({ state: 'detached', timeout: 5000 });
    if (await said(page) !== '[["FreeUpSpace",[3,9]]]') throw new Error(await said(page));
    // Library's own opens over Library again.
    await page.evaluate(() => { window.__MOCK.spaceSet = []; });
    await page.click('nav button[data-screen="tidy"]');
    await tidyTab(page, 'TV');
    await page.click('#tidySpace button:text-is("Stop")', { timeout: 5000 });
    await page.click('#tidyTodo li:has-text("TV on your drive") button:text-is("Free up…")', { timeout: 5000 });
    await page.waitForSelector('#tidy #tidySheet:not([hidden])', { timeout: 5000 });
  } },
  { name: 'Settings › Storage: the recycle bin is emptied on a second click, and Downloads is measured again', screen: 'settings', mock: mock(spaceDone), run: async (page) => {
    await settingsPage(page, 'Storage');
    const row = page.locator('#storageDisks .heldlist li', { hasText: 'Sonarr’s recycle bin' });
    await row.waitFor({ timeout: 5000 });
    if (!(await row.textContent()).includes('51 GB · empties itself after 7 days')) throw new Error(await row.textContent());
    await page.evaluate(() => { const f = window.go.main.App.MeasureStorage; window.__measured = 0; window.go.main.App.MeasureStorage = (...a) => { window.__measured++; return f(...a); }; });
    await row.locator('button').click();
    const sheet = await page.textContent('#tidySheet');
    if (!/deleted for good/.test(sheet) || !/shows stay as they are/.test(sheet)) throw new Error(sheet);
    await page.click('#tidySheet button:text-is("Empty it")');
    if (await said(page) !== '[]') throw new Error('emptied on the first click');
    await page.click('#tidySheet button[aria-label^="Click again"]');
    await row.waitFor({ state: 'detached', timeout: 5000 });
    if (await said(page) !== '[["EmptyRecycleBin"]]') throw new Error(await said(page));
    await page.waitForFunction(() => window.__measured === 1, null, { timeout: 5000 });
  } },
  ...[['shared with Radarr', { shared: 'Radarr' }], ['Lidarr isn’t answering', { unasked: 'Lidarr' }]].map(([w, b]) => ({ name: `Settings › Storage: a recycle bin ${w} has no Empty`, screen: 'settings', mock: mock({ ...spaceDone, bin: { ...spaceDone.bin, ...b } }), run: async (page) => {
    await settingsPage(page, 'Storage');
    const row = page.locator('#storageDisks .heldlist li', { hasText: 'Sonarr’s recycle bin' });
    await row.waitFor({ timeout: 5000 });
    if (!(await row.textContent()).includes(w) || await row.locator('button').count()) throw new Error(await row.innerHTML());
  } })),
  { name: 'Settings › Storage: under 100 MB, neither the recycle bin nor TV on the drive has a row', screen: 'settings', mock: mock({ ...space, shows: [{ id: 9, name: 'Even Stevens', episodes: 1, size: 99_000_000 }], size: 99_000_000, bin: { ...spaceDone.bin, size: 99_000_000 } }), run: async (page) => {
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#storageDisks .heldlist', { timeout: 5000 });
    await page.waitForTimeout(500);
    await gone(page, '#storageDisks li:has-text("recycle bin")');
    await gone(page, '#storageDisks li:has-text("TV on your drive")');
  } },
  { name: 'Settings › Storage on the web page: no row to free TV or empty Sonarr’s recycle bin', screen: 'settings', phone: ['companion', 'can-change'], mock: mock({ ...space, bin: spaceDone.bin }), run: async (page) => {
    await webSettingsPage(page, 'Storage');
    await page.waitForSelector('#storageDisks .heldlist', { timeout: 5000 });
    await page.waitForTimeout(500);
    await gone(page, '#storageDisks li:has-text("recycle bin")');
    await gone(page, '#storageDisks li:has-text("TV on your drive")');
  } },
];
