import { placeOf, readTargets, showSent } from './phone/send';
import { keepPush, onPushOpened } from './phone/push';
import { progress } from './setup/Checklist';
import { drawRemembered, leftStatus, loadStatus, pickStatusPart, refreshStatus, statusData, statusSideChanged, undoNow } from './screens/status';
import { healthData, hostData, loadAppearance, loadHost, loadSetup, setupNav, stepsData } from './screens/setup';
import { changed, loadSettings, settingsData, settingsFront } from './screens/settings';
import { loadCatalog } from './screens/choose';
import { showWelcome } from './screens/welcome';
import { backupsData, gapsData, jobsData, loadBackups } from './screens/backups';
import { openApp, openedApp, refreshApp } from './screens/apppage';
import { updateFromMenu } from './screens/updates';
import { financesData, ledgerData, loadFinances, sharedData, toggleHideAmounts } from './screens/finances';
import { loadTidy, tidyData } from './screens/tidy';
import { cliProgress, jobApp } from './jobs';
import { openPalette } from './palette/Palette';
import { openShortcuts } from './palette/Shortcuts';
import { undoShown } from './status/UndoNote';
import { arrivePlace, leavePlace } from './place';
import { wireNavMenus } from './palette/navMenu';
import { wireNumbers } from './status/clearNumbers';
import { wireReport } from './status/sendReport';
import { $, $$, $1, go, hasScreen, isMac, minute, mod, onPhone, remote, showError, compact } from './core';
import { h as vnode } from 'preact';
import { render } from './parts/guard';
import { onTabChange, tabbed } from './tabs';
import { nav, same as samePlace, settle, Trail, type Place } from './history';
import { mountShellNav, shellNavChanged } from './parts/Crumbs';
import { mountSideGrip } from './parts/SideGrip';
import { fadeMore } from './parts/sideFade';
import { mountTips } from './parts/Tips';
import { mountTitleBar } from './parts/titlebar';
import { mountSideEdit } from './parts/SideEdit';
import { mountCalcButton, toggleCalculator } from './parts/Calculator';
import { sideChanged } from './parts/sideOrder';
import { closeSheets } from './parts/Sheet';
import { noFill } from './parts/noFill';
import { browserBack, browserForward, landed, numberSteps, stepIsAt, stepTaken, wireSteps, wireSwipe } from './webSteps';

let placed = false; // a screen was shown: the one the page starts on has no place of its own to keep yet
export function show(name) {
  if (name === 'choose') { show('status'); pickStatusPart('find'); return; }
  // An app's page and Backups are part of Home (status); Setup is a page of Settings.
  const picked = name === 'app' || name === 'backups' ? 'status' : name === 'setup' ? 'settings' : name;
  const was = document.querySelector('.screen.active')?.id;
  // Where the screen being left was (place.ts); not the one the page starts on, before any is shown.
  if (placed && was !== name) leavePlace(was);
  // Leaving Status (an app's page is part of it): what changed there is seen.
  if ((was === 'status' || was === 'app') && picked !== 'status') leftStatus();
  $$('nav button[data-screen]').forEach((b) => {
    b.classList.toggle('active', b.dataset.screen === picked);
    if (b.dataset.screen === picked) b.setAttribute('aria-current', 'page'); else b.removeAttribute('aria-current');
  });
  document.querySelectorAll('.screen').forEach((s) => s.classList.toggle('active', s.id === name));
  if (!placed || was !== name) arrivePlace(name);
  placed = true;
  setupNav();
  statusSideChanged();
  shellNavChanged();
  sideChanged();
  freshen(name);
}
function freshen(name) {
  if (name === 'status') { statusData.fresh(minute); healthData.fresh(minute); }
  if (name === 'app') { statusData.fresh(minute); refreshApp(); }
  // A phone's Status shows Setup's unfinished steps (no Setup tab there): read them at most every ten minutes.
  if (name === 'status' && onPhone()) stepsData.fresh(10 * minute);
  // Status too: a stale copy says why from its app's state.
  if (name === 'backups') { backupsData.fresh(minute); jobsData.fresh(minute); gapsData.fresh(minute).catch(() => {}); statusData.fresh(minute); }
  // Settings' list beside it in the sidebar, with Setup lit: read for it too.
  if (name === 'setup') { hostData.fresh(minute); stepsData.fresh(minute); healthData.fresh(minute); statusData.fresh(minute); if (!Object.keys(changed).length) settingsData.fresh(minute); }
  if (name === 'settings') { hostData.fresh(minute); if (!Object.keys(changed).length) settingsData.fresh(minute); }
  if (name === 'tidy') tidyData.fresh(minute);
  if (name === 'finances') { financesData.fresh(minute); ledgerData.fresh(minute); if (onPhone()) sharedData.fresh(5 * minute); }
  // The sidebar's Finances count shows on every screen (not on a phone): the
  // plan is read for it too, at most every five minutes off Finances.
  else if (!onPhone()) financesData.fresh(5 * minute);
  // The sidebar's foot says how the computer is on every screen: the machine read for it too, at most every five minutes.
  if (!remote()) healthData.fresh(5 * minute);
}
// Checking the screen again (⌘R, F5, the engine's refresh): its data read now.
/** Checks the screen that shows again (the palette's Check again). */
export function reloadScreen() { const current = document.querySelector('.screen.active')?.id; if (current) reload(current); }
function reload(name) {
  if (name === 'status') { loadStatus(); healthData.load(); }
  if (name === 'app') { loadStatus(); refreshApp(); }
  if (name === 'backups') loadBackups();
  if (name === 'setup') { loadHost().catch(showError); loadSetup(); healthData.load(); }
  if (name === 'settings') { loadSettings(); loadHost().catch(showError); }
  if (name === 'finances') loadFinances();
  if (name === 'tidy') loadTidy();
}
// After picking a screen, VoiceOver and the keyboard start at its heading.
export function focusScreen(name) {
  const h1 = $1(`#${name} h1`);
  if (!h1) return;
  h1.tabIndex = -1;
  h1.focus({ preventScroll: true });
}
let navigated = false; // the user picked a screen; never switch away from it
/** Picks a screen as the user would: the app never switches away from it after. */
export function navigate(name) {
  // The menu bar item's Update to …: Status, with the update going in place.
  if (name === 'update') { navigated = true; show('status'); updateFromMenu(); remember(); return; }
  navigated = true;
  show(name);
  remember();
}

