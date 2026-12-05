// Library's smokes: its tabs (Music, Movies, TV, Books, Audiobooks), the inbox, Tdarr and podcasts.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { apps, assertCleanLayout, backups, done, health, mock, open, pick, podsBehind, podsDown, podsUp, root, shrinkShot, shrinking, status, tidy, tidyAt, tidyAway, tidyItem, tidyReview, tidyRun, tidyTab } from '../fixtures.mjs';

export const librarySmokes = [
  // Every card on Tidy Up holds its words and buttons inside its edges, as Status's do (its own cards once had none),
  // on every tab and while a job runs.
  { name: 'Tidy Up: every card keeps its contents off its edges', screen: 'tidy', mock: { tidyHold: true, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)) }, tidyEvents: { 'audiobooks scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Books', done: 5, total: 20, note: 'Dune' }] } }, run: async (page) => {
    await page.waitForSelector('#tidy .fx-board', { timeout: 5000 });
    const bad = [];
    const look = async (where) => bad.push(...(await page.evaluate((where) => {
      const out = [];
      for (const card of document.querySelectorAll('#tidy .card')) {
        if (!card.checkVisibility()) continue;
        const c = card.getBoundingClientRect();
        const name = card.querySelector('h2')?.textContent || card.className;
        for (const e of card.children) {
          if (!e.checkVisibility()) continue;
          const r = e.getBoundingClientRect();
          if (!r.width || !r.height) continue;
          if (r.left - c.left < 12 || c.right - r.right < 12 && r.width > 40 && e.tagName !== 'DETAILS' || r.top - c.top < 10 && e === card.firstElementChild) out.push(`${where}: ${name}: ${e.tagName.toLowerCase()}.${e.className} sits ${Math.round(r.left - c.left)}px from the left, ${Math.round(r.top - c.top)}px from the top`);
        }
      }
      return out;
    }, where)));
    for (const tab of ['Inbox', 'Music', 'Movies', 'TV', 'Books', 'Audiobooks']) {
      await tidyTab(page, tab);
      await page.waitForTimeout(120);
      await look(tab);
    }
    // A job's card, at the top of the tab.
    await page.click('#tidy .tidyneeds button:text-is("Scan")');
    await page.waitForSelector('#tidyJob .jobtrack', { timeout: 5000 });
    await look('A job running');
    if (bad.length) throw new Error(bad.slice(0, 4).join('; ') + (bad.length > 4 ? ` and ${bad.length - 4} more` : ''));
  } },
  // Every card's heading sits at the same height, whether it stands alone or beside a button or a dropdown.
  { name: 'Tidy Up: every card’s heading sits at the same height', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .fx-board', { timeout: 5000 });
    const bad = [];
    for (const tab of ['Inbox', 'Music', 'Movies', 'TV', 'Books', 'Audiobooks']) {
      await tidyTab(page, tab);
      await page.waitForTimeout(120);
      bad.push(...(await page.evaluate((tab) => [...document.querySelectorAll('#tidy .card:not(.notice)')].filter((c) => c.checkVisibility()).flatMap((c) => {
        const h = c.querySelector('h2');
        if (!h) return [];
        const top = h.getBoundingClientRect().top - c.getBoundingClientRect().top;
        return top > 24 ? [`${tab}: ${h.textContent.trim()} starts ${Math.round(top)}px down its card`] : [];
      }), tab)));
    }
    if (bad.length) throw new Error(bad.slice(0, 4).join('; ') + (bad.length > 4 ? ` and ${bad.length - 4} more` : ''));
  } },
  // Overview's list is what each library waits on, in order, each with the button that does it; the heading counts
  // the same things the card does, and a drive that is away is said, not counted.
  { name: 'Tidy Up: Overview lists what needs your OK, each with its button, and the counts agree', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    const rows = await page.$$eval('#tidy .tidyneeds li', (ls) => ls.map((l) => [l.querySelector('strong')?.textContent.trim(), l.querySelector('button')?.textContent.trim() || '']));
    const want = [['Free the old music library', 'Free it…'], ['2,402 songs could get lyrics', 'Add lyrics'], ['Shrink 42 films', 'Shrink'], ['Making 4 films smaller', 'Apply smaller files'], ['2 books could look tidier', 'Look…'], ['Look at your TV first', 'Scan'], ['Audiobooks: folder not found', 'Choose another…']]; // its drive is plugged in (Library audit L3); said, not counted
    const sorted = (a) => JSON.stringify([...a].sort((x, y) => x[0].localeCompare(y[0])));
    if (sorted(rows) !== sorted(want)) throw new Error('rows: ' + JSON.stringify(rows));
    if (!(await page.textContent('#tidy .tidyneeds li:has-text("Shrink 42 films")')).includes('380 GB')) throw new Error('the shrink does not say what it wins back');
    const head = (await page.textContent('#tidy .header .lead')).trim(), card = (await page.textContent('#tidy .tidyneeds .fx-actions')).trim();
    if (!head.includes('6 things need your OK') || !card.startsWith('6 things')) throw new Error(`the heading says “${head}”, the card “${card}”`);
    await page.click('#tidy .tidyneeds li:has-text("Look at your TV first") button:text-is("Scan")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['tv', 'scan', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // ffmpeg missing, where the app can fetch it: Overview's row has Install; a TV scan that stops for want of it says
  // why (not "exit status 1") with Install ffmpeg, which fetches it and then runs the scan again by itself.
  { name: 'Tidy Up: ffmpeg missing: Install fetches it, and the scan that stopped carries on', screen: 'tidy', mock: (() => {
    const fix = 'Install gets ffmpeg 7.1 from ffmpeg.martin-riedl.de (about 52 MB, GPL), checked before it runs; or install ffmpeg: brew install ffmpeg in Terminal (Homebrew is at brew.sh)';
    const missing = { ...tidy, checks: tidy.checks.map((c) => (c.id === 'ffmpeg' ? { ...c, ok: false, note: 'Not installed', fix, install: 'ffmpeg' } : c)) };
    return { tidy: missing, tidyFails: { 'tv scan': `ffmpeg and ffprobe: Not installed. ${fix}` },
      tidyEvents: { 'install ffmpeg': [{ type: 'step', n: 1, total: 2, text: 'Downloading ffmpeg 7.1' }, { type: 'progress', label: 'MB', done: 52, total: 52 }, { type: 'ok', text: 'ffmpeg 7.1 is ready: Tidy Up uses it from now on' }] },
      tidyAfter: { 'install ffmpeg': { tidy, tidyFails: {} } } };
  })(), run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneeds li:has-text("Install ffmpeg")';
    await page.waitForSelector(`${row} button:text-is("Install")`, { timeout: 5000 });
    if (!(await page.textContent(row)).includes('from ffmpeg.martin-riedl.de')) throw new Error('the row does not say where it comes from');
    await page.click('#tidy .tidyneeds li:has-text("Look at your TV first") button:text-is("Scan")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: didn\'t finish")', { timeout: 5000 });
    const why = (await page.textContent('#tidyJob .jobcause')).trim();
    if (!why.startsWith('ffmpeg and ffprobe: Not installed.')) throw new Error('the card says ' + why);
    await page.click('#tidyJob .jobproblems button:text-is("Install ffmpeg")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: done")', { timeout: 8000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns.map((r) => r.slice(0, 2).join(' ')));
    if (runs.join() !== 'tv scan,install ffmpeg,tv scan') throw new Error('ran: ' + runs.join());
    await page.waitForFunction(() => !document.querySelector('#tidy .tidyneeds li button')?.closest('li')?.textContent.includes('Install ffmpeg'), null, { timeout: 5000 })
      .catch(() => { throw new Error('the Install row stayed after ffmpeg was fetched'); });
  } },
  // Calibre missing: its row opens Calibre's download page (it's a whole app, so the app doesn't fetch it).
  { name: 'Tidy Up: Calibre missing: its row opens Calibre’s download page', screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'calibredb' ? { ...c, ok: false, note: 'Not installed', fix: "Install the Calibre app (Calibre-Web doesn't include its tools)" } : c)) } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidyneeds li:has-text("Calibre’s tools") button:text-is("Get Calibre"), #tidy .tidyneeds li:has-text("Calibre\'s tools") button:text-is("Get Calibre")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.opened === 'https://calibre-ebook.com/download', null, { timeout: 3000 })
      .catch(async () => { throw new Error('opened ' + (await page.evaluate(() => window.__MOCK.opened))); });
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
    // Each line, with its dot, in the technical log (the card says what changed, the owner, Nov 29).
    await page.click('#tidyJob .joblog summary');
    await page.waitForSelector('#tidyJob .tidylines li', { timeout: 3000 });
    const lines = await page.$$eval('#tidyJob .tidylines li', (ls) => ls.map((l) => [l.querySelector('.dot')?.className.trim(), l.textContent.trim()]));
    const note = lines.find((l) => l[1].includes('aren’t on LRCLIB yet'));
    if (!note || note[0] !== 'dot') throw new Error('the note line: ' + JSON.stringify(lines));
    if (!lines.some((l) => l[0] === 'dot ok' && l[1].startsWith('Done: Lyrics added'))) throw new Error('lines: ' + JSON.stringify(lines));
  } },
  // Every song has lyrics, but some show two languages on one line (a translation after a caret): Overview still
  // offers to set them apart, which the lyrics job does.
  { name: 'Tidy Up: songs with two languages on one line are offered on Overview', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 13932, none: 0, to_clean: 12 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'ok', text: 'Lyrics added to 0 songs; 0 plain ones replaced by time-synced' },
      { type: 'note', text: '12 had a translation after a caret on each line: each is on its own line under its original now' }, { type: 'result', action: 'lyrics', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneeds li:has-text("two languages on one line")';
    await page.waitForSelector(row, { timeout: 5000 });
    const text = await page.textContent(row);
    if (!text.includes('12 songs show two languages on one line')) throw new Error('the row says ' + text);
    await page.click(`${row} button:text-is("Tidy lyrics")`);
    await page.waitForSelector('#tidyJob .jobicon.ok', { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns || []);
    // Set right on this computer: never a wait on LRCLIB.
    if (!ran.some((r) => r[0] === 'music' && r[1] === 'lyrics' && (r[2] || []).includes('--tidy'))) throw new Error('ran ' + JSON.stringify(ran));
  } },
  // Thousands of songs with no lyrics yet, and some with two languages on one line (Nov 6, the owner): setting those
  // apart is offered on its own, not only inside Add lyrics, which asks LRCLIB about every song first.
  { name: 'Tidy Up: two languages on one line are tidied even with songs still to ask LRCLIB about', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, none: 2402, to_clean: 3150 }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const tidyRow = '#tidy .tidyneeds li:has-text("two languages on one line")';
    await page.waitForSelector(tidyRow, { timeout: 5000 });
    if (!(await page.textContent(tidyRow)).includes('3,150 songs show two languages on one line')) throw new Error('the row says ' + (await page.textContent(tidyRow)));
    if (!(await page.isVisible('#tidy .tidyneeds li:has-text("2,402 songs could get lyrics") button:text-is("Add lyrics")'))) throw new Error('no Add lyrics beside it');
    await page.click(`${tidyRow} button:text-is("Tidy lyrics")`);
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns || []);
    if (!ran.some((r) => r[0] === 'music' && r[1] === 'lyrics' && (r[2] || []).includes('--tidy'))) throw new Error('ran ' + JSON.stringify(ran));
  } },
  // A lyrics check from before the count of songs with two languages on one line: Overview offers one more check,
  // which changes nothing, so those songs are found.
  { name: 'Tidy Up: an older lyrics check is offered again on Overview', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 13932, none: 0, cleaned: 0 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'result', action: 'lyrics', ok: true, check: true, to_clean: 12 }] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneeds li:has-text("Look over the lyrics again")';
    await page.waitForSelector(row, { timeout: 5000 });
    await page.click(`${row} button:text-is("Check lyrics")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'music' && r[1] === 'lyrics' && (r[2] || []).includes('--check')), null, { timeout: 5000 });
  } },
  // With nothing waiting, Overview says everything is tidy, and the heading says it too.
  { name: 'Tidy Up: with nothing to do, Overview says everything is tidy', screen: 'tidy', mock: { tidy: { ...tidy, libraries: [
    { ...tidy.libraries[0], stage: 'freed', last: { ...tidy.libraries[0].last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 13932, none: 0, to_clean: 0 }) } },
    { ...tidy.libraries[1], last: { review: tidyRun('review', 1, { books: 412, changes: 0 }) } },
    { ...tidy.libraries[2], counts: { lean: 352 }, waiting: 0, last: { scan: tidyRun('scan', 3, { files: 352, bloated: 0 }) } },
    { ...tidy.libraries[3], last: { scan: tidyRun('scan', 3, { files: 800, bloated: 0 }) } },
    { ...tidy.libraries[4], found: true, last: { scan: tidyRun('scan', 3, { files: 40, books: 0 }) } },
  ] }, tidyReview: [] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds .tidyclear:has-text("Everything\'s tidy")', { timeout: 5000 });
    if (await page.$('#tidy .tidyneeds li')) throw new Error('a row waits with nothing to do');
    const head = (await page.textContent('#tidy .header .lead')).trim();
    if (!head.endsWith('Everything is tidy')) throw new Error('the heading says ' + head);
  } },
  // Overview's books row opens the Books tab, with its review.
  { name: 'Tidy Up: Overview’s books row opens Books and its review', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidyneeds li:has-text("could look tidier") button:text-is("Look…")');
    await page.waitForSelector('#tidyReview li:has-text("Project Hail Mary")', { timeout: 5000 });
    if (!(await page.$(tidyItem('Books') + '.on'))) throw new Error('the Books tab is not the one picked');
  } },
  // A tab kept from before the tabs changed opens where its things are now.
  { name: 'Tidy Up: a tab kept from before opens where its things are now', screen: 'tidy', mock: { tidyTab: 'inbox' }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (!(await page.$(tidyItem('Overview') + '.on'))) throw new Error('New downloads did not open on Inbox');
  } },
  // One genre chart: the music library's genres by share; with none counted yet, a button counts them.
  { name: 'Tidy Up: the genre chart shows music’s genres by share', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidygenres svg', { timeout: 5000 });
    const legend = await page.textContent('#tidy .tidygenres');
    for (const w of ['13,932', 'Rock', '22%', '8 more']) if (!legend.includes(w)) throw new Error(`the chart has no “${w}”: ${legend}`);
  } },
  { name: 'Tidy Up: with no genres counted, the chart’s button counts them', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: Object.fromEntries(Object.entries(l.last).filter(([k]) => k !== 'genre-counts')) } : l)) } }, run: async (page) => {
    // Overview shows what is counted (the films); Music offers its own count.
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidygenres:has-text("Drama")', { timeout: 3000 });
    await tidyTab(page, 'Music');
    await page.click('#tidy .tidygenres button:text-is("Count genres")', { timeout: 5000 });
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['music', 'genre-counts', [], false])) throw new Error(JSON.stringify(runs));
  } },
  // With more than one library counted, a switch picks whose genres the chart shows, as Finances' cards switch
  // (Tidy Up's look, L4: not a system select box).
  { name: 'Tidy Up: the genre chart’s switch picks the library', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    const pick = '#tidy .tidygenres [role="radiogroup"][aria-label="Genres of"]';
    await page.waitForSelector(pick, { timeout: 5000 });
    if (await page.$('#tidy .tidygenres select')) throw new Error('a system select box');
    const options = await page.$$eval(`${pick} [role="radio"]`, (os) => os.map((o) => o.textContent));
    if (JSON.stringify(options) !== JSON.stringify(['Music', 'Movies'])) throw new Error('options: ' + JSON.stringify(options));
    if ((await page.getAttribute(`${pick} [role="radio"]:text-is("Music")`, 'aria-checked')) !== 'true') throw new Error('Music not picked first');
    await page.click(`${pick} [role="radio"]:text-is("Movies")`);
    await page.waitForSelector('#tidy .tidygenres:has-text("By genre")', { timeout: 3000 });
    const t = await page.textContent('#tidy .tidygenres');
    for (const w of ['352', 'films', 'Drama', '25%', '2 more']) if (!t.includes(w)) throw new Error(`no “${w}”: ${t}`);
  } },
  // Two cards in a row line up as Finances' do (L4): the same height, the same padding, the figure on the same line.
  { name: 'Tidy Up: Movies’ Genres and Space line up, as Finances’ cards do', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyspace', { timeout: 5000 });
    const [a, b] = await page.$$eval('#tidy .tidygenres, #tidy .tidyspace', (els) => els.map((e) => {
      const r = e.getBoundingClientRect(), cs = getComputedStyle(e), f = e.querySelector('.fx-stat');
      return { top: Math.round(r.top), h: Math.round(r.height), pad: cs.padding, fig: f ? Math.round(f.getBoundingClientRect().top - r.top) : -1 };
    }));
    if (a.top !== b.top) throw new Error(`not in one row: ${a.top}, ${b.top}`);
    if (Math.abs(a.h - b.h) > 1) throw new Error(`heights ${a.h} and ${b.h}`);
    if (a.pad !== b.pad || a.fig !== b.fig) throw new Error(`padding ${a.pad} / ${b.pad}, figure at ${a.fig} / ${b.fig}`);
  } },
  // Rows as Finances lists them (L5): each caption on one line at 860px where it fits, said shorter where it ran on.
  { name: 'Tidy Up: rows say their caption on one line at 860px', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
    : { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, plain: 2210, none: 2402, to_clean: 0 }) } })) } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 900 });
    const wraps = [];
    for (const [tab, rows] of [['Inbox', ['smaller']], ['Music', ['could get lyrics', 'Lyrics']], ['Movies', ['Auto-file new movie downloads']], ['TV', ['Auto-file new TV downloads']]]) {
      await tidyTab(page, tab);
      for (const r of rows) {
        const li = page.locator(`#tidy .tidyneeds li:has(strong:text-is("${r}")), #tidy .tidyneeds li:has(strong:has-text("${r}"))`).first();
        await li.waitFor({ timeout: 5000 });
        const lines = await li.evaluate((l) => { const e = l.querySelector('.grow > .muted, .grow > .line'); if (!e) return -1; return Math.round(e.getBoundingClientRect().height / (parseFloat(getComputedStyle(e).lineHeight) || 20)); });
        // A row may have no caption now (the owner, Nov 24: no lines that only explain); one that has one keeps it to one line.
        if (lines > 1) wraps.push(`${tab} › ${r}: ${lines} lines`);
      }
    }
    if (wraps.length) throw new Error(wraps.join('; '));
  } },
  // L7: Tidy Up in the dark is Finances' night (a near-black ground, cards a step lighter with a thin line and no
  // shadow), not the rest of the app's grey; in the light, and with more contrast, both keep the app's own colours.
  { name: 'Tidy Up: its ground and cards are the same as Finances’ in each theme', screen: 'tidy', run: async (page) => {
    const look = () => page.evaluate(() => {
      const main = getComputedStyle(document.querySelector('main')), card = getComputedStyle(document.querySelector('section.active .card'));
      return { ground: main.backgroundColor, card: card.backgroundColor, line: card.borderTopColor, shadow: card.boxShadow };
    });
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    const tidyLook = await look();
    await page.click('nav button[data-screen=finances]');
    await page.waitForSelector('#finances.active .card', { timeout: 5000 });
    const finLook = await look();
    if (JSON.stringify(tidyLook) !== JSON.stringify(finLook)) throw new Error(`Tidy Up ${JSON.stringify(tidyLook)}, Finances ${JSON.stringify(finLook)}`);
  } },
  // Arr item 2c: stall rescue's line in Recently done, in words, with the inbox's mark (not the computer's).
  { name: 'Tidy Up: Recently done says when a stuck download was swapped for another', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity,
    { at: tidyAt(0.2), kind: 'downloads', text: 'Nobody was sharing “A Film (2024)” for 6 hours, so Radarr is looking for another.' }] } }, run: async (page) => {
    const row = page.locator('#tidy .tidydone .fx-rows li:has-text("Nobody was sharing")');
    await row.waitFor({ timeout: 5000 });
    if (!(await row.textContent()).includes('Radarr is looking for another')) throw new Error('the words');
  } },
  // Rows as Finances lists them (L5): what a job freed is on the right of its line in Recently done, where Finances puts an
  // amount, and its words no longer repeat it; a line from before, its size in its words, reads as it did.
  { name: 'Tidy Up: Recently done puts what a job freed on the right, as Finances does an amount', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity,
    { at: tidyAt(0.5), kind: 'tv', text: 'Extra copies in the Trash', sub: '3 copies · 13 GB freed' }] } }, run: async (page) => {
    const row = page.locator('#tidy .tidydone .fx-rows li:has-text("Movies shrunk")');
    await row.waitFor({ timeout: 5000 });
    const got = await row.evaluate((li) => {
      const fig = li.querySelector('.tidygain'), sub = li.querySelector('.grow > .muted, .grow > .line'), when = li.querySelector('.tidywhen');
      if (!fig) return { none: true, text: li.textContent };
      const f = fig.getBoundingClientRect(), w = when.getBoundingClientRect(), r = li.getBoundingClientRect();
      return { fig: fig.textContent, also: fig.nextElementSibling?.textContent, sub: sub?.textContent, cls: fig.className, weight: getComputedStyle(fig).fontWeight, right: f.right <= w.left + 1 && f.left > r.left + r.width / 2 };
    });
    if (got.none) throw new Error(`no figure on the right: ${got.text}`);
    if (got.fig !== '412 GB' || got.also !== ' freed' || got.sub !== '12 files replaced') throw new Error(JSON.stringify(got));
    if (!got.cls.includes('fx-amount') || Number(got.weight) < 600 || !got.right) throw new Error(`not as Finances' amounts: ${JSON.stringify(got)}`);
    const old = page.locator('#tidy .tidydone .fx-rows li:has-text("Extra copies in the Trash")');
    if (await old.locator('.tidygain').count() || !(await old.textContent()).includes('3 copies · 13 GB freed')) throw new Error(`a line from before: ${await old.textContent()}`);
  } },
  // Merging audiobooks wins space back too: its row says how much, as films' Shrink does, and Needs your OK counts it.
  { name: 'Tidy Up: Merge says what it wins back, as Shrink does', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true, last: { scan: tidyRun('scan', 1, { books: 4, files: 96, bytes: 20e9, saving: 7e9, whole: 170 }) } } : l)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Merge 4 audiobooks")', { timeout: 5000 });
    const said = await page.textContent('#tidy .tidyneeds .muted');
    if (!said.includes('387 GB to win back')) throw new Error(`Needs your OK: ${said} (380 GB from Shrink and 7 GB from Merge)`);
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
  // Whatever a run put in the Trash, its line can put back: it asks, then runs the restore with that run.
  { name: 'Tidy Up: Undo on a sweep puts it back, after asking', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity, { at: tidyAt(0.5), kind: 'scrubber', text: 'Leftovers swept', sub: '14 leftovers and 3 empty folders in the Trash', undo: 'scrubber-scan-1793' }] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidydone li:has-text("Leftovers swept") button:text-is("Undo")', { timeout: 3000 });
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put it all back?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Put it back")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['trash', 'restore', ['scrubber-scan-1793'], true])) throw new Error(JSON.stringify(runs));
  } },
  // The drive: its name, what is free, and each library's size.
  { name: 'Tidy Up: the drive card names the drive and what each library takes', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    const t = await page.textContent('#tidy .tidydrive', { timeout: 5000 });
    for (const w of ['On the Hobbies drive', '1.2 TB free', 'Of 4 TB', 'Movies1.4 TB', 'Music520 GB', 'Free1.2 TB']) if (!t.includes(w)) throw new Error(`the drive card has no “${w}”: ${t}`);
  } },
  // Undo on the swap asks first, then puts the old library back.
  { name: 'Tidy Up: Undo on the swap asks first, then puts the old library back', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidydone li:has-text("Cleaned library swapped in") button:text-is("Undo")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the old library back?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    if ((await page.$$('#tidy .tidydone button:text-is("Undo")')).length !== 1) throw new Error('more than one thing offers Undo');
    await page.click('#tidySheet button:text-is("Put it back")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['music', 'undo', [], true])) throw new Error(JSON.stringify(runs));
  } },
  // A library whose folder is not there (the fixture's audiobooks) says so on its tab, and runs nothing until it is back.
  { name: 'Tidy Up: a library whose folder is gone says so, and runs nothing', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.waitForSelector('#tidy .notice:has-text("Audiobooks: folder not found")', { timeout: 3000 });
    if (await page.$('#tidy .fx-board button:enabled')) throw new Error('something can run on a folder that is not there');
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 3000 });
    if (await page.$('#tidy .notice:has-text("folder isn\'t there")')) throw new Error('a library that is there says it is not');
    if (await page.isDisabled('#tidy .tidyneeds button:text-is("Scan again")')) throw new Error('Movies cannot scan');
  } },
  // The words: good news never reads as a warning, one download as one, a language by its name, and H.264 written one way.
  { name: 'Tidy Up: good news is not a warning, one download, languages by name', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, counts: { ...l.counts, queued: 0 }, shrinking: undefined } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidydone li:has-text("Nothing went missing")', { timeout: 3000 });
    if (await page.$('#tidy .tidydone li:has-text("Nothing went missing") .warn')) throw new Error('Nothing went missing reads as a warning');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Making 1 film smaller")', { timeout: 3000 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink .fx-figure:has-text("1 left")', { timeout: 3000 });
    if (!(await page.textContent('#tidy .tidyspace')).includes('Tdarr: HEVC, English only')) throw new Error('the language is not named: ' + (await page.textContent('#tidy .tidyspace')));
    if (!(await page.textContent('#tidy .tidyneeds')).includes('H.264')) throw new Error('the reason is not given');
    if (await page.$('#tidy li:has-text("H264")')) throw new Error('H264 is written without its dot');
  } },
  { name: 'Tidy Up: Swap in asks first, then runs with its yes, and the job shows its step and bar', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'built' } : l)) },
    tidyEvents: { 'music finalize': [{ type: 'step', n: 1, total: 2, text: 'Swapping the folders' }, { type: 'progress', label: 'Folders', done: 3, total: 4, note: 'Navidrome' }, { type: 'ok', text: 'Swapped' }, { type: 'result', action: 'finalize', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidy button:text-is("Swap in…")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Swap in your tidy library?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Swap in")');
    await page.waitForSelector('#tidyJob .jobicon.ok', { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs) !== JSON.stringify([['music', 'finalize', [], true]])) throw new Error('runs: ' + JSON.stringify(runs));
    // Its lines are in the technical log (the card says what changed).
    await page.click('#tidyJob .joblog summary');
    await page.waitForSelector('#tidyJob li:has-text("Swapped")', { timeout: 5000 });
    if (!(await page.isHidden('#tidySheet'))) throw new Error('the sheet stayed open');
  } },
  { name: 'Tidy Up: Free the space takes a second click, and Escape asks nothing', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidy button:text-is("Free it…")');
    await page.waitForSelector('#tidySheet:not([hidden]) li:has-text("The Navidrome backup from the swap")', { timeout: 5000 });
    await page.click('#tidySheet button:text-is("Free the space")');
    await page.waitForSelector('#tidySheet button:text-is("Click again: free the space")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('one click freed the space');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#tidySheet[hidden]', { state: 'attached', timeout: 5000 });
    await page.click('#tidy button:text-is("Free it…")');
    await page.click('#tidySheet button:text-is("Free the space")');
    await page.click('#tidySheet button:text-is("Click again: free the space")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (runs[0][0] !== 'music' || runs[0][1] !== 'free-space') throw new Error(JSON.stringify(runs));
  } },
  { name: 'Tidy Up: a book left alone in the review goes to apply as --skip', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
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
  { name: 'Tidy Up: a running job shows its step, bar, and what it is on; Stop asks the engine to stop, and every button waits meanwhile', screen: 'tidy', mock: { tidyHold: true, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)) }, tidyEvents: { 'audiobooks scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Books', done: 5, total: 20, note: 'Dune' }] } }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.click('#tidy .tidyneeds button:text-is("Scan")');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Step 1 of 2 · Reading")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob [role=progressbar][aria-valuenow="25"]', { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobnow:has-text("Now: Dune")', { timeout: 5000 });
    if (!(await page.isDisabled('#tidy .tidyneeds button:text-is("Scan")'))) throw new Error('a second job could start');
    await tidyTab(page, 'Inbox');
    // Every button that does something waits; a switch's choices (Genres' library) only pick what a card shows.
    if (await page.$('#tidy .fx-board button:enabled:not([role="radio"])')) throw new Error('a button on Overview could start a second job');
    await page.click('#tidyJob button:text-is("Stop")');
    await page.waitForFunction(() => window.__MOCK.tidyStopped === true, null, { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
  } },
  { name: 'Tidy Up: a job that fails says why', screen: 'tidy', mock: { tidyFails: { 'movies run': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies run': [{ type: 'step', n: 1, total: 2, text: 'Handing 42 videos to Tdarr' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidy .tidyneeds button:text-is("Shrink")');
    await page.waitForSelector('#tidyJob .jobcause:has-text("Tdarr isn\'t answering")', { timeout: 5000 });
    await page.click('#tidyJob .jobclose');
    if (await page.locator('#tidyJob').count()) throw new Error('the panel stayed');
  } },
  // A job that ends on its own without finishing isn't "stopped" (that's what Stop does): it says so and why, with Try again;
  // the keyboard's place stays in the panel the whole time, and its log isn't called Docker's.
  { name: 'Tidy Up: a job that didn’t finish says so, with Try again, and the keyboard stays with it', screen: 'tidy', mock: { tidyFails: { 'movies collect': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies collect': [{ type: 'step', n: 1, total: 2, text: 'Asking Tdarr what it finished' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.focus('#tidy .tidyshrink button:text-is("Apply smaller files")');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#tidyJob h2:text-is("Collecting Tdarr\'s work: didn\'t finish")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobcause:has-text("Tdarr isn\'t answering")', { timeout: 5000 });
    const where = await page.evaluate(() => document.activeElement?.closest('#tidyJob') ? document.activeElement.textContent : document.activeElement?.tagName);
    if (where !== 'Try again') throw new Error(`the keyboard went to ${where}`);
    const after = await page.evaluate(() => getComputedStyle(document.querySelector('#tidyJob .jobdetails > summary'), '::after').content);
    if (/Docker/.test(after)) throw new Error(`its details say ${after}`);
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 2, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[1]);
    if (JSON.stringify(ran) !== JSON.stringify(['movies', 'collect', [], false])) throw new Error(`Try again ran ${JSON.stringify(ran)}`);
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
    await page.click('#tidyJob .jobclose');
    if (await page.evaluate(() => document.activeElement === document.body)) throw new Error('Close left the keyboard at the top of the window');
  } },
  // One figure, one way: the screen counts sizes as the engines do (1000 to a KB, as the Finder counts a drive).
  { name: 'Tidy Up: a size reads the same on the first line, the drive, and Recently done', screen: 'tidy', run: async (page) => {
    const lead = await page.textContent('#tidy .header .lead', { timeout: 5000 });
    if (!lead.startsWith('412 GB won back so far')) throw new Error(`the first line: ${lead}`);
    const done = page.locator('#tidy .tidydone .fx-rows li:has-text("12 files replaced")');
    if ((await done.locator('.tidygain').textContent({ timeout: 5000 })) !== '412 GB') throw new Error(`Recently done: ${await done.textContent()}`);
    const drive = await page.textContent('#tidy .tidydrive');
    if (!drive.includes('Of 4 TB · 412 GB won back so far')) throw new Error(`the drive: ${drive}`);
    const gain = await page.textContent('#tidy .tidyneeds .tidygain');
    if (gain !== '380 GB') throw new Error(`what Shrink wins back: ${gain} (the scan's saving is 380e9)`);
  } },
  // Install counts as a thing to OK on Overview, so the first line counts it too.
  { name: 'Tidy Up: the first line counts what Overview lists, a tool to install included', screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'ffmpeg' ? { ...c, ok: false, note: 'Not installed', fix: 'Install runs brew install ffmpeg for you', install: true } : c)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds button:text-is("Install")', { timeout: 5000 });
    const card = (await page.textContent('#tidy .tidyneeds .muted')).split(' · ')[0];
    const lead = await page.textContent('#tidy .header .lead');
    if (card !== '7 things' || !lead.includes('7 things need your OK')) throw new Error(`card: ${card}; first line: ${lead}`);
  } },
  // A review that can't be read says so, with Try again; it never says every book looks tidy.
  { name: 'Tidy Up: a books review that can’t be read says why, with Try again', screen: 'tidy', mock: { tidyReviewFails: 1 }, run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidyReviewError [role=alert]:text-is("Couldn\'t read the last review: Calibre\'s database is locked")', { timeout: 5000 });
    if (await page.locator('#tidy :text("Every book already looks tidy"), #tidy :text("Your books are tidy")').count()) throw new Error('it says the books are tidy');
    const lead = await page.textContent('#tidy .header .lead');
    if (!lead.includes('6 things need your OK')) throw new Error(`the count changed: ${lead}`);
    await page.click('#tidyReviewError button:text-is("Try again")');
    await page.waitForSelector('#tidyReview :text-is("Project Hail Mary (Unabridged)")', { timeout: 5000 });
  } },
  // Look… on the Books tab used to open the tab it was on: it shows the review and takes the keyboard there.
  { name: 'Tidy Up: Look… on Books shows the review and moves the keyboard to it', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidyReview', { timeout: 5000 });
    await page.focus('#tidy .tidyneeds button:text-is("Look…")');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => !!document.activeElement?.closest('#tidyReview'), null, { timeout: 5000 });
  } },
  // A record that can't be read says nothing changed, with Try again.
  { name: 'Tidy Up: a record that can’t be read has Try again', screen: 'tidy', mock: { tidyUpFails: 1 }, run: async (page) => {
    await page.waitForSelector('#tidyError strong:text-is("Library\'s record couldn\'t be read")', { timeout: 5000 }); // Tidy Up is Library (the owner, Nov 28)
    await page.click('#tidyError button:text-is("Try again")');
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (await page.locator('#tidyError').count()) throw new Error('the error stayed');
  } },
  // What the screen says first: one main button, on the first thing to do, never on a step that throws things away.
  { name: 'Tidy Up: Overview has one main button, and never on a step that throws things away', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds button:text-is("Free it…")', { timeout: 5000 });
    const main = await page.$$eval('#tidy .tidyneeds button.primary', (b) => b.map((x) => x.textContent));
    if (main.length !== 1 || main[0] !== 'Add lyrics') throw new Error(`main buttons: ${JSON.stringify(main)}`);
  } },
  // Music's space is its header's (tidy-loop.md's look, L3): no card that is one figure the header already shows, and
  // Genres takes the whole row rather than leave half of it empty. Tdarr's row says what it holds, not that it has
  // finished it.
  { name: 'Tidy Up: Music’s space is in its header, Genres takes the row, and Tdarr’s row says what it is shrinking', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyhero .tidyfacts div:has(dt:text-is("On the drive")) dd:text-is("520 GB")', { timeout: 5000 });
    await page.waitForSelector('#tidy .tidygenres', { timeout: 5000 });
    if (await page.$('#tidy .tidyspace')) throw new Error('a Space card repeats the header\'s figure');
    const widths = await page.$eval('#tidy .tidygenres', (g) => [g.getBoundingClientRect().width, g.parentElement.getBoundingClientRect().width]);
    if (widths[0] < widths[1] - 2) throw new Error(`Genres leaves part of its row empty: ${widths}`);
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidyshrink', { timeout: 5000 });
    // The Space card's notes sit at the card's own gap.
    const gaps = await page.$$eval('#tidy .tidyspace > p.fx-sub', (ps) => ps.map((p) => parseFloat(getComputedStyle(p).marginTop) + parseFloat(getComputedStyle(p).marginBottom)));
    if (gaps.some((g) => g > 0)) throw new Error(`margins on the Space card's notes: ${gaps}`);
  } },
  // Nov 8, the owner: Books said "isn't a Calibre library": a folder of books with no metadata.db. Books offers Make a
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
  // Lane B, task 1, item 2 (library.md, Approved, Tdarr without its page): Movies has a card of what Tdarr is shrinking,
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
  // Lane B, task 1, item 3 (library.md, Approved, Tdarr without its page): Gentle or Fast on the Shrinking card in place of
  // Tdarr's worker numbers. Fast until chosen (the owner, Dec 3: two workers); Gentle is kept (TidySetPace) and shown at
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
  // Nov 8, the owner: "drop a bunch of files … and this app will be able to pick that up … once a day maybe, or maybe even
  // manually". Drop anything here, behind Folders and when… in the header since the redesign (redesign-loop R9): the folders
  // watched (one gone with its drive said), Add… from the folder picker, Remove while another is left, when it tidies (kept
  // at once); and the header's Tidy up now.
  { name: 'Tidy Up: the Inbox card keeps its folders and when, and Tidy up now files what is waiting', screen: 'tidy', mock: { pickFolder: '/Volumes/Hobbies/Inbox', tidy: { ...tidy, inbox: { ...tidy.inbox, folders: ['/Users/you/Downloads'], gone: [] } } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyinbox';
    if (await page.$(card)) throw new Error('the folders show before Folders and when… is pressed');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector(`${card} h2:text-is("Drop anything here")`, { timeout: 5000 });
    await page.waitForSelector(`${card} li:has(strong:text-is("Downloads")):has-text("Watched: tidied as things arrive")`, { timeout: 2000 });
    if (await page.$(`${card} li:has(strong:text-is("Downloads")) button:text-is("Remove")`)) throw new Error('the only folder can be removed');
    await page.click(`${card} button:text-is("Add…")`);
    await page.waitForSelector(`${card} li:has(strong:text-is("Inbox")):has-text("/Volumes/Hobbies/Inbox")`, { timeout: 3000 });
    await page.click(`${card} .seg button:text-is("Once a day, 3 AM")`);
    await page.waitForSelector(`${card} .seg button[aria-checked="true"]:text-is("Once a day, 3 AM")`, { timeout: 3000 });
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
  // The owner, Nov 29: Tidy up now's log box was clunky and took over every library's tab. One line on the Inbox tab:
  // running, then what it did with a dot, Review N waiting, Show/Hide details (the label follows), each download's
  // fate, the raw log behind Technical log, and × to close it.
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
    if (await page.isVisible(`${bar} .jobdetails pre`)) throw new Error('the raw log shows without Technical log');
    await page.click(`${bar} .jobdetails > summary:text-is("Technical log")`);
    await page.waitForSelector(`${bar} .jobdetails button:text-is("Copy log")`, { timeout: 2000 });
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
    const card = '#tidy .tidytoday';
    await page.waitForSelector(`${card} h2:text-is("What I did today")`, { timeout: 5000 });
    const titles = await page.$$eval(`${card} li strong`, (e) => e.map((x) => x.textContent));
    if (JSON.stringify(titles) !== JSON.stringify(['Show · 10 episodes', 'Album · Artist', 'Heat (1995)'])) throw new Error(JSON.stringify(titles));
    await page.waitForSelector(`${card} li:has(strong:text-is("Heat (1995)")):has-text("Movies › Heat (1995) · too big, so Tdarr is shrinking it first")`, { timeout: 2000 });
    const album = `${card} li:has(strong:text-is("Album · Artist"))`;
    await page.waitForSelector(`${album}:has-text("Put back where it came from")`, { timeout: 2000 });
    if (await page.$(`${album} button:text-is("Undo")`)) throw new Error('Undo on one put back already');
    await page.click(`${card} li:has(strong:text-is("Heat (1995)")) button:text-is("Undo")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0].slice(0, 3)) !== JSON.stringify(['inbox', 'undo', ['a1']])) throw new Error(JSON.stringify(runs));
  } },
  { name: 'Tidy Up: What I did today with nothing yet says how to start', screen: 'tidy', mock: { tidy: { ...tidy, today: [] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidytoday:has-text("Nothing yet today.")', { timeout: 5000 });
    // A quiet day's card comes after Needs your OK, not first (Library audit L2).
    const [today, ok] = await Promise.all([page.locator('#tidy .tidytoday').first().boundingBox(), page.locator('#tidy .tidyneeds').first().boundingBox()]);
    if (!(today.y > ok.y)) throw new Error('Nothing yet today sits above Needs your OK');
  } },
  // Needs a look (the owner's Nov 8 mockup; beside What I did today since the redesign, R9): what Tidy Up couldn't place,
  // with why. A video can be named a film or an episode in a sheet (File it waits for what it needs; a number box takes
  // digits only), anything can be shown in the file manager or left be; with nothing waiting, the card isn't there.
  // The owner, Nov 29: songs already in the library wait in Needs a look with Keep both and Trash it, not Name these songs.
  { name: 'Tidy Up: a song already in the library offers Keep both and Trash it', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/01. Mustard - Intro.mp3', name: '01. Mustard - Intro.mp3', kind: 'music', why: 'Already in your library: Intro (Perfect Ten). Keep both, or Trash it.' },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneedslook li:has(strong:text-is("01. Mustard - Intro.mp3"))';
    await page.waitForSelector(`${row} .warn:has-text("Already in your library: Intro (Perfect Ten)")`, { timeout: 5000 });
    if (await page.isVisible(`${row} button:has-text("Name these songs")`)) throw new Error('asks to name songs it knows');
    await page.click(`${row} button:text-is("Trash it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const run = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(run) !== JSON.stringify(['inbox', 'discard', ['/Users/you/Downloads/01. Mustard - Intro.mp3']])) throw new Error('ran ' + JSON.stringify(run));
    if (!(await page.isVisible(`${row} button:text-is("Keep both")`))) throw new Error('no Keep both');
  } },
  { name: 'Tidy Up: Needs a look names a film or an episode, shows one, and leaves one be', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
    { path: '/Users/you/Downloads/stuff', name: 'stuff', kind: 'tv', why: 'You put it back. Say what it is, or leave it.' },
    { path: '/Users/you/Downloads/track01.mp3', name: 'track01.mp3', kind: 'music', why: "Couldn't file it." },
  ] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyneedslook';
    await page.waitForSelector(`${card} h2:text-is("Needs a look")`, { timeout: 5000 });
    const order = await page.$$eval('#tidy .tidybody .fx-board:first-child > .fx-widget h2', (e) => e.map((x) => x.firstChild.textContent.trim()));
    // Nothing filed today in this preview: Needs a look has the top to itself, and What I did today waits below Needs your
    // OK (Library audit L8; beside it, an empty card took two thirds of the top).
    if (JSON.stringify(order) !== JSON.stringify(['Needs a look'])) throw new Error(JSON.stringify(order));
    const [look, ok, today] = await Promise.all(['.tidyneedslook', '.tidyneeds', '.tidytoday'].map((c) => page.locator('#tidy ' + c).first().boundingBox()));
    if (!(look.y < ok.y && ok.y < today.y)) throw new Error('not Needs a look, then Needs your OK, then What I did today');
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
    await page.click(`${song} button:has-text("Show ")`);
    await page.waitForFunction(() => window.__MOCK.revealed === '/Users/you/Downloads/track01.mp3', null, { timeout: 3000 });
    await page.waitForSelector(`${song} button:text-is("Leave it"):not([disabled])`, { timeout: 8000 });
    await page.click(`${song} button:text-is("Leave it")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 3, null, { timeout: 5000 });
    runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[2].slice(0, 3)) !== JSON.stringify(['inbox', 'leave', ['/Users/you/Downloads/track01.mp3']])) throw new Error(JSON.stringify(runs));
  } },
  // Nov 8, the owner's Inbox plan, item 5: songs with no names. Name these songs asks the album (and the artist, if
  // known), looks it up on MusicBrainz, and files the songs as the one picked: File them waits for a pick, typing again
  // asks to look again, and finding nothing, or not reaching MusicBrainz, says so in the sheet.
  { name: 'Tidy Up: Name these songs looks the album up, and files the songs as the one picked', screen: 'tidy', mock: { tidy: { ...tidy, needs: [
    { path: '/Users/you/Downloads/new stuff', name: 'new stuff', kind: 'music', why: "These songs don't say which artist or album they are." },
    { path: '/Users/you/Downloads/IMG_2041.mov', name: 'IMG_2041.mov', kind: 'movies', why: "Couldn't tell which film it is from its name." },
  ] }, tidyAlbums: [
    { id: '0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours', artist: 'Fleetwood Mac', year: '1977', songs: 11, format: 'Vinyl', country: 'US' },
    { id: '2e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours', artist: 'Fleetwood Mac', year: '2013', songs: 38, format: '3×CD' },
    { id: '3e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d', title: 'Rumours Live', artist: 'Lindsey Buckingham & Christine McVie', songs: 18 },
  ] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const card = '#tidy .tidyneedslook';
    const songs = `${card} li:has(strong:text-is("new stuff"))`;
    await page.waitForSelector(`${songs} .warn:has-text("These songs don't say which artist or album they are.")`, { timeout: 5000 });
    if (await page.$(`${card} li:has(strong:text-is("IMG_2041.mov")) button:text-is("Name these songs…")`)) throw new Error('a film offered as songs');
    if (await page.$(`${songs} button:text-is("It's a film…")`)) throw new Error('songs offered as a film');
    await page.click(`${songs} button:text-is("Name these songs…")`);
    const sheet = '#tidySheet:not([hidden])';
    await page.waitForSelector(`${sheet} h2:text-is("Which album is new stuff?")`, { timeout: 3000 });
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
    await page.waitForSelector(`${songs} button:text-is("Name these songs…"):not([disabled])`, { timeout: 8000 });
    await page.click(`${songs} button:text-is("Name these songs…")`);
    await settled();
    await page.fill(`${sheet} label:has-text("Album") input`, 'Rumors');
    await page.press(`${sheet} label:has-text("Album") input`, 'Enter');
    await page.waitForSelector(`${sheet} p:text-is("MusicBrainz has no album by that name. Check the spelling, or leave the artist out.")`, { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.tidyAlbumsFail = "couldn't reach MusicBrainz: is this computer online?"; });
    await page.click(`${sheet} button:text-is("Look again")`);
    await page.waitForSelector(`${sheet} .warn:text-is("couldn't reach MusicBrainz: is this computer online?")`, { timeout: 3000 });
    if (!await page.$(`${sheet} button:text-is("File them")[disabled]`)) throw new Error('File them with nothing picked');
    await page.click(`${sheet} button:text-is("Cancel")`);
    if ((await page.evaluate(() => window.__MOCK.tidyRuns)).length !== 1) throw new Error('filed with nothing picked');
  } },
  // Nov 8, the owner's Inbox plan, item 6: It's a film… and It's an episode… look what's typed up (Radarr, Sonarr, or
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
    await page.waitForSelector('#tidy .tidytoday', { timeout: 5000 });
    if (await page.$('#tidy .tidyneedslook')) throw new Error('an empty Needs a look');
  } },
  // Nov 9, the owner: piece 4, Where should your libraries live?, "completely okay": the first time it comes first;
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
        await page.waitForSelector('#tidy .tidyinbox:has-text("Your libraries live in /Volumes/Hobbies.")', { timeout: 5000 });
        await page.click('#tidy .tidyinbox button:text-is("Change where your libraries live…")');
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
  // A window as narrow as a phone: the six sections are the sidebar's strip of icons, one under another (the tabs were
  // two rows of three before the menu, redesign-loop R9).
  { name: 'Tidy Up: in a window as narrow as a phone, the six sections sit in the sidebar strip', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await page.waitForSelector(tidyItem('Audiobooks'), { timeout: 5000 });
    const at = await page.$$eval('#tidyMenu .tidymenuitem', (b) => b.map((x) => { const r = x.getBoundingClientRect(); return [Math.round(r.left), Math.round(r.top), r.width > 0 && r.height > 0]; }));
    if (at.length !== 6 || at.some(([, , seen]) => !seen)) throw new Error(`the sections: ${JSON.stringify(at)}`);
    if (new Set(at.map(([l]) => l)).size !== 1 || at.some(([, t], i) => i && t <= at[i - 1][1])) throw new Error(`not one under another: ${JSON.stringify(at)}`);
    // Needs your OK's count reads as its subtitle, from the heading's left edge, not alone at the right.
    const [h, c] = await page.$$eval('#tidy .tidyneeds > .row h2, #tidy .tidyneeds > .row .fx-actions > *', (e) => e.map((x) => Math.round(x.getBoundingClientRect().left)));
    if (h !== c) throw new Error(`the heading starts at ${h}, its count at ${c}`);
  } },
  // VoiceOver: a running job is read when its step changes and when it ends, not on every file; a line's dot has words.
  { name: 'Tidy Up: VoiceOver hears each step and the end, not every tick, and what each line’s dot means', screen: 'tidy', mock: { tidyFails: { 'movies collect': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies collect': [{ type: 'step', n: 1, total: 2, text: 'Asking Tdarr what it finished' }, { type: 'progress', label: 'Films', done: 1, total: 4 }, { type: 'fail', text: 'Tdarr isn\'t answering' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidy .tidyshrink button:text-is("Apply smaller files")');
    await page.waitForSelector('#tidyJob h2:has-text("didn\'t finish")', { timeout: 5000 });
    const live = await page.$$eval('#tidyJob [role=status], #tidyJob [aria-live], #tidyJob[role]', (e) => e.map((x) => `${x.className}: ${x.textContent}`));
    if (live.length !== 1 || !/^sr: Collecting Tdarr's work: didn't finish/.test(live[0])) throw new Error(`what is read out: ${JSON.stringify(live)}`);
    await page.click('#tidyJob .joblog summary');
    await page.waitForSelector('#tidyJob .tidylines li strong', { timeout: 3000 });
    const said = await page.textContent('#tidyJob .tidylines li strong');
    if (said !== 'Failed: Tdarr isn\'t answering') throw new Error(`a failed line reads "${said}"`);
  } },
  // A check that found songs missing isn't asked for again as if it never ran: it says how many and whose, and offers
  // putting the old library back (asked first) or checking again; Free it… isn't offered.
  // The owner's job card (Nov 29), in its four states: Running, Paused, Done, and a step it needs first. Each case keeps
  // a picture of its card in light and dark (SMOKE_SHOTS).
  ...(() => {
    const lyricsTidy = { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 9120, none: 40, not_found: 2362 }) } } : l)) };
    const running = [{ type: 'progress', label: 'Lyrics', done: 334, total: 13933, note: '02 Divine (Meditation).m4a' }];
    const start = async (page, wait = true) => {
      await tidyTab(page, 'Inbox');
      await page.click('#tidy .tidyneeds li:has-text("could get lyrics") button:text-is("Add lyrics")', { timeout: 5000 });
      if (wait) await page.waitForSelector('#tidyJob .jobfar', { timeout: 5000 });
    };
    // A picture of the card in each state, light and dark, for the pull request (SMOKE_SHOTS=folder).
    const cardShot = async (page, state, sel = '#tidyJob') => {
      if (!process.env.SMOKE_SHOTS) return;
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      const theme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
      await page.locator(sel).screenshot({ path: join(process.env.SMOKE_SHOTS, `job-card-${state}-${theme}.png`) });
    };
    // What the card shows, without its line for screen readers (said once, as the heading).
    const shown = (page) => page.evaluate(() => { const c = document.getElementById('tidyJob')?.cloneNode(true); if (!c) return ''; c.querySelectorAll('.sr').forEach((e) => e.remove()); document.body.append(c); const t = c.innerText; c.remove(); return t; });
    return [
      { name: 'Library job card: running is one compact card, with Pause, Stop, the file in hand and the log closed', screen: 'tidy', mock: { tidy: lyricsTidy, tidyHold: true, tidyEvents: { 'music lyrics': running } }, run: async (page) => {
        await start(page);
        if ((await page.textContent('#tidyJob .jobfar')).trim() !== '334 of 13,933 · 2%') throw new Error('how far: ' + (await page.textContent('#tidyJob .jobfar')));
        if (!(await page.textContent('#tidyJob .jobnow')).startsWith('Now: 02 Divine (Meditation).m4a')) throw new Error('the file in hand: ' + (await page.textContent('#tidyJob .jobnow')));
        for (const b of ['Pause', 'Stop']) if (!(await page.locator(`#tidyJob .jobacts button:text-is("${b}")`).count())) throw new Error('no ' + b);
        const box = await page.locator('#tidyJob').boundingBox();
        if (box.height > 150) throw new Error(`the running card is ${Math.round(box.height)}px tall`);
        if (await page.$eval('#tidyJob details.joblog', (d) => d.open)) throw new Error('the technical log starts open');
        if ((await shown(page)).includes('$ homelab')) throw new Error('the command shows with the log closed');
        if ((await page.textContent('#tidyJob .joblog summary')).trim() !== 'Show technical log') throw new Error('its label: ' + (await page.textContent('#tidyJob .joblog summary')));
        await page.click('#tidyJob .joblog summary');
        await page.waitForSelector('#tidyJob .joblog summary:text-is("Hide technical log")', { timeout: 3000 });
        await page.click('#tidyJob .joblog summary');
        await assertCleanLayout(page); await cardShot(page, 'running');
        // Another library's tab: no card, one slim bar with Pause, Stop and the way back.
        await tidyTab(page, 'TV');
        if (await page.locator('#tidyJob').count()) throw new Error('Adding lyrics shows on TV');
        await page.waitForSelector('#tidy .jobbar:has-text("Adding lyrics")', { timeout: 3000 });
        await assertCleanLayout(page); await cardShot(page, 'bar-on-another-tab', '#tidy .jobbar');
        if ((await page.locator('#tidy .jobbar').count()) !== 1) throw new Error('more than one bar');
        await page.click('#tidy .jobbar .linkbtn:text-is("Open Music →")');
        await page.waitForSelector('#tidyJob .jobfar', { timeout: 3000 });
        await page.evaluate(() => { window.__MOCK.tidyStopped = true; });
      } },
      { name: 'Library job card: Pause is a calm pause with Resume, and Stop puts the card away', screen: 'tidy', mock: { tidy: lyricsTidy, tidyHold: true, tidyStopThrows: true, tidyEvents: { 'music lyrics': running } }, run: async (page) => {
        await start(page);
        await page.click('#tidyJob .jobacts button:text-is("Pause")');
        await page.waitForSelector('#tidyJob .jobicon.pause', { timeout: 5000 });
        const head = (await page.textContent('#tidyJob .jobhead')).trim();
        if (head !== 'Paused adding lyrics · 334 of 13,933 checked — ready to pick up where you left off') throw new Error('it says: ' + head);
        const text = await shown(page);
        if (/again|error|didn’t finish|didn't finish/i.test(text)) throw new Error('the pause says: ' + text);
        if (await page.locator('#tidyJob .bad, #tidyJob .jobproblems, #tidyJob .jobicon.bad').count()) throw new Error('a paused job in red or amber');
        if (!(await page.locator('#tidyJob .jobacts button:text-is("Resume")').count()) || !(await page.locator('#tidyJob .jobclose').count())) throw new Error('no Resume or ×');
        await assertCleanLayout(page); await cardShot(page, 'paused');
        // Resume runs it again; Stop on that run stops it and puts its card away.
        await page.evaluate(() => { window.__MOCK.tidyStopped = false; });
        await page.click('#tidyJob .jobacts button:text-is("Resume")');
        await page.waitForSelector('#tidyJob .jobacts button:text-is("Stop")', { timeout: 5000 });
        await page.click('#tidyJob .jobacts button:text-is("Stop")');
        await page.waitForSelector('#tidyJob', { state: 'detached', timeout: 5000 });
      } },
      { name: 'Library job card: done is one line of what changed, its figures, and only real problems with their buttons', screen: 'tidy', mock: { tidy: lyricsTidy, tidyEvents: { 'music lyrics': [
        { type: 'ok', text: 'Lyrics added to 0 songs; 2 plain ones replaced by time-synced' },
        { type: 'note', text: '1,826 aren’t on LRCLIB yet: asked again in a month' },
        { type: 'warn', text: "LRCLIB didn't answer for 33 songs: run it again later" },
        { type: 'warn', text: "Couldn't tell Navidrome about the new lyrics: no admin login: put a Navidrome administrator's user name and password in Settings › Navidrome" },
        { type: 'result', action: 'lyrics', ok: true, songs: 13933, added: 0, upgraded: 2, synced: 10963, plain: 440, instrumental: 673, not_found: 1826, untagged: 0, failed: 33 }] } }, run: async (page) => {
        await start(page, false);
        await page.waitForSelector('#tidyJob .jobicon.ok', { timeout: 5000 });
        if ((await page.textContent('#tidyJob .jobhead')).trim() !== 'Lyrics updated — 2 songs upgraded to synced lyrics') throw new Error('the headline: ' + (await page.textContent('#tidyJob .jobhead')));
        const chips = await page.$$eval('#tidyJob .jobchips li', (ls) => ls.map((l) => [l.textContent.trim(), getComputedStyle(l).fontVariantNumeric]));
        if (chips.map(([t]) => t).join(' · ') !== '13,933 checked · 10,963 synced · 440 plain · 673 instrumental · 1,826 no online match') throw new Error('the chips: ' + JSON.stringify(chips));
        if (chips.some(([, f]) => !f.includes('tabular-nums'))) throw new Error('a chip without tabular-nums');
        const tops = await page.$$eval('#tidyJob .jobchips li', (ls) => new Set(ls.map((l) => Math.round(l.getBoundingClientRect().top))).size);
        if (tops !== 1) throw new Error('the chips take more than one row');
        if ((await shown(page)).includes('LRCLIB')) throw new Error('LRCLIB on the card');
        if ((await page.locator('#tidyJob .jobproblems p').count()) !== 2) throw new Error('problems: ' + (await page.textContent('#tidyJob .jobproblems')));
        if (!(await page.locator('#tidyJob .jobproblems button:text-is("Retry 33")').count())) throw new Error('no Retry 33');
        if (/: [^:]+: /.test(await page.textContent('#tidyJob .jobproblems'))) throw new Error('a chain of colons');
        if (await page.locator('#tidyJob button', { hasText: /^Close$/ }).count()) throw new Error('the boxy Close is back');
        await assertCleanLayout(page); await cardShot(page, 'done');
        await page.click('#tidyJob .jobproblems button:text-is("Open Navidrome settings →")');
        await page.waitForSelector('#settings.active', { timeout: 5000 });
      } },
      { name: 'Library job card: a check with no backup to compare with says so once, calmly, with nothing to try again', screen: 'tidy', mock: {
        tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped' } : l)) },
        tidyEvents: { 'music verify': [{ type: 'step', n: 1, total: 1, text: 'Checking nothing went missing' }, { type: 'fail', text: "There's no backup of your originals to compare with." }] },
        tidyFails: { 'music verify': 'music verify stopped with an error: the log says why' } }, run: async (page) => {
        await tidyTab(page, 'Inbox');
        await page.click('#tidy .tidyneeds li:has-text("Check nothing went missing") button:text-is("Check")', { timeout: 5000 });
        await page.waitForSelector('#tidyJob.calm', { timeout: 5000 });
        const text = await shown(page);
        if (text.split("There's no backup of your originals to compare with.").length !== 2) throw new Error('the cause, not once: ' + text);
        if (/stopped with an error|the log says why|step 1 of 1/i.test(text)) throw new Error('a wrapper or a one-step header: ' + text);
        if (await page.locator('#tidyJob button:text-is("Try again"), #tidyJob .jobicon.bad').count()) throw new Error('a Try again bound to fail, or red');
        await assertCleanLayout(page); await cardShot(page, 'needs-a-step-first');
      } },
    ];
  })(),
  // Drag and drop (the owner, Nov 29): files dropped on another library's tab say so, with Switch to; Organize N files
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
    await page.waitForSelector('#tidyReview button:text-is("Apply to 2 books…")', { timeout: 5000 });
  } },
  // Stop on a job started elsewhere (tidy-loop.md's queue, item 3): it asks the computer to stop that job (the one shown:
  // its process and start), says Stopping… until it has, and can't be asked twice; then the card goes.
  { name: 'Tidy Up: a job started elsewhere can be stopped, and says Stopping…', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1), flags: [] };
    return { tidy: { ...tidy, lock }, tidyStopSlow: 4000 };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyRunning button:text-is("Stop")', { timeout: 5000 });
    await page.waitForSelector('#tidyRunning button:text-is("Stopping…"):disabled', { timeout: 2000 });
    const asked = await page.evaluate(() => window.__MOCK.tidyStoppedElsewhere);
    const start = await page.evaluate(() => window.__MOCK.tidy.lock?.start);
    if (!asked || asked[0] !== 4242 || asked[1] !== start) throw new Error(`asked to stop ${JSON.stringify(asked)}`);
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 12000 });
  } },
  // Following a job started elsewhere carries on after a read that fails once (tidy-loop.md's queue, item 6): the next
  // ask finds it done, and the card goes, with no click.
  { name: 'Tidy Up: following a job started elsewhere tries again after a read fails', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1), flags: [] };
    return { tidy: { ...tidy, lock }, tidyLockFails: 1, tidyLocks: [{ now: {} }] };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyRunning', { timeout: 5000 });
    // The first ask (3 s in) fails; the next (3 s later) finds it done.
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 12000 });
  } },
  // A job this window didn't start (the agent's Collect every few minutes) holds the lock: followed, and every button waits.
  { name: 'Tidy Up: a job started elsewhere shows its step and bar, every button waits, and the screen reads again once it is done', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1) };
    return { tidy: { ...tidy, lock }, tidyLocks: [
      { lock, now: { step: { type: 'step', n: 2, total: 2, text: 'Swapping in the smaller copies' }, progress: { type: 'progress', label: 'Films', done: 1, total: 4, note: 'Heat (1995)' } } },
      { now: {} },
    ] };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyRunning h2:text-is("Collecting Tdarr\'s work")', { timeout: 5000 });
    const shrink = '#tidy .tidyneeds button:text-is("Shrink")';
    if (!(await page.isDisabled(shrink))) throw new Error('Shrink could start while another job holds the lock');
    const why = await page.getAttribute(shrink, 'title');
    if (why !== "Waits for collecting Tdarr's work to finish") throw new Error(`Shrink's hover: ${why}`);
    // The first ask, a few seconds in: where the job has got to.
    await page.waitForSelector('#tidyRunning .tidystep:text-is("Step 2 of 2 · Swapping in the smaller copies")', { timeout: 8000 });
    await page.waitForSelector('#tidyRunning [role=progressbar][aria-valuenow="25"]', { timeout: 5000 });
    await page.waitForSelector('#tidyRunning .tidynow:text-is("Now: Heat (1995)")', { timeout: 5000 });
    // The next: it's done, the card goes, and the buttons are back, with no click.
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 8000 });
    await page.waitForSelector(`${shrink}:enabled`, { timeout: 5000 });
  } },
  // A swap that stopped part-way asked for an OK when it started: Carry on asks again, then runs with it (never without, which fails).
  { name: 'Tidy Up: a swap that stopped part-way asks again, then carries on with its OK', screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, kind: 'music', action: 'finalize', start: tidyAt(3) } } }, run: async (page) => {
    await page.waitForSelector('#tidyStale strong:text-is("Swapping in your cleaned library: stopped part-way")', { timeout: 5000 });
    await page.click('#tidyStale button:text-is("Carry on…")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Carry on: swapping in your cleaned library?")', { timeout: 5000 });
    if (await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) throw new Error('it ran before the OK');
    await page.click('#tidySheet button:text-is("Carry on")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[0]);
    if (JSON.stringify(ran) !== JSON.stringify(['music', 'finalize', [], true])) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } },
  // A job that stopped part-way carries on as itself, with the flags its lock kept (tidy-loop.md's queue, item 2): Tidy
  // lyrics as Tidy lyrics (never Add lyrics, which asks LRCLIB about every song), Set up Tdarr and Check Downloads with
  // --apply (without it, a preview that takes no lock, and the card stays). A lock from before flags were kept: Tdarr
  // and Downloads lock only with --apply, so that is what they had; lyrics can't tell, so it says to start it again.
  ...[
    ['Tidy lyrics carries on as Tidy lyrics', { kind: 'music', action: 'lyrics', flags: ['--tidy'] }, 'Tidying lyrics', ['music', 'lyrics', ['--tidy']]],
    ['Set up Tdarr carries on with --apply', { kind: 'tdarr', action: 'setup', flags: ['--apply'] }, 'Setting up Tdarr', ['tdarr', 'setup', ['--apply']]],
    ['Check Downloads from an old lock carries on with --apply', { kind: 'inbox', action: 'scan' }, 'Checking Downloads', ['inbox', 'scan', ['--apply']]],
    ['lyrics from an old lock says to start it again, and runs nothing', { kind: 'music', action: 'lyrics' }, 'Adding lyrics', null],
  ].map(([what, lock, title, runs]) => ({ name: `Tidy Up: a job that stopped part-way, ${what}`, screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, start: tidyAt(3), ...lock } } }, run: async (page) => {
    await page.waitForSelector(`#tidyStale strong:text-is("${title}: stopped part-way")`, { timeout: 5000 });
    if (!runs) {
      if (await page.isVisible('#tidyStale button')) throw new Error('a lock that cannot say offers Carry on');
      await page.waitForSelector('#tidyStale:has-text("Music")', { timeout: 2000 });
      return;
    }
    await page.click('#tidyStale button:text-is("Carry on")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(ran) !== JSON.stringify(runs)) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } })),
  // Which books were left alone isn't kept with the job, so a books apply never carries on by itself: the review opens.
  { name: 'Tidy Up: a books apply that stopped part-way opens the review, and applies nothing by itself', screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, kind: 'books', action: 'apply', start: tidyAt(3) } } }, run: async (page) => {
    await page.waitForSelector('#tidyStale strong:text-is("Tidying your books: stopped part-way")', { timeout: 5000 });
    await page.click('#tidyStale button:text-is("Open the review")');
    await page.waitForSelector(tidyItem('Books') + '.on', { timeout: 5000 });
    await page.waitForSelector('#tidyReview', { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns || []);
    if (ran.length) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } },
  // Stop waits for a safe point, which can take minutes: until then, the panel says it's stopping and Stop can't be pressed again.
  { name: 'Tidy Up: Stop says it is stopping until the job reaches a safe point', screen: 'tidy', mock: { tidyHold: true, tidyStopSlow: 1500, tidyEvents: { 'tv scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Episodes', done: 5, total: 800, note: 'Frieren S01E05' }] } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidyneeds button:text-is("Scan")');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Now: Frieren S01E05")', { timeout: 5000 });
    await page.click('#tidyJob button:text-is("Stop")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: stopping")', { timeout: 2000 });
    if (!(await page.isDisabled('#tidyJob button:text-is("Stopping…")'))) throw new Error('Stop could be pressed again');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Stopping at the next safe point")', { timeout: 2000 });
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
  } },
  // Take 2 (Nov 7, the owner's ask): the thing to do next leads Needs your OK, above a step that throws things away;
  // the libraries sit on a shelf, each with what it holds, how far along it is (only what the record can say), and
  // what it waits on; a tile opens its tab, which opens on that library.
  { name: 'Tidy Up: Overview leads with the next thing to do, and the shelf opens each library', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    const first = await page.$eval('#tidy .tidyneeds li', (li) => [li.querySelector('strong')?.textContent.trim(), !!li.querySelector('button.primary')]);
    if (first[0] !== '2,402 songs could get lyrics' || !first[1]) throw new Error(`Needs your OK starts with ${JSON.stringify(first)}`);
    const tiles = await page.$$eval('#tidy .tidyshelf .tidytile', (b) => b.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    const want = ['Music13,932 songs · 520 GB83% with lyrics', 'Movies356 films · 1.4 TB87% space-optimized', 'TV820 GB', 'Books412 books · 12 GB', "AudiobooksFolder not found"]; // the Hobbies drive is plugged in (its check is ok): the folder is what's gone (Library audit L3)
    if (tiles.length !== 5 || want.some((w, i) => !tiles[i].startsWith(w))) throw new Error(`the shelf: ${JSON.stringify(tiles)}`);
    if (!tiles[0].includes('2,402 songs could get lyrics') || !tiles[1].includes('Shrink 42 films')) throw new Error(`the tiles don't say what waits: ${JSON.stringify(tiles)}`);
    await page.click('#tidy .tidyshelf .tidytile:has-text("Movies")');
    await page.waitForSelector(tidyItem('Movies') + '.on', { timeout: 3000 });
    await page.waitForSelector('#tidy .tidyhero h2:has-text("Movies")', { timeout: 3000 });
  } },
  { name: 'Tidy Up: Music opens on its steps, each done one with when, and freeing the space next', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyhero .tidytrack', { timeout: 3000 });
    const steps = await page.$$eval('#tidy .tidytrack li', (ls) => ls.map((l) => `${l.className}:${l.querySelector('strong').textContent}`));
    if (JSON.stringify(steps) !== JSON.stringify(['done:Scanned', 'done:Tidy copy built', 'done:Swapped in', 'done:Every song checked', 'now:Old library freed'])) throw new Error(`steps: ${JSON.stringify(steps)}`);
    const facts = (await page.textContent('#tidy .tidyhero .tidyfacts')).replace(/\s+/g, '');
    if (!facts.includes('Songs13,932') || !facts.includes('Onthedrive520GB') || !facts.includes('Withlyrics83%')) throw new Error(`the facts: ${facts}`);
  } },
  // The owner, Nov 6: a new Mac with the media drive unplugged and no Python, ffmpeg, or Calibre had nine rows under
  // Needs your OK. Now two: plug in the drive (the libraries on it named, Choose another… for media elsewhere), and the
  // tools a library here needs, in one row (Python only, while every library is away). Once the drive is back, the
  // tools row names all three; Calibre's also sits on Books' tab.
  ...(() => {
    const fresh = { ...tidy, activity: [], freed: 0, drive: null,
      libraries: ['music', 'movies', 'tv', 'books', 'audiobooks'].map((kind) => ({ kind, folder: `/Volumes/Media/${kind === 'books' ? 'Books' : kind}`, found: false, stage: 'new', freed: 0 })),
      checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, name: 'The Media drive', ok: false, note: "/Volumes/Media isn't there", fix: 'Plug in the media drive (or set MEDIA_ROOT in Settings)' }
        : c.id === 'python' ? { ...c, ok: false, note: 'Not found', fix: 'Install Python 3: brew install python (or the installer from python.org)' }
        : c.id === 'ffmpeg' ? { ...c, ok: false, note: 'Not installed', fix: 'Install ffmpeg: brew install ffmpeg in Terminal (Homebrew is at brew.sh)' }
        : c.id === 'calibredb' ? { ...c, ok: false, note: 'Not installed', fix: "Install the Calibre app (Calibre-Web doesn't include its tools)" } : c)) };
    const back = { ...fresh, checks: fresh.checks.map((c) => (c.id === 'drive' ? { ...c, ok: true, note: '/Volumes/Media' } : c)),
      libraries: fresh.libraries.map((l) => ({ ...l, found: true })) };
    const rows = (page) => page.$$eval('.tidyneeds li', (li) => li.map((r) => r.querySelector('.title, strong')?.textContent.trim() || r.textContent.trim().slice(0, 60)));
    return [
      { name: 'Tidy Up on a new Mac with the drive away: two things, not nine', screen: 'tidy', mock: { tidy: fresh }, run: async (page) => {
        await page.waitForSelector('.tidyneeds li', { timeout: 5000 });
        const got = await rows(page);
        if (JSON.stringify(got) !== JSON.stringify(['Plug in the Media drive', 'Install Python 3'])) throw new Error(`Needs your OK lists: ${JSON.stringify(got)}`);
        await page.waitForSelector('.tidyneeds li:has-text("Music, Movies, TV, Books and Audiobooks are on it")');
        await page.waitForSelector('.tidyneeds li:has-text("Install Python 3"):has-text("brew install python (or the installer from python.org)")');
        // Choose another… opens Where should your libraries live?, as the Inbox's link does.
        await page.click('.tidyneeds li:has-text("Plug in the Media drive") button:has-text("Choose another…")');
        await page.waitForSelector('#tidy .tidyplaces h2:text-is("Where should your libraries live?")', { timeout: 3000 });
        // Its drives come a moment after it opens and push Cancel down: a click aimed before they're in can land on a
        // drive instead (smoke (light) on #595, smoke (dark) on main, Nov 11). Cancel once they're listed.
        await page.waitForSelector('#tidy .tidyplaces .tidydrives', { timeout: 3000 });
        await page.click('#tidy .tidyplaces button:text-is("Cancel")');
        await page.waitForSelector('.tidyneeds li:has-text("Plug in the Media drive")', { timeout: 3000 });
      } },
      { name: 'Tidy Up once the drive is back: the tools in one row, Calibre on Books too', screen: 'tidy', mock: { tidy: back }, run: async (page) => {
        await page.waitForSelector('.tidyneeds li', { timeout: 5000 });
        const got = await rows(page);
        if (got[0] !== "Install Python 3, ffmpeg and Calibre's tools" || got.some((t) => /drive/.test(t))) throw new Error(`Needs your OK lists: ${JSON.stringify(got)}`);
        await tidyTab(page, 'Books');
        await page.waitForSelector(".tidyneeds li:has-text(\"Install Python 3 and Calibre's tools\")", { timeout: 3000 });
      } },
    ];
  })(),
  // The owner, Nov 7: "I don't see the lyrics option". Never checked: Overview offers the check (it was on the Music tab
  // only). Checked, with nothing to tidy or add: the Music tab still has a Lyrics row, what the check found, and Check
  // again (before, no lyrics option was left anywhere).
  ...(() => {
    const withLyrics = (result) => ({ ...tidy, libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
      : { ...l, last: Object.fromEntries(Object.entries(l.last).filter(([k]) => k !== 'lyrics').concat(result ? [['lyrics', tidyRun('lyrics', 5, result)]] : [])) })) });
    return [
      { name: 'Lyrics never checked: Overview offers the check', screen: 'tidy', mock: { tidy: withLyrics(null) }, run: async (page) => {
        await tidyTab(page, 'Inbox');
        await page.waitForSelector('#tidy .tidyneeds li:has-text("See how many songs have lyrics") button:text-is("Check lyrics")', { timeout: 5000 });
        await page.click('#tidy .tidyneeds li:has-text("See how many songs have lyrics") button:text-is("Check lyrics")');
        await page.waitForFunction(() => window.__MOCK.tidyRuns.some((r) => r.slice(0, 3).join(' ') === 'music lyrics --check'), null, { timeout: 5000 });
      } },
      // Said little (CLAUDE.md, Say little): when it was checked under the name, what the check counted behind ⓘ.
      { name: 'Lyrics checked, nothing to do: Music still has a Lyrics row and Check again', screen: 'tidy', mock: { tidy: withLyrics({ check: true, synced: 13700, plain: 228, none: 0, to_clean: 0, instrumental: 4 }) }, run: async (page) => {
        await tidyTab(page, 'Music');
        const row = '#tidy .tidyneeds li:has(strong:text-is("Lyrics"))';
        await page.waitForSelector(`${row}:has-text("Checked 5 hours ago") button:text-is("Check again")`, { timeout: 5000 });
        if (await page.locator(`${row} .muted:has-text("time-synced")`).count()) throw new Error('the counts are still a line under Lyrics');
        await page.hover(`${row} .tidyhint`);
        const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
        await tip.waitFor({ state: 'visible', timeout: 3000 });
        if ((await tip.textContent()) !== '13,700 songs time-synced · 228 plain · none with two languages on one line') throw new Error('ⓘ says ' + (await tip.textContent()));
      } },
    ];
  })(),
  // Music says little (CLAUDE.md, Say little, as System Settings does): a row is its name, a state of two or three words,
  // and its button; how it works is behind ⓘ beside the name, not a line under it.
  { name: 'Music says little: how each thing works is behind ⓘ, not a line under it', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    const row = (t) => `#tidy .tidyneeds li:has(strong:text-is("${t}"))`;
    await page.waitForSelector(row('Free the old music library'), { timeout: 5000 });
    const want = [['Free the old music library', 'Every song made it', '68 copies set aside go with it, to the Trash'],
      ['Tidy Navidrome after the swap', '', 'A full scan, and the old paths it still lists removed'],
      ['A smart playlist for each genre', '', 'Navidrome fills them by itself as music is added']];
    for (const [title, sub, hint] of want) {
      const got = await page.locator(`${row(title)} .grow > :not(strong)`).allTextContents();
      if (got.join('|') !== sub) throw new Error(`${title}: the line under it says ${JSON.stringify(got)}`);
      await page.hover(`${row(title)} .tidyhint`);
      const tip = page.locator(`${row(title)} .tidyhint [role=tooltip]`);
      await tip.waitFor({ state: 'visible', timeout: 3000 });
      if ((await tip.textContent()) !== hint) throw new Error(`${title}: ⓘ says ${await tip.textContent()}`);
      await page.mouse.move(0, 0);
    }
    // Gone from under the names: the how, and the lyrics counts.
    for (const gone of ['A full scan, and the old paths', 'Navidrome fills them by itself', 'set aside go with it', 'time-synced']) {
      if (await page.locator(`#tidy .tidyneeds li .grow > .muted:has-text("${gone}")`).count()) throw new Error(`"${gone}" is still a line under a row`);
    }
  } },
  // Library audit L10: with the review open on Books, its Apply is the one main button; Look…, which opens that review, is
  // quiet there. On Overview, where no review shows, Look… stays the main button of its row.
  { name: 'Library: Books has one main button, Apply, with the review open', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidyReview button.primary:has-text("Apply to")', { timeout: 5000 });
    const mains = await page.$$eval('#tidy .tidybody button.primary, #tidy .tidybody .btn.primary', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    if (mains.length !== 1 || !/^Apply to/.test(mains[0])) throw new Error('main buttons: ' + mains.join(' | '));
    if (!(await page.isVisible('#tidy .tidyneeds button:has-text("Look…")'))) throw new Error('Look… is gone, not quiet');
  } },
  // Library audit L3: a library whose folder is gone from a drive that's plugged in says so, with Choose another (where the
  // libraries live); one whose
  // drive is unplugged says that. It said "its drive isn't plugged in" of both, beside the drive's card saying it was.
  { name: "Library: a folder gone from a plugged-in drive says so, with Choose another", screen: 'tidy', run: async (page) => {
    // Said in a few words, the folder under them; that its drive is plugged in is behind ⓘ (Library audit L14).
    const row = page.locator('#tidy .tidyneeds li:has(strong:text-is("Audiobooks: folder not found"))');
    await row.first().waitFor({ timeout: 5000 });
    if (await page.locator('#tidy :text("drive not plugged in")').count()) throw new Error('it says the drive is unplugged, with the drive plugged in');
    await row.first().locator('.tidyhint').hover();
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
    await notice.locator('.tidyhint').hover();
    await notice.locator('[role=tooltip]').waitFor({ state: 'visible', timeout: 3000 });
    if ((await notice.locator('[role=tooltip]').textContent()) !== "Its drive is plugged in: moved or renamed? Nothing here runs until it's found.") throw new Error('ⓘ says ' + (await notice.locator('[role=tooltip]').textContent()));
    // Its notice says it all: no card of "Plug in its drive…" or "Nothing yet" below it (Library audit L5).
    const cards = await page.$$eval('#tidy .fx-board .fx-widget h2', (hs) => hs.map((h) => h.firstChild.textContent.trim()));
    if (cards.length) throw new Error('empty cards below the notice: ' + cards.join(', '));
    await choose.click();
    await page.waitForSelector('#tidy .tidyplaces h2:text-is("Where should your libraries live?")', { timeout: 5000 });
  } },
  // Podcasts (the owner, Dec 3: "every time i configure these podcasts they always start to drift and will eventually
  // stall"): where podcasts show, a few words while all keep up; each that can't, with why, in amber; the how behind ⓘ.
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
  // Library audit L15: an empty What I did today, below Needs your OK, touched it (no gap between the two boards).
  { name: 'Library: What I did today keeps the gap below Needs your OK', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidytop .tidyneeds', { timeout: 5000 });
    const gap = await page.evaluate(() => document.querySelector('#tidy .tidytoday').getBoundingClientRect().top - document.querySelector('#tidy .tidytop').getBoundingClientRect().bottom);
    if (gap < 12) throw new Error(`What I did today sits ${gap}px below Needs your OK`);
  } },
  { name: "Library: a library whose drive is unplugged says its drive, not its folder", screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)), libraries: tidy.libraries.map((l) => ({ ...l, found: false })) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyshelf .tidytile', { timeout: 5000 });
    const facts = await page.$$eval('#tidy .tidyshelf .tidytilefacts', (fs) => fs.map((f) => f.textContent));
    if (facts.some((f) => f !== 'Drive not plugged in')) throw new Error('the shelf: ' + facts.join(' | '));
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .notice:has(strong:has-text("Movies: drive not plugged in")) .muted:text-is("/Volumes/Hobbies/movies")', { timeout: 5000 });
  } },
  // Library and Finances keep to their own: no health line across Library's top (the owner, Nov 29); on Settings, stopped
  // apps alone are amber, as their dots are, and an unwell one red.
  { name: 'Health in one line: none on Library, amber for a stopped app, red for an unwell one', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('#oneLine')) throw new Error('the health line shows on Library');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#oneLine.trouble.mild:has-text("Mealie: Stopped") #oneText.warn', { timeout: 5000 });
    await page.evaluate(() => window.__emit('status:changed', { status: { ...window.__MOCK.status, apps: window.__MOCK.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, health: 'unhealthy' } : a)) } }));
    await page.waitForSelector('#oneLine.trouble:not(.mild) #oneText.bad', { timeout: 5000 });
  } },
];
