// Library's smokes for the inbox: its folders and Tidy up now, What I did today, Needs a look and its sheets, and dropped
// files.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { tidy, tidyAt } from '../fixtures/library.mjs';
import { tidyHistory, tidyTab } from '../fixtures/steps-library.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

const press = async (page, button) => { const b = await button.boundingBox(); await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2); };
export const libraryInboxSmokes = [
  // Drop a bunch of files, and Library picks them up, once a day or by hand. The Folders card, behind Folders and when… in the header: the folders
  // watched (one gone with its drive said), Add… from the folder picker, Remove while another is left, when it tidies (kept
  // at once); and the header's Tidy up now.
  { name: 'The phone: a missing folder on Needs you breaks after a slash, never inside a word', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]');
    const row = page.locator('#tidy .tidyneeds li:has(strong:text-is("Audiobooks: folder not found")) .warn').last();
    await row.waitFor({ timeout: 5000 });
    // Each piece between slashes is on one line.
    const cut = await row.evaluate((el) => {
      const said = [...el.childNodes].filter((n) => n.nodeType === 3 && n.data).map((n) => { const r = document.createRange(); r.selectNodeContents(n); return [n.data, new Set([...r.getClientRects()].map((b) => Math.round(b.top))).size]; });
      return said.length < 3 ? ['not in pieces: ' + el.textContent] : said.filter(([, lines]) => lines > 1).map(([t]) => t);
    });
    if (cut.length) throw new Error(`cut inside a word: ${cut.join(', ')}`);
  } },
  // The owner, Dec 31, on this card on a phone: "this type of UI cannot stay in the app". Nothing there that a phone can't
  // do, no path, and the three choices on one line each.
  { name: 'The phone: the Folders card is short, says places as people do, and has nothing only for the Mac', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]');
    await page.click('#tidy .tidyfoldersbtn');
    const card = page.locator('#tidy .tidyinbox');
    await card.waitFor({ timeout: 5000 });
    const said = await card.innerText();
    for (const no of ['Only on the Mac', '/Volumes', 'Drop anything', 'Another folder']) if (said.includes(no)) throw new Error(`it says ${no}`);
    const seg = await card.locator('.seg button').evaluateAll((bs) => bs.map((b) => { const r = document.createRange(); r.selectNodeContents(b); return [new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size, b.getBoundingClientRect().height]; }));
    if (seg.length !== 3 || seg.some(([lines, h]) => lines !== 1 || h < 40)) throw new Error('the choices: ' + JSON.stringify(seg));
    const { height } = await card.boundingBox();
    if (height > 420) throw new Error(`${height}px tall`);
    await assertCleanLayout(page);
  } },
  { name: 'Tidy Up: the Inbox card keeps its folders and when, and Tidy up now files what is waiting', screen: 'tidy', mock: { pickFolder: '/Volumes/Hobbies/Inbox', tidy: { ...tidy, inbox: { ...tidy.inbox, folders: ['/Users/you/Downloads'], gone: [] } } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyinbox';
    if (await page.$(card)) throw new Error('the folders show before Folders and when… is pressed');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector(`${card} h2:text-is("Folders")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has(strong:text-is("Downloads")):has-text("Home")`, { timeout: 2000 });
    if (await page.$(`${card} li:has(strong:text-is("Downloads")) button:text-is("Remove")`)) throw new Error('the only folder can be removed');
    await page.click(`${card} button:text-is("Add…")`);
    await page.waitForSelector(`${card} li:has(strong:text-is("Inbox")) [title]:text-is("Hobbies")`, { timeout: 3000 });
    await page.click(`${card} .seg button:text-is("At 3 AM")`);
    await page.waitForSelector(`${card} .seg button[aria-checked="true"]:text-is("At 3 AM")`, { timeout: 3000 });
    await page.click(`${card} li:has(strong:text-is("Downloads")) button:text-is("Remove")`);
    await page.waitForFunction(() => (window.__MOCK.tidyInbox || []).length === 3, null, { timeout: 3000 });
    const kept = await page.evaluate(() => window.__MOCK.tidyInbox);
    const want = [{ folders: ['/Users/you/Downloads', '/Volumes/Hobbies/Inbox'], when: 'arrive' }, { folders: ['/Users/you/Downloads', '/Volumes/Hobbies/Inbox'], when: 'daily' }, { folders: ['/Volumes/Hobbies/Inbox'], when: 'daily' }];
    if (JSON.stringify(kept) !== JSON.stringify(want)) throw new Error(JSON.stringify(kept));
    await page.click('#tidy .tidytools button:text-is("Tidy up now")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0].slice(0, 3)) !== JSON.stringify(['inbox', 'scan', ['--apply']])) throw new Error(JSON.stringify(runs));
  } },
  // Tidy up now's log box was clunky and took over every library's tab. One line on the Inbox tab:
  // running, then what it did with a dot, Review N waiting, Show/Hide details (the label follows), each download's
  // fate, and × to close it. No raw log and no Copy log (the owner, Dec 21).
  { name: 'Tidy Up: Tidy up now is one line, with its details on demand', screen: 'tidy', mock: { tidyEvents: { 'inbox scan': [
    { type: 'progress', done: 1, total: 3, label: 'Downloads', note: 'Heat.1995.mkv' },
    { type: 'ok', text: 'Filed 1 from the inbox; 1 waiting' },
    { type: 'result', action: 'inbox', ok: true, filed: { movies: ['/Volumes/Hobbies/movies/Heat (1995)/Heat (1995).mkv'] },
      waiting: [{ path: '/Users/you/Downloads/Song.mp3', why: 'still downloading' }], failed: [] },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidytools button:text-is("Tidy up now")');
    const bar = '#tidyJob.tidybar';
    await page.waitForSelector(`${bar}.warn .tidybarline:has-text("Checked Downloads"):has-text("1 download filed, 1 waiting")`, { timeout: 8000 });
    if (await page.isVisible(`${bar} .tidybardetails`)) throw new Error('the details show before they are asked for');
    await page.waitForSelector(`${bar} button:text-is("Review 1 waiting")`, { timeout: 2000 });
    await page.click(`${bar} button:text-is("Show details")`);
    await page.waitForSelector(`${bar} button:text-is("Hide details")`, { timeout: 2000 });
    await page.waitForSelector(`${bar} .tidybardetails li:has-text("Heat (1995).mkv"):has-text("Filed in Movies")`, { timeout: 2000 });
    await page.waitForSelector(`${bar} .tidybardetails li:has-text("Song.mp3"):has-text("Still downloading")`, { timeout: 2000 });
    if (await page.locator(`${bar} pre, ${bar} summary:text-is("Technical log"), ${bar} button:text-is("Copy log")`).count()) throw new Error('the raw log or Copy log is still in the details');
    await page.click(`${bar} button:text-is("Hide details")`);
    if (await page.isVisible(`${bar} .tidybardetails`)) throw new Error('Hide details left them open');
    // A library's own tab doesn't carry it.
    await tidyTab(page, 'Movies');
    if (await page.isVisible('#tidyJob')) throw new Error("Tidy up now's line is on Movies");
    await tidyTab(page, 'Inbox');
    await page.click(`${bar} .tidybarclose`);
    await page.waitForSelector('#tidyJob', { state: 'detached', timeout: 2000 });
  } },
  { name: 'Tidy Up: a watched folder on a drive that is unplugged says so', screen: 'tidy', mock: { tidy: { ...tidy, inbox: { ...tidy.inbox, gone: ['/Volumes/Hobbies/downloads'] } } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector('#tidy .tidyinbox li:has(strong:text-is("downloads")) .warn:has-text("Not there now: plug in its drive")', { timeout: 5000 });
  } },
  // What I did today: each download the inbox filed, newest first, in plain words; Undo puts one back (one already put back
  // says so, with no Undo); with nothing filed today, it says how to start.
  { name: 'Tidy Up: What I did today says what each download became, and Undo puts one back', screen: 'tidy', mock: { tidy: { ...tidy, today: [
    { id: 'c3', kind: 'tv', title: 'Show · 10 episodes', where: 'TV › Show › Season 03', did: ['renamed and filed'], from: '/Users/you/Downloads/Show.S03.WEB', undo: true, at: tidyAt(0.5) },
    { id: 'b2', kind: 'music', title: 'Album · Artist', where: 'Music › Artist › Album', did: ['12 songs, tags cleaned', 'lyrics added where found'], from: '/Users/you/Downloads/Album', undo: true, at: tidyAt(1), undone: true },
    { id: 'a1', kind: 'movies', title: 'Heat (1995)', where: 'Movies › Heat (1995)', did: ['too big, so Tdarr is shrinking it first'], from: '/Users/you/Downloads/Heat.1995.mkv', undo: true, at: tidyAt(2) },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    if (await page.locator('#tidyToday').count()) throw new Error('what was filed is still on the front page');
    await tidyHistory(page);
    const card = '#tidy .tidytoday';
    const titles = await page.$$eval(`${card} li strong`, (e) => e.map((x) => x.textContent));
    if (JSON.stringify(titles) !== JSON.stringify(['Show · 10 episodes', 'Album · Artist', 'Heat (1995)'])) throw new Error(JSON.stringify(titles));
    await page.waitForSelector(`${card} li:has(strong:text-is("Heat (1995)")):has-text("Movies › Heat (1995)")`, { timeout: 2000 });
    const album = `${card} li:has(strong:text-is("Album · Artist"))`;
    await page.waitForSelector(`${album}:has-text("Put back where it came from")`, { timeout: 2000 });
    if (await page.$(`${album} button:text-is("Undo")`)) throw new Error('Undo on one put back already');
    await page.click(`${card} li:has(strong:text-is("Heat (1995)")) button:text-is("Undo")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0].slice(0, 3)) !== JSON.stringify(['inbox', 'undo', ['a1']])) throw new Error(JSON.stringify(runs));
  } },
  // Nothing filed yet today: no Today line at all (quiet by default), not an empty box.
  { name: 'Tidy Up: with nothing filed yet today, there is no Today line', screen: 'tidy', mock: { tidy: { ...tidy, today: [] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidyNeeds', { timeout: 5000 });
    if (await page.locator('#tidyToday, #tidy .tidytoday').count()) throw new Error('a Today line with nothing filed');
  } },
  // Needs a look (beside What I did today): what Tidy Up couldn't place,
  // with why. A video can be named a film or an episode in a sheet (File it waits for what it needs; a number box takes
  // digits only), anything can be shown in the file manager or left be; with nothing waiting, the card isn't there.
  // Songs already in the library wait in Needs a look with Keep both and Trash it, not Choose album.
  { name: 'Tidy Up: a song already in the library offers Keep both and Trash it', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/01. Mustard - Intro.mp3', name: '01. Mustard - Intro.mp3', kind: 'music', why: 'Already in your library: Intro (Perfect Ten).' },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneedslook li:has(strong:text-is("01. Mustard - Intro.mp3"))';
    await page.waitForSelector(`${row} .warn:has-text("Already in your library: Intro (Perfect Ten)")`, { timeout: 5000 });
    if (await page.isVisible(`${row} button:has-text("Choose album")`)) throw new Error('asks to name songs it knows');
    await page.click(`${row} button:text-is("Trash it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'discard', ['/Users/you/Downloads/01. Mustard - Intro.mp3']])) throw new Error('ran ' + JSON.stringify(run));
    await page.waitForSelector(`${row} button:text-is("Keep both"):not([disabled])`, { timeout: 5000 });
  } },
  // The owner, Dec 29, of three rows that never went: each can be thrown away where it's said, asked about first, for it may
  // be the only copy. What is still downloading or shared can't, and a phone isn't offered it.
  { name: 'Library: Needs you puts any download that is stuck in the Trash, after a word', screen: 'tidy', mock: { tidy: { ...tidy, checks: [], needs: [
    { path: '/Users/you/Downloads/Paper Lanterns Harbour Lights [320] kbps', name: 'Paper Lanterns Harbour Lights [320] kbps', kind: 'music', why: 'Which album is it?', album: 'Paper Lanterns Harbour Lights', songs: 11 },
    { path: '/Users/you/Media/Audiobooks/Paper Lanterns/Low Tide [FLAC]', name: 'Low Tide [FLAC]', kind: 'audiobooks', why: "It's music, not a book, and its songs are gone." },
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
  ] }, tidyAlbums: [
    { id: '2e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Lights', artist: 'Someone Else', year: '2013', songs: 11, format: 'CD' },
    { id: '0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Harbour Lights', artist: 'Paper Lanterns', year: '1991', songs: 11, format: 'CD' },
  ] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = (n) => `#tidy .tidyneedslook li:has(strong:text-is("${n}"))`, sheet = '#tidySheet:not([hidden])', box = 'Low Tide [FLAC]';
    const more = async (n, label) => { await page.click(`${row(n)} button[aria-haspopup="menu"]`); await page.click(`${row(n)} [role=menuitem]:text-is("${label}")`, { timeout: 3000 }); };
    await page.waitForSelector(row('IMG_2041.mov'), { timeout: 5000 });
    // What it is on the row, the rest under More: never five buttons in a line (the owner, Dec 31).
    for (const [n, want] of [['Paper Lanterns Harbour Lights [320] kbps', ['Choose album…', 'More▾']], [box, ['Leave it', 'More▾']], ['IMG_2041.mov', ["It's a film…", "It's an episode…", 'More▾']]]) {
      const got = await page.$$eval(`${row(n)} .tidyneedsgo button`, (l) => l.map((b) => b.textContent));
      if (JSON.stringify(got) !== JSON.stringify(want)) throw new Error(`${n}: ${JSON.stringify(got)}`);
      await page.click(`${row(n)} button[aria-haspopup="menu"]`);
      await page.waitForSelector(`${row(n)} [role=menuitem]:text-is("Trash it…")`, { timeout: 3000 });
      if (n === 'IMG_2041.mov' && process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `needs-more-${process.env.THEME || ''}.png`) }); }
      await page.keyboard.press('Escape');
    }
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      await page.locator('#tidy .tidyneedslook').screenshot({ path: join(process.env.SMOKE_SHOTS, `needs-trash-${process.env.THEME || ''}.png`) });
      await page.setViewportSize({ width: 1024, height: 720 });
      await page.locator('#tidy .tidyneedslook').screenshot({ path: join(process.env.SMOKE_SHOTS, `needs-trash-narrow-${process.env.THEME || ''}.png`) });
    }
    // Artist and album run together: the album that is just that is first and picked, not one that shares a word.
    await page.click(`${row('Paper Lanterns Harbour Lights [320] kbps')} button:text-is("Choose album…")`);
    await page.waitForSelector(`${sheet} [role="radiogroup"] label.on:has-text("Paper Lanterns · 1991")`, { timeout: 5000 });
    if (!(await page.textContent(`${sheet} [role="radiogroup"] label`)).includes('Paper Lanterns')) throw new Error('another artist’s album is first');
    await page.click(`${sheet} button:text-is("Cancel")`);
    await more(box, 'Trash it…');
    await page.waitForSelector(`${sheet} h2:text-is("Move it to the Trash?")`, { timeout: 3000 });
    if ((await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) !== 0) throw new Error('thrown away before the word');
    if (process.env.SMOKE_SHOTS) await page.locator('#tidySheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `needs-trash-ask-${process.env.THEME || ''}.png`) });
    await page.click(`${sheet} button:text-is("Move to Trash")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'discard', ['/Users/you/Media/Audiobooks/Paper Lanterns/Low Tide [FLAC]']])) throw new Error('ran ' + JSON.stringify(run));
  } },
  // Three buttons beside a file's name left it a word to a line on a phone (ISSUE-0176).
  { name: 'Tidy Up: on a phone, a download to look at shows its name whole, its buttons under it', screen: 'status', phone: ['companion', 'can-change'], mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/Heat.1986.1080p.BluRay.x264-GRP.mkv', name: 'Heat.1986.1080p.BluRay.x264-GRP.mkv', kind: 'movies', why: "Couldn't tell which film it is from its name." }] } }, run: async (page) => {
    await page.click('nav button[data-screen="tidy"]');
    const row = page.locator('#tidy .tidyneedslook li', { has: page.locator('strong:text-is("Heat.1986.1080p.BluRay.x264-GRP.mkv")') });
    await row.waitFor({ timeout: 5000 });
    // Measured in one go: one after another, what loads above moves the row between two of them.
    const { under, wide, tops } = await row.evaluate((li) => ({
      wide: li.querySelector('.boxname').getBoundingClientRect().width,
      under: li.querySelector('.boxname').getBoundingClientRect().bottom,
      tops: [...li.querySelectorAll('.tidyneedsgo button')].map((b) => b.getBoundingClientRect().top),
    }));
    if (tops.some((t) => t < under)) throw new Error('a button is still beside the name');
    if (tops.length !== 3 || new Set(tops.map(Math.round)).size !== 1) throw new Error('the buttons are not in one line: ' + tops);
    if (wide < 250) throw new Error('the name is squeezed to ' + wide);
    await assertCleanLayout(page);
  } },
  { name: 'Tidy Up: Needs a look names a film or an episode, shows one, and leaves one be', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
    { path: '/Users/you/Downloads/stuff', name: 'stuff', kind: 'tv', why: 'You put it back. Say what it is, or leave it.' },
    { path: '/Users/you/Downloads/track01.mp3', name: 'track01.mp3', kind: 'music', why: "Couldn't file it." },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyneedslook';
    await page.waitForSelector(`${card} li:has(strong:text-is("IMG_2041.mov"))`, { timeout: 5000 });
    // What couldn't be filed is blocked, so it leads, with a missing folder; then what only a person can say. No chores:
    // those are their library's.
    const firsts = await page.$$eval('#tidyNeeds li strong', (ss) => ss.slice(0, 5).map((x) => x.textContent));
    if (JSON.stringify(firsts) !== JSON.stringify(['track01.mp3', 'Audiobooks: folder not found', 'IMG_2041.mov', 'stuff'])) throw new Error('Needs you starts with ' + JSON.stringify(firsts));
    if ((await page.textContent('#tidyNeeds .tidyfoldsub')).trim() !== '4 things') throw new Error('the count leaves out the downloads: ' + (await page.textContent('#tidyNeeds .tidyfoldsub')));
    const groups = await page.$$eval('#tidyNeeds h3', (hs) => hs.map((h) => h.textContent));
    if (JSON.stringify(groups) !== JSON.stringify(['Blocked', 'Needs a look'])) throw new Error('the groups: ' + JSON.stringify(groups));
    // The list is short: no picker of kinds over it.
    if (await page.locator('#tidyNeeds .seg').count()) throw new Error('the picker of kinds is still there');
    await page.waitForSelector(`${card} li:has(strong:text-is("IMG_2041.mov")) .warn:has-text("Couldn't tell which film it is from its name.")`, { timeout: 2000 });
    const song = `${card} li:has(strong:text-is("track01.mp3"))`;
    if (await page.$(`${song} button:text-is("It's a film…")`)) throw new Error('a song offered as a film');
    // Slow frames, as a busy CI runner's are at times: a question cleared a frame after it's drawn wiped what was typed
    // in that frame, and File it stayed greyed out (Nov 9: this check failed at random on main). Each sheet below is
    // typed in at once, so that comes back every time, not one run in several.
    await page.evaluate(() => { const r = window.requestAnimationFrame; window.requestAnimationFrame = (f) => setTimeout(() => r(f), 200); });
    await page.click(`${card} li:has(strong:text-is("IMG_2041.mov")) button:text-is("It's a film…")`);
    const sheet = '#tidySheet:not([hidden])';
    await page.waitForSelector(`${sheet} h2:text-is("Which film is IMG_2041.mov?")`, { timeout: 3000 });
    if (!await page.$(`${sheet} button:text-is("File it")[disabled]`)) throw new Error('File it before a title');
    await page.fill(`${sheet} label:has-text("Film") input`, 'The Big Lebowski');
    // The first box is typed in at once (above); the sheet then puts the cursor there itself, a slow frame later
    // (parts/Sheet.tsx), which took a second box's typing with it (Nov 9: Season's "2" went to Show, and File it stayed
    // grey). The second box waits for that: what's typed in the first is still checked when it's filed.
    const settled = () => page.waitForFunction(() => document.activeElement === document.querySelector('#tidySheet .tidyfields input'), null, { timeout: 3000 });
    await settled();
    await page.fill(`${sheet} label:has-text("Year") input`, '19x8');
    if (!await page.$(`${sheet} button:text-is("File it")[disabled]`)) throw new Error('a year that is not a number');
    await page.fill(`${sheet} label:has-text("Year") input`, '1998');
    await page.click(`${sheet} button:text-is("File it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    let runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0].slice(0, 3)) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/IMG_2041.mov', 'movie', 'The Big Lebowski', '1998']])) throw new Error(JSON.stringify(runs));
    await page.waitForSelector('#tidySheet', { state: 'hidden', timeout: 3000 });
    await page.waitForSelector(`${card} button:text-is("It's an episode…"):not([disabled])`, { timeout: 8000 });
    await page.click(`${card} li:has(strong:text-is("stuff")) button:text-is("It's an episode…")`);
    await page.waitForSelector(`${sheet} h2:text-is("Which show is stuff?")`, { timeout: 3000 });
    await page.fill(`${sheet} label:has-text("Show") input`, ' Severance ');
    await settled();
    await page.fill(`${sheet} label:has-text("Season") input`, '2');
    await page.click(`${sheet} button:text-is("File it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 2, null, { timeout: 5000 });
    runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[1].slice(0, 3)) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/stuff', 'episode', 'Severance', '2']])) throw new Error(JSON.stringify(runs));
    await page.click(`${song} button[aria-haspopup="menu"]`);
    await page.click(`${song} [role=menuitem]:has-text("Show ")`);
    await page.waitForFunction(() => window.__MOCK.revealed === '/Users/you/Downloads/track01.mp3', null, { timeout: 3000 });
    await page.click(`${song} button[aria-haspopup="menu"]:not([disabled])`, { timeout: 8000 });
    await page.click(`${song} [role=menuitem]:text-is("Leave it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 3, null, { timeout: 5000 });
    runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[2].slice(0, 3)) !== JSON.stringify(['inbox', 'leave', ['/Users/you/Downloads/track01.mp3']])) throw new Error(JSON.stringify(runs));
  } },
  // Pressed where it is on the screen: Playwright's own click may scroll the page first, which these two are about.
  // The owner, Dec 23: "if you click to leave a file it jumps all the way to the top. It's a mess". A download left says so
  // on its own row and goes; the page stays where it was scrolled, with no card over it, and the next can be pressed at once.
  { name: 'Library: Leave it takes the row away and moves nothing else, several in a row', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: { ...tidy, checks: [],
    needs: Array.from({ length: 24 }, (_, i) => ({ path: `/Users/you/Downloads/clip${i}.mov`, name: `clip${i}.mov`, kind: '', why: "Couldn't tell what it is" })) } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 });
    const row = (i) => page.locator(`#tidyNeeds li:has(strong:text-is("clip${i}.mov"))`);
    await page.click('#tidyNeeds li:has(strong:text-is("24 downloads")) button:text-is("Show")');
    await row(15).waitFor({ timeout: 5000 });
    await row(15).evaluate((e) => e.scrollIntoView({ block: 'center' }));
    const at = () => page.evaluate(() => Math.round(document.querySelector('main').scrollTop));
    const was = await at(), above = (await row(14).boundingBox()).y;
    if (was < 100) throw new Error(`not scrolled: ${was}`);
    await page.evaluate(() => { const M = window.__MOCK; M.tidyHold = true; M.tidyStopped = false; });
    for (const i of [15, 16]) await press(page, row(i).locator('button:text-is("Leave it")'));
    for (const i of [15, 16]) await row(i).locator('[role=status]:text-is("Leaving…")').waitFor({ timeout: 3000 });
    if (await page.locator('#tidyJob, .jobbar').count()) throw new Error('a card for a moment’s work');
    if (Math.abs((await row(14).boundingBox()).y - above) > 1 || Math.abs((await at()) - was) > 1) throw new Error(`it moved as it was pressed: ${was} to ${await at()}, ${above} to ${(await row(14).boundingBox()).y}`);
    await assertCleanLayout(page);
    await page.evaluate(() => { const M = window.__MOCK; M.tidyHold = false; M.tidyStopped = true; M.tidy = { ...M.tidy, needs: M.tidy.needs.filter((x) => !/clip1[56]/.test(x.path)) }; });
    for (const i of [15, 16]) await row(i).waitFor({ state: 'detached', timeout: 8000 });
    if (Math.abs((await row(14).boundingBox()).y - above) > 1 || Math.abs((await at()) - was) > 1) throw new Error(`it moved once done: ${was} to ${await at()}`);
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns.map((r) => r[1] + ' ' + r[2][0]));
    if (JSON.stringify(runs) !== JSON.stringify(['leave /Users/you/Downloads/clip15.mov', 'leave /Users/you/Downloads/clip16.mov'])) throw new Error(JSON.stringify(runs));
  } },
  // Alike downloads are one line (the owner, Dec 23, of two dozen rows that said the same thing): the reason once, Leave
  // all for them all after a word, Show for each by name; one that waits for a reason of its own keeps its row.
  { name: 'Library: downloads waiting for one reason are one line, left all at once', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: { ...tidy, checks: [],
    needs: [...Array.from({ length: 24 }, (_, i) => ({ path: `/Users/you/Downloads/clip${i}.mov`, name: `clip${i}.mov`, kind: '', why: "Couldn't tell what it is" })), { path: '/Users/you/Downloads/new stuff', name: 'new stuff', kind: 'music', why: "Which album is it?" }] },
    tidyAfter: { 'inbox leave': { tidy: { ...tidy, checks: [], needs: [] } } } }, run: async (page) => {
    const group = page.locator('#tidyNeeds li:has(strong:text-is("24 downloads"))');
    await group.waitFor({ timeout: 5000 });
    const said = (await page.textContent('#tidyNeeds')).split("Couldn't tell what").length - 1;
    if (said !== 1 || !(await group.textContent()).includes("Couldn't tell what they are")) throw new Error(`the reason is said ${said} times: ${await group.textContent()}`);
    if (await page.locator('#tidyNeeds strong:text-is("clip3.mov")').count()) throw new Error('each is listed before it is asked for');
    if (!await page.locator('#tidyNeeds li:has(strong:text-is("new stuff")) button:text-is("Choose album…")').count()) throw new Error('one of its own is lost in the group');
    // What only the Mac does is under one heading that says so, not on every row.
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    const mac = await page.locator('#tidyTodo h3:text-is("Only on the Mac")').count(), each = await page.locator('#tidyTodo .hostonly').count();
    await tidyTab(page, 'Overview');
    if (mac !== 1 || each) throw new Error(`Only on the Mac: ${mac} headings, ${each} rows`);
    for (const [width, height] of [[1210, 834], [390, 844]]) {
      await page.setViewportSize({ width, height });
      if (!await page.locator('#tidyNeeds li:has(strong:text-is("clip3.mov"))').count()) await page.click('#tidyNeeds li:has(strong:text-is("24 downloads")) button:text-is("Show")');
      await page.waitForSelector('#tidyNeeds .tidyalike >> nth=23', { timeout: 3000 });
      await assertCleanLayout(page);
    }
    await group.locator('button:text-is("Leave all")').click();
    if (await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) throw new Error('it left them before a word');
    await page.click('#tidySheet button:text-is("Leave all")', { timeout: 3000 });
    await group.waitFor({ state: 'detached', timeout: 8000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns.map((r) => [r[1], r[2].length]));
    if (JSON.stringify(runs) !== '[["leave",24]]') throw new Error(JSON.stringify(runs));
  } },
  // Turned on its side, a phone crosses to the wide page: what was opened stays open.
  { name: 'Library: a phone turned on its side and back keeps the list you opened', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: { ...tidy, checks: [],
    needs: Array.from({ length: 24 }, (_, i) => ({ path: `/Users/you/Downloads/clip${i}.mov`, name: `clip${i}.mov`, kind: '', why: "Couldn't tell what it is" })) } }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#tidyNeeds li:has(strong:text-is("24 downloads")) button:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('#tidyNeeds .tidyalike >> nth=23', { timeout: 3000 });
    for (const [width, height] of [[844, 390], [390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(300);
      const n = await page.locator('#tidyNeeds .tidyalike').count();
      if (n !== 24) throw new Error(`${n} of 24 still open at ${width}`);
    }
  } },
  // A longer job started from down the page: nothing moves, and a line at the foot says how it goes, with Show to its card.
  { name: 'Library: a job started from down the page moves nothing, and is followed at the foot', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidyHold: true, tidy: { ...tidy, checks: [],
    needs: Array.from({ length: 24 }, (_, i) => ({ path: `/Users/you/Downloads/clip${i}.mov`, name: `clip${i}.mov`, kind: '', why: "Couldn't tell what it is" })) } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 420 });
    // Its shelves in first: one coming in late is the next case.
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    await page.waitForTimeout(100);
    const go = page.locator('#tidyTodo li button:text-is("Scan"):not([disabled])').last();
    await go.waitFor({ timeout: 5000 });
    await go.evaluate((e) => e.scrollIntoView({ block: 'start' }));
    const li = page.locator('#tidyTodo li').last(), above = (await li.boundingBox()).y;
    await press(page, go);
    const ok = page.locator('#tidySheet button.primary:visible, #tidySheet button.danger:visible');
    if (await ok.count()) await ok.first().click();
    await page.waitForSelector('.jobbar button:text-is("Show")', { timeout: 5000 });
    const now = (await li.boundingBox()).y;
    if (Math.abs(now - above) > 1) throw new Error(`the page moved ${now - above}`);
    await assertCleanLayout(page);
    await page.click('.jobbar button:text-is("Show")');
    await page.waitForSelector('.jobbar', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('#tidyJob', { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.tidyStopped = true; });
  } },
  // The shelves are read a moment after the page: scrolled down, one coming in above moves nothing under your finger, and the
  // press lands. (CI, Dec 24: New came in between finding a button and pressing it, and the press missed.)
  { name: 'Library: a shelf that comes in late moves nothing you scrolled to', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidyHold: true, tidy: { ...tidy, checks: [] } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 300 });
    await page.waitForSelector('#tidyNew', { timeout: 5000 });
    // A visit with nothing on the shelves: what was last seen isn't drawn at once, so they do come in late.
    await page.evaluate(() => {
      const app = window.go.main.App; window.__were = {};
      for (const [n, none] of [['TidyNewest', []], ['TidyCarryOn', []], ['TidyTonight', { picks: [], moods: [] }]]) { window.__were[n] = app[n]; app[n] = () => Promise.resolve(none); }
    });
    await tidyTab(page, 'Music');
    await tidyTab(page, 'Overview');
    await page.waitForFunction(() => !document.querySelector('#tidyNew, #tidyTonight'), null, { timeout: 5000 });
    await page.evaluate(() => {
      const app = window.go.main.App; window.__late = [];
      Object.assign(app, window.__were);
      for (const n of ['TidyNewest', 'TidyCarryOn', 'TidyTonight']) { const was = app[n]; app[n] = (...a) => new Promise((r) => { window.__late.push(() => r(was.apply(app, a))); }); }
    });
    await tidyTab(page, 'Music');
    await tidyTab(page, 'Overview');
    await page.waitForFunction(() => window.__late.length >= 3 && !document.querySelector('#tidyNew, #tidyTonight'), null, { timeout: 5000 });
    const go = page.locator('#tidyDrive .storagebar');
    await go.waitFor({ timeout: 5000 });
    await go.evaluate((e) => e.scrollIntoView({ block: 'start' }));
    if (!(await page.evaluate(() => document.querySelector('main').scrollTop))) throw new Error('nothing to scroll: the case proves nothing');
    const was = (await go.boundingBox()).y;
    await page.evaluate(() => window.__late.forEach((f) => f()));
    for (const id of ['#tidyNew', '#tidyTonight']) await page.waitForSelector(id, { state: 'attached', timeout: 5000 });
    await page.waitForTimeout(150);
    // As it's drawn: a busy machine may not have drawn it yet, and the page is held as each picture is.
    await page.evaluate(() => new Promise((r) => { let n = 4; const next = () => (--n ? requestAnimationFrame(next) : r()); requestAnimationFrame(next); }));
    const now = (await go.boundingBox()).y;
    if (Math.abs(now - was) > 1) throw new Error(`the drive moved ${Math.round(now - was)}`);
  } },
  // Coming back, each shelf is there at once as it was last seen, however slow its answer; and an emptied one goes.
  { name: 'Library: coming back, the shelves are there before their answers are', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidyHold: true, tidy: { ...tidy, checks: [] } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 });
    for (const id of ['#tidyNew', '#tidyTonight']) await page.waitForSelector(id, { timeout: 5000 });
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidySendBook', { timeout: 5000 });
    await page.evaluate(() => {
      const app = window.go.main.App; window.__late = [];
      for (const n of ['TidyNewest', 'TidyCarryOn', 'TidyTonight', 'TidyReaders']) app[n] = () => new Promise((r) => { window.__late.push([n, r]); });
    });
    const waits = (n) => page.waitForFunction((k) => window.__late.some(([x]) => x === k), n, { timeout: 5000 });
    await tidyTab(page, 'Overview');
    await waits('TidyTonight');
    for (const id of ['#tidyNew', '#tidyTonight']) if (!(await page.$(id))) throw new Error(`${id} waited for its answer`);
    if (await page.$('#tidyTonight ul[aria-busy="true"]')) throw new Error('Tonight is dimmed with nothing pressed');
    await tidyTab(page, 'Books');
    await waits('TidyReaders');
    if (!(await page.$('#tidySendBook'))) throw new Error('Send a book waited for its answer');
    await tidyTab(page, 'Overview');
    await page.waitForFunction(() => window.__late.filter(([x]) => x === 'TidyNewest').length >= 2, null, { timeout: 5000 });
    await page.evaluate(() => window.__late.forEach(([n, r]) => { if (n === 'TidyNewest') r([]); }));
    await page.waitForSelector('#tidyNew', { state: 'detached', timeout: 5000 });
  } },
  // Songs with no names. Choose album asks the album (and the artist, if
  // known), looks it up on MusicBrainz, and files the songs as the one picked: File them waits for a pick, typing again
  // asks to look again, and finding nothing, or not reaching MusicBrainz, says so in the sheet.
  { name: 'Tidy Up: Choose album looks the album up, and files the songs as the one picked', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/new stuff', name: 'new stuff', kind: 'music', why: "Which album is it?" },
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
  ] }, tidyAlbums: [
    { id: '0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours', artist: 'Fleetwood Mac', year: '1977', songs: 11, format: 'Vinyl', country: 'US' },
    { id: '2e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours', artist: 'Fleetwood Mac', year: '2013', songs: 38, format: '3×CD' },
    { id: '3e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours Live', artist: 'Lindsey Buckingham & Christine McVie', songs: 18 },
  ] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyneedslook';
    const songs = `${card} li:has(strong:text-is("new stuff"))`;
    await page.waitForSelector(`${songs} .warn:has-text("Which album is it?")`, { timeout: 5000 });
    if (await page.$(`${card} li:has(strong:text-is("IMG_2041.mov")) button:text-is("Choose album…")`)) throw new Error('a film offered as songs');
    if (await page.$(`${songs} button:text-is("It's a film…")`)) throw new Error('songs offered as a film');
    await page.click(`${songs} button:text-is("Choose album…")`);
    const sheet = '#tidySheet:not([hidden])';
    await page.waitForSelector(`${sheet} h2:text-is("Which album is this?")`, { timeout: 3000 });
    // The sheet puts the cursor in its first box a frame after it shows (parts/Sheet.tsx). Typed into Album before that,
    // a slow runner's late frame sent the word to Artist (Nov 9, CI dark: "Rumors" in Artist, Album empty): wait for it.
    const settled = () => page.waitForFunction(() => document.activeElement === document.querySelector('#tidySheet .tidyfields input'), null, { timeout: 3000 });
    await settled();
    if (!await page.$(`${sheet} button:text-is("Look it up")[disabled]`)) throw new Error('Look it up before an album');
    if (!await page.$(`${sheet} button:text-is("File them")[disabled]`)) throw new Error('File them before a pick');
    await page.fill(`${sheet} label:has-text("Artist") input`, 'Fleetwood Mac');
    await page.fill(`${sheet} label:has-text("Album") input`, 'Rumours');
    await page.click(`${sheet} button:text-is("Look it up")`);
    const found = `${sheet} [role="radiogroup"][aria-label="Albums found"]`;
    await page.waitForSelector(`${found} label:has(strong:text-is("Rumours")):has-text("Fleetwood Mac · 1977 · 11 songs · Vinyl, US")`, { timeout: 3000 });
    if ((await page.$$(`${found} input[type="radio"]`)).length !== 3) throw new Error('not every album found is listed');
    if (!await page.$(`${sheet} button:text-is("File them")[disabled]`)) throw new Error('File them before one of three is picked');
    await page.fill(`${sheet} label:has-text("Album") input`, 'Rumours ');
    await page.waitForSelector(found, { state: 'detached', timeout: 2000 });
    await page.click(`${sheet} button:text-is("Look it up")`);
    await page.click(`${found} label:has-text("2013")`);
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      await page.locator('#tidySheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `name-these-songs-${await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) });
    }
    await page.click(`${sheet} button:text-is("File them"):not([disabled])`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0].slice(0, 3)) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/new stuff', 'album', '2e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d']])) throw new Error(JSON.stringify(runs));
    await page.waitForSelector('#tidySheet', { state: 'hidden', timeout: 3000 });
    // Nothing by that name, then MusicBrainz out of reach: each said in the sheet, and nothing filed.
    await page.evaluate(() => { window.__MOCK.tidyAlbums = []; });
    await page.waitForSelector(`${songs} button:text-is("Choose album…"):not([disabled])`, { timeout: 8000 });
    await page.click(`${songs} button:text-is("Choose album…")`);
    await settled();
    await page.fill(`${sheet} label:has-text("Album") input`, 'Rumors');
    await page.press(`${sheet} label:has-text("Album") input`, 'Enter');
    await page.waitForSelector(`${sheet} p:text-is("No album by that name. Check the spelling, or leave the artist out.")`, { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.tidyAlbumsFail = "couldn't reach MusicBrainz: is this computer online?"; });
    await page.click(`${sheet} button:text-is("Look again")`);
    await page.waitForSelector(`${sheet} .warn:text-is("couldn't reach MusicBrainz: is this computer online?")`, { timeout: 3000 });
    if (!await page.$(`${sheet} button:text-is("File them")[disabled]`)) throw new Error('File them with nothing picked');
    await page.click(`${sheet} button:text-is("Cancel")`);
    if ((await page.evaluate(() => window.__MOCK.tidyRuns)).length !== 1) throw new Error('filed with nothing picked');
  } },
  // The folder says the artist and album: they're looked up as the sheet opens, the album with as many songs is picked,
  // and filing is one press. A part of an album, or another edition of it, has its own two answers.
  { name: 'Tidy Up: an album its folder names is found and picked as the sheet opens', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/Paper Lanterns - Harbour Lights (1991)', name: 'Paper Lanterns - Harbour Lights (1991)', kind: 'music', why: 'Which album is it?', artist: 'Paper Lanterns', album: 'Harbour Lights', songs: 11 },
    { path: '/Users/you/Downloads/Paper Lanterns - Low Tide', name: 'Paper Lanterns - Low Tide', kind: 'music', why: 'Part of an album you have: 12 of its 24 songs.' },
    { path: '/Users/you/Downloads/Paper Lanterns - High Tide', name: 'Paper Lanterns - High Tide', kind: 'music', why: 'You have another edition of it: “Buoys” isn’t in this download.' },
  ] }, tidyAlbums: [
    { id: '2e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Harbour Lights', artist: 'Paper Lanterns', year: '2013', songs: 38, format: '3×CD' },
    { id: '0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Harbour Lights', artist: 'Paper Lanterns', year: '1991', songs: 11, format: 'CD' },
  ] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = (n) => `#tidy .tidyneedslook li:has(strong:text-is("${n}"))`, named = row('Paper Lanterns - Harbour Lights (1991)'), sheet = '#tidySheet:not([hidden])';
    for (const n of ['Paper Lanterns - Low Tide', 'Paper Lanterns - High Tide']) {
      await page.waitForSelector(`${row(n)} button:text-is("Keep both")`, { timeout: 5000 });
      if (!await page.isVisible(`${row(n)} button:text-is("Trash it")`)) throw new Error(n + ': no Trash it');
      if (await page.locator(`${row(n)} button:text-is("Choose album…")`).count()) throw new Error(n + ': asks which album it is');
    }
    await page.click(`${named} button:text-is("Choose album…")`);
    await page.waitForSelector(`${sheet} [role="radiogroup"] label.on:has-text("1991 · 11 songs")`, { timeout: 5000 });
    const first = await page.textContent(`${sheet} [role="radiogroup"] label`);
    if (!first.includes('11 songs')) throw new Error('the album with as many songs isn’t first: ' + first);
    if (await page.inputValue(`${sheet} label:has-text("Artist") input`) !== 'Paper Lanterns') throw new Error('the artist wasn’t filled in');
    const right = await page.$eval(sheet, (s) => Math.round(s.getBoundingClientRect().right - s.querySelector('.actions .primary').getBoundingClientRect().right));
    if (right > 40) throw new Error(`File them is ${right}px from the sheet's end`);
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      await page.locator('#tidySheet').screenshot({ path: join(process.env.SMOKE_SHOTS, `choose-album-${process.env.THEME || ''}.png`) });
    }
    await page.click(`${sheet} button:text-is("File them"):not([disabled])`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/Paper Lanterns - Harbour Lights (1991)', 'album', '0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d']])) throw new Error('ran ' + JSON.stringify(run));
  } },
  // A box set filed as an audiobook: one press puts its songs in Music, from an iPad too, where Trash it isn't named.
  { name: 'Tidy Up: an album filed as an audiobook moves to Music with one press, on a phone too', screen: 'status', phone: ['companion', 'can-change'], mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Media/Audiobooks/Paper Lanterns/Harbour Lights [3CD] [FLAC]', name: 'Harbour Lights [3CD] [FLAC]', kind: 'audiobooks', why: "It's music, not a book.", tomusic: true },
    { path: '/Users/you/Media/Audiobooks/Paper Lanterns/Low Tide [FLAC]', name: 'Low Tide [FLAC]', kind: 'audiobooks', why: "It's music, not a book, and its songs are gone." },
    { path: '/Users/you/Downloads/Paper Lanterns - High Tide', name: 'Paper Lanterns - High Tide', kind: 'music', why: 'Part of an album you have: 12 of its 24 songs.' },
  ] } }, run: async (page) => {
    await page.click('nav button[data-screen="tidy"]');
    const row = (n) => `#tidy .tidyneedslook li:has(strong:text-is("${n}"))`;
    await page.waitForSelector(`${row('Harbour Lights [3CD] [FLAC]')} button:text-is("Move to Music")`, { timeout: 5000 });
    if (await page.locator(`${row('Low Tide [FLAC]')} button:text-is("Move to Music")`).count()) throw new Error('offered with its songs gone');
    const words = await page.textContent('#tidy .tidyneedslook');
    if (/Trash it/.test(words)) throw new Error('names a button that isn’t there');
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      await page.locator('#tidy .tidyneedslook').screenshot({ path: join(process.env.SMOKE_SHOTS, `to-music-${process.env.THEME || ''}.png`) });
    }
    await page.click(`${row('Harbour Lights [3CD] [FLAC]')} button:text-is("Move to Music")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'music', ['/Users/you/Media/Audiobooks/Paper Lanterns/Harbour Lights [3CD] [FLAC]']])) throw new Error('ran ' + JSON.stringify(run));
  } },
  // It's a film… and It's an episode… look what's typed up (Radarr, Sonarr, or
  // Jellyfin), so a person picks The Big Lebowski (1998) rather than typing the year. Picking is a help, not a must:
  // with nothing here to ask, the sheet says so and files what's typed. Typing the season keeps the show picked.
  { name: "Tidy Up: It's a film… and It's an episode… look the name up, and file the one picked", screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
    { path: '/Users/you/Downloads/stuff', name: 'stuff', kind: 'tv', why: "Couldn't tell which show and episode it is from its name." },
  ] }, tidyTitles: {
    movie: [{ name: 'The Big Lebowski', year: 1998, from: 'Radarr' }, { name: 'The Making of The Big Lebowski', year: 1998, from: 'Radarr' }],
    show: [{ name: 'Severance', year: 2022, from: 'Sonarr' }],
  } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyneedslook';
    const sheet = '#tidySheet:not([hidden])';
    // The sheet puts the cursor in its first box a frame after it shows (parts/Sheet.tsx): type once it has.
    const settled = () => page.waitForFunction(() => document.activeElement === document.querySelector('#tidySheet .tidyfields input'), null, { timeout: 3000 });
    const ran = (n) => page.waitForFunction((n) => (window.__MOCK.tidyRuns || []).length === n, n, { timeout: 5000 }).then(() => page.evaluate(() => window.__MOCK.tidyRuns.at(-1).slice(0, 3)));
    const film = `${card} li:has(strong:text-is("IMG_2041.mov")) button:text-is("It's a film…")`;
    await page.click(film);
    await page.waitForSelector(`${sheet} h2:text-is("Which film is IMG_2041.mov?")`, { timeout: 3000 });
    await settled();
    if (!await page.$(`${sheet} button:text-is("Look it up")[disabled]`)) throw new Error('Look it up before a name');
    await page.fill(`${sheet} label:has-text("Film") input`, 'lebowski');
    await page.click(`${sheet} button:text-is("Look it up")`);
    const found = `${sheet} [role="radiogroup"][aria-label="Films found"]`;
    await page.waitForSelector(`${found} label:has(strong:text-is("The Big Lebowski")):has-text("1998 · from Radarr")`, { timeout: 3000 });
    if (await page.$(`${sheet} button:text-is("File it")[disabled]`)) throw new Error('File it waits for a pick it does not need');
    await page.click(`${found} label:has(strong:text-is("The Big Lebowski"))`);
    await page.click(`${sheet} button:text-is("File it")`);
    let run = await ran(1);
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/IMG_2041.mov', 'movie', 'The Big Lebowski', '1998']])) throw new Error(JSON.stringify(run));
    await page.waitForSelector('#tidySheet', { state: 'hidden', timeout: 3000 });
    // A show: one found is picked already, and typing the season keeps it.
    await page.waitForSelector(`${card} button:text-is("It's an episode…"):not([disabled])`, { timeout: 8000 });
    await page.click(`${card} li:has(strong:text-is("stuff")) button:text-is("It's an episode…")`);
    await page.waitForSelector(`${sheet} h2:text-is("Which show is stuff?")`, { timeout: 3000 });
    await settled();
    await page.fill(`${sheet} label:has-text("Show") input`, 'severance');
    await page.click(`${sheet} button:text-is("Look it up")`);
    const shows = `${sheet} [role="radiogroup"][aria-label="Shows found"]`;
    await page.waitForSelector(`${shows} label.on:has(strong:text-is("Severance")):has-text("2022 · from Sonarr")`, { timeout: 3000 });
    await page.fill(`${sheet} label:has-text("Season") input`, '2');
    if (!await page.$(`${shows} label.on:has(strong:text-is("Severance"))`)) throw new Error('typing the season lost the show picked');
    await page.click(`${sheet} button:text-is("File it")`);
    run = await ran(2);
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/stuff', 'episode', 'Severance', '2']])) throw new Error(JSON.stringify(run));
    await page.waitForSelector('#tidySheet', { state: 'hidden', timeout: 3000 });
    // Nothing here to ask: said in the sheet, and what's typed is filed.
    await page.evaluate(() => { window.__MOCK.tidyTitlesFail = 'nothing here can look titles up: Radarr (films), Sonarr (shows), or Jellyfin with its API key in Settings can. Type the name instead'; });
    await page.waitForSelector(`${film}:not([disabled])`, { timeout: 8000 });
    await page.click(film);
    await settled();
    await page.fill(`${sheet} label:has-text("Film") input`, 'Heat');
    await page.press(`${sheet} label:has-text("Film") input`, 'Enter');
    await page.waitForSelector(`${sheet} .warn:has-text("nothing here can look titles up")`, { timeout: 3000 });
    await page.fill(`${sheet} label:has-text("Year") input`, '1995');
    await page.click(`${sheet} button:text-is("File it")`);
    run = await ran(3);
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'name', ['/Users/you/Downloads/IMG_2041.mov', 'movie', 'Heat', '1995']])) throw new Error(JSON.stringify(run));
  } },
  { name: 'Tidy Up: with nothing to look at, Needs a look is not there', screen: 'tidy', mock: { tidy: { ...tidy, needs: [] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidyNeeds li', { timeout: 5000 });
    // The chores only: no download row (none has its Leave it), and nothing counted for them.
    if (await page.locator('#tidyNeeds .tidyneedsgo').count()) throw new Error('a download row with nothing to look at');
  } },
  // Drag and drop: files dropped on another library's tab say so, with Switch to; Organize N files
  // is the page's one main button while they wait (Tidy up now steps back); Organize files the IDs, × takes one off.
  { name: 'Library: dropped files wait with their sizes, Switch to their library, and Organize is the one main button', screen: 'tidy', mock: {
    staged: [{ id: 's1', name: 'Heat.1995.mkv', size: 4.2e9, dir: false, kind: 'movies' }, { id: 's2', name: 'Ronin.1998.mkv', size: 3.1e9, dir: false, kind: 'movies' }, { id: 's3', name: 'notes.txt', size: 2048, dir: false, kind: '' }] }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyStaging', { timeout: 5000 });
    const primaries = await page.$$eval('#tidy button.primary:not([disabled])', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    if (primaries.length !== 1 || primaries[0] !== 'Organize 3 files') throw new Error('main buttons: ' + primaries.join(', '));
    if (!(await page.locator('#tidy .tidytools button:text-is("Tidy up now")').count())) throw new Error('Tidy up now is gone');
    if ((await page.textContent('#tidyStaging .stagelist li:has-text("Heat.1995.mkv") .stagesize')).trim() !== '4.2 GB · Movies') throw new Error('its size: ' + (await page.textContent('#tidyStaging .stagelist li:has-text("Heat.1995.mkv") .stagesize')));
    if ((await page.inputValue('#tidyStaging select')) !== 'music') throw new Error('on Music, it starts at ' + (await page.inputValue('#tidyStaging select')));
    await page.click('#tidyStaging .stagenudge button:text-is("Switch to Movies")');
    if ((await page.inputValue('#tidyStaging select')) !== 'movies') throw new Error('Switch to Movies did not');
    if (await page.locator('#tidyStaging .stagenudge').count()) throw new Error('the nudge stays once switched');
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.locator('#tidyStaging').screenshot({ path: join(process.env.SMOKE_SHOTS, `job-card-staging-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) });
    await page.click('#tidyStaging .stagelist li:has-text("notes.txt") .jobclose');
    await page.waitForSelector('#tidyStaging button:text-is("Organize 2 files")', { timeout: 3000 });
    await page.click('#tidyStaging button:text-is("Organize 2 files")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[1] === 'organize'), null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns.find((r) => r[1] === 'organize'));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'organize', ['movies', 's1', 's2', '--apply'], false])) throw new Error('ran ' + JSON.stringify(run));
    await page.waitForSelector('#tidyStaging', { state: 'detached', timeout: 5000 });
    // Organized: the tab's own next step is its one main button again (Tidy up now stays secondary).
    await assertCleanLayout(page);
  } },
  // Library audit L15: the front page's boxes never touch (a gap between each, folded or open).
  { name: 'Library: the front page keeps a gap between each box, folded or open', screen: 'tidy', mock: { folded: true, tidy: { ...tidy, today: [
    { id: 'a1', kind: 'movies', title: 'Heat (1995)', where: 'Movies › Heat (1995)', did: [], from: '/Users/you/Downloads/Heat.1995.mkv', undo: true, at: tidyAt(2) }] } }, run: async (page) => {
    await page.waitForSelector('#tidyNeeds', { timeout: 5000 });
    const gaps = () => page.$$eval('#tidy .tidyfront > *', (es) => es.slice(1).map((e, i) => Math.round(e.getBoundingClientRect().top - es[i].getBoundingClientRect().bottom)));
    let g = await gaps();
    if (g.some((x) => x < 8)) throw new Error('folded, boxes touch: ' + JSON.stringify(g));
    await page.click('#tidyNeeds .tidyfoldhead');
    g = await gaps();
    if (g.some((x) => x < 8)) throw new Error('opened, boxes touch: ' + JSON.stringify(g));
  } },
];
