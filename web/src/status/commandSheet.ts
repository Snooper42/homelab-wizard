// The command sheet (#cliPanel) for an app or the whole homelab: sign-in details, the phone's QR code, an
// update's notes, an app's start/stop/restart (runAppAction), and a CLI command shown first and run on confirm (cliFlow).
// Status (screens/status.ts) owns the rows it marks as pending and reads Status again after.
import { h as vnode } from 'preact';
import { $, errorText, go, showError } from '../core';
import { state } from './state';
import { bgEnd, bgHide, bgProgress, bgStart, waitForBg } from '../job/Background';
import { inTurn, waitWords } from '../job/queue';
import { clearJob, cliProgress, jobWaits, startJob } from '../jobs';
import { catalog } from '../screens/choose';
import { settingLabel } from '../settings/words';
import { loadStatus, offerUndo, pending, refreshUnkept, setPending } from '../screens/status';
import { Buttons, mountSheet, PhoneCode, type SheetButton, type SignInGroup, type SignInRow, SignIns } from '../sheets/Sheet';
import { type FixRow, FixRows, fixedTitle, fixLabel, fixRows, fixSaid, mendRows } from './FixRows';
import { afterUpdate, oneView, updateTitle, type UpdateView, UpdateRows, updateView, updateWhy, waiting, whyOf } from './UpdateRows';
import { afterCleanup, type CleanupRow, CleanupRows, cleanupRows } from './CleanupRows';
import { MoveInRows, type MoveRow, moveRows, moveStates } from './MoveInRows';
import { pageOpener } from './actions';
import { openAt } from './openAt';
import { ToSave } from '../setup/ToSave';
import { showPlaces } from '../screens/tidy';

/** Where the media lives, for an app whose drive isn't there: Library's own question. */
const place = () => { $('cliPanel').hidden = true; showPlaces(); };

// Open on a phone: the app's address as a QR code for the phone's camera.
export async function showQR(a) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), url = openAt(a);
  if (cliStop) cliStop();
  let img;
  try { img = await go().QR(url); } catch (e) { return showError(e); }
  freshSheet();
  panel.hidden = false;
  $('cliTitle').textContent = `Open ${a.name} on a phone`;
  mountSheet($('cliActions'), vnode(PhoneCode, { url, img, tailnet: /\.ts\.net(:|$)/.test(a.address), phoneApp: catalog?.apps.find((c) => c.id === a.id)?.phone, close: closeCli }));
  panel.scrollIntoView({ block: 'nearest' });
}
/** Into Pocket ID with no passkey yet (the owner, Dec 23: its sign-in page only went round): where the account is made while
 * nobody has one, else a link that signs its admin in once. Shown to scan, as the passkeys may live on another device. */
