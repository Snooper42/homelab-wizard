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
    // The image it runs: a pinned tag says its version; "latest" says it with the image's short ID.
    ...(a.kind === 'native' ? {} : a.id === 'vikunja' ? { image: 'vikunja/vikunja:0.24.6', imageId: '3f2a91c0d8e4' } : { image: `example/${a.id}:latest`, imageId: '0c1d2e3f4a5b' }),
    // A public app, reached away from home through the tunnel (its switch shows).
    reach: a.id === 'paperless' ? 'away' : undefined,
  }));
// A week with long lines, as a homelab that needs looking after gets.
const longWeek = { title: 'Homelab this week: 4 things to look at', problems: 4, body: '\u2022 20 of 21 apps well; needs a look: Cloudflare Tunnel (not running)\n\u2022 Watchdog: failing: crowdsec bouncer\n\u2022 Backups: 5 stale (Navidrome, Audiobookshelf, Calibre-Web, Komga, Kavita)\n\u2022 Off-site jobs: Duplicati is not reachable: connection refused\n\u25e6 No restore test yet (Backups \u203a Test a restore)\n\u25e6 Vault export due (Backups \u203a Password export)\n\u2713 Disk space: 73 GB free of 460 GB (15%)\nReplacing $2,656 a year in subscriptions' };
// qBittorrent, running in the VPN's network (media automation is opt-in, so it's added where a check needs it).
const qbit = { id: 'qbittorrent', name: 'qBittorrent', state: 'running', health: 'healthy', url: 'http://localhost:8082' };
const status = { apps, missing: 0, unmatched: 0, savings: 3292, updates: { paused: false, schedule: 'daily at 04:00' } };
// Two containers that aren't the homelab's: one with a logo here (none for the first), as detect finds them.
const otherContainers = [
  { name: 'garden-bot', image: 'ghcr.io/example/garden-bot:1.4', state: 'running', since: new Date(Date.now() - 72 * 36e5).toISOString() },
  { name: 'portainer', image: 'portainer/portainer-ce:latest', state: 'running', since: new Date(Date.now() - 5 * 36e5).toISOString() },
];
// Addresses the household watches: a router that answers, a site that doesn't.
const ownAddresses = [
  { name: 'My router', address: '192.168.1.1', state: 'running', watched: true, since: new Date(Date.now() - 72 * 36e5).toISOString(), checked: new Date().toISOString(), ms: 4 },
  { name: 'Family blog', address: 'https://blog.example.com', state: 'silent', wrong: 'no answer in time', watched: true, since: new Date(Date.now() - 3 * 36e5).toISOString(), checked: new Date().toISOString() },
];
// What each app replaces at its price, as Status › Subscriptions reads it: docs/Savings.md's per-app tables.
const savingsRows = readFileSync(join(root, 'docs', 'Savings.md'), 'utf8').split('\n').filter((l) => /^\| \[/.test(l)).flatMap((l) => {
  const c = l.split('|').slice(1, -1).map((x) => x.trim());
  const ids = [...c[0].matchAll(/\[([^\]]+)\]/g)].map((m) => byName[m[1]]).filter(Boolean);
  const num = (x) => Number(String(x).replace(/[$,*]/g, ''));
  return ids.length && c.length >= 7 && !Number.isNaN(num(c[5])) ? [{ apps: ids, replaces: c[2], kind: c[3], monthly: num(c[4]), annual: num(c[5]), condition: c[6].replace(/\[([^\]]+)\]\(<[^>]+>\)/g, '$1') }] : [];
});
// Counted as internal/savings counts it (lane D, D1): each service's dearest row, of equals the later.
{ const best = {}; savingsRows.forEach((r, i) => { if (best[r.replaces] === undefined || r.annual >= savingsRows[best[r.replaces]].annual) best[r.replaces] = i; }); savingsRows.forEach((r, i) => { r.counted = best[r.replaces] === i; }); }
// The free programs on this computer, as internal/savings reads docs/Free Software.md: three installed.
const freeSoftware = readFileSync(join(root, 'docs', 'Free Software.md'), 'utf8').split('\n').filter((l) => /^\|/.test(l)).flatMap((l) => {
  const c = l.split('|').slice(1, -1).map((x) => x.trim()), num = (x) => Number(String(x).replace(/[$,†\s]/g, ''));
  if (c.length !== 5 || !num(c[3])) return [];
  const apps = [...c[4].matchAll(/\[([^\]]+)\]\((https:[^)]+)\)/g)].map((m) => ({ name: m[1], url: m[2], here: ['FreeCAD', 'ONLYOFFICE', 'Blender'].includes(m[1]) }));
  return [{ replaces: c[0], group: c[1], monthly: num(c[2]), annual: num(c[3]), apps, used: apps.some((a) => a.here) }];
});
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
  if (s.id === 'runtime') [s.title, s.do] = ['OrbStack is running', 'Start OrbStack'];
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
    // As internal/settings judges it (IsSecret): by its name, or a placeholder for its value.
    const secret = /(TOKEN|PASSWORD|PASSPHRASE|SECRET|_KEY|_AUTH)$|AUTHKEY$|PRIVATE_KEY|HEARTBEAT_URL/.test(kv[1]) || /^(__REPLACE_ME__|replace-me[\w-]*|change-?me[\w-]*)$/.test(kv[2]);
    // An app to add's own login or key is not in .env until its install asks for it (the VPN key, TorBox's, Soulseek's).
    const asked = /^(PROTONVPN_WIREGUARD_PRIVATE_KEY|TORBOX_API_KEY|HARDCOVER_API_KEY|COMICVINE_API_KEY|SOULSEEK_USER|SOULSEEK_PASSWORD)$/.test(kv[1]);
    settings.push({ key: kv[1], section, help: help.join(' '), secret, set: asked ? false : secret ? !/TUNNEL|HEARTBEAT|TAILSCALE|ENROLL/.test(kv[1]) : true, value: secret || asked ? '' : kv[2] });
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
const actionLog = {
  restart: [' Container %s  Restarting', ' Container %s  Started'],
  update: [' %s Pulling', ' %s Pulled', ' Container %s  Recreate', ' Container %s  Recreated', ' Container %s  Started'],
  stop: [' Container %s  Stopping', ' Container %s  Stopped'],
  start: [' Container %s  Starting', ' Container %s  Started'],
};

