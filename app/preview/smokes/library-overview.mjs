// Library's smokes for Overview and the whole screen: what needs your OK, the first line, the shelf, every card's edges and
// headings, the theme, a narrow window, VoiceOver and the health line.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { status } from '../fixtures/home.mjs';
import { tidy, tidyRun } from '../fixtures/library.mjs';
import { tidyHistory, tidyItem, tidyTab } from '../fixtures/steps-library.mjs';
import { homeCount } from '../fixtures/steps.mjs';

const cover = (c, w, h) => `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><rect width="100%" height="100%" fill="${c}"/></svg>`)}`;
const carrying = [
  { kind: 'podcasts', title: 'Tuesday', sub: 'The Daily', percent: 40, left: 12, app: 'audiobookshelf', path: '/item/p1', art: cover('#357', 240, 240) },
  { kind: 'tv', title: 'The Bear', sub: 'S1 E2', percent: 33, left: 20, app: 'jellyfin', path: '/web/#/details?id=e2', art: cover('#754', 160, 240) },
  { kind: 'audiobooks', title: 'Dune', sub: 'Frank Herbert', percent: 40, left: 360, app: 'audiobookshelf', path: '/item/b1' },
  { kind: 'movies', title: 'Heat', sub: '1995', percent: 50, app: 'jellyfin', path: '/web/#/details?id=m1' },
];

// Three nobody has watched, as Keep or let go has them: the biggest first.
const unwatched = [['movies', 'Waterworld', '1995', 135, 'Action', 48e9], ['tv', 'The Alienist', '', 49, 'Drama', 31e9], ['movies', 'Clue', '1985', 94, 'Comedy', 2e9]]
  .map(([kind, title, year, minutes, genre, size]) => ({ kind, minutes, genre, item: { id: title, title, year, size, added: 0, cover: true } }));

export const libraryOverviewSmokes = [
  // What was left partway, on one shelf: each opens in its app where it stopped. Nothing left, no card.
  { name: 'Library: nothing partway, no Carry on', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyNew, .tidynew', { timeout: 5000 });
    if (await page.$('#tidyCarry')) throw new Error('an empty Carry on');
  } },
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Library: Carry on${size ? ` at ${size[0]}` : ', on a phone'}`, screen: size ? 'tidy' : 'status', ...(!size && { phone: ['companion', 'can-change'] }), mock: { tidyCarry: carrying }, run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] }); else await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidyCarry li', { timeout: 5000 });
    const rows = await page.$$eval('#tidyCarry li button', (l) => l.map((b) => [...b.children].slice(1).map((e) => e.textContent).join('/')));
    if (rows.join() !== 'Tuesday/12 min left,The Bear/S1 E2,Dune/6 h left,Heat/1995') throw new Error('rows: ' + rows);
    if (process.env.SMOKE_SHOTS) await page.locator('#tidyCarry').screenshot({ path: `${process.env.SMOKE_SHOTS}/carry-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await assertCleanLayout(page);
    await page.click('#tidyCarry li:has-text("The Bear") button');
    await page.waitForFunction(() => window.__MOCK.opened, null, { timeout: 5000 });
    const went = await page.evaluate(() => window.__MOCK.opened);
    if (!/^https?:\/\/[^/]+\/web\/#\/details\?id=e2$/.test(went)) throw new Error('went to ' + went);
  } })),
  // Every card on Tidy Up holds its words and buttons inside its edges, as Status's do (its own cards once had none),
  // on every tab and while a job runs.
  { name: 'Tidy Up: every card keeps its contents off its edges', screen: 'tidy', mock: { tidyHold: true, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)) }, tidyEvents: { 'audiobooks scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Books', done: 5, total: 20, note: 'Dune' }] } }, run: async (page) => {
    await page.waitForSelector('#tidy .card', { timeout: 5000 });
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
    await page.waitForSelector('#tidy .card', { timeout: 5000 });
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
  { name: 'Tidy Up: Overview has only what needs you; each library lists its own chores, and the counts agree', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    const rows = await page.$$eval('#tidy .tidyneeds li:not(.tidygroup)', (ls) => ls.map((l) => [l.querySelector('strong')?.textContent.trim(), l.querySelector('button')?.textContent.trim() || '']));
    if (JSON.stringify(rows) !== JSON.stringify([['Audiobooks: folder not found', 'Choose another…']])) throw new Error('Overview lists ' + JSON.stringify(rows)); // its drive is plugged in (Library audit L3); said, not counted
    // One thing: the folded line says which. The chores are on their libraries' pages, and the sidebar counts them there.
    // Each is on its own library's page, with its button.
    for (const [tab, box, words, button] of [['Music', '.tidyswapbar', 'Free the old library', 'Free it…'], ['Music', '#tidyTodo li', '2,402 songs could get lyrics', 'Add lyrics'], ['Movies', '#tidyTodo li', 'Shrink 42 films', 'Shrink'],
      ['Movies', '.tidyshrink', 'Shrinking Heat (1995)', 'Apply smaller files'], ['Books', '.tidyreviewline', '2 books could look tidier', 'Look…'], ['TV', '#tidyTodo li', 'Look at your shows first', 'Scan']]) {
      await tidyTab(page, tab);
      await page.waitForSelector(`#tidy ${box}:has-text("${words}") button:text-is("${button}")`, { timeout: 5000 }).catch(() => { throw new Error(`${tab} has no ${button} beside “${words}”`); });
    }
    await tidyTab(page, 'Movies');
    if (!(await page.textContent('#tidyTodo li:has-text("Shrink 42 films")')).includes('380 GB')) throw new Error('the shrink does not say what it wins back');
    await tidyTab(page, 'Inbox');
    // The sidebar counts the chores where they are.
    const side = (await page.$$eval('#tidyMenu .tidymenuitem :is(.count, .total)', (es) => es.reduce((n, e) => n + Number(e.textContent), 0)));
    if (side !== 6) throw new Error(`the sidebar's counts add up to ${side}`);
    // No figures and no counting line under the title: only a running shrink is said there.
    if (await page.locator('#tidy .tidykpi').count()) throw new Error('Overview still has its figures');
    const lead = await page.locator('#tidy .header .lead').textContent().catch(() => '');
    if (lead && !lead.startsWith('Shrinking ')) throw new Error('the line under the title says ' + lead);
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidyneeds li:has-text("Look at your shows first") button:text-is("Scan")');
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
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidyneeds li:has-text("Look at your shows first") button:text-is("Scan")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: didn\'t finish")', { timeout: 5000 });
    const why = (await page.textContent('#tidyJob .jobcause')).trim();
    if (!why.startsWith('ffmpeg and ffprobe: Not installed.')) throw new Error('the card says ' + why);
    await page.click('#tidyJob .jobproblems button:text-is("Install ffmpeg")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: done")', { timeout: 8000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns.map((r) => r.slice(0, 2).join(' ')));
    if (runs.join() !== 'tv scan,install ffmpeg,tv scan') throw new Error('ran: ' + runs.join());
    await tidyTab(page, 'Inbox');
    await page.waitForFunction(() => !document.querySelector('#tidy .tidyneeds li button')?.closest('li')?.textContent.includes('Install ffmpeg'), null, { timeout: 5000 })
      .catch(() => { throw new Error('the Install row stayed after ffmpeg was fetched'); });
  } },
  // Music needs a newer Python than the rest: one row, Install with Homebrew here, and no other library asks for it.
  { name: 'Library: music without a new enough Python has Install, and only music asks', screen: 'tidy', mock: (() => {
    const check = { id: 'music-python', name: 'Python 3.13', ok: false, needs: 'music', note: 'Music needs a newer Python than 3.10', fix: 'Music needs it: Install runs brew install python@3.13 for you', install: 'python' };
    return { tidy: { ...tidy, checks: [...tidy.checks, check] },
      tidyEvents: { 'install python': [{ type: 'ok', text: 'Python is ready: Library uses it from now on' }] }, tidyAfter: { 'install python': { tidy } } };
  })(), run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.waitForSelector('#tidy .tidyneeds li:has-text("Install Python 3.13") button:text-is("Install")', { timeout: 5000 });
    await tidyTab(page, 'TV');
    if (await page.locator('#tidy li:has-text("Install Python 3.13")').count()) throw new Error('TV asks for the Python only music needs');
    await page.evaluate(() => { window.__MOCK.tidyRuns = []; });
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidyneeds li:has-text("Install Python 3.13") button:text-is("Install")');
    await page.waitForFunction(() => !document.querySelector('#tidy .tidyneeds')?.textContent.includes('Install Python'), null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns.map((r) => r.slice(0, 2).join(' ')));
    if (runs.join() !== 'install python') throw new Error('ran: ' + runs.join());
  } },
  // With no Homebrew or winget: python.org's page.
  { name: 'Library: a newer Python with nothing here to install it opens python.org', screen: 'tidy', mock: { tidy: { ...tidy, checks: [...tidy.checks, { id: 'music-python', name: 'Python 3.13', ok: false, needs: 'music', note: 'Music needs a newer Python than 3.10', fix: 'Music needs it: get it from python.org, or your package manager' }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy li:has-text("Install Python 3.13") button:text-is("Get Python")', { timeout: 5000 });
  } },
  // Calibre missing: its row opens Calibre's download page (it's a whole app, so the app doesn't fetch it).
  { name: 'Tidy Up: Calibre missing: its row opens Calibre’s download page', screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'calibredb' ? { ...c, ok: false, note: 'Not installed', fix: "Install the Calibre app (Calibre-Web doesn't include its tools)" } : c)) } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidyneeds li:has-text("Calibre’s tools") button:text-is("Get Calibre"), #tidy .tidyneeds li:has-text("Calibre\'s tools") button:text-is("Get Calibre")', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.opened === 'https://calibre-ebook.com/download', null, { timeout: 3000 })
      .catch(async () => { throw new Error('opened ' + (await page.evaluate(() => window.__MOCK.opened))); });
  } },
  // Every song has lyrics, but some show two languages on one line (a translation after a caret): Overview still
  // offers to set them apart, which the lyrics job does.
  { name: 'Tidy Up: songs with two languages on one line are offered on Music', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 13932, none: 0, to_clean: 12 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'ok', text: 'Lyrics added to 0 songs; 0 plain ones replaced by time-synced' },
      { type: 'note', text: '12 had a translation after a caret on each line: each is on its own line under its original now' }, { type: 'result', action: 'lyrics', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    const row = '#tidy .tidyneeds li:has-text("two languages on one line")';
    await page.waitForSelector(row, { timeout: 5000 });
    const text = await page.textContent(row);
    if (!text.includes('12 songs show two languages on one line')) throw new Error('the row says ' + text);
    await page.click(`${row} button:text-is("Tidy lyrics")`);
    await page.waitForSelector('#tidyJob.done .jobhead', { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns || []);
    // Set right on this computer: never a wait on LRCLIB.
    if (!ran.some((r) => r[0] === 'music' && r[1] === 'lyrics' && (r[2] || []).includes('--tidy'))) throw new Error('ran ' + JSON.stringify(ran));
  } },
  // Thousands of songs with no lyrics yet, and some with two languages on one line: setting those
  // apart is offered on its own, not only inside Add lyrics, which asks LRCLIB about every song first.
  { name: 'Tidy Up: two languages on one line are tidied even with songs still to ask LRCLIB about', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, none: 2402, to_clean: 3150 }) } } : l)) } }, run: async (page) => {
    await tidyTab(page, 'Music');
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
  { name: 'Tidy Up: an older lyrics check is offered again on Music', screen: 'tidy', mock: {
    tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 13932, none: 0, cleaned: 0 }) } } : l)) },
    tidyEvents: { 'music lyrics': [{ type: 'result', action: 'lyrics', ok: true, check: true, to_clean: 12 }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    const row = '#tidy .tidyneeds li:has-text("Look over the lyrics again")';
    await page.waitForSelector(row, { timeout: 5000 });
    await page.click(`${row} button:text-is("Check lyrics")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).some((r) => r[0] === 'music' && r[1] === 'lyrics' && (r[2] || []).includes('--check')), null, { timeout: 5000 });
  } },
  // A shelf that scrolls sideways (What's new) never makes the page wider than an iPad's window, its buttons past the edge.
  { name: "Library: the page is as wide as an iPad's window, whatever its shelves hold", screen: 'tidy', phone: ['companion', 'can-change'], run: async (page) => {
    for (const [width, height] of [[1210, 834], [834, 1210]]) {
      await page.setViewportSize({ width, height });
      await page.waitForSelector('#tidyNew li', { timeout: 5000 });
      const right = await page.evaluate(() => Math.round(document.querySelector('main').getBoundingClientRect().right));
      if (right > width) throw new Error(`the page is ${right - width}px past the window at ${width}`);
      await assertCleanLayout(page);
    }
  } },
  // With nothing waiting, Overview asks nothing: no Needs you line, and no count in the sidebar.
  { name: 'Tidy Up: with nothing to do, Overview asks nothing', screen: 'tidy', mock: { tidy: { ...tidy, libraries: [
    { ...tidy.libraries[0], stage: 'freed', last: { ...tidy.libraries[0].last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 13932, none: 0, to_clean: 0 }) } },
    { ...tidy.libraries[1], last: { review: tidyRun('review', 1, { books: 412, changes: 0 }) } },
    { ...tidy.libraries[2], counts: { lean: 352 }, waiting: 0, last: { scan: tidyRun('scan', 3, { files: 352, bloated: 0 }) } },
    { ...tidy.libraries[3], last: { scan: tidyRun('scan', 3, { files: 800, bloated: 0 }) } },
    { ...tidy.libraries[4], found: true, last: { scan: tidyRun('scan', 3, { files: 40, books: 0 }) } },
  ] }, tidyReview: [] }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    // Nothing waits: no Needs you line at all (quiet by default), the libraries and the drive as ever, and no count.
    await page.waitForSelector('#tidy .tidylibs .ovli', { timeout: 5000 });
    if (await page.locator('#tidyNeeds').count()) throw new Error('a Needs you line with nothing to do');
    if (await page.locator('#tidyMenu .tidymenuitem :is(.count, .total)').count()) throw new Error('the sidebar counts something with nothing to do');
  } },
  // A Mac older than this window (the mirror draws its Library) sends five libraries, no comics: no Comics section,
  // and Overview reads as before.
  { name: 'Tidy Up from a Mac with five libraries: no Comics section, and Overview reads', screen: 'tidy', mock: { tidy: { ...tidy, podcastsFolder: undefined, libraries: tidy.libraries.filter((l) => l.kind !== 'comics') } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    if (await page.$('#tidyMenu .tidymenuitem[data-tab="comics"]')) throw new Error('a Comics section with no comics library');
    // Five libraries, and Games after them.
    const names = await page.$$eval('#tidy .tidylibs .ovname strong', (e) => e.map((x) => x.textContent));
    if (JSON.stringify(names) !== JSON.stringify(['Music', 'Movies', 'TV', 'Books', 'Audiobooks', 'Games'])) throw new Error('the libraries: ' + JSON.stringify(names));
  } },
  // Overview's books row opens the Books tab, with its review.
  { name: 'Tidy Up: Books’ own row opens its review', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Books');
    await page.click('#tidy :is(.tidyneeds li:has-text("could look tidier"), .tidyreviewline) button:text-is("Look…")');
    await page.waitForSelector('#tidyReview li:has-text("Project Hail Mary")', { timeout: 5000 });
    if (!(await page.$(tidyItem('Books') + '.on'))) throw new Error('the Books tab is not the one picked');
  } },
  // A tab kept from before the tabs changed opens where its things are now.
  { name: 'Tidy Up: a tab kept from before opens where its things are now', screen: 'tidy', mock: { tidyTab: 'inbox' }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (!(await page.$(tidyItem('Overview') + '.on'))) throw new Error('New downloads did not open on Inbox');
  } },
  // Rows as Finances lists them (L5): each caption on one line at 860px where it fits, said shorter where it ran on.
  { name: 'Tidy Up: rows say their caption on one line at 860px', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
    : { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, plain: 2210, none: 2402, to_clean: 0 }) } })) } }, run: async (page) => {
    await page.setViewportSize({ width: 860, height: 900 });
    const wraps = [];
    for (const [tab, rows] of [['Music', ['could get lyrics', 'Lyrics']], ['Movies', ['Auto-file new movie downloads']], ['TV', ['Auto-file new TV downloads']]]) {
      await tidyTab(page, tab);
      for (const r of rows) {
        const li = page.locator(`#tidy .tidyneeds li:has(strong:text-is("${r}")), #tidy .tidyneeds li:has(strong:has-text("${r}"))`).first();
        await li.waitFor({ timeout: 5000 });
        const lines = await li.evaluate((l) => { const e = l.querySelector('.grow > .muted, .grow > .line'); if (!e) return -1; return Math.round(e.getBoundingClientRect().height / (parseFloat(getComputedStyle(e).lineHeight) || 20)); });
        // A row may have no caption now (no lines that only explain); one that has one keeps it to one line.
        if (lines > 1) wraps.push(`${tab} › ${r}: ${lines} lines`);
      }
    }
    if (wraps.length) throw new Error(wraps.join('; '));
    // Who does what in the row, by name; and the header's Folders and when… reads as one line, no gap in its middle.
    const said = await page.locator('#tidy .tidyneeds li:has-text("Auto-file new TV downloads")').innerText();
    if (!/Sonarr downloads, Library names and files/.test(said) || /They find/.test(said)) throw new Error('who files the downloads: ' + said);
    const gap = await page.$eval('#tidy .tidyfoldersbtn .tidyandwhen', (w) => { const r = document.createRange(); r.selectNodeContents(w.previousSibling); return w.getBoundingClientRect().left - r.getBoundingClientRect().right; });
    if (Math.abs(gap) > 1) throw new Error(`Folders and when… has ${gap}px in its middle`);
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
  // One figure, one way: the screen counts sizes as the engines do (1000 to a KB, as the Finder counts a drive).
  { name: 'Tidy Up: a size reads the same on the drive, Music’s first line, and Movies’ To do', screen: 'tidy', run: async (page) => {
    // The drive's legend says each library's size as Music's page does (1000 to a KB, as the Finder counts a drive).
    const legend = (await page.textContent('#tidyDrive .dlegend li:has(.dname:text-is("Music")) .dsize', { timeout: 5000 })).trim();
    // What was won back is said nowhere on the front page any more (the owner, Dec 20: fluff).
    if (/won back/i.test(await page.textContent('#tidy'))) throw new Error('the front page still says what was won back');
    await tidyTab(page, 'Music');
    const lead = await page.textContent('#tidy .header .lead');
    if (legend !== '520 GB' || !lead.includes('520 GB')) throw new Error(`the drive says ${legend}, Music's first line ${lead}`);
    await tidyTab(page, 'Movies');
    const gain = await page.textContent('#tidyTodo .tidygain');
    if (gain !== '380 GB') throw new Error(`what Shrink wins back: ${gain} (the scan's saving is 380e9)`);
  } },
  // Install counts as a thing to OK on Overview, so Needs you's folded line counts it too.
  { name: 'Tidy Up: Needs you’s line counts what it lists, a tool to install included', screen: 'tidy', mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'ffmpeg' ? { ...c, ok: false, note: 'Not installed', fix: 'Install runs brew install ffmpeg for you', install: true } : c)) } }, run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds button:text-is("Install")', { timeout: 5000 });
    const sub = (await page.textContent('#tidyNeeds .tidyfoldsub')).trim();
    const side = (await page.$$eval('#tidyMenu .tidymenuitem :is(.count, .total)', (es) => es.reduce((n, e) => n + Number(e.textContent), 0)));
    // The tool is the computer's, not one library's: counted on the fold, not in any library's sidebar count.
    if (sub !== '2 things' || side !== 6) throw new Error(`the fold: ${sub}; the sidebar's counts add up to ${side}`);
  } },
  // A record that can't be read says nothing changed, with Try again.
  { name: 'Tidy Up: a record that can’t be read has Try again', screen: 'tidy', mock: { tidyUpFails: 1 }, run: async (page) => {
    await page.waitForSelector('#tidyError strong:text-is("Library\'s record couldn\'t be read")', { timeout: 5000 }); // Tidy Up is Library
    await page.click('#tidyError button:text-is("Try again")');
    await page.waitForSelector('#tidy .tidyneeds', { timeout: 5000 });
    if (await page.locator('#tidyError').count()) throw new Error('the error stayed');
  } },
  // What the screen says first: one main button, on the first thing to do, never on a step that throws things away.
  { name: 'Tidy Up: a library has one main button, and never on a step that throws things away', screen: 'tidy', run: async (page) => {
    if (await page.locator('#tidyNeeds button:text-is("Free it…")').count()) throw new Error('a chore is still on Overview');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidyswapbar button:text-is("Free it…")', { timeout: 5000 });
    const main = await page.$$eval('#tidy .tidybody button.primary', (b) => b.map((x) => x.textContent));
    if (main.length !== 1 || main[0] !== 'Add lyrics') throw new Error(`main buttons: ${JSON.stringify(main)}`);
  } },
  // A window as narrow as a phone: the ten sections (Overview, Requests, six libraries, then Games and Podcasts) are the sidebar's
  // strip of icons, one under another (the tabs were two rows of three before the menu).
  { name: 'Tidy Up: in a window as narrow as a phone, the ten sections sit in the sidebar strip', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await page.waitForSelector(tidyItem('Audiobooks'), { timeout: 5000 });
    const at = await page.$$eval('#tidyMenu .tidymenuitem', (b) => b.map((x) => { const r = x.getBoundingClientRect(); return [Math.round(r.left), Math.round(r.top), r.width > 0 && r.height > 0]; }));
    if (at.length !== 10 || at.some(([, , seen]) => !seen)) throw new Error(`the sections: ${JSON.stringify(at)}`);
    if (new Set(at.map(([l]) => l)).size !== 1 || at.some(([, t], i) => i && t <= at[i - 1][1])) throw new Error(`not one under another: ${JSON.stringify(at)}`);
    await page.click('#tidyNeeds .tidyfoldhead');
    // Needs you's count (or its one thing) reads beside its name on the folded line, not alone at the right or under it.
    const [h, c] = await page.$$eval('#tidyNeeds .tidyfoldhead strong, #tidyNeeds .tidyfoldsub', (e) => e.map((x) => x.getBoundingClientRect()));
    if (!h || !c || Math.abs(h.top - c.top) > 4 || c.left < h.right) throw new Error(`the name at ${JSON.stringify(h)}, its count at ${JSON.stringify(c)}`);
  } },
  // On a phone, one dropdown that opens as a list, not a grid of nine tabs (the owner, Dec 22).
  // Eight libraries one under another took a phone's whole screen before anything new showed: two across, a full name each.
  { name: 'The web page on a phone: what Library is shrinking breaks between its facts, never inside one', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 844 });
      await page.click('nav button[data-screen="tidy"]');
      await page.waitForSelector('#tidy .tidyshrinkline .tidyjobfact', { timeout: 5000 });
      // The film on the first line; its facts on the second, a space apart, with no dot to start it.
      const [film, ...facts] = await page.$$eval('#tidy .tidyshrinkline > :is(strong, .tidyjobfact)', (els) => els.map((e) => { const c = getComputedStyle(e); return { says: e.innerText.trim(), tops: [...new Set([...e.getClientRects()].map((r) => Math.round(r.top)))], left: e.getBoundingClientRect().left, padded: c.display !== 'inline' || c.paddingLeft !== '0px' }; }));
      if (facts.length !== 3 || facts.some((f) => f.tops.length !== 1 || f.tops[0] !== facts[0].tops[0] || f.padded) || facts[0].tops[0] <= film.tops[0]) throw new Error(`at ${width}: ${JSON.stringify([film, ...facts])}`);
      if (facts.map((f) => f.says).join(' ') !== '40% · about 30 min · 3 after it') throw new Error('it says ' + facts.map((f) => f.says).join(' '));
    }
  } },
  { name: 'The web page on a phone: a show’s facts break between them, never inside one', screen: 'tidy', phone: ['companion', 'can-change'], run: async (page) => {
    await tidyTab(page, 'TV');
    await page.locator('#tidy .tidytvtable .tidyopen').first().click({ timeout: 5000 });
    await page.waitForSelector('#tidyItem .tidyitemfacts span', { timeout: 5000 });
    for (const width of [390, 382, 320]) {
      await page.setViewportSize({ width, height: 844 });
      const facts = await page.$$eval('#tidyItem .tidyitemfacts span', (els) => els.map((e) => { const r = document.createRange(); r.selectNodeContents(e); return { says: e.textContent, lines: new Set([...r.getClientRects()].map((c) => Math.round(c.top))).size }; }));
      if (facts.length < 3 || facts.some((f) => f.lines !== 1)) throw new Error(`at ${width}: ${JSON.stringify(facts)}`);
    }
  } },
  { name: 'The web page on a phone: Library’s libraries are two across, in under half a screen', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidyLibraries .ovrows li', { timeout: 5000 });
    for (const [w, h] of [[320, 640], [390, 844]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForTimeout(150);
      const got = await page.$$eval('#tidyLibraries .ovrows > li', (l) => l.map((e) => { const r = e.getBoundingClientRect(), n = e.querySelector('strong'), a = e.querySelector('.tidyaway'); return { x: Math.round(r.x), h: r.height, cut: n.scrollWidth > n.clientWidth + 1 || (a && a.scrollWidth > a.clientWidth + 1), name: n.textContent, out: n.getBoundingClientRect().right > r.right + 1 }; }));
      if (new Set(got.map((g) => g.x)).size !== 2) throw new Error(`${w}px: not two across`);
      const bad = got.find((g) => g.cut || g.out || g.h < 44);
      if (bad) throw new Error(`${w}px: ${JSON.stringify(bad)}`);
      const tall = await page.$eval('#tidyLibraries .ovrows', (e) => e.getBoundingClientRect().height);
      if (tall > h / 2) throw new Error(`${w}px: ${Math.round(tall)}px of a ${h}px screen`);
    }
  } },
  { name: 'The web page on a phone: Library’s sections are one dropdown, stacked', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]');
    const btn = '#tidy .tidytabs .sidedropbtn';
    await page.waitForSelector(`${btn}:has-text("Overview")`, { state: 'visible', timeout: 5000 });
    if (await page.locator('#tidy .tidytabs .seg, #tidy .tidytabs [role=radio]').count()) throw new Error('the grid of tabs is still there');
    if (await page.locator('#tidy .tidytabs .finmenuitem').count()) throw new Error('the list is open before it is asked for');
    await page.click(btn);
    const rows = await page.$$eval('#tidy .tidytabs .finmenuitem', (bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return [b.dataset.key, Math.round(r.left), Math.round(r.top), Math.round(r.height)]; }));
    if (rows.map(([k]) => k).join() !== 'overview,requests,music,movies,tv,books,audiobooks,comics,games,podcasts') throw new Error('the sections: ' + JSON.stringify(rows));
    if (rows.some(([, l, t, h], i) => l !== rows[0][1] || h < 44 || (i && t <= rows[i - 1][2]))) throw new Error('not stacked, or too small to tap: ' + JSON.stringify(rows));
    if ((await page.textContent('#tidy .tidytabs [data-key="music"] .total')) !== '2') throw new Error('Music does not say what waits there');
    await page.click('#tidy .tidytabs [data-key="movies"]');
    await page.waitForSelector(`${btn}:has-text("Movies")`, { timeout: 3000 });
    await page.waitForSelector('#tidy .header h1:text-is("Movies")', { timeout: 3000 });
    if (await page.locator('#tidy .tidytabs .finmenuitem').count()) throw new Error('the list stayed open');
    // It keeps clear of what's under it, and what's shrinking reads whole, not squeezed by its buttons.
    const [bar, line] = await page.$$eval('#tidy .tidytabs, #tidy .tidyshrink', (es) => es.map((e) => e.getBoundingClientRect()));
    if (line.top - bar.bottom < 8) throw new Error(`the dropdown touches what's under it: ${line.top - bar.bottom}px`);
    const said = await page.$eval('#tidy .tidyshrink .grow', (e) => e.getBoundingClientRect().width);
    if (said < 240) throw new Error(`what's shrinking has ${said}px`);
  } },
  { name: 'Library on the smallest phone: Find anything spans its card', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 320, height: 568 });
    await page.click('nav button[data-screen="tidy"]');
    const find = page.locator('#tidy input[aria-label="Find in every library"]');
    await find.waitFor({ timeout: 5000 });
    const m = await find.evaluate((i) => ({ box: i.parentElement.getBoundingClientRect().width, row: i.parentElement.parentElement.getBoundingClientRect().width }));
    if (m.box < m.row - 2) throw new Error(JSON.stringify(m));
  } },
  // An album's Close and Open were under its songs, below the edge, on a phone turned on its side.
  { name: 'The web page on a phone turned on its side: an album’s Close and Open are in sight', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 });
    await tidyTab(page, 'Music');
    await page.locator('#tidy .tidytable .tidytr:has-text("OK Computer") [role=cell]').first().click({ timeout: 8000 });
    await page.waitForSelector('#tidyItem .tidyitemfiles li', { timeout: 5000 });
    for (const [width, height] of [[390, 844], [844, 390], [594, 368], [320, 568]]) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(300);
      const m = await page.evaluate(() => { const sheet = document.getElementById('tidyItem').getBoundingClientRect(); return [...document.querySelectorAll('#tidyItem .actions button')].map((b) => { const r = b.getBoundingClientRect(); return { says: b.textContent, in: r.top >= 0 && r.bottom <= Math.min(innerHeight, sheet.bottom) }; }); });
      if (m.length < 2 || m.some((b) => !b.in)) throw new Error(`${width}×${height}: ${JSON.stringify(m)}`);
    }
    await page.evaluate(() => { document.getElementById('tidyItem').scrollTop = 1e6; });
    const over = await page.evaluate(() => { const l = document.querySelector('#tidyItem .tidyitemfiles').getBoundingClientRect(), f = document.querySelector('#tidyItem .actions').getBoundingClientRect(); return Math.round(l.bottom - f.top); });
    if (over > 0) throw new Error(`scrolled to the end, the buttons cover ${over}px of the songs`);
  } },
  // A row opens its item's page, as any list on a phone does: its cover, what it is, its files, the app that plays it.
  { name: 'The web page on a phone: a film opens with its cover, and Library shows covers there too', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidy .tidytabs .sidedropbtn', { state: 'visible', timeout: 5000 });
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidy .tidytable img.tidythumb', { timeout: 5000 });
    // One with no cover says what it is, not a blank square.
    await page.waitForSelector('#tidy .tidytable .tidythumb.none svg path', { timeout: 5000 });
    if (await page.locator('#tidy .tidytable .tidythumb.none:not(:has(svg))').count()) throw new Error('a blank square where a cover is missing');
    // The page's buttons stay beside its title.
    const [h, f] = await page.$$eval('#tidy .header h1, #tidy .header .tidyfoldersbtn', (es) => es.map((e) => e.getBoundingClientRect().top));
    if (Math.abs(h - f) > 20) throw new Error(`Folders fell under the title: ${f - h}px`);
    const calls = await page.evaluate(() => window.__MOCK.tidyCoverCalls);
    if (calls.length > 3 || calls.some(([k, ids]) => k !== 'movies' || ids.length > 40)) throw new Error('covers asked for one by one: ' + calls.length);
    // The whole row answers, not only its name.
    await page.click('#tidy .tidytable .tidytr:has-text("Heat") [role=cell]:last-child');
    await page.waitForSelector('#tidyItem:not([hidden]) h2:text-is("Heat")', { timeout: 5000 });
    await page.waitForSelector('#tidyItem .tidyitemhead img', { timeout: 5000 });
    await page.waitForSelector('#tidyItem .tidyitemfacts:has-text("MKV")', { timeout: 3000 });
    if (await page.locator('#tidyItem button:has-text("Show in")').count()) throw new Error("a phone can't show the Mac's Finder");
    if (await page.locator('#tidyItem button:has-text("Delete"), #tidyItem button:has-text("Trash")').count()) throw new Error('a phone may not take a file away');
    const wide = await page.evaluate(() => { const r = document.querySelector('#tidyItem').getBoundingClientRect(); return r.left < 0 || r.right > innerWidth; });
    if (wide) throw new Error('its page is wider than the phone');
    await page.click('#tidyItem button:text-is("Close")');
    await page.waitForSelector('#tidyItem', { state: 'hidden', timeout: 3000 });
    // An album's name has the row, its artist under it, not a sliver of each.
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidymusictable .tidyopen', { timeout: 5000 });
    const row = await page.$eval('#tidy .tidymusictable .tidytr.opens', (r) => ({ cells: [...r.children].filter((c) => c.checkVisibility()).length, name: r.querySelector('.t').getBoundingClientRect().width, by: r.querySelector('.t').dataset.by, under: getComputedStyle(r.querySelector('.t'), '::after').display }));
    if (row.cells !== 3 || row.name < 180 || !row.by || row.under !== 'block') throw new Error('an album on a phone: ' + JSON.stringify(row));
  } },
  { name: 'Library: a book in Calibre-Web has Send to Kindle on its page, which opens that book there; one that is not has none', screen: 'tidy', mock: { tidy, tidyItem: {
    in: { id: 'x', title: 'Dune', added: 0, folder: '/x', files: [{ name: 'Dune.epub', size: 2e6 }], size: 2e6, format: 'EPUB', cover: false, calibre: 7 },
  } }, run: async (page) => {
    await tidyTab(page, 'Books');
    const row = page.locator('#tidy .tidytr .tidyopen').first();
    await row.waitFor({ timeout: 5000 });
    await page.evaluate(() => { const d = window.__MOCK.tidyItem.in; window.__MOCK.tidyItem = new Proxy({}, { get: () => d }); window.__opened = []; const app = window.go.main.App, was = app.Open; app.Open = (u) => { window.__opened.push(u); return was ? was(u) : Promise.resolve(); }; });
    await row.click();
    await page.click('#tidyItem button:text-is("Send to Kindle")', { timeout: 5000 });
    const opened = await page.evaluate(() => window.__opened);
    if (opened.length !== 1 || !/[^/]\/book\/7$/.test(opened[0])) throw new Error('opened ' + opened);
    await assertCleanLayout(page);
    await page.click('#tidyItem button:text-is("Close")');
    await page.evaluate(() => { window.__MOCK.tidyItem = null; });
    await row.click();
    await page.waitForSelector('#tidyItem .tidyitemfacts', { timeout: 5000 });
    if (await page.locator('#tidyItem button:text-is("Send to Kindle")').count()) throw new Error('a book Calibre-Web does not have offers to be sent');
  } },
  // The owner's picture, Dec 24: a film played from TorBox listed two cut-off file names, "68 KB" and "269 bytes".
  { name: 'Library: a streamed film says its picture and sound, not its file names', screen: 'tidy', mock: { tidy, tidyItem: {
    'Heat (1995)': { id: 'Heat (1995)', title: 'Heat', added: 0, folder: '/x', files: [{ name: 'Heat.1995.UHD.BluRay.2160p.TrueHD.Atmos.7.1.DV.HEVC.REMUX-GRP.strm', size: 0, stream: true }, { name: 'Heat.1995.UHD.BluRay.2160p.srt', size: 68e3 }], size: 68e3, cover: false },
  } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    const row = page.locator('#tidy .tidytr .tidyopen').first();
    await row.waitFor({ timeout: 5000 });
    // Whatever film is first in the preview, opened as this one.
    await page.evaluate(() => { const m = window.__MOCK.tidyItem, d = m['Heat (1995)']; window.__MOCK.tidyItem = new Proxy(m, { get: (_, id) => d }); });
    await row.click();
    await page.waitForSelector('#tidyItem .tidyitemfacts', { timeout: 5000 });
    const said = await page.textContent('#tidyItem .tidyitemfacts');
    if (said !== '4K · Blu-ray remux · Dolby Vision · TrueHD Atmos · Streamed') throw new Error('it says: ' + said);
    if (/strm|GRP|68/.test(await page.textContent('#tidyItem'))) throw new Error('a file name or its size shows');
    if (await page.$('#tidyItem .tidyitemfiles')) throw new Error('its files are listed');
    await assertCleanLayout(page);
  } },
  { name: 'Library: a film’s page says its picture and length, a show’s which episodes are missing', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.locator('#tidy .tidyfilmtable .tidyopen').first().click({ timeout: 5000 });
    await page.waitForSelector('#tidyItem .tidyitemfacts:has-text("4K · 2 h 50 min · Crime · MKV")', { timeout: 5000 });
    if (await page.locator('#tidyItem .warn, #tidyItem .tidyitemgaps').count()) throw new Error('a warning on a film with nothing wrong');
    await page.keyboard.press('Escape');
    await page.evaluate(() => { window.__MOCK.tidyItem = { 'Dune: Part Two (2024)': { id: 'x', title: 'Dune: Part Two', added: 0, folder: '/x', files: [{ name: 'Dune.mkv', size: 1 }], size: 1, format: 'MKV', unreadable: true } }; });
    await page.locator('#tidy .tidyfilmtable .tidyopen:text-is("Dune: Part Two")').click();
    await page.waitForSelector('#tidyItem p.warn:text-is("This video won’t open")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await tidyTab(page, 'TV');
    await page.locator('#tidy .tidytvtable .tidyopen').first().click({ timeout: 5000 });
    // Its seasons, one open at a time, each episode by its number and name, the missing ones in their places: no file names,
    // and no size for a stream (the owner's picture, Dec 23: "Pantheon.S01E06.PROPER.1080p…, 211 bytes").
    await page.waitForSelector('#tidyItem .tidyseasons details', { timeout: 5000 });
    const heads = await page.$$eval('#tidyItem .tidyseasons summary', (l) => l.map((e) => [...e.children].map((c) => c.textContent).join(': ')));
    if (heads.join() !== 'Season 1: 4 missing,Season 2: 6 episodes,Specials: 1 missing') throw new Error('seasons: ' + heads.join());
    const open = () => page.$$eval('#tidyItem .tidyseasons details[open] li', (l) => l.map((e) => [...e.children].map((c) => c.textContent).join(' ')));
    if ((await open()).length) throw new Error('a show of many seasons opens with one unfolded');
    await page.click('#tidyItem .tidyseasons summary:has-text("Season 1")');
    const first = await open();
    if (first[0] !== '1 Pilot 1.4 GB' || first[2] !== '3 Episode 3 1.4 GB' || first[6] !== '7 Episode 7 Missing' || first.length !== 10) throw new Error('season 1: ' + first.join(' | '));
    if (process.env.SMOKE_SHOTS) { await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/show.png` }); }
    await page.click('#tidyItem .tidyseasons summary:has-text("Season 2")');
    const second = await open();
    if (second.length !== 6 || second[1] !== '2 The Long Way Round Stream') throw new Error('season 2: ' + second.join(' | '));
    if (await page.$('#tidyItem .tidyitemgaps, #tidyItem .tidyitemfiles')) throw new Error('the files, or what is missing, are listed again');
    if (/bytes|\.mkv|h264|S0\dE/.test(await page.innerText('#tidyItem'))) throw new Error('a file name shows');
    await page.waitForSelector('#tidyItem .tidyitemfacts:has-text("12 episodes")', { timeout: 3000 });
  } },
  { name: 'Library: an album opens with its tracks and Navidrome; one that is gone says so', screen: 'tidy', mock: { status: { ...status, apps: [...status.apps.filter((a) => a.id !== 'navidrome'), { id: 'navidrome', name: 'Navidrome', category: 'Media', state: 'running', url: 'http://localhost:4533' }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    // From the keyboard: the name is a button.
    await page.locator('#tidy .tidymusictable .tidyopen').first().press('Enter');
    await page.waitForSelector('#tidyItem:not([hidden]) .tidyitemfiles li', { timeout: 5000 });
    if (await page.locator('#tidyItem .tidyitemfiles li').count() !== 8) throw new Error('not the first eight tracks');
    // A song is its number and name, never its file's name (that's on hover).
    const song = await page.locator('#tidyItem .tidyitemfiles li').first().evaluate((l) => [...l.children].map((c) => c.textContent).join('|') + '|' + l.querySelector('.name').title);
    if (song !== '1|Track 1|31 MB|01 Track 1.flac') throw new Error(`the first song: ${song}`);
    if (/\.flac/.test(await page.textContent('#tidyItem .tidyitemfiles'))) throw new Error('a file name is on the page');
    await page.click('#tidyItem button:text-is("Show all 11")');
    if (await page.locator('#tidyItem .tidyitemfiles li').count() !== 11) throw new Error('not all its tracks');
    await page.waitForSelector('#tidyItem .actions button.primary:text-is("Open Navidrome")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#tidyItem', { state: 'hidden', timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.tidyItemError = "that isn't there any more"; });
    await page.locator('#tidy .tidymusictable .tidyopen').nth(1).click();
    await page.waitForSelector('#tidyItem [role=alert]:has-text("there any more")', { timeout: 5000 });
  } },
  // VoiceOver: a running job is read when its step changes and when it ends, not on every file; a line's dot has words.
  { name: 'Tidy Up: VoiceOver hears each step and the end, not every tick', screen: 'tidy', mock: { tidyFails: { 'movies collect': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies collect': [{ type: 'step', n: 1, total: 2, text: 'Asking Tdarr what it finished' }, { type: 'progress', label: 'Films', done: 1, total: 4 }, { type: 'fail', text: 'Tdarr isn\'t answering' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidy .tidyshrink button:text-is("Apply smaller files")');
    await page.waitForSelector('#tidyJob h2:has-text("didn\'t finish")', { timeout: 5000 });
    const live = await page.$$eval('#tidyJob [role=status], #tidyJob [aria-live], #tidyJob[role]', (e) => e.map((x) => `${x.className}: ${x.textContent}`));
    if (live.length !== 1 || !/^sr: Collecting Tdarr's work: didn't finish/.test(live[0])) throw new Error(`what is read out: ${JSON.stringify(live)}`);
    // No log of dotted lines to open any more (the owner, Dec 21): the cause is said once, in words.
    if (await page.locator('#tidyJob .tidylines, #tidyJob details').count()) throw new Error('the log of lines is still on the card');
    await page.waitForSelector('#tidyJob .jobcause:has-text("Tdarr isn\'t answering")', { timeout: 3000 });
  } },
  // Take 2: the thing to do next leads Needs your OK, above a step that throws things away;
  // the libraries sit on a shelf, each with what it holds, how far along it is (only what the record can say), and
  // what it waits on; a tile opens its tab, which opens on that library.
  { name: 'Tidy Up: Overview leads with what holds things up, Music with its next step, and each library’s row opens it', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    // What's blocked leads, then what can be tidier: its first, never one that throws things away, has the main button.
    const order = await page.$$eval('#tidy .tidyneeds li', (ls) => ls.map((l) => l.querySelector('h3, strong')?.textContent.trim()));
    if (JSON.stringify(order) !== JSON.stringify(['Audiobooks: folder not found'])) throw new Error(`Needs you starts with ${JSON.stringify(order)}`);
    // Each library: its name alone, every row alike; one away says why.
    const rows = await page.$$eval('#tidy .tidylibs .ovrow', (b) => b.map((x) => x.textContent.replace(/\s+/g, ' ').trim()));
    const want = ['Music', 'Movies', 'TV', 'Books', 'AudiobooksFolder missing', 'ComicsNot set up', 'Games', 'Podcasts']; // the Hobbies drive is plugged in (its check is ok): the folder is what's gone (Library audit L3); comics, never used, is not set up
    if (JSON.stringify(rows) !== JSON.stringify(want)) throw new Error(`the libraries: ${JSON.stringify(rows)}`);
    // No counts, no sizes, no swap words, no to-do pills on the rows.
    if (await page.locator('#tidy .tidylibs .ovname .muted').count() || rows.some((r) => /\d/.test(r))) throw new Error('a figure on a library row');
    if (await page.locator('#tidy .tidylibs .pill').count()) throw new Error('a pill on a library row');
    await page.click('#tidy .tidylibs .ovrow:has(strong:text-is("Movies"))');
    await page.waitForSelector(tidyItem('Movies') + '.on', { timeout: 3000 });
    await page.waitForSelector('#tidy .header h1:text-is("Movies")', { timeout: 3000 });
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li:has-text("2,402 songs could get lyrics") button.primary', { timeout: 5000 }).catch(() => { throw new Error('lyrics lost the main button'); });
  } },
  // A new Mac with the media drive unplugged and no Python, ffmpeg, or Calibre had nine rows under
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
    const rows = (page) => page.$$eval('.tidyneeds li:not(.tidygroup)', (li) => li.map((r) => r.querySelector('.title, strong')?.textContent.trim() || r.textContent.trim().slice(0, 60)));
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
  // The lyrics option was hard to find. Never checked: Overview offers the check (it was on the Music tab
  // only). Checked, with nothing to tidy or add: the Music tab still has a Lyrics row, what the check found, and Check
  // again (before, no lyrics option was left anywhere).
  ...(() => {
    const withLyrics = (result) => ({ ...tidy, libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
      : { ...l, last: Object.fromEntries(Object.entries(l.last).filter(([k]) => k !== 'lyrics').concat(result ? [['lyrics', tidyRun('lyrics', 5, result)]] : [])) })) });
    return [
      { name: 'Lyrics never checked: Music offers the check', screen: 'tidy', mock: { tidy: withLyrics(null) }, run: async (page) => {
        await tidyTab(page, 'Music');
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
        await page.click(`${row} .tidyhint`);
        const tip = page.locator(`${row} .tidyhint [role=tooltip]`);
        await tip.waitFor({ state: 'visible', timeout: 3000 });
        if ((await tip.textContent()) !== '13,700 songs time-synced · 228 plain · none with two languages on one line') throw new Error('ⓘ says ' + (await tip.textContent()));
      } },
    ];
  })(),
  // No line across Library's top (the owner, Dec 10): Home's count says it, amber for a stopped app, red for an unwell one.
  { name: "Home's count from Library: no line, amber for a stopped app, red for an unwell one", screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 5000 });
    let c = await homeCount(page);
    if (c.line || c.openHome) throw new Error('the health line shows on Library');
    if (c.tone !== 'warn' || c.title !== 'Mealie: Stopped') throw new Error(JSON.stringify(c));
    await page.evaluate(() => window.__emit('status:changed', { status: { ...window.__MOCK.status, apps: window.__MOCK.status.apps.map((a) => (a.id === 'vikunja' ? { ...a, health: 'unhealthy' } : a)) } }));
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '2', null, { timeout: 5000 });
    c = await homeCount(page);
    if (c.tone !== 'bad' || !/^Mealie: Stopped$/m.test(c.title) || !/^Vikunja: /m.test(c.title)) throw new Error(JSON.stringify(c));
  } },
  // The owner, Dec 10: Library on the web page, on an iPhone, an iPad and a laptop's browser, as the mirror shows it:
  // what removes media and every Undo say Only on the Mac in their place (companion.OnlyOnHostJobs), the host window's own
  // (Choose files…) isn't there, and the rest runs from the browser.
  ...[[390, 844], [768, 1024], [1180, 820]].map(([w, h]) => ({ name: `The web page at ${w}: Library, with what only the Mac does marked`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.click('nav button[data-screen="tidy"]', { timeout: 8000 });
    await page.waitForSelector('#tidy.active .tidyneeds li', { timeout: 5000 });
    const shown = await page.$$eval('#tidy button', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    if (await page.locator('#tidyNeeds li:has-text("Free the old music library")').count()) throw new Error('a chore is still on Overview');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    // The clean-up's next step is the Mac's: said where its button would be.
    await page.waitForSelector('#tidy .tidyswapbar .hostonly', { timeout: 3000 });
    if (await page.locator('#tidy button:has-text("Free it")').count()) throw new Error('Free it… is offered on the web page');
    // The rest said once, over them all: the heading right before their rows, and no button.
    const under = (what) => page.evaluate((t) => { let e = [...document.querySelectorAll('#tidy .tidyneeds li')].find((l) => l.textContent.includes(t)); while (e && !e.matches('.tidygroup')) e = e.previousElementSibling; return e?.textContent.trim(); }, what);
    if (await under('songs could get lyrics') !== 'Only on the Mac') throw new Error("Add lyrics isn't under Only on the Mac");
    // A title's ⓘ stays on the line of its last word, however narrow the row.
    const alone = await page.$$eval('#tidy .tidyneeds strong .tidyhint', (hs) => hs.filter((h) => h.checkVisibility()).filter((h) => {
      const t = h.previousSibling, r = document.createRange();
      if (!t || t.nodeType !== 3 || !t.textContent.length) return false;
      r.setStart(t, t.textContent.length - 1); r.setEnd(t, t.textContent.length);
      const last = r.getBoundingClientRect(), i = h.getClientRects()[h.getClientRects().length - 1];
      return Math.abs((last.top + last.bottom) / 2 - (i.top + i.bottom) / 2) > 8;
    }).map((h) => h.closest('strong').textContent));
    if (alone.length) throw new Error('an ⓘ on a line of its own: ' + alone.join(', '));
    const more = () => page.$$eval('#tidy button', (bs) => bs.filter((b) => b.checkVisibility()).map((b) => b.textContent.trim()));
    shown.push(...await more());
    for (const gone of ['Choose files…', 'Undo']) if (shown.includes(gone)) throw new Error(`${gone} is on the web page`);
    // What changes many files at once is the Mac's too: said over it, with no button for it anywhere.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    shown.push(...await more());
    const shrink = page.locator('#tidy .tidyneeds li:has-text("Shrink 42 films")');
    if (await under('Shrink 42 films') !== 'Only on the Mac' || await shrink.locator('button:not(.tidyhint, .helptip)').count()) throw new Error("Shrink 42 films isn't under Only on the Mac, with no button");
    for (const gone of ['Shrink', 'Tidy up now']) if (shown.includes(gone)) throw new Error(`${gone} is on the web page`);
    if (await page.evaluate(() => window.__MOCK.refused.length)) throw new Error('refused: ' + await page.evaluate(() => window.__MOCK.refused.join(', ')));
  } })),
  // A wall screen and a device that only looks: no Library (a job changes the computer's drives).
  ...[[['companion'], 'a device that only looks'], [['companion', 'can-change', 'kiosk'], 'a wall screen']].map(([phone, who]) => ({ name: `The web page on ${who}: no Library`, screen: 'status', phone, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#statusApps, #status.active', { timeout: 8000 });
    if (await page.isVisible('nav button[data-screen="tidy"]')) throw new Error(`Library is in the sidebar on ${who}`);
  } })),
  // The drive says about when it fills: a day (in yellow) while it's a month off, else its month; what grew is a click away.
  ...[['on the Mac', {}], ['on a phone', { screen: 'status', phone: ['companion', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Library: the drive says when it fills and what grew ${where}`, screen: 'tidy', ...o, mock: { tidy: { ...tidy, drive: { ...tidy.drive, fullOn: new Date(Date.now() + 20 * 864e5).toISOString().slice(0, 10), grew: 'TV +212 GB, Movies +88 GB, Music +3.1 GB' } } }, run: async (page) => {
      if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]', { timeout: 8000 }); }
      const full = '#tidyDrive button.tidyfull';
      await page.waitForSelector(full, { state: 'visible', timeout: 5000 });
      if (!/^Full around [A-Z][a-z]{2} \d+$/.test(await page.textContent(full)) || !(await page.$(full + '.warn'))) throw new Error('three weeks off: ' + (await page.textContent(full)));
      if (await page.$('.tidygrew')) throw new Error('what grew shows before it is asked for');
      await page.click(full);
      if ((await page.textContent('#tidyDrive .tidygrew', { timeout: 3000 })) !== 'This week: TV +212 GB, Movies +88 GB, Music +3.1 GB') throw new Error('what grew: ' + (await page.textContent('#tidyDrive .tidygrew')));
      await page.locator('#tidyDrive').scrollIntoViewIfNeeded();
      const [is, plain] = await page.$eval(full, (b) => [getComputedStyle(b).color, getComputedStyle(b.parentElement).color]);
      if (is === plain) throw new Error('the warning loses its colour under the pointer');
      const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (over > 0) throw new Error(`the page scrolls sideways by ${over}`);
    } })),
  { name: 'Library: a drive months from full says the month, with no warning', screen: 'tidy', mock: { tidy: { ...tidy, drive: { ...tidy.drive, fullOn: new Date(Date.now() + 120 * 864e5).toISOString().slice(0, 10) } } }, run: async (page) => {
    await page.waitForSelector('#tidyDrive span.tidyfull', { timeout: 5000 });
    if (!/^Full around [A-Z][a-z]+$/.test(await page.textContent('#tidyDrive .tidyfull')) || await page.$('#tidyDrive .tidyfull.warn, #tidyDrive button.tidyfull')) throw new Error('said ' + (await page.textContent('#tidyDrive .tidyfull')));
  } },
  // Overview as Home's: the libraries, then the drive as one bar split by library with each size, then the folded lines.
  // No figures across the top (the owner, Dec 20: not the three boxes).
  { name: 'Library: Overview is the libraries, the shelves and the drive, with nothing done or to do under them', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyDrive .storagebar', { timeout: 5000 });
    const order = await page.$$eval('#tidy .tidyfront > *', (es) => es.map((e) => e.id));
    if (JSON.stringify(order) !== JSON.stringify(['tidyLibraries', 'tidyNew', 'tidyTonight', 'tidyDrive'])) throw new Error('the order: ' + JSON.stringify(order));
    for (const id of ['tidyToday', 'tidyUndo', 'tidyDone', 'tidyWaits']) if (await page.locator('#' + id).count()) throw new Error(id + ' still hangs around on Overview');
    const head = (await page.textContent('#tidyDrive .tidydrivehead')).replace(/\s+/g, ' ').trim();
    if (head !== 'Hobbies2.8 TB of 4.0 TB used') throw new Error('the drive says ' + head);
    const legend = await page.$$eval('#tidyDrive .dlegend li', (ls) => ls.map((l) => l.textContent));
    if (JSON.stringify(legend) !== JSON.stringify(['Music520 GB', 'Movies1.4 TB', 'TV820 GB', 'Books12 GB', 'Games4.2 GB', 'Podcasts40 GB'])) throw new Error('the legend: ' + JSON.stringify(legend));
    const parts = await page.$$eval('#tidyDrive .storagebar > span:not(.free)', (ss) => ss.length);
    const hues = await page.$$eval('#tidyDrive .storagebar > span:not(.free)', (ss) => ss.map((s) => getComputedStyle(s).backgroundColor));
    if (new Set(hues).size !== hues.length) throw new Error('two of the bar\'s parts share a colour: ' + hues.join(', '));
    if (parts !== legend.length) throw new Error(`${parts} parts for ${legend.length} names`);
    if (await page.locator('#tidy .tidykpis, #tidy .tidykpi, #tidy .ovcard').count()) throw new Error('figures across the top');
    await tidyTab(page, 'Music');
    if (await page.locator('#tidyLibraries, #tidyDrive').count()) throw new Error("Overview's libraries or drive show on Music");
  } },
  // New: covers of what came lately, whole and in one row, each opening its page; nothing new, no row.
  ...[['on the Mac', {}], ['on a phone', { phone: ['companion', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Library: the front page shows what is new ${where}`, screen: small ? 'status' : 'tidy', ...o, run: async (page) => {
      if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]', { timeout: 8000 }); }
      await page.waitForSelector('#tidyNew li img', { state: 'visible', timeout: 5000 });
      const seen = await page.$eval('#tidyNew ul', (ul) => ({ slides: ul.scrollWidth > ul.clientWidth, tops: new Set([...ul.children].map((l) => Math.round(l.getBoundingClientRect().top))).size, hs: new Set([...ul.children].map((l) => Math.round(l.querySelector('img').getBoundingClientRect().height))).size, n: ul.children.length }));
      if (seen.n !== 12 || seen.tops !== 1 || seen.hs !== 1 || !seen.slides) throw new Error('not one row of covers, one height: ' + JSON.stringify(seen));
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (wide > 0) throw new Error(`the page scrolls sideways by ${wide}`);
      await page.click('#tidyNew button:has-text("Dune: Part Two")');
      await page.waitForSelector('#tidyItem:not([hidden]) h2:text-is("Dune: Part Two")', { timeout: 5000 });
    } })),
  { name: 'Library: with nothing new, the front page has no New row', screen: 'tidy', mock: { tidyNew: [] }, run: async (page) => {
    await page.waitForSelector('#tidyDrive .storagebar', { timeout: 5000 });
    await page.waitForTimeout(150);
    if (await page.locator('#tidyNew').count()) throw new Error('an empty New row');
  } },
  // On an iPad upright: the buttons beside the page's name, not under it, and Tonight's three in one row, each word whole.
  { name: 'Library: Overview on an iPad upright, its buttons by the name and Tonight in one row', screen: 'tidy', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 834, height: 1194 });
    await page.waitForSelector('#tidyTonight li strong', { timeout: 5000 });
    const at = await page.evaluate(() => {
      const box = (q) => document.querySelector(q).getBoundingClientRect(), h = box('#tidy h1'), t = box('#tidy .tidytools');
      return { under: t.top >= h.bottom, rows: new Set([...document.querySelectorAll('#tidyTonight li')].map((l) => Math.round(l.getBoundingClientRect().top))).size,
        cut: [...document.querySelectorAll('#tidyTonight li strong')].filter((x) => x.scrollWidth > x.clientWidth + 1).map((x) => x.textContent) };
    });
    if (at.under || at.rows !== 1 || at.cut.length) throw new Error(JSON.stringify(at));
    await assertCleanLayout(page);
  } },
  // Tonight: three nobody has watched, by length and mood; the pick is kept on this device; others are other ones.
  ...[['on the Mac', {}], ['on a phone', { phone: ['companion', 'can-change'], small: true }]].map(([where, { small, ...o }]) => ({
    name: `Library: Tonight picks something unwatched by length and mood ${where}`, screen: small ? 'status' : 'tidy', ...o, run: async (page) => {
      const there = async () => { if (small) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]', { timeout: 8000 }); } await page.waitForSelector('#tidyTonight li img', { state: 'visible', timeout: 5000 }); };
      await there();
      const names = () => page.$$eval('#tidyTonight li strong', (es) => es.map((e) => e.textContent).join());
      if ((await names()) !== 'Paddington 2,Clue,The Bear') throw new Error('first: ' + (await names()));
      const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (over > 0) throw new Error(`the page scrolls sideways by ${over}`);
      await page.click('#tidyTonight button:text-is("Show others")');
      await page.waitForSelector('#tidyTonight li strong:text-is("Prisoners")', { timeout: 5000 });
      if (/Clue/.test(await names())) throw new Error('one shown before again: ' + (await names()));
      await page.selectOption('#tidyTonight select[aria-label="How long"]', '45');
      await page.waitForSelector('#tidyTonight li:only-child strong:text-is("The Bear")', { timeout: 5000 });
      await page.selectOption('#tidyTonight select[aria-label="Mood"]', 'Tense');
      await page.waitForSelector('#tidyTonight p:text-is("Nothing unwatched fits")', { timeout: 5000 });
      if (await page.locator('#tidyTonight button:text-is("Show others")').count()) throw new Error('offers others with none');
      await page.selectOption('#tidyTonight select[aria-label="Mood"]', '');
      await page.waitForSelector('#tidyTonight li strong:text-is("The Bear")', { timeout: 5000 });
      if (JSON.parse(await page.evaluate(() => localStorage.getItem('homelab.library.tonight'))).minutes !== 45) throw new Error('the length picked was not kept');
      await page.click('#tidyTonight li button');
      await page.waitForSelector('#tidyItem:not([hidden]) h2:text-is("The Bear")', { timeout: 5000 });
    } })),
  // Keep or let go: marks only, one at a time, by a swipe or a press; the Trash is the host's, from Needs you.
  ...[[1280, 800], [1024, 720], null].map((size) => ({ name: `Library: Keep or let go${size ? ` at ${size[0]}` : ', on a phone'}`, screen: size ? 'tidy' : 'status', ...(!size && { phone: ['companion', 'can-change'] }), mock: { tidyLetGo: unwatched }, run: async (page) => {
    if (size) await page.setViewportSize({ width: size[0], height: size[1] }); else { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]'); }
    const shot = async (what) => { if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/letgo-${what}-${size ? size[0] : 'phone'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` }); };
    await page.waitForSelector('#tidyLetGoCard p:has-text("3 unwatched")', { timeout: 5000 });
    await page.locator('#tidyLetGoCard').scrollIntoViewIfNeeded();
    await assertCleanLayout(page);
    await shot('card');
    await page.click('#tidyLetGoCard button');
    const now = (t) => page.waitForSelector(`#tidyLetGo .tidyletgowhat strong:text-is("${t}")`, { timeout: 5000 });
    await now('Waterworld');
    await assertCleanLayout(page);
    // On a phone on its side and in a low window, the cover took the room and its buttons were below the edge.
    const was = page.viewportSize();
    for (const [width, height] of size ? [[860, 560]] : [[844, 390], [594, 368], [320, 568]]) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(200);
      const out = await page.evaluate(() => { const s = document.getElementById('tidyLetGo').getBoundingClientRect(); return [...document.querySelectorAll('#tidyLetGo button')].filter((b) => { const r = b.getBoundingClientRect(); return r.top < 0 || r.bottom > Math.min(innerHeight, s.bottom); }).map((b) => b.textContent); });
      if (out.length) throw new Error(`${width}×${height}: below the edge: ${out.join(', ')}`);
      await shot(`${width}x${height}`);
    }
    await page.setViewportSize(was);
    // A little push springs back; a long one to the left lets it go.
    const swipe = async (by) => { const b = await page.locator('#tidyLetGo .tidyletgocard').boundingBox(); await page.mouse.move(b.x + 90, b.y + 90); await page.mouse.down(); await page.mouse.move(b.x + 90 + by, b.y + 95, { steps: 6 }); if (Math.abs(by) > 100) { await page.waitForSelector(`#tidyLetGo .tidyletgosay:text-is("${by < 0 ? 'Let go' : 'Keep'}")`, { timeout: 5000 }); await shot('swipe'); } await page.mouse.up(); };
    await swipe(-30);
    await now('Waterworld');
    if (await page.evaluate(() => window.__MOCK.tidyDecided?.length)) throw new Error('a small push was an answer');
    await swipe(-120);
    await now('The Alienist');
    await page.waitForSelector('#tidyLetGo [role=status]:text-is("2 left · 1 to let go · 48 GB")', { timeout: 5000 });
    await page.click('#tidyLetGo button:text-is("Keep")');
    await now('Clue');
    await page.click('#tidyLetGo button:text-is("Undo last")');
    await now('The Alienist');
    await page.click('#tidyLetGo button:text-is("Let go")');
    await now('Clue');
    await page.click('#tidyLetGo button:text-is("Keep")');
    await page.waitForSelector('#tidyLetGo p:text-is("All gone through")', { timeout: 5000 });
    await shot('end');
    const said = await page.evaluate(() => window.__MOCK.tidyDecided.map((d) => d.join('/')).join());
    if (said !== 'movies/Waterworld/go,tv/The Alienist/keep,tv/The Alienist/,tv/The Alienist/go,movies/Clue/keep') throw new Error('marks: ' + said);
    await page.click('#tidyLetGo button:text-is("Done")');
    await page.waitForSelector('#tidyLetGo', { state: 'detached', timeout: 5000 });
    await page.waitForSelector('#tidyLetGoCard', { state: 'detached', timeout: 5000 });
    if (await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) throw new Error('going through them ran a job');
  } })),
  ...[false, true].map((phone) => ({ name: `Library: what was let go goes in the Trash ${phone ? 'only at the Mac, says the phone' : 'after a yes'}`, screen: phone ? 'status' : 'tidy', ...(phone && { phone: ['companion', 'can-change'] }), mock: { folded: false, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, going: [{ kind: 'movies', id: 'Waterworld (1995)', title: 'Waterworld', size: 48e9 }, { kind: 'movies', id: 'Clue (1985)', title: 'Clue', size: 2e9 }] } : l)) } }, run: async (page) => {
    if (phone) { await page.setViewportSize({ width: 390, height: 844 }); await page.click('nav button[data-screen="tidy"]'); }
    await tidyTab(page, 'Movies');
    const row = '#tidyTodo li:has-text("2 films to let go")';
    await page.waitForSelector(row, { timeout: 5000 });
    if (process.env.SMOKE_SHOTS) await page.locator('#tidyTodo').screenshot({ path: `${process.env.SMOKE_SHOTS}/letgo-needs-${phone ? 'phone' : 'mac'}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    if (phone) { if (await page.locator(`${row} button:text-is("Let go…"):enabled`).count()) throw new Error('a phone can put films in the Trash'); return; }
    await page.click(`${row} button:text-is("Let go…")`);
    await page.waitForSelector('#tidySheet h2:text-is("Put 2 films in the Trash?")', { timeout: 5000 });
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/letgo-ask-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.click('#tidySheet button:text-is("Put them in the Trash")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['movies', 'letgo', ['Waterworld (1995)', 'Clue (1985)'], true])) throw new Error(JSON.stringify(runs));
  } })),
  { name: 'Library: with nothing unwatched, or no Jellyfin, there is no Tonight', screen: 'tidy', mock: { tidyTonight: { picks: [], moods: [] } }, run: async (page) => {
    await page.waitForSelector('#tidyDrive .storagebar', { timeout: 5000 });
    await page.waitForTimeout(150);
    if (await page.locator('#tidyTonight').count()) throw new Error('an empty Tonight');
  } },
  // One search over every library: a find opens its own page, Show all opens that library on the same words, and cleared,
  // the libraries are back.
  { name: 'Library: the front page finds a title in every library', screen: 'tidy', mock: { tidyItems: {
    music: ['Dune', 'Dune Part Two', 'Dune Sketchbook', 'Dune Part Two Deluxe', 'Sand and Dune'].map((t, i) => ({ id: 'Hans Zimmer/' + t, title: t, sub: 'Hans Zimmer · 2021', artist: 'Hans Zimmer', year: '2021', added: i, cover: true })),
    movies: [{ id: 'Dune (2021)', title: 'Dune', sub: '2021', year: '2021', added: 1, cover: true }, { id: 'Heat (1995)', title: 'Heat', sub: '1995', added: 2 }],
    tv: [], books: [{ id: 'Frank Herbert/Dune (1)', title: 'Dune', sub: 'Frank Herbert', added: 3 }] } }, run: async (page) => {
    const box = '#tidyLibraries input[aria-label="Find in every library"]';
    await page.fill(box, 'dune', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#tidy .tidyfound')?.getAttribute('aria-busy') === 'false', null, { timeout: 5000 });
    const found = await page.$$eval('#tidy .tidyfound section', (ss) => ss.map((s) => `${s.querySelector('h3').textContent}: ${s.querySelectorAll('li').length}`));
    if (JSON.stringify(found) !== JSON.stringify(['MusicShow all 5: 4', 'Movies: 1', 'Books: 1'])) throw new Error('found ' + JSON.stringify(found));
    if (await page.locator('#tidyLibraries .ovrows').count()) throw new Error('the libraries still show under what was found');
    await page.click('#tidy .tidyfound section[aria-label="Movies"] li button');
    await page.waitForSelector('#tidyItem:not([hidden]) h2:text-is("Dune")', { timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.fill(box, 'zzzz');
    await page.waitForSelector('#tidy .tidyfound p:text-is("Nothing matches “zzzz”.")', { timeout: 5000 });
    await page.press(box, 'Escape');
    await page.waitForSelector('#tidyLibraries .ovrows li', { timeout: 5000 });
    if (await page.locator('#tidy .tidyfound').count()) throw new Error('what was found is still there');
    await page.fill(box, 'dune');
    await page.click('#tidy .tidyfound section[aria-label="Music"] .linkbtn', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#tidy .tidymusictable input[type=search]')?.value === 'dune' && document.querySelectorAll('#tidy .tidymusictable .tidytr.opens').length === 5, null, { timeout: 5000 });
    // Left and come back, Music is whole again.
    await tidyTab(page, 'Overview'); await tidyTab(page, 'Music');
    if (await page.inputValue('#tidy .tidymusictable input[type=search]')) throw new Error('the words stayed');
  } },
  // Needs your OK is a queue: a thing's name opens its library; its button still does the thing, and opens nothing.
  { name: 'Library: a name in Needs you opens its library, and a chore’s button only runs its job', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidyneeds li', { timeout: 5000 });
    await page.click('#tidyNeeds li strong:has-text("Audiobooks: folder not found")');
    await page.waitForSelector('#tidyMenu .tidymenuitem[data-tab="audiobooks"].on', { timeout: 3000 });
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidyneeds li:has-text("Look at your shows first") button:text-is("Scan")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    if (!await page.locator('#tidyMenu .tidymenuitem[data-tab="tv"].on').count()) throw new Error('Scan left TV');
  } },
  // What was done has a place of its own, behind the clock (the owner, Dec 26: "things shouldn't hang around"): newest first,
  // each that can still be put back with its Undo, and none of it on the front page.
  { name: 'Library: History has what was done, each with its Undo while there is one, and the front page has none of it', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity,
    { at: new Date(Date.now() - 3 * 3600e3).toISOString(), kind: 'arr', text: 'Sonarr stops renaming files', sub: 'Lidarr: 2 downloads kept back' },
    { at: new Date(Date.now() - 2 * 3600e3).toISOString(), kind: 'scrubber', text: 'Leftovers swept', sub: '14 files to the Trash', undo: 'scrub-1' }] } }, run: async (page) => {
    await page.waitForSelector('#tidyDrive', { timeout: 5000 });
    for (const id of ['tidyToday', 'tidyUndo', 'tidyDone', 'tidyWaits']) if (await page.locator('#' + id).count()) throw new Error(id + ' is still on the front page');
    if (await page.locator('#tidy button:text-is("Undo")').count()) throw new Error('an Undo is still on the front page');
    await tidyHistory(page);
    const undo = await page.$$eval('#tidyDone li:has(button)', (ls) => ls.map((l) => [l.querySelector('strong').textContent, l.querySelector('button').textContent]));
    if (JSON.stringify(undo) !== JSON.stringify([['Leftovers swept', 'Undo'], ['Cleaned library swapped in', 'Undo']])) throw new Error(JSON.stringify(undo));
    // Each says what and when, under its day.
    const said = await page.$$eval('#tidyDone li:has(button)', (ls) => ls.map((l) => [l.querySelector('.boxsub')?.textContent, l.querySelector('.tidywhen')?.textContent]));
    if (said[0][0] !== '14 files to the Trash' || said.some(([, w]) => !/^\d+:\d\d [AP]M$/.test(w))) throw new Error('History says ' + JSON.stringify(said));
    const all = await page.$$eval('#tidyDone li strong', (ls) => ls.map((l) => l.textContent));
    if (!all.includes('Sonarr stops renaming files')) throw new Error('History: ' + JSON.stringify(all));
    if (await page.locator('#tidyNeeds, #tidyLibraries, #tidy .tidyfoldersbtn').count()) throw new Error('the front page shows behind History');
    await assertCleanLayout(page);
    // Done goes back to the front page, and so does Overview in the sidebar.
    await page.click('#tidy .tidypastdone');
    await page.waitForSelector('#tidyLibraries', { timeout: 3000 });
    if (await page.locator('#tidyHistory').count()) throw new Error('History stayed');
    await tidyHistory(page);
    await tidyTab(page, 'Overview');
    await page.waitForSelector('#tidy h1:text-is("Library")', { timeout: 3000 });
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidy .tidydone li:has-text("Cleaned library swapped in") button:text-is("Undo")', { timeout: 3000 });
  } },
  // The owner (Dec 27): faults stood under Done in whole sentences, and "Only on the Mac" was on each row.
  ...[['on the Mac', {}], ['from a phone', { phone: ['companion', 'can-change'] }]].map(([where, at]) => (
    { name: `Library: History lists what went wrong apart from what was done, ${where}`, screen: 'tidy', ...at, mock: { tidy: { ...tidy, activity: [
      { at: new Date(Date.now() - 90e3).toISOString(), kind: 'downloads', text: "Prowlarr can't reach Sonarr, Radarr or Lidarr. Connect apps sets them up again.", warn: true },
      { at: new Date(Date.now() - 80e3).toISOString(), kind: 'downloads', text: "Lidarr can't find its library folder: is the media drive plugged in?" },
      { at: new Date(Date.now() - 70e3).toISOString(), kind: 'inbox', text: 'Inbox: scan stopped', sub: 'The log says why' },
      { at: new Date(Date.now() - 60e3).toISOString(), kind: 'inbox', text: 'Inbox: scan stopped', sub: 'The log says why' },
      { at: new Date(Date.now() - 50e3).toISOString(), kind: 'downloads', text: 'A stuck download was replaced' },
      ...[1, 2].map((n) => ({ at: new Date(Date.now() - n * 10e3).toISOString(), kind: 'scrubber', text: 'Leftovers swept', sub: `${n + 1} leftovers in the Trash`, undo: 'scrub-' + n }))] } }, run: async (page) => {
      await tidyHistory(page);
      const names = (id) => page.$$eval(`#${id} li strong`, (ls) => ls.map((l) => l.textContent));
      const wrong = await names('tidyWrong'), done = await names('tidyDone');
      if (JSON.stringify(wrong) !== JSON.stringify(['Inbox: scan stopped', "Lidarr can't find its library folder", "Prowlarr can't reach Sonarr, Radarr or Lidarr"])) throw new Error('Problems: ' + JSON.stringify(wrong));
      if (JSON.stringify(done) !== JSON.stringify(['Leftovers swept', 'Leftovers swept', 'A stuck download was replaced'])) throw new Error('Done: ' + JSON.stringify(done));
      const phone = where.includes('phone');
      if (await page.locator('#tidyDone .hostonly, #tidyDone :text-is("Only on the Mac")').count() > 1) throw new Error('Only on the Mac is on each row');
      if ((await page.locator('#tidyDone .tidyundohost').count()) !== (phone ? 1 : 0)) throw new Error('where Undo is isn’t said once');
      await assertCleanLayout(page);
      if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/hist-${phone ? 'phone' : 'mac'}-${process.env.THEME}.png`, fullPage: true });
    } })),
  { name: 'Library: History with nothing done yet says so', screen: 'tidy', mock: { tidy: { ...tidy, activity: [], today: [], needs: [] } }, run: async (page) => {
    await tidyHistory(page);
    await page.waitForSelector('#tidy :text-is("Nothing yet.")', { timeout: 3000 });
    await assertCleanLayout(page);
  } },
  // Recently done by day, each thing once: the same one again that day is counted; its line's look at the newest goes
  // once it's open, where the first row says it. Undo's own rows aren't in it.
  { name: 'Library: History goes by day, and says nothing twice', screen: 'tidy', mock: { folded: true, tidy: { ...tidy, activity: [
    ...[4, 3].map((d) => ({ at: new Date(new Date().setHours(9, d, 0, 0) - 3 * 86400e3).toISOString(), kind: 'books', text: 'Books looked over', sub: '412 books' })),
    ...[1, 2, 3].map((m) => ({ at: new Date(new Date().setHours(0, 0, m, 0)).toISOString(), kind: 'inbox', text: 'Filed from Downloads', sub: `${m} items` })),
  ] } }, run: async (page) => {
    await tidyHistory(page);
    await page.waitForSelector('#tidyDone li', { timeout: 3000 });
    if (await page.locator('#tidyDone .tidyfoldhead, #tidyDone h2').count()) throw new Error('its only list has a line to open, or a heading that says it again');
    const rows = await page.$$eval('#tidyDone li', (ls) => ls.map((l) => (l.querySelector('h3') ? l.textContent : `${l.querySelector('strong').textContent}: ${l.querySelector('.boxsub')?.textContent}`)));
    if (rows.length !== 4 || rows[0] !== 'Today' || rows[1] !== 'Filed from Downloads: 3 times' || /^(Today|Yesterday)$/.test(rows[2]) || rows[3] !== 'Books looked over: 2 times') throw new Error(JSON.stringify(rows));
  } },
  // The libraries two by two, as Home lists its apps, each with its own icon: every row alike, no covers on the front page
  // (the owner, Dec 20: Audiobooks' covers alone broke the rows' uniformity). Covers are on each library's page.
  { name: 'Library: the libraries sit two a row, as Home lists its apps, each with its icon and no covers', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidy .tidylibs .ovli .tidyicon', { timeout: 5000 });
    await page.waitForTimeout(300);
    const tops = await page.$$eval('#tidy .tidylibs .ovli', (ls) => ls.map((l) => Math.round(l.getBoundingClientRect().top)));
    if (tops[0] !== tops[1] || tops[1] === tops[2] || tops[2] !== tops[3]) throw new Error('not two a row: ' + JSON.stringify(tops));
    const rows = await page.$$eval('#tidy .tidylibs .ovli', (ls) => ls.map((l) => [l.dataset.kind, !!l.querySelector('.ovlogos .tidyicon'), !!l.querySelector('.tidyart, .ovlogos img')]));
    const odd = rows.filter(([, icon, art]) => !icon || art);
    if (odd.length) throw new Error('a row without its icon, or with covers: ' + JSON.stringify(odd));
  } },
  // Folded by default (the owner, Dec 20: To do "would just always hang around"): Needs you is one line, with Show;
  // opened, the rows sit under the line; how each was left is kept (a reload opens it the same way).
  // Music's To do folds the same way.
  { name: 'Library: Needs you and To do are folded to a line, open with Show, and stay as they were left', screen: 'tidy', mock: { folded: true }, run: async (page) => {
    await page.waitForSelector('#tidyNeeds .tidyfoldhead', { timeout: 5000 });
    for (const id of ['tidyNeeds']) {
      if ((await page.getAttribute(`#${id} .tidyfoldhead`, 'aria-expanded')) !== 'false') throw new Error(`${id} is open on a first visit`);
      if (await page.locator(`#${id} li`).count()) throw new Error(`${id} shows its rows while folded`);
      if ((await page.textContent(`#${id} .tidyfoldshow`)).trim() !== 'Show') throw new Error(`${id} has no Show`);
    }
    await page.click('#tidyNeeds .tidyfoldhead');
    await page.waitForSelector('#tidyNeeds li:has-text("Audiobooks: folder not found") button:text-is("Choose another…")', { timeout: 3000 });
    if ((await page.textContent('#tidyNeeds .tidyfoldshow')).trim() !== 'Hide') throw new Error('an open fold does not offer Hide');
    // The next visit opens as this one was left. What this page kept is handed to the next one: the preview is a file://
    // page, and under CI's load Chromium now and then gives neither a reload nor a new page of it what it wrote, which
    // the Mac's window never does. That it was kept is checked here, on the page that kept it.
    const kept = await page.evaluate(() => ({ ...localStorage }));
    if (!Object.keys(kept).length) throw new Error('opening Needs you kept nothing for the next visit');
    const again = await page.context().newPage();
    await again.addInitScript((all) => { for (const [k, v] of Object.entries(all)) localStorage.setItem(k, v); }, kept);
    const broke = [];
    again.on('pageerror', (e) => broke.push(String(e)));
    await again.goto(page.url());
    await again.waitForSelector('#tidyNeeds li', { timeout: 5000 });
    if (await again.locator('#tidyUndo, #tidyDone').count()) throw new Error('what was done is back on the front page');
    if (broke.length) throw new Error('the next visit broke: ' + broke.join('; '));
    await again.close();
    await page.click('#tidyNeeds .tidyfoldhead');
    if (await page.locator('#tidyNeeds li').count()) throw new Error('Hide left the rows');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo .tidyfoldhead[aria-expanded="false"]', { timeout: 3000 });
    if (await page.locator('#tidyTodo li').count()) throw new Error("Music's To do is open on a first visit");
    if ((await page.textContent('#tidyTodo .tidyfoldsub')).trim() !== '5 things') throw new Error("To do's line says " + await page.textContent('#tidyTodo .tidyfoldsub'));
    // Movies folds the same way: To do and Recently done, each one line on a first visit.
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyTodo .tidyfoldhead[aria-expanded="false"]', { timeout: 3000 });
    if (await page.locator('#tidyTodo li, #tidyDone li').count()) throw new Error("Movies' folds are open on a first visit");
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo .tidyfoldhead', { timeout: 3000 });
    // The albums start right under the folded lines.
    const [todo, albums] = await page.$$eval('#tidyTodo, #tidy .tidyalbums', (es) => es.map((e) => e.getBoundingClientRect()));
    if (albums.top - todo.bottom > 90) throw new Error(`the albums start ${Math.round(albums.top - todo.bottom)}px under To do`);
  } },
  { name: 'Library: its front page is arranged up and down, a card hidden and put back, and Reset', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyRoot .tidyfront .tidylibs', { timeout: 5000 });
    const ids = () => page.$$eval('#tidyRoot .fx-board.arranged > .fx-slot', (l) => l.filter((x) => x.offsetHeight).map((x) => x.dataset.card));
    await page.click('#tidyRoot button[aria-label="Arrange Library"]', { timeout: 5000 });
    await page.waitForSelector('#tidyRoot .fx-slot[data-card="drive"] .fx-slotmenu', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#tidyRoot .fx-slot[data-card="newest"]')?.offsetHeight, null, { timeout: 5000 });
    const was = await ids();
    if (was[0] !== 'libraries' || was.indexOf('newest') > was.indexOf('drive')) throw new Error(`it didn't start as it stood: ${was.join(' ')}`);
    // One card a row: nothing to pull wider.
    if (await page.locator('#tidyRoot .fx-edge').count()) throw new Error('a card has sides to pull');
    await assertCleanLayout(page);
    const pick = async (id, what) => { await page.click(`#tidyRoot .fx-slot[data-card="${id}"] .fx-slotmenu button[aria-haspopup]`); await page.click(`#tidyRoot .fx-slot[data-card="${id}"] [role=menuitem]:text-is("${what}")`); };
    await pick('drive', 'Move earlier');
    if ((await ids()).indexOf('drive') !== was.indexOf('drive') - 1) throw new Error(`Drive didn't move up: ${(await ids()).join(' ')}`);
    await pick('newest', 'Hide');
    await page.waitForSelector('#tidyRoot .fx-hiddencards button:text-is("+ New")', { timeout: 3000 });
    await page.click('#tidyRoot button:text-is("Done")');
    if (await page.locator('#tidyRoot .fx-slotmenu, #tidyRoot .fx-arrange, #tidyRoot .fx-hiddencards').count()) throw new Error('the arranging controls stayed after Done');
    if ((await ids()).includes('newest')) throw new Error('New still shows');
    await assertCleanLayout(page);
    await page.click('#tidyRoot button[aria-label="Arrange Library"]');
    await page.click('#tidyRoot .fx-hiddencards button:text-is("+ New")');
    await page.click('#tidyRoot button:text-is("Reset to the usual")');
    await page.click('#tidyRoot button:text-is("Done")');
    await page.waitForSelector('#tidyRoot .tidyfront > .card', { timeout: 3000 });
    if (await page.evaluate(() => localStorage.getItem('homelab.library.layout'))) throw new Error('Reset kept the layout');
  } },
  { name: 'Library: no arranging button on a phone', screen: 'tidy', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.waitForSelector('#tidyRoot .tidylibs', { timeout: 5000 });
    if (await page.locator('.fx-arrangebtn').isVisible().catch(() => false)) throw new Error('a phone has the arranging button');
  } },
  // An open folding phone (669 x 867): Tonight's covers sit beside their words, and a list's filter shares a line with its search.
  { name: "The phone: Library fits an open folding phone, covers beside their words", screen: 'status', phone: ['companion', 'can-change'], mock: { tidy }, run: async (page) => {
    await page.setViewportSize({ width: 669, height: 867 });
    await page.click('nav button[data-screen="tidy"]');
    await page.waitForSelector('#tidy .tidytonight li', { timeout: 5000 });
    for (const [width, height] of [[594, 368], [669, 867]]) {
      await page.setViewportSize({ width, height });
      const tall = await page.$$eval('#tidy .tidytonight li', (ls) => ls.map((l) => l.getBoundingClientRect().height).filter((h) => h > 140));
      if (tall.length) throw new Error(`${width}: Tonight's rows are ${tall}px tall`);
    }
    await tidyTab(page, 'Music');
    const [show, find] = await page.evaluate(() => ['.tidyshow', '.catfind'].map((q) => { const r = document.querySelector('#tidy .tidyalbumsbar ' + q).getBoundingClientRect(); return { mid: (r.top + r.bottom) / 2, w: r.width }; }));
    if (Math.abs(show.mid - find.mid) > 4 || find.w < 250) throw new Error(`the filter and search: ${JSON.stringify([show, find])}`);
  } },
];
