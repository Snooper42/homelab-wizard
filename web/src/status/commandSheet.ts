// The command sheet (#cliPanel) for an app or the whole homelab: sign-in details, the phone's QR code, Details, an
// update's notes, an app's start/stop/restart (runAppAction), and a CLI command shown first and run on confirm (cliFlow).
// Status (screens/status.ts) owns the rows it marks as pending and reads Status again after.
import { h as vnode } from 'preact';
import { $, errorText, go, showError } from '../core';
import { bgEnd, bgHide, bgProgress, bgStart, waitForBg } from '../job/Background';
import { inTurn, waitWords } from '../job/queue';
import { clearJob, cliProgress, startJob } from '../jobs';
import { catalog } from '../screens/choose';
import { settingLabel } from '../screens/settings';
import { loadStatus, offerUndo, pending, refreshUnkept, setPending } from '../screens/status';
import { Buttons, mountSheet, PhoneCode, type SheetButton, type SignInGroup, type SignInRow, SignIns } from '../sheets/Sheet';
import { ReleaseNotes } from './ReleaseNotes';
import { type FixRow, FixRows, fixedTitle, fixLabel, fixRows } from './FixRows';
import { afterUpdate, type UpdateView, UpdateRows, updateView } from './UpdateRows';
import { afterCleanup, type CleanupRow, CleanupRows, cleanupRows } from './CleanupRows';
import { pageOpener } from './actions';
import { versionOf } from '../page/words';

// Open on a phone: the app's address as a QR code for the phone's camera.
export async function showQR(a) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), url = 'https://' + a.address;
  if (cliStop) cliStop();
  let img;
  try { img = await go().QR(url); } catch (e) { return showError(e); }
  freshSheet();
  panel.hidden = false;
  $('cliTitle').textContent = `Open ${a.name} on a phone`;
  $('cliLog').hidden = true;
  mountSheet($('cliActions'), vnode(PhoneCode, { url, img, tailnet: /\.ts\.net(:|$)/.test(a.address), phoneApp: catalog?.apps.find((c) => c.id === a.id)?.phone, close: closeCli }));
  panel.scrollIntoView({ block: 'nearest' });
}
// What the last command left in the sheet (Update apps' rows, its plan line, bar and details) goes before another
// opens it (the owner, Dec 21: slskd's sign-in details under AdGuard Home's "Updated ✓" and "12 up to date").
function freshSheet() {
  mountSheet($('cliApps'), null);
  $('cliPlan').hidden = true;
  $('cliPlan').textContent = '';
  clearJob('cli');
  cliProgress(null);
  ($('cliDetails') as HTMLDetailsElement).open = false;
}
// Closes the command sheet, its log ready for the next command.
function closeCli() { $('cliPanel').hidden = true; $('cliLog').hidden = false; }
function cliButtons(buttons: SheetButton[]) {
  const row = $('cliActions'), had = row.contains(document.activeElement);
  mountSheet(row, vnode(Buttons, { buttons, key: buttons.map((b) => b.label).join('|') }));
  if (had && !row.contains(document.activeElement)) (row.querySelector('button') || $('cliPanel')).focus();
}
// A command running in the sheet can be hidden: it carries on, its bar in
// the sidebar (job/Background.tsx), and the sheet comes back from there.
const hideButton: SheetButton = { label: 'Hide', title: 'It carries on, its bar in the sidebar', onClick: () => { bgHide(); $('cliPanel').hidden = true; } };
const runInSheet = (title: string) => bgStart(title, () => { $('cliPanel').hidden = false; });
// While one runs, nothing else takes the sheet (its log and bar are the
// running one's): it says to wait instead.
const sheetBusy = waitForBg;

