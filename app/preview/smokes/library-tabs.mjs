// Library's smokes for each library's tab: Music (lyrics, genres, its steps), Movies and TV (duplicates, Shrinking,
// missing episodes), Books (the review), Audiobooks (Merge, the match through Audiobookshelf), Podcasts, and Comics.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { status } from '../fixtures/home.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { absMatched, absTidy, comicsBooks, comicsChecked, comicsNoTagger, comicsFiled, comicsLeft, comicsNoKey, comicsUnchecked, gamesBiosTidy, gamesCut, gamesFiled, gamesNeat, gamesOld, gamesToFile, gamesUnseen, podsBehind, podsDown, podsUp, shrinking, tidy, tidyAway, tidyRun } from '../fixtures/library.mjs';
import { mirrorMock } from '../fixtures/mirror.mjs';
import { shrinkShot, tidyItem, tidyTab } from '../fixtures/steps-library.mjs';

export const libraryTabsSmokes = [
  // A section opened as far down as the one before it was scrolled (Dec 26): it is at its top, and stays there; Back finds
  // the one before where it was left.
  { name: 'Library: a section opens at its top, and Back finds the one before where it was', screen: 'tidy', run: async (page) => {
    const top = () => page.evaluate(() => Math.round(document.querySelector('main').scrollTop));
    // Its place through the next second: what is drawn a moment later moves it neither.
    const stays = async (want, what) => { for (let i = 0; i < 8; i++) { const at = await top(); if (Math.abs(at - want) > 1) throw new Error(`${what} is ${at}px down, not ${want}`); await page.waitForTimeout(120); } };
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    await page.waitForTimeout(500);
    await page.evaluate(() => { document.querySelector('main').scrollTop = 200; });
    await page.waitForTimeout(300);
    const left = await top();
    if (left < 150) throw new Error(`only scrolls to ${left}: the case proves nothing`);
    await tidyTab(page, 'Music');
    await stays(0, 'Music');
    await page.evaluate(() => window.dispatchEvent(new MouseEvent('mouseup', { button: 3, bubbles: true, cancelable: true })));
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    await page.waitForTimeout(300);
    await stays(left, 'the page Back went to');
  } },
  // Songs that changed on the drive by themselves: one line, the songs behind its button, and saying they play.
  ...[1280, 1024].map((w) => ({ name: `Music: damaged songs are said at ${w}`, screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, damaged: ['Radiohead/OK Computer/02 Paranoid Android.flac', 'Nas/Illmatic/05 Halftime.flac'] } : l)) } }, run: async (page) => {
    await page.setViewportSize({ width: w, height: w === 1280 ? 800 : 720 });
    const row = page.locator('#tidy *:has(> *):has(button:text-is("Look…"))').filter({ hasText: '2 songs may be damaged' }).last();
    await row.waitFor({ timeout: 5000 });
    if (!/02 Paranoid Android, 05 Halftime/.test(await row.textContent())) throw new Error('row: ' + await row.textContent());
    const pic = async (n) => { if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/hurt-${n}-${w}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };
    const under = await row.evaluate((r) => { let e = r; while (e && !/^(Blocked|Needs a look|Can be tidier)$/.test(e.previousElementSibling?.textContent || '')) e = e.previousElementSibling || e.parentElement; return e?.previousElementSibling?.textContent; });
    if (under !== 'Needs a look') throw new Error('it sits under ' + under);
    await assertCleanLayout(page); await pic('row');
    await row.getByRole('button', { name: 'Look…' }).click();
    await page.getByRole('button', { name: 'They play fine' }).waitFor({ timeout: 5000 });
    await assertCleanLayout(page); await pic('sheet');
    await page.evaluate(() => { const was = window.go.main.App.TidyRun; window.go.main.App.TidyRun = (...a) => { window.__MOCK.ran = a.slice(0, 2).join(' '); return was(...a); }; });
    await page.getByRole('button', { name: 'They play fine' }).click();
    await page.waitForFunction(() => window.__MOCK.ran === 'music fine', null, { timeout: 5000 });
  } })),
  // Comics without Comic Vine's key (the owner, Dec 24: "There's also just no where to add in my ComicVine key"): the one
  // row takes it, on the Mac and on an iPad, says a wrong one, and checks the comics once it's right. Nothing else is
  // offered, and nobody is sent to Settings.
  ...[['the Mac', undefined, [[1280, 800], [1024, 720]]], ['an iPad', ['companion', 'can-change'], [[1210, 834], [834, 1210]]], ['an iPhone', ['companion', 'can-change'], [[390, 844]]]].map(([where, phone, sizes]) => (
    { name: `Tidy Up: Comic Vine's key is added on the Comics page, on ${where}`, screen: 'tidy', phone, mock: { tidy: comicsNoKey }, run: async (page) => {
      const small = sizes[0][0] < 700;
      if (small) await page.waitForSelector('#tidy .tidytabs .sidedropbtn');
      await page.setViewportSize({ width: sizes[0][0], height: sizes[0][1] });
      if (small) { await page.click('#tidy .tidytabs .sidedropbtn'); await page.click('#tidy .tidytabs [data-key="comics"]'); } else await tidyTab(page, 'Comics');
      await page.click('#tidy li:has-text("Add a Comic Vine key") button:text-is("Add key…")', { timeout: 5000 });
      const sheet = page.locator('#comicKeySheet');
      await sheet.waitFor({ timeout: 5000 });
      if (await page.locator('#settings.active').count()) throw new Error('sent to Settings');
      const paste = (text) => page.evaluate((t) => { const d = new DataTransfer(); d.setData('text', t); document.querySelector('#comicKeySheet .askstart').dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true })); }, text);
      await paste('a bad key');
      await page.waitForSelector('#comicKeySheet [role="alert"]:has-text("didn\'t accept this key")', { timeout: 5000 });
      for (const [w, h] of sizes) { await page.setViewportSize({ width: w, height: h }); await page.waitForTimeout(400); await assertCleanLayout(page); if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/addkey-${w}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); }
      await paste('0123456789abcdef0123456789abcdef01234567');
      await sheet.waitFor({ state: 'hidden', timeout: 5000 });
      if (await page.locator('#tidy li:has-text("Add a Comic Vine key")').count()) throw new Error('still asks for the key');
      const { ran, keys } = await page.evaluate(() => ({ ran: (window.__MOCK.tidyRuns || []).map((r) => r.join ? r.join(' ') : JSON.stringify(r)), keys: window.__MOCK.comicKeys.length }));
      if (keys !== 2 || !ran.some((r) => /comics.*scan/.test(r))) throw new Error(`pasted ${keys} times, ran ${ran}`);
    } })),
  // The owner, Dec 24: "I added in my key and it's not syncing". A key Comic Vine refuses is said, with the way to it.
  { name: "Tidy Up: a key Comic Vine refuses is said, and where it is changed", screen: 'tidy', phone: ['companion', 'can-change'], mock: { tidy: comicsUnchecked, tidyFails: { 'comics scan': "Comic Vine didn't accept your key. Copy it again into Settings › Comic Vine. Nothing was changed." },
    tidyItems: { comics: [{ id: 'DC/Batman (2016)', title: 'Batman (2016)', sub: 'DC · 12 issues', issues: 12, size: 9e8, added: 1 }] } }, run: async (page) => {
    await page.setViewportSize({ width: 1210, height: 834 }); // an iPad
    await tidyTab(page, 'Comics');
    await page.click('#tidy li:has-text("Check your comics against Comic Vine") button:text-is("Check")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob:has-text("Comic Vine didn\'t accept your key")', { timeout: 5000 });
    if (await page.isVisible('#tidyJob:has-text("answered 401")') || await page.isVisible('#tidyJob :text("isn\'t answering")')) throw new Error(await page.innerText('#tidyJob'));
    await page.waitForSelector('#tidy .tidytr:has-text("Batman (2016)"):has-text("DC"):has-text("12 issues")', { timeout: 5000 });
    for (const [w, h] of [[1210, 834], [1280, 800], [1024, 720], [390, 844]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/comickey-${w}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); }
    // Put right from here too: nobody is sent to the computer for it.
    if (await page.isVisible('#tidyJob:has-text("Keys are changed on the homelab\'s computer")')) throw new Error('sent to the computer');
    await page.click('#tidyJob button:text-is("Change key…")');
    await page.waitForSelector('#comicKeySheet', { state: 'visible', timeout: 5000 });
  } },
  { name: "Tidy Up: a key Comic Vine refuses, on the Mac: Change key takes a new one", screen: 'tidy', mock: { tidy: comicsUnchecked, tidyFails: { 'comics scan': "Comic Vine didn't accept your key. Copy it again into Settings › Comic Vine. Nothing was changed." } }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.click('#tidy li:has-text("Check your comics against Comic Vine") button:text-is("Check")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob button:text-is("Change key…")', { timeout: 5000 });
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    const [mark, head] = await page.$$eval('#tidyJob .jobicon, #tidyJob .jobhead', (es) => es.map((e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; }));
    if (Math.abs(mark - head) > 2) throw new Error(`the title is ${head - mark}px off its mark`);
    await page.click('#tidyJob button:text-is("Change key…")');
    await page.waitForSelector('#comicKeySheet', { state: 'visible', timeout: 5000 });
  } },
  // Checked: File N comics asks first, then runs comics file --apply; what needs a look says why; Comic Vine's link back.
  { name: 'Tidy Up: Comics files what the check matched, after a yes, and says what needs a look', screen: 'tidy', mock: { tidy: comicsChecked }, run: async (page) => {
    await tidyTab(page, 'Comics');
    const looks = await page.textContent('#tidy li:has-text("4 comics need a look")', { timeout: 5000 });
    if (!looks.includes('Watchman #1: series differs · Saga #99: no such issue · Batman #404: several series · and\u00a01\u00a0more')) throw new Error('the row says ' + looks);
    if (!(await page.$('#tidy .tidycredit a:text-is("Comic Vine")'))) throw new Error("no link back to Comic Vine");
    if (await page.$('#tidy li:has-text("Check your comics against Comic Vine")')) throw new Error('the first check is still offered');
    await page.click('#tidy li:has-text("File 196 comics") button:text-is("File…")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("File 196 comics?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("File them")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['comics', 'file', ['--apply'], true])) throw new Error(JSON.stringify(runs));
  } },
  // Without ComicTagger: nothing to install, and the filing is offered all the same.
  { name: 'Tidy Up: Comics are filed without ComicTagger, and nothing says to install it', screen: 'tidy', mock: { tidy: comicsNoTagger }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.waitForSelector('#tidy li:has-text("File 196 comics") button:text-is("File…")', { timeout: 5000 });
    const text = await page.textContent('#tidy');
    if (/ComicTagger|pipx|Terminal/.test(text)) throw new Error('the page still asks for ComicTagger');
  } },
  // Forty of one series are one thing to look at.
  { name: 'Tidy Up: Comics that need a look are said once a series', screen: 'tidy', mock: { tidy: comicsBooks }, run: async (page) => {
    await tidyTab(page, 'Comics');
    const looks = await page.textContent('#tidy li:has-text("48 comics need a look")', { timeout: 5000 });
    if (!looks.includes('Batman (41): collected edition · Saga #99: no such issue · Untitled scan (4): no issue number · and\u00a01\u00a0more')) throw new Error('the row says ' + looks);
  } },
  // Some left for the next hour: Carry on checks again; File is offered for what's matched so far.
  { name: 'Tidy Up: Comics carries on checking what Comic Vine had no time for', screen: 'tidy', mock: { tidy: comicsLeft }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.click('#tidy li:has-text("60 comics left to check") button:text-is("Carry on")', { timeout: 5000 });
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['comics', 'scan', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // Filed: nothing more to file until the next check; Undo in Recently done asks, then runs comics undo --apply.
  { name: 'Tidy Up: Comics filed offers no second filing, and Undo puts them back after a yes', screen: 'tidy', mock: { tidy: comicsFiled }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.click('#tidy .tidydone li:has-text("Comics filed") button:text-is("Undo")', { timeout: 5000 });
    if (await page.$('#tidy li:has-text("File 196 comics")')) throw new Error('File is offered again after filing');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the comics back?")', { timeout: 5000 });
    await page.click('#tidySheet button:text-is("Put them back")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['comics', 'undo', ['--apply'], true])) throw new Error(JSON.stringify(runs));
  } },
  // On the web page: the filing and its Undo are the Mac's (rule 6): File says so, and Recently done has no Undo.
  { name: 'The web page: Comics files and undoes on the Mac only', screen: 'status', phone: ['companion', 'can-change'], mock: { tidy: comicsFiled }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.click('nav button[data-screen="tidy"]', { timeout: 8000 });
    await tidyTab(page, 'Comics');
    await page.waitForSelector('#tidy .tidydone li:has-text("Comics filed")', { timeout: 5000 });
    if (await page.$('#tidy .tidydone li:has-text("Comics filed") button:text-is("Undo")')) throw new Error('Undo on the web page');
  } },
  // A homelab with no comics folder (no Komga, no Kavita) isn't asked about one on Overview.
  { name: 'Tidy Up: no comics folder, never used, asks nothing on Overview', screen: 'tidy', mock: { tidy }, run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs .ovli[data-kind="comics"]', { timeout: 5000 });
    const asked = page.locator('#tidy li:has-text("Comics: folder not found")');
    if (await asked.count()) throw new Error('Overview asks about a comics folder that was never there: ' + (await asked.first().innerText()));
  } },
  // L2: with Audiobookshelf set up, Audiobooks offers a match; it runs from any device that may make changes.
  { name: 'Tidy Up: Audiobooks offers to match through Audiobookshelf', screen: 'tidy', mock: { tidy: absTidy(null) }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    const row = '#tidy .tidyneeds li:has-text("Match titles, authors and covers")';
    await page.waitForSelector(row, { timeout: 3000 });
    await page.click(`${row} .tidyhint`);
    const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
    await tip.waitFor({ state: 'visible', timeout: 3000 });
    if ((await tip.textContent()) !== 'Through Audiobookshelf. Undo puts them back.') throw new Error('ⓘ says ' + (await tip.textContent()));
    await page.click(`${row} button:text-is("Match")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['audiobooks', 'match', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // Without Audiobookshelf set up (no podcasts looked at), nothing to match through: no row.
  { name: 'Tidy Up: Audiobooks offers no match without Audiobookshelf', screen: 'tidy', mock: { tidy: { ...absTidy(null), podcasts: undefined } }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("are one file each")', { timeout: 3000 });
    if (await page.$('#tidy li:has-text("Match titles")')) throw new Error('a match is offered with no Audiobookshelf');
  } },
  // After a match: the books it wasn't sure of, each with why, in place of the offer; Match again is the quiet button.
  { name: 'Tidy Up: Audiobooks lists the books it could not match, with why', screen: 'tidy', mock: { tidy: absMatched }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    const row = '#tidy .tidyneeds li:has-text("4 books need a look")';
    const t = await page.textContent(row, { timeout: 3000 });
    if (!t.includes('Leviathan Wakes: title differs · The Hobbit: author differs · Untitled 03: no match · and\u00a01\u00a0more')) throw new Error('the row says ' + t);
    if (await page.$('#tidy li:has-text("Match titles, authors and covers")')) throw new Error('the first offer stayed after the match');
    if (!(await page.$(`${row} button:text-is("Match again")`))) throw new Error('no Match again');
  } },
  // Undo on the match asks first, then puts the books back.
  { name: 'Tidy Up: Undo on the audiobook match asks first, then puts the books back', screen: 'tidy', mock: { tidy: absMatched }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.click('#tidy .tidydone li:has-text("Audiobooks matched") button:text-is("Undo")', { timeout: 3000 });
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Undo the last match?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Undo")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['audiobooks', 'undo', [], true])) throw new Error(JSON.stringify(runs));
  } },
  // On the web page the match line shows, without Undo (every Undo is the Mac's); Match again still runs.
  { name: 'The web page: the audiobook match line has no Undo', screen: 'status', phone: ['companion', 'can-change'], mock: { tidy: absMatched }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.click('nav button[data-screen="tidy"]', { timeout: 8000 });
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidydone li:has-text("Audiobooks matched")', { timeout: 3000 });
    if (await page.$('#tidy .tidydone li:has-text("Audiobooks matched") button')) throw new Error('Undo is on the web page');
    if (!(await page.$('#tidy .tidyneeds li:has-text("4 books need a look") button:text-is("Match again")'))) throw new Error('Match again is not on the web page');
  } },
  // A genre count that found nothing says what it counted and why (no Jellyfin key, no .nfo files), with Count again,
  // not the first ask as if nothing ran.
  { name: 'Tidy Up: a genre count with nothing to read says why', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, 'genre-counts': tidyRun('genre-counts', 1, { items: 4, genres: {}, unplaced: 4, source: 'nowhere yet',
      why: "Jellyfin's API key isn't set: make one in Jellyfin › Dashboard › API Keys, and put it in Settings › Jellyfin (Jellyfin API key); and none has an .nfo file beside it" }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    // A row in To do: how many were read, why behind ⓘ (not a paragraph), Count again and the key's field a click away.
    const box = '#tidyTodo li:has(strong:has-text("No genres in 4 films"))';
    await page.waitForSelector(`${box} button:text-is("Count again")`, { timeout: 5000 });
    await page.click(`${box} .tidyhint`);
    const tip = page.locator(`${box} .tidyhint [role=tooltip]`);
    await tip.waitFor({ state: 'visible', timeout: 3000 });
    if (!(await tip.textContent()).includes('Jellyfin › Dashboard › API Keys')) throw new Error('ⓘ says ' + await tip.textContent());
    if (await page.locator(`${box} .boxsub`).count()) throw new Error('the why is a line under the row');
    await page.mouse.move(0, 0);
    await page.click(`${box} button:text-is("Count again")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'movies' && r[1] === 'genre-counts'), null, { timeout: 5000 });
    // The key's own field, one click away: Settings opens on Jellyfin's page at it.
    await page.click(`${box} button:text-is("Add Jellyfin’s API key")`);
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForFunction(() => document.getElementById('setting-JELLYFIN_API_KEY')?.checkVisibility(), null, { timeout: 3000 })
      .catch(() => { throw new Error('Settings did not open at the Jellyfin API key'); });
  } },
  // Lyrics: the card says what came of every song, the ones that kept theirs on grey lines; Overview counts only the songs
  // still worth asking LRCLIB about, and says how many it had nothing for.
  { name: 'Tidy Up: lyrics say what came of every song, and Music counts only those still to ask', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 9120, plain: 2210, none: 40, not_found: 2362, instrumental: 200 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'ok', text: 'Lyrics added to 3,348 songs; 1,181 plain ones replaced by time-synced' }, { type: 'note', text: '2,362 aren’t on LRCLIB yet: asked again in a month' },
      { type: 'note', text: '200 are instrumentals' }, { type: 'result', action: 'lyrics', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    const row = '#tidy .tidyneeds li:has-text("could get lyrics")';
    await page.waitForSelector(row, { timeout: 5000 });
    const text = await page.textContent(row);
    if (!text.includes('40 songs could get lyrics') || !text.includes('2,362 songs without online lyrics yet')) throw new Error('the row says ' + text);
    await page.click(`${row} button:text-is("Add lyrics")`);
    await page.waitForSelector('#tidyJob h2:text-is("Lyrics added to 3,348 songs; 1,181 plain ones replaced by time-synced")', { timeout: 5000 });
    // The card says what changed; its lines aren't listed under it any more (the owner, Dec 21: no log).
    if (await page.locator('#tidyJob .tidylines, #tidyJob details, #tidyJob pre').count()) throw new Error('a log on the card');
  } },
  // A library's genres narrow its table (the owner: no line of their own): All genres, then each with how many.
  { name: 'Tidy Up: a library’s genres narrow its table, with no Genres line and no chart', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenre, #tidyGenres').count()) throw new Error('genres on the front page');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidygenre', { timeout: 5000 });
    const opts = await page.$$eval('#tidy .tidygenre option', (os) => os.map((o) => o.textContent));
    if (opts.length !== 9 || opts[0] !== 'All genres' || opts[1] !== 'Drama (5)') throw new Error('genres: ' + JSON.stringify(opts));
    await page.selectOption('#tidy .tidygenre', 'genre:Drama');
    await page.waitForFunction(() => document.querySelectorAll('#tidy .tidyfilmtable .tidytr[title]').length === 5, null, { timeout: 3000 });
    if (await page.locator('#tidyGenres, #tidy .tidygenres, #tidy .tidygenrelist').count()) throw new Error('the Genres line or its chart is still there');
    // Each library starts with every genre.
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidytvtable .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenre').count()) throw new Error('a genre filter on TV, whose genres were never counted');
  } },
  // Beside them, what else its films are: their picture, no cover, one that won't open; with a genre too, and put back.
  ...[['on the Mac', {}], ['on a phone', { phone: ['companion', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Library: Show narrows the films by picture, cover and what won’t open ${where}`, screen: small ? 'status' : 'tidy', ...o, run: async (page) => {
      if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]', { timeout: 8000 }); await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 }); }
      await tidyTab(page, 'Movies');
      const show = '#tidy .tidyalbumsbar select[aria-label="Show"]', rows = '#tidy .tidyfilmtable .tidytr[title]';
      await page.waitForSelector(show, { timeout: 5000 });
      const opts = await page.$$eval(show + ' option', (os) => os.map((x) => x.textContent));
      if (opts[0] !== 'All films' || !['4K', '1080p', 'No cover', 'Won\'t open (1)'].every((w) => opts.some((x) => x.startsWith(w))) || opts.some((x) => /lyrics|episodes|shrink|smaller/i.test(x))) throw new Error('offered: ' + JSON.stringify(opts));
      const said = Number(opts.find((x) => x.startsWith('4K')).match(/\((\d+)\)/)[1]);
      await page.selectOption(show, 'quality:4K');
      await page.waitForFunction(([r, n]) => document.querySelectorAll(r).length === n && [...document.querySelectorAll(r)].every((x) => x.textContent.includes('4K')), [rows, said], { timeout: 3000 });
      await page.selectOption('#tidy .tidygenre', 'genre:Drama');
      await page.waitForFunction(([r, n]) => document.querySelectorAll(r).length < n, [rows, said], { timeout: 3000 });
      if ((await page.inputValue(show)) !== 'quality:4K') throw new Error('a genre dropped the picture');
      await page.selectOption('#tidy .tidygenre', '');
      await page.selectOption(show, 'unreadable');
      await page.waitForFunction((r) => document.querySelectorAll(r).length === 1 && /Won't open/.test(document.querySelector(r + ' .warn')?.textContent || ''), rows, { timeout: 3000 });
      // Not watched: what could go first, so the biggest are on top.
      const never = Number((opts.find((x) => x.startsWith('Not watched')) || '').match(/\((\d+)\)/)?.[1]);
      await page.selectOption(show, 'unwatched');
      await page.waitForFunction(([r, n]) => document.querySelectorAll(r).length === n, [rows, never], { timeout: 3000 });
      if (!small && (await page.getAttribute('#tidy .tidyfilmtable [role=columnheader]:has-text("Size")', 'aria-sort')) !== 'descending') throw new Error('Not watched is not the biggest first');
      const sizes = await page.$$eval(rows + ' > .r', (es) => es.map((e) => e.textContent.match(/^([\d.]+) (GB|MB)$/)).filter(Boolean).map((m) => m[1] * (m[2] === 'GB' ? 1000 : 1)));
      if (sizes.length !== never || sizes.some((x, i) => i && x > sizes[i - 1])) throw new Error('not the biggest first: ' + sizes.join(', '));
      await page.selectOption(show, '');
      await page.waitForFunction((r) => document.querySelectorAll(r).length === 40, rows, { timeout: 3000 });
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (wide > 0) throw new Error(`the page scrolls sideways by ${wide}`);
      const cut = await page.$$eval(rows + ' > .r', (es) => es.filter((e) => e.offsetWidth && e.scrollWidth > e.clientWidth).map((e) => e.textContent));
      if (cut.length) throw new Error('cut short: ' + cut.slice(0, 3).join(', '));
    } })),
  // On a phone every library's table names its things: a podcast's row once had three figures and no name.
  { name: 'Library: every table on a phone has room for the names', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]', { timeout: 8000 });
    await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 });
    for (const [tab, table] of [['Music', 'music'], ['Movies', 'film'], ['TV', 'tv'], ['Books', 'book'], ['Games', 'game'], ['Podcasts', 'podcast']]) {
      await tidyTab(page, tab);
      await page.waitForSelector(`#tidy .tidy${table}table .tidytr[title]`, { timeout: 5000 });
      const r = await page.$eval(`#tidy .tidy${table}table`, (t) => ({ name: t.querySelector('.tidytr[title] .t').getBoundingClientRect().width, over: t.querySelector('.tidytable').scrollWidth - t.querySelector('.tidytable').clientWidth,
        cut: [...t.querySelectorAll('.tidytr[title] > .r, .tidythead > .r')].filter((e) => e.offsetWidth && e.scrollWidth > e.clientWidth).map((e) => e.textContent) }));
      if (r.name < 120 || r.over > 0 || r.cut.length) throw new Error(`${tab}: ${JSON.stringify(r)}`);
    }
  } },
  { name: 'Library › Games: Show narrows the games to one console, by its name', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Games');
    const show = '#tidy .tidyalbumsbar select[aria-label="Show"]', rows = '#tidy .tidygametable .tidytr[title]';
    await page.waitForSelector(show, { timeout: 5000 });
    const opts = await page.$$eval(show + ' option', (os) => os.map((o) => o.textContent));
    if (opts[0] !== 'All games' || !opts.some((o) => /^Super Nintendo \(\d+\)$/.test(o)) || opts.some((o) => /platform:|snes/.test(o))) throw new Error('offered: ' + JSON.stringify(opts));
    await page.selectOption(show, 'platform:snes');
    await page.waitForFunction((r) => { const all = [...document.querySelectorAll(r)]; return all.length && all.every((x) => x.textContent.includes('Super Nintendo')); }, rows, { timeout: 3000 });
  } },
  { name: 'Tidy Up: with no genres counted, a library’s To do counts them', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: Object.fromEntries(Object.entries(l.last).filter(([k]) => k !== 'genre-counts')) } : l)) } }, run: async (page) => {
    // Movies keeps its counted genres; TV, never counted, offers its own count in its To do.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidygenre option:text-matches("^Drama")', { state: 'attached', timeout: 3000 });
    await tidyTab(page, 'TV');
    await page.click('#tidyTodo li:has(strong:has-text("Genres not counted yet")) button:text-is("Count")', { timeout: 5000 });
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'genre-counts', [], false])) throw new Error(JSON.stringify(runs));
    // Music's page is its steps, its folds and its albums: no chart.
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 3000 });
    if (await page.locator('#tidy .tidygenres').count()) throw new Error('a genre chart on Music');
  } },
  // Genres counted before each one's was kept: the filter can't work yet, so To do offers the count once more.
  { name: 'Tidy Up: genres counted the old way are counted once more for the filter', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, 'genre-counts': tidyRun('genre-counts', 3, { items: 352, unplaced: 0, source: 'Jellyfin', genres: { Drama: 352 } }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyTodo li:has(strong:has-text("Genres not counted yet")) button:text-is("Count")', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenre').count()) throw new Error('a genre filter with nothing to narrow by');
  } },
  // Two cards in a row line up as Finances' do (L4): the same height, the same padding, the figure on the same line.
  // On the library page's shell they stand one above the other in its right column: one width, one edge, the same padding.
  // Movies in Music's shape: the shrink line, then To do and Recently done folded, one under another at one width, then the
  // films; no Genres line, no Space card.
  { name: 'Tidy Up: Movies’ folds line up, and there is no Genres line or Space card', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    const boxes = await page.$$eval('#tidy .tidyshrink, #tidyTodo, #tidyDone, #tidy .tidyfilmtable', (es) => es.map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.left), Math.round(r.width), Math.round(r.top), Math.round(r.bottom)]; }));
    if (boxes.length !== 4 || boxes.some(([l, w]) => l !== boxes[0][0] || w !== boxes[0][1])) throw new Error('not one column: ' + JSON.stringify(boxes));
    if (boxes.some(([, , t], i) => i && t < boxes[i - 1][3])) throw new Error('not one under another: ' + JSON.stringify(boxes));
    if (await page.locator('#tidyGenres, #tidy .tidyspace, #tidy .tidygenres svg, #tidy .tidyhero').count()) throw new Error('Genres, a Space card, a chart or the old header on Movies');
  } },
  // Merging audiobooks wins space back too: its row says how much, as films' Shrink does, and Needs your OK counts it.
  { name: 'Tidy Up: Merge says what it wins back, as Shrink does', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true, last: { scan: tidyRun('scan', 1, { books: 4, files: 96, bytes: 20e9, saving: 7e9, whole: 170 }) } } : l)) } }, run: async (page) => {
    await page.waitForSelector('#tidyLibraries', { timeout: 5000 });
    // Each row its own figure; no total "to win back" on the front page (the owner, Dec 20).
    if (/to win back/.test(await page.textContent('#tidy'))) throw new Error('a total to win back on the front page');
    await tidyTab(page, 'Audiobooks');
    const row = page.locator('#tidy .tidyneeds li:has-text("Merge 4 audiobooks")');
    if ((await row.locator('.tidygain').textContent({ timeout: 5000 })) !== '7 GB') throw new Error(`Merge: ${await row.textContent()}`);
  } },
  // A library not counted yet offers it on its own tab, and runs its own count.
  { name: 'Tidy Up: TV’s genres are counted from its tab', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'TV');
    const row = '#tidyTodo li:has(strong:has-text("Genres not counted yet"))';
    await page.waitForSelector(row, { timeout: 3000 });
    if (await page.locator('#tidyGenres, #tidy .tidygenre').count()) throw new Error('a genre filter with nothing counted');
    await page.click(`${row} button:text-is("Count")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'genre-counts', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // Send a book: a real file, whole and in order, to the person picked and nobody else; where it is until Calibre-Web has it;
  // and the same person next time. Pat has no Kindle, so can't be picked.
  ...[['on the Mac', {}], ['on a phone', { phone: ['companion', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Library › Books: Send a book ${where}`, screen: small ? 'status' : 'tidy', ...o, mock: { bookStates: ['waiting', 'taken'], sendDelay: 150 }, run: async (page) => {
      if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]', { timeout: 8000 }); await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 }); }
      await tidyTab(page, 'Books');
      const box = page.locator('#tidySendBook');
      await box.locator('button:text-is("Choose…")').waitFor({ timeout: 5000 });
      const buffer = Buffer.alloc((5 << 20) + 7, 'b');
      await box.locator('input[type=file]').setInputFiles({ name: 'The Left Hand of Darkness - Ursula K. Le Guin.epub', mimeType: 'application/epub+zip', buffer });
      const to = box.locator('select');
      if ((await to.inputValue()) !== 'Alex') throw new Error('first offered: ' + (await to.inputValue()));
      if (!(await to.locator('option:has-text("Pat")').isDisabled())) throw new Error('Pat can be picked with no Kindle');
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (wide > 0) throw new Error(`the page scrolls sideways by ${wide}`);
      await to.selectOption('Jordan');
      const shown = (await to.boundingBox()).width;
      if (shown < 100) throw new Error(`who it goes to is squeezed to ${Math.round(shown)}px`);
      await box.locator('button:text-is("Send")').click();
      await box.locator('[role=progressbar]').waitFor({ timeout: 3000 });
      if (await box.locator('select, button').count()) throw new Error('it can be sent twice while it goes');
      await box.locator(':text("Waiting for Calibre-Web")').waitFor({ timeout: 5000 });
      await box.locator(':text("In Calibre-Web, for Jordan")').waitFor({ timeout: 12000 });
      const sent = await page.evaluate(() => window.__MOCK.sentPieces);
      let at = 0;
      for (const p of sent) { if (p.at !== at || p.to !== 'Jordan' || p.id !== sent[0].id || p.size !== buffer.length) throw new Error('a piece: ' + JSON.stringify(p)); at += p.n; }
      if (at !== buffer.length || sent.length !== 3) throw new Error(`${sent.length} pieces, ${at} of ${buffer.length}`);
      await tidyTab(page, 'Movies'); await tidyTab(page, 'Books');
      await box.locator('input[type=file]').setInputFiles({ name: 'Next.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7') });
      if ((await to.inputValue()) !== 'Jordan') throw new Error('forgot who the last one went to');
      await to.selectOption({ label: 'Library only' });
      await box.locator('button:text-is("Send")').click();
      await box.locator(':text-is("In Calibre-Web")').waitFor({ timeout: 12000 });
      if ((await page.evaluate(() => window.__MOCK.sentPieces.at(-1).to)) !== '') throw new Error('Library only went to someone');
    } })),
  // A list's headings sort, and on a phone take a finger.
  { name: 'Library on a phone: a list’s headings are big enough to tap', screen: 'tidy', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidybooktable .tidyopen', { timeout: 5000 });
    const heads = page.locator('#tidy .tidybooktable .tidyth button:visible');
    if ((await heads.count()) < 2) throw new Error('no headings to sort by');
    for (const q of await heads.evaluateAll((l) => l.map((e) => { const r = e.getBoundingClientRect(); return [e.textContent, r.width, r.height]; }))) if (q[2] < 32 || q[1] < 32) throw new Error('too small to tap: ' + q);
    const q = await heads.last().boundingBox();
    await page.mouse.click(q.x + q.width / 2, q.y + 3);
    await page.waitForSelector('#tidy .tidybooktable .tidyth.on:has-text("Size")', { timeout: 3000 });
  } },
  // What can't be sent is said before anything goes; what fails keeps the book, to try again.
  { name: 'Library › Books: Send a book says why not, and keeps the book', screen: 'tidy', mock: { sendFails: ["The disk is full"] }, run: async (page) => {
    await tidyTab(page, 'Books');
    const box = page.locator('#tidySendBook');
    const choose = (name, buffer) => box.locator('input[type=file]').setInputFiles({ name, mimeType: 'application/octet-stream', buffer });
    await box.waitFor({ timeout: 5000 });
    await choose('run.sh', Buffer.from('#!'));
    await box.locator('[role=alert]:has-text("Only EPUB, AZW3, MOBI or PDF")').waitFor({ timeout: 3000 });
    if (await box.locator('button:text-is("Send")').count()) throw new Error('a script can be sent');
    await choose('Dune.epub', Buffer.from('PK'));
    await box.locator('button:text-is("Send")').click();
    await box.locator('[role=alert]:has-text("The disk is full")').waitFor({ timeout: 3000 });
    await box.locator('button:text-is("Send")').click();
    await box.locator(':text("In Calibre-Web, for Alex")').waitFor({ timeout: 12000 });
    if (await box.locator('[role=alert]').count()) throw new Error('still says it failed');
  } },
  // Opened for the first time since the app started, on a device that could send one before: its place is kept, so the
  // list under it stays put; and it goes if books can't be sent any more.
  ...[true, false].map((still) => ({ name: `Library › Books: Send a book keeps its place${still ? '' : ', and goes once it can’t'}`, screen: 'tidy', run: async (page) => {
    await page.evaluate(() => { localStorage.setItem('homelab.sendBook', '1'); window.go.main.App.TidyReaders = () => new Promise((yes, no) => { window.__yes = yes; window.__no = no; }); });
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidybooktable .tidyopen', { timeout: 5000 });
    await page.waitForFunction(() => window.__yes, null, { timeout: 3000 });
    const box = page.locator('#tidySendBook'), list = page.locator('#tidy .tidybooktable');
    if (!(await box.locator('button:text-is("Choose…")').isDisabled())) throw new Error('can be pressed before it is known');
    const was = (await list.boundingBox()).y;
    await page.evaluate((ok) => (ok ? window.__yes([{ name: 'Alex', ready: true }]) : window.__no(new Error('not set up'))), still);
    if (!still) { await box.waitFor({ state: 'detached', timeout: 3000 }); return; }
    await box.locator('button:text-is("Choose…"):not([disabled])').waitFor({ timeout: 3000 });
    const now = (await list.boundingBox()).y;
    if (Math.abs(now - was) > 1) throw new Error(`the list moved ${Math.round(now - was)}`);
  } })),
  // Not there until Calibre-Web can take a book.
  { name: 'Library › Books: no Send a book with no Calibre-Web for it', screen: 'tidy', mock: { noReaders: true }, run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidybooktable .tidytr', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#tidySendBook').count()) throw new Error('Send a book is offered');
  } },
  // Books says little (CLAUDE.md, Say little): genres not counted yet are three words, how they're counted behind ⓘ; and
  // no card of "Nothing yet" when nothing was done to the books (Library audit L13).
  { name: 'Books says little: genres not counted yet, and no empty Recently done', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    // Not counted yet: a To do row with Count genres, how it works behind ⓘ; no empty Genres box.
    const row = '#tidyTodo li:has(strong:has-text("Genres not counted yet"))';
    await page.waitForSelector(row, { timeout: 5000 });
    if (await page.locator('#tidyGenres, #tidy .tidygenre').count()) throw new Error('an empty genre filter on Books');
    if (await page.locator('#tidy :text("See how your books split")').count()) throw new Error('the sentence is still on the page');
    await page.click(`${row} .tidyhint`);
    const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
    await tip.waitFor({ state: 'visible', timeout: 3000 });
    if ((await tip.textContent()) !== "Each book's first tag in Calibre. Only reads Calibre's database.") throw new Error('ⓘ says ' + (await tip.textContent()));
    if (await page.locator('#tidy .tidydone').count()) throw new Error('an empty Recently done is on Books');
    // Music, with things done, keeps it.
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidydone li:has-text("Nothing went missing")', { timeout: 5000 });
  } },
  // The same film twice: a row with what the extra copies take, a sheet that names them, and the run only after the yes.
  { name: 'Tidy Up: a film in the library twice asks, then removes the extra copy', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, scan: { ...l.last.scan, result: { ...l.last.scan.result, duplicates: 2, duplicate_bytes: 13e9,
    duplicate_list: [{ keep: '/Volumes/Hobbies/movies/Heat (1995)/Heat (1995).mkv', extra: ['/Volumes/Hobbies/movies/Heat (1995)/Heat.1995.1080p.x264.mkv'], bytes: 9e9 }, { keep: '/Volumes/Hobbies/movies/Ronin (1998)/Ronin.1998.2160p.mkv', extra: ['/Volumes/Hobbies/movies/Ronin (1998)/Ronin (1998).mkv'], bytes: 4e9 }] } } } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    const row = '#tidy .tidyneeds li:has-text("2 films are in the library twice")';
    if ((await page.textContent(`${row} .tidygain`, { timeout: 3000 })).trim() !== '13 GB') throw new Error('the row does not say what the copies take: ' + (await page.textContent(row)));
    await page.click(`${row} button:text-is("Remove extras…")`);
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the extra copies in the Trash?")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet li:text-is("Heat.1995.1080p.x264.mkv goes; Heat (1995).mkv stays")', { timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Put them in the Trash")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['movies', 'dedupe', [], true])) throw new Error(JSON.stringify(runs));
  } },
  { name: 'Tidy Up: once the extra copies are gone, the row is too', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, scan: { ...l.last.scan, result: { ...l.last.scan.result, duplicates: 2, duplicate_bytes: 13e9 } }, dedupe: tidyRun('dedupe', 1, { removed: 2, freed: 13e9 }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Shrink 42 films")', { timeout: 3000 });
    if (await page.$('#tidy .tidyneeds li:has-text("in the library twice")')) throw new Error('the row stayed after the extras went');
  } },
  // The owner (Dec 21), on the copies a shrink cut short left beside their originals: keep the originals. One row with
  // what the copies take, a sheet naming them, the run only after the yes, and no row once they've gone.
  { name: 'Library: TV keeps the originals of shrinks cut short, after a yes', screen: 'tidy', mock: { folded: false, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, last: { ...l.last, scan: { at: Date.now() / 1000 - 3600, ok: true, result: { action: 'scan', ok: true, media: 'tv', files: 495, bloated: 0, leftovers: 18, leftover_bytes: 21e9, leftovers_alone: 1, leftover_list: [{ copy: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.tidy-new.mkv', original: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.mp4', bytes: 1.2e9 }] } } } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    const row = '#tidy .tidyneeds li:has-text("18 unfinished shrinks")';
    if ((await page.textContent(`${row} .tidygain`, { timeout: 5000 })).trim() !== '21 GB') throw new Error('the row does not say what the copies take: ' + (await page.textContent(row)));
    if (await page.locator('#tidy :text("tidy-new")').count()) throw new Error('a work file named on the page before the sheet');
    await page.click(`${row} button:text-is("Keep originals…")`);
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Keep the originals?")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet li:text-is("South Park S20E10.tidy-new.mkv goes; South Park S20E10.mp4 stays")', { timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Put the copies in the Trash")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'leftovers', [], true])) throw new Error(JSON.stringify(runs));
  } },
  { name: 'Library: once the unfinished copies are gone, their row is too', screen: 'tidy', mock: { folded: false, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, last: { ...l.last, scan: { at: Date.now() / 1000 - 3600, ok: true, result: { action: 'scan', ok: true, media: 'tv', files: 495, bloated: 0, leftovers: 18, leftover_bytes: 21e9, leftovers_alone: 1, leftover_list: [{ copy: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.tidy-new.mkv', original: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.mp4', bytes: 1.2e9 }] } }, leftovers: { at: Date.now() / 1000 - 60, ok: true, result: { action: 'leftovers', ok: true, removed: 18 } } } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    if (await page.locator('#tidy .tidyneeds li:has-text("unfinished shrink")').count()) throw new Error('the row stayed after the copies went');
  } },
  // Films missing from a series some of which are here: folded to a line, each a button away from Seerr.
  // A drive pulled out, then back: said over the table, and read again without leaving the page.
  { name: 'Library: a library that can’t be read is tried again', screen: 'tidy', mock: { tidyItemsError: 'the drive Media is not connected' }, run: async (page) => {
    await tidyTab(page, 'Music');
    const said = '#tidy [role=alert]:has-text("This library couldn\'t be read")';
    await page.waitForSelector(`${said}:has-text("Media is not connected")`, { timeout: 5000 });
    if (await page.locator('#tidy .tidytable :text("No albums here yet")').count()) throw new Error('it says the library is empty');
    await page.evaluate(() => { window.__MOCK.tidyItemsError = ''; });
    await page.click(`${said} button:text-is("Try again")`);
    await page.waitForSelector('#tidy .tidytable .tidytr.opens', { timeout: 5000 });
    if (await page.locator(said).count()) throw new Error('it still says it can’t be read');
  } },
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Library: Complete a set${size ? ` at ${size[0]}` : ', on a phone'}`, screen: size ? 'tidy' : 'status', ...(size ? {} : { phone: ['companion', 'can-change'] }),
    mock: { folded: true, tidySets: { requests: true, sets: [
      { name: 'The Lord of the Rings', have: 2, of: 3, missing: [{ id: 122, title: 'The Return of the King', year: 2003 }] },
      { name: 'Mad Max', have: 2, of: 4, missing: [{ id: 9355, title: 'Mad Max Beyond Thunderdome', year: 1985, asked: true }, { id: 786892, title: 'Furiosa: A Mad Max Saga', year: 2024 }] },
      // Where one asked for stands (the owner, Dec 24: "I hit request here like over an hour ago").
      { name: 'Alien', have: 1, of: 4, missing: [{ id: 679, title: 'Aliens', year: 1986, asked: true, state: 'coming' }, { id: 8077, title: 'Alien³', year: 1992, asked: true, state: 'again' }, { id: 8078, title: 'Alien Resurrection', year: 1997, asked: true, state: 'none' }] },
      ...Array.from({ length: 7 }, (_, i) => ({ name: `Series ${i + 1}`, have: 1, of: 2, missing: [{ id: 1000 + i, title: `Part ${i + 1}`, year: 2000 + i }] }))] } }, async run(page) {
    await page.setViewportSize(size ? { width: size[0], height: size[1] } : { width: 390, height: 844 });
    if (!size) { await page.click('nav button[data-screen="tidy"]'); await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 }); }
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidySets .tidyfoldhead', { timeout: 5000 });
    if ((await page.textContent('#tidySets .tidyfoldsub')).trim() !== '13 films, in 10 series') throw new Error('the folded line: ' + await page.textContent('#tidySets .tidyfoldsub'));
    if (await page.locator('#tidySets li').count()) throw new Error('its rows show while folded');
    await page.click('#tidySets .tidyfoldhead');
    const rows = await page.$$eval('#tidySets li', (ls) => ls.slice(0, 5).map((l) => l.innerText.replace(/\s+/g, ' ').trim()));
    const want = ['The Lord of the Rings · 2 of 3', 'The Return of the King 2003 Request', 'Mad Max · 2 of 4', 'Mad Max Beyond Thunderdome 1985 Requested', 'Furiosa: A Mad Max Saga 2024 Request'];
    if (JSON.stringify(rows) !== JSON.stringify(want)) throw new Error('rows: ' + JSON.stringify(rows));
    for (const [film, word] of [['Aliens', 'On the way'], ['Alien³', 'Trying again'], ['Alien Resurrection', 'Not found yet']]) {
      const row = page.locator('#tidySets li', { hasText: film }).last();
      if (!(await row.innerText()).includes(word) || await row.locator('button').count()) throw new Error(`${film}: ${await row.innerText()}`);
    }
    await page.locator('#tidySets').scrollIntoViewIfNeeded();
    await assertCleanLayout(page);
    await page.click('#tidySets button[aria-label="Request The Return of the King"]');
    await page.waitForSelector('#tidySets li:has-text("The Return of the King") :text-is("Requested")', { timeout: 5000 });
    if (await page.locator('#tidySets button[aria-label="Request The Return of the King"]').count()) throw new Error('it can be asked for twice');
    // Refused: said, and the button is still there to try again.
    await page.evaluate(() => { window.__MOCK.requestFails = "Seerr isn't running, or isn't set up yet"; });
    await page.click('#tidySets button[aria-label^="Request Furiosa"]');
    await page.waitForSelector("text=Seerr isn't running", { timeout: 5000 });
    if (!(await page.locator('#tidySets button[aria-label^="Request Furiosa"]').isEnabled())) throw new Error('a refused one is gone');
    const asked = await page.evaluate(() => window.__MOCK.tidyRequested);
    if (JSON.stringify(asked) !== '[122]') throw new Error('asked for ' + JSON.stringify(asked));
    if (await page.locator('#tidySets :text-is("Part 7")').count()) throw new Error('every series at once');
    await page.click('#tidySets button:text-is("Show all 10")');
    await page.waitForSelector('#tidySets :text-is("Part 7")', { timeout: 5000 });
  } })),
  // The numbers missing from audiobook series, folded; Find opens the series in ReadMeABook and asks for nothing itself.
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Library: Complete a series of audiobooks${size ? ` at ${size[0]}` : ', on a phone'}`, screen: size ? 'tidy' : 'status', ...(size ? {} : { phone: ['companion', 'can-change'] }),
    mock: { folded: true, tidy: absMatched, status: { ...status, apps: [...status.apps, { id: 'readmeabook', name: 'ReadMeABook', state: 'running', url: 'http://localhost:3030' }] }, tidyGaps: { find: true, books: 16, series: [
      { id: 'a', name: 'River Saga', missing: '3' }, { id: 'b', name: 'The Long and Winding Chronicles of the Harbor at the End of the World', missing: '2, 5–8, 11' },
      ...Array.from({ length: 9 }, (_, i) => ({ id: 's' + i, name: `Series ${i + 1}`, missing: '1' }))] } }, async run(page) {
    await page.setViewportSize(size ? { width: size[0], height: size[1] } : { width: 390, height: 844 });
    if (!size) { await page.click('nav button[data-screen="tidy"]'); await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 }); }
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidyGaps .tidyfoldhead', { timeout: 5000 });
    if ((await page.textContent('#tidyGaps .tidyfoldsub')).trim() !== '16 books, in 11 series') throw new Error('the folded line: ' + await page.textContent('#tidyGaps .tidyfoldsub'));
    if (await page.locator('#tidyGaps li').count()) throw new Error('its rows show while folded');
    await page.click('#tidyGaps .tidyfoldhead');
    const rows = await page.$$eval('#tidyGaps li', (ls) => ls.map((l) => l.innerText.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 8 || rows[0] !== 'River Saga Missing 3 Find' || !rows[1].endsWith('Missing 2, 5–8, 11 Find')) throw new Error('rows: ' + JSON.stringify(rows));
    await page.locator('#tidyGaps').scrollIntoViewIfNeeded();
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/gaps-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('#tidyGaps button[aria-label="Find River Saga"]');
    await page.waitForFunction(() => [window.__MOCK.opened].flat().some((u) => String(u).endsWith('/series?q=River%20Saga')), null, { timeout: 5000 });
    if (await page.evaluate(() => (window.__MOCK.tidyRequested || []).length)) throw new Error('something was asked for');
    await page.click('#tidyGaps button:text-is("Show all 11")');
    await page.waitForSelector('#tidyGaps :text-is("Series 9")', { timeout: 5000 });
  } })),
  { name: 'Library: Complete a series without ReadMeABook has no button, and is on Audiobooks only', screen: 'tidy', mock: { folded: true, tidy: absMatched, tidyGaps: { books: 1, series: [{ id: 'a', name: 'River Saga', missing: '3' }] } }, async run(page) {
    await tidyTab(page, 'Audiobooks');
    await page.click('#tidyGaps .tidyfoldhead');
    if (await page.locator('#tidyGaps li button').count()) throw new Error('Find, with nowhere to look');
    await tidyTab(page, 'Comics');
    if (await page.locator('#tidyGaps').count()) throw new Error('it is on Comics too');
  } },
  { name: 'Library: Audiobookshelf not answering leaves no Complete a series', screen: 'tidy', mock: { folded: true, tidy: absMatched, gapsFail: true }, async run(page) {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyaudiobooktable .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidyGaps').count()) throw new Error('a fold with nothing in it');
  } },
  { name: 'Library: Complete a set without Seerr has no button, and with nothing missing no line', screen: 'tidy', mock: { folded: true, tidySets: { sets: [{ name: 'Alien', have: 1, of: 2, missing: [{ id: 679, title: 'Aliens', year: 1986 }] }] } }, async run(page) {
    await tidyTab(page, 'Movies');
    await page.click('#tidySets .tidyfoldhead');
    await page.waitForSelector('#tidySets li:has-text("Aliens")', { timeout: 5000 });
    if (await page.locator('#tidySets li button').count()) throw new Error('a Request with nothing to take it');
    await tidyTab(page, 'TV');
    if (await page.locator('#tidySets').count()) throw new Error("it's on TV too");
    await page.evaluate(() => { window.__MOCK.tidySets = { sets: [], requests: true }; });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyfilmtable', { timeout: 5000 });
    if (await page.locator('#tidySets').count()) throw new Error('a line with nothing under it');
  } },
  // Episodes missing from a season, said on TV's tab with where, and nothing to press.
  // TV's missing episodes: a fold of their own (not a row in To do), each show with its season and episodes, where the list
  // came from on hover; the Missing filter shows those shows alone.
  { name: 'Tidy Up: TV says which episodes are missing', screen: 'tidy', mock: { folded: true, tidyItems: { tv: [
    { id: 'Frieren', title: 'Frieren', sub: '1 season', seasons: 1, episodes: 27, size: 20e9, added: 3 },
    { id: 'The Office (US)', title: 'The Office (US)', sub: '9 seasons', seasons: 9, episodes: 199, size: 140e9, added: 2 },
    { id: 'Bluey', title: 'Bluey', sub: '3 seasons', seasons: 3, episodes: 151, size: 38e9, added: 1 }] },
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 800, bloated: 0, missing: 3, missing_list: [{ show: 'Frieren', season: null, episodes: [2] }, { show: 'The Office (US)', season: 2, episodes: [3, 4] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyMissing .tidyfoldhead', { timeout: 5000 });
    if ((await page.textContent('#tidyMissing .tidyfoldsub')).trim() !== '3, in 2 shows') throw new Error('the folded line: ' + await page.textContent('#tidyMissing .tidyfoldsub'));
    if ((await page.getAttribute('#tidyMissing .tidyfoldsub span', 'title')) !== 'From gaps in the file names') throw new Error('where from: ' + await page.getAttribute('#tidyMissing .tidyfoldsub span', 'title'));
    await page.click('#tidyMissing .tidyfoldhead');
    const rows = await page.$$eval('#tidyMissing li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['FrierenEpisode: 2', 'The Office (US)Season 2: 3, 4'])) throw new Error('rows: ' + JSON.stringify(rows));
    if (await page.locator('#tidyMissing button:not(.tidyfoldhead)').count()) throw new Error('a button on a list with nothing to do');
    if (await page.locator('#tidyTodo li:has-text("missing")').count()) throw new Error('the missing episodes are a row in To do too');
    // The table's own tabs (All, Missing) are gone: the fold says which shows, the table is every show.
    if (await page.locator('#tidy .tidytvtable [role=radio]').count()) throw new Error('the table still has tabs');
    await page.waitForSelector('#tidy .tidytvtable .tidytr[title] .t', { timeout: 5000 }); // the shows come after the page
    const all = await page.$$eval('#tidy .tidytvtable .tidytr[title] .t', (ts) => ts.map((t) => t.textContent).sort().join());
    if (all !== 'Bluey,Frieren,The Office (US)') throw new Error('the table shows ' + all);
  } },
  { name: 'Tidy Up: TV says which episodes Sonarr counts missing, a finale and a special', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 800, bloated: 0, missing: 2, missing_from: 'sonarr', missing_list: [{ show: 'The Office (US)', season: 0, episodes: [3] }, { show: 'The Office (US)', season: 2, episodes: [22] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyMissing li', { timeout: 5000 });
    const rows = await page.$$eval('#tidyMissing li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    // One row a show (the owner, Dec 21): The Office once, its special and its season counted together.
    if (JSON.stringify(rows) !== JSON.stringify(['The Office (US)2 episodes · 2 seasons'])) throw new Error('rows: ' + JSON.stringify(rows));
    if ((await page.textContent('#tidyMissing .tidyfoldsub')).trim() !== '2, in 1 show') throw new Error('the folded line: ' + await page.textContent('#tidyMissing .tidyfoldsub'));
    if ((await page.getAttribute('#tidyMissing .tidyfoldsub span', 'title')) !== 'From Sonarr: monitored, aired, no file') throw new Error('where from: ' + await page.getAttribute('#tidyMissing .tidyfoldsub span', 'title'));
  } },
  // The owner (Dec 21): the fold said 623 where the scan said 670, as its list stops at 50 seasons: the scan's own totals.
  { name: 'Library: TV’s missing episodes count the whole scan, past its list', screen: 'tidy', mock: { folded: true, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 495, bloated: 18, missing: 670, missing_shows: 10, missing_from: 'sonarr', missing_list: [{ show: 'Frieren', season: 1, episodes: [2, 3] }, { show: 'Bluey', season: 2, episodes: [9] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyMissing .tidyfoldsub', { timeout: 5000 });
    if ((await page.textContent('#tidyMissing .tidyfoldsub')).trim() !== '670, in 10 shows') throw new Error('the folded line: ' + await page.textContent('#tidyMissing .tidyfoldsub'));
  } },
  // The owner (Dec 21, a picture): Missing episodes was a row for each season, Keeping Up with the Kardashians twenty
  // times, each a run of episode numbers. Now one row a show with its count; which ones, as ranges, behind its ⓘ.
  { name: 'Library: TV’s missing episodes are one row a show, the seasons behind ⓘ', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 495, bloated: 0, missing: 31, missing_shows: 3, missing_from: 'sonarr',
    missing_by_show: [{ show: 'Breaking Bad', episodes: 7, seasons: 1 }, { show: 'Girls', episodes: 1, seasons: 1 }, { show: 'Keeping Up with the Kardashians', episodes: 23, seasons: 3 }],
    missing_list: [{ show: 'Breaking Bad', season: 1, episodes: [1, 2, 3, 4, 5, 6, 7] }, { show: 'Girls', season: 4, episodes: [7] },
      { show: 'Keeping Up with the Kardashians', season: 1, episodes: [1, 2, 3, 4, 5, 6, 7, 8] }, { show: 'Keeping Up with the Kardashians', season: 3, episodes: [1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12] }, { show: 'Keeping Up with the Kardashians', season: 10, episodes: [1, 12, 13] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidyMissing li', { timeout: 5000 });
    const rows = await page.$$eval('#tidyMissing li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (JSON.stringify(rows) !== JSON.stringify(['Breaking BadSeason 1: 1–7', 'GirlsSeason 4: 7', 'Keeping Up with the Kardashians23 episodes · 3 seasons'])) throw new Error('rows: ' + JSON.stringify(rows));
    if (await page.locator('#tidyMissing li:has-text("Season 3:")').count()) throw new Error('a season of its own still in the list');
    if (await page.locator('#tidyMissing li:has-text("4, 5, 6")').count()) throw new Error('a run of episode numbers under a show');
    if (await page.locator('#tidyMissing li:has-text("Girls") .helptip').count()) throw new Error('an ⓘ that repeats its row');
    await page.click('#tidyMissing li:has-text("Kardashians") .helptip');
    await page.waitForFunction(() => [...document.querySelectorAll('.hovercard div, [role=tooltip] div')].map((d) => d.textContent).join('|') === 'Season 1: 1–8|Season 3: 1–4, 6–12|Season 10: 1, 12, 13', null, { timeout: 3000 })
      .catch(() => { throw new Error('the ⓘ does not say which, as ranges'); });
  } },
  // The owner (Dec 21): a TV scan's card was "Reading: 495 done" over a raw log ("$ homelab media tv scan", "Could free:
  // about 0 bytes" beside 18 to shrink). Now one line of what could shrink and about how much, the rest behind ⓘ; no log,
  // no Copy log, no command, no count of files read that the page's episodes never matched (negatives).
  { name: 'Library: a TV scan ends on one line, its figures behind ⓘ, and no log', screen: 'tidy', mock: { folded: true, tidyEvents: { 'tv scan': [
    { type: 'step', n: 1, total: 2, text: 'Reading 495 videos' }, { type: 'progress', label: 'Reading', done: 495, total: 495 },
    { type: 'note', text: 'Videos: 495  (87.2 GB)' }, { type: 'ok', text: 'Reading: 495 done' },
    { type: 'result', action: 'scan', ok: true, media: 'tv', files: 495, bytes: 87.2e9, bloated: 18, saving: 41.3e9, unreadable: 0, reasons: { 'video is H264': 18 }, duplicates: 2, missing: 670, missing_shows: 10, missing_list: [] }] } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidymore > button', { timeout: 5000 });
    await page.click('[role=menuitem]:text-is("Scan again")', { timeout: 3000 });
    await page.waitForSelector('#tidyJob.done .jobhead', { timeout: 8000 });
    const head = (await page.$eval('#tidyJob .jobhead', (h) => h.firstChild.textContent)).trim();
    if (head !== 'Scanned: 18 videos could shrink, about 41.3 GB') throw new Error('the headline: ' + head);
    const text = await page.textContent('#tidyJob');
    for (const old of ['$ homelab', 'technical log', 'Technical log', 'Copy log', 'Reading: 495', '495', 'about 0 bytes']) if (text.includes(old)) throw new Error(`the card says "${old}"`);
    if (await page.locator('#tidyJob details, #tidyJob pre, #tidyJob .jobchips').count()) throw new Error('a log or chips on the card');
    await page.click('#tidyJob .jobmore');
    await page.waitForSelector('#tidyJob .jobfigs li', { timeout: 3000 });
    const figs = await page.$$eval('#tidyJob .jobfigs li', (ls) => ls.map((l) => l.textContent.trim()));
    if (figs.join(' · ') !== '18 with H264 video · 2 twice in the library') throw new Error('the figures: ' + figs.join(' · '));
  } },
  // Movies' films (their picture, 4K or 1080p, beside their size) and TV's shows: no state column (the owner, Dec 20), and no tabs over the table (All, Could shrink,
  // Shrinking, Missing): To do says what could shrink, the line across the top what's shrinking.
  { name: 'Library: Movies’ and TV’s tables have no state column and no tabs over them', screen: 'tidy', mock: { folded: true }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyfilmtable .tidytr[title]', { timeout: 5000 });
    const heads = await page.$$eval('#tidy .tidyfilmtable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(heads) !== JSON.stringify(['Cover', 'Film', 'Year', 'Picture', 'Size'])) throw new Error('columns: ' + JSON.stringify(heads));
    if (await page.locator('#tidy .tidyfilmtable [role=radio], #tidy .tidyfilmtable .seg').count() || /Could shrink|Shrinking/.test(await page.textContent('#tidy .tidyfilmtable'))) throw new Error('tabs or a state on the films');
    await page.waitForSelector('#tidy .tidyshrink:has-text("Shrinking Heat (1995)")', { timeout: 3000 });
    const fit = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollHeight - m.clientHeight; });
    if (fit > 1) throw new Error(`Movies scrolls ${fit}px at 1280×800`);
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidytvtable .tidytr[title]', { timeout: 5000 });
    const tv = await page.$$eval('#tidy .tidytvtable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(tv) !== JSON.stringify(['Cover', 'Show', 'Seasons', 'Episodes', 'Size'])) throw new Error('TV columns: ' + JSON.stringify(tv));
    const sev = (await page.textContent('#tidy .tidytvtable .tidytr[title="Severance"]')).replace(/\s+/g, ' ').trim();
    if (sev !== 'Severance2 seasons19 episodes61 GB') throw new Error('Severance reads ' + sev);
    if (await page.locator('#tidy .tidytvtable [role=radio]').count()) throw new Error('tabs over the shows');
  } },
  { name: 'Tidy Up: shows with no poster in Jellyfin can fetch them', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 800, bloated: 0, posterless: 2, posterless_list: ['Frieren', 'Severance'] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    const row = '#tidy .tidyneeds li:has-text("2 shows have no poster in Jellyfin")';
    if (!(await page.textContent(row, { timeout: 3000 })).includes('Frieren, Severance')) throw new Error('the row does not name them');
    await page.click(`${row} button:text-is("Fetch posters")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'posters', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // The words: good news never reads as a warning, one download as one, a language by its name, and H.264 written one way.
  { name: 'Tidy Up: good news is not a warning, one download, languages by name', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, counts: { ...l.counts, queued: 0 }, shrinking: undefined } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidydone li:has-text("Nothing went missing")', { timeout: 3000 });
    if (await page.$('#tidy .tidydone li:has-text("Nothing went missing") .warn')) throw new Error('Nothing went missing reads as a warning');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink strong:text-is("1 to shrink")', { timeout: 3000 });
    // What Tdarr makes is said on the shrink line's hover, the language by name.
    if (!(await page.getAttribute('#tidy .tidyshrink .grow', 'title') || '').includes('Tdarr: HEVC, English only')) throw new Error('the language is not named: ' + await page.getAttribute('#tidy .tidyshrink .grow', 'title'));
    if (!(await page.textContent('#tidyTodo')).includes('H.264')) throw new Error('the reason is not given');
    if (await page.$('#tidy li:has-text("H264")')) throw new Error('H264 is written without its dot');
  } },
  // A computer on 0.71.10 or older sends null for "no changes": the page said Couldn't show this (the owner, Dec 24).
  { name: 'Tidy Up: a book in the review that only gets a new cover has its row', screen: 'tidy', mock: { tidyReview: [{ id: 81, title: 'Thrawn', changes: null, cover: true, held: false }] }, run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReview li:has-text("Thrawn"):has-text("A sharper cover")', { timeout: 5000 });
    if (await page.isVisible('text="Couldn’t show this"')) throw new Error("the page couldn't show the review");
  } },
  { name: 'Tidy Up: a book left alone in the review goes to apply as --skip', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReview li:has-text("Project Hail Mary")', { timeout: 5000 });
    if (!(await page.isVisible('#tidyReview li:has-text("Untitled scan"):has-text("Looks misfiled")'))) throw new Error('the held book says why');
    await page.click('#tidy button:text-is("Apply to 2 books…")');
    await page.click('#tidySheet button:text-is("Cancel")');
    await page.click('#tidyReview li:has-text("dune") input[type=checkbox]');
    await page.click('#tidy button:text-is("Apply to 1 book…")');
    await page.click('#tidySheet button:text-is("Apply")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['books', 'apply', ['--skip', '12'], true])) throw new Error(JSON.stringify(runs));
  } },
  // A review that can't be read says so, with Try again; it never says every book looks tidy.
  // Read when Books opens, and again on Look…: both fail here, so Try again is the one that reads it.
  { name: 'Tidy Up: a books review that can’t be read says why, with Try again', screen: 'tidy', mock: { tidyReviewFails: 2 }, run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReviewError [role=alert]:text-is("Calibre\'s database is locked")', { timeout: 5000 });
    if (!(await page.textContent('#tidyReviewError')).startsWith("Couldn't read the last review")) throw new Error('the line: ' + await page.textContent('#tidyReviewError'));
    if (await page.locator('#tidy :text("Every book already looks tidy"), #tidy :text("Your books are tidy")').count()) throw new Error('it says the books are tidy');
    // What waits is counted as before: Books' own count in the sidebar is unchanged.
    if ((await page.textContent(tidyItem('Books') + ' .total')).trim() !== '1') throw new Error('the count changed: ' + await page.textContent(tidyItem('Books') + ' .total'));
    await page.click('#tidyReviewError button:text-is("Try again")');
    await page.waitForSelector('#tidyReview :text-is("Project Hail Mary (Unabridged)")', { timeout: 5000 });
  } },
  // Look… on the Books tab used to open the tab it was on: it shows the review and takes the keyboard there.
  // Books opens on its row (how many could look tidier, Look…), not a box of the review: Look… opens it there.
  { name: 'Tidy Up: Look… on Books shows the review and moves the keyboard to it', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidyreviewline:has-text("2 books could look tidier") button:text-is("Look…")', { timeout: 5000 });
    if (await page.locator('#tidyReview').count()) throw new Error('the review is open before Look…');
    await page.focus('#tidy .tidyreviewline button:text-is("Look…")');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => !!document.activeElement?.closest('#tidyReview'), null, { timeout: 5000 });
  } },
  // Music's space is its header's: no card that is one figure the header already shows, and
  // Genres takes the whole row rather than leave half of it empty. Tdarr's row says what it holds, not that it has
  // finished it.
  { name: 'Tidy Up: Music’s space is in its first line, with no card repeating it, and Tdarr’s row says what it is shrinking', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForFunction(() => document.querySelector('#tidy .header .lead')?.textContent === '13,932 songs · 520 GB', null, { timeout: 5000 })
      .catch(async () => { throw new Error('Music’s first line: ' + await page.textContent('#tidy .header .lead')); });
    if (await page.locator('#tidy .tidyspace, #tidy .tidyhero, #tidy .tidyfacts').count()) throw new Error('a card repeats the first line’s figures');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink strong:text-is("Shrinking Heat (1995)")', { timeout: 5000 });
    if (await page.locator('#tidy .tidyspace').count()) throw new Error('a Space card on Movies');
  } },
  // Books said "isn't a Calibre library": a folder of books with no metadata.db. Books offers Make a
  // Calibre library (and no review, which can't read them yet), asks first, then runs it with its yes.
  { name: 'Tidy Up: books with no Calibre library offer to make one, after asking', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, last: {}, noCalibre: true, loose: 301 } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Books');
    const row = '#tidy .tidyneeds li:has-text("Make a Calibre library from your 301 books")';
    await page.waitForSelector(row, { timeout: 5000 });
    if (await page.$('#tidy .tidyneeds li:has-text("Look over your books")')) throw new Error('a review is offered with no library to read');
    // Nor the review's list or a genre count, which read Calibre's database.
    if (await page.$('#tidyReview') || await page.$('#tidy .fx-board button:text-is("Count")')) throw new Error('the review or genres shown with no library');
    await page.click(`${row} button:text-is("Make it…")`);
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Make a Calibre library from 301 books?")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet:has-text("Books (before Calibre)")', { timeout: 2000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Make it")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['books', 'build', [], true])) throw new Error(JSON.stringify(runs));
  } },
  // Audiobooks that are one file each already: said with how many, not a bare nought.
  { name: 'Tidy Up: audiobooks that are one file each say there is nothing to merge', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true, last: { scan: tidyRun('scan', 1, { books: 0, files: 0, bytes: 0, whole: 177 }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyneeds strong:text-is("All 177 audiobooks are one file each")', { timeout: 5000 });
    if (await page.$('#tidy .tidyneeds button:text-is("Merge")')) throw new Error('Merge offered with nothing to merge');
  } },
  // Tdarr paused on battery: the shrinking row (Overview) and the Shrinking card (Movies) say it isn't answering, in
  // amber, and the card names no film as on, which would be a stale look.
  { name: 'Tidy Up: Tdarr not answering is said on its row and its card', screen: 'tidy', mock: { tidy: tidyAway }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneeds li:has(strong:text-is("Making 4 films smaller"))';
    await page.waitForSelector(`${row}:has-text("Tdarr isn't answering, so nothing is shrinking")`, { timeout: 5000 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink .warn:text-is("Tdarr isn\'t answering")', { timeout: 5000 });
    if (await page.locator('#tidy .tidyshrink :text("Shrinking ")').count()) throw new Error('a film is shown as on while Tdarr is away');
    if (/All done|each/.test(await page.getAttribute('#tidy .tidyshrink .grow', 'title') || '') || await page.locator('#tidy .tidyshrink :text("all done in")').count()) throw new Error('a time is given while Tdarr is away');
    await shrinkShot(page, 'away');
  } },
  // Movies has a card of what Tdarr is shrinking,
  // in plain words (how many left, the film it is on and how far, roughly when all are done), the pace on hover; the
  // row that said it on the tab is gone from Can be tidier (Overview keeps it, with the film and when).
  { name: 'Tidy Up: the Shrinking card says how many are left, the film on, and when all are done', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .header .lead:has-text("Shrinking Heat (1995)")', { timeout: 5000 });
    if (await page.locator('#tidyNeeds li:has-text("Making 4 films smaller")').count()) throw new Error('Overview says the shrink twice');
    await shrinkShot(page, 'overview');
    await tidyTab(page, 'Movies');
    const card = '#tidy .tidyshrink';
    // One line: the film on, how far, how long, how many after it; when all are done and how long each, on hover.
    await page.waitForSelector(`${card} strong:text-is("Shrinking Heat (1995)")`, { timeout: 5000 });
    const line = (await page.textContent(`${card} .grow`)).trim();
    if (line !== 'Shrinking Heat (1995) · 40% · about 30 min · 3 after it') throw new Error('the line: ' + line);
    if ((await page.getAttribute(`${card} .grow`, 'title') || '').split(' · ').slice(0, 2).join(' · ') !== 'All done in about 3 hours · About 50 min each') throw new Error('hover: ' + await page.getAttribute(`${card} .grow`, 'title'));
    if (await page.locator('#tidy .tidyneeds li:has-text("Making 4 films smaller")').count() !== 0) throw new Error('the tab still has the Making… row beside its line');
    await shrinkShot(page, 'on');
    await page.click(`${card} button:text-is("Apply smaller files")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['movies', 'collect', [], false])) throw new Error(JSON.stringify(runs));
    // TV has nothing with Tdarr: no line.
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidytvtable', { timeout: 5000 });
    if (await page.locator(card).count()) throw new Error('a shrink line with nothing with Tdarr');
  } },
  // Gentle or Fast on the Shrinking card in place of
  // Tdarr's worker numbers. Fast until chosen (two workers); Gentle is kept (TidySetPace) and shown at
  // once; what each means on hover.
  { name: 'Tidy Up: the Shrinking card chooses gentle or fast', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Movies');
    const seg = '#tidy .tidyshrink .tidypace [role="radiogroup"][aria-label="How fast Tdarr shrinks"]';
    await page.waitForSelector(`${seg} button[aria-checked="true"]:text-is("Fast")`, { timeout: 5000 });
    if ((await page.getAttribute('#tidy .tidyshrink .tidypace', 'title')) !== 'Gentle: one at a time. Fast: two at a time, with more memory and heat.') throw new Error('hover: ' + await page.getAttribute('#tidy .tidyshrink .tidypace', 'title'));
    await page.click(`${seg} button:text-is("Gentle")`);
    await page.waitForSelector(`${seg} button[aria-checked="true"]:text-is("Gentle")`, { timeout: 5000 });
    const kept = await page.evaluate(() => window.__MOCK.tidyPace);
    if (JSON.stringify(kept) !== '["gentle"]') throw new Error('kept: ' + JSON.stringify(kept));
    if (await page.locator(`${seg} button[aria-checked="true"]`).count() !== 1) throw new Error('more than one pace chosen');
    await shrinkShot(page, 'gentle');
    // And back to fast.
    await page.click(`${seg} button:text-is("Fast")`);
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.tidyPace) === '["gentle","fast"]', null, { timeout: 5000 });
  } },
  // Between two videos, or before Tdarr's pace is known: how many left, and nothing made up.
  { name: 'Tidy Up: the Shrinking card between videos says how many are left alone', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, shrinking: { ...shrinking, on: [], each: undefined, doneAt: undefined } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink strong:text-is("4 to shrink")', { timeout: 5000 });
    if (await page.locator('#tidy .tidyshrink :text("Shrinking "), #tidy .tidyshrink :text("all done in")').count()) throw new Error('a film or a time made up between videos');
    await shrinkShot(page, 'between');
  } },
  { name: 'Tidy Up: a music check that found songs missing says so, with Put it back and Check again', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped', last: { ...l.last, verify: tidyRun('verify', 1, { original: 14000, new: 13929, set_aside: 68, missing: 3, artists_with_fewer: [{ artist: 'Radiohead', fewer: 2 }, { artist: 'Björk', fewer: 1, folder_missing: true }] }, false) } } : l)) } }, run: async (page) => {
    const row = '#tidy .tidyneeds li:has-text("3 songs didn\'t make it into the new library")';
    await page.waitForSelector(row, { timeout: 5000 });
    const sub = await page.textContent(`${row} .warn`);
    if (!sub.startsWith('Radiohead (2 fewer), Björk (all of it) · ')) throw new Error(`it says: ${sub}`);
    if (await page.locator('#tidy .tidyneeds li:has-text("Check nothing went missing"), #tidy button:text-is("Free it…")').count()) throw new Error('it asks for the check again as if it never ran, or offers to free the space');
    await page.click(`${row} button:text-is("Put the old library back…")`);
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the old library back?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the OK');
    await page.click('#tidySheet button:text-is("Put it back")');
    await page.waitForFunction(() => JSON.stringify((window.__MOCK.tidyRuns || [])[0]) === JSON.stringify(['music', 'undo', [], true]), null, { timeout: 5000 });
  } },
  // A review that was applied lists what was changed, not what could be: Overview doesn't offer it again, Books says it
  // was applied with Undo and no second Apply; after an Undo, the review is offered again.
  { name: 'Tidy Up: once a books review is applied, it isn’t offered again', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, stage: 'applied', last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2 }) } } : l)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (await page.locator('#tidy .tidyneeds li:has-text("could look tidier")').count()) throw new Error('Overview offers the applied review again');
    await tidyTab(page, 'Books');
    // "Applied … ago": how long ago grows while the suite runs (the fixture's times are set once, at its start).
    await page.waitForSelector('#tidyReview .tidyreviewline strong:text-matches("^Applied .+ ago$")', { timeout: 5000 });
    if (!(await page.textContent('#tidyReview .tidyreviewline')).includes('the books in it were changed')) throw new Error('the line: ' + await page.textContent('#tidyReview .tidyreviewline'));
    if (await page.locator('#tidyReview button:has-text("Apply to")').count()) throw new Error('it offers to apply the same changes again');
    await page.waitForSelector('#tidyReview button:text-is("Undo the last apply")', { timeout: 3000 });
  } },
  { name: 'Tidy Up: after an apply is undone, the review is offered again', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2 }), undo: tidyRun('undo', 0.2, {}) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidyreviewline button:text-is("Look…")', { timeout: 5000 });
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReview button:text-is("Apply to 2 books…")', { timeout: 5000 });
  } },
  { name: 'Tidy Up: Music opens on its steps, each done one with when, and freeing the space next', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyswap', { timeout: 3000 });
    const steps = await page.$$eval('#tidy .tidyswap .tidyswapsteps li', (ls) => ls.map((l) => `${l.className}:${l.textContent}`));
    if (steps.length !== 5 || steps.slice(0, 4).some((x, i) => !new RegExp(`^done:${['Scanned', 'Built', 'Swapped', 'Checked'][i]} .*ago$`).test(x)) || steps[4] !== 'now:Next: Free the old library') throw new Error(`steps: ${JSON.stringify(steps)}`);
    if ((await page.textContent('#tidy .tidyswapnow')) !== 'Free the old libraryStep 5 of 5') throw new Error('the bar says ' + await page.textContent('#tidy .tidyswapnow'));
    // No check marks; each part says what and when on hover; the next one's button is at the bar's end.
    if (/✓/.test(await page.textContent('#tidy .tidyswap')) || await page.locator('#tidy .tidyswapnum, #tidy .tidyswapstep').count()) throw new Error('the check marks are still there');
    if (!/ago$/.test(await page.getAttribute('#tidy .tidyswap .tidyswapsteps li.done >> nth=0', 'title') || '')) throw new Error('a done step does not say when');
    await page.waitForSelector('#tidy .tidyswap .tidyswapgo button:text-is("Free it…")', { timeout: 3000 });
    // The step is in the bar, not repeated in To do.
    if (await page.locator('#tidyTodo li:has-text("Free the old music library")').count()) throw new Error('the step is in To do too');
  } },
  // Music says little (CLAUDE.md, Say little, as System Settings does): a row is its name, a state of two or three words,
  // and its button; how it works is behind ⓘ beside the name, not a line under it.
  { name: 'Music says little: how each thing works is behind ⓘ, not a line under it', screen: 'tidy', run: async (page) => {
    const row = (t) => `#tidy .tidyneeds li:has(strong:text-is("${t}"))`;
    const check = async (title, sub, hint) => {
      await page.waitForSelector(row(title), { timeout: 5000 });
      const got = await page.locator(`${row(title)} .boxsub`).allTextContents();
      if (got.join('|') !== sub) throw new Error(`${title}: the line under it says ${JSON.stringify(got)}`);
      await page.click(`${row(title)} .tidyhint`);
      const tip = page.locator(`${row(title)} .tidyhint [role=tooltip]`);
      await tip.waitFor({ state: 'visible', timeout: 3000 });
      if ((await tip.textContent()) !== hint) throw new Error(`${title}: ⓘ says ${await tip.textContent()}`);
      await page.mouse.move(0, 0);
    };
    await tidyTab(page, 'Music');
    // The swap's next step is in the steps' bar, how it works behind its ⓘ.
    await page.click('#tidy .tidyswapnow .tidyhint', { timeout: 5000 });
    const next = page.locator('#tidy .tidyswapnow .tidyhint [role=tooltip]');
    await next.waitFor({ state: 'visible', timeout: 3000 });
    if ((await next.textContent()) !== '68 copies set aside go with it, to the Trash') throw new Error('the step’s ⓘ says ' + await next.textContent());
    await page.mouse.move(0, 0);
    await check('Tidy Navidrome after the swap', '', 'A full scan, and the old paths it still lists removed');
    await check('A smart playlist for each genre', '', 'Navidrome fills them by itself as music is added');
    // Gone from under the names: the how, and the lyrics counts.
    for (const gone of ['A full scan, and the old paths', 'Navidrome fills them by itself', 'set aside go with it', 'time-synced']) {
      if (await page.locator(`#tidy .tidyneeds li .boxsub:has-text("${gone}")`).count()) throw new Error(`"${gone}" is still a line under a row`);
    }
  } },
  // Library audit L10: with the review open on Books, its Apply is the one main button; Look…, which opens that review, is
  // quiet there. On Overview, where no review shows, Look… stays the main button of its row.
  { name: 'Library: Books has one main button, Apply, with the review open', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReview button.primary:has-text("Apply to")', { timeout: 5000 });
    const mains = await page.$$eval('#tidy .tidybody button.primary, #tidy .tidybody .btn.primary', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    if (mains.length !== 1 || !/^Apply to/.test(mains[0])) throw new Error('main buttons: ' + mains.join(' | '));
    // The review's line became the review: its Look… is gone (it opened what's open), and no To do row is a main button.
    if (await page.locator('#tidy button:has-text("Look…")').count()) throw new Error('Look… stays beside the open review');
  } },
  // Podcasts, a page of its own (the owner's pick, Dec 21): under its name, how many and their size; every podcast in a
  // table with its cover, episodes, size and latest episode; nothing in To do while all keep up; what Library caught up in
  // Recently done; Check again in More.
  { name: 'Podcasts: a page listing each podcast with its cover, episodes, size and latest episode', screen: 'tidy', mock: { folded: true, tidy: podsUp }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Podcasts');
    await page.waitForSelector('#tidy .tidypodcasttable .tidytr[title]', { timeout: 5000 });
    if ((await page.textContent('#tidy .row.header h1')).trim() !== 'Podcasts') throw new Error('the title: ' + await page.textContent('#tidy .row.header h1'));
    if ((await page.textContent('#tidy .row.header .lead')).trim() !== '12 podcasts · 40.3 GB') throw new Error('the lead: ' + await page.textContent('#tidy .row.header .lead'));
    const heads = await page.$$eval('#tidy .tidypodcasttable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(heads) !== JSON.stringify(['Cover', 'Podcast', 'Episodes', 'Size', 'Latest episode'])) throw new Error('columns: ' + JSON.stringify(heads));
    const daily = page.locator('#tidy .tidypodcasttable .tidytr[title="The Daily"]');
    const cells = (await daily.locator('[role=cell]').allTextContents()).map((c) => c.trim());
    if (JSON.stringify(cells) !== JSON.stringify(['', 'The Daily', '412', '9.8 GB', '10 hours ago'])) throw new Error('The Daily reads ' + JSON.stringify(cells));
    if (!(await daily.locator('img.tidythumb').count())) throw new Error('The Daily has no cover');
    // Newest episode first, as the table opens.
    const order = await page.$$eval('#tidy .tidypodcasttable .tidytr[title]', (rs) => rs.slice(0, 3).map((r) => r.title));
    if (JSON.stringify(order) !== JSON.stringify(['The Daily', '99% Invisible', 'Radiolab'])) throw new Error('order: ' + JSON.stringify(order));
    // All keeping up: no To do; what Library caught up is in Recently done.
    if (await page.locator('#tidyTodo').count()) throw new Error('a To do while all keep up');
    if ((await page.textContent('#tidyDone .tidyfoldsub')).trim() !== 'Podcast episodes caught up') throw new Error('Recently done: ' + await page.textContent('#tidyDone .tidyfoldsub'));
    if (await page.locator('#tidy .tidyfoldhead[aria-expanded="true"]').count()) throw new Error('a fold open by default');
    if (await page.evaluate(() => document.querySelector('main').scrollHeight > document.querySelector('main').clientHeight + 1)) throw new Error('Podcasts doesn’t fit the window');
    // Read only: no button in the page's body but the folds' and the headings'.
    const buttons = await page.$$eval('#tidy .tidybody button', (bs) => bs.filter((b) => !b.closest('.tidyth') && !b.classList.contains('tidyfoldhead') && !b.classList.contains('tidyopen')).map((b) => b.textContent.trim()));
    if (buttons.length) throw new Error('buttons on Podcasts: ' + JSON.stringify(buttons));
    await page.click('.tidytools .tidymore > button');
    const more = await page.$$eval('.tidymoremenu [role=menuitem]', (bs) => bs.map((b) => b.textContent.trim()));
    if (JSON.stringify(more) !== JSON.stringify(['Show in Finder', 'Check again', 'Hide'])) throw new Error('More on Podcasts: ' + JSON.stringify(more));
    await page.click('.tidymoremenu [role=menuitem]:text-is("Check again")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'podcasts' && r[1] === 'tend'), null, { timeout: 5000 });
  } },
  { name: "Podcasts: each that can't keep up is in To do, with why", screen: 'tidy', mock: { tidy: podsBehind }, run: async (page) => {
    await tidyTab(page, 'Podcasts');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    const rows = await page.$$eval('#tidyTodo li', (ls) => ls.map((l) => [l.querySelector('strong').textContent, l.querySelector('.warn')?.textContent]));
    if (JSON.stringify(rows) !== JSON.stringify([['Hardcore History', 'Feed not answering'], ['The Daily', "1 episode won't download"]])) throw new Error(JSON.stringify(rows));
    if ((await page.textContent('#tidyTodo .tidyfoldsub')).trim() !== '2 things') throw new Error('the folded line: ' + await page.textContent('#tidyTodo .tidyfoldsub'));
    // Nothing to press: Library already asks again every half hour.
    if (await page.locator('#tidyTodo button:not(.tidyfoldhead)').count()) throw new Error('a button in To do');
    // Not a banner across the top, nor on Overview: where the podcasts are.
    await tidyTab(page, 'Inbox');
    if (await page.locator('#tidy :text("Feed not answering")').count()) throw new Error('said on Overview');
  } },
  { name: 'Podcasts: Audiobookshelf not answering reads Not answering, never Not set up', screen: 'tidy', mock: { tidy: podsDown }, run: async (page) => {
    await tidyTab(page, 'Podcasts');
    await page.waitForSelector('#tidyTodo li:has(strong:text-is("Audiobookshelf")) .warn:text-is("Not answering")', { timeout: 5000 });
    // The table still lists what's in the folder.
    await page.waitForSelector('#tidy .tidypodcasttable .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidy :text-matches("not set up", "i"), #tidyMenu .tidymenuitem[data-tab="podcasts"].away').count()) throw new Error('Audiobookshelf stopped reads Not set up');
  } },
  // The fold of podcasts left Audiobooks for the page of its own: not there, nor their lines in its Recently done.
  { name: 'Podcasts: gone from Audiobooks', screen: 'tidy', mock: { tidy: podsBehind }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyaudiobooktable .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidyPodcasts, #tidy .tidypodcasts').count()) throw new Error('the Podcasts fold is still on Audiobooks');
    if (await page.locator('#tidy :text("Feed not answering"), #tidy :text("Podcast episodes caught up")').count()) throw new Error('podcasts said on Audiobooks');
  } },
  // Its folder gone with its drive: Drive not plugged in, never Not set up; nothing in it taken as gone.
  { name: 'Podcasts: a drive away reads Drive not plugged in', screen: 'tidy',
    mock: { tidy: { ...podsUp, checks: podsUp.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)), podcastsFolder: { ...podsUp.podcastsFolder, found: false, podcasts: 0, episodes: 0, size: 0 } } }, run: async (page) => {
    await tidyTab(page, 'Podcasts');
    await page.waitForSelector('#tidy .tidystanding strong:has-text("Podcasts: drive not plugged in")', { timeout: 5000 });
    if (await page.locator('#tidy .tidypodcasttable, #tidy .row.header .lead').count()) throw new Error('a table or a count with the drive away');
  } },
  // A section from the sidebar is titled with its name alone, as Home's pages are (the owner, Dec 20: no trail on Library):
  // no Library › Music, no back bar.
  { name: 'Library: a section is titled with its name alone, with no trail', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs', { timeout: 5000 });
    if ((await page.textContent('#tidy .header h1')).trim() !== 'Library') throw new Error('Overview is not titled Library');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 5000 });
    const h1 = (await page.textContent('#tidy .header h1')).trim();
    if (h1 !== 'Music') throw new Error('the title reads ' + h1);
    if (await page.locator('#tidy .tidycrumbs, #tidy .tidycrumb').count()) throw new Error('a trail on a library page');
    if (await page.locator('.shellcrumbs').count()) throw new Error('a back bar on a page from the sidebar');
    // Its name once: the first line under it says where the library lives.
    // Its name once, and no folder path under it (the owner, Dec 20: no need for it; it's in More › Show in Finder).
    if ((await page.textContent('#tidy .header .lead')).trim() !== '13,932 songs · 520 GB') throw new Error('the first line: ' + await page.textContent('#tidy .header .lead'));
    await tidyTab(page, 'Movies');
    await page.waitForFunction(() => document.querySelector('#tidy .header .lead')?.textContent === '356 films · 1.4 TB', null, { timeout: 5000 })
      .catch(async () => { throw new Error('Movies’ first line: ' + await page.textContent('#tidy .header .lead')); });
    await tidyTab(page, 'Books');
    await page.waitForFunction(() => document.querySelector('#tidy .header .lead')?.textContent === '412 books · 12 GB', null, { timeout: 5000 })
      .catch(async () => { throw new Error('Books’ first line: ' + await page.textContent('#tidy .header .lead')); });
    // Books in Music's shape: the old header card (its folder as a heading) is gone.
    if (await page.locator('#tidy .tidyhero').count()) throw new Error('the old header card on Books');
  } },
  // The sidebar: how many things wait in each library, as Overview counts them (a plain number, never a badge); a library
  // whose folder isn't there is dimmed with its words, and has no count.
  { name: 'Library: the sidebar counts what waits in each library, and dims one that is away', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyMenu .tidymenuitem[data-tab="music"]', { timeout: 5000 });
    const counts = await page.$$eval('#tidyMenu .tidymenuitem', (bs) => Object.fromEntries(bs.map((b) => [b.dataset.tab, b.querySelector('.total')?.textContent || ''])));
    if (JSON.stringify(counts) !== JSON.stringify({ overview: '', requests: '', music: '2', movies: '2', tv: '1', books: '1', audiobooks: '', comics: '', games: '', podcasts: '' })) throw new Error(JSON.stringify(counts));
    if (await page.locator('#tidyMenu .tidymenuitem .count').count()) throw new Error('a badge in the sidebar');
    const away = await page.$$eval('#tidyMenu .tidymenuitem.away', (bs) => bs.map((b) => `${b.dataset.tab}: ${b.title}`));
    if (JSON.stringify(away) !== JSON.stringify(['audiobooks: Folder not found', 'comics: Not set up'])) throw new Error(JSON.stringify(away));
  } },
  // Not set up, Folder not found and Drive not plugged in, each on its tile and tab; a library on a drive that's away is
  // never Not set up, and nothing on it is asked about as gone.
  { name: 'Library: Not set up, Folder not found and Drive not plugged in are told apart', screen: 'tidy',
    mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)),
      libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, found: false } : l)), games: { ...tidy.games, found: false, platforms: [], games: 0 } } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs', { timeout: 5000 });
    const word = async (k) => (await page.textContent(`#tidy .tidylibs .ovli:has(strong:text-is("${k}")) .tidyaway`)).trim();
    for (const [k, w] of [['Music', 'Drive not plugged in'], ['Audiobooks', 'Drive not plugged in'], ['Comics', 'Not set up'], ['Games', 'Drive not plugged in']]) {
      if (await word(k) !== w) throw new Error(`${k} reads ${await word(k)}`);
    }
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidystanding strong:has-text("Music: drive not plugged in")', { timeout: 3000 });
    if (await page.locator('#tidy .tidystanding :text-is("Choose another…")').count()) throw new Error('a drive that is away offers another folder');
    if (await page.locator('#tidy .tidystanding :text("not set up")').count()) throw new Error('a library on a drive that is away reads Not set up');
    await tidyTab(page, 'Comics');
    await page.waitForSelector('#tidy .tidystanding strong:has-text("Comics: not set up")', { timeout: 3000 });
    await page.waitForSelector('#tidy .tidystanding button:text-is("Choose folder…")', { timeout: 3000 });
  } },
  // Hide: Comics, never set up, leaves the sidebar and the shelf (kept in .env through TidySetHidden) and Overview opens;
  // Show under Your libraries brings it back. A library with work under way has no Hide.
  { name: 'Library: Hide takes a library out of the menu, Show brings it back, and busy ones have no Hide', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 5000 });
    await page.click('#tidy .tidymore > button');
    await page.waitForSelector('#tidy .tidymoremenu [role=menuitem]:text-is("Scan again")', { timeout: 3000 });
    if (await page.locator('#tidy button:text-is("Hide")').count()) throw new Error('Music, part-way through its clean-up, can be hidden');
    await page.keyboard.press('Escape');
    await tidyTab(page, 'Movies');
    if (await page.locator('#tidy button:text-is("Hide")').count()) throw new Error('Movies, being shrunk, can be hidden');
    await tidyTab(page, 'Comics');
    await page.click('#tidy .tidystanding button:text-is("Hide")', { timeout: 3000 });
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.tidyHidden) === JSON.stringify([['comics']]), null, { timeout: 3000 });
    await page.waitForSelector('#tidyMenu .tidymenuitem[data-tab="overview"].on', { timeout: 3000 });
    if (await page.locator('#tidyMenu .tidymenuitem[data-tab="comics"]').count()) throw new Error('Comics is still in the sidebar');
    if (await page.locator('#tidy .tidylibs .ovli[data-kind="comics"]').count()) throw new Error('Comics is still under Your libraries');
    await page.click('#tidy .tidyhidden button:text-is("Show Comics")', { timeout: 3000 });
    await page.waitForSelector('#tidyMenu .tidymenuitem[data-tab="comics"]', { timeout: 3000 });
    if (await page.locator('#tidy .tidyhidden').count()) throw new Error('Hidden stays with nothing hidden');
    if (JSON.stringify(await page.evaluate(() => window.__MOCK.tidyHidden)) !== JSON.stringify([['comics'], []])) throw new Error(JSON.stringify(await page.evaluate(() => window.__MOCK.tidyHidden)));
  } },
  // Games in Music's shape: Platforms folded to a line, then every game in a table with its console's icon (a Wii for a
  // Wii game); read only: the one button is Hide, in the header. No box-art header or Platforms card any more.
  { name: 'Library: Games lists each game with its console, and nothing that changes a file', screen: 'tidy', mock: { folded: true }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidy .tidygametable .tidytr[title]', { timeout: 5000 });
    if ((await page.textContent('#tidyPlatforms .tidyfoldsub')).trim() !== '7 platforms · 1,342 games') throw new Error('the fold says ' + await page.textContent('#tidyPlatforms .tidyfoldsub'));
    if (await page.locator('#tidyPlatforms .tidyfoldrows').count()) throw new Error('Platforms opens by itself');
    // Under its name, what it holds, as the other libraries say it; not the whole Library's count of what needs your OK.
    const lead = (await page.textContent('#tidy .row.header .lead'))?.trim();
    if (lead !== '1,342 games') throw new Error('under Games: ' + lead);
    for (const t of ['Audiobooks', 'Comics']) {
      await tidyTab(page, t);
      await page.waitForSelector('#tidy .tidystanding', { timeout: 5000 });
      if (await page.locator('#tidy .row.header .lead').count()) throw new Error(`under ${t}, away: ` + await page.textContent('#tidy .row.header .lead'));
    }
    if (/need.? your OK/.test(await page.textContent('#tidy .row.header'))) throw new Error('a library page says what needs your OK');
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidy .tidygametable .tidytr[title]', { timeout: 5000 });
    const wii = page.locator('#tidy .tidygametable .tidytr[title="wii/Wii Sports.zip"]');
    if ((await wii.locator('[role=cell]').nth(2).textContent()).trim() !== 'Wii') throw new Error('Wii Sports’ platform: ' + await wii.textContent());
    if (await wii.locator('.tidyplatformicon').getAttribute('data-platform') !== 'wii') throw new Error('Wii Sports has no Wii');
    if (await page.locator('#tidy .tidygametable .tidytr[title="psx/Final Fantasy VII.zip"] .tidyplatformicon').getAttribute('data-platform') !== 'psx') throw new Error('PlayStation’s icon');
    // Every console's picture is there, in colour, and no line drawing is left.
    if (await page.locator('#tidy .tidygametable .tidyplatformicon svg').count()) throw new Error('a known console is still a line drawing');
    await page.waitForFunction(() => [...document.querySelectorAll('#tidy img.tidyplatformicon')].every((i) => i.complete && i.naturalWidth === 96), null, { timeout: 3000 });
    if (await page.locator('#tidy .tidygametable img.tidythumb, #tidy .tidygametable .tidythumb').count()) throw new Error('covers in Games’ table');
    // Gone: the hero card with its box art, the Platforms card, the folder path.
    if (await page.locator('#tidy .tidyhero, #tidy .tidyart, #tidy .fx-widget.tidyplatforms, #tidy .tidyfolder, #tidy .fx-board').count()) throw new Error('the old Games page is still there');
    // A game opens its own page, which only shows it: nothing there changes a file.
    await wii.locator('button.tidyopen').click();
    await page.waitForSelector('#tidyItem :text("Wii Sports")', { timeout: 3000 });
    const acts = await page.$$eval('#tidyItem button', (bs) => bs.map((b) => (b.getAttribute('aria-label') || b.textContent).trim()));
    if (acts.some((t) => !/^(Close|Done|Show in Finder|Open .+)$/.test(t))) throw new Error('a game’s page offers: ' + JSON.stringify(acts));
    await page.keyboard.press('Escape');
    await page.waitForSelector('#tidyItem', { state: 'hidden', timeout: 3000 });
    // In the page's body only the fold's own Show, the table's sorting headings and each game's name are buttons.
    const buttons = await page.$$eval('#tidy .tidybody button', (bs) => bs.filter((b) => !b.closest('.tidyth') && !b.classList.contains('tidyfoldhead') && !b.classList.contains('tidyopen')).map((b) => b.textContent.trim()));
    if (buttons.length) throw new Error('buttons on Games: ' + JSON.stringify(buttons));
    // Hide is in More, as on every library's page: Show in Finder and Hide, and Check again for what there is to file.
    await page.click('.tidytools .tidymore > button');
    const more = await page.$$eval('.tidymoremenu [role=menuitem]', (bs) => bs.map((b) => b.textContent.trim()));
    if (JSON.stringify(more) !== JSON.stringify(['Show in Finder', 'Check again', 'Hide'])) throw new Error('More on Games: ' + JSON.stringify(more));
    await page.keyboard.press('Escape');
    if (await page.evaluate(() => document.querySelector('main').scrollHeight > document.querySelector('main').clientHeight + 1)) throw new Error('Games doesn’t fit the window');
  } },
  // One shape for every library's page: its header across, what could be tidier (and the work under way) on the left,
  // genres and what was done on the right, side by side in a wide window.
  { name: 'Library: no library page keeps the old two-column shape', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    // Music, Movies, TV and Books are done the new way (a line, folds, a table): no two columns, no Can be tidier card.
    for (const t of ['Music', 'Movies', 'TV', 'Books']) {
      await tidyTab(page, t);
      await page.waitForSelector('#tidy .tidymusic .tidyfolds', { timeout: 5000 });
      if (await page.locator('#tidy .tidydash, #tidy .fx-widget.tidyneeds').count()) throw new Error(`${t} still has the two-column page`);
    }
    // Movies' shrinking is its line across the top, above its folds, not a card in a column.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyvideo > .tidyshrink:first-child', { timeout: 3000 });
  } },
  // The swap's five steps stay in sight until Step 5 (the old library freed), then go; at Step 4 (verified, the owner's
  // swap) they show, as 'Music opens on its steps' checks.
  { name: 'Library: Music keeps its five steps until the old library is freed', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'freed', inUse: undefined } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 5000 });
    if (await page.locator('#tidy .tidyswap, #tidy .tidytrack').count()) throw new Error('the steps stay once the old library is freed');
  } },
  // Games to file: one line and its Preview; the sheet lists what goes where by console and files only from its own button;
  // then the line says what was filed, with Undo, and the job's card is gone.
  { name: 'Library: Games says what’s to file, previews it, files it and offers Undo', screen: 'tidy', mock: { folded: true, tidy: gamesToFile, tidyEvents: { 'games file': [{ type: 'ok', text: '212 filed' }, { type: 'result', action: 'file', ok: true, filed: 212 }] }, tidyAfter: { 'games file': { tidy: gamesFiled }, 'games undo': { tidy: gamesToFile } } }, run: async (page) => {
    await tidyTab(page, 'Games');
    const line = '#tidyGamesFiling';
    await page.waitForSelector(`${line} :text-is("212 games to file")`, { timeout: 5000 });
    if (await page.locator(`${line} .boxrow`).count() !== 1 || await page.locator(`${line} button`).count() !== 1) throw new Error('more than one line');
    if (!(await page.textContent('#tidyGamesLook .tidyfoldsub')).includes('2 files')) throw new Error('what needs a look isn’t said');
    if ((await page.textContent('#tidyMenu [data-tab="games"] .total')) !== '1') throw new Error('the menu doesn’t say one thing waits');
    await page.click(`${line} button:text-is("Preview")`);
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("File 212 games?")', { timeout: 3000 });
    if (await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) throw new Error('Preview already ran something');
    const said = (await page.textContent('#tidySheet .tidyplangroups')).replace(/\s+/g, ' ');
    for (const t of ['Game Boy Advance210', 'out of Mario', 'and 12 more', 'PlayStation2', '4 files, one game']) if (!said.includes(t)) throw new Error(`the preview doesn’t say ${t}`);
    if (await page.evaluate(() => { const b = document.querySelector('#tidySheet .tidyplangroups'), a = document.querySelector('#tidySheet .actions').getBoundingClientRect(); return b.scrollWidth > b.clientWidth + 1 || a.bottom > innerHeight; })) throw new Error('the list doesn’t fit its sheet');
    await page.click('#tidySheet button:text-is("File 212")');
    await page.waitForSelector(`${line} :text-is("212 games filed")`, { timeout: 5000 });
    if (await page.locator('#tidyJob').count()) throw new Error('the job’s card says it again');
    if (await page.locator('#tidy :text("games to file")').count()) throw new Error('still to file');
    await page.click(`${line} button:text-is("Undo")`);
    await page.click('#tidySheet:not([hidden]) button:text-is("Put them back")');
    await page.waitForSelector(`${line} :text-is("212 games to file")`, { timeout: 5000 });
    const runs = JSON.stringify(await page.evaluate(() => window.__MOCK.tidyRuns));
    if (runs !== JSON.stringify([['games', 'file', ['--apply'], true], ['games', 'undo', ['--apply'], true]])) throw new Error(runs);
  } },
  { name: 'Library: Games with everything in place says nothing about filing', screen: 'tidy', mock: { folded: true, tidy: gamesNeat }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidy .tidygametable .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidyGamesFiling, #tidyGamesLook, #tidyDone, #tidyMenu [data-tab="games"] .total').count()) throw new Error('a line about filing with nothing to file');
  } },
  // A day on, the filing is one of the things done, its Undo there; a filing cut off is finished from its own line.
  { name: 'Library: an older games filing keeps its Undo in Recently done', screen: 'tidy', mock: { folded: true, tidy: gamesOld }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.click('#tidyDone .tidyfoldhead', { timeout: 5000 });
    await page.click('#tidyDone li:has-text("Games filed for RomM") button:text-is("Undo")', { timeout: 3000 });
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the games back?")', { timeout: 3000 });
    if (await page.locator('#tidyGamesFiling').count()) throw new Error('the line hangs around');
  } },
  { name: 'Library: a games filing cut off is finished from its line', screen: 'tidy', mock: { folded: true, tidy: gamesCut }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.click('#tidyGamesFiling button:text-is("Finish")', { timeout: 5000 });
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.tidyRuns) === JSON.stringify([['games', 'file', ['--apply'], true]]), null, { timeout: 3000 });
  } },
  // RomM asks one thing, once: to be connected, so it looks again by itself. Connected, it says nothing.
  { name: 'Library: Games connects RomM once, then says no more of it', screen: 'tidy', mock: { folded: true, tidy: gamesUnseen, rommWait: 900 }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidyRomm :text-is("RomM hasn\'t looked yet")', { timeout: 5000 });
    await page.click('#tidyRomm button:text-is("Connect RomM")');
    await page.waitForSelector('#tidyRomm :text-is("Say yes in RomM")', { timeout: 3000 });
    await page.waitForSelector('#tidyRomm', { state: 'detached', timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.rommAsked) !== 1) throw new Error('RomM was not asked once');
    await page.click('#tidy .tidymore button');
    if (await page.locator('.tidymoremenu [role=menuitem]:text-is("Connect RomM")').count()) throw new Error('More still offers Connect RomM');
  } },
  { name: 'Library: Games says RomM is disconnected, and why connecting didn’t work', screen: 'tidy', mock: { folded: true, tidy: { ...tidy, games: { ...tidy.games, romm: 'again' } }, rommNo: 'RomM was told no' }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.click('#tidyRomm button:text-is("Connect again")', { timeout: 5000 });
    await page.waitForSelector(':text("RomM was told no")', { timeout: 3000 });
    await page.waitForSelector('#tidyRomm button:text-is("Connect again")', { timeout: 3000 });
  } },
  { name: 'Library: Games keeps quiet of RomM until games were filed, with Connect RomM in More', screen: 'tidy', mock: { folded: true, tidy: { ...tidy, games: { ...tidy.games, romm: 'off' } } }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidyPlatforms', { timeout: 5000 });
    if (await page.locator('#tidyRomm').count()) throw new Error('RomM has a line with nothing filed');
    await page.click('#tidy .tidymore button');
    await page.click('.tidymoremenu [role=menuitem]:text-is("Connect RomM")', { timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.rommAsked === 1, null, { timeout: 3000 });
  } },
  // BIOS by console: complete, some, or missing where its games need one; more are added from a zip or a folder picked here.
  { name: 'Library: Games says which consoles have their BIOS files, and adds more', screen: 'tidy', mock: { folded: true, tidy: gamesBiosTidy, tidyEvents: { 'games bios': [{ type: 'ok', text: '3 BIOS files added' }, { type: 'result', action: 'bios', ok: true, added: 3 }] } }, run: async (page) => {
    await tidyTab(page, 'Games');
    if ((await page.textContent('#tidyPlatforms .tidyfoldsub .warn', { timeout: 5000 })).trim() !== '1 without BIOS') throw new Error('the fold doesn’t say one is missing');
    await page.click('#tidyPlatforms .tidyfoldhead');
    const said = async (name) => (await page.textContent(`#tidyPlatforms li:has(strong:text-is("${name}"))`, { timeout: 3000 })).replace(/\s+/g, ' ');
    for (const [name, t] of [['PlayStation', 'BIOS complete'], ['PlayStation 2', 'BIOS missing'], ['Dreamcast', '1 of 3 BIOS files'], ['Game Boy Advance', 'No BIOS files']]) if (!(await said(name)).includes(t)) throw new Error(`${name}: ${await said(name)}`);
    if (/BIOS/.test(await said('Super Nintendo'))) throw new Error('BIOS said for a console with none listed');
    if (await page.locator('#tidyPlatforms li .warn').count() !== 1) throw new Error('an extra BIOS is a warning');
    await page.click('#tidyPlatforms button:text-is("From a folder…")');
    await page.waitForSelector('#tidy .tidymusic', { timeout: 3000 });
    await page.waitForFunction(() => JSON.stringify([window.__MOCK.biosAsked, window.__MOCK.tidyRuns]) === JSON.stringify([[false], [['games', 'bios', ['chosen', '--apply'], false]]]), null, { timeout: 3000 });
    await page.waitForSelector('#tidyJob :text("3 BIOS files added")', { timeout: 3000 });
  } },
  // From another computer or a phone, the list can be read; filing and Undo are the Mac's.
  { name: 'Library: Games are filed on the Mac only, their preview read anywhere', screen: 'tidy', mock: { ...mirrorMock, folded: true, tidy: { ...gamesToFile, games: { ...gamesToFile.games, last: { scan: { ...gamesToFile.games.last.scan, result: { ...gamesToFile.games.last.scan.result, bios: gamesBiosTidy.games.last.scan.result.bios } } } } } }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.click('#tidyGamesFiling button:text-is("Preview")', { timeout: 5000 });
    await page.waitForSelector('#tidySheet:not([hidden]) .hostonly:has-text("File 212")', { timeout: 3000 });
    if (await page.locator('#tidySheet .actions button:not(:text-is("Close"))').count()) throw new Error('it can be filed from here');
    await page.click('#tidySheet button:text-is("Close")');
    await page.click('#tidyPlatforms .tidyfoldhead');
    if (await page.locator('#tidyPlatforms button:has-text("From a")').count()) throw new Error('BIOS files can be added from here');
  } },
  // Games' Platforms, opened: each platform with its console, its games, and how many BIOS files where it keeps any.
  { name: 'Library: Games’ platforms open to each console and its BIOS files', screen: 'tidy', mock: { folded: true }, run: async (page) => {
    await tidyTab(page, 'Games');
    await page.click('#tidyPlatforms .tidyfoldhead');
    await page.waitForSelector('#tidyPlatforms .tidyfoldrows li', { timeout: 3000 });
    const rows = await page.$$eval('#tidyPlatforms .tidyfoldrows li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 7 || !rows[0].includes('Super Nintendo') || !rows[0].includes('412 games')) throw new Error(JSON.stringify(rows));
    if (await page.locator('#tidyPlatforms li .tidyplatformicon').count() !== 7) throw new Error('a platform without its console');
    await page.waitForSelector('#tidyPlatforms li:has-text("PlayStation"):has-text("3 BIOS files")', { timeout: 3000 });
    if (await page.locator('#tidyPlatforms li:has-text("Super Nintendo"):has-text("BIOS")').count()) throw new Error('BIOS said for a platform with none');
    if (await page.locator('#tidyPlatforms li:has-text("roms/")').count()) throw new Error('a folder path under a platform');
  } },
  // Music's albums as Finder lists files: newest first; a column's heading sorts by it (again turns it round); typing finds;
  // 100 to a page; the number columns' headings line up with their figures; the page itself never scrolls at 1280×800
  // (the albums scroll inside the table, its headings fixed); an album with lyrics files for none of its songs is amber.
  { name: 'Library: Music’s albums sort by a heading, find by typing, page by 100, and fit the window', screen: 'tidy', mock: { folded: true, tidyItemCount: 250 }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidytr[title]', { timeout: 5000 });
    if ((await page.textContent('#tidy .tidypager .muted')).trim() !== '1–100 of 250') throw new Error('the pager says ' + await page.textContent('#tidy .tidypager .muted'));
    const titles = () => page.$$eval('#tidy .tidytr[title] .t', (ts) => ts.map((t) => t.textContent));
    await page.click('#tidy .tidyth button:text-is("Album")');
    // A–Z as the Mac sorts (by the lower-cased title), once the page has come back.
    const sorted = (desc) => page.waitForFunction((desc) => {
      const t = [...document.querySelectorAll('#tidy .tidytr[title] .t')].map((x) => x.textContent.toLowerCase());
      return t.length > 1 && t.every((x, i) => !i || (desc ? t[i - 1] >= x : t[i - 1] <= x));
    }, desc, { timeout: 3000 }).catch(async () => { throw new Error(`not ${desc ? 'Z–A' : 'A–Z'}: ` + (await titles()).slice(0, 4).join(', ')); });
    await page.waitForSelector('#tidy .tidyth[aria-sort="ascending"]:has-text("Album")', { timeout: 3000 });
    await sorted(false);
    await page.click('#tidy .tidyth button:has-text("Album")');
    await page.waitForSelector('#tidy .tidyth[aria-sort="descending"]:has-text("Album")', { timeout: 3000 });
    await sorted(true);
    await page.click('#tidy .tidypager button:text-is("Next")');
    await page.waitForFunction(() => document.querySelector('#tidy .tidypager .muted')?.textContent.trim() === '101–200 of 250', null, { timeout: 3000 });
    // The number columns: each heading's right edge is its figures' right edge.
    const edges = await page.evaluate(() => {
      const head = [...document.querySelectorAll('#tidy .tidythead > *')], row = [...document.querySelector('#tidy .tidytr[title]').children];
      return [3, 4, 5].map((i) => { const b = head[i].querySelector('button') || head[i]; const r = document.createRange(); r.selectNodeContents(b); const c = row[i]; const rc = document.createRange(); rc.selectNodeContents(c); return [Math.round(r.getBoundingClientRect().right), Math.round(rc.getBoundingClientRect().right)]; });
    });
    if (edges.some(([h, c]) => Math.abs(h - c) > 12)) throw new Error('a number heading off its figures: ' + JSON.stringify(edges));
    // The page fits: the table scrolls, not the window.
    const fit = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollHeight - m.clientHeight; });
    if (fit > 1) throw new Error(`the page scrolls ${fit}px at 1280×800`);
    await page.fill('#tidy .tidyalbums input[type=search]', 'Radiohead');
    await page.waitForFunction(() => { const r = [...document.querySelectorAll('#tidy .tidytr[title]')]; return r.length && r.every((x) => x.textContent.includes('Radiohead')); }, null, { timeout: 3000 })
      .catch(async () => { throw new Error('finding Radiohead shows ' + (await titles()).slice(0, 4).join(', ')); });
    await page.fill('#tidy .tidyalbums input[type=search]', 'no such album anywhere');
    await page.waitForSelector('#tidy .tidyempty:has-text("No album matches")', { timeout: 3000 });
    await page.fill('#tidy .tidyalbums input[type=search]', 'Rumours');
    await page.waitForSelector('#tidy .tidytr[title]:has-text("Rumours") .warn:text-is("0/11")', { timeout: 3000 });
    // An album the lyrics check hasn't read yet: a dash, not a made-up 0 in amber (the owner, Dec 20: "the lyrics
    // counter is incorrect"; most lyrics are written into the songs, so .lrc files alone said 0 everywhere).
    await page.fill('#tidy .tidyalbums input[type=search]', 'Lemonade');
    await page.waitForFunction(() => { const r = document.querySelector('#tidy .tidytr[title="Beyoncé/Lemonade (2016)"]'); return r && r.children[4].textContent === '—' && !r.children[4].classList.contains('warn'); }, null, { timeout: 3000 })
      .catch(async () => { throw new Error('Lemonade, never checked: ' + await page.textContent('#tidy .tidytr[title="Beyoncé/Lemonade (2016)"]')); });
  } },
  // The first read of a big library on a USB drive takes a while (the owner, Dec 20: "it just took a bit to index"): the
  // table says it is reading, not an empty table, then the albums.
  { name: 'Library: a slow first read says Reading your albums…, then shows them', screen: 'tidy', mock: { folded: true, tidyItemsDelay: 1500 }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyreading:has-text("Reading your albums…")', { timeout: 1200 });
    if (await page.locator('#tidy .tidyempty:has-text("No albums here yet")').count()) throw new Error('No albums here yet while it reads');
    await page.waitForSelector('#tidy .tidytr[title]', { timeout: 5000 });
    if (await page.locator('#tidy .tidyreading').count()) throw new Error('Reading… stayed with the albums in');
  } },
  // Books in Music's shape: the review is one line that opens into its changes (the table steps aside meanwhile), then the
  // folds, then every book with its author, formats and size; no Can be tidier card, no header card.
  { name: 'Library: Books is a review line, folds and a table of books with their formats', screen: 'tidy', mock: { folded: true }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidybooktable .tidytr[title]', { timeout: 5000 });
    const heads = await page.$$eval('#tidy .tidybooktable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(heads) !== JSON.stringify(['Cover', 'Title', 'Author', 'Format', 'Size'])) throw new Error('columns: ' + JSON.stringify(heads));
    const row = (await page.textContent('#tidy .tidybooktable .tidytr[title^="James S. A. Corey/Leviathan Wakes"]')).replace(/\s+/g, ' ').trim();
    if (row !== 'Leviathan WakesJames S. A. CoreyEPUB, PDF9.8 MB') throw new Error('Leviathan Wakes reads ' + row);
    if (await page.locator('#tidy .tidyhero, #tidy .tidydash, #tidy .fx-widget.tidyneeds').count()) throw new Error('the old header or Can be tidier card on Books');
    const fit = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollHeight - m.clientHeight; });
    if (fit > 1) throw new Error(`Books scrolls ${fit}px at 1280×800`);
    // Look…: the line becomes the review, its changes open under it, and the table steps aside until it's applied.
    await page.click('#tidy .tidyreviewline button:text-is("Look…")');
    await page.waitForSelector('#tidyReview .tidychanges li', { timeout: 5000 });
    if (await page.locator('#tidy .tidybooktable').count()) throw new Error('the table stays beside the open review');
    if ((await page.textContent('#tidyReview .tidyreviewline .grow')).trim() !== 'The review · 2 of 2 to change · 1 left alone, it looks misfiled') throw new Error('the line: ' + await page.textContent('#tidyReview .tidyreviewline .grow'));
    // More › Review again runs a new review.
    await page.click('#tidy .tidymore > button');
    await page.click('#tidy .tidymoremenu [role=menuitem]:text-is("Review again")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'books' && r[1] === 'review'), null, { timeout: 5000 });
  } },
  // The owner's TV (Dec 20): 4 of 26 shows had a genre to read. What had none can be listed too.
  { name: 'Library: shows with no genre are a choice of their own', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv'
    ? { ...l, last: { ...(l.last || {}), 'genre-counts': tidyRun('genre-counts', 1, { items: 26, unplaced: 22, each: true, source: 'nfo', genres: { Comedy: 4 } }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidygenre', { timeout: 5000 });
    const opts = await page.$$eval('#tidy .tidygenre option', (os) => os.map((o) => o.textContent));
    if (JSON.stringify(opts) !== JSON.stringify(['All genres', 'Comedy (20)', 'No genre (20)'])) throw new Error('genres: ' + JSON.stringify(opts));
    await page.selectOption('#tidy .tidygenre', 'genre:');
    await page.waitForFunction(() => (window.__MOCK.tidyItemCalls || []).some((c) => c[5] === 'genre:'), null, { timeout: 3000 });
  } },
  // Audiobooks and Comics in Music's shape: To do and Recently done folded to a line each, one under another, then every
  // audiobook (book, author, size) or series (issues, size) in a table; no header card, no Can be tidier card, no podcasts
  // (a page of their own); Scan again or Check again in More.
  { name: 'Library: Audiobooks is folds and a table of audiobooks', screen: 'tidy', mock: { folded: true, tidy: absMatched }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyaudiobooktable .tidytr[title]', { timeout: 5000 });
    if ((await page.textContent('#tidy .header .lead')).trim() !== '40 audiobooks') throw new Error('the first line: ' + await page.textContent('#tidy .header .lead'));
    const heads = await page.$$eval('#tidy .tidyaudiobooktable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(heads) !== JSON.stringify(['Cover', 'Book', 'Author', 'Size'])) throw new Error('columns: ' + JSON.stringify(heads));
    const row = (await page.textContent('#tidy .tidyaudiobooktable .tidytr[title="Andy Weir/Project Hail Mary"]')).replace(/\s+/g, ' ').trim();
    if (row !== 'Project Hail MaryAndy Weir1.1 GB') throw new Error('Project Hail Mary reads ' + row);
    const boxes = await page.$$eval('#tidyTodo, #tidyDone, #tidy .tidyaudiobooktable', (es) => es.map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.left), Math.round(r.width), Math.round(r.top), Math.round(r.bottom)]; }));
    if (boxes.length !== 3 || boxes.some(([l, w]) => l !== boxes[0][0] || w !== boxes[0][1])) throw new Error('not one column: ' + JSON.stringify(boxes));
    if (boxes.some(([, , t], i) => i && t < boxes[i - 1][3])) throw new Error('not one under another: ' + JSON.stringify(boxes));
    if (await page.locator('#tidy .tidyfoldhead[aria-expanded="true"]').count()) throw new Error('a fold open by default');
    if (await page.locator('#tidyPodcasts').count()) throw new Error('the Podcasts fold is still on Audiobooks');
    if (await page.locator('#tidy .tidyhero, #tidy .tidydash, #tidy .fx-widget').count()) throw new Error('the old header, Can be tidier or Podcasts card on Audiobooks');
    const fit = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollHeight - m.clientHeight; });
    if (fit > 1) throw new Error(`Audiobooks scrolls ${fit}px at 1280×800`);
    await page.click('#tidy .tidymore > button');
    await page.click('#tidy .tidymoremenu [role=menuitem]:text-is("Scan again")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'audiobooks' && r[1] === 'scan'), null, { timeout: 5000 });
  } },
  { name: 'Library: Comics is folds and a table of series, with Comic Vine’s credit under it', screen: 'tidy', mock: { folded: true, tidy: comicsChecked }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await tidyTab(page, 'Comics');
    await page.waitForSelector('#tidy .tidycomictable .tidytr[title]', { timeout: 5000 });
    if ((await page.textContent('#tidy .header .lead')).trim() !== '240 comics · 96 GB') throw new Error('the first line: ' + await page.textContent('#tidy .header .lead'));
    const heads = await page.$$eval('#tidy .tidycomictable .tidythead [role=columnheader]', (hs) => hs.map((h) => h.textContent.replace(/[▾▴]/g, '').trim()));
    if (JSON.stringify(heads) !== JSON.stringify(['Cover', 'Series', 'Issues', 'Size'])) throw new Error('columns: ' + JSON.stringify(heads));
    const row = (await page.textContent('#tidy .tidycomictable .tidytr[title="Saga"]')).replace(/\s+/g, ' ').trim();
    if (row !== 'Saga66 issues3.9 GB') throw new Error('Saga reads ' + row);
    const [table, credit] = await page.$$eval('#tidy .tidycomictable, #tidy .tidycredit', (es) => es.map((e) => e.getBoundingClientRect().toJSON()));
    if (!credit || credit.top < table.bottom) throw new Error('Comic Vine’s credit is not under the series');
    if (await page.locator('#tidy .tidyhero, #tidy .tidydash, #tidy .fx-widget').count()) throw new Error('the old header or Can be tidier card on Comics');
    const fit = await page.evaluate(() => { const m = document.querySelector('main'); return m.scrollHeight - m.clientHeight; });
    if (fit > 1) throw new Error(`Comics scrolls ${fit}px at 1280×800`);
    await page.click('#tidy .tidymore > button');
    await page.click('#tidy .tidymoremenu [role=menuitem]:text-is("Check again")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'comics' && r[1] === 'scan'), null, { timeout: 5000 });
  } },
  // Without Comic Vine's key there's nothing to check again: More doesn't offer it (To do asks for the key).
  { name: 'Library: Comics without a key has no Check again in More', screen: 'tidy', mock: { tidy: comicsNoKey }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.waitForSelector('#tidy li:has-text("Add a Comic Vine key")', { timeout: 5000 });
    await page.click('#tidy .tidymore > button');
    const items = await page.$$eval('#tidy .tidymoremenu [role=menuitem]', (is) => is.map((i) => i.textContent.trim()));
    if (items.some((i) => /again/.test(i))) throw new Error('More offers ' + JSON.stringify(items));
    if (await page.locator('#tidy .tidycredit').count()) throw new Error('Comic Vine’s credit before any check');
  } },
];