const screens = ['choose', 'status', 'backups', 'setup', 'settings', 'finances', 'tidy', 'welcome'];
const knownScreen = (s: string) => s === 'app' || screens.includes(s);
// The web page's list goes with its tab, as the browser's own entries do: of two tabs, neither walks the other's.
const keptHistory = () => (onPhone() && sessionStorage.getItem('homelab.history')) || localStorage.getItem('homelab.history') || '{}';
const trail = (() => { try { return new Trail(JSON.parse(keptHistory()), knownScreen); } catch { return new Trail({}, knownScreen); } })();
nav.trail = trail;
function keepHistory() {
  try { const kept = JSON.stringify(trail); if (onPhone()) sessionStorage.setItem('homelab.history', kept); localStorage.setItem('homelab.history', kept); } catch { /* this device keeps none */ }
}
let moving = false;
onTabChange(() => remember());
function remember() {
  const screen = document.querySelector('.screen.active')?.id;
  if (!screen) return;
  const next: Place = { screen, app: screen === 'app' ? openedApp() : undefined, tab: tabbed[screen]?.now() };
  if (moving) { settle(trail, next); keepHistory(); stepIsAt(next); return; }
  const moved = trail.move(next);
  if (moved) keepHistory();
  if (moved) stepTaken(next); else stepIsAt(next);
}
// The web page (the phone companion in a browser): the browser's Back and Forward, and Safari's edge swipe, walk the
// same list (the owner, Nov 26: "why don't my back and forth buttons work on the web page?"). Each step the page takes
// is a browser entry numbered from where it opened; going to one moves the page that many steps.
numberSteps(); // before the page's first step (remember, below)
wireSteps(stepBack, stepForward, (at) => { if (!samePlace(at, trail.current) && knownScreen(at.screen)) visit(at); });
function visit(p: Place) {
  moving = true;
  try {
    if (p.screen === 'app' && p.app) openApp(p.app);
    else {
      if (p.tab !== undefined && tabbed[p.screen]?.now() !== p.tab) tabbed[p.screen]?.put(p.tab);
      navigate(p.screen);
      focusScreen(p.screen);
    }
  } finally { moving = false; }
}
/** The page was read again on one of the browser's entries: its own place, not the first screen, with Back and Forward as they were
 * from it. An app's page waits for the apps (true: still to open). */
