// The screenshots (node app/preview/shoot.mjs): each screen in its example state.
import { hoursAgo } from './base.mjs';
import { alertLog, backups, host, logs, navidromeLog, pageMock, stoppedByItself, update, usageSeries, watchdog } from './home.mjs';
import { findApp, toStatusPart, underBar } from './steps.mjs';
import { finTab } from './steps-finances.mjs';
import { tidyTab } from './steps-library.mjs';
const shots = [
  { name: 'status', screen: 'status', mock: { statusOpen: '' } },
  // An app stopped by itself: the Apps card names it, with Start, Logs and its page; its category's row says so.
  { name: 'status-stopped', screen: 'status', mock: stoppedByItself() },
  // Status › Subscriptions (the owner, Nov 25): each app beside the paid service it replaces, at its price.
  { name: 'status-subscriptions', screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 }); await page.waitForSelector('#subNow .subrow', { timeout: 5000 }); } },
  // Analytics (the owner's web-analytics pictures): a few minutes of samples, on the page's clock.
  { name: 'status-analytics', screen: 'status', clock: true, mock: { usageSeries }, before: async (page) => {
    await page.click('#statusSide button[data-key="analytics"]', { timeout: 5000 });
    await page.clock.runFor(185000);
    await page.waitForSelector('#statusPart .antimeline', { timeout: 5000 });
  } },
  // The same page on the phone's page, narrow: Status' menu as chips, the tiles two across.
  { name: 'status-category-phone', screen: 'status', phone: ['companion', 'can-change'], before: async (page) => { await toStatusPart(page, 'media'); await page.waitForSelector('#statusPart .cattile', { timeout: 5000 }); } },
  // An app you could add has a page of its own, as an installed app's (the owner, Nov 25).
  { name: 'status-add', screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="media"]', { timeout: 5000 }); await page.click('#statusPart .cattile[data-app="kavita"] .catname'); await page.waitForSelector('#storePlan #plan .planLead', { timeout: 5000 }); } },
  // Before it's installed, its note: what it does, the day to day, what it works with, setting it up (Kopia); what it can
  // replace, at its price (Tandoor).
  { name: 'status-add-guide', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.fill('#statusPart .catfind input', 'kopia'); await page.click('#statusPart .cattile.toadd[data-app="kopia"] .catname', { timeout: 5000 }); await page.waitForSelector('#storeNotes .storedocs', { timeout: 5000 }); } },
  { name: 'status-add-saves', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.fill('#statusPart .catfind input', 'tandoor'); await page.click('#statusPart .cattile.toadd[data-app="tandoor"] .catname', { timeout: 5000 }); await page.waitForSelector('#storeNotes .storesaves', { timeout: 5000 }); } },
  { name: 'status-add-set', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.click('#statusPart .cattile.set[data-set="household"] .catname', { timeout: 5000 }); await page.waitForSelector('#storePlan #plan .planLead', { timeout: 5000 }); } },
  { name: 'status-find', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.waitForSelector('#statusPart .cattile.set', { timeout: 5000 }); } },
  // A category's page (the owner's computer-category pictures): its apps here as tiles, then every app to add.
  { name: 'status-category', screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="media"]', { timeout: 5000 }); await page.waitForSelector('#statusPart .cattile', { timeout: 5000 }); } },
  { name: 'choose', screen: 'status', before: async (page) => { await findApp(page, ''); await page.click('#statusPart .cattile.set[data-set="household"] .catname'); await page.waitForTimeout(500); } },
  // Every app copied every night in this picture, as its 12 of 12 says.
  { name: 'backups', screen: 'backups', mock: { backups: { ...backups, nights: backups.nights.map((n) => ({ ...n, apps: { ...n.apps, mealie: 'copied' } })) }, backupGaps: [{ name: 'The synced Files (Syncthing)', path: '/Users/you/Homelab/data/sync', job: 'Homelab Files', why: 'No backup job yet' }, { name: 'Films, shows and music', path: '/Volumes/Hobbies/media', why: 'Too big for a nightly copy: keep a copy of your own' }] } },
  { name: 'finances', screen: 'finances' },
  { name: 'finances-worth', screen: 'finances', before: async (page) => { await finTab(page, 'Net worth'); await page.waitForTimeout(300); } },
  { name: 'finances-pay', screen: 'finances', before: async (page) => { await finTab(page, 'Pay'); await page.waitForTimeout(300); } },
  { name: 'setup', screen: 'setup' },
  { name: 'firstrun', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: true, runtimeHint: 'open OrbStack (open -a OrbStack) and turn on Settings > General > Start at login', rootOK: false, root: '', disks: [], kit: true, newRoot: '/Users/you/Homelab' } } },
  { name: 'update', screen: 'status', mock: { update } },
  { name: 'settings', screen: 'settings', before: async (page) => { await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 }); await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Test")'); await page.waitForTimeout(500); } },
  // The phone companion (homelab serve): the same screens at phone width.
  { name: 'phone', screen: 'status', phone: ['companion'] },
  { name: 'phone-backups', screen: 'backups', phone: ['companion', 'can-change'] },
  // Settings › Alerts: quiet hours and where alerts go, then every alert sent, Snooze… on the one still failing.
  { name: 'settings-alerts', screen: 'settings', mock: { watchdog: { ...watchdog, failing: [{ name: 'immich', problem: 'not answering', since: hoursAgo(0.3) }] }, alertLog: [{ id: 5, at: hoursAgo(0.3), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'immich: not answering', priority: 4, checks: ['immich'] }, ...alertLog] }, before: async (page) => { await page.click('#settingsNav .pagebtn[data-page="Alerts"]', { timeout: 5000 }); await page.waitForSelector('#alertHistoryCard li'); await page.evaluate(() => document.getElementById('alertHistoryCard').scrollIntoView({ block: 'start' })); } },
  { name: 'phones', screen: 'settings', before: async (page) => { await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 }); await page.click('#pairPhone'); await page.waitForSelector('#pairing img'); } },
  // An app's page, its log explained by the AI on this machine.
  { name: 'page', screen: 'app:vikunja', mock: { ...pageMock, explainer: 'llama3.2:latest', explained: { vikunja: 'Vikunja started cleanly, its database is up to date, and every recent request worked (HTTP 200). Nothing to do.' } }, before: async (page) => {
    await page.click('#appLog button:has-text("Explain this")', { timeout: 5000 });
    await page.waitForSelector('#appLog .explained .answer', { timeout: 5000 });
  } },
  // An app's log on its page, a warning tinted, explained by the AI on this machine.
  { name: 'logs', screen: 'app:navidrome', mock: { ...pageMock, explainer: 'llama3.2:latest', logs: { ...logs, navidrome: navidromeLog }, explained: { navidrome: 'Navidrome is running, but one folder of the music library could not be read: /music/Live is not readable by the app. Every other folder was scanned (2,841 songs). To fix it, give the app read access to that folder, then Rescan in Navidrome.' } }, before: async (page) => {
    await page.click('#appLog button:has-text("Explain this")', { timeout: 5000 });
    await page.waitForSelector('#appLog .explained .answer', { timeout: 5000 });
  } },
  // Library's front page: the libraries as Home lists its apps, the drive split by library, the folded lines.
  { name: 'tidy', screen: 'tidy' },
  // Movies' tab: its Space card beside Genres, the two-up row Tidy Up's look lines up with Finances' (L4).
  { name: 'tidy-movies', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Movies'); await page.waitForSelector('#tidy .tidyspace', { timeout: 5000 }); await underBar(page, '#tidy .tidyshrink'); } },
  // A library's Genres on its own page (the front page has no chart).
  { name: 'tidy-genres', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Books'); await page.waitForSelector('#tidy .tidygenres', { timeout: 5000 }); } },
  // Music: its five steps in one bar, its folds, and its albums.
  { name: 'tidy-music', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Music'); await page.waitForSelector('#tidy .tidyswap', { timeout: 5000 }); } },
];

export { shots };
