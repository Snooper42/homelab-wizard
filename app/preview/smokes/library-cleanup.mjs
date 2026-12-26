// Library's smokes for Music cleanup (homelab media music cleanup): one look, what each part asks, and what it runs.
import { cleanupTidy, found, none } from '../fixtures/library-cleanup.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const runs = (page) => page.evaluate(() => JSON.stringify(window.__MOCK.tidyRuns || []));
const ran = (page) => page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
const open = async (page, row, button) => {
  await tidyTab(page, 'Music');
  await page.click(`#tidyTodo li:has-text("${row}") button:text-is("${button}")`, { timeout: 5000 });
};
const is = async (page, want) => { await ran(page); const got = await runs(page); if (got !== JSON.stringify([want])) throw new Error(got); };

export const libraryCleanupSmokes = [
  { name: 'Library: Music cleanup looks first, and only looks', screen: 'tidy', mock: { tidy: cleanupTidy() }, run: async (page) => {
    await open(page, 'Music cleanup', 'Check');
    await is(page, ['music', 'cleanup', [], false]);
  } },
  { name: 'Library: copies are listed, and only the ticked ones go', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '2 copies of the same music', 'Remove…');
    await page.waitForSelector('#tidySheet:not([hidden]) :text("FLAC kept, MP3 128 goes")', { timeout: 5000 });
    await page.uncheck('#tidySheet li:has-text("One More Time") input');
    if (await runs(page) !== '[]') throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Remove 1")', { timeout: 5000 });
    await is(page, ['music', 'cleanup', ['twice', 'a00000000001', '--apply'], true]);
  } },
  { name: 'Library: with nothing ticked there is nothing to remove', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '2 copies of the same music', 'Remove…');
    for (const g of ['Albums', 'Songs']) await page.uncheck(`#tidySheet h3:has-text("${g}") input`, { timeout: 5000 });
    if (!await page.isDisabled('#tidySheet button:text-is("Remove 0")')) throw new Error('Remove with nothing ticked');
  } },
  { name: 'Library: an artist takes the name picked', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '2 artists under several names', 'Rename…');
    await page.selectOption('#tidySheet li:has-text("Jay-Z") select', 'JAY Z', { timeout: 5000 });
    await page.click('#tidySheet button:text-is("Rename 2")');
    await is(page, ['music', 'cleanup', ['artists', 'b00000000001=JAY Z', 'b00000000002=Beyoncé', '--apply'], true]);
  } },
  { name: 'Library: album names lose what is about the copy, only the ticked ones', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '3 album names to tidy', 'Rename…');
    await page.waitForSelector('#tidySheet:not([hidden]) li:has-text("Views · Drake"):has-text("Now Views (explicit)")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet li:has-text("Maid of Honour · Drake"):has-text("Now Maid of Honour (clean)")', { timeout: 5000 });
    await page.uncheck('#tidySheet li:has-text("39/Smooth") input');
    await page.uncheck('#tidySheet li:has-text("Maid of Honour") input');
    await page.click('#tidySheet button:text-is("Rename 1")', { timeout: 5000 });
    await is(page, ['music', 'cleanup', ['albums', 'e00000000001', '--apply'], true]);
  } },
  { name: 'Library: songs a site signed are named, only the ticked ones', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '2 songs to name', 'Name…');
    await page.waitForSelector('#tidySheet:not([hidden]) li:has-text("Blinding Lights · The Weeknd · After Hours"):has-text("[mp3xa.fm]")', { timeout: 5000 });
    await page.uncheck('#tidySheet li:has-text("Waterloo") input');
    await page.click('#tidySheet button:text-is("Name 1")', { timeout: 5000 });
    await is(page, ['music', 'cleanup', ['names', 'f00000000001', '--apply'], true]);
  } },
  { name: 'Library: songs nobody can name are only shown', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '1 song without a name', 'Show');
    const text = await page.textContent('#tidySheet .tidyplangroups', { timeout: 5000 });
    if (!text.includes('track 7.mp3')) throw new Error(`not listed: ${text}`);
    if ((await page.locator('#tidySheet .actions button').allTextContents()).join() !== 'Close') throw new Error('more than Close');
  } },
  { name: 'Library: a look from before album names were looked for offers to check them', screen: 'tidy', mock: { tidy: cleanupTidy({ ...none, albums: undefined }) }, run: async (page) => {
    await open(page, 'Album names', 'Check');
    await is(page, ['music', 'cleanup', [], false]);
    if (await page.locator('#tidyTodo li:has-text("Nothing to clean up"), #tidyTodo li:has-text("names to tidy")').count()) throw new Error('it said there was nothing, or something, without looking');
  } },
  { name: 'Library: albums missing songs are only shown', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '2 albums missing songs', 'Show');
    const text = await page.textContent('#tidySheet .tidyplangroups', { timeout: 5000 });
    for (const w of ['OK Computer', '11 of 12', '7. Fitter Happier', 'Song 1-4']) if (!text.includes(w)) throw new Error(`no ${w}: ${text}`);
    if ((await page.locator('#tidySheet .actions button').allTextContents()).join() !== 'Close') throw new Error('more than Close');
  } },
  { name: 'Library: what is out of place is tidied after a yes', screen: 'tidy', mock: { tidy: cleanupTidy(found) }, run: async (page) => {
    await open(page, '3 things out of place', 'Tidy…');
    await page.click('#tidySheet button:text-is("Tidy 3")', { timeout: 5000 });
    await is(page, ['music', 'cleanup', ['loose', 'd00000000001', 'd00000000002', 'd00000000003', '--apply'], true]);
  } },
  { name: 'Library: nothing to clean up says so', screen: 'tidy', mock: { tidy: cleanupTidy(none) }, run: async (page) => {
    await open(page, 'Nothing to clean up', 'Check again');
    await is(page, ['music', 'cleanup', [], false]);
    if (await page.locator('#tidyTodo li:has-text("missing songs"), #tidyTodo li:has-text("out of place"), #tidyTodo li:has-text("lbum names")').count()) throw new Error('a row with nothing in it');
  } },
  { name: 'The mirror: Music cleanup lists what it found, and changes it only on the Mac', screen: 'tidy', mock: { tidy: cleanupTidy(found), hostOnlyJobs: ['music cleanup'], mirror: { host: 'Mac mini', os: 'darwin' } }, run: async (page) => {
    await open(page, '2 copies of the same music', 'Remove…');
    await page.waitForSelector('#tidySheet:not([hidden]) :text("Only on the Mac")', { timeout: 5000 });
    if (await page.locator('#tidySheet input, #tidySheet .primary').count()) throw new Error('something to press away from the Mac');
  } },
];
