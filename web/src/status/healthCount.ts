import { isPutAway, stillThere } from './putAway';
import { statusById } from './state';

export interface HealthTrouble {
  id: string;
  name: string;
  words: string; // as its row on Status says it: "Unhealthy", "Not answering: …"
  mark: string; // the same trouble tomorrow, when its words may say "yesterday"
}

let apps: HealthTrouble[] = [];
let checks: string[] = [];
let told: ((n: number) => void) | null = null;

/** The apps in trouble, from each Status drawn. */
export function setHealthApps(list: HealthTrouble[]) { apps = list; stillThere('status', keysNow(), 'app:'); drawHealth(); }
/** The watchdog's failing checks that are no app's (an app's is in its row); `known` once it has been read. */
export function setHealthChecks(list: string[], known: boolean) { checks = list; if (known) stillThere('status', keysNow(), 'check:'); drawHealth(); }
/** Called with the count each time it changes (the Dock's badge says the same). */
export function onHealthCount(fn: (n: number) => void) { told = fn; }

const listed = (names: string[]) => (names.length <= 3 ? names.slice(0, -1).join(', ') + (names.length > 1 ? ' and ' : '') + names[names.length - 1] : `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`);

/** One line per thing that needs a look, in its row's words. */
export function healthLines(): string[] {
  return [...apps.map((a) => `${a.name}: ${a.words}`), ...checks.map((c) => { const n = named(c); return n.name === c ? `Watchdog: ${c} failing` : `${n.name}: ${n.why}`; })];
}

/** The same, for its number's one click (clearNumbers.tsx). */
export const healthItems = (): { key: string; name: string; why: string; app?: string; setting?: string }[] => [
  ...apps.map((a) => ({ key: `app:${a.id}:${a.mark}`, name: a.name, why: a.words, app: a.id })),
  ...checks.map((c) => ({ key: `check:${c}`, ...named(c) }))];

/** The settings whose keys the watchdog tests, by the name it gives them (internal/setup, SavedKeys). */
const savedKeys: Record<string, string> = {
  'Cloudflare API token': 'CLOUDFLARE_API_TOKEN', 'Cloudflare Tunnel token': 'TUNNEL_TOKEN', 'Nginx Proxy Manager login': 'NPM_API_PASSWORD',
  'AdGuard Home login': 'ADGUARD_PASSWORD', 'Jellyfin API key': 'JELLYFIN_API_KEY', 'Navidrome login': 'NAVIDROME_ADMIN_PASSWORD', 'Duplicati password': 'DUPLICATI_PASSWORD',
};
/** A check that is no app's own, in people's words, and where its Open goes. */
function named(check: string): { name: string; why: string; app?: string; setting?: string } {
  const [, kind, of] = /^(log|saved key) \((.+)\)$/.exec(check) || [];
  if (kind === 'log') { const a = Object.values(statusById).find((x) => x.name === of); return { name: of, why: a?.repeating || 'A repeating error', app: a?.id }; }
  if (kind) return { name: of, why: 'No longer works', setting: savedKeys[of] };
  return check === 'website certificate' ? { name: 'Website certificate', why: 'Runs out soon' } : { name: check, why: 'Check failing' };
}

const keysNow = () => healthItems().map((x) => x.key);

/** Home's count in the sidebar (and the phone's tab bar) is the one place a problem shows off Home (the owner, Dec 10:
 * the line across every screen's top went). It counts the apps that need a look and the watchdog's failing checks
 * that are no app's; amber when every one is an app only stopped, as their dots are, red otherwise. The names are on
 * hover and in the button's description. */
export function drawHealth() {
  const el = document.getElementById('statusCount');
  if (!el) return;
  const all = apps.length + checks.length, n = isPutAway('status', keysNow()) ? 0 : all;
  const mild = n > 0 && !checks.length && apps.every((a) => /^Stopped/.test(a.words));
  el.textContent = n ? String(n) : '';
  el.classList.toggle('mild', mild);
  el.classList.toggle('bad', n > 0 && !mild);
  // Its spoken name stays the words shown ("Home 1"); who needs a look is its description.
  const why = document.getElementById('statusCountWhy');
  const btn = el.closest('button');
  if (n) {
    el.title = healthLines().join('\n');
    if (why) why.textContent = `${n} ${n === 1 ? 'needs' : 'need'} a look: ${listed([...apps.map((a) => a.name), ...checks.map((c) => { const n = named(c); return n.name === c ? `watchdog: ${c}` : n.name; })])}`;
    btn?.setAttribute('aria-describedby', 'statusCountWhy');
  } else {
    el.removeAttribute('title');
    if (why) why.textContent = '';
    btn?.removeAttribute('aria-describedby');
  }
  told?.(n);
}
