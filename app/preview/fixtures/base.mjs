// What the preview reads from the repository as the app would see it: the folders, the catalog from the real CLI, the
// phone's and the mirror's lists of methods, each app's address, and the times the example state is dated by.
import './page.mjs';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
const here = join(dirname(fileURLToPath(import.meta.url)), '..'); // app/preview, beside fixtures.mjs
const root = join(here, '..', '..');
// What a paired phone may call: the keys of PhoneMethods (internal/cli/servecmd), in its groups (serve_phone_reads.go,
// serve_phone_finances.go, serve_phone_changes.go, serve_phone_push.go), as homelab serve answers them; anything else is refused ("not on
// the phone"). A phone shot's mock (phoneMock) refuses the rest the same way.
const phoneMethods = (() => {
  const names = ['reads', 'finances', 'changes', 'push', 'mine', 'ask'].flatMap((g) => [...readFileSync(join(root, 'internal', 'cli', 'servecmd', `serve_phone_${g}.go`), 'utf8').matchAll(/^\t\t"([A-Z][A-Za-z]+)":/gm)].map((m) => m[1]));
  if (!names.includes('StatusBoard') || !names.includes('Host')) throw new Error('could not read the phone\'s methods from serve_phone_*.go: ' + names);
  // The web page's, beside them (serve_web.go, the owner's parity, Nov 26), Library's among them (serve_library.go).
  const web = ['serve_web.go', 'serve_web_install.go', 'serve_web_add.go', 'serve_web_settings.go', 'serve_web_finances.go', 'serve_mirror.go', 'serve_library.go'].map((f) => readFileSync(join(root, 'internal', 'cli', 'servecmd', f), 'utf8')).join('\n');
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

// Backups: last night's copies, one app stale, two paused while their apps
// wait for the Hobbies drive, a restore test 12 days ago.
const hoursAgo = (n) => new Date(Date.now() - n * 3600e3).toISOString();
// The watchdog's last run, a few minutes ago.
// The watchdog's runs per day this week (96 a day, one every 15 minutes):
// Vikunja missed a few on the fourth day, restarting for its update.
const dayAt = (n, h, m) => { const d = new Date(); d.setDate(d.getDate() - n); d.setHours(h, m, 0, 0); return d.toISOString(); };
const dayKey = (n) => { const d = new Date(); d.setDate(d.getDate() - n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
// Three changes waiting on GitHub, one of them to the app. The version is
// the repository's, so the pictures never show an old one.
const version = readFileSync(join(root, 'VERSION'), 'utf8').trim();
// Each app's note as AppGuide reads it (internal/docs ReadGuide), for its page before it's installed.
const guides = JSON.parse(readFileSync(join(root, 'app', 'preview', 'guides.json'), 'utf8'));

export { addresses, byName, catalog, dayAt, dayKey, guides, here, hoursAgo, mirrorLists, phoneMethods, phoneMock, root, urls, version };
