// Library's smokes for Requests: asking, what was asked for, taking it back, and that a page opened again has it all.
import { runningToo } from '../fixtures/home.mjs';
import { best, bestMock } from '../fixtures/library-best.mjs';
import { ahead, bestOff, gaps, hundreds, nameless, requestHits, requestTop, running, usual } from '../fixtures/library-requests.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

const on = bestMock(best).status;
const decypharrStopped = { ...on, apps: on.apps.map((a) => (a.id === 'decypharr' ? { ...a, state: 'stopped', health: '' } : a)) };
const calls = (page) => page.evaluate(() => JSON.stringify(window.__MOCK.requestCalls || []));
const find = async (page, q) => { await page.fill('#requests input[type=search]', q, { timeout: 5000 }); await page.waitForSelector('#reqFound li', { timeout: 5000 }); };
const same = (got, want, what) => { if (got !== want) throw new Error(`${what}: ${got}`); };
const heads = (page) => page.$$eval('#requests .reqpart > h2', (hs) => hs.map((h) => h.textContent).join(', '));

export const libraryRequestsSmokes = [
  { name: 'Requests: from Library’s front page, each in its part, with its few words', screen: 'tidy', mock: { ...bestMock(best), requests: usual }, run: async (page) => {
    await page.click('#tidyRequests button:has-text("3 on the way")', { timeout: 5000 });
    await page.waitForSelector('#requests', { timeout: 5000 });
    same(await heads(page), 'On the way 3, Arrived 4, Waiting for a copy 5, Not out yet 2', 'the parts');
    const text = await page.textContent('#requests');
    for (const w of ['64%', 'Ready soon', 'Today', 'No copy yet', 'Not on TorBox yet', 'Looking', 'Needs approval', 'Trying again', 'No date yet']) if (!text.includes(w)) throw new Error(`no ${w}: ${text}`);
    if (/Missing episodes|Coming up|undefined|NaN|Invalid/.test(text)) throw new Error(text);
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
  { name: 'Requests: a name still looked up is a grey bar, never "A film", and nothing moves when it comes', screen: 'tidy', mock: { requests: nameless }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#requests [aria-label="Loading"]', { timeout: 5000 });
    const text = await page.textContent('#requests');
    if (/A film|A show(?!\w)|undefined/.test(text.replace('A New Show', ''))) throw new Error(text);
    if (await page.locator('#requests :text-is("Unknown film")').count() !== 1) throw new Error('the one with no name isn’t called unknown');
    const places = () => page.$$eval('#requests li', (ls) => ls.map((l) => { const b = l.getBoundingClientRect(); return [Math.round(b.top), Math.round(b.height)]; }));
    const before = JSON.stringify(await places());
    await page.evaluate((rows) => { window.__MOCK.requests = { rows }; }, usual.rows);
    await page.waitForSelector('#requests li:has-text("The Truman Show")', { timeout: 6000 });
    if (await page.locator('#requests .reqname, #requests :text-is("Unknown film")').count()) throw new Error('a bar is still there');
    same(JSON.stringify(await places()), before, `rows moved from ${before} to`);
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
  { name: 'Requests: what is coming up, by day, with nothing to press but the rest', screen: 'tidy', mock: { ...bestMock(best), requests: ahead }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqUpcoming', { timeout: 5000 });
    same(await heads(page), 'On the way 3, Arrived 4, Waiting for a copy 3, Coming up 9, Not out yet 2', 'the parts');
    const rows = await page.$$eval('#reqUpcoming li', (ls) => ls.map((l) => l.textContent.replace(/\u00a0/g, ' ')));
    if (rows.length !== 6) throw new Error(`${rows.length} rows before Show all`);
    if (!/^Severance\s*Season 3 · Episode 2 · 11:59.*Today$/.test(rows[0]) || !/^Dune: Part Three\s*Film\s*Tomorrow$/.test(rows[1]) || !rows[2].includes('Season 12 · 10 episodes') || !/Specials · Episode 7 · (8:00|20:00)/.test(rows[3])) throw new Error(JSON.stringify(rows));
    if (/undefined|NaN|Invalid/.test(rows.join())) throw new Error(JSON.stringify(rows));
    if (await page.locator('#reqUpcoming li button').count()) throw new Error('a row can be pressed, and does nothing');
    await page.click('#reqUpcoming button:text-is("Show all 9")');
    if (await page.locator('#reqUpcoming li').count() !== 9 || await page.locator('#reqUpcoming .linkbtn').count()) throw new Error('Show all');
    // All of it came or aired: the part goes, and no empty one stays.
    await page.evaluate(() => { window.__MOCK.requests = { rows: [] }; });
    await page.waitForSelector('#requests :text("Nothing requested yet")', { timeout: 6000 });
    if (await page.locator('#reqUpcoming').count()) throw new Error('an empty part');
  } },
  { name: 'Requests: with nothing requested, what is coming up is no empty page', screen: 'tidy', mock: { ...bestMock(best), requests: { rows: [], upcoming: ahead.upcoming } }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqUpcoming', { timeout: 5000 });
    if (await page.locator('#requests :text("Nothing requested yet")').count()) throw new Error('it says there is nothing');
  } },
  { name: 'Requests: without Sonarr, what is coming up is films alone', screen: 'tidy', mock: { requests: { rows: [], upcoming: ahead.upcoming.filter((u) => u.kind === 'movies') } }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqUpcoming', { timeout: 5000 });
    if (!/Sonarr isn’t installed/.test(await page.textContent('#reqMissing'))) throw new Error('the sample has Sonarr');
    const rows = await page.$$eval('#reqUpcoming li', (ls) => ls.map((l) => l.textContent));
    if (rows.length !== 1 || !rows[0].includes('Film')) throw new Error(JSON.stringify(rows));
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
  { name: 'Requests: Add a list: its picks, what is here and asked for left out, one unticked, and it runs', screen: 'tidy', mock: { requests: { rows: [] }, requestTop }, run: async (page) => {
    await tidyTab(page, 'requests');
    if (await page.evaluate(() => (window.__MOCK.requestPicks || []).length)) throw new Error('lists are read before one is wanted');
    await page.click('#reqAdd', { timeout: 5000 });
    await page.waitForSelector('#reqList .reqcount:text-is("20 in Library · 5 requested · 1 blocked · 74 missing")', { timeout: 5000 });
    if (await page.locator('#reqList li').count() !== 74) throw new Error('what is here is offered');
    await page.selectOption('#reqList [aria-label="Years"]', '1990');
    await page.selectOption('#reqList [aria-label="Genre"]', '80');
    await page.waitForFunction(() => window.__MOCK.requestPicks.length === 3, null, { timeout: 5000 });
    same(await page.evaluate(() => JSON.stringify(window.__MOCK.requestPicks.at(-1))), '{"kind":"movies","top":100,"decade":1990,"genre":80}', 'the picks');
    await page.click('#reqList li:has-text("Pulp Fiction") input');
    await page.click('#reqList button:text-is("Request 73 films")', { timeout: 5000 });
    await page.waitForSelector('#requests .reqrun:has-text("Top 100 films, 1990s, Crime"):has-text("0 of 73 requested · about 2 hours left")', { timeout: 5000 });
    await page.waitForSelector('#reqList', { state: 'hidden', timeout: 5000 });
    const [what, , ids] = JSON.parse(await calls(page))[0];
    if (what !== 'list' || ids.length !== 73 || ids.includes(7002) || ids.includes(7001)) throw new Error(JSON.stringify(ids));
    if (await page.locator('#requests :text("Nothing requested yet")').count()) throw new Error('it says nothing is requested');
  } },
  { name: 'Requests: Add a list: shows are other genres, and a list that can’t be read or kept says so', screen: 'tidy', mock: { requests: { rows: [] }, requestTop, requestFails: 'The disk is full' }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.click('#reqAdd', { timeout: 5000 });
    await page.selectOption('#reqList [aria-label="Genre"]', '27');
    await page.click('#reqList [role=radio]:text-is("Shows")');
    await page.waitForSelector('#reqList button:text-is("Request 2 shows")', { timeout: 5000 });
    if (await page.locator('#reqList option:text-is("Horror")').count() || await page.inputValue('#reqList [aria-label="Genre"]') !== '0') throw new Error('a film’s genre is kept for shows');
    await page.click('#reqList button:text-is("Request 2 shows")');
    await page.waitForSelector('#reqList [role=alert]:has-text("The disk is full")', { timeout: 5000 });
    if (await page.locator('#requests .reqrun').count()) throw new Error('it runs, and wasn’t kept');
    await page.evaluate(() => { window.__MOCK.requestTopFails = 'Seerr didn’t answer'; });
    await page.selectOption('#reqList [aria-label="How many"]', '50');
    await page.waitForSelector('#reqList .reqcount:has-text("Seerr didn’t answer")', { timeout: 5000 });
    if (await page.locator('#reqList li').count() || !await page.isDisabled('#reqList .actions .primary')) throw new Error('the last list can be requested under this one’s name');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#reqList', { state: 'hidden', timeout: 5000 });
  } },
  { name: 'Requests: a list pauses, resumes, and is stopped only once asked', screen: 'tidy', mock: { requests: running }, run: async (page) => {
    await tidyTab(page, 'requests');
    const first = '#requests .reqrun:has-text("Top 100 films, 1990s")';
    await page.waitForSelector(`${first}:has-text("38 of 71 requested · about 66 minutes left")`, { timeout: 5000 });
    if (!(await page.textContent('#requests .reqrun:has-text("Top 50 shows")')).includes('0 of 42 requested · next')) throw new Error('the second isn’t next');
    await page.click(`${first} button:text-is("Pause")`);
    await page.waitForSelector(`${first}:has-text("paused") button:text-is("Resume")`, { timeout: 5000 });
    if ((await page.textContent('#requests .reqrun:has-text("Top 50 shows")')).includes('next')) throw new Error('the second waits for a paused one');
    await page.click(`${first} button:text-is("Resume")`);
    await page.click(`${first} button:text-is("Stop…")`);
    await page.waitForSelector('#reqStopSheet:has-text("The 38 already requested carry on. The other 33 won’t be requested.")', { timeout: 5000 });
    await page.click('#reqStopSheet button:text-is("Keep going")');
    await page.waitForSelector('#reqStopSheet', { state: 'hidden', timeout: 5000 });
    if (!await page.locator(first).count()) throw new Error('Keep going stopped it');
    await page.click(`${first} button:text-is("Stop…")`);
    await page.click('#reqStopSheet button:text-is("Stop")');
    await page.waitForSelector(first, { state: 'detached', timeout: 5000 });
    await page.waitForSelector('#reqStopSheet', { state: 'hidden', timeout: 5000 });
    same(await calls(page), '[["pause","l1"],["resume","l1"],["stop","l1"]]', 'what was sent');
  } },
  { name: 'Requests: a list that waits says for what', screen: 'tidy', mock: { requests: running }, run: async (page) => {
    await tidyTab(page, 'requests');
    for (const [held, words] of [['room', 'waiting for space'], ['drive', 'waiting for the drive'], ['seerr', 'waiting for Seerr'], ['torbox', 'waiting for TorBox until ']]) {
      await page.evaluate(([held]) => { const r = window.__MOCK.requests; window.__MOCK.requests = { ...r, lists: [{ ...r.lists[0], held, until: held === 'torbox' ? new Date(Date.now() + 3600_000).toISOString() : undefined }] }; }, [held]);
      await page.waitForSelector(`#requests .reqrun:has-text("38 of 71 requested · ${words}")`, { timeout: 6000 });
    }
  } },
  { name: 'Requests: Missing episodes say what, why and when, and one show is looked for now', screen: 'tidy', mock: { ...bestMock(best), requests: gaps }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqMissing h2:has-text("Missing episodes 9 shows")', { timeout: 5000 });
    same(await heads(page), 'On the way 3, Arrived 1', 'the parts above');
    const row = (t) => `#reqMissing li:has-text("${t}")`;
    for (const [t, words] of [['Bluey', 'Season 3 · 1 episode'], ['Bluey', 'On the way'], ['The Office', 'Season 6 · 3 episodes · No copy yet'], ['The Office', 'Again tomorrow'], ['Top Gear', '3 seasons · 20 episodes'], ['Show 1', 'Looking']]) if (!(await page.textContent(row(t))).replace(/\s/g, ' ').includes(words)) throw new Error(`${t}: no ${words}`);
    await page.click(`${row('Top Gear')} > button`);
    const more = (await page.textContent('#reqMissing .reqmore')).replace(/\s/g, ' ');
    for (const w of ['Specials · 12 episodes · No copy yet', 'Season 14 · 7 episodes · Not on TorBox yet', 'Season 15 · 1 episode · TorBox turned it down · Again tomorrow']) if (!more.includes(w)) throw new Error(`no ${w}: ${more}`);
    await page.click('#reqMissing .reqmore button:text-is("Look now")');
    await page.waitForSelector(`${row('Top Gear')} .boxend:has-text("Looking")`, { timeout: 5000 });
    if (!await page.isDisabled('#reqMissing .reqmore button')) throw new Error('it can be pressed over and over');
    same(await calls(page), '[["missing",3]]', 'what was sent');
    await page.click(`${row('Top Gear')} > button`);
    await page.click(`${row('Bluey')} > button`);
    await page.waitForSelector('#reqMissing .reqmore', { timeout: 5000 });
    if (await page.locator('#reqMissing .reqmore button').count()) throw new Error('one on its way is looked for again');
  } },
  { name: 'Requests: Look for all runs as a list, once, and is stopped as one', screen: 'tidy', mock: { ...bestMock(best), requests: gaps }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.click('#reqMissing button:text-is("Look for all")', { timeout: 5000 });
    await page.waitForSelector('#requests .reqrun:has-text("0 of 10 looked for · about 20 minutes left")', { timeout: 5000 });
    if (await page.locator('#reqMissing button:text-is("Look for all")').count()) throw new Error('it can be pressed twice');
    await page.click('#requests .reqrun button:text-is("Stop…")');
    await page.waitForSelector('#reqStopSheet:has-text("The other 10 are looked for when their turn comes.")', { timeout: 5000 });
    if ((await page.textContent('#reqStopSheet')).includes('requested')) throw new Error('nothing was requested');
    await page.click('#reqStopSheet button:text-is("Stop")');
    await page.waitForSelector('#reqMissing button:text-is("Look for all")', { timeout: 5000 });
    await page.evaluate(() => { window.__MOCK.requestFails = 'The disk is full'; });
    await page.click('#reqMissing button:text-is("Look for all")');
    await page.waitForSelector('#reqMissing [role=alert]:has-text("The disk is full")', { timeout: 5000 });
  } },
  { name: 'Requests: Missing episodes says what it needs, and Turn on… opens it', screen: 'tidy', mock: bestOff, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.click('#reqMissing:has-text("Needs Best versions") button:text-is("Turn on…")', { timeout: 5000 });
    await page.waitForSelector('#bestSheet:not([hidden]) #bestOn', { timeout: 5000 });
    await page.click('#bestOn');
    await page.waitForSelector('#reqMissing', { state: 'detached', timeout: 5000 });
  } },
  { name: 'Requests: Missing episodes names the app that isn’t installed', screen: 'tidy', mock: { status: runningToo('sonarr'), requests: gaps }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqMissing:has-text("Decypharr isn’t installed") button:text-is("Add")', { timeout: 5000 });
    if (await page.locator('#reqMissing li, #reqMissing button:text-is("Look for all")').count()) throw new Error('old counts are shown, or can be looked for');
  } },
  { name: 'Requests: Missing episodes with Decypharr stopped has Start', screen: 'tidy', mock: { ...bestMock(best), status: decypharrStopped, requests: gaps }, run: async (page) => {
    await tidyTab(page, 'requests');
    await page.waitForSelector('#reqMissing:has-text("Decypharr is stopped")', { timeout: 5000 });
    if (await page.locator('#reqMissing li').count()) throw new Error('old counts are shown');
    await page.click('#reqMissing button:text-is("Start")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
];
