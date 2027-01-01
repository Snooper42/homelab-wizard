// Library's smokes for Fix all (homelab media fix): one card, one press, how far it is, and Undo, on every device.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { fixDone, fixFound, fixMock, fixPartly, fixRows, fixTidy, fixTidyNow, fixUnlooked, keepCopy, openFix, startFix, tryMock } from '../fixtures/library-fix.mjs';
import { tidyHistory, tidyTab } from '../fixtures/steps-library.mjs';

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
  { name: 'Library: Fix all checks a new part first, and lists it before anything changes', screen: 'tidy', mock: fixMock(fixPartly), run: async (page) => {
    await openFix(page);
    await gone(page, '#fixAll', 'Fix all is offered before everything is listed');
    await gone(page, '#fixSheet .fixrow:has-text("Audiobook series")', 'the new part is listed already');
    await page.click('#fixCheck');
    await page.waitForSelector('#fixSheet .fixrow:has-text("Audiobook series"):has-text("11")', { timeout: 5000 });
    await page.waitForSelector('#fixAll', { timeout: 5000 });
    await gone(page, '#fixCheck', 'Check is still there');
    await ran(page, 'fix look');
  } },
  { name: 'Library: a check that fails still gives Fix all back', screen: 'tidy', mock: { ...fixMock(fixPartly), tidyAfter: {}, tidyFails: { 'fix look': 'Audiobookshelf isn’t answering' } }, run: async (page) => {
    await openFix(page);
    await page.click('#fixCheck');
    await page.waitForSelector('#fixSheet [role=alert]:has-text("isn’t answering")', { timeout: 5000 });
    await page.waitForSelector('#fixAll', { timeout: 5000 });
    await gone(page, '#fixCheck', 'Check is still there');
  } },
  { name: 'Library: Fix all lists what it found, and runs on one press', screen: 'tidy', mock: fixMock(fixFound), run: async (page) => {
    // What it covers isn't asked for again under Needs you.
    await gone(page, '#tidyNeeds li:has-text("album names to tidy")', 'album names are asked for twice');
    await openFix(page);
    if (await page.locator('#fixSheet .fixrow').count() !== 11) throw new Error('not every part is listed');
    await page.waitForSelector('#fixSheet .fixrow:has-text("Audiobook series"):has-text("11")', { timeout: 5000 });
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
  // The owner (Dec 27): it stood at 0% under "Tidying up", its ring on the first row, while it was four parts further on.
  { name: 'Library: Fix all says it is still checking, on the row it is on', screen: 'tidy', mock: { ...fixMock({ found: [{ id: 'books', kind: 'books', n: 115 }], count: 115, needs: [] }), tidyHold: true, tidyEvents: { 'fix all': [
    { type: 'fix', id: 'films-twice', kind: 'movies', state: 'looking' }, { type: 'fix', id: 'films-twice', kind: 'movies', state: 'looking', done: 300, of: 300 },
    { type: 'fix', id: 'episodes-names', kind: 'tv', state: 'looking' }, { type: 'fix', id: 'music-names', kind: 'music', state: 'looking', done: 3200, of: 14000 }] } }, run: async (page) => {
    await openFix(page);
    await page.click('#fixAll', { timeout: 5000 });
    await page.waitForSelector('#fixSheet .fixrow:has-text("Song names"):has-text("3,200 of 14,000") .spinner', { timeout: 5000 });
    if (await page.textContent('#fixTitle') !== 'Checking your libraries') throw new Error(`its title: ${await page.textContent('#fixTitle')}`);
    await gone(page, '#fixSheet [role=progressbar]', 'a bar that can only stand at 0');
    if ((await page.textContent('#fixSummary')).trim()) throw new Error('0% beside a look');
    if (await page.locator('#fixSheet .spinner').count() !== 1) throw new Error('more than one row turns');
    if (await page.locator('#fixSheet .fixrow:not(:has-text("Song names"))', { hasText: /Checked$/ }).count() !== 2) throw new Error('what was checked doesn’t say so');
    if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
  } },
  // The owner (Dec 28): "stuck on narrator names", at 143 of 143, while it was looking up the pictures and series.
  { name: 'Library: a look at the audiobooks names the part it is on, and no full count stands beside a ring', screen: 'tidy', mock: { ...fixMock({ found: [{ id: 'books', kind: 'books', n: 115 }], count: 115, needs: [] }), tidyHold: true, tidyEvents: { 'fix all': [
    { type: 'fix', id: 'narrators', kind: 'audiobooks', state: 'looking' }, { type: 'fix', id: 'narrators', kind: 'audiobooks', state: 'looking', done: 2, of: 2 },
    { type: 'fix', id: 'pictures', kind: 'audiobooks', state: 'looking', done: 9, of: 9 }, { type: 'fix', id: 'series', kind: 'audiobooks', state: 'looking', done: 143, of: 143 }] } }, run: async (page) => {
    await openFix(page);
    await page.click('#fixAll', { timeout: 5000 });
    await page.waitForSelector('#fixSheet .fixrow:has-text("Audiobook series") .spinner', { timeout: 5000 });
    for (const name of ['Narrator names', 'Author pictures']) if (await page.locator(`#fixSheet .fixrow:has-text("${name}")`, { hasText: /Checked$/ }).count() !== 1) throw new Error(`${name} doesn’t say Checked`);
    await gone(page, '#fixSheet .fixrow:has-text("143 of 143")', 'a full count beside a ring reads as stuck');
    if (await page.locator('#fixSheet .spinner').count() !== 1) throw new Error('more than one row turns');
    if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
  } },
  // The owner (Dec 28): the books stood at 358 of 362 while their new covers were fetched, and nothing said so.
  { name: 'Library: the books say which step they are at', screen: 'tidy', mock: { ...fixMock({ found: [{ id: 'books', kind: 'books', n: 115 }], count: 115, needs: [] }), tidyHold: true, tidyEvents: { 'fix all': [
    { type: 'fix', id: 'books', kind: 'books', state: 'looking', done: 362, of: 362, doing: 'Covers' }, { type: 'fix', id: 'books', kind: 'books', state: 'looking', done: 3, of: 40, doing: 'New covers' }] } }, run: async (page) => {
    await openFix(page);
    await page.click('#fixAll', { timeout: 5000 });
    await page.waitForSelector('#fixSheet .fixrow:has-text("Book details"):has-text("3 of 40") .fixname .muted:text-is("New covers")', { timeout: 5000 });
    if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-books-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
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
  // The owner, Dec 31, on this window: "a bit ugly". Undo all and Try again stand by what they are about, and Done is alone.
  { name: 'Library: what was tidied is one line each, and Done stands alone', screen: 'tidy', mock: fixMock(fixDone, { ...fixTidyNow, last: fixDone.last }), run: async (page) => {
    await openFix(page);
    if (await page.locator('#fixSheet .fixfoot button').count() !== 1) throw new Error('more than Done at the foot');
    await page.waitForSelector('#fixNot #fixAgain', { timeout: 3000 });
    await page.waitForSelector('#fixDone #fixUndoAll', { timeout: 3000 });
    const tall = await page.$$eval('[aria-labelledby="fixDone"] .fixrow', (rs) => rs.map((r) => r.getBoundingClientRect().height));
    if (!tall.length || tall.some((h) => h > 46)) throw new Error('rows ' + tall.join(', '));
    await assertCleanLayout(page);
  } },
  { name: 'Library: what Fix all could not fix is apart, with why, and is copied or tried again', screen: 'tidy', mock: fixMock(fixDone, { ...fixTidyNow, last: fixDone.last }), run: async (page) => {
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
    // Seen to: the card goes, and History keeps what was fixed.
    await page.waitForSelector('#tidyFix', { state: 'detached', timeout: 5000 });
    await tidyHistory(page);
    await page.waitForSelector('#tidyFixed:has-text("fixed")', { timeout: 3000 });
    const [mark, go] = await page.$$eval('#tidyFixed :is(.fixmark, button)', (es) => es.map((e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; }));
    if (Math.abs(mark - go) > 2) throw new Error('what was fixed isn’t one line');
    await assertCleanLayout(page);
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
  // The owner (Dec 27): "115" alone didn't say what would change, and the misfiled books couldn't be seen from an iPad.
  ...[['on the Mac', {}], ['from a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `Library: Fix all shows what each number would change, ${where}`, screen: 'tidy', ...at, mock: { ...fixMock({ found: [{ id: 'films-twice', kind: 'movies', n: 1 }, { id: 'books', kind: 'books', n: 115 }], count: 116, needs: [{ id: 'books-held', kind: 'books', n: 2 }] }), fixRows }, run: async (page) => {
      await openFix(page);
      await gone(page, '#fixSheet .fixchanges', 'a list opened by itself');
      await page.click('#fixSheet [data-part="books"]');
      const first = await page.innerText('#fixSheet .fixchanges li >> nth=0');
      if (!/Harbour Tales \[03\]: The Salt Road\s*→\s*The Salt Road/.test(first.replace(/\n/g, ' '))) throw new Error('its first book: ' + first);
      if (await page.locator('#fixSheet .fixchanges > li').count() !== 41) throw new Error('not 40 and a way to more');
      await page.click('#fixSheet .fixchanges button:text-is("Show more")');
      await page.waitForSelector('#fixSheet .fixchanges li:has-text("and 71 more")', { timeout: 3000 });
      await assertCleanLayout(page);
      await page.click('#fixSheet [data-part="books"]');
      await page.waitForSelector('#fixSheet .fixchanges', { state: 'detached', timeout: 3000 });
      await page.click('#fixSheet [data-part="films-twice"]');
      await page.waitForSelector('#fixSheet .fixchanges li:has-text("To the Trash"):has-text("Kept Night Ferry (2011) 1080p.mkv")', { timeout: 3000 });
      await page.click('#fixSheet [data-part="books-held"]');
      await page.waitForSelector('#fixSheet .fixchanges li:has-text("A Field Guide to Lighthouses"):has-text("Its file says “Salt and Stone” by Bo Quill")', { timeout: 3000 });
      // "and 8 more" stood alone, with no book named (the owner, Dec 29).
      await gone(page, '#fixSheet .fixpart:has([data-part="books-held"]) :text("more")', 'books counted and not named');
      await assertCleanLayout(page);
      await gone(page, '#fixSheet :text("Only on the Mac")', 'the misfiled books are still only on the Mac');
      if (await runs(page)) throw new Error('looking ran something');
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/fixrows-${where.includes('phone') ? 'phone' : 'mac'}-${process.env.THEME}.png` });
    } })),
  { name: 'Library: Fix all, a list that is not there yet says when, never a number alone', screen: 'tidy', mock: { ...fixMock({ found: [], count: 0, needs: [{ id: 'books-held', kind: 'books', n: 8 }] }), fixRows: {} }, run: async (page) => {
    await openFix(page);
    await page.click('#fixSheet [data-part="books-held"]');
    await page.waitForSelector('#fixSheet .fixsay:text-is("Listed after the next check")', { timeout: 3000 });
    await gone(page, '#fixSheet :text("and 8 more")', 'a number with no names');
    await assertCleanLayout(page);
  } },
  ...[['on the Mac', {}], ['from a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `Library: Fix all lists each audiobook’s series, old to new, ${where}`, screen: 'tidy', ...at, mock: { ...fixMock({ found: [{ id: 'series', kind: 'audiobooks', n: 3 }], count: 3, needs: [] }), fixRows }, run: async (page) => {
      await openFix(page);
      await page.click('#fixSheet [data-part="series"]');
      await page.waitForSelector('#fixSheet .fixchanges li', { timeout: 3000 });
      const rows = await page.$$eval('#fixSheet .fixchanges > li', (ls) => ls.map((l) => l.innerText.replace(/\s+/g, ' ').trim()));
      const want = [/^High Water.*River Saga #3 → River Saga #2$/, /^Neap Tide.*River Saga #4$/, /^Night Train.*Unabridged → None$/];
      if (rows.length !== 3 || want.some((w, i) => !w.test(rows[i]))) throw new Error('rows: ' + JSON.stringify(rows));
      await assertCleanLayout(page);
      if (await runs(page)) throw new Error('looking ran something');
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/series-${where.includes('phone') ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    } })),
  // The owner (Dec 27): "I feel like i cannot trust it yet". One is changed, the library read again, and it can be put back.
  ...[['on the Mac', {}], ['from a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `Library: Try one changes one thing, says it was checked, and is undone, ${where}`, screen: 'tidy', ...at, mock: tryMock(), run: async (page) => {
      await openFix(page);
      await gone(page, '#fixSheet button:text-is("Try one")', 'Try one before the list is open');
      await page.click('#fixSheet [data-part="films-twice"]');
      await page.waitForSelector('#fixSheet button:text-is("Try one")', { timeout: 3000 });
      await assertCleanLayout(page);
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/tryone-open-${where.includes('phone') ? 'phone' : 'mac'}-${process.env.THEME}.png` });
      await page.click('#fixSheet button:text-is("Try one")');
      const row = '#fixSheet [data-tried="films-twice"]';
      await page.waitForSelector(`${row}:has-text("Night Ferry (2011) 720p.mkv"):has-text("To the Trash"):has-text("Checked")`, { timeout: 5000 });
      await ran(page, 'fix try films-twice');
      if (!(await page.isEnabled('#fixAll'))) throw new Error('Fix all isn’t offered after one was tried');
      await assertCleanLayout(page);
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/tryone-${where.includes('phone') ? 'phone' : 'mac'}-${process.env.THEME}.png` });
      await page.click(`${row} button:text-is("Undo")`);
      await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
      await ran(page, 'fix try films-twice; fix untry films-twice');
    } })),
  { name: 'Library: one tried that didn’t take is never called checked', screen: 'tidy', mock: tryMock({ checked: false, why: 'Fixed, but it came back' }), run: async (page) => {
    await openFix(page);
    await page.click('#fixSheet [data-part="films-twice"]');
    await page.click('#fixSheet button:text-is("Try one")', { timeout: 3000 });
    await page.waitForSelector('#fixSheet [data-tried] .warn:text-is("Fixed, but it came back")', { timeout: 5000 });
    await gone(page, '#fixSheet [data-tried]:has-text("Checked")', 'it says checked');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/tryone-not-${process.env.THEME}.png` });
  } },
  { name: 'Library: while one is tried only it is listed, and it says it is being checked', screen: 'tidy', mock: { ...tryMock(), tidyHold: true }, run: async (page) => {
    await openFix(page);
    await page.click('#fixSheet [data-part="films-twice"]');
    await page.click('#fixSheet button:text-is("Try one")', { timeout: 3000 });
    await page.waitForSelector('#fixTitle:text-is("Checking it worked")', { timeout: 5000 });
    if (await page.locator('#fixSheet .fixrow').count() !== 1) throw new Error('more than the one is listed');
    await gone(page, '#fixSheet [role=progressbar]', 'a bar for one thing');
    await gone(page, '#fixSheet button:text-is("Try one"), #fixAll', 'another can be started');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/tryone-going-${process.env.THEME}.png` });
  } },
  { name: 'Library: a list Fix all can’t read says so', screen: 'tidy', mock: { ...fixMock(fixFound), fixRowsFail: true }, run: async (page) => {
    await openFix(page);
    await page.click('#fixSheet [data-part="albums"]');
    await page.waitForSelector('#fixSheet .fixsay:text-is("Couldn’t read the list.")', { timeout: 3000 });
  } },
  { name: 'Library: Fix all started on another device shows its bar here, and can be stopped', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: fixTidy({ found: [], count: 0, needs: [], now: 'episodes-names', going: { action: 'all', found: fixFound.found,
    parts: { 'films-twice': { state: 'done', done: 3 }, 'films-names': { state: 'done', done: 12 }, 'episodes-names': { state: 'running', done: 19, of: 41 } } } }) }, run: async (page) => {
    await card(page, 'Tidying up');
    await page.click('#tidyFix button:text-is("Show…")');
    await page.waitForSelector('#fixSheet :text("19 of 41")', { timeout: 5000 });
    const at = Number(await page.getAttribute('#fixSheet [role=progressbar]', 'aria-valuenow'));
    if (at !== 18) throw new Error(`the bar is at ${at}`);
    await gone(page, '#fixSheet :text("Under way")', 'it still only says Under way');
    await page.click('#fixSheet button:text-is("Stop")');
    await page.waitForSelector('#fixSheet button:text-is("Stopping…")[disabled]', { timeout: 3000 });
    if (!(await page.evaluate(() => window.__MOCK.fixStopped))) throw new Error('Stop asked nothing of it');
    await assertCleanLayout(page);
  } },
  // The owner (Dec 28): the daily run at 0% over everything that waits for Fix all, none of which it was doing: "stuck in this loop".
  { name: 'Library: the daily run lists only what is new, not what waits for Fix all', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: fixTidy({ ...fixFound, now: 'music-names', going: { action: 'new', found: [{ id: 'music-names', kind: 'music', n: 23 }],
    parts: { 'films-names': { state: 'looked', done: 0 }, 'music-names': { state: 'running', done: 8, of: 23 } } } }) }, run: async (page) => {
    await card(page, 'Tidying what’s new');
    await page.click('#tidyFix button:text-is("Show…")');
    await page.waitForSelector('#fixSheet .fixrow:has-text("Song names"):has-text("8 of 23")', { timeout: 5000 });
    const at = Number(await page.getAttribute('#fixSheet [role=progressbar]', 'aria-valuenow'));
    if (at !== 34) throw new Error(`the bar is at ${at}`);
    await gone(page, '#fixSheet .fixrow:has-text("Extra film copies")', 'what waits for Fix all is listed as under way');
    if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-new-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
  } },
  { name: 'The web page: Fix all and Undo work from a phone allowed to make changes', screen: 'tidy', phone: ['companion', 'can-change'], mock: fixMock(fixFound), run: async (page) => {
    await openFix(page);
    await page.click('#fixAll');
    await page.waitForSelector('#fixUndoAll:not([disabled])', { timeout: 5000 });
    await page.click('#fixUndoAll');
    await ran(page, 'fix all; fix undo');
  } },
];
