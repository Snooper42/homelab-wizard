import { lineShown, mountUpdateLine, mountUpdateSettings } from '../updates/UpdateLine';
import { drawFoot } from './setup';
import { $, go, showError } from '../core';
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
  if (companion() || !state) { box.hidden = true; mountUpdateLine(box, null); return; }
  const hidden = !running() && step?.step !== 'failed' && ready() && laterKey === key(state) && !state.notInstalled;
  const shown = lineShown(state, step) && !hidden;
  box.hidden = !shown;
  // Red when it failed: Update now's run, or a new build that did not go in place.
  const failed = step?.step === 'failed' || (!!state.notInstalled && !step && !state.updated);
  box.className = 'updateline' + (failed ? ' failed' : state.updated && !ready() && !running() ? ' done' : '');
  mountUpdateLine(box, shown ? { s: state, step, download, log, part, update: updateNow, later, close, open: (url) => go().Open(url) } : null);
  drawFoot({ update: running() ? 'finishing' : ready() && hidden ? 'ready' : '', openSetup: showLine });
  const settings = $('updatesSettings');
  if (settings) mountUpdateSettings(settings, { s: state, looking, look: lookNow, setInstallOnQuit });
}

function set(s: app.UpdateState) {
  state = s;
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
  if (state.updated) { go().ClearUpdated(); state = { ...state, updated: undefined }; }
  step = null;
  draw();
}
function showLine() { laterKey = ''; draw(); }
function close() { if (state && step?.step === 'failed') laterKey = key(state); go().ClearUpdated(); if (state) state = { ...state, updated: undefined, notInstalled: undefined }; step = null; draw(); }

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
  if (document.hidden || companion()) return;
  go().LookForUpdates(false).then(set).catch(() => {});
}

/** The menu bar item's Update to …: the window opens on it and updates. */
export function updateFromMenu() {
  if (ready()) updateNow();
  else showLine();
}

/** Setup's Check again looks for updates too. */
export function lookForUpdates() { return lookNow(); }

if (window.runtime?.EventsOn) {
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
if (!companion()) go().UpdateState().then(set).catch(() => {}); // the phone has no app to update