export async function showSignIn(a: api.AppStatus) {
  if (sheetBusy()) return;
  const panel = $('cliPanel');
  if (cliStop) cliStop();
  const entry = catalog?.apps.find((x) => x.id === a.id);
  const wanted = [...(entry?.login || []), ...(entry?.keys || []), ...(entry?.recovery || [])];
  let list: settings.Setting[] = [];
  if (wanted.length) { try { list = await go().Settings(); } catch (e) { return showError(e); } }
  let keptNow: Record<string, boolean> = {};
  try { keptNow = (await go().Kept()) || {}; } catch { /* no ticks shown */ }
  // Saved in the password manager, by name: the dot on its ⚙ follows.
  const keep = (name: string) => async (on: boolean) => { await go().MarkKept(name, on); keptNow[name] = on; refreshUnkept(); };
  const byKey = Object.fromEntries(list.map((s) => [s.key, s]));
  const plain = async (text: string) => { if (window.runtime.ClipboardSetText) await window.runtime.ClipboardSetText(text); else await navigator.clipboard.writeText(text); };
  const label = (k: string) => (/PASSWORD$/.test(k) ? 'Password' : /EMAIL$/.test(k) ? 'Email' : /USER$/.test(k) ? 'User name' : settingLabel(k));
  // A label two keys in one group would share ("Password" twice) gives way to each key's own name.
  const row = (k: string, _: number, group: string[]): SignInRow => {
    const s = byKey[k] || ({} as settings.Setting);
    const shared = group.filter((o) => label(o) === label(k)).length > 1;
    return { label: shared ? settingLabel(k) : label(k), shown: s.secret ? (s.set ? '••••••••' : 'not set') : (s.value || 'not set'),
      copy: s.set ? (s.secret ? () => go().CopySetting(k) : () => plain(s.value)) : undefined,
      ...(s.secret && s.set ? { kept: !!keptNow[k], keep: keep(k) } : {}) };
  };
  const groups: SignInGroup[] = [];
  if (entry?.login?.length) groups.push({ title: 'Sign in', rows: entry.login.map(row) });
  const paste = (entry?.keys || []).map(row);
  if (entry?.keyFile) paste.unshift({ label: 'API key', shown: '••••••••', copy: () => go().CopyAppKey(a.id), kept: !!keptNow['app:' + a.id], keep: keep('app:' + a.id) });
  if (paste.length) groups.push({ title: 'Paste into another app', rows: paste });
  if (entry?.recovery?.length) groups.push({ title: 'Keep safe', note: 'Without this the backups can’t be opened.', rows: entry.recovery.map(row) });
  const url = a.address ? 'https://' + a.address : a.url || '';
  freshSheet();
  panel.hidden = false;
  $('cliTitle').textContent = `${a.name}: sign-in details`;
  $('cliLog').textContent = '';
  $('cliLog').hidden = true;
  mountSheet($('cliActions'), vnode(SignIns, {
    address: url ? { label: 'Address', shown: url.replace(/^https?:\/\//, ''), copy: () => plain(url) } : undefined,
    groups,
    empty: groups.length ? undefined : 'No sign-in kept here',
    close: closeCli,
  }));
  panel.scrollIntoView({ block: 'nearest' });
}

export const actionTitle = { start: 'Starting', stop: 'Stopping', restart: 'Restarting', update: 'Updating', rollback: 'Rolling back' };
const quiet = new Set(['start', 'stop', 'restart']);
const lastLog: Record<string, string> = {}; // each app's last command's output, for Details
const downloading = /\b(Pulling|Downloading|Download complete|Extracting|Pull complete)\b/;
export async function runAppAction(a, action, until?: string) {
  if (quiet.has(action)) return runQuietly(a, action, until);
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog');
  freshSheet();
  log.hidden = false;
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = `${actionTitle[action]} ${a.name}…`;
  log.textContent = '';
  clearJob('cli');
  const title = `${actionTitle[action]} ${a.name}`;
  runInSheet(title);
  cliButtons([hideButton]);
  setPending(a.id, { action });
  panel.scrollIntoView({ block: 'nearest' });
  let failed = '';
  // In its turn (job/queue.ts): the bar and log are its own only then.
  await inTurn(title, async () => {
    setPending(a.id, { action });
    startJob('cli');
    const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    try { await (until ? go().StopUntil(a.id, until) : go().AppAction(a.id, action)); } catch (e) { failed = errorText(e); showError(e); } finally {
      if (typeof off === 'function') off();
      cliProgress(failed ? 'failed' : 'done');
      bgEnd(!!failed);
    }
  }, (behind) => { setPending(a.id, { action, note: waitWords(behind) }); log.textContent = waitWords(behind) + '…\n'; bgProgress(0, waitWords(behind)); });
  // A failure puts the row back at once, saying why; a success waits for
  // the runtime to confirm it.
  if (failed) setPending(a.id, { action, failed });
  if (!failed && action === 'stop') offerUndo([a], until);
  $('cliTitle').textContent = failed ? `${actionTitle[action]} ${a.name} failed` : `${a.name}: ${action} done`;
  cliButtons([{ label: 'Close', onClick: () => { panel.hidden = true; } }]);
  await loadStatus();
  if (!failed) setPending(a.id, null);
}

async function runQuietly(a, action, until?: string) {
  let log = `$ homelab ${action} ${a.id}${until ? ' --until ' + until : ''}\n`;
  setPending(a.id, { action });
  let failed = '';
  // In its turn (job/queue.ts): the row says what it waits for meanwhile.
  await inTurn(`${actionTitle[action]} ${a.name}`, async () => {
    setPending(a.id, { action });
    const off = window.runtime.EventsOn('cli:log', (line: string) => {
      log += line + '\n';
      // An image coming down before the app can start: said in place of "Starting…".
      if (downloading.test(line) && !pending[a.id]?.note) setPending(a.id, { action, note: 'Downloading the app…' });
    });
    try { await (until ? go().StopUntil(a.id, until) : go().AppAction(a.id, action)); } catch (e) { failed = errorText(e); } finally {
      if (typeof off === 'function') off();
    }
  }, (behind) => setPending(a.id, { action, note: waitWords(behind) }));
  lastLog[a.id] = log;
  // A failure puts the row back at once, saying why, with Details; a
  // success waits for the runtime to confirm it.
  if (failed) setPending(a.id, { action, failed, log: true });
  if (!failed && action === 'stop') offerUndo([a], until);
  await loadStatus();
  if (!failed) setPending(a.id, null);
}

// Details: the last command's output for an app, in the command sheet.
export function showDetails(a) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog');
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = `${a.name}: what happened`;
  log.hidden = false;
  log.textContent = lastLog[a.id] || 'Nothing was kept.';
  cliButtons([{ label: 'Close', onClick: () => { panel.hidden = true; } }]);
  panel.scrollIntoView({ block: 'nearest' });
}

// Update: what it brings first (its newer releases' notes), then Update
// runs it in the same panel.
export function showUpdate(a) {
  if (sheetBusy()) return;
  const panel = $('cliPanel');
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = `Update ${a.name}`;
  $('cliLog').hidden = true;
  cliProgress(null);
  mountSheet($('cliActions'), vnode(ReleaseNotes, {
    key: a.id,
    name: a.name,
    version: versionOf(a.image, a.imageId),
    load: () => go().ReleaseNotes(a.id),
    onUpdate: () => runAppAction(a, 'update'),
    onCancel: closeCli,
    open: (url) => go().Open(url),
  }));
  panel.scrollIntoView({ block: 'nearest' });
}


let cliStop = null; // the open flow's log listener
export async function cliFlow(title, action, target, confirmLabel, plain = false) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog'), plan = $('cliPlan'), details = $('cliDetails') as HTMLDetailsElement;
  freshSheet();
  log.hidden = false;
  plan.textContent = '';
  plan.hidden = !plain;
  details.open = !plain;
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = title;
  log.textContent = '';
  clearJob('cli');
  // Its preview and its run each take their turn (job/queue.ts): the log
  // is the command's own only then. Cancel while it waits drops it.
  let off: any = null, cancelled = false;
  const listen = () => {
    // The CLI's "run again with --apply" is the confirm button here.
    off = window.runtime.EventsOn('cli:log', (line) => {
      if (/^Preview only: nothing was changed/.test(line.trim())) return;
      log.textContent += line + '\n';
      log.scrollTop = log.scrollHeight;
      // The plan in plain words: not the command, nor a terminal's marks; once
      // it runs, only what it says it did (Updated: …, Already up to date: …).
      const said = line.trim();
      if (plain && said && !/^[$→✓•✗]/.test(said) && (!plan.hidden || /^(Updated|Already up to date):/.test(said))) plan.textContent += said + '\n';
    });
  };
  const unlisten = () => { if (typeof off === 'function') off(); off = null; };
  const stop = () => { cancelled = true; unlisten(); if (cliStop === stop) cliStop = null; };
  cliStop = stop;
  cliButtons([{ label: 'Cancel', onClick: () => { stop(); panel.hidden = true; } }]);
  try {
    await inTurn(title, async () => {
      if (cancelled) return;
      log.textContent = '';
      startJob('cli');
      if (plain) details.open = false; // a job opens it; the plan's words say it here
      listen();
      try { await go().Homelab(action, target, false); } finally { unlisten(); }
    }, (behind) => { log.textContent = waitWords(behind) + ', then this shows what it would do…\n'; });
  } catch (e) {
    showError(e);
    stop();
    return;
  }
  if (cancelled) return;
  cliButtons([
    { label: confirmLabel, primary: true, onClick: async () => {
      log.textContent += '\n';
      // Running: the plan's words give way to the job's rows and its log.
      plan.hidden = true;
      plan.textContent = '';
      details.open = true;
      runInSheet(title);
      cliButtons([hideButton]);
      let failed = false;
      try {
        await inTurn(title, async () => {
          startJob('cli');
          listen();
          try { await go().Homelab(action, target, true); } catch (err) { failed = true; throw err; } finally {
            unlisten();
            cliProgress(failed ? 'failed' : 'done');
            bgEnd(failed);
          }
        }, (behind) => { log.textContent += waitWords(behind) + '…\n'; bgProgress(0, waitWords(behind)); });
      } catch (err) { showError(err); }
      stop();
      // Done: what changed, in words, above the rows.
      if (plain && plan.textContent) plan.hidden = false;
      cliButtons([{ label: 'Close', onClick: () => { panel.hidden = true; } }]);
      loadStatus();
    } },
    { label: 'Cancel', onClick: () => { stop(); panel.hidden = true; } },
  ]);
}

