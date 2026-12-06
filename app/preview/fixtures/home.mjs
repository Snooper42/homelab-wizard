// The example homelab: the apps, Setup, Settings, Backups, alerts, the watchdog, updates and history, and the states
// of Home a smoke swaps in.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { addresses, byName, catalog, dayKey, hoursAgo, root, urls, version } from './base.mjs';
// Example state: the baseline running, a few optional apps installed.
const installed = new Set(['speedtest-tracker', 'vikunja', 'dozzle', 'mealie']);
const health = { 'immich-machine-learning': 'starting', 'paperless': 'healthy' };
const apps = catalog.apps
  .filter((a) => a.kind !== 'helper' && (a.kind !== 'optional' || installed.has(a.id)))
  .map((a) => ({
    id: a.id, name: a.name,
    state: a.kind === 'native' ? 'running' : a.id === 'mealie' ? 'stopped' : 'running',
    health: a.kind === 'native' ? 'native' : a.id === 'mealie' ? '' : health[a.id] || 'healthy',
    url: urls[a.id], address: addresses[a.id],
    // Up since the last restart: most for days, a few recreated by updates.
    since: a.id === 'mealie' ? undefined : new Date(Date.now() - (['vikunja', 'speedtest-tracker'].includes(a.id) ? 7.6 : 4 * 24) * 36e5).toISOString(),
    restarts: a.id === 'audiobookshelf' ? 3 : undefined,
    // Updated last night (the image before it is kept a week), or held after a rollback.
    updatedAt: ['vikunja', 'speedtest-tracker'].includes(a.id) ? new Date(Date.now() - 7.6 * 36e5).toISOString() : undefined,
    held: a.id === 'dozzle' || undefined,
    // A public app, reached away from home through the tunnel (its switch shows).
    reach: a.id === 'paperless' ? 'away' : undefined,
  }));
// A week with long lines, as a homelab that needs looking after gets.
const longWeek = { title: 'Homelab this week: 4 things to look at', problems: 4, body: '\u2022 20 of 21 apps well; needs a look: Cloudflare Tunnel (not running)\n\u2022 Watchdog: failing: crowdsec bouncer\n\u2022 Backups: 5 stale (Navidrome, Audiobookshelf, Calibre-Web, Komga, Kavita)\n\u2022 Off-site jobs: Duplicati is not reachable: connection refused\n\u25e6 No restore test yet (Backups \u203a Test a restore)\n\u25e6 Vault export due (Backups \u203a Password export)\n\u2713 Disk space: 73 GB free of 460 GB (15%)\nReplacing $2,656 a year in subscriptions' };
// qBittorrent, running in the VPN's network (media automation is opt-in, so it's added where a check needs it).
const qbit = { id: 'qbittorrent', name: 'qBittorrent', state: 'running', health: 'healthy', url: 'http://localhost:8082' };
const status = { apps, missing: 0, unmatched: 0, savings: 3292, updates: { paused: false, schedule: 'daily at 04:00' } };
// What each app replaces at its price, as Status › Subscriptions reads it: docs/Savings.md's per-app tables.
const savingsRows = readFileSync(join(root, 'docs', 'Savings.md'), 'utf8').split('\n').filter((l) => /^\| \[/.test(l)).flatMap((l) => {
  const c = l.split('|').slice(1, -1).map((x) => x.trim());
  const ids = [...c[0].matchAll(/\[([^\]]+)\]/g)].map((m) => byName[m[1]]).filter(Boolean);
  const num = (x) => Number(String(x).replace(/[$,*]/g, ''));
  return ids.length && c.length >= 7 && !Number.isNaN(num(c[5])) ? [{ apps: ids, replaces: c[2], kind: c[3], monthly: num(c[4]), annual: num(c[5]), condition: c[6].replace(/\[([^\]]+)\]\(<[^>]+>\)/g, '$1') }] : [];
});
// Counted as internal/savings counts it (lane D, D1): each service's dearest row, of equals the later.
{ const best = {}; savingsRows.forEach((r, i) => { if (best[r.replaces] === undefined || r.annual >= savingsRows[best[r.replaces]].annual) best[r.replaces] = i; }); savingsRows.forEach((r, i) => { r.counted = best[r.replaces] === i; }); }
// What docker stats says over a minute: Immich indexing photos, Jellyfin
// streaming, Paperless reading a scan.
const usageSeries = [[162, 18, 9], [148, 22, 31], [171, 19, 12], [139, 25, 8], [155, 21, 6], [176, 17, 24], [151, 23, 7], [164, 20, 11]]
  .map(([ml, jf, pl]) => [{ name: 'immich-machine-learning', cpu: ml, mem: '1.4GiB' }, { name: 'paperless', cpu: pl, mem: '610MiB' }, { name: 'jellyfin', cpu: jf, mem: '420MiB' }, { name: 'vaultwarden', cpu: 0.2, mem: '38MiB' }]
    .sort((a, b) => b.cpu - a.cpu));

