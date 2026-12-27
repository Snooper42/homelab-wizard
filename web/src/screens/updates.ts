import { lineShown, mountUpdateLine, mountUpdateSettings } from '../updates/UpdateLine';
import { openWhatsNew } from '../updates/WhatsNew';
import { drawFoot, loadHost } from './setup';
import { $, go, mayChange, showError } from '../core';
import { overall } from '../job/Apps';

let state: app.UpdateState | null = null;
let step: app.UpdateStep | null = null;
let download: app.Download | null = null;
let log = '';
let looking = false;
// Later: the update it hid, so a newer one shows again.
let laterKey = '';
let finishing = false;
// The files' part names its apps as it starts them (job:app).
let part: { words: string; share: number } | null = null;
let apps: Record<string, progress.Update> = {};

const companion = () => document.documentElement.classList.contains('companion');
const key = (s: app.UpdateState) => `${s.version}|${s.files}|${s.app}`;
const ready = () => state?.state === 'ready';
const running = () => !!step && step.step !== 'done' && step.step !== 'failed';

function draw() {
  const box = $('updateLine');
  if (!state) { box.hidden = true; mountUpdateLine(box, null); return; }
  const hidden = !running() && step?.step !== 'failed' && ready() && laterKey === key(state) && !state.notInstalled;
  const shown = lineShown(state, step) && !hidden;
  box.hidden = !shown;
  // Red when it failed: Update now's run, or a new build that did not go in place.
  const failed = step?.step === 'failed' || (!!state.notInstalled && !step && !state.updated);
  box.className = 'updateline' + (failed ? ' failed' : state.updated && !ready() && !running() ? ' done' : ready() && !step ? ' waits' : '');
  mountUpdateLine(box, shown ? { s: state, step, download, log, part, update: companion() ? updateFromPhone : updateNow, later, close, open: (url) => go().Open(url), whatsNew, drive: found?.drive, away } : null);
  if (companion()) return;
  drawFoot({ update: running() ? 'finishing' : ready() && hidden ? 'ready' : '', openSetup: showLine });
  const settings = $('updatesSettings');
  if (settings) mountUpdateSettings(settings, { s: state, looking, look: lookNow, setInstallOnQuit });
}

/** What's new, from the line: the update that waits, or the one just in. */
function whatsNew() {
  if (!state) return;
  if (state.state === 'ready') openWhatsNew({ version: state.version, notes: state.notes || [], news: state.news, update: companion() ? updateFromPhone : updateNow });
  else if (state.updated) openWhatsNew(state.updated);
}

/** Settings › This Mac's What's new: the last update that went in, however long ago; none before the first. On the web page
 * the one that waits, as its bar isn't on that page. */
export function lastNews() {
  if (companion() && ready() && !step && state!.notes?.length) return { version: state!.version || '', open: whatsNew };
  const last = companion() ? found?.last : state?.last;
  return last ? { version: last.version || '', open: () => openWhatsNew(last) } : undefined;
}

function set(s: app.UpdateState) {
  const had = state?.last?.at;
  state = s;
  if (s.last?.at !== had) told.forEach((fn) => fn());
  // The new app brought the files for the folder it made: they go in
  // place by themselves, once while the window is open: after that it is a button, never a loop.
  if (s.finish && s.state === 'ready' && !finishing && !running()) {
    finishing = true;
    updateNow();
    return;
  }
  draw();
}

// The one before it, said to be in, goes with it: Later leaves nothing behind.
function later() {
  if (!state) return;
  laterKey = key(state);
  if (companion()) { try { localStorage.setItem(LATER, laterKey); } catch { /* until the page goes */ } }
  if (!companion() && state.updated) { go().ClearUpdated(); state = { ...state, updated: undefined }; }
  step = null;
  draw();
}
function showLine() { laterKey = ''; draw(); }
function close() {
  if (companion()) {
    if (step?.step === 'failed') later();
    else { state = null; draw(); }
    return;
  }
  if (state && step?.step === 'failed') laterKey = key(state); go().ClearUpdated(); if (state) state = { ...state, updated: undefined, notInstalled: undefined };
  step = null;
  draw();
}

// ---- The web page: the app on the computer does it, and leaves how far it is in what WizardUpdate reads.

type Found = Awaited<ReturnType<NonNullable<ReturnType<typeof go>['WizardUpdate']>>>;
const LATER = 'homelab.updateLater', DONE = 'homelab.updated';
const every = 2000, giveUp = 10 * 60e3;
let found: Found | null = null;
const told = new Set<() => void>(); // drawn again when what they show changed
let away = false; // the computer doesn't answer: the app is opening again
let watching = false;
/** Settings › This Mac's row follows the same update: what waits, whether it goes in now, and Update. */
export const phoneUpdate = () => (found && (found.ready || running())
  ? { version: found.version || '', busy: running(), drive: found.drive, go: mayChange() && !found.asks ? () => void updateFromPhone() : undefined } : undefined);
export function onPhoneUpdate(fn: () => void) { told.add(fn); }

const drawPhone = () => { draw(); told.forEach((fn) => fn()); };
const waits = (f: Found): app.UpdateState | null => (f.ready && mayChange() && !f.asks
  ? { state: 'ready', version: f.version, notes: f.notes || [], news: f.news, files: 0, app: true, downloaded: false, installOnQuit: false, canInstallOnQuit: false, looked: '' } : null);

