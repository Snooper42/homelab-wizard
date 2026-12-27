// Choose apps: the catalog, the picks, the plan, the install, and wiring
// the apps together.
import { catalogProblem, mountBundles, mountGroups, mountInputs, mountPlan, mountStarters, sameJob } from '../choose/Choose';
import { questions } from '../choose/questions';
import { appNote, systemOf } from '../differs';
import { mountJobApps } from '../job/Apps';
import { mountCategories, mountStarted, mountWiring, type WireLink } from '../choose/Started';
import { type ConnectLink, mountConnectSheet } from '../choose/ConnectSheet';
import { closeMenu } from '../status/moreMenu';
import { loadStatus, pageOpener, pickStatusPart, redrawStatusPart, statusById, statusData } from './status';
import { hostOS } from './setup';
import { settingsData, showSettings } from './settings';
import { settingLabel } from '../settings/words';
import { cliProgress, startJob } from '../jobs';
import { inTurn, waitWords } from '../job/queue';
import { $, go, minute, onPhone, osName, showError } from '../core';
import { mountCustomSheet, mountStore } from '../choose/InstallSheet';
import { mountStackSheet } from '../choose/StackSheet';
import type { Crumb } from '../parts/Crumbs';
import { goBack, navigate } from '../app';
import { icons as appIcons } from '../status/appIcons';
import { openAt, openNew } from '../status/openAt';

// Choose apps
export let catalog: api.Catalog | null = null;
let placed = false;
function place() {
  if (placed) return;
  placed = true;
  mountCustomSheet($('customSheetBox'), () => { $('customSheet').hidden = true; });
  mountStackSheet($('stackSheetBox'), { catalog: catalog || { categories: [], apps: [], presets: [], wireable: [] }, opened: 0, close: () => { $('stackSheet').hidden = true; }, read: () => Promise.reject(), save: () => Promise.resolve() });
  const plan = document.querySelector('#choose aside.plan');
  if (plan) { plan.classList.remove('card'); $('storePlan').appendChild(plan); }
  const form = document.querySelector('#customCard .customForm');
  if (form) $('customBody').appendChild(form);
}
/** Install: the app's page (or a set's) on Status, its plan beside it. */
export function openInstall(ids: string[], about?: { app?: string; set?: string }) {
  const key = about?.set ? 'set:' + about.set : about?.app || ids[0];
  if (!key) return;
  navigate('status');
  pickStatusPart('add:' + key);
}
let shown = '';
/** Draws the page of an app or a set to add (key: its ID, or set:ID), picking its apps for the plan when it's new. */
// An app's note and the subscriptions the apps replace, read once each for its page.
const guides: Record<string, docs.Guide> = {};
const guideAsked = new Set<string>();
let offerRows: savings.Offer[] | undefined;
let offersAsked = false;
let lastStore: [string, Crumb[]] | null = null;
function redrawStore(key: string) { if (lastStore && lastStore[0] === key && shown === key) showStore(...lastStore); }
function askGuide(key: string) {
  // The web page and a mirror too (homelab serve answers AppGuide); a computer from before it answers 404, and the page
  // shows without the notes.
  if (!guideAsked.has(key)) {
    guideAsked.add(key);
    Promise.resolve((go() as any).AppGuide?.(key)).then((g: docs.Guide | null) => { guides[key] = g || {}; redrawStore(key); }, () => { guides[key] = {}; });
  }
  if (!offersAsked) {
    offersAsked = true;
    Promise.resolve((go() as any).SavingsRows?.()).then((o: savings.Offer[] | null) => { offerRows = o || []; redrawStore(key); }, () => { offerRows = []; });
  }
}

