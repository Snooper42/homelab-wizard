// The window running a job: its bar, a row per app, and Docker's lines
// folded under Show details, never on show by themselves (the owner, Dec 20:
// "no more log looking UI"): a moving bar says it works until steps or app
// rows say how far.
import { mountJobApps, overall } from './job/Apps';
import { catalog } from './screens/choose';
import { $ } from './core';
import { bgProgress } from './job/Background';
import { noteBusy, resetBusy } from './job/busy';

export let jobBox = 'cli';
/** The job window's box goes back to the command sheet's. */
export function endJob() { jobBox = 'cli'; }
let jobRows: Record<string, progress.Update> = {};
let jobSteps = false;
/** Update all fetches every app's image first ("Checking …" steps, appscmd fetchUpdates), the first half of its bar. */
let fetching = false, fetched = false;
/** The box's rows are the sheet's own (Fix it's), so the job's apps draw none over them. */
let ownRows = false;
/** Update all's fetch: the apps the sheet said have an update, the only ones with a row until another one moves. */
let shown: Set<string> | null = null;
export function startJob(box: string, own = false, only: string[] | null = null) {
  shown = only && new Set(only);
  jobBox = box;
  ownRows = own;
  jobRows = {};
  resetBusy();
  jobSteps = fetching = fetched = false;
  if (!own) clearJob(box);
  const p = $(box + 'Progress');
  if (p) {
    p.hidden = false;
    p.classList.remove('failed');
    p.classList.add('busy');
    p.querySelector('.step').textContent = 'Working…';
  }
}
/** A job window drawn empty (its rows, bar, and details) without taking the bar from the job that has it: a job waiting its turn (job/queue.ts). */
export function clearJob(box: string) {
  mountJobApps($(box + 'Apps'), []);
  const d = $(box + 'Details');
  if (d) { d.open = false; delete d.dataset.touched; d.querySelector('summary')!.textContent = 'Show details'; }
  const p = $(box + 'Progress');
  if (p) { p.hidden = true; p.classList.remove('busy', 'failed'); }
}
export function jobApp(u: progress.Update) {
  const fresh = !jobRows[u.app];
  jobRows[u.app] = u;
  noteBusy(u);
  if (ownRows) return;
  // One the sheet couldn't check is fetched too, to find out: no row unless it then moves.
  if (shown && !shown.has(u.app) && !u.failed && ['waiting', 'downloading', 'downloaded', 'building'].includes(u.stage)) { delete jobRows[u.app]; return; }
  const rows = Object.values(jobRows);
  mountJobApps($(jobBox + 'Apps'), rows);
  const d = $(jobBox + 'Details');
  if (d && fresh && !d.dataset.touched) d.open = false;
  if (jobSteps) return;
  const box = $(jobBox + 'Progress');
  if (!box) return;
  const ready = rows.filter((r) => r.done && !r.failed).length;
  box.hidden = false;
  box.classList.remove('failed', 'busy');
  box.querySelector('.fill').style.width = `${Math.round(overall(rows) * 100)}%`;
  box.querySelector('.step').textContent = rows.length === 1 ? rows[0].words : `${ready} of ${rows.length} apps ready`;
  mirror();
}
// Opening Show details by hand keeps it open.
document.addEventListener('click', (e) => {
  const d = (e.target as Element).closest?.('.jobdetails > summary')?.parentElement;
  if (d) d.dataset.touched = '1';
});

// The CLI's steps name apps by ID ("Updating navidrome, mealie-db"); the
// window names them as people know them.
function namesFor(text: string) {
  const byID = Object.fromEntries((catalog?.apps || []).map((a) => [a.id, a.name]));
  return text.replace(/[a-z0-9][a-z0-9-]*[a-z0-9]/g, (w) => byID[w] || w);
}

/** A step naming more than two apps ("Updating Sonarr, Radarr, Lidarr, …") says how many, its names kept for the
 * hover (the owner: "Updating 13 apps · 6 of 9"). */
export function stepWords(text: string): { words: string; names: string } {
  const m = /^(\S+) (.+)$/.exec(text);
  const names = m ? m[2].split(', ') : [];
  if (!m || names.length < 3) return { words: text, names: '' };
  return { words: `${m[1]} ${names.length} apps`, names: names.join(', ') };
}

// The page lost touch with a job that runs on at the homelab (companion.js picks it up again): its bar says so, and the
// next step, or the words it had, take it back.
let heldStep = '';
function jobAway(away: boolean) {
  const box = $(jobBox + 'Progress');
  if (!box || box.hidden) return;
  const step = box.querySelector('.step');
  if (away) { heldStep = step.textContent || ''; step.textContent = 'Reconnecting…'; } else if (step.textContent === 'Reconnecting…') step.textContent = heldStep;
  mirror();
}

export function cliProgress(s) {
  const box = $(jobBox + 'Progress');
  if (!s) { box.hidden = true; return; }
  const fill = box.querySelector('.fill'), step = box.querySelector('.step');
  if (s === 'done' || s === 'failed') {
    if (box.hidden) return;
    fill.style.width = '100%';
    box.classList.remove('busy');
    box.classList.toggle('failed', s === 'failed');
    step.textContent = s === 'done' ? 'Done' : "Didn't finish";
    return;
  }
  const fetch = /^Checking /.test(s.text);
  if (fetching && !fetch && !ownRows) {
    // Every image is here: an app that moves to a new one comes back as it starts; one with nothing new keeps no row.
    jobRows = Object.fromEntries(Object.entries(jobRows).filter(([, u]) => u.stage !== 'downloaded'));
    mountJobApps($(jobBox + 'Apps'), Object.values(jobRows));
  }
  fetching = fetch && s.total > 1;
  fetched ||= fetching;
  // One group of apps to update after the fetch is still the bar's second half: its words, not the fetch's.
  // A single step has a bar only when it says how far it is (a model's download).
  if (s.total < 2 && !fetched && !s.percent) return;
  jobSteps = true;
  box.hidden = false;
  box.classList.remove('failed', 'busy');
  // A step that says how far it is (a download) moves the bar within it.
  const within = s.percent ? s.percent / 100 : 0.5;
  const share = (s.n - 1 + within) / s.total;
  fill.style.width = `${Math.round((fetching ? share / 2 : fetched ? 0.5 + share / 2 : share) * 100)}%`;
  const { words, names } = stepWords(namesFor(s.text));
  // The steps are groups of apps (Compose projects), fewer than the rows: the fetch names no count, the rows show it
  // (the owner, Dec 21: "Checking Ghostfolio · 7 of 9" over ten rows and more).
  // Nor do the groups being updated: "Updating 13 apps · 2 of 2" read as two of thirteen (the owner, Dec 22).
  const count = s.total > 1 && !/^Updating /.test(s.text) ? ` · ${s.n} of ${s.total}` : '';
  step.textContent = fetching ? 'Getting updates' : `${words}${s.percent ? ` · ${s.percent}%` : ''}${count}`;
  step.title = fetching ? '' : names;
  mirror();
}

/** The bar of the job that runs follows it: its steps, its apps, and the page's touch with it. */
export function followJobs() {
  window.runtime.EventsOn('cli:step', cliProgress);
  window.runtime.EventsOn('job:app', jobApp);
  window.runtime.EventsOn('job:away', jobAway);
}

// The command sheet's bar and step, for its chip while it is hidden.
function mirror() {
  if (jobBox !== 'cli') return;
  const box = $('cliProgress');
  bgProgress(parseFloat(box.querySelector('.fill').style.width) || 0, box.querySelector('.step').textContent || '');
}
