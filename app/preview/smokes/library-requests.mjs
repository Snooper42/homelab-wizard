// Library's smokes for Requests: asking, what was asked for, taking it back, and that a page opened again has it all.
import { hundreds, requestHits, usual } from '../fixtures/library-requests.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const calls = (page) => page.evaluate(() => JSON.stringify(window.__MOCK.requestCalls || []));
const find = async (page, q) => { await page.fill('#requests input[type=search]', q, { timeout: 5000 }); await page.waitForSelector('#reqFound li', { timeout: 5000 }); };
const same = (got, want, what) => { if (got !== want) throw new Error(`${what}: ${got}`); };
const heads = (page) => page.$$eval('#requests .reqpart > h2', (hs) => hs.map((h) => h.textContent).join(', '));

export const libraryRequestsSmokes = [
  { name: 'Requests: from Library’s front page, each in its part, with its few words', screen: 'tidy', mock: { requests: usual }, run: async (page) => {
    await page.click('#tidyRequests button:has-text("3 on the way")', { timeout: 5000 });
    await page.waitForSelector('#requests', { timeout: 5000 });
    same(await heads(page), 'On the way 3, Arrived 4, Waiting for a copy 5, Not out yet 2', 'the parts');
    const text = await page.textContent('#requests');
    for (const w of ['64%', 'Ready soon', 'Today', 'No copy yet', 'Not on TorBox yet', 'Looking', 'Needs approval', 'Trying again', 'No date yet']) if (!text.includes(w)) throw new Error(`no ${w}: ${text}`);
    // Nothing leads to a part that isn't there yet.
    if (/Add a list|Missing episodes|undefined|NaN|Invalid/.test(text)) throw new Error(text);
    if (await page.locator('#reqArrived li').count() !== 3) throw new Error('more than three arrived show');
    await page.click('#reqArrived button:text-is("Show all 4")');
    if (await page.locator('#reqArrived li').count() !== 4 || await page.locator('#reqArrived .linkbtn').count()) throw new Error('Show all');
    if (await page.locator('#tidy .tidytools').isVisible()) throw new Error('Tidy up now is over a page it isn’t about');
  } },
  { name: 'Requests: one asked for says so once it is taken, and Undo takes it back', screen: 'tidy', mock: { requests: { rows: [] }, requestHits }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#requests :text("Nothing requested yet")', { timeout: 5000 });
    await find(page, 'fargo');
    const text = await page.$$eval('#reqFound li', (ls) => ls.map((l) => l.textContent));
    if (!text[0].includes('In Library') || !text[1].includes('Request the rest') || !/Film.*Request$/.test(text[3])) throw new Error(JSON.stringify(text));
    await page.click('#reqFound li:nth-child(4) button');
    await page.waitForSelector('#reqFound li:nth-child(4) :text-is("Requested")', { timeout: 5000 });
    if (await page.locator('#reqFound li:nth-child(4) button:has-text("Request")').count()) throw new Error('it can be asked for twice');
    await page.click('#reqFound li:nth-child(4) button:text-is("Undo")');
    await page.waitForSelector('#reqFound li:nth-child(4) button:text-is("Request")', { timeout: 5000 });
    if (await page.locator('#reqFound :text-is("Undo")').count()) throw new Error('Undo is still there');
    same(await calls(page), '[["ask","movies",9004],["remove","movies",9004]]', 'what was sent');
    await page.click('#requests [aria-label="Clear"]');
    await page.waitForSelector('#requests :text("Nothing requested yet")', { timeout: 5000 });
  } },
  { name: 'Requests: one the homelab didn’t take never says Requested', screen: 'tidy', mock: { requests: { rows: [] }, requestHits, requestFails: 'The disk is full' }, run: async (page) => {
    await tidyTab(page, 'requests');
    await find(page, 'fargo');
    await page.click('#reqFound li:nth-child(4) button');
    await page.waitForSelector('#reqFound li:nth-child(4) [role=alert]:has-text("The disk is full")', { timeout: 5000 });
    if (await page.locator('#reqFound :text-is("Requested")').count()) throw new Error('it says Requested');
    if (await page.locator('#reqFound li:nth-child(4) button:text-is("Request")').count() !== 1) throw new Error('it can’t be tried again');
  } },
  { name: 'Requests: asked, the page closed at once, and opened again: it is there, once', screen: 'tidy', mock: { requests: { rows: [] }, requestHits, requestDisk: true }, served: true, run: async (page) => {
    await page.evaluate(() => localStorage.removeItem('mock.requests'));
    await tidyTab(page, 'requests');
    await find(page, 'fargo');
    await page.click('#reqFound li:nth-child(4) button');
    await page.reload(); // before it says anything
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqLooking li:has-text("Fargo Express")', { timeout: 8000 });
    if (await page.locator('#requests li').count() !== 1) throw new Error('it is there more than once');
    await page.evaluate(() => localStorage.removeItem('mock.requests'));
  } },
  { name: 'Requests: a request from another device shows by itself, and nothing is asked while hidden', screen: 'tidy', mock: { requests: { rows: [] } }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#requests :text("Nothing requested yet")', { timeout: 5000 });
    await page.evaluate((rows) => { window.__MOCK.requests = { rows }; }, usual.rows.slice(0, 1));
    await page.waitForSelector('#reqComing li:has-text("The Truman Show")', { timeout: 6000 });
    const reads = () => page.evaluate(() => window.__MOCK.requestReads.length);
    await page.evaluate(() => { Object.defineProperty(document, 'hidden', { value: true, configurable: true }); });
    const before = await reads();
    await page.waitForTimeout(4500);
    if (await reads() !== before) throw new Error('asked while hidden');
    await page.evaluate(() => { Object.defineProperty(document, 'hidden', { value: false, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); });
    if (await reads() !== before + 1) throw new Error('not asked at once on coming back');
    if (!await page.evaluate(() => window.__MOCK.requestReads.at(-1))) throw new Error('everything is read again');
  } },
  { name: 'Requests: a row opens in place, Look now and Remove request', screen: 'tidy', mock: { requests: usual }, run: async (page) => {
    await tidyTab(page, 'requests');
    const row = '#reqLooking li:has-text("Lost Highway")';
    await page.click(`${row} > button`, { timeout: 5000 });
    await page.waitForSelector(`${row} .reqmore :text("Requested")`, { timeout: 5000 });
    await page.click(`${row} button:text-is("Look now")`);
    await page.waitForSelector(`${row} .boxend:has-text("Looking")`, { timeout: 5000 });
    if (!await page.isDisabled(`${row} button:text-is("Look now")`)) throw new Error('it can be pressed over and over');
    await page.click(`${row} button:text-is("Remove request")`);
    await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
    // One that arrived is in the library: there is nothing to take back.
    await page.click('#reqArrived li:first-child > button');
    if (await page.locator('#reqArrived .reqmore button').count()) throw new Error('something can be done to one that arrived');
    // Nor is one on its way offered to be removed: it would turn up unexplained.
    await page.click('#reqComing li:first-child > button');
    await page.waitForSelector('#reqComing .reqmore', { timeout: 5000 });
    if (await page.locator('#reqComing .reqmore button').count()) throw new Error('one on its way can be removed');
  } },
  { name: 'Requests: with Seerr stopped, what was asked for stays, and Start is what’s left', screen: 'tidy', mock: { requests: { ...usual, trouble: 'stopped' } }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqTrouble:has-text("Seerr is stopped") button:text-is("Start")', { timeout: 5000 });
    if (await page.locator('#requests input[type=search]').count()) throw new Error('a search that can’t answer');
    if (!await page.locator('#reqLooking li').count()) throw new Error('what was asked for is gone');
  } },
  { name: 'Requests: hundreds of them draw a few rows and fetch only the pictures in sight', screen: 'tidy', mock: { requests: hundreds }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqLooking button:text-is("Show all 405")', { timeout: 5000 });
    if (await page.locator('#requests li').count() > 20) throw new Error('too many rows are drawn');
    await page.click('#reqLooking button:text-is("Show all 405")');
    await page.waitForFunction(() => document.querySelectorAll('#reqLooking li').length === 405, null, { timeout: 5000 });
    await page.waitForTimeout(300);
    const got = await page.evaluate(() => window.__MOCK.requestPosters.length);
    if (got > 60) throw new Error(`${got} pictures were fetched`);
  } },
];
