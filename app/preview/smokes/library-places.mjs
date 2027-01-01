// Library's smokes for where the libraries live: Where should your libraries live?, the drive card, and a library whose
// folder or drive is gone.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { tidy } from '../fixtures/library.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

export const libraryPlacesSmokes = [
  // The owner, Dec 25: updated from an iPhone away from home, the Mac asked whether it may use the drive, and Library was
  // a blank page. It says so, asks nothing of what it couldn't read, and opens by itself once Allow is clicked.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `Library${phone ? ' on a phone' : ''}: while the Mac asks about the drive it says so, then opens by itself`, screen: phone ? 'status' : 'tidy', phone,
    mock: { tidy: { ...tidy, waitingFor: 'Hobbies', libraries: tidy.libraries.map((l) => ({ kind: l.kind, folder: l.folder, found: false })), checks: [], needs: [], today: [], games: undefined, podcastsFolder: undefined, drive: undefined }, tidyThen: tidy }, run: async (page) => {
      if (phone) await page.click('nav button[data-screen="tidy"]');
      await page.waitForSelector('#tidyWaiting:has-text("Waiting for the Hobbies drive")', { timeout: 5000 });
      await page.waitForSelector('#tidyWaiting:has-text("click Allow there")');
      if (await page.locator('#tidy .tidylibs, #tidy .tidyneeds, #tidy .tidyplaces, #tidy .tidystanding').count()) throw new Error('it says something of a drive it could not read');
      if (/not plugged in|Not set up|not found/i.test(await page.innerText('#tidy'))) throw new Error('it says the drive is gone');
      await assertCleanLayout(page);
      await page.waitForSelector('#tidyWaiting strong:text-is("Click Allow on your Mac")', { timeout: 14000 });
      await page.evaluate(() => { window.__MOCK.tidy = window.__MOCK.tidyThen; });
      await page.waitForSelector('#tidy .tidylibs', { timeout: 8000 });
      if (await page.locator('#tidyWaiting').count()) throw new Error('it still says it waits');
    } })),
  // Library was wholly blank until its first answer.
  { name: 'Library says Reading… from the first moment', screen: 'status', mock: { tidyNever: true }, run: async (page) => {
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidy :text("Reading…")', { timeout: 3000 });
  } },
  // A relative's Mac, Dec 25: the settings name a drive that never was there, and Library only said to plug it in.
  { name: "Library: a drive that was never here asks where the libraries live, with the Mac's own disk", screen: 'tidy',
    mock: { tidy: { ...tidy, neverHere: true, drive: undefined, libraries: tidy.libraries.map((l) => ({ ...l, found: false, last: {} })), checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)) },
      tidyDrives: [{ root: '/Users/you/Media', name: '', internal: true, free: 71e9, total: 494e9, found: [] }] }, run: async (page) => {
      const card = '#tidy .tidyplaces';
      await page.waitForSelector(`${card} .tidydrive[aria-checked="true"]:has(strong:text-is("This Mac")):has-text("No drive needed")`, { timeout: 5000 });
      await page.waitForSelector(`${card} .tidyplacenote:has-text("Downloads and photos go there too")`);
      if (await page.locator('#tidy :text("Plug in")').count()) throw new Error('it still asks for the drive');
      await assertCleanLayout(page);
      await tidyTab(page, 'Music');
      await page.click('#tidy .tidystanding button:text-is("Choose folder…")', { timeout: 3000 });
      await page.click(`${card} button:text-is("Use This Mac")`);
      await page.waitForFunction(() => (window.__MOCK.mediaRoots || [])[0] === '/Users/you/Media', null, { timeout: 3000 });
      await page.waitForSelector('#cliPanel:not([hidden]) button:text-is("Restart them")', { timeout: 5000 });
    } },
  // The drive: its name, how much is used of how much, what is free in the bar, and each library's size under it.
  { name: 'Tidy Up: the drive card names the drive and what each library takes', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    const t = await page.textContent('#tidyDrive', { timeout: 5000 });
    for (const w of ['Hobbies', '2.8 TB of 4.0 TB used', '1.2 TB', 'Movies1.4 TB', 'Music520 GB']) if (!t.includes(w)) throw new Error(`the drive card has no “${w}”: ${t}`);
    if ((await page.getAttribute('#tidyDrive [role=meter]', 'aria-label')) !== 'Hobbies: 1.2 TB free') throw new Error('the bar reads ' + await page.getAttribute('#tidyDrive [role=meter]', 'aria-label'));
  } },
  // A library whose folder is not there (the fixture's audiobooks) says so on its tab, and runs nothing until it is back.
  { name: 'Tidy Up: a library whose folder is gone says so, and runs nothing', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .notice:has-text("Audiobooks: folder not found")', { timeout: 3000 });
    if (await page.$('#tidy .fx-board button:enabled')) throw new Error('something can run on a folder that is not there');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyfilmtable', { timeout: 3000 });
    if (await page.$('#tidy .notice:has-text("folder isn\'t there")')) throw new Error('a library that is there says it is not');
    await page.click('#tidy .tidymore > button');
    if (await page.isDisabled('#tidy .tidymoremenu [role=menuitem]:text-is("Scan again")')) throw new Error('Movies cannot scan');
  } },
  // Piece 4, Where should your libraries live?: the first time it comes first;
  // after, the Inbox's Change where your libraries live… opens it. Each drive with its space and what's on it (the
  // backup drive can't be picked), each library's folder on the one picked, Another folder…, and Use it: kept, then
  // homelab fix lists the apps to restart and asks.
  ...(() => {
    const drives = [
      { root: '/Users/you/Media', name: '', internal: true, free: 128e9, total: 494e9, found: [] },
      { root: '/Volumes/Backup', name: 'Backup', internal: false, free: 1.2e12, total: 2e12, found: [], backups: true },
      { root: '/Volumes/Hobbies', name: 'Hobbies', internal: false, free: 1.2e12, total: 4e12, found: ['music', 'books', 'movies', 'tv'], current: true },
      { root: '/Volumes/New', name: 'New', internal: false, free: 3.9e12, total: 4e12, found: [] },
    ];
    const tidyPlaces = { '/Volumes/Hobbies': { root: '/Volumes/Hobbies', libraries: [
      { kind: 'music', folder: '/Volumes/Hobbies/music', found: true, items: 1204 }, { kind: 'books', folder: '/Volumes/Hobbies/Books', found: true, items: 288, calibre: true },
      { kind: 'movies', folder: '/Volumes/Hobbies/movies', found: true, items: 352 }, { kind: 'tv', folder: '/Volumes/Hobbies/tv', found: true, items: 61 },
      { kind: 'audiobooks', folder: '/Volumes/Hobbies/audiobooks', found: false, items: 0 }] } };
    const none = { ...tidy, libraries: tidy.libraries.map((l) => ({ ...l, found: false })), checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: true } : c)) };
    return [
      { name: 'Tidy Up: Change where your libraries live picks a drive, and restarts the apps after asking', screen: 'tidy', mock: { tidyDrives: drives, tidyPlaces }, run: async (page) => {
        await tidyTab(page, 'Inbox');
        await page.click('#tidy .tidyfoldersbtn');
        await page.waitForSelector('#tidy .tidyinbox li:has(strong:text-is("Your libraries")) [title]:text-is("Hobbies")', { timeout: 5000 });
        await page.click('#tidy .tidyinbox button[aria-label="Change where your libraries live"]');
        const card = '#tidy .tidyplaces';
        await page.waitForSelector(`${card} .tidydrive[aria-checked="true"]:has(strong:text-is("Hobbies")):has-text("Your libraries are here now")`, { timeout: 5000 });
        await page.waitForSelector(`${card} li:has(strong:text-is("Books")):has-text("/Volumes/Hobbies/Books · a Calibre library, 288 authors")`, { timeout: 3000 });
        await page.waitForSelector(`${card} li:has(strong:text-is("Music")):has-text("found 1,204 artists")`, { timeout: 3000 });
        if (!await page.$(`${card} .tidydrive:has(strong:text-is("Backup"))[disabled]`)) throw new Error('the backup drive can be picked');
        if (await page.$(`${card} button:has-text("Use Hobbies")`)) throw new Error('Use on the drive they are on already');
        await page.click(`${card} .tidydrive:has(strong:text-is("New"))`);
        await page.waitForSelector(`${card} li:has(strong:text-is("Movies")):has-text("/Volumes/New/movies · new: made when the first one arrives")`, { timeout: 3000 });
        await page.click(`${card} button:text-is("Use New")`);
        await page.waitForFunction(() => (window.__MOCK.mediaRoots || []).length === 1, null, { timeout: 3000 });
        if ((await page.evaluate(() => window.__MOCK.mediaRoots))[0] !== '/Volumes/New') throw new Error('kept the wrong folder');
        await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:text-is("Use New")', { timeout: 5000 });
        await page.waitForSelector('#cliPanel button:text-is("Restart them")', { timeout: 5000 });
      } },
      // Where they live is chosen at the Mac: a phone may look at the drives, and has no Use.
      { name: 'Library on a phone: where the libraries live is only on the Mac', screen: 'status', phone: ['companion', 'can-change'], mock: { tidy, tidyDrives: drives }, run: async (page) => {
        await page.click('nav button[data-screen="tidy"]');
        await tidyTab(page, 'Inbox');
        await page.click('#tidy .tidyfoldersbtn');
        await page.click('#tidy .tidyinbox button[aria-label="Change where your libraries live"]');
        const card = '#tidy .tidyplaces';
        await page.click(`${card} .tidydrive:has(strong:text-is("New"))`);
        await page.waitForSelector(`${card} .tidyplacego .hostonly:text-is("Only on the Mac")`, { timeout: 5000 });
        if (await page.$(`${card} button:text-is("Use New")`)) throw new Error('a phone still has Use');
        await assertCleanLayout(page);
      } },
      // A missing folder's fix is at the Mac too, so a phone has no button that ends there.
      { name: 'Library on a phone: a folder that is gone says Only on the Mac, with no Choose another', screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy, tidyDrives: drives }, run: async (page) => {
        const row = page.locator('#tidyNeeds li:has-text("Audiobooks: folder not found")');
        await row.waitFor({ timeout: 5000 });
        if ((await row.locator('.hostonly').textContent()) !== 'Only on the Mac') throw new Error('the row says ' + await row.textContent());
        if (await page.locator('#tidy button:has-text("Choose another")').count()) throw new Error('Overview still offers Choose another');
        await assertCleanLayout(page);
        await tidyTab(page, 'Audiobooks');
        await page.waitForSelector('#tidy .tidystanding .hostonly:text-is("Choose another · Only on the Mac")', { timeout: 5000 });
        if (await page.locator('#tidy button:has-text("Choose another")').count()) throw new Error('its own page still offers Choose another');
        await assertCleanLayout(page);
      } },
      { name: 'Tidy Up: the first time, Where should your libraries live? comes first, on the roomiest drive', screen: 'tidy', mock: { tidy: none, tidyDrives: drives.map((x) => ({ ...x, found: [], current: false })), pickMediaFolder: '/Volumes/NAS/Media' }, run: async (page) => {
        const card = '#tidy .tidyplaces';
        await page.waitForSelector(`${card} h2:text-is("Where should your libraries live?")`, { timeout: 5000 });
        if (await page.$('#tidy .tidyinbox') || await page.$(`${card} button:text-is("Cancel")`)) throw new Error('the first time, something else first');
        await page.waitForSelector(`${card} .tidydrive[aria-checked="true"]:has(strong:text-is("New"))`, { timeout: 3000 });
        await page.click(`${card} .tidydrive:has(strong:text-is("Another folder…"))`);
        await page.waitForSelector(`${card} .tidydrive[aria-checked="true"]:has(strong:text-is("Media")):has-text("A folder you chose")`, { timeout: 3000 });
        await page.waitForSelector(`${card} button:text-is("Use Media")`, { timeout: 3000 });
      } },
    ];
  })(),
  // Library audit L3: a library whose folder is gone from a drive that's plugged in says so, with Choose another (where the
  // libraries live); one whose
  // drive is unplugged says that. It said "its drive isn't plugged in" of both, beside the drive's card saying it was.
  { name: "Library: a folder gone from a plugged-in drive says so, with Choose another", screen: 'tidy', run: async (page) => {
    // Said in a few words, the folder under them; that its drive is plugged in is behind ⓘ (Library audit L14).
    const row = page.locator('#tidy .tidyneeds li:has(strong:text-is("Audiobooks: folder not found"))');
    await row.first().waitFor({ timeout: 5000 });
    if (await page.locator('#tidy :text("drive not plugged in")').count()) throw new Error('it says the drive is unplugged, with the drive plugged in');
    await row.first().locator('.tidyhint').click();
    await row.first().locator('[role=tooltip]').waitFor({ state: 'visible', timeout: 3000 });
    if ((await row.first().locator('[role=tooltip]').textContent()) !== 'Its drive is plugged in: moved or renamed?') throw new Error('ⓘ says ' + (await row.first().locator('[role=tooltip]').textContent()));
    if (await page.$('#tidy .tidyplaces')) throw new Error('where the libraries live shows before Choose another is pressed');
    await row.first().locator('button:has-text("Choose another")').click();
    await page.waitForSelector('#tidy .tidyplaces h2:text-is("Where should your libraries live?")', { timeout: 5000 });
    await tidyTab(page, 'Audiobooks');
    const notice = page.locator('#tidy .notice:has(strong:has-text("Audiobooks: folder not found"))');
    const choose = notice.locator('button:has-text("Choose another")');
    await choose.waitFor({ timeout: 5000 });
    // The folder alone under it; the sentence that was there is gone.
    if ((await notice.locator('.muted').textContent()) !== '/Volumes/Hobbies/audiobooks') throw new Error('under it: ' + (await notice.locator('.muted').textContent()));
    if (await notice.locator(':text("could not be found")').count()) throw new Error('the long sentence is still on the notice');
    await page.mouse.move(0, 0);
    await notice.locator('.tidyhint').click();
    await notice.locator('[role=tooltip]').waitFor({ state: 'visible', timeout: 3000 });
    if ((await notice.locator('[role=tooltip]').textContent()) !== "Its drive is plugged in: moved or renamed? Nothing here runs until it's found.") throw new Error('ⓘ says ' + (await notice.locator('[role=tooltip]').textContent()));
    // Its notice says it all: no card of "Plug in its drive…" or "Nothing yet" below it (Library audit L5).
    const cards = await page.$$eval('#tidy .fx-board .fx-widget h2', (hs) => hs.map((h) => h.firstChild.textContent.trim()));
    if (cards.length) throw new Error('empty cards below the notice: ' + cards.join(', '));
    await choose.click();
    await page.waitForSelector('#tidy .tidyplaces h2:text-is("Where should your libraries live?")', { timeout: 5000 });
  } },
  { name: "Library: a library whose drive is unplugged says its drive, not its folder", screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)), libraries: tidy.libraries.map((l) => ({ ...l, found: false, notSetUp: false })),
    // The Mac never says Not set up of a library, Games or Podcasts, on a drive that's away (internal/library's notSetUp).
    games: { ...tidy.games, found: false, platforms: [], games: 0 }, podcastsFolder: { ...tidy.podcastsFolder, found: false, podcasts: 0, episodes: 0, size: 0 } } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs .ovli', { timeout: 5000 });
    const facts = await page.$$eval('#tidy .tidylibs .ovli', (ls) => ls.map((l) => l.querySelector('.tidyaway')?.textContent || '(none)'));
    if (facts.some((f) => f !== 'Drive not plugged in')) throw new Error('the libraries: ' + facts.join(' | '));
    // An unplugged drive has no bar (nothing to measure), and no count stands in for files it can't see.
    if (await page.locator('#tidyDrive').count()) throw new Error('a drive bar for a drive that is away');
    if (await page.locator('#tidy .tidylibs .ovname .muted').count()) throw new Error('a file count for a library that is away');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .notice:has(strong:has-text("Movies: drive not plugged in")) .muted:text-is("/Volumes/Hobbies/movies")', { timeout: 5000 });
  } },
  { name: "Library in a narrow window: a table's names are readable", screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    for (const [tab, cls] of [['Podcasts', 'podcast'], ['Books', 'book']]) {
      await tidyTab(page, tab);
      await page.setViewportSize({ width: 720, height: 640 });
      const first = await page.waitForSelector(`#tidy .tidy${cls}table .tidytr:not(.tidythead) .t`, { timeout: 5000 });
      const w = (await first.boundingBox()).width;
      if (w < 110) throw new Error(`${tab}: a name has ${Math.round(w)} px`);
      await assertCleanLayout(page);
      await page.setViewportSize({ width: 1280, height: 800 });
    }
  } },
  { name: 'Library on a phone, on its side and on the smallest: nothing prints over a name', screen: 'tidy', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 844, height: 390 });
    await page.waitForSelector('#tidy .tidylibs .tidyaway', { timeout: 5000 });
    const over = await page.$$eval('#tidy .tidylibs .ovrow:has(.tidyaway)', (rows) => rows.filter((r) => {
      const range = document.createRange(); range.selectNodeContents(r.querySelector('strong'));
      const a = range.getBoundingClientRect(), b = r.querySelector('.tidyaway').getBoundingClientRect();
      return a.right > b.left && a.left < b.right && a.bottom > b.top + 1 && a.top < b.bottom - 1;
    }).map((r) => r.textContent));
    if (over.length) throw new Error('printed over the name: ' + over.join(', '));
    await page.setViewportSize({ width: 390, height: 844 });
    await tidyTab(page, 'Movies');
    // Only on the Mac is said once, over the rows it covers and after the rest, never on a row; Shrink's gain leaves its name room.
    const away = '#tidyTodoRows .tidygroup:has(h3:text-is("Only on the Mac"))';
    await page.waitForSelector(away, { timeout: 5000 });
    if (await page.locator(away).count() !== 1 || await page.locator('#tidyTodoRows .hostonly').count()) throw new Error('Only on the Mac is said more than once');
    if (await page.locator(`${away} ~ li button:not(.tidyhint, .helptip)`).count()) throw new Error('a button under Only on the Mac');
    if (!(await page.locator(`${away} ~ li .tidygain`).count())) throw new Error("Shrink's gain isn't under Only on the Mac");
    const squeezed = await page.$$eval('#tidyTodoRows .boxrow:has(.tidygain)', (rows) => rows.map((r) => [r.querySelector('.boxname'), r.querySelector('.boxend')].map((e) => e.getBoundingClientRect())).filter(([n, e]) => n.width < 200 || e.top < n.bottom - 1).length);
    if (squeezed) throw new Error('what a job frees squeezes its name');
    await page.setViewportSize({ width: 320, height: 568 });
    await page.waitForSelector(away, { timeout: 5000 });
    // Whatever the time is as this runs: a long one ran off the edge, a short one didn't (Dec 25).
    await page.$$eval('#tidyDoneRows .tidywhen', (all) => { if (!all.length) throw new Error('no time in Recently done'); for (const e of all) e.textContent = '10:58 PM'; });
    await assertCleanLayout(page);
  } },
];
