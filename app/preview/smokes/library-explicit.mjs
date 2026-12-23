// Library's smokes for Music's clean albums (homelab media music explicit): looked for, asked about, swapped, undone.
import { clean, explicitTidy } from '../fixtures/library-explicit.mjs';
import { tidy, tidyAt } from '../fixtures/library.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const runs = (page) => page.evaluate(() => JSON.stringify(window.__MOCK.tidyRuns || []));
const ran = (page) => page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
const swapped = { at: tidyAt(0.1), kind: 'music', text: 'Clean albums swapped', sub: '2 albums explicit now', action: 'explicit', undo: 'music-explicit-7' };

export const libraryExplicitSmokes = [
  { name: 'Library: Music looks for clean albums, and only looks', screen: 'tidy', mock: { tidy: explicitTidy() }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidyTodo li:has-text("Clean albums") button:text-is("Check")', { timeout: 5000 });
    await ran(page);
    if (await runs(page) !== '[["music","explicit",[],false]]') throw new Error(await runs(page));
  } },
  { name: 'Library: Swap lists the clean albums first, and swaps them after a yes', screen: 'tidy', mock: { tidy: explicitTidy(clean) }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidyTodo li:has-text("4 clean albums") button:text-is("Swap…")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Swap 4 clean albums?")', { timeout: 5000 });
    const text = await page.textContent('#tidySheet .tidyplangroups');
    for (const w of ['SOUR', 'Olivia Rodrigo', 'Tried before', 'Nobody shares a whole one now']) if (!text.includes(w)) throw new Error(`no ${w}: ${text}`);
    if (await runs(page) !== '[]') throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Swap 4")');
    await ran(page);
    if (await runs(page) !== '[["music","explicit",["--apply"],true]]') throw new Error(await runs(page));
  } },
  { name: 'Library: no clean albums says so, and offers no Swap', screen: 'tidy', mock: { tidy: explicitTidy([]) }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li:has-text("No clean albums") button:text-is("Check again")', { timeout: 5000 });
    if (await page.locator('#tidy button:text-is("Swap…")').count()) throw new Error('Swap with nothing to swap');
  } },
  { name: 'Library: Undo puts the clean albums back after a yes', screen: 'tidy', mock: { tidy: explicitTidy([], [swapped]) }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidy .tidydone li:has-text("Clean albums swapped") button:text-is("Undo")', { timeout: 5000 });
    if (await runs(page) !== '[]') throw new Error('it ran before the yes');
    await page.click('#tidySheet:not([hidden]) button:text-is("Put it back"), #tidySheet:not([hidden]) button:text-is("Put them back")', { timeout: 5000 });
    await ran(page);
    if (await runs(page) !== '[["trash","restore",["music-explicit-7"],true]]') throw new Error(await runs(page));
  } },
  { name: 'Library: nothing about clean albums without Soulseek', screen: 'tidy', mock: { tidy }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    if (await page.locator('#tidyTodo li:has-text("lean albums")').count()) throw new Error('offered without slskd');
  } },
  // The web page learns from the computer which jobs are only its own: it may look, never swap.
  { name: 'The mirror: clean albums are looked for from anywhere, and swapped only on the Mac', screen: 'tidy', mock: { tidy: explicitTidy(clean), hostOnlyJobs: ['music explicit'], mirror: { host: 'Mac mini', os: 'darwin' } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidyTodo li:has-text("4 clean albums") button:text-is("Swap…")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet:not([hidden]) :text("Only on the Mac")', { timeout: 5000 });
    if (await page.locator('#tidySheet button:text-is("Swap 4")').count()) throw new Error('Swap away from the Mac');
  } },
];
