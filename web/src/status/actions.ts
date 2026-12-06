// What Home's app rows do: their buttons and menus (appListActions, also the command palette's), a group's start,
// stop or restart one app at a time (groupAct), the Undo note after a stop, and each row's pending action, which
// the row shows until Status confirms it.
import { $, errorText, go, showError } from '../core';
import { navigate } from '../app';
import { inTurn, waitWords } from '../job/queue';
import { sendTo, targetsFor } from '../phone/send';
import { catalog, openInstall } from '../screens/choose';
import { loadStatus } from '../screens/status';
import { type AppListActions, type Pending } from './AppList';
import { actionTitle, cliFlow, runAppAction, showDetails, showQR, showSignIn, showUpdate } from './commandSheet';
import { redrawApps } from './side';
import { state } from './state';
import { stoppedWords } from './stopFor';
import { mountUndoNote } from './UndoNote';

// What the app list's rows do.
export const appListActions: AppListActions = {
  act: (a, action) => (action === 'update' ? showUpdate(a) : runAppAction(a, action)),
  openNative: (a) => go().OpenNativeApp(a.id).then(() => { setTimeout(loadStatus, 3000); }, (err) => { showError(err); throw err; }),
  install: (a) => openInstall([a.id]),
  adopt: (a) => cliFlow(`Move ${a.name} into the homelab`, 'adopt', a.id, 'Move it'),
  releaseNotes: (id) => go().ReleaseNotes(id),
  open: (url) => go().Open(url),
  page: (a) => pageOpener.open(a.id),
  startAll: (apps, progress) => groupAct(apps, 'start', progress),
  groupAct: (apps, action, progress, until) => groupAct(apps, action, progress, until),
  details: (a) => showDetails(a),
  signIn: (a) => showSignIn(a),
  // A row's own menu: what the app's page offers, from Status.
  menu: {
    open: (url) => go().Open(url),
    phone: (a) => showQR(a),
    // The app's clipboard, or the browser's on a phone.
    copy: async (text) => { if (window.runtime.ClipboardSetText) await window.runtime.ClipboardSetText(text); else await navigator.clipboard.writeText(text); },
    act: (a, action) => runAppAction(a, action),
    stopFor: (a, until) => runAppAction(a, 'stop', until),
    // Its page, scrolled to its log once it is drawn.
    logs: (a) => { pageOpener.open(a.id); requestAnimationFrame(() => document.getElementById('appLog')?.scrollIntoView({ block: 'start' })); },
    // Backups runs it, in its own panel with its progress.
    backupNow: () => { navigate('backups'); $('backupNow').click(); },
    alerts: async (a, on) => {
      try { await inTurn(`${a.name}'s alerts`, () => go().SetAppSetting(a.id, 'alerts', on)); } catch (e) { showError(e); }
      await loadStatus();
    },
    pin: async (a, on) => {
      try { await go().SetAppSetting(a.id, 'pinned', on); } catch (e) { showError(e); }
      await loadStatus();
    },
    // Send to my phone: the phones its page can go to, and the send.
    targets: (a) => targetsFor('homelab://app/' + a.id),
    send: (a, t) => sendTo(t, 'homelab://app/' + a.id, a.name),
  },
};

/** The rows' actions, for the command palette. */
export const rowActions = appListActions;
/** The apps the battery saver paused, from the last Status. */
export const batteryPausedNow = () => state.batteryPaused;
export async function groupAct(apps: api.AppStatus[], action: 'start' | 'stop' | 'restart', progress: (i: number) => void, until?: string) {
  const done: api.AppStatus[] = [];
  for (const a of apps) setPending(a.id, { action });
  // One turn for the group (job/queue.ts): each row says what it waits for meanwhile.
  await inTurn(`${actionTitle[action]} ${apps.length === 1 ? apps[0].name : `${apps.length} apps`}`, async () => {
    for (const [i, a] of apps.entries()) {
      progress(i);
      setPending(a.id, { action });
      try { await (action === 'stop' && until ? go().StopUntil(a.id, until) : go().AppAction(a.id, action)); } catch (err) {
        setPending(a.id, { action, failed: errorText(err) });
        break;
      }
      done.push(a);
    }
  }, (behind) => { for (const a of apps) setPending(a.id, { action, note: waitWords(behind) }); });
  await loadStatus();
  for (const a of apps) if (!pending[a.id]?.failed) setPending(a.id, null);
  if (action === 'stop' && done.length) offerUndo(done, until);
}

let undoing: { apps: api.AppStatus[] } | null = null;
export function offerUndo(apps: api.AppStatus[], until?: string) {
  const catOf = (id: string) => catalog?.apps.find((c) => c.id === id)?.category;
  const cats = new Set(apps.map((a) => catOf(a.id)));
  const label = cats.size === 1 ? catalog?.categories.find((c) => c.id === [...cats][0])?.label : '';
  const what = apps.length === 1 ? apps[0].name : `${apps.length} ${label ? label + ' ' : ''}apps`;
  const words = `Stopped ${what}` + (until ? ' ' + stoppedWords({ since: '', until }).replace(/^Stopped /, '') : '');
  undoing = { apps };
  mountUndoNote($('undoNote'), { words, undo: undoNow, close: dropUndo });
}
function dropUndo() { undoing = null; mountUndoNote($('undoNote'), null); }
/** Undoes the last stop while its note shows (Undo, or ⌘Z); false when there is none. */
export function undoNow(): boolean {
  if (!undoing) return false;
  const { apps } = undoing;
  dropUndo();
  groupAct(apps, 'start', () => {});
  return true;
}
// An app's page (screens/apppage.ts) runs the rows' actions with its own
// buttons and follows what they do; it sets how a row opens it.
export const pageOpener = { open: (_id: string) => {} };
/** Home's DNS banner's Answer the house: AdGuard Home's page, the relay turning on (apppage.ts sets it). */
export const dnsRelayer = { answer: () => {} };
export const appActions = { act: (a: api.AppStatus, action: string) => appListActions.act(a, action), stopFor: (a: api.AppStatus, until: string) => runAppAction(a, 'stop', until), phone: showQR, signIn: showSignIn, update: showUpdate, details: (a: api.AppStatus) => showDetails(a) };
/** The apps stopped on purpose, from the last Status. */
export const heldNow = () => state.held;
export const pendingOf = (id: string): Pending | undefined => pending[id];
export const appsBusyNow = () => appsBusy;
const rowWatchers: (() => void)[] = [];
/** Calls fn when a row's action starts, ends, or fails. */
export function watchRows(fn: () => void) { rowWatchers.push(fn); }
export const appsBusy = false;
// A click answers at once: the row says what it is doing ("Starting…")
// until Status confirms it, or goes back as it was and says why it failed.
export const pending: Record<string, Pending> = {};
export function setPending(id: string, p: Pending | null) {
  if (p) pending[id] = p; else delete pending[id];
  if (state.appList) { state.appList = { ...state.appList, pending: { ...pending } }; redrawApps(); }
  rowWatchers.forEach((fn) => fn());
}