// Fix it (the owner's mock-up, Dec 19): a row per app it would fix, from what homelab fix --json says, so the sheet
// and Fix it never disagree; Nothing to fix with Close alone when there's none. Fix N apps runs it, its log under
// Show details; then the plan is read again, and each row says Fixed, or Didn't work with its app's Logs.
export async function fixFlow() {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog'), details = $('cliDetails') as HTMLDetailsElement, plan = $('cliPlan');
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  plan.hidden = true;
  log.hidden = false;
  log.textContent = '';
  details.open = false;
  $('cliTitle').textContent = 'Fix it';
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  const logs = (id: string) => { close(); pageOpener.open(id); requestAnimationFrame(() => document.getElementById('appLog')?.scrollIntoView({ block: 'start' })); };
  const draw = (rows: FixRow[]) => mountSheet($('cliApps'), vnode(FixRows, { rows, logs }));
  plan.textContent = 'Looking…';
  plan.hidden = false;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let rows: FixRow[];
  try { rows = fixRows(await go().FixPlan()); } catch (e) { showError(e); close(); return; }
  if (!open) return;
  plan.hidden = true;
  if (!rows.length) {
    $('cliTitle').textContent = 'Nothing to fix';
    draw(rows);
    cliButtons([{ label: 'Close', primary: true, onClick: close }]);
    return;
  }
  const label = fixLabel(rows);
  $('cliTitle').textContent = label;
  draw(rows);
  cliButtons([
    { label: 'Cancel', onClick: close },
    { label, primary: true, onClick: async () => {
      const title = label;
      draw(rows.map((r) => ({ ...r, state: 'working' })));
      runInSheet(title);
      cliButtons([hideButton]);
      const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
      let failed = false;
      try {
        await inTurn(title, async () => {
          startJob('cli', true);
          try { await go().Homelab('fix', '', true); } catch (err) { failed = true; throw err; } finally { bgEnd(failed); }
        }, (behind) => { log.textContent += waitWords(behind) + '…\n'; bgProgress(0, waitWords(behind)); });
      } catch (err) { log.textContent += errorText(err) + '\n'; }
      if (typeof off === 'function') off();
      // What's still in the plan didn't work; what's gone was fixed.
      let still = new Set<string>();
      try { still = new Set(fixRows(await go().FixPlan()).map((r) => r.key)); } catch { still = new Set(rows.map((r) => r.key)); }
      const done = rows.map((r): FixRow => ({ ...r, state: still.has(r.key) ? 'failed' : 'fixed' }));
      draw(done);
      const bad = done.some((r) => r.state === 'failed');
      // Done, the bar goes and the title says how it went (the owner, Dec 21: Freeing space · 2 of 2 stayed over the
      // finished rows, under Fix 4 things).
      cliProgress(failed && !bad ? 'failed' : null);
      $('cliTitle').textContent = fixedTitle(done);
      cliButtons(bad ? [{ label: 'Try again', onClick: () => { void fixFlow(); } }, { label: 'Done', primary: true, onClick: close }] : [{ label: 'Done', primary: true, onClick: close }]);
      loadStatus();
    } },
  ]);
}