export function showStore(key: string, trail: Crumb[]) {
  place();
  lastStore = [key, trail];
  const set = key.startsWith('set:') ? catalog?.presets.find((p) => p.id === key.slice(4)) : undefined;
  const app = set ? undefined : catalog?.apps.find((a) => a.id === key);
  if (!catalog || (!set && !app)) { mountStore($('storeHead'), $('storeFacts'), $('storeNotes'), null); return; }
  if (key !== shown && !installing) {
    shown = key;
    selected.clear();
    (set ? set.apps : [app!.id]).forEach((id) => selected.add(id));
    clearInstall();
    renderApps();
    replan();
  }
  const notes = app ? [
    appNote(app.id, systemOf(osName, hostOS)),
    ...sameJob(app, { catalog, status: statusById }).map(([o, why]) => `You already run ${o.name}: ${why}`),
  ].filter(Boolean) as string[] : [];
  if (app) askGuide(app.id);
  mountStore($('storeHead'), $('storeFacts'), $('storeNotes'), {
    app, set, catalog, icons: appIcons, notes, trail, states: Object.fromEntries(Object.values(statusById || {}).map((a) => [a.id, a.state])),
    guide: app ? guides[app.id] : undefined, offers: offerRows,
    openURL: (url) => { Promise.resolve(go().Open(url)).catch(showError); },
    here: set ? set.apps.filter((id) => ['running', 'stopped'].includes(statusById[id]?.state || '')) : [],
    open: (id) => (statusById[id] && statusById[id].state !== 'missing' ? pageOpener.open(id) : pickStatusPart('add:' + id)),
    edit: set?.own && canChange() ? () => openStack(set) : undefined,
    address: app ? storeURL(app.id) : '',
  });
  dressInstall();
}
/** Where an installed app opens: its own address (the tailnet's, or the domain's when one is set), else this machine's. */
const storeURL = (id: string) => { const a = statusById?.[id]; return a?.state === 'running' ? openAt(a) : ''; };
/** The state of the page's one app: '' for a set, or an app not installed. */
const storeState = () => { const s = shown && !shown.startsWith('set:') ? statusById?.[shown]?.state || '' : ''; return s === 'missing' ? '' : s; };
/** Whether the page's stack is all here with some of it stopped: its button starts them, it installs nothing. */
const setStopped = () => {
  const apps = shown?.startsWith('set:') ? catalog?.presets.find((p) => p.id === shown!.slice(4))?.apps || [] : [];
  const states = apps.map((id) => statusById?.[id]?.state || 'missing');
  return states.length > 0 && !states.includes('missing') && states.some((s) => s !== 'running');
};
/** The page's button: Install, Start for an app that is stopped, Open for one that runs (gone when it has no page). It sits
 * beside the name while there's nothing more to say; an install under way, a finished one, a plan of several apps and
 * one with settings to fill in keep the card, clear of the header. */
function dressInstall() {
  const aside = $('started').closest('aside');
  if (!aside || !shown) return;
  const state = storeState(), runs = state === 'running';
  const btn = $('installBtn') as HTMLButtonElement;
  if (!installing) {
    btn.textContent = runs ? 'Open' : state || setStopped() ? 'Start' : 'Install';
    if (runs) btn.disabled = false;
  }
  btn.hidden = runs && !storeURL(shown);
  const plan = $('plan');
  const quiet = !shown.startsWith('set:') && (runs || ((!!plan.querySelector('.plansimple') || plan.classList.contains('muted') && !plan.children.length) && !$('inputs').querySelector('.field, .setrow')));
  $('statusStore').classList.toggle('underway', installing && !shown.startsWith('set:'));
  $('statusStore').classList.toggle('inhead', quiet && !installing && !aside.classList.contains('installed'));
}
/** Changes are made here: the computer, or a device paired to make changes (not a wall screen). */
const canChange = () => { const c = document.documentElement.classList; return !c.contains('companion') || (c.contains('can-change') && !c.contains('kiosk')); };

