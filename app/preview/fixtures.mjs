// The preview's example state and the helpers its smokes share: what the app's fake backend (mock.js) is given,
// read from the repository as the app would see it, and the steps a smoke takes on a screen. shoot.mjs runs the smokes
// (app/preview/smokes/*.mjs, one file per part of the app); tour.mjs and the iPhone app's screenshot data read this file
// up to its `const mock` and `const finGroups` lines.
import { execFileSync } from 'node:child_process';
import { readFileSync, mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
/** Logos as Finances meets them (F15): a solid square tile, one on clear, one on white, and a site's 16 px icon. */
const LOGO_FX = {"tile": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAAAt0lEQVR42u3dsQ2AMAwAQTtiI5guqdmOncwKFJZCcb+AJZ+cNhnzrNC2hhUAACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAPR27Btf9/G4ZuS4X4AkSAAACAEAAAAgAAAEAIAAABACAAAAQAAACAEAAAAgAAAEAIAAABACAAAAQAAD6XPrCxAUAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABAKCeXqhoBxmG4V1yAAAAAElFTkSuQmCC", "clear": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAABV0lEQVR42u3cPVLEMAyG4VgHoaLg/qehoOIi0FLC4ESW9Lz1Ft+PpezObHxdAAAAAAAAAACgO6uS2I+Xt6/ffvb1830p4MHAqxayOodeoYw1KfgTi1gTgz+piJgefraONTn4E6YhhJ+rL4SfqzOEn6s3hJ+rO4Sfqz+En+sjhJ/rJy6kEk5/rq8Qfq4/K6jTCup++u/waQK6TMCU07/brwno+DUUDxcwbf3s9G0CrCAFoHIBU/f/Lv8mwApSABSgAChAAVCAAqAABfyJKm8j3sV//ZsAK0gBqF7A1OfADt8mwApSwDHjOG39mIBuK2jKFOz0aQK6PYS7T8Fuf1FBZNfwraDOvwO6TcFdfqKi6C7hP7KCqpdwt/7oYKKy7uhkpqLe6Giqks7obK6CvtQwTnq3IOtgxETTJ+lwc24y7o5WwDNluD394UKm/2MPAAAAAAAAAIAffAMd8Zx4OgNdBwAAAABJRU5ErkJggg==", "white": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAYAAADimHc4AAAAsklEQVR42u3c0QkAIAhAwYpWcP8BHcJmKIgI7i0geNhnvaqq6VnDCgAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBA+83bAyLi+yVlpgvwBAkAAAEAIAAABACAAAAQAAACAEDHdR+3ugAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAAAIAAABACAAAAQAgAAAEAAAAgBAAABovwWllAu5XHEVqgAAAABJRU5ErkJggg==", "tiny": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAYAAAAf8/9hAAAALklEQVR42mOUizrxn4ECwMRAIRh4A1jQBR4uNcerQT765HALg1EDGBgYR/MCAwBqkAef0IeRcwAAAABJRU5ErkJggg=="};

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
// What a paired phone may call: the keys of phoneMethods, in its three groups (serve_phone_reads.go,
// serve_phone_finances.go, serve_phone_changes.go), as homelab serve answers them; anything else is refused ("not on
// the phone"). A phone shot's mock (phoneMock) refuses the rest the same way.
const phoneMethods = (() => {
  const names = ['reads', 'finances', 'changes'].flatMap((g) => [...readFileSync(join(root, 'cmd', 'homelab', `serve_phone_${g}.go`), 'utf8').matchAll(/^\t\t"([A-Z][A-Za-z]+)":/gm)].map((m) => m[1]));
  if (!names.includes('StatusBoard') || !names.includes('Host')) throw new Error('could not read the phone\'s methods from serve_phone_*.go: ' + names);
  // The web page's, beside them (serve_web.go, the owner's parity, Nov 26).
  const web = ['serve_web.go', 'serve_web_install.go', 'serve_web_settings.go', 'serve_web_finances.go', 'serve_mirror.go'].map((f) => readFileSync(join(root, 'cmd', 'homelab', f), 'utf8')).join('\n');
  const more = [...web.matchAll(/^\t\t"([A-Z][A-Za-z]+)":/gm)].map((m) => m[1]);
  if (!more.includes('Kept')) throw new Error('could not read the web page\'s methods from serve_web.go: ' + more);
  return [...names, ...more];
})();
const phoneMock = (phone) => (phone?.includes('companion') ? { phone, phoneMethods } : {});
// The mirror's lists (internal/companion/mirror.go): what a mirror does on its own computer, and what only someone at
// the host may do. Every shot's mock has them (MirrorState); a mirror shot (mock.mirror) goes by them.
const mirrorLists = (() => {
  const src = readFileSync(join(root, 'internal', 'companion', 'mirror.go'), 'utf8');
  const list = (name) => [...src.slice(src.indexOf(`var ${name} = []string{`)).split('\n}\n')[0].matchAll(/"([A-Z][A-Za-z]+)"/g)].map((m) => m[1]);
  const onTheMirror = list('OnTheMirror'), hostOnly = list('OnlyOnHost');
  // Library's jobs only someone at the host runs ("kind action").
  const hostOnlyJobs = [...src.slice(src.indexOf('var OnlyOnHostJobs = []string{')).split('\n}\n')[0].matchAll(/"([a-z]+ [a-z-]+)"/g)].map((m) => m[1]);
  if (!onTheMirror.includes('Appearance') || !hostOnly.includes('Uninstall') || !hostOnlyJobs.includes('music free-space')) throw new Error('could not read the mirror\'s lists from mirror.go');
  return { onTheMirror, hostOnly, hostOnlyJobs };
})();
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require('playwright'));
} catch {
  ({ chromium } = require(execFileSync('npm', ['root', '-g']).toString().trim() + '/playwright'));
}

const catalog = JSON.parse(execFileSync('go', ['run', './cmd/homelab', 'apps', '--json'], { cwd: root }).toString().split('\n')[0]).data;

// Address and local URL of each app, from the generated inventory table.
const urls = {}, addresses = {};
const byName = Object.fromEntries(catalog.apps.map((a) => [a.name, a.id]));
for (const line of readFileSync(join(root, 'docs', 'Inventory.md'), 'utf8').split('\n')) {
  const id = byName[(line.match(/^\| \[([^\]]+)\]/) || [])[1]];
  if (!id) continue;
  const address = line.match(/\| https:\/\/(\S+) /), local = line.match(/\| (http:\/\/localhost:\d+) /);
  if (address) addresses[id] = address[1];
  if (local) urls[id] = local[1];
}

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