/** The apps an update's log says moved to a new image (SayUpdated's "Updated: Immich v3.4.3 → v4.0.0, ntfy (a newer build)."). */
export function updatedNames(log: string): string[] {
  const line = log.split('\n').map((l) => l.trim()).find((l) => l.startsWith('Updated: ') && !l.includes('homelab rollback'));
  if (!line) return [];
  return line.slice('Updated: '.length).replace(/\.$/, '').split(', ').map((e) => e.replace(/ \(a newer build\)$/, '').replace(/ \S+ → \S+$/, ''));
}

// Update apps (the owner, Dec 19: "Hideous"; the Fix it sheet's way): a row per app with an update ready, what it
// runs → the newest where known, What's new on its right; the rest folded in a count; the held in a line. Update all runs
// homelab update --all --apply, its log under Show details; then each row says Updated or Not updated · Logs.
export async function updateFlow() {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog'), details = $('cliDetails') as HTMLDetailsElement, plan = $('cliPlan');
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  log.hidden = false;
  log.textContent = '';
  details.open = false;
  $('cliTitle').textContent = 'Update apps';
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  const logs = (id: string) => { close(); pageOpener.open(id); requestAnimationFrame(() => document.getElementById('appLog')?.scrollIntoView({ block: 'start' })); };
  const draw = (view: UpdateView) => mountSheet($('cliApps'), vnode(UpdateRows, { view, open: (url: string) => { go().Open(url); }, logs }));
  mountSheet($('cliApps'), null);
  plan.textContent = 'Looking…';
  plan.hidden = false;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let view: UpdateView;
  try { view = updateView(await go().UpdatePlan()); } catch (e) { showError(e); close(); return; }
  if (!open) return;
  plan.hidden = true;
  plan.textContent = '';
  if (!view.total) {
    $('cliTitle').textContent = 'Nothing to update';
    draw(view);
    cliButtons([{ label: 'Close', primary: true, onClick: close }]);
    return;
  }
  const n = view.rows.length;
  draw(view);
  const run = async () => {
    const title = 'Update all apps now';
    // Running: the job's own rows (a logo and a bar per app, jobs.ts) in the rows' place, its log under Show details.
    clearJob('cli');
    details.open = true;
    runInSheet(title);
    cliButtons([hideButton]);
    const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    let failed = false;
    try {
      await inTurn(title, async () => {
        startJob('cli', false, view.rows.map((r) => r.id));
        try { await go().Homelab('update-all', '', true); } catch (err) { failed = true; throw err; } finally { bgEnd(failed); }
      }, (behind) => { log.textContent += waitWords(behind) + '…\n'; bgProgress(0, waitWords(behind)); });
    } catch (err) { log.textContent += errorText(err) + '\n'; }
    if (typeof off === 'function') off();
    details.open = false;
    // Done, the bar goes (the title and rows say it); a failure keeps it, red, with where to look.
    cliProgress(failed ? 'failed' : null);
    const moved = updatedNames(log.textContent || '');
    draw(afterUpdate(view, moved));
    $('cliTitle').textContent = moved.length ? `Updated ${moved.length} ${moved.length === 1 ? 'app' : 'apps'}` : 'Nothing updated';
    cliButtons([{ label: 'Done', primary: true, onClick: close }]);
    loadStatus();
  };
  // Every app's image is pulled, whatever its releases say (a rebuilt image keeps its version): Update all either way.
  cliButtons(n
    ? [{ label: 'Cancel', onClick: close }, { label: 'Update all', primary: true, onClick: run }]
    : [{ label: 'Update all', onClick: run }, { label: 'Close', primary: true, onClick: close }]);
}

