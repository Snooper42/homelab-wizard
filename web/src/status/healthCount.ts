export interface HealthTrouble {
  id: string;
  name: string;
  words: string; // as its row on Status says it: "Unhealthy", "Not answering: …"
}

let apps: HealthTrouble[] = [];
let checks: string[] = [];
let told: ((n: number) => void) | null = null;

/** The apps in trouble, from each Status drawn. */
export function setHealthApps(list: HealthTrouble[]) { apps = list; drawHealth(); }
/** The watchdog's failing checks that are no app's (an app's is in its row). */
export function setHealthChecks(list: string[]) { checks = list; drawHealth(); }
/** Called with the count each time it changes (the Dock's badge says the same). */
export function onHealthCount(fn: (n: number) => void) { told = fn; }

const listed = (names: string[]) => (names.length <= 3 ? names.slice(0, -1).join(', ') + (names.length > 1 ? ' and ' : '') + names[names.length - 1] : `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`);

/** One line per thing that needs a look, in its row's words. */
export function healthLines(): string[] {
  return [...apps.map((a) => `${a.name}: ${a.words}`), ...checks.map((c) => `Watchdog: ${c} failing`)];
}

/** Home's count in the sidebar (and the phone's tab bar) is the one place a problem shows off Home (the owner, Dec 10:
 * the line across every screen's top went). It counts the apps that need a look and the watchdog's failing checks
 * that are no app's; amber when every one is an app only stopped, as their dots are, red otherwise. The names are on
 * hover and in its spoken name. */
export function drawHealth() {
  const el = document.getElementById('statusCount');
  if (!el) return;
  const n = apps.length + checks.length;
  const mild = n > 0 && !checks.length && apps.every((a) => /^Stopped/.test(a.words));
  el.textContent = n ? String(n) : '';
  el.classList.toggle('mild', mild);
  el.classList.toggle('bad', n > 0 && !mild);
  const btn = el.closest('button');
  if (n) {
    el.title = healthLines().join('\n');
    btn?.setAttribute('aria-label', `Home, ${n} ${n === 1 ? 'needs' : 'need'} a look: ${listed([...apps.map((a) => a.name), ...checks.map((c) => `watchdog: ${c}`)])}`);
  } else {
    el.removeAttribute('title');
    btn?.removeAttribute('aria-label');
  }
  told?.(n);
}