const host = { os: 'macOS 26.0', machine: 'Mac mini (M4)', runtime: 'OrbStack', scheduler: 'launchd', supported: true, root: '/Users/you/Homelab', rootOK: true, runtimeOK: true, runtimeFound: 'OrbStack, engine 28.4.0', version: readFileSync(join(root, 'VERSION'), 'utf8').trim(),
  disks: [
    { label: 'homelab folder, backups, Jellyfin data', space: '412 GB free of 994 GB (41%)', low: false, keeps: ['homelab folder', 'backups', 'Jellyfin data'], free: 412e9, total: 994e9,
      parts: [{ kind: 'backups', name: 'Backups', bytes: 35e9 }, { kind: 'apps', name: 'Apps', bytes: 44e9 }] },
    { label: 'photos, media, downloads', space: '1.6 TB free of 3.6 TB (44%)', low: false, name: 'Hobbies', keeps: ['photos', 'media', 'downloads'], free: 1.6e12, total: 3.6e12,
      parts: [{ kind: 'movies', name: 'Movies', bytes: 820e9 }, { kind: 'tv', name: 'TV', bytes: 560e9 }, { kind: 'music', name: 'Music', bytes: 95e9 },
        { kind: 'books', name: 'Books', bytes: 15e9 }, { kind: 'photos', name: 'Photos', bytes: 240e9 }, { kind: 'downloads', name: 'Downloads', bytes: 120e9 }, { kind: 'trash', name: 'Trash', bytes: 84e9 }],
      held: [{ bytes: 32e9, library: true }, { bytes: 52e9 }] },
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
    { id: 'moneymatter-attachments', app: 'moneymatter-backend', name: 'MoneyMatter (attachments)', volume: true, newest: hoursAgo(7.5), size: 22e6, count: 7, state: 'fresh' },
  ],
  // The last fourteen nights (quality-loop Q4 (a)): every app copied, but Mealie stopped the last three (its copy is 3
  // days old) and Komga and Kavita out of them while they wait for the Hobbies drive.
  nights: Array.from({ length: 14 }, (_, k) => {
    const d = new Date(); d.setDate(d.getDate() - (13 - k));
    const date = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    return { date, apps: { ...Object.fromEntries(dumped.map(([id]) => [id, 'copied'])), mealie: k >= 11 ? 'stopped' : 'copied', 'moneymatter-backend': 'copied' } };
  }),
};
// What roll backs set aside; Vikunja's was cut short.
const asides = [
  { app: 'vikunja', name: 'Vikunja', id: '20261231-053100', when: hoursAgo(20), size: 31e6, needed: true },
  { app: 'memos', name: 'Memos', id: '20261230-053100', when: hoursAgo(44), size: 240 * 1024 ** 2 },
  { app: 'ntfy', name: 'ntfy', id: '20261202-053100', when: hoursAgo(30 * 24), size: 24e3 },
];
// The library's second copy: not set up, made last night, being made, and waiting for an answer.
const copyOff = { on: false, connected: false, folders: [], library: 'Hobbies', running: false,
  choices: [['audiobooks', 108e9], ['comics', 49e9], ['movies', 0], ['music', 135e9], ['tv', 7.3e9]].map(([name, size]) => ({ name, size })),
  drives: [{ path: '/', name: '', internal: true, free: 212e9, total: 994e9 }, { path: '/Volumes/Spare', name: 'Spare', free: 1.6e12, total: 2e12 }] };
const copyOn = { ...copyOff, on: true, connected: true, drive: 'Spare', to: '/Volumes/Spare/Homelab second copy', folders: ['comics', 'music', 'tv'],
  drives: [copyOff.drives[0], { ...copyOff.drives[1], has: true }], last: { at: hoursAgo(5), files: 14210, size: 191e9, copied: 12, moved: 3, setBy: 1 } };
const copyDoing = { ...copyOn, running: true, doing: { beat: hoursAgo(0), folder: 'music', done: 48e9, total: 191e9 } };
const copyHeld = { ...copyOn, last: { ...copyOn.last, held: [{ folder: 'music', files: 3120 }], skipped: ['tv'], failed: 2, named: [{ path: 'comics/Saga/01.cbz', why: 'input/output error' }] } };
const duplicatiJobs = [
  ['Homelab AppData', 6.7, '3.311 GiB'], ['Homelab Databases', 7.1, '412 MB'], ['Homelab Infrastructure', 3 * 24, '18.4 MB'],
  ['Homelab Photos', 11, '286 GB'], ['Homelab Secrets', 7.1, '1.20 MB'], ['Homelab Stack Data', 6.6, '96.2 MB'],
].map(([name, h, size]) => ({ id: name, name, lastFinished: hoursAgo(h), nextRun: hoursAgo(h - (h > 24 ? 168 : 24)), size, state: 'ok',
  // What its last run was (Duplicati's metadata): Photos' is the long one.
  ...(name === 'Homelab Photos' ? { took: 2460, holds: '301.2 GB', files: 48211, versions: 9, sources: ['/source/photos/library/', '/source/photos/upload/'] }
    : name === 'Homelab AppData' ? { took: 212, holds: '3.6 GB', files: 18342, versions: 14, sources: ['/source/appdata/'] } : {}) }));
const cliLog = { cleanup: ['Clean up', '  • remove container decypharr (cy01/blackhole:latest; the homelab runs decypharr)', '  ✓ removed 1 container(s)'], remove: ['Remove the containers for %s? App data on disk is kept.'], 'update-all': ['These 3 apps have updates: Navidrome, Vikunja, Mealie.', '→ dumping mealie-db first', 'Updated: Navidrome 0.53.3 → 0.54.0.', 'Already up to date: Vikunja, Mealie.'], backup: ['→ dump vaultwarden → recovery-staging/databases/vaultwarden', '✓ vaultwarden: vaultwarden-20261010-091502.sqlite.gz (96 KB)', '✓ immich-database: immich-database-20261010-091503.sql.gz (58.2 MB)', '✓ .env copied and verified'], upgrade: ['Homelab files', '  → 3 change(s) on origin/main:', '  ✓ now at origin/main', 'Start the homelab', '  ✓ nothing to change'], fix: ['Fix it', '  • restart the apps that are unwell, and recreate any that stay unwell: Navidrome', '  ✓ done; homelab doctor checks the rest'], 'restore-test': ['→ asking Duplicati to restore 12 file(s) from "Homelab AppData" into recovery-staging/restore-test', '✓ 12 files checked, all the same as now'], 'restore-test-kopia': ['→ restoring 12 file(s) from Kopia\'s newest snapshot into recovery-staging/restore-test', '✓ 12 files checked, all the same as now'] };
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
  library: 1200,
}));
// The loans at their rates, and a card carrying a balance (its payment into it), each read to zero as the Go side
// would (the paths drawn straight): for Pay more's figures, worked out in web/src/finances/payoffPlan.ts.
// Wallos running (Status), and the subscriptions it keeps: one in the plan by its brand (Netflix), two to add, one every
// 6 months, one turned off.
// Optional apps added running, by id: their catalog names, and an address as the real status gives one
// (CouchDB's on the tailnet only).
const tooAddresses = { syncthing: 'http://localhost:8384', decypharr: 'http://localhost:8283', couchdb: 'https://homelab.tail1234.ts.net:5984' };
const runningToo = (...ids) => ({ ...status, apps: [...status.apps, ...ids.map((id) => ({
  id, name: catalog.apps.find((a) => a.id === id)?.name || id, state: 'running', health: 'healthy',
  ...(tooAddresses[id] ? { url: tooAddresses[id], address: tooAddresses[id] } : {}) }))] });