// Backups: last night's copies, one app stale, two paused while their apps
// wait for the Hobbies drive, a restore test 12 days ago.
const hoursAgo = (n) => new Date(Date.now() - n * 3600e3).toISOString();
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
// The watchdog's last run, a few minutes ago.
// The watchdog's runs per day this week (96 a day, one every 15 minutes):
// Vikunja missed a few on the fourth day, restarting for its update.
const dayAt = (n, h, m) => { const d = new Date(); d.setDate(d.getDate() - n); d.setHours(h, m, 0, 0); return d.toISOString(); };
const dayKey = (n) => { const d = new Date(); d.setDate(d.getDate() - n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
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
// Three changes waiting on GitHub, one of them to the app. The version is
// the repository's, so the pictures never show an old one.
const version = readFileSync(join(root, 'VERSION'), 'utf8').trim();
// The example household on Finances, read forward by the Go side (internal/finance TestPreview).
const finances = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance.json'), 'utf8'));
// What actually happened to it (ledger.json, from the same test): finance.json is read forward with it.
const ledger = JSON.parse(readFileSync(join(root, 'app', 'preview', 'ledger.json'), 'utf8'));
// Brought in from a bank's file and not looked over yet: they wait under To review (a guess, none, one in, a transfer).
const reviewLedger = { ...ledger, transactions: [...ledger.transactions,
  { id: 'r1', date: '2026-10-29', account: 'chk', amount: -42.1, payee: 'Kroger', category: 'Groceries', note: 'KROGER #123', review: true },
  { id: 'r2', date: '2026-10-29', account: 'chk', amount: -6.45, payee: 'Corner Bakery', note: 'CORNER BAKERY CAFE', review: true },
  { id: 'r3', date: '2026-10-30', account: 'visa', amount: -18.2, payee: 'Kroger', category: 'Groceries', review: true },
  { id: 'r4', date: '2026-10-30', account: 'chk', amount: 25, payee: 'Venmo Sam', review: true },
  { id: 'r5', date: '2026-10-30', account: 'chk', amount: -100, to: 'sav', payee: 'Transfer to savings', review: true }] };
// Every logo's key (web/src/finances/logos.ts), for the test sheet: a payment for each.
const logoKeys = [...readFileSync(join(root, 'web', 'src', 'finances', 'logos.ts'), 'utf8').matchAll(/^  "([a-z0-9]+)": \{/gm)].map((m) => m[1]);
const logoSheet = { ...finances, plan: { ...finances.plan, payments: [
  ...logoKeys.map((k, i) => ({ id: 'logo' + i, name: k, amount: 1, kind: 'other', institution: k, schedule: { every: 'month', start: '2026-01-02' } })),
  // Rows with no brand among them: a kind's icon, a name's glyph, and a letter.
  { id: 'nologo1', name: 'HOA', amount: 1, kind: 'home', schedule: { every: 'month', start: '2026-01-02' } },
  { id: 'nologo2', name: 'Water and sewer', amount: 1, kind: 'utilities', schedule: { every: 'month', start: '2026-01-02' } },
  { id: 'nologo3', name: 'Questlog', amount: 1, schedule: { every: 'month', start: '2026-01-02' } },
] } };
// The ledger with August and September before it, for Reports' longer stretches.
const ledgerMonths = { ...ledger, transactions: [
  { id: 'h1', date: '2026-08-26', account: 'chk', amount: 2400, payee: "Jordan's paycheck", category: 'Income' },
  { id: 'h2', date: '2026-08-28', account: 'chk', amount: -120, payee: "Trader Joe's", category: 'Groceries' },
  { id: 'h3', date: '2026-09-12', account: 'chk', amount: -60, payee: 'Chipotle', category: 'Eating out' },
  { id: 'h4', date: '2026-09-25', account: 'chk', amount: 2400, payee: "Jordan's paycheck", category: 'Income' },
  { id: 'h5', date: '2026-09-27', account: 'chk', amount: -140, payee: 'Costco', category: 'Groceries' },
  { id: 'h6', date: '2026-09-30', account: 'chk', amount: 25, payee: 'Costco', category: 'Groceries', note: 'Returned' },
  ...ledger.transactions,
] };
// The loans at their rates, and a card carrying a balance (its payment into it), each read to zero as the Go side
// would (the paths drawn straight): for Pay more's figures, worked out in web/src/finances/payoffPlan.ts.
// Wallos running (Status), and the subscriptions it keeps: one in the plan by its brand (Netflix), two to add, one every
// 6 months, one turned off.
const runningToo = (...ids) => ({ ...status, apps: [...status.apps, ...ids.map((id) => ({ id, name: id, state: 'running', health: 'healthy' }))] });
const withWallos = { ...status, apps: [...status.apps, { id: 'wallos', name: 'Wallos', state: 'running', health: 'healthy', url: 'http://localhost:8282' }] };
const wallosSubs = [
  { name: 'Netflix Premium', amount: 22.99, every: 'month', cycle: 'every month', next: '2026-11-12', category: 'Entertainment' },
  { name: 'Proton Mail', amount: 9.99, every: 'month', cycle: 'every month', next: '2026-11-20', category: 'Software' },
  { name: 'YouTube Premium', amount: 139.99, every: 'year', cycle: 'every year', next: '2027-02-03', category: 'Entertainment' },
  { name: 'Home insurance', amount: 610, every: '', cycle: 'every 6 months', next: '2027-01-15', category: 'Insurance' },
  { name: 'Hulu', amount: 7.99, every: 'month', cycle: 'every month', next: '2026-11-08', off: true },
];
// The car loan read from its papers: $6,997.69 at 8.38%, $221.28 a month from Aug 9, three made; half of it a payment in the plan.
function papersMock() {
  const rows = [];
  let b = 6997.69;
  for (let k = 0; b > 0.005; k++) {
    const interest = Math.round(b * 8.38 / 1200 * 100) / 100, payment = Math.min(221.28, Math.round((b + interest) * 100) / 100);
    b = Math.round((b + interest - payment) * 100) / 100;
    const d = new Date(2026, 7 + k, 9);
    rows.push({ date: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-09`, payment, principal: Math.round((payment - interest) * 100) / 100, interest, after: b });
  }
  const left = rows.slice(3);
  const plan = { ...finances.plan, accounts: finances.plan.accounts.map((a) => (a.id === 'carloan' ? { ...a, original: 6997.69, rate: 8.38, firstDue: '2026-08-09', payment: 221.28, term: 36, balance: rows[2].after } : a)),
    payments: finances.plan.payments.map((x) => (x.id === 'carpay' ? { ...x, amount: 110.64 } : x)) };
  return { ...finances, plan, start: { ...finances.start, carloan: rows[2].after },
    loans: [finances.loans[0], { account: 'carloan', balance: rows[2].after, rate: 8.38, monthly: 221.28, months: left.length, date: left.at(-1).date.slice(0, 7), interest: Math.round(left.reduce((t, x) => t + x.interest, 0) * 100) / 100, path: left.map((x) => x.after), rows, made: 3 }] };
}
const ratedLoans = [
  { account: 'mortgage', balance: 287400, rate: 6.25, monthly: 1845, months: 322, date: '2053-08', interest: 304893.68, path: Array.from({ length: 322 }, (_, i) => Math.max(0, 287400 - (i + 1) * 892.5)) },
  { account: 'carloan', balance: 11240, rate: 4.9, monthly: 412, months: 29, date: '2029-03', interest: 701.16, path: Array.from({ length: 29 }, (_, i) => Math.max(0, 11240 - (i + 1) * 388)) },
  { account: 'visa', balance: 1324.65, rate: 24.99, monthly: 60, months: 27, date: '2029-01', interest: 300, path: Array.from({ length: 27 }, (_, i) => Math.max(0, 1324.65 - (i + 1) * 49.1)) },
];
// A receipt-like picture, drawn in the page: a narrow slip with a few lines of print, as a PNG.
const receiptPicture = async (page) => Buffer.from(await page.evaluate(async () => {
  const c = new OffscreenCanvas(300, 520), g = c.getContext('2d');
  g.fillStyle = '#fbfaf6'; g.fillRect(0, 0, 300, 520);
  g.fillStyle = '#222'; g.font = 'bold 22px sans-serif'; g.fillText('COSTCO', 100, 50);
  g.font = '15px monospace';
  [['KIRKLAND EGGS', '6.49'], ['ROTISSERIE CHKN', '4.99'], ['PAPER TOWELS', '21.99'], ['OLIVE OIL 2L', '17.49'], ['BATH TOWELS', '26.10'], ['BERRIES', '9.04']].forEach(([w, n], i) => { g.fillText(w, 24, 110 + i * 30); g.fillText(n, 230, 110 + i * 30); });
  g.fillText('TOTAL', 24, 330); g.fillText('86.10', 230, 330);
  const b = await c.convertToBlob({ type: 'image/png' });
  return btoa(String.fromCharCode(...new Uint8Array(await b.arrayBuffer())));
}), 'base64');
// The same household with both cards paid off in full with each paycheck (finance-cards.json).
const paidCards = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance-cards.json'), 'utf8'));
// The same household with a share of the mortgage, $900, sent by Sam (outside it) on the 3rd (finance-moneyin.json).
const moneyIn = JSON.parse(readFileSync(join(root, 'app', 'preview', 'finance-moneyin.json'), 'utf8'));
// The same household with $500 moved from savings into checking on Nov 8,
// and Sam's check going into savings on the 12th.
// The same household with its balances typed in on the 25th: Jordan's
// check since, the 28th's HOA not out yet, and today's on the day.
const since = { ...finances, typed: '2026-10-25', since: [
  { key: 'pay:jordan:2026-10-26', date: '2026-10-26', person: 'jordan', amount: 2400, in: true },
  { key: 'payment:rothpay:2026-10-27', date: '2026-10-27', payment: 'rothpay', amount: 250 },
  { key: 'payment:hoa:2026-10-28', date: '2026-10-28', payment: 'hoa', amount: 310, waiting: true },
] };
// Pokémon cards beside the example household's accounts: collectibles, a group of their own.
const collected = { ...finances, start: { ...finances.start, pokemon: 2400 }, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'pokemon', name: 'Pokémon cards', kind: 'collectible', balance: 2400, updated: '2026-10-30' }] } };
const movedIn = (() => {
  const f = structuredClone(finances), now = f.periods[1];
  f.plan.payments.push({ id: 'pull', name: 'From savings', amount: 500, kind: 'savings', from: 'sav', to: 'chk', schedule: { every: 'once', start: '2026-11-08' } });
  f.plan.people.push({ id: 'sam', name: 'Sam', net: 640, account: 'sav', schedule: { every: 'month', start: '2026-01-12' } });
  const at = now.rows.findIndex((r) => r.date > '2026-11-08');
  for (const r of now.rows.slice(at)) r.after += 500;
  now.rows.splice(at, 0, { date: '2026-11-08', payment: 'pull', amount: 500, after: now.rows[at - 1].after + 500, into: true });
  now.in += 500;
  now.left += 500;
  for (const p of f.periods.slice(1)) { p.accounts.chk += 500; p.accounts.sav -= 500; }
  f.paydays.splice(1, 0, { date: '2026-11-12', people: ['sam'], amount: 0, total: 640 });
  return f;
})();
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
// Tidy Up: a music library swapped in and checked, films waiting to shrink,
// and what the last weeks did (app/tidy.go's TidyUp).
const tidyAt = (h) => new Date(Date.now() - h * 3600e3).toISOString();
/** Yesterday at 3:04 AM, this machine's time: a job that started before last midnight. */
const tidyYesterday = () => { const d = new Date(); d.setDate(d.getDate() - 1); d.setHours(3, 4, 0, 0); return d.toISOString(); };
const tidyRun = (action, h, result, ok = true) => ({ action, ok, exit: ok ? 0 : 1, at: tidyAt(h), result });
// What Tdarr is shrinking of the films, as Collect last read its worker a minute ago (app/tidy.go's TidyShrinking): one
// film 40% in with half an hour to go, three after it at 50 minutes each. Its times are read when a check sends the mock
// (getters), not when this file loads: the whole run takes long enough to move "30 min left".
const tidyNow = () => Date.now() / 1000;
const shrinking = { get at() { return tidyNow() - 60; }, left: 4, each: 3000, get doneAt() { return tidyNow() + 1800 + 3 * 3000; },
  on: [{ name: 'Heat (1995)', percent: 40, get doneAt() { return tidyNow() + 1800; } }] };
const tidy = {
  libraries: [
    { kind: 'music', folder: '/Volumes/Hobbies/music', found: true, stage: 'verified', freed: 0, last: {
      scan: tidyRun('scan', 60, { files: 13990 }), run: tidyRun('run', 40, { in_library: 13932, set_aside: 68, needs_attention: '/Users/you/Homelab/reports/media/Music - Needs Attention' }),
      finalize: tidyRun('finalize', 30, {}), verify: tidyRun('verify', 2, { original: 14000, new: 13932, set_aside: 68, missing: 0 }), genres: tidyRun('genres', 2, { applied: 27 }),
      lyrics: tidyRun('lyrics', 5, { check: true, synced: 9120, plain: 2210, none: 2402, instrumental: 200 }),
      'genre-counts': tidyRun('genre-counts', 2, { songs: 13932, unplaced: 0, genres: { Rock: 3120, 'Hip-Hop': 2480, Pop: 2010, Electronic: 1650, Jazz: 1390, 'Soul & R&B': 1120, Classical: 640, Folk: 520, Metal: 410, Country: 300, Reggae: 160, Blues: 80, Latin: 40, World: 12 } }) },
      size: 520e9 },
    { kind: 'books', folder: '/Volumes/Hobbies/Books', found: true, stage: 'reviewed', freed: 0, size: 12e9, last: { review: tidyRun('review', 1, { books: 412, changes: 3, held: [77] }) } },
    { kind: 'movies', folder: '/Volumes/Hobbies/movies', found: true, stage: 'scanned', freed: 412e9, counts: { lean: 310, bloated: 42, queued: 3 }, waiting: 1, size: 1.4e12, shrinking,
      last: { scan: tidyRun('scan', 3, { files: 355, bloated: 45, saving: 380e9, reasons: { 'video is H264': 41, 'uncompressed or lossless audio': 12, '2 extra audio tracks': 9 } }),
        'genre-counts': tidyRun('genre-counts', 3, { items: 352, unplaced: 0, source: 'Jellyfin', genres: { Drama: 88, Action: 71, Comedy: 60, Thriller: 52, 'Science Fiction': 38, Animation: 24, Horror: 12, Documentary: 7 } }) } },
    { kind: 'tv', folder: '/Volumes/Hobbies/tv', found: true, stage: 'new', freed: 0, size: 820e9 },
    { kind: 'audiobooks', folder: '/Volumes/Hobbies/audiobooks', found: false, stage: 'new', freed: 0 },
  ],
  activity: [
    { at: tidyAt(30), kind: 'music', text: 'Cleaned library swapped in', sub: 'Navidrome paused and backed up' },
    { at: tidyAt(28), kind: 'music', text: 'Navidrome tidied', sub: '558 missing entries removed, full scan' },
    { at: tidyAt(2), kind: 'music', text: 'Nothing went missing', sub: '14,000 songs before = 13,932 songs + 68 songs set aside' },
    { at: tidyAt(1), kind: 'movies', text: 'Movies shrunk', sub: '12 files replaced', action: 'collect', freed: 412e9 },
  ],
  freed: 412e9,
  checks: [
    { id: 'python', name: 'Python 3', ok: true, note: 'Python 3.12', needs: 'all' },
    { id: 'drive', name: 'The Hobbies drive', ok: true, note: '/Volumes/Hobbies', needs: 'all' },
    { id: 'runtime', name: 'Docker', ok: true, note: 'Running' },
    { id: 'gpu', name: 'Graphics for transcoding', ok: true, note: 'None found: Tdarr transcodes on the processor (slower, same result)' },
    { id: 'power', name: 'Power', ok: true, note: 'Plugged in', needs: 'heavy' },
    { id: 'ffmpeg', name: 'ffmpeg and ffprobe', ok: true, note: 'Installed', needs: 'video' },
    { id: 'ffsubsync', name: 'ffsubsync (subtitle timing)', ok: false, note: 'Not installed', fix: 'pip install ffsubsync: subtitles are kept either way, aligned only with it' },
    { id: 'calibredb', name: "Calibre's tools", ok: true, note: 'Installed', needs: 'books' },
  ],
  inbox: { folders: ['/Users/you/Downloads', '/Volumes/Hobbies/downloads'], when: 'arrive', watching: true,
    last: tidyRun('scan', 0.2, { filed: { movies: ['/Volumes/Hobbies/movies/Heat (1995)/Heat (1995).mkv'], music: ['/Volumes/Hobbies/music/Radiohead/OK Computer (1997)'] }, waiting: [{ path: '/Users/you/Downloads/Dune.Part.Two.2024.2160p', why: 'still downloading' }] }) },
  settings: { TIDY_UP: 'true', TIDY_VIDEO_CODEC: 'hevc', TIDY_KEEP_LANGUAGES: 'eng', TIDY_LYRICS: 'embed' }, mediaRoot: '/Volumes/Hobbies',
  reports: '/Users/you/Homelab/reports/media', trash: 'the Trash', tdarr: { movies: 'tidyup-movies', tv: 'tidyup-tv' },
  drive: { name: 'Hobbies', free: 1.2e12, total: 4e12 },
};
// Tdarr away (paused on battery, or stopped): the films' last Collect could not reach it.
// Library's last look at Audiobookshelf's podcasts (app/tidy.go's TidyUp.podcasts): nine, all keeping up; one whose
// feed stopped answering; and Audiobookshelf itself stopped. With the audiobooks' folder there, so the tab shows its cards.
const podTidy = (result, ok = true) => ({ ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)),
  podcasts: { ...tidyRun('tend', 0.2, result, ok), ...(ok ? {} : { why: "Audiobookshelf isn't answering at http://localhost:13378" }) },
  activity: [...tidy.activity, { at: tidyAt(0.5), kind: 'podcasts', text: 'Podcast episodes caught up', sub: '3 episodes · The Daily' }] });
const podsUp = podTidy({ podcasts: 9, fetched: [], put_back: [], behind: [] });
const podsBehind = podTidy({ podcasts: 9, fetched: [], put_back: ['Hardcore History'], behind: [{ title: 'Hardcore History', why: 'Feed not answering' }, { title: 'The Daily', why: "1 episode won't download" }] });
const podsDown = podTidy({}, false);
const tidyAway = { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'movies' ? { ...l, last: { ...l.last, collect: { ...tidyRun('collect', 0.1, {}, false), why: "Tdarr isn't answering at http://localhost:8265: start it from Home (Tdarr), then try again. What's with it stays in its queue" } } } : l)) };
const tidyReview = [
  { id: 12, title: 'dune', changes: [{ field: 'title', old: 'dune', new: 'Dune', reason: 'case' }, { field: 'series', old: '', new: 'Dune', reason: 'online' }], cover: false, held: false },
  { id: 40, title: 'Project Hail Mary (Unabridged)', changes: [{ field: 'title', old: 'Project Hail Mary (Unabridged)', new: 'Project Hail Mary', reason: 'junk' }], cover: false, held: false },
  { id: 77, title: 'Untitled scan', changes: [{ field: 'tags', old: 'Misc', new: 'Fiction', reason: 'online' }], cover: false, held: true },
];
// Library on the mirror with what's Mac-only in each list: a download filed today (Undo), a song already in the library
// (Trash it, Show in Finder), and a books review applied (Undo the last apply).
const mirrorTidyBusy = { mirror: { host: 'Mac mini', os: 'darwin' }, tidy: { ...tidy,
  libraries: tidy.libraries.map((l) => (l.kind === 'books' ? { ...l, stage: 'applied', last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2 }) } } : l)),
  today: [{ id: 'a1', kind: 'movies', title: 'Heat (1995)', where: 'Movies › Heat (1995)', did: ['renamed and filed'], from: '/Users/you/Downloads/Heat.1995.mkv', undo: true, at: tidyAt(2) }],
  needs: [{ path: '/Users/you/Downloads/01. Mustard - Intro.mp3', name: '01. Mustard - Intro.mp3', kind: 'music', why: 'Already in your library: Intro (Perfect Ten). Keep both, or Trash it.' }] } };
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
// Each app's note as AppGuide reads it (internal/docs ReadGuide), for its page before it's installed.
const guides = JSON.parse(readFileSync(join(root, 'app', 'preview', 'guides.json'), 'utf8'));
const mock = { ...mirrorLists, savingsRows, guides, platform: 'MacIntel', tidy, tidyReview, cliSteps, upgrade: { ...upgrade, behind: 0, changes: [], appChanged: false, appCommit: '7d9be080888433f921c9fa860a38b329ac368c88', appBehind: 0 }, catalog, status, setup, settings, host, logs, actionLog, urls, envFor, tests, backups, cliLog, cliPreview, alerts, watchdog, protection, savingsHistory, duplicatiJobs, phones, finances, ledger, history, alertLog, screen: 'status' };
// Finances' tabs are four: Spending holds Transactions and Reports, Plan holds Calendar, Recurring and Paychecks (Pay),
// each in a second row under it. A page by its name, its tab first.
/** The Finances page open, as the sidebar's menu marks it on the computer ("Recurring", "Net worth"). */
const finAt = (page) => page.evaluate(() => document.querySelector('#finMenu [aria-current="page"]')?.textContent.trim() || '');
const finGroups = { Transactions: 'Spending', Reports: 'Spending', Calendar: 'Plan', Recurring: 'Plan', Pay: 'Plan', Paychecks: 'Plan', Goals: 'Plan', Collection: 'Net worth', Accounts: 'Net worth', Investments: 'Net worth' };
// What the household shares with a member (member.go's memberShared), made up.
const householdShared = { currency: 'USD', shares: ['bills', 'subscriptions', 'budgets'], bills: [{ name: 'Made-up Power', kind: 'utility', amount: 120, date: '2026-11-20', every: 'month' }], subscriptions: [{ name: 'Made-up Stream', amount: 15.99, every: 'month' }], budgets: [{ category: 'Groceries', amount: 600, spent: 200, left: 400 }] };

// What the phone's page keeps: localStorage, the IndexedDB databases, and private Finances' one record (privacy.ts).
async function keptInPage(page) {
  return page.evaluate(async () => {
    const all = Object.keys(localStorage).map((k) => k + '=' + localStorage.getItem(k)).join('\n');
    const dbs = indexedDB.databases ? (await indexedDB.databases()).map((d) => d.name) : [];
    const sealed = !dbs.includes('homelab-private') ? 'null' : await new Promise((ok) => {
      const r = indexedDB.open('homelab-private');
      r.onsuccess = () => {
        const db = r.result;
        if (!db.objectStoreNames.contains('sealed')) { db.close(); ok('null'); return; }
        const g = db.transaction('sealed').objectStore('sealed').get('mine');
        g.onsuccess = () => { db.close(); ok(JSON.stringify(g.result ?? null)); };
        g.onerror = () => { db.close(); ok('null'); };
      };
      r.onerror = () => ok('null');
    });
    return { all, dbs, sealed };
  });
}

// Makes a member's Finances private on her phone's page (Private.tsx), with Face ID or, given one, a passphrase:
// answers her recovery code's 16 words, as shown once.
async function makePrivate(page, passphrase) {
  await page.click('#finPrivateOn button:text-is("Make them private…")', { timeout: 5000 });
  if (!/comes from the homelab computer/.test(await page.textContent('#finPrivateLimit'))) throw new Error('the page’s limit is not said');
  await page.click('#finPrivateOn button:text-is("Continue")');
  const words = await page.locator('#finPrivateCode li').allTextContents();
  if (words.length !== 16) throw new Error('the recovery code is not 16 words: ' + words);
  await page.click('#finPrivateOn button:text-is("I wrote them down")');
  const make = page.locator('#finPrivateOn button:text-is("Make them private with Face ID")');
  if (!(await make.isDisabled())) throw new Error('Face ID offered before two words were typed back');
  for (const label of await page.locator('#finPrivateOn label.field').allTextContents()) {
    const n = Number(/Word (\d+)/.exec(label)[1]);
    await page.locator('#finPrivateOn').getByLabel(`Word ${n}`, { exact: true }).fill(words[n - 1]);
  }
  await make.click();
  if (passphrase) {
    await page.waitForSelector('#finPrivateOn [role=alert]:has-text("choose a passphrase instead")', { timeout: 5000 });
    await page.locator('#finPrivateOn').getByLabel('Passphrase', { exact: true }).fill(passphrase);
    await page.locator('#finPrivateOn').getByLabel('The same again').fill(passphrase);
    await page.click('#finPrivateOn button:text-is("Make them private")');
  }
  await page.waitForSelector('#finPrivateOpen', { timeout: 15000 });
  return words;
}

// Tidy Up's sections are its menu in the sidebar on the computer (redesign-loop R9); Inbox is Overview there.
const tidyKeys = { Inbox: 'overview', Overview: 'overview', Music: 'music', Movies: 'movies', TV: 'tv', Books: 'books', Audiobooks: 'audiobooks' };
const tidyItem = (label) => `#tidyMenu .tidymenuitem[data-tab="${tidyKeys[label] || label}"]`;
async function tidyTab(page, label) {
  await page.click(tidyItem(label), { timeout: 5000 });
}
// Settings opens on General (redesign-loop R8): This Mac (This PC on Windows) is a click in its list.
async function thisMachinePage(page) {
  await page.click('#settingsNav .pagebtn[data-page^="This "]', { timeout: 5000 });
}
/** Finances' main action, or one of the rest in the ▾ beside it (the computer's top bar); the phone's header has them as buttons. */
/** A new transaction's form asks who and how much (quick add, the owner, Dec 3): More details opens the rest. */
async function finMore(page) {
  await page.click('#finSheet button:text-is("More details")', { timeout: 5000 });
}
async function finAdd(page, name, opts = {}) {
  await page.waitForSelector('#finRoot .toolbar', { timeout: opts.timeout || 30000 });
  const direct = page.locator(`#finRoot .toolbar > button:text-is("${name}")`);
  if (await direct.isVisible()) return direct.click(opts);
  await page.click('#finRoot .fx-addsplit .fx-addmore', opts);
  return page.click(`#finRoot .fx-addsplit [role=menuitem]:text-is("${name}")`, opts);
}
/**
 * The page a Dashboard card moved to on the computer (the owner, Nov 23; redesign-loop R3): This paycheck to Paychecks,
 * Where it goes and Renewing soon to Recurring, Checking ahead to Calendar, Looking back and Money flow to Reports. The
 * phone's page keeps them on its Dashboard, so there this opens nothing.
 */
const movedTo = { '.fx-txsum': 'Budgets', '.fx-paycheck': 'Paychecks', '.fx-spend': 'Recurring', '.fx-renewing': 'Recurring', '.fx-checking': 'Calendar', '.fx-trend': 'Reports', '.fx-lookback': 'Reports', '.fx-moneyflow': 'Reports' };
/** Money flow (on Reports, it opens on this month) stepped back to a typical month, read from the plan. */
async function flowTypical(page) {
  await page.waitForSelector('#finRoot .fx-moneyflow .fx-periodname', { timeout: 5000 });
  for (let i = 0; i < 40 && (await page.textContent('#finRoot .fx-moneyflow .fx-periodname')) !== 'A typical month'; i++) await page.click('#finRoot .fx-moneyflow button[aria-label="The month before"]');
  await page.waitForSelector('#finRoot .fx-moneyflow .fx-periodname:text-is("A typical month")', { timeout: 5000 });
}
async function finCardPage(page, card, opts = {}) {
  await page.waitForSelector('#finances.active #finRoot .finbody', { timeout: opts.timeout || 30000 });
  if (await page.locator('#finMenu .finmenu').isVisible()) await finTab(page, movedTo[card], opts);
  return page.waitForSelector(`#finances.active ${card}`, { timeout: opts.timeout || 5000 });
}
async function finTab(page, name, opts = {}) {
  // On the computer, Finances' menu in the sidebar (redesign-loop R2); a phone keeps the tabs.
  if (await page.locator('#finMenu .finmenu').isVisible()) {
    const to = name === 'Pay' ? 'Paychecks' : name;
    if (to === 'Recurring' || to === 'Paychecks') {
      if (!(await page.locator(`#finMenu .finsubmenu button:text-is("${to}")`).isVisible())) await page.click('#finMenu .finmenu > li > button:has(span:text-is("Bills & paychecks"))', opts);
      return page.click(`#finMenu .finsubmenu button:text-is("${to}")`, opts);
    }
    return page.click(`#finMenu .finmenu > li > button:has(span:text-is("${to}"))`, opts);
  }
  const group = finGroups[name];
  if (!group) return page.click(`#finRoot > .seg button:text-is("${name}")`, opts);
  await page.click(`#finRoot > .seg button:text-is("${group}")`, opts);
  return page.click(`#finRoot .fx-subtabs .seg button:text-is("${name === 'Pay' ? 'Paychecks' : name}")`, opts);
}
/** Opens a Status page (Analytics, Subscriptions, a category) from its menu: the sidebar's, or on a phone its dropdown. */
async function toStatusPart(page, key) {
  // Whichever shows: the sidebar's button on the computer, the dropdown on a phone (the other is in the page, hidden).
  await page.waitForFunction((k) => [document.querySelector(`#statusSide button[data-key="${k}"]`), document.querySelector('#statusChips .sidedropbtn')].some((e) => e?.checkVisibility()), key, { timeout: 8000 });
  if (await page.isVisible(`#statusSide button[data-key="${key}"]`)) return page.click(`#statusSide button[data-key="${key}"]`);
  await page.click('#statusChips .sidedropbtn');
  await page.click(`#statusChips .sidemenulist button[data-key="${key}"]`);
}
/** Picks a screen as a person would: Backups through Status' menu, the rest by their button in the strip. */
async function pickScreen(page, screen) {
  if (screen === 'backups') return toBackups(page);
  if (screen === 'setup') return toSetup(page);
  await page.click(`nav button[data-screen="${screen}"]`);
}
/** Setup, a page of Settings (the owner, Nov 28): Settings first, then Setup in its list. */
async function toSetup(page) {
  if (!(await page.evaluate(() => !!document.querySelector('nav > button[data-screen="settings"].active')))) await page.click('nav > button[data-screen="settings"]');
  await page.click('#settingsNav .pagebtn[data-page="Setup"]', { timeout: 5000 });
  await page.waitForSelector('#setup.screen.active', { timeout: 5000 });
}
/** Backups, an item in Status' menu: Status first from another screen. */
async function toBackups(page) {
  if (!(await page.evaluate(() => !!document.querySelector('nav > button[data-screen="status"].active')))) await page.click('nav > button[data-screen="status"]');
  await toStatusPart(page, 'backups');
  await page.waitForSelector('#backups.screen.active', { timeout: 5000 });
}
/** Find an app on Status (Choose apps folded into it, the owner, Nov 25): All apps, with what's typed in its box. */
async function findApp(page, text = '') {
  await page.evaluate(() => window.__emit('navigate', 'choose'));
  await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 5000 });
  await page.fill('#statusPart .catfind input', text);
}
/** Home's overview once read: its category card's rows (the overview's only list since the owner, Dec 4). */
const homeRows = '#statusPanelCard .ovrow';
/** An installed app's tile, on All apps (where every app is, Home's list of every app gone, the owner, Dec 4). */
/** An installed app's page, from its tile on All apps. */
async function openAppPage(page, name) {
  await (await appTile(page, name)).locator('.catname').click();
  await page.waitForSelector('#app.active', { timeout: 5000 });
}
/** What an app's tile says of its state (its line's whole words, on hover where they're cut). */
async function tileWords(page, name) {
  const tile = await appTile(page, name);
  return (await tile.locator('.catline').getAttribute('title')) || (await tile.locator('.catline').textContent()) || '';
}
async function appTile(page, name) {
  await findApp(page, '');
  const tile = page.locator(`#statusPart .cattile:not(.toadd):has(.catname:text-is("${name}"))`).first();
  await tile.waitFor({ timeout: 5000 });
  await tile.scrollIntoViewIfNeeded();
  return tile;
}
/** An app's page to add, from its tile: its head, facts, what to know, and the plan with Install. */
async function installSheet(page, id) {
  await page.click(`#statusPart .cattile.toadd[data-app="${id}"] .catname`);
  await page.waitForSelector('#status[data-part="add"] #storeHead h1', { timeout: 5000 });
}
/** Back from that page, by its breadcrumbs' back button. */
async function closeSheet(page) {
  await page.click('#shellNav button.back');
  await page.waitForSelector('#statusStore', { state: 'hidden', timeout: 5000 });
}
/** An app's page to add, from All apps. */
async function pick(page, id) { await findApp(page, ''); await installSheet(page, id); }
/** An account's form, from Net worth: its row opens the account's own page, whose Edit opens the form. */
async function acctForm(page, row, opts = {}) {
  await page.click(row, opts);
  await page.click('#finRoot .fx-account button:text-is("Edit")', { timeout: 5000 });
}
// Scrolls a picture so a card starts whole just below the shell's bar, never cut by it ("centre" sliced the cards above).
async function underBar(page, selector) {
  for (let i = 0; i < 2; i++) { // twice: the bar holds still once it sticks
    await page.evaluate((sel) => {
      const el = document.querySelector(sel);
      const bar = document.querySelector('.shellnav')?.getBoundingClientRect().bottom || 0;
      let box = el.parentElement;
      while (box && !(box.scrollHeight > box.clientHeight && /auto|scroll/.test(getComputedStyle(box).overflowY))) box = box.parentElement;
      (box || document.scrollingElement).scrollTop += el.getBoundingClientRect().top - bar - 12;
    }, selector);
  }
}

const shots = [
  { name: 'status', screen: 'status', mock: { statusOpen: '' } },
  // An app stopped by itself: the Apps card names it, with Start, Logs and its page; its category's row says so.
  { name: 'status-stopped', screen: 'status', mock: stoppedByItself() },
  // Status › Subscriptions (the owner, Nov 25): each app beside the paid service it replaces, at its price.
  { name: 'status-subscriptions', screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="subscriptions"]', { timeout: 5000 }); await page.waitForSelector('#subNow .subtile', { timeout: 5000 }); } },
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
  { name: 'settings', screen: 'settings', before: async (page) => { await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 }); await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Test")'); await page.waitForTimeout(500); } },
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
  // Tidy Up: what to do next beside the drive, the shelf of libraries, and Music's own tab with its steps.
  { name: 'tidy', screen: 'tidy' },
  // Movies' tab: its Space card beside Genres, the two-up row Tidy Up's look lines up with Finances' (L4).
  { name: 'tidy-movies', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Movies'); await page.waitForSelector('#tidy .tidyspace', { timeout: 5000 }); await underBar(page, '#tidy .tidyshrink'); } },
  // Overview's Genres, its library picked with Finances' switch (L4).
  { name: 'tidy-genres', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Inbox'); await page.waitForSelector('#tidy .tidybottom .tidygenres', { timeout: 5000 }); await underBar(page, '#tidy .tidyshelf'); } },
  { name: 'tidy-music', screen: 'tidy', before: async (page) => { await tidyTab(page, 'Music'); await page.waitForSelector('#tidy .tidytrack', { timeout: 5000 }); } },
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

// Opens every pop-up it finds on the screen and says which is cut off, out of the window, covered, or far from what opened it.
const popupsWhole = async () => {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const vis = (e) => e && e.checkVisibility() && e.getBoundingClientRect().width > 0;
  const out = [];
  const name = (e) => (e.getAttribute('aria-label') || e.title || e.textContent || e.className || e.tagName).trim().slice(0, 40);
  const checkBox = (what, box, items, trigger) => {
    const r = box.getBoundingClientRect();
    if (r.left < -1 || r.top < -1 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1) out.push(`${what}: out of the window ${Math.round(r.left)},${Math.round(r.top)}–${Math.round(r.right)},${Math.round(r.bottom)} in ${innerWidth}×${innerHeight}`);
    const main = document.querySelector('main')?.getBoundingClientRect();
    if (trigger) {
      const t = trigger.getBoundingClientRect();
      const gap = Math.max(0, r.left - t.right, t.left - r.right, r.top - t.bottom, t.top - r.bottom);
      if (gap > 40) out.push(`${what}: ${Math.round(gap)}px away from its trigger`);
    }
    for (const it of items) {
      const b = it.getBoundingClientRect();
      if (box.scrollHeight > box.clientHeight + 1 && (b.top < r.top || b.bottom > r.bottom)) continue; // scrolled out of a scrolling menu

      for (const [x, y] of [[b.left + 4, b.top + b.height / 2], [b.right - 4, b.top + b.height / 2]]) {
        const at = document.elementFromPoint(x, y);
        if (!at || !box.contains(at)) { out.push(`${what}: "${name(it)}" covered by ${at ? (at.id || at.className || at.tagName) : 'nothing (offscreen)'}`); break; }
      }
    }
  };
  // Menus behind a button.
  for (const btn of [...document.querySelectorAll('[aria-haspopup]')].filter(vis)) {
    const pops = '[role=menu],[role=listbox],.menu,.sidemenulist';
    const before = new Set([...document.querySelectorAll(pops)].filter(vis));
    btn.scrollIntoView({ block: 'center' });
    btn.click(); await sleep(150);
    const menus = [...document.querySelectorAll(pops)].filter((m) => vis(m) && !before.has(m));
    if (!menus.length) out.push(`menu of "${name(btn)}": nothing opened`);
    for (const m of menus) checkBox(`menu of "${name(btn)}"`, m, [...m.querySelectorAll('[role=menuitem],[role=option],button')].filter(vis), btn);
    document.activeElement?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); await sleep(80);
    if (btn.getAttribute('aria-expanded') === 'true') { btn.click(); await sleep(80); }
  }
  // Hover cards.
  for (const t of [...document.querySelectorAll('[aria-describedby]')].filter(vis)) {
    const card = document.getElementById(t.getAttribute('aria-describedby'));
    if (!card || !card.classList.contains('hovercard')) continue;
    t.scrollIntoView({ block: 'center' });
    t.dispatchEvent(new FocusEvent('focus')); t.focus(); await sleep(80);
    if (vis(card)) checkBox(`hover card of "${name(t)}"`, card, [card], t);
    t.blur(); await sleep(30);
  }
  // Right-click menus on rows and tiles.
  for (const row of [...document.querySelectorAll('#statusRows tr, .cattile, .tile')].filter(vis).slice(0, 3)) {
    row.scrollIntoView({ block: 'center' });
    const r = row.getBoundingClientRect();
    row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: r.left + 20, clientY: r.top + r.height / 2 })); await sleep(120);
    const m = document.querySelector('.rowmenu');
    if (vis(m)) { checkBox(`right-click menu of "${name(row)}"`, m, [...m.querySelectorAll('[role=menuitem]')], null);
      const mr = m.getBoundingClientRect(); if (Math.abs(mr.left - (r.left + 20)) > 40 && Math.abs(mr.right - (r.left + 20)) > 40) out.push(`right-click menu of "${name(row)}": opened ${Math.round(mr.left - r.left - 20)}px from the pointer`); }
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); await sleep(50);
  }
  return out;
};

// The shared layout check (CLAUDE.md, *UI Definition of Done*; the owner, Nov 29): on the screen showing, it fails with
// each culprit's selector and box when a visible child spills out of its card or panel, two controls side by side
// overlap, the page scrolls sideways, a button's label is cut without an ellipsis meant, or more than one main button
// is in view. 2px of slack for subpixel rounding. opts.allow: selectors left out (a table meant to scroll sideways, a
// card's own hover pop-up); opts.primaries: how many main buttons may show (1).
async function assertCleanLayout(page, opts = {}) {
  const found = await page.evaluate((o) => {
    const out = [];
    const slack = 2;
    const root = document.querySelector('.screen.active') || document.body;
    const allowed = (e) => (o.allow || []).some((sel) => e.closest(sel));
    const shown = (e) => {
      if (!e.checkVisibility || !e.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return false;
      const r = e.getBoundingClientRect();
      return r.width > 2 && r.height > 2;
    };
    const name = (e) => (e.id ? '#' + e.id : e.tagName.toLowerCase() + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\s+/).slice(0, 3).join('.') : ''));
    const path = (e) => { const c = e.closest('[id]'); return (c && c !== e ? name(c) + ' ' : '') + name(e); };
    const box = (r) => `[${Math.round(r.left)},${Math.round(r.top)} ${Math.round(r.width)}×${Math.round(r.height)}]`;
    // Pop-ups, menus and the screen-reader text sit outside their card on purpose.
    const floats = (e) => { for (let x = e; x && x !== document.body; x = x.parentElement) { const p = getComputedStyle(x).position; if (p === 'fixed' || (p === 'absolute' && x !== e && /tip|pop|menu|hover/i.test(x.className))) return true; } return false; };
    const scrolls = (e, card) => { for (let x = e.parentElement; x && x !== card; x = x.parentElement) { const cs = getComputedStyle(x); if (/(auto|scroll)/.test(cs.overflowX + cs.overflowY)) return true; } return false; };
    // 1. A child out of its card.
    for (const card of root.querySelectorAll('.card, .tile, .subtile, .fx-card')) {
      if (!shown(card) || allowed(card)) continue;
      const c = card.getBoundingClientRect();
      for (const e of card.querySelectorAll('*')) {
        if (e.matches('.sr, .sr *, svg *, option') || allowed(e) || !shown(e) || floats(e) || scrolls(e, card)) continue;
        const r = e.getBoundingClientRect();
        if (r.left < c.left - slack || r.right > c.right + slack || r.bottom > c.bottom + slack || r.top < c.top - slack) {
          out.push(`${path(e)} ${box(r)} spills out of ${path(card)} ${box(c)}`);
          break; // its first: the rest are usually the same fault
        }
      }
    }
    // 2. Controls side by side that overlap.
    const controls = [...root.querySelectorAll('button, a[href], input:not([type=hidden]), select, [role=button], .pill[tabindex]')].filter((e) => shown(e) && !allowed(e) && !floats(e));
    const byParent = new Map();
    for (const e of controls) { const k = e.parentElement; byParent.set(k, [...(byParent.get(k) || []), e]); }
    for (const [, list] of byParent) {
      for (let i = 0; i < list.length; i++) for (let j = i + 1; j < list.length; j++) {
        const a = list[i].getBoundingClientRect(), b = list[j].getBoundingClientRect();
        const w = Math.min(a.right, b.right) - Math.max(a.left, b.left), h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
        if (w > slack && h > slack) out.push(`${path(list[i])} ${box(a)} overlaps ${path(list[j])} ${box(b)}`);
      }
    }
    // 3. The page scrolling sideways; a button's label cut without an ellipsis meant.
    for (const e of [document.scrollingElement, root, ...root.querySelectorAll('.finbody, .subpage, main')]) {
      if (e && !allowed(e) && e.scrollWidth > e.clientWidth + slack && !['hidden', 'clip'].includes(getComputedStyle(e).overflowX)) {
        // Which one is too wide: the last (deepest) element reaching past its right edge.
        const edge = e.getBoundingClientRect().left + e.clientWidth;
        const wide = [...e.querySelectorAll('*')].filter((x) => shown(x) && x.getBoundingClientRect().right > edge + slack).pop();
        out.push(`${path(e)} scrolls sideways: ${e.scrollWidth}px in ${e.clientWidth}px${wide ? `, past its edge: ${path(wide)} ${box(wide.getBoundingClientRect())}` : ''}`);
      }
    }
    for (const b of controls.filter((e) => e.matches('button'))) {
      if (b.scrollWidth > b.clientWidth + slack && getComputedStyle(b).textOverflow !== 'ellipsis' && !b.querySelector('[style*="ellipsis"]')) out.push(`${path(b)} "${b.textContent.trim().slice(0, 30)}" cuts its label: ${b.scrollWidth}px in ${b.clientWidth}px`);
    }
    // 4. One main button in view.
    const inView = (r) => r.bottom > 0 && r.right > 0 && r.top < innerHeight && r.left < innerWidth;
    const mains = controls.filter((e) => e.matches('button.primary:not([disabled]), .btn.primary:not([disabled])') && inView(e.getBoundingClientRect()));
    if (mains.length > (o.primaries ?? 1)) out.push(`${mains.length} main buttons in view: ${mains.map((e) => `"${e.textContent.trim()}"`).join(', ')}`);
    return out;
  }, { allow: opts.allow || [], primaries: opts.primaries });
  if (found.length) throw new Error(`layout (${await page.evaluate(() => `${innerWidth}×${innerHeight}`)}): ` + found.slice(0, 6).join('; ') + (found.length > 6 ? ` and ${found.length - 6} more` : ''));
}

// Every screen the beautify handoff touches, at the desktop's standard and narrow sizes (both themes, as every smoke
// runs): assertCleanLayout on each, after the screen settles.
// AdGuard Home's page's "Your devices' DNS" (the owner, Nov 30): the house reaching it at the Mac's address, and the
// owner's house that night, where it answered on the Mac and nothing on the home network reached it (OrbStack).
const dnsReached = { lan: '192.168.1.10', lanAnswers: true, here: true };
const dnsUnreached = { lan: '10.0.0.16', lanAnswers: false, here: true, engine: 'OrbStack', problem: 'AdGuard Home answers on this Mac itself, but nothing on your home network reaches it at 10.0.0.16' };
/** A picture of Movies with its Shrinking card in this state and theme, for the pull request (SMOKE_SHOTS=folder). */
async function shrinkShot(page, state) {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  const theme = await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
  await page.mouse.move(0, 0);
  await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `shrinking-${state}-${theme}.png`) });
}
/** A picture of AdGuard Home's DNS card in this theme, for the pull request (SMOKE_SHOTS=folder). */
async function dnsShot(page, name) {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  const theme = await page.evaluate(() => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
  await page.locator('#appDNS').screenshot({ path: join(process.env.SMOKE_SHOTS, `dns-${name}-${theme}.png`) });
}
// Storage protections (the owner, Dec 2): the Mac and the media drive both at 10% free, said in yellow on Home.
const fillingDisks = [
  { ...host.disks[0], space: '48 GB free of 460 GB (10%)', free: 48e9, total: 460e9, filling: true, grew: 'Lidarr +2.1 GB' },
  { ...host.disks[1], space: '97 GB free of 931 GB (10%)', free: 97e9, total: 931e9, filling: true, grew: 'TV +12 GB, Music +3.0 GB' },
];
/** Opens a page of Settings by its name in the list on the left (an app's page in its fold opens with it). */
async function settingsPage(page, name) {
  await page.waitForSelector('#settingsNav', { timeout: 5000 });
  const btn = page.locator(`#settingsNav .pagebtn[data-page="${name}"]`);
  // An app's page sits in its category's fold, opened first.
  while (!(await btn.count()) && (await page.locator('#settingsNav .navfold[aria-expanded="false"]').count())) await page.locator('#settingsNav .navfold[aria-expanded="false"]').first().click();
  await btn.first().click({ timeout: 5000 });
  await page.waitForTimeout(150);
}
const mirrorFound = [{ name: 'Mac mini', url: 'https://homelab.example.com', via: 'wifi', version: '0.52.0' }, { name: 'Mac mini', url: 'https://homelab.tail0000.ts.net:8099', via: 'tailscale', version: '0.52.0' }];
const noHomelab = { host: { ...host, rootOK: false, kit: true, root: '', newRoot: '/Users/you/Homelab' }, mirrorFound };
const mirrorMock = { mirror: { host: 'Mac mini', os: 'darwin' } };
/** A stack you made (All apps › New stack), in the catalog as the computer reads it in (internal/stacks). */
const ownStack = { id: 'cloud', name: 'Cloud', token: '@cloud', apps: ['nextcloud', 'immich-server', 'vaultwarden', 'syncthing'], own: true };
const withOwnStack = { catalog: { ...catalog, presets: [...catalog.presets, ownStack] } };
/** A pasted compose file read (ReadCompose): two apps, and what each asked that was left out. */
const pastedRead = { apps: [
  { id: 'portainer', name: 'Portainer', image: 'portainer/portainer-ce:2.21', port: 9443, category: 'cloud', description: '', volumes: ['/data'], env: {} },
  { id: 'paperless-db-2', name: 'Paperless db', image: 'postgres:16', port: 0, category: 'cloud', description: '', volumes: [], env: { POSTGRES_PASSWORD: 'x' } },
], left: ['Paperless db: named paperless-db-2 (paperless-db is taken)', 'Portainer: privileged left out', 'Portainer: the Docker socket left out', "Portainer: the host's network left out"] };
/** All apps, scrolled to its stacks. */
async function toStacks(page) {
  await findApp(page, '');
  await page.locator('#statusPart .cattile.newstack').waitFor({ timeout: 5000 });
  await page.locator('#statusPart .cattile.newstack').scrollIntoViewIfNeeded();
}
/** New stack's sheet, from its tile on All apps. */
async function newStack(page) {
  await toStacks(page);
  await page.click('#statusPart .cattile.newstack button:text-is("New")');
  await page.waitForSelector('#stackSheet:not([hidden]) #stackName', { timeout: 3000 });
}
/** A stack's page, from its tile on All apps. */
async function stackPage(page, id) {
  await toStacks(page);
  await page.click(`#statusPart .cattile.set[data-set="${id}"] .catname`);
  await page.waitForSelector('#status[data-part="add"] #storeHead h1', { timeout: 5000 });
}
const layoutScreens = [
  // Pinned apps (the owner, Dec 4: "when i shrink the overview tab this pops up. It shouldn't show the pinned").
  ['Home › Overview, with pinned apps', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); },
    { mock: { status: { ...status, pinned: ['navidrome', 'vaultwarden', 'immich-server'] } } }],
  ['All apps, its stacks', 'status', toStacks, { mock: withOwnStack }],
  ['New stack', 'status', async (page) => { await newStack(page); await page.fill('#stackName', 'Cloud'); for (const id of ['nextcloud', 'vaultwarden']) await page.check(`#stackSheet input[data-app="${id}"]`); }],
  ['New stack, a compose file read', 'status', async (page) => {
    await newStack(page); await page.fill('#stackName', 'Docs'); await page.click('#stackSheet .stackpaste summary');
    await page.fill('#stackCompose', 'services:\n  portainer:\n    image: portainer/portainer-ce:2.21\n'); await page.click('#stackRead');
    await page.waitForSelector('#stackSheet .stackleft li', { timeout: 3000 });
  }, { mock: { pasted: pastedRead } }],
  ['A stack you made', 'status', (page) => stackPage(page, 'cloud'), { mock: withOwnStack }],
  ['Edit stack', 'status', async (page) => { await stackPage(page, 'cloud'); await page.click('#stackEdit'); await page.waitForSelector('#stackSheet:not([hidden]) #stackRemove', { timeout: 3000 }); }, { mock: withOwnStack }],
  ["The proxy's page, what CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.locator('#appStopped li').first().waitFor({ timeout: 5000 }); await page.locator('#appStopped').scrollIntoViewIfNeeded(); }],
  ["The proxy's page, everything CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.click('#stoppedMore', { timeout: 5000 }); await page.waitForSelector('#stoppedSheet:not([hidden])', { timeout: 3000 }); }],
  ['Open a homelab', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); }, { mock: noHomelab }],
  ['Open a homelab, none found', 'setup', async (page) => { await page.click('#openMirror', { timeout: 5000 }); await page.waitForSelector('#mirrorNone button', { timeout: 5000 }); await page.click('#mirrorAddress'); }, { mock: { ...noHomelab, mirrorFound: [] } }],
  ['Open a homelab, the code', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button'); await page.fill('#mirrorCode', 'ABCD2345'); }, { mock: noHomelab }],
  ['Open a homelab, a code refused', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button'); await page.fill('#mirrorCode', 'ABCD2345'); await page.click('#mirrorConnect'); await page.waitForSelector('#mirrorError', { timeout: 3000 }); },
    { mock: { ...noHomelab, pairError: 'that code is not one the computer made, or it ran out' } }],
  ['The mirror › Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); await page.waitForSelector('#footMirror .dot.ok', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Settings › General', 'settings', async (page) => { await settingsPage(page, 'General'); await page.waitForSelector('#genMirror', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Settings › This Mac', 'settings', async (page) => { await settingsPage(page, 'This Mac'); await page.waitForSelector('#uninstallHostOnly', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Home › Backups, moving', 'status', async (page) => { await toStatusPart(page, 'backups'); await page.click('#moveCard summary', { timeout: 5000 }); await page.waitForSelector('#moveHostOnly', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['The mirror › Library', 'tidy', async (page) => { await page.waitForSelector('#tidyRoot .tidytodo .hostonly', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['The mirror › Library, with what is Mac-only in its lists', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyneedslook li', { timeout: 5000 }); }, { mock: mirrorTidyBusy }],
  ['The mirror › Library › Books, applied', 'tidy', async (page) => { await tidyTab(page, 'Books'); await page.waitForSelector('#tidyReview .hostonly', { timeout: 5000 }); }, { mock: mirrorTidyBusy }],
  ['The mirror › Library › Folders and when', 'tidy', async (page) => { await page.waitForSelector('#tidyRoot .tidytodo', { timeout: 5000 }); await page.click('#tidy .tidyfoldersbtn'); await page.waitForSelector('#tidy .tidyinbox .hostonly', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['Home › Overview, disks getting full', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusMac .diskfull', { timeout: 5000 }); }, { mock: { host: { ...host, disks: fillingDisks } } }],
  ['Settings › Storage', 'settings', async (page) => { await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 }); await page.waitForSelector('#setting-DISK_CLEANUP', { state: 'visible', timeout: 5000 }); }],
  // Every page of Settings (the owner, Dec 2: said little, as System Settings does).
  ...['Automatic care', 'Alerts', 'Reaching the apps', 'This Mac', 'Appearance', 'People', 'Devices', 'Library', 'Vaultwarden', 'Immich', 'Other apps'].map((name) => [`Settings › ${name}`, 'settings', async (page) => { await settingsPage(page, name); }]),
  ['Settings › Devices, pairing', 'settings', async (page) => { await settingsPage(page, 'Devices'); await page.click('#pairPhone'); await page.waitForSelector('#pairing img', { timeout: 5000 }); }],
  ['Settings, searching', 'settings', async (page) => { await page.waitForSelector('#settingsNav', { timeout: 5000 }); await page.fill('#settingsSearch', 'backup'); await page.waitForTimeout(200); }],
  ['Home › Overview', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 5000 }); }],
  // Check now's icon beside Find an app, with the warning across the top; then while it runs.
  ["Home › Overview, the DNS warning", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusDNS', { timeout: 8000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } } }],
  ['Home › Overview, checks couldn’t run', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); await page.click('#checkNow'); await page.waitForSelector('#checkNow.failed', { timeout: 5000 }); await page.mouse.move(0, 0); },
    { mock: { checkNowError: 'Docker isn’t answering', checkNowMs: 100 } }],
  ['Home › Overview, checking now', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusDNS', { timeout: 8000 }); await page.click('#checkNow'); await page.waitForSelector('#checkNow.checking', { timeout: 2000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNowMs: 60000 } }],
  ['Home › Subscriptions', 'status', async (page) => { await toStatusPart(page, 'subscriptions'); await page.waitForSelector('#subNow .subtile', { timeout: 5000 }); }],
  // The owner's picture, Nov 29: The last minute's charts ran past their card, and the page scrolled sideways.
  ['Home › Analytics', 'status', async (page) => {
    // A minute of readings first (Home samples every 10 seconds), so The last minute draws its charts.
    await page.clock.install();
    await page.reload();
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antMem', { timeout: 5000 });
    await page.clock.runFor(65000);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    // The chart and its marks inside their card, whatever the engine makes of the SVG's own width.
    const out = await page.$$eval('#statusPart .antimeline', (fs) => fs.map((f) => { const c = f.closest('.card').getBoundingClientRect(), r = f.querySelector('.antplot').getBoundingClientRect(), m = f.querySelector('.antmarks').getBoundingClientRect(); return r.right > c.right + 2 || m.right > c.right + 2 ? `${Math.round(r.right)}/${Math.round(m.right)} past ${Math.round(c.right)}` : ''; }).filter(Boolean));
    if (out.length) throw new Error('The last minute runs past its card: ' + out.join(', '));
  }, { mock: { usageSeries } }],
  ['Library › Inbox', 'tidy', async (page) => { await tidyTab(page, 'Inbox'); }],
  ['Library › Movies, Tdarr not answering', 'tidy', async (page) => { await tidyTab(page, 'Movies'); await page.waitForSelector('#tidy .tidyshrink .warn', { timeout: 5000 }); }, { mock: { tidy: tidyAway } }],
  ...['Music', 'Movies', 'TV', 'Books', 'Audiobooks'].map((t) => [`Library › ${t}`, 'tidy', async (page) => { await tidyTab(page, t); }]),
  ...[['all keeping up', podsUp], ['two behind', podsBehind], ['Audiobookshelf stopped', podsDown]].map(([state, t]) => [`Library › Audiobooks, podcasts ${state}`, 'tidy',
    async (page) => { await tidyTab(page, 'Audiobooks'); await page.waitForSelector('#tidy .tidypodcasts', { timeout: 5000 }); }, { mock: { tidy: t } }]),
  ['Finances › Dashboard', 'finances', async (page) => { await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 }); }],
  ...['Transactions', 'Budgets', 'Recurring', 'Pay', 'Calendar', 'Accounts', 'Net worth', 'Investments', 'Goals', 'Reports'].map((t) => [`Finances › ${t}`, 'finances', async (page) => { await finTab(page, t); await page.waitForTimeout(300); }]),
  // F13: Everything else opened, a budget rolling over; Budgets' form after From what was spent.
  ['Finances › Budgets, everything else open', 'finances', async (page) => { await finTab(page, 'Budgets'); await page.click('.fx-budgets li:has(.grow > strong:text-is("Everything else")) button', { timeout: 5000 }); await page.waitForSelector('.fx-budgets .fx-restlead', { timeout: 5000 }); },
    { mock: { finances: { ...finances, unbudgeted: { start: '2026-10-01', last: '2026-10-31', spent: 152.4, categories: [{ category: 'Utilities', spent: 95 }, { category: 'Shopping', spent: 44.9 }, { category: '', spent: 12.5 }] }, budgets: finances.budgets.map((b) => (b.category === 'Food' ? { ...b, amount: 640, rolled: 40, left: 490.15 } : b)) } } }],
  ['Finances › Budgets, made from what was spent', 'finances', async (page) => { await finTab(page, 'Budgets'); await page.click('.fx-budgets button:text-is("Edit budgets")', { timeout: 5000 }); await page.click('#finSheet button:text-is("From what was spent")', { timeout: 5000 }); },
    { mock: { finances: { ...finances, budgetIdeas: [{ category: 'Shopping', amount: 120 }, { category: 'Utilities', amount: 100 }, { category: 'Health', amount: 40 }] } } }],
  // Bank sync (SimpleFIN, opt-in): connecting, and an account read from the bank.
  ['Finances › From the bank, connecting', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.click('.fx-transactions #fromBank', { timeout: 5000 }); await page.waitForSelector('#bankCode', { timeout: 5000 }); }],
  ['Finances › From the bank', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.click('.fx-transactions #fromBank', { timeout: 5000 }); await page.waitForSelector('#finSheet .importlist li', { timeout: 5000 }); }, { mock: { bankOn: true } }],
  ['Finances › Dashboard, to review', 'finances', async (page) => { await page.waitForSelector('.fx-dash .fx-review li', { timeout: 5000 }); }, { mock: { ledger: reviewLedger } }],
  ['Finances › Transactions, to review', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.waitForSelector('.fx-review li', { timeout: 5000 }); await page.selectOption('.fx-review li:has-text("Corner Bakery") select', 'Eating out'); await page.waitForSelector('.fx-review .fx-reviewed', { timeout: 5000 }); }, { mock: { ledger: reviewLedger } }],
  ...['Chase Checking', 'Chase Freedom'].map((name) => [`Finances › Accounts › ${name}`, 'finances', async (page) => { await finTab(page, 'Accounts'); await page.click(`#finRoot .fx-accounts li:has(strong:text-is("${name}")) .rowopen`, { timeout: 5000 }); await page.waitForSelector('#finRoot .fx-register', { timeout: 5000 }); }]),
  ['Settings', 'settings', async (page) => { await page.waitForSelector('#settingsNav', { timeout: 5000 }); }],
  // The owner, Dec 1: × beside each yellow pill on Home, and Apply with × on an app's page.
  ['Home › Overview, a yellow warning', 'status', async (page) => { await page.evaluate(() => localStorage.removeItem('homelab.dismissed')); await toStatusPart(page, 'overview'); await page.waitForSelector('#statusPanelCard .ovfix .pillx', { timeout: 5000 }); },
    { mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 3 ? { ...a, settingsChanged: true } : a)) } } }],
  ["An app's page, new settings", 'app:vikunja', async (page) => { await page.evaluate(() => localStorage.removeItem('homelab.dismissed')); await page.waitForSelector('.pagehead .pillact', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', settingsChanged: true } : a)) } } }],
  // The owner, Dec 1, "way less words": Set up your devices… is the way; the per-device list and the router line went.
  ["AdGuard Home's page, the house reaches it", 'app:adguard-home', async (page) => {
    await page.waitForSelector('#appDNS .dnsip', { timeout: 5000 });
    if (await page.locator('#appDNS .dnshow, #appDNS :text("Set it as your router")').count()) throw new Error('the per-device steps are still on the card beside Set up your devices…');
  }, { mock: { homeDNS: dnsReached } }],
  ["AdGuard Home's page, the relay answering", 'app:adguard-home', async (page) => { await page.waitForSelector('#appDNS input.switch:checked', { timeout: 5000 }); }, { mock: { homeDNS: { ...dnsReached, relayOn: true } } }],
  ["AdGuard Home's page, setting up the devices", 'app:adguard-home', async (page) => { await page.click('#appDNS button:text-is("Set up your devices…")'); await page.click('#appDNS .dnsnav button:text-is("Next")'); await page.waitForSelector('#appDNS .dnssteps li.now:nth-child(2)', { timeout: 5000 }); }, { mock: { homeDNS: { ...dnsReached, relayOn: true } } }],
  ["AdGuard Home's page, the house can't reach it", 'app:adguard-home', async (page) => { await page.waitForSelector('#appDNS .dnsstate.bad', { timeout: 5000 }); }, { mock: { homeDNS: dnsUnreached } }],
];
const layoutSmokes = layoutScreens.flatMap(([label, screen, go, extra]) => [[1280, 800], [1024, 720]].map(([w, h]) => ({
  name: `Layout: ${label} at ${w}×${h}`, screen, ...(extra || {}), run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await go(page);
    await page.waitForTimeout(250);
    await assertCleanLayout(page, layoutAllow[label] || {});
    // The whole screen in the picture a pull request shows (SMOKE_SHOTS): the window made tall enough to hold it.
    if (process.env.SMOKE_SHOTS) await page.setViewportSize({ width: w, height: Math.max(h, await page.evaluate(() => document.querySelector('main').scrollHeight + 60)) });
  } })));
// Where a screen may break a rule on purpose, and why.
const layoutAllow = {};
// The web page's screens (the owner, Dec 3: "i meant ipad, web browser, iphone. it's all pretty rough all around"), at an
// iPhone's, an iPad's upright (a mini's and an Air's) and an iPad's on its side, from a device that may make changes.
/** Opens a page of Settings on the web page: from the list on the left, or on an iPhone from its pop-up of pages. */
async function webSettingsPage(page, name) {
  await page.waitForSelector('#settings.active #generalCard .genboard', { timeout: 5000 });
  if (await page.isVisible('#settingsPick select')) await page.selectOption('#settingsPick select', name);
  else await settingsPage(page, name);
  await page.waitForTimeout(200);
}
const webLayoutScreens = [
  ['All apps, its stacks', 'status', toStacks, { mock: withOwnStack }],
  ['New stack', 'status', async (page) => { await newStack(page); await page.fill('#stackName', 'Cloud'); await page.check('#stackSheet input[data-app="nextcloud"]'); }],
  ['A stack you made', 'status', (page) => stackPage(page, 'cloud'), { mock: withOwnStack }],
  ['An app to add, with its notes', 'status', async (page) => { await toStatusPart(page, 'network'); await page.click('.cattile.toadd[data-app="tailscale"]', { timeout: 5000 }); await page.locator('.storeabout').waitFor({ timeout: 5000 }); },
    { mock: { guides: { ...guides, tailscale: guides.kopia } } }],
  ["The proxy's page, what CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.locator('#appStopped li').first().waitFor({ timeout: 5000 }); await page.locator('#appStopped').scrollIntoViewIfNeeded(); }],
  ['Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); }],
  ['Home, the DNS warning', 'status', async (page) => { await page.waitForSelector('#statusDNS', { timeout: 8000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } } }],
  ...['analytics', 'subscriptions', 'backups', 'network'].map((part) => [`Home › ${part}`, 'status', async (page) => { await toStatusPart(page, part); await page.waitForTimeout(500); }]),
  ["An app's page", 'app:vikunja', async (page) => { await page.waitForSelector('.pagehead', { timeout: 5000 }); }],
  ...['General', 'This Mac', 'Storage', 'Devices', 'Alerts'].map((name) => [`Settings › ${name}`, 'settings', async (page) => { await webSettingsPage(page, name); }]),
  // F12: Goals joined Plan, Investments Net worth; four in each row of the phone's tabs.
  ...['Goals', 'Investments'].map((t) => [`Finances › ${t}`, 'finances', async (page) => { await finTab(page, t, { timeout: 5000 }); await page.waitForTimeout(300); }, { phone: ['companion', 'finances'] }]),
];
const webLayoutSmokes = webLayoutScreens.flatMap(([label, screen, go, extra]) => [[390, 844], [768, 1024], [820, 1180], [1180, 820]].map(([w, h]) => ({
  name: `Layout: the web page's ${label} at ${w}×${h}`, screen, phone: ['companion', 'can-change'], ...(extra || {}), run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await go(page);
    await page.waitForTimeout(250);
    await assertCleanLayout(page, {});
    if (process.env.SMOKE_SHOTS) await page.setViewportSize({ width: w, height: Math.max(h, await page.evaluate(() => document.querySelector('main').scrollHeight + 60)) });
  } })));

// The mirror (app/mirror.go, the owner, Dec 3: "a 1:1 mirror of the Mac app running"): a computer without a homelab
// first offers the ones found, then the Mac's code; a mirror's every call goes to the Mac, and what only someone at the
// Mac may do says Only on the Mac where its button would be, never a call that fails.
const mirrorSmokes = [
  { name: 'Open a homelab: a computer without one offers the Macs found, then This computer', screen: 'setup', mock: noHomelab, run: async (page) => {
    await page.waitForSelector('#mirrorSheet:not([hidden]) #mirrorFound .mirrorrow[data-via]', { timeout: 5000 });
    const rows = await page.$$eval('#mirrorFound .mirrorrow', (rs) => rs.map((r) => r.querySelector('.mirrorname')?.textContent));
    if (JSON.stringify(rows) !== JSON.stringify(['Mac miniSame Wi-Fi', 'Mac miniTailscale', 'This computerMake a new homelab here'])) throw new Error('Open a homelab lists ' + JSON.stringify(rows));
    if ((await page.locator('#mirrorSheet button.primary').count()) !== 1) throw new Error('Open a homelab has more than one main button');
    await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button');
    await page.waitForSelector('#mirrorSheet [data-step="code"]', { timeout: 3000 });
    if ((await page.textContent('#mirrorTitle')) !== 'Connect to Mac mini') throw new Error('the code step says ' + await page.textContent('#mirrorTitle'));
    if (!(await page.isDisabled('#mirrorConnect'))) throw new Error('Connect works before the code is typed');
    await page.fill('#mirrorCode', 'abcd2345');
    await page.click('#mirrorConnect');
    await page.waitForFunction(() => window.__MOCK.paired, null, { timeout: 3000 });
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired.url !== 'https://homelab.example.com' || paired.code !== 'ABCD2345' || paired.via !== 'wifi') throw new Error('paired with ' + JSON.stringify(paired));
  } },
  { name: 'Open a homelab: a code the Mac refuses says why; This computer sets up here', screen: 'setup', mock: { ...noHomelab, pairError: 'that code is not one the computer made, or it ran out' }, run: async (page) => {
    await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 });
    await page.click('#mirrorFound .mirrorrow[data-via="tailscale"] button');
    await page.fill('#mirrorCode', 'ZZZZ2222');
    await page.click('#mirrorConnect');
    await page.waitForSelector('#mirrorError', { timeout: 3000 });
    if (!/ran out/.test(await page.textContent('#mirrorError'))) throw new Error('the refusal says ' + await page.textContent('#mirrorError'));
    await page.click('#mirrorSheet button:text-is("Cancel")');
    await page.click('#mirrorHere button');
    if (await page.isVisible('#mirrorSheet')) throw new Error('This computer left the sheet open');
    await page.waitForSelector('#createHomelab', { timeout: 3000 });
  } },
  { name: 'Open a homelab: none found, it waits behind On another computer…', screen: 'setup', mock: { ...noHomelab, mirrorFound: [] }, run: async (page) => {
    // Nothing found: Start your homelab as before, no sheet over it.
    await page.waitForSelector('#createHomelab', { timeout: 5000 });
    await page.waitForTimeout(600);
    if (await page.isVisible('#mirrorSheet')) throw new Error('Open a homelab opened over Start your homelab with nothing found');
    await page.click('#openMirror');
    await page.waitForSelector('#mirrorNone button:text-is("Look again")', { timeout: 5000 });
    await page.click('#mirrorAddress');
    await page.fill('#mirrorAddressField', 'homelab.example.com');
    await page.click('#mirrorSheet button:text-is("Next")');
    if ((await page.textContent('#mirrorTitle')) !== 'Connect to homelab.example.com') throw new Error('the code step says ' + await page.textContent('#mirrorTitle'));
  } },
  { name: 'A computer with its own homelab never offers Open a homelab, and shows no mirror', screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    await page.waitForTimeout(400);
    if (await page.isVisible('#mirrorSheet')) throw new Error('Open a homelab on a computer that has one');
    if (await page.locator('#footMirror, #genMirror, #uninstallHostOnly, #moveHostOnly').count()) throw new Error('mirror parts on the Mac itself');
    if (await page.evaluate(() => document.documentElement.classList.contains('mirror'))) throw new Error('marked a mirror');
  } },
  { name: 'The mirror: Home is the Mac\'s, every call goes there, the foot says Mac mini · connected', screen: 'status', mock: mirrorMock, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    await page.waitForFunction(() => document.querySelector('#footMirror')?.textContent === 'Mac mini · connected', null, { timeout: 3000 });
    await page.waitForSelector('#statusMachine', { timeout: 5000 });
    if (!(await page.locator('#statusMachine :text-is("This Mac")').count())) throw new Error('the Mac\'s card on the mirror is not This Mac: ' + (await page.textContent('#statusMachine')).slice(0, 40));
    const M = await page.evaluate(() => ({ calls: window.__MOCK.mirrorCalls || [], local: window.__MOCK.mirrorLocal || [], all: window.__MOCK.calls }));
    if (!M.calls.includes('StatusBoard') && !M.calls.includes('Status')) throw new Error('Home did not ask the Mac: ' + M.calls.join(', '));
    const hostOnly = await page.evaluate(() => window.__MOCK.hostOnly);
    const leaked = M.calls.filter((c) => hostOnly.includes(c));
    if (leaked.length) throw new Error('asked the Mac for what only someone at it may do: ' + leaked.join(', '));
    if (!M.local.includes('Appearance')) throw new Error('the look is this computer\'s own, but was not read here: ' + M.local.join(', '));
    if (M.calls.includes('Appearance')) throw new Error('asked the Mac for this computer\'s look');
    if (await page.isVisible('#error')) throw new Error('a failure on the mirror\'s Home: ' + await page.textContent('#error'));
  } },
  { name: 'The mirror: Take off, Move and the report say Only on the Mac where their buttons were', screen: 'settings', mock: mirrorMock, run: async (page) => {
    await settingsPage(page, 'This Mac');
    if ((await page.textContent('#uninstallHostOnly')) !== 'Only on the Mac') throw new Error('Take off on the mirror: ' + await page.textContent('#uninstallCard'));
    if (await page.locator('#uninstallOpen').count()) throw new Error('Take off… is still on the mirror');
    await page.click('#report');
    await page.waitForSelector('#reportHostOnly', { timeout: 5000 });
    if (await page.locator('#reportActions button').count()) throw new Error('Show in Finder or Email on the mirror');
    await page.click('nav button[data-screen="status"]');
    await toStatusPart(page, 'backups');
    await page.click('#moveCard summary', { timeout: 5000 });
    await page.waitForSelector('#moveHostOnly', { timeout: 5000 });
    if (await page.locator('#moveOut, #moveIn').count()) throw new Error('Move out or Move in still on the mirror');
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
  } },
  // Library on the mirror (the owner, Dec 4): the Mac's own screen, each read and job asked of the Mac; what removes media,
  // every Undo, and the Mac window's own (its pickers, Show in Finder, drops) say Only on the Mac in place, or are left out of a list.
  { name: 'The mirror: Library is the Mac\'s, its jobs run there, its removals and Undo stay there; General has Disconnect', screen: 'tidy', mock: mirrorMock, run: async (page) => {
    await page.waitForSelector('#tidyRoot h1:text-is("Library")', { timeout: 5000 });
    if (await page.locator('#mirrorTidy').count()) throw new Error('the Only on the Mac stand-in is still there');
    await page.waitForSelector('#tidyRoot .tidytodo', { timeout: 5000 });
    // Free the old music library removes the old one: Only on the Mac where Free it… was.
    const free = page.locator('#tidyRoot .tidytodo li', { hasText: 'Free the old music library' });
    if ((await free.locator('.hostonly').textContent()) !== 'Only on the Mac') throw new Error('Free the old music library on the mirror: ' + await free.textContent());
    if (await page.locator('#tidyRoot button:text-is("Free it…")').count()) throw new Error('Free it… is on the mirror');
    // Recently done keeps its lines, without Undo.
    await page.waitForSelector('#tidyRoot .tidydone li', { timeout: 3000 });
    if (await page.locator('#tidyRoot .tidydone button:text-is("Undo")').count()) throw new Error('Undo on the mirror');
    if (await page.locator('#tidy button:text-is("Choose files…")').count()) throw new Error('Choose files… on the mirror');
    await page.click('#tidy .tidyfoldersbtn');
    const add = page.locator('#tidy .tidyinbox li', { hasText: 'Add a folder…' });
    await add.waitFor({ timeout: 3000 });
    if ((await add.locator('.hostonly').textContent()) !== 'Only on the Mac' || await add.locator('button').count()) throw new Error('Add a folder… on the mirror: ' + await add.textContent());
    // A job the mirror may run: asked of the Mac, its card shown here.
    await page.click('#tidy .tidyfoldersbtn');
    await page.click('#tidy button:text-is("Tidy up now")');
    await page.waitForSelector('#tidy .tidyinboxbar, #tidyJob', { timeout: 5000 });
    const M = await page.evaluate(() => ({ calls: window.__MOCK.mirrorCalls || [], hostOnly: window.__MOCK.hostOnly }));
    for (const c of ['TidyUp', 'TidyRun']) if (!M.calls.includes(c)) throw new Error(`${c} was not asked of the Mac: ${M.calls.join(', ')}`);
    const leaked = M.calls.filter((c) => M.hostOnly.includes(c));
    if (leaked.length) throw new Error('asked the Mac for what only someone at it may do: ' + leaked.join(', '));
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
    await page.click('nav button[data-screen="settings"]');
    await settingsPage(page, 'General');
    await page.click('#mirrorForget');
    await page.waitForFunction(() => window.__MOCK.forgot, null, { timeout: 3000 });
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
  } },
  // A figure and its unit on one line in each library's tile (12 GB, never 12 / GB), at the window's narrowest size.
  { name: 'Library\'s tiles keep each figure with its unit at 1024', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    await page.waitForSelector('#tidyRoot .tidytilefacts', { timeout: 5000 });
    const split = await page.evaluate(() => {
      const out = [];
      for (const el of document.querySelectorAll('#tidyRoot .tidytilefacts')) {
        const node = el.firstChild;
        if (!node || node.nodeType !== 3) continue;
        for (const m of node.data.matchAll(/(\d[\d.,]*)[\s\u00a0]+([A-Za-z]+)/g)) {
          const top = (a, b) => { const r = document.createRange(); r.setStart(node, a); r.setEnd(node, b); return r.getClientRects()[0]?.top; };
          const at = m.index, unit = at + m[0].length - m[2].length;
          if (top(at, at + m[1].length) !== top(unit, unit + m[2].length)) out.push(m[0]);
        }
      }
      return out;
    });
    if (split.length) throw new Error('a unit on a line of its own: ' + split.join(', '));
  } },
  { name: 'The mirror: Library\'s lists leave out Trash it, Show in Finder and Undo; Books says Only on the Mac for its Undo', screen: 'tidy', mock: mirrorTidyBusy, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneedslook li:has(strong:text-is("01. Mustard - Intro.mp3"))';
    await page.waitForSelector(`${row} button:text-is("Keep both")`, { timeout: 5000 });
    if (await page.locator(`${row} button:text-is("Trash it"), ${row} button:has-text("Show in")`).count()) throw new Error('Trash it or Show in Finder on the mirror: ' + await page.textContent(row));
    await page.waitForSelector('#tidy .tidytoday li:has(strong:text-is("Heat (1995)"))', { timeout: 3000 });
    if (await page.locator('#tidy .tidytoday button:text-is("Undo")').count()) throw new Error('What I did today has Undo on the mirror');
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidyReview .hostonly:text-is("Undo the last apply · Only on the Mac")', { timeout: 5000 });
    if (await page.locator('#tidyReview button:text-is("Undo the last apply")').count()) throw new Error('Undo the last apply on the mirror');
  } },
  { name: 'Library on the Mac itself keeps Free it…, Undo, Add… and Choose files…', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyRoot .tidytodo', { timeout: 5000 });
    if (!(await page.locator('#tidyRoot button:text-is("Free it…")').count())) throw new Error('Free it… is gone on the Mac');
    if (!(await page.locator('#tidyRoot .tidydone button:text-is("Undo")').count())) throw new Error('Undo is gone on the Mac');
    if (!(await page.locator('#tidy button:text-is("Choose files…")').count())) throw new Error('Choose files… is gone on the Mac');
    if (await page.locator('#tidy .hostonly').count()) throw new Error('Only on the Mac on the Mac itself');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector('#tidy .tidyinbox button:text-is("Add…")', { timeout: 3000 });
  } },
  { name: 'The mirror: the foot says not connected when the Mac stops answering', screen: 'status', mock: { mirror: { ...mirrorMock.mirror, reachable: false } }, run: async (page) => {
    await page.waitForFunction(() => document.querySelector('#footMirror')?.textContent === 'Mac mini · not connected', null, { timeout: 3000 });
    if (!(await page.locator('#footMirror .dot.bad').count())) throw new Error('not connected without its red dot');
  } },
];

