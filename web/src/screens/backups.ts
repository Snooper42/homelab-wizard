// Backups: the copies and Duplicati's jobs as last read, and the backup
// screen's commands.
import { MissingFolders } from '../backups/MissingFolders';
import { NotBack } from '../backups/NotBack';
import { mountAsides, mountBackupTiles, mountCopyRows, mountGaps, mountJobs, mountKopia, mountVault, placeName } from '../backups/Backups';
import { mountSecondCopy } from '../backups/SecondCopy';
import { jobFinished, jobStarted } from '../job/done';
import { store } from '../store';
import { appActions, pageOpener, pickStatusPart, setBackupProblems, statusById, statusData } from './status';
import { h } from 'preact';
import { catalog } from './choose';
import { render } from '../parts/guard';
import { cliProgress, endJob, startJob } from '../jobs';
import { inTurn, waitWords } from '../job/queue';
import { isPutAway, stillThere } from '../status/putAway';
import { $, errorText, go, mayChange, osName, showError, remote, thisMachine } from '../core';
import { hostOnlyWords, mirrored } from '../mirror';

// Backups: the newest copy of each database and volume, the destination,
// and the last restore test, read from the files the nightly job leaves.

// Both as last read (store.ts): the copies, and beside them Duplicati's
// jobs (which ask Duplicati, not the files).
export const backupsData = store(() => go().Backups());
export const jobsData = store(async () => (await go().DuplicatiJobs()) || []);
// Each draws from both: the tiles' Test a restore waits for the jobs, and
// the jobs' card names the place from the copies' destination.
backupsData.watch(() => { drawBackups(); drawJobs(); });
jobsData.watch(() => { if (backupsData.value && !backupsData.error) drawBackups(); drawJobs(); });
// What no job copies (Not in any backup), read once the jobs are: none while Duplicati can't be asked.
export const gapsData = store(async () => (await go().BackupGaps()) || []);
gapsData.watch(() => redrawBackups());
// The library's copy on another drive, read again while one is being made.
export const secondCopyData = store(() => go().SecondCopy());
let copyAgain = 0;
secondCopyData.watch(() => {
  drawSecondCopy();
  if (backupsData.value) drawBackups(); // Off-site says what has no copy
  clearTimeout(copyAgain);
  if (secondCopyData.value?.running && $('backups').checkVisibility()) copyAgain = window.setTimeout(() => secondCopyData.load(), 3000);
});
function drawSecondCopy() {
  const v = secondCopyData.value;
  // Each answers once it is done; a copy takes long, so how far it is is read beside it.
  const then = async (what: Promise<unknown>) => { try { await what; } finally { await secondCopyData.load(); } };
  mountSecondCopy($('secondCopyCard'), v ? { v, machine: thisMachine, act: remote() ? undefined : {
    set: async (drive, folders) => { await then(go().SetSecondCopy(drive, folders)); },
    off: () => then(go().SecondCopyOff()),
    make: (letGo) => { const made = then(go().MakeSecondCopy(letGo)); window.setTimeout(() => secondCopyData.load(), 400); return made; },
    stop: () => then(go().StopSecondCopy()),
  } } : null);
}
/** Runs off-site jobs again in Needs you's window, which says how far they are and minimizes (status/clearNumbers.tsx). */
export const offsite = { run: async (_jobs: string[], _why: string): Promise<void> => {} };
export function loadBackups() { return Promise.all([jobsData.load(), backupsData.load(), gapsData.load().catch(() => {}), secondCopyData.load()]); }

/** Draws Backups again with the apps' state, which says why a stale copy is stale (status.ts calls it as that changes). */
export function redrawBackups() { if (backupsData.value && !backupsData.error) drawBackups(); }

/** Each app's state by its ID, and by its database's (immich-database is Immich's): a copy of a database opens its app, and
 * says why it was skipped from the app (it said Removed: Home lists no database of its own). */
function appsByCopy(): Record<string, api.AppStatus> | undefined {
  if (!statusData.value) return undefined;
  const all = catalog?.apps || [], by = { ...statusById };
  for (const a of all) {
    if (a.kind !== 'helper' || by[a.id]) continue;
    const main = all.find((b) => b.kind !== 'helper' && b.stack === a.stack && statusById[b.id]);
    if (main) by[a.id] = statusById[main.id];
  }
  return by;
}

/** What Backups' number counts: copies gone stale for a reason of their own (an app that's stopped is Home's to say),
 * exports kept in plain text, and Kopia's last run. */
export function backupTrouble(): { key: string; name: string; why: string }[] {
  const o = backupsData.value;
  if (!o) return [];
  const down = (c: backup.Copy) => !!c.app && !!statusById[c.app] && statusById[c.app].state !== 'running';
  return [...(o.copies || []).filter((c) => c.state === 'stale' && !down(c)).map((c) => ({ key: `stale:${c.name}`, name: c.name, why: 'No new copy' })),
    ...(o.plainExports || []).map((f) => ({ key: `plain:${f}`, name: f, why: 'Not encrypted' })),
    ...(o.kopia?.failed ? [{ key: `kopia:${o.kopia.failed}`, name: 'Kopia', why: 'Last backup failed' }] : [])];
}
/** Its number's one click: a new copy of everything. */
export async function backUpNow() {
  const o = backupsData.value;
  if (backupTrouble().length > (o?.plainExports || []).length) await backUp();
  await loadBackups();
}

