import { isPutAway, stillThere } from './putAway';
import { statusById } from './state';

export interface HealthTrouble {
  id: string;
  name: string;
  words: string; // as its row on Status says it: "Unhealthy", "Not answering: …"
  mark: string; // the same trouble tomorrow, when its words may say "yesterday"
}

/** One of the watchdog's checks that fails, in its own words. */
export interface Failing { name: string; problem?: string; shown?: string }
/** What a row's button does: a new certificate, a backup job run again, a new backup, the sign-ups closed, a new token. */
export interface Fix { label: string; does: 'renew' | 'addresses' | 'requests' | 'job' | 'backup' | 'signups' | 'token' | 'drive' | 'login' | 'sites'; jobs?: string[]; key?: 'comicvine' }
interface Named { name: string; why: string; tip?: string; how?: string; // what to do first, said under why
  app?: string; setting?: string; page?: 'backups' | 'storage' | 'general'; fix?: Fix }

let apps: HealthTrouble[] = [];
let checks: Failing[] = [];
let loginOff = false;
const told: ((n: number) => void)[] = [];

/** The apps in trouble, from each Status drawn. */
export function setHealthApps(list: HealthTrouble[]) { apps = list; stillThere('status', keysNow(), 'app:'); drawHealth(); }
/** The watchdog's failing checks that are no app's (an app's is in its row); `known` once it has been read. */
export function setHealthChecks(list: Failing[], known: boolean) { checks = list; if (known) stillThere('status', keysNow(), 'check:'); drawHealth(); }
/** The Mac's Login Items, with Homelab Wizard off there: the old helper runs beside it (the owner's Mac, Dec 27, where only
 * Settings said so). Nothing is down for it, so its count is amber. */
export function setLoginOff(off: boolean) { loginOff = off; stillThere('status', keysNow(), 'login:'); drawHealth(); }
/** Called with the count each time it changes (the Dock's badge says the same; Home's second column lists them). */
export function onHealthCount(fn: (n: number) => void) { told.push(fn); }

const listed = (names: string[]) => (names.length <= 3 ? names.slice(0, -1).join(', ') + (names.length > 1 ? ' and ' : '') + names[names.length - 1] : `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`);

/** One line per thing that needs a look, in its row's words. */
export function healthLines(): string[] {
  return [...apps.map((a) => `${a.name}: ${a.words}`), ...troubles().map((n) => `${n.name}: ${n.why}`)];
}

/** The same, for its number's one click (clearNumbers.tsx). */
export const healthItems = (): (Named & { key: string })[] => [
  ...apps.map((a) => ({ key: `app:${a.id}:${a.mark}`, name: a.name, why: a.words, app: a.id })),
  ...troubles()];

const proxy = 'nginx-proxy-manager';
const renew: Fix = { label: 'Renew', does: 'renew' };
/** The certificate, its proxy's log about it, and the token it is renewed with are one trouble, with one way to put it
 * right (the owner, Dec 24: three rows, each to a different place). */