const withWallos = { ...status, apps: [...status.apps, { id: 'wallos', name: 'Wallos', state: 'running', health: 'healthy', url: 'http://localhost:8282' }] };
// The update the last look found (app/updates.go): the files and the app.
const update = { state: 'ready', version: '0.15.0', files: 3, app: true, downloaded: true, notes: ['Backups: copies paused while their apps wait for a drive', 'Settings, organized by category', 'Updates are found by themselves, and take one step'],
  news: [
    { kind: 'new', title: 'Look around before you pair', text: 'The iPhone and iPad app opens a sample homelab, every page filled with made-up data.' },
    { kind: 'new', title: 'Add an app from the iPhone and iPad', text: 'What it does, the settings it needs, then Install, step by step.' },
    { kind: 'improved', title: 'Settings, organized by category', text: 'Each page holds one thing, with its mark in a colour of its own.' },
    { kind: 'improved', text: 'Updates are found by themselves, and take one step.' },
    { kind: 'fixed', title: 'Backups to Proton Drive finish again', text: 'Copies pause while their apps wait for a drive, and go on by themselves.' },
  ] };
// The last update that went in, a while ago: read again from Settings › This Mac.
const lastUpdate = { version: '0.14.0', at: hoursAgo(70), notes: update.notes, news: update.news };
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
  { id: 4, at: hoursAgo(0.5), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'crowdsec bouncer: no pull for 9 minutes', priority: 4, checks: ['crowdsec bouncer'], snoozedUntil: hoursAgo(-6), snoozedBy: "Sam's iPhone" },
  { id: 3, at: hoursAgo(9), topic: 'tunnel-watchdog', title: 'A Finances reminder', priority: 3 },
  { id: 2, at: hoursAgo(14), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'vikunja: not answering', priority: 4, checks: ['vikunja'], clearedAt: hoursAgo(13.6) },
  { id: 1, at: hoursAgo(50), topic: 'watchtower', title: 'Homelab: an update was rolled back', body: 'Navidrome' },
];
// Alerts as the homelab words them, for Settings › Alerts' history: a watchdog failure naming an app with the
// CLI's hint, a crash with its output, a night that updated many apps, a recovery, and a reminder.
const alertLogRich = [
  { id: 16, at: hoursAgo(0.3), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'mealie: keeps restarting (homelab logs mealie says why)', priority: 4, checks: ['mealie'] },
  { id: 15, at: hoursAgo(1), topic: 'tunnel-watchdog', title: 'Homelab: recovered', body: 'photos.example.com answering again', priority: 3 },
  { id: 14, at: hoursAgo(3), topic: 'tunnel-watchdog', title: 'Homelab: the background agent stopped', body: 'The background agent crashed while watching the apps.\npanic: runtime error: index out of range [3] with length 3\n\ngoroutine 1 [running]:\n  main.(*homelab).watchdog(0xc000120000)\n  \t/build/cmd/homelab/watchdog.go:212 +0x1f4', priority: 4 },
  { id: 13, at: hoursAgo(20), topic: 'watchtower', title: 'Homelab: apps updated tonight', body: "Updated: Immich, Jellyfin, Navidrome, Sonarr, Radarr. Each one's data was copied first; homelab rollback <app> goes back for a week." },
  { id: 12, at: hoursAgo(30), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'vikunja: not answering', priority: 4, checks: ['vikunja'], clearedAt: hoursAgo(29.5) },
  { id: 11, at: hoursAgo(50), topic: 'watchtower', title: 'Homelab: an update was rolled back', body: 'Navidrome' },
  { id: 10, at: hoursAgo(60), topic: 'tunnel-watchdog', title: 'A Finances reminder', priority: 3 },
  ...Array.from({ length: 6 }, (_, i) => ({ id: 9 - i, at: hoursAgo(70 + i * 12), topic: 'duplicati-alerts', title: 'Homelab: backup finished', body: 'Photos' })),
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
// Syncthing's and CouchDB's Notes card (homelab notes status --json, with this computer's device ID as a QR code).
const notesID = 'MFZWI3D-BONSGYC-YLTMRWG-C43ENR5-QXGZDMM-FZWI3DP-BONSGYY-LTMRWAD';
const notesQR = 'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA0MSA0MSIgc2hhcGUtcmVuZGVyaW5nPSJjcmlzcEVkZ2VzIj48cmVjdCB3aWR0aD0iNDEiIGhlaWdodD0iNDEiIGZpbGw9IiNmZmYiLz48cGF0aCBmaWxsPSIjMDAwIiBkPSJNNCA0aDF2MWgtMXpNNSA0aDF2MWgtMXpNNiA0aDF2MWgtMXpNNyA0aDF2MWgtMXpNOCA0aDF2MWgtMXpNOSA0aDF2MWgtMXpNMTAgNGgxdjFoLTF6TTE0IDRoMXYxaC0xek0xNSA0aDF2MWgtMXpNMTYgNGgxdjFoLTF6TTE3IDRoMXYxaC0xek0xOSA0aDF2MWgtMXpNMjAgNGgxdjFoLTF6TTIxIDRoMXYxaC0xek0yMiA0aDF2MWgtMXpNMjQgNGgxdjFoLTF6TTI1IDRoMXYxaC0xek0zMCA0aDF2MWgtMXpNMzEgNGgxdjFoLTF6TTMyIDRoMXYxaC0xek0zMyA0aDF2MWgtMXpNMzQgNGgxdjFoLTF6TTM1IDRoMXYxaC0xek0zNiA0aDF2MWgtMXpNNCA1aDF2MWgtMXpNMTAgNWgxdjFoLTF6TTEyIDVoMXYxaC0xek0xOCA1aDF2MWgtMXpNMjIgNWgxdjFoLTF6TTI2IDVoMXYxaC0xek0yNyA1aDF2MWgtMXpNMzAgNWgxdjFoLTF6TTM2IDVoMXYxaC0xek00IDZoMXYxaC0xek02IDZoMXYxaC0xek03IDZoMXYxaC0xek04IDZoMXYxaC0xek0xMCA2aDF2MWgtMXpNMTMgNmgxdjFoLTF6TTE0IDZoMXYxaC0xek0xNSA2aDF2MWgtMXpNMTcgNmgxdjFoLTF6TTE4IDZoMXYxaC0xek0xOSA2aDF2MWgtMXpNMjEgNmgxdjFoLTF6TTIyIDZoMXYxaC0xek0yNCA2aDF2MWgtMXpNMjUgNmgxdjFoLTF6TTI2IDZoMXYxaC0xek0yNyA2aDF2MWgtMXpNMjggNmgxdjFoLTF6TTMwIDZoMXYxaC0xek0zMiA2aDF2MWgtMXpNMzMgNmgxdjFoLTF6TTM0IDZoMXYxaC0xek0zNiA2aDF2MWgtMXpNNCA3aDF2MWgtMXpNNiA3aDF2MWgtMXpNNyA3aDF2MWgtMXpNOCA3aDF2MWgtMXpNMTAgN2gxdjFoLTF6TTEzIDdoMXYxaC0xek0xNCA3aDF2MWgtMXpNMTUgN2gxdjFoLTF6TTE3IDdoMXYxaC0xek0xOCA3aDF2MWgtMXpNMTkgN2gxdjFoLTF6TTIwIDdoMXYxaC0xek0yMSA3aDF2MWgtMXpNMjIgN2gxdjFoLTF6TTI0IDdoMXYxaC0xek0yNSA3aDF2MWgtMXpNMjYgN2gxdjFoLTF6TTMwIDdoMXYxaC0xek0zMiA3aDF2MWgtMXpNMzMgN2gxdjFoLTF6TTM0IDdoMXYxaC0xek0zNiA3aDF2MWgtMXpNNCA4aDF2MWgtMXpNNiA4aDF2MWgtMXpNNyA4aDF2MWgtMXpNOCA4aDF2MWgtMXpNMTAgOGgxdjFoLTF6TTEyIDhoMXYxaC0xek0xMyA4aDF2MWgtMXpNMTUgOGgxdjFoLTF6TTE4IDhoMXYxaC0xek0yMCA4aDF2MWgtMXpNMjIgOGgxdjFoLTF6TTI0IDhoMXYxaC0xek0yNSA4aDF2MWgtMXpNMjYgOGgxdjFoLTF6TTI4IDhoMXYxaC0xek0zMCA4aDF2MWgtMXpNMzIgOGgxdjFoLTF6TTMzIDhoMXYxaC0xek0zNCA4aDF2MWgtMXpNMzYgOGgxdjFoLTF6TTQgOWgxdjFoLTF6TTEwIDloMXYxaC0xek0xMyA5aDF2MWgtMXpNMTQgOWgxdjFoLTF6TTE2IDloMXYxaC0xek0xOCA5aDF2MWgtMXpNMTkgOWgxdjFoLTF6TTIwIDloMXYxaC0xek0yMSA5aDF2MWgtMXpNMjIgOWgxdjFoLTF6TTIzIDloMXYxaC0xek0yNCA5aDF2MWgtMXpNMjYgOWgxdjFoLTF6TTI3IDloMXYxaC0xek0zMCA5aDF2MWgtMXpNMzYgOWgxdjFoLTF6TTQgMTBoMXYxaC0xek01IDEwaDF2MWgtMXpNNiAxMGgxdjFoLTF6TTcgMTBoMXYxaC0xek04IDEwaDF2MWgtMXpNOSAxMGgxdjFoLTF6TTEwIDEwaDF2MWgtMXpNMTIgMTBoMXYxaC0xek0xNCAxMGgxdjFoLTF6TTE2IDEwaDF2MWgtMXpNMTggMTBoMXYxaC0xek0yMCAxMGgxdjFoLTF6TTIyIDEwaDF2MWgtMXpNMjQgMTBoMXYxaC0xek0yNiAxMGgxdjFoLTF6TTI4IDEwaDF2MWgtMXpNMzAgMTBoMXYxaC0xek0zMSAxMGgxdjFoLTF6TTMyIDEwaDF2MWgtMXpNMzMgMTBoMXYxaC0xek0zNCAxMGgxdjFoLTF6TTM1IDEwaDF2MWgtMXpNMzYgMTBoMXYxaC0xek0xMyAxMWgxdjFoLTF6TTE0IDExaDF2MWgtMXpNMTYgMTFoMXYxaC0xek0xNyAxMWgxdjFoLTF6TTE5IDExaDF2MWgtMXpNMjEgMTFoMXYxaC0xek0yMiAxMWgxdjFoLTF6TTIzIDExaDF2MWgtMXpNMjUgMTFoMXYxaC0xek0yNiAxMWgxdjFoLTF6TTI3IDExaDF2MWgtMXpNNCAxMmgxdjFoLTF6TTYgMTJoMXYxaC0xek04IDEyaDF2MWgtMXpNMTAgMTJoMXYxaC0xek0xMyAxMmgxdjFoLTF6TTE1IDEyaDF2MWgtMXpNMjAgMTJoMXYxaC0xek0yNSAxMmgxdjFoLTF6TTI2IDEyaDF2MWgtMXpNMzIgMTJoMXYxaC0xek0zNSAxMmgxdjFoLTF6TTUgMTNoMXYxaC0xek03IDEzaDF2MWgtMXpNOSAxM2gxdjFoLTF6TTEyIDEzaDF2MWgtMXpNMTMgMTNoMXYxaC0xek0xNSAxM2gxdjFoLTF6TTE3IDEzaDF2MWgtMXpNMTkgMTNoMXYxaC0xek0yMCAxM2gxdjFoLTF6TTIxIDEzaDF2MWgtMXpNMjMgMTNoMXYxaC0xek0yNSAxM2gxdjFoLTF6TTI2IDEzaDF2MWgtMXpNMjggMTNoMXYxaC0xek0yOSAxM2gxdjFoLTF6TTMxIDEzaDF2MWgtMXpNMzIgMTNoMXYxaC0xek0zNCAxM2gxdjFoLTF6TTM1IDEzaDF2MWgtMXpNMzYgMTNoMXYxaC0xek00IDE0aDF2MWgtMXpNNSAxNGgxdjFoLTF6TTYgMTRoMXYxaC0xek05IDE0aDF2MWgtMXpNMTAgMTRoMXYxaC0xek0xOCAxNGgxdjFoLTF6TTE5IDE0aDF2MWgtMXpNMjAgMTRoMXYxaC0xek0yMiAxNGgxdjFoLTF6TTIzIDE0aDF2MWgtMXpNMjQgMTRoMXYxaC0xek0yNiAxNGgxdjFoLTF6TTI3IDE0aDF2MWgtMXpNMjggMTRoMXYxaC0xek0zMSAxNGgxdjFoLTF6TTM0IDE0aDF2MWgtMXpNMzYgMTRoMXYxaC0xek00IDE1aDF2MWgtMXpNOCAxNWgxdjFoLTF6TTkgMTVoMXYxaC0xek0xMyAxNWgxdjFoLTF6TTE1IDE1aDF2MWgtMXpNMTcgMTVoMXYxaC0xek0xOCAxNWgxdjFoLTF6TTIxIDE1aDF2MWgtMXpNMjIgMTVoMXYxaC0xek0yMyAxNWgxdjFoLTF6TTI1IDE1aDF2MWgtMXpNMjYgMTVoMXYxaC0xek0yNyAxNWgxdjFoLTF6TTMwIDE1aDF2MWgtMXpNMzMgMTVoMXYxaC0xek0zNCAxNWgxdjFoLTF6TTM2IDE1aDF2MWgtMXpNNSAxNmgxdjFoLTF6TTYgMTZoMXYxaC0xek05IDE2aDF2MWgtMXpNMTAgMTZoMXYxaC0xek0xMyAxNmgxdjFoLTF6TTE0IDE2aDF2MWgtMXpNMTggMTZoMXYxaC0xek0xOSAxNmgxdjFoLTF6TTIwIDE2aDF2MWgtMXpNMjIgMTZoMXYxaC0xek0yNCAxNmgxdjFoLTF6TTI2IDE2aDF2MWgtMXpNMjkgMTZoMXYxaC0xek0zMSAxNmgxdjFoLTF6TTMyIDE2aDF2MWgtMXpNMzQgMTZoMXYxaC0xek0zNSAxNmgxdjFoLTF6TTM2IDE2aDF2MWgtMXpNNSAxN2gxdjFoLTF6TTYgMTdoMXYxaC0xek0xMyAxN2gxdjFoLTF6TTE2IDE3aDF2MWgtMXpNMTggMTdoMXYxaC0xek0xOSAxN2gxdjFoLTF6TTIwIDE3aDF2MWgtMXpNMjIgMTdoMXYxaC0xek0yMyAxN2gxdjFoLTF6TTI0IDE3aDF2MWgtMXpNMjUgMTdoMXYxaC0xek0yNiAxN2gxdjFoLTF6TTI3IDE3aDF2MWgtMXpNMjggMTdoMXYxaC0xek0yOSAxN2gxdjFoLTF6TTMxIDE3aDF2MWgtMXpNMzMgMTdoMXYxaC0xek00IDE4aDF2MWgtMXpNNiAxOGgxdjFoLTF6TTcgMThoMXYxaC0xek0xMCAxOGgxdjFoLTF6TTExIDE4aDF2MWgtMXpNMTMgMThoMXYxaC0xek0xNCAxOGgxdjFoLTF6TTE1IDE4aDF2MWgtMXpNMTcgMThoMXYxaC0xek0xOCAxOGgxdjFoLTF6TTE5IDE4aDF2MWgtMXpNMjAgMThoMXYxaC0xek0yMSAxOGgxdjFoLTF6TTIyIDE4aDF2MWgtMXpNMjMgMThoMXYxaC0xek0yNCAxOGgxdjFoLTF6TTI1IDE4aDF2MWgtMXpNMjcgMThoMXYxaC0xek0yOCAxOGgxdjFoLTF6TTI5IDE4aDF2MWgtMXpNMzAgMThoMXYxaC0xek0zMSAxOGgxdjFoLTF6TTMyIDE4aDF2MWgtMXpNMzQgMThoMXYxaC0xek0zNSAxOGgxdjFoLTF6TTQgMTloMXYxaC0xek02IDE5aDF2MWgtMXpNNyAxOWgxdjFoLTF6TTggMTloMXYxaC0xek05IDE5aDF2MWgtMXpNMTEgMTloMXYxaC0xek0xMiAxOWgxdjFoLTF6TTE1IDE5aDF2MWgtMXpNMTYgMTloMXYxaC0xek0yMCAxOWgxdjFoLTF6TTIxIDE5aDF2MWgtMXpNMjIgMTloMXYxaC0xek0yNCAxOWgxdjFoLTF6TTI2IDE5aDF2MWgtMXpNMjcgMTloMXYxaC0xek0yOSAxOWgxdjFoLTF6TTMxIDE5aDF2MWgtMXpNMzUgMTloMXYxaC0xek0zNiAxOWgxdjFoLTF6TTYgMjBoMXYxaC0xek03IDIwaDF2MWgtMXpNMTAgMjBoMXYxaC0xek0xMiAyMGgxdjFoLTF6TTEzIDIwaDF2MWgtMXpNMTQgMjBoMXYxaC0xek0xNSAyMGgxdjFoLTF6TTE3IDIwaDF2MWgtMXpNMTkgMjBoMXYxaC0xek0yMSAyMGgxdjFoLTF6TTIyIDIwaDF2MWgtMXpNMjMgMjBoMXYxaC0xek0yNyAyMGgxdjFoLTF6TTI4IDIwaDF2MWgtMXpNMjkgMjBoMXYxaC0xek0zMiAyMGgxdjFoLTF6TTMzIDIwaDF2MWgtMXpNMzUgMjBoMXYxaC0xek02IDIxaDF2MWgtMXpNNyAyMWgxdjFoLTF6TTEyIDIxaDF2MWgtMXpNMTYgMjFoMXYxaC0xek0xOCAyMWgxdjFoLTF6TTIyIDIxaDF2MWgtMXpNMjYgMjFoMXYxaC0xek0yOCAyMWgxdjFoLTF6TTI5IDIxaDF2MWgtMXpNMzAgMjFoMXYxaC0xek0zMSAyMWgxdjFoLTF6TTM0IDIxaDF2MWgtMXpNMzUgMjFoMXYxaC0xek02IDIyaDF2MWgtMXpNNyAyMmgxdjFoLTF6TTEwIDIyaDF2MWgtMXpNMTEgMjJoMXYxaC0xek0xMiAyMmgxdjFoLTF6TTE4IDIyaDF2MWgtMXpNMjAgMjJoMXYxaC0xek0yMSAyMmgxdjFoLTF6TTIzIDIyaDF2MWgtMXpNMjQgMjJoMXYxaC0xek0yNSAyMmgxdjFoLTF6TTI3IDIyaDF2MWgtMXpNMjggMjJoMXYxaC0xek0yOSAyMmgxdjFoLTF6TTM1IDIyaDF2MWgtMXpNMzYgMjJoMXYxaC0xek00IDIzaDF2MWgtMXpNNSAyM2gxdjFoLTF6TTYgMjNoMXYxaC0xek03IDIzaDF2MWgtMXpNMTIgMjNoMXYxaC0xek0xNiAyM2gxdjFoLTF6TTE5IDIzaDF2MWgtMXpNMjkgMjNoMXYxaC0xek0zMCAyM2gxdjFoLTF6TTMxIDIzaDF2MWgtMXpNMzQgMjNoMXYxaC0xek0zNSAyM2gxdjFoLTF6TTM2IDIzaDF2MWgtMXpNNCAyNGgxdjFoLTF6TTcgMjRoMXYxaC0xek04IDI0aDF2MWgtMXpNOSAyNGgxdjFoLTF6TTEwIDI0aDF2MWgtMXpNMTIgMjRoMXYxaC0xek0xMyAyNGgxdjFoLTF6TTE0IDI0aDF2MWgtMXpNMjggMjRoMXYxaC0xek0yOSAyNGgxdjFoLTF6TTMwIDI0aDF2MWgtMXpNMzEgMjRoMXYxaC0xek0zNCAyNGgxdjFoLTF6TTM2IDI0aDF2MWgtMXpNNiAyNWgxdjFoLTF6TTggMjVoMXYxaC0xek05IDI1aDF2MWgtMXpNMTIgMjVoMXYxaC0xek0xMyAyNWgxdjFoLTF6TTE0IDI1aDF2MWgtMXpNMTUgMjVoMXYxaC0xek0xNyAyNWgxdjFoLTF6TTE4IDI1aDF2MWgtMXpNMTkgMjVoMXYxaC0xek0yMSAyNWgxdjFoLTF6TTIzIDI1aDF2MWgtMXpNMjUgMjVoMXYxaC0xek0zMCAyNWgxdjFoLTF6TTMxIDI1aDF2MWgtMXpNMzIgMjVoMXYxaC0xek0zMyAyNWgxdjFoLTF6TTM0IDI1aDF2MWgtMXpNMzYgMjVoMXYxaC0xek00IDI2aDF2MWgtMXpNNiAyNmgxdjFoLTF6TTcgMjZoMXYxaC0xek0xMCAyNmgxdjFoLTF6TTExIDI2aDF2MWgtMXpNMTIgMjZoMXYxaC0xek0xMyAyNmgxdjFoLTF6TTE3IDI2aDF2MWgtMXpNMTggMjZoMXYxaC0xek0yNSAyNmgxdjFoLTF6TTI3IDI2aDF2MWgtMXpNMjggMjZoMXYxaC0xek0zMiAyNmgxdjFoLTF6TTM0IDI2aDF2MWgtMXpNNSAyN2gxdjFoLTF6TTYgMjdoMXYxaC0xek04IDI3aDF2MWgtMXpNMTIgMjdoMXYxaC0xek0xMyAyN2gxdjFoLTF6TTE3IDI3aDF2MWgtMXpNMTkgMjdoMXYxaC0xek0yMiAyN2gxdjFoLTF6TTIzIDI3aDF2MWgtMXpNMjYgMjdoMXYxaC0xek0yOCAyN2gxdjFoLTF6TTMwIDI3aDF2MWgtMXpNMzIgMjdoMXYxaC0xek0zNiAyN2gxdjFoLTF6TTQgMjhoMXYxaC0xek02IDI4aDF2MWgtMXpNOCAyOGgxdjFoLTF6TTkgMjhoMXYxaC0xek0xMCAyOGgxdjFoLTF6TTEyIDI4aDF2MWgtMXpNMTMgMjhoMXYxaC0xek0xNCAyOGgxdjFoLTF6TTE2IDI4aDF2MWgtMXpNMTggMjhoMXYxaC0xek0yMCAyOGgxdjFoLTF6TTIxIDI4aDF2MWgtMXpNMjggMjhoMXYxaC0xek0yOSAyOGgxdjFoLTF6TTMwIDI4aDF2MWgtMXpNMzEgMjhoMXYxaC0xek0zMiAyOGgxdjFoLTF6TTM0IDI4aDF2MWgtMXpNMzUgMjhoMXYxaC0xek0xMiAyOWgxdjFoLTF6TTEzIDI5aDF2MWgtMXpNMTQgMjloMXYxaC0xek0xNSAyOWgxdjFoLTF6TTE2IDI5aDF2MWgtMXpNMTcgMjloMXYxaC0xek0yMCAyOWgxdjFoLTF6TTIxIDI5aDF2MWgtMXpNMjMgMjloMXYxaC0xek0yNSAyOWgxdjFoLTF6TTI3IDI5aDF2MWgtMXpNMjggMjloMXYxaC0xek0zMiAyOWgxdjFoLTF6TTMzIDI5aDF2MWgtMXpNMzQgMjloMXYxaC0xek00IDMwaDF2MWgtMXpNNSAzMGgxdjFoLTF6TTYgMzBoMXYxaC0xek03IDMwaDF2MWgtMXpNOCAzMGgxdjFoLTF6TTkgMzBoMXYxaC0xek0xMCAzMGgxdjFoLTF6TTEzIDMwaDF2MWgtMXpNMTYgMzBoMXYxaC0xek0xNyAzMGgxdjFoLTF6TTE5IDMwaDF2MWgtMXpNMjIgMzBoMXYxaC0xek0yNCAzMGgxdjFoLTF6TTI2IDMwaDF2MWgtMXpNMjcgMzBoMXYxaC0xek0yOCAzMGgxdjFoLTF6TTMwIDMwaDF2MWgtMXpNMzIgMzBoMXYxaC0xek0zMyAzMGgxdjFoLTF6TTM1IDMwaDF2MWgtMXpNMzYgMzBoMXYxaC0xek00IDMxaDF2MWgtMXpNMTAgMzFoMXYxaC0xek0xMyAzMWgxdjFoLTF6TTE0IDMxaDF2MWgtMXpNMTUgMzFoMXYxaC0xek0xNyAzMWgxdjFoLTF6TTIwIDMxaDF2MWgtMXpNMjEgMzFoMXYxaC0xek0yMiAzMWgxdjFoLTF6TTIzIDMxaDF2MWgtMXpNMjUgMzFoMXYxaC0xek0yNiAzMWgxdjFoLTF6TTI3IDMxaDF2MWgtMXpNMjggMzFoMXYxaC0xek0zMiAzMWgxdjFoLTF6TTM1IDMxaDF2MWgtMXpNMzYgMzFoMXYxaC0xek00IDMyaDF2MWgtMXpNNiAzMmgxdjFoLTF6TTcgMzJoMXYxaC0xek04IDMyaDF2MWgtMXpNMTAgMzJoMXYxaC0xek0xMiAzMmgxdjFoLTF6TTEzIDMyaDF2MWgtMXpNMTUgMzJoMXYxaC0xek0xNiAzMmgxdjFoLTF6TTE4IDMyaDF2MWgtMXpNMjAgMzJoMXYxaC0xek0yMiAzMmgxdjFoLTF6TTI0IDMyaDF2MWgtMXpNMjYgMzJoMXYxaC0xek0yOCAzMmgxdjFoLTF6TTI5IDMyaDF2MWgtMXpNMzAgMzJoMXYxaC0xek0zMSAzMmgxdjFoLTF6TTMyIDMyaDF2MWgtMXpNMzMgMzJoMXYxaC0xek0zNCAzMmgxdjFoLTF6TTM2IDMyaDF2MWgtMXpNNCAzM2gxdjFoLTF6TTYgMzNoMXYxaC0xek03IDMzaDF2MWgtMXpNOCAzM2gxdjFoLTF6TTEwIDMzaDF2MWgtMXpNMTMgMzNoMXYxaC0xek0xNCAzM2gxdjFoLTF6TTE1IDMzaDF2MWgtMXpNMTYgMzNoMXYxaC0xek0xNyAzM2gxdjFoLTF6TTE4IDMzaDF2MWgtMXpNMTkgMzNoMXYxaC0xek0yMCAzM2gxdjFoLTF6TTIxIDMzaDF2MWgtMXpNMjIgMzNoMXYxaC0xek0yMyAzM2gxdjFoLTF6TTI0IDMzaDF2MWgtMXpNMjYgMzNoMXYxaC0xek0zMCAzM2gxdjFoLTF6TTM0IDMzaDF2MWgtMXpNNCAzNGgxdjFoLTF6TTYgMzRoMXYxaC0xek03IDM0aDF2MWgtMXpNOCAzNGgxdjFoLTF6TTEwIDM0aDF2MWgtMXpNMTIgMzRoMXYxaC0xek0xMyAzNGgxdjFoLTF6TTE0IDM0aDF2MWgtMXpNMTYgMzRoMXYxaC0xek0xOSAzNGgxdjFoLTF6TTIwIDM0aDF2MWgtMXpNMjEgMzRoMXYxaC0xek0yMyAzNGgxdjFoLTF6TTI0IDM0aDF2MWgtMXpNMjUgMzRoMXYxaC0xek0yNiAzNGgxdjFoLTF6TTMwIDM0aDF2MWgtMXpNMzYgMzRoMXYxaC0xek00IDM1aDF2MWgtMXpNMTAgMzVoMXYxaC0xek0xMyAzNWgxdjFoLTF6TTE0IDM1aDF2MWgtMXpNMTUgMzVoMXYxaC0xek0xOCAzNWgxdjFoLTF6TTIwIDM1aDF2MWgtMXpNMjQgMzVoMXYxaC0xek0yNSAzNWgxdjFoLTF6TTI4IDM1aDF2MWgtMXpNMzAgMzVoMXYxaC0xek0zMiAzNWgxdjFoLTF6TTMzIDM1aDF2MWgtMXpNMzQgMzVoMXYxaC0xek0zNSAzNWgxdjFoLTF6TTM2IDM1aDF2MWgtMXpNNCAzNmgxdjFoLTF6TTUgMzZoMXYxaC0xek02IDM2aDF2MWgtMXpNNyAzNmgxdjFoLTF6TTggMzZoMXYxaC0xek05IDM2aDF2MWgtMXpNMTAgMzZoMXYxaC0xek0xMiAzNmgxdjFoLTF6TTEzIDM2aDF2MWgtMXpNMTcgMzZoMXYxaC0xek0xOSAzNmgxdjFoLTF6TTIyIDM2aDF2MWgtMXpNMjMgMzZoMXYxaC0xek0yNCAzNmgxdjFoLTF6TTI1IDM2aDF2MWgtMXpNMjYgMzZoMXYxaC0xek0yOCAzNmgxdjFoLTF6TTI5IDM2aDF2MWgtMXpNMzIgMzZoMXYxaC0xek0zMyAzNmgxdjFoLTF6TTM2IDM2aDF2MWgtMXoiLz48L3N2Zz4=';
const ipad = { id: 'IPADIPA-DDDDDDD-EEEEEEE-FFFFFFF-GGGGGGG-HHHHHHH-IIIIIII-JJJJJJJ', name: 'iPad', connected: true, last_seen: hoursAgo(0) };
const notesView = { deviceQR: notesQR, status: { device_id: notesID, pending_devices: [], vaults: [
  { name: 'Journal', via: 'syncthing', state: 'up_to_date', devices: [ipad], conflicts: 0, address: '', two_syncs: false },
  { name: 'Work', via: 'syncthing', state: 'device_offline', devices: [{ id: 'IPHONEI-KKKKKKK', name: 'iPhone', connected: false, last_seen: hoursAgo(5) }], conflicts: 0, address: '', two_syncs: false },
  { name: 'Recipes', via: 'syncthing', state: 'conflicts', devices: [ipad], conflicts: 2, address: '', two_syncs: false },
  { name: 'Notes', via: 'livesync', state: 'up_to_date', devices: [], conflicts: 0, address: 'https://homelab.tail1234.ts.net:5984', two_syncs: false },
  { name: 'Ideas', via: 'livesync', state: 'syncing', devices: [], conflicts: 0, address: 'https://homelab.tail1234.ts.net:5984', two_syncs: false },
] } };
const notesAsked = { ...notesView, status: { ...notesView.status, pending_devices: [{ id: 'CLEOIPA-LLLLLLL-MMMMMMM-NNNNNNN-OOOOOOO-PPPPPPP-QQQQQQQ-RRRRRRR', name: "Cleo's iPad", address: '100.64.0.9:22000', time: hoursAgo(0.1) }] } };
const notesNone = { deviceQR: notesQR, status: { device_id: notesID, pending_devices: [], vaults: [] } };
// Decypharr's Links card (homelab links --json): all playing; three TorBox dropped, two being fetched again; the check
// held back; Decypharr not answering; the check off (no TorBox key); and none yet.
const linksOf = (l) => ({ installed: true, links: { reached: true, playing: 1104, broken: 0, refetching: 0, fetching: 0, failed: 0, checkOn: true,
  checkedAt: hoursAgo(30), nextCheck: hoursAgo(-138), words: 'Playing', warn: false, ...l } });
const linksPlaying = linksOf({});
const linksBroken = linksOf({ broken: 3, refetching: 2, fetching: 1, words: '1 broken', warn: true });
const linksHeld = linksOf({ playing: 0, broken: 1104, held: 'TorBox listed nothing', words: 'Check held', warn: true });
const linksDown = { installed: true, links: { reached: false, problem: "Decypharr isn't answering", playing: 0, broken: 0, refetching: 0, fetching: 0, failed: 0, checkOn: true, words: 'Not answering', warn: true } };
const linksUnchecked = linksOf({ checkOn: false, checkedAt: undefined, nextCheck: undefined, words: 'Not checked', warn: true });
const linksUnprotected = linksOf({ unprotected: "3 links open at an address the homelab doesn't know." });
// The homelab's own player beside them: off, on with links of its own, on and not answering, on with some it can't play.
const playerOf = (p) => ({ ...linksPlaying, player: { on: true, running: true, links: 0, lost: 0, able: true, ...p } });
const playerOff = playerOf({ on: false, running: false }), playerOn = playerOf({ links: 1462 }), playerDown = playerOf({ links: 1, running: false }), playerLost = playerOf({ links: 1462, lost: 3 });
// On with none yet, and the library's links to try one of.
const playerNew = playerOf({});
const films = [['movies', 'Heat (1995)'], ['movies', 'Ronin (1998)'], ['tv', 'Fargo - S01E01 - The Crocodile’s Dilemma and a name as long as they come']].map(([kind, name]) => ({ path: `/${kind}/${name}/${name}.strm`, name, own: false }));
const linksNone = linksOf({ playing: 0, checkedAt: undefined, words: 'Not checked yet' });
const dnsReached = { lan: '192.168.1.10', lanAnswers: true, here: true };
const dnsUnreached = { lan: '10.0.0.30', lanAnswers: false, here: true, engine: 'OrbStack', problem: 'AdGuard Home answers on this Mac itself, but nothing on your home network reaches it at 10.0.0.30' };
// A Mac, where macOS keeps port 53 at its address for administrators (ISSUE-0029): no relay, the Mac's own Tailscale instead.
const dnsOnMac = { ...dnsUnreached, noRelay: true, names: 'home', problem: dnsUnreached.problem + ". Keep your devices' DNS on Automatic for now. Or reach it through your Mac's own Tailscale: homelab adguard names tailnet." };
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

// A Mac with Homebrew and no OrbStack (DEV-11): the engine's step offers the install; what follows waits.
const noEngineSteps = [
  { id: 'runtime', title: 'OrbStack is running', do: 'Install OrbStack', why: 'Every app runs inside it.', state: 'todo', detail: 'Installs with Homebrew; OrbStack opens after.', run: [['runtime', 'install', '--apply']], runLabel: 'Install OrbStack' },
  { id: 'started', title: 'The homelab is started', do: 'Start the homelab', why: "Your homelab's own apps start.", state: 'waiting', detail: 'after “OrbStack is running”', run: [['up', '--apply']], runLabel: 'Start the homelab' },
];
// The first run's steps (DEV-10): the homelab not started yet, the one step the Welcome runs itself.
const firstSteps = [{ id: 'started', title: 'The homelab is started', do: 'Start the homelab', why: "Your homelab's own apps start.", state: 'todo', run: [['up', '--apply']], runLabel: 'Start the homelab' }];
// An app the computer installs itself, as the plan says it on a Mac without Homebrew.
const byHand = { jellyfin: 'runs natively on this Mac, so you install it yourself: see https://jellyfin.org/downloads/server' };
/** The settings with the domain's end so many days off, as its registry said it (settings.Setting.ends). */
export const domainEnds = (days) => settings.map((s) => (s.key === 'HOMELAB_DOMAIN' ? { ...s, set: true, value: 'example.com', ends: new Date(Date.now() + days * 86400000).toISOString() } : s));
export { copyDoing, copyHeld, copyOff, copyOn, alertLogRich, byHand, firstSteps, freeSoftware, noEngineSteps, linksBroken, linksDown, linksHeld, linksNone, linksPlaying, linksUnchecked, linksUnprotected, playerDown, playerLost, playerOff, playerOn, notesAsked, notesNone, notesView, actionLog, alertLog, alerts, apps, asides, backups, blocked, cliLog, cliPreview, cliSteps, crashed, dnsOnMac, dnsReached, dnsUnreached, done, dumped, duplicatiJobs, envFor, fillingDisks, health, help, history, host, installed, logs, longWeek, memoryHigh, ownStack, pageMock, pastedRead, people, phones, protection, qbit, redDot, runningToo, sampleIcon, savingsHistory, savingsRows, section, settings, setup, status, stoppedByItself, tests, tinyIcon, lastUpdate, update, upgrade, usage, usageSeries, watchdog, withOwnStack, withWallos , otherContainers, ownAddresses, playerNew, films };
/** What homelab problems says of a proxy whose certificate stopped renewing. */
export const logTrouble = { app: 'vikunja', name: 'Vikunja', help: 'Vikunja: running, healthy\n\nWrong in the last day:\n- Cloudflare refused the token\n', problems: [
  { known: 'cloudflare-token', title: 'Cloudflare refused the token', text: 'Unknown X-Auth-Key or X-Auth-Email, Invalid access token (code 9109)', count: 24, first: hoursAgo(23), last: hoursAgo(0.4), repeating: true, fix: { label: 'Open Settings', go: 'setting:CLOUDFLARE_API_TOKEN' } },
  { known: 'certificate-renewal', title: 'Certificate not renewed', text: 'Command failed: certbot renew --force-renewal --cert-name "npm-1" --preferred-challenges "dns,http" --no-random-sleep-on-renew --disable-hook-validation --non-interactive --quiet, and then some more words that never end', count: 24, first: hoursAgo(23), last: hoursAgo(0.4), repeating: true, fix: { label: 'Renew', go: 'renew' } },
  { text: 'could not read the calendar of project 12', count: 11, first: hoursAgo(20), last: hoursAgo(1), repeating: true },
  { text: 'could not read the picture of project 12', count: 1, first: hoursAgo(5), last: hoursAgo(5) },
] };
