// Library's smokes for each library's tab: Music (lyrics, genres, its steps), Movies and TV (duplicates, Shrinking,
// missing episodes), Books (the review), Audiobooks (Merge, the match through Audiobookshelf) and podcasts, and Comics.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { absMatched, absTidy, comicsChecked, comicsFiled, comicsLeft, comicsNoKey, podsBehind, podsDown, podsUp, shrinking, tidy, tidyAway, tidyRun } from '../fixtures/library.mjs';
import { shrinkShot, tidyTab } from '../fixtures/steps-library.mjs';

export const libraryTabsSmokes = [
  // Comics without Comic Vine's key: the one row asks for it, and opens Settings at it; nothing else is offered.
  { name: "Tidy Up: Comics asks for Comic Vine's key first, and opens Settings at it", screen: 'tidy', mock: { tidy: comicsNoKey }, run: async (page) => {
    await tidyTab(page, 'Comics');
    await page.click('#tidy li:has-text("Add a Comic Vine key") button:text-is("Add key…")', { timeout: 5000 });
    await page.waitForSelector('#setting-COMICVINE_API_KEY', { state: 'visible', timeout: 5000 });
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
    await page.hover(`${row} .tidyhint`);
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
    const box = '#tidy .tidygenres';
    await page.waitForSelector(`${box} button:text-is("Count again")`, { timeout: 5000 });
    const text = await page.textContent(box);
    if (!text.includes('Counted 4 films: none has a genre yet.') || !text.includes('Jellyfin › Dashboard › API Keys')) throw new Error('the box says ' + text);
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
  { name: 'Tidy Up: lyrics say what came of every song, and Overview counts only those still to ask', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 9120, plain: 2210, none: 40, not_found: 2362, instrumental: 200 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'ok', text: 'Lyrics added to 3,348 songs; 1,181 plain ones replaced by time-synced' }, { type: 'note', text: '2,362 aren’t on LRCLIB yet: asked again in a month' },
      { type: 'note', text: '200 are instrumentals' }, { type: 'result', action: 'lyrics', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneeds li:has-text("could get lyrics")';
    await page.waitForSelector(row, { timeout: 5000 });
    const text = await page.textContent(row);
    if (!text.includes('40 songs could get lyrics') || !text.includes('2,362 songs without online lyrics yet')) throw new Error('the row says ' + text);
    await page.click(`${row} button:text-is("Add lyrics")`);
    await page.waitForSelector('#tidyJob h2:text-is("Lyrics added to 3,348 songs; 1,181 plain ones replaced by time-synced")', { timeout: 5000 });
    // Each line, with its dot, in the technical log (the card says what changed).
    await page.click('#tidyJob .joblog summary');
    await page.waitForSelector('#tidyJob .tidylines li', { timeout: 3000 });
    const lines = await page.$$eval('#tidyJob .tidylines li', (ls) => ls.map((l) => [l.querySelector('.dot')?.className.trim(), l.textContent.trim()]));
    const note = lines.find((l) => l[1].includes('aren’t on LRCLIB yet'));
    if (!note || note[0] !== 'dot') throw new Error('the note line: ' + JSON.stringify(lines));
    if (!lines.some((l) => l[0] === 'dot ok' && l[1].startsWith('Done: Lyrics added'))) throw new Error('lines: ' + JSON.stringify(lines));
  } },
  // One genre chart: the music library's genres by share; with none counted yet, a button counts them.
  // The genre chart is on the library's own page (Overview has none: the owner, Dec 20, no charts on the front page).
  { name: 'Tidy Up: the genre chart shows a library’s genres by share, on its page only', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenres').count()) throw new Error('a genre chart on the front page');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidygenres svg', { timeout: 5000 });
    const legend = await page.textContent('#tidy .tidygenres');
    for (const w of ['352', 'films', 'Drama', '25%', '2 more']) if (!legend.includes(w)) throw new Error(`the chart has no “${w}”: ${legend}`);
  } },
  { name: 'Tidy Up: with no genres counted, the chart’s button counts them', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: Object.fromEntries(Object.entries(l.last).filter(([k]) => k !== 'genre-counts')) } : l)) } }, run: async (page) => {
    // Movies keeps its counted chart; TV, never counted, offers its own count on its page.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidygenres:has-text("Drama")', { timeout: 3000 });
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidygenres button:text-is("Count genres")', { timeout: 5000 });
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'genre-counts', [], false])) throw new Error(JSON.stringify(runs));
    // Music's page is its steps, its folds and its albums: no chart.
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 3000 });
    if (await page.locator('#tidy .tidygenres').count()) throw new Error('a genre chart on Music');
  } },
  // With more than one library counted, a switch picks whose genres the chart shows, as Finances' cards switch
  // (Tidy Up's look, L4: not a system select box).
  // On a library's page its chart is that library's alone: no switch to another library, and no system select box.
  { name: 'Tidy Up: a library’s genre chart is its own, with no switch', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidygenres:has-text("By genre")', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenres [role="radiogroup"], #tidy .tidygenres select').count()) throw new Error('a switch on a library’s own chart');
  } },
  // Two cards in a row line up as Finances' do (L4): the same height, the same padding, the figure on the same line.
  // On the library page's shell they stand one above the other in its right column: one width, one edge, the same padding.
  { name: 'Tidy Up: Movies’ Genres and Space line up, as Finances’ cards do', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyspace', { timeout: 5000 });
    const [a, b] = await page.$$eval('#tidy .tidygenres, #tidy .tidyspace', (els) => els.map((e) => {
      const r = e.getBoundingClientRect(), cs = getComputedStyle(e), f = e.querySelector('.fx-stat');
      return { top: Math.round(r.top), left: Math.round(r.left), w: Math.round(r.width), bottom: Math.round(r.bottom), pad: cs.padding, fig: f ? Math.round(f.getBoundingClientRect().top - r.top) : -1 };
    }));
    if (a.left !== b.left || a.w !== b.w) throw new Error(`not one column: ${a.left}/${a.w}, ${b.left}/${b.w}`);
    if (!(b.top > a.bottom)) throw new Error(`Space doesn't sit under Genres: ${a.bottom}, ${b.top}`);
    if (a.pad !== b.pad || a.fig !== b.fig) throw new Error(`padding ${a.pad} / ${b.pad}, figure at ${a.fig} / ${b.fig}`);
  } },
  // Merging audiobooks wins space back too: its row says how much, as films' Shrink does, and Needs your OK counts it.
  { name: 'Tidy Up: Merge says what it wins back, as Shrink does', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true, last: { scan: tidyRun('scan', 1, { books: 4, files: 96, bytes: 20e9, saving: 7e9, whole: 170 }) } } : l)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Merge 4 audiobooks")', { timeout: 5000 });
    if ((await page.textContent('#tidy .tidyneeds li:has-text("Merge 4 audiobooks") .tidygain')) !== '7 GB') throw new Error('Needs you: Merge doesn\'t say what it wins back');
    // Each row its own figure; no total "to win back" on the front page (the owner, Dec 20).
    if (/to win back/.test(await page.textContent('#tidy'))) throw new Error('a total to win back on the front page');
    await tidyTab(page, 'Audiobooks');
    const row = page.locator('#tidy .tidyneeds li:has-text("Merge 4 audiobooks")');
    if ((await row.locator('.tidygain').textContent({ timeout: 5000 })) !== '7 GB') throw new Error(`Merge: ${await row.textContent()}`);
  } },
  // A library not counted yet offers it on its own tab, and runs its own count.
  { name: 'Tidy Up: TV’s genres are counted from its tab', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidygenres .empty:text-is("Not counted yet")', { timeout: 3000 });
    await page.click('#tidy .tidygenres button:text-is("Count genres")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'genre-counts', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // Books says little (CLAUDE.md, Say little): genres not counted yet are three words, how they're counted behind ⓘ; and
  // no card of "Nothing yet" when nothing was done to the books (Library audit L13).
  { name: 'Books says little: genres not counted yet, and no empty Recently done', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidygenres .empty:text-is("Not counted yet")', { timeout: 5000 });
    if (await page.locator('#tidy .tidygenres:has-text("See how your books split")').count()) throw new Error('the sentence is still on the card');
    await page.hover('#tidy .tidygenres .tidyhint');
    const tip = page.locator('#tidy .tidygenres .tidyhint [role=tooltip]');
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
    await tidyTab(page, 'Inbox');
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
  // Episodes missing from a season, said on TV's tab with where, and nothing to press.
  { name: 'Tidy Up: TV says which episodes are missing', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 800, bloated: 0, missing: 3, missing_list: [{ show: 'Frieren', season: null, episodes: [2] }, { show: 'The Office (US)', season: 2, episodes: [3, 4] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    const row = '#tidy .tidyneeds li:has-text("3 episodes are missing from 2 shows")';
    const t = await page.textContent(row, { timeout: 3000 });
    if (!t.includes('Frieren: 2 · The Office (US) season 2: 3, 4')) throw new Error('the row says ' + t);
    if (await page.$(`${row} button`)) throw new Error('a button on a row with nothing to do');
    await page.hover(`${row} .tidyhint`);
    const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
    await tip.waitFor({ state: 'visible', timeout: 3000 });
    if ((await tip.textContent()) !== 'From gaps in the file names') throw new Error('ⓘ says ' + (await tip.textContent()));
  } },
  // Sonarr's list where it answered (L1): a missing finale and a special, said as specials, and the ⓘ names Sonarr.
  { name: 'Tidy Up: TV says which episodes Sonarr counts missing, a finale and a special', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, stage: 'scanned', last: { scan: tidyRun('scan', 2, { files: 800, bloated: 0, missing: 2, missing_from: 'sonarr', missing_list: [{ show: 'The Office (US)', season: 0, episodes: [3] }, { show: 'The Office (US)', season: 2, episodes: [22] }] }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'TV');
    const row = '#tidy .tidyneeds li:has-text("2 episodes are missing from 1 show")';
    const t = await page.textContent(row, { timeout: 3000 });
    if (!t.includes('The Office (US) specials: 3 · The Office (US) season 2: 22')) throw new Error('the row says ' + t);
    if (t.includes('From Sonarr')) throw new Error('where the list came from is on the row, not behind the ⓘ');
    await page.hover(`${row} .tidyhint`);
    const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
    await tip.waitFor({ state: 'visible', timeout: 3000 });
    if ((await tip.textContent()) !== 'From Sonarr: monitored, aired, no file') throw new Error('ⓘ says ' + (await tip.textContent()));
  } },
  // What Jellyfin shows with no poster: named, and one button asks it to look again.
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
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Making 1 film smaller")', { timeout: 3000 });
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidydone li:has-text("Nothing went missing")', { timeout: 3000 });
    if (await page.$('#tidy .tidydone li:has-text("Nothing went missing") .warn')) throw new Error('Nothing went missing reads as a warning');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink .fx-figure:has-text("1 left")', { timeout: 3000 });
    if (!(await page.textContent('#tidy .tidyspace')).includes('Tdarr: HEVC, English only')) throw new Error('the language is not named: ' + (await page.textContent('#tidy .tidyspace')));
    if (!(await page.textContent('#tidy .tidyneeds')).includes('H.264')) throw new Error('the reason is not given');
    if (await page.$('#tidy li:has-text("H264")')) throw new Error('H264 is written without its dot');
  } },
  { name: 'Tidy Up: a book left alone in the review goes to apply as --skip', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy .tidyneeds button:text-is("Look…")');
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
    await page.click('#tidy .tidyneeds button:text-is("Look…")');
    await page.waitForSelector('#tidyReviewError [role=alert]:text-is("Couldn\'t read the last review: Calibre\'s database is locked")', { timeout: 5000 });
    if (await page.locator('#tidy :text("Every book already looks tidy"), #tidy :text("Your books are tidy")').count()) throw new Error('it says the books are tidy');
    const lead = await page.textContent('#tidy .header .lead');
    if (!lead.includes('6 things need your OK')) throw new Error(`the count changed: ${lead}`);
    await page.click('#tidyReviewError button:text-is("Try again")');
    await page.waitForSelector('#tidyReview :text-is("Project Hail Mary (Unabridged)")', { timeout: 5000 });
  } },
  // Look… on the Books tab used to open the tab it was on: it shows the review and takes the keyboard there.
  // Books opens on its row (how many could look tidier, Look…), not a box of the review: Look… opens it there.
  { name: 'Tidy Up: Look… on Books shows the review and moves the keyboard to it', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("2 books could look tidier") button:text-is("Look…")', { timeout: 5000 });
    if (await page.locator('#tidy .tidyreview').count()) throw new Error('the review is open before Look…');
    await page.focus('#tidy .tidyneeds button:text-is("Look…")');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => !!document.activeElement?.closest('#tidyReview'), null, { timeout: 5000 });
  } },
  // Music's space is its header's: no card that is one figure the header already shows, and
  // Genres takes the whole row rather than leave half of it empty. Tdarr's row says what it holds, not that it has
  // finished it.
  { name: 'Tidy Up: Music’s space is in its first line, with no card repeating it, and Tdarr’s row says what it is shrinking', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForFunction(() => document.querySelector('#tidy .header .lead')?.textContent === '13,932 songs · 520 GB · /Volumes/Hobbies/music', null, { timeout: 5000 })
      .catch(async () => { throw new Error('Music’s first line: ' + await page.textContent('#tidy .header .lead')); });
    if (await page.locator('#tidy .tidyspace, #tidy .tidyhero, #tidy .tidyfacts').count()) throw new Error('a card repeats the first line’s figures');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink', { timeout: 5000 });
    // The Space card's notes sit at the card's own gap.
    const gaps = await page.$$eval('#tidy .tidyspace > p.fx-sub', (ps) => ps.map((p) => parseFloat(getComputedStyle(p).marginTop) + parseFloat(getComputedStyle(p).marginBottom)));
    if (gaps.some((g) => g > 0)) throw new Error(`margins on the Space card's notes: ${gaps}`);
  } },
  // Books said "isn't a Calibre library": a folder of books with no metadata.db. Books offers Make a
  // Calibre library (and no review, which can't read them yet), asks first, then runs it with its yes.
  { name: 'Tidy Up: books with no Calibre library offer to make one, after asking', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, last: {}, noCalibre: true, loose: 301 } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Books');
    const row = '#tidy .tidyneeds li:has-text("Make a Calibre library from your 301 books")';
    await page.waitForSelector(row, { timeout: 5000 });
    if (await page.$('#tidy .tidyneeds li:has-text("Look over your books")')) throw new Error('a review is offered with no library to read');
    // Nor the review's list or a genre count, which read Calibre's database.
    if (await page.$('#tidyReview') || await page.$('#tidy .fx-board button:text-is("Count genres")')) throw new Error('the review or genres shown with no library');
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
    if (await page.locator('#tidy .tidyshrink .tidyon').count()) throw new Error('a film is shown as on while Tdarr is away');
    if (await page.locator('#tidy .tidyshrink :text("All done in")').count()) throw new Error('a time is given while Tdarr is away');
    await shrinkShot(page, 'away');
  } },
  // Movies has a card of what Tdarr is shrinking,
  // in plain words (how many left, the film it is on and how far, roughly when all are done), the pace on hover; the
  // row that said it on the tab is gone from Can be tidier (Overview keeps it, with the film and when).
  { name: 'Tidy Up: the Shrinking card says how many are left, the film on, and when all are done', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds li:has(strong:text-is("Making 4 films smaller")):has-text("Heat (1995) · all done in about 3 hours")', { timeout: 5000 });
    await shrinkShot(page, 'overview');
    await tidyTab(page, 'Movies');
    const card = '#tidy .tidyshrink';
    await page.waitForSelector(`${card} h2:text-is("Shrinking")`, { timeout: 5000 });
    if ((await page.textContent(`${card} .fx-figure`)).trim() !== '4 left') throw new Error('left: ' + await page.textContent(`${card} .fx-figure`));
    await page.waitForSelector(`${card} .fx-caption span[title="About 50 min each"]:text-is("All done in about 3 hours")`, { timeout: 2000 });
    await page.waitForSelector(`${card} .tidyon li:has(strong:text-is("Heat (1995)")):has-text("40% · 30 min left")`, { timeout: 2000 });
    if (await page.locator('#tidy .tidyneeds li:has-text("Making 4 films smaller")').count() !== 0) throw new Error('the tab still has the Making… row beside its card');
    await shrinkShot(page, 'on');
    await page.click(`${card} button:text-is("Apply smaller files")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['movies', 'collect', [], false])) throw new Error(JSON.stringify(runs));
    // TV has nothing with Tdarr: no card.
    await tidyTab(page, 'TV');
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (await page.locator(card).count()) throw new Error('a Shrinking card with nothing with Tdarr');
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
    await page.waitForSelector('#tidy .tidyshrink .fx-figure:has-text("4 left")', { timeout: 5000 });
    if (await page.locator('#tidy .tidyshrink .tidyon, #tidy .tidyshrink .fx-caption').count()) throw new Error('a film or a time made up between videos');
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
    await page.waitForSelector('#tidyReview :text-matches("^Applied .+ ago: the books in it were changed")', { timeout: 5000 });
    if (await page.locator('#tidyReview button:has-text("Apply to")').count()) throw new Error('it offers to apply the same changes again');
    await page.waitForSelector('#tidyReview button:text-is("Undo the last apply")', { timeout: 3000 });
  } },
  { name: 'Tidy Up: after an apply is undone, the review is offered again', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2 }), undo: tidyRun('undo', 0.2, {}) } } : l)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li:has-text("2 books could look tidier")', { timeout: 5000 });
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidy .tidyneeds button:text-is("Look…")', { timeout: 5000 });
    await page.click('#tidy .tidyneeds button:text-is("Look…")');
    await page.waitForSelector('#tidyReview button:text-is("Apply to 2 books…")', { timeout: 5000 });
  } },
  { name: 'Tidy Up: Music opens on its steps, each done one with when, and freeing the space next', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyswap', { timeout: 3000 });
    const steps = await page.$$eval('#tidy .tidyswap .tidyswapstep', (ls) => ls.map((l) => `${l.classList.contains('done') ? 'done' : 'now'}:${l.textContent.replace('✓', '').trim()}`));
    if (JSON.stringify(steps) !== JSON.stringify(['done:Scanned', 'done:Built', 'done:Swapped', 'done:Checked', 'now:5Free the old library · Step 5 of 5'])) throw new Error(`steps: ${JSON.stringify(steps)}`);
    // Each done step says when, on hover; the next one's button is at the bar's end.
    if (!/ago$/.test(await page.getAttribute('#tidy .tidyswap .tidyswapstep.done >> nth=0', 'title') || '')) throw new Error('a done step does not say when');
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
      await page.hover(`${row(title)} .tidyhint`);
      const tip = page.locator(`${row(title)} .tidyhint [role=tooltip]`);
      await tip.waitFor({ state: 'visible', timeout: 3000 });
      if ((await tip.textContent()) !== hint) throw new Error(`${title}: ⓘ says ${await tip.textContent()}`);
      await page.mouse.move(0, 0);
    };
    // The swap's next step is Needs you's on the front page (Music shows it in its steps' bar).
    await check('Free the old music library', 'Every song made it', '68 copies set aside go with it, to the Trash');
    await tidyTab(page, 'Music');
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
    await page.click('#tidy .tidyneeds button:text-is("Look…")');
    await page.waitForSelector('#tidyReview button.primary:has-text("Apply to")', { timeout: 5000 });
    const mains = await page.$$eval('#tidy .tidybody button.primary, #tidy .tidybody .btn.primary', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    if (mains.length !== 1 || !/^Apply to/.test(mains[0])) throw new Error('main buttons: ' + mains.join(' | '));
    if (!(await page.isVisible('#tidy .tidyneeds button:has-text("Look…")'))) throw new Error('Look… is gone, not quiet');
  } },
  // Podcasts (left alone, they drift and stall): where podcasts show, a few words while all keep up; each that can't, with why, in amber; the how behind ⓘ.
  { name: 'Podcasts: all keeping up in a few words', screen: 'tidy', mock: { tidy: podsUp }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    const card = page.locator('#tidy .tidypodcasts');
    await card.locator('.empty:text-is("All keeping up")').waitFor({ timeout: 5000 });
    if ((await card.locator('.fx-actions .muted').first().textContent()) !== '9 podcasts') throw new Error('the count: ' + (await card.locator('.fx-actions .muted').first().textContent()));
    if (await card.locator('li').count()) throw new Error('rows while all keep up');
    await card.locator('.tidyhint').hover();
    await card.locator('[role=tooltip]').waitFor({ state: 'visible', timeout: 3000 });
    if (!/asks Audiobookshelf for any new episode it missed/.test(await card.locator('[role=tooltip]').textContent())) throw new Error('ⓘ: ' + (await card.locator('[role=tooltip]').textContent()));
    // What Library caught up is in the tab's Recently done.
    await page.waitForSelector('#tidy .tidydone li:has-text("Podcast episodes caught up"):has-text("3 episodes · The Daily")', { timeout: 3000 });
  } },
  { name: "Podcasts: each that can't keep up says why, where podcasts show", screen: 'tidy', mock: { tidy: podsBehind }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    const rows = await page.$$eval('#tidy .tidypodcasts li', (ls) => ls.map((l) => [l.querySelector('strong').textContent, l.querySelector('.warn')?.textContent]));
    if (JSON.stringify(rows) !== JSON.stringify([['Hardcore History', 'Feed not answering'], ['The Daily', "1 episode won't download"]])) throw new Error(JSON.stringify(rows));
    if (await page.locator('#tidy .tidypodcasts .empty').count()) throw new Error('"All keeping up" beside the ones behind');
    // Not a banner across the top, nor in Needs your OK: where the podcasts are.
    await tidyTab(page, 'Inbox');
    if (await page.locator('#tidy :text("Feed not answering")').count()) throw new Error('said on Overview');
  } },
  { name: "Podcasts: Audiobookshelf not answering is said on the card", screen: 'tidy', mock: { tidy: podsDown }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidypodcasts li:has(strong:text-is("Audiobookshelf isn\'t answering")) .warn', { timeout: 5000 });
  } },
  { name: 'Podcasts: no card before Library has looked', screen: 'tidy', mock: { tidy: { ...podsUp, podcasts: undefined } }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .tidyhero, #tidy .fx-board .fx-widget', { timeout: 5000 });
    if (await page.locator('#tidy .tidypodcasts').count()) throw new Error('a Podcasts card with nothing looked at');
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
    if (!(await page.textContent('#tidy .header .lead')).endsWith('/Volumes/Hobbies/music')) throw new Error('the first line: ' + await page.textContent('#tidy .header .lead'));
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyhero', { timeout: 5000 });
    if ((await page.textContent('#tidy .tidyhero h2')).trim() !== '/Volumes/Hobbies/movies') throw new Error('the card repeats the name: ' + await page.textContent('#tidy .tidyhero h2'));
  } },
  // The sidebar: how many things wait in each library, as Overview counts them (a plain number, never a badge); a library
  // whose folder isn't there is dimmed with its words, and has no count.
  { name: 'Library: the sidebar counts what waits in each library, and dims one that is away', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyMenu .tidymenuitem[data-tab="music"]', { timeout: 5000 });
    const counts = await page.$$eval('#tidyMenu .tidymenuitem', (bs) => Object.fromEntries(bs.map((b) => [b.dataset.tab, b.querySelector('.total')?.textContent || ''])));
    if (JSON.stringify(counts) !== JSON.stringify({ overview: '', music: '2', movies: '2', tv: '1', books: '1', audiobooks: '', comics: '', games: '' })) throw new Error(JSON.stringify(counts));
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
  // Games: RomM's platforms, each with its games, read only: no button that files, renames or moves.
  { name: 'Library: Games lists each platform with its games, and nothing that changes a file', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidy .tidyplatforms li', { timeout: 5000 });
    const rows = await page.$$eval('#tidy .tidyplatforms li', (ls) => ls.map((l) => l.textContent.replace(/\s+/g, ' ').trim()));
    if (rows.length !== 7 || !rows[0].includes('Super Nintendo') || !rows[0].includes('412 games')) throw new Error(JSON.stringify(rows));
    const buttons = await page.$$eval('#tidy .fx-board button', (bs) => bs.map((b) => b.textContent.trim()));
    if (JSON.stringify(buttons) !== JSON.stringify(['Hide'])) throw new Error('buttons on Games: ' + JSON.stringify(buttons));
  } },
  // One shape for every library's page: its header across, what could be tidier (and the work under way) on the left,
  // genres and what was done on the right, side by side in a wide window.
  { name: 'Library: every library page puts what could be tidier beside its genres', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    // Music is done the new way (steps, folds, albums); the others keep this shape until they are too.
    for (const t of ['Movies', 'TV', 'Books']) {
      await tidyTab(page, t);
      await page.waitForSelector('#tidy .tidydash .tidymain .tidyneeds', { timeout: 5000 });
      const [m, g] = await page.$$eval('#tidy .tidydash .tidymain .tidyneeds, #tidy .tidydash .tidyside .tidygenres', (e) => e.map((x) => x.getBoundingClientRect()).map((r) => ({ top: Math.round(r.top), left: Math.round(r.left), right: Math.round(r.right) })));
      if (!g || m.top !== g.top || !(g.left > m.right)) throw new Error(`${t}: ${JSON.stringify([m, g])}`);
      if (await page.locator('#tidy .tidydash .tidyside .tidyneeds, #tidy .tidydash .tidymain .tidygenres').count()) throw new Error(`${t}: a card on the wrong side`);
    }
    // Movies' Shrinking is work under way: on the left, under what could be tidier.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidydash .tidymain .tidyshrink', { timeout: 3000 });
  } },
  // The swap's five steps stay in sight until Step 5 (the old library freed), then go; at Step 4 (verified, the owner's
  // swap) they show, as 'Music opens on its steps' checks.
  { name: 'Library: Music keeps its five steps until the old library is freed', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'freed', inUse: undefined } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyalbums', { timeout: 5000 });
    if (await page.locator('#tidy .tidyswap, #tidy .tidytrack').count()) throw new Error('the steps stay once the old library is freed');
  } },
  // Games' box art comes from RomM's own data, whole (contain) whatever its shape, on Overview's tile and Games' header;
  // a platform with BIOS files says how many. Still nothing that files, renames or moves.
  { name: 'Library: Games shows box art whole and counts each platform’s BIOS files', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs .ovli[data-kind="games"] .tidyart.contain img', { timeout: 5000 });
    await tidyTab(page, 'Games');
    await page.waitForSelector('#tidy .tidyhero .tidyart.contain img', { timeout: 5000 });
    const fit = await page.$$eval('#tidy .tidyhero .tidyart img', (is) => is.map((i) => getComputedStyle(i).objectFit));
    if (!fit.length || fit.some((f) => f !== 'contain')) throw new Error('box art fit: ' + fit.join(', '));
    await page.waitForSelector('#tidy .tidyplatforms li:has-text("PlayStation"):has-text("3 BIOS files")', { timeout: 3000 });
    if (await page.locator('#tidy .tidyplatforms li:has-text("Super Nintendo"):has-text("BIOS")').count()) throw new Error('BIOS said for a platform with none');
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
  } },
];