function land(ready: boolean, at = landed()): (() => void) | undefined {
  if (!at || !knownScreen(at.at.screen) || document.documentElement.classList.contains('kiosk')) return;
  if (at.at.screen === 'app' && !ready) return () => { if (!navigated) land(true, at); };
  trail.current = undefined;
  // Each step to the entry from the one it was last on moves a place across; the one landed on is the current.
  const [from, to] = at.by < 0 ? [trail.back, trail.ahead] : [trail.ahead, trail.back];
  if (at.by && at.from) to.push(at.from);
  for (let i = Math.abs(at.by); i > 0 && from.length; i--) { const p = from.pop()!; if (i > 1) to.push(p); }
  visit(at.at);
  keepHistory();
}
/** Where the window is now: the screen, an app's page with its app, a screen's tab. */
export const here = (): Place | undefined => trail.current;
/** Opens a place as a click would (a page the computer sent the phone): an app's page, or a screen on its tab. */
export function goTo(p: Place) {
  navigated = true;
  if (p.app) return openApp(p.app);
  if (p.tab !== undefined && tabbed[p.screen]?.now() !== p.tab) tabbed[p.screen]?.put(p.tab);
  navigate(p.screen);
  focusScreen(p.screen);
}
/** Back to the screen before (false when there is none). On the web page, through the browser while it has the step. */
export function goBack(): boolean {
  closeSheets();
  return (trail.back.length > 0 && browserBack()) || stepBack();
}
function stepBack(): boolean {
  const p = trail.stepBack();
  if (!p) return false;
  visit(p);
  keepHistory();
  swipeHint('back');
  return true;
}
/** Forward to the screen Back left (false when there is none). On the web page, through the browser while it has it. */
export function goForward(): boolean {
  closeSheets();
  return (trail.ahead.length > 0 && browserForward()) || stepForward();
}
function stepForward(): boolean {
  const p = trail.stepForward();
  if (!p) return false;
  visit(p);
  keepHistory();
  swipeHint('forward');
  return true;
}
nav.back = goBack;
nav.forward = goForward;
nav.keys = isMac ? { back: '⌘[', forward: '⌘]' } : { back: 'Alt+←', forward: 'Alt+→' };
nav.label = (p: Place) => {
  if (p.screen === 'app') return p.app || 'App';
  return document.querySelector(`nav button[data-screen="${p.screen}"] span`)?.textContent?.trim() || p.screen;
};
noFill();
// One bar of < > and where you are, in the shell, the same on every screen (parts/Crumbs.tsx).
{ const box = document.getElementById('shellNav'); if (box) mountShellNav(box); }
// Find an app's hint: ⌘K (Ctrl K) finds anything; a click on it opens that too.
{ const k = document.getElementById('statusFindKey'); if (k) { k.textContent = isMac ? '⌘K' : 'Ctrl K'; k.onclick = () => openPalette(); } }
// The sidebar's edge, to drag it wider or narrower (parts/SideGrip.ts).
{ const side = document.querySelector<HTMLElement>('nav[aria-label="Screens"]'), box = document.getElementById('sideGrip'); if (side && box) mountSideGrip(box, side); }
// Its rows and its side, customized in place (parts/SideEdit.tsx).
{ const [rows, foot, open] = ['sideEdit', 'sideEditFoot', 'sideEditBtn'].map((id) => document.getElementById(id)); if (rows && foot && open) mountSideEdit(rows, foot, open); }
{ const calc = document.getElementById('calcOpen'); if (calc) mountCalcButton(calc); }
// Its list fades where more waits past an edge, instead of a row cut in half (parts/sideFade.ts).
{ const list = document.querySelector<HTMLElement>('nav[aria-label="Screens"] > .navbody'); if (list) fadeMore(list); }
/** A small arrow at that edge for a moment: where Back or Forward went. */
let hintGone: number | undefined;
function swipeHint(way: 'back' | 'forward') {
  const box = document.getElementById('swipeHint');
  if (!box) return;
  window.clearTimeout(hintGone);
  render(vnode('div', { key: Date.now(), class: 'swipehint ' + way }, way === 'back' ? '‹' : '›'), box);
  hintGone = window.setTimeout(() => render(null, box), 500);
}
wireSwipe(goBack, goForward);
// The mouse's own back and forward buttons.
addEventListener('mouseup', (e) => { if (e.button === 3 && goBack()) e.preventDefault(); if (e.button === 4 && goForward()) e.preventDefault(); });
// Cmd (Ctrl elsewhere) with a number picks a screen: the first five as they
// always were, Finances after them, then Tidy Up.
// Quitting: where the screen showing was, for next time. Opening: the screen it starts on is put back at once,
// not only once the app picks it.
addEventListener('pagehide', () => leavePlace(document.querySelector('.screen.active')?.id));
{ const first = document.querySelector('.screen.active')?.id; if (first) { arrivePlace(first); placed = true; } }
remember();
// Closing the app on Status: what it showed is what was seen.
addEventListener('pagehide', () => { const on = document.querySelector('.screen.active')?.id; if (on === 'status' || on === 'app') leftStatus(); });
/** Each tab's first page. */
const firstPage: Record<string, string> = { status: 'overview', tidy: 'overview', finances: 'overview', settings: settingsFront };
function toFirstPage(to: string) {
  closeSheets();
  if (to === 'status') pickStatusPart('overview');
  else goTo({ screen: to, tab: firstPage[to] });
  document.querySelector('main')!.scrollTo({ top: 0 });
}
$$('nav button[data-screen]').forEach((b) => {
  b.onclick = () => {
    const to = b.dataset.screen, tab = trail.last[to];
    // On a phone, the tab you are on goes to its first page, as an iPhone app's does (the owner, Dec 23).
    if (compact() && b.classList.contains('active')) { toFirstPage(to); return; }
    // Each screen opens on the page it was last on (Library › TV stays Library › TV), after a restart too.
    if (tab !== undefined && tabbed[to] && tabbed[to].now() !== tab && document.querySelector('.screen.active')?.id !== to) tabbed[to].put(tab);
    navigate(to); focusScreen(to);
  };
  b.title = `${b.querySelector('span').textContent.trim()} (${mod}${screens.indexOf(b.dataset.screen) + 1})`;
});
// A right-click on a screen in the sidebar: its own menu (palette/navMenu.tsx).
wireNavMenus();
wireNumbers();
wireReport();
mountTips();
mountTitleBar();