const certificate = (c: Failing) => c.name === 'website certificate' || c.name === 'saved key (Cloudflare API token)'
  || (/^log \(/.test(c.name) && named(c).app === proxy && /^(Certificate not renewed|Cloudflare refused the token)/.test(c.problem || ''));
function troubles(): (Named & { key: string })[] {
  const cert = checks.filter(certificate);
  // A token alone, with the certificate well: only the token.
  const first = cert.find((c) => c.name === 'website certificate') || cert.find((c) => c.name.startsWith('log (')) || cert[0];
  return together(checks.filter((c) => c === first || !cert.includes(c)).map((c) => ({ key: `check:${c.name}`, ...named(c),
    ...(c === first && !c.name.startsWith('saved key') && { name: 'Website certificate', fix: renew }) })))
    .concat(loginOff ? [{ key: 'login:off', name: 'Login Items', why: 'Homelab Wizard is off', page: 'general' as const, fix: { label: 'Turn on…', does: 'login' } }] : []);
}

/** The settings whose keys the watchdog tests, by the name it gives them (internal/setup, SavedKeys). */
const savedKeys: Record<string, string> = {
  'Cloudflare API token': 'CLOUDFLARE_API_TOKEN', 'Cloudflare Tunnel token': 'TUNNEL_TOKEN', 'Nginx Proxy Manager login': 'NPM_API_PASSWORD',
  'AdGuard Home login': 'ADGUARD_PASSWORD', 'Jellyfin API key': 'JELLYFIN_API_KEY', 'Navidrome login': 'NAVIDROME_ADMIN_PASSWORD', 'Duplicati password': 'DUPLICATI_PASSWORD', 'Comic Vine key': 'COMICVINE_API_KEY', 'TorBox key': 'TORBOX_API_KEY',
};
const appNamed = (name: string) => Object.values(statusById).find((x) => x.name === name)?.id;
/** The rest of the watchdog's checks (internal/cli/jobscmd/watchdog.go), each with where it is put right. */
const others: Record<string, Named> = {
  'website certificate': { name: 'Website certificate', why: 'Runs out soon', fix: renew },
  'app addresses': { name: 'Secure addresses', why: 'Some apps don’t open', fix: { label: 'Fix', does: 'addresses' } },
  'requests arriving': { name: 'Requests', why: 'Nothing arrives', app: 'decypharr', fix: { label: 'Fix', does: 'requests' } },
  "the devices' DNS": { name: "Your devices' DNS", why: 'Goes around AdGuard Home', app: 'adguard-home' },
  'crowdsec bouncer': { name: 'CrowdSec', why: 'Not blocking', app: 'crowdsec' },
  'vaultwarden sign-ups': { name: 'Vaultwarden', why: 'Still takes new accounts', app: 'vaultwarden', fix: { label: 'Close sign-ups', does: 'signups' } },
  "apps' drive": { name: 'Drive', why: 'Apps lost it', page: 'storage' },
  'docker engine': { name: 'Docker', why: 'Not answering' },
  'duplicati jobs': { name: 'Duplicati', why: 'Not answering', app: 'duplicati' },
};
/** Why a backup failed, and what to do about it (internal/duplicati, Reason): "Couldn't read a backup file. On the Mac, …". */
export function reason(said: string): { why: string; how?: string } {
  const [, why, how] = /^(.+?)\. (.+)$/s.exec(said) || [, said];
  return { why: why![0].toUpperCase() + why!.slice(1), how };
}
/** Backup jobs by name, in one row: "AppData, Databases and Photos backups". */
export const backupsNamed = (jobs: string[]) => `${listed(jobs.map((j) => j.replace(/^Homelab /, '')).sort())} backup${jobs.length > 1 ? 's' : ''}`;
/** Backups that failed for one reason are one trouble, put right once (the owner, Dec 24: three rows, none saying what to do). */
function together(rows: (Named & { key: string })[]) {
  const out: typeof rows = [];
  for (const r of rows) {
    const same = r.fix?.does === 'job' && out.find((o) => o.fix?.does === 'job' && o.why === r.why && o.how === r.how);
    if (!same) { out.push(r.fix?.does === 'job' ? { ...r, key: `check:backups: ${r.why}` } : r); continue; }
    const jobs = [...same.fix!.jobs!, ...r.fix!.jobs!];
    Object.assign(same, { name: backupsNamed(jobs), fix: { ...same.fix!, jobs } });
  }
  return out;
}
/** A check that is no app's own, in people's words, where its Open goes, and what its button does. */
function named(c: Failing): Named {
  const tip = c.problem;
  const [, kind, of] = /^(log|saved key|home only|drive health|disk space|disk runway|address) \((.+)\)$/.exec(c.name) || [];
  // A disk's check is kept by a folder on it; people know the drive (shown), which a run before this version didn't say.
  const disk = c.shown || (of && of[0].toUpperCase() + of.slice(1));
  switch (kind) {
    case 'log': return { name: of, why: statusById[appNamed(of) || '']?.repeating || 'A repeating error', app: appNamed(of) };
    case 'saved key': return { name: of, why: 'No longer works', setting: savedKeys[of], ...(savedKeys[of] === 'CLOUDFLARE_API_TOKEN' && { fix: { label: 'New token', does: 'token' } }), ...(savedKeys[of] === 'COMICVINE_API_KEY' && { fix: { label: 'New key', does: 'token', key: 'comicvine' } }) };
    case 'address': return { name: of, why: 'Doesn’t answer', tip };
    case 'home only': return { name: of, why: 'Reachable from the internet', tip, app: appNamed(of) };
    case 'drive health': return { name: of, why: 'Drive failing', tip, page: 'storage' };
    case 'disk space': return { name: disk, why: 'Nearly full', tip, page: 'storage' };
    case 'disk runway': return { name: disk, why: 'Full soon', tip, page: 'storage' };
  }
  // When, on the row (RegistrationCheck's own date), and what only the household can do about it.
  if (c.name === 'domain registration') {
    const [, ran, on] = / (runs|ran) out on ([^:]+)/.exec(tip || '') || [];
    return { name: 'Domain', why: `${on ? `${ran === 'ran' ? 'Ran' : 'Runs'} out ${on}` : 'Runs out soon'}: renew it where you bought it`, tip, setting: 'HOMELAB_DOMAIN' };
  }
  const job = /^duplicati (?!jobs$)(.+)$/.exec(c.name)?.[1];
  if (job) {
    const said = /^the last run failed: (.+)$/s.exec(tip || '')?.[1];
    const { why, how } = said ? reason(said) : { why: /^the check of/.test(tip || '') ? 'Its files failed a check' : /^no successful/.test(tip || '') ? 'Overdue' : 'Last run failed', how: undefined };
    return { name: backupsNamed([job]), why, how, tip, page: 'backups', fix: { label: 'Back up now', does: 'job', jobs: [job] } };
  }
  const dump = statusById[/^(.+) backup$/.exec(c.name)?.[1] || ''];
  if (dump) return { name: `${dump.name} backup`, why: 'Overdue', tip, page: 'backups', fix: { label: 'Back up now', does: 'backup' } };
  // Only where homelab can restart it (OrbStack, on a Mac): elsewhere the tip says what to do.
  if (c.name === "apps' drive" && /: quit OrbStack and open it again$/.test(tip || '')) return { ...others[c.name], tip, fix: { label: 'Restart OrbStack', does: 'drive' } };
  // Nothing is found, rather than nothing arriving: the sites are tested again; which are on is the owner's to choose, in Prowlarr.
  if (c.name === 'requests arriving' && /^no search site/.test(tip || '')) {
    return { name: 'Requests', app: 'prowlarr', tip, ...(/ is on /.test(tip!) ? { why: 'No search site is on' } : { why: 'No search site answers', fix: { label: 'Fix', does: 'sites' } }) };
  }
  return { ...(others[c.name] || { name: c.name, why: 'Needs a look' }), tip };
}

const keysNow = () => healthItems().map((x) => x.key);

/** Home's count in the sidebar (and the phone's tab bar) is the one place a problem shows off Home (the owner, Dec 10:
 * the line across every screen's top went). It counts the apps that need a look and the watchdog's failing checks
 * that are no app's; amber when every one is an app only stopped, as their dots are, red otherwise. The names are on
 * hover and in the button's description. */
export function drawHealth() {
  const el = document.getElementById('statusCount');
  if (!el) return;
  const all = healthItems().length, n = isPutAway('status', keysNow()) ? 0 : all;
  const mild = n > 0 && !checks.length && apps.every((a) => /^Stopped/.test(a.words));
  el.textContent = n ? String(n) : '';
  el.classList.toggle('mild', mild);
  el.classList.toggle('bad', n > 0 && !mild);
  // Its spoken name stays the words shown ("Home 1"); who needs a look is its description.
  const why = document.getElementById('statusCountWhy');
  const btn = el.closest('button');
  if (n) {
    el.title = healthLines().join('\n');
    if (why) why.textContent = `${n} ${n === 1 ? 'needs' : 'need'} a look: ${listed([...apps.map((a) => a.name), ...troubles().map((c) => c.name)])}`;
    btn?.setAttribute('aria-describedby', 'statusCountWhy');
  } else {
    el.removeAttribute('title');
    if (why) why.textContent = '';
    btn?.removeAttribute('aria-describedby');
  }
  told.forEach((fn) => fn(n));
}
