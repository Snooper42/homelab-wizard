import { join } from 'node:path';
import { assertCleanLayout } from '../fixtures/layout.mjs';
// Home's smokes: Analytics, Subscriptions and the machine: memory, processor, free space.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { fillingDisks, host, memoryHigh, redDot, status, usageSeries, watchdog } from '../fixtures/home.mjs';
import { cardMark, cardSays, homeRows, openAppPage, toStatusPart } from '../fixtures/steps.mjs';

const fullMachine = { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true, memory: 16 * 2 ** 30, memoryUsed: 12.5 * 2 ** 30, cpuUsed: 61, cores: 10 };
const gb = 2 ** 30;
const wholeNames = async (page) => { const cut = await page.$$eval('#antMineParts .antappname', (l) => l.filter((x) => x.scrollWidth > x.clientWidth).map((x) => x.textContent)); if (cut.length) throw new Error('names cut short: ' + cut); };
const homelabMachine = { ...fullMachine, memoryUsed: 14.6 * gb, homelab: { engine: { kind: 'engine', name: 'OrbStack', bytes: 10 * gb },
  parts: [{ kind: 'job', name: 'Library jobs', bytes: 0.9 * gb }, { kind: 'app', name: 'Jellyfin', bytes: 0.6 * gb }, { kind: 'self', name: 'Homelab Wizard', bytes: 0.2 * gb }] } };
const twoDrives = [host.disks[0], { label: 'TV', space: '', low: false, name: 'Media', free: 1.9e12, total: 4e12, fullIn: 24, parts: [{ kind: 'movies', name: 'Movies', bytes: 1.1e12 }, { kind: 'tv', name: 'TV', bytes: 0.7e12 }] }];

// Komga asleep (nobody used it), Kavita awake and never let to: both may sleep.
const komga = { id: 'komga', name: 'Komga', category: 'media', state: 'stopped', maySleep: true, sleeps: true, asleep: true, url: 'http://localhost:25600', address: 'komga.example.test' };
const kavita = { id: 'kavita', name: 'Kavita', category: 'media', state: 'running', health: 'healthy', maySleep: true, url: 'http://localhost:5500' };
const napping = { status: { ...status, stopped: { komga: { since: new Date(Date.now() - 36e5).toISOString(), why: 'idle' } }, apps: [...status.apps.filter((a) => a.id !== 'komga' && a.id !== 'kavita'), komga, kavita] } };
const sheetSays = (page, title) => page.waitForFunction((t) => !document.getElementById('wakePanel').hidden && document.getElementById('wakeTitle').textContent === t, title, { timeout: 5000 });

// Five apps and what they hold, Immich's database and machine learning with it.
const heldSeries = Array.from({ length: 4 }, () => [['immich-server', '480MiB'], ['immich-machine-learning', '1.1GiB'], ['immich-database', '210MiB'], ['paperless', '610MiB'], ['navidrome', '95MiB'], ['adguard-home', '70MiB'], ['vaultwarden', '38MiB']].map(([name, mem]) => ({ name, cpu: 0.4, mem })));
// Radarr up for a request; Sonarr, Prowlarr and MoneyMatter (its backend with it) at rest, one stopped by a person.
const at = (h) => new Date(Date.now() - h * 36e5).toISOString();
const arr = (id, name, more) => ({ id, name, category: 'media-automation', state: 'stopped', ...more });
const resting = { usageSeries: heldSeries.map((l) => [...l, { name: 'radarr', cpu: 0.4, mem: '240MiB' }]), status: { ...status,
  stopped: { sonarr: { since: at(5), why: 'tidy', freed: 260e6 }, prowlarr: { since: at(5), why: 'tidy', freed: 190e6 }, 'moneymatter-frontend': { since: at(9), why: 'idle', freed: 120e6 }, 'moneymatter-backend': { since: at(9), why: 'idle', freed: 310e6 }, bazarr: { since: at(9) } },
  apps: [...status.apps.filter((a) => !['sonarr', 'radarr', 'prowlarr', 'bazarr', 'moneymatter-frontend'].includes(a.id)), arr('radarr', 'Radarr', { state: 'running', health: 'healthy', upFor: 'request' }), arr('sonarr', 'Sonarr'), arr('prowlarr', 'Prowlarr'), arr('bazarr', 'Bazarr'),
    { id: 'moneymatter-frontend', name: 'MoneyMatter', category: 'finance', state: 'stopped', maySleep: true, sleeps: true, asleep: true }] } };
const saysResting = async (page) => {
  await page.waitForSelector('#antResting li', { timeout: 5000 });
  const rows = await page.$$eval('#antResting li', (l) => l.map((x) => x.querySelector('.antappname').textContent + ' ' + x.querySelector('.antuse').textContent));
  if (rows.join() !== 'MoneyMatter 410 MB,Sonarr 248 MB,Prowlarr 181 MB') throw new Error('at rest: ' + rows);
  if (!/839 MB given back/.test(await page.textContent('#antResting .anthead'))) throw new Error('says ' + await page.textContent('#antResting .anthead'));
  const why = await page.$$eval('#antRunning .antwhy', (l) => l.map((x) => x.closest('tr').dataset.app + ': ' + x.textContent));
  if (why.join() !== 'radarr: For a request') throw new Error('why each is up: ' + why);
  const cut = await page.$$eval('#antRunning .antappname, #antResting .antappname', (n) => n.filter((x) => x.scrollWidth > x.clientWidth).map((x) => x.textContent));
  if (cut.length) throw new Error('cut short: ' + cut);
};
// A month with everything to say, the one before it with nothing wrong, and one only begun.
const aMonth = { month: '2026-12', days: 29, of: 31, checks: 88120, passed: 0.99961, nights: 28, nightsFailed: 1, tests: 1, testsFailed: 0, healed: 2, saved: 143.4,
  down: [['Immich', 135, 2], ['Kavita', 60, 1], ['Nextcloud', 41, 1], ['photos.example.test', 12, 1], ['Paperless-ngx', 9, 1], ['Mealie', 4, 1]].map(([name, minutes, days]) => ({ name, minutes, days })),
  updates: 14, updated: ['immich', 'kavita', 'navidrome', 'paperless', 'vaultwarden'], undone: ['immich'] };
const quietMonth = { ...aMonth, month: '2026-11', days: 30, of: 30, passed: 1, down: [], nights: 30, nightsFailed: 0, tests: 0, updates: 0, updated: [], undone: [], healed: 0, saved: 0 };
const months = { '2026-12': aMonth, '2026-11': quietMonth };
const words = (page, sel) => page.$eval(sel, (e) => e.innerText.replace(/\s+/g, ' ').trim());
const hoursBack = (h) => new Date(Date.now() - h * 36e5).toISOString();
// A month of tests, a day's dip among them.
const netSpeed = { last: { at: hoursBack(2), down: 480e6, up: 38.4e6, ping: 12.3 }, usual: { day: '', down: 470e6, up: 38e6 },
  days: Array.from({ length: 30 }, (_, i) => ({ day: hoursBack((29 - i) * 24).slice(0, 10), down: (i === 17 ? 210 : 455 + (i * 7) % 40) * 1e6, up: 38e6 })) };
