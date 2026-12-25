// Library and Finances on or off (the owner, Dec 24: "toggleable from the first install"; "slowly introduce people to it").
// One answer for the homelab, kept in .env, so every device follows it; the last one is kept here too, so a section that is
// off never flashes by as the page opens. Off hides it (html.no-tidy, html.no-finances); core.ts's sectionOn asks.
import { go, notOnPhone, sectionOn } from './core';
import { show } from './app';

/** Settings' way to the demo: Finances' own screen puts it there (screens/finances.ts). */
export const demoDoor = { open: () => {} };

const kept = 'homelab.sections';
let now: core.Sections = { library: true, finances: true, libraryUsed: true, financesUsed: true };
try { now = { ...now, ...JSON.parse(localStorage.getItem(kept) || '{}') }; } catch { /* both, until the homelab says */ }

function apply() {
  const c = document.documentElement.classList;
  c.toggle('no-tidy', !now.library);
  c.toggle('no-finances', !now.finances);
  const at = document.querySelector('.screen.active')?.id;
  if (at && !sectionOn(at)) show('status');
}
apply();

let read = 0;
/** Reads which sections the homelab uses. An older computer has none to say: both show. */
export async function loadSections(): Promise<core.Sections> {
  read = Date.now();
  try {
    now = await go().Sections();
    try { localStorage.setItem(kept, JSON.stringify(now)); } catch { /* this visit only */ }
  } catch (e) {
    if (notOnPhone(e)) now = { ...now, library: true, finances: true };
  }
  apply();
  return now;
}
/** Turns sections on or off, for every device. */
export async function setSections(on: { library?: boolean; finances?: boolean }) {
  const values: Record<string, string> = {};
  if (on.library !== undefined) values.SHOW_LIBRARY = String(on.library);
  if (on.finances !== undefined) values.SHOW_FINANCES = String(on.finances);
  await go().SaveSettings(values);
  return loadSections();
}
window.addEventListener('load', () => { void loadSections(); });
// Turned on or off from another device: seen as this one is looked at again.
document.addEventListener('visibilitychange', () => { if (!document.hidden && Date.now() - read > 60000) void loadSections(); });