let textSize = 1;
function setTextSize(z) {
  textSize = Math.round(Math.min(2, Math.max(0.8, z)) * 10) / 10;
  document.documentElement.style.setProperty('--zoom', String(textSize));
  try { localStorage.setItem('homelab.textSize', String(textSize)); } catch { /* none */ }
}
try { const z = Number(localStorage.getItem('homelab.textSize')); if (z) setTextSize(z); } catch { /* none */ }
document.addEventListener('keydown', (e) => {
  const current = document.querySelector('.screen.active')?.id;
  const target = e.target as any;
  // Back and Forward: ⌘[ ⌘] on the Mac; Alt+← Alt+→ elsewhere (not while typing, where they move the cursor).
  const typing = target.matches?.('input, textarea, select, [contenteditable="true"]');
  if (isMac ? e.metaKey && !e.shiftKey && !e.altKey && (e.key === '[' || e.key === ']') : e.altKey && !e.ctrlKey && !typing && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
    const isBack = e.key === '[' || e.key === 'ArrowLeft';
    if (isBack ? goBack() : goForward()) e.preventDefault();
    return;
  }
  if (e.key === 'Escape' && target.matches?.('input[type=search]') && target.value) {
    target.value = '';
    target.dispatchEvent(new Event('input'));
    return;
  }
  // F1 opens the guide on Windows and Linux, as Help does in the Mac's menu bar.
  if (e.key === 'F1' && !isMac) {
    e.preventDefault();
    Promise.resolve(go().Open('https://github.com/Snooper42/homelab-wizard/blob/main/docs/Getting%20Started.md')).catch(showError);
    return;
  }
  // F5 checks the screen again on Windows and Linux, as in their own apps
  // (Ctrl+R and the Mac's ⌘R do the same below).
  if (e.key === 'F5' && !isMac && !e.ctrlKey && !e.altKey && !e.metaKey) {
    e.preventDefault();
    if (current) reload(current);
    return;
  }
  // ? (Shift+/ on most keyboards) lists the keyboard shortcuts, the focus not in a field or a menu.
  if (e.key === '?' && !e.metaKey && !e.ctrlKey && !e.altKey && !target.closest?.('input, textarea, select, [contenteditable], [role=menu]')) {
    if (openShortcuts()) e.preventDefault();
    return;
  }
  // = opens the calculator, or closes it, with nothing being typed.
  if (e.key === '=' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.documentElement.classList.contains('sheet-open') && !document.documentElement.classList.contains('kiosk') && !target.closest?.('input, textarea, select, [contenteditable], [role=menu]')) {
    e.preventDefault();
    toggleCalculator();
    return;
  }
  if (!(isMac ? e.metaKey : e.ctrlKey) || e.altKey) return;
  // Bigger and smaller text: + and - (with or without Shift), 0 for the usual size.
  if (['=', '+', '-', '_', '0'].includes(e.key)) {
    e.preventDefault();
    setTextSize(e.key === '0' ? 1 : textSize + (e.key === '-' || e.key === '_' ? -0.1 : 0.1));
    return;
  }
  // ⌘⇧H (Ctrl+Shift+H) hides every amount, or shows them again, on any screen.
  if (e.shiftKey && e.key.toLowerCase() === 'h') {
    e.preventDefault();
    toggleHideAmounts();
    return;
  }
  // ⌘K (Ctrl+K) opens the command palette on any screen.
  if (!e.shiftKey && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    openPalette();
    return;
  }
  // ⌘Z (Ctrl+Z) undoes the last stop while its note shows; in a field, it is the field's own undo.
  if (!e.shiftKey && e.key.toLowerCase() === 'z' && !target.closest?.('input, textarea, select, [contenteditable]') && (undoShown() || undoNow())) {
    e.preventDefault();
    return;
  }
  if (e.shiftKey) return;
  const n = Number(e.key);
  if (e.key === ',') {
    e.preventDefault();
    navigate('settings');
  } else if (n >= 1 && n <= screens.length && screens[n - 1] !== 'welcome' && (!onPhone() || hasScreen(screens[n - 1]))) {
    e.preventDefault();
    navigate(screens[n - 1]);
  } else if (e.key.toLowerCase() === 'r') {
    e.preventDefault();
    if (current) reload(current);
  } else if (e.key.toLowerCase() === 'f') {
    const search = { status: 'statusFind', settings: 'settingsSearch' }[current];
    if (search) { e.preventDefault(); $(search).focus(); $(search).select(); }
    // Finances: Transactions' own search, while it shows.
    const box = current === 'finances' ? document.querySelector<HTMLInputElement>('#finances .fx-txsearch') : null;
    if (box) { e.preventDefault(); box.focus(); box.select(); }
  }
});

