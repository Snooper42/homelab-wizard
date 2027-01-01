// Home's smokes: Backups: the copies, the nights, restore tests, Kopia and Duplicati.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { dayAt, hoursAgo } from '../fixtures/base.mjs';
import { copyDoing, copyHeld, copyOff, copyOn, asides, backups, duplicatiJobs, pageMock, status, watchdog } from '../fixtures/home.mjs';
import { cardMark, cardSays, findApp, toBackups } from '../fixtures/steps.mjs';

// How far a copy's note starts from its app's name, in px.
const noteOff = (row) => row.locator('td.name').evaluate((td) => { const at = (n) => { const r = document.createRange(); r.selectNodeContents(n); return r.getBoundingClientRect().left; };
  return at(td.querySelector('.note')) - at(td.querySelector('.copyname')); });

// What's fine is folded: the apps' copies, and the off-site jobs that ran.
const openCopies = async (page) => { await page.waitForSelector('#backupRows tr.copygroup', { timeout: 5000 }); if (await page.locator('tr.copygroup.fresh:not(.open)').count()) await page.click('tr.copygroup.fresh .foldbtn'); };
const openJobs = async (page) => { await page.waitForSelector('#dupCard .jobsfold', { timeout: 5000 }); await page.click('#dupCard .jobsfold summary'); };