function drawBackups() {
  if (backupsData.error) {
    mountCopyRows($('backupRows'), null);
    // Home's Backups card says it in its place (status/CardGuard.tsx); said on top of the page only where that isn't.
    if (!document.getElementById('statusBackups')?.checkVisibility()) showError(backupsData.error);
    return;
  }
  const o = backupsData.value!;
  // The restore test needs the Homelab AppData job to have run once.
  const testable = (jobsData.value || []).some((j) => j.name.toLowerCase() === 'homelab appdata' && j.state !== 'never');
  const test = () => testRestore();
  const gaps = gapsData.error ? [] : gapsData.value || [];
  const addGap = () => backupTask('duplicati-setup', 'Adding the backup job…', 'Backup job added', 'Adding the job stopped');
  const apps = appsByCopy();
  mountBackupTiles($('backupTiles'), { o, os: osName, test: testable ? test : undefined, apps, copied: secondCopyData.value?.last ? secondCopyData.value.folders : [] });
  mountGaps($('gapsCard'), { gaps: gaps || [], add: addGap });
  mountAsides($('asidesCard'), { asides: o.asides || [], remove: remote() ? undefined : async (a) => { await go().DeleteAside(a.app, a.id); await loadBackups(); } });
  mountCopyRows($('backupRows'), { o, apps, openApp: (app) => pageOpener.open(app), start: (a) => appActions.act(a, 'start') });
  mountVault($('vaultCard'), { o });
  $('kopiaCard').hidden = !o.kopia;
  mountKopia($('kopiaCard'), o.kopia ? { k: o.kopia, test: () => backupTask('restore-test-kopia', "Testing Kopia's restore (a few minutes)…", "Kopia's restore test passed", "Kopia's restore test failed") } : null);
  const wrong = backupTrouble(), keys = wrong.map((x) => x.key);
  stillThere('backups', keys);
  const problems = isPutAway('backups', keys) ? 0 : wrong.length;
  $('backupsCount').textContent = problems ? String(problems) : '';
  setBackupProblems(problems);
  const dup = statusById.duplicati;
  $('openDuplicati').hidden = !(dup?.state === 'running' && dup.url);
  $('openDuplicati').onclick = () => go().Open(dup.url);
}

// The encrypted off-site jobs: each Duplicati job's last run.
function drawJobs() {
  const card = $('dupCard');
  const create = () => backupTask('duplicati-setup', 'Creating the backup jobs…', 'Backup jobs created', 'Creating the jobs stopped');
  if (!jobsData.value && !jobsData.error) return;
  const o = backupsData.value;
  const place = o?.destinationOK ? placeName(o.destination) : '';
  if (jobsData.error) {
    const e: any = jobsData.error;
    mountJobs(card, { jobs: null, place, problem: String((e && e.message) || e), waitingFor: statusById.duplicati?.waitingFor, create });
    return;
  }
  // What needs a look comes first on the page, and goes back to its place once it's put right.
  const tiles = $('backupTiles'), bad = jobsData.value!.some((j) => j.state !== 'ok' || j.checkProblem);
  if ((card.compareDocumentPosition(tiles) & Node.DOCUMENT_POSITION_FOLLOWING ? true : false) !== bad) { if (bad) tiles.before(card); else $('copiesCard').before(card); }
  mountJobs(card, { jobs: jobsData.value!, place, create, run: mayChange() ? (jobs, why) => void offsite.run(jobs, why).then(() => jobsData.load()) : undefined });
}

