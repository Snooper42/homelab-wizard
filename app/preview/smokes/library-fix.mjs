// Library's smokes for Fix all (homelab media fix): one card, one press, how far it is, and Undo, on every device.
import { fixDone, fixFound, fixMock, fixTidy, fixTidyNow, fixUnlooked, keepCopy, openFix, startFix } from '../fixtures/library-fix.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const runs = (page) => page.evaluate(() => (window.__MOCK.tidyRuns || []).map((r) => [r[0], r[1], ...r[2]].join(' ')).join('; '));
const ran = async (page, want) => {
  await page.waitForFunction((n) => (window.__MOCK.tidyRuns || []).length >= n, want.split('; ').length, { timeout: 5000 });
  if (await runs(page) !== want) throw new Error(`ran ${await runs(page)}, not ${want}`);
};
const card = (page, words) => page.waitForSelector(`#tidyFix:has-text("${words}")`, { timeout: 5000 });
const gone = async (page, sel, why) => { if (await page.locator(sel).count()) throw new Error(why); };

export const libraryFixSmokes = [
  { name: 'Library: Fix all looks first, and only looks', screen: 'tidy', mock: fixMock(fixUnlooked), run: async (page) => {
    await page.click('#tidyFix button:text-is("Check")', { timeout: 5000 });
    await card(page, '180 things to tidy');
    await ran(page, 'fix look');
    await gone(page, '#tidyFix button:text-is("Check")', 'Check is still there');
  } },
  { name: 'Library: Fix all lists what it found, and runs on one press', screen: 'tidy', mock: fixMock(fixFound), run: async (page) => {
    // What it covers isn't asked for again under Needs you.
    await gone(page, '#tidyNeeds li:has-text("album names to tidy")', 'album names are asked for twice');
    await openFix(page);
    if (await page.locator('#fixSheet .fixrow').count() !== 10) throw new Error('not every part is listed');
    if (await runs(page)) throw new Error('it ran before the press');
    await page.click('#fixAll');
    await page.waitForSelector('#fixSheet #fixNeeds', { timeout: 5000 });
    await ran(page, 'fix all');
    await gone(page, '#fixAll', 'Fix all is still there with nothing left to fix');
    await page.click('#fixSheet button:text-is("Done")');
    await card(page, '2 couldn’t be fixed');
    await gone(page, '#tidyFix:has-text("Library is tidy")', 'it reads as tidy with two left');
  } },
  { name: 'Library: Fix all shows how far it is, carries on when hidden, and stops', screen: 'tidy', mock: { ...fixMock(fixFound), tidyHold: true, tidyStopThrows: true }, run: async (page) => {
    await startFix(page);
    const at = Number(await page.getAttribute('#fixSheet [role=progressbar]', 'aria-valuenow'));
    if (at !== 18) throw new Error(`the bar is at ${at}`); // 3 + 12 + 19 of 180
    await page.click('#fixSheet button:text-is("Hide")');
    await card(page, 'Tidying up');
    await gone(page, '#tidyJob', 'a second card says the same');
    // Another job isn't started beside it: the sheet says what is running.
    await page.click('#tidy button:text-is("Tidy up now")');
    await page.waitForSelector('#fixSheet:not([hidden])', { timeout: 5000 });
    await page.click('#fixSheet button:text-is("Stop")');
    await page.waitForSelector('#fixSheet button:text-is("Stop")', { state: 'detached', timeout: 5000 });
    await gone(page, '#fixSheet [role=alert]', 'stopping it reads as a failure');
    await ran(page, 'fix all');
  } },
  { name: 'Library: Fix all is a line on the other sections while it runs', screen: 'tidy', mock: { ...fixMock(fixFound), tidyHold: true }, run: async (page) => {
    await startFix(page);
    await page.click('#fixSheet button:text-is("Hide")');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy :text("Tidying up")', { timeout: 5000 });
  } },
  { name: 'Library: Undo puts back one part, or all of it', screen: 'tidy', mock: fixMock(fixDone), run: async (page) => {
    await openFix(page);
    await gone(page, '#fixSheet li:has-text("Book details") button:text-is("Undo")', 'Undo for what was never changed');
    await page.click('#fixSheet button[aria-label="Undo Album names"]');
    await page.waitForSelector('#fixUndoAll:not([disabled])', { timeout: 5000 });
    await page.click('#fixUndoAll');
    await ran(page, 'fix undo albums; fix undo');
  } },
  { name: 'Library: what Fix all could not fix is apart, with why, and is copied or tried again', screen: 'tidy', mock: fixMock(fixDone, fixTidyNow), run: async (page) => {
    await openFix(page);
    await gone(page, '#fixFound', 'what is stuck is listed as found again');
    await page.waitForSelector('#fixSheet li:has-text("the.bear.s01e03.720p.mkv") :text-is("Another file has that name")', { timeout: 5000 });
    await keepCopy(page);
    await page.click('#fixSheet button:text-is("Copy for help")');
    await page.waitForSelector('#fixSheet button:text-is("Copied")', { timeout: 5000 });
    const text = await page.evaluate(() => window.__copied);
    if (!text.includes('Episode names: south.park.s26e05.mkv: Fixed, but it came back')) throw new Error(`copied ${text}`);
    await page.click('#fixAgain');
    await ran(page, 'fix all');
    await gone(page, '#fixNot', 'what was fixed since is still listed');
    await page.click('#fixSheet button:text-is("Done")');
    await card(page, 'Library is tidy');
  } },
  { name: 'Library: Fix all hands over what only you can say', screen: 'tidy', mock: fixMock(fixDone), run: async (page) => {
    await openFix(page);
    await page.click('#fixSheet button:text-is("Choose…")');
    await page.waitForSelector('#tidySheet:not([hidden]) li:has-text("Jay-Z") select', { timeout: 5000 });
    if (await page.isVisible('#fixSheet')) throw new Error('its sheet stayed over the names');
  } },
  { name: 'Library: Fix all says why it could not run', screen: 'tidy', mock: { ...fixMock(fixFound, fixFound), tidyFails: { 'fix all': 'the drive is not plugged in' } }, run: async (page) => {
    await openFix(page);
    await page.click('#fixAll');
    await page.waitForSelector('#fixSheet [role=alert]:has-text("not plugged in")', { timeout: 5000 });
    await page.waitForSelector('#fixAll:not([disabled])', { timeout: 5000 });
  } },
  { name: 'Library: Fix all started on another device is followed, not started again', screen: 'tidy', mock: { tidy: fixTidy({ ...fixFound, now: 'albums' }) }, run: async (page) => {
    await card(page, 'Tidying up');
    await page.click('#tidyFix button:text-is("Show…")');
    await page.waitForSelector('#fixSheet:not([hidden]) :text("Under way")', { timeout: 5000 });
    await gone(page, '#fixAll', 'Fix all is offered while another runs');
    await page.evaluate((t) => { window.__MOCK.tidy = t; }, fixTidy(fixTidyNow));
    await page.waitForSelector('#fixSheet button:text-is("Done")', { timeout: 9000 });
  } },
  { name: 'The web page: Fix all and Undo work from a phone allowed to make changes', screen: 'tidy', phone: ['companion', 'can-change'], mock: fixMock(fixFound), run: async (page) => {
    await openFix(page);
    await page.click('#fixAll');
    await page.waitForSelector('#fixUndoAll:not([disabled])', { timeout: 5000 });
    await page.click('#fixUndoAll');
    await ran(page, 'fix all; fix undo');
  } },
];