// Remove old containers (the owner's yes to the mock-up, Dec 19): a row per old container from homelab cleanup --json,
// Nothing to remove with Close alone when there's none. Remove N runs homelab cleanup --apply (the containers only:
// volumes never go from here), its log under Show details; then the plan is read again, and each row says Removed.
export async function cleanupFlow() {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = $('cliLog'), details = $('cliDetails') as HTMLDetailsElement, plan = $('cliPlan');
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  log.hidden = false;
  log.textContent = '';
  details.open = false;
  $('cliTitle').textContent = 'Remove old containers';
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  const draw = (rows: CleanupRow[]) => mountSheet($('cliApps'), vnode(CleanupRows, { rows, logs: () => { details.open = true; } }));
  mountSheet($('cliApps'), null);
  plan.textContent = 'Looking…';
  plan.hidden = false;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let rows: CleanupRow[];
  try { rows = cleanupRows(await go().CleanupPlan()); } catch (e) { showError(e); close(); return; }
  if (!open) return;
  plan.hidden = true;
  plan.textContent = '';
  draw(rows);
  if (!rows.length) {
    $('cliTitle').textContent = 'Nothing to remove';
    cliButtons([{ label: 'Close', primary: true, onClick: close }]);
    return;
  }
  const run = async () => {
    const title = 'Remove old containers';
    clearJob('cli');
    runInSheet(title);
    cliButtons([hideButton]);
    const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    let failed = false;
    try {
      await inTurn(title, async () => {
        startJob('cli');
        try { await go().Homelab('cleanup', '', true); } catch (err) { failed = true; throw err; } finally { bgEnd(failed); }
      }, (behind) => { log.textContent += waitWords(behind) + '…\n'; bgProgress(0, waitWords(behind)); });
    } catch (err) { log.textContent += errorText(err) + '\n'; }
    if (typeof off === 'function') off();
    details.open = false;
    cliProgress(failed ? 'failed' : null);
    let again: api.CleanupPlan | null = null;
    try { again = await go().CleanupPlan(); } catch { /* not read: every row says Not removed, its log under Show details */ }
    const done = afterCleanup(rows, again);
    draw(done);
    const gone = done.filter((r) => r.state === 'removed').length;
    $('cliTitle').textContent = gone ? `Removed ${gone} ${gone === 1 ? 'container' : 'containers'}` : 'Nothing removed';
    cliButtons([{ label: 'Done', primary: true, onClick: close }]);
    loadStatus();
  };
  cliButtons([{ label: 'Cancel', onClick: close }, { label: `Remove ${rows.length}`, primary: true, onClick: run }]);
}