// Runs a backup-screen command, its bar in the panel. quiet (the restore test): the outcome in a few
// words, its card says why it stopped, and Not ready yet when there was nothing to test
// yet, never Passed or Failed for it (the owner, Dec 20).
// again follows one this tab began before the browser loaded it anew, in place of starting one.
async function backupTask(action, busy, done, failed, quiet = false, again?: { at: number; run: () => Promise<unknown> }) {
  const started = again?.at ?? Date.now();
  let gone = false;
  // Test a restore is in its tile, drawn again while this runs: look it up each time.
  const panel = $('backupPanel');
  const btns = () => [$('backupNow'), document.getElementById('restoreTest')].filter(Boolean) as HTMLButtonElement[];
  panel.hidden = false;
  jobStarted($('backupDone'));
  $('backupTitle').textContent = busy;
  btns().forEach((b) => { b.disabled = true; });
  let ok = true, why = '';
  // In its turn (job/queue.ts): the panel says what it waits for meanwhile.
  await inTurn(busy.replace(/…$/, ''), async () => {
    $('backupTitle').textContent = busy;
    startJob('backup');
    try { await (again ? again.run() : go().Homelab(action, '', action === 'backup')); } catch (e) { ok = false; why = errorText(e); gone = !!again && e?.name === 'Gone'; if (!quiet && !gone) showError(e); } finally {
      cliProgress(ok ? 'done' : 'failed', why);
      endJob();
    }
  }, (behind) => { $('backupTitle').textContent = `${waitWords(behind)}, then: ${busy}`; });
  $('backupTitle').textContent = ok ? done : failed;
  jobFinished($('backupDone'));
  btns().forEach((b) => { b.disabled = false; });
  if (gone) $('backupPanel').hidden = true; // it ended long ago: the tiles say how
  if (!quiet || gone) { loadBackups(); return; }
  $('backupProgress').hidden = true;
  await loadBackups().catch(() => {});
  const t = backupsData.value?.restoreTest;
  if (ok && t?.lastSkipped && new Date(t.lastSkipped).getTime() >= started - 1000) $('backupTitle').textContent = 'Not ready yet';
}
const backUp = (again?) => backupTask('backup', 'Backing up…', 'Backup done', 'The backup failed', false, again);
const testRestore = (again?) => backupTask('restore-test', 'Testing a restore (a few minutes)…', 'Restore test passed', 'Restore test failed', true, again);
/** The backup or restore test this tab began before Safari loaded it anew: followed again, from its start to its end. */
export function resumeBackup() {
  const left = window.homelabJob?.left();
  const run = left && { backup: backUp, 'restore-test': testRestore }[left.action];
  if (run) void run({ at: left.at, run: window.homelabJob!.again });
}
// Moving: out packs this homelab into one file and stops it; in unpacks one here.
async function moveTask(direction: 'out' | 'in' | 'on', button) {
  if (direction === 'out' && button.dataset.sure !== '1') {
    button.dataset.sure = '1';
    button.textContent = 'Click again: back up, stop every app, and pack';
    return;
  }
  const panel = $('backupPanel');
  button.disabled = true;
  panel.hidden = false;
  jobStarted($('backupDone'));
  $('backupTitle').textContent = direction === 'out' ? 'Moving out…' : 'Moving in…';
  render(null, $('moveNotBack'));
  const busy = $('backupTitle').textContent;
  let file = '', ok = true, why: unknown;
  await inTurn(direction === 'out' ? 'Moving out' : 'Moving in', async () => {
    $('backupTitle').textContent = busy;
    startJob('backup');
    try { file = await go().Move(direction); } catch (e) { ok = false; why = e; } finally { cliProgress(ok ? 'done' : 'failed', why ? errorText(why) : ''); endJob(); }
  }, (behind) => { $('backupTitle').textContent = `${waitWords(behind)}, then: ${busy}`; });
  button.disabled = false;
  delete button.dataset.sure;
  if (direction !== 'on') button.textContent = direction === 'out' ? 'Move out…' : 'Move in…';
  const left = direction !== 'out' ? await drawMoveLeft() : null;
  if (ok && file && left?.notBack?.length) render(h(NotBack, { names: left.notBack }), $('moveNotBack'));
  // The folders it waits for say it themselves, each with its own Choose.
  if (!ok && !(direction !== 'out' && $('missingFolders'))) showError(why);
  if (ok && !file) { panel.hidden = true; return; }
  jobFinished($('backupDone'));
  $('backupTitle').textContent = !ok ? 'The move stopped'
    : direction === 'out' ? 'Packed. This machine is stopped: take the file and the media drive to the new one' : 'Moved in: the apps that ran before are starting';
}
// A move in that stopped with its files here: the folders it waits for, and Carry on in place of the two buttons.
async function drawMoveLeft() {
  const left = await go().MoveLeft().catch(() => null), box = $('moveLeft');
  box.hidden = !left?.from;
  $('moveActions').hidden = $('moveHow').hidden = !!left?.from;
  if (!left?.from) { render(null, box); return left; }
  ($('moveCard') as HTMLDetailsElement).open = true;
  const choose = async (key: string) => { try { if (await go().MissingFolder(key)) await drawMoveLeft(); } catch (e) { showError(e); } };
  render(h(MissingFolders, { folders: left.missing || [], choose }, h('button', { id: 'moveOn', class: 'small primary', onClick: (e: Event) => moveTask('on', e.currentTarget) }, 'Carry on moving in')), box);
  return left;
}
$('backupDone').onclick = () => { $('backupPanel').hidden = true; };
// A mirror on another computer: moving the homelab needs someone at the Mac (rule 6), so the card says so.
if (mirrored()) { const actions = $('moveOut').parentElement; actions.replaceChildren(); render(h('span', { id: 'moveHostOnly', class: 'muted' }, hostOnlyWords), actions); }
else $('moveOut').onclick = (e) => moveTask('out', e.target);
if (!mirrored()) { $('moveIn').onclick = (e) => moveTask('in', e.target); if (!remote()) void drawMoveLeft(); }
$('backupNow').onclick = () => backUp();
$('recoveryKit').onclick = async () => {
  const btn = $('recoveryKit');
  btn.disabled = true;
  try { await go().RecoveryKit(); } catch (e) { showError(e); }
  btn.disabled = false;
};

