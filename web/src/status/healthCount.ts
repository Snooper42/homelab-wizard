import { isPutAway, stillThere } from './putAway';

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
  return [...apps.map((a) => `${a.name}: ${a.words}`), ...checks.map((c) => `Watchdog: ${c} failing`)];
}

/** The same, for its number's one click (clearNumbers.tsx). */
export const healthItems = (): { key: string; name: string; why: string; app?: string }[] => [
<<<<<<< HEAD
  ...apps.map((a) => ({ key: `app:${a.id}:${a.mark}`, name: a.name, why: a.words, app: a.id })),
  ...checks.map((c) => ({ key: `check:${c}`, name: c, why: 'Check failing' }))];
const keysNow = () => healthItems().map((x) => x.key);
=======
  ...apps.map((a) => ({ key: `app:${a.id}:${a.words}`, name: a.name, why: a.words, app: a.id })),
  ...checks.map((c) => (c === 'website certificate' ? { key: `check:${c}`, name: 'Website certificate', why: 'Runs out soon' } : { key: `check:${c}`, name: c, why: 'Check failing' }))];
>>>>>>> 06a0ce5a7 (Renew a certificate the proxy can't, and say so weeks before it runs out)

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
    if (why) why.textContent = `${n} ${n === 1 ? 'needs' : 'need'} a look: ${listed([...apps.map((a) => a.name), ...checks.map((c) => `watchdog: ${c}`)])}`;
    btn?.setAttribute('aria-describedby', 'statusCountWhy');
  } else {
    el.removeAttribute('title');
    if (why) why.textContent = '';
    btn?.removeAttribute('aria-describedby');
  }
  told?.(n);
}
