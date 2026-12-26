// The steps a smoke takes in Library.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
// Tidy Up's sections are its menu in the sidebar on the computer (redesign-loop R9); Inbox is Overview there.
const tidyKeys = { Inbox: 'overview', Overview: 'overview', Music: 'music', Movies: 'movies', TV: 'tv', Books: 'books', Audiobooks: 'audiobooks', Comics: 'comics', Games: 'games', Podcasts: 'podcasts' };
const tidyItem = (label) => `#tidyMenu .tidymenuitem[data-tab="${tidyKeys[label] || label}"]`;
async function tidyTab(page, label) {
  // On a phone-wide web page the sections are one dropdown atop Library (the sidebar's menu has no room).
  if (await page.evaluate(() => !!document.querySelector('#tidy .tidytabs')?.checkVisibility())) {
    await page.click('#tidy .tidytabs .sidedropbtn', { timeout: 5000 });
    await page.click(`#tidy .tidytabs [data-key="${tidyKeys[label] || label}"]`, { timeout: 5000 });
  } else await page.click(tidyItem(label), { timeout: 5000 });
}
/** History, behind the clock on Library's front page: what was done, with its Undo. */
async function tidyHistory(page) {
  await page.click('#tidy .tidypastbtn', { timeout: 5000 });
  await page.waitForSelector('#tidy h1:text-is("History")', { timeout: 3000 });
}
/** A picture of Movies with its Shrinking card in this state and theme, for the pull request (SMOKE_SHOTS=folder). */
async function shrinkShot(page, state) {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  const theme = await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
  await page.mouse.move(0, 0);
  await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `shrinking-${state}-${theme}.png`) });
}

export { shrinkShot, tidyHistory, tidyItem, tidyKeys, tidyTab };