// New stack (All apps), or a stack you made's Edit: its sheet.
let stackOpened = 0;
let stackEditing: api.Preset | undefined;
export function openStack(editing?: api.Preset) {
  place();
  stackEditing = editing;
  stackOpened++;
  drawStackSheet();
  $('stackSheet').hidden = false;
}
function stackChanged(c: api.Catalog) {
  catalog = c;
  $('stackSheet').hidden = true;
  renderApps();
  redrawStatusPart();
}
function drawStackSheet() {
  if (!catalog) return;
  mountStackSheet($('stackSheetBox'), {
    catalog, icons: appIcons, editing: stackEditing, opened: stackOpened,
    close: () => { $('stackSheet').hidden = true; },
    read: (text, category) => go().ReadCompose(text, category),
    save: async (s, was) => {
      const ids = [...s.apps];
      // The pasted apps first, each as your own app (one already added by a try that stopped part way is kept).
      for (const spec of s.add) {
        if (!catalog!.apps.some((a) => a.id === spec.id)) catalog = await inTurn(`Adding ${spec.name}`, () => go().AddCustom(spec));
        if (!ids.includes(spec.id)) ids.push(spec.id);
      }
      const next = await go().SaveStack({ id: '', name: s.name, apps: ids }, was);
      const made = next.presets.find((p) => p.own && p.name === s.name.trim());
      stackChanged(next);
      if (made) openInstall(made.apps, { set: made.id });
    },
    remove: stackEditing ? async () => {
      stackChanged(await go().RemoveStack(stackEditing!.id));
      pickStatusPart('find');
    } : undefined,
  });
}
/** Leaving the page: what it picked goes, unless it's installing. */
export function leaveStore() {
  if (!shown || installing) return;
  shown = '';
  selected.clear();
  clearInstall();
  renderApps();
  replan();
}
function closeInstall() { clearInstall(); goBack() || pickStatusPart('overview'); }
/** Add your own app, in its sheet; once added, its page with the plan. */
export function openCustom() { place(); $('customSheet').hidden = false; }
export const selected = new Set<string>();
const settings: Record<string, string> = {}; // form values, sent with every plan and install
const appName = (id) => (catalog.apps.find((a) => a.id === id) || { name: id }).name;

/** Asks again, twice, a moment apart: on an iPad waking up or changing networks the first answer is often lost. */
export async function again<T>(ask: () => Promise<T>): Promise<T> {
  for (const wait of [400, 1500]) {
    try { return await ask(); } catch { await new Promise((r) => setTimeout(r, wait)); }
  }
  return ask();
}
/** Called once the catalog is in: Home's categories are drawn from it. */
export const catalogRead = new Set<() => void>();
let asking = 0, soon: ReturnType<typeof setTimeout> | undefined;
// Still without it as the page is looked at again, or back on a network: asked at once, not at the next turn.
const askNow = () => { if (soon && !document.hidden) void loadCatalog(); };
document.addEventListener('visibilitychange', askNow);
addEventListener('online', askNow);

/** Reads the catalog, and keeps asking until it comes: without it Home doesn't know an app's category (the owner,
 * Dec 24: a refresh on the iPad put all 40 under Your own apps, until the next one). */
export async function loadCatalog() {
  clearTimeout(soon);
  soon = undefined;
  try {
    catalog = await go().Catalog();
    asking = 0;
  } catch (e) {
    if (!catalog) {
      catalogProblem($('groups'), String(e));
      soon = setTimeout(loadCatalog, Math.min(15000, 500 * 2 ** asking++));
    }
    return;
  }
  catalogRead.forEach((f) => f());
  statusData.fresh(minute); // which apps run, for the ticks (drawStatus)
  fillCategories();
  // The starter picks come first; the full list waits behind Add more.
  const starters = catalog.presets.filter((p) => p.starter);
  $('starterBox').hidden = !starters.length;
  if (!starters.length) $('more').open = true;
  renderApps();
}

$('search').oninput = (e) => {
  query = e.target.value.trim().toLowerCase();
  if (query) $('more').open = true;
  // While searching, the matches come first: the starters and presets wait.
  $('choose').classList.toggle('searching', !!query);
  renderApps();
};

// Add your own app: checked in Go, written by homelab custom add, then
// ticked so the plan shows what installing it does.
function fillCategories() {
  mountCategories($('cCategory'), catalog.categories);
  $('cCategory').value = 'documents';
}