// An iPhone's screen, in CSS pixels.
const phoneSize = { width: 390, height: 844 };

// A page with the fake backend, the way the app opens it.
async function open(browser, s, look = {}) {
  const ctx = await browser.newContext({ viewport: s.phone ? phoneSize : { width: 1280, height: 800 }, colorScheme: look.scheme || 'light', contrast: look.contrast || 'no-preference', ...(s.locale ? { locale: s.locale } : {}) });
  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  await page.addInitScript({ content: `window.__MOCK = ${JSON.stringify({ ...mock, ...phoneMock(s.phone), ...look.mock, ...s.mock, host: { ...mock.host, ...look.mock?.host, ...s.mock?.host }, screen: s.screen })};\n${readFileSync(join(here, 'mock.js'), 'utf8')}` });
  // What happened overnight shows only in the morning: kept hidden in every case but its own (mock.overnight), so a
  // case or a picture is the same whatever the hour it runs at.
  if (!s.mock?.overnight) await page.addInitScript(() => { try { localStorage.setItem('homelab.overnightHidden', new Date().toDateString()); } catch { /* none */ } });
  await page.goto(pathToFileURL(join(root, 'web', 'dist', 'index.html')).href);
  await page.evaluate((c) => document.documentElement.classList.add('preview', ...c), s.phone || []);
  await page.waitForTimeout(600);
  return { ctx, page, errors };
}