export async function showWayIn(a: api.AppStatus) {
  if (sheetBusy()) return;
  if (cliStop) cliStop();
  let way, img;
  try { way = await go().WayIntoPocketID(); img = await go().QR(way.link); } catch (e) { return showError(e); }
  freshSheet();
  $('cliPanel').hidden = false;
  $('cliTitle').textContent = way.username ? `Sign ${way.username} in to ${a.name}` : `Make your ${a.name} account`;
  mountSheet($('cliActions'), vnode(PhoneCode, { url: way.link, img, tailnet: /\.ts\.net(:|\/|$)/.test(way.link), open: async () => { try { await go().Open(way.link); } catch (e) { showError(e); } }, close: closeCli,
    say: way.username ? 'Works once, for 15 minutes. Then My Account › Add passkey.' : 'On the device that keeps your passkeys.' }));
  $('cliPanel').scrollIntoView({ block: 'nearest' });
}
// What the last command left in the sheet (Update apps' rows, its plan line and bar) goes before another
// opens it (the owner, Dec 21: slskd's sign-in details under AdGuard Home's "Updated ✓" and "12 up to date").
function freshSheet() {
  mountSheet($('cliApps'), null);
  $('cliPlan').hidden = true;
  $('cliPlan').textContent = '';
  clearJob('cli');
  cliProgress(null);
}
// Closes the command sheet.
function closeCli() { $('cliPanel').hidden = true; }
function cliButtons(buttons: SheetButton[]) {
  const row = $('cliActions'), had = row.contains(document.activeElement);
  mountSheet(row, vnode(Buttons, { buttons, key: buttons.map((b) => b.label).join('|') }));
  if (had && !row.contains(document.activeElement)) (row.querySelector('button') || $('cliPanel')).focus();
}
// A command running in the sheet can be hidden: it carries on, its bar in
// the sidebar (job/Background.tsx), and the sheet comes back from there.
const hideButton: SheetButton = { label: 'Hide', title: 'It carries on, its bar in the sidebar', onClick: () => { bgHide(); $('cliPanel').hidden = true; } };
const runInSheet = (title: string) => bgStart(title, () => { $('cliPanel').hidden = false; });
// While one runs, nothing else takes the sheet (its bar is the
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
  const url = openAt(a);
  freshSheet();
  panel.hidden = false;
  $('cliTitle').textContent = `${a.name}: sign-in details`;
  mountSheet($('cliActions'), vnode(SignIns, {
    address: url ? { label: 'Address', shown: url.replace(/^https?:\/\//, ''), copy: () => plain(url) } : undefined,
    groups,
    empty: groups.length ? undefined : 'No sign-in kept here',
    close: closeCli,
  }));
  panel.scrollIntoView({ block: 'nearest' });
}

/** The passwords still to save, all in one list; done is called when it closes. */
export function showToSave(secrets: kept.Secret[], done: () => void) {
  if (sheetBusy()) return;
  if (cliStop) cliStop();
  freshSheet();
  $('cliPanel').hidden = false;
  $('cliTitle').textContent = 'Save your passwords';
  mountSheet($('cliActions'), vnode(ToSave, {
    secrets,
    copy: (key) => (key.startsWith('app:') ? go().CopyAppKey(key.slice(4)) : go().CopySetting(key)),
    keep: (key, on) => go().MarkKept(key, on),
    close: () => { closeCli(); refreshUnkept(); done(); },
    key: String(Date.now()),
  }));
}

export const actionTitle = { start: 'Starting', stop: 'Stopping', restart: 'Restarting', update: 'Updating', rollback: 'Rolling back', undo: 'Undoing the roll back of' };
const quiet = new Set(['start', 'stop', 'restart', 'undo']);
const downloading = /\b(Pulling|Downloading|Download complete|Extracting|Pull complete)\b/;
export async function runAppAction(a, action, until?: string) {
  if (quiet.has(action)) return runQuietly(a, action, until);
  if (sheetBusy()) return;
  const panel = $('cliPanel');
  freshSheet();
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = `${actionTitle[action]} ${a.name}…`;
  clearJob('cli');
  const title = `${actionTitle[action]} ${a.name}`;
  runInSheet(title);
  cliButtons([hideButton]);
  setPending(a.id, { action });
  panel.scrollIntoView({ block: 'nearest' });
  let failed = '';
  // In its turn (job/queue.ts): the bar is its own only then.
  await inTurn(title, async () => {
    setPending(a.id, { action });
    startJob('cli');
    try { await (until ? go().StopUntil(a.id, until) : go().AppAction(a.id, action)); } catch (e) { failed = errorText(e); } finally {
      cliProgress(failed ? 'failed' : 'done', failed);
      bgEnd(!!failed);
    }
  }, (behind) => { setPending(a.id, { action, note: waitWords(behind) }); jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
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
  setPending(a.id, { action });
  let failed = '';
  // In its turn (job/queue.ts): the row says what it waits for meanwhile.
  await inTurn(`${actionTitle[action]} ${a.name}`, async () => {
    setPending(a.id, { action });
    const off = window.runtime.EventsOn('cli:log', (line: string) => {
      // An image coming down before the app can start: said in place of "Starting…".
      if (downloading.test(line) && !pending[a.id]?.note) setPending(a.id, { action, note: 'Downloading the app…' });
    });
    try { await (until ? go().StopUntil(a.id, until) : go().AppAction(a.id, action)); } catch (e) { failed = errorText(e); } finally {
      if (typeof off === 'function') off();
    }
  }, (behind) => setPending(a.id, { action, note: waitWords(behind) }));
  // A failure puts the row back at once, saying why; a
  // success waits for the runtime to confirm it.
  if (failed) setPending(a.id, { action, failed });
  if (!failed && action === 'stop') offerUndo([a], until);
  await loadStatus();
  if (!failed) setPending(a.id, null);
}

// Update from an app's page: the Update apps sheet with that app alone (the owner, Dec 22: made for a first-time user).
export function showUpdate(a: api.AppStatus) { return updateFlow(a); }

let cliStop = null; // the open flow's listener
/** Something asked first, in plain words (says), then run: what the homelab warns of meanwhile is said under them. */
export async function cliFlow(title: string, says: string, action: string, target: string, confirmLabel: string) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), plan = $('cliPlan');
  freshSheet();
  if (cliStop) cliStop();
  panel.hidden = false;
  $('cliTitle').textContent = title;
  plan.textContent = 'Looking…';
  plan.hidden = false;
  let off: any = null, cancelled = false;
  const warned: string[] = [];
  const unlisten = () => { if (typeof off === 'function') off(); off = null; };
  const stop = () => { cancelled = true; unlisten(); if (cliStop === stop) cliStop = null; };
  const close = () => { stop(); panel.hidden = true; };
  cliStop = stop;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  try {
    // Its look and its run each take their turn (job/queue.ts). Cancel while it waits drops it.
    await inTurn(title, async () => {
      if (cancelled) return;
      off = window.runtime.EventsOn('cli:log', (line: string) => { const w = /^\s*! +(.+)$/.exec(line); if (w) warned.push(w[1]); });
      try { await go().Homelab(action, target, false); } finally { unlisten(); }
    }, (behind) => { plan.textContent = waitWords(behind); });
  } catch (e) {
    stop();
    plan.textContent = errorText(e);
    cliButtons([{ label: 'Close', onClick: close }]);
    return;
  }
  if (cancelled) return;
  plan.textContent = [says, ...warned].join('\n');
  cliButtons([
    { label: confirmLabel, primary: true, onClick: async () => {
      plan.hidden = true;
      runInSheet(title);
      cliButtons([hideButton]);
      let failed = '';
      try {
        await inTurn(title, async () => {
          startJob('cli');
          try { await go().Homelab(action, target, true); } catch (err) { failed = errorText(err); throw err; } finally {
            cliProgress(failed ? 'failed' : 'done', failed);
            bgEnd(!!failed);
          }
        }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
      } catch { /* said beside the bar */ }
      stop();
      cliButtons([{ label: 'Close', onClick: () => { panel.hidden = true; } }]);
      loadStatus();
    } },
    { label: 'Cancel', onClick: close },
  ]);
}

// Fix it (the owner's mock-up, Dec 19): a row per app it would fix, from what homelab fix --json says, so the sheet
// and Fix it never disagree; Nothing to fix with Close alone when there's none. Fix N apps runs it; then the plan
// is read again, and each row says Fixed, or Didn't work with the way to its app's page.
// now: from Home's number (clearNumbers.tsx), it's run at once, and the sheet goes when everything is fixed.
export async function fixFlow(now = false) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = { text: '' }, plan = $('cliPlan');
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  plan.hidden = true;
  $('cliTitle').textContent = 'Fix it';
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  const page = (id: string) => { close(); pageOpener.open(id); };
  const draw = (rows: FixRow[]) => mountSheet($('cliApps'), vnode(FixRows, { rows, page, place }));
  plan.textContent = 'Looking…';
  plan.hidden = false;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let rows: FixRow[];
  try { rows = fixRows(await go().FixPlan()); } catch (e) { showError(e); close(); return; }
  if (!open) return;
  plan.hidden = true;
  if (!rows.length && now) return close();
  if (!rows.length) {
    $('cliTitle').textContent = 'Nothing to fix';
    draw(rows);
    cliButtons([{ label: 'Close', primary: true, onClick: close }]);
    return;
  }
  const label = fixLabel(rows);
  $('cliTitle').textContent = label;
  draw(rows);
  const run = async () => {
    const title = label;
    draw(rows.map((r) => ({ ...r, state: 'working' })));
    runInSheet(title);
    cliButtons([hideButton]);
    const off = window.runtime.EventsOn('cli:log', (line) => { log.text += line + '\n'; });
    let failed = false;
    try {
      await inTurn(title, async () => {
        startJob('cli', true);
        try { await go().Homelab('fix', '', true); } catch (err) { failed = true; throw err; } finally { bgEnd(failed); }
      }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
    } catch (err) { log.text += errorText(err) + '\n'; }
    if (typeof off === 'function') off();
    // What's still in the plan didn't work; what's gone was fixed.
    let still = new Set<string>();
    try { still = new Set(fixRows(await go().FixPlan()).map((r) => r.key)); } catch { still = new Set(rows.map((r) => r.key)); }
    const done = rows.map((r): FixRow => (still.has(r.key) ? { ...r, state: 'failed', said: r.id && fixSaid(log.text, r.id) } : { ...r, state: 'fixed' }));
    draw(done);
    const bad = done.some((r) => r.state === 'failed');
    // Done, the bar goes and the title says how it went (the owner, Dec 21: Freeing space · 2 of 2 stayed over the
    // finished rows, under Fix 4 things).
    cliProgress(failed && !bad ? 'failed' : null);
    $('cliTitle').textContent = fixedTitle(done);
    cliButtons(bad ? [{ label: 'Try again', onClick: () => { void fixFlow(); } }, { label: 'Done', primary: true, onClick: close }] : [{ label: 'Done', primary: true, onClick: close }]);
    loadStatus();
    if (now && !bad) setTimeout(() => { if (open && $('cliTitle').textContent === fixedTitle(done)) close(); }, 1200);
  };
  if (now) return run();
  cliButtons([{ label: 'Cancel', onClick: close }, { label, primary: true, onClick: () => { void run(); } }]);
}
/** Starts apps that stopped by themselves, each saying so in its row. */
export const startStopped = (apps: api.AppStatus[]) => Promise.all(apps.map((a) => runQuietly(a, 'start')));

/** Home's amber buttons (Apply new settings, Restart, Start): does it at once to the apps it names, a row for each. It
 * ran with nothing on screen, and a long download or a failure looked like nothing happened (the owner, Dec 22). */
export async function mendFlow(apps: api.AppStatus[]) {
  if (sheetBusy()) return;
  const panel = $('cliPanel');
  freshSheet();
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  const close = () => { panel.hidden = true; };
  const page = (id: string) => { close(); pageOpener.open(id); };
  const settings = apps.every((a) => a.settingsChanged && a.state !== 'missing');
  const title = settings ? 'Applying new settings' : `Fixing ${apps.length === 1 ? apps[0].name : `${apps.length} apps`}`;
  let rows = mendRows(apps).map((r): FixRow => ({ ...r, state: 'working', doing: 'Waiting' }));
  const set = (id: string, to: Partial<FixRow>) => { rows = rows.map((r) => (r.id === id ? { ...r, ...to } : r)); mountSheet($('cliApps'), vnode(FixRows, { rows, page, place })); };
  $('cliTitle').textContent = title;
  runInSheet(title);
  set('', {});
  cliButtons([hideButton]);
  let bad = false;
  await inTurn(title, async () => {
    startJob('cli', true);
    for (const a of apps) {
      const action = a.state === 'missing' ? 'start' : 'restart';
      let said = '';
      set(a.id, { doing: undefined });
      const off = window.runtime.EventsOn('cli:log', (line: string) => {
       
        said += line + '\n';
        if (downloading.test(line)) set(a.id, { doing: 'Downloading…' });
      });
      try {
        await go().AppAction(a.id, action);
        set(a.id, { state: 'fixed' });
      } catch (e) {
        bad = true;
        set(a.id, { state: 'failed', said: `${errorText(e)}\n${said}` });
      } finally { if (typeof off === 'function') off(); }
    }
    bgEnd(bad);
  }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
  cliProgress(null);
  $('cliTitle').textContent = !settings ? fixedTitle(rows) : !bad ? 'New settings applied' : rows.some((r) => r.state === 'fixed') ? 'Some settings not applied' : 'New settings not applied';
  const failed = apps.filter((a) => rows.some((r) => r.id === a.id && r.state === 'failed'));
  cliButtons(bad ? [{ label: 'Try again', onClick: () => { void mendFlow(failed); } }, { label: 'Done', primary: true, onClick: close }] : [{ label: 'Done', primary: true, onClick: close }]);
  await loadStatus();
}

/** The apps an update's log says moved to a new image (SayUpdated's "Updated: Immich v3.4.3 → v4.0.0, ntfy (a newer build)."). */
export function updatedNames(log: string): string[] {
  const line = log.split('\n').map((l) => l.trim()).find((l) => l.startsWith('Updated: ') && !l.includes('homelab rollback'));
  if (!line) return [];
  return line.slice('Updated: '.length).replace(/\.$/, '').split(', ').map((e) => e.replace(/ \(a newer build\)$/, '').replace(/ \S+ → \S+$/, ''));
}

/** The apps an update says it didn't update, by id ("not updated: navidrome, ntfy (the rest were)"). */
export function notUpdated(log: string): string[] {
  const m = /not updated: (.+?) \(the rest were\)/.exec(log);
  return m ? m[1].split(', ') : [];
}

// Update apps (the owner, Dec 22: for someone who has never updated an app; the simple list they picked): the apps with
// an update, each with its own Update, and Update all beside the title when there's more than one; nothing to press but
// Close when there's none. It runs in the rows' place, a logo and a bar per app; then each
// row says how it went, and the ones left can still be updated.
export async function updateFlow(only?: api.AppStatus) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = { text: '' };
  if (cliStop) cliStop();
  freshSheet();
  panel.hidden = false;
  $('cliTitle').textContent = only ? 'Looking for an update…' : 'Looking for updates…';
  mountSheet($('cliApps'), vnode('div', { class: 'updlooking' }));
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let view: UpdateView;
  try { view = only ? oneView(await go().AppUpdatePlan(only.id), only.id, only.name) : updateView(await go().UpdatePlan()); } catch (e) { showError(e); close(); return; }
  if (!open) return;
  const run = async (ids: string[]) => {
    const all = ids.length > 1, one = view.rows.find((r) => r.id === ids[0])!;
    const title = all ? 'Updating apps' : `Updating ${one.name}`;
    $('cliTitle').textContent = title;
    // Running: the job's own rows (jobs.ts) in the rows' place.
    clearJob('cli');
    runInSheet(title);
    cliButtons([hideButton]);
    const off = window.runtime.EventsOn('cli:log', (line) => { log.text += line + '\n'; });
    let problem = '';
    try {
      await inTurn(title, async () => {
        startJob('cli', false, ids);
        try { await (all ? go().Homelab('update-all', '', true) : go().AppAction(one.id, 'update')); } catch (err) { problem = errorText(err); throw err; } finally { bgEnd(!!problem); }
      }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
    } catch (err) { problem ||= errorText(err); log.text += errorText(err) + '\n'; }
    if (typeof off === 'function') off();
    cliProgress(null);
    await loadStatus();
    // Which didn't work: the ones the command names; with none named, every one asked for that didn't move.
    const said = log.text, moved = updatedNames(said), named = notUpdated(said + problem);
    const failed = !problem ? [] : named.length ? named : ids.filter((id) => !moved.includes(view.rows.find((r) => r.id === id)?.name || ''));
    const up = (id: string) => state.lastStatus?.apps.find((a) => a.id === id)?.state === 'running';
    view = afterUpdate(view, ids, moved, failed, (id) => (ids.length > 1 ? whyOf(`${said}\n${problem}`, id) : updateWhy(said + problem)), up);
    show();
  };
  const turnOn = async (id: string) => {
    const a = view.off.find((x) => x.id === id)!;
    try { await inTurn(`${a.name}: updates`, () => go().SetAppSetting(id, 'updates', true)); } catch (e) { showError(e); return; }
    view = { ...view, off: view.off.map((x) => (x.id === id ? { ...x, on: true } : x)) };
    if (open) show();
    void loadStatus();
  };
  const show = () => {
    const left = waiting(view), ran = view.rows.some((r) => r.state && r.state !== 'unknown');
    $('cliTitle').textContent = updateTitle(view);
    mountSheet($('cliApps'), vnode(UpdateRows, { view, update: run, turnOn, load: (id: string) => go().ReleaseNotes(id), open: (url: string) => { go().Open(url); }, page: (id: string) => { close(); pageOpener.open(id); } }));
    const shut: SheetButton = { label: ran ? 'Done' : 'Close', primary: !left.length, onClick: close };
    cliButtons(left.length > 1 ? [shut, { label: 'Update all', primary: true, onClick: () => run(left.map((r) => r.id)) }]
      : !view.rows.length && view.unknown.length ? [{ label: 'Check again', onClick: () => { void updateFlow(); } }, shut] : [shut]);
  };
  show();
}

// Remove old containers (the owner's yes to the mock-up, Dec 19): a row per old container from homelab cleanup --json,
// Nothing to remove with Close alone when there's none. Remove N runs homelab cleanup --apply (the containers only:
// volumes never go from here); then the plan is read again, and each row says Removed.
export async function cleanupFlow() {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), plan = $('cliPlan');
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  $('cliTitle').textContent = 'Remove old containers';
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  const draw = (rows: CleanupRow[]) => mountSheet($('cliApps'), vnode(CleanupRows, { rows }));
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
    let failed = '';
    try {
      await inTurn(title, async () => {
        startJob('cli');
        try { await go().Homelab('cleanup', '', true); } catch (err) { failed = errorText(err); throw err; } finally { bgEnd(!!failed); }
      }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
    } catch { /* said beside the bar */ }
    cliProgress(failed ? 'failed' : null, failed);
    let again: api.CleanupPlan | null = null;
    try { again = await go().CleanupPlan(); } catch { /* not read: every row says Not removed */ }
    const done = afterCleanup(rows, again);
    draw(done);
    const gone = done.filter((r) => r.state === 'removed').length;
    $('cliTitle').textContent = gone ? `Removed ${gone} ${gone === 1 ? 'container' : 'containers'}` : 'Nothing removed';
    cliButtons([{ label: 'Done', primary: true, onClick: close }]);
    loadStatus();
  };
  cliButtons([{ label: 'Cancel', onClick: close }, { label: `Remove ${rows.length}`, primary: true, onClick: run }]);
}

// Move apps in: every app already running here outside the homelab in one list (homelab adopt --all --json), ticked where it
// can come along whole, and one button. Each row moves on as the command says so.
export async function moveInFlow(after?: () => void) {
  if (sheetBusy()) return;
  const panel = $('cliPanel'), log = { text: '' }, plan = $('cliPlan');
  const title = 'Move apps in';
  if (cliStop) cliStop();
  clearJob('cli');
  cliProgress(null);
  panel.hidden = false;
  $('cliTitle').textContent = title;
  let open = true;
  const close = () => { open = false; panel.hidden = true; };
  mountSheet($('cliApps'), null);
  plan.textContent = 'Looking…';
  plan.hidden = false;
  cliButtons([{ label: 'Cancel', onClick: close }]);
  let rows: MoveRow[], others: string[];
  try { const p = await go().MoveInPlan(); rows = moveRows(p); others = p.others || []; } catch (e) { showError(e); close(); return; }
  if (!open) return;
  plan.hidden = true;
  plan.textContent = '';
  const draw = () => mountSheet($('cliApps'), vnode(MoveInRows, { rows, others, tick: (id: string, on: boolean) => {
    rows = rows.map((r) => (r.id === id ? { ...r, on } : r));
    draw();
    buttons();
  } }));
  const run = async () => {
    const ids = rows.filter((r) => r.on).map((r) => r.id);
    clearJob('cli');
    runInSheet(title);
    cliButtons([hideButton]);
    const told = (over: boolean) => { rows = moveStates(rows, log.text, over); draw(); };
    const off = window.runtime.EventsOn('cli:log', (line) => { log.text += line + '\n'; told(false); });
    let failed = false;
    told(false);
    try {
      await inTurn(title, async () => {
        startJob('cli');
        try { await go().Homelab('movein', ids.join(','), true); } catch (err) { failed = true; throw err; } finally { bgEnd(failed); }
      }, (behind) => { jobWaits('cli', waitWords(behind)); bgProgress(0, waitWords(behind)); });
    } catch (err) { log.text += errorText(err) + '\n'; }
    if (typeof off === 'function') off();
    told(true);
    // A row that says why it was put back is enough; the plain word is for a run that said nothing.
    cliProgress(failed && !rows.some((r) => r.state === 'back' && r.why) ? 'failed' : null);
    const n = rows.filter((r) => r.state === 'in').length;
    $('cliTitle').textContent = n ? `Moved ${n} ${n === 1 ? 'app' : 'apps'} in` : 'Nothing moved';
    cliButtons([{ label: 'Done', primary: true, onClick: close }]);
    await loadStatus();
    after?.();
  };
  const buttons = () => {
    const n = rows.filter((r) => r.on).length;
    cliButtons(n ? [{ label: 'Cancel', onClick: close }, { label: `Move ${n} in`, primary: true, onClick: run }] : [{ label: 'Close', primary: true, onClick: close }]);
  };
  draw();
  buttons();
}