$('cAdd').onclick = async () => {
  const log = $('cLog');
  const spec = {
    id: '', // the Go side makes it from the name
    name: $('cName').value.trim(),
    image: $('cImage').value.trim(),
    port: Number($('cPort').value) || 0,
    category: $('cCategory').value,
    description: $('cDesc').value.trim(),
    volumes: $('cVolumes').value.split(',').map((v) => v.trim()).filter(Boolean),
    env: {},
  };
  log.hidden = false;
  log.textContent = '';
  $('cAdd').disabled = true;
  let off: any = null;
  try {
    const before = new Set(catalog.apps.map((a) => a.id));
    catalog = await inTurn(`Adding ${spec.name || 'your app'}`, () => {
      off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; });
      return go().AddCustom(spec).finally(() => { if (typeof off === 'function') off(); off = null; });
    }, (behind) => { log.textContent = `${waitWords(behind)}…\n`; });
    const added = catalog.apps.find((a) => !before.has(a.id));
    renderApps();
    if (added) { $('customSheet').hidden = true; openInstall([added.id]); }
    for (const id of ['cName', 'cImage', 'cPort', 'cDesc', 'cVolumes']) $(id).value = '';
    log.hidden = true; // added and ticked: the log has done its job
  } catch (e) {
    showError(e);
  } finally {
    if (typeof off === 'function') off();
    $('cAdd').disabled = false;
  }
};

// The search, lower case.
let query = '';

// A pick (a starter or a bundle) ticks all of its apps, or unticks them
// when all are ticked; a stack's own preset is the same as ticking its app.
function togglePreset(p: api.Preset) {
  const on = p.apps.every((id) => selected.has(id));
  p.apps.forEach((id) => (on ? selected.delete(id) : selected.add(id)));
  renderApps();
  replan();
}

// What the last plan brings in for what was picked (a tunnel, a database): app id → the app that needs it.
let neededBy: Record<string, string> = {};

export function renderApps() {
  const picks = { selected, status: statusById, toggle: togglePreset };
  mountStarters($('starters'), { ...picks, presets: catalog.presets.filter((p) => p.starter) });
  mountBundles($('presets'), { ...picks, presets: catalog.presets.filter((p) => !p.starter && !p.id.startsWith('stack:')) });
  mountGroups($('groups'), {
    catalog, status: statusById, selected, query, needed: neededBy,
    tick: (id, on) => { if (on) selected.add(id); else selected.delete(id); renderApps(); replan(); },
    open: (url) => go().Open(url),
    settings: (keys) => showSettings(keys),
    note: (id) => appNote(id, systemOf(osName, hostOS)),
  });
}

let planSeq = 0;
let replanTimer = 0;
/** Takes the last install's bar, rows, details, and links away (Close, or a new choice). */
function clearInstall() {
  $('started').closest('aside')?.classList.remove('installed');
  $('installProgress').hidden = true;
  mountJobApps($('installApps'), []);
  mountStarted($('started'), null);
  mountWiring($('wiring'), null);
  $('installLog').textContent = '';
  $('installDetails').hidden = true;
}

export function replan() { clearTimeout(replanTimer); replanTimer = setTimeout(doPlan, 250); }
const filled = () => Object.fromEntries(Object.entries(settings).filter(([, v]) => v !== ''));

async function doPlan() {
  const seq = ++planSeq;
  const tokens = [...selected];
  // A new choice after an install: its steps belonged to the last plan.
  if (tokens.length && !installing) clearInstall();
  const plan = (p: api.Plan | string | null) => mountPlan($('plan'), { plan: p, appName, reason: friendlyReason });
  if (!tokens.length) {
    plan(null);
    $('installBtn').disabled = true;
    $('wireRow').hidden = true;
    if (Object.keys(neededBy).length) { neededBy = {}; renderApps(); }
    return;
  }
  let p: api.Plan;
  try {
    p = await go().Plan(tokens, filled());
  } catch (e) {
    if (seq === planSeq) { plan(String(e)); $('installBtn').disabled = true; }
    return;
  }
  if (seq !== planSeq) return; // a newer selection is being planned
  plan(p);
  renderInputs(p);
  if (JSON.stringify(p.added || {}) !== JSON.stringify(neededBy)) { neededBy = { ...(p.added || {}) }; renderApps(); }
  // Connect the apps for me (usability task 3, item 20): only when there are two to connect, one of them new, named.
  const wireable = new Set(catalog.wireable || []);
  const picked = [...p.start, ...selected].filter((id) => wireable.has(id));
  const running = Object.values(statusById || {}).filter((a) => a.state === 'running' && wireable.has(a.id)).map((a) => a.id);
  const linked = [...new Set([...picked, ...running])];
  $('wireRow').hidden = !(picked.length && linked.length >= 2);
  const names = linked.map(appName);
  $('wireWhat').textContent = `Links ${names.length > 1 ? names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1] : names[0] || ''} to each other, so everything works the first time you open it.`;
  $('installBtn').disabled = !(p.ready && p.start.length);
  dressInstall();
}