// What moves on the page now: running animations and transitions, and any
// element (or ::before, ::after) still given a transition or an animation.
const movingNow = () => {
  const out = document.getAnimations().map((a) => `running ${a.animationName || a.transitionProperty || 'animation'}`);
  for (const e of document.querySelectorAll('*')) {
    for (const pseudo of [null, '::before', '::after']) {
      const cs = getComputedStyle(e, pseudo);
      const t = cs.transitionDuration.split(',').some((d) => parseFloat(d) > 0);
      const a = cs.animationName !== 'none' && cs.animationDuration.split(',').some((d) => parseFloat(d) > 0);
      if (t || a) out.push(`${e.id || e.className || e.tagName}${pseudo || ''}: ${t ? 'transition ' + cs.transitionProperty : 'animation ' + cs.animationName}`);
    }
  }
  return out;
};

// The fake backend's calls so far, by method; and what was called more
// since, leaving out Usage, which the power card samples on a timer.
const backendCalls = (page) => page.evaluate(() => ({ ...window.__MOCK.calls }));
const diffCalls = (before, after) => Object.entries(after).filter(([k, n]) => k !== 'Usage' && n !== (before[k] || 0)).map(([k, n]) => `${k} ×${n - (before[k] || 0)}`);

export { LOGO_FX, acctForm, actionLog, addresses, alertLog, alerts, appTile, apps, assertCleanLayout, backendCalls, backups, blocked, byName, catalog, chromium, cliLog, cliPreview, cliSteps, closeSheet, collected, crashed, dayAt, dayKey, diffCalls, dnsReached, dnsShot, dnsUnreached, done, dumped, duplicatiJobs, envFor, fillingDisks, finAdd, finAt, finCardPage, finGroups, finMore, finTab, finances, findApp, flowTypical, guides, health, help, here, history, homeRows, host, hoursAgo, householdShared, installSheet, installed, keptInPage, layoutAllow, layoutScreens, layoutSmokes, ledger, ledgerMonths, logoKeys, logoSheet, logs, longWeek, makePrivate, memoryHigh, mirrorFound, mirrorLists, mirrorMock, mirrorSmokes, mirrorTidyBusy, mock, moneyIn, movedIn, movedTo, movingNow, navidromeLog, newStack, noHomelab, open, openAppPage, ownStack, pageMock, paidCards, papersMock, pastedRead, people, phoneMethods, phoneMock, phoneSize, phones, pick, pickScreen, podTidy, podsBehind, podsDown, podsUp, popupsWhole, protection, qbit, ratedLoans, receiptPicture, redDot, require, reviewLedger, root, runningToo, sampleIcon, savingsHistory, savingsRows, section, settings, settingsPage, setup, shots, shrinkShot, shrinking, since, stackPage, status, stoppedByItself, tests, thisMachinePage, tidy, tidyAt, tidyAway, tidyItem, tidyKeys, tidyNow, tidyReview, tidyRun, tidyTab, tidyYesterday, tileWords, tinyIcon, toBackups, toSetup, toStacks, toStatusPart, update, upgrade, urls, usage, usageSeries, version, wallosSubs, watchdog, webLayoutScreens, webLayoutSmokes, webSettingsPage, withOwnStack, withWallos };
