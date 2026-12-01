// The amber warnings closed with × (the owner, Dec 1: "a small x next to the yellow indicators to be able to remove
// them"). Each is kept with the reason it was for, so it shows again when something new goes wrong with that app,
// or the same thing again after it was put right. Kept in this window's storage: a convenience, never the truth;
// the app's page and Fix still offer the repair.
const key = 'homelab.dismissed';
const listeners = new Set<() => void>();

/** Why an app needs a look, in one word, or "" when it doesn't. The same apps as Tiles' needsFix. */
export function reason(a: api.AppStatus): string {
  if (a.state === 'missing') return 'missing';
  if (a.health === 'unhealthy') return 'unhealthy';
  if (a.health === 'restarting') return 'restarting';
  if (a.notAnswering) return 'not-answering';
  if (a.settingsChanged) return 'settings';
  return '';
}

function load(): Record<string, string> {
  try {
    const v = localStorage.getItem(key);
    return v ? (JSON.parse(v) as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function save(d: Record<string, string>) {
  try { localStorage.setItem(key, JSON.stringify(d)); } catch { /* not kept: it shows again next time */ }
}

/** Whether the warning an app has now was closed. */
export function isDismissed(a: api.AppStatus): boolean {
  const why = reason(a);
  return why !== '' && load()[a.id] === why;
}

/** Closes the apps' warnings as they are now, and redraws what shows them. */
export function dismiss(apps: api.AppStatus[]) {
  const d = load();
  for (const a of apps) {
    const why = reason(a);
    if (why) d[a.id] = why;
  }
  save(d);
  listeners.forEach((f) => f());
}

/** Forgets closed warnings that no longer apply, so the same trouble coming back later shows again. */
export function forgetMended(apps: api.AppStatus[]) {
  const d = load();
  let changed = false;
  for (const a of apps) {
    if (d[a.id] && d[a.id] !== reason(a)) {
      delete d[a.id];
      changed = true;
    }
  }
  if (changed) save(d);
}

/** Calls f after each dismiss. */
export function onDismiss(f: () => void) { listeners.add(f); }