export const homeBackupsSmokes = [
  // In the app's smallest window (app/window.go) "3 days ago" took three lines, with room beside it.
  // A small phone, Dec 26: "Kept 7 nights" wrapped alone under the other two facts.
  ...[[390, 844], [320, 568]].map(([width, height]) => ({ name: `Backups on a phone: the copy's three facts share one row at ${width}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    await toBackups(page);
    await page.waitForSelector('.bkfacts > div', { timeout: 5000 });
    const at = await page.$$eval('.bkfacts', (all) => { const f = all.find((x) => x.checkVisibility()); const own = f.getBoundingClientRect(); return { tops: [...f.children].map((c) => Math.round(c.getBoundingClientRect().top)), past: [...f.children].some((c) => c.getBoundingClientRect().right > own.right + 1 || c.scrollWidth > c.clientWidth + 1) }; });
    if (at.tops.length !== 3 || new Set(at.tops).size !== 1) throw new Error('its facts start at ' + at.tops.join(', '));
    if (at.past) throw new Error('a fact is cut off or past the card');
  } })),
  { name: 'Backups › Each app in the smallest window: when a copy was made is one line, and so are the columns’ names', screen: 'backups', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await openCopies(page);
    await page.waitForSelector('#backupRows tr.copy.fresh td.when', { timeout: 5000 });
    const tall = await page.$$eval('#backupRows tr.copy > td.when, #backupRows tr.colhead th', (cs) => cs.filter((c) => c.offsetParent && c.textContent.trim()).filter((c) => {
      const words = document.createRange(); words.selectNodeContents(c);
      const tops = [...words.getClientRects()].filter((r) => r.width).map((r) => r.top);
      return Math.max(...tops) - Math.min(...tops) > 8;
    }).map((c) => c.textContent.trim()));
    if (tall.length) throw new Error('on more than one line: ' + tall.join(', '));
  } },
  // Each app sorts by a column's name (the owner, Dec 19), within its groups: biggest first, then smallest; A to Z; newest
  // backup first; a third click back to the usual order. The groups stay.
  { name: 'Backups › Each app: sorts by App, Last backup or Size within its groups, a third click undoes it', screen: 'backups', run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await openCopies(page);
    await page.waitForSelector('#backupRows tr.copy.fresh', { timeout: 5000 });
    const fresh = () => page.$$eval('#backupRows tr.copy.fresh', (rs) => rs.map((r) => r.querySelector('td.name').textContent.trim()));
    const sizes = () => page.evaluate(() => [...document.querySelectorAll('#backupRows tr.copy.fresh')].map((r) => r.querySelector('td.size').textContent.trim()));
    const toBytes = (t) => { const m = t.match(/([\d.]+)\s*(B|KB|MB|GB|TB)/); return m ? Number(m[1]) * 1024 ** ['B', 'KB', 'MB', 'GB', 'TB'].indexOf(m[2]) : 0; };
    const usual = await fresh();
    const head = (label) => page.click(`#backupRows tr.colhead th .sorthead:has-text("${label}")`);
    await head('Size');
    let b = (await sizes()).map(toBytes);
    if (b.some((x, i) => i && x > b[i - 1])) throw new Error('Size: not biggest first: ' + (await sizes()).join(', '));
    if ((await page.getAttribute('#backupRows tr.colhead th.size', 'aria-sort')) !== 'descending') throw new Error('Size does not say it sorts');
    await head('Size');
    b = (await sizes()).map(toBytes);
    if (b.some((x, i) => i && x < b[i - 1])) throw new Error('Size again: not smallest first: ' + (await sizes()).join(', '));
    await head('Size');
    if ((await fresh()).join('|') !== usual.join('|')) throw new Error('a third click left it sorted');
    if ((await page.getAttribute('#backupRows tr.colhead th.size', 'aria-sort')) !== 'none') throw new Error('Size still says it sorts');
    await head('App');
    const names = await fresh();
    if (names.join('|') !== names.slice().sort((x, y) => x.localeCompare(y, undefined, { sensitivity: 'base' })).join('|')) throw new Error('App: not A to Z: ' + names.join(', '));
    // The groups stay: Skipped still heads its rows, apart from Up to date.
    const groups = await page.$$eval('#backupRows tr.grouphead .foldbtn', (bs) => bs.map((b) => b.textContent.replace(/[▾▸]/g, '').trim()));
    if (!groups.includes('Skipped') || !groups.includes('Up to date')) throw new Error('the groups went: ' + groups.join(', '));
    const staleAfterFresh = await page.evaluate(() => { const rows = [...document.querySelectorAll('#backupRows tr.copy')]; const f = rows.findIndex((r) => r.classList.contains('fresh')); return rows.some((r, i) => i > f && !r.classList.contains('fresh')); });
    if (staleAfterFresh) throw new Error('an out-of-date app sorted in among the up-to-date ones');
    await head('Last backup');
    if ((await page.getAttribute('#backupRows tr.colhead th.when', 'aria-sort')) !== 'descending') throw new Error('Last backup does not say newest first');
    if ((await page.getAttribute('#backupRows tr.colhead th.name', 'aria-sort')) !== 'none') throw new Error('App still says it sorts');
  } },
  { name: 'Backups on a phone: each app’s name beside its logo, and the cards padded', screen: 'backups', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('tr.copy.stale .copywho', { timeout: 5000 });
    const rows = await page.$$eval('tr.copy .copywho', (ls) => ls.filter((l) => l.checkVisibility()).map((l) => { const m = l.querySelector('.appmark').getBoundingClientRect(); const n = l.querySelector('.copyname').getBoundingClientRect(); return { name: l.querySelector('.copyname').textContent, beside: n.top < m.bottom && n.left > m.right + 4 }; }));
    if (rows.some((r) => !r.beside)) throw new Error('names not beside their logos: ' + rows.filter((r) => !r.beside).map((r) => r.name).join(', '));
    const pads = await page.$$eval('#backupTiles > .bkcard', (cs) => cs.map((c) => [c.id, Math.round(c.querySelector('h2, .row').getBoundingClientRect().left - c.getBoundingClientRect().left)]));
    if (pads.some(([, p]) => p < 8)) throw new Error('a card without padding: ' + JSON.stringify(pads));
  } },
  { name: 'Backups: every copy of an app shows its logo, MoneyMatter’s attachments too', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#backupTiles', { timeout: 5000 });
    await page.evaluate(() => document.querySelectorAll('tr.copygroup:not(.open)').forEach((r) => r.click()));
    await page.waitForSelector('td.name:has-text("MoneyMatter (attachments)")', { timeout: 5000 });
    const letters = await page.$$eval('td.name', (ts) => ts.filter((t) => t.querySelector('.appmark') && !t.querySelector('.appmark img')).map((t) => t.textContent.trim()));
    if (letters.length) throw new Error('a letter for a logo: ' + letters.join(', '));
  } },
  // Each app's name whole at every laptop width, on the computer and the web page: two columns cut them to four
  // letters ("Mon…" twice, MoneyMatter's database and attachments) from 761 to about 1440 wide.
  ...[[undefined, 'the computer'], [['companion', 'can-change'], 'the web page']].map(([phone, on]) => ({ name: `Backups: each app's name whole at every laptop width, on ${on}`, screen: 'backups', phone, run: async (page) => {
    await openCopies(page);
    for (const width of [1100, 1180, 1280, 1440, 1536]) {
      await page.setViewportSize({ width, height: 800 });
      await page.waitForSelector('#copiesCard td.name:has-text("MoneyMatter (attachments)")', { timeout: 5000 });
      const cut = await page.$$eval('#copiesCard tr.copy td.name', (ts) => ts.filter((t) => t.checkVisibility() && (t.scrollWidth > t.clientWidth + 1 || getComputedStyle(t).textOverflow === 'ellipsis')).map((t) => t.textContent.trim()));
      if (cut.length) throw new Error(`${width} wide, cut: ${cut.join(', ')}`);
    }
  } })),
  // What changed since last night: a copy's size beside the night before's, said when it moved by a tenth, and a
  // copy less than half the night before's warned about on its row.
  { name: 'Backups: a copy beside the night before’s, and one that shrank', screen: 'backups', mock: { backups: { ...backups, shrank: 1, copies: backups.copies.map((c) =>
    c.id === 'immich-database' ? { ...c, size: 9e6, before: 61e6, shrank: true }
    : c.id === 'navidrome' ? { ...c, before: 6.1e6 }
    : c.id === 'vikunja' ? { ...c, before: 405e3 } : c) } }, run: async (page) => {
    // The one that shrank is in sight, in a group of its own, though its copy is new: only what's fine is folded.
    await page.waitForSelector('tr.copygroup.shrank.open + tr.copy.shrank:has-text("Immich database")', { timeout: 5000 });
    await openCopies(page);
    if (await page.locator('tr.copygroup.fresh ~ tr.copy.shrank').count()) throw new Error('it is among the ones that are fine too');
    const row = (name) => page.locator(`#copiesCard tr.copy:has(td.name:has-text("${name}"))`).first();
    await row('Immich database').locator('.note.bad').getByText('Under half the night before\'s 58 MB').waitFor({ timeout: 5000 });
    if (!(await row('Immich database').locator('.dot.bad').count())) throw new Error('the shrunk copy has no red dot');
    const off = await noteOff(row('Immich database'));
    if (Math.abs(off) > 1.5) throw new Error(`its note starts ${off}px off its name`);
    // Grown by a third: both sizes shown. Within a tenth: its own size only, the night before's on hover.
    await row('Navidrome').locator('td.size .was').getByText('(was 5.8 MB)').waitFor({ timeout: 3000 });
    if (await row('Vikunja').locator('td.size .was').count()) throw new Error('a copy within a tenth of the night before\'s says was');
    if ((await row('Vikunja').locator('td.size').getAttribute('title')) !== 'The night before: 396 KB') throw new Error(`Vikunja's hover: ${await row('Vikunja').locator('td.size').getAttribute('title')}`);
  } },
  { name: 'Backups: press a job’s time for its last run, what it holds, and how long it took', screen: 'backups', run: async (page) => {
    const when = '#dupCard li:has-text("Photos") .when .hovers';
    await openJobs(page);
    await page.waitForSelector(when, { timeout: 5000 });
    await page.click(when);
    const card = await page.waitForSelector(`${when} [role=tooltip]`, { state: 'visible', timeout: 3000 });
    const said = (await card.innerText()).replace(/\s+/g, ' ');
    for (const want of [/^Last ran .+, in 41 minutes/, /Holds 301\.2 GB of yours, 48,211 files/, /286 GB where it is kept, 9 versions to go back to/, /Copies library, upload/, /Next run /]) {
      if (!want.test(said)) throw new Error(`no ${want} in: ${said}`);
    }
    const inside = await card.evaluate((c) => { const r = c.getBoundingClientRect(); const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return r.left >= 0 && r.right <= innerWidth && r.bottom <= innerHeight && c.contains(hit); });
    if (!inside) throw new Error('the card is cut off or covered');
    await page.keyboard.press('Escape');
    await page.waitForSelector(`${when} [role=tooltip]`, { state: 'hidden', timeout: 2000 });
    // Tab reaches another; one Duplicati says little about says only what it knows.
    const secrets = '#dupCard li:has-text("Secrets") .when .hovers';
    await page.focus(secrets);
    await page.keyboard.press('Enter');
    const small = (await (await page.waitForSelector(`${secrets} [role=tooltip]`, { state: 'visible', timeout: 2000 })).innerText()).replace(/\s+/g, ' ');
    if (!/^Last ran /.test(small) || /, in |Holds|versions|Copies/.test(small)) throw new Error('Secrets says: ' + small);
  } },
  // The owner (Dec 24, an iPhone): Duplicati's own error, a backup file's 32-letter name in it, ran over six lines a job. A
  // few words now, what to do a tap away, and the size and next run on a line of their own under the name.
  { name: 'Backups on a phone: a failed off-site job says why in a few words, and what to do on a tap', screen: 'backups', phone: ['companion', 'can-change'], mock: { duplicatiJobs: duplicatiJobs.map((j) => (/AppData|Databases/.test(j.name)
    ? { ...j, state: 'failed', why: "Couldn't read a backup file", fix: "On the Mac, open the backup folder's app and let it finish syncing, then run the job again.", errorMessage: "Input/output error : '/destination/appdata/duplicati-i10fe33db93f543b3b342b55d8a07b3bd.dindex.zip.aes'" } : j)) }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const row = page.locator('#dupCard .jobsfix li');
    await row.first().waitFor({ timeout: 5000 });
    if ((await row.count()) !== 1) throw new Error('two jobs with one reason are not one row');
    const said = (await page.locator('#dupCard').innerText()).replace(/\s+/g, ' ');
    if (/Input\/output|destination|dindex|Homelab /.test(said)) throw new Error('Duplicati’s own words are on the page: ' + said);
    if (!/2 need a look.*AppData and Databases Couldn't read a backup file On the Mac, .+ finish syncing, .+Back up now/.test(said)) throw new Error('it says: ' + said);
    // What needs a look comes before what's fine: above the tiles, not at the foot of the page.
    const [card, tiles] = await page.evaluate(() => ['dupCard', 'backupTiles'].map((id) => document.getElementById(id).getBoundingClientRect().top));
    if (card >= tiles) throw new Error(`what failed is ${card - tiles}px under what is fine`);
    if (await page.locator('#dupCard .jobsfold[open]').count()) throw new Error('the jobs that ran are open');
    await assertCleanLayout(page);
    // Its button runs both, each once, and shows how far they are where it minimizes.
    await row.locator('button:text-is("Back up now")').click();
    await page.waitForSelector('#numbersSheet:not([hidden]) .fixrows li:has-text("AppData and Databases backups")', { timeout: 3000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabFor || window.__MOCK.homelabRan);
    if (!JSON.stringify(ran).includes('Homelab AppData, Homelab Databases')) throw new Error('ran ' + JSON.stringify(ran));
  } },
  // The weekly integrity check (homelab backup-check): a job whose check found a damaged file says so in red and
  // counts as needing a look; one that passed says when on its hover.
  { name: 'Backups: the weekly check, a damaged file in red and a passed one on hover', screen: 'backups', mock: { duplicatiJobs: duplicatiJobs.map((j) => (j.name === 'Homelab Photos' ? { ...j, checked: hoursAgo(30), checkProblem: 'Hash mismatch on file "duplicati-b9e2.dblock.zip.aes"' } : j.name === 'Homelab AppData' ? { ...j, checked: hoursAgo(30) } : j)) }, run: async (page) => {
    await page.waitForSelector('#dupCard h2 + * .warn:text-is("1 needs a look"), #dupCard .warn:text-is("1 needs a look")', { timeout: 5000 });
    const photos = page.locator('#dupCard li:has-text("Photos")');
    const sub = (await photos.innerText()).replace(/\s+/g, ' ');
    if (!/Failed its check .+: Hash mismatch on file "duplicati-b9e2\.dblock\.zip\.aes"\. A version may not restore/.test(sub)) throw new Error(`Photos says: ${sub}`);
    if (!(await photos.locator('.dot.bad, [class*="bad"]').count())) throw new Error('the damaged job is not marked bad');
    await openJobs(page);
    const when = '#dupCard li:has-text("AppData") .when .hovers';
    await page.click(when);
    const said = (await (await page.waitForSelector(`${when} [role=tooltip]`, { state: 'visible', timeout: 3000 })).innerText()).replace(/\s+/g, ' ');
    if (!/Checked .+: a sample of its files matched/.test(said)) throw new Error(`AppData's hover: ${said}`);
  } },
  // One problem, one badge (docs/Redesign.md): a stale copy of a running app is Backups' to badge; of a stopped app,
  // Status's alone.
  { name: 'One problem, one badge: a running app\'s stale copy badges Backups, a stopped one\'s only Status', screen: 'backups', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running' } : a)) } }, run: async (page) => {
    await page.waitForSelector('tr.copy.stale:has-text("Mealie")', { timeout: 5000 });
    await page.waitForFunction(() => document.querySelector('#statusSide button[data-key="backups"] .count')?.textContent.trim() === '1', null, { timeout: 5000 });
    if ((await page.textContent('#statusCount')).trim() !== '') throw new Error(`Status badges a running app: ${await page.textContent('#statusCount')}`);
  } },
  // What was skipped, said once (the owner, Dec 23): the Skipped card above listed the apps of Each app's own groups again,
  // and Last night said the drive's a third time. Each app leads with them: Mealie's row with Start, which starts it; the
  // paused ones under the drive they wait for, folded, with no button.
  { name: 'Backups: Each app leads with what was skipped, Start on its row, and says it once', screen: 'backups', mock: { backups: { ...backups, copies: backups.copies.map((c) => (c.id === 'mealie' ? { ...c, state: 'stale', newest: new Date(Date.now() - 80 * 3600e3).toISOString() } : c)) } }, run: async (page) => {
    await page.waitForSelector('#copiesTile .bkskipped:text-is("Mealie skipped")', { timeout: 5000 });
    const groups = await page.$$eval('#backupRows tr.copygroup .foldbtn', (bs) => bs.map((b) => b.textContent.replace(/[▾▸]/g, '').trim()));
    if (groups.join('|') !== 'Skipped|Waiting for the Hobbies drive|Up to date') throw new Error('the groups: ' + groups.join(', '));
    if (await page.locator('#needsYou, .bkneeds, #copiesTile .bkwaiting').count()) throw new Error('the Skipped card, or the drive on Last night, is still there');
    const said = (await page.$eval('#backups', (e) => e.innerText)).match(/Hobbies drive/g) || [];
    if (said.length !== 1) throw new Error(`the Hobbies drive is said ${said.length} times`);
    await page.click('tr.copygroup.paused .foldbtn');
    if (await page.locator('tr.copy.paused button:has-text("Start")').count()) throw new Error('a paused copy offers Start');
    await page.click('tr.copy.stale:has-text("Mealie") button:text-is("Start")');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction >= 1, null, { timeout: 5000 });
    if (await page.isVisible('#app.active')) throw new Error('Start opened the app’s page too');
  } },
  // A database is no app of Home's: its row opens the app it belongs to, and a skipped one says why from that app. It said
  // "Removed" of an app that was only stopped, and had no arrow.
  { name: 'Backups: a skipped database says its app stopped, not Removed, and opens the app', screen: 'backups', mock: {
    status: { ...status, apps: status.apps.map((a) => (a.id === 'immich-server' ? { ...a, state: 'stopped', health: '' } : a)) },
    backups: { ...backups, copies: backups.copies.map((c) => (c.id === 'immich-database' ? { ...c, state: 'stale', newest: new Date(Date.now() - 80 * 3600e3).toISOString() } : c)) } }, run: async (page) => {
    const row = page.locator('tr.copy.stale:has-text("Immich database")');
    await row.locator('.note:text-is("Stopped")').waitFor({ timeout: 5000 });
    if (/Removed/.test(await row.textContent())) throw new Error('it says Removed');
    // Every row has its arrow: a database's and a volume's too.
    const without = await page.$$eval('tr.copy:not(.opens)', (rs) => rs.filter((r) => r.checkVisibility()).map((r) => r.querySelector('.copyname').textContent));
    if (without.length) throw new Error('no arrow on: ' + without.join(', '));
    await row.locator('td.when').click();
    await page.waitForSelector('#app.active h1:has-text("Immich")', { timeout: 5000 });
  } },
  // The media drive is never in the nightly backup (the owner, Dec 21): Off-site says what it leaves out, by the apps
  // that play it, with why on its ⓘ; without them, nothing.
  { name: 'Backups: Off-site says music and films are not backed up', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#offsiteTile #leftOut', { timeout: 5000 });
    const said = (await page.textContent('#leftOut')).replace(/\s+/g, ' ').trim();
    if (!/^Not backed up: music, films/.test(said)) throw new Error(`Off-site says: ${said}`);
    // Its ⓘ is never alone on a line, however narrow the card.
    for (const width of [1180, 1100, 1024]) {
      await page.setViewportSize({ width, height: 760 });
      const [text, i] = await page.$eval('#leftOut .lastword', (e) => { const r = document.createRange(); r.selectNodeContents(e.firstChild); return [r.getBoundingClientRect().bottom, e.querySelector('.hovers').getBoundingClientRect().top]; });
      if (i >= text) throw new Error(`the i is on a line of its own at ${width}`);
    }
    await page.click('#leftOut .hovers');
    const tip = await (await page.waitForSelector('#leftOut [role=tooltip]', { state: 'visible', timeout: 3000 })).innerText();
    if (!/media drive is too large for the nightly backup/.test(tip)) throw new Error(`its ⓘ says: ${tip}`);
  } },
  { name: 'Backups: no media apps, nothing said of music or films', screen: 'backups', mock: { status: { ...status, apps: status.apps.filter((a) => !['navidrome', 'jellyfin', 'plex'].includes(a.id)) } }, run: async (page) => {
    await page.waitForSelector('#offsiteTile .value', { timeout: 5000 });
    await page.waitForTimeout(200);
    if (await page.locator('#leftOut').count()) throw new Error('Off-site speaks of media with no app that plays it');
  } },
  // Nothing skipped (the owner, Dec 18): no card saying so, the three others in one row.
  { name: 'Backups: nothing skipped, no Skipped group, three cards in a row', screen: 'backups', mock: { backups: { ...backups, copies: backups.copies.filter((c) => c.state === 'fresh') } }, run: async (page) => {
    await page.waitForSelector('#copiesTile .value', { timeout: 5000 });
    await page.waitForTimeout(200);
    if (await page.locator('#needsYou, tr.copygroup.stale').count()) throw new Error('Skipped shows with nothing skipped');
    if (/Every copy is up to date|needs you/i.test(await page.textContent('#backups'))) throw new Error('Backups says all is well in words');
    const v = (await page.textContent('#copiesTile .value')).replace(/\s+/g, ' ').trim();
    if (!/^(\d+) of \1 copied$/.test(v)) throw new Error(`Last night: ${v}`);
    const tops = await page.evaluate(() => ['copiesTile', 'restoreTile', 'offsiteTile'].map((id) => Math.round(document.getElementById(id).getBoundingClientRect().top)));
    if (new Set(tops).size !== 1) throw new Error(`not one row: ${tops}`);
  } },
  // The 18th of "17 of 18 copied" (the owner, Dec 18): an app not copied yet is named, on Backups and on Home, never
  // beside a card saying every copy is up to date.
  { name: 'Backups: an app not copied yet is named where it is counted', screen: 'backups', mock: { backups: { ...backups, copies: backups.copies.filter((c) => c.state === 'fresh').map((c, i) => (i === 0 ? { ...c, state: 'none', newest: '0001-01-01T00:00:00Z' } : c)) } }, run: async (page) => {
    const name = await page.evaluate(() => window.__MOCK.backups.copies.find((c) => c.state === 'none').name);
    await page.waitForSelector(`#copiesTile .bkskipped:text-is("${name} not copied yet")`, { timeout: 5000 });
    await page.waitForSelector(`tr.copygroup.none:has-text("Not copied yet") .names:text-is("${name}, tonight")`, { timeout: 5000 });
    if ((await page.textContent('tr.copygroup.none .n')).trim() !== '1') throw new Error('Not copied yet does not count it');
    await page.click('nav button[data-screen="status"]');
    await page.click('#statusSide button[data-key="overview"]');
    // Home's mark names it when pressed.
    await cardMark(page, '#statusBackups', name);
    const said = (await cardSays(page, '#statusBackups')).map((r) => `${r.name}: ${r.why}`).join();
    if (said !== `${name}: Not copied yet`) throw new Error('its mark opens: ' + said);
  } },
  { name: 'Backups: copies paused while their apps wait for a drive, the place named, one line a copy', screen: 'backups', run: async (page) => {
    await page.waitForSelector('tr.copygroup.paused:has-text("Waiting for the Hobbies drive")', { timeout: 5000 });
    const value = await page.textContent('#copiesTile .value');
    if (value.replace(/\s+/g, ' ').trim() !== '11 of 12 copied') throw new Error(`copies up to date: ${value}`);
    await page.waitForSelector('#offsiteTile .value:text-is("Proton Drive")', { timeout: 5000 });
    await page.waitForSelector('#offsiteTile:has-text("homelab-backups")');
    // Paused is folded, with its names, its label saying why, and so is what's up to date; stale is open.
    await page.waitForSelector('tr.copygroup.paused:not(.open) .names:text-is("Komga, Kavita")');
    if (await page.isVisible('tr.copy.paused')) throw new Error('the paused copies show before their group is opened');
    await page.waitForSelector('tr.copygroup.stale.open + tr.copy.stale:has-text("Mealie")');
    // Why it's stale starts under its name, not between its logo and its name.
    const off = await noteOff(page.locator('tr.copy.stale').first());
    if (Math.abs(off) > 1.5) throw new Error(`Stopped starts ${off}px off its app's name`);
    await page.click('tr.copygroup.paused .foldbtn');
    await page.waitForSelector('tr.copy.paused:has-text("Komga")');
    if (await page.isVisible('tr.copy:has-text("Komga") .dot.bad')) throw new Error('a paused copy shows red');
    // Mealie's copy is stale because Mealie is stopped: Status's badge, not Backups' (one problem, one badge); and the
    // paused copies are no problem at all.
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 5000 });
    if (await page.$('#statusSide button[data-key="backups"] .count')) throw new Error(`Backups' badge: ${await page.textContent('#statusSide button[data-key="backups"]')} (a paused copy, or a stopped app's, counted)`);
    if (await page.locator('tr.copy.fresh').count()) throw new Error('what is up to date shows before its group is opened');
    await openCopies(page);
    // One line a copy: no cell wraps, nor says "database" under the name. A copy with a note under its name (why it is
    // stale, or that it shrank) is that one line and the note: its other cells stay on one line each.
    const tall = await page.$$eval('tr.copy', (rows) => rows.filter((r) => (r.querySelector('.note')
      // Each cell's words, line by line: its text alone, as a button's box beside its glyph (the › of UI PR 4) is no line.
      ? [...r.querySelectorAll('td:not(.name)')].some((td) => {
        const tops = new Set(), walk = document.createTreeWalker(td, NodeFilter.SHOW_TEXT);
        for (let t = walk.nextNode(); t; t = walk.nextNode()) { if (!t.textContent.trim()) continue; const g = document.createRange(); g.selectNodeContents(t); for (const x of g.getClientRects()) tops.add(Math.round(x.top)); }
        return tops.size > 1;
      })
      : r.getBoundingClientRect().height > 44)).map((r) => r.textContent));
    if (tall.length) throw new Error(`copies on more than one line: ${tall.join(' | ')}`);
    if (await page.isVisible('#copiesCard .local')) throw new Error('"database" under each name');
    // Off-site sizes as the app's other sizes: 3.311 GiB → 3.3 GB.
    if (await page.isVisible('#dupCard .size')) throw new Error('the jobs that ran show before they are asked for');
    await openJobs(page);
    await page.waitForSelector('#dupCard .size:text-is("3.3 GB")');
    await page.waitForSelector('#dupCard h2:text-is("Encrypted to Proton Drive")');
  } },
  { name: "Backups: Duplicati waiting for its drive, in words, not Go's error", screen: 'backups', mock: { duplicatiError: 'Post "http://127.0.0.1:8200/api/v1/auth/login": dial tcp 127.0.0.1:8200: connect: connection refused', status: { ...status, apps: [...status.apps, { id: 'duplicati', name: 'Duplicati', state: 'stopped', health: '', waitingFor: '/Volumes/Hobbies' }] } }, run: async (page) => {
    await page.waitForSelector('#dupCard:has-text("Duplicati waits for the Hobbies drive: the jobs show here once it is plugged in.")', { timeout: 5000 });
    if (await page.isVisible('#dupCard:has-text("dial tcp")')) throw new Error("Go's error shows");
  } },
  { name: 'The vault export, moving, and how the backups work: one line each, opening for the rest', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#vaultCard .morerow:not([open]) summary:has-text("Password vault export")', { timeout: 5000 });
    if (await page.isVisible('#vaultCard p')) throw new Error('the vault how-to shows before How');
    await page.click('#vaultCard summary');
    await page.waitForSelector('#vaultCard p:has-text("Tools › Export vault")');
    if (await page.isVisible('#moveOut')) throw new Error('Move out shows before its row is opened');
  } },
  { name: 'Move in stops for folders this computer lacks: each chosen there, then Carry on, with no file asked for again', screen: 'backups', mock: { moveNotBack: ['Photos', "Jellyfin's library"], moveSteps: [{ n: 1, total: 3, text: 'Loading the databases' }, { n: 2, total: 3, text: 'Starting your apps' }], moveStops: { from: 'the old Mac', missing: [{ key: 'MEDIA_ROOT', what: 'the media drive', path: '/Volumes/Media' }, { key: 'KIWIX_ZIM_ROOT', what: "Kiwix's library", path: '/Volumes/Archive/Offline library/Kiwix' }] } }, run: async (page) => {
    await page.click('#moveCard > summary', { timeout: 5000 });
    if (await page.locator('#missingFolders, #moveOn').count()) throw new Error('something to carry on before any move');
    await page.click('#moveIn');
    await page.waitForSelector('#moveLeft #missingFolders:has-text("Kiwix\'s library")', { timeout: 5000 });
    if (await page.isVisible('#moveIn') || await page.isVisible('#moveOut')) throw new Error('Move in or Move out beside the one to carry on');
    if (await page.isVisible('#error')) throw new Error('the red bar says what the folders say');
    if (await page.isVisible('#moveHow')) throw new Error('how moving works, said halfway through one');
    if ((await page.locator('#moveOn').boundingBox()).width > 200) throw new Error('Carry on as wide as the card');
    await assertCleanLayout(page);
    await page.evaluate(() => { window.__MOCK.picks = { MEDIA_ROOT: '' }; });
    await page.click('#missingFolders .boxrow:has-text("Media drive") button');
    await page.waitForTimeout(100);
    if (await page.locator('#missingFolders .boxrow').count() !== 2) throw new Error('a cancelled choice took the row away');
    await page.evaluate(() => { window.__MOCK.picks = {}; });
    await page.click('#missingFolders .boxrow:has-text("Media drive") button');
    await page.waitForFunction(() => document.querySelectorAll('#missingFolders .boxrow').length === 1, null, { timeout: 5000 });
    await page.click('#missingFolders button');
    await page.waitForSelector('#missingFolders', { state: 'detached', timeout: 5000 });
    if (await page.locator('#moveNotBack .boxrow').count()) throw new Error('what did not come, said before the end');
    await page.click('#moveOn');
    await page.waitForSelector('#backupProgress .step:has-text("Starting your apps · 2 of 3")', { timeout: 5000 });
    await page.waitForSelector('#backupTitle:has-text("Moved in")', { timeout: 5000 });
    if ((await page.locator('#moveNotBack strong').allTextContents()).join() !== "Photos,Jellyfin's library") throw new Error(await page.innerText('#moveNotBack'));
    await assertCleanLayout(page);
    if (await page.evaluate(() => window.__MOCK.moved) !== 'on') throw new Error('it asked for the move file again');
    if (await page.locator('#moveOn').count() || !(await page.isVisible('#moveIn'))) throw new Error('Carry on stays after the end');
  } },
  { name: 'Move out: its steps on one bar, the backup first', screen: 'backups', mock: { moveSteps: [{ n: 1, total: 3, text: 'Backing up', percent: 60 }, { n: 3, total: 3, text: "Packing your apps' data" }] }, run: async (page) => {
    await page.click('#moveCard > summary', { timeout: 5000 });
    if (!/holds every password/.test(await page.innerText('#moveHow'))) throw new Error('it does not say what the move file holds');
    await assertCleanLayout(page);
    await page.click('#moveOut');
    if (await page.isVisible('#backupPanel')) throw new Error('moved out on the first click');
    await page.click('#moveOut');
    await page.waitForSelector('#backupProgress .step:has-text("Backing up · 60% · 1 of 3")', { timeout: 5000 });
    await page.waitForSelector("#backupProgress .step:has-text(\"Packing your apps' data · 3 of 3\")", { timeout: 5000 });
    await assertCleanLayout(page);
    await page.waitForSelector('#backupTitle:has-text("Packed")', { timeout: 5000 });
    if (await page.locator('#moveNotBack .boxrow').count()) throw new Error('what did not come, after moving out');
  } },
  { name: 'Test a restore', screen: 'backups', run: async (page) => {
    await page.click('#restoreTest');
    await page.waitForSelector('#backupTitle:has-text("Restore test passed")', { timeout: 5000 });
  } },
  // A restore test with nothing to test yet (every job too few settled files) is Not ready yet, in the panel and on the
  // card, never Passed above a failure (the owner, Dec 20); no red bar.
  { name: 'Test a restore with nothing to test yet: Not ready yet, the card agrees', screen: 'backups', mock: { restoreSkip: 'Homelab Stack Data: too few settled files yet' }, run: async (page) => {
    await page.click('#restoreTest');
    await page.waitForSelector('#backupTitle:text-is("Not ready yet")', { timeout: 5000 });
    // Passed 12 days ago, and nothing new to test since: not Not ready yet under Passed (negative).
    await page.waitForSelector('#restoreTile .bksub:has-text("Nothing new to test yet")', { timeout: 5000 });
    if (await page.locator('#restoreTile .bksub:has-text("Not ready")').count()) throw new Error('Passed and Not ready yet on one card');
    if (await page.isVisible('#restoreTile .value.bad')) throw new Error('a skip reads as Failed on the card');
    if (await page.isVisible('#backupProgress')) throw new Error('the progress bar stays after the test');
    if (!(await page.isVisible('#restoreTile .bksub .helptip'))) throw new Error('no ⓘ for why');
  } },
  // A test that stops (Duplicati unreachable): Restore test failed in the panel and Failed on the card, and
  // no red bar.
  { name: 'A restore test that stops: Failed on the card and the panel, no log', screen: 'backups', mock: { homelabFails: { 'restore-test': 'Duplicati is not answering' } }, run: async (page) => {
    await page.click('#restoreTest');
    await page.waitForSelector('#backupTitle:text-is("Restore test failed")', { timeout: 5000 });
    await page.waitForSelector('#restoreTile .value.bad:text-is("Failed")', { timeout: 5000 });
    if (await page.isVisible('#restoreTile .value:text-is("Passed")')) throw new Error('Passed shows beside a failed test');
    if (await page.isVisible('#backupProgress')) throw new Error('the red bar stays');
    // The card says why on ⓘ, not a toast over the page.
    if (await page.isVisible('#error:not([hidden])')) throw new Error('a toast repeats the failure');
    await page.waitForSelector('#restoreTile .bad:has-text("The test stopped") .helptip', { timeout: 2000 });
  } },
  // A backup run in the day isn't called last night's (the owner, Dec 20: Last night 11:07 AM).
  { name: 'A backup run in the afternoon is Last backup, not Last night', screen: 'backups', mock: { backups: { ...backups, lastRun: (() => { const d = new Date(); d.setDate(d.getDate() - 1); d.setHours(14, 7, 0, 0); return d.toISOString(); })() } }, run: async (page) => {
    await page.waitForSelector('#copiesTile h2', { timeout: 5000 });
    const head = await page.$eval('#copiesTile h2', (c) => c.textContent);
    if (/Last night/.test(head)) throw new Error('a 2:07 PM backup is called Last night: ' + head.slice(0, 80));
    if (!/Last backup/.test(head)) throw new Error('no Last backup: ' + head.slice(0, 80));
  } },
  { name: 'Create the backup jobs', screen: 'backups', mock: { duplicatiJobs: [] }, run: async (page) => {
    await page.click('#dupCard button:has-text("Create the backup jobs")');
    await page.waitForSelector('#backupTitle:has-text("Backup jobs created")', { timeout: 5000 });
  } },
  // What no backup copies (the owner, Dec 18): one folded row, Excluded folders, under each app's, opened for where
  // and why; Add for the synced Files makes the job (duplicati setup), and the media library, left out on purpose, has no Add.
  { name: 'Backups: Excluded folders, folded under each app, with Add for the synced Files', screen: 'backups', mock: { backupGaps: [
    { name: 'The synced Files (Syncthing)', path: '/Users/you/Homelab/data/sync', job: 'Homelab Files', why: 'No backup job yet' },
    { name: 'Films, shows and music', path: '/Volumes/Hobbies/media', why: 'Too big for a nightly copy' },
  ] }, run: async (page) => {
    const fold = page.locator('#copiesCard #gapsCard details.gapsfold');
    await fold.waitFor({ timeout: 5000 });
    if (await page.locator('#backupTiles #gapsTile, #backupTiles :text("Not in any backup")').count()) throw new Error('Not in any backup is still in the top');
    if (!/Excluded folders\s*2/.test(await fold.locator('summary').textContent())) throw new Error(`its row: ${await fold.locator('summary').textContent()}`);
    if (await fold.locator('li').first().isVisible()) throw new Error('the folders show before it is opened');
    const [gap, rows] = await page.evaluate(() => [document.getElementById('gapsCard').getBoundingClientRect().top, document.getElementById('backupRows').getBoundingClientRect().bottom]);
    if (gap < rows) throw new Error('Excluded folders is not under each app');
    await fold.locator('summary').click();
    await fold.locator('li:has-text("The synced Files (Syncthing)"):has-text("No backup job yet")').waitFor({ timeout: 3000 });
    if (await fold.locator('li:has-text("Films, shows and music") button').count()) throw new Error('the media library offers Add');
    if (!(await fold.locator('li:has-text("Films, shows and music")').textContent()).includes('Too big')) throw new Error('the media library says no why');
    await fold.locator('li:has-text("The synced Files") button:text-is("Add")').click();
    await page.waitForSelector('#backupTitle:has-text("Backup job added")', { timeout: 5000 });
    if (!(await page.evaluate(() => (window.__MOCK.homelabRan || []).includes('duplicati-setup')))) {
      const ran = await page.evaluate(() => JSON.stringify(window.__MOCK.homelabRan));
      throw new Error('Add ran no duplicati setup: ' + ran);
    }
  } },
  // What a roll back set aside: folded, each with its app, day and size; Delete asks first and names what goes, never for
  // one Undo needs; a failure stays in the question.
  { name: 'Backups: what a roll back set aside is listed, and deleted only once asked', screen: 'backups', mock: { backups: { ...backups, asides } }, run: async (page) => {
    const fold = page.locator('#copiesCard details#asides');
    await fold.waitFor({ timeout: 5000 });
    if (!/Set aside\s*3/.test(await fold.locator('summary').textContent())) throw new Error(`its row: ${await fold.locator('summary').textContent()}`);
    if (await fold.locator('li').first().isVisible()) throw new Error('the copies show before it is opened');
    await fold.locator('summary').click();
    const row = (name) => fold.locator(`li:has-text("${name}")`);
    if (!/\d:\d\d [AP]M · 240 MB/.test(await row('Memos').textContent())) throw new Error(`Memos' row: ${await row('Memos').textContent()}`);
    if (await row('Vikunja').locator('button').count() || !(await row('Vikunja').textContent()).includes('Needed for Undo')) throw new Error("the one Undo needs can be deleted");
    const asked = () => page.evaluate(() => window.__MOCK.asideDeleted || []);
    await row('Memos').locator('button').click();
    await page.locator('#asideSheet h2:has-text("Delete what Memos held on")').waitFor({ timeout: 3000 });
    if (!(await page.textContent('#asideSheet')).includes("240 MB. It can't be brought back.")) throw new Error(await page.textContent('#asideSheet'));
    if (await page.evaluate(() => document.activeElement?.id === 'asideGo')) throw new Error('Return alone would delete it');
    await assertCleanLayout(page);
    await page.click('#asideSheet button:text-is("Cancel")');
    await page.locator('#asideSheet').waitFor({ state: 'hidden', timeout: 3000 });
    if ((await asked()).length) throw new Error('Cancel deleted it');
    await page.evaluate(() => { window.__MOCK.asideFails = 'The disk is read-only'; });
    await row('Memos').locator('button').click();
    await page.click('#asideGo');
    await page.locator('#asideSheet [role=alert]:text-is("The disk is read-only")').waitFor({ timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.asideFails = ''; });
    await page.click('#asideGo');
    await page.locator('#asideSheet').waitFor({ state: 'hidden', timeout: 5000 });
    await row('Memos').waitFor({ state: 'detached', timeout: 5000 });
    if ((await asked()).join() !== 'memos/20261230-053100') throw new Error(`deleted ${await asked()}`);
  } },
  { name: 'Backups on a phone: what a roll back set aside is listed, with no Delete', screen: 'backups', phone: ['companion', 'can-change'], mock: { backups: { ...backups, asides } }, run: async (page) => {
    await page.click('#asides summary', { timeout: 5000 });
    await page.locator('#asides li:has-text("Memos")').waitFor({ timeout: 3000 });
    if (await page.locator('#asides button:has-text("Delete")').count()) throw new Error('a phone offers Delete');
    await assertCleanLayout(page);
  } },
  // The library's copy on another drive: set up by picking a drive and folders, made now, stopped, asked about, turned off.
  { name: 'Backups: a second copy of the library is set up, changed and turned off', screen: 'backups', mock: { secondCopy: copyOff }, run: async (page) => {
    const asked = () => page.evaluate(() => (window.__MOCK.copyAsked || []).join('|'));
    await page.click('#secondCopy button:text-is("Set up…")', { timeout: 5000 });
    await page.waitForSelector('#copySheet:not([hidden])', { timeout: 3000 });
    if (!(await page.locator('#copySheet label:has-text("Spare") input').isChecked())) throw new Error('the other drive isn’t picked first');
    await page.click('#copySheet label:has-text("This")');
    await page.waitForSelector('#copyTight:has-text("won’t fit")', { timeout: 3000 });
    if (!(await page.locator('#copyGo').isDisabled())) throw new Error('a copy that won’t fit can be turned on');
    await page.click('#copySheet label:has-text("Spare")');
    for (const f of ['Audiobooks', 'Movies']) await page.click(`#copySheet label:has-text("${f}")`);
    await assertCleanLayout(page);
    await page.evaluate(() => { window.__MOCK.copyFails = 'the copy can’t be kept there: read-only file system'; });
    await page.click('#copyGo');
    await page.waitForSelector('#copySheet [role=alert]:has-text("read-only")', { timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.copyFails = ''; window.__MOCK.copyAsked = []; });
    await page.click('#copyGo');
    await page.waitForSelector('#secondCopy li:has-text("Comics, Music and TV on Spare"):has-text("First copy tonight")', { timeout: 5000 });
    if ((await asked()) !== 'set /Volumes/Spare comics music tv') throw new Error(`asked ${await asked()}`);
    await page.click('#secondCopy button:text-is("Change…")');
    await page.click('#copySheet button:text-is("Turn off")');
    await page.waitForSelector('#secondCopy li:has-text("Your library has no copy")', { timeout: 5000 });
  } },
  { name: 'Backups: Off-site stops naming what the second copy holds', screen: 'backups', mock: { secondCopy: { ...copyOn, folders: ['music'] } }, run: async (page) => {
    await page.waitForFunction(() => /^Not backed up:\s+films/.test(document.querySelector('#leftOut')?.textContent.trim() || ''), null, { timeout: 5000 });
  } },
  { name: 'Backups: a second copy being made says how far it is, and stops', screen: 'backups', mock: { secondCopy: copyDoing }, run: async (page) => {
    await page.waitForSelector('#secondCopy [role=progressbar][aria-valuenow="25"]', { timeout: 5000 });
    await page.click('#secondCopy button:text-is("Stop")');
    await page.waitForSelector('#secondCopy li:has-text("It carries on tonight")', { timeout: 5000 });
    await page.waitForSelector('#secondCopy button:text-is("Copy now")', { timeout: 3000 });
  } },
  { name: 'Backups: a second copy started here can be stopped while it runs', screen: 'backups', mock: { secondCopy: copyOn, copyLong: true }, run: async (page) => {
    await page.click('#secondCopy button:text-is("Copy now")', { timeout: 5000 });
    await page.waitForSelector('#secondCopy [role=progressbar]', { timeout: 5000 });
    await page.click('#secondCopy button:text-is("Stop")', { timeout: 2000 });
    await page.waitForSelector('#secondCopy li:has-text("It carries on tonight")', { timeout: 5000 });
  } },
  { name: 'Backups: many files gone at once stay in the second copy until you say so', screen: 'backups', mock: { secondCopy: copyHeld }, run: async (page) => {
    await page.click('#secondCopy li:has-text("3,120 files are gone from Music") button', { timeout: 5000 });
    await page.waitForSelector('#copyGoneSheet:not([hidden]) .lead:has-text("30 days")', { timeout: 3000 });
    await assertCleanLayout(page);
    await page.click('#copyGoneSheet button:text-is("Cancel")');
    if (await page.evaluate(() => window.__MOCK.copyAsked)) throw new Error('Cancel asked for it');
    await page.click('#secondCopy li:has-text("3,120 files") button');
    await page.click('#copyGoneGo');
    await page.waitForSelector('#secondCopy li:has-text("3,120 files")', { state: 'detached', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.copyAsked.join())) !== 'make true') throw new Error('asked something else');
  } },
  { name: 'Backups on a phone: the second copy is to read only', screen: 'backups', phone: ['companion', 'can-change'], mock: { secondCopy: copyHeld }, run: async (page) => {
    await page.waitForSelector('#secondCopy li:has-text("on Spare")', { timeout: 5000 });
    if (await page.locator('#secondCopy button').count()) throw new Error('a phone can change it');
    await assertCleanLayout(page);
  } },
  { name: 'Backups: nothing set aside, no row for it', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#backupRows tr.copygroup', { timeout: 5000 });
    if (await page.locator('#asides').count()) throw new Error('an empty Set aside shows');
  } },
  // Each app's columns named, its rows opening the app's page (a database, its app's: tested above), no dot
  // before the name; one time format on the screen.
  { name: 'Backups: each app\'s columns named, a row opens its app, one time format', screen: 'backups', run: async (page) => {
    await openCopies(page);
    await page.waitForSelector('#backupRows tr.colhead', { timeout: 5000 });
    const heads = await page.$$eval('#backupRows tr.colhead:not(.colhead2) th', (t) => t.map((x) => x.textContent.trim()).filter(Boolean));
    if (heads.join('|') !== 'App|Last backup|Size|Kept|History') throw new Error(`its columns: ${heads.join('|')}`);
    if (await page.locator('#backupRows tr.copy:not(.shrank) td.name .dot').count()) throw new Error('a dot before the names (only a copy that shrank keeps its red one)');
    const facts = await page.textContent('#copiesTile .bkfacts');
    if (/\b0\d:\d\d\b/.test(facts) || !/\d:\d\d [AP]M/.test(facts)) throw new Error(`a 24-hour time beside 12-hour ones: ${facts}`);
    await page.click('#backupRows tr.copy:has-text("Vikunja")');
    await page.waitForSelector('#app.active h1:text-is("Vikunja")', { timeout: 5000 });
  } },
  // R7 with quality-loop Q4 (a): the last fourteen nights as squares under Last night, the last three amber (Mealie
  // stopped) and the rest green, each its weekday's letter; each app's last seven as dots, Mealie's last three amber.
  { name: 'Backups: the last fourteen nights as squares, each app\'s seven as dots', screen: 'backups', run: async (page) => {
    const nights = page.locator('#copiesTile .bknights');
    await nights.waitFor({ timeout: 5000 });
    const tones = await nights.locator('.bknight').evaluateAll((es) => es.map((e) => e.className.replace('bknight', '').trim()));
    if (tones.length !== 14 || tones.slice(0, 11).some((t) => t !== 'ok') || tones.slice(11).some((t) => t !== 'warn')) throw new Error(`the nights: ${tones}`);
    const last = await nights.locator('.bknight').last().getAttribute('aria-label');
    if (!last.includes('copied') || !last.includes('Mealie stopped')) throw new Error(`last night says: ${last}`);
    const mealie = page.locator('#backupRows tr.copy:has-text("Mealie") td.nights .dot');
    if ((await mealie.count()) !== 7) throw new Error(`Mealie has ${await mealie.count()} nights`);
    const mealieTones = await mealie.evaluateAll((es) => es.map((e) => e.className));
    if (mealieTones.slice(4).some((c) => !c.includes('warn')) || mealieTones.slice(0, 4).some((c) => !c.includes('ok'))) throw new Error(`Mealie's nights: ${mealieTones}`);
    await openCopies(page);
    const vault = page.locator('#backupRows tr.copy:has-text("Vaultwarden") td.nights .dot.ok');
    if ((await vault.count()) !== 7) throw new Error('Vaultwarden\'s seven nights aren\'t all copied');
  } },
  { name: 'Backups: no nights kept yet, no squares and no dots', screen: 'backups', mock: { backups: { ...backups, nights: undefined } }, run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('.bknights, td.nights').count()) throw new Error('nights drawn with none kept');
  } },
  { name: 'Backups: Excluded folders hides while nothing is left out', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#gapsCard .gapsfold').count()) throw new Error('an empty Excluded folders shows');
    // The restore test and off-site keep half the row each.
    const [r, o] = await page.evaluate(() => ['restoreTile', 'offsiteTile'].map((id) => Math.round(document.getElementById(id).getBoundingClientRect().width)));
    if (Math.abs(r - o) > 2) throw new Error(`restore test ${r} and off-site ${o} differ`);
  } },
  { name: 'Restore drills: timing and record', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#restoreTile .value:text-is("Passed")', { timeout: 5000 });
    const title = await page.getAttribute('#restoreTile', 'title');
    if (!title || !title.includes('(2)') || !title.includes('passed in 4 minutes')) throw new Error(`record: ${title}`);
  } },
  { name: 'A failed restore test shows', screen: 'backups', mock: { backups: { ...backups, restoreTest: { ...backups.restoreTest, history: [...backups.restoreTest.history, { when: hoursAgo(20), seconds: 40, passed: false, summary: '2 of 12 sampled files differ' }] } } }, run: async (page) => {
    await page.waitForSelector('#restoreTile .bad:has-text("2 of 12 sampled files differ")', { timeout: 5000 });
  } },
  { name: 'No Kopia line without Kopia', screen: 'backups', run: async (page) => {
    await openJobs(page);
    await page.waitForSelector('#dupCard .next', { timeout: 5000 });
    if (!(await page.isHidden('#kopiaCard'))) throw new Error('the Kopia line shows without Kopia');
  } },
  { name: "Kopia's line on Backups, and its restore test", screen: 'backups', mock: { backups: { ...backups, kopia: { repository: '/Volumes/Spare/Homelab Kopia', lastTest: hoursAgo(5 * 24), due: false } } }, run: async (page) => {
    await page.waitForSelector('#kopiaCard:not([hidden]) .muted:has-text("Restore proven")', { timeout: 5000 });
    await page.waitForSelector('#kopiaCard:has-text("…/Spare/Homelab Kopia")', { timeout: 5000 });
    await page.click('#kopiaCard button:has-text("Test Kopia\'s restore")');
    await page.waitForSelector('#backupTitle:has-text("Kopia\'s restore test passed")', { timeout: 5000 });
  } },
  { name: "Kopia's failed restore test shows", screen: 'backups', mock: { backups: { ...backups, kopia: { repository: './backups-kopia', lastTest: hoursAgo(40 * 24), failed: '3 of 12 sampled files differ', due: true } } }, run: async (page) => {
    await page.waitForSelector('#kopiaCard .bad:has-text("Restore test failed")', { timeout: 5000 });
    await page.waitForSelector('#kopiaCard:has-text("3 of 12 sampled files differ")', { timeout: 5000 });
  } },
  { name: 'Next Duplicati runs', screen: 'backups', run: async (page) => {
    await openJobs(page);
    await page.waitForSelector('#dupCard .next:has-text("next in")', { timeout: 5000 });
  } },
  { name: 'Back up now', screen: 'backups', run: async (page) => {
    await page.click('#backupNow');
    await page.waitForSelector('#backupTitle:has-text("Backup done")', { timeout: 5000 });
    await page.waitForSelector('#backupProgress:not([hidden]) .step:text-is("Done")', { timeout: 5000 });
    if (await page.isVisible('#cliProgress')) throw new Error('the command sheet took the backup steps');
    // The owner, Nov 20: a finished job doesn't just sit there. Done takes the panel off.
    await page.click('#backupDone');
    await page.waitForSelector('#backupPanel', { state: 'hidden', timeout: 2000 });
  } },
  // ISSUE-0137 (the owner, Dec 24, on an iPad): the bar only slid, and a line lost on the way read as a failed backup.
  { name: 'Back up now on the web page: which app and how many, and out of touch is not a failure', screen: 'backups', mock: { cliSteps: { backup: ["Copying immich's database", "Copying vikunja's files"] }, homelabLost: 700, homelabDelay: 500 }, run: async (page) => {
    await page.click('#backupNow');
    const step = '#backupProgress:not([hidden]):not(.busy) .step';
    await page.waitForSelector(`${step}:text-is("Copying Vikunja's files · 2 of 2"), ${step}:text-is("Reconnecting…")`, { timeout: 5000 });
    await page.waitForSelector(`${step}:text-is("Reconnecting…")`, { timeout: 5000 });
    if (!(await page.textContent('#backupTitle')).startsWith('Backing up')) throw new Error('out of touch, the title says ' + await page.textContent('#backupTitle'));
    if (await page.isVisible('#error')) throw new Error('out of touch is told as an error: ' + await page.textContent('#error'));
    await page.waitForSelector(`${step}:text-is("Copying Vikunja's files · 2 of 2")`, { timeout: 5000 });
    await page.waitForSelector('#backupTitle:text-is("Backup done")', { timeout: 5000 });
    if (/fail|finish/i.test(await page.textContent('#backupPanel .row, #backupPanel .step'))) throw new Error('it still says it failed');
  } },
  // Safari loads a page anew that was away for a while: the backup it had begun is still there, never begun twice.
  { name: 'A backup goes on in a page loaded anew', screen: 'backups', phone: ['companion', 'can-change'], mock: { jobLeft: 'backup', cliSteps: { backup: ["Copying immich's database", "Copying vikunja's files"] }, homelabDelay: 700 }, run: async (page) => {
    await page.waitForSelector('#backupProgress:not([hidden]) .step:text-is("Copying Vikunja\'s files · 2 of 2")', { timeout: 5000 });
    if (!(await page.isDisabled('#backupNow'))) throw new Error('Back up now can be pressed while one runs');
    await page.waitForSelector('#backupTitle:text-is("Backup done")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.homelabRan || [])).length) throw new Error('the page began a second one');
  } },
  { name: 'A backup that ended long ago leaves nothing on a page loaded anew', screen: 'backups', phone: ['companion', 'can-change'], mock: { jobLeft: 'backup', jobGone: true }, run: async (page) => {
    await page.waitForFunction(() => !document.querySelector('#backupNow').disabled && (window.__MOCK.calls.Backups || 0) > 0, null, { timeout: 5000 });
    await page.waitForTimeout(400);
    if (await page.isVisible('#backupPanel') || await page.isVisible('#error')) throw new Error('it says something of a backup that is over');
  } },
  { name: 'Backups before the first night: no 0 of 0, and no restore test said to be proven', screen: 'backups', mock: { backups: { ...backups, lastRun: undefined, envCopied: undefined, stale: 0, paused: 0, copies: [], restoreTest: { history: [] } } }, run: async (page) => {
    await page.waitForSelector('#copiesTile .value:text-is("None yet")', { timeout: 5000 });
    await page.waitForSelector('#restoreTile .value:text-is("Never")');
    if (await page.isVisible('#restoreTile:has-text("Proven")')) throw new Error('a restore test that never ran is called proven');
  } },
  // An app's week: its share on the tile; when it was last down and how often on the tile's hover; what a day missed,
  // and why it was last down, on that day's own bar (the owner, Dec 18: no line of words under the bars).
  ...[
    ['its last outage, and why', { vikunja: [{ from: dayAt(5, 14, 0), to: dayAt(5, 14, 30), problem: 'nothing answers on its port' }, { from: dayAt(3, 3, 10), to: dayAt(3, 3, 55), problem: 'HTTP 502' }] },
      (d) => `Down ${d} at 3:10 AM for 45 minutes · 2 outages`, 'HTTP 502'],
    // Misses that each passed the next time: nothing to say under Up 99%.
    ['misses that passed the next time', {}, () => '', ''],
    ['from an older agent', undefined, (d, long) => `It didn't answer 3 of its checks on ${long}`, ''],
  ].map(([what, outages, want, why]) => ({ name: `An app's week says ${what}`, screen: 'app:vikunja', mock: { ...pageMock, watchdog: { ...watchdog, ...(outages ? { outages } : {}) } }, run: async (page) => {
    const d = new Date(); d.setDate(d.getDate() - 3);
    const words = want(d.toLocaleDateString('en-US', { weekday: 'short' }), d.toLocaleDateString('en-US', { weekday: 'long' }));
    const tile = '.tile:has-text("This week")';
    await page.waitForSelector(`${tile} .value:has-text("Up")`, { timeout: 5000 });
    const text = await page.textContent(tile);
    // Under the bars, nothing but the bars' letters.
    for (const w of ['Last down', 'Each check it missed passed the next time', 'HTTP 502', 'Every check passed', "didn't answer", 'Down ']) if (text.includes(w)) throw new Error(`the tile still says "${w}": ${text}`);
    if (words && !(await page.locator(`${tile}[title="${words}"]`).count())) throw new Error(`"${words}" is not on the tile's hover: ${await page.getAttribute(tile, 'title')}`);
    // The day it missed checks: its bar says how many, on hover.
    const long = d.toLocaleDateString('en-US', { weekday: 'long' });
    const missed = await page.$$eval('#app .weekbars .day', (ds) => ds.map((x) => x.getAttribute('title') || '').filter((t) => / missed /.test(t)));
    if (!missed.length || !missed.some((t) => t.startsWith(long))) throw new Error(`no bar says what ${long} missed: ${missed.join(' | ')}`);
    if (why && !missed.some((t) => t.includes(why))) throw new Error(`"${why}" is not on its day's bar: ${missed.join(' | ')}`);
  } })),
  // The owner, Dec 21: four skipped names ran over three lines of the card. A count, in the warning's colour, the names
  // on hover; no strip of nights (Backups has them).
  { name: 'Home: the Backups card shows only its mark, the skipped ones a press away with Back up now, no strip', screen: 'status', mock: { statusOpen: '', backups: { ...backups, nights: backups.nights.map((n, k) => ({ ...n, apps: k < 10 ? Object.fromEntries(Object.keys(n.apps).map((id) => [id, 'none'])) : k === 12 ? { ...n.apps, mealie: 'failed' } : n.apps })) } }, run: async (page) => {
    await page.waitForSelector('#statusBackups .statemark.warn', { timeout: 8000 });
    const card = (await page.textContent('#statusBackups')).replace(/\s+/g, ' ').trim();
    if (!/^Backups ?\d+ of \d+ copied$/.test(card)) throw new Error('words beside the mark: ' + card);
    const [copied, of] = card.match(/\d+/g).map(Number), rows = await cardSays(page, '#statusBackups', true);
    if (rows.length !== of - copied || rows.some((r) => !/^No new copy/.test(r.why))) throw new Error(`${card}, and its mark opens ${JSON.stringify(rows)}`);
    // Stopped, an app has nothing new to copy: it is started from here.
    await page.evaluate(() => { window.__MOCK.status.apps = window.__MOCK.status.apps.map((a) => ({ ...a, state: 'running' })); });
    if (await page.locator('#statusBackups .ovdays, #statusBackups .antfoot').count()) throw new Error('the strip of nights is still there');
  } },
  // The phone's Backups: a copy's when, size, and how many are kept on one line under its name, not three lines with
  // the size alone at the far right.
  { name: "The phone's Backups: each copy on two lines", screen: 'backups', phone: ['companion'], run: async (page) => {
    const row = page.locator('tr.copy:has-text("Vaultwarden")');
    await page.click('tr.copygroup.fresh .foldbtn');
    await row.waitFor({ timeout: 5000 });
    const tops = await row.evaluate((r) => ['td.name', 'td.when', 'td.size', 'td.kept'].map((q) => Math.round(r.querySelector(q).getBoundingClientRect().top)));
    if (!(tops[1] > tops[0] && tops[1] === tops[2] && tops[2] === tops[3])) throw new Error(`the lines' tops: ${tops.join(', ')}`);
    if (!(await row.innerText()).includes('7 kept')) throw new Error('how many are kept is hidden');
  } },
  { name: 'Waiting for a drive', screen: 'status', mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'navidrome' ? { ...a, state: 'stopped', health: '', waitingFor: '/Volumes/Hobbies' } : a)) } }, run: async (page) => {
    await page.waitForSelector('#statusNote:has-text("Plug in Hobbies")', { timeout: 5000 });
    await findApp(page, '');
    await page.waitForSelector('#statusPart .cattile:has(.catname:text-is("Navidrome")) .catline:has-text("Waiting for the Hobbies drive")', { timeout: 5000 });
  } },
  // Usability task 5, item 23: Backups in plain words: a copy days old says how old, not "Stale"; the restore test
  // says what it checked, not "sampled"; the engine's page is Browse the backups, not Open Duplicati.
  { name: 'Backups in plain words: out of date by how old, files checked, Browse', screen: 'backups', run: async (page) => {
    await page.waitForSelector('#copiesTile', { timeout: 5000 });
    await page.waitForTimeout(300);
    const text = await page.$eval('#backups', (e) => e.innerText);
    const bad = text.match(/\bStale\b|sampled|Open Duplicati/i);
    if (bad) throw new Error(`Backups says "${bad[0]}"`);
    if (!/Mealie\s+(Start\s+)?Stopped/.test(text)) throw new Error('the skipped copy doesn’t say why');
    if (/files checked|Encrypted before it leaves|Out of date:/.test(text)) throw new Error('Backups explains itself in sentences');
  } },
  // Last night's count leaves out the apps waiting for a drive, so every copy is in it or under that drive (Home audit B2:
  // "11 of 12 copied · Mealie skipped" above "Skipped 3").
  { name: "Backups: last night's count and the groups under it add up", screen: 'backups', run: async (page) => {
    await page.waitForSelector('tr.copygroup.stale', { timeout: 5000 });
    const n = (k) => page.$eval(`tr.copygroup.${k} .n`, (e) => Number(e.textContent));
    const [copied, of] = (await page.textContent('#copiesTile .value')).match(/\d+/g).map(Number);
    if (copied !== await n('fresh') || of !== copied + await n('stale')) throw new Error(`${copied} of ${of} copied, over ${await n('fresh')} up to date and ${await n('stale')} skipped`);
  } },
  // The owner's Home, Nov 28 ("this still looks a bit like shit"): with backups and checks stopped, the worst news leads
  // the page with its Start, not small words in This Mac's card; the Backups card says none runs tonight.
  { name: 'Home: stopped backups and checks lead the page, with Start, said once', screen: 'status', mock: { statusOpen: '', health: { agent: 'stopped', lastCheck: '0001-01-01T00:00:00Z', power: 'plugged', keptAwake: true } }, run: async (page) => {
    const banner = page.locator('#statusAgentDown');
    await banner.waitFor({ timeout: 5000 });
    const top = await page.$$eval('#tiles > .card', (cs) => cs.map((c) => c.id));
    if (top[0] !== 'statusAgentDown') throw new Error('the banner is not first: ' + top.join(', '));
    const [b, apps] = await Promise.all([banner.boundingBox(), page.locator('#statusApps').boundingBox()]);
    if (b.y + b.height > apps.y || b.width < apps.width * 2) throw new Error('the banner is not across the top');
    if (await page.locator('#statusMac :text("Backups and checks stopped")').count()) throw new Error("This Mac's card still says it");
    await page.waitForSelector('#statusBackups .statemark.bad', { timeout: 5000 });
    if ((await cardSays(page, '#statusBackups'))[0].name !== 'Nightly backups') throw new Error("Backups' mark doesn't say they are stopped");
    await banner.locator('button:has-text("Start them")').click();
    await page.waitForFunction(() => window.__MOCK.agentStarted, null, { timeout: 5000 });
  } },
];