// The setup checklist as the engine describes it, with example progress.
const setup = JSON.parse(execFileSync('go', ['run', './cmd/homelab', 'setup', '--json'], { cwd: root }).toString().split('\n')[0]).data;
const done = new Set(['runtime', 'started', 'address', 'adguard', 'cloudflare']);
let blocked = false;
for (const s of setup) {
  if (s.id === 'runtime') s.title = 'OrbStack is running';
  if (done.has(s.id)) { s.state = 'done'; continue; }
  s.state = blocked && s.state === 'waiting' ? 'waiting' : 'todo';
  if (s.id === 'domain') blocked = true;
  if (s.state === 'todo' && /after “/.test(s.detail || '')) s.detail = '';
}

// Settings, grouped as .env.example groups them.
const settings = [];
let section = '', help = [];
for (const line of readFileSync(join(root, '.env.example'), 'utf8').split('\n')) {
  const sec = line.match(/^# --- (.+?) -+$/);
  if (sec) { section = sec[1]; help = []; continue; }
  if (line.startsWith('#')) { help.push(line.replace(/^#\s?/, '')); continue; }
  const kv = line.match(/^([A-Z0-9_]+)=(.*)$/);
  if (kv && section) {
    const secret = /(TOKEN|PASSWORD|SECRET|_KEY|_AUTH)$|AUTHKEY$|HEARTBEAT_URL/.test(kv[1]);
    settings.push({ key: kv[1], section, help: help.join(' '), secret, set: secret ? !/TUNNEL|HEARTBEAT|TAILSCALE|ENROLL/.test(kv[1]) : true, value: secret ? '' : kv[2] });
  }
  help = [];
}

const logs = {
  default: [
    '2026-10-10T08:00:01Z INF Starting server on :3456',
    '2026-10-10T08:00:01Z INF Database migrations are up to date',
    '2026-10-10T08:14:22Z INF GET /api/v1/projects 200 4ms',
    '2026-10-10T08:14:23Z INF GET /api/v1/tasks/all 200 9ms',
    '2026-10-10T09:02:51Z INF POST /api/v1/tasks/12 200 6ms',
  ].join('\n'),
};
// Navidrome's scan with one folder it cannot read: a warning to explain.
const navidromeLog = [
  'time="2026-10-10T03:00:02Z" level=info msg="Starting scan" library=/music',
  'time="2026-10-10T03:00:09Z" level=warning msg="Could not read folder" path=/music/Live error="permission denied"',
  'time="2026-10-10T03:01:47Z" level=info msg="Scan done" songs=2841 elapsed=1m45s',
  'time="2026-10-10T08:12:30Z" level=info msg="HTTP: GET /rest/getAlbumList2" status=200',
].join('\n');
const actionLog = {
  restart: [' Container %s  Restarting', ' Container %s  Started'],
  update: [' %s Pulling', ' %s Pulled', ' Container %s  Recreate', ' Container %s  Recreated', ' Container %s  Started'],
  stop: [' Container %s  Stopping', ' Container %s  Stopped'],
  start: [' Container %s  Starting', ' Container %s  Started'],
};

const host = { os: 'macOS 26.0', machine: 'Mac mini (M4)', runtime: 'OrbStack', scheduler: 'launchd', supported: true, root: '/Users/you/Homelab', rootOK: true, runtimeOK: true, runtimeFound: 'OrbStack, engine 28.4.0', version: readFileSync(join(root, 'VERSION'), 'utf8').trim(),
  disks: [
    { label: 'homelab folder, backups, Jellyfin data', space: '412 GB free of 994 GB (41%)', low: false, free: 412e9, total: 994e9 },
    { label: 'photos, media, downloads', space: '1.6 TB free of 3.6 TB (44%)', low: false, name: 'Hobbies', free: 1.6e12, total: 3.6e12 },
  ] };
const envFor = { vikunja: ['VIKUNJA_PORT', 'VIKUNJA_SECRET'], grocy: ['GROCY_PORT'], karakeep: ['KARAKEEP_PORT', 'KARAKEEP_NEXTAUTH_SECRET'], 'home-assistant': ['HOME_ASSISTANT_PORT'] };

const dumped = [['nginx-proxy-manager', 'Nginx Proxy Manager', 182e3], ['vaultwarden', 'Vaultwarden', 96e3], ['uptime-kuma', 'Uptime Kuma', 3.1e6], ['ntfy', 'ntfy', 24e3], ['navidrome', 'Navidrome', 8.2e6], ['audiobookshelf', 'Audiobookshelf', 2.4e6], ['immich-database', 'Immich database', 61e6], ['paperless-db', 'Paperless database', 14e6], ['moneymatter-db', 'MoneyMatter database', 1.9e6], ['vikunja', 'Vikunja', 410e3]];
const backups = {
  destination: '~/Library/CloudStorage/ProtonDrive-you@proton.me-folder/homelab-backups', destinationOK: true,
  lastRun: hoursAgo(7.4), envCopied: hoursAgo(7.4), stale: 1, paused: 2, restoreDue: false, staleAfterHours: 26,
  restoreTest: { lastTest: hoursAgo(12 * 24), lastSummary: '12 files checked, all the same as now', history: [
    { when: hoursAgo(43 * 24), seconds: 212, passed: true, summary: '12 files checked, all the same as now', job: 'Homelab AppData' },
    { when: hoursAgo(12 * 24), seconds: 187, passed: true, summary: '12 files checked, all the same as now', job: 'Homelab AppData' },
  ] },
  vaultExport: hoursAgo(9 * 24), vaultDue: false,
  copies: [
    ...dumped.map(([id, name, size]) => ({ id, app: id, name, newest: hoursAgo(7.5), size, count: 7, state: 'fresh' })),
    { id: 'mealie', app: 'mealie', name: 'Mealie', newest: hoursAgo(80), size: 640e3, count: 7, state: 'stale' },
    { id: 'komga', app: 'komga', name: 'Komga', newest: hoursAgo(13 * 24), size: 4.6e6, count: 7, state: 'paused', waitingFor: '/Volumes/Hobbies' },
    { id: 'kavita', app: 'kavita', name: 'Kavita', newest: hoursAgo(13 * 24), size: 1.2e6, count: 7, state: 'paused', waitingFor: '/Volumes/Hobbies' },
    { id: 'moneymatter-attachments', app: 'moneymatter', name: 'MoneyMatter (attachments)', volume: true, newest: hoursAgo(7.5), size: 22e6, count: 7, state: 'fresh' },
  ],
  // The last fourteen nights (quality-loop Q4 (a)): every app copied, but Mealie stopped the last three (its copy is 3
  // days old) and Komga and Kavita out of them while they wait for the Hobbies drive.
  nights: Array.from({ length: 14 }, (_, k) => {
    const d = new Date(); d.setDate(d.getDate() - (13 - k));
    const date = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    return { date, apps: { ...Object.fromEntries(dumped.map(([id]) => [id, 'copied'])), mealie: k >= 11 ? 'stopped' : 'copied', moneymatter: 'copied' } };
  }),
};
const duplicatiJobs = [
  ['Homelab AppData', 6.7, '3.311 GiB'], ['Homelab Databases', 7.1, '412 MB'], ['Homelab Infrastructure', 3 * 24, '18.4 MB'],
  ['Homelab Photos', 11, '286 GB'], ['Homelab Secrets', 7.1, '1.20 MB'], ['Homelab Stack Data', 6.6, '96.2 MB'],
].map(([name, h, size]) => ({ id: name, name, lastFinished: hoursAgo(h), nextRun: hoursAgo(h - (h > 24 ? 168 : 24)), size, state: 'ok',
  // What its last run was (Duplicati's metadata): Photos' is the long one.
  ...(name === 'Homelab Photos' ? { took: 2460, holds: '301.2 GB', files: 48211, versions: 9, sources: ['/source/photos/library/', '/source/photos/upload/'] }
    : name === 'Homelab AppData' ? { took: 212, holds: '3.6 GB', files: 18342, versions: 14, sources: ['/source/appdata/'] } : {}) }));
const cliLog = { remove: ['Remove the containers for %s? App data on disk is kept.'], 'update-all': ['These 3 apps have updates: Navidrome, Vikunja, Mealie.', '→ dumping mealie-db first', 'Updated: Navidrome 0.53.3 → 0.54.0.', 'Already up to date: Vikunja, Mealie.'], backup: ['→ dump vaultwarden → recovery-staging/databases/vaultwarden', '✓ vaultwarden: vaultwarden-20261010-091502.sqlite.gz (96 KB)', '✓ immich-database: immich-database-20261010-091503.sql.gz (58.2 MB)', '✓ .env copied and verified'], upgrade: ['Homelab files', '  → 3 change(s) on origin/main:', '  ✓ now at origin/main', 'Start the homelab', '  ✓ nothing to change'], fix: ['Fix it', '  • restart the apps that are unwell, and recreate any that stay unwell: Navidrome', '  ✓ done; homelab doctor checks the rest'], 'restore-test': ['→ asking Duplicati to restore 12 file(s) from "Homelab AppData" into recovery-staging/restore-test', '✓ 12 files checked, all the same as now'], 'restore-test-kopia': ['→ restoring 12 file(s) from Kopia\'s newest snapshot into recovery-staging/restore-test', '✓ 12 files checked, all the same as now'] };
const alerts = [
  { id: 'a1', time: hoursAgo(0.6), topic: 'tunnel-watchdog', title: 'Homelab: recovered', message: 'photos.example.com answering again', tags: ['white_check_mark'] },
  { id: 'a2', time: hoursAgo(1.1), topic: 'tunnel-watchdog', title: 'Homelab: restarted an app that hung', message: 'vikunja\nUnwell on two checks in a row, so the watchdog restarted it (once in 6 hours at most; Settings › Notifications › Restart an app that stops answering turns this off).', tags: ['arrows_counterclockwise'] },
  { id: 'a3', time: hoursAgo(7.9), topic: 'watchtower', title: 'Homelab: apps updated tonight', message: 'Vikunja, Speedtest Tracker' },
];
// The apps above 90% of the memory Docker has, alerted: the three biggest (health.Memory).
const memoryHigh = { used: 7.52 * 2 ** 30, total: 8 * 2 ** 30, since: hoursAgo(0.5), alerted: true, biggest: [
  { id: 'immich-server', name: 'Immich', bytes: 2.5 * 2 ** 30 }, { name: 'someones-own', bytes: 1.2 * 2 ** 30 }, { id: 'paperless', name: 'Paperless-ngx', bytes: 900 * 2 ** 20 }] };
const watchdog = { lastRun: hoursAgo(0.07), checks: 47, failing: [], pending: 0, week: { vikunja: 0.996 },
  days: { vikunja: Object.fromEntries([6, 5, 4, 3, 2, 1, 0].map((n) => [dayKey(n), n === 3 ? [93, 96] : n === 0 ? [40, 40] : [96, 96]])) } };
// The household, for an app's Who uses it.
const people = [
  { username: 'anna', name: 'Anna Smith', email: 'anna@example.com', pocketId: 'p1', added: hoursAgo(24 * 30), removed: '0001-01-01T00:00:00Z' },
  { username: 'ben', name: 'Ben Smith', email: 'ben@example.com', pocketId: 'p2', added: hoursAgo(24 * 20), removed: '0001-01-01T00:00:00Z', apps: ['vikunja', 'mealie'] },
  { username: 'cleo', name: 'Cleo Smith', email: 'cleo@example.com', pocketId: 'p3', added: hoursAgo(24 * 10), removed: '0001-01-01T00:00:00Z', apps: ['immich'] },
];
// What docker stats says of a few apps now.
const usage = [{ name: 'vikunja', cpu: 0.4, mem: '182MiB' }, { name: 'paperless', cpu: 6.1, mem: '610MiB' }, { name: 'vaultwarden', cpu: 0.2, mem: '38MiB' }];
// An app's page as the pictures and checks show it.
// A stand-in for an app's favicon, as the Go side hands it over (a data: URL).
/** A real PNG, one red pixel: a logo the computer found. */
const redDot = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg==';
const sampleIcon = 'data:image/svg+xml;base64,' + Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="14" fill="#2f6fde"/><path d="M9.5 16.5l4.5 4.5 8.5-9" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/></svg>').toString('base64');
// A favicon of one pixel: drawn larger with sharp pixels.
const tinyIcon = 'data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==';
const pageMock = { people, usage, icons: { vikunja: sampleIcon } };
// CrowdSec: bans enforced, and what it caught this week.
const protection = {
  enforced: true, bouncer: "CrowdSec: the proxy's bouncer pulled decisions 6 seconds ago", week: 14, bannedNow: 2,
  recent: [
    { scenario: 'vpatch-CVE-2017-9841', ip: '203.0.113.7', country: 'NL', network: 'Example Hosting B.V.', when: hoursAgo(0.8), banned: true },
    { scenario: 'http-probing', ip: '198.51.100.23', country: 'US', network: 'Example Cloud', when: hoursAgo(2.5), banned: true },
    { scenario: 'http-bad-user-agent', ip: '192.0.2.150', country: 'SG', network: 'Example Transit', when: hoursAgo(19) },
  ],
  // Today's, for the proxy's page: the first two of five (the rest are past MaxToday in this picture).
  today: [
    { scenario: 'vpatch-CVE-2017-9841', ip: '203.0.113.7', country: 'NL', network: 'Example Hosting B.V.', when: hoursAgo(0.8), banned: true },
    { scenario: 'http-probing', ip: '198.51.100.23', country: 'US', network: 'Example Cloud', when: hoursAgo(2.5), banned: true },
  ],
  todayCount: 309,
  // Today's grouped (the owner's Dec 3 picture: 287 of one kind from the house's own network, AppSec's body-size stops),
  // every one counted: seven groups, five shown, two a click away.
  todayGroups: [
    { scenario: 'appsec-native', ips: ['192.168.107.1'], count: 287, last: hoursAgo(0.3) },
    { scenario: 'vpatch-CVE-2017-9841', country: 'NL', network: 'Example Hosting B.V.', ips: ['203.0.113.7'], count: 3, last: hoursAgo(0.8), banned: true },
    { scenario: 'http-probing', country: 'US', network: 'Example Cloud', ips: ['198.51.100.23', '198.51.100.24'], count: 9, last: hoursAgo(2.5), banned: true },
    { scenario: 'http-bad-user-agent', country: 'SG', network: 'Example Transit', ips: ['192.0.2.150'], count: 4, last: hoursAgo(3) },
    { scenario: 'http-sensitive-files', country: 'DE', network: 'Example Net', ips: ['192.0.2.9'], count: 3, last: hoursAgo(4) },
    { scenario: 'http-crawl-non_statics', country: 'FR', network: 'Example Telecom', ips: ['192.0.2.10'], count: 2, last: hoursAgo(5) },
    { scenario: 'http-wordpress-scan', country: 'BR', network: 'Example ISP', ips: ['192.0.2.11'], count: 1, last: hoursAgo(6) },
  ],
};
// Savings recorded nightly: apps added over two months.
const savingsHistory = Array.from({ length: 60 }, (_, i) => ({
  date: new Date(Date.now() - (59 - i) * 864e5).toISOString().slice(0, 10),
  annual: i < 12 ? 2991 : i < 30 ? 3112 : i < 47 ? 3232 : 3292,
}));
// The loans at their rates, and a card carrying a balance (its payment into it), each read to zero as the Go side
// would (the paths drawn straight): for Pay more's figures, worked out in web/src/finances/payoffPlan.ts.
// Wallos running (Status), and the subscriptions it keeps: one in the plan by its brand (Netflix), two to add, one every
// 6 months, one turned off.
const runningToo = (...ids) => ({ ...status, apps: [...status.apps, ...ids.map((id) => ({ id, name: id, state: 'running', health: 'healthy' }))] });
const withWallos = { ...status, apps: [...status.apps, { id: 'wallos', name: 'Wallos', state: 'running', health: 'healthy', url: 'http://localhost:8282' }] };
// The update the last look found (app/updates.go): the files and the app.
const update = { state: 'ready', version: '0.15.0', files: 3, app: true, downloaded: true, notes: ['Backups: copies paused while their apps wait for a drive', 'Settings, organized by category', 'Updates are found by themselves, and take one step'] };
const upgrade = {
  branch: 'main', upstream: 'origin/main', behind: 3, ahead: 0, appChanged: true, settingsChanged: false, version, newVersion: version, checked: hoursAgo(0),
  changes: [
    { hash: '0a51554', subject: 'Status draws the apps at once; their pages\' answers fill in after', when: hoursAgo(2) },
    { hash: '7d9be08', subject: 'Settings › Appearance: theme, accent, contrast, and the tray icon\'s colour', when: hoursAgo(5) },
    { hash: 'e657cb2', subject: 'The watchdog makes a gone app again', when: hoursAgo(6) },
  ],
  notes: ['Status shows your apps straight away.', 'Settings › Appearance: pick the theme, an accent colour, and more contrast.', 'The watchdog rebuilds an app whose container was removed.'],
  previous: { version, commit: '5ab0bff1c2', when: hoursAgo(24 * 6) },
};
const tests = { CLOUDFLARE_API_TOKEN: { key: 'CLOUDFLARE_API_TOKEN', ok: true, message: 'The token can read example.com. It can also manage the tunnel.' } };
// Phones paired with the companion.
const phones = [
  { id: 'a1b2c3', name: 'Anna’s iPhone', canChange: true, finances: 'edit', paired: hoursAgo(24 * 9), lastSeen: hoursAgo(0.2) },
  { id: 'd4e5f6', name: 'Kitchen iPad', canChange: false, paired: hoursAgo(24 * 3), lastSeen: hoursAgo(20) },
];

// What a preview says before anything runs, as the computer words it (cmd/homelab: update --all).
const cliPreview = { 'update-all': ['These 3 apps have updates: Navidrome, Vikunja, Mealie.', 'Their data is copied first, so each update can be undone: Mealie.'] };
const cliSteps = { 'update-all': ['Updating navidrome', 'Updating vikunja', 'Updating mealie'], backup: ["Copying Vaultwarden's database", "Copying Immich's database", 'Copying the settings (.env)'] };
// What was done (internal/history), oldest first by id.
const history = [
  { id: 1, at: hoursAgo(50), kind: 'update', app: 'vikunja', who: 'the nightly update', text: 'Updated Vikunja' },
  { id: 2, at: hoursAgo(26), kind: 'settings', who: 'this computer', text: 'Changed settings: QUIET_HOURS' },
  { id: 3, at: hoursAgo(5), kind: 'heal', app: 'vikunja', who: 'the watchdog', text: 'Restarted Vikunja (no answer): it stopped answering' },
  { id: 4, at: hoursAgo(3), kind: 'stop', app: 'immich', who: "Sam's iPhone", text: 'Stopped Immich' },
  { id: 5, at: hoursAgo(2), kind: 'restart', app: 'vikunja', who: 'this computer', text: 'Restarted Vikunja' },
];
// The computer's record of alerts (internal/history's alerts), newest first: one open and snoozed from a phone,
// one cleared, one from two days ago (past ntfy's 12 hours), and a Finances reminder kept by its plain line.
const alertLog = [
  { id: 4, at: hoursAgo(0.5), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'crowdsec bouncer: no pull for 9 minutes', priority: 4, checks: ['crowdsec bouncer'], snoozedUntil: hoursAgo(-0.5), snoozedBy: "Sam's iPhone" },
  { id: 3, at: hoursAgo(9), topic: 'tunnel-watchdog', title: 'A Finances reminder', priority: 3 },
  { id: 2, at: hoursAgo(14), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'vikunja: not answering', priority: 4, checks: ['vikunja'], clearedAt: hoursAgo(13.6) },
  { id: 1, at: hoursAgo(50), topic: 'watchtower', title: 'Homelab: an update was rolled back', body: 'Navidrome' },
];
// Clicks through the buttons that run commands, against the fake backend
// (node app/preview/shoot.mjs --smoke, or make app-smoke): each must finish
// with its success text and no script error.
// A crash of the background agent yesterday, as LastCrash returns it.
const crashed = { who: 'the background agent', version: '0.9.7-beta', when: new Date(Date.now() - 864e5).toISOString(), doing: 'main.(*homelab).watchdog', file: 'scripts/logs/crash-2026-10-25.log' };
// Mealie stopped by itself at 3:12 this morning, out of memory; Vikunja stopped last night with no reason Docker
// gave (a shutdown, or docker stop by hand). Neither was stopped from the app.
function stoppedByItself() {
  const now = new Date();
  const at = (days, h, m) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, h, m).toISOString();
  return { statusOpen: '', status: { ...status, apps: status.apps.map((a) =>
    a.id === 'mealie' ? { ...a, state: 'stopped', health: '', since: undefined, stoppedAt: at(0, 3, 12), stoppedWhy: 'it ran out of memory' }
      : a.id === 'vikunja' ? { ...a, state: 'stopped', health: '', since: undefined, stoppedAt: at(-1, 21, 40) } : a) } };
}

// Every screen the beautify handoff touches, at the desktop's standard and narrow sizes (both themes, as every smoke
// runs): assertCleanLayout on each, after the screen settles.
// AdGuard Home's page's "Your devices' DNS" (the owner, Nov 30): the house reaching it at the Mac's address, and the
// owner's house that night, where it answered on the Mac and nothing on the home network reached it (OrbStack).
const dnsReached = { lan: '192.168.1.10', lanAnswers: true, here: true };
const dnsUnreached = { lan: '10.0.0.16', lanAnswers: false, here: true, engine: 'OrbStack', problem: 'AdGuard Home answers on this Mac itself, but nothing on your home network reaches it at 10.0.0.16' };
// Storage protections (the owner, Dec 2): the Mac and the media drive both at 10% free, said in yellow on Home.
const fillingDisks = [
  { ...host.disks[0], space: '48 GB free of 460 GB (10%)', free: 48e9, total: 460e9, filling: true, grew: 'Lidarr +2.1 GB' },
  { ...host.disks[1], space: '97 GB free of 931 GB (10%)', free: 97e9, total: 931e9, filling: true, grew: 'TV +12 GB, Music +3.0 GB' },
];
/** A stack you made (All apps › New stack), in the catalog as the computer reads it in (internal/stacks). */
const ownStack = { id: 'cloud', name: 'Cloud', token: '@cloud', apps: ['nextcloud', 'immich-server', 'vaultwarden', 'syncthing'], own: true };
const withOwnStack = { catalog: { ...catalog, presets: [...catalog.presets, ownStack] } };
/** A pasted compose file read (ReadCompose): two apps, and what each asked that was left out. */
const pastedRead = { apps: [
  { id: 'portainer', name: 'Portainer', image: 'portainer/portainer-ce:2.21', port: 9443, category: 'cloud', description: '', volumes: ['/data'], env: {} },
  { id: 'paperless-db-2', name: 'Paperless db', image: 'postgres:16', port: 0, category: 'cloud', description: '', volumes: [], env: { POSTGRES_PASSWORD: 'x' } },
], left: ['Paperless db: named paperless-db-2 (paperless-db is taken)', 'Portainer: privileged left out', 'Portainer: the Docker socket left out', "Portainer: the host's network left out"] };

export { actionLog, alertLog, alerts, apps, backups, blocked, cliLog, cliPreview, cliSteps, crashed, dnsReached, dnsUnreached, done, dumped, duplicatiJobs, envFor, fillingDisks, health, help, history, host, installed, logs, longWeek, memoryHigh, navidromeLog, ownStack, pageMock, pastedRead, people, phones, protection, qbit, redDot, runningToo, sampleIcon, savingsHistory, savingsRows, section, settings, setup, status, stoppedByItself, tests, tinyIcon, update, upgrade, usage, usageSeries, watchdog, withOwnStack, withWallos };