window.addEventListener('load', async () => {
  window.runtime.EventsOn('navigate', (screen) => { navigate(screen); });
  window.runtime.EventsOn('hideAmounts', () => toggleHideAmounts());
  window.runtime.EventsOn('palette', () => openPalette());
  window.runtime.EventsOn('status:changed', refreshStatus);
  // A page the computer sent this phone (Send to my phone): at the bottom, with Open.
  window.runtime.EventsOn('phone:open', (o) => showSent(o, goTo));
  if (onPhone()) {
    onPushOpened((link) => { const p = placeOf(link); if (p) goTo(p); }); // a notification tapped
    keepPush().catch(() => {});
  }
  void readTargets(); // the phones Send to my phone lists, read before a menu first asks
  // Open on the computer: a page a phone asked this window to show (the window has come forward already).
  window.runtime.EventsOn('open:link', (o) => { const p = placeOf(o.link); if (p) goTo(p); });
  window.runtime.EventsOn('cli:step', cliProgress);
  window.runtime.EventsOn('job:app', jobApp);
  window.runtime.EventsOn('refresh', reloadScreen);
  numberSteps();
  const later = land(false);
  await loadAppearance(); // before the first paint of the screens
  // Asked beside the machine, so the last Status is drawn without waiting for Docker.
  // An older agent or phone companion has none (drawRemembered draws nothing).
  const last = Promise.resolve().then(() => go().LastStatus()).catch(() => null);
  try {
    const info = await loadHost();
    if (!info.rootOK) return show('setup');
    await loadCatalog();
    await drawRemembered(last);
    later?.();
    // The steps are read whatever screen opens: Setup's place in the sidebar
    // follows them. The phone has no Setup, and its computer does not serve one.
    const steps = onPhone() ? null : stepsData.load();
    // A wall screen (the companion's kiosk mode) shows Status only.
    if (document.documentElement.classList.contains('kiosk')) return show('status');
    const screen = await go().Screen();
    if (navigated && onPhone()) return; // a notification tapped opened its page meanwhile
    if (screen) return screen.startsWith('app:') ? openApp(screen.slice(4)) : navigate(screen);
    if (!steps) return show('status');
    // Until the first-time setup is done, the app opens on it.
    await steps;
    if (stepsData.error) throw stepsData.error;
    // Only while the homelab has no app yet: once it has, it opens on Status, Setup's steps left in its sidebar (the
    // owner, Nov 26: after each update it "jumps around and then lands in the setup page").
    // No Status kept (the agent stopped, as after an update with no lasting signature): Status read now tells.
    if (!(await last)?.status && !statusData.value) await statusData.fresh(minute).catch(() => {});
    const firstTime = !((await last)?.status?.apps?.length || statusData.value?.apps?.length);
    // The first run opens on the Welcome (DEV-10): its picks and one bar, then Home; not on Setup.
    if (progress(stepsData.value!).left && !navigated && firstTime) await showWelcome();
  } catch (e) {
    showError(e);
    show('setup');
  }
});