export const homeAnalyticsSmokes = [
  { name: 'This month: what was down, the backups, the updates and what it saved; an earlier month; Print', screen: 'status', mock: { months }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMonth', { timeout: 5000 });
    await page.waitForSelector('#monthUp', { timeout: 5000 });
    const up = await words(page, '#monthUp');
    if (!/^Up 29 of 31 days on record 99\.9% of checks passed Immich On 2 days 2 h 15 min down Kavita 1 h down/.test(up) || /Mealie/.test(up)) throw new Error('up: ' + up);
    await page.click('#monthUp .antall');
    if (!/Mealie 4 min down Show 5$/.test(await words(page, '#monthUp'))) throw new Error('all: ' + await words(page, '#monthUp'));
    const b = await words(page, '#monthBackups'), u = await words(page, '#monthUpdates'), s = await words(page, '#monthSaved');
    if (b !== 'Backups Nights backed up 28 of 29 Restore tests passed 1') throw new Error('backups: ' + b);
    if (!/^Updates 14 updates .*Put back .*Restarted after it stopped answering 2 times$/.test(u)) throw new Error('updates: ' + u);
    if (s !== 'Saved $143 instead of subscriptions') throw new Error('saved: ' + s);
    for (const [w, h] of [[1024, 720], [1280, 800]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    await page.click('.monthtools button');
    const p = await page.evaluate(() => window.__MOCK.printed[0]);
    if (p.name !== '2026-12' || !/<h1>Homelab, December 2026<\/h1>/.test(p.html) || !/2 h 15 min down/.test(p.html) || !/\$143/.test(p.html)) throw new Error('printed: ' + JSON.stringify(p).slice(0, 400));
    await page.selectOption('.monthtools select', '2026-11');
    await page.waitForFunction(() => /November 2026/.test(document.querySelector('.antpart.month h1').textContent), null, { timeout: 5000 });
    if (await words(page, '#monthUp') !== 'Up 100% of checks passed' || await page.$('#monthUpdates') || await page.$('#monthSaved')) throw new Error('a quiet month: ' + await words(page, '.antpart.month'));
    await page.selectOption('.monthtools select', '2026-12');
    await page.waitForSelector('#monthSaved', { timeout: 5000 });
  } },
  { name: 'This month on a phone: every card fits, nothing to print', screen: 'status', phone: ['companion', 'can-change'], mock: { months }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sideunder');
    await page.click('#statusChips [data-key="analytics-month"]');
    await page.waitForSelector('#monthUp', { timeout: 5000 });
    await assertCleanLayout(page);
    if (await page.$('.monthtools button')) throw new Error('Print is the computer’s');
  } },
  { name: 'Analytics: the internet’s speed, what is usual, a slow one and one that failed', screen: 'status', mock: { netSpeed }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antNet', { timeout: 5000 });
    const said = await words(page, '#antNet');
    if (!/^Internet 2 hours ago 480 Mbps down 38 Mbps up · 12 ms · usually 470 Mbps Last 30 days/.test(said)) throw new Error('said: ' + said);
    if (await page.$('#antNet .antfig.warn')) throw new Error('a usual speed marked slow');
    if (await page.locator('#antNet .antticks span').count() !== 3 || /Now|AM|PM/.test(await words(page, '#antNet .antticks'))) throw new Error('the line’s days: ' + await words(page, '#antNet .antticks'));
    for (const [w, h] of [[1024, 720], [1280, 800]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    if (await page.$eval('#antNet .antmarks span', (e) => e.getBoundingClientRect().height) > 20) throw new Error('the scale wraps');
    await page.locator('#antNet').scrollIntoViewIfNeeded();
  } },
  { name: 'Analytics on a phone: a slow internet and a test that failed fit', screen: 'status', phone: ['companion', 'can-change'],
    mock: { netSpeed: { ...netSpeed, last: { ...netSpeed.last, down: 92e6 }, failed: hoursBack(1) } }, run: async (page) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.click('#statusChips .sidedropbtn');
      await page.click('#statusChips .sideunder');
      await page.click('#statusChips [data-key="analytics"]');
      await page.waitForSelector('#antNet .antfig.warn', { timeout: 5000 });
      if (!/^Internet Last test failed an hour ago 92 Mbps down/.test(await words(page, '#antNet'))) throw new Error('said: ' + await words(page, '#antNet'));
      await page.locator('#antNet').scrollIntoViewIfNeeded();
      await assertCleanLayout(page);
    } },
  { name: 'Analytics before the first speed test has no Internet card', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antApps', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.$('#antNet')) throw new Error('an empty card');
  } },
  { name: 'This month with nothing on record yet says so', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMonth', { timeout: 5000 });
    await page.waitForSelector('.antpart.month .antwait', { timeout: 5000 });
    if (await page.$('.monthtools button, .monthtools select')) throw new Error('nothing to pick or print');
    await assertCleanLayout(page);
  } },
  // The owner, Dec 28: by day only what it needs, "smarter throughout the app".
  { name: 'Memory: what the apps at rest gave back, and what a download app is up for', screen: 'status', mock: resting, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMem .antopen', { timeout: 8000 });
    await saysResting(page);
    for (const [w, h] of [[1024, 720], [1280, 800]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    await page.locator('#antResting').scrollIntoViewIfNeeded();
  } },
  { name: 'Memory on a phone: the apps at rest, and why one is up, fit', screen: 'status', phone: ['companion', 'can-change'], mock: resting, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sideunder');
    await page.click('#statusChips [data-key="analytics-mem"]');
    await saysResting(page);
    await assertCleanLayout(page);
    await page.locator('#antRunning').scrollIntoViewIfNeeded();
  } },
  // The owner (Dec 24, a 16 GB Mac): apps nobody uses sleep, and opening one wakes it.
  { name: 'The phone: a subscription whose name fits beside its price is on one line', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow strong', { timeout: 5000 });
    // A name on two lines is one that would not have fitted in the room its row has.
    const early = await page.$$eval('#subNow .subrow', (rs) => rs.filter((r) => {
      const n = r.querySelector('.subsvcname strong'), at = n.getBoundingClientRect();
      if (at.height < 30) return false;
      n.style.whiteSpace = 'nowrap'; n.style.width = 'max-content'; n.style.maxWidth = 'none';
      return at.left + n.getBoundingClientRect().width + 10 < r.querySelector('.subprice').getBoundingClientRect().left;
    }).map((r) => r.querySelector('strong').textContent));
    if (early.length) throw new Error(`wrapped with room to spare: ${early.join(', ')}`);
  } },
  // The owner, Dec 28: what runs and exactly what it holds, sorted, and stopped one, several or a group at a time.
  { name: 'Memory: every running app, sorted, and stopped alone, together or by group', screen: 'status', mock: { usageSeries: heldSeries, actionDelay: 500, stops: true }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMem .antopen', { timeout: 8000 });
    await page.waitForSelector('#antRunning tr[data-app]', { timeout: 5000 });
    if (await page.locator('#antHeaviest').count()) throw new Error('Biggest apps still under it');
    const apps = () => page.$$eval('#antRunning tr[data-app]', (r) => r.map((x) => x.dataset.app));
    const said = async (want) => { const t = (await page.textContent('#antPicked')).trim(); if (!want.test(t)) throw new Error(`says ${t}, not ${want}`); };
    if ((await apps())[0] !== 'immich-server') throw new Error('not the heaviest first: ' + await apps());
    if (!/PostgreSQL|database/i.test(await page.getAttribute('#antRunning tr[data-app="immich-server"] .num', 'title') || '')) throw new Error("Immich's helpers aren't on hover");
    if (await page.locator('#antRunning tr[data-app="immich-database"]').count()) throw new Error('a database as an app of its own');
    await said(/^5 apps · /);
    if (await page.locator('#antResting').count()) throw new Error('Resting now with nothing at rest');
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    await page.click('#antRunning thead button:has-text("App")');
    const names = await page.$$eval('#antRunning .antappname', (n) => n.map((x) => x.textContent));
    if (names.join() !== [...names].sort((a, b) => a.localeCompare(b)).join()) throw new Error('by name: ' + names);
    // One: nothing happens at the first press.
    const row = page.locator('#antRunning tr[data-app="paperless"]');
    await row.locator('.antstop').click();
    if ((await row.locator('.antstop').textContent()) !== 'Really stop?') throw new Error('stopped at one press');
    await row.locator('.antstop').click();
    await row.locator('text=Stopping…').waitFor({ timeout: 3000 });
    await page.waitForSelector('#antRunning tr[data-app="paperless"]', { state: 'detached', timeout: 8000 });
    await page.waitForSelector('#undoNote button:has-text("Undo")', { timeout: 5000 });
    // Two at once.
    await page.check('#antRunning input[aria-label="Select Navidrome"]');
    await page.check('#antRunning input[aria-label="Select AdGuard Home"]');
    await said(/^2 selected · /);
    if (!await page.locator(".antpickedacts :text(\"The house's internet needs AdGuard Home\")").count()) throw new Error("not said what AdGuard Home's stop does");
    await assertCleanLayout(page);
    await page.uncheck('#antRunning input[aria-label="Select AdGuard Home"]');
    if (await page.locator('.antpickedacts .warn').count()) throw new Error('still said once it is left out');
    await page.check('#antRunning input[aria-label="Select every app"]');
    await said(/^4 selected · /);
    await page.click('.antpickedacts button:text-is("Clear")');
    await said(/^4 apps · /);
    // By group, a whole group with one button.
    await page.click('#antRunning .seg button:text-is("Groups")');
    await page.waitForSelector('#antRunning .antgroup', { timeout: 3000 });
    await assertCleanLayout(page);
    const group = page.locator('#antRunning tbody', { has: page.locator('tr[data-app="navidrome"]') });
    const inIt = await group.locator('tr[data-app]').count();
    await group.locator('.antgroup .antstop').click();
    await group.locator('.antgroup .antstop').click();
    await page.waitForSelector('#antRunning tr[data-app="navidrome"]', { state: 'detached', timeout: 9000 });
    await said(new RegExp(`^${4 - inIt} apps? · `));
  } },
  // The list adds up to the figure above it: 2.3 GB stood under 2.7 (the owner's Mac, Dec 29).
  { name: "Memory: a stopped app's helpers still up are in the list, with no Stop", screen: 'status', mock: { usageSeries: heldSeries.map((l) => l.filter((x) => x.name !== 'immich-server')), status: { ...status, apps: status.apps.map((a) => (a.id === 'immich-server' ? { ...a, state: 'stopped', health: '' } : a)) } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMem .antopen', { timeout: 8000 });
    const row = page.locator('#antRunning tr[data-app="immich-server"]');
    await row.waitFor({ timeout: 5000 });
    if ((await row.locator('.antwhy').textContent()) !== 'Helpers only') throw new Error('not said why it is there');
    if (await row.locator('.antstop, input').count()) throw new Error('Stop on an app that is stopped');
    // 1.1 GiB + 210 + 610 + 95 + 70 + 38 MiB.
    const said = (await page.textContent('#antPicked')).trim();
    if (said !== '4 apps · 2.10 GB') throw new Error('says ' + said);
    await page.check('#antRunning input[aria-label="Select every app"]');
    if (!/^4 selected/.test((await page.textContent('#antPicked')).trim())) throw new Error('picked with the running ones');
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
  } },
  { name: 'Memory on a phone: Running now fits, and one that only looks has no Stop', screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries: heldSeries }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sideunder');
    await page.click('#statusChips [data-key="analytics-mem"]');
    await page.waitForSelector('#antRunning input', { timeout: 8000 });
    if (await page.locator('#antRunning .antstop').first().isVisible()) throw new Error("a button in each row, and no room for the names");
    const cut = await page.$$eval('#antRunning .antappname', (n) => n.filter((x) => x.scrollWidth > x.clientWidth).map((x) => x.textContent));
    if (cut.length) throw new Error('cut short: ' + cut);
    await page.check('#antRunning input[aria-label="Select Navidrome"]');
    await assertCleanLayout(page);
    await page.evaluate(() => document.documentElement.classList.remove('can-change'));
    await page.click('#antRunning .seg button:text-is("Groups")');
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips [data-key="analytics-cpu"]');
    await page.waitForSelector('.antpart.cpu', { timeout: 5000 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips [data-key="analytics-mem"]');
    await page.waitForSelector('#antRunning tr[data-app]', { timeout: 5000 });
    if (await page.locator('#antRunning :is(.antstop, input)').count()) throw new Error('Stop on a phone that only looks');
    await assertCleanLayout(page);
  } },
  { name: 'Memory: the apps that may sleep, each with its switch', screen: 'status', mock: napping, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMem', { timeout: 8000 });
    const rows = page.locator('#antSleep li');
    await rows.nth(1).waitFor({ timeout: 5000 });
    if (await rows.count() !== 2) throw new Error('rows: ' + await rows.allInnerTexts());
    if (!/Asleep/.test(await rows.filter({ hasText: 'Komga' }).innerText())) throw new Error('Komga not said asleep');
    await assertCleanLayout(page);
    await page.click('#antSleep input[aria-label="Kavita"]');
    await page.waitForFunction(() => JSON.stringify(window.__MOCK.settingsSet || []) === '[["kavita","sleep",true]]' && document.querySelector('#antSleep input[aria-label="Kavita"]').checked, null, { timeout: 5000 });
  } },
  { name: 'Memory on a phone that only looks has no sleep switches', screen: 'status', phone: ['companion'], mock: napping, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sideunder');
    const off = await page.$eval('#statusChips .sidehasunder', (li) => { const mid = (e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; }; return Math.abs(mid(li.querySelector('.sideunder .chev')) - mid(li.querySelector('.sidelabel'))); });
    if (off > 1) throw new Error(`opened, its arrow is ${off}px off its row's middle`);
    await page.click('#statusChips [data-key="analytics-mem"]');
    await page.waitForSelector('.antpart.mem', { timeout: 5000 });
    if (await page.locator('#antSleep').count()) throw new Error('switches it may not press');
  } },
  // "0 running" beside a green dot (the owner's Documents and Finance, Dec 26).
  { name: "Home: a category whose apps all sleep says Asleep, and one with none running has no green dot", screen: 'status', mock: { status: { ...napping.status, apps: [kavita,
    { ...komga, id: 'paperless', name: 'Paperless-ngx', category: 'documents' }, { ...komga, id: 'moneymatter-frontend', name: 'MoneyMatter', category: 'finance', asleep: false, sleeps: false }], stopped: { paperless: napping.status.stopped.komga, 'moneymatter-frontend': { since: new Date(Date.now() - 36e5).toISOString() } } } }, run: async (page) => {
    const row = (name) => page.locator(`#statusPanelCard .ovrow:has(strong:text-is("${name}"))`);
    const papers = await row('Documents').innerText({ timeout: 8000 });
    if (!/Asleep/.test(papers) || /running/.test(papers)) throw new Error('Documents says ' + JSON.stringify(papers));
    if (await row('Documents').locator('.dot').count()) throw new Error('a dot beside Asleep');
    if (!/0 running/.test(await row('Finance').innerText())) throw new Error('Finance says ' + JSON.stringify(await row('Finance').innerText()));
    if (await row('Finance').locator('.dot.ok').count()) throw new Error('a green dot beside 0 running');
    if (!await row('Media').locator('.dot.ok').count()) throw new Error('no green dot where apps run');
    await assertCleanLayout(page);
  } },
  { name: 'An app asleep says so, and Open wakes it, then opens it', screen: 'app:komga', mock: { ...napping, actionDelay: 700 }, run: async (page) => {
    await page.waitForSelector('.pagehead .pill:has-text("Asleep")', { timeout: 5000 });
    if (/Stopped by you/.test(await page.textContent('#app'))) throw new Error('says someone stopped it');
    if (!await page.isChecked('input[aria-label="Sleep when not used"]')) throw new Error('its switch is off');
    if (await page.locator('.pagehead button:text-is("Start")').count()) throw new Error('Start beside Open, which wakes it');
    await assertCleanLayout(page);
    await page.click('.pagehead button:text-is("Open")');
    await sheetSays(page, 'Waking Komga…');
    if (await page.evaluate(() => window.__MOCK.opened)) throw new Error('opened while asleep');
    await assertCleanLayout(page);
    await page.waitForFunction(() => window.__MOCK.opened === 'https://komga.example.test' && document.getElementById('wakePanel').hidden, null, { timeout: 5000 });
    if (await page.evaluate(() => JSON.stringify(window.__MOCK.acted)) !== '[["komga","wake"]]') throw new Error('not woken once');
  } },
  { name: 'An app that won’t wake says why, with Try again; Cancel opens nothing', screen: 'app:komga', mock: { ...napping, actionError: 'Komga started, but its page doesn’t answer yet: open it in a minute' }, run: async (page) => {
    await page.click('.pagehead button:text-is("Open")');
    await sheetSays(page, 'Komga didn’t wake');
    if (!/answer yet/.test(await page.textContent('#wakeSaid'))) throw new Error('no why');
    await assertCleanLayout(page);
    await page.evaluate(() => { window.__MOCK.actionError = ''; window.__MOCK.actionDelay = 600; });
    await page.click('#wakeActions button:text-is("Try again")');
    await sheetSays(page, 'Waking Komga…');
    await page.click('#wakeActions button:text-is("Cancel")');
    await page.waitForTimeout(1100);
    if (await page.evaluate(() => window.__MOCK.opened || !document.getElementById('wakePanel').hidden)) throw new Error('opened after Cancel');
  } },
  { name: 'A phone wakes an app asleep, then one tap opens it', screen: 'app:komga', phone: ['companion', 'can-change'], mock: napping, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('.pagehead button:text-is("Open")');
    await sheetSays(page, 'Komga is awake');
    if (await page.evaluate(() => window.__MOCK.opened)) throw new Error('opened by itself');
    await assertCleanLayout(page);
    await page.click('#wakeActions button:text-is("Open")');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://komga.example.test' && document.getElementById('wakePanel').hidden, null, { timeout: 5000 });
  } },
  // The owner (Dec 19): more services drawn by their own marks, bundled with the app (simple-icons, CC0), never fetched by
  // name, and in colour since Dec 22; UptimeRobot and Raindrop.io by their names as drawn in the app; a monogram names the service, not its plan ("Homey Premium" is H).
  { name: 'Subscriptions: more services drawn by their own marks, monograms without the plan, nothing fetched', screen: 'status', run: async (page) => {
    const asked = [];
    page.on('request', (r) => { if (!/^(file|data|blob):/.test(r.url())) asked.push(r.url()); });
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('.subrow', { timeout: 5000 });
    const marks = () => page.$$eval('.subrow', (rs) => Object.fromEntries(rs.map((r) => { const m = r.querySelector('.subrowbtn > span'); return [r.querySelector('.subsvcname strong').getAttribute('title'), m.querySelector('svg path') ? 'one colour' : m.querySelector('img') ? (m.matches('.logo.art:not(.own)') ? 'logo' : 'fetched') : m.textContent.trim()]; })));
    const now = await marks();
    await page.click('button:text-is("Could replace"), [role=tab]:has-text("Could")');
    await page.waitForTimeout(300);
    const all = { ...now, ...(await marks()) };
    for (const s of ['ngrok Hobbyist', 'Pocket Casts Plus', 'Pushbullet Pro', 'Feedly Pro', 'Trakt VIP', 'WeTransfer Starter', 'Ghostfolio Premium', 'DC Universe Infinite', 'changedetection.io (hosted)']) {
      if (all[s] !== 'logo') throw new Error(`${s}: ${all[s]}, not its own logo in colour`);
    }
    for (const [s, want] of [['UptimeRobot Solo', 'logo'], ['Raindrop.io Pro', 'logo'], ['Homey Premium', 'logo'], ['AnyList Complete (household)', 'logo'], ['Monarch Money Core', 'logo']]) {
      if (all[s] !== want) throw new Error(`${s}: ${all[s]}, not ${want}`);
    }
    if (asked.length) throw new Error('Subscriptions asked the network: ' + asked.slice(0, 3).join(', '));
  } },
  // The owner (Dec 19, a 16 GB Mac over weeks): an app holding well over its usual memory says so where its state is, in
  // amber, its ⋯ menu offering Restart and Stop; one at a few hundred MB, or under 1 GB, is never called heavy.
  { name: 'Home: an app using well over its usual memory says Using 2.8 GB on its tile; a modest one says nothing', screen: 'status',
    mock: { usage: [{ name: 'paperless', cpu: 3.1, mem: '2.6GiB' }, { name: 'vaultwarden', cpu: 0.2, mem: '900MiB' }, { name: 'vikunja', cpu: 0.4, mem: '182MiB' }] }, run: async (page) => {
    await page.click('#statusPanelCard .ovrow[data-key="documents"]', { timeout: 8000 });
    const line = page.locator('#statusPart .cattile:has(.catname:text-is("Paperless-ngx")) .catline');
    await page.waitForFunction(() => /Using 2\.8 GB/.test(document.querySelector('#statusPart .cattile .catline')?.textContent || '') || [...document.querySelectorAll('#statusPart .cattile .catline')].some((l) => /Using 2\.8 GB/.test(l.textContent)), null, { timeout: 15000 });
    if (!/Using 2\.8 GB/.test(await line.textContent())) throw new Error("Paperless's tile: " + await line.textContent());
    const dot = await page.locator('#statusPart .cattile:has(.catname:text-is("Paperless-ngx")) .dot').first().getAttribute('class');
    if (!/warn/.test(dot || '')) throw new Error('not amber: ' + dot);
    // Vaultwarden at 900 MB (nine times its usual 100 MB, but under 1 GB) is no heavy app.
    await page.click('#statusSide :text("Security")', { timeout: 5000 });
    const vw = page.locator('#statusPart .cattile:has(.catname:text-is("Vaultwarden")) .catline');
    await vw.waitFor({ timeout: 5000 });
    if (/Using/.test(await vw.textContent())) throw new Error('Vaultwarden called heavy at 900 MB: ' + await vw.textContent());
  } },
  // Memory nearly full, from the watchdog: on Analytics, how much of what Docker has, and the biggest apps, each with Stop
  // (none on a container the catalog doesn't know, none on a phone that only looks); nothing when memory is fine.
  { name: 'Analytics: memory nearly full, the biggest apps each with Stop', screen: 'status', mock: { watchdog: { ...watchdog, memory: memoryHigh } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#memoryPressure p:text-is("94% of 8.0 GB")', { timeout: 5000 });
    const rows = await page.locator('#memoryPressure li').allInnerTexts();
    if (rows.length !== 3 || !/Immich/.test(rows[0]) || !/2\.5 GB/.test(rows[0]) || !/900 MB/.test(rows[2])) throw new Error(`rows: ${JSON.stringify(rows)}`);
    if (await page.locator('#memoryPressure li:has-text("someones-own") button').count()) throw new Error('Stop on a container the catalog does not know');
    await page.click('#memoryPressure button[aria-label="Stop Immich"]');
    await page.waitForFunction(() => window.__MOCK.calls.AppAction === 1, null, { timeout: 5000 });
  } },
  { name: 'Analytics: memory nearly full on a phone that only looks, no Stop', screen: 'status', phone: ['companion'], mock: { watchdog: { ...watchdog, memory: memoryHigh } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#memoryPressure li:has-text("Immich")', { timeout: 5000 });
    if (await page.isVisible('#memoryPressure button.memstop')) throw new Error('a phone that only looks may stop an app');
  } },
  { name: 'Status: This Mac and the sidebar give the same free space', screen: 'status', mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusMac .antfig', { timeout: 5000 });
    await page.waitForSelector('#foot .machine .part', { timeout: 5000 });
    const card = (await page.locator('#statusMac .antfig').innerText()).replace(/\s+/g, ' ').trim();
    // Plugged in is how it is every day: only the battery is said.
    if (/plugged/i.test(await page.locator('#foot .machine .part').innerText())) throw new Error('the foot says it is plugged in');
    const foot = (await page.locator('#foot .machine .part').innerText()).split(' · ')[0];
    if (card !== foot) throw new Error(`This Mac says ${card}, the sidebar ${foot}`);
  } },
  { name: 'Analytics: Drives and the sidebar give the same free space', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antDisk .antfig', { timeout: 5000 });
    await page.waitForSelector('#foot .machine .part', { timeout: 5000 });
    const card = (await page.locator('#antDisk .antfig').innerText()).replace(/\s+/g, ' ').trim();
    const foot = (await page.locator('#foot .machine .part').innerText()).split(' · ')[0];
    if (card !== foot) throw new Error(`Analytics says ${card}, the sidebar ${foot}`);
  } },
  { name: 'Analytics: no app uses more of the processor than all of them together', screen: 'status', clock: true, mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antCpu .antwho .antfigs', { timeout: 5000 });
    const num = (t) => Number((t.match(/(\d+(?:\.\d+)?)%/) || [])[1]);
    const total = num(await page.textContent('#antCpu .antfig'));
    const busiest = num(await page.textContent('#antCpu .antwho .antfigs'));
    const cells = await page.$$eval('#antApps tbody td', (ts) => ts.map((t) => t.textContent || '').filter((t) => /^\s*\d+(\.\d+)?%\s*$/.test(t)));
    const each = cells.map(num);
    if (!each.length) throw new Error('no processor figures in the list');
    if (!(busiest <= total) || each.some((n) => n > total)) throw new Error(`the machine ${total}%, the busiest app ${busiest}%, the list ${each.join(', ')}`);
  } },
  // The owner, Dec 3: "pushing the logos, all across the app ... logodev". With the household's key the computer finds
  // each service's real logo once (SubscriptionLogos says finding while it asks); the page asks again and draws them in
  // place of letters. A service with none keeps its mark. Without the key: nothing drawn, nothing asked again.
  { name: 'Subscriptions: real logos found on the computer show in place of letters as they come', screen: 'status', mock: {
    savingsRows: [{ apps: ['vaultwarden'], replaces: 'Harbor Keys', kind: 'Direct', monthly: 5, annual: 60, condition: '', counted: true }, { apps: ['vaultwarden'], replaces: 'Hulu (No Ads)', kind: 'Direct', monthly: 5, annual: 50, condition: '', counted: true }],
    subLogos: [{ on: true, finding: true }, { on: true, logos: { 'Harbor Keys': redDot, 'Hulu (No Ads)': redDot } }] }, run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    const row = (n) => `#subNow .subrow:has(.subsvcname strong:text-is("${n}")) .fmark`;
    await page.waitForSelector(row('Harbor Keys'), { timeout: 5000 });
    if (await page.locator(row('Harbor Keys') + '.own img').count()) throw new Error('a logo before the computer found one');
    await page.waitForSelector(row('Harbor Keys') + '.own img', { timeout: 9000 });
    // The owner, Dec 22: a downloaded picture never takes a drawn logo's place.
    if (await page.locator(row('Hulu') + '.own').count() || !(await page.locator(row('Hulu') + '.logo.art').count())) throw new Error("Hulu's drawn logo gave way to a downloaded one");
  } },
  { name: 'Subscriptions: without the Logo.dev key, no logo drawn and nothing asked again', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    await page.waitForTimeout(6000);
    if (await page.locator('#statusPart .fmark.own').count()) throw new Error('a found logo without the key');
    const asked = await page.evaluate(() => window.__MOCK.subLogosAsked);
    if (asked !== 1) throw new Error(`asked ${asked} times, want once`);
  } },
  { name: 'Subscriptions: every card’s heading sits the same way at its top', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    const heads = await page.$$eval('#statusPart .subtop .subcard', (cs) => cs.map((c) => { const h = c.querySelector('h2'); return { id: c.id, gap: Math.round(h.getBoundingClientRect().top - c.getBoundingClientRect().top), size: getComputedStyle(h).fontSize }; }));
    if (new Set(heads.map((h) => `${h.gap} ${h.size}`)).size > 1) throw new Error(JSON.stringify(heads));
  } },
  // UI PR 6 (the owner, Dec 18: "$250 a year above $24.99 a month"): one price per thing, in the period picked, kept.
  { name: 'Subscriptions: Yearly in whole dollars, Monthly with cents, one price each, kept', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    const figs = () => page.$$eval('#statusPart .sublegend strong, #subCould .subprice strong, #subNow .subrow .subprice, #subHero .subheroyear', (es) => es.map((e) => e.textContent.trim()));
    const years = await figs();
    if (!years.length || years.some((t) => /\.\d\d/.test(t))) throw new Error('a year with cents: ' + years.filter((t) => /\./.test(t)).join(', '));
    if (await page.locator('#subNow .subrow .subprice').evaluateAll((es) => es.filter((e) => /month|year/.test(e.textContent)).length)) throw new Error('a row with two prices');
    if (await page.locator('#subHero .subheromonth, #subHero .subherowhy').count()) throw new Error('the hero still explains itself');
    await page.click('#subPeriod button:has-text("Monthly")');
    await page.waitForSelector('#subHero .subherounit:text-is("a month")', { timeout: 3000 });
    const months = await figs();
    if (months.some((t) => !/^\$[\d,]+\.\d\d$/.test(t) && !/^\$[\d,]+$/.test(t)) || !months.some((t) => /\.\d\d$/.test(t))) throw new Error('months: ' + months.join(', '));
    const kept = await page.evaluate(() => localStorage.getItem('homelab.subscriptions.period'));
    if (kept !== 'month') throw new Error('the period not kept: ' + kept);
    await page.click('#subPeriod button:has-text("Yearly")');
  } },
  { name: 'Subscriptions: what the apps have saved so far, and since when', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    const said = await page.textContent('#subHero .subsofar', { timeout: 5000 });
    // 60 nights at about $3,150 a year, $1,200 of it your own media, which counts once it is ticked.
    const sum = (t) => Number(/^\$([\d,]+) since [A-Z][a-z]{2} \d/.exec(t)?.[1].replace(',', ''));
    if (!(sum(said) > 290 && sum(said) < 350)) throw new Error('said ' + said);
    await page.click('#subHero .subown input');
    const all = await page.textContent('#subHero .subsofar');
    if (Math.abs(sum(all) - sum(said) - 197) > 2) throw new Error('with media: ' + all + ', without: ' + said);
    await page.click('#subHero .subown input');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `subs-sofar-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) });
  } },
  // The web page on an iPad upright, where the page is narrower than the computer's window ever is (860px): each list
  // whole, none broken across lines (the owner, Dec 3: "Lists break apart").
  ...[[768, 1024], [820, 1180]].map(([w, h]) => ({ name: `The web page's lists hold together on an iPad upright, at ${w}×${h}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    // Home's categories: each row's name on one line, its count on the row (the overview is its categories alone, the
    // owner, Dec 4).
    await page.waitForSelector(homeRows, { timeout: 8000 });
    const rows = await page.$$eval('#statusPanelCard .ovrow', (rs) => rs.filter((r) => r.checkVisibility()).map((r) => {
      const name = r.querySelector('.ovname strong').getBoundingClientRect(), pill = r.querySelector('.pill, .ovrun').getBoundingClientRect(), row = r.getBoundingClientRect();
      return { row: r.textContent.trim().slice(0, 24), oneLine: name.height < 26, pillIn: pill.right <= row.right + 1 && pill.top >= row.top - 1 };
    }));
    const bad = rows.filter((r) => !r.oneLine || !r.pillIn);
    if (!rows.length || bad.length) throw new Error("categories' rows broken: " + JSON.stringify(bad.slice(0, 3)));
    // Subscriptions: one card across, each app's name on one line.
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    const heights = await page.$$eval('#subNow .subrow .subrowbtn', (rs) => [...new Set(rs.map((r) => Math.round(r.getBoundingClientRect().height)))]);
    if (heights.length !== 1) throw new Error('rows of different heights: ' + heights.join(', '));
    const tall = await page.$$eval('#subNow .subrow .subsvcname strong', (es) => es.filter((e) => e.getBoundingClientRect().height > 30).map((e) => e.textContent.trim()));
    if (tall.length) throw new Error('a name on two lines: ' + tall.join(', '));
    // Backups › Each app: each row's when on the line of its name, as the computer's table.
    await toStatusPart(page, 'backups');
    await page.waitForSelector('#backupRows tr.copy td.when', { timeout: 5000 });
    if (await page.locator('tr.copygroup.fresh:not(.open)').count()) await page.click('tr.copygroup.fresh .foldbtn'); // what's fine is folded
    const split = await page.$$eval('#backupRows tr.copy', (trs) => trs.filter((tr) => tr.checkVisibility()).filter((tr) => tr.querySelector('td.when').getBoundingClientRect().top > tr.querySelector('td.name').getBoundingClientRect().top + 12).map((tr) => tr.querySelector('td.name').textContent.trim()));
    if (split.length) throw new Error('Each app rows broken onto a second line: ' + split.slice(0, 4).join(', '));
  } })),
  // The web page's sidebar on an iPad or a browser: the computer's box of sections, a name under each icon, and no
  // empty column (it had two columns for Home alone); Library where the device may make changes (the owner, Dec 10), and
  // Finances where it's allowed. A device that only looks has Home alone: Library isn't there.
  ...[[['companion'], ['Home']], [['companion', 'can-change'], ['Home', 'Library']], [['companion', 'can-change', 'finances'], ['Home', 'Library', 'Finances']]].map(([phone, want]) => ({ name: `The web page's sidebar: ${want.join(', ')} named, no empty column`, screen: 'status', phone, run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    const strip = await page.evaluate(() => {
      const nav = document.querySelector('nav[aria-label="Screens"]');
      const shown = [...nav.querySelectorAll(':scope > button:is([data-screen="status"], [data-screen="finances"], [data-screen="tidy"], [data-screen="choose"], [data-screen="backups"], [data-screen="setup"])')].filter((b) => b.checkVisibility());
      return { cols: getComputedStyle(nav).gridTemplateColumns.split(' ').length, shown: shown.length, names: shown.map((b) => { const s = b.querySelector('span:not(.count)'); return s && s.getBoundingClientRect().width > 8 ? s.textContent.trim() : ''; }) };
    });
    if (strip.shown !== want.length || strip.cols !== want.length || strip.names.join() !== want.join()) throw new Error(`the strip: ${JSON.stringify(strip)}`);
    if (strip.names.some((x) => !x)) throw new Error('a section with no name under its icon: ' + JSON.stringify(strip));
  } })),
  // The sidebar keeps its frame as the Mac app's does (the owner, Dec 23: "the iPad web page doesn't stick like the desktop
  // app"): the sections and Settings stay where they are and only the list between them scrolls; and nothing painted over
  // the page's top cuts its cards as they scroll.
  ...[['status', 1180, 700], ['finances', 1180, 600], ['settings', 820, 500]].map(([screen, w, h]) => ({ name: `The web page's sidebar stays put as its list scrolls, ${screen} at ${w}×${h}`, screen, phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForFunction(() => { const l = document.querySelector('nav[aria-label="Screens"] > .navbody'); return l.scrollHeight > l.clientHeight + 40; }, null, { timeout: 8000 });
    const at = () => page.evaluate(() => {
      const box = (q) => { const r = document.querySelector(q).getBoundingClientRect(); return [Math.round(r.top), Math.round(r.bottom)]; };
      return { name: box('nav .brand'), home: box('nav button[data-screen="status"]'), settings: box('nav > button[data-screen="settings"]'), foot: box('nav > #foot') };
    });
    const before = await at();
    if (before.name[0] < 0 || before.name[0] > 24 || before.foot[1] > h) throw new Error('not all in the window: ' + JSON.stringify(before));
    await page.hover('nav[aria-label="Screens"] > .navbody');
    await page.mouse.wheel(0, 2000);
    await page.waitForFunction(() => { const l = document.querySelector('nav[aria-label="Screens"] > .navbody'); return l.scrollTop + l.clientHeight >= l.scrollHeight - 2; }, null, { timeout: 5000 });
    await page.evaluate(() => { document.querySelector('nav[aria-label="Screens"]').scrollTop = 300; });
    const after = await at();
    if (JSON.stringify(after) !== JSON.stringify(before)) throw new Error(`it moved: ${JSON.stringify(before)} then ${JSON.stringify(after)}`);
    if (await page.evaluate(() => document.querySelector('main').scrollTop)) throw new Error('the page scrolled with the list');
    const strip = await page.$eval('#shellNav:empty', (b) => getComputedStyle(b).backgroundColor);
    if (strip !== 'rgba(0, 0, 0, 0)') throw new Error('a strip over the top of the page: ' + strip);
  } })),
  // Every logo stays sharp when the page is pinched larger (the owner, Dec 23): the full copy, not the small one stretched.
  // The owner, Dec 23 ("bring the web page to 100%"): on an iPad or in a browser it has the app's own extras.
  ...[[1180, 820], [820, 1180]].map(([width, height]) => ({ name: `The web page's sidebar is customized in place, at ${width}×${height}`, screen: 'status', phone: ['companion', 'can-change', 'finances'], run: async (page) => {
    await page.setViewportSize({ width, height });
    await page.waitForSelector('#statusSide button', { timeout: 8000 });
    const names = () => page.$$eval('#statusSide .sidemenulist button:not(.sidefoldhead, .sideunder)', (bs) => bs.map((b) => b.textContent.trim()));
    const before = await names();
    await page.hover('nav[aria-label="Screens"]');
    await page.click('#sideEditBtn button');
    const handle = page.locator('#sideEdit .sidehandle').nth(1);
    await handle.waitFor({ timeout: 5000 });
    await handle.focus();
    await page.keyboard.press('ArrowDown');
    if (await page.isVisible('#calcOpen')) throw new Error('the calculator shows while editing');
    await page.click('#sideEditFoot button:text-is("Right")');
    const at = await page.$eval('nav[aria-label="Screens"]', (n) => Math.round(n.getBoundingClientRect().right));
    if (at !== width) throw new Error(`on the right it ends at ${at}, not ${width}`);
    // No window buttons to clear here: the page starts as high as before.
    if (await page.$eval('main', (m) => parseFloat(getComputedStyle(m).paddingTop)) > 40) throw new Error('a gap for the Mac’s window buttons');
    await page.click('#sideEditFoot button:text-is("Done")');
    const after = await names();
    if (after[1] !== before[2] || after[2] !== before[1]) throw new Error(`the rows: ${before.join(', ')} → ${after.join(', ')}`);
    // A phone's width has its bar at the bottom, whatever side was picked.
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForFunction(() => !document.documentElement.classList.contains('side-right'));
    if (await page.locator('#sideEditBtn button, #calcOpen button').filter({ visible: true }).count()) throw new Error('the sidebar’s buttons show on a phone');
  } })),
  { name: "The web page has the app's calculator, shortcuts, menus and commands", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#statusSide button', { timeout: 8000 });
    await page.hover('nav[aria-label="Screens"]');
    const near = await page.evaluate(() => { const r = document.createRange(); r.selectNodeContents(document.getElementById('foot')); return document.querySelector('#sideEditBtn button').getBoundingClientRect().left - r.getBoundingClientRect().right; });
    if (near < 4) throw new Error(`the free space is ${near}px from the button beside it`);
    await page.click('#calcOpen .calcopen');
    await page.waitForSelector('.calc', { timeout: 5000 });
    await page.click('.calc .calcclose');
    await page.keyboard.press('Shift+?');
    await page.waitForSelector('#keysSheet:not([hidden])', { timeout: 5000 });
    const keys = await page.$eval('#keysSheet', (s) => s.innerText);
    for (const no of ['Choose apps', 'Setup', 'Finances']) if (new RegExp(`\\t${no}$`, 'm').test(keys)) throw new Error('a key for a screen the page doesn’t have: ' + no);
    for (const yes of ['Library', 'Backups', 'Settings']) if (!keys.includes(yes)) throw new Error('no key for ' + yes);
    await page.keyboard.press('Escape');
    // ⌘1 and ⌘4 are screens the page doesn't have: nothing happens, not an empty page.
    for (const k of ['1', '4']) { await page.keyboard.press(`Meta+${k}`); await page.waitForTimeout(80); if (!(await page.isVisible('#status.active'))) throw new Error(`${k} left Home`); }
    await page.click('nav button[data-screen="status"]', { button: 'right' });
    await page.locator('[role=menu] [role=menuitem]:has-text("Update all apps")').waitFor({ timeout: 5000 });
    await page.keyboard.press('Escape');
    await page.keyboard.press('Meta+k');
    await page.waitForSelector('#palette .palfield', { timeout: 5000 });
    await page.keyboard.type('restart vikunja');
    await page.locator('[role=option]:has-text("Restart Vikunja")').first().waitFor({ timeout: 5000 });
  } },
  { name: "The web page on a device that only looks: ⌘K and the sidebar's menu change nothing", screen: 'status', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.waitForSelector('#statusSide button', { timeout: 8000 });
    await page.click('nav button[data-screen="status"]', { button: 'right' });
    await page.locator('[role=menu] [role=menuitem]:has-text("Customize sidebar")').waitFor({ timeout: 5000 });
    if (await page.locator('[role=menuitem]:has-text("Update all apps"), [role=menuitem]:has-text("Back up now")').count()) throw new Error('the menu offers a change');
    await page.keyboard.press('Escape');
    await page.keyboard.press('Meta+k');
    await page.waitForSelector('#palette .palfield', { timeout: 5000 });
    for (const [type, no] of [['update', 'Update all apps'], ['back up', 'Back up now'], ['restart', 'Restart'], ['stop', 'Stop ']]) {
      await page.fill('#palette .palfield', type);
      if (await page.locator(`[role=option]:has-text("${no}")`).count()) throw new Error('⌘K offers ' + no);
    }
  } },
  { name: "The web page's logos: small copies until it's pinched larger, then the full ones", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 820, height: 1180 });
    await page.waitForSelector('#statusPanelCard .appmark img[srcset]', { timeout: 8000 });
    const shown = () => page.$$eval('#statusPanelCard .appmark img[srcset]', (l) => [...new Set(l.map((i) => (i.currentSrc.match(/applogos\/(\d+)\//) || [0, 'full'])[1]))].join());
    if ((await shown()).includes('full')) throw new Error('the full logos before a pinch: ' + await shown());
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Emulation.setPageScaleFactor', { pageScaleFactor: 3 });
    await page.waitForFunction(() => [...document.querySelectorAll('#statusPanelCard .appmark img[srcset]')].every((i) => /applogos\/[^/]+$/.test(i.currentSrc) && i.naturalWidth), null, { timeout: 5000 });
  } },
  // The bar (the owner, Dec 18): nothing on a page of the sidebar, Home and Settings, on an iPhone and an iPad alike; on
  // an app's page, one ‹ back to where it was opened from, with no › beside it.
  // With a finger too, where buttons are taller: ‹ and its page's name in full (the owner's iPad, Dec 23, said "‹ C…").
  ...[[390, 844], [820, 1180], [1100, 640, 'touch']].map(([w, h, touch]) => ({ name: `The web page's bar at ${w}×${h}${touch ? ', with a finger' : ''}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    if (touch) {
      const cdp = await page.context().newCDPSession(page);
      await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true });
      await cdp.send('Emulation.setDeviceMetricsOverride', { width: w, height: h, deviceScaleFactor: 2.5, mobile: true });
      if (!await page.evaluate(() => matchMedia('(pointer: coarse)').matches)) throw new Error('no finger here');
    } else await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    const bar = () => page.evaluate(() => ({ back: !!document.querySelector('.shellcrumbs .back')?.checkVisibility(), fwd: !!document.querySelector('.shellcrumbs .fwd'), shown: document.getElementById('shellNav').childElementCount }));
    const home = await bar();
    if (home.shown || home.back || home.fwd) throw new Error('at Home: ' + JSON.stringify(home));
    await page.click('nav button[data-screen="settings"]');
    // An iPhone's Settings opens on the list of its pages.
    await page.waitForSelector(w <= 700 ? '#settings.active #settingsPick .frontlist' : '#settings.active #generalCard .genboard', { timeout: 5000 });
    const set = await bar();
    if (set.shown || set.back || set.fwd) throw new Error('on Settings: ' + JSON.stringify(set));
    await page.click('nav button[data-screen="status"]');
    await openAppPage(page, 'Vikunja');
    await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
    const app = await bar();
    if (!app.back || app.fwd) throw new Error("on an app's page: " + JSON.stringify(app));
    const link = await page.$eval('#shellNav button.back', (b) => { const l = b.querySelector('.backlabel'), r = b.getBoundingClientRect(), i = b.querySelector('svg').getBoundingClientRect(); return { cut: l.scrollWidth > l.clientWidth, tall: r.height, mark: i.width }; });
    if (link.cut || link.mark < 15 || (touch && link.tall < 40)) throw new Error('‹ and where it goes: ' + JSON.stringify(link));
  } })),
  // A backup's contents: hover (or Tab to) an off-site job's time for its last run, how long it took, what it holds, the
  // versions kept, its folders, and its next run; a job Duplicati says little about says only that.
  // Savings over time: the year's figure on Status, hovered (or reached with Tab), says what has been saved since the
  // first record, month by month, newest first, and the card is not cut off.
  { name: 'Subscriptions has no old Instead of subscriptions tile under it', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#statusPart .subpage', { timeout: 5000 });
    if (await page.$('#savingsCard, #subscriptionsMore')) throw new Error('the old savings tile is still there');
  } },
  // The phone's Status beside Backups: This Mac from the computer's machine card (core.Machine), as the iPhone app's,
  // in place of the Nightly updates tile; its storage bar under it (Pause updates is in More…). On battery is amber;
  // little room is red.
  { name: "The phone's Status: This Mac beside Backups, its free space and power", screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig:has-text("412 GB")', { timeout: 5000 });
    if ((await page.textContent('#statusMachine .anthead h2')).trim() !== 'This Mac') throw new Error('not named This Mac');
    // A machine that's fine: its mark alone, what's used a press away.
    if (/Plugged in/.test(await page.textContent('#statusMachine'))) throw new Error('the card says Plugged in');
    if (/used/.test(await page.textContent('#statusMachine'))) throw new Error('words beside the mark: ' + await page.textContent('#statusMachine'));
    const [fine] = await cardSays(page, '#statusMachine');
    if (fine.name !== 'All good' || !/^\S+ \S+ of \S+ \S+ used/.test(fine.why)) throw new Error('its mark opens: ' + JSON.stringify(fine));
    if (await page.locator('#statusMachine .antbar, #statusMachine .storagebar').count()) throw new Error('a bar is still on the card');
    if (await page.locator('#tiles .tile:has(.label:text-is("Nightly updates"))').count()) throw new Error('the Nightly updates tile is still there');
  } },
  { name: "The phone's Status: This machine says when the computer is on battery or short of room", screen: 'status', phone: ['companion'], mock: { machine: { free: 3e9, total: 994e9, low: true, power: 'battery', keptAwake: true } }, run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig.bad:has-text("3.0 GB")', { timeout: 5000 });
    const said = (await cardSays(page, '#statusMachine', true)).map((r) => `${r.name}: ${r.why}`).join(', ');
    if (said !== 'Storage: Nearly full, On battery: Plug it in') throw new Error('its mark opens: ' + said);
    // This device only looks: where to see more, and no press that changes anything.
    if (await page.locator('.statepop .small').count()) throw new Error('a fix on a device that may not make changes');
  } },
  { name: "The machine card from a computer that doesn't send its memory: no bar, no Up", screen: 'status', phone: ['companion'], run: async (page) => {
    await page.waitForSelector('#statusMachine .antfig:has-text("412")', { timeout: 5000 });
    const [fine] = await cardSays(page, '#statusMachine');
    if (/memory/.test(fine.why)) throw new Error('memory without the memory: ' + fine.why);
    if (!/used$/.test(fine.why)) throw new Error("what's used is gone: " + fine.why);
    if (/\bUp (\d|a |an )/.test(await page.textContent('#statusMachine'))) throw new Error('Up without a boot time');
  } },
  // The machine's line moved into Status' This Mac card and the sidebar's foot (the redesign): what's wrong in its tone,
  // once, and the foot's dot as the worst; the system and version in the foot's tooltip.
  { name: "Status' This Mac card and the sidebar's foot say how the machine is", screen: 'status', mock: { health: { agent: 'running', lastCheck: new Date().toISOString(), power: 'battery', keptAwake: true } }, run: async (page) => {
    await cardMark(page, '#statusMac', 'On battery');
    if (/battery/.test(await page.textContent('#statusMac'))) throw new Error('words beside the mark');
    if ((await cardSays(page, '#statusMac')).filter((r) => r.name === 'On battery').length !== 1) throw new Error('On battery not said once');
    await page.waitForSelector('#foot .machine .dot.warn', { timeout: 5000 });
    const said = (await page.textContent('#foot .machine')).trim();
    if (!/^\d[\d.,]* [KMGT]B free · on battery$/.test(said)) throw new Error('the foot says: ' + said);
    const room = await page.evaluate(() => { const p = document.querySelector('#foot .machine .part'); return [p.scrollWidth - p.clientWidth, document.querySelector('#sideEditBtn button').getBoundingClientRect().left - p.getBoundingClientRect().right]; });
    if (room[0] > 0) throw new Error('on battery is cut off in the foot');
    if (room[1] < 4) throw new Error(`on battery ends ${room[1]}px from the button beside it`);
    if (!/\S · \S/.test(await page.getAttribute('#foot .machine', 'title') || '')) throw new Error('no system and version in its tooltip');
    if (await page.locator('#healthLine').count()) throw new Error('the old line is back');
  } },
  // Subscriptions takes each service's price and kind from the row the computer counts (lane D, D1: `counted`), so the
  // page and Status' yearly figure agree: here a service two apps replace at different prices, the cheaper one counted.
  { name: 'Subscriptions: a service two apps replace shows the counted row', screen: 'status', mock: {
    savingsRows: [
      { apps: ['vaultwarden'], replaces: 'Test Vault', kind: 'Equivalent', monthly: 9, annual: 90, condition: 'a', counted: false },
      { apps: ['ntfy'], replaces: 'Test Vault', kind: 'Direct', monthly: 5, annual: 50, condition: 'b', counted: true },
    ],
  }, run: async (page) => {
    await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 });
    const tile = '#subNow .subrow:has-text("Test Vault")';
    await page.waitForSelector(tile, { timeout: 5000 });
    if (await page.locator('#subNow .subrow:has-text("Test Vault")').count() !== 1) throw new Error('the service shows twice');
    const said = (await page.textContent(tile)).replace(/\s+/g, ' ');
    const plans = await page.getAttribute(tile + ' .subprice', 'title');
    if (!/\$5\.00 a month/.test(plans) || !/Direct/.test(said) || (await page.textContent(tile + ' .subprice')).trim() !== '$50') throw new Error('not the counted row: ' + said + ' / ' + plans);
    if (!/Vaultwarden/.test(said) || !/ntfy/.test(said)) throw new Error('not both apps: ' + said);
  } },
  // Subscriptions' pills say what they mean, on hover and to the keyboard (Home audit S1: Direct, Equivalent and Your own
  // media were nowhere explained).
  // The owner, Nov 29: "$1,544 a year · $163 a month" didn't agree, and the Your own media cards sat beside a total that left
  // them out. The year leads the page; its month is a twelfth of it; the kinds' shares add up to it, your own media counted
  // or not; each card left out says so; and the toggle puts them in.
  { name: 'Subscriptions: the headline and its categories add up, with media or without', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    const num = (t) => Number(t.replace(/[^0-9.]/g, ''));
    const read = async () => {
      const year = num(await page.textContent('#subHero .subheroyear'));
      const parts = await page.$$eval('#subWhere .sublegend strong', (es) => es.map((e) => Number(e.textContent.replace(/[^0-9.]/g, ''))));
      const out = await page.$$eval('#subNow .subrow.outoftotal .subprice', (es) => es.map((e) => Number(e.textContent.replace(/[^0-9.]/g, ''))));
      return { year, parts, out };
    };
    const check = (r, what) => {
      const sum = r.parts.reduce((t, n) => t + n, 0);
      if (Math.abs(sum - r.year) > r.parts.length / 2 + 0.5) throw new Error(`${what}: the categories come to $${sum}, the headline $${r.year}`);
    };
    const off = await read();
    check(off, 'media left out');
    if (!off.out.length) throw new Error('no row is out of the total');
    if (await page.locator('#subNow .subrow[data-kind="Library"]:not(.outoftotal)').count()) throw new Error('a media row counted while left out');
    if (!/Not in total/.test(await page.getAttribute('#subNow .subrow.outoftotal .subprice >> nth=0', 'title'))) throw new Error('the row does not say why on hover');
    if (await page.locator('#subWhere .subown').count()) throw new Error('Include media is still among the categories');
    await page.click('#subHero .subown input');
    await page.waitForFunction(() => !document.querySelector('#subNow .subrow.outoftotal'), null, { timeout: 3000 });
    const on = await read();
    check(on, 'media counted');
    const added = off.out.reduce((t, n) => t + n, 0);
    if (Math.abs(on.year - off.year - added) > off.out.length / 2 + 0.5) throw new Error(`Include media added $${on.year - off.year}, its rows $${added}`);
    if (!(await page.locator('#subWhere .sublegendbtn:has-text("Your own media")').count())) throw new Error('media is not a share once counted');
    await page.click('#subHero .subown input');
    // Every share its own colour, every label in sentence case.
    const tones = await page.$$eval('#subWhere .subseg', (ss) => ss.map((x) => x.style.background));
    if (new Set(tones).size !== tones.length) throw new Error('two shares in one colour: ' + tones.join(', '));
    const labels = await page.$$eval('#subWhere .sublegendbtn', (bs) => bs.map((b) => b.childNodes[1]?.textContent || ''));
    if (labels.some((l) => /\s[A-Z]/.test(l.replace(/&|Files/g, '')))) throw new Error('not in sentence case: ' + labels.join(', '));
  } },
  // The owner, Dec 23 (their iPad): "This page jumps around when navigating. And there's a bit of empty space in the Saved
  // amount box." A shorter list leaves what was clicked where it was; the height kept for it goes as it's scrolled up.
  ...[[1280, 800], [1000, 620]].map(([width, height]) => ({ name: `Subscriptions: picking a shorter list moves nothing, at ${width}`, screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    await page.click('#subHero .subown input');
    await page.evaluate(() => { const m = document.querySelector('main'); m.scrollTop = m.scrollHeight; });
    await page.evaluate(() => { const m = document.querySelector('main'); m.scrollTop += document.querySelector('#subNow').getBoundingClientRect().top - m.getBoundingClientRect().top - 20; });
    const at = () => page.evaluate(() => ({ tabs: Math.round(document.querySelector('.subtabs').getBoundingClientRect().top), top: document.querySelector('main').scrollTop }));
    const was = await at();
    if (was.top < 50) throw new Error('nothing to scroll: ' + was.top);
    for (const pick of ['#subNow .subfilter:has-text("Equivalent")', '#subNow .subfilter:has-text("Direct")', '#subNow .subfilter:has-text("Your own media")', '#subNow .subfilter:has-text("All")', '#subTabCould', '#subTabFree', '#subTabNow']) {
      await page.locator(pick).evaluate((b) => b.click());
      await page.waitForTimeout(60);
      const now = await at();
      if (Math.abs(now.tabs - was.tabs) > 1) throw new Error(`${pick}: the tabs moved ${now.tabs - was.tabs}px`);
    }
    await page.locator('#subNow .subfilter:has-text("Equivalent")').evaluate((b) => b.click());
    await page.evaluate(() => { document.querySelector('main').scrollTop = 0; });
    await page.waitForFunction(() => !document.querySelector('.subpage').style.minHeight, null, { timeout: 3000 });
  } })),
  { name: 'Subscriptions: Saved has its categories in it, no box half empty', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    for (const width of [1440, 1280, 1000]) {
      await page.setViewportSize({ width, height: 800 });
      await toStatusPart(page, 'subscriptions');
      await page.waitForSelector('#subHero #subWhere .sublegendbtn', { timeout: 5000 });
      if (await page.locator('#statusPart h2:has-text("By category")').count()) throw new Error('By category still has a box of its own');
      const spare = await page.$$eval('.subtop > .card', (cs) => cs.map((c) => [c.id, Math.round(c.getBoundingClientRect().bottom - c.lastElementChild.getBoundingClientRect().bottom)]));
      const bad = spare.filter(([, n]) => n > 70);
      if (bad.length) throw new Error(`at ${width}, empty under: ${bad.map((b) => b.join(' ')).join(', ')}px`);
    }
  } },
  // Where it comes from picks Replaced now's cards: a share (the bar's or the legend's) shows that kind of app only, with
  // a chip to undo it; the kind filters (All, Direct, Equivalent, Your own media) show one kind.
  { name: 'Subscriptions: a share of the bar and the kind filters pick the rows', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subNow .subrow', { timeout: 5000 });
    const all = await page.locator('#subNow .subrow').count();
    // Free software's share opens its own list (its own test below): here an app category's.
    const label = (await page.textContent('#subWhere .sublegendbtn:not(:has-text("Free software")) >> nth=0')).replace(/\$[\d,]+$/, '').trim();
    await page.click(`#subWhere .subbar .subseg[aria-label^="${label}:"]`);
    await page.waitForSelector(`#subNow .subcatchip:has-text("${label}")`, { timeout: 3000 });
    const some = await page.locator('#subNow .subrow').count();
    if (!(some > 0 && some < all)) throw new Error(`${label}: ${some} of ${all} cards`);
    if ((await page.getAttribute('#subWhere .sublegendbtn:not(:has-text("Free software")) >> nth=0', 'aria-pressed')) !== 'true') throw new Error('the legend does not show the share picked');
    await page.click('#subNow .subcatchip');
    await page.waitForFunction((n) => document.querySelectorAll('#subNow .subrow').length === n, all, { timeout: 3000 });
    for (const [word, kind] of [['Direct', 'Direct'], ['Equivalent', 'Equivalent'], ['Your own media', 'Library']]) {
      await page.click(`#subNow .subfilter:has-text("${word}")`);
      const kinds = await page.$$eval('#subNow .subrow', (ts) => ts.map((t) => t.dataset.kind));
      const said = Number((await page.textContent(`#subNow .subfilter:has-text("${word}") .n`)).trim());
      if (!kinds.length || kinds.some((k) => k !== kind) || kinds.length !== said) throw new Error(`${word}: ${kinds.join(', ')} (says ${said})`);
    }
    await page.click('#subNow .subfilter:has-text("All")');
    // The three kinds' pills are one shape.
    const shapes = await page.$$eval('#subNow .pill.subkind', (ps) => [...new Set(ps.map((p) => { const c = getComputedStyle(p); return `${c.borderRadius} ${c.fontSize} ${c.paddingTop}`; }))]);
    if (shapes.length !== 1) throw new Error('kind pills of different shapes: ' + shapes.join(' | '));
  } },
  // The owner, Dec 22: "show savings from replacing real world equivalents with open source and free software ... add a
  // link to the public github". Installed ones are ticked; a tick counts in Saved and its category; Adobe's together
  // never pass Creative Cloud; each free program links to its source.
  { name: 'Subscriptions: free software counts in Saved, each with its source', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    const num = (t) => Number(t.replace(/[^0-9.]/g, '')), year = async () => num(await page.textContent('#subHero .subheroyear'));
    await page.click('#subTabFree', { timeout: 5000 });
    const row = (n) => `#subNow .subfree:has(.subfreepaid strong:text-is("${n}"))`;
    for (const n of ['SOLIDWORKS for Makers', 'Maya Indie', 'Microsoft 365']) if (!(await page.isChecked(row(n) + ' input'))) throw new Error(`${n}: its free program is installed, not ticked`);
    if (await page.isChecked(row('Illustrator') + ' input')) throw new Error('Illustrator ticked with nothing installed');
    if (await page.locator('#subNow .subfree .fmark.mono').count()) throw new Error('letters in place of a logo: ' + (await page.$$eval('#subNow .subfree:has(.fmark.mono)', (es) => es.map((e) => e.textContent).join('; '))));
    const was = await year();
    await page.check(row('Illustrator') + ' input');
    if (Math.abs(await year() - was - 276) > 1) throw new Error(`Illustrator added $${await year() - was}`);
    for (const n of ['Photoshop and Lightroom', 'InDesign', 'Premiere Pro', 'Audition']) await page.check(row(n) + ' input');
    if (Math.abs(await year() - was - 780) > 1) throw new Error(`all of Adobe added $${await year() - was}, dearer than Creative Cloud`);
    const parts = await page.$$eval('#subWhere .sublegend strong', (es) => es.map((e) => Number(e.textContent.replace(/[^0-9.]/g, ''))));
    if (Math.abs(parts.reduce((t, n) => t + n, 0) - await year()) > parts.length / 2 + 0.5) throw new Error('the categories do not add up to Saved');
    const kept = await page.evaluate(() => window.__MOCK.freeSet);
    if (kept.length !== 5 || kept[0].join() !== 'Illustrator,true') throw new Error('kept: ' + JSON.stringify(kept));
    await page.click(row('SOLIDWORKS for Makers') + ' .sublink');
    if (await page.evaluate(() => window.__MOCK.opened) !== 'https://github.com/FreeCAD/FreeCAD') throw new Error('FreeCAD does not open its source');
    // The share of the bar opens the list from another tab.
    await page.click('#subTabNow');
    if (await page.locator('#subNow .subfree').count()) throw new Error('the list shows under Replaced');
    await page.click('#subWhere .sublegendbtn:has-text("Free software")');
    await page.waitForSelector('#subTabFree[aria-selected="true"]', { timeout: 3000 });
    // Not kept: the tick goes back.
    await page.evaluate(() => { window.__MOCK.freeFails = new Error('no'); });
    await page.click(row('Figma Professional') + ' input');
    await page.waitForFunction((s) => ![...document.querySelectorAll('#subNow .subfree')].find((e) => /Figma/.test(e.textContent)).querySelector('input').checked, null, { timeout: 3000 });
  } },
  { name: 'Subscriptions: a phone that only looks cannot tick a program', screen: 'status', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await toStatusPart(page, 'subscriptions');
    await page.click('#subTabFree', { timeout: 5000 });
    await page.waitForSelector('#subNow .subfree', { timeout: 5000 });
    if (await page.locator('#subNow .subfree input:not([disabled])').count()) throw new Error('a tick it cannot keep');
    if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)) throw new Error('the page scrolls sideways');
    // The price stands on the paid program's line, not under it.
    const under = await page.$$eval('#subNow .subfree', (ls) => ls.filter((l) => l.querySelector('.subprice').getBoundingClientRect().top > l.querySelector('.subfreepaid').getBoundingClientRect().bottom).length);
    if (under) throw new Error(`${under} prices under their program`);
  } },
  // Could save: every app framed, a short name for a long one, the paid service named apart from the app, and See all
  // opening Could replace; one list, not two (UI PR 6); a row there opens the app's page to add it.
  { name: 'Subscriptions: Could save, See all opens Could replace, and a row there opens the app to add', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'subscriptions');
    await page.waitForSelector('#subCould .subnext li', { timeout: 5000 });
    const frames = await page.$$eval('#subCould .sublogos .appmark', (ms) => ms.map((m) => getComputedStyle(m).borderTopWidth));
    if (frames.some((w) => w !== '1px')) throw new Error('an app without its frame: ' + frames.join(', '));
    const names = await page.$$eval('#subCould .subnames .muted', (es) => es.map((e) => e.textContent));
    if (names.some((n) => /\(/.test(n))) throw new Error('a long name: ' + names.join(', '));
    if (await page.locator('#subMore').count()) throw new Error('the second list of what could replace is back');
    if ((await page.getAttribute('#subTabNow', 'aria-selected')) !== 'true') throw new Error('Replaced is not the first tab');
    const more = Number((await page.textContent('#subTabCould .n')).trim());
    await page.click(`#subCould .subseeall:text-is("See all ${more} apps ›")`);
    await page.waitForSelector('#subTabCould[aria-selected="true"]', { timeout: 3000 });
    if ((await page.locator('#subNow .subrow.could').count()) !== more) throw new Error('Could replace lists a different number');
    if (await page.locator('#subNow .subfilters').count()) throw new Error('the Replaced filters over Could replace');
    const cd = '#subNow .subrow:has(.subsvcname strong:text-is("changedetection.io Cloud"))';
    if (!(await page.locator(cd).count())) throw new Error('changedetection.io not named as its paid service: ' + (await page.$$eval('#subNow .subsvcname strong', (es) => es.map((e) => e.textContent).join(', '))));
    await page.click(cd + ' .subrowbtn');
    await page.waitForSelector('#status[data-part="add"] #storeHead h1', { timeout: 5000 });
  } },
  { name: 'Subscriptions: each kind of pill says what it means when pressed', screen: 'status', run: async (page) => {
    await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 });
    for (const [word, want] of [['Direct', 'replaces the service outright'], ['Equivalent', 'Does the same job its own way'], ['Your own media', 'Your own files']]) {
      const pill = page.locator(`.subpills .pill:has-text("${word}")`).first();
      await pill.click();
      const id = await pill.getAttribute('aria-describedby');
      await page.waitForSelector(`#${id}:visible:has-text("${want}")`, { timeout: 3000 });
      await pill.blur();
    }
  } },
  // A sort leaves the table where it was (the owner, Dec 19: it jumped to the middle of the page): the header stays put on
  // the screen even when the page scrolls during the reorder (WebKit has no scroll anchoring; here a scroll to the top as
  // the rows move stands in for it), and no column moves sideways with the rows shown.
  { name: 'Analytics: a sort keeps the table where it was', screen: 'status', mock: { usageSeries, machine: { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true, memory: 16 * 2 ** 30 } }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 560 });
    await page.clock.install();
    await page.reload();
    await page.click('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    await page.clock.runFor(65000);
    await page.waitForSelector('#antApps .anttable tbody tr', { timeout: 5000 });
    await page.evaluate(() => document.querySelector('#antApps .anttable').scrollIntoView({ block: 'center' }));
    if (await page.evaluate(() => document.querySelector('main').scrollTop) < 100) throw new Error('the table not below the fold: the check proves nothing');
    if (await page.evaluate(() => getComputedStyle(document.querySelector('#antApps .anttable')).tableLayout) !== 'fixed') throw new Error('columns sized by the rows shown');
    const where = () => page.evaluate(() => ({ top: Math.round(document.querySelector('#antApps thead').getBoundingClientRect().top), cols: [...document.querySelectorAll('#antApps thead th')].map((t) => Math.round(t.getBoundingClientRect().left)).join(',') }));
    const was = await where();
    for (const k of [3, 3, 2, 1, 4]) {
      await page.evaluate(() => { const m = document.querySelector('main'); const o = new MutationObserver(() => { o.disconnect(); m.scrollTop = 0; }); o.observe(document.querySelector('#antApps tbody'), { childList: true, subtree: true }); });
      await page.click(`#antApps th:nth-child(${k}) .antsort`);
      await page.waitForTimeout(150);
      const now = await where();
      if (Math.abs(now.top - was.top) > 1) throw new Error(`the table moved on a sort: header at ${now.top}px, was ${was.top}px`);
      if (now.cols !== was.cols) throw new Error(`a column moved on a sort: ${now.cols}, was ${was.cols}`);
    }
  } },
  // Analytics' Recent (Home audit A1): no column of nothing before any app has a line to draw; once they have, each row
  // has its line. An app using no memory has no sliver of a bar (A3).
  // UI PR 5 (the owner, Dec 18): no unlabelled Recent line in the table, at first or after readings; no memory is no bar.
  { name: 'Analytics: no Recent column, and no memory is no bar', screen: 'status', mock: { usageSeries, machine: { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true, memory: 16 * 2 ** 30 } }, run: async (page) => {
    await page.clock.install();
    await page.reload();
    await page.click('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    await page.waitForSelector('#antApps .anttable tbody tr', { timeout: 5000 });
    const zero = await page.$$eval('#antApps tbody tr', (rs) => rs.filter((r) => /\b0 MB\b/.test(r.textContent)).map((r) => r.querySelector('.antbar span').style.width));
    if (zero.some((w) => w !== '0%')) throw new Error('a bar for no memory: ' + zero.join(', '));
    await page.clock.runFor(65000);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    const heads = await page.$$eval('#antApps thead th', (ths) => ths.map((t) => t.textContent.replace(/[↓↑]/g, '').trim()).filter(Boolean));
    if (heads.join() !== 'App,Memory,CPU,Disk,Open') throw new Error('the columns: ' + heads.join(', '));
    if (await page.locator('#antApps .spark, #antCpu .spark, #antMem .spark').count()) throw new Error('a sparkline left in a card or the table');
    for (const id of ['antCpu', 'antMem']) if (!(await page.locator(`#${id} .antmeter`).count())) throw new Error(`no bar in ${id}`);
    if ((await page.textContent('#antMem .anthead .muted')).trim() !== '16 GB') throw new Error('the memory it has: ' + await page.textContent('#antMem .anthead'));
    if ((await page.textContent('#antTime h2')).trim() !== 'Since launch') throw new Error('the chart says ' + await page.textContent('#antTime h2'));
    if (!/^\d+\.\d%$/.test((await page.textContent('#antApps tbody tr td:nth-child(3)')).trim())) throw new Error('CPU not to a tenth');
  } },
  // A helper no app lists (Immich's machine learning) is Immich's, in its memory and its processor alike, and Immich's
  // disk is its photos and its database's volume, not a dash.
  { name: 'Analytics: Immich is one row, with its helper, its photos and its volumes', screen: 'status', mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antApps tbody tr[data-app="immich-server"]', { timeout: 8000 });
    if (await page.locator('#antApps tbody tr[data-app="immich-machine-learning"]').count()) throw new Error('Immich machine learning is its own row');
    const disk = (await page.textContent('#antApps tbody tr[data-app="immich-server"] td:nth-child(4)')).trim();
    if (disk !== '584 GB') throw new Error('Immich on disk: ' + disk);
    if (!/Immich/.test(await page.textContent('#antMem .antwho'))) throw new Error('the top app for memory: ' + await page.textContent('#antMem .antwho'));
  } },
  // Sort by any column, a dash last either way, kept for the next visit (in the window, never .env).
  { name: 'Analytics: the Apps table sorts by each column, dashes last, and keeps it', screen: 'status', mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antApps tbody tr', { timeout: 8000 });
    const col = (n) => page.$$eval(`#antApps tbody td:nth-child(${n})`, (ts) => ts.map((t) => t.textContent.trim()));
    const bytes = (t) => t === '—' ? null : parseFloat(t) * (/TB/.test(t) ? 1e6 : /GB/.test(t) ? 1e3 : /KB/.test(t) ? 1e-3 : 1);
    await page.click('#antApps th button:has-text("Disk")');
    let d = await col(4);
    if (d.at(-1) !== '—' || d.indexOf('—') !== d.length - d.filter((x) => x === '—').length) throw new Error('a dash before a figure, heaviest first: ' + d.join(', '));
    const nums = d.filter((x) => x !== '—').map(bytes);
    if (nums.some((n, i) => i && n > nums[i - 1])) throw new Error('Disk not heaviest first: ' + d.join(', '));
    await page.click('#antApps th button:has-text("Disk")');
    d = await col(4);
    if (d.at(-1) !== '—') throw new Error('lightest first puts a dash ahead: ' + d.join(', '));
    if ((await page.getAttribute('#antApps th:nth-child(4)', 'aria-sort')) !== 'ascending') throw new Error('the header does not say the order');
    await page.click('#antApps th button:has-text("CPU")');
    const c = (await col(3)).map(parseFloat);
    if (c.some((n, i) => i && n > c[i - 1])) throw new Error('CPU not busiest first: ' + c.join(', '));
    const kept = await page.evaluate(() => localStorage.getItem('homelab.analyticsSort'));
    if (!/"cpu"/.test(kept || '')) throw new Error('the order is not kept: ' + kept);
    await page.click('#statusSide button[data-key="overview"]');
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antApps th[aria-sort="descending"] button:has-text("CPU")', { timeout: 5000 });
    const env = await page.evaluate(() => JSON.stringify(window.__MOCK.saved || {}));
    if (/analyticsSort|cpu/.test(env)) throw new Error('the order went into Settings: ' + env);
  } },
  // Category and search narrow the table to every match (no top 10), with what they add up to.
  { name: 'Analytics: Category and Search narrow the table and say what it adds up to', screen: 'status', mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antApps tbody tr', { timeout: 8000 });
    if (await page.locator('#antSubtotal').count()) throw new Error('a subtotal with nothing picked');
    const media = await page.$eval('#antCat', (s) => [...s.options].find((o) => /^Media$/.test(o.textContent))?.value);
    if (!media) throw new Error('no Media in Category: ' + await page.$eval('#antCat', (s) => [...s.options].map((o) => o.textContent).join(', ')));
    await page.selectOption('#antCat', media);
    const apps = await page.$$eval('#antApps tbody tr', (rs) => rs.map((r) => r.dataset.app));
    if (!apps.length || apps.some((a) => !['jellyfin', 'immich-server', 'navidrome'].includes(a))) throw new Error('Media shows ' + apps.join(', '));
    const sub = await page.textContent('#antSubtotal');
    if (!new RegExp(`^Media · ${apps.length} apps? · [\\d.]+ (MB|GB)( · [\\d.]+ (MB|GB|TB))?$`).test(sub)) throw new Error('the subtotal: ' + sub);
    await page.selectOption('#antCat', '');
    await page.fill('#antFind', 'vault');
    await page.waitForFunction(() => document.querySelectorAll('#antApps tbody tr').length === 1, null, { timeout: 3000 });
    if (!/^1 app · /.test(await page.textContent('#antSubtotal'))) throw new Error('the subtotal for a search: ' + await page.textContent('#antSubtotal'));
    await page.fill('#antFind', 'zzz');
    await page.waitForSelector('#antApps .antwait:text-is("No match")', { timeout: 3000 });
    if (await page.locator('#antApps .antall').count()) throw new Error('Show all with a search');
  } },
  // A drive getting full is in its colour on Analytics as on Home: the figure, the word and the bar.
  { name: 'Analytics: Drives getting full in yellow, as Home says it', screen: 'status', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antDisk .antfig.warn', { timeout: 8000 });
    if ((await page.textContent('#antDisk .diskfull')).trim() !== 'Getting full') throw new Error('the word: ' + await page.textContent('#antDisk .antline'));
    if (!(await page.locator('#antDisk .antmeter.warn').count())) throw new Error('the bar is not in its warning colour');
    for (const k of ['apps', 'photos']) if (!(await page.locator(`#antDisk .antlegend .${k}`).count())) throw new Error('no ' + k + ' in the bar');
  } },
  // Analytics (the owner, Nov 25): second in Status' menu; Processor, Memory and Drives drawn in every state (a dash before
  // the first read), the timeline once samples come, and each app's use heaviest first, 8 then Show all.
  { name: "On an iPad with its sidebar, Analytics' cards and a category's apps are three across, nothing cut", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries }, run: async (page) => {
    for (const [width, height] of [[1000, 690], [1180, 820]]) {
      await page.setViewportSize({ width, height });
      for (const [part, sel] of [['analytics', '.anttiles > .card'], ['media', '.cattiles:first-of-type > li']]) {
        await toStatusPart(page, part);
        await page.waitForSelector('#statusPart ' + sel, { timeout: 5000 });
        const lefts = await page.$$eval('#statusPart ' + sel, (l) => l.map((e) => Math.round(e.getBoundingClientRect().left)));
        if (new Set(lefts).size !== 3) throw new Error(`${part} at ${width}px: ${new Set(lefts).size} across`);
        const cut = await page.$$eval(`#statusPart ${sel} :is(.antfig, .catname, .antline)`, (l) => l.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
        if (cut.length) throw new Error(`${part} at ${width}px, cut: ${cut.join(' | ')}`);
        await assertCleanLayout(page, { root: '#status' });
      }
    }
  } },
  { name: 'Status: Analytics has its three cards before and after a read, and each app heaviest first', screen: 'status', mock: { usageSeries }, run: async (page) => {
    // The page's clock, from a fresh load: Status samples by it.
    await page.clock.install();
    await page.reload();
    await page.waitForSelector('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    const keys = await page.$$eval('#statusSide .finmenuitem', (bs) => bs.map((b) => b.dataset.key));
    if (keys[2] !== 'analytics') throw new Error('the menu: ' + keys.join(', '));
    await page.click('#statusSide button[data-key="analytics"]');
    await page.waitForSelector('#statusPart .antpage h1:text-is("Analytics")', { timeout: 5000 });
    for (const id of ['antCpu', 'antMem', 'antDisk', 'antApps']) if (!(await page.isVisible('#' + id))) throw new Error(`no ${id}`);
    // The timeline once samples come: no card for it before.
    if (await page.locator('#antTime').count()) throw new Error('a timeline card before any samples');
    const tops = await page.$$eval('.anttiles > .card', (cs) => cs.map((c) => [Math.round(c.getBoundingClientRect().top), Math.round(c.getBoundingClientRect().height)]));
    if (new Set(tops.map((t) => t.join())).size !== 1) throw new Error('the three cards differ in place or height: ' + JSON.stringify(tops));
    // Looked at, the figures move as a monitor's do (the owner, Dec 29); on Home, half as often.
    const asked = async (ms) => { const n = () => page.evaluate(() => window.__MOCK.usageAt ?? -1), was = await n(); for (let t = 0; t < ms; t += 5000) await page.clock.runFor(5000); return await n() - was; };
    const looked = await asked(65000);
    if (looked < 11 || looked > 14) throw new Error(`read ${looked} times in 65 seconds, not every 5`);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    // A minute since it opened: that minute once, then Now, not the same time over and over.
    const ticks = await page.$$eval('.antimeline.cpu .antticks span', (ss) => ss.map((s) => s.textContent));
    if (ticks[ticks.length - 1] !== 'Now' || new Set(ticks).size !== ticks.length) throw new Error('the times under the chart: ' + ticks.join(', '));
    const mem = await page.$$eval('#antApps tbody tr', (rs) => rs.map((r) => r.querySelector('.antmem').textContent));
    const bytes = (t) => parseFloat(t) * (/GB/.test(t) ? 1e3 : 1);
    for (let i = 1; i < mem.length; i++) if (bytes(mem[i]) > bytes(mem[i - 1])) throw new Error('not heaviest first: ' + mem.join(', '));
    if (!/\d/.test(await page.textContent('#antCpu .antfig'))) throw new Error('no processor figure after a read');
    await page.click('#statusSide button[data-key="overview"]');
    await page.waitForSelector(homeRows, { state: 'visible', timeout: 5000 });
    const home = await asked(60000);
    if (home < 5 || home > 7) throw new Error(`Home read ${home} times in a minute, not every 10 seconds`);
  } },
  // Analytics on the web page (the owner, Nov 26: it "breaks on the web page"): Usage is a phone call, so the figures
  // and each app's use come every 5 seconds as on the computer, not a dash between Status' minutely reads.
  { name: "The web page's Analytics: the processor and each app's use, read while it is looked at", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries }, run: async (page) => {
    await page.setViewportSize({ width: 1100, height: 760 });
    await page.clock.install();
    await page.reload();
    await page.waitForSelector('#statusSide button[data-key="analytics"]', { state: 'visible', timeout: 5000 });
    await page.click('#statusSide button[data-key="analytics"]');
    await page.waitForSelector('#statusPart .antpage h1:text-is("Analytics")', { timeout: 5000 });
    await page.clock.runFor(35000);
    await page.waitForSelector('#antApps tbody tr', { timeout: 5000 });
    if (!/\d/.test(await page.textContent('#antCpu .antfig'))) throw new Error('no processor figure');
    const refused = await page.evaluate(() => window.__MOCK.refused || []);
    if (refused.includes('Usage')) throw new Error('the phone was refused Usage');
  } },
  // Memory as the machine's own monitor says it (the owner, Dec 19: Analytics said 1.6 GB of 16 GB in use, the apps'
  // alone, while the Mac used 12.5 GB): the figure is the machine's, the apps' part of it in the bar, the rest beside it;
  // Home's card says the same. A machine that can't tell keeps the apps' sum (the cases above).
  { name: "Analytics: Memory says what the machine uses, the apps' part in its bar", screen: 'status', mock: { usageSeries, machine: { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true, memory: 16 * 2 ** 30, memoryUsed: 12.5 * 2 ** 30 } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antMem .antfig:has-text("12.5")', { timeout: 8000 });
    const fig = (await page.textContent('#antMem .antfig')).replace(/\s+/g, ' ').trim();
    if (fig !== '12.5 GB in use') throw new Error('the figure: ' + fig);
    const apps = await page.getAttribute('#antMem .antmeter > .mem', 'title');
    const rest = await page.getAttribute('#antMem .antmeter > .other', 'title');
    if (!/^Apps · /.test(apps || '') || !/^Everything else · /.test(rest || '')) throw new Error(`the bar's parts: ${apps} | ${rest}`);
    if (!/^78% of memory in use$/.test(await page.getAttribute('#antMem .antmeter', 'aria-label') || '')) throw new Error('its label: ' + await page.getAttribute('#antMem .antmeter', 'aria-label'));
    await toStatusPart(page, 'overview');
    // Home's memory is in what the mark opens, the apps' part on its hover (the owner, Dec 21: no bars on Home).
    const [fine] = await cardSays(page, '#statusMac', true);
    if (!/13 of 16 GB memory$/.test(fine.why)) throw new Error("Home's memory: " + fine.why);
    if (!/^Apps: /.test(await page.getAttribute('.statepop .statewhat .muted > span:last-child', 'title') || '')) throw new Error("the apps' part is not on its hover");
  } },
  { name: "Analytics' Drives split the disk by what takes it, as Settings › Storage; Home says what's used in words", screen: 'status', run: async (page) => {
    const [fine] = await cardSays(page, '#statusMac');
    if (!fine.why.startsWith('582 GB of 994 GB used')) throw new Error("Home's words: " + fine.why);
    if (await page.locator('#statusMac .storagebar, #statusMac .antbar').count()) throw new Error("Home's disk still has a bar");
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antDisk .dlegend', { timeout: 5000 });
    if (await page.locator('#antDisk .antlegend, #antDisk .antmeter').count()) throw new Error('Drives keeps its Apps · Photos · Other bar');
    const names = await page.$$eval('#antDisk .dlegend .dname', (s) => s.map((e) => e.textContent));
    if (names.join('|') !== 'Backups|Apps|macOS and other') throw new Error('Drives legend: ' + names.join('|'));
    if ((await page.$$('#antDisk .storagebar.parts > span:not(.free)')).length !== 3) throw new Error("Drives' parts don't match its legend");
    await assertCleanLayout(page);
  } },
  ...[['MacIntel', 'macOS 26.0', 'macOS and other'], ['Win32', 'Windows 11', 'Windows and other'], ['Linux x86_64', 'Ubuntu 24.04', 'System and other']].map(([platform, os, rest]) => (
    { name: `The web page: Analytics splits the drive as the app does, with ${rest}`, screen: 'status', phone: ['companion', 'can-change'], mock: { platform: 'iPhone', host: { ...host, os } }, run: async (page) => {
      await toStatusPart(page, 'analytics');
      await page.waitForSelector('#antDisk .dlegend', { timeout: 5000 });
      const names = await page.$$eval('#antDisk .dlegend .dname', (s) => s.map((e) => e.textContent));
      if (names.join('|') !== 'Backups|Apps|' + rest) throw new Error(`Drives legend for ${platform}: ` + names.join('|'));
      if (await page.locator('#antDisk .antlegend').count()) throw new Error('the Apps · Photos bar is still there');
      await assertCleanLayout(page);
    } })),
  { name: 'Check now measures what takes each disk too, once, without waiting on it', screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusMac .statebtn');
    await page.evaluate(() => { window.__MOCK.measuredCount = 0; window.__MOCK.measured = window.__MOCK.host.disks.map((d) => ({ ...d, parts: [{ kind: 'apps', name: 'Apps', bytes: 300e9 }] })); });
    await page.click('#checkNow');
    await page.waitForFunction(() => window.__MOCK.measuredCount === 1, null, { timeout: 5000 });
    await page.waitForFunction(() => !document.querySelector('#checkNow').disabled, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.measuredCount) !== 1) throw new Error('measured more than once');
  } },
  { name: "Analytics: Processor says how busy the machine is, the apps' part in its bar", screen: 'status', mock: { usageSeries, machine: { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true, cpuUsed: 61 } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antCpu .antfig:has-text("61")', { timeout: 8000 });
    const fig = (await page.textContent('#antCpu .antfig')).replace(/\s+/g, ' ').trim();
    if (fig !== '61.0% in use') throw new Error('the figure: ' + fig);
    const apps = await page.getAttribute('#antCpu .antmeter > .cpu', 'title');
    const rest = await page.getAttribute('#antCpu .antmeter > .other', 'title');
    if (!/^Apps · /.test(apps || '') || !/^Everything else · /.test(rest || '')) throw new Error(`the bar's parts: ${apps} | ${rest}`);
    if ((await page.getAttribute('#antCpu .antmeter', 'aria-label')) !== '61.0% in use') throw new Error('its label: ' + await page.getAttribute('#antCpu .antmeter', 'aria-label'));
  } },
  { name: "Analytics: Processor gives the apps' sum where the machine's can't be told", screen: 'status', mock: { usageSeries }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antCpu .antmeter > .cpu', { timeout: 8000 });
    if (await page.locator('#antCpu .antmeter > .other').count()) throw new Error('an Everything else part with no machine figure');
  } },
  // All that the homelab runs is one figure (the owner, Dec 24: "one simple Homelab Wizard line instead of a billion"): the
  // engine as the Mac counts it, never the containers on top of it; Jellyfin; the app; its jobs. The parts are a click away.
  { name: "Analytics: the homelab's memory is one figure, and Memory's screen says of what", screen: 'status', mock: { usageSeries, machine: homelabMachine }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antMine', { timeout: 8000 });
    const line = (await page.textContent('#antMem .antline')).trim();
    if (line !== 'Your whole homelab · 11.7 GB') throw new Error('the card: ' + line);
    if (/Top app|Jellyfin|OrbStack/.test(await page.textContent('#antMem'))) throw new Error('the card says more than the one figure');
    if (!/^Your whole homelab · 11\.7 GB$/.test(await page.getAttribute('#antMem .antmeter > .mem', 'title') || '')) throw new Error('its bar');
    await page.click('#antMem .antopen');
    await page.waitForSelector('#antMineParts .antrow', { timeout: 5000 });
    const rows = await page.$$eval('#antMineParts .antrow', (l) => l.map((x) => [x.querySelector('.antappname').textContent, parseFloat(x.querySelector('.antuse').textContent) / (/ MB$/.test(x.querySelector('.antuse').textContent) ? 1024 : 1)]));
    // As the computer's own monitor says it (the owner, Dec 29: 277 MB read as 0.1 GB).
    const self = await page.textContent('#antMineParts li:has(.antappname:text-is("The app itself")) .antuse');
    if (!/^\d{3} MB$/.test(self)) throw new Error('the app itself: ' + self);
    const names = rows.map((r) => r[0]);
    for (const n of ['Your apps', 'OrbStack', 'Jellyfin', 'The app itself', 'Jobs running now']) if (!names.includes(n)) throw new Error('missing ' + n + ' of ' + names);
    const sum = rows.reduce((s, r) => s + r[1], 0);
    if (Math.abs(sum - 11.7) > 0.3) throw new Error(`the parts come to ${sum}, not 11.7`);
    await wholeNames(page);
    if (await page.$('#antUnread')) throw new Error('says something was not read');
    const split = (await page.textContent('#antNow .antkeys')).replace(/\s+/g, ' ');
    if (!/^Your whole homelab11\.70 GBEverything else/.test(split)) throw new Error('the split: ' + split);
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
  } },
  { name: "Analytics: a part of the homelab's memory that can't be read is said, never a 0", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries, machine: { ...homelabMachine, homelab: { parts: homelabMachine.homelab.parts, unread: ['OrbStack'] } } }, run: async (page) => {
    await toStatusPart(page, 'analytics');
    await page.click('#antMem .antopen', { timeout: 8000 });
    await page.waitForSelector('#antUnread', { timeout: 8000 });
    if ((await page.textContent('#antUnread')) !== 'Not read: OrbStack') throw new Error(await page.textContent('#antUnread'));
    const names = await page.$$eval('#antMineParts .antappname', (l) => l.map((x) => x.textContent));
    if (names.includes('OrbStack') || !names.includes('Your apps')) throw new Error('its rows: ' + names);
    await wholeNames(page);
    await assertCleanLayout(page);
  } },
  // A screen each for Processor, Memory and Drives (the owner, Dec 24): folded under Analytics until its arrow is pressed,
  // or a tap on the card. Every figure is of the homelab's own machine, on an iPad too: it said "225.5% of a core" there.
  { name: "Analytics' own screens: folded in the sidebar, opened by the arrow or the card", screen: 'status', mock: { usageSeries, machine: fullMachine, host: { ...host, disks: twoDrives } }, run: async (page) => {
    await page.waitForSelector('#statusSide .sideunder', { timeout: 5000 });
    // Folded and opened, on each computer's look: opened, it sat between Processor and Memory (the owner, Dec 26).
    const beside = async (when) => {
      for (const os of ['os-windows', 'os-linux', 'os-mac']) {
        const off = await page.evaluate((os) => { const h = document.documentElement; h.classList.remove('os-mac', 'os-windows', 'os-linux'); h.classList.add(os); const li = document.querySelector('#statusSide .sidehasunder'); const mid = (e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; }; return Math.abs(mid(li.querySelector('.sideunder .chev')) - mid(li.querySelector('.sidelabel'))); }, os);
        if (off > 1) throw new Error(`${when}, on ${os}, its arrow is ${off}px off its row's middle`);
      }
    };
    await beside('folded');
    if (await page.locator('#statusSide [data-key^="analytics-"]').count()) throw new Error('open before it was asked for');
    if ((await page.getAttribute('#statusSide .sideunder', 'aria-expanded')) !== 'false') throw new Error('its arrow says open');
    await page.click('#statusSide .sideunder');
    const names = await page.$$eval('#statusSide [data-key^="analytics-"]', (b) => b.map((x) => x.textContent.trim()));
    if (names.join() !== 'This month,Processor,Memory,Drives') throw new Error('under it: ' + names);
    await beside('opened');
    if (await page.locator('#statusPart .antpage').isVisible()) throw new Error('the arrow alone changed the page');
    await page.click('#statusSide .sideunder');
    if (await page.locator('#statusSide [data-key^="analytics-"]').count()) throw new Error('the arrow no longer folds it');
    for (const [card, title] of [['#antCpu', 'Processor'], ['#antMem', 'Memory'], ['#antDisk', 'Drives']]) {
      await page.click('#statusSide button[data-key="analytics"]');
      await page.waitForSelector(card + ' .antopen', { timeout: 8000 });
      await page.locator(card).click({ position: { x: 90, y: 130 } });
      await page.waitForSelector(`#statusPart .antpart h1:text-is("${title}")`, { timeout: 5000 });
      if ((await page.textContent('#statusSide .finmenuitem.on')).trim() !== title) throw new Error('the sidebar marks ' + await page.textContent('#statusSide .finmenuitem.on'));
      await page.waitForSelector(title === 'Memory' ? '#antRunning tr[data-app]' : '#antHeaviest .antrow', { timeout: 8000 });
      for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
      await page.setViewportSize({ width: 1280, height: 800 });
    }
    const cards = await page.$$eval('.antdrive h2', (h) => h.map((x) => x.textContent));
    if (cards.join() !== 'Internal disk,Media') throw new Error('the drives: ' + cards);
    if (!/Full in about 3 weeks/.test(await page.textContent('.antdrive:last-child .antline'))) throw new Error("a filling drive doesn't say when it is full");
  } },
  { name: "Analytics on an iPad and iPhone: of the whole processor, never of a core; Memory adds up", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries: usageSeries.map((l) => l.map((x) => ({ ...x, cpu: x.cpu * 1.2 }))), machine: { ...fullMachine, cores: 10 }, host: { ...host, disks: twoDrives } }, run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antCpu .antfig:has-text("in use")', { timeout: 8000 });
    if (/of a core/.test(await page.textContent('#statusPart'))) throw new Error('still of a core');
    if (!(await page.locator('#antMem .antmeter > .mem').count())) throw new Error('Memory has no bar in a browser');
    await page.click('#antMem .antopen');
    await page.waitForSelector('.antpart.mem .antkeys', { timeout: 5000 });
    const parts = await page.$$eval('.antpart.mem .antkeys strong', (l) => l.map((x) => parseFloat(x.textContent)));
    const sum = parts.reduce((a, b) => a + b, 0);
    if (parts.length !== 3 || Math.abs(sum - 16) > 0.2) throw new Error(`Memory's parts are ${parts.join(' + ')}, not 16 GB`);
    await assertCleanLayout(page);
    for (const [w, h] of [[390, 844], [320, 568], [669, 867], [951, 585]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.waitForTimeout(150);
      await assertCleanLayout(page);
    }
  } },
  { name: "Analytics' own screens on a phone, from the menu, and before anything is read", screen: 'status', phone: ['companion', 'can-change'], mock: { usageSeries: [[]] }, run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sideunder');
    await page.click('#statusChips [data-key="analytics-cpu"]');
    await page.waitForSelector('.antpart.cpu .antwait:text-is("Not read yet")', { timeout: 5000 });
    if ((await page.textContent('#statusChips .sidedropbtn')).trim() !== 'Processor') throw new Error('the menu names ' + await page.textContent('#statusChips .sidedropbtn'));
    await assertCleanLayout(page);
  } },
];