// "set TAILSCALE_AUTHKEY in .env first" reads as the setting's own name.
function friendlyReason(r) {
  return r.replace(/set ([A-Z0-9_]+(?:(?:, | and | or )[A-Z0-9_]+)*) in \.env first/g, (_, keys) =>
    'fill in ' + keys.split(/, | and | or /).map(settingLabel).join(' and ') + ' below');
}

// The settings the chosen apps need, with .env's help for each.
let settingHelp: Record<string, settings.Setting> | null = null;
async function renderInputs(p: api.Plan) {
  const ids = new Set([...selected, ...p.start, ...p.skips.map((s) => s.app)]);
  const keys = [...new Set(catalog.apps.filter((a) => ids.has(a.id)).flatMap((a) => a.inputs || []))];
  // The plain questions for the chosen apps (questions.ts), after what they need.
  for (const [k, q] of Object.entries(questions)) if (q.apps.some((id) => ids.has(id)) && !keys.includes(k)) keys.push(k);
  if (keys.length && !settingHelp) {
    try { settingHelp = Object.fromEntries((await go().Settings()).map((s) => [s.key, s])); } catch { settingHelp = {}; }
  }
  mountInputs($('inputs'), { keys, meta: settingHelp || {}, values: settings, label: settingLabel, input: (k, v) => { settings[k] = v; replan(); }, open: (url) => go().Open(url) });
  dressInstall();
}

let installing = false;
$('installBtn').onclick = async () => {
  const btn = $('installBtn');
  const page = storeState() === 'running' ? storeURL(shown) : '';
  if (page) { Promise.resolve(go().Open(page)).catch(showError); return; }
  installing = true;
  dressInstall();
  btn.disabled = true;
  btn.textContent = 'Installing…';
  mountStarted($('started'), null);
  mountWiring($('wiring'), null);
  // The plan's steps, in plain words, on the bar; each app's own row comes
  // from what Compose prints (job:app).
  const words = { env: 'Saving your settings', folders: 'Making the folders', networks: 'Getting the network ready' };
  const ilog = $('installLog');
  ilog.textContent = '';
  $('installDetails').hidden = true;
  // In its turn (job/queue.ts): the button says what it waits for meanwhile.
  await inTurn('Installing', async () => {
    btn.textContent = 'Installing…';
    startJob('install');
    const offLog = window.runtime.EventsOn('install:log', (line) => {
      $('installDetails').hidden = false;
      ilog.textContent += line + '\n';
      ilog.scrollTop = ilog.scrollHeight;
    });
    const off = window.runtime.EventsOn('progress', (ev) => {
      if (ev.error) return;
      const text = ev.name === 'start' ? `Starting ${(ev.apps || []).map(appName).join(', ')}` : words[ev.name];
      cliProgress({ n: ev.step, total: ev.steps + 1, text });
    });
    try {
      const brought = { ...neededBy };
      const started = await go().Install([...selected], filled());
      cliProgress('done');
      // What started with them, not a database (usability task 3, item 20): Gluetun, the tunnel qBittorrent goes through.
      const also = Object.entries(brought).flatMap(([id, by]) => {
        const a = catalog.apps.find((x) => x.id === id);
        return a && a.kind !== 'helper' ? [{ name: a.name, what: a.description, by: appName(by) }] : [];
      });
      await loadStatus().catch(() => {}); // their addresses: Open takes a new app where every other Open does
      mountStarted($('started'), { started: started.map((s) => ({ ...s, url: openNew(s, statusById[s.id]) })), also, open: (url) => go().Open(url), close: closeInstall });
      // The card is the finished install's now: its plan, Install, bar and rows give way (Show details stays, folded).
      $('started').closest('aside')?.classList.add('installed');
      ($('installDetails') as HTMLDetailsElement).open = false;
      if (!$('wireRow').hidden && $('wire').checked && started.length) await wire($('wiring'));
      selected.clear();
      // New apps: Settings has their settings, and Status (with the ticks here) changed.
      settingsData.stale();
      await loadStatus();
    } catch (e) {
      cliProgress('failed');
      showError(e);
    } finally {
      if (typeof off === 'function') off();
      if (typeof offLog === 'function') offLog();
    }
  }, (behind) => { btn.textContent = `${waitWords(behind)}…`; });
  installing = false;
  dressInstall();
  replan();
};