/** Reads what waits, and follows an update already going in, whoever pressed it. */
export async function readPhoneUpdate() {
  if (watching) return;
  const f = await go().WizardUpdate?.().catch(() => null);
  if (!f || watching) return;
  found = f;
  if (state?.updated || step?.step === 'failed') { drawPhone(); return; }
  state = waits(f);
  if (f.step) void follow();
  else drawPhone();
}

async function updateFromPhone() {
  if (watching || !found) return;
  laterKey = '';
  state = waits(found);
  step = { step: 'files', percent: 3 };
  drawPhone();
  watching = true;
  try { await go().UpdateWizard!(); } catch (e) { watching = false; stopped(String((e && e.message) || e)); return; }
  watching = false;
  await follow();
}

function stopped(why: string) {
  step = { step: 'failed', percent: 0, error: why };
  away = false;
  drawPhone();
}

async function follow() {
  watching = true;
  const was = found!;
  let moved = Date.now(), last = '';
  try {
    for (;;) {
      const f = await go().WizardUpdate!().catch(() => null);
      away = !f;
      if (f?.error) return stopped(f.error);
      if (f && !f.ready && !f.step) return arrived(was);
      if (f?.step) step = { step: f.step, percent: f.percent || 0 };
      const now = `${away}|${f?.step}|${f?.percent}`;
      if (now !== last) { last = now; moved = Date.now(); }
      if (Date.now() - moved > giveUp) return stopped('Look at Homelab Wizard on the computer');
      drawPhone();
      await new Promise((r) => { setTimeout(r, every); });
    }
  } finally { watching = false; }
}

// In: this page is still the old one, so it opens again on the new, saying so; not over something being typed.
function arrived(was: Found) {
  found = { ready: false, last: was.last };
  step = null;
  away = false;
  const updated = { version: was.version, notes: was.notes || [], news: was.news, at: new Date().toISOString() };
  state = { ...waits({ ...was, ready: true, asks: false })!, state: '', updated };
  drawPhone();
  loadHost().catch(() => {}); // the version it is now
  const at = document.activeElement;
  if (document.querySelector('.panel.sheet:not([hidden])') || at?.matches('input, textarea, select, [contenteditable]')) return;
  try { sessionStorage.setItem(DONE, JSON.stringify(updated)); } catch { return; }
  location.reload();
}

function startPhone() {
  try {
    laterKey = localStorage.getItem(LATER) || '';
    const updated = JSON.parse(sessionStorage.getItem(DONE) || 'null');
    sessionStorage.removeItem(DONE);
    if (updated) state = { state: '', notes: [], files: 0, app: true, downloaded: false, installOnQuit: false, canInstallOnQuit: false, looked: '', updated };
  } catch { /* nothing kept */ }
  void readPhoneUpdate();
}


/** Update now: the files, then the app, which opens again by itself. */
export async function updateNow() {
  if (running()) return;
  step = { step: 'files', percent: 3 };
  log = '';
  part = null;
  apps = {};
  laterKey = '';
  draw();
  try {
    await go().UpdateNow();
  } catch (e) {
    // update:step says why; this is for a refusal before it began.
    if (!step || step.step !== 'failed') step = { step: 'failed', percent: 0, error: String((e && e.message) || e) };
    draw();
  }
}

async function lookNow() {
  looking = true;
  draw();
  try { set(await go().LookForUpdates(true)); } catch (e) { showError(e); }
  looking = false;
  draw();
}

async function setInstallOnQuit(on: boolean) {
  try { await go().SetInstallOnQuit(on); } catch (e) { showError(e); }
  try { set(await go().UpdateState()); } catch { /* the line keeps what it had */ }
}

// The window came forward: look again if the last look is 10 minutes old.
function cameForward() {
  if (document.hidden) return;
  if (companion()) { void readPhoneUpdate(); return; }
  go().LookForUpdates(false).then(set).catch(() => {});
}

/** The menu bar item's Update to …: the window opens on it and updates. */
export function updateFromMenu() {
  if (ready()) updateNow();
  else showLine();
}

/** Setup's Check again looks for updates too. */
export function lookForUpdates() { return lookNow(); }

if (window.runtime?.EventsOn && !companion()) {
  window.runtime.EventsOn('update:state', set);
  window.runtime.EventsOn('update:step', async (e: app.UpdateStep) => {
    step = e;
    if (e.step !== 'files') part = null;
    if (e.step === 'done') {
      try { state = await go().UpdateState(); } catch { /* keep the last */ }
    }
    draw();
  });
  window.runtime.EventsOn('app:download', (d: app.Download) => { download = d; if (running()) draw(); });
  window.runtime.EventsOn('job:app', (u: progress.Update) => {
    if (step?.step !== 'files') return;
    apps[u.app] = u;
    // Never back: an app met later makes the whole longer, not the bar shorter.
    part = { words: `${u.name}: ${u.words.toLowerCase()}`, share: Math.max(part?.share || 0, Math.min(0.9, overall(Object.values(apps)))) };
    draw();
  });
  window.runtime.EventsOn('cli:log', (line: string) => { if (running()) log += line + '\n'; });
}
window.addEventListener('focus', cameForward);
document.addEventListener('visibilitychange', cameForward);
if (companion()) startPhone();
else go().UpdateState().then(set).catch(() => {});