// Wiring: connect the running apps, showing each link as it finishes.
async function wire(box, run: () => Promise<WireLink[]> = () => go().Wire()) {
  const done: WireLink[] = [];
  let note = 'Connecting… this can take a minute while new apps start.';
  const fix = async (name: string, user?: string, password?: string) => {
    if (name === 'inbox-arrive') {
      try { await go().SaveSettings({ TIDY_INBOX_WHEN: 'arrive' }); } catch (e) { showError(e); return; }
      settingsData.stale();
      await wire(box);
    } else if (name === 'qbit-password') {
      try { await go().FixQbitPassword(); } catch (e) { showError(e); return; }
      await wire(box);
    } else if (name === 'seerr-signin' && user) {
      await wire(box, () => go().WireSeerr(user, password || ''));
    }
  };
  // In the plan card the finished install's Done closes it all: no second Done of the links' own.
  const draw = () => mountWiring(box, { links: [...done], note, fix, close: box.id === 'wiring' ? undefined : () => mountWiring(box, null) });
  draw();
  const off = window.runtime.EventsOn('link', (l) => { done.push(l); draw(); });
  try {
    const links = await run();
    note = links.length ? '' : 'Nothing to connect: none of the apps it links is running.';
    draw();
  } catch (e) {
    showError(e);
  } finally {
    if (typeof off === 'function') off();
  }
}
// Connect apps, from Home's More…: in its sheet (choose/ConnectSheet), the links grouped by app as they finish.
let connectOpened = 0;
let connecting: ConnectLink[] = [];
let connectRunning = false;
let connectNote = '';
function drawConnect() {
  mountConnectSheet($('connectSheetBox'), {
    links: connecting, running: connectRunning, note: connectNote, opened: connectOpened,
    name: appName, icons: appIcons, label: settingLabel,
    again: () => { void connectApps(); },
    close: () => { $('connectSheet').hidden = true; },
    // To Settings at the settings the link needs, the sheet put away; nothing is saved from here.
    settings: (keys) => { $('connectSheet').hidden = true; showSettings(keys); },
    open: (url) => go().Open(url),
    fix: async (name, user, password) => {
      if (name === 'inbox-arrive') {
        try { await go().SaveSettings({ TIDY_INBOX_WHEN: 'arrive' }); } catch (e) { showError(e); return; }
        settingsData.stale();
        await connectApps();
      } else if (name === 'qbit-password') {
        try { await go().FixQbitPassword(); } catch (e) { showError(e); return; }
        await connectApps();
      } else if (name === 'seerr-signin' && user) {
        await connectApps(() => go().WireSeerr(user, password || ''));
      }
    },
  });
}
export async function connectApps(run: () => Promise<WireLink[]> = () => go().Wire()) {
  if (connectRunning) return;
  if ($('connectSheet')?.hidden !== false) connectOpened++;
  connecting = [];
  connectRunning = true;
  connectNote = '';
  drawConnect();
  $('connectSheet').hidden = false;
  const off = window.runtime.EventsOn('link', (l) => { connecting = [...connecting, l]; drawConnect(); });
  try {
    const links = await run();
    // What it answers whole is what counts: a link event missed while it ran is in it.
    connecting = links as ConnectLink[];
    connectNote = links.length ? '' : 'Nothing to connect: none of the apps it links is running.';
  } catch (e) {
    showError(e);
  } finally {
    if (typeof off === 'function') off();
    connectRunning = false;
    drawConnect();
  }
}
$('connect').onclick = () => { closeMenu(); void connectApps(); };
